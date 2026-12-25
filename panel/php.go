package main

import (
	"archive/tar"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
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
	webPHP      = "public"
	pekerjaPHP  = 4 // bawaan, satu untuk tiap inti
	maksPekerja = 32

	// PHP membawa semua pustakanya sendiri, jadi tidak bergantung pada versi pustaka Debian. Lewat pemuat ini hanya PHP yang
	// memakainya; program lain yang dipanggil dari kode PHP tetap memakai pustaka sistem.
	pemuatPustaka = "/lib/ld-linux-aarch64.so.1"
)

// ---- mesin PHP ----

// paketPHP adalah satu paket penyusun PHP: programnya, satu ekstensi, atau satu pustaka.
type paketPHP struct {
	Nama   string `json:"nama"`
	Ukuran int64  `json:"ukuran"`
	Cap    string `json:"sha256"`
}

type rilisPHP struct {
	Versi  string     `json:"versi"`
	Alamat string     `json:"alamat"` // folder tempat paketnya
	Paket  []paketPHP `json:"paket"`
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
	"arm64": {"0.2.0", "https://github.com/dypras666/azzuraphp/releases/download/v0.2.0/azzuraphp-linux-arm64", "0a17081ef39c7654d72a14de0021fd42f4004074a6e9fd3803815cfb8c94f42a", 3473568},
}

