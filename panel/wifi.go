package main

import (
	"bufio"
	"bytes"
	"context"
	kdf "crypto/pbkdf2"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// AzzWifi Manager (plugin jenis halaman, kunci "wifi") mengatur WiFi STB dalam dua mode:
//   - hotspot: STB memancarkan WiFi sendiri, supaya HP, tablet kasir, atau laptop bisa membuka aplikasi di STB
//     tanpa router. Internet STB boleh ikut dibagikan, boleh juga tidak;
//   - sambung: STB ikut jaringan WiFi yang sudah ada, sebagai cadangan kabel LAN.
//
// Seperti firewall, ada dua sisi. Panel berjalan di kotak pasir, jadi ia hanya menulis wifi.json. azzurawifi.service
// membacanya sebagai root, memeriksanya lagi, menyiapkan alamat dan DHCP lewat systemd-networkd, lalu berubah menjadi
// hostapd (hotspot) atau wpa_supplicant (sambung). Jadi selama WiFi menyala hanya ada satu proses kecil, dan selama
// mati tidak ada apa-apa. Kabel LAN (eth0) tidak pernah disentuh: berkas jaringannya hanya mencocokkan nama WiFi itu.
//
// Hotspot darurat (lihat jagaWifi) memakai jalur yang sama: kalau STB tidak dapat jaringan sama sekali, misalnya
// setelah dipindah ke tempat lain, panel menulis wifi.json berisi hotspot sementara supaya pemiliknya tetap bisa
// membuka panel dari HP dan memilih WiFi yang baru. Setelan yang tersimpan tidak diubah.
//
// Hotspot tanpa internet bisa menampilkan halaman sambutan sendiri (lihat sambutan.go). Untuk itu panel menjawab
// semua pertanyaan DNS dari perangkat di hotspot dengan alamat STB, lewat satu soket UDP yang hanya dibuka selama
// hotspot semacam itu menyala.

const (
	unitWifi       = "azzurawifi.service"
	unitPindaiWifi = "azzurawifi-pindai.service"
	berkasWifi     = "wifi.json"
	hasilPindai    = "/run/azzurapanel/wifi-pindai.json"
	portDNSWifi    = 5380 // DNS dari perangkat di hotspot dibelokkan ke sini
	maksKlienWifi  = 16
	wifiMati       = "mati"
	wifiHotspot    = "hotspot"
	wifiSambung    = "sambung"
	// Hotspot darurat dinyalakan setelah sekian menit tanpa jaringan. Selama hotspot itu tidak dipakai siapa pun,
	// WiFi yang tersimpan dicoba lagi tiap sekian menit: sesudah listrik padam, router sering lebih lambat menyala.
	menitTanpaJaringan = 2
	menitCobaSambung   = 10
	jedaDipakai        = 5 * time.Minute // hotspot darurat dianggap dipakai selama panelnya masih dibuka dari sana
)

var (
	// jaringanHotspot adalah alamat STB di hotspot. Sengaja di luar 192.168.x.x supaya tidak bentrok dengan router rumah.
	jaringanHotspot = netip.MustParsePrefix("10.77.0.1/24")
	polaAntarmuka   = regexp.MustCompile(`^wl[a-z0-9]{1,13}$`)
	polaKunciWifi   = regexp.MustCompile(`^[a-f0-9]{64}$`)
	// polaKeluar adalah kabel LAN, WiFi, dan modem USB. Yang lain, misalnya VPN, tetap punya alamat walau jaringannya putus.
	polaKeluar = regexp.MustCompile(`^(en|eth|wl|ww|usb|lan|wan)`)
)

func init() {
	daftarHalaman("wifi", "", func(p *Panel) []*Operasi { return p.opsWifi() })
	halamanMati["wifi"] = (*Panel).matikanWifi
}

// SetelanWifi disimpan di panel.json. Sandi tidak disimpan: yang disimpan kunci turunannya (PSK), yang hanya
// berlaku untuk nama WiFi itu.
type SetelanWifi struct {
	Mode         string          `json:"mode"` // mati, hotspot, sambung
	Antarmuka    string          `json:"antarmuka"`
	SSID         string          `json:"ssid,omitempty"`  // nama hotspot
	Kunci        string          `json:"kunci,omitempty"` // PSK hotspot, 64 huruf heksa
	Kanal        int             `json:"kanal,omitempty"`
	Internet     bool            `json:"internet,omitempty"`      // internet STB ikut dibagikan ke hotspot
	SSIDSambung  string          `json:"ssid_sambung,omitempty"`  // jaringan yang diikuti
	KunciSambung string          `json:"kunci_sambung,omitempty"` // kosong berarti jaringannya tanpa sandi
	Darurat      bool            `json:"darurat,omitempty"`       // hotspot menyala sendiri selama STB tidak dapat jaringan
	SandiAwal    string          `json:"sandi_awal,omitempty"`    // sandi hotspot buatan pemasang, sampai diganti pemilik
	Sambutan     SetelanSambutan `json:"sambutan"`
}

// isiWifi adalah isi wifi.json, dibaca sisi root.
type isiWifi struct {
	Mode         string `json:"mode"`
	Antarmuka    string `json:"antarmuka"`
	SSID         string `json:"ssid,omitempty"`
	Kunci        string `json:"kunci,omitempty"`
	Kanal        int    `json:"kanal,omitempty"`
	Internet     bool   `json:"internet,omitempty"`
	Portal       bool   `json:"portal,omitempty"` // DNS perangkat dibelokkan ke panel supaya halaman sambutan muncul sendiri
	PortPanel    int    `json:"port_panel,omitempty"`
	SSIDSambung  string `json:"ssid_sambung,omitempty"`
	KunciSambung string `json:"kunci_sambung,omitempty"`
	Darurat      bool   `json:"darurat,omitempty"` // ini hotspot darurat, bukan mode yang dipilih pemilik
}

// keadaanWifi adalah ingatan panel selama berjalan (field Panel.wifi).
type keadaanWifi struct {
	mu        sync.Mutex
	dns       net.PacketConn  // terbuka hanya selama hotspot dengan halaman sambutan menyala
	antarmuka func() []string // diganti saat uji. nil: antarmuka WiFi STB yang sebenarnya
	// tamu mencatat perangkat hotspot yang sudah melihat halaman sambutan. Setelah itu pemeriksaan jaringan dari
	// perangkatnya dijawab "beres", supaya HP tidak memutus WiFi yang memang tidak punya internet.
	tamu map[netip.Addr]time.Time

	jaga          sync.Mutex  // hanya satu yang boleh mengganti wifi.json dan memuat ulang layanannya
	darurat       bool        // wifi.json yang berlaku adalah hotspot darurat
	daruratDibaca bool        // darurat sudah dibaca dari wifi.json sejak panel mulai
	tanpa         int         // menit berturut-turut tanpa jaringan
	lama          int         // menit sejak hotspot darurat menyala
	warisan       bool        // hotspot darurat ini tertinggal dari sebelum panel atau STB dimulai ulang
	dipakai       time.Time   // terakhir kali panel dibuka lewat hotspot darurat
	jaringan      func() bool // diganti saat uji. nil: keadaan jaringan STB yang sebenarnya
}

// JaringanWifi adalah satu jaringan yang terlihat saat memindai.
type JaringanWifi struct {
	SSID   string `json:"ssid"`
	Sinyal int    `json:"sinyal"` // dBm, makin dekat ke 0 makin kuat
	Kanal  int    `json:"kanal"`
	Aman   bool   `json:"aman"` // memakai sandi
}

// KlienWifi adalah satu perangkat yang sedang memakai hotspot.
type KlienWifi struct {
	IP  string `json:"ip"`
	MAC string `json:"mac"`
}

func cekSSID(s string) error {
	if s == "" || len(s) > 32 || !utf8.ValidString(s) || strings.ContainsFunc(s, unicode.IsControl) || s != strings.TrimSpace(s) {
		return galat(400, "nama WiFi harus 1 sampai 32 huruf, tanpa spasi di awal atau akhir")
	}
	return nil
}

func cekSandiWifi(s string) error {
	if len(s) < 8 || len(s) > 63 || strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r > 0x7e }) {
		return galat(400, "sandi WiFi harus 8 sampai 63 huruf, angka, atau tanda baca biasa")
	}
	return nil
}

