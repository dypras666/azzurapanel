package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// ---- mesin ----

var azzuraphpAsli, composerAsli = azzuraphpTeruji, composerTeruji // sebelum diganti tiruannya di init

// TestPaketPHP memeriksa daftar paket yang ikut di dalam panel.
func TestPaketPHP(t *testing.T) {
	t.Parallel()
	polaCap := regexp.MustCompile(`^[0-9a-f]{64}$`)
	if r := azzuraphpAsli["arm64"]; r.versi == "" || r.ukuran <= 0 || !polaCap.MatchString(r.cap) || !strings.HasSuffix(r.alamat, "/v"+r.versi+"/azzuraphp-linux-arm64") {
		t.Errorf("%+v", r)
	}
	if r := composerAsli; r.versi == "" || r.ukuran <= 0 || !polaCap.MatchString(r.cap) || !strings.HasSuffix(r.alamat, "/"+r.versi+"/composer.phar") {
		t.Errorf("%+v", r)
	}
	m := map[string]map[string]rilisPHP{}
	if err := json.Unmarshal(daftarPHP, &m); err != nil {
		t.Fatal(err)
	}
	if _, ada := m["arm64"][phpBawaan]; !ada {
		t.Errorf("PHP %s tidak ada di daftar", phpBawaan)
	}
	for seri, r := range m["arm64"] {
		if !polaSeriPHP.MatchString(seri) || !strings.HasPrefix(r.Versi, seri+".") || !strings.HasPrefix(r.Alamat, "https://") || !strings.HasSuffix(r.Alamat, "/") {
			t.Errorf("%s: %s %s", seri, r.Versi, r.Alamat)
		}
		nama := ""
		for _, x := range r.Paket {
			nama += " " + strings.SplitN(x.Nama, "_", 2)[0]
			if !polaCap.MatchString(x.Cap) || x.Ukuran <= 0 || !strings.HasSuffix(x.Nama, "_arm64.deb") || strings.ContainsAny(x.Nama, "/ ") {
				t.Errorf("%+v", x)
			}
		}
		for _, x := range []string{"fpm", "cli", "curl", "gd", "intl", "pdo-mysql", "mysqli", "zip"} {
			if !strings.Contains(nama+" ", " php-zts-"+x+" ") {
				t.Errorf("PHP %s tanpa %s", seri, x)
			}
		}
	}
}

func TestTempatPHP(t *testing.T) {
	t.Parallel()
	for nama, mau := range map[string]string{
		"./usr/sbin/php-fpm-zts":                             "bin/php-fpm",
		"usr/bin/php-zts":                                    "bin/php",
		"./usr/bin/phpize-zts":                               "",
		"./usr/lib/php-zts/lib/libz.so.1":                    "lib/libz.so.1",
		"./usr/lib/php-zts/lib/krb5/plugins/a.so":            "",
		"./usr/lib/php-zts/modules/pdo_mysql-zts-83.so":      "modul/pdo_mysql.so",
		"./usr/lib/php-zts/modules/spp_empty":                "",
		"./etc/php-zts/php-fpm.conf":                         "",
		"./usr/lib/php-zts/lib/../../../../etc/cron.d/a.so":  "",
		"./usr/lib/php-zts/modules/../modules/gd-zts-84.so":  "modul/gd.so",
		"/usr/share/licenses/php-zts/libz.so.1":              "",
		"./usr/lib/php-zts/lib/":                             "",
		"./usr/lib/systemd/system/php-fpm-zts.service":       "",
		"./usr/lib/php-zts/modules/pdo_mysql-zts-83.so.lama": "",
	} {
		if x := tempatPHP(nama); x != mau {
			t.Errorf("%s: %q, harusnya %q", nama, x, mau)
		}
	}
}

// mesinTakLulus gagal menguji PHP, seperti di prosesor yang tidak didukung.
type mesinTakLulus struct{ Mesin }

func (mesinTakLulus) UjiPHP(context.Context, string) error { return galat(409, "PHP tidak lulus uji") }

// mesinHilang membuang mesin yang baru setelah lulus uji, jadi penggantiannya gagal di langkah terakhir.
type mesinHilang struct {
	Mesin
	folder string
}

func (m mesinHilang) UjiPHP(_ context.Context, seri string) error {
	return os.RemoveAll(filepath.Join(m.folder, seri+".baru"))
}

