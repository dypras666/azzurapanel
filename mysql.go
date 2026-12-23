package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

// klienDB berbicara langsung dengan MariaDB lewat soket di STB, sebagai root sistem dan tanpa sandi.
// Menyalakan program "mariadb" untuk tiap pertanyaan butuh setengah detik lebih di STB, sedangkan ini hanya beberapa milidetik.
type klienDB struct {
	c   net.Conn
	r   *bufio.Reader
	seq byte
}

const (
	bisaSandiPanjang = 1 << 0
	bisaBendera      = 1 << 2
	bisaProtokol41   = 1 << 9
	bisaTransaksi    = 1 << 13
	bisaSandiAman    = 1 << 15
	bisaPluginMasuk  = 1 << 19
	maksPaketDB      = 1<<24 - 1
)

// galatSQL adalah penolakan dari MariaDB sendiri, misalnya tabel tidak ada.
type galatSQL struct {
	Kode  int
	Pesan string
}

func (g *galatSQL) Error() string { return fmt.Sprintf("MariaDB %d: %s", g.Kode, g.Pesan) }

func sambungDB(ctx context.Context, soket string) (*klienDB, error) {
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", soket)
	if err != nil {
		return nil, err
	}
	batas := time.Now().Add(time.Minute)
	if t, ada := ctx.Deadline(); ada {
		batas = t
	}
	_ = c.SetDeadline(batas)
	k := &klienDB{c: c, r: bufio.NewReaderSize(c, 16<<10)}
	if err := k.masuk(); err != nil {
		c.Close()
		return nil, err
	}
	return k, nil
}

func (k *klienDB) tutup() { k.c.Close() }

func (k *klienDB) baca() ([]byte, error) {
	var h [4]byte
	if _, err := io.ReadFull(k.r, h[:]); err != nil {
		return nil, err
	}
	n := int(h[0]) | int(h[1])<<8 | int(h[2])<<16
	if n == maksPaketDB {
		return nil, errors.New("jawaban MariaDB terlalu besar")
	}
	k.seq = h[3] + 1
	b := make([]byte, n)
	_, err := io.ReadFull(k.r, b)
	return b, err
}

func (k *klienDB) kirim(b []byte) error {
	if len(b) >= maksPaketDB {
		return errors.New("perintah SQL terlalu besar")
	}
	p := append([]byte{byte(len(b)), byte(len(b) >> 8), byte(len(b) >> 16), k.seq}, b...)
	k.seq++
	_, err := k.c.Write(p)
	return err
}

func (k *klienDB) masuk() error {
	b, err := k.baca()
	if err != nil {
		return err
	}
	if len(b) > 0 && b[0] == 0xff {
		return uraiGalatSQL(b, false)
	}
	if len(b) < 1 || b[0] != 10 {
		return errors.New("jawaban pembuka MariaDB tidak dikenal")
	}
	p := binary.LittleEndian.AppendUint32(nil, bisaSandiPanjang|bisaBendera|bisaProtokol41|bisaTransaksi|bisaSandiAman|bisaPluginMasuk)
	p = binary.LittleEndian.AppendUint32(p, 1<<24)
	p = append(p, 45) // utf8mb4_general_ci
	p = append(p, make([]byte, 23)...)
	p = append(p, "root\x00"...)
	p = append(p, 0) // tanpa sandi: MariaDB mengenali root dari pemilik proses di ujung soket
	p = append(p, "mysql_native_password\x00"...)
	if err := k.kirim(p); err != nil {
		return err
	}
	for {
		b, err := k.baca()
		if err != nil {
			return err
		}
		if len(b) == 0 {
			return errors.New("jawaban masuk MariaDB kosong")
		}
		switch b[0] {
		case 0x00:
			return nil
		case 0xff:
			return uraiGalatSQL(b, true)
		case 0xfe: // diminta memakai cara masuk lain, tetap dijawab tanpa sandi
			if err := k.kirim(nil); err != nil {
				return err
			}
		default:
			return errors.New("cara masuk MariaDB tidak dikenal")
		}
	}
}

func uraiGalatSQL(b []byte, adaStatus bool) error {
	if len(b) < 3 {
		return errors.New("MariaDB menolak tanpa penjelasan")
	}
	g := &galatSQL{Kode: int(b[1]) | int(b[2])<<8}
	if b = b[3:]; adaStatus && len(b) >= 6 && b[0] == '#' {
		b = b[6:]
	}
	g.Pesan = string(b)
	return g
}

// panjang membaca bilangan berukuran lentur. ok bernilai false kalau isinya NULL atau rusak.
func panjang(b []byte) (n uint64, sisa []byte, ok bool) {
	if len(b) == 0 {
		return 0, nil, false
	}
	lebar := 0
	switch b[0] {
	case 0xfb:
		return 0, b[1:], false
	case 0xfc:
		lebar = 2
	case 0xfd:
		lebar = 3
	case 0xfe:
		lebar = 8
	default:
		return uint64(b[0]), b[1:], true
	}
	if len(b) < 1+lebar {
		return 0, nil, false
	}
	for i := lebar; i > 0; i-- {
		n = n<<8 | uint64(b[i])
	}
	return n, b[1+lebar:], true
}

// tanya menjalankan satu perintah SQL. NULL dibaca sebagai teks kosong.
func (k *klienDB) tanya(q string) ([][]string, error) {
	k.seq = 0
	if err := k.kirim(append([]byte{3}, q...)); err != nil {
		return nil, err
	}
	b, err := k.baca()
	if err != nil {
		return nil, err
	}
	if len(b) == 0 {
		return nil, errors.New("jawaban MariaDB kosong")
	}
	switch b[0] {
	case 0x00:
		return nil, nil
	case 0xff:
		return nil, uraiGalatSQL(b, true)
	case 0xfb:
		return nil, errors.New("MariaDB meminta berkas dari panel, ditolak")
	}
	kolom, _, _ := panjang(b)
	akhir := func(b []byte) bool { return len(b) > 0 && len(b) < 9 && b[0] == 0xfe }
	for { // keterangan kolom tidak dipakai
		if b, err = k.baca(); err != nil {
			return nil, err
		}
		if akhir(b) {
			break
		}
	}
	baris := [][]string{}
	for {
		if b, err = k.baca(); err != nil {
			return nil, err
		}
		if akhir(b) {
			return baris, nil
		}
		if len(b) > 0 && b[0] == 0xff {
			return nil, uraiGalatSQL(b, true)
		}
		x := make([]string, kolom)
		for i := range x {
			n, sisa, ada := panjang(b)
			if !ada {
				b = sisa
				continue
			}
			if uint64(len(sisa)) < n {
				return nil, errors.New("jawaban MariaDB terpotong")
			}
			x[i], b = string(sisa[:n]), sisa[n:]
		}
		baris = append(baris, x)
	}
}
