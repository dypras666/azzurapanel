package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Pakai adalah jumlah terpakai dari sebuah total, dalam byte.
type Pakai struct {
	Total    uint64  `json:"total"`
	Terpakai uint64  `json:"terpakai"`
	Persen   float64 `json:"persen"`
}

type Disk struct {
	Tempat string `json:"tempat"`
	Alat   string `json:"alat"`
	Jenis  string `json:"jenis"`
	Pakai
}

type Jaringan struct {
	Nama   string   `json:"nama"`
	Alamat []string `json:"alamat"`
	Turun  float64  `json:"turun_bps"` // byte per detik
	Naik   float64  `json:"naik_bps"`
}

type CPU struct {
	Persen float64    `json:"persen"`
	Inti   int        `json:"inti"`
	Beban  [3]float64 `json:"beban"`
	MHz    int        `json:"mhz"`
	Nama   string     `json:"nama"`       // nama prosesor, kosong kalau tidak dikenali
	Arsi   string     `json:"arsitektur"` // misalnya arm64
	Suhu   float64    `json:"suhu_c"`     // 0 berarti tidak ada sensor
}

type Ringkasan struct {
	Host     string     `json:"host"`
	Model    string     `json:"model"`
	OS       string     `json:"os"`
	Kernel   string     `json:"kernel"`
	Nyala    int64      `json:"nyala_detik"`
	Waktu    time.Time  `json:"waktu"`
	Zona     string     `json:"zona"` // zona waktu, misalnya Asia/Jakarta
	CPU      CPU        `json:"cpu"`
	RAM      Pakai      `json:"ram"`
	Swap     Pakai      `json:"swap"`
	Disk     []Disk     `json:"disk"`
	Jaringan []Jaringan `json:"jaringan"`
}

type Layanan struct {
	Unit       string `json:"unit"`
	Nama       string `json:"nama"`
	Ket        string `json:"ket"`
	Keadaan    string `json:"keadaan"` // jalan, mati, gagal, tidak terpasang
	Rinci      string `json:"rinci"`
	Otomatis   bool   `json:"otomatis"` // ikut menyala saat boot
	Memori     uint64 `json:"memori"`
	BolehHenti bool   `json:"boleh_henti"`
}

// Sistem adalah semua yang menyentuh STB secara langsung.
type Sistem interface {
	Ringkasan(ctx context.Context) (*Ringkasan, error)
	Daya(ctx context.Context, aksi string) error // reboot atau poweroff
	AturZona(ctx context.Context, zona string) error
	Zona() string // nama zona waktu STB, misalnya Asia/Jakarta
	Layanan(ctx context.Context) ([]Layanan, error)
	AksiLayanan(ctx context.Context, unit, aksi string) error
	LogLayanan(ctx context.Context, unit string, baris int) (string, error)
	PortDengar() []int // port TCP yang sedang dipakai program apa pun di STB
	IPRumah() string   // alamat IPv4 STB di jaringan rumah, kosong kalau tidak ada
}

func bulat1(f float64) float64 { return math.Round(f*10) / 10 }

func hitungPakai(total, terpakai uint64) Pakai {
	p := Pakai{Total: total, Terpakai: terpakai}
	if total > 0 {
		p.Persen = bulat1(float64(terpakai) / float64(total) * 100)
	}
	return p
}

// batasTulis menampung keluaran sampai batas tertentu dan membuang sisanya, supaya RAM tidak penuh.
type batasTulis struct {
	bytes.Buffer
	maks int
}

func (b *batasTulis) Write(p []byte) (int, error) {
	if sisa := b.maks - b.Len(); sisa > 0 {
		if len(p) > sisa {
			b.Buffer.Write(p[:sisa])
		} else {
			b.Buffer.Write(p)
		}
	}
	return len(p), nil
}

func potong(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "..."
	}
	return s
}

// perintah menyiapkan program tanpa shell, jadi isian pengguna tidak pernah ditafsirkan sebagai perintah.
func perintah(ctx context.Context, nama string, arg ...string) (*exec.Cmd, *batasTulis) {
	c := exec.CommandContext(ctx, nama, arg...)
	c.Env = append(os.Environ(), "LC_ALL=C.UTF-8", "SYSTEMD_PAGER=", "SYSTEMD_COLORS=0")
	e := &batasTulis{maks: 64 << 10}
	c.Stderr = e
	return c, e
}

func galatPerintah(nama string, err error, e *batasTulis) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, exec.ErrNotFound) {
		return galat(503, "program %s belum terpasang di server ini", nama)
	}
	s := strings.TrimSpace(e.String())
	if s == "" {
		s = err.Error()
	}
	return galat(502, "%s: %s", filepath.Base(nama), potong(s, 600))
}

