package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// AzzrGo membangun aplikasi Go dari kodenya di STB, lalu menjalankan hasilnya langsung tanpa proses perantara.
// Alat bangunnya dipasang sekali untuk semua aplikasi. Hasil bangun pustaka juga dipakai bersama: di HG680P bangun
// yang pertama butuh dua menit dan menulis 100 MB, sedangkan sesudahnya cukup 2 detik dan sebesar programnya saja.
const (
	appGo         = "go"
	FolderGo      = "/opt/azzurapanel/go"
	memoriGo      = 128                      // MB, batas bawaan
	berkasProgram = folderKerja + "/program" // hasil bangun yang dijalankan
	maksSimpanGo  = 1 << 30                  // simpanan bangun dikosongkan kalau lebih besar dari ini
)

// ---- alat bangun ----

// goTeruji sudah dicoba di STB, dengan sidik jari dari go.dev/dl.
var goTeruji = map[string]rilisProgram{
	"arm64": {"1.27.5", "https://go.dev/dl/go1.27.5.linux-arm64.tar.gz", "6646f0fca41f88090aef3ebbfc2b93a80b33c329f16f8a140302809eea0ebbdb", 67208130},
}

// AlatGo adalah alat bangun Go yang terpasang di STB.
type AlatGo struct {
	Versi    string   `json:"versi"`    // kosong: belum terpasang
	Ukuran   int64    `json:"ukuran"`   // alat bangunnya
	Simpanan int64    `json:"simpanan"` // pustaka yang sudah diunduh dan dibangun
	Dipakai  []string `json:"dipakai"`  // nama aplikasi
}

func bacaAngka(berkas string) int64 {
	b, _ := os.ReadFile(berkas)
	n, _ := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	return n
}

// alatGo membaca ukuran dari catatan, karena menghitung belasan ribu berkas setiap halaman dibuka terlalu berat.
func (p *Panel) alatGo() AlatGo {
	a := AlatGo{Dipakai: []string{}}
	b, _ := os.ReadFile(filepath.Join(p.folderGo, "versi"))
	if a.Versi = strings.TrimSpace(string(b)); a.Versi != "" {
		a.Ukuran = bacaAngka(filepath.Join(p.folderGo, "ukuran"))
	}
	a.Simpanan = bacaAngka(filepath.Join(p.folderGo, "simpanan", "ukuran"))
	for _, s := range p.semuaSpek() {
		if s.Jenis == appGo {
			a.Dipakai = append(a.Dipakai, s.Nama)
		}
	}
	return a
}

// perluAlatGo memilih isi arsip Go yang dibutuhkan untuk membangun aplikasi. Uji, dokumentasi, dan kode alatnya sendiri
// tidak ditulis ke microSD.
func perluAlatGo(nama string) bool {
	switch {
	case strings.HasPrefix(nama, "src/cmd/"), strings.HasSuffix(nama, "_test.go"), strings.Contains(nama, "/testdata/"):
		return false
	case strings.HasPrefix(nama, "src/"), strings.HasPrefix(nama, "pkg/include/"):
		return true
	case strings.HasPrefix(nama, "pkg/tool/"):
		b := path.Base(nama)
		return b == "compile" || b == "link" || b == "asm"
	}
	return nama == "bin/go" || nama == "go.env" || nama == "VERSION" || nama == "LICENSE"
}

