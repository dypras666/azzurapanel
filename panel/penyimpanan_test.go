package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func init() { jedaBertahan = 0 }

func TestDiskLuar(t *testing.T) {
	t.Parallel()
	d := t.TempDir()
	tulis(t, d, "proc/self/mounts", "/dev/mmcblk0p2 / ext4 rw 0 0\n/dev/mmcblk0p1 /boot vfat rw 0 0\n/dev/sda1 /srv/penyimpanan/ssd ext4 rw 0 0\n")
	partisi := func(nama, nomor, udev string) {
		tulis(t, d, "sys/class/block/"+nama+"/dev", nomor+"\n")
		tulis(t, d, "sys/class/block/"+nama+"/size", "2048\n")
		tulis(t, d, "run/udev/data/b"+nomor, udev)
	}
	partisi("mmcblk0p2", "179:2", "E:ID_FS_USAGE=filesystem\nE:ID_FS_TYPE=ext4\nE:ID_FS_UUID_ENC=aaaa-1\n")
	partisi("sda", "8:0", "E:ID_MODEL_ENC=Disk\n")
	partisi("sda1", "8:1", "S:disk\nE:ID_FS_USAGE=filesystem\nE:ID_FS_TYPE=ext4\nE:ID_FS_UUID_ENC=bbbb-2\nE:ID_FS_LABEL_ENC=data\\x20ku\nE:ID_VENDOR_ENC=Contoh\\x20\\x20\nE:ID_MODEL_ENC=SSD\n")
	partisi("sdb1", "8:17", "E:ID_FS_USAGE=filesystem\nE:ID_FS_TYPE=exfat\nE:ID_FS_UUID_ENC=7A2C-91EF\n")
	partisi("zram0", "252:0", "E:ID_FS_USAGE=filesystem\nE:ID_FS_TYPE=ext4\nE:ID_FS_UUID_ENC=cccc-3\n")
	m := buatMesinLokasi()
	m.akar = d
	l := m.Disk()
	if len(l) != 2 || l[0] != (DiskLuar{Alat: "sda1", UUID: "bbbb-2", FS: "ext4", Label: "data ku", Merek: "Contoh SSD", Ukuran: 1 << 20, Bisa: true}) || l[1].Bisa || !strings.Contains(l[1].Alasan, "exfat") {
		t.Errorf("%+v", l)
	}
	if !m.Terpasang("ssd") || m.Terpasang("nas") {
		t.Error("lokasi yang terpasang tidak dikenali")
	}
}

func TestLokasiSah(t *testing.T) {
	t.Parallel()
	usb := Lokasi{Nama: "ssd", Jenis: lokasiUSB, UUID: "3b1f-0c52", FS: "ext4"}
	nas := Lokasi{Nama: "nas1", Jenis: lokasiNAS, Alamat: "192.0.2.10:/volume1/azzura"}
	if !usb.sah() || !nas.sah() {
		t.Error("lokasi yang benar ditolak")
	}
	for _, l := range []Lokasi{{Nama: "a-b", Jenis: lokasiUSB, UUID: "3b1f-0c52", FS: "ext4"}, {Nama: "../x", Jenis: lokasiNAS, Alamat: nas.Alamat}, {Nama: "x", Jenis: lokasiUSB, UUID: "3b1f-0c52", FS: "exfat"},
		{Nama: "x", Jenis: lokasiUSB, UUID: "-o loop", FS: "ext4"}, {Nama: "x", Jenis: lokasiNAS, Alamat: "-o:/x"}, {Nama: "x", Jenis: lokasiNAS, Alamat: "nas:/a/../b"}, {Nama: "x", Jenis: "lain"}} {
		if l.sah() {
			t.Errorf("%+v lolos", l)
		}
	}
	if a := strings.Join(argMount(&nas), " "); !strings.Contains(a, "hard,nosuid,nodev") || strings.Contains(a, "soft") || strings.Contains(a, "noexec") {
		t.Error(a)
	}
	if l := tautanLokasi(&usb); len(l) != 2 || !strings.Contains(l[1], `/dev-disk-by\x2duuid-3b1f\x2d0c52.device.wants/azzurapenyimpanan@ssd.service`) {
		t.Error(l)
	}
	for x, mau := range map[string]bool{"/srv/plugin/postgresql": true, "/srv/mariadb/lama/data": true, "/srv/penyimpanan/ssd/azzura-plugin/postgresql": true, "/srv/penyimpanan/ssd/azzura-mariadb/lama": true,
		"/srv/plugin": false, "/srv/plugin/../aplikasi": false, "/etc": false, "/srv/aplikasi/toko": false, "/srv/penyimpanan/ssd": false, "/srv/penyimpanan/ssd/foto/x": false} {
		if polaJalurData.MatchString(x) != mau {
			t.Errorf("folder %s: mau %v", x, mau)
		}
	}
}

