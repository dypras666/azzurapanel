package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// WAF menyaring permintaan ke alamat publik sebelum sampai ke aplikasi, container, atau port di STB. Isinya satu pendengar
// di dalam panel: cloudflared mengirim ke sini, lalu yang lolos diteruskan ke tujuannya. Panel sendiri tidak pernah lewat sini.
// Yang diperiksa hanya metode, alamat, dan tajuk permintaan. Isi permintaan (formulir, unggahan) tidak dibaca, karena
// membacanya berarti menampungnya dulu di RAM.

// PortWAF: WAF mendengarkan di 127.0.0.1 saja. Port ini selalu dianggap milik panel.
const PortWAF = 8087

const (
	batasBawaanWAF  = 300              // permintaan per menit dari satu alamat
	maksAlamatURL   = 4096             // byte, termasuk isian di belakang tanda tanya
	maksIngatWAF    = 10000            // alamat IP yang diingat sekaligus
	maksKejadianWAF = 100              // kejadian terakhir yang bisa dilihat
	tolakanBlokir   = 20               // penolakan sebanyak ini ...
	jendelaBlokir   = 10 * time.Minute // ... dalam waktu ini membuat alamatnya diblokir
	lamaBlokir      = time.Hour
)

// Nama aturan muncul di daftar kejadian, jadi tidak boleh berganti-ganti.
const (
	aturanDiblokir = "alamat-diblokir"
	aturanBatas    = "batas-permintaan"
	aturanMetode   = "metode"
	aturanPanjang  = "url-panjang"
	aturanRahasia  = "berkas-rahasia"
	aturanNaik     = "jalur-naik"
	aturanNol      = "byte-nol"
	aturanCelah    = "percobaan-celah"
	aturanShell    = "perintah-shell"
	aturanSQL      = "sisipan-sql"
	aturanSkrip    = "sisipan-skrip"
	aturanPemindai = "program-pemindai"
)

// SetelanWAF disimpan di panel.json. Kosong (nil) berarti bawaan: mode blokir, 300 permintaan per menit, tanpa pengecualian.
type SetelanWAF struct {
	Mode    string   `json:"mode"`  // blokir atau pantau
	Batas   int      `json:"batas"` // permintaan per menit dari satu alamat IP
	Kecuali []string `json:"kecuali,omitempty"`
}

func (d Data) setelanWAF() SetelanWAF {
	s := SetelanWAF{}
	if d.WAF != nil {
		s = *d.WAF
	}
	if s.Mode == "" {
		s.Mode = "blokir"
	}
	if s.Batas == 0 {
		s.Batas = batasBawaanWAF
	}
	return s
}

// keadaanWAF adalah ingatan panel tentang WAF selama berjalan (field Panel.waf).
type keadaanWAF struct {
	jam   func() time.Time // diganti saat uji
	sejak time.Time

	mu        sync.Mutex
	alamat    map[netip.Addr]*tamuWAF
	baru      *tamuWAF // yang paling akhir meminta
	lama      *tamuWAF // yang paling lama diam, dibuang lebih dulu
	diperiksa int
	diblokir  int
	kejadian  []KejadianWAF
	posisi    int // tempat kejadian berikutnya setelah daftarnya penuh

	kunciDengar sync.Mutex
	ctx         context.Context // umur panel, untuk mencoba mendengarkan lagi
	port        int             // diisi saat uji. 0: PortWAF
	gagal       error           // alasan pendengarnya tidak jalan
}

// tamuWAF adalah catatan satu alamat IP. Waktunya dihitung sejak panel menyala, jadi tidak kacau saat jam STB dibetulkan.
type tamuWAF struct {
	ip               netip.Addr
	sebelum, sesudah *tamuWAF
	mulai, terakhir  time.Duration // awal menit yang sedang dihitung, dan permintaan terakhir
	jumlah           int
	diblokirSampai   time.Duration
	tolakan          *[tolakanBlokir]time.Duration // baru dibuat saat ada yang ditolak
	posisi           int
}

// KejadianWAF adalah satu permintaan yang ditolak, atau yang seharusnya ditolak di mode pantau.
type KejadianWAF struct {
	Waktu    time.Time `json:"waktu"`
	IP       string    `json:"ip"`
	Host     string    `json:"host"`
	Jalur    string    `json:"jalur"` // tanpa isian di belakang tanda tanya, karena bisa berisi rahasia
	Aturan   string    `json:"aturan"`
	Tindakan string    `json:"tindakan"` // ditolak atau dipantau
}

// ---- aturan ----

