package main

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Replikasi MariaDB: satu server menjadi server utama, dan server tambahan di STB ini atau di STB lain menyalin isinya
// terus-menerus. Penyalinannya dikerjakan MariaDB sendiri lewat catatan perubahan (binlog) dan GTID, jadi panel tidak
// menjalankan apa pun di latar.
//
// Binlog mati di server yang tidak direplikasi, karena setiap perubahan jadi ditulis dua kali. Menyalakannya perlu
// memulai ulang server.

const (
	setelanReplikasi = "/etc/mysql/mariadb.conf.d/91-azzurapanel-replikasi.cnf"
	modulReplikasi   = "replikasi-" // disambung "nyala" atau "mati", dikerjakan azzuramodul@.service
)

var polaSumber = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)

// SumberReplika adalah server utama yang diikuti sebuah replika.
type SumberReplika struct {
	Dari   string `json:"dari,omitempty"` // nama servernya kalau di STB ini juga
	Alamat string `json:"alamat"`
	Port   int    `json:"port"`
	Sandi  string `json:"-"` // MariaDB menyimpannya sendiri di folder data replika
}

// InfoSumber adalah yang perlu diketahui dari server utama sebelum disalin.
type InfoSumber struct {
	Versi string
	TLS   bool
	DB    []string
	GTID  string
}

// KeadaanReplika adalah jawaban SHOW SLAVE STATUS yang dipakai panel.
type KeadaanReplika struct {
	Tersambung bool   `json:"tersambung"`
	Jalan      bool   `json:"jalan"` // perubahan yang sampai sedang diterapkan
	Tertinggal int64  `json:"tertinggal_detik"`
	Galat      string `json:"galat,omitempty"`
	habis      bool   // semua perubahan yang sudah diterima sudah diterapkan
}

func idServer() (uint32, error) {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b[:])%2_000_000_000 + 1000, nil
}

// setelanBinlog dipakai server utama lewat berkas dan server tambahan lewat argumen. sync-binlog=1 wajib: tanpa itu,
// transaksi yang sudah dijawab berhasil bisa hilang kalau listrik mati. Awalan loose dilewati versi yang belum mengenalnya.
func setelanBinlog(id uint32) []string {
	return []string{fmt.Sprintf("server-id=%d", id), "log-bin=azzura-binlog", "binlog-format=ROW", "sync-binlog=1", "max-binlog-size=64M", "expire-logs-days=7",
		// Replika yang lama mati tidak boleh membuat penyimpanan penuh.
		"loose-max-binlog-total-size=1G", "loose-slave-connections-needed-for-purge=0"}
}

func argReplikasi(s SpekMaria) []string {
	out := []string{"--skip-log-bin"}
	switch {
	case s.Replika != nil:
		out = append(out, fmt.Sprintf("--server-id=%d", s.IDServer), "--read-only=ON", "--relay-log=azzura-relay")
	case s.Binlog:
		out = nil
		for _, x := range setelanBinlog(s.IDServer) {
			out = append(out, "--"+x)
		}
	}
	return out
}

// ---- mesin yang sebenarnya ----

func (m *mariaPodman) SQL(ctx context.Context, nama string, q ...string) (h *HasilSQL, err error) {
	b := m.Basis(nama).(mariaDB)
	for _, x := range q {
		if h, err = b.Tanya(ctx, "", batasSQL{baris: 200, sel: 4096, total: maksJawabanDBM}, x); err != nil {
			return nil, err
		}
	}
	return h, nil
}

func (m *mariaPodman) BinlogUtama(ctx context.Context, nyala bool, lapor func(string)) error {
	return mulaiModul(ctx, modulReplikasi+map[bool]string{true: "nyala", false: "mati"}[nyala], lapor)
}

