package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Beberapa versi Bun bisa terpasang berdampingan, dan tiap aplikasi memilih versinya sendiri.
// Unduhannya dari npm, sumber resmi yang sama dengan yang dipakai "npm install bun".

// VersiBun adalah satu versi Bun yang terpasang di STB.
type VersiBun struct {
	Versi   string   `json:"versi"`
	Ukuran  int64    `json:"ukuran"`
	Dipakai []string `json:"dipakai"` // nama aplikasi
}

type rilisBun struct{ versi, alamat, cap string }

type simpananRilis struct {
	mu  sync.Mutex
	t   time.Time
	isi []rilisBun
}

// bunTerlama: versi sebelum ini memakai perintah yang tidak dimiliki prosesor STB, jadi tidak ditawarkan.
const bunTerlama = "1.3.9"

var alamatRegistri = "https://registry.npmjs.org" // diganti saat uji

func paketBun() string {
	if runtime.GOARCH == "amd64" {
		return "@oven/bun-linux-x64-baseline"
	}
	return "@oven/bun-linux-aarch64"
}

func ambilHTTP(ctx context.Context, alamat, terima string) (*http.Response, error) {
	r, err := http.NewRequestWithContext(ctx, "GET", alamat, nil)
	if err != nil {
		return nil, err
	}
	if terima != "" {
		r.Header.Set("Accept", terima)
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		return nil, galat(502, "%s tidak bisa dihubungi. Periksa sambungan internet STB", r.URL.Host)
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, galat(502, "%s menjawab kode %d", r.URL.Host, resp.StatusCode)
	}
	return resp, nil
}

// uraiRilis membaca daftar versi sedikit demi sedikit. Berkasnya 1 MB, sedangkan yang dibutuhkan hanya beberapa baris.
func uraiRilis(r io.Reader) ([]rilisBun, error) {
	d, out := json.NewDecoder(r), []rilisBun{}
	if _, err := d.Token(); err != nil {
		return nil, err
	}
	for d.More() {
		k, err := d.Token()
		if err != nil {
			return nil, err
		}
		if k != "versions" {
			var buang json.RawMessage
			if err := d.Decode(&buang); err != nil {
				return nil, err
			}
			continue
		}
		if _, err := d.Token(); err != nil {
			return nil, err
		}
		for d.More() {
			v, err := d.Token()
			if err != nil {
				return nil, err
			}
			var x struct {
				Dist struct{ Tarball, Integrity string }
			}
			if err := d.Decode(&x); err != nil {
				return nil, err
			}
			if s, _ := v.(string); polaVersiBun.MatchString(s) && bandingVersi(s, bunTerlama) >= 0 {
				out = append(out, rilisBun{s, x.Dist.Tarball, x.Dist.Integrity})
			}
		}
		if _, err := d.Token(); err != nil {
			return nil, err
		}
	}
	sort.Slice(out, func(i, j int) bool { return bandingVersi(out[i].versi, out[j].versi) > 0 })
	return out, nil
}

