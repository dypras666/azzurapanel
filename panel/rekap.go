package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Rekap lalu lintas satu aplikasi per jam dan per hari, supaya bisa dibandingkan per hari, minggu, bulan, dan tahun.
// Dicatat bersama hitungan langsung di lalin.go, jadi hanya mencakup yang lewat pintu panel.
//
// Hari yang sedang berjalan ada di RAM (sekitar 5 KB tiap aplikasi, paling banyak 40 KB kalau galatnya beragam) dan
// disimpan paling sering tiap 15 menit di rekap/<aplikasi>/kini.json. Hari yang sudah lewat ditambahkan sebagai satu
// baris di rekap/<aplikasi>/<tahun>.jsonl, sekitar 1 MB setahun.
// Alamat pengunjung tidak pernah disimpan: yang ada hanya sidik untuk menaksir jumlahnya.

const (
	jedaRekap   = 15 * time.Minute // supaya microSD tidak cepat aus
	bitSidik    = 10               // 1024 kotak: taksirannya meleset sekitar 3%
	maksGalat   = 50               // macam galat yang diingat tiap jenis selama harinya berjalan
	arsipGalat  = 15               // yang ikut disimpan tiap jenis setelah harinya lewat
	jawabGalat  = 50               // yang diberikan tiap jenis dalam satu jawaban
	galatServer = "server"         // jawaban 5xx
	galatMinta  = "halaman"        // jawaban 4xx, misalnya halaman yang tidak ada
	galatWAF    = "waf"            // ditolak sebelum sampai ke aplikasinya
)

// sidik menaksir jumlah pengunjung berbeda (HyperLogLog). Dua sidik bisa digabung, jadi pengunjung yang datang
// tiap hari tetap dihitung satu dalam sebulan.
type sidik []byte

func (s *sidik) tambah(ip netip.Addr) {
	if len(*s) != 1<<bitSidik {
		*s = make(sidik, 1<<bitSidik)
	}
	b := ip.As16()
	x := binary.LittleEndian.Uint64(b[:8])*0x9e3779b97f4a7c15 ^ binary.LittleEndian.Uint64(b[8:])
	for _, k := range []uint64{0xbf58476d1ce4e5b9, 0x94d049bb133111eb} { // diaduk supaya alamat yang berurutan tersebar rata
		x = (x ^ x>>30) * k
		x ^= x >> 27
	}
	x ^= x >> 31
	i := x >> (64 - bitSidik)
	(*s)[i] = max((*s)[i], byte(bits.LeadingZeros64(x<<bitSidik|1<<(bitSidik-1))+1))
}

func (s *sidik) gabung(l sidik) {
	if len(l) != 1<<bitSidik {
		return
	}
	if len(*s) != len(l) {
		*s = slices.Clone(l)
		return
	}
	for i, x := range l {
		(*s)[i] = max((*s)[i], x)
	}
}

func (s sidik) jumlah() int {
	const m = 1 << bitSidik
	if len(s) != m {
		return 0
	}
	nol, n := 0, 0.0
	for _, x := range s {
		if x == 0 {
			nol++
		}
		n += math.Ldexp(1, -int(x))
	}
	e := 0.7213 / (1 + 1.079/m) * m * m / n
	if e <= 2.5*m && nol > 0 {
		e = m * math.Log(m/float64(nol))
	}
	return int(math.Round(e))
}

type jamRekap struct {
	Minta   int `json:"m,omitempty"`
	Tamu    int `json:"t,omitempty"`
	Server  int `json:"s,omitempty"` // jawaban 5xx
	Halaman int `json:"h,omitempty"` // jawaban 4xx
	Tolak   int `json:"w,omitempty"` // ditolak WAF
	Jawab   int `json:"j,omitempty"` // milidetik
}

// GalatRekap adalah satu macam permintaan yang gagal: alamat dan jawaban yang sama dijumlahkan.
type GalatRekap struct {
	Jenis  string `json:"jenis"` // server, halaman, waf
	Status int    `json:"status"`
	Metode string `json:"metode"`
	Jalur  string `json:"jalur"`            // tanpa isian di belakang tanda tanya, karena sering berisi token
	Aturan string `json:"aturan,omitempty"` // aturan WAF yang menolaknya
	Jumlah int    `json:"jumlah"`
	Akhir  int64  `json:"terakhir"` // detik Unix
}

