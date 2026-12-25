package main

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Statistik: proses apa saja yang sedang berjalan di STB, milik siapa, dan berapa CPU dan RAM yang dipakainya.
// Halaman ini milik plugin jenis halaman "statistik".
//
// Tidak ada yang berjalan di latar. /proc hanya dibaca saat ada yang bertanya, dan pemakaian CPU dihitung dari
// selisih dua cuplikan: cuplikan permintaan sebelumnya dan cuplikan sekarang. Yang disimpan di antara dua
// permintaan hanya satu cuplikan terakhir, kira-kira 200 byte tiap proses.

func init() {
	daftarHalaman("statistik", "", func(p *Panel) []*Operasi { return p.opsStatistik() })
}

const (
	tikPerDetik    = 100 // satuan waktu CPU di /proc, sama di semua Linux
	jedaCuplik     = 400 * time.Millisecond
	umurCuplik     = 30 * time.Second // cuplikan yang lebih tua tidak dipakai sebagai pembanding
	maksPerintah   = 120
	jenisContainer = "container"
)

// Proses adalah satu program yang sedang berjalan.
type Proses struct {
	PID      int     `json:"pid"`
	Nama     string  `json:"nama"`
	Perintah string  `json:"perintah"`   // program dan berkas yang dijalankannya, tanpa isian lain
	Jenis    string  `json:"jenis"`      // aplikasi, container, plugin, layanan, panel, sesi, kernel, sistem
	Milik    string  `json:"milik"`      // nama aplikasi, container, atau layanan pemiliknya
	CPU      float64 `json:"cpu_persen"` // dari seluruh inti: 100 berarti semua inti penuh
	Memori   uint64  `json:"memori"`     // byte yang sedang ditempati di RAM
	Utas     int     `json:"utas"`
	Jalan    int64   `json:"jalan_detik"`

	kunci      string // pengenal kelompoknya
	comm       string // nama menurut kernel
	induk      int
	mulai, tik uint64
}

// KelompokProses menjumlahkan semua proses milik satu aplikasi, container, atau layanan.
type KelompokProses struct {
	Jenis  string  `json:"jenis"`
	Nama   string  `json:"nama"`
	Unit   string  `json:"unit,omitempty"` // unit systemd-nya, kalau ada
	CPU    float64 `json:"cpu_persen"`
	Memori uint64  `json:"memori"`
	Proses int     `json:"proses"`
}

// StatProses adalah jawaban statistik_proses.
type StatProses struct {
	Waktu    time.Time        `json:"waktu"`
	Selang   float64          `json:"selang_detik"` // lama pengukuran CPU
	Inti     int              `json:"inti"`
	Jumlah   int              `json:"jumlah"` // semua proses, termasuk yang tidak ikut ditampilkan
	Kelompok []KelompokProses `json:"kelompok"`
	Proses   []Proses         `json:"proses"`
}

// cuplikan adalah semua proses pada satu saat. Setelah dihitung, isinya tidak diubah lagi.
type cuplikan struct {
	t      time.Time
	selang float64
	inti   int
	proses map[int]*Proses
}

type cuplikProses struct {
	mu    sync.Mutex
	akhir *cuplikan
}

// pembacaProses dipenuhi sistem asli dan tiruannya di mode demo.
type pembacaProses interface {
	Proses(ctx context.Context) (*cuplikan, error)
}

var (
	polaLibpod    = regexp.MustCompile(`libpod-(?:conmon-)?([0-9a-f]{12})`)
	ukuranHalaman = uint64(os.Getpagesize())
)

