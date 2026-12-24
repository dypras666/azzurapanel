package main

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Halaman sambutan adalah halaman pertama yang dilihat perangkat di hotspot STB: nama tempat, keterangan, daftar
// aplikasi yang bisa dibuka (seperti halaman tautan), kabar, dengan logo dan gambar latar sendiri.
// Pada hotspot tanpa internet halaman ini muncul sendiri begitu perangkat tersambung: DNS perangkat dijawab panel
// dengan alamat STB, jadi pemeriksaan "apakah WiFi ini perlu login" milik HP berakhir di sini.
// Halamannya disusun panel saat diminta, tanpa JavaScript dan tanpa proses tambahan.

const (
	maksTautan       = 24
	maksBerita       = 10
	maksGambarSambut = 3 << 20
)

// Tampilan halaman sambutan ditentukan tiga hal yang bisa dipadukan bebas: warna (templat), tata letak, dan urutan
// bloknya. Satu warna hanya berupa tujuh variabel: dasar, teks, teks redup, kartu, garis, aksen, dan teks di atas aksen.
var warnaSambutan = [][8]string{
	{"terang", "#f4f6f8", "#16202a", "#5b6875", "#fff", "#dde3e9", "#0b6bcb", "#fff"},
	{"gelap", "#0f141a", "#eef2f6", "#9aa7b4", "#19212b", "#2a3541", "#5cb0ff", "#06121f"},
	{"laut", "#e6f4f7", "#0b2e3a", "#3f6672", "#fff", "#bfe0e8", "#087f9c", "#fff"},
	{"senja", "#fff1e6", "#3a1d0e", "#7a513a", "#fffaf5", "#f3d3bb", "#c8501a", "#fff"},
	{"hutan", "#edf5ee", "#12301c", "#476452", "#fff", "#cbe2d0", "#1d7a3e", "#fff"},
	{"kopi", "#f5ede4", "#2e1d12", "#6f5644", "#fffaf4", "#e3d2c0", "#7a4a24", "#fff"},
	{"anggur", "#f9eef1", "#3a0f1c", "#7a4a56", "#fff", "#ecc9d2", "#a11d45", "#fff"},
	{"lavender", "#f2effa", "#231a3d", "#5f557d", "#fff", "#d9d1f0", "#6541c8", "#fff"},
	{"permen", "#fff0f6", "#3d1027", "#80495f", "#fff", "#f6c9dc", "#d02670", "#fff"},
	{"lemon", "#fffbe0", "#33290a", "#6b5e2b", "#fffef5", "#eadf9a", "#8a6a00", "#fff"},
	{"batu", "#eef0f2", "#1d2227", "#5a636c", "#fff", "#d3d8dd", "#3a4651", "#fff"},
	{"kertas", "#faf7f0", "#2b2a26", "#6b675d", "#fffdf8", "#e2dccd", "#2b2a26", "#faf7f0"},
	{"malam", "#0b1026", "#e9ecff", "#9aa3d0", "#141a3a", "#27305c", "#8ea2ff", "#0a0f2a"},
	{"bara", "#1a0f0d", "#fdeee9", "#c79d92", "#271714", "#4a2a22", "#ff7a4d", "#2a0d04"},
	{"zamrud", "#071a17", "#e6f7f2", "#8fb8ad", "#0e2924", "#1c4038", "#3ddc97", "#032118"},
	{"neon", "#0d0d12", "#f4f4ff", "#a0a0b8", "#17171f", "#2c2c3a", "#c8ff2e", "#121800"},
}

var (
	templatSambutan = namaWarnaSambutan()
	tataSambutan    = []string{"tumpuk", "kisi", "daftar", "spanduk", "pil", "kaca"}
	blokSambutan    = []string{"kepala", "tombol", "kabar"} // kepala: logo, judul, dan keterangan
)

func namaWarnaSambutan() []string {
	out := make([]string, len(warnaSambutan))
	for i, w := range warnaSambutan {
		out[i] = w[0]
	}
	return out
}