func (g *GalatRekap) sama(x *GalatRekap) bool {
	return g.Status == x.Status && g.Jenis == x.Jenis && g.Jalur == x.Jalur && g.Metode == x.Metode && g.Aturan == x.Aturan
}

type hariRekap struct {
	Tgl     int          `json:"tgl"`   // 20261225. Harus yang pertama, lihat tglBaris
	Mulai   int64        `json:"mulai"` // pengenal catatan ini
	Jam     [24]jamRekap `json:"jam"`
	Lama    emberRekap   `json:"lama"`
	Tamu    sidik        `json:"tamu,omitempty"`
	Galat   []GalatRekap `json:"galat,omitempty"`
	JamKini int          `json:"jam_kini"`
	TamuJam sidik        `json:"tamu_jam,omitempty"` // hanya selama harinya berjalan
	LamaJam *emberRekap  `json:"lama_jam,omitempty"`
}

type emberRekap [emberLalin]uint32

func (e *emberRekap) gabung(x *emberRekap) {
	for i, n := range x {
		e[i] += n
	}
}

func angkaTgl(t time.Time) int { y, m, d := t.Date(); return y*10000 + int(m)*100 + d }

// tutupJam menuliskan pengunjung dan waktu jawab jam yang sedang berjalan ke ringkasannya.
func (h *hariRekap) tutupJam() {
	j := &h.Jam[h.JamKini]
	j.Tamu = max(j.Tamu, h.TamuJam.jumlah())
	if h.LamaJam != nil {
		if ms := p95Ember(h.LamaJam[:]); ms != nil {
			j.Jawab = *ms
		}
	}
}

// salin memberi salinan yang boleh dibaca tanpa memegang kunci, dengan jam yang sedang berjalan sudah diringkas.
func (h *hariRekap) salin() *hariRekap {
	x := *h
	x.tutupJam()
	x.Tamu, x.TamuJam, x.Galat = slices.Clone(h.Tamu), slices.Clone(h.TamuJam), slices.Clone(h.Galat)
	if h.LamaJam != nil {
		l := *h.LamaJam
		x.LamaJam = &l
	}
	return &x
}

func (h *hariRekap) catatGalat(x GalatRekap) {
	rapi := func(s string, n int) string {
		if len(s) > n {
			s = s[:n] + "..."
		}
		return strings.ToValidUTF8(s, "?")
	}
	x.Jumlah, x.Jalur, x.Metode = 1, rapi(x.Jalur, 160), rapi(x.Metode, 12)
	banyak, buang := 0, -1
	for i := range h.Galat {
		g := &h.Galat[i]
		if g.sama(&x) {
			g.Jumlah++
			g.Akhir = x.Akhir
			return
		}
		if g.Jenis == x.Jenis {
			banyak++
			if g.Jumlah == 1 && (buang < 0 || g.Akhir < h.Galat[buang].Akhir) {
				buang = i
			}
		}
	}
	// Disalin supaya tidak menahan seluruh kepala permintaannya di RAM.
	x.Jalur, x.Metode = strings.Clone(x.Jalur), strings.Clone(x.Metode)
	if banyak < maksGalat {
		h.Galat = append(h.Galat, x)
	} else if buang >= 0 { // penuh: yang baru sekali terjadi dan paling lama diganti
		h.Galat[buang] = x
	}
}

// pilihGalat mengambil n macam yang paling sering dari tiap jenis, yang terbaru di depan.
func pilihGalat(l []GalatRekap, n int) []GalatRekap {
	l = slices.Clone(l)
	slices.SortStableFunc(l, func(a, b GalatRekap) int { return b.Jumlah - a.Jumlah })
	sudah, out := map[string]int{}, []GalatRekap{}
	for _, g := range l {
		if sudah[g.Jenis]++; sudah[g.Jenis] <= n {
			out = append(out, g)
		}
	}
	slices.SortStableFunc(out, func(a, b GalatRekap) int { return cmp.Compare(b.Akhir, a.Akhir) })
	return out
}

// ---- mencatat, dipanggil dengan c.mu dipegang ----

// ganti memindahkan catatan hari yang sudah lewat ke antrean arsip.
func (a *lalinApp) ganti(t time.Time) {
	h := a.rekap
	if h == nil || h.Tgl == angkaTgl(t) {
		return
	}
	h.tutupJam()
	h.TamuJam, h.LamaJam, h.Galat = nil, nil, pilihGalat(h.Galat, arsipGalat)
	a.arsip, a.rekap, a.kotor = append(a.arsip, h), nil, true
}

