package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// AzzrDbManager: melihat dan mengubah isi database dari halaman panel, tanpa Adminer atau program lain.
// Bentuknya plugin jenis halaman (lihat halaman.go), jadi tidak ada proses, container, atau PHP yang berjalan:
// panel bertanya langsung ke MariaDB lewat soketnya hanya saat halamannya dibuka atau tombolnya ditekan.
//
// Yang menjaga RAM dan CPU tetap kecil:
//   - jawaban MariaDB dibaca mengalir. Sel yang panjang dipotong saat dibaca dan sisanya dilewati, jadi panel
//     tidak pernah memegang satu baris utuh, apalagi seluruh hasil;
//   - jumlah baris dan ukuran jawaban dibatasi. Begitu batasnya tercapai sambungan ditutup, dan MariaDB berhenti mengirim;
//   - daftar baris meminta potongan teks saja (LEFT) dan tidak pernah menghitung seluruh baris (COUNT), yang lambat di tabel besar;
//   - tiap perintah dibatasi 30 detik di sisi MariaDB, jadi perintah yang salah tulis tidak memanaskan STB.

const (
	hurufSel       = 300       // huruf tiap sel di daftar baris. Isi utuhnya diambil saat barisnya dibuka
	maksBarisDBM   = 500       // baris terbanyak sekali ambil
	maksJawabanDBM = 1 << 20   // ukuran jawaban terbesar yang dipegang panel untuk daftar dan konsol SQL
	maksSelUtuh    = 256 << 10 // isi satu sel yang masih boleh disunting dari panel
	maksSQL        = 256 << 10
	detikSQL       = 30
)

func init() {
	daftarHalaman("dbm", "database", func(p *Panel) []*Operasi { return append(p.opsDBM(), p.opsAkunDBM()...) })
}

// batasSQL membatasi yang dipegang panel dari satu jawaban: jumlah baris, byte tiap sel, dan byte seluruhnya.
type batasSQL struct{ baris, sel, total int }

// HasilSQL adalah jawaban satu perintah SQL yang sudah dibatasi.
type HasilSQL struct {
	Kolom    []string    `json:"kolom"`
	Baris    [][]*string `json:"baris"`              // null berarti NULL
	Lagi     bool        `json:"lagi"`               // masih ada baris yang tidak diambil
	Dipotong [][2]int    `json:"dipotong,omitempty"` // [baris, kolom] sel yang isinya tidak utuh
	Berubah  uint64      `json:"berubah"`            // baris yang berubah, untuk perintah yang mengubah
	IDBaru   uint64      `json:"id_baru,omitempty"`
}

// penanya menjalankan satu perintah SQL di satu database. Yang asli mariaDB, yang tiruan ada di mode demo.
type penanya interface {
	Tanya(ctx context.Context, db string, b batasSQL, q string) (*HasilSQL, error)
}

// ---- membaca jawaban MariaDB dengan batas ----

// namaKolom mengambil nama kolom dari paket keterangan kolom: isian kelima setelah katalog, skema, tabel, dan tabel asal.
func namaKolom(b []byte, urutan int) string {
	for i := 0; i < 4; i++ {
		n, sisa, ada := panjang(b)
		if !ada || uint64(len(sisa)) < n {
			return fmt.Sprintf("kolom_%d", urutan+1)
		}
		b = sisa[n:]
	}
	n, sisa, ada := panjang(b)
	if !ada || uint64(len(sisa)) < n || !utf8.Valid(sisa[:n]) {
		return fmt.Sprintf("kolom_%d", urutan+1)
	}
	return string(sisa[:n])
}

// teksSel mengubah isi sel menjadi teks yang aman ditampilkan. Isi yang bukan teks ditulis sebagai heksadesimal.
func teksSel(b []byte, dipotong bool) (string, bool) {
	if dipotong { // potongannya bisa jatuh di tengah satu huruf
		for i := 1; i < utf8.UTFMax && i <= len(b) && !utf8.Valid(b); i++ {
			if utf8.Valid(b[:len(b)-i]) {
				b = b[:len(b)-i]
			}
		}
	}
	if utf8.Valid(b) {
		return string(b), dipotong
	}
	if len(b) > 64 {
		b, dipotong = b[:64], true
	}
	return "0x" + hex.EncodeToString(b), dipotong
}

