package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Yang dipercaya saat memperbarui: sambungan HTTPS ke GitHub, ditambah SHA-256 dari rilis yang sama. Rilisnya tidak
// bertanda tangan. SHA-256 itu menangkap unduhan yang rusak atau tertukar, tetapi tidak melindungi kalau akun GitHub
// proyeknya diambil alih, karena berkas dan SHA-256-nya bisa diganti bersamaan.
const sumberRilis = "https://github.com/dypras666/azzurapanel/releases/latest/download/"

// Log perubahan dibaca dari daftar commit di antara dua tag rilis, lewat API GitHub tanpa token.
const (
	apiRilis     = "https://api.github.com/repos/dypras666/azzurapanel"
	halamanRilis = "https://github.com/dypras666/azzurapanel/releases"
)

const (
	berkasHasilPembaruan = "pembaruan.json"     // ditulis perbaruiRoot
	berkasCekPembaruan   = "pembaruan-cek.json" // ditulis panel
	awalanUnduhan        = "azzurapanel-unduh-" // folder sementara di /var/tmp
	jamPembaruan         = 4                    // pemeriksaan harian ada di antara pukul 04.00 dan 04.59
	batasTeksRilis       = 64 << 10             // versi.txt dan SHA256SUMS
	batasArsipRilis      = 64 << 20             // sekarang sekitar 4 MB
	batasIsiRilis        = 160 << 20            // sesudah dibuka
	batasBerkasRilis     = 200                  // jumlah berkas dan folder di dalam arsip
	jedaAwalPembaruan    = 10 * time.Minute     // sesudah panel menyala
	jarakCekPembaruan    = 12 * time.Hour       // jarak terdekat dua pemeriksaan otomatis
	batasLogRilis        = 40                   // commit terbanyak yang dicatat untuk satu pembaruan
	batasJawabanLog      = 1 << 20              // 40 commit sekitar 200 KB
)

var polaVersiPanel = regexp.MustCompile(`^\d{1,5}\.\d{1,5}\.\d{1,5}$`)

// alamatRilis memberi alamat folder rilis, selalu diakhiri garis miring. AZZURA_RILIS dipakai untuk uji dan cermin.
func alamatRilis() string {
	if a := os.Getenv("AZZURA_RILIS"); a != "" {
		return strings.TrimRight(a, "/") + "/"
	}
	return sumberRilis
}

var klienRilis = &http.Client{CheckRedirect: func(r *http.Request, lewat []*http.Request) error {
	if lewat[0].URL.Scheme == "https" && r.URL.Scheme != "https" {
		return errors.New("pengalihan ke alamat tanpa HTTPS ditolak")
	}
	if len(lewat) >= 10 {
		return errors.New("terlalu banyak pengalihan")
	}
	return nil
}}

// unduhRilis menyalin satu berkas rilis ke w. Lebih dari maks byte dianggap gagal.
func unduhRilis(ctx context.Context, nama string, maks int64, w io.Writer) error {
	u, err := url.Parse(alamatRilis() + nama)
	if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
		return errors.New("alamat rilis di AZZURA_RILIS tidak sah")
	}
	r, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if err != nil {
		return errors.New("alamat rilis di AZZURA_RILIS tidak sah")
	}
	resp, err := klienRilis.Do(r)
	if err != nil {
		return galat(502, "%s tidak bisa dihubungi. Periksa sambungan internet dan jam STB", u.Host)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return galat(502, "%s tidak bisa diunduh, %s menjawab kode %d", nama, u.Host, resp.StatusCode)
	}
	if resp.ContentLength > maks {
		return galat(502, "%s terlalu besar", nama)
	}
	n, err := io.Copy(w, io.LimitReader(resp.Body, maks+1))
	if n > maks {
		return galat(502, "%s terlalu besar", nama)
	}
	if err != nil {
		return galat(502, "unduhan %s terputus", nama)
	}
	return nil
}

func teksRilis(ctx context.Context, nama string, maks int64) (string, error) {
	ctx, batal := context.WithTimeout(ctx, 20*time.Second)
	defer batal()
	var b strings.Builder
	err := unduhRilis(ctx, nama, maks, &b)
	return b.String(), err
}

func versiRilis(ctx context.Context) (string, error) {
	s, err := teksRilis(ctx, "versi.txt", 256)
	if err != nil {
		return "", err
	}
	if s = strings.TrimSpace(s); !polaVersiPanel.MatchString(s) {
		return "", galat(502, "versi.txt di rilis terbaru tidak berisi nomor versi")
	}
	return s, nil
}

// alamatAPIRilis kosong kalau rilis diambil dari cermin yang tidak menyediakan API. AZZURA_API_RILIS dipakai untuk uji.
func alamatAPIRilis() string {
	if a := os.Getenv("AZZURA_API_RILIS"); a != "" {
		return strings.TrimRight(a, "/")
	}
	if os.Getenv("AZZURA_RILIS") != "" {
		return ""
	}
	return apiRilis
}

