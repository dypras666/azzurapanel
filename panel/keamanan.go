package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Tambalan keamanan dipasang sekali sehari oleh azzurakeamanan.timer, lalu prosesnya selesai. Yang disentuh hanya paket
// dari arsip keamanan Debian. Kernel dan paket boot di STB ini datang dari Armbian, jadi tidak pernah ikut diperbarui.

// PaketTambalan adalah satu paket yang diperbarui. Dari kosong berarti paketnya belum terpasang.
type PaketTambalan struct {
	Nama string `json:"nama"`
	Dari string `json:"dari"`
	Ke   string `json:"ke"`
}

// GagalKeamanan: paket yang dilewati, atau layanan yang tidak bisa dimulai ulang.
type GagalKeamanan struct {
	Nama  string `json:"nama"`
	Sebab string `json:"sebab"`
}

// HasilKeamanan adalah catatan satu kali jalan. Waktu dicatat saat selesai, karena jam STB bisa belum benar sesaat setelah menyala.
type HasilKeamanan struct {
	Waktu        time.Time       `json:"waktu"`
	Berhasil     bool            `json:"berhasil"`
	Pesan        string          `json:"pesan"`
	Paket        []PaketTambalan `json:"paket"`
	Gagal        []GagalKeamanan `json:"gagal"`
	DimulaiUlang []string        `json:"dimulai_ulang"`
	UlangSTB     bool            `json:"ulang_stb"`
	LamaDetik    int             `json:"lama_detik"`
}

// RingkasKeamanan adalah bentuk pendeknya untuk riwayat.
type RingkasKeamanan struct {
	Waktu    time.Time `json:"waktu"`
	Berhasil bool      `json:"berhasil"`
	Pesan    string    `json:"pesan"`
	Jumlah   int       `json:"jumlah"` // paket yang diperbarui
}

type berkasKeamanan struct {
	HasilKeamanan
	Riwayat []RingkasKeamanan `json:"riwayat"` // yang terbaru di depan
}

const (
	namaBerkasKeamanan = "keamanan.json"
	batasRiwayatAman   = 10
	jadwalKeamanan     = "Tiap hari sekitar pukul 05.00"
	batasBasiKeamanan  = 3 * 24 * time.Hour
)

// ---- bagian panel ----

// waktuMenyala memberi saat STB terakhir dinyalakan, atau waktu nol kalau tidak diketahui.
var waktuMenyala = func() time.Time {
	b, _ := os.ReadFile("/proc/uptime")
	f := strings.Fields(string(b))
	if len(f) == 0 {
		return time.Time{}
	}
	d, err := strconv.ParseFloat(f[0], 64)
	if err != nil {
		return time.Time{}
	}
	return time.Now().Add(-time.Duration(d * float64(time.Second)))
}

func bacaBerkasKeamanan(folder string) *berkasKeamanan {
	b, err := os.ReadFile(filepath.Join(folder, namaBerkasKeamanan))
	if err != nil {
		return nil
	}
	h := &berkasKeamanan{}
	if json.Unmarshal(b, h) != nil || h.Waktu.IsZero() {
		return nil
	}
	return h
}

// hasilKeamanan memberi catatan terakhir, atau nil kalau belum pernah berjalan.
func (p *Panel) hasilKeamanan() *berkasKeamanan {
	if p.demo {
		return contohKeamanan(time.Now())
	}
	h := bacaBerkasKeamanan(p.folder)
	if h != nil && waktuMenyala().After(h.Waktu) { // sudah dinyalakan ulang sejak itu
		h.UlangSTB = false
	}
	return h
}

