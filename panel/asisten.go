package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Asisten Pribadi: mengobrol dengan model bahasa yang berjalan di STB ini sendiri, dengan gambar dan suara.
// Bentuknya plugin container yang sekaligus menyalakan halamannya di panel. Mesinnya llama-server dalam mode
// router: ia hanya memuat satu model pada satu waktu, dan melepasnya lagi dari RAM setelah beberapa menit menganggur.
//
// Panel yang mengunduh modelnya (diperiksa sidiknya), menyimpan riwayat, dan meneruskan pertanyaan. Tidak ada
// goroutine selama tidak ada pertanyaan yang dijawab. Isi obrolan dan gambar tidak pernah dikirim keluar STB.
//
// Riwayat disimpan di folder data panel, bukan di folder plugin, karena folder plugin bisa dibaca aplikasi Bun.

const halamanAsisten = "asisten"

func init() {
	daftarHalaman(halamanAsisten, "container", func(p *Panel) []*Operasi { return p.opsAsisten() })
	halamanMati[halamanAsisten] = func(p *Panel, ctx context.Context, lapor func(string)) error {
		p.asisten.henti("")
		return nil
	}
	halamanBuang[halamanAsisten] = func(p *Panel) error { return os.RemoveAll(p.folderAsisten()) }
}

const (
	maksObrolan       = 200
	maksPesanObrolan  = 200
	maksIsiPesan      = 4000
	maksGambarObrolan = 600 << 10
	maksSuara         = 700 << 10 // sekitar 20 detik WAV 16 kHz mono
	hurufKonteks      = 6000      // percakapan yang diingat model. Lebih dari ini, yang lama dibuang
	sisaKonteks       = 3000      // sampai sebesar ini, supaya awalannya tidak berubah lagi di tiap pesan
	maksTokenAsisten  = 512
	batasJawab        = 30 * time.Minute
	lamaHangat        = 4 * time.Minute // mesinnya melepas model setelah 5 menit, lihat --sleep-idle-seconds di manifes
)

// berkasModel adalah satu berkas yang diunduh. Alamatnya menunjuk satu revisi, dan sidiknya diperiksa.
type berkasModel struct {
	nama, alamat, sidik string
	ukuran              int64
}

type modelAsisten struct {
	id, nama string // id juga nama foldernya, dan nama modelnya di llama-server
	berkas   []berkasModel
}

const (
	modelObrolan = "obrolan"
	modelSuara   = "suara"
	alamatQwen   = "https://huggingface.co/unsloth/Qwen3.5-0.8B-GGUF/resolve/6ab461498e2023f6e3c1baea90a8f0fe38ab64d0/"
	alamatASR    = "https://huggingface.co/ggml-org/Qwen3-ASR-0.6B-GGUF/resolve/b98bf4381df3b400b929dcaff0dc83b6dafe221b/"
)

// Nama mmproj-*.gguf dikenali llama-server sebagai pasangan pembaca gambar atau suara dari model di folder yang sama.
var daftarModelAsisten = []modelAsisten{
	{modelObrolan, "Qwen3.5 0.8B", []berkasModel{
		{"model.gguf", alamatQwen + "Qwen3.5-0.8B-Q4_0.gguf", "444406ddd926550c724ec18d5120a9d40ded44908a063b0e66e9a7e5464c652c", 507e6},
		{"mmproj-model.gguf", alamatQwen + "mmproj-F16.gguf", "56e4c6cfe73b0c82e3e82bc518d7591997e61d81f723fc41a586f4fa69ea2453", 205e6}}},
	{modelSuara, "Qwen3-ASR 0.6B", []berkasModel{
		{"model.gguf", alamatASR + "Qwen3-ASR-0.6B-Q8_0.gguf", "05c9e10cecb37f6fc0cac0e786195dba82f12c15021f0b8a09473dbf3b6f090d", 805e6},
		{"mmproj-model.gguf", alamatASR + "mmproj-Qwen3-ASR-0.6B-Q8_0.gguf", "3b5e371a03e7d14bc1b5a66f38ff3c5eec3a99b3f96deb72b3814da9adafb16d", 214e6}}},
}

func (m *modelAsisten) ukuran() (n int64) {
	for _, b := range m.berkas {
		n += b.ukuran
	}
	return n
}

// Obrolan disimpan satu berkas per percakapan. Gambarnya berkas tersendiri di sampingnya.
type Obrolan struct {
	ID     string         `json:"id"`
	Judul  string         `json:"judul"`
	Dibuat time.Time      `json:"dibuat"`
	Diubah time.Time      `json:"diubah"`
	Pesan  []PesanObrolan `json:"pesan"`
}

type PesanObrolan struct {
	Peran     string    `json:"peran"` // pengguna atau asisten
	Isi       string    `json:"isi"`
	Gambar    string    `json:"gambar,omitempty"` // di penyimpanan: nama berkasnya. Di jawaban API: isinya sebagai data URL
	Waktu     time.Time `json:"waktu"`
	Detik     int       `json:"detik,omitempty"`     // lama menjawab
	Terpotong bool      `json:"terpotong,omitempty"` // dihentikan, atau mencapai batas panjang
	Galat     string    `json:"galat,omitempty"`
}