// barisBatas membaca satu baris jawaban langsung dari sambungan. Tiap sel hanya diambil sampai batasnya dan
// sisanya dilewati tanpa disimpan, jadi satu sel berukuran belasan MB tidak ikut masuk ke RAM panel.
func (k *klienDB) barisBatas(kolom, sel int) (baris []*string, potong []int, ukuran int, akhir bool, err error) {
	var h [4]byte
	if _, err = io.ReadFull(k.r, h[:]); err != nil {
		return
	}
	sisa := int(h[0]) | int(h[1])<<8 | int(h[2])<<16
	k.seq = h[3] + 1
	terpotong := errors.New("jawaban MariaDB terpotong")
	if sisa == maksPaketDB {
		return nil, nil, 0, false, errors.New("satu baris jawaban lebih dari 16 MB, terlalu besar untuk ditampilkan")
	}
	awal, err := k.r.Peek(1)
	if err != nil || sisa == 0 {
		return nil, nil, 0, false, errorPertama(err, terpotong)
	}
	if awal[0] == 0xfe && sisa < 9 {
		_, err = k.r.Discard(sisa)
		return nil, nil, 0, true, err
	}
	ambil := func(n int) ([]byte, error) {
		if n > sisa {
			return nil, terpotong
		}
		b := make([]byte, n)
		sisa -= n
		_, err := io.ReadFull(k.r, b)
		return b, err
	}
	if awal[0] == 0xff {
		b, err := ambil(sisa)
		if err != nil {
			return nil, nil, 0, false, err
		}
		return nil, nil, 0, false, uraiGalatSQL(b, true)
	}
	baris = make([]*string, kolom)
	for i := range baris {
		t, err := ambil(1)
		if err != nil {
			return nil, nil, 0, false, err
		}
		n, lebar := uint64(t[0]), 0
		switch t[0] {
		case 0xfb:
			continue
		case 0xfc:
			lebar = 2
		case 0xfd:
			lebar = 3
		case 0xfe:
			lebar = 8
		}
		if lebar > 0 {
			x, err := ambil(lebar)
			if err != nil {
				return nil, nil, 0, false, err
			}
			n = 0
			for j := lebar - 1; j >= 0; j-- {
				n = n<<8 | uint64(x[j])
			}
		}
		if n > uint64(sisa) {
			return nil, nil, 0, false, terpotong
		}
		b, err := ambil(min(int(n), sel))
		if err != nil {
			return nil, nil, 0, false, err
		}
		lewat := int(n) - len(b)
		if lewat > 0 {
			if _, err := k.r.Discard(lewat); err != nil {
				return nil, nil, 0, false, err
			}
			sisa -= lewat
		}
		s, cacat := teksSel(b, lewat > 0)
		if baris[i], ukuran = &s, ukuran+len(s); cacat {
			potong = append(potong, i)
		}
	}
	_, err = k.r.Discard(sisa)
	return baris, potong, ukuran, false, err
}

// tanyaBatas menjalankan satu perintah dan berhenti membaca begitu batasnya tercapai.
// Setelah itu sambungannya tidak boleh dipakai lagi dan harus ditutup.
func (k *klienDB) tanyaBatas(q string, b batasSQL) (*HasilSQL, error) {
	k.seq = 0
	if err := k.kirim(append([]byte{3}, q...)); err != nil {
		return nil, err
	}
	p, err := k.baca()
	if err != nil {
		return nil, err
	}
	if len(p) == 0 {
		return nil, errors.New("jawaban MariaDB kosong")
	}
	h := &HasilSQL{Kolom: []string{}, Baris: [][]*string{}}
	switch p[0] {
	case 0x00:
		n, sisa, _ := panjang(p[1:])
		h.Berubah = n
		h.IDBaru, _, _ = panjang(sisa)
		return h, nil
	case 0xff:
		return nil, uraiGalatSQL(p, true)
	case 0xfb:
		return nil, errors.New("MariaDB meminta berkas dari panel, ditolak")
	}
	kolom, _, _ := panjang(p)
	if kolom == 0 || kolom > 4096 {
		return nil, errors.New("jumlah kolom jawaban MariaDB tidak masuk akal")
	}
	for i := 0; i < int(kolom); i++ {
		if p, err = k.baca(); err != nil {
			return nil, err
		}
		h.Kolom = append(h.Kolom, namaKolom(p, i))
	}
	if _, err = k.baca(); err != nil { // penutup keterangan kolom
		return nil, err
	}
	total := 0
	for {
		baris, potong, ukuran, akhir, err := k.barisBatas(int(kolom), b.sel)
		if err != nil {
			return nil, err
		}
		if akhir {
			return h, nil
		}
		if len(h.Baris) >= b.baris || total+ukuran > b.total && len(h.Baris) > 0 {
			h.Lagi = true
			return h, nil
		}
		for _, i := range potong {
			h.Dipotong = append(h.Dipotong, [2]int{len(h.Baris), i})
		}
		h.Baris, total = append(h.Baris, baris), total+ukuran
	}
}