// klienSumber menyiapkan program klien yang tersambung ke server utama. Sandinya lewat lingkungan, supaya tidak tampil di daftar proses.
func klienSumber(ctx context.Context, s SumberReplika, program string, arg ...string) (*exec.Cmd, *batasTulis) {
	// Sertifikat MariaDB dibuat sendiri, jadi tidak bisa diperiksa. Server lama yang tidak punya enkripsi tetap diterima.
	c, e := perintah(ctx, program, append([]string{"--protocol=tcp", "--host=" + s.Alamat, "--port=" + strconv.Itoa(s.Port), "--user=" + akunReplika,
		"--default-character-set=utf8mb4", "--disable-ssl-verify-server-cert"}, arg...)...)
	c.Env = append(c.Env, "MYSQL_PWD="+s.Sandi)
	return c, e
}

func (m *mariaPodman) Sumber(ctx context.Context, s SumberReplika) (i InfoSumber, err error) {
	ctx, batal := context.WithTimeout(ctx, 20*time.Second)
	defer batal()
	k, err := net.DialTimeout("tcp", net.JoinHostPort(s.Alamat, strconv.Itoa(s.Port)), 5*time.Second)
	if err != nil {
		return i, galat(502, "server utama %s port %d tidak menjawab. Periksa alamat dan port-nya, dan pastikan servernya menyala", s.Alamat, s.Port)
	}
	k.Close()
	c, e := klienSumber(ctx, s, "mariadb", "--batch", "--raw", "--skip-column-names", "--execute=SELECT VERSION(), @@log_bin, @@have_ssl, @@gtid_binlog_pos; SHOW DATABASES")
	b, err := c.Output()
	if err != nil {
		if strings.Contains(e.String(), "1045") {
			return i, galat(403, "server utama menolak sandi replikasinya. Salin lagi dari bagian Replikasi di server utama")
		}
		return i, galatPerintah("mariadb", err, e)
	}
	l := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	f := strings.Split(l[0], "\t")
	if len(f) != 4 {
		return i, galat(502, "jawaban server utama tidak dikenal")
	}
	if f[1] != "1" {
		return i, galat(409, "replikasi di server utama belum dibuka")
	}
	i.Versi, _, _ = strings.Cut(f[0], "-")
	i.TLS, i.GTID = f[2] == "YES", f[3]
	for _, n := range l[1:] {
		if !dbBawaan[n] || n == "test" {
			i.DB = append(i.DB, n)
		}
	}
	return i, nil
}

// salur menjalankan mariadb-dump dari server utama dan langsung memasukkannya ke server tujuan.
func (m *mariaPodman) salur(ctx context.Context, nama string, s SumberReplika, arg ...string) error {
	ctx, batal := context.WithCancel(ctx)
	defer batal()
	asal, galatAsal := klienSumber(ctx, s, "mariadb-dump", arg...)
	// Isinya dari server lain, jadi dibatasi seperti berkas cadangan di Pulihkan.
	tujuan, galatTujuan := perintah(ctx, "mariadb", append([]string{"--sandbox", "--skip-local-infile", "--batch"}, m.Basis(nama).(mariaDB).argKlien()...)...)
	r, w := io.Pipe()
	asal.Stdout, tujuan.Stdin = w, r
	selesai := make(chan error, 1)
	go func() {
		err := galatPerintah("mariadb-dump", asal.Run(), galatAsal)
		w.CloseWithError(err)
		selesai <- err
	}()
	err := galatPerintah("mariadb", tujuan.Run(), galatTujuan)
	r.CloseWithError(errors.New("penyalinan berhenti")) // supaya pengirimnya tidak menunggu selamanya
	if e := <-selesai; e != nil && (err == nil || galatTujuan.String() == "") {
		return e
	}
	return err
}

