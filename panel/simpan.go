package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Data adalah seluruh isi yang disimpan panel, di berkas yang hanya bisa dibaca root. Sandi, token panel, dan sesi hanya
// tersimpan sebagai hash. Token Cloudflare dan kunci verifikasi dua langkah disimpan apa adanya, karena panel harus
// memakainya lagi.
type Data struct {
	Versi   int         `json:"versi"`
	Sandi   *HashSandi  `json:"sandi,omitempty"`
	Token   []Token     `json:"token"`
	Sesi    []Sesi      `json:"sesi"`
	Setelan Setelan     `json:"setelan"`
	MariaDB []SpekMaria `json:"mariadb,omitempty"` // server tambahan di samping server utama
	// Sandi replikasi tiap server MariaDB yang replikasinya terbuka. Disimpan apa adanya, karena dipakai lagi saat menambah replika.
	ReplikasiMaria map[string]string `json:"replikasi_maria,omitempty"`
	Lokasi         []Lokasi          `json:"lokasi,omitempty"`  // disk USB dan NAS untuk data database
	Panduan        bool              `json:"panduan,omitempty"` // wizard penyiapan belum diselesaikan

	DuaLangkah *DuaLangkah       `json:"dua_langkah,omitempty"` // masuk butuh kode dari aplikasi autentikator
	Cloudflare *AkunCloudflare   `json:"cloudflare,omitempty"`
	Cepat      *AlamatPublik     `json:"cepat,omitempty"` // alamat sementara yang sedang terbuka
	SSL        []SertifikatLokal `json:"ssl,omitempty"`
	ModulMati  []string          `json:"modul_mati,omitempty"`  // bagian panel yang dimatikan pemilik STB
	ModulNyala []string          `json:"modul_nyala,omitempty"` // bagian pilihan yang dinyalakan
	Firewall   *SetelanFirewall  `json:"firewall,omitempty"`
	WAF        *SetelanWAF       `json:"waf,omitempty"`
	Wifi       *SetelanWifi      `json:"wifi,omitempty"`
}

// Setelan bisa diubah dari halaman Pengaturan.
type Setelan struct {
	CadanganAktif    bool     `json:"cadangan_aktif"`
	CadanganJam      int      `json:"cadangan_jam"`
	CadanganSimpan   int      `json:"cadangan_simpan"`
	CadanganTerakhir string   `json:"cadangan_terakhir"` // tanggal terakhir cadangan otomatis berjalan
	HostTambahan     []string `json:"host_tambahan"`
	TanpaPerbarui    bool     `json:"tanpa_perbarui,omitempty"` // pembaruan panel otomatis dimatikan
}

// Simpanan menjaga berkas data tetap utuh: tiap perubahan ditulis ke berkas baru, lalu menggantikan yang lama.
type Simpanan struct {
	mu   sync.RWMutex
	path string
	d    Data
}

func bukaSimpanan(folder string) (*Simpanan, error) {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, err
	}
	s := &Simpanan{path: filepath.Join(folder, "panel.json")}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.d = Data{Versi: 1, Setelan: Setelan{CadanganAktif: true, CadanganJam: 3, CadanganSimpan: 7}}
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	// Berkas rusak tidak boleh dianggap kosong, karena itu akan membuka lagi halaman pembuatan sandi.
	if err := json.Unmarshal(b, &s.d); err != nil {
		return nil, fmt.Errorf("berkas %s rusak: %w", s.path, err)
	}
	return s, nil
}

// Lihat memberi salinan data. Isinya tidak boleh diubah lewat salinan ini.
func (s *Simpanan) Lihat() Data {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.d
}

// Ubah menjalankan f pada salinan, menyimpannya, lalu memakainya. Kalau gagal, data lama tetap berlaku.
func (s *Simpanan) Ubah(f func(*Data) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := json.Marshal(s.d)
	if err != nil {
		return err
	}
	var baru Data
	if err := json.Unmarshal(b, &baru); err != nil {
		return err
	}
	if err := f(&baru); err != nil {
		return err
	}
	if b, err = json.MarshalIndent(baru, "", " "); err != nil {
		return err
	}
	if err := tulisUtuh(s.path, b); err != nil {
		return fmt.Errorf("gagal menyimpan data panel: %w", err)
	}
	s.d = baru
	return nil
}

func tulisUtuh(path string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".baru-*") // hanya bisa dibaca pemiliknya (0600)
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = io.Copy(f, bytes.NewReader(b)); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Catatan adalah satu baris di halaman Riwayat.
type Catatan struct {
	Waktu  time.Time `json:"waktu"`
	Pelaku string    `json:"pelaku"`
	Lewat  string    `json:"lewat"` // web, api, mcp, otomatis
	IP     string    `json:"ip,omitempty"`
	Aksi   string    `json:"aksi"`
	Isian  string    `json:"isian,omitempty"`
	Hasil  string    `json:"hasil"` // berhasil atau gagal
	Alasan string    `json:"alasan,omitempty"`
}

// Riwayat menyimpan aksi terakhir di memori dan di satu berkas kecil.
type Riwayat struct {
	mu   sync.Mutex
	path string
	isi  []Catatan
}

const maksRiwayat = 300

func bukaRiwayat(folder string) *Riwayat {
	r := &Riwayat{path: filepath.Join(folder, "riwayat.jsonl")}
	b, err := os.ReadFile(r.path)
	if err != nil {
		return r
	}
	for _, l := range bytes.Split(b, []byte("\n")) {
		var c Catatan
		if len(l) > 0 && json.Unmarshal(l, &c) == nil {
			r.isi = append(r.isi, c)
		}
	}
	r.potong()
	return r
}

func (r *Riwayat) potong() {
	if n := len(r.isi) - maksRiwayat; n > 0 {
		r.isi = append([]Catatan(nil), r.isi[n:]...)
	}
}

func (r *Riwayat) Tambah(c Catatan) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c.Waktu = time.Now()
	r.isi = append(r.isi, c)
	r.potong()
	b, err := json.Marshal(c)
	if err != nil {
		return
	}
	// Berkas ditulis ulang hanya saat sudah besar, supaya microSD tidak cepat aus.
	if st, err := os.Stat(r.path); err == nil && st.Size() > 256<<10 {
		var buf bytes.Buffer
		for _, x := range r.isi {
			if y, err := json.Marshal(x); err == nil {
				buf.Write(append(y, '\n'))
			}
		}
		_ = tulisUtuh(r.path, buf.Bytes())
		return
	}
	f, err := os.OpenFile(r.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(b, '\n'))
}

// Terbaru memberi n catatan terakhir, yang paling baru di depan.
func (r *Riwayat) Terbaru(n int) []Catatan {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []Catatan{}
	for i := len(r.isi) - 1; i >= 0 && len(out) < n; i-- {
		out = append(out, r.isi[i])
	}
	return out
}
