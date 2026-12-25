// cbt-go adalah contoh aplikasi Go untuk AzzuraPanel: ujian berbasis komputer yang dibuat untuk ribuan peserta di STB.
// Hanya pustaka standar. Semua keadaan ada di ingatan, sedangkan disk hanya ditambahi catatan secara borongan.
package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed publik
var publik embed.FS

//go:embed soal.json
var soalBawaan []byte

var (
	polaID    = regexp.MustCompile(`^[0-9a-f]{32}$`)
	polaNomor = regexp.MustCompile(`^[0-9A-Za-z.-]{1,24}$`)
)

type server struct {
	uji    *Ujian
	paket  []byte // soal tanpa kunci, sudah dimampatkan sekali untuk semua peserta
	sandi  [32]byte
	mu     sync.Mutex
	staf   map[string]time.Time // kunci masuk staf dan batas berlakunya
	salah  int
	berkas map[string]berkasTetap
}

type berkasTetap struct {
	jenis, tag string
	isi        []byte
}

func mampatkan(b []byte) []byte {
	var k bytes.Buffer
	w, _ := gzip.NewWriterLevel(&k, gzip.BestCompression)
	_, _ = w.Write(b)
	_ = w.Close()
	return k.Bytes()
}

func acak(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func jawabJSON(w http.ResponseWriter, kode int, isi any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(kode)
	_ = json.NewEncoder(w).Encode(isi)
}

func jawabGalat(w http.ResponseWriter, err error) {
	kode, pesan := 500, "jawaban belum bisa disimpan di server, coba lagi"
	var g *Galat
	if errors.As(err, &g) {
		kode, pesan = g.Kode, g.Pesan
	} else {
		log.Print("galat: ", err)
	}
	jawabJSON(w, kode, map[string]string{"galat": pesan})
}

func baca(w http.ResponseWriter, r *http.Request, ke any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(ke); err != nil {
		jawabGalat(w, &Galat{400, "isian tidak terbaca"})
		return false
	}
	return true
}

func tanda(r *http.Request) string {
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}

// ---- peserta ----

func (s *server) masuk(w http.ResponseWriter, r *http.Request) {
	var a struct{ ID, Nomor, Nama, Kelas string }
	if !baca(w, r, &a) {
		return
	}
	a.Nama, a.Kelas = strings.TrimSpace(a.Nama), strings.TrimSpace(a.Kelas)
	switch {
	case !polaID.MatchString(a.ID):
		jawabGalat(w, &Galat{400, "tanda perangkat tidak sah"})
		return
	case !polaNomor.MatchString(a.Nomor):
		jawabGalat(w, &Galat{400, "nomor peserta hanya boleh huruf, angka, titik, dan strip"})
		return
	case a.Nama == "" || len(a.Nama) > 80 || len(a.Kelas) > 30:
		jawabGalat(w, &Galat{400, "isi nama, paling panjang 80 huruf"})
		return
	}
	k, err := s.uji.Masuk(a.ID, a.Nomor, a.Nama, a.Kelas)
	if err != nil {
		jawabGalat(w, err)
		return
	}
	jawabJSON(w, 200, k)
}

func (s *server) soal(w http.ResponseWriter, r *http.Request) {
	if !s.uji.Dikenal(tanda(r)) {
		jawabGalat(w, errBelumMasuk)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Content-Encoding", "gzip")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Length", strconv.Itoa(len(s.paket)))
	_, _ = w.Write(s.paket)
}

func (s *server) simpan(w http.ResponseWriter, r *http.Request) {
	var a struct{ Jawab string }
	if !baca(w, r, &a) {
		return
	}
	if err := s.uji.Simpan(tanda(r), a.Jawab); err != nil {
		jawabGalat(w, err)
		return
	}
	w.WriteHeader(204)
}

func (s *server) kirim(w http.ResponseWriter, r *http.Request) {
	var a struct{ Jawab string }
	if !baca(w, r, &a) {
		return
	}
	h, err := s.uji.Kirim(tanda(r), a.Jawab)
	if err != nil {
		jawabGalat(w, err)
		return
	}
	jawabJSON(w, 200, h)
}

// ---- staf ----

func (s *server) masukStaf(w http.ResponseWriter, r *http.Request) {
	var a struct{ Sandi string }
	if !baca(w, r, &a) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.salah >= 10 {
		jawabGalat(w, &Galat{429, "terlalu banyak sandi salah, tunggu satu menit"})
		return
	}
	h := sha256.Sum256([]byte(a.Sandi))
	if subtle.ConstantTimeCompare(h[:], s.sandi[:]) != 1 {
		if s.salah++; s.salah == 1 {
			time.AfterFunc(time.Minute, func() { s.mu.Lock(); s.salah = 0; s.mu.Unlock() })
		}
		jawabGalat(w, &Galat{403, "sandi salah"})
		return
	}
	for k, t := range s.staf {
		if time.Now().After(t) {
			delete(s.staf, k)
		}
	}
	k := acak(16)
	s.staf[k] = time.Now().Add(12 * time.Hour)
	jawabJSON(w, 200, map[string]string{"kunci": k})
}

func (s *server) khususStaf(f http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		t, ada := s.staf[tanda(r)]
		s.mu.Unlock()
		if !ada || time.Now().After(t) {
			jawabGalat(w, &Galat{401, "masuk dulu sebagai pengawas"})
			return
		}
		f(w, r)
	}
}

func (s *server) pantau(w http.ResponseWriter, r *http.Request) {
	jawabJSON(w, 200, s.uji.Pantau(strings.ToLower(strings.TrimSpace(r.URL.Query().Get("cari")))))
}

