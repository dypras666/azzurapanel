package main

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
)

// Pengguna database di AzzrDbManager: daftar akun MariaDB, membuat dan menghapusnya, dan mengatur izinnya per database.
// Satu pengguna di sini adalah satu nama. Seperti di halaman Database, pengguna khusus STB punya dua akun MariaDB
// (localhost dan 127.0.0.1) dan pengguna jaringan punya satu (%), tetapi bagi pemiliknya itu satu orang.

// hakDB berurutan sama dengan kolomHakDB. GRANT OPTION sengaja tidak ada: pengguna tidak boleh membagi izinnya sendiri.
var (
	hakDB      = []string{"SELECT", "INSERT", "UPDATE", "DELETE", "CREATE", "DROP", "REFERENCES", "INDEX", "ALTER", "CREATE TEMPORARY TABLES", "LOCK TABLES", "CREATE VIEW", "SHOW VIEW", "CREATE ROUTINE", "ALTER ROUTINE", "EXECUTE", "EVENT", "TRIGGER"}
	kolomHakDB = "Select_priv,Insert_priv,Update_priv,Delete_priv,Create_priv,Drop_priv,References_priv,Index_priv,Alter_priv,Create_tmp_table_priv,Lock_tables_priv,Create_view_priv,Show_view_priv,Create_routine_priv,Alter_routine_priv,Execute_priv,Event_priv,Trigger_priv"
	// hakGlobal: izin yang berlaku di semua database. Akun yang punya salah satunya tidak diubah dari panel.
	hakGlobal   = [][2]string{{"Select_priv", "SELECT"}, {"Insert_priv", "INSERT"}, {"Update_priv", "UPDATE"}, {"Delete_priv", "DELETE"}, {"Create_priv", "CREATE"}, {"Drop_priv", "DROP"}, {"Grant_priv", "GRANT"}, {"Super_priv", "SUPER"}, {"Create_user_priv", "CREATE USER"}, {"File_priv", "FILE"}, {"Process_priv", "PROCESS"}, {"Reload_priv", "RELOAD"}, {"Shutdown_priv", "SHUTDOWN"}}
	tingkatIzin = []string{"baca", "tulis", "penuh", "cabut"}
	hakTingkat  = map[string][]string{"baca": {"SELECT"}, "tulis": {"SELECT", "INSERT", "UPDATE", "DELETE"}}
)

type IzinDB struct {
	DB      string   `json:"db"`
	Tingkat string   `json:"tingkat"`       // baca, tulis, penuh, atau khusus (susunan yang tidak dibuat panel)
	Hak     []string `json:"hak,omitempty"` // hanya untuk khusus
}

type AkunDB struct {
	Nama     string   `json:"nama"`
	Asal     []string `json:"asal"`     // host MariaDB-nya
	Jaringan bool     `json:"jaringan"` // boleh masuk dari perangkat lain
	Bersandi bool     `json:"bersandi"`
	Kelola   bool     `json:"kelola"` // boleh diubah dari panel
	Global   []string `json:"global"` // izin di semua database
	Izin     []IzinDB `json:"izin"`
}

// pengurusAkun dipenuhi server database yang akunnya bisa diurus dari panel.
type pengurusAkun interface {
	DaftarAkun(ctx context.Context) ([]AkunDB, error)
	BuatAkun(ctx context.Context, nama, sandi string, jaringan bool) error
	HapusAkun(ctx context.Context, nama string) error
	AturIzin(ctx context.Context, nama, db, tingkat string) error
}

// tingkatDari membaca deretan Y/N dari mysql.db.
func tingkatDari(yn string) (string, []string) {
	punya := []string{}
	for i, h := range hakDB {
		if i < len(yn) && yn[i] == 'Y' {
			punya = append(punya, h)
		}
	}
	switch {
	case len(punya) == len(hakDB):
		return "penuh", nil
	case slices.Equal(punya, hakTingkat["tulis"]):
		return "tulis", nil
	case slices.Equal(punya, hakTingkat["baca"]):
		return "baca", nil
	}
	return "khusus", punya
}