func tanyaAPIRilis(ctx context.Context, jalur, terima string, maks int64) ([]byte, error) {
	a := alamatAPIRilis()
	if a == "" {
		return nil, errors.New("cermin rilis tidak menyediakan log perubahan")
	}
	r, err := http.NewRequestWithContext(ctx, "GET", a+jalur, nil)
	if err != nil {
		return nil, errors.New("alamat di AZZURA_API_RILIS tidak sah")
	}
	r.Header.Set("Accept", terima)
	r.Header.Set("User-Agent", "azzurapanel/"+Versi)
	resp, err := klienRilis.Do(r)
	if err != nil {
		return nil, galat(502, "%s tidak bisa dihubungi", r.URL.Host)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, galat(502, "%s menjawab kode %d", r.URL.Host, resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maks+1))
	if err != nil || int64(len(b)) > maks {
		return nil, galat(502, "jawaban %s terputus atau terlalu besar", r.URL.Host)
	}
	return b, nil
}

// barisLog adalah satu perubahan (judul satu commit) di antara dua versi.
type barisLog struct {
	Waktu time.Time `json:"waktu"`
	Isi   string    `json:"isi"`
}

var polaCommit = regexp.MustCompile(`^[0-9a-f]{40,64}$`)

// logRilis memberi perubahan sesudah tag v<dari> sampai tag v<ke>, yang terbaru di atas. sisa: masih ada yang lebih
// lama daripada batasLogRilis. Dua permintaan kecil: commit milik tag lama, lalu daftar commit menuju tag baru.
func logRilis(ctx context.Context, dari, ke string) (l []barisLog, sisa bool, err error) {
	ctx, batal := context.WithTimeout(ctx, 20*time.Second)
	defer batal()
	b, err := tanyaAPIRilis(ctx, "/commits/v"+dari, "application/vnd.github.sha", 128)
	if err != nil {
		return nil, false, err
	}
	awal := strings.TrimSpace(string(b))
	if !polaCommit.MatchString(awal) {
		return nil, false, galat(502, "tag v%s tidak dikenali GitHub", dari)
	}
	b, err = tanyaAPIRilis(ctx, fmt.Sprintf("/commits?sha=v%s&per_page=%d", ke, batasLogRilis), "application/vnd.github+json", batasJawabanLog)
	if err != nil {
		return nil, false, err
	}
	var daftar []struct {
		SHA    string `json:"sha"`
		Commit struct {
			Message   string `json:"message"`
			Committer struct {
				Date time.Time `json:"date"`
			} `json:"committer"`
		} `json:"commit"`
	}
	if json.Unmarshal(b, &daftar) != nil {
		return nil, false, galat(502, "daftar perubahan dari GitHub tidak bisa dibaca")
	}
	for _, c := range daftar {
		if c.SHA == awal {
			return l, false, nil
		}
		judul, _, _ := strings.Cut(c.Commit.Message, "\n")
		if judul = strings.TrimSpace(judul); judul != "" {
			l = append(l, barisLog{Waktu: c.Commit.Committer.Date, Isi: potong(judul, 160)})
		}
	}
	return l, true, nil
}

// ---- sisi panel ----

// keadaanPembaruan adalah ingatan panel tentang pembaruan dirinya selama berjalan (field Panel.pembaruan).
type keadaanPembaruan struct {
	mu       sync.Mutex
	dimuat   bool
	catatan  catatanCek
	menit    int       // menit pemeriksaan harian, tetap untuk satu STB
	mulai    time.Time // panggilan cekPembaruan yang pertama
	awalUsai bool      // pemeriksaan sesudah panel menyala sudah dilewati
	menunggu bool      // versi baru akan dipasang begitu tidak ada tugas yang berjalan
}

// catatanCek disimpan di disk, supaya panel yang dimulai ulang tidak memeriksa lagi.
type catatanCek struct {
	Dicek   time.Time `json:"dicek"`  // pemeriksaan terakhir, termasuk yang diminta pengguna
	Harian  time.Time `json:"harian"` // pemeriksaan otomatis terakhir
	Terbaru string    `json:"terbaru,omitempty"`
	Galat   string    `json:"galat,omitempty"`
	// Log perubahan dari LogDari ke LogKe. Tetap disimpan sesudah LogKe terpasang, supaya masih bisa dibaca.
	Log     []barisLog `json:"log,omitempty"`
	LogDari string     `json:"log_dari,omitempty"`
	LogKe   string     `json:"log_ke,omitempty"`
	LogSisa bool       `json:"log_sisa,omitempty"`
}

// hasilPembaruan adalah isi pembaruan.json: percobaan memperbarui yang terakhir.
type hasilPembaruan struct {
	Waktu    time.Time `json:"waktu"`
	Dari     string    `json:"dari"`
	Ke       string    `json:"ke"`
	Berhasil bool      `json:"berhasil"`
	Pesan    string    `json:"pesan"`
}

