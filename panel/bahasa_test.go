package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// Kamus satu bahasa, isi web/bahasa/<kode>.json.
//
//	teks    teks tetap di halaman web: kuncinya isi tj('...') atau tj`...` dengan isian ditulis {0}, {1};
//	        tj('teks', 'konteks') memberi kunci "teks@@konteks" untuk kata yang artinya dua di bahasa lain
//	server  teks dari server yang sama persis: judul operasi, saran, keterangan plugin
//	pola    teks dari server yang memuat isian: kuncinya teks di kode Go apa adanya, termasuk %s dan %d
type kamusBahasa struct {
	Nama   string            `json:"nama"`
	Teks   map[string]string `json:"teks"`
	Server map[string]string `json:"server"`
	Pola   map[string]string `json:"pola"`
}

// TestBahasa menjaga kamus tetap sama dengan kodenya: teks yang tampil ke pengguna harus punya terjemahan, dan
// terjemahan yang teks asalnya sudah tidak ada harus dibuang. Dengan AZZURA_TULIS_BAHASA=1 kamusnya dirapikan:
// teks baru ditambahkan dengan terjemahan kosong (untuk diisi), dan yang tidak dipakai lagi dihapus.
func TestBahasa(t *testing.T) {
	sumber, _ := filepath.Glob("*.go")
	if len(sumber) < 10 {
		t.Skip("sumber Go tidak ada di folder ini")
	}
	wajibTeks := map[string]bool{}
	semuaJS := kumpulanTeks{persis: map[string]bool{}, pola: map[string]bool{}}
	err := fs.WalkDir(isiWeb, "web", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(p) != ".js" || p == "web/bahasa.js" { // bahasa.js yang membuat tj
			return err
		}
		b, _ := isiWeb.ReadFile(p)
		l, err := pindaiJS(string(b))
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		for _, x := range l {
			if x.tj {
				wajibTeks[x.kunci] = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(wajibTeks) < 500 {
		t.Fatalf("hanya %d teks tj yang ketemu di web/, pemindainya pasti salah", len(wajibTeks))
	}

	wajib, semua := teksGo(t, sumber)
	teksKatalog(t, wajib, semua)
	// Skrip plugin (plugin/<id>/index.js) juga mengirim pesan ke panel. Terjemahannya tidak diwajibkan.
	skrip, _ := fs.Glob(pluginBawaan, "plugin/*/index.js")
	for _, p := range skrip {
		b, _ := pluginBawaan.ReadFile(p)
		l, err := pindaiJS(string(b))
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		for _, x := range l {
			semuaJS.persis[x.kunci] = true
			semuaJS.pola[x.pola] = true
		}
	}

	berkas, _ := fs.Glob(isiWeb, "web/bahasa/*.json")
	if len(berkas) == 0 {
		t.Fatal("web/bahasa/ tidak punya kamus")
	}
	daftar, _ := isiWeb.ReadFile("web/bahasa.js")
	for _, p := range berkas {
		kode := strings.TrimSuffix(path.Base(p), ".json")
		if !strings.Contains(string(daftar), "['"+kode+"', ") {
			t.Errorf("%s: bahasa %q belum ada di daftarBahasa (web/bahasa.js)", p, kode)
		}
		b, _ := isiWeb.ReadFile(p)
		var k kamusBahasa
		if err := json.Unmarshal(b, &k); err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		kurang, lebih := 0, 0
		lapor := func(jenis, kunci string) {
			if kurang++; kurang <= 25 {
				t.Errorf("%s: %s belum diterjemahkan: %q", p, jenis, kunci)
			}
		}
		usang := func(jenis, kunci string) {
			if lebih++; lebih <= 25 {
				t.Errorf("%s: %s tidak dipakai lagi, hapus: %q", p, jenis, kunci)
			}
		}
		for x := range wajibTeks {
			if k.Teks[x] == "" {
				lapor("teks", x)
			}
		}
		for x := range wajib.persis {
			if k.Server[x] == "" {
				lapor("teks server", x)
			}
		}
		for x := range wajib.pola {
			if k.Pola[x] == "" {
				lapor("pola", x)
			}
		}
		for x, v := range k.Teks {
			if !wajibTeks[x] {
				usang("teks", x)
			} else if err := cekIsian(strings.Split(x, pemisahKonteks)[0], v); err != nil {
				t.Errorf("%s: teks %q: %v", p, x, err)
			}
		}
		for x := range k.Server {
			if !semua.persis[x] && !semuaJS.persis[x] {
				usang("teks server", x)
			}
		}
		for x, v := range k.Pola {
			if !semua.pola[x] && !semuaJS.pola[x] {
				usang("pola", x)
			} else if err := cekPola(x, v); err != nil {
				t.Errorf("%s: pola %q: %v", p, x, err)
			}
		}
		if kurang+lebih > 25 {
			t.Errorf("%s: seluruhnya %d belum diterjemahkan dan %d tidak dipakai lagi", p, kurang, lebih)
		}
		if os.Getenv("AZZURA_TULIS_BAHASA") == "" {
			if kurang+lebih > 0 {
				t.Logf("rapikan dengan: AZZURA_TULIS_BAHASA=1 go test -run TestBahasa ./panel, lalu isi terjemahan yang kosong di %s", p)
			}
			continue
		}
		baru := kamusBahasa{Nama: k.Nama, Teks: map[string]string{}, Server: map[string]string{}, Pola: map[string]string{}}
		for x := range wajibTeks {
			baru.Teks[x] = k.Teks[x]
		}
		for x := range wajib.persis {
			baru.Server[x] = k.Server[x]
		}
		for x := range wajib.pola {
			baru.Pola[x] = k.Pola[x]
		}
		for x, v := range k.Server {
			if semua.persis[x] || semuaJS.persis[x] {
				baru.Server[x] = v
			}
		}
		for x, v := range k.Pola {
			if semua.pola[x] || semuaJS.pola[x] {
				baru.Pola[x] = v
			}
		}
		var z bytes.Buffer
		e := json.NewEncoder(&z)
		e.SetEscapeHTML(false)
		e.SetIndent("", "\t")
		if err := e.Encode(baru); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join("..", filepath.FromSlash(p)), z.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s ditulis ulang: %d teks, %d teks server, %d pola", p, len(baru.Teks), len(baru.Server), len(baru.Pola))
	}
}

// ---- pemeriksaan isi terjemahan ----

var (
	reIsian = regexp.MustCompile(`\{(\d+)(?:\|[^|{}]*\|[^{}]*)?\}`)
	reKata  = regexp.MustCompile(`%(?:\[(\d+)\])?[-+# 0]*\d*(?:\.\d+)?([a-zA-Z%])`)
)

// TestKamusDilayani: kamus baru dibaca saat pertama kali diminta, lalu sampai utuh dengan atau tanpa gzip.
func TestKamusDilayani(t *testing.T) {
	u := buatUji(t)
	f := u.p.web["/bahasa/en.json"]
	if f == nil || f.isi != nil || f.padat != nil {
		t.Fatal("kamus seharusnya terdaftar tetapi belum dimuat sebelum diminta")
	}
	asli, _ := isiWeb.ReadFile("web/bahasa/en.json")
	var etag string
	for _, cara := range []string{"gzip", "identity"} {
		r, isi := u.minta("GET", "/bahasa/en.json", nil, func(r *http.Request) { r.Header.Set("Accept-Encoding", cara) })
		if cara == "gzip" {
			if r.Header.Get("Content-Encoding") != "gzip" {
				t.Fatalf("kamus tidak dikirim sebagai gzip: %v", r.Header)
			}
			g, err := gzip.NewReader(strings.NewReader(isi))
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(g)
			isi = string(b)
		}
		if r.StatusCode != 200 || isi != string(asli) || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			t.Fatalf("%s: status %d, %d byte, jenis %q; mau %d byte", cara, r.StatusCode, len(isi), r.Header.Get("Content-Type"), len(asli))
		}
		etag = r.Header.Get("ETag")
	}
	if f.isi != nil || len(f.padat) == 0 || len(f.padat) > len(asli)/2 {
		t.Errorf("yang disimpan seharusnya hanya versi gzip: isi %d byte, padat %d byte", len(f.isi), len(f.padat))
	}
	if r, _ := u.minta("GET", "/bahasa/en.json", nil, func(r *http.Request) { r.Header.Set("If-None-Match", etag) }); etag == "" || r.StatusCode != 304 {
		t.Errorf("ETag %q: status %d, mau 304", etag, r.StatusCode)
	}
	if r, _ := u.minta("GET", "/bahasa/xx.json", nil); r.StatusCode != 404 {
		t.Errorf("kamus yang tidak ada: status %d, mau 404", r.StatusCode)
	}
}

func tepiSama(a, b string) bool {
	awal := func(s string) bool { return s != strings.TrimLeftFunc(s, unicode.IsSpace) }
	akhir := func(s string) bool { return s != strings.TrimRightFunc(s, unicode.IsSpace) }
	return awal(a) == awal(b) && akhir(a) == akhir(b)
}

// cekIsian memastikan terjemahan tidak menyebut isian yang tidak ada di teks asalnya, dan spasi di tepinya sama,
// karena teks sering disambung dengan teks lain.
func cekIsian(asal, hasil string) error {
	if hasil == "" {
		return nil
	}
	n := len(reIsian.FindAllString(asal, -1))
	for _, m := range reIsian.FindAllStringSubmatch(hasil, -1) {
		if i, _ := strconv.Atoi(m[1]); i >= n {
			return fmt.Errorf("terjemahan menyebut {%d}, padahal isiannya hanya %d", i, n)
		}
	}
	if !tepiSama(asal, hasil) {
		return fmt.Errorf("spasi di awal atau akhir terjemahan %q berbeda dengan asalnya", hasil)
	}
	return nil
}

func jumlahKata(s string) (n int) {
	for _, m := range reKata.FindAllStringSubmatch(s, -1) {
		if m[2] != "%" {
			n++
		}
	}
	return n
}

// cekPola memastikan isian terjemahan cocok dengan asalnya: %s berurutan, atau %[2]s kalau urutannya ditukar.
func cekPola(asal, hasil string) error {
	if hasil == "" {
		return nil
	}
	n, urut := jumlahKata(asal), 0
	for _, m := range reKata.FindAllStringSubmatch(hasil, -1) {
		if m[2] == "%" {
			continue
		}
		ke := urut + 1
		if m[1] != "" {
			ke, _ = strconv.Atoi(m[1])
		} else {
			urut++
		}
		if ke < 1 || ke > n {
			return fmt.Errorf("terjemahan %q memakai isian ke-%d, padahal isiannya hanya %d", hasil, ke, n)
		}
	}
	if !tepiSama(asal, hasil) {
		return fmt.Errorf("spasi di awal atau akhir terjemahan %q berbeda dengan asalnya", hasil)
	}
	return nil
}

// ---- teks dari kode Go ----

type kumpulanTeks struct{ persis, pola map[string]bool }

func (k kumpulanTeks) tambah(s string, berpola bool) {
	if strings.TrimSpace(s) == "" {
		return
	}
	if berpola {
		k.pola[s] = true
	} else {
		k.persis[s] = true
	}
}

type potongTeks struct {
	teks          string
	tetap, format bool // tetap: tertulis di kode. format: sudah berbentuk fmt (dari Sprintf, galat, dan sejenisnya)
}

// uraikan memecah ekspresi teks menjadi potongan: yang tertulis di kode dan yang baru diketahui saat jalan.
func uraikan(e ast.Expr) []potongTeks {
	switch x := e.(type) {
	case *ast.BasicLit:
		if x.Kind == token.STRING {
			s, _ := strconv.Unquote(x.Value)
			return []potongTeks{{teks: s, tetap: true}}
		}
	case *ast.ParenExpr:
		return uraikan(x.X)
	case *ast.BinaryExpr:
		if x.Op == token.ADD {
			return append(uraikan(x.X), uraikan(x.Y)...)
		}
	case *ast.CallExpr:
		if namaPanggil(x) == "fmt.Sprintf" && len(x.Args) > 0 {
			if l, ok := x.Args[0].(*ast.BasicLit); ok && l.Kind == token.STRING {
				s, _ := strconv.Unquote(l.Value)
				return []potongTeks{{teks: s, tetap: true, format: true}}
			}
		}
	}
	return []potongTeks{{}}
}

// bentuk menyusun potongan menjadi kunci kamus. Bagian yang baru diketahui saat jalan ditulis %s.
func bentuk(l []potongTeks, sebagaiFormat bool) (s string, berpola, ada bool) {
	for _, p := range l {
		if !p.tetap || ((p.format || sebagaiFormat) && jumlahKata(p.teks) > 0) {
			berpola = true
		}
		ada = ada || p.tetap && strings.IndexFunc(reKata.ReplaceAllString(p.teks, ""), unicode.IsLetter) >= 0
	}
	var b strings.Builder
	for _, p := range l {
		switch f := p.format || sebagaiFormat; {
		case !p.tetap:
			b.WriteString("%s")
		case berpola && !f:
			b.WriteString(strings.ReplaceAll(p.teks, "%", "%%"))
		case !berpola && f:
			b.WriteString(strings.ReplaceAll(p.teks, "%%", "%"))
		default:
			b.WriteString(p.teks)
		}
	}
	return b.String(), berpola, ada
}

func namaPanggil(c *ast.CallExpr) string {
	switch f := c.Fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		if x, ok := f.X.(*ast.Ident); ok && (x.Name == "fmt" || x.Name == "errors") {
			return x.Name + "." + f.Sel.Name
		}
		return "." + f.Sel.Name
	}
	return ""
}

// Teks yang lewat jalur ini pasti sampai ke pengguna, jadi terjemahannya wajib ada: angka di sini menyebut argumen
// keberapa yang berisi teksnya, dan apakah teks itu berbentuk fmt.
var jalurTeks = map[string]struct {
	arg    int
	format bool
}{
	"galat": {1, true}, "beres": {0, true}, "fmt.Errorf": {0, true}, "errors.New": {0, false},
	"lapor": {0, false}, ".lapor": {0, false}, ".Mulai": {0, false}, ".tugasApp": {0, false},
}
var ruasTeks = map[string]bool{"Judul": true, "Ket": true, "PolaKet": true, "Saran": true, "Pesan": true}

// Berkas yang teksnya tidak tampil di panel web: data contoh mode demo, keluaran perintah di terminal, petunjuk
// untuk asisten lewat MCP, dan dokumen OpenAPI.
var bukanTeksPanel = regexp.MustCompile(`^(demo.*|.*_demo|cli|main|mcp|openapi|sambutan)\.go$`)

func teksGo(t *testing.T, berkas []string) (wajib, semua kumpulanTeks) {
	wajib = kumpulanTeks{map[string]bool{}, map[string]bool{}}
	semua = kumpulanTeks{map[string]bool{}, map[string]bool{}}
	fset := token.NewFileSet()
	for _, b := range berkas {
		if strings.HasSuffix(b, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, b, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		panel := !bukanTeksPanel.MatchString(b)
		catat := func(e ast.Expr, format, harus bool) {
			s, berpola, ada := bentuk(uraikan(e), format)
			if !ada {
				return
			}
			semua.tambah(s, berpola)
			if harus && panel {
				wajib.tambah(s, berpola)
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.Field:
				return false // tag ruas, misalnya `json:"nama"`
			case *ast.BasicLit:
				if x.Kind == token.STRING {
					catat(x, false, false)
					catat(x, true, false)
				}
			case *ast.BinaryExpr:
				if x.Op == token.ADD {
					catat(x, false, false)
					catat(x, true, false)
				}
			case *ast.CallExpr:
				nama := namaPanggil(x)
				if j, ok := jalurTeks[nama]; ok && len(x.Args) > j.arg {
					// lapor ada dua macam: yang menerima satu teks jadi, dan yang menerima format beserta isinya.
					berisi := strings.HasSuffix(nama, "lapor") && len(x.Args) > 1
					catat(x.Args[j.arg], j.format || berisi, true)
				}
				// tambah(tingkat, bagian, saran, judul, ...) menyusun satu masalah di halaman Ringkasan.
				if l, ok := x.Fun.(*ast.Ident); ok && l.Name == "tambah" && len(x.Args) >= 4 {
					if a, ok := x.Args[0].(*ast.BasicLit); ok && (a.Value == `"bahaya"` || a.Value == `"awas"`) {
						catat(x.Args[2], false, true)
						catat(x.Args[3], true, true)
					}
				}
			case *ast.CompositeLit:
				if nama, ok := x.Type.(*ast.Ident); ok && nama.Name == "Galat" && len(x.Elts) == 2 {
					catat(x.Elts[1], false, true)
				}
				for _, e := range x.Elts {
					if kv, ok := e.(*ast.KeyValueExpr); ok {
						if k, ok := kv.Key.(*ast.Ident); ok && ruasTeks[k.Name] {
							catat(kv.Value, false, true)
						}
					}
				}
			}
			return true
		})
	}
	return wajib, semua
}

// ---- teks dari katalog plugin ----

var reTempat = regexp.MustCompile(`\{[a-z_.]+\}`)

// teksKatalog memungut nama, keterangan, dan petunjuk plugin dari plugin/daftar.json. Isian seperti {ip} diganti
// panel sebelum tampil, jadi teks yang memuatnya dicocokkan sebagai pola.
func teksKatalog(t *testing.T, wajib, semua kumpulanTeks) {
	b, err := pluginBawaan.ReadFile("plugin/daftar.json")
	if err != nil {
		t.Fatal(err)
	}
	var isi any
	if err := json.Unmarshal(b, &isi); err != nil {
		t.Fatal(err)
	}
	kalimat := func(s string) bool {
		return strings.Contains(strings.TrimSpace(s), " ") && strings.IndexFunc(s, unicode.IsLetter) >= 0
	}
	var jalan func(kunci string, x any)
	jalan = func(kunci string, x any) {
		switch v := x.(type) {
		case string:
			harus := false
			switch kunci {
			case "ket", "judul", "isi":
				harus = strings.IndexFunc(v, unicode.IsLetter) >= 0
			case "nama", "pilihan":
				harus = kalimat(v)
			}
			if reTempat.MatchString(v) {
				p := reTempat.ReplaceAllString(strings.ReplaceAll(v, "%", "%%"), "%s")
				semua.tambah(p, true)
				if harus && kalimat(reTempat.ReplaceAllString(v, "")) {
					wajib.tambah(p, true)
				}
				return
			}
			semua.tambah(v, false)
			if harus {
				wajib.tambah(v, false)
			}
		case []any:
			for _, y := range v {
				jalan(kunci, y)
			}
		case map[string]any:
			for k, y := range v {
				jalan(k, y)
			}
		}
	}
	jalan("", isi)
}

// ---- pemindai JavaScript ----

// pemisahKonteks memisahkan teks dari konteksnya di kunci kamus, lihat tj di web/bahasa.js.
const pemisahKonteks = "@@"

type teksJS struct {
	kunci string // teks apa adanya; untuk template, isiannya ditulis {0}, {1}
	pola  string // sama, tetapi isiannya ditulis %s
	tj    bool   // dibungkus tj
}

// pindaiJS memungut semua teks di satu berkas JavaScript. Cukup untuk gaya kode panel ini: komentar, teks berkutip,
// template (termasuk yang bersarang), dan regex dilewati dengan benar. tj yang tidak diberi teks tetap ditolak,
// karena teks seperti itu tidak akan pernah masuk kamus.
func pindaiJS(src string) ([]teksJS, error) {
	var out []teksJS
	var galatnya error
	i, n := 0, len(src)
	huruf := func(c byte) bool {
		return c == '_' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	baris := func(di int) int { return strings.Count(src[:di], "\n") + 1 }
	// tanda memberi tanda (bukan spasi) tepat sebelum letak di, untuk mengenali tj( dan tj`.
	sebelum := func(di int) string {
		j := di
		for j > 0 && (src[j-1] == ' ' || src[j-1] == '\n' || src[j-1] == '\t' || src[j-1] == '\r') {
			j--
		}
		if j >= 3 && src[j-3:j] == "tj(" && (j == 3 || !huruf(src[j-4]) && src[j-4] != '.') {
			return "tj("
		}
		return ""
	}
	var kode func(dalamTemplate bool)
	var template func() []string
	teks := func(q byte) string {
		awal := i + 1
		for i++; i < n && src[i] != q; i++ {
			if src[i] == '\\' {
				i++
			}
		}
		i++
		return matangJS(src[awal:min(i-1, n)])
	}
	template = func() []string {
		var bagian []string
		awal := i
		for i < n {
			switch {
			case src[i] == '\\':
				i += 2
			case src[i] == '`':
				bagian = append(bagian, matangJS(src[awal:i]))
				i++
				return bagian
			case src[i] == '$' && i+1 < n && src[i+1] == '{':
				bagian = append(bagian, matangJS(src[awal:i]))
				i += 2
				kode(true)
				awal = i
			default:
				i++
			}
		}
		return append(bagian, "")
	}
	kode = func(dalamTemplate bool) {
		dalam, akhir := 0, ""
		bisaRegex := func() bool {
			if akhir == "" || strings.ContainsAny(akhir[len(akhir)-1:], "(,=:[!&|?{};+-*%<>~^}") {
				return true
			}
			switch akhir {
			case "return", "typeof", "case", "in", "of", "delete", "void", "throw", "new", "else", "do":
				return true
			}
			return false
		}
		for i < n {
			c := src[i]
			switch {
			case c == '/' && i+1 < n && src[i+1] == '/':
				for i < n && src[i] != '\n' {
					i++
				}
			case c == '/' && i+1 < n && src[i+1] == '*':
				if j := strings.Index(src[i+2:], "*/"); j >= 0 {
					i += j + 4
				} else {
					i = n
				}
			case c == '/' && bisaRegex():
				kelas := false
				for i++; i < n && (src[i] != '/' || kelas); i++ {
					switch src[i] {
					case '\\':
						i++
					case '[':
						kelas = true
					case ']':
						kelas = false
					}
				}
				for i++; i < n && src[i] >= 'a' && src[i] <= 'z'; i++ {
				}
				akhir = ")"
			case c == '\'' || c == '"':
				di, tj := i, sebelum(i) == "tj("
				s := teks(c)
				kunci := s
				if tj {
					lompat := func() {
						for i < n && (src[i] == ' ' || src[i] == '\n') {
							i++
						}
					}
					lompat()
					if i+1 < n && src[i] == ',' { // tj('teks', 'konteks')
						i++
						lompat()
						if i < n && (src[i] == '\'' || src[i] == '"') {
							kunci += pemisahKonteks + teks(src[i])
							lompat()
						}
					}
					if i >= n || src[i] != ')' || strings.Contains(s, pemisahKonteks) {
						galatnya = fmt.Errorf("baris %d: tj hanya menerima satu teks tetap (boleh dengan satu konteks), tanpa disambung", baris(di))
					}
				}
				out = append(out, teksJS{kunci: kunci, pola: s, tj: tj})
				akhir = ")"
			case c == '`':
				di := i
				tag := ""
				if j := di; j > 0 && huruf(src[j-1]) {
					for j > 0 && (huruf(src[j-1]) || src[j-1] == '.') {
						j--
					}
					tag = src[j:di]
				}
				i++
				bagian := template()
				var k, p strings.Builder
				berisian := len(bagian) > 1
				for x, s := range bagian {
					if x > 0 {
						fmt.Fprintf(&k, "{%d}", x-1)
						p.WriteString("%s")
					}
					k.WriteString(s)
					if berisian {
						s = strings.ReplaceAll(s, "%", "%%")
					}
					p.WriteString(s)
				}
				if tag == "" || tag == "tj" {
					out = append(out, teksJS{kunci: k.String(), pola: p.String(), tj: tag == "tj"})
				}
				akhir = ")"
			case c == '{':
				dalam++
				akhir = "{"
				i++
			case c == '}':
				if dalamTemplate && dalam == 0 {
					i++
					return
				}
				dalam--
				akhir = "}"
				i++
			case c == ' ' || c == '\n' || c == '\t' || c == '\r':
				i++
			case huruf(c):
				awal := i
				for i < n && huruf(src[i]) {
					i++
				}
				akhir = src[awal:i]
				// tj(nama) tidak bisa dipungut: isinya baru diketahui saat halaman jalan.
				if akhir == "tj" && (awal == 0 || src[awal-1] != '.') && i < n && src[i] == '(' {
					j := i + 1
					for j < n && (src[j] == ' ' || src[j] == '\n') {
						j++
					}
					if j < n && src[j] != '\'' && src[j] != '"' {
						galatnya = fmt.Errorf("baris %d: tj harus diberi teks tetap; untuk teks dari server pakai tjs", baris(awal))
					}
				}
			default:
				akhir = string(c)
				i++
			}
		}
	}
	kode(false)
	return out, galatnya
}

// matangJS menyelesaikan tanda lolos di dalam teks JavaScript, misalnya \n dan \u00e9.
func matangJS(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch c := s[i]; c {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case 'b':
			b.WriteByte('\b')
		case 'f':
			b.WriteByte('\f')
		case 'v':
			b.WriteByte('\v')
		case '0':
			b.WriteByte(0)
		case '\n':
		case 'x':
			if v, err := strconv.ParseUint(s[i+1:min(i+3, len(s))], 16, 8); err == nil {
				b.WriteRune(rune(v))
				i += 2
			}
		case 'u':
			akhir := i + 5
			angka := s[i+1 : min(akhir, len(s))]
			if i+1 < len(s) && s[i+1] == '{' {
				if j := strings.IndexByte(s[i:], '}'); j > 0 {
					akhir, angka = i+j+1, s[i+2:i+j]
				}
			}
			if v, err := strconv.ParseUint(angka, 16, 32); err == nil {
				b.WriteRune(rune(v))
				i = akhir - 1
			}
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

func TestPindaiJS(t *testing.T) {
	src := "// tj('komentar')\n" +
		"const a = tj('Simpan'), b = tj`Hapus ${nama}?`, c = tj`${n} dari ${tj('semua')} \\`itu\\``;\n" +
		"const re = /['\"`]/g, d = x / 2, e = 'bukan', f = `port ${p}`;\n" +
		"obj.tj('bukan juga'); tjs(pesan); const g = tj('It\\'s'), k = tj('Menyala', 'sejak');\n"
	l, err := pindaiJS(src)
	if err != nil {
		t.Fatal(err)
	}
	var dapat []string
	for _, x := range l {
		if x.tj {
			dapat = append(dapat, x.kunci)
		}
	}
	sort.Strings(dapat)
	mau := []string{"Hapus {0}?", "It's", "Menyala@@sejak", "Simpan", "semua", "{0} dari {1} `itu`"}
	if strings.Join(dapat, "|") != strings.Join(mau, "|") {
		t.Errorf("dapat %q, mau %q", dapat, mau)
	}
	for _, salah := range []string{"tj(nama)", "tj('a' + b)", "tj('a', b)", "tj('a', 'b', 'c')", "tj('a@@b')"} {
		if _, err := pindaiJS(salah); err == nil {
			t.Errorf("%s seharusnya ditolak", salah)
		}
	}
}

func TestBentukTeksGo(t *testing.T) {
	f, err := parser.ParseExpr(`"Membuat aplikasi " + n + " (100%)"`)
	if err != nil {
		t.Fatal(err)
	}
	if s, berpola, _ := bentuk(uraikan(f), false); s != "Membuat aplikasi %s (100%%)" || !berpola {
		t.Errorf("dapat %q, berpola %v", s, berpola)
	}
	f, _ = parser.ParseExpr(`"sudah 100%% penuh"`)
	if s, berpola, _ := bentuk(uraikan(f), true); s != "sudah 100% penuh" || berpola {
		t.Errorf("dapat %q, berpola %v", s, berpola)
	}
	if err := cekPola("aplikasi %s memakai %d MB", "%[2]d MB used by app %[1]s"); err != nil {
		t.Error(err)
	}
	if cekPola("aplikasi %s tidak ada", "app %s and %s") == nil || cekIsian("Hapus {0}?", "Delete {1}?") == nil || cekIsian("Ketik ", "Type") == nil {
		t.Error("terjemahan yang salah isian atau spasinya seharusnya ditolak")
	}
}
