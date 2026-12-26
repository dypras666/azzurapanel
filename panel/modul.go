package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Modul adalah bagian panel yang bisa dimatikan. Yang mati hilang dari menu, API, dan MCP, dan layanannya tidak berjalan.
// Paket Debian-nya baru dipasang saat pertama kali dinyalakan, jadi panel yang baru dipasang tetap kecil.
// Bagian yang sedang mati bisa dicopot lagi supaya penyimpanannya lega. Namanya tetap ada di daftar, datanya tidak disentuh.
type Modul struct {
	ID       string   `json:"id"`
	Nama     string   `json:"nama"`
	Ket      string   `json:"ket"`
	Kelompok string   `json:"kelompok"` // utama, keamanan
	Disk     int      `json:"disk_mb"`  // yang ditambahkan ke penyimpanan saat dipasang
	RAM      int      `json:"ram_mb"`   // saat menganggur
	Paket    []string `json:"paket"`
	Atur     bool     `json:"atur"` // punya setelan sendiri

	unit    []string
	program string // sudah ada berarti paketnya sudah terpasang
	tanda   string // tautan yang dibuat systemd selama layanannya dinyalakan. Kosong: cukup dicatat panel
	pilihan bool   // mati sampai dinyalakan pemilik STB
	dalam   bool   // mesin milik plugin: dinyalakan dan dimatikan plugin itu, jadi tidak tampil di daftar bagian
}

const (
	setelanMaria  = "/etc/mysql/mariadb.conf.d/90-azzurapanel.cnf"
	folderNyala   = "/etc/systemd/system/multi-user.target.wants/"
	unitOptimasi  = "azzuraoptimasi.service"
	unitPerbarui  = "azzuraperbarui.service"
	unitFirewall  = "azzurafirewall.service"
	unitKeamanan  = "azzurakeamanan.service"
	timerKeamanan = "azzurakeamanan.timer"
	logModul      = "/run/azzurapanel/modul.log"
)

var daftarModul = []Modul{
	{ID: "aplikasi", Kelompok: "utama", Nama: "Aplikasi Bun", Ket: "Situs (termasuk Next.js dan PHP), API, dan bot dari JavaScript atau Go, langsung di STB tanpa container.", Paket: []string{}},
	{ID: "database", Kelompok: "utama", Nama: "MariaDB", Ket: "Server database dengan setelan hemat RAM, cadangan harian, dan beberapa versi berdampingan.", Disk: 200, RAM: 71, Paket: []string{"mariadb-server"},
		unit: []string{unitMaria}, program: "/usr/sbin/mariadbd", tanda: folderNyala + unitMaria},
	{ID: "container", Kelompok: "utama", Nama: "Container", Ket: "Program siap pakai dari Docker Hub, dijalankan Podman. Tidak memakai RAM selama tidak ada container yang jalan.", Disk: 110, Paket: []string{"podman", "aardvark-dns", "nftables", "catatonit"},
		unit: []string{"podman.socket", "podman-restart.service"}, program: "/usr/bin/podman", tanda: "/etc/systemd/system/sockets.target.wants/podman.socket"},
	{ID: "domain", Kelompok: "utama", Nama: "Domain dan SSL", Ket: "Membuka aplikasi ke internet lewat Cloudflare, mengatur DNS, dan sertifikat SSL.", Paket: []string{}},
	{ID: "terminal", Kelompok: "utama", Nama: "Terminal", Ket: "Shell root STB langsung di panel, tanpa program SSH. Tidak memakai RAM selama tidak dibuka.", Paket: []string{},
		unit: []string{unitTerminal}, tanda: "/etc/systemd/system/sockets.target.wants/" + unitTerminal},
	{ID: "wifi", Kelompok: "utama", Nama: "WiFi", Ket: "Hotspot dan sambungan WiFi untuk plugin AzzWifi Manager.", Disk: 3, RAM: 4, Paket: []string{"hostapd", "wpasupplicant", "iw", "nftables"},
		unit: []string{unitWifi}, program: "/usr/sbin/hostapd", tanda: folderNyala + unitWifi, pilihan: true, dalam: true},
	{ID: "desktop", Kelompok: "utama", Nama: "Layar HDMI", Ket: "Browser ringan di HDMI untuk plugin jenis layar, misalnya Mode Desktop.", Disk: 494, RAM: 240, Paket: []string{"cage", "cog"},
		unit: []string{unitDesktop}, program: "/usr/bin/cog", tanda: folderNyala + unitDesktop, dalam: true},
	{ID: "optimasi", Kelompok: "keamanan", Nama: "Optimasi STB", Ket: "CPU selalu di kecepatan penuh, penyimpanan lebih tanggap saat sibuk, dan RAM yang dipakai program lebih kecil.", Paket: []string{},
		unit: []string{unitOptimasi}, tanda: folderNyala + unitOptimasi},
	{ID: "firewall", Kelompok: "keamanan", Nama: "Firewall", Ket: "Hanya port yang perlu yang bisa dimasuki dari jaringan. Aturannya dijalankan kernel, jadi tidak ada proses tambahan dan tidak memakai RAM.", Disk: 1, Paket: []string{"nftables"}, Atur: true,
		unit: []string{unitFirewall}, program: "/usr/sbin/nft", tanda: "/etc/systemd/system/sysinit.target.wants/" + unitFirewall},
	{ID: "waf", Kelompok: "keamanan", Nama: "WAF", Ket: "Menyaring permintaan ke alamat publik: pemindai, percobaan menyusup lewat alamat web, dan serbuan permintaan ditolak sebelum sampai ke aplikasi. Berjalan di dalam panel, tanpa proses tambahan.", Paket: []string{}, Atur: true, pilihan: true},
	{ID: "pembaruan", Kelompok: "keamanan", Nama: "Pembaruan keamanan", Ket: "Tambalan keamanan Debian dipasang sendiri tiap hari. Di antara dua pemeriksaan tidak ada proses yang berjalan.", Paket: []string{},
		unit: []string{timerKeamanan}, tanda: "/etc/systemd/system/timers.target.wants/" + timerKeamanan},
}

