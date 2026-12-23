package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func init() { firewallOtomatis = false }

// segarkanUji menghitung berapa kali aturan firewall diminta dimuat ulang.
type segarkanUji struct {
	MesinPlugin
	n     int
	gagal bool
}

func (s *segarkanUji) Segarkan(ctx context.Context, unit string, tunggu bool) error {
	if unit != unitFirewall {
		return errors.New("unit salah: " + unit)
	}
	s.n++
	if s.gagal {
		return errors.New("contoh gagal")
	}
	return nil
}

func alamatUji(l ...string) func() ([]net.Addr, error) {
	return func() ([]net.Addr, error) {
		out := []net.Addr{}
		for _, s := range l {
			ip, n, err := net.ParseCIDR(s)
			if err != nil {
				return nil, err
			}
			out = append(out, &net.IPNet{IP: ip, Mask: n.Mask})
		}
		return out, nil
	}
}

func panelFirewall(t *testing.T) (*Panel, *segarkanUji) {
	t.Helper()
	d := t.TempDir()
	p, err := buatPanel(d, buatDemo().alat(d))
	if err != nil {
		t.Fatal(err)
	}
	m := &segarkanUji{MesinPlugin: p.mesinPlugin}
	p.mesinPlugin, p.port, p.portAman, p.fw.alamat = m, 8088, 8443, alamatUji()
	return p, m
}