func (m mariaDB) Tanya(ctx context.Context, db string, b batasSQL, q string) (*HasilSQL, error) {
	ctx, batal := context.WithTimeout(ctx, (detikSQL+10)*time.Second)
	defer batal()
	k, err := sambungDB(ctx, m.soket)
	if err != nil {
		if op := (*net.OpError)(nil); errors.As(err, &op) && op.Op == "dial" {
			return nil, galat(503, "MariaDB belum jalan. Nyalakan dulu di halaman Database, bagian Server")
		}
		return nil, galat(502, "%v", err)
	}
	defer k.tutup()
	if db != "" {
		if _, err := k.tanya("USE " + kutipNama(db)); err != nil {
			if g := (*galatSQL)(nil); errors.As(err, &g) && g.Kode == 1049 {
				return nil, galat(404, "database %s tidak ada", db)
			}
			return nil, galat(502, "%v", err)
		}
	}
	// Batas waktu dijaga MariaDB sendiri, jadi perintah yang berat berhenti walau panel sudah tidak menunggu.
	_, _ = k.tanya(fmt.Sprintf("SET SESSION max_statement_time=%d", detikSQL))
	h, err := k.tanyaBatas(q, b)
	if g := (*galatSQL)(nil); errors.As(err, &g) {
		if g.Kode == 1969 {
			return nil, galat(504, "perintah dihentikan karena berjalan lebih dari %d detik. Persempit dengan WHERE atau LIMIT", detikSQL)
		}
		return nil, galat(400, "%v", err) // penolakan MariaDB: salah tulis, tabel tidak ada, dan sejenisnya
	}
	if e := net.Error(nil); errors.As(err, &e) && e.Timeout() {
		return nil, galat(504, "MariaDB tidak menjawab dalam %d detik", detikSQL+10)
	}
	if err != nil {
		return nil, galat(502, "%v", err)
	}
	return h, nil
}

// ---- menyusun perintah ----

// kutipNama membungkus nama database, tabel, atau kolom. Tanda petik terbalik di dalamnya digandakan, jadi nama tidak bisa keluar dari kutipannya.
func kutipNama(s string) string { return "`" + strings.ReplaceAll(s, "`", "``") + "`" }

func teksSQL(s string) string { return "'" + kutipSQL.Replace(s) + "'" }

var (
	polaTabel   = regexp.MustCompile("^[^`]{1,64}$")
	kutipLIKE   = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	jenisBiner  = []string{"binary", "varbinary", "tinyblob", "blob", "mediumblob", "longblob", "geometry", "point", "linestring", "polygon", "multipoint", "multilinestring", "multipolygon", "geometrycollection", "vector"}
	jenisTeks   = []string{"char", "varchar", "tinytext", "text", "mediumtext", "longtext", "json", "enum", "set"}
	caraSaring  = []string{"sama", "beda", "berisi", "awal", "lebih", "kurang", "kosong", "terisi"}
	tandaSaring = map[string]string{"sama": "=", "beda": "<>", "lebih": ">", "kurang": "<"}
)

// TabelDB adalah satu tabel atau view di sebuah database.
type TabelDB struct {
	Nama   string `json:"nama"`
	View   bool   `json:"view"`
	Mesin  string `json:"mesin"`
	Baris  int64  `json:"baris"` // perkiraan MariaDB, bukan hitungan pasti
	Ukuran int64  `json:"ukuran"`
	Kolasi string `json:"kolasi"`
	Ket    string `json:"ket"`
}

type KolomTabel struct {
	Nama     string  `json:"nama"`
	Jenis    string  `json:"jenis"` // seperti yang ditulis MariaDB, misalnya varchar(120) atau int(11) unsigned
	Kosong   bool    `json:"boleh_kosong"`
	Bawaan   *string `json:"bawaan"`
	Kunci    string  `json:"kunci"`    // PRI, UNI, MUL, atau kosong
	Tambahan string  `json:"tambahan"` // misalnya auto_increment
	Ket      string  `json:"ket"`
	Biner    bool    `json:"biner"` // isinya bukan teks: hanya ditampilkan sebagian sebagai heksadesimal dan tidak bisa diubah dari panel
	dasar    string
}

type IndeksTabel struct {
	Nama  string   `json:"nama"`
	Unik  bool     `json:"unik"`
	Kolom []string `json:"kolom"`
}

func sel(b []*string, i int) string {
	if i < len(b) && b[i] != nil {
		return *b[i]
	}
	return ""
}

var batasDaftar = batasSQL{baris: 2000, sel: 2048, total: maksJawabanDBM}