// rilisTersedia memberi versi yang bisa diunduh, terbaru di depan. Disimpan enam jam.
func (p *Panel) rilisTersedia(ctx context.Context) ([]rilisBun, error) {
	p.rilis.mu.Lock()
	defer p.rilis.mu.Unlock()
	if len(p.rilis.isi) > 0 && time.Since(p.rilis.t) < 6*time.Hour {
		return p.rilis.isi, nil
	}
	resp, err := ambilHTTP(ctx, alamatRegistri+"/"+paketBun(), "application/vnd.npm.install-v1+json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	l, err := uraiRilis(io.LimitReader(resp.Body, 32<<20))
	if err != nil || len(l) == 0 {
		return nil, galat(502, "daftar versi Bun tidak terbaca")
	}
	p.rilis.isi, p.rilis.t = l, time.Now()
	return l, nil
}

func (p *Panel) berkasBun(versi string) string { return filepath.Join(p.folderBun, versi, "bun") }

// lulusBun ditulis setelah versi itu lulus uji. Unduhan yang terputus tidak pernah punya tanda ini.
func (p *Panel) lulusBun(versi string) string { return filepath.Join(p.folderBun, versi, "lulus") }

func (p *Panel) adaBun(versi string) bool {
	_, err := os.Stat(p.lulusBun(versi))
	return err == nil
}

func (p *Panel) bunTerpasang() []VersiBun {
	pakai := map[string][]string{}
	for _, s := range p.semuaSpek() {
		if s.Bun != "" {
			pakai[s.Bun] = append(pakai[s.Bun], s.Nama)
		}
	}
	out := []VersiBun{}
	l, _ := os.ReadDir(p.folderBun)
	for _, x := range l {
		if v := x.Name(); polaVersiBun.MatchString(v) && p.adaBun(v) {
			b := VersiBun{Versi: v, Dipakai: append([]string{}, pakai[v]...)}
			if st, err := os.Stat(p.berkasBun(v)); err == nil {
				b.Ukuran = st.Size()
			}
			out = append(out, b)
		}
	}
	sort.Slice(out, func(i, j int) bool { return bandingVersi(out[i].Versi, out[j].Versi) > 0 })
	return out
}

// bunBawaan memilih versi terbaru yang sudah terpasang, karena aplikasi dengan versi Bun yang sama berbagi RAM.
func (p *Panel) bunBawaan(ctx context.Context) (string, error) {
	if l := p.bunTerpasang(); len(l) > 0 {
		return l[0].Versi, nil
	}
	l, err := p.rilisTersedia(ctx)
	if err != nil {
		return "", err
	}
	return l[0].versi, nil
}

// distNpm menanyakan alamat unduhan dan sidik jari satu versi paket npm.
func distNpm(ctx context.Context, paket, versi string) (alamat, cap string, err error) {
	var x struct {
		Dist struct{ Tarball, Integrity string }
	}
	resp, err := ambilHTTP(ctx, alamatRegistri+"/"+paket+"/"+versi, "")
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&x)
	if err != nil || !strings.HasPrefix(x.Dist.Integrity, "sha512-") || !strings.HasPrefix(x.Dist.Tarball, alamatRegistri+"/") {
		return "", "", galat(502, "keterangan unduhan %s %s tidak terbaca", paket, versi)
	}
	return x.Dist.Tarball, x.Dist.Integrity, nil
}

