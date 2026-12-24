package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

type cliUji struct {
	*alatCLI
	tulisan  bytes.Buffer
	perintah []string
	keadaan  string // isi systemctl show
	gagal    string // awalan perintah systemctl yang gagal
}

func buatCLIUji(folder, keadaan string) *cliUji {
	c := &cliUji{keadaan: keadaan}
	c.alatCLI = &alatCLI{folder: folder, layanan: "uji.service", keluar: &c.tulisan, ip: func() string { return "192.168.7.7" },
		modul: &pluginDemo{mati: map[string]bool{"firewall": true}, belum: map[string]bool{}},
		sehat: func() error {
			if !strings.Contains(c.keadaan, "ActiveState=active") {
				return errors.New("panel belum menjawab")
			}
			return nil
		},
		systemctl: func(ctx context.Context, arg ...string) (string, error) {
			s := strings.Join(arg, " ")
			if c.gagal != "" && strings.HasPrefix(s, c.gagal) {
				return "", errors.New("systemctl gagal")
			}
			switch arg[0] {
			case "show":
				if slices.Contains(arg, "TriggeredBy") {
					return "uji.socket\n", nil
				}
				return c.keadaan, nil
			case "stop":
				c.keadaan = "LoadState=loaded\nActiveState=inactive\n"
			case "start":
				c.keadaan = "LoadState=loaded\nActiveState=active\n"
			}
			c.perintah = append(c.perintah, s)
			return "", nil
		}}
	return c
}

const (
	unitJalan    = "LoadState=loaded\nActiveState=active\n"
	unitBerhenti = "LoadState=loaded\nActiveState=inactive\n"
	unitTakAda   = "LoadState=not-found\nActiveState=inactive\n"
)

func TestResetSandi(t *testing.T) {
	t.Parallel()
	for _, k := range []struct {
		nama, keadaan, mau string
		perintah           []string
	}{
		{"berjalan", unitJalan, "Menghentikan panel sebentar", []string{"stop uji.service uji.socket", "start uji.service"}},
		{"berhenti", unitBerhenti, "systemctl start uji.service", nil},
		{"tidak terpasang", unitTakAda, "azzurapanel -data", nil},
	} {
		t.Run(k.nama, func(t *testing.T) {
			t.Parallel()
			u := buatUji(t)
			token := u.p.simpan.Lihat().Token
			_ = u.p.simpan.Ubah(func(d *Data) error {
				d.DuaLangkah = &DuaLangkah{Rahasia: base32Polos.EncodeToString(acak(20))}
				return nil
			})
			// Sisa kode lama tidak boleh berlaku lagi.
			_ = os.WriteFile(u.p.berkasKode(), []byte("00000000\n"), 0o600)
			c := buatCLIUji(u.p.folder, k.keadaan)
			if err := c.resetSandi(); err != nil {
				t.Fatal(err)
			}
			out := c.tulisan.String()
			if !slices.Equal(c.perintah, k.perintah) || !strings.Contains(out, k.mau) || !strings.Contains(out, "Token API tidak dihapus") {
				t.Errorf("%v\n%s", c.perintah, out)
			}
			m := regexp.MustCompile(`http://192\.168\.7\.7:8088/#kode=(\d{8})\n`).FindStringSubmatch(out)
			if m == nil || m[1] == "00000000" {
				t.Fatalf("alamat tidak ada:\n%s", out)
			}
			p, err := buatPanel(u.p.folder, u.p.alat) // panel yang dimulai ulang
			if err != nil {
				t.Fatal(err)
			}
			if d := p.simpan.Lihat(); d.Sandi != nil || d.DuaLangkah != nil || len(d.Sesi) != 0 || len(d.Token) != 3 || d.Token[0].Hash != token[0].Hash {
				t.Errorf("data setelah reset: %+v", d)
			}
			u.p, u.s = p, httptest.NewServer(p)
			t.Cleanup(u.s.Close)
			if r, _ := u.web("GET", "/api/v1/server", nil); r.StatusCode != 401 {
				t.Errorf("sesi lama masih berlaku: %d", r.StatusCode)
			}
			if r, isi := u.api("baca", "GET", "/api/v1/panel/versi", nil); r.StatusCode != 200 {
				t.Errorf("token ikut hilang: %d %s", r.StatusCode, isi)
			}
			if r, isi := u.minta("POST", "/api/v1/siapkan", map[string]any{"kode": m[1], "sandi": "sandi-baru-uji-77"}, tajukWeb); r.StatusCode != http.StatusOK {
				t.Errorf("kode baru ditolak: %d %s", r.StatusCode, isi)
			}
		})
	}
}