// Batas di sekitar sebuah pola, supaya nama yang hanya mirip tidak ikut kena.
const (
	polaBebas  = iota
	polaKata   // di sebelahnya bukan huruf atau angka
	polaRuas   // akhir satu ruas jalur
	polaBerkas // akhir ruas, atau akhiran nama berkas
	polaSetel  // berkas .env, kecuali contohnya yang memang untuk dibagikan
	polaAtribut
)

type polaWAF struct {
	teks        string // huruf kecil
	aturan      string
	awal, akhir uint8
	jangkar     int // letak huruf yang paling jarang muncul, tempat pencarian dimulai
}

// saringanWAF mencari semua pola dalam sekali jalan: tiap byte hanya dibandingkan dengan pola yang jangkarnya byte itu.
type saringanWAF struct {
	nomor [256]uint8
	pola  [][]polaWAF
}

// urutanSering: dari yang paling sering muncul di alamat web. Yang tidak ada di sini dianggap jarang.
const urutanSering = " etaoinsr/lhdcum=f&-.pgwybvkxjqz0123456789"

func buatSaringan(l ...[]polaWAF) *saringanWAF {
	s := &saringanWAF{pola: make([][]polaWAF, 1)}
	for _, q := range slices.Concat(l...) {
		jarang := -1
		for i := range len(q.teks) {
			n := strings.IndexByte(urutanSering, q.teks[i])
			if n < 0 {
				n = len(urutanSering)
			}
			if n > jarang {
				jarang, q.jangkar = n, i
			}
		}
		c := q.teks[q.jangkar]
		if s.nomor[c] == 0 {
			s.nomor[c] = uint8(len(s.pola))
			s.pola = append(s.pola, nil)
		}
		s.pola[s.nomor[c]] = append(s.pola[s.nomor[c]], q)
	}
	return s
}

func (s *saringanWAF) cari(b []byte) string {
	for i, c := range b {
		n := s.nomor[c]
		if n == 0 {
			continue
		}
		l := s.pola[n]
		for j := range l {
			q := &l[j]
			dari := i - q.jangkar
			sampai := dari + len(q.teks)
			if dari >= 0 && sampai <= len(b) && b[dari] == q.teks[0] && string(b[dari:sampai]) == q.teks && q.batasCocok(b[:dari], b[sampai:]) {
				return q.aturan
			}
		}
	}
	return ""
}

