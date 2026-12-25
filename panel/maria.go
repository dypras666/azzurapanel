package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Server MariaDB utama dipasang dari Debian dan berjalan sebagai mariadb.service. Versi lain berjalan berdampingan
// dari image resmi MariaDB lewat Podman, masing-masing dengan port, data, dan soketnya sendiri.
const (
	serverUtama = "utama"
	unitMaria   = "mariadb.service"
	awalanMaria = "azzura-mariadb-" // container dengan awalan ini tidak muncul di halaman Container
	folderMaria = "/srv/mariadb"
	imageMaria  = "docker.io/library/mariadb:"
)

var (
	polaServer = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)
	polaSeri   = regexp.MustCompile(`^\d{2}\.\d{1,2}$`)
)

// seriDari mengambil seri dari versi lengkapnya, misalnya 11.8 dari 11.8.3. Kosong kalau bentuknya lain.
func seriDari(versi string) string {
	v := strings.SplitN(versi, ".", 3)
	if len(v) != 3 || !polaSeri.MatchString(v[0]+"."+v[1]) {
		return ""
	}
	return v[0] + "." + v[1]
}

// SpekMaria adalah setelan satu server MariaDB tambahan.
type SpekMaria struct {
	Nama     string    `json:"nama"`
	Seri     string    `json:"seri"` // misalnya 11.4
	Port     int       `json:"port"`
	MemoriMB int       `json:"memori_mb"`        // cache data di RAM
	Lokasi   string    `json:"lokasi,omitempty"` // lokasi penyimpanan datanya, kosong berarti di STB
	Dibuat   time.Time `json:"dibuat"`

	IDServer uint32         `json:"id_server,omitempty"` // nomor di replikasi, harus berbeda di tiap server
	Binlog   bool           `json:"binlog,omitempty"`    // mencatat perubahan, supaya bisa diikuti replika
	Replika  *SumberReplika `json:"replika,omitempty"`   // server ini mengikuti server lain
}

type KeadaanMaria struct {
	Keadaan string  `json:"keadaan"` // jalan, berhenti, gagal
	Memori  uint64  `json:"memori"`
	CPU     float64 `json:"cpu_persen"`
}

// ServerMaria adalah satu server MariaDB beserta keadaannya sekarang.
type ServerMaria struct {
	SpekMaria
	KeadaanMaria
	Utama bool   `json:"utama"`
	Versi string `json:"versi"` // versi lengkap, kosong kalau sedang mati
}

// SeriMaria adalah satu seri MariaDB yang masih diberi pembaruan keamanan.
type SeriMaria struct {
	Seri  string `json:"seri"`
	LTS   bool   `json:"lts"`
	Habis string `json:"habis,omitempty"` // tanggal terakhir diberi pembaruan
}

// PengurusMaria mengurus server MariaDB. Isi tiap server diurus Basisdata.
type PengurusMaria interface {
	Basis(nama string) Basisdata
	Seri(ctx context.Context) []SeriMaria
	Keadaan(ctx context.Context, adaTambahan bool) (map[string]KeadaanMaria, error)
	Pasang(ctx context.Context, s SpekMaria, lapor func(string)) error // membuat server, atau mengganti versinya dengan data yang sama
	Pindah(ctx context.Context, s SpekMaria, lapor func(string)) error // sama dengan Pasang, dengan image yang sudah ada
	Aksi(ctx context.Context, nama, aksi string) error
	Log(ctx context.Context, nama string, baris int) (string, error)
	Lepas(ctx context.Context, nama string) error                          // beserta datanya
	SQL(ctx context.Context, nama string, q ...string) (*HasilSQL, error)  // sebagai root, memberi hasil yang terakhir
	BinlogUtama(ctx context.Context, nyala bool, lapor func(string)) error // memulai ulang server utama
	Sumber(ctx context.Context, s SumberReplika) (InfoSumber, error)
	Salin(ctx context.Context, nama string, s SumberReplika, lapor func(string)) error // mengisi server baru lalu membuatnya mengikuti s
}

type mariaPodman struct {
	*podman
	kunciSeri sync.Mutex
	t         time.Time
	seri      []SeriMaria
}

func (m *mariaPodman) Basis(nama string) Basisdata {
	if nama == serverUtama {
		return mariaDB{soketUtama}
	}
	return mariaDB{filepath.Join(m.akar, folderMaria, nama, "soket", "mysqld.sock")}
}

var alamatRilisMaria = "https://downloads.mariadb.org/rest-api/mariadb/" // diganti saat uji

// Dipakai kalau daftar resminya tidak bisa diambil.
var seriCadangan = []SeriMaria{{"12.3", true, "2029-06-12"}, {"11.8", true, "2028-06-04"}, {"11.4", true, "2029-05-29"}, {"10.11", true, "2028-02-16"}}

func uraiSeri(r io.Reader, kini time.Time) ([]SeriMaria, error) {
	var x struct {
		Rilis []struct {
			ID      string  `json:"release_id"`
			Status  string  `json:"release_status"`
			Dukung  string  `json:"release_support_type"`
			Selesai *string `json:"release_eol_date"`
		} `json:"major_releases"`
	}
	if err := json.NewDecoder(io.LimitReader(r, 4<<20)).Decode(&x); err != nil {
		return nil, err
	}
	out := []SeriMaria{}
	for _, y := range x.Rilis {
		s := SeriMaria{Seri: y.ID, LTS: strings.HasPrefix(y.Dukung, "Long")}
		if y.Selesai != nil {
			s.Habis = *y.Selesai
		}
		if polaSeri.MatchString(s.Seri) && y.Status == "Stable" && (s.Habis == "" || s.Habis > kini.Format("2006-01-02")) {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return bandingVersi(out[i].Seri, out[j].Seri) > 0 })
	return out, nil
}