// keadaanAsisten memegang satu-satunya jawaban yang sedang disusun.
type keadaanAsisten struct {
	mu     sync.Mutex
	berkas sync.Mutex // satu perubahan riwayat pada satu waktu
	id     string     // obrolan yang sedang dijawab, kosong kalau menganggur
	tahap  string
	teks   strings.Builder
	mulai  time.Time
	batal  context.CancelFunc

	siapkan  sync.Mutex // satu persiapan pada satu waktu
	terakhir time.Time  // kapan model obrolan terakhir dipakai, kosong kalau yang di RAM model lain
}

// dipakai mencatat kapan model obrolan terakhir dipakai. Waktu kosong berarti modelnya sudah diganti model lain.
func (k *keadaanAsisten) dipakai(t time.Time) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.terakhir = t
}

// perluSiap melaporkan apakah model obrolan mungkin sudah dilepas dari RAM dan tidak ada yang sedang dikerjakan.
func (k *keadaanAsisten) perluSiap() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.batal == nil && time.Since(k.terakhir) > lamaHangat
}

// henti menghentikan jawaban yang sedang disusun. ID kosong berarti yang mana saja.
func (k *keadaanAsisten) henti(id string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.batal == nil || id != "" && id != k.id {
		return false
	}
	k.batal()
	return true
}

func (k *keadaanAsisten) pesan(id, tahap string, batal context.CancelFunc) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.batal != nil {
		return galat(409, "asisten masih mengerjakan yang sebelumnya. Tunggu sampai selesai, atau hentikan dulu")
	}
	k.id, k.tahap, k.mulai, k.batal = id, tahap, time.Now(), batal
	k.teks.Reset()
	return nil
}

func (k *keadaanAsisten) lepas() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.batal()
	k.id, k.tahap, k.batal = "", "", nil
	k.teks = strings.Builder{}
}

func (k *keadaanAsisten) lapor(tahap, tambah string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if tahap != "" {
		k.tahap = tahap
	}
	k.teks.WriteString(tambah)
}

func (k *keadaanAsisten) lihat() map[string]any {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.batal == nil {
		return map[string]any{"sibuk": false}
	}
	return map[string]any{"sibuk": true, "id": k.id, "tahap": k.tahap, "teks": k.teks.String(), "detik": int(time.Since(k.mulai).Seconds())}
}

// ---- riwayat ----

var polaObrolan = regexp.MustCompile(`^[a-f0-9]{12}$`)

func (p *Panel) folderAsisten() string { return filepath.Join(p.folder, "asisten") }

func (p *Panel) bacaObrolan(id string) (*Obrolan, error) {
	if !polaObrolan.MatchString(id) {
		return nil, galat(400, "id obrolan tidak sah")
	}
	b, err := os.ReadFile(filepath.Join(p.folderAsisten(), id+".json"))
	if err != nil {
		return nil, galat(404, "obrolan itu sudah tidak ada")
	}
	var o Obrolan
	if json.Unmarshal(b, &o) != nil || o.ID != id {
		return nil, galat(500, "catatan obrolan %s rusak", id)
	}
	return &o, nil
}