func hurufAngkaWAF(c byte) bool { return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' }

func (q *polaWAF) batasCocok(depan, belakang []byte) bool {
	switch q.awal {
	case polaKata:
		if len(depan) > 0 && hurufAngkaWAF(depan[len(depan)-1]) {
			return false
		}
	case polaAtribut: // onerror= di dalam tag HTML, bukan nama isian seperti ?onerror=lanjut
		if len(depan) == 0 {
			return false
		}
		if c := depan[len(depan)-1]; hurufAngkaWAF(c) || c == '&' || c == '_' || c == '-' || c == '.' {
			return false
		}
	}
	if len(belakang) == 0 {
		return true
	}
	c := belakang[0]
	switch q.akhir {
	case polaKata:
		return !hurufAngkaWAF(c)
	case polaRuas:
		return c == '/' || c == ';'
	case polaBerkas:
		return c == '/' || c == ';' || c == '.' || c == '~'
	case polaSetel:
		if hurufAngkaWAF(c) {
			return false
		}
		for _, x := range []string{".example", ".sample", ".template", ".dist"} {
			if string(belakang) == x {
				return false
			}
		}
	}
	return true
}

func polaBiasa(aturan string, teks ...string) []polaWAF {
	return polaBatas(aturan, polaBebas, polaBebas, teks...)
}

func polaBatas(aturan string, awal, akhir uint8, teks ...string) []polaWAF {
	out := []polaWAF{}
	for _, t := range teks {
		out = append(out, polaWAF{teks: t, aturan: aturan, awal: awal, akhir: akhir})
	}
	return out
}

// perintahShell: $(perintah) dan `perintah` hanya ditolak kalau isinya memang perintah. Tanda itu sendiri wajar muncul di
// pencarian, misalnya potongan kode seperti $(document) atau teks yang diapit tanda petik miring.
func perintahShell() []string {
	out := []string{}
	for _, awal := range []string{"$(", "$( ", "`", "` "} {
		for _, p := range []string{"id", "whoami", "uname", "wget", "curl", "sleep", "ping", "nc", "ncat", "bash", "sh", "cat", "ls", "echo", "rm", "python", "python3",
			"perl", "php", "nslookup", "dig", "busybox", "chmod", "base64", "printf", "env", "pwd", "touch", "kill"} {
			out = append(out, awal+p)
		}
	}
	return out
}

// Aturannya sengaja hati-hati: hanya yang tidak pernah dibutuhkan situs yang wajar. Halaman masuk CMS seperti /wp-login.php
// dan /admin tidak termasuk, karena bisa saja memang dipakai.
var (
	polaLog4j = polaBiasa(aturanCelah, "${jndi:", "${lower:", "${upper:", "${::-", "${${")

	saringJalur = buatSaringan(polaLog4j,
		polaBatas(aturanRahasia, polaBebas, polaSetel, "/.env"),
		polaBatas(aturanRahasia, polaBebas, polaRuas, "/.git", "/.svn", "/.hg", "/.aws", "/.ssh", "/.git-credentials", "/.htpasswd", "/.npmrc", "/.pgpass",
			"/.my.cnf", "/.bash_history", "/.docker/config.json", "/.kube/config"),
		polaBatas(aturanRahasia, polaBebas, polaBerkas, "/id_rsa", "/id_dsa", "/id_ecdsa", "/id_ed25519", "/wp-config.php"),
		polaBatas(aturanNaik, polaBebas, polaRuas, "/.."),
		polaBiasa(aturanNaik, "\xc0\xae", "\xc0\xaf"), // titik dan garis miring yang ditulis dengan UTF-8 yang tidak sah
		polaBiasa(aturanNol, "\x00"),
		polaBatas(aturanCelah, polaBebas, polaRuas, "/eval-stdin.php", "/_ignition/execute-solution"),
	)

	saringIsian = buatSaringan(polaLog4j,
		polaBiasa(aturanNaik, "../../"), // satu ../ masih wajar, misalnya ?kembali=../beranda
		polaBiasa(aturanNol, "\x00"),
		polaBiasa(aturanCelah, "php://input", "php://filter", "<?php", "function=call_user_func_array"),
		polaBatas(aturanShell, polaBebas, polaKata, perintahShell()...),
		polaBiasa(aturanShell, "/etc/passwd", "/etc/shadow", "/proc/self/environ", "${ifs}",
			";cat /", "; cat /", "|cat /", "| cat /", "&cat /", "& cat /", ";wget http", "; wget http", "|wget http", "| wget http",
			";curl http", "; curl http", "|curl http", "| curl http", ";rm -rf", "; rm -rf"),
		polaBiasa(aturanSQL, "union select", "union all select", "union distinct select", "union(select", "union (select", "sleep(", "benchmark(", "information_schema",
			"' or '1'='1", "' or 'a'='a", "' or ''='", "' or 1=1", "\" or \"1\"=\"1", "\" or 1=1", "') or ('1'='1", " or 1=1--", " or 1=1 --",
			"waitfor delay '", "extractvalue(", "updatexml(", "load_file(", "into outfile '", "into dumpfile '", "xp_cmdshell", ";drop table", "; drop table"),
		polaBiasa(aturanSkrip, "<script", "javascript:", "vbscript:"),
		polaBatas(aturanSkrip, polaAtribut, polaBebas, "onerror=", "onerror =", "onload=", "onload =", "onmouseover="),
	)

	saringTajuk    = buatSaringan(polaLog4j)
	saringPemindai = buatSaringan(polaBatas(aturanPemindai, polaKata, polaKata, "sqlmap", "nikto", "nmap", "masscan", "zgrab", "nuclei", "wpscan", "dirbuster", "gobuster", "acunetix"))
)

var kolamPeriksa = sync.Pool{New: func() any { return new([maksAlamatURL]byte) }}

func heksaWAF(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// ratakanWAF membuka satu lapis penulisan %XX di tempat, mengecilkan huruf, dan menyeragamkan garis miring. Di isian, spasi
// yang berderet dan komentar SQL kosong yang dipakai untuk mengelabui saringan menjadi satu spasi.
// ganda = hasilnya masih mengandung %XX, jadi alamatnya ditulis berlapis dua.
func ratakanWAF(b []byte, isian bool) (hasil []byte, ganda bool) {
	n, persen := 0, false
	for i := 0; i < len(b); i++ {
		c := b[i]
		if hurufAngkaWAF(c) { // sebagian besar isinya, dan tidak perlu diapa-apakan
			b[n] = c
			n++
			continue
		}
		if c == '%' && i+2 < len(b) {
			x, ok1 := heksaWAF(b[i+1])
			y, ok2 := heksaWAF(b[i+2])
			if ok1 && ok2 {
				c = x<<4 | y
				i += 2
				persen = persen || c == '%'
			} else {
				persen = true // %%32 dan sejenisnya baru terbentuk setelah lapis pertama dibuka
			}
		} else if c == '+' && isian {
			c = ' '
		}
		switch {
		case c >= 'A' && c <= 'Z':
			c += 'a' - 'A'
		case c == '\\':
			c = '/'
		}
		if isian {
			if c == '/' && n >= 3 && b[n-1] == '*' && b[n-2] == '*' && b[n-3] == '/' {
				n, c = n-3, ' '
			}
			if c >= '\t' && c <= '\r' {
				c = ' '
			}
			if c == ' ' && n > 0 && b[n-1] == ' ' {
				continue
			}
		}
		b[n] = c
		n++
	}
	b = b[:n]
	if persen {
		for i := 0; i+2 < n; i++ {
			if b[i] == '%' {
				_, ok1 := heksaWAF(b[i+1])
				_, ok2 := heksaWAF(b[i+2])
				if ok1 && ok2 {
					return b, true
				}
			}
		}
	}
	return b, false
}

func saringTeks(ruang []byte, s string, isian bool, saring *saringanWAF) string {
	if s == "" {
		return ""
	}
	b, ganda := ratakanWAF(ruang[:copy(ruang, s)], isian)
	if x := saring.cari(b); x != "" || !ganda {
		return x
	}
	// Alamat berlapis dua tidak ditolak begitu saja: alamat kembali di dalam alamat memang tertulis seperti itu.
	b, _ = ratakanWAF(b, isian)
	return saring.cari(b)
}

// jalurDanIsian memecah alamat persis seperti yang dikirim, sebelum dirapikan siapa pun.
func jalurDanIsian(r *http.Request) (jalur, isian string) {
	if strings.HasPrefix(r.RequestURI, "/") {
		jalur, isian, _ = strings.Cut(r.RequestURI, "?")
		return jalur, isian
	}
	return r.URL.EscapedPath(), r.URL.RawQuery
}

// periksaWAF mencocokkan satu permintaan dengan aturan. Kosong berarti boleh lewat.
func periksaWAF(r *http.Request) (aturan string, status int) {
	switch r.Method {
	case http.MethodTrace, "TRACK", http.MethodConnect:
		return aturanMetode, http.StatusMethodNotAllowed
	}
	if len(r.RequestURI) > maksAlamatURL {
		return aturanPanjang, http.StatusRequestURITooLong
	}
	ruang := kolamPeriksa.Get().(*[maksAlamatURL]byte)
	defer kolamPeriksa.Put(ruang)
	jalur, isian := jalurDanIsian(r)
	if x := saringTeks(ruang[:], jalur, false, saringJalur); x != "" {
		return x, http.StatusForbidden
	}
	if x := saringTeks(ruang[:], isian, true, saringIsian); x != "" {
		return x, http.StatusForbidden
	}
	kecilkan := func(s string) []byte {
		b := ruang[:copy(ruang[:], s)]
		for i, c := range b {
			if c >= 'A' && c <= 'Z' {
				b[i] = c + 'a' - 'A'
			}
		}
		return b
	}
	for _, nilai := range r.Header {
		for _, s := range nilai {
			if strings.HasPrefix(s, "() {") { // celah lama di bash
				return aturanCelah, http.StatusForbidden
			}
			// Tajuk yang lebih panjang dari ruangnya diperiksa mulai dari tanda ${ yang pertama.
			for i := strings.Index(s, "${"); i >= 0; {
				s = s[i:]
				if x := saringTajuk.cari(kecilkan(s)); x != "" {
					return x, http.StatusForbidden
				}
				if len(s) <= maksAlamatURL {
					break
				}
				s = s[maksAlamatURL-16:] // sedikit bertumpuk, supaya pola di perbatasan tidak terlewat
				i = strings.Index(s, "${")
			}
		}
	}
	for _, s := range r.Header["User-Agent"] {
		if x := saringPemindai.cari(kecilkan(s)); x != "" {
			return x, http.StatusForbidden
		}
	}
	return "", 0
}

// ---- ingatan per alamat IP ----

// ipWAF memberi alamat pengunjung. Tajuk dari Cloudflare dipercaya, karena 127.0.0.1 hanya bisa dihubungi program di STB sendiri.
func ipWAF(r *http.Request) netip.Addr {
	if l := r.Header["Cf-Connecting-Ip"]; len(l) > 0 {
		if ip, err := netip.ParseAddr(l[0]); err == nil {
			return ip.Unmap().WithZone("")
		}
	}
	a, _ := netip.ParseAddrPort(r.RemoteAddr)
	return a.Addr().Unmap().WithZone("")
}

// kunciTamu: satu sambungan IPv6 mendapat 2^64 alamat dan bisa berganti sesukanya, jadi yang dihitung jaringannya.
func kunciTamu(ip netip.Addr) netip.Addr {
	if ip.Is6() {
		if x, err := ip.Prefix(64); err == nil {
			return x.Addr()
		}
	}
	return ip
}

func (w *keadaanWAF) lepas(t *tamuWAF) {
	if t.sebelum != nil {
		t.sebelum.sesudah = t.sesudah
	} else {
		w.baru = t.sesudah
	}
	if t.sesudah != nil {
		t.sesudah.sebelum = t.sebelum
	} else {
		w.lama = t.sebelum
	}
	t.sebelum, t.sesudah = nil, nil
}

func (w *keadaanWAF) keDepan(t *tamuWAF) {
	t.sesudah = w.baru
	if w.baru != nil {
		w.baru.sebelum = t
	} else {
		w.lama = t
	}
	w.baru = t
}

// tamu mencari catatan satu alamat, atau membuatnya. Dipanggil dengan kunci dipegang.
func (w *keadaanWAF) tamu(ip netip.Addr, kini time.Duration) *tamuWAF {
	t := w.alamat[ip]
	if t == nil {
		if w.alamat == nil {
			w.alamat = map[netip.Addr]*tamuWAF{}
		}
		t = &tamuWAF{ip: ip, mulai: kini}
		w.alamat[ip] = t
		w.keDepan(t)
	} else if w.baru != t {
		w.lepas(t)
		w.keDepan(t)
	}
	t.terakhir = kini
	// Yang basi dibersihkan sambil lalu, paling banyak dua tiap permintaan.
	for range 2 {
		x := w.lama
		if x == t || len(w.alamat) <= maksIngatWAF && (kini-x.terakhir < jendelaBlokir || kini < x.diblokirSampai) {
			break
		}
		w.lepas(x)
		delete(w.alamat, x.ip)
	}
	return t
}

// hitung mencatat satu permintaan, lalu menjawab apakah alamatnya sedang diblokir atau sudah melewati batas per menit.
func (w *keadaanWAF) hitung(ip netip.Addr, batas int) (aturan string, status int, tunggu time.Duration) {
	kini := w.jam().Sub(w.sejak)
	w.mu.Lock()
	defer w.mu.Unlock()
	w.diperiksa++
	t := w.tamu(kunciTamu(ip), kini)
	if kini < t.diblokirSampai {
		return aturanDiblokir, http.StatusForbidden, 0
	}
	if kini-t.mulai >= time.Minute {
		t.mulai, t.jumlah = kini, 0
	}
	if t.jumlah++; t.jumlah > batas {
		return aturanBatas, http.StatusTooManyRequests, t.mulai + time.Minute - kini
	}
	return "", 0, 0
}

// catatTolak menyimpan satu kejadian, dan memblokir alamat yang terlalu sering ditolak.
func (w *keadaanWAF) catatTolak(ip netip.Addr, host, jalur, aturan string, pantau bool) {
	waktu := w.jam()
	kini := waktu.Sub(w.sejak)
	// Disalin supaya kejadian yang diingat tidak ikut menahan seluruh alamat permintaannya di RAM.
	x := KejadianWAF{Waktu: waktu, IP: ip.String(), Host: host, Jalur: strings.Clone(potong(jalur, 120)), Aturan: aturan, Tindakan: "ditolak"}
	w.mu.Lock()
	defer w.mu.Unlock()
	if pantau {
		x.Tindakan = "dipantau"
	} else {
		w.diblokir++
	}
	if len(w.kejadian) < maksKejadianWAF {
		w.kejadian = append(w.kejadian, x)
	} else {
		w.kejadian[w.posisi] = x
		w.posisi = (w.posisi + 1) % maksKejadianWAF
	}
	// Tanpa tajuk dari Cloudflare semua pengunjung tampak sebagai 127.0.0.1. Memblokirnya berarti menutup situsnya.
	// Yang hanya terlalu cepat juga tidak dihitung: halaman dengan banyak berkas tidak boleh membuat pengunjungnya terblokir sejam.
	if aturan == aturanDiblokir || aturan == aturanBatas || ip.IsLoopback() {
		return
	}
	t := w.tamu(kunciTamu(ip), kini)
	if t.tolakan == nil {
		t.tolakan, t.posisi = new([tolakanBlokir]time.Duration), 0
		for i := range t.tolakan {
			t.tolakan[i] = -1
		}
	}
	t.tolakan[t.posisi] = kini
	t.posisi = (t.posisi + 1) % tolakanBlokir
	if awal := t.tolakan[t.posisi]; awal >= 0 && kini-awal <= jendelaBlokir {
		t.diblokirSampai, t.tolakan = kini+lamaBlokir, nil
	}
}

// lupakan mengosongkan hitungan dan blokir semua alamat, supaya setelan baru tidak mewarisi akibat setelan lama.
func (w *keadaanWAF) lupakan() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.alamat, w.baru, w.lama = nil, nil, nil
}

func (w *keadaanWAF) terakhir() []KejadianWAF {
	w.mu.Lock()
	defer w.mu.Unlock()
	l := slices.Concat(w.kejadian[w.posisi:], w.kejadian[:w.posisi])
	slices.Reverse(l)
	return append([]KejadianWAF{}, l...)
}

func (w *keadaanWAF) angka() (diperiksa, diblokir int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.diperiksa, w.diblokir
}

// ---- meneruskan ----

type kolamSalin struct{ sync.Pool }

func (k *kolamSalin) Get() []byte {
	if b, ok := k.Pool.Get().(*[32 << 10]byte); ok {
		return b[:]
	}
	return new([32 << 10]byte)[:]
}

func (k *kolamSalin) Put(b []byte) { k.Pool.Put((*[32 << 10]byte)(b)) }

var (
	salinWAF = &kolamSalin{}
	// Sambungan menganggur ditutup sebelum programnya menutup lebih dulu (Node dan Bun setelah 5 sampai 10 detik), supaya
	// kiriman formulir tidak jatuh ke sambungan yang baru saja putus.
	angkutWAF = &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
		MaxIdleConns:          32,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       4 * time.Second,
		ResponseHeaderTimeout: 5 * time.Minute, // Cloudflare sendiri menyerah jauh sebelum ini
		ExpectContinueTimeout: time.Second,
		DisableCompression:    true, // jawabannya diteruskan apa adanya
	}
	bisuWAF = log.New(io.Discard, "", 0)
)

