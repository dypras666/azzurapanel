package main

import (
	"bytes"
	"compress/gzip"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type uji struct {
	*testing.T
	p     *Panel
	s     *httptest.Server
	kue   *http.Cookie
	token map[string]string
}

const sandiUji = "kucing-lompat-42"

func init() {
	cepatDemo, putaranSandi = true, 1000
	_ = registriDemo()
	alamatCloudflare, alamatACME, _ = cloudflareDemo()
	jedaTunnel, jedaPindai, jedaACME, jedaSebar = time.Millisecond, time.Millisecond, time.Millisecond, []time.Duration{0, 0}
}

// buatUji menyalakan panel dengan data contoh, membuat sandi, lalu membuat satu token untuk tiap izin.
func buatUji(t *testing.T) *uji {
	t.Helper()
	d := t.TempDir()
	p, err := buatPanel(d, buatDemo().alat(d))
	if err != nil {
		t.Fatal(err)
	}
	u := &uji{T: t, p: p, s: httptest.NewServer(p), token: map[string]string{}}
	t.Cleanup(func() {
		u.s.Close()
		// Panel mencatat riwayat di latar setelah tugas selesai. Kuncinya ditahan seterusnya, supaya catatan yang terlambat
		// tidak membuat berkas baru saat folder ujinya sedang dihapus.
		p.riwayat.mu.Lock()
	})
	kode, _ := p.kodeAwal()
	r, isi := u.minta("POST", "/api/v1/siapkan", map[string]any{"kode": kode, "sandi": sandiUji}, tajukWeb)
	if r.StatusCode != 200 || len(r.Cookies()) != 1 {
		t.Fatalf("siapkan: %d %s", r.StatusCode, isi)
	}
	u.kue = r.Cookies()[0]
	for _, izin := range []string{"baca", "kelola", "penuh"} {
		r, isi := u.web("POST", "/api/v1/token", map[string]any{"nama": "uji " + izin, "izin": izin})
		if r.StatusCode != 201 {
			t.Fatalf("token: %d %s", r.StatusCode, isi)
		}
		u.token[izin] = urai(t, isi)["token"].(string)
	}
	return u
}

func urai(t *testing.T, b string) map[string]any {
	t.Helper()
	m := map[string]any{}
	if err := json.Unmarshal([]byte(b), &m); err != nil {
		t.Fatalf("bukan JSON: %v: %s", err, b)
	}
	return m
}

func tajukWeb(r *http.Request) { r.Header.Set(tajukTulis, "1") }

func (u *uji) minta(metode, jalur string, isi any, ubah ...func(*http.Request)) (*http.Response, string) {
	u.Helper()
	var b io.Reader
	switch x := isi.(type) {
	case nil:
	case []byte:
		b = bytes.NewReader(x)
	default:
		j, _ := json.Marshal(x)
		b = bytes.NewReader(j)
	}
	r, err := http.NewRequest(metode, u.s.URL+jalur, b)
	if err != nil {
		u.Fatal(err)
	}
	r.Header.Set("Content-Type", "application/json")
	for _, f := range ubah {
		f(r)
	}
	resp, err := http.DefaultTransport.RoundTrip(r)
	if err != nil {
		u.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp, string(out)
}

func (u *uji) web(metode, jalur string, isi any, ubah ...func(*http.Request)) (*http.Response, string) {
	u.Helper()
	return u.minta(metode, jalur, isi, append([]func(*http.Request){tajukWeb, func(r *http.Request) { r.AddCookie(u.kue) }}, ubah...)...)
}

func (u *uji) api(izin, metode, jalur string, isi any) (*http.Response, string) {
	u.Helper()
	return u.minta(metode, jalur, isi, func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+u.token[izin]) })
}

func (u *uji) tungguTugas(isi string) *Tugas {
	u.Helper()
	t, err := u.p.tugas.Tunggu(contextUji, urai(u.T, isi)["id"].(string), 20*time.Second)
	if err != nil || t.Selesai == nil {
		u.Fatalf("tugas tidak selesai: %v %+v", err, t)
	}
	return t
}

