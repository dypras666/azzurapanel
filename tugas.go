package main

import (
	"context"
	"encoding/hex"
	"fmt"
	"math"
	"sync"
	"time"
)

// Tugas adalah pekerjaan yang butuh waktu, misalnya mengunduh image atau mencadangkan database.
type Tugas struct {
	ID      string     `json:"id"`
	Judul   string     `json:"judul"`
	Keadaan string     `json:"keadaan"` // antre, jalan, selesai, gagal
	Pesan   []string   `json:"pesan"`   // baris kemajuan terakhir
	Mulai   time.Time  `json:"mulai"`
	Selesai *time.Time `json:"selesai,omitempty"`
	Hasil   any        `json:"hasil,omitempty"`
	Galat   string     `json:"galat,omitempty"`
}

type kerja struct {
	Tugas
	beres chan struct{}
}

type antreTugas struct {
	mu   sync.Mutex
	isi  []*kerja
	slot chan struct{} // yang boleh berjalan bersamaan, supaya STB tidak kewalahan
}

const (
	maksTugasHidup  = 10
	maksTugasSimpan = 40
	maksPesanTugas  = 40
)

func buatAntre() *antreTugas { return &antreTugas{slot: make(chan struct{}, 2)} }

func (k *kerja) salin() *Tugas {
	t := k.Tugas
	t.Pesan = append([]string{}, k.Pesan...)
	return &t
}

// Mulai menjalankan f di latar belakang. Menutup browser tidak menghentikannya.
func (q *antreTugas) Mulai(judul string, batas time.Duration, f func(ctx context.Context, lapor func(string)) (any, error)) (*Tugas, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	hidup, simpan := 0, []*kerja{}
	for _, k := range q.isi {
		if k.Selesai == nil {
			hidup++
		}
	}
	if hidup >= maksTugasHidup {
		return nil, galat(429, "masih ada %d tugas yang berjalan, tunggu sampai ada yang selesai", hidup)
	}
	buang := len(q.isi) - maksTugasSimpan + 1
	for _, k := range q.isi {
		if buang > 0 && k.Selesai != nil {
			buang--
			continue
		}
		simpan = append(simpan, k)
	}
	k := &kerja{Tugas: Tugas{ID: hex.EncodeToString(acak(6)), Judul: judul, Keadaan: "antre", Pesan: []string{}, Mulai: time.Now()}, beres: make(chan struct{})}
	q.isi = append(simpan, k)
	go q.kerjakan(k, batas, f)
	return k.salin(), nil
}

func (q *antreTugas) kerjakan(k *kerja, batas time.Duration, f func(context.Context, func(string)) (any, error)) {
	q.slot <- struct{}{}
	defer func() { <-q.slot }()
	q.mu.Lock()
	k.Keadaan = "jalan"
	q.mu.Unlock()
	ctx, batal := context.WithTimeout(context.Background(), batas)
	defer batal()
	lapor := func(s string) {
		q.mu.Lock()
		defer q.mu.Unlock()
		if n := len(k.Pesan); n > 0 && k.Pesan[n-1] == s {
			return
		}
		k.Pesan = append(k.Pesan, s)
		if n := len(k.Pesan) - maksPesanTugas; n > 0 {
			k.Pesan = append([]string{}, k.Pesan[n:]...)
		}
	}
	var hasil any
	var err error
	func() {
		defer func() {
			if x := recover(); x != nil {
				err = fmt.Errorf("tugas berhenti karena kesalahan di dalam panel: %v", x)
			}
		}()
		hasil, err = f(ctx, lapor)
	}()
	if err != nil && ctx.Err() == context.DeadlineExceeded {
		err = galat(504, "melewati batas waktu %s", batas)
	}
	q.mu.Lock()
	kini := time.Now()
	k.Selesai = &kini
	if err != nil {
		k.Keadaan, k.Galat = "gagal", err.Error()
	} else {
		k.Keadaan, k.Hasil = "selesai", hasil
	}
	q.mu.Unlock()
	close(k.beres)
}

func (q *antreTugas) cari(id string) *kerja {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, k := range q.isi {
		if k.ID == id {
			return k
		}
	}
	return nil
}