func contohKeamanan(kini time.Time) *berkasKeamanan {
	w := time.Date(kini.Year(), kini.Month(), kini.Day(), 5, 12, 0, 0, kini.Location())
	if w.After(kini) {
		w = w.AddDate(0, 0, -1)
	}
	h := &berkasKeamanan{HasilKeamanan: HasilKeamanan{Waktu: w, Berhasil: true, Pesan: "3 tambalan keamanan dipasang", LamaDetik: 74, Gagal: []GagalKeamanan{}, DimulaiUlang: []string{"cron.service", "ssh.service"},
		Paket: []PaketTambalan{{"libssl3t64", "3.5.4-1~deb13u1", "3.5.4-1~deb13u2"}, {"openssl", "3.5.4-1~deb13u1", "3.5.4-1~deb13u2"}, {"sudo", "1.9.16p2-3", "1.9.16p2-3+deb13u1"}}}}
	h.Riwayat = []RingkasKeamanan{{w, true, h.Pesan, 3}, {w.AddDate(0, 0, -1), true, "Tidak ada tambalan baru", 0}, {w.AddDate(0, 0, -2), true, "1 tambalan keamanan dipasang", 1}}
	return h
}

// opsKeamanan: keamanan_lihat (GET /keamanan) dan keamanan_jalankan (POST /keamanan/jalankan).
func (p *Panel) opsKeamanan() []*Operasi {
	return []*Operasi{
		{ID: "keamanan_lihat", Judul: "Lihat pembaruan keamanan", Metode: "GET", Jalur: "/keamanan", Izin: IzinBaca,
			Ket: "Hasil pemasangan tambalan keamanan Debian yang terakhir, riwayat 10 kali terakhir, dan jadwalnya. Kalau ulang_stb true, sebagian program baru memakai tambalannya setelah STB dinyalakan ulang.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				out := map[string]any{"aktif": p.modulAktif("pembaruan"), "jadwal": jadwalKeamanan, "terakhir": nil, "riwayat": []RingkasKeamanan{}}
				if h := p.hasilKeamanan(); h != nil {
					out["terakhir"] = h.HasilKeamanan
					if h.Riwayat != nil {
						out["riwayat"] = h.Riwayat
					}
				}
				return out, nil
			}},
		{ID: "keamanan_jalankan", Judul: "Pasang tambalan keamanan sekarang", Metode: "POST", Jalur: "/keamanan/jalankan", Izin: IzinPenuh,
			Ket: "Memeriksa dan memasang tambalan keamanan Debian sekarang, tanpa menunggu jadwalnya. Hanya paket dari arsip keamanan Debian yang diperbarui. Kernel dan paket boot dari Armbian tidak disentuh, tidak ada paket yang dihapus, dan STB tidak dinyalakan ulang. Layanan yang memakai pustaka lama dimulai ulang sebentar.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				if err := p.butuhModul("pembaruan"); err != nil {
					return nil, err
				}
				if err := p.mesinPlugin.Segarkan(ctx, unitKeamanan, false); err != nil {
					return nil, err
				}
				return beres("Pembaruan keamanan berjalan di latar belakang. Hasilnya muncul dalam beberapa menit"), nil
			}},
	}
}

// periksaKeamanan menambahkan saran ke pemeriksaan server, misalnya STB perlu dinyalakan ulang setelah pembaruan.
func (p *Panel) periksaKeamanan(tambah func(tingkat, bagian, saran, judul string, a ...any)) {
	h := p.hasilKeamanan()
	if h == nil {
		return
	}
	if p.modulAktif("pembaruan") {
		if !h.Berhasil {
			tambah("awas", "pembaruan", "Pastikan STB tersambung ke internet, lalu jalankan lagi pembaruan keamanan. Penyebabnya: "+potong(h.Pesan, 200), "Pembaruan keamanan terakhir gagal")
		} else if lama := time.Since(h.Waktu); lama > batasBasiKeamanan {
			tambah("awas", "pembaruan", "Jalankan pembaruan keamanan sekarang, atau matikan lalu nyalakan lagi bagian Pembaruan keamanan.", "Tambalan keamanan sudah %d hari tidak diperiksa", int(lama.Hours()/24))
		}
	}
	if h.UlangSTB {
		tambah("awas", "ringkasan", "Nyalakan ulang STB saat senggang supaya tambalan keamanan terakhir dipakai semua program", "STB perlu dinyalakan ulang")
	}
}

// rinciKeamanan: satu kalimat untuk daftar bagian panel, misalnya "Terakhir kemarin 05.12: 3 paket diperbarui".
func (p *Panel) rinciKeamanan() string { return kalimatKeamanan(p.hasilKeamanan(), time.Now()) }

