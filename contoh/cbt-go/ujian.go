package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maksPeserta = 10000
	jedaTulis   = 30 * time.Second // jawaban sementara ditulis borongan; perangkat peserta selalu punya salinan lengkapnya
	kelonggaran = 60               // detik setelah waktu habis, untuk jaringan yang tersendat
)

type Galat struct {
	Kode  int
	Pesan string
}

func (g *Galat) Error() string { return g.Pesan }

var errBelumMasuk = &Galat{401, "masuk dulu"}

// ---- naskah ----

type Soal struct {
	Tanya   string   `json:"tanya"`
	Pilihan []string `json:"pilihan"`
	Kunci   string   `json:"kunci,omitempty"`
}

type Naskah struct {
	Judul string `json:"judul"`
	Menit int    `json:"menit"`
	Soal  []Soal `json:"soal"`
	versi string
}

func BacaNaskah(b []byte) (*Naskah, error) {
	n := &Naskah{}
	if err := json.Unmarshal(b, n); err != nil {
		return nil, fmt.Errorf("soal.json tidak terbaca: %w", err)
	}
	if n.Menit < 1 || len(n.Soal) == 0 {
		return nil, fmt.Errorf("soal.json butuh menit dan paling sedikit satu soal")
	}
	for i, s := range n.Soal {
		if s.Tanya == "" || len(s.Pilihan) < 2 || len(s.Pilihan) > 6 || len(s.Kunci) != 1 || s.Kunci[0] < 'A' || int(s.Kunci[0]-'A') >= len(s.Pilihan) {
			return nil, fmt.Errorf("soal nomor %d belum lengkap: butuh tanya, 2 sampai 6 pilihan, dan kunci berupa huruf", i+1)
		}
	}
	isi, _ := json.Marshal(n.Soal)
	h := sha256.Sum256(isi)
	n.versi = hex.EncodeToString(h[:4])
	return n, nil
}

func (n *Naskah) TanpaKunci() []byte {
	k := Naskah{Judul: n.Judul, Menit: n.Menit}
	for _, s := range n.Soal {
		s.Kunci = ""
		k.Soal = append(k.Soal, s)
	}
	b, _ := json.Marshal(k)
	return b
}

// sah memeriksa lembar jawaban: satu huruf per soal, strip untuk yang kosong.
func (n *Naskah) sah(j string) bool {
	if len(j) != len(n.Soal) {
		return false
	}
	for i := range j {
		if j[i] != '-' && (j[i] < 'A' || int(j[i]-'A') >= len(n.Soal[i].Pilihan)) {
			return false
		}
	}
	return true
}

func (n *Naskah) benar(j string) (b int) {
	for i := range j {
		if j[i] == n.Soal[i].Kunci[0] {
			b++
		}
	}
	return
}

func (n *Naskah) nilai(benar int) int { return (benar*100 + len(n.Soal)/2) / len(n.Soal) }

// ---- ujian ----

type peserta struct {
	id, nomor, nama, kelas, jawab string
	mulai, selesai                int64 // detik unix; selesai nol berarti belum mengirim
	kotor                         bool  // ada jawaban yang belum masuk catatan
}

// baris adalah satu kejadian di berkas catatan.
type baris struct {
	J     string `json:"j"`
	Nomor string `json:"n"`
	ID    string `json:"id,omitempty"`
	Nama  string `json:"nama,omitempty"`
	Kelas string `json:"kelas,omitempty"`
	Jawab string `json:"a,omitempty"`
	Waktu int64  `json:"w,omitempty"`
}

type Ujian struct {
	Naskah *Naskah
	buku   *Buku
	mu     sync.Mutex
	nomor  map[string]*peserta
	id     map[string]*peserta
	kotor  []*peserta
	jam    func() int64
}

// BukaUjian memakai berkas catatan tersendiri untuk tiap naskah, jadi mengganti soal tidak merusak hasil yang lama.
func BukaUjian(folder string, n *Naskah) (*Ujian, error) {
	u := &Ujian{Naskah: n, nomor: map[string]*peserta{}, id: map[string]*peserta{}, jam: func() int64 { return time.Now().Unix() }}
	var err error
	u.buku, err = BukaBuku(filepath.Join(folder, "ujian-"+n.versi+".jsonl"), u.ulangi)
	return u, err
}