func tabelDB(ctx context.Context, t penanya, db string) ([]TabelDB, error) {
	h, err := t.Tanya(ctx, db, batasDaftar, "SELECT table_name, table_type, engine, table_rows, data_length+index_length, table_collation, table_comment FROM information_schema.tables WHERE table_schema="+teksSQL(db)+" ORDER BY table_name")
	if err != nil {
		return nil, err
	}
	out := make([]TabelDB, 0, len(h.Baris))
	for _, b := range h.Baris {
		x := TabelDB{Nama: sel(b, 0), View: sel(b, 1) != "BASE TABLE", Mesin: sel(b, 2), Kolasi: sel(b, 5), Ket: sel(b, 6)}
		x.Baris, _ = strconv.ParseInt(sel(b, 3), 10, 64)
		x.Ukuran, _ = strconv.ParseInt(sel(b, 4), 10, 64)
		if x.View {
			x.Ket = "" // MariaDB mengisi keterangan view dengan kata VIEW
		}
		out = append(out, x)
	}
	return out, nil
}

func kolomTabel(ctx context.Context, t penanya, db, tabel string) ([]KolomTabel, error) {
	h, err := t.Tanya(ctx, db, batasDaftar, "SELECT column_name, column_type, is_nullable, column_default, column_key, extra, column_comment, data_type FROM information_schema.columns WHERE table_schema="+teksSQL(db)+" AND table_name="+teksSQL(tabel)+" ORDER BY ordinal_position")
	if err != nil {
		return nil, err
	}
	if len(h.Baris) == 0 {
		return nil, galat(404, "tabel %s tidak ada di database %s", potong(tabel, 64), db)
	}
	out := make([]KolomTabel, 0, len(h.Baris))
	for _, b := range h.Baris {
		k := KolomTabel{Nama: sel(b, 0), Jenis: sel(b, 1), Kosong: sel(b, 2) == "YES", Kunci: sel(b, 4), Tambahan: sel(b, 5), Ket: sel(b, 6), dasar: strings.ToLower(sel(b, 7))}
		if len(b) > 3 && b[3] != nil && *b[3] != "NULL" {
			k.Bawaan = b[3]
		}
		k.Biner = slices.Contains(jenisBiner, k.dasar)
		out = append(out, k)
	}
	return out, nil
}

func cariKolom(l []KolomTabel, nama string) *KolomTabel {
	if i := slices.IndexFunc(l, func(k KolomTabel) bool { return k.Nama == nama }); i >= 0 {
		return &l[i]
	}
	return nil
}

func kunciUtama(l []KolomTabel) []string {
	out := []string{}
	for _, k := range l {
		if k.Kunci == "PRI" {
			out = append(out, k.Nama)
		}
	}
	return out
}

// pilihKolom menyusun daftar kolom untuk SELECT. Dengan potong > 0, teks hanya diminta sepanjang itu
// ditambah satu huruf untuk menandai bahwa aslinya lebih panjang, jadi isi yang besar tidak dikirim MariaDB sama sekali.
func pilihKolom(l []KolomTabel, potong int) string {
	out := make([]string, len(l))
	for i, k := range l {
		n := kutipNama(k.Nama)
		switch {
		case k.Biner:
			out[i] = "CONCAT('0x',HEX(LEFT(" + n + ",24)),IF(LENGTH(" + n + ")>24,'…',''))"
		case k.dasar == "bit":
			out[i] = n + "+0"
		case potong > 0 && slices.Contains(jenisTeks, k.dasar):
			out[i] = fmt.Sprintf("LEFT(%s,%d)", n, potong+1)
		default:
			out[i] = n
		}
	}
	return strings.Join(out, ",")
}

// SaringBaris menentukan baris mana yang diambil dari sebuah tabel.
type SaringBaris struct {
	Mulai, Jumlah      int
	Urut               string
	Turun              bool
	Kolom, Cara, Nilai string
}

func sqlSaring(l []KolomTabel, s SaringBaris) (string, error) {
	if s.Kolom == "" {
		return "", nil
	}
	k := cariKolom(l, s.Kolom)
	if k == nil {
		return "", galat(400, "kolom %q tidak ada di tabel ini", potong(s.Kolom, 64))
	}
	n := kutipNama(k.Nama)
	switch s.Cara {
	case "kosong":
		return " WHERE " + n + " IS NULL", nil
	case "terisi":
		return " WHERE " + n + " IS NOT NULL", nil
	}
	if k.Biner {
		return "", galat(400, "kolom %s berisi data biner, jadi hanya bisa disaring dengan kosong atau terisi", k.Nama)
	}
	switch s.Cara {
	case "berisi":
		return " WHERE " + n + " LIKE " + teksSQL("%"+kutipLIKE.Replace(s.Nilai)+"%"), nil
	case "awal":
		return " WHERE " + n + " LIKE " + teksSQL(kutipLIKE.Replace(s.Nilai)+"%"), nil
	}
	return " WHERE " + n + " " + tandaSaring[s.Cara] + " " + teksSQL(s.Nilai), nil
}