var polaModul = regexp.MustCompile(`^(?:aplikasi|database|container|domain|terminal|optimasi|firewall|waf|pembaruan)$`)

// polaCopot: bagian yang paketnya besar dan hanya dipakai panel. nftables milik Firewall hanya 1 MB dan sering dipakai sistem, jadi dibiarkan.
var polaCopot = regexp.MustCompile(`^(?:database|container|desktop)$`)

func cariModul(id string) *Modul {
	if i := slices.IndexFunc(daftarModul, func(m Modul) bool { return m.ID == id }); i >= 0 {
		return &daftarModul[i]
	}
	return nil
}

// modulOperasi menentukan operasi mana yang ikut mati bersama bagiannya, menurut awalan ID operasi.
var modulOperasi = map[string]string{"aplikasi": "aplikasi", "bun": "aplikasi", "next": "aplikasi", "go": "aplikasi", "php": "aplikasi", "berkas": "aplikasi", "container": "container", "image": "container", "replikasi": "container",
	"database": "database", "mariadb": "database", "cadangan": "database", "domain": "domain", "dns": "domain", "alamat": "domain", "tunnel": "domain", "ssl": "domain"}

// MesinPlugin mengerjakan yang tidak bisa dilakukan panel dari dalam kotak pasirnya: memasang paket Debian,
// menyalakan layanan, menjalankan skrip plugin, dan memperbarui panel.
type MesinPlugin interface {
	Modul(m *Modul) (terpasang, nyala bool)
	Pasang(ctx context.Context, id []string, lapor func(string)) error
	Copot(ctx context.Context, id string, lapor func(string)) error // membuang paket Debian satu bagian. Datanya tetap ada
	Unit(ctx context.Context, unit []string, nyala bool) error
	Jalankan(ctx context.Context, id string) error                // skrip plugin, sampai selesai
	Catatan(id string) string                                     // keluaran skrip yang terakhir dijalankan
	Segarkan(ctx context.Context, unit string, tunggu bool) error // memuat ulang layanan yang sedang jalan, atau menjalankannya sekali
	Perbarui(ctx context.Context) error                           // memasang rilis terbaru. Panel ikut dimulai ulang
}

func (p *Panel) modulAktif(id string) bool {
	m, d := cariModul(id), p.simpan.Lihat()
	if m == nil || slices.Contains(d.ModulMati, id) || m.pilihan && !slices.Contains(d.ModulNyala, id) {
		return false
	}
	_, nyala := p.mesinPlugin.Modul(m)
	return nyala
}

func (p *Panel) semuaModulAktif() []string {
	out := []string{}
	for _, m := range daftarModul {
		if p.modulAktif(m.ID) {
			out = append(out, m.ID)
		}
	}
	return out
}

func (p *Panel) butuhModul(id string) error {
	if id == "" || p.modulAktif(id) {
		return nil
	}
	return galat(409, "bagian %s sedang mati. Nyalakan dulu di halaman Plugin", cariModul(id).Nama)
}

// opTersedia memberi penyaring operasi yang bagiannya sedang menyala.
func (p *Panel) opTersedia() func(*Operasi) bool {
	aktif, halaman := p.semuaModulAktif(), p.halamanAktif()
	return func(op *Operasi) bool {
		return (op.Modul == "" || slices.Contains(aktif, op.Modul)) && (op.Halaman == "" || slices.Contains(halaman, op.Halaman))
	}
}

// wadahAda memberi daftar container. Kalau bagian Container mati hasilnya kosong, supaya Podman tidak dibangunkan.
func (p *Panel) wadahAda(ctx context.Context) ([]Container, error) {
	if !p.modulAktif("container") {
		return []Container{}, nil
	}
	return p.wadah.Daftar(ctx)
}

// tanpaModulMati membuang layanan milik bagian yang dimatikan, supaya tidak tampak seperti layanan yang rusak.
func (p *Panel) tanpaModulMati(l []Layanan) []Layanan {
	mati := map[string]bool{}
	for i := range daftarModul {
		if m := &daftarModul[i]; len(m.unit) > 0 && !p.modulAktif(m.ID) {
			for _, u := range m.unit {
				mati[u] = true
			}
		}
	}
	return slices.DeleteFunc(slices.Clone(l), func(x Layanan) bool { return mati[x.Unit] })
}

