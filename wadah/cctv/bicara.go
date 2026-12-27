package main

import (
	"context"
	"crypto/aes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strconv"
	"sync"
	"time"
)

// Bicara ke speaker kamera V380 lewat protokol tertutupnya, sama dengan Intercom.kt di aplikasi TV: login untuk mendapat
// kunci sesi, buka sambungan suara, lalu kirim blok IMA-ADPCM 8 kHz dengan irama tetap.
const (
	portBicara   = 8800
	sampelBlok   = 505
	iramaBlok    = sampelBlok * time.Second / 8000
	maksAntreBlk = 12 // lebih tertinggal dari ini, suara lama dibuang
	puncakSuara  = 10000
	batasDerau   = 500
	lantaiSuara  = 2500
)

type bicara struct {
	c     net.Conn
	kunci []byte // kosong untuk firmware lama yang tidak menyandi suaranya

	mu    sync.Mutex
	sisa  []int16
	antre [][]int16
	olah  olahSuara
}

func sandiECB(kunci, isi []byte) []byte {
	b, err := aes.NewCipher(kunci)
	if err != nil {
		panic(err) // panjang kuncinya selalu 16
	}
	out := make([]byte, len(isi))
	for i := 0; i < len(isi); i += aes.BlockSize {
		b.Encrypt(out[i:], isi[i:])
	}
	return out
}

func paketLogin(id int64, pengguna, sandi string) []byte {
	b := make([]byte, 520)
	le := binary.LittleEndian
	le.PutUint32(b, 1167)
	le.PutUint32(b[4:], 120)
	b[8] = 31
	le.PutUint32(b[9:], 1)
	le.PutUint32(b[13:], uint32(id))
	copy(b[49:81], pengguna)
	garam := acak(16)
	for i := range garam {
		garam[i] = 'a' + garam[i]%26
	}
	isi := make([]byte, 48)
	copy(isi, sandi)
	copy(b[81:], garam)
	copy(b[97:], sandiECB(garam, sandiECB([]byte("macrovideo+*#!^@"), isi)))
	return b
}

func sambungBicara(ctx context.Context, host string, port int, id int64, sandi string) (*bicara, error) {
	if id == 0 {
		return nil, errors.New("isi ID dan sandi perangkat V380 di Setelan lain dulu")
	}
	d, alamat := net.Dialer{Timeout: 5 * time.Second}, net.JoinHostPort(host, strconv.Itoa(port))
	var kunci []byte
	versi := 0
	for _, pengguna := range []string{strconv.FormatInt(id, 10), "admin"} {
		c, err := d.DialContext(ctx, "tcp", alamat)
		if err != nil {
			return nil, errors.New("kamera tidak menjawab di port bicara")
		}
		_ = c.SetDeadline(time.Now().Add(5 * time.Second))
		b := make([]byte, 1024)
		n := 0
		if _, err = c.Write(paketLogin(id, pengguna, sandi)); err == nil {
			n, _ = io.ReadAtLeast(c, b, 17)
		}
		c.Close()
		if n < 17 {
			continue
		}
		switch binary.LittleEndian.Uint32(b[4:]) {
		case 1001:
			versi, kunci = int(b[12]), b[13:17]
		case 1012:
			return nil, errors.New("sandi perangkat V380 salah")
		case 1018:
			return nil, errors.New("ID perangkat V380 salah")
		}
		if kunci != nil {
			break
		}
	}
	if kunci == nil {
		return nil, errors.New("kamera menolak ID atau sandi perangkat")
	}
	c, err := d.DialContext(ctx, "tcp", alamat)
	if err != nil {
		return nil, errors.New("kamera tidak menjawab di port bicara")
	}
	h := make([]byte, 85)
	binary.LittleEndian.PutUint32(h, 0x179)
	binary.LittleEndian.PutUint32(h[4:], uint32(id))
	copy(h[8:], kunci)
	_ = c.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write(h); err != nil {
		c.Close()
		return nil, errors.New("sambungan bicara ke kamera terputus")
	}
	t := &bicara{c: c}
	if versi > 30 {
		t.kunci = binary.LittleEndian.AppendUint64(append([]byte{}, kunci...), 0x618123462C14795C)
		t.kunci = binary.LittleEndian.AppendUint32(t.kunci, 0x82800DF0)
	}
	go io.Copy(io.Discard, c) // jawaban kamera tidak dipakai
	return t, nil
}

// masukkan menerima suara mikrofon 8 kHz.
func (t *bicara) masukkan(pcm []int16) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.sisa = append(t.sisa, pcm...)
	for len(t.sisa) >= sampelBlok {
		b := append([]int16{}, t.sisa[:sampelBlok]...)
		t.sisa = append(t.sisa[:0], t.sisa[sampelBlok:]...)
		t.olah.blok(b)
		t.antre = append(t.antre, b)
	}
	if n := len(t.antre) - maksAntreBlk; n > 0 {
		t.antre = t.antre[n:]
	}
}

