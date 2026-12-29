package main

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func kamusUji() *kamus {
	k := &kamus{nomor: make([]int16, 0x400), urai: map[rune]string{'é': "e\u0301", '𝓡': "R"}}
	for i := range k.nomor {
		k.nomor[i] = -1
		if i >= 32 && i < 127 || i == 0x301 {
			k.nomor[i] = int16(i)
		}
	}
	return k
}

func TestRapikan(t *testing.T) {
	k := kamusUji()
	for asal, mau := range map[string]string{
		"  Halo   “Rian”  ": "Halo Rian",
		"𝓡ian café":         "Rian cafe\u0301",
		"a—b</id> [x]":      "a-b id x",
		"jangan’ \n\tpergi": "jangan' pergi",
	} {
		if h := k.rapikan(asal); h != mau {
			t.Errorf("%q menjadi %q, seharusnya %q", asal, h, mau)
		}
	}
	h := k.huruf("Hai", "id")
	if s := "<id>Hai.</id>"; len(h) != len(s) || h[4] != 'H' {
		t.Errorf("huruf: %v", h)
	}
}

func TestPotong(t *testing.T) {
	k := kamusUji()
	for _, kosong := range []string{"", "   ", "🔥🔥", "...", "你好"} {
		if l := k.potong(kosong); l != nil {
			t.Errorf("%q seharusnya tidak dibacakan: %q", kosong, l)
		}
	}
	for _, teks := range []string{strings.Repeat("Ini kalimat biasa, lumayan panjang. ", 25), strings.Repeat("tanpatitik ", 60), strings.Repeat("a", 900), strings.Repeat("é", 500)} {
		l := k.potong(teks)
		for _, x := range l {
			if n := utf8.RuneCountInString(x); n == 0 || n > maksPotong || !utf8.ValidString(x) {
				t.Errorf("potongan %d huruf: %q", n, x)
			}
		}
		rapat := func(s string) string { return strings.ReplaceAll(s, " ", "") }
		if rapat(strings.Join(l, "")) != rapat(k.rapikan(teks)) {
			t.Errorf("ada huruf yang hilang dari %.20q", teks)
		}
	}
	if l := k.potong("Halo Rian. Apa kabar?"); len(l) != 1 {
		t.Errorf("teks pendek ikut dipotong: %q", l)
	}
}

func TestWAV(t *testing.T) {
	b := buatWAV([][]float32{{0, 1.9, -1.9}, {0.5}})
	if string(b[:4]) != "RIFF" || int(binary.LittleEndian.Uint32(b[40:])) != len(b)-44 || int(binary.LittleEndian.Uint32(b[4:])) != len(b)-8 {
		t.Fatal("kepala WAV salah")
	}
	if p := int16(binary.LittleEndian.Uint16(b[46:])); p < 31000 || p > 31200 {
		t.Errorf("suara yang kelewat keras tidak dikecilkan: %d", p)
	}
	if len(b) != 44+2*(4+hz/5) {
		t.Errorf("panjangnya %d", len(b))
	}
}

func layananUji(t *testing.T) (*layanan, *httptest.Server) {
	t.Helper()
	s, err := buatLayanan(&juru{kamus: kamusUji(), gaya: map[string]*gaya{"F1": {}}, bahasa: "id"}, t.TempDir(), "sandi-dari-panel", "F1", 2)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewServer(s.buatWeb())
	t.Cleanup(w.Close)
	return s, w
}

func minta(t *testing.T, cara, alamat, isi string, kepala map[string]string) (int, string, http.Header) {
	t.Helper()
	q, _ := http.NewRequest(cara, alamat, strings.NewReader(isi))
	for k, v := range kepala {
		q.Header.Set(k, v)
	}
	r, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(q)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(b), r.Header
}

func TestMasuk(t *testing.T) {
	s, w := layananUji(t)
	if n, b, _ := minta(t, "GET", w.URL+"/api/keadaan", "", nil); n != 401 || strings.Contains(b, s.kunci) {
		t.Fatalf("tanpa masuk: %d %s", n, b)
	}
	if n, _, _ := minta(t, "GET", w.URL+"/masuk?izin="+buatIzin("sandi-lain", "masuk", time.Minute), "", nil); n != 401 {
		t.Errorf("izin palsu diterima: %d", n)
	}
	izin := w.URL + "/masuk?izin=" + buatIzin(s.sandi, "masuk", time.Minute)
	n, _, h := minta(t, "GET", izin, "", nil)
	if n != 303 {
		t.Fatalf("izin panel ditolak: %d", n)
	}
	if n, _, _ := minta(t, "GET", izin, "", nil); n != 401 {
		t.Errorf("izin bisa dipakai dua kali: %d", n)
	}
	kue := map[string]string{"Cookie": strings.Split(h.Get("Set-Cookie"), ";")[0]}
	n, b, _ := minta(t, "GET", w.URL+"/api/keadaan", "", kue)
	var x struct{ Kunci string }
	if json.Unmarshal([]byte(b), &x); n != 200 || x.Kunci != s.kunci {
		t.Errorf("keadaan: %d %s", n, b)
	}
	if n, _, _ := minta(t, "POST", w.URL+"/api/kunci", "", map[string]string{"Cookie": kue["Cookie"], "Origin": "http://jahat.example"}); n != 403 {
		t.Errorf("situs lain bisa mengganti kunci: %d", n)
	}
}

func TestKunciAPI(t *testing.T) {
	s, w := layananUji(t)
	k := map[string]string{"Authorization": "Bearer " + s.kunci}
	if n, _, _ := minta(t, "GET", w.URL+"/api/suara", "", map[string]string{"Authorization": "Bearer salah"}); n != 401 {
		t.Errorf("kunci salah diterima: %d", n)
	}
	if n, b, _ := minta(t, "GET", w.URL+"/api/suara", "", k); n != 200 || !strings.Contains(b, "F1") {
		t.Errorf("daftar suara: %d %s", n, b)
	}
	if n, b, _ := minta(t, "GET", w.URL+"/api/keadaan", "", k); n != 404 {
		t.Errorf("kunci API bisa membuka pengaturan: %d %s", n, b)
	}
	for _, isi := range []string{"", "[]", `{"teks":""}`, `{"teks":"` + strings.Repeat("a", maksTeks+1) + `"}`, `{"teks":"hai","mutu":99}`, `{"teks":"hai","cepat":0}`, `{"teks":"hai","suara":"../x"}`, `{"teks":"🔥"}`} {
		if n, b, _ := minta(t, "POST", w.URL+"/api/bicara", isi, k); n != 400 {
			t.Errorf("%.40s: %d %s", isi, n, b)
		}
	}
	lama := s.kunci
	if err := s.gantiKunci(); err != nil || s.kunci == lama {
		t.Fatal("kunci tidak berganti", err)
	}
	f, err := os.Stat(s.berkas)
	if err != nil || f.Mode().Perm() != 0o600 {
		t.Errorf("berkas kunci: %v %v", f.Mode(), err)
	}
	if b, _ := os.ReadFile(filepath.Join(filepath.Dir(s.berkas), "kunci")); string(b) != s.kunci {
		t.Error("kunci di berkas berbeda")
	}
}