func namaModul(id []string) string {
	l := []string{}
	for _, m := range daftarModul {
		if slices.Contains(id, m.ID) {
			l = append(l, m.Nama)
		}
	}
	return strings.Join(l, ", ")
}

// nyalakanModul memasang yang belum ada, lalu menyalakannya. Aman diulang.
func (p *Panel) nyalakanModul(ctx context.Context, id []string, lapor func(string)) error {
	if slices.Contains(id, "waf") {
		if err := p.wafSiap(); err != nil {
			return err
		}
	}
	if slices.Contains(id, "firewall") { // daftar port pertama sudah harus ada sebelum layanannya dinyalakan
		if _, err := p.tulisFirewall(ctx); err != nil {
			return err
		}
	}
	paket := []string{}
	for _, m := range daftarModul {
		if !slices.Contains(id, m.ID) {
			continue
		}
		if len(m.Paket) > 0 {
			paket = append(paket, m.ID)
		} else if len(m.unit) > 0 { // optimasi didahulukan, supaya MariaDB langsung menyala dengan RAM yang lebih kecil
			lapor("Menyalakan " + m.Nama)
			if err := p.mesinPlugin.Unit(ctx, m.unit, true); err != nil {
				return err
			}
		}
	}
	if len(paket) > 0 {
		if err := p.mesinPlugin.Pasang(ctx, paket, lapor); err != nil {
			return err
		}
	}
	if err := p.simpan.Ubah(func(d *Data) error {
		d.ModulMati = slices.DeleteFunc(d.ModulMati, func(x string) bool { return slices.Contains(id, x) })
		for _, x := range id {
			if m := cariModul(x); m != nil && m.pilihan && !slices.Contains(d.ModulNyala, x) {
				d.ModulNyala = append(d.ModulNyala, x)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	if slices.Contains(id, "aplikasi") { // yang tadinya ikut menyala saat STB menyala dikembalikan
		for _, s := range p.semuaSpek() {
			if s.Otomatis {
				_ = p.mesin.Atur(ctx, s)
			}
		}
	}
	if slices.Contains(paket, "database") {
		lapor("Menunggu MariaDB siap")
		for mulai := time.Now(); ; tidur(ctx, 500*time.Millisecond) {
			_, err := p.maria.Basis(serverUtama).Versi(ctx)
			if err == nil {
				break
			}
			if ctx.Err() != nil || time.Since(mulai) > 2*time.Minute {
				return fmt.Errorf("MariaDB terpasang, tetapi belum menjawab: %w", err)
			}
		}
	}
	for _, x := range id {
		if err := p.setelahModul(ctx, x); err != nil {
			return err
		}
	}
	return nil
}

// copotBagian membuang paket Debian satu bagian yang sedang mati. Aman diulang: yang sudah tidak terpasang dilewati.
func (p *Panel) copotBagian(ctx context.Context, id string, lapor func(string)) error {
	p.kunciModul.Lock()
	defer p.kunciModul.Unlock()
	m := cariModul(id)
	if p.modulAktif(id) {
		return galat(409, "%s masih menyala. Matikan dulu", m.Nama)
	}
	if ada, _ := p.mesinPlugin.Modul(m); !ada {
		return nil
	}
	lapor("Mencopot " + m.Nama)
	return p.mesinPlugin.Copot(ctx, id, lapor)
}

// setelahModul menyesuaikan yang bergantung pada bagian yang baru dinyalakan atau dimatikan.
func (p *Panel) setelahModul(ctx context.Context, id string) error {
	if id == "terminal" && !p.modulAktif(id) {
		p.tutupTerminal(func(string) bool { return true })
	}
	if id == "waf" { // alamat publik diarahkan lewat WAF, atau dikembalikan langsung ke programnya
		if err := p.arahkanUlang(ctx); err != nil {
			return fmt.Errorf("arah alamat publik belum bisa diubah di Cloudflare, akan dicoba lagi sendiri: %w", err)
		}
	}
	return nil
}

// rinciModul memberi satu kalimat keadaan terkini bagian yang punya catatannya sendiri.
func (p *Panel) rinciModul(id string) string {
	switch id {
	case "firewall":
		return p.rinciFirewall()
	case "waf":
		return p.rinciWAF()
	case "pembaruan":
		return p.rinciKeamanan()
	}
	return ""
}

// modulDipakai memberi alasan kenapa satu bagian belum boleh dimatikan.
func (p *Panel) modulDipakai(ctx context.Context, id string) error {
	d := p.simpan.Lihat()
	switch id {
	case "aplikasi":
		l, err := p.daftarApp(ctx)
		if err != nil {
			return err
		}
		jalan := []string{}
		for _, a := range l {
			if a.Keadaan == "jalan" || a.Sibuk {
				jalan = append(jalan, a.Nama)
			}
		}
		if len(jalan) > 0 {
			return galat(409, "masih ada aplikasi yang jalan: %s. Hentikan dulu", strings.Join(jalan, ", "))
		}
	case "database":
		l, err := p.daftarMaria(ctx)
		if err != nil {
			return err
		}
		for _, s := range l {
			if !s.Utama && s.Keadaan == "jalan" {
				return galat(409, "server MariaDB %s masih jalan. Hentikan dulu di halaman Database, bagian Server", s.Nama)
			}
		}
		for _, x := range p.pluginTerpasang() {
			if x.DB != "" && x.Aktif {
				return galat(409, "plugin %s menyimpan datanya di MariaDB. Matikan dulu pluginnya", x.Manifes.Nama)
			}
		}
	case "container":
		l, err := p.wadah.Daftar(ctx)
		if err != nil {
			return err
		}
		jalan := []string{}
		for _, c := range l {
			if c.Keadaan == "jalan" {
				jalan = append(jalan, c.Nama)
			}
		}
		if server, err := p.daftarMaria(ctx); err == nil {
			for _, s := range server {
				if !s.Utama && s.Keadaan == "jalan" {
					jalan = append(jalan, "MariaDB "+s.Nama)
				}
			}
		}
		if len(jalan) > 0 {
			return galat(409, "masih ada container yang jalan: %s. Hentikan dulu", strings.Join(jalan, ", "))
		}
	case "domain":
		if d.Cepat != nil || d.Cloudflare != nil && len(d.Cloudflare.Alamat) > 0 {
			return galat(409, "masih ada alamat publik yang terbuka. Lepas dulu di halaman Domain")
		}
		if len(d.SSL) > 0 {
			return galat(409, "masih ada sertifikat yang harus diperpanjang. Hapus dulu di halaman Domain, bagian SSL")
		}
	}
	return nil
}

func (p *Panel) opsModul() []*Operasi {
	pilihan := "aplikasi, database, container, domain, terminal, optimasi, firewall, waf, atau pembaruan"
	return []*Operasi{
		{ID: "modul_daftar", Judul: "Daftar bagian panel", Metode: "GET", Jalur: "/modul", Izin: IzinBaca,
			Ket: "Bagian panel yang bisa dinyalakan atau dimatikan. Kelompok utama: aplikasi, database, container, domain, dan terminal. Kelompok keamanan: optimasi, firewall, waf, dan pembaruan (tambalan keamanan Debian otomatis). Yang mati tidak memakai RAM atau CPU, dan alatnya tidak tersedia. terpasang: paket Debian-nya ada di STB. bisa_copot: paketnya bisa dibuang dengan modul_copot.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				out := []map[string]any{}
				for i := range daftarModul {
					m := &daftarModul[i]
					if m.dalam {
						continue
					}
					ada, _ := p.mesinPlugin.Modul(m)
					x := map[string]any{"id": m.ID, "nama": m.Nama, "ket": m.Ket, "kelompok": m.Kelompok, "disk_mb": m.Disk, "ram_mb": m.RAM, "paket": m.Paket,
						"atur": m.Atur, "terpasang": ada, "aktif": p.modulAktif(m.ID), "rinci": ""}
					x["bisa_copot"] = ada && x["aktif"] == false && polaCopot.MatchString(m.ID)
					if x["aktif"] == true {
						x["rinci"] = p.rinciModul(m.ID)
					}
					out = append(out, x)
				}
				return map[string]any{"modul": out}, nil
			}},
		{ID: "modul_nyalakan", Judul: "Nyalakan bagian panel", Metode: "POST", Jalur: "/modul", Izin: IzinPenuh,
			Param: []Param{{Nama: "modul", Jenis: "daftar", Ket: "Satu atau beberapa dari: " + pilihan, Wajib: true, Pola: polaModul, PolaKet: "pilih " + pilihan}},
			Ket:   "Menyalakan satu atau beberapa bagian panel. Paket yang belum ada dipasang dulu dari Debian, bisa beberapa menit. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				id := a.L("modul")
				if len(id) == 0 {
					return nil, galat(400, "pilih minimal satu bagian")
				}
				// Diperiksa di sini, bukan di dalam tugas: tugas tidak lagi tahu siapa yang memintanya.
				if slices.Contains(id, "firewall") {
					if err := p.firewallMengunci(ctx, p.setelanFirewall()); err != nil {
						return nil, err
					}
				}
				return p.tugas.Mulai("Menyalakan "+namaModul(id), 45*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) {
					p.kunciModul.Lock()
					defer p.kunciModul.Unlock()
					return map[string]any{"pesan": namaModul(id) + " sudah menyala", "modul": id}, p.nyalakanModul(ctx, id, lapor)
				})
			}},
		{ID: "modul_matikan", Judul: "Matikan bagian panel", Metode: "POST", Jalur: "/modul/{id}/matikan", Izin: IzinPenuh,
			Param: []Param{{Nama: "id", Jenis: "string", Ket: "Salah satu dari: " + pilihan, Wajib: true, Pola: polaModul, PolaKet: "pilih " + pilihan}},
			Ket:   "Mematikan satu bagian panel beserta layanannya, supaya tidak memakai RAM. Datanya tidak dihapus. Ditolak kalau masih ada yang memakainya.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				if !p.kunciModul.TryLock() {
					return nil, galat(409, "masih ada bagian panel yang sedang dipasang, tunggu sampai selesai")
				}
				defer p.kunciModul.Unlock()
				m := cariModul(a.S("id"))
				if p.modulAktif(m.ID) {
					if err := p.modulDipakai(ctx, m.ID); err != nil {
						return nil, err
					}
				}
				if len(m.unit) > 0 {
					if err := p.mesinPlugin.Unit(ctx, m.unit, false); err != nil {
						return nil, err
					}
				}
				if m.ID == "aplikasi" { // supaya tidak ada yang menyala sendiri saat STB dinyalakan ulang
					for _, s := range p.semuaSpek() {
						if s.Otomatis {
							s.Otomatis = false
							_ = p.mesin.Atur(ctx, s)
						}
					}
				}
				if err := p.simpan.Ubah(func(d *Data) error {
					if m.pilihan {
						d.ModulNyala = slices.DeleteFunc(d.ModulNyala, func(x string) bool { return x == m.ID })
					} else if !slices.Contains(d.ModulMati, m.ID) {
						d.ModulMati = append(d.ModulMati, m.ID)
					}
					return nil
				}); err != nil {
					return nil, err
				}
				if err := p.setelahModul(ctx, m.ID); err != nil {
					return beres("%s dimatikan, tetapi %v", m.Nama, err), nil
				}
				return beres("%s dimatikan", m.Nama), nil
			}},
		{ID: "modul_copot", Judul: "Copot paket bagian panel", Metode: "POST", Jalur: "/modul/{id}/copot", Izin: IzinPenuh,
			Param: []Param{{Nama: "id", Jenis: "string", Ket: "database, container, atau desktop (browser untuk layar HDMI)", Wajib: true, Pola: polaCopot, PolaKet: "pilih database, container, atau desktop"}},
			Ket:   "Membuang paket Debian satu bagian yang sedang mati, supaya penyimpanan STB lega. Bagiannya tetap ada di daftar dan paketnya diunduh lagi saat dinyalakan. Isi database, container, image, dan setelan tidak dihapus. Ditolak kalau bagiannya masih menyala. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				m := cariModul(a.S("id"))
				if p.modulAktif(m.ID) {
					return nil, galat(409, "%s masih menyala. Matikan dulu", m.Nama)
				}
				if ada, _ := p.mesinPlugin.Modul(m); !ada {
					return nil, galat(409, "%s memang belum terpasang", m.Nama)
				}
				return p.tugas.Mulai("Mencopot "+m.Nama, 45*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) {
					return map[string]any{"pesan": m.Nama + " dicopot dari STB", "modul": m.ID}, p.copotBagian(ctx, m.ID, lapor)
				})
			}},
	}
}

