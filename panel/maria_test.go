package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestServerMariaDB(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	if x := u.selesai("POST", "/api/v1/mariadb", map[string]any{"nama": "lama", "seri": "10.11"}); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	_, isi := u.web("GET", "/api/v1/mariadb", nil)
	l := urai(t, isi)["server"].([]any)
	if len(l) != 2 || l[0].(map[string]any)["utama"] != true || l[1].(map[string]any)["port"] != 3307.0 || l[1].(map[string]any)["keadaan"] != "jalan" || l[0].(map[string]any)["seri"] != "11.8" {
		t.Fatalf("%s", isi)
	}
	for _, x := range []map[string]any{{"nama": "lama", "seri": "11.4"}, {"nama": "utama", "seri": "11.4"}, {"nama": "b", "seri": "11.4", "port": 3307}, {"nama": "b", "seri": "11.4", "port": 8088}, {"nama": "../b", "seri": "11.4"}, {"nama": "b", "seri": "latest"}, {"nama": "b"}} {
		if r, isi := u.web("POST", "/api/v1/mariadb", x); r.StatusCode != 409 && r.StatusCode != 400 {
			t.Errorf("%v lolos: %d %s", x, r.StatusCode, isi)
		}
	}
	// Database di server kedua tidak tercampur dengan server utama.
	r, isi := u.web("POST", "/api/v1/database", map[string]any{"nama": "blog", "server": "lama"})
	if r.StatusCode != 200 || urai(t, isi)["port"] != 3307.0 {
		t.Fatalf("%d %s", r.StatusCode, isi)
	}
	x := u.selesai("POST", "/api/v1/cadangan", map[string]any{"nama": "blog", "server": "lama"})
	c, _ := x.Hasil.(*Cadangan)
	if c == nil || !strings.HasPrefix(c.Berkas, "lama@blog_manual_") || c.Server != "lama" {
		t.Fatalf("%+v", x)
	}
	if x := u.selesai("POST", "/api/v1/cadangan/"+c.Berkas+"/pulihkan", map[string]any{"nama": "blog"}); x.Keadaan != "selesai" {
		t.Errorf("cadangan dari server lain harus bisa dipulihkan ke server utama: %+v", x)
	}
	// Salin antarserver.
	if x := u.selesai("POST", "/api/v1/database/stok_gudang/salin", map[string]any{"ke": "lama"}); x.Keadaan != "selesai" {
		t.Errorf("%+v", x)
	}
	for _, y := range []struct {
		nama string
		isi  map[string]any
		mau  int
	}{{"stok_gudang", map[string]any{"ke": "lama"}, 409}, {"blog", map[string]any{"ke": "utama"}, 400}, {"blog", map[string]any{"ke": "tidak-ada"}, 404}, {"hantu", map[string]any{"ke": "lama"}, 404}} {
		if r, isi := u.web("POST", "/api/v1/database/"+y.nama+"/salin", y.isi); r.StatusCode != y.mau {
			t.Errorf("salin %s %v: %d %s, mau %d", y.nama, y.isi, r.StatusCode, isi, y.mau)
		}
	}
	if x := u.selesai("POST", "/api/v1/database/blog/salin", map[string]any{"ke": "lama", "nama_baru": "blog_baru"}); x.Keadaan != "selesai" {
		t.Errorf("%+v", x)
	}
	if l, mati, _ := u.p.semuaDB(contextUji); len(l) != 6 || len(mati) != 0 {
		t.Errorf("%+v %v", l, mati)
	}
	// Server yang dihentikan tidak menyembunyikan database server lain.
	u.web("POST", "/api/v1/mariadb/lama/aksi", map[string]any{"aksi": "henti"})
	_, isi = u.web("GET", "/api/v1/database", nil)
	if m := urai(t, isi); len(m["database"].([]any)) != 3 || m["server_mati"].([]any)[0] != "lama" {
		t.Errorf("%s", isi)
	}
	if r, _ := u.web("POST", "/api/v1/mariadb/lama/aksi", map[string]any{"aksi": "mulai"}); r.StatusCode != 200 {
		t.Error("server gagal dinyalakan lagi")
	}
	// Tidak bisa turun versi, dan naik versi mencadangkan dulu.
	if r, _ := u.web("POST", "/api/v1/mariadb/lama/perbarui", map[string]any{"seri": "10.6"}); r.StatusCode != 409 {
		t.Errorf("turun versi lolos: %d", r.StatusCode)
	}
	if x := u.selesai("POST", "/api/v1/mariadb/lama/perbarui", map[string]any{"seri": "11.4", "memori_mb": 96}); x.Keadaan != "selesai" {
		t.Errorf("%+v", x)
	}
	if s, _ := u.p.spekMaria("lama"); s.Seri != "11.4" || s.MemoriMB != 96 || s.Port != 3307 {
		t.Errorf("%+v", s)
	}
	for _, j := range []string{"POST /api/v1/mariadb/utama/perbarui", "DELETE /api/v1/mariadb/utama"} {
		m, a, _ := strings.Cut(j, " ")
		if r, _ := u.web(m, a, nil); r.StatusCode != 409 {
			t.Errorf("%s: %d", j, r.StatusCode)
		}
	}
	if r, _ := u.web("GET", "/api/v1/container/azzura-mariadb-lama", nil); r.StatusCode != 409 {
		t.Errorf("server MariaDB tidak boleh diurus lewat container: %d", r.StatusCode)
	}
	if x := u.selesai("DELETE", "/api/v1/mariadb/lama", nil); x.Keadaan != "selesai" {
		t.Errorf("%+v", x)
	}
	semua, _ := u.p.daftarCadangan()
	n := map[string]int{}
	for _, c := range semua {
		n[c.Server+" "+c.Jenis]++
	}
	if n["lama sebelum-perbarui"] != 3 || n["lama sebelum-hapus"] != 3 || n["utama sebelum-pulih"] != 1 {
		t.Errorf("%v", n)
	}
	if len(u.p.simpan.Lihat().MariaDB) != 0 {
		t.Error("server yang dihapus masih tercatat")
	}
}