// susunanSambutan merapikan urutan blok: yang tidak dikenal dan yang kembar dibuang, yang belum disebut ditaruh di akhir.
func susunanSambutan(l []string) []string {
	out := make([]string, 0, len(blokSambutan))
	for _, x := range append(append([]string{}, l...), blokSambutan...) {
		if slices.Contains(blokSambutan, x) && !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

// pilihanSambutan memberi tahu web semua warna, tata letak, dan blok yang ada, supaya daftarnya hanya ditulis di sini.
func pilihanSambutan() map[string]any {
	warna := make([]map[string]string, len(warnaSambutan))
	for i, w := range warnaSambutan {
		warna[i] = map[string]string{"id": w[0], "dasar": w[1], "teks": w[2], "kartu": w[4], "garis": w[5], "aksen": w[6]}
	}
	return map[string]any{"warna": warna, "tata": tataSambutan, "blok": blokSambutan}
}

// TautanSambutan adalah satu tombol di halaman sambutan: aplikasi di STB (lewat port-nya) atau alamat web lain.
type TautanSambutan struct {
	Judul  string `json:"judul"`
	Ket    string `json:"ket,omitempty"`
	Port   int    `json:"port,omitempty"`   // aplikasi di STB ini
	Alamat string `json:"alamat,omitempty"` // alamat http atau https lain
}

type BeritaSambutan struct {
	Judul   string `json:"judul"`
	Isi     string `json:"isi,omitempty"`
	Tanggal string `json:"tanggal,omitempty"` // tanggal ditulis, 2006-01-02
}

type SetelanSambutan struct {
	Aktif      bool             `json:"aktif"`
	Templat    string           `json:"templat"` // warna
	Tata       string           `json:"tata"`    // tata letak
	Susunan    []string         `json:"susunan"` // urutan blok dari atas ke bawah
	Judul      string           `json:"judul"`
	Keterangan string           `json:"keterangan,omitempty"`
	Tautan     []TautanSambutan `json:"tautan"` // kosong berarti semua aplikasi yang punya port
	Berita     []BeritaSambutan `json:"berita"`
}

func sambutanBawaan() SetelanSambutan {
	return SetelanSambutan{Aktif: true, Templat: templatSambutan[0], Tata: tataSambutan[0], Susunan: susunanSambutan(nil), Judul: "Selamat datang", Tautan: []TautanSambutan{}, Berita: []BeritaSambutan{}}
}

func (s SetelanSambutan) salin() SetelanSambutan {
	s.Tautan, s.Berita = append([]TautanSambutan{}, s.Tautan...), append([]BeritaSambutan{}, s.Berita...)
	if !slices.Contains(templatSambutan, s.Templat) {
		s.Templat = templatSambutan[0]
	}
	if !slices.Contains(tataSambutan, s.Tata) {
		s.Tata = tataSambutan[0]
	}
	s.Susunan = susunanSambutan(s.Susunan)
	return s
}

// pecahBaris memecah "judul | isi | isi" dan menolak yang kosong atau terlalu panjang.
func pecahBaris(s string, jumlah, maks int) ([]string, error) {
	k := strings.SplitN(s, "|", jumlah)
	for i := range k {
		if k[i] = strings.TrimSpace(k[i]); len(k[i]) > maks {
			return nil, galat(400, "%q terlalu panjang, paling banyak %d huruf", potong(k[i], 30), maks)
		}
	}
	if k[0] == "" {
		return nil, galat(400, "baris %q tidak punya judul", potong(s, 40))
	}
	return append(k, make([]string, jumlah-len(k))...), nil
}

// uraiTautan membaca baris "Judul | tujuan | keterangan". Tujuannya nomor port aplikasi di STB atau alamat http(s).
func uraiTautan(l []string) ([]TautanSambutan, error) {
	out := []TautanSambutan{}
	if len(l) > maksTautan {
		return nil, galat(400, "tautan paling banyak %d", maksTautan)
	}
	for _, s := range l {
		k, err := pecahBaris(s, 3, 300)
		if err != nil {
			return nil, err
		}
		t := TautanSambutan{Judul: potong(k[0], 60), Ket: potong(k[2], 120)}
		if n, err := strconv.Atoi(k[1]); err == nil && n >= 1 && n <= 65535 {
			t.Port = n
		} else if u, err := url.Parse(k[1]); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil {
			t.Alamat = u.String()
		} else {
			return nil, galat(400, "tujuan tautan %q harus nomor port aplikasi di STB, misalnya 3000, atau alamat yang diawali http:// atau https://", t.Judul)
		}
		out = append(out, t)
	}
	return out, nil
}

func uraiBerita(l []string, lama []BeritaSambutan) ([]BeritaSambutan, error) {
	out := []BeritaSambutan{}
	if len(l) > maksBerita {
		return nil, galat(400, "kabar paling banyak %d", maksBerita)
	}
	for _, s := range l {
		k, err := pecahBaris(s, 2, 600)
		if err != nil {
			return nil, err
		}
		b := BeritaSambutan{Judul: potong(k[0], 80), Isi: k[1], Tanggal: time.Now().Format("2006-01-02")}
		// Kabar yang isinya tidak berubah tetap memakai tanggal lamanya.
		if i := slices.IndexFunc(lama, func(x BeritaSambutan) bool { return x.Judul == b.Judul && x.Isi == b.Isi }); i >= 0 {
			b.Tanggal = lama[i].Tanggal
		}
		out = append(out, b)
	}
	return out, nil
}

func (p *Panel) berkasGambar(jenis string) string {
	return filepath.Join(p.folder, "sambutan-"+jenis)
}

func (p *Panel) gambarSambutan() map[string]bool {
	out := map[string]bool{}
	for _, j := range []string{"logo", "latar"} {
		st, err := os.Stat(p.berkasGambar(j))
		out[j] = err == nil && st.Size() > 0
	}
	return out
}

// jenisGambar mengenali PNG, JPEG, dan WebP dari awal isinya. Jenis lain ditolak.
func jenisGambar(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(b, []byte{0xff, 0xd8, 0xff}):
		return "image/jpeg"
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image/webp"
	}
	return ""
}

func (p *Panel) opSambutan() *Operasi {
	return &Operasi{ID: "wifi_sambutan", Judul: "Atur halaman sambutan hotspot", Metode: "PUT", Jalur: "/wifi/sambutan", Izin: IzinKelola,
		Ket: "Mengatur halaman yang pertama dilihat perangkat di hotspot STB: judul, keterangan, tombol aplikasi yang bisa dibuka, dan kabar. Pada hotspot tanpa internet halaman ini muncul sendiri begitu perangkat tersambung. Logo dan gambar latar diunggah lewat POST /wifi/gambar?jenis=logo atau latar.",
		Param: []Param{
			{Nama: "aktif", Jenis: "boolean", Ket: "Tampilkan halaman sambutan ke perangkat di hotspot", Bawaan: true},
			{Nama: "templat", Jenis: "string", Ket: "Warna halaman: " + strings.Join(templatSambutan, ", "), Pilihan: templatSambutan, Bawaan: templatSambutan[0]},
			{Nama: "tata", Jenis: "string", Ket: "Tata letak halaman: " + strings.Join(tataSambutan, ", "), Pilihan: tataSambutan, Bawaan: tataSambutan[0]},
			{Nama: "susunan", Jenis: "daftar", Ket: "Urutan blok dari atas ke bawah: " + strings.Join(blokSambutan, ", ") + ". Blok yang tidak disebut ditaruh di akhir", Bawaan: []string{}},
			{Nama: "judul", Jenis: "string", Ket: "Judul besar, misalnya nama toko", Wajib: true, Maks: 60},
			{Nama: "keterangan", Jenis: "teks", Ket: "Kalimat di bawah judul. Boleh beberapa baris", Maks: 600},
			{Nama: "tautan", Jenis: "daftar", Ket: "Tombol di halaman, satu per baris: Judul | tujuan | keterangan. Tujuannya nomor port aplikasi di STB (misalnya 3000) atau alamat http(s). Kosong berarti semua aplikasi di STB yang punya port", Bawaan: []string{}},
			{Nama: "berita", Jenis: "daftar", Ket: "Kabar di bawah tombol, satu per baris: Judul | isi", Maks: 700, Bawaan: []string{}}},
		Jalan: func(ctx context.Context, a Arg) (any, error) {
			s := p.setelanWifi()
			judul := strings.TrimSpace(a.S("judul"))
			if judul == "" {
				return nil, galat(400, "judul wajib diisi")
			}
			tautan, err := uraiTautan(a.L("tautan"))
			if err != nil {
				return nil, err
			}
			berita, err := uraiBerita(a.L("berita"), s.Sambutan.Berita)
			if err != nil {
				return nil, err
			}
			for _, x := range a.L("susunan") {
				if !slices.Contains(blokSambutan, x) {
					return nil, galat(400, "blok %q tidak dikenal. Pilihannya: %s", potong(x, 30), strings.Join(blokSambutan, ", "))
				}
			}
			portalLama := s.portalWifi()
			s.Sambutan = SetelanSambutan{Aktif: a.B("aktif"), Templat: a.S("templat"), Tata: a.S("tata"), Susunan: susunanSambutan(a.L("susunan")), Judul: judul, Keterangan: strings.TrimSpace(a.S("keterangan")), Tautan: tautan, Berita: berita}
			if err := p.simpan.Ubah(func(d *Data) error { d.Wifi = s; return nil }); err != nil {
				return nil, err
			}
			if s.portalWifi() != portalLama { // DNS perangkat dibelokkan atau dikembalikan, jadi pemancarnya dimuat ulang
				return p.tugas.Mulai("Memuat ulang hotspot "+s.SSID, 10*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) {
					if err := p.terapkanWifi(ctx, s, lapor); err != nil {
						return nil, err
					}
					p.tungguDNSWifi(ctx)
					return beres("Halaman sambutan disimpan. Perangkat di hotspot perlu menyambung ulang"), nil
				})
			}
			return beres("Halaman sambutan disimpan"), nil
		}}
}