func bacaHasilPembaruan(folder string) *hasilPembaruan {
	h := &hasilPembaruan{}
	b, err := os.ReadFile(filepath.Join(folder, berkasHasilPembaruan))
	if err != nil || json.Unmarshal(b, h) != nil || h.Waktu.IsZero() {
		return nil
	}
	return h
}

func bacaCatatanCek(folder string) (c catatanCek) {
	b, err := os.ReadFile(filepath.Join(folder, berkasCekPembaruan))
	if err != nil || json.Unmarshal(b, &c) != nil || c.Terbaru != "" && !polaVersiPanel.MatchString(c.Terbaru) {
		return catatanCek{}
	}
	return c
}

// menitSTB menyebar pemeriksaan harian, supaya tidak semua STB menghubungi GitHub pada detik yang sama.
func menitSTB(ciri string) int {
	return int(sha256.Sum256([]byte("azzurapanel-pembaruan:" + ciri))[0]) % 60
}

// ingatanPembaruan mengunci ingatan, dan mengisinya dari disk saat pertama dipakai.
func (p *Panel) ingatanPembaruan() *keadaanPembaruan {
	k := &p.pembaruan
	k.mu.Lock()
	if !k.dimuat {
		ciri, _ := os.ReadFile("/etc/machine-id")
		k.dimuat, k.catatan, k.menit = true, bacaCatatanCek(p.folder), menitSTB(string(ciri)+p.host)
	}
	return k
}

// saatnya menjawab apakah pemeriksaan otomatis perlu dijalankan sekarang.
func (k *keadaanPembaruan) saatnya(kini time.Time) bool {
	umur := kini.Sub(k.catatan.Harian)
	if umur < -time.Hour { // dicatat saat jam STB belum benar
		umur = 48 * time.Hour
	}
	if !k.awalUsai && kini.Sub(k.mulai) >= jedaAwalPembaruan {
		k.awalUsai = true
		if umur >= 24*time.Hour {
			return true
		}
	}
	return kini.Hour() == jamPembaruan && kini.Minute() >= k.menit && umur >= jarakCekPembaruan
}

// periksaRilis menanyakan versi terbaru ke GitHub dan mengingat hasilnya, termasuk kalau gagal.
func (p *Panel) periksaRilis(ctx context.Context, kini time.Time, harian bool) error {
	v, err := versiRilis(ctx)
	k := p.ingatanPembaruan()
	perluLog := err == nil && bandingVersi(v, Versi) > 0 && (k.catatan.LogDari != Versi || k.catatan.LogKe != v)
	k.mu.Unlock()
	var log []barisLog
	var sisa bool
	if perluLog { // kegagalannya tidak menggagalkan pemeriksaan: halaman cukup menautkan ke GitHub
		log, sisa, perluLog = logAtau(logRilis(ctx, Versi, v))
	}
	k = p.ingatanPembaruan()
	defer k.mu.Unlock()
	if perluLog {
		k.catatan.Log, k.catatan.LogDari, k.catatan.LogKe, k.catatan.LogSisa = log, Versi, v, sisa
	}
	k.catatan.Dicek, k.catatan.Galat = kini.Round(0), ""
	if harian {
		k.catatan.Harian = k.catatan.Dicek
	}
	if err != nil {
		k.catatan.Galat = potong(err.Error(), 200)
	} else {
		k.catatan.Terbaru = v
	}
	b, _ := json.Marshal(k.catatan)
	return errorPertama(err, tulisUtuh(filepath.Join(p.folder, berkasCekPembaruan), b))
}

func logAtau(l []barisLog, sisa bool, err error) ([]barisLog, bool, bool) { return l, sisa, err == nil }

// pembaruanBaru memberi versi baru yang sudah diketahui tersedia, atau "". Tidak pernah menghubungi jaringan.
func (p *Panel) pembaruanBaru() string {
	if p.demo {
		return versiContoh()
	}
	k := p.ingatanPembaruan()
	defer k.mu.Unlock()
	if v := k.catatan.Terbaru; v != "" && bandingVersi(v, Versi) > 0 {
		return v
	}
	return ""
}

// versiContoh dipakai mode demo: satu angka di atas versi ini.
func versiContoh() string {
	var a, b, c int
	_, _ = fmt.Sscanf(Versi, "%d.%d.%d", &a, &b, &c)
	return fmt.Sprintf("%d.%d.%d", a, b, c+1)
}

// adaTugas menjawab apakah ada tugas yang antre atau berjalan. Memulai ulang panel akan memutusnya.
func (p *Panel) adaTugas() bool {
	p.tugas.mu.Lock()
	defer p.tugas.mu.Unlock()
	for _, k := range p.tugas.isi {
		if k.Selesai == nil {
			return true
		}
	}
	return false
}