func jalankan(ctx context.Context, masuk io.Reader, nama string, arg ...string) (string, error) {
	c, e := perintah(ctx, nama, arg...)
	out := &batasTulis{maks: 4 << 20}
	c.Stdin, c.Stdout = masuk, out
	err := c.Run()
	return out.String(), galatPerintah(nama, err, e)
}

type sistemAsli struct {
	akar string // "/" di server; diganti saat uji
	mu   sync.Mutex
	cpu  sampelCPU
	pct  float64
	net  map[string]sampelNet

	prosesor      string // tidak pernah berubah selama STB menyala, jadi /proc/cpuinfo cukup dibaca sekali
	kenalProsesor bool

	proses cuplikProses // lihat statistik.go
}

type sampelCPU struct {
	t           time.Time
	total, diam uint64
}

type sampelNet struct {
	t           time.Time
	turun, naik uint64
	rt, rn      float64
}

func (s *sistemAsli) baca(p string) string {
	b, err := os.ReadFile(filepath.Join(s.akar, p))
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(b), "\x00\n ")
}

func (s *sistemAsli) ambilCPU() sampelCPU {
	x := sampelCPU{t: time.Now()}
	baris, _, _ := strings.Cut(s.baca("proc/stat"), "\n")
	for i, f := range strings.Fields(baris) {
		if i == 0 || i > 8 { // guest sudah terhitung di user
			continue
		}
		n, _ := strconv.ParseUint(f, 10, 64)
		x.total += n
		if i == 4 || i == 5 { // idle dan iowait
			x.diam += n
		}
	}
	return x
}

func (s *sistemAsli) persenCPU() float64 {
	kini := s.ambilCPU()
	if s.cpu.t.IsZero() || kini.t.Sub(s.cpu.t) > 30*time.Second {
		s.cpu = kini
		time.Sleep(250 * time.Millisecond)
		kini = s.ambilCPU()
	} else if kini.t.Sub(s.cpu.t) < 200*time.Millisecond {
		return s.pct
	}
	if d := kini.total - s.cpu.total; d > 0 && kini.total > s.cpu.total {
		s.pct = bulat1(100 * (1 - float64(kini.diam-s.cpu.diam)/float64(d)))
		s.pct = math.Min(100, math.Max(0, s.pct))
	}
	s.cpu = kini
	return s.pct
}

func (s *sistemAsli) memori() (ram, swap Pakai) {
	m := map[string]uint64{}
	for _, l := range strings.Split(s.baca("proc/meminfo"), "\n") {
		if f := strings.Fields(l); len(f) >= 2 {
			n, _ := strconv.ParseUint(f[1], 10, 64)
			m[strings.TrimSuffix(f[0], ":")] = n * 1024
		}
	}
	kurang := func(a, b uint64) uint64 {
		if b > a {
			return 0
		}
		return a - b
	}
	return hitungPakai(m["MemTotal"], kurang(m["MemTotal"], m["MemAvailable"])), hitungPakai(m["SwapTotal"], kurang(m["SwapTotal"], m["SwapFree"]))
}

func (s *sistemAsli) suhu() float64 {
	for _, pola := range []string{"sys/class/thermal/thermal_zone*/temp", "sys/class/hwmon/hwmon*/temp1_input"} {
		l, _ := filepath.Glob(filepath.Join(s.akar, pola))
		sort.Strings(l)
		for _, p := range l {
			b, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			if n, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64); err == nil && n > 0 {
				if n > 1000 {
					n /= 1000
				}
				return bulat1(n)
			}
		}
	}
	return 0
}

var jenisDisk = map[string]bool{"ext4": true, "ext3": true, "ext2": true, "btrfs": true, "xfs": true, "f2fs": true, "vfat": true, "exfat": true, "ntfs3": true, "fuseblk": true}

var ukurDisk = ukuranDisk // diganti saat uji