func sqlBaris(tabel string, l []KolomTabel, s SaringBaris) (string, error) {
	q := "SELECT " + pilihKolom(l, hurufSel) + " FROM " + kutipNama(tabel)
	saring, err := sqlSaring(l, s)
	if err != nil {
		return "", err
	}
	q += saring
	if s.Urut != "" {
		k := cariKolom(l, s.Urut)
		if k == nil {
			return "", galat(400, "kolom %q tidak ada di tabel ini", potong(s.Urut, 64))
		}
		if q += " ORDER BY " + kutipNama(k.Nama); s.Turun {
			q += " DESC"
		}
	}
	// Satu baris lebih, untuk tahu apakah masih ada halaman berikutnya tanpa menghitung seluruh tabel.
	return q + fmt.Sprintf(" LIMIT %d OFFSET %d", s.Jumlah+1, s.Mulai), nil
}

// uraiObjek membaca isian berbentuk objek JSON, misalnya {"id": 7, "nama": "Sari", "catatan": null}.
func uraiObjek(nama, s string, bolehNull bool) (map[string]*string, error) {
	out := map[string]*string{}
	if strings.TrimSpace(s) == "" {
		return out, nil
	}
	var m map[string]any
	d := json.NewDecoder(strings.NewReader(s))
	d.UseNumber()
	if err := d.Decode(&m); err != nil || m == nil {
		return nil, galat(400, `%s harus berupa objek JSON, misalnya {"id": 7}`, nama)
	}
	if len(m) > 256 {
		return nil, galat(400, "%s paling banyak 256 kolom", nama)
	}
	for k, v := range m {
		var t string
		switch x := v.(type) {
		case nil:
			if !bolehNull {
				return nil, galat(400, "nilai %s di %s tidak boleh null", potong(k, 64), nama)
			}
			out[k] = nil
			continue
		case string:
			t = x
		case json.Number:
			t = x.String()
		case bool:
			t = map[bool]string{true: "1", false: "0"}[x]
		default:
			return nil, galat(400, "nilai %s di %s harus teks, angka, true, false, atau null", potong(k, 64), nama)
		}
		if strings.ContainsRune(t, 0) {
			return nil, galat(400, "nilai %s di %s berisi karakter yang tidak sah", potong(k, 64), nama)
		}
		out[k] = &t
	}
	return out, nil
}

// sqlKunci menyusun syarat yang menunjuk tepat satu baris lewat kunci utamanya.
func sqlKunci(l []KolomTabel, kunci map[string]*string) (string, error) {
	utama := kunciUtama(l)
	if len(utama) == 0 {
		return "", galat(409, "tabel ini tidak punya kunci utama, jadi satu barisnya tidak bisa ditunjuk dengan pasti. Ubah lewat konsol SQL")
	}
	if len(kunci) != len(utama) {
		return "", galat(400, "kunci harus berisi tepat kolom kunci utama: %s", strings.Join(utama, ", "))
	}
	out := make([]string, len(utama))
	for i, n := range utama {
		v, ada := kunci[n]
		if !ada || v == nil {
			return "", galat(400, "kunci harus berisi tepat kolom kunci utama: %s", strings.Join(utama, ", "))
		}
		out[i] = kutipNama(n) + "=" + teksSQL(*v)
	}
	return " WHERE " + strings.Join(out, " AND ") + " LIMIT 1", nil
}

// sqlSimpan menyusun UPDATE untuk baris yang ditunjuk kunci, atau INSERT kalau kuncinya kosong.
func sqlSimpan(tabel string, l []KolomTabel, kunci, nilai map[string]*string) (string, error) {
	nama := make([]string, 0, len(nilai))
	for n := range nilai {
		k := cariKolom(l, n)
		if k == nil {
			return "", galat(400, "kolom %q tidak ada di tabel ini", potong(n, 64))
		}
		if k.Biner {
			return "", galat(400, "kolom %s berisi data biner dan tidak bisa diubah dari panel", n)
		}
		nama = append(nama, n)
	}
	sort.Strings(nama)
	isi := func(n string) string {
		if nilai[n] == nil {
			return "NULL"
		}
		return teksSQL(*nilai[n])
	}
	if len(kunci) == 0 {
		kol, v := make([]string, len(nama)), make([]string, len(nama))
		for i, n := range nama {
			kol[i], v[i] = kutipNama(n), isi(n)
		}
		return "INSERT INTO " + kutipNama(tabel) + " (" + strings.Join(kol, ",") + ") VALUES (" + strings.Join(v, ",") + ")", nil
	}
	if len(nama) == 0 {
		return "", galat(400, "tidak ada kolom yang diubah")
	}
	syarat, err := sqlKunci(l, kunci)
	if err != nil {
		return "", err
	}
	set := make([]string, len(nama))
	for i, n := range nama {
		set[i] = kutipNama(n) + "=" + isi(n)
	}
	return "UPDATE " + kutipNama(tabel) + " SET " + strings.Join(set, ",") + syarat, nil
}