func (m *mariaPodman) Salin(ctx context.Context, nama string, s SumberReplika, lapor func(string)) error {
	i, err := m.Sumber(ctx, s)
	if err != nil {
		return err
	}
	lapor("Menyalin pengguna database")
	// Set aksara lain ditolak server 10.11 yang collation-nya bukan bawaan ("Illegal mix of collations").
	if err := m.salur(ctx, nama, s, "--system=users", "--insert-ignore", "--default-character-set=binary"); err != nil {
		return err
	}
	// Akun root server utama tidak boleh mengubah cara panel masuk ke server ini.
	if _, err := m.SQL(ctx, nama, "ALTER USER root@localhost IDENTIFIED VIA unix_socket"); err != nil {
		return err
	}
	if len(i.DB) > 0 {
		lapor(fmt.Sprintf("Menyalin %d database", len(i.DB)))
		if err := m.salur(ctx, nama, s, argSalinDB(i.DB)...); err != nil {
			return err
		}
	} else if _, err := m.SQL(ctx, nama, "SET GLOBAL gtid_slave_pos="+teksSQL(i.GTID)); err != nil {
		return err
	}
	lapor("Menyambungkan ke server utama")
	if _, err := m.SQL(ctx, nama, sqlSambungReplika(s, i.TLS), "START SLAVE"); err != nil {
		return err
	}
	for mulai := time.Now(); ; {
		h, err := m.SQL(ctx, nama, "SHOW SLAVE STATUS")
		if err != nil {
			return err
		}
		k, _ := uraiReplika(h)
		if k.Tersambung && k.Jalan {
			return nil
		}
		if k.Galat != "" && time.Since(mulai) > 10*time.Second || time.Since(mulai) > time.Minute {
			return galat(502, "replika tidak bisa mengikuti server utama: %s", k.Galat)
		}
		if tidur(ctx, time.Second); ctx.Err() != nil {
			return ctx.Err()
		}
	}
}

// argSalinDB menyalin semua database sekaligus. Potretnya diambil tanpa mengunci server utama, dan titik GTID-nya ikut tertulis
// di awal salinan. Tanda -- wajib ada: nama database datang dari server utama, dan yang diawali -- akan dibaca sebagai opsi.
func argSalinDB(db []string) []string {
	return append([]string{"--single-transaction", "--quick", "--routines", "--triggers", "--events", "--hex-blob", "--master-data=1", "--gtid", "--databases", "--"}, db...)
}

func sqlSambungReplika(s SumberReplika, tls bool) string {
	return fmt.Sprintf("CHANGE MASTER TO MASTER_HOST=%s, MASTER_PORT=%d, MASTER_USER='%s', MASTER_PASSWORD=%s, MASTER_USE_GTID=slave_pos, MASTER_CONNECT_RETRY=30, MASTER_SSL=%d, MASTER_SSL_VERIFY_SERVER_CERT=0",
		teksSQL(s.Alamat), s.Port, akunReplika, teksSQL(s.Sandi), map[bool]int{true: 1}[tls])
}

// uraiReplika membaca SHOW SLAVE STATUS. ada bernilai false kalau server itu tidak mengikuti server mana pun.
func uraiReplika(h *HasilSQL) (k KeadaanReplika, ada bool) {
	if h == nil || len(h.Baris) == 0 {
		return k, false
	}
	f := func(nama string) string {
		if i := slices.Index(h.Kolom, nama); i >= 0 && h.Baris[0][i] != nil {
			return *h.Baris[0][i]
		}
		return ""
	}
	k.Tersambung, k.Jalan = f("Slave_IO_Running") == "Yes", f("Slave_SQL_Running") == "Yes"
	k.Tertinggal, _ = strconv.ParseInt(f("Seconds_Behind_Master"), 10, 64)
	for _, x := range []string{"Last_SQL_Error", "Last_IO_Error"} {
		if k.Galat == "" {
			k.Galat = potong(f(x), 400)
		}
	}
	k.habis = f("Master_Log_File") == f("Relay_Master_Log_File") && f("Read_Master_Log_Pos") == f("Exec_Master_Log_Pos")
	return k, true
}

// ---- dijalankan azzuramodul@.service sebagai root ----