func (p *Panel) simpanObrolan(o *Obrolan) error {
	if err := os.MkdirAll(p.folderAsisten(), 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(o)
	if err != nil {
		return err
	}
	return tulisUtuh(filepath.Join(p.folderAsisten(), o.ID+".json"), b)
}

// tambahPesan menambah satu pesan ke obrolan. Obrolan yang sudah dihapus tidak dihidupkan lagi.
func (p *Panel) tambahPesan(id string, x PesanObrolan) (*Obrolan, error) {
	p.asisten.berkas.Lock()
	defer p.asisten.berkas.Unlock()
	o, err := p.bacaObrolan(id)
	if err != nil {
		return nil, err
	}
	o.Pesan, o.Diubah = append(o.Pesan, x), x.Waktu
	return o, p.simpanObrolan(o)
}

func (p *Panel) daftarObrolan() []map[string]any {
	l, _ := filepath.Glob(filepath.Join(p.folderAsisten(), "*.json"))
	semua := []*Obrolan{}
	for _, f := range l {
		if o, err := p.bacaObrolan(strings.TrimSuffix(filepath.Base(f), ".json")); err == nil {
			semua = append(semua, o)
		}
	}
	sort.Slice(semua, func(i, j int) bool { return semua[i].Diubah.After(semua[j].Diubah) })
	out := []map[string]any{}
	for _, o := range semua {
		out = append(out, map[string]any{"id": o.ID, "judul": o.Judul, "diubah": o.Diubah, "jumlah": len(o.Pesan)})
	}
	return out
}

const awalanJPEG = "data:image/jpeg;base64,"

// uraiGambar menerima JPEG sebagai data URL. Browser sudah mengecilkannya, jadi yang besar pasti bukan dari panel.
func uraiGambar(s string) ([]byte, error) {
	isi, ok := strings.CutPrefix(s, awalanJPEG)
	b, err := base64.StdEncoding.DecodeString(isi)
	if !ok || err != nil || !bytes.HasPrefix(b, []byte{0xff, 0xd8, 0xff}) {
		return nil, galat(400, "gambar harus berupa JPEG sebagai data URL")
	}
	if len(b) > maksGambarObrolan {
		return nil, galat(413, "gambar terlalu besar, paling banyak %d KB", maksGambarObrolan>>10)
	}
	return b, nil
}

func (p *Panel) gambarObrolan(nama string) string {
	b, err := os.ReadFile(filepath.Join(p.folderAsisten(), filepath.Base(nama)))
	if err != nil {
		return ""
	}
	return awalanJPEG + base64.StdEncoding.EncodeToString(b)
}

// ---- mesin ----

func (p *Panel) pluginAsisten() *PluginTerpasang {
	for _, x := range p.pluginTerpasang() {
		if x.Manifes.Halaman == halamanAsisten && x.Aktif {
			return x
		}
	}
	return nil
}

func (p *Panel) folderModel(x *PluginTerpasang, m *modelAsisten) string {
	return filepath.Join(p.folderPlugin, x.Manifes.ID, "model", m.id)
}

func cariModelAsisten(id string) *modelAsisten {
	i := slices.IndexFunc(daftarModelAsisten, func(m modelAsisten) bool { return m.id == id })
	return &daftarModelAsisten[i]
}

// modelSiap cukup melihat namanya: berkas baru memakai nama akhirnya setelah sidiknya cocok.
func (p *Panel) modelSiap(x *PluginTerpasang, m *modelAsisten) bool {
	for _, b := range m.berkas {
		if _, err := os.Stat(filepath.Join(p.folderModel(x, m), b.nama)); err != nil {
			return false
		}
	}
	return true
}

// unduhModel mengunduh yang belum ada. Unduhan yang terputus dilanjutkan dari tempatnya berhenti.
func (p *Panel) unduhModel(ctx context.Context, x *PluginTerpasang, m *modelAsisten, lapor func(string)) (any, error) {
	d := p.folderModel(x, m)
	if err := os.MkdirAll(d, 0o755); err != nil {
		return nil, err
	}
	_ = os.Chmod(d, 0o755) // dibaca pengguna di dalam container
	for i, b := range m.berkas {
		tujuan := filepath.Join(d, b.nama)
		if _, err := os.Stat(tujuan); err == nil {
			continue
		}
		kata := func(n int64) {
			lapor(fmt.Sprintf("Mengunduh %s, berkas %d dari %d, %d%%", m.nama, i+1, len(m.berkas), min(99, n*100/b.ukuran)))
		}
		if err := ambilModel(ctx, b, tujuan, kata); err != nil {
			return nil, err
		}
	}
	lapor("Menyalakan ulang mesin supaya model barunya dikenali")
	if err := p.wadah.Aksi(ctx, awalanPlugin+x.Manifes.ID, "ulang"); err != nil {
		return nil, err
	}
	return beres("Model %s siap dipakai", m.nama), nil
}

func ambilModel(ctx context.Context, b berkasModel, tujuan string, kata func(int64)) error {
	sebagian := tujuan + ".unduh"
	f, err := os.OpenFile(sebagian, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	sidik := sha256.New()
	ada, err := io.Copy(sidik, f) // yang sudah terunduh ikut dihitung sidiknya
	if err != nil {
		return err
	}
	r, err := http.NewRequestWithContext(ctx, "GET", b.alamat, nil)
	if err != nil {
		return err
	}
	if ada > 0 {
		r.Header.Set("Range", fmt.Sprintf("bytes=%d-", ada))
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		return galat(502, "%s tidak bisa dihubungi. Periksa sambungan internet STB", r.URL.Host)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == 206 && ada > 0:
	case resp.StatusCode == 200:
		if ada > 0 { // servernya mengirim dari awal
			sidik.Reset()
			ada = 0
		}
		if err := f.Truncate(0); err != nil {
			return err
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return err
		}
	case resp.StatusCode == 416: // sudah utuh, tinggal diperiksa
	default:
		return galat(502, "model tidak terunduh: %s menjawab kode %d", r.URL.Host, resp.StatusCode)
	}
	if resp.StatusCode != 416 {
		n, akhir, buf := ada, time.Time{}, make([]byte, 256<<10)
		for {
			k, e := resp.Body.Read(buf)
			if k > 0 {
				if _, err := f.Write(buf[:k]); err != nil {
					return fmt.Errorf("model tidak bisa disimpan: %w", err)
				}
				sidik.Write(buf[:k])
				n += int64(k)
			}
			if time.Since(akhir) > time.Second {
				akhir = time.Now()
				kata(n)
			}
			if e == io.EOF {
				break
			}
			if e != nil {
				return galat(502, "unduhan model terputus. Coba lagi, unduhannya dilanjutkan dari yang sudah ada")
			}
		}
	}
	if hex.EncodeToString(sidik.Sum(nil)) != b.sidik {
		_ = f.Close()
		_ = os.Remove(sebagian)
		return galat(502, "model yang terunduh berbeda dari yang dicatat panel, jadi dibuang. Coba unduh lagi")
	}
	if err := errorPertama(f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(sebagian, tujuan)
}

// tanyaMesin mengirim satu permintaan ke llama-server di STB ini.
func (p *Panel) tanyaMesin(ctx context.Context, x *PluginTerpasang, jalur, jenis string, isi io.Reader) (*http.Response, error) {
	r, err := http.NewRequestWithContext(ctx, "POST", fmt.Sprintf("http://127.0.0.1:%d%s", x.Port, jalur), isi)
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", jenis)
	r.Header.Set("Authorization", "Bearer "+x.Sandi)
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, galat(503, "mesin asisten belum menyala. Tunggu sebentar, atau periksa container-nya di halaman Plugin")
	}
	if resp.StatusCode == 200 {
		return resp, nil
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return nil, galatMesin(b, resp.StatusCode)
}

func galatMesin(b []byte, kode int) error {
	var j struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(b, &j)
	if j.Error.Message == "" {
		return galat(502, "mesin asisten gagal (kode %d). RAM STB mungkin tidak cukup", kode)
	}
	return galat(502, "mesin asisten gagal: %s", potong(j.Error.Message, 200))
}

var (
	namaHari  = []string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}
	namaBulan = []string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}
)

// petunjukPribadi sengaja pendek dan sama untuk semua obrolan, karena bagian awal yang sama tidak perlu dihitung
// lagi oleh mesinnya. Tiap token di sini menambah 0,08 detik saat model disiapkan.
func petunjukPribadi(x *PluginTerpasang) string {
	s := "Kamu asisten pribadi yang ramah. Jawab dalam satu atau dua kalimat pendek berbahasa Indonesia, kecuali diminta lain atau pengguna memakai bahasa lain."
	if v := x.Setelan["panggilan"]; v != "" {
		s += " Nama pengguna: " + v + "."
	}
	if v := x.Setelan["tentang"]; v != "" {
		s += " Tentang pengguna: " + v
	}
	return s
}

var singgungWaktu = regexp.MustCompile(`(?i)\b(hari|tanggal|tgl|jam|pukul|besok|kemarin|lusa|sekarang|minggu|bulan|tahun|today|tomorrow|yesterday|date|day|time|now)\b`)

// denganWaktu menyertakan waktu pesan itu dikirim, hanya kalau pesannya menyinggung waktu. Kalau selalu disertakan,
// model sekecil ini terus menyebut tanggal di jawabannya.
func denganWaktu(x PesanObrolan) string {
	if x.Peran != "pengguna" || !singgungWaktu.MatchString(x.Isi) {
		return x.Isi
	}
	t := x.Waktu.Local()
	return fmt.Sprintf("(Sekarang %s, %d %s %d, pukul %02d.%02d.) %s", namaHari[t.Weekday()], t.Day(), namaBulan[t.Month()], t.Year(), t.Hour(), t.Minute(), x.Isi)
}

// susunPesan memilih bagian percakapan yang ikut dikirim ke model. Yang lama dibuang sekaligus banyak, supaya
// awalan percakapan tetap sama di beberapa pesan berikutnya. Hanya gambar terakhir yang ikut, karena melihat
// satu gambar saja sudah lama di STB.
func susunPesan(l []PesanObrolan, petunjuk string, gambar func(string) string) []map[string]any {
	mulai, jumlah, akhirGambar := 0, 0, -1
	l = slices.DeleteFunc(slices.Clone(l), func(x PesanObrolan) bool { return x.Isi == "" && x.Gambar == "" })
	for i, x := range l {
		if jumlah += len(x.Isi); jumlah > hurufKonteks {
			for mulai < i && (jumlah > sisaKonteks || l[mulai].Peran != "pengguna") {
				jumlah -= len(l[mulai].Isi)
				mulai++
			}
		}
		if x.Gambar != "" {
			akhirGambar = i
		}
	}
	out := []map[string]any{{"role": "system", "content": petunjuk}}
	for i, x := range l[mulai:] {
		x.Isi = denganWaktu(x)
		peran := "assistant"
		if x.Peran == "pengguna" {
			peran = "user"
		}
		var isi any = x.Isi
		if x.Gambar != "" {
			isi = strings.TrimSpace("[gambar] " + x.Isi)
			if g := ""; i+mulai == akhirGambar {
				if g = gambar(x.Gambar); g != "" {
					teks := x.Isi
					if teks == "" {
						teks = "Jelaskan gambar ini."
					}
					isi = []map[string]any{{"type": "image_url", "image_url": map[string]any{"url": g}}, {"type": "text", "text": teks}}
				}
			}
		}
		out = append(out, map[string]any{"role": peran, "content": isi})
	}
	return out
}

// jawab meminta jawaban dan melaporkan tiap potongannya. Hasilnya true kalau jawabannya mencapai batas panjang.
func (p *Panel) jawab(ctx context.Context, x *PluginTerpasang, o *Obrolan, lapor func(tahap, tambah string)) (bool, error) {
	b, err := json.Marshal(map[string]any{"model": modelObrolan, "stream": true, "max_tokens": maksTokenAsisten, "return_progress": true,
		"chat_template_kwargs": map[string]any{"enable_thinking": false}, "messages": susunPesan(o.Pesan, petunjukPribadi(x), p.gambarObrolan)})
	if err != nil {
		return false, err
	}
	resp, err := p.tanyaMesin(ctx, x, "/v1/chat/completions", "application/json", bytes.NewReader(b))
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	return bacaAliran(resp.Body, lapor)
}

// siapkanMesin memuat model obrolan ke RAM dan membacakan petunjuknya lebih dulu. Keduanya memakan sekitar 35 detik,
// jadi dikerjakan selagi pengguna membaca atau mengetik. Pesan yang dikirim di tengah persiapan antre di mesinnya.
func (p *Panel) siapkanMesin(ctx context.Context, x *PluginTerpasang) error {
	p.asisten.siapkan.Lock()
	defer p.asisten.siapkan.Unlock()
	if !p.asisten.perluSiap() {
		return nil
	}
	if p.demo {
		tidur(ctx, 1500*time.Millisecond)
	} else {
		if !p.modelSiap(x, cariModelAsisten(modelObrolan)) {
			return nil
		}
		b, err := json.Marshal(map[string]any{"model": modelObrolan, "max_tokens": 1, "chat_template_kwargs": map[string]any{"enable_thinking": false},
			"messages": susunPesan([]PesanObrolan{{Peran: "pengguna", Isi: "Halo"}}, petunjukPribadi(x), p.gambarObrolan)})
		if err != nil {
			return err
		}
		resp, err := p.tanyaMesin(ctx, x, "/v1/chat/completions", "application/json", bytes.NewReader(b))
		if err != nil {
			return err
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
	}
	p.asisten.dipakai(time.Now())
	return nil
}

func bacaAliran(r io.Reader, lapor func(tahap, tambah string)) (terpotong bool, err error) {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 16<<10), 1<<20)
	for s.Scan() {
		d, ok := strings.CutPrefix(s.Text(), "data:")
		if d = strings.TrimSpace(d); !ok || d == "" {
			continue
		}
		if d == "[DONE]" {
			return terpotong, nil
		}
		var j struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Progress struct {
				Total     int `json:"total"`
				Processed int `json:"processed"`
			} `json:"prompt_progress"`
			Error json.RawMessage `json:"error"`
		}
		if json.Unmarshal([]byte(d), &j) != nil {
			continue
		}
		if len(j.Error) > 0 {
			return false, galatMesin([]byte(d), 500)
		}
		if t := j.Progress.Total; t > 0 {
			lapor(fmt.Sprintf("Membaca pesan, %d%%", j.Progress.Processed*100/t), "")
		}
		if len(j.Choices) > 0 {
			terpotong = terpotong || j.Choices[0].FinishReason == "length"
			if c := j.Choices[0].Delta.Content; c != "" {
				lapor("Menulis jawaban", c)
			}
		}
	}
	if s.Err() != nil {
		return false, s.Err()
	}
	return false, galat(502, "mesin asisten berhenti di tengah jawaban. RAM STB mungkin tidak cukup")
}

