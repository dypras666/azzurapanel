package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode"
)

// Perintah yang diketik pemilik STB lewat SSH.

// alatCLI adalah yang disentuh perintah SSH di luar folder data. Diganti saat uji.
type alatCLI struct {
	folder      string
	layanan     string
	keluar      io.Writer
	systemctl   func(ctx context.Context, arg ...string) (string, error)
	sehat       func() error
	ip          func() string
	modul       MesinPlugin
	tungguSehat time.Duration
	jeda        time.Duration
}

func alatCLIAsli(folder string) *alatCLI {
	return &alatCLI{folder: folder, layanan: layananPanel(), keluar: os.Stdout,
		systemctl: func(ctx context.Context, arg ...string) (string, error) {
			return jalankan(ctx, nil, "systemctl", arg...)
		},
		sehat: func() error { return cekSehat(":8088") }, ip: (&sistemAsli{akar: "/"}).IPRumah, modul: mesinPluginAsli{},
		tungguSehat: time.Minute, jeda: 500 * time.Millisecond}
}

func (c *alatCLI) tulis(f string, a ...any) { fmt.Fprintf(c.keluar, f+"\n", a...) }

func (c *alatCLI) alamat() string {
	if ip := c.ip(); ip != "" {
		return ip
	}
	return "IP-STB"
}

// keadaanLayanan memberi berjalan, berhenti, tidak terpasang, atau kosong kalau systemd tidak bisa ditanya.
func (c *alatCLI) keadaanLayanan(ctx context.Context) string {
	s, err := c.systemctl(ctx, "show", "-p", "LoadState", "-p", "ActiveState", c.layanan)
	if err != nil {
		return ""
	}
	sifat := map[string]string{}
	for _, l := range strings.Split(s, "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(l), "=")
		sifat[k] = v
	}
	switch {
	case sifat["ActiveState"] != "" && sifat["ActiveState"] != "inactive" && sifat["ActiveState"] != "failed":
		return "berjalan" // termasuk yang sedang dimulai ulang systemd
	case sifat["LoadState"] == "not-found":
		return "tidak terpasang"
	case sifat["LoadState"] == "":
		return ""
	}
	return "berhenti"
}

// resetSandi (azzurapanel reset-sandi): menghapus sandi, verifikasi dua langkah, dan semua sesi, memulai ulang panel, lalu menampilkan alamat untuk membuat sandi baru.
func resetSandi(folder string) error {
	if !akarLinux() {
		return errors.New("perintah ini harus dijalankan sebagai root di STB, misalnya: sudo azzurapanel reset-sandi")
	}
	// SSH yang terputus atau Ctrl+C tidak boleh membuat panel tertinggal dalam keadaan mati. Pekerjaan ini paling lama tiga menit.
	signal.Notify(make(chan os.Signal, 1), os.Interrupt, syscall.SIGTERM, sinyalPutus, sinyalPipa)
	return alatCLIAsli(folder).resetSandi()
}

