package main

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

type PenggunaDB struct {
	Nama     string `json:"nama"`
	Jaringan bool   `json:"jaringan"` // boleh masuk dari perangkat lain
}

type DB struct {
	Server   string       `json:"server"`
	Port     int          `json:"port"`
	Nama     string       `json:"nama"`
	Ukuran   int64        `json:"ukuran"`
	Tabel    int          `json:"tabel"`
	Pengguna []PenggunaDB `json:"pengguna"`
}

// Basisdata mengurus isi satu server MariaDB.
type Basisdata interface {
	Versi(ctx context.Context) (string, error)
	Daftar(ctx context.Context) ([]DB, error)
	Buat(ctx context.Context, nama, pengguna, sandi string, jaringan bool) error
	GantiSandi(ctx context.Context, pengguna, sandi string) error
	Hapus(ctx context.Context, nama string) error
	Cadangkan(ctx context.Context, nama string, w io.Writer) error
	Pulihkan(ctx context.Context, nama string, r io.Reader) error
	Akun(ctx context.Context, nama, baru string) ([]string, error)      // perintah untuk membuat lagi pengguna database ini bagi database baru, dengan sandi yang sama
	BuatDari(ctx context.Context, nama string, perintah []string) error // database kosong dengan pengguna hasil Akun
}

var (
	polaDB       = regexp.MustCompile(`^[a-z][a-z0-9_]{0,47}$`)
	polaPengguna = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	// Tanda petik dan garis miring terbalik sengaja tidak diterima, jadi sandi tidak bisa keluar dari teks SQL.
	polaSandiDB = regexp.MustCompile(`^[A-Za-z0-9!@#$%^&*()_+=.,:;?/~-]{8,128}$`)
	dbBawaan    = map[string]bool{"mysql": true, "information_schema": true, "performance_schema": true, "sys": true, "test": true}
	orangBawaan = map[string]bool{akunReplika: true, "root": true, "mysql": true, "mariadb": true, "public": true, "healthcheck": true}
)

func cekNamaDB(nama string) error {
	if !polaDB.MatchString(nama) || dbBawaan[nama] {
		return galat(400, "nama database %q tidak sah: pakai huruf kecil, angka, dan garis bawah, diawali huruf", nama)
	}
	return nil
}

func cekPenggunaDB(nama string) error {
	if !polaPengguna.MatchString(nama) || orangBawaan[nama] {
		return galat(400, "nama pengguna %q tidak sah: pakai huruf kecil, angka, dan garis bawah, diawali huruf", nama)
	}
	return nil
}

func cekSandiDB(s string) error {
	if !polaSandiDB.MatchString(s) {
		return galat(400, "sandi database harus 8 sampai 128 karakter, tanpa spasi, tanda petik, atau garis miring terbalik")
	}
	return nil
}

// mariaDB adalah satu server MariaDB, dihubungi lewat soketnya di STB.
type mariaDB struct{ soket string }

const soketUtama = "/run/mysqld/mysqld.sock"

func (m mariaDB) argKlien() []string {
	// Lewat soket di STB sendiri tidak perlu enkripsi, dan server sebelum 11.4 menolak klien baru yang menuntutnya.
	return []string{"--protocol=socket", "--socket=" + m.soket, "--user=root", "--default-character-set=utf8mb4", "--skip-ssl"}
}

// klienPenerima menyiapkan klien MariaDB untuk SQL yang datang dari luar: berkas cadangan atau salinan dari server lain.
// --sandbox mencegah isinya menjalankan perintah sistem, dan --skip-local-infile mencegahnya membaca berkas di STB dengan
// LOAD DATA LOCAL. Perintah \e untuk membuka penyunting lolos dari keduanya, jadi penyuntingnya diganti yang tidak berbuat apa-apa.
func (m mariaDB) klienPenerima(ctx context.Context, arg ...string) (*exec.Cmd, *batasTulis) {
	c, e := perintah(ctx, "mariadb", slices.Concat([]string{"--sandbox", "--skip-local-infile", "--batch"}, m.argKlien(), arg)...)
	c.Env = append(c.Env, "EDITOR=/bin/true", "VISUAL=/bin/true")
	return c, e
}

