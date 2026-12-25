package main

import (
	"bytes"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestFolderModul(t *testing.T) {
	t.Parallel()
	m := &fstest.MapFile{Data: []byte("module a\n")}
	for _, x := range []struct {
		isi        fstest.MapFS
		mau, galat string
	}{
		{fstest.MapFS{"go.mod": m, "alat/go.mod": m}, ".", ""},
		{fstest.MapFS{"server/go.mod": m, "web/index.html": m}, "server", ""},
		{fstest.MapFS{"a/go.mod": m, "b/go.mod": m}, "", "ada 2 proyek"},
		{fstest.MapFS{"main.go": m}, "", "tidak ketemu go.mod"},
	} {
		d, err := folderModul(x.isi)
		if d != x.mau || (err == nil) != (x.galat == "") || err != nil && !strings.Contains(err.Error(), x.galat) {
			t.Errorf("%v: %q %v", x, d, err)
		}
	}
}

func TestPerluAlatGo(t *testing.T) {
	t.Parallel()
	for nama, mau := range map[string]bool{"bin/go": true, "bin/gofmt": false, "src/net/http/server.go": true, "src/net/http/server_test.go": false, "src/net/testdata/a": false,
		"src/cmd/go/main.go": false, "pkg/tool/linux_arm64/compile": true, "pkg/tool/linux_arm64/vet": false, "pkg/include/textflag.h": true, "doc/a.html": false, "test/a.go": false} {
		if perluAlatGo(nama) != mau {
			t.Errorf("%s harus %v", nama, mau)
		}
	}
}

func tulisUji(t *testing.T, folder string, isi map[string]string) {
	t.Helper()
	for n, s := range isi {
		f := filepath.Join(folder, filepath.FromSlash(n))
		if err := errorPertama(os.MkdirAll(filepath.Dir(f), 0o755), os.WriteFile(f, []byte(s), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
}

// TestSusunGo: kode Go lama dibuang saat proyek baru masuk, sedangkan data aplikasinya tetap.
func TestSusunGo(t *testing.T) {
	t.Parallel()
	d, asal := t.TempDir(), t.TempDir()
	tulisUji(t, d, map[string]string{"go.mod": "module a\n", "lama.go": "package main", "vendor/modules.txt": "", "vendor/x/x.go": "package x", "data/isi.db": "data", folderKerja + "/a.go": "x"})
	ada := func(nama string) bool { return adaBerkas(os.DirFS(d), nama) }
	if _, err := susunGo(d)(asal); err != nil || !ada("lama.go") {
		t.Errorf("tanpa go.mod baru, kode lamanya tetap: %v", err)
	}
	tulisUji(t, asal, map[string]string{"go.mod": "module a\n"})
	if _, err := susunGo(d)(asal); err != nil || ada("lama.go") || ada("vendor/x/x.go") || !ada("data/isi.db") || !ada(folderKerja+"/a.go") {
		t.Errorf("%v", err)
	}
}

func TestHematGo(t *testing.T) {
	t.Parallel()
	e := envAplikasi(SpekAplikasi{Nama: "a", Jenis: appGo, Port: 3000, MemoriMB: 128, Env: map[string]string{"GOMAXPROCS": "4"}}, "/srv/aplikasi/a")
	for _, x := range []string{"GOGC=50", "GOMAXPROCS=4", "GOMEMLIMIT=108MiB", "PORT=3000"} {
		if !slices.Contains(e, x) {
			t.Errorf("%s tidak ada di %v", x, e)
		}
	}
	if e := strings.Join(envAplikasi(SpekAplikasi{Nama: "a", Jenis: appGo}, "/a"), " "); strings.Contains(e, "GOMEMLIMIT") {
		t.Error("tanpa batas memori, GOMEMLIMIT tidak diisi")
	}
	if e := strings.Join(envAplikasi(SpekAplikasi{Nama: "a", Bun: "1.5.0", MemoriMB: 128}, "/a"), " "); strings.Contains(e, "GOGC") {
		t.Error("aplikasi Bun tidak memakai setelan Go")
	}
}

func TestSebabGo(t *testing.T) {
	t.Parallel()
	for pesan, mau := range map[string]string{
		"go: go.mod requires go >= 1.99 (running go 1.27.5; GOTOOLCHAIN=local)": "Go yang lebih baru",
		"main.go:4:2: missing go.sum entry for module providing package x":      "go mod tidy",
		"package x: build constraints exclude all Go files in /x":               "cgo",
		"./main.go:5:2: undefined: x":                                           "membangun program Go gagal",
	} {
		if err := sebabGo(pesan, os.ErrInvalid); !strings.Contains(err.Error(), mau) {
			t.Errorf("%s: %v", pesan, err)
		}
	}
}

// TestBangunGo membangun proyek kecil dengan Go di komputer ini, kalau ada.
func TestBangunGo(t *testing.T) {
	t.Parallel()
	program, err := exec.LookPath("go")
	if err != nil {
		t.Skip("Go tidak ada di sini")
	}
	d, catatan := t.TempDir(), &bytes.Buffer{}
	g := pembangunGo{program: program, simpanan: t.TempDir(), tmp: t.TempDir(), folder: d, catatan: catatan}
	tulisUji(t, d, map[string]string{folderKerja + "/kosong": "", "go.mod": "module contoh/a\n\ngo 1.21\n", "isi/isi.go": "package isi\n", "cmd/server/main.go": "package main\n\nfunc main() { println(\"satu\") }\n"})
	siap := func(jalankan string) (HasilSiap, time.Time) {
		t.Helper()
		h, err := g.siapkan(jalankan)
		if err != nil {
			t.Fatalf("%v\n%s", err, catatan)
		}
		st, err := os.Stat(filepath.Join(d, filepath.FromSlash(berkasProgram)))
		if err != nil {
			t.Fatal(err)
		}
		return h, st.ModTime()
	}
	h, satu := siap("")
	if h.Jenis != appGo || h.Berkas != "cmd/server" || bacaAngka(filepath.Join(g.simpanan, "ukuran")) == 0 {
		t.Errorf("%+v", h)
	}
	if _, lagi := siap("cmd/server"); !lagi.Equal(satu) || !strings.Contains(catatan.String(), "tidak berubah") {
		t.Error("program yang sama tidak boleh ditulis ulang")
	}
	tulisUji(t, d, map[string]string{"cmd/server/main.go": "package main\n\nfunc main() { salah }\n"})
	if _, err := g.siapkan(""); err == nil || !strings.Contains(catatan.String(), "undefined: salah") {
		t.Errorf("%v", err)
	}
	if st, err := os.Stat(filepath.Join(d, filepath.FromSlash(berkasProgram))); err != nil || !st.ModTime().Equal(satu) {
		t.Error("bangun yang gagal tidak boleh mengganti program lama")
	}
	tulisUji(t, d, map[string]string{"cmd/server/main.go": "package main\n\nfunc main() {}\n", "cmd/lain/main.go": "package main\n\nfunc main() {}\n"})
	if _, err := g.siapkan(""); err == nil || !strings.Contains(err.Error(), "ada 2 program") {
		t.Errorf("%v", err)
	}
	if l, _ := os.ReadDir(g.tmp); len(l) != 0 {
		t.Errorf("sisa: %v", l)
	}
}

func TestAplikasiGo(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	alamat := "/api/v1/aplikasi/stok"
	if r, isi := u.web("POST", "/api/v1/aplikasi", map[string]any{"nama": "stok", "jenis": "go", "sumber": "kosong", "bun": "1.4.5"}); r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, isi)
	}
	if s, err := u.p.spekApp("stok"); err != nil || s.Jenis != appGo || s.Bun != "" || s.MemoriMB != memoriGo {
		t.Fatalf("%v %+v", err, s)
	}
	kirim := func(isi map[string]string) *Tugas {
		r, b := u.web("POST", alamat+"/unggah", tarDemo(isi), func(r *http.Request) { r.Header.Set("Content-Type", "application/octet-stream") })
		if r.StatusCode != 202 {
			t.Fatalf("unggah: %d %s", r.StatusCode, b)
		}
		return u.tungguTugas(b)
	}
	if x := kirim(map[string]string{"main.go": "package main"}); x.Keadaan != "gagal" || !strings.Contains(x.Galat, "tidak ketemu go.mod") {
		t.Errorf("%+v", x)
	}
	if x := kirim(map[string]string{"stok/go.mod": "module stok\n", "stok/main.go": "package main"}); x.Keadaan != "selesai" || strings.Contains(strings.Join(x.Pesan, "|"), "Mengunduh") {
		t.Errorf("alatnya sudah terpasang sejak unggahan pertama: %+v", x)
	}
	g := u.p.alatGo()
	if g.Versi != goTeruji[runtime.GOARCH].versi || g.Ukuran < 1000 || !slices.Equal(g.Dipakai, []string{"stok"}) {
		t.Errorf("%+v", g)
	}
	alat := filepath.Join(u.p.folderGo, "alat", "bin")
	if l, _ := os.ReadDir(alat); len(l) != 1 {
		t.Errorf("hanya bin/go yang dibutuhkan: %v", l)
	}
	// Alatnya boleh dihapus walau aplikasinya masih ada, karena yang jalan programnya sendiri.
	tulisUji(t, u.p.folderGo, map[string]string{"simpanan/bangun/a": "x"})
	if r, isi := u.web("DELETE", "/api/v1/go", nil); r.StatusCode != 200 {
		t.Errorf("%d %s", r.StatusCode, isi)
	}
	if l, err := os.ReadDir(filepath.Join(u.p.folderGo, "simpanan")); err != nil || len(l) != 0 || u.p.alatGo().Versi != "" {
		t.Errorf("%v %v", err, l)
	}
	if r, _ := u.web("DELETE", "/api/v1/go", nil); r.StatusCode != 404 {
		t.Errorf("%d", r.StatusCode)
	}
	if x := u.selesai("POST", alamat+"/pasang", nil); x.Keadaan != "selesai" || !strings.Contains(strings.Join(x.Pesan, "|"), "Mengunduh Go") {
		t.Errorf("%+v", x)
	}
}
