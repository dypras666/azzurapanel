// AzzuraPanel: panel server ringan untuk STB. Hanya memakai pustaka bawaan Go.
package main

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Versi ditampilkan di panel, API, dan MCP.
const Versi = "1.0.30"

// Izin menentukan seberapa jauh sebuah sesi atau token boleh bertindak.
type Izin int

const (
	IzinBaca   Izin = 1 // hanya melihat
	IzinKelola Izin = 2 // melihat dan mengubah, tanpa menghapus
	IzinPenuh  Izin = 3 // termasuk menghapus dan mematikan STB
)

var namaIzin = map[Izin]string{IzinBaca: "baca", IzinKelola: "kelola", IzinPenuh: "penuh"}

func (i Izin) String() string { return namaIzin[i] }

func izinDari(s string) (Izin, bool) {
	for k, v := range namaIzin {
		if v == s {
			return k, true
		}
	}
	return 0, false
}

// Galat adalah kesalahan yang aman ditampilkan apa adanya ke pengguna.
type Galat struct {
	Status int
	Pesan  string
}

func (g *Galat) Error() string { return g.Pesan }

func galat(status int, f string, a ...any) error { return &Galat{status, fmt.Sprintf(f, a...)} }

// Param menjelaskan satu isian operasi. Dari sini dibuat pemeriksaan isian, skema MCP, dan OpenAPI.
type Param struct {
	Nama    string
	Jenis   string // string, teks (boleh berbaris-baris), integer, number, boolean, daftar (larik teks), peta (nama ke teks)
	Ket     string
	Wajib   bool
	Pola    *regexp.Regexp
	PolaKet string // penjelasan pola dalam kalimat biasa
	Pilihan []string
	Min     float64
	Maks    float64 // batas angka; untuk teks: panjang terbanyak
	Bawaan  any
	Rahasia bool // tidak pernah dicatat di riwayat
	Alamat  bool // nama di internet: huruf besar, https://, dan garis miring di ujungnya dirapikan dulu
}

// Operasi adalah satu kemampuan panel, dipakai bersama oleh web, API, dan MCP.
type Operasi struct {
	ID     string
	Judul  string
	Ket    string
	Metode string
	Jalur  string // contoh: /container/{id}/log
	Izin   Izin
	Param  []Param
	Jalan  func(ctx context.Context, a Arg) (any, error)
	Modul  string // bagian panel pemiliknya. Kosong: selalu tersedia
	// Senyap: tidak dicatat di riwayat panel dan tidak ditawarkan sebagai alat MCP, misalnya isi obrolan pribadi.
	Senyap bool
	// Halaman adalah kunci halaman milik plugin jenis halaman. Operasinya hanya ada selama plugin itu aktif.
	Halaman string
	ruas    []string
}

// Arg berisi isian yang sudah lolos pemeriksaan.
type Arg map[string]any

func (a Arg) S(n string) string { s, _ := a[n].(string); return s }
func (a Arg) I(n string) int    { i, _ := a[n].(int); return i }
func (a Arg) F(n string) float64 {
	f, _ := a[n].(float64)
	return f
}
func (a Arg) B(n string) bool              { b, _ := a[n].(bool); return b }
func (a Arg) L(n string) []string          { l, _ := a[n].([]string); return l }
func (a Arg) P(n string) map[string]string { p, _ := a[n].(map[string]string); return p }

func (op *Operasi) periksa(mentah map[string]any) (Arg, error) {
	a, kenal := Arg{}, make(map[string]bool, len(op.Param))
	for i := range op.Param {
		q := &op.Param[i]
		kenal[q.Nama] = true
		v, ada := mentah[q.Nama]
		if !ada || v == nil {
			if q.Wajib {
				return nil, galat(400, "%s wajib diisi (%s)", q.Nama, q.Ket)
			}
			if q.Bawaan != nil {
				a[q.Nama] = q.Bawaan
			}
			continue
		}
		n, err := q.ubah(v)
		if err != nil {
			return nil, err
		}
		a[q.Nama] = n
	}
	var asing []string
	for k := range mentah {
		if !kenal[k] {
			asing = append(asing, k)
		}
	}
	if len(asing) > 0 {
		sort.Strings(asing)
		ada := make([]string, 0, len(op.Param))
		for _, q := range op.Param {
			ada = append(ada, q.Nama)
		}
		return nil, galat(400, "isian tidak dikenal: %s. Yang tersedia: %s", strings.Join(asing, ", "), strings.Join(ada, ", "))
	}
	return a, nil
}