// pasangGo mengunduh alat bangun Go kalau belum ada, atau kalau panel ini membawa versi yang lain.
func (p *Panel) pasangGo(ctx context.Context, lapor func(string)) error {
	p.kunciBun.Lock()
	defer p.kunciBun.Unlock()
	r, ada := goTeruji[runtime.GOARCH]
	if !ada {
		return galat(409, "aplikasi Go hanya bisa dibangun di STB arm64, sedangkan prosesor ini %s. Bangun di PC, lalu pakai jenis program jadi", runtime.GOARCH)
	}
	if p.alatGo().Versi == r.versi {
		return nil
	}
	if err := os.MkdirAll(p.folderGo, 0o755); err != nil {
		return err
	}
	if _, _, sisa, err := ukurDisk(p.folderGo); err == nil && sisa < 600<<20 {
		return galat(507, "penyimpanan STB tinggal %d MB, tidak cukup untuk memasang %s", sisa>>20, "Go")
	}
	baru, err := os.MkdirTemp(p.folderGo, ".unduh-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(baru)
	ukuran, err := unduhGo(ctx, r, baru, lapor)
	if err != nil {
		return err
	}
	alat := filepath.Join(p.folderGo, "alat")
	// Berkas versi ditulis paling akhir, jadi pemasangan yang terputus di tengah tidak pernah dianggap selesai.
	if err := errorPertama(os.Chmod(baru, 0o755), os.RemoveAll(filepath.Join(p.folderGo, "versi")), os.RemoveAll(alat)); err != nil {
		return err
	}
	if err := os.Rename(baru, alat); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(p.folderGo, "ukuran"), []byte(strconv.FormatInt(ukuran, 10)+"\n"), 0o644); err != nil {
		return err
	}
	return tulisUtuh(filepath.Join(p.folderGo, "versi"), []byte(r.versi+"\n"))
}

// unduhGo membuka arsipnya sambil diunduh, jadi arsipnya sendiri tidak pernah ditulis ke disk.
func unduhGo(ctx context.Context, r rilisProgram, folder string, lapor func(string)) (int64, error) {
	lapor(fmt.Sprintf("Mengunduh %s %s, %d MB", "Go", r.versi, r.ukuran>>20))
	resp, err := ambilHTTP(ctx, r.alamat, "")
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	h := sha256.New()
	isi := io.TeeReader(&penghitung{r: io.LimitReader(resp.Body, 200<<20), total: r.ukuran, lapor: func(n int64) { lapor(fmt.Sprintf("Mengunduh %s %s, %d%%", "Go", r.versi, n)) }}, h)
	w := &penulisArsip{}
	if w.r, err = os.OpenRoot(folder); err != nil {
		return 0, err
	}
	defer w.r.Close()
	err = func() error {
		z, err := gzip.NewReader(isi)
		if err != nil {
			return err
		}
		for t := tar.NewReader(z); ; {
			k, err := t.Next()
			if err == io.EOF {
				_, err = io.Copy(io.Discard, isi) // sisanya tetap dibaca supaya sidik jarinya lengkap
				return err
			}
			if err != nil {
				return err
			}
			nama, dalam := strings.CutPrefix(k.Name, "go/")
			if !dalam || k.Typeflag != tar.TypeReg || !perluAlatGo(nama) {
				continue
			}
			if nama, err = namaArsip(nama); err != nil {
				return err
			}
			if err := w.tulis(nama, t, k.Mode&0o111 != 0); err != nil {
				return err
			}
		}
	}()
	switch {
	case ctx.Err() != nil:
		return 0, ctx.Err()
	case err != nil:
		return 0, galat(502, "unduhan %s terputus: %v", "Go", err)
	case hex.EncodeToString(h.Sum(nil)) != r.cap:
		return 0, galat(502, "unduhan %s rusak, sidik jarinya tidak cocok", "Go")
	}
	return w.ukuran, nil
}

func (p *Panel) opsGo() []*Operasi {
	return []*Operasi{
		{ID: "go_lihat", Judul: "Alat bangun Go", Metode: "GET", Jalur: "/go", Izin: IzinBaca,
			Ket:   "Versi Go yang membangun aplikasi Go di STB, ruang yang dipakai alatnya dan simpanan pustakanya, dan aplikasi yang dibangun dengannya.",
			Jalan: func(ctx context.Context, a Arg) (any, error) { return p.alatGo(), nil }},
		{ID: "go_hapus", Judul: "Hapus alat bangun Go", Metode: "DELETE", Jalur: "/go", Izin: IzinPenuh,
			Ket: "Menghapus alat bangun Go beserta simpanan pustakanya untuk mengosongkan ruang. Aplikasi Go yang sudah dibangun tetap jalan, dan alatnya dipasang lagi sendiri saat ada yang harus dibangun.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				p.kunciBun.Lock()
				defer p.kunciBun.Unlock()
				g := p.alatGo()
				if g.Versi == "" {
					return nil, galat(404, "alat bangun Go tidak terpasang")
				}
				// Semua aplikasi Go ditahan dulu, supaya tidak ada yang mulai dibangun saat alatnya dihapus.
				for _, n := range g.Dipakai {
					lepas, err := p.pesanApp(n)
					if err != nil {
						return nil, err
					}
					defer lepas()
				}
				err := errorPertama(os.RemoveAll(filepath.Join(p.folderGo, "versi")), os.RemoveAll(filepath.Join(p.folderGo, "alat")))
				return beres("Alat bangun Go dihapus"), errorPertama(err, kosongkan(filepath.Join(p.folderGo, "simpanan")))
			}},
	}
}