// ---- mesin yang sebenarnya ----

type mesinPluginAsli struct{}

func (mesinPluginAsli) Modul(m *Modul) (terpasang, nyala bool) {
	ada := func(s string) bool {
		if s == "" {
			return true
		}
		_, err := os.Lstat(s)
		return err == nil
	}
	terpasang = ada(m.program)
	nyala = terpasang && ada(m.tanda)
	if m.ID == "database" { // MariaDB yang dipasang orang sendiri tidak dipakai sebelum bagian ini dinyalakan
		nyala = nyala && ada(setelanMaria)
	}
	return terpasang, nyala
}

func (mesinPluginAsli) Unit(ctx context.Context, unit []string, nyala bool) error {
	_, err := jalankan(ctx, nil, "systemctl", append([]string{"--quiet", map[bool]string{true: "enable", false: "disable"}[nyala], "--now"}, unit...)...)
	return err
}

func (mesinPluginAsli) Pasang(ctx context.Context, id []string, lapor func(string)) error {
	return mulaiModul(ctx, strings.Join(id, "-"), lapor)
}

func (mesinPluginAsli) Copot(ctx context.Context, id string, lapor func(string)) error {
	return mulaiModul(ctx, awalanCopot+id, lapor)
}

// mulaiModul menjalankan azzuramodul@.service sampai selesai dan meneruskan kemajuannya.
func mulaiModul(ctx context.Context, nama string, lapor func(string)) error {
	unit := "azzuramodul@" + nama + ".service"
	_, _ = jalankan(ctx, nil, "systemctl", "reset-failed", unit)
	selesai := ikutiBerkas(logModul, lapor)
	_, err := jalankan(ctx, nil, "systemctl", "start", unit)
	if sebab := selesai(); err != nil && sebab != "" {
		return galat(502, "%s", sebab)
	}
	return err
}

