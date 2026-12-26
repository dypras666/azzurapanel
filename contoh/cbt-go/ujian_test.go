package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func bukaUji(t *testing.T, folder string) *Ujian {
	t.Helper()
	n, err := BacaNaskah(soalBawaan)
	if err != nil {
		t.Fatal(err)
	}
	u, err := BukaUjian(folder, n)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func kodeGalat(err error) int {
	var g *Galat
	if errors.As(err, &g) {
		return g.Kode
	}
	return 0
}

func kunciSemua(n *Naskah) (s string) {
	for _, x := range n.Soal {
		s += x.Kunci
	}
	return
}

func TestAlurDanMulaiUlang(t *testing.T) {
	f := t.TempDir()
	u := bukaUji(t, f)
	a, b := strings.Repeat("a", 32), strings.Repeat("b", 32)
	penuh := kunciSemua(u.Naskah)
	setengah := penuh[:20] + strings.Repeat("-", 20)
	for _, id := range []string{a, a} { // diulang karena balasannya hilang
		if _, err := u.Masuk(id, "1", "Budi", "9A"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := u.Masuk(b, "1", "Lain", ""); kodeGalat(err) != 409 {
		t.Fatal("perangkat kedua harus ditolak", err)
	}
	if _, err := u.Masuk(b, "2", "Sari", "9A"); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(u.Simpan(a, setengah), u.Simpan(b, setengah)); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if h, err := u.Kirim(a, penuh); err != nil || h.Nilai != 100 {
			t.Fatal(h, err)
		}
	}
	if err := u.Simpan(a, setengah); kodeGalat(err) != 409 {
		t.Fatal("setelah dikirim tidak boleh berubah", err)
	}
	if err := u.Tutup(); err != nil {
		t.Fatal(err)
	}
	// Ekor yang terpotong karena listrik mati tidak boleh merusak catatan sesudahnya.
	nama, _ := filepath.Glob(filepath.Join(f, "*.jsonl"))
	b0, _ := os.ReadFile(nama[0])
	if err := os.WriteFile(nama[0], append(b0, `{"j":"masuk","n":"3`...), 0o600); err != nil {
		t.Fatal(err)
	}
	u = bukaUji(t, f)
	if k := u.Pantau(""); k.Peserta != 2 || k.Selesai != 1 || k.RataNilai != 100 {
		t.Fatalf("%+v", k)
	}
	if k, err := u.Masuk(b, "2", "Sari", "9A"); err != nil || k.Jawab != setengah {
		t.Fatal(k, err)
	}
	c := strings.Repeat("c", 32)
	if err := u.Lepas("2"); err != nil {
		t.Fatal(err)
	}
	if err := u.Simpan(b, penuh); kodeGalat(err) != 401 {
		t.Fatal("perangkat yang dilepas harus ditolak", err)
	}
	if k, err := u.Masuk(c, "2", "Sari", "9A"); err != nil || k.Jawab != setengah {
		t.Fatal(k, err)
	}
	if err := u.Tutup(); err != nil {
		t.Fatal(err)
	}
	u = bukaUji(t, f)
	defer u.Tutup()
	if !u.Dikenal(c) || u.Dikenal(b) || u.Dikenal("") {
		t.Fatal("perpindahan perangkat harus bertahan")
	}
}

func TestWaktuHabis(t *testing.T) {
	u := bukaUji(t, t.TempDir())
	defer u.Tutup()
	jam := int64(1000)
	u.jam = func() int64 { return jam }
	a, penuh := strings.Repeat("a", 32), kunciSemua(u.Naskah)
	if _, err := u.Masuk(a, "1", "Budi", ""); err != nil {
		t.Fatal(err)
	}
	if err := u.Simpan(a, penuh[:10]+strings.Repeat("-", 30)); err != nil {
		t.Fatal(err)
	}
	jam += int64(u.Naskah.Menit)*60 + kelonggaran + 1
	if err := u.Simpan(a, penuh); kodeGalat(err) != 410 {
		t.Fatal(err)
	}
	if h, err := u.Kirim(a, penuh); err != nil || h.Benar != 10 {
		t.Fatal("yang terlambat dinilai dari simpanan terakhir", h, err)
	}
}

func TestSerempak(t *testing.T) {
	f := t.TempDir()
	u := bukaUji(t, f)
	penuh := kunciSemua(u.Naskah)
	var g sync.WaitGroup
	for i := range 2000 {
		g.Go(func() {
			id := fmt.Sprintf("%032x", i+1)
			_, e1 := u.Masuk(id, fmt.Sprint(i), "Peserta", "")
			e2 := u.Simpan(id, penuh)
			h, e3 := u.Kirim(id, penuh)
			if err := errors.Join(e1, e2, e3); err != nil || h.Nilai != 100 {
				t.Error(i, h, err)
			}
		})
	}
	g.Wait()
	if err := u.Tutup(); err != nil {
		t.Fatal(err)
	}
	u = bukaUji(t, f)
	defer u.Tutup()
	if k := u.Pantau(""); k.Selesai != 2000 || k.RataNilai != 100 || len(k.Daftar) != 100 {
		t.Fatal(k.Selesai, k.RataNilai)
	}
}

func TestHTTP(t *testing.T) {
	t.Setenv("SANDI_PENGAWAS", "contoh-sandi")
	s, err := buatServer(t.TempDir(), soalBawaan)
	if err != nil {
		t.Fatal(err)
	}
	defer s.uji.Tutup()
	if strings.Contains(string(s.uji.Naskah.TanpaKunci()), "kunci") {
		t.Fatal("kunci jawaban ikut terkirim")
	}
	h := s.rute()
	minta := func(cara, jalur, tanda, badan string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(cara, jalur, strings.NewReader(badan))
		r.Header.Set("Authorization", "Bearer "+tanda)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	id := strings.Repeat("a", 32)
	for _, x := range []struct {
		cara, jalur, tanda, badan string
		kode                      int
	}{
		{"GET", "/", "", "", 200},
		{"GET", "/pengawas", "", "", 200},
		{"GET", "/soal.json", "", "", 404},
		{"GET", "/data/sandi-pengawas.txt", "", "", 404},
		{"GET", "/api/soal", "", "", 401},
		{"POST", "/api/masuk", "", `{"id":"x","nomor":"1","nama":"A"}`, 400},
		{"POST", "/api/masuk", "", `{"id":"` + id + `","nomor":"1/2","nama":"A"}`, 400},
		{"POST", "/api/masuk", "", `{"id":"` + id + `","nomor":"1","nama":"=A1"}`, 200},
		{"GET", "/api/soal", id, "", 200},
		{"POST", "/api/simpan", id, `{"jawab":"ABC"}`, 400},
		{"POST", "/api/simpan", id, strings.Repeat("x", 9000), 400},
		{"GET", "/api/pengawas/pantau", id, "", 401},
		{"GET", "/api/pengawas/hasil.csv", "", "", 401},
		{"POST", "/api/pengawas/lepas", "", `{"nomor":"1"}`, 401},
	} {
		if w := minta(x.cara, x.jalur, x.tanda, x.badan); w.Code != x.kode {
			t.Errorf("%s %s: %d, harusnya %d (%s)", x.cara, x.jalur, w.Code, x.kode, w.Body)
		}
	}
	w := minta("POST", "/api/pengawas/masuk", "", `{"sandi":"contoh-sandi"}`)
	_, k, _ := strings.Cut(w.Body.String(), `"kunci":"`)
	k, _, _ = strings.Cut(k, `"`)
	if w := minta("GET", "/api/pengawas/hasil.csv", k, ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "'=A1") {
		t.Error(w.Code, w.Body)
	}
	for range 10 {
		minta("POST", "/api/pengawas/masuk", "", `{"sandi":"salah"}`)
	}
	if w := minta("POST", "/api/pengawas/masuk", "", `{"sandi":"contoh-sandi"}`); w.Code != 429 {
		t.Error("tebakan sandi harus dibatasi", w.Code)
	}
}
