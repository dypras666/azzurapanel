package main

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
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
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Peluncur dijalankan systemd sebagai pengguna azzura-app, di dalam kotak pasir yang hanya melihat folder aplikasinya sendiri.
// Mode "jalan" membaca setelan lalu berganti menjadi Bun, azzuranext, azzuraphp, atau programnya, jadi tidak ada proses panel
// yang tertinggal di RAM. Mode "siap" mengambil kode, memasang paket, membangun, dan mengompilasi. Mode "perintah" menjalankan
// satu perintah di folder aplikasi PHP. Mode "uji" mencoba satu versi Bun atau PHP, atau mesin Next.js.
func luncurkan(mode, nama string) error {
	switch mode {
	case "uji":
		if nama == appNext {
			return ujiNext()
		}
		if seri, ok := strings.CutPrefix(nama, appPHP+"-"); ok {
			return ujiPHP(seri)
		}
		return ujiBun(nama)
	case "plugin":
		return luncurkanPlugin(nama)
	}
	b, err := os.ReadFile(filepath.Join(os.Getenv("CREDENTIALS_DIRECTORY"), "spek"))
	if err != nil {
		return fmt.Errorf("setelan aplikasi tidak terbaca, perintah ini hanya untuk dipakai systemd: %w", err)
	}
	var s SpekAplikasi
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	if s.Nama != nama || (s.Jenis == "" && !polaVersiBun.MatchString(s.Bun)) {
		return fmt.Errorf("setelan aplikasi %q tidak cocok", nama)
	}
	folder := FolderAplikasi + "/" + nama
	if err := os.Chdir(folder); err != nil {
		return err
	}
	bun, env := FolderBun+"/"+s.Bun+"/bun", envAplikasi(s, folder)
	if mode == "siap" {
		// Kemajuan ditulis ke berkas, lalu dibaca panel. Lebih ringan daripada menyalakan pembaca journal.
		if err := os.MkdirAll(folderKerja, 0o755); err != nil {
			return err
		}
		catatan, err := os.Create(berkasCatatan)
		if err != nil {
			return err
		}
		defer catatan.Close()
		if err := siapkanAplikasi(s, folder, bun, env, catatan); err != nil {
			tutupCatatan(catatan, "GAGAL: "+err.Error())
			return err
		}
		return nil
	}
	if mode == "perintah" {
		return luncurkanPerintah(folder, env)
	}
	switch s.Jenis {
	case appBiner:
		program, err := programBiner(os.DirFS(folder), s.Jalankan)
		if err != nil {
			return err
		}
		return fmt.Errorf("menjalankan %s: %w", program, gantiProses(folder+"/"+program, []string{program}, env))
	case appGo:
		return fmt.Errorf("menjalankan %s: %w", nama, gantiProses(folder+"/"+berkasProgram, []string{nama}, env))
	case appNext:
		situs, err := folderNext(os.DirFS(folder), s.Jalankan)
		if err != nil {
			return err
		}
		buangBasi(folder, path.Join(folder, situs))
		return fmt.Errorf("menjalankan azzuranext: %w", gantiProses(FolderNext+"/azzuranext", []string{"azzuranext", path.Join(folder, situs)}, env))
	case appPHP:
		web, err := folderWebPHP(os.DirFS(folder), s.Jalankan)
		if err != nil {
			return err
		}
		mesin := FolderPHP + "/" + s.PHP
		return fmt.Errorf("menjalankan PHP %s: %w", s.PHP, gantiProses(mesin+"/bin/azzuraphp", append([]string{"azzuraphp"}, argPHP(s, folder, web, mesin)...), env))
	}
	arg, err := argJalan(s, folder)
	if err != nil {
		return err
	}
	return fmt.Errorf("menjalankan Bun %s: %w", s.Bun, gantiProses(bun, append([]string{"bun"}, arg...), env))
}

// kodeTakJalan dipakai mode "uji" kalau programnya memakai perintah yang tidak dimiliki prosesor STB.
const kodeTakJalan = 64

// ujiBun menjalankan satu versi Bun sebentar: SQLite, kompilasi cepat, enkripsi, dan server HTTP.
func ujiBun(versi string) error {
	if !polaVersiBun.MatchString(versi) {
		return errors.New("versi Bun tidak sah")
	}
	return cobaProgram("Bun "+versi, FolderBun+"/"+versi+"/bun", "-e", skripUjiBun)
}

