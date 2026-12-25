package main

import (
	"io"
	"net/http"
	"net/netip"
	"testing"
	"time"
)

func TestHitungLalin(t *testing.T) {
	t.Parallel()
	kini := time.Unix(1_800_000_000, 0)
	c := pencatatLalin{jam: func() time.Time { return kini }}
	a, b := netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("192.0.2.2")
	for range 19 {
		c.masuk("toko", a, 200, 10*time.Millisecond, "GET", "/")
	}
	c.masuk("toko", b, 502, 9*time.Second, "GET", "/")
	if x := c.lihat("toko"); x.Permintaan[len(x.Permintaan)-1] != 0 {
		t.Error("detik yang sedang berjalan ikut terhitung")
	}
	kini = kini.Add(time.Second)
	x := c.lihat("toko")
	n := len(x.Waktu) - 1
	if x.Waktu[n] != kini.Unix()-1 || x.Permintaan[n] != 20 || x.Pengunjung != 2 || x.Galat != 1 || x.JawabMS[n] == nil || *x.JawabMS[n] < 10 || *x.JawabMS[n] > 15 || x.JawabMS[n-1] != nil {
		t.Errorf("%d %d %d %d %v", x.Waktu[n], x.Permintaan[n], x.Pengunjung, x.Galat, x.JawabMS[n])
	}
	if y := c.lihat("lain"); y.Pengunjung != 0 || y.Permintaan[n] != 0 {
		t.Error("tercampur dengan aplikasi lain")
	}
	kini = kini.Add(detikLalin * time.Second)
	if x := c.lihat("toko"); x.Pengunjung != 0 || x.Galat != 0 || x.Permintaan[0] != 0 {
		t.Error("yang sudah lewat lima menit masih terhitung")
	}
	for i := range maksTamuLalin + 10 {
		c.masuk("toko", netip.AddrFrom4([4]byte{198, 18, byte(i >> 8), byte(i)}), 200, 0, "GET", "/")
	}
	if x := c.lihat("toko"); x.Pengunjung != maksTamuLalin {
		t.Error("jumlah pengunjung tidak dibatasi:", x.Pengunjung)
	}
}

func TestLalinLewatPintu(t *testing.T) {
	t.Parallel()
	x := buatUjiWAF(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/rusak" {
			w.WriteHeader(500)
		}
		_, _ = io.WriteString(w, "halo")
	})
	x.kirim("GET", hostToko, "/", "192.0.2.1")
	x.kirim("GET", hostToko, "/rusak", "192.0.2.2")
	x.kirim("GET", hostToko, "/.env", "192.0.2.3") // ditolak WAF, tidak sampai ke aplikasi
	time.Sleep(1100 * time.Millisecond)
	n, l := 0, x.p.lalin.lihat("toko")
	for _, v := range l.Permintaan {
		n += v
	}
	if n != 2 || l.Pengunjung != 2 || l.Galat != 1 {
		t.Error(n, l.Pengunjung, l.Galat)
	}
}

func TestLewatPintu(t *testing.T) {
	t.Parallel()
	p := panelWAF(t, 3000, 3001)
	_ = p.simpan.Ubah(func(d *Data) error { d.ModulNyala = nil; return nil })
	a := p.simpan.Lihat().Cloudflare.Alamat[0]
	if p.lewatPintu(a) || p.layananAlamat(a) != "http://127.0.0.1:3000" {
		t.Error("tanpa WAF dan tanpa dicatat harus langsung ke aplikasi")
	}
	if a.Catat = true; !p.lewatPintu(a) || p.layananAlamat(a) != "http://127.0.0.1:8087" {
		t.Error("yang dicatat harus lewat panel")
	}
	if p.lewatPintu(AlamatPublik{Tujuan: "panel", Catat: true}) {
		t.Error("panel sendiri tidak lewat pintu ini")
	}
}
