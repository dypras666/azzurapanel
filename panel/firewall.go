package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Firewall punya dua sisi. Panel berjalan di dalam kotak pasir dan tidak bisa mengubah aturan kernel, jadi ia hanya
// menulis daftar port ke firewall.json. azzurafirewall.service membacanya sebagai root, memeriksanya lagi, lalu memasang
// satu tabel nftables bernama "inet azzurapanel". Tabel lain, misalnya milik Podman, tidak pernah disentuh.

// PortBuka adalah satu port yang boleh dimasuki dari jaringan.
type PortBuka struct {
	Port  int    `json:"port"`
	Proto string `json:"proto"` // tcp atau udp
	Ket   string `json:"ket,omitempty"`
	Asal  string `json:"asal,omitempty"` // panel, ssh, aplikasi, database, plugin, tambahan
}

// SetelanFirewall disimpan di panel.json. Kosong (nil) berarti bawaan: sumber rumah, otomatis, jaga SSH.
type SetelanFirewall struct {
	Sumber   string     `json:"sumber"`   // rumah: hanya dari jaringan rumah. semua: dari mana saja
	Otomatis bool       `json:"otomatis"` // port aplikasi dan database ikut dibuka sendiri
	JagaSSH  bool       `json:"jaga_ssh"` // alamat dari internet yang berkali-kali mencoba SSH diblokir sementara
	Tambahan []PortBuka `json:"tambahan,omitempty"`
}

// keadaanFirewall adalah ingatan panel tentang firewall selama berjalan (field Panel.fw).
type keadaanFirewall struct {
	mu       sync.Mutex
	tertunda bool                       // firewall.json sudah berubah, tetapi aturannya belum dimuat ulang
	gagal    bool                       // sudah dicatat di log, supaya tidak berulang tiap menit
	alamat   func() ([]net.Addr, error) // diganti saat uji. nil: alamat jaringan STB yang sebenarnya
}

// isiFirewall adalah isi firewall.json, dibaca oleh sisi root.
type isiFirewall struct {
	Sumber    string     `json:"sumber"`
	JagaSSH   bool       `json:"jaga_ssh"`
	Terbuka   []PortBuka `json:"terbuka"`
	Jaringan6 []string   `json:"jaringan6"`         // jaringan IPv6 publik di rumah, supaya perangkat di rumah tetap dianggap rumah
	Hotspot   string     `json:"hotspot,omitempty"` // antarmuka hotspot WiFi: perangkat di sana boleh meminta alamat (DHCP)
}

const (
	sumberRumah    = "rumah"
	sumberSemua    = "semua"
	maksTambahan   = 40
	maksPortBuka   = 200
	maksJaringan6  = 16
	berkasFirewall = "firewall.json"
)

// Yang dianggap jaringan rumah. 100.64.0.0/10 dipakai Tailscale dan sejenisnya.
var (
	rumah4 = []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16", "100.64.0.0/10"}
	rumah6 = []string{"fc00::/7", "fe80::/10"}
)

// ---- sisi panel ----

func (p *Panel) setelanFirewall() *SetelanFirewall {
	if s := p.simpan.Lihat().Firewall; s != nil {
		salin := *s
		salin.Tambahan = slices.Clone(s.Tambahan)
		return &salin
	}
	return &SetelanFirewall{Sumber: sumberRumah, Otomatis: true, JagaSSH: true}
}

