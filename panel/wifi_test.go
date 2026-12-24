package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestKunciWifi(t *testing.T) {
	t.Parallel()
	// Vektor uji dari lampiran standar IEEE 802.11i.
	if k := kunciWifi("IEEE", "password"); k != "f42c6fc52df0ebef9ebb4b90b38a5f902e83fe1b135a70e23aed762e9710a12e" {
		t.Errorf("kunci WPA2 salah: %s", k)
	}
	for sandi, sah := range map[string]bool{"12345678": true, "pendek": false, "ada\nbaris": false, strings.Repeat("a", 64): false, "sandi dengan spasi!": true} {
		if (cekSandiWifi(sandi) == nil) != sah {
			t.Errorf("sandi %q: sah seharusnya %v", sandi, sah)
		}
	}
	for ssid, sah := range map[string]bool{"Toko Maju": true, "": false, " awal": false, "baris\nbaru": false, strings.Repeat("a", 33): false} {
		if (cekSSID(ssid) == nil) != sah {
			t.Errorf("nama %q: sah seharusnya %v", ssid, sah)
		}
	}
}

func TestNaskahWifi(t *testing.T) {
	t.Parallel()
	kunci := kunciWifi("Toko", "rahasia123")
	s := &isiWifi{Mode: wifiHotspot, Antarmuka: "wlan0", SSID: "Toko\"\nwpa=0", Kunci: kunci, Kanal: 6, Portal: true, PortPanel: 8088}
	if s.periksa() == nil {
		t.Error("nama WiFi berisi baris baru lolos")
	}
	s.SSID = "Toko Maju"
	if err := s.periksa(); err != nil {
		t.Fatal(err)
	}
	h := naskahHostapd(s)
	for _, mau := range []string{"interface=wlan0\n", "ssid2=546f6b6f204d616a75\n", "wpa=2\n", "rsn_pairwise=CCMP\n", "wpa_psk=" + kunci + "\n", "channel=6\n"} {
		if !strings.Contains(h, mau) {
			t.Errorf("hostapd.conf tidak memuat %q:\n%s", mau, h)
		}
	}
	if strings.Contains(h, "Toko Maju") || strings.Contains(h, "rahasia123") {
		t.Errorf("nama atau sandi tertulis mentah:\n%s", h)
	}
	j := naskahJaringan(s)
	for _, mau := range []string{"Name=wlan0\n", "Address=10.77.0.1/24\n", "DHCPServer=yes\n", "DNS=10.77.0.1\n"} {
		if !strings.Contains(j, mau) {
			t.Errorf("berkas jaringan tidak memuat %q:\n%s", mau, j)
		}
	}
	if strings.Contains(j, "IPMasquerade") || strings.Contains(j, "eth0") {
		t.Errorf("hotspot tanpa internet tidak boleh meneruskan apa pun:\n%s", j)
	}
	b := naskahBelok(s)
	if !strings.Contains(b, `iifname "wlan0" ip daddr 10.77.0.1 tcp dport 80 redirect to :8088`) || !strings.Contains(b, `iifname "wlan0" udp dport 53 redirect to :5380`) || !strings.Contains(b, `iifname "wlan0" tcp dport 443 reject with tcp reset`) {
		t.Errorf("aturan belok:\n%s", b)
	}
	s.Internet, s.Portal = true, false
	if j := naskahJaringan(s); !strings.Contains(j, "IPMasquerade=ipv4\n") || strings.Contains(j, "DNS=10.77.0.1") {
		t.Errorf("hotspot berbagi internet:\n%s", j)
	}
	if strings.Contains(naskahBelok(s), "dport 53") {
		t.Error("DNS dibelokkan padahal internet dibagikan")
	}
	c := &isiWifi{Mode: wifiSambung, Antarmuka: "wlan1", SSIDSambung: "Rumah", KunciSambung: kunci}
	if err := c.periksa(); err != nil {
		t.Fatal(err)
	}
	if w := naskahSupplicant(c); !strings.Contains(w, "ssid=52756d6168\n") || !strings.Contains(w, "psk="+kunci+"\n") {
		t.Errorf("wpa.conf:\n%s", w)
	}
	if j := naskahJaringan(c); !strings.Contains(j, "DHCP=ipv4\n") || !strings.Contains(j, "RouteMetric=600\n") || strings.Contains(j, "DHCPServer") {
		t.Errorf("berkas jaringan mode sambung:\n%s", j)
	}
	c.KunciSambung = ""
	if !strings.Contains(naskahSupplicant(c), "key_mgmt=NONE") {
		t.Error("jaringan tanpa sandi")
	}
	for _, salah := range []*isiWifi{
		{Mode: wifiHotspot, Antarmuka: "eth0", SSID: "A", Kunci: kunci, Kanal: 6, PortPanel: 8088},
		{Mode: wifiHotspot, Antarmuka: "wlan0", SSID: "A", Kunci: "", Kanal: 6, PortPanel: 8088},
		{Mode: wifiHotspot, Antarmuka: "wlan0", SSID: "A", Kunci: kunci, Kanal: 14, PortPanel: 8088},
		{Mode: wifiSambung, Antarmuka: "wlan0; rm -rf /", SSIDSambung: "A"},
		{Mode: "lain", Antarmuka: "wlan0"},
	} {
		if salah.periksa() == nil {
			t.Errorf("setelan yang salah lolos: %+v", salah)
		}
	}
}

