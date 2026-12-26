package main

import (
	"errors"
	"os"
	"sync"
	"time"
)

// Buku adalah berkas catatan yang hanya ditambah. Semua yang menunggu dalam seperlima detik ditulis dan dipastikan
// sampai ke disk dalam satu kali jalan, jadi ribuan peserta yang mengirim bersamaan tidak berarti ribuan fsync.
type Buku struct {
	f      *os.File
	baik   int64 // panjang berkas yang pasti utuh
	mu     sync.Mutex
	isi    []byte
	antre  []chan error
	tutup  bool
	bangun chan struct{}
	beres  chan struct{}
}

const jedaSinkron = 200 * time.Millisecond

var errTutup = errors.New("server sedang berhenti")

func BukaBuku(nama string, ulangi func([]byte)) (*Buku, error) {
	b, err := os.ReadFile(nama)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	n := barisUtuh(b) // baris terakhir bisa terpotong kalau listrik mati
	for awal, i := 0, 0; i < n; i++ {
		if b[i] == '\n' {
			ulangi(b[awal:i])
			awal = i + 1
		}
	}
	f, err := os.OpenFile(nama, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	k := &Buku{f: f, baik: int64(n), bangun: make(chan struct{}, 1), beres: make(chan struct{})}
	if err := f.Truncate(k.baik); err != nil {
		return nil, err
	}
	go k.kerja()
	return k, nil
}

// Tambah menitipkan catatan. Dengan tunggu, hasilnya datang setelah semua titipan sampai saat ini ada di disk.
func (b *Buku) Tambah(isi []byte, tunggu bool) <-chan error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.isi = append(b.isi, isi...)
	if !tunggu {
		return nil
	}
	c := make(chan error, 1)
	if b.tutup {
		c <- errTutup
		return c
	}
	b.antre = append(b.antre, c)
	b.Bangunkan()
	return c
}

func (b *Buku) Bangunkan() {
	select {
	case b.bangun <- struct{}{}:
	default:
	}
}

func (b *Buku) kerja() {
	defer close(b.beres)
	for range b.bangun {
		if b.tulis() {
			return
		}
		time.Sleep(jedaSinkron)
	}
}

func (b *Buku) tulis() (selesai bool) {
	b.mu.Lock()
	isi, antre, tutup := b.isi, b.antre, b.tutup
	b.isi, b.antre = nil, nil
	b.mu.Unlock()
	var err error
	if len(isi) > 0 {
		if _, err = b.f.WriteAt(isi, b.baik); err == nil {
			err = b.f.Sync()
		}
		if err == nil {
			b.baik += int64(len(isi))
		} else { // dititipkan lagi, supaya percobaan berikutnya menulis semuanya
			_ = b.f.Truncate(b.baik)
			b.mu.Lock()
			b.isi = append(isi, b.isi...)
			b.mu.Unlock()
		}
	}
	for _, c := range antre {
		c <- err
	}
	return tutup
}

func (b *Buku) Tutup() error {
	b.mu.Lock()
	b.tutup = true
	b.mu.Unlock()
	b.Bangunkan()
	<-b.beres
	b.mu.Lock()
	sisa := len(b.isi)
	b.mu.Unlock()
	if err := b.f.Close(); err != nil {
		return err
	}
	if sisa > 0 {
		return errors.New("sebagian catatan belum tertulis")
	}
	return nil
}
