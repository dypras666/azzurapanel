package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// Potongan keluaran apt-get -s yang asli dari STB (apt 3.0.4, Debian 13).
const (
	simAman = `Reading package lists...
The following packages will be upgraded:
  sudo wpasupplicant
2 upgraded, 0 newly installed, 0 to remove and 0 not upgraded.
Inst sudo [1.9.16p2-3+deb13u5] (1.9.16p2-3+deb13u8 Debian-Security:13/stable-security [arm64])
Inst wpasupplicant [2:2.10-24+deb13u1] (2:2.10-24+deb13u2 Debian-Security:13/stable-security [arm64])
Conf sudo (1.9.16p2-3+deb13u8 Debian-Security:13/stable-security [arm64])
Conf wpasupplicant (2:2.10-24+deb13u2 Debian-Security:13/stable-security [arm64])
`
	simLain = `Inst openssh-sftp-server [1:10.0p1-7+deb13u4] (1:10.6p2-1~bpo13+1 Debian Backports:stable-backports [arm64]) []
Inst openssh-common (1:10.6p2-1~bpo13+1 Debian Backports:stable-backports [arm64])
Inst git-man [1:2.47.3-0+deb13u1] (1:2.53.0-1~bpo13+1 Debian Backports:stable-backports [all])
`
	simHapus = `The following packages will be REMOVED:
  dbus-user-session libpam-systemd systemd-sysv
0 upgraded, 5 newly installed, 3 to remove and 2 not upgraded.
E: Packages need to be removed but remove is disabled.
`
	updateBeres = `Hit:1 http://deb.debian.org/debian trixie InRelease
Hit:4 http://security.debian.org trixie-security InRelease
Reading package lists...
`
	updateAmanMati = `Ign:1 http://security.debian.org trixie-security InRelease
Get:2 http://deb.debian.org/debian trixie-updates InRelease [47.3 kB]
Err:1 http://security.debian.org trixie-security InRelease
  Could not connect to 127.0.0.1:9 (127.0.0.1). - connect (111: Connection refused)
Reading package lists...
W: Failed to fetch http://security.debian.org/dists/trixie-security/InRelease  Unable to connect to 127.0.0.1:9:
W: Some index files failed to download. They have been ignored, or old ones used instead.
`
	updateLainMati = `Get:2 http://security.debian.org trixie-security InRelease [43.4 kB]
Err:1 http://deb.debian.org/debian trixie-updates InRelease
W: Failed to fetch http://deb.debian.org/debian/dists/trixie-updates/InRelease  Unable to connect to 127.0.0.1:9:
`
)

var (
	tambalSudo = PaketTambalan{"sudo", "1.9.16p2-3+deb13u5", "1.9.16p2-3+deb13u8"}
	tambalWPA  = PaketTambalan{"wpasupplicant", "2:2.10-24+deb13u1", "2:2.10-24+deb13u2"}
)

func TestUraiTambalan(t *testing.T) {
	if l := tambalanKeamanan(simAman + simLain); !slices.Equal(l, []PaketTambalan{tambalSudo, tambalWPA}) {
		t.Fatalf("%+v", l)
	}
	if l := uraiInst(simAman + simLain); len(l) != 5 || l[3].Dari != "" || l[3].aman || l[4].Ke != "1:2.53.0-1~bpo13+1" {
		t.Fatalf("%+v", l)
	}
	// Dibuat dari pola yang sama: nama dengan arsitektur, dan satu versi yang ada di dua arsip.
	l := tambalanKeamanan("Inst libc6:armhf [2.41-12] (2.41-12+deb13u1 Debian:13.3/stable, Debian-Security:13/stable-security [armhf]) [libc6:arm64 ]\n" +
		"Inst libbaru1 (1.0 Debian-Security:13/stable-security [arm64])\nInst linux-image-current-meson64 [1] (2 Armbian:trixie [arm64])\n")
	if !slices.Equal(l, []PaketTambalan{{"libc6:armhf", "2.41-12", "2.41-12+deb13u1"}}) {
		t.Fatalf("%+v", l)
	}
}