func TestPindaiDanARP(t *testing.T) {
	t.Parallel()
	l := uraiPindai("BSS 02:00:5e:00:53:01(on wlan0)\n\tfreq: 2437\n\tcapability: ESS Privacy ShortSlotTime (0x0411)\n\tsignal: -52.00 dBm\n\tSSID: Rumah\n\tRSN:\t * Version: 1\n" +
		"BSS 02:00:5e:00:53:02(on wlan0)\n\tfreq: 2412.0\n\tcapability: ESS (0x0401)\n\tsignal: -80.00 dBm\n\tSSID: Tamu\n" +
		"BSS 02:00:5e:00:53:03(on wlan0)\n\tfreq: 2462\n\tsignal: -40.00 dBm\n\tSSID: Rumah\n\tRSN:\n" +
		"BSS 02:00:5e:00:53:04(on wlan0)\n\tfreq: 2462\n\tsignal: -30.00 dBm\n\tSSID: \n")
	if len(l) != 2 || l[0] != (JaringanWifi{SSID: "Rumah", Sinyal: -40, Kanal: 11, Aman: true}) || l[1] != (JaringanWifi{SSID: "Tamu", Sinyal: -80, Kanal: 1}) {
		t.Errorf("hasil pindai: %+v", l)
	}
	k := uraiARP("IP address       HW type     Flags       HW address            Mask     Device\n"+
		"10.77.0.21       0x1         0x2         02:00:5e:00:53:21     *        wlan0\n"+
		"10.77.0.22       0x1         0x0         00:00:00:00:00:00     *        wlan0\n"+
		"192.0.2.9        0x1         0x2         02:00:5e:00:53:09     *        eth0\n", "wlan0")
	if len(k) != 1 || k[0].IP != "10.77.0.21" {
		t.Errorf("perangkat hotspot: %+v", k)
	}
}

func TestJawabDNS(t *testing.T) {
	t.Parallel()
	tanya := func(jenis byte) []byte {
		return append([]byte{0xab, 0xcd, 0x01, 0, 0, 1, 0, 0, 0, 0, 0, 0, 6, 'c', 'o', 'n', 't', 'o', 'h', 3, 'c', 'o', 'm', 0}, 0, jenis, 0, 1)
	}
	j := jawabDNS(tanya(1), netip.MustParseAddr("10.77.0.1"))
	if len(j) != len(tanya(1))+16 || j[0] != 0xab || j[2]&0x80 == 0 || j[3]&0x0f != 0 || j[7] != 1 || !bytes.HasSuffix(j, []byte{0, 4, 10, 77, 0, 1}) {
		t.Errorf("jawaban A: %x", j)
	}
	if j := jawabDNS(tanya(28), netip.MustParseAddr("10.77.0.1")); len(j) != len(tanya(28)) || j[7] != 0 || j[2]&0x80 == 0 {
		t.Errorf("jawaban AAAA harus kosong: %x", j)
	}
	for _, rusak := range [][]byte{nil, {1, 2, 3}, tanya(1)[:20], append(bytes.Clone(tanya(1)[:12]), 0xc0, 12, 0, 1, 0, 1)} {
		if j := jawabDNS(rusak, netip.MustParseAddr("10.77.0.1")); j != nil {
			t.Errorf("paket rusak dijawab: %x", j)
		}
	}
	jawab := tanya(1)
	jawab[2] |= 0x80
	if jawabDNS(jawab, netip.MustParseAddr("10.77.0.1")) != nil {
		t.Error("paket jawaban dijawab lagi")
	}
}

