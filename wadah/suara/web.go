package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

//go:embed web
var berkasWeb embed.FS

const (
	kueMasuk  = "suara_masuk"
	lamaMasuk = 14 * 24 * time.Hour // sama dengan sesi panel
	maksTeks  = 1000
)

type layanan struct {
	juru   *juru
	sandi  string // dibuat panel, hanya untuk memeriksa izin masuk
	berkas string // tempat kunci API
	suara  string
	mutu   int

	kunciAPI  sync.RWMutex
	kunci     string
	terakhir  sync.Mutex
	lamaBuat  float64
	lamaSuara float64
}

func buatLayanan(j *juru, folder, sandi, suara string, mutu int) (*layanan, error) {
	if j.gaya[suara] == nil {
		return nil, errors.New("suara bawaan tidak ada: " + suara)
	}
	if daftarMutu[mutu].langkah == 0 {
		return nil, errors.New("mutu harus 1, 2, atau 3")
	}
	s := &layanan{juru: j, sandi: sandi, berkas: filepath.Join(folder, "kunci"), suara: suara, mutu: mutu}
	b, err := os.ReadFile(s.berkas)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if s.kunci = strings.TrimSpace(string(b)); len(s.kunci) < 32 {
		return s, s.gantiKunci()
	}
	return s, nil
}

func (s *layanan) gantiKunci() error {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	k := base64.RawURLEncoding.EncodeToString(b)
	if err := os.WriteFile(s.berkas+".baru", []byte(k), 0o600); err != nil {
		return err
	}
	if err := os.Rename(s.berkas+".baru", s.berkas); err != nil {
		return err
	}
	s.kunciAPI.Lock()
	s.kunci = k
	s.kunciAPI.Unlock()
	return nil
}

func (s *layanan) lihatKunci() string {
	s.kunciAPI.RLock()
	defer s.kunciAPI.RUnlock()
	return s.kunci
}

func jawab(w http.ResponseWriter, kode int, isi any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(kode)
	_ = json.NewEncoder(w).Encode(isi)
}

func tolak(w http.ResponseWriter, kode int, pesan string) {
	jawab(w, kode, map[string]string{"galat": pesan})
}

func (s *layanan) bicara(w http.ResponseWriter, q *http.Request) {
	x := struct {
		Teks  string  `json:"teks"`
		Suara string  `json:"suara"`
		Mutu  int     `json:"mutu"`
		Cepat float32 `json:"cepat"`
	}{Suara: s.suara, Mutu: s.mutu, Cepat: 1.1}
	if err := json.NewDecoder(http.MaxBytesReader(w, q.Body, 64<<10)).Decode(&x); err != nil {
		tolak(w, 400, "isinya bukan JSON yang benar")
		return
	}
	switch n := utf8.RuneCountInString(x.Teks); {
	case n == 0 || n > maksTeks:
		tolak(w, 400, "teks harus diisi, paling panjang "+strconv.Itoa(maksTeks)+" huruf")
		return
	case daftarMutu[x.Mutu].langkah == 0:
		tolak(w, 400, "mutu harus 1, 2, atau 3")
		return
	case !(x.Cepat >= 0.7 && x.Cepat <= 2):
		tolak(w, 400, "cepat harus 0.7 sampai 2")
		return
	}
	t := time.Now()
	b, err := s.juru.bicara(q.Context(), x.Teks, x.Suara, daftarMutu[x.Mutu], x.Cepat)
	switch {
	case q.Context().Err() != nil:
		return
	case errors.Is(err, errPenuh):
		w.Header().Set("Retry-After", "5")
		tolak(w, 503, err.Error())
		return
	case errors.Is(err, errTeks), errors.Is(err, errSuaraAsing):
		tolak(w, 400, err.Error())
		return
	case err != nil:
		log.Print("gagal membuat suara: ", err)
		tolak(w, 500, "mesin suaranya gagal: "+err.Error())
		return
	}
	s.terakhir.Lock()
	s.lamaBuat, s.lamaSuara = time.Since(t).Seconds(), float64(len(b)-44)/2/hz
	s.terakhir.Unlock()
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	_, _ = w.Write(b)
}

