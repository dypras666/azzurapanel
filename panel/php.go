package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Aplikasi PHP dilayani azzuraphp, program Go yang menjawab pengunjung dan mengatur PHP-FPM. Keduanya jalan di dalam layanan
// aplikasinya sendiri, jadi tidak ada yang jalan kalau tidak ada aplikasi PHP. azzuraphp dan PHP dipasang sekali untuk tiap
// seri, lalu dipakai bersama.
const (
	appPHP      = "php"
	FolderPHP   = "/opt/azzurapanel/php"
	phpBawaan   = "8.3"
	tanpaPHP    = "AZZURA_TANPA" // variabel untuk php.ini: ekstensi yang tidak dimuat, dipisah koma
	webPHP      = "public"
	pekerjaPHP  = 4 // bawaan, satu untuk tiap inti
	maksPekerja = 32
)

// ---- mesin PHP ----

// rilisPHP adalah satu seri PHP. Isinya satu program yang memuat php, php-fpm, semua ekstensi, dan pustakanya.
type rilisPHP struct {
	Versi    string              `json:"versi"`
	Alamat   string              `json:"alamat"`
	Cap      string              `json:"sha256"`
	Ukuran   int64               `json:"ukuran"`
	Ekstensi map[string][]string `json:"ekstensi"` // yang bisa tidak dimuat, beserta ekstensi lain yang dibutuhkannya
}

// phpTeruji sudah dicoba di STB: menurut prosesor, lalu serinya. Daftarnya dibuat alat/patok-php.mjs. Diganti saat uji.
var phpTeruji = sync.OnceValue(func() map[string]map[string]rilisPHP {
	m := map[string]map[string]rilisPHP{}
	if err := json.Unmarshal(daftarPHP, &m); err != nil {
		panic(err)
	}
	return m
})

// azzuraphpTeruji sudah dicoba di STB, dengan sidik jari dari halaman rilisnya. Diganti saat uji.
var azzuraphpTeruji = map[string]rilisProgram{
	"arm64": {"0.2.1", "https://github.com/dypras666/azzuraphp/releases/download/v0.2.1/azzuraphp-linux-arm64", "8ee18a011f7e7432f2f1c1611db13082cd79ec8864b030400fd067011bbe61fc", 3473568},
}

// alatPHP adalah program yang diunduh terpisah dari PHP-nya, beserta tempatnya di folder mesin.
type alatPHP struct {
	nama, tempat string
	rilisProgram
}

func daftarAlatPHP() []alatPHP {
	return []alatPHP{{"azzuraphp", "bin/azzuraphp", azzuraphpTeruji[runtime.GOARCH]}, {"Composer", "composer", composerTeruji}}
}

// sidik berganti kalau PHP, salah satu alatnya, atau php.ini-nya diganti, walau versi PHP-nya tetap, misalnya karena OpenSSL di
// dalamnya diperbarui.
func (r rilisPHP) sidik(alat ...alatPHP) string {
	h := sha256.New()
	for _, x := range alat {
		_, _ = io.WriteString(h, x.cap)
	}
	_, _ = io.WriteString(h, r.Cap+setelanPHP)
	return hex.EncodeToString(h.Sum(nil)[:6])
}

// seriPHP menyebut seri yang dibawa panel ini, dari yang terbaru.
func seriPHP() []string {
	l := []string{}
	for s := range phpTeruji()[runtime.GOARCH] {
		l = append(l, s)
	}
	slices.SortFunc(l, func(a, b string) int { return bandingVersi(b, a) })
	return l
}

// adaPHP menolak seri yang tidak dibawa panel ini.
func adaPHP(seri string) error {
	switch l := seriPHP(); {
	case len(l) == 0:
		return galat(409, "aplikasi PHP hanya bisa dijalankan di STB arm64, sedangkan prosesor ini %s", runtime.GOARCH)
	case !slices.Contains(l, seri):
		return galat(400, "PHP %s tidak ada. Yang bisa dipakai: %s", seri, strings.Join(l, ", "))
	}
	return nil
}