func (a *lalinApp) hariIni(t time.Time) *hariRekap {
	a.ganti(t)
	if a.rekap == nil {
		a.rekap = &hariRekap{Tgl: angkaTgl(t), Mulai: t.UnixNano(), JamKini: t.Hour()}
	}
	h := a.rekap
	if h.JamKini != t.Hour() {
		h.tutupJam()
		h.JamKini, h.TamuJam, h.LamaJam = t.Hour(), nil, nil
	}
	if h.LamaJam == nil {
		h.LamaJam = &emberRekap{}
	}
	a.kotor = true
	return h
}

func (a *lalinApp) catatRekap(t time.Time, ip netip.Addr, status, ember int, metode, jalur string) {
	h := a.hariIni(t)
	j := &h.Jam[h.JamKini]
	j.Minta++
	h.Lama[ember]++
	h.LamaJam[ember]++
	h.Tamu.tambah(ip)
	h.TamuJam.tambah(ip)
	switch {
	case status >= 500:
		j.Server++
		h.catatGalat(GalatRekap{Jenis: galatServer, Status: status, Metode: metode, Jalur: jalur, Akhir: t.Unix()})
	case status >= 400:
		j.Halaman++
		h.catatGalat(GalatRekap{Jenis: galatMinta, Status: status, Metode: metode, Jalur: jalur, Akhir: t.Unix()})
	}
}

// ditolak mencatat permintaan yang dihentikan WAF. Yang ditolak tidak ikut dihitung sebagai permintaan atau pengunjung.
func (c *pencatatLalin) ditolak(nama string, status int, metode, jalur, aturan string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := c.kini()
	h := c.app(nama).hariIni(t)
	h.Jam[h.JamKini].Tolak++
	h.catatGalat(GalatRekap{Jenis: galatWAF, Status: status, Metode: metode, Jalur: jalur, Aturan: aturan, Akhir: t.Unix()})
}

// ---- menyimpan ----

const berkasKini = "kini.json"

// muat membaca hari yang belum selesai saat panel terakhir berhenti.
func (c *pencatatLalin) muat(folder string) {
	c.folder = folder
	l, _ := filepath.Glob(filepath.Join(folder, "*", berkasKini))
	for _, f := range l {
		h := &hariRekap{}
		b, err := os.ReadFile(f)
		if err != nil || json.Unmarshal(b, h) != nil || h.Tgl == 0 || h.JamKini < 0 || h.JamKini > 23 {
			continue
		}
		c.app(filepath.Base(filepath.Dir(f))).rekap = h
	}
}

// simpan menulis yang berubah. Dipanggil semenit sekali dari Latar, dan dengan paksa saat panel berhenti.
func (c *pencatatLalin) simpan(paksa bool) error {
	if c.folder == "" {
		return nil
	}
	c.tulis.Lock()
	defer c.tulis.Unlock()
	type kerja struct {
		nama  string
		a     *lalinApp
		arsip []*hariRekap
		kini  *hariRekap
	}
	var l []kerja
	c.mu.Lock()
	t := c.kini()
	for nama, a := range c.isi {
		a.ganti(t)
		if !a.kotor || !paksa && t.Sub(a.disimpan).Abs() < jedaRekap {
			continue
		}
		k := kerja{nama: nama, a: a, arsip: slices.Clone(a.arsip)} // yang di arsip tidak diubah lagi
		if a.rekap != nil {
			k.kini = a.rekap.salin()
		}
		a.kotor, a.disimpan = false, t
		l = append(l, k)
	}
	c.mu.Unlock()
	var galat error
	for _, k := range l {
		err := c.tulisArsip(k.nama, k.arsip)
		if err == nil { // dilepas sekarang juga, supaya tidak tertulis lagi kalau yang berikut ini gagal
			c.mu.Lock()
			k.a.arsip = k.a.arsip[len(k.arsip):]
			c.mu.Unlock()
			err = c.tulisKini(k.nama, k.kini)
		}
		if err != nil {
			c.mu.Lock()
			k.a.kotor = true
			c.mu.Unlock()
			galat = errors.Join(galat, err)
		}
	}
	return galat
}