// susunJawaban berjalan di latar sampai jawabannya selesai, walaupun browsernya ditutup.
func (p *Panel) susunJawaban(ctx context.Context, x *PluginTerpasang, o *Obrolan) {
	defer p.asisten.lepas()
	mulai := time.Now()
	var teks strings.Builder
	lapor := func(tahap, tambah string) {
		teks.WriteString(tambah)
		p.asisten.lapor(tahap, tambah)
	}
	f := p.jawab
	if p.demo {
		f = p.jawabContoh
	}
	terpotong, err := f(ctx, x, o, lapor)
	if err == nil {
		p.asisten.dipakai(time.Now())
	}
	m := PesanObrolan{Peran: "asisten", Isi: strings.TrimSpace(teks.String()), Waktu: time.Now(), Detik: int(time.Since(mulai).Seconds()), Terpotong: terpotong}
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		if m.Terpotong = true; m.Isi == "" {
			m.Galat = "Dihentikan sebelum sempat menjawab"
		}
	case ctx.Err() != nil:
		m.Terpotong, m.Galat = true, "Terlalu lama, dihentikan"
	case err != nil:
		m.Galat = err.Error()
	case m.Isi == "":
		m.Galat = "Model tidak memberi jawaban. Coba tanyakan dengan cara lain"
	}
	_, _ = p.tambahPesan(o.ID, m) // gagal kalau obrolannya dihapus sementara dijawab
}

