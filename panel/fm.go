package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// AzzrFileManager (plugin jenis halaman, kunci "fm") menjelajah dan merapikan isi dua folder yang memang boleh
// ditulisi panel: kode aplikasi (/srv/aplikasi) dan data plugin (/srv/plugin). Akar ketiga, sistem, adalah seluruh
// isi STB mulai dari /, hanya untuk dilihat dan diunduh. Jalurnya selalu diawali nama akarnya, misalnya
// aplikasi/kasir/src/index.ts, plugin/mosquitto/data, atau sistem/etc/hostname. Tiap akar dibuka lewat os.Root, jadi
// tautan buatan aplikasi atau container tidak bisa membawa panel ke luar folder itu.
// Tidak ada proses dan tidak ada yang tinggal di memori: tiap permintaan membuka foldernya, bekerja, lalu selesai.

const (
	maksIsiFM    = 1000      // butir terbanyak yang ditampilkan dari satu folder
	maksTeksFM   = 512 << 10 // berkas teks terbesar yang bisa disunting
	maksSalinFM  = 64 << 20
	maksUnggahFM = 512 << 20
)

func init() {
	daftarHalaman("fm", "", func(p *Panel) []*Operasi { return append(p.opsFM(), p.opsArsipFM()...) })
}

// ButirFM adalah satu berkas atau folder di dalam folder yang sedang dibuka.
type ButirFM struct {
	Nama   string    `json:"nama"`
	Folder bool      `json:"folder"`
	Ukuran int64     `json:"ukuran"`
	Waktu  time.Time `json:"waktu"`
}

// akarFM memberi folder di STB untuk satu nama akar.
func (p *Panel) akarFM(akar string) string {
	return map[string]string{"aplikasi": p.folderApp, "plugin": p.folderPlugin, akarSistemFM: p.folderSistem}[akar]
}

const akarSistemFM = "sistem"

// tutupSistemFM adalah bagian STB yang tidak dibuka lewat akar sistem: berkas buatan kernel, folder sementara dan
// folder pengguna, serta berkas yang isinya rahasia (sandi akun dan kunci SSH).
var tutupSistemFM = []string{"proc", "sys", "dev", "run", "tmp", "root", "home", "lost+found",
	"etc/shadow", "etc/shadow-", "etc/gshadow", "etc/gshadow-", "etc/ssh", "etc/sudoers", "etc/sudoers.d"}

// tertutupFM memberi tahu apakah satu jalur di akar sistem sengaja ditutup. Folder data panel ikut ditutup, karena
// di sana tersimpan sandi panel, token API, dan kunci layanan lain.
func (p *Panel) tertutupFM(dalam string) bool {
	di := func(induk string) bool { return dalam == induk || strings.HasPrefix(dalam, induk+"/") }
	if slices.ContainsFunc(tutupSistemFM, di) {
		return true
	}
	data, err := filepath.Rel(p.folderSistem, p.folder)
	return err == nil && filepath.IsLocal(data) && di(filepath.ToSlash(data))
}

