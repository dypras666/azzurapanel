package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFM(t *testing.T) {
	u := buatUji(t)
	app, data := filepath.Join(u.p.folderApp, "kasir"), filepath.Join(u.p.folderPlugin, "mosquitto")
	for _, d := range []string{filepath.Join(app, "src"), filepath.Join(app, folderKerja), data} {
		if err := os.MkdirAll(d, 0o775); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(app, "src", "index.ts"), []byte("console.log(1)\n"), 0o664); err != nil {
		t.Fatal(err)
	}
	luar := filepath.Join(t.TempDir(), "rahasia.txt")
	if err := os.WriteFile(luar, []byte("jangan terbaca"), 0o600); err != nil {
		t.Fatal(err)
	}
	q := func(s string) string { return url.QueryEscape(s) }

	// Tanpa plugin, operasi dan alamat unduhnya tertutup.
	if r, _ := u.web("GET", "/api/v1/fm", nil); r.StatusCode != 409 {
		t.Fatalf("fm terbuka tanpa plugin: %d", r.StatusCode)
	}
	if r, _ := u.web("GET", "/api/v1/fm/unduh?jalur="+q("aplikasi/kasir/src/index.ts"), nil); r.StatusCode != 409 {
		t.Fatalf("unduhan terbuka tanpa plugin: %d", r.StatusCode)
	}
	if x := u.selesai("POST", "/api/v1/plugin/azzrfilemanager", nil); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}

	_, isi := u.web("GET", "/api/v1/fm", nil)
	if !strings.Contains(isi, `"nama":"aplikasi"`) || !strings.Contains(isi, `"nama":"plugin"`) {
		t.Errorf("daftar akar: %s", isi)
	}
	_, isi = u.web("GET", "/api/v1/fm?jalur="+q("aplikasi/kasir"), nil)
	if !strings.Contains(isi, `"nama":"src"`) {
		t.Errorf("isi folder aplikasi: %s", isi)
	}
	// Nama berkas sesi PHP memuat isi cookie pengunjung yang sedang masuk.
	tulisUji(t, app, map[string]string{folderKerja + "/sesi/sess_rahasia": "x", folderKerja + "/sesi/lain": "x"})
	if _, isi := u.api("baca", "GET", "/api/v1/fm?jalur="+q("aplikasi/kasir/"+folderKerja+"/sesi"), nil); strings.Contains(isi, "rahasia") || !strings.Contains(isi, `"nama":"lain"`) {
		t.Errorf("isi folder sesi: %s", isi)
	}
	_, isi = u.web("GET", "/api/v1/fm/isi?jalur="+q("aplikasi/kasir/src/index.ts"), nil)
	if urai(t, isi)["isi"] != "console.log(1)\n" {
		t.Errorf("baca: %s", isi)
	}

	// Tulis, buat folder, pindah, salin.
	for _, x := range []struct {
		metode, jalur string
		isi           map[string]any
		mau           int
	}{
		{"PUT", "/api/v1/fm/isi", map[string]any{"jalur": "plugin/mosquitto/setelan/a.conf", "isi": "satu"}, 200},
		{"POST", "/api/v1/fm/folder", map[string]any{"jalur": "aplikasi/kasir/data/laporan"}, 200},
		{"POST", "/api/v1/fm/folder", map[string]any{"jalur": "aplikasi/kasir/data/laporan"}, 409},
		{"POST", "/api/v1/fm/pindah", map[string]any{"dari": "plugin/mosquitto/setelan/a.conf", "ke": "plugin/mosquitto/b.conf"}, 200},
		{"POST", "/api/v1/fm/salin", map[string]any{"dari": "plugin/mosquitto/b.conf", "ke": "plugin/mosquitto/c.conf"}, 200},
		{"POST", "/api/v1/fm/salin", map[string]any{"dari": "plugin/mosquitto/b.conf", "ke": "plugin/mosquitto/c.conf"}, 409},
		{"POST", "/api/v1/fm/salin", map[string]any{"dari": "plugin/mosquitto/setelan", "ke": "plugin/mosquitto/setelan2"}, 400},
		// Yang tidak boleh: ke luar akar, antarakar, folder aplikasi itu sendiri, dan folder kerja panel.
		{"PUT", "/api/v1/fm/isi", map[string]any{"jalur": "aplikasi/kasir/../../x", "isi": "x"}, 400},
		{"PUT", "/api/v1/fm/isi", map[string]any{"jalur": "lain/kasir/x", "isi": "x"}, 400},
		{"PUT", "/api/v1/fm/isi", map[string]any{"jalur": "aplikasi/baru.txt", "isi": "x"}, 400},
		{"PUT", "/api/v1/fm/isi", map[string]any{"jalur": "aplikasi/kasir/" + folderKerja + "/x", "isi": "x"}, 400},
		{"POST", "/api/v1/fm/pindah", map[string]any{"dari": "plugin/mosquitto/b.conf", "ke": "aplikasi/kasir/b.conf"}, 400},
		{"POST", "/api/v1/fm/pindah", map[string]any{"dari": "aplikasi/kasir/src", "ke": "aplikasi/kasir/src/dalam"}, 400},
		{"DELETE", "/api/v1/fm", map[string]any{"jalur": "aplikasi/kasir"}, 400},
		{"DELETE", "/api/v1/fm", map[string]any{"jalur": "plugin/mosquitto/tidak-ada"}, 404},
	} {
		if r, isi := u.web(x.metode, x.jalur, x.isi); r.StatusCode != x.mau {
			t.Errorf("%s %s %v: %d, maunya %d: %s", x.metode, x.jalur, x.isi, r.StatusCode, x.mau, isi)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(data, "c.conf")); string(b) != "satu" {
		t.Errorf("salinan berisi %q", b)
	}
	if l, _ := filepath.Glob(filepath.Join(data, ".fm-*")); len(l) > 0 {
		t.Errorf("berkas sementara tertinggal: %v", l)
	}

	// Tautan ke luar akar tidak tampil dan tidak bisa dibaca.
	if runtime.GOOS != "windows" {
		if err := os.Symlink(luar, filepath.Join(data, "tautan.txt")); err != nil {
			t.Fatal(err)
		}
		_, isi = u.web("GET", "/api/v1/fm?jalur="+q("plugin/mosquitto"), nil)
		if strings.Contains(isi, "tautan.txt") {
			t.Errorf("tautan tampil di daftar: %s", isi)
		}
		for _, a := range []string{"/api/v1/fm/isi?jalur=", "/api/v1/fm/unduh?jalur="} {
			if r, isi := u.web("GET", a+q("plugin/mosquitto/tautan.txt"), nil); r.StatusCode == 200 || strings.Contains(isi, "jangan terbaca") {
				t.Errorf("tautan ke luar akar terbaca lewat %s: %d", a, r.StatusCode)
			}
		}
	}

	// Unggah dan unduh. Token baca tidak boleh mengunduh, dan hanya izin penuh yang boleh menghapus.
	req, _ := http.NewRequest("POST", u.s.URL+"/api/v1/fm/unggah?jalur="+q("aplikasi/kasir/data/besar.bin"), bytes.NewReader([]byte{0, 1, 2, 3}))
	req.Header.Set("Authorization", "Bearer "+u.token["kelola"])
	r, err := http.DefaultClient.Do(req)
	if err != nil || r.StatusCode != 201 {
		t.Fatalf("unggah: %v %v", err, r)
	}
	r.Body.Close()
	if r, isi := u.api("kelola", "GET", "/api/v1/fm/unduh?jalur="+q("aplikasi/kasir/data/besar.bin"), nil); r.StatusCode != 200 || isi != "\x00\x01\x02\x03" {
		t.Errorf("unduh: %d %q", r.StatusCode, isi)
	}
	if r, _ := u.api("baca", "GET", "/api/v1/fm/unduh?jalur="+q("aplikasi/kasir/data/besar.bin"), nil); r.StatusCode != 403 {
		t.Errorf("token baca boleh mengunduh: %d", r.StatusCode)
	}
	if r, _ := u.api("baca", "GET", "/api/v1/fm/isi?jalur="+q("aplikasi/kasir/src/index.ts"), nil); r.StatusCode != 403 {
		t.Errorf("token baca boleh membaca isi berkas: %d", r.StatusCode)
	}
	if r, _ := u.api("kelola", "GET", "/api/v1/fm/isi?jalur="+q("aplikasi/kasir/data/besar.bin"), nil); r.StatusCode != 415 {
		t.Errorf("berkas biner dibuka sebagai teks: %d", r.StatusCode)
	}
	if r, _ := u.api("kelola", "DELETE", "/api/v1/fm", map[string]any{"jalur": "aplikasi/kasir/data"}); r.StatusCode != 403 {
		t.Errorf("token kelola boleh menghapus: %d", r.StatusCode)
	}
	if r, isi := u.api("penuh", "DELETE", "/api/v1/fm", map[string]any{"jalur": "aplikasi/kasir/data"}); r.StatusCode != 200 {
		t.Errorf("hapus: %d %s", r.StatusCode, isi)
	}
	if _, err := os.Stat(filepath.Join(app, "data")); !os.IsNotExist(err) {
		t.Errorf("folder masih ada setelah dihapus: %v", err)
	}
	if _, err := os.Stat(filepath.Join(app, "src", "index.ts")); err != nil {
		t.Errorf("berkas lain ikut hilang: %v", err)
	}
}