func (p *Panel) opHapusGambar() *Operasi {
	return &Operasi{ID: "wifi_gambar_hapus", Judul: "Hapus gambar halaman sambutan", Metode: "DELETE", Jalur: "/wifi/gambar", Izin: IzinPenuh,
		Ket:   "Menghapus logo atau gambar latar halaman sambutan.",
		Param: []Param{{Nama: "jenis", Jenis: "string", Ket: "logo atau latar", Wajib: true, Pilihan: []string{"logo", "latar"}}},
		Jalan: func(ctx context.Context, a Arg) (any, error) {
			if err := os.Remove(p.berkasGambar(a.S("jenis"))); err != nil && !os.IsNotExist(err) {
				return nil, err
			}
			return beres("Gambar %s dihapus", a.S("jenis")), nil
		}}
}

// unggahGambarSambutan menyimpan logo atau gambar latar: POST /wifi/gambar?jenis=logo
func (p *Panel) unggahGambarSambutan(w http.ResponseWriter, r *http.Request) error {
	o, err := p.siapa(r, "api")
	if err != nil {
		return err
	}
	if o.Izin < IzinKelola {
		return galat(403, "mengunggah gambar butuh izin kelola")
	}
	if err := errorPertama(o.bolehOp("wifi_gambar"), p.butuhHalaman("wifi")); err != nil {
		return err
	}
	jenis := r.URL.Query().Get("jenis")
	if jenis != "logo" && jenis != "latar" {
		return galat(400, "jenis harus logo atau latar")
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maksGambarSambut))
	if err != nil {
		return galat(413, "gambar terlalu besar, paling besar %d MB", maksGambarSambut>>20)
	}
	if jenisGambar(b) == "" {
		return galat(415, "gambar harus berupa PNG, JPEG, atau WebP")
	}
	err = tulisUtuh(p.berkasGambar(jenis), b)
	p.catat(Catatan{Pelaku: o.Nama, Lewat: o.Lewat, IP: o.IP, Aksi: "Unggah gambar halaman sambutan", Isian: fmt.Sprintf("jenis: %s · %d KB", jenis, len(b)>>10)}, err)
	if err != nil {
		return err
	}
	tulisJSON(w, http.StatusCreated, map[string]any{"pesan": "Gambar " + jenis + " disimpan", "ukuran": len(b)})
	return nil
}

