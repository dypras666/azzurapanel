package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

func init() { alamatPlugin = "" } // uji tidak pernah menghubungi GitHub

// katalogUji menyediakan katalog dan skrip plugin dari server sementara, seperti yang nanti diambil dari GitHub.
func katalogUji(t *testing.T, skrip map[string][]byte, m ...Manifes) {
	t.Helper()
	for i := range m {
		if b := skrip[m[i].ID]; b != nil {
			h := sha256.Sum256(b)
			m[i].Berkas = &BerkasPlugin{SHA256: hex.EncodeToString(h[:]), Ukuran: len(b)}
		}
	}
	daftar, _ := json.Marshal(map[string]any{"format": 1, "plugin": m})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, nama, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		switch {
		case r.URL.Path == "/daftar.json":
			_, _ = w.Write(daftar)
		case nama == "index.js" && skrip[id] != nil:
			_, _ = w.Write(skrip[id])
		default:
			http.NotFound(w, r)
		}
	}))
	alamatPlugin = s.URL
	t.Cleanup(func() { s.Close(); alamatPlugin = "" })
}

var alatUji = Manifes{ID: "uji-alat", Nama: "Uji Alat", Versi: "1.0.0", Ket: "Plugin untuk uji.", Kelompok: "alat", Jenis: "alat", RAM: 30,
	Setelan: []SetelanPlugin{
		{Nama: "tujuan", Judul: "Tujuan", Jenis: "pilihan", Pilihan: []string{"a", "b"}, Bawaan: "a"},
		{Nama: "kunci", Judul: "Kunci", Jenis: "sandi", Wajib: true},
		{Nama: "khusus_b", Judul: "Khusus b", Jenis: "teks", Wajib: true, Untuk: "tujuan=b"},
		{Nama: "nyala", Judul: "Nyala", Jenis: "saklar"},
	},
	Tombol:  []TombolPlugin{{ID: "uji", Judul: "Uji sekarang"}},
	Pemicu:  []string{"cadangan"},
	Operasi: []string{"cadangan_daftar", "cadangan_unduh"},
	Info:    []InfoPlugin{{Judul: "Kunci", Isi: "Kuncinya {setelan.kunci}"}}}

func TestPluginAlat(t *testing.T) {
	u := buatUji(t)
	skrip := []byte("console.log('halo')\n")
	katalogUji(t, map[string][]byte{"uji-alat": skrip}, alatUji)
	jalur := "/api/v1/plugin/uji-alat"
	tugas := func(nama string, r *http.Response, isi string) *Tugas {
		t.Helper()
		if r.StatusCode != 202 {
			t.Fatalf("%s: %d %s", nama, r.StatusCode, isi)
		}
		x := u.tungguTugas(isi)
		if x.Galat != "" {
			t.Fatalf("%s: %s", nama, x.Galat)
		}
		return x
	}

	r, isi := u.api("baca", "GET", "/api/v1/plugin", nil)
	l, _ := urai(t, isi)["plugin"].([]any)
	// Plugin bawaan panel ikut tampil di daftar, jadi yang dicari hanya plugin uji.
	i := slices.IndexFunc(l, func(x any) bool { return x.(map[string]any)["id"] == "uji-alat" })
	if r.StatusCode != 200 || i < 0 || l[i].(map[string]any)["terpasang"] != false || urai(t, isi)["sumber"] != "github" {
		t.Fatalf("daftar: %d %s", r.StatusCode, isi)
	}
	if r, _ := u.api("baca", "POST", jalur, map[string]any{"setelan": map[string]string{"kunci": "x"}}); r.StatusCode != 403 {
		t.Errorf("izin baca bisa memasang plugin: %d", r.StatusCode)
	}
	for nama, setelan := range map[string]map[string]string{"wajib kosong": {}, "pilihan salah": {"kunci": "x", "tujuan": "c"}, "tidak dikenal": {"kunci": "x", "lain": "y"}, "syarat belum lengkap": {"kunci": "x", "tujuan": "b"}} {
		if r, isi := u.api("kelola", "POST", jalur, map[string]any{"setelan": setelan}); r.StatusCode != 400 {
			t.Errorf("%s: %d %s", nama, r.StatusCode, isi)
		}
	}
	if r, _ := u.api("kelola", "POST", "/api/v1/plugin/tidak-ada", nil); r.StatusCode != 404 {
		t.Errorf("plugin di luar katalog: %d", r.StatusCode)
	}

	r, isi = u.api("kelola", "POST", jalur, map[string]any{"setelan": map[string]string{"kunci": "rahasia-123"}})
	tugas("pasang", r, isi)
	if b, err := os.ReadFile(filepath.Join(u.p.folderSkrip, "uji-alat", "index.js")); err != nil || !bytes.Equal(b, skrip) {
		t.Fatalf("skrip tidak tersimpan: %v", err)
	}
	r, isi = u.api("baca", "GET", jalur, nil)
	m := urai(t, isi)
	if r.StatusCode != 200 || strings.Contains(isi, "rahasia-123") || m["nilai"].(map[string]any)["tujuan"] != "a" || m["nilai"].(map[string]any)["nyala"] != "tidak" || len(m["terisi"].([]any)) != 1 {
		t.Errorf("rincian membocorkan rahasia atau isinya salah: %s", isi)
	}
	if r, _ := u.api("baca", "GET", jalur+"/rahasia", nil); r.StatusCode != 403 {
		t.Errorf("izin baca bisa melihat rahasia: %d", r.StatusCode)
	}
	if r, isi := u.api("kelola", "GET", jalur+"/rahasia", nil); r.StatusCode != 200 || !strings.Contains(isi, "Kuncinya rahasia-123") {
		t.Errorf("rahasia: %d %s", r.StatusCode, isi)
	}

	// Isian rahasia yang dikosongkan tidak berubah; syarat "untuk" baru berlaku setelah pilihannya dipilih.
	r, isi = u.api("kelola", "PUT", jalur+"/setelan", map[string]any{"setelan": map[string]string{"tujuan": "b", "khusus_b": "isi", "kunci": ""}})
	tugas("setel", r, isi)
	if x, err := u.p.bacaPlugin("uji-alat"); err != nil || x.Setelan["kunci"] != "rahasia-123" || x.Setelan["khusus_b"] != "isi" {
		t.Errorf("setelan setelah diubah: %v %+v", err, x)
	}

	if r, _ := u.api("kelola", "POST", jalur+"/jalankan", map[string]any{"tombol": "lain"}); r.StatusCode != 404 {
		t.Errorf("tombol yang tidak ada: %d", r.StatusCode)
	}
	r, isi = u.api("kelola", "POST", jalur+"/jalankan", map[string]any{"tombol": "uji"})
	if h, _ := tugas("jalankan", r, isi).Hasil.(map[string]any); h["pesan"] == "" || h["pesan"] == nil {
		t.Errorf("tombol tidak memberi pesan: %+v", h)
	}
	if x, _ := u.p.bacaPlugin("uji-alat"); x.Terakhir == nil || !x.Terakhir.Berhasil || x.Terakhir.Pemicu != "tombol uji" {
		t.Errorf("hasil tombol tidak dicatat: %+v", x.Terakhir)
	}
	if _, err := os.Stat(u.p.berkasMasukan("uji-alat")); err == nil {
		t.Error("berkas masukan berisi token tertinggal setelah skrip selesai")
	}
	if len(u.p.plugin.token) != 0 {
		t.Error("token sementara plugin masih berlaku setelah skrip selesai")
	}
	if r, isi := u.api("baca", "GET", jalur+"/log", nil); r.StatusCode != 200 || urai(t, isi)["log"] == "" {
		t.Errorf("log: %d %s", r.StatusCode, isi)
	}

	u.p.picu(contextUji, "cadangan", map[string]any{"berkas": []string{"a.sql.gz"}})
	if x, _ := u.p.bacaPlugin("uji-alat"); x.Terakhir == nil || x.Terakhir.Pemicu != "cadangan" {
		t.Errorf("pemicu cadangan tidak menjalankan plugin: %+v", x.Terakhir)
	}

	r, isi = u.api("kelola", "PUT", jalur+"/aktif", map[string]any{"aktif": false})
	tugas("matikan", r, isi)
	if r, _ := u.api("kelola", "POST", jalur+"/jalankan", map[string]any{"tombol": "uji"}); r.StatusCode != 409 {
		t.Errorf("plugin mati masih bisa dijalankan: %d", r.StatusCode)
	}
	if len(u.p.pelanggan("cadangan")) != 0 {
		t.Error("plugin mati masih berlangganan pemicu")
	}

	if r, _ := u.api("kelola", "DELETE", jalur, nil); r.StatusCode != 403 {
		t.Errorf("izin kelola bisa menghapus plugin: %d", r.StatusCode)
	}
	r, isi = u.api("penuh", "DELETE", jalur, nil)
	tugas("hapus", r, isi)
	if r, _ := u.api("baca", "GET", jalur, nil); r.StatusCode != 404 {
		t.Errorf("plugin masih ada setelah dihapus: %d", r.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(u.p.folderSkrip, "uji-alat")); err == nil {
		t.Error("skrip tertinggal setelah plugin dihapus")
	}
}

func TestSkripPluginDiperiksa(t *testing.T) {
	u := buatUji(t)
	m := alatUji
	katalogUji(t, map[string][]byte{"uji-alat": []byte("console.log('asli')\n")}, m)
	// Katalog sudah diambil; sesudah itu isi skrip di server diganti orang.
	if _, err := u.p.cariKatalog(contextUji, "uji-alat"); err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("console.log('palsu')\n")) }))
	defer s.Close()
	alamatPlugin = s.URL
	r, isi := u.api("kelola", "POST", "/api/v1/plugin/uji-alat", map[string]any{"setelan": map[string]string{"kunci": "x"}})
	if r.StatusCode != 202 {
		t.Fatalf("%d %s", r.StatusCode, isi)
	}
	if x := u.tungguTugas(isi); !strings.Contains(x.Galat, "berbeda dari yang dicatat katalog") {
		t.Errorf("skrip yang diubah tetap dipasang: %q", x.Galat)
	}
	if _, err := os.Stat(filepath.Join(u.p.folderSkrip, "uji-alat", "index.js")); err == nil {
		t.Error("skrip palsu tersimpan")
	}
}