func TestArsipFM(t *testing.T) {
	u := buatUji(t)
	app := filepath.Join(u.p.folderApp, "kasir")
	for _, d := range []string{filepath.Join(app, "data", "dalam"), filepath.Join(app, folderKerja)} {
		if err := os.MkdirAll(d, 0o775); err != nil {
			t.Fatal(err)
		}
	}
	for n, isi := range map[string]string{"data/a.txt": "satu", "data/dalam/b.txt": "dua", "c.txt": "tiga"} {
		if err := os.WriteFile(filepath.Join(app, filepath.FromSlash(n)), []byte(isi), 0o664); err != nil {
			t.Fatal(err)
		}
	}
	if x := u.selesai("POST", "/api/v1/plugin/azzrfilemanager", nil); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	kompres := func(jalur []string, ke string) (int, string) {
		r, isi := u.web("POST", "/api/v1/fm/kompres", map[string]any{"jalur": jalur, "ke": ke})
		return r.StatusCode, isi
	}
	if k, isi := kompres([]string{"aplikasi/kasir/data", "aplikasi/kasir/c.txt"}, "aplikasi/kasir/semua.zip"); k != 200 || !strings.Contains(isi, "5 butir") {
		t.Fatalf("kompres: %d %s", k, isi)
	}
	for nama, x := range map[string]struct {
		jalur []string
		ke    string
		kode  int
	}{
		"arsip sudah ada":    {[]string{"aplikasi/kasir/c.txt"}, "aplikasi/kasir/semua.zip", 409},
		"bukan zip":          {[]string{"aplikasi/kasir/c.txt"}, "aplikasi/kasir/semua.tar", 400},
		"beda folder":        {[]string{"aplikasi/kasir/c.txt", "aplikasi/kasir/data/a.txt"}, "aplikasi/kasir/x.zip", 400},
		"sumber tidak ada":   {[]string{"aplikasi/kasir/hilang"}, "aplikasi/kasir/x.zip", 404},
		"folder kerja":       {[]string{"aplikasi/kasir/" + folderKerja}, "aplikasi/kasir/x.zip", 400},
		"folder aplikasi":    {[]string{"aplikasi/kasir"}, "aplikasi/kasir/x.zip", 400},
		"keluar dari akar":   {[]string{"aplikasi/kasir/../../etc"}, "aplikasi/kasir/x.zip", 400},
		"tanpa yang dipilih": {[]string{}, "aplikasi/kasir/x.zip", 400},
	} {
		if k, isi := kompres(x.jalur, x.ke); k != x.kode {
			t.Errorf("%s: %d %s", nama, k, isi)
		}
	}
	if l, _ := filepath.Glob(filepath.Join(app, ".fm-*")); len(l) > 0 {
		t.Errorf("berkas sementara tertinggal: %v", l)
	}

	ekstrak := func(jalur, ke string) (int, string) {
		r, isi := u.web("POST", "/api/v1/fm/ekstrak", map[string]any{"jalur": jalur, "ke": ke})
		return r.StatusCode, isi
	}
	if k, isi := ekstrak("aplikasi/kasir/semua.zip", "aplikasi/kasir/hasil"); k != 200 || !strings.Contains(isi, "5 butir") {
		t.Fatalf("ekstrak: %d %s", k, isi)
	}
	for n, mau := range map[string]string{"hasil/data/a.txt": "satu", "hasil/data/dalam/b.txt": "dua", "hasil/c.txt": "tiga"} {
		if b, err := os.ReadFile(filepath.Join(app, filepath.FromSlash(n))); err != nil || string(b) != mau {
			t.Errorf("%s: %q %v", n, b, err)
		}
	}
	// Arsip nakal: nama yang keluar dari folder ditolak, isi untuk folder kerja panel dilewati.
	nakal := func(nama string, isi map[string]string) {
		f, err := os.Create(filepath.Join(app, nama))
		if err != nil {
			t.Fatal(err)
		}
		z := zip.NewWriter(f)
		for n, s := range isi {
			w, _ := z.Create(n)
			_, _ = w.Write([]byte(s))
		}
		if err := errors.Join(z.Close(), f.Close()); err != nil {
			t.Fatal(err)
		}
	}
	nakal("keluar.zip", map[string]string{"../../luar.txt": "x"})
	if k, isi := ekstrak("aplikasi/kasir/keluar.zip", "aplikasi/kasir/hasil"); k != 400 {
		t.Errorf("nama keluar folder diterima: %d %s", k, isi)
	}
	if _, err := os.Stat(filepath.Join(u.p.folderApp, "luar.txt")); err == nil {
		t.Error("arsip menulis ke luar folder aplikasi")
	}
	nakal("kerja.zip", map[string]string{folderKerja + "/jahat.txt": "x", "baik.txt": "y"})
	if k, isi := ekstrak("aplikasi/kasir/kerja.zip", "aplikasi/kasir"); k != 200 || !strings.Contains(isi, "1 butir") {
		t.Errorf("ekstrak ke folder aplikasi: %d %s", k, isi)
	}
	if _, err := os.Stat(filepath.Join(app, folderKerja, "jahat.txt")); err == nil {
		t.Error("arsip mengisi folder kerja panel")
	}
	if k, _ := ekstrak("aplikasi/kasir/c.txt", "aplikasi/kasir/hasil"); k != 415 {
		t.Errorf("berkas bukan zip diekstrak: %d", k)
	}
}