// portTerbuka menyusun daftar port dari catatan panel saja. Ini berjalan tiap menit, jadi Podman tidak ditanya:
// bertanya saja sudah membangunkan layanannya.
func (p *Panel) portTerbuka(s *SetelanFirewall) []PortBuka {
	out := []PortBuka{}
	tambah := func(port int, proto, ket, asal string) {
		ada := slices.ContainsFunc(out, func(x PortBuka) bool { return x.Port == port && x.Proto == proto })
		if port > 0 && !ada && len(out) < maksPortBuka {
			out = append(out, PortBuka{port, proto, ket, asal})
		}
	}
	tambah(p.port, "tcp", "AzzuraPanel", "panel")
	tambah(p.portAman, "tcp", "AzzuraPanel (HTTPS)", "panel")
	for _, n := range portSSH("/") {
		tambah(n, "tcp", "SSH", "ssh")
	}
	if s.Otomatis && p.modulAktif("aplikasi") {
		for _, x := range p.semuaSpek() {
			tambah(x.Port, "tcp", x.Nama, "aplikasi")
		}
	}
	if s.Otomatis && p.modulAktif("database") {
		tambah(PortDB, "tcp", "MariaDB", "database")
		for _, x := range p.simpan.Lihat().MariaDB {
			tambah(x.Port, "tcp", "MariaDB "+x.Nama, "database")
		}
	}
	// Port container biasa diteruskan Podman dan tidak lewat sini. Yang memakai jaringan STB harus dibuka seperti program lain.
	for _, x := range p.pluginTerpasang() {
		if l := x.portSTB(); x.Aktif && len(l) > 0 {
			tambah(x.Port, "tcp", x.Manifes.Nama, "plugin")
			for _, y := range l {
				tambah(y.Port, y.Proto, x.Manifes.Nama, "plugin")
			}
		}
	}
	if w := p.simpan.Lihat().Wifi; w != nil && w.portalWifi() {
		tambah(portDNSWifi, "udp", "Halaman sambutan hotspot (DNS)", "wifi")
	}
	for _, x := range s.Tambahan {
		tambah(x.Port, x.Proto, x.Ket, "tambahan")
	}
	return out
}