func (s *sistemAsli) disk() []Disk {
	out, sudah := []Disk{}, map[string]bool{}
	for _, l := range strings.Split(s.baca("proc/mounts"), "\n") {
		f := strings.Fields(l)
		if len(f) < 3 || !strings.HasPrefix(f[0], "/dev/") || !jenisDisk[f[2]] || sudah[f[0]] ||
			strings.HasPrefix(f[0], "/dev/zram") || strings.HasPrefix(f[0], "/dev/loop") || f[1] == "/boot" || strings.HasPrefix(f[1], "/boot/") {
			continue
		}
		tempat := strings.ReplaceAll(f[1], `\040`, " ")
		total, bebas, bolehPakai, err := ukurDisk(tempat)
		if err != nil || total == 0 {
			continue
		}
		sudah[f[0]] = true
		d := Disk{Tempat: tempat, Alat: f[0], Jenis: f[2], Pakai: Pakai{Total: total, Terpakai: total - bebas}}
		if x := d.Terpakai + bolehPakai; x > 0 {
			d.Persen = bulat1(float64(d.Terpakai) / float64(x) * 100)
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Tempat < out[j].Tempat })
	return out
}

var antarmukaDalam = regexp.MustCompile(`^(lo|veth|podman|docker|br-|cni|virbr|tun|sit|dummy|ip6)`)

func (s *sistemAsli) jaringan() []Jaringan {
	out, kini := []Jaringan{}, time.Now()
	if s.net == nil {
		s.net = map[string]sampelNet{}
	}
	for _, l := range strings.Split(s.baca("proc/net/dev"), "\n") {
		nama, isi, ok := strings.Cut(l, ":")
		nama = strings.TrimSpace(nama)
		f := strings.Fields(isi)
		if !ok || len(f) < 16 || antarmukaDalam.MatchString(nama) {
			continue
		}
		t, _ := strconv.ParseUint(f[0], 10, 64)
		n, _ := strconv.ParseUint(f[8], 10, 64)
		lama := s.net[nama]
		x := sampelNet{t: kini, turun: t, naik: n, rt: lama.rt, rn: lama.rn}
		if d := kini.Sub(lama.t).Seconds(); lama.t.IsZero() || d > 60 || t < lama.turun || n < lama.naik {
			x.rt, x.rn = 0, 0
		} else if d >= 0.2 {
			x.rt, x.rn = math.Round(float64(t-lama.turun)/d), math.Round(float64(n-lama.naik)/d)
		} else {
			x.t, x.turun, x.naik = lama.t, lama.turun, lama.naik
		}
		s.net[nama] = x
		j := Jaringan{Nama: nama, Alamat: []string{}, Turun: x.rt, Naik: x.rn}
		if ifc, err := net.InterfaceByName(nama); err == nil {
			al, _ := ifc.Addrs()
			for _, a := range al {
				if ip, ok := a.(*net.IPNet); ok && ip.IP.To4() != nil {
					j.Alamat = append(j.Alamat, ip.IP.String())
				}
			}
		}
		if len(j.Alamat) > 0 || t+n > 0 {
			out = append(out, j)
		}
	}
	return out
}

func (*sistemAsli) IPRumah() string {
	l, _ := net.Interfaces()
	for _, x := range l {
		if x.Flags&net.FlagUp == 0 || antarmukaDalam.MatchString(x.Name) {
			continue
		}
		al, _ := x.Addrs()
		for _, a := range al {
			if ip, ok := a.(*net.IPNet); ok && ip.IP.To4() != nil && ip.IP.IsPrivate() {
				return ip.IP.String()
			}
		}
	}
	return ""
}

func (s *sistemAsli) Ringkasan(ctx context.Context) (*Ringkasan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := &Ringkasan{Waktu: time.Now(), Zona: bacaZona(), Model: s.baca("proc/device-tree/model"), Kernel: s.baca("proc/sys/kernel/osrelease")}
	r.Host, _ = os.Hostname()
	for _, l := range strings.Split(s.baca("etc/os-release"), "\n") {
		if v, ok := cutAwalan(l, "PRETTY_NAME="); ok {
			r.OS = strings.Trim(v, `"`)
		}
	}
	if f := strings.Fields(s.baca("proc/uptime")); len(f) > 0 {
		d, _ := strconv.ParseFloat(f[0], 64)
		r.Nyala = int64(d)
	}
	r.CPU.Inti, r.CPU.Persen, r.CPU.Suhu = runtime.NumCPU(), s.persenCPU(), s.suhu()
	if !s.kenalProsesor {
		s.prosesor, s.kenalProsesor = namaProsesor(s.baca("proc/cpuinfo")), true
	}
	r.CPU.Nama, r.CPU.Arsi = s.prosesor, runtime.GOARCH
	if n, err := strconv.Atoi(s.baca("sys/devices/system/cpu/cpu0/cpufreq/scaling_cur_freq")); err == nil {
		r.CPU.MHz = n / 1000
	}
	for i, f := range strings.Fields(s.baca("proc/loadavg")) {
		if i < 3 {
			r.CPU.Beban[i], _ = strconv.ParseFloat(f, 64)
		}
	}
	r.RAM, r.Swap = s.memori()
	r.Disk, r.Jaringan = s.disk(), s.jaringan()
	return r, nil
}