// sql menjalankan perintah satu per satu dan memberi hasil yang terakhir.
func (m mariaDB) sql(ctx context.Context, perintah ...string) ([][]string, error) {
	k, err := sambungDB(ctx, m.soket)
	if err != nil {
		if op := (*net.OpError)(nil); errors.As(err, &op) && op.Op == "dial" {
			return nil, galat(503, "MariaDB belum jalan. Nyalakan dulu di halaman Database, bagian Server")
		}
		return nil, galat(502, "%v", err)
	}
	defer k.tutup()
	var b [][]string
	for _, q := range perintah {
		if b, err = k.tanya(q); err != nil {
			return nil, galat(502, "%v", err)
		}
	}
	return b, nil
}

func (m mariaDB) Versi(ctx context.Context) (string, error) {
	b, err := m.sql(ctx, "SELECT VERSION()")
	if err != nil || len(b) == 0 {
		return "", err
	}
	v, _, _ := strings.Cut(b[0][0], "-")
	return v, nil
}

func (m mariaDB) Daftar(ctx context.Context) ([]DB, error) {
	k, err := m.sql(ctx, "SHOW DATABASES")
	if err != nil {
		return nil, err
	}
	// Ukuran ditanyakan per database. Kalau digabung, MariaDB ikut membuka semua tabel sistem dan 100 kali lebih lama.
	b, tanya := [][]string{}, []string{}
	for _, x := range k {
		if !dbBawaan[x[0]] || x[0] == "test" {
			tanya = append(tanya, x[0])
		}
	}
	for _, n := range tanya {
		x, err := m.sql(ctx, "SELECT COALESCE(SUM(data_length+index_length),0), COUNT(*) FROM information_schema.tables WHERE table_schema='"+kutipSQL.Replace(n)+"'")
		if err != nil {
			return nil, err
		}
		b = append(b, append([]string{n}, x[0]...))
	}
	orang, err := m.sql(ctx, "SELECT Db, User, Host FROM mysql.db WHERE User<>'' ORDER BY User, Host")
	if err != nil {
		return nil, err
	}
	return susunDB(b, orang), nil
}

