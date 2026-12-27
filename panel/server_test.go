package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// podmanUji meniru Podman: mencatat permintaan dan menjawab dengan contoh jawaban aslinya.
func podmanUji(t *testing.T, jawab map[string]string) (*podman, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var masuk []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		k := r.Method + " " + strings.TrimPrefix(r.URL.Path, "/v5.0.0/libpod")
		mu.Lock()
		masuk = append(masuk, k+"?"+r.URL.RawQuery+" "+string(b))
		mu.Unlock()
		j, ada := jawab[k]
		if !ada {
			w.WriteHeader(404)
			_, _ = io.WriteString(w, `{"cause":"no such container","message":"tidak ada","response":404}`)
			return
		}
		if status, isi, ok := strings.Cut(j, "|"); ok && len(status) == 3 {
			n := 0
			_, _ = fmt.Sscan(status, &n)
			w.WriteHeader(n)
			j = isi
		}
		_, _ = io.WriteString(w, j)
	}))
	t.Cleanup(s.Close)
	p := buatPodman("tidak-dipakai")
	p.akar = t.TempDir()
	p.klien.Transport.(*http.Transport).DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", s.Listener.Addr().String())
	}
	return p, func() []string { mu.Lock(); defer mu.Unlock(); return append([]string{}, masuk...) }
}

func tulis(t *testing.T, akar, nama, isi string) {
	t.Helper()
	f := filepath.Join(akar, filepath.FromSlash(nama))
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte(isi), 0o644); err != nil {
		t.Fatal(err)
	}
}

const idUji = "3f1c0a9be7d2aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func TestPodmanDaftar(t *testing.T) {
	t.Parallel()
	p, _ := podmanUji(t, map[string]string{"GET /containers/json": `[
	 {"Id":"` + idUji + `","Names":["situs"],"Image":"docker.io/library/nginx:alpine","State":"running","Created":"2026-12-20T10:00:00.5+07:00","StartedAt":1766203200,"ExitCode":0,"Pid":77,"Networks":["podman"],"Ports":[{"host_ip":"","container_port":80,"host_port":8080,"range":2,"protocol":"tcp"}]},
	 {"Id":"bbbbbbbbbbbbbbbbbbbb","Names":["rusak"],"Image":"x","State":"exited","Created":"2026-12-20T10:00:00Z","ExitCode":1,"Ports":null},
	 {"Id":"cccccccccccccccccccc","Names":["dihentikan"],"Image":"x","State":"exited","Created":"2026-12-20T10:00:00Z","ExitCode":137},
	 {"Id":"dddddddddddddddddddd","Names":["infra"],"IsInfra":true,"State":"running","Created":"2026-12-20T10:00:00Z"}]`})
	cg := "sys/fs/cgroup/machine.slice/libpod-" + idUji + ".scope/"
	tulis(t, p.akar, cg+"memory.current", "7340032\n")
	tulis(t, p.akar, cg+"cpu.stat", "usage_usec 1000000\nuser_usec 1\n")
	tulis(t, p.akar, cg+"memory.max", "67108864\n")
	tulis(t, p.akar, cg+"memory.stat", "anon 1\ninactive_file 1048576\nactive_file 5\n")
	tulis(t, p.akar, cg+"pids.current", "5\n")
	tulis(t, p.akar, cg+"io.stat", "179:0 rbytes=100 wbytes=20 rios=1\n8:0 rbytes=5 wbytes=1 rios=1\n9:0\n")
	tulis(t, p.akar, "proc/77/net/dev", "Inter-|   Receive |  Transmit\n face |bytes packets|bytes\n    lo: 9 1 0 0 0 0 0 0 9 1 0 0 0 0 0 0\n  eth0: 700 4 0 0 0 0 0 0 300 2 0 0 0 0 0 0\n")
	l, err := p.Daftar(contextUji)
	if err != nil || len(l) != 3 {
		t.Fatalf("%v %+v", err, l)
	}
	if l[0].Nama != "dihentikan" || l[0].Keadaan != "berhenti" || l[1].Keadaan != "gagal" {
		t.Errorf("%+v", l)
	}
	if s := l[2]; s.ID != idUji[:12] || s.Keadaan != "jalan" || s.Memori != 6<<20 || s.PakaiProgram != (PakaiProgram{64 << 20, 5, 105, 21, 700, 300, true, true}) || strings.Join(s.Port, " ") != "8080:80/tcp 8081:81/tcp" || s.Mulai.IsZero() {
		t.Errorf("%+v", s)
	}
}