func kalimatKeamanan(h *berkasKeamanan, kini time.Time) string {
	if h == nil {
		return "Belum pernah berjalan. " + jadwalKeamanan
	}
	isi := "tidak ada tambalan baru"
	if !h.Berhasil {
		isi = "gagal"
	} else if len(h.Paket) > 0 {
		isi = fmt.Sprintf("%d paket diperbarui", len(h.Paket))
	} else if len(h.Gagal) > 0 {
		isi = fmt.Sprintf("%d paket dilewati", len(h.Gagal))
	}
	return "Terakhir " + hariLalu(h.Waktu, kini) + ": " + isi
}

func hariLalu(w, kini time.Time) string {
	w = w.In(kini.Location())
	jam := w.Format("15.04")
	switch w.Format(time.DateOnly) {
	case kini.Format(time.DateOnly):
		return "hari ini " + jam
	case kini.AddDate(0, 0, -1).Format(time.DateOnly):
		return "kemarin " + jam
	}
	return fmt.Sprintf("%d %s %s", w.Day(), []string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}[w.Month()-1], jam)
}

// ---- dijalankan azzurakeamanan.service sebagai root, di luar kotak pasir panel ----

// mesinKeamanan mengumpulkan semua yang menyentuh sistem, supaya langkahnya bisa diuji tanpa STB.
type mesinKeamanan struct {
	perintah func(nama string, arg ...string) (string, error) // keluaran lengkap, termasuk pesan kesalahan
	pasang   func(arg ...string) error                        // apt-get yang benar-benar memasang
	proc     fs.FS
}

func mesinKeamananAsli() *mesinKeamanan {
	return &mesinKeamanan{proc: os.DirFS("/proc"), pasang: jalankanApt, perintah: func(nama string, arg ...string) (string, error) {
		if nama == "apt-get" {
			arg = append([]string{"-q", "-o", "DPkg::Lock::Timeout=900"}, arg...)
		}
		c := exec.Command(nama, arg...)
		c.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive", "LC_ALL=C.UTF-8")
		b, err := c.CombinedOutput()
		return string(b), err
	}}
}

// keamananRoot dijalankan azzurakeamanan.service sebagai root: memasang tambalan keamanan Debian yang tersedia.
// Dengan AZZURA_SIMULASI=1 hanya daftar paket yang disegarkan, lalu rencananya ditulis ke layar.
func keamananRoot(folder string) error {
	m := mesinKeamananAsli()
	if os.Getenv("AZZURA_SIMULASI") == "1" {
		return m.simulasi()
	}
	mulai := time.Now()
	h, err := m.jalankan()
	h.LamaDetik, h.Waktu = int(time.Since(mulai).Seconds()), time.Now()
	if e := catatKeamanan(folder, h); err == nil && e != nil {
		err = fmt.Errorf("hasilnya tidak bisa dicatat: %w", e)
	}
	if err == nil {
		fmt.Println(h.Pesan)
	}
	return err
}

func catatKeamanan(folder string, h HasilKeamanan) error {
	b := berkasKeamanan{HasilKeamanan: h, Riwayat: []RingkasKeamanan{{h.Waktu, h.Berhasil, h.Pesan, len(h.Paket)}}}
	if lama := bacaBerkasKeamanan(folder); lama != nil {
		b.Riwayat = append(b.Riwayat, lama.Riwayat...)
		b.Riwayat = b.Riwayat[:min(len(b.Riwayat), batasRiwayatAman)]
	}
	isi, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(folder, namaBerkasKeamanan)
	if err := tulisUtuh(path, isi); err != nil {
		return err
	}
	return os.Chmod(path, 0o644)
}

