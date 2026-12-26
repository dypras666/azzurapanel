package main

import (
	"bytes"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Situs Next.js dibangun di PC dengan output: 'standalone', lalu diunggah sebagai arsip. Di STB yang melayaninya
// azzuranext, program Rust yang menjawab hampir semua pengunjung dari simpanan di disk dan baru membangunkan Node saat
// ada halaman yang harus disusun. azzuranext dan Node dipasang sekali untuk semua situs.
const (
	appNext    = "next"
	FolderNext = "/opt/azzurapanel/next"
	memoriNext = 512                   // MB, batas bawaan
	folderLama = folderKerja + "/lama" // hasil build sebelumnya, dibuang setelah yang baru dinyalakan
)

// ---- azzuranext dan Node ----

type bagianNext struct {
	berkas, nama string
	rilisProgram
	dalam string // letak programnya di dalam .tar.gz. Kosong: unduhannya langsung programnya
}

// nextTeruji sudah dicoba di STB, dengan sidik jari dari halaman rilisnya masing-masing.
var nextTeruji = map[string][]bagianNext{
	"arm64": {
		{"azzuranext", "azzuranext", rilisProgram{"0.2.2", "https://github.com/dypras666/azzuranext/releases/download/v0.2.2/azzuranext-linux-arm64", "4c1813a3ce0a7880a16c13cbf894f8a09482617104e16dad7b3a48ad1c8892a1", 4154696}, ""},
		{"node", "Node", rilisProgram{"24.24.0", "https://nodejs.org/dist/v24.24.0/node-v24.24.0-linux-arm64.tar.gz", "b6f6681e3560e4d61ffbcd6686e25640624276f4b6b28015647bbeee0fb9a5a8", 58151492}, "node-v24.24.0-linux-arm64/bin/node"},
	},
}

// MesinNext adalah azzuranext dan Node yang terpasang di STB.
type MesinNext struct {
	Versi   map[string]string `json:"versi"` // menurut nama programnya. Kosong: belum terpasang
	Ukuran  int64             `json:"ukuran"`
	Dipakai []string          `json:"dipakai"` // nama aplikasi
	Usang   bool              `json:"usang"`   // panel ini membawa versi yang lain
}

func (p *Panel) versiNext() map[string]string {
	v := map[string]string{}
	if b, err := os.ReadFile(filepath.Join(p.folderNext, "versi.json")); err == nil {
		_ = json.Unmarshal(b, &v)
	}
	return v
}

func (p *Panel) mesinNext() MesinNext {
	m := MesinNext{Versi: p.versiNext(), Dipakai: []string{}}
	for _, s := range p.semuaSpek() {
		if s.Jenis == appNext {
			m.Dipakai = append(m.Dipakai, s.Nama)
		}
	}
	for _, b := range nextTeruji[runtime.GOARCH] {
		if st, err := os.Stat(filepath.Join(p.folderNext, b.berkas)); err == nil {
			m.Ukuran += st.Size()
		}
		m.Usang = m.Usang || len(m.Versi) > 0 && m.Versi[b.berkas] != b.versi
	}
	return m
}

// pasangNext mengunduh azzuranext dan Node kalau belum ada, atau kalau panel ini membawa versi yang lain. Situs yang sedang
// jalan tidak terganggu: yang lama baru diganti setelah yang baru lulus uji.
func (p *Panel) pasangNext(ctx context.Context, lapor func(string)) error {
	p.kunciBun.Lock()
	defer p.kunciBun.Unlock()
	semua, ada := nextTeruji[runtime.GOARCH]
	if !ada {
		return galat(409, "situs Next.js hanya bisa dijalankan di STB arm64, sedangkan prosesor ini %s", runtime.GOARCH)
	}
	v, baru := p.versiNext(), []string{}
	defer func() {
		for _, b := range baru {
			_ = os.Remove(b + ".baru")
		}
	}()
	for _, b := range semua {
		tujuan := filepath.Join(p.folderNext, b.berkas)
		if _, err := os.Stat(tujuan); err == nil && v[b.berkas] == b.versi {
			continue
		}
		f, err := unduhProgram(ctx, p.folderNext, b.nama, b.dalam, b.rilisProgram, lapor)
		if err != nil {
			return err
		}
		if err := os.Rename(f, tujuan+".baru"); err != nil {
			return err
		}
		baru, v[b.berkas] = append(baru, tujuan), b.versi
	}
	if len(baru) == 0 {
		return nil
	}
	lapor("Menguji azzuranext dan Node di prosesor STB ini")
	if err := p.mesin.UjiNext(ctx); err != nil {
		return err
	}
	for _, b := range baru {
		if err := os.Rename(b+".baru", b); err != nil {
			return err
		}
	}
	isi, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(p.folderNext, "versi.json"), append(isi, '\n'), 0o644)
}