func TestPodmanBuat(t *testing.T) {
	t.Parallel()
	p, masuk := podmanUji(t, map[string]string{
		"POST /images/pull":                    `{"stream":"Trying to pull docker.io/library/redis:7...\n"}` + "\n" + `{"images":["abc"],"id":"abc"}`,
		"POST /containers/create":              `201|{"Id":"` + idUji + `","Warnings":[]}`,
		"POST /containers/" + idUji + "/start": "204|",
		"GET /containers/json":                 `[{"Id":"` + idUji + `","Names":["gudang"],"Image":"docker.io/library/redis:7","State":"running","Created":"2026-12-20T10:00:00Z"}]`,
	})
	var kabar []string
	c, err := p.Buat(contextUji, SpekContainer{Nama: "gudang", Image: "redis:7", Port: []string{"6379:6379", "5353:53/udp"}, Env: map[string]string{"A": "b"}, Volume: []string{"data:/data", "/srv/gudang:/impor:ro"},
		Perintah: []string{"redis-server"}, MemoriMB: 64, CPU: 0.5, Otomatis: true}, func(s string) { kabar = append(kabar, s) })
	if err != nil || c.Nama != "gudang" {
		t.Fatalf("%v %+v", err, c)
	}
	var isi map[string]any
	for _, m := range masuk() {
		if strings.HasPrefix(m, "POST /containers/create? ") {
			_ = json.Unmarshal([]byte(strings.TrimPrefix(m, "POST /containers/create? ")), &isi)
		}
	}
	b, _ := json.Marshal(isi)
	for _, x := range []string{`"image":"docker.io/library/redis:7"`, `"restart_policy":"always"`, `"memory":{"limit":67108864}`, `"cpu":{"period":100000,"quota":50000}`, `"host_port":5353,"protocol":"udp"`,
		`{"Dest":"/data","Name":"data","Options":[]}`, `{"destination":"/impor","options":["rbind","ro"],"source":"/srv/gudang","type":"bind"}`, `"env":{"A":"b"}`, `"command":["redis-server"]`} {
		if !strings.Contains(string(b), x) {
			t.Errorf("spek tidak memuat %s\n%s", x, b)
		}
	}
	if strings.Contains(string(b), "netns") {
		t.Error("container biasa tidak boleh memakai jaringan STB")
	}
	if _, err := p.Buat(contextUji, SpekContainer{Nama: "gudang", Image: "redis:7", jaringanSTB: true}, func(string) {}); err != nil {
		t.Error(err)
	}
	if l := masuk(); !strings.Contains(strings.Join(l, "\n"), `"netns":{"nsmode":"host"}`) {
		t.Error("jaringan STB tidak diminta ke Podman")
	}
	if strings.Contains(string(b), "privileged") {
		t.Error("container tidak boleh istimewa")
	}
	if st, err := os.Stat(filepath.Join(p.akar, "srv", "gudang")); err != nil || !st.IsDir() {
		t.Error("folder /srv/gudang harus dibuatkan")
	}
	if len(kabar) < 3 {
		t.Errorf("kabar kemajuan: %v", kabar)
	}
	for _, v := range []string{"/etc:/x", "/srv/../etc:/x", "/srv:/x", "/:/x", "data:relatif", "../a:/x", "/srv/a:/x:rw,suid"} {
		if _, _, err := p.siapkanVolume([]string{v}, ""); err == nil {
			t.Errorf("volume %s lolos", v)
		}
	}
	luar := t.TempDir()
	if err := os.Symlink(luar, filepath.Join(p.akar, "srv", "keluar")); err == nil {
		if _, _, err := p.siapkanVolume([]string{"/srv/keluar:/x"}, ""); err == nil {
			t.Error("tautan yang mengarah ke luar /srv lolos")
		}
	}
}

