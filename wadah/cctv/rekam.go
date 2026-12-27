package main

import (
	"bufio"
	"context"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	lamaBerkas  = 5 * time.Minute
	jedaUlang   = 5 * time.Second
	sisaMinimal = 1 << 30 // ruang disk yang selalu disisakan untuk STB
)

var (
	polaTanggal = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	polaBerkas  = regexp.MustCompile(`^\d{2}-\d{2}-\d{2}\.ts$`)
)

type keadaanKamera struct {
	Status string `json:"status"` // menyambung, merekam, atau gagal
	Pesan  string `json:"pesan,omitempty"`
	Berkas string `json:"berkas,omitempty"`
}

type perekam struct {
	simpan *simpanan
	pusat  pusat
	akar   string
	hari   int // rekaman lebih tua dari ini dihapus, 0 berarti tidak dibatasi
	maksGB int // 0 berarti sampai disk hampir penuh
	tunggu sync.WaitGroup

	mu      sync.Mutex
	keadaan map[string]keadaanKamera
}

func (r *perekam) catat(nama string, k keadaanKamera) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.keadaan == nil {
		r.keadaan = map[string]keadaanKamera{}
	}
	if lama := r.keadaan[nama]; k.Pesan != "" && lama.Pesan != k.Pesan {
		log.Printf("%s: %s", nama, k.Pesan)
	}
	r.keadaan[nama] = k
}

func (r *perekam) lihat(nama string) keadaanKamera {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.keadaan[nama]
}

func (r *perekam) tersambung(nama string) bool { return r.lihat(nama).Status == "merekam" }

// jalan menjaga satu perekam untuk tiap kamera yang direkam, dan menyesuaikannya saat daftar kamera berubah.
func (r *perekam) jalan(ctx context.Context) {
	type kerja struct {
		url   string
		henti context.CancelFunc
		beres chan struct{}
	}
	aktif := map[string]*kerja{}
	bersih := time.NewTicker(2 * time.Minute)
	defer bersih.Stop()
	r.bersihkan(time.Now())
	for {
		ubah := r.simpan.berubah() // diambil sebelum daftarnya dibaca, supaya tidak ada perubahan yang terlewat
		mau := map[string]string{}
		for _, k := range r.simpan.lihat().Kamera {
			if k.Rekam {
				mau[k.Nama] = k.URL
			}
		}
		for nama, k := range aktif {
			if mau[nama] != k.url {
				k.henti()
				<-k.beres
				delete(aktif, nama)
				r.mu.Lock()
				delete(r.keadaan, nama)
				r.mu.Unlock()
			}
		}
		for nama, url := range mau {
			if aktif[nama] != nil || ctx.Err() != nil {
				continue
			}
			c, henti := context.WithCancel(ctx)
			k := &kerja{url: url, henti: henti, beres: make(chan struct{})}
			aktif[nama] = k
			r.tunggu.Go(func() {
				defer close(k.beres)
				r.rekam(c, nama, url)
			})
		}
		select {
		case <-ctx.Done():
			for _, k := range aktif {
				k.henti()
			}
			return
		case <-ubah:
		case <-bersih.C:
			r.bersihkan(time.Now())
		}
	}
}

func (r *perekam) rekam(ctx context.Context, nama, url string) {
	for ctx.Err() == nil {
		r.catat(nama, keadaanKamera{Status: "menyambung", Pesan: r.lihat(nama).Pesan})
		t := &penulis{r: r, nama: nama}
		err := r.pusat.ambil(ctx, url, t)
		if tutup := t.tutup(); err == nil || tutup != nil && ctx.Err() == nil {
			err = errors.Join(err, tutup)
		}
		if ctx.Err() != nil {
			return
		}
		r.catat(nama, keadaanKamera{Status: "gagal", Pesan: err.Error()})
		select {
		case <-ctx.Done():
		case <-time.After(jedaUlang):
		}
	}
}

// penulis menyimpan satu sambungan kamera ke berkas .ts per beberapa menit: <kamera>/<tahun-bulan-tanggal>/<jam-menit-detik>.ts.
type penulis struct {
	r     *perekam
	nama  string
	m     tsMuxer
	f     *os.File
	w     *bufio.Writer
	mulai time.Time

	dasar, akhir int64 // waktu gambar pertama, dan PTS gambar terakhir
	dasarSuara   uint32
	geserSuara   int64
	adaSuara     bool
}

func (t *penulis) siap(asc []byte, jam int) { t.m.suara(asc, jam) }

func (t *penulis) tutup() error {
	if t.f == nil {
		return nil
	}
	err := errors.Join(t.w.Flush(), t.f.Close())
	t.f = nil
	return err
}

