package main

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"io/fs"
	"path"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Aplikasi Bun berjalan langsung sebagai layanan systemd, tanpa container, supaya hemat RAM.
// Kodenya ada di FolderAplikasi/<nama>, dan tiap versi Bun ada di FolderBun/<versi>/bun.
const (
	FolderAplikasi = "/srv/aplikasi"
	FolderBun      = "/opt/azzurapanel/bun"
	folderKerja    = ".azzura" // milik panel di dalam folder aplikasi: unggahan, cache, dan hasil kompilasi
	berkasAOT      = folderKerja + "/aplikasi.aot"
	berkasHasil    = folderKerja + "/hasil.json"
	berkasUnggahan = folderKerja + "/unggahan"
	berkasCatatan  = folderKerja + "/siap.log"
	tandaAmbil     = folderKerja + "/ambil"
)

var (
	polaAplikasi = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)
	polaVersiBun = regexp.MustCompile(`^\d{1,2}\.\d{1,3}\.\d{1,3}$`)
	polaJalankan = regexp.MustCompile(`^(?:\.|[A-Za-z0-9@_][A-Za-z0-9@_./:-]{0,199})$`)
	polaGitHub   = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9][A-Za-z0-9-]{0,38})/([A-Za-z0-9._-]{1,100}?)(?:\.git)?/?(?:/tree/([A-Za-z0-9][A-Za-z0-9._/-]{0,199}))?$`)
	akhiranKode  = regexp.MustCompile(`\.(?:[cm]?[jt]s|[jt]sx)$`)
)

// SpekAplikasi adalah setelan satu aplikasi. Disimpan di folder data panel, hanya bisa dibaca root.
type SpekAplikasi struct {
	Nama       string            `json:"nama"`
	Jenis      string            `json:"jenis,omitempty"` // kosong: kode yang dijalankan Bun. appBiner: program jadi. appNext: situs Next.js. appGo: kode Go yang dibangun di STB. appPHP: situs PHP
	Bun        string            `json:"bun"`
	PHP        string            `json:"php,omitempty"`            // seri PHP, misalnya 8.3
	Pekerja    int               `json:"pekerja,omitempty"`        // permintaan PHP yang dikerjakan bersamaan
	Tanpa      []string          `json:"tanpa_ekstensi,omitempty"` // ekstensi PHP yang tidak dimuat. Kosong: semuanya dimuat
	Port       int               `json:"port"`
	Jalankan   string            `json:"jalankan"` // berkas seperti index.ts, nama skrip di package.json, programnya, folder situs Next.js, folder package main, atau folder web PHP. Kosong: dicari sendiri
	Env        map[string]string `json:"env"`
	MemoriMB   int               `json:"memori_mb"`
	Kompilasi  bool              `json:"kompilasi"`
	Otomatis   bool              `json:"otomatis"`
	GitHub     string            `json:"github,omitempty"`
	Dibuat     time.Time         `json:"dibuat"`
	Diperbarui time.Time         `json:"diperbarui"`
}

type paketJSON struct {
	Main, Module                                        string
	Scripts                                             map[string]string
	Dependencies, DevDependencies, OptionalDependencies map[string]string
	Workspaces                                          any
}

func bacaPaket(f fs.FS) (p paketJSON, ada bool, err error) {
	b, err := fs.ReadFile(f, "package.json")
	if err != nil {
		return p, false, nil
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return p, true, galat(400, "package.json tidak terbaca: %v", err)
	}
	return p, true, nil
}

func (p paketJSON) butuhPasang() bool {
	return len(p.Dependencies)+len(p.DevDependencies)+len(p.OptionalDependencies) > 0 || p.Workspaces != nil
}

var berkasUmum = []string{"index.ts", "index.js", "server.ts", "server.js", "src/index.ts", "src/server.ts", "src/index.js", "src/server.js", "app.ts", "app.js", "main.ts", "main.js", "index.tsx", "src/index.tsx"}

func adaBerkas(f fs.FS, nama string) bool {
	st, err := fs.Stat(f, nama)
	return err == nil && st.Mode().IsRegular()
}

// caraJalan menentukan berkas utama beserta argumennya, atau nama skrip package.json yang harus lewat "bun run".
// Skrip sederhana seperti "bun src/index.ts" dijalankan langsung, karena lewat "bun run" ada satu proses tambahan yang ikut memakan RAM.
func caraJalan(f fs.FS, jalankan string) (berkas string, arg []string, skrip string, err error) {
	p, _, err := bacaPaket(f)
	if err != nil {
		return "", nil, "", err
	}
	if jalankan == "" {
		switch {
		case p.Scripts["start"] != "":
			jalankan = "start"
		case p.Module != "" && adaBerkas(f, path.Clean(p.Module)):
			jalankan = path.Clean(p.Module)
		case p.Main != "" && adaBerkas(f, path.Clean(p.Main)):
			jalankan = path.Clean(p.Main)
		default:
			for _, b := range berkasUmum {
				if adaBerkas(f, b) {
					jalankan = b
					break
				}
			}
		}
		if jalankan == "" {
			return "", nil, "", galat(400, "tidak ketemu berkas yang harus dijalankan. Isi kolom Jalankan, misalnya index.ts atau nama skrip di package.json")
		}
	}
	isi := p.Scripts[jalankan]
	if isi == "" {
		b := path.Clean(jalankan)
		if !akhiranKode.MatchString(b) || !fs.ValidPath(b) {
			return "", nil, "", galat(400, "%q bukan berkas JavaScript atau TypeScript, dan bukan nama skrip di package.json", jalankan)
		}
		if !adaBerkas(f, b) {
			return "", nil, "", galat(400, "berkas %s tidak ada di folder aplikasi", b)
		}
		return b, nil, "", nil
	}
	if k := strings.Fields(isi); !strings.ContainsAny(isi, "$&|;<>()'\"`*?\\=#~{}[]!") && len(k) >= 2 && (k[0] == "bun" || k[0] == "node") {
		if k = k[1:]; k[0] == "run" && len(k) > 1 {
			k = k[1:]
		}
		if b := path.Clean(k[0]); akhiranKode.MatchString(b) && fs.ValidPath(b) && adaBerkas(f, b) {
			return b, k[1:], "", nil
		}
	}
	return "", nil, jalankan, nil
}