func teruskanWAF(w http.ResponseWriter, r *http.Request, a AlamatPublik) {
	tujuan := "127.0.0.1:" + strconv.Itoa(a.Port)
	w.Header()["Content-Type"] = nil // kalau programnya tidak menyebut jenis isinya, jangan ditebak di sini
	(&httputil.ReverseProxy{
		Transport: angkutWAF, BufferPool: salinWAF, ErrorLog: bisuWAF,
		Rewrite: func(x *httputil.ProxyRequest) {
			x.Out.URL.Scheme, x.Out.URL.Host, x.Out.URL.RawQuery = "http", tujuan, x.In.URL.RawQuery
			for _, k := range []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto"} { // tetap seperti yang ditulis Cloudflare
				if v := x.In.Header[k]; v != nil {
					x.Out.Header[k] = v
				}
			}
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			halamanWAF(w, http.StatusBadGateway, "Situs ini sedang tidak menjawab. Coba lagi sebentar lagi.")
		},
	}).ServeHTTP(w, r)
}

// halamanWAF tidak menyebut aturan yang kena, supaya tidak menjadi petunjuk bagi yang mencoba-coba.
func halamanWAF(w http.ResponseWriter, status int, pesan string) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, `<!doctype html><html lang="id"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>`+strconv.Itoa(status)+`</title><p>`+pesan+"</p></html>\n")
}

