package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// peramban adalah sisi browser dari satu sambungan terminal.
type peramban struct {
	*testing.T
	c net.Conn
	r *bufio.Reader
}

// bukaSoket meminta terminal dan memberi kode jawabannya. Sambungannya hanya ada kalau kodenya 101.
func (u *uji) bukaSoket(ubah func(*http.Request)) (*peramban, int) {
	u.Helper()
	a, _ := url.Parse(u.s.URL)
	c, err := net.Dial("tcp", a.Host)
	if err != nil {
		u.Fatal(err)
	}
	u.Cleanup(func() { c.Close() })
	_ = c.SetDeadline(time.Now().Add(20 * time.Second))
	r, _ := http.NewRequest("GET", u.s.URL+"/api/v1/terminal/sambung?kolom=100&baris=30", nil)
	for k, v := range map[string]string{"Connection": "keep-alive, Upgrade", "Upgrade": "websocket", "Sec-WebSocket-Version": "13", "Sec-WebSocket-Key": "dGhlIHNhbXBsZSBub25jZQ==", "Origin": u.s.URL} {
		r.Header.Set(k, v)
	}
	r.AddCookie(u.kue)
	if ubah != nil {
		ubah(r)
	}
	if err := r.Write(c); err != nil {
		u.Fatal(err)
	}
	p := &peramban{u.T, c, bufio.NewReader(c)}
	j, err := http.ReadResponse(p.r, r)
	if err != nil {
		u.Fatal(err)
	}
	if j.StatusCode == 101 && j.Header.Get("Sec-WebSocket-Accept") != "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=" { // contoh dari RFC 6455
		u.Errorf("kunci jawaban WebSocket salah: %q", j.Header.Get("Sec-WebSocket-Accept"))
	}
	return p, j.StatusCode
}

func (p *peramban) kirim(awal byte, isi string) {
	p.Helper()
	b := []byte{awal}
	if len(isi) < 126 {
		b = append(b, 0x80|byte(len(isi)))
	} else {
		b = binary.BigEndian.AppendUint16(append(b, 0x80|126), uint16(len(isi)))
	}
	samar := []byte{1, 2, 3, 4}
	b = append(b, samar...)
	for i := range isi {
		b = append(b, isi[i]^samar[i&3])
	}
	if _, err := p.c.Write(b); err != nil {
		p.Fatal(err)
	}
}

func (p *peramban) terima() (jenis byte, isi string, err error) {
	var k [2]byte
	if _, err := io.ReadFull(p.r, k[:]); err != nil {
		return 0, "", err
	}
	n := int(k[1])
	if n == 126 {
		var l [2]byte
		if _, err := io.ReadFull(p.r, l[:]); err != nil {
			return 0, "", err
		}
		n = int(binary.BigEndian.Uint16(l[:]))
	}
	b := make([]byte, n)
	_, err = io.ReadFull(p.r, b)
	return k[0] & 0x0f, string(b), err
}

// sampai membaca keluaran shell sampai teks yang dicari muncul.
func (p *peramban) sampai(cari string) {
	p.Helper()
	semua := ""
	for !strings.Contains(semua, cari) {
		jenis, isi, err := p.terima()
		if err != nil {
			p.Fatalf("%q tidak muncul: %v. Yang ada: %q", cari, err, semua)
		}
		if jenis == bingkaiData {
			semua += isi
		}
	}
}

// berakhir membaca sampai sambungan ditutup server dan memberi kabar terakhirnya.
func (p *peramban) berakhir() (akhir pesanTerminal) {
	p.Helper()
	for {
		jenis, isi, err := p.terima()
		if e, ok := err.(net.Error); ok && e.Timeout() {
			p.Fatal("terminal tidak ditutup")
		}
		if err != nil || jenis == bingkaiTutup {
			return akhir
		}
		if jenis == bingkaiTeks {
			_ = json.Unmarshal([]byte(isi), &akhir)
		}
	}
}

func TestTerminal(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	p, kode := u.bukaSoket(nil)
	if kode != 101 {
		t.Fatalf("terminal tidak terbuka: %d", kode)
	}
	p.sampai("# ")
	p.kirim(0x80|bingkaiData, "ukuran\r")
	p.sampai("100 kolom, 30 baris")
	p.kirim(0x80|bingkaiTeks, `{"kolom":120,"baris":40}`)
	p.kirim(bingkaiData, "uku") // satu pesan yang dipotong dua, dengan ping di tengahnya
	p.kirim(0x80|bingkaiPing, "halo")
	p.kirim(0x80, "ran\r")
	p.sampai("120 kolom, 40 baris")
	p.kirim(0x80|bingkaiTeks, "{}")
	for {
		if jenis, isi, err := p.terima(); err != nil {
			t.Fatal(err)
		} else if jenis == bingkaiTeks {
			if isi != "{}" {
				t.Errorf("sapaan dijawab %q", isi)
			}
			break
		}
	}
	p.kirim(0x80|bingkaiData, "exit\r")
	if a := p.berakhir(); !a.Akhir {
		t.Error("shell yang selesai tidak dikabarkan")
	}
	if c := u.p.riwayat.Terbaru(1); len(c) != 1 || c[0].Aksi != "Buka terminal" || c[0].Hasil != "berhasil" {
		t.Errorf("tidak tercatat di riwayat: %+v", c)
	}
}