func TestPBKDF2(t *testing.T) {
	t.Parallel()
	// Vektor uji PBKDF2-HMAC-SHA256 yang umum dipakai.
	for _, x := range []struct {
		sandi, garam string
		n, pjg       int
		mau          string
	}{
		{"password", "salt", 1, 32, "120fb6cffcf8b32c43e7225256c4f837a86548c92ccc35480805987cb70be17b"},
		{"password", "salt", 4096, 32, "c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134a"},
		{"passwordPASSWORDpassword", "saltSALTsaltSALTsaltSALTsaltSALTsalt", 4096, 40, "348c89dbcbd32b2f32d814b8116e84cf2b17347ebc1800181c4e2a1fb8dd53e1c635518c7dac47e9"},
	} {
		if h := hex.EncodeToString(pbkdf2([]byte(x.sandi), []byte(x.garam), x.n, x.pjg)); h != x.mau {
			t.Errorf("%s/%d = %s", x.sandi, x.n, h)
		}
	}
}

func TestMasukDanSesi(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	if _, err := os.Stat(u.p.berkasKode()); !os.IsNotExist(err) {
		t.Error("kode awal harus hilang setelah dipakai")
	}
	if r, _ := u.minta("POST", "/api/v1/siapkan", map[string]any{"kode": "00000000", "sandi": "coba-rebut-panel"}, tajukWeb); r.StatusCode != 409 {
		t.Errorf("membuat sandi kedua kali: %d", r.StatusCode)
	}
	b, _ := os.ReadFile(u.p.simpan.path)
	for _, x := range []string{sandiUji, u.kue.Value, u.token["penuh"]} {
		if bytes.Contains(b, []byte(x)) {
			t.Error("rahasia tersimpan apa adanya di berkas data")
		}
	}
	if !u.kue.HttpOnly || u.kue.SameSite != http.SameSiteStrictMode {
		t.Error("cookie sesi harus HttpOnly dan SameSite=Strict")
	}
	if r, _ := u.minta("POST", "/api/v1/masuk", map[string]any{"sandi": sandiUji}, tajukWeb); r.StatusCode != 200 {
		t.Errorf("masuk dengan sandi benar: %d", r.StatusCode)
	}
	for _, j := range []string{"/api/v1/sistem", "/api/v1/container", "/api/v1/token", "/api/v1/setelan", "/api/v1/operasi", "/api/v1/riwayat"} {
		if r, _ := u.minta("GET", j, nil); r.StatusCode != 401 {
			t.Errorf("%s tanpa masuk: %d", j, r.StatusCode)
		}
		if r, isi := u.web("GET", j, nil); r.StatusCode != 200 {
			t.Errorf("%s setelah masuk: %d %s", j, r.StatusCode, isi)
		}
	}
	// Ganti sandi mengeluarkan perangkat lain, tetapi bukan yang sedang dipakai.
	r, _ := u.minta("POST", "/api/v1/masuk", map[string]any{"sandi": sandiUji}, tajukWeb)
	lain := r.Cookies()[0]
	if r, isi := u.web("POST", "/api/v1/sandi", map[string]any{"lama": "salah-total", "baru": "sandi-baru-77"}); r.StatusCode != 403 {
		t.Errorf("ganti dengan sandi lama salah: %d %s", r.StatusCode, isi)
	}
	if r, isi := u.web("POST", "/api/v1/sandi", map[string]any{"lama": sandiUji, "baru": "sandi-baru-77"}); r.StatusCode != 200 {
		t.Fatalf("ganti sandi: %d %s", r.StatusCode, isi)
	}
	if r, _ := u.minta("GET", "/api/v1/sistem", nil, func(r *http.Request) { r.AddCookie(lain) }); r.StatusCode != 401 {
		t.Errorf("sesi lain harus berakhir: %d", r.StatusCode)
	}
	if r, _ := u.web("GET", "/api/v1/sistem", nil); r.StatusCode != 200 {
		t.Errorf("sesi sendiri harus tetap: %d", r.StatusCode)
	}
	if r, _ := u.web("POST", "/api/v1/keluar", nil); r.StatusCode != 200 {
		t.Error("keluar gagal")
	}
	if r, _ := u.web("GET", "/api/v1/sistem", nil); r.StatusCode != 401 {
		t.Error("sesi masih hidup setelah keluar")
	}
}