// errPlugin: penyebabnya ada di catatan plugin.
var errPlugin = errors.New("plugin berhenti dengan kesalahan")

func (mesinPluginAsli) Jalankan(ctx context.Context, id string) error {
	unit := "azzura-plugin@" + id + ".service"
	_, _ = jalankan(ctx, nil, "systemctl", "reset-failed", unit)
	_, err := jalankan(ctx, nil, "systemctl", "start", unit)
	if ctx.Err() != nil {
		c, batal := context.WithTimeout(context.Background(), 30*time.Second)
		defer batal()
		_, _ = jalankan(c, nil, "systemctl", "stop", unit)
		return galat(504, "terlalu lama, dihentikan")
	}
	if err == nil {
		return nil
	}
	s, _ := jalankan(ctx, nil, "systemctl", "show", "-P", "Result", unit)
	_, _ = jalankan(ctx, nil, "systemctl", "reset-failed", unit)
	switch strings.TrimSpace(s) {
	case "oom-kill":
		return galat(507, "dihentikan karena kehabisan memori")
	case "timeout":
		return galat(504, "terlalu lama, dihentikan")
	case "exit-code":
		return errPlugin
	}
	return err
}

func (mesinPluginAsli) Catatan(id string) string {
	f, err := os.Open("/run/azzurapanel/plugin-" + id + ".log")
	if err != nil {
		return ""
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, 256<<10))
	return strings.ToValidUTF8(string(b), "\uFFFD")
}