// jaringanPublik6 mengambil jaringan IPv6 publik dari alamat STB. Alamat rumah dan alamat lokal sudah termasuk di rumah6.
func jaringanPublik6(l []net.Addr) []string {
	out := []string{}
	for _, a := range l {
		n, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip, ok := netip.AddrFromSlice(n.IP)
		if ip = ip.Unmap(); !ok || !ip.Is6() || !ip.IsGlobalUnicast() || ip.IsPrivate() {
			continue
		}
		bit, _ := n.Mask.Size()
		if bit < 48 || bit > 64 { // alamat dari DHCPv6 tercatat /128, padahal jaringan rumahnya /64
			bit = 64
		}
		if s := netip.PrefixFrom(ip, bit).Masked().String(); !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	slices.Sort(out)
	return out[:min(len(out), maksJaringan6)]
}

func (p *Panel) jaringan6() []string {
	if p.demo {
		return []string{}
	}
	baca := p.fw.alamat
	if baca == nil {
		baca = net.InterfaceAddrs
	}
	l, _ := baca()
	return jaringanPublik6(l)
}

// tulisFirewall menghitung port yang harus terbuka dan menulisnya ke firewall.json di folder data, untuk dibaca sisi root.
// berubah = isinya berbeda dari yang terakhir ditulis.
func (p *Panel) tulisFirewall(ctx context.Context) (berubah bool, err error) {
	p.fw.mu.Lock()
	defer p.fw.mu.Unlock()
	return p.tulisFirewallTerkunci()
}

func (p *Panel) tulisFirewallTerkunci() (bool, error) {
	s := p.setelanFirewall()
	isi := isiFirewall{Sumber: s.Sumber, JagaSSH: s.JagaSSH, Terbuka: p.portTerbuka(s), Jaringan6: p.jaringan6()}
	isi.Hotspot = p.antarmukaHotspot()
	for i := range isi.Terbuka {
		isi.Terbuka[i].Ket = "" // mengganti nama aplikasi tidak perlu memuat ulang aturan
	}
	b, err := json.MarshalIndent(isi, "", " ")
	if err != nil {
		return false, err
	}
	tujuan := filepath.Join(p.folder, berkasFirewall)
	if lama, err := os.ReadFile(tujuan); err == nil && bytes.Equal(lama, b) {
		return false, nil
	}
	if err := tulisUtuh(tujuan, b); err != nil {
		return false, fmt.Errorf("daftar port firewall gagal ditulis: %w", err)
	}
	p.fw.tertunda = true
	return true, nil
}

// segarkanFirewall dipanggil tiap menit dan setelah tiap perubahan lewat panel:
// kalau bagian firewall menyala dan daftar port-nya berubah, aturannya dimuat ulang.
func (p *Panel) segarkanFirewall(ctx context.Context) {
	if firewallOtomatis {
		p.muatFirewall(ctx)
	}
}

// firewallOtomatis dimatikan saat uji: panel memanggil segarkanFirewall di latar, dan folder ujinya bisa sudah dihapus.
var firewallOtomatis = true

func (p *Panel) muatFirewall(ctx context.Context) {
	if !p.modulAktif("firewall") {
		return
	}
	p.fw.mu.Lock()
	defer p.fw.mu.Unlock()
	_, err := p.tulisFirewallTerkunci()
	if err == nil && p.fw.tertunda { // yang gagal dimuat dicoba lagi di menit berikutnya
		if err = p.mesinPlugin.Segarkan(ctx, unitFirewall, false); err == nil {
			p.fw.tertunda = false
		}
	}
	if err != nil && !p.fw.gagal {
		log.Print("aturan firewall belum bisa dimuat ulang: ", err)
	}
	p.fw.gagal = err != nil
}

// rinciFirewall: satu kalimat untuk daftar bagian panel, misalnya "6 port terbuka, hanya dari jaringan rumah".
func (p *Panel) rinciFirewall() string {
	s := p.setelanFirewall()
	dari := "hanya dari jaringan rumah"
	if s.Sumber == sumberSemua {
		dari = "dari mana saja"
	}
	return fmt.Sprintf("%d port terbuka, %s", len(p.portTerbuka(s)), dari)
}

// firewallMengunci menolak setelan yang akan memutus orang yang sedang memintanya.
func (p *Panel) firewallMengunci(ctx context.Context, s *SetelanFirewall) error {
	o := pemanggil(ctx)
	if s != nil && s.Sumber != sumberRumah || o == nil || o.IP == "" || dimintaLewatTunnel(ctx) {
		return nil
	}
	if ip, err := netip.ParseAddr(o.IP); err == nil {
		ip = ip.Unmap().WithZone("")
		if ip.IsLoopback() {
			return nil
		}
		for _, x := range slices.Concat(rumah4, rumah6, p.jaringan6()) {
			if netip.MustParsePrefix(x).Contains(ip) {
				return nil
			}
		}
	}
	return galat(409, "kamu membuka panel dari internet (%s). Kalau hanya jaringan rumah yang diizinkan, kamu langsung terputus. Lakukan ini dari rumah atau lewat alamat Cloudflare, atau izinkan dulu dari mana saja", potong(o.IP, 60))
}

var polaPortTambahan = regexp.MustCompile(`^([0-9]{1,9})(?:/([A-Za-z]+))?(?:\s+(.*))?$`)

// bacaTambahan mengurai baris seperti "445/tcp Samba" atau "53/udp".
func bacaTambahan(l []string) ([]PortBuka, error) {
	if len(l) > maksTambahan {
		return nil, galat(400, "port tambahan paling banyak %d", maksTambahan)
	}
	out := []PortBuka{}
	for _, s := range l {
		m := polaPortTambahan.FindStringSubmatch(strings.TrimSpace(s))
		if m == nil {
			return nil, galat(400, "port tambahan %q tidak dikenali. Tulis seperti 445/tcp Samba atau 53/udp", potong(s, 40))
		}
		n, _ := strconv.Atoi(m[1])
		if n < 1 || n > 65535 {
			return nil, galat(400, "port %s tidak ada. Port harus antara 1 dan 65535", m[1])
		}
		proto := cmp.Or(strings.ToLower(m[2]), "tcp")
		if proto != "tcp" && proto != "udp" {
			return nil, galat(400, "jenis port %q tidak dikenal, pakai tcp atau udp", potong(m[2], 20))
		}
		if slices.ContainsFunc(out, func(x PortBuka) bool { return x.Port == n && x.Proto == proto }) {
			return nil, galat(400, "port %d/%s ditulis dua kali", n, proto)
		}
		if len([]rune(m[3])) > 60 {
			return nil, galat(400, "keterangan port %d terlalu panjang, paling banyak 60 huruf", n)
		}
		out = append(out, PortBuka{Port: n, Proto: proto, Ket: m[3]})
	}
	return out, nil
}

// opsFirewall: firewall_lihat (GET /firewall) dan firewall_setel (PUT /firewall).
func (p *Panel) opsFirewall() []*Operasi {
	return []*Operasi{
		{ID: "firewall_lihat", Judul: "Lihat firewall", Metode: "GET", Jalur: "/firewall", Izin: IzinBaca,
			Ket: "Setelan firewall, port yang terbuka (terbuka), dan port yang dipakai program tetapi tidak dibuka (lain).",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				s := p.setelanFirewall()
				tambahan, terbuka := []map[string]any{}, p.portTerbuka(s)
				for _, x := range s.Tambahan {
					tambahan = append(tambahan, map[string]any{"port": x.Port, "proto": x.Proto, "ket": x.Ket})
				}
				buka := []map[string]any{}
				for _, x := range terbuka {
					buka = append(buka, map[string]any{"port": x.Port, "proto": x.Proto, "ket": x.Ket, "asal": x.Asal})
				}
				return map[string]any{"aktif": p.modulAktif("firewall"), "sumber": s.Sumber, "otomatis": s.Otomatis, "jaga_ssh": s.JagaSSH,
					"tambahan": tambahan, "terbuka": buka, "lain": p.portLain(ctx, terbuka)}, nil
			}},
		{ID: "firewall_setel", Judul: "Atur firewall", Metode: "PUT", Jalur: "/firewall", Izin: IzinPenuh,
			Ket: "Mengatur port yang bisa dimasuki dari jaringan. Yang tidak disebut tidak berubah. Port panel dan SSH selalu terbuka. Bisa diatur sebelum firewall dinyalakan.",
			Param: []Param{
				{Nama: "sumber", Jenis: "string", Ket: "Siapa yang boleh masuk ke port yang terbuka. rumah: hanya jaringan rumah. semua: dari mana saja", Pilihan: []string{sumberRumah, sumberSemua}},
				{Nama: "otomatis", Jenis: "boolean", Ket: "Port aplikasi dan database di panel ikut dibuka sendiri"},
				{Nama: "jaga_ssh", Jenis: "boolean", Ket: "Alamat dari internet yang berkali-kali mencoba SSH diblokir satu jam"},
				{Nama: "tambahan", Jenis: "daftar", Ket: "Seluruh port lain yang dibuka, paling banyak 40, misalnya 445/tcp Samba atau 53/udp. Daftar ini menggantikan yang lama"},
			},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				var tambahan []PortBuka
				_, gantiTambahan := a["tambahan"]
				if gantiTambahan {
					var err error
					if tambahan, err = bacaTambahan(a.L("tambahan")); err != nil {
						return nil, err
					}
				}
				if err := p.simpan.Ubah(func(d *Data) error {
					s := cmp.Or(d.Firewall, &SetelanFirewall{Sumber: sumberRumah, Otomatis: true, JagaSSH: true})
					s.Sumber = cmp.Or(a.S("sumber"), s.Sumber)
					if _, ada := a["otomatis"]; ada {
						s.Otomatis = a.B("otomatis")
					}
					if _, ada := a["jaga_ssh"]; ada {
						s.JagaSSH = a.B("jaga_ssh")
					}
					if gantiTambahan {
						s.Tambahan = tambahan
					}
					if err := p.firewallMengunci(ctx, s); err != nil {
						return err
					}
					d.Firewall = s
					return nil
				}); err != nil {
					return nil, err
				}
				if !p.modulAktif("firewall") {
					return beres("Setelan firewall disimpan, dan berlaku setelah bagian Firewall dinyalakan"), nil
				}
				p.muatFirewall(ctx)
				p.fw.mu.Lock()
				defer p.fw.mu.Unlock()
				if p.fw.gagal {
					return beres("Setelan firewall disimpan, tetapi aturannya belum bisa dimuat. Panel mencoba lagi sendiri tiap menit"), nil
				}
				return beres("Setelan firewall disimpan"), nil
			}},
	}
}

