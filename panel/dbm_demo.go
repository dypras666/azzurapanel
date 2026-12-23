package main

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Isi database tiruan untuk mode demo: beberapa tabel kecil yang sama di semua database.
// Perintah yang disusun dbm.go dikenali dari bentuknya, jadi halaman AzzrDbManager bisa dicoba tanpa MariaDB.

type tabelDemo struct {
	nama  string
	kolom [][8]string // nama, jenis, boleh kosong, bawaan, kunci, tambahan, keterangan, jenis dasar
	baris func(i int) []string
	n     int
}

var (
	kotaDemo = []string{"Bandung", "Surabaya", "Medan", "Makassar", "Yogyakarta", "Semarang", "Denpasar"}
	namaDemo = []string{"Sari", "Budi", "Dewi", "Agus", "Rina", "Joko", "Wati", "Hendra", "Lina", "Tono", "Maya"}
	isiDemo  = []tabelDemo{
		{"pelanggan", [][8]string{{"id", "int(11)", "NO", "", "PRI", "auto_increment", "", "int"}, {"nama", "varchar(80)", "NO", "", "", "", "", "varchar"}, {"kota", "varchar(40)", "YES", "", "MUL", "", "", "varchar"},
			{"catatan", "text", "YES", "", "", "", "Catatan bebas dari kasir", "text"}, {"dibuat", "datetime", "NO", "current_timestamp()", "", "", "", "datetime"}},
			func(i int) []string {
				catatan := "NULL"
				if i%4 == 0 {
					catatan = strings.Repeat("Pelanggan lama, biasanya memesan di awal bulan dan minta nota dikirim lewat pesan. ", 1+i%6)
				}
				return []string{strconv.Itoa(i + 1), namaDemo[i%len(namaDemo)] + " " + namaDemo[(i*7+3)%len(namaDemo)], kotaDemo[i%len(kotaDemo)], catatan, fmt.Sprintf("2026-%02d-%02d %02d:%02d:00", 1+i%12, 1+i%28, 8+i%10, i*7%60)}
			}, 137},
		{"pesanan", [][8]string{{"id", "int(11)", "NO", "", "PRI", "auto_increment", "", "int"}, {"pelanggan_id", "int(11)", "NO", "", "MUL", "", "", "int"}, {"total", "decimal(12,2)", "NO", "0.00", "", "", "", "decimal"},
			{"status", "enum('baru','dikirim','selesai')", "NO", "baru", "", "", "", "enum"}, {"nota", "blob", "YES", "", "", "", "Berkas nota", "blob"}},
			func(i int) []string {
				return []string{strconv.Itoa(i + 1), strconv.Itoa(1 + i*3%137), fmt.Sprintf("%d.00", 15000+i*2750%480000), []string{"baru", "dikirim", "selesai"}[i%3], "0x255044462D312E34…"}
			}, 64},
		{"setelan", [][8]string{{"nama", "varchar(40)", "NO", "", "PRI", "", "", "varchar"}, {"nilai", "varchar(200)", "YES", "", "", "", "", "varchar"}},
			func(i int) []string {
				return [][]string{{"nama_toko", "Toko Contoh"}, {"pajak_persen", "11"}, {"struk_kaki", "NULL"}}[i]
			}, 3},
	}
	polaDemoTabel = regexp.MustCompile("table_name='([^']*)'|(?:FROM|TABLE|INTO|UPDATE) `([^`]*)`")
	polaDemoBatas = regexp.MustCompile(`LIMIT (\d+)(?: OFFSET (\d+))?$`)
	polaDemoKunci = regexp.MustCompile("WHERE `(?:id|nama)`='([^']*)'")
)

func hasilDemo(kolom []string, baris [][]string) *HasilSQL {
	h := &HasilSQL{Kolom: kolom, Baris: [][]*string{}}
	for _, b := range baris {
		x := make([]*string, len(b))
		for i := range b {
			if b[i] != "NULL" {
				x[i] = &b[i]
			}
		}
		h.Baris = append(h.Baris, x)
	}
	return h
}