// belokSambutan mengarahkan perangkat di hotspot ke halaman sambutan: saat HP memeriksa apakah WiFi ini perlu login,
// dan saat orang membuka http://<alamat STB>/ tanpa nomor port. Panel sendiri tetap terbuka di port-nya.
func (p *Panel) belokSambutan(w http.ResponseWriter, r *http.Request) bool {
	if !p.dariHotspot(r) || r.TLS != nil || r.URL.Path == "/sambutan" || strings.HasPrefix(r.URL.Path, "/sambutan/") {
		return false
	}
	if !p.simpan.Lihat().Wifi.Sambutan.Aktif {
		return false
	}
	if _, _, err := net.SplitHostPort(r.Host); err == nil && p.hostSah(r.Host) {
		return false // alamat panel lengkap dengan port-nya: memang mau membuka panel
	}
	w.Header().Set("Cache-Control", "no-store")
	if p.tamuSambutan(r, false) && jawabPeriksaJaringan(w, r) {
		return true
	}
	http.Redirect(w, r, fmt.Sprintf("http://%s/sambutan/", net.JoinHostPort(jaringanHotspot.Addr().String(), strconv.Itoa(p.port))), http.StatusFound)
	return true
}

const umurTamu = 12 * time.Hour

// tamuSambutan memberi tahu apakah perangkat ini sudah melihat halaman sambutan. Dengan catat=true perangkatnya dicatat.
func (p *Panel) tamuSambutan(r *http.Request, catat bool) bool {
	a, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip, kini := a.Addr().Unmap(), time.Now()
	p.wifi.mu.Lock()
	defer p.wifi.mu.Unlock()
	if !catat {
		return kini.Sub(p.wifi.tamu[ip]) < umurTamu
	}
	if p.wifi.tamu == nil {
		p.wifi.tamu = map[netip.Addr]time.Time{}
	}
	if len(p.wifi.tamu) >= 256 { // lebih banyak dari alamat yang dibagikan hotspot: buang yang sudah lama
		for k, t := range p.wifi.tamu {
			if kini.Sub(t) >= umurTamu {
				delete(p.wifi.tamu, k)
			}
		}
	}
	p.wifi.tamu[ip] = kini
	return true
}