func (s *server) lepas(w http.ResponseWriter, r *http.Request) {
	var a struct{ Nomor string }
	if !baca(w, r, &a) {
		return
	}
	if err := s.uji.Lepas(a.Nomor); err != nil {
		jawabGalat(w, err)
		return
	}
	w.WriteHeader(204)
}

func (s *server) hasil(w http.ResponseWriter, r *http.Request) {
	l := s.uji.Semua()
	sort.Slice(l, func(i, j int) bool { return l[i].Kelas+"\x00"+l[i].Nomor < l[j].Kelas+"\x00"+l[j].Nomor })
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	c := csv.NewWriter(w)
	_ = c.Write([]string{"nomor", "nama", "kelas", "keadaan", "terisi", "benar", "nilai"})
	for _, b := range l {
		_ = c.Write([]string{amanCSV(b.Nomor), amanCSV(b.Nama), amanCSV(b.Kelas), b.Keadaan, strconv.Itoa(b.Terisi), strconv.Itoa(b.Benar), strconv.Itoa(b.Nilai)})
	}
	c.Flush()
}

// amanCSV mencegah nama peserta dibaca sebagai rumus oleh aplikasi lembar kerja.
func amanCSV(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// ---- halaman ----

func (s *server) halaman(w http.ResponseWriter, r *http.Request) {
	nama := strings.TrimPrefix(r.URL.Path, "/")
	switch nama {
	case "":
		nama = "index.html"
	case "pengawas":
		nama = "pengawas.html"
	}
	b, ada := s.berkas[nama]
	if !ada {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("ETag", b.tag)
	h.Set("Cache-Control", "no-cache")
	h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	if r.Header.Get("If-None-Match") == b.tag {
		w.WriteHeader(304)
		return
	}
	h.Set("Content-Type", b.jenis)
	h.Set("Content-Encoding", "gzip")
	h.Set("Content-Length", strconv.Itoa(len(b.isi)))
	if r.Method != http.MethodHead {
		_, _ = w.Write(b.isi)
	}
}

func muatHalaman() (map[string]berkasTetap, error) {
	jenis := map[string]string{".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8"}
	m := map[string]berkasTetap{}
	l, err := fs.ReadDir(publik, "publik")
	for _, d := range l {
		b, err := publik.ReadFile("publik/" + d.Name())
		if err != nil {
			return nil, err
		}
		h := sha256.Sum256(b)
		m[d.Name()] = berkasTetap{jenis[filepath.Ext(d.Name())], `"` + hex.EncodeToString(h[:8]) + `"`, mampatkan(b)}
	}
	return m, err
}

// ---- mulai ----

// sandiStaf diambil dari variabel SANDI_PENGAWAS. Kalau kosong, dibuatkan sekali dan ditulis di log.
func sandiStaf(folder string) (string, error) {
	if s := os.Getenv("SANDI_PENGAWAS"); s != "" {
		return s, nil
	}
	nama := filepath.Join(folder, "sandi-pengawas.txt")
	if b, err := os.ReadFile(nama); err == nil && len(bytes.TrimSpace(b)) > 0 {
		return string(bytes.TrimSpace(b)), nil
	}
	s := acak(5)
	log.Printf("Sandi pengawas: %s (tersimpan di %s)", s, nama)
	return s, os.WriteFile(nama, []byte(s+"\n"), 0o600)
}

func (s *server) rute() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("POST /api/masuk", s.masuk)
	m.HandleFunc("GET /api/soal", s.soal)
	m.HandleFunc("POST /api/simpan", s.simpan)
	m.HandleFunc("POST /api/kirim", s.kirim)
	m.HandleFunc("POST /api/pengawas/masuk", s.masukStaf)
	m.HandleFunc("GET /api/pengawas/pantau", s.khususStaf(s.pantau))
	m.HandleFunc("GET /api/pengawas/hasil.csv", s.khususStaf(s.hasil))
	m.HandleFunc("POST /api/pengawas/lepas", s.khususStaf(s.lepas))
	m.HandleFunc("GET /", s.halaman)
	return m
}

func buatServer(folder string, isiSoal []byte) (*server, error) {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, err
	}
	n, err := BacaNaskah(isiSoal)
	if err != nil {
		return nil, err
	}
	u, err := BukaUjian(folder, n)
	if err != nil {
		return nil, err
	}
	sandi, err := sandiStaf(folder)
	if err != nil {
		return nil, err
	}
	halaman, err := muatHalaman()
	if err != nil {
		return nil, err
	}
	return &server{uji: u, paket: mampatkan(n.TanpaKunci()), sandi: sha256.Sum256([]byte(sandi)), staf: map[string]time.Time{}, berkas: halaman}, nil
}

func main() {
	log.SetFlags(0)
	isi := soalBawaan
	if b, err := os.ReadFile("soal.json"); err == nil {
		isi = b
	}
	s, err := buatServer("data", isi)
	if err != nil {
		log.Fatal(err)
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}
	h := &http.Server{
		Addr: os.Getenv("ALAMAT") + ":" + port, Handler: s.rute(),
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 30 * time.Second,
		IdleTimeout:    3 * time.Second, // tiap sambungan menganggur memakan sekitar 25 KB, jadi cepat dilepas
		MaxHeaderBytes: 8 << 10,
	}
	ctx, batal := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer batal()
	go func() {
		<-ctx.Done()
		c, b := context.WithTimeout(context.Background(), 5*time.Second)
		defer b()
		_ = h.Shutdown(c)
	}()
	log.Printf("%s: %d soal, %d peserta tercatat, port %s", s.uji.Naskah.Judul, len(s.uji.Naskah.Soal), len(s.uji.Semua()), port)
	if err := h.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	batal()
	if err := s.uji.Tutup(); err != nil {
		log.Fatal("menyimpan jawaban terakhir gagal: ", err)
	}
}