// Seri memberi versi yang bisa dipasang, terbaru di depan. Disimpan enam jam.
func (m *mariaPodman) Seri(ctx context.Context) []SeriMaria {
	m.kunciSeri.Lock()
	defer m.kunciSeri.Unlock()
	if len(m.seri) > 0 && time.Since(m.t) < 6*time.Hour {
		return m.seri
	}
	ctx, batal := context.WithTimeout(ctx, 15*time.Second)
	defer batal()
	if r, err := ambilHTTP(ctx, alamatRilisMaria, ""); err == nil {
		defer r.Body.Close()
		if l, err := uraiSeri(r.Body, time.Now()); err == nil && len(l) > 0 {
			m.seri, m.t = l, time.Now()
			return l
		}
	}
	return seriCadangan
}

func (m *mariaPodman) Keadaan(ctx context.Context, adaTambahan bool) (map[string]KeadaanMaria, error) {
	utama := KeadaanMaria{Keadaan: "berhenti"}
	if mem, cpu, ada := m.ukur("system.slice/" + unitMaria); ada {
		utama = KeadaanMaria{"jalan", mem, cpu}
	}
	out := map[string]KeadaanMaria{serverUtama: utama}
	if !adaTambahan {
		return out, nil
	}
	l, err := m.semua(ctx)
	for _, c := range l {
		if n, ya := strings.CutPrefix(c.Nama, awalanMaria); ya {
			if c.Keadaan == "dibuat" {
				c.Keadaan = "berhenti"
			}
			out[n] = KeadaanMaria{c.Keadaan, c.Memori, c.CPU}
		}
	}
	return out, err
}

// argMaria membuat MariaDB hemat RAM. Server tambahan biasanya dipakai satu atau dua aplikasi saja.
func argMaria(s SpekMaria) []string {
	return append([]string{fmt.Sprintf("--port=%d", s.Port), fmt.Sprintf("--innodb-buffer-pool-size=%dM", s.MemoriMB), "--bind-address=0.0.0.0",
		"--skip-name-resolve", "--performance-schema=OFF", "--max-connections=40", "--table-open-cache=200", "--max-allowed-packet=64M",
		"--aria-pagecache-buffer-size=8M", "--key-buffer-size=4M", "--innodb-log-file-size=32M", "--character-set-server=utf8mb4", "--collation-server=utf8mb4_unicode_ci"}, argReplikasi(s)...)
}

func (m *mariaPodman) Pasang(ctx context.Context, s SpekMaria, lapor func(string)) error {
	if err := m.TarikImage(ctx, imageMaria+s.Seri, lapor); err != nil {
		return err
	}
	return m.Pindah(ctx, s, lapor)
}

func (m *mariaPodman) Pindah(ctx context.Context, s SpekMaria, lapor func(string)) error {
	data := jalurMaria(s.Nama, s.Lokasi)
	if _, err := os.Stat(filepath.Join(m.akar, data)); s.Lokasi != "" && err != nil {
		return galat(409, "data server %s tidak ada di lokasi %s. Pastikan disk atau folder NAS-nya yang benar", s.Nama, s.Lokasi)
	}
	// Folder induknya hanya bisa dibuka root, karena pengguna di dalam container bisa bernomor sama dengan pengguna lain di STB.
	if err := os.MkdirAll(filepath.Join(m.akar, folderMaria), 0o700); err != nil {
		return err
	}
	d := filepath.Join(m.akar, folderMaria, s.Nama)
	_, err := os.Stat(d)
	baru := errors.Is(err, os.ErrNotExist)
	folder := []string{"soket", "awal"}
	if s.Lokasi == "" {
		folder = append(folder, "data")
	}
	for _, x := range folder {
		if err := os.MkdirAll(filepath.Join(d, x), 0o755); err != nil {
			return err
		}
	}
	// Root hanya bisa masuk lewat soket dari STB, tanpa sandi, sama seperti server utama.
	if err := os.WriteFile(filepath.Join(d, "awal", "root.sql"), []byte("ALTER USER root@localhost IDENTIFIED VIA unix_socket;\n"), 0o644); err != nil {
		return err
	}
	if err := m.buang(ctx, s.Nama); err != nil {
		return err
	}
	ikat := func(asal, tujuan string, opsi ...string) map[string]any {
		return map[string]any{"type": "bind", "source": asal, "destination": tujuan, "options": append([]string{"rbind"}, opsi...)}
	}
	isi := map[string]any{
		"name": awalanMaria + s.Nama, "image": imageMaria + s.Seri, "command": argMaria(s),
		"env":    map[string]string{"MARIADB_RANDOM_ROOT_PASSWORD": "1", "MARIADB_ROOT_HOST": "localhost", "MARIADB_INITDB_SKIP_TZINFO": "1", "MARIADB_AUTO_UPGRADE": "1"},
		"mounts": []map[string]any{ikat(data, "/var/lib/mysql"), ikat(folderMaria+"/"+s.Nama+"/soket", "/run/mysqld"), ikat(folderMaria+"/"+s.Nama+"/awal", "/docker-entrypoint-initdb.d", "ro")},
		"netns":  map[string]any{"nsmode": "host"}, "no_new_privileges": true, "labels": labelWadah("mariadb", s.Lokasi),
		"resource_limits": map[string]any{"memory": map[string]any{"limit": int64(s.MemoriMB*5/4+200) << 20}},
	}
	lapor("Membuat server " + s.Nama)
	if err := m.json(ctx, "POST", "/containers/create", nil, isi, nil); err != nil {
		return err
	}
	if err := m.podman.Aksi(ctx, awalanMaria+s.Nama, "mulai"); err != nil {
		return err
	}
	if baru {
		lapor("Menyiapkan data untuk pertama kali, sekitar satu menit")
	} else {
		lapor("Menunggu server siap")
	}
	if err := m.tungguSiap(ctx, s.Nama); err != nil {
		if baru { // belum ada isinya, jadi dibersihkan supaya bisa dicoba lagi
			c, batal := context.WithTimeout(context.Background(), time.Minute)
			defer batal()
			_ = m.Lepas(c, s.Nama)
		}
		return err
	}
	return m.otomatis(ctx, s.Nama, true)
}

