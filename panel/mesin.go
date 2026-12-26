package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// KeadaanApp adalah keadaan satu aplikasi menurut systemd.
type KeadaanApp struct {
	Keadaan    string    `json:"keadaan"` // jalan, berhenti, gagal
	KodeKeluar int       `json:"kode_keluar"`
	Kehabisan  bool      `json:"kehabisan_memori"`
	Ulang      int       `json:"dicoba_lagi"` // berapa kali systemd menyalakannya lagi setelah berhenti sendiri
	Mulai      time.Time `json:"mulai"`
	Memori     uint64    `json:"memori"`
	CPU        float64   `json:"cpu_persen"`
	PakaiProgram
}

// Mesin menjalankan aplikasi sebagai layanan systemd.
type Mesin interface {
	Keadaan(ctx context.Context, nama []string) (map[string]KeadaanApp, error)
	Siapkan(ctx context.Context, nama, jenis string) error
	Atur(ctx context.Context, s SpekAplikasi) error
	Aksi(ctx context.Context, nama, aksi string) error
	Perintah(ctx context.Context, nama string, mulai func()) error // mulai: sudah pasti tidak ada perintah lain. errPerintah: sebabnya ada di catatannya
	Lepas(ctx context.Context, nama string) error
	Log(ctx context.Context, nama string, baris int) (string, error)
	UjiBun(ctx context.Context, versi string) error
	UjiNext(ctx context.Context) error
	UjiPHP(ctx context.Context, seri string) error
	Terbuka(port int) bool                   // ada yang menjawab di port itu
	Jawab(ctx context.Context, port int) int // kode jawaban halaman depannya. 0: tidak dijawab
}

type mesinSystemd struct {
	akar  string
	mu    sync.Mutex
	stat  map[string]sampelStat
	gagal map[string]KeadaanApp // kegagalan terakhir yang terlihat
}

func buatMesin() *mesinSystemd {
	return &mesinSystemd{akar: "/", stat: map[string]sampelStat{}, gagal: map[string]KeadaanApp{}}
}

// lamaStabil: aplikasi yang baru dinyalakan lagi oleh systemd dianggap masih gagal sampai bertahan selama ini.
const lamaStabil = 20 * time.Second

func unitApp(nama string) string { return "azzura-app@" + nama + ".service" }

func (m *mesinSystemd) Keadaan(ctx context.Context, nama []string) (map[string]KeadaanApp, error) {
	out := map[string]KeadaanApp{}
	if len(nama) == 0 {
		return out, nil
	}
	arg := []string{"show", "--no-pager", "--timestamp=unix", "-p", "ActiveState,SubState,Result,ExecMainStatus,NRestarts,MemoryCurrent,CPUUsageNSec,ActiveEnterTimestamp,ControlGroup,IPIngressBytes,IPEgressBytes"}
	for _, n := range nama {
		arg = append(arg, unitApp(n))
	}
	s, err := jalankan(ctx, nil, "systemctl", arg...)
	if err != nil {
		return nil, err
	}
	for i, blok := range strings.Split(strings.TrimSpace(s), "\n\n") {
		if i >= len(nama) {
			break
		}
		out[nama[i]] = m.urai(nama[i], blok)
	}
	return out, nil
}

func (m *mesinSystemd) urai(nama, blok string) KeadaanApp {
	v := map[string]string{}
	for _, l := range strings.Split(blok, "\n") {
		if k, x, ok := strings.Cut(l, "="); ok {
			v[k] = x
		}
	}
	k := KeadaanApp{Keadaan: "berhenti"}
	k.Ulang, _ = strconv.Atoi(v["NRestarts"])
	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case v["ActiveState"] == "failed" || v["SubState"] == "auto-restart": // auto-restart berarti sedang menunggu dicoba lagi
		k.Keadaan, k.Kehabisan = "gagal", v["Result"] == "oom-kill"
		k.KodeKeluar, _ = strconv.Atoi(v["ExecMainStatus"])
		m.gagal[nama] = k
		return k
	case v["ActiveState"] == "active" || v["ActiveState"] == "activating":
		k.Keadaan = "jalan"
	default:
		k.Ulang = 0
		return k
	}
	if n, err := strconv.ParseInt(strings.TrimPrefix(v["ActiveEnterTimestamp"], "@"), 10, 64); err == nil {
		k.Mulai = time.Unix(n, 0)
	}
	if g, ada := m.gagal[nama]; ada && k.Ulang > 0 && (v["ActiveState"] == "activating" || time.Since(k.Mulai) < lamaStabil) {
		g.Ulang = k.Ulang
		return g
	}
	if n, err := strconv.ParseUint(v["MemoryCurrent"], 10, 64); err == nil && n < 1<<50 {
		k.Memori = n
	}
	if n, err := strconv.ParseUint(v["CPUUsageNSec"], 10, 64); err == nil && n < 1<<63 {
		k.CPU = hitungCPU(m.stat, nama, n/1000)
	}
	if cg := v["ControlGroup"]; cg != "" {
		var cache uint64
		k.PakaiProgram, cache = ukurRinci(m.akar, cg)
		k.Memori -= min(cache, k.Memori)
	}
	masuk, err := strconv.ParseUint(v["IPIngressBytes"], 10, 64) // "[no data]" kalau aplikasinya dinyalakan sebelum pencatatan ada
	keluar, err2 := strconv.ParseUint(v["IPEgressBytes"], 10, 64)
	if err == nil && err2 == nil && masuk < 1<<63 && keluar < 1<<63 {
		k.JaringanMasuk, k.JaringanKeluar, k.JaringanAda = masuk, keluar, true
	}
	return k
}