func TestMesinPHP(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	const alamat = "/api/v1/php"
	daftar := func() (l []MesinPHP) {
		_, isi := u.web("GET", alamat, nil)
		x := struct{ PHP *[]MesinPHP }{&l}
		if err := json.Unmarshal([]byte(isi), &x); err != nil {
			t.Fatal(err)
		}
		return l
	}
	if l := daftar(); len(l) != 2 || l[0].Seri != "8.4" || l[1].Seri != "8.3" || l[1].Versi != "" || l[1].Tersedia != "8.3.38" || l[1].Usang || l[1].Dipakai == nil {
		t.Errorf("%+v", l)
	}
	if x := u.selesai("POST", alamat, map[string]any{"seri": "8.3"}); x.Keadaan != "selesai" || !strings.Contains(strings.Join(x.Pesan, "|"), "Menguji PHP 8.3.38") {
		t.Fatalf("%+v", x)
	}
	folder := filepath.Join(u.p.folderPHP, "8.3")
	if l, mau := bukaUji(t, folder), []string{"bin/azzuraphp", "bin/php", "bin/php-fpm", "composer", "lib/libxml2.so.16", "modul/mysqlnd.so", "modul/pdo.so", "modul/pdo_mysql.so", "php", "php-fpm", "php.ini", "versi.json"}; !slices.Equal(l, mau) {
		t.Errorf("isi mesin: %v", l)
	}
	ini, _ := os.ReadFile(filepath.Join(folder, "php.ini"))
	if !strings.HasSuffix(string(ini), "\nextension=mysqlnd\nextension=pdo\nextension=pdo_mysql\n") {
		t.Errorf("ekstensi yang dipakai ekstensi lain harus dimuat lebih dulu: %s", ini)
	}
	hanya := func(mau ...string) {
		t.Helper()
		var l []string
		isi, _ := os.ReadDir(u.p.folderPHP)
		for _, x := range isi {
			l = append(l, x.Name())
		}
		if !slices.Equal(l, mau) {
			t.Errorf("isi folder PHP %v, harusnya %v", l, mau)
		}
	}
	hanya("8.3")
	if l := daftar(); l[1].Versi != "8.3.38" || l[1].Azzuraphp != "0.1.0" || l[1].Ukuran < 1_500_000 || l[1].Usang {
		t.Errorf("%+v", l)
	}
	if x := u.selesai("POST", alamat, map[string]any{"seri": "8.3"}); x.Keadaan != "selesai" || len(x.Pesan) != 0 {
		t.Errorf("yang sudah terpasang tidak diunduh lagi: %+v", x)
	}
	// Panel yang baru membawa pustaka yang diperbarui. Kalau yang baru tidak lulus uji atau gagal dipasang, yang lama tetap dipakai.
	lama := `{"versi":"8.3.38","sidik":"lama","ukuran":5}`
	if err := os.WriteFile(filepath.Join(folder, "versi.json"), []byte(lama), 0o644); err != nil {
		t.Fatal(err)
	}
	if l := daftar(); !l[1].Usang {
		t.Errorf("%+v", l)
	}
	asli := u.p.mesin
	for _, x := range []struct {
		mesin Mesin
		galat string
	}{{mesinTakLulus{asli}, "tidak lulus uji"}, {mesinHilang{asli, u.p.folderPHP}, "rename"}} {
		u.p.mesin = x.mesin
		if y := u.selesai("POST", alamat, map[string]any{"seri": "8.3"}); y.Keadaan != "gagal" || !strings.Contains(y.Galat, x.galat) {
			t.Errorf("%+v", y)
		}
		if b, _ := os.ReadFile(filepath.Join(folder, "versi.json")); string(b) != lama {
			t.Errorf("%s: mesin lama terganti: %q", x.galat, b)
		}
		hanya("8.3")
	}
	u.p.mesin = asli
	if x := u.selesai("POST", alamat, map[string]any{"seri": "8.3"}); x.Keadaan != "selesai" || u.p.versiPHP("8.3").Sidik == "lama" {
		t.Errorf("%+v", x)
	}
	hanya("8.3")
	// Kalau yang berganti hanya azzuraphp atau Composer, paket PHP-nya tidak diunduh lagi.
	utuh, ukuran := bukaUji(t, folder), u.p.versiPHP("8.3").Ukuran
	b, _ := os.ReadFile(filepath.Join(folder, "versi.json"))
	b = bytes.Replace(b, []byte(`"sidik":"`), []byte(`"sidik":"x`), 1)
	if err := errorPertama(os.WriteFile(filepath.Join(folder, "versi.json"), b, 0o644), os.WriteFile(filepath.Join(folder, "bin", "azzuraphp"), []byte("lama"), 0o755), os.WriteFile(filepath.Join(folder, "composer"), []byte("lama"), 0o755)); err != nil {
		t.Fatal(err)
	}
	x := u.selesai("POST", alamat, map[string]any{"seri": "8.3"})
	if pesan := strings.Join(x.Pesan, "|"); x.Keadaan != "selesai" || strings.Contains(pesan, "Mengunduh PHP") || !strings.Contains(pesan, "Mengunduh azzuraphp") || !strings.Contains(pesan, "Mengunduh Composer 2.11.4") || !strings.Contains(pesan, "Menguji PHP") {
		t.Errorf("%+v", x)
	}
	for _, a := range daftarAlatPHP() {
		if st, err := os.Stat(filepath.Join(folder, filepath.FromSlash(a.tempat))); err != nil || st.Size() != a.ukuran {
			t.Errorf("%s tidak terganti: %v %v", a.nama, st, err)
		}
	}
	if l := daftar(); l[1].Usang || l[1].Ukuran != ukuran || !slices.Equal(bukaUji(t, folder), utuh) {
		t.Errorf("%+v", l)
	}
	hanya("8.3")
	// STB mati di tengah penggantian: mesin lama dipakai lagi. Kalau penggantinya sudah masuk, yang lama dibuang.
	for i, nama := range []string{"dipakai lagi", "dibuang"} {
		err := os.Rename(folder, folder+".lama")
		if i == 1 {
			err = errorPertama(os.Rename(folder+".lama", folder), os.MkdirAll(filepath.Join(folder+".lama", "bin"), 0o755))
		}
		if _, galat := buatPanel(u.p.folder, u.p.alat); errorPertama(err, galat) != nil {
			t.Fatal(nama, err, galat)
		}
		hanya("8.3")
		if l := daftar(); l[1].Versi != "8.3.38" || !slices.Equal(bukaUji(t, folder), utuh) {
			t.Errorf("%s: %+v", nama, l)
		}
	}
	if x := u.selesai("POST", alamat, map[string]any{"seri": "7.4"}); x.Keadaan != "gagal" || !strings.Contains(x.Galat, "Yang bisa dipakai: 8.4, 8.3") {
		t.Errorf("%+v", x)
	}
	if r, isi := u.web("DELETE", alamat+"/8.3", nil); r.StatusCode != 200 {
		t.Errorf("%d %s", r.StatusCode, isi)
	}
	hanya()
	if r, _ := u.web("DELETE", alamat+"/8.3", nil); r.StatusCode != 404 {
		t.Errorf("%d", r.StatusCode)
	}
}