func TestPeriksaUpdate(t *testing.T) {
	apt := errors.New("exit status 100")
	for _, x := range []struct {
		out   string
		err   error
		sebab string
	}{
		{updateBeres, nil, ""}, {updateLainMati, nil, ""}, {updateLainMati, apt, ""},
		{updateBeres + "W: Target Packages (main/x) is configured multiple times in security.debian.org.list\n", nil, ""},
		{updateAmanMati, nil, "arsip keamanan Debian tidak bisa diambil"},
		{"Hit:1 http://deb.debian.org/debian trixie InRelease\n", nil, "tidak ada di daftar sumber"},
		{"E: Could not get lock /var/lib/apt/lists/lock\n", apt, "Could not get lock"},
	} {
		if err := periksaUpdate(x.out, x.err); (err == nil) != (x.sebab == "") || err != nil && !strings.Contains(err.Error(), x.sebab) {
			t.Errorf("%q: %v", x.sebab, err)
		}
	}
}

func TestArgPasang(t *testing.T) {
	s := strings.Join(argPasang([]PaketTambalan{tambalSudo, tambalWPA}), " ")
	for _, x := range []string{"-y ", "--only-upgrade", "--no-remove", "--no-install-recommends", "--force-confdef", "--force-confold"} {
		if !strings.Contains(s, x) {
			t.Errorf("tidak ada %s: %s", x, s)
		}
	}
	if !strings.HasSuffix(s, " install sudo=1.9.16p2-3+deb13u8 wpasupplicant=2:2.10-24+deb13u2") {
		t.Error(s)
	}
}

func TestSebabDitolak(t *testing.T) {
	dua := []PaketTambalan{tambalSudo, tambalWPA}
	for _, x := range []struct {
		out   string
		err   error
		paket []PaketTambalan
		sebab string
	}{
		{simAman, nil, dua, ""},
		{simAman, nil, dua[:1], ""}, // tambalan lain boleh ikut
		{simHapus, errors.New("exit status 100"), dua, "menghapus"},
		{simAman + "Remv dbus-user-session [1.16]\n", nil, dua, "menghapus"},
		{simAman + "Inst openssh-common (1:10.6 Debian:13 [arm64])\n", nil, dua, "paket baru openssh-common"},
		{simAman + "Inst git-man [1] (2 Debian Backports:stable-backports [all])\n", nil, dua, "git-man yang bukan tambalan"},
		{"E: Version '9.9.9' for 'sudo' was not found\n", errors.New("exit status 100"), dua, "ditolak apt: E: Version"},
		{"", nil, dua, "tidak memasangnya"},
	} {
		if s := sebabDitolak(x.out, x.err, x.paket, dua); (s == "") != (x.sebab == "") || !strings.Contains(s, x.sebab) {
			t.Errorf("mau %q, dapat %q", x.sebab, s)
		}
	}
}

const petaLama = "7f9a000000-7f9a020000 r-xp 00000000 b3:01 1234                           /usr/lib/aarch64-linux-gnu/libssl.so.3 (deleted)\n"

// procUji meniru /proc: nomor proses ke isi maps dan cgroup-nya.
func procUji(l map[string][2]string) fstest.MapFS {
	m := fstest.MapFS{"uptime": {Data: []byte("1 1")}}
	for pid, x := range l {
		m[pid+"/maps"], m[pid+"/cgroup"] = &fstest.MapFile{Data: []byte(x[0])}, &fstest.MapFile{Data: []byte("0::" + x[1] + "\n")}
	}
	return m
}

func TestLayananLama(t *testing.T) {
	bersih := "7f9a000000-7f9a020000 r-xp 00000000 b3:01 1234   /usr/lib/aarch64-linux-gnu/libssl.so.3\n7f9b000000-7f9b020000 rw-p 00000000 00:00 0 \n"
	bukan := "7f9a000000-7f9a020000 r-xp 00000000 b3:01 9   /tmp/.modul-uji.so (deleted)\n7f9a000000-7f9a020000 rw-s 00000000 00:01 9   /memfd:libuji.so (deleted)\n7f9a000000-7f9a020000 r--s 00000000 b3:01 9   /usr/lib/locale/locale-archive (deleted)\n"
	m := &mesinKeamanan{proc: procUji(map[string][2]string{
		"1":  {petaLama, "/init.scope"},
		"20": {bersih, "/system.slice/bersih.service"},
		"21": {bukan, `/system.slice/system-azzura\x2dapp.slice/azzura-app@toko.service`},
		"30": {bersih + petaLama, "/system.slice/mariadb.service"},
		"31": {petaLama, "/system.slice/mariadb.service"},
		"32": {petaLama, `/system.slice/system-azzura\x2dapp.slice/azzura-app@kasir.service`},
		"33": {petaLama, "/system.slice/systemd-udevd.service/udev"},
		"34": {petaLama, "/user.slice/user-0.slice/user@0.service/init.scope"},
		"35": {petaLama, "/user.slice/user-0.slice/session-16.scope"},
		"36": {petaLama, "/machine.slice/libpod-0123abcd.scope/container"},
		"37": {petaLama, "/system.slice/cadangan-uji.service"},
		"38": {petaLama, "/system.slice/azzurapanel.service"},
		"39": {"", "/"},
	}), perintah: func(nama string, arg ...string) (string, error) {
		if arg[len(arg)-1] == "cadangan-uji.service" {
			return "oneshot\n", nil
		}
		return "simple\n", nil
	}}
	ulang, tunda := m.layananLama()
	if !slices.Equal(ulang, []string{"azzura-app@kasir.service", "mariadb.service"}) || !slices.Equal(tunda, []string{"init.scope", "session-16.scope", "systemd-udevd.service", "user@0.service"}) {
		t.Fatalf("ulang %q tunda %q", ulang, tunda)
	}
}