const skripUjiNode = `const s = require('node:http').createServer((_, j) => j.end('ok')).listen(0, '127.0.0.1', async () => {
	const j = await (await fetch('http://127.0.0.1:' + s.address().port)).text();
	console.log('Node ' + process.version + (j === 'ok' ? ' jalan' : ' salah menjawab') + ' di prosesor ini');
	process.exit(j === 'ok' ? 0 : 1);
});`

// ujiNext dijalankan peluncur di kotak pasir aplikasi. Yang dicoba berkas yang baru diunduh kalau ada.
func ujiNext() error {
	b, err := os.ReadFile("/proc/cpuinfo")
	if x := kurangCPU(string(b)); err == nil && x != "" {
		fmt.Println("prosesor ini tidak punya instruksi " + x)
		os.Exit(kodeTakJalan)
	}
	for _, x := range [][]string{{"azzuranext", "--versi"}, {"node", "-e", skripUjiNode}} {
		program := FolderNext + "/" + x[0]
		if _, err := os.Stat(program + ".baru"); err == nil {
			program += ".baru"
		}
		if err := cobaProgram(x[0], program, x[1:]...); err != nil {
			return err
		}
	}
	return nil
}

// kurangCPU menyebut instruksi yang dibutuhkan azzuranext tetapi tidak dimiliki prosesornya, menurut /proc/cpuinfo.
// Raspberry Pi 4, misalnya, juga arm64 tetapi tidak punya aes dan sha2.
func kurangCPU(info string) string {
	_, s, ada := strings.Cut(info, "Features")
	if !ada {
		return ""
	}
	s, _, _ = strings.Cut(s, "\n")
	punya, kurang := strings.Fields(s), []string{}
	for _, x := range []string{"aes", "sha2", "crc32"} {
		if !slices.Contains(punya, x) {
			kurang = append(kurang, x)
		}
	}
	return strings.Join(kurang, ", ")
}

func (p *Panel) opsNext() []*Operasi {
	return []*Operasi{
		{ID: "next_lihat", Judul: "Mesin Next.js", Metode: "GET", Jalur: "/next", Izin: IzinBaca,
			Ket:   "Versi azzuranext dan Node yang menjalankan situs Next.js, ruang yang dipakai, dan aplikasi yang memakainya. usang bernilai true kalau ada versi yang lebih cocok untuk panel ini.",
			Jalan: func(ctx context.Context, a Arg) (any, error) { return p.mesinNext(), nil }},
		{ID: "next_pasang", Judul: "Pasang mesin Next.js", Metode: "POST", Jalur: "/next", Izin: IzinKelola,
			Ket: "Memasang atau memperbarui azzuranext dan Node. Biasanya tidak perlu, karena dipasang sendiri saat situs Next.js pertama diunggah. Situs yang sedang jalan memakai yang baru setelah dimulai ulang. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				return p.tugas.Mulai("Memasang mesin Next.js", 20*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) {
					return beres("Mesin Next.js siap dipakai. Situs yang sedang jalan memakainya setelah dimulai ulang"), p.pasangNext(ctx, lapor)
				})
			}},
		{ID: "next_hapus", Judul: "Hapus mesin Next.js", Metode: "DELETE", Jalur: "/next", Izin: IzinPenuh,
			Ket: "Menghapus azzuranext dan Node untuk mengosongkan ruang. Ditolak kalau masih ada situs Next.js.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				p.kunciBun.Lock()
				defer p.kunciBun.Unlock()
				if m := p.mesinNext(); len(m.Versi) == 0 {
					return nil, galat(404, "mesin Next.js tidak terpasang")
				} else if len(m.Dipakai) > 0 {
					return nil, galat(409, "mesin Next.js masih dipakai %s", strings.Join(m.Dipakai, ", "))
				}
				l, err := os.ReadDir(p.folderNext)
				for _, x := range l {
					err = errorPertama(err, os.RemoveAll(filepath.Join(p.folderNext, x.Name())))
				}
				return beres("Mesin Next.js dihapus"), err
			}},
	}
}