// intiARM memetakan isian "CPU part" buatan Arm (implementer 0x41) ke nama intinya. Hanya yang umum di STB dan papan kecil.
var intiARM = map[string]string{"0xc07": "Cortex-A7", "0xc09": "Cortex-A9", "0xc0f": "Cortex-A15", "0xd03": "Cortex-A53", "0xd04": "Cortex-A35", "0xd05": "Cortex-A55",
	"0xd07": "Cortex-A57", "0xd08": "Cortex-A72", "0xd09": "Cortex-A73", "0xd0a": "Cortex-A75", "0xd0b": "Cortex-A76", "0xd0d": "Cortex-A77", "0xd41": "Cortex-A78"}

// namaProsesor mencari nama prosesor di isi /proc/cpuinfo. Di papan ARM nomor intinya yang dipakai, karena "model name"
// di sana hanya tulisan umum seperti "ARMv8 Processor rev 4 (v8l)"; kalau intinya campuran (big.LITTLE) semuanya disebut.
// PC, dan papan ARM yang intinya tidak dikenal, memakai "model name".
func namaProsesor(cpuinfo string) string {
	arm, inti, model := false, []string{}, ""
	for _, l := range strings.Split(cpuinfo, "\n") {
		k, v, ok := strings.Cut(l, ":")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch {
		case !ok || v == "":
		case k == "model name" && model == "":
			model = potong(strings.ToValidUTF8(v, "?"), 80)
		case k == "CPU implementer":
			arm = v == "0x41"
		case k == "CPU part":
			if n := intiARM[v]; arm && n != "" && !slices.Contains(inti, n) {
				inti = append(inti, n)
			}
		}
	}
	if len(inti) > 0 {
		return strings.Join(inti, " + ")
	}
	return model
}

func cutAwalan(s, awal string) (string, bool) {
	if strings.HasPrefix(s, awal) {
		return s[len(awal):], true
	}
	return s, false
}

func (s *sistemAsli) Daya(ctx context.Context, aksi string) error {
	if aksi != "reboot" && aksi != "poweroff" {
		return galat(400, "aksi daya tidak dikenal")
	}
	// Ditunda sebentar supaya jawaban sempat sampai ke browser.
	time.AfterFunc(1500*time.Millisecond, func() {
		c, batal := context.WithTimeout(context.Background(), time.Minute)
		defer batal()
		_, _ = jalankan(c, nil, "systemctl", aksi)
	})
	return nil
}

func bacaZona() string {
	t, err := os.Readlink("/etc/localtime")
	if _, z, ada := strings.Cut(t, "zoneinfo/"); err == nil && ada {
		return z
	}
	return time.Now().Format("MST")
}

func (*sistemAsli) Zona() string { return bacaZona() }

func (s *sistemAsli) AturZona(ctx context.Context, zona string) error {
	l, err := time.LoadLocation(zona)
	if err != nil || zona == "Local" {
		return galat(400, "zona waktu %s tidak dikenal", zona)
	}
	if _, err := jalankan(ctx, nil, "timedatectl", "set-timezone", zona); err != nil {
		return err
	}
	time.Local = l // Go hanya membaca zona waktu sekali saat mulai, padahal jam cadangan harian memakainya
	return nil
}

var layananUtama = []struct{ unit, nama string }{
	{"mariadb.service", "Database MariaDB"},
	{"podman.socket", "Podman"},
	{"podman-restart.service", "Nyalakan container saat boot"},
	{"ssh.service", "SSH"},
	{"systemd-networkd.service", "Jaringan"},
	{"systemd-timesyncd.service", "Sinkron jam"},
	{"cron.service", "Jadwal cron"},
	{"azzurapanel.service", "AzzuraPanel"},
}

// Menghentikan ini akan memutus akses ke STB, jadi hanya boleh dimuat ulang.
var janganHenti = map[string]bool{"ssh.service": true, "systemd-networkd.service": true, "azzurapanel.service": true, "podman-restart.service": true}