func (s *layanan) daftarSuara(w http.ResponseWriter, _ *http.Request) {
	jawab(w, 200, namaSuara(s.juru.gaya))
}

// buatWeb melayani aplikasi yang membawa kunci API, dan halaman ini untuk yang masuk lewat panel.
func (s *layanan) buatWeb() http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("GET /api/suara", s.daftarSuara)
	api.HandleFunc("POST /api/bicara", s.bicara)

	m := http.NewServeMux()
	isi, _ := fs.Sub(berkasWeb, "web")
	m.Handle("GET /", http.FileServerFS(isi))
	m.HandleFunc("GET /api/suara", s.daftarSuara)
	m.HandleFunc("POST /api/bicara", s.bicara)
	m.HandleFunc("GET /api/keadaan", func(w http.ResponseWriter, _ *http.Request) {
		s.terakhir.Lock()
		defer s.terakhir.Unlock()
		jawab(w, 200, map[string]any{"nyala": s.juru.nyala.Load(), "kunci": s.lihatKunci(), "suara": s.suara, "mutu": s.mutu,
			"daftar": namaSuara(s.juru.gaya), "lama_buat": s.lamaBuat, "lama_suara": s.lamaSuara})
	})
	m.HandleFunc("POST /api/kunci", func(w http.ResponseWriter, _ *http.Request) {
		if err := s.gantiKunci(); err != nil {
			tolak(w, 500, "kuncinya tidak bisa disimpan: "+err.Error())
			return
		}
		jawab(w, 200, map[string]string{"kunci": s.lihatKunci()})
	})
	halaman := s.jaga(http.NewCrossOriginProtection().Handler(m))

	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; media-src 'self' blob:; img-src 'self' data:; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		if k, ada := strings.CutPrefix(q.Header.Get("Authorization"), "Bearer "); ada {
			if subtle.ConstantTimeCompare([]byte(k), []byte(s.lihatKunci())) != 1 {
				tolak(w, 401, "kunci API salah")
				return
			}
			api.ServeHTTP(w, q)
			return
		}
		halaman.ServeHTTP(w, q)
	})
}

// jaga hanya meloloskan yang masuk lewat tombol Buka di AzzuraPanel. Izin dari panel sekali pakai, lalu ditukar dengan kue.
func (s *layanan) jaga(lanjut http.Handler) http.Handler {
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
		masuk := q.Method == "GET" && q.URL.Path == "/masuk"
		if masuk {
			izin := q.URL.Query().Get("izin")
			if habis, sah := periksaIzin(s.sandi, "masuk", izin); sah && sekali(izin, habis) {
				http.SetCookie(w, &http.Cookie{Name: kueMasuk, Value: buatIzin(s.sandi, "sesi", lamaMasuk), Path: "/", MaxAge: int(lamaMasuk.Seconds()),
					HttpOnly: true, Secure: q.Header.Get("X-Forwarded-Proto") == "https", SameSite: http.SameSiteLaxMode})
				http.Redirect(w, q, "/", http.StatusSeeOther)
				return
			}
		}
		if k, err := q.Cookie(kueMasuk); err == nil {
			if _, sah := periksaIzin(s.sandi, "sesi", k.Value); sah {
				if masuk { // izin lama dari riwayat browser, padahal sudah masuk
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
			tolak(w, 401, "Masuk lagi dari AzzuraPanel: buka Plugin, Suara, lalu tekan Buka.")
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(401)
		_, _ = io.WriteString(w, halamanMasuk)
	})
}

const halamanMasuk = `<!doctype html>
<html lang="id">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Suara di STB</title><link rel="stylesheet" href="/gaya.css"></head>
<body><main><h1>Buka dari AzzuraPanel</h1><p>Halaman ini memakai login AzzuraPanel. Di panel, buka Plugin, pilih Suara, lalu tekan Buka.</p></main></body>
</html>
`