func TestPodmanGagal(t *testing.T) {
	t.Parallel()
	p, masuk := podmanUji(t, map[string]string{
		"GET /images/docker.io/library/a:latest/exists": "204|",
		"POST /containers/create":                       `201|{"Id":"baru123"}`,
		"POST /containers/baru123/start":                `500|{"cause":"address already in use","message":"rootlessport listen tcp 0.0.0.0:8080: bind: address already in use","response":500}`,
		"DELETE /containers/baru123":                    `[]`,
		"POST /images/pull":                             `{"error":"no image found in manifest list for architecture arm64"}`,
		"POST /images/prune":                            `[{"Id":"a","Size":1000,"Err":null},{"Id":"b","Size":5,"Err":{}}]`,
	})
	if _, err := p.Buat(contextUji, SpekContainer{Nama: "a", Image: "a"}, func(string) {}); err == nil || !strings.Contains(err.Error(), "address already in use") {
		t.Errorf("%v", err)
	}
	if l := strings.Join(masuk(), "\n"); !strings.Contains(l, "DELETE /containers/baru123?force=true&v=false") {
		t.Errorf("container yang gagal menyala harus dibersihkan tanpa menghapus volume:\n%s", l)
	}
	if err := p.TarikImage(contextUji, "b", func(string) {}); err == nil || !strings.Contains(err.Error(), "arm64") {
		t.Errorf("%v", err)
	}
	if n, b, err := p.BersihkanImage(contextUji); n != 1 || b != 1000 || err != nil {
		t.Errorf("%d %d %v", n, b, err)
	}
	if _, err := p.Lihat(contextUji, "tidak-ada"); sebagaiGalat(err).Status != 404 {
		t.Errorf("%v", err)
	}
	p.klien.Transport.(*http.Transport).DialContext = func(context.Context, string, string) (net.Conn, error) {
		return nil, &net.OpError{Op: "dial", Err: os.ErrNotExist}
	}
	if _, err := p.Daftar(contextUji); sebagaiGalat(err).Status != 503 {
		t.Errorf("Podman mati: %v", err)
	}
}

func TestPodmanLihatDanLog(t *testing.T) {
	t.Parallel()
	bingkai := func(jenis byte, s string) string {
		h := make([]byte, 8)
		h[0] = jenis
		binary.BigEndian.PutUint32(h[4:], uint32(len(s)))
		return string(h) + s
	}
	p, _ := podmanUji(t, map[string]string{
		"GET /containers/situs/json": `{"Id":"` + idUji + `","Name":"situs","ImageName":"docker.io/library/nginx:alpine","State":{"Status":"exited","ExitCode":3,"OOMKilled":true,"StartedAt":"2026-12-20T10:00:00Z"},
			"Config":{"Env":["TZ=Asia/Jakarta","DB_PASSWORD=rahasia","API_KEY=abc","KOSONG="],"Cmd":["nginx"]},"HostConfig":{"Memory":67108864,"RestartPolicy":{"Name":"always"}},
			"Mounts":[{"Type":"volume","Name":"data","Source":"/var/lib/x","Destination":"/data","RW":true},{"Type":"bind","Source":"/srv/situs","Destination":"/web","RW":false}],
			"NetworkSettings":{"Networks":{"podman":{"IPAddress":"10.88.0.5"}}}}`,
		"GET /containers/situs/logs": bingkai(1, "satu\n") + bingkai(2, "dua \xff\n"),
	})
	r, err := p.Lihat(contextUji, "situs")
	if err != nil || r.Keadaan != "gagal" || !r.Kehabisan || !r.Otomatis || r.IP != "10.88.0.5" || r.MemoriMaks != 64<<20 || strings.Join(r.Volume, " ") != "data:/data /srv/situs:/web:ro" {
		t.Fatalf("%v %+v", err, r)
	}
	if r.Env["TZ"] != "Asia/Jakarta" || strings.Contains(fmt.Sprint(r.Env), "rahasia") || strings.Contains(fmt.Sprint(r.Env), "abc") {
		t.Errorf("env: %v", r.Env)
	}
	if s, err := p.Log(contextUji, "situs", 10); err != nil || s != "satu\ndua \uFFFD\n" {
		t.Errorf("%q %v", s, err)
	}
	if s := uraiLog([]byte("log polos tanpa kepala\n")); s != "log polos tanpa kepala\n" {
		t.Errorf("%q", s)
	}
}