// jawabPeriksaJaringan menjawab pemeriksaan "apakah WiFi ini tersambung" dari HP dan laptop dengan jawaban yang
// mereka harapkan. Tanpa ini iPhone memutus hotspot yang tidak punya internet begitu jendela sambutannya ditutup.
func jawabPeriksaJaringan(w http.ResponseWriter, r *http.Request) bool {
	h, jalur := w.Header(), strings.ToLower(r.URL.Path)
	teks := func(jenis, isi string) bool {
		h.Set("Content-Type", jenis)
		if r.Method != http.MethodHead {
			_, _ = io.WriteString(w, isi)
		}
		return true
	}
	switch {
	case strings.HasSuffix(jalur, "/generate_204"), strings.HasSuffix(jalur, "/gen_204"): // Android dan Chrome
		w.WriteHeader(http.StatusNoContent)
		return true
	case strings.HasSuffix(jalur, "/hotspot-detect.html"), strings.HasSuffix(jalur, "/library/test/success.html"), strings.Contains(r.UserAgent(), "CaptiveNetworkSupport"): // iPhone, iPad, Mac
		return teks("text/html", "<HTML><HEAD><TITLE>Success</TITLE></HEAD><BODY>Success</BODY></HTML>")
	case strings.HasSuffix(jalur, "/connecttest.txt"): // Windows
		return teks("text/plain", "Microsoft Connect Test")
	case strings.HasSuffix(jalur, "/ncsi.txt"):
		return teks("text/plain", "Microsoft NCSI")
	case strings.HasSuffix(jalur, "/success.txt"), strings.HasSuffix(jalur, "/canonical.html"): // Firefox
		return teks("text/plain", "success\n")
	}
	return false
}