// kunciWifi menurunkan PSK WPA2 dari sandi dan nama WiFi, seperti yang dilakukan hostapd dan wpa_supplicant sendiri.
func kunciWifi(ssid, sandi string) string {
	k, err := kdf.Key(sha1.New, sandi, []byte(ssid), 4096, 32)
	if err != nil {
		return ""
	}
	return hex.EncodeToString(k)
}

func (p *Panel) setelanWifi() *SetelanWifi {
	if s := p.simpan.Lihat().Wifi; s != nil {
		salin := *s
		salin.Sambutan = s.Sambutan.salin()
		return &salin
	}
	return &SetelanWifi{Mode: wifiMati, Kanal: 6, Sambutan: sambutanBawaan()}
}

// portalWifi benar kalau perangkat di hotspot harus langsung disodori halaman sambutan.
func (s *SetelanWifi) portalWifi() bool {
	return s.Mode == wifiHotspot && !s.Internet && s.Sambutan.Aktif
}

func (s *SetelanWifi) isi(portPanel int) *isiWifi {
	return &isiWifi{Mode: s.Mode, Antarmuka: s.Antarmuka, SSID: s.SSID, Kunci: s.Kunci, Kanal: s.Kanal, Internet: s.Internet, Portal: s.portalWifi(),
		PortPanel: portPanel, SSIDSambung: s.SSIDSambung, KunciSambung: s.KunciSambung}
}

// periksa dipakai kedua sisi: panel sebelum menyimpan, dan root sebelum menjalankan.
func (s *isiWifi) periksa() error {
	if s.Mode == wifiMati {
		return nil
	}
	if !polaAntarmuka.MatchString(s.Antarmuka) {
		return fmt.Errorf("antarmuka WiFi %q tidak sah", potong(s.Antarmuka, 20))
	}
	switch s.Mode {
	case wifiHotspot:
		if err := cekSSID(s.SSID); err != nil {
			return err
		}
		if !polaKunciWifi.MatchString(s.Kunci) {
			return galat(400, "hotspot wajib memakai sandi")
		}
		if s.Kanal < 1 || s.Kanal > 11 {
			return galat(400, "kanal harus 1 sampai 11")
		}
		if s.PortPanel < 1 || s.PortPanel > 65535 {
			return errors.New("port panel tidak sah")
		}
	case wifiSambung:
		if err := cekSSID(s.SSIDSambung); err != nil {
			return err
		}
		if s.KunciSambung != "" && !polaKunciWifi.MatchString(s.KunciSambung) {
			return errors.New("kunci jaringan tidak sah")
		}
	default:
		return fmt.Errorf("mode %q tidak dikenal", potong(s.Mode, 20))
	}
	return nil
}

// naskahHostapd menyusun setelan hostapd. Nama WiFi dan kuncinya ditulis sebagai heksa, jadi isinya tidak bisa
// menyelipkan baris setelan lain.
func naskahHostapd(s *isiWifi) string {
	return strings.Join([]string{
		"interface=" + s.Antarmuka,
		"driver=nl80211",
		"ssid2=" + hex.EncodeToString([]byte(s.SSID)),
		"utf8_ssid=1",
		"country_code=ID",
		"hw_mode=g",
		"channel=" + strconv.Itoa(s.Kanal),
		"ieee80211n=1",
		"wmm_enabled=1",
		"auth_algs=1",
		"wpa=2",
		"wpa_key_mgmt=WPA-PSK",
		"rsn_pairwise=CCMP",
		"wpa_psk=" + s.Kunci,
		"max_num_sta=" + strconv.Itoa(maksKlienWifi),
		// Tahap jabat tangan sandi ikut dicatat, supaya sandi yang salah ketik kelihatan di catatan layanan.
		"logger_stdout=-1",
		"logger_stdout_level=1",
		"",
	}, "\n")
}

func naskahSupplicant(s *isiWifi) string {
	kunci := "	key_mgmt=NONE"
	if s.KunciSambung != "" {
		kunci = "	psk=" + s.KunciSambung
	}
	return strings.Join([]string{"country=ID", "network={", "	ssid=" + hex.EncodeToString([]byte(s.SSIDSambung)), "	scan_ssid=1", kunci, "}", ""}, "\n")
}