func TestUnduhPHPRusak(t *testing.T) {
	t.Parallel()
	asli := phpTeruji()[runtime.GOARCH]["8.3"]
	ganti := func(ubah func(x *paketPHP)) rilisPHP {
		r := asli
		r.Paket = slices.Clone(asli.Paket)
		ubah(&r.Paket[1])
		return r
	}
	for nama, x := range map[string]struct {
		r     rilisPHP
		galat string
	}{
		"utuh":           {asli, ""},
		"sidik lain":     {ganti(func(x *paketPHP) { x.Cap = strings.Repeat("0", 64) }), "sidik jarinya tidak cocok"},
		"lebih panjang":  {ganti(func(x *paketPHP) { x.Ukuran -= 9 }), "sidik jarinya tidak cocok"},
		"tidak ada":      {ganti(func(x *paketPHP) { x.Nama = "lain.tar.gz" }), "404"},
		"bukan paketnya": {ganti(func(x *paketPHP) { *x = asli.Paket[0] }), ""}, // berkas yang sama dua kali tidak boleh saling menimpa
	} {
		d := t.TempDir()
		tujuan := filepath.Join(d, "mesin")
		n, err := x.r.unduh(contextUji, d, tujuan, func(string) {})
		switch {
		case nama == "bukan paketnya":
			if err == nil {
				t.Error("berkas mesin tertimpa paket lain")
			}
		case x.galat == "" && (err != nil || n < 800_000):
			t.Errorf("%s: %d %v", nama, n, err)
		case x.galat != "" && (err == nil || !strings.Contains(err.Error(), x.galat)):
			t.Errorf("%s: %v, harusnya memuat %q", nama, err, x.galat)
		}
	}
	// Mesin tanpa salah satu programnya tidak boleh dianggap siap.
	d := t.TempDir()
	if err := errorPertama(os.MkdirAll(filepath.Join(d, "bin"), 0o755), os.WriteFile(filepath.Join(d, "bin", "php"), nil, 0o755)); err != nil {
		t.Fatal(err)
	}
	if err := lengkapiPHP(d, tandaPHP{Versi: "8.3.38"}); err == nil || !strings.Contains(err.Error(), "program php-fpm tidak ada") {
		t.Errorf("%v", err)
	}
}

