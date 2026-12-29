package main

import (
	"context"
	"errors"
	"log"
	"math/rand/v2"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"
)

const maksAntre = 8

var (
	errPenuh      = errors.New("antreannya penuh, coba lagi sebentar")
	errTeks       = errors.New("tidak ada yang bisa dibacakan")
	errSuaraAsing = errors.New("suara itu tidak ada")
)

// mutu mengatur berapa langkah yang dipakai. Angkanya dipilih dengan membandingkan hasilnya dengan ucapan 16 langkah.
type mutu struct {
	langkah, terarah int
	pangkat          float32
}

var daftarMutu = map[int]mutu{1: {2, 1, 2.2}, 2: {3, 1, 1.5}, 3: {4, 2, 1.8}}

// juru membuat satu ucapan pada satu waktu. Mesinnya dinyalakan saat dipakai, dan ditutup kalau lama menganggur.
type juru struct {
	folder string
	jalur  int
	tidur  time.Duration // 0 berarti selalu siap
	bahasa string
	kamus  *kamus
	gaya   map[string]*gaya

	giliran sync.Mutex
	antre   atomic.Int32
	mesin   *mesin
	jaga    *time.Timer
	nyala   atomic.Bool
}

func bukaJuru(folder string, jalur int, tidur time.Duration, bahasa string) (*juru, error) {
	k, err := bukaKamus(folder)
	if err != nil {
		return nil, err
	}
	g, err := bukaGaya(folder)
	if err != nil {
		return nil, err
	}
	return &juru{folder: folder, jalur: jalur, tidur: tidur, bahasa: bahasa, kamus: k, gaya: g}, nil
}

func (j *juru) nyalakan() error { // giliran sudah dipegang
	if j.mesin != nil {
		return nil
	}
	t := time.Now()
	m, err := bukaMesin(j.folder, j.jalur)
	if err != nil {
		return err
	}
	j.mesin = m
	j.nyala.Store(true)
	log.Printf("mesin suara siap dalam %.1f detik", time.Since(t).Seconds())
	return nil
}

func (j *juru) siapkan() error {
	j.giliran.Lock()
	defer j.giliran.Unlock()
	return j.nyalakan()
}

func (j *juru) tutup() {
	j.giliran.Lock()
	defer j.giliran.Unlock()
	if j.mesin != nil {
		j.mesin.tutup()
		j.mesin = nil
		j.nyala.Store(false)
	}
}

func (j *juru) bicara(ctx context.Context, teks, suara string, mt mutu, cepat float32) ([]byte, error) {
	g := j.gaya[suara]
	if g == nil {
		return nil, errSuaraAsing
	}
	bagian := j.kamus.potong(teks)
	if len(bagian) == 0 {
		return nil, errTeks
	}
	if j.antre.Add(1) > maksAntre {
		j.antre.Add(-1)
		return nil, errPenuh
	}
	defer j.antre.Add(-1)
	j.giliran.Lock()
	defer j.giliran.Unlock()
	if err := ctx.Err(); err != nil { // yang meminta sudah pergi selagi antre
		return nil, err
	}
	if j.jaga != nil {
		j.jaga.Stop()
	}
	if err := j.nyalakan(); err != nil {
		return nil, err
	}
	m := j.mesin
	m.batal(false)
	sudah := make(chan struct{})
	lepas := context.AfterFunc(ctx, func() { m.batal(true); close(sudah) })
	defer func() {
		if !lepas() {
			<-sudah // supaya tanda batalnya tidak mengenai ucapan berikutnya
		}
		if j.tidur > 0 {
			j.jaga = time.AfterFunc(j.tidur, j.tutup)
		}
	}()
	var l [][]float32
	for _, b := range bagian {
		x, err := m.ucap(j.kamus.huruf(b, j.bahasa), g, mt, cepat, rand.Uint64())
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			return nil, err
		}
		l = append(l, x)
	}
	b := buatWAV(l)
	l = nil
	debug.FreeOSMemory() // audio satu menit saja sudah belasan MB
	return b, nil
}

func jalurBawaan() int { return min(4, runtime.NumCPU()) }
