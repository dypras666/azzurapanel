package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func petaUji(isi ...string) fstest.MapFS {
	f := fstest.MapFS{}
	for _, n := range isi {
		f[n] = &fstest.MapFile{Data: []byte("x"), Mode: 0o644}
	}
	return f
}

func TestFolderNext(t *testing.T) {
	t.Parallel()
	for _, x := range []struct {
		isi             fstest.MapFS
		jalankan, hasil string
		galat           string
	}{
		{petaUji("server.js", ".next/BUILD_ID", "node_modules/a/server.js", "node_modules/a/.next/BUILD_ID"), "", ".", ""},
		{petaUji("package.json", "apps/web/server.js", "apps/web/.next/BUILD_ID", "node_modules/next/package.json"), "", "apps/web", ""},
		{petaUji("apps/web/server.js", "apps/web/.next/BUILD_ID", "apps/admin/server.js", "apps/admin/.next/BUILD_ID"), "", "", "ada 2 situs Next.js di arsipnya (apps/admin, apps/web)"},
		{petaUji("apps/web/server.js", "apps/web/.next/BUILD_ID", "apps/admin/server.js", "apps/admin/.next/BUILD_ID"), "apps/web", "apps/web", ""},
		{petaUji("server.js", ".next/BUILD_ID"), "apps/web", "", "apps/web tidak berisi"},
		{petaUji("server.js", ".next/BUILD_ID"), "../lain", "", "tidak berisi"},
		{petaUji("package.json", ".next/BUILD_ID", "src/app/page.tsx"), "", "", "belum standalone"},
		{petaUji("web/package.json", "web/.next/BUILD_ID"), "", "", "belum standalone"},
		{petaUji("index.html"), "", "", "tidak ketemu hasil build"},
		{petaUji("a/b/c/d/e/server.js", "a/b/c/d/e/.next/BUILD_ID"), "", "", "tidak ketemu hasil build"},
	} {
		hasil, err := folderNext(x.isi, x.jalankan)
		if x.galat == "" && (err != nil || hasil != x.hasil) {
			t.Errorf("%q: dapat %q %v, harusnya %q", x.jalankan, hasil, err, x.hasil)
		}
		if x.galat != "" && (err == nil || !strings.Contains(err.Error(), x.galat)) {
			t.Errorf("%q: galat %v, harusnya memuat %q", x.jalankan, err, x.galat)
		}
	}
}

func TestPeriksaNext(t *testing.T) {
	t.Parallel()
	konfig := func(isi string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(isi), Mode: 0o644} }
	utuh := petaUji("node_modules/next/package.json", ".next/static/a.js")
	if err := periksaNext(utuh, "."); err != nil {
		t.Error(err)
	}
	if err := periksaNext(petaUji("node_modules/next/package.json", "apps/web/.next/static/a.js"), "apps/web"); err != nil {
		t.Error(err)
	}
	if err := periksaNext(petaUji("apps/web/node_modules/next/package.json", "apps/web/.next/static/a.js"), "apps/web"); err != nil {
		t.Error(err)
	}
	if err := periksaNext(petaUji(".next/static/a.js"), "."); err == nil || !strings.Contains(err.Error(), "node_modules") {
		t.Error(err)
	}
	tanpa := petaUji("node_modules/next/package.json")
	if err := periksaNext(tanpa, "."); err == nil || !strings.Contains(err.Error(), ".next/static") {
		t.Error(err)
	}
	tanpa[".next/required-server-files.json"] = konfig(`{"config":{"assetPrefix":"https://cdn.contoh.id"}}`) // berkas statisnya di server lain
	if err := periksaNext(tanpa, "."); err != nil {
		t.Error(err)
	}
}

func TestKurangCPU(t *testing.T) {
	t.Parallel()
	for info, hasil := range map[string]string{
		"processor\t: 0\nFeatures\t: fp asimd evtstrm aes pmull sha1 sha2 crc32 cpuid\nCPU part\t: 0xd03\n": "",
		"processor\t: 0\nFeatures\t: fp asimd evtstrm crc32 cpuid\n":                                        "aes, sha2",
		"model name : lain\nflags : aes\n":                                                                  "",
	} {
		if x := kurangCPU(info); x != hasil {
			t.Errorf("%q: %q", info, x)
		}
	}
}

