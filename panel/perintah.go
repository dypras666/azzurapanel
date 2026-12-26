package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Perintah sekali jalan untuk aplikasi PHP, misalnya php artisan migrate. Dijalankan layanan azzura-perintah@ di folder, kotak
// pasir, dan dengan variabel yang sama dengan aplikasinya, sebagai pengguna aplikasi. Layanannya berhenti begitu perintahnya selesai.
const (
	berkasPerintah = folderKerja + "/perintah.log"
	menitPerintah  = 10 // bawaan
	maksMenit      = 30 // batas di azzura-perintah@.service sedikit di atasnya
	maksKeluaran   = 512 << 10
)

// PerintahApp dititipkan panel ke layanannya lewat berkas yang hanya bisa dibaca root.
type PerintahApp struct {
	Perintah string `json:"perintah"`
	Batas    int    `json:"batas"` // menit
}

// errPerintah: penyebabnya ada di baris terakhir catatan perintah.
var errPerintah = errors.New("perintah gagal")

// ---- di dalam kotak pasir ----

// catatanPerintah membuang isi yang lama kalau keluarannya melewati batas, jadi yang tersisa selalu bagian akhirnya dan kartu
// memori tidak penuh oleh perintah yang terus menulis.
type catatanPerintah struct {
	f   *os.File
	isi int
}

func (c *catatanPerintah) Write(b []byte) (int, error) {
	if c.isi+len(b) > maksKeluaran {
		_, err := c.f.Seek(0, 0)
		if err := errorPertama(err, c.f.Truncate(0)); err != nil {
			return 0, err
		}
		c.isi, _ = c.f.WriteString("[bagian awal keluarannya dibuang]\n")
	}
	n, err := c.f.Write(b)
	c.isi += n
	return n, err
}

// tutupCatatan menulis baris terakhir di barisnya sendiri, karena keluaran program sebelumnya belum tentu ditutup baris baru.
func tutupCatatan(f *os.File, baris string) {
	akhir := []byte{'\n'}
	if st, err := f.Stat(); err == nil {
		_, _ = f.ReadAt(akhir, st.Size()-1)
	}
	if akhir[0] != '\n' {
		baris = "\n" + baris
	}
	fmt.Fprintln(f, baris)
}

func luncurkanPerintah(folder string, env []string) error {
	b, err := os.ReadFile(filepath.Join(os.Getenv("CREDENTIALS_DIRECTORY"), "perintah"))
	if err != nil {
		return err
	}
	var x PerintahApp
	if err := json.Unmarshal(b, &x); err != nil {
		return err
	}
	for _, d := range []string{"rumah", "tmp"} {
		if err := os.MkdirAll(folderKerja+"/"+d, 0o755); err != nil {
			return err
		}
	}
	f, err := os.Create(berkasPerintah)
	if err != nil {
		return err
	}
	defer f.Close()
	defer os.RemoveAll(folderKerja + "/cache") // simpanan Composer
	// Kalau pemiliknya memasang atau menambah paket dari sini, paket pengembangan tidak ikut.
	bawaan := append(envComposer(folder+"/"+folderKerja), "COMPOSER_NO_DEV=1")
	return x.jalankan(time.Duration(x.Batas)*time.Minute, append(bawaan, env...), f)
}

func (x PerintahApp) jalankan(batas time.Duration, env []string, f *os.File) error {
	catatan, mulai := &catatanPerintah{f: f}, time.Now()
	fmt.Fprintln(catatan, "$ "+x.Perintah)
	ctx, batal := context.WithTimeout(context.Background(), batas)
	defer batal()
	c := exec.CommandContext(ctx, "/bin/sh", "-c", x.Perintah)
	c.Env, c.Stdout, c.Stderr, c.WaitDelay = env, catatan, catatan, 2*time.Second
	err := c.Run()
	switch k := (*exec.ExitError)(nil); {
	case ctx.Err() != nil:
		err = fmt.Errorf("dihentikan karena belum selesai dalam %d menit", x.Batas)
	case errors.Is(err, exec.ErrWaitDelay): // sudah selesai, tetapi meninggalkan proses di latar. systemd menghentikannya
		err = nil
	case errors.As(err, &k) && k.ExitCode() > 0:
		err = fmt.Errorf("perintahnya berhenti dengan kode %d", k.ExitCode())
	case err != nil:
		err = fmt.Errorf("perintahnya terhenti: %w", err)
	}
	if err != nil {
		tutupCatatan(f, "GAGAL: "+err.Error())
		return err
	}
	tutupCatatan(f, fmt.Sprintf("Selesai dalam %d detik", int(time.Since(mulai).Seconds())+1))
	return nil
}

// ---- di panel ----

// siapLaravel membuat kunci enkripsi dan tabel database. Isi .env.example tidak disalin, karena setelannya untuk PC pembuatnya:
// rincian galat ditampilkan ke pengunjung. Tanpa itu, Laravel memakai setelan server sungguhan.
const siapLaravel = "echo APP_KEY= >> .env && php artisan key:generate && php artisan migrate --force"