// jawabContoh meniru jawaban di mode demo.
func (p *Panel) jawabContoh(ctx context.Context, x *PluginTerpasang, o *Obrolan, lapor func(tahap, tambah string)) (bool, error) {
	lapor("Membaca pesan, 50%", "")
	tidur(ctx, 1200*time.Millisecond)
	s := "Ini jawaban contoh, karena di mode demo tidak ada model yang berjalan. "
	if n := len(o.Pesan); n > 0 && o.Pesan[n-1].Gambar != "" {
		s += "Gambarnya sudah saya terima. "
	}
	for _, k := range strings.SplitAfter(s+"Di STB sungguhan, kata-katanya juga muncul sedikit demi sedikit seperti ini.", " ") {
		if tidur(ctx, 90*time.Millisecond); ctx.Err() != nil {
			return false, ctx.Err()
		}
		lapor("Menulis jawaban", k)
	}
	return false, nil
}

// kirimPesan menyimpan pesan pengguna lalu mulai menyusun jawabannya di latar.
func (p *Panel) kirimPesan(x *PluginTerpasang, id, isi, gambar string) (any, error) {
	if isi = strings.TrimSpace(isi); isi == "" && gambar == "" {
		return nil, galat(400, "tulis pesan atau lampirkan gambar dulu")
	}
	if !p.demo && !p.modelSiap(x, cariModelAsisten(modelObrolan)) {
		return nil, galat(409, "model obrolan belum diunduh. Unduh dulu di halaman Asisten")
	}
	var foto []byte
	if gambar != "" {
		var err error
		if foto, err = uraiGambar(gambar); err != nil {
			return nil, err
		}
	}
	kini := time.Now()
	var o *Obrolan
	if id == "" {
		if l, _ := filepath.Glob(filepath.Join(p.folderAsisten(), "*.json")); len(l) >= maksObrolan {
			return nil, galat(409, "sudah ada %d obrolan tersimpan. Hapus yang tidak dipakai dulu", maksObrolan)
		}
		judul := potong(strings.Join(strings.Fields(isi), " "), 48)
		if judul == "" {
			judul = "Gambar"
		}
		o = &Obrolan{ID: hex.EncodeToString(acak(6)), Judul: judul, Dibuat: kini}
	} else {
		var err error
		if o, err = p.bacaObrolan(id); err != nil {
			return nil, err
		}
		if len(o.Pesan) >= maksPesanObrolan {
			return nil, galat(409, "obrolan ini sudah %d pesan. Mulai obrolan baru", maksPesanObrolan)
		}
	}
	ctx, batal := context.WithTimeout(context.Background(), batasJawab)
	if err := p.asisten.pesan(o.ID, "Memuat model ke RAM", batal); err != nil {
		batal()
		return nil, err
	}
	m := PesanObrolan{Peran: "pengguna", Isi: isi, Waktu: kini}
	err := func() error {
		p.asisten.berkas.Lock()
		defer p.asisten.berkas.Unlock()
		if foto != nil {
			m.Gambar = o.ID + "-" + hex.EncodeToString(acak(4)) + ".jpg"
			if err := errorPertama(os.MkdirAll(p.folderAsisten(), 0o700), tulisUtuh(filepath.Join(p.folderAsisten(), m.Gambar), foto)); err != nil {
				return err
			}
		}
		if id != "" { // bisa berubah selama menunggu giliran
			var err error
			if o, err = p.bacaObrolan(id); err != nil {
				return err
			}
		}
		o.Pesan, o.Diubah = append(o.Pesan, m), kini
		return p.simpanObrolan(o)
	}()
	if err != nil {
		p.asisten.lepas()
		return nil, err
	}
	go p.susunJawaban(ctx, x, o)
	return map[string]any{"id": o.ID}, nil
}