// replikasiRoot menyalakan atau mematikan binlog server MariaDB utama. Kalau servernya tidak mau menyala, setelannya dikembalikan.
func replikasiRoot(apa string) error {
	lama, err := os.ReadFile(setelanReplikasi)
	ada := err == nil
	switch {
	case apa != "nyala" && apa != "mati":
		return errors.New("perintah replikasi tidak dikenal")
	case ada == (apa == "nyala"):
		return nil
	}
	pasang := func(isi []byte) error {
		if isi == nil {
			return os.Remove(setelanReplikasi)
		}
		return os.WriteFile(setelanReplikasi, isi, 0o644)
	}
	var baru []byte
	if apa == "nyala" {
		id, err := idServer()
		if err != nil {
			return err
		}
		baru = []byte("# Dibuat AzzuraPanel saat replikasi dibuka, dan dihapus saat replikasi ditutup.\n[mysqld]\n" + strings.Join(setelanBinlog(id), "\n") + "\n")
	}
	if err := pasang(baru); err != nil {
		return err
	}
	fmt.Println("Memulai ulang MariaDB")
	if _, err := perintahRoot("systemctl", "restart", unitMaria); err != nil {
		if !ada {
			lama = nil
		}
		if e := pasang(lama); e != nil {
			return e
		}
		if _, e := perintahRoot("systemctl", "restart", unitMaria); e != nil {
			return fmt.Errorf("MariaDB tidak mau menyala, juga setelah setelannya dikembalikan. Lihat log-nya: %w", e)
		}
		return errors.New("MariaDB tidak mau menyala dengan setelan replikasi, jadi setelannya dikembalikan")
	}
	return nil
}

// ---- operasi ----

// bolehTulis menolak perubahan di replika. Panel masuk sebagai root, dan root tidak terhalang read_only.
func (p *Panel) bolehTulis(server string) error {
	if s, err := p.spekMaria(server); err == nil && s.Replika != nil {
		return galat(409, "server %s adalah replika, jadi hanya bisa dibaca. Ubah datanya di server utama", server)
	}
	return nil
}

func (p *Panel) sandiReplikaMaria(server string) string {
	return p.simpan.Lihat().ReplikasiMaria[server]
}

func (p *Panel) catatSandiReplika(server, sandi string) error {
	return p.simpan.Ubah(func(d *Data) error {
		m := maps.Clone(d.ReplikasiMaria)
		if m == nil {
			m = map[string]string{}
		}
		if m[server] = sandi; sandi == "" {
			delete(m, server)
		}
		d.ReplikasiMaria = m
		return nil
	})
}

// ubahMaria mengganti catatan satu server tambahan.
func (p *Panel) ubahMaria(s SpekMaria) error {
	return p.simpan.Ubah(func(d *Data) error {
		d.MariaDB = slices.Clone(d.MariaDB)
		for i := range d.MariaDB {
			if d.MariaDB[i].Nama == s.Nama {
				d.MariaDB[i] = s
			}
		}
		return nil
	})
}

// tanpaReplika memastikan server ini tidak sedang diikuti replika lain di STB ini.
func (p *Panel) tanpaReplika(server string) error {
	for _, s := range p.simpan.Lihat().MariaDB {
		if s.Replika != nil && s.Replika.Dari == server {
			return galat(409, "server %s masih mengikuti server ini. Jadikan server utama atau hapus dulu", s.Nama)
		}
	}
	return nil
}

func (p *Panel) binlogNyala(ctx context.Context, server string) (bool, error) {
	h, err := p.maria.SQL(ctx, server, "SELECT @@log_bin")
	if err != nil {
		return false, err
	}
	return len(h.Baris) == 1 && sel(h.Baris[0], 0) == "1", nil
}

