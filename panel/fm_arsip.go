package main

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
)

// Kompres dan ekstrak ZIP untuk AzzrFileManager. Semuanya lewat os.Root, jadi nama di dalam arsip tidak bisa
// membawa berkas ke luar folder aplikasi atau plugin. Batasnya menjaga supaya satu arsip tidak menghabiskan
// penyimpanan atau menahan CPU STB terlalu lama.
const (
	maksArsipFM      = 256 << 20 // jumlah isi sebelum dimampatkan, juga hasil ekstrak
	maksButirArsipFM = 5000
)

// kompresFM membuat satu berkas ZIP dari beberapa berkas atau folder yang berada di folder yang sama.
func (p *Panel) kompresFM(ctx context.Context, sumber []string, ke string) (int, error) {
	if len(sumber) == 0 {
		return 0, galat(400, "pilih dulu berkas atau folder yang mau dikompres")
	}
	r, akar, tujuan, err := p.bukaFM(ke, true)
	if err != nil {
		return 0, err
	}
	defer r.Close()
	if !strings.HasSuffix(strings.ToLower(tujuan), ".zip") {
		return 0, galat(400, "nama arsip harus berakhiran .zip")
	}
	if _, err := r.Lstat(tujuan); err == nil {
		return 0, galat(409, "%s sudah ada. Pakai nama lain, atau hapus dulu yang lama", ke)
	}
	asal := make([]string, 0, len(sumber))
	for _, s := range sumber {
		r2, a, dalam, err := p.bukaFM(s, true)
		if err != nil {
			return 0, err
		}
		r2.Close()
		if a != akar || len(asal) > 0 && path.Dir(dalam) != path.Dir(asal[0]) {
			return 0, galat(400, "yang dikompres harus berada di satu folder yang sama")
		}
		asal = append(asal, dalam)
	}
	if err := r.MkdirAll(path.Dir(tujuan), 0o775); err != nil {
		return 0, galat(400, "folder %s tidak bisa dibuat", path.Dir(tujuan))
	}
	sementara := path.Dir(tujuan) + "/.fm-" + sandiAcak(8) + ".tmp"
	f, err := r.OpenFile(sementara, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o664)
	if err != nil {
		return 0, galat(403, "tidak bisa menulis di folder %s", path.Dir(tujuan))
	}
	defer r.Remove(sementara)
	z, induk, jumlah, sisa := zip.NewWriter(f), path.Dir(asal[0]), 0, int64(maksArsipFM)
	tambah := func(jalur string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		st, err := d.Info()
		// Tautan, soket, dan pipa tidak ikut. Berkas sementara pengelola berkas juga tidak.
		if err != nil || !st.IsDir() && !st.Mode().IsRegular() || jalur == sementara {
			return nil
		}
		if jumlah++; jumlah > maksButirArsipFM {
			return galat(413, "isinya lebih dari %d butir. Kompres per folder yang lebih kecil", maksButirArsipFM)
		}
		nama := strings.TrimPrefix(strings.TrimPrefix(jalur, induk), "/")
		k, err := zip.FileInfoHeader(st)
		if err != nil {
			return err
		}
		k.Name, k.Method = nama, zip.Deflate
		if st.IsDir() {
			k.Name, k.Method = nama+"/", zip.Store
			_, err = z.CreateHeader(k)
			return err
		}
		if sisa -= st.Size(); sisa < 0 {
			return galat(413, "isinya lebih dari %d MB. Kompres per folder yang lebih kecil", maksArsipFM>>20)
		}
		w, err := z.CreateHeader(k)
		if err != nil {
			return err
		}
		b, _, err := bukaBiasa(r, jalur)
		if err != nil {
			return err
		}
		defer b.Close()
		_, err = io.Copy(w, io.LimitReader(b, st.Size()))
		return err
	}
	for _, a := range asal {
		if _, err := r.Lstat(a); err != nil {
			return 0, galat(404, "%s tidak ada", a)
		}
		if err := fs.WalkDir(r.FS(), a, tambah); err != nil {
			f.Close()
			return 0, err
		}
	}
	err = z.Close()
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return 0, galat(507, "arsip tidak tersimpan sampai selesai. Periksa sisa penyimpanan STB")
	}
	return jumlah, r.Rename(sementara, tujuan)
}