func TestBolehDimulaiUlang(t *testing.T) {
	for u, mau := range map[string]bool{"ssh.service": true, "mariadb.service": true, "azzura-app@kasir.service": true, "dbus.service": false, "systemd-logind.service": false, "user@0.service": false,
		"getty@tty1.service": false, "serial-getty@ttyAML0.service": false, "podman.socket": false, "session-3.scope": false, "init.scope": false} {
		if bolehDimulaiUlang(u) != mau {
			t.Error(u)
		}
	}
}

// aptTiruan menjawab seperti STB dengan dua tambalan. tolak: paket yang butuh paket baru.
type aptTiruan struct {
	tolak     string
	terputus  bool // dpkg tertinggal setengah jalan
	terpasang bool // pemasangannya sudah dijalankan
	gagal     error
	catatan   []string
}

func (a *aptTiruan) mesin(proc fstest.MapFS) *mesinKeamanan {
	return &mesinKeamanan{proc: proc, pasang: func(arg ...string) error {
		a.catatan = append(a.catatan, "PASANG "+strings.Join(arg, " "))
		a.terpasang = a.gagal == nil
		return a.gagal
	}, perintah: func(nama string, arg ...string) (string, error) {
		s := nama + " " + strings.Join(arg, " ")
		a.catatan = append(a.catatan, s)
		switch {
		case s == "apt-get update":
			return updateBeres, nil
		case s == "apt-get -s dist-upgrade":
			if a.terputus && !a.ada("dpkg --configure -a") {
				return "E: dpkg was interrupted, you must manually run 'dpkg --configure -a' to correct the problem.\n", errors.New("exit status 100")
			}
			return simAman + simLain, nil
		case strings.HasPrefix(s, "apt-get -s "):
			out := ""
			for _, x := range []PaketTambalan{tambalSudo, tambalWPA} {
				if strings.Contains(s, x.Nama+"=") {
					out += fmt.Sprintf("Inst %s [%s] (%s Debian-Security:13/stable-security [arm64])\n", x.Nama, x.Dari, x.Ke)
					if x.Nama == a.tolak {
						out += "Inst libbaru1 (1.0 Debian-Security:13/stable-security [arm64])\n"
					}
				}
			}
			return out, nil
		case strings.HasPrefix(s, "apt-mark showauto"):
			return "wpasupplicant\n", nil
		case strings.HasPrefix(s, "dpkg-query -W"):
			for _, x := range []PaketTambalan{tambalSudo, tambalWPA} {
				if arg[len(arg)-1] == x.Nama {
					if a.terpasang {
						return x.Ke + " installed\n", nil
					}
					return x.Dari + " installed\n", nil
				}
			}
		case strings.HasPrefix(s, "dpkg-query -L"):
			return "/.\n/lib/aarch64-linux-gnu/libssl.so.3\n", nil
		}
		return "", nil
	}}
}

func (a *aptTiruan) ada(s string) bool {
	return slices.ContainsFunc(a.catatan, func(x string) bool { return strings.Contains(x, s) })
}

