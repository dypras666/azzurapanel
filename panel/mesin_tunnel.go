package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	FolderCloudflared = "/opt/azzurapanel/cloudflared"
	SoketTunnel       = "/run/azzurapanel/tunnel.sock" // jalan masuk ke panel yang hanya bisa dipakai cloudflared
	unitTunnel        = "azzurapanel-tunnel.service"
	unitCepat         = "azzurapanel-tunnel-cepat.service"
	portMetrik        = 20241 // hanya dibuka di dalam STB
	portMetrikCepat   = 20242
)

// KeadaanTunnel adalah keadaan cloudflared sekarang.
type KeadaanTunnel struct {
	Keadaan   string     `json:"keadaan"`   // jalan, menyambung, berhenti, gagal
	Sambungan int        `json:"sambungan"` // jalur ke Cloudflare yang tersambung
	Host      string     `json:"host,omitempty"`
	Mulai     *time.Time `json:"mulai,omitempty"`
	Memori    uint64     `json:"memori"`
	CPU       float64    `json:"cpu_persen"`
}

// SertifikatHost adalah sertifikat yang dilihat pengunjung sebuah alamat.
type SertifikatHost struct {
	Penerbit string    `json:"penerbit"`
	Habis    time.Time `json:"habis"`
}

// MesinTunnel menjalankan cloudflared. Tunnel cepat memakai layanan terpisah, supaya tidak mengganggu alamat yang tetap.
type MesinTunnel interface {
	Versi() string // kosong kalau cloudflared belum terpasang
	Pasang(ctx context.Context, terbaru bool, lapor func(string)) error
	Nyalakan(ctx context.Context, cepat bool, isi string) error // isi: token tunnel, atau tujuan tunnel cepat. Kosong: pakai yang lama
	Hentikan(ctx context.Context, cepat bool) error
	Keadaan(ctx context.Context, cepat bool) KeadaanTunnel
	Log(ctx context.Context, cepat bool, baris int) (string, error)
	Cek(ctx context.Context, host string) (*SertifikatHost, error) // membuka https://host/ seperti pengunjung biasa
}

type mesinCloudflared struct {
	folder, data string // tempat programnya, dan tempat token
	pasang, mu   sync.Mutex
	stat         map[string]sampelStat
}

func buatCloudflared(folder, data string) *mesinCloudflared {
	return &mesinCloudflared{folder: folder, data: filepath.Join(data, "tunnel"), stat: map[string]sampelStat{}}
}

type rilisProgram struct {
	versi, alamat, cap string
	ukuran             int64
}

// cloudflaredTeruji dipasang pertama kali: versi yang sudah dicoba di STB, dengan sidik jari dari halaman rilisnya.
var cloudflaredTeruji = map[string]rilisProgram{
	"arm64": {"2026.12.2", "https://github.com/cloudflare/cloudflared/releases/download/2026.12.2/cloudflared-linux-arm64", "4dcab96c353485a9b7f3919c2762f2875560553469460c821a696b6f16e2d947", 38129246},
}

var alamatRilisCF = "https://api.github.com/repos/cloudflare/cloudflared/releases/latest" // diganti saat uji
var polaVersiCF = regexp.MustCompile(`^\d{4}\.\d{1,2}\.\d{1,3}$`)

func rilisCloudflared(ctx context.Context) (rilisProgram, error) {
	resp, err := ambilHTTP(ctx, alamatRilisCF, "application/vnd.github+json")
	if err != nil {
		return rilisProgram{}, err
	}
	defer resp.Body.Close()
	var x struct {
		Tag    string `json:"tag_name"`
		Assets []struct {
			Name, Digest string
			Size         int64
			Alamat       string `json:"browser_download_url"`
		}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&x); err != nil || !polaVersiCF.MatchString(x.Tag) {
		return rilisProgram{}, galat(502, "daftar rilis cloudflared tidak terbaca")
	}
	for _, a := range x.Assets {
		if cap, ok := strings.CutPrefix(a.Digest, "sha256:"); ok && a.Name == "cloudflared-linux-"+runtime.GOARCH {
			return rilisProgram{x.Tag, a.Alamat, cap, a.Size}, nil
		}
	}
	return rilisProgram{}, galat(502, "rilis cloudflared %s tidak punya berkas untuk prosesor %s", x.Tag, runtime.GOARCH)
}