// tanpaEkstensi merapikan daftar ekstensi yang tidak dimuat. Yang masih dibutuhkan ekstensi lain keluar dari daftar, karena
// tetap harus dimuat.
func tanpaEkstensi(seri string, tanpa []string) ([]string, error) {
	semua := phpTeruji()[runtime.GOARCH][seri].Ekstensi
	if semua == nil {
		return tanpa, nil // seri yang tidak dibawa lagi oleh panel ini. Pilihan yang sudah tersimpan dibiarkan
	}
	for _, n := range tanpa {
		if _, ada := semua[n]; !ada {
			return nil, galat(400, "ekstensi %s tidak ada di PHP %s, atau selalu dimuat. Pilihannya: %s", n, seri, strings.Join(slices.Sorted(maps.Keys(semua)), ", "))
		}
	}
	tanpa = slices.Compact(slices.Sorted(slices.Values(tanpa)))
	for {
		sisa := slices.DeleteFunc(slices.Clone(tanpa), func(n string) bool {
			for x, butuh := range semua {
				if slices.Contains(butuh, n) && !slices.Contains(tanpa, x) {
					return true
				}
			}
			return false
		})
		if len(sisa) == len(tanpa) {
			return sisa, nil
		}
		tanpa = sisa
	}
}

// MesinPHP adalah satu seri PHP, yang sudah terpasang maupun yang bisa dipasang.
type MesinPHP struct {
	Seri      string   `json:"seri"`
	Versi     string   `json:"versi"`     // yang terpasang. Kosong: belum
	Tersedia  string   `json:"tersedia"`  // yang dibawa panel ini
	Azzuraphp string   `json:"azzuraphp"` // versi pelayannya yang terpasang
	Ukuran    int64    `json:"ukuran"`
	Dipakai   []string `json:"dipakai"` // nama aplikasi
	Usang     bool     `json:"usang"`   // panel ini membawa susunan yang lain

	Ekstensi map[string][]string `json:"ekstensi"` // yang bisa tidak dimuat, beserta ekstensi lain yang dibutuhkannya
}

// tandaPHP adalah isi versi.json di folder mesinnya.
type tandaPHP struct {
	Versi     string `json:"versi"`
	Azzuraphp string `json:"azzuraphp"`
	Sidik     string `json:"sidik"`
	Paket     string `json:"paket"` // sidik PHP-nya saja, tanpa azzuraphp dan Composer
	Ukuran    int64  `json:"ukuran"`
}

func (p *Panel) versiPHP(seri string) (t tandaPHP) {
	if b, err := os.ReadFile(filepath.Join(p.folderPHP, seri, "versi.json")); err == nil {
		_ = json.Unmarshal(b, &t)
	}
	return t
}

func (p *Panel) mesinPHP() []MesinPHP {
	pakai, out := map[string][]string{}, []MesinPHP{}
	for _, s := range p.semuaSpek() {
		if s.Jenis == appPHP {
			pakai[s.PHP] = append(pakai[s.PHP], s.Nama)
		}
	}
	semua, teruji, alat := seriPHP(), phpTeruji()[runtime.GOARCH], daftarAlatPHP()
	isi, _ := os.ReadDir(p.folderPHP)
	for _, x := range isi { // seri yang tidak dibawa lagi oleh panel ini tetap bisa dipakai dan dihapus
		if polaSeriPHP.MatchString(x.Name()) && !slices.Contains(semua, x.Name()) {
			semua = append(semua, x.Name())
		}
	}
	for _, s := range semua {
		t, r := p.versiPHP(s), teruji[s]
		out = append(out, MesinPHP{Seri: s, Versi: t.Versi, Tersedia: r.Versi, Azzuraphp: t.Azzuraphp, Ukuran: t.Ukuran, Dipakai: append([]string{}, pakai[s]...),
			Usang: t.Versi != "" && r.Versi != "" && t.Sidik != r.sidik(alat...), Ekstensi: r.Ekstensi})
	}
	return out
}