// naskahJaringan menyusun berkas systemd-networkd untuk antarmuka WiFi itu saja.
func naskahJaringan(s *isiWifi) string {
	l := []string{"# Dibuat AzzuraPanel (AzzWifi Manager). Hilang sendiri saat WiFi dimatikan.", "[Match]", "Name=" + s.Antarmuka, "", "[Link]", "RequiredForOnline=no", ""}
	if s.Mode == wifiSambung {
		// Metrik rutenya besar, supaya kabel LAN tetap jalur utama selama masih tersambung.
		return strings.Join(append(l, "[Network]", "DHCP=ipv4", "", "[DHCPv4]", "RouteMetric=600", ""), "\n")
	}
	l = append(l, "[Network]", "Address="+jaringanHotspot.String(), "DHCPServer=yes", "ConfigureWithoutCarrier=yes", "LinkLocalAddressing=no")
	if s.Internet {
		l = append(l, "IPMasquerade=ipv4")
	}
	l = append(l, "", "[DHCPServer]", "PoolOffset=20", "PoolSize=120", "EmitRouter=yes")
	switch {
	case s.Portal:
		l = append(l, "EmitDNS=yes", "DNS="+jaringanHotspot.Addr().String())
	case s.Internet:
		l = append(l, "EmitDNS=yes")
	default:
		l = append(l, "EmitDNS=no")
	}
	return strings.Join(append(l, ""), "\n")
}

// naskahBelok menyusun aturan nftables milik hotspot: http://<alamat STB>/ dibuka sebagai panel, dan kalau halaman
// sambutan dipakai, pertanyaan DNS perangkat dibelokkan ke panel. Tabelnya sendiri, tabel lain tidak disentuh.
func naskahBelok(s *isiWifi) string {
	l := []string{cabutBelok, "table ip azzurawifi {", "	chain masuk {", "		type nat hook prerouting priority dstnat; policy accept;",
		fmt.Sprintf(`		iifname "%s" ip daddr %s tcp dport 80 redirect to :%d`, s.Antarmuka, jaringanHotspot.Addr(), s.PortPanel)}
	if s.Portal {
		l = append(l, fmt.Sprintf(`		iifname "%s" udp dport 53 redirect to :%d`, s.Antarmuka, portDNSWifi))
	}
	// STB tidak melayani HTTPS di port 443. Ditolak terang-terangan supaya HP tidak menunggu sampai kehabisan waktu.
	l = append(l, "	}", "	chain tolak {", "		type filter hook input priority -10; policy accept;",
		fmt.Sprintf(`		iifname "%s" tcp dport 443 reject with tcp reset`, s.Antarmuka))
	return strings.Join(append(l, "	}", "}", ""), "\n")
}

const cabutBelok = "table ip azzurawifi\ndelete table ip azzurawifi"

// bacaWifi memeriksa ulang semuanya: berkas ini ditulis panel, sedangkan yang membacanya root.
func bacaWifi(berkas string) (*isiWifi, error) {
	b, err := os.ReadFile(berkas)
	if err != nil {
		return nil, err
	}
	if len(b) > 16<<10 {
		return nil, errors.New("isinya terlalu besar")
	}
	s := &isiWifi{}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, err
	}
	return s, s.periksa()
}

// uraiPindai membaca keluaran "iw dev <antarmuka> scan". Jaringan bernama sama digabung, yang terkuat di depan.
func uraiPindai(s string) []JaringanWifi {
	per := map[string]*JaringanWifi{}
	var kini *JaringanWifi
	simpan := func() {
		if kini == nil || kini.SSID == "" || !utf8.ValidString(kini.SSID) || strings.ContainsFunc(kini.SSID, unicode.IsControl) {
			return
		}
		if lama := per[kini.SSID]; lama == nil || kini.Sinyal > lama.Sinyal {
			per[kini.SSID] = kini
		}
	}
	b := bufio.NewScanner(strings.NewReader(s))
	for b.Scan() {
		l := b.Text()
		if strings.HasPrefix(l, "BSS ") {
			simpan()
			kini = &JaringanWifi{Sinyal: -100}
			continue
		}
		if kini == nil {
			continue
		}
		k, v, _ := strings.Cut(strings.TrimSpace(l), ":")
		v = strings.TrimSpace(v)
		switch k {
		case "SSID":
			kini.SSID = v
		case "signal":
			if f, err := strconv.ParseFloat(strings.TrimSuffix(v, " dBm"), 64); err == nil {
				kini.Sinyal = int(f)
			}
		case "freq":
			if f, err := strconv.ParseFloat(v, 64); err == nil && f >= 2412 && f <= 2484 {
				kini.Kanal = min(14, (int(f)-2407)/5)
			} else if err == nil && f >= 5000 {
				kini.Kanal = (int(f) - 5000) / 5
			}
		case "RSN", "WPA":
			kini.Aman = true
		case "capability":
			if strings.Contains(v, "Privacy") {
				kini.Aman = true
			}
		}
	}
	simpan()
	out := make([]JaringanWifi, 0, len(per))
	for _, x := range per {
		out = append(out, *x)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Sinyal > out[j].Sinyal || out[i].Sinyal == out[j].Sinyal && out[i].SSID < out[j].SSID
	})
	return out[:min(len(out), 40)]
}

// ---- sisi panel ----

// antarmukaWifi memberi nama antarmuka WiFi yang ada di STB.
func (p *Panel) antarmukaWifi() []string {
	if p.demo {
		return []string{"wlan0", "wlan1"}
	}
	if p.wifi.antarmuka != nil {
		return p.wifi.antarmuka()
	}
	out := []string{}
	l, _ := net.Interfaces()
	for _, x := range l {
		if polaAntarmuka.MatchString(x.Name) {
			out = append(out, x.Name)
		}
	}
	sort.Strings(out)
	return out
}