func TestTerminalDitolak(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	for nama, x := range map[string]struct {
		kode int
		ubah func(*http.Request)
	}{
		"tanpa sesi": {401, func(r *http.Request) { r.Header.Del("Cookie") }},
		"token API": {403, func(r *http.Request) {
			r.Header.Del("Cookie")
			r.Header.Set("Authorization", "Bearer "+u.token["penuh"])
		}},
		"halaman lain":     {403, func(r *http.Request) { r.Header.Set("Origin", "https://jahat.example") }},
		"tanpa asal":       {403, func(r *http.Request) { r.Header.Del("Origin") }},
		"bukan WebSocket":  {400, func(r *http.Request) { r.Header.Del("Upgrade") }},
		"versi soket lain": {400, func(r *http.Request) { r.Header.Set("Sec-WebSocket-Version", "8") }},
	} {
		if _, kode := u.bukaSoket(x.ubah); kode != x.kode {
			t.Errorf("%s: %d, seharusnya %d", nama, kode, x.kode)
		}
	}
	if r, _ := u.api("penuh", "POST", "/api/v1/terminal", map[string]any{"sandi": sandiUji}); r.StatusCode != 403 {
		t.Errorf("token bisa membuka izin terminal: %d", r.StatusCode)
	}
	// Bingkai yang tidak disamarkan bukan dari browser.
	p, _ := u.bukaSoket(nil)
	_, _ = p.c.Write([]byte{0x80 | bingkaiData, 1, 'x'})
	p.berakhir()
}

func TestTerminalSandiLagi(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	setelUji(t, u.p, func(d *Data) {
		for i := range d.Sesi {
			d.Sesi[i].Dibuat = time.Now().Add(-umurSandiTerminal - time.Minute)
		}
	})
	boleh := func() any { _, isi := u.web("GET", "/api/v1/terminal", nil); return urai(t, isi)["boleh"] }
	if _, kode := u.bukaSoket(nil); kode != 403 || boleh() != false {
		t.Fatalf("sesi lama langsung bisa membuka terminal: %d", kode)
	}
	if r, isi := u.web("POST", "/api/v1/terminal", map[string]any{"sandi": "salah-sekali"}); r.StatusCode != 403 || boleh() != false {
		t.Errorf("sandi salah: %d %s", r.StatusCode, isi)
	}
	if r, isi := u.web("POST", "/api/v1/terminal", map[string]any{"sandi": sandiUji}); r.StatusCode != 200 || boleh() != true {
		t.Fatalf("sandi benar: %d %s", r.StatusCode, isi)
	}
	if _, kode := u.bukaSoket(nil); kode != 101 {
		t.Errorf("terminal tetap tertutup setelah sandi diketik: %d", kode)
	}
	// Dengan verifikasi dua langkah, sandi saja tidak cukup.
	setelUji(t, u.p, func(d *Data) {
		d.DuaLangkah = &DuaLangkah{Rahasia: "JBSWY3DPEHPK3PXP", Cadangan: []string{hashKunci("abcdefghjk")}}
	})
	for kode, mau := range map[string]int{"": 400, "000000": 403} {
		if r, isi := u.web("POST", "/api/v1/terminal", map[string]any{"sandi": sandiUji, "kode": kode}); r.StatusCode != mau {
			t.Errorf("kode %q: %d %s", kode, r.StatusCode, isi)
		}
	}
	if r, isi := u.web("POST", "/api/v1/terminal", map[string]any{"sandi": sandiUji, "kode": "abcde-fghjk"}); r.StatusCode != 200 {
		t.Errorf("kode cadangan: %d %s", r.StatusCode, isi)
	}
}

func TestTerminalDitutup(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	buka := func() *peramban {
		p, kode := u.bukaSoket(nil)
		if kode != 101 {
			t.Fatalf("terminal tidak terbuka: %d", kode)
		}
		p.sampai("# ")
		return p
	}
	l := []*peramban{}
	for i := 0; i < maksTerminal; i++ {
		l = append(l, buka())
	}
	p, _ := u.bukaSoket(nil)
	if a := p.berakhir(); !strings.Contains(a.Galat, "sudah ada 4 terminal") {
		t.Errorf("terminal kelima: %+v", a)
	}
	if r, isi := u.web("POST", "/api/v1/modul/terminal/matikan", nil); r.StatusCode != 200 {
		t.Fatalf("matikan: %d %s", r.StatusCode, isi)
	}
	for _, p := range l {
		p.berakhir()
	}
	if _, kode := u.bukaSoket(nil); kode != 409 {
		t.Errorf("bagian yang mati masih bisa dibuka: %d", kode)
	}
	_, isi := u.web("POST", "/api/v1/modul", map[string]any{"modul": []string{"terminal"}})
	u.tungguTugas(isi)
	for mulai := time.Now(); ; time.Sleep(5 * time.Millisecond) { // yang tadi ditutup dilepas dulu
		u.p.terminal.mu.Lock()
		n := len(u.p.terminal.buka)
		u.p.terminal.mu.Unlock()
		if n == 0 {
			break
		}
		if time.Since(mulai) > 10*time.Second {
			t.Fatalf("%d terminal masih tercatat", n)
		}
	}
	p = buka()
	if r, _ := u.web("POST", "/api/v1/keluar", nil); r.StatusCode != 200 {
		t.Fatal("tidak bisa keluar")
	}
	p.berakhir()
}