func (p *Panel) hapusObrolan(id string) error {
	p.asisten.henti(id)
	p.asisten.berkas.Lock()
	defer p.asisten.berkas.Unlock()
	o, err := p.bacaObrolan(id)
	if err != nil {
		return err
	}
	for _, m := range o.Pesan {
		if m.Gambar != "" {
			_ = os.Remove(filepath.Join(p.folderAsisten(), filepath.Base(m.Gambar)))
		}
	}
	return os.Remove(filepath.Join(p.folderAsisten(), id+".json"))
}

// dengar mengubah rekaman menjadi teks dengan model suara di STB ini.
func (p *Panel) dengar(ctx context.Context, x *PluginTerpasang, wav []byte) (string, error) {
	p.asisten.dipakai(time.Time{}) // model suara menggantikan model obrolan di RAM
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	_ = w.WriteField("model", modelSuara)
	_ = w.WriteField("response_format", "json")
	f, err := w.CreateFormFile("file", "suara.wav")
	if err != nil {
		return "", err
	}
	_, _ = f.Write(wav)
	_ = w.Close()
	resp, err := p.tanyaMesin(ctx, x, "/v1/audio/transcriptions", w.FormDataContentType(), &b)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var j struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&j); err != nil {
		return "", galat(502, "jawaban mesin suara tidak terbaca")
	}
	return rapikanDengar(j.Text), nil
}

// rapikanDengar membuang keterangan bahasa yang ditulis model suara di depan hasilnya.
func rapikanDengar(s string) string {
	if _, sesudah, ada := strings.Cut(s, "<asr_text>"); ada {
		s = sesudah
	}
	return strings.TrimSpace(s)
}

// ---- operasi ----

