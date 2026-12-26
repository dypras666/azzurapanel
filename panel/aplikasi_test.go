package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func zipUji(isi map[string]string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, s := range isi {
		w, _ := z.Create(n)
		_, _ = w.Write([]byte(s))
	}
	_ = z.Close()
	return b.Bytes()
}

func (u *uji) selesai(metode, jalur string, isi any) *Tugas {
	u.Helper()
	r, b := u.web(metode, jalur, isi)
	if r.StatusCode != 202 {
		u.Fatalf("%s %s: %d %s", metode, jalur, r.StatusCode, b)
	}
	return u.tungguTugas(b)
}

// elfUji membuat kepala berkas ELF 64 bit untuk nomor prosesor tertentu, cukup untuk dikenali cekELF.
func elfUji(mesin uint16) string {
	k := make([]byte, 64)
	copy(k, "\x7fELF\x02\x01\x01")
	k[16], k[18], k[19] = 2, byte(mesin), byte(mesin>>8)
	return string(k)
}

func TestProgramBiner(t *testing.T) {
	t.Parallel()
	ini, lain := elfUji(mesinELF[runtime.GOARCH]), elfUji(mesinELF[runtime.GOARCH]+1)
	berkas := func(isi string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(isi), Mode: 0o644} }
	for _, x := range []struct {
		isi             fstest.MapFS
		jalankan, hasil string
		galat           string
	}{
		{fstest.MapFS{"server": berkas(ini), "publik/index.html": berkas("<p>"), "soal.json": berkas("{}")}, "", "server", ""},
		{fstest.MapFS{"bin/server": berkas(ini), "catatan.txt": berkas("x")}, "bin/server", "bin/server", ""},
		{fstest.MapFS{"bin/server": berkas(ini)}, "", "", "tidak ketemu program"},
		{fstest.MapFS{"a": berkas(ini), "b": berkas(ini)}, "", "", "ada 2 program"},
		{fstest.MapFS{"a": berkas(ini), "b": berkas(ini)}, "b", "b", ""},
		{fstest.MapFS{"server": berkas(lain)}, "", "", "tidak ketemu program"},
		{fstest.MapFS{"server": berkas(lain)}, "server", "", "prosesor lain"},
		{fstest.MapFS{"mulai.sh": berkas("#!/bin/sh\nexec ./server\n")}, "mulai.sh", "", "bukan program Linux"},
		{fstest.MapFS{"server": berkas(ini)}, "tidak-ada", "", "tidak ada di folder"},
		{fstest.MapFS{"server": berkas(ini)}, "../server", "", "bukan nama berkas"},
		{fstest.MapFS{"asli": berkas(ini), "tautan": &fstest.MapFile{Data: []byte("asli"), Mode: fs.ModeSymlink | 0o777}}, "tautan", "", "tidak ada di folder"},
		{fstest.MapFS{"asli": berkas(ini), "tautan": &fstest.MapFile{Data: []byte("asli"), Mode: fs.ModeSymlink | 0o777}}, "", "asli", ""},
	} {
		hasil, err := programBiner(x.isi, x.jalankan)
		if x.galat == "" && (err != nil || hasil != x.hasil) {
			t.Errorf("%q: dapat %q %v, harusnya %q", x.jalankan, hasil, err, x.hasil)
		}
		if x.galat != "" && (err == nil || !strings.Contains(err.Error(), x.galat)) {
			t.Errorf("%q: galat %v, harusnya memuat %q", x.jalankan, err, x.galat)
		}
	}
}