// keadaanAntarmuka membaca alamat antarmuka dan perangkat yang terlihat di sana, tanpa menjalankan program apa pun.
func (p *Panel) keadaanAntarmuka(s *SetelanWifi) (alamat []string, klien []KlienWifi) {
	alamat, klien = []string{}, []KlienWifi{}
	if s.Mode == wifiMati {
		return
	}
	if p.demo {
		if s.Mode == wifiHotspot {
			return []string{jaringanHotspot.Addr().String()}, []KlienWifi{{IP: "10.77.0.21", MAC: "02:00:5e:00:53:21"}, {IP: "10.77.0.22", MAC: "02:00:5e:00:53:22"}}
		}
		return []string{"192.0.2.77"}, klien
	}
	if a, err := net.InterfaceByName(s.Antarmuka); err == nil {
		l, _ := a.Addrs()
		for _, x := range l {
			if n, ok := x.(*net.IPNet); ok && n.IP.To4() != nil {
				alamat = append(alamat, n.IP.String())
			}
		}
	}
	if s.Mode == wifiHotspot {
		klien = p.klienHotspot(s.Antarmuka)
	}
	return
}

// uraiARP mengambil perangkat yang sudah dikenali kernel di satu antarmuka dari isi /proc/net/arp.
func uraiARP(s, antarmuka string) []KlienWifi {
	out := []KlienWifi{}
	for i, l := range strings.Split(s, "\n") {
		k := strings.Fields(l)
		if i == 0 || len(k) < 6 || k[5] != antarmuka || k[2] == "0x0" || k[3] == "00:00:00:00:00:00" {
			continue
		}
		if ip, err := netip.ParseAddr(k[0]); err == nil && jaringanHotspot.Masked().Contains(ip) {
			out = append(out, KlienWifi{IP: k[0], MAC: k[3]})
		}
	}
	return out
}

// dariHotspot benar kalau permintaan datang dari perangkat yang memakai hotspot STB.
func (p *Panel) dariHotspot(r *http.Request) bool {
	a, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !jaringanHotspot.Masked().Contains(a.Addr().Unmap()) || dariTunnel(r) {
		return false
	}
	if p.daruratMenyala() {
		// Di hotspot darurat tidak ada halaman sambutan: yang dibuka langsung panelnya.
		p.wifi.mu.Lock()
		p.wifi.dipakai = time.Now()
		p.wifi.mu.Unlock()
		return false
	}
	s := p.simpan.Lihat().Wifi
	return s != nil && s.Mode == wifiHotspot
}

// tulisWifi menaruh setelan untuk sisi root.
func (p *Panel) tulisWifi(s *isiWifi) error {
	b, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return err
	}
	if err := tulisUtuh(filepath.Join(p.folder, berkasWifi), b); err != nil {
		return fmt.Errorf("setelan WiFi gagal ditulis: %w", err)
	}
	k := &p.wifi
	k.mu.Lock()
	k.darurat, k.daruratDibaca, k.tanpa, k.lama, k.warisan, k.dipakai = s.Darurat, true, 0, 0, false, time.Time{}
	k.mu.Unlock()
	return nil
}

// daruratMenyala benar kalau yang sedang berlaku adalah hotspot darurat. Dibaca dari wifi.json sekali saja, supaya
// tetap benar setelah panel dimulai ulang di tengah keadaan darurat.
func (p *Panel) daruratMenyala() bool {
	k := &p.wifi
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.daruratDibaca {
		k.daruratDibaca = true
		if s, err := bacaWifi(filepath.Join(p.folder, berkasWifi)); err == nil {
			k.darurat, k.warisan = s.Darurat, s.Darurat
		}
	}
	return k.darurat
}

// antarmukaHotspot memberi antarmuka yang sedang memancarkan hotspot, biasa atau darurat. Kosong kalau tidak ada.
func (p *Panel) antarmukaHotspot() string {
	if s := p.simpan.Lihat().Wifi; s != nil && (s.Mode == wifiHotspot || p.daruratMenyala()) {
		return s.Antarmuka
	}
	return ""
}

// adaJaringan benar kalau STB punya alamat IPv4 di kabel LAN atau di WiFi yang diikutinya. Alamat hotspot sendiri
// dan jaringan container tidak dihitung.
func (p *Panel) adaJaringan() bool {
	if p.wifi.jaringan != nil {
		return p.wifi.jaringan()
	}
	l, _ := net.Interfaces()
	for _, x := range l {
		if x.Flags&net.FlagUp == 0 || x.Flags&net.FlagRunning == 0 || !polaKeluar.MatchString(x.Name) {
			continue
		}
		al, _ := x.Addrs()
		for _, a := range al {
			if n, err := netip.ParsePrefix(a.String()); err == nil && n.Addr().Is4() && n.Addr().IsGlobalUnicast() && !jaringanHotspot.Masked().Contains(n.Addr()) {
				return true
			}
		}
	}
	return false
}

// jagaWifi dipanggil tiap menit. Selama pilihan hotspot darurat menyala, ia menyalakan hotspot itu setelah STB
// beberapa menit tanpa jaringan dan mematikannya lagi begitu jaringan kembali. Tidak ada proses atau pengatur waktu
// tambahan: pemeriksaannya hanya membaca daftar antarmuka.
func (p *Panel) jagaWifi(ctx context.Context) {
	k := &p.wifi
	if p.demo || !k.jaga.TryLock() {
		return
	}
	defer k.jaga.Unlock()
	s, aktif := p.simpan.Lihat().Wifi, p.daruratMenyala()
	if s == nil || !s.Darurat || s.Mode == wifiHotspot {
		if aktif {
			p.akhiriDarurat(ctx, "pilihannya dimatikan")
		}
		return
	}
	ada := p.adaJaringan()
	k.mu.Lock()
	if k.tanpa++; ada {
		k.tanpa = 0
	}
	if aktif {
		k.lama++
	}
	tanpa, cobaLagi := k.tanpa, (k.warisan || s.Mode == wifiSambung && k.lama >= menitCobaSambung) && time.Since(k.dipakai) > jedaDipakai
	k.mu.Unlock()
	switch {
	case !aktif && tanpa >= menitTanpaJaringan:
		if err := p.pancarkanDarurat(ctx, s); err != nil {
			log.Print("hotspot darurat tidak menyala: ", err)
			return
		}
		log.Printf("STB tidak dapat jaringan, hotspot darurat %q dinyalakan di %s", s.SSID, s.Antarmuka)
		p.segarkanFirewall(ctx)
	case aktif && ada:
		p.akhiriDarurat(ctx, "STB sudah dapat jaringan lagi")
	case aktif && cobaLagi:
		p.akhiriDarurat(ctx, "jaringan yang tersimpan dicoba lagi")
	}
}