func (m *mesinCloudflared) Versi() string {
	b, _ := os.ReadFile(filepath.Join(m.folder, "versi"))
	return strings.TrimSpace(string(b))
}

func (m *mesinCloudflared) Pasang(ctx context.Context, terbaru bool, lapor func(string)) error {
	m.pasang.Lock()
	defer m.pasang.Unlock()
	kini := m.Versi()
	if kini != "" && !terbaru {
		return nil
	}
	r, ada := cloudflaredTeruji[runtime.GOARCH]
	if terbaru || !ada {
		var err error
		if r, err = rilisCloudflared(ctx); err != nil {
			return err
		}
	}
	if kini != "" && bandingVersi(r.versi, kini) <= 0 {
		return nil
	}
	f, err := unduhProgram(ctx, m.folder, "cloudflared", "", r, lapor)
	if err != nil {
		return err
	}
	defer os.Remove(f)
	if s, err := jalankan(ctx, nil, f, "--version"); err != nil || !strings.Contains(s, r.versi) {
		return galat(502, "cloudflared %s tidak bisa jalan di STB ini: %s", r.versi, potong(fmt.Sprint(s, err), 300))
	}
	if err := os.Rename(f, filepath.Join(m.folder, "cloudflared")); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(m.folder, "versi"), []byte(r.versi+"\n"), 0o644)
}

// unduhProgram mengunduh satu program ke berkas sementara di folder, siap dicoba lalu dipindahkan ke tempatnya. Yang sidik
// jarinya tidak cocok dibuang. dalam adalah letak programnya di dalam .tar.gz; kosong berarti unduhannya langsung programnya.
func unduhProgram(ctx context.Context, folder, nama, dalam string, r rilisProgram, lapor func(string)) (berkas string, err error) {
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", err
	}
	if _, _, sisa, err := ukurDisk(folder); err == nil && sisa < 200<<20 {
		return "", galat(507, "penyimpanan STB tinggal %d MB, tidak cukup untuk memasang %s", sisa>>20, nama)
	}
	sisa, _ := filepath.Glob(filepath.Join(folder, ".unduh-*")) // unduhan yang terputus saat STB mati
	for _, x := range sisa {
		_ = os.Remove(x)
	}
	f, err := os.CreateTemp(folder, ".unduh-")
	if err != nil {
		return "", err
	}
	defer func() {
		f.Close()
		if err != nil {
			_ = os.Remove(f.Name())
		}
	}()
	lapor(fmt.Sprintf("Mengunduh %s %s, %d MB", nama, r.versi, r.ukuran>>20))
	resp, err := ambilHTTP(ctx, r.alamat, "")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	h := sha256.New()
	isi := io.TeeReader(&penghitung{r: io.LimitReader(resp.Body, 200<<20), total: r.ukuran, lapor: func(n int64) { lapor(fmt.Sprintf("Mengunduh %s %s, %d%%", nama, r.versi, n)) }}, h)
	program := isi
	if dalam != "" {
		program, err = cariDiTar(isi, dalam)
	}
	if err == nil {
		_, err = io.Copy(f, program)
	}
	if err == nil {
		_, err = io.Copy(io.Discard, isi) // sisa berkas tetap dibaca supaya sidik jarinya lengkap
	}
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", galat(502, "unduhan %s terputus: %v", nama, err)
	}
	if hex.EncodeToString(h.Sum(nil)) != r.cap {
		return "", galat(502, "unduhan %s rusak, sidik jarinya tidak cocok", nama)
	}
	return f.Name(), errorPertama(f.Chmod(0o755), f.Sync(), f.Close())
}