func TestSistemFM(t *testing.T) {
	u := buatUji(t)
	stb := t.TempDir()
	for nama, isi := range map[string]string{"etc/hostname": "azzura\n", "etc/shadow": "root:rahasia", "etc/ssh/kunci": "rahasia", "proc/1/environ": "rahasia", "usr/lib/a.so": "\x00\x01"} {
		if err := errorPertama(os.MkdirAll(filepath.Join(stb, filepath.Dir(nama)), 0o755), os.WriteFile(filepath.Join(stb, nama), []byte(isi), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	q := url.QueryEscape
	if x := u.selesai("POST", "/api/v1/plugin/azzrfilemanager", nil); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	// Tanpa folder sistem (mode demo), akarnya tidak ada.
	if _, isi := u.web("GET", "/api/v1/fm", nil); strings.Contains(isi, `"nama":"sistem"`) {
		t.Errorf("akar sistem muncul padahal tidak diatur: %s", isi)
	}
	if r, _ := u.web("GET", "/api/v1/fm?jalur=sistem", nil); r.StatusCode != 400 {
		t.Errorf("sistem tanpa folder: %d", r.StatusCode)
	}
	u.p.folderSistem = stb
	if _, isi := u.web("GET", "/api/v1/fm", nil); !strings.Contains(isi, `"nama":"sistem"`) {
		t.Errorf("daftar akar: %s", isi)
	}
	// Bagian yang ditutup tidak tampil di daftar dan tidak bisa dibuka.
	_, isi := u.web("GET", "/api/v1/fm?jalur=sistem", nil)
	if !strings.Contains(isi, `"nama":"etc"`) || !strings.Contains(isi, `"nama":"usr"`) || strings.Contains(isi, `"nama":"proc"`) {
		t.Errorf("isi akar sistem: %s", isi)
	}
	_, isi = u.web("GET", "/api/v1/fm?jalur="+q("sistem/etc"), nil)
	if !strings.Contains(isi, `"nama":"hostname"`) || strings.Contains(isi, "shadow") || strings.Contains(isi, `"nama":"ssh"`) {
		t.Errorf("isi sistem/etc: %s", isi)
	}
	if _, isi := u.web("GET", "/api/v1/fm/isi?jalur="+q("sistem/etc/hostname"), nil); urai(t, isi)["isi"] != "azzura\n" {
		t.Errorf("baca: %s", isi)
	}
	if r, isi := u.web("GET", "/api/v1/fm/unduh?jalur="+q("sistem/usr/lib/a.so"), nil); r.StatusCode != 200 || isi != "\x00\x01" {
		t.Errorf("unduh: %d %q", r.StatusCode, isi)
	}
	for _, jalur := range []string{"sistem/etc/shadow", "sistem/etc/ssh/kunci", "sistem/proc/1/environ", "sistem/etc/ssh"} {
		for _, alamat := range []string{"/api/v1/fm/isi?jalur=", "/api/v1/fm/unduh?jalur=", "/api/v1/fm?jalur="} {
			if r, isi := u.web("GET", alamat+q(jalur), nil); r.StatusCode != 403 || strings.Contains(isi, "rahasia") {
				t.Errorf("%s%s: %d %s", alamat, jalur, r.StatusCode, isi)
			}
		}
	}
	// Akar sistem tidak bisa diubah lewat jalan mana pun.
	for _, x := range []struct {
		metode, jalur string
		isi           map[string]any
	}{
		{"PUT", "/api/v1/fm/isi", map[string]any{"jalur": "sistem/etc/hostname", "isi": "lain"}},
		{"POST", "/api/v1/fm/folder", map[string]any{"jalur": "sistem/etc/baru"}},
		{"POST", "/api/v1/fm/pindah", map[string]any{"dari": "sistem/etc/hostname", "ke": "sistem/etc/nama"}},
		{"POST", "/api/v1/fm/salin", map[string]any{"dari": "sistem/etc/hostname", "ke": "sistem/etc/nama"}},
		{"DELETE", "/api/v1/fm", map[string]any{"jalur": "sistem/etc/hostname"}},
		{"POST", "/api/v1/fm/kompres", map[string]any{"jalur": []string{"sistem/etc/hostname"}, "ke": "sistem/etc/a.zip"}},
		{"POST", "/api/v1/fm/ekstrak", map[string]any{"jalur": "sistem/etc/hostname", "ke": "sistem/etc/x"}},
		{"POST", "/api/v1/fm/unggah?jalur=" + q("sistem/etc/baru.txt"), nil},
	} {
		if r, isi := u.web(x.metode, x.jalur, x.isi); r.StatusCode != 403 {
			t.Errorf("%s %s %v: %d %s", x.metode, x.jalur, x.isi, r.StatusCode, isi)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(stb, "etc/hostname")); string(b) != "azzura\n" {
		t.Errorf("berkas sistem berubah: %q", b)
	}
	// Folder data panel (sandi, token) ikut ditutup.
	u.p.folderSistem = filepath.Dir(u.p.folder)
	if nama := filepath.Base(u.p.folder); !u.p.tertutupFM(nama) || !u.p.tertutupFM(nama+"/simpan.json") || u.p.tertutupFM(nama+"-lain") {
		t.Error("folder data panel tidak ditutup dengan benar")
	}
}