// pancarkanDarurat menyalakan hotspot darurat, atau memuat ulang yang sedang menyala. p.wifi.jaga harus dipegang.
func (p *Panel) pancarkanDarurat(ctx context.Context, s *SetelanWifi) error {
	isi := s.isi(cmpNol(p.port, 8088))
	isi.Mode, isi.Internet, isi.Portal, isi.Darurat = wifiHotspot, false, false, true
	if err := errorPertama(isi.periksa(), p.tulisWifi(isi)); err != nil {
		return err
	}
	return p.muatWifi(ctx, true)
}

// akhiriDarurat mengembalikan WiFi ke setelan yang dipilih pemilik.
func (p *Panel) akhiriDarurat(ctx context.Context, sebab string) {
	s := p.setelanWifi()
	if err := errorPertama(p.tulisWifi(s.isi(cmpNol(p.port, 8088))), p.muatWifi(ctx, s.Mode != wifiMati)); err != nil {
		log.Print("hotspot darurat tidak bisa dimatikan: ", err)
		return
	}
	log.Print("hotspot darurat dimatikan: ", sebab)
	p.segarkanFirewall(ctx)
}

// muatWifi menjalankan layanan WiFi dengan wifi.json yang baru, atau menghentikannya. Layanannya tidak dibuat ikut
// menyala saat STB menyala: itu hanya untuk mode yang dipilih pemilik.
func (p *Panel) muatWifi(ctx context.Context, nyala bool) error {
	p.kunciModul.Lock()
	defer p.kunciModul.Unlock()
	if nyala {
		return p.mesinPlugin.Segarkan(ctx, unitWifi, true)
	}
	return p.mesinPlugin.Unit(ctx, []string{unitWifi}, false)
}

// klienHotspot memberi perangkat yang sedang memakai hotspot di antarmuka itu.
func (p *Panel) klienHotspot(antarmuka string) []KlienWifi {
	b, _ := os.ReadFile("/proc/net/arp")
	return uraiARP(string(b), antarmuka)
}

// terapkanWifi menyimpan setelan lalu menyalakan, memuat ulang, atau mematikan layanannya.
// Paket hostapd dipasang dulu kalau belum ada.
func (p *Panel) terapkanWifi(ctx context.Context, s *SetelanWifi, lapor func(string)) error {
	if err := s.isi(cmpNol(p.port, 8088)).periksa(); err != nil {
		return err
	}
	p.wifi.jaga.Lock() // penjaga hotspot darurat tidak boleh menimpa wifi.json di tengah jalan
	defer p.wifi.jaga.Unlock()
	darurat := p.daruratMenyala()
	if err := errorPertama(p.tulisWifi(s.isi(cmpNol(p.port, 8088))), p.simpan.Ubah(func(d *Data) error { d.Wifi = s; return nil })); err != nil {
		return err
	}
	defer p.aturDNSWifi()
	p.kunciModul.Lock()
	defer p.kunciModul.Unlock()
	if s.Mode == wifiMati {
		lapor("Mematikan WiFi")
		if err := p.mesinPlugin.Unit(ctx, []string{unitWifi}, false); err != nil {
			return err
		}
		return p.simpan.Ubah(func(d *Data) error {
			d.ModulNyala = slices.DeleteFunc(d.ModulNyala, func(x string) bool { return x == "wifi" })
			return nil
		})
	}
	if !p.modulAktif("wifi") {
		if err := p.nyalakanModul(ctx, []string{"wifi"}, lapor); err != nil || !darurat {
			return err
		}
		// Layanannya sudah jalan sebagai hotspot darurat, jadi harus dimuat ulang supaya memakai setelan yang baru.
	}
	lapor("Memuat ulang WiFi")
	return p.mesinPlugin.Segarkan(ctx, unitWifi, true)
}

// matikanWifi dipanggil saat plugin AzzWifi Manager dimatikan atau dihapus: tidak boleh ada pemancar yang tertinggal
// menyala tanpa halaman untuk mengaturnya.
func (p *Panel) matikanWifi(ctx context.Context, lapor func(string)) error {
	s := p.setelanWifi()
	if s.Mode == wifiMati && !s.Darurat {
		return nil
	}
	s.Mode, s.Darurat = wifiMati, false
	return p.terapkanWifi(ctx, s, lapor)
}

// aturDNSWifi membuka atau menutup soket DNS halaman sambutan sesuai setelan. Dipanggil setelah setelan berubah dan
// tiap menit, karena alamat hotspot baru ada beberapa detik setelah pemancarnya menyala.
func (p *Panel) aturDNSWifi() {
	s := p.simpan.Lihat().Wifi
	mau := s != nil && s.portalWifi() && !p.demo && wifiOtomatis
	k := &p.wifi
	k.mu.Lock()
	defer k.mu.Unlock()
	if !mau {
		if k.dns != nil {
			k.dns.Close()
			k.dns = nil
		}
		return
	}
	if k.dns != nil {
		return
	}
	c, err := net.ListenPacket("udp4", netip.AddrPortFrom(jaringanHotspot.Addr(), portDNSWifi).String())
	if err != nil {
		return // alamat hotspot belum ada. Dicoba lagi di menit berikutnya
	}
	k.dns = c
	go layaniDNSWifi(c, jaringanHotspot.Addr())
}

// wifiOtomatis dimatikan saat uji, supaya uji tidak membuka soket di komputer yang menjalankannya.
var wifiOtomatis = true

// tungguDNSWifi mencoba membuka soket DNS sampai alamat hotspot muncul, paling lama sepuluh detik.
func (p *Panel) tungguDNSWifi(ctx context.Context) {
	for i := 0; i < 10 && ctx.Err() == nil; i++ {
		p.aturDNSWifi()
		p.wifi.mu.Lock()
		ada := p.wifi.dns != nil
		p.wifi.mu.Unlock()
		if s := p.simpan.Lihat().Wifi; ada || s == nil || !s.portalWifi() || p.demo || !wifiOtomatis {
			return
		}
		tidur(ctx, time.Second)
	}
}