func bukaUji(t *testing.T, folder string) []string {
	t.Helper()
	var l []string
	if err := filepath.WalkDir(folder, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			s, _ := filepath.Rel(folder, p)
			l = append(l, filepath.ToSlash(s))
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return l
}

// TestSiapkanNext membuka berbagai bentuk arsip: dari folder proyek, dari isi standalone, dan dari monorepo.
func TestSiapkanNext(t *testing.T) {
	t.Parallel()
	pindah := func(isi map[string]string, awalan ...[2]string) map[string]string {
		out := map[string]string{}
		for n, s := range isi {
			for _, a := range awalan { // yang pertama cocok
				if sisa, ok := strings.CutPrefix(n, a[0]); ok {
					n = a[1] + sisa
					break
				}
			}
			out[n] = s
		}
		return out
	}
	proyek := situsNextDemo("satu")
	for _, x := range []struct {
		nama, situs string
		isi         map[string]string
	}{
		{"folder proyek", ".", proyek},
		{"folder proyek tanpa public", ".", func() map[string]string {
			m := maps.Clone(proyek)
			delete(m, "public/robots.txt")
			return m
		}()},
		{"proyek di dalam pembungkus", ".", pindah(proyek, [2]string{"", "situs-ku/"})},
		{"isi standalone", ".", pindah(proyek, [2]string{".next/standalone/", ""})},
		{"monorepo", "apps/web", pindah(proyek, [2]string{".next/standalone/node_modules/", ".next/standalone/node_modules/"}, [2]string{".next/standalone/", ".next/standalone/apps/web/"})},
		{"monorepo dari akarnya", "apps/web", pindah(proyek, [2]string{".next/standalone/node_modules/", "apps/web/.next/standalone/node_modules/"}, [2]string{".next/standalone/", "apps/web/.next/standalone/apps/web/"}, [2]string{"", "apps/web/"})},
	} {
		t.Run(x.nama, func(t *testing.T) {
			t.Parallel()
			d := t.TempDir()
			taruh := func(n, isi string) {
				p := filepath.Join(d, filepath.FromSlash(n))
				if err := errorPertama(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte(isi), 0o644)); err != nil {
					t.Fatal(err)
				}
			}
			// Sisa build lama dibuang, berkas pemilik dibiarkan.
			taruh(".next/BUILD_ID", "lama")
			taruh(".next/static/lama/a.js", "x")
			taruh("server.js", "x")
			taruh("node_modules/lama/index.js", "x")
			taruh("azzuranext.json", "{}")
			taruh(berkasHasil, `{"jenis":"next","bun":"","berkas":".","kompilasi":false}`)
			taruh(berkasUnggahan, string(tarDemo(x.isi)))
			var catatan []string
			h, err := siapkanNext(contextUji, SpekAplikasi{Nama: "a", Jenis: appNext}, d, func(f string, a ...any) { catatan = append(catatan, f) })
			if err != nil || h.Jenis != appNext || h.Berkas != x.situs || h.Build != "satu" || h.Catatan != "" {
				t.Fatalf("%v %+v", err, h)
			}
			ada := bukaUji(t, d)
			for _, n := range []string{"server.js", ".next/BUILD_ID", ".next/static/satu/app.css"} {
				if x.situs != "." {
					n = x.situs + "/" + n
				}
				if !slices.Contains(ada, n) {
					t.Errorf("%s tidak ada: %v", n, ada)
				}
			}
			if x.isi["public/robots.txt"] != "" && !slices.ContainsFunc(ada, func(n string) bool { return strings.HasSuffix(n, "public/robots.txt") }) {
				t.Errorf("public tertinggal: %v", ada)
			}
			sharp := paketSharp()
			for _, n := range []string{"node_modules/next/package.json", "node_modules/" + sharp[0] + "/package.json", "node_modules/" + sharp[1] + "/package.json", "azzuranext.json"} {
				if !slices.Contains(ada, n) {
					t.Errorf("%s tidak ada: %v", n, ada)
				}
			}
			for _, n := range ada {
				if !strings.HasPrefix(n, folderLama) && (strings.Contains(n, "lama") || strings.HasPrefix(n, folderKerja+"/buka") || strings.Contains(n, ".baru")) || strings.HasPrefix(n, berkasUnggahan) {
					t.Errorf("sisa: %s", n)
				}
			}
			if x.situs != "." && slices.Contains(ada, "server.js") {
				t.Error("situs lama di akar masih ada, jadi bisa ikut dijalankan")
			}
			if s, err := folderNext(os.DirFS(d), ""); err != nil || s != x.situs {
				t.Errorf("saat dijalankan ketemu %q %v", s, err)
			}
			// Dipasang ulang tanpa unggahan: tidak ada yang berubah.
			if h, err := siapkanNext(contextUji, SpekAplikasi{Nama: "a", Jenis: appNext}, d, func(string, ...any) {}); err != nil || h.Build != "satu" {
				t.Errorf("%v %+v", err, h)
			}
		})
	}
}