// pasangPHP mengunduh satu seri PHP kalau belum ada, atau kalau panel ini membawa susunan yang lain. Aplikasi yang sedang
// jalan tidak terganggu: yang lama baru diganti setelah yang baru lulus uji.
func (p *Panel) pasangPHP(ctx context.Context, seri string, lapor func(string)) error {
	p.kunciBun.Lock()
	defer p.kunciBun.Unlock()
	kini := p.versiPHP(seri)
	if err := adaPHP(seri); err != nil {
		if kini.Versi != "" {
			return nil // seri lama yang sudah terpasang tetap dipakai
		}
		return err
	}
	r, alat := phpTeruji()[runtime.GOARCH][seri], daftarAlatPHP()
	t := tandaPHP{Versi: r.Versi, Azzuraphp: azzuraphpTeruji[runtime.GOARCH].versi, Sidik: r.sidik(alat...), Paket: r.Cap}
	if kini.Sidik == t.Sidik {
		return nil
	}
	if err := os.MkdirAll(p.folderPHP, 0o755); err != nil {
		return err
	}
	sementara, err := os.MkdirTemp(p.folderPHP, ".unduh-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(sementara)
	akhir, baru := filepath.Join(p.folderPHP, seri), filepath.Join(sementara, "mesin")
	if err := os.MkdirAll(filepath.Join(baru, "bin"), 0o755); err != nil {
		return err
	}
	ambil := func(nama, dalam string, r rilisProgram, tujuan string) error {
		f, err := unduhProgram(ctx, sementara, nama, dalam, r, lapor)
		return errorPertama(err, os.Rename(f, filepath.Join(baru, tujuan)))
	}
	// Kalau yang berganti hanya azzuraphp atau Composer, PHP-nya tidak diunduh lagi.
	if kini.Paket != t.Paket || os.Link(filepath.Join(akhir, "php"), filepath.Join(baru, "php")) != nil {
		// Diperiksa sekarang, supaya ruang yang kurang tidak baru ketahuan setelah PHP-nya selesai diunduh.
		if _, _, sisa, err := ukurDisk(p.folderPHP); err == nil && sisa < 300<<20 {
			return galat(507, "penyimpanan STB tinggal %d MB, tidak cukup untuk memasang %s", sisa>>20, "PHP")
		}
		if err = ambil("PHP", "php", rilisProgram{r.Versi, r.Alamat, r.Cap, r.Ukuran}, "php"); err == nil {
			err = pindahAlamat(filepath.Join(baru, "php"))
		}
	}
	for _, a := range alat {
		if err == nil {
			err = ambil(a.nama, "", a.rilisProgram, filepath.FromSlash(a.tempat))
		}
	}
	if err == nil {
		err = lengkapiPHP(baru, t)
	}
	if err != nil {
		return err
	}
	uji, lama := akhir+".baru", akhir+".lama"
	defer os.RemoveAll(uji)
	if err := errorPertama(os.RemoveAll(uji), os.Rename(baru, uji)); err != nil {
		return err
	}
	lapor("Menguji PHP " + r.Versi + " di prosesor STB ini")
	if err := p.mesin.UjiPHP(ctx, seri); err != nil {
		return err
	}
	if err := errorPertama(os.RemoveAll(lama), os.Rename(akhir, lama)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(uji, akhir); err != nil {
		p.pulihkanPHP()
		return err
	}
	_ = os.RemoveAll(lama)
	return nil
}

// pulihkanPHP mengembalikan mesin yang lama kalau penggantiannya terputus di tengah, misalnya karena STB mati.
func (p *Panel) pulihkanPHP() {
	l, _ := filepath.Glob(filepath.Join(p.folderPHP, "*.lama"))
	for _, f := range l {
		_ = os.Rename(f, strings.TrimSuffix(f, ".lama")) // gagal kalau penggantinya sudah masuk
	}
}

var (
	polaSeriPHP     = regexp.MustCompile(`^\d\.\d{1,2}$`)
	polaEkstensiPHP = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
)

// setelanPHP adalah php.ini semua aplikasi: letak sertifikat dan soket MariaDB di Debian, dan ekstensi yang dilewati menurut
// variabel yang diisi peluncur. Jejak galat ditulis tanpa isian fungsinya, karena log terbuka untuk izin baca dan isiannya bisa
// berupa sandi. Setelan untuk situsnya diatur azzuraphp.
const setelanPHP = `; Dibuat AzzuraPanel. Setelan untuk satu aplikasi ditulis di berkas .user.ini di folder webnya.
openssl.cafile=/etc/ssl/certs/ca-certificates.crt
curl.cainfo=/etc/ssl/certs/ca-certificates.crt
mysqli.default_socket=/run/mysqld/mysqld.sock
pdo_mysql.default_socket=/run/mysqld/mysqld.sock
zend.exception_ignore_args=1
azzura.tanpa=${` + tanpaPHP + `}
`

// lengkapiPHP menambahkan php.ini, tanda, dan php-fpm. php-fpm program yang sama dengan php: yang jalan ditentukan namanya.
func lengkapiPHP(mesin string, t tandaPHP) error {
	isi := os.DirFS(mesin)
	for _, n := range []string{"php", "bin/azzuraphp"} {
		st, err := fs.Stat(isi, n)
		if err != nil {
			return err
		}
		t.Ukuran += st.Size()
	}
	tanda, err := json.Marshal(t)
	ini := filepath.Join(mesin, "php.ini")
	return errorPertama(err, os.Link(filepath.Join(mesin, "php"), filepath.Join(mesin, "php-fpm")), tulisUtuh(ini, []byte(setelanPHP)), os.Chmod(ini, 0o644),
		tulisUtuh(filepath.Join(mesin, "versi.json"), append(tanda, '\n')))
}

// ujiPHP dijalankan peluncur di kotak pasir aplikasi, lewat jalur yang sama dengan aplikasi sungguhan: azzuraphp, PHP-FPM, dan
// semua ekstensinya. Yang dicoba mesin yang baru diunduh kalau ada.
func ujiPHP(seri string) error {
	if !polaSeriPHP.MatchString(seri) {
		return errors.New("seri PHP tidak sah")
	}
	mesin, folder := FolderPHP+"/"+seri, "/tmp/uji"
	if _, err := os.Stat(mesin + ".baru"); err == nil {
		mesin += ".baru"
	}
	if err := cobaProgram("PHP "+seri, mesin+"/php", "-v"); err != nil {
		return err
	}
	if err := errorPertama(os.MkdirAll(folder+"/"+webPHP, 0o755), os.WriteFile(folder+"/"+webPHP+"/index.php", []byte(skripUjiPHP), 0o644)); err != nil {
		return err
	}
	s := SpekAplikasi{Nama: "uji", Jenis: appPHP, PHP: seri, Port: 8080, MemoriMB: memoriApp}
	c := exec.Command(mesin+"/bin/azzuraphp", argPHP(s, folder, webPHP, mesin)...)
	c.Env, c.Stdout, c.Stderr = envAplikasi(s, folder), os.Stdout, os.Stderr
	if err := c.Start(); err != nil {
		return err
	}
	mati := make(chan error, 1)
	go func() { mati <- c.Wait() }()
	for {
		resp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(s.Port) + "/")
		if err != nil { // pintunya belum dibuka
			select {
			case err := <-mati:
				return fmt.Errorf("azzuraphp berhenti: %v", err)
			case <-time.After(50 * time.Millisecond):
			}
			continue
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		resp.Body.Close()
		fmt.Print(string(b))
		if err == nil && resp.StatusCode != http.StatusOK {
			err = fmt.Errorf("halaman uji menjawab kode %d", resp.StatusCode)
		}
		_ = c.Process.Signal(syscall.SIGTERM)
		<-mati
		return err
	}
}

func (p *Panel) opsPHP() []*Operasi {
	seri := Param{Nama: "seri", Jenis: "string", Ket: "Seri PHP, misalnya 8.3", Wajib: true, Pola: polaSeriPHP, PolaKet: "contoh yang benar 8.3"}
	return []*Operasi{
		{ID: "php_daftar", Judul: "Daftar versi PHP", Metode: "GET", Jalur: "/php", Izin: IzinBaca,
			Ket:   "Seri PHP untuk aplikasi: versi yang terpasang, versi yang tersedia, ruang yang dipakai, dan aplikasi yang memakainya. usang bernilai true kalau ada pembaruan, misalnya tambalan keamanan.",
			Jalan: func(ctx context.Context, a Arg) (any, error) { return map[string]any{"php": p.mesinPHP()}, nil }},
		{ID: "php_pasang", Judul: "Pasang versi PHP", Metode: "POST", Jalur: "/php", Izin: IzinKelola, Param: []Param{seri},
			Ket: "Memasang atau memperbarui satu seri PHP dan mengujinya di STB. Biasanya tidak perlu, karena seri yang dipilih aplikasi dipasang sendiri. Aplikasi yang sedang jalan memakai yang baru setelah dimulai ulang. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				return p.tugas.Mulai("Memasang PHP "+a.S("seri"), 20*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) {
					return beres("PHP %s siap dipakai. Aplikasi yang sedang jalan memakainya setelah dimulai ulang", a.S("seri")), p.pasangPHP(ctx, a.S("seri"), lapor)
				})
			}},
		{ID: "php_hapus", Judul: "Hapus versi PHP", Metode: "DELETE", Jalur: "/php/{seri}", Izin: IzinPenuh, Param: []Param{seri},
			Ket: "Menghapus satu seri PHP untuk mengosongkan ruang. Ditolak kalau masih dipakai aplikasi.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				p.kunciBun.Lock()
				defer p.kunciBun.Unlock()
				for _, m := range p.mesinPHP() {
					if m.Seri != a.S("seri") || m.Versi == "" {
						continue
					}
					if len(m.Dipakai) > 0 {
						return nil, galat(409, "PHP %s masih dipakai %s", m.Seri, strings.Join(m.Dipakai, ", "))
					}
					return beres("PHP %s dihapus", m.Seri), os.RemoveAll(filepath.Join(p.folderPHP, m.Seri))
				}
				return nil, galat(404, "PHP %s tidak terpasang", a.S("seri"))
			}},
	}
}