func (m *mesinKeamanan) jalankan() (HasilKeamanan, error) {
	h := HasilKeamanan{Paket: []PaketTambalan{}, Gagal: []GagalKeamanan{}, DimulaiUlang: []string{}}
	paket, lewat, err := m.rencana()
	h.Gagal = append(h.Gagal, lewat...)
	if err == nil && len(paket) > 0 {
		var gagal []GagalKeamanan
		h.Paket, gagal, err = m.pasangTambalan(paket)
		h.Gagal = append(h.Gagal, gagal...)
	}
	ulang, tunda := m.layananLama()
	if err == nil && len(h.Paket) > 0 {
		for _, u := range ulang {
			fmt.Println("Memulai ulang " + u)
			if s, e := m.perintah("systemctl", "try-restart", u); e != nil {
				h.Gagal = append(h.Gagal, GagalKeamanan{u, "tidak bisa dimulai ulang: " + potong(sebabApt(s, e), 200)})
				tunda = append(tunda, u)
			} else {
				h.DimulaiUlang = append(h.DimulaiUlang, u)
			}
		}
	} else { // pustaka lamanya bukan dari pembaruan yang baru selesai, jadi layanannya tidak diganggu
		tunda = append(tunda, ulang...)
	}
	if h.UlangSTB = len(tunda) > 0; h.UlangSTB {
		fmt.Println("Masih memakai pustaka lama sampai STB dinyalakan ulang: " + strings.Join(tunda, ", "))
	}
	h.Berhasil = err == nil
	if err != nil {
		h.Pesan = err.Error()
	} else {
		h.Pesan = pesanKeamanan(len(h.Paket), len(lewat))
	}
	return h, err
}

func pesanKeamanan(dipasang, dilewati int) string {
	s := "Tidak ada tambalan baru"
	if dipasang > 0 {
		s = fmt.Sprintf("%d tambalan keamanan dipasang", dipasang)
	} else if dilewati > 0 {
		s = "Tidak ada tambalan yang bisa dipasang"
	}
	if dilewati > 0 {
		s += fmt.Sprintf(", %d dilewati", dilewati)
	}
	return s
}

// simulasi menampilkan rencananya tanpa memasang, memulai ulang, atau mencatat apa pun.
func (m *mesinKeamanan) simulasi() error {
	paket, lewat, err := m.rencana()
	if err != nil {
		return err
	}
	fmt.Println("Simulasi: " + strconv.Itoa(len(paket)) + " tambalan akan dipasang")
	for _, x := range paket {
		fmt.Printf("  %s %s -> %s\n", x.Nama, x.Dari, x.Ke)
	}
	for _, x := range lewat {
		fmt.Printf("  dilewati: %s, %s\n", x.Nama, x.Sebab)
	}
	// Yang akan dimulai ulang adalah layanan yang kini memakai pustaka dari paket-paket itu.
	isi := map[string]bool{}
	for _, x := range paket {
		s, _ := m.perintah("dpkg-query", "-L", x.Nama)
		for _, l := range strings.Split(s, "\n") {
			isi[jalurPustaka(l)] = true
		}
	}
	ulang, tunda := m.pilahLayanan(pemakaiPustaka(m.proc, func(jalur string, terhapus bool) bool { return terhapus || isi[jalurPustaka(jalur)] }))
	tulis := func(judul string, l []string) {
		if len(l) == 0 {
			l = []string{"tidak ada"}
		}
		fmt.Println(judul + strings.Join(l, ", "))
	}
	tulis("Layanan yang akan dimulai ulang: ", ulang)
	tulis("Baru memakai tambalannya setelah STB dinyalakan ulang: ", tunda)
	return nil
}