func (mesinPluginAsli) Perbarui(ctx context.Context) error {
	_, _ = jalankan(ctx, nil, "systemctl", "reset-failed", unitPerbarui)
	_, err := jalankan(ctx, nil, "systemctl", "start", "--no-block", unitPerbarui)
	return err
}

func (mesinPluginAsli) Segarkan(ctx context.Context, unit string, tunggu bool) error {
	arg := []string{"reload-or-restart", unit}
	if !tunggu {
		arg = append([]string{"--no-block"}, arg...)
	}
	_, err := jalankan(ctx, nil, "systemctl", arg...)
	return err
}

// ikutiBerkas meneruskan baris baru di sebuah berkas catatan ke lapor. Fungsi selesai memberi isi baris "GAGAL: ..." yang terakhir.
func ikutiBerkas(berkas string, lapor func(string)) (selesai func() string) {
	berhenti, beres := make(chan struct{}), make(chan struct{})
	posisi, sisa, gagal := int64(0), "", ""
	baca := func() {
		f, err := os.Open(berkas)
		if err != nil {
			return
		}
		defer f.Close()
		if st, err := f.Stat(); err != nil || st.Size() < posisi { // dikosongkan lagi oleh pemasangan yang baru
			posisi, sisa = 0, ""
		}
		b, _ := io.ReadAll(io.NewSectionReader(f, posisi, 1<<20))
		posisi += int64(len(b))
		sisa += strings.ToValidUTF8(string(b), "\uFFFD")
		for {
			baris, lain, ada := strings.Cut(sisa, "\n")
			if !ada {
				return
			}
			sisa = lain
			if g, ok := strings.CutPrefix(baris, "GAGAL: "); ok {
				gagal = g
			} else if baris = strings.TrimSpace(baris); baris != "" {
				lapor(potong(baris, 200))
			}
		}
	}
	go func() {
		defer close(beres)
		// Pembacaan pertama ditunda, supaya isi dari pemasangan sebelumnya sudah dikosongkan systemd.
		t := time.NewTicker(600 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				baca()
			case <-berhenti:
				baca()
				return
			}
		}
	}()
	return func() string {
		close(berhenti)
		<-beres
		return gagal
	}
}

// ---- dijalankan azzuramodul@.service sebagai root, di luar kotak pasir panel ----

const awalanCopot = "copot-"