// kosongkan menghapus isi folder tanpa foldernya, karena folder simpanan dibuat pemasang dengan pemiliknya sendiri.
func kosongkan(folder string) error {
	l, err := os.ReadDir(folder)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	for _, x := range l {
		err = errorPertama(err, os.RemoveAll(filepath.Join(folder, x.Name())))
	}
	return err
}

// ---- membangun ----

// folderModul mencari folder yang berisi go.mod: di akar, atau satu-satunya di bawahnya.
func folderModul(f fs.FS) (string, error) {
	ada := cariFolder(f, func(d string) bool { return adaBerkas(f, path.Join(d, "go.mod")) })
	switch len(ada) {
	case 0:
		return "", galat(400, "tidak ketemu go.mod. Unggah seluruh folder proyek Go-nya, atau pakai jenis program jadi kalau sudah dibangun di PC")
	case 1:
		return ada[0], nil
	}
	return "", galat(400, "ada %d proyek Go di folder aplikasi (%s). Isi kolom Folder program dengan salah satunya", len(ada), strings.Join(ada, ", "))
}

// buangKodeGo menghapus kode Go yang lama sebelum yang baru masuk. Berkas yang sudah diganti namanya di proyeknya akan
// membuat bangunnya gagal kalau masih tertinggal. Berkas lain dibiarkan, karena bisa jadi itu data aplikasi.
func buangKodeGo(folder string) error {
	return filepath.WalkDir(folder, func(s string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && d.Name() == folderKerja:
			return fs.SkipDir
		case d.IsDir() && d.Name() == "vendor" && adaBerkas(os.DirFS(s), "modules.txt"):
			return errorPertama(os.RemoveAll(s), fs.SkipDir)
		case d.Type().IsRegular() && (strings.HasSuffix(s, ".go") || d.Name() == "go.work"):
			return os.Remove(s)
		}
		return nil
	})
}

func susunGo(folder string) susunan {
	return func(asal string) (string, error) {
		f := os.DirFS(asal)
		if len(cariFolder(f, func(d string) bool { return adaBerkas(f, path.Join(d, "go.mod")) })) == 0 {
			return asal, nil // hanya sebagian berkas yang dikirim, jadi kode lamanya tetap dipakai
		}
		return asal, buangKodeGo(folder)
	}
}

// pembangunGo menjalankan perintah go untuk satu aplikasi.
type pembangunGo struct {
	program  string // letak perintah go
	simpanan string // dipakai bersama semua aplikasi
	tmp      string // di RAM, supaya hasil antara tidak ditulis ke microSD
	folder   string // folder aplikasi
	catatan  io.Writer
}

// env sengaja tidak memuat variabel aplikasinya. Dengan begitu perintah go tidak pernah menjalankan program milik satu
// aplikasi, dan simpanan bersamanya aman.
func (g pembangunGo) env() []string {
	e := []string{"PATH=/usr/bin:/bin", "LANG=C.UTF-8", "HOME=" + g.simpanan + "/rumah", "XDG_CONFIG_HOME=" + g.simpanan + "/rumah", "TMPDIR=" + g.tmp, "GOTMPDIR=" + g.tmp,
		"GOCACHE=" + g.simpanan + "/bangun", "GOPATH=" + g.simpanan + "/go", "GOMODCACHE=" + g.simpanan + "/modul",
		"GOENV=off", "GOTOOLCHAIN=local", "CGO_ENABLED=0", "GOFLAGS=-trimpath -buildvcs=false -modcacherw",
		"GOMAXPROCS=2"} // dua inti sisanya untuk situs yang sedang jalan
	if runtime.GOOS == "windows" { // hanya untuk uji di PC
		e = append(e, "SystemRoot="+os.Getenv("SystemRoot"), "LocalAppData="+g.simpanan)
	}
	return e
}