// rencana menyegarkan daftar paket, lalu memilih tambalan yang bisa dipasang tanpa menghapus atau menambah paket lain.
// Dipakai dist-upgrade, bukan upgrade: upgrade diam-diam menyembunyikan tambalan yang butuh paket baru,
// padahal tambalan seperti itu harus tercatat sebagai dilewati. Hasilnya hanya dibaca, tidak pernah dijalankan.
func (m *mesinKeamanan) rencana() (paket []PaketTambalan, lewat []GagalKeamanan, err error) {
	fmt.Println("Memperbarui daftar paket Debian")
	if err := periksaUpdate(m.perintah("apt-get", "update")); err != nil {
		return nil, nil, err
	}
	fmt.Println("Mencari tambalan keamanan")
	s, err := m.perintah("apt-get", "-s", "dist-upgrade")
	if err != nil && m.rapikanDpkg(s) {
		s, err = m.perintah("apt-get", "-s", "dist-upgrade")
	}
	if err != nil {
		return nil, nil, fmt.Errorf("tambalan tidak bisa dicari: %s", sebabApt(s, err))
	}
	if paket = tambalanKeamanan(s); len(paket) == 0 {
		return nil, nil, nil
	}
	if m.cobaPasang(paket, paket) == "" {
		return paket, nil, nil
	}
	// Ada yang tidak bisa. Dicoba satu per satu supaya yang lain tetap terpasang.
	bisa := []PaketTambalan{}
	for _, x := range paket {
		if sebab := m.cobaPasang([]PaketTambalan{x}, paket); sebab != "" {
			fmt.Printf("Melewati %s: %s\n", x.Nama, sebab)
			lewat = append(lewat, GagalKeamanan{x.Nama, sebab})
		} else {
			bisa = append(bisa, x)
		}
	}
	if len(bisa) == 0 {
		return nil, lewat, nil
	}
	if sebab := m.cobaPasang(bisa, bisa); sebab != "" {
		return nil, lewat, fmt.Errorf("tambalannya tidak bisa dipasang bersamaan: %s", sebab)
	}
	return bisa, lewat, nil
}

// rapikanDpkg menyelesaikan pemasangan paket yang terputus, misalnya karena listrik STB mati di tengah jalan.
// Tanpa ini apt menolak bekerja sampai ada orang yang mengetik perintahnya lewat SSH.
func (m *mesinKeamanan) rapikanDpkg(out string) bool {
	if !strings.Contains(out, "dpkg --configure -a") {
		return false
	}
	fmt.Println("Merapikan pemasangan paket yang dulu terputus")
	_, err := m.perintah("dpkg", "--configure", "-a", "--force-confdef", "--force-confold")
	return err == nil
}

// periksaUpdate hanya mewajibkan arsip keamanan. Sumber lain yang sedang mati tidak boleh menahan tambalan,
// sedangkan apt-get sendiri tetap melapor berhasil walau arsip keamanannya tidak terjangkau.
func periksaUpdate(out string, err error) error {
	ada := false
	for _, l := range strings.Split(out, "\n") {
		if !strings.Contains(l, "-security") && !strings.Contains(l, "security.debian.org") {
			continue
		}
		switch awal, _, _ := strings.Cut(l, ":"); awal {
		case "Hit", "Get":
			ada = true
		case "Err", "W", "E":
			if awal == "W" && !strings.Contains(l, "Failed to fetch") && !strings.Contains(l, "GPG error") && !strings.Contains(l, "signature") {
				continue // peringatan biasa, misalnya sumber yang tertulis dua kali
			}
			return errors.New("arsip keamanan Debian tidak bisa diambil. Periksa sambungan internet STB: " + potong(strings.TrimSpace(l), 300))
		}
	}
	if ada {
		return nil
	}
	if err != nil {
		return fmt.Errorf("daftar paket Debian tidak bisa diambil: %s", sebabApt(out, err))
	}
	return errors.New("arsip keamanan Debian tidak ada di daftar sumber apt STB ini")
}

// sebabApt memilih baris yang paling menjelaskan kegagalan: baris "E:" terakhir, atau baris terakhir.
func sebabApt(out string, err error) string {
	akhir := ""
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" && (strings.HasPrefix(l, "E:") || !strings.HasPrefix(akhir, "E:")) {
			akhir = l
		}
	}
	if akhir == "" && err != nil {
		akhir = err.Error()
	}
	return potong(akhir, 300)
}

// Contoh: Inst sudo [1.9.16p2-3+deb13u5] (1.9.16p2-3+deb13u8 Debian-Security:13/stable-security [arm64])
var polaInst = regexp.MustCompile(`^Inst (\S+) (?:\[([^\]]*)\] )?\((\S+) (.*) \[[^\]]*\]\)`)

type barisInst struct {
	PaketTambalan
	aman bool // versinya ada di arsip keamanan Debian
}