// cariDiTar maju sampai berkas bernama itu di dalam .tar.gz, lalu mengembalikan isinya.
func cariDiTar(r io.Reader, nama string) (io.Reader, error) {
	z, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	for t := tar.NewReader(z); ; {
		k, err := t.Next()
		if err == io.EOF {
			return nil, errors.New(nama + " tidak ada di dalamnya")
		}
		if err != nil {
			return nil, err
		}
		if k.Name == nama && k.Typeflag == tar.TypeReg {
			return t, nil
		}
	}
}

func unitUntuk(cepat bool) string {
	if cepat {
		return unitCepat
	}
	return unitTunnel
}

func (m *mesinCloudflared) Nyalakan(ctx context.Context, cepat bool, isi string) error {
	u := unitUntuk(cepat)
	if isi != "" {
		if err := os.MkdirAll(m.data, 0o700); err != nil {
			return err
		}
		berkas := "token"
		if cepat {
			berkas, isi = "cepat.yml", "ingress:\n  - service: "+isi+"\n"
		}
		if err := tulisUtuh(filepath.Join(m.data, berkas), []byte(isi)); err != nil {
			return err
		}
	}
	if !cepat {
		if _, err := jalankan(ctx, nil, "systemctl", "--quiet", "enable", u); err != nil {
			return err
		}
	}
	_, _ = jalankan(ctx, nil, "systemctl", "reset-failed", u)
	_, err := jalankan(ctx, nil, "systemctl", "--no-block", "restart", u)
	return err
}

func (m *mesinCloudflared) Hentikan(ctx context.Context, cepat bool) error {
	u := unitUntuk(cepat)
	_, err := jalankan(ctx, nil, "systemctl", "--quiet", "disable", "--now", u)
	_, _ = jalankan(ctx, nil, "systemctl", "reset-failed", u)
	_ = os.Remove(filepath.Join(m.data, map[bool]string{true: "cepat.yml", false: "token"}[cepat]))
	return err
}

var klienMetrik = &http.Client{Timeout: 1500 * time.Millisecond}

func tanyaMetrik(ctx context.Context, port int, jalur string, hasil any) {
	r, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("http://127.0.0.1:%d%s", port, jalur), nil)
	if err != nil {
		return
	}
	resp, err := klienMetrik.Do(r)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(hasil)
}

func (m *mesinCloudflared) Keadaan(ctx context.Context, cepat bool) KeadaanTunnel {
	u := unitUntuk(cepat)
	s, err := jalankan(ctx, nil, "systemctl", "show", "--no-pager", "--timestamp=unix", "-p", "ActiveState,SubState,Result,MemoryCurrent,CPUUsageNSec,ActiveEnterTimestamp", u)
	if err != nil {
		return KeadaanTunnel{Keadaan: "berhenti"}
	}
	k := m.urai(u, s)
	if k.Keadaan != "jalan" && k.Keadaan != "menyambung" {
		return k
	}
	port := portMetrik
	if cepat {
		port = portMetrikCepat
		var q struct{ Hostname string }
		tanyaMetrik(ctx, port, "/quicktunnel", &q)
		k.Host = q.Hostname
	}
	var siap struct {
		N int `json:"readyConnections"`
	}
	tanyaMetrik(ctx, port, "/ready", &siap)
	if k.Sambungan = siap.N; k.Sambungan == 0 {
		k.Keadaan = "menyambung"
	}
	return k
}

func (m *mesinCloudflared) urai(unit, s string) KeadaanTunnel {
	v := map[string]string{}
	for _, l := range strings.Split(s, "\n") {
		if a, b, ok := strings.Cut(strings.TrimSpace(l), "="); ok {
			v[a] = b
		}
	}
	k := KeadaanTunnel{Keadaan: "berhenti"}
	switch {
	case v["ActiveState"] == "failed" && v["Result"] != "timeout", v["SubState"] == "auto-restart": // timeout: tunnel cepat sudah 24 jam
		k.Keadaan = "gagal"
		return k
	case v["ActiveState"] == "active":
		k.Keadaan = "jalan"
	case v["ActiveState"] == "activating":
		k.Keadaan = "menyambung"
	default:
		return k
	}
	if n, err := strconv.ParseInt(strings.TrimPrefix(v["ActiveEnterTimestamp"], "@"), 10, 64); err == nil {
		t := time.Unix(n, 0)
		k.Mulai = &t
	}
	if n, err := strconv.ParseUint(v["MemoryCurrent"], 10, 64); err == nil && n < 1<<50 {
		k.Memori = n
	}
	if n, err := strconv.ParseUint(v["CPUUsageNSec"], 10, 64); err == nil && n < 1<<63 {
		m.mu.Lock()
		k.CPU = hitungCPU(m.stat, unit, n/1000)
		m.mu.Unlock()
	}
	return k
}

