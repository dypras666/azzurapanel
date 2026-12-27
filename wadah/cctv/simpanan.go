package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const maksKamera = 9 // sama dengan aplikasi TV

// Kamera memakai nama isian yang sama dengan aplikasi TV, karena daftar ini dikirim apa adanya lewat konektor.
type Kamera struct {
	Nama           string `json:"name"`
	URL            string `json:"url"`
	PortOnvif      int    `json:"onvifPort"`
	BalikX         bool   `json:"flipX"`
	IDPerangkat    int64  `json:"deviceId"`
	SandiPerangkat string `json:"devicePassword"`
	Rekam          bool   `json:"rekam"`
}

// alamat memberi host dan port RTSP kamera.
func (k *Kamera) alamat() (host string, port int) {
	u, err := url.Parse(strings.TrimSpace(k.URL))
	if err != nil {
		return "", 0
	}
	port, _ = strconv.Atoi(u.Port())
	if port == 0 {
		port = 554
	}
	return u.Hostname(), port
}

// pindahKe mengganti IP kamera. Login, port, dan jalurnya tetap.
func (k *Kamera) pindahKe(ip string) {
	u, err := url.Parse(k.URL)
	if err != nil {
		return
	}
	if port := u.Port(); port != "" {
		ip = net.JoinHostPort(ip, port)
	}
	u.Host = ip
	k.URL = u.String()
}

// folderKamera memberi nama folder rekaman, dengan aturan yang sama dengan aplikasi TV.
func folderKamera(nama string) string {
	s := strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`\"/:*?<>|`, r) {
			return '_'
		}
		return r
	}, strings.TrimSpace(nama))
	if strings.Trim(s, ".") == "" {
		return "Kamera"
	}
	return s
}

type setelan struct {
	Kode   string   `json:"kode"` // kode konektor yang diketik di TV
	Kamera []Kamera `json:"kamera"`
	Sesi   string   `json:"sesi,omitempty"` // diganti untuk mengeluarkan semua perangkat yang sedang masuk
}

type simpanan struct {
	berkas string
	mu     sync.RWMutex
	isi    setelan
	ubah   chan struct{} // ditutup dan diganti tiap kali setelan berubah
}

// Tanpa huruf dan angka yang mirip (I, L, O, 0, 1), sama dengan aplikasi TV.
const hurufKode = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

func kodeBaru() string {
	out := make([]byte, 0, 8)
	for b := make([]byte, 1); len(out) < 8; {
		_, _ = rand.Read(b)
		if n := int(b[0]); n < 256/len(hurufKode)*len(hurufKode) { // sisanya dibuang supaya semua huruf sama peluangnya
			out = append(out, hurufKode[n%len(hurufKode)])
		}
	}
	return string(out)
}

func bukaSimpanan(folder string) (*simpanan, error) {
	s := &simpanan{berkas: filepath.Join(folder, "setelan.json"), ubah: make(chan struct{})}
	b, err := os.ReadFile(s.berkas)
	if err == nil {
		err = json.Unmarshal(b, &s.isi)
	} else if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if err != nil {
		return nil, err // berkas rusak tidak ditimpa: di dalamnya ada daftar kamera pemiliknya
	}
	if s.isi.Kode == "" {
		return s, s.ganti(func(x *setelan) error { x.Kode = kodeBaru(); return nil })
	}
	return s, nil
}

func (s *simpanan) lihat() setelan {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return setelan{s.isi.Kode, slices.Clone(s.isi.Kamera), s.isi.Sesi}
}

func (s *simpanan) berubah() <-chan struct{} {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.ubah
}

func (s *simpanan) ganti(f func(*setelan) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	baru := setelan{s.isi.Kode, slices.Clone(s.isi.Kamera), s.isi.Sesi}
	if err := f(&baru); err != nil {
		return err
	}
	b, err := json.MarshalIndent(baru, "", "  ")
	if err != nil {
		return err
	}
	// Ditulis ke berkas lain dulu, supaya listrik padam di tengah jalan tidak merusak daftar kamera.
	f2, err := os.OpenFile(s.berkas+".baru", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f2.Write(b)
	err = errors.Join(err, f2.Sync(), f2.Close())
	if err == nil {
		err = os.Rename(s.berkas+".baru", s.berkas)
	}
	if err != nil {
		return err
	}
	s.isi = baru
	close(s.ubah)
	s.ubah = make(chan struct{})
	return nil
}

// periksaKamera merapikan daftar dari halaman web dan menolak yang tidak bisa dipakai.
func periksaKamera(l []Kamera) error {
	if len(l) > maksKamera {
		return fmt.Errorf("kamera paling banyak %d", maksKamera)
	}
	folder := map[string]bool{}
	for i := range l {
		k := &l[i]
		k.Nama, k.URL = strings.TrimSpace(k.Nama), strings.TrimSpace(k.URL)
		if k.Nama == "" {
			k.Nama = fmt.Sprintf("Kamera %d", i+1)
		}
		if len(k.Nama) > 60 {
			return fmt.Errorf("nama kamera %d terlalu panjang", i+1)
		}
		f := strings.ToLower(folderKamera(k.Nama))
		if folder[f] {
			return fmt.Errorf("nama kamera %q dipakai dua kali, padahal nama itu jadi folder rekamannya", k.Nama)
		}
		folder[f] = true
		u, err := url.Parse(k.URL)
		if err != nil || !strings.EqualFold(u.Scheme, "rtsp") || u.Hostname() == "" || len(k.URL) > 500 || strings.ContainsAny(k.URL, " \r\n") {
			return fmt.Errorf("alamat %s harus berbentuk rtsp://nama:sandi@IP:554/jalur", k.Nama)
		}
		if k.PortOnvif < 1 || k.PortOnvif > 65535 {
			k.PortOnvif = 8899
		}
		if k.IDPerangkat < 0 || k.IDPerangkat > 0xFFFFFFFF || len(k.SandiPerangkat) > 100 {
			return fmt.Errorf("ID atau sandi perangkat %s tidak sah", k.Nama)
		}
	}
	return nil
}