// ---- port yang dipakai program lain ----

// pendengar adalah satu port yang sedang ditunggui sebuah program.
type pendengar struct {
	Proto  string
	Alamat netip.Addr
	Port   int
	UID    string
	inode  string
}

// uraiSoket membaca isi /proc/net/tcp, tcp6, udp, atau udp6. Hanya port yang menunggu tamu yang diambil.
func uraiSoket(proto, isi string) []pendengar {
	out := []pendengar{}
	for _, l := range strings.Split(isi, "\n") {
		k := strings.Fields(l)
		if len(k) < 10 || k[3] != map[string]string{"tcp": "0A", "udp": "07"}[proto] {
			continue
		}
		h, port, _ := strings.Cut(k[1], ":")
		n, err := strconv.ParseUint(port, 16, 16)
		b := make([]byte, len(h)/2)
		for i := range b { // tiap 4 bita tertulis terbalik
			x, e := strconv.ParseUint(h[i*2:i*2+2], 16, 8)
			err = errors.Join(err, e)
			if j := i ^ 3; j < len(b) {
				b[j] = byte(x)
			}
		}
		ip, ok := netip.AddrFromSlice(b)
		if err != nil || !ok || n == 0 {
			continue
		}
		out = append(out, pendengar{proto, ip.Unmap(), int(n), k[7], k[9]})
	}
	return out
}

