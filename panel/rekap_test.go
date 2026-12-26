package main

import (
	"encoding/json"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func tamuUji(i int) netip.Addr { return netip.AddrFrom4([4]byte{198, 18, byte(i >> 8), byte(i)}) }

func TestSidik(t *testing.T) {
	t.Parallel()
	for _, n := range []int{0, 1, 10, 100, 1000, 5000, 50000} {
		var s, b sidik
		for i := range n {
			ip := netip.AddrFrom4([4]byte{198, 18 + byte(i>>16), byte(i >> 8), byte(i)})
			s.tambah(ip)
			s.tambah(ip)
			if i%2 == 0 {
				b.tambah(ip)
			}
		}
		var s6 sidik
		for i := range n {
			s6.tambah(kunciTamu(netip.AddrFrom16([16]byte{0x20, 1, 0xd, 0xb8, 0, byte(i >> 16), byte(i >> 8), byte(i), 15: 1})))
		}
		for _, x := range []int{s.jumlah(), s6.jumlah()} {
			if float64(x) < float64(n)*.9 || float64(x) > float64(n)*1.1 {
				t.Errorf("%d ditaksir %d", n, x)
			}
		}
		lama := s.jumlah()
		if s.gabung(b); s.jumlah() != lama {
			t.Errorf("menggabung pengunjung yang sama mengubah jumlahnya: %d jadi %d", lama, s.jumlah())
		}
	}
}

func TestBatasRentang(t *testing.T) {
	t.Parallel()
	for _, x := range [][5]string{
		{"hari", "2026-03-01", "2026-02-28", "2026-03-01", "2026-03-02"},
		{"minggu", "2026-12-27", "2026-12-14", "2026-12-21", "2026-12-28"}, // Minggu masih ikut minggu yang dimulai Senin
		{"minggu", "2026-12-28", "2026-12-21", "2026-12-28", "2027-01-04"},
		{"bulan", "2026-01-31", "2025-12-01", "2026-01-01", "2026-02-01"},
		{"tahun", "2026-12-31", "2025-01-01", "2026-01-01", "2027-01-01"},
	} {
		w, _ := time.Parse(time.DateOnly, x[1])
		a, b, c := batasRentang(x[0], w)
		if a.Format(time.DateOnly) != x[2] || b.Format(time.DateOnly) != x[3] || c.Format(time.DateOnly) != x[4] {
			t.Errorf("%v: %v %v %v", x, a, b, c)
		}
	}
}

func TestRekap(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	kini := time.Date(2026, 12, 30, 23, 10, 0, 0, time.Local)
	buka := func() *pencatatLalin {
		c := &pencatatLalin{jam: func() time.Time { return kini }}
		c.muat(folder)
		return c
	}
	c := buka()
	lihat := func(rentang string) *RekapApp {
		t.Helper()
		x, err := c.rekap("toko", rentang, kini)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	if x := lihat("hari"); x.Sejak != "" || x.Sebelumnya != nil || len(x.Titik) != 24 || x.Total.Permintaan != 0 || x.Galat == nil {
		t.Errorf("%+v", x)
	}
	for i := range 10 {
		c.masuk("toko", tamuUji(i), 200, 10*time.Millisecond, "GET", "/")
	}
	c.masuk("toko", tamuUji(1), 500, 10*time.Millisecond, "POST", "/bayar")
	if err := c.simpan(false); err != nil {
		t.Fatal(err)
	}
	c.masuk("toko", tamuUji(1), 500, 10*time.Millisecond, "POST", "/bayar")
	b, _ := os.ReadFile(filepath.Join(folder, "toko", berkasKini))
	if err := c.simpan(false); err != nil {
		t.Fatal(err)
	}
	if d, _ := os.ReadFile(filepath.Join(folder, "toko", berkasKini)); len(b) == 0 || string(b) != string(d) {
		t.Error("ditulis lagi sebelum waktunya")
	}
	if strings.Contains(string(b), "198.18") {
		t.Error("alamat pengunjung ikut tersimpan")
	}

	// Panel dimulai ulang di jam yang sama: hitungannya diteruskan, pengunjung yang sama tidak dihitung lagi.
	if err := c.simpan(true); err != nil {
		t.Fatal(err)
	}
	c = buka()
	c.masuk("toko", tamuUji(2), 404, 10*time.Millisecond, "GET", "/tidak-ada")
	c.ditolak("toko", 403, "GET", "/.env", aturanBatas)
	x := lihat("hari")
	if j := x.Titik[23]; j.Permintaan != 13 || j.Pengunjung != 10 || j.GalatServer != 2 || j.GalatHalaman != 1 || j.Ditolak != 1 || j.JawabMS == nil || j.Waktu != "2026-12-30T23:00" {
		t.Errorf("%+v", j)
	}
	if len(x.Galat) != 3 || x.Titik[22].JawabMS != nil || x.Sejak != "2026-12-30" {
		t.Errorf("%+v", x)
	}
	for _, g := range x.Galat {
		if g.Jenis == galatServer && (g.Jumlah != 2 || g.Jalur != "/bayar" || g.Metode != "POST") {
			t.Errorf("%+v", g)
		}
	}

	// Lewat tengah malam: hari kemarin masuk arsip walaupun tidak ada permintaan baru.
	kini = kini.Add(time.Hour)
	if err := c.simpan(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(folder, "toko", berkasKini)); err == nil {
		t.Error("catatan kemarin masih dianggap hari ini")
	}
	arsip := filepath.Join(folder, "toko", "2026.jsonl")
	b, _ = os.ReadFile(arsip)
	if strings.Contains(string(b), "tamu_jam") {
		t.Error("catatan per jam ikut diarsipkan")
	}
	// Mati mendadak: barisnya tertulis dua kali, lalu ada yang terpotong.
	if err := os.WriteFile(arsip, append(append(b, b...), b[:len(b)/2]...), 0o600); err != nil {
		t.Fatal(err)
	}
	c.masuk("toko", tamuUji(1), 200, 0, "GET", "/")
	c.masuk("toko", tamuUji(77), 200, 0, "GET", "/")
	kini = kini.Add(24 * time.Hour) // tahun baru
	c.masuk("toko", tamuUji(1), 200, 0, "GET", "/")
	for range 2 { // sebelum dan sesudah tersimpan hasilnya harus sama
		if x := lihat("minggu"); x.Dari != "2026-12-28" || x.Sampai != "2027-01-03" || x.Total.Permintaan != 16 || x.Total.Pengunjung != 11 || x.Titik[2].Permintaan != 13 || x.Titik[3].Pengunjung != 2 || x.Titik[4].Permintaan != 1 || x.Sebelumnya != nil || len(x.Galat) != 3 {
			t.Errorf("%+v", x)
		}
		if x := lihat("tahun"); x.Total.Permintaan != 1 || len(x.Titik) != 12 || x.Sebelumnya == nil || x.Sebelumnya.Permintaan != 15 || x.Sebelumnya.Pengunjung != 11 || x.Sejak != "2026-12-30" || len(x.Galat) != 0 {
			t.Errorf("%+v %+v", x, x.Sebelumnya)
		}
		if x := lihat("bulan"); len(x.Titik) != 31 || x.Titik[0].Permintaan != 1 || x.Sebelumnya.Permintaan != 15 {
			t.Errorf("%+v", x)
		}
		if err := c.simpan(true); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.lupakan("toko"); err != nil {
		t.Fatal(err)
	}
	if x := lihat("tahun"); x.Sejak != "" || x.Sebelumnya != nil {
		t.Errorf("%+v", x)
	}
}

// TestRekapBersamaan: tidak ada permintaan yang hilang atau terhitung dua kali walaupun dicatat, disimpan, dibaca, dan
// berganti hari pada saat yang sama.
func TestRekapBersamaan(t *testing.T) {
	t.Parallel()
	var menit atomic.Int64
	awal := time.Date(2026, 12, 30, 23, 0, 0, 0, time.Local)
	c := &pencatatLalin{jam: func() time.Time { return awal.Add(time.Duration(menit.Load()) * time.Minute) }}
	folder := t.TempDir()
	c.muat(folder)
	const pekerja, tiap = 8, 400
	var kerja, latar sync.WaitGroup
	selesai := make(chan struct{})
	latar.Go(func() {
		for {
			select {
			case <-selesai:
				return
			default:
			}
			if err := c.simpan(true); err != nil {
				t.Error(err)
			}
			if _, err := c.rekap("toko", "tahun", awal); err != nil {
				t.Error(err)
			}
		}
	})
	for i := range pekerja {
		kerja.Go(func() {
			for j := range tiap {
				if j%2 == 0 {
					menit.Add(1) // seluruhnya 1600 menit, jadi melewati tengah malam dan tahun baru
				}
				c.masuk("toko", tamuUji(i), 200+300*(j%2), time.Millisecond, "GET", "/")
				time.Sleep(time.Microsecond)
			}
		})
	}
	kerja.Wait()
	close(selesai)
	latar.Wait()
	if err := c.simpan(true); err != nil {
		t.Fatal(err)
	}
	baru := &pencatatLalin{jam: c.jam}
	baru.muat(folder)
	for _, c := range []*pencatatLalin{c, baru} {
		x, err := c.rekap("toko", "tahun", awal.AddDate(1, 0, 0))
		if err != nil {
			t.Fatal(err)
		}
		if n := x.Total.Permintaan + x.Sebelumnya.Permintaan; n != pekerja*tiap || x.Total.GalatServer+x.Sebelumnya.GalatServer != n/2 || x.Total.Permintaan == 0 || x.Sebelumnya.Pengunjung != pekerja {
			t.Errorf("%d permintaan, mau %d; %d di antaranya di tahun baru; %d pengunjung", n, pekerja*tiap, x.Total.Permintaan, x.Sebelumnya.Pengunjung)
		}
	}
}

// TestRekapPutus: catatan yang tertulis dua kali, sebagian, atau gagal disimpan tidak mengubah jumlahnya.
func TestRekapPutus(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	kini := time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)
	c := &pencatatLalin{jam: func() time.Time { return kini }}
	c.muat(folder)
	arsip, berkas := filepath.Join(folder, "toko", "2026.jsonl"), filepath.Join(folder, "toko", berkasKini)
	catat := func(n int) {
		for range n {
			c.masuk("toko", tamuUji(1), 200, 0, "GET", "/")
		}
	}
	jumlah := func() int {
		t.Helper()
		x, err := c.rekap("toko", "bulan", kini)
		if err != nil {
			t.Fatal(err)
		}
		return x.Total.Permintaan
	}
	// Tersimpan saat baru 2, lalu mati mendadak tepat setelah hari itu diarsipkan dengan lengkap.
	catat(2)
	if err := c.simpan(true); err != nil {
		t.Fatal(err)
	}
	setengah, _ := os.ReadFile(berkas)
	catat(3)
	kini = kini.AddDate(0, 0, 1)
	catat(1)
	if err := c.simpan(true); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(berkas, setengah, 0o600); err != nil {
		t.Fatal(err)
	}
	c = &pencatatLalin{jam: c.jam}
	c.muat(folder)
	for range 2 {
		if n := jumlah(); n != 5 {
			t.Errorf("%d permintaan, mau 5 dari arsip yang lengkap", n)
		}
		if err := c.simpan(true); err != nil {
			t.Fatal(err)
		}
	}
	// Dua hari yang ditulis berulang.
	catat(4)
	kini = kini.AddDate(0, 0, 1)
	if err := c.simpan(true); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(arsip)
	if err := os.WriteFile(arsip, append(b, b...), 0o600); err != nil {
		t.Fatal(err)
	}
	if n := jumlah(); n != 9 {
		t.Errorf("%d permintaan, mau 9", n)
	}
	// Berkas hari ini tidak bisa ditulis: arsipnya cukup sekali, dan catatannya tetap ada di RAM.
	catat(1)
	kini = kini.AddDate(0, 0, 1)
	catat(1)
	if err := os.MkdirAll(filepath.Join(berkas, "isi"), 0o700); err != nil {
		t.Fatal(err)
	}
	lama, _ := os.ReadFile(arsip)
	for range 3 {
		if c.simpan(true) == nil {
			t.Fatal("kegagalan menyimpan tidak dilaporkan")
		}
	}
	baru, _ := os.ReadFile(arsip)
	if n := strings.Count(string(baru), "{\"tgl\"") - strings.Count(string(lama), "{\"tgl\""); n != 1 || jumlah() != 11 {
		t.Errorf("%d baris baru dan %d permintaan, mau 1 dan 11", n, jumlah())
	}
	if err := os.RemoveAll(berkas); err != nil {
		t.Fatal(err)
	}
	if err := c.simpan(true); err != nil || jumlah() != 11 {
		t.Error(err, jumlah())
	}
}

func TestGalatRekapDibatasi(t *testing.T) {
	t.Parallel()
	h := &hariRekap{}
	for i := range 3 {
		h.catatGalat(GalatRekap{Jenis: galatMinta, Status: 404, Metode: "GET", Jalur: "/sering", Akhir: int64(i)})
	}
	h.catatGalat(GalatRekap{Jenis: galatServer, Status: 500, Metode: "GET", Jalur: "/rusak", Akhir: 1})
	for i := range 500 {
		h.catatGalat(GalatRekap{Jenis: galatMinta, Status: 404, Metode: "GET", Jalur: "/" + strings.Repeat("x", i), Akhir: int64(10 + i)})
	}
	if len(h.Galat) != maksGalat+1 {
		t.Fatal(len(h.Galat))
	}
	l := pilihGalat(h.Galat, arsipGalat)
	ada := map[string]bool{}
	for _, g := range l {
		ada[g.Jalur] = true
	}
	if len(l) != arsipGalat+1 || !ada["/sering"] || !ada["/rusak"] {
		t.Errorf("yang sering atau dari jenis lain terbuang: %+v", l)
	}
}

func TestRekapLewatPintu(t *testing.T) {
	t.Parallel()
	x := buatUjiWAF(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) })
	x.kirim("GET", hostToko, "/rusak?token=rahasia", "192.0.2.2")
	x.kirim("GET", hostToko, "/.env", "192.0.2.3")
	l, err := x.p.lalin.rekap("toko", "hari", time.Now())
	if err != nil || l.Total.Permintaan != 1 || l.Total.GalatServer != 1 || l.Total.Ditolak != 1 || len(l.Galat) != 2 {
		t.Fatalf("%v %+v", err, l)
	}
	for _, g := range l.Galat {
		if strings.Contains(g.Jalur, "rahasia") || g.Jenis == galatWAF && (g.Jalur != "/.env" || g.Aturan == "") {
			t.Errorf("%+v", g)
		}
	}
}

