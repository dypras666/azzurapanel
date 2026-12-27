package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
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

// FolderWadah adalah satu-satunya folder STB yang boleh dipasang ke dalam container.
// Kalau folder lain diizinkan, token "kelola" bisa menguasai seluruh STB lewat container.
const FolderWadah = "/srv"

type Container struct {
	ID         string    `json:"id"`
	Nama       string    `json:"nama"`
	Image      string    `json:"image"`
	Keadaan    string    `json:"keadaan"` // jalan, berhenti, dibuat, jeda, gagal
	KodeKeluar int       `json:"kode_keluar"`
	Port       []string  `json:"port"`
	Dibuat     time.Time `json:"dibuat"`
	Mulai      time.Time `json:"mulai"`
	Memori     uint64    `json:"memori"`
	CPU        float64   `json:"cpu_persen"`
	PakaiProgram
}

// PakaiProgram melengkapi memori dan CPU sebuah container atau aplikasi. Disk dan jaringan dihitung sejak terakhir dinyalakan.
type PakaiProgram struct {
	MemoriMaks     uint64 `json:"memori_maks"` // 0 berarti tanpa batas
	Proses         int    `json:"proses"`      // termasuk utas, sama seperti hitungan kernel
	DiskBaca       uint64 `json:"disk_baca"`
	DiskTulis      uint64 `json:"disk_tulis"`
	JaringanMasuk  uint64 `json:"jaringan_masuk"`
	JaringanKeluar uint64 `json:"jaringan_keluar"`
	DiskAda        bool   `json:"disk_terhitung"`
	JaringanAda    bool   `json:"jaringan_terhitung"`
}

type RinciContainer struct {
	ID         string            `json:"id"`
	Nama       string            `json:"nama"`
	Image      string            `json:"image"`
	Keadaan    string            `json:"keadaan"`
	KodeKeluar int               `json:"kode_keluar"`
	Kehabisan  bool              `json:"kehabisan_memori"`
	Galat      string            `json:"galat,omitempty"`
	Mulai      string            `json:"mulai"`
	Otomatis   bool              `json:"otomatis"`
	MemoriMaks int64             `json:"memori_maks"`
	Perintah   []string          `json:"perintah"`
	Env        map[string]string `json:"env"`
	Volume     []string          `json:"volume"`
	IP         string            `json:"ip"`
}

type Image struct {
	ID      string    `json:"id"`
	Nama    []string  `json:"nama"`
	Ukuran  int64     `json:"ukuran"`
	Dibuat  time.Time `json:"dibuat"`
	Dipakai int       `json:"dipakai"` // jumlah container
}

// SpekContainer adalah isian untuk membuat container baru.
type SpekContainer struct {
	Nama, Image string
	Port        []string // 8080:80 atau 8080:80/udp
	Env         map[string]string
	Volume      []string // data:/var/lib/x atau /srv/x:/data:ro
	Perintah    []string
	MemoriMB    int
	CPU         float64
	Otomatis    bool
	lokasi      string // lokasi penyimpanan luar tempat datanya
	plugin      string // ID plugin pemiliknya, yang boleh memakai folder datanya sendiri
	jaringanSTB bool   // memakai jaringan STB langsung. Hanya untuk plugin yang memintanya di manifes
}

// Wadah mengurus container dan image.
type Wadah interface {
	Daftar(ctx context.Context) ([]Container, error)
	Lihat(ctx context.Context, id string) (*RinciContainer, error)
	Aksi(ctx context.Context, id, aksi string) error
	Hapus(ctx context.Context, id string) error
	Log(ctx context.Context, id string, baris int) (string, error)
	Jalankan(ctx context.Context, id, pengguna string, perintah, env []string) (string, error) // di dalam container yang sedang jalan
	Buat(ctx context.Context, s SpekContainer, lapor func(string)) (*Container, error)
	Image(ctx context.Context) ([]Image, error)
	TarikImage(ctx context.Context, ref string, lapor func(string)) error
	HapusImage(ctx context.Context, ref string) error
	BersihkanImage(ctx context.Context) (jumlah int, ukuran int64, err error)
}

type podman struct {
	klien *http.Client
	akar  string
	mu    sync.Mutex
	stat  map[string]sampelStat
}

type sampelStat struct {
	t    time.Time
	usec uint64
	pct  float64
}

const soketPodman = "/run/podman/podman.sock"