func cobaProgram(nama, program string, arg ...string) error {
	c := exec.Command(program, arg...)
	c.Env = []string{"PATH=/usr/bin:/bin", "HOME=/tmp", "LANG=C.UTF-8", "DO_NOT_TRACK=1", "NO_COLOR=1"}
	c.Dir, c.Stdout, c.Stderr = "/tmp", os.Stdout, os.Stderr
	err := c.Run()
	if x := (*exec.ExitError)(nil); errors.As(err, &x) {
		if w, ok := x.Sys().(interface{ Signal() syscall.Signal }); ok && w.Signal() == sinyalTakDikenal {
			fmt.Println("prosesor ini tidak mengenal perintah yang dipakai " + nama)
			os.Exit(kodeTakJalan)
		}
	}
	return err
}

func envAplikasi(s SpekAplikasi, folder string) []string {
	kerja := folder + "/" + folderKerja
	m := map[string]string{
		"PATH": FolderBun + "/" + s.Bun + ":/usr/local/bin:/usr/bin:/bin", "HOME": kerja + "/rumah", "LANG": "C.UTF-8", "NODE_ENV": "production", "NO_COLOR": "1", "DO_NOT_TRACK": "1",
		// Cache dan berkas sementara ikut di folder aplikasi: hemat RAM, karena /tmp di STB ada di memori.
		"BUN_INSTALL_CACHE_DIR": kerja + "/cache", "BUN_RUNTIME_TRANSPILER_CACHE_PATH": kerja + "/transpil", "TMPDIR": kerja + "/tmp",
	}
	if tz := os.Getenv("TZ"); tz != "" {
		m["TZ"] = tz
	}
	switch s.Jenis {
	case appBiner, appGo:
		m["PATH"] = "/usr/local/bin:/usr/bin:/bin"
		hematGo(m, s.MemoriMB)
	case appNext:
		m["PATH"] = FolderNext + ":/usr/local/bin:/usr/bin:/bin" // azzuranext mencari Node di sini
	case appPHP:
		m["PATH"] = FolderPHP + "/" + s.PHP + ":/usr/local/bin:/usr/bin:/bin" // perintah php untuk skrip yang memanggilnya
		m[tanpaPHP] = strings.Join(s.Tanpa, ",")
		// Laravel membaca dua nama ini. Tanpa itu, tabelnya dibuat di SQLite tanpa pemberitahuan.
		if u := s.Env["DATABASE_URL"]; strings.HasPrefix(u, "mysql://") {
			m["DB_CONNECTION"], m["DB_URL"] = "mysql", u
		}
	}
	for k, v := range s.Env {
		m[k] = v
	}
	if s.Port > 0 {
		m["PORT"] = strconv.Itoa(s.Port) // panel membuka tautan ke port ini, jadi harus sama
	}
	out := make([]string, 0, len(m))
	for k, v := range m {
		out = append(out, k+"="+v)
	}
	sort.Strings(out)
	return out
}

// HasilSiap dicatat peluncur supaya panel tahu cara aplikasi dijalankan.
type HasilSiap struct {
	Jenis     string `json:"jenis,omitempty"`
	Bun       string `json:"bun"`
	Berkas    string `json:"berkas,omitempty"`
	Kompilasi bool   `json:"kompilasi"`
	Build     string `json:"build,omitempty"` // nomor build Next.js
	Sisa      bool   `json:"sisa,omitempty"`  // hasil build itu sudah ada di foldernya, bukan diunggah ke aplikasi ini
	Catatan   string `json:"catatan,omitempty"`
}

// terpasang: kodenya sudah pernah disiapkan, jadi boleh dinyalakan.
func (h HasilSiap) terpasang() bool { return h.Bun != "" || h.Jenis != "" }

func bacaHasil(folder string) (h HasilSiap) {
	b, err := os.ReadFile(filepath.Join(folder, filepath.FromSlash(berkasHasil)))
	if err == nil {
		_ = json.Unmarshal(b, &h)
	}
	return h
}

func argJalan(s SpekAplikasi, folder string) ([]string, error) {
	berkas, sisa, skrip, err := caraJalan(os.DirFS(folder), s.Jalankan)
	if err != nil {
		return nil, err
	}
	if skrip != "" {
		return []string{"--bun", "run", "--silent", skrip}, nil
	}
	// Hasil kompilasi hanya sah untuk versi Bun dan berkas yang sama.
	if h := bacaHasil(folder); s.Kompilasi && h.Kompilasi && h.Bun == s.Bun && h.Berkas == berkas {
		return append([]string{"--aot-program-file", berkasAOT}, sisa...), nil
	}
	return append([]string{berkas}, sisa...), nil
}