// TestAplikasiBiner: program jadi dibuat kosong, diunggah sebagai arsip, lalu jalan tanpa Bun.
func TestAplikasiBiner(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	if r, isi := u.web("POST", "/api/v1/aplikasi", map[string]any{"nama": "ujian", "jenis": "biner", "sumber": "web"}); r.StatusCode != 400 || !strings.Contains(isi, "aplikasi Bun") {
		t.Errorf("contoh Bun dengan jenis biner harus ditolak: %d %s", r.StatusCode, isi)
	}
	if r, isi := u.web("POST", "/api/v1/aplikasi", map[string]any{"nama": "ujian", "jenis": "rust", "sumber": "kosong"}); r.StatusCode != 400 {
		t.Errorf("jenis sembarang harus ditolak: %d %s", r.StatusCode, isi)
	}
	if r, isi := u.web("POST", "/api/v1/aplikasi", map[string]any{"nama": "ujian", "jenis": "biner", "sumber": "kosong", "kompilasi": true, "bun": "1.4.5"}); r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, isi)
	}
	s, err := u.p.spekApp("ujian")
	if err != nil || s.Jenis != appBiner || s.Bun != "" || s.Kompilasi || s.Port == 0 {
		t.Fatalf("%v %+v", err, s)
	}
	alamat := "/api/v1/aplikasi/ujian"
	kirim := func(isi map[string]string) *Tugas {
		r, b := u.web("POST", alamat+"/unggah", zipUji(isi), func(r *http.Request) { r.Header.Set("Content-Type", "application/octet-stream") })
		if r.StatusCode != 202 {
			t.Fatalf("unggah: %d %s", r.StatusCode, b)
		}
		return u.tungguTugas(b)
	}
	if x := kirim(map[string]string{"publik/index.html": "<p>ujian</p>"}); x.Keadaan != "gagal" || !strings.Contains(x.Galat, "tidak ketemu program") {
		t.Errorf("arsip tanpa program: %+v", x)
	}
	if r, _ := u.web("POST", alamat+"/aksi", map[string]any{"aksi": "mulai"}); r.StatusCode != 409 {
		t.Errorf("program yang belum terpasang tidak bisa dinyalakan: %d", r.StatusCode)
	}
	if x := kirim(map[string]string{"paket/cbt-rust": elfUji(mesinELF[runtime.GOARCH]), "paket/soal.json": "{}"}); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	l, _ := u.p.daftarApp(contextUji)
	var a *Aplikasi
	for i := range l {
		if l[i].Nama == "ujian" {
			a = &l[i]
		}
	}
	if a == nil || a.Keadaan != "jalan" || a.Hasil == nil || a.Hasil.Jenis != appBiner || a.Hasil.Berkas != "cbt-rust" || a.Hasil.Bun != "" {
		t.Fatalf("%+v", a)
	}
	// Aplikasi biner tidak menahan versi Bun mana pun.
	for _, b := range u.p.bunTerpasang() {
		for _, n := range b.Dipakai {
			if n == "ujian" {
				t.Errorf("Bun %s tercatat dipakai aplikasi biner", b.Versi)
			}
		}
	}
	// Diubah menjadi aplikasi Bun: versi Bun diisi lagi, dan pemasangan ulang gagal karena tidak ada kode JavaScript.
	if x := u.selesai("PUT", alamat, map[string]any{"jenis": "bun"}); x.Keadaan != "gagal" || !strings.Contains(x.Galat, "tidak ketemu berkas") {
		t.Errorf("%+v", x)
	}
	if s, _ := u.p.spekApp("ujian"); s.Jenis != "" || s.Bun == "" {
		t.Errorf("%+v", s)
	}
}

// TestContohAplikasi memastikan setiap contoh yang ditanam memang bisa dipilih lewat API, bukan hanya terdaftar.
func TestContohAplikasi(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	for contoh := range contohAplikasi {
		nama := "coba-" + contoh
		if x := u.selesai("POST", "/api/v1/aplikasi", map[string]any{"nama": nama, "sumber": contoh}); x.Keadaan != "selesai" {
			t.Errorf("%s: %+v", contoh, x)
			continue
		}
		b, err := os.ReadFile(filepath.Join(u.p.folderApp, nama, "package.json"))
		if err != nil || !strings.Contains(string(b), nama) || strings.Contains(string(b), "NAMA_APLIKASI") {
			t.Errorf("%s: package.json belum memakai nama aplikasi: %v %s", contoh, err, b)
		}
		if _, err := os.Stat(filepath.Join(u.p.folderApp, nama, "index.ts")); err != nil {
			t.Errorf("%s: %v", contoh, err)
		}
	}
}