func setelUji(t *testing.T, p *Panel, f func(*Data)) {
	t.Helper()
	if err := p.simpan.Ubah(func(d *Data) error { f(d); return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestTambahanFirewall(t *testing.T) {
	l, err := bacaTambahan([]string{"445/tcp Samba", " 53/UDP ", "53", "9000   Kamera depan"})
	mau := []PortBuka{{445, "tcp", "Samba", ""}, {53, "udp", "", ""}, {53, "tcp", "", ""}, {9000, "tcp", "Kamera depan", ""}}
	if err != nil || !reflect.DeepEqual(l, mau) {
		t.Fatalf("%v %+v", err, l)
	}
	banyak := []string{}
	for i := range maksTambahan {
		banyak = append(banyak, fmt.Sprint(1000+i))
	}
	if _, err := bacaTambahan(banyak); err != nil {
		t.Error(err)
	}
	for _, x := range [][]string{{"0"}, {"65536/tcp"}, {"999999999"}, {"99999999999999999999"}, {"80/icmp"}, {"80/"}, {"-1"}, {""}, {"abc"}, {"80;tcp"},
		{"80", "80/tcp lagi"}, {"80 " + strings.Repeat("x", 61)}, append(banyak, "1")} {
		var g *Galat
		if _, err := bacaTambahan(x); !errors.As(err, &g) || g.Status != 400 {
			t.Errorf("%q diterima: %v", x, err)
		}
	}
}

func TestDaftarPortFirewall(t *testing.T) {
	p, _ := panelFirewall(t)
	if s := p.setelanFirewall(); s.Sumber != "rumah" || !s.Otomatis || !s.JagaSSH || len(s.Tambahan) != 0 {
		t.Fatalf("bawaan: %+v", s)
	}
	if err := os.MkdirAll(filepath.Join(p.folder, "aplikasi"), 0o700); err != nil {
		t.Fatal(err)
	}
	for nama, port := range map[string]int{"toko": 3100, "bot": 0} {
		b, _ := json.Marshal(SpekAplikasi{Nama: nama, Port: port})
		if err := os.WriteFile(filepath.Join(p.folder, "aplikasi", nama+".json"), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	setelUji(t, p, func(d *Data) {
		d.MariaDB = []SpekMaria{{Nama: "lama", Port: 3307}}
		d.Firewall = &SetelanFirewall{Sumber: "rumah", Otomatis: true, JagaSSH: true}
		d.Firewall.Tambahan = []PortBuka{{Port: 445, Proto: "tcp", Ket: "Samba"}, {Port: 3100, Proto: "tcp"}, {Port: 3100, Proto: "udp"}}
	})
	daftar := func() string {
		l := []string{}
		for _, x := range p.portTerbuka(p.setelanFirewall()) {
			if x.Asal != "ssh" { // port SSH menurut komputer tempat uji berjalan
				l = append(l, fmt.Sprintf("%d/%s:%s", x.Port, x.Proto, x.Asal))
			}
		}
		return strings.Join(l, " ")
	}
	const ujung = " 445/tcp:tambahan 3100/udp:tambahan"
	if s := daftar(); s != "8088/tcp:panel 8443/tcp:panel 3100/tcp:aplikasi 3306/tcp:database 3307/tcp:database"+ujung {
		t.Error("semua menyala:", s)
	}
	setelUji(t, p, func(d *Data) { d.ModulMati = []string{"database"} })
	if s := daftar(); s != "8088/tcp:panel 8443/tcp:panel 3100/tcp:aplikasi"+ujung {
		t.Error("database mati:", s)
	}
	setelUji(t, p, func(d *Data) { d.ModulMati = []string{"aplikasi", "database"} })
	if s := daftar(); s != "8088/tcp:panel 8443/tcp:panel 445/tcp:tambahan 3100/tcp:tambahan 3100/udp:tambahan" {
		t.Error("keduanya mati:", s)
	}
	setelUji(t, p, func(d *Data) { d.ModulMati, d.Firewall.Otomatis = nil, false })
	if s := daftar(); s != "8088/tcp:panel 8443/tcp:panel 445/tcp:tambahan 3100/tcp:tambahan 3100/udp:tambahan" {
		t.Error("tidak otomatis:", s)
	}
	if s := p.rinciFirewall(); !strings.HasSuffix(s, " port terbuka, hanya dari jaringan rumah") {
		t.Error(s)
	}
}

func TestTulisFirewall(t *testing.T) {
	p, m := panelFirewall(t)
	tulis := func(mau bool) {
		t.Helper()
		if b, err := p.tulisFirewall(contextUji); err != nil || b != mau {
			t.Fatalf("berubah = %v (%v), mau %v", b, err, mau)
		}
	}
	tulis(true)
	tulis(false)
	p.muatFirewall(contextUji) // yang ditulis sebelum layanannya menyala tetap dimuat sekali
	p.muatFirewall(contextUji)
	if m.n != 1 {
		t.Fatalf("dimuat ulang %d kali, mau 1", m.n)
	}
	p.fw.alamat = alamatUji("192.168.1.20/24", "fe80::1/64", "fd00::5/64", "::1/128", "2001:db8:1:2:aaaa::5/64", "2001:db8:1:2:bbbb::6/128", "2001:db8:9::1/32")
	m.gagal = true
	p.muatFirewall(contextUji)
	m.gagal = false
	p.muatFirewall(contextUji) // dicoba lagi walau isinya tidak berubah
	p.muatFirewall(contextUji)
	if m.n != 3 {
		t.Fatalf("dimuat ulang %d kali, mau 3", m.n)
	}
	s, err := bacaFirewall(filepath.Join(p.folder, berkasFirewall))
	if err != nil || !slices.Equal(s.Jaringan6, []string{"2001:db8:1:2::/64", "2001:db8:9::/64"}) || s.Sumber != "rumah" || !s.JagaSSH {
		t.Fatalf("%v %+v", err, s)
	}
	setelUji(t, p, func(d *Data) { d.ModulMati = []string{"firewall"} })
	p.fw.alamat = alamatUji()
	p.muatFirewall(contextUji)
	if m.n != 3 {
		t.Error("dimuat ulang padahal bagian firewall mati")
	}
}

func TestBacaFirewallDitolak(t *testing.T) {
	f := filepath.Join(t.TempDir(), "x.json")
	banyak, _ := json.Marshal(isiFirewall{Sumber: "rumah", Terbuka: slices.Repeat([]PortBuka{{Port: 1, Proto: "tcp"}}, maksPortBuka+1)})
	for _, x := range []string{"", "{", `{"sumber":"x"}`, `{"sumber":"rumah","terbuka":[{"port":0,"proto":"tcp"}]}`, `{"sumber":"rumah","terbuka":[{"port":70000,"proto":"tcp"}]}`,
		`{"sumber":"rumah","terbuka":[{"port":80,"proto":"tcp } accept"}]}`, `{"sumber":"rumah","jaringan6":["::/0"]}`, `{"sumber":"rumah","jaringan6":["2001:db8::/47"]}`,
		`{"sumber":"rumah","jaringan6":["10.0.0.0/8"]}`, `{"sumber":"rumah","jaringan6":["::ffff:10.0.0.0/104"]}`, string(banyak)} {
		if err := os.WriteFile(f, []byte(x), 0o600); err != nil {
			t.Fatal(err)
		}
		if s, err := bacaFirewall(f); err == nil {
			t.Errorf("diterima: %.80s %+v", x, s)
		}
	}
	if _, err := bacaFirewall(f + "-tidak-ada"); err == nil {
		t.Error("berkas yang tidak ada diterima")
	}
}

func TestFirewallMengunci(t *testing.T) {
	p, _ := panelFirewall(t)
	p.fw.alamat = alamatUji("2001:db8:1:2::5/64")
	rumah, semua := &SetelanFirewall{Sumber: "rumah"}, &SetelanFirewall{Sumber: "semua"}
	dari := func(ip string) context.Context {
		return context.WithValue(contextUji, kunciPemanggil{}, &Pelaku{IP: ip})
	}
	for ip, kunci := range map[string]bool{"192.168.1.20": false, "127.0.0.1": false, "::1": false, "100.100.1.1": false, "::ffff:192.168.1.9": false, "fe80::1%eth0": false,
		"fd00::7": false, "2001:db8:1:2:9::1": false, "2001:db8:1:3::1": true, "203.0.113.9": true, "172.32.0.1": true, "aneh": true} {
		err := p.firewallMengunci(dari(ip), rumah)
		var g *Galat
		if kunci != (errors.As(err, &g) && g.Status == 409) || !kunci && err != nil {
			t.Errorf("%s: %v, mau ditolak %v", ip, err, kunci)
		}
		if err := p.firewallMengunci(dari(ip), semua); err != nil {
			t.Errorf("%s dengan sumber semua: %v", ip, err)
		}
	}
	if err := p.firewallMengunci(context.WithValue(dari("203.0.113.9"), tandaTunnel{}, true), rumah); err != nil {
		t.Error("lewat tunnel:", err)
	}
	if err := p.firewallMengunci(contextUji, rumah); err != nil {
		t.Error("tanpa pemanggil:", err)
	}
}

func TestFirewallAPI(t *testing.T) {
	u := buatUji(t)
	lihat := func() map[string]any {
		t.Helper()
		r, isi := u.api("baca", "GET", "/api/v1/firewall", nil)
		if r.StatusCode != 200 {
			t.Fatalf("lihat: %d %s", r.StatusCode, isi)
		}
		return urai(t, isi)
	}
	m := lihat()
	if m["aktif"] != true || m["sumber"] != "rumah" || m["otomatis"] != true || m["jaga_ssh"] != true || len(m["tambahan"].([]any)) != 0 || len(m["terbuka"].([]any)) == 0 {
		t.Fatalf("bawaan: %v", m)
	}
	if _, ok := m["lain"].([]any); !ok {
		t.Errorf("lain bukan daftar: %v", m["lain"])
	}
	for _, izin := range []string{"baca", "kelola"} {
		if r, _ := u.api(izin, "PUT", "/api/v1/firewall", map[string]any{"sumber": "semua"}); r.StatusCode != 403 {
			t.Errorf("izin %s bisa mengatur: %d", izin, r.StatusCode)
		}
	}
	if r, isi := u.api("penuh", "PUT", "/api/v1/firewall", map[string]any{"sumber": "semua", "otomatis": false, "tambahan": []string{"445/tcp Samba"}}); r.StatusCode != 200 {
		t.Fatalf("setel: %d %s", r.StatusCode, isi)
	}
	for _, x := range []map[string]any{{"sumber": "dunia"}, {"tambahan": []string{"0"}}, {"tambahan": []string{"80", "80"}}, {"tambahan": "80"}, {"otomatis": "mungkin"}} {
		if r, isi := u.api("penuh", "PUT", "/api/v1/firewall", x); r.StatusCode != 400 {
			t.Errorf("%v: %d %s", x, r.StatusCode, isi)
		}
	}
	// Yang tidak disebut tidak berubah, juga saat bagian firewall mati.
	if r, isi := u.api("penuh", "POST", "/api/v1/modul/firewall/matikan", nil); r.StatusCode != 200 {
		t.Fatal(isi)
	}
	if r, isi := u.api("penuh", "PUT", "/api/v1/firewall", map[string]any{"jaga_ssh": false}); r.StatusCode != 200 || !strings.Contains(isi, "setelah bagian Firewall dinyalakan") {
		t.Fatalf("setel saat mati: %d %s", r.StatusCode, isi)
	}
	m = lihat()
	if m["aktif"] != false || m["sumber"] != "semua" || m["otomatis"] != false || m["jaga_ssh"] != false ||
		!reflect.DeepEqual(m["tambahan"], []any{map[string]any{"port": 445.0, "proto": "tcp", "ket": "Samba"}}) {
		t.Errorf("setelah diatur: %v", m)
	}
	if r, _ := u.api("penuh", "PUT", "/api/v1/firewall", map[string]any{"tambahan": []string{}}); r.StatusCode != 200 || len(lihat()["tambahan"].([]any)) != 0 {
		t.Error("tambahan tidak bisa dikosongkan")
	}
}

// ragamFirewall adalah bentuk utama aturannya. AZZURA_NASKAH=folder menuliskannya, supaya bisa diperiksa nft di STB.
func ragamFirewall() map[string]*isiFirewall {
	port := []PortBuka{{Port: 8088, Proto: "tcp", Asal: "panel"}, {Port: 2222, Proto: "tcp", Asal: "ssh"}, {Port: 8088, Proto: "tcp"}, {Port: 53, Proto: "udp"}}
	return map[string]*isiFirewall{
		"rumah":       {Sumber: "rumah", JagaSSH: true, Terbuka: port},
		"rumah-ipv6":  {Sumber: "rumah", Terbuka: port, Jaringan6: []string{"2001:db8:1::/48", "2001:db8:1:2::/64", "2001:db8:7::/64"}},
		"semua":       {Sumber: "semua", JagaSSH: true, Terbuka: port, Jaringan6: []string{"2001:db8:1:2::/64"}},
		"semua-lepas": {Sumber: "semua", Terbuka: port},
		"kosong":      {Sumber: "rumah"},
	}
}

func TestNaskahFirewall(t *testing.T) {
	for nama, s := range ragamFirewall() {
		n := naskahFirewall(s, []int{22})
		if d := os.Getenv("AZZURA_NASKAH"); d != "" {
			if err := os.WriteFile(filepath.Join(d, nama+".nft"), []byte(n), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		cek := func(ada bool, l ...string) {
			t.Helper()
			for _, x := range l {
				if strings.Contains(n, x) != ada {
					t.Errorf("%s: %q ada = %v\n%s", nama, x, !ada, n)
				}
			}
		}
		cek(false, "flush", "netavark")
		cek(true, "policy drop;", `iif "lo" accept`, "established : accept", "nd-neighbor-solicit", "ip saddr @rumah4 goto dari_rumah", "192.168.0.0/16")
		if !strings.HasPrefix(n, "table inet azzurapanel\ndelete table inet azzurapanel\ntable inet azzurapanel {\n") {
			t.Errorf("%s: penggantian tabel tidak utuh", nama)
		}
		semua, jaga := s.Sumber == "semua", s.Sumber == "semua" && s.JagaSSH
		cek(semua, "\t\tgoto terbuka\n\t}\n}")
		cek(!semua, `oifname "podman*" ct state new ip saddr != @rumah4 drop`)
		cek(jaga, "@blokir4 drop", "12/minute", "tcp dport { 22, 2222 } ct state new update @coba6")
		if nama != "kosong" {
			cek(true, "tcp dport { 22, 2222, 8088 } accept", "udp dport { 53 } accept")
		} else {
			cek(true, "tcp dport { 22 } accept")
		}
		for _, x := range s.Jaringan6 {
			cek(true, x)
		}
	}
	if n := naskahFirewall(&isiFirewall{Sumber: "rumah"}, nil); !strings.Contains(n, "tcp dport { 22 } accept") {
		t.Error("SSH tertutup kalau port-nya tidak diketahui")
	}
}

func TestPortSSH(t *testing.T) {
	d := t.TempDir()
	if l := portSSH(d); !slices.Equal(l, []int{22}) {
		t.Errorf("tanpa setelan: %v", l)
	}
	tulis(t, d, "etc/ssh/sshd_config", "# Port 1\nInclude /etc/ssh/sshd_config.d/*.conf\nListenAddress 0.0.0.0\nListenAddress ::\nListenAddress [::]:2200\n")
	if l := portSSH(d); !slices.Equal(l, []int{2200, 22}) {
		t.Errorf("hanya ListenAddress: %v", l)
	}
	tulis(t, d, "etc/ssh/sshd_config.d/a.conf", "port=2222\r\nPort 2223\nPort 99999\n")
	if l := portSSH(d); !slices.Equal(l, []int{2222, 2223, 2200}) {
		t.Errorf("Port di berkas lain: %v", l)
	}
	tulis(t, d, "etc/systemd/system/ssh.socket.d/port.conf", "[Socket]\nListenStream=\nListenStream=0.0.0.0:2422\n")
	if l := portSSH(d); slices.Contains(l, 2422) {
		t.Errorf("ssh.socket dipakai padahal tidak menyala: %v", l)
	}
	tulis(t, d, "etc/systemd/system/sockets.target.wants/ssh.socket", "")
	if l := portSSH(d); !slices.Contains(l, 2422) {
		t.Errorf("port ssh.socket: %v", l)
	}
}

func TestPortLain(t *testing.T) {
	const tcp = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000:01BD 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 11 1 0 100 0 0 10 0
   1: 0100007F:4F11 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 12 1 0 100 0 0 10 0
   2: 0C01A8C0:0016 0701A8C0:D431 01 00000000:00000000 00:00000000 00000000     0        0 13 1 0 100 0 0 10 0
   3: 0C01A8C0:0016 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 14 1 0 100 0 0 10 0
rusak`
	const tcp6 = `   0: 00000000000000000000000000000000:1F90 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 21 1
   1: 00000000000000000000000001000000:1F91 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 22 1
   2: 0000000000000000FFFF00000100007F:1F92 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 23 1`
	const udp = `   0: 00000000:CA6C 00000000:0000 07 00000000:00000000 00:00000000 00000000     0        0 31 2
   1: 00000000:C001 00000000:0000 07 00000000:00000000 00:00000000 00000000     0        0 32 2
   2: 00000000:0202 00000000:0000 07 00000000:00000000 00:00000000 00000000     0        0 33 2`
	l := slices.Concat(uraiSoket("tcp", tcp), uraiSoket("tcp", tcp6), uraiSoket("udp", udp))
	if len(l) != 9 || l[2].Alamat.String() != "192.168.1.20" || l[4].Alamat.String() != "::1" {
		t.Fatalf("%+v", l)
	}
	out := []string{}
	for _, x := range susunLain(l, map[string]bool{"tcp/22": true}, map[string]string{"21": "node"}) {
		out = append(out, fmt.Sprint(x["port"], "/", x["proto"], " ", x["program"]))
	}
	if s := strings.Join(out, ", "); s != "445/tcp Samba, 514/udp , 8080/tcp node, 51820/udp WireGuard" {
		t.Error(s)
	}
}
