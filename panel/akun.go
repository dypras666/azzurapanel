package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math/big"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	umurSesi      = 14 * 24 * time.Hour
	maksSesi      = 20
	maksToken     = 50
	awalanToken   = "azp_"
	tajukTulis    = "X-Azzura" // wajib ada di permintaan web yang mengubah data
	jedaCatatPaka = time.Hour
)

// putaranSandi dibuat besar supaya sandi sulit ditebak kalau berkas data bocor.
var putaranSandi = 300_000

// HashSandi memakai PBKDF2-HMAC-SHA256 dengan garam acak.
type HashSandi struct {
	Garam   []byte `json:"garam"`
	Putaran int    `json:"putaran"`
	Hash    []byte `json:"hash"`
}

func pbkdf2(sandi, garam []byte, putaran, n int) []byte {
	prf := hmac.New(sha256.New, sandi)
	out := make([]byte, 0, n+sha256.Size)
	for blok := uint32(1); len(out) < n; blok++ {
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], blok)
		prf.Reset()
		prf.Write(garam)
		prf.Write(b[:])
		u := prf.Sum(nil)
		t := append([]byte(nil), u...)
		for i := 1; i < putaran; i++ {
			prf.Reset()
			prf.Write(u)
			u = prf.Sum(u[:0])
			for j := range t {
				t[j] ^= u[j]
			}
		}
		out = append(out, t...)
	}
	return out[:n]
}

func acak(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic("sumber angka acak tidak tersedia: " + err.Error())
	}
	return b
}

func buatHash(sandi string) *HashSandi {
	g := acak(16)
	return &HashSandi{g, putaranSandi, pbkdf2([]byte(sandi), g, putaranSandi, 32)}
}

func (h *HashSandi) cocok(sandi string) bool {
	return subtle.ConstantTimeCompare(pbkdf2([]byte(sandi), h.Garam, h.Putaran, len(h.Hash)), h.Hash) == 1
}

var sandiUmum = map[string]bool{"password": true, "12345678": true, "123456789": true, "1234567890": true, "qwertyuiop": true, "qwerty123": true, "admin123": true,
	"administrator": true, "azzurapanel": true, "azzura123": true, "indonesia": true, "sayangku": true, "11111111": true, "password123": true, "bismillah": true}

func cekSandiBaru(s string) error {
	n := utf8.RuneCountInString(s)
	switch {
	case n < 8:
		return galat(400, "sandi minimal 8 huruf atau angka")
	case n > 200:
		return galat(400, "sandi terlalu panjang")
	case sandiUmum[strings.ToLower(s)] || strings.Count(s, s[:1]) == len(s):
		return galat(400, "sandi itu terlalu mudah ditebak, pakai yang lain")
	}
	return nil
}

// panelDiInternet menjawab apakah halaman masuk panel bisa dibuka dari internet.
func (d Data) panelDiInternet() bool {
	return d.Cepat != nil && d.Cepat.Tujuan == "panel" || d.Cloudflare != nil && slices.ContainsFunc(d.Cloudflare.Alamat, func(a AlamatPublik) bool { return a.Tujuan == "panel" })
}

// Token dipakai API dan MCP. Yang disimpan hanya hash-nya.
type Token struct {
	ID       string     `json:"id"`
	Nama     string     `json:"nama"`
	Izin     string     `json:"izin"`
	Hash     string     `json:"hash"`
	Dibuat   time.Time  `json:"dibuat"`
	Habis    *time.Time `json:"habis,omitempty"`
	Terakhir *time.Time `json:"terakhir,omitempty"`
}

// Sesi adalah satu browser yang sudah masuk.
type Sesi struct {
	Hash   string    `json:"hash"`
	Dibuat time.Time `json:"dibuat"`
	Habis  time.Time `json:"habis"`
}

