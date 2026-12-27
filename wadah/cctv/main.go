// Program cctv adalah isi plugin CCTV AzzuraPanel: mencari kamera di jaringan, merekamnya ke penyimpanan STB atau disk USB,
// dan menjadi konektor untuk aplikasi TV CCTV Online.
//
// Ia berjalan di container yang memakai jaringan STB langsung, karena pencarian kamera V380 memakai siaran UDP yang
// tidak sampai ke jaringan container biasa. Semua datanya ada di FOLDER (bawaannya /data).
package main

import (
	"cmp"
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
	_ "time/tzdata" // image-nya kosong, jadi daftar zona waktu dibawa sendiri
)

func angka(nama string, bawaan int) int {
	if n, err := strconv.Atoi(os.Getenv(nama)); err == nil && n >= 0 {
		return n
	}
	return bawaan
}

func main() {
	log.SetFlags(0)
	folder := cmp.Or(os.Getenv("FOLDER"), "/data")
	if os.Getenv("UJI") == "ya" {
		ctx, batal := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer batal()
		jalanUji(ctx, folder)
		<-ctx.Done() // tetap hidup supaya tidak dinyalakan ulang terus oleh yang menjalankannya
		return
	}
	sandi := os.Getenv("SANDI")
	if len(sandi) < 8 {
		log.Fatal("SANDI belum diisi atau terlalu pendek")
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		log.Fatal("folder data tidak bisa dibuat: ", err)
	}
	s, err := bukaSimpanan(folder)
	if err != nil {
		log.Fatal("setelan tidak bisa dibuka: ", err)
	}
	ctx, batal := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer batal()

	r := &perekam{simpan: s, akar: filepath.Join(folder, "rekaman"), hari: angka("SIMPAN_HARI", 7), maksGB: angka("MAKS_GB", 8)}
	if err := os.MkdirAll(r.akar, 0o755); err != nil {
		log.Fatal("folder rekaman tidak bisa dibuat: ", err)
	}
	k := buatKonektor(s)
	if err := k.mulai(ctx, portKonektor, portCariKonektor); err != nil {
		log.Print("konektor TV tidak menyala: ", err) // rekaman tetap jalan
	}
	go r.jalan(ctx)
	go jagaAlamat(ctx, s, r)

	w := &http.Server{Addr: ":" + cmp.Or(os.Getenv("PORT"), "8100"), Handler: buatWeb(s, r, k, sandi), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	go func() {
		<-ctx.Done()
		c, selesai := context.WithTimeout(context.Background(), 3*time.Second)
		defer selesai()
		_ = w.Shutdown(c)
	}()
	log.Print("CCTV berjalan di port ", w.Addr[1:])
	if err := w.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal(err)
	}
	r.tunggu.Wait() // berkas terakhir ditutup dulu
}
