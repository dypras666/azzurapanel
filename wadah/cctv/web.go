package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path"
	"slices"
	"strconv"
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

// buatWeb adalah halaman pengaturan plugin. sandi dibuat panel dan hanya dipakai untuk memeriksa izin masuk dari panel.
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
	m.Handle("GET /api/langsung", buatLangsung(s, &r.pusat))
	m.HandleFunc("POST /api/keluar", func(w http.ResponseWriter, q *http.Request) {
		if err := s.ganti(func(x *setelan) error { x.Sesi = hex.EncodeToString(acak(8)); return nil }); err != nil {
			tolak(w, 500, err.Error())
			return
		}
		jawab(w, 200, map[string]bool{"keluar": true})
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
	return jaga(sandi, s, http.NewCrossOriginProtection().Handler(m))
}

const (
	kueMasuk  = "cctv_masuk"
	lamaMasuk = 14 * 24 * time.Hour // sama dengan sesi panel
)

// capIzin menandatangani izin dengan sandi yang hanya diketahui panel dan program ini. Panel membuat izin masuknya
// dengan cara yang sama, lihat izinMasuk di panel/plugin.go.
func capIzin(sandi, jenis, isi string) string {
	h := hmac.New(sha256.New, []byte(sandi))
	h.Write([]byte(jenis + "|" + isi))
	return hex.EncodeToString(h.Sum(nil))
}

func buatIzin(sandi, jenis string, lama time.Duration) string {
	acak := make([]byte, 16)
	_, _ = rand.Read(acak)
	isi := strconv.FormatInt(time.Now().Add(lama).Unix(), 10) + "." + hex.EncodeToString(acak)
	return isi + "." + capIzin(sandi, jenis, isi)
}

// periksaIzin mengembalikan kapan izinnya berakhir. Izinnya berbentuk waktu.acak.cap.
func periksaIzin(sandi, jenis, izin string) (time.Time, bool) {
	i := strings.LastIndexByte(izin, '.')
	if i < 0 || !hmac.Equal([]byte(capIzin(sandi, jenis, izin[:i])), []byte(izin[i+1:])) {
		return time.Time{}, false
	}
	detik, _, _ := strings.Cut(izin[:i], ".")
	n, err := strconv.ParseInt(detik, 10, 64)
	habis := time.Unix(n, 0)
	return habis, err == nil && time.Now().Before(habis)
}

// jaga hanya meloloskan yang masuk lewat tombol Buka di AzzuraPanel. Panel memberi izin yang berlaku sebentar dan
// sekali pakai, lalu izin itu ditukar di sini dengan kue, jadi tidak ada sandi kedua yang harus diketik.
func jaga(sandi string, s *simpanan, lanjut http.Handler) http.Handler {
	var kunci sync.Mutex
	terpakai := map[string]time.Time{}
	sekali := func(izin string, habis time.Time) bool {
		kunci.Lock()
		defer kunci.Unlock()
		maps.DeleteFunc(terpakai, func(_ string, t time.Time) bool { return time.Now().After(t) })
		_, sudah := terpakai[izin]
		terpakai[izin] = habis
		return !sudah
	}
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; media-src 'self' blob:; img-src 'self' data:; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		sesi := "sesi" + s.lihat().Sesi
		if q.Method == "GET" && q.URL.Path == "/masuk" {
			izin := q.URL.Query().Get("izin")
			if habis, sah := periksaIzin(sandi, "masuk", izin); sah && sekali(izin, habis) {
				http.SetCookie(w, &http.Cookie{Name: kueMasuk, Value: buatIzin(sandi, sesi, lamaMasuk), Path: "/", MaxAge: int(lamaMasuk.Seconds()), HttpOnly: true, Secure: q.Header.Get("X-Forwarded-Proto") == "https", SameSite: http.SameSiteLaxMode})
				http.Redirect(w, q, "/", http.StatusSeeOther)
				return
			}
		}
		if k, err := q.Cookie(kueMasuk); err == nil {
			if _, sah := periksaIzin(sandi, sesi, k.Value); sah {
				if q.URL.Path == "/masuk" { // izin lama dari riwayat browser, padahal sudah masuk
					http.Redirect(w, q, "/", http.StatusSeeOther)
					return
				}
				lanjut.ServeHTTP(w, q)
				return
			}
		}
		if q.Method == "GET" && q.URL.Path == "/gaya.css" { // dipakai halaman di bawah
			http.ServeFileFS(w, q, berkasWeb, "web/gaya.css")
			return
		}
		if strings.HasPrefix(q.URL.Path, "/api/") {
			tolak(w, 401, "Masuk lagi dari AzzuraPanel: buka Plugin, CCTV, lalu tekan Buka.")
			return
		}
		h.Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(401)
		_, _ = io.WriteString(w, halamanMasuk)
	})
}

const halamanMasuk = `<!doctype html>
<html lang="id">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>CCTV di STB</title><link rel="stylesheet" href="/gaya.css"></head>
<body><header><h1>CCTV di STB</h1></header><main><section><h2>Buka dari AzzuraPanel</h2><p>Halaman ini memakai login AzzuraPanel. Di panel, buka Plugin, pilih CCTV, lalu tekan Buka.</p></section></main></body>
</html>
`
