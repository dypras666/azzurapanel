package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// jalanUji (UJI=ya) mencari kamera lalu merekam tiap kamera sebentar, dan menuliskan hasilnya di log. Tidak membuka port
// halaman web dan tidak mengubah setelan, jadi bisa dipakai untuk memeriksa jaringan sebelum plugin dipasang.
func jalanUji(ctx context.Context, folder string) {
	milik, siaran := jaringan()
	log.Print("UJI jaringan: ", milik, ", siaran ke ", siaran)
	mulai := time.Now()
	l, peringatan := cariKamera(ctx)
	log.Printf("UJI pencarian selesai dalam %.1f detik, %d perangkat", time.Since(mulai).Seconds(), len(l))
	if peringatan != "" {
		log.Print("UJI peringatan: ", peringatan)
	}
	r := &perekam{akar: filepath.Join(folder, "uji")}
	for _, t := range l {
		log.Printf("UJI %s: V380 %v, ID diketahui %v, nama %q, port ONVIF %d, port RTSP %d, alamat gambar %v", t.IP, t.V380, t.IDPerangkat > 0, t.Nama, t.PortOnvif, t.PortRTSP, t.URL != "")
		if t.URL == "" {
			continue
		}
		c, batal := context.WithTimeout(ctx, 15*time.Second)
		p := &penulis{r: r, nama: "uji-" + strings.ReplaceAll(t.IP, ".", "-")}
		err := ambilAliran(c, t.URL, p)
		_ = p.tutup()
		habis := c.Err() != nil
		batal()
		if k := r.lihat(p.nama); k.Berkas != "" {
			i, _ := os.Stat(filepath.Join(r.akar, k.Berkas))
			log.Printf("UJI %s: terekam %.1f detik gambar, suara %v, %d KB di %s", t.IP, float64(p.akhir-tundaPTS)/90000, p.adaSuara, i.Size()>>10, k.Berkas)
		} else {
			log.Printf("UJI %s: belum ada gambar", t.IP)
		}
		if !habis && err != nil {
			log.Printf("UJI %s: %v", t.IP, err)
		}
	}
	log.Print("UJI selesai")
}