func TestTokenPlugin(t *testing.T) {
	u := buatUji(t)
	token := awalanToken + kunciAcak()
	u.p.plugin.token = map[string]*Pelaku{hashKunci(token): {Lewat: "plugin", Nama: "plugin uji", Izin: IzinKelola, boleh: []string{"cadangan_daftar"}}}
	minta := func(metode, jalur string) int {
		r, _ := u.minta(metode, "/api/v1"+jalur, nil, func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) })
		return r.StatusCode
	}
	if k := minta("GET", "/cadangan"); k != 200 {
		t.Errorf("operasi yang diminta manifes ditolak: %d", k)
	}
	for _, x := range [][2]string{{"GET", "/database"}, {"GET", "/plugin"}, {"POST", "/cadangan"}, {"GET", "/cadangan/x_manual_20260101-000000.sql.gz/unduh"}, {"GET", "/operasi"}} {
		if k := minta(x[0], x[1]); k != 403 && !(x[1] == "/operasi" && k == 200) {
			t.Errorf("%s %s: token plugin boleh memakai operasi di luar manifesnya: %d", x[0], x[1], k)
		}
	}
	r, isi := u.minta("GET", "/api/v1/operasi", nil, func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) })
	if l, _ := urai(t, isi)["operasi"].([]any); r.StatusCode != 200 || len(l) != 1 {
		t.Errorf("daftar operasi untuk token plugin: %d, %d operasi", r.StatusCode, len(l))
	}
	if r, _ := u.minta("POST", "/mcp", []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{`+metaUji+`}}`), func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Accept", "application/json, text/event-stream")
		r.Header.Set("MCP-Protocol-Version", "2026-07-28")
		r.Header.Set("Mcp-Method", "tools/list")
	}); r.StatusCode == 200 {
		t.Error("token plugin diterima di MCP")
	}
	if o := u.p.pelakuPlugin(token, "192.168.1.20"); o != nil {
		t.Error("token plugin diterima dari luar STB")
	}
	u.p.plugin.token = nil
	if k := minta("GET", "/cadangan"); k != 401 {
		t.Errorf("token plugin masih berlaku setelah skripnya selesai: %d", k)
	}
}

func TestPluginContainer(t *testing.T) {
	u := buatUji(t)
	katalogUji(t, nil, Manifes{ID: "uji-wadah", Nama: "Uji Wadah", Versi: "2.1", Ket: "Container untuk uji.", Kelompok: "database", Jenis: "container", Ukuran: 40, RAM: 12,
		Setelan:   []SetelanPlugin{{Nama: "batas", Judul: "Batas memori", Jenis: "angka", Bawaan: "64", Min: 16, Maks: 512}},
		Container: &WadahPlugin{Image: "docker.io/valkey/valkey:8-alpine", Port: 6379, Env: map[string]string{"SANDI": "{sandi}", "BATAS": "{setelan.batas}"}, Volume: []string{"data:/data"}, MemoriMB: 96},
		Info:      []InfoPlugin{{Judul: "Alamat", Isi: "redis://:{sandi}@{ip}:{port}"}}})
	jalur := "/api/v1/plugin/uji-wadah"
	selesai := func(nama string, r *http.Response, isi string) {
		t.Helper()
		if r.StatusCode != 202 {
			t.Fatalf("%s: %d %s", nama, r.StatusCode, isi)
		}
		if x := u.tungguTugas(isi); x.Galat != "" {
			t.Fatalf("%s: %s", nama, x.Galat)
		}
	}
	r, isi := u.api("kelola", "POST", jalur, nil)
	selesai("pasang", r, isi)
	x, err := u.p.bacaPlugin("uji-wadah")
	if err != nil || x.Port < portPlugin || len(x.Sandi) < 16 || !x.Aktif {
		t.Fatalf("catatan plugin: %v %+v", err, x)
	}
	c, err := u.p.wadah.Lihat(contextUji, awalanPlugin+"uji-wadah")
	if err != nil {
		t.Fatalf("container plugin tidak dibuat: %v", err)
	}
	_ = c
	if siapa := u.p.portDipakai(contextUji)[x.Port]; siapa == "" {
		t.Error("port plugin tidak tercatat sebagai terpakai")
	}
	if r, isi := u.api("baca", "GET", jalur, nil); r.StatusCode != 200 || strings.Contains(isi, x.Sandi) || !strings.Contains(isi, samaran) {
		t.Errorf("rincian membocorkan sandi: %s", isi)
	}
	if r, isi := u.api("kelola", "GET", jalur+"/rahasia", nil); r.StatusCode != 200 || !strings.Contains(isi, "redis://:"+x.Sandi+"@") {
		t.Errorf("rahasia: %d %s", r.StatusCode, isi)
	}
	// Container milik plugin tidak bisa dihapus atau ditiru dari halaman Container.
	if r, _ := u.api("penuh", "DELETE", "/api/v1/container/"+awalanPlugin+"uji-wadah", nil); r.StatusCode != 409 {
		t.Errorf("container plugin bisa dihapus dari halaman Container: %d", r.StatusCode)
	}
	if r, _ := u.api("kelola", "POST", "/api/v1/container", map[string]any{"nama": awalanPlugin + "lain", "image": "docker.io/library/redis:7-alpine"}); r.StatusCode != 400 {
		t.Errorf("awalan nama plugin bisa dipakai container biasa: %d", r.StatusCode)
	}
	r, isi = u.api("kelola", "PUT", jalur+"/aktif", map[string]any{"aktif": false})
	selesai("matikan", r, isi)
	if _, err := u.p.wadah.Lihat(contextUji, awalanPlugin+"uji-wadah"); err == nil {
		t.Error("plugin yang dimatikan masih punya container")
	}
	r, isi = u.api("kelola", "PUT", jalur+"/aktif", map[string]any{"aktif": true})
	selesai("aktifkan", r, isi)
	if y, _ := u.p.bacaPlugin("uji-wadah"); y.Port != x.Port || y.Sandi != x.Sandi {
		t.Error("port atau sandi plugin berubah setelah dimatikan lalu diaktifkan lagi")
	}
	r, isi = u.api("penuh", "DELETE", jalur+"?hapus_data=true", nil)
	selesai("hapus", r, isi)
	if _, err := u.p.wadah.Lihat(contextUji, awalanPlugin+"uji-wadah"); err == nil {
		t.Error("container tertinggal setelah plugin dihapus")
	}
	if _, err := os.Stat(filepath.Join(u.p.folderPlugin, "uji-wadah")); err == nil {
		t.Error("folder data tertinggal walau diminta dihapus")
	}
}

// Plugin yang memakai jaringan STB membuka port-nya sendiri, jadi port itu dicatat terpakai dan dibuka di firewall selama aktif.
func TestPluginJaringanSTB(t *testing.T) {
	u := buatUji(t)
	m := Manifes{ID: "uji-siaran", Nama: "Uji Siaran", Versi: "1.0", Ket: "Untuk uji.", Kelompok: "alat", Jenis: "container",
		Container: &WadahPlugin{Image: "docker.io/library/a:1", Port: 8100, JaringanSTB: []string{"8765/tcp", "10009/udp"}, Env: map[string]string{"PORT": "{port}"}, MemoriMB: 64}}
	if err := u.p.periksaManifes(&m); err != nil {
		t.Fatal(err)
	}
	for nama, l := range map[string][]string{"port panel": {"8088/tcp"}, "port rendah": {"80/tcp"}, "port aneh": {"x"}} {
		x, c := m, *m.Container
		c.JaringanSTB, x.Container = l, &c
		if u.p.periksaManifes(&x) == nil {
			t.Errorf("%s diterima", nama)
		}
	}
	x := &PluginTerpasang{Manifes: m, Aktif: true, Port: 8123}
	s, err := u.p.spekPlugin(x)
	if err != nil || !s.jaringanSTB || len(s.Port) > 0 || s.Env["PORT"] != "8123" {
		t.Errorf("%v %+v", err, s)
	}
	terbuka := func() (l []string) {
		if err := u.p.simpanPlugin(x); err != nil {
			t.Fatal(err)
		}
		for _, y := range u.p.portTerbuka(u.p.setelanFirewall()) {
			if y.Asal == "plugin" {
				l = append(l, fmt.Sprintf("%d/%s", y.Port, y.Proto))
			}
		}
		return l
	}
	if l := strings.Join(terbuka(), " "); l != "8123/tcp 8765/tcp 10009/udp" {
		t.Error("firewall:", l)
	}
	if d := u.p.portDipakai(contextUji); d[8765] == "" || d[8123] == "" {
		t.Error("port tetapnya tidak tercatat terpakai")
	}
	if x.Aktif = false; len(terbuka()) > 0 {
		t.Error("port plugin yang dimatikan masih terbuka")
	}
}

// Halaman plugin yang memakai login panel menerima izin sekali pakai, dan hanya dari yang boleh mengelola.
func TestPluginMasuk(t *testing.T) {
	u := buatUji(t)
	m := Manifes{ID: "uji-masuk", Nama: "Uji Masuk", Versi: "1.0", Ket: "Untuk uji.", Kelompok: "alat", Jenis: "container",
		Container: &WadahPlugin{Image: "docker.io/library/a:1", Port: 8100, Buka: true, Masuk: true, Env: map[string]string{"SANDI": "{sandi}"}, MemoriMB: 64}}
	if err := u.p.periksaManifes(&m); err != nil {
		t.Fatal(err)
	}
	tanpa, c := m, *m.Container
	c.Env, tanpa.Container = nil, &c
	if u.p.periksaManifes(&tanpa) == nil {
		t.Error("manifes tanpa sandi diterima")
	}
	x := &PluginTerpasang{Manifes: m, Aktif: true, Port: 8123, Sandi: "sandi-uji-rahasia"}
	if err := u.p.simpanPlugin(x); err != nil {
		t.Fatal(err)
	}
	const jalur = "/api/v1/plugin/uji-masuk/masuk"
	if r, _ := u.api("baca", "POST", jalur, nil); r.StatusCode != 403 {
		t.Errorf("izin baca bisa masuk: %d", r.StatusCode)
	}
	r, isi := u.api("kelola", "POST", jalur, nil)
	d := urai(t, isi)
	izin, ada := strings.CutPrefix(fmt.Sprint(d["jalur"]), "/masuk?izin=")
	f := strings.Split(izin, ".")
	if r.StatusCode != 200 || !ada || len(f) != 3 || fmt.Sprint(d["port"]) != "8123" || strings.Contains(isi, x.Sandi) {
		t.Fatalf("%d %s", r.StatusCode, isi)
	}
	h := hmac.New(sha256.New, []byte(x.Sandi))
	h.Write([]byte("masuk|" + f[0] + "." + f[1]))
	if n, _ := strconv.ParseInt(f[0], 10, 64); hex.EncodeToString(h.Sum(nil)) != f[2] || time.Until(time.Unix(n, 0)) > time.Minute {
		t.Error("izinnya salah:", izin)
	}
	if d["host"] != "" {
		t.Errorf("host tanpa alamat publik: %v", d["host"])
	}
	if err := u.p.simpan.Ubah(func(d *Data) error {
		d.Cepat = &AlamatPublik{Host: "acak.trycloudflare.com", Tujuan: "port", Port: 8123}
		d.Cloudflare = &AkunCloudflare{Alamat: []AlamatPublik{{Host: "panel.contoh.com", Tujuan: "panel"}, {Host: "lain.contoh.com", Tujuan: "port", Port: 8124}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, isi := u.api("kelola", "POST", jalur, nil); urai(t, isi)["host"] != "acak.trycloudflare.com" {
		t.Error("alamat sementara tidak diberikan:", isi)
	}
	_ = u.p.simpan.Ubah(func(d *Data) error {
		d.Cloudflare.Alamat = append(d.Cloudflare.Alamat, AlamatPublik{Host: "cctv.contoh.com", Tujuan: "port", Port: 8123})
		return nil
	})
	if _, isi := u.api("kelola", "POST", jalur, nil); urai(t, isi)["host"] != "cctv.contoh.com" {
		t.Error("alamat tetap tidak didahulukan:", isi)
	}
	x.Aktif = false
	if err := u.p.simpanPlugin(x); err != nil {
		t.Fatal(err)
	}
	if r, _ := u.api("kelola", "POST", jalur, nil); r.StatusCode < 400 {
		t.Error("plugin yang mati masih memberi izin")
	}
}

// Versi program dipilih saat memasang, tetap dipakai saat plugin diperbarui, dan tidak bisa diganti tanpa memasang ulang.
func TestVersiPlugin(t *testing.T) {
	u := buatUji(t)
	versi := func(nama, tag, sidik string, volume ...string) VersiWadah {
		return VersiWadah{Nama: nama, Image: "docker.io/library/" + tag + "@sha256:" + strings.Repeat(sidik, 64), Ket: "Versi " + nama, Volume: volume}
	}
	wadah := func(id, v string, volume []string, l ...VersiWadah) Manifes {
		c := &WadahPlugin{Image: "docker.io/library/redis:7-alpine", Port: 5432, Env: map[string]string{"SANDI": "{sandi}"}, Volume: volume, MemoriMB: 96}
		if len(l) > 0 {
			c.Image, c.Versi = l[0].Image, l
		}
		return Manifes{ID: id, Nama: "Uji " + id, Versi: v, Ket: "Container untuk uji.", Kelompok: "database", Jenis: "container", Container: c}
	}
	data := []string{"data:/var/lib/postgresql"}
	v18, v17 := versi("18", "postgres:18.7-alpine", "a"), versi("17", "postgres:17.12-alpine", "b", "data17:/var/lib/postgresql/data")
	katalogUji(t, nil, wadah("berversi", "1.0", data, v18, v17), wadah("tunggal", "1.0", nil, versi("6.3", "adminer:6.3.2", "c")), wadah("polos", "1.0", data))
	lihat := func(id string) map[string]any {
		t.Helper()
		_, isi := u.api("baca", "GET", "/api/v1/plugin?segarkan=true", nil)
		l, _ := urai(t, isi)["plugin"].([]any)
		for _, x := range l {
			if m, _ := x.(map[string]any); m["id"] == id {
				return m
			}
		}
		t.Fatalf("plugin %s tidak ada di daftar: %s", id, isi)
		return nil
	}
	pasang := func(id string, isian map[string]any) {
		t.Helper()
		r, isi := u.api("kelola", "POST", "/api/v1/plugin/"+id, isian)
		if r.StatusCode != 202 {
			t.Fatalf("pasang %s %v: %d %s", id, isian, r.StatusCode, isi)
		}
		if x := u.tungguTugas(isi); x.Galat != "" {
			t.Fatalf("pasang %s %v: %s", id, isian, x.Galat)
		}
	}
	ditolak := func(id, minta string, status int, kata ...string) {
		t.Helper()
		isian := map[string]any{}
		if minta != "" {
			isian["versi_program"] = minta
		}
		r, isi := u.api("kelola", "POST", "/api/v1/plugin/"+id, isian)
		if r.StatusCode != status {
			t.Fatalf("pasang %s versi %q: status %d, mau %d: %s", id, minta, r.StatusCode, status, isi)
		}
		for _, k := range kata {
			if !strings.Contains(isi, k) {
				t.Errorf("pasang %s versi %q: pesannya tidak menyebut %q: %s", id, minta, k, isi)
			}
		}
	}
	// terpasang memeriksa catatan plugin dan container yang benar-benar dibuat.
	terpasang := func(id, nama, image, volume string) {
		t.Helper()
		x, err := u.p.bacaPlugin(id)
		if err != nil || x.VersiProgram != nama || x.Manifes.Container.Image != image || len(x.Manifes.Container.Versi) != 0 {
			t.Fatalf("catatan %s: mau versi %q dengan image %s: %v %+v", id, nama, image, err, x)
		}
		c, err := u.p.wadah.Lihat(contextUji, awalanPlugin+id)
		if err != nil || c.Image != image || volume != "" && !slices.Contains(c.Volume, FolderPlugin+"/"+id+"/"+volume) || volume == "" && len(c.Volume) != 0 {
			t.Fatalf("container %s: mau image %s dan volume %q: %v %+v", id, image, volume, err, c)
		}
	}

	if l, _ := lihat("berversi")["pilihan_versi"].([]any); len(l) != 2 || l[0].(map[string]any)["nama"] != "18" || l[1].(map[string]any)["image"] != v17.Image || l[1].(map[string]any)["volume"] != nil {
		t.Fatalf("pilihan versi di daftar: %v", l)
	}
	ditolak("berversi", "15", 400, "18, 17")
	ditolak("berversi", "17 atau 18", 400, "pilihan_versi")
	ditolak("polos", "18", 400, "tidak punya pilihan versi")
	if _, err := u.p.bacaPlugin("berversi"); err == nil {
		t.Fatal("pilihan yang ditolak tetap memasang plugin")
	}

	pasang("berversi", map[string]any{"versi_program": "17"})
	terpasang("berversi", "17", v17.Image, "data17:/var/lib/postgresql/data")
	if m := lihat("berversi"); m["versi_program"] != "17" || m["image"] != v17.Image || m["ada_pembaruan"] != false || m["versi_usang"] != nil {
		t.Errorf("daftar setelah dipasang: %v", m)
	}
	ditolak("berversi", "18", 409, "versi 17", "cadangkan", "hapus plugin ini beserta datanya", "pasang lagi")
	terpasang("berversi", "17", v17.Image, "data17:/var/lib/postgresql/data")
	pasang("berversi", map[string]any{"versi_program": "17"}) // versi yang sama boleh disebut lagi

	// Katalog membawa image baru untuk kedua versi. Yang terpasang tetap di versi 17.
	v18b, v17b := versi("18", "postgres:18.8-alpine", "d"), versi("17", "postgres:17.13-alpine", "e", "data17:/var/lib/postgresql/data")
	katalogUji(t, nil, wadah("berversi", "1.1", data, v18b, v17b), wadah("tunggal", "1.0", nil, versi("6.3", "adminer:6.3.2", "c")))
	if m := lihat("berversi"); m["ada_pembaruan"] != true || m["versi_program"] != "17" || m["image"] != v17.Image {
		t.Errorf("daftar sebelum diperbarui: %v", m)
	}
	pasang("berversi", nil)
	terpasang("berversi", "17", v17b.Image, "data17:/var/lib/postgresql/data")

	// Plugin yang dipasang panel 1.0.0 belum mencatat versinya: dikenali dari tag image-nya.
	x, _ := u.p.bacaPlugin("berversi")
	x.VersiProgram, x.Manifes.Versi = "", "1.0"
	if err := u.p.simpanPlugin(x); err != nil {
		t.Fatal(err)
	}
	if m := lihat("berversi"); m["versi_program"] != "17" || m["ada_pembaruan"] != true {
		t.Errorf("daftar untuk catatan lama: %v", m)
	}
	ditolak("berversi", "18", 409, "versi 17")
	pasang("berversi", nil)
	terpasang("berversi", "17", v17b.Image, "data17:/var/lib/postgresql/data")

	// Versi 17 dicabut dari katalog: plugin yang menyimpan data tidak dipindahkan diam-diam ke versi lain.
	// Plugin tanpa data mengikuti saja pilihan yang baru.
	pasang("tunggal", nil)
	terpasang("tunggal", "6.3", versi("6.3", "adminer:6.3.2", "c").Image, "")
	v64 := versi("6.4", "adminer:6.4.0", "f")
	katalogUji(t, nil, wadah("berversi", "1.2", data, v18b), wadah("tunggal", "1.1", nil, v64))
	if m := lihat("berversi"); m["versi_usang"] != true || m["ada_pembaruan"] != false || m["versi_program"] != "17" {
		t.Errorf("daftar setelah versinya dicabut: %v", m)
	}
	ditolak("berversi", "", 409, "versi 17", "sudah tidak ada di katalog", "hapus plugin ini beserta datanya")
	terpasang("berversi", "17", v17b.Image, "data17:/var/lib/postgresql/data")
	if m := lihat("tunggal"); m["ada_pembaruan"] != true || m["versi_usang"] != nil {
		t.Errorf("daftar plugin tanpa data: %v", m)
	}
	pasang("tunggal", nil)
	terpasang("tunggal", "6.4", v64.Image, "")

	// Jalan yang disarankan pesannya: hapus beserta datanya, lalu pasang lagi dengan versi lain.
	r, isi := u.api("penuh", "DELETE", "/api/v1/plugin/berversi?hapus_data=true", nil)
	if x := u.tungguTugas(isi); r.StatusCode != 202 || x.Galat != "" {
		t.Fatalf("hapus: %d %s", r.StatusCode, isi)
	}
	pasang("berversi", nil)
	terpasang("berversi", "18", v18b.Image, "data:/var/lib/postgresql")
}

func TestVersiCocok(t *testing.T) {
	t.Parallel()
	sidik := "@sha256:" + strings.Repeat("a", 64)
	for _, x := range []struct {
		image, nama string
		mau         bool
	}{
		{"docker.io/library/postgres:17.12-alpine3.25" + sidik, "17", true},
		{"docker.io/library/postgres:17.12-alpine3.25" + sidik, "17.12", true},
		{"docker.io/library/postgres:17.12-alpine3.25" + sidik, "1", false},
		{"docker.io/library/postgres:17.12-alpine3.25" + sidik, "17.1", false},
		{"docker.io/library/postgres:17" + sidik, "17", true},
		{"docker.io/valkey/valkey:9.2.2-alpine", "9", true},
		{"reg.rumah.net:5000/a/b" + sidik, "5000", false},
		{"docker.io/library/postgres:17" + sidik, "", false},
	} {
		if versiCocok(x.image, x.nama) != x.mau {
			t.Errorf("versiCocok(%s, %q) seharusnya %v", x.image, x.nama, x.mau)
		}
	}
}

func TestManifesDitolak(t *testing.T) {
	u := buatUji(t)
	baik := func() Manifes {
		return Manifes{ID: "contoh", Nama: "Contoh", Versi: "1.0", Ket: "Contoh.", Kelompok: "alat", Jenis: "container", Container: &WadahPlugin{Image: "docker.io/library/redis:7-alpine", MemoriMB: 64}}
	}
	if m := baik(); u.p.periksaManifes(&m) != nil {
		t.Fatal("manifes yang benar ditolak")
	}
	sidik := "@sha256:" + strings.Repeat("a", 64)
	v7, v6 := VersiWadah{Nama: "7", Image: "docker.io/library/redis:7.4-alpine" + sidik}, VersiWadah{Nama: "6", Image: "docker.io/library/redis:6.2-alpine" + sidik, Ket: "Seri lama", Volume: []string{"data6:/data"}}
	versi := func(m *Manifes, v ...VersiWadah) { m.Container.Image, m.Container.Versi = v[0].Image, v }
	v6lain := func(ubah func(*VersiWadah)) VersiWadah { v := v6; ubah(&v); return v }
	if m := baik(); func() bool { versi(&m, v7, v6); return u.p.periksaManifes(&m) != nil }() {
		t.Fatal("manifes dengan pilihan versi yang benar ditolak")
	}
	for nama, ubah := range map[string]func(*Manifes){
		"id aneh":                func(m *Manifes) { m.ID = "../x" },
		"image tanpa tag":        func(m *Manifes) { m.Container.Image = "docker.io/library/redis" },
		"volume keluar folder":   func(m *Manifes) { m.Container.Volume = []string{"data:/data/../../etc"} },
		"memori berlebihan":      func(m *Manifes) { m.Container.MemoriMB = 4096 },
		"isian tak dikenal":      func(m *Manifes) { m.Container.Env = map[string]string{"A": "{rahasia_panel}"} },
		"kelompok tak dikenal":   func(m *Manifes) { m.Kelompok = "lain" },
		"container dengan skrip": func(m *Manifes) { m.Operasi = []string{"cadangan_daftar"} },
		"alat tanpa hash":        func(m *Manifes) { m.Jenis, m.Container = "alat", nil },
		"alat minta izin penuh": func(m *Manifes) {
			m.Jenis, m.Container, m.Berkas, m.Operasi = "alat", nil, &BerkasPlugin{SHA256: strings.Repeat("a", 64), Ukuran: 10}, []string{"plugin_hapus"}
		},
		"alat minta operasi tak ada": func(m *Manifes) {
			m.Jenis, m.Container, m.Berkas, m.Operasi = "alat", nil, &BerkasPlugin{SHA256: strings.Repeat("a", 64), Ukuran: 10}, []string{"tidak_ada"}
		},
		"versi tanpa sidik": func(m *Manifes) {
			versi(m, v7, v6lain(func(v *VersiWadah) { v.Image = "docker.io/library/redis:6.2-alpine" }))
		},
		"versi bernama sama":         func(m *Manifes) { versi(m, v7, v6, v6) },
		"versi pertama bukan bawaan": func(m *Manifes) { versi(m, v7, v6); m.Container.Image = v6.Image },
		"versi pertama ubah resep":   func(m *Manifes) { versi(m, VersiWadah{Nama: "7", Image: v7.Image, Volume: []string{"lain:/data"}}, v6) },
		"tag beda dari nama versi":   func(m *Manifes) { versi(m, v7, v6lain(func(v *VersiWadah) { v.Nama = "5" })) },
		"nama versi aneh":            func(m *Manifes) { versi(m, v7, v6lain(func(v *VersiWadah) { v.Nama = "6 lama" })) },
		"keterangan versi panjang":   func(m *Manifes) { versi(m, v7, v6lain(func(v *VersiWadah) { v.Ket = strings.Repeat("x", 121) })) },
		"volume versi keluar folder": func(m *Manifes) {
			versi(m, v7, v6lain(func(v *VersiWadah) { v.Volume = []string{"data:/data/../../etc"} }))
		},
		"volume versi kosong": func(m *Manifes) { versi(m, v7, v6lain(func(v *VersiWadah) { v.Volume = []string{} })) },
		"isian versi tak dikenal": func(m *Manifes) {
			versi(m, v7, v6lain(func(v *VersiWadah) { v.Env = map[string]string{"A": "{rahasia_panel}"} }))
		},
		"versi terlalu banyak": func(m *Manifes) {
			l := []VersiWadah{v7}
			for i := range 8 {
				l = append(l, VersiWadah{Nama: "6." + string(rune('0'+i)), Image: "docker.io/library/redis:6." + string(rune('0'+i)) + "-alpine" + sidik})
			}
			versi(m, l...)
		},
		"skrip terlalu besar": func(m *Manifes) {
			m.Jenis, m.Container, m.Berkas = "alat", nil, &BerkasPlugin{SHA256: strings.Repeat("a", 64), Ukuran: maksSkrip + 1}
		},
	} {
		m := baik()
		if ubah(&m); u.p.periksaManifes(&m) == nil {
			t.Errorf("%s: manifes diterima", nama)
		}
	}
}

func TestModul(t *testing.T) {
	u := buatUji(t)
	aktif := func() []any {
		_, isi := u.web("GET", "/api/v1/saya", nil)
		l, _ := urai(t, isi)["modul"].([]any)
		return l
	}
	// Mesin milik plugin (misalnya WiFi) tidak tampil di daftar bagian dan baru menyala lewat pluginnya.
	// Yang aktif sejak awal: semua kecuali yang baru menyala atas permintaan, termasuk mesin layar milik plugin.
	tampak, awal := 0, 0
	for _, m := range daftarModul {
		if !m.dalam {
			tampak++
		}
		if !m.pilihan {
			awal++
		}
	}
	if l := aktif(); len(l) != awal || slices.Contains(l, any("wifi")) || slices.Contains(l, any("waf")) {
		t.Fatalf("bagian aktif di awal: %v", l)
	}
	r, isi := u.api("baca", "GET", "/api/v1/modul", nil)
	if l, _ := urai(t, isi)["modul"].([]any); r.StatusCode != 200 || len(l) != tampak || l[0].(map[string]any)["kelompok"] != "utama" {
		t.Fatalf("daftar bagian: %d %s", r.StatusCode, isi)
	}
	if r, _ := u.api("kelola", "POST", "/api/v1/modul/domain/matikan", nil); r.StatusCode != 403 {
		t.Errorf("izin kelola bisa mematikan bagian panel: %d", r.StatusCode)
	}
	// Yang masih dipakai tidak bisa dimatikan.
	if r, isi := u.api("penuh", "POST", "/api/v1/modul/container/matikan", nil); r.StatusCode != 409 {
		t.Errorf("bagian Container dimatikan padahal ada container yang jalan: %d %s", r.StatusCode, isi)
	}

	if r, isi := u.api("baca", "GET", "/api/v1/alamat", nil); r.StatusCode != 200 {
		t.Fatalf("alamat sebelum dimatikan: %d %s", r.StatusCode, isi)
	}
	n := len(u.p.alatMCP(&Pelaku{Izin: IzinPenuh}))
	if r, isi := u.api("penuh", "POST", "/api/v1/modul/domain/matikan", nil); r.StatusCode != 200 {
		t.Fatalf("matikan domain: %d %s", r.StatusCode, isi)
	}
	if slices.Contains(aktif(), any("domain")) {
		t.Error("domain masih tercatat aktif")
	}
	if r, isi := u.api("baca", "GET", "/api/v1/alamat", nil); r.StatusCode != 409 || !strings.Contains(isi, "sedang mati") {
		t.Errorf("operasi bagian yang mati masih jalan: %d %s", r.StatusCode, isi)
	}
	if m := len(u.p.alatMCP(&Pelaku{Izin: IzinPenuh})); m >= n {
		t.Errorf("alat MCP bagian yang mati masih ditawarkan: %d, tadinya %d", m, n)
	}
	_, isi = u.api("baca", "GET", "/api/v1/operasi", nil)
	if strings.Contains(isi, `"domain_daftar"`) {
		t.Error("operasi bagian yang mati masih ada di daftar operasi")
	}
	if _, isi := u.api("baca", "GET", "/api/v1/openapi.json", nil); strings.Contains(isi, `"/domain"`) {
		t.Error("operasi bagian yang mati masih ada di OpenAPI")
	}

	r, isi = u.api("penuh", "POST", "/api/v1/modul", map[string]any{"modul": []string{"domain", "waf"}})
	if r.StatusCode != 202 {
		t.Fatalf("nyalakan: %d %s", r.StatusCode, isi)
	}
	if x := u.tungguTugas(isi); x.Galat != "" {
		t.Fatal(x.Galat)
	}
	if l := aktif(); len(l) != awal+1 || !slices.Contains(l, any("waf")) {
		t.Errorf("setelah dinyalakan semua: %v", l)
	}
	if r, isi := u.api("baca", "GET", "/api/v1/alamat", nil); r.StatusCode != 200 {
		t.Errorf("operasi belum kembali setelah bagiannya dinyalakan: %d %s", r.StatusCode, isi)
	}
	if r, isi := u.api("penuh", "POST", "/api/v1/modul/waf/matikan", nil); r.StatusCode != 200 || slices.Contains(aktif(), any("waf")) {
		t.Errorf("matikan waf: %d %s", r.StatusCode, isi)
	}
	if r, _ := u.api("penuh", "POST", "/api/v1/modul", map[string]any{"modul": []string{"lain"}}); r.StatusCode != 400 {
		t.Errorf("bagian yang tidak dikenal: %d", r.StatusCode)
	}
}

// TestKatalog memastikan plugin/daftar.json cocok dengan isi folder plugin/.
// Menyusunnya ulang setelah menambah atau mengubah plugin: AZZURA_TULIS_KATALOG=1 go test -run TestKatalog ./panel
func TestKatalog(t *testing.T) {
	u := buatUji(t)
	akar := filepath.Join("..", "plugin") // uji berjalan di folder panel/, katalognya di akar repo
	folder, err := os.ReadDir(akar)
	if err != nil {
		t.Fatal(err)
	}
	semua := []Manifes{}
	for _, f := range folder {
		if !f.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(akar, f.Name(), "manifes.json"))
		if err != nil {
			t.Errorf("%s: manifes.json tidak ada", f.Name())
			continue
		}
		var m Manifes
		d := json.NewDecoder(bytes.NewReader(b))
		d.DisallowUnknownFields()
		if err := d.Decode(&m); err != nil || m.ID != f.Name() || m.Berkas != nil || m.Web != nil {
			t.Errorf("%s: manifes.json tidak terbaca, id-nya beda dari nama folder, atau memuat \"berkas\" (itu diisi sendiri): %v", f.Name(), err)
			continue
		}
		if m.Jenis == "alat" {
			js, err := os.ReadFile(filepath.Join(akar, f.Name(), "index.js"))
			if err != nil || bytes.Contains(js, []byte("\r")) {
				t.Errorf("%s: index.js tidak ada atau memakai akhir baris Windows: %v", f.Name(), err)
				continue
			}
			h := sha256.Sum256(js)
			m.Berkas = &BerkasPlugin{SHA256: hex.EncodeToString(h[:]), Ukuran: len(js)}
		}
		if m.Jenis == "layar" {
			web, err := os.ReadDir(filepath.Join(akar, f.Name(), "web"))
			if err != nil {
				t.Errorf("%s: folder web tidak ada: %v", f.Name(), err)
				continue
			}
			m.Web = map[string]BerkasPlugin{}
			for _, w := range web {
				b, err := os.ReadFile(filepath.Join(akar, f.Name(), "web", w.Name()))
				if err != nil || bytes.Contains(b, []byte("\r")) {
					t.Errorf("%s: %s tidak terbaca atau memakai akhir baris Windows: %v", f.Name(), w.Name(), err)
					continue
				}
				h := sha256.Sum256(b)
				m.Web[w.Name()] = BerkasPlugin{SHA256: hex.EncodeToString(h[:]), Ukuran: len(b)}
			}
		}
		if err := u.p.periksaManifes(&m); err != nil {
			t.Error(err)
			continue
		}
		semua = append(semua, m)
	}
	sort.SliceStable(semua, func(i, j int) bool {
		a, b := slices.Index(kelompokPlugin, semua[i].Kelompok), slices.Index(kelompokPlugin, semua[j].Kelompok)
		return a < b || a == b && semua[i].ID < semua[j].ID
	})
	var baru bytes.Buffer
	e := json.NewEncoder(&baru)
	e.SetEscapeHTML(false)
	e.SetIndent("", "\t")
	if err := e.Encode(map[string]any{"format": 1, "plugin": semua}); err != nil {
		t.Fatal(err)
	}
	if t.Failed() {
		return
	}
	if os.Getenv("AZZURA_TULIS_KATALOG") == "1" {
		if err := os.WriteFile(filepath.Join(akar, "daftar.json"), baru.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("plugin/daftar.json ditulis ulang: %d plugin", len(semua))
		return
	}
	lama, _ := os.ReadFile(filepath.Join(akar, "daftar.json"))
	if !bytes.Equal(bytes.ReplaceAll(lama, []byte("\r\n"), []byte("\n")), baru.Bytes()) {
		t.Error("plugin/daftar.json tidak cocok dengan isi folder plugin/. Susun ulang: AZZURA_TULIS_KATALOG=1 go test -run TestKatalog ./panel")
	}
	if l := u.p.katalogBawaan(); len(l) != len(semua) {
		t.Errorf("katalog bawaan berisi %d plugin, seharusnya %d", len(l), len(semua))
	}
}

func TestPluginHalaman(t *testing.T) {
	// Tidak paralel: halaman dan operasi ujinya didaftarkan ke daftar bersama.
	daftarHalaman("ujihal", "database", func(p *Panel) []*Operasi {
		return []*Operasi{{ID: "ujihal_lihat", Judul: "Uji halaman", Metode: "GET", Jalur: "/ujihal", Izin: IzinBaca,
			Jalan: func(context.Context, Arg) (any, error) { return beres("hidup"), nil }}}
	})
	t.Cleanup(func() { delete(halamanPlugin, "ujihal"); opsHalaman = opsHalaman[:len(opsHalaman)-1] })
	u := buatUji(t)
	m := Manifes{ID: "uji-halaman", Nama: "Uji Halaman", Versi: "1.0.0", Ket: "Halaman uji.", Kelompok: "alat", Jenis: "halaman", Halaman: "ujihal"}
	katalogUji(t, nil, m)
	for _, salah := range []func(*Manifes){
		func(x *Manifes) { x.Halaman = "tidak-ada" },
		func(x *Manifes) { x.Halaman = "" },
		func(x *Manifes) { x.Tombol = []TombolPlugin{{ID: "a", Judul: "A"}} },
		func(x *Manifes) { x.Database = true },
		func(x *Manifes) { x.Jenis = "layar" },
		func(x *Manifes) { // plugin container boleh punya halaman, asalkan halamannya ada
			x.Jenis, x.Halaman, x.Container = "container", "tidak-ada", &WadahPlugin{Image: "docker.io/library/nginx:1.29", MemoriMB: 64}
		},
	} {
		x := m
		if salah(&x); u.p.periksaManifes(&x) == nil {
			t.Errorf("manifes halaman yang salah lolos: %+v", x)
		}
	}
	punya := func() bool {
		_, isi := u.web("GET", "/api/v1/saya", nil)
		l, _ := urai(t, isi)["halaman"].([]any)
		return len(l) == 1 && l[0] == "ujihal"
	}
	terdaftar := func() bool {
		_, isi := u.web("GET", "/api/v1/operasi", nil)
		return strings.Contains(isi, `"ujihal_lihat"`)
	}
	// Sebelum dipasang: operasinya ditolak dan tidak tampak di daftar.
	if r, isi := u.web("GET", "/api/v1/ujihal", nil); r.StatusCode != 409 || punya() || terdaftar() {
		t.Fatalf("operasi halaman terbuka tanpa plugin: %d %s", r.StatusCode, isi)
	}
	if x := u.selesai("POST", "/api/v1/plugin/uji-halaman", nil); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	if r, isi := u.web("GET", "/api/v1/ujihal", nil); r.StatusCode != 200 || !punya() || !terdaftar() {
		t.Fatalf("operasi halaman tertutup padahal plugin aktif: %d %s", r.StatusCode, isi)
	}
	_, isi := u.web("GET", "/api/v1/plugin", nil)
	if !strings.Contains(isi, `"halaman":"ujihal"`) {
		t.Errorf("daftar plugin tidak menyebut halamannya: %s", isi)
	}
	if x := u.selesai("PUT", "/api/v1/plugin/uji-halaman/aktif", map[string]any{"aktif": false}); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	if r, _ := u.web("GET", "/api/v1/ujihal", nil); r.StatusCode != 409 || punya() || terdaftar() {
		t.Errorf("plugin dimatikan, tetapi operasinya masih terbuka: %d", r.StatusCode)
	}
	if x := u.selesai("DELETE", "/api/v1/plugin/uji-halaman", nil); x.Keadaan != "selesai" {
		t.Errorf("%+v", x)
	}
}

// Versi plugin halaman yang lebih baru ikut di panel yang lebih baru: katalog tetap menampilkan versi bawaan, dan
// memberi tahu versi mana yang menyusul bersama panel mana.
func TestPluginMenyusul(t *testing.T) {
	u := buatUji(t)
	var bawaan Manifes
	for _, m := range u.p.katalogBawaan() {
		if m.ID == "azzrfilemanager" {
			bawaan = m
		}
	}
	if bawaan.ID == "" {
		t.Fatal("azzrfilemanager tidak ada di katalog bawaan")
	}
	baru := bawaan
	baru.Versi, baru.Panel = "99.0.0", "99.0.0"
	katalogUji(t, nil, baru)
	_, isi := u.web("GET", "/api/v1/plugin?segarkan=true", nil)
	if !strings.Contains(isi, `"menyusul":{"panel":"99.0.0","versi":"99.0.0"}`) || !strings.Contains(isi, `"versi":"`+bawaan.Versi+`"`) || !strings.Contains(isi, `"butuh":[],"halaman":"fm","id":"azzrfilemanager"`) { // tanpa butuh_panel. Plugin lain boleh menunggu panel berikutnya
		t.Errorf("katalog dengan versi yang menyusul: %s", isi)
	}
	// Versi yang sama dengan bawaan bukan hal baru.
	baru.Versi = bawaan.Versi
	katalogUji(t, nil, baru)
	if _, isi := u.web("GET", "/api/v1/plugin?segarkan=true", nil); strings.Contains(isi, `"menyusul"`) {
		t.Errorf("menyusul muncul padahal versinya sama: %s", isi)
	}
}