// tungguSiap menunggu sampai server benar-benar melayani. Selama menyiapkan data, MariaDB menyala sebentar tanpa jaringan.
func (m *mariaPodman) tungguSiap(ctx context.Context, nama string) error {
	for i, mulai := 1, time.Now(); ; i++ {
		b, err := m.Basis(nama).(mariaDB).sql(ctx, "SELECT @@skip_networking")
		if err == nil && len(b) == 1 && b[0][0] == "0" {
			return nil
		}
		if i%4 == 0 {
			k, err := m.Keadaan(ctx, true)
			if err != nil {
				return err
			}
			if k[nama].Keadaan != "jalan" {
				log, _ := m.Log(ctx, nama, 12)
				return galat(502, "server %s berhenti sebelum siap. Log terakhir:\n%s", nama, strings.TrimSpace(log))
			}
		}
		if time.Since(mulai) > 10*time.Minute {
			return galat(504, "server %s belum siap setelah 10 menit", nama)
		}
		if tidur(ctx, 700*time.Millisecond); ctx.Err() != nil {
			return ctx.Err()
		}
	}
}

// otomatis menentukan apakah server ikut menyala saat STB menyala.
func (m *mariaPodman) otomatis(ctx context.Context, nama string, ya bool) error {
	kata := map[bool]string{true: "always", false: "no"}[ya]
	return m.json(ctx, "POST", "/containers/"+awalanMaria+nama+"/update", url.Values{"restartPolicy": {kata}}, map[string]any{}, nil)
}

func (m *mariaPodman) Aksi(ctx context.Context, nama, aksi string) error {
	// Yang dihentikan tetap berhenti walau STB menyala ulang.
	if err := m.otomatis(ctx, nama, aksi != "henti"); err != nil {
		return err
	}
	if aksi == "mulai" {
		return m.podman.Aksi(ctx, awalanMaria+nama, aksi)
	}
	jalur, q := "/stop", url.Values{"timeout": {"60"}}
	if aksi == "ulang" {
		jalur, q = "/restart", url.Values{"t": {"60"}}
	}
	return m.json(ctx, "POST", "/containers/"+awalanMaria+nama+jalur, q, nil, nil)
}

func (m *mariaPodman) Log(ctx context.Context, nama string, baris int) (string, error) {
	return m.podman.Log(ctx, awalanMaria+nama, baris)
}

// buang menghentikan server dengan rapi lalu menghapus container-nya. Datanya tidak disentuh.
func (m *mariaPodman) buang(ctx context.Context, nama string) error {
	tanpa404 := func(err error) error {
		if g := (*Galat)(nil); errors.As(err, &g) && g.Status == 404 {
			return nil
		}
		return err
	}
	c := "/containers/" + awalanMaria + nama
	if err := tanpa404(m.json(ctx, "POST", c+"/stop", url.Values{"timeout": {"60"}}, nil, nil)); err != nil {
		return err
	}
	return tanpa404(m.json(ctx, "DELETE", c, url.Values{"force": {"true"}, "v": {"true"}}, nil, nil))
}

func (m *mariaPodman) Lepas(ctx context.Context, nama string) error {
	if err := m.buang(ctx, nama); err != nil {
		return err
	}
	r, err := os.OpenRoot(filepath.Join(m.akar, folderMaria))
	if err != nil {
		return err
	}
	defer r.Close()
	return r.RemoveAll(nama)
}

// ---- memilih server ----

// basis memberi pengurus isi dan port satu server MariaDB.
func (p *Panel) basis(server string) (Basisdata, int, error) {
	if server == "" || server == serverUtama {
		return p.maria.Basis(serverUtama), PortDB, nil
	}
	s, err := p.spekMaria(server)
	if err != nil {
		return nil, 0, err
	}
	return p.maria.Basis(server), s.Port, nil
}

func (p *Panel) spekMaria(nama string) (SpekMaria, error) {
	for _, s := range p.simpan.Lihat().MariaDB {
		if s.Nama == nama {
			return s, nil
		}
	}
	return SpekMaria{}, galat(404, "server MariaDB %s tidak ada", nama)
}

// adaDB memastikan database ada di server itu.
func (p *Panel) adaDB(ctx context.Context, server, nama string) (Basisdata, error) {
	b, _, err := p.basis(server)
	if err != nil {
		return nil, err
	}
	l, err := b.Daftar(ctx)
	if err != nil {
		return nil, err
	}
	for _, d := range l {
		if d.Nama == nama {
			return b, nil
		}
	}
	return nil, galat(404, "database %s tidak ada", nama)
}

// semuaDB mengumpulkan database dari semua server. Server yang tidak menjawab dicatat di mati.
func (p *Panel) semuaDB(ctx context.Context) (l []DB, mati []string, err error) {
	l, server := []DB{}, []string{serverUtama}
	for _, s := range p.simpan.Lihat().MariaDB {
		server = append(server, s.Nama)
	}
	for _, n := range server {
		b, port, e := p.basis(n)
		if e != nil {
			continue
		}
		x, e := b.Daftar(ctx)
		if e != nil {
			if mati = append(mati, n); err == nil {
				err = e
			}
			continue
		}
		for i := range x {
			x[i].Server, x[i].Port = n, port
		}
		l = append(l, x...)
	}
	if len(mati) < len(server) {
		err = nil
	}
	return l, mati, err
}

