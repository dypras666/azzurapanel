package main

import (
	"bytes"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestKodeTOTP(t *testing.T) {
	t.Parallel()
	// Vektor uji RFC 6238 untuk SHA1, enam angka terakhirnya.
	kunci := []byte("12345678901234567890")
	for detik, mau := range map[int64]string{59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130"} {
		if k := kodeTOTP(kunci, detik/langkahTOTP); k != mau {
			t.Errorf("detik %d: %s, seharusnya %s", detik, k, mau)
		}
	}
	rahasia, kini := base32Polos.EncodeToString(kunci), time.Unix(1111111109, 0)
	langkah := kini.Unix() / langkahTOTP
	for geser, mau := range map[int64]bool{-2: false, -1: true, 0: true, 1: true, 2: false} {
		if l, ok := cocokTOTP(rahasia, kodeTOTP(kunci, langkah+geser), kini, 0); ok != mau || ok && l != langkah+geser {
			t.Errorf("geser %d langkah: %v %d", geser, ok, l)
		}
	}
	if _, ok := cocokTOTP(rahasia, "081804", kini, langkah); ok {
		t.Error("kode yang sudah dipakai diterima lagi")
	}
	for _, k := range []string{"", "81804", "0818040", "abcdef"} {
		if _, ok := cocokTOTP(rahasia, k, kini, 0); ok {
			t.Errorf("kode %q diterima", k)
		}
	}
	if _, err := kunciTOTP("bukan base32!"); err == nil {
		t.Error("kunci rusak diterima")
	}
}

// kodeKini memberi kode yang sedang berlaku. geser dipakai untuk mendapat kode lain yang masih diterima.
func kodeKini(t *testing.T, rahasia string, geser int64) string {
	t.Helper()
	k, err := kunciTOTP(rahasia)
	if err != nil {
		t.Fatal(err)
	}
	return kodeTOTP(k, time.Now().Unix()/langkahTOTP+geser)
}

func TestDuaLangkah(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	masuk := func(isi map[string]any) (*http.Response, map[string]any) {
		r, b := u.minta("POST", "/api/v1/masuk", isi, tajukWeb)
		return r, urai(t, b)
	}
	if m := urai(t, lihat(u, "/api/v1/setelan")); m["dua_langkah"] != false || m["cadangan_jam"] == nil {
		t.Errorf("setelan awal: %v", m)
	}
	if r, _ := u.api("penuh", "POST", "/api/v1/dua-langkah/siapkan", nil); r.StatusCode != 403 {
		t.Errorf("token tidak boleh mengatur verifikasi dua langkah: %d", r.StatusCode)
	}
	r, isi := u.web("POST", "/api/v1/dua-langkah/siapkan", nil)
	if r.StatusCode != 200 {
		t.Fatalf("siapkan: %d %s", r.StatusCode, isi)
	}
	rahasia := urai(t, isi)["rahasia"].(string)
	if a := urai(t, isi)["alamat"].(string); !strings.HasPrefix(a, "otpauth://totp/AzzuraPanel:") || !strings.Contains(a, "secret="+rahasia) || len(a) > 130 {
		t.Errorf("alamat otpauth: %s", a)
	}
	if u.p.simpan.Lihat().DuaLangkah != nil {
		t.Fatal("belum boleh menyala sebelum kodenya terbukti")
	}
	lain, _ := masuk(map[string]any{"sandi": sandiUji})
	for nama, x := range map[string]map[string]any{
		"sandi salah":  {"sandi": "bukan-sandinya", "rahasia": rahasia, "kode": kodeKini(t, rahasia, 0)},
		"kode salah":   {"sandi": sandiUji, "rahasia": rahasia, "kode": "000000"},
		"kunci rusak":  {"sandi": sandiUji, "rahasia": "AAAA", "kode": kodeKini(t, rahasia, 0)},
		"kode pendek":  {"sandi": sandiUji, "rahasia": rahasia, "kode": "123"},
		"tanpa sandi":  {"rahasia": rahasia, "kode": kodeKini(t, rahasia, 0)},
		"tanpa apapun": {},
	} {
		if r, isi := u.web("POST", "/api/v1/dua-langkah", x); r.StatusCode != 400 && r.StatusCode != 403 || u.p.simpan.Lihat().DuaLangkah != nil {
			t.Errorf("%s: %d %s", nama, r.StatusCode, isi)
		}
	}
	u.p.batas.Berhasil("127.0.0.1")
	terpakai := kodeKini(t, rahasia, 0)
	r, isi = u.web("POST", "/api/v1/dua-langkah", map[string]any{"sandi": sandiUji, "rahasia": rahasia, "kode": terpakai})
	if r.StatusCode != 200 {
		t.Fatalf("nyalakan: %d %s", r.StatusCode, isi)
	}
	cadangan := urai(t, isi)["kode_cadangan"].([]any)
	if len(cadangan) != jumlahCadangan {
		t.Fatalf("kode cadangan: %v", cadangan)
	}
	b, _ := os.ReadFile(u.p.simpan.path)
	for _, k := range cadangan {
		if bytes.Contains(b, []byte(k.(string))) || bytes.Contains(b, []byte(rapikanKode(k.(string)))) {
			t.Error("kode cadangan tersimpan apa adanya")
		}
	}
	if r, _ := u.minta("GET", "/api/v1/sistem", nil, func(q *http.Request) { q.AddCookie(lain.Cookies()[0]) }); r.StatusCode != 401 {
		t.Errorf("perangkat lain harus dikeluarkan: %d", r.StatusCode)
	}
	if r, _ := u.web("GET", "/api/v1/sistem", nil); r.StatusCode != 200 {
		t.Errorf("sesi sendiri harus tetap: %d", r.StatusCode)
	}
	if m := urai(t, lihat(u, "/api/v1/setelan")); m["dua_langkah"] != true || m["kode_cadangan"] != float64(jumlahCadangan) {
		t.Errorf("setelan sesudah menyala: %v", m)
	}
	if r, _ := u.web("POST", "/api/v1/dua-langkah/siapkan", nil); r.StatusCode != 409 {
		t.Errorf("siapkan saat sudah menyala: %d", r.StatusCode)
	}
	if r, _ := u.api("baca", "GET", "/api/v1/sistem", nil); r.StatusCode != 200 {
		t.Errorf("token API tidak boleh terpengaruh: %d", r.StatusCode)
	}

	// Sandi saja tidak cukup lagi, dan permintaan kode tidak dihitung sebagai tebakan salah.
	for i := 0; i < 8; i++ {
		if r, m := masuk(map[string]any{"sandi": sandiUji}); r.StatusCode != 200 || m["butuh_kode"] != true || len(r.Cookies()) != 0 {
			t.Fatalf("sandi tanpa kode: %d %v", r.StatusCode, m)
		}
	}
	if r, m := masuk(map[string]any{"sandi": "bukan-sandinya", "kode": kodeKini(t, rahasia, 0)}); r.StatusCode != 403 || m["galat"] != "sandi salah" {
		t.Errorf("sandi salah dengan kode benar: %d %v", r.StatusCode, m)
	}
	if r, m := masuk(map[string]any{"sandi": sandiUji, "kode": "000000"}); r.StatusCode != 403 || m["galat"] != "kode verifikasi salah" || len(r.Cookies()) != 0 {
		t.Errorf("kode salah: %d %v", r.StatusCode, m)
	}
	// Kode yang dipakai saat menyalakan tidak berlaku lagi; kode langkah berikutnya masih diterima, tetapi hanya sekali.
	// Kodenya tidak dihitung ulang: kalau jam sudah masuk langkah berikutnya, hasilnya kode lain yang memang sah.
	if r, _ := masuk(map[string]any{"sandi": sandiUji, "kode": terpakai}); r.StatusCode != 403 {
		t.Errorf("kode dipakai ulang: %d", r.StatusCode)
	}
	u.p.batas.Berhasil("127.0.0.1")
	_ = u.p.simpan.Ubah(func(d *Data) error { d.DuaLangkah.Terakhir = 0; return nil })
	kode := kodeKini(t, rahasia, 0)
	if r, m := masuk(map[string]any{"sandi": sandiUji, "kode": kode[:3] + " " + kode[3:]}); r.StatusCode != 200 || len(r.Cookies()) != 1 {
		t.Fatalf("masuk dengan kode: %d %v", r.StatusCode, m)
	}
	if r, _ := masuk(map[string]any{"sandi": sandiUji, "kode": kode}); r.StatusCode != 403 {
		t.Errorf("kode yang sama dua kali: %d", r.StatusCode)
	}

	// Kode cadangan: sekali pakai.
	k := cadangan[0].(string)
	if r, m := masuk(map[string]any{"sandi": sandiUji, "kode": strings.ToUpper(k)}); r.StatusCode != 200 || len(r.Cookies()) != 1 {
		t.Fatalf("masuk dengan kode cadangan: %d %v", r.StatusCode, m)
	}
	if r, _ := masuk(map[string]any{"sandi": sandiUji, "kode": k}); r.StatusCode != 403 {
		t.Errorf("kode cadangan dipakai dua kali: %d", r.StatusCode)
	}
	if n := len(u.p.simpan.Lihat().DuaLangkah.Cadangan); n != jumlahCadangan-1 {
		t.Errorf("sisa kode cadangan: %d", n)
	}
	if c := u.p.riwayat.Terbaru(2)[1]; c.Aksi != "Masuk" || !strings.Contains(c.Isian, "kode cadangan, sisa 7") {
		t.Errorf("riwayat: %+v", c)
	}
	u.p.batas.Berhasil("127.0.0.1")
	if r, _ := u.web("POST", "/api/v1/dua-langkah/cadangan", map[string]any{"sandi": "bukan-sandinya"}); r.StatusCode != 403 {
		t.Errorf("kode cadangan baru dengan sandi salah: %d", r.StatusCode)
	}
	r, isi = u.web("POST", "/api/v1/dua-langkah/cadangan", map[string]any{"sandi": sandiUji})
	baru, _ := urai(t, isi)["kode_cadangan"].([]any)
	if r.StatusCode != 200 || len(baru) != jumlahCadangan {
		t.Fatalf("kode cadangan baru: %d %s", r.StatusCode, isi)
	}
	if r, _ := masuk(map[string]any{"sandi": sandiUji, "kode": cadangan[1]}); r.StatusCode != 403 {
		t.Errorf("kode cadangan lama masih berlaku: %d", r.StatusCode)
	}
	if r, _ := masuk(map[string]any{"sandi": sandiUji, "kode": baru[0]}); r.StatusCode != 200 {
		t.Errorf("kode cadangan baru ditolak: %d", r.StatusCode)
	}

	if r, _ := u.web("POST", "/api/v1/dua-langkah/matikan", map[string]any{"sandi": "bukan-sandinya"}); r.StatusCode != 403 || u.p.simpan.Lihat().DuaLangkah == nil {
		t.Errorf("matikan dengan sandi salah: %d", r.StatusCode)
	}
	if r, isi := u.web("POST", "/api/v1/dua-langkah/matikan", map[string]any{"sandi": sandiUji}); r.StatusCode != 200 || u.p.simpan.Lihat().DuaLangkah != nil {
		t.Fatalf("matikan: %d %s", r.StatusCode, isi)
	}
	if r, m := masuk(map[string]any{"sandi": sandiUji}); r.StatusCode != 200 || m["butuh_kode"] != nil || len(r.Cookies()) != 1 {
		t.Errorf("masuk sesudah dimatikan: %d %v", r.StatusCode, m)
	}
	if r, _ := u.web("POST", "/api/v1/dua-langkah/matikan", map[string]any{"sandi": sandiUji}); r.StatusCode != 409 {
		t.Errorf("matikan dua kali: %d", r.StatusCode)
	}
}

func lihat(u *uji, jalur string) string {
	u.Helper()
	r, isi := u.web("GET", jalur, nil)
	if r.StatusCode != 200 {
		u.Fatalf("%s: %d %s", jalur, r.StatusCode, isi)
	}
	return isi
}

// Menebak kode enam angka harus terkena batas percobaan yang sama dengan menebak sandi.
func TestTebakKode(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	_, hash := kodeCadanganBaru()
	rahasia := base32Polos.EncodeToString(acak(20))
	if err := u.p.simpan.Ubah(func(d *Data) error { d.DuaLangkah = &DuaLangkah{Rahasia: rahasia, Cadangan: hash}; return nil }); err != nil {
		t.Fatal(err)
	}
	coba := func(kode string) int {
		r, _ := u.minta("POST", "/api/v1/masuk", map[string]any{"sandi": sandiUji, "kode": kode}, tajukWeb)
		return r.StatusCode
	}
	for i := 0; i < 5; i++ {
		// Meminta kode di antaranya tidak boleh menghapus hitungan tebakan.
		if c := coba(""); c != 200 {
			t.Fatalf("minta kode: %d", c)
		}
		if c := coba("111111"); c != 403 {
			t.Fatalf("tebakan %d: %d", i, c)
		}
	}
	if c := coba(kodeKini(t, rahasia, 0)); c != 429 {
		t.Errorf("setelah 5 tebakan harus menunggu, juga dengan kode benar: %d", c)
	}
}