// tandaiPanjang memotong teks yang lebih panjang dari batas daftar dan mencatat selnya.
func tandaiPanjang(h *HasilSQL) {
	for i, b := range h.Baris {
		for j, v := range b {
			if v == nil || len(*v) <= hurufSel || utf8.RuneCountInString(*v) <= hurufSel {
				continue
			}
			n := 0
			for k := range *v { // awal huruf ke-301
				if n++; n > hurufSel {
					s := (*v)[:k] + "…"
					b[j] = &s
					break
				}
			}
			if !slices.Contains(h.Dipotong, [2]int{i, j}) {
				h.Dipotong = append(h.Dipotong, [2]int{i, j})
			}
		}
	}
}

// ---- operasi ----

func (p *Panel) penanyaDB(server, db string) (penanya, error) {
	if err := cekNamaDB(db); err != nil {
		return nil, err
	}
	b, _, err := p.basis(server)
	if err != nil {
		return nil, err
	}
	t, ok := b.(penanya)
	if !ok {
		return nil, galat(501, "server database ini tidak bisa dibuka dari panel")
	}
	return t, nil
}

func (p *Panel) opsDBM() []*Operasi {
	server := Param{Nama: "server", Jenis: "string", Ket: "Nama server MariaDB dari mariadb_daftar", Pola: polaServer, PolaKet: "pakai nama dari mariadb_daftar", Maks: 20, Bawaan: serverUtama}
	db := Param{Nama: "db", Jenis: "string", Ket: "Nama database dari database_daftar", Wajib: true, Pola: polaDB, PolaKet: "pakai nama dari database_daftar"}
	tabel := Param{Nama: "tabel", Jenis: "string", Ket: "Nama tabel dari dbm_tabel", Wajib: true, Pola: polaTabel, PolaKet: "pakai nama dari dbm_tabel", Maks: 64}
	kunci := Param{Nama: "kunci", Jenis: "teks", Ket: `Objek JSON berisi nilai kunci utama baris itu, misalnya {"id": 7}. Nama kolomnya ada di isian kunci pada dbm_baris`, Maks: 8 << 10}
	buka := func(a Arg) (penanya, []KolomTabel, error) {
		t, err := p.penanyaDB(a.S("server"), a.S("db"))
		if err != nil {
			return nil, nil, err
		}
		return t, nil, nil
	}
	denganKolom := func(ctx context.Context, a Arg) (penanya, []KolomTabel, error) {
		t, _, err := buka(a)
		if err != nil {
			return nil, nil, err
		}
		l, err := kolomTabel(ctx, t, a.S("db"), a.S("tabel"))
		return t, l, err
	}
	return []*Operasi{
		{ID: "dbm_tabel", Judul: "Daftar tabel", Metode: "GET", Jalur: "/dbm/{db}/tabel", Izin: IzinBaca, Param: []Param{db, server},
			Ket: "Tabel dan view di satu database, dengan mesin, ukuran, dan perkiraan jumlah baris. Bagian dari plugin AzzrDbManager.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				t, _, err := buka(a)
				if err != nil {
					return nil, err
				}
				l, err := tabelDB(ctx, t, a.S("db"))
				return map[string]any{"tabel": l}, err
			}},
		{ID: "dbm_struktur", Judul: "Struktur tabel", Metode: "GET", Jalur: "/dbm/{db}/tabel/{tabel}", Izin: IzinBaca, Param: []Param{db, tabel, server},
			Ket: "Kolom, indeks, dan perintah CREATE satu tabel.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				t, l, err := denganKolom(ctx, a)
				if err != nil {
					return nil, err
				}
				h, err := t.Tanya(ctx, a.S("db"), batasDaftar, "SELECT index_name, non_unique, column_name FROM information_schema.statistics WHERE table_schema="+teksSQL(a.S("db"))+" AND table_name="+teksSQL(a.S("tabel"))+" ORDER BY index_name, seq_in_index")
				if err != nil {
					return nil, err
				}
				indeks := []IndeksTabel{}
				for _, b := range h.Baris {
					if n := len(indeks); n == 0 || indeks[n-1].Nama != sel(b, 0) {
						indeks = append(indeks, IndeksTabel{Nama: sel(b, 0), Unik: sel(b, 1) == "0", Kolom: []string{}})
					}
					indeks[len(indeks)-1].Kolom = append(indeks[len(indeks)-1].Kolom, sel(b, 2))
				}
				buat := ""
				if h, err := t.Tanya(ctx, a.S("db"), batasSQL{baris: 1, sel: 64 << 10, total: 128 << 10}, "SHOW CREATE TABLE "+kutipNama(a.S("tabel"))); err == nil && len(h.Baris) > 0 {
					buat = sel(h.Baris[0], 1)
				}
				return map[string]any{"kolom": l, "kunci": kunciUtama(l), "indeks": indeks, "buat": buat}, nil
			}},
		{ID: "dbm_baris", Judul: "Lihat isi tabel", Metode: "GET", Jalur: "/dbm/{db}/tabel/{tabel}/baris", Izin: IzinKelola,
			Param: []Param{db, tabel, server,
				{Nama: "mulai", Jenis: "integer", Ket: "Lewati sekian baris dari awal", Min: 0, Maks: 1e9, Bawaan: 0},
				{Nama: "jumlah", Jenis: "integer", Ket: "Jumlah baris yang diambil", Min: 1, Maks: maksBarisDBM, Bawaan: 50},
				{Nama: "urut", Jenis: "string", Ket: "Nama kolom untuk mengurutkan. Kosong: urutan tabel apa adanya, yang paling ringan", Maks: 64},
				{Nama: "turun", Jenis: "boolean", Ket: "true: dari besar ke kecil", Bawaan: false},
				{Nama: "kolom", Jenis: "string", Ket: "Nama kolom yang disaring. Kosong: tanpa saringan", Maks: 64},
				{Nama: "cara", Jenis: "string", Ket: "Cara menyaring: sama, beda, berisi, awal (diawali), lebih, kurang, kosong (NULL), terisi (bukan NULL)", Pilihan: caraSaring, Bawaan: "sama"},
				{Nama: "nilai", Jenis: "string", Ket: "Nilai pembanding untuk saringan", Maks: 1000}},
			Ket: fmt.Sprintf("Baris sebuah tabel, sehalaman demi sehalaman. Teks yang lebih dari %d huruf dipotong dan selnya dicatat di dipotong; isi utuhnya ada di dbm_satu. "+
				"Jumlah seluruh baris sengaja tidak dihitung karena lambat di tabel besar: lagi bernilai true kalau masih ada halaman berikutnya.", hurufSel),
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				t, l, err := denganKolom(ctx, a)
				if err != nil {
					return nil, err
				}
				n := a.I("jumlah")
				q, err := sqlBaris(a.S("tabel"), l, SaringBaris{Mulai: a.I("mulai"), Jumlah: n, Urut: a.S("urut"), Turun: a.B("turun"), Kolom: a.S("kolom"), Cara: a.S("cara"), Nilai: a.S("nilai")})
				if err != nil {
					return nil, err
				}
				h, err := t.Tanya(ctx, a.S("db"), batasSQL{baris: n + 1, sel: 4 * (hurufSel + 1), total: maksJawabanDBM}, q)
				if err != nil {
					return nil, err
				}
				if len(h.Baris) > n {
					h.Baris, h.Lagi = h.Baris[:n], true
					h.Dipotong = slices.DeleteFunc(h.Dipotong, func(x [2]int) bool { return x[0] >= n })
				}
				tandaiPanjang(h)
				return map[string]any{"kolom": l, "kunci": kunciUtama(l), "baris": h.Baris, "lagi": h.Lagi, "dipotong": h.Dipotong, "mulai": a.I("mulai")}, nil
			}},
		{ID: "dbm_satu", Judul: "Lihat satu baris", Metode: "GET", Jalur: "/dbm/{db}/tabel/{tabel}/satu", Izin: IzinKelola, Param: []Param{db, tabel, server, kunci},
			Ket: fmt.Sprintf("Satu baris dengan isi tiap kolomnya utuh, sampai %d KB per kolom. Kolom yang lebih besar dari itu dicatat di dipotong dan tidak bisa diubah dari panel.", maksSelUtuh>>10),
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				t, l, err := denganKolom(ctx, a)
				if err != nil {
					return nil, err
				}
				k, err := uraiObjek("kunci", a.S("kunci"), false)
				if err != nil {
					return nil, err
				}
				syarat, err := sqlKunci(l, k)
				if err != nil {
					return nil, err
				}
				h, err := t.Tanya(ctx, a.S("db"), batasSQL{baris: 1, sel: maksSelUtuh, total: 8 << 20}, "SELECT "+pilihKolom(l, 0)+" FROM "+kutipNama(a.S("tabel"))+syarat)
				if err != nil {
					return nil, err
				}
				if len(h.Baris) == 0 {
					return nil, galat(404, "baris itu sudah tidak ada")
				}
				potong := []string{}
				for _, x := range h.Dipotong {
					potong = append(potong, l[x[1]].Nama)
				}
				return map[string]any{"kolom": l, "kunci": kunciUtama(l), "nilai": h.Baris[0], "dipotong": potong}, nil
			}},
		{ID: "dbm_simpan", Judul: "Simpan baris", Metode: "POST", Jalur: "/dbm/{db}/tabel/{tabel}/baris", Izin: IzinKelola,
			Param: []Param{db, tabel, server,
				{Nama: "kunci", Jenis: "teks", Ket: `Objek JSON kunci utama baris yang diubah, misalnya {"id": 7}. Kosongkan untuk menambah baris baru`, Maks: 8 << 10},
				{Nama: "nilai", Jenis: "teks", Ket: `Objek JSON kolom dan isinya, misalnya {"nama": "Sari", "catatan": null}. null berarti NULL. Kolom yang tidak disebut tidak diubah, atau memakai nilai bawaannya di baris baru`, Wajib: true, Maks: 2 << 20, Rahasia: true}},
			Ket: "Mengubah satu baris yang ditunjuk kunci utamanya, atau menambah baris baru kalau kunci dikosongkan. Kolom biner tidak bisa diubah dari sini.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				if err := p.bolehTulis(a.S("server")); err != nil {
					return nil, err
				}
				t, l, err := denganKolom(ctx, a)
				if err != nil {
					return nil, err
				}
				k, err := uraiObjek("kunci", a.S("kunci"), false)
				if err != nil {
					return nil, err
				}
				v, err := uraiObjek("nilai", a.S("nilai"), true)
				if err != nil {
					return nil, err
				}
				q, err := sqlSimpan(a.S("tabel"), l, k, v)
				if err != nil {
					return nil, err
				}
				h, err := t.Tanya(ctx, a.S("db"), batasSQL{}, q)
				if err != nil {
					return nil, err
				}
				pesan := "Baris disimpan"
				if len(k) == 0 {
					pesan = "Baris ditambahkan"
				} else if h.Berubah == 0 {
					pesan = "Tidak ada yang berubah"
				}
				return map[string]any{"pesan": pesan, "berubah": h.Berubah, "id_baru": h.IDBaru}, nil
			}},
		{ID: "dbm_hapus", Judul: "Hapus baris", Metode: "DELETE", Jalur: "/dbm/{db}/tabel/{tabel}/baris", Izin: IzinPenuh,
			Param: []Param{db, tabel, server, {Nama: "kunci", Jenis: "teks", Ket: kunci.Ket, Wajib: true, Maks: 8 << 10}},
			Ket:   "Menghapus satu baris yang ditunjuk kunci utamanya. Tidak bisa dibatalkan.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				if err := p.bolehTulis(a.S("server")); err != nil {
					return nil, err
				}
				t, l, err := denganKolom(ctx, a)
				if err != nil {
					return nil, err
				}
				k, err := uraiObjek("kunci", a.S("kunci"), false)
				if err != nil {
					return nil, err
				}
				syarat, err := sqlKunci(l, k)
				if err != nil {
					return nil, err
				}
				h, err := t.Tanya(ctx, a.S("db"), batasSQL{}, "DELETE FROM "+kutipNama(a.S("tabel"))+syarat)
				if err != nil {
					return nil, err
				}
				if h.Berubah == 0 {
					return nil, galat(404, "baris itu sudah tidak ada")
				}
				return map[string]any{"pesan": "Baris dihapus", "berubah": h.Berubah}, nil
			}},
		{ID: "dbm_sql", Judul: "Jalankan SQL", Metode: "POST", Jalur: "/dbm/{db}/sql", Izin: IzinPenuh,
			Param: []Param{db, server,
				{Nama: "sql", Jenis: "teks", Ket: "Satu perintah SQL, tanpa titik koma di akhir pun boleh", Wajib: true, Maks: maksSQL},
				{Nama: "jumlah", Jenis: "integer", Ket: "Baris terbanyak yang dikembalikan", Min: 1, Maks: maksBarisDBM, Bawaan: 100}},
			Ket: fmt.Sprintf("Menjalankan satu perintah SQL di database itu sebagai root MariaDB, jadi bisa mengubah dan menghapus apa saja: cadangkan dulu sebelum perintah yang berisiko. "+
				"Jawabannya dibatasi (lagi bernilai true kalau ada baris yang tidak diambil, sel yang panjang dipotong) dan perintah dihentikan setelah %d detik.", detikSQL),
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				if err := p.bolehTulis(a.S("server")); err != nil {
					return nil, err
				}
				t, _, err := buka(a)
				if err != nil {
					return nil, err
				}
				q := strings.TrimRight(strings.TrimSpace(a.S("sql")), "; \t\r\n")
				if q == "" {
					return nil, galat(400, "perintah SQL-nya kosong")
				}
				awal := time.Now()
				h, err := t.Tanya(ctx, a.S("db"), batasSQL{baris: a.I("jumlah"), sel: 2048, total: maksJawabanDBM}, q)
				if err != nil {
					return nil, err
				}
				return map[string]any{"kolom": h.Kolom, "baris": h.Baris, "lagi": h.Lagi, "dipotong": h.Dipotong, "berubah": h.Berubah, "id_baru": h.IDBaru, "lama_ms": time.Since(awal).Milliseconds()}, nil
			}},
	}
}