// pasangModul memasang paket Debian satu atau beberapa bagian sekaligus, misalnya "database-container".
// Nama berawalan "copot-" berarti sebaliknya: paket satu bagian dibuang.
func pasangModul(nama string) error {
	if id, ya := strings.CutPrefix(nama, awalanCopot); ya {
		return copotModul(id)
	}
	if apa, ya := strings.CutPrefix(nama, modulReplikasi); ya {
		return replikasiRoot(apa)
	}
	paket, unit := []string{}, []string{}
	for _, id := range strings.Split(nama, "-") {
		m := cariModul(id)
		if m == nil || len(m.Paket) == 0 {
			return fmt.Errorf("bagian %q tidak dikenal", id)
		}
		paket, unit = append(paket, m.Paket...), append(unit, m.unit...)
	}
	ulang := false
	if slices.Contains(unit, unitMaria) { // ditaruh lebih dulu, jadi MariaDB langsung memakainya sejak pertama jalan
		if lama, err := os.ReadFile(setelanMaria); err != nil || string(lama) != string(isiSetelanMaria) {
			if err := os.MkdirAll(filepath.Dir(setelanMaria), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(setelanMaria, isiSetelanMaria, 0o644); err != nil {
				return err
			}
			ulang = true
		}
	}
	if kurang := paketKurang(paket); len(kurang) > 0 {
		ulang = ulang && !slices.Contains(kurang, "mariadb-server") // yang baru dipasang sudah menyala dengan setelan itu
		pasang := func(arg ...string) error {
			return jalankanApt(append(append([]string{"-y", "--no-install-recommends", "install"}, arg...), kurang...)...)
		}
		fmt.Println("Mengunduh " + strings.Join(kurang, ", "))
		if err := pasang("--download-only"); err != nil { // daftar paketnya kosong atau sudah lama
			fmt.Println("Memperbarui daftar paket Debian")
			if err := jalankanApt("update"); err != nil {
				return errors.New("daftar paket Debian tidak bisa diambil. Periksa sambungan internet STB")
			}
			if err := pasang("--download-only"); err != nil {
				return err
			}
		}
		if err := pasang(); err != nil {
			return err
		}
		_ = jalankanApt("clean") // berkas .deb yang baru diunduh tidak dipakai lagi
	}
	jalan := func(arg ...string) error {
		b, err := exec.Command("systemctl", arg...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("systemctl %s: %s", strings.Join(arg, " "), strings.TrimSpace(string(b)))
		}
		return nil
	}
	fmt.Println("Menyalakan " + strings.Join(unit, ", "))
	if err := jalan(append([]string{"--quiet", "enable", "--now"}, unit...)...); err != nil {
		return err
	}
	if ulang {
		return jalan("restart", unitMaria)
	}
	return nil
}

// copotModul membuang paket satu bagian beserta paket yang ikut terpasang hanya karena bagian itu.
// Yang dibuang dihitung sendiri, bukan dengan "apt autoremove" begitu saja: paket yang sudah tidak terpakai sebelum ini,
// dan paket yang dipasang orang sendiri, bukan urusan panel dan tidak disentuh.
func copotModul(id string) error {
	m := cariModul(id)
	if m == nil || !polaCopot.MatchString(id) {
		return fmt.Errorf("bagian %q tidak bisa dicopot", id)
	}
	if len(m.unit) > 0 { // unit yang berkasnya sudah tidak ada dilewati saja
		_ = exec.Command("systemctl", append([]string{"--quiet", "disable", "--now"}, m.unit...)...).Run()
	}
	dipakai, mesin := []string{}, mesinPluginAsli{}
	for i := range daftarModul {
		if x := &daftarModul[i]; x.ID != id && len(x.Paket) > 0 {
			if _, nyala := mesin.Modul(x); nyala {
				dipakai = append(dipakai, x.Paket...)
			}
		}
	}
	kurang, paket := paketKurang(m.Paket), []string{}
	for _, x := range m.Paket {
		if !slices.Contains(kurang, x) && !slices.Contains(dipakai, x) {
			paket = append(paket, x)
		}
	}
	if len(paket) == 0 {
		fmt.Println("Tidak ada paket yang perlu dicopot")
		return nil
	}
	dasar, err := simulasiApt("autoremove")
	if err != nil {
		return err
	}
	semua, err := simulasiApt(append([]string{"remove", "--auto-remove"}, paket...)...)
	if err != nil {
		return err
	}
	sendiri, _ := exec.Command("apt-mark", "showmanual").Output()
	manual, buang := strings.Fields(string(sendiri)), []string{}
	for _, x := range semua {
		switch {
		case slices.Contains(dasar, x) && !slices.Contains(paket, x):
		case slices.Contains(dipakai, x):
			return fmt.Errorf("paket %s masih dipakai bagian lain yang menyala, jadi tidak ada yang dicopot", x)
		case slices.Contains(manual, x) && !slices.Contains(paket, x):
			return fmt.Errorf("paket %s yang dipasang sendiri di STB ini membutuhkan %s, jadi tidak ada yang dicopot", x, strings.Join(paket, ", "))
		default:
			buang = append(buang, x)
		}
	}
	if len(buang) == 0 {
		fmt.Println("Tidak ada paket yang perlu dicopot")
		return nil
	}
	fmt.Printf("Mencopot %d paket: %s\n", len(buang), potong(strings.Join(buang, ", "), 150))
	if err := jalankanApt(append([]string{"-y", "remove"}, buang...)...); err != nil {
		return err
	}
	_ = jalankanApt("clean")
	return nil
}

// simulasiApt memberi nama paket yang akan dibuang sebuah perintah apt-get, tanpa mengubah apa pun.
func simulasiApt(arg ...string) ([]string, error) {
	c := exec.Command("apt-get", append([]string{"-s", "-q"}, arg...)...)
	c.Env = append(os.Environ(), "LC_ALL=C.UTF-8")
	b, err := c.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("apt-get tidak bisa menghitung paket yang dicopot: %s", potong(barisAkhir(string(b)), 300))
	}
	return paketDibuang(string(b)), nil
}

// paketDibuang membaca baris "Remv nama [versi]" dari keluaran apt-get -s.
func paketDibuang(s string) []string {
	out := []string{}
	for _, l := range strings.Split(s, "\n") {
		if f := strings.Fields(l); len(f) > 1 && f[0] == "Remv" {
			out = append(out, f[1])
		}
	}
	return out
}

func paketKurang(paket []string) []string {
	out := []string{}
	for _, x := range paket {
		b, _ := exec.Command("dpkg-query", "-W", "-f", "${db:Status-Status}", x).Output()
		if string(b) != "installed" {
			out = append(out, x)
		}
	}
	return out
}

