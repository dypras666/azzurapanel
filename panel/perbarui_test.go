package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const versiUji = "9.1.0"

// rilisUji adalah server rilis palsu. AZZURA_RILIS diarahkan ke sini, jadi uji yang memakainya tidak boleh t.Parallel.
type rilisUji struct {
	berkas map[string][]byte
	minta  atomic.Int32
}

func buatRilisUji(t *testing.T, versi string) *rilisUji {
	t.Helper()
	r := &rilisUji{berkas: map[string][]byte{"versi.txt": []byte(versi + "\n")}}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		r.minta.Add(1)
		b, ada := r.berkas[strings.TrimPrefix(q.URL.Path, "/rilis/")]
		if !ada {
			http.NotFound(w, q)
			return
		}
		_, _ = w.Write(b)
	}))
	t.Cleanup(s.Close)
	t.Setenv("AZZURA_RILIS", s.URL+"/rilis")
	return r
}

const arsipUji = "azzurapanel-linux-arm64.tar.gz"

func (r *rilisUji) isi(arsip []byte) {
	h := sha256.Sum256(arsip)
	r.berkas[arsipUji] = arsip
	r.berkas["SHA256SUMS"] = []byte(strings.Repeat("0", 64) + "  pasang.sh\n" + hex.EncodeToString(h[:]) + "  " + arsipUji + "\n")
}

func tarUji(t *testing.T, l ...tar.Header) []byte {
	t.Helper()
	b := &bytes.Buffer{}
	z := gzip.NewWriter(b)
	w := tar.NewWriter(z)
	for _, h := range l {
		isi := h.Linkname
		if h.Typeflag == tar.TypeReg {
			h.Size, h.Linkname = int64(len(isi)), ""
		}
		h.Mode = 0o4777
		if err := w.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			_, _ = io.WriteString(w, isi)
		}
	}
	if err := errorPertama(w.Close(), z.Close()); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// berkasTar: untuk berkas biasa, Linkname dipakai sebagai isinya.
func berkasTar(nama, isi string) tar.Header {
	return tar.Header{Name: nama, Typeflag: tar.TypeReg, Linkname: isi}
}

func rilisBagus() []tar.Header {
	return []tar.Header{{Name: "azzurapanel/", Typeflag: tar.TypeDir}, berkasTar("azzurapanel/azzurapanel", "program "+versiUji), berkasTar("azzurapanel/pasang.sh", "#!/bin/sh\n"), berkasTar("azzurapanel/LICENSE", "bebas")}
}

type mesinPembaru struct {
	*pembaru
	perintah []string
	env      []string
	tulisan  bytes.Buffer
	pasang   error // hasil pemasang
	sakit    func(program string) bool
}