func (u *Ujian) ulangi(b []byte) {
	var k baris
	if json.Unmarshal(b, &k) != nil {
		return
	}
	p := u.nomor[k.Nomor]
	switch {
	case k.J == "masuk" && p == nil:
		p = &peserta{id: k.ID, nomor: k.Nomor, nama: k.Nama, kelas: k.Kelas, mulai: k.Waktu, jawab: strings.Repeat("-", len(u.Naskah.Soal))}
		u.nomor[k.Nomor], u.id[k.ID] = p, p
	case p == nil:
	case k.J == "pindah":
		delete(u.id, p.id)
		p.id = k.ID
		if k.ID != "" {
			u.id[k.ID] = p
		}
	case !u.Naskah.sah(k.Jawab):
	case k.J == "simpan":
		p.jawab = k.Jawab
	case k.J == "kirim":
		p.jawab, p.selesai = k.Jawab, k.Waktu
	}
}

func (u *Ujian) catat(k baris, tunggu bool) <-chan error {
	b, _ := json.Marshal(k)
	return u.buku.Tambah(append(b, '\n'), tunggu)
}

type Hasil struct {
	Benar  int `json:"benar"`
	Jumlah int `json:"jumlah"`
	Nilai  int `json:"nilai"`
}

type Keadaan struct {
	Judul string `json:"judul"`
	Nama  string `json:"nama"`
	Versi string `json:"versi"`
	Sisa  int64  `json:"sisa"` // detik
	Jawab string `json:"jawab"`
	Hasil *Hasil `json:"hasil,omitempty"`
}

func (u *Ujian) sisa(p *peserta) int64 {
	return max(0, p.mulai+int64(u.Naskah.Menit)*60-u.jam())
}

func (u *Ujian) hasil(p *peserta) *Hasil {
	b := u.Naskah.benar(p.jawab)
	return &Hasil{b, len(u.Naskah.Soal), u.Naskah.nilai(b)}
}

// Masuk boleh diulang dari perangkat yang sama. Waktu ujian dihitung server sejak masuk yang pertama.
func (u *Ujian) Masuk(id, nomor, nama, kelas string) (*Keadaan, error) {
	u.mu.Lock()
	p, lain := u.nomor[nomor], u.id[id]
	var tunggu <-chan error
	switch {
	case lain != nil && lain != p:
		u.mu.Unlock()
		return nil, &Galat{409, "perangkat ini sudah dipakai peserta lain"}
	case p != nil && p.id != "" && p.id != id:
		u.mu.Unlock()
		return nil, &Galat{409, "nomor ini sudah dipakai di perangkat lain. Minta pengawas melepasnya dulu"}
	case p == nil && len(u.nomor) >= maksPeserta:
		u.mu.Unlock()
		return nil, &Galat{503, "peserta sudah penuh"}
	case p == nil:
		p = &peserta{id: id, nomor: nomor, nama: nama, kelas: kelas, mulai: u.jam(), jawab: strings.Repeat("-", len(u.Naskah.Soal))}
		u.nomor[nomor], u.id[id] = p, p
		tunggu = u.catat(baris{J: "masuk", Nomor: nomor, ID: id, Nama: nama, Kelas: kelas, Waktu: p.mulai}, true)
	case p.id == "":
		p.id, u.id[id] = id, p
		tunggu = u.catat(baris{J: "pindah", Nomor: nomor, ID: id}, true)
	default:
		tunggu = u.buku.Tambah(nil, true) // bisa jadi yang pertama belum sempat tertulis
	}
	k := &Keadaan{Judul: u.Naskah.Judul, Nama: p.nama, Versi: u.Naskah.versi, Sisa: u.sisa(p), Jawab: p.jawab}
	if p.selesai > 0 {
		k.Hasil = u.hasil(p)
	}
	u.mu.Unlock()
	return k, <-tunggu
}

func (u *Ujian) Dikenal(id string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return id != "" && u.id[id] != nil
}

