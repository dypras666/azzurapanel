package main

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	polaContainer = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,62}$`)
	polaImage     = regexp.MustCompile(`^[a-z0-9]+(?:[._-]+[a-z0-9]+)*(?::[0-9]{1,5})?(?:/[a-z0-9]+(?:[._-]+[a-z0-9]+)*)*(?::[A-Za-z0-9_][A-Za-z0-9_.-]{0,127})?(?:@sha256:[a-f0-9]{64})?$`)
	polaEnv       = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,127}$`)
	polaUnit      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9@_.:-]{0,200}\.(service|socket|timer|mount|path)$`)
	polaIDTugas   = regexp.MustCompile(`^[a-f0-9]{12}$`)
)

// PortDB adalah port MariaDB di STB.
const PortDB = 3306

// daftarkan mengisi semua kemampuan panel. Menambah satu baris di sini langsung menambah API dan tool MCP-nya.
func (p *Panel) daftarkan() {
	idWadah := Param{Nama: "id", Jenis: "string", Ket: "Nama atau ID container", Wajib: true, Pola: polaContainer, PolaKet: "pakai nama atau ID dari daftar container"}
	wadah := func(a Arg) (string, error) {
		if strings.HasPrefix(a.S("id"), awalanMaria) {
			return "", galat(409, "itu server MariaDB, urus lewat halaman Database")
		}
		return a.S("id"), nil
	}
	baris := Param{Nama: "baris", Jenis: "integer", Ket: "Jumlah baris terakhir", Min: 1, Maks: 2000, Bawaan: 200}
	unit := Param{Nama: "unit", Jenis: "string", Ket: "Nama layanan, misalnya mariadb.service", Wajib: true, Pola: polaUnit, PolaKet: "pakai nama dari daftar layanan"}
	aksi := Param{Nama: "aksi", Jenis: "string", Ket: "mulai, henti, atau ulang (mulai ulang)", Wajib: true, Pilihan: []string{"mulai", "henti", "ulang"}}
	image := Param{Nama: "image", Jenis: "string", Ket: "Nama image, misalnya nginx:alpine. Tanpa alamat berarti dari Docker Hub. Harus tersedia untuk arm64", Wajib: true, Pola: polaImage, PolaKet: "contoh yang benar: nginx:alpine atau ghcr.io/nama/aplikasi:1.0"}

	p.ops = []*Operasi{
		{ID: "server_ringkasan", Judul: "Ringkasan server", Metode: "GET", Jalur: "/sistem", Izin: IzinBaca,
			Ket:   "Keadaan STB sekarang: CPU, suhu, RAM, disk, jaringan, dan lama menyala.",
			Jalan: func(ctx context.Context, a Arg) (any, error) { return p.sistem.Ringkasan(ctx) }},
		{ID: "server_periksa", Judul: "Periksa masalah", Metode: "GET", Jalur: "/sistem/periksa", Izin: IzinBaca,
			Ket: "Mencari hal yang perlu ditangani: disk hampir penuh, suhu tinggi, aplikasi, layanan, atau container yang gagal, dan database yang belum dicadangkan. Mulai dari sini kalau ada keluhan.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				return map[string]any{"masalah": p.periksaServer(ctx)}, nil
			}},
		{ID: "server_grafik", Judul: "Grafik pemakaian", Metode: "GET", Jalur: "/sistem/grafik", Izin: IzinBaca,
			Ket: "Riwayat pemakaian CPU, RAM, suhu, dan jaringan. Tersimpan di memori, jadi mulai dari nol setelah STB dinyalakan ulang.",
			Param: []Param{
				{Nama: "rentang", Jenis: "string", Ket: "1jam atau 24jam", Pilihan: []string{"1jam", "24jam"}, Bawaan: "1jam"},
				{Nama: "titik", Jenis: "integer", Ket: "Jumlah titik terbanyak", Min: 10, Maks: 360, Bawaan: 60}},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				return p.grafik.Ambil(a.S("rentang"), a.I("titik")), nil
			}},
		{ID: "server_daya", Judul: "Nyalakan ulang atau matikan STB", Metode: "POST", Jalur: "/sistem/daya", Izin: IzinPenuh,
			Ket:   "Menyalakan ulang atau mematikan STB. Setelah dimatikan, STB hanya bisa dinyalakan lagi dengan menekan tombolnya.",
			Param: []Param{{Nama: "aksi", Jenis: "string", Ket: "mulai-ulang atau matikan", Wajib: true, Pilihan: []string{"mulai-ulang", "matikan"}}},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				kata := map[string]string{"mulai-ulang": "reboot", "matikan": "poweroff"}[a.S("aksi")]
				return beres("STB akan %s dalam beberapa detik", map[string]string{"reboot": "menyala ulang", "poweroff": "mati"}[kata]), p.sistem.Daya(ctx, kata)
			}},
		{ID: "server_zona", Judul: "Ganti zona waktu", Metode: "PUT", Jalur: "/sistem/zona", Izin: IzinPenuh,
			Ket:   "Mengganti zona waktu STB, yang menentukan jam cadangan harian dan jam di log.",
			Param: []Param{{Nama: "zona", Jenis: "string", Ket: "Nama zona waktu, misalnya Asia/Jakarta", Wajib: true, Pola: polaZona, PolaKet: "contoh yang benar Asia/Jakarta", Maks: 60}},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				return beres("Zona waktu sekarang %s", a.S("zona")), p.sistem.AturZona(ctx, a.S("zona"))
			}},
	}
	p.ops = slices.Concat(p.ops, p.opsAplikasi(), p.opsPerintah(), p.opsBun(), p.opsNext(), p.opsGo(), p.opsPHP(), []*Operasi{
		{ID: "container_daftar", Judul: "Daftar container", Metode: "GET", Jalur: "/container", Izin: IzinBaca,
			Ket: "Semua container beserta keadaan, port, serta pemakaian memori, CPU, disk, dan jaringan. Disk dan jaringan dalam byte sejak container dinyalakan; memori_maks 0 berarti tanpa batas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				l, err := p.wadah.Daftar(ctx)
				return map[string]any{"container": l}, err
			}},
		{ID: "container_lihat", Judul: "Rincian container", Metode: "GET", Jalur: "/container/{id}", Izin: IzinBaca, Param: []Param{idWadah},
			Ket: "Rincian satu container: perintah, variabel, volume, batas memori, dan penyebab berhenti. Nilai yang tampak seperti sandi disembunyikan.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				id, err := wadah(a)
				if err != nil {
					return nil, err
				}
				return p.wadah.Lihat(ctx, id)
			}},
		{ID: "container_log", Judul: "Log container", Metode: "GET", Jalur: "/container/{id}/log", Izin: IzinBaca, Param: []Param{idWadah, baris},
			Ket: "Catatan terakhir dari sebuah container.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				id, err := wadah(a)
				if err != nil {
					return nil, err
				}
				s, err := p.wadah.Log(ctx, id, a.I("baris"))
				return map[string]any{"log": s}, err
			}},
		{ID: "container_buat", Judul: "Buat container", Metode: "POST", Jalur: "/container", Izin: IzinKelola,
			Ket: "Mengunduh image kalau belum ada, lalu membuat dan menyalakan container. Untuk aplikasi JavaScript, TypeScript, atau PHP, aplikasi_buat lebih hemat RAM. Dari dalam container, database STB dihubungi lewat host.containers.internal dengan port server-nya, 3306 untuk server utama. Berjalan sebagai tugas.",
			Param: []Param{
				{Nama: "nama", Jenis: "string", Ket: "Nama container", Wajib: true, Pola: polaContainer, PolaKet: "pakai huruf, angka, titik, garis bawah, atau tanda hubung"},
				image,
				{Nama: "port", Jenis: "daftar", Ket: "Port yang dibuka, bentuknya port_STB:port_container, misalnya 8080:80", Pola: polaPort, PolaKet: "contoh yang benar 8080:80 atau 5353:53/udp"},
				{Nama: "env", Jenis: "peta", Ket: "Variabel lingkungan", Pola: polaEnv, PolaKet: "pakai huruf, angka, dan garis bawah", Rahasia: true},
				{Nama: "volume", Jenis: "daftar", Ket: "Tempat data yang tetap ada walau container dihapus: nama:/tujuan atau /srv/folder:/tujuan. Tambah :ro supaya hanya bisa dibaca", Pola: polaVolume, PolaKet: "contoh yang benar data:/var/lib/app atau /srv/web:/usr/share/nginx/html:ro"},
				{Nama: "perintah", Jenis: "daftar", Ket: "Perintah pengganti, satu kata per isian. Biasanya tidak perlu", Rahasia: true, Maks: 2000},
				{Nama: "memori_mb", Jenis: "integer", Ket: "Batas memori dalam MB. 0 berarti tanpa batas", Min: 0, Maks: 8192, Bawaan: 256},
				{Nama: "cpu", Jenis: "number", Ket: "Batas jumlah inti CPU, misalnya 1.5. 0 berarti tanpa batas", Min: 0, Maks: 64, Bawaan: 0.0},
				{Nama: "otomatis", Jenis: "boolean", Ket: "Nyalakan lagi sendiri setelah gagal atau STB menyala ulang", Bawaan: true}},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				s := SpekContainer{Nama: a.S("nama"), Image: a.S("image"), Port: a.L("port"), Env: a.P("env"), Volume: a.L("volume"), Perintah: a.L("perintah"),
					MemoriMB: a.I("memori_mb"), CPU: a.F("cpu"), Otomatis: a.B("otomatis")}
				if s.MemoriMB > 0 && s.MemoriMB < 16 {
					return nil, galat(400, "batas memori paling kecil 16 MB")
				}
				port, err := uraiPort(s.Port)
				if err != nil {
					return nil, err
				}
				for _, awalan := range []string{awalanMaria, awalanPlugin} {
					if strings.HasPrefix(s.Nama, awalan) {
						return nil, galat(400, "awalan %s dipakai panel, pilih nama lain", awalan)
					}
				}
				l, err := p.wadah.Daftar(ctx)
				if err != nil {
					return nil, err
				}
				if err := cekBentrok(s, l); err != nil {
					return nil, err
				}
				dipakai := p.portDipakai(ctx)
				for _, q := range port {
					if siapa := dipakai[q["host_port"].(int)]; siapa != "" && q["protocol"] == "tcp" {
						return nil, galat(409, "port %d sudah dipakai %s, pilih port lain", q["host_port"], siapa)
					}
				}
				return p.tugas.Mulai("Membuat container "+s.Nama, 30*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) { return p.wadah.Buat(ctx, s, lapor) })
			}},
		{ID: "container_aksi", Judul: "Nyalakan atau hentikan container", Metode: "POST", Jalur: "/container/{id}/aksi", Izin: IzinKelola, Param: []Param{idWadah, aksi},
			Ket: "Menyalakan, menghentikan, atau memulai ulang container.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				id, err := wadah(a)
				if err != nil {
					return nil, err
				}
				return beres("Container %s: %s", id, hasilAksi[a.S("aksi")]), p.wadah.Aksi(ctx, id, a.S("aksi"))
			}},
		{ID: "container_hapus", Judul: "Hapus container", Metode: "DELETE", Jalur: "/container/{id}", Izin: IzinPenuh, Param: []Param{idWadah},
			Ket: "Menghapus container beserta alamat publiknya. Volume dan isi folder /srv tidak ikut terhapus.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				id, err := wadah(a)
				if err != nil {
					return nil, err
				}
				c, err := p.wadah.Lihat(ctx, id)
				if err != nil {
					return nil, err
				}
				if id, ok := strings.CutPrefix(c.Nama, awalanPlugin); ok {
					if _, err := p.bacaPlugin(id); err == nil {
						return nil, galat(409, "container ini milik plugin %s. Matikan atau hapus pluginnya di halaman Plugin", id)
					}
				}
				if err := p.lepasTujuan(ctx, "container", c.Nama); err != nil {
					return nil, err
				}
				return beres("Container %s dihapus. Volume dan folder /srv-nya tetap ada", c.Nama), p.wadah.Hapus(ctx, id)
			}},

		{ID: "image_daftar", Judul: "Daftar image", Metode: "GET", Jalur: "/image", Izin: IzinBaca,
			Ket: "Image yang tersimpan di STB beserta ukurannya.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				l, err := p.wadah.Image(ctx)
				return map[string]any{"image": l}, err
			}},
		{ID: "image_tarik", Judul: "Unduh image", Metode: "POST", Jalur: "/image", Izin: IzinKelola, Param: []Param{image},
			Ket: "Mengunduh image, atau memperbaruinya kalau ada versi baru. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				return p.tugas.Mulai("Mengunduh "+a.S("image"), 30*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) {
					return beres("Image %s siap dipakai", a.S("image")), p.wadah.TarikImage(ctx, a.S("image"), lapor)
				})
			}},
		{ID: "image_hapus", Judul: "Hapus image", Metode: "DELETE", Jalur: "/image", Izin: IzinPenuh, Param: []Param{image},
			Ket: "Menghapus satu image. Ditolak kalau masih dipakai container.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				return beres("Image %s dihapus", a.S("image")), p.wadah.HapusImage(ctx, a.S("image"))
			}},
		{ID: "image_bersihkan", Judul: "Bersihkan image", Metode: "POST", Jalur: "/image/bersihkan", Izin: IzinPenuh,
			Ket: "Menghapus semua image yang tidak dipakai container mana pun, untuk melegakan microSD.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				n, b, err := p.wadah.BersihkanImage(ctx)
				return map[string]any{"pesan": fmt.Sprintf("%d image dihapus", n), "jumlah": n, "ukuran": b}, err
			}},
	})
	p.ops = slices.Concat(p.ops, p.opsDatabase(), p.opsMaria(), p.opsReplikasiMaria(), p.opsTunnel(), p.opsDomain(), p.opsSSL(), p.opsModul(), p.opsPlugin(), p.opsReplikasi(), p.opsPenyimpanan(), p.opsFirewall(), p.opsWAF(), p.opsLalin(), p.opsKeamanan(), p.opsPembaruan(), []*Operasi{
		{ID: "layanan_daftar", Judul: "Daftar layanan", Metode: "GET", Jalur: "/layanan", Izin: IzinBaca,
			Ket: "Layanan penting di STB dan layanan yang sedang gagal.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				l, err := p.sistem.Layanan(ctx)
				return map[string]any{"layanan": p.tanpaModulMati(l)}, err
			}},
		{ID: "layanan_aksi", Judul: "Nyalakan atau hentikan layanan", Metode: "POST", Jalur: "/layanan/{unit}/aksi", Izin: IzinKelola, Param: []Param{unit, aksi},
			Ket: "Menyalakan, menghentikan, atau memulai ulang layanan. Layanan yang menjaga akses ke STB tidak bisa dihentikan.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				return beres("%s: %s", a.S("unit"), hasilAksi[a.S("aksi")]), p.sistem.AksiLayanan(ctx, a.S("unit"), a.S("aksi"))
			}},
		{ID: "layanan_log", Judul: "Log layanan", Metode: "GET", Jalur: "/layanan/{unit}/log", Izin: IzinBaca, Param: []Param{unit, baris},
			Ket: "Catatan terakhir dari sebuah layanan.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				s, err := p.sistem.LogLayanan(ctx, a.S("unit"), a.I("baris"))
				return map[string]any{"log": s}, err
			}},

		{ID: "tugas_daftar", Judul: "Daftar tugas", Metode: "GET", Jalur: "/tugas", Izin: IzinBaca,
			Ket:   "Pekerjaan panjang yang sedang berjalan dan yang baru selesai.",
			Jalan: func(ctx context.Context, a Arg) (any, error) { return map[string]any{"tugas": p.tugas.Daftar()}, nil }},
		{ID: "tugas_lihat", Judul: "Lihat tugas", Metode: "GET", Jalur: "/tugas/{id}", Izin: IzinBaca,
			Ket:   "Kemajuan dan hasil satu tugas.",
			Param: []Param{{Nama: "id", Jenis: "string", Ket: "ID tugas", Wajib: true, Pola: polaIDTugas, PolaKet: "pakai ID dari daftar tugas"}},
			Jalan: func(ctx context.Context, a Arg) (any, error) { return p.tugas.Lihat(a.S("id")) }},
		{ID: "riwayat", Judul: "Riwayat perubahan", Metode: "GET", Jalur: "/riwayat", Izin: IzinBaca,
			Ket:   "Siapa mengubah apa, lewat web, API, atau MCP.",
			Param: []Param{{Nama: "jumlah", Jenis: "integer", Ket: "Jumlah catatan", Min: 1, Maks: maksRiwayat, Bawaan: 50}},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				return map[string]any{"riwayat": p.riwayat.Terbaru(a.I("jumlah"))}, nil
			}},
	})
	for _, f := range opsHalaman {
		p.ops = append(p.ops, f(p)...)
	}
	p.perID = map[string]*Operasi{}
	for _, o := range p.ops {
		o.ruas = pecahJalur(o.Jalur)
		awal, _, _ := strings.Cut(o.ID, "_")
		o.Modul = modulOperasi[awal]
		if m, ada := halamanPlugin[awal]; ada {
			o.Halaman, o.Modul = awal, m
		}
		p.perID[o.ID] = o
	}
}

var polaZona = regexp.MustCompile(`^[A-Za-z]+(?:/[A-Za-z0-9_+-]+){0,2}$`)

var hasilAksi = map[string]string{"mulai": "sudah dinyalakan", "henti": "sudah dihentikan", "ulang": "sudah dimulai ulang"}

func beres(f string, a ...any) map[string]any { return map[string]any{"pesan": fmt.Sprintf(f, a...)} }

// cekBentrok memberi tahu lebih awal kalau nama atau port sudah dipakai, sebelum mengunduh image yang besar.
func cekBentrok(s SpekContainer, l []Container) error {
	for _, c := range l {
		if c.Nama == s.Nama {
			return galat(409, "container bernama %s sudah ada", s.Nama)
		}
		for _, q := range c.Port {
			for _, baru := range s.Port {
				m := polaPort.FindStringSubmatch(baru)
				if m == nil {
					continue
				}
				proto := m[3]
				if proto == "" {
					proto = "tcp"
				}
				if strings.HasPrefix(q, m[1]+":") && strings.HasSuffix(q, "/"+proto) {
					return galat(409, "port %s sudah dipakai container %s, pilih port lain", m[1], c.Nama)
				}
			}
		}
	}
	return nil
}

// Masalah adalah satu hal yang perlu ditangani pemilik STB.
type Masalah struct {
	Tingkat string `json:"tingkat"` // bahaya atau awas
	Judul   string `json:"judul"`
	Saran   string `json:"saran"`
	Bagian  string `json:"bagian"` // halaman panel yang terkait
}

func (p *Panel) periksaServer(ctx context.Context) []Masalah {
	out := []Masalah{}
	tambah := func(tingkat, bagian, saran, judul string, a ...any) {
		out = append(out, Masalah{tingkat, fmt.Sprintf(judul, a...), saran, bagian})
	}
	if r, err := p.sistem.Ringkasan(ctx); err != nil {
		tambah("bahaya", "ringkasan", err.Error(), "Keadaan STB tidak terbaca")
	} else {
		for _, d := range r.Disk {
			if d.Persen >= 95 {
				tambah("bahaya", "container", "Hapus cadangan lama atau bersihkan image yang tidak dipakai. Database bisa berhenti kalau disk penuh.", "Disk %s hampir habis, terpakai %.0f%%", d.Tempat, d.Persen)
			} else if d.Persen >= 85 {
				tambah("awas", "container", "Bersihkan image yang tidak dipakai atau pindahkan cadangan lama.", "Disk %s mulai penuh, terpakai %.0f%%", d.Tempat, d.Persen)
			}
		}
		if r.CPU.Suhu >= 85 {
			tambah("bahaya", "ringkasan", "Beri STB aliran udara atau pendingin. CPU akan melambat sendiri supaya tidak rusak.", "STB terlalu panas, %.0f derajat", r.CPU.Suhu)
		} else if r.CPU.Suhu >= 75 {
			tambah("awas", "ringkasan", "Jauhkan dari tempat tertutup dan pastikan lubang udaranya terbuka.", "STB mulai panas, %.0f derajat", r.CPU.Suhu)
		}
		if r.RAM.Persen >= 92 {
			tambah("awas", "container", "Hentikan container yang tidak dipakai atau kecilkan batas memorinya.", "RAM hampir habis, terpakai %.0f%%", r.RAM.Persen)
		}
	}
	if l, err := p.sistem.Layanan(ctx); err == nil {
		for _, x := range p.tanpaModulMati(l) {
			if x.Keadaan == "gagal" {
				tambah("bahaya", "layanan", "Buka log-nya untuk melihat penyebab, lalu coba mulai ulang.", "Layanan %s gagal", x.Nama)
			}
		}
	}
	if !p.modulAktif("container") {
		// Podman tidak dibangunkan hanya untuk diperiksa.
	} else if l, err := p.wadah.Daftar(ctx); err != nil {
		tambah("bahaya", "layanan", "Mulai ulang podman.socket di halaman Layanan.", "Container tidak bisa dibaca")
	} else {
		for _, c := range l {
			if c.Keadaan == "gagal" {
				tambah("awas", "container", "Buka log-nya untuk melihat penyebab.", "Container %s berhenti karena gagal (kode %d)", c.Nama, c.KodeKeluar)
			}
		}
	}
	if p.modulAktif("aplikasi") {
		p.periksaApp(ctx, tambah)
	}
	if p.modulAktif("domain") {
		p.periksaDomain(ctx, tambah)
	}
	if p.modulAktif("database") {
		p.periksaCadangan(ctx, tambah)
	}
	p.periksaPlugin(tambah)
	p.periksaLokasi(tambah)
	p.periksaKeamanan(tambah)
	p.periksaPembaruan(tambah)
	return out
}

func (p *Panel) periksaCadangan(ctx context.Context, tambah func(tingkat, bagian, saran, judul string, a ...any)) {
	if server, err := p.daftarMaria(ctx); err == nil {
		for _, s := range server {
			if s.Keadaan == "gagal" {
				tambah("bahaya", "database", "Buka log-nya di bagian Server untuk melihat penyebab, lalu coba mulai ulang.", "Server MariaDB %s gagal", s.Nama)
			}
			if s.Replika != nil && s.Keadaan == "jalan" {
				if k, err := p.keadaanReplika(ctx, s.Nama); err == nil && !(k.Tersambung && k.Jalan) {
					tambah("awas", "database", "Buka server itu di halaman Database, bagian Server, untuk melihat penyebabnya.", "Replika MariaDB %s tidak mengikuti server utamanya", s.Nama)
				}
			}
		}
	}
	l, _, err := p.semuaDB(ctx)
	if err != nil {
		tambah("bahaya", "database", "Nyalakan server utama di halaman Database, bagian Server.", "Database tidak bisa dihubungi")
		return
	}
	c, err := p.daftarCadangan()
	if err != nil {
		return
	}
	akhir := map[string]time.Time{}
	for _, x := range c {
		if k := x.Server + "@" + x.DB; x.Jenis != "unggahan" && x.Waktu.After(akhir[k]) {
			akhir[k] = x.Waktu
		}
	}
	var lama []string
	for _, d := range l {
		if d.Tabel > 0 && !p.replikaSini(d.Server) && time.Since(akhir[d.Server+"@"+d.Nama]) > 48*time.Hour {
			lama = append(lama, d.Nama)
		}
	}
	if len(lama) > 0 {
		tambah("awas", "database", "Cadangkan sekarang, atau nyalakan cadangan harian di Pengaturan.", "Belum ada cadangan baru untuk %s", strings.Join(lama, ", "))
	}
}

// simpanUnggahan menerima berkas .sql atau .sql.gz dari PC dan menyimpannya sebagai cadangan.
func (p *Panel) simpanUnggahan(server, db string, r io.Reader) (*Cadangan, error) {
	if err := cekNamaDB(db); err != nil {
		return nil, err
	}
	isi, err := bukaSQL(r)
	if err != nil {
		return nil, err
	}
	return p.buatCadangan(server, db, "unggahan", func(w io.Writer) error {
		r := buatSaring(isi)
		n, err := io.Copy(w, r)
		if err != nil {
			return galat(400, "berkas tidak tersimpan sampai selesai: %v", err)
		}
		if n == 0 {
			return galat(400, "berkasnya kosong")
		}
		return r.cekSatu()
	})
}