// ---- aplikasi ----

func TestFolderWebPHP(t *testing.T) {
	t.Parallel()
	for _, x := range []struct {
		isi                    []string
		jalankan, hasil, galat string
	}{
		{[]string{"public/index.php", "index.php"}, "", "public", ""},
		{[]string{"index.php", "wp-admin/index.php"}, "", ".", ""},
		{[]string{"public/index.html"}, "", "public", ""},
		{[]string{"web/index.php", "public/index.php"}, "web", "web", ""},
		{[]string{"apps/toko/web/index.php"}, "apps/toko/web/", "apps/toko/web", ""},
		{[]string{".htaccess", "public/index.php"}, "", "public", ""},
		{[]string{".htaccess", "public/index.php"}, ".", ".", ""},
		{[]string{".htaccess", "webroot/index.php"}, "", ".", ""},
		{[]string{"index.php"}, "public", "", "public tidak berisi index.php"},
		{[]string{"index.php"}, "../lain", "", "tidak berisi index.php"},
		{[]string{"src/index.php"}, "", "", "tidak ketemu index.php"},
	} {
		hasil, err := folderWebPHP(petaUji(x.isi...), x.jalankan)
		if x.galat == "" && (err != nil || hasil != x.hasil) {
			t.Errorf("%v %q: dapat %q %v, harusnya %q", x.isi, x.jalankan, hasil, err, x.hasil)
		}
		if x.galat != "" && (err == nil || !strings.Contains(err.Error(), x.galat)) {
			t.Errorf("%v %q: galat %v, harusnya memuat %q", x.isi, x.jalankan, err, x.galat)
		}
	}
}

func TestArgPHP(t *testing.T) {
	t.Parallel()
	for _, x := range []struct {
		s   SpekAplikasi
		mau string
	}{
		{SpekAplikasi{Port: 3005, Pekerja: 6, MemoriMB: 256}, "-port=3005 -web=public -pekerja=6 -memori=256 -fpm=/opt/php/8.3/php-fpm -kerja=/srv/a/.azzura /srv/a"},
		{SpekAplikasi{Port: 3005}, "-port=3005 -web=public -pekerja=1 -memori=512 -fpm=/opt/php/8.3/php-fpm -kerja=/srv/a/.azzura /srv/a"},
		{SpekAplikasi{Port: 3005, Pekerja: 900, MemoriMB: 48}, "-port=3005 -web=public -pekerja=32 -memori=48 -fpm=/opt/php/8.3/php-fpm -kerja=/srv/a/.azzura /srv/a"},
	} {
		if y := strings.Join(argPHP(x.s, "/srv/a", "public", "/opt/php/8.3"), " "); y != x.mau {
			t.Errorf("dapat    %s\nharusnya %s", y, x.mau)
		}
	}
	if e := envAplikasi(SpekAplikasi{Nama: "a", Jenis: appPHP, PHP: "8.3", Port: 3005}, "/srv/aplikasi/a"); !slices.Contains(e, "PATH=/opt/azzurapanel/php/8.3:/usr/local/bin:/usr/bin:/bin") || !slices.Contains(e, "PORT=3005") {
		t.Errorf("%q", e)
	}
}