func siapkanAplikasi(s SpekAplikasi, folder, bun string, env []string, catatan *os.File) error {
	lapor := func(f string, a ...any) { fmt.Fprintf(catatan, f+"\n", a...) }
	for _, d := range []string{"rumah", "tmp"} {
		if err := os.MkdirAll(folderKerja+"/"+d, 0o755); err != nil {
			return err
		}
	}
	if s.Jenis == appNext {
		h, err := siapkanNext(context.Background(), s, folder, lapor)
		if err != nil {
			return err
		}
		_ = os.Remove(berkasAOT)
		b, _ := json.Marshal(h)
		return os.WriteFile(berkasHasil, b, 0o644)
	}
	var susun susunan
	if s.Jenis == appGo {
		susun = susunGo(folder)
	} else {
		_ = os.Remove(berkasProgram)
	}
	ikut := vendorIkut(folder)
	if _, err := os.Stat(berkasUnggahan); err == nil {
		lapor("Membuka berkas unggahan")
		n, err := bukaArsip(berkasUnggahan, folder, susun)
		_ = os.Remove(berkasUnggahan)
		if err != nil {
			return err
		}
		lapor("%d berkas dibuka", n)
	} else if _, err := os.Stat(tandaAmbil); err == nil && s.GitHub != "" {
		lapor("Mengambil kode dari %s", s.GitHub)
		n, err := ambilGitHub(s.GitHub, folder, susun)
		if err != nil {
			return err
		}
		lapor("%d berkas dibuka", n)
		_ = os.Remove(tandaAmbil)
	}
	if s.Jenis == appGo {
		h, err := pembangunGo{program: FolderGo + "/alat/bin/go", simpanan: FolderGo + "/simpanan", tmp: "/tmp", folder: folder, catatan: catatan}.siapkan(s.Jalankan)
		if err != nil {
			return err
		}
		_ = os.Remove(berkasAOT)
		b, _ := json.Marshal(h)
		return os.WriteFile(berkasHasil, b, 0o644)
	}
	if s.Jenis == appBiner {
		program, err := programBiner(os.DirFS(folder), s.Jalankan)
		if err != nil {
			return err
		}
		if err := bolehJalan(program); err != nil {
			return err
		}
		lapor("Program %s siap dijalankan", program)
		_ = os.Remove(berkasAOT)
		b, _ := json.Marshal(HasilSiap{Jenis: appBiner, Berkas: program})
		return os.WriteFile(berkasHasil, b, 0o644)
	}
	if s.Jenis == appPHP {
		h, err := siapkanPHP(s, folder, ikut(), lapor, luncurkanComposer(FolderPHP+"/"+s.PHP, folder+"/"+folderKerja, env, catatan))
		if err != nil {
			return err
		}
		_ = os.Remove(berkasAOT)
		b, _ := json.Marshal(h)
		return os.WriteFile(berkasHasil, b, 0o644)
	}
	jalan := func(ket string, arg ...string) error {
		lapor("%s", ket)
		c := exec.Command(bun, arg...)
		c.Env, c.Stdout, c.Stderr = env, catatan, catatan
		if err := c.Run(); err != nil {
			return fmt.Errorf("%s gagal: %w", strings.ToLower(ket[:1])+ket[1:], err)
		}
		return nil
	}
	p, _, err := bacaPaket(os.DirFS(folder))
	if err != nil {
		return err
	}
	if p.butuhPasang() {
		arg := []string{"install", "--no-progress", "--no-summary"}
		if p.Scripts["build"] == "" {
			arg = append(arg, "--omit=dev") // paket pengembangan hanya dibutuhkan kalau ada langkah build
		}
		for _, k := range []string{"bun.lock", "bun.lockb"} {
			if _, err := os.Stat(k); err == nil {
				arg = append(arg, "--frozen-lockfile")
				break
			}
		}
		err := jalan("Memasang paket", arg...)
		// Isi cache sudah tertaut ke node_modules, jadi cache-nya tidak perlu disimpan dua kali.
		_ = os.RemoveAll(folderKerja + "/cache")
		if err != nil {
			return err
		}
	}
	if p.Scripts["build"] != "" {
		if err := jalan("Membangun aplikasi", "--bun", "run", "build"); err != nil {
			return err
		}
	}
	berkas, _, skrip, err := caraJalan(os.DirFS(folder), s.Jalankan)
	if err != nil {
		return err
	}
	h := HasilSiap{Bun: s.Bun, Berkas: berkas}
	if s.Kompilasi {
		switch {
		case !bisaKompilasi(s.Bun):
			h.Catatan = "Kompilasi butuh Bun 1.5 atau lebih baru, jadi dijalankan dengan cara biasa."
		case skrip != "":
			h.Catatan = "Skrip " + skrip + " tidak bisa dikompilasi, jadi dijalankan dengan cara biasa. Isi kolom Jalankan dengan nama berkas kalau mau dikompilasi."
		default:
			if err := jalan("Mengompilasi "+berkas, "compile", "--no-compile-runtime", "--outfile", berkasAOT+".baru.aot", "./"+berkas); err != nil {
				h.Catatan = "Kompilasi gagal, jadi dijalankan dengan cara biasa. Penyebabnya ada di catatan pemasangan."
				lapor("%s", h.Catatan)
			} else if err := os.Rename(berkasAOT+".baru.aot", berkasAOT); err != nil {
				return err
			} else {
				h.Kompilasi = true
			}
		}
	}
	if !h.Kompilasi {
		_ = os.Remove(berkasAOT)
	}
	b, _ := json.Marshal(h)
	_ = os.RemoveAll(folderKerja + "/tmp")
	_ = os.Mkdir(folderKerja+"/tmp", 0o755)
	return os.WriteFile(berkasHasil, b, 0o644)
}