// cekPembaruan dipanggil tiap menit: sekali sehari memeriksa rilis baru, dan memasangnya kalau pembaruan otomatis menyala.
func (p *Panel) cekPembaruan(ctx context.Context, kini time.Time) {
	if p.demo {
		return
	}
	k := p.ingatanPembaruan()
	if k.mulai.IsZero() {
		k.mulai = kini
	}
	perlu := k.saatnya(kini)
	if perlu {
		k.catatan.Harian = kini.Round(0) // dicatat sebelum bertanya, supaya menit berikutnya tidak ikut bertanya
	}
	menunggu := k.menunggu
	k.mu.Unlock()
	if perlu {
		menunggu = p.periksaRilis(ctx, kini, true) == nil && p.pembaruanBaru() != ""
		k.mu.Lock()
		k.menunggu = menunggu
		k.mu.Unlock()
	}
	if menunggu {
		p.pasangOtomatis(ctx)
	}
}

// pasangOtomatis memulai pembaruan yang menunggu. Kalau masih ada tugas, dicoba lagi menit berikutnya.
func (p *Panel) pasangOtomatis(ctx context.Context) {
	mati := p.simpan.Lihat().Setelan.TanpaPerbarui
	if !mati && p.adaTugas() {
		return
	}
	k := p.ingatanPembaruan()
	jadi := k.menunggu && !mati
	k.menunggu = false
	k.mu.Unlock()
	baru := p.pembaruanBaru()
	if !jadi || baru == "" {
		return
	}
	err := p.mesinPlugin.Perbarui(ctx)
	p.catat(Catatan{Pelaku: "jadwal", Lewat: "otomatis", Aksi: "Perbarui panel", Isian: "versi: " + baru}, err)
}

// opsPembaruan: panel_versi (GET /panel/versi), panel_otomatis (PUT /panel/perbarui), panel_perbarui (POST /panel/perbarui).
func (p *Panel) opsPembaruan() []*Operasi {
	return []*Operasi{
		{ID: "panel_versi", Judul: "Versi panel", Metode: "GET", Jalur: "/panel/versi", Izin: IzinBaca,
			Param: []Param{{Nama: "cek", Jenis: "boolean", Ket: "Tanyakan sekarang ke GitHub, jangan memakai hasil pemeriksaan terakhir", Bawaan: false}},
			Ket:   "Versi AzzuraPanel yang berjalan, versi terbaru yang diketahui, log perubahannya (log, menuju log_versi), dan hasil pembaruan terakhir. Panel memeriksa sendiri sekali sehari.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				if a.B("cek") && !p.demo {
					_ = p.periksaRilis(ctx, time.Now(), false) // kegagalannya ada di isian galat
				}
				return p.keadaanVersi(), nil
			}},
		{ID: "panel_otomatis", Judul: "Atur pembaruan otomatis panel", Metode: "PUT", Jalur: "/panel/perbarui", Izin: IzinPenuh,
			Param: []Param{{Nama: "otomatis", Jenis: "boolean", Ket: "true: versi baru AzzuraPanel dipasang sendiri sekitar pukul 4 pagi", Wajib: true}},
			Ket:   "Menyalakan atau mematikan pembaruan otomatis AzzuraPanel. Kalau mati, panel hanya memberi tahu saat ada versi baru.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				nyala := a.B("otomatis")
				if err := p.simpan.Ubah(func(d *Data) error { d.Setelan.TanpaPerbarui = !nyala; return nil }); err != nil {
					return nil, err
				}
				if nyala {
					return beres("Pembaruan otomatis menyala. Versi baru dipasang sendiri sekitar pukul 4 pagi"), nil
				}
				return beres("Pembaruan otomatis mati. Panel hanya memberi tahu kalau ada versi baru"), nil
			}},
		{ID: "panel_perbarui", Judul: "Perbarui panel", Metode: "POST", Jalur: "/panel/perbarui", Izin: IzinPenuh,
			Ket: "Memasang versi terbaru AzzuraPanel. Panel dimulai ulang, aplikasi dan database tetap berjalan. Kalau versi baru tidak mau jalan, versi lama dikembalikan. Hasilnya ada di panel_versi.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				if p.demo {
					return beres("AzzuraPanel %s sedang dipasang, panel dimulai ulang sebentar lagi (contoh, mode demo)", versiContoh()), nil
				}
				sibuk := galat(409, "masih ada tugas yang berjalan. Tunggu sampai selesai, lalu perbarui panel")
				if p.adaTugas() {
					return nil, sibuk
				}
				if err := p.periksaRilis(ctx, time.Now(), false); err != nil {
					return nil, err
				}
				baru := p.pembaruanBaru()
				if baru == "" {
					return nil, galat(409, "AzzuraPanel %s sudah versi terbaru", Versi)
				}
				if p.adaTugas() { // bisa saja dimulai selama GitHub ditanya
					return nil, sibuk
				}
				if err := p.mesinPlugin.Perbarui(ctx); err != nil {
					return nil, err
				}
				return beres("AzzuraPanel %s sedang diunduh dan dipasang. Panel dimulai ulang sebentar lagi", baru), nil
			}},
	}
}