// ---- menyiapkan aplikasi ----

func (s *SpekAplikasi) cekPHP() error {
	if s.Jenis == appPHP && s.Port == 0 {
		return galat(400, "aplikasi PHP harus punya port")
	}
	for k, v := range s.Env { // bagi PHP, localhost artinya soket server utama, apa pun portnya
		if u, err := url.Parse(v); s.Jenis == appPHP && err == nil && u.Scheme == "mysql" && u.Hostname() == "localhost" && u.Port() != "" && u.Port() != strconv.Itoa(PortDB) {
			return galat(400, "di %s, localhost selalu berarti server MariaDB utama. Untuk port %s, tulis 127.0.0.1", k, u.Port())
		}
	}
	return nil
}

// folderWebPHP menentukan folder yang dibuka ke pengunjung: isian Jalankan, lalu public, lalu akar folder aplikasinya. Folder yang
// hanya berisi .htaccess juga bisa, karena aturannya bisa meneruskan pengunjung ke folder lain.
func folderWebPHP(f fs.FS, jalankan string) (string, error) {
	calon := []string{webPHP, "."}
	if jalankan != "" {
		calon = []string{path.Clean(jalankan)}
	}
	for _, l := range [][]string{{"index.php", "index.html"}, {".htaccess"}} {
		for _, d := range calon {
			for _, n := range l {
				if fs.ValidPath(d) && adaBerkas(f, path.Join(d, n)) {
					return d, nil
				}
			}
		}
	}
	if jalankan != "" {
		return "", galat(400, "folder web %s tidak berisi index.php", jalankan)
	}
	return "", galat(400, "tidak ketemu index.php di folder public maupun di akar folder aplikasi. Kalau ada di folder lain, isi kolom Folder web")
}