// appBiner: aplikasinya program jadi (ELF) yang dibangun di luar STB, misalnya dari Rust, Go, atau C.
// Panel menjalankannya langsung di kotak pasir yang sama dengan aplikasi Bun, tanpa Bun dan tanpa langkah pasang.
const appBiner = "biner"

// mesinELF adalah nomor prosesor di kepala berkas ELF untuk tiap sasaran Go.
var mesinELF = map[string]uint16{"arm64": 183, "amd64": 62, "arm": 40, "386": 3, "riscv64": 243}

// cekELF menolak berkas yang bukan program Linux 64 bit untuk prosesor ini, supaya galatnya jelas saat dipasang
// dan bukan "Exec format error" saat dijalankan. Tautan tidak diikuti.
func cekELF(f fs.FS, nama string) error {
	st, err := fs.Lstat(f, nama)
	if err != nil || !st.Mode().IsRegular() {
		return galat(400, "program %s tidak ada di folder aplikasi", nama)
	}
	b, err := f.Open(nama)
	if err != nil {
		return err
	}
	defer b.Close()
	var k [20]byte
	if _, err := io.ReadFull(b, k[:]); err != nil || string(k[:4]) != "\x7fELF" {
		return galat(400, "%s bukan program Linux (ELF)", nama)
	}
	if k[4] != 2 || k[5] != 1 || binary.LittleEndian.Uint16(k[18:]) != mesinELF[runtime.GOARCH] {
		return galat(400, "program %s dibangun untuk prosesor lain. Bangun untuk Linux %s", nama, runtime.GOARCH)
	}
	return nil
}

// programBiner menentukan program yang dijalankan aplikasi berjenis biner: isian Jalankan, atau satu-satunya
// program di akar folder aplikasi.
func programBiner(f fs.FS, jalankan string) (string, error) {
	if jalankan != "" {
		b := path.Clean(jalankan)
		if !fs.ValidPath(b) {
			return "", galat(400, "%q bukan nama berkas di dalam folder aplikasi", jalankan)
		}
		return b, cekELF(f, b)
	}
	isi, err := fs.ReadDir(f, ".")
	if err != nil {
		return "", err
	}
	var ada []string
	for _, x := range isi {
		if x.Type().IsRegular() && cekELF(f, x.Name()) == nil {
			ada = append(ada, x.Name())
		}
	}
	switch len(ada) {
	case 0:
		return "", galat(400, "tidak ketemu program untuk Linux %s di folder aplikasi. Unggah arsip yang berisi programnya, atau isi kolom Jalankan", runtime.GOARCH)
	case 1:
		return ada[0], nil
	}
	return "", galat(400, "ada %d program di folder aplikasi (%s). Isi kolom Jalankan dengan salah satunya", len(ada), strings.Join(ada, ", "))
}

// bandingVersi mengurutkan versi seperti 1.4.10 dan 1.5.0. Hasilnya negatif kalau a lebih lama dari b.
func bandingVersi(a, b string) int {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(x) || i < len(y); i++ {
		var m, n int
		if i < len(x) {
			m, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			n, _ = strconv.Atoi(y[i])
		}
		if m != n {
			return m - n
		}
	}
	return 0
}

// bisaKompilasi: "bun compile" dan mode berbagi satu Bun baru ada sejak versi 1.5.
func bisaKompilasi(versi string) bool { return bandingVersi(versi, "1.5.0") >= 0 }