func (g pembangunGo) jalan(di string, arg ...string) (string, error) {
	var keluar, pesan bytes.Buffer
	c := exec.Command(g.program, arg...)
	c.Dir, c.Env, c.Stdout, c.Stderr = filepath.Join(g.folder, filepath.FromSlash(di)), g.env(), &keluar, io.MultiWriter(g.catatan, &pesan)
	if err := c.Run(); err != nil {
		return "", sebabGo(pesan.String(), err)
	}
	return keluar.String(), nil
}

// sebabGo menerjemahkan galat yang paling sering, supaya jelas apa yang harus diubah.
func sebabGo(pesan string, err error) error {
	switch {
	case strings.Contains(pesan, "requires go >="):
		return galat(400, "proyek ini meminta Go yang lebih baru daripada Go %s di STB. Turunkan baris go di go.mod, atau bangun di PC", goTeruji["arm64"].versi)
	case strings.Contains(pesan, "missing go.sum entry"), strings.Contains(pesan, "updates to go.mod needed"), strings.Contains(pesan, "no required module provides"):
		return galat(400, "go.mod atau go.sum belum lengkap. Jalankan go mod tidy di PC, lalu kirim lagi kodenya")
	case strings.Contains(pesan, "build constraints exclude all Go files"):
		return galat(400, "ada pustaka yang butuh cgo atau sistem lain, sedangkan di STB tidak ada kompiler C. Pakai pustaka Go murni, atau bangun di PC")
	case strings.Contains(pesan, "dial tcp"):
		return galat(502, "pustakanya tidak bisa diunduh. Periksa sambungan internet STB")
	}
	return fmt.Errorf("membangun program Go gagal: %w", err)
}

// paketUtama menentukan folder yang berisi package main: isian Folder program, atau satu-satunya di proyeknya.
func (g pembangunGo) paketUtama(jalankan string) (string, error) {
	f := os.DirFS(g.folder)
	if jalankan != "" {
		if d := path.Clean(jalankan); fs.ValidPath(d) && adaFolder(f, d) {
			return d, nil
		}
		return "", galat(400, "folder %s tidak ada di folder aplikasi", jalankan)
	}
	modul, err := folderModul(f)
	if err != nil {
		return "", err
	}
	s, err := g.jalan(modul, "list", "-find", "-f", `{{if eq .Name "main"}}{{.ImportPath}} {{.Module.Path}}{{end}}`, "./...")
	if err != nil {
		return "", err
	}
	ada := []string{}
	for _, l := range strings.Split(s, "\n") {
		if paket, akar, ok := strings.Cut(strings.TrimSpace(l), " "); ok {
			d := path.Join(modul, strings.TrimPrefix(strings.TrimPrefix(paket, akar), "/"))
			if d == modul {
				return d, nil // yang di akar proyek didahulukan
			}
			ada = append(ada, d)
		}
	}
	switch len(ada) {
	case 0:
		return "", galat(400, "proyek ini tidak punya package main, jadi tidak ada yang bisa dijalankan")
	case 1:
		return ada[0], nil
	}
	return "", galat(400, "ada %d program di proyek ini (%s). Isi kolom Folder program dengan salah satunya", len(ada), strings.Join(ada, ", "))
}