func (t *penulis) buka(ts uint32) error {
	if err := t.tutup(); err != nil {
		return err
	}
	kini := time.Now()
	letak := filepath.Join(folderKamera(t.nama), kini.Format("2006-01-02"), kini.Format("15-04-05")+".ts")
	penuh := filepath.Join(t.r.akar, letak)
	if err := os.MkdirAll(filepath.Dir(penuh), 0o755); err != nil {
		return galatDisk(err)
	}
	f, err := os.OpenFile(penuh, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return galatDisk(err)
	}
	t.f, t.w, t.mulai, t.dasar, t.adaSuara = f, bufio.NewWriterSize(f, 256<<10), kini, int64(ts), false
	t.r.catat(t.nama, keadaanKamera{Status: "merekam", Berkas: letak})
	return nil
}

func galatDisk(err error) error {
	if errors.Is(err, syscall.ENOSPC) {
		return errors.New("penyimpanan penuh")
	}
	return errors.New("rekaman tidak bisa ditulis: " + err.Error())
}

func (t *penulis) tulis() error {
	_, err := t.w.Write(t.m.out)
	t.m.out = t.m.out[:0]
	if err != nil {
		return galatDisk(err)
	}
	return nil
}

func (t *penulis) video(isi []byte, kunci bool, ts uint32) error {
	if t.f == nil && !kunci {
		return nil
	}
	if t.f == nil || kunci && time.Since(t.mulai) >= lamaBerkas {
		if err := t.buka(ts); err != nil {
			return err
		}
	}
	t.akhir = int64(ts-uint32(t.dasar)) + tundaPTS
	if kunci {
		t.m.tabel()
	}
	t.m.gambar(isi, t.akhir, kunci)
	return t.tulis()
}

func (t *penulis) audio(isi []byte, ts uint32) error {
	if t.f == nil || t.m.adts == nil {
		return nil
	}
	if !t.adaSuara { // jam suara dan gambar tidak punya titik nol bersama, jadi disejajarkan di suara pertama
		t.adaSuara, t.dasarSuara, t.geserSuara = true, ts, t.akhir
	}
	t.m.bunyi(isi, t.geserSuara+int64(ts-t.dasarSuara)*90_000/int64(t.m.jamSuara))
	return t.tulis()
}

// ---- rekaman yang tersimpan ----

type berkasRekaman struct {
	letak  string // <kamera>/<tanggal>/<jam>.ts
	ukuran int64
}

func (b *berkasRekaman) waktu() string { return b.letak[len(b.letak)-len("2006-01-02/15-04-05.ts"):] }

// semua memberi seluruh rekaman, yang paling lama di depan. Berkas lain di folder itu tidak ikut.
func (r *perekam) semua() (l []berkasRekaman) {
	_ = filepath.WalkDir(r.akar, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(r.akar, p)
		f := strings.Split(filepath.ToSlash(rel), "/")
		if len(f) != 3 || !polaTanggal.MatchString(f[1]) || !polaBerkas.MatchString(f[2]) {
			return nil
		}
		if i, err := d.Info(); err == nil {
			l = append(l, berkasRekaman{strings.Join(f, "/"), i.Size()})
		}
		return nil
	})
	slices.SortFunc(l, func(a, b berkasRekaman) int { return strings.Compare(a.waktu(), b.waktu()) })
	return l
}

func ruangDisk(folder string) (sisa, total int64) {
	var s syscall.Statfs_t
	if syscall.Statfs(folder, &s) != nil {
		return 0, 0
	}
	return int64(s.Bavail) * int64(s.Bsize), int64(s.Blocks) * int64(s.Bsize)
}

// bersihkan menghapus rekaman yang terlalu lama, lalu yang paling lama sampai jatah dan ruang disk cukup lagi.
func (r *perekam) bersihkan(kini time.Time) {
	l := r.semua()
	var total int64
	for _, b := range l {
		total += b.ukuran
	}
	sedang := map[string]bool{}
	r.mu.Lock()
	for _, k := range r.keadaan {
		sedang[filepath.ToSlash(k.Berkas)] = true
	}
	r.mu.Unlock()
	sisa, besar := ruangDisk(r.akar)
	batas := ""
	if r.hari > 0 {
		batas = kini.AddDate(0, 0, -r.hari).Format("2006-01-02/15-04-05") + ".ts"
	}
	for _, b := range l {
		lama := b.waktu() < batas
		penuh := r.maksGB > 0 && total > int64(r.maksGB)<<30 || besar > 0 && sisa < min(sisaMinimal, besar/10)
		if !lama && !penuh {
			break // sisanya lebih baru
		}
		if sedang[b.letak] {
			continue
		}
		p := filepath.Join(r.akar, filepath.FromSlash(b.letak))
		if err := os.Remove(p); err != nil {
			log.Print("rekaman lama tidak bisa dihapus: ", err)
			continue
		}
		total, sisa = total-b.ukuran, sisa+b.ukuran
		_ = os.Remove(filepath.Dir(p)) // folder tanggal, hanya hilang kalau sudah kosong
	}
}