func (p *Panel) pasangBun(ctx context.Context, versi string, lapor func(string)) error {
	p.kunciBun.Lock()
	defer p.kunciBun.Unlock()
	if p.adaBun(versi) {
		return nil
	}
	alamat, cap, err := distNpm(ctx, paketBun(), versi)
	if err != nil {
		if strings.Contains(err.Error(), "kode 404") {
			return galat(404, "Bun %s tidak ada", versi)
		}
		return err
	}
	if err := os.MkdirAll(p.folderBun, 0o755); err != nil {
		return err
	}
	if _, _, sisa, err := ukurDisk(p.folderBun); err == nil && sisa < 400<<20 {
		return galat(507, "penyimpanan STB tinggal %d MB, tidak cukup untuk memasang Bun", sisa>>20)
	}
	sementara, err := os.MkdirTemp(p.folderBun, ".unduh-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(sementara)
	if err := unduhBun(ctx, versi, alamat, cap, sementara, lapor); err != nil {
		return err
	}
	if err := os.Chmod(sementara, 0o755); err != nil {
		return err
	}
	akhir := filepath.Join(p.folderBun, versi)
	_ = os.RemoveAll(akhir) // sisa unduhan yang dulu tidak lulus
	if err := os.Rename(sementara, akhir); err != nil {
		return err
	}
	lapor("Menguji Bun " + versi + " di prosesor STB ini")
	if err := p.mesin.UjiBun(ctx, versi); err != nil {
		_ = os.RemoveAll(akhir)
		return err
	}
	return os.WriteFile(p.lulusBun(versi), []byte(time.Now().Format(time.RFC3339)+"\n"), 0o644)
}

type penghitung struct {
	r     io.Reader
	total int64
	n     int64
	lapor func(persen int64)
	akhir int64
}

func (h *penghitung) Read(b []byte) (int, error) {
	n, err := h.r.Read(b)
	h.n += int64(n)
	if h.total > 0 {
		if q := h.n * 10 / h.total; q > h.akhir {
			h.akhir = q
			h.lapor(q * 10)
		}
	}
	return n, err
}

func unduhBun(ctx context.Context, versi, alamat, cap, folder string, lapor func(string)) error {
	resp, err := ambilHTTP(ctx, alamat, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	lapor(fmt.Sprintf("Mengunduh Bun %s, %d MB", versi, resp.ContentLength>>20))
	h := sha512.New()
	isi := io.TeeReader(&penghitung{r: io.LimitReader(resp.Body, 400<<20), total: resp.ContentLength, lapor: func(n int64) { lapor(fmt.Sprintf("Mengunduh Bun %s, %d%%", versi, n)) }}, h)
	putus := func(err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return galat(502, "unduhan Bun %s terputus: %v", versi, err)
	}
	z, err := gzip.NewReader(isi)
	if err != nil {
		return putus(err)
	}
	t, ketemu := tar.NewReader(z), false
	for {
		k, err := t.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return putus(err)
		}
		if k.Name != "package/bin/bun" || k.Typeflag != tar.TypeReg {
			continue
		}
		f, err := os.OpenFile(filepath.Join(folder, "bun"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, t)
		if e := f.Sync(); err == nil {
			err = e
		}
		if e := f.Close(); err == nil {
			err = e
		}
		if err != nil {
			return putus(err)
		}
		ketemu = true
	}
	if _, err := io.Copy(io.Discard, isi); err != nil { // sisa berkas tetap dibaca supaya sidik jarinya lengkap
		return putus(err)
	}
	if "sha512-"+base64.StdEncoding.EncodeToString(h.Sum(nil)) != cap {
		return galat(502, "unduhan Bun %s rusak, sidik jarinya tidak cocok", versi)
	}
	if !ketemu {
		return errors.New("berkas unduhan tidak berisi program Bun")
	}
	return nil
}

func (p *Panel) opsBun() []*Operasi {
	versi := Param{Nama: "versi", Jenis: "string", Ket: "Nomor versi lengkap, misalnya 1.5.0", Wajib: true, Pola: polaVersiBun, PolaKet: "contoh yang benar 1.5.0"}
	return []*Operasi{
		{ID: "bun_daftar", Judul: "Daftar versi Bun", Metode: "GET", Jalur: "/bun", Izin: IzinBaca,
			Ket: "Versi Bun yang terpasang beserta aplikasi yang memakainya, dan versi lain yang bisa dipasang.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				out := map[string]any{"terpasang": p.bunTerpasang(), "tersedia": []string{}}
				l, err := p.rilisTersedia(ctx)
				if err != nil {
					out["catatan"] = err.Error()
					return out, nil
				}
				v := []string{}
				for _, x := range l {
					v = append(v, x.versi)
				}
				out["tersedia"] = v
				return out, nil
			}},
		{ID: "bun_pasang", Judul: "Pasang versi Bun", Metode: "POST", Jalur: "/bun", Izin: IzinKelola, Param: []Param{versi},
			Ket: "Mengunduh satu versi Bun dan mengujinya di prosesor STB. Biasanya tidak perlu, karena versi yang dipilih aplikasi dipasang sendiri. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				return p.tugas.Mulai("Memasang Bun "+a.S("versi"), 20*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) {
					return beres("Bun %s siap dipakai", a.S("versi")), p.pasangBun(ctx, a.S("versi"), lapor)
				})
			}},
		{ID: "bun_hapus", Judul: "Hapus versi Bun", Metode: "DELETE", Jalur: "/bun/{versi}", Izin: IzinPenuh, Param: []Param{versi},
			Ket: "Menghapus satu versi Bun. Ditolak kalau masih dipakai aplikasi.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				p.kunciBun.Lock()
				defer p.kunciBun.Unlock()
				for _, b := range p.bunTerpasang() {
					if b.Versi != a.S("versi") {
						continue
					}
					if len(b.Dipakai) > 0 {
						return nil, galat(409, "Bun %s masih dipakai %s", b.Versi, strings.Join(b.Dipakai, ", "))
					}
					if len(p.bunTerpasang()) == 1 && p.adaPluginAlat() {
						return nil, galat(409, "Bun %s satu-satunya yang terpasang dan masih dipakai plugin. Pasang versi lain dulu, atau hapus pluginnya", b.Versi)
					}
					return beres("Bun %s dihapus", b.Versi), os.RemoveAll(filepath.Join(p.folderBun, b.Versi))
				}
				return nil, galat(404, "Bun %s tidak terpasang", a.S("versi"))
			}},
	}
}