func TestAlurAplikasi(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	if x := u.selesai("POST", "/api/v1/aplikasi", map[string]any{"nama": "toko-api", "sumber": "api-mariadb", "env": map[string]any{"KUNCI_API": "rahasia-sekali", "MODE": "uji", "PORT": "99"}}); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	s, err := u.p.spekApp("toko-api")
	if err != nil || s.Port != 3000 || s.Bun != "1.5.0" || s.MemoriMB != 256 || !s.Otomatis || s.Env["PORT"] != "" || s.Env["DB_URL"] != "" || !strings.HasPrefix(s.Env["DATABASE_URL"], "mysql://toko_api:") || !strings.HasSuffix(s.Env["DATABASE_URL"], "@127.0.0.1:3306/toko_api") {
		t.Fatalf("%v %+v", err, s)
	}
	sandi := strings.Split(strings.Split(s.Env["DATABASE_URL"], ":")[2], "@")[0]
	if _, err := u.p.adaDB(contextUji, serverUtama, "toko_api"); err != nil {
		t.Error(err)
	}
	// Kedua kali: nama yang sama ditolak, dan port berikutnya dipilihkan.
	if r, _ := u.web("POST", "/api/v1/aplikasi", map[string]any{"nama": "toko-api"}); r.StatusCode != 409 {
		t.Errorf("nama kembar: %d", r.StatusCode)
	}
	u.selesai("POST", "/api/v1/aplikasi", map[string]any{"nama": "situs", "sumber": "web"})
	if s, _ := u.p.spekApp("situs"); s.Port != 3002 { // 3001 sudah dipakai container contoh
		t.Errorf("port berikutnya: %d", s.Port)
	}
	for _, port := range []int{3000, 3306, 8088, 22, 80, 3001, 3002} {
		if r, isi := u.web("POST", "/api/v1/aplikasi", map[string]any{"nama": "bentrok", "port": port}); r.StatusCode != 409 && r.StatusCode != 400 {
			t.Errorf("port %d lolos: %d %s", port, r.StatusCode, isi)
		}
	}
	if r, _ := u.web("POST", "/api/v1/container", map[string]any{"nama": "x", "image": "nginx", "port": []string{"3000:80"}}); r.StatusCode != 409 {
		t.Errorf("port aplikasi dipakai container: %d", r.StatusCode)
	}
	// Rahasia tidak pernah keluar lewat API, riwayat, maupun daftar tugas.
	_, lihat := u.api("baca", "GET", "/api/v1/aplikasi/toko-api", nil)
	_, daftar := u.api("baca", "GET", "/api/v1/aplikasi", nil)
	time.Sleep(100 * time.Millisecond)
	_, riwayat := u.web("GET", "/api/v1/riwayat", nil)
	_, tugas := u.web("GET", "/api/v1/tugas", nil)
	for n, x := range map[string]string{"lihat": lihat, "daftar": daftar, "riwayat": riwayat, "tugas": tugas} {
		if strings.Contains(x, sandi) || strings.Contains(x, "rahasia-sekali") {
			t.Errorf("%s membocorkan rahasia: %s", n, x)
		}
	}
	env := urai(t, lihat)["env"].(map[string]any)
	if env["MODE"] != "uji" || env["KUNCI_API"] != tersamar || env["DATABASE_URL"] != "mysql://toko_api:"+tersamar+"@127.0.0.1:3306/toko_api" {
		t.Errorf("%v", env)
	}
	// Mengirim kembali nilai yang disamarkan tidak mengubah aslinya.
	env["MODE"] = "ramai"
	u.selesai("PUT", "/api/v1/aplikasi/toko-api", map[string]any{"env": env, "memori_mb": 128})
	s, _ = u.p.spekApp("toko-api")
	if s.Env["KUNCI_API"] != "rahasia-sekali" || !strings.Contains(s.Env["DATABASE_URL"], sandi) || s.Env["MODE"] != "ramai" || s.MemoriMB != 128 || s.Port != 3000 {
		t.Errorf("%+v", s)
	}
	env["DATABASE_URL"] = "mysql://lain:" + tersamar + "@10.0.0.1/x"
	if r, _ := u.web("PUT", "/api/v1/aplikasi/toko-api", map[string]any{"env": env}); r.StatusCode != 400 {
		t.Errorf("alamat setengah disamarkan harus ditolak: %d", r.StatusCode)
	}
	// Dihentikan, lalu dihapus. Foldernya tetap ada.
	if r, isi := u.web("POST", "/api/v1/aplikasi/situs/aksi", map[string]any{"aksi": "henti"}); r.StatusCode != 200 {
		t.Errorf("%d %s", r.StatusCode, isi)
	}
	if l, _ := u.p.daftarApp(contextUji); len(l) != 2 || l[0].Keadaan != "berhenti" || l[1].Keadaan != "jalan" || l[1].Hasil == nil {
		t.Errorf("%+v", l)
	}
	if r, _ := u.api("kelola", "DELETE", "/api/v1/aplikasi/situs", nil); r.StatusCode != 403 {
		t.Errorf("hapus dengan izin kelola: %d", r.StatusCode)
	}
	if r, _ := u.web("DELETE", "/api/v1/aplikasi/situs", nil); r.StatusCode != 200 {
		t.Error("hapus gagal")
	}
	if _, err := os.Stat(filepath.Join(u.p.folderApp, "situs", "index.ts")); err != nil {
		t.Error("folder harus tetap ada")
	}
	if r, _ := u.web("POST", "/api/v1/aplikasi", map[string]any{"nama": "situs", "sumber": "web"}); r.StatusCode != 409 {
		t.Errorf("contoh tidak boleh menimpa folder yang ada isinya: %d", r.StatusCode)
	}
	if x := u.selesai("POST", "/api/v1/aplikasi", map[string]any{"nama": "situs", "sumber": "kosong"}); x.Keadaan != "selesai" {
		t.Errorf("isi folder lama harus bisa dipakai lagi: %+v", x)
	}
	if r, _ := u.web("DELETE", "/api/v1/aplikasi/situs", map[string]any{"hapus_berkas": true}); r.StatusCode != 200 {
		t.Error("hapus beserta folder gagal")
	}
	if _, err := os.Stat(filepath.Join(u.p.folderApp, "situs")); !os.IsNotExist(err) {
		t.Error("folder harus ikut terhapus")
	}
}