// tujuanWAF mencari tujuan satu nama. Nama yang tidak dikenal menuju alamat sementara, karena namanya baru diketahui setelah terbuka.
func (d Data) tujuanWAF(host string) (AlamatPublik, bool) {
	a, ada := AlamatPublik{}, false
	if d.Cloudflare != nil {
		for i := range d.Cloudflare.Alamat {
			if d.Cloudflare.Alamat[i].Host == host {
				a, ada = d.Cloudflare.Alamat[i], true
				break
			}
		}
	}
	if !ada && d.Cepat != nil {
		a, ada = *d.Cepat, true
	}
	return a, ada && a.Tujuan != "panel" && a.Port > 0 && a.Port != PortWAF
}

// pintuWAF melayani semua yang dikirim cloudflared ke WAF.
func (p *Panel) pintuWAF() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d := p.simpan.Lihat()
		a, ada := d.tujuanWAF(namaHost(r.Host))
		if !ada {
			halamanWAF(w, http.StatusNotFound, "Alamat ini tidak dipakai.")
			return
		}
		if p.lewatWAF(a) {
			s := d.setelanWAF()
			if p.saringWAF(w, r, a, s) {
				return
			}
		}
		teruskanWAF(p.hitungLalin(w, r, a), r, a)
	})
}