func (q *antreTugas) Lihat(id string) (*Tugas, error) {
	k := q.cari(id)
	if k == nil {
		return nil, galat(404, "tugas %s tidak ada, mungkin sudah lama selesai", id)
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	return k.salin(), nil
}

// Tunggu menahan sampai tugas selesai atau waktunya habis, lalu memberi keadaan terakhirnya.
func (q *antreTugas) Tunggu(ctx context.Context, id string, lama time.Duration) (*Tugas, error) {
	if k := q.cari(id); k != nil {
		j := time.NewTimer(lama)
		defer j.Stop()
		select {
		case <-k.beres:
		case <-j.C:
		case <-ctx.Done():
		}
	}
	return q.Lihat(id)
}

func (q *antreTugas) Daftar() []*Tugas {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := []*Tugas{}
	for i := len(q.isi) - 1; i >= 0; i-- {
		out = append(out, q.isi[i].salin())
	}
	return out
}

// ---- grafik pemakaian ----

const jedaTitik = 10 * time.Second

type titik struct {
	t                           int64
	cpu, ram, suhu, turun, naik float64
}

// Grafik menyimpan pemakaian di memori saja, supaya tidak menulis terus ke microSD:
// satu jam terakhir tiap 10 detik, dan 24 jam terakhir tiap 5 menit.
type Grafik struct {
	mu   sync.Mutex
	jam  []titik
	hari []titik
	kump []titik
}

func (g *Grafik) Tambah(r *Ringkasan) {
	x := titik{t: r.Waktu.Unix(), cpu: r.CPU.Persen, ram: r.RAM.Persen, suhu: r.CPU.Suhu}
	for _, j := range r.Jaringan {
		x.turun += j.Turun
		x.naik += j.Naik
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.jam = geser(g.jam, x, 360)
	if g.kump = append(g.kump, x); len(g.kump) >= 30 {
		g.hari = geser(g.hari, rata(g.kump), 288)
		g.kump = g.kump[:0]
	}
}

func geser(l []titik, x titik, maks int) []titik {
	if l = append(l, x); len(l) > maks {
		copy(l, l[len(l)-maks:])
		l = l[:maks]
	}
	return l
}

func rata(l []titik) titik {
	var x titik
	n := float64(len(l))
	for _, y := range l {
		x.cpu += y.cpu / n
		x.ram += y.ram / n
		x.suhu += y.suhu / n
		x.turun += y.turun / n
		x.naik += y.naik / n
	}
	x.t = l[len(l)-1].t
	return x
}

type IsiGrafik struct {
	Rentang string    `json:"rentang"`
	Waktu   []int64   `json:"waktu"` // detik unix
	CPU     []float64 `json:"cpu_persen"`
	RAM     []float64 `json:"ram_persen"`
	Suhu    []float64 `json:"suhu_c"`
	Turun   []float64 `json:"turun_bps"`
	Naik    []float64 `json:"naik_bps"`
}

// Ambil meringkas titik menjadi paling banyak n dengan rata-rata, jadi lonjakan pendek tetap terlihat wajar.
func (g *Grafik) Ambil(rentang string, n int) IsiGrafik {
	g.mu.Lock()
	l := append([]titik(nil), g.jam...)
	if rentang == "24jam" {
		l = append([]titik(nil), g.hari...)
		if len(g.kump) > 0 {
			l = append(l, rata(g.kump))
		}
	}
	g.mu.Unlock()
	out := IsiGrafik{rentang, []int64{}, []float64{}, []float64{}, []float64{}, []float64{}, []float64{}}
	if len(l) == 0 {
		return out
	}
	per := int(math.Ceil(float64(len(l)) / float64(n)))
	// Kelompok dihitung dari belakang, supaya titik terakhir selalu yang paling baru.
	for a := len(l) % per; a <= len(l); a += per {
		b := a - per
		if b < 0 {
			b = 0
		}
		if a == 0 {
			continue
		}
		x := rata(l[b:a])
		out.Waktu = append(out.Waktu, x.t)
		out.CPU = append(out.CPU, bulat1(x.cpu))
		out.RAM = append(out.RAM, bulat1(x.ram))
		out.Suhu = append(out.Suhu, bulat1(x.suhu))
		out.Turun = append(out.Turun, math.Round(x.turun))
		out.Naik = append(out.Naik, math.Round(x.naik))
	}
	return out
}