// Container biasa tidak boleh menyentuh data database di lokasi luar, dan folder yang hilang tidak dibuatkan.
func TestVolumeLokasi(t *testing.T) {
	t.Parallel()
	p, _ := podmanUji(t, nil)
	ada := FolderLokasi + "/ssd/" + isiPlugin + "/postgresql/data"
	if err := os.MkdirAll(filepath.Join(p.akar, ada), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, ikat, err := p.siapkanVolume([]string{ada + ":/x"}, "postgresql"); err != nil || len(ikat) != 1 || ikat[0]["source"] != ada {
		t.Errorf("folder milik sendiri ditolak: %v %v", err, ikat)
	}
	hilang := FolderLokasi + "/nas/" + isiPlugin + "/postgresql/data"
	for _, x := range [][2]string{{ada, ""}, {ada, "valkey"}, {FolderLokasi, ""}, {FolderLokasi + "/ssd", "postgresql"}, {FolderLokasi + "/ssd/foto", ""}, {hilang, "postgresql"}} {
		if _, _, err := p.siapkanVolume([]string{x[0] + ":/x"}, x[1]); err == nil {
			t.Errorf("%s lolos untuk plugin %q", x[0], x[1])
		}
	}
	if _, err := os.Stat(filepath.Join(p.akar, hilang)); err == nil {
		t.Error("folder di lokasi yang hilang malah dibuatkan")
	}
}

func TestSamaFolder(t *testing.T) {
	t.Parallel()
	a, b := t.TempDir(), t.TempDir()
	for _, d := range []string{a, b} {
		tulis(t, d, "isi/satu", "halo")
		tulis(t, d, "dua", strings.Repeat("x", 300<<10))
	}
	if err := samaFolder(a, b); err != nil {
		t.Fatal(err)
	}
	tulis(t, b, "isi/satu", "hapo")
	if samaFolder(a, b) == nil {
		t.Error("isi yang berbeda tidak ketahuan")
	}
	tulis(t, b, "isi/satu", "halo")
	tulis(t, b, "tiga", "")
	if samaFolder(a, b) == nil {
		t.Error("berkas tambahan tidak ketahuan")
	}
}

func TestPindahData(t *testing.T) {
	u := buatUji(t)
	luar := u.p.simpananLuar.(*lokasiDemo)
	kerja := func(metode, jalur string, isi any) string {
		t.Helper()
		r, s := u.api("penuh", metode, "/api/v1/"+jalur, isi)
		if r.StatusCode != http.StatusAccepted {
			t.Fatalf("%s: %d %s", jalur, r.StatusCode, s)
		}
		return u.tungguTugas(s).Galat
	}
	beres := func(metode, jalur string, isi any) {
		t.Helper()
		if g := kerja(metode, jalur, isi); g != "" {
			t.Fatalf("%s: %s", jalur, g)
		}
	}
	status := func(mau int, metode, jalur string, isi any) {
		t.Helper()
		if r, s := u.api("penuh", metode, "/api/v1/"+jalur, isi); r.StatusCode != mau {
			t.Errorf("%s %s: %d, mau %d: %s", metode, jalur, r.StatusCode, mau, s)
		}
	}
	status(409, "POST", "penyimpanan", map[string]any{"nama": "flash", "jenis": "usb", "uuid": "7A2C-91EF"})
	status(400, "POST", "penyimpanan", map[string]any{"nama": "nas", "jenis": "nas"})
	status(404, "POST", "plugin/postgresql", map[string]any{"lokasi": "ssd"})
	beres("POST", "penyimpanan", map[string]any{"nama": "ssd", "jenis": "usb", "uuid": luar.Disk()[0].UUID})
	status(409, "POST", "penyimpanan", map[string]any{"nama": "ssd2", "jenis": "usb", "uuid": luar.Disk()[0].UUID})
	beres("POST", "plugin/postgresql", nil)

	wadah := func() []string {
		u.p.wadah.(wadahDemo).mu.Lock()
		defer u.p.wadah.(wadahDemo).mu.Unlock()
		return u.p.wadah.(wadahDemo).rinci[awalanPlugin+"postgresql"].Volume
	}
	stb, ssd := u.p.folderData("postgresql", ""), u.p.folderData("postgresql", "ssd")
	tulis(t, stb, "data/isi", "penting")
	baca := func(d string) string { b, _ := os.ReadFile(filepath.Join(d, "data", "isi")); return string(b) }

	// Penyalinan yang gagal tidak mengubah apa pun.
	luar.mu.Lock()
	luar.gagal = errors.New("disk rusak")
	luar.mu.Unlock()
	if g := kerja("POST", "plugin/postgresql/pindah", map[string]any{"lokasi": "ssd"}); !strings.Contains(g, "tetap memakai data yang lama") {
		t.Errorf("galat: %s", g)
	}
	luar.mu.Lock()
	luar.gagal = nil
	luar.mu.Unlock()
	if v := wadah(); baca(stb) != "penting" || v[0] != "/srv/plugin/postgresql/data:/var/lib/postgresql" {
		t.Errorf("setelah gagal: %q %v", baca(stb), v)
	}

	beres("POST", "plugin/postgresql/pindah", map[string]any{"lokasi": "ssd"})
	if v := wadah(); baca(ssd) != "penting" || v[0] != "/srv/penyimpanan/ssd/azzura-plugin/postgresql/data:/var/lib/postgresql" {
		t.Errorf("setelah pindah: %q %v", baca(ssd), v)
	}
	if l, _ := filepath.Glob(stb + ".lama-*"); len(l) != 1 || baca(l[0]) != "penting" {
		t.Errorf("data lama tidak disimpan: %v", l)
	}
	status(409, "DELETE", "penyimpanan/ssd", nil) // masih dipakai
	status(409, "POST", "plugin/postgresql", map[string]any{"lokasi": "lain"})

	// Disk yang hilang: database tidak menyala dengan folder kosong, dan masalahnya dilaporkan.
	beres("PUT", "plugin/postgresql/aktif", map[string]any{"aktif": false})
	luar.mu.Lock()
	luar.putus = map[string]bool{"ssd": true}
	luar.mu.Unlock()
	if g := kerja("PUT", "plugin/postgresql/aktif", map[string]any{"aktif": true}); !strings.Contains(g, "tidak tersambung") {
		t.Errorf("menyala tanpa disk: %q", g)
	}
	if !slices.ContainsFunc(u.p.periksaServer(contextUji), func(m Masalah) bool { return m.Tingkat == "bahaya" && strings.Contains(m.Judul, "ssd") }) {
		t.Error("disk yang hilang tidak dilaporkan")
	}
	beres("POST", "penyimpanan/ssd/sambung", nil)
	if err := os.Rename(ssd, ssd+".x"); err != nil { // disk lain yang kebetulan terpasang di tempat yang sama
		t.Fatal(err)
	}
	if g := kerja("PUT", "plugin/postgresql/aktif", map[string]any{"aktif": true}); !strings.Contains(g, "tidak ada di lokasi") {
		t.Errorf("menyala dengan folder kosong: %q", g)
	}
	_ = os.Rename(ssd+".x", ssd)
	beres("PUT", "plugin/postgresql/aktif", map[string]any{"aktif": true})
	beres("POST", "plugin/postgresql/pindah", map[string]any{"hapus_lama": true})
	if _, err := os.Stat(ssd); err == nil || baca(stb) != "penting" {
		t.Error("kembali ke STB: data lama masih ada atau isinya hilang")
	}

	beres("POST", "mariadb", map[string]any{"nama": "lama", "seri": "10.11", "lokasi": "ssd"})
	beres("POST", "mariadb/lama/pindah", nil)
	if s, _ := u.p.spekMaria("lama"); s.Lokasi != "" {
		t.Errorf("%+v", s)
	}
	beres("POST", "mariadb/lama/pindah", map[string]any{"lokasi": "ssd"})
	beres("DELETE", "mariadb/lama", nil)
	if _, err := os.Stat(u.p.folderDataMaria("lama", "ssd")); err == nil {
		t.Error("data server yang dihapus tertinggal di disk")
	}
	beres("DELETE", "penyimpanan/ssd", nil)
}

func TestReplikasi(t *testing.T) {
	u := buatUji(t)
	pasang := func(id string, setelan map[string]string) {
		t.Helper()
		r, s := u.api("kelola", "POST", "/api/v1/plugin/"+id, map[string]any{"setelan": setelan})
		if r.StatusCode != 202 {
			t.Fatalf("%s: %d %s", id, r.StatusCode, s)
		}
		if x := u.tungguTugas(s); x.Galat != "" {
			t.Fatal(x.Galat)
		}
	}
	pasang("postgresql", nil)
	utama, replika := "/api/v1/plugin/postgresql/replikasi", "/api/v1/plugin/postgresql-replika/replikasi"
	if _, s := u.api("baca", "GET", utama, nil); urai(t, s)["terbuka"] != false {
		t.Error(s)
	}
	r, s := u.api("kelola", "POST", utama, nil)
	d := urai(t, s)
	sandi, _ := d["sandi"].(string)
	if r.StatusCode != 200 || !polaSandiReplika.MatchString(sandi) {
		t.Fatalf("%d %s", r.StatusCode, s)
	}
	if _, s := u.api("kelola", "POST", utama, nil); urai(t, s)["sandi"] != sandi {
		t.Error("sandi replikasi berubah saat dibuka lagi")
	}
	if r, s := u.api("baca", "GET", utama, nil); r.StatusCode != 200 || strings.Contains(s, sandi) || len(urai(t, s)["replika"].([]any)) != 1 {
		t.Errorf("%d %s", r.StatusCode, s)
	}
	pasang("postgresql-replika", map[string]string{"port": "8100", "sandi": sandi})
	if _, s := u.api("baca", "GET", replika, nil); urai(t, s)["tersambung"] != true {
		t.Error(s)
	}
	if r, _ := u.api("kelola", "POST", replika+"/utama", nil); r.StatusCode != 403 {
		t.Errorf("izin kelola bisa mengganti server utama: %d", r.StatusCode)
	}
	if r, _ := u.api("penuh", "POST", utama+"/utama", nil); r.StatusCode != 409 {
		t.Errorf("server utama dijadikan utama: %d", r.StatusCode)
	}
	for _, mau := range []int{200, 409} {
		if r, s := u.api("penuh", "POST", replika+"/utama", nil); r.StatusCode != mau {
			t.Errorf("%d, mau %d: %s", r.StatusCode, mau, s)
		}
	}
	if r, s := u.api("penuh", "DELETE", utama, nil); r.StatusCode != 200 {
		t.Errorf("tutup: %d %s", r.StatusCode, s)
	}
	l := uraiSalinan("azzura_a|t|192.0.2.2|streaming|120|reserved\nazzura_b|f||||\nazzura_c|f|||9|lost\n")
	if len(l) != 3 || !l[0].Tersambung || l[0].Tertinggal != 120 || l[1].Tersambung || !l[2].Putus {
		t.Errorf("%+v", l)
	}
}

func TestPodmanJalankan(t *testing.T) {
	t.Parallel()
	jawab := map[string]string{"POST /containers/pg/exec": `201|{"Id":"e1"}`, "POST /exec/e1/start": "\x01\x00\x00\x00\x00\x00\x00\x03ya\n", "GET /exec/e1/json": `{"ExitCode":0}`}
	p, masuk := podmanUji(t, jawab)
	s, err := p.Jalankan(contextUji, "pg", "postgres", []string{"sh"}, []string{"SQL=select 1"})
	if err != nil || s != "ya\n" {
		t.Errorf("%q %v", s, err)
	}
	var isi struct {
		User string
		Cmd  []string
	}
	_ = json.Unmarshal([]byte(strings.TrimPrefix(masuk()[0], "POST /containers/pg/exec? ")), &isi)
	if isi.User != "postgres" || len(isi.Cmd) != 1 {
		t.Errorf("%+v", isi)
	}
	jawab["GET /exec/e1/json"] = `{"ExitCode":3}`
	if _, err := p.Jalankan(contextUji, "pg", "postgres", []string{"sh"}, nil); err == nil {
		t.Error("perintah yang gagal dianggap berhasil")
	}
}