func (p *Panel) keadaanVersi() map[string]any {
	otomatis := !p.simpan.Lihat().Setelan.TanpaPerbarui
	if p.demo {
		kini := time.Now()
		return map[string]any{"versi": Versi, "terbaru": versiContoh(), "ada": true, "otomatis": otomatis, "dicek": kini.Add(-3 * time.Hour), "galat": "",
			"log_versi": versiContoh(), "log_sisa": false, "halaman": halamanRilis, "log": []barisLog{
				{kini.Add(-5 * time.Hour), "AzzuraPanel " + versiContoh()},
				{kini.Add(-6 * time.Hour), "Tampilkan log perubahan sebelum panel diperbarui"},
				{kini.Add(-26 * time.Hour), "Perbaiki grafik RAM yang kosong sesudah STB dinyalakan ulang"},
				{kini.Add(-50 * time.Hour), "Percepat daftar container di STB dengan banyak image"}},
			"terakhir": &hasilPembaruan{Waktu: kini.AddDate(0, 0, -9), Dari: "0.9.0", Ke: Versi, Berhasil: true, Pesan: "AzzuraPanel " + Versi + " terpasang"}}
	}
	baru := p.pembaruanBaru()
	k := p.ingatanPembaruan()
	c := k.catatan
	k.mu.Unlock()
	out := map[string]any{"versi": Versi, "terbaru": c.Terbaru, "ada": baru != "", "otomatis": otomatis, "dicek": nil, "terakhir": bacaHasilPembaruan(p.folder), "galat": c.Galat,
		"log": []barisLog{}, "log_versi": "", "log_sisa": false, "halaman": halamanRilis}
	// Log yang dicatat hanya berguna kalau menuju versi yang ditawarkan, atau menuju versi yang sekarang berjalan.
	if c.LogKe != "" && (c.LogKe == baru || baru == "" && c.LogKe == Versi) && c.Log != nil {
		out["log"], out["log_versi"], out["log_sisa"] = c.Log, c.LogKe, c.LogSisa
	}
	if !c.Dicek.IsZero() {
		out["dicek"] = c.Dicek
	}
	return out
}

// periksaPembaruan memberi tahu kalau rilis terakhir gagal dipasang dan panel masih memakai versi lama.
func (p *Panel) periksaPembaruan(tambah func(tingkat, bagian, saran, judul string, a ...any)) {
	h := bacaHasilPembaruan(p.folder)
	if p.demo || h == nil || h.Berhasil || !polaVersiPanel.MatchString(h.Ke) || bandingVersi(h.Ke, Versi) <= 0 {
		return
	}
	tambah("awas", "pengaturan", "Panel tetap memakai versi "+Versi+" dan mencoba lagi besok. Penyebabnya: "+potong(h.Pesan, 200), "Pembaruan panel ke versi %s gagal", h.Ke)
}

// ---- sisi root ----

// pembaru memasang rilis terbaru. Yang menyentuh STB bisa diganti saat uji.
type pembaru struct {
	folder      string // data panel
	program     string // panel yang terpasang
	kunci       string // supaya hanya satu pembaruan berjalan
	sementara   string // tempat unduhan
	layanan     string
	arsitektur  string
	versi       string // versi program yang sedang menjalankan ini
	batasArsip  int64
	tungguSehat time.Duration
	jeda        time.Duration
	keluar      io.Writer
	kini        func() time.Time
	pegang      func(f *os.File) error // mengunci berkas kunci sampai program ini berakhir
	jalan       func(ctx context.Context, keluar io.Writer, dir string, env []string, nama string, arg ...string) error
	sehat       func() error
}

func akarLinux() bool { return runtime.GOOS == "linux" && os.Geteuid() == 0 }

func layananPanel() string {
	if u := os.Getenv("AZZURA_LAYANAN"); u != "" {
		return u
	}
	return "azzurapanel.service"
}

