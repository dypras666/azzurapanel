package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestJalankanPerintah menjalankan perintah sungguhan, jadi hanya bisa di Linux.
func TestJalankanPerintah(t *testing.T) {
	t.Parallel()
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("butuh /bin/sh")
	}
	for _, x := range []struct {
		perintah, galat, keluaran string
		batas                     time.Duration
	}{
		{`echo "halo $NAMA"; printf tanggung`, "", "halo toko\ntanggung\nSelesai dalam 1 detik\n", time.Minute},
		{"cat; echo galat >&2; exit 3", "perintahnya berhenti dengan kode 3", "galat\nGAGAL: perintahnya berhenti dengan kode 3\n", time.Minute}, // masukannya kosong, jadi cat langsung selesai
		{"kill -9 $$", "perintahnya terhenti: signal: killed", "GAGAL: perintahnya terhenti: signal: killed\n", time.Minute},
		{"echo mulai; sleep 20; echo selesai", "dihentikan karena belum selesai dalam 7 menit", "mulai\nGAGAL: dihentikan karena belum selesai dalam 7 menit\n", 200 * time.Millisecond},
		{"sleep 20 & echo ditinggal", "", "ditinggal\nSelesai dalam ", time.Minute},
	} {
		t.Run(x.perintah, func(t *testing.T) {
			t.Parallel()
			f, err := os.Create(filepath.Join(t.TempDir(), "perintah.log"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			mulai := time.Now()
			err = PerintahApp{x.perintah, 7}.jalankan(x.batas, []string{"PATH=/usr/bin:/bin", "NAMA=toko"}, f)
			if (err == nil) != (x.galat == "") || err != nil && err.Error() != x.galat {
				t.Errorf("%v", err)
			}
			if b, _ := os.ReadFile(f.Name()); !strings.HasPrefix(string(b), "$ "+x.perintah+"\n"+x.keluaran) {
				t.Errorf("%s", b)
			}
			if lama := time.Since(mulai); lama > 15*time.Second {
				t.Errorf("baru kembali setelah %s", lama)
			}
		})
	}
}

func TestCatatanPerintah(t *testing.T) {
	t.Parallel()
	f, err := os.Create(filepath.Join(t.TempDir(), "perintah.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c, baris := &catatanPerintah{f: f}, strings.Repeat("x", 1023)+"\n"
	for range 3 * maksKeluaran / len(baris) {
		if n, err := c.Write([]byte(baris)); n != len(baris) || err != nil {
			t.Fatal(n, err)
		}
	}
	tutupCatatan(f, "satu")
	_, _ = c.Write([]byte("tanggung"))
	tutupCatatan(f, "akhir")
	b, _ := os.ReadFile(f.Name())
	if len(b) > maksKeluaran || !strings.HasPrefix(string(b), "[bagian awal") || !strings.HasSuffix(string(b), "x\nsatu\ntanggung\nakhir\n") {
		t.Errorf("%d byte: %.60q", len(b), b)
	}
}

// mesinTahan menahan perintah sampai dilepas, supaya keadaannya selama berjalan bisa diperiksa.
type mesinTahan struct {
	Mesin
	mulai, lepas chan struct{}
}

func (m mesinTahan) Perintah(ctx context.Context, nama string, mulai func()) error {
	m.mulai <- struct{}{}
	<-m.lepas
	return m.Mesin.Perintah(ctx, nama, mulai)
}

// perintahMacet meniru dua kegagalan sebelum perintahnya sempat berjalan: perintah lama belum selesai, dan peluncur yang gagal mulai.
type perintahMacet struct {
	Mesin
	sibuk bool
}

func (m perintahMacet) Perintah(_ context.Context, _ string, mulai func()) error {
	if m.sibuk {
		return galat(409, "perintah sebelumnya masih berjalan, tunggu sampai selesai")
	}
	mulai()
	return errPerintah
}

func TestPerintahAplikasi(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	const app = "/api/v1/aplikasi/kasir"
	const alamat = app + "/perintah"
	log := func() string {
		t.Helper()
		r, isi := u.api("kelola", "GET", alamat, nil)
		if r.StatusCode != 200 {
			t.Fatalf("%d %s", r.StatusCode, isi)
		}
		return urai(t, isi)["log"].(string)
	}
	jalankan := func(perintah string) *Tugas { return u.selesai("POST", alamat, map[string]any{"perintah": perintah}) }

	u.tolak(404, "POST", alamat, map[string]any{"perintah": "php -v"}, "tidak ada")
	if r, isi := u.web("POST", "/api/v1/aplikasi", map[string]any{"nama": "kasir", "jenis": "php", "sumber": "kosong"}); r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, isi)
	}
	u.tolak(409, "POST", alamat, map[string]any{"perintah": "php -v"}, "PHP 8.3 belum terpasang")
	// Proyek Laravel yang baru dipasang belum bisa dibuka. Panel menyebut perintahnya, sampai perintah itu dijalankan.
	x := u.selesai("PUT", app, map[string]any{"github": "https://github.com/contoh/kasir"})
	if x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	x = u.selesai("POST", app+"/pasang", nil)
	if b, _ := json.Marshal(x.Hasil); x.Keadaan != "selesai" || !strings.Contains(string(b), "bagian Perintah: echo APP_KEY=") {
		t.Errorf("%+v", x)
	}
	saran := func() string {
		t.Helper()
		_, isi := u.api("baca", "GET", app, nil)
		var a Aplikasi
		if err := json.Unmarshal([]byte(isi), &a); err != nil {
			t.Fatal(err)
		}
		return a.Saran
	}
	if s := log(); s != "" {
		t.Errorf("belum ada perintah: %q", s)
	}
	if s := saran(); s != siapLaravel {
		t.Errorf("%q", s)
	}
	if x := jalankan(saran()); x.Keadaan != "selesai" || saran() != "" {
		t.Errorf("%+v %q", x, saran())
	}
	if s := log(); !strings.HasPrefix(s, "$ "+siapLaravel+"\n") || !strings.Contains(s, "DONE") {
		t.Errorf("%s", s)
	}
	x = u.selesai("POST", app+"/pasang", nil)
	if b, _ := json.Marshal(x.Hasil); x.Keadaan != "selesai" || !strings.Contains(string(b), "jalan di port") || !strings.Contains(strings.Join(x.Pesan, "|"), "Pustaka Composer tidak berubah") {
		t.Errorf("%+v", x)
	}

	if x := jalankan("exit 3"); x.Keadaan != "gagal" || x.Galat != "perintahnya berhenti dengan kode 3. Keluarannya ada di bagian Perintah" {
		t.Errorf("%+v", x)
	}
	for _, y := range []map[string]any{{}, {"perintah": ""}, {"perintah": "a\nb"}, {"perintah": strings.Repeat("a", 2001)}, {"perintah": "a", "batas_menit": 0}, {"perintah": "a", "batas_menit": 31}} {
		if r, isi := u.web("POST", alamat, y); r.StatusCode != 400 {
			t.Errorf("%.40v: %d %s", y, r.StatusCode, isi)
		}
	}

	// Isi perintah dan keluarannya bisa memuat rahasia, jadi hanya untuk izin yang boleh menjalankan kode.
	if x := jalankan("php artisan pengguna:buat --kunci=sangat-rahasia"); x.Keadaan != "selesai" || !strings.Contains(log(), "sangat-rahasia") {
		t.Errorf("%+v %s", x, log())
	}
	for _, metode := range []string{"GET", "POST"} {
		var isi any
		if metode == "POST" {
			isi = map[string]any{"perintah": "php -v"}
		}
		if r, b := u.api("baca", metode, alamat, isi); r.StatusCode != 403 {
			t.Errorf("%s dengan izin baca: %d %s", metode, r.StatusCode, b)
		}
	}
	if r, b := u.api("kelola", "POST", alamat, map[string]any{"perintah": "rm -rf storage"}); r.StatusCode != 403 { // izin kelola tidak boleh menghapus
		t.Errorf("perintah dengan izin kelola: %d %s", r.StatusCode, b)
	}
	time.Sleep(100 * time.Millisecond) // riwayat ditulis di latar
	for _, j := range []string{"/api/v1/riwayat", "/api/v1/tugas", app, app + "/log?bagian=pasang", app + "/log"} {
		if r, b := u.api("baca", "GET", j, nil); r.StatusCode != 200 || strings.Contains(b, "sangat-rahasia") {
			t.Errorf("%s: %d %s", j, r.StatusCode, b)
		}
	}
	if l, _ := filepath.Glob(filepath.Join(u.p.folder, "aplikasi", "*.perintah")); len(l) > 0 {
		t.Errorf("titipan perintah tertinggal: %v", l)
	}

	// Selama perintahnya berjalan, aplikasinya tidak bisa diubah, dan batas waktunya sampai ke peluncur.
	asli := u.p.mesin
	m := mesinTahan{asli, make(chan struct{}), make(chan struct{})}
	u.p.mesin = m
	_, isi := u.web("POST", alamat, map[string]any{"perintah": "php artisan migrate", "batas_menit": 25})
	<-m.mulai
	if b, err := os.ReadFile(u.p.titipanPerintah("kasir")); err != nil || string(b) != `{"perintah":"php artisan migrate","batas":25}` {
		t.Errorf("%v %s", err, b)
	}
	u.tolak(409, "POST", alamat, map[string]any{"perintah": "php -v"}, "sedang dikerjakan")
	u.tolak(409, "POST", app+"/pasang", nil, "sedang dikerjakan")
	close(m.lepas)
	if x := u.tungguTugas(isi); x.Keadaan != "selesai" {
		t.Errorf("%+v", x)
	}
	// Catatan perintah yang masih berjalan tidak boleh hilang, dan catatan lama tidak boleh dikira milik perintah yang gagal mulai.
	u.p.mesin = asli
	jalankan("exit 3")
	u.p.mesin = perintahMacet{asli, true}
	if x := jalankan("php -v"); x.Keadaan != "gagal" || !strings.Contains(x.Galat, "masih berjalan") || !strings.HasPrefix(log(), "$ exit 3") {
		t.Errorf("%+v %q", x, log())
	}
	u.p.mesin = perintahMacet{asli, false}
	if x := jalankan("php -v"); x.Keadaan != "gagal" || !strings.HasPrefix(x.Galat, "perintahnya gagal dijalankan") || log() != "" {
		t.Errorf("%+v %q", x, log())
	}
	u.p.mesin = asli
	// Titipan yang tertinggal karena panel mati di tengah perintah hilang saat panelnya menyala lagi.
	titipan := u.p.titipanPerintah("kasir")
	err := os.WriteFile(titipan, []byte("{}"), 0o600)
	if _, galat := buatPanel(u.p.folder, u.p.alat); errorPertama(err, galat) != nil {
		t.Fatal(err, galat)
	}
	if _, err := os.Stat(titipan); err == nil {
		t.Error("titipan perintah tertinggal sesudah panel menyala lagi")
	}

	if x := u.selesai("POST", "/api/v1/aplikasi", map[string]any{"nama": "situs", "sumber": "web"}); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	u.tolak(409, "POST", "/api/v1/aplikasi/situs/perintah", map[string]any{"perintah": "ls"}, "hanya ada untuk aplikasi PHP")
}

// TestCatatanTanpaWarna: artisan menulis kode warna walau keluarannya bukan terminal.
func TestCatatanTanpaWarna(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	if err := errorPertama(u.p.buatFolderApp("kasir"), u.p.tulisBerkasApp("kasir", berkasCatatan, []byte("satu\n\x1b[37;44m INFO \x1b[39;49m Discovering\x1b[K packages.\n\xff tiga\n\n"))); err != nil {
		t.Fatal(err)
	}
	for baris, mau := range map[int]string{1: "\uFFFD tiga", 2: " INFO  Discovering packages.\n\uFFFD tiga", 9: "satu\n INFO  Discovering packages.\n\uFFFD tiga"} {
		if l, err := u.p.catatanApp("kasir", berkasCatatan, baris); err != nil || l != mau {
			t.Errorf("%d baris: %v %q", baris, err, l)
		}
	}
	if l, err := u.p.catatanApp("lain", berkasCatatan, 5); err != nil || l != "" {
		t.Errorf("%v %q", err, l)
	}
	if err := u.p.tulisBerkasApp("kasir", berkasCatatan, []byte("mulai\n"+strings.Repeat("y", maksCatatan)+"\nakhir\n")); err != nil {
		t.Fatal(err)
	}
	if l, err := u.p.catatanApp("kasir", berkasCatatan, 1); err != nil || l != "akhir" {
		t.Errorf("%v %.40q", err, l)
	}
}
