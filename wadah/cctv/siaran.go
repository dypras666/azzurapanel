package main

import (
	"context"
	"sync"
)

// pusat membagi satu sambungan kamera untuk perekam dan semua penonton di browser, karena kamera murah hanya kuat
// melayani beberapa sambungan. Nilai kosongnya siap dipakai.
type pusat struct {
	mu     sync.Mutex
	sumber map[string]*sumber // menurut alamat RTSP
}

type sumber struct {
	mu        sync.Mutex // dipegang selama meneruskan, jadi setelah keluar tidak ada lagi panggilan ke pelanggan
	ikut      map[*pelanggan]bool
	sudahSiap bool
	asc       []byte
	jam       int
	batal     context.CancelFunc
}

type pelanggan struct {
	ke    penerima
	beres chan error
}

// ambil sama dengan ambilAliran, tetapi menumpang sambungan yang sudah ada kalau kameranya sedang ditonton atau direkam.
func (p *pusat) ambil(ctx context.Context, alamat string, ke penerima) error {
	l := &pelanggan{ke, make(chan error, 1)}
	p.mu.Lock()
	s := p.sumber[alamat]
	if s == nil {
		c, batal := context.WithCancel(context.Background())
		s = &sumber{ikut: map[*pelanggan]bool{}, batal: batal}
		if p.sumber == nil {
			p.sumber = map[string]*sumber{}
		}
		p.sumber[alamat] = s
		go p.jalankan(c, alamat, s)
	}
	s.mu.Lock()
	s.ikut[l] = true
	if s.sudahSiap {
		ke.siap(s.asc, s.jam)
	}
	s.mu.Unlock()
	p.mu.Unlock()

	var err error
	select {
	case err = <-l.beres:
	case <-ctx.Done():
		err = ctx.Err()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.ikut, l)
	if len(s.ikut) == 0 {
		if p.sumber[alamat] == s {
			delete(p.sumber, alamat)
		}
		s.batal()
	}
	return err
}

func (p *pusat) jalankan(ctx context.Context, alamat string, s *sumber) {
	defer s.batal()
	err := ambilAliran(ctx, alamat, s)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sumber[alamat] == s {
		delete(p.sumber, alamat)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for l := range s.ikut {
		l.beres <- err
		delete(s.ikut, l)
	}
}

func (s *sumber) semua(f func(penerima) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for l := range s.ikut {
		if err := f(l.ke); err != nil { // satu pelanggan yang gagal tidak memutus yang lain
			l.beres <- err
			delete(s.ikut, l)
		}
	}
}

func (s *sumber) siap(asc []byte, jam int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sudahSiap, s.asc, s.jam = true, asc, jam
	for l := range s.ikut {
		l.ke.siap(asc, jam)
	}
}

func (s *sumber) video(isi []byte, kunci bool, ts uint32) error {
	s.semua(func(p penerima) error { return p.video(isi, kunci, ts) })
	return nil
}

func (s *sumber) audio(isi []byte, ts uint32) error {
	s.semua(func(p penerima) error { return p.audio(isi, ts) })
	return nil
}