var kutipSQL = strings.NewReplacer(`\`, `\\`, `'`, `''`)

func susunDB(b, orang [][]string) []DB {
	out := []DB{}
	for _, x := range b {
		if len(x) < 3 {
			continue
		}
		d := DB{Nama: x[0], Pengguna: []PenggunaDB{}}
		d.Ukuran, _ = strconv.ParseInt(x[1], 10, 64)
		d.Tabel, _ = strconv.Atoi(x[2])
		for _, o := range orang {
			if len(o) != 3 || strings.ReplaceAll(o[0], `\`, "") != d.Nama { // di tabel izin, garis bawah ditulis \_
				continue
			}
			// Pengguna khusus STB punya dua akun, untuk soket dan untuk 127.0.0.1, tetapi bagi pemiliknya itu satu orang.
			if q := (PenggunaDB{Nama: o[1], Jaringan: !hostLokal(o[2])}); !slices.Contains(d.Pengguna, q) {
				d.Pengguna = append(d.Pengguna, q)
			}
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Nama < out[j].Nama })
	return out
}

// hostSTB: MariaDB membedakan sambungan lewat soket (localhost) dan lewat 127.0.0.1, jadi aplikasi di STB butuh keduanya.
var hostSTB = []string{"localhost", "127.0.0.1"}

func hostLokal(h string) bool { return slices.Contains(hostSTB, h) }

func hostUntuk(jaringan bool) []string {
	if jaringan {
		return []string{"%"}
	}
	return hostSTB
}

// polaGrant: di GRANT, garis bawah berarti "huruf apa saja", jadi harus diberi tanda supaya izin tidak bocor ke database lain.
func polaGrant(nama string) string { return strings.ReplaceAll(nama, "_", `\_`) }

const sqlDatabase = "CREATE DATABASE `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"

func sqlIzin(nama, pengguna, host string) string {
	return fmt.Sprintf("GRANT ALL PRIVILEGES ON `%s`.* TO '%s'@'%s'", polaGrant(nama), pengguna, host)
}

func sqlBuat(nama, pengguna, sandi string, jaringan bool) []string {
	q := []string{fmt.Sprintf(sqlDatabase, nama)}
	for _, h := range hostUntuk(jaringan) {
		q = append(q, fmt.Sprintf("CREATE USER '%s'@'%s' IDENTIFIED BY '%s'", pengguna, h, sandi), sqlIzin(nama, pengguna, h))
	}
	return q
}

func (m mariaDB) Buat(ctx context.Context, nama, pengguna, sandi string, jaringan bool) error {
	if err := errorPertama(cekNamaDB(nama), cekPenggunaDB(pengguna), cekSandiDB(sandi)); err != nil {
		return err
	}
	l, err := m.Daftar(ctx)
	if err != nil {
		return err
	}
	for _, d := range l {
		if d.Nama == nama {
			return galat(409, "database %s sudah ada", nama)
		}
	}
	ada, err := m.sql(ctx, fmt.Sprintf("SELECT Host FROM mysql.global_priv WHERE User='%s'", pengguna))
	if err != nil {
		return err
	}
	if len(ada) > 0 {
		return galat(409, "pengguna %s sudah ada, pakai nama lain", pengguna)
	}
	if _, err := m.sql(ctx, sqlBuat(nama, pengguna, sandi, jaringan)...); err != nil {
		// Keduanya baru saja dibuat di sini, jadi aman dibersihkan supaya bisa dicoba lagi.
		_, _ = m.sql(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS `%s`", nama), fmt.Sprintf("DROP USER IF EXISTS '%[1]s'@'localhost', '%[1]s'@'127.0.0.1', '%[1]s'@'%%'", pengguna))
		return err
	}
	return nil
}

func (m mariaDB) GantiSandi(ctx context.Context, pengguna, sandi string) error {
	if err := errorPertama(cekPenggunaDB(pengguna), cekSandiDB(sandi)); err != nil {
		return err
	}
	b, err := m.sql(ctx, fmt.Sprintf("SELECT Host FROM mysql.global_priv WHERE User='%s'", pengguna))
	if err != nil {
		return err
	}
	if len(b) == 0 {
		return galat(404, "pengguna database %s tidak ada", pengguna)
	}
	q := []string{}
	for _, x := range b {
		if hostLokal(x[0]) || x[0] == "%" {
			q = append(q, fmt.Sprintf("ALTER USER '%s'@'%s' IDENTIFIED BY '%s'", pengguna, x[0], sandi))
		}
	}
	if len(q) == 0 {
		return galat(409, "pengguna %s tidak dibuat lewat panel", pengguna)
	}
	_, err = m.sql(ctx, q...)
	return err
}

func (m mariaDB) Hapus(ctx context.Context, nama string) error {
	if err := cekNamaDB(nama); err != nil {
		return err
	}
	l, err := m.Daftar(ctx)
	if err != nil {
		return err
	}
	pakai, ada := map[string]int{}, false
	for _, d := range l {
		ada = ada || d.Nama == nama
		for _, o := range d.Pengguna {
			pakai[o.Nama]++
		}
	}
	if !ada {
		return galat(404, "database %s tidak ada", nama)
	}
	akun, err := m.akun(ctx, nama)
	if err != nil {
		return err
	}
	q := []string{fmt.Sprintf("DROP DATABASE `%s`", nama)}
	for _, x := range akun {
		// Izin untuk database yang sudah dihapus tidak hilang sendiri di MariaDB, jadi dicabut di sini.
		q = append(q, fmt.Sprintf("REVOKE ALL PRIVILEGES ON `%s`.* FROM '%s'@'%s'", polaGrant(nama), x[0], x[1]))
		if pakai[x[0]] == 1 && !orangBawaan[x[0]] {
			q = append(q, fmt.Sprintf("DROP USER IF EXISTS '%s'@'%s'", x[0], x[1]))
		}
	}
	_, err = m.sql(ctx, q...)
	return err
}

// akun memberi nama dan asal pengguna yang boleh memakai satu database, hanya yang bentuknya dibuat panel.
func (m mariaDB) akun(ctx context.Context, nama string) ([][]string, error) {
	b, err := m.sql(ctx, "SELECT User, Host, Db FROM mysql.db WHERE User<>'' ORDER BY User, Host")
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(b, func(x []string) bool {
		return strings.ReplaceAll(x[2], `\`, "") != nama || !polaPengguna.MatchString(x[0]) || x[1] != "%" && !hostLokal(x[1])
	}), nil
}

func (m mariaDB) Akun(ctx context.Context, nama, baru string) ([]string, error) {
	l, err := m.akun(ctx, nama)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, x := range l {
		b, err := m.sql(ctx, fmt.Sprintf("SHOW CREATE USER '%s'@'%s'", x[0], x[1]))
		if err != nil {
			return nil, err
		}
		if len(b) > 0 && strings.HasPrefix(b[0][0], "CREATE USER ") {
			out = append(out, "CREATE USER IF NOT EXISTS "+strings.TrimPrefix(b[0][0], "CREATE USER "), sqlIzin(baru, x[0], x[1]))
		}
	}
	return out, nil
}

func (m mariaDB) BuatDari(ctx context.Context, nama string, perintah []string) error {
	if err := cekNamaDB(nama); err != nil {
		return err
	}
	_, err := m.sql(ctx, append([]string{fmt.Sprintf(sqlDatabase, nama)}, perintah...)...)
	return err
}

func (m mariaDB) Cadangkan(ctx context.Context, nama string, w io.Writer) error {
	if err := cekNamaDB(nama); err != nil {
		return err
	}
	arg := append([]string{"--single-transaction", "--quick", "--routines", "--triggers", "--events", "--hex-blob"}, m.argKlien()...)
	c, e := perintah(ctx, "mariadb-dump", append(arg, nama)...)
	c.Stdout = w
	return galatPerintah("mariadb-dump", c.Run(), e)
}

func (m mariaDB) Pulihkan(ctx context.Context, nama string, r io.Reader) error {
	if err := cekNamaDB(nama); err != nil {
		return err
	}
	c, e := m.klienPenerima(ctx, nama)
	c.Stdin = r
	return galatPerintah("mariadb", c.Run(), e)
}

func errorPertama(l ...error) error {
	for _, e := range l {
		if e != nil {
			return e
		}
	}
	return nil
}

// ---- berkas cadangan ----

type Cadangan struct {
	Berkas string    `json:"berkas"`
	Server string    `json:"server"`
	DB     string    `json:"db"`
	Jenis  string    `json:"jenis"` // otomatis, manual, sebelum-hapus, sebelum-pulih, sebelum-perbarui, unggahan
	Ukuran int64     `json:"ukuran"`
	Waktu  time.Time `json:"waktu"`
}

// Cadangan dari server tambahan diawali nama servernya: lama@toko_manual_20261223-101500.sql.gz
var polaCadangan = regexp.MustCompile(`^(?:([a-z][a-z0-9-]{0,19})@)?([a-z][a-z0-9_]{0,47})_(otomatis|manual|sebelum-hapus|sebelum-pulih|sebelum-perbarui|unggahan)_(\d{8}-\d{6})(?:-\d{1,3})?\.sql\.gz$`)

func (p *Panel) folderCadangan() string { return filepath.Join(p.folder, "cadangan") }

func (p *Panel) daftarCadangan() ([]Cadangan, error) {
	out := []Cadangan{}
	l, err := os.ReadDir(p.folderCadangan())
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, f := range l {
		m := polaCadangan.FindStringSubmatch(f.Name())
		st, err := f.Info()
		if m == nil || err != nil || !st.Mode().IsRegular() {
			continue
		}
		w, err := time.ParseInLocation("20060102-150405", m[4], time.Local)
		if err != nil {
			w = st.ModTime()
		}
		if m[1] == "" {
			m[1] = serverUtama
		}
		out = append(out, Cadangan{Berkas: f.Name(), Server: m[1], DB: m[2], Jenis: m[3], Ukuran: st.Size(), Waktu: w})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Waktu.Equal(out[j].Waktu) {
			return out[i].Waktu.After(out[j].Waktu)
		}
		return out[i].Berkas > out[j].Berkas
	})
	return out, nil
}

// berkasCadangan hanya menerima nama yang dibuat panel, jadi tidak bisa dipakai membaca berkas lain di STB.
func (p *Panel) berkasCadangan(nama string) (string, error) {
	if !polaCadangan.MatchString(nama) {
		return "", galat(400, "nama berkas cadangan tidak sah")
	}
	s := filepath.Join(p.folderCadangan(), nama)
	st, err := os.Lstat(s)
	if err != nil || !st.Mode().IsRegular() {
		return "", galat(404, "berkas cadangan %s tidak ada", nama)
	}
	return s, nil
}

// buatCadangan menulis ke berkas sementara dulu, jadi cadangan yang terputus tidak pernah tampak seperti cadangan utuh.
func (p *Panel) buatCadangan(server, db, jenis string, isi func(io.Writer) error) (*Cadangan, error) {
	p.kunciCadangan.Lock()
	defer p.kunciCadangan.Unlock()
	d := p.folderCadangan()
	if err := os.MkdirAll(d, 0o700); err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(d, ".sedang-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	z, _ := gzip.NewWriterLevel(f, gzip.BestSpeed)
	err = isi(z)
	for _, tutup := range []func() error{z.Close, f.Sync, f.Close} {
		if e := tutup(); err == nil {
			err = e
		}
	}
	if err != nil {
		return nil, err
	}
	kini := time.Now()
	dasar := fmt.Sprintf("%s_%s_%s", db, jenis, kini.Format("20060102-150405"))
	if server != serverUtama {
		dasar = server + "@" + dasar
	}
	nama := dasar + ".sql.gz"
	for i := 1; ; i++ {
		if _, err := os.Lstat(filepath.Join(d, nama)); errors.Is(err, os.ErrNotExist) {
			break
		}
		if i > 99 {
			return nil, galat(409, "terlalu banyak cadangan di detik yang sama")
		}
		nama = fmt.Sprintf("%s-%d.sql.gz", dasar, i)
	}
	if err := os.Rename(f.Name(), filepath.Join(d, nama)); err != nil {
		return nil, err
	}
	st, err := os.Stat(filepath.Join(d, nama))
	if err != nil {
		return nil, err
	}
	return &Cadangan{Berkas: nama, Server: server, DB: db, Jenis: jenis, Ukuran: st.Size(), Waktu: kini}, nil
}

func (p *Panel) cadangkanDB(ctx context.Context, server, db, jenis string) (*Cadangan, error) {
	b, _, err := p.basis(server)
	if err != nil {
		return nil, err
	}
	return p.buatCadangan(server, db, jenis, func(w io.Writer) error { return b.Cadangkan(ctx, db, w) })
}

func (p *Panel) pulihkanDB(ctx context.Context, berkas, server, db string, lapor func(string)) error {
	s, err := p.berkasCadangan(berkas)
	if err != nil {
		return err
	}
	if err := p.bolehTulis(server); err != nil {
		return err
	}
	b, err := p.adaDB(ctx, server, db)
	if err != nil {
		return err
	}
	// Isi berkas diperiksa sampai habis sebelum database disentuh, jadi berkas rusak ketahuan lebih dulu.
	lapor("Memeriksa " + berkas)
	if err := bacaCadangan(s, func(r *saringSQL) error {
		if _, err := io.Copy(io.Discard, r); err != nil {
			return galat(400, "berkas cadangan rusak: %v", err)
		}
		return r.cekSatu()
	}); err != nil {
		return err
	}
	lapor("Mencadangkan isi " + db + " yang sekarang")
	aman, err := p.cadangkanDB(ctx, server, db, "sebelum-pulih")
	if err != nil {
		return err
	}
	lapor("Tersimpan sebagai " + aman.Berkas)
	lapor("Memulihkan " + berkas + " ke " + db)
	return bacaCadangan(s, func(r *saringSQL) error { return b.Pulihkan(ctx, db, r) })
}

func bacaCadangan(path string, f func(*saringSQL) error) error {
	b, err := os.Open(path)
	if err != nil {
		return err
	}
	defer b.Close()
	z, err := gzip.NewReader(b)
	if err != nil {
		return galat(400, "berkas cadangan rusak: %v", err)
	}
	defer z.Close()
	return f(buatSaring(z))
}

// replikaSini benar untuk replika dari server di STB ini. Isinya sama persis, jadi tidak perlu dicadangkan dua kali.
func (p *Panel) replikaSini(server string) bool {
	s, err := p.spekMaria(server)
	return err == nil && s.Replika != nil && s.Replika.Dari != ""
}

// cadanganOtomatis berjalan sekali sehari di jam yang dipilih, lalu membuang cadangan otomatis yang sudah lama.
func (p *Panel) cadanganOtomatis(ctx context.Context, kini time.Time) {
	st := p.simpan.Lihat().Setelan
	hari := kini.Format("2006-01-02")
	// Sebelum jam STB tersinkron, tanggalnya bisa jauh di masa lalu. Jangan mencadangkan dengan tanggal yang salah.
	if !st.CadanganAktif || st.CadanganTerakhir == hari || kini.Hour() < st.CadanganJam || kini.Year() < 2026 {
		return
	}
	if err := p.simpan.Ubah(func(d *Data) error { d.Setelan.CadanganTerakhir = hari; return nil }); err != nil {
		return
	}
	l, _, err := p.semuaDB(ctx)
	if err != nil || len(l) == 0 {
		return
	}
	l = slices.DeleteFunc(l, func(x DB) bool { return p.replikaSini(x.Server) })
	var gagal, berkas []string
	for _, x := range l {
		c, err := p.cadangkanDB(ctx, x.Server, x.Nama, "otomatis")
		if err != nil {
			gagal = append(gagal, x.Nama+": "+err.Error())
			continue
		}
		berkas = append(berkas, c.Berkas)
	}
	c := Catatan{Pelaku: "jadwal", Lewat: "otomatis", Aksi: "Cadangan harian", Isian: fmt.Sprintf("%d database", len(l)), Hasil: "berhasil"}
	if len(gagal) > 0 {
		c.Hasil, c.Alasan = "gagal", potong(strings.Join(gagal, "; "), 300)
	}
	p.riwayat.Tambah(c)
	if len(gagal) == 0 {
		p.buangCadanganLama(st.CadanganSimpan)
	}
	if len(berkas) > 0 {
		p.picu(ctx, "cadangan", map[string]any{"berkas": berkas})
	}
}

func (p *Panel) buangCadanganLama(simpan int) {
	if simpan < 1 {
		return
	}
	l, err := p.daftarCadangan()
	if err != nil {
		return
	}
	jumlah := map[string]int{}
	for _, c := range l { // sudah urut dari yang terbaru
		if c.Jenis != "otomatis" {
			continue
		}
		if k := c.Server + "@" + c.DB; jumlah[k] < simpan {
			jumlah[k]++
		} else {
			_ = os.Remove(filepath.Join(p.folderCadangan(), c.Berkas))
		}
	}
}