// cekNext menolak setelan yang tidak berlaku untuk situs Next.js.
func (s *SpekAplikasi) cekNext() error {
	switch {
	case s.Jenis != appNext:
		return nil
	case s.GitHub != "":
		return galat(400, "situs Next.js belum bisa dibangun di STB. Build di PC, lalu unggah hasilnya")
	case s.Port == 0:
		return galat(400, "situs Next.js harus punya port")
	}
	return nil
}

// ---- hasil build ----

// cariFolder mencari folder yang cocok sampai empat tingkat ke bawah. Isi folder yang cocok tidak dicari lagi.
func cariFolder(f fs.FS, cocok func(d string) bool) (ada []string) {
	_ = fs.WalkDir(f, ".", func(d string, x fs.DirEntry, err error) error {
		switch {
		case err != nil || !x.IsDir():
			return nil
		case d != "." && folderMilikLain[x.Name()] || strings.Count(d, "/") > 3:
			return fs.SkipDir
		case cocok(d):
			ada = append(ada, d)
			return fs.SkipDir
		}
		return nil
	})
	return ada
}

func adaFolder(f fs.FS, nama string) bool {
	st, err := fs.Stat(f, nama)
	return err == nil && st.IsDir()
}

// folderNext mencari letak situsnya di dalam hasil build: folder yang berisi server.js dan .next/BUILD_ID. Biasanya di
// akar, tetapi di monorepo ada di bawah, misalnya apps/web.
func folderNext(f fs.FS, jalankan string) (string, error) {
	situs := func(d string) bool {
		return adaBerkas(f, path.Join(d, "server.js")) && adaBerkas(f, path.Join(d, ".next/BUILD_ID"))
	}
	if jalankan != "" {
		if d := path.Clean(jalankan); fs.ValidPath(d) && situs(d) {
			return d, nil
		}
		return "", galat(400, "folder %s tidak berisi hasil build Next.js", jalankan)
	}
	ada := cariFolder(f, situs)
	switch {
	case len(ada) == 1:
		return ada[0], nil
	case len(ada) > 1:
		return "", galat(400, "ada %d situs Next.js di arsipnya (%s). Isi kolom Folder situs dengan salah satunya", len(ada), strings.Join(ada, ", "))
	case len(cariFolder(f, func(d string) bool { return adaBerkas(f, path.Join(d, ".next/BUILD_ID")) })) > 0:
		return "", galat(400, "build ini belum standalone. Isi output: 'standalone' di next.config, lalu build ulang")
	}
	return "", galat(400, "tidak ketemu hasil build Next.js. Unggah arsip yang berisi .next/standalone, .next/static, dan public")
}