func buatPodman(soket string) *podman {
	return &podman{akar: "/", stat: map[string]sampelStat{}, klien: &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", soket)
		},
		DisableKeepAlives:  true, // supaya layanan Podman tidur lagi begitu selesai dipakai
		DisableCompression: true,
	}}}
}

func (p *podman) minta(ctx context.Context, metode, jalur string, q url.Values, isi any) (*http.Response, error) {
	u := url.URL{Scheme: "http", Host: "podman", Path: "/v5.0.0/libpod" + jalur, RawQuery: q.Encode()}
	var b io.Reader
	if isi != nil {
		j, err := json.Marshal(isi)
		if err != nil {
			return nil, err
		}
		b = bytes.NewReader(j)
	}
	r, err := http.NewRequestWithContext(ctx, metode, u.String(), b)
	if err != nil {
		return nil, err
	}
	if isi != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	resp, err := p.klien.Do(r)
	if err != nil {
		var op *net.OpError
		if errors.As(err, &op) && op.Op == "dial" {
			return nil, galat(503, "Podman belum siap di server ini. Cek layanan podman.socket")
		}
		if ctx.Err() != nil {
			return nil, galat(504, "Podman terlalu lama menjawab")
		}
		return nil, err
	}
	if resp.StatusCode < 400 {
		return resp, nil
	}
	defer resp.Body.Close()
	var g struct{ Cause, Message string }
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	_ = json.Unmarshal(raw, &g)
	pesan := g.Message
	if pesan == "" {
		pesan = strings.TrimSpace(string(raw))
	}
	status := resp.StatusCode
	if status >= 500 {
		status = 502
	}
	return nil, galat(status, "Podman: %s", potong(pesan, 500))
}

func (p *podman) json(ctx context.Context, metode, jalur string, q url.Values, isi, hasil any) error {
	r, err := p.minta(ctx, metode, jalur, q, isi)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if hasil == nil || r.StatusCode == http.StatusNoContent || r.StatusCode == http.StatusNotModified {
		_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 1<<20))
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<20)).Decode(hasil); err != nil {
		return fmt.Errorf("jawaban Podman tidak terbaca: %w", err)
	}
	return nil
}

func keadaanContainer(s string, kode int) string {
	switch s {
	case "running":
		return "jalan"
	case "paused":
		return "jeda"
	case "created", "configured", "initialized":
		return "dibuat"
	}
	if kode != 0 && kode != 137 && kode != 143 { // 137 dan 143 berarti dihentikan
		return "gagal"
	}
	return "berhenti"
}

