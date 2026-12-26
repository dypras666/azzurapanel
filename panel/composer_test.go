package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSidikComposer(t *testing.T) {
	t.Parallel()
	sidik := func(json, kunci, seri string) string {
		f := petaUji("composer.json", "composer.lock")
		f["composer.json"].Data, f["composer.lock"].Data = []byte(json), []byte(kunci)
		if kunci == "" {
			delete(f, "composer.lock")
		}
		s, err := sidikComposer(f, seri)
		if err != nil {
			t.Errorf("%s: %v", json, err)
		}
		return s
	}
	const slim = `{"require":{"php":">=8.2","slim/slim":"^4"}}`
	for isi, butuh := range map[string]bool{
		`{"name":"toko/kasir"}`:                     false,
		`{"require":{"php":">=8.2","ext-pdo":"*"}}`: false,
		`{"require":[],"autoload":[]}`:              false,
		`{"autoload":{"psr-4":{"App\\":"src/"}}}`:   true,
		slim: true,
	} {
		if s := sidik(isi, "", "8.3"); (s != "") != butuh {
			t.Errorf("%s: sidik %q", isi, s)
		}
	}
	beda := map[string]bool{}
	for _, s := range []string{sidik(slim, "", "8.3"), sidik(slim, "", "8.4"), sidik(slim, "{}", "8.3"), sidik(slim, `{"a":1}`, "8.3"), sidik(slim+" ", "{}", "8.3")} {
		beda[s] = true
	}
	if len(beda) != 5 || sidik(slim, "{}", "8.3") != sidik(slim, "{}", "8.3") {
		t.Errorf("sidik harus berganti kalau composer.json, composer.lock, atau seri PHP-nya berganti: %v", beda)
	}
	if s, err := sidikComposer(petaUji("index.php"), "8.3"); s != "" || err != nil {
		t.Errorf("tanpa composer.json: %q %v", s, err)
	}
	if _, err := sidikComposer(petaUji("composer.json"), "8.3"); err == nil || !strings.Contains(err.Error(), "tidak terbaca") {
		t.Errorf("%v", err)
	}
}

func TestPasangComposer(t *testing.T) {
	t.Parallel()
	d := t.TempDir()
	if err := os.Mkdir(filepath.Join(d, folderKerja), 0o755); err != nil {
		t.Fatal(err)
	}
	kunci := filepath.Join(d, "composer.lock")
	const pasang, susunKelas = "install --no-dev --no-progress --prefer-dist --optimize-autoloader", "dump-autoload --optimize"
	jalan, galatnya := []string(nil), error(nil)
	composer := func(arg ...string) error {
		jalan = append(jalan, strings.Join(arg, " "))
		if jalan[len(jalan)-1] == susunKelas {
			return galatnya
		}
		if _, err := os.Stat(kunci); err != nil {
			if b, _ := os.ReadFile(filepath.Join(d, filepath.FromSlash(tandaComposer))); string(b) != tandaTanpaKunci {
				t.Errorf("composer.lock buatan Composer tidak ditandai: %q", b)
			}
			tulisUji(t, d, map[string]string{"composer.lock": "buatan Composer"})
		}
		tulisUji(t, d, map[string]string{"vendor/autoload.php": "<?php"})
		return galatnya
	}
	const slim, kunciUji = `{"require":{"slim/slim":"^4"}}`, `{"packages":[]}`
	for _, x := range []struct {
		nama  string
		isi   map[string]string
		seri  string
		ikut  bool
		galat error
		jalan string
	}{
		{"pertama kali", map[string]string{"composer.json": slim, "composer.lock": kunciUji}, "8.3", false, nil, pasang},
		{"tidak berubah", nil, "8.3", false, nil, susunKelas},
		{"daftar kelasnya gagal disusun", nil, "8.3", false, errors.New("skripnya gagal"), susunKelas},
		{"dicoba lagi", nil, "8.3", false, nil, susunKelas},
		{"composer.lock berganti", map[string]string{"composer.lock": kunciUji + " "}, "8.3", false, nil, pasang},
		{"composer.json berganti", map[string]string{"composer.json": slim + " "}, "8.3", false, nil, pasang},
		{"seri PHP berganti", nil, "8.4", false, nil, pasang},
		{"terputus di tengah", map[string]string{"composer.lock": kunciUji}, "8.4", false, errors.New("jaringan putus"), pasang},
		{"dikembalikan ke susunan sebelumnya", map[string]string{"composer.lock": kunciUji + " "}, "8.4", false, nil, pasang},
		{"vendor ikut di kode yang baru", map[string]string{"composer.lock": kunciUji}, "8.4", true, nil, ""},
		{"setelah vendor yang ikut itu", nil, "8.4", false, nil, ""},
		{"sekali lagi", nil, "8.4", false, nil, ""},
		{"tidak lagi memakai pustaka", map[string]string{"composer.json": "{}"}, "8.4", false, nil, ""},
	} {
		tulisUji(t, d, x.isi)
		jalan, galatnya = nil, x.galat
		if err := pasangComposer(d, x.seri, x.ikut, func(string, ...any) {}, composer); !errors.Is(err, x.galat) || strings.Join(jalan, "|") != x.jalan {
			t.Errorf("%s: %v, dijalankan %q", x.nama, err, jalan)
		}
	}
	// Folder vendor yang hilang atau belum lengkap selalu dipasang lagi.
	tulisUji(t, d, map[string]string{"composer.json": slim})
	if err := os.RemoveAll(filepath.Join(d, "vendor")); err != nil {
		t.Fatal(err)
	}
	galatnya = nil
	if err := pasangComposer(d, "8.4", true, func(string, ...any) {}, composer); err != nil || strings.Join(jalan, "|") != pasang {
		t.Errorf("%v, dijalankan %q", err, jalan)
	}
	// Tanpa composer.lock, versinya disusun di STB. Berkas buatannya tidak ditinggal, supaya paket yang ditambahkan nanti ikut disusun.
	if err := os.Remove(kunci); err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct{ isi, jalan string }{{slim, pasang}, {slim, susunKelas}, {slim + "\n", pasang}} {
		tulisUji(t, d, map[string]string{"composer.json": x.isi})
		jalan = nil
		if err := pasangComposer(d, "8.4", false, func(string, ...any) {}, composer); err != nil || strings.Join(jalan, "|") != x.jalan {
			t.Errorf("%v, dijalankan %q", err, jalan)
		}
		if _, err := os.Stat(kunci); err == nil {
			t.Error("composer.lock buatan panel tertinggal")
		}
	}
	// Kehabisan memori saat menyusun versi bisa diatasi pemiliknya, jadi pesannya menyebut caranya.
	galatnya = errMemoriComposer
	tulisUji(t, d, map[string]string{"composer.json": slim})
	if err := pasangComposer(d, "8.4", false, func(string, ...any) {}, composer); err == nil || !strings.Contains(err.Error(), "composer.lock") {
		t.Errorf("%v", err)
	}
	tulisUji(t, d, map[string]string{"composer.lock": kunciUji})
	if err := pasangComposer(d, "8.4", false, func(string, ...any) {}, composer); !errors.Is(err, errMemoriComposer) {
		t.Errorf("%v", err)
	}
	if b, _ := os.ReadFile(kunci); string(b) != kunciUji {
		t.Errorf("composer.lock milik kodenya berubah: %q", b)
	}
}