func (p *Panel) daftarMaria(ctx context.Context) ([]ServerMaria, error) {
	tambahan, wadah := p.simpan.Lihat().MariaDB, p.modulAktif("container")
	k, err := p.maria.Keadaan(ctx, len(tambahan) > 0 && wadah)
	if err != nil {
		return nil, err
	}
	out := []ServerMaria{{SpekMaria: SpekMaria{Nama: serverUtama, Port: PortDB}, Utama: true}}
	for _, s := range tambahan {
		out = append(out, ServerMaria{SpekMaria: s})
	}
	for i := range out {
		s := &out[i]
		if s.KeadaanMaria = k[s.Nama]; s.Keadaan == "" {
			s.Keadaan = "gagal" // container-nya hilang
			if !s.Utama && !wadah {
				s.Keadaan = "berhenti" // bagian Container sedang dimatikan
			}
		}
		if s.Keadaan == "jalan" {
			c, batal := context.WithTimeout(ctx, 3*time.Second)
			s.Versi, _ = p.maria.Basis(s.Nama).Versi(c)
			batal()
		}
		if s.Seri == "" {
			s.Seri = seriDari(s.Versi)
		}
	}
	return out, nil
}

// salinDB menyalin satu database ke server lain beserta penggunanya. Sandi penggunanya ikut, jadi aplikasi cukup mengganti port.
func (p *Panel) salinDB(ctx context.Context, dari, nama, ke, baru string, lapor func(string)) (any, error) {
	asal, err := p.adaDB(ctx, dari, nama)
	if err != nil {
		return nil, err
	}
	tujuan, port, err := p.basis(ke)
	if err != nil {
		return nil, err
	}
	akun, err := asal.Akun(ctx, nama, baru)
	if err != nil {
		return nil, err
	}
	lapor("Membuat " + baru + " di server " + ke)
	if err := tujuan.BuatDari(ctx, baru, akun); err != nil {
		return nil, err
	}
	lapor("Menyalin isi " + nama)
	r, w := io.Pipe()
	go func() { w.CloseWithError(asal.Cadangkan(ctx, nama, w)) }()
	err = tujuan.Pulihkan(ctx, baru, r)
	r.CloseWithError(errors.New("penyalinan berhenti")) // supaya pembacanya tidak menunggu selamanya
	if err != nil {
		// Database tujuan baru saja dibuat di sini, jadi aman dibuang supaya bisa dicoba lagi.
		c, batal := context.WithTimeout(context.Background(), time.Minute)
		defer batal()
		_ = tujuan.Hapus(c, baru)
		return nil, err
	}
	return map[string]any{"pesan": fmt.Sprintf("Database %s disalin ke server %s, port %d", nama, ke, port), "nama": baru, "server": ke, "port": port}, nil
}

// cadangkanServer mencadangkan semua database di satu server sebelum servernya diubah atau dihapus.
func (p *Panel) cadangkanServer(ctx context.Context, server, jenis string, lapor func(string)) (int, error) {
	b, _, err := p.basis(server)
	if err != nil {
		return 0, err
	}
	l, err := b.Daftar(ctx)
	if err != nil {
		return 0, err
	}
	for _, d := range l {
		lapor("Mencadangkan " + d.Nama)
		if _, err := p.cadangkanDB(ctx, server, d.Nama, jenis); err != nil {
			return 0, fmt.Errorf("cadangan %s gagal: %w", d.Nama, err)
		}
	}
	return len(l), nil
}

// ---- operasi ----