func (s *sistemAsli) Layanan(ctx context.Context) ([]Layanan, error) {
	unit, nama := []string{}, map[string]string{}
	for _, x := range layananUtama {
		unit, nama[x.unit] = append(unit, x.unit), x.nama
	}
	gagal, err := jalankan(ctx, nil, "systemctl", "list-units", "--state=failed", "--plain", "--no-legend", "--no-pager")
	if err != nil {
		return nil, err
	}
	for _, l := range strings.Split(gagal, "\n") {
		if f := strings.Fields(l); len(f) > 0 && polaUnit.MatchString(f[0]) && nama[f[0]] == "" && !unitPanel.MatchString(f[0]) {
			unit, nama[f[0]] = append(unit, f[0]), f[0]
		}
	}
	out, err := jalankan(ctx, nil, "systemctl", append([]string{"show", "--no-pager", "-p", "Id,Description,LoadState,ActiveState,SubState,UnitFileState,MemoryCurrent"}, unit...)...)
	if err != nil {
		return nil, err
	}
	return uraiLayanan(out, unit, nama), nil
}

func uraiLayanan(out string, unit []string, nama map[string]string) []Layanan {
	hasil := []Layanan{}
	for i, blok := range strings.Split(strings.TrimSpace(out), "\n\n") {
		if i >= len(unit) {
			break
		}
		m := map[string]string{}
		for _, l := range strings.Split(blok, "\n") {
			if k, v, ok := strings.Cut(l, "="); ok {
				m[k] = v
			}
		}
		l := Layanan{Unit: unit[i], Nama: nama[unit[i]], Ket: m["Description"], Rinci: m["SubState"], Otomatis: strings.HasPrefix(m["UnitFileState"], "enabled"), BolehHenti: !janganHenti[unit[i]]}
		if n, err := strconv.ParseUint(m["MemoryCurrent"], 10, 64); err == nil && n < 1<<50 {
			l.Memori = n
		}
		switch {
		case m["LoadState"] == "not-found":
			l.Keadaan = "tidak terpasang"
		case m["ActiveState"] == "failed":
			l.Keadaan = "gagal"
		case m["ActiveState"] == "active" || m["ActiveState"] == "activating" || m["ActiveState"] == "reloading":
			l.Keadaan = "jalan"
		default:
			l.Keadaan = "mati"
		}
		hasil = append(hasil, l)
	}
	return hasil
}

// unitPanel punya halamannya sendiri di menu Aplikasi dan Domain.
var unitPanel = regexp.MustCompile(`^(?:azzura-(?:app|siap|bun|plugin)@|azzuramodul@|azzuraperbarui|azzuraterminal@|azzurapanel-tunnel)`)

func (s *sistemAsli) PortDengar() []int {
	out := []int{}
	for _, f := range []string{"proc/net/tcp", "proc/net/tcp6"} {
		for _, l := range strings.Split(s.baca(f), "\n") {
			k := strings.Fields(l)
			if len(k) < 4 || k[3] != "0A" { // 0A berarti sedang menunggu sambungan
				continue
			}
			if n, err := strconv.ParseUint(k[1][strings.LastIndexByte(k[1], ':')+1:], 16, 16); err == nil {
				out = append(out, int(n))
			}
		}
	}
	return out
}

// unitDikenal menjaga supaya panel tidak dipakai untuk mengatur layanan sembarangan.
func (s *sistemAsli) unitDikenal(ctx context.Context, unit string) error {
	l, err := s.Layanan(ctx)
	if err != nil {
		return err
	}
	for _, x := range l {
		if x.Unit == unit {
			return nil
		}
	}
	return galat(404, "layanan %s tidak ada di daftar panel", unit)
}

func (s *sistemAsli) AksiLayanan(ctx context.Context, unit, aksi string) error {
	if err := s.unitDikenal(ctx, unit); err != nil {
		return err
	}
	kata := map[string]string{"mulai": "start", "henti": "stop", "ulang": "restart"}[aksi]
	if kata == "" {
		return galat(400, "aksi harus mulai, henti, atau ulang")
	}
	if kata == "stop" && janganHenti[unit] {
		return galat(409, "%s tidak boleh dihentikan dari panel karena akan memutus akses ke STB", unit)
	}
	if unit == "azzurapanel.service" {
		time.AfterFunc(time.Second, func() {
			c, batal := context.WithTimeout(context.Background(), time.Minute)
			defer batal()
			_, _ = jalankan(c, nil, "systemctl", "restart", "--no-block", unit)
		})
		return nil
	}
	_, err := jalankan(ctx, nil, "systemctl", kata, unit)
	return err
}

func (s *sistemAsli) LogLayanan(ctx context.Context, unit string, baris int) (string, error) {
	if err := s.unitDikenal(ctx, unit); err != nil {
		return "", err
	}
	return jalankan(ctx, nil, "journalctl", "--no-pager", "-o", "short-iso", "-n", strconv.Itoa(baris), "-u", unit)
}