func hashKunci(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func kunciAcak() string         { return base64.RawURLEncoding.EncodeToString(acak(32)) }

// Pelaku adalah siapa yang meminta sesuatu ke panel.
type Pelaku struct {
	Lewat string // web, api, mcp
	Nama  string
	Izin  Izin
	IP    string
	sesi  string
	boleh []string // token plugin: operasi yang didaftarkan di manifesnya
}

// bolehOp menolak operasi di luar daftar yang diminta plugin di manifesnya.
func (o *Pelaku) bolehOp(id string) error {
	if o.Lewat == "plugin" && !slices.Contains(o.boleh, id) {
		return galat(403, "%s tidak meminta izin untuk %s di manifesnya", o.Nama, id)
	}
	return nil
}

// namaCookie dibedakan antara HTTP dan HTTPS, karena browser menolak cookie HTTP menimpa cookie HTTPS bernama sama.
func namaCookie(r *http.Request) string {
	if terenkripsi(r) {
		return "__Host-azzura"
	}
	return "azzura"
}

// asalSah menolak permintaan yang dikirim dari halaman web lain.
func asalSah(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	return err == nil && u.Host != "" && strings.EqualFold(u.Host, r.Host)
}

// siapa mengenali peminta dari token (API, MCP) atau cookie sesi (web).
func (p *Panel) siapa(r *http.Request, lewat string) (*Pelaku, error) {
	if !asalSah(r) {
		return nil, galat(403, "permintaan dari alamat web lain ditolak")
	}
	if a := r.Header.Get("Authorization"); a != "" {
		jenis, t, _ := strings.Cut(a, " ")
		if !strings.EqualFold(jenis, "Bearer") {
			return nil, galat(401, "pakai Authorization: Bearer <token>")
		}
		return p.dariToken(strings.TrimSpace(t), lewat, ipDari(r))
	}
	if lewat == "mcp" {
		return nil, galat(401, "MCP butuh token. Buat di halaman API & MCP, lalu kirim sebagai Authorization: Bearer <token>")
	}
	c, err := r.Cookie(namaCookie(r))
	if err != nil || c.Value == "" {
		return nil, galat(401, "belum masuk")
	}
	h, kini := hashKunci(c.Value), time.Now()
	for _, s := range p.simpan.Lihat().Sesi {
		if subtle.ConstantTimeCompare([]byte(s.Hash), []byte(h)) == 1 && kini.Before(s.Habis) {
			if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get(tajukTulis) == "" {
				return nil, galat(403, "permintaan ditolak: tidak berasal dari halaman panel")
			}
			return &Pelaku{Lewat: "web", Nama: "admin", Izin: IzinPenuh, IP: ipDari(r), sesi: h}, nil
		}
	}
	return nil, galat(401, "sesi sudah habis, silakan masuk lagi")
}

func (p *Panel) dariToken(t, lewat, ip string) (*Pelaku, error) {
	if o := p.pelakuPlugin(t, ip); o != nil {
		if lewat == "mcp" {
			return nil, galat(403, "token plugin hanya untuk API")
		}
		return o, nil
	}
	tunggu := p.batas.Sisa(ip)
	if tunggu > 0 {
		return nil, galat(429, "terlalu banyak percobaan, coba lagi %d detik lagi", int(tunggu.Seconds())+1)
	}
	h, kini := hashKunci(t), time.Now()
	for _, x := range p.simpan.Lihat().Token {
		if subtle.ConstantTimeCompare([]byte(x.Hash), []byte(h)) != 1 {
			continue
		}
		if x.Habis != nil && kini.After(*x.Habis) {
			return nil, galat(401, "token %q sudah kedaluwarsa", x.Nama)
		}
		izin, ok := izinDari(x.Izin)
		if !ok {
			return nil, galat(401, "token %q tidak punya izin yang sah", x.Nama)
		}
		if x.Terakhir == nil || kini.Sub(*x.Terakhir) > jedaCatatPaka {
			_ = p.simpan.Ubah(func(d *Data) error {
				for i := range d.Token {
					if d.Token[i].ID == x.ID {
						d.Token[i].Terakhir = &kini
					}
				}
				return nil
			})
		}
		return &Pelaku{Lewat: lewat, Nama: x.Nama, Izin: izin, IP: ip}, nil
	}
	p.batas.Gagal(ip)
	return nil, galat(401, "token tidak dikenal")
}

func (p *Panel) mulaiSesi(w http.ResponseWriter, r *http.Request) error {
	k, kini := kunciAcak(), time.Now()
	err := p.simpan.Ubah(func(d *Data) error {
		hidup := []Sesi{}
		for _, s := range d.Sesi {
			if kini.Before(s.Habis) {
				hidup = append(hidup, s)
			}
		}
		if len(hidup) >= maksSesi {
			hidup = hidup[len(hidup)-maksSesi+1:]
		}
		d.Sesi = append(hidup, Sesi{Hash: hashKunci(k), Dibuat: kini, Habis: kini.Add(umurSesi)})
		return nil
	})
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: namaCookie(r), Value: k, Path: "/", HttpOnly: true, Secure: terenkripsi(r), SameSite: http.SameSiteStrictMode, MaxAge: int(umurSesi.Seconds())})
	return nil
}

// Pembatas memperlambat orang yang menebak sandi atau token: makin sering salah, makin lama menunggu.
type Pembatas struct {
	mu   sync.Mutex
	per  map[string]*percobaan
	jam  func() time.Time
	uji  sync.Mutex // satu pemeriksaan sandi pada satu waktu, supaya CPU STB tidak habis
	antr chan struct{}
}

type percobaan struct {
	gagal  int
	sampai time.Time
	akhir  time.Time
}

func buatPembatas() *Pembatas {
	return &Pembatas{per: map[string]*percobaan{}, jam: time.Now, antr: make(chan struct{}, 4)}
}