func (p *Panel) opsMaria() []*Operasi {
	namaPola := "pakai huruf kecil, angka, dan tanda hubung, diawali huruf"
	server := Param{Nama: "nama", Jenis: "string", Ket: "Nama server dari mariadb_daftar", Wajib: true, Pola: polaServer, PolaKet: namaPola, Maks: 20}
	seri := Param{Nama: "seri", Jenis: "string", Ket: "Seri MariaDB, misalnya 11.4. Pilihannya ada di mariadb_daftar", Pola: polaSeri, PolaKet: "contoh yang benar 11.4"}
	memori := Param{Nama: "memori_mb", Jenis: "integer", Ket: "RAM untuk menyimpan data yang sering dibaca, dalam MB. Server tanpa isi memakai sekitar 100 MB di luar ini", Min: 16, Maks: 2048}
	wajib, bawaan := seri, memori
	wajib.Wajib, bawaan.Bawaan = true, 64

	// tambahan menolak server utama, karena server itu diurus Debian.
	tambahan := func(nama string) (SpekMaria, error) {
		if nama == serverUtama {
			return SpekMaria{}, galat(409, "server utama ikut Debian: diperbarui bersama sistem dan tidak bisa dihapus dari sini")
		}
		return p.spekMaria(nama)
	}
	return []*Operasi{
		{ID: "mariadb_daftar", Judul: "Daftar server MariaDB", Metode: "GET", Jalur: "/mariadb", Izin: IzinBaca,
			Ket: "Server MariaDB yang terpasang beserta versi, port, dan pemakaian memorinya, serta seri lain yang bisa dipasang berdampingan.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				l, err := p.daftarMaria(ctx)
				if err != nil {
					return nil, err
				}
				return map[string]any{"server": l, "tersedia": p.maria.Seri(ctx)}, nil
			}},
		{ID: "mariadb_buat", Judul: "Tambah server MariaDB", Metode: "POST", Jalur: "/mariadb", Izin: IzinKelola,
			Ket: "Menjalankan MariaDB versi lain berdampingan dengan server utama, dengan port dan data sendiri. Pakai hanya kalau aplikasinya butuh versi tertentu, karena tiap server memakai RAM. Berjalan sebagai tugas.",
			Param: []Param{server, wajib,
				{Nama: "port", Jenis: "integer", Ket: "Port server. Kosongkan supaya dipilihkan mulai dari 3307", Min: 1024, Maks: 65535}, bawaan,
				paramLokasi("Tempat menyimpan datanya: nama lokasi dari penyimpanan_daftar. Kosong berarti di STB")},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				if err := p.butuhModul("container"); err != nil { // server tambahan dijalankan sebagai container
					return nil, err
				}
				s := SpekMaria{Nama: a.S("nama"), Seri: a.S("seri"), Port: a.I("port"), MemoriMB: a.I("memori_mb"), Lokasi: a.S("lokasi"), Dibuat: time.Now()}
				return p.tambahMaria(ctx, s, "Menambah server MariaDB "+s.Nama, nil)
			}},
		{ID: "mariadb_aksi", Judul: "Nyalakan atau hentikan server MariaDB", Metode: "POST", Jalur: "/mariadb/{nama}/aksi", Izin: IzinKelola,
			Param: []Param{server, {Nama: "aksi", Jenis: "string", Ket: "mulai, henti, atau ulang (mulai ulang)", Wajib: true, Pilihan: []string{"mulai", "henti", "ulang"}}},
			Ket:   "Menyalakan, menghentikan, atau memulai ulang satu server MariaDB. Server tambahan yang dihentikan tetap berhenti setelah STB menyala ulang.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				nama := a.S("nama")
				if nama == serverUtama {
					return beres("Server utama: %s", hasilAksi[a.S("aksi")]), p.sistem.AksiLayanan(ctx, unitMaria, a.S("aksi"))
				}
				if _, err := p.spekMaria(nama); err != nil {
					return nil, err
				}
				return beres("Server %s: %s", nama, hasilAksi[a.S("aksi")]), p.maria.Aksi(ctx, nama, a.S("aksi"))
			}},
		{ID: "mariadb_log", Judul: "Log server MariaDB", Metode: "GET", Jalur: "/mariadb/{nama}/log", Izin: IzinBaca,
			Param: []Param{server, {Nama: "baris", Jenis: "integer", Ket: "Jumlah baris terakhir", Min: 1, Maks: 2000, Bawaan: 200}},
			Ket:   "Catatan terakhir dari satu server MariaDB.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				var s string
				var err error
				if a.S("nama") == serverUtama {
					s, err = p.sistem.LogLayanan(ctx, unitMaria, a.I("baris"))
				} else if _, err = p.spekMaria(a.S("nama")); err == nil {
					s, err = p.maria.Log(ctx, a.S("nama"), a.I("baris"))
				}
				return map[string]any{"log": s}, err
			}},
		{ID: "mariadb_perbarui", Judul: "Perbarui server MariaDB", Metode: "POST", Jalur: "/mariadb/{nama}/perbarui", Izin: IzinPenuh, Param: []Param{server, seri, memori},
			Ket: "Mencadangkan semua database di server tambahan, lalu memperbaruinya ke rilis terbaru di serinya, atau ke seri yang lebih baru. Bisa juga untuk mengubah RAM-nya. Tidak bisa kembali ke seri lama. Server berhenti sebentar. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				s, err := tambahan(a.S("nama"))
				if err != nil {
					return nil, err
				}
				if a.S("seri") != "" {
					if bandingVersi(a.S("seri"), s.Seri) < 0 {
						return nil, galat(409, "server ini sudah memakai seri %s, dan datanya tidak bisa dibuka seri yang lebih lama. Tambah server baru dengan seri %s, lalu salin databasenya", s.Seri, a.S("seri"))
					}
					s.Seri = a.S("seri")
				}
				for _, x := range p.simpan.Lihat().MariaDB {
					if x.Replika != nil && x.Replika.Dari == s.Nama && bandingVersi(x.Seri, s.Seri) < 0 {
						return nil, galat(409, "server %s mengikuti server ini, dan replika tidak boleh lebih lama. Perbarui %s dulu", x.Nama, x.Nama)
					}
				}
				if a.I("memori_mb") > 0 {
					s.MemoriMB = a.I("memori_mb")
				}
				return p.tugas.Mulai("Memperbarui server MariaDB "+s.Nama, 2*time.Hour, func(ctx context.Context, lapor func(string)) (any, error) {
					if _, err := p.cadangkanServer(ctx, s.Nama, "sebelum-perbarui", lapor); err != nil {
						return nil, fmt.Errorf("server tidak jadi diperbarui: %w", err)
					}
					if err := p.maria.Pasang(ctx, s, lapor); err != nil {
						return nil, err
					}
					err := p.simpan.Ubah(func(d *Data) error {
						for i := range d.MariaDB {
							if d.MariaDB[i].Nama == s.Nama {
								d.MariaDB[i].Seri, d.MariaDB[i].MemoriMB = s.Seri, s.MemoriMB
							}
						}
						return nil
					})
					v, _ := p.maria.Basis(s.Nama).Versi(ctx)
					return beres("Server %s sekarang memakai MariaDB %s", s.Nama, v), err
				})
			}},
		{ID: "mariadb_pindah", Judul: "Pindahkan data server MariaDB", Metode: "POST", Jalur: "/mariadb/{nama}/pindah", Izin: IzinPenuh,
			Param: []Param{server, paramLokasi("Nama lokasi tujuan dari penyimpanan_daftar. Kosong berarti kembali ke penyimpanan STB"),
				{Nama: "hapus_lama", Jenis: "boolean", Ket: "true: data lama dihapus setelah salinannya terbukti jalan. false: data lama disimpan dengan nama lain", Bawaan: false}},
			Ket: "Memindahkan data server MariaDB tambahan ke disk USB, NAS, atau kembali ke STB, lalu menyalakannya. Server berhenti selama datanya disalin dan diperiksa. Kalau gagal, server menyala lagi dengan data lama. Server utama tidak bisa dipindah: salin databasenya ke server tambahan. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				s, err := tambahan(a.S("nama"))
				if err != nil {
					return nil, err
				}
				ke := a.S("lokasi")
				if ke == s.Lokasi {
					return nil, galat(409, "data server %s memang sudah di %s", s.Nama, sebutLokasi(ke))
				}
				if err := errorPertama(p.butuhModul("container"), p.lokasiSiap(s.Lokasi), p.lokasiSiap(ke)); err != nil {
					return nil, err
				}
				return p.tugas.Mulai("Memindahkan data server "+s.Nama, 2*time.Hour, func(ctx context.Context, lapor func(string)) (any, error) {
					return p.pindahMaria(ctx, s, ke, a.B("hapus_lama"), lapor)
				})
			}},
		{ID: "mariadb_hapus", Judul: "Hapus server MariaDB", Metode: "DELETE", Jalur: "/mariadb/{nama}", Izin: IzinPenuh,
			Param: []Param{server, {Nama: "tanpa_cadangan", Jenis: "boolean", Ket: "true: isi server dihapus selamanya tanpa dicadangkan. Hanya untuk server yang sudah tidak bisa menyala", Bawaan: false}},
			Ket:   "Mencadangkan semua database di server tambahan, lalu menghapus server beserta datanya. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				s, err := tambahan(a.S("nama"))
				if err != nil {
					return nil, err
				}
				if err := errorPertama(p.tanpaReplika(s.Nama), p.lokasiSiap(s.Lokasi)); err != nil {
					return nil, err
				}
				return p.tugas.Mulai("Menghapus server MariaDB "+s.Nama, 2*time.Hour, func(ctx context.Context, lapor func(string)) (any, error) {
					n := 0
					if !a.B("tanpa_cadangan") {
						if n, err = p.cadangkanServer(ctx, s.Nama, "sebelum-hapus", lapor); err != nil {
							return nil, fmt.Errorf("server tidak jadi dihapus: %w", err)
						}
					}
					lapor("Menghapus server " + s.Nama)
					if err := p.maria.Lepas(ctx, s.Nama); err != nil {
						return nil, err
					}
					p.buangDataMaria(s)
					return beres("Server %s dihapus. %d database-nya tersimpan di cadangan", s.Nama, n), p.lupakanMaria(s.Nama)
				})
			}},
	}
}