func TestJalankanKeamanan(t *testing.T) {
	proc := procUji(map[string][2]string{"30": {petaLama, "/system.slice/ssh.service"}})

	a := &aptTiruan{}
	h, err := a.mesin(proc).jalankan()
	if err != nil || !h.Berhasil || h.Pesan != "2 tambalan keamanan dipasang" || len(h.Paket) != 2 || !slices.Equal(h.DimulaiUlang, []string{"ssh.service"}) || h.UlangSTB || !a.ada("systemctl try-restart ssh.service") || !a.ada("apt-mark auto wpasupplicant") {
		t.Fatalf("%+v %v %q", h, err, a.catatan)
	}

	a = &aptTiruan{tolak: "sudo"}
	h, err = a.mesin(proc).jalankan()
	if err != nil || h.Pesan != "1 tambalan keamanan dipasang, 1 dilewati" || !slices.Equal(h.Paket, []PaketTambalan{tambalWPA}) || !slices.Equal(h.Gagal, []GagalKeamanan{{"sudo", "perlu memasang paket baru libbaru1"}}) {
		t.Fatalf("%+v %v", h, err)
	}
	if i := slices.IndexFunc(a.catatan, func(s string) bool { return strings.HasPrefix(s, "PASANG") }); i < 0 || strings.Contains(a.catatan[i], "sudo") {
		t.Fatalf("yang dilewati ikut dipasang: %q", a.catatan)
	}

	// Pemasangan gagal: tidak ada layanan yang diganggu, dan yang masih memakai pustaka lama menunggu STB dinyalakan ulang.
	a = &aptTiruan{gagal: errors.New("apt-get gagal: disk penuh")}
	h, err = a.mesin(proc).jalankan()
	if err == nil || h.Berhasil || h.Pesan != "apt-get gagal: disk penuh" || len(h.Paket) != 0 || len(h.Gagal) != 2 || !h.UlangSTB || a.ada("try-restart") {
		t.Fatalf("%+v %v", h, err)
	}

	// Pemasangan yang dulu terputus dirapikan dulu, lalu tambalannya tetap terpasang.
	a = &aptTiruan{terputus: true}
	h, err = a.mesin(proc).jalankan()
	if err != nil || len(h.Paket) != 2 || !a.ada("dpkg --configure -a --force-confdef --force-confold") {
		t.Fatalf("%+v %v %q", h, err, a.catatan)
	}

	a = &aptTiruan{}
	if err := a.mesin(proc).simulasi(); err != nil || a.ada("PASANG") || a.ada("try-restart") || a.ada("apt-mark") {
		t.Fatalf("simulasi mengubah sesuatu: %v %q", err, a.catatan)
	}
}

func TestCatatKeamanan(t *testing.T) {
	d := t.TempDir()
	for i := range 13 {
		h := HasilKeamanan{Waktu: time.Date(2026, 12, 1+i, 5, 0, 0, 0, time.UTC), Berhasil: true, Pesan: fmt.Sprint("ke-", i), Paket: []PaketTambalan{tambalSudo}, Gagal: []GagalKeamanan{}, DimulaiUlang: []string{}}
		if err := catatKeamanan(d, h); err != nil {
			t.Fatal(err)
		}
	}
	h := bacaBerkasKeamanan(d)
	if h == nil || h.Pesan != "ke-12" || len(h.Riwayat) != 10 || h.Riwayat[0].Pesan != "ke-12" || h.Riwayat[9].Pesan != "ke-3" || h.Riwayat[0].Jumlah != 1 {
		t.Fatalf("%+v", h)
	}
	if st, err := os.Stat(filepath.Join(d, namaBerkasKeamanan)); err != nil || runtime.GOOS == "linux" && st.Mode().Perm() != 0o644 {
		t.Errorf("%v %v", st, err)
	}
	b, _ := os.ReadFile(filepath.Join(d, namaBerkasKeamanan))
	m := urai(t, string(b))
	for _, k := range []string{"waktu", "berhasil", "pesan", "paket", "gagal", "dimulai_ulang", "ulang_stb", "lama_detik", "riwayat"} {
		if _, ada := m[k]; !ada {
			t.Errorf("%s tidak tercatat", k)
		}
	}
	if err := os.WriteFile(filepath.Join(d, namaBerkasKeamanan), []byte("{rusak"), 0o600); err != nil || bacaBerkasKeamanan(d) != nil || catatKeamanan(d, HasilKeamanan{Waktu: time.Now()}) != nil {
		t.Error("berkas yang rusak tidak diganti")
	}
}

