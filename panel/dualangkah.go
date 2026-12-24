package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Verifikasi dua langkah: selain sandi, masuk butuh kode enam angka dari aplikasi autentikator di HP (TOTP, RFC 6238).
// Kode cadangan dipakai kalau HP-nya hilang. Token API tidak terpengaruh.

const (
	langkahTOTP    = 30 // detik
	jumlahCadangan = 8
	hurufCadangan  = "abcdefghjkmnpqrstuvwxyz23456789" // tanpa yang mudah tertukar (0/o, 1/l/i)
)

// DuaLangkah ada di data panel selama verifikasi dua langkah menyala.
type DuaLangkah struct {
	Rahasia  string    `json:"rahasia"`            // base32; disimpan apa adanya karena dipakai menghitung kode
	Terakhir int64     `json:"terakhir,omitempty"` // langkah waktu kode terakhir yang diterima, supaya satu kode tidak dipakai dua kali
	Cadangan []string  `json:"cadangan"`           // hash kode cadangan yang belum dipakai
	Dibuat   time.Time `json:"dibuat"`
}

var base32Polos = base32.StdEncoding.WithPadding(base32.NoPadding)

// kodeTOTP menghitung kode enam angka untuk satu langkah waktu (HMAC-SHA1, seperti yang dipakai aplikasi autentikator).
func kodeTOTP(kunci []byte, langkah int64) string {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], uint64(langkah))
	m := hmac.New(sha1.New, kunci)
	m.Write(b[:])
	s := m.Sum(nil)
	o := s[len(s)-1] & 15
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(s[o:o+4])&0x7fffffff)%1_000_000)
}

func kunciTOTP(rahasia string) ([]byte, error) {
	k, err := base32Polos.DecodeString(strings.ToUpper(strings.TrimRight(rahasia, "=")))
	if err != nil || len(k) != 20 {
		return nil, galat(400, "kunci verifikasi tidak sah, ulangi dari awal")
	}
	return k, nil
}

// cocokTOTP menerima kode langkah ini, sebelumnya, dan sesudahnya, karena jam HP dan STB bisa selisih sedikit.
// Langkah yang sudah pernah dipakai (sampai dengan terakhir) ditolak.
func cocokTOTP(rahasia, kode string, kini time.Time, terakhir int64) (int64, bool) {
	k, err := kunciTOTP(rahasia)
	if err != nil || len(kode) != 6 {
		return 0, false
	}
	cocok, dasar := int64(0), kini.Unix()/langkahTOTP
	for l := dasar - 1; l <= dasar+1; l++ {
		if subtle.ConstantTimeCompare([]byte(kodeTOTP(k, l)), []byte(kode)) == 1 && l > terakhir {
			cocok = l
		}
	}
	return cocok, cocok != 0
}

// rapikanKode membuang spasi dan tanda hubung yang ikut terketik atau tersalin.
func rapikanKode(s string) string {
	return strings.ToLower(strings.NewReplacer(" ", "", "-", "", "\t", "").Replace(s))
}

// kodeCadanganBaru memberi kode untuk ditampilkan sekali dan hash-nya untuk disimpan.
func kodeCadanganBaru() (tampil, hash []string) {
	for i := 0; i < jumlahCadangan; i++ {
		var s strings.Builder
		for j := 0; j < 10; j++ {
			x, err := rand.Int(rand.Reader, big.NewInt(int64(len(hurufCadangan))))
			if err != nil {
				panic(err)
			}
			s.WriteByte(hurufCadangan[x.Int64()])
		}
		k := s.String()
		tampil, hash = append(tampil, k[:5]+"-"+k[5:]), append(hash, hashKunci(k))
	}
	return tampil, hash
}

var errKodeSalah = errors.New("kode verifikasi salah")

// pakaiKode memeriksa kode dari aplikasi atau kode cadangan, lalu menandainya terpakai. Pemeriksaan dan penandaan
// dikerjakan sekaligus supaya dua permintaan bersamaan tidak bisa memakai kode yang sama.
func (p *Panel) pakaiKode(kode string) (cadangan bool, err error) {
	kode = rapikanKode(kode)
	err = p.simpan.Ubah(func(d *Data) error {
		dl := d.DuaLangkah
		if dl == nil {
			return nil
		}
		if l, ok := cocokTOTP(dl.Rahasia, kode, time.Now(), dl.Terakhir); ok {
			dl.Terakhir = l
			return nil
		}
		h := hashKunci(kode)
		for i, c := range dl.Cadangan {
			if len(kode) == 10 && subtle.ConstantTimeCompare([]byte(c), []byte(h)) == 1 {
				dl.Cadangan, cadangan = append(dl.Cadangan[:i:i], dl.Cadangan[i+1:]...), true
				return nil
			}
		}
		return errKodeSalah
	})
	return cadangan, err
}

func (p *Panel) siapkanDuaLangkah(w http.ResponseWriter, r *http.Request) error {
	if _, err := p.harusWeb(r); err != nil {
		return err
	}
	if p.simpan.Lihat().DuaLangkah != nil {
		return galat(409, "verifikasi dua langkah sudah menyala")
	}
	// Kuncinya belum disimpan: baru berlaku setelah satu kode darinya terbukti cocok.
	rahasia := base32Polos.EncodeToString(acak(20))
	alamat := "otpauth://totp/" + url.PathEscape("AzzuraPanel:"+potong(p.host, 40)) + "?secret=" + rahasia + "&issuer=AzzuraPanel"
	tulisJSON(w, 200, map[string]any{"rahasia": rahasia, "alamat": alamat})
	return nil
}