// tambahMaria mencatat, memasang, lalu mengisi satu server tambahan. Kalau ada yang gagal, semuanya dibersihkan lagi.
func (p *Panel) tambahMaria(ctx context.Context, s SpekMaria, judul string, isi func(context.Context, func(string)) error) (any, error) {
	if err := p.lokasiSiap(s.Lokasi); err != nil {
		return nil, err
	}
	if _, err := p.spekMaria(s.Nama); err == nil || s.Nama == serverUtama {
		return nil, galat(409, "server bernama %s sudah ada", s.Nama)
	}
	p.kunciPort.Lock()
	defer p.kunciPort.Unlock()
	var err error
	if s.Port == 0 {
		s.Port, err = p.cariPort(ctx, PortDB+1)
	} else {
		err = p.cekPort(ctx, s.Port)
	}
	if err != nil {
		return nil, err
	}
	// Dicatat lebih dulu supaya nama dan port-nya tidak diambil yang lain selama pemasangan.
	if err := p.simpan.Ubah(func(d *Data) error {
		for _, x := range d.MariaDB {
			if x.Nama == s.Nama || x.Port == s.Port {
				return galat(409, "nama atau port itu sudah dipakai server lain")
			}
		}
		d.MariaDB = append(d.MariaDB, s)
		return nil
	}); err != nil {
		return nil, err
	}
	batal := func() { _ = p.lupakanMaria(s.Nama) }
	t, err := p.tugas.Mulai(judul, 6*time.Hour, func(ctx context.Context, lapor func(string)) (any, error) {
		if s.Lokasi != "" {
			if err := p.buatFolderLokasi(isiMaria, s.Nama, s.Lokasi); err != nil {
				batal()
				return nil, err
			}
		}
		if err := p.maria.Pasang(ctx, s, lapor); err != nil {
			p.buangDataMaria(s)
			batal()
			return nil, err
		}
		if isi != nil {
			if err := isi(ctx, lapor); err != nil {
				c, selesai := context.WithTimeout(context.Background(), 2*time.Minute)
				defer selesai()
				_ = p.maria.Lepas(c, s.Nama) // baru saja dibuat di sini dan belum dipakai siapa pun
				p.buangDataMaria(s)
				batal()
				return nil, err
			}
		}
		return map[string]any{"pesan": fmt.Sprintf("Server %s siap di port %d", s.Nama, s.Port), "nama": s.Nama, "port": s.Port}, nil
	})
	if err != nil {
		batal()
		return nil, err
	}
	return t, nil
}

// folderDataMaria memberi folder data satu server tambahan, seperti yang dilihat panel.
func (p *Panel) folderDataMaria(nama, lokasi string) string {
	if lokasi == "" {
		return filepath.Join(filepath.Dir(p.folderPlugin), filepath.Base(folderMaria), nama, "data")
	}
	return filepath.Join(p.folderLokasi, lokasi, isiMaria, nama)
}

// buangDataMaria menghapus data server yang ada di lokasi luar. Yang di STB sudah dihapus bersama servernya.
func (p *Panel) buangDataMaria(s SpekMaria) {
	if s.Lokasi != "" && p.simpananLuar.Terpasang(s.Lokasi) {
		_ = os.RemoveAll(p.folderDataMaria(s.Nama, s.Lokasi))
	}
}