// Siapkan memasang paket dan membangun aplikasi di layanan terpisah, dan menunggu sampai selesai.
func (m *mesinSystemd) Siapkan(ctx context.Context, nama, jenis string) error {
	unit := "azzura-siap@" + nama + ".service"
	if jenis == appGo {
		unit = "azzura-go@" + nama + ".service"
	}
	switch sebab := sekaliJalan(ctx, unit); sebab {
	case "":
		return nil
	case "oom-kill":
		return galat(507, "pemasangan dihentikan karena kehabisan RAM. Bangun aplikasinya di PC, lalu unggah hasilnya")
	case "timeout":
		return galat(504, "pemasangan terlalu lama, dihentikan")
	}
	return errPasang
}

// sekaliJalan menyalakan layanan yang berhenti sendiri, lalu menunggu sampai selesai. Hasilnya kosong kalau berhasil, atau kata
// systemd untuk penyebab gagalnya, misalnya oom-kill.
func sekaliJalan(ctx context.Context, unit string) (sebab string) {
	_, err := jalankan(ctx, nil, "systemctl", "start", unit)
	if ctx.Err() != nil {
		c, batal := context.WithTimeout(context.Background(), 30*time.Second)
		defer batal()
		_, _ = jalankan(c, nil, "systemctl", "stop", unit)
		return "timeout"
	}
	if err == nil {
		return ""
	}
	s, _ := jalankan(ctx, nil, "systemctl", "show", "-P", "Result", unit)
	_, _ = jalankan(ctx, nil, "systemctl", "reset-failed", unit)
	return cmp.Or(strings.TrimSpace(s), "gagal")
}

func (m *mesinSystemd) Perintah(ctx context.Context, nama string, mulai func()) error {
	unit := "azzura-perintah@" + nama + ".service"
	// Perintah tetap berjalan kalau panelnya dimulai ulang. Tanpa pemeriksaan ini, yang ditunggu perintah lama itu dan yang baru
	// tidak pernah dijalankan.
	if s, _ := jalankan(ctx, nil, "systemctl", "show", "-P", "ActiveState", unit); strings.TrimSpace(s) == "activating" {
		return galat(409, "perintah sebelumnya masih berjalan, tunggu sampai selesai")
	}
	mulai()
	switch sebab := sekaliJalan(ctx, unit); sebab {
	case "":
		return nil
	case "oom-kill":
		return galat(507, "perintahnya dihentikan karena kehabisan RAM")
	case "timeout":
		return galat(504, "perintahnya terlalu lama, dihentikan")
	}
	return errPerintah
}

// errPasang: penyebabnya sudah ditulis peluncur di catatan pemasangan.
var errPasang = errors.New("pemasangan gagal")

func (m *mesinSystemd) Atur(ctx context.Context, s SpekAplikasi) error {
	batas := "infinity"
	if s.MemoriMB > 0 {
		batas = strconv.Itoa(s.MemoriMB) + "M"
	}
	// Swap di STB adalah RAM yang dimampatkan, jadi ikut dibatasi supaya aplikasi yang bocor tidak memakan semuanya.
	if _, err := jalankan(ctx, nil, "systemctl", "set-property", unitApp(s.Nama), "MemoryMax="+batas, "MemorySwapMax="+batas); err != nil {
		return err
	}
	// Mengubah ini membuat systemd membaca ulang semua layanannya, jadi hanya dilakukan kalau memang berubah.
	c, _ := perintah(ctx, "systemctl", "--quiet", "is-enabled", unitApp(s.Nama))
	if sudah := c.Run() == nil; sudah == s.Otomatis {
		return nil
	}
	_, err := jalankan(ctx, nil, "systemctl", "--quiet", map[bool]string{true: "enable", false: "disable"}[s.Otomatis], unitApp(s.Nama))
	return err
}

