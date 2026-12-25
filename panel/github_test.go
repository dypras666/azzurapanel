package main

import (
	"archive/tar"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Tidak paralel, karena mengganti alamat GitHub untuk seluruh paket.
func TestAmbilGitHub(t *testing.T) {
	isi := []tar.Header{
		{Name: "proyek-1/go.mod"},
		{Name: "proyek-1/contoh/api/index.ts"},
		{Name: "proyek-1/contoh/api/src/a.ts", Mode: 0o755},
		{Name: "proyek-1/contoh/api/dalam", Typeflag: tar.TypeSymlink, Linkname: "src"},
		{Name: "proyek-1/contoh/api/luar", Typeflag: tar.TypeSymlink, Linkname: "../../go.mod"},
		{Name: "proyek-1/contoh/api-lain/x.ts"},
		{Name: "proyek-1/contoh/tunggal/src/b.ts"},
	}
	var minta []string
	kode := 404
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cabang := strings.TrimPrefix(r.URL.Path, "/nama/proyek/tar.gz/")
		minta = append(minta, cabang)
		if cabang != "HEAD" && cabang != "main" && cabang != "fitur/baru" {
			w.WriteHeader(kode)
			return
		}
		z := gzip.NewWriter(w)
		a := tar.NewWriter(z)
		for _, h := range isi {
			if h.Typeflag == 0 {
				h.Typeflag, h.Size = tar.TypeReg, 1
			}
			_ = a.WriteHeader(&h)
			if h.Size > 0 {
				_, _ = a.Write([]byte("x"))
			}
		}
		_ = a.Close()
		_ = z.Close()
	}))
	defer s.Close()
	defer func(lama string) { alamatCodeload = lama }(alamatCodeload)
	alamatCodeload = s.URL

	const repo = "https://github.com/nama/proyek"
	semua := []string{"contoh/api-lain/x.ts", "contoh/api/index.ts", "contoh/api/src/a.ts", "contoh/tunggal/src/b.ts", "go.mod"}
	api := []string{"index.ts", "src/a.ts"}
	for _, x := range []struct {
		alamat       string
		berkas, coba []string
	}{
		{repo, semua, []string{"HEAD"}},
		{repo + "/tree/main/", semua, []string{"main"}},
		{repo + "/tree/fitur/baru", semua, []string{"fitur/baru"}},
		{repo + "/tree/main/contoh/api", api, []string{"main/contoh/api", "main/contoh", "main"}},
		{repo + "/tree/fitur/baru/contoh/api/", api, []string{"fitur/baru/contoh/api", "fitur/baru/contoh", "fitur/baru"}},
		{repo + "/tree/main/contoh/tunggal", []string{"src/b.ts"}, []string{"main/contoh/tunggal", "main/contoh", "main"}},
	} {
		minta = nil
		d := t.TempDir()
		n, err := ambilGitHub(x.alamat, d, nil)
		if ada := berkasUji(t, d); err != nil || n != len(x.berkas) || !slices.Equal(ada, x.berkas) || !slices.Equal(minta, x.coba) {
			t.Errorf("%s: %d %v %v, dicoba %v", x.alamat, n, err, ada, minta)
		}
	}

	// Jenis Go membawa tautan. Yang menunjuk ke luar foldernya tidak ikut.
	d := t.TempDir()
	if _, err := ambilGitHub(repo+"/tree/main/contoh/api", d, func(asal string) (string, error) { return asal, nil }); err != nil {
		if os.Getenv("OS") != "Windows_NT" { // membuat tautan di Windows butuh izin khusus
			t.Error(err)
		}
	} else {
		if _, err := os.Lstat(filepath.Join(d, "luar")); err == nil {
			t.Error("tautan ke luar folder ikut dibuat")
		}
		if _, err := os.Lstat(filepath.Join(d, "dalam")); err != nil {
			t.Error(err)
		}
	}

	for _, x := range []struct{ alamat, pesan string }{
		{repo + "/tree/main/tidak/ada", "folder tidak/ada tidak ada"},
		{repo + "/tree/main/go.mod", "folder go.mod tidak ada"},
		{repo + "/tree/lain/contoh", "kode 404"},
		{repo + "/tree/main/../x", "tidak sah"},
		{repo + "/tree/a" + strings.Repeat("/a", maksRuasGitHub), "tidak sah"},
	} {
		if _, err := ambilGitHub(x.alamat, t.TempDir(), nil); err == nil || !strings.Contains(err.Error(), x.pesan) {
			t.Errorf("%s: %v", x.alamat, err)
		}
	}

	// Selain 404 berarti GitHub-nya yang bermasalah, jadi tidak dicoba berulang.
	kode, minta = 429, nil
	if _, err := ambilGitHub(repo+"/tree/lain/a/b", t.TempDir(), nil); err == nil || !strings.Contains(err.Error(), "429") || len(minta) != 1 {
		t.Errorf("%v %v", err, minta)
	}
}

func berkasUji(t *testing.T, d string) []string {
	t.Helper()
	var l []string
	err := filepath.WalkDir(d, func(s string, x os.DirEntry, err error) error {
		if err == nil && !x.IsDir() {
			r, _ := filepath.Rel(d, s)
			l = append(l, filepath.ToSlash(r))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(l)
	return l
}