func TestBerkasAplikasi(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	alamat := "/api/v1/aplikasi/web-ku"
	r, isi := u.web("POST", "/api/v1/aplikasi", map[string]any{"nama": "web-ku", "sumber": "kosong"})
	if r.StatusCode != 200 || !strings.Contains(isi, "Isi kodenya") {
		t.Fatalf("%d %s", r.StatusCode, isi)
	}
	if r, _ := u.web("POST", alamat+"/aksi", map[string]any{"aksi": "mulai"}); r.StatusCode != 409 {
		t.Errorf("aplikasi tanpa kode tidak bisa dinyalakan: %d", r.StatusCode)
	}
	if x := u.selesai("POST", alamat+"/pasang", nil); x.Keadaan != "gagal" || !strings.Contains(x.Galat, "tidak ketemu berkas") {
		t.Errorf("%+v", x)
	}
	if r, isi := u.web("PUT", alamat+"/berkas/isi", map[string]any{"jalur": "src/index.ts", "isi": "// baris satu\n\tconsole.log('é');\r\n"}); r.StatusCode != 200 {
		t.Fatalf("tulis: %d %s", r.StatusCode, isi)
	}
	if x := u.selesai("POST", alamat+"/pasang", nil); x.Keadaan != "selesai" {
		t.Errorf("%+v", x)
	}
	r, isi = u.web("GET", alamat+"/berkas/isi?jalur=src/index.ts", nil)
	if r.StatusCode != 200 || urai(t, isi)["isi"] != "// baris satu\n\tconsole.log('é');\r\n" {
		t.Errorf("baca: %d %s", r.StatusCode, isi)
	}
	for _, j := range []string{"../panel.json", "/etc/passwd", "..", ".", "", "a/../../b", ".azzura/hasil.json", "node_modules/x/index.js", `..\..\panel.json`, ".git/config"} {
		if r, isi := u.web("PUT", alamat+"/berkas/isi", map[string]any{"jalur": j, "isi": "x"}); r.StatusCode != 400 {
			t.Errorf("tulis %q lolos: %d %s", j, r.StatusCode, isi)
		}
	}
	if r, _ := u.api("baca", "GET", alamat+"/berkas/isi?jalur=src/index.ts", nil); r.StatusCode != 403 {
		t.Errorf("token baca membuka isi berkas: %d", r.StatusCode)
	}
	if r, _ := u.web("PUT", alamat+"/berkas/isi", map[string]any{"jalur": "besar.txt", "isi": strings.Repeat("a", maksIsiBerkas+1)}); r.StatusCode != 413 {
		t.Errorf("berkas besar: %d", r.StatusCode)
	}
	_ = os.WriteFile(filepath.Join(u.p.folderApp, "web-ku", "gambar.png"), []byte{0x89, 'P', 0, 1}, 0o644)
	if r, _ := u.web("GET", alamat+"/berkas/isi?jalur=gambar.png", nil); r.StatusCode != 415 {
		t.Errorf("berkas biner: %d", r.StatusCode)
	}
	// Folder vendor hanya disembunyikan kalau buatan Composer, dan nama berkas sesi memuat isi cookie pengunjungnya.
	ku := filepath.Join(u.p.folderApp, "web-ku")
	tulisUji(t, ku, map[string]string{"vendor/pustaka.js": "x", "writable/session/ci_sessionrahasia": "x"})
	if _, isi := u.api("baca", "GET", alamat+"/berkas", nil); !strings.Contains(isi, `"vendor/pustaka.js"`) || strings.Contains(isi, "rahasia") {
		t.Errorf("daftar berkas: %s", isi)
	}
	tulisUji(t, ku, map[string]string{berkasMuat: "x"})
	if _, isi := u.api("baca", "GET", alamat+"/berkas", nil); strings.Contains(isi, "vendor") {
		t.Errorf("pustaka Composer ikut didaftar: %s", isi)
	}
	// Tautan buatan aplikasi tidak boleh membawa panel keluar dari foldernya.
	luar := filepath.Join(t.TempDir(), "rahasia.txt")
	_ = os.WriteFile(luar, []byte("jangan dibaca"), 0o644)
	if err := os.Symlink(luar, filepath.Join(u.p.folderApp, "web-ku", "tautan.txt")); err == nil {
		if r, isi := u.web("GET", alamat+"/berkas/isi?jalur=tautan.txt", nil); r.StatusCode == 200 {
			t.Errorf("tautan ke luar terbaca: %s", isi)
		}
		if r, _ := u.web("PUT", alamat+"/berkas/isi", map[string]any{"jalur": "tautan.txt", "isi": "ditimpa"}); r.StatusCode != 200 {
			t.Errorf("menulis di nama tautan harus mengganti tautannya: %d", r.StatusCode)
		}
		if b, _ := os.ReadFile(luar); string(b) != "jangan dibaca" {
			t.Error("berkas di luar folder ikut tertimpa")
		}
		_ = os.Symlink(filepath.Dir(luar), filepath.Join(u.p.folderApp, "web-ku", "folder-luar"))
		if r, _ := u.web("PUT", alamat+"/berkas/isi", map[string]any{"jalur": "folder-luar/baru.txt", "isi": "x"}); r.StatusCode == 200 {
			t.Error("menulis lewat tautan folder lolos")
		}
	}
	// Unggah arsip dari PC, seluruhnya dalam satu folder pembungkus.
	kirim := func(isi []byte) (*http.Response, string) {
		return u.web("POST", alamat+"/unggah", isi, func(r *http.Request) { r.Header.Set("Content-Type", "application/octet-stream") })
	}
	r, isi = kirim(zipUji(map[string]string{"proyek/package.json": `{"scripts":{"start":"bun run server.ts"}}`, "proyek/server.ts": "// baru", "proyek/lib/a.ts": "// a"}))
	if x := u.tungguTugas(isi); r.StatusCode != 202 || x.Keadaan != "selesai" {
		t.Fatalf("%d %+v", r.StatusCode, x)
	}
	l, _, _ := u.p.isiFolderApp("web-ku")
	ada := map[string]bool{}
	for _, b := range l {
		ada[b.Jalur] = true
	}
	if !ada["server.ts"] || !ada["lib/a.ts"] || !ada["src/index.ts"] || ada["proyek/server.ts"] || ada[".azzura/hasil.json"] {
		t.Errorf("%v", ada)
	}
	if h := u.p.hasilApp("web-ku"); h.Berkas != "server.ts" || h.Bun != "1.5.0" {
		t.Errorf("%+v", h)
	}
	r, isi = kirim(zipUji(map[string]string{"../../jahat.ts": "x"}))
	if x := u.tungguTugas(isi); r.StatusCode != 202 || x.Keadaan != "gagal" || !strings.Contains(x.Galat, "tidak aman") {
		t.Errorf("arsip jahat: %+v", x)
	}
	if r, _ := kirim(nil); r.StatusCode != 400 {
		t.Errorf("arsip kosong: %d", r.StatusCode)
	}
	if r, _ := u.minta("POST", alamat+"/unggah", []byte("PKxx"), func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+u.token["baca"]) }); r.StatusCode != 403 {
		t.Errorf("unggah dengan token baca: %d", r.StatusCode)
	}
	_, isi = u.web("GET", alamat+"/log?bagian=pasang", nil)
	if !strings.Contains(isi, "tidak aman") {
		t.Errorf("catatan pemasangan: %s", isi)
	}
}