func uraiInst(out string) []barisInst {
	l := []barisInst{}
	for _, b := range strings.Split(out, "\n") {
		c := polaInst.FindStringSubmatch(strings.TrimSpace(b))
		if c == nil {
			continue
		}
		// Satu versi bisa ada di beberapa arsip sekaligus, dipisah koma.
		aman := slices.ContainsFunc(strings.Split(c[4], ", "), func(s string) bool { return strings.HasPrefix(s, "Debian-Security:") })
		l = append(l, barisInst{PaketTambalan{c[1], c[2], c[3]}, aman})
	}
	return l
}

func tambalanKeamanan(out string) []PaketTambalan {
	l := []PaketTambalan{}
	for _, x := range uraiInst(out) {
		if x.aman && x.Dari != "" {
			l = append(l, x.PaketTambalan)
		}
	}
	return l
}

func argPasang(paket []PaketTambalan) []string {
	arg := []string{"-y", "--only-upgrade", "--no-remove", "--no-install-recommends",
		"-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold",
		"-o", "APT::Keep-Downloaded-Packages=false", "install"} // unduhannya tidak ditimbun di microSD
	for _, x := range paket {
		arg = append(arg, x.Nama+"="+x.Ke)
	}
	return arg
}

// cobaPasang menyimulasikan pemasangan dan memberi alasan kalau apt akan menyentuh apa pun di luar daftar boleh.
func (m *mesinKeamanan) cobaPasang(paket, boleh []PaketTambalan) string {
	s, err := m.perintah("apt-get", append([]string{"-s"}, argPasang(paket)...)...)
	return sebabDitolak(s, err, paket, boleh)
}

func sebabDitolak(out string, err error, paket, boleh []PaketTambalan) string {
	if strings.Contains(out, "Packages need to be removed") || strings.Contains("\n"+out, "\nRemv ") {
		return "perlu menghapus paket lain"
	}
	if err != nil {
		return "ditolak apt: " + sebabApt(out, err)
	}
	ikut := map[string]bool{}
	for _, x := range uraiInst(out) {
		switch {
		case x.Dari == "":
			return "perlu memasang paket baru " + x.Nama
		case !slices.Contains(boleh, x.PaketTambalan):
			return "perlu memperbarui " + x.Nama + " yang bukan tambalan keamanan"
		}
		ikut[x.Nama] = true
	}
	for _, x := range paket {
		if !ikut[x.Nama] {
			return "apt tidak memasangnya"
		}
	}
	return ""
}

// pasangTambalan memasang, lalu menanyakan versinya ke dpkg, supaya yang dilaporkan benar-benar yang terpasang.
func (m *mesinKeamanan) pasangTambalan(paket []PaketTambalan) (beres []PaketTambalan, gagal []GagalKeamanan, err error) {
	nama := []string{}
	for _, x := range paket {
		nama = append(nama, x.Nama)
		fmt.Printf("Memasang %s %s\n", x.Nama, x.Ke)
	}
	otomatis, _ := m.perintah("apt-mark", append([]string{"showauto"}, nama...)...)
	err = m.pasang(argPasang(paket)...)
	// Paket yang disebut namanya bisa dianggap apt sebagai pilihan pemilik STB. Tandanya dikembalikan seperti semula.
	if l := slices.DeleteFunc(strings.Fields(otomatis), func(s string) bool { return !slices.Contains(nama, s) }); len(l) > 0 {
		_, _ = m.perintah("apt-mark", append([]string{"auto"}, l...)...)
	}
	beres = []PaketTambalan{}
	for _, x := range paket {
		s, _ := m.perintah("dpkg-query", "-W", "-f", "${Version} ${db:Status-Status}\n", x.Nama)
		if slices.Contains(strings.Split(s, "\n"), x.Ke+" installed") {
			beres = append(beres, x)
		} else {
			gagal = append(gagal, GagalKeamanan{x.Nama, "belum terpasang"})
		}
	}
	if err == nil && len(gagal) > 0 {
		err = fmt.Errorf("%d tambalan tidak terpasang", len(gagal))
	}
	return beres, gagal, err
}

// ---- layanan yang masih memakai pustaka lama ----

var polaPustaka = regexp.MustCompile(`^(?:/usr)?/(?:local/)?lib.*\.so(?:\.[^/]*)?$`)