// mariaUji meniru MariaDB di ujung soket: salam pembuka, masuk tanpa sandi, lalu jawaban dari fungsi jawab.
func mariaUji(t *testing.T, soket string, jawab func(q string) ([][]string, string)) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(soket), 0o755); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("unix", soket)
	if err != nil {
		t.Skip("soket Unix tidak tersedia: ", err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				r, seq := bufio.NewReader(c), byte(0)
				kirim := func(b []byte) {
					_, _ = c.Write(append([]byte{byte(len(b)), byte(len(b) >> 8), byte(len(b) >> 16), seq}, b...))
					seq++
				}
				baca := func() []byte {
					h := make([]byte, 4)
					if _, err := io.ReadFull(r, h); err != nil {
						return nil
					}
					seq = h[3] + 1
					b := make([]byte, int(h[0])|int(h[1])<<8|int(h[2])<<16)
					_, _ = io.ReadFull(r, b)
					return b
				}
				teks := func(s string) []byte {
					if len(s) < 251 {
						return append([]byte{byte(len(s))}, s...)
					}
					return append(binary.LittleEndian.AppendUint16([]byte{0xfc}, uint16(len(s))), s...)
				}
				kirim(append([]byte{10}, "11.4.9-MariaDB\x00........."...))
				baca()
				kirim([]byte{0xfe})
				baca()
				kirim([]byte{0, 0, 0, 2, 0, 0, 0})
				for {
					b := baca()
					if len(b) < 2 || b[0] != 3 {
						return
					}
					baris, salah := jawab(string(b[1:]))
					switch {
					case salah != "":
						kirim(append([]byte{0xff, 0x28, 0x04, '#', '4', '2', '0', '0', '0'}, salah...))
					case baris == nil:
						kirim([]byte{0, 0, 0, 2, 0, 0, 0})
					default:
						kolom := 1
						if len(baris) > 0 {
							kolom = len(baris[0])
						}
						kirim([]byte{byte(kolom)})
						for i := 0; i < kolom; i++ {
							kirim([]byte("keterangan kolom"))
						}
						kirim([]byte{0xfe, 0, 0, 2, 0})
						for _, x := range baris {
							p := []byte{}
							for _, s := range x {
								if s == "NULL" {
									p = append(p, 0xfb)
								} else {
									p = append(p, teks(s)...)
								}
							}
							kirim(p)
						}
						kirim([]byte{0xfe, 0, 0, 2, 0})
					}
				}
			}()
		}
	}()
}