func (p *Panel) pindahMaria(ctx context.Context, s SpekMaria, ke string, hapusLama bool, lapor func(string)) (any, error) {
	baru := s
	baru.Lokasi = ke
	if l, _ := os.ReadDir(p.folderDataMaria(s.Nama, ke)); len(l) > 0 {
		return nil, galat(409, "di %s sudah ada data server %s. Pindahkan atau hapus dulu folder %s", sebutLokasi(ke), s.Nama, jalurMaria(s.Nama, ke))
	}
	lapor("Menghentikan server " + s.Nama)
	if err := p.maria.Aksi(ctx, s.Nama, "henti"); err != nil {
		return nil, err
	}
	balik := func(sebab error) (any, error) {
		c, selesai := context.WithTimeout(context.Background(), 5*time.Minute)
		defer selesai()
		if err := p.maria.Pindah(c, s, func(string) {}); err != nil {
			return nil, galat(502, "data tidak jadi dipindah: %v. Server %s juga belum menyala lagi: %v", sebab, s.Nama, err)
		}
		return nil, galat(502, "data tidak jadi dipindah, dan server %s tetap memakai data yang lama: %v", s.Nama, sebab)
	}
	if err := p.salinData(ctx, jalurMaria(s.Nama, s.Lokasi), jalurMaria(s.Nama, ke), lapor); err != nil {
		return balik(err)
	}
	catat := func(lokasi string) error {
		return p.simpan.Ubah(func(d *Data) error {
			for i := range d.MariaDB {
				if d.MariaDB[i].Nama == s.Nama {
					d.MariaDB[i].Lokasi = lokasi
				}
			}
			return nil
		})
	}
	err := p.maria.Pindah(ctx, baru, lapor)
	if err == nil {
		err = catat(ke)
	}
	if err != nil {
		hasil, sebab := balik(err)
		_ = os.RemoveAll(p.folderDataMaria(s.Nama, ke)) // salinan yang tidak terpakai. Aslinya masih utuh
		return hasil, sebab
	}
	return beres("Data server %s sekarang ada di %s%s", s.Nama, sebutLokasi(ke), p.sisihkan(p.folderDataMaria(s.Nama, s.Lokasi), jalurMaria(s.Nama, s.Lokasi), hapusLama)), nil
}

func (p *Panel) lupakanMaria(nama string) error {
	return p.simpan.Ubah(func(d *Data) error {
		sisa := []SpekMaria{}
		for _, x := range d.MariaDB {
			if x.Nama != nama {
				sisa = append(sisa, x)
			}
		}
		d.MariaDB = sisa
		d.ReplikasiMaria = maps.Clone(d.ReplikasiMaria)
		delete(d.ReplikasiMaria, nama)
		return nil
	})
}