// susunNext mengembalikan folder di dalam asal yang isinya siap dipindahkan ke folder aplikasi. Next.js menaruh
// .next/static dan public di luar .next/standalone, jadi di arsip yang dibuat dari folder proyek keduanya dimasukkan di sini.
func susunNext(asal, jalankan string) (string, error) {
	f := os.DirFS(asal)
	proyek := cariFolder(f, func(d string) bool { return adaFolder(f, path.Join(d, ".next/standalone")) })
	switch len(proyek) {
	case 0:
		return asal, nil
	case 1:
	default:
		return "", galat(400, "ada %d proyek Next.js di arsipnya (%s). Arsipkan satu saja", len(proyek), strings.Join(proyek, ", "))
	}
	luar := filepath.Join(asal, filepath.FromSlash(proyek[0]))
	akar := filepath.Join(luar, ".next", "standalone")
	sub, err := folderNext(os.DirFS(akar), jalankan)
	if err != nil {
		return "", err
	}
	for _, x := range []string{".next/static", "public", "azzuranext.json"} {
		a, b := filepath.Join(luar, filepath.FromSlash(x)), filepath.Join(akar, filepath.FromSlash(sub), filepath.FromSlash(x))
		if _, err := os.Lstat(a); err != nil {
			continue
		}
		if err := errorPertama(os.RemoveAll(b), os.MkdirAll(filepath.Dir(b), 0o755), os.Rename(a, b)); err != nil {
			return "", err
		}
	}
	return akar, nil
}

// periksaNext mencari yang sering tertinggal saat mengarsipkan, supaya ketahuan sebelum situsnya diganti.
func periksaNext(f fs.FS, sub string) error {
	if !adaBerkas(f, path.Join(sub, "node_modules/next/package.json")) && !adaBerkas(f, "node_modules/next/package.json") {
		return galat(400, "paket next tidak ada di arsipnya. Folder node_modules di dalam .next/standalone harus ikut")
	}
	var x struct{ Config struct{ AssetPrefix string } }
	if b, err := fs.ReadFile(f, path.Join(sub, ".next/required-server-files.json")); err == nil {
		_ = json.Unmarshal(b, &x)
	}
	if x.Config.AssetPrefix == "" && !adaFolder(f, path.Join(sub, ".next/static")) {
		return galat(400, "folder .next/static tidak ada, jadi halamannya akan tampil tanpa gaya dan skrip. Arsipkan juga folder itu")
	}
	return nil
}

// siapkanNext membuka unggahan kalau ada, memeriksa hasil build-nya, dan melengkapi yang kurang. Situs yang sedang jalan
// tidak disentuh sampai langkah terakhir, saat hasil build yang lama dan yang baru bertukar tempat.
func siapkanNext(ctx context.Context, s SpekAplikasi, folder string, lapor func(string, ...any)) (HasilSiap, error) {
	h, dulu := HasilSiap{Jenis: appNext}, bacaHasil(folder)
	// Folder aplikasi yang dihapus bisa dipakai lagi oleh situs lain yang memakai nama itu.
	milik := dulu.Jenis == appNext && !dulu.Sisa
	lengkapi := func(akar string) (err error) {
		f := os.DirFS(akar)
		if h.Berkas, err = folderNext(f, s.Jalankan); err != nil {
			return err
		}
		if err := periksaNext(f, h.Berkas); err != nil {
			return err
		}
		b, _ := fs.ReadFile(f, path.Join(h.Berkas, ".next/BUILD_ID"))
		h.Build = potong(strings.TrimSpace(string(b)), 60)
		h.Catatan = lengkapiSharp(ctx, akar, h.Berkas, lapor)
		return nil
	}
	arsip := filepath.Join(folder, filepath.FromSlash(berkasUnggahan))
	if _, err := os.Stat(arsip); err != nil {
		h.Sisa = !milik
		if err := lengkapi(folder); err != nil {
			return h, err
		}
	} else {
		lapor("Membuka berkas unggahan")
		n, err := bukaArsip(arsip, folder, func(asal string) (string, error) {
			akar, err := susunNext(asal, s.Jalankan)
			if err != nil {
				return "", err
			}
			if err := lengkapi(akar); err != nil {
				return "", err
			}
			if err := sisihkanLama(folder, h.Berkas); err != nil {
				return "", err
			}
			if milik {
				bawaSimpanan(folder, filepath.Join(akar, filepath.FromSlash(h.Berkas)))
			}
			return akar, nil
		})
		_ = os.Remove(arsip)
		if err != nil {
			return h, err
		}
		lapor("%d berkas dibuka", n)
	}
	lapor("Situs siap dijalankan, build %s", h.Build)
	return h, nil
}