// monorepoNextDemo seperti situsNextDemo, tetapi situsnya ada di apps/web.
func monorepoNextDemo(build string) map[string]string {
	m := map[string]string{}
	for n, s := range situsNextDemo(build) {
		if sisa, ok := strings.CutPrefix(n, ".next/standalone/"); ok && !strings.HasPrefix(sisa, "node_modules/") {
			n = ".next/standalone/apps/web/" + sisa
		}
		m[n] = s
	}
	return m
}

// TestSimpananNext: simpanan azzuranext ikut ke build yang baru, kecuali kalau nomor build-nya sama.
func TestSimpananNext(t *testing.T) {
	t.Parallel()
	d := t.TempDir()
	taruh := func(n, isi string) {
		p := filepath.Join(d, filepath.FromSlash(n))
		if err := errorPertama(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte(isi), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	const simpanan = "/.next/cache/azzuranext/"
	dulu, bawaan := "", situsNextDemo("empat")
	bawaan[".next/standalone"+simpanan+"dariPC/aa/x"] = "simpanan dari PC"
	siapkan := func() HasilSiap {
		h, err := siapkanNext(contextUji, SpekAplikasi{Nama: "a", Jenis: appNext}, d, func(string, ...any) {})
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(h)
		taruh(berkasHasil, string(b))
		return h
	}
	for _, x := range []struct {
		build, situs string
		isi          map[string]string
		ikut, sisa   bool
	}{
		{"satu", ".", situsNextDemo("satu"), false, false}, // belum ada build sebelumnya
		{"dua", ".", situsNextDemo("dua"), true, false},
		{"tiga", "apps/web", monorepoNextDemo("tiga"), true, false}, // letak situsnya berganti
		{"tiga", "apps/web", monorepoNextDemo("tiga"), false, false},
		{"empat", ".", bawaan, true, false},
		{"lima", ".", situsNextDemo("lima"), false, true}, // situs lain yang memakai nama aplikasi yang sudah dihapus
		{"enam", ".", situsNextDemo("enam"), true, false},
	} {
		if x.sisa {
			if err := os.Remove(filepath.Join(d, filepath.FromSlash(berkasHasil))); err != nil {
				t.Fatal(err)
			}
			for range 2 { // hasil build yang tertinggal dipasang begitu namanya dipakai, lalu dipasang ulang
				if h := siapkan(); !h.Sisa || h.Build != dulu {
					t.Errorf("%+v", h)
				}
			}
		}
		taruh(berkasUnggahan, string(tarDemo(x.isi)))
		if h := siapkan(); h.Build != x.build || h.Berkas != x.situs || h.Sisa {
			t.Fatalf("%s: %+v", x.build, h)
		}
		var ada []string
		for _, n := range bukaUji(t, d) {
			if strings.Contains(n, "/cache/") && !strings.HasPrefix(n, folderLama) {
				ada = append(ada, n)
			}
		}
		awalan := strings.TrimPrefix(x.situs+simpanan, "./")
		if harus := []string{awalan + "aaaaaaaaaaaa/bb/gambar"}; x.ikut && !slices.Equal(ada, harus) || !x.ikut && len(ada) > 0 {
			t.Errorf("%s: simpanannya %v", x.build, ada)
		}
		// Pelayan lama masih sempat menyimpan halaman sebelum yang baru dijalankan.
		taruh(awalan+"cccccccccccc/dd/halaman", "halaman")
		buangBasi(d, filepath.Join(d, x.situs))
		_, err := os.Stat(filepath.Join(d, filepath.FromSlash(awalan+"cccccccccccc/dd/halaman")))
		if sama := x.build == dulu; errors.Is(err, os.ErrNotExist) != sama {
			t.Errorf("%s sesudah %q: %v", x.build, dulu, err)
		}
		// Pemasangannya terputus sebelum hasil build lama dibuang, lalu situsnya menyala lagi: simpanan yang baru terkumpul tetap ada.
		taruh(awalan+"cccccccccccc/dd/halaman", "halaman")
		buangBasi(d, filepath.Join(d, x.situs))
		if _, err := os.Stat(filepath.Join(d, filepath.FromSlash(awalan+"cccccccccccc/dd/halaman"))); err != nil {
			t.Errorf("%s menyala kedua kali: %v", x.build, err)
		}
		dulu = x.build
		if err := os.RemoveAll(filepath.Join(d, filepath.FromSlash(awalan))); err != nil {
			t.Fatal(err)
		}
		taruh(awalan+"aaaaaaaaaaaa/bb/gambar", "gambar")
	}
}

// TestJawabNext: panel membuka halaman depan sebagai browser, karena azzuranext boleh memberi bot halaman dari build lama.
func TestJawabNext(t *testing.T) {
	t.Parallel()
	var tajuk http.Header
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tajuk = r.Header.Clone()
		http.Redirect(w, r, "/id", http.StatusTemporaryRedirect)
	}))
	defer s.Close()
	if kode := (&mesinSystemd{}).Jawab(contextUji, portDari(t, s)); kode != 307 {
		t.Errorf("kode %d", kode)
	}
	if ua := tajuk.Get("User-Agent"); !strings.HasPrefix(ua, "Mozilla/5.0 (") {
		t.Errorf("%q", ua)
	}
}