func (c *pencatatLalin) tulisArsip(nama string, arsip []*hariRekap) error {
	folder := filepath.Join(c.folder, nama)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	for len(arsip) > 0 {
		tahun, isi, n := arsip[0].Tgl/10000, bytes.Buffer{}, 0
		for ; n < len(arsip) && arsip[n].Tgl/10000 == tahun; n++ {
			b, err := json.Marshal(arsip[n])
			if err != nil {
				return err
			}
			// Diawali baris baru, supaya baris yang terpotong saat STB mati mendadak tidak ikut merusak yang ini.
			isi.WriteByte('\n')
			isi.Write(b)
			isi.WriteByte('\n')
		}
		arsip = arsip[n:]
		f, err := os.OpenFile(filepath.Join(folder, strconv.Itoa(tahun)+".jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, err = f.Write(isi.Bytes())
		if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
			return err
		}
	}
	return nil
}

func (c *pencatatLalin) tulisKini(nama string, kini *hariRekap) error {
	f := filepath.Join(c.folder, nama, berkasKini)
	if kini == nil {
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	b, err := json.Marshal(kini)
	if err != nil {
		return err
	}
	return tulisUtuh(f, b)
}

// lupakan menghapus semua catatan satu aplikasi, supaya aplikasi baru dengan nama yang sama mulai dari nol.
func (c *pencatatLalin) lupakan(nama string) error {
	c.tulis.Lock()
	defer c.tulis.Unlock()
	c.mu.Lock()
	delete(c.isi, nama)
	c.mu.Unlock()
	if c.folder == "" {
		return nil
	}
	return os.RemoveAll(filepath.Join(c.folder, nama))
}

// ---- membaca ----

// tglBaris membaca tanggal satu baris arsip tanpa mengurai seluruh isinya.
func tglBaris(b []byte) int {
	s, ok := bytes.CutPrefix(b, []byte(`{"tgl":`))
	if !ok || len(s) < 8 {
		return 0
	}
	n, _ := strconv.Atoi(string(s[:8]))
	return n
}

// bacaArsip memanggil f untuk tiap baris arsip yang utuh. Isi b hanya berlaku selama f berjalan.
func bacaArsip(berkas string, f func(tgl int, b []byte) (lanjut bool)) error {
	r, err := os.Open(berkas)
	if err != nil {
		return err
	}
	defer r.Close()
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 16<<10), 1<<20)
	for s.Scan() {
		if tgl := tglBaris(s.Bytes()); tgl != 0 && !f(tgl, s.Bytes()) {
			return nil
		}
	}
	return s.Err()
}

// tiapHari memanggil f untuk tiap hari yang tercatat sejak dari sampai sebelum batas, dan memberi tanggal catatan
// pertama. Arsipnya dibaca baris demi baris, jadi rekap setahun tidak menumpuk di RAM.
func (c *pencatatLalin) tiapHari(nama string, dari, batas int, f func(*hariRekap)) (sejak int, err error) {
	var ingat []*hariRekap
	c.mu.Lock()
	if a := c.isi[nama]; a != nil {
		ingat = slices.Clone(a.arsip)
		if a.rekap != nil {
			ingat = append(ingat, a.rekap.salin())
		}
	}
	c.mu.Unlock()
	// Hari yang sama bisa tertulis dua kali kalau STB mati tepat setelah menyimpannya. Yang pertama yang lengkap.
	sudah := map[int64]bool{}
	berkas, _ := filepath.Glob(filepath.Join(c.folder, nama, "[0-9]*.jsonl"))
	slices.Sort(berkas)
	for _, b := range berkas {
		tahun, _ := strconv.Atoi(strings.TrimSuffix(filepath.Base(b), ".jsonl"))
		perlu := tahun >= dari/10000 && tahun <= batas/10000
		if !perlu && sejak != 0 {
			continue
		}
		if err := bacaArsip(b, func(tgl int, b []byte) bool {
			if sejak == 0 {
				sejak = tgl
			}
			if h := (&hariRekap{}); tgl >= dari && tgl < batas && json.Unmarshal(b, h) == nil && !sudah[h.Mulai] {
				sudah[h.Mulai] = true
				f(h)
			}
			return perlu
		}); err != nil {
			return 0, err
		}
	}
	for _, h := range ingat {
		if sejak == 0 || h.Tgl < sejak {
			sejak = h.Tgl
		}
		if h.Tgl >= dari && h.Tgl < batas && !sudah[h.Mulai] {
			f(h)
		}
	}
	return sejak, nil
}

