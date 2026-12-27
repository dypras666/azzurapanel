package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Plugin menambah kemampuan tanpa membesarkan panel: yang tidak dipasang tidak ada di STB, dan yang
// tidak aktif tidak menjalankan proses apa pun. Ada dua jenis:
//   - container: resep untuk Podman. Selama dimatikan container-nya tidak ada, datanya tetap di folder plugin;
//   - alat: satu skrip kecil yang dijalankan Bun hanya saat ada pemicu atau tombol ditekan, lalu berhenti;
//   - halaman: menyalakan satu halaman bawaan panel beserta operasinya, tanpa proses apa pun. Lihat halaman.go.
//   - layar: halaman web untuk layar HDMI (mode desktop). Browsernya hanya berjalan selama plugin itu aktif. Lihat desktop.go.

const (
	FolderPlugin = "/srv/plugin"             // data tiap plugin
	FolderSkrip  = "/opt/azzurapanel/plugin" // skrip plugin jenis alat
	awalanPlugin = "plugin-"                 // awalan nama container milik plugin
	maksSkrip    = 512 << 10
	umurKatalog  = 6 * time.Hour
	portPlugin   = 8100 // port plugin container dipilihkan mulai dari sini
	samaran      = "••••••••"
)

// alamatPlugin adalah tempat katalog diambil. Kosong berarti hanya katalog bawaan yang dipakai.
var alamatPlugin = "https://raw.githubusercontent.com/dypras666/azzurapanel/main/plugin"

var (
	polaIDPlugin    = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}$`)
	polaNamaSetelan = regexp.MustCompile(`^[a-z][a-z0-9_]{0,30}$`)
	polaVersiPlugin = regexp.MustCompile(`^\d{1,4}(?:\.\d{1,4}){0,3}$`)
	polaNamaVersi   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,19}$`)
	polaVolPlugin   = regexp.MustCompile(`^([a-z][a-z0-9_-]{0,30}):(/[A-Za-z0-9/_.-]{1,200})$`)
	polaIsian       = regexp.MustCompile(`\{([a-z_.]+)\}`)
	polaHash        = regexp.MustCompile(`^[a-f0-9]{64}$`)

	kelompokPlugin = []string{"cadangan", "database", "pemantauan", "notifikasi", "situs", "alat"}
	pemicuPlugin   = []string{"masalah", "cadangan", "harian", "jam"}
	// opKhusus adalah alamat API yang bukan operasi, tetapi boleh diminta plugin di manifesnya.
	opKhusus = []string{"cadangan_unduh"}
)

// SetelanPlugin adalah satu isian yang ditanyakan ke pemilik STB.
type SetelanPlugin struct {
	Nama    string   `json:"nama"`
	Judul   string   `json:"judul"`
	Jenis   string   `json:"jenis"` // teks, angka, pilihan, saklar, sandi (rahasia satu baris), rahasia (rahasia beberapa baris)
	Ket     string   `json:"ket,omitempty"`
	Contoh  string   `json:"contoh,omitempty"`
	Wajib   bool     `json:"wajib,omitempty"`
	Bawaan  string   `json:"bawaan,omitempty"`
	Pilihan []string `json:"pilihan,omitempty"`
	Pola    string   `json:"pola,omitempty"`
	Min     int      `json:"min,omitempty"`
	Maks    int      `json:"maks,omitempty"`
	Untuk   string   `json:"untuk,omitempty"` // "nama=nilai": hanya ditanyakan kalau setelan lain bernilai itu
}

func (s *SetelanPlugin) rahasia() bool { return s.Jenis == "sandi" || s.Jenis == "rahasia" }

type TombolPlugin struct {
	ID    string `json:"id"`
	Judul string `json:"judul"`
	Ket   string `json:"ket,omitempty"`
}

type BerkasPlugin struct {
	SHA256 string `json:"sha256"`
	Ukuran int    `json:"ukuran"`
}

// VersiWadah adalah satu pilihan versi program di dalam plugin container, misalnya PostgreSQL 17.
// Env, volume, dan perintah hanya diisi kalau versi itu butuh yang berbeda dari resep bawaannya.
// Versi yang datanya tidak terbaca versi lain diberi folder volume sendiri: image PostgreSQL, misalnya,
// menolak menyala kalau foldernya berisi data versi lain yang tertinggal dari pemasangan sebelumnya.
type VersiWadah struct {
	// Nama adalah awalan tag image-nya, misalnya 17 untuk postgres:17.12-alpine. Plugin yang terpasang hanya
	// diperbarui ke pilihan bernama sama, jadi namanya dipilih sebatas data lama masih terbaca image yang baru.
	Nama     string            `json:"nama"`
	Image    string            `json:"image"`
	Ket      string            `json:"ket,omitempty"`
	Env      map[string]string `json:"env,omitempty"`
	Volume   []string          `json:"volume,omitempty"`
	Perintah []string          `json:"perintah,omitempty"`
}