func TestWifi(t *testing.T) {
	wifiOtomatis = false
	t.Cleanup(func() { wifiOtomatis = true })
	u := buatUji(t)
	u.p.wifi.antarmuka = func() []string { return []string{"wlan0", "wlan1"} }
	if r, _ := u.web("GET", "/api/v1/wifi", nil); r.StatusCode != 409 {
		t.Fatalf("wifi terbuka tanpa plugin: %d", r.StatusCode)
	}
	if x := u.selesai("POST", "/api/v1/plugin/azzwifimanager", nil); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	_, isi := u.web("GET", "/api/v1/wifi", nil)
	if d := urai(t, isi); d["mode"] != "mati" || d["ada_sandi"] != false {
		t.Fatalf("keadaan awal: %s", isi)
	}
	for _, salah := range []map[string]any{
		{"mode": "hotspot", "ssid": "Toko Maju"},                                              // tanpa sandi
		{"mode": "hotspot", "ssid": "Toko Maju", "sandi": "pendek"},                           // sandi terlalu pendek
		{"mode": "hotspot", "ssid": "Toko Maju", "sandi": "rahasia123", "antarmuka": "wlan9"}, // antarmuka tidak ada
		{"mode": "hotspot", "ssid": "Toko Maju", "sandi": "rahasia123", "kanal": 13},
		{"mode": "sambung", "ssid": "Rumah"},
	} {
		if r, isi := u.web("PUT", "/api/v1/wifi", salah); r.StatusCode != 400 {
			t.Errorf("%v: %d %s", salah, r.StatusCode, isi)
		}
	}
	if x := u.selesai("PUT", "/api/v1/wifi", map[string]any{"mode": "hotspot", "ssid": "Toko Maju", "sandi": "rahasia123"}); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	b, err := os.ReadFile(filepath.Join(u.p.folder, berkasWifi))
	if err != nil || strings.Contains(string(b), "rahasia123") {
		t.Fatalf("wifi.json: %v %s", err, b)
	}
	s, err := bacaWifi(filepath.Join(u.p.folder, berkasWifi))
	if err != nil || s.Mode != wifiHotspot || s.Antarmuka != "wlan0" || s.Kunci != kunciWifi("Toko Maju", "rahasia123") || !s.Portal || s.Kanal != 6 {
		t.Fatalf("isi wifi.json: %v %+v", err, s)
	}
	_, isi = u.web("GET", "/api/v1/wifi", nil)
	if strings.Contains(isi, s.Kunci) || strings.Contains(isi, "rahasia123") || urai(t, isi)["ada_sandi"] != true || urai(t, isi)["portal"] != true {
		t.Errorf("wifi_lihat: %s", isi)
	}
	// Firewall mengizinkan DHCP di antarmuka hotspot dan DNS halaman sambutan.
	if _, err := u.p.tulisFirewall(contextUji); err != nil {
		t.Fatal(err)
	}
	f, err := bacaFirewall(filepath.Join(u.p.folder, berkasFirewall))
	if err != nil || f.Hotspot != "wlan0" {
		t.Fatalf("firewall.json: %v %+v", err, f)
	}
	if n := naskahFirewall(f, nil); !strings.Contains(n, `iifname "wlan0" udp dport 67 accept`) || !strings.Contains(n, "5380") {
		t.Errorf("aturan firewall untuk hotspot:\n%s", n)
	}
	// Nama diganti tanpa sandi ditolak, karena kuncinya terikat ke nama. Tanpa mengganti nama, sandi lama tetap dipakai.
	if r, _ := u.web("PUT", "/api/v1/wifi", map[string]any{"mode": "hotspot", "ssid": "Nama Lain"}); r.StatusCode != 400 {
		t.Errorf("nama baru tanpa sandi: %d", r.StatusCode)
	}
	if x := u.selesai("PUT", "/api/v1/wifi", map[string]any{"mode": "hotspot", "internet": true, "kanal": 11}); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	if s, _ := bacaWifi(filepath.Join(u.p.folder, berkasWifi)); s == nil || s.SSID != "Toko Maju" || !s.Internet || s.Portal || s.Kanal != 11 {
		t.Errorf("setelah berbagi internet: %+v", s)
	}
	if x := u.selesai("PUT", "/api/v1/wifi", map[string]any{"mode": "hotspot"}); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}

	// Halaman sambutan.
	if r, isi := u.web("PUT", "/api/v1/wifi/sambutan", map[string]any{"judul": "Toko <b>Maju</b>", "keterangan": "Buka tiap hari\nJam 8", "templat": "senja", "tata": "kisi", "susunan": []string{"kabar", "kabar"},
		"tautan": []string{"Kasir | 3000 | Untuk <kasir>", "Situs | https://contoh.example/a?b=1&c=2"}, "berita": []string{"Libur | Tutup tanggal 1"}}); r.StatusCode != 200 {
		t.Fatalf("sambutan: %d %s", r.StatusCode, isi)
	}
	for _, salah := range []map[string]any{
		{"judul": "A", "tautan": []string{"Kasir | javascript:alert(1)"}},
		{"judul": "A", "tautan": []string{"Kasir | 70000"}},
		{"judul": "A", "tautan": []string{" | 3000"}},
		{"judul": "A", "templat": "pelangi"},
		{"judul": "A", "tata": "miring"},
		{"judul": "A", "susunan": []string{"kepala", "iklan"}},
		{"judul": " "},
	} {
		if r, isi := u.web("PUT", "/api/v1/wifi/sambutan", salah); r.StatusCode != 400 {
			t.Errorf("%v: %d %s", salah, r.StatusCode, isi)
		}
	}
	buka := func(jalur, host, dari string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", jalur, nil)
		r.Host, r.RemoteAddr = host, dari
		w := httptest.NewRecorder()
		u.p.ServeHTTP(w, r)
		return w
	}
	w := buka("/sambutan/", "10.77.0.1:8088", "10.77.0.21:40000")
	html := w.Body.String()
	for _, mau := range []string{`class="t-senja b-kisi"`, "Toko &lt;b&gt;Maju&lt;/b&gt;", `href="http://10.77.0.1:3000/"`, "Untuk &lt;kasir&gt;", `href="https://contoh.example/a?b=1&amp;c=2"`, "<h3>Libur</h3>", "Tutup tanggal 1"} {
		if !strings.Contains(html, mau) {
			t.Errorf("halaman sambutan tidak memuat %q:\n%s", mau, html)
		}
	}
	if w.Code != 200 || strings.Contains(html, "<b>Maju") || strings.Contains(html, "<script") {
		t.Errorf("halaman sambutan: %d\n%s", w.Code, html)
	}
	if w := buka("/sambutan/gaya.css", "10.77.0.1:8088", "10.77.0.21:40000"); w.Code != 200 || !strings.Contains(w.Body.String(), ".t-senja") || !strings.Contains(w.Body.String(), ".t-neon{") || !strings.Contains(w.Body.String(), ".b-kaca ") {
		t.Errorf("gaya: %d", w.Code)
	}
	// Blok tampil menurut susunannya: yang disebut lebih dulu, sisanya menyusul dalam urutan bawaan.
	urutan := func(html string) string {
		letak := map[string]int{"kepala": strings.Index(html, "<header>"), "tombol": strings.Index(html, "<nav"), "kabar": strings.Index(html, "<section>")}
		l := []string{"kepala", "tombol", "kabar"}
		slices.SortFunc(l, func(a, b string) int { return letak[a] - letak[b] })
		return strings.Join(l, ",")
	}
	if u := urutan(html); u != "kabar,kepala,tombol" {
		t.Errorf("susunan blok: %s", u)
	}
	// Pratinjau lewat alamat mengganti tampilan untuk sekali buka saja; nilai yang tidak dikenal diabaikan.
	coba := buka("/sambutan/?templat=neon&tata=kaca&susunan=tombol,iklan", "10.77.0.1:8088", "10.77.0.21:40000").Body.String()
	if !strings.Contains(coba, `class="t-neon b-kaca"`) || urutan(coba) != "tombol,kepala,kabar" {
		t.Errorf("pratinjau: %s\n%s", urutan(coba), coba)
	}
	if lagi := buka("/sambutan/?templat=pelangi&tata=%3Cb%3E", "10.77.0.1:8088", "10.77.0.21:40000").Body.String(); !strings.Contains(lagi, `class="t-senja b-kisi"`) {
		t.Errorf("pratinjau mengubah setelan atau menerima nilai asing:\n%s", lagi)
	}
	// Setelan lama yang belum punya tata letak dan susunan tetap tampil dengan bawaannya.
	if lama := (SetelanSambutan{Templat: "ungu", Tata: "x", Susunan: []string{"kabar", "y"}}).salin(); lama.Templat != "terang" || lama.Tata != "tumpuk" || strings.Join(lama.Susunan, ",") != "kabar,kepala,tombol" {
		t.Errorf("setelan lama: %+v", lama)
	}
	// HP yang memeriksa "apakah WiFi ini perlu login" dan alamat tanpa port diarahkan ke halaman sambutan.
	for _, x := range [][2]string{{"/generate_204", "connectivitycheck.gstatic.com"}, {"/hotspot-detect.html", "captive.apple.com"}, {"/", "10.77.0.1"}} {
		if w := buka(x[0], x[1], "10.77.0.22:40000"); w.Code != 302 || w.Header().Get("Location") != "http://10.77.0.1:"+strings.TrimPrefix(w.Header().Get("Location"), "http://10.77.0.1:") || !strings.HasSuffix(w.Header().Get("Location"), "/sambutan/") {
			t.Errorf("%s%s dari hotspot: %d %s", x[1], x[0], w.Code, w.Header().Get("Location"))
		}
	}
	// Perangkat yang sudah melihat halaman sambutan dijawab "beres", supaya HP-nya tidak memutus hotspot tanpa internet.
	if w := buka("/hotspot-detect.html", "captive.apple.com", "10.77.0.21:40000"); w.Code != 200 || !strings.Contains(w.Body.String(), "<TITLE>Success</TITLE>") {
		t.Errorf("pemeriksaan iPhone setelah sambutan: %d %s", w.Code, w.Body)
	}
	if w := buka("/generate_204", "connectivitycheck.gstatic.com", "10.77.0.21:40000"); w.Code != 204 {
		t.Errorf("pemeriksaan Android setelah sambutan: %d", w.Code)
	}
	if w := buka("/connecttest.txt", "www.msftconnecttest.com", "10.77.0.21:40000"); w.Code != 200 || w.Body.String() != "Microsoft Connect Test" {
		t.Errorf("pemeriksaan Windows setelah sambutan: %d %s", w.Code, w.Body)
	}
	if w := buka("/apa-saja", "situs.example", "10.77.0.21:40000"); w.Code != 302 {
		t.Errorf("alamat lain dari tamu hotspot tidak diarahkan ke sambutan: %d", w.Code)
	}
	// Panel sendiri tetap terbuka di port-nya, dan perangkat di luar hotspot tidak pernah dibelokkan.
	if w := buka("/", "10.77.0.1:8088", "10.77.0.21:40000"); w.Code != 200 {
		t.Errorf("panel dari hotspot: %d", w.Code)
	}
	if w := buka("/generate_204", "connectivitycheck.gstatic.com", "192.0.2.5:40000"); w.Code == 302 {
		t.Error("perangkat di luar hotspot ikut dibelokkan")
	}

	// Gambar: hanya PNG, JPEG, dan WebP.
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 64)...)
	kirim := func(jenis string, b []byte) int {
		req, _ := http.NewRequest("POST", u.s.URL+"/api/v1/wifi/gambar?jenis="+jenis, bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+u.token["kelola"])
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if a, b, c := kirim("logo", png), kirim("logo", []byte("<svg onload=alert(1)>")), kirim("lain", png); a != 201 || b != 415 || c != 400 {
		t.Errorf("unggah gambar: %d %d %d", a, b, c)
	}
	if w := buka("/sambutan/logo", "10.77.0.1:8088", "10.77.0.21:40000"); w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
		t.Errorf("logo: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	if w := buka("/sambutan/", "10.77.0.1:8088", "10.77.0.21:40000"); !strings.Contains(w.Body.String(), `class="logo"`) {
		t.Error("logo tidak tampil di halaman")
	}
	if r, _ := u.web("DELETE", "/api/v1/wifi/gambar", map[string]any{"jenis": "logo"}); r.StatusCode != 200 {
		t.Errorf("hapus gambar: %d", r.StatusCode)
	}
	if w := buka("/sambutan/logo", "10.77.0.1:8088", "10.77.0.21:40000"); w.Code != 404 {
		t.Errorf("logo setelah dihapus: %d", w.Code)
	}

	// Mode sambung, lalu plugin dimatikan: WiFi ikut mati.
	if x := u.selesai("PUT", "/api/v1/wifi", map[string]any{"mode": "sambung", "ssid": "Rumah", "sandi": "sandirumah1", "antarmuka": "wlan1"}); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	if s, _ := bacaWifi(filepath.Join(u.p.folder, berkasWifi)); s == nil || s.Mode != wifiSambung || s.Antarmuka != "wlan1" || s.KunciSambung != kunciWifi("Rumah", "sandirumah1") {
		t.Errorf("mode sambung: %+v", s)
	}
	if w := buka("/generate_204", "connectivitycheck.gstatic.com", "10.77.0.21:40000"); w.Code == 302 {
		t.Error("masih dibelokkan padahal hotspot sudah mati")
	}
	if x := u.selesai("PUT", "/api/v1/plugin/azzwifimanager/aktif", map[string]any{"aktif": false}); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	if s, _ := bacaWifi(filepath.Join(u.p.folder, berkasWifi)); s == nil || s.Mode != wifiMati || u.p.modulAktif("wifi") {
		t.Errorf("plugin dimatikan, tetapi WiFi masih menyala: %+v", s)
	}
	if r, _ := u.web("GET", "/api/v1/wifi", nil); r.StatusCode != 409 {
		t.Errorf("wifi masih terbuka setelah plugin dimatikan: %d", r.StatusCode)
	}
}