// AngkaRekap adalah jumlah selama satu jam, hari, bulan, atau seluruh rentangnya.
type AngkaRekap struct {
	Permintaan   int  `json:"permintaan"`
	Pengunjung   int  `json:"pengunjung"` // pengunjung berbeda, taksiran
	GalatServer  int  `json:"galat_server"`
	GalatHalaman int  `json:"galat_halaman"`
	Ditolak      int  `json:"ditolak"`
	JawabMS      *int `json:"jawab_ms"` // 95% permintaan dijawab dalam sekian milidetik. null: tidak ada permintaan

	tamu sidik
	lama emberRekap
}

func (x *AngkaRekap) tambahJam(j *jamRekap) {
	x.Permintaan += j.Minta
	x.GalatServer += j.Server
	x.GalatHalaman += j.Halaman
	x.Ditolak += j.Tolak
}

func (x *AngkaRekap) tambahHari(h *hariRekap) {
	for i := range h.Jam {
		x.tambahJam(&h.Jam[i])
	}
	x.tamu.gabung(h.Tamu)
	x.lama.gabung(&h.Lama)
}

func (x *AngkaRekap) selesai() { x.Pengunjung, x.JawabMS = x.tamu.jumlah(), p95Ember(x.lama[:]) }

type TitikRekap struct {
	Waktu string `json:"waktu"` // 2026-12-25, atau 2026-12-25T07:00 untuk rekap harian
	AngkaRekap
}

// RekapApp adalah jawaban aplikasi_rekap.
type RekapApp struct {
	Rentang    string       `json:"rentang"`
	Dari       string       `json:"dari"`
	Sampai     string       `json:"sampai"` // hari terakhirnya, ikut terhitung
	Sejak      string       `json:"sejak"`  // hari pertama yang tercatat. Kosong: belum ada catatan
	Kini       string       `json:"kini"`   // jam sekarang di STB, 2026-12-25T14:05. Titik setelahnya belum terjadi
	Tercatat   bool         `json:"tercatat"`
	Titik      []TitikRekap `json:"titik"`
	Total      AngkaRekap   `json:"total"`
	Sebelumnya *AngkaRekap  `json:"sebelumnya"` // rentang sebelumnya secara utuh. null: belum ada catatan
	Galat      []GalatRekap `json:"galat"`
}

var pilihanRentang = []string{"hari", "minggu", "bulan", "tahun"}

// batasRentang memberi awal rentang yang memuat t dan awal rentang sebelum dan sesudahnya. Minggu dimulai hari Senin.
func batasRentang(rentang string, t time.Time) (lalu, dari, batas time.Time) {
	y, m, d := t.Date()
	tgl := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }
	switch rentang {
	case "minggu":
		d -= (int(t.Weekday()) + 6) % 7
		return tgl(y, m, d-7), tgl(y, m, d), tgl(y, m, d+7)
	case "bulan":
		return tgl(y, m-1, 1), tgl(y, m, 1), tgl(y, m+1, 1)
	case "tahun":
		return tgl(y-1, 1, 1), tgl(y, 1, 1), tgl(y+1, 1, 1)
	}
	return tgl(y, m, d-1), tgl(y, m, d), tgl(y, m, d+1)
}