// siapkanPHP memasang pustakanya, lalu menentukan folder webnya. Urutannya begitu karena ada proyek yang folder webnya baru
// disusun Composer, misalnya Drupal. ikut: folder vendor datang bersama kode yang baru dibuka.
func siapkanPHP(s SpekAplikasi, folder string, ikut bool, lapor func(string, ...any), composer func(arg ...string) error) (HasilSiap, error) {
	if err := pasangComposer(folder, s.PHP, ikut, lapor, composer); err != nil {
		return HasilSiap{}, err
	}
	web, err := folderWebPHP(os.DirFS(folder), s.Jalankan)
	if err != nil {
		return HasilSiap{}, err
	}
	if web == "." {
		lapor("Folder web: akar folder aplikasi")
	} else {
		lapor("Folder web: %s", web)
	}
	return HasilSiap{Jenis: appPHP, Berkas: web}, nil
}

// argPHP menyusun pilihan azzuraphp untuk satu aplikasi. web adalah folder yang dibuka ke pengunjung.
func argPHP(s SpekAplikasi, folder, web, mesin string) []string {
	pilihan := func(nama string, isi any) string { return fmt.Sprintf("-%s=%v", nama, isi) }
	return []string{pilihan("port", s.Port), pilihan("web", web), pilihan("pekerja", min(max(s.Pekerja, 1), maksPekerja)), pilihan("memori", cmp.Or(s.MemoriMB, 512)),
		pilihan("fpm", mesin+"/php-fpm"), pilihan("kerja", folder+"/"+folderKerja), folder}
}