func TestAplikasiPHP(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	const alamat = "/api/v1/aplikasi/kasir"
	for _, x := range []struct {
		isi  map[string]any
		kata string
	}{
		{map[string]any{"sumber": "web"}, "aplikasi Bun"},
		{map[string]any{"sumber": "kosong", "port": 0}, "harus punya port"},
		{map[string]any{"sumber": "kosong", "php": "7.4"}, "Yang bisa dipakai: 8.4, 8.3"},
		{map[string]any{"sumber": "kosong", "php": "8.3.38"}, "contoh yang benar 8.3"},
		{map[string]any{"sumber": "kosong", "pekerja": 33}, "pekerja"},
	} {
		x.isi["nama"], x.isi["jenis"] = "kasir", "php"
		if r, isi := u.web("POST", "/api/v1/aplikasi", x.isi); r.StatusCode != 400 || !strings.Contains(isi, x.kata) {
			t.Errorf("%v: %d %s", x.isi, r.StatusCode, isi)
		}
	}
	if r, isi := u.web("POST", "/api/v1/aplikasi", map[string]any{"nama": "kasir", "jenis": "php", "sumber": "kosong", "kompilasi": true, "bun": "1.4.5"}); r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, isi)
	}
	s, err := u.p.spekApp("kasir")
	if err != nil || s.Jenis != appPHP || s.PHP != phpBawaan || s.Pekerja != pekerjaPHP || s.Bun != "" || s.Kompilasi || s.Port == 0 || s.MemoriMB != memoriApp {
		t.Fatalf("%v %+v", err, s)
	}
	kirim := func(isi map[string]string) *Tugas {
		r, b := u.web("POST", alamat+"/unggah", tarDemo(isi), func(r *http.Request) { r.Header.Set("Content-Type", "application/octet-stream") })
		if r.StatusCode != 202 {
			t.Fatalf("unggah: %d %s", r.StatusCode, b)
		}
		return u.tungguTugas(b)
	}
	if x := kirim(map[string]string{"src/a.php": "<?php"}); x.Keadaan != "gagal" || !strings.Contains(x.Galat, "tidak ketemu index.php") {
		t.Errorf("%+v", x)
	}
	if x := kirim(map[string]string{"public/index.php": "<?php", "composer.json": "{rusak"}); x.Keadaan != "gagal" || !strings.Contains(x.Galat, "composer.json tidak terbaca") {
		t.Errorf("%+v", x)
	}
	// Pustakanya dipasang Composer kalau tidak ikut di arsipnya, dan tidak disentuh lagi selama daftarnya tidak berganti.
	for _, y := range []struct {
		isi        map[string]string
		ada, tidak string
	}{
		{map[string]string{"composer.json": `{"require":{"slim/slim":"^4"}}`, "composer.lock": `{"packages":[{"name":"slim/slim","version":"4.15.1"}]}`}, "Installing slim/slim (4.15.1)", "disusun"},
		{map[string]string{"src/a.php": "<?php // baru"}, "tidak berubah", "Installing"},
		{map[string]string{"composer.lock": `{"packages":[{"name":"slim/slim","version":"4.16.0"}]}`}, "Installing slim/slim (4.16.0)", "tidak berubah"},
		{map[string]string{"composer.json": `{"require":{"slim/slim":"^5"}}`, "vendor/autoload.php": "<?php // dari PC"}, "sudah ikut", "Installing"},
	} {
		if x := kirim(y.isi); x.Keadaan != "selesai" || !strings.Contains(strings.Join(x.Pesan, "|"), y.ada) || strings.Contains(strings.Join(x.Pesan, "|"), y.tidak) {
			t.Errorf("%v: %+v", y.isi, x)
		}
	}
	x := kirim(map[string]string{"public/index.php": "<?php", "vendor/slim/slim/a.php": "<?php"})
	if pesan := strings.Join(x.Pesan, "|"); x.Keadaan != "selesai" || !strings.Contains(pesan, "Folder web: public") || !strings.Contains(pesan, "Membuka halaman depan") || strings.Contains(pesan, "Mengunduh") {
		t.Fatalf("%+v", x) // mesinnya sudah terpasang sejak unggahan pertama
	}
	lihat := func() (a Aplikasi) {
		t.Helper()
		_, isi := u.web("GET", alamat, nil)
		if err := json.Unmarshal([]byte(isi), &a); err != nil || a.Keadaan != "jalan" {
			t.Errorf("%v %s", err, isi)
		}
		return a
	}
	if a := lihat(); a.Hasil == nil || a.Hasil.Berkas != "public" || a.Mesin["php"] != "8.3.38" || a.Mesin["azzuraphp"] != "0.1.0" {
		t.Errorf("%+v", a)
	}
	if _, isi := u.web("GET", alamat+"/berkas", nil); !strings.Contains(isi, `"public/index.php"`) || strings.Contains(isi, "vendor") {
		t.Errorf("pustaka Composer tidak perlu tampil: %s", isi)
	}
	// Jumlah pekerja cukup dimulai ulang, sedangkan versi PHP lain dipasang dulu.
	x = u.selesai("PUT", alamat, map[string]any{"pekerja": 8})
	if a := lihat(); x.Keadaan != "selesai" || strings.Contains(strings.Join(x.Pesan, "|"), "Folder web") || a.Pekerja != 8 || a.PHP != "8.3" {
		t.Errorf("%+v %+v", x, a)
	}
	x = u.selesai("PUT", alamat, map[string]any{"php": "8.4"})
	if a := lihat(); x.Keadaan != "selesai" || !strings.Contains(strings.Join(x.Pesan, "|"), "Mengunduh PHP 8.4.29") || a.Pekerja != 8 || a.Mesin["php"] != "8.4.29" {
		t.Errorf("%+v %+v", x, a)
	}
	if r, isi := u.web("DELETE", "/api/v1/php/8.4", nil); r.StatusCode != 409 || !strings.Contains(isi, "masih dipakai kasir") {
		t.Errorf("%d %s", r.StatusCode, isi)
	}
	for isi, kata := range map[string]string{`{"port":0}`: "harus punya port", `{"php":"7.4"}`: "Yang bisa dipakai"} {
		if r, b := u.web("PUT", alamat, urai(t, isi)); r.StatusCode != 400 || !strings.Contains(b, kata) {
			t.Errorf("%s: %d %s", isi, r.StatusCode, b)
		}
	}
	if x := u.selesai("POST", "/api/v1/aplikasi", map[string]any{"nama": "dari-github", "jenis": "php", "sumber": "github", "github": "https://github.com/contoh/toko", "database": serverUtama}); x.Keadaan != "selesai" {
		t.Errorf("%+v", x)
	}
	if s, err := u.p.spekApp("dari-github"); err != nil || !strings.HasPrefix(s.Env["DATABASE_URL"], "mysql://dari_github:") || !strings.HasSuffix(s.Env["DATABASE_URL"], "@localhost:3306/dari_github") || s.Env["DB_URL"] != s.Env["DATABASE_URL"] || s.Env["DB_CONNECTION"] != "mysql" {
		t.Errorf("%v %+v", err, s) // lewat soket Unix, juga untuk Laravel
	}
	if x := u.selesai("PUT", "/api/v1/aplikasi/dari-github", map[string]any{"jenis": "bun", "bun": "1.5.0"}); x.Keadaan != "gagal" { // kodenya PHP, jadi Bun tidak menemukan berkas utamanya
		t.Errorf("%+v", x)
	}
	if s, err := u.p.spekApp("dari-github"); err != nil || s.PHP != "" || s.Pekerja != 0 || s.Bun != "1.5.0" {
		t.Errorf("%v %+v", err, s)
	}
}

func TestUjiPHPTidakSah(t *testing.T) {
	t.Parallel()
	for _, x := range []string{"", "8", "../8.3", "8.3/..", "8.3.38"} {
		if err := ujiPHP(x); err == nil || !strings.Contains(err.Error(), "tidak sah") {
			t.Errorf("%q: %v", x, err)
		}
	}
	if h := (rilisPHP{Paket: []paketPHP{{Cap: "a"}, {Cap: "b"}}}).sidik(); len(h) != 12 || h == (rilisPHP{Paket: []paketPHP{{Cap: "b"}, {Cap: "a"}}}).sidik() {
		t.Error("sidik harus berganti kalau paketnya berganti")
	} else if _, err := hex.DecodeString(h); err != nil {
		t.Error(err)
	}
}
