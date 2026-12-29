// Program suara adalah isi plugin Suara AzzuraPanel: mengubah teks menjadi ucapan di STB sendiri, tanpa internet.
//
// Modelnya Supertonic 3 versi ringkas, dijalankan dengan ONNX Runtime yang dimuat saat program mulai (lihat mesin.c).
package main

import (
	"cmp"
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

func angka(nama string, bawaan int) int {
	if n, err := strconv.Atoi(os.Getenv(nama)); err == nil && n > 0 {
		return n
	}
	return bawaan
}

func main() {
	log.SetFlags(0)
	folder := cmp.Or(os.Getenv("FOLDER"), "/data")
	tidur := 10 * time.Minute
	if os.Getenv("SELALU_SIAP") == "ya" {
		tidur = 0
	}
	_ = syscall.Setpriority(syscall.PRIO_PROCESS, 0, 5) // mengalah pada aplikasi lain di STB
	if err := muatPustaka(cmp.Or(os.Getenv("PUSTAKA"), "/libonnxruntime.so.1")); err != nil {
		log.Fatal("ONNX Runtime tidak bisa dimuat: ", err)
	}
	j, err := bukaJuru(cmp.Or(os.Getenv("MODEL"), "/model"), angka("JALUR", jalurBawaan()), tidur, cmp.Or(os.Getenv("BAHASA"), "id"))
	if err != nil {
		log.Fatal("model suara tidak bisa dibuka: ", err)
	}
	if len(os.Args) > 1 && os.Args[1] == "ukur" {
		ukur(j)
		return
	}
	sandi := os.Getenv("SANDI")
	if len(sandi) < 8 {
		log.Fatal("SANDI belum diisi atau terlalu pendek")
	}
	s, err := buatLayanan(j, folder, sandi, cmp.Or(os.Getenv("SUARA"), "F1"), angka("MUTU", 2))
	if err != nil {
		log.Fatal(err)
	}
	if tidur == 0 {
		if err := j.siapkan(); err != nil {
			log.Fatal("mesin suara tidak bisa dibuka: ", err)
		}
	}
	ctx, batal := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer batal()
	w := &http.Server{Addr: ":" + cmp.Or(os.Getenv("PORT"), "8798"), Handler: s.buatWeb(), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute}
	go func() {
		<-ctx.Done()
		c, selesai := context.WithTimeout(context.Background(), 3*time.Second)
		defer selesai()
		_ = w.Shutdown(c)
	}()
	log.Print("Suara berjalan di port ", w.Addr[1:])
	if err := w.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
