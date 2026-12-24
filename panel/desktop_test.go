package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktop(t *testing.T) {
	u := buatUji(t)
	minta := func(asal, jalur string) *httptest.ResponseRecorder {
		w, q := httptest.NewRecorder(), httptest.NewRequest("GET", jalur, nil)
		q.RemoteAddr, q.Host = asal, "127.0.0.1"
		u.p.ServeHTTP(w, q)
		return w
	}
	const stb, jaringan = "127.0.0.1:5000", "192.0.2.7:5000"
	// Mesin layar bukan bagian yang diatur sendiri: tidak tampil di daftar dan tidak bisa dinyalakan dari sana.
	if _, isi := u.api("baca", "GET", "/api/v1/modul", nil); strings.Contains(isi, `"id":"desktop"`) {
		t.Errorf("mesin layar tampil di daftar bagian: %s", isi)
	}
	if r, isi := u.web("POST", "/api/v1/modul", map[string]any{"modul": []string{"desktop"}}); r.StatusCode != 400 {
		t.Errorf("mesin layar dinyalakan tanpa plugin: %d %s", r.StatusCode, isi)
	}
	if w := minta(stb, "/layar/"); w.Code != 404 {
		t.Fatalf("halaman layar sebelum plugin dipasang: %d %s", w.Code, w.Body)
	}
	for _, x := range []string{"file:///etc/passwd", "javascript:alert(1)", "http://", "http://a b/", "http://x/$(id)", "http://u:s@192.0.2.1/", "ftp://192.0.2.1/"} {
		if cekAlamatDesktop(x) == nil {
			t.Errorf("alamat %q diterima", x)
		}
		if r, isi := u.web("POST", "/api/v1/plugin/desktop", map[string]any{"setelan": map[string]any{"alamat": x}}); r.StatusCode != 400 {
			t.Errorf("plugin dipasang dengan alamat %q: %d %s", x, r.StatusCode, isi)
		}
	}
	if x := u.selesai("POST", "/api/v1/plugin/desktop", nil); x.Keadaan != "selesai" {
		t.Fatalf("pasang: %+v", x)
	}
	beranda := u.p.alamatBeranda()
	if b, err := os.ReadFile(filepath.Join(u.p.folder, berkasDesktop)); err != nil || string(b) != beranda+"\n" || !strings.HasSuffix(beranda, "/layar/") {
		t.Fatalf("berkas alamat: %q %v", b, err)
	}
	if !u.p.modulAktif("desktop") {
		t.Fatal("layar tidak menyala setelah plugin dipasang")
	}
	// Halaman plugin hanya dijawab untuk browser di STB sendiri, tanpa login, dan hanya berkas yang tercatat di manifes.
	for jalur, isi := range map[string]string{"/layar/": "<title>Beranda</title>", "/layar/layar.js": "menuKonteks", "/layar/layar.css": "#dok", "/layar.json": `"nama":"AzzuraPanel"`} {
		if w := minta(stb, jalur); w.Code != 200 || !strings.Contains(w.Body.String(), isi) {
			t.Errorf("%s dari STB: %d", jalur, w.Code)
		}
		if w := minta(jaringan, jalur); w.Code != 403 {
			t.Errorf("%s dari jaringan: %d", jalur, w.Code)
		}
	}
	for _, jalur := range []string{"/layar/../panel.json", "/layar/%2e%2e/panel.json", "/layar/tidak-ada.js", "/layar/web/index.html"} {
		if w := minta(stb, jalur); w.Code != 404 {
			t.Errorf("%s terbuka: %d %s", jalur, w.Code, w.Body)
		}
	}
	// Panel hanya boleh dibingkai oleh beranda di STB sendiri.
	if h := minta(stb, "/layar.json").Header(); h.Get("X-Frame-Options") != "SAMEORIGIN" || !strings.Contains(h.Get("Content-Security-Policy"), "frame-src 'self' http://127.0.0.1:*; frame-ancestors 'self'") {
		t.Errorf("header bingkai dari STB: %q %q", h.Get("X-Frame-Options"), h.Get("Content-Security-Policy"))
	}
	if h := minta(jaringan, "/layar.json").Header(); h.Get("X-Frame-Options") != "DENY" || !strings.HasSuffix(h.Get("Content-Security-Policy"), "frame-ancestors 'none'") || strings.Contains(h.Get("Content-Security-Policy"), "frame-src") {
		t.Errorf("header bingkai dari jaringan: %q %q", h.Get("X-Frame-Options"), h.Get("Content-Security-Policy"))
	}
	// Setelan alamat mengganti halaman di layar, dan dikosongkan berarti kembali ke beranda.
	for _, alamat := range []string{"http://127.0.0.1:3000/kasir", ""} {
		if x := u.selesai("PUT", "/api/v1/plugin/desktop/setelan", map[string]any{"setelan": map[string]any{"alamat": alamat}}); x.Keadaan != "selesai" {
			t.Fatalf("setel %q: %+v", alamat, x)
		}
		ingin := alamat
		if ingin == "" {
			ingin = beranda
		}
		if b, _ := os.ReadFile(filepath.Join(u.p.folder, berkasDesktop)); string(b) != ingin+"\n" {
			t.Errorf("berkas alamat setelah disetel %q: %q", alamat, b)
		}
	}
	// Paket browsernya hanya bisa dicopot selama layarnya mati.
	terpasang := func() bool { ada, _ := u.p.mesinPlugin.Modul(cariModul("desktop")); return ada }
	if r, isi := u.web("POST", "/api/v1/modul/desktop/copot", nil); r.StatusCode != 409 || !terpasang() {
		t.Errorf("browser dicopot saat layar menyala: %d %s", r.StatusCode, isi)
	}
	if r, isi := u.web("POST", "/api/v1/modul/firewall/copot", nil); r.StatusCode != 400 {
		t.Errorf("bagian yang tidak boleh dicopot: %d %s", r.StatusCode, isi)
	}
	// Dimatikan: browsernya berhenti dan halamannya tidak dijawab lagi. Diaktifkan lagi: kembali.
	if x := u.selesai("PUT", "/api/v1/plugin/desktop/aktif", map[string]any{"aktif": false}); x.Keadaan != "selesai" || u.p.modulAktif("desktop") {
		t.Fatalf("matikan: %+v, layar menyala %v", x, u.p.modulAktif("desktop"))
	}
	if w := minta(stb, "/layar/"); w.Code != 404 {
		t.Errorf("halaman layar saat plugin mati: %d", w.Code)
	}
	// Dicopot: pluginnya tetap terpasang, dan paketnya dipasang lagi saat diaktifkan.
	if _, isi := u.web("GET", "/api/v1/plugin", nil); !strings.Contains(isi, `"mesin_terpasang":true`) {
		t.Errorf("daftar plugin tidak menyebut browsernya terpasang: %s", isi)
	}
	if x := u.selesai("POST", "/api/v1/modul/desktop/copot", nil); x.Keadaan != "selesai" || terpasang() {
		t.Fatalf("copot: %+v, masih terpasang %v", x, terpasang())
	}
	if r, isi := u.web("POST", "/api/v1/modul/desktop/copot", nil); r.StatusCode != 409 {
		t.Errorf("copot kedua kali: %d %s", r.StatusCode, isi)
	}
	if x, err := u.p.bacaPlugin("desktop"); err != nil || x.Aktif {
		t.Errorf("plugin setelah browsernya dicopot: %+v %v", x, err)
	}
	if x := u.selesai("PUT", "/api/v1/plugin/desktop/aktif", map[string]any{"aktif": true}); x.Keadaan != "selesai" || !u.p.modulAktif("desktop") || !terpasang() {
		t.Fatalf("aktifkan lagi: %+v", x)
	}
	// Dihapus: browsernya ikut dicopot, karena hanya plugin ini yang memakainya.
	if x := u.selesai("DELETE", "/api/v1/plugin/desktop", nil); x.Keadaan != "selesai" || u.p.modulAktif("desktop") || terpasang() {
		t.Fatalf("hapus: %+v, layar menyala %v, browser terpasang %v", x, u.p.modulAktif("desktop"), terpasang())
	}
	if _, err := os.Stat(filepath.Join(u.p.folderSkrip, "desktop")); !os.IsNotExist(err) {
		t.Errorf("halaman plugin masih ada setelah dihapus: %v", err)
	}
}

func TestPaketDibuang(t *testing.T) {
	keluaran := "Reading package lists...\nThe following packages will be REMOVED:\n  cage cog libwpe-1.0-1\nRemv cog [0.18.4-1]\nRemv cage [0.2.0-2]\nRemv libwpe-1.0-1:arm64 [1.16.2-1]\nConf mesa [1]\n"
	if l := paketDibuang(keluaran); strings.Join(l, " ") != "cog cage libwpe-1.0-1:arm64" {
		t.Errorf("paket yang dibuang: %q", l)
	}
	if l := paketDibuang("Reading package lists...\n0 upgraded, 0 newly installed, 0 to remove\n"); len(l) != 0 {
		t.Errorf("tidak ada yang dibuang, tetapi terbaca %q", l)
	}
	if copotModul("firewall") == nil || copotModul("lain") == nil {
		t.Error("bagian yang tidak boleh dicopot diterima")
	}
}
