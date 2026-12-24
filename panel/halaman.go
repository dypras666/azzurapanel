package main

import (
	"context"
	"slices"
	"sort"
)

// Plugin jenis halaman menyalakan satu halaman yang sudah ada di dalam panel, misalnya pengelola isi database.
// Tidak ada yang dipasang ke STB dan tidak ada proses yang berjalan: selama pluginnya tidak terpasang atau
// dimatikan, halamannya hilang dari menu dan operasinya hilang dari API dan MCP. Manifesnya hanya menyebut
// kunci halaman itu di isian "halaman", jadi katalog tidak pernah bisa membawa kode ke dalam panel.
// Plugin container juga boleh menyebut satu halaman, yaitu halaman yang memakai mesin di container itu.
//
// Operasi milik sebuah halaman dikenali dari awalan ID-nya, yang sama dengan kunci halamannya: dbm_tabel milik halaman dbm.

var (
	// halamanPlugin memetakan kunci halaman ke bagian panel yang dibutuhkannya. Kosong berarti tidak butuh bagian apa pun.
	halamanPlugin = map[string]string{}
	opsHalaman    []func(p *Panel) []*Operasi
	// halamanMati dipanggil saat plugin pemilik halaman dimatikan atau dihapus, untuk menghentikan yang dinyalakan dari halaman itu.
	halamanMati = map[string]func(p *Panel, ctx context.Context, lapor func(string)) error{}
	// halamanBuang dipanggil saat pluginnya dihapus beserta datanya, untuk data yang disimpan di luar folder plugin.
	halamanBuang = map[string]func(p *Panel) error{}
)

// daftarHalaman dipanggil dari init() berkas pemilik halaman, jadi menambah halaman tidak mengubah berkas lain.
func daftarHalaman(kunci, modul string, ops func(p *Panel) []*Operasi) {
	halamanPlugin[kunci] = modul
	opsHalaman = append(opsHalaman, ops)
}

// halamanAktif memberi kunci halaman yang pluginnya terpasang dan aktif.
func (p *Panel) halamanAktif() []string {
	out := []string{}
	for _, x := range p.pluginTerpasang() {
		if h := x.Manifes.Halaman; h != "" && x.Aktif && !slices.Contains(out, h) {
			out = append(out, h)
		}
	}
	sort.Strings(out)
	return out
}

func (p *Panel) butuhHalaman(kunci string) error {
	if kunci == "" || slices.Contains(p.halamanAktif(), kunci) {
		return nil
	}
	return galat(409, "kemampuan ini milik plugin yang belum dipasang atau sedang dimatikan. Pasang atau aktifkan dulu di halaman Plugin")
}

// matikanHalaman menghentikan yang dinyalakan dari halaman sebuah plugin. Untuk kebanyakan halaman tidak ada apa-apa.
func (p *Panel) matikanHalaman(ctx context.Context, m *Manifes, lapor func(string)) error {
	if f := halamanMati[m.Halaman]; m.Halaman != "" && f != nil {
		return f(p, ctx, lapor)
	}
	return nil
}