// sisihkanLama memindahkan hasil build sebelumnya, supaya tidak bercampur dengan yang baru dan tidak menumpuk di microSD.
// Berkas lain di folder aplikasi, misalnya azzuranext.json, dibiarkan.
func sisihkanLama(folder, sub string) error {
	lama := filepath.Join(folder, filepath.FromSlash(folderLama))
	if err := errorPertama(os.RemoveAll(lama), os.MkdirAll(lama, 0o755)); err != nil {
		return err
	}
	di, n := []string{".", sub}, 0
	if h := bacaHasil(folder); h.Jenis == appNext && fs.ValidPath(h.Berkas) {
		di = append(di, h.Berkas)
	}
	for _, d := range di {
		for _, x := range []string{"node_modules", ".next", "server.js"} {
			err := os.Rename(filepath.Join(folder, filepath.FromSlash(d), x), filepath.Join(lama, strconv.Itoa(n)))
			if n++; err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

// bawaSimpanan memindahkan simpanan azzuranext ke hasil build yang baru. Gambar di sana masih berlaku, dan halamannya masih
// cukup untuk bot, jadi tidak semuanya disusun lagi.
func bawaSimpanan(folder, situs string) {
	if len(nomorSama(folder, situs)) > 0 {
		return
	}
	l, _ := fs.Glob(os.DirFS(filepath.Join(folder, filepath.FromSlash(folderLama))), "*/cache/azzuranext")
	for _, x := range l {
		a, b := filepath.Join(folder, filepath.FromSlash(folderLama), filepath.FromSlash(x)), filepath.Join(situs, ".next", "cache", "azzuranext")
		// Kalau gagal, situsnya hanya mulai dari simpanan kosong.
		if errorPertama(os.RemoveAll(b), os.MkdirAll(filepath.Dir(b), 0o755), os.Rename(a, b)) == nil {
			return
		}
	}
}

// nomorSama mencari BUILD_ID di hasil build yang baru saja diganti yang isinya sama dengan nomor yang sekarang. azzuranext
// mengenali build dari nomornya, jadi halaman lama akan dikira milik build ini.
func nomorSama(folder, situs string) (sama []string) {
	kini, _ := os.ReadFile(filepath.Join(situs, ".next", "BUILD_ID"))
	lama := filepath.Join(folder, filepath.FromSlash(folderLama))
	l, _ := fs.Glob(os.DirFS(lama), "*/BUILD_ID")
	for _, x := range l {
		x = filepath.Join(lama, filepath.FromSlash(x))
		if dulu, err := os.ReadFile(x); err == nil && bytes.Equal(bytes.TrimSpace(dulu), bytes.TrimSpace(kini)) {
			sama = append(sama, x)
		}
	}
	return sama
}

// buangBasi dipanggil tepat sebelum azzuranext dijalankan. Selama build ditukar, pelayan lama masih melayani dan bisa menyimpan
// halamannya di folder yang baru. Hasil build yang lama baru dihapus buangLama sesudah ini, jadi keadaan itu masih terlihat.
// Nomornya dibuang di sini, supaya simpanannya tidak dikosongkan lagi setiap menyala kalau buangLama tidak sempat jalan.
func buangBasi(folder, situs string) {
	if l := nomorSama(folder, situs); len(l) > 0 && os.RemoveAll(filepath.Join(situs, ".next", "cache", "azzuranext")) == nil {
		for _, x := range l {
			_ = os.Remove(x)
		}
	}
}

// buangLama menghapus hasil build sebelumnya. Dikerjakan setelah situsnya menyala lagi, karena isinya bisa puluhan ribu berkas.
func (p *Panel) buangLama(nama string) {
	if r, err := p.akarApp(nama); err == nil {
		_ = r.RemoveAll(folderLama)
		r.Close()
	}
}

// ---- sharp ----

var polaVersiNpm = regexp.MustCompile(`^\d{1,3}\.\d{1,4}\.\d{1,4}$`)

// paketSharp adalah bagian sharp yang berisi program untuk prosesor ini.
func paketSharp() [2]string {
	cpu := strings.Replace(runtime.GOARCH, "amd64", "x64", 1)
	return [2]string{"@img/sharp-libvips-linux-" + cpu, "@img/sharp-linux-" + cpu}
}

const catatanSharp = "Pengolah gambar (sharp) untuk prosesor STB belum ada, jadi gambar next/image tidak tampil. Sambungkan STB ke internet, lalu tekan Pasang ulang."

// lengkapiSharp menambah pengolah gambar untuk prosesor ini. Build di PC hanya membawa sharp untuk prosesor PC itu, dan tanpa
// pasangannya semua gambar next/image gagal. Versinya mengikuti paket sharp yang ada, jadi sama dengan yang dipakai saat build.
func lengkapiSharp(ctx context.Context, akar, sub string, lapor func(string, ...any)) (catatan string) {
	ctx, batal := context.WithTimeout(ctx, 5*time.Minute)
	defer batal()
	f := os.DirFS(akar)
	// npm dan yarn menaruh paket langsung di node_modules, sedangkan pnpm di node_modules/.pnpm.
	cari := func(nama string) []string {
		out := []string{}
		for _, x := range []string{"node_modules/" + nama, path.Join(sub, "node_modules", nama), "node_modules/.pnpm/" + strings.ReplaceAll(nama, "/", "+") + "@*/node_modules/" + nama} {
			l, _ := fs.Glob(f, x+"/package.json")
			out = append(out, l...)
		}
		return out
	}
	l := cari("sharp")
	if len(l) == 0 {
		return ""
	}
	var x paketJSON
	b, _ := fs.ReadFile(f, l[0])
	_ = json.Unmarshal(b, &x)
	for _, nama := range paketSharp() {
		if len(cari(nama)) > 0 {
			continue
		}
		versi := x.OptionalDependencies[nama]
		if !polaVersiNpm.MatchString(versi) {
			return catatanSharp
		}
		lapor("Melengkapi pengolah gambar: %s %s", nama, versi)
		if err := unduhPaketNpm(ctx, nama, versi, filepath.Join(akar, "node_modules", filepath.FromSlash(nama))); err != nil {
			lapor("%v", err)
			return catatanSharp
		}
	}
	return ""
}

// unduhPaketNpm membuka satu paket npm di folder tujuan, setelah sidik jarinya cocok.
func unduhPaketNpm(ctx context.Context, nama, versi, tujuan string) error {
	alamat, cap, err := distNpm(ctx, nama, versi)
	if err != nil {
		return err
	}
	resp, err := ambilHTTP(ctx, alamat, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	baru := tujuan + ".baru"
	defer os.RemoveAll(baru)
	h := sha512.New()
	isi := io.TeeReader(io.LimitReader(resp.Body, 100<<20), h)
	if _, err := bukaTar(isi, "", baru, nil); err != nil {
		return err
	}
	if _, err := io.Copy(io.Discard, isi); err != nil {
		return galat(502, "unduhan %s terputus: %v", nama, err)
	}
	if "sha512-"+base64.StdEncoding.EncodeToString(h.Sum(nil)) != cap {
		return galat(502, "unduhan %s rusak, sidik jarinya tidak cocok", nama)
	}
	return errorPertama(os.RemoveAll(filepath.Join(baru, folderKerja)), os.RemoveAll(tujuan), os.Rename(baru, tujuan))
}
