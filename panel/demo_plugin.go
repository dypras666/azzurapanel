package main

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"
)

// pluginDemo meniru pemasangan bagian panel dan jalannya skrip plugin, tanpa mengubah apa pun di komputer ini.
type pluginDemo struct {
	mu      sync.Mutex
	mati    map[string]bool // bagian yang layanannya sedang dimatikan
	belum   map[string]bool // bagian yang paketnya belum dipasang
	catatan map[string]string
}

func (d *pluginDemo) Modul(m *Modul) (terpasang, nyala bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return !d.belum[m.ID], !d.belum[m.ID] && !d.mati[m.ID]
}

func (d *pluginDemo) Unit(ctx context.Context, unit []string, nyala bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, m := range daftarModul {
		if len(m.unit) > 0 && slices.Equal(m.unit, unit) {
			d.mati[m.ID] = !nyala
		}
	}
	return nil
}

func (d *pluginDemo) Pasang(ctx context.Context, id []string, lapor func(string)) error {
	for _, x := range id {
		m := cariModul(x)
		if m == nil {
			return galat(400, "bagian %q tidak dikenal", x)
		}
		d.mu.Lock()
		belum := d.belum[x]
		d.mu.Unlock()
		if belum {
			for _, paket := range m.Paket {
				for _, langkah := range []string{"Mengunduh ", "Membuka ", "Menyiapkan "} {
					lapor(langkah + paket)
					tidur(ctx, 350*time.Millisecond)
					if ctx.Err() != nil {
						return ctx.Err()
					}
				}
			}
		}
		lapor("Menyalakan " + strings.Join(m.unit, ", "))
		d.mu.Lock()
		d.belum[x], d.mati[x] = false, false
		d.mu.Unlock()
	}
	return nil
}

// Jalankan tidak menjalankan skripnya: di mode demo tidak ada Bun dan tidak ada yang boleh dikirim keluar.
func (d *pluginDemo) Copot(ctx context.Context, id string, lapor func(string)) error {
	for _, paket := range cariModul(id).Paket {
		lapor("Mencopot " + paket)
		tidur(ctx, 350*time.Millisecond)
	}
	d.mu.Lock()
	d.belum[id], d.mati[id] = true, true
	d.mu.Unlock()
	return ctx.Err()
}

func (d *pluginDemo) Jalankan(ctx context.Context, id string) error {
	tidur(ctx, 1200*time.Millisecond)
	if ctx.Err() != nil {
		return galat(504, "terlalu lama, dihentikan")
	}
	contoh := map[string]string{
		"cadangan-otomatis":   "Memeriksa cadangan yang belum terkirim\nMengirim api_kasir_otomatis_20261223-020000.sql.gz\nMengirim toko_otomatis_20261223-020001.sql.gz\n2 cadangan terkirim, 1 cadangan lama dihapus dari penyimpanan luar (contoh, mode demo)",
		"notifikasi-telegram": "Pesan uji terkirim ke Telegram (contoh, mode demo)",
		"uji-kecepatan":       "Unduh 48,2 Mbps, unggah 17,5 Mbps, jeda 21 ms (contoh, mode demo)",
	}
	s := contoh[id]
	if s == "" {
		s = "Selesai. Di mode demo skripnya tidak benar-benar dijalankan"
	}
	d.mu.Lock()
	d.catatan[id] = s + "\n"
	d.mu.Unlock()
	return nil
}

func (d *pluginDemo) Catatan(id string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.catatan[id]
}

func (d *pluginDemo) Segarkan(ctx context.Context, unit string, tunggu bool) error { return nil }

func (d *pluginDemo) Perbarui(ctx context.Context) error { return nil }
