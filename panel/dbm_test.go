package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestKlienBatas(t *testing.T) {
	t.Parallel()
	d, err := os.MkdirTemp("", "dbm")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(d)
	soket, besar := filepath.Join(d, "s"), strings.Repeat("é", 30_000)
	var mu sync.Mutex
	var masuk []string
	mariaUji(t, soket, func(q string) ([][]string, string) {
		mu.Lock()
		masuk = append(masuk, q)
		mu.Unlock()
		switch {
		case q == "banyak":
			out := [][]string{}
			for i := 0; i < 400; i++ {
				out = append(out, []string{"baris", "NULL", ""})
			}
			return out, ""
		case q == "besar":
			return [][]string{{besar, "NULL", "kecil"}, {"a", "b\xff\xfe", besar}}, ""
		case q == "salah":
			return nil, "You have an error in your SQL syntax"
		case strings.HasPrefix(q, "USE `hantu`"):
			return nil, "Unknown database"
		}
		return nil, ""
	})
	m := mariaDB{soket}
	h, err := m.Tanya(contextUji, "toko", batasSQL{baris: 50, sel: 100, total: 1 << 20}, "banyak")
	if err != nil || len(h.Baris) != 50 || !h.Lagi || len(h.Kolom) != 3 || h.Kolom[0] != "kolom_1" || *h.Baris[0][0] != "baris" || h.Baris[0][1] != nil || *h.Baris[0][2] != "" {
		t.Fatalf("%v %+v", err, h)
	}
	// Batas ukuran seluruh jawaban menghentikan pembacaan walau jumlah barisnya belum tercapai.
	if h, err = m.Tanya(contextUji, "toko", batasSQL{baris: 500, sel: 100, total: 100}, "banyak"); err != nil || len(h.Baris) != 20 || !h.Lagi {
		t.Errorf("%v %d baris", err, len(h.Baris))
	}
	// Sel yang panjang dipotong di batas huruf, dan isi yang bukan teks ditulis heksadesimal.
	h, err = m.Tanya(contextUji, "toko", batasSQL{baris: 50, sel: 101, total: 1 << 20}, "besar")
	if err != nil || len(h.Baris) != 2 || *h.Baris[0][0] != strings.Repeat("é", 50) || *h.Baris[0][2] != "kecil" || *h.Baris[1][1] != "0x62fffe" || len(*h.Baris[1][2]) != 100 || h.Lagi {
		t.Fatalf("%v %+v", err, h)
	}
	if len(h.Dipotong) != 2 || h.Dipotong[0] != [2]int{0, 0} || h.Dipotong[1] != [2]int{1, 2} {
		t.Errorf("sel yang dipotong tidak dicatat: %v", h.Dipotong)
	}
	if h, err = m.Tanya(contextUji, "toko", batasSQL{}, "UPDATE"); err != nil || len(h.Baris) != 0 || h.Lagi {
		t.Errorf("%v %+v", err, h)
	}
	if _, err = m.Tanya(contextUji, "toko", batasSQL{baris: 1}, "salah"); sebagaiGalat(err).Status != 400 || !strings.Contains(err.Error(), "SQL syntax") {
		t.Errorf("%v", err)
	}
	if _, err = (mariaDB{filepath.Join(d, "tidak-ada")}).Tanya(contextUji, "toko", batasSQL{}, "SELECT 1"); sebagaiGalat(err).Status != 503 {
		t.Errorf("%v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if s := strings.Join(masuk[:3], "\n"); s != "USE `toko`\nSET SESSION max_statement_time=30\nbanyak" {
		t.Errorf("urutan perintah:\n%s", s)
	}
}

func TestNamaKolom(t *testing.T) {
	t.Parallel()
	p := []byte("\x03def\x04toko\x01p\x09pelanggan\x04nama\x04nama\x0c")
	if n := namaKolom(p, 0); n != "nama" {
		t.Errorf("%q", n)
	}
	for _, rusak := range [][]byte{nil, []byte("\x03de"), []byte("\x03def\x04toko\x01p\x09pelanggan\x09nama"), []byte("\x03def\x00\x00\x00\x02\xff\xfe")} {
		if n := namaKolom(rusak, 4); n != "kolom_5" {
			t.Errorf("%q: %q", rusak, n)
		}
	}
}

func TestSQLDBM(t *testing.T) {
	t.Parallel()
	l := []KolomTabel{{Nama: "id", Kunci: "PRI", dasar: "int"}, {Nama: "na`ma", dasar: "varchar"}, {Nama: "foto", dasar: "longblob", Biner: true}, {Nama: "aktif", dasar: "bit"}}
	teks := func(s string) *string { return &s }
	q, err := sqlBaris("pe`sanan", l, SaringBaris{Jumlah: 50, Mulai: 100, Urut: "na`ma", Turun: true, Kolom: "na`ma", Cara: "berisi", Nilai: `50%_'; DROP TABLE x; --\`})
	mau := "SELECT `id`,LEFT(`na``ma`,301),CONCAT('0x',HEX(LEFT(`foto`,24)),IF(LENGTH(`foto`)>24,'…','')),`aktif`+0 FROM `pe``sanan` WHERE `na``ma` LIKE '%50\\\\%\\\\_''; DROP TABLE x; --\\\\\\\\%' ORDER BY `na``ma` DESC LIMIT 51 OFFSET 100"
	if err != nil || q != mau {
		t.Errorf("%v\n%s\n%s", err, q, mau)
	}
	for cara, mau := range map[string]string{"sama": " WHERE `id` = 'a''b'", "beda": " WHERE `id` <> 'a''b'", "lebih": " WHERE `id` > 'a''b'", "kurang": " WHERE `id` < 'a''b'", "awal": " WHERE `id` LIKE 'a''b%'", "kosong": " WHERE `id` IS NULL", "terisi": " WHERE `id` IS NOT NULL"} {
		if s, err := sqlSaring(l, SaringBaris{Kolom: "id", Cara: cara, Nilai: "a'b"}); err != nil || s != mau {
			t.Errorf("%s: %v %q", cara, err, s)
		}
	}
	for _, s := range []SaringBaris{{Kolom: "hantu", Cara: "sama"}, {Kolom: "foto", Cara: "sama"}, {Urut: "id` DESC, SLEEP(9) --"}} {
		if _, err := sqlBaris("t", l, s); sebagaiGalat(err).Status != 400 {
			t.Errorf("%+v lolos: %v", s, err)
		}
	}
	if s, err := sqlSaring(l, SaringBaris{Kolom: "foto", Cara: "kosong"}); err != nil || s != " WHERE `foto` IS NULL" {
		t.Errorf("%v %q", err, s)
	}
	// Simpan: UPDATE hanya untuk satu baris yang ditunjuk kunci utama, INSERT kalau kuncinya kosong.
	q, err = sqlSimpan("t", l, map[string]*string{"id": teks("7")}, map[string]*string{"na`ma": teks(`O'Brien\`), "aktif": nil})
	if err != nil || q != "UPDATE `t` SET `aktif`=NULL,`na``ma`='O''Brien\\\\' WHERE `id`='7' LIMIT 1" {
		t.Errorf("%v %s", err, q)
	}
	if q, err = sqlSimpan("t", l, nil, map[string]*string{"na`ma": teks("x")}); err != nil || q != "INSERT INTO `t` (`na``ma`) VALUES ('x')" {
		t.Errorf("%v %s", err, q)
	}
	if q, err = sqlSimpan("t", l, nil, nil); err != nil || q != "INSERT INTO `t` () VALUES ()" {
		t.Errorf("%v %s", err, q)
	}
	for _, x := range []struct{ kunci, nilai map[string]*string }{
		{map[string]*string{"id": teks("7")}, map[string]*string{"hantu": teks("x")}},
		{map[string]*string{"id": teks("7")}, map[string]*string{"foto": teks("x")}},
		{map[string]*string{"id": teks("7")}, nil},
		{map[string]*string{"na`ma": teks("7")}, map[string]*string{"aktif": teks("1")}},
		{map[string]*string{"id": teks("7"), "aktif": teks("1")}, map[string]*string{"aktif": teks("1")}},
	} {
		if q, err := sqlSimpan("t", l, x.kunci, x.nilai); err == nil {
			t.Errorf("lolos: %s", q)
		}
	}
	if _, err := sqlKunci(l[1:], map[string]*string{"id": teks("7")}); sebagaiGalat(err).Status != 409 {
		t.Errorf("tabel tanpa kunci utama harus ditolak: %v", err)
	}
	// Isian JSON.
	m, err := uraiObjek("nilai", `{"a": "x", "b": 12.50, "c": true, "d": null, "e": 9007199254740993}`, true)
	if err != nil || *m["a"] != "x" || *m["b"] != "12.50" || *m["c"] != "1" || m["d"] != nil || *m["e"] != "9007199254740993" {
		t.Errorf("%v %v", err, m)
	}
	for _, s := range []string{`[1]`, `{"a": [1]}`, `{"a": {"b": 1}}`, `"x"`, `null`, `{"a": "x\u0000"}`} {
		if _, err := uraiObjek("nilai", s, true); err == nil {
			t.Errorf("%s lolos", s)
		}
	}
	if _, err := uraiObjek("kunci", `{"id": null}`, false); err == nil {
		t.Error("kunci null lolos")
	}
	// Teks panjang di daftar dipotong di batas huruf dan dicatat.
	panjang, pendek := strings.Repeat("é", hurufSel+1), strings.Repeat("é", hurufSel)
	h := &HasilSQL{Baris: [][]*string{{&panjang, &pendek, nil}}}
	if tandaiPanjang(h); *h.Baris[0][0] != pendek+"…" || *h.Baris[0][1] != pendek || len(h.Dipotong) != 1 || h.Dipotong[0] != [2]int{0, 0} {
		t.Errorf("%v", h.Dipotong)
	}
}

func TestDBM(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	// Tanpa plugin, operasinya tidak ada: ditolak dan tidak tampak di MCP maupun daftar operasi.
	if r, isi := u.web("GET", "/api/v1/dbm/blog/tabel", nil); r.StatusCode != 409 || !strings.Contains(isi, "plugin") {
		t.Fatalf("%d %s", r.StatusCode, isi)
	}
	if _, isi := u.web("GET", "/api/v1/operasi", nil); strings.Contains(isi, "dbm_") {
		t.Error("operasi dbm tampak sebelum plugin dipasang")
	}
	if x := u.selesai("POST", "/api/v1/plugin/azzrdbmanager", nil); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	if _, isi := u.web("GET", "/api/v1/saya", nil); !strings.Contains(isi, `"halaman":["dbm"]`) {
		t.Errorf("%s", isi)
	}
	_, isi := u.web("GET", "/api/v1/dbm/blog/tabel", nil)
	l := urai(t, isi)["tabel"].([]any)
	if len(l) != 3 || l[0].(map[string]any)["nama"] != "pelanggan" || l[0].(map[string]any)["baris"] != 137.0 {
		t.Fatalf("%s", isi)
	}
	_, isi = u.web("GET", "/api/v1/dbm/blog/tabel/pesanan", nil)
	s := urai(t, isi)
	if k := s["kolom"].([]any); len(k) != 5 || k[4].(map[string]any)["biner"] != true || k[2].(map[string]any)["bawaan"] != "0.00" || k[0].(map[string]any)["bawaan"] != nil || s["kunci"].([]any)[0] != "id" || !strings.Contains(s["buat"].(string), "CREATE TABLE `pesanan`") || len(s["indeks"].([]any)) != 2 {
		t.Errorf("%s", isi)
	}
	// Halaman demi halaman, tanpa menghitung seluruh baris.
	_, isi = u.web("GET", "/api/v1/dbm/blog/tabel/pelanggan/baris?jumlah=50&mulai=100", nil)
	b := urai(t, isi)
	if n := len(b["baris"].([]any)); n != 37 || b["lagi"] != false || b["baris"].([]any)[0].([]any)[0] != "101" || b["baris"].([]any)[1].([]any)[3] != nil {
		t.Errorf("%d %v", n, b["lagi"])
	}
	_, isi = u.web("GET", "/api/v1/dbm/blog/tabel/pelanggan/baris?jumlah=10", nil)
	if b = urai(t, isi); len(b["baris"].([]any)) != 10 || b["lagi"] != true || len(b["dipotong"].([]any)) == 0 {
		t.Errorf("%s", isi)
	}
	kunci := func(v any) string { x, _ := json.Marshal(v); return string(x) }
	r, isi := u.web("GET", "/api/v1/dbm/blog/tabel/pelanggan/satu?kunci="+strings.ReplaceAll(kunci(map[string]any{"id": 5}), `"`, "%22"), nil)
	if r.StatusCode != 200 || urai(t, isi)["nilai"].([]any)[0] != "5" {
		t.Errorf("%d %s", r.StatusCode, isi)
	}
	r, isi = u.web("POST", "/api/v1/dbm/blog/tabel/pelanggan/baris", map[string]any{"kunci": kunci(map[string]any{"id": 5}), "nilai": kunci(map[string]any{"nama": "Sari Baru", "catatan": nil})})
	if r.StatusCode != 200 || urai(t, isi)["pesan"] != "Baris disimpan" {
		t.Errorf("%d %s", r.StatusCode, isi)
	}
	if r, isi = u.web("POST", "/api/v1/dbm/blog/tabel/pelanggan/baris", map[string]any{"nilai": kunci(map[string]any{"nama": "Baru"})}); r.StatusCode != 200 || urai(t, isi)["pesan"] != "Baris ditambahkan" {
		t.Errorf("%d %s", r.StatusCode, isi)
	}
	if r, isi = u.web("DELETE", "/api/v1/dbm/blog/tabel/pelanggan/baris", map[string]any{"kunci": kunci(map[string]any{"id": 5})}); r.StatusCode != 200 {
		t.Errorf("%d %s", r.StatusCode, isi)
	}
	if r, isi = u.web("POST", "/api/v1/dbm/blog/sql", map[string]any{"sql": "SELECT * FROM `pesanan`;\n", "jumlah": 5}); r.StatusCode != 200 || len(urai(t, isi)["baris"].([]any)) != 5 || urai(t, isi)["lagi"] != true || urai(t, isi)["kolom"].([]any)[2] != "total" {
		t.Errorf("%d %s", r.StatusCode, isi)
	}
	for _, x := range []struct {
		metode, jalur string
		isi           map[string]any
		mau           int
	}{
		{"GET", "/api/v1/dbm/mysql/tabel", nil, 400},
		{"GET", "/api/v1/dbm/hantu/tabel", nil, 404},
		{"GET", "/api/v1/dbm/blog/tabel/hantu", nil, 404},
		{"GET", "/api/v1/dbm/blog/tabel?server=tidak-ada", nil, 404},
		{"GET", "/api/v1/dbm/blog/tabel/pelanggan/baris?urut=hantu", nil, 400},
		{"GET", "/api/v1/dbm/blog/tabel/pelanggan/baris?jumlah=5000", nil, 400},
		{"GET", "/api/v1/dbm/blog/tabel/pelanggan/baris?kolom=nama&cara=mirip", nil, 400},
		{"GET", "/api/v1/dbm/blog/tabel/pelanggan/satu", nil, 400},
		{"POST", "/api/v1/dbm/blog/tabel/pelanggan/baris", map[string]any{"kunci": `{"nama": "x"}`, "nilai": `{"kota": "y"}`}, 400},
		{"POST", "/api/v1/dbm/blog/tabel/pesanan/baris", map[string]any{"kunci": `{"id": 1}`, "nilai": `{"nota": "y"}`}, 400},
		{"POST", "/api/v1/dbm/blog/tabel/pelanggan/baris", map[string]any{"kunci": `{"id": 1}`, "nilai": `bukan json`}, 400},
		{"DELETE", "/api/v1/dbm/blog/tabel/pelanggan/baris", nil, 400},
		{"POST", "/api/v1/dbm/blog/sql", map[string]any{"sql": " ; "}, 400},
	} {
		if r, isi := u.web(x.metode, x.jalur, x.isi); r.StatusCode != x.mau {
			t.Errorf("%s %s %v: %d %s, mau %d", x.metode, x.jalur, x.isi, r.StatusCode, isi, x.mau)
		}
	}
	// Izin: baca hanya struktur, kelola boleh melihat isi dan menyimpan, hapus dan SQL butuh izin penuh.
	for _, x := range []struct {
		izin, metode, jalur string
		isi                 map[string]any
		mau                 int
	}{
		{"baca", "GET", "/api/v1/dbm/blog/tabel/pelanggan", nil, 200},
		{"baca", "GET", "/api/v1/dbm/blog/tabel/pelanggan/baris", nil, 403},
		{"kelola", "GET", "/api/v1/dbm/blog/tabel/pelanggan/baris", nil, 200},
		{"kelola", "DELETE", "/api/v1/dbm/blog/tabel/pelanggan/baris", map[string]any{"kunci": `{"id": 1}`}, 403},
		{"kelola", "POST", "/api/v1/dbm/blog/sql", map[string]any{"sql": "SELECT 1"}, 403},
		{"penuh", "POST", "/api/v1/dbm/blog/sql", map[string]any{"sql": "SELECT 1"}, 200},
	} {
		if r, isi := u.api(x.izin, x.metode, x.jalur, x.isi); r.StatusCode != x.mau {
			t.Errorf("%s %s %s: %d %s, mau %d", x.izin, x.metode, x.jalur, r.StatusCode, isi, x.mau)
		}
	}
	// Isi baris tidak ikut tercatat di riwayat, tetapi perintah SQL tercatat.
	_, isi = u.web("GET", "/api/v1/riwayat", nil)
	if strings.Contains(isi, "Sari Baru") || !strings.Contains(isi, "SELECT * FROM") {
		t.Errorf("riwayat: %s", isi)
	}
	// Bagian Database dimatikan: operasinya ikut tertutup.
	if x := u.selesai("PUT", "/api/v1/plugin/azzrdbmanager/aktif", map[string]any{"aktif": false}); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	if r, _ := u.web("GET", "/api/v1/dbm/blog/tabel", nil); r.StatusCode != 409 {
		t.Errorf("plugin mati, operasinya masih terbuka: %d", r.StatusCode)
	}
}

func TestAkunDBM(t *testing.T) {
	t.Parallel()
	if x, hak := tingkatDari(strings.Repeat("Y", len(hakDB))); x != "penuh" || hak != nil {
		t.Errorf("penuh: %s %v", x, hak)
	}
	if x, _ := tingkatDari("YYYY" + strings.Repeat("N", 14)); x != "tulis" {
		t.Errorf("tulis: %s", x)
	}
	if x, _ := tingkatDari("Y" + strings.Repeat("N", 17)); x != "baca" {
		t.Errorf("baca: %s", x)
	}
	if x, hak := tingkatDari("YNNNY" + strings.Repeat("N", 13)); x != "khusus" || strings.Join(hak, ",") != "SELECT,CREATE" {
		t.Errorf("khusus: %s %v", x, hak)
	}
	penuh, baca := strings.Repeat("Y", len(hakDB)), "Y"+strings.Repeat("N", 17)
	l := susunAkun([][]string{{"kasir", "127.0.0.1", "1", ""}, {"kasir", "localhost", "1", ""}, {"lapor", "%", "1", ""}, {"root", "localhost", "0", "SELECT,SUPER"}, {"tamu", "192.0.2.%", "1", ""}, {"beda", "localhost", "1", ""}, {"beda", "127.0.0.1", "1", ""}},
		[][]string{{"kasir", "127.0.0.1", `toko\_lama`, penuh}, {"kasir", "localhost", `toko\_lama`, penuh}, {"lapor", "%", "blog", baca}, {"beda", "localhost", "blog", baca}, {"beda", "127.0.0.1", "blog", penuh}, {"hantu", "%", "blog", baca}})
	cari := func(n string) AkunDB {
		for _, a := range l {
			if a.Nama == n {
				return a
			}
		}
		t.Fatalf("%s tidak ada", n)
		return AkunDB{}
	}
	if a := cari("kasir"); !a.Kelola || a.Jaringan || len(a.Asal) != 2 || len(a.Izin) != 1 || a.Izin[0].DB != "toko_lama" || a.Izin[0].Tingkat != "penuh" {
		t.Errorf("kasir: %+v", a)
	}
	if a := cari("lapor"); !a.Kelola || !a.Jaringan || a.Izin[0].Tingkat != "baca" {
		t.Errorf("lapor: %+v", a)
	}
	if a := cari("root"); a.Kelola || a.Bersandi || len(a.Global) != 2 {
		t.Errorf("root: %+v", a)
	}
	if a := cari("tamu"); a.Kelola {
		t.Errorf("asal yang tidak dibuat panel bisa dikelola: %+v", a)
	}
	if a := cari("beda"); a.Izin[0].Tingkat != "khusus" || len(a.Izin[0].Hak) != len(hakDB) {
		t.Errorf("izin yang berbeda antar-asal: %+v", a)
	}
	if len(l) != 5 {
		t.Errorf("jumlah akun: %d", len(l))
	}
	if _, err := akunKelola(l, "root"); statusGalat(err) != 400 {
		t.Errorf("root: %v", err)
	}
	if _, err := akunKelola(l, "tamu"); statusGalat(err) != 409 {
		t.Errorf("tamu: %v", err)
	}
	if _, err := akunKelola(l, "tidak_ada"); statusGalat(err) != 404 {
		t.Errorf("tidak ada: %v", err)
	}
	q := sqlBeriIzin("kasir", "localhost", "toko_lama", `toko\_lama`, "tulis")
	if len(q) != 2 || q[0] != "REVOKE ALL PRIVILEGES ON `toko\\_lama`.* FROM 'kasir'@'localhost'" || q[1] != "GRANT SELECT, INSERT, UPDATE, DELETE ON `toko\\_lama`.* TO 'kasir'@'localhost'" {
		t.Errorf("%q", q)
	}
	if q := sqlBeriIzin("kasir", "%", "blog", "", "penuh"); len(q) != 1 || q[0] != "GRANT ALL PRIVILEGES ON `blog`.* TO 'kasir'@'%'" {
		t.Errorf("%q", q)
	}
	if q := sqlBeriIzin("kasir", "%", "blog", "", "cabut"); len(q) != 0 {
		t.Errorf("%q", q)
	}

	u := buatUji(t)
	if x := u.selesai("POST", "/api/v1/plugin/azzrdbmanager", nil); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	akun := func(n string) map[string]any {
		_, isi := u.web("GET", "/api/v1/dbm-akun", nil)
		for _, a := range urai(t, isi)["akun"].([]any) {
			if a.(map[string]any)["nama"] == n {
				return a.(map[string]any)
			}
		}
		return nil
	}
	if a := akun("root"); a == nil || a["kelola"] != false {
		t.Errorf("root: %v", a)
	}
	r, isi := u.web("POST", "/api/v1/dbm-akun", map[string]any{"nama": "uji_lapor"})
	if x := urai(t, isi); r.StatusCode != 200 || len(x["sandi"].(string)) != 20 || x["pengguna"] != "uji_lapor" {
		t.Fatalf("%d %s", r.StatusCode, isi)
	}
	if r, _ := u.web("POST", "/api/v1/dbm-akun", map[string]any{"nama": "uji_lapor"}); r.StatusCode != 409 {
		t.Errorf("nama kembar: %d", r.StatusCode)
	}
	for nama, kode := range map[string]int{"root": 400, "Kasir": 400, "a'b": 400} {
		if r, _ := u.web("POST", "/api/v1/dbm-akun", map[string]any{"nama": nama}); r.StatusCode != kode {
			t.Errorf("nama %q: %d", nama, r.StatusCode)
		}
	}
	if a := akun("uji_lapor"); a == nil || a["kelola"] != true || len(a["izin"].([]any)) != 0 {
		t.Fatalf("%v", a)
	}
	if r, isi := u.web("PUT", "/api/v1/dbm-akun/uji_lapor/izin", map[string]any{"db": "blog", "tingkat": "baca"}); r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, isi)
	}
	if z := akun("uji_lapor")["izin"].([]any); len(z) != 1 || z[0].(map[string]any)["tingkat"] != "baca" || z[0].(map[string]any)["db"] != "blog" {
		t.Errorf("%v", z)
	}
	for _, x := range []struct {
		jalur string
		isi   map[string]any
		kode  int
	}{{"uji_lapor", map[string]any{"db": "tidak_ada", "tingkat": "baca"}, 404}, {"uji_lapor", map[string]any{"db": "blog", "tingkat": "semua"}, 400}, {"uji_lapor", map[string]any{"db": "mysql", "tingkat": "baca"}, 400},
		{"root", map[string]any{"db": "blog", "tingkat": "baca"}, 400}, {"hantu", map[string]any{"db": "blog", "tingkat": "baca"}, 404}} {
		if r, isi := u.web("PUT", "/api/v1/dbm-akun/"+x.jalur+"/izin", x.isi); r.StatusCode != x.kode {
			t.Errorf("%s %v: %d %s", x.jalur, x.isi, r.StatusCode, isi)
		}
	}
	if r, _ := u.web("PUT", "/api/v1/dbm-akun/uji_lapor/izin", map[string]any{"db": "blog", "tingkat": "cabut"}); r.StatusCode != 200 || len(akun("uji_lapor")["izin"].([]any)) != 0 {
		t.Errorf("cabut: %d", r.StatusCode)
	}
	// Token kelola boleh melihat, tetapi tidak membuat, mengatur izin, atau menghapus.
	if r, _ := u.api("kelola", "GET", "/api/v1/dbm-akun", nil); r.StatusCode != 200 {
		t.Errorf("lihat: %d", r.StatusCode)
	}
	if r, _ := u.api("kelola", "DELETE", "/api/v1/dbm-akun/uji_lapor", nil); r.StatusCode != 403 {
		t.Errorf("hapus dengan izin kelola: %d", r.StatusCode)
	}
	if r, _ := u.api("kelola", "PUT", "/api/v1/dbm-akun/uji_lapor/izin", map[string]any{"db": "blog", "tingkat": "penuh"}); r.StatusCode != 403 {
		t.Errorf("izin dengan izin kelola: %d", r.StatusCode)
	}
	if r, _ := u.web("DELETE", "/api/v1/dbm-akun/uji_lapor", nil); r.StatusCode != 200 || akun("uji_lapor") != nil {
		t.Errorf("hapus: %d", r.StatusCode)
	}
	if r, _ := u.web("POST", "/api/v1/dbm-akun", map[string]any{"nama": "uji_riwayat", "sandi": "RahasiaUji-12345", "jaringan": true}); r.StatusCode != 200 || akun("uji_riwayat")["jaringan"] != true {
		t.Errorf("buat dengan sandi sendiri: %d", r.StatusCode)
	}
	if _, isi := u.web("GET", "/api/v1/riwayat?jumlah=20", nil); strings.Contains(isi, "RahasiaUji-12345") || !strings.Contains(isi, "uji_riwayat") {
		t.Errorf("riwayat: %s", isi)
	}
}