// tautanSambutan memberi tombol yang tampil: pilihan pemilik STB, atau semua aplikasi dan plugin yang punya halaman web.
func (p *Panel) tautanSambutan(s *SetelanSambutan) []TautanSambutan {
	if len(s.Tautan) > 0 {
		return s.Tautan
	}
	out := []TautanSambutan{}
	if p.modulAktif("aplikasi") {
		for _, x := range p.semuaSpek() {
			if x.Port > 0 {
				out = append(out, TautanSambutan{Judul: x.Nama, Port: x.Port})
			}
		}
	}
	for _, x := range p.pluginTerpasang() {
		if c := x.Manifes.Container; c != nil && c.Buka && x.Aktif && x.Port > 0 {
			out = append(out, TautanSambutan{Judul: x.Manifes.Nama, Port: x.Port})
		}
	}
	return out[:min(len(out), maksTautan)]
}

// layaniSambutan memberi halaman sambutan beserta gaya dan gambarnya. Tidak perlu login, tetapi tidak pernah
// dibuka lewat alamat publik.
func (p *Panel) layaniSambutan(w http.ResponseWriter, r *http.Request) {
	if dariTunnel(r) || p.butuhHalaman("wifi") != nil {
		tulisGalat(w, galat(404, "halaman tidak ada"))
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		tulisGalat(w, galat(405, "alamat ini hanya bisa dibuka, bukan dikirimi data"))
		return
	}
	h := w.Header()
	h.Set("Cache-Control", "no-cache")
	switch nama := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/sambutan"), "/"); nama {
	case "":
		s := p.setelanWifi().Sambutan
		// Pratinjau: ?templat=, ?tata=, dan ?susunan=a,b,c mengganti tampilan untuk sekali buka ini saja, tanpa disimpan.
		if q := r.URL.Query(); len(q) > 0 {
			if slices.Contains(templatSambutan, q.Get("templat")) {
				s.Templat = q.Get("templat")
			}
			if slices.Contains(tataSambutan, q.Get("tata")) {
				s.Tata = q.Get("tata")
			}
			if q.Has("susunan") {
				s.Susunan = susunanSambutan(strings.Split(q.Get("susunan"), ","))
			}
		}
		if p.dariHotspot(r) {
			p.tamuSambutan(r, true)
		}
		h.Set("Content-Type", "text/html; charset=utf-8")
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, p.naskahSambutan(&s, namaHost(r.Host)))
		}
	case "gaya.css":
		h.Set("Content-Type", "text/css; charset=utf-8")
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, gayaSambutan)
		}
	case "logo", "latar":
		b, err := os.ReadFile(p.berkasGambar(nama))
		if err != nil || jenisGambar(b) == "" {
			tulisGalat(w, galat(404, "gambar tidak ada"))
			return
		}
		h.Set("Content-Type", jenisGambar(b))
		if r.Method == http.MethodGet {
			_, _ = w.Write(b)
		}
	default:
		tulisGalat(w, galat(404, "halaman tidak ada"))
	}
}