func TestKeamananAPI(t *testing.T) {
	u := buatUji(t)
	lama := waktuMenyala
	t.Cleanup(func() { waktuMenyala = lama })
	waktuMenyala = func() time.Time { return time.Time{} }
	saran := func() string {
		s := ""
		u.p.periksaKeamanan(func(tingkat, bagian, saran, judul string, a ...any) {
			s += fmt.Sprintf(judul, a...) + ". " + saran + "\n"
		})
		return s
	}
	lihat := func() map[string]any {
		r, isi := u.api("baca", "GET", "/api/v1/keamanan", nil)
		if r.StatusCode != 200 {
			t.Fatalf("%d %s", r.StatusCode, isi)
		}
		return urai(t, isi)
	}
	if m := lihat(); m["terakhir"] != nil || m["aktif"] != true || m["jadwal"] != jadwalKeamanan || len(m["riwayat"].([]any)) != 0 || saran() != "" {
		t.Fatalf("%v %q", m, saran())
	}
	catat := func(h HasilKeamanan) {
		if err := catatKeamanan(u.p.folder, h); err != nil {
			t.Fatal(err)
		}
	}
	catat(HasilKeamanan{Waktu: time.Now(), Berhasil: true, Pesan: "2 tambalan keamanan dipasang", Paket: []PaketTambalan{tambalSudo, tambalWPA}, UlangSTB: true})
	m := lihat()
	x := m["terakhir"].(map[string]any)
	if x["pesan"] != "2 tambalan keamanan dipasang" || x["ulang_stb"] != true || x["riwayat"] != nil || len(m["riwayat"].([]any)) != 1 {
		t.Fatalf("%v", m)
	}
	if s := saran(); !strings.Contains(s, "Nyalakan ulang STB saat senggang supaya tambalan keamanan terakhir dipakai semua program") {
		t.Error(s)
	}
	waktuMenyala = func() time.Time { return time.Now().Add(time.Minute) }
	if s := saran(); s != "" {
		t.Errorf("STB sudah dinyalakan ulang, sarannya masih ada: %s", s)
	}
	catat(HasilKeamanan{Waktu: time.Now().Add(-100 * time.Hour), Berhasil: true})
	if s := saran(); !strings.Contains(s, "sudah 4 hari tidak diperiksa") {
		t.Error(s)
	}
	catat(HasilKeamanan{Waktu: time.Now(), Pesan: "disk penuh"})
	if s := saran(); !strings.Contains(s, "Pembaruan keamanan terakhir gagal") || !strings.Contains(s, "disk penuh") {
		t.Error(s)
	}

	if r, _ := u.api("kelola", "POST", "/api/v1/keamanan/jalankan", nil); r.StatusCode != 403 {
		t.Errorf("izin kelola: %d", r.StatusCode)
	}
	if r, isi := u.api("penuh", "POST", "/api/v1/keamanan/jalankan", nil); r.StatusCode != 200 || !strings.Contains(isi, "latar belakang") {
		t.Errorf("%d %s", r.StatusCode, isi)
	}
	if r, isi := u.api("penuh", "POST", "/api/v1/modul/pembaruan/matikan", nil); r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, isi)
	}
	if r, isi := u.api("penuh", "POST", "/api/v1/keamanan/jalankan", nil); r.StatusCode != 409 {
		t.Errorf("bagian mati: %d %s", r.StatusCode, isi)
	}
	if m := lihat(); m["aktif"] != false || saran() != "" {
		t.Errorf("bagian mati: %v %q", m["aktif"], saran())
	}
	u.p.demo = true
	if m := lihat(); m["terakhir"] == nil || len(m["riwayat"].([]any)) != 3 {
		t.Errorf("demo: %v", m)
	}
}

func TestKalimatKeamanan(t *testing.T) {
	kini := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	h := func(hari int, beres bool, paket, gagal int) *berkasKeamanan {
		return &berkasKeamanan{HasilKeamanan: HasilKeamanan{Waktu: time.Date(2026, 12, hari, 5, 12, 0, 0, time.UTC), Berhasil: beres, Paket: make([]PaketTambalan, paket), Gagal: make([]GagalKeamanan, gagal)}}
	}
	dapat := []string{kalimatKeamanan(nil, kini), kalimatKeamanan(h(22, true, 3, 0), kini), kalimatKeamanan(h(23, true, 0, 0), kini), kalimatKeamanan(h(20, false, 0, 0), kini), kalimatKeamanan(h(23, true, 0, 2), kini)}
	mau := []string{"Belum pernah berjalan. Tiap hari sekitar pukul 05.00", "Terakhir kemarin 05.12: 3 paket diperbarui", "Terakhir hari ini 05.12: tidak ada tambalan baru", "Terakhir 20 Des 05.12: gagal", "Terakhir hari ini 05.12: 2 paket dilewati"}
	if !reflect.DeepEqual(dapat, mau) {
		t.Errorf("%q", dapat)
	}
}
