package main

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"os"
	"regexp"
	"time"
)

// ukur menunjukkan kecepatan dan RAM di perangkat ini: suara ukur. Kalau UKUR_KE diisi, audionya disimpan di folder itu.
func ukur(j *juru) {
	t := time.Now()
	if err := j.siapkan(); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("muat %.1f dtk, %s\n", time.Since(t).Seconds(), ram())
	for i, teks := range []string{
		"Halo Rian, makasih udah mampir ya.",
		"Hai Nadia, gue bacain kartunya sekarang. Pelan-pelan aja, nggak usah buru-buru ambil keputusan.",
		"Kartu lo The Star. Artinya ada harapan baru, tapi lo tetap harus jalan pelan dan jujur sama diri sendiri soal apa yang lo mau.",
	} {
		t := time.Now()
		b, err := j.bicara(context.Background(), teks, "F1", daftarMutu[angka("MUTU", 2)], 1.1)
		if err != nil {
			log.Fatal(err)
		}
		d, a := time.Since(t).Seconds(), float64(len(b)-44)/2/hz
		fmt.Printf("suara %.1f, dibuat %.1f dtk, %.2fx, %s\n", a, d, d/a, ram())
		if f := os.Getenv("UKUR_KE"); f != "" {
			if err := os.WriteFile(fmt.Sprintf("%s/%d.wav", f, i+1), b, 0o644); err != nil {
				log.Fatal(err)
			}
		}
	}
	j.tutup()
	fmt.Println("ditutup,", ram())
}

var barisRAM = regexp.MustCompile(`(?m)^(RssAnon|RssFile|VmHWM):\s+(\d+) kB`)

// ram membaca RAM milik program sendiri (RssAnon) dan berkas model yang sedang singgah di RAM (RssFile, bisa dilepas Linux kapan saja).
func ram() string {
	b, _ := os.ReadFile("/proc/self/status")
	s := ""
	for _, x := range barisRAM.FindAllStringSubmatch(string(b), -1) {
		var n int
		_, _ = fmt.Sscan(x[2], &n)
		s += fmt.Sprintf("%s %d MB ", x[1], n/1024)
	}
	return cmp.Or(s, "RAM tidak terbaca")
}