func TestImageLengkap(t *testing.T) {
	t.Parallel()
	for a, b := range map[string]string{"nginx": "docker.io/library/nginx:latest", "nginx:alpine": "docker.io/library/nginx:alpine", "louislam/uptime-kuma:1": "docker.io/louislam/uptime-kuma:1", "ghcr.io/a/b": "ghcr.io/a/b:latest",
		"localhost/x:1": "localhost/x:1", "reg.rumah.net:5000/a": "reg.rumah.net:5000/a:latest"} {
		if h := imageLengkap(a); h != b || !polaImage.MatchString(a) {
			t.Errorf("%s = %s, mau %s", a, h, b)
		}
	}
}

func TestSistem(t *testing.T) {
	a := t.TempDir()
	s := &sistemAsli{akar: a}
	tulis(t, a, "proc/stat", "cpu  100 0 100 800 0 0 0 0 50 0\ncpu0 1 1 1 1\n")
	tulis(t, a, "proc/meminfo", "MemTotal: 1816960 kB\nMemFree: 100 kB\nMemAvailable: 908480 kB\nSwapTotal: 908480 kB\nSwapFree: 908480 kB\n")
	tulis(t, a, "proc/uptime", "3661.55 1000.00\n")
	tulis(t, a, "proc/loadavg", "0.42 0.38 0.31 1/200 999\n")
	tulis(t, a, "proc/device-tree/model", "Amlogic Meson GXL (S905X) P212\x00")
	tulis(t, a, "proc/cpuinfo", "processor\t: 0\nBogoMIPS\t: 48.00\nCPU implementer\t: 0x41\nCPU part\t: 0xd03\n\nprocessor\t: 1\nCPU implementer\t: 0x41\nCPU part\t: 0xd03\n")
	tulis(t, a, "proc/net/dev", "Inter-|\n face |\n    lo: 5 0 0 0 0 0 0 0 5 0 0 0 0 0 0 0\n  eth0: 1000 0 0 0 0 0 0 0 500 0 0 0 0 0 0 0\npodman0: 9 0 0 0 0 0 0 0 9 0 0 0 0 0 0 0\n")
	tulis(t, a, "proc/mounts", "/dev/mmcblk1p2 / ext4 rw 0 0\n/dev/mmcblk1p1 /boot vfat rw 0 0\n/dev/zram1 /var/log ext4 rw 0 0\noverlay /x overlay rw 0 0\n/dev/sda1 /mnt/ssd\\040besar ext4 rw 0 0\n/dev/mmcblk1p2 /srv ext4 rw 0 0\n")
	tulis(t, a, "sys/class/thermal/thermal_zone0/temp", "53400\n")
	tulis(t, a, "sys/devices/system/cpu/cpu0/cpufreq/scaling_cur_freq", "1512000\n")
	tulis(t, a, "etc/os-release", "NAME=x\nPRETTY_NAME=\"Armbian 26.11 trixie\"\n")
	lama := ukurDisk
	ukurDisk = func(string) (uint64, uint64, uint64, error) { return 1000, 400, 300, nil }
	defer func() { ukurDisk = lama }()
	r, err := s.Ringkasan(contextUji)
	if err != nil {
		t.Fatal(err)
	}
	if r.OS != "Armbian 26.11 trixie" || r.Model != "Amlogic Meson GXL (S905X) P212" || r.Nyala != 3661 || r.CPU.Suhu != 53.4 || r.CPU.MHz != 1512 || r.CPU.Beban[2] != 0.31 {
		t.Errorf("%+v", r)
	}
	if r.CPU.Nama != "Cortex-A53" || r.CPU.Arsi == "" {
		t.Errorf("prosesor: %+v", r.CPU)
	}
	for isi, mau := range map[string]string{
		"model name\t: Intel(R) Celeron(R) N5105 @ 2.00GHz\nCPU part\t: 0xd03\n":                                        "Intel(R) Celeron(R) N5105 @ 2.00GHz",
		"CPU implementer\t: 0x41\nCPU part\t: 0xd05\n\nCPU implementer\t: 0x41\nCPU part\t: 0xd0b\nCPU part\t: 0xd05\n": "Cortex-A55 + Cortex-A76",
		"CPU implementer\t: 0x51\nCPU part\t: 0xd03\n":                                                                  "", // bukan buatan Arm: nomornya berarti lain
		"CPU implementer\t: 0x41\nCPU part\t: 0xfff\n":                                                                  "",
		"": "",
		// Kernel STB menulis nama umum di "model name", jadi nomor intinya yang dipakai.
		"model name\t: ARMv8 Processor rev 4 (v8l)\nCPU implementer\t: 0x41\nCPU part\t: 0xd03\n": "Cortex-A53",
		"model name\t: ARMv8 Processor rev 4 (v8l)\nCPU implementer\t: 0x41\nCPU part\t: 0xfff\n": "ARMv8 Processor rev 4 (v8l)",
	} {
		if n := namaProsesor(isi); n != mau {
			t.Errorf("namaProsesor(%q) = %q, mau %q", isi, n, mau)
		}
	}
	if r.RAM.Persen != 50 || r.RAM.Total != 1816960<<10 || r.Swap.Terpakai != 0 {
		t.Errorf("RAM: %+v %+v", r.RAM, r.Swap)
	}
	if len(r.Disk) != 2 || r.Disk[0].Tempat != "/" || r.Disk[1].Tempat != "/mnt/ssd besar" || r.Disk[0].Terpakai != 600 || r.Disk[0].Persen != 66.7 {
		t.Errorf("disk: %+v", r.Disk)
	}
	if len(r.Jaringan) != 1 || r.Jaringan[0].Nama != "eth0" {
		t.Errorf("jaringan: %+v", r.Jaringan)
	}
	// 100 satuan waktu berikutnya: 75 sibuk, 25 diam.
	time.Sleep(210 * time.Millisecond)
	tulis(t, a, "proc/stat", "cpu  150 0 125 815 10 0 0 0 50 0\n")
	tulis(t, a, "proc/net/dev", "  eth0: 101000 0 0 0 0 0 0 0 500 0 0 0 0 0 0 0\n")
	r, _ = s.Ringkasan(contextUji)
	if r.CPU.Persen != 75 {
		t.Errorf("CPU: %v", r.CPU.Persen)
	}
	if v := r.Jaringan[0].Turun; v < 50000 || v > 500000 || r.Jaringan[0].Naik != 0 {
		t.Errorf("kecepatan jaringan: %+v", r.Jaringan[0])
	}
}