func TestBun(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	_, isi := u.web("GET", "/api/v1/bun", nil)
	if m := urai(t, isi); len(m["terpasang"].([]any)) != 0 || !strings.Contains(isi, `"tersedia":["1.5.0","1.4.5","1.3.14","1.3.10"]`) {
		t.Errorf("versi yang tidak bisa dipakai tidak boleh ditawarkan: %s", isi)
	}
	for _, v := range []string{"1.4.5", "1.5.0"} {
		if x := u.selesai("POST", "/api/v1/bun", map[string]any{"versi": v}); x.Keadaan != "selesai" || !strings.Contains(strings.Join(x.Pesan, "|"), "Menguji") {
			t.Fatalf("%+v", x)
		}
	}
	if x := u.selesai("POST", "/api/v1/bun", map[string]any{"versi": "1.3.10"}); x.Keadaan != "gagal" || !strings.Contains(x.Galat, "prosesor") {
		t.Errorf("%+v", x)
	}
	if x := u.selesai("POST", "/api/v1/bun", map[string]any{"versi": "9.9.9"}); x.Keadaan != "gagal" || !strings.Contains(x.Galat, "tidak ada") {
		t.Errorf("%+v", x)
	}
	if l := u.p.bunTerpasang(); len(l) != 2 || l[0].Versi != "1.5.0" || l[0].Ukuran < 1000 {
		t.Errorf("%+v", l)
	}
	u.selesai("POST", "/api/v1/aplikasi", map[string]any{"nama": "a", "bun": "1.4.5"})
	if r, isi := u.web("DELETE", "/api/v1/bun/1.4.5", nil); r.StatusCode != 409 || !strings.Contains(isi, "masih dipakai a") {
		t.Errorf("%d %s", r.StatusCode, isi)
	}
	if r, _ := u.web("DELETE", "/api/v1/bun/1.5.0", nil); r.StatusCode != 200 {
		t.Error("versi yang tidak dipakai harus bisa dihapus")
	}
	if l, _ := os.ReadDir(u.p.folderBun); len(l) != 1 {
		t.Errorf("sisa unduhan: %v", l)
	}
	for _, v := range []string{"../1.5.0", "1.5", "latest", "1.5.0/../..", ""} {
		if r, _ := u.web("POST", "/api/v1/bun", map[string]any{"versi": v}); r.StatusCode != 400 {
			t.Errorf("versi %q lolos", v)
		}
	}
}