func (m *mesinSystemd) Aksi(ctx context.Context, nama, aksi string) error {
	kata := map[string]string{"mulai": "start", "henti": "stop", "ulang": "restart"}[aksi]
	if kata == "" {
		return galat(400, "aksi harus mulai, henti, atau ulang")
	}
	if kata != "stop" { // supaya tidak ditolak karena tadi terlalu sering gagal
		_, _ = jalankan(ctx, nil, "systemctl", "reset-failed", unitApp(nama))
	}
	_, err := jalankan(ctx, nil, "systemctl", kata, unitApp(nama))
	return err
}

func (m *mesinSystemd) Lepas(ctx context.Context, nama string) error {
	u := unitApp(nama)
	if _, err := jalankan(ctx, nil, "systemctl", "--quiet", "disable", "--now", u); err != nil {
		return err
	}
	_, _ = jalankan(ctx, nil, "systemctl", "stop", "azzura-siap@"+nama+".service", "azzura-go@"+nama+".service", "azzura-perintah@"+nama+".service")
	_, _ = jalankan(ctx, nil, "systemctl", "reset-failed", u)
	_, err := jalankan(ctx, nil, "systemctl", "revert", u)
	return err
}

func (m *mesinSystemd) Log(ctx context.Context, nama string, baris int) (string, error) {
	return jalankan(ctx, nil, "journalctl", "--no-pager", "-o", "short-iso", "-n", strconv.Itoa(baris), "-u", unitApp(nama))
}

func (m *mesinSystemd) UjiBun(ctx context.Context, versi string) error {
	takJalan, err := m.uji(ctx, versi, "Bun "+versi)
	if takJalan {
		return galat(409, "Bun %s tidak bisa jalan di prosesor STB ini (Illegal instruction). Pilih versi lain", versi)
	}
	return err
}

func (m *mesinSystemd) UjiNext(ctx context.Context) error {
	takJalan, err := m.uji(ctx, appNext, "Mesin Next.js")
	if takJalan {
		return galat(409, "situs Next.js tidak bisa dijalankan di STB ini, karena prosesornya tidak punya instruksi AES, SHA-2, dan CRC yang dipakai azzuranext")
	}
	return err
}

func (m *mesinSystemd) UjiPHP(ctx context.Context, seri string) error {
	takJalan, err := m.uji(ctx, appPHP+"-"+seri, "PHP "+seri)
	if takJalan {
		return galat(409, "PHP %s tidak bisa jalan di prosesor STB ini (Illegal instruction). Pilih versi lain", seri)
	}
	return err
}

// uji mencoba satu program di kotak pasir aplikasi. takJalan: prosesor ini tidak mengenal perintah yang dipakainya.
func (m *mesinSystemd) uji(ctx context.Context, apa, nama string) (takJalan bool, err error) {
	unit := "azzura-bun@" + apa + ".service"
	c, e := perintah(ctx, "systemctl", "start", unit)
	if err = c.Run(); err == nil {
		return false, nil
	}
	if x := (*exec.ExitError)(nil); !errors.As(err, &x) {
		return false, galatPerintah("systemctl", err, e)
	}
	kode, _ := jalankan(ctx, nil, "systemctl", "show", "-P", "ExecMainStatus", unit)
	log, _ := jalankan(ctx, nil, "journalctl", "--no-pager", "-o", "cat", "-n", "12", "-t", "azzurapanel", "-u", unit)
	_, _ = jalankan(ctx, nil, "systemctl", "reset-failed", unit)
	return strings.TrimSpace(kode) == strconv.Itoa(kodeTakJalan), galat(502, "%s tidak lulus uji di STB ini: %s", nama, potong(strings.TrimSpace(log), 400))
}

func (m *mesinSystemd) Jawab(ctx context.Context, port int) int {
	ctx, batal := context.WithTimeout(ctx, time.Minute)
	defer batal()
	r, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("http://127.0.0.1:%d/", port), nil)
	if err != nil {
		return 0
	}
	// Bot boleh mendapat halaman dari build sebelumnya, sedangkan yang harus dicoba halaman untuk pengunjung.
	r.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux aarch64) AzzuraPanel/"+Versi)
	resp, err := (&http.Transport{DisableKeepAlives: true}).RoundTrip(r) // alihan ke alamat lain tidak diikuti
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 16<<20)) // dibaca sampai habis supaya sempat tersimpan
	return resp.StatusCode
}

func (m *mesinSystemd) Terbuka(port int) bool {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 700*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}