// siapkan membangun programnya. Yang sedang jalan baru diganti kalau bangunnya berhasil dan hasilnya memang berbeda.
func (g pembangunGo) siapkan(jalankan string) (HasilSiap, error) {
	lapor := func(f string, a ...any) { fmt.Fprintf(g.catatan, f+"\n", a...) }
	h := HasilSiap{Jenis: appGo}
	// Tanpa ini, perintah go menulis catatan pemakaiannya sendiri ke disk setiap kali dijalankan.
	telemetri := filepath.Join(g.simpanan, "rumah", "go", "telemetry")
	if _, err := os.Stat(filepath.Join(telemetri, "mode")); err != nil {
		if err := errorPertama(os.MkdirAll(telemetri, 0o755), os.WriteFile(filepath.Join(telemetri, "mode"), []byte("off"), 0o644)); err != nil {
			return h, err
		}
	}
	var err error
	if h.Berkas, err = g.paketUtama(jalankan); err != nil {
		return h, err
	}
	lapor("Membangun program Go. Yang pertama kali bisa beberapa menit")
	mulai, hasil := time.Now(), filepath.Join(g.tmp, "program")
	defer os.Remove(hasil)
	if _, err := g.jalan(h.Berkas, "build", "-p", "2", "-ldflags=-s -w", "-o", hasil, "."); err != nil {
		return h, err
	}
	if err := cekELF(os.DirFS(g.tmp), "program"); err != nil && runtime.GOOS == "linux" {
		return h, galat(400, "folder %s tidak berisi package main", h.Berkas)
	}
	tujuan := filepath.Join(g.folder, filepath.FromSlash(berkasProgram))
	if samaIsi(hasil, tujuan) {
		lapor("Programnya tidak berubah")
	} else if err := tukarProgram(hasil, tujuan); err != nil {
		return h, err
	}
	lapor("Selesai dalam %d detik", int(time.Since(mulai).Seconds()))
	return h, g.rapikan()
}

// rapikan mencatat ukuran simpanan, dan mengosongkannya kalau sudah terlalu besar untuk microSD.
func (g pembangunGo) rapikan() error {
	var n int64
	_ = filepath.WalkDir(g.simpanan, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if st, err := d.Info(); err == nil {
				n += st.Size()
			}
		}
		return nil
	})
	if n > maksSimpanGo {
		if err := kosongkan(g.simpanan); err != nil {
			return err
		}
		n = 0
	}
	return os.WriteFile(filepath.Join(g.simpanan, "ukuran"), []byte(strconv.FormatInt(n, 10)+"\n"), 0o644)
}

func samaIsi(a, b string) bool {
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	if y, err := os.Stat(b); err != nil || x.Size() != y.Size() {
		return false
	}
	cap := func(nama string) (out [32]byte) {
		if f, err := os.Open(nama); err == nil {
			defer f.Close()
			h := sha256.New()
			if _, err := io.Copy(h, f); err == nil {
				h.Sum(out[:0])
			}
		}
		return out
	}
	k := cap(a)
	return k != [32]byte{} && k == cap(b)
}

// tukarProgram menulis di sebelahnya dulu lalu menukar, karena program yang sedang jalan tidak boleh ditimpa.
func tukarProgram(dari, ke string) error {
	a, err := os.Open(dari)
	if err != nil {
		return err
	}
	defer a.Close()
	_ = os.Remove(ke + ".baru")
	b, err := os.OpenFile(ke+".baru", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(b, a)
	if err = errorPertama(err, b.Sync(), b.Close()); err == nil {
		err = os.Rename(ke+".baru", ke)
	}
	if err != nil {
		_ = os.Remove(ke + ".baru")
	}
	return err
}

// ---- menjalankan ----

// hematGo mengisi setelan runtime Go. Program selain Go mengabaikannya, jadi dipakai juga untuk program jadi. Diukur di
// HG680P dengan API JSON: RAM turun sekitar 18% sedangkan CPU naik sekitar 5%. GOMEMLIMIT membuat Go lebih rajin
// membersihkan memori saat mendekati batas, sebelum dihentikan sistem. Variabel dari pemilik aplikasi tetap menang.
func hematGo(m map[string]string, memoriMB int) {
	m["GOGC"], m["GOMAXPROCS"] = "50", "2"
	if memoriMB > 0 {
		m["GOMEMLIMIT"] = strconv.Itoa(memoriMB*85/100) + "MiB"
	}
}