// jalurPustaka menyamakan /lib/... dengan /usr/lib/..., karena di Debian keduanya folder yang sama.
func jalurPustaka(s string) string {
	if strings.HasPrefix(s, "/lib") {
		return "/usr" + s
	}
	return s
}

// pemakaiPustaka memberi jalur cgroup semua proses yang memetakan pustaka sistem yang cocok.
// Hanya folder pustaka sistem yang dilihat: Bun menaruh modulnya di /tmp lalu menghapusnya sendiri.
func pemakaiPustaka(proc fs.FS, cocok func(jalur string, terhapus bool) bool) []string {
	out := []string{}
	l, _ := fs.ReadDir(proc, ".")
	for _, d := range l {
		if _, err := strconv.Atoi(d.Name()); err != nil {
			continue
		}
		b, err := fs.ReadFile(proc, d.Name()+"/maps")
		if err != nil { // prosesnya sudah selesai
			continue
		}
		kena := false
		for baris := range bytes.Lines(b) {
			i := bytes.IndexByte(baris, '/')
			if i < 0 {
				continue
			}
			jalur, terhapus := strings.CutSuffix(strings.TrimSpace(string(baris[i:])), " (deleted)")
			if polaPustaka.MatchString(jalur) && cocok(jalur, terhapus) {
				kena = true
				break
			}
		}
		if !kena {
			continue
		}
		c, err := fs.ReadFile(proc, d.Name()+"/cgroup")
		if err != nil {
			continue
		}
		for _, s := range strings.Split(string(c), "\n") {
			if f := strings.SplitN(s, ":", 3); len(f) == 3 && (f[0] == "0" || f[1] == "name=systemd") && !slices.Contains(out, f[2]) {
				out = append(out, f[2])
			}
		}
	}
	return out
}

// unitDariCgroup: "/system.slice/ssh.service" menjadi "ssh.service". Isi container memakai pustaka image-nya sendiri, jadi kosong.
func unitDariCgroup(s string) string {
	if strings.Contains(s, "/libpod-") && !strings.Contains(s, "/libpod-conmon-") {
		return ""
	}
	for _, x := range strings.Split(strings.Trim(s, "/"), "/") {
		if !strings.HasSuffix(x, ".slice") && x != "" {
			return x
		}
	}
	return "proses lain"
}

// bolehDimulaiUlang menolak yang membuat STB atau orang yang sedang masuk terputus. Yang ditolak menunggu STB dinyalakan ulang.
func bolehDimulaiUlang(unit string) bool {
	if !strings.HasSuffix(unit, ".service") || unit == "dbus.service" {
		return false
	}
	for _, awal := range []string{"systemd-", "user@", "getty@", "serial-getty@"} {
		if strings.HasPrefix(unit, awal) {
			return false
		}
	}
	return true
}

// layananLama memilah unit yang prosesnya masih memakai pustaka yang berkasnya sudah diganti.
func (m *mesinKeamanan) layananLama() (ulang, tunda []string) {
	return m.pilahLayanan(pemakaiPustaka(m.proc, func(_ string, terhapus bool) bool { return terhapus }))
}

func (m *mesinKeamanan) pilahLayanan(cgroup []string) (ulang, tunda []string) {
	unit := []string{}
	for _, c := range cgroup {
		// Panel tidak memakai pustaka sistem. Yang tampak di sana hanya program bantu yang segera selesai.
		if u := unitDariCgroup(c); u != "" && u != unitKeamanan && u != "azzurapanel.service" {
			unit = append(unit, u)
		}
	}
	slices.Sort(unit)
	for _, u := range slices.Compact(unit) {
		if !bolehDimulaiUlang(u) {
			tunda = append(tunda, u)
			continue
		}
		// Pekerjaan sekali jalan, misalnya cadangan, selesai sendiri. Memulainya lagi berarti memotong lalu mengulangnya.
		if s, _ := m.perintah("systemctl", "show", "-P", "Type", u); strings.TrimSpace(s) != "oneshot" {
			ulang = append(ulang, u)
		}
	}
	return ulang, tunda
}