// buatPembaruUji meniru STB: isi berkas program menentukan versinya, dan pemasang palsu menyalinnya seperti pasang.sh.
func buatPembaruUji(t *testing.T) *mesinPembaru {
	t.Helper()
	d := t.TempDir()
	x := &mesinPembaru{sakit: func(string) bool { return false }}
	x.pembaru = &pembaru{folder: filepath.Join(d, "data"), program: filepath.Join(d, "bin", "azzurapanel"), kunci: filepath.Join(d, "kunci"), sementara: filepath.Join(d, "tmp"),
		layanan: "uji.service", arsitektur: "arm64", versi: "9.0.0", batasArsip: 1 << 20, keluar: &x.tulisan,
		kini:   func() time.Time { return time.Date(2026, 12, 24, 4, 10, 0, 0, time.UTC) },
		pegang: func(*os.File) error { return nil }}
	for _, f := range []string{x.folder, filepath.Dir(x.program), x.sementara} {
		if err := os.MkdirAll(f, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(x.program, []byte("program 9.0.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	x.jalan = func(ctx context.Context, keluar io.Writer, dir string, env []string, nama string, arg ...string) error {
		if len(arg) == 1 && arg[0] == "versi" {
			b, err := os.ReadFile(nama)
			v, ok := strings.CutPrefix(string(b), "program ")
			if err != nil || !ok {
				return errors.New("exec format error")
			}
			fmt.Fprintln(keluar, v)
			return nil
		}
		x.perintah = append(x.perintah, nama+" "+strings.Join(arg, " "))
		if nama == "sh" {
			x.env = env
			b, _ := os.ReadFile(filepath.Join(dir, "azzurapanel"))
			_ = os.WriteFile(x.program, b, 0o755)
			return x.pasang
		}
		return nil
	}
	x.sehat = func() error {
		b, _ := os.ReadFile(x.program)
		if x.sakit(string(b)) {
			return errors.New("panel belum menjawab")
		}
		return nil
	}
	return x
}

func (x *mesinPembaru) isiProgram() string { b, _ := os.ReadFile(x.program); return string(b) }

// bersih memastikan tidak ada unduhan yang tertinggal.
func (x *mesinPembaru) bersih(t *testing.T) {
	t.Helper()
	if l, _ := os.ReadDir(x.sementara); len(l) != 0 {
		t.Errorf("folder unduhan tertinggal: %v", l)
	}
}

func TestPembaruanBerhasil(t *testing.T) {
	r := buatRilisUji(t, versiUji)
	r.isi(tarUji(t, rilisBagus()...))
	t.Setenv("AZZURA_MODUL", "database")
	x := buatPembaruUji(t)
	if err := os.MkdirAll(filepath.Join(x.sementara, awalanUnduhan+"sisa"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := x.kerjakan(contextUji); err != nil {
		t.Fatal(err)
	}
	lama, _ := os.ReadFile(x.program + ".lama")
	if x.isiProgram() != "program "+versiUji || string(lama) != "program 9.0.0" {
		t.Errorf("program %q, lama %q", x.isiProgram(), lama)
	}
	if !slices.Equal(x.perintah, []string{"sh pasang.sh"}) || !slices.Contains(x.env, "AZZURA_PEMBARUAN=1") || slices.Contains(x.env, "AZZURA_MODUL=database") {
		t.Errorf("perintah %v", x.perintah)
	}
	if h := bacaHasilPembaruan(x.folder); h == nil || !h.Berhasil || h.Dari != "9.0.0" || h.Ke != versiUji || h.Pesan == "" || !h.Waktu.Equal(x.kini()) {
		t.Errorf("hasil %+v", h)
	}
	b, _ := os.ReadFile(filepath.Join(x.folder, "pembaruan.json"))
	m := urai(t, string(b))
	for _, k := range []string{"waktu", "dari", "ke", "berhasil", "pesan"} {
		if _, ada := m[k]; !ada {
			t.Errorf("pembaruan.json tanpa %s: %s", k, b)
		}
	}
	x.bersih(t)
}

func TestPembaruanTidakTurunVersi(t *testing.T) {
	for _, v := range []string{"9.0.0", "8.9.9"} {
		r := buatRilisUji(t, v)
		x := buatPembaruUji(t)
		if err := x.kerjakan(contextUji); err != nil || !strings.Contains(x.tulisan.String(), "Sudah versi terbaru") {
			t.Errorf("%s: %v %s", v, err, x.tulisan.String())
		}
		if r.minta.Load() != 1 || len(x.perintah) != 0 || bacaHasilPembaruan(x.folder) != nil {
			t.Errorf("%s: %d permintaan, %v", v, r.minta.Load(), x.perintah)
		}
	}
	// Program lama yang dijalankan dengan tangan tidak boleh menurunkan panel yang sudah lebih baru.
	buatRilisUji(t, versiUji)
	x := buatPembaruUji(t)
	x.versi = "1.0.0"
	_ = os.WriteFile(x.program, []byte("program 9.2.0"), 0o755)
	if err := x.kerjakan(contextUji); err != nil || x.isiProgram() != "program 9.2.0" {
		t.Error(err, x.isiProgram())
	}
}

func TestPembaruanDitolak(t *testing.T) {
	bagus := rilisBagus()
	tambah := func(h tar.Header) func(*testing.T, *rilisUji) {
		return func(t *testing.T, r *rilisUji) { r.isi(tarUji(t, append(slices.Clone(bagus), h)...)) }
	}
	for _, k := range []struct {
		nama, mau string
		ubah      func(*testing.T, *rilisUji)
	}{
		{"hash salah", "tidak cocok", func(t *testing.T, r *rilisUji) { r.berkas[arsipUji] = append(r.berkas[arsipUji], 0) }},
		{"baris hash hilang", "tidak mencatat", func(t *testing.T, r *rilisUji) {
			r.berkas["SHA256SUMS"] = []byte(strings.Repeat("a", 64) + "  pasang.sh\n")
		}},
		{"baris hash dobel", "tidak mencatat", func(t *testing.T, r *rilisUji) {
			r.berkas["SHA256SUMS"] = append(r.berkas["SHA256SUMS"], []byte(strings.Repeat("a", 64)+"  "+arsipUji+"\n")...)
		}},
		{"SHA256SUMS hilang", "404", func(t *testing.T, r *rilisUji) { delete(r.berkas, "SHA256SUMS") }},
		{"arsip hilang", "404", func(t *testing.T, r *rilisUji) { delete(r.berkas, arsipUji) }},
		{"terlalu besar", "terlalu besar", func(t *testing.T, r *rilisUji) { r.isi(make([]byte, 1<<20+1)) }},
		{"versi.txt aneh", "nomor versi", func(t *testing.T, r *rilisUji) { r.berkas["versi.txt"] = []byte("<html>") }},
		{"versi.txt besar", "terlalu besar", func(t *testing.T, r *rilisUji) { r.berkas["versi.txt"] = make([]byte, 5000) }},
		{"bukan arsip", "tidak bisa dibuka", func(t *testing.T, r *rilisUji) { r.isi([]byte("bukan gzip")) }},
		{"titik dua", "tidak wajar", tambah(berkasTar("azzurapanel/../../jahat", "x"))},
		{"jalur mutlak", "tidak wajar", tambah(berkasTar("/etc/jahat", "x"))},
		{"di luar folder", "tidak wajar", tambah(berkasTar("lain/jahat", "x"))},
		{"tautan simbolik", "tautan", tambah(tar.Header{Name: "azzurapanel/taut", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"})},
		{"tautan keras", "tautan", tambah(tar.Header{Name: "azzurapanel/taut", Typeflag: tar.TypeLink, Linkname: "azzurapanel/LICENSE"})},
		{"nama dobel", "bentrok", tambah(berkasTar("azzurapanel/pasang.sh", "jahat"))},
		{"tanpa pemasang", "pasang.sh", func(t *testing.T, r *rilisUji) { r.isi(tarUji(t, bagus[:2]...)) }},
		{"prosesor lain", "tidak bisa dijalankan", func(t *testing.T, r *rilisUji) {
			r.isi(tarUji(t, berkasTar("azzurapanel/azzurapanel", "ELF x86"), bagus[2]))
		}},
		{"versi di dalam lain", "seharusnya", func(t *testing.T, r *rilisUji) {
			r.isi(tarUji(t, berkasTar("azzurapanel/azzurapanel", "program 8.0.0"), bagus[2]))
		}},
	} {
		t.Run(k.nama, func(t *testing.T) {
			r := buatRilisUji(t, versiUji)
			r.isi(tarUji(t, bagus...))
			k.ubah(t, r)
			x := buatPembaruUji(t)
			err := x.kerjakan(contextUji)
			if err == nil || !strings.Contains(err.Error(), k.mau) {
				t.Fatalf("galat %v, seharusnya memuat %q", err, k.mau)
			}
			if len(x.perintah) != 0 || x.isiProgram() != "program 9.0.0" {
				t.Errorf("panel tersentuh: %v %s", x.perintah, x.isiProgram())
			}
			if h := bacaHasilPembaruan(x.folder); h == nil || h.Berhasil || h.Pesan != err.Error() {
				t.Errorf("hasil %+v", h)
			}
			x.bersih(t)
		})
	}
}

func TestIsiArsipTerlaluBesar(t *testing.T) {
	t.Parallel()
	d := t.TempDir()
	f := filepath.Join(d, "a.tar.gz")
	_ = os.WriteFile(f, tarUji(t, berkasTar("azzurapanel/besar", strings.Repeat("0", 5000))), 0o600)
	if err := bukaArsipRilis(f, d, 4000); err == nil || !strings.Contains(err.Error(), "terlalu besar") {
		t.Error(err)
	}
}

func TestPembaruanDikembalikan(t *testing.T) {
	for _, k := range []struct {
		nama, mau string
		siapkan   func(*mesinPembaru)
	}{
		{"panel baru tidak menjawab", "sudah dikembalikan dan berjalan", func(x *mesinPembaru) { x.sakit = func(s string) bool { return s != "program 9.0.0" } }},
		{"pemasang gagal", "pemasangnya gagal", func(x *mesinPembaru) { x.pasang = errors.New("exit status 1") }},
		{"yang lama pun diam", "belum menjawab", func(x *mesinPembaru) { x.sakit = func(string) bool { return true } }},
	} {
		t.Run(k.nama, func(t *testing.T) {
			buatRilisUji(t, versiUji).isi(tarUji(t, rilisBagus()...))
			x := buatPembaruUji(t)
			k.siapkan(x)
			err := x.kerjakan(contextUji)
			if err == nil || !strings.Contains(err.Error(), k.mau) || x.isiProgram() != "program 9.0.0" {
				t.Fatalf("%v, program %s", err, x.isiProgram())
			}
			if !slices.Equal(x.perintah, []string{"sh pasang.sh", "systemctl reset-failed uji.service", "systemctl restart uji.service"}) {
				t.Errorf("perintah %v", x.perintah)
			}
			if h := bacaHasilPembaruan(x.folder); h == nil || h.Berhasil || h.Ke != versiUji {
				t.Errorf("hasil %+v", h)
			}
			x.bersih(t)
		})
	}
	// Dihentikan selagi pemasang berjalan: versi lama tetap dikembalikan.
	buatRilisUji(t, versiUji).isi(tarUji(t, rilisBagus()...))
	x := buatPembaruUji(t)
	ctx, batal := context.WithCancel(contextUji)
	asli := x.jalan
	x.jalan = func(c context.Context, w io.Writer, dir string, env []string, nama string, arg ...string) error {
		err := asli(c, w, dir, env, nama, arg...)
		if nama == "sh" {
			batal()
			return errors.New("signal: killed")
		}
		return errorPertama(err, c.Err())
	}
	if err := x.kerjakan(ctx); err == nil || !strings.Contains(err.Error(), "dikembalikan dan berjalan") || x.isiProgram() != "program 9.0.0" {
		t.Error(err, x.isiProgram())
	}
}

func TestPembaruanSatuPerSatu(t *testing.T) {
	r := buatRilisUji(t, versiUji)
	x := buatPembaruUji(t)
	x.pegang = func(*os.File) error { return errors.New("pembaruan lain masih berjalan") }
	if err := x.kerjakan(contextUji); err == nil || r.minta.Load() != 0 || bacaHasilPembaruan(x.folder) != nil {
		t.Error(err, r.minta.Load())
	}
}

func TestRilisTidakTurunKeHTTP(t *testing.T) {
	polos := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, versiUji) }))
	defer polos.Close()
	aman := httptest.NewTLSServer(http.RedirectHandler(polos.URL, 302))
	defer aman.Close()
	t.Setenv("AZZURA_RILIS", aman.URL)
	lama := klienRilis.Transport
	klienRilis.Transport = aman.Client().Transport
	defer func() { klienRilis.Transport = lama }()
	if v, err := versiRilis(contextUji); err == nil {
		t.Errorf("pengalihan ke http diikuti: %s", v)
	}
	aman.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, versiUji) })
	if v, err := versiRilis(contextUji); err != nil || v != versiUji {
		t.Errorf("https biasa: %s %v", v, err)
	}
}

// ---- sisi panel ----

type mesinPerbaruiUji struct {
	MesinPlugin
	n     int
	gagal error
}

func (m *mesinPerbaruiUji) Perbarui(context.Context) error { m.n++; return m.gagal }

func panelPembaruan(t *testing.T) (*uji, *mesinPerbaruiUji) {
	u := buatUji(t)
	m := &mesinPerbaruiUji{MesinPlugin: u.p.mesinPlugin}
	u.p.mesinPlugin = m
	u.p.ingatanPembaruan().menit = 17
	u.p.pembaruan.mu.Unlock()
	return u, m
}

func TestJadwalPembaruan(t *testing.T) {
	r := buatRilisUji(t, versiUji)
	u, m := panelPembaruan(t)
	hari := time.Date(2026, 12, 24, 0, 0, 30, 0, time.Local)
	// jalan memanggil tiap menit dari a sampai sebelum b, lalu memberi menit saat GitHub ditanya.
	jalan := func(p *Panel, a, b time.Time) (l []string) {
		for ; a.Before(b); a = a.Add(time.Minute) {
			n := r.minta.Load()
			p.cekPembaruan(contextUji, a)
			if r.minta.Load() != n {
				l = append(l, a.Format("2 15.04"))
			}
		}
		return l
	}
	// Belum pernah diperiksa: 10 menit setelah menyala, lalu tiap hari pada menitnya sendiri.
	if l := jalan(u.p, hari.Add(-3*time.Hour), hari.Add(72*time.Hour)); !slices.Equal(l, []string{"23 21.10", "25 04.17", "26 04.17"}) {
		t.Errorf("diperiksa pada %v", l)
	}
	if m.n != 3 {
		t.Errorf("pembaruan dimulai %d kali", m.n)
	}
	// Panel yang dimulai ulang mengingat pemeriksaan terakhir.
	p2, err := buatPanel(u.p.folder, u.p.alat)
	if err != nil {
		t.Fatal(err)
	}
	if p2.pembaruanBaru() != versiUji {
		t.Error("versi baru terlupa")
	}
	p2.pembaruan.menit = 17
	if l := jalan(p2, hari.Add(60*time.Hour), hari.Add(75*time.Hour)); len(l) != 0 {
		t.Errorf("diperiksa lagi setelah mulai ulang: %v", l)
	}
	// Gagal: dicoba lagi besok, tidak berulang-ulang.
	delete(r.berkas, "versi.txt")
	m.n = 0
	if l := jalan(p2, hari.Add(75*time.Hour), hari.Add(120*time.Hour)); !slices.Equal(l, []string{"27 04.17", "28 04.17"}) || m.n != 0 {
		t.Errorf("setelah gagal: %v, %d", l, m.n)
	}
	if v := p2.keadaanVersi(); !strings.Contains(v["galat"].(string), "404") || v["terbaru"] != versiUji {
		t.Errorf("%v", v)
	}
}

func TestPembaruanOtomatisMenunggu(t *testing.T) {
	buatRilisUji(t, versiUji)
	u, m := panelPembaruan(t)
	jam := time.Date(2026, 12, 24, 4, 17, 0, 0, time.Local)
	lepas := make(chan struct{})
	x, err := u.p.tugas.Mulai("uji", time.Minute, func(context.Context, func(string)) (any, error) { <-lepas; return nil, nil })
	if err != nil {
		t.Fatal(err)
	}
	u.p.cekPembaruan(contextUji, jam)
	u.p.cekPembaruan(contextUji, jam.Add(time.Minute))
	if m.n != 0 || u.p.pembaruanBaru() != versiUji {
		t.Fatalf("dimulai %d kali selagi ada tugas", m.n)
	}
	if s, isi := u.api("penuh", "POST", "/api/v1/panel/perbarui", nil); s.StatusCode != 409 || !strings.Contains(isi, "tugas") {
		t.Error(s.StatusCode, isi)
	}
	close(lepas)
	_, _ = u.p.tugas.Tunggu(contextUji, x.ID, 5*time.Second)
	m.gagal = errors.New("uji gagal") // pun tidak dicoba lagi hari itu
	for i := range 5 {
		u.p.cekPembaruan(contextUji, jam.Add(time.Duration(2+i)*time.Minute))
	}
	if m.n != 1 {
		t.Errorf("dimulai %d kali setelah tugas selesai", m.n)
	}
	// Dimatikan: tetap memberi tahu, tidak memasang.
	if s, isi := u.api("penuh", "PUT", "/api/v1/panel/perbarui", map[string]any{"otomatis": false}); s.StatusCode != 200 {
		t.Fatal(isi)
	}
	u.p.cekPembaruan(contextUji, jam.Add(24*time.Hour))
	if m.n != 1 || u.p.pembaruanBaru() != versiUji {
		t.Errorf("dipasang walau pembaruan otomatis mati")
	}
}

func TestPembaruanVersiSama(t *testing.T) {
	r := buatRilisUji(t, Versi)
	u, m := panelPembaruan(t)
	for _, v := range []string{Versi, "0.0.1"} {
		r.berkas["versi.txt"] = []byte(v)
		if s, isi := u.api("penuh", "POST", "/api/v1/panel/perbarui", nil); s.StatusCode != 409 || !strings.Contains(isi, "sudah versi terbaru") {
			t.Error(s.StatusCode, isi)
		}
	}
	u.p.cekPembaruan(contextUji, time.Date(2026, 12, 24, 4, 30, 0, 0, time.Local))
	if m.n != 0 || u.p.pembaruanBaru() != "" {
		t.Error("versi lama dianggap baru")
	}
}

func TestAPIPembaruan(t *testing.T) {
	r := buatRilisUji(t, versiUji)
	u, m := panelPembaruan(t)
	s, isi := u.api("baca", "GET", "/api/v1/panel/versi", nil)
	v := urai(t, isi)
	if s.StatusCode != 200 || r.minta.Load() != 0 || v["versi"] != Versi || v["ada"] != false || v["otomatis"] != true || v["dicek"] != nil || v["terakhir"] != nil {
		t.Errorf("%d %s", s.StatusCode, isi)
	}
	_ = os.WriteFile(filepath.Join(u.p.folder, "pembaruan.json"), []byte(`{"waktu":"2026-12-24T04:10:00Z","dari":"0.9.0","ke":"1.0.0","berhasil":true,"pesan":"terpasang"}`), 0o600)
	_, isi = u.api("baca", "GET", "/api/v1/panel/versi?cek=true", nil)
	v = urai(t, isi)
	if v["terbaru"] != versiUji || v["ada"] != true || v["dicek"] == nil || v["galat"] != "" || v["terakhir"].(map[string]any)["ke"] != "1.0.0" {
		t.Error(isi)
	}
	if _, isi := u.web("GET", "/api/v1/saya", nil); urai(t, isi)["pembaruan"] != versiUji {
		t.Error(isi)
	}
	for _, izin := range []string{"baca", "kelola"} {
		for _, metode := range []string{"POST", "PUT"} {
			if s, _ := u.api(izin, metode, "/api/v1/panel/perbarui", map[string]any{}); s.StatusCode != 403 {
				t.Errorf("%s boleh %s: %d", izin, metode, s.StatusCode)
			}
		}
	}
	if s, isi := u.api("penuh", "POST", "/api/v1/panel/perbarui", nil); s.StatusCode != 200 || m.n != 1 || !strings.Contains(urai(t, isi)["pesan"].(string), versiUji) {
		t.Errorf("%d %s", s.StatusCode, isi)
	}
	delete(r.berkas, "versi.txt")
	if s, isi := u.api("penuh", "POST", "/api/v1/panel/perbarui", nil); s.StatusCode != 502 || m.n != 1 {
		t.Errorf("%d %s", s.StatusCode, isi)
	}
	if _, isi := u.api("baca", "GET", "/api/v1/panel/versi?cek=true", nil); urai(t, isi)["galat"] == "" || urai(t, isi)["terbaru"] != versiUji {
		t.Error(isi)
	}
	// Rilis yang gagal dipasang muncul di daftar masalah selama panel masih di versi lama.
	adaMasalah := func() bool {
		return slices.ContainsFunc(u.p.periksaServer(contextUji), func(x Masalah) bool { return strings.HasPrefix(x.Judul, "Pembaruan panel ke versi") })
	}
	if adaMasalah() {
		t.Error("pembaruan yang berhasil dianggap masalah")
	}
	_ = os.WriteFile(filepath.Join(u.p.folder, "pembaruan.json"), []byte(`{"waktu":"2026-12-24T04:10:00Z","dari":"`+Versi+`","ke":"`+versiUji+`","berhasil":false,"pesan":"pemasangnya gagal"}`), 0o600)
	if !adaMasalah() {
		t.Error("pembaruan yang gagal tidak muncul di daftar masalah")
	}
	_ = os.WriteFile(filepath.Join(u.p.folder, "pembaruan.json"), []byte(`{"waktu":"2026-12-24T04:10:00Z","dari":"0.8.0","ke":"0.9.0","berhasil":false,"pesan":"pemasangnya gagal"}`), 0o600)
	if adaMasalah() {
		t.Error("kegagalan lama masih ditampilkan setelah panel melewati versi itu")
	}
	// Mode demo tidak menyentuh jaringan maupun mesin.
	u.p.demo = true
	n := r.minta.Load()
	_, isi = u.api("baca", "GET", "/api/v1/panel/versi?cek=true", nil)
	s, _ = u.api("penuh", "POST", "/api/v1/panel/perbarui", nil)
	u.p.cekPembaruan(contextUji, time.Date(2026, 12, 25, 4, 59, 0, 0, time.Local))
	if s.StatusCode != 200 || urai(t, isi)["ada"] != true || r.minta.Load() != n || m.n != 1 {
		t.Errorf("demo: %d %s", s.StatusCode, isi)
	}
}

func TestMenitSTB(t *testing.T) {
	t.Parallel()
	beda := map[int]bool{}
	for i := range 200 {
		m := menitSTB(fmt.Sprint("stb-", i))
		if m < 0 || m > 59 || m != menitSTB(fmt.Sprint("stb-", i)) {
			t.Fatal(m)
		}
		beda[m] = true
	}
	if len(beda) < 40 {
		t.Errorf("hanya %d menit yang berbeda", len(beda))
	}
}

// apiRilisUji meniru dua alamat API GitHub yang dipakai logRilis. AZZURA_API_RILIS diarahkan ke sini.
func apiRilisUji(t *testing.T, tagLama string, daftar string) *atomic.Int32 {
	t.Helper()
	n := &atomic.Int32{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		n.Add(1)
		switch {
		case q.URL.Path == "/api/commits/v"+tagLama && q.Header.Get("Accept") == "application/vnd.github.sha":
			_, _ = io.WriteString(w, strings.Repeat("a", 40))
		case q.URL.Path == "/api/commits" && q.URL.Query().Get("sha") == "v"+versiUji:
			_, _ = io.WriteString(w, daftar)
		default:
			http.NotFound(w, q)
		}
	}))
	t.Cleanup(s.Close)
	t.Setenv("AZZURA_API_RILIS", s.URL+"/api/")
	return n
}

