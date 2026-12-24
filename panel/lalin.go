package main

import (
	"context"
	"math"
	"net/http"
	"net/netip"
	"slices"
	"sync"
	"time"
)

// Lalu lintas langsung satu aplikasi: permintaan, waktu jawab, dan pengunjung yang datang lewat alamat publik. Dicatat di pintu
// yang sama dengan WAF, tanpa proses atau pengatur waktu tambahan, dan hanya diingat di RAM selama lima menit.

const (
	detikLalin    = 300
	aktifLalin    = 60 // detik. Pengunjung yang diam lebih lama dari ini tidak dihitung aktif
	emberLalin    = 32 // batas atas ember ke-i adalah 1,5^i milidetik, jadi yang terakhir sekitar lima menit
	maksTamuLalin = 5000
)

type detikan struct {
	detik         int64
	jumlah, galat uint32
	lama          [emberLalin]uint16
}

type lalinApp struct {
	detik [detikLalin]detikan
	tamu  map[netip.Addr]int64 // alamat pengunjung dan detik terakhirnya
}

type pencatatLalin struct {
	mu  sync.Mutex
	jam func() time.Time // diganti saat uji
	isi map[string]*lalinApp
}

func (c *pencatatLalin) kini() time.Time {
	if c.jam != nil {
		return c.jam()
	}
	return time.Now()
}

func (c *pencatatLalin) masuk(nama string, ip netip.Addr, status int, lama time.Duration) {
	t := c.kini().Unix()
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.isi[nama]
	if a == nil {
		if c.isi == nil {
			c.isi = map[string]*lalinApp{}
		}
		a = &lalinApp{tamu: map[netip.Addr]int64{}}
		c.isi[nama] = a
	}
	d := &a.detik[t%detikLalin]
	if d.detik != t {
		*d = detikan{detik: t}
	}
	d.jumlah++
	if status >= 500 {
		d.galat++
	}
	i := 0
	if ms := float64(lama) / float64(time.Millisecond); ms > 1 {
		i = min(emberLalin-1, int(math.Ceil(math.Log(ms)/math.Log(1.5))))
	}
	if d.lama[i] < math.MaxUint16 {
		d.lama[i]++
	}
	if _, ada := a.tamu[ip]; !ada && len(a.tamu) >= maksTamuLalin {
		a.buangDiam(t)
		if len(a.tamu) >= maksTamuLalin {
			return
		}
	}
	a.tamu[ip] = t
}

func (a *lalinApp) buangDiam(t int64) {
	for ip, akhir := range a.tamu {
		if t-akhir >= aktifLalin {
			delete(a.tamu, ip)
		}
	}
}

// p95 memberi waktu jawab yang dipenuhi 95% permintaan, dibulatkan ke atas ke batas embernya. nil kalau tidak ada permintaan.
func (d *detikan) p95() *int {
	n := 0
	for _, x := range d.lama {
		n += int(x)
	}
	if n == 0 {
		return nil
	}
	perlu, lewat := (n*95+99)/100, 0
	for i, x := range d.lama {
		if lewat += int(x); lewat >= perlu {
			ms := int(math.Ceil(math.Pow(1.5, float64(i))))
			return &ms
		}
	}
	return nil
}

// LalinApp adalah jawaban aplikasi_lalin. Detik yang sedang berjalan tidak ikut, karena belum lengkap.
type LalinApp struct {
	Tercatat   bool    `json:"tercatat"`   // permintaannya lewat pintu panel, jadi terhitung
	AdaAlamat  bool    `json:"ada_alamat"` // punya alamat publik
	LewatWAF   bool    `json:"lewat_waf"`  // tercatat karena WAF menyala
	Pengunjung int     `json:"pengunjung"` // yang aktif satu menit terakhir
	Galat      int     `json:"galat"`      // jawaban 5xx selama lima menit
	Waktu      []int64 `json:"waktu"`      // detik Unix
	Permintaan []int   `json:"permintaan"` // per detik
	JawabMS    []*int  `json:"jawab_ms"`   // 95% permintaan dijawab dalam sekian milidetik. null: tidak ada permintaan
}

func (c *pencatatLalin) lihat(nama string) LalinApp {
	t := c.kini().Unix()
	x := LalinApp{Waktu: make([]int64, detikLalin-1), Permintaan: make([]int, detikLalin-1), JawabMS: make([]*int, detikLalin-1)}
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.isi[nama]
	if a != nil {
		a.buangDiam(t)
		x.Pengunjung = len(a.tamu)
	}
	for i := range x.Waktu {
		w := t - detikLalin + 1 + int64(i)
		x.Waktu[i] = w
		if a == nil {
			continue
		}
		if d := &a.detik[w%detikLalin]; d.detik == w {
			x.Permintaan[i], x.JawabMS[i] = int(d.jumlah), d.p95()
			x.Galat += int(d.galat)
		}
	}
	return x
}