// layaniDNSWifi menjawab tiap pertanyaan alamat IPv4 dengan alamat STB, sampai soketnya ditutup.
func layaniDNSWifi(c net.PacketConn, alamat netip.Addr) {
	b := make([]byte, 512)
	for {
		n, dari, err := c.ReadFrom(b)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			log.Print("DNS hotspot berhenti: ", err)
			return
		}
		if j := jawabDNS(b[:n], alamat); j != nil {
			_, _ = c.WriteTo(j, dari)
		}
	}
}

// jawabDNS menyusun jawaban untuk satu pertanyaan DNS. Pertanyaan A dijawab dengan alamat itu; jenis lain dijawab
// kosong, supaya perangkat tidak menunggu.
func jawabDNS(q []byte, alamat netip.Addr) []byte {
	if len(q) < 17 || q[2]&0x80 != 0 || q[4] != 0 || q[5] != 1 { // bukan pertanyaan, atau bukan tepat satu pertanyaan
		return nil
	}
	i := 12
	for i < len(q) && q[i] != 0 {
		if q[i]&0xc0 != 0 {
			return nil
		}
		i += int(q[i]) + 1
	}
	if i+5 > len(q) {
		return nil
	}
	akhir := i + 5
	jenis, kelas := int(q[i+1])<<8|int(q[i+2]), int(q[i+3])<<8|int(q[i+4])
	j := bytes.Clone(q[:akhir])
	j[2], j[3] = 0x84|q[2]&0x01, 0 // jawaban, berwenang, tanpa galat
	j[6], j[7], j[8], j[9], j[10], j[11] = 0, 0, 0, 0, 0, 0
	if jenis == 1 && kelas == 1 {
		j[7] = 1
		ip := alamat.As4()
		j = append(j, 0xc0, 12, 0, 1, 0, 1, 0, 0, 0, 10, 0, 4, ip[0], ip[1], ip[2], ip[3])
	}
	return j
}

// pindaiWifi meminta sisi root memindai jaringan di sekitar, lalu membaca hasilnya.
func (p *Panel) pindaiWifi(ctx context.Context) ([]JaringanWifi, error) {
	if p.demo {
		return []JaringanWifi{{SSID: "Rumah-Contoh", Sinyal: -48, Kanal: 6, Aman: true}, {SSID: "Warung Sebelah", Sinyal: -71, Kanal: 11, Aman: true}, {SSID: "Tamu", Sinyal: -80, Kanal: 1}}, nil
	}
	if len(p.antarmukaWifi()) == 0 {
		return nil, galat(409, "STB ini tidak punya WiFi")
	}
	c, batal := context.WithTimeout(ctx, 40*time.Second)
	defer batal()
	err := p.mesinPlugin.Segarkan(c, unitPindaiWifi, true)
	b, _ := os.ReadFile(hasilPindai)
	if sebab, ada := strings.CutPrefix(strings.TrimSpace(string(b)), "GAGAL: "); ada {
		return nil, galat(502, "%s", potong(sebab, 300))
	}
	if err != nil {
		return nil, err
	}
	var hasil struct {
		Jaringan []JaringanWifi `json:"jaringan"`
	}
	if err := json.Unmarshal(b, &hasil); err != nil {
		return nil, galat(502, "hasil pemindaian tidak terbaca")
	}
	return hasil.Jaringan, nil
}

func (p *Panel) lihatWifi() map[string]any {
	s := p.setelanWifi()
	darurat, berlaku := p.daruratMenyala() && s.Mode != wifiHotspot, *s
	if darurat {
		berlaku.Mode = wifiHotspot
	}
	alamat, klien := p.keadaanAntarmuka(&berlaku)
	terpasang, _ := p.mesinPlugin.Modul(cariModul("wifi"))
	return map[string]any{"mode": s.Mode, "darurat": s.Darurat, "darurat_menyala": darurat, "antarmuka": s.Antarmuka, "pilihan_antarmuka": p.antarmukaWifi(), "terpasang": terpasang,
		"ssid": s.SSID, "ada_sandi": s.Kunci != "", "kanal": cmpNol(s.Kanal, 6), "internet": s.Internet,
		"ssid_sambung": s.SSIDSambung, "ada_sandi_sambung": s.KunciSambung != "",
		"alamat": alamat, "klien": klien, "alamat_hotspot": jaringanHotspot.Addr().String(), "port_panel": p.port,
		"sambutan": s.Sambutan, "pilihan_sambutan": pilihanSambutan(), "portal": s.portalWifi(), "gambar": p.gambarSambutan()}
}

func cmpNol(n, lain int) int {
	if n == 0 {
		return lain
	}
	return n
}

// aturJaringanWifi mengisi nama dan kunci satu jaringan dari isian "ssid" dan "sandi". Kuncinya terikat ke nama,
// jadi nama baru butuh sandi lagi. boleh berarti jaringannya boleh tanpa sandi.
func aturJaringanWifi(a Arg, nama, kunci *string, boleh bool) error {
	ssid, sandi := cmpKosong(a.S("ssid"), *nama), a.S("sandi")
	if err := cekSSID(ssid); err != nil {
		return err
	}
	switch {
	case sandi != "":
		if err := cekSandiWifi(sandi); err != nil {
			return err
		}
		*kunci = kunciWifi(ssid, sandi)
	case boleh && a.B("tanpa_sandi"):
		*kunci = ""
	case ssid != *nama || *kunci == "" && !boleh:
		return galat(400, "isi sandi WiFi-nya")
	}
	*nama = ssid
	return nil
}

// aturHotspot mengisi nama dan sandi hotspot. Sandi buatan pemasang dilupakan begitu diganti.
func (s *SetelanWifi) aturHotspot(a Arg) error {
	lama := s.Kunci
	if err := aturJaringanWifi(a, &s.SSID, &s.Kunci, false); err != nil {
		return err
	}
	if s.Kunci != lama {
		s.SandiAwal = ""
	}
	return nil
}