// perAlamat menyatukan alamat IPv6 serumah, karena satu pelanggan mendapat jutaan alamat di bawah awalan yang sama.
func perAlamat(ip string) string {
	if a, err := netip.ParseAddr(ip); err == nil && a.Is6() {
		if q, err := a.WithZone("").Prefix(64); err == nil {
			return q.String()
		}
	}
	return ip
}

func (b *Pembatas) Sisa(ip string) time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	if c := b.per[perAlamat(ip)]; c != nil {
		if d := c.sampai.Sub(b.jam()); d > 0 {
			return d
		}
	}
	return 0
}

func (b *Pembatas) Gagal(ip string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	ip = perAlamat(ip)
	kini := b.jam()
	for k, c := range b.per {
		if kini.Sub(c.akhir) > time.Hour {
			delete(b.per, k)
		}
	}
	c := b.per[ip]
	if c == nil {
		c = &percobaan{}
		b.per[ip] = c
	}
	c.gagal++
	c.akhir = kini
	if n := c.gagal - 5; n >= 0 {
		if n > 5 {
			n = 5
		}
		c.sampai = kini.Add(30 * time.Second << uint(n)) // 30 detik sampai 16 menit
	}
}

func (b *Pembatas) Berhasil(ip string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.per, perAlamat(ip))
}

const (
	semuaLuar     = "semua dari internet"
	maksGagalLuar = 40 // per jam
)

// GagalLuar menghitung semua percobaan yang salah dari internet, karena penebak bisa berganti-ganti alamat.
func (b *Pembatas) GagalLuar() {
	b.mu.Lock()
	defer b.mu.Unlock()
	kini, c := b.jam(), b.per[semuaLuar]
	if c == nil || kini.Sub(c.akhir) > time.Hour {
		c = &percobaan{akhir: kini}
		b.per[semuaLuar] = c
	}
	if c.gagal++; c.gagal >= maksGagalLuar {
		c.gagal, c.akhir, c.sampai = 0, kini, kini.Add(15*time.Minute)
	}
}

// ujiSandi memeriksa sandi yang diketik. Kalau penebaknya datang dari internet, yang di jaringan rumah tetap bisa masuk.
func (p *Panel) ujiSandi(r *http.Request, cocok func() bool) error {
	return p.ujiBertahap(r, func() error {
		if !cocok() {
			return errors.New("salah")
		}
		return nil
	})
}

// errKurangKode: sandinya benar, tetapi kode verifikasi dua langkahnya belum dikirim. Ini tidak dihitung sebagai
// tebakan salah, dan hitungan tebakan yang sudah ada juga tidak dihapus.
var errKurangKode = errors.New("kode verifikasi belum diisi")

// ujiBertahap seperti ujiSandi, untuk pemeriksaan yang bisa berhenti di tengah dengan errKurangKode.
func (p *Panel) ujiBertahap(r *http.Request, cocok func() error) error {
	luar := dariTunnel(r)
	if t := p.batas.Sisa(semuaLuar); luar && t > 0 {
		return galat(429, "terlalu banyak percobaan dari internet. Coba lagi %d menit lagi, atau buka panel dari jaringan rumah", int(t.Minutes())+1)
	}
	err := p.batas.Uji(ipDari(r), cocok)
	if luar && statusGalat(err) == 401 {
		p.batas.GagalLuar()
	}
	return err
}

// Uji memeriksa rahasia dengan batas percobaan. Hanya beberapa yang boleh mengantre.
func (b *Pembatas) Uji(ip string, cocok func() error) error {
	if t := b.Sisa(ip); t > 0 {
		return galat(429, "terlalu banyak percobaan, coba lagi %d detik lagi", int(t.Seconds())+1)
	}
	select {
	case b.antr <- struct{}{}:
		defer func() { <-b.antr }()
	default:
		return galat(429, "panel sedang sibuk, coba sebentar lagi")
	}
	b.uji.Lock()
	err := cocok()
	b.uji.Unlock()
	switch {
	case err == errKurangKode:
		return err
	case err != nil:
		b.Gagal(ip)
		return galat(401, "salah, coba lagi")
	}
	b.Berhasil(ip)
	return nil
}

func angkaAcak(n int) string {
	var s strings.Builder
	for i := 0; i < n; i++ {
		x, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			panic(err)
		}
		s.WriteByte(byte('0' + x.Int64()))
	}
	return s.String()
}

// sandiAcak membuat sandi database tanpa huruf yang mudah tertukar (0/O, 1/l/I).
func sandiAcak(n int) string {
	const huruf = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	var s strings.Builder
	for i := 0; i < n; i++ {
		x, err := rand.Int(rand.Reader, big.NewInt(int64(len(huruf))))
		if err != nil {
			panic(err)
		}
		s.WriteByte(huruf[x.Int64()])
	}
	return s.String()
}
