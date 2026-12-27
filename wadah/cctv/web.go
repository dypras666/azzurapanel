package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"time"
)

//go:embed web
var berkasWeb embed.FS

func jawab(w http.ResponseWriter, kode int, isi any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(kode)
	_ = json.NewEncoder(w).Encode(isi)
}

func tolak(w http.ResponseWriter, kode int, pesan string) {
	jawab(w, kode, map[string]string{"galat": pesan})
}

// buatWeb adalah halaman pengaturan plugin. Sandinya dibuat panel, nama penggunanya bebas.
func buatWeb(s *simpanan, r *perekam, k *konektor, sandi string) http.Handler {
	m := http.NewServeMux()
	isi, _ := fs.Sub(berkasWeb, "web")
	m.Handle("GET /", http.FileServerFS(isi))

	m.HandleFunc("GET /api/keadaan", func(w http.ResponseWriter, q *http.Request) {
		x := s.lihat()
		status := map[string]keadaanKamera{}
		for _, y := range x.Kamera {
			if y.Rekam {
				status[y.Nama] = r.lihat(y.Nama)
			}
		}
		var pakai int64
		for _, b := range r.semua() {
			pakai += b.ukuran
		}
		sisa, total := ruangDisk(r.akar)
		if x.Kamera == nil {
			x.Kamera = []Kamera{}
		}
		jawab(w, 200, map[string]any{"kamera": x.Kamera, "status": status, "kode": x.Kode[:4] + "-" + x.Kode[4:], "nonton": k.nonton.Load(), "galat_konektor": k.galat.Load(),
			"rekaman": pakai, "sisa": sisa, "total": total, "hari": r.hari, "maks_gb": r.maksGB})
	})
	m.HandleFunc("POST /api/cari", func(w http.ResponseWriter, q *http.Request) {
		l, peringatan := cariKamera(q.Context())
		if l == nil {
			l = []Temuan{}
		}
		jawab(w, 200, map[string]any{"temuan": l, "peringatan": peringatan})
	})
	m.HandleFunc("PUT /api/kamera", func(w http.ResponseWriter, q *http.Request) {
		var l []Kamera
		if err := json.NewDecoder(http.MaxBytesReader(w, q.Body, 256<<10)).Decode(&l); err != nil {
			tolak(w, 400, "daftar kamera tidak terbaca")
			return
		}
		if err := periksaKamera(l); err != nil {
			tolak(w, 400, err.Error())
			return
		}
		if err := s.ganti(func(x *setelan) error { x.Kamera = l; return nil }); err != nil {
			tolak(w, 500, "daftar kamera tidak bisa disimpan: "+err.Error())
			return
		}
		jawab(w, 200, map[string]bool{"tersimpan": true})
	})
	m.HandleFunc("POST /api/kode", func(w http.ResponseWriter, q *http.Request) {
		if err := s.ganti(func(x *setelan) error { x.Kode = kodeBaru(); return nil }); err != nil {
			tolak(w, 500, err.Error())
			return
		}
		jawab(w, 200, map[string]bool{"tersimpan": true})
	})
	m.HandleFunc("GET /api/rekaman", func(w http.ResponseWriter, q *http.Request) {
		type berkas struct {
			Letak  string `json:"letak"`
			Ukuran int64  `json:"ukuran"`
		}
		tanggal, hari, l := q.FormValue("tanggal"), []string{}, []berkas{}
		semua := r.semua()
		slices.Reverse(semua) // yang terbaru di depan
		for _, b := range semua {
			t := b.waktu()[:10]
			if !slices.Contains(hari, t) {
				hari = append(hari, t)
			}
			if tanggal == "" {
				tanggal = t
			}
			if t == tanggal {
				l = append(l, berkas{b.letak, b.ukuran})
			}
		}
		jawab(w, 200, map[string]any{"hari": hari, "tanggal": tanggal, "berkas": l})
	})
	m.HandleFunc("GET /rekaman/{letak...}", func(w http.ResponseWriter, q *http.Request) {
		letak := q.PathValue("letak")
		f := strings.Split(letak, "/")
		if len(f) != 3 || !polaTanggal.MatchString(f[1]) || !polaBerkas.MatchString(f[2]) {
			http.NotFound(w, q)
			return
		}
		akar, err := os.OpenRoot(r.akar) // tautan di dalam disk USB tidak bisa membawa pembaca keluar dari folder rekaman
		if err != nil {
			http.NotFound(w, q)
			return
		}
		defer akar.Close()
		w.Header().Set("Content-Type", "video/mp2t")
		w.Header().Set("Content-Disposition", `attachment; filename="`+f[1]+"_"+path.Base(letak)+`"`)
		http.ServeFileFS(w, q, akar.FS(), letak)
	})
	return jaga(sandi, http.NewCrossOriginProtection().Handler(m))
}

// jaga meminta sandi di semua alamat. Penebak diperlambat: hanya satu sandi salah yang diperiksa tiap detik.
func jaga(sandi string, lanjut http.Handler) http.Handler {
	benar := sha256.Sum256([]byte(sandi))
	var salah sync.Mutex
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		_, isi, ada := q.BasicAuth()
		x := sha256.Sum256([]byte(isi))
		if subtle.ConstantTimeCompare(x[:], benar[:]) != 1 {
			if ada {
				salah.Lock()
				time.Sleep(time.Second)
				salah.Unlock()
			}
			h.Set("WWW-Authenticate", `Basic realm="CCTV", charset="UTF-8"`)
			http.Error(w, "Masukkan sandi yang tampil di halaman Plugin AzzuraPanel. Nama pengguna bebas.", 401)
			return
		}
		lanjut.ServeHTTP(w, q)
	})
}