// namaPort dipakai kalau nama programnya tidak bisa diketahui dari dalam kotak pasir panel.
var namaPort = map[int]string{21: "FTP", 53: "DNS", 80: "situs web", 111: "NFS", 137: "Samba", 138: "Samba", 139: "Samba", 443: "situs web",
	445: "Samba", 631: "printer", 1883: "MQTT", 2049: "NFS", 51820: "WireGuard"}

// portLain memberi port yang ditunggui program untuk perangkat lain, tetapi tidak ada di daftar terbuka.
func (p *Panel) portLain(ctx context.Context, terbuka []PortBuka) []map[string]any {
	if p.demo {
		return []map[string]any{{"port": 445, "proto": "tcp", "program": "smbd"}, {"port": 1883, "proto": "tcp", "program": "mosquitto"}}
	}
	lewat := map[string]bool{"tcp/5355": true, "udp/5355": true, "udp/5353": true, "udp/68": true, "udp/546": true} // selalu diterima
	for _, x := range terbuka {
		lewat[x.Proto+"/"+strconv.Itoa(x.Port)] = true
	}
	if l, err := p.wadahAda(ctx); err == nil { // port container diteruskan kernel, jadi tidak ikut tertutup
		for _, c := range l {
			for _, s := range c.Port {
				if port, tujuan, ok := strings.Cut(s, ":"); ok {
					_, proto, _ := strings.Cut(tujuan, "/")
					lewat[proto+"/"+port] = true
				}
			}
		}
	}
	return susunLain(semuaPendengar(), lewat, programSoket())
}