// TestArsipNextRusak: hasil build yang tidak lengkap ditolak sebelum situs yang sedang jalan disentuh.
func TestArsipNextRusak(t *testing.T) {
	t.Parallel()
	d := t.TempDir()
	coba := func(isi map[string]string) error {
		if err := errorPertama(os.MkdirAll(filepath.Join(d, folderKerja), 0o755), os.WriteFile(filepath.Join(d, filepath.FromSlash(berkasUnggahan)), tarDemo(isi), 0o644)); err != nil {
			t.Fatal(err)
		}
		_, err := siapkanNext(contextUji, SpekAplikasi{Nama: "a", Jenis: appNext}, d, func(string, ...any) {})
		return err
	}
	if err := coba(situsNextDemo("satu")); err != nil {
		t.Fatal(err)
	}
	_ = os.RemoveAll(filepath.Join(d, filepath.FromSlash(folderLama)))
	utuh := bukaUji(t, d)
	for kurang, galat := range map[string]string{
		".next/standalone/node_modules/next/": "paket next tidak ada",
		".next/static/":                       "folder .next/static tidak ada",
		".next/standalone/server.js":          "belum standalone",
		".next/standalone/":                   "tidak ketemu hasil build",
	} {
		isi := situsNextDemo("dua")
		maps.DeleteFunc(isi, func(n, _ string) bool { return strings.HasPrefix(n, kurang) })
		if err := coba(isi); err == nil || !strings.Contains(err.Error(), galat) {
			t.Errorf("tanpa %s: %v, harusnya memuat %q", kurang, err, galat)
		}
		if kini := bukaUji(t, d); !slices.Equal(kini, utuh) {
			t.Errorf("tanpa %s: folder situs berubah: %v", kurang, kini)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(d, ".next", "BUILD_ID")); string(b) != "satu" {
		t.Errorf("build yang jalan berganti: %s", b)
	}
}

// TestTautanArsip: pnpm menyusun node_modules dengan tautan. Yang menunjuk ke luar arsip tidak pernah dibuat.
func TestTautanArsip(t *testing.T) {
	t.Parallel()
	d := t.TempDir()
	if err := os.Symlink("a", filepath.Join(d, "coba")); err != nil {
		t.Skip("komputer ini tidak mengizinkan tautan: ", err)
	}
	isi := situsNextDemo("satu")
	const paket, next = ".next/standalone/node_modules/", ".next/standalone/node_modules/.pnpm/next@16.1.1/node_modules/next/package.json"
	isi[next] = isi[paket+"next/package.json"]
	delete(isi, paket+"next/package.json")
	tautan := map[string]string{paket + "next": ".pnpm/next@16.1.1/node_modules/next", paket + "jahat": "../../../../etc", paket + "jahat2": "/etc/passwd", ".next/standalone/node_modules/.pnpm/node_modules/next": "../next@16.1.1/node_modules/next"}
	var b, c bytes.Buffer
	g := gzip.NewWriter(&b)
	w, z := tar.NewWriter(g), zip.NewWriter(&c)
	for n, s := range isi {
		_ = w.WriteHeader(&tar.Header{Name: n, Mode: 0o644, Size: int64(len(s)), Typeflag: tar.TypeReg})
		_, _ = w.Write([]byte(s))
		f, _ := z.Create(n)
		_, _ = f.Write([]byte(s))
	}
	for n, s := range tautan {
		_ = w.WriteHeader(&tar.Header{Name: n, Mode: 0o777, Linkname: s, Typeflag: tar.TypeSymlink})
		k := &zip.FileHeader{Name: n}
		k.SetMode(fs.ModeSymlink | 0o777)
		f, _ := z.CreateHeader(k)
		_, _ = f.Write([]byte(s))
	}
	if err := errorPertama(w.Close(), g.Close(), z.Close()); err != nil {
		t.Fatal(err)
	}
	for nama, arsip := range map[string][]byte{"tar": b.Bytes(), "zip": c.Bytes()} {
		d := filepath.Join(d, nama)
		if err := errorPertama(os.MkdirAll(filepath.Join(d, folderKerja), 0o755), os.WriteFile(filepath.Join(d, filepath.FromSlash(berkasUnggahan)), arsip, 0o644)); err != nil {
			t.Fatal(err)
		}
		if _, err := siapkanNext(contextUji, SpekAplikasi{Nama: "a", Jenis: appNext}, d, func(string, ...any) {}); err != nil {
			t.Errorf("%s: %v", nama, err)
			continue
		}
		if s, err := os.Readlink(filepath.Join(d, "node_modules", "next")); err != nil || filepath.ToSlash(s) != ".pnpm/next@16.1.1/node_modules/next" {
			t.Errorf("%s: %q %v", nama, s, err)
		}
		for _, n := range []string{"jahat", "jahat2"} {
			if _, err := os.Lstat(filepath.Join(d, "node_modules", n)); err == nil {
				t.Errorf("%s: tautan %s keluar dari arsip", nama, n)
			}
		}
	}
}

// TestAplikasiNext menjalankan alurnya dari halaman web: dibuat kosong, diunggah, jalan, lalu dihapus bersama mesinnya.
// mesinMacet tidak bisa mengubah setelan aplikasi, misalnya karena systemd tidak menjawab.
type mesinMacet struct{ Mesin }

func (mesinMacet) Atur(context.Context, SpekAplikasi) error {
	return galat(502, "systemd tidak menjawab")
}

func TestAplikasiNext(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	const alamat = "/api/v1/aplikasi/berita"
	for _, x := range []struct {
		isi  map[string]any
		kata string
	}{
		{map[string]any{"sumber": "web"}, "aplikasi Bun"},
		{map[string]any{"sumber": "github", "github": "https://github.com/contoh/situs"}, "Build di PC"},
		{map[string]any{"sumber": "kosong", "port": 0}, "harus punya port"},
	} {
		x.isi["nama"], x.isi["jenis"] = "berita", "next"
		if r, isi := u.web("POST", "/api/v1/aplikasi", x.isi); r.StatusCode != 400 || !strings.Contains(isi, x.kata) {
			t.Errorf("%v: %d %s", x.isi, r.StatusCode, isi)
		}
	}
	mesin := func() (m MesinNext) {
		_, isi := u.web("GET", "/api/v1/next", nil)
		if err := json.Unmarshal([]byte(isi), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	if m := mesin(); len(m.Versi) != 0 || m.Usang || m.Ukuran != 0 {
		t.Errorf("mesinnya belum boleh ada: %+v", m)
	}
	if r, isi := u.web("POST", "/api/v1/aplikasi", map[string]any{"nama": "berita", "jenis": "next", "sumber": "kosong", "kompilasi": true, "bun": "1.4.5"}); r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, isi)
	}
	s, err := u.p.spekApp("berita")
	if err != nil || s.Jenis != appNext || s.Bun != "" || s.Kompilasi || s.Port == 0 || s.MemoriMB != memoriNext {
		t.Fatalf("%v %+v", err, s)
	}
	kirim := func(isi map[string]string) *Tugas {
		r, b := u.web("POST", alamat+"/unggah", tarDemo(isi), func(r *http.Request) { r.Header.Set("Content-Type", "application/octet-stream") })
		if r.StatusCode != 202 {
			t.Fatalf("unggah: %d %s", r.StatusCode, b)
		}
		return u.tungguTugas(b)
	}
	if x := kirim(map[string]string{"index.html": "<p>"}); x.Keadaan != "gagal" || !strings.Contains(x.Galat, "tidak ketemu hasil build") {
		t.Errorf("%+v", x)
	}
	x := kirim(situsNextDemo("satu"))
	if pesan := strings.Join(x.Pesan, "|"); x.Keadaan != "selesai" || !strings.Contains(pesan, "build satu") || !strings.Contains(pesan, "Membuka halaman depan") || strings.Contains(pesan, "Mengunduh") {
		t.Fatalf("%+v", x) // mesinnya sudah terpasang sejak unggahan pertama
	}
	if x := kirim(situsNextDemo("dua")); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	if _, err := os.Stat(filepath.Join(u.p.folderApp, "berita", filepath.FromSlash(folderLama))); err == nil {
		t.Error("hasil build lama belum dibuang")
	}
	_, isi := u.web("GET", alamat, nil)
	var a Aplikasi
	if err := json.Unmarshal([]byte(isi), &a); err != nil || a.Keadaan != "jalan" || a.Hasil == nil || a.Hasil.Build != "dua" || a.Mesin["azzuranext"] == "" || a.Mesin["node"] == "" {
		t.Errorf("%v %s", err, isi)
	}
	if _, isi := u.web("GET", alamat+"/berkas", nil); !strings.Contains(isi, `"server.js"`) || strings.Contains(isi, "BUILD_ID") {
		t.Errorf("isi .next tidak perlu tampil: %s", isi)
	}
	if m := mesin(); m.Versi["node"] == "" || m.Usang || m.Ukuran < 1000 || !slices.Equal(m.Dipakai, []string{"berita"}) {
		t.Errorf("%+v", m)
	}
	if r, isi := u.web("DELETE", "/api/v1/next", nil); r.StatusCode != 409 || !strings.Contains(isi, "masih dipakai berita") {
		t.Errorf("%d %s", r.StatusCode, isi)
	}
	if r, isi := u.web("PUT", alamat, map[string]any{"port": 0}); r.StatusCode != 400 || !strings.Contains(isi, "harus punya port") {
		t.Errorf("%d %s", r.StatusCode, isi)
	}
	// Gagal menyala: hasil build lama ditinggal, karena nomornya masih diperiksa saat situsnya akhirnya menyala.
	mesinnya := u.p.mesin
	u.p.mesin = mesinMacet{mesinnya}
	if x := kirim(situsNextDemo("dua")); x.Keadaan != "gagal" || !strings.Contains(x.Galat, "systemd") {
		t.Fatalf("%+v", x)
	}
	u.p.mesin = mesinnya
	if d := filepath.Join(u.p.folderApp, "berita"); len(nomorSama(d, d)) != 1 {
		t.Error("nomor build lama sudah hilang")
	}
	// Aplikasi yang diganti jenisnya lalu dihapus tanpa foldernya tidak mewariskan halamannya ke situs lain yang memakai nama itu.
	if x := kirim(situsNextDemo("tiga")); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	halaman := filepath.Join(u.p.folderApp, "berita", ".next", "cache", "azzuranext", "aaaaaaaaaaaa", "bb", "halaman")
	if err := errorPertama(os.MkdirAll(filepath.Dir(halaman), 0o755), os.WriteFile(halaman, []byte("milik situs lama"), 0o644)); err != nil {
		t.Fatal(err)
	}
	if x := u.selesai("PUT", alamat, map[string]any{"jenis": "bun"}); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	if r, isi := u.web("DELETE", alamat, nil); r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, isi)
	}
	// Hasil build yang tertinggal dipasang lagi begitu namanya dipakai.
	if x := u.selesai("POST", "/api/v1/aplikasi", map[string]any{"nama": "berita", "jenis": "next", "sumber": "kosong"}); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	if x := kirim(situsNextDemo("empat")); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	if _, err := os.Stat(halaman); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("simpanan aplikasi yang dihapus terbawa: %v", err)
	}
	// Aplikasi Bun dari GitHub diubah menjadi situs Next.js: tinggal menunggu unggahannya.
	if x := u.selesai("POST", "/api/v1/aplikasi", map[string]any{"nama": "lama", "sumber": "github", "github": "https://github.com/contoh/situs", "jalankan": "index.ts"}); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	if x := u.selesai("PUT", "/api/v1/aplikasi/lama", map[string]any{"jenis": "next"}); x.Keadaan != "gagal" || !strings.Contains(x.Galat, "tidak ketemu hasil build") {
		t.Errorf("%+v", x)
	}
	if s, err := u.p.spekApp("lama"); err != nil || s.GitHub != "" || s.Bun != "" || s.Jalankan != "" || s.Jenis != appNext {
		t.Errorf("%v %+v", err, s)
	}
}