func TestRekapLewatAPI(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	const alamat = "/api/v1/aplikasi/situs"
	u.selesai("POST", "/api/v1/aplikasi", map[string]any{"nama": "situs", "sumber": "web"})
	minta := func() (x RekapApp) {
		t.Helper()
		r, isi := u.api("baca", "GET", alamat+"/rekap", nil)
		if err := json.Unmarshal([]byte(isi), &x); r.StatusCode != 200 || err != nil {
			t.Fatalf("%d %v %s", r.StatusCode, err, isi)
		}
		return x
	}
	if x := minta(); x.Rentang != "hari" || len(x.Titik) != 24 || x.Sejak != "" || x.Sebelumnya != nil || x.Galat == nil {
		t.Errorf("belum ada catatan: %+v", x)
	}
	u.p.lalin.masuk("situs", tamuUji(1), 500, time.Millisecond, "GET", "/rusak")
	if err := u.p.lalin.simpan(true); err != nil {
		t.Fatal(err)
	}
	if x := minta(); x.Total.Permintaan != 1 || x.Total.Pengunjung != 1 || len(x.Galat) != 1 || x.Sejak == "" {
		t.Errorf("%+v", x)
	}
	for jalur, mau := range map[string]int{
		alamat + "/rekap?rentang=tahun&tanggal=2024-02-29": 200,
		alamat + "/rekap?rentang=bulan&tanggal=2026-02-30": 400,
		alamat + "/rekap?rentang=bulan&tanggal=0001-01-01": 400,
		alamat + "/rekap?rentang=minggu&tanggal=kemarin":   400,
		alamat + "/rekap?rentang=abad":                     400,
		"/api/v1/aplikasi/tidak-ada/rekap?rentang=bulan":   404,
		"/api/v1/aplikasi/..%2Fsitus/rekap?rentang=bulan":  400,
	} {
		if r, isi := u.api("baca", "GET", jalur, nil); r.StatusCode != mau {
			t.Errorf("%s: %d, mau %d. %s", jalur, r.StatusCode, mau, isi)
		}
	}
	if r, isi := u.web("DELETE", alamat, nil); r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, isi)
	}
	if _, err := os.Stat(filepath.Join(u.p.lalin.folder, "situs")); !os.IsNotExist(err) {
		t.Errorf("rekap harus ikut terhapus: %v", err)
	}
	// Aplikasi baru dengan nama yang sama mulai dari nol.
	u.selesai("POST", "/api/v1/aplikasi", map[string]any{"nama": "situs", "sumber": "kosong"})
	if x := minta(); x.Total.Permintaan != 0 || x.Sejak != "" {
		t.Errorf("catatan lama terbawa: %+v", x)
	}
}

func TestRekapDemo(t *testing.T) {
	t.Parallel()
	c := &pencatatLalin{}
	c.muat(t.TempDir())
	if err := c.isiDemo("api-kasir", time.Now()); err != nil {
		t.Fatal(err)
	}
	x, err := c.rekap("api-kasir", "tahun", time.Now())
	if err != nil || x.Total.Permintaan == 0 || x.Sebelumnya == nil || len(x.Galat) == 0 {
		t.Errorf("%v %+v", err, x)
	}
}

// BenchmarkRekapTahun mengukur rekap setahun yang dibandingkan dengan tahun sebelumnya.
func BenchmarkRekapTahun(b *testing.B) {
	c := &pencatatLalin{}
	c.muat(b.TempDir())
	if err := c.isiDemo("toko", time.Now()); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := c.rekap("toko", "tahun", time.Now()); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkLalinMasuk(b *testing.B) {
	c := &pencatatLalin{}
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		i++
		c.masuk("toko", tamuUji(i&1023), 200, 7*time.Millisecond, "GET", "/")
	}
}