func TestVendorIkut(t *testing.T) {
	t.Parallel()
	d := t.TempDir()
	if vendorIkut(d)() {
		t.Error("folder vendor belum ada")
	}
	ikut := vendorIkut(d)
	tulisUji(t, d, map[string]string{berkasMuat: "lama"})
	if !ikut() {
		t.Error("folder vendor datang bersama kodenya")
	}
	ikut = vendorIkut(d)
	if ikut() {
		t.Error("folder vendor sisa pemasangan sebelumnya")
	}
	muat := filepath.Join(d, filepath.FromSlash(berkasMuat))
	if err := os.Chtimes(muat, time.Time{}, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if !ikut() {
		t.Error("folder vendor yang lama ditimpa kode baru")
	}
	// composer.lock yang tertinggal dari pemasangan yang terputus dibuang, sedangkan milik kodenya tidak pernah disentuh.
	for _, x := range []struct {
		tanda string
		ada   bool
	}{{tandaTanpaKunci, false}, {"", true}, {"sidik", true}} {
		tulisUji(t, d, map[string]string{"composer.lock": "{}", tandaComposer: x.tanda})
		vendorIkut(d)
		if adaBerkas(os.DirFS(d), "composer.lock") != x.ada || adaBerkas(os.DirFS(d), tandaComposer) != x.ada {
			t.Errorf("tanda %q: composer.lock ada %v", x.tanda, !x.ada)
		}
	}
}

// TestLuncurkanComposer memakai skrip sh sebagai PHP, jadi hanya bisa di Linux.
func TestLuncurkanComposer(t *testing.T) {
	t.Parallel()
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("butuh /bin/sh")
	}
	d := t.TempDir()
	catatan, err := os.Create(filepath.Join(d, "siap.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer catatan.Close()
	for _, x := range []struct{ skrip, galat, keluaran string }{
		{`echo "$@"; echo "$COMPOSER_MEMORY_LIMIT $COMPOSER_NO_INTERACTION$COMPOSER_NO_DEV $COMPOSER_AUTH"; mkdir "$COMPOSER_CACHE_DIR"`, "", d + "/composer install --no-dev\n512M 1 kunci\n"},
		{"echo ada paket yang tidak ketemu >&2; exit 2", "composer install gagal: exit status 2", "tidak ketemu"},
		{"echo 'PHP Fatal error:  Allowed memory size of 536870912 bytes exhausted'; exit 255", errMemoriComposer.Error(), "Fatal"},
		{"echo 'PHP Fatal error:  Allowed memory size of 134217728 bytes exhausted'; exit 255", "composer install gagal: exit status 255", "Fatal"}, // batas milik skrip aplikasinya
	} {
		if err := errorPertama(os.WriteFile(filepath.Join(d, "php"), []byte("#!/bin/sh\n"+x.skrip+"\n"), 0o755), catatan.Truncate(0)); err != nil {
			t.Fatal(err)
		}
		if _, err := catatan.Seek(0, 0); err != nil {
			t.Fatal(err)
		}
		err := luncurkanComposer(d, d, []string{"PATH=/usr/bin:/bin", "COMPOSER_AUTH=kunci"}, catatan)("install", "--no-dev")
		if (err == nil) != (x.galat == "") || err != nil && err.Error() != x.galat {
			t.Errorf("%s: %v", x.skrip, err)
		}
		if b, _ := os.ReadFile(catatan.Name()); !strings.Contains(string(b), x.keluaran) {
			t.Errorf("%s: %s", x.skrip, b)
		}
		if _, err := os.Stat(filepath.Join(d, "cache")); err == nil {
			t.Error("simpanan Composer tertinggal")
		}
	}
}