type WadahPlugin struct {
	Image string `json:"image"`
	// Versi berisi pilihan versi program, yang disarankan di depan. Panel 1.0.0 tidak mengenalnya dan selalu
	// memasang resep bawaan, jadi pilihan pertama harus sama dengan resep bawaan itu.
	Versi []VersiWadah `json:"versi,omitempty"`
	Port  int          `json:"port,omitempty"` // port di dalam container yang dibuka ke jaringan rumah
	Buka  bool         `json:"buka,omitempty"` // port itu berisi halaman web
	// Masuk diisi plugin yang halamannya memakai login panel. Tombol Buka membawa izin sekali pakai ke /masuk di halaman itu,
	// yang ditandatangani dengan {sandi}. Lihat izinMasuk.
	Masuk bool `json:"masuk,omitempty"`
	// JaringanSTB diisi plugin yang harus memakai jaringan STB langsung, misalnya karena mencari perangkat lewat siaran UDP
	// yang tidak sampai ke jaringan container. Isinya port tetap yang ikut dibuka, seperti 8765/tcp. Programnya membuka {port} sendiri.
	JaringanSTB []string          `json:"jaringan_stb,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
	Volume      []string          `json:"volume,omitempty"` // nama:/tujuan, disimpan di folder data plugin
	Perintah    []string          `json:"perintah,omitempty"`
	MemoriMB    int               `json:"memori_mb"`
}

type InfoPlugin struct {
	Judul string `json:"judul"`
	Isi   string `json:"isi"`
}

// Manifes menjelaskan satu plugin. Isinya data saja: yang menggambar halamannya tetap panel.
type Manifes struct {
	ID         string                  `json:"id"`
	Nama       string                  `json:"nama"`
	Versi      string                  `json:"versi"`
	Ket        string                  `json:"ket"`
	Kelompok   string                  `json:"kelompok"`
	Jenis      string                  `json:"jenis"`           // container, alat, layar, atau halaman
	Panel      string                  `json:"panel,omitempty"` // versi panel paling rendah
	Ukuran     int                     `json:"ukuran_mb"`       // yang ditambahkan ke penyimpanan
	RAM        int                     `json:"ram_mb"`          // selama bekerja. Plugin jenis alat tidak memakai RAM saat diam
	Situs      string                  `json:"situs,omitempty"`
	Setelan    []SetelanPlugin         `json:"setelan,omitempty"`
	Tombol     []TombolPlugin          `json:"tombol,omitempty"`
	Pemicu     []string                `json:"pemicu,omitempty"`      // kapan skripnya dijalankan sendiri oleh panel
	Operasi    []string                `json:"operasi,omitempty"`     // operasi panel yang boleh dipanggil skripnya
	BatasMenit int                     `json:"batas_menit,omitempty"` // lama terpanjang satu kali jalan, bawaannya 10
	Berkas     *BerkasPlugin           `json:"berkas,omitempty"`
	Web        map[string]BerkasPlugin `json:"web,omitempty"` // halaman plugin layar, menurut nama berkasnya
	Container  *WadahPlugin            `json:"container,omitempty"`
	Database   bool                    `json:"database,omitempty"`  // dibuatkan database MariaDB
	Replikasi  string                  `json:"replikasi,omitempty"` // utama atau replika, hanya untuk plugin PostgreSQL. Lihat replikasi.go
	Halaman    string                  `json:"halaman,omitempty"`   // kunci halaman bawaan panel yang dinyalakan plugin jenis halaman atau container
	Info       []InfoPlugin            `json:"info,omitempty"`
}

// PluginTerpasang disimpan satu berkas per plugin di folder data panel.
type PluginTerpasang struct {
	Manifes      Manifes           `json:"manifes"` // resep container di dalamnya sudah resep versi yang dipilih
	Setelan      map[string]string `json:"setelan"`
	Aktif        bool              `json:"aktif"`
	Port         int               `json:"port,omitempty"`
	Sandi        string            `json:"sandi,omitempty"`         // dibuat panel, dipakai manifes sebagai {sandi}
	VersiProgram string            `json:"versi_program,omitempty"` // nama pilihan versi yang dipasang, tetap sampai plugin dihapus
	Lokasi       string            `json:"lokasi,omitempty"`        // lokasi penyimpanan datanya, kosong berarti di STB
	SandiReplika string            `json:"sandi_replika,omitempty"` // terisi selama replikasi dibuka
	DB           string            `json:"db,omitempty"`
	DBSandi      string            `json:"db_sandi,omitempty"`
	Dipasang     time.Time         `json:"dipasang"`
	Diperbarui   time.Time         `json:"diperbarui"`
	Terakhir     *HasilPlugin      `json:"terakhir,omitempty"`
}

type HasilPlugin struct {
	Waktu    time.Time `json:"waktu"`
	Pemicu   string    `json:"pemicu"`
	Berhasil bool      `json:"berhasil"`
	Pesan    string    `json:"pesan"`
}

type keadaanPlugin struct {
	mu      sync.Mutex
	token   map[string]*Pelaku // hash token sementara milik skrip yang sedang berjalan
	jam     string             // jam dan hari terakhir pemicu berkala dijalankan
	hari    string
	periksa time.Time
	masalah []string   // judul masalah pada pemeriksaan terakhir
	giliran sync.Mutex // satu putaran pemicu berkala pada satu waktu

	kunciKatalog sync.Mutex
	katalog      []Manifes
	menyusul     map[string][2]string // id plugin -> versi plugin dan versi panel yang membawanya
	sumber       string
	sampai       time.Time
	galat        string
}

// ---- manifes dan katalog ----

func isiPola(s string, nilai map[string]string) (string, error) {
	var salah error
	out := polaIsian.ReplaceAllStringFunc(s, func(m string) string {
		v, ada := nilai[m[1:len(m)-1]]
		if !ada {
			salah = fmt.Errorf("isian %s tidak dikenal", m)
		}
		return v
	})
	return out, salah
}

// izinMasuk membuat izin sekali pakai untuk halaman plugin, berbentuk waktu.acak.cap. Capnya HMAC-SHA256 dari "masuk|waktu.acak"
// dengan sandi plugin itu, jadi halamannya bisa memeriksa sendiri tanpa menghubungi panel.
func izinMasuk(sandi string, kini time.Time) string {
	isi := strconv.FormatInt(kini.Add(time.Minute).Unix(), 10) + "." + sandiAcak(24)
	h := hmac.New(sha256.New, []byte(sandi))
	h.Write([]byte("masuk|" + isi))
	return isi + "." + hex.EncodeToString(h.Sum(nil))
}

func (p *Panel) nilaiPola(x *PluginTerpasang) map[string]string {
	n := map[string]string{"id": x.Manifes.ID, "sandi": x.Sandi, "port": strconv.Itoa(x.Port), "ip": p.sistem.IPRumah(),
		"db": x.DB, "db_pengguna": x.DB, "db_sandi": x.DBSandi, "db_host": "host.containers.internal", "db_port": strconv.Itoa(PortDB)}
	for _, s := range x.Manifes.Setelan {
		n["setelan."+s.Nama] = x.Setelan[s.Nama]
	}
	return n
}

func (p *Panel) periksaManifes(m *Manifes) error {
	salah := func(f string, a ...any) error {
		return fmt.Errorf("plugin %s: %s", potong(m.ID, 40), fmt.Sprintf(f, a...))
	}
	switch {
	case !polaIDPlugin.MatchString(m.ID):
		return salah("id tidak sah")
	case m.Nama == "" || len(m.Nama) > 40 || m.Ket == "" || len(m.Ket) > 400 || !polaVersiPlugin.MatchString(m.Versi):
		return salah("nama, keterangan, atau versi tidak sah")
	case !slices.Contains(kelompokPlugin, m.Kelompok):
		return salah("kelompok %q tidak dikenal", m.Kelompok)
	case m.Panel != "" && !polaVersiPlugin.MatchString(m.Panel), m.Situs != "" && !strings.HasPrefix(m.Situs, "https://"):
		return salah("versi panel atau alamat situsnya tidak sah")
	case len(m.Setelan) > 24 || len(m.Tombol) > 6 || len(m.Info) > 8 || m.BatasMenit < 0 || m.BatasMenit > 120 || m.Ukuran < 0 || m.RAM < 0:
		return salah("isinya melebihi batas")
	}
	nama := map[string]bool{}
	for i := range m.Setelan {
		s := &m.Setelan[i]
		if !polaNamaSetelan.MatchString(s.Nama) || nama[s.Nama] || s.Judul == "" || len(s.Judul) > 60 || len(s.Ket) > 600 || len(s.Bawaan) > 200 {
			return salah("setelan %q tidak sah", potong(s.Nama, 40))
		}
		switch s.Jenis {
		case "teks", "sandi", "rahasia", "angka", "saklar":
		case "pilihan":
			if len(s.Pilihan) == 0 || len(s.Pilihan) > 20 {
				return salah("setelan %s tidak punya pilihan", s.Nama)
			}
		default:
			return salah("jenis setelan %q tidak dikenal", potong(s.Jenis, 20))
		}
		if _, err := regexp.Compile(s.Pola); err != nil {
			return salah("pola setelan %s tidak sah", s.Nama)
		}
		nama[s.Nama] = true
	}
	for _, s := range m.Setelan {
		if k, _, ada := strings.Cut(s.Untuk, "="); s.Untuk != "" && (!ada || !nama[k] || k == s.Nama) {
			return salah("syarat setelan %s tidak sah", s.Nama)
		}
	}
	tombol := map[string]bool{}
	for _, t := range m.Tombol {
		if !polaNamaSetelan.MatchString(t.ID) || tombol[t.ID] || t.Judul == "" || len(t.Judul) > 40 || len(t.Ket) > 200 {
			return salah("tombol %q tidak sah", potong(t.ID, 40))
		}
		tombol[t.ID] = true
	}
	contoh := p.nilaiPola(&PluginTerpasang{Manifes: *m})
	uji := func(s string) bool { _, err := isiPola(s, contoh); return err == nil }
	for _, x := range m.Info {
		if x.Judul == "" || len(x.Judul) > 60 || len(x.Isi) > 400 || !uji(x.Isi) {
			return salah("keterangan %q tidak sah", potong(x.Judul, 40))
		}
	}
	if _, ada := halamanPlugin[m.Halaman]; m.Halaman != "" && (!ada || m.Jenis != "halaman" && m.Jenis != "container") {
		return salah("halaman %q tidak ada di panel ini, atau jenis pluginnya tidak boleh punya halaman", potong(m.Halaman, 40))
	}
	if m.Replikasi != "" && (m.Jenis != "container" || m.Replikasi != replikasiUtama && m.Replikasi != replikasiReplika) {
		return salah("replikasi %q tidak dikenal", potong(m.Replikasi, 20))
	}
	switch m.Jenis {
	case "halaman":
		if m.Berkas != nil || m.Container != nil || m.Database || len(m.Pemicu)+len(m.Operasi)+len(m.Tombol)+len(m.Setelan) > 0 {
			return salah("plugin halaman hanya menyebut halaman panel yang dinyalakannya")
		}
		if m.Halaman == "" {
			return salah("plugin halaman harus menyebut halamannya")
		}
	case "alat":
		if m.Berkas == nil || !polaHash.MatchString(m.Berkas.SHA256) || m.Berkas.Ukuran <= 0 || m.Berkas.Ukuran > maksSkrip || m.Container != nil || m.Database || m.Web != nil {
			return salah("keterangan skripnya tidak sah")
		}
		for _, x := range m.Pemicu {
			if !slices.Contains(pemicuPlugin, x) {
				return salah("pemicu %q tidak dikenal", potong(x, 20))
			}
		}
		for _, id := range m.Operasi {
			if op := p.perID[id]; !slices.Contains(opKhusus, id) && (op == nil || op.Izin > IzinKelola) {
				return salah("operasi %q tidak ada atau tidak boleh dipakai plugin", potong(id, 40))
			}
		}
	case "container":
		c := m.Container
		if c == nil || m.Berkas != nil || m.Web != nil || len(m.Pemicu)+len(m.Operasi)+len(m.Tombol) > 0 {
			return salah("plugin container hanya berisi resep container")
		}
		// Tanpa tag, isi image bisa berubah diam-diam.
		if nama := c.Image[strings.LastIndex(c.Image, "/")+1:]; !polaImage.MatchString(c.Image) || !strings.ContainsAny(nama, ":@") {
			return salah("image harus ditulis lengkap dengan tag-nya")
		}
		if c.Port < 0 || c.Port > 65535 || c.Buka && c.Port == 0 || c.MemoriMB < 16 || c.MemoriMB > 2048 || len(c.Versi) > 8 {
			return salah("port, memori, atau jumlah isinya tidak sah")
		}
		if _, err := c.portSTB(); err != nil || len(c.JaringanSTB) > 8 || c.JaringanSTB != nil && c.Port == 0 {
			return salah("port jaringan STB-nya tidak sah")
		}
		if c.Masuk && (!c.Buka || !slices.Contains(slices.Collect(maps.Values(c.Env)), "{sandi}")) {
			return salah("halaman yang memakai login panel harus menerima sandi buatan panel")
		}
		resep := func(r *WadahPlugin) error {
			if len(r.Env) > 40 || len(r.Volume) > 6 || len(r.Perintah) > 30 {
				return salah("port, memori, atau jumlah isinya tidak sah")
			}
			for k, v := range r.Env {
				if !polaEnv.MatchString(k) || len(v) > 2000 || !uji(v) {
					return salah("variabel %q tidak sah", potong(k, 40))
				}
			}
			for _, v := range r.Volume {
				if !polaVolPlugin.MatchString(v) || strings.Contains(v, "..") {
					return salah("volume %q tidak sah", potong(v, 60))
				}
			}
			for _, v := range r.Perintah {
				if len(v) > 500 || !uji(v) {
					return salah("perintahnya tidak sah")
				}
			}
			return nil
		}
		if err := resep(c); err != nil {
			return err
		}
		versi := map[string]bool{}
		for i := range c.Versi {
			v := &c.Versi[i]
			if !polaNamaVersi.MatchString(v.Nama) || versi[v.Nama] || len(v.Ket) > 120 {
				return salah("pilihan versi %q tidak sah", potong(v.Nama, 40))
			}
			versi[v.Nama] = true
			// Sidik memastikan yang diunduh persis image yang sudah dicoba. Tag-nya harus cocok dengan nama pilihannya,
			// supaya versi yang tertulis di panel sama dengan isi image.
			if !polaImage.MatchString(v.Image) || !strings.Contains(v.Image, "@sha256:") || !versiCocok(v.Image, v.Nama) {
				return salah("image versi %s harus memakai tag yang diawali %s dan sidik sha256", v.Nama, v.Nama)
			}
			if i == 0 && (v.Image != c.Image || v.Env != nil || v.Volume != nil || v.Perintah != nil) {
				return salah("pilihan versi pertama harus sama dengan resep bawaannya")
			}
			// Isian yang ada tetapi kosong hilang saat katalog disusun, lalu versi itu diam-diam memakai resep bawaan.
			if v.Env != nil && len(v.Env) == 0 || v.Volume != nil && len(v.Volume) == 0 || v.Perintah != nil && len(v.Perintah) == 0 {
				return salah("env, volume, dan perintah versi %s tidak boleh kosong", v.Nama)
			}
			if err := resep(c.resep(v)); err != nil {
				return err
			}
		}
	case "layar":
		if m.Berkas != nil || m.Container != nil || m.Database || len(m.Pemicu)+len(m.Operasi)+len(m.Tombol) > 0 {
			return salah("plugin layar hanya berisi halaman web")
		}
		if err := periksaWeb(m); err != nil {
			return salah("%v", err)
		}
	default:
		return salah("jenis %q tidak dikenal", potong(m.Jenis, 20))
	}
	return nil
}

func (m *Manifes) butuhPanel() bool { return m.Panel != "" && bandingVersi(m.Panel, Versi) > 0 }

func (m *Manifes) pilihanVersi() []VersiWadah {
	if m.Container == nil {
		return nil
	}
	return m.Container.Versi
}

// versiCocok menjawab apakah image itu berisi versi bernama n: tag-nya n sendiri, atau n disusul titik atau
// tanda hubung. Jadi postgres:17.12-alpine cocok dengan 17, tetapi tidak dengan 1.
func versiCocok(image, n string) bool {
	image, _, _ = strings.Cut(image, "@")
	_, tag, _ := strings.Cut(image[strings.LastIndex(image, "/")+1:], ":")
	sisa, ya := strings.CutPrefix(tag, n)
	return ya && n != "" && (sisa == "" || strings.ContainsRune(".-_", rune(sisa[0])))
}

// resep memberi resep container untuk satu pilihan versi: resep bawaan dengan image versi itu, ditambah
// env, volume, dan perintah yang disebut versi itu sendiri.
func (c *WadahPlugin) resep(v *VersiWadah) *WadahPlugin {
	r := *c
	r.Image, r.Versi = v.Image, nil
	if v.Env != nil {
		r.Env = v.Env
	}
	if v.Volume != nil {
		r.Volume = v.Volume
	}
	if v.Perintah != nil {
		r.Perintah = v.Perintah
	}
	return &r
}

// portSTB mengurai port tetap milik plugin yang memakai jaringan STB. Port milik STB sendiri ditolak.
func (c *WadahPlugin) portSTB() ([]PortBuka, error) {
	l, err := bacaTambahan(c.JaringanSTB)
	if err != nil {
		return nil, err
	}
	for _, x := range l {
		if x.Port < 1024 || portPanel[x.Port] != "" {
			return nil, galat(400, "port %d tidak boleh dipakai plugin", x.Port)
		}
	}
	return l, nil
}

// uraiKatalog membuang manifes yang tidak lolos pemeriksaan. Fungsi lapor menerima alasannya.
func (p *Panel) uraiKatalog(b []byte, lapor func(error)) ([]Manifes, error) {
	var k struct {
		Format int       `json:"format"`
		Plugin []Manifes `json:"plugin"`
	}
	if err := json.Unmarshal(b, &k); err != nil {
		return nil, fmt.Errorf("katalog plugin tidak terbaca: %w", err)
	}
	if k.Format != 1 {
		return nil, fmt.Errorf("katalog plugin memakai format %d, panel ini hanya mengerti format 1", k.Format)
	}
	out, ada := []Manifes{}, map[string]bool{}
	for i := range k.Plugin {
		m := &k.Plugin[i]
		if err := p.periksaManifes(m); err != nil {
			lapor(err)
			continue
		}
		if !ada[m.ID] {
			ada[m.ID] = true
			out = append(out, *m)
		}
	}
	return out, nil
}

func (p *Panel) katalogBawaan() []Manifes {
	b, _ := pluginBawaan.ReadFile("plugin/daftar.json")
	l, _ := p.uraiKatalog(b, func(error) {})
	return l
}

// katalog memberi daftar plugin yang bisa dipasang. Katalog di GitHub hanya diambil saat halaman Plugin dibuka,
// paling sering enam jam sekali, jadi tidak ada yang berjalan di latar untuk ini.
func (p *Panel) katalog(ctx context.Context, segar bool) (l []Manifes, sumber, peringatan string) {
	k := &p.plugin
	k.kunciKatalog.Lock()
	defer k.kunciKatalog.Unlock()
	if k.katalog != nil && !segar && time.Now().Before(k.sampai) {
		return k.katalog, k.sumber, k.galat
	}
	k.katalog, k.sumber, k.sampai, k.galat, k.menyusul = p.katalogBawaan(), "bawaan", time.Now().Add(umurKatalog), "", nil
	if alamatPlugin == "" {
		return k.katalog, k.sumber, ""
	}
	c, batal := context.WithTimeout(ctx, 12*time.Second)
	defer batal()
	var jauh []Manifes
	r, err := ambilHTTP(c, alamatPlugin+"/daftar.json", "application/json")
	if err == nil {
		var b []byte
		b, err = io.ReadAll(io.LimitReader(r.Body, 1<<20))
		r.Body.Close()
		if err == nil {
			jauh, err = p.uraiKatalog(b, func(error) {})
		}
	}
	if err != nil {
		// Tanpa internet, plugin bawaan tetap bisa dipasang. Dicoba lagi sepuluh menit kemudian.
		k.galat, k.sampai = "Katalog terbaru belum terambil, yang tampil plugin bawaan panel: "+err.Error(), time.Now().Add(10*time.Minute)
		return k.katalog, k.sumber, k.galat
	}
	gabung, menyusul := slices.Clone(k.katalog), map[string][2]string{}
	for _, m := range jauh {
		i := slices.IndexFunc(gabung, func(x Manifes) bool { return x.ID == m.ID })
		switch {
		case i >= 0 && m.butuhPanel(): // versi bawaan masih bisa dipakai panel ini
			if bandingVersi(m.Versi, gabung[i].Versi) > 0 {
				menyusul[m.ID] = [2]string{m.Versi, m.Panel}
			}
		case i >= 0:
			gabung[i] = m
		default:
			gabung = append(gabung, m)
		}
	}
	k.katalog, k.sumber, k.menyusul = gabung, "github", menyusul
	return k.katalog, k.sumber, ""
}

func (p *Panel) cariKatalog(ctx context.Context, id string) (*Manifes, error) {
	l, _, _ := p.katalog(ctx, false)
	for i := range l {
		if l[i].ID == id {
			m := l[i]
			return &m, nil
		}
	}
	return nil, galat(404, "plugin %s tidak ada di katalog", potong(id, 40))
}

// ambilSkrip memberi skrip plugin yang isinya persis seperti yang dicatat katalog.
func (p *Panel) ambilSkrip(ctx context.Context, m *Manifes) ([]byte, error) {
	cocok := func(b []byte) bool {
		h := sha256.Sum256(b)
		return len(b) == m.Berkas.Ukuran && hex.EncodeToString(h[:]) == m.Berkas.SHA256
	}
	if b, err := pluginBawaan.ReadFile("plugin/" + m.ID + "/index.js"); err == nil && cocok(b) {
		return b, nil
	}
	if alamatPlugin == "" {
		return nil, galat(502, "skrip plugin %s tidak ada di panel ini", m.Nama)
	}
	r, err := ambilHTTP(ctx, alamatPlugin+"/"+m.ID+"/index.js", "")
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, maksSkrip+1))
	if err != nil {
		return nil, galat(502, "skrip plugin %s tidak terunduh sampai selesai", m.Nama)
	}
	if !cocok(b) {
		return nil, galat(502, "skrip plugin %s berbeda dari yang dicatat katalog, jadi tidak dipasang", m.Nama)
	}
	return b, nil
}

// ---- setelan ----

func tampak(s *SetelanPlugin, nilai map[string]string) bool {
	k, v, ada := strings.Cut(s.Untuk, "=")
	return !ada || nilai[k] == v
}

// rapikanSetelan memeriksa isian menurut manifes. Yang tidak disebut memakai nilai lama, lalu nilai bawaan.
// Isian rahasia yang dikosongkan berarti tidak diubah.
func rapikanSetelan(m *Manifes, baru, lama map[string]string) (map[string]string, error) {
	out, kenal := map[string]string{}, map[string]bool{}
	for i := range m.Setelan {
		s := &m.Setelan[i]
		kenal[s.Nama] = true
		v, ada := baru[s.Nama]
		v = strings.TrimSpace(v)
		if w, punya := lama[s.Nama]; punya && (!ada || s.rahasia() && (v == "" || v == tersamar || v == samaran)) {
			v = w
		} else if !ada {
			v = s.Bawaan
		}
		if s.Jenis == "saklar" && v == "" {
			v = "tidak"
		}
		out[s.Nama] = v
	}
	for k := range baru {
		if !kenal[k] {
			return nil, galat(400, "setelan %q tidak dikenal plugin ini", potong(k, 40))
		}
	}
	for i := range m.Setelan {
		s := &m.Setelan[i]
		v := out[s.Nama]
		if !tampak(s, out) {
			continue
		}
		if v == "" {
			if s.Wajib {
				return nil, galat(400, "%s wajib diisi", s.Judul)
			}
			continue
		}
		switch s.Jenis {
		case "angka":
			n, err := strconv.Atoi(v)
			if err != nil || n < s.Min || s.Maks > 0 && n > s.Maks {
				return nil, galat(400, "%s harus berupa angka, paling kecil %d", s.Judul, s.Min)
			}
			out[s.Nama] = strconv.Itoa(n)
		case "pilihan":
			if !slices.Contains(s.Pilihan, v) {
				return nil, galat(400, "%s harus salah satu dari: %s", s.Judul, strings.Join(s.Pilihan, ", "))
			}
		case "saklar":
			if v != "ya" && v != "tidak" {
				return nil, galat(400, "%s harus ya atau tidak", s.Judul)
			}
		case "rahasia":
			if len(v) > 8000 {
				return nil, galat(400, "%s terlalu panjang", s.Judul)
			}
		default:
			if len(v) > 1000 || strings.ContainsAny(v, "\r\n\x00") {
				return nil, galat(400, "%s terlalu panjang atau berisi baris baru", s.Judul)
			}
		}
		if ok, _ := regexp.MatchString(`^(?:`+s.Pola+`)$`, v); s.Pola != "" && !ok {
			contoh := ""
			if s.Contoh != "" {
				contoh = ". Contoh yang benar: " + s.Contoh
			}
			return nil, galat(400, "%s tidak sah%s", s.Judul, contoh)
		}
	}
	return out, nil
}

// ---- penyimpanan ----

func (p *Panel) berkasPlugin(id string) string {
	return filepath.Join(p.folder, "plugin", id+".json")
}
func (p *Panel) berkasMasalah() string { return filepath.Join(p.folder, "masalah.json") }
func (p *Panel) berkasMasukan(id string) string {
	return filepath.Join(p.folder, "plugin", id+".masukan")
}

func (p *Panel) bacaPlugin(id string) (*PluginTerpasang, error) {
	if !polaIDPlugin.MatchString(id) {
		return nil, galat(404, "plugin %s tidak ada", potong(id, 40))
	}
	b, err := os.ReadFile(p.berkasPlugin(id))
	if err != nil {
		return nil, galat(404, "plugin %s belum dipasang", id)
	}
	var x PluginTerpasang
	if err := json.Unmarshal(b, &x); err != nil || x.Manifes.ID != id {
		return nil, galat(500, "catatan plugin %s rusak", id)
	}
	if x.Setelan == nil {
		x.Setelan = map[string]string{}
	}
	return &x, nil
}

func (p *Panel) simpanPlugin(x *PluginTerpasang) error {
	b, err := json.MarshalIndent(x, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p.berkasPlugin(x.Manifes.ID)), 0o700); err != nil {
		return err
	}
	return tulisUtuh(p.berkasPlugin(x.Manifes.ID), b)
}

func (p *Panel) pluginTerpasang() []*PluginTerpasang {
	l, _ := filepath.Glob(filepath.Join(p.folder, "plugin", "*.json"))
	out := []*PluginTerpasang{}
	for _, f := range l {
		if x, err := p.bacaPlugin(strings.TrimSuffix(filepath.Base(f), ".json")); err == nil {
			out = append(out, x)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Manifes.Nama < out[j].Manifes.Nama })
	return out
}

func (p *Panel) adaPluginAlat() bool {
	return slices.ContainsFunc(p.pluginTerpasang(), func(x *PluginTerpasang) bool { return x.Manifes.Jenis == "alat" })
}

// pesanPlugin menahan satu plugin supaya tidak dikerjakan dua hal sekaligus.
func (p *Panel) pesanPlugin(id string) (func(), error) {
	k := "plugin/" + id
	p.kunciSibuk.Lock()
	defer p.kunciSibuk.Unlock()
	if p.sibuk[k] {
		return nil, galat(409, "plugin %s sedang dikerjakan, tunggu sampai selesai", id)
	}
	p.sibuk[k] = true
	return func() {
		p.kunciSibuk.Lock()
		delete(p.sibuk, k)
		p.kunciSibuk.Unlock()
	}, nil
}

func (p *Panel) tugasPlugin(judul, id string, f func(ctx context.Context, lapor func(string)) (any, error)) (any, error) {
	lepas, err := p.pesanPlugin(id)
	if err != nil {
		return nil, err
	}
	t, err := p.tugas.Mulai(judul, 45*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) {
		defer lepas()
		return f(ctx, lapor)
	})
	if err != nil {
		lepas()
		return nil, err
	}
	return t, nil
}

// ---- plugin container ----

func (p *Panel) spekPlugin(x *PluginTerpasang) (SpekContainer, error) {
	c, n := x.Manifes.Container, p.nilaiPola(x)
	s := SpekContainer{Nama: awalanPlugin + x.Manifes.ID, Image: c.Image, Env: map[string]string{}, MemoriMB: c.MemoriMB, Otomatis: true, plugin: x.Manifes.ID, lokasi: x.Lokasi}
	if s.jaringanSTB = c.JaringanSTB != nil; c.Port > 0 && !s.jaringanSTB {
		s.Port = []string{fmt.Sprintf("%d:%d", x.Port, c.Port)}
	}
	var err error
	for k, v := range c.Env {
		if s.Env[k], err = isiPola(v, n); err != nil {
			return s, err
		}
	}
	for _, v := range c.Volume {
		nama, tujuan, _ := strings.Cut(v, ":")
		s.Volume = append(s.Volume, jalurData(x.Manifes.ID, x.Lokasi)+"/"+nama+":"+tujuan)
	}
	for _, v := range c.Perintah {
		if v, err = isiPola(v, n); err != nil {
			return s, err
		}
		s.Perintah = append(s.Perintah, v)
	}
	return s, nil
}

// portSTB memberi port tetap plugin yang memakai jaringan STB langsung.
func (x *PluginTerpasang) portSTB() []PortBuka {
	if x.Manifes.Container == nil {
		return nil
	}
	l, _ := x.Manifes.Container.portSTB()
	return l
}

func (p *Panel) matikanWadah(ctx context.Context, id string) error {
	err := p.wadah.Hapus(ctx, awalanPlugin+id)
	if g := (*Galat)(nil); errors.As(err, &g) && g.Status == 404 {
		return nil
	}
	return err
}

// nyalakanWadah membuat ulang container plugin dari manifesnya. Datanya ada di folder plugin, jadi tidak ikut hilang.
func (p *Panel) nyalakanWadah(ctx context.Context, x *PluginTerpasang, lapor func(string)) error {
	s, err := p.spekPlugin(x)
	if err != nil {
		return err
	}
	data := p.folderData(x.Manifes.ID, x.Lokasi)
	if x.Lokasi != "" {
		if err := p.lokasiSiap(x.Lokasi); err != nil {
			return err
		}
		if _, err := os.Stat(data); err != nil { // dibuat ulang berarti database kosong, padahal datanya hanya sedang tidak ada
			return galat(409, "data %s tidak ada di lokasi %s. Pastikan disk atau folder NAS-nya yang benar", x.Manifes.Nama, x.Lokasi)
		}
	}
	for _, v := range x.Manifes.Container.Volume {
		nama, _, _ := strings.Cut(v, ":")
		d := filepath.Join(data, nama)
		if err := os.MkdirAll(d, 0o777); err != nil {
			return err
		}
		// Tiap image memakai penggunanya sendiri. Folder induknya hanya bisa dimasuki root dan panel.
		_ = os.Chmod(d, 0o777)
	}
	if err := p.matikanWadah(ctx, x.Manifes.ID); err != nil {
		return err
	}
	_, err = p.wadah.Buat(ctx, s, lapor)
	return err
}

// databasePlugin membuatkan database di server utama. Sisa pemasangan sebelumnya dipakai lagi dengan sandi baru.
func (p *Panel) databasePlugin(ctx context.Context, x *PluginTerpasang) error {
	db, _, err := p.basis(serverUtama)
	if err != nil {
		return err
	}
	nama, sandi := "plugin_"+strings.ReplaceAll(x.Manifes.ID, "-", "_"), sandiAcak(24)
	if len(nama) > 32 {
		nama = nama[:32]
	}
	if _, err := p.adaDB(ctx, serverUtama, nama); err == nil {
		if err := db.GantiSandi(ctx, nama, sandi); err != nil {
			return err
		}
	} else if err := db.Buat(ctx, nama, nama, sandi, true); err != nil {
		return err
	}
	x.DB, x.DBSandi = nama, sandi
	return nil
}

// versiProgram memberi nama versi program plugin yang terpasang. Plugin yang dipasang sebelum ada pilihan versi
// belum mencatatnya, jadi dikenali dari tag image-nya di antara pilihan katalog.
func (x *PluginTerpasang) versiProgram(pilihan []VersiWadah) string {
	nama := x.VersiProgram
	if nama != "" || x.Manifes.Container == nil {
		return nama
	}
	for _, v := range pilihan {
		if len(v.Nama) > len(nama) && versiCocok(x.Manifes.Container.Image, v.Nama) {
			nama = v.Nama // yang paling panjang: 9.2, bukan 9
		}
	}
	return nama
}

// berdata menjawab apakah plugin yang terpasang menyimpan data yang belum tentu terbaca versi lain.
func (x *PluginTerpasang) berdata() bool {
	return x.DB != "" || x.Manifes.Container != nil && len(x.Manifes.Container.Volume) > 0
}

const caraPindahVersi = "cadangkan dulu datanya, hapus plugin ini beserta datanya, lalu pasang lagi"

// pilihVersi menentukan versi program yang dipasang: yang diminta, atau pilihan pertama di katalog.
// Plugin yang sudah terpasang (x) tetap di versinya, dan pembaruan hanya mengganti image untuk versi itu,
// karena data yang ditulis satu versi belum tentu terbaca versi lain.
func pilihVersi(m *Manifes, x *PluginTerpasang, minta string) (*VersiWadah, error) {
	l, kini := m.pilihanVersi(), ""
	cari := func(n string) *VersiWadah {
		if i := slices.IndexFunc(l, func(v VersiWadah) bool { return v.Nama == n }); i >= 0 {
			return &l[i]
		}
		return nil
	}
	if x != nil {
		kini = x.versiProgram(l)
	}
	if minta != "" && minta != kini {
		v := cari(minta)
		switch {
		case len(l) == 0:
			return nil, galat(400, "plugin %s tidak punya pilihan versi", m.Nama)
		case v == nil:
			ada := make([]string, 0, len(l))
			for _, y := range l {
				ada = append(ada, y.Nama)
			}
			return nil, galat(400, "plugin %s tidak punya versi %s. Yang tersedia: %s", m.Nama, potong(minta, 20), strings.Join(ada, ", "))
		case x != nil:
			sebut := m.Nama + " sudah terpasang"
			if kini != "" {
				sebut += " dengan versi " + kini
			}
			return nil, galat(409, "%s, dan versinya tidak bisa diganti karena data yang sudah ada belum tentu terbaca versi lain. Untuk pindah ke versi %s: %s dengan versi itu", sebut, minta, caraPindahVersi)
		}
		return v, nil
	}
	bawaan := func() *VersiWadah {
		if len(l) > 0 {
			return &l[0]
		}
		return nil
	}
	if x == nil {
		return bawaan(), nil
	}
	if v := cari(kini); v != nil || len(l) == 0 && x.VersiProgram == "" {
		return v, nil
	}
	if !x.berdata() { // tidak ada data yang bisa rusak, jadi ikut yang disarankan katalog
		return bawaan(), nil
	}
	sebut := "versi yang terpasang"
	if kini != "" {
		sebut = "versi " + kini + " yang terpasang"
	}
	return nil, galat(409, "%s sudah tidak ada di katalog, jadi %s tidak diperbarui dan tetap berjalan seperti sekarang. Untuk pindah versi: %s dengan versi yang tersedia", sebut, m.Nama, caraPindahVersi)
}

// berfolder menjawab apakah plugin ini menyimpan data di folder yang letaknya bisa dipilih.
func (m *Manifes) berfolder() bool {
	return m.Jenis == "container" && m.Container != nil && len(m.Container.Volume) > 0
}

// cekLokasi: lokasi data hanya dipilih saat pemasangan pertama.
func cekLokasi(m *Manifes, x *PluginTerpasang, lokasi string) error {
	switch {
	case lokasi == "":
		return nil
	case !m.berfolder():
		return galat(400, "plugin %s tidak punya folder data yang letaknya bisa dipilih", m.Nama)
	case x != nil && x.Lokasi != lokasi:
		return galat(409, "%s sudah terpasang. Pakai Pindahkan data untuk mengganti lokasinya", m.Nama)
	}
	return nil
}

func (p *Panel) pasangPlugin(ctx context.Context, m *Manifes, minta, lokasi string, setelan map[string]string, lapor func(string)) (any, error) {
	kini := time.Now()
	x, _ := p.bacaPlugin(m.ID)
	// Diputuskan lagi di sini, saat plugin ini sudah dipegang, supaya dua pemasangan yang hampir bersamaan tidak saling mengganti versi.
	v, err := pilihVersi(m, x, minta)
	if err != nil {
		return nil, err
	}
	baru := x == nil
	if baru {
		x = &PluginTerpasang{Aktif: true, Dipasang: kini, Lokasi: lokasi}
	}
	if err := cekLokasi(m, x, lokasi); err != nil {
		return nil, err
	}
	x.Manifes, x.Setelan, x.Diperbarui, x.VersiProgram = *m, setelan, kini, ""
	if v != nil {
		x.Manifes.Container, x.VersiProgram = m.Container.resep(v), v.Nama
	}
	data := filepath.Join(p.folderPlugin, m.ID)
	_, err = os.Stat(data)
	adaLama := err == nil
	if err := os.MkdirAll(data, 0o770); err != nil {
		return nil, err
	}
	if baru && lokasi != "" {
		if err := p.buatFolderLokasi(isiPlugin, m.ID, lokasi); err != nil {
			return nil, err
		}
	}
	switch m.Jenis {
	case "alat":
		versi, err := p.bunBawaan(ctx)
		if err == nil {
			err = p.pasangBun(ctx, versi, lapor)
		}
		if err != nil {
			return nil, err
		}
		lapor("Mengambil skrip " + m.Nama)
		b, err := p.ambilSkrip(ctx, m)
		if err != nil {
			return nil, err
		}
		f := filepath.Join(p.folderSkrip, m.ID, "index.js")
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			return nil, err
		}
		// Skripnya dibaca pengguna aplikasi, bukan root.
		if err := errorPertama(tulisUtuh(f, b), os.Chmod(f, 0o644)); err != nil {
			return nil, err
		}
	case "layar":
		lapor("Mengambil halaman " + m.Nama)
		if err := p.pasangWeb(ctx, m); err != nil {
			return nil, err
		}
		if err := p.simpanPlugin(x); err != nil { // tercatat dulu, supaya halamannya sudah bisa dibuka saat browser menyala
			return nil, err
		}
		if x.Aktif {
			if err := p.nyalakanLayar(ctx, x, lapor); err != nil {
				x.Aktif = false
				_ = p.simpanPlugin(x)
				return nil, fmt.Errorf("%s terpasang, tetapi layarnya belum bisa dinyalakan. Coba aktifkan lagi dari halaman Plugin: %w", m.Nama, err)
			}
		}
	case "container":
		dbBaru := false
		buang := func() {
			if !baru {
				return
			}
			c, selesai := context.WithTimeout(context.Background(), 30*time.Second)
			defer selesai()
			_ = p.matikanWadah(c, m.ID)
			if db, _, err := p.basis(serverUtama); err == nil && dbBaru {
				_ = db.Hapus(c, x.DB)
			}
			_ = os.Remove(p.berkasPlugin(m.ID))
			if !adaLama { // data dari pemasangan sebelumnya bukan milik pemasangan yang gagal ini
				_ = os.RemoveAll(data)
			}
			if lokasi != "" {
				_ = os.RemoveAll(p.folderData(m.ID, lokasi))
			}
		}
		if m.Container.Port > 0 && x.Port == 0 {
			p.kunciPort.Lock()
			port, err := p.cariPort(ctx, portPlugin)
			if x.Port = port; err == nil {
				err = p.simpanPlugin(x) // tercatat sebelum kunci dilepas, supaya port ini tidak diberikan ke yang lain
			}
			p.kunciPort.Unlock()
			if err != nil {
				buang()
				return nil, err
			}
		}
		if x.Sandi == "" {
			x.Sandi = sandiAcak(24)
		}
		if m.Database && x.DB == "" {
			lapor("Membuat database")
			if err := p.databasePlugin(ctx, x); err != nil {
				buang()
				return nil, err
			}
			dbBaru = true
		}
		if err := p.simpanPlugin(x); err != nil {
			buang()
			return nil, err
		}
		if x.Aktif {
			if err := p.nyalakanWadah(ctx, x, lapor); err != nil {
				buang()
				return nil, err
			}
		}
	}
	if err := p.simpanPlugin(x); err != nil {
		return nil, err
	}
	hasil := map[string]any{"pesan": "Plugin " + m.Nama + " terpasang", "id": m.ID, "port": x.Port}
	if x.VersiProgram != "" {
		hasil["pesan"], hasil["versi_program"] = "Plugin "+m.Nama+" "+x.VersiProgram+" terpasang", x.VersiProgram
	}
	return hasil, nil
}

func (p *Panel) hapusPlugin(ctx context.Context, x *PluginTerpasang, hapusData bool, lapor func(string)) (any, error) {
	m, pesan := &x.Manifes, "Plugin "+x.Manifes.Nama+" dihapus"
	if x.Lokasi != "" && hapusData {
		if err := p.lokasiSiap(x.Lokasi); err != nil {
			return nil, fmt.Errorf("datanya belum bisa dihapus: %w", err)
		}
	}
	if err := p.matikanHalaman(ctx, m, lapor); err != nil {
		return nil, err
	}
	if m.Jenis == "layar" {
		if x.Aktif {
			lapor("Mematikan layar")
			if err := p.matikanLayar(ctx); err != nil {
				return nil, err
			}
		}
		_ = os.Remove(filepath.Join(p.folder, berkasDesktop))
		// Browsernya hanya dipakai plugin ini, jadi ikut dibuang supaya penyimpanannya lega.
		if err := p.copotBagian(ctx, "desktop", lapor); err != nil {
			pesan += ", tetapi paket browsernya belum tercopot: " + err.Error()
		}
	}
	if m.Jenis == "container" && p.modulAktif("container") {
		if err := p.lepasTujuan(ctx, "container", awalanPlugin+m.ID); err != nil {
			return nil, err
		}
		lapor("Menghapus container")
		if err := p.matikanWadah(ctx, m.ID); err != nil {
			return nil, err
		}
		_ = p.wadah.HapusImage(ctx, imageLengkap(m.Container.Image)) // gagal kalau masih dipakai container lain, dan itu tidak apa-apa
	}
	if x.DB != "" && hapusData {
		lapor("Mencadangkan lalu menghapus database " + x.DB)
		db, err := p.adaDB(ctx, serverUtama, x.DB)
		if g := (*Galat)(nil); errors.As(err, &g) && g.Status == 404 {
			db = nil
		} else if err != nil {
			return nil, err
		}
		if db != nil {
			if _, err := p.cadangkanDB(ctx, serverUtama, x.DB, "sebelum-hapus"); err != nil {
				return nil, fmt.Errorf("database %s tidak dihapus karena gagal dicadangkan: %w", x.DB, err)
			}
			if err := db.Hapus(ctx, x.DB); err != nil {
				return nil, err
			}
		}
	} else if x.DB != "" {
		pesan += ". Database " + x.DB + " dibiarkan, bisa dihapus di halaman Database"
	}
	if hapusData {
		if f := halamanBuang[m.Halaman]; f != nil {
			if err := f(p); err != nil {
				return nil, err
			}
		}
		if err := os.RemoveAll(filepath.Join(p.folderPlugin, m.ID)); err != nil {
			return nil, err
		}
		if x.Lokasi != "" {
			if err := os.RemoveAll(p.folderData(m.ID, x.Lokasi)); err != nil {
				return nil, err
			}
		}
	} else if x.Lokasi != "" {
		pesan += ". Datanya masih ada di " + jalurData(m.ID, x.Lokasi)
	} else if l, _ := os.ReadDir(filepath.Join(p.folderPlugin, m.ID)); len(l) > 0 {
		pesan += ". Datanya masih ada di " + FolderPlugin + "/" + m.ID
	} else {
		_ = os.Remove(filepath.Join(p.folderPlugin, m.ID))
	}
	_ = os.RemoveAll(filepath.Join(p.folderSkrip, m.ID))
	_ = os.Remove(p.berkasMasukan(m.ID))
	return map[string]any{"pesan": pesan}, os.Remove(p.berkasPlugin(m.ID))
}

// ---- plugin alat ----

// pelakuPlugin mengenali token sementara yang dipegang skrip plugin selama ia berjalan.
func (p *Panel) pelakuPlugin(token, ip string) *Pelaku {
	k := &p.plugin
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.token) == 0 {
		return nil
	}
	o := k.token[hashKunci(token)]
	// Skripnya berjalan di STB ini, jadi token yang datang dari tempat lain pasti bocoran.
	if a, err := netip.ParseAddr(ip); o == nil || err != nil || !a.Unmap().IsLoopback() {
		return nil
	}
	salin := *o
	salin.IP = ip
	return &salin
}

// barisAkhir memberi baris terakhir yang berisi, yaitu pesan hasil dari skrip.
func barisAkhir(s string) string {
	l := strings.Split(strings.TrimSpace(s), "\n")
	return potong(strings.TrimSpace(l[len(l)-1]), 300)
}

// jalankanPlugin menjalankan skrip plugin sekali sampai selesai, lalu mencatat hasilnya.
// Selama berjalan, skrip memegang token yang hanya berlaku untuk operasi di manifesnya.
func (p *Panel) jalankanPlugin(ctx context.Context, id, pemicu, tombol string, data any, lapor func(string)) (string, error) {
	lepas, err := p.pesanPlugin(id)
	if err != nil {
		return "", err
	}
	defer lepas()
	x, err := p.bacaPlugin(id)
	if err != nil {
		return "", err
	}
	m := &x.Manifes
	if m.Jenis != "alat" || !x.Aktif {
		return "", galat(409, "plugin %s sedang dimatikan", m.Nama)
	}
	bun := p.bunTerpasang()
	if len(bun) == 0 {
		return "", galat(409, "Bun belum terpasang. Pasang lagi plugin %s", m.Nama)
	}
	token, k := awalanToken+kunciAcak(), &p.plugin
	k.mu.Lock()
	if k.token == nil {
		k.token = map[string]*Pelaku{}
	}
	k.token[hashKunci(token)] = &Pelaku{Lewat: "plugin", Nama: "plugin " + m.ID, Izin: IzinKelola, boleh: append([]string{}, m.Operasi...)}
	k.mu.Unlock()
	defer func() {
		k.mu.Lock()
		delete(k.token, hashKunci(token))
		k.mu.Unlock()
	}()
	masukan, err := json.Marshal(map[string]any{"pemicu": pemicu, "tombol": tombol, "setelan": x.Setelan, "data": data, "host": p.host, "ip": p.sistem.IPRumah(), "folder": FolderPlugin + "/" + m.ID,
		"panel": map[string]any{"alamat": fmt.Sprintf("http://127.0.0.1:%d/api/v1", p.port), "token": token, "versi": Versi}})
	if err != nil {
		return "", err
	}
	// Baris pertama untuk peluncur, sisanya diteruskan ke skrip lewat masukan standar.
	if err := tulisUtuh(p.berkasMasukan(id), append([]byte(bun[0].Versi+"\n"), masukan...)); err != nil {
		return "", err
	}
	defer os.Remove(p.berkasMasukan(id))
	batas := time.Duration(m.BatasMenit) * time.Minute
	if batas == 0 {
		batas = 10 * time.Minute
	}
	ctx, batal := context.WithTimeout(ctx, batas)
	defer batal()

	berhenti, usai := make(chan struct{}), make(chan struct{})
	go func() { // kemajuan dibaca dari catatan skrip, tanpa sambungan yang terus terbuka
		defer close(usai)
		t, sudah := time.NewTicker(700*time.Millisecond), 0
		defer t.Stop()
		for jalan := true; jalan; {
			select {
			case <-t.C:
			case <-berhenti:
				jalan = false
			}
			if lapor == nil {
				continue
			}
			s := p.mesinPlugin.Catatan(id)
			baris := strings.Split(s, "\n")
			if jalan || !strings.HasSuffix(s, "\n") {
				baris = baris[:len(baris)-1] // baris terakhir mungkin belum selesai ditulis
			}
			if len(baris) < sudah {
				sudah = 0
			}
			for _, b := range baris[sudah:] {
				if b = strings.TrimSpace(b); b != "" {
					lapor(potong(b, 200))
				}
			}
			sudah = len(baris)
		}
	}()
	err = p.mesinPlugin.Jalankan(ctx, id)
	close(berhenti)
	<-usai
	pesan := barisAkhir(p.mesinPlugin.Catatan(id))
	if errors.Is(err, errPlugin) {
		if pesan == "" {
			pesan = "skripnya berhenti tanpa memberi alasan"
		}
		err = galat(502, "%s", pesan)
	}
	x.Terakhir = &HasilPlugin{Waktu: time.Now(), Pemicu: pemicu, Berhasil: err == nil, Pesan: pesan}
	if tombol != "" {
		x.Terakhir.Pemicu = "tombol " + tombol
	}
	if err != nil {
		x.Terakhir.Pesan = potong(err.Error(), 300)
	}
	if e := p.simpanPlugin(x); err == nil {
		err = e
	}
	return pesan, err
}

// luncurkanPlugin dipanggil azzura-plugin@.service di dalam kotak pasir, sebagai pengguna aplikasi.
func luncurkanPlugin(id string) error {
	b, err := os.ReadFile(filepath.Join(os.Getenv("CREDENTIALS_DIRECTORY"), "masukan"))
	if err != nil {
		return fmt.Errorf("masukan plugin tidak terbaca, perintah ini hanya untuk dipakai systemd: %w", err)
	}
	versi, isi, _ := strings.Cut(string(b), "\n")
	if !polaIDPlugin.MatchString(id) || !polaVersiBun.MatchString(versi) {
		return errors.New("masukan plugin tidak sah")
	}
	folder := FolderPlugin + "/" + id
	if err := os.Chdir(folder); err != nil {
		return err
	}
	c := exec.Command(FolderBun+"/"+versi+"/bun", "run", FolderSkrip+"/"+id+"/index.js")
	c.Stdin, c.Stdout, c.Stderr = strings.NewReader(isi), os.Stdout, os.Stderr
	c.Env = []string{"PATH=" + FolderBun + "/" + versi + ":/usr/local/bin:/usr/bin:/bin", "HOME=" + folder, "LANG=C.UTF-8", "NO_COLOR=1", "DO_NOT_TRACK=1",
		"TMPDIR=/tmp", "BUN_RUNTIME_TRANSPILER_CACHE_PATH=0", "AZZURA_PLUGIN=" + id}
	if tz := os.Getenv("TZ"); tz != "" {
		c.Env = append(c.Env, "TZ="+tz)
	}
	err = c.Run()
	if e := (*exec.ExitError)(nil); errors.As(err, &e) {
		os.Exit(max(e.ExitCode(), 1))
	}
	return err
}

// ---- pemicu ----

// pelanggan memberi plugin alat aktif yang meminta dijalankan pada satu pemicu.
func (p *Panel) pelanggan(pemicu string) []*PluginTerpasang {
	return slices.DeleteFunc(p.pluginTerpasang(), func(x *PluginTerpasang) bool {
		return !x.Aktif || x.Manifes.Jenis != "alat" || !slices.Contains(x.Manifes.Pemicu, pemicu)
	})
}

// picu menjalankan pelanggan satu pemicu bergantian, supaya RAM yang dipakai tetap kecil.
func (p *Panel) picu(ctx context.Context, pemicu string, data any) {
	for _, x := range p.pelanggan(pemicu) {
		if ctx.Err() != nil {
			return
		}
		if _, err := p.jalankanPlugin(ctx, x.Manifes.ID, pemicu, "", data, nil); err != nil {
			if g := (*Galat)(nil); errors.As(err, &g) && g.Status == 409 {
				continue // sedang dikerjakan hal lain
			}
			p.riwayat.Tambah(Catatan{Pelaku: "plugin " + x.Manifes.ID, Lewat: "otomatis", Aksi: "Plugin " + x.Manifes.Nama, Isian: "pemicu: " + pemicu, Hasil: "gagal", Alasan: potong(err.Error(), 300)})
		}
	}
}

// jedaMasalah adalah jarak antara dua pemeriksaan untuk pemicu "masalah".
var jedaMasalah = 5 * time.Minute

// pemicuBerkala dipanggil semenit sekali. Kalau tidak ada plugin yang berlangganan, ia tidak mengerjakan apa-apa.
func (p *Panel) pemicuBerkala(ctx context.Context, kini time.Time) {
	k := &p.plugin
	if !k.giliran.TryLock() {
		return
	}
	defer k.giliran.Unlock()
	butuh := map[string]bool{}
	for _, x := range p.pluginTerpasang() {
		if x.Aktif && x.Manifes.Jenis == "alat" {
			for _, s := range x.Manifes.Pemicu {
				butuh[s] = true
			}
		}
	}
	if len(butuh) == 0 {
		return
	}
	jam, hari := kini.Format("2006-01-02T15"), kini.Format("2006-01-02")
	k.mu.Lock()
	if k.jam == "" { // baru menyala: jangan langsung menjalankan apa-apa
		k.jam, k.hari = jam, hari
		if kini.Hour() < 7 {
			k.hari = kini.AddDate(0, 0, -1).Format("2006-01-02")
		}
	}
	tiapJam, harian := jam != k.jam, hari != k.hari && kini.Hour() >= 7 && kini.Year() >= 2026
	cek := butuh["masalah"] && kini.Sub(k.periksa) >= jedaMasalah
	if cek && k.periksa.IsZero() { // panel baru menyala: lanjutkan dari yang terakhir dikabarkan
		if b, err := os.ReadFile(p.berkasMasalah()); err == nil {
			_ = json.Unmarshal(b, &k.masalah)
		}
	}
	if k.jam = jam; harian {
		k.hari = hari
	}
	if cek {
		k.periksa = kini
	}
	lalu := k.masalah
	k.mu.Unlock()

	if cek {
		l := p.periksaServer(ctx)
		judul := []string{}
		for _, x := range l {
			judul = append(judul, x.Judul)
		}
		sort.Strings(judul)
		k.mu.Lock()
		k.masalah = judul
		k.mu.Unlock()
		if !slices.Equal(judul, lalu) {
			if b, err := json.Marshal(judul); err == nil {
				_ = tulisUtuh(p.berkasMasalah(), b)
			}
			baru := slices.DeleteFunc(slices.Clone(judul), func(s string) bool { return slices.Contains(lalu, s) })
			selesai := slices.DeleteFunc(slices.Clone(lalu), func(s string) bool { return slices.Contains(judul, s) })
			p.picu(ctx, "masalah", map[string]any{"masalah": l, "baru": baru, "selesai": selesai})
		}
	}
	if tiapJam && butuh["jam"] {
		p.picu(ctx, "jam", nil)
	}
	if harian && butuh["harian"] {
		p.picu(ctx, "harian", nil)
	}
}

// periksaPlugin melaporkan plugin yang terakhir kali gagal saat dijalankan sendiri oleh panel.
func (p *Panel) periksaPlugin(tambah func(tingkat, bagian, saran, judul string, a ...any)) {
	for _, x := range p.pluginTerpasang() {
		if t := x.Terakhir; x.Aktif && t != nil && !t.Berhasil && !strings.HasPrefix(t.Pemicu, "tombol") {
			tambah("awas", "plugin", "Buka halaman Plugin, lalu periksa setelan dan catatannya.", "Plugin %s gagal: %s", x.Manifes.Nama, potong(t.Pesan, 120))
		}
	}
}

// ---- operasi ----

func (p *Panel) ringkasPlugin(m *Manifes, x *PluginTerpasang, wadah map[string]Container) map[string]any {
	out := map[string]any{"berdata": m.berfolder(), "id": m.ID, "nama": m.Nama, "versi": m.Versi, "ket": m.Ket, "kelompok": m.Kelompok, "jenis": m.Jenis, "ukuran_mb": m.Ukuran, "ram_mb": m.RAM, "situs": m.Situs,
		"setelan": m.Setelan, "tombol": m.Tombol, "pemicu": m.Pemicu, "terpasang": x != nil}
	butuh := []string{}
	if m.Jenis == "container" && !p.modulAktif("container") {
		butuh = append(butuh, "container")
	}
	if m.Database && !p.modulAktif("database") {
		butuh = append(butuh, "database")
	}
	if b := halamanPlugin[m.Halaman]; b != "" && !p.modulAktif(b) && !slices.Contains(butuh, b) {
		butuh = append(butuh, b)
	}
	if m.Halaman != "" {
		out["halaman"] = m.Halaman
	}
	if out["butuh"] = butuh; m.butuhPanel() {
		out["butuh_panel"] = m.Panel
	}
	// Versi plugin yang lebih baru sudah ada di katalog, tetapi baru bisa dipakai setelah panelnya diperbarui.
	p.plugin.kunciKatalog.Lock()
	if v, ada := p.plugin.menyusul[m.ID]; ada {
		out["menyusul"] = map[string]string{"versi": v[0], "panel": v[1]}
	}
	p.plugin.kunciKatalog.Unlock()
	if m.Container != nil {
		out["image"], out["buka"] = m.Container.Image, m.Container.Buka
	}
	if l := m.pilihanVersi(); len(l) > 0 {
		pilihan := make([]VersiWadah, len(l))
		for i, v := range l {
			pilihan[i] = VersiWadah{Nama: v.Nama, Image: v.Image, Ket: v.Ket}
		}
		out["pilihan_versi"] = pilihan
	}
	if x == nil {
		return out
	}
	// Yang berlaku adalah manifes saat dipasang. Versi di katalog hanya dipakai untuk menawarkan pembaruan.
	t := &x.Manifes
	out["versi_terpasang"], out["ada_pembaruan"] = t.Versi, bandingVersi(m.Versi, t.Versi) > 0 && !m.butuhPanel()
	if t.Container != nil {
		out["image"], out["masuk"] = t.Container.Image, t.Container.Masuk
		if n := x.versiProgram(m.pilihanVersi()); n != "" {
			out["versi_program"] = n
		}
		// Versi program yang sudah dicabut dari katalog tidak mendapat pembaruan lagi, dan pemiliknya perlu tahu.
		if _, err := pilihVersi(m, x, ""); err != nil {
			out["ada_pembaruan"], out["versi_usang"] = false, true
		}
	}
	out["setelan"], out["tombol"], out["pemicu"] = t.Setelan, t.Tombol, t.Pemicu
	out["lokasi"], out["berdata"], out["replikasi"] = x.Lokasi, t.berfolder(), t.Replikasi
	out["aktif"], out["port"], out["dipasang"], out["terakhir"] = x.Aktif, x.Port, x.Dipasang, x.Terakhir
	if t.Jenis == "layar" { // paket browsernya bisa dicopot selama plugin ini dimatikan, lihat modul_copot
		out["mesin_terpasang"], _ = p.mesinPlugin.Modul(cariModul("desktop"))
	}
	keadaan := map[bool]string{true: "siap", false: "mati"}[x.Aktif]
	if c, ada := wadah[awalanPlugin+t.ID]; t.Jenis == "container" && x.Aktif {
		if keadaan = "hilang"; ada {
			keadaan, out["memori"] = c.Keadaan, c.Memori
		}
	}
	out["keadaan"] = keadaan
	return out
}

// rinciPlugin menambahkan nilai setelan dan keterangan pakai. Yang rahasia hanya ikut kalau diminta.
func (p *Panel) rinciPlugin(x *PluginTerpasang, terbuka bool) map[string]any {
	nilai, terisi, n := map[string]string{}, []string{}, p.nilaiPola(x)
	for i := range x.Manifes.Setelan {
		s := &x.Manifes.Setelan[i]
		if !s.rahasia() {
			nilai[s.Nama] = x.Setelan[s.Nama]
			continue
		}
		if x.Setelan[s.Nama] != "" {
			terisi = append(terisi, s.Nama)
			if !terbuka {
				n["setelan."+s.Nama] = samaran
			}
		}
	}
	if !terbuka {
		for _, k := range []string{"sandi", "db_sandi"} {
			if n[k] != "" {
				n[k] = samaran
			}
		}
	}
	info := []InfoPlugin{}
	for _, i := range x.Manifes.Info {
		isi, _ := isiPola(i.Isi, n)
		info = append(info, InfoPlugin{i.Judul, isi})
	}
	return map[string]any{"nilai": nilai, "terisi": terisi, "info": info, "db": x.DB}
}

func (p *Panel) opsPlugin() []*Operasi {
	id := Param{Nama: "id", Jenis: "string", Ket: "ID plugin dari plugin_daftar", Wajib: true, Pola: polaIDPlugin, PolaKet: "pakai ID dari plugin_daftar"}
	setelan := Param{Nama: "setelan", Jenis: "peta", Ket: "Isian plugin menurut daftar setelan di plugin_daftar. Yang tidak disebut tidak diubah; isian rahasia yang dikosongkan juga tidak diubah", Pola: polaNamaSetelan, PolaKet: "pakai nama setelan dari plugin_daftar", Rahasia: true}
	versi := Param{Nama: "versi_program", Jenis: "string", Ket: "Versi program yang dipasang: salah satu nama di pilihan_versi plugin itu, misalnya 17. Kosong berarti yang pertama, yaitu yang disarankan. Hanya untuk pemasangan pertama, karena plugin yang sudah terpasang tetap di versinya", Pola: polaNamaVersi, PolaKet: "pakai nama dari pilihan_versi di plugin_daftar"}
	lokasi := paramLokasi("Tempat menyimpan data plugin container: nama lokasi dari penyimpanan_daftar. Kosong berarti di STB. Hanya untuk pemasangan pertama; sesudahnya pakai plugin_pindah")
	syarat := func(m *Manifes) error {
		if m.butuhPanel() {
			return galat(409, "plugin %s butuh AzzuraPanel %s atau lebih baru. Perbarui panel dulu", m.Nama, m.Panel)
		}
		if m.Jenis == "container" {
			if err := p.butuhModul("container"); err != nil {
				return err
			}
		}
		if m.Database {
			return p.butuhModul("database")
		}
		if m.Jenis == "halaman" {
			return p.butuhModul(halamanPlugin[m.Halaman])
		}
		return nil
	}
	return []*Operasi{
		{ID: "plugin_daftar", Judul: "Daftar plugin", Metode: "GET", Jalur: "/plugin", Izin: IzinBaca,
			Param: []Param{{Nama: "segarkan", Jenis: "boolean", Ket: "true: ambil lagi katalog dari GitHub sekarang juga", Bawaan: false}},
			Ket: "Plugin yang terpasang dan yang bisa dipasang, beserta pemakaian RAM dan penyimpanannya. Plugin yang tidak aktif tidak menjalankan proses apa pun. " +
				"pilihan_versi berisi versi program yang bisa dipilih saat memasang, yang disarankan di depan; versi_program adalah yang terpasang.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				katalog, sumber, peringatan := p.katalog(ctx, a.B("segarkan"))
				pasang, wadah, perlu := map[string]*PluginTerpasang{}, map[string]Container{}, false
				terpasang := p.pluginTerpasang()
				for _, x := range terpasang {
					pasang[x.Manifes.ID], perlu = x, perlu || x.Manifes.Jenis == "container" && x.Aktif
				}
				if perlu {
					if l, err := p.wadahAda(ctx); err == nil {
						for _, c := range l {
							wadah[c.Nama] = c
						}
					}
				}
				out, ada := []map[string]any{}, map[string]bool{}
				for i := range katalog {
					m := &katalog[i]
					ada[m.ID] = true
					out = append(out, p.ringkasPlugin(m, pasang[m.ID], wadah))
				}
				for _, x := range terpasang { // sudah tidak ada di katalog, tetapi masih bisa dipakai
					if !ada[x.Manifes.ID] {
						out = append(out, p.ringkasPlugin(&x.Manifes, x, wadah))
					}
				}
				return map[string]any{"plugin": out, "sumber": sumber, "peringatan": peringatan, "kelompok": kelompokPlugin}, nil
			}},
		{ID: "plugin_lihat", Judul: "Rincian plugin", Metode: "GET", Jalur: "/plugin/{id}", Izin: IzinBaca, Param: []Param{id},
			Ket: "Setelan satu plugin yang terpasang dan keterangan cara memakainya. Sandi dan isian rahasia disembunyikan.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				x, err := p.bacaPlugin(a.S("id"))
				if err != nil {
					return nil, err
				}
				return p.rinciPlugin(x, false), nil
			}},
		{ID: "plugin_rahasia", Judul: "Lihat sandi plugin", Metode: "GET", Jalur: "/plugin/{id}/rahasia", Izin: IzinKelola, Param: []Param{id},
			Ket: "Keterangan cara memakai plugin dengan sandi yang dibuat panel ditampilkan apa adanya, misalnya alamat sambungan ke databasenya.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				x, err := p.bacaPlugin(a.S("id"))
				if err != nil {
					return nil, err
				}
				return map[string]any{"info": p.rinciPlugin(x, true)["info"]}, nil
			}},
		{ID: "plugin_masuk", Judul: "Masuk ke halaman plugin", Metode: "POST", Jalur: "/plugin/{id}/masuk", Izin: IzinKelola, Senyap: true, Param: []Param{id},
			Ket: "Izin masuk ke halaman web milik plugin yang memakai login panel. Berlaku satu menit dan hanya sekali pakai. Jalurnya dibuka di port plugin itu, atau di https://host kalau port-nya sudah punya alamat publik.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				x, err := p.bacaPlugin(a.S("id"))
				if err != nil {
					return nil, err
				}
				if c := x.Manifes.Container; c == nil || !c.Masuk || !x.Aktif || x.Sandi == "" {
					return nil, errors.New("plugin ini tidak aktif atau halamannya tidak memakai login panel")
				}
				return map[string]any{"port": x.Port, "jalur": "/masuk?izin=" + izinMasuk(x.Sandi, time.Now()), "host": p.simpan.Lihat().hostPort(x.Port)}, nil
			}},
		{ID: "plugin_pasang", Judul: "Pasang atau perbarui plugin", Metode: "POST", Jalur: "/plugin/{id}", Izin: IzinKelola, Param: []Param{id, versi, setelan, lokasi},
			Ket: "Memasang plugin dari katalog lalu mengaktifkannya, atau memperbaruinya ke versi katalog kalau sudah terpasang. Berjalan sebagai tugas. " +
				"Pembaruan hanya mengganti image untuk versi program yang sama. Versi program plugin yang sudah terpasang tidak bisa diganti: cadangkan datanya, hapus plugin itu beserta datanya, lalu pasang lagi dengan versi_program yang diinginkan.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				m, err := p.cariKatalog(ctx, a.S("id"))
				if err != nil {
					return nil, err
				}
				if err := syarat(m); err != nil {
					return nil, err
				}
				var lama map[string]string
				x, err := p.bacaPlugin(m.ID)
				if err == nil {
					lama = x.Setelan
				}
				if _, err := pilihVersi(m, x, a.S("versi_program")); err != nil {
					return nil, err
				}
				if err := errorPertama(cekLokasi(m, x, a.S("lokasi")), p.lokasiSiap(a.S("lokasi"))); err != nil {
					return nil, err
				}
				nilai, err := rapikanSetelan(m, a.P("setelan"), lama)
				if err != nil {
					return nil, err
				}
				return p.tugasPlugin("Memasang plugin "+m.Nama, m.ID, func(ctx context.Context, lapor func(string)) (any, error) {
					return p.pasangPlugin(ctx, m, a.S("versi_program"), a.S("lokasi"), nilai, lapor)
				})
			}},
		{ID: "plugin_aktif", Judul: "Aktifkan atau matikan plugin", Metode: "PUT", Jalur: "/plugin/{id}/aktif", Izin: IzinKelola,
			Param: []Param{id, {Nama: "aktif", Jenis: "boolean", Ket: "true untuk mengaktifkan, false untuk mematikan", Wajib: true}},
			Ket:   "Plugin yang dimatikan tidak menjalankan apa pun: container-nya dibuang, skripnya tidak dipanggil, dan layar HDMI kembali ke tulisan login. Data dan setelannya tetap ada. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				x, err := p.bacaPlugin(a.S("id"))
				if err != nil {
					return nil, err
				}
				aktif, m := a.B("aktif"), &x.Manifes
				if aktif {
					if err := syarat(m); err != nil {
						return nil, err
					}
				}
				kata := map[bool]string{true: "Mengaktifkan", false: "Mematikan"}[aktif]
				return p.tugasPlugin(kata+" plugin "+m.Nama, m.ID, func(ctx context.Context, lapor func(string)) (any, error) {
					x, err := p.bacaPlugin(m.ID)
					if err != nil {
						return nil, err
					}
					if !aktif {
						if err = p.matikanHalaman(ctx, m, lapor); err != nil {
							return nil, err
						}
					}
					if m.Jenis == "layar" && aktif {
						x.Aktif = true
						if err = p.simpanPlugin(x); err == nil {
							if err = p.nyalakanLayar(ctx, x, lapor); err != nil {
								x.Aktif = false
								_ = p.simpanPlugin(x)
							}
						}
					} else if m.Jenis == "layar" {
						lapor("Mematikan layar")
						err = p.matikanLayar(ctx)
					} else if m.Jenis == "container" && aktif {
						err = p.nyalakanWadah(ctx, x, lapor)
					} else if m.Jenis == "container" && p.modulAktif("container") {
						lapor("Menghentikan container")
						err = p.matikanWadah(ctx, m.ID)
					}
					if err != nil {
						return nil, err
					}
					x.Aktif = aktif
					return beres("Plugin %s %s", m.Nama, map[bool]string{true: "aktif", false: "dimatikan"}[aktif]), p.simpanPlugin(x)
				})
			}},
		{ID: "plugin_setel", Judul: "Ubah setelan plugin", Metode: "PUT", Jalur: "/plugin/{id}/setelan", Izin: IzinKelola, Param: []Param{id, setelan},
			Ket: "Menyimpan setelan plugin. Plugin container yang sedang aktif dibuat ulang supaya memakai setelan baru; datanya tidak hilang. Plugin layar yang aktif langsung menampilkan halaman barunya. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				x, err := p.bacaPlugin(a.S("id"))
				if err != nil {
					return nil, err
				}
				m := &x.Manifes
				nilai, err := rapikanSetelan(m, a.P("setelan"), x.Setelan)
				if err != nil {
					return nil, err
				}
				return p.tugasPlugin("Menyimpan setelan "+m.Nama, m.ID, func(ctx context.Context, lapor func(string)) (any, error) {
					x, err := p.bacaPlugin(m.ID)
					if err != nil {
						return nil, err
					}
					x.Setelan = nilai
					if err := p.simpanPlugin(x); err != nil {
						return nil, err
					}
					if m.Jenis == "container" && x.Aktif {
						if err := p.nyalakanWadah(ctx, x, lapor); err != nil {
							return nil, err
						}
					}
					if m.Jenis == "layar" && x.Aktif {
						if err := p.nyalakanLayar(ctx, x, lapor); err != nil {
							return nil, err
						}
					}
					return beres("Setelan %s disimpan", m.Nama), nil
				})
			}},
		{ID: "plugin_pindah", Judul: "Pindahkan data plugin", Metode: "POST", Jalur: "/plugin/{id}/pindah", Izin: IzinPenuh,
			Param: []Param{id, paramLokasi("Nama lokasi tujuan dari penyimpanan_daftar. Kosong berarti kembali ke penyimpanan STB"),
				{Nama: "hapus_lama", Jenis: "boolean", Ket: "true: data lama dihapus setelah salinannya terbukti jalan. false: data lama disimpan dengan nama lain", Bawaan: false}},
			Ket: "Memindahkan data plugin container, misalnya PostgreSQL, ke disk USB, NAS, atau kembali ke STB. Plugin berhenti selama datanya disalin dan diperiksa. Kalau gagal, plugin menyala lagi dengan data lama. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				x, err := p.bacaPlugin(a.S("id"))
				if err != nil {
					return nil, err
				}
				ke := a.S("lokasi")
				if !x.Manifes.berfolder() {
					return nil, galat(409, "plugin %s tidak punya folder data yang bisa dipindah", x.Manifes.Nama)
				}
				if err := errorPertama(p.butuhModul("container"), p.lokasiSiap(x.Lokasi), p.lokasiSiap(ke)); err != nil {
					return nil, err
				}
				return p.tugasPlugin("Memindahkan data "+x.Manifes.Nama, x.Manifes.ID, func(ctx context.Context, lapor func(string)) (any, error) {
					return p.pindahPlugin(ctx, x.Manifes.ID, ke, a.B("hapus_lama"), lapor)
				})
			}},
		{ID: "plugin_jalankan", Judul: "Jalankan tombol plugin", Metode: "POST", Jalur: "/plugin/{id}/jalankan", Izin: IzinKelola,
			Param: []Param{id, {Nama: "tombol", Jenis: "string", Ket: "ID tombol dari daftar tombol plugin itu", Wajib: true, Pola: polaNamaSetelan, PolaKet: "pakai ID tombol dari plugin_daftar"}},
			Ket:   "Menjalankan skrip plugin sekali untuk satu tombolnya, misalnya mengirim cadangan sekarang atau mengirim pesan uji. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				x, err := p.bacaPlugin(a.S("id"))
				if err != nil {
					return nil, err
				}
				m := &x.Manifes
				i := slices.IndexFunc(m.Tombol, func(t TombolPlugin) bool { return t.ID == a.S("tombol") })
				if i < 0 {
					return nil, galat(404, "plugin %s tidak punya tombol %s", m.Nama, a.S("tombol"))
				}
				if !x.Aktif {
					return nil, galat(409, "plugin %s sedang dimatikan", m.Nama)
				}
				return p.tugas.Mulai(m.Nama+": "+m.Tombol[i].Judul, 125*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) {
					pesan, err := p.jalankanPlugin(ctx, m.ID, "", m.Tombol[i].ID, nil, lapor)
					if pesan == "" {
						pesan = "Selesai"
					}
					return map[string]any{"pesan": pesan, "log": p.mesinPlugin.Catatan(m.ID)}, err
				})
			}},
		{ID: "plugin_log", Judul: "Catatan plugin", Metode: "GET", Jalur: "/plugin/{id}/log", Izin: IzinBaca,
			Param: []Param{id, {Nama: "baris", Jenis: "integer", Ket: "Jumlah baris terakhir", Min: 1, Maks: 2000, Bawaan: 200}},
			Ket:   "Keluaran skrip plugin saat terakhir dijalankan, atau log container-nya.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				x, err := p.bacaPlugin(a.S("id"))
				if err != nil {
					return nil, err
				}
				if x.Manifes.Jenis == "alat" {
					l := strings.Split(strings.TrimRight(p.mesinPlugin.Catatan(x.Manifes.ID), "\n"), "\n")
					return map[string]any{"log": strings.Join(l[max(0, len(l)-a.I("baris")):], "\n")}, nil
				}
				if x.Manifes.Jenis != "container" || !x.Aktif || !p.modulAktif("container") {
					return map[string]any{"log": ""}, nil
				}
				s, err := p.wadah.Log(ctx, awalanPlugin+x.Manifes.ID, a.I("baris"))
				return map[string]any{"log": s}, err
			}},
		{ID: "plugin_hapus", Judul: "Hapus plugin", Metode: "DELETE", Jalur: "/plugin/{id}", Izin: IzinPenuh,
			Param: []Param{id, {Nama: "hapus_data", Jenis: "boolean", Ket: "true: folder data dan database plugin ikut dihapus selamanya (database dicadangkan dulu). false: datanya dibiarkan", Bawaan: false}},
			Ket:   "Menghapus plugin beserta container, skrip, dan alamat publiknya. Paket browser milik plugin layar ikut dicopot. Datanya hanya ikut dihapus kalau diminta. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				x, err := p.bacaPlugin(a.S("id"))
				if err != nil {
					return nil, err
				}
				return p.tugasPlugin("Menghapus plugin "+x.Manifes.Nama, x.Manifes.ID, func(ctx context.Context, lapor func(string)) (any, error) {
					return p.hapusPlugin(ctx, x, a.B("hapus_data"), lapor)
				})
			}},
	}
}