// sandiSekarang memeriksa sandi panel sebelum pengaturan masuk diubah.
func (p *Panel) sandiSekarang(r *http.Request, sandi string, lagi func() bool) error {
	h := p.simpan.Lihat().Sandi
	if sandi == "" || len(sandi) > 1000 {
		return galat(400, "isi sandi panelnya dulu")
	}
	salahSandi := false
	err := p.ujiSandi(r, func() bool {
		if h == nil || !h.cocok(sandi) {
			salahSandi = true
			return false
		}
		return lagi == nil || lagi()
	})
	if statusGalat(err) == 401 {
		if salahSandi {
			return galat(403, "sandi panel salah")
		}
		return galat(403, "kode verifikasi salah. Pastikan jam di HP tepat, lalu pakai kode yang baru muncul")
	}
	return err
}

func (p *Panel) nyalakanDuaLangkah(w http.ResponseWriter, r *http.Request) error {
	o, err := p.harusWeb(r)
	if err != nil {
		return err
	}
	isi, err := bacaIsian(w, r)
	if err != nil {
		return err
	}
	rahasia, kode := teksIsian(isi, "rahasia"), rapikanKode(teksIsian(isi, "kode"))
	if _, err := kunciTOTP(rahasia); err != nil {
		return err
	}
	if len(kode) != 6 {
		return galat(400, "isi 6 angka yang muncul di aplikasi autentikator")
	}
	if p.simpan.Lihat().DuaLangkah != nil {
		return galat(409, "verifikasi dua langkah sudah menyala")
	}
	var langkah int64
	if err := p.sandiSekarang(r, teksIsian(isi, "sandi"), func() (ok bool) {
		langkah, ok = cocokTOTP(rahasia, kode, time.Now(), 0)
		return ok
	}); err != nil {
		return err
	}
	tampil, hash := kodeCadanganBaru()
	err = p.simpan.Ubah(func(d *Data) error {
		if d.DuaLangkah != nil {
			return galat(409, "verifikasi dua langkah sudah menyala")
		}
		d.DuaLangkah = &DuaLangkah{Rahasia: strings.ToUpper(rahasia), Terakhir: langkah, Cadangan: hash, Dibuat: time.Now()}
		d.Sesi = sisaSesi(d.Sesi, func(s Sesi) bool { return s.Hash == o.sesi })
		return nil
	})
	p.tutupTerminal(func(sesi string) bool { return sesi != o.sesi })
	p.catat(Catatan{Pelaku: o.Nama, Lewat: "web", IP: o.IP, Aksi: "Nyalakan verifikasi dua langkah"}, err)
	if err != nil {
		return err
	}
	tulisJSON(w, 200, map[string]any{"pesan": "Verifikasi dua langkah menyala. Perangkat lain sudah dikeluarkan", "kode_cadangan": tampil})
	return nil
}

func (p *Panel) matikanDuaLangkah(w http.ResponseWriter, r *http.Request) error {
	o, err := p.harusWeb(r)
	if err != nil {
		return err
	}
	isi, err := bacaIsian(w, r)
	if err != nil {
		return err
	}
	if p.simpan.Lihat().DuaLangkah == nil {
		return galat(409, "verifikasi dua langkah memang tidak menyala")
	}
	if err := p.sandiSekarang(r, teksIsian(isi, "sandi"), nil); err != nil {
		return err
	}
	err = p.simpan.Ubah(func(d *Data) error { d.DuaLangkah = nil; return nil })
	p.catat(Catatan{Pelaku: o.Nama, Lewat: "web", IP: o.IP, Aksi: "Matikan verifikasi dua langkah"}, err)
	if err != nil {
		return err
	}
	tulisJSON(w, 200, beres("Verifikasi dua langkah dimatikan"))
	return nil
}

// gantiCadangan membuat kode cadangan baru. Yang lama langsung tidak berlaku.
func (p *Panel) gantiCadangan(w http.ResponseWriter, r *http.Request) error {
	o, err := p.harusWeb(r)
	if err != nil {
		return err
	}
	isi, err := bacaIsian(w, r)
	if err != nil {
		return err
	}
	if p.simpan.Lihat().DuaLangkah == nil {
		return galat(409, "nyalakan dulu verifikasi dua langkah")
	}
	if err := p.sandiSekarang(r, teksIsian(isi, "sandi"), nil); err != nil {
		return err
	}
	tampil, hash := kodeCadanganBaru()
	err = p.simpan.Ubah(func(d *Data) error {
		if d.DuaLangkah == nil {
			return galat(409, "nyalakan dulu verifikasi dua langkah")
		}
		d.DuaLangkah.Cadangan = hash
		return nil
	})
	p.catat(Catatan{Pelaku: o.Nama, Lewat: "web", IP: o.IP, Aksi: "Buat kode cadangan baru"}, err)
	if err != nil {
		return err
	}
	tulisJSON(w, 200, map[string]any{"pesan": "Kode cadangan baru dibuat. Yang lama tidak berlaku lagi", "kode_cadangan": tampil})
	return nil
}