// naskahSambutan menyusun halamannya. Semua teks dari pemilik STB dilepas dari makna HTML-nya.
func (p *Panel) naskahSambutan(s *SetelanSambutan, host string) string {
	if net.ParseIP(host) == nil && !p.hostSah(host) {
		host = jaringanHotspot.Addr().String()
	}
	e, gambar := html.EscapeString, p.gambarSambutan()
	var b strings.Builder
	t := s.salin() // warna, tata letak, dan susunan yang tidak dikenal diganti bawaannya
	kelas := "t-" + t.Templat + " b-" + t.Tata
	if gambar["latar"] {
		kelas += " berlatar"
	}
	b.WriteString(`<!doctype html><html lang="id"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">` +
		`<title>` + e(s.Judul) + `</title><link rel="stylesheet" href="/sambutan/gaya.css"></head><body class="` + kelas + `">`)
	if gambar["latar"] {
		b.WriteString(`<img class="latar" src="/sambutan/latar" alt="">`)
	}
	b.WriteString(`<main>`)
	blok := map[string]func(){
		"kepala": func() {
			b.WriteString(`<header>`)
			if gambar["logo"] {
				b.WriteString(`<img class="logo" src="/sambutan/logo" alt="">`)
			}
			b.WriteString(`<h1>` + e(s.Judul) + `</h1>`)
			if s.Keterangan != "" {
				b.WriteString(`<p class="ket">` + e(s.Keterangan) + `</p>`)
			}
			b.WriteString(`</header>`)
		},
		"tombol": func() {
			l := p.tautanSambutan(s)
			if len(l) == 0 {
				b.WriteString(`<p class="ket">Belum ada aplikasi yang bisa dibuka.</p>`)
				return
			}
			b.WriteString(`<nav aria-label="Aplikasi">`)
			for _, t := range l {
				alamat := t.Alamat
				if t.Port > 0 {
					alamat = "http://" + net.JoinHostPort(host, strconv.Itoa(t.Port)) + "/"
				}
				b.WriteString(`<a href="` + e(alamat) + `"><strong>` + e(t.Judul) + `</strong>`)
				if t.Ket != "" {
					b.WriteString(`<span>` + e(t.Ket) + `</span>`)
				}
				b.WriteString(`</a>`)
			}
			b.WriteString(`</nav>`)
		},
		"kabar": func() {
			if len(s.Berita) == 0 {
				return
			}
			b.WriteString(`<section><h2>Kabar</h2>`)
			for _, x := range s.Berita {
				b.WriteString(`<article><h3>` + e(x.Judul) + `</h3>`)
				if t, err := time.Parse("2006-01-02", x.Tanggal); err == nil {
					b.WriteString(`<time datetime="` + x.Tanggal + `">` + fmt.Sprintf("%d/%d/%d", t.Day(), int(t.Month()), t.Year()) + `</time>`)
				}
				if x.Isi != "" {
					b.WriteString(`<p>` + e(x.Isi) + `</p>`)
				}
				b.WriteString(`</article>`)
			}
			b.WriteString(`</section>`)
		},
	}
	for _, x := range t.Susunan {
		blok[x]()
	}
	b.WriteString(`<footer>` + e(p.host) + `</footer></main></body></html>`)
	return b.String()
}

// gayaSambutan memuat semua warna dan tata letak: satu baris variabel per warna, lalu aturan per tata letak (b-...).
var gayaSambutan = susunGayaSambutan()

func susunGayaSambutan() string {
	var b strings.Builder
	b.WriteString(gayaDasarSambutan)
	for _, w := range warnaSambutan {
		fmt.Fprintf(&b, ".t-%s{--dasar:%s;--teks:%s;--redup:%s;--kartu:%s;--garis:%s;--aksen:%s;--aksen-teks:%s}\n", w[0], w[1], w[2], w[3], w[4], w[5], w[6], w[7])
	}
	return b.String() + gayaTataSambutan
}