// milikCgroup menebak pemilik proses dari isi /proc/<pid>/cgroup.
func milikCgroup(isi string) (jenis, nama, unit string) {
	jalur := ""
	for _, l := range strings.Split(isi, "\n") {
		if f := strings.SplitN(l, ":", 3); len(f) == 3 && (f[0] == "0" || f[1] == "name=systemd") {
			jalur = f[2]
			break
		}
	}
	if m := polaLibpod.FindStringSubmatch(jalur); m != nil {
		return jenisContainer, m[1], ""
	}
	for _, x := range strings.Split(jalur, "/") {
		if x != "" && !strings.HasSuffix(x, ".slice") {
			unit = x
			break
		}
	}
	antara := func(awal string) (string, bool) {
		s, ok := strings.CutPrefix(unit, awal)
		return strings.TrimSuffix(s, ".service"), ok
	}
	switch {
	case unit == "" || unit == "init.scope":
		return "sistem", "Sistem", ""
	case unit == "azzurapanel.service":
		return "panel", "AzzuraPanel", unit
	case strings.HasPrefix(unit, "session-") || strings.HasPrefix(unit, "user@"):
		return "sesi", "Sesi masuk (SSH atau konsol)", ""
	}
	if s, ok := antara("azzura-app@"); ok {
		return "aplikasi", s, unit
	}
	if s, ok := antara("azzura-siap@"); ok {
		return "aplikasi", s, unit
	}
	if s, ok := antara("azzura-go@"); ok {
		return "aplikasi", s, unit
	}
	if s, ok := antara("azzura-perintah@"); ok {
		return "aplikasi", s, unit
	}
	if s, ok := antara("azzura-plugin@"); ok {
		return "plugin", s, unit
	}
	return "layanan", strings.TrimSuffix(unit, ".service"), unit
}

// ringkasPerintah hanya mengambil program dan berkas yang dijalankannya. Isian lain dibuang, karena sering
// berisi sandi atau token yang tidak boleh ikut terbaca oleh pemegang izin baca.
func ringkasPerintah(cmdline, nama string) string {
	f := strings.Split(strings.TrimRight(cmdline, "\x00"), "\x00")
	if f[0] == "" {
		return nama
	}
	if len(f) == 1 && !strings.HasPrefix(f[0], "/") { // judul yang ditulis ulang programnya sendiri, misalnya "nginx: worker process"
		return potong(strings.ToValidUTF8(f[0], "?"), maksPerintah)
	}
	out := filepath.Base(f[0])
	for _, x := range f[1:] {
		if x == "" || strings.HasPrefix(x, "-") || strings.ContainsAny(x, "=@") {
			continue
		}
		if x == "run" || x == "start" { // bun run index.js
			out += " " + x
			continue
		}
		out += " " + filepath.Base(x)
		break
	}
	return potong(strings.ToValidUTF8(out, "?"), maksPerintah)
}

// lewatPemuat mengambil nama dan perintah yang sebenarnya dari program yang dijalankan lewat pemuat pustaka sistem, seperti PHP
// yang dipasang panel. Tanpa ini namanya tampil sebagai ld-linux.
func lewatPemuat(nama, cmdline string) (string, string) {
	if !strings.HasPrefix(nama, "ld-linux-") {
		return nama, cmdline
	}
	f, judul, i := strings.FieldsFunc(cmdline, func(r rune) bool { return r == 0 }), "", 1
	for ; i+1 < len(f) && strings.HasPrefix(f[i], "--"); i += 2 {
		if f[i] == "--argv0" {
			judul, _, _ = strings.Cut(f[i+1], " (")
		}
	}
	if i >= len(f) || strings.HasPrefix(f[i], "--") {
		return nama, cmdline
	}
	if nama = filepath.Base(f[i]); strings.Contains(judul, ": ") { // ditulis ulang programnya sendiri, misalnya "php-fpm: pool situs"
		return nama, judul
	}
	return nama, strings.Join(f[i:], "\x00")
}

// uraiStat membaca isi /proc/<pid>/stat. Nama program boleh berisi spasi dan kurung, jadi dicari kurung tutup terakhir.
func uraiStat(isi string) (x Proses, ok bool) {
	a, z := strings.IndexByte(isi, '('), strings.LastIndexByte(isi, ')')
	if a < 0 || z < a {
		return x, false
	}
	f := strings.Fields(isi[z+1:])
	if len(f) < 22 {
		return x, false
	}
	angka := func(i int) uint64 { n, _ := strconv.ParseUint(f[i], 10, 64); return n }
	x.Nama = strings.ToValidUTF8(isi[a+1:z], "?")
	x.comm = x.Nama
	x.induk = int(angka(1))
	x.tik = angka(11) + angka(12) // waktu di program dan di kernel
	x.Utas = int(angka(17))
	x.mulai = angka(19)
	x.Memori = angka(21) * ukuranHalaman
	return x, true
}