func TestResetSandiGagal(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	c := buatCLIUji(u.p.folder, unitJalan)
	c.gagal = "stop"
	if err := c.resetSandi(); err == nil || !strings.Contains(err.Error(), "belum dihapus") {
		t.Error(err)
	}
	if s, _ := bukaSimpanan(u.p.folder); s.Lihat().Sandi == nil || !slices.Equal(c.perintah, []string{"start uji.service"}) {
		t.Error("sandi terhapus, atau panel tidak dinyalakan lagi", c.perintah)
	}
	// Panel menyala tetapi tidak menjawab: alamatnya tetap ditampilkan.
	c = buatCLIUji(u.p.folder, unitJalan)
	c.sehat = func() error { return errors.New("diam") }
	if err := c.resetSandi(); err == nil || !strings.Contains(err.Error(), "journalctl") || !strings.Contains(c.tulisan.String(), "#kode=") {
		t.Error(err, c.tulisan.String())
	}
	// Folder yang salah ketik tidak dibuatkan, dan data rusak tidak menghentikan panel.
	salah := filepath.Join(t.TempDir(), "tidak-ada")
	c = buatCLIUji(salah, unitJalan)
	if err := c.resetSandi(); err == nil || len(c.perintah) != 0 {
		t.Error(err, c.perintah)
	}
	if _, err := os.Stat(salah); err == nil {
		t.Error("folder dibuat")
	}
	rusak := t.TempDir()
	_ = os.WriteFile(filepath.Join(rusak, "panel.json"), []byte("{"), 0o600)
	c = buatCLIUji(rusak, unitJalan)
	if err := c.resetSandi(); err == nil || len(c.perintah) != 0 {
		t.Error(err, c.perintah)
	}
}

func TestInfoTanpaRahasia(t *testing.T) {
	t.Parallel()
	d := t.TempDir()
	const r = "RAHASIA-PALSU" // ada di semua nilai yang tidak boleh tampil
	kini := time.Now()
	s, _ := bukaSimpanan(d)
	if err := s.Ubah(func(x *Data) error {
		x.Sandi = &HashSandi{Garam: []byte(r + "-garam"), Putaran: 1000, Hash: []byte(r + "-hash")}
		x.Token = []Token{{ID: r + "-id", Nama: r + "-nama", Izin: "penuh", Hash: r + "-token", Dibuat: kini}}
		x.Sesi = []Sesi{{Hash: r + "-sesi", Dibuat: kini, Habis: kini.Add(time.Hour)}}
		x.Cloudflare = &AkunCloudflare{Token: r + "-cloudflare", ID: r + "-akun", Nama: r}
		x.Setelan.TanpaPerbarui = true
		x.ModulMati = []string{"container"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(d, "kode-awal"), []byte("73519462\n"), 0o600)
	_ = os.WriteFile(filepath.Join(d, "pembaruan.json"), []byte(`{"waktu":"2026-12-24T04:10:00Z","dari":"0.9.0","ke":"1.0.0","berhasil":false,"pesan":"sha256\u001b[2J tidak cocok"}`), 0o600)
	_ = os.WriteFile(filepath.Join(d, "pembaruan-cek.json"), []byte(`{"dicek":"2026-12-24T04:10:00Z","harian":"2026-12-24T04:10:00Z","terbaru":"9.1.0"}`), 0o600)
	isiFolder := func() string {
		l, _ := os.ReadDir(d)
		b, _ := os.ReadFile(filepath.Join(d, "panel.json"))
		out := string(b)
		for _, x := range l {
			out += x.Name() + "\n"
		}
		return out
	}
	awal := isiFolder()
	c := buatCLIUji(d, unitJalan)
	c.info()
	out := c.tulisan.String()
	// []byte di JSON berbentuk base64, jadi bentuk itu juga dicari.
	for _, x := range []string{r, "73519462", "UkFIQVNJQS", "\x1b"} {
		if strings.Contains(out, x) {
			t.Errorf("info menampilkan %q:\n%s", x, out)
		}
	}
	for _, x := range []string{"AzzuraPanel " + Versi, "http://192.168.7.7:8088", "https://192.168.7.7:8443", "sudah dibuat", "berjalan", "MariaDB", "gagal: sha256", "9.1.0 tersedia", d} {
		if !strings.Contains(out, x) {
			t.Errorf("info tanpa %q:\n%s", x, out)
		}
	}
	if strings.Contains(out, "Container") || strings.Contains(out, "Firewall") {
		t.Errorf("bagian yang mati disebut:\n%s", out)
	}
	if isiFolder() != awal || len(c.perintah) != 0 {
		t.Error("info mengubah sesuatu")
	}
}

func TestInfoTanpaData(t *testing.T) {
	t.Parallel()
	d := filepath.Join(t.TempDir(), "tidak-ada")
	c := buatCLIUji(d, unitTakAda)
	c.info()
	if out := c.tulisan.String(); !strings.Contains(out, "Belum ada data") || !strings.Contains(out, "tidak terpasang") {
		t.Error(out)
	}
	if _, err := os.Stat(d); err == nil {
		t.Error("info membuat folder data")
	}
	rusak := t.TempDir()
	_ = os.WriteFile(filepath.Join(rusak, "panel.json"), []byte("{rusak"), 0o600)
	c = buatCLIUji(rusak, unitBerhenti)
	c.gagal = "show"
	c.info()
	if out := c.tulisan.String(); !strings.Contains(out, "rusak, jadi") || !strings.Contains(out, "tidak diketahui") {
		t.Error(out)
	}
}