func (m *mesinCloudflared) Log(ctx context.Context, cepat bool, baris int) (string, error) {
	return jalankan(ctx, nil, "journalctl", "--no-pager", "-o", "short-iso", "-n", strconv.Itoa(baris), "-u", unitUntuk(cepat))
}

// alamatLuar bertanya langsung ke DNS Cloudflare lewat HTTPS. DNS bawaan bisa menyimpan jawaban "tidak ada" sampai
// setengah jam, padahal nama yang diperiksa di sini baru saja dibuat.
func alamatLuar(ctx context.Context, host string) (string, error) {
	r, err := http.NewRequestWithContext(ctx, "GET", "https://1.1.1.1/dns-query?type=A&name="+url.QueryEscape(host), nil)
	if err != nil {
		return "", err
	}
	r.Header.Set("Accept", "application/dns-json")
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		return host, nil // jalur itu diblokir, jadi pakai DNS bawaan
	}
	defer resp.Body.Close()
	var j struct {
		Status int
		Answer []struct {
			Type int    `json:"type"`
			Data string `json:"data"`
		}
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&j) != nil || resp.StatusCode != 200 {
		return host, nil
	}
	for _, a := range j.Answer {
		if a.Type == 1 {
			return a.Data, nil
		}
	}
	return "", &net.DNSError{Err: "belum ada", Name: host, IsNotFound: true}
}

// klienLuar tidak mengikuti pengalihan dan tidak menyimpan sambungan, jadi tiap pemeriksaan benar-benar dari awal.
var klienLuar = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	Transport: &http.Transport{DisableKeepAlives: true, TLSHandshakeTimeout: 10 * time.Second, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, jaringan, tujuan string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(tujuan)
			if err != nil {
				return nil, err
			}
			ip, err := alamatLuar(ctx, host)
			if err != nil {
				return nil, err
			}
			return (&net.Dialer{Timeout: 8 * time.Second}).DialContext(ctx, jaringan, net.JoinHostPort(ip, port))
		}}}

func (m *mesinCloudflared) Cek(ctx context.Context, host string) (*SertifikatHost, error) {
	r, err := http.NewRequestWithContext(ctx, "GET", "https://"+host+"/", nil)
	if err != nil {
		return nil, err
	}
	resp, err := klienLuar.Do(r)
	if err != nil {
		var dns *net.DNSError
		var cap *tls.CertificateVerificationError
		var asing x509.HostnameError
		switch {
		case errors.As(err, &dns):
			return nil, galat(502, "namanya belum dikenal DNS")
		case errors.As(err, &cap), errors.As(err, &asing), strings.Contains(err.Error(), "handshake failure"):
			return nil, galat(502, "sertifikatnya belum siap di Cloudflare")
		}
		return nil, galat(502, "alamatnya belum menjawab")
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	s := &SertifikatHost{}
	if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		x := resp.TLS.PeerCertificates[0]
		if s.Habis = x.NotAfter; len(x.Issuer.Organization) > 0 {
			s.Penerbit = x.Issuer.Organization[0]
		}
	}
	switch {
	case resp.StatusCode == 530 || strings.Contains(string(b), "error code: 1033"):
		return s, galat(502, "tunnel-nya belum tersambung")
	case resp.StatusCode == 502 && resp.Header.Get("Server") == "cloudflare":
		return s, galat(502, "tunnel sudah tersambung, tapi tujuannya di STB tidak menjawab")
	}
	return s, nil
}