// uraiFM memecah jalur menjadi nama akar dan jalur di dalamnya. Keduanya kosong berarti daftar akar.
func (p *Panel) uraiFM(s string) (akar, dalam string, err error) {
	s = strings.Trim(strings.ReplaceAll(s, `\`, "/"), "/")
	if s == "" {
		return "", "", nil
	}
	akar, dalam, _ = strings.Cut(s, "/")
	if p.akarFM(akar) == "" {
		return "", "", galat(400, "jalur harus diawali aplikasi, plugin, atau sistem, misalnya aplikasi/kasir/src")
	}
	if dalam != "" && !fs.ValidPath(dalam) {
		return "", "", galat(400, "jalur %q tidak sah", potong(s, 80))
	}
	return akar, dalam, nil
}

// bukaFM membuka akar untuk satu jalur. Dengan ubah=true jalurnya harus menunjuk ke dalam folder sebuah aplikasi atau
// plugin: folder aplikasi dan folder data plugin itu sendiri dibuat dan dihapus panel, bukan dari sini.
func (p *Panel) bukaFM(s string, ubah bool) (r *os.Root, akar, dalam string, err error) {
	akar, dalam, err = p.uraiFM(s)
	if err != nil {
		return nil, "", "", err
	}
	if akar == "" {
		return nil, "", "", galat(400, "jalur wajib diisi, misalnya aplikasi/kasir/src")
	}
	if akar == akarSistemFM {
		switch {
		case ubah:
			return nil, "", "", galat(403, "bagian sistem hanya bisa dilihat dan diunduh. Yang bisa diubah dari sini ada di aplikasi dan plugin")
		case p.tertutupFM(dalam):
			return nil, "", "", galat(403, "%s sengaja ditutup dari pengelola berkas", potong(s, 80))
		}
	}
	if ubah {
		ruas := strings.Split(dalam, "/")
		if len(ruas) < 2 {
			return nil, "", "", galat(400, "jalur %q harus menunjuk berkas atau folder di dalam folder sebuah aplikasi atau plugin, misalnya %s/nama/data", potong(s, 80), akar)
		}
		// Folder kerja panel di tiap aplikasi berisi unggahan dan hasil kompilasi yang sedang dipakai.
		if akar == "aplikasi" && ruas[1] == folderKerja {
			return nil, "", "", galat(400, "folder %s dipakai panel dan tidak diubah dari sini", folderKerja)
		}
	}
	r, err = os.OpenRoot(p.akarFM(akar))
	if err != nil {
		return nil, "", "", galat(404, "folder %s belum ada di STB ini", akar)
	}
	return r, akar, dalam, nil
}

func (p *Panel) isiFM(s string) ([]ButirFM, bool, error) {
	akar, dalam, err := p.uraiFM(s)
	if err != nil {
		return nil, false, err
	}
	out := []ButirFM{}
	if akar == "" {
		for _, n := range []string{"aplikasi", "plugin", akarSistemFM} {
			if st, err := os.Stat(p.akarFM(n)); p.akarFM(n) != "" && err == nil && st.IsDir() {
				out = append(out, ButirFM{Nama: n, Folder: true, Waktu: st.ModTime()})
			}
		}
		return out, false, nil
	}
	r, _, _, err := p.bukaFM(s, false)
	if err != nil {
		return nil, false, err
	}
	defer r.Close()
	f, err := r.Open(cmpKosong(dalam, "."))
	if err != nil {
		return nil, false, galat(404, "folder %s tidak ada", s)
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || !st.IsDir() {
		return nil, false, galat(400, "%s bukan folder", s)
	}
	isi, err := f.ReadDir(maksIsiFM + 1)
	if err != nil && err != io.EOF {
		return nil, false, galat(403, "isi folder %s tidak bisa dibaca", s)
	}
	lebih := len(isi) > maksIsiFM
	for _, d := range isi[:min(len(isi), maksIsiFM)] {
		st, err := d.Info()
		// Tautan, soket, dan pipa buatan program tidak ditampilkan.
		if err != nil || !st.IsDir() && (!st.Mode().IsRegular() || berkasSesi(d.Name())) || akar == akarSistemFM && p.tertutupFM(path.Join(dalam, d.Name())) {
			continue
		}
		b := ButirFM{Nama: d.Name(), Folder: st.IsDir(), Waktu: st.ModTime()}
		if !b.Folder {
			b.Ukuran = st.Size()
		}
		out = append(out, b)
	}
	slices.SortFunc(out, func(a, b ButirFM) int {
		if a.Folder != b.Folder {
			if a.Folder {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Nama), strings.ToLower(b.Nama))
	})
	return out, lebih, nil
}

func cmpKosong(s, lain string) string {
	if s == "" {
		return lain
	}
	return s
}

// tulisFM menyimpan isi ke berkas sementara di folder yang sama lalu menukarnya, jadi program yang sedang jalan
// tidak pernah membaca berkas setengah jadi.
func tulisFM(r *os.Root, jalur string, isi io.Reader) (int64, error) {
	d := path.Dir(jalur)
	if err := r.MkdirAll(d, 0o775); err != nil {
		return 0, galat(400, "folder %s tidak bisa dibuat", d)
	}
	if st, err := r.Lstat(jalur); err == nil && !st.Mode().IsRegular() {
		return 0, galat(409, "%s bukan berkas biasa, jadi tidak ditimpa", path.Base(jalur))
	}
	s := d + "/.fm-" + sandiAcak(8) + ".tmp"
	f, err := r.OpenFile(s, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o664)
	if err != nil {
		return 0, galat(403, "tidak bisa menulis di folder %s", d)
	}
	defer r.Remove(s)
	n, err := io.Copy(f, isi)
	if e := f.Close(); err == nil {
		err = e
	}
	if x := (*http.MaxBytesError)(nil); errors.As(err, &x) {
		return n, galat(413, "berkas terlalu besar, paling besar %d MB", x.Limit>>20)
	}
	if err != nil {
		return n, galat(507, "berkas tidak tersimpan sampai selesai. Periksa sisa penyimpanan STB")
	}
	return n, r.Rename(s, jalur)
}

// pindahFM mengganti nama atau memindahkan (salin=false), atau menyalin satu berkas (salin=true), di dalam satu akar.
func (p *Panel) pindahFM(dari, ke string, salin bool) error {
	r, akar, asal, err := p.bukaFM(dari, true)
	if err != nil {
		return err
	}
	defer r.Close()
	r2, akarKe, tujuan, err := p.bukaFM(ke, true)
	if err != nil {
		return err
	}
	r2.Close()
	switch {
	case akarKe != akar:
		return galat(400, "berkas hanya bisa dipindah atau disalin di dalam akar yang sama (%s). Untuk memindahkannya ke akar lain, unduh lalu unggah", akar)
	case tujuan == asal || strings.HasPrefix(tujuan, asal+"/"):
		return galat(400, "tujuan tidak boleh sama dengan asalnya atau berada di dalamnya")
	}
	st, err := r.Lstat(asal)
	if err != nil {
		return galat(404, "%s tidak ada", dari)
	}
	if _, err := r.Lstat(tujuan); err == nil {
		return galat(409, "%s sudah ada. Pakai nama lain, atau hapus dulu yang lama", ke)
	}
	if salin {
		if st.IsDir() {
			return galat(400, "%s adalah folder. Yang bisa disalin hanya berkas; folder bisa dipindah", dari)
		}
		f, st, err := bukaBiasa(r, asal)
		if err != nil {
			return err
		}
		defer f.Close()
		if st.Size() > maksSalinFM {
			return galat(413, "%s terlalu besar untuk disalin di sini, paling besar %d MB", dari, maksSalinFM>>20)
		}
		_, err = tulisFM(r, tujuan, io.LimitReader(f, maksSalinFM))
		return err
	}
	if !st.IsDir() && !st.Mode().IsRegular() {
		return galat(400, "%s bukan berkas atau folder biasa", dari)
	}
	if err := r.MkdirAll(path.Dir(tujuan), 0o775); err != nil {
		return galat(400, "folder %s tidak bisa dibuat", path.Dir(tujuan))
	}
	return r.Rename(asal, tujuan)
}

// opsFM: fm_daftar, fm_baca, fm_tulis, fm_folder, fm_pindah, fm_salin, dan fm_hapus.
func (p *Panel) opsFM() []*Operasi {
	jalur := func(ket string) Param {
		return Param{Nama: "jalur", Jenis: "string", Ket: ket, Wajib: true, Maks: 400}
	}
	return []*Operasi{
		{ID: "fm_daftar", Judul: "Isi folder", Metode: "GET", Jalur: "/fm", Izin: IzinBaca,
			Ket:   "Berkas dan folder di satu folder, folder lebih dulu. Tanpa jalur, hasilnya daftar akar: aplikasi (kode aplikasi), plugin (data plugin), dan sistem (seluruh isi STB, hanya bisa dilihat dan diunduh). Butuh plugin AzzrFileManager yang aktif.",
			Param: []Param{{Nama: "jalur", Jenis: "string", Ket: "Akar diikuti folder di dalamnya, misalnya aplikasi/kasir/src, plugin/mosquitto, atau sistem/etc. Kosong berarti daftar akar", Maks: 400}},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				l, lebih, err := p.isiFM(a.S("jalur"))
				return map[string]any{"jalur": strings.Trim(a.S("jalur"), "/"), "isi": l, "terpotong": lebih}, err
			}},
		{ID: "fm_baca", Judul: "Baca berkas teks", Metode: "GET", Jalur: "/fm/isi", Izin: IzinKelola,
			Ket:   fmt.Sprintf("Isi satu berkas teks, paling besar %d KB. Berkas lain diambil lewat alamat unduhan /fm/unduh.", maksTeksFM>>10),
			Param: []Param{jalur("Berkas yang dibaca, misalnya aplikasi/kasir/src/index.ts")},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				r, _, dalam, err := p.bukaFM(a.S("jalur"), false)
				if err != nil {
					return nil, err
				}
				defer r.Close()
				f, st, err := bukaBiasa(r, cmpKosong(dalam, "."))
				if err != nil {
					return nil, err
				}
				defer f.Close()
				if st.Size() > maksTeksFM {
					return nil, galat(413, "berkas ini %d KB, terlalu besar untuk dibuka di sini", st.Size()>>10)
				}
				b, err := io.ReadAll(io.LimitReader(f, maksTeksFM))
				if err != nil {
					return nil, err
				}
				if !utf8.Valid(b) || slices.Contains(b, 0) {
					return nil, galat(415, "berkas ini bukan teks")
				}
				return map[string]any{"jalur": a.S("jalur"), "isi": string(b), "ukuran": len(b), "waktu": st.ModTime()}, nil
			}},
		{ID: "fm_tulis", Judul: "Tulis berkas teks", Metode: "PUT", Jalur: "/fm/isi", Izin: IzinKelola,
			Ket: "Menyimpan satu berkas teks. Berkas yang sudah ada ditimpa, dan folder di atasnya dibuat kalau belum ada. Aplikasi yang memakainya tidak dimulai ulang.",
			Param: []Param{jalur("Berkas yang ditulis, misalnya aplikasi/kasir/data/setelan.json"),
				{Nama: "isi", Jenis: "teks", Ket: "Isi berkas", Wajib: true, Maks: maksTeksFM, Rahasia: true}},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				r, _, dalam, err := p.bukaFM(a.S("jalur"), true)
				if err != nil {
					return nil, err
				}
				defer r.Close()
				n, err := tulisFM(r, dalam, strings.NewReader(a.S("isi")))
				return map[string]any{"pesan": "Berkas " + path.Base(dalam) + " disimpan", "ukuran": n}, err
			}},
		{ID: "fm_folder", Judul: "Buat folder", Metode: "POST", Jalur: "/fm/folder", Izin: IzinKelola,
			Ket:   "Membuat folder baru di dalam folder sebuah aplikasi atau plugin, beserta folder di atasnya kalau belum ada.",
			Param: []Param{jalur("Folder yang dibuat, misalnya aplikasi/kasir/data/laporan")},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				r, _, dalam, err := p.bukaFM(a.S("jalur"), true)
				if err != nil {
					return nil, err
				}
				defer r.Close()
				if _, err := r.Lstat(dalam); err == nil {
					return nil, galat(409, "%s sudah ada", a.S("jalur"))
				}
				if err := r.MkdirAll(dalam, 0o775); err != nil {
					return nil, galat(400, "folder %s tidak bisa dibuat", dalam)
				}
				return beres("Folder %s dibuat", path.Base(dalam)), nil
			}},
		{ID: "fm_pindah", Judul: "Ganti nama atau pindahkan", Metode: "POST", Jalur: "/fm/pindah", Izin: IzinKelola,
			Ket:   "Mengganti nama atau memindahkan berkas atau folder di dalam satu akar. Ditolak kalau tujuannya sudah ada.",
			Param: []Param{{Nama: "dari", Jenis: "string", Ket: "Jalur sekarang, misalnya aplikasi/kasir/lama.ts", Wajib: true, Maks: 400}, {Nama: "ke", Jenis: "string", Ket: "Jalur baru di akar yang sama, misalnya aplikasi/kasir/src/baru.ts", Wajib: true, Maks: 400}},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				return beres("%s dipindah ke %s", a.S("dari"), a.S("ke")), p.pindahFM(a.S("dari"), a.S("ke"), false)
			}},
		{ID: "fm_salin", Judul: "Salin berkas", Metode: "POST", Jalur: "/fm/salin", Izin: IzinKelola,
			Ket:   fmt.Sprintf("Menyalin satu berkas di dalam satu akar, paling besar %d MB. Folder tidak bisa disalin. Ditolak kalau tujuannya sudah ada.", maksSalinFM>>20),
			Param: []Param{{Nama: "dari", Jenis: "string", Ket: "Berkas yang disalin, misalnya aplikasi/kasir/setelan.json", Wajib: true, Maks: 400}, {Nama: "ke", Jenis: "string", Ket: "Nama salinannya, misalnya aplikasi/kasir/setelan-cadangan.json", Wajib: true, Maks: 400}},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				return beres("%s disalin ke %s", a.S("dari"), a.S("ke")), p.pindahFM(a.S("dari"), a.S("ke"), true)
			}},
		{ID: "fm_hapus", Judul: "Hapus berkas atau folder", Metode: "DELETE", Jalur: "/fm", Izin: IzinPenuh,
			Ket:   "Menghapus satu berkas, atau satu folder beserta seluruh isinya. Tidak bisa dibatalkan. Folder aplikasi dan folder data plugin itu sendiri dihapus lewat aplikasi_hapus dan plugin_hapus.",
			Param: []Param{jalur("Berkas atau folder yang dihapus, misalnya aplikasi/kasir/data/lama.csv")},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				r, _, dalam, err := p.bukaFM(a.S("jalur"), true)
				if err != nil {
					return nil, err
				}
				defer r.Close()
				if _, err := r.Lstat(dalam); err != nil {
					return nil, galat(404, "%s tidak ada", a.S("jalur"))
				}
				return beres("%s dihapus", path.Base(dalam)), r.RemoveAll(dalam)
			}},
	}
}

// bolehFM memeriksa siapa yang meminta unduhan atau unggahan. Isi berkas bisa memuat sandi, jadi butuh izin kelola.
func (p *Panel) bolehFM(r *http.Request, op string) (*Pelaku, error) {
	o, err := p.siapa(r, "api")
	if err != nil {
		return nil, err
	}
	if o.Izin < IzinKelola {
		return nil, galat(403, "mengunduh dan mengunggah berkas butuh izin kelola")
	}
	return o, errorPertama(o.bolehOp(op), p.butuhHalaman("fm"))
}

// unduhFM mengirim satu berkas apa adanya: GET /fm/unduh?jalur=aplikasi/kasir/data/laporan.csv
func (p *Panel) unduhFM(w http.ResponseWriter, r *http.Request) error {
	o, err := p.bolehFM(r, "fm_unduh")
	if err != nil {
		return err
	}
	jalur := r.URL.Query().Get("jalur")
	akar, _, dalam, err := p.bukaFM(jalur, false)
	if err != nil {
		return err
	}
	defer akar.Close()
	f, st, err := bukaBiasa(akar, cmpKosong(dalam, "."))
	if err != nil {
		return err
	}
	defer f.Close()
	p.catat(Catatan{Pelaku: o.Nama, Lewat: o.Lewat, IP: o.IP, Aksi: "Unduh berkas", Isian: "jalur: " + potong(jalur, 200)}, nil)
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(dalam)}))
	h.Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "", st.ModTime(), f)
	return nil
}

// unggahFM menyimpan isi permintaan sebagai satu berkas: POST /fm/unggah?jalur=aplikasi/kasir/data/laporan.csv
// Berkas bernama sama ditimpa.
func (p *Panel) unggahFM(w http.ResponseWriter, r *http.Request) error {
	o, err := p.bolehFM(r, "fm_unggah")
	if err != nil {
		return err
	}
	jalur := r.URL.Query().Get("jalur")
	akar, _, dalam, err := p.bukaFM(jalur, true)
	if err != nil {
		return err
	}
	defer akar.Close()
	n, err := tulisFM(akar, dalam, http.MaxBytesReader(w, r.Body, maksUnggahFM))
	p.catat(Catatan{Pelaku: o.Nama, Lewat: o.Lewat, IP: o.IP, Aksi: "Unggah berkas", Isian: fmt.Sprintf("jalur: %s · %d KB", potong(jalur, 200), n>>10)}, err)
	if err != nil {
		return err
	}
	tulisJSON(w, http.StatusCreated, map[string]any{"pesan": "Berkas " + path.Base(dalam) + " disimpan", "ukuran": n})
	return nil
}