func (p *Panel) lihatAsisten(x *PluginTerpasang) map[string]any {
	model := map[string]any{}
	for i := range daftarModelAsisten {
		m := &daftarModelAsisten[i]
		model[m.id] = map[string]any{"nama": m.nama, "ukuran": m.ukuran(), "siap": p.demo || p.modelSiap(x, m)}
	}
	return map[string]any{"id": x.Manifes.ID, "model": model, "suara_lokal": x.Setelan["suara"] == suaraLokal, "obrolan": p.daftarObrolan(), "jawaban": p.asisten.lihat()}
}

const suaraLokal = "di STB (lambat, sepenuhnya lokal)" // pilihan setelan suara di manifes

func (p *Panel) opsAsisten() []*Operasi {
	id := Param{Nama: "id", Jenis: "string", Ket: "ID obrolan dari asisten_lihat", Wajib: true, Pola: polaObrolan, PolaKet: "pakai ID dari asisten_lihat"}
	idKirim := id
	idKirim.Wajib, idKirim.Ket = false, "ID obrolan yang dilanjutkan. Kosong berarti obrolan baru"
	perlu := func(f func(ctx context.Context, x *PluginTerpasang, a Arg) (any, error)) func(context.Context, Arg) (any, error) {
		return func(ctx context.Context, a Arg) (any, error) {
			x := p.pluginAsisten()
			if x == nil {
				return nil, p.butuhHalaman(halamanAsisten)
			}
			return f(ctx, x, a)
		}
	}
	// Isi obrolan bersifat pribadi, jadi membacanya pun butuh izin kelola dan tidak ditawarkan lewat MCP.
	return []*Operasi{
		{ID: "asisten_lihat", Judul: "Keadaan Asisten Pribadi", Metode: "GET", Jalur: "/asisten", Izin: IzinKelola, Senyap: true,
			Ket:   "Daftar obrolan yang tersimpan, model yang sudah diunduh, dan jawaban yang sedang disusun.",
			Jalan: perlu(func(ctx context.Context, x *PluginTerpasang, a Arg) (any, error) { return p.lihatAsisten(x), nil })},
		{ID: "asisten_jawaban", Judul: "Jawaban yang sedang disusun", Metode: "GET", Jalur: "/asisten/jawaban", Izin: IzinKelola, Senyap: true,
			Ket:   "Jawaban asisten sejauh yang sudah ditulis. sibuk bernilai false kalau tidak ada yang sedang disusun; jawaban lengkapnya ada di asisten_obrolan.",
			Jalan: perlu(func(ctx context.Context, x *PluginTerpasang, a Arg) (any, error) { return p.asisten.lihat(), nil })},
		{ID: "asisten_obrolan", Judul: "Baca obrolan", Metode: "GET", Jalur: "/asisten/obrolan/{id}", Izin: IzinKelola, Senyap: true, Param: []Param{id},
			Ket: "Seluruh isi satu obrolan, termasuk gambarnya sebagai data URL.",
			Jalan: perlu(func(ctx context.Context, x *PluginTerpasang, a Arg) (any, error) {
				o, err := p.bacaObrolan(a.S("id"))
				if err != nil {
					return nil, err
				}
				for i := range o.Pesan {
					if g := o.Pesan[i].Gambar; g != "" {
						o.Pesan[i].Gambar = p.gambarObrolan(g)
					}
				}
				return o, nil
			})},
		{ID: "asisten_kirim", Judul: "Kirim pesan ke asisten", Metode: "POST", Jalur: "/asisten/kirim", Izin: IzinKelola, Senyap: true,
			Param: []Param{idKirim, {Nama: "isi", Jenis: "teks", Ket: "Pesan untuk asisten", Maks: maksIsiPesan, Rahasia: true},
				{Nama: "gambar", Jenis: "teks", Ket: "Satu gambar JPEG sebagai data URL", Maks: maksGambarObrolan*4/3 + 64, Rahasia: true}},
			Ket: "Menyimpan pesan lalu mulai menyusun jawabannya dengan model di STB ini. Jawabannya dibaca lewat asisten_jawaban. Selama menjawab, asisten memakai 3 dari 4 inti CPU dan sekitar 850 MB RAM.",
			Jalan: perlu(func(ctx context.Context, x *PluginTerpasang, a Arg) (any, error) {
				return p.kirimPesan(x, a.S("id"), a.S("isi"), a.S("gambar"))
			})},
		{ID: "asisten_siapkan", Judul: "Siapkan model obrolan", Metode: "POST", Jalur: "/asisten/siapkan", Izin: IzinKelola, Senyap: true,
			Ket: "Memuat model obrolan ke RAM lebih dulu supaya jawaban pertama cepat, sekitar setengah menit. Tidak melakukan apa-apa kalau modelnya sudah siap.",
			Jalan: perlu(func(ctx context.Context, x *PluginTerpasang, a Arg) (any, error) {
				ctx, batal := context.WithTimeout(ctx, 3*time.Minute)
				defer batal()
				return map[string]any{"siap": true}, p.siapkanMesin(ctx, x)
			})},
		{ID: "asisten_henti", Judul: "Hentikan jawaban asisten", Metode: "POST", Jalur: "/asisten/henti", Izin: IzinKelola, Senyap: true,
			Ket: "Menghentikan jawaban yang sedang disusun. Yang sudah tertulis tetap disimpan.",
			Jalan: perlu(func(ctx context.Context, x *PluginTerpasang, a Arg) (any, error) {
				if !p.asisten.henti("") {
					return beres("Tidak ada yang sedang dikerjakan"), nil
				}
				return beres("Dihentikan"), nil
			})},
		{ID: "asisten_dengar", Judul: "Ubah rekaman menjadi teks", Metode: "POST", Jalur: "/asisten/dengar", Izin: IzinKelola, Senyap: true,
			Param: []Param{{Nama: "suara", Jenis: "teks", Ket: "Rekaman WAV 16 kHz mono sebagai base64, paling lama sekitar 20 detik", Wajib: true, Maks: maksSuara*4/3 + 64, Rahasia: true}},
			Ket:   "Mengubah rekaman suara menjadi teks dengan model suara di STB ini. Berjalan sebagai tugas, dan bisa memakan dua menit karena modelnya harus dimuat dulu.",
			Jalan: perlu(func(ctx context.Context, x *PluginTerpasang, a Arg) (any, error) {
				wav, err := base64.StdEncoding.DecodeString(a.S("suara"))
				if err != nil || len(wav) < 44 || string(wav[:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
					return nil, galat(400, "rekaman harus berupa WAV dalam base64")
				}
				if !p.demo && !p.modelSiap(x, cariModelAsisten(modelSuara)) {
					return nil, galat(409, "model suara belum diunduh. Unduh dulu di halaman Asisten")
				}
				kerja, batal := context.WithTimeout(context.Background(), batasJawab)
				if err := p.asisten.pesan("", "Mendengarkan rekaman", batal); err != nil {
					batal()
					return nil, err
				}
				t, err := p.tugas.Mulai("Mendengarkan rekaman", batasJawab, func(_ context.Context, lapor func(string)) (any, error) {
					defer p.asisten.lepas()
					lapor("Mendengarkan rekaman")
					if p.demo {
						tidur(kerja, time.Second)
						return map[string]any{"teks": "Ini teks contoh dari rekaman"}, nil
					}
					s, err := p.dengar(kerja, x, wav)
					if errors.Is(kerja.Err(), context.Canceled) {
						return nil, galat(409, "dihentikan")
					}
					if err != nil {
						return nil, err
					}
					return map[string]any{"teks": s}, nil
				})
				if err != nil {
					p.asisten.lepas()
					return nil, err
				}
				return t, nil
			})},
		{ID: "asisten_unduh", Judul: "Unduh model asisten", Metode: "POST", Jalur: "/asisten/unduh", Izin: IzinKelola,
			Param: []Param{{Nama: "model", Jenis: "string", Ket: "obrolan: untuk mengobrol dan membaca gambar (712 MB). suara: untuk mengubah suara menjadi teks di STB (1 GB)", Wajib: true, Pilihan: []string{modelObrolan, modelSuara}}},
			Ket:   "Mengunduh model dari Hugging Face dan memeriksa sidiknya. Unduhan yang terputus dilanjutkan. Berjalan sebagai tugas.",
			Jalan: perlu(func(ctx context.Context, x *PluginTerpasang, a Arg) (any, error) {
				m := cariModelAsisten(a.S("model"))
				return p.tugasPlugin("Mengunduh model "+m.nama, x.Manifes.ID, func(ctx context.Context, lapor func(string)) (any, error) {
					if p.demo {
						return beres("Di mode demo tidak ada model yang diunduh"), nil
					}
					return p.unduhModel(ctx, x, m, lapor)
				})
			})},
		{ID: "asisten_judul", Judul: "Ganti judul obrolan", Metode: "PUT", Jalur: "/asisten/obrolan/{id}", Izin: IzinKelola, Senyap: true,
			Param: []Param{id, {Nama: "judul", Jenis: "string", Ket: "Judul baru", Wajib: true, Maks: 80, Rahasia: true}},
			Ket:   "Mengganti judul satu obrolan.",
			Jalan: perlu(func(ctx context.Context, x *PluginTerpasang, a Arg) (any, error) {
				p.asisten.berkas.Lock()
				defer p.asisten.berkas.Unlock()
				o, err := p.bacaObrolan(a.S("id"))
				if err != nil {
					return nil, err
				}
				o.Judul = a.S("judul")
				return beres("Judul obrolan diganti"), p.simpanObrolan(o)
			})},
		{ID: "asisten_hapus", Judul: "Hapus obrolan", Metode: "DELETE", Jalur: "/asisten/obrolan/{id}", Izin: IzinPenuh, Param: []Param{id},
			Ket: "Menghapus satu obrolan beserta gambarnya selamanya.",
			Jalan: perlu(func(ctx context.Context, x *PluginTerpasang, a Arg) (any, error) {
				return beres("Obrolan dihapus"), p.hapusObrolan(a.S("id"))
			})},
	}
}