// perbaruiRoot dijalankan azzuraperbarui.service atau dari SSH sebagai root: mengunduh, memeriksa, dan memasang rilis terbaru.
func perbaruiRoot(folder string) error {
	if os.Getenv(tandaTerminal) != "" {
		// Memulai ulang panel memutus terminal ini, dan pembaruan yang dijalankan di dalamnya ikut terhenti di tengah jalan.
		return errors.New("terminal ini berjalan lewat panel yang akan dimulai ulang. Perbarui dari halaman Pengaturan, atau jalankan: systemctl start --no-block " + unitPerbarui)
	}
	if !akarLinux() {
		return errors.New("perintah ini harus dijalankan sebagai root di STB, misalnya: sudo azzurapanel perbarui")
	}
	// SSH yang terputus atau Ctrl+C tidak boleh meninggalkan panel setengah terpasang: pemasangannya dibatalkan dengan rapi.
	ctx, batal := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer batal()
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	m := &pembaru{folder: folder, program: "/usr/local/bin/azzurapanel", kunci: "/run/azzurapanel-perbarui.lock", sementara: "/var/tmp",
		layanan: layananPanel(), arsitektur: runtime.GOARCH, versi: Versi, batasArsip: batasArsipRilis, tungguSehat: time.Minute, jeda: time.Second,
		keluar: os.Stdout, kini: time.Now, pegang: kunciBerkas, jalan: jalankanDi, sehat: func() error { return cekSehat(":8088") }}
	return m.kerjakan(ctx)
}

// kunciBerkas memakai flock bawaan Debian. Kuncinya melekat pada berkas yang dibuka program ini, jadi lepas sendiri
// saat program berakhir, juga kalau berhenti mendadak.
func kunciBerkas(f *os.File) error {
	c := exec.Command("flock", "-n", "3")
	c.ExtraFiles = []*os.File{f}
	err := c.Run()
	if x := (*exec.ExitError)(nil); errors.As(err, &x) {
		return errors.New("pembaruan lain masih berjalan")
	}
	return err
}

func jalankanDi(ctx context.Context, keluar io.Writer, dir string, env []string, nama string, arg ...string) error {
	c := exec.CommandContext(ctx, nama, arg...)
	c.Dir, c.Env, c.Stdout, c.Stderr, c.WaitDelay = dir, env, keluar, keluar, 5*time.Second
	return c.Run()
}

func (m *pembaru) lapor(f string, a ...any) { fmt.Fprintf(m.keluar, f+"\n", a...) }