func TestUnduhBunRusak(t *testing.T) {
	t.Parallel()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	_ = w.WriteHeader(&tar.Header{Name: "package/bin/bun", Mode: 0o755, Size: 4, Typeflag: tar.TypeReg})
	_, _ = w.Write([]byte("bun!"))
	_ = w.Close()
	_ = z.Close()
	potong := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(b.Bytes()[:b.Len()-potong]) }))
	defer s.Close()
	if err := unduhBun(contextUji, "1.5.0", s.URL, "sha512-salah", t.TempDir(), func(string) {}); err == nil || !strings.Contains(err.Error(), "sidik jarinya") {
		t.Errorf("%v", err)
	}
	potong = 12
	if err := unduhBun(contextUji, "1.5.0", s.URL, "sha512-salah", t.TempDir(), func(string) {}); err == nil {
		t.Error("unduhan terputus lolos")
	}
}

func TestCaraJalan(t *testing.T) {
	t.Parallel()
	for _, x := range []struct {
		berkas, paket, jalankan string
		mau                     string // berkas argumen, atau !skrip, atau ? untuk galat
	}{
		{"index.ts", "", "", "index.ts"},
		{"src/index.ts server.js", "", "", "server.js"},
		{"server.ts", `{"scripts":{"start":"bun run server.ts --cepat"}}`, "", "server.ts --cepat"},
		{"dist/main.js", `{"scripts":{"start":"node dist/main.js"}}`, "", "dist/main.js"},
		{"index.ts", `{"scripts":{"start":"NODE_ENV=production next start"}}`, "", "!start"},
		{"index.ts", `{"scripts":{"start":"bun index.ts && echo x"}}`, "", "!start"},
		{"index.ts", `{"scripts":{"start":"bun --hot index.ts"}}`, "", "!start"},
		{"index.ts", `{"scripts":{"start":"next start","kerja":"bun index.ts"}}`, "kerja", "index.ts"},
		{"lib/a.mjs", `{"module":"./lib/a.mjs"}`, "", "lib/a.mjs"},
		{"lib/a.mjs", `{"main":"lib/a.mjs"}`, "", "lib/a.mjs"},
		{"README.md", "", "", "?"},
		{"index.ts", "", "lain.ts", "?"},
		{"index.ts", "", "../index.ts", "?"},
		{"index.ts", "", "index.html", "?"},
		{"index.ts", "{rusak", "", "?"},
	} {
		f := fstest.MapFS{}
		for _, b := range strings.Fields(x.berkas) {
			f[b] = &fstest.MapFile{}
		}
		if x.paket != "" {
			f["package.json"] = &fstest.MapFile{Data: []byte(x.paket)}
		}
		b, arg, skrip, err := caraJalan(f, x.jalankan)
		h := strings.TrimSpace(b + " " + strings.Join(arg, " "))
		if skrip != "" {
			h = "!" + skrip
		}
		if err != nil {
			h = "?"
		}
		if h != x.mau {
			t.Errorf("%s | %s | %s = %q (%v), mau %q", x.berkas, x.paket, x.jalankan, h, err, x.mau)
		}
	}
	if bandingVersi("1.4.10", "1.4.9") <= 0 || bandingVersi("1.5.0", "1.5.0") != 0 || bandingVersi("10.11", "11.4") >= 0 || bisaKompilasi("1.4.99") || !bisaKompilasi("1.5.0") {
		t.Error("urutan versi salah")
	}
}