func TestLayanan(t *testing.T) {
	t.Parallel()
	out := "Id=mariadb.service\nDescription=MariaDB 11.8\nLoadState=loaded\nActiveState=active\nSubState=running\nUnitFileState=enabled\nMemoryCurrent=155189248\n\n" +
		"Id=podman.socket\nDescription=Podman API\nLoadState=loaded\nActiveState=failed\nSubState=failed\nUnitFileState=disabled\nMemoryCurrent=[not set]\n\n" +
		"Id=x.service\nDescription=x.service\nLoadState=not-found\nActiveState=inactive\nSubState=dead\nUnitFileState=\nMemoryCurrent=18446744073709551615\n"
	l := uraiLayanan(out, []string{"mariadb.service", "podman.socket", "x.service"}, map[string]string{"mariadb.service": "Database"})
	if len(l) != 3 || l[0].Keadaan != "jalan" || !l[0].Otomatis || l[0].Memori != 155189248 || l[0].Nama != "Database" || l[1].Keadaan != "gagal" || l[1].Otomatis || l[1].Memori != 0 || l[2].Keadaan != "tidak terpasang" || l[2].Memori != 0 {
		t.Errorf("%+v", l)
	}
	for _, u := range []string{"--force.service", "../x.service", "a b.service", "x", "ssh.service;reboot", ""} {
		if polaUnit.MatchString(u) {
			t.Errorf("unit %q lolos", u)
		}
	}
}

func TestSQLMariaDB(t *testing.T) {
	t.Parallel()
	mau := "CREATE DATABASE `toko_a` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci|CREATE USER 'kasir'@'%' IDENTIFIED BY 'abc!12345'|GRANT ALL PRIVILEGES ON `toko\\_a`.* TO 'kasir'@'%'"
	if s := strings.Join(sqlBuat("toko_a", "kasir", "abc!12345", true), "|"); s != mau {
		t.Errorf("%q", s)
	}
	// Tanpa jaringan, aplikasi di STB bisa masuk lewat soket maupun lewat 127.0.0.1.
	if s := strings.Join(sqlBuat("a", "a", "abc!12345", false), "|"); !strings.Contains(s, "'a'@'localhost'") || !strings.Contains(s, "'a'@'127.0.0.1'") || strings.Contains(s, "%") {
		t.Errorf("%q", s)
	}
	l := susunDB([][]string{{"toko_a", "1024", "3"}, {"blog", "0", "0"}}, [][]string{{`toko\_a`, "kasir", "%"}, {"blog", "blog", "127.0.0.1"}, {"blog", "blog", "localhost"}, {"tokoXa", "lain", "%"}})
	if len(l) != 2 || l[0].Nama != "blog" || len(l[0].Pengguna) != 1 || l[0].Pengguna[0].Jaringan || l[1].Ukuran != 1024 || len(l[1].Pengguna) != 1 || l[1].Pengguna[0].Nama != "kasir" || !l[1].Pengguna[0].Jaringan {
		t.Errorf("%+v", l)
	}
}