func TestKlienMariaDB(t *testing.T) {
	t.Parallel()
	d, err := os.MkdirTemp("", "mdb") // jalur soket dibatasi sekitar 100 huruf
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(d)
	soket, besar := filepath.Join(d, "s"), strings.Repeat("x", 70_000/2)
	var mu sync.Mutex
	var masuk []string
	mariaUji(t, soket, func(q string) ([][]string, string) {
		mu.Lock()
		masuk = append(masuk, q)
		mu.Unlock()
		switch {
		case q == "SHOW DATABASES":
			return [][]string{{"information_schema"}, {"mysql"}, {"toko_a"}, {"blog"}}, ""
		case strings.Contains(q, "table_schema='toko_a'"):
			return [][]string{{"2048", "2"}}, ""
		case strings.Contains(q, "information_schema.tables"):
			return [][]string{{"0", "0"}}, ""
		case strings.HasPrefix(q, "SELECT Db"):
			return [][]string{{`toko\_a`, "kasir", "127.0.0.1"}, {`toko\_a`, "kasir", "localhost"}, {"blog", "blog", "%"}}, ""
		case strings.HasPrefix(q, "SELECT User, Host, Db"):
			return [][]string{{"kasir", "127.0.0.1", `toko\_a`}, {"kasir", "localhost", `toko\_a`}, {"blog", "%", "blog"}, {"Aneh'", "%", `toko\_a`}}, ""
		case strings.HasPrefix(q, "SHOW CREATE USER 'kasir'@"):
			return [][]string{{"CREATE USER `kasir`@`" + strings.Split(q, "'")[3] + "` IDENTIFIED BY PASSWORD '*AB'"}}, ""
		case q == "besar":
			return [][]string{{besar, "NULL", ""}}, ""
		case strings.HasPrefix(q, "SELECT Host"):
			return [][]string{}, ""
		case strings.HasPrefix(q, "GRANT"):
			return nil, "Access denied"
		}
		return nil, ""
	})
	m := mariaDB{soket}
	l, err := m.Daftar(contextUji)
	if err != nil || len(l) != 2 || l[1].Nama != "toko_a" || l[1].Ukuran != 2048 || l[1].Tabel != 2 || len(l[1].Pengguna) != 1 || l[1].Pengguna[0].Jaringan {
		t.Fatalf("%v %+v", err, l)
	}
	if b, err := m.sql(contextUji, "besar"); err != nil || b[0][0] != besar || b[0][1] != "" || b[0][2] != "" {
		t.Errorf("%v", err)
	}
	a, err := m.Akun(contextUji, "toko_a", "toko_b")
	if err != nil || len(a) != 4 || a[0] != "CREATE USER IF NOT EXISTS `kasir`@`127.0.0.1` IDENTIFIED BY PASSWORD '*AB'" || a[3] != "GRANT ALL PRIVILEGES ON `toko\\_b`.* TO 'kasir'@'localhost'" {
		t.Errorf("%v %q", err, a)
	}
	// Pembuatan yang gagal di tengah dibersihkan lagi.
	if err := m.Buat(contextUji, "baru", "baru", "sandi-uji-1", true); err == nil || !strings.Contains(err.Error(), "Access denied") {
		t.Errorf("%v", err)
	}
	mu.Lock()
	if s := strings.Join(masuk, "\n"); !strings.Contains(s, "DROP DATABASE IF EXISTS `baru`") {
		t.Errorf("database setengah jadi tidak dibersihkan:\n%s", s)
	}
	mu.Unlock()
	if _, err := (mariaDB{filepath.Join(d, "tidak-ada")}).Daftar(contextUji); sebagaiGalat(err).Status != 503 {
		t.Errorf("%v", err)
	}
}

// TestKlienPenerima: isi cadangan atau salinan dari luar tidak bisa membuka penyunting, juga kalau lingkungan panel menyebut satu.
func TestKlienPenerima(t *testing.T) {
	t.Setenv("EDITOR", "vi")
	t.Setenv("VISUAL", "vi")
	c, _ := mariaDB{soket: "/run/uji.sock"}.klienPenerima(contextUji, "toko")
	for _, n := range []string{"--sandbox", "--skip-local-infile", "--batch", "--socket=/run/uji.sock"} {
		if !slices.Contains(c.Args[:len(c.Args)-1], n) {
			t.Errorf("%s tidak ada: %v", n, c.Args)
		}
	}
	if c.Args[len(c.Args)-1] != "toko" {
		t.Errorf("%v", c.Args)
	}
	for _, x := range c.Environ() {
		if n, isi, _ := strings.Cut(x, "="); (n == "EDITOR" || n == "VISUAL") && isi != "/bin/true" {
			t.Error(x)
		}
	}
}