func susunLain(l []pendengar, lewat map[string]bool, program map[string]string) []map[string]any {
	ada := map[string]map[string]any{}
	for _, x := range l {
		k := x.Proto + "/" + strconv.Itoa(x.Port)
		// Port udp yang tinggi hampir selalu port keluar sementara, bukan layanan.
		if x.Alamat.IsLoopback() || lewat[k] || ada[k] != nil || x.Proto == "udp" && x.Port >= 32768 && namaPort[x.Port] == "" {
			continue
		}
		ada[k] = map[string]any{"port": x.Port, "proto": x.Proto, "program": cmp.Or(program[x.inode], namaPort[x.Port], namaUID(x.UID))}
	}
	out := slices.AppendSeq([]map[string]any{}, maps.Values(ada)) // daftar kosong, bukan null
	slices.SortFunc(out, func(a, b map[string]any) int {
		return cmp.Or(cmp.Compare(a["port"].(int), b["port"].(int)), cmp.Compare(a["proto"].(string), b["proto"].(string)))
	})
	return out
}

// ---- port SSH ----

// portSSH membaca port SSH dari setelannya, tanpa menjalankan sshd: saat STB baru menyala sshd belum jalan. Bawaannya 22.
func portSSH(akar string) []int {
	out := []int{}
	tambah := func(s string) {
		if n, err := strconv.Atoi(s); err == nil && n > 0 && n < 65536 && !slices.Contains(out, n) && len(out) < 20 {
			out = append(out, n)
		}
	}
	dariAlamat := func(s string) { // 2222, 0.0.0.0:2222, atau [::]:2222
		if _, port, err := net.SplitHostPort(s); err == nil {
			s = port
		}
		tambah(s)
	}
	folder := filepath.Join(akar, "etc/ssh")
	adaPort := false
	var baca func(f string, dalam int)
	baca = func(f string, dalam int) {
		for _, l := range barisSetelan(f) {
			k := strings.Fields(strings.Replace(l, "=", " ", 1))
			if len(k) < 2 {
				continue
			}
			nilai := strings.Trim(k[1], `"`)
			switch strings.ToLower(k[0]) {
			case "port":
				adaPort = true
				tambah(nilai)
			case "listenaddress":
				if _, port, err := net.SplitHostPort(nilai); err == nil {
					tambah(port)
				}
			case "include":
				for _, pola := range k[1:] {
					if pola = strings.Trim(pola, `"`); strings.HasPrefix(pola, "/") {
						pola = filepath.Join(akar, pola)
					} else {
						pola = filepath.Join(folder, pola)
					}
					l, _ := filepath.Glob(pola)
					for _, x := range l {
						if dalam < 4 {
							baca(x, dalam+1)
						}
					}
				}
			}
		}
	}
	baca(filepath.Join(folder, "sshd_config"), 0)
	if !adaPort {
		tambah("22")
	}
	// SSH bisa juga dibukakan systemd lewat ssh.socket. Port di sshd_config lalu tidak dipakai.
	sistem := filepath.Join(akar, "etc/systemd/system")
	if _, err := os.Lstat(filepath.Join(sistem, "sockets.target.wants/ssh.socket")); err == nil {
		l, _ := filepath.Glob(filepath.Join(sistem, "ssh.socket.d/*.conf"))
		for _, f := range append(l, filepath.Join(sistem, "ssh.socket"), filepath.Join(akar, "usr/lib/systemd/system/ssh.socket")) {
			for _, b := range barisSetelan(f) {
				if k, v, _ := strings.Cut(b, "="); strings.TrimSpace(k) == "ListenStream" {
					dariAlamat(strings.TrimSpace(v))
				}
			}
		}
	}
	return out
}

func barisSetelan(f string) []string {
	b, err := os.Open(f)
	if err != nil {
		return nil
	}
	defer b.Close()
	isi, _ := io.ReadAll(io.LimitReader(b, 256<<10))
	out := []string{}
	for _, l := range strings.Split(string(isi), "\n") {
		if l = strings.TrimSpace(l); l != "" && l[0] != '#' {
			out = append(out, l)
		}
	}
	return out
}

// ---- sisi root ----