func (c *alatCLI) resetSandi() error {
	// Dibuka dulu selagi panel masih jalan: kalau datanya tidak ada atau rusak, panel tidak perlu dihentikan.
	if _, err := os.Stat(c.folder); err != nil {
		return fmt.Errorf("folder data panel %s tidak bisa dibuka. Kalau letaknya lain, tambahkan -data FOLDER", c.folder)
	}
	if _, err := bukaSimpanan(c.folder); err != nil {
		return err
	}
	ctx, batal := context.WithTimeout(context.Background(), 3*time.Minute)
	defer batal()
	layanan := c.keadaanLayanan(ctx)
	if layanan == "berjalan" {
		c.tulis("Menghentikan panel sebentar")
		if err := c.hentikan(ctx); err != nil {
			_, _ = c.systemctl(ctx, "start", c.layanan) // bisa saja sudah berhenti sebagian
			return err
		}
	}
	kode, err := c.hapusSandi()
	if layanan == "berjalan" { // dinyalakan lagi, juga kalau sandinya gagal dihapus
		if _, e := c.systemctl(ctx, "start", c.layanan); e != nil {
			err = errorPertama(err, fmt.Errorf("sandi sudah dihapus, tetapi panel tidak bisa dinyalakan lagi: %w. Coba jalankan: systemctl start %s", e, c.layanan))
		}
	}
	if err != nil {
		return err
	}
	c.tulis("Sandi panel, verifikasi dua langkah, dan semua sesi masuk sudah dihapus. Token API tidak dihapus dan tetap berlaku.")
	belumJawab := false
	switch layanan {
	case "berjalan":
		belumJawab = tungguSehat(ctx, c.sehat, c.tungguSehat, c.jeda) != nil
	case "berhenti":
		c.tulis("Panel sedang tidak berjalan. Nyalakan dulu dengan: systemctl start %s", c.layanan)
	default:
		c.tulis("Panel tidak terpasang sebagai layanan di sini. Jalankan dulu dengan: azzurapanel -data %s", c.folder)
	}
	if layanan != "berjalan" && c.sehat() == nil {
		c.tulis("Ada panel yang sudah menjawab di STB ini. Kalau panel itu memakai folder data yang sama, hentikan lalu jalankan lagi perintah ini.")
	}
	c.tulis("")
	c.tulis("  http://%s:8088/#kode=%s", c.alamat(), kode)
	c.tulis("")
	c.tulis("Buka alamat itu dari HP atau PC di jaringan yang sama, lalu buat sandi baru.")
	if belumJawab {
		return fmt.Errorf("panel sudah dinyalakan tetapi belum menjawab. Lihat sebabnya dengan: journalctl -u %s -n 20", c.layanan)
	}
	return nil
}

// hentikan mematikan panel beserta soketnya. Kalau soketnya dibiarkan, kunjungan lewat tunnel langsung menyalakan
// panel lagi dengan data lama. Soketnya ikut menyala lagi saat panel dinyalakan.
func (c *alatCLI) hentikan(ctx context.Context) error {
	arg := []string{"stop", c.layanan}
	if s, err := c.systemctl(ctx, "show", "-P", "TriggeredBy", c.layanan); err == nil {
		arg = append(arg, strings.Fields(s)...)
	}
	if _, err := c.systemctl(ctx, arg...); err != nil {
		return fmt.Errorf("panel tidak bisa dihentikan, jadi sandinya belum dihapus: %w", err)
	}
	if c.keadaanLayanan(ctx) == "berjalan" {
		return errors.New("panel masih berjalan, jadi sandinya belum dihapus. Coba lagi sebentar lagi")
	}
	return nil
}

