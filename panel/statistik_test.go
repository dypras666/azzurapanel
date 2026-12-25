package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// prosesUji menulis satu proses tiruan ke folder /proc buatan.
func prosesUji(t *testing.T, akar string, pid int, nama string, induk int, tik, halaman uint64, cmdline, cgroup string) {
	t.Helper()
	d := filepath.Join(akar, "proc", fmt.Sprint(pid))
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	stat := fmt.Sprintf("%d (%s) S %d 1 1 0 -1 4194560 100 0 0 0 %d %d 0 0 20 0 3 0 5000 123456789 %d 18446744073709551615 0 0 0 0 0 0 0 0 0 0 0 0 17 1 0 0 0 0 0", pid, nama, induk, tik-tik/3, tik/3, halaman)
	for n, isi := range map[string]string{"stat": stat, "cmdline": cmdline, "cgroup": cgroup} {
		if err := os.WriteFile(filepath.Join(d, n), []byte(isi), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMilikCgroup(t *testing.T) {
	t.Parallel()
	id := strings.Repeat("ab12", 16)
	for _, x := range [][4]string{
		{"0::/system.slice/azzura-app@toko-api.service\n", "aplikasi", "toko-api", "azzura-app@toko-api.service"},
		{"0::/system.slice/system-azzura\\x2dperintah.slice/azzura-perintah@toko-api.service\n", "aplikasi", "toko-api", "azzura-perintah@toko-api.service"},
		{"0::/system.slice/system-azzura\\x2dplugin.slice/azzura-plugin@uji-kecepatan.service\n", "plugin", "uji-kecepatan", "azzura-plugin@uji-kecepatan.service"},
		{"0::/machine.slice/libpod-" + id + ".scope/container\n", "container", id[:12], ""},
		{"0::/machine.slice/libpod-conmon-" + id + ".scope\n", "container", id[:12], ""},
		{"0::/system.slice/mariadb.service\n", "layanan", "mariadb", "mariadb.service"},
		{"0::/system.slice/azzurapanel.service\n", "panel", "AzzuraPanel", "azzurapanel.service"},
		{"0::/user.slice/user-0.slice/session-3.scope\n", "sesi", "Sesi masuk (SSH atau konsol)", ""},
		{"0::/init.scope\n", "sistem", "Sistem", ""},
		{"0::/\n", "sistem", "Sistem", ""},
		{"", "sistem", "Sistem", ""},
		{"1:name=systemd:/system.slice/ssh.service\n", "layanan", "ssh", "ssh.service"},
	} {
		if j, n, u := milikCgroup(x[0]); j != x[1] || n != x[2] || u != x[3] {
			t.Errorf("%q: %s, %s, %s", x[0], j, n, u)
		}
	}
}

func TestRingkasPerintah(t *testing.T) {
	t.Parallel()
	for _, x := range [][3]string{
		{"/usr/local/bin/bun\x00run\x00index.js\x00", "bun", "bun run index.js"},
		{"/usr/sbin/mariadbd\x00--defaults-file=/etc/mysql/my.cnf\x00", "mariadbd", "mariadbd"},
		{"mysql\x00-uroot\x00-prahasia-sekali\x00toko\x00", "mysql", "mysql toko"},
		{"curl\x00-H\x00Authorization: Bearer kunci=rahasia\x00https://pengguna:sandi@contoh.test/\x00", "curl", "curl"},
		{"/usr/bin/python3\x00/srv/alat/kerja.py\x00--token\x00abc\x00", "python3", "python3 kerja.py"},
		{"nginx: worker process\x00", "nginx", "nginx: worker process"},
		{"", "kworker/0:1", "kworker/0:1"},
	} {
		if s := ringkasPerintah(x[0], x[1]); s != x[2] {
			t.Errorf("%q: %q", x[0], s)
		}
	}
	const pemuat = "/lib/ld-linux-aarch64.so.1\x00--library-path\x00/opt/php/lib\x00--argv0\x00"
	for _, x := range [][4]string{
		{pemuat + "php-fpm: pool situs\x00\x00\x00\x00/opt/php/bin/php-fpm\x00-F\x00", "ld-linux-aarch6", "php-fpm", "php-fpm: pool situs"},
		{pemuat + "php-fpm: master process (/tmp/\x00/opt/php/bin/php-fpm\x00-F\x00", "ld-linux-aarch6", "php-fpm", "php-fpm: master process"},
		{pemuat + "/opt/php/php\x00/opt/php/bin/php\x00-d\x00a=b\x00artisan\x00", "ld-linux-aarch6", "php", "php artisan"},
		{pemuat, "ld-linux-aarch6", "ld-linux-aarch6", "ld-linux-aarch64.so.1 lib"},
		{"/usr/bin/bun\x00a.js\x00", "bun", "bun", "bun a.js"},
	} {
		nama, cmd := lewatPemuat(x[1], x[0])
		if s := ringkasPerintah(cmd, nama); nama != x[2] || s != x[3] {
			t.Errorf("%q: %q %q", x[0], nama, s)
		}
	}
}

// TestProsesLewatPemuat: nama yang sebenarnya tetap dipakai di cuplikan berikutnya, yang hanya membaca berkas stat.
func TestProsesLewatPemuat(t *testing.T) {
	t.Parallel()
	akar := t.TempDir()
	var c *cuplikan
	for _, cmdline := range []string{"/lib/ld-linux-aarch64.so.1\x00--argv0\x00php-fpm: pool situs\x00/opt/php/bin/php-fpm\x00", "diabaikan"} {
		prosesUji(t, akar, 500, "ld-linux-aarch6", 1, 10, 100, cmdline, "0::/system.slice/azzura-app@toko.service\n")
		c = bacaProses(akar, c)
		if x := c.proses[500]; x == nil || x.Nama != "php-fpm" || x.Perintah != "php-fpm: pool situs" || x.Milik != "toko" {
			t.Errorf("%+v", x)
		}
	}
}

func TestBacaProses(t *testing.T) {
	t.Parallel()
	akar := t.TempDir()
	hal := ukuranHalaman
	if err := os.MkdirAll(filepath.Join(akar, "proc", "net"), 0o755); err != nil { // folder bukan angka dilewati
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(akar, "proc", "uptime"), []byte("5100.00 9000.00\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("0f", 32)
	prosesUji(t, akar, 2, "kthreadd", 0, 10, 0, "", "0::/\n")
	prosesUji(t, akar, 9, "kworker/0:1 (x)", 2, 40, 0, "", "0::/\n")
	prosesUji(t, akar, 100, "bun", 1, 1000, 6000, "/usr/local/bin/bun\x00run\x00index.js\x00", "0::/system.slice/azzura-app@toko.service\n")
	prosesUji(t, akar, 101, "bun", 100, 300, 1000, "/usr/local/bin/bun\x00pekerja.js\x00", "0::/system.slice/azzura-app@toko.service\n")
	prosesUji(t, akar, 200, "mariadbd", 1, 5000, 30000, "/usr/sbin/mariadbd\x00", "0::/system.slice/mariadb.service\n")
	prosesUji(t, akar, 300, "valkey-server", 250, 70, 2000, "valkey-server *:6379\x00", "0::/machine.slice/libpod-"+id+".scope/container\n")
	os.MkdirAll(filepath.Join(akar, "proc", "400"), 0o755) // proses yang keburu selesai: foldernya ada, isinya tidak

	lama := bacaProses(akar, nil)
	if len(lama.proses) != 6 {
		t.Fatalf("%d proses", len(lama.proses))
	}
	if x := lama.proses[9]; x.Nama != "kworker/0:1 (x)" || x.Jenis != "kernel" || x.induk != 2 || x.tik != 40 {
		t.Errorf("%+v", x)
	}
	if x := lama.proses[100]; x.Memori != 6000*hal || x.Utas != 3 || x.Jalan != 5050 || x.Milik != "toko" || x.Perintah != "bun run index.js" || x.tik != 1000 {
		t.Errorf("%+v", x)
	}
	// Dua detik kemudian: toko memakai 80 tik (satu dari empat inti = 10%), mariadbd 400 tik (50%), dan 101 diganti proses lain.
	prosesUji(t, akar, 100, "bun", 1, 1080, 6500, "diabaikan", "0::/salah.service\n")
	prosesUji(t, akar, 200, "mariadbd", 1, 5400, 30000, "/usr/sbin/mariadbd\x00", "0::/system.slice/mariadb.service\n")
	os.RemoveAll(filepath.Join(akar, "proc", "101"))
	baru := bacaProses(akar, lama)
	baru.t = lama.t.Add(2 * time.Second)
	hitungCPUProses(lama, baru, 4)
	if x := baru.proses[100]; x.CPU != 10 || x.Milik != "toko" || x.Perintah != "bun run index.js" || x.Memori != 6500*hal {
		t.Errorf("pemilik proses yang sudah dikenal harus diambil dari cuplikan lama: %+v", x)
	}
	if baru.proses[200].CPU != 50 || baru.proses[300].CPU != 0 || baru.proses[101] != nil {
		t.Errorf("%+v %+v", baru.proses[200], baru.proses[300])
	}
	// Nomor proses yang dipakai lagi oleh program lain tidak mewarisi apa pun.
	lama.proses[300].mulai, lama.proses[300].tik = 1, 0
	hitungCPUProses(lama, baru, 4)
	if baru.proses[300].CPU != 0 {
		t.Errorf("%+v", baru.proses[300])
	}

	s := susunStat(baru, "cpu", 2, map[string]string{id[:12]: "valkey"})
	if s.Jumlah != 5 || s.Inti != 4 || s.Selang != 2 || len(s.Proses) != 2 || s.Proses[0].PID != 200 || s.Proses[1].PID != 100 {
		t.Fatalf("%+v", s)
	}
	if len(s.Kelompok) != 4 || s.Kelompok[0].Nama != "mariadb" || s.Kelompok[0].Unit != "mariadb.service" || s.Kelompok[1].Nama != "toko" || s.Kelompok[1].Jenis != "aplikasi" {
		t.Errorf("%+v", s.Kelompok)
	}
	s = susunStat(baru, "memori", 50, map[string]string{id[:12]: "valkey"})
	if len(s.Proses) != 3 || s.Proses[0].PID != 200 || s.Proses[2].PID != 300 || s.Proses[2].Milik != "valkey" {
		t.Errorf("utas kernel yang diam tidak ikut ditampilkan: %+v", s.Proses)
	}
	if k := s.Kelompok[2]; k.Nama != "valkey" || k.Jenis != "container" || k.Proses != 1 || k.Memori != 2000*hal {
		t.Errorf("%+v", s.Kelompok)
	}
	if k := s.Kelompok[3]; k.Jenis != "kernel" || k.Proses != 2 {
		t.Errorf("%+v", k)
	}

	// Sistem asli: permintaan pertama mengukur sendiri, yang datang rapat setelahnya memakai cuplikan yang sama.
	sis := &sistemAsli{akar: akar}
	a, err := sis.Proses(contextUji)
	if err != nil || len(a.proses) != 5 || a.selang < jedaCuplik.Seconds()/2 {
		t.Fatalf("%v %+v", err, a)
	}
	if b, _ := sis.Proses(contextUji); b != a {
		t.Error("cuplikan yang baru sedetik dibaca lagi")
	}
	if _, err := (&sistemAsli{akar: filepath.Join(akar, "kosong")}).Proses(contextUji); err == nil {
		t.Error("folder proc yang tidak ada tidak dianggap galat")
	}
}

func TestStatistik(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	if r, isi := u.web("GET", "/api/v1/statistik/proses", nil); r.StatusCode != 409 || !strings.Contains(isi, "plugin") {
		t.Fatalf("%d %s", r.StatusCode, isi)
	}
	if _, isi := u.web("GET", "/api/v1/operasi", nil); strings.Contains(isi, "statistik_") {
		t.Error("operasi statistik tampak sebelum plugin dipasang")
	}
	if x := u.selesai("POST", "/api/v1/plugin/statistik", nil); x.Keadaan != "selesai" {
		t.Fatalf("%+v", x)
	}
	if _, isi := u.web("GET", "/api/v1/saya", nil); !strings.Contains(isi, `"statistik"`) {
		t.Errorf("%s", isi)
	}
	r, isi := u.api("baca", "GET", "/api/v1/statistik/proses?urut=memori&jumlah=3", nil)
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, isi)
	}
	d := urai(t, isi)
	l, k := d["proses"].([]any), d["kelompok"].([]any)
	if len(l) != 3 || len(k) < 5 || d["inti"] != 4.0 || d["jumlah"].(float64) < 8 {
		t.Fatalf("%s", isi)
	}
	for i := 1; i < len(l); i++ {
		if l[i-1].(map[string]any)["memori"].(float64) < l[i].(map[string]any)["memori"].(float64) {
			t.Errorf("tidak urut menurut memori: %s", isi)
		}
	}
	if x := l[0].(map[string]any); x["nama"] != "mariadbd" || x["milik"] != "mariadb" || x["jenis"] != "layanan" {
		t.Errorf("%v", x)
	}
	for _, salah := range []string{"?urut=nama", "?jumlah=0", "?jumlah=9999"} {
		if r, isi := u.web("GET", "/api/v1/statistik/proses"+salah, nil); r.StatusCode != 400 {
			t.Errorf("%s: %d %s", salah, r.StatusCode, isi)
		}
	}
}

// BenchmarkBacaProses mengukur biaya satu pembaruan halaman Statistik di komputer ini.
// Di STB: jalankan berkas ujinya dengan -test.run '^$' -test.bench BacaProses -test.benchmem
func BenchmarkBacaProses(b *testing.B) {
	lama := bacaProses("/", nil)
	if len(lama.proses) == 0 {
		b.Skip("komputer ini tidak punya /proc")
	}
	b.ReportAllocs()
	for b.Loop() {
		baru := bacaProses("/", lama)
		hitungCPUProses(lama, baru, 4)
		lama = baru
	}
	b.ReportMetric(float64(len(lama.proses)), "proses")
}