// ekstrakFM membuka isi satu berkas ZIP ke sebuah folder. Berkas bernama sama ditimpa.
func (p *Panel) ekstrakFM(ctx context.Context, arsip, ke string) (int, error) {
	r, akar, dalam, err := p.bukaFM(arsip, true)
	if err != nil {
		return 0, err
	}
	defer r.Close()
	r2, akarKe, tujuan, err := p.bukaFM(ke+"/x", true) // tujuannya boleh folder aplikasi itu sendiri
	if err != nil {
		return 0, err
	}
	r2.Close()
	tujuan = path.Dir(tujuan)
	if akarKe != akar {
		return 0, galat(400, "arsip hanya bisa diekstrak di dalam akar yang sama (%s)", akar)
	}
	f, st, err := bukaBiasa(r, dalam)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	z, err := zip.NewReader(f, st.Size())
	if err != nil {
		return 0, galat(415, "%s bukan arsip ZIP yang utuh", path.Base(dalam))
	}
	if len(z.File) > maksButirArsipFM {
		return 0, galat(413, "arsip ini berisi lebih dari %d butir", maksButirArsipFM)
	}
	var total uint64
	for _, x := range z.File {
		total += x.UncompressedSize64
	}
	if total > maksArsipFM {
		return 0, galat(413, "isi arsip ini %d MB, paling besar %d MB", total>>20, maksArsipFM>>20)
	}
	jumlah, sisa := 0, int64(maksArsipFM)
	for _, x := range z.File {
		if err := ctx.Err(); err != nil {
			return jumlah, err
		}
		nama := strings.TrimSuffix(strings.ReplaceAll(x.Name, `\`, "/"), "/")
		if nama == "" || !fs.ValidPath(nama) {
			return jumlah, galat(400, "arsip memuat nama yang tidak sah: %q", potong(x.Name, 80))
		}
		// Arsip dari luar tidak boleh mengisi folder kerja panel.
		if s := path.Join(tujuan, nama); akar == "aplikasi" && strings.Split(s, "/")[1] == folderKerja {
			continue
		}
		mode := x.Mode()
		switch {
		case mode.IsDir():
			if err := r.MkdirAll(path.Join(tujuan, nama), 0o775); err != nil {
				return jumlah, galat(400, "folder %s tidak bisa dibuat", nama)
			}
		case mode.IsRegular():
			b, err := x.Open()
			if err != nil {
				return jumlah, galat(415, "%s di dalam arsip tidak bisa dibaca", nama)
			}
			// Ukuran di kepala arsip bisa bohong, jadi yang benar-benar ditulis ikut dihitung.
			n, err := tulisFM(r, path.Join(tujuan, nama), io.LimitReader(b, sisa+1))
			b.Close()
			if err != nil {
				return jumlah, err
			}
			if sisa -= n; sisa < 0 {
				_ = r.Remove(path.Join(tujuan, nama))
				return jumlah, galat(413, "isi arsip ini lebih dari %d MB", maksArsipFM>>20)
			}
		default: // tautan dan berkas khusus tidak dibuat
			continue
		}
		jumlah++
	}
	return jumlah, nil
}

func (p *Panel) opsArsipFM() []*Operasi {
	return []*Operasi{
		{ID: "fm_kompres", Judul: "Kompres ke ZIP", Metode: "POST", Jalur: "/fm/kompres", Izin: IzinKelola,
			Ket: fmt.Sprintf("Membuat satu berkas ZIP dari beberapa berkas atau folder di satu folder yang sama. Paling banyak %d butir dan %d MB sebelum dimampatkan.", maksButirArsipFM, maksArsipFM>>20),
			Param: []Param{{Nama: "jalur", Jenis: "daftar", Ket: "Berkas atau folder yang dikompres, misalnya aplikasi/kasir/data", Wajib: true, Maks: 400},
				{Nama: "ke", Jenis: "string", Ket: "Nama arsipnya, misalnya aplikasi/kasir/data.zip", Wajib: true, Maks: 400}},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				n, err := p.kompresFM(ctx, a.L("jalur"), a.S("ke"))
				return beres("%d butir dikompres ke %s", n, path.Base(a.S("ke"))), err
			}},
		{ID: "fm_ekstrak", Judul: "Ekstrak ZIP", Metode: "POST", Jalur: "/fm/ekstrak", Izin: IzinKelola,
			Ket: fmt.Sprintf("Membuka isi satu berkas ZIP ke sebuah folder di akar yang sama. Berkas bernama sama ditimpa. Paling banyak %d butir dan %d MB.", maksButirArsipFM, maksArsipFM>>20),
			Param: []Param{{Nama: "jalur", Jenis: "string", Ket: "Arsip yang dibuka, misalnya aplikasi/kasir/data.zip", Wajib: true, Maks: 400},
				{Nama: "ke", Jenis: "string", Ket: "Folder tujuan, misalnya aplikasi/kasir/data", Wajib: true, Maks: 400}},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				n, err := p.ekstrakFM(ctx, a.S("jalur"), a.S("ke"))
				return beres("%d butir diekstrak ke %s", n, strings.Trim(a.S("ke"), "/")), err
			}},
	}
}