// aturBinlog menyalakan atau mematikan binlog satu server, yang berarti memulai ulang server itu.
func (p *Panel) aturBinlog(ctx context.Context, server string, nyala bool, lapor func(string)) error {
	if server == serverUtama {
		if err := p.maria.BinlogUtama(ctx, nyala, lapor); err != nil {
			return err
		}
		return p.tungguMaria(ctx, server)
	}
	s, err := p.spekMaria(server)
	if err != nil {
		return err
	}
	baru := s
	if baru.Binlog = nyala; baru.IDServer == 0 {
		if baru.IDServer, err = idServer(); err != nil {
			return err
		}
	}
	if err := p.maria.Pindah(ctx, baru, lapor); err != nil {
		c, batal := context.WithTimeout(context.Background(), 5*time.Minute)
		defer batal()
		_ = p.maria.Pindah(c, s, func(string) {})
		return err
	}
	return p.ubahMaria(baru)
}

func (p *Panel) tungguMaria(ctx context.Context, server string) error {
	for mulai := time.Now(); ; tidur(ctx, 500*time.Millisecond) {
		_, err := p.maria.Basis(server).Versi(ctx)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil || time.Since(mulai) > time.Minute {
			return err
		}
	}
}

func (p *Panel) siapkanAkunReplika(ctx context.Context, server string) error {
	sandi := p.sandiReplikaMaria(server)
	if !polaSandiReplika.MatchString(sandi) {
		if sandi = sandiAcak(32); !polaSandiReplika.MatchString(sandi) {
			return galat(500, "sandi replikasi tidak bisa dibuat")
		}
	}
	akun := "'" + akunReplika + "'@'%'"
	if _, err := p.maria.SQL(ctx, server, "CREATE USER IF NOT EXISTS "+akun+" IDENTIFIED BY '"+sandi+"'", "ALTER USER "+akun+" IDENTIFIED BY '"+sandi+"'",
		"GRANT SELECT, SHOW DATABASES, SHOW VIEW, TRIGGER, EVENT, LOCK TABLES, RELOAD, PROCESS, BINLOG MONITOR, REPLICATION SLAVE ON *.* TO "+akun); err != nil {
		return err
	}
	return p.catatSandiReplika(server, sandi)
}

// keadaanReplika membaca keadaan satu server tambahan yang menjadi replika.
func (p *Panel) keadaanReplika(ctx context.Context, server string) (KeadaanReplika, error) {
	ctx, batal := context.WithTimeout(ctx, 5*time.Second)
	defer batal()
	h, err := p.maria.SQL(ctx, server, "SHOW SLAVE STATUS")
	if err != nil {
		return KeadaanReplika{}, err
	}
	k, _ := uraiReplika(h)
	return k, nil
}