// saringWAF memeriksa satu permintaan. true berarti sudah ditolak dan dijawab.
func (p *Panel) saringWAF(w http.ResponseWriter, r *http.Request, a AlamatPublik, s SetelanWAF) bool {
	ip := ipWAF(r)
	aturan, status, tunggu := p.waf.hitung(ip, s.Batas)
	if aturan == "" {
		aturan, status = periksaWAF(r)
	}
	if aturan == "" {
		return false
	}
	pantau := s.Mode == "pantau"
	jalur, _ := jalurDanIsian(r)
	p.waf.catatTolak(ip, a.Host, jalur, aturan, pantau)
	if pantau {
		return false
	}
	if a.Tujuan == "aplikasi" {
		p.lalin.ditolak(a.Nama, status, r.Method, jalur, aturan)
	}
	pesan := "Permintaan ini ditolak."
	switch status {
	case http.StatusTooManyRequests:
		w.Header().Set("Retry-After", strconv.Itoa(int((tunggu+time.Second-1)/time.Second)))
		pesan = "Terlalu banyak permintaan. Coba lagi sebentar lagi."
	case http.StatusMethodNotAllowed:
		w.Header().Set("Allow", "GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS")
	}
	halamanWAF(w, status, pesan)
	return true
}

// layaniWAF mulai mendengarkan di 127.0.0.1:PortWAF dan langsung kembali. Tidak dipanggil di mode demo.
// Selama bagian WAF mati, yang masuk diteruskan tanpa diperiksa.
func (p *Panel) layaniWAF(ctx context.Context) error {
	p.waf.kunciDengar.Lock()
	defer p.waf.kunciDengar.Unlock()
	p.waf.ctx = ctx
	return p.dengarWAF()
}