// saranPerintah memberi perintah yang masih harus dijalankan pemiliknya supaya situsnya bisa dibuka. Hanya untuk proyek Laravel
// yang baru dipasang.
func (p *Panel) saranPerintah(s *SpekAplikasi) string {
	if s.Jenis != appPHP || s.Env["APP_KEY"] != "" {
		return ""
	}
	r, err := p.akarApp(s.Nama)
	if err != nil {
		return ""
	}
	defer r.Close()
	if f := r.FS(); !adaBerkas(f, "artisan") || !adaBerkas(f, berkasMuat) || adaBerkas(f, ".env") {
		return ""
	}
	return siapLaravel
}

func (p *Panel) titipanPerintah(nama string) string {
	return filepath.Join(p.folder, "aplikasi", nama+".perintah")
}

func (p *Panel) perintahApp(ctx context.Context, nama string, x PerintahApp) error {
	b, err := json.Marshal(x)
	if err != nil {
		return err
	}
	if err := tulisUtuh(p.titipanPerintah(nama), b); err != nil {
		return err
	}
	defer os.Remove(p.titipanPerintah(nama))
	err = p.mesin.Perintah(ctx, nama, func() { // kalau peluncurnya gagal mulai, jangan sampai yang terbaca catatan perintah sebelumnya
		if r, err := p.akarApp(nama); err == nil {
			_ = r.Remove(berkasPerintah)
			r.Close()
		}
	})
	if !errors.Is(err, errPerintah) {
		return err
	}
	// Keluarannya bisa memuat rahasia, jadi yang masuk ke daftar tugas hanya kalimat dari peluncur.
	l, _ := p.catatanApp(nama, berkasPerintah, 1)
	sebab, ada := strings.CutPrefix(l, "GAGAL: ")
	if !ada {
		sebab = "perintahnya gagal dijalankan"
	}
	return galat(502, "%s. Keluarannya ada di bagian Perintah", potong(sebab, 300))
}

func (p *Panel) opsPerintah() []*Operasi {
	nama := Param{Nama: "nama", Jenis: "string", Ket: "Nama aplikasi", Wajib: true, Pola: polaAplikasi, PolaKet: "pakai huruf kecil, angka, dan tanda hubung, diawali huruf", Maks: 32}
	return []*Operasi{
		{ID: "aplikasi_perintah", Judul: "Jalankan perintah di aplikasi", Metode: "POST", Jalur: "/aplikasi/{nama}/perintah", Izin: IzinPenuh, Param: []Param{nama, // perintahnya bisa menghapus apa saja milik aplikasinya
			{Nama: "perintah", Jenis: "string", Ket: "Misalnya php artisan migrate --force. Beberapa perintah disambung dengan &&", Wajib: true, Maks: 2000, Rahasia: true},
			{Nama: "batas_menit", Jenis: "integer", Ket: "Perintahnya dihentikan kalau belum selesai setelah sekian menit", Min: 1, Maks: maksMenit, Bawaan: menitPerintah}},
			Ket: "Menjalankan satu perintah di folder aplikasi PHP, dengan PHP, Composer, dan variabel lingkungan aplikasinya, misalnya untuk migrasi database. Berjalan lewat sh sebagai pengguna aplikasi di kotak pasirnya, bukan root. Tidak ada yang bisa menjawab pertanyaan perintahnya, jadi pakai pilihan seperti --force. Berjalan sebagai tugas; keluarannya dibaca dengan aplikasi_perintah_log.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				s, err := p.spekApp(a.S("nama"))
				if err != nil {
					return nil, err
				}
				if s.Jenis != appPHP {
					return nil, galat(409, "perintah sekali jalan hanya ada untuk aplikasi PHP")
				}
				if p.versiPHP(s.PHP).Versi == "" {
					return nil, galat(409, "PHP %s belum terpasang. Pasang dulu kode aplikasinya", s.PHP)
				}
				x := PerintahApp{a.S("perintah"), a.I("batas_menit")}
				return p.tugasApp("Menjalankan perintah di "+s.Nama, s.Nama, nil, func(ctx context.Context, lapor func(string)) (any, error) {
					return beres("Perintah di %s selesai", s.Nama), p.perintahApp(ctx, s.Nama, x)
				})
			}},
		{ID: "aplikasi_perintah_log", Judul: "Keluaran perintah aplikasi", Metode: "GET", Jalur: "/aplikasi/{nama}/perintah", Izin: IzinKelola, Param: []Param{nama,
			{Nama: "baris", Jenis: "integer", Ket: "Jumlah baris terakhir", Min: 1, Maks: 2000, Bawaan: 200}},
			Ket: "Perintah terakhir yang dijalankan dengan aplikasi_perintah beserta keluarannya, juga selama perintahnya masih berjalan.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				s, err := p.spekApp(a.S("nama"))
				if err != nil {
					return nil, err
				}
				l, err := p.catatanApp(s.Nama, berkasPerintah, a.I("baris"))
				return map[string]any{"log": l}, err
			}},
	}
}