func TestKeadaanAplikasi(t *testing.T) {
	t.Parallel()
	m := buatMesin()
	m.akar = t.TempDir()
	cg := "sys/fs/cgroup/system.slice/uji.service/"
	tulis(t, m.akar, cg+"memory.max", "max\n")
	tulis(t, m.akar, cg+"memory.stat", "inactive_file 1048576\n")
	tulis(t, m.akar, cg+"pids.current", "4\n")
	pakai := "ActiveState=active\nSubState=running\nMemoryCurrent=3145728\nControlGroup=/system.slice/uji.service\n"
	if k := m.urai("pakai", pakai+"IPIngressBytes=[no data]\nIPEgressBytes=[no data]"); k.Memori != 2<<20 || k.PakaiProgram != (PakaiProgram{Proses: 4}) {
		t.Errorf("tanpa pencatatan: %+v", k)
	}
	tulis(t, m.akar, cg+"io.stat", "179:0 rbytes=10 wbytes=20\n")
	if k := m.urai("pakai", pakai+"IPIngressBytes=30\nIPEgressBytes=40"); k.PakaiProgram != (PakaiProgram{0, 4, 10, 20, 30, 40, true, true}) {
		t.Errorf("dengan pencatatan: %+v", k)
	}
	for _, x := range []struct {
		blok string
		mau  KeadaanApp
	}{
		{"ActiveState=active\nSubState=running\nResult=success\nExecMainStatus=0\nMemoryCurrent=24117248\nCPUUsageNSec=1000\nActiveEnterTimestamp=@1766203200", KeadaanApp{Keadaan: "jalan", Memori: 23 << 20, Mulai: time.Unix(1766203200, 0)}},
		{"ActiveState=inactive\nSubState=dead\nResult=success\nExecMainStatus=143\nMemoryCurrent=[not set]\nCPUUsageNSec=[not set]\nActiveEnterTimestamp=", KeadaanApp{Keadaan: "berhenti"}},
		{"ActiveState=activating\nSubState=auto-restart\nResult=exit-code\nExecMainStatus=1\nMemoryCurrent=0", KeadaanApp{Keadaan: "gagal", KodeKeluar: 1}},
		{"ActiveState=failed\nSubState=failed\nResult=oom-kill\nExecMainStatus=9", KeadaanApp{Keadaan: "gagal", KodeKeluar: 9, Kehabisan: true}},
		{"ActiveState=active\nSubState=running\nMemoryCurrent=18446744073709551615\nCPUUsageNSec=18446744073709551615", KeadaanApp{Keadaan: "jalan"}},
	} {
		if k := m.urai("a", x.blok); k != x.mau {
			t.Errorf("%q = %+v, mau %+v", x.blok, k, x.mau)
		}
	}
	// Yang baru dinyalakan lagi oleh systemd belum dianggap pulih.
	baru := fmt.Sprintf("ActiveState=active\nSubState=running\nResult=success\nExecMainStatus=0\nNRestarts=4\nActiveEnterTimestamp=@%d", time.Now().Unix())
	if k := m.urai("b", baru); k.Keadaan != "jalan" {
		t.Errorf("%+v", k)
	}
	m.urai("b", "ActiveState=activating\nSubState=auto-restart\nResult=oom-kill\nExecMainStatus=9\nNRestarts=3")
	if k := m.urai("b", baru); k.Keadaan != "gagal" || !k.Kehabisan || k.Ulang != 4 {
		t.Errorf("%+v", k)
	}
	if k := m.urai("b", strings.Replace(baru, fmt.Sprint(time.Now().Unix()/1000), fmt.Sprint(time.Now().Unix()/1000-1), 1)); k.Keadaan != "jalan" {
		t.Errorf("%+v", k)
	}
	for _, x := range [][3]string{{"API_KEY", "abc", tersamar}, {"TZ", "Asia/Jakarta", "Asia/Jakarta"}, {"DATABASE_URL", "mysql://a:b@c:1/d", "mysql://a:" + tersamar + "@c:1/d"}, {"REDIS", "redis://:rahasia@h:1", "redis://:" + tersamar + "@h:1"}, {"SITUS", "https://contoh.id/a:b", "https://contoh.id/a:b"}, {"PASS", "", ""}} {
		if s := samarkan(x[0], x[1]); s != x[2] {
			t.Errorf("%s=%s jadi %s", x[0], x[1], s)
		}
	}
}