// jalankanApt menulis kemajuan apt dalam kalimat pendek. Kalau gagal, baris aslinya yang terakhir ikut di pesan kesalahan.
func jalankanApt(arg ...string) error {
	c := exec.Command("apt-get", append([]string{"-q", "-o", "Dpkg::Use-Pty=0", "-o", "DPkg::Lock::Timeout=900", "-o", "Dpkg::Options::=--force-confold"}, arg...)...)
	c.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive", "LC_ALL=C.UTF-8")
	r, err := c.StdoutPipe()
	if err != nil {
		return err
	}
	c.Stderr = c.Stdout
	if err := c.Start(); err != nil {
		return err
	}
	akhir := []string{}
	for s := bufio.NewScanner(r); s.Scan(); {
		l := strings.TrimSpace(s.Text())
		if l == "" {
			continue
		}
		if akhir = append(akhir, l); len(akhir) > 4 {
			akhir = akhir[1:]
		}
		if k := terjemahApt(l); k != "" {
			fmt.Println(k)
		}
	}
	if err := c.Wait(); err != nil {
		return fmt.Errorf("apt-get gagal: %s", potong(strings.Join(akhir, " / "), 500))
	}
	return nil
}

func terjemahApt(l string) string {
	f := strings.Fields(l)
	switch {
	case strings.HasPrefix(l, "Get:") && len(f) >= 5 && !strings.Contains(l, "InRelease") && !strings.Contains(l, "Packages"):
		return "Mengunduh " + f[4]
	case strings.HasPrefix(l, "Unpacking ") && len(f) > 1:
		return "Membuka " + strings.Split(f[1], ":")[0]
	case strings.HasPrefix(l, "Setting up ") && len(f) > 2:
		return "Menyiapkan " + strings.Split(f[2], ":")[0]
	case strings.HasPrefix(l, "Removing ") && len(f) > 1:
		return "Mencopot " + strings.Split(f[1], ":")[0]
	}
	return ""
}

// ---- dijalankan azzuraoptimasi.service sebagai root saat STB menyala ----

// setelanMesin diukur di STB S905X dengan RAM 2 GB dan microSD:
//   - halaman besar hanya untuk program yang memintanya: RAM MariaDB turun dari 118 ke 87 MB, kecepatannya sama;
//   - penjadwal mq-deadline: selama ada yang menulis berkas besar, tulisan database paling lama 29 ms, tadinya lebih dari satu detik;
//   - CPU di kecepatan penuh: jawaban aplikasi dan panel hampir dua kali lebih cepat, dan saat menganggur hanya 1 sampai 2 derajat lebih hangat.
var setelanMesin = []struct{ berkas, nilai, tersedia string }{
	{"/sys/kernel/mm/transparent_hugepage/enabled", "madvise", ""},
	{"/sys/block/mmcblk[0-9]/queue/scheduler", "mq-deadline", ""},
	{"/sys/devices/system/cpu/cpufreq/policy[0-9]*/scaling_governor", "performance", "scaling_available_governors"},
}

const semulaMesin = "/run/azzuraoptimasi.json"

// nilaiDipilih membaca berkas pilihan kernel seperti "always [madvise] never", atau yang isinya satu nilai saja.
func nilaiDipilih(s string) string {
	if _, x, ada := strings.Cut(s, "["); ada {
		x, _, _ = strings.Cut(x, "]")
		return x
	}
	return strings.TrimSpace(s)
}

// setelMesin menerapkan setelan di atas, atau mengembalikan nilai yang berlaku sebelumnya.
// Pilihan yang tidak dikenal kernel atau tidak ada di perangkat ini dilewati.
func setelMesin(kembali bool) error {
	semula := map[string]string{}
	if b, err := os.ReadFile(semulaMesin); err == nil {
		_ = json.Unmarshal(b, &semula)
	}
	if kembali {
		for f, v := range semula {
			if err := os.WriteFile(f, []byte(v), 0o644); err == nil {
				fmt.Printf("%s: %s\n", f, v)
			}
		}
		_ = os.Remove(semulaMesin)
		return nil
	}
	for _, x := range setelanMesin {
		l, _ := filepath.Glob(x.berkas)
		for _, f := range l {
			b, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			pilihan := string(b)
			if x.tersedia != "" {
				t, _ := os.ReadFile(filepath.Join(filepath.Dir(f), x.tersedia))
				pilihan = string(t)
			}
			kini := nilaiDipilih(string(b))
			if kini == x.nilai || !slices.Contains(strings.FieldsFunc(pilihan, func(r rune) bool { return strings.ContainsRune(" []\n", r) }), x.nilai) {
				continue
			}
			if err := os.WriteFile(f, []byte(x.nilai), 0o644); err != nil {
				fmt.Printf("%s tidak bisa diubah: %v\n", f, err)
				continue
			}
			if semula[f] == "" {
				semula[f] = kini
			}
			fmt.Printf("%s: %s, tadinya %s\n", f, x.nilai, kini)
		}
	}
	b, err := json.Marshal(semula)
	if err != nil {
		return err
	}
	return os.WriteFile(semulaMesin, b, 0o600)
}