func (p *Panel) jadikanUtamaMaria(ctx context.Context, s SpekMaria, lapor func(string)) (any, error) {
	lapor("Menerapkan perubahan yang sudah diterima")
	if _, err := p.maria.SQL(ctx, s.Nama, "STOP SLAVE IO_THREAD"); err != nil {
		return nil, err
	}
	lengkap := false
	for mulai := time.Now(); time.Since(mulai) < 2*time.Minute; {
		k, err := p.keadaanReplika(ctx, s.Nama)
		if err != nil {
			return nil, err
		}
		if lengkap = k.habis; lengkap || !k.Jalan { // penerapannya berhenti karena galat, jadi tidak akan maju lagi
			break
		}
		if tidur(ctx, 500*time.Millisecond); ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	if _, err := p.maria.SQL(ctx, s.Nama, "STOP SLAVE", "RESET SLAVE ALL", "SET GLOBAL read_only=OFF", "DROP USER IF EXISTS '"+akunReplika+"'@'%'"); err != nil {
		return nil, err
	}
	dari := s.Replika
	s.Replika = nil
	if err := p.ubahMaria(s); err != nil {
		return nil, err
	}
	// Dibuat ulang supaya setelan replikanya tidak kembali saat container dimulai lagi.
	if err := p.maria.Pindah(ctx, s, lapor); err != nil {
		return nil, err
	}
	pesan := fmt.Sprintf("Server %s sekarang server utama di port %d. Arahkan aplikasi ke port itu", s.Nama, s.Port)
	if !lengkap {
		pesan += fmt.Sprintf(". Perubahan terakhir dari %s port %d mungkin tidak sempat masuk, jadi periksa datanya", dari.Alamat, dari.Port)
	}
	return beres("%s", pesan), nil
}

func (p *Panel) opsReplikasiMaria() []*Operasi {
	namaPola := "pakai huruf kecil, angka, dan tanda hubung, diawali huruf"
	server := Param{Nama: "nama", Jenis: "string", Ket: "Nama server dari mariadb_daftar", Wajib: true, Pola: polaServer, PolaKet: namaPola, Maks: 20}
	// ada memastikan servernya tercatat.
	ada := func(nama string) (SpekMaria, error) {
		if nama == serverUtama {
			return SpekMaria{Nama: serverUtama, Port: PortDB}, nil
		}
		return p.spekMaria(nama)
	}
	return []*Operasi{
		{ID: "mariadb_replikasi", Judul: "Keadaan replikasi MariaDB", Metode: "GET", Jalur: "/mariadb/{nama}/replikasi", Izin: IzinBaca, Param: []Param{server},
			Ket: "Untuk server utama: replikasinya terbuka atau tidak, dan replika yang sedang tersambung. mulai_ulang bernilai true kalau membukanya perlu memulai ulang server. Untuk replika: masih mengikuti server utama atau tidak, berapa detik tertinggalnya, dan galat terakhirnya.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				s, err := ada(a.S("nama"))
				if err != nil {
					return nil, err
				}
				if s.Replika != nil {
					k, err := p.keadaanReplika(ctx, s.Nama)
					if err != nil {
						return nil, err
					}
					return map[string]any{"peran": replikasiReplika, "sumber": s.Replika, "port": s.Port, "tersambung": k.Tersambung, "jalan": k.Jalan, "tertinggal_detik": k.Tertinggal, "galat": k.Galat}, nil
				}
				nyala, err := p.binlogNyala(ctx, s.Nama)
				if err != nil {
					return nil, err
				}
				l := []map[string]any{}
				terbuka := p.sandiReplikaMaria(s.Nama) != ""
				if terbuka {
					h, err := p.maria.SQL(ctx, s.Nama, "SELECT HOST, STATE FROM information_schema.PROCESSLIST WHERE USER='"+akunReplika+"' AND COMMAND LIKE 'Binlog Dump%' ORDER BY ID")
					if err != nil {
						return nil, err
					}
					for _, b := range h.Baris {
						host := sel(b, 0)
						if x, _, err := net.SplitHostPort(host); err == nil {
							host = x
						}
						l = append(l, map[string]any{"alamat": host, "terkirim": strings.Contains(sel(b, 1), "has sent all")})
					}
				}
				return map[string]any{"peran": replikasiUtama, "terbuka": terbuka, "mulai_ulang": !nyala, "replika": l, "ip": p.sistem.IPRumah(), "port": s.Port}, nil
			}},
		{ID: "mariadb_replikasi_buka", Judul: "Buka replikasi MariaDB", Metode: "POST", Jalur: "/mariadb/{nama}/replikasi", Izin: IzinPenuh, Param: []Param{server},
			Ket: "Mengizinkan replika menyalin server MariaDB ini. Yang pertama kali memulai ulang servernya, jadi semua aplikasi yang memakainya terputus beberapa detik, dan berjalan sebagai tugas. Kalau sudah terbuka, langsung memberi alamat, port, dan sandi replikasi untuk diisikan di STB lain. Setelah dibuka, setiap perubahan ditulis dua kali di server ini.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				s, err := ada(a.S("nama"))
				if err != nil {
					return nil, err
				}
				if s.Replika != nil {
					return nil, galat(409, "server %s sendiri adalah replika. Jadikan server utama dulu", s.Nama)
				}
				nyala, err := p.binlogNyala(ctx, s.Nama)
				if err != nil {
					return nil, err
				}
				if nyala && p.sandiReplikaMaria(s.Nama) != "" {
					if err := p.siapkanAkunReplika(ctx, s.Nama); err != nil {
						return nil, err
					}
					return map[string]any{"pesan": "Replikasi terbuka", "ip": p.sistem.IPRumah(), "port": s.Port, "sandi": p.sandiReplikaMaria(s.Nama)}, nil
				}
				if s.Nama != serverUtama {
					if err := errorPertama(p.butuhModul("container"), p.lokasiSiap(s.Lokasi)); err != nil {
						return nil, err
					}
				}
				return p.tugas.Mulai("Membuka replikasi server "+s.Nama, 15*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) {
					if !nyala {
						if err := p.aturBinlog(ctx, s.Nama, true, lapor); err != nil {
							return nil, err
						}
						if ya, err := p.binlogNyala(ctx, s.Nama); err != nil || !ya {
							return nil, errorPertama(err, galat(502, "server %s sudah dimulai ulang, tetapi catatan perubahannya belum menyala", s.Nama))
						}
					}
					return beres("Replikasi server %s terbuka", s.Nama), p.siapkanAkunReplika(ctx, s.Nama)
				})
			}},
		{ID: "mariadb_replikasi_tutup", Judul: "Tutup replikasi MariaDB", Metode: "DELETE", Jalur: "/mariadb/{nama}/replikasi", Izin: IzinPenuh, Param: []Param{server},
			Ket: "Memutus semua replika di STB lain, menghapus akun replikasi dan catatan perubahannya, lalu memulai ulang server. Data di server utama dan di replika tidak dihapus. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				s, err := ada(a.S("nama"))
				if err != nil {
					return nil, err
				}
				if p.sandiReplikaMaria(s.Nama) == "" {
					return nil, galat(409, "replikasi server %s memang belum dibuka", s.Nama)
				}
				if err := p.tanpaReplika(s.Nama); err != nil {
					return nil, err
				}
				return p.tugas.Mulai("Menutup replikasi server "+s.Nama, 15*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) {
					lapor("Memutus replika")
					if _, err := p.maria.SQL(ctx, s.Nama, "DROP USER IF EXISTS '"+akunReplika+"'@'%'"); err != nil {
						return nil, err
					}
					_, _ = p.maria.SQL(ctx, s.Nama, "KILL USER '"+akunReplika+"'")
					tidur(ctx, time.Second)
					_, _ = p.maria.SQL(ctx, s.Nama, "RESET MASTER") // kalau gagal, sisanya hanya berkas yang tidak terpakai
					if err := p.aturBinlog(ctx, s.Nama, false, lapor); err != nil {
						return nil, err
					}
					return beres("Replikasi server %s ditutup", s.Nama), p.catatSandiReplika(s.Nama, "")
				})
			}},
		{ID: "mariadb_replika_buat", Judul: "Tambah replika MariaDB", Metode: "POST", Jalur: "/mariadb-replika", Izin: IzinKelola,
			Ket: "Menambah server MariaDB yang menyalin semua database server utamanya, lalu terus mengikuti perubahannya. Replika hanya bisa dibaca, dan bisa dijadikan server utama kalau yang asli rusak. Bukan pengganti cadangan: data yang terhapus di server utama ikut terhapus. Buka replikasinya dulu di server utama. Berjalan sebagai tugas.",
			Param: []Param{server,
				{Nama: "dari", Jenis: "string", Ket: "Nama server utama kalau ada di STB ini. Kosongkan kalau di STB lain", Pola: polaServer, PolaKet: namaPola, Maks: 20},
				{Nama: "alamat", Jenis: "string", Ket: "Alamat IP server utama di STB lain", Pola: polaSumber, PolaKet: "contoh yang benar 192.168.1.50", Maks: 253},
				{Nama: "port_utama", Jenis: "integer", Ket: "Port server utama di STB lain", Min: 1, Maks: 65535, Bawaan: PortDB},
				{Nama: "sandi", Jenis: "string", Ket: "Sandi replikasi dari server utama di STB lain", Pola: polaSandiReplika, PolaKet: "salin dari bagian Replikasi di server utama", Maks: 64, Rahasia: true},
				{Nama: "seri", Jenis: "string", Ket: "Seri MariaDB. Kosongkan supaya sama dengan server utama. Tidak boleh lebih lama", Pola: polaSeri, PolaKet: "contoh yang benar 11.8"},
				{Nama: "port", Jenis: "integer", Ket: "Port replika. Kosongkan supaya dipilihkan mulai dari 3307", Min: 1024, Maks: 65535},
				{Nama: "memori_mb", Jenis: "integer", Ket: "RAM untuk menyimpan data yang sering dibaca, dalam MB", Min: 16, Maks: 2048, Bawaan: 64},
				paramLokasi("Tempat menyimpan datanya: nama lokasi dari penyimpanan_daftar. Kosong berarti di STB")},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				if err := p.butuhModul("container"); err != nil {
					return nil, err
				}
				r := SumberReplika{Dari: a.S("dari"), Alamat: a.S("alamat"), Port: a.I("port_utama"), Sandi: a.S("sandi")}
				switch {
				case r.Dari != "":
					x, err := ada(r.Dari)
					if err != nil {
						return nil, err
					}
					r.Alamat, r.Port, r.Sandi = "127.0.0.1", x.Port, p.sandiReplikaMaria(r.Dari)
					if r.Sandi == "" {
						return nil, galat(409, "buka dulu replikasi di server %s", r.Dari)
					}
				case r.Alamat == "" || r.Sandi == "":
					return nil, galat(400, "isi server utamanya: dari untuk server di STB ini, atau alamat dan sandi untuk STB lain")
				}
				i, err := p.maria.Sumber(ctx, r) // salah alamat atau sandi langsung ketahuan, sebelum ada yang dipasang
				if err != nil {
					return nil, err
				}
				v := strings.SplitN(i.Versi, ".", 3)
				if len(v) != 3 {
					return nil, galat(502, "versi server utama tidak dikenal")
				}
				seri := v[0] + "." + v[1]
				if a.S("seri") != "" {
					if bandingVersi(a.S("seri"), seri) < 0 {
						return nil, galat(409, "server utama memakai seri %s, dan replika tidak boleh lebih lama", seri)
					}
					seri = a.S("seri")
				}
				id, err := idServer()
				if err != nil {
					return nil, err
				}
				s := SpekMaria{Nama: a.S("nama"), Seri: seri, Port: a.I("port"), MemoriMB: a.I("memori_mb"), Lokasi: a.S("lokasi"), Dibuat: time.Now(), IDServer: id, Replika: &r}
				return p.tambahMaria(ctx, s, "Menambah replika MariaDB "+s.Nama, func(ctx context.Context, lapor func(string)) error {
					return p.maria.Salin(ctx, s.Nama, r, lapor)
				})
			}},
		{ID: "mariadb_jadikan_utama", Judul: "Jadikan replika MariaDB server utama", Metode: "POST", Jalur: "/mariadb/{nama}/replikasi/utama", Izin: IzinPenuh, Param: []Param{server},
			Ket: "Melepas replika dari server utamanya, supaya bisa ditulisi dan menggantikannya. Pengguna dan sandi databasenya sama. Tidak bisa dibatalkan, dan server utama yang lama tidak boleh dipakai lagi bersamaan. Aplikasi harus diarahkan sendiri ke port server ini. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				s, err := ada(a.S("nama"))
				if err != nil {
					return nil, err
				}
				if s.Replika == nil {
					return nil, galat(409, "server %s bukan replika", s.Nama)
				}
				if err := errorPertama(p.butuhModul("container"), p.lokasiSiap(s.Lokasi)); err != nil {
					return nil, err
				}
				return p.tugas.Mulai("Menjadikan "+s.Nama+" server utama", 15*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) {
					return p.jadikanUtamaMaria(ctx, s, lapor)
				})
			}},
	}
}