// dengarWAF dipanggil dengan kunciDengar dipegang.
func (p *Panel) dengarWAF() error {
	k := &p.waf
	port := k.port
	if port == 0 {
		port = PortWAF
	}
	l, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		k.gagal = galat(409, "port %d yang dibutuhkan WAF tidak bisa dipakai, biasanya karena sudah dipakai program lain. Hentikan dulu program itu, lalu coba lagi", port)
		return fmt.Errorf("%w (%v)", k.gagal, err)
	}
	k.gagal = nil
	// Tanpa batas waktu baca dan tulis, supaya unggahan besar, siaran, dan WebSocket tidak terputus.
	h := &http.Server{Handler: p.pintuWAF(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 128 << 10, ErrorLog: log.New(tanpaBising{}, "", 0)}
	context.AfterFunc(k.ctx, func() {
		c, batal := context.WithTimeout(context.Background(), 5*time.Second)
		defer batal()
		if h.Shutdown(c) != nil {
			_ = h.Close()
		}
	})
	go func() {
		if err := h.Serve(l); !errors.Is(err, http.ErrServerClosed) {
			k.kunciDengar.Lock()
			defer k.kunciDengar.Unlock()
			k.gagal = galat(500, "WAF berhenti mendengarkan: %v", err)
		}
	}()
	return nil
}

// wafSiap memberi alasan kalau WAF tidak bisa dinyalakan, misalnya port-nya dipakai program lain.
// Kalau tadinya gagal, dicoba lagi dulu: port-nya mungkin sudah dilepas.
func (p *Panel) wafSiap() error {
	p.waf.kunciDengar.Lock()
	defer p.waf.kunciDengar.Unlock()
	if p.waf.gagal != nil && p.waf.ctx != nil && p.waf.ctx.Err() == nil {
		_ = p.dengarWAF()
	}
	return p.waf.gagal
}

// lewatWAF menjawab apakah alamat publik ini harus diarahkan ke WAF dulu.
func (p *Panel) lewatWAF(a AlamatPublik) bool {
	if a.Tujuan == "panel" || !p.modulAktif("waf") {
		return false
	}
	s := p.simpan.Lihat().WAF
	return s == nil || !slices.Contains(s.Kecuali, a.Host)
}

// rinciWAF: satu kalimat untuk daftar bagian panel, misalnya "12 dari 3.400 permintaan ditolak sejak panel menyala".
func (p *Panel) rinciWAF() string {
	if err := p.wafSiap(); err != nil {
		return "Tidak berjalan: " + err.Error()
	}
	diperiksa, diblokir := p.waf.angka()
	s := ribuanWAF(diblokir) + " dari " + ribuanWAF(diperiksa) + " permintaan ditolak sejak panel menyala"
	if p.simpan.Lihat().setelanWAF().Mode == "pantau" {
		s += ". Sekarang hanya memantau"
	}
	return s
}

func ribuanWAF(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return s
}

// ---- operasi ----