func pendek(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

// Daftar memberi container milik pengguna. Server MariaDB tambahan punya halaman sendiri, jadi tidak ikut di sini.
func (p *podman) Daftar(ctx context.Context) ([]Container, error) {
	l, err := p.semua(ctx)
	return slices.DeleteFunc(l, func(c Container) bool { return strings.HasPrefix(c.Nama, awalanMaria) }), err
}

func (p *podman) semua(ctx context.Context) ([]Container, error) {
	var l []struct {
		ID        string `json:"Id"`
		Names     []string
		Image     string
		State     string
		ExitCode  int
		Created   time.Time
		StartedAt int64
		IsInfra   bool
		Pid       int
		Networks  []string
		Ports     []struct {
			HostIP        string `json:"host_ip"`
			ContainerPort int    `json:"container_port"`
			HostPort      int    `json:"host_port"`
			Protocol      string `json:"protocol"`
			Range         int    `json:"range"` // port berurutan digabung Podman menjadi satu
		}
	}
	if err := p.json(ctx, "GET", "/containers/json", url.Values{"all": {"true"}}, nil, &l); err != nil {
		return nil, err
	}
	out := []Container{}
	for _, x := range l {
		if x.IsInfra {
			continue
		}
		c := Container{ID: pendek(x.ID), Image: x.Image, KodeKeluar: x.ExitCode, Keadaan: keadaanContainer(x.State, x.ExitCode), Dibuat: x.Created, Port: []string{}}
		if len(x.Names) > 0 {
			c.Nama = x.Names[0]
		}
		if x.StartedAt > 0 {
			c.Mulai = time.Unix(x.StartedAt, 0)
		}
		for _, q := range x.Ports {
			for i := 0; i == 0 || i < q.Range && i < 50; i++ {
				c.Port = append(c.Port, fmt.Sprintf("%d:%d/%s", q.HostPort+i, q.ContainerPort+i, q.Protocol))
			}
		}
		if c.Keadaan == "jalan" {
			cg := "machine.slice/libpod-" + x.ID + ".scope"
			var cache uint64
			c.Memori, c.CPU, _ = p.ukur(cg)
			c.PakaiProgram, cache = ukurRinci(p.akar, cg)
			c.Memori -= min(cache, c.Memori)
			if x.Pid > 0 && len(x.Networks) > 0 { // tanpa jaringan sendiri, yang terbaca justru lalu lintas seluruh STB
				c.JaringanMasuk, c.JaringanKeluar, c.JaringanAda = p.ukurJaringan(x.Pid)
			}
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Nama < out[j].Nama })
	return out, nil
}

// ukur membaca pemakaian langsung dari cgroup, jauh lebih ringan daripada meminta statistik ke Podman.
func (p *podman) ukur(cgroup string) (mem uint64, cpu float64, ada bool) {
	d := filepath.Join(p.akar, "sys/fs/cgroup", cgroup)
	b, err := os.ReadFile(filepath.Join(d, "memory.current"))
	if err != nil {
		return 0, 0, false
	}
	mem, _ = strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
	b, _ = os.ReadFile(filepath.Join(d, "cpu.stat"))
	var usec uint64
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := cutAwalan(l, "usage_usec "); ok {
			usec, _ = strconv.ParseUint(strings.TrimSpace(v), 10, 64)
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return mem, hitungCPU(p.stat, cgroup, usec), true
}

// ukurRinci membaca batas memori, jumlah proses, dan pemakaian disk dari cgroup. Nilai cache adalah salinan berkas di RAM
// yang langsung dilepas kernel saat dibutuhkan, jadi tidak dihitung sebagai pemakaian.
func ukurRinci(akar, cgroup string) (x PakaiProgram, cache uint64) {
	baca := func(nama string) string {
		b, err := os.ReadFile(filepath.Join(akar, "sys/fs/cgroup", cgroup, nama))
		x.DiskAda = err == nil // yang terakhir dibaca adalah io.stat
		return strings.TrimSpace(string(b))
	}
	x.MemoriMaks, _ = strconv.ParseUint(baca("memory.max"), 10, 64) // isinya "max" kalau tanpa batas
	x.Proses, _ = strconv.Atoi(baca("pids.current"))
	for l := range strings.Lines(baca("memory.stat")) {
		if v, ok := strings.CutPrefix(l, "inactive_file "); ok {
			cache, _ = strconv.ParseUint(strings.TrimSpace(v), 10, 64)
			break
		}
	}
	for l := range strings.Lines(baca("io.stat")) {
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		// zram dan perangkat maya lain dilewati: isinya RAM, atau sudah terhitung di disk di bawahnya.
		if t, err := os.Readlink(filepath.Join(akar, "sys/dev/block", f[0])); err == nil && strings.Contains(filepath.ToSlash(t), "/virtual/") {
			continue
		}
		for _, k := range f[1:] {
			if v, ok := strings.CutPrefix(k, "rbytes="); ok {
				n, _ := strconv.ParseUint(v, 10, 64)
				x.DiskBaca += n
			} else if v, ok := strings.CutPrefix(k, "wbytes="); ok {
				n, _ := strconv.ParseUint(v, 10, 64)
				x.DiskTulis += n
			}
		}
	}
	return x, cache
}

// ukurJaringan menjumlahkan lalu lintas container dari sudut pandang proses utamanya.
func (p *podman) ukurJaringan(pid int) (masuk, keluar uint64, ada bool) {
	b, err := os.ReadFile(filepath.Join(p.akar, "proc", strconv.Itoa(pid), "net/dev"))
	for l := range strings.Lines(string(b)) {
		nama, isi, titik := strings.Cut(l, ":")
		f := strings.Fields(isi)
		if !titik || len(f) < 9 || strings.TrimSpace(nama) == "lo" {
			continue
		}
		m, _ := strconv.ParseUint(f[0], 10, 64)
		k, _ := strconv.ParseUint(f[8], 10, 64)
		masuk, keluar = masuk+m, keluar+k
	}
	return masuk, keluar, err == nil
}

// hitungCPU membandingkan waktu CPU dengan pengukuran sebelumnya, dalam persen dari seluruh inti.
func hitungCPU(stat map[string]sampelStat, id string, usec uint64) float64 {
	kini, lama := time.Now(), stat[id]
	x := sampelStat{t: kini, usec: usec}
	if d := kini.Sub(lama.t); !lama.t.IsZero() && usec >= lama.usec {
		if d < 500*time.Millisecond {
			return lama.pct
		}
		x.pct = bulat1(float64(usec-lama.usec) / float64(d.Microseconds()) * 100 / float64(runtime.NumCPU()))
	}
	for k, v := range stat {
		if kini.Sub(v.t) > 10*time.Minute {
			delete(stat, k)
		}
	}
	stat[id] = x
	return x.pct
}

var kunciRahasia = regexp.MustCompile(`(?i)(pass|pwd|secret|token|key|kunci|sandi|credential|auth)`)

var sandiAlamat = regexp.MustCompile(`(://[^/@\s:]*:)[^/@\s]+@`)

const tersamar = "(disembunyikan)"

// samarkan menyembunyikan nilai yang tampak seperti sandi, termasuk sandi di dalam alamat seperti mysql://nama:sandi@host.
func samarkan(kunci, nilai string) string {
	if nilai != "" && kunciRahasia.MatchString(kunci) {
		return tersamar
	}
	return sandiAlamat.ReplaceAllString(nilai, "${1}"+tersamar+"@")
}

func (p *podman) Lihat(ctx context.Context, id string) (*RinciContainer, error) {
	var x struct {
		ID        string `json:"Id"`
		Name      string
		ImageName string
		State     struct {
			Status, StartedAt, Error string
			ExitCode                 int
			OOMKilled                bool
		}
		Config struct {
			Env []string
			Cmd []string
		}
		HostConfig struct {
			Memory        int64
			RestartPolicy struct{ Name string }
		}
		Mounts []struct {
			Type, Name, Source, Destination string
			RW                              bool
		}
		NetworkSettings struct {
			IPAddress string
			Networks  map[string]struct{ IPAddress string }
		}
	}
	if err := p.json(ctx, "GET", "/containers/"+id+"/json", nil, nil, &x); err != nil {
		return nil, err
	}
	r := &RinciContainer{ID: pendek(x.ID), Nama: strings.TrimPrefix(x.Name, "/"), Image: x.ImageName, KodeKeluar: x.State.ExitCode, Keadaan: keadaanContainer(x.State.Status, x.State.ExitCode),
		Kehabisan: x.State.OOMKilled, Galat: x.State.Error, Mulai: x.State.StartedAt, Otomatis: x.HostConfig.RestartPolicy.Name == "always", MemoriMaks: x.HostConfig.Memory,
		Perintah: x.Config.Cmd, Env: map[string]string{}, Volume: []string{}, IP: x.NetworkSettings.IPAddress}
	for _, e := range x.Config.Env {
		k, v, _ := strings.Cut(e, "=")
		r.Env[k] = samarkan(k, v)
	}
	for _, m := range x.Mounts {
		s := m.Source
		if m.Type == "volume" {
			s = m.Name
		}
		if s += ":" + m.Destination; !m.RW {
			s += ":ro"
		}
		r.Volume = append(r.Volume, s)
	}
	for _, n := range x.NetworkSettings.Networks {
		if r.IP == "" {
			r.IP = n.IPAddress
		}
	}
	return r, nil
}

func (p *podman) Aksi(ctx context.Context, id, aksi string) error {
	switch aksi {
	case "mulai":
		return p.json(ctx, "POST", "/containers/"+id+"/start", nil, nil, nil)
	case "henti":
		return p.json(ctx, "POST", "/containers/"+id+"/stop", url.Values{"timeout": {"10"}}, nil, nil)
	case "ulang":
		return p.json(ctx, "POST", "/containers/"+id+"/restart", url.Values{"t": {"10"}}, nil, nil)
	}
	return galat(400, "aksi harus mulai, henti, atau ulang")
}

func (p *podman) Hapus(ctx context.Context, id string) error {
	// Volume sengaja tidak ikut dihapus, supaya data aplikasi tetap ada.
	return p.json(ctx, "DELETE", "/containers/"+id, url.Values{"force": {"true"}, "v": {"false"}}, nil, nil)
}

func (p *podman) Log(ctx context.Context, id string, baris int) (string, error) {
	r, err := p.minta(ctx, "GET", "/containers/"+id+"/logs", url.Values{"stdout": {"true"}, "stderr": {"true"}, "tail": {strconv.Itoa(baris)}, "timestamps": {"true"}}, nil)
	if err != nil {
		return "", err
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		return "", err
	}
	return uraiLog(b), nil
}

// Jalankan menjalankan satu perintah di dalam container sampai selesai dan memberi keluarannya.
func (p *podman) Jalankan(ctx context.Context, id, pengguna string, perintah, env []string) (string, error) {
	var x struct{ ID string }
	if err := p.json(ctx, "POST", "/containers/"+id+"/exec", nil, map[string]any{"AttachStdout": true, "AttachStderr": true, "Cmd": perintah, "Env": env, "User": pengguna}, &x); err != nil {
		return "", err
	}
	r, err := p.minta(ctx, "POST", "/exec/"+x.ID+"/start", nil, map[string]any{"Detach": false, "Tty": false})
	if err != nil {
		return "", err
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	r.Body.Close()
	if err != nil {
		return "", err
	}
	var h struct{ ExitCode int }
	if err := p.json(ctx, "GET", "/exec/"+x.ID+"/json", nil, nil, &h); err != nil {
		return "", err
	}
	s := ""
	if len(b) > 0 {
		s = uraiLog(b)
	}
	if h.ExitCode != 0 {
		return s, galat(502, "perintah di dalam container gagal: %s", potong(strings.TrimSpace(s), 300))
	}
	return s, nil
}

// labelWadah menandai container buatan panel. Yang datanya di lokasi luar dicari pembantu root lewat label ini.
func labelWadah(jenis, lokasi string) map[string]string {
	l := map[string]string{"azzurapanel": jenis}
	if lokasi != "" {
		l[labelLokasi] = lokasi
	}
	return l
}

// uraiLog melepas kepala 8 byte di tiap potongan log Podman (jenis aliran dan panjangnya).
func uraiLog(b []byte) string {
	var out strings.Builder
	sisa := b
	for len(sisa) >= 8 && sisa[0] <= 2 && sisa[1] == 0 && sisa[2] == 0 && sisa[3] == 0 {
		n := int(binary.BigEndian.Uint32(sisa[4:8]))
		if n > len(sisa)-8 {
			n = len(sisa) - 8
		}
		out.Write(sisa[8 : 8+n])
		sisa = sisa[8+n:]
	}
	if out.Len() == 0 {
		return strings.ToValidUTF8(string(b), "\uFFFD")
	}
	return strings.ToValidUTF8(out.String(), "\uFFFD")
}

// imageLengkap mengubah nama pendek seperti "nginx" menjadi alamat lengkapnya.
func imageLengkap(ref string) string {
	awal, _, adaGaring := strings.Cut(ref, "/")
	if !adaGaring {
		ref = "docker.io/library/" + ref
	} else if !strings.ContainsAny(awal, ".:") && awal != "localhost" {
		ref = "docker.io/" + ref
	}
	if !strings.Contains(ref, "@") && !strings.Contains(path.Base(ref), ":") {
		ref += ":latest"
	}
	return ref
}

func (p *podman) TarikImage(ctx context.Context, ref string, lapor func(string)) error {
	ref = imageLengkap(ref)
	lapor("Mengunduh " + ref)
	r, err := p.minta(ctx, "POST", "/images/pull", url.Values{"reference": {ref}, "policy": {"newer"}}, nil)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	s := bufio.NewScanner(r.Body)
	s.Buffer(make([]byte, 64<<10), 4<<20)
	beres := false
	for s.Scan() {
		var x struct{ Stream, Error, ID string }
		if json.Unmarshal(s.Bytes(), &x) != nil {
			continue
		}
		if x.Error != "" {
			return galat(502, "gagal mengunduh %s: %s", ref, potong(x.Error, 400))
		}
		if t := strings.TrimSpace(x.Stream); t != "" {
			lapor(potong(t, 200))
		}
		beres = beres || x.ID != ""
	}
	if err := s.Err(); err != nil {
		return err
	}
	if !beres {
		return galat(502, "unduhan %s terputus sebelum selesai", ref)
	}
	return nil
}

var (
	polaPort   = regexp.MustCompile(`^(\d{1,5}):(\d{1,5})(?:/(tcp|udp))?$`)
	polaVolume = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9_.-]{0,63}|/srv/[A-Za-z0-9_./-]{1,200}):(/[A-Za-z0-9_./-]{1,200})(:ro)?$`)
)

// portPanel sudah dipakai STB sendiri, jadi tidak boleh diambil container.
var portPanel = map[int]string{22: "SSH", 3306: "MariaDB", 8088: "AzzuraPanel", 8443: "AzzuraPanel", PortWAF: "WAF AzzuraPanel"}

func uraiPort(l []string) ([]map[string]any, error) {
	out := []map[string]any{}
	for _, s := range l {
		m := polaPort.FindStringSubmatch(s)
		if m == nil {
			return nil, galat(400, "port %q tidak sah, contoh yang benar 8080:80", s)
		}
		h, _ := strconv.Atoi(m[1])
		c, _ := strconv.Atoi(m[2])
		if h < 1 || h > 65535 || c < 1 || c > 65535 {
			return nil, galat(400, "port %q di luar batas 1 sampai 65535", s)
		}
		if siapa := portPanel[h]; siapa != "" {
			return nil, galat(409, "port %d sudah dipakai %s, pilih port lain", h, siapa)
		}
		proto := m[3]
		if proto == "" {
			proto = "tcp"
		}
		out = append(out, map[string]any{"host_port": h, "container_port": c, "protocol": proto})
	}
	return out, nil
}

// siapkanVolume memisahkan volume bernama dan folder di /srv. Tautan yang keluar dari /srv ditolak.
func (p *podman) siapkanVolume(l []string, plugin string) (vol, ikat []map[string]any, err error) {
	vol, ikat = []map[string]any{}, []map[string]any{}
	for _, s := range l {
		m := polaVolume.FindStringSubmatch(s)
		if m == nil {
			return nil, nil, galat(400, "volume %q tidak sah. Pakai nama:/tujuan atau %s/folder:/tujuan", s, FolderWadah)
		}
		asal, tujuan, ro := m[1], path.Clean(m[2]), m[3] != ""
		if !strings.HasPrefix(asal, "/") {
			opsi := []string{}
			if ro {
				opsi = append(opsi, "ro")
			}
			vol = append(vol, map[string]any{"Name": asal, "Dest": tujuan, "Options": opsi})
			continue
		}
		if asal = path.Clean(asal); !strings.HasPrefix(asal, FolderWadah+"/") {
			return nil, nil, galat(403, "folder %q ditolak: hanya folder di dalam %s yang boleh dipasang", asal, FolderWadah)
		}
		luar := strings.HasPrefix(asal, FolderLokasi+"/")
		for _, milik := range []string{FolderAplikasi, folderMaria, FolderPlugin, FolderLokasi} {
			if r := strings.Split(strings.TrimPrefix(asal, FolderLokasi+"/"), "/"); milik == FolderLokasi && luar && plugin != "" && len(r) > 3 && r[1] == isiPlugin && r[2] == plugin {
				continue
			}
			if milik == FolderPlugin && plugin != "" && strings.HasPrefix(asal, FolderPlugin+"/"+plugin+"/") {
				continue
			}
			if asal == milik || strings.HasPrefix(asal, milik+"/") {
				return nil, nil, galat(403, "folder %q ditolak karena dipakai panel. Pakai folder lain di dalam %s", asal, FolderWadah)
			}
		}
		asli := filepath.Join(p.akar, asal)
		if _, err := os.Stat(asli); luar && err != nil { // tidak dibuatkan: disknya mungkin sedang tidak terpasang
			return nil, nil, galat(409, "folder %s tidak ada", asal)
		}
		if err := os.MkdirAll(asli, 0o755); err != nil {
			return nil, nil, galat(500, "gagal membuat folder %s: %v", asal, err)
		}
		nyata, err := filepath.EvalSymlinks(asli)
		dasar, err2 := filepath.EvalSymlinks(filepath.Join(p.akar, FolderWadah))
		if err != nil || err2 != nil || !strings.HasPrefix(nyata, dasar+string(filepath.Separator)) {
			return nil, nil, galat(403, "folder %q ditolak karena mengarah ke luar %s", asal, FolderWadah)
		}
		if nyata != filepath.Join(dasar, strings.TrimPrefix(asal, FolderWadah)) {
			return nil, nil, galat(403, "folder %q ditolak karena berisi tautan ke folder lain", asal)
		}
		opsi := []string{"rbind"}
		if ro {
			opsi = append(opsi, "ro")
		}
		ikat = append(ikat, map[string]any{"type": "bind", "source": asal, "destination": tujuan, "options": opsi})
	}
	return vol, ikat, nil
}

func (p *podman) Buat(ctx context.Context, s SpekContainer, lapor func(string)) (*Container, error) {
	port, err := uraiPort(s.Port)
	if err != nil {
		return nil, err
	}
	vol, ikat, err := p.siapkanVolume(s.Volume, s.plugin)
	if err != nil {
		return nil, err
	}
	ref := imageLengkap(s.Image)
	if err := p.json(ctx, "GET", "/images/"+ref+"/exists", nil, nil, nil); err != nil {
		if g := (*Galat)(nil); !errors.As(err, &g) || g.Status != 404 {
			return nil, err
		}
		if err := p.TarikImage(ctx, ref, lapor); err != nil {
			return nil, err
		}
	}
	isi := map[string]any{"name": s.Nama, "image": ref, "env": s.Env, "portmappings": port, "volumes": vol, "mounts": ikat, "labels": labelWadah("1", s.lokasi)}
	if s.jaringanSTB { // programnya membuka port di STB sendiri, jadi tidak ada yang dipetakan
		delete(isi, "portmappings")
		isi["netns"] = map[string]any{"nsmode": "host"}
	}
	if s.Otomatis {
		isi["restart_policy"] = "always"
	}
	if len(s.Perintah) > 0 {
		isi["command"] = s.Perintah
	}
	batas := map[string]any{}
	if s.MemoriMB > 0 {
		batas["memory"] = map[string]any{"limit": int64(s.MemoriMB) << 20}
	}
	if s.CPU > 0 {
		batas["cpu"] = map[string]any{"quota": int64(s.CPU * 100000), "period": 100000}
	}
	if len(batas) > 0 {
		isi["resource_limits"] = batas
	}
	lapor("Membuat container " + s.Nama)
	var baru struct{ ID string }
	if err := p.json(ctx, "POST", "/containers/create", nil, isi, &baru); err != nil {
		return nil, err
	}
	lapor("Menyalakan container")
	if err := p.json(ctx, "POST", "/containers/"+baru.ID+"/start", nil, nil, nil); err != nil {
		// Container yang baru dibuat ini belum berisi apa-apa, jadi aman dibuang supaya namanya bisa dipakai lagi.
		c, batal := context.WithTimeout(context.Background(), 30*time.Second)
		defer batal()
		_ = p.Hapus(c, baru.ID)
		return nil, err
	}
	l, err := p.Daftar(ctx)
	if err != nil {
		return nil, err
	}
	for i := range l {
		if l[i].ID == pendek(baru.ID) {
			return &l[i], nil
		}
	}
	return nil, galat(502, "container %s dibuat tetapi tidak muncul di daftar", s.Nama)
}

func (p *podman) Image(ctx context.Context) ([]Image, error) {
	var l []struct {
		ID          string `json:"Id"`
		RepoTags    []string
		RepoDigests []string
		Size        int64
		Created     int64
		Containers  int
	}
	if err := p.json(ctx, "GET", "/images/json", nil, nil, &l); err != nil {
		return nil, err
	}
	out := []Image{}
	for _, x := range l {
		n := x.RepoTags
		if len(n) == 0 { // image yang diambil dengan sidik (nama@sha256:...) disimpan Podman tanpa tag
			n = append([]string{}, x.RepoDigests[:min(1, len(x.RepoDigests))]...)
		}
		out = append(out, Image{ID: pendek(strings.TrimPrefix(x.ID, "sha256:")), Nama: n, Ukuran: x.Size, Dibuat: time.Unix(x.Created, 0), Dipakai: x.Containers})
	}
	sort.Slice(out, func(i, j int) bool { return strings.Join(out[i].Nama, " ") < strings.Join(out[j].Nama, " ") })
	return out, nil
}

func (p *podman) HapusImage(ctx context.Context, ref string) error {
	return p.json(ctx, "DELETE", "/images/"+ref, url.Values{"force": {"false"}}, nil, nil)
}

func (p *podman) BersihkanImage(ctx context.Context) (int, int64, error) {
	var l []struct {
		ID   string `json:"Id"`
		Err  any
		Size int64
	}
	if err := p.json(ctx, "POST", "/images/prune", url.Values{"all": {"true"}}, nil, &l); err != nil {
		return 0, 0, err
	}
	n, total := 0, int64(0)
	for _, x := range l {
		if x.Err == nil {
			n++
			total += x.Size
		}
	}
	return n, total, nil
}