func TestLogPembaruan(t *testing.T) {
	buatRilisUji(t, versiUji)
	commit := func(sha, pesan string) string {
		b, _ := json.Marshal(map[string]any{"sha": sha, "commit": map[string]any{"message": pesan, "committer": map[string]any{"date": "2026-12-24T03:00:00Z"}}})
		return string(b)
	}
	lama := strings.Repeat("a", 40)
	n := apiRilisUji(t, Versi, "["+commit(strings.Repeat("c", 40), "AzzuraPanel "+versiUji)+","+commit(strings.Repeat("b", 40), "Tambah log perubahan\n\nRincian yang tidak ditampilkan")+","+commit(lama, "AzzuraPanel "+Versi)+","+commit(strings.Repeat("d", 40), "Sebelum versi ini")+"]")
	u, _ := panelPembaruan(t)
	if v := u.p.keadaanVersi(); len(v["log"].([]barisLog)) != 0 || v["log_versi"] != "" || v["halaman"] != halamanRilis {
		t.Errorf("sebelum diperiksa: %v", v)
	}
	_, isi := u.api("baca", "GET", "/api/v1/panel/versi?cek=true", nil)
	v := urai(t, isi)
	l, _ := v["log"].([]any)
	if len(l) != 2 || v["log_versi"] != versiUji || v["log_sisa"] != false || l[1].(map[string]any)["isi"] != "Tambah log perubahan" || !strings.HasPrefix(l[1].(map[string]any)["waktu"].(string), "2026-12-24T03:00:00") {
		t.Fatal(isi)
	}
	// Log yang sudah dicatat tidak diminta lagi, dan masih ada sesudah panel dimulai ulang.
	sudah := n.Load()
	_, _ = u.api("baca", "GET", "/api/v1/panel/versi?cek=true", nil)
	if n.Load() != sudah || sudah != 2 {
		t.Errorf("GitHub ditanya %d kali, lalu %d", sudah, n.Load())
	}
	p2, err := buatPanel(u.p.folder, u.p.alat)
	if err != nil {
		t.Fatal(err)
	}
	if v := p2.keadaanVersi(); len(v["log"].([]barisLog)) != 2 {
		t.Errorf("log terlupa: %v", v)
	}
	// Sesudah versi itu terpasang, lognya tetap bisa dibaca sebagai perubahan versi yang berjalan.
	k := p2.ingatanPembaruan()
	k.catatan.Terbaru, k.catatan.LogKe = Versi, Versi
	k.mu.Unlock()
	if v := p2.keadaanVersi(); v["ada"] != false || v["log_versi"] != Versi || len(v["log"].([]barisLog)) != 2 {
		t.Errorf("sesudah terpasang: %v", v)
	}
}

