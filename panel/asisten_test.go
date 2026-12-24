package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const jpegUji = "\xff\xd8\xff\xe0uji"

// asistenUji memasang plugin asisten dan mengarahkannya ke mesin tiruan.
func asistenUji(t *testing.T, mesin http.HandlerFunc) *uji {
	t.Helper()
	u := buatUji(t)
	if r, _ := u.web("GET", "/api/v1/asisten", nil); r.StatusCode != 409 {
		t.Fatalf("asisten terbuka tanpa plugin: %d", r.StatusCode)
	}
	if x := u.selesai("POST", "/api/v1/plugin/asisten", map[string]any{"setelan": map[string]any{"panggilan": "Budi"}}); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	s := httptest.NewServer(mesin)
	t.Cleanup(s.Close)
	x, err := u.p.bacaPlugin("asisten")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fmt.Sscanf(s.URL, "http://127.0.0.1:%d", &x.Port)
	if err := u.p.simpanPlugin(x); err != nil {
		t.Fatal(err)
	}
	u.p.demo = false
	for i := range daftarModelAsisten {
		for _, b := range daftarModelAsisten[i].berkas {
			tulis(t, u.p.folderModel(x, &daftarModelAsisten[i]), b.nama, "model")
		}
	}
	return u
}

func (u *uji) tungguAsisten(t *testing.T) {
	t.Helper()
	for i := 0; i < 400; i++ {
		if u.p.asisten.lihat()["sibuk"] == false {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("jawaban tidak kunjung selesai")
}

func TestAsistenObrolan(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var diminta []string
	u := asistenUji(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		diminta = append(diminta, r.Header.Get("Authorization")+" "+string(b))
		mu.Unlock()
		_, _ = io.WriteString(w, "data: {\"choices\":[],\"prompt_progress\":{\"total\":10,\"processed\":5}}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"Halo \"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"Budi\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	})
	// Persiapan memuat model lebih dulu, dan tidak diulang selama modelnya masih di RAM.
	for i := 0; i < 2; i++ {
		if r, isi := u.web("POST", "/api/v1/asisten/siapkan", nil); r.StatusCode != 200 {
			t.Fatalf("%d %s", r.StatusCode, isi)
		}
	}
	if len(diminta) != 1 || !strings.Contains(diminta[0], `"max_tokens":1,`) {
		t.Fatalf("persiapan: %v", diminta)
	}
	diminta = nil
	foto := awalanJPEG + base64.StdEncoding.EncodeToString([]byte(jpegUji))
	r, isi := u.web("POST", "/api/v1/asisten/kirim", map[string]any{"isi": "ini gambar apa?", "gambar": foto})
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, isi)
	}
	id, _ := urai(t, isi)["id"].(string)
	u.tungguAsisten(t)
	o, err := u.p.bacaObrolan(id)
	if err != nil || len(o.Pesan) != 2 || o.Pesan[1].Isi != "Halo Budi" || o.Pesan[1].Galat != "" || o.Judul != "ini gambar apa?" {
		t.Fatalf("%v %+v", err, o)
	}
	if !strings.HasPrefix(diminta[0], "Bearer ") || !strings.Contains(diminta[0], foto) || !strings.Contains(diminta[0], "Nama pengguna: Budi") {
		t.Errorf("permintaan ke mesin: %s", diminta[0])
	}
	if _, isi := u.web("GET", "/api/v1/asisten/obrolan/"+id, nil); !strings.Contains(isi, foto) {
		t.Errorf("gambar tidak ikut dibaca: %s", isi)
	}
	if r, _ := u.web("POST", "/api/v1/asisten/kirim", map[string]any{"id": id, "isi": "lalu?"}); r.StatusCode != 200 {
		t.Fatal(r.StatusCode)
	}
	u.tungguAsisten(t)
	if o, _ := u.p.bacaObrolan(id); len(o.Pesan) != 4 {
		t.Errorf("obrolan tidak berlanjut: %+v", o)
	}
	if r, _ := u.web("PUT", "/api/v1/asisten/obrolan/"+id, map[string]any{"judul": "Rumah"}); r.StatusCode != 200 {
		t.Error(r.StatusCode)
	}
	if _, isi := u.web("GET", "/api/v1/asisten", nil); !strings.Contains(isi, `"judul":"Rumah"`) || strings.Contains(isi, "Halo Budi") {
		t.Errorf("daftar: %s", isi)
	}

	// Obrolan bersifat pribadi: token baca, MCP, dan riwayat panel tidak memuatnya.
	if r, _ := u.api("baca", "GET", "/api/v1/asisten/obrolan/"+id, nil); r.StatusCode != 403 {
		t.Errorf("token baca bisa membaca obrolan: %d", r.StatusCode)
	}
	if _, m := u.mcp("penuh", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"asisten_obrolan","arguments":{"id":"`+id+`"}}}`); m["error"] == nil {
		t.Errorf("obrolan terbaca lewat MCP: %v", m)
	}
	for _, x := range []map[string]any{{"isi": " "}, {"isi": "a", "gambar": "data:image/png;base64,AAAA"}, {"id": "../../panel", "isi": "a"}, {"id": "aaaaaaaaaaaa", "isi": "a"}} {
		if r, _ := u.web("POST", "/api/v1/asisten/kirim", x); r.StatusCode < 400 || r.StatusCode >= 500 {
			t.Errorf("%v diterima: %d", x, r.StatusCode)
		}
	}
	u.tungguAsisten(t)
	if r, _ := u.web("DELETE", "/api/v1/asisten/obrolan/"+id, nil); r.StatusCode != 200 {
		t.Error(r.StatusCode)
	}
	if l, _ := os.ReadDir(u.p.folderAsisten()); len(l) != 0 {
		t.Errorf("sisa obrolan yang dihapus: %v", l)
	}
}

func TestAsistenHenti(t *testing.T) {
	t.Parallel()
	mulai := make(chan struct{}, 1)
	u := asistenUji(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Separuh\"}}]}\n\n")
		w.(http.Flusher).Flush()
		mulai <- struct{}{}
		<-r.Context().Done()
	})
	_, isi := u.web("POST", "/api/v1/asisten/kirim", map[string]any{"isi": "cerita panjang"})
	id, _ := urai(t, isi)["id"].(string)
	<-mulai
	if r, _ := u.web("POST", "/api/v1/asisten/kirim", map[string]any{"isi": "lagi"}); r.StatusCode != 409 {
		t.Errorf("dua jawaban sekaligus: %d", r.StatusCode)
	}
	for i := 0; i < 200 && u.p.asisten.lihat()["teks"] != "Separuh"; i++ {
		time.Sleep(5 * time.Millisecond)
	}
	if r, _ := u.web("POST", "/api/v1/asisten/henti", nil); r.StatusCode != 200 {
		t.Error(r.StatusCode)
	}
	u.tungguAsisten(t)
	if o, err := u.p.bacaObrolan(id); err != nil || len(o.Pesan) != 2 || o.Pesan[1].Isi != "Separuh" || !o.Pesan[1].Terpotong {
		t.Errorf("%v %+v", err, o)
	}
	// Dihapus beserta datanya: riwayat di folder panel ikut hilang.
	u.p.demo = true
	if x := u.selesai("DELETE", "/api/v1/plugin/asisten?hapus_data=true", nil); x.Keadaan != "selesai" {
		t.Errorf("%+v", x)
	}
	if _, err := os.Stat(u.p.folderAsisten()); err == nil {
		t.Error("riwayat obrolan tertinggal")
	}
}

func TestAsistenDengar(t *testing.T) {
	t.Parallel()
	u := asistenUji(t, func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("model") != modelSuara || r.MultipartForm.File["file"] == nil {
			w.WriteHeader(400)
			return
		}
		_, _ = io.WriteString(w, `{"text":"language Indonesian<asr_text>ingatkan saya "}`)
	})
	wav := base64.StdEncoding.EncodeToString(append([]byte("RIFF\x24\x00\x00\x00WAVEfmt "), make([]byte, 40)...))
	x := u.selesai("POST", "/api/v1/asisten/dengar", map[string]any{"suara": wav})
	if m, _ := x.Hasil.(map[string]any); m["teks"] != "ingatkan saya" {
		t.Errorf("%+v", x)
	}
	if r, _ := u.web("POST", "/api/v1/asisten/dengar", map[string]any{"suara": "AAAA"}); r.StatusCode != 400 {
		t.Error(r.StatusCode)
	}
}

func TestAliranAsisten(t *testing.T) {
	t.Parallel()
	diam := func(string, string) {}
	if _, err := bacaAliran(strings.NewReader("data: {\"choices\":[{\"delta\":{\"content\":\"a\"}}]}\n\n"), diam); err == nil {
		t.Error("aliran yang putus harus dianggap gagal")
	}
	if _, err := bacaAliran(strings.NewReader("data: {\"error\":{\"message\":\"penuh\"}}\n\n"), diam); err == nil || !strings.Contains(err.Error(), "penuh") {
		t.Errorf("%v", err)
	}
	if x, err := bacaAliran(strings.NewReader("data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"length\"}]}\n\ndata: [DONE]\n"), diam); err != nil || !x {
		t.Errorf("%v %v", x, err)
	}
}

func TestSusunPesan(t *testing.T) {
	t.Parallel()
	w := time.Date(2026, 12, 24, 17, 5, 0, 0, time.Local)
	for isi, mau := range map[string]string{"besok hari apa?": "(Sekarang Kamis, 24 Desember 2026, pukul 17.05.) besok hari apa?", "halo": "halo", "jamu kunyit": "jamu kunyit"} {
		if m := susunPesan([]PesanObrolan{{Peran: "pengguna", Isi: isi, Waktu: w}}, "p", nil); m[1]["content"] != mau {
			t.Errorf("%q menjadi %q", isi, m[1]["content"])
		}
	}
	l := []PesanObrolan{}
	awal := map[string]bool{}
	for i := 0; i < 40; i++ {
		l = append(l, PesanObrolan{Peran: "pengguna", Isi: fmt.Sprintf("%03d", i) + strings.Repeat("a", 300), Gambar: map[bool]string{true: fmt.Sprint(i)}[i == 38 || i == 39]})
		m := susunPesan(l, "p", func(s string) string { return "data:" + s })
		b, _ := json.Marshal(m)
		if len(b) > 2*hurufKonteks || m[1]["role"] != "user" {
			t.Fatalf("pesan ke-%d: %d byte, diawali %v", i, len(b), m[1]["role"])
		}
		if i == 39 && (strings.Contains(string(b), "data:38") || !strings.Contains(string(b), "data:39") || !strings.Contains(string(b), "[gambar] 038")) {
			t.Error("hanya gambar terakhir yang boleh ikut")
		}
		if s, ok := m[1]["content"].(string); ok {
			awal[s[:3]] = true
		}
		l = append(l, PesanObrolan{Peran: "asisten", Isi: strings.Repeat("b", 300)}, PesanObrolan{Peran: "asisten", Galat: "gagal"})
	}
	if len(awal) > 10 {
		t.Errorf("awalan percakapan berganti %d kali, jadi mesinnya terus menghitung ulang", len(awal))
	}
}

func TestUnduhModel(t *testing.T) {
	t.Parallel()
	isi := strings.Repeat("model ", 1000)
	h := sha256.Sum256([]byte(isi))
	var rentang []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rentang = append(rentang, r.Header.Get("Range"))
		http.ServeContent(w, r, "m", time.Time{}, strings.NewReader(isi))
	}))
	defer s.Close()
	tujuan := filepath.Join(t.TempDir(), "model.gguf")
	b := berkasModel{"model.gguf", s.URL, hex.EncodeToString(h[:]), int64(len(isi))}
	ambil := func() error { return ambilModel(contextUji, b, tujuan, func(int64) {}) }
	if err := os.WriteFile(tujuan+".unduh", []byte(isi[:2500]), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ambil(); err != nil || rentang[0] != "bytes=2500-" {
		t.Fatalf("%v %v", err, rentang)
	}
	if x, _ := os.ReadFile(tujuan); string(x) != isi {
		t.Error("isi model berbeda setelah dilanjutkan")
	}
	b.sidik = strings.Repeat("0", 64)
	_ = os.Remove(tujuan)
	if err := ambil(); err == nil {
		t.Error("model dengan sidik salah diterima")
	}
	if l, _ := os.ReadDir(filepath.Dir(tujuan)); len(l) != 0 {
		t.Errorf("sisa unduhan yang salah: %v", l)
	}
}