// bacaProses mengambil satu cuplikan. Pemilik dan perintah proses yang sudah dikenal diambil dari cuplikan lama,
// jadi tiap pembaruan hanya membaca satu berkas kecil per proses.
func bacaProses(akar string, lama *cuplikan) *cuplikan {
	c := &cuplikan{t: time.Now(), proses: map[int]*Proses{}}
	baca := func(p string) string { b, _ := os.ReadFile(filepath.Join(akar, "proc", p)); return string(b) }
	nyala, _ := strconv.ParseFloat(strings.Fields(baca("uptime") + " 0")[0], 64)
	d, err := os.Open(filepath.Join(akar, "proc"))
	if err != nil {
		return c
	}
	nama, _ := d.Readdirnames(-1)
	d.Close()
	for _, n := range nama {
		pid, err := strconv.Atoi(n)
		if err != nil {
			continue
		}
		x, ok := uraiStat(baca(n + "/stat"))
		if !ok { // prosesnya keburu selesai
			continue
		}
		x.PID = pid
		if s := nyala - float64(x.mulai)/tikPerDetik; s > 0 {
			x.Jalan = int64(s)
		}
		if l := lamaProses(lama, pid); l != nil && l.mulai == x.mulai && l.comm == x.comm {
			x.Nama, x.Jenis, x.Milik, x.kunci, x.Perintah = l.Nama, l.Jenis, l.Milik, l.kunci, l.Perintah
		} else if cmd := baca(n + "/cmdline"); cmd == "" && (pid == 2 || x.induk == 2) {
			x.Jenis, x.Milik, x.kunci, x.Perintah = "kernel", "Kernel Linux", "", x.Nama
		} else {
			x.Jenis, x.Milik, x.kunci = milikCgroup(baca(n + "/cgroup"))
			x.Nama, cmd = lewatPemuat(x.Nama, cmd)
			x.Perintah = ringkasPerintah(cmd, x.Nama)
		}
		c.proses[pid] = &x
	}
	return c
}

func lamaProses(c *cuplikan, pid int) *Proses {
	if c == nil {
		return nil
	}
	return c.proses[pid]
}

// hitungCPUProses mengisi pemakaian CPU tiap proses di cuplikan baru dari selisihnya dengan cuplikan lama.
func hitungCPUProses(lama, baru *cuplikan, inti int) {
	baru.selang, baru.inti = baru.t.Sub(lama.t).Seconds(), inti
	if baru.selang <= 0 || inti < 1 {
		return
	}
	for pid, x := range baru.proses {
		if l := lama.proses[pid]; l != nil && l.mulai == x.mulai && x.tik >= l.tik {
			x.CPU = bulat1(float64(x.tik-l.tik) / tikPerDetik / baru.selang / float64(inti) * 100)
		}
	}
}

