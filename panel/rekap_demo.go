package main

import (
	"encoding/binary"
	"math"
	"math/rand/v2"
	"net/netip"
	"os"
	"path/filepath"
	"time"
)

// isiDemo menulis rekap tiruan sekitar empat belas bulan, supaya semua rentangnya bisa dicoba di mode demo.
func (c *pencatatLalin) isiDemo(nama string, kini time.Time) error {
	if _, err := os.Stat(filepath.Join(c.folder, nama)); err == nil {
		return nil
	}
	const lama = 430
	acak := rand.New(rand.NewPCG(7, 11))
	tamu := func(i int) netip.Addr {
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], 198<<24|18<<16|uint32(i))
		return netip.AddrFrom4(b)
	}
	macam := []GalatRekap{
		{Jenis: galatServer, Status: 500, Metode: "POST", Jalur: "/api/transaksi"},
		{Jenis: galatServer, Status: 502, Metode: "GET", Jalur: "/api/laporan"},
		{Jenis: galatMinta, Status: 404, Metode: "GET", Jalur: "/favicon.ico"},
		{Jenis: galatMinta, Status: 404, Metode: "GET", Jalur: "/gambar/lama.jpg"},
		{Jenis: galatMinta, Status: 401, Metode: "POST", Jalur: "/api/masuk"},
		{Jenis: galatWAF, Status: 403, Metode: "GET", Jalur: "/.env", Aturan: aturanRahasia},
		{Jenis: galatWAF, Status: 403, Metode: "GET", Jalur: "/wp-login.php", Aturan: aturanCelah},
	}
	var arsip []*hariRekap
	var ini *hariRekap
	for n := lama; n >= 0; n-- {
		t := kini.AddDate(0, 0, -n)
		h := &hariRekap{Tgl: angkaTgl(t), Mulai: t.UnixNano()}
		ramai := (60 + 200*float64(lama-n)/lama) * (1 + .25*math.Sin(float64(n)/29))
		if t.Weekday() == time.Sunday {
			ramai *= .55
		}
		batas, lambat := 24, 7+acak.IntN(3)
		if n == 0 {
			batas = t.Hour() + 1
		}
		for j := range batas {
			x := &h.Jam[j]
			x.Tamu = int(ramai * math.Exp(-math.Pow(float64(j-13)/5, 2)) * (.12 + .06*acak.Float64()))
			x.Minta = x.Tamu * (9 + acak.IntN(8))
			x.Halaman = x.Minta * acak.IntN(4) / 100
			if x.Tamu > 4 && acak.IntN(30) == 0 {
				x.Server = 1 + acak.IntN(9)
			}
			x.Tolak = acak.IntN(4)
			ember := lambat + acak.IntN(3)
			h.Lama[ember] += uint32(x.Minta)
			if x.Minta > 0 {
				x.Jawab = int(math.Ceil(math.Pow(1.5, float64(ember))))
			}
			for range x.Tamu {
				h.Tamu.tambah(tamu(acak.IntN(2000 + (lama-n)*acak.IntN(120)))) // sebagian pelanggan lama, sebagian baru
			}
			for i, m := range macam {
				banyak := map[string]int{galatServer: x.Server, galatMinta: x.Halaman, galatWAF: x.Tolak}[m.Jenis]
				if banyak == 0 || (i+j)%2 == 0 {
					continue
				}
				m.Akhir = time.Date(t.Year(), t.Month(), t.Day(), j, acak.IntN(60), 0, 0, t.Location()).Unix()
				if m.Akhir > kini.Unix() {
					m.Akhir = kini.Unix()
				}
				h.catatGalat(m)
			}
			h.JamKini = j
		}
		if n > 0 {
			arsip = append(arsip, h)
		} else {
			ini = h
		}
	}
	if err := errorPertama(c.tulisArsip(nama, arsip), c.tulisKini(nama, ini)); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.app(nama).rekap = ini
	return nil
}