func TestGrafikDanTugas(t *testing.T) {
	t.Parallel()
	g := &Grafik{}
	awal := time.Unix(1_800_000_000, 0)
	for i := 0; i < 400; i++ {
		g.Tambah(&Ringkasan{Waktu: awal.Add(time.Duration(i) * jedaTitik), CPU: CPU{Persen: float64(i % 100)}})
	}
	for _, n := range []int{10, 47, 60, 359, 360} {
		x := g.Ambil("1jam", n)
		if len(x.Waktu) > n || len(x.Waktu) < n/2 || x.Waktu[len(x.Waktu)-1] != awal.Add(399*jedaTitik).Unix() || len(x.CPU) != len(x.Waktu) {
			t.Errorf("titik %d: %d", n, len(x.Waktu))
		}
	}
	if x := g.Ambil("24jam", 360); len(x.Waktu) != 14 {
		t.Errorf("24 jam: %d", len(x.Waktu))
	}
	if x := (&Grafik{}).Ambil("1jam", 60); x.Waktu == nil || len(x.Waktu) != 0 {
		t.Error("grafik kosong harus berupa daftar kosong")
	}
	q := buatAntre()
	a, _ := q.Mulai("panik", time.Second, func(context.Context, func(string)) (any, error) { panic("aduh") })
	b, _ := q.Mulai("lama", 30*time.Millisecond, func(ctx context.Context, _ func(string)) (any, error) { <-ctx.Done(); return nil, ctx.Err() })
	if x, _ := q.Tunggu(contextUji, a.ID, 5*time.Second); x.Keadaan != "gagal" || !strings.Contains(x.Galat, "aduh") {
		t.Errorf("%+v", x)
	}
	if x, _ := q.Tunggu(contextUji, b.ID, 5*time.Second); x.Keadaan != "gagal" || !strings.Contains(x.Galat, "batas waktu") {
		t.Errorf("%+v", x)
	}
	tahan := make(chan struct{})
	defer close(tahan)
	var err error
	for i := 0; i < maksTugasHidup+1; i++ {
		_, err = q.Mulai("antre", time.Minute, func(context.Context, func(string)) (any, error) { <-tahan; return nil, nil })
	}
	if sebagaiGalat(err).Status != 429 {
		t.Errorf("tugas berlebihan harus ditolak: %v", err)
	}
}

func TestSimpanan(t *testing.T) {
	t.Parallel()
	d := t.TempDir()
	s, _ := bukaSimpanan(d)
	if err := s.Ubah(func(x *Data) error { x.Setelan.CadanganJam = 5; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := s.Ubah(func(x *Data) error { x.Setelan.CadanganJam = 9; return galat(400, "batal") }); err == nil || s.Lihat().Setelan.CadanganJam != 5 {
		t.Error("perubahan yang gagal tidak boleh dipakai")
	}
	if s2, err := bukaSimpanan(d); err != nil || s2.Lihat().Setelan.CadanganJam != 5 {
		t.Error("data tidak tersimpan")
	}
	_ = os.WriteFile(s.path, []byte("{rusak"), 0o600)
	if _, err := bukaSimpanan(d); err == nil {
		t.Error("berkas rusak harus menghentikan panel, bukan dianggap kosong")
	}
	r := bukaRiwayat(d)
	for i := 0; i < maksRiwayat+20; i++ {
		r.Tambah(Catatan{Aksi: fmt.Sprint(i)})
	}
	if l := bukaRiwayat(d).Terbaru(1000); len(l) != maksRiwayat || l[0].Aksi != fmt.Sprint(maksRiwayat+19) {
		t.Errorf("riwayat: %d", len(l))
	}
}