func (q *Param) ubah(v any) (any, error) {
	switch q.Jenis {
	case "string":
		s, ok := v.(string)
		if !ok {
			return nil, galat(400, "%s harus berupa teks", q.Nama)
		}
		if q.Alamat {
			s = strings.ToLower(strings.TrimSpace(s))
			s = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://"), "/")
		}
		return s, q.cekTeks(s)
	case "teks":
		s, ok := v.(string)
		if !ok {
			return nil, galat(400, "%s harus berupa teks", q.Nama)
		}
		if len(s) > int(q.Maks) {
			return nil, galat(413, "%s terlalu besar, paling banyak %d KB", q.Nama, int(q.Maks)>>10)
		}
		if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
			return nil, galat(400, "%s berisi huruf yang tidak sah", q.Nama)
		}
		return s, nil
	case "integer", "number":
		var f float64
		switch x := v.(type) {
		case float64:
			f = x
		case string:
			n, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
			if err != nil {
				return nil, galat(400, "%s harus berupa angka", q.Nama)
			}
			f = n
		default:
			return nil, galat(400, "%s harus berupa angka", q.Nama)
		}
		if math.IsNaN(f) || f < q.Min || (q.Maks != 0 && f > q.Maks) {
			return nil, galat(400, "%s harus antara %g dan %g", q.Nama, q.Min, q.Maks)
		}
		if q.Jenis == "number" {
			return f, nil
		}
		if f != math.Trunc(f) || math.Abs(f) > 1e15 {
			return nil, galat(400, "%s harus berupa angka bulat", q.Nama)
		}
		return int(f), nil
	case "boolean":
		switch x := v.(type) {
		case bool:
			return x, nil
		case string:
			if b, err := strconv.ParseBool(x); err == nil {
				return b, nil
			}
		}
		return nil, galat(400, "%s harus true atau false", q.Nama)
	case "daftar":
		l, ok := v.([]any)
		if !ok {
			return nil, galat(400, "%s harus berupa daftar teks", q.Nama)
		}
		if len(l) > 50 {
			return nil, galat(400, "%s paling banyak 50 baris", q.Nama)
		}
		out := make([]string, 0, len(l))
		for _, x := range l {
			s, ok := x.(string)
			if !ok {
				return nil, galat(400, "%s harus berupa daftar teks", q.Nama)
			}
			if err := q.cekTeks(s); err != nil {
				return nil, err
			}
			out = append(out, s)
		}
		return out, nil
	case "peta":
		m, ok := v.(map[string]any)
		if !ok {
			return nil, galat(400, "%s harus berupa pasangan nama dan nilai", q.Nama)
		}
		if len(m) > 100 {
			return nil, galat(400, "%s paling banyak 100 pasangan", q.Nama)
		}
		out := make(map[string]string, len(m))
		for k, x := range m {
			if q.Pola != nil && !q.Pola.MatchString(k) {
				return nil, galat(400, "nama %q di %s tidak sah: %s", k, q.Nama, q.PolaKet)
			}
			var s string
			switch y := x.(type) {
			case string:
				s = y
			case bool:
				s = strconv.FormatBool(y)
			case float64:
				s = strconv.FormatFloat(y, 'f', -1, 64)
			default:
				return nil, galat(400, "nilai %s di %s harus berupa teks", k, q.Nama)
			}
			if len(s) > 8192 || strings.ContainsRune(s, 0) {
				return nil, galat(400, "nilai %s di %s terlalu panjang atau tidak sah", k, q.Nama)
			}
			out[k] = s
		}
		return out, nil
	}
	return nil, fmt.Errorf("jenis isian %q tidak dikenal", q.Jenis)
}

func (q *Param) cekTeks(s string) error {
	maks := 500
	if q.Maks > 0 {
		maks = int(q.Maks)
	}
	if q.Wajib && s == "" {
		return galat(400, "%s tidak boleh kosong", q.Nama)
	}
	if len(s) > maks {
		return galat(400, "%s terlalu panjang, paling banyak %d huruf", q.Nama, maks)
	}
	if !utf8.ValidString(s) {
		return galat(400, "%s berisi huruf yang tidak sah", q.Nama)
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return galat(400, "%s berisi karakter kendali yang tidak boleh dipakai", q.Nama)
		}
	}
	if len(q.Pilihan) > 0 {
		for _, x := range q.Pilihan {
			if x == s {
				return nil
			}
		}
		return galat(400, "%s harus salah satu dari: %s", q.Nama, strings.Join(q.Pilihan, ", "))
	}
	if q.Pola != nil && s != "" && !q.Pola.MatchString(s) {
		return galat(400, "%s %q tidak sah: %s", q.Nama, s, q.PolaKet)
	}
	return nil
}

// skema menghasilkan JSON Schema 2020-12 untuk MCP dan OpenAPI.
func (q *Param) skema() map[string]any {
	k := map[string]any{"description": q.Ket}
	switch q.Jenis {
	case "daftar":
		isi := map[string]any{"type": "string"}
		if q.Pola != nil {
			isi["pattern"] = q.Pola.String()
		}
		k["type"], k["items"] = "array", isi
	case "peta":
		k["type"], k["additionalProperties"] = "object", map[string]any{"type": "string"}
	case "teks":
		k["type"] = "string"
	default:
		k["type"] = q.Jenis
		if q.Jenis == "integer" || q.Jenis == "number" {
			k["minimum"] = q.Min
			if q.Maks != 0 {
				k["maximum"] = q.Maks
			}
		}
		if q.Pola != nil {
			k["pattern"] = q.Pola.String()
		}
		if len(q.Pilihan) > 0 {
			k["enum"] = q.Pilihan
		}
	}
	if q.Bawaan != nil {
		k["default"] = q.Bawaan
	}
	return k
}

func (op *Operasi) skemaIsian() map[string]any {
	sifat, wajib := map[string]any{}, []string{}
	for i := range op.Param {
		sifat[op.Param[i].Nama] = op.Param[i].skema()
		if op.Param[i].Wajib {
			wajib = append(wajib, op.Param[i].Nama)
		}
	}
	s := map[string]any{"type": "object", "properties": sifat, "additionalProperties": false}
	if len(wajib) > 0 {
		s["required"] = wajib
	}
	return s
}

// cocok membandingkan ruas alamat dengan pola operasi dan mengambil isian di dalamnya.
func (op *Operasi) cocok(ruas []string) (map[string]any, bool) {
	if len(ruas) != len(op.ruas) {
		return nil, false
	}
	isi := map[string]any{}
	for i, r := range op.ruas {
		if strings.HasPrefix(r, "{") {
			isi[strings.Trim(r, "{}")] = ruas[i]
		} else if r != ruas[i] {
			return nil, false
		}
	}
	return isi, true
}

func pecahJalur(s string) []string {
	s = strings.Trim(s, "/")
	if s == "" {
		return nil
	}
	return strings.Split(s, "/")
}
