package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"
)

const (
	maksPenonton = 3 * maksKamera // tiga perangkat yang menggabung semua kamera. Kameranya sendiri tetap satu sambungan, lihat pusat
	antrePenuh   = 120            // potongan yang menunggu dikirim. Lebih dari ini penontonnya dianggap tertinggal
	lamaDiamMik  = 30 * time.Second
)

// langsung melayani satu penonton di browser lewat satu WebSocket. Ke browser: teks JSON berisi kabar, dan biner berisi
// potongan fMP4. Dari browser: teks {"gerak":"kiri"} atau {"bicara":true}, dan biner berisi suara mikrofon 16 bit 8 kHz.
type langsung struct {
	s     *simpanan
	pusat *pusat
	slot  chan struct{}
	port  int // port bicara kamera, diganti saat uji

	mu     sync.Mutex
	bicara map[string]bool // kamera yang sedang dipakai bicara
}

func buatLangsung(s *simpanan, p *pusat) *langsung {
	return &langsung{s: s, pusat: p, slot: make(chan struct{}, maksPenonton), port: portBicara, bicara: map[string]bool{}}
}

type pesanWS struct {
	jenis byte
	isi   []byte
}

func (l *langsung) ServeHTTP(w http.ResponseWriter, q *http.Request) {
	kamera := l.s.lihat().Kamera
	i := slices.IndexFunc(kamera, func(k Kamera) bool { return k.Nama == q.FormValue("kamera") })
	if i < 0 {
		tolak(w, 404, "kamera itu tidak ada")
		return
	}
	select {
	case l.slot <- struct{}{}:
		defer func() { <-l.slot }()
	default:
		tolak(w, 503, "terlalu banyak yang menonton")
		return
	}
	c, err := terimaWS(w, q)
	if err != nil {
		return
	}
	ctx, batal := context.WithCancel(context.Background())
	var kerja sync.WaitGroup
	defer func() { batal(); kerja.Wait() }() // sambungannya ditutup penulis, setelah kabar terakhir terkirim

	antre := make(chan pesanWS, antrePenuh+40)
	taruh := func(p pesanWS) error {
		select {
		case antre <- p:
			return nil
		default:
			return errors.New("sambungan penonton terlalu lambat")
		}
	}
	kabar := func(isi map[string]any) {
		b, _ := json.Marshal(isi)
		_ = taruh(pesanWS{wsTeks, b})
	}
	kerja.Go(func() { // penulis
		defer batal()
		defer c.c.Close()
		denyut := time.NewTicker(20 * time.Second)
		defer denyut.Stop()
		for {
			select {
			case <-ctx.Done():
				for { // kabar terakhir, misalnya alasan putus, tetap dikirim
					select {
					case p := <-antre:
						if p.jenis == wsTeks && c.kirim(p.jenis, p.isi) != nil {
							return
						}
					default:
						_ = c.kirim(wsTutup, nil)
						return
					}
				}
			case p := <-antre:
				if c.kirim(p.jenis, p.isi) != nil {
					return
				}
			case <-denyut.C:
				if c.kirim(wsPing, nil) != nil {
					return
				}
			}
		}
	})
	kerja.Go(func() { defer batal(); l.dengar(ctx, c, kamera[i], kabar) })

	m := &mp4Muxer{
		mulai: func(codec string, awal []byte) error {
			kabar(map[string]any{"codec": codec})
			return taruh(pesanWS{wsBiner, awal})
		},
		potong: func(isi []byte) error { return taruh(pesanWS{wsBiner, isi}) },
		sesak: func(kunci bool) bool {
			return len(antre) > antrePenuh || !kunci && len(antre) > antrePenuh*3/4
		},
	}
	if err := l.pusat.ambil(ctx, kamera[i].URL, m); ctx.Err() == nil {
		kabar(map[string]any{"galat": err.Error()})
	}
}

// dengar melayani perintah dan suara dari browser sampai sambungannya putus.
func (l *langsung) dengar(ctx context.Context, c *ws, k Kamera, kabar func(map[string]any)) {
	ctx, batal := context.WithCancel(ctx)
	var kerja sync.WaitGroup
	defer func() { batal(); kerja.Wait() }()
	gerak := make(chan string, 16)
	kerja.Go(func() { layaniGerak(ctx, k, gerak, func(err error) { kabar(map[string]any{"gerak": err.Error()}) }) })
	mik := make(chan pesanWS, 64)
	kerja.Go(func() { l.layaniBicara(ctx, k, mik, kabar) })
	for {
		jenis, isi, err := c.baca()
		if err != nil {
			return
		}
		var p struct {
			Gerak  string `json:"gerak"`
			Bicara *bool  `json:"bicara"`
		}
		if jenis == wsTeks && json.Unmarshal(isi, &p) == nil && p.Gerak != "" {
			select {
			case gerak <- p.Gerak:
			case <-ctx.Done():
				return
			}
			continue
		}
		if jenis == wsTeks {
			if p.Bicara == nil {
				continue
			}
			if isi = nil; *p.Bicara {
				isi = []byte{1}
			}
			select {
			case mik <- pesanWS{wsTeks, isi}:
			case <-ctx.Done():
				return
			}
			continue
		}
		select {
		case mik <- pesanWS{wsBiner, isi}:
		default: // masih menyambung ke kamera, suara lama tidak berguna
		}
	}
}

// layaniBicara menyambung ke speaker kamera saat tombol bicara pertama ditekan, dan melepasnya setelah lama tidak dipakai.
func (l *langsung) layaniBicara(ctx context.Context, k Kamera, masuk <-chan pesanWS, kabar func(map[string]any)) {
	var t *bicara
	var putus chan error
	batal := func() {}
	lepas := func() {
		if t != nil {
			batal()
			<-putus
			l.mu.Lock()
			delete(l.bicara, k.URL)
			l.mu.Unlock()
			t = nil
		}
	}
	defer lepas()
	gagal := func(err error) { kabar(map[string]any{"bicara": "gagal", "pesan": err.Error()}) }
	diam := time.NewTimer(lamaDiamMik)
	for {
		select {
		case <-ctx.Done():
			return
		case <-diam.C:
			lepas()
		case err := <-putus:
			putus <- err // lepas ikut menunggunya
			lepas()
			putus = nil
			if err != nil {
				gagal(err)
			}
		case p := <-masuk:
			diam.Reset(lamaDiamMik)
			if p.jenis == wsBiner {
				if t != nil {
					pcm := make([]int16, len(p.isi)/2)
					for i := range pcm {
						pcm[i] = int16(binary.LittleEndian.Uint16(p.isi[2*i:]))
					}
					t.masukkan(pcm)
				}
				continue
			}
			if p.isi == nil {
				if t != nil {
					t.habis()
				}
				continue
			}
			if t == nil {
				l.mu.Lock()
				dipakai := l.bicara[k.URL]
				l.bicara[k.URL] = true
				l.mu.Unlock()
				if dipakai {
					gagal(errors.New("kamera sedang dipakai bicara dari perangkat lain"))
					continue
				}
				host, _ := k.alamat()
				b, err := sambungBicara(ctx, host, l.port, k.IDPerangkat, k.SandiPerangkat)
				if err != nil {
					l.mu.Lock()
					delete(l.bicara, k.URL)
					l.mu.Unlock()
					gagal(err)
					continue
				}
				c, henti := context.WithCancel(ctx)
				batal = henti
				t, putus = b, make(chan error, 1)
				go func(ke chan error) { ke <- b.jalan(c) }(putus)
			}
			kabar(map[string]any{"bicara": "siap"})
		}
	}
}