func TestLingkunganAplikasi(t *testing.T) {
	t.Parallel()
	e := strings.Join(envAplikasi(SpekAplikasi{Nama: "a", Bun: "1.5.0", Port: 3005, Env: map[string]string{"NODE_ENV": "development", "A": "b\nc"}}, "/srv/aplikasi/a"), "|")
	for _, x := range []string{"PORT=3005", "NODE_ENV=development", "A=b\nc", "TMPDIR=/srv/aplikasi/a/.azzura/tmp", "PATH=/opt/azzurapanel/bun/1.5.0:"} {
		if !strings.Contains(e, x) {
			t.Errorf("tidak ada %s di %s", x, e)
		}
	}
	if strings.Contains(strings.Join(envAplikasi(SpekAplikasi{}, "/x"), "|"), "PORT=") {
		t.Error("aplikasi tanpa port tidak boleh mendapat PORT")
	}
}

// Dua aplikasi yang dibuat bersamaan tidak boleh mendapat port atau nama yang sama.
func TestPortBersamaan(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	hasil := make(chan int, 8)
	for i := range 8 {
		go func() {
			r, _ := u.web("POST", "/api/v1/aplikasi", map[string]any{"nama": fmt.Sprintf("a%d", i/2), "sumber": "kosong"})
			hasil <- r.StatusCode
		}()
	}
	n := map[int]int{}
	for range 8 {
		n[<-hasil]++
	}
	port := map[int]bool{}
	for _, s := range u.p.semuaSpek() {
		port[s.Port] = true
	}
	if n[200] != 4 || n[409] != 4 || len(port) != 4 {
		t.Errorf("%v %v", n, port)
	}
}