func (p *Panel) opsDatabase() []*Operasi {
	nama := Param{Nama: "nama", Jenis: "string", Ket: "Nama database: huruf kecil, angka, dan garis bawah", Wajib: true, Pola: polaDB, PolaKet: "pakai huruf kecil, angka, dan garis bawah, diawali huruf"}
	server := Param{Nama: "server", Jenis: "string", Ket: "Nama server MariaDB dari mariadb_daftar", Pola: polaServer, PolaKet: "pakai nama dari mariadb_daftar", Maks: 20, Bawaan: serverUtama}
	sandi := Param{Nama: "sandi", Jenis: "string", Ket: "Sandi pengguna database, 8 sampai 128 karakter. Kosongkan supaya dibuatkan yang kuat", Maks: 128, Rahasia: true}
	berkas := Param{Nama: "berkas", Jenis: "string", Ket: "Nama berkas dari daftar cadangan", Wajib: true, Pola: polaCadangan, PolaKet: "pakai nama dari daftar cadangan"}
	return []*Operasi{
		{ID: "database_daftar", Judul: "Daftar database", Metode: "GET", Jalur: "/database", Izin: IzinBaca,
			Ket: "Semua database di semua server MariaDB beserta ukuran, jumlah tabel, port, dan penggunanya.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				l, mati, err := p.semuaDB(ctx)
				if mati == nil {
					mati = []string{}
				}
				return map[string]any{"database": l, "server_mati": mati}, err
			}},
		{ID: "database_buat", Judul: "Buat database", Metode: "POST", Jalur: "/database", Izin: IzinKelola,
			Ket: "Membuat database beserta penggunanya. Sandi hanya ditampilkan sekali di hasilnya, jadi simpan.",
			Param: []Param{nama,
				{Nama: "pengguna", Jenis: "string", Ket: "Nama pengguna. Kosongkan supaya sama dengan nama database", Pola: polaPengguna, PolaKet: "pakai huruf kecil, angka, dan garis bawah, paling panjang 32"},
				sandi,
				{Nama: "jaringan", Jenis: "boolean", Ket: "true: bisa dipakai dari container dan perangkat lain di jaringan. false: hanya program yang berjalan langsung di STB, termasuk aplikasi Bun", Bawaan: true},
				server},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				if err := p.bolehTulis(a.S("server")); err != nil {
					return nil, err
				}
				b, port, err := p.basis(a.S("server"))
				if err != nil {
					return nil, err
				}
				n, orang, kunci := a.S("nama"), a.S("pengguna"), a.S("sandi")
				if orang == "" {
					if orang = n; len(orang) > 32 {
						orang = orang[:32]
					}
				}
				if kunci == "" {
					kunci = sandiAcak(20)
				}
				if err := b.Buat(ctx, n, orang, kunci, a.B("jaringan")); err != nil {
					return nil, err
				}
				return map[string]any{"nama": n, "pengguna": orang, "sandi": kunci, "server": a.S("server"), "port": port, "jaringan": a.B("jaringan")}, nil
			}},
		{ID: "database_ganti_sandi", Judul: "Ganti sandi pengguna database", Metode: "POST", Jalur: "/database/sandi", Izin: IzinKelola,
			Ket:   "Mengganti sandi satu pengguna database. Aplikasi yang memakai sandi lama akan terputus sampai diperbarui.",
			Param: []Param{{Nama: "pengguna", Jenis: "string", Ket: "Nama pengguna database", Wajib: true, Pola: polaPengguna, PolaKet: "pakai nama dari daftar database"}, sandi, server},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				if err := p.bolehTulis(a.S("server")); err != nil {
					return nil, err
				}
				b, port, err := p.basis(a.S("server"))
				if err != nil {
					return nil, err
				}
				kunci := a.S("sandi")
				if kunci == "" {
					kunci = sandiAcak(20)
				}
				return map[string]any{"pengguna": a.S("pengguna"), "sandi": kunci, "server": a.S("server"), "port": port}, b.GantiSandi(ctx, a.S("pengguna"), kunci)
			}},
		{ID: "database_salin", Judul: "Salin database ke server lain", Metode: "POST", Jalur: "/database/{nama}/salin", Izin: IzinKelola,
			Ket: "Menyalin satu database beserta penggunanya ke server MariaDB lain, misalnya sebelum pindah versi. Yang asli tidak diubah. Berjalan sebagai tugas.",
			Param: []Param{nama, server,
				{Nama: "ke", Jenis: "string", Ket: "Nama server tujuan", Wajib: true, Pola: polaServer, PolaKet: "pakai nama dari mariadb_daftar", Maks: 20},
				{Nama: "nama_baru", Jenis: "string", Ket: "Nama database di server tujuan. Kosongkan supaya sama", Pola: polaDB, PolaKet: "pakai huruf kecil, angka, dan garis bawah, diawali huruf"}},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				if err := p.bolehTulis(a.S("ke")); err != nil {
					return nil, err
				}
				baru := a.S("nama_baru")
				if baru == "" {
					baru = a.S("nama")
				}
				if a.S("ke") == a.S("server") {
					return nil, galat(400, "server tujuannya sama dengan server asal")
				}
				if _, err := p.adaDB(ctx, a.S("server"), a.S("nama")); err != nil {
					return nil, err
				}
				if _, err := p.adaDB(ctx, a.S("ke"), baru); err == nil {
					return nil, galat(409, "database %s sudah ada di server %s", baru, a.S("ke"))
				} else if g := (*Galat)(nil); !errors.As(err, &g) || g.Pesan != "database "+baru+" tidak ada" {
					return nil, err
				}
				return p.tugas.Mulai("Menyalin "+a.S("nama")+" ke server "+a.S("ke"), 2*time.Hour, func(ctx context.Context, lapor func(string)) (any, error) {
					return p.salinDB(ctx, a.S("server"), a.S("nama"), a.S("ke"), baru, lapor)
				})
			}},
		{ID: "database_hapus", Judul: "Hapus database", Metode: "DELETE", Jalur: "/database/{nama}", Izin: IzinPenuh, Param: []Param{nama, server},
			Ket: "Mencadangkan isinya dulu, lalu menghapus database dan pengguna yang hanya dipakai database itu. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				if err := p.bolehTulis(a.S("server")); err != nil {
					return nil, err
				}
				n, s := a.S("nama"), a.S("server")
				b, err := p.adaDB(ctx, s, n)
				if err != nil {
					return nil, err
				}
				return p.tugas.Mulai("Menghapus database "+n, time.Hour, func(ctx context.Context, lapor func(string)) (any, error) {
					lapor("Mencadangkan " + n + " dulu")
					c, err := p.cadangkanDB(ctx, s, n, "sebelum-hapus")
					if err != nil {
						return nil, fmt.Errorf("database tidak jadi dihapus karena cadangannya gagal: %w", err)
					}
					lapor("Menghapus " + n)
					return map[string]any{"pesan": "Database " + n + " dihapus. Isinya tersimpan di cadangan", "cadangan": c.Berkas}, b.Hapus(ctx, n)
				})
			}},

		{ID: "cadangan_daftar", Judul: "Daftar cadangan", Metode: "GET", Jalur: "/cadangan", Izin: IzinBaca,
			Ket: "Berkas cadangan database yang tersimpan di STB, terbaru di atas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				l, err := p.daftarCadangan()
				return map[string]any{"cadangan": l}, err
			}},
		{ID: "cadangan_buat", Judul: "Cadangkan database", Metode: "POST", Jalur: "/cadangan", Izin: IzinKelola, Param: []Param{nama, server},
			Ket: "Mencadangkan satu database ke berkas .sql.gz. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				n, s := a.S("nama"), a.S("server")
				if _, err := p.adaDB(ctx, s, n); err != nil {
					return nil, err
				}
				return p.tugas.Mulai("Mencadangkan "+n, time.Hour, func(ctx context.Context, lapor func(string)) (any, error) { return p.cadangkanDB(ctx, s, n, "manual") })
			}},
		{ID: "cadangan_pulihkan", Judul: "Pulihkan cadangan", Metode: "POST", Jalur: "/cadangan/{berkas}/pulihkan", Izin: IzinPenuh, Param: []Param{berkas, nama, server},
			Ket: "Mengisi database dengan berkas cadangan. Tabel yang bernama sama ditimpa. Isi yang sekarang dicadangkan dulu. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				if err := p.bolehTulis(a.S("server")); err != nil {
					return nil, err
				}
				n, s := a.S("nama"), a.S("server")
				if _, err := p.berkasCadangan(a.S("berkas")); err != nil {
					return nil, err
				}
				if _, err := p.adaDB(ctx, s, n); err != nil {
					return nil, err
				}
				return p.tugas.Mulai("Memulihkan "+n, 2*time.Hour, func(ctx context.Context, lapor func(string)) (any, error) {
					return beres("Database %s sudah dipulihkan", n), p.pulihkanDB(ctx, a.S("berkas"), s, n, lapor)
				})
			}},
		{ID: "cadangan_hapus", Judul: "Hapus cadangan", Metode: "DELETE", Jalur: "/cadangan/{berkas}", Izin: IzinPenuh, Param: []Param{berkas},
			Ket: "Menghapus satu berkas cadangan. Tidak bisa dikembalikan.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				s, err := p.berkasCadangan(a.S("berkas"))
				if err != nil {
					return nil, err
				}
				return beres("Cadangan %s dihapus", a.S("berkas")), os.Remove(s)
			}},
	}
}