func TestMesinNext(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	if x := u.selesai("POST", "/api/v1/next", nil); x.Keadaan != "selesai" || !strings.Contains(strings.Join(x.Pesan, "|"), "Menguji azzuranext") {
		t.Fatalf("%+v", x)
	}
	l, _ := os.ReadDir(u.p.folderNext)
	if len(l) != 3 {
		t.Errorf("sisa unduhan: %v", l)
	}
	if x := u.selesai("POST", "/api/v1/next", nil); x.Keadaan != "selesai" || len(x.Pesan) != 0 {
		t.Errorf("yang sudah terpasang tidak diunduh lagi: %+v", x)
	}
	// Panel yang baru membawa Node lain: hanya Node yang diunduh lagi.
	if err := os.WriteFile(filepath.Join(u.p.folderNext, "versi.json"), []byte(`{"azzuranext":"`+nextTeruji[runtime.GOARCH][0].versi+`","node":"24.1.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if m := u.p.mesinNext(); !m.Usang {
		t.Errorf("%+v", m)
	}
	x := u.selesai("POST", "/api/v1/next", nil)
	if pesan := strings.Join(x.Pesan, "|"); x.Keadaan != "selesai" || !strings.Contains(pesan, "Mengunduh Node 24.24.0") || strings.Contains(pesan, "Mengunduh azzuranext") {
		t.Errorf("%+v", x)
	}
	if r, _ := u.web("DELETE", "/api/v1/next", nil); r.StatusCode != 200 {
		t.Error("mesin yang tidak dipakai harus bisa dihapus")
	}
	if m := u.p.mesinNext(); len(m.Versi) != 0 || m.Ukuran != 0 || m.Usang {
		t.Errorf("%+v", m)
	}
	if r, _ := u.web("DELETE", "/api/v1/next", nil); r.StatusCode != 404 {
		t.Errorf("%d", r.StatusCode)
	}
}

func TestUnduhProgramRusak(t *testing.T) {
	t.Parallel()
	isi := tarDemo(map[string]string{"node/bin/node": "node!"})
	potong := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(isi[:len(isi)-potong]) }))
	defer s.Close()
	h := sha256.Sum256(isi)
	d := t.TempDir()
	coba := func(dalam, cap string) (string, error) {
		return unduhProgram(contextUji, d, "Node", dalam, rilisProgram{"24.24.0", s.URL, cap, int64(len(isi))}, func(string) {})
	}
	f, err := coba("node/bin/node", hex.EncodeToString(h[:]))
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(f); string(b) != "node!" {
		t.Errorf("%s", b)
	}
	if _, err := coba("node/bin/node", "salah"); err == nil || !strings.Contains(err.Error(), "sidik jarinya") {
		t.Errorf("%v", err)
	}
	if _, err := coba("node/bin/bun", hex.EncodeToString(h[:])); err == nil || !strings.Contains(err.Error(), "tidak ada di dalamnya") {
		t.Errorf("%v", err)
	}
	potong = 12
	if _, err := coba("node/bin/node", hex.EncodeToString(h[:])); err == nil {
		t.Error("unduhan terputus lolos")
	}
	if l, _ := os.ReadDir(d); len(l) != 0 {
		t.Errorf("sisa: %v", l)
	}
}