const gayaDasarSambutan = `*{box-sizing:border-box}
body{margin:0;min-height:100dvh;font:16px/1.5 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;background:var(--dasar);color:var(--teks)}
.latar{position:fixed;inset:0;width:100%;height:100%;object-fit:cover;z-index:-1}
main{max-width:30rem;margin:0 auto;padding:2.5rem 1.25rem 2rem;text-align:center}
.berlatar main{margin-top:1.5rem;margin-bottom:1.5rem;overflow:hidden;background:var(--dasar);border-radius:20px;box-shadow:0 8px 30px rgba(0,0,0,.25)}
.logo{width:96px;height:96px;object-fit:cover;border-radius:50%;border:3px solid var(--kartu);box-shadow:0 2px 10px rgba(0,0,0,.15)}
h1{margin:.75rem 0 .25rem;font-size:1.6rem;line-height:1.25;overflow-wrap:anywhere}
.ket{margin:0 0 1.25rem;color:var(--redup);white-space:pre-line;overflow-wrap:anywhere}
nav{display:grid;gap:.75rem;margin:1.5rem 0}
nav a{display:block;padding:.9rem 1rem;min-height:52px;border-radius:14px;background:var(--aksen);color:var(--aksen-teks);text-decoration:none;overflow-wrap:anywhere}
nav a:active{transform:scale(.98)}
nav a:focus-visible{outline:3px solid var(--teks);outline-offset:2px}
nav strong{display:block;font-size:1.05rem}
nav span{display:block;font-size:.875rem;opacity:.9}
section{margin:2rem 0;text-align:left}
h2{font-size:1rem;margin:0 0 .5rem;color:var(--redup);text-transform:uppercase;letter-spacing:.06em}
article{padding:.9rem 1rem;margin-bottom:.75rem;border:1px solid var(--garis);border-radius:14px;background:var(--kartu)}
h3{margin:0;font-size:1rem;overflow-wrap:anywhere}
time{font-size:.8125rem;color:var(--redup)}
article p{margin:.35rem 0 0;white-space:pre-line;overflow-wrap:anywhere}
footer{margin-top:2rem;font-size:.8125rem;color:var(--redup)}
`

const gayaTataSambutan = `.b-kisi nav{grid-template-columns:1fr 1fr}
.b-kisi nav a{display:flex;flex-direction:column;justify-content:center;min-height:96px;background:var(--kartu);color:var(--teks);border:1px solid var(--garis);border-top:4px solid var(--aksen)}
.b-kisi nav a:last-child:nth-child(odd){grid-column:1/-1}
.b-daftar main{text-align:left}
.b-daftar header{display:flow-root}
.b-daftar .logo{float:left;width:64px;height:64px;margin:0 1rem .5rem 0}
.b-daftar nav a{position:relative;padding-right:2.75rem;background:var(--kartu);color:var(--teks);border:1px solid var(--garis);border-left:4px solid var(--aksen)}
.b-daftar nav a::after{content:"\203A";position:absolute;right:1rem;top:50%;transform:translateY(-50%);font-size:1.5rem;line-height:1;color:var(--aksen)}
.b-spanduk header{margin:0 -1.25rem 1.5rem;padding:1.75rem 1.25rem;background:var(--aksen);color:var(--aksen-teks);border-radius:28px}
.b-spanduk header:first-child{margin-top:-2.5rem;padding-top:2.5rem;border-radius:0 0 28px 28px}
.b-spanduk header .ket{margin:0;color:inherit;opacity:.9}
.b-spanduk nav a{background:var(--kartu);color:var(--teks);border:1px solid var(--garis);box-shadow:0 2px 8px rgba(0,0,0,.08)}
.b-spanduk nav strong{color:var(--aksen)}
.b-pil nav{display:flex;flex-wrap:wrap;justify-content:center;gap:.6rem}
.b-pil nav a{min-height:48px;padding:.7rem 1.4rem;border-radius:999px}
.b-kaca{background:linear-gradient(160deg,var(--aksen),var(--dasar) 65%) fixed}
.b-kaca main{width:calc(100% - 2rem);margin:1.5rem auto;background:var(--kartu);background:color-mix(in srgb,var(--kartu) 70%,transparent);-webkit-backdrop-filter:blur(14px);backdrop-filter:blur(14px);border:1px solid var(--garis);border-radius:24px;box-shadow:0 10px 40px rgba(0,0,0,.2)}
.b-kaca nav a{background:none;color:var(--teks);border:1.5px solid var(--aksen)}
.b-kaca article{background:none}
`