func (m *pembaru) kerjakan(ctx context.Context) error {
	f, err := os.OpenFile(m.kunci, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := m.pegang(f); err != nil {
		return err
	}
	// Sisa unduhan kalau STB mati di tengah pembaruan. Kunci sudah dipegang, jadi tidak ada yang sedang memakainya.
	sisa, _ := filepath.Glob(filepath.Join(m.sementara, awalanUnduhan+"*"))
	for _, s := range sisa {
		_ = os.RemoveAll(s)
	}

	h := hasilPembaruan{Dari: m.versi}
	// Yang terpasang bisa lebih baru daripada program yang sedang dijalankan dengan tangan ini.
	if v, err := m.tanyaVersi(ctx, m.program); err == nil && bandingVersi(v, h.Dari) > 0 {
		h.Dari = v
	}
	m.lapor("Memeriksa versi terbaru")
	h.Ke, err = versiRilis(ctx)
	if err == nil {
		if bandingVersi(h.Ke, h.Dari) <= 0 {
			m.lapor("Sudah versi terbaru (%s)", h.Dari)
			return nil
		}
		err = m.pasang(ctx, h.Dari, h.Ke)
	}
	h.Waktu, h.Berhasil, h.Pesan = m.kini().Round(time.Second), err == nil, "AzzuraPanel "+h.Ke+" terpasang"
	if err != nil {
		h.Pesan = potong(err.Error(), 500)
	}
	if e := m.catat(h); e != nil {
		m.lapor("Hasil pembaruan tidak bisa dicatat: %v", e)
	}
	if err == nil {
		m.lapor("%s", h.Pesan)
	}
	return err
}

// catat diulang, karena panel yang baru menyala membersihkan berkas sementara di folder datanya.
func (m *pembaru) catat(h hasilPembaruan) (err error) {
	b, _ := json.MarshalIndent(h, "", " ")
	for range 3 {
		if err = tulisUtuh(filepath.Join(m.folder, berkasHasilPembaruan), b); err == nil {
			return nil
		}
	}
	return err
}

func (m *pembaru) tanyaVersi(ctx context.Context, program string) (string, error) {
	ctx, batal := context.WithTimeout(ctx, 30*time.Second)
	defer batal()
	b := &batasTulis{maks: 4 << 10}
	if err := m.jalan(ctx, b, filepath.Dir(program), os.Environ(), program, "versi"); err != nil {
		return "", err
	}
	v := strings.TrimSpace(b.String())
	if !polaVersiPanel.MatchString(v) {
		return "", errors.New("jawabannya bukan nomor versi")
	}
	return v, nil
}

// pasang mengunduh dan memeriksa rilis, lalu menggantikan panel. Sebelum pemasang dijalankan, tidak ada yang berubah di STB.
func (m *pembaru) pasang(ctx context.Context, dari, ke string) error {
	if strings.HasPrefix(alamatRilis(), "http://") {
		m.lapor("Awas: rilis diambil tanpa HTTPS. Itu hanya pantas untuk uji")
	}
	dir, err := os.MkdirTemp(m.sementara, awalanUnduhan) // hanya bisa dibuka root
	if err != nil {
		return fmt.Errorf("folder unduhan tidak bisa dibuat: %w", err)
	}
	defer os.RemoveAll(dir)

	m.lapor("Mengunduh AzzuraPanel %s", ke)
	nama := "azzurapanel-linux-" + m.arsitektur + ".tar.gz"
	daftar, err := teksRilis(ctx, "SHA256SUMS", batasTeksRilis)
	if err != nil {
		return err
	}
	mau, err := sha256Tercatat(daftar, nama)
	if err != nil {
		return err
	}
	arsip := filepath.Join(dir, nama)
	dapat, err := m.unduhArsip(ctx, nama, arsip)
	if err != nil {
		return err
	}
	if dapat != mau {
		return fmt.Errorf("sha256 %s tidak cocok dengan SHA256SUMS, jadi tidak dipasang", nama)
	}
	m.lapor("SHA-256 cocok, membuka arsip")
	if err := bukaArsipRilis(arsip, dir, batasIsiRilis); err != nil {
		return err
	}
	isi := filepath.Join(dir, "azzurapanel")
	for _, x := range []string{"azzurapanel", "pasang.sh"} {
		if s, err := os.Stat(filepath.Join(isi, x)); err != nil || !s.Mode().IsRegular() {
			return fmt.Errorf("arsip rilis tidak berisi azzurapanel/%s", x)
		}
	}
	v, err := m.tanyaVersi(ctx, filepath.Join(isi, "azzurapanel"))
	if err != nil {
		return fmt.Errorf("program baru tidak bisa dijalankan di STB ini: %w", err)
	}
	if v != ke || bandingVersi(v, dari) <= 0 {
		return fmt.Errorf("program di dalam arsip versi %s, seharusnya %s", v, ke)
	}

	lama := m.program + ".lama"
	if err := salinProgram(m.program, lama); err != nil {
		return fmt.Errorf("salinan panel yang sekarang tidak bisa dibuat: %w", err)
	}
	if ctx.Err() != nil {
		return errors.New("pembaruan dihentikan sebelum ada yang diganti")
	}
	m.lapor("Memasang AzzuraPanel %s", ke)
	if err = m.jalankanPemasang(ctx, isi); err == nil {
		m.lapor("Menunggu panel menjawab")
		err = m.tunggu(ctx)
	}
	if err == nil {
		return nil
	}
	return m.kembalikan(lama, dari, ke, err)
}

func (m *pembaru) jalankanPemasang(ctx context.Context, isi string) error {
	ctx, batal := context.WithTimeout(ctx, 5*time.Minute)
	defer batal()
	env := []string{}
	for _, e := range os.Environ() {
		// AZZURA_MODUL akan ikut memasang paket Debian.
		if !strings.HasPrefix(e, "AZZURA_MODUL=") && !strings.HasPrefix(e, "AZZURA_PEMBARUAN=") {
			env = append(env, e)
		}
	}
	if err := m.jalan(ctx, m.keluar, isi, append(env, "AZZURA_PEMBARUAN=1"), "sh", "pasang.sh"); err != nil {
		return fmt.Errorf("pemasangnya gagal (%w)", err)
	}
	return nil
}

func (m *pembaru) tunggu(ctx context.Context) error {
	return tungguSehat(ctx, m.sehat, m.tungguSehat, m.jeda)
}

func tungguSehat(ctx context.Context, sehat func() error, lama, jeda time.Duration) error {
	for mulai := time.Now(); ; {
		err := sehat()
		if err == nil {
			return nil
		}
		if time.Since(mulai) >= lama {
			return err
		}
		select {
		case <-ctx.Done():
			return errors.New("dihentikan di tengah jalan")
		case <-time.After(jeda):
		}
	}
}

// kembalikan memasang lagi program lama. Sengaja tidak memakai ctx pemanggil, supaya tetap selesai walau pembaruannya dihentikan.
func (m *pembaru) kembalikan(lama, dari, ke string, sebab error) error {
	m.lapor("Versi %s gagal: %v. Mengembalikan versi %s", ke, sebab, dari)
	awal := fmt.Sprintf("AzzuraPanel %s tidak jadi dipasang: %v", ke, sebab)
	if err := salinProgram(lama, m.program); err != nil {
		return fmt.Errorf("%s. Versi %s tidak bisa dikembalikan: %w", awal, dari, err)
	}
	ctx, batal := context.WithTimeout(context.Background(), m.tungguSehat+time.Minute)
	defer batal()
	_ = m.jalan(ctx, m.keluar, "", os.Environ(), "systemctl", "reset-failed", m.layanan) // supaya tidak ditolak karena terlalu sering gagal
	if err := m.jalan(ctx, m.keluar, "", os.Environ(), "systemctl", "restart", m.layanan); err != nil {
		return fmt.Errorf("%s. Versi %s sudah dikembalikan, tetapi panel tidak bisa dimulai ulang: %w", awal, dari, err)
	}
	if err := m.tunggu(ctx); err != nil {
		return fmt.Errorf("%s. Versi %s sudah dikembalikan, tetapi panel belum menjawab", awal, dari)
	}
	return fmt.Errorf("%s. Versi %s sudah dikembalikan dan berjalan", awal, dari)
}

// salinProgram menggantikan tujuan sekaligus, jadi program yang sedang berjalan tidak terganggu.
func salinProgram(asal, tujuan string) error {
	a, err := os.Open(asal)
	if err != nil {
		return err
	}
	defer a.Close()
	b, err := os.CreateTemp(filepath.Dir(tujuan), ".azzurapanel-*")
	if err != nil {
		return err
	}
	defer os.Remove(b.Name())
	_, err = io.Copy(b, a)
	if err = errorPertama(err, b.Chmod(0o755), b.Sync(), b.Close()); err != nil {
		return err
	}
	return os.Rename(b.Name(), tujuan)
}

func (m *pembaru) unduhArsip(ctx context.Context, nama, tujuan string) (string, error) {
	ctx, batal := context.WithTimeout(ctx, 10*time.Minute)
	defer batal()
	f, err := os.OpenFile(tujuan, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	err = unduhRilis(ctx, nama, m.batasArsip, io.MultiWriter(f, h))
	return hex.EncodeToString(h.Sum(nil)), errorPertama(err, f.Close())
}

var polaSha256 = regexp.MustCompile(`^[0-9a-f]{64}$`)

// sha256Tercatat mencari satu berkas di SHA256SUMS. Barisnya harus ada tepat satu.
func sha256Tercatat(daftar, nama string) (string, error) {
	ketemu, banyak := "", 0
	for _, l := range strings.Split(daftar, "\n") {
		jumlah, berkas, _ := strings.Cut(strings.TrimRight(l, "\r"), " ")
		if len(berkas) > 0 && (berkas[0] == ' ' || berkas[0] == '*') {
			berkas = berkas[1:]
		}
		if berkas == nama {
			ketemu, banyak = jumlah, banyak+1
		}
	}
	if banyak != 1 || !polaSha256.MatchString(ketemu) {
		return "", fmt.Errorf("SHA256SUMS tidak mencatat %s dengan benar, jadi tidak dipasang", nama)
	}
	return ketemu, nil
}

// bukaArsipRilis hanya menerima berkas dan folder biasa di dalam azzurapanel/. Izin berkasnya ditentukan di sini, bukan oleh arsip.
func bukaArsipRilis(arsip, tujuan string, maks int64) error {
	f, err := os.Open(arsip)
	if err != nil {
		return err
	}
	defer f.Close()
	rusak := errors.New("arsip rilis tidak bisa dibuka")
	z, err := gzip.NewReader(f)
	if err != nil {
		return rusak
	}
	t := tar.NewReader(io.LimitReader(z, maks+(8<<20))) // ditambah ruang untuk kepala tar
	for n := 0; ; n++ {
		h, err := t.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return rusak
		}
		if n >= batasBerkasRilis {
			return errors.New("arsip rilis berisi terlalu banyak berkas")
		}
		nama := strings.TrimSuffix(h.Name, "/")
		if path.Clean(nama) != nama || nama != "azzurapanel" && !strings.HasPrefix(nama, "azzurapanel/") || strings.ContainsAny(nama, "\\:\x00") {
			return fmt.Errorf("arsip rilis berisi jalur yang tidak wajar: %q", potong(h.Name, 100))
		}
		ke := filepath.Join(tujuan, filepath.FromSlash(nama))
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(ke, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if maks -= h.Size; maks < 0 {
				return errors.New("isi arsip rilis terlalu besar")
			}
			if err := tulisIsiArsip(ke, t); err != nil {
				return err
			}
		default:
			return fmt.Errorf("arsip rilis berisi tautan atau berkas khusus: %q", potong(h.Name, 100))
		}
	}
}

func tulisIsiArsip(ke string, r io.Reader) error {
	izin := os.FileMode(0o644)
	if b := filepath.Base(ke); b == "azzurapanel" || strings.HasSuffix(b, ".sh") {
		izin = 0o755
	}
	if err := os.MkdirAll(filepath.Dir(ke), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(ke, os.O_CREATE|os.O_EXCL|os.O_WRONLY, izin) // nama yang sama dua kali ditolak
	if err != nil {
		return errors.New("arsip rilis berisi berkas yang bentrok")
	}
	_, err = io.Copy(f, r)
	if err = errorPertama(err, f.Close()); err != nil {
		return fmt.Errorf("arsip rilis tidak bisa dibuka: %w", err)
	}
	return nil
}
