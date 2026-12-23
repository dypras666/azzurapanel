package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestPebble menguji klien ACME dengan server uji resmi dari Let's Encrypt (https://github.com/letsencrypt/pebble).
// Jalankan pebble dan pebble-challtestsrv, lalu:
//
//	PEBBLE=https://127.0.0.1:14000/dir PEBBLE_DNS=http://127.0.0.1:8055 go test -run TestPebble .
func TestPebble(t *testing.T) {
	dir, dns := os.Getenv("PEBBLE"), os.Getenv("PEBBLE_DNS")
	if dir == "" {
		t.Skip("butuh server Pebble yang sedang jalan")
	}
	lama, klien, jedaLama := alamatACME, klienACME, jedaACME
	defer func() { alamatACME, klienACME, jedaACME = lama, klien, jedaLama }()
	alamatACME, jedaACME = dir, 200*time.Millisecond
	klienACME = &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	kirim := func(jalur string, isi any) {
		t.Helper()
		b, _ := json.Marshal(isi)
		r, err := http.Post(dns+jalur, "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
	}
	berkas := filepath.Join(t.TempDir(), "akun.json")
	kid := ""
	minta := func(host string, benar bool) (*x509.Certificate, *ecdsa.PrivateKey, error) {
		t.Helper()
		a, err := bukaACME(contextUji, berkas)
		if err != nil {
			t.Fatal(err)
		}
		if kid != "" && kid != a.kid {
			t.Error("akun yang sama harus dipakai lagi")
		}
		kid = a.kid
		k, err := buatKunciEC()
		if err != nil {
			t.Fatal(err)
		}
		nama := "_acme-challenge." + host + "."
		defer kirim("/clear-txt", map[string]string{"host": nama})
		rantai, err := a.sertifikat(contextUji, host, k, func(nilai string) error {
			if !benar {
				nilai = "salah"
			}
			kirim("/set-txt", map[string]string{"host": nama, "value": nilai})
			return nil
		}, func(string) {})
		if err != nil {
			return nil, nil, err
		}
		b, sisa := pem.Decode(rantai)
		if b == nil || len(bytes.TrimSpace(sisa)) == 0 {
			t.Fatalf("rantai sertifikat tidak lengkap: %s", rantai)
		}
		x, err := x509.ParseCertificate(b.Bytes)
		if err != nil {
			t.Fatal(err)
		}
		return x, k, nil
	}
	for i, host := range []string{"stb.contoh-pebble.com", "stb.contoh-pebble.com", "lain.contoh-pebble.com"} {
		x, k, err := minta(host, true)
		if err != nil {
			t.Fatalf("%d: %v", i, artikanACME(err))
		}
		if x.VerifyHostname(host) != nil || !k.PublicKey.Equal(x.PublicKey) || time.Until(x.NotAfter) < 80*24*time.Hour {
			t.Errorf("%d: %v %v", i, x.DNSNames, x.NotAfter)
		}
	}
	if _, _, err := minta("bukti-salah.contoh-pebble.com", false); !errors.Is(err, errBukti) {
		t.Errorf("bukti salah harus dikenali supaya dicoba lagi: %v", err)
	}
	_, _, err := minta("terlarang.contoh.com", true)
	if statusGalat(artikanACME(err)) != 400 {
		t.Errorf("nama yang ditolak: %v", artikanACME(err))
	}
	t.Log("penolakan dijelaskan sebagai:", artikanACME(err))
}