// penulisLalin mencatat saat jawabannya mulai dikirim, supaya unduhan panjang dan siaran tidak tampak lambat.
type penulisLalin struct {
	http.ResponseWriter
	catat func(status int)
	sudah bool
}

func (w *penulisLalin) WriteHeader(status int) {
	if !w.sudah && status >= 200 {
		w.sudah = true
		w.catat(status)
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *penulisLalin) Write(b []byte) (int, error) {
	if !w.sudah {
		w.sudah = true
		w.catat(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

func (w *penulisLalin) Unwrap() http.ResponseWriter { return w.ResponseWriter } // untuk Flush dan Hijack

func (p *Panel) hitungLalin(w http.ResponseWriter, r *http.Request, a AlamatPublik) http.ResponseWriter {
	if a.Tujuan != "aplikasi" {
		return w
	}
	mulai, ip := time.Now(), kunciTamu(ipWAF(r))
	return &penulisLalin{ResponseWriter: w, catat: func(status int) { p.lalin.masuk(a.Nama, ip, status, time.Since(mulai)) }}
}

// lewatPintu: alamat ini diteruskan lewat panel, karena dilindungi WAF atau lalu lintasnya dicatat.
func (p *Panel) lewatPintu(a AlamatPublik) bool {
	return a.Tujuan != "panel" && (a.Catat || p.lewatWAF(a))
}

func (p *Panel) alamatApp(nama string) (l []AlamatPublik) {
	if c := p.simpan.Lihat().Cloudflare; c != nil {
		for _, a := range c.Alamat {
			if a.Tujuan == "aplikasi" && a.Nama == nama {
				l = append(l, a)
			}
		}
	}
	return l
}

func (p *Panel) opsLalin() []*Operasi {
	nama := Param{Nama: "nama", Jenis: "string", Alamat: true, Ket: "Nama aplikasi", Wajib: true, Pola: polaAplikasi, PolaKet: "pakai nama dari aplikasi_daftar"}
	return []*Operasi{
		{ID: "aplikasi_lalin", Judul: "Lalu lintas aplikasi", Metode: "GET", Jalur: "/aplikasi/{nama}/lalin", Izin: IzinBaca, Param: []Param{nama},
			Ket: "Permintaan per detik, waktu jawab, dan jumlah pengunjung aktif satu aplikasi selama lima menit terakhir. Hanya menghitung yang datang lewat alamat publik saat tercatat bernilai true.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				n := a.S("nama")
				if _, err := p.spekApp(n); err != nil {
					return nil, err
				}
				x, l := p.lalin.lihat(n), p.alamatApp(n)
				x.AdaAlamat, x.Tercatat, x.LewatWAF = len(l) > 0, slices.ContainsFunc(l, p.lewatPintu), slices.ContainsFunc(l, p.lewatWAF)
				return x, nil
			}},
		{ID: "aplikasi_lalin_setel", Judul: "Catat lalu lintas aplikasi", Metode: "PUT", Jalur: "/aplikasi/{nama}/lalin", Izin: IzinPenuh,
			Param: []Param{nama, {Nama: "aktif", Jenis: "boolean", Ket: "true: alamat publiknya diteruskan lewat panel supaya terhitung. false: langsung ke aplikasinya, kecuali WAF menyala", Wajib: true}},
			Ket:   "Menyalakan atau mematikan pencatatan lalu lintas di semua alamat publik satu aplikasi. Selama dicatat, aplikasinya tidak bisa dibuka dari internet saat panel mati, misalnya beberapa detik ketika panel diperbarui.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				n, aktif := a.S("nama"), a.B("aktif")
				if _, err := p.spekApp(n); err != nil {
					return nil, err
				}
				if len(p.alamatApp(n)) == 0 {
					return nil, galat(409, "aplikasi %s belum punya alamat publik", n)
				}
				if aktif {
					if err := p.wafSiap(); err != nil {
						return nil, err
					}
				}
				if err := p.ubahCF(func(c *AkunCloudflare) error {
					c.Alamat = slices.Clone(c.Alamat)
					for i := range c.Alamat {
						if x := &c.Alamat[i]; x.Tujuan == "aplikasi" && x.Nama == n {
							x.Catat = aktif
						}
					}
					return nil
				}); err != nil {
					return nil, err
				}
				if err := p.arahkanUlang(ctx); err != nil {
					return nil, err
				}
				if aktif {
					return beres("Lalu lintas %s mulai dicatat", n), nil
				}
				return beres("Lalu lintas %s tidak dicatat lagi", n), nil
			}},
	}
}