func (d dbDemo) Tanya(ctx context.Context, db string, b batasSQL, q string) (*HasilSQL, error) {
	jeda(ctx, 30)
	d.mu.Lock()
	err, ada := d.hidup(), false
	for _, x := range d.db[d.server] {
		ada = ada || x.Nama == db
	}
	d.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if !ada {
		return nil, galat(404, "database %s tidak ada", db)
	}
	var t *tabelDemo
	if m := polaDemoTabel.FindStringSubmatch(q); m != nil {
		for i := range isiDemo {
			if isiDemo[i].nama == m[1]+m[2] {
				t = &isiDemo[i]
			}
		}
	}
	atas := strings.ToUpper(strings.TrimSpace(q))
	switch {
	case strings.Contains(q, "information_schema.tables"):
		out := [][]string{}
		for _, x := range isiDemo {
			out = append(out, []string{x.nama, "BASE TABLE", "InnoDB", strconv.Itoa(x.n), strconv.Itoa(16384 * (1 + x.n/20)), "utf8mb4_unicode_ci", ""})
		}
		return hasilDemo(nil, out), nil
	case strings.Contains(q, "information_schema.columns"):
		out := [][]string{}
		if t != nil {
			for _, k := range t.kolom {
				bawaan := k[3]
				if bawaan == "" {
					bawaan = "NULL"
				}
				out = append(out, []string{k[0], k[1], k[2], bawaan, k[4], k[5], k[6], k[7]})
			}
		}
		return hasilDemo(nil, out), nil
	case strings.Contains(q, "information_schema.statistics"):
		out := [][]string{}
		if t != nil {
			for _, k := range t.kolom {
				if k[4] != "" {
					out = append(out, []string{map[string]string{"PRI": "PRIMARY", "MUL": k[0]}[k[4]], map[string]string{"PRI": "0", "MUL": "1"}[k[4]], k[0]})
				}
			}
		}
		return hasilDemo(nil, out), nil
	case strings.HasPrefix(atas, "SHOW CREATE TABLE") && t != nil:
		l := []string{}
		for _, k := range t.kolom {
			l = append(l, "  `"+k[0]+"` "+k[1])
		}
		return hasilDemo([]string{"Table", "Create Table"}, [][]string{{t.nama, "CREATE TABLE `" + t.nama + "` (\n" + strings.Join(l, ",\n") + "\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4"}}), nil
	case strings.HasPrefix(atas, "SELECT") && t != nil:
		kolom, out := []string{}, [][]string{}
		for _, k := range t.kolom {
			kolom = append(kolom, k[0])
		}
		mulai, jumlah := 0, b.baris+1
		if m := polaDemoBatas.FindStringSubmatch(q); m != nil {
			jumlah, _ = strconv.Atoi(m[1])
			mulai, _ = strconv.Atoi(m[2])
		}
		kunci := polaDemoKunci.FindStringSubmatch(q)
		for i := 0; i < t.n && len(out) < jumlah; i++ {
			x := t.baris(i)
			if kunci != nil && x[0] != kunci[1] {
				continue
			}
			if kunci == nil && i < mulai {
				continue
			}
			out = append(out, x)
		}
		h := hasilDemo(kolom, out)
		if len(h.Baris) > b.baris {
			h.Baris, h.Lagi = h.Baris[:b.baris], true
		}
		return h, nil
	case strings.HasPrefix(atas, "SELECT"), strings.HasPrefix(atas, "SHOW"):
		return hasilDemo([]string{"keterangan"}, [][]string{{"Ini mode demo: perintah SQL tidak benar-benar dijalankan."}}), nil
	case t == nil && (strings.HasPrefix(atas, "UPDATE") || strings.HasPrefix(atas, "DELETE") || strings.HasPrefix(atas, "INSERT")):
		return nil, galat(400, "MariaDB 1146: Table '%s.tabel' doesn't exist", db)
	}
	return &HasilSQL{Kolom: []string{}, Baris: [][]*string{}, Berubah: 1, IDBaru: 138}, nil // mode demo tidak menyimpan perubahan
}
