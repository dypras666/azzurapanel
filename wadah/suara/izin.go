package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
)

// capIzin menandatangani izin dengan sandi yang hanya diketahui panel dan program ini. Panel membuat izin masuknya
// dengan cara yang sama, lihat izinMasuk di panel/plugin.go.
func capIzin(sandi, jenis, isi string) string {
	h := hmac.New(sha256.New, []byte(sandi))
	h.Write([]byte(jenis + "|" + isi))
	return hex.EncodeToString(h.Sum(nil))
}

func buatIzin(sandi, jenis string, lama time.Duration) string {
	acak := make([]byte, 16)
	_, _ = rand.Read(acak)
	isi := strconv.FormatInt(time.Now().Add(lama).Unix(), 10) + "." + hex.EncodeToString(acak)
	return isi + "." + capIzin(sandi, jenis, isi)
}

// periksaIzin mengembalikan kapan izinnya berakhir. Izinnya berbentuk waktu.acak.cap.
func periksaIzin(sandi, jenis, izin string) (time.Time, bool) {
	i := strings.LastIndexByte(izin, '.')
	if i < 0 || !hmac.Equal([]byte(capIzin(sandi, jenis, izin[:i])), []byte(izin[i+1:])) {
		return time.Time{}, false
	}
	detik, _, _ := strings.Cut(izin[:i], ".")
	n, err := strconv.ParseInt(detik, 10, 64)
	habis := time.Unix(n, 0)
	return habis, err == nil && time.Now().Before(habis)
}