// firewallRoot dijalankan azzurafirewall.service sebagai root: kata "nyala" memasang aturan, "mati" mencabutnya.
func firewallRoot(folder, kata string) error {
	naskah := cabutFirewall
	if kata == "nyala" {
		isi, err := bacaFirewall(filepath.Join(folder, berkasFirewall))
		if err != nil { // lebih baik terlalu rapat daripada tanpa firewall, asalkan panel dan SSH tetap bisa dibuka
			fmt.Println("daftar port tidak bisa dipakai, memakai bawaan yang aman:", err)
			isi = &isiFirewall{Sumber: sumberRumah, JagaSSH: true, Terbuka: []PortBuka{{Port: 8088, Proto: "tcp", Asal: "panel"}, {Port: 8443, Proto: "tcp", Asal: "panel"}}}
		}
		naskah = naskahFirewall(isi, append(portSSH("/"), portSSHJalan()...))
	}
	if _, err := jalankan(context.Background(), strings.NewReader(naskah), cariModul("firewall").program, "-f", "-"); err != nil {
		return fmt.Errorf("aturan firewall tidak bisa dipasang: %w", err)
	}
	return nil
}

// bacaFirewall memeriksa ulang semuanya: berkas ini ditulis panel, sedangkan yang membacanya root.
func bacaFirewall(berkas string) (*isiFirewall, error) {
	f, err := os.Open(berkas)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 256<<10))
	if err != nil {
		return nil, err
	}
	s := &isiFirewall{}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, err
	}
	if s.Sumber != sumberRumah && s.Sumber != sumberSemua {
		return nil, fmt.Errorf("sumber %q tidak dikenal", s.Sumber)
	}
	if len(s.Terbuka) > maksPortBuka || len(s.Jaringan6) > maksJaringan6 {
		return nil, errors.New("isinya terlalu banyak")
	}
	if s.Hotspot != "" && !polaAntarmuka.MatchString(s.Hotspot) {
		return nil, fmt.Errorf("antarmuka hotspot %q tidak sah", s.Hotspot)
	}
	for _, x := range s.Terbuka {
		if x.Port < 1 || x.Port > 65535 || x.Proto != "tcp" && x.Proto != "udp" {
			return nil, fmt.Errorf("port %d/%q tidak sah", x.Port, x.Proto)
		}
	}
	for i, x := range s.Jaringan6 {
		n, err := netip.ParsePrefix(x)
		if err != nil || !n.Addr().Is6() || n.Addr().Is4In6() || n.Bits() < 48 {
			return nil, fmt.Errorf("jaringan %q tidak sah", x)
		}
		s.Jaringan6[i] = n.Masked().String()
	}
	return s, nil
}

// Tabelnya disebut dulu supaya penghapusannya tidak gagal kalau belum ada.
const cabutFirewall = "table inet azzurapanel\ndelete table inet azzurapanel\n"