// habis mengosongkan sisa ucapan yang belum genap satu blok, dipanggil saat tombol bicara dilepas.
func (t *bicara) habis() { t.masukkan(make([]int16, sampelBlok)) }

// jalan mengirim blok dengan irama tetap sampai ctx selesai atau kamera putus. Kamera memutar apa adanya, jadi antrean
// yang kosong diisi hening.
func (t *bicara) jalan(ctx context.Context) error {
	defer t.c.Close()
	kepala := []byte{0xB4, 0, 0, 0, 1, 0, 0x16, 0, 0, 0, 0, 0, 0, 0, 1, 0}
	var sandi ima
	hening, tampung := make([]int16, sampelBlok), true
	berikut := time.Now().Add(400 * time.Millisecond) // kamera butuh jeda setelah salam pembuka
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Until(berikut)):
		}
		if berikut = berikut.Add(iramaBlok); time.Since(berikut) > 500*time.Millisecond {
			berikut = time.Now()
		}
		pcm := hening
		t.mu.Lock()
		if len(t.antre) >= 3 { // jaringan datang bergelombang, jadi ditampung sebentar dulu
			tampung = false
		}
		if len(t.antre) == 0 {
			tampung = true
		} else if !tampung {
			pcm, t.antre = t.antre[0], t.antre[1:]
		}
		t.mu.Unlock()
		isi := sandi.blok(pcm)
		if t.kunci != nil {
			isi = sandiECB(t.kunci, isi)
		}
		kepala[15]++
		_ = t.c.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if _, err := t.c.Write(append(kepala[:16:16], isi...)); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return errors.New("sambungan bicara ke kamera terputus")
		}
	}
}

// olahSuara membuang dengung rendah, meratakan volume ke puncak yang tidak memecahkan speaker kamera, dan menutup derau.
type olahSuara struct {
	x1, y1, x2, y2, puncak, kuat float64
	tahan                        int
}

func (o *olahSuara) blok(pcm []int16) {
	keras := 0.0
	for i, v := range pcm {
		x := float64(v)
		o.y1 = x - o.x1 + 0.875*o.y1
		o.x1 = x
		o.y2 = o.y1 - o.x2 + 0.875*o.y2
		o.x2 = o.y1
		b := max(o.y2, -o.y2)
		o.puncak = max(b, o.puncak*0.99985)
		pcm[i] = int16(min(max(o.y2*puncakSuara/max(o.puncak, lantaiSuara), -32767), 32767))
		keras = max(keras, b)
	}
	if keras >= batasDerau {
		o.tahan = 8
	} else if o.tahan > 0 {
		o.tahan--
	}
	tuju := 0.0
	if o.tahan > 0 {
		tuju = 1
	}
	langkah := (tuju - o.kuat) / float64(len(pcm)) // naik turun bertahap, potongan mendadak terdengar kresek
	for i := range pcm {
		o.kuat += langkah
		pcm[i] = int16(float64(pcm[i]) * o.kuat)
	}
	o.kuat = tuju
}

type ima struct{ kira, indeks int }

var indeksIMA = [8]int{-1, -1, -1, -1, 2, 4, 6, 8}

var langkahIMA = [89]int{7, 8, 9, 10, 11, 12, 13, 14, 16, 17, 19, 21, 23, 25, 28, 31, 34, 37, 41, 45, 50, 55, 60, 66, 73, 80, 88, 97, 107, 118, 130, 143,
	157, 173, 190, 209, 230, 253, 279, 307, 337, 371, 408, 449, 494, 544, 598, 658, 724, 796, 876, 963, 1060, 1166, 1282, 1411, 1552, 1707, 1878, 2066, 2272,
	2499, 2749, 3024, 3327, 3660, 4026, 4428, 4871, 5358, 5894, 6484, 7132, 7845, 8630, 9493, 10442, 11487, 12635, 13899, 15289, 16818, 18500, 20350, 22385,
	24623, 27086, 29794, 32767}

func (a *ima) satu(s int16) byte {
	beda, v := int(s)-a.kira, 0
	if beda < 0 {
		v, beda = 8, -beda
	}
	l := langkahIMA[a.indeks]
	d := l >> 3
	for b := 4; b > 0; b >>= 1 {
		if beda > l {
			v |= b
			beda -= l
			d += l
		}
		l >>= 1
	}
	if v&8 != 0 {
		d = -d
	}
	a.kira = min(max(a.kira+d, -32768), 32767)
	a.indeks = min(max(a.indeks+indeksIMA[v&7], 0), 88)
	return byte(v)
}

// blok menyandi 505 sampel menjadi 256 byte: kepala 4 byte yang membawa sampel pertama, lalu dua sampel per byte.
func (a *ima) blok(pcm []int16) []byte {
	a.kira = int(pcm[0])
	b := append(make([]byte, 0, 256), byte(pcm[0]), byte(uint16(pcm[0])>>8), byte(a.indeks), 0)
	for i := 1; i < sampelBlok; i += 2 {
		rendah := a.satu(pcm[i])
		b = append(b, a.satu(pcm[i+1])<<4|rendah)
	}
	return b
}