// opsWAF: waf_lihat (GET /waf) dan waf_setel (PUT /waf).
func (p *Panel) opsWAF() []*Operasi {
	if p.waf.jam == nil {
		p.waf.jam, p.waf.sejak = time.Now, time.Now()
	}
	return []*Operasi{
		{ID: "waf_lihat", Judul: "Lihat WAF", Metode: "GET", Jalur: "/waf", Izin: IzinBaca,
			Ket: "Setelan WAF, alamat publik yang dilindungi, jumlah permintaan yang diperiksa dan ditolak sejak panel menyala, dan 100 kejadian terakhir. WAF memeriksa metode, alamat, dan tajuk permintaan. Isi permintaan seperti formulir dan unggahan tidak diperiksa. Panel sendiri tidak lewat WAF, jadi tidak ada di daftar.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				d := p.simpan.Lihat()
				s, alamat, kecuali := d.setelanWAF(), []map[string]any{}, []string{}
				if d.Cloudflare != nil {
					for _, x := range d.Cloudflare.Alamat {
						if x.Tujuan == "panel" {
							continue
						}
						// Selama perubahan di Cloudflare masih tertunda, alamatnya mungkin belum lewat WAF.
						alamat = append(alamat, map[string]any{"host": x.Host, "dilindungi": p.lewatWAF(x) && !d.Cloudflare.Tertunda})
						if slices.Contains(s.Kecuali, x.Host) {
							kecuali = append(kecuali, x.Host)
						}
					}
				}
				diperiksa, diblokir := p.waf.angka()
				kini := p.waf.jam()
				return map[string]any{"aktif": p.modulAktif("waf"), "mode": s.Mode, "batas": s.Batas, "kecuali": kecuali, "alamat": alamat,
					// Dihitung mundur dari sekarang, karena jam STB baru benar beberapa saat setelah menyala.
					"hitung":   map[string]any{"diperiksa": diperiksa, "diblokir": diblokir, "sejak": kini.Add(-kini.Sub(p.waf.sejak)).Round(time.Second)},
					"terakhir": p.waf.terakhir()}, nil
			}},
		{ID: "waf_setel", Judul: "Ubah setelan WAF", Metode: "PUT", Jalur: "/waf", Izin: IzinPenuh,
			Param: []Param{
				{Nama: "mode", Jenis: "string", Ket: "blokir: permintaan berbahaya ditolak. pantau: hanya dicatat, semuanya tetap diteruskan", Pilihan: []string{"blokir", "pantau"}},
				{Nama: "batas", Jenis: "integer", Ket: "Permintaan terbanyak per menit dari satu alamat IP", Min: 30, Maks: 6000},
				{Nama: "kecuali", Jenis: "daftar", Ket: "Alamat publik yang tidak lewat WAF, misalnya toko.contoh.com. Menggantikan seluruh daftar lama. Kosong: semua dilindungi", Maks: 253},
			},
			Ket: "Mengubah setelan WAF. Yang tidak disebut tidak berubah. Isi permintaan seperti formulir dan unggahan tidak diperiksa WAF. Alamat IP yang ditolak 20 kali dalam 10 menit diblokir satu jam. Mengganti mode atau batas membuka lagi semua alamat IP yang sedang diblokir.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				ulang, lupa := false, false
				if err := p.simpan.Ubah(func(d *Data) error {
					lama := d.setelanWAF()
					s := lama
					if x := a.S("mode"); x != "" {
						s.Mode = x
					}
					if _, ada := a["batas"]; ada {
						s.Batas = a.I("batas")
					}
					if _, ada := a["kecuali"]; ada {
						s.Kecuali = nil
						for _, h := range a.L("kecuali") {
							h = namaHost(strings.TrimSpace(h))
							if d.Cloudflare == nil || !slices.ContainsFunc(d.Cloudflare.Alamat, func(x AlamatPublik) bool { return x.Host == h && x.Tujuan != "panel" }) {
								return galat(400, "%s bukan alamat publik yang bisa dikecualikan. Pilih dari daftar alamat aplikasi, container, atau port", h)
							}
							if !slices.Contains(s.Kecuali, h) {
								s.Kecuali = append(s.Kecuali, h)
							}
						}
					}
					ulang, lupa = !slices.Equal(s.Kecuali, lama.Kecuali), s.Mode != lama.Mode || s.Batas != lama.Batas
					d.WAF = &s
					return nil
				}); err != nil {
					return nil, err
				}
				if lupa {
					p.waf.lupakan()
				}
				if ulang && p.modulAktif("waf") {
					if err := p.arahkanUlang(ctx); err != nil {
						// Kalau gagalnya karena menunggu giliran, belum ada yang menandainya untuk dicoba lagi.
						_ = p.ubahCF(func(x *AkunCloudflare) error { x.Tertunda = true; return nil })
						return beres("Setelan WAF disimpan, tetapi arah alamat publik belum bisa diubah di Cloudflare dan akan dicoba lagi sendiri: %v", err), nil
					}
				}
				return beres("Setelan WAF disimpan"), nil
			}},
	}
}

// tanpaBising membuang pesan TLS yang muncul tiap kali browser menolak sertifikat buatan sendiri.
type tanpaBising struct{}

func (tanpaBising) Write(b []byte) (int, error) {
	if !strings.Contains(string(b), "TLS handshake error") {
		log.Print(strings.TrimSpace(string(b)))
	}
	return len(b), nil
}