// Proses memberi cuplikan terbaru. Permintaan yang datang kurang dari sedetik setelah yang sebelumnya mendapat
// cuplikan yang sama, jadi beberapa browser yang terbuka bersamaan tidak membuat /proc dibaca berkali-kali.
func (s *sistemAsli) Proses(ctx context.Context) (*cuplikan, error) {
	c := &s.proses
	c.mu.Lock()
	defer c.mu.Unlock()
	lama := c.akhir
	if lama != nil && time.Since(lama.t) < time.Second {
		return lama, nil
	}
	if lama == nil || time.Since(lama.t) > umurCuplik {
		if lama = bacaProses(s.akar, lama); len(lama.proses) == 0 {
			return nil, galat(501, "daftar proses tidak bisa dibaca di komputer ini")
		}
		if tidur(ctx, jedaCuplik); ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	baru := bacaProses(s.akar, lama)
	hitungCPUProses(lama, baru, runtime.NumCPU())
	c.akhir = baru
	return baru, nil
}

// susunStat menjumlahkan proses per pemilik dan memilih proses teratas. nama mengganti ID container dengan namanya.
func susunStat(c *cuplikan, urut string, jumlah int, nama map[string]string) *StatProses {
	out := &StatProses{Waktu: c.t, Selang: bulat1(c.selang), Inti: c.inti, Jumlah: len(c.proses), Kelompok: []KelompokProses{}, Proses: make([]Proses, 0, len(c.proses))}
	kelompok := map[string]*KelompokProses{}
	for _, x := range c.proses {
		y := *x
		if y.Jenis == jenisContainer {
			if n := nama[y.Milik]; n != "" {
				y.Milik = n
			}
		}
		k := kelompok[y.Jenis+"\x00"+y.Milik]
		if k == nil {
			k = &KelompokProses{Jenis: y.Jenis, Nama: y.Milik, Unit: y.kunci}
			kelompok[y.Jenis+"\x00"+y.Milik] = k
		}
		k.CPU, k.Memori, k.Proses = k.CPU+y.CPU, k.Memori+y.Memori, k.Proses+1
		// Utas kernel tidak punya memori sendiri. Yang sedang diam hanya memenuhi daftar.
		if y.Jenis != "kernel" || y.CPU > 0 {
			out.Proses = append(out.Proses, y)
		}
	}
	for _, k := range kelompok {
		k.CPU = bulat1(k.CPU)
		out.Kelompok = append(out.Kelompok, *k)
	}
	// lebih membandingkan menurut urutan yang diminta, lalu menurut ukuran yang satunya.
	lebih := func(cpuA, cpuB float64, memA, memB uint64) (lebih, beda bool) {
		if urut == "memori" && memA != memB {
			return memA > memB, true
		}
		if cpuA != cpuB {
			return cpuA > cpuB, true
		}
		return memA > memB, memA != memB
	}
	sort.Slice(out.Kelompok, func(i, j int) bool {
		a, b := out.Kelompok[i], out.Kelompok[j]
		if l, beda := lebih(a.CPU, b.CPU, a.Memori, b.Memori); beda {
			return l
		}
		return a.Jenis+a.Nama < b.Jenis+b.Nama
	})
	sort.Slice(out.Proses, func(i, j int) bool {
		a, b := out.Proses[i], out.Proses[j]
		if l, beda := lebih(a.CPU, b.CPU, a.Memori, b.Memori); beda {
			return l
		}
		return a.PID < b.PID
	})
	if len(out.Proses) > jumlah {
		out.Proses = out.Proses[:jumlah]
	}
	return out
}

func (p *Panel) opsStatistik() []*Operasi {
	// Nama container hanya ditanyakan ke Podman kalau ada ID yang belum dikenal.
	var mu sync.Mutex
	kenal := map[string]string{}
	namaContainer := func(ctx context.Context, c *cuplikan) map[string]string {
		mu.Lock()
		defer mu.Unlock()
		perlu, baru := false, map[string]string{}
		for _, x := range c.proses {
			if x.Jenis == jenisContainer {
				n, ada := kenal[x.Milik]
				baru[x.Milik], perlu = n, perlu || !ada
			}
		}
		if perlu && p.modulAktif("container") {
			if l, err := p.wadah.Daftar(ctx); err == nil {
				for _, w := range l {
					if id := w.ID; len(id) >= 12 {
						if _, dicari := baru[id[:12]]; dicari {
							baru[id[:12]] = w.Nama
						}
					}
				}
			}
		}
		kenal = baru
		return baru
	}
	return []*Operasi{
		{ID: "statistik_proses", Judul: "Proses yang berjalan", Metode: "GET", Jalur: "/statistik/proses", Izin: IzinBaca,
			Ket: "Apa saja yang sedang berjalan di STB dan berapa CPU dan RAM yang dipakainya saat ini. Isian kelompok menjumlahkannya per aplikasi, container, plugin, dan layanan; isian proses berisi proses teratas. cpu_persen dihitung dari seluruh inti (100 berarti semua inti penuh) selama selang_detik terakhir. Bagian dari plugin Statistik.",
			Param: []Param{
				{Nama: "urut", Jenis: "string", Ket: "cpu: pemakai CPU terbesar dulu. memori: pemakai RAM terbesar dulu", Pilihan: []string{"cpu", "memori"}, Bawaan: "cpu"},
				{Nama: "jumlah", Jenis: "integer", Ket: "Jumlah proses teratas yang diberikan", Min: 1, Maks: 300, Bawaan: 30},
			},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				s, ok := p.sistem.(pembacaProses)
				if !ok {
					return nil, galat(501, "daftar proses tidak bisa dibaca di komputer ini")
				}
				c, err := s.Proses(ctx)
				if err != nil {
					return nil, err
				}
				return susunStat(c, a.S("urut"), a.I("jumlah"), namaContainer(ctx, c)), nil
			}},
	}
}