// susunAkun menggabungkan baris mysql.user (User, Host, bersandi, izin global) dan mysql.db (User, Host, Db, Y/N) menjadi satu entri per nama.
func susunAkun(orang, izin [][]string) []AkunDB {
	out, letak := []AkunDB{}, map[string]int{}
	for _, x := range orang {
		if len(x) < 4 {
			continue
		}
		i, ada := letak[x[0]]
		if !ada {
			i, letak[x[0]] = len(out), len(out)
			out = append(out, AkunDB{Nama: x[0], Asal: []string{}, Kelola: polaPengguna.MatchString(x[0]) && !orangBawaan[x[0]], Global: []string{}, Izin: []IzinDB{}})
		}
		a := &out[i]
		a.Asal = append(a.Asal, x[1])
		a.Jaringan = a.Jaringan || !hostLokal(x[1])
		a.Bersandi = a.Bersandi || x[2] == "1"
		for _, g := range strings.Split(x[3], ",") {
			if g != "" && !slices.Contains(a.Global, g) {
				a.Global = append(a.Global, g)
			}
		}
		a.Kelola = a.Kelola && len(a.Global) == 0 && (hostLokal(x[1]) || x[1] == "%")
	}
	// Izin yang berbeda antara dua asal satu nama ditampilkan sebagai khusus, supaya tidak ada yang tersembunyi.
	for _, x := range izin {
		if len(x) < 4 {
			continue
		}
		i, ada := letak[x[0]]
		if !ada {
			continue
		}
		a, db := &out[i], strings.ReplaceAll(x[2], `\`, "")
		t, hak := tingkatDari(x[3])
		if j := slices.IndexFunc(a.Izin, func(z IzinDB) bool { return z.DB == db }); j < 0 {
			a.Izin = append(a.Izin, IzinDB{DB: db, Tingkat: t, Hak: hak})
		} else if z := &a.Izin[j]; z.Tingkat != t || !slices.Equal(z.Hak, hak) {
			gabung := append(hakLengkap(z.Tingkat, z.Hak), hakLengkap(t, hak)...)
			sort.Strings(gabung)
			z.Tingkat, z.Hak = "khusus", slices.Compact(gabung)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Nama < out[j].Nama })
	return out
}

func hakLengkap(tingkat string, hak []string) []string {
	switch tingkat {
	case "khusus":
		return slices.Clone(hak)
	case "penuh":
		return slices.Clone(hakDB)
	}
	return slices.Clone(hakTingkat[tingkat])
}

func sqlGlobal() string {
	l := make([]string, len(hakGlobal))
	for i, g := range hakGlobal {
		l[i] = fmt.Sprintf("IF(%s='Y','%s',NULL)", g[0], g[1])
	}
	return "CONCAT_WS(','," + strings.Join(l, ",") + ")"
}

// sqlBeriIzin menyusun perintah untuk satu asal. simpanan adalah nama database persis seperti tercatat di mysql.db,
// kosong kalau asal itu belum punya izin di database tersebut.
func sqlBeriIzin(nama, host, db, simpanan, tingkat string) []string {
	q := []string{}
	if simpanan != "" {
		q = append(q, fmt.Sprintf("REVOKE ALL PRIVILEGES ON `%s`.* FROM '%s'@'%s'", strings.ReplaceAll(simpanan, "`", "``"), nama, host))
	}
	switch tingkat {
	case "penuh":
		q = append(q, sqlIzin(db, nama, host))
	case "baca", "tulis":
		q = append(q, fmt.Sprintf("GRANT %s ON `%s`.* TO '%s'@'%s'", strings.Join(hakTingkat[tingkat], ", "), polaGrant(db), nama, host))
	}
	return q
}

func (m mariaDB) DaftarAkun(ctx context.Context) ([]AkunDB, error) {
	orang, err := m.sql(ctx, "SELECT User, Host, IF(Password<>'' OR authentication_string<>'',1,0), "+sqlGlobal()+" FROM mysql.user WHERE User<>'' AND is_role<>'Y' ORDER BY User, Host")
	if err != nil {
		return nil, err
	}
	izin, err := m.sql(ctx, "SELECT User, Host, Db, CONCAT("+kolomHakDB+") FROM mysql.db WHERE User<>'' ORDER BY User, Db, Host")
	if err != nil {
		return nil, err
	}
	return susunAkun(orang, izin), nil
}

// akunKelola mencari satu pengguna dan menolak yang tidak boleh diubah dari panel.
func akunKelola(l []AkunDB, nama string) (*AkunDB, error) {
	if err := cekPenggunaDB(nama); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(l, func(a AkunDB) bool { return a.Nama == nama })
	if i < 0 {
		return nil, galat(404, "pengguna database %s tidak ada", nama)
	}
	if !l[i].Kelola {
		return nil, galat(409, "pengguna %s tidak dibuat lewat panel atau punya izin di semua database, jadi tidak diubah dari sini. Pakai konsol SQL kalau memang perlu", nama)
	}
	return &l[i], nil
}

func (m mariaDB) BuatAkun(ctx context.Context, nama, sandi string, jaringan bool) error {
	if err := errorPertama(cekPenggunaDB(nama), cekSandiDB(sandi)); err != nil {
		return err
	}
	ada, err := m.sql(ctx, fmt.Sprintf("SELECT Host FROM mysql.global_priv WHERE User='%s'", nama))
	if err != nil {
		return err
	}
	if len(ada) > 0 {
		return galat(409, "pengguna %s sudah ada, pakai nama lain", nama)
	}
	q := []string{}
	for _, h := range hostUntuk(jaringan) {
		q = append(q, fmt.Sprintf("CREATE USER '%s'@'%s' IDENTIFIED BY '%s'", nama, h, sandi))
	}
	if _, err := m.sql(ctx, q...); err != nil {
		_, _ = m.sql(ctx, fmt.Sprintf("DROP USER IF EXISTS '%[1]s'@'localhost', '%[1]s'@'127.0.0.1', '%[1]s'@'%%'", nama)) // baru dibuat di sini, aman dibersihkan
		return err
	}
	return nil
}

func (m mariaDB) HapusAkun(ctx context.Context, nama string) error {
	l, err := m.DaftarAkun(ctx)
	if err != nil {
		return err
	}
	a, err := akunKelola(l, nama)
	if err != nil {
		return err
	}
	q := []string{}
	for _, h := range a.Asal {
		q = append(q, fmt.Sprintf("DROP USER IF EXISTS '%s'@'%s'", nama, h))
	}
	_, err = m.sql(ctx, q...)
	return err
}

func (m mariaDB) AturIzin(ctx context.Context, nama, db, tingkat string) error {
	if err := cekNamaDB(db); err != nil {
		return err
	}
	if !slices.Contains(tingkatIzin, tingkat) {
		return galat(400, "tingkat izin harus salah satu dari: %s", strings.Join(tingkatIzin, ", "))
	}
	l, err := m.DaftarAkun(ctx)
	if err != nil {
		return err
	}
	a, err := akunKelola(l, nama)
	if err != nil {
		return err
	}
	ada, err := m.sql(ctx, "SELECT 1 FROM information_schema.schemata WHERE schema_name='"+kutipSQL.Replace(db)+"'")
	if err != nil {
		return err
	}
	if len(ada) == 0 && tingkat != "cabut" {
		return galat(404, "database %s tidak ada", db)
	}
	kini, err := m.sql(ctx, fmt.Sprintf("SELECT Host, Db FROM mysql.db WHERE User='%s'", nama))
	if err != nil {
		return err
	}
	q := []string{}
	for _, h := range a.Asal {
		simpanan := ""
		for _, x := range kini {
			if x[0] == h && strings.ReplaceAll(x[1], `\`, "") == db {
				simpanan = x[1]
			}
		}
		q = append(q, sqlBeriIzin(nama, h, db, simpanan, tingkat)...)
	}
	if len(q) == 0 {
		return nil
	}
	_, err = m.sql(ctx, q...)
	return err
}

// ---- mode demo ----

// Pengguna demo diambil dari daftar database demo. Yang dicatat di sini hanya tambahannya:
// pengguna yang belum punya database, dan tingkat izin yang bukan penuh.
type akunDemo struct {
	jaringan bool
	tingkat  map[string]string
}

var (
	muAkunDemo sync.Mutex
	akunDemoDB = map[*demo]map[string]*akunDemo{}
)

func (d dbDemo) catatanAkun() map[string]*akunDemo {
	if akunDemoDB[d.demo] == nil {
		akunDemoDB[d.demo] = map[string]*akunDemo{}
	}
	return akunDemoDB[d.demo]
}

func (d dbDemo) DaftarAkun(ctx context.Context) ([]AkunDB, error) {
	jeda(ctx, 40)
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.hidup(); err != nil {
		return nil, err
	}
	muAkunDemo.Lock()
	defer muAkunDemo.Unlock()
	catatan, letak := d.catatanAkun(), map[string]int{}
	out := []AkunDB{{Nama: "root", Asal: []string{"localhost"}, Global: []string{"SELECT", "INSERT", "UPDATE", "DELETE", "CREATE", "DROP", "GRANT", "SUPER"}, Izin: []IzinDB{}}}
	tambah := func(nama string, jaringan bool) *AkunDB {
		i, ada := letak[nama]
		if !ada {
			i, letak[nama] = len(out), len(out)
			out = append(out, AkunDB{Nama: nama, Asal: hostUntuk(jaringan), Jaringan: jaringan, Bersandi: true, Kelola: true, Global: []string{}, Izin: []IzinDB{}})
		}
		return &out[i]
	}
	for _, x := range d.db[d.server] {
		for _, o := range x.Pengguna {
			a, t := tambah(o.Nama, o.Jaringan), "penuh"
			if c := catatan[d.server+"/"+o.Nama]; c != nil && c.tingkat[x.Nama] != "" {
				t = c.tingkat[x.Nama]
			}
			a.Izin = append(a.Izin, IzinDB{DB: x.Nama, Tingkat: t})
		}
	}
	for k, c := range catatan {
		if nama, ok := strings.CutPrefix(k, d.server+"/"); ok {
			tambah(nama, c.jaringan)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Nama < out[j].Nama })
	return out, nil
}

func (d dbDemo) BuatAkun(ctx context.Context, nama, sandi string, jaringan bool) error {
	if err := errorPertama(cekPenggunaDB(nama), cekSandiDB(sandi)); err != nil {
		return err
	}
	l, err := d.DaftarAkun(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(l, func(a AkunDB) bool { return a.Nama == nama }) {
		return galat(409, "pengguna %s sudah ada, pakai nama lain", nama)
	}
	muAkunDemo.Lock()
	defer muAkunDemo.Unlock()
	d.catatanAkun()[d.server+"/"+nama] = &akunDemo{jaringan: jaringan, tingkat: map[string]string{}}
	return nil
}

// lepasDemo mencabut satu pengguna dari satu database demo, atau dari semuanya kalau db kosong.
func (d dbDemo) lepasDemo(nama, db string) {
	for i := range d.db[d.server] {
		if x := &d.db[d.server][i]; db == "" || x.Nama == db {
			x.Pengguna = slices.DeleteFunc(slices.Clone(x.Pengguna), func(o PenggunaDB) bool { return o.Nama == nama })
		}
	}
}

func (d dbDemo) HapusAkun(ctx context.Context, nama string) error {
	l, err := d.DaftarAkun(ctx)
	if err != nil {
		return err
	}
	if _, err := akunKelola(l, nama); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	muAkunDemo.Lock()
	defer muAkunDemo.Unlock()
	d.lepasDemo(nama, "")
	delete(d.catatanAkun(), d.server+"/"+nama)
	return nil
}

func (d dbDemo) AturIzin(ctx context.Context, nama, db, tingkat string) error {
	if err := cekNamaDB(db); err != nil {
		return err
	}
	if !slices.Contains(tingkatIzin, tingkat) {
		return galat(400, "tingkat izin harus salah satu dari: %s", strings.Join(tingkatIzin, ", "))
	}
	l, err := d.DaftarAkun(ctx)
	if err != nil {
		return err
	}
	a, err := akunKelola(l, nama)
	if err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	i := slices.IndexFunc(d.db[d.server], func(x DB) bool { return x.Nama == db })
	if i < 0 && tingkat != "cabut" {
		return galat(404, "database %s tidak ada", db)
	}
	muAkunDemo.Lock()
	defer muAkunDemo.Unlock()
	c := d.catatanAkun()[d.server+"/"+nama]
	if c == nil {
		c = &akunDemo{jaringan: a.Jaringan, tingkat: map[string]string{}}
		d.catatanAkun()[d.server+"/"+nama] = c
	}
	d.lepasDemo(nama, db)
	delete(c.tingkat, db)
	if tingkat != "cabut" {
		d.db[d.server][i].Pengguna = append(d.db[d.server][i].Pengguna, PenggunaDB{Nama: nama, Jaringan: a.Jaringan})
		c.tingkat[db] = tingkat
	}
	return nil
}

// ---- operasi ----

func (p *Panel) opsAkunDBM() []*Operasi {
	server := Param{Nama: "server", Jenis: "string", Ket: "Nama server MariaDB dari mariadb_daftar", Pola: polaServer, PolaKet: "pakai nama dari mariadb_daftar", Maks: 20, Bawaan: serverUtama}
	nama := Param{Nama: "nama", Jenis: "string", Ket: "Nama pengguna database dari dbm_akun", Wajib: true, Pola: polaPengguna, PolaKet: "pakai huruf kecil, angka, dan garis bawah, diawali huruf"}
	buka := func(a Arg) (pengurusAkun, int, error) {
		b, port, err := p.basis(a.S("server"))
		if err != nil {
			return nil, 0, err
		}
		u, ok := b.(pengurusAkun)
		if !ok {
			return nil, 0, galat(501, "pengguna di server database ini tidak bisa diurus dari panel")
		}
		return u, port, nil
	}
	return []*Operasi{
		{ID: "dbm_akun", Judul: "Daftar pengguna database", Metode: "GET", Jalur: "/dbm-akun", Izin: IzinBaca, Param: []Param{server},
			Ket: "Semua pengguna MariaDB di satu server: asalnya, izin di tiap database (baca, tulis, penuh, atau khusus), dan izin di semua database. " +
				"kelola bernilai false untuk akun sistem seperti root, yang tidak diubah dari panel. Bagian dari plugin AzzrDbManager.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				u, port, err := buka(a)
				if err != nil {
					return nil, err
				}
				l, err := u.DaftarAkun(ctx)
				return map[string]any{"akun": l, "port": port}, err
			}},
		{ID: "dbm_akun_buat", Judul: "Buat pengguna database", Metode: "POST", Jalur: "/dbm-akun", Izin: IzinPenuh,
			Param: []Param{nama, {Nama: "sandi", Jenis: "string", Ket: "Sandi, 8 sampai 128 karakter. Kosongkan supaya dibuatkan yang kuat", Maks: 128, Rahasia: true},
				{Nama: "jaringan", Jenis: "boolean", Ket: "true: boleh masuk dari container dan perangkat lain di rumah. false: hanya dari program di STB ini", Bawaan: false}, server},
			Ket: "Membuat pengguna MariaDB baru tanpa izin apa pun. Beri izinnya dengan dbm_akun_izin. Sandinya hanya diberikan sekali di jawaban ini.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				if err := p.bolehTulis(a.S("server")); err != nil {
					return nil, err
				}
				u, port, err := buka(a)
				if err != nil {
					return nil, err
				}
				kunci := a.S("sandi")
				if kunci == "" {
					kunci = sandiAcak(20)
				}
				return map[string]any{"pengguna": a.S("nama"), "sandi": kunci, "jaringan": a.B("jaringan"), "server": a.S("server"), "port": port}, u.BuatAkun(ctx, a.S("nama"), kunci, a.B("jaringan"))
			}},
		{ID: "dbm_akun_izin", Judul: "Atur izin pengguna database", Metode: "PUT", Jalur: "/dbm-akun/{nama}/izin", Izin: IzinPenuh,
			Param: []Param{nama, {Nama: "db", Jenis: "string", Ket: "Nama database dari database_daftar", Wajib: true, Pola: polaDB, PolaKet: "pakai nama dari database_daftar"},
				{Nama: "tingkat", Jenis: "string", Ket: "baca: hanya SELECT. tulis: SELECT, INSERT, UPDATE, DELETE. penuh: semua, termasuk mengubah tabel. cabut: tidak boleh memakai database itu lagi", Wajib: true, Pilihan: tingkatIzin}, server},
			Ket: "Mengganti izin satu pengguna di satu database. Izin lamanya di database itu dicabut dulu, jadi hasilnya tepat seperti tingkat yang diminta. Berlaku langsung, juga untuk sambungan yang sedang terbuka.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				if err := p.bolehTulis(a.S("server")); err != nil {
					return nil, err
				}
				u, _, err := buka(a)
				if err != nil {
					return nil, err
				}
				return map[string]any{"pengguna": a.S("nama"), "db": a.S("db"), "tingkat": a.S("tingkat")}, u.AturIzin(ctx, a.S("nama"), a.S("db"), a.S("tingkat"))
			}},
		{ID: "dbm_akun_hapus", Judul: "Hapus pengguna database", Metode: "DELETE", Jalur: "/dbm-akun/{nama}", Izin: IzinPenuh, Param: []Param{nama, server},
			Ket: "Menghapus satu pengguna MariaDB beserta semua izinnya. Databasenya tidak dihapus. Aplikasi yang masih memakai pengguna ini akan gagal tersambung.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				if err := p.bolehTulis(a.S("server")); err != nil {
					return nil, err
				}
				u, _, err := buka(a)
				if err != nil {
					return nil, err
				}
				return map[string]any{"pengguna": a.S("nama")}, u.HapusAkun(ctx, a.S("nama"))
			}},
	}
}