// hapusSandi membaca datanya sekali lagi, karena panel bisa saja menyimpan sesuatu sampai ia berhenti.
func (c *alatCLI) hapusSandi() (string, error) {
	s, err := bukaSimpanan(c.folder)
	if err != nil {
		return "", err
	}
	if err := s.Ubah(func(d *Data) error { d.Sandi, d.Sesi, d.DuaLangkah = nil, nil, nil; return nil }); err != nil {
		return "", err
	}
	p := &Panel{folder: c.folder, simpan: s, riwayat: bukaRiwayat(c.folder)}
	if err := os.Remove(p.berkasKode()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	kode, err := p.kodeAwal()
	if err == nil {
		p.catat(Catatan{Pelaku: "root", Lewat: "ssh", Aksi: "Hapus sandi panel"}, nil)
	}
	return kode, err
}

// infoPanel (azzurapanel info): versi, alamat, dan keadaan panel.
func infoPanel(folder string) error {
	alatCLIAsli(folder).info()
	return nil
}

// info hanya membaca, dan hanya menyebut yang tertulis di sini. Isi panel.json tidak pernah ditampilkan mentah.
func (c *alatCLI) info() {
	ctx, batal := context.WithTimeout(context.Background(), 15*time.Second)
	defer batal()
	baris := func(nama, f string, a ...any) { c.tulis("%-20s %s", nama, fmt.Sprintf(f, a...)) }
	c.tulis("AzzuraPanel %s", Versi)
	c.tulis("")
	baris("Alamat", "http://%s:8088", c.alamat())
	baris("", "https://%s:8443", c.alamat())
	layanan := c.keadaanLayanan(ctx)
	if layanan == "" {
		layanan = "tidak diketahui, systemd tidak bisa ditanya"
	}
	if layanan == "berjalan" && c.sehat() != nil {
		layanan = "berjalan, tetapi panel belum menjawab"
	}
	baris("Layanan", "%s", layanan)
	baris("Folder data", "%s", c.folder)

	// Tidak memakai bukaSimpanan, karena itu membuat foldernya kalau belum ada.
	b, err := os.ReadFile(filepath.Join(c.folder, "panel.json"))
	var d Data
	switch {
	case errors.Is(err, os.ErrPermission):
		c.tulis("")
		c.tulis("Data panel hanya bisa dibaca root. Untuk keterangan lengkap: sudo azzurapanel info")
		return
	case errors.Is(err, os.ErrNotExist):
		c.tulis("")
		c.tulis("Belum ada data panel di folder itu.")
		return
	case err != nil:
		c.tulis("")
		c.tulis("Data panel tidak bisa dibaca.")
		return
	case json.Unmarshal(b, &d) != nil:
		c.tulis("")
		c.tulis("Berkas panel.json rusak, jadi keadaan panel tidak bisa ditampilkan.")
		return
	}
	if d.Sandi != nil {
		baris("Sandi", "sudah dibuat. Kalau lupa: azzurapanel reset-sandi")
	} else {
		baris("Sandi", "belum dibuat. Kode awalnya: azzurapanel kode")
	}
	baris("Verifikasi 2 langkah", "%s", map[bool]string{true: "menyala", false: "mati"}[d.DuaLangkah != nil])
	p := &Panel{alat: alat{mesinPlugin: c.modul}, simpan: &Simpanan{d: d}}
	nama := []string{}
	for _, id := range p.semuaModulAktif() {
		nama = append(nama, cariModul(id).Nama)
	}
	if len(nama) == 0 {
		nama = []string{"tidak ada"}
	}
	baris("Bagian menyala", "%s", strings.Join(nama, ", "))
	if w := d.Wifi; w != nil && w.Darurat {
		baris("Hotspot darurat", "siaga, nama WiFi %s", satuBaris(w.SSID))
		if w.SandiAwal != "" {
			baris("", "sandi awal %s", satuBaris(w.SandiAwal))
		}
	}
	baris("Pembaruan otomatis", "%s", map[bool]string{true: "mati", false: "menyala"}[d.Setelan.TanpaPerbarui])
	cek := bacaCatatanCek(c.folder)
	switch {
	case cek.Terbaru == "":
		baris("Versi baru", "belum pernah diperiksa")
	case bandingVersi(cek.Terbaru, Versi) > 0:
		baris("Versi baru", "%s tersedia. Untuk memasangnya: azzurapanel perbarui", cek.Terbaru)
	default:
		baris("Versi baru", "tidak ada, diperiksa %s", waktuCLI(cek.Dicek))
	}
	if h := bacaHasilPembaruan(c.folder); h != nil {
		baris("Pembaruan terakhir", "%s, %s: %s", waktuCLI(h.Waktu), map[bool]string{true: "berhasil", false: "gagal"}[h.Berhasil], satuBaris(h.Pesan))
	} else {
		baris("Pembaruan terakhir", "belum pernah")
	}
}

func waktuCLI(t time.Time) string { return t.Local().Format("02-01-2006 15.04") }

// satuBaris membuang karakter kendali, supaya isi berkas tidak bisa mengacaukan layar terminal.
func satuBaris(s string) string {
	return potong(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s), 300)
}

// cekSehat berhasil kalau panel di STB ini sudah menjawab.
func cekSehat(alamat string) error {
	_, port, err := net.SplitHostPort(alamat)
	if err != nil {
		return err
	}
	tujuan := "http://" + net.JoinHostPort("127.0.0.1", port) + "/sehat"
	if a := os.Getenv("AZZURA_ALAMAT"); a != "" {
		tujuan = a
	}
	r, err := (&http.Client{Timeout: 3 * time.Second}).Get(tujuan)
	if err != nil {
		return errors.New("panel belum menjawab")
	}
	r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("panel menjawab kode %d", r.StatusCode)
	}
	return nil
}