// bolehJalan memberi izin jalan pada program, karena arsip zip dari Windows tidak membawanya. Berkas yang ditulis
// lewat panel dimiliki root, jadi izinnya tidak bisa diubah dari sini: berkas itu disalin menjadi berkas baru.
func bolehJalan(program string) error {
	st, err := os.Stat(program)
	if err != nil || st.Mode().Perm()&0o111 == 0o111 {
		return err
	}
	if os.Chmod(program, 0o755) == nil {
		return nil
	}
	asal, err := os.Open(program)
	if err != nil {
		return err
	}
	defer asal.Close()
	baru, err := os.OpenFile(program+".baru", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(baru, asal)
	if e := baru.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(program+".baru", program)
	}
	if err != nil {
		_ = os.Remove(program + ".baru")
	}
	return err
}

// ---- mengambil kode ----

const (
	maksIsiArsip    = 2 << 30 // situs berita Next.js dengan belasan ribu tulisan sudah hampir 1 GB
	maksBerkasArsip = 100000
)

var alamatCodeload = "https://codeload.github.com" // diganti di uji

const maksRuasGitHub = 12

// ambilGitHub mengambil kode dari repositori, cabang, atau satu folder di dalamnya. Alamat .../tree/a/b/c tidak
// menunjukkan batas nama cabang dan foldernya, jadi dicoba dari nama cabang terpanjang. Hasilnya pasti, karena git
// melarang cabang a dan a/b ada bersamaan.
func ambilGitHub(alamat, folder string, susun susunan) (int, error) {
	m := polaGitHub.FindStringSubmatch(alamat)
	if m == nil {
		return 0, galat(400, "alamat GitHub tidak sah")
	}
	cabang, sub := strings.Trim(m[3], "/"), ""
	if cabang == "" {
		cabang = "HEAD"
	}
	if !fs.ValidPath(cabang) || strings.Count(cabang, "/") >= maksRuasGitHub {
		return 0, galat(400, "alamat cabang atau folder GitHub tidak sah")
	}
	ctx, batal := context.WithTimeout(context.Background(), 15*time.Minute)
	defer batal()
	for {
		r, err := http.NewRequestWithContext(ctx, "GET", alamatCodeload+"/"+m[1]+"/"+m[2]+"/tar.gz/"+cabang, nil)
		if err != nil {
			return 0, err
		}
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			return 0, fmt.Errorf("GitHub tidak bisa dihubungi: %w", err)
		}
		if resp.StatusCode == 200 {
			defer resp.Body.Close()
			return bukaTar(resp.Body, sub, folder, susun)
		}
		resp.Body.Close()
		i := strings.LastIndexByte(cabang, '/')
		if resp.StatusCode != 404 || i < 0 {
			return 0, fmt.Errorf("GitHub menjawab kode %d. Pastikan alamatnya benar dan repositorinya terbuka untuk umum", resp.StatusCode)
		}
		cabang, sub = cabang[:i], path.Join(cabang[i+1:], sub)
	}
}