// Simpan hanya mengubah ingatan. Yang berubah ditulis borongan tiap jedaTulis, satu baris per peserta.
func (u *Ujian) Simpan(id, jawab string) error {
	if !u.Naskah.sah(jawab) {
		return &Galat{400, "lembar jawaban tidak cocok dengan soalnya"}
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	p := u.id[id]
	switch {
	case id == "" || p == nil:
		return errBelumMasuk
	case p.selesai > 0:
		return &Galat{409, "jawaban sudah dikirim"}
	case u.lewat(p):
		return &Galat{410, "waktu sudah habis"}
	case p.jawab == jawab:
		return nil
	}
	p.jawab = jawab
	if !p.kotor {
		p.kotor = true
		if u.kotor = append(u.kotor, p); len(u.kotor) == 1 {
			time.AfterFunc(jedaTulis, u.tuang)
		}
	}
	return nil
}

func (u *Ujian) lewat(p *peserta) bool {
	return u.jam() > p.mulai+int64(u.Naskah.Menit)*60+kelonggaran
}

func (u *Ujian) tuang() {
	u.mu.Lock()
	defer u.mu.Unlock()
	for _, p := range u.kotor {
		if p.kotor && p.selesai == 0 {
			u.catat(baris{J: "simpan", Nomor: p.nomor, Jawab: p.jawab}, false)
		}
		p.kotor = false
	}
	u.kotor = nil
	u.buku.Bangunkan()
}

// Kirim baru menjawab setelah hasilnya benar-benar ada di disk. Boleh diulang kalau balasannya hilang di jalan.
func (u *Ujian) Kirim(id, jawab string) (*Hasil, error) {
	if !u.Naskah.sah(jawab) {
		return nil, &Galat{400, "lembar jawaban tidak cocok dengan soalnya"}
	}
	u.mu.Lock()
	p := u.id[id]
	if id == "" || p == nil {
		u.mu.Unlock()
		return nil, errBelumMasuk
	}
	var tunggu <-chan error
	if p.selesai == 0 {
		if !u.lewat(p) { // kalau terlambat, yang dinilai adalah simpanan terakhir
			p.jawab = jawab
		}
		p.selesai = u.jam()
		tunggu = u.catat(baris{J: "kirim", Nomor: p.nomor, Jawab: p.jawab, Waktu: p.selesai}, true)
	} else {
		tunggu = u.buku.Tambah(nil, true)
	}
	h := u.hasil(p)
	u.mu.Unlock()
	return h, <-tunggu
}

func (u *Ujian) Lepas(nomor string) error {
	u.mu.Lock()
	p := u.nomor[nomor]
	if p == nil {
		u.mu.Unlock()
		return &Galat{404, "nomor itu belum masuk"}
	}
	delete(u.id, p.id)
	p.id = ""
	tunggu := u.catat(baris{J: "pindah", Nomor: nomor}, true)
	u.mu.Unlock()
	return <-tunggu
}

func (u *Ujian) Tutup() error {
	u.tuang()
	return u.buku.Tutup()
}

// ---- pantauan ----

type Baris struct {
	Nomor   string `json:"nomor"`
	Nama    string `json:"nama"`
	Kelas   string `json:"kelas"`
	Keadaan string `json:"keadaan"`
	Terisi  int    `json:"terisi"`
	Benar   int    `json:"benar"`
	Nilai   int    `json:"nilai"`
	Lepas   bool   `json:"lepas"`
}

type Pantauan struct {
	Judul       string  `json:"judul"`
	Soal        int     `json:"soal"`
	Peserta     int     `json:"peserta"`
	Mengerjakan int     `json:"mengerjakan"`
	Selesai     int     `json:"selesai"`
	Habis       int     `json:"habis"`
	RataNilai   float64 `json:"rata"`
	Cocok       int     `json:"cocok"`
	Daftar      []Baris `json:"daftar"`
}

func (u *Ujian) Semua() []Baris {
	u.mu.Lock()
	defer u.mu.Unlock()
	l := make([]Baris, 0, len(u.nomor))
	for _, p := range u.nomor {
		h := u.hasil(p)
		b := Baris{p.nomor, p.nama, p.kelas, "mengerjakan", len(p.jawab) - strings.Count(p.jawab, "-"), h.Benar, h.Nilai, p.id == ""}
		if p.selesai > 0 {
			b.Keadaan = "selesai"
		} else if u.sisa(p) == 0 {
			b.Keadaan = "waktu habis"
		}
		l = append(l, b)
	}
	return l
}

func (u *Ujian) Pantau(cari string) *Pantauan {
	k := &Pantauan{Judul: u.Naskah.Judul, Soal: len(u.Naskah.Soal), Daftar: []Baris{}}
	jumlah := 0
	for _, b := range u.Semua() {
		k.Peserta++
		switch b.Keadaan {
		case "selesai":
			k.Selesai++
			jumlah += b.Nilai
		case "mengerjakan":
			k.Mengerjakan++
		default:
			k.Habis++
		}
		if cari == "" || strings.Contains(strings.ToLower(b.Nomor+"\n"+b.Nama+"\n"+b.Kelas), cari) {
			k.Daftar = append(k.Daftar, b)
		}
	}
	if k.Selesai > 0 {
		k.RataNilai = float64(jumlah*10/k.Selesai) / 10
	}
	k.Cocok = len(k.Daftar)
	sort.Slice(k.Daftar, func(i, j int) bool { return k.Daftar[i].Nomor < k.Daftar[j].Nomor })
	k.Daftar = k.Daftar[:min(len(k.Daftar), 100)]
	return k
}

func barisUtuh(b []byte) int { return bytes.LastIndexByte(b, '\n') + 1 }