// naskahFirewall menyusun aturan nftables. Semuanya dipasang dalam satu langkah: berhasil seluruhnya atau tidak berubah.
func naskahFirewall(s *isiFirewall, ssh []int) string {
	tcp, udp, ssh := []int{}, []int{}, slices.Clone(ssh)
	for _, x := range s.Terbuka {
		if x.Proto == "udp" {
			udp = append(udp, x.Port)
			continue
		}
		tcp = append(tcp, x.Port)
		if x.Asal == "ssh" {
			ssh = append(ssh, x.Port)
		}
	}
	if len(ssh) == 0 {
		ssh = []int{22}
	}
	tcp = append(tcp, ssh...)

	var b strings.Builder
	baris := func(l ...string) {
		for _, x := range l {
			b.WriteString(x + "\n")
		}
	}
	b.WriteString(cabutFirewall)
	jaga := s.JagaSSH && s.Sumber == sumberSemua // dari luar rumah SSH hanya terbuka kalau sumbernya semua
	baris("table inet azzurapanel {",
		"	set rumah4 { type ipv4_addr; flags interval; elements = { "+strings.Join(rumah4, ", ")+" }; }",
		"	set rumah6 { type ipv6_addr; flags interval; auto-merge; elements = { "+strings.Join(slices.Concat(rumah6, s.Jaringan6), ", ")+" }; }")
	if jaga {
		for _, v := range []string{"4", "6"} {
			baris("	set coba"+v+" { type ipv"+v+"_addr; size 8192; flags dynamic,timeout; timeout 2m; }",
				"	set blokir"+v+" { type ipv"+v+"_addr; size 8192; flags dynamic,timeout; timeout 1h; }")
		}
	}
	baris("	chain terbuka {", "		tcp dport { "+daftarPort(tcp)+" } accept")
	if len(udp) > 0 {
		baris("		udp dport { " + daftarPort(udp) + " } accept")
	}
	baris("	}",
		"	chain dari_rumah {",
		"		udp dport { 5353, 5355 } accept", // supaya STB bisa ditemukan lewat namanya
		"		tcp dport 5355 accept",
		"		goto terbuka",
		"	}",
		"	chain input {",
		"		type filter hook input priority filter; policy drop;",
		`		iif "lo" accept`,
		"		ct state vmap { established : accept, related : accept, invalid : drop }",
		"		icmp type { destination-unreachable, time-exceeded, parameter-problem } accept",
		"		icmp type echo-request limit rate 20/second burst 40 packets accept",
		"		ip protocol igmp accept", // tanpa ini router berhenti meneruskan mDNS ke STB
		"		icmpv6 type { destination-unreachable, packet-too-big, time-exceeded, parameter-problem } accept",
		"		icmpv6 type { nd-router-solicit, nd-router-advert, nd-neighbor-solicit, nd-neighbor-advert } accept",
		"		icmpv6 type { mld-listener-query, mld-listener-report, mld-listener-done, mld2-listener-report } accept",
		"		icmpv6 type echo-request limit rate 20/second burst 40 packets accept",
		"		meta nfproto ipv4 udp dport 68 accept")
	if s.Hotspot != "" { // permintaan alamat pertama datang dari 0.0.0.0, jadi belum terhitung jaringan rumah
		baris(`		iifname "` + s.Hotspot + `" udp dport 67 accept`)
	}
	baris(
		"		ip6 saddr fe80::/10 udp dport 546 accept",
		`		iifname "podman*" meta l4proto { tcp, udp } th dport 53 accept`, // container mencari nama lewat DNS Podman di STB
		"		ip saddr @rumah4 goto dari_rumah",
		"		ip6 saddr @rumah6 goto dari_rumah")
	if jaga {
		baris("		ip saddr @blokir4 drop", "		ip6 saddr @blokir6 drop")
		for _, v := range []string{"4", "6"} {
			ip := map[string]string{"4": "ip", "6": "ip6"}[v]
			baris("		meta nfproto ipv" + v + " tcp dport { " + daftarPort(ssh) + " } ct state new update @coba" + v + " { " + ip +
				" saddr limit rate over 12/minute burst 12 packets } add @blokir" + v + " { " + ip + " saddr } drop")
		}
	}
	if s.Sumber == sumberSemua {
		baris("		goto terbuka")
	}
	baris("	}")
	if s.Sumber == sumberRumah { // port container tidak lewat chain input, melainkan diteruskan ke jaringan Podman
		baris("	chain forward {",
			"		type filter hook forward priority filter; policy accept;",
			`		oifname "podman*" ct state new ip saddr != @rumah4 drop`,
			`		oifname "podman*" ct state new ip6 saddr != @rumah6 drop`,
			"	}")
	}
	baris("}")
	return b.String()
}

func daftarPort(l []int) string {
	l = slices.Clone(l)
	slices.Sort(l)
	out := []string{}
	for _, n := range slices.Compact(l) {
		out = append(out, strconv.Itoa(n))
	}
	return strings.Join(out, ", ")
}