// pilihAntarmukaWifi memberi antarmuka yang diminta, yang tersimpan, atau yang pertama ada.
func (p *Panel) pilihAntarmukaWifi(a Arg, tersimpan string) (string, error) {
	ada := p.antarmukaWifi()
	if len(ada) == 0 {
		return "", galat(409, "STB ini tidak punya WiFi")
	}
	pilihan := cmpKosong(a.S("antarmuka"), cmpKosong(tersimpan, ada[0]))
	if !slices.Contains(ada, pilihan) {
		return "", galat(400, "antarmuka %s tidak ada. Yang ada: %s", pilihan, strings.Join(ada, ", "))
	}
	return pilihan, nil
}

// siapkanPaketWifi memasang hostapd tanpa membiarkan layanannya menyala.
func (p *Panel) siapkanPaketWifi(ctx context.Context, s *SetelanWifi, lapor func(string)) error {
	if err := p.tulisWifi(s.isi(cmpNol(p.port, 8088))); err != nil {
		return err
	}
	p.kunciModul.Lock()
	err := p.mesinPlugin.Pasang(ctx, []string{"wifi"}, lapor)
	p.kunciModul.Unlock()
	if err != nil || s.Mode != wifiMati {
		return err
	}
	return p.muatWifi(ctx, false)
}

// siapkanWifiAwal dipanggil pemasang (azzurapanel wifi siapkan) di pemasangan pertama, sebelum panel dijalankan:
// hotspot darurat langsung siaga dengan nama dan sandi acak, dan halaman WiFi sudah ada di panel. Setelan yang sudah
// ada tidak pernah ditimpa.
func siapkanWifiAwal(folder string, antarmuka []string) (*SetelanWifi, error) {
	if len(antarmuka) == 0 {
		return nil, errors.New("STB ini tidak punya WiFi")
	}
	simpan, err := bukaSimpanan(folder)
	if err != nil {
		return nil, err
	}
	if simpan.Lihat().Wifi != nil {
		return nil, errors.New("WiFi sudah pernah diatur")
	}
	p := &Panel{alat: alat{sistem: &sistemAsli{akar: "/"}}, folder: folder, simpan: simpan}
	katalog := p.katalogBawaan()
	i := slices.IndexFunc(katalog, func(m Manifes) bool { return m.Jenis == "halaman" && m.Halaman == "wifi" })
	if i < 0 {
		return nil, errors.New("plugin WiFi tidak ada di katalog")
	}
	s := p.setelanWifi()
	s.Darurat, s.Antarmuka, s.SSID, s.SandiAwal = true, antarmuka[0], "AzzuraPanel-"+angkaAcak(4), sandiAcak(10)
	s.Kunci = kunciWifi(s.SSID, s.SandiAwal)
	kini := time.Now()
	return s, errorPertama(p.simpanPlugin(&PluginTerpasang{Manifes: katalog[i], Setelan: map[string]string{}, Aktif: true, Dipasang: kini, Diperbarui: kini}),
		simpan.Ubah(func(d *Data) error { d.Wifi = s; return nil }))
}

// aturDarurat menyalakan atau mematikan pilihan hotspot darurat.
func (p *Panel) aturDarurat(ctx context.Context, s *SetelanWifi, lapor func(string)) (any, error) {
	if terpasang, _ := p.mesinPlugin.Modul(cariModul("wifi")); s.Darurat && !terpasang {
		// Paketnya harus sudah ada sebelum jaringan hilang. Layanannya baru dijalankan saat diperlukan.
		if err := p.siapkanPaketWifi(ctx, s, lapor); err != nil {
			return nil, err
		}
	}
	if s.Mode == wifiHotspot { // nama atau sandinya bisa berubah, jadi hotspot yang sedang menyala dimuat ulang
		if err := p.terapkanWifi(ctx, s, lapor); err != nil {
			return nil, err
		}
	} else if err := p.simpan.Ubah(func(d *Data) error { d.Wifi = s; return nil }); err != nil {
		return nil, err
	}
	if !s.Darurat {
		p.jagaWifi(ctx) // hotspot darurat yang sedang menyala langsung dimatikan
		return beres("Hotspot darurat dimatikan"), nil
	}
	p.wifi.jaga.Lock()
	defer p.wifi.jaga.Unlock()
	if p.daruratMenyala() { // sedang dipancarkan, jadi nama dan sandi yang baru langsung dipakai
		if err := p.pancarkanDarurat(ctx, s); err != nil {
			return nil, err
		}
	}
	return beres("Hotspot darurat siaga. Kalau STB tidak dapat jaringan selama %d menit, WiFi %s menyala sendiri dan panel bisa dibuka di http://%s", menitTanpaJaringan, s.SSID, jaringanHotspot.Addr()), nil
}