// layananWifiUji mencatat apa yang diminta ke layanan WiFi, dan meniru bagian yang belum menyala.
type layananWifiUji struct {
	MesinPlugin
	jejak []string
}

func (l *layananWifiUji) Segarkan(ctx context.Context, unit string, tunggu bool) error {
	l.jejak = append(l.jejak, "muat "+unit)
	return nil
}

func (l *layananWifiUji) Unit(ctx context.Context, unit []string, nyala bool) error {
	if !nyala {
		l.jejak = append(l.jejak, "henti "+strings.Join(unit, ","))
	}
	return l.MesinPlugin.Unit(ctx, unit, nyala)
}

func TestHotspotDarurat(t *testing.T) {
	wifiOtomatis = false
	t.Cleanup(func() { wifiOtomatis = true })
	u := buatUji(t)
	l := &layananWifiUji{MesinPlugin: u.p.mesinPlugin}
	u.p.mesinPlugin = l
	jaringan := true
	u.p.wifi.antarmuka = func() []string { return []string{"wlan0"} }
	u.p.wifi.jaringan = func() bool { return jaringan }
	if x := u.selesai("POST", "/api/v1/plugin/azzwifimanager", nil); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	if r, _ := u.web("PUT", "/api/v1/wifi/darurat", map[string]any{"nyala": true, "ssid": "STB"}); r.StatusCode != 400 {
		t.Errorf("tanpa sandi: %d", r.StatusCode)
	}
	if x := u.selesai("PUT", "/api/v1/wifi/darurat", map[string]any{"nyala": true, "ssid": "STB", "sandi": "rahasia123"}); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	berlaku := func() *isiWifi {
		t.Helper()
		s, err := bacaWifi(filepath.Join(u.p.folder, berkasWifi))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	menit := func(n int) {
		for range n {
			u.p.jagaWifi(contextUji)
		}
	}
	l.jejak = nil
	menit(5)
	jaringan = false
	menit(menitTanpaJaringan - 1)
	jaringan = true // jaringan yang hanya hilang sebentar tidak menyalakan apa pun
	menit(1)
	jaringan = false
	menit(menitTanpaJaringan - 1)
	if len(l.jejak) != 0 || u.p.daruratMenyala() {
		t.Fatalf("menyala terlalu cepat: %v", l.jejak)
	}
	menit(1)
	if s := berlaku(); s.Mode != wifiHotspot || !s.Darurat || s.Internet || s.Portal || s.SSID != "STB" || !u.p.daruratMenyala() || !slices.Equal(l.jejak, []string{"muat " + unitWifi}) {
		t.Fatalf("hotspot darurat tidak menyala: %+v %v", s, l.jejak)
	}
	if s := u.p.setelanWifi(); s.Mode != wifiMati {
		t.Errorf("setelan pemilik ikut berubah: %s", s.Mode)
	}
	if u.p.antarmukaHotspot() != "wlan0" {
		t.Error("firewall tidak tahu ada hotspot, jadi perangkat tidak bisa meminta alamat")
	}
	_, isi := u.web("GET", "/api/v1/wifi", nil)
	if d := urai(t, isi); d["mode"] != "mati" || d["darurat"] != true || d["darurat_menyala"] != true {
		t.Errorf("wifi_lihat: %s", isi)
	}
	// Panel terbuka langsung dari hotspot darurat, tanpa halaman sambutan.
	r := httptest.NewRequest("GET", "http://10.77.0.1/", nil)
	r.RemoteAddr = "10.77.0.21:4000"
	if w := httptest.NewRecorder(); u.p.belokSambutan(w, r) {
		t.Error("dibelokkan ke halaman sambutan")
	}

	// Nama dan sandi yang diganti selama darurat langsung dipancarkan.
	l.jejak = nil
	if x := u.selesai("PUT", "/api/v1/wifi/darurat", map[string]any{"nyala": true, "ssid": "STB Baru", "sandi": "rahasia456"}); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	if s := berlaku(); s.SSID != "STB Baru" || !s.Darurat || s.Kunci != kunciWifi("STB Baru", "rahasia456") || !slices.Equal(l.jejak, []string{"muat " + unitWifi}) {
		t.Errorf("nama baru belum dipancarkan: %+v %v", s, l.jejak)
	}

	// Jaringan kembali: WiFi kembali mati seperti pilihan pemilik.
	jaringan, l.jejak = true, nil
	menit(1)
	if s := berlaku(); s.Mode != wifiMati || s.Darurat || u.p.daruratMenyala() || u.p.antarmukaHotspot() != "" || !slices.Equal(l.jejak, []string{"henti " + unitWifi}) {
		t.Fatalf("hotspot darurat tidak dimatikan: %+v %v", s, l.jejak)
	}

	// WiFi baru yang dipilih selama darurat harus langsung dipakai, walau layanannya sudah jalan sebagai hotspot.
	jaringan = false
	menit(menitTanpaJaringan)
	l.jejak = nil
	if x := u.selesai("PUT", "/api/v1/wifi", map[string]any{"mode": "sambung", "ssid": "Rumah Baru", "sandi": "sandirumah"}); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	if s := berlaku(); s.Mode != wifiSambung || s.Darurat || s.SSIDSambung != "Rumah Baru" || !slices.Contains(l.jejak, "muat "+unitWifi) {
		t.Fatalf("WiFi baru tidak dipakai: %+v %v", s, l.jejak)
	}

	// Tetap tidak tersambung: darurat lagi, lalu WiFi yang tersimpan dicoba lagi, kecuali panel sedang dibuka dari sana.
	menit(menitTanpaJaringan)
	if !berlaku().Darurat {
		t.Fatal("hotspot darurat tidak menyala lagi setelah gagal menyambung")
	}
	u.p.dariHotspot(r)
	menit(menitCobaSambung + 1)
	if !berlaku().Darurat {
		t.Fatal("hotspot dimatikan padahal panel sedang dibuka dari sana")
	}
	u.p.wifi.dipakai = time.Now().Add(-2 * jedaDipakai)
	menit(1)
	if s := berlaku(); s.Mode != wifiSambung || s.Darurat {
		t.Fatalf("WiFi tersimpan tidak dicoba lagi: %+v", s)
	}

	// Panel atau STB dimulai ulang di tengah keadaan darurat: setelan pemilik dicoba dulu.
	menit(menitTanpaJaringan)
	k := &u.p.wifi
	k.darurat, k.daruratDibaca, k.tanpa, k.lama, k.dipakai = false, false, 0, 0, time.Time{}
	menit(1)
	if berlaku().Darurat {
		t.Fatal("sisa hotspot darurat tidak dibereskan setelah panel dimulai ulang")
	}

	menit(menitTanpaJaringan)
	if x := u.selesai("PUT", "/api/v1/wifi/darurat", map[string]any{"nyala": false}); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	if s := berlaku(); s.Darurat || s.Mode != wifiSambung || u.p.setelanWifi().Darurat {
		t.Errorf("pilihan dimatikan tetapi hotspotnya masih ada: %+v", s)
	}
	l.jejak = nil
	menit(5)
	if len(l.jejak) != 0 {
		t.Errorf("masih dijaga setelah dimatikan: %v", l.jejak)
	}
}

func TestSiapkanWifiAwal(t *testing.T) {
	folder := t.TempDir()
	if _, err := siapkanWifiAwal(folder, nil); err == nil {
		t.Error("disiapkan padahal tidak ada WiFi")
	}
	s, err := siapkanWifiAwal(folder, []string{"wlan0", "wlan1"})
	if err != nil {
		t.Fatal(err)
	}
	if !s.Darurat || s.Mode != wifiMati || s.Antarmuka != "wlan0" || cekSSID(s.SSID) != nil || strings.Contains(s.SSID, " ") || cekSandiWifi(s.SandiAwal) != nil || s.Kunci != kunciWifi(s.SSID, s.SandiAwal) {
		t.Errorf("setelan awal: %+v", s)
	}
	simpan, err := bukaSimpanan(folder)
	if err != nil {
		t.Fatal(err)
	}
	p := &Panel{folder: folder, simpan: simpan}
	if d := simpan.Lihat(); d.Wifi == nil || d.Wifi.SandiAwal != s.SandiAwal || d.Sandi != nil || !d.Setelan.CadanganAktif {
		t.Errorf("panel.json: %+v", d)
	}
	if !slices.Contains(p.halamanAktif(), "wifi") {
		t.Error("halaman WiFi belum ada di panel")
	}
	if _, err := siapkanWifiAwal(folder, []string{"wlan0"}); err == nil || simpan.Lihat().Wifi.SandiAwal != s.SandiAwal {
		t.Error("setelan yang sudah ada ditimpa")
	}
	// Sandi buatan pemasang dilupakan begitu diganti, dan tetap ada kalau tidak diganti.
	x := *s
	if err := x.aturHotspot(Arg{}); err != nil || x.SandiAwal == "" {
		t.Errorf("tanpa sandi baru: %v %q", err, x.SandiAwal)
	}
	if err := x.aturHotspot(Arg{"sandi": "sandibaru123"}); err != nil || x.SandiAwal != "" {
		t.Errorf("dengan sandi baru: %v %q", err, x.SandiAwal)
	}
}