func (c *pencatatLalin) rekap(nama, rentang string, t time.Time) (*RekapApp, error) {
	lalu, dari, batas := batasRentang(rentang, t)
	x := &RekapApp{Rentang: rentang, Kini: c.kini().Format("2006-01-02T15:04"), Dari: dari.Format(time.DateOnly), Sampai: batas.AddDate(0, 0, -1).Format(time.DateOnly)}
	ke := map[int]int{} // tanggal atau bulan ke nomor titiknya
	switch rentang {
	case "hari":
		for j := range 24 {
			x.Titik = append(x.Titik, TitikRekap{Waktu: fmt.Sprintf("%sT%02d:00", x.Dari, j)})
		}
	case "tahun":
		for w := dari; w.Before(batas); w = w.AddDate(0, 1, 0) {
			ke[angkaTgl(w)/100] = len(x.Titik)
			x.Titik = append(x.Titik, TitikRekap{Waktu: w.Format(time.DateOnly)})
		}
	default:
		for w := dari; w.Before(batas); w = w.AddDate(0, 0, 1) {
			ke[angkaTgl(w)] = len(x.Titik)
			x.Titik = append(x.Titik, TitikRekap{Waktu: w.Format(time.DateOnly)})
		}
	}
	var sebelum AngkaRekap
	awal, adaLalu := angkaTgl(dari), false
	galat := map[GalatRekap]*GalatRekap{}
	sejak, err := c.tiapHari(nama, angkaTgl(lalu), angkaTgl(batas), func(h *hariRekap) {
		if h.Tgl < awal {
			adaLalu = true
			sebelum.tambahHari(h)
			return
		}
		x.Total.tambahHari(h)
		switch rentang {
		case "hari":
			for i := range h.Jam {
				a, j := &x.Titik[i].AngkaRekap, &h.Jam[i]
				a.tambahJam(j)
				a.Pengunjung = max(a.Pengunjung, j.Tamu)
				if j.Minta > 0 && (a.JawabMS == nil || *a.JawabMS < j.Jawab) {
					a.JawabMS = &j.Jawab
				}
			}
		case "tahun":
			x.Titik[ke[h.Tgl/100]].tambahHari(h)
		default:
			x.Titik[ke[h.Tgl]].tambahHari(h)
		}
		for _, g := range h.Galat {
			k := g
			k.Jumlah, k.Akhir = 0, 0
			if l := galat[k]; l != nil {
				l.Jumlah, l.Akhir = l.Jumlah+g.Jumlah, max(l.Akhir, g.Akhir)
			} else {
				galat[k] = &g
			}
		}
	})
	if err != nil {
		return nil, err
	}
	if rentang != "hari" {
		for i := range x.Titik {
			x.Titik[i].selesai()
		}
	}
	x.Total.selesai()
	if adaLalu {
		sebelum.selesai()
		x.Sebelumnya = &sebelum
	}
	if sejak != 0 {
		x.Sejak = fmt.Sprintf("%04d-%02d-%02d", sejak/10000, sejak/100%100, sejak%100)
	}
	l := make([]GalatRekap, 0, len(galat))
	for _, g := range galat {
		l = append(l, *g)
	}
	slices.SortFunc(l, func(a, b GalatRekap) int { return strings.Compare(a.Jalur, b.Jalur) }) // supaya urutannya tidak berganti-ganti
	x.Galat = pilihGalat(l, jawabGalat)
	return x, nil
}

var polaTanggal = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)

func (p *Panel) opRekap(nama Param) *Operasi {
	return &Operasi{ID: "aplikasi_rekap", Judul: "Rekap lalu lintas aplikasi", Metode: http.MethodGet, Jalur: "/aplikasi/{nama}/rekap", Izin: IzinBaca,
		Param: []Param{nama,
			{Nama: "rentang", Jenis: "string", Ket: "hari: per jam. minggu dan bulan: per hari. tahun: per bulan", Pilihan: pilihanRentang, Bawaan: "hari"},
			{Nama: "tanggal", Jenis: "string", Ket: "Tanggal mana saja di dalam rentangnya, misalnya 2026-12-25. Kosong: hari ini", Pola: polaTanggal, PolaKet: "contoh yang benar 2026-12-25"}},
		Ket: "Permintaan, pengunjung, waktu jawab, dan jawaban galat satu aplikasi selama satu hari, minggu, bulan, atau tahun, beserta jumlah rentang sebelumnya dan catatan galatnya. Pengunjung adalah taksiran dengan selisih sekitar 3%. Hanya menghitung yang datang lewat alamat publik selama pencatatan menyala.",
		Jalan: func(_ context.Context, a Arg) (any, error) {
			n, t := a.S("nama"), p.lalin.kini()
			if _, err := p.spekApp(n); err != nil {
				return nil, err
			}
			if s := a.S("tanggal"); s != "" {
				var err error
				if t, err = time.Parse(time.DateOnly, s); err != nil || t.Year() < 2000 {
					return nil, galat(400, "tanggal %s tidak ada", s)
				}
			}
			x, err := p.lalin.rekap(n, a.S("rentang"), t)
			if err != nil {
				return nil, err
			}
			x.Tercatat = slices.ContainsFunc(p.alamatApp(n), p.lewatPintu)
			return x, nil
		}}
}