func TestPasangMariaDB(t *testing.T) {
	t.Parallel()
	nama := awalanMaria + "lama"
	p, masuk := podmanUji(t, map[string]string{
		"POST /images/pull":                     `{"images":["abc"],"id":"abc"}`,
		"POST /containers/create":               `201|{"Id":"` + idUji + `"}`,
		"POST /containers/" + nama + "/start":   "204|",
		"POST /containers/" + nama + "/update":  `201|{"Id":"x"}`,
		"POST /containers/" + nama + "/stop":    "204|",
		"POST /containers/" + nama + "/restart": "204|",
		"GET /containers/json":                  `[{"Id":"` + idUji + `","Names":["` + nama + `"],"State":"running","Created":"2026-12-20T10:00:00Z"},{"Id":"b","Names":["situs"],"State":"running","Created":"2026-12-20T10:00:00Z"}]`,
	})
	d, err := os.MkdirTemp("", "mp")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(d)
	p.akar = d
	m := &mariaPodman{podman: p}
	n := 0
	// Soketnya baru muncul setelah container dibuat, dan mula-mula MariaDB menyala tanpa jaringan.
	mariaUji(t, m.Basis("lama").(mariaDB).soket, func(string) ([][]string, string) {
		if n++; n < 3 {
			return [][]string{{"1"}}, ""
		}
		return [][]string{{"0"}}, ""
	})
	if err := m.Pasang(contextUji, SpekMaria{Nama: "lama", Seri: "10.11", Port: 3307, MemoriMB: 64}, func(string) {}); err != nil {
		t.Fatal(err)
	}
	semua := strings.Join(masuk(), "\n")
	var isi struct {
		Name, Image string
		Command     []string
		Netns       struct{ Nsmode string }
		Env         map[string]string
		Mounts      []struct{ Source, Destination string }
	}
	for _, x := range masuk() {
		if b, ok := strings.CutPrefix(x, "POST /containers/create? "); ok {
			_ = json.Unmarshal([]byte(b), &isi)
		}
	}
	if isi.Name != nama || isi.Image != "docker.io/library/mariadb:10.11" || isi.Netns.Nsmode != "host" || isi.Mounts[0].Source != "/srv/mariadb/lama/data" || isi.Env["MARIADB_ROOT_HOST"] != "localhost" || isi.Command[0] != "--port=3307" || isi.Command[1] != "--innodb-buffer-pool-size=64M" {
		t.Errorf("%+v", isi)
	}
	if !strings.Contains(semua, "/update?restartPolicy=always") {
		t.Errorf("server harus ikut menyala saat boot:\n%s", semua)
	}
	if b, _ := os.ReadFile(filepath.Join(d, "srv", "mariadb", "lama", "awal", "root.sql")); !strings.Contains(string(b), "unix_socket") {
		t.Errorf("%q", b)
	}
	if l, _ := p.Daftar(contextUji); len(l) != 1 || l[0].Nama != "situs" {
		t.Errorf("server MariaDB muncul di daftar container: %+v", l)
	}
	if err := m.Aksi(contextUji, "lama", "henti"); err != nil || !strings.Contains(strings.Join(masuk(), "\n"), "/update?restartPolicy=no") {
		t.Errorf("server yang dihentikan harus tetap berhenti setelah boot: %v", err)
	}
	cg := "sys/fs/cgroup/system.slice/mariadb.service/"
	tulis(t, d, cg+"memory.current", "142606336\n")
	if k, err := m.Keadaan(contextUji, true); err != nil || k[serverUtama].Keadaan != "jalan" || k[serverUtama].Memori != 136<<20 || k["lama"].Keadaan != "jalan" || k["situs"].Keadaan != "" {
		t.Errorf("%v %+v", err, k)
	}
	for _, v := range []string{"/srv/mariadb/lama/data:/x", "/srv/mariadb:/x", "/srv/aplikasi/toko:/x"} {
		if _, _, err := p.siapkanVolume([]string{v}, ""); err == nil {
			t.Errorf("volume %s lolos", v)
		}
	}
}

func TestSeriMariaDB(t *testing.T) {
	t.Parallel()
	l, err := uraiSeri(strings.NewReader(`{"major_releases":[
	 {"release_id":"13.2","release_status":"RC","release_support_type":"Rolling","release_eol_date":null},
	 {"release_id":"13.1","release_status":"Stable","release_support_type":"Rolling","release_eol_date":null},
	 {"release_id":"10.6","release_status":"Stable","release_support_type":"Long Term Support","release_eol_date":"2026-07-06"},
	 {"release_id":"10.11","release_status":"Stable","release_support_type":"Long Term Support","release_eol_date":"2028-02-16"},
	 {"release_id":"12.3","release_status":"Stable","release_support_type":"Long Term Support","release_eol_date":"2029-06-12"}]}`), time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC))
	if err != nil || len(l) != 3 || l[0] != (SeriMaria{Seri: "13.1"}) || l[1] != (SeriMaria{"12.3", true, "2029-06-12"}) || l[2].Seri != "10.11" {
		t.Errorf("%v %+v", err, l)
	}
	s := &sistemAsli{akar: t.TempDir()}
	tulis(t, s.akar, "proc/net/tcp", "  sl  local_address rem_address   st\n   0: 00000000:0CEA 00000000:0000 0A 0\n   1: 0100007F:1F98 0100007F:0001 01 0\n")
	tulis(t, s.akar, "proc/net/tcp6", "  sl  local_address rem_address   st\n   0: 00000000000000000000000000000000:1F90 00000000000000000000000000000000:0000 0A 0\n")
	if p := s.PortDengar(); len(p) != 2 || p[0] != 3306 || p[1] != 8080 {
		t.Errorf("%v", p)
	}
}