func TestSerangan(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	asal := func(o string) func(*http.Request) { return func(r *http.Request) { r.Header.Set("Origin", o) } }
	if r, _ := u.web("POST", "/api/v1/sistem/daya", map[string]any{"aksi": "matikan"}, asal("http://jahat.example")); r.StatusCode != 403 {
		t.Errorf("Origin asing: %d", r.StatusCode)
	}
	if r, _ := u.minta("POST", "/api/v1/sistem/daya", map[string]any{"aksi": "matikan"}, func(r *http.Request) { r.AddCookie(u.kue) }); r.StatusCode != 403 {
		t.Errorf("tanpa header panel: %d", r.StatusCode)
	}
	if r, _ := u.minta("POST", "/api/v1/masuk", map[string]any{"sandi": sandiUji}); r.StatusCode != 403 {
		t.Errorf("masuk dari halaman lain: %d", r.StatusCode)
	}
	if r, _ := u.web("GET", "/api/v1/sistem", nil, func(r *http.Request) { r.Host = "jahat.example:8088" }); r.StatusCode != 421 {
		t.Errorf("DNS rebinding: %d", r.StatusCode)
	}
	for _, h := range []string{"192.168.1.50:8088", "[fe80::1]:8088", "localhost", u.p.host, strings.ToUpper(u.p.host) + ".local:8088"} {
		if !u.p.hostSah(h) {
			t.Errorf("host %s harus diterima", h)
		}
	}
	for _, h := range []string{"", "jahat.example", "192.168.1.50.jahat.example", u.p.host + ".jahat.example"} {
		if u.p.hostSah(h) {
			t.Errorf("host %q harus ditolak", h)
		}
	}
	for _, j := range []string{"/api/v1/cadangan/..%2F..%2Fpanel.json/unduh", "/api/v1/cadangan/panel.json/unduh", "/api/v1/cadangan/%2Fetc%2Fshadow/unduh"} {
		if r, isi := u.web("GET", j, nil); r.StatusCode != 400 {
			t.Errorf("%s: %d %s", j, r.StatusCode, isi)
		}
	}
	for _, x := range []map[string]any{
		{"nama": "a", "image": "nginx; rm -rf /"}, {"nama": "a", "image": "NGINX"}, {"nama": "../a", "image": "nginx"}, {"nama": "a", "image": "nginx", "port": []string{"22:22"}},
		{"nama": "a", "image": "nginx", "port": []string{"8088:80"}}, {"nama": "a", "image": "nginx", "volume": []string{"/etc:/x"}}, {"nama": "a", "image": "nginx", "volume": []string{"/srv/../etc:/x"}},
		{"nama": "a", "image": "nginx", "env": map[string]any{"A=B": "c"}}, {"nama": "a", "image": "nginx", "privileged": true}, {"nama": "a\nb", "image": "nginx"}, {"nama": "a", "image": "nginx", "memori_mb": -1},
	} {
		if r, isi := u.web("POST", "/api/v1/container", x); r.StatusCode < 400 || r.StatusCode >= 500 {
			if x["volume"] == nil { // volume diperiksa saat dibuat, diuji di podman_test
				t.Errorf("%v lolos: %d %s", x, r.StatusCode, isi)
			}
		}
	}
	for _, x := range []string{"a'; DROP DATABASE blog; --", "Toko", "mysql", "a`b", "", "1abc", strings.Repeat("a", 49)} {
		if r, isi := u.web("POST", "/api/v1/database", map[string]any{"nama": x}); r.StatusCode != 400 {
			t.Errorf("nama database %q lolos: %d %s", x, r.StatusCode, isi)
		}
	}
	if r, _ := u.web("POST", "/api/v1/database", map[string]any{"nama": "toko", "sandi": `abc'defgh\`}); r.StatusCode != 400 {
		t.Error("sandi dengan tanda petik lolos")
	}
	if r, _ := u.minta("POST", "/api/v1/masuk", []byte(`{"sandi":"x"}`), tajukWeb, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }); r.StatusCode != 415 {
		t.Errorf("isian bukan JSON: %d", r.StatusCode)
	}
	r, _ := u.minta("GET", "/", nil)
	for _, h := range []string{"Content-Security-Policy", "X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy"} {
		if r.Header.Get(h) == "" {
			t.Errorf("header %s tidak ada", h)
		}
	}
}

func TestTebakSandi(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	kini := time.Now()
	u.p.batas.jam = func() time.Time { return kini }
	for i := 0; i < 5; i++ {
		u.p.batas.Gagal("127.0.0.1")
	}
	coba := func(s string) int {
		r, _ := u.minta("POST", "/api/v1/masuk", map[string]any{"sandi": s}, tajukWeb)
		return r.StatusCode
	}
	if c := coba(sandiUji); c != 429 {
		t.Errorf("setelah 5 kali salah harus menunggu: %d", c)
	}
	if r, _ := u.minta("GET", "/api/v1/sistem", nil, func(r *http.Request) { r.Header.Set("Authorization", "Bearer azp_tebakan") }); r.StatusCode != 429 {
		t.Errorf("tebak token juga dibatasi: %d", r.StatusCode)
	}
	if r, _ := u.web("GET", "/api/v1/sistem", nil); r.StatusCode != 200 {
		t.Error("yang sudah masuk tidak boleh ikut terkunci")
	}
	kini = kini.Add(31 * time.Second)
	if c := coba("salah"); c != 403 {
		t.Errorf("sandi salah: %d", c)
	}
	if c := coba(sandiUji); c != 429 {
		t.Errorf("tunggu berikutnya: %d", c)
	}
	kini = kini.Add(61 * time.Second)
	if c := coba(sandiUji); c != 200 {
		t.Errorf("setelah menunggu: %d", c)
	}
	if u.p.batas.Sisa("127.0.0.1") != 0 {
		t.Error("hitungan harus kembali nol setelah berhasil")
	}
}

func TestIzinToken(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	for _, x := range []struct {
		izin, metode, jalur string
		isi                 any
		mau                 int
	}{
		{"baca", "GET", "/api/v1/container", nil, 200},
		{"baca", "POST", "/api/v1/container/redis/aksi", map[string]any{"aksi": "henti"}, 403},
		{"baca", "POST", "/api/v1/database", map[string]any{"nama": "x"}, 403},
		{"kelola", "POST", "/api/v1/container/redis/aksi", map[string]any{"aksi": "ulang"}, 200},
		{"kelola", "DELETE", "/api/v1/container/redis", nil, 403},
		{"kelola", "DELETE", "/api/v1/database/blog", nil, 403},
		{"kelola", "POST", "/api/v1/sistem/daya", map[string]any{"aksi": "matikan"}, 403},
		{"penuh", "DELETE", "/api/v1/container/adminer", nil, 200},
		{"penuh", "GET", "/api/v1/token", nil, 403},
		{"penuh", "POST", "/api/v1/token", map[string]any{"nama": "anak", "izin": "penuh"}, 403},
		{"penuh", "POST", "/api/v1/sandi", map[string]any{"lama": sandiUji, "baru": "diambil-alih-1"}, 403},
		{"penuh", "PUT", "/api/v1/setelan", map[string]any{}, 403},
		{"penuh", "PATCH", "/api/v1/container/redis", nil, 405},
		{"penuh", "GET", "/api/v1/tidak-ada", nil, 404},
		{"penuh", "GET", "/api/v2/container", nil, 404},
	} {
		if r, isi := u.api(x.izin, x.metode, x.jalur, x.isi); r.StatusCode != x.mau {
			t.Errorf("%s %s %s = %d, mau %d: %s", x.izin, x.metode, x.jalur, r.StatusCode, x.mau, isi)
		}
	}
	// Token yang dicabut atau kedaluwarsa langsung tidak berlaku.
	_, isi := u.web("GET", "/api/v1/token", nil)
	if strings.Contains(isi, "hash") || strings.Contains(isi, awalanToken) {
		t.Error("daftar token membocorkan rahasia")
	}
	for _, x := range urai(t, isi)["token"].([]any) {
		if m := x.(map[string]any); m["nama"] == "uji baca" {
			if r, _ := u.web("DELETE", "/api/v1/token/"+m["id"].(string), nil); r.StatusCode != 200 {
				t.Error("gagal mencabut token")
			}
		}
	}
	if r, _ := u.api("baca", "GET", "/api/v1/container", nil); r.StatusCode != 401 {
		t.Errorf("token dicabut: %d", r.StatusCode)
	}
	_ = u.p.simpan.Ubah(func(d *Data) error {
		lalu := time.Now().Add(-time.Minute)
		for i := range d.Token {
			d.Token[i].Habis = &lalu
		}
		return nil
	})
	if r, _ := u.api("penuh", "GET", "/api/v1/container", nil); r.StatusCode != 401 {
		t.Errorf("token kedaluwarsa: %d", r.StatusCode)
	}
}

func TestAlurDatabase(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	r, isi := u.web("POST", "/api/v1/database", map[string]any{"nama": "toko_baru"})
	m := urai(t, isi)
	sandi, _ := m["sandi"].(string)
	if r.StatusCode != 200 || len(sandi) != 20 || m["pengguna"] != "toko_baru" || cekSandiDB(sandi) != nil {
		t.Fatalf("buat database: %d %s", r.StatusCode, isi)
	}
	if r, _ := u.web("POST", "/api/v1/database", map[string]any{"nama": "toko_baru"}); r.StatusCode != 409 {
		t.Errorf("nama kembar: %d", r.StatusCode)
	}
	r, isi = u.web("POST", "/api/v1/cadangan", map[string]any{"nama": "toko_baru"})
	if r.StatusCode != 202 || !strings.HasPrefix(r.Header.Get("Location"), "/api/v1/tugas/") {
		t.Fatalf("cadangkan: %d %s", r.StatusCode, isi)
	}
	c := u.tungguTugas(isi)
	if c.Keadaan != "selesai" {
		t.Fatalf("cadangan gagal: %+v", c)
	}
	berkas := c.Hasil.(*Cadangan).Berkas
	r, isi = u.web("GET", "/api/v1/cadangan/"+berkas+"/unduh", nil)
	z, err := gzip.NewReader(strings.NewReader(isi))
	if r.StatusCode != 200 || err != nil {
		t.Fatalf("unduh: %d %v", r.StatusCode, err)
	}
	if b, _ := io.ReadAll(z); !bytes.Contains(b, []byte("INSERT INTO")) {
		t.Error("isi cadangan salah")
	}
	if r, _ := u.api("baca", "GET", "/api/v1/cadangan/"+berkas+"/unduh", nil); r.StatusCode != 403 {
		t.Errorf("token baca mengunduh isi database: %d", r.StatusCode)
	}
	r, isi = u.web("POST", "/api/v1/cadangan/"+berkas+"/pulihkan", map[string]any{"nama": "toko_baru"})
	if x := u.tungguTugas(isi); r.StatusCode != 202 || x.Keadaan != "selesai" {
		t.Errorf("pulihkan: %d %+v", r.StatusCode, x)
	}
	r, isi = u.web("DELETE", "/api/v1/database/toko_baru", nil)
	if x := u.tungguTugas(isi); r.StatusCode != 202 || x.Keadaan != "selesai" {
		t.Errorf("hapus: %d %+v", r.StatusCode, x)
	}
	l, _ := u.p.daftarCadangan()
	jenis := map[string]int{}
	for _, c := range l {
		jenis[c.Jenis]++
	}
	if jenis["manual"] != 1 || jenis["sebelum-pulih"] != 1 || jenis["sebelum-hapus"] != 1 {
		t.Errorf("cadangan pengaman tidak lengkap: %v", jenis)
	}
	if r, _ := u.web("DELETE", "/api/v1/cadangan/"+berkas, nil); r.StatusCode != 200 {
		t.Error("hapus cadangan gagal")
	}
	time.Sleep(100 * time.Millisecond) // riwayat tugas dicatat sesudah tugas selesai
	_, isi = u.web("GET", "/api/v1/riwayat", nil)
	if strings.Contains(isi, sandi) || !strings.Contains(isi, "Hapus database") || !strings.Contains(isi, "Buat database") {
		t.Error("riwayat tidak lengkap atau membocorkan sandi")
	}
}

func TestUnggah(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	kirim := func(isi []byte) (*http.Response, string) {
		return u.web("POST", "/api/v1/cadangan/unggah?nama=blog", isi, func(r *http.Request) { r.Header.Set("Content-Type", "application/octet-stream") })
	}
	heidi := "-- HeidiSQL\r\nCREATE DATABASE IF NOT EXISTS `toko_lama` /*!40100 DEFAULT CHARACTER SET utf8mb4 */;\r\nUSE `toko_lama`;\r\nCREATE TABLE `a` (`id` int);\r\nINSERT INTO `a` VALUES (1);\r\n"
	r, isi := kirim([]byte(heidi))
	if r.StatusCode != 201 {
		t.Fatalf("unggah: %d %s", r.StatusCode, isi)
	}
	var z bytes.Buffer
	g := gzip.NewWriter(&z)
	_, _ = g.Write([]byte(heidi))
	_ = g.Close()
	if r, isi := kirim(z.Bytes()); r.StatusCode != 201 {
		t.Errorf("unggah gzip: %d %s", r.StatusCode, isi)
	}
	f, _ := os.Open(filepath.Join(u.p.folderCadangan(), urai(t, isi)["berkas"].(string)))
	defer f.Close()
	x, _ := gzip.NewReader(f)
	b, _ := io.ReadAll(x)
	if s := string(b); strings.Contains(s, "toko_lama") || !strings.Contains(s, "INSERT INTO `a` VALUES (1);") {
		t.Errorf("baris pemilih database harus dibuang: %q", s)
	}
	for nama, isi := range map[string][]byte{
		"kosong": {}, "zip": []byte("PK\x03\x04xxxx"), "biner": []byte("abc\x00def"), "gz rusak": z.Bytes()[:20],
		"dua database": []byte("USE `a`;\nCREATE TABLE x(i int);\nUSE `b`;\nCREATE TABLE x(i int);\n"),
	} {
		if r, isi := kirim(isi); r.StatusCode < 400 || r.StatusCode >= 500 {
			t.Errorf("%s lolos: %d %s", nama, r.StatusCode, isi)
		}
	}
	if l, _ := filepath.Glob(filepath.Join(u.p.folderCadangan(), ".sedang-*")); len(l) > 0 {
		t.Errorf("sisa berkas sementara: %v", l)
	}
	if l, _ := u.p.daftarCadangan(); len(l) != 2 {
		t.Errorf("berkas yang ditolak ikut tersimpan: %d", len(l))
	}
}

func TestSaringSQL(t *testing.T) {
	t.Parallel()
	panjang := "INSERT INTO `t` VALUES ('" + strings.Repeat("x", 700_000) + "USE `lain`;');\n"
	s := buatSaring(strings.NewReader("USE `a`;\n" + panjang + "DROP DATABASE IF EXISTS a;\nCREATE DATABASE /*!32312 IF NOT EXISTS*/ `a` /*!40100 DEFAULT */;\nUSER x;\nakhir tanpa baris baru"))
	b, err := io.ReadAll(s)
	if err != nil || string(b) != panjang+"USER x;\nakhir tanpa baris baru" {
		t.Errorf("hasil saringan salah: %v, %d byte", err, len(b))
	}
	if len(s.nama) != 1 || !s.nama["a"] {
		t.Errorf("nama: %v", s.nama)
	}
	// Dibaca sedikit demi sedikit pun hasilnya harus sama.
	s = buatSaring(strings.NewReader("USE a;\nsatu\ndua\n"))
	var out []byte
	for p := make([]byte, 3); ; {
		n, err := s.Read(p)
		out = append(out, p[:n]...)
		if err != nil {
			break
		}
	}
	if string(out) != "satu\ndua\n" {
		t.Errorf("%q", out)
	}
}

func TestCadanganOtomatis(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	pagi := time.Date(2026, 12, 24, 3, 5, 0, 0, time.Local)
	u.p.cadanganOtomatis(contextUji, pagi.Add(-2*time.Hour))
	if l, _ := u.p.daftarCadangan(); len(l) != 0 {
		t.Error("berjalan sebelum jamnya")
	}
	u.p.cadanganOtomatis(contextUji, time.Date(1970, 1, 1, 9, 0, 0, 0, time.Local))
	if l, _ := u.p.daftarCadangan(); len(l) != 0 {
		t.Error("berjalan padahal jam STB belum tersinkron")
	}
	u.p.cadanganOtomatis(contextUji, pagi)
	u.p.cadanganOtomatis(contextUji, pagi.Add(time.Hour))
	if l, _ := u.p.daftarCadangan(); len(l) != 3 {
		t.Errorf("harus sekali sehari untuk 3 database: %d", len(l))
	}
	for i := 1; i <= 9; i++ {
		f := filepath.Join(u.p.folderCadangan(), fmt.Sprintf("blog_otomatis_2026120%d-030000.sql.gz", i))
		_ = os.WriteFile(f, nil, 0o600)
	}
	_ = os.WriteFile(filepath.Join(u.p.folderCadangan(), "blog_manual_20250101-030000.sql.gz"), nil, 0o600)
	u.p.buangCadanganLama(7)
	n := map[string]int{}
	l, _ := u.p.daftarCadangan()
	for _, c := range l {
		n[c.DB+" "+c.Jenis]++
	}
	if n["blog otomatis"] != 7 || n["blog manual"] != 1 {
		t.Errorf("pembersihan cadangan salah: %v", n)
	}
}

func TestPanduanDanZona(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	panduan := func() any { _, isi := u.web("GET", "/api/v1/saya", nil); return urai(t, isi)["panduan"] }
	if panduan() != true {
		t.Error("panduan harus terbuka setelah sandi pertama dibuat")
	}
	if r, _ := u.api("penuh", "POST", "/api/v1/panduan", nil); r.StatusCode != 403 {
		t.Errorf("token bisa menutup panduan: %d", r.StatusCode)
	}
	if r, _ := u.web("POST", "/api/v1/panduan", nil); r.StatusCode != 200 || panduan() != false {
		t.Errorf("menutup panduan: %d", r.StatusCode)
	}
	for zona, kode := range map[string]int{"Asia/Makassar": 200, "../etc/passwd": 400, "Asia/Jakarta; reboot": 400} {
		if r, isi := u.web("PUT", "/api/v1/sistem/zona", map[string]any{"zona": zona}); r.StatusCode != kode {
			t.Errorf("zona %q: %d %s", zona, r.StatusCode, isi)
		}
	}
	if r, _ := u.api("kelola", "PUT", "/api/v1/sistem/zona", map[string]any{"zona": "Asia/Jakarta"}); r.StatusCode != 403 {
		t.Errorf("izin kelola bisa mengganti zona: %d", r.StatusCode)
	}
}

func TestOpenAPIdanOperasi(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	r, isi := u.minta("GET", "/api/v1/openapi.json", nil)
	if r.StatusCode != 200 {
		t.Fatal(r.StatusCode)
	}
	jalur := urai(t, isi)["paths"].(map[string]any)
	for _, x := range []string{"/cadangan/{berkas}/unduh", "/cadangan/unggah", "/aplikasi/{nama}/unggah"} {
		if jalur[x] == nil {
			t.Errorf("%s tidak ada di OpenAPI", x)
		}
	}
	tersedia := u.p.opTersedia()
	for _, op := range u.p.ops {
		// Operasi milik plugin halaman baru muncul setelah pluginnya dipasang.
		if m, _ := jalur[op.Jalur].(map[string]any); (m[strings.ToLower(op.Metode)] == nil) == tersedia(op) {
			t.Errorf("%s %s tidak ada di OpenAPI", op.Metode, op.Jalur)
		}
		for _, m := range ruasIsian.FindAllStringSubmatch(op.Jalur, -1) {
			ada := false
			for _, q := range op.Param {
				ada = ada || (q.Nama == m[1] && q.Wajib)
			}
			if !ada {
				t.Errorf("%s: isian %s di alamat tidak terdaftar", op.ID, m[1])
			}
		}
		if op.mengubah() == (op.Izin == IzinBaca) && !op.Senyap && !slices.Contains([]string{"aplikasi_baca", "aplikasi_perintah_log", "plugin_rahasia", "dbm_baris", "dbm_satu", "fm_baca"}, op.ID) { // isi berkas, keluaran perintah, keterangan plugin, isi tabel, dan obrolan pribadi bisa memuat rahasia
			t.Errorf("%s: izin %s tidak cocok dengan %s", op.ID, op.Izin, op.Metode)
		}
		if op.Metode == "DELETE" && op.Izin != IzinPenuh {
			t.Errorf("%s menghapus tanpa izin penuh", op.ID)
		}
	}
	// Semua operasi baca harus benar-benar jalan lewat API.
	for _, x := range []string{"sistem", "sistem/periksa", "sistem/grafik?rentang=1jam&titik=30", "container", "container/redis", "container/redis/log?baris=5", "image", "database", "cadangan", "mariadb", "mariadb/utama/log", "aplikasi", "bun", "layanan", "layanan/ssh.service/log", "tugas", "riwayat?jumlah=5"} {
		if r, isi := u.api("baca", "GET", "/api/v1/"+x, nil); r.StatusCode != 200 {
			t.Errorf("%s: %d %s", x, r.StatusCode, isi)
		}
	}
}