// sidik berganti kalau pelayan atau salah satu paketnya diganti, walau versi PHP-nya tetap, misalnya karena OpenSSL diperbarui.
// pelayan adalah sidik jari azzuraphp. Tanpa itu, yang dihitung hanya paketnya.
func (r rilisPHP) sidik(pelayan string) string {
	h := sha256.New()
	_, _ = io.WriteString(h, pelayan)
	for _, x := range r.Paket {
		_, _ = io.WriteString(h, x.Cap)
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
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

// MesinPHP adalah satu seri PHP, yang sudah terpasang maupun yang bisa dipasang.
type MesinPHP struct {
	Seri      string   `json:"seri"`
	Versi     string   `json:"versi"`     // yang terpasang. Kosong: belum
	Tersedia  string   `json:"tersedia"`  // yang dibawa panel ini
	Azzuraphp string   `json:"azzuraphp"` // versi pelayannya yang terpasang
	Ukuran    int64    `json:"ukuran"`
	Dipakai   []string `json:"dipakai"` // nama aplikasi
	Usang     bool     `json:"usang"`   // panel ini membawa susunan yang lain
}

// tandaPHP adalah isi versi.json di folder mesinnya.
type tandaPHP struct {
	Versi     string `json:"versi"`
	Azzuraphp string `json:"azzuraphp"`
	Sidik     string `json:"sidik"`
	Paket     string `json:"paket"` // sidik tanpa azzuraphp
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
	semua, teruji, pelayan := seriPHP(), phpTeruji()[runtime.GOARCH], azzuraphpTeruji[runtime.GOARCH].cap
	isi, _ := os.ReadDir(p.folderPHP)
	for _, x := range isi { // seri yang tidak dibawa lagi oleh panel ini tetap bisa dipakai dan dihapus
		if polaSeriPHP.MatchString(x.Name()) && !slices.Contains(semua, x.Name()) {
			semua = append(semua, x.Name())
		}
	}
	for _, s := range semua {
		t, r := p.versiPHP(s), teruji[s]
		out = append(out, MesinPHP{Seri: s, Versi: t.Versi, Tersedia: r.Versi, Azzuraphp: t.Azzuraphp, Ukuran: t.Ukuran, Dipakai: append([]string{}, pakai[s]...),
			Usang: t.Versi != "" && r.Versi != "" && t.Sidik != r.sidik(pelayan)})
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
	r, a := phpTeruji()[runtime.GOARCH][seri], azzuraphpTeruji[runtime.GOARCH]
	t := tandaPHP{Versi: r.Versi, Azzuraphp: a.versi, Sidik: r.sidik(a.cap), Paket: r.sidik("")}
	if kini.Sidik == t.Sidik {
		return nil
	}
	if err := os.MkdirAll(p.folderPHP, 0o755); err != nil {
		return err
	}
	if _, _, sisa, err := ukurDisk(p.folderPHP); err == nil && sisa < 400<<20 {
		return galat(507, "penyimpanan STB tinggal %d MB, tidak cukup untuk memasang PHP", sisa>>20)
	}
	sementara, err := os.MkdirTemp(p.folderPHP, ".unduh-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(sementara)
	akhir, baru := filepath.Join(p.folderPHP, seri), filepath.Join(sementara, "mesin")
	if kini.Paket == t.Paket {
		t.Ukuran, err = tautkanMesin(akhir, baru)
	} else {
		t.Ukuran, err = r.unduh(ctx, sementara, baru, lapor)
	}
	if err != nil {
		return err
	}
	pelayan, err := unduhProgram(ctx, sementara, "azzuraphp", "", a, lapor)
	if err != nil {
		return err
	}
	if err := os.Rename(pelayan, filepath.Join(baru, "bin", "azzuraphp")); err != nil {
		return err
	}
	t.Ukuran += a.ukuran
	if err := lengkapiPHP(baru, t); err != nil {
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

// unduh mengambil semua paketnya satu per satu, mencocokkan sidik jarinya, lalu membukanya di folder tujuan.
func (r rilisPHP) unduh(ctx context.Context, sementara, tujuan string, lapor func(string)) (ukuran int64, err error) {
	h := &penghitung{lapor: func(n int64) { lapor(fmt.Sprintf("Mengunduh PHP %s, %d%%", r.Versi, n)) }}
	for _, x := range r.Paket {
		h.total += x.Ukuran
	}
	lapor(fmt.Sprintf("Mengunduh PHP %s, %d MB", r.Versi, h.total>>20))
	for _, x := range r.Paket {
		berkas := filepath.Join(sementara, x.Nama)
		if err := x.ambil(ctx, r.Alamat, berkas, h); err != nil {
			return 0, err
		}
		n, err := bukaPaketPHP(ctx, berkas, tujuan)
		if err != nil {
			return 0, fmt.Errorf("membuka %s: %w", x.Nama, err)
		}
		ukuran += n
		_ = os.Remove(berkas)
	}
	return ukuran, nil
}

// tautkanMesin memakai lagi isi paket yang sudah terpasang kalau yang berganti hanya azzuraphp, jadi tidak ada yang diunduh ulang
// atau disalin.
func tautkanMesin(lama, baru string) (ukuran int64, err error) {
	for _, d := range []string{"bin", "lib", "modul"} {
		isi, err := os.ReadDir(filepath.Join(lama, d))
		if err := errorPertama(err, os.MkdirAll(filepath.Join(baru, d), 0o755)); err != nil {
			return 0, err
		}
		for _, x := range isi {
			if x.Name() == "azzuraphp" {
				continue
			}
			st, err := x.Info()
			if err := errorPertama(err, os.Link(filepath.Join(lama, d, x.Name()), filepath.Join(baru, d, x.Name()))); err != nil {
				return 0, err
			}
			ukuran += st.Size()
		}
	}
	return ukuran, nil
}

func (x paketPHP) ambil(ctx context.Context, alamat, berkas string, h *penghitung) error {
	resp, err := ambilHTTP(ctx, alamat+x.Nama, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	f, err := os.Create(berkas)
	if err != nil {
		return err
	}
	defer f.Close()
	sidik := sha256.New()
	h.r = io.LimitReader(resp.Body, x.Ukuran+1)
	if _, err := io.Copy(io.MultiWriter(f, sidik), h); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return galat(502, "unduhan %s terputus: %v", x.Nama, err)
	}
	if hex.EncodeToString(sidik.Sum(nil)) != x.Cap {
		return galat(502, "unduhan %s rusak, sidik jarinya tidak cocok", x.Nama)
	}
	return f.Close()
}

var (
	polaSeriPHP  = regexp.MustCompile(`^\d\.\d{1,2}$`)
	polaModulPHP = regexp.MustCompile(`^([a-z0-9_]+)-zts-\d+\.so$`)
)

// tempatPHP memetakan isi paket ke folder mesinnya: program, ekstensi, dan pustakanya. Sisanya tidak dibutuhkan aplikasi.
func tempatPHP(nama string) string {
	n := path.Clean(nama)
	switch d, b := path.Split(n); d {
	case "usr/sbin/", "usr/bin/":
		if x, ok := strings.CutSuffix(b, "-zts"); ok && (x == "php" || x == "php-fpm") {
			return "bin/" + x
		}
	case "usr/lib/php-zts/lib/":
		if strings.Contains(b, ".so") {
			return "lib/" + b
		}
	case "usr/lib/php-zts/modules/":
		if m := polaModulPHP.FindStringSubmatch(b); m != nil {
			return "modul/" + m[1] + ".so"
		}
	}
	return ""
}

func bukaPaketPHP(ctx context.Context, paket, folder string) (ukuran int64, err error) {
	ctx, batal := context.WithCancel(ctx)
	defer batal()
	isi, selesai, err := isiPaket(ctx, paket)
	if err != nil {
		return 0, err
	}
	err = func() error {
		for t := tar.NewReader(isi); ; {
			k, err := t.Next()
			if err == io.EOF {
				_, err = io.Copy(io.Discard, isi)
				return err
			}
			if err != nil {
				return err
			}
			tujuan := tempatPHP(k.Name)
			if tujuan == "" {
				continue
			}
			tujuan = filepath.Join(folder, filepath.FromSlash(tujuan))
			if err := os.MkdirAll(filepath.Dir(tujuan), 0o755); err != nil {
				return err
			}
			switch k.Typeflag {
			case tar.TypeReg:
				n, err := tulisPasti(tujuan, t, 0o644|fs.FileMode(k.Mode&0o111))
				if err != nil {
					return err
				}
				ukuran += n
			case tar.TypeSymlink: // libz.so.1 menunjuk ke libz.so.1.4 di folder yang sama
				if strings.ContainsAny(k.Linkname, `/\`) {
					return fmt.Errorf("tautan %s keluar dari foldernya", k.Name)
				}
				if err := os.Symlink(k.Linkname, tujuan); err != nil {
					return err
				}
			}
		}
	}()
	if err != nil {
		batal() // dpkg-deb yang masih menulis dihentikan
	}
	return ukuran, errorPertama(selesai(), err)
}

// tulisPasti menulis berkas baru sampai benar-benar tersimpan, supaya tidak kosong kalau listrik mati setelahnya.
func tulisPasti(nama string, isi io.Reader, izin fs.FileMode) (int64, error) {
	f, err := os.OpenFile(nama, os.O_CREATE|os.O_EXCL|os.O_WRONLY, izin)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(f, isi)
	return n, errorPertama(err, f.Sync(), f.Close())
}

// isiPaket membuka paket .deb dengan dpkg-deb, yang selalu ada di Debian. Paket .tar.gz dibaca langsung.
func isiPaket(ctx context.Context, nama string) (io.Reader, func() error, error) {
	if strings.HasSuffix(nama, ".tar.gz") {
		f, err := os.Open(nama)
		if err != nil {
			return nil, nil, err
		}
		z, err := gzip.NewReader(f)
		if err != nil {
			f.Close()
			return nil, nil, err
		}
		return z, f.Close, nil
	}
	c, e := perintah(ctx, "dpkg-deb", "--fsys-tarfile", nama)
	isi, err := c.StdoutPipe()
	if err == nil {
		err = c.Start()
	}
	if err != nil {
		return nil, nil, galatPerintah("dpkg-deb", err, e)
	}
	return isi, func() error { return galatPerintah("dpkg-deb", c.Wait(), e) }, nil
}

// lengkapiPHP menambahkan yang tidak ada di paketnya: php.ini, lalu perintah php-fpm untuk azzuraphp dan php untuk terminal.
func lengkapiPHP(mesin string, t tandaPHP) error {
	for _, x := range []string{"php-fpm", "php"} {
		if _, err := os.Stat(filepath.Join(mesin, "bin", x)); err != nil {
			return fmt.Errorf("program %s tidak ada di paket PHP %s", x, t.Versi)
		}
	}
	ini, err := setelanPHP(mesin)
	if err != nil {
		return err
	}
	tanda, err := json.Marshal(t)
	if err != nil {
		return err
	}
	for _, x := range []struct {
		nama, isi string
		izin      fs.FileMode
	}{{"php.ini", ini, 0o644}, {"php-fpm", perintahPHP, 0o755}, {"php", perintahPHP, 0o755}, {"versi.json", string(tanda) + "\n", 0o644}} {
		if _, err := tulisPasti(filepath.Join(mesin, x.nama), strings.NewReader(x.isi), x.izin); err != nil {
			return err
		}
	}
	return nil
}

// perintahPHP adalah isi perintah php dan php-fpm. Kode PHP yang memanggil PHP lain lewat PHP_BINARY juga sampai ke sini.
const perintahPHP = `#!/bin/sh
d=${0%/*} n=${0##*/}
: "${PHPRC:=$d/php.ini}"
export PHPRC PHP_INI_SCAN_DIR=
exec ` + pemuatPustaka + ` --library-path "$d/lib" --argv0 "$d/$n" "$d/bin/$n" -d extension_dir="$d/modul" "$@"
`

// setelanPHP menyusun php.ini: letak sertifikat dan soket MariaDB di Debian, lalu semua ekstensi di folder mesinnya. Setelan
// untuk situsnya diatur azzuraphp.
func setelanPHP(mesin string) (string, error) {
	isi, err := os.ReadDir(filepath.Join(mesin, "modul"))
	if err != nil {
		return "", err
	}
	var modul []string
	for _, x := range isi {
		if n, ok := strings.CutSuffix(x.Name(), ".so"); ok {
			modul = append(modul, n)
		}
	}
	dulu := []string{"msgpack", "igbinary", "pdo", "mysqlnd"} // dipakai ekstensi lain, jadi dimuat lebih dulu
	slices.SortStableFunc(modul, func(a, b string) int { return slices.Index(dulu, b) - slices.Index(dulu, a) })
	return `; Dibuat AzzuraPanel. Setelan untuk satu aplikasi ditulis di berkas .user.ini di folder webnya.
openssl.cafile=/etc/ssl/certs/ca-certificates.crt
curl.cainfo=/etc/ssl/certs/ca-certificates.crt
mysqli.default_socket=/run/mysqld/mysqld.sock
pdo_mysql.default_socket=/run/mysqld/mysqld.sock
extension=` + strings.Join(modul, "\nextension=") + "\n", nil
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

// cekComposer menolak kode yang pustakanya belum ikut. Kalau dibiarkan, yang terlihat pengunjung hanya halaman galat.
func cekComposer(f fs.FS) error {
	b, err := fs.ReadFile(f, "composer.json")
	if err != nil || adaBerkas(f, "vendor/autoload.php") {
		return nil
	}
	var x struct{ Require map[string]string }
	if err := json.Unmarshal(b, &x); err != nil {
		return galat(400, "composer.json tidak terbaca: %v", err)
	}
	for n := range x.Require {
		if strings.Contains(n, "/") {
			return galat(400, "aplikasi ini memakai Composer, tetapi folder vendor belum ada. Jalankan composer install --no-dev di PC, lalu unggah arsipnya bersama folder vendor")
		}
	}
	return nil
}

func siapkanPHP(s SpekAplikasi, folder string, lapor func(string, ...any)) (HasilSiap, error) {
	f := os.DirFS(folder)
	web, err := folderWebPHP(f, s.Jalankan)
	if err := errorPertama(err, cekComposer(f)); err != nil {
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