func TestLogPembaruanGagal(t *testing.T) {
	buatRilisUji(t, versiUji)
	// Tag lama tidak ada di daftar: semua dicatat dan ditandai masih ada sisanya.
	apiRilisUji(t, Versi, `[{"sha":"`+strings.Repeat("b", 40)+`","commit":{"message":"  \n"}},{"sha":"`+strings.Repeat("c", 40)+`","commit":{"message":"`+strings.Repeat("x", 300)+`"}}]`)
	if l, sisa, err := logRilis(contextUji, Versi, versiUji); err != nil || !sisa || len(l) != 1 || len(l[0].Isi) != 163 {
		t.Errorf("%v %v %v", l, sisa, err)
	}
	// Tag yang tidak dikenal, jawaban rusak, dan cermin tanpa API: pemeriksaan versinya tetap berhasil, hanya tanpa log.
	if _, _, err := logRilis(contextUji, "0.0.9", versiUji); err == nil {
		t.Error("tag yang tidak ada diterima")
	}
	apiRilisUji(t, Versi, `{"message":"rate limit"}`)
	u, _ := panelPembaruan(t)
	for range 2 {
		_, isi := u.api("baca", "GET", "/api/v1/panel/versi?cek=true", nil)
		if v := urai(t, isi); v["ada"] != true || v["galat"] != "" || len(v["log"].([]any)) != 0 || v["log_versi"] != "" {
			t.Error(isi)
		}
		t.Setenv("AZZURA_API_RILIS", "")
	}
}