// opsWifi: wifi_lihat, wifi_setel, wifi_darurat, wifi_pindai, wifi_sambutan, dan wifi_gambar_hapus.
func (p *Panel) opsWifi() []*Operasi {
	return []*Operasi{
		{ID: "wifi_lihat", Judul: "Keadaan WiFi", Metode: "GET", Jalur: "/wifi", Izin: IzinBaca,
			Ket: "Mode WiFi STB (mati, hotspot, atau sambung), setelannya, alamatnya, perangkat yang sedang memakai hotspot, dan isi halaman sambutan. Sandi yang dibuat pemilik tidak pernah ditampilkan. Yang tampil hanya sandi awal hotspot buatan pemasang (sandi_awal), selama belum diganti, dan hanya untuk yang berizin kelola. Butuh plugin AzzWifi Manager yang aktif.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				d := p.lihatWifi()
				if o, _ := ctx.Value(kunciPemanggil{}).(*Pelaku); o != nil && o.Izin >= IzinKelola {
					d["sandi_awal"] = p.setelanWifi().SandiAwal
				}
				return d, nil
			}},
		{ID: "wifi_setel", Judul: "Atur WiFi", Metode: "PUT", Jalur: "/wifi", Izin: IzinKelola,
			Ket: "Memilih mode WiFi. hotspot: STB memancarkan WiFi sendiri di alamat " + jaringanHotspot.Addr().String() + ", supaya perangkat lain bisa membuka aplikasi di STB tanpa router. sambung: STB ikut jaringan WiFi yang ada. mati: WiFi dimatikan dan tidak ada proses yang tinggal. Kabel LAN tidak pernah diubah. Paket hostapd dipasang saat pertama kali dipakai. Berjalan sebagai tugas.",
			Param: []Param{
				{Nama: "mode", Jenis: "string", Ket: "mati, hotspot, atau sambung", Wajib: true, Pilihan: []string{wifiMati, wifiHotspot, wifiSambung}},
				{Nama: "antarmuka", Jenis: "string", Ket: "Antarmuka WiFi dari wifi_lihat, misalnya wlan0. Kosong berarti yang pertama", Pola: polaAntarmuka, PolaKet: "pakai nama dari wifi_lihat"},
				{Nama: "ssid", Jenis: "string", Ket: "Nama hotspot, atau nama jaringan yang diikuti pada mode sambung", Maks: 32},
				{Nama: "sandi", Jenis: "string", Ket: "Sandi WiFi, 8 sampai 63 huruf. Kosong berarti sandi yang tersimpan tetap dipakai. Wajib kalau nama WiFi-nya diganti", Maks: 63, Rahasia: true},
				{Nama: "tanpa_sandi", Jenis: "boolean", Ket: "Mode sambung saja: jaringan yang diikuti tidak memakai sandi", Bawaan: false},
				{Nama: "kanal", Jenis: "integer", Ket: "Kanal hotspot, 1 sampai 11", Min: 1, Maks: 11, Bawaan: 6},
				{Nama: "internet", Jenis: "boolean", Ket: "Mode hotspot: internet STB ikut dibagikan ke perangkat yang tersambung. Kalau false, hotspot hanya untuk membuka aplikasi di STB dan halaman sambutan muncul sendiri", Bawaan: false}},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				s := p.setelanWifi()
				s.Mode = a.S("mode")
				if s.Mode != wifiMati {
					antarmuka, err := p.pilihAntarmukaWifi(a, s.Antarmuka)
					if err != nil {
						return nil, err
					}
					s.Antarmuka = antarmuka
				}
				switch s.Mode {
				case wifiHotspot:
					if err := s.aturHotspot(a); err != nil {
						return nil, err
					}
					s.Kanal, s.Internet = a.I("kanal"), a.B("internet")
				case wifiSambung:
					if err := aturJaringanWifi(a, &s.SSIDSambung, &s.KunciSambung, true); err != nil {
						return nil, err
					}
				}
				judul := map[string]string{wifiMati: "Mematikan WiFi", wifiHotspot: "Menyalakan hotspot " + s.SSID, wifiSambung: "Menyambung ke WiFi " + s.SSIDSambung}[s.Mode]
				return p.tugas.Mulai(judul, 50*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) {
					if err := p.terapkanWifi(ctx, s, lapor); err != nil {
						return nil, err
					}
					switch s.Mode {
					case wifiHotspot:
						p.tungguDNSWifi(ctx)
						return beres("Hotspot %s menyala. Sambungkan perangkat ke WiFi itu, lalu buka http://%s", s.SSID, jaringanHotspot.Addr()), nil
					case wifiSambung:
						return beres("STB sedang menyambung ke %s. Alamatnya tampil di halaman WiFi setelah tersambung", s.SSIDSambung), nil
					}
					return beres("WiFi dimatikan"), nil
				})
			}},
		{ID: "wifi_darurat", Judul: "Hotspot darurat", Metode: "PUT", Jalur: "/wifi/darurat", Izin: IzinKelola,
			Ket: "Menyalakan atau mematikan hotspot darurat. Selama menyala, STB memancarkan hotspot sendiri di alamat " + jaringanHotspot.Addr().String() + " kalau beberapa menit tidak dapat jaringan sama sekali (kabel LAN tanpa alamat dan WiFi yang diikuti tidak tersambung), misalnya setelah dipindah ke tempat lain. Lewat hotspot itu panel tetap bisa dibuka untuk memilih WiFi yang baru. Hotspotnya mati sendiri begitu STB dapat jaringan lagi. Nama dan sandinya sama dengan hotspot biasa. Berjalan sebagai tugas.",
			Param: []Param{
				{Nama: "nyala", Jenis: "boolean", Ket: "true menyalakan pilihan ini, false mematikannya", Wajib: true},
				{Nama: "ssid", Jenis: "string", Ket: "Nama hotspot. Kosong berarti nama yang tersimpan tetap dipakai", Maks: 32},
				{Nama: "sandi", Jenis: "string", Ket: "Sandi hotspot, 8 sampai 63 huruf. Kosong berarti sandi yang tersimpan tetap dipakai. Wajib kalau belum pernah diisi atau namanya diganti", Maks: 63, Rahasia: true},
				{Nama: "antarmuka", Jenis: "string", Ket: "Antarmuka WiFi dari wifi_lihat. Kosong berarti yang tersimpan atau yang pertama", Pola: polaAntarmuka, PolaKet: "pakai nama dari wifi_lihat"}},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				s := p.setelanWifi()
				if s.Darurat = a.B("nyala"); s.Darurat {
					antarmuka, err := p.pilihAntarmukaWifi(a, s.Antarmuka)
					if err != nil {
						return nil, err
					}
					if err := s.aturHotspot(a); err != nil {
						return nil, err
					}
					s.Antarmuka, s.Kanal = antarmuka, cmpNol(s.Kanal, 6)
				}
				judul := map[bool]string{true: "Menyiapkan hotspot darurat " + s.SSID, false: "Mematikan hotspot darurat"}[s.Darurat]
				return p.tugas.Mulai(judul, 50*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) { return p.aturDarurat(ctx, s, lapor) })
			}},
		{ID: "wifi_pindai", Judul: "Pindai jaringan WiFi", Metode: "POST", Jalur: "/wifi/pindai", Izin: IzinKelola,
			Ket: "Mencari jaringan WiFi di sekitar STB, yang terkuat di depan. Butuh beberapa detik. Selama hotspot menyala, pemindaian bisa ditolak perangkat WiFi-nya.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				l, err := p.pindaiWifi(ctx)
				return map[string]any{"jaringan": l}, err
			}},
		p.opSambutan(), p.opHapusGambar(),
	}
}