// penulisArsip menulis isi arsip ke folder aplikasi. Nama yang mencoba keluar dari folder itu ditolak.
type penulisArsip struct {
	r      *os.Root
	jumlah int
	ukuran int64
	tautan bool // tautan di dalam arsip ikut dibuat
}

func namaArsip(s string) (string, error) {
	s = strings.ReplaceAll(s, `\`, "/")
	if strings.HasPrefix(s, "/") || strings.ContainsRune(s, 0) {
		return "", galat(400, "arsip berisi nama yang tidak aman: %q", potong(s, 80))
	}
	for _, k := range strings.Split(s, "/") {
		if k == ".." {
			return "", galat(400, "arsip berisi nama yang tidak aman: %q", potong(s, 80))
		}
	}
	return path.Clean(s), nil
}

// tempat menyiapkan folder untuk satu berkas dan membuang berkas lama yang bernama sama.
func (w *penulisArsip) tempat(nama string) error {
	if w.jumlah++; w.jumlah > maksBerkasArsip {
		return galat(413, "arsip berisi lebih dari %d berkas", maksBerkasArsip)
	}
	if d := path.Dir(nama); d != "." {
		if err := w.r.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	_ = w.r.Remove(nama)
	return nil
}

// taut membuat tautan yang menunjuk ke dalam arsip itu sendiri, karena pnpm menyusun node_modules dengan tautan.
// Yang menunjuk ke luar dilewati.
func (w *penulisArsip) taut(nama, tujuan string) error {
	tujuan = strings.ReplaceAll(tujuan, `\`, "/")
	if path.IsAbs(tujuan) || !fs.ValidPath(path.Join(path.Dir(nama), tujuan)) {
		return nil
	}
	if err := w.tempat(nama); err != nil {
		return err
	}
	return w.r.Symlink(tujuan, nama)
}

func (w *penulisArsip) tulis(nama string, isi io.Reader, bolehJalan bool) error {
	if err := w.tempat(nama); err != nil {
		return err
	}
	izin := os.FileMode(0o644)
	if bolehJalan {
		izin = 0o755
	}
	f, err := w.r.OpenFile(nama, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, izin)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(isi, maksIsiArsip-w.ukuran+1))
	if e := f.Close(); err == nil {
		err = e
	}
	if w.ukuran += n; err == nil && w.ukuran > maksIsiArsip {
		err = galat(413, "isi arsip lebih dari 2 GB")
	}
	return err
}

// susunan dipanggil setelah arsipnya terbuka di folder sementara, dan menentukan folder mana yang isinya dipindahkan.
// Kosong: semuanya dipindahkan apa adanya.
type susunan func(asal string) (string, error)

// bukaTar membuka .tar.gz. Kalau sub diisi, hanya folder itu yang diambil dari dalam pembungkusnya.
func bukaTar(r io.Reader, sub, folder string, susun susunan) (int, error) {
	z, err := gzip.NewReader(r)
	if err != nil {
		return 0, galat(400, "berkasnya bukan .zip atau .tar.gz")
	}
	// Arsip GitHub dan npm membungkus semuanya dalam satu folder. Pembungkus itu dilepas setelah semua nama terbaca,
	// jadi isi arsip ditaruh dulu di folder sementara.
	return lewatSementara(folder, susun, func(w *penulisArsip) error {
		t := tar.NewReader(z)
		for {
			h, err := t.Next()
			if err == io.EOF {
				if sub != "" && w.jumlah == 0 {
					return galat(400, "folder %s tidak ada atau kosong di repositori itu", sub)
				}
				return nil
			}
			if err != nil {
				return galat(400, "arsip rusak: %v", err)
			}
			taut := h.Typeflag == tar.TypeSymlink && w.tautan
			if h.Typeflag != tar.TypeReg && !taut {
				continue // tautan dan berkas khusus dilewati
			}
			nama, err := namaArsip(h.Name)
			if err != nil {
				return err
			}
			if sub != "" {
				// Pembungkusnya dipertahankan, supaya folder yang isinya cuma satu folder tidak ikut dilepas.
				bungkus, isi, _ := strings.Cut(nama, "/")
				isi, ada := strings.CutPrefix(isi, sub+"/")
				nama = bungkus + "/" + isi
				if !ada || taut && !strings.HasPrefix(path.Join(path.Dir(nama), h.Linkname), bungkus+"/") {
					continue // di luar foldernya, atau tautan yang menunjuk ke luar
				}
			}
			if taut {
				err = w.taut(nama, h.Linkname)
			} else {
				err = w.tulis(nama, t, h.Mode&0o111 != 0)
			}
			if err != nil {
				return err
			}
		}
	})
}

func bukaZip(berkas *os.File, ukuran int64, folder string, susun susunan) (int, error) {
	z, err := zip.NewReader(berkas, ukuran)
	if err != nil {
		return 0, galat(400, "berkas .zip rusak: %v", err)
	}
	return lewatSementara(folder, susun, func(w *penulisArsip) error {
		for _, f := range z.File {
			taut := f.Mode()&fs.ModeSymlink != 0 && w.tautan
			if !f.Mode().IsRegular() && !taut {
				continue
			}
			nama, err := namaArsip(f.Name)
			if err != nil {
				return err
			}
			r, err := f.Open()
			if err != nil {
				return galat(400, "arsip rusak: %v", err)
			}
			if taut { // isinya letak tujuannya
				var tujuan []byte
				if tujuan, err = io.ReadAll(io.LimitReader(r, 4<<10)); err == nil {
					err = w.taut(nama, string(tujuan))
				}
			} else {
				err = w.tulis(nama, r, f.Mode()&0o111 != 0)
			}
			r.Close()
			if err != nil {
				return err
			}
		}
		return nil
	})
}

func bukaArsip(berkas, folder string, susun susunan) (int, error) {
	f, err := os.Open(berkas)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	awal := make([]byte, 4)
	if _, err := f.ReadAt(awal, 0); err != nil {
		return 0, galat(400, "berkas unggahan kosong atau rusak")
	}
	if bytes.HasPrefix(awal, []byte("PK")) {
		return bukaZip(f, st.Size(), folder, susun)
	}
	return bukaTar(bufio.NewReaderSize(f, 256<<10), "", folder, susun)
}

// lewatSementara membuka arsip di folder sementara dulu, lalu memindahkan isinya. Arsip yang rusak di tengah tidak merusak kode lama.
// Berkas lama yang tidak ada di arsip dibiarkan, karena bisa jadi itu data aplikasi.
func lewatSementara(folder string, susun susunan, isi func(*penulisArsip) error) (int, error) {
	if err := os.MkdirAll(filepath.Join(folder, folderKerja), 0o755); err != nil {
		return 0, err
	}
	s, err := os.MkdirTemp(filepath.Join(folder, folderKerja), "buka-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(s)
	r, err := os.OpenRoot(s)
	if err != nil {
		return 0, err
	}
	w := &penulisArsip{r: r, tautan: susun != nil}
	err = isi(w)
	r.Close()
	if err != nil {
		return 0, err
	}
	if w.jumlah == 0 {
		return 0, galat(400, "arsipnya kosong")
	}
	asal := s
	if l, err := os.ReadDir(s); err == nil && len(l) == 1 && l[0].IsDir() && l[0].Name() != ".next" { // .next itu isinya, bukan pembungkus
		asal = filepath.Join(s, l[0].Name())
	}
	if susun != nil {
		if asal, err = susun(asal); err != nil {
			return 0, err
		}
	}
	return w.jumlah, pindahkan(asal, folder)
}

func pindahkan(dari, ke string) error {
	l, err := os.ReadDir(dari)
	if err != nil {
		return err
	}
	for _, x := range l {
		a, b := filepath.Join(dari, x.Name()), filepath.Join(ke, x.Name())
		if x.Name() == folderKerja || x.Name() == ".git" {
			continue
		}
		st, err := os.Lstat(b)
		switch {
		case errors.Is(err, os.ErrNotExist):
		case err != nil:
			return err
		case x.IsDir() && st.IsDir():
			if err := pindahkan(a, b); err != nil {
				return err
			}
			continue
		default:
			if err := os.RemoveAll(b); err != nil {
				return err
			}
		}
		if err := os.Rename(a, b); err != nil {
			return err
		}
	}
	return nil
}
