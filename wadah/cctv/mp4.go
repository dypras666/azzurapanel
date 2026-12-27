package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

// mp4Muxer membungkus gambar dan suara kamera menjadi potongan fMP4, bentuk yang bisa diputar browser tanpa diolah ulang.
type mp4Muxer struct {
	mulai  func(codec string, awal []byte) error // sekali, sebelum potongan pertama
	potong func(isi []byte) error
	sesak  func(kunci bool) bool // true: penontonnya tertinggal, lewati sampai gambar kunci berikutnya

	asc     []byte
	jam     int
	dengar  bool // sudah ada suara yang datang
	tunda   bool
	sps     []byte
	urut    uint32
	lewati  bool
	gambar  []byte // menunggu gambar berikutnya, supaya lamanya diketahui
	kunci   bool
	ts      uint32
	waktu   int64
	suara   bool
	dasar   uint32
	geser   int64
	selesai int64 // akhir suara terakhir
}

func (m *mp4Muxer) siap(asc []byte, jam int) { m.asc, m.jam = asc, jam }

// pecahNAL memecah isi Annex-B. Kamera V380 menyelipkan beberapa NAL dalam satu paket, jadi start code dicari di mana saja.
func pecahNAL(b []byte) (l [][]byte) {
	for {
		i := bytes.Index(b, []byte{0, 0, 1})
		if i < 0 {
			return l
		}
		b = b[i+3:]
		n := bytes.Index(b, []byte{0, 0, 1})
		if n < 0 {
			n = len(b)
		}
		if x := bytes.TrimRight(b[:n], "\x00"); len(x) > 0 {
			l = append(l, x)
		}
	}
}

func (m *mp4Muxer) video(isi []byte, kunci bool, ts uint32) error {
	var sps, pps, sampel []byte
	for _, n := range pecahNAL(isi) {
		switch n[0] & 0x1F {
		case 7:
			sps = n
		case 8:
			pps = n
		case 1, 2, 3, 4, 5:
			sampel = append(binary.BigEndian.AppendUint32(sampel, uint32(len(n))), n...)
		}
	}
	if m.sps == nil {
		if !kunci || len(sps) < 4 || pps == nil {
			return nil
		}
		// Browser berhenti kalau dijanjikan suara yang tidak pernah datang, jadi suaranya ditunggu satu gambar kunci dulu.
		if len(m.asc) >= 2 && !m.dengar && !m.tunda {
			m.tunda = true
			return nil
		}
		if !m.dengar {
			m.asc = nil
		}
		lebar, tinggi, err := ukuranSPS(sps)
		if err != nil {
			return err
		}
		m.sps = bytes.Clone(sps)
		codec := fmt.Sprintf("avc1.%02x%02x%02x", sps[1], sps[2], sps[3])
		if m.asc != nil {
			codec += fmt.Sprintf(",mp4a.40.%d", m.asc[0]>>3)
		}
		if err := m.mulai(codec, mp4Awal(m.sps, pps, lebar, tinggi, m.asc, m.jam)); err != nil {
			return err
		}
	} else if sps != nil && !bytes.Equal(sps, m.sps) {
		return errors.New("kamera mengganti ukuran gambar")
	}
	if len(sampel) == 0 {
		return nil
	}
	if m.gambar != nil {
		lama := int64(int32(ts - m.ts))
		if lama <= 0 || lama > 5*90_000 {
			lama = 6000
		}
		if !m.lewati {
			if err := m.potong(m.fragmen(1, m.waktu, uint32(lama), m.kunci, m.gambar)); err != nil {
				return err
			}
		}
		m.waktu += lama
	}
	if m.sesak(kunci) {
		m.lewati = true
	} else if kunci {
		m.lewati = false
	}
	m.gambar, m.kunci, m.ts = sampel, kunci, ts
	return nil
}

func (m *mp4Muxer) audio(isi []byte, ts uint32) error {
	m.dengar = true
	if m.asc == nil || m.gambar == nil || m.jam == 0 {
		return nil
	}
	if !m.suara { // jam suara dan gambar tidak punya titik nol bersama
		m.suara, m.dasar, m.geser = true, ts, m.waktu*int64(m.jam)/90_000
	}
	t := m.geser + int64(int32(ts-m.dasar))
	if t < m.selesai {
		t = m.selesai
	}
	m.selesai = t + 1024
	if m.lewati {
		return nil
	}
	return m.potong(m.fragmen(2, t, 1024, true, isi))
}

func kotak(nama string, isi ...[]byte) []byte {
	n := 8
	for _, b := range isi {
		n += len(b)
	}
	out := append(binary.BigEndian.AppendUint32(make([]byte, 0, n), uint32(n)), nama...)
	for _, b := range isi {
		out = append(out, b...)
	}
	return out
}

func b32(l ...uint32) (out []byte) {
	for _, x := range l {
		out = binary.BigEndian.AppendUint32(out, x)
	}
	return out
}

func b16(l ...uint16) (out []byte) {
	for _, x := range l {
		out = binary.BigEndian.AppendUint16(out, x)
	}
	return out
}

var matriks = b32(0x10000, 0, 0, 0, 0x10000, 0, 0, 0, 0x40000000)

func mp4Awal(sps, pps []byte, lebar, tinggi int, asc []byte, jam int) []byte {
	jejak := func(id uint32, skala uint32, jenis string, kepala, contoh []byte, volume uint16, l, t int) []byte {
		return kotak("trak",
			kotak("tkhd", b32(3, 0, 0, id, 0, 0, 0, 0), b16(0, 0, volume, 0), matriks, b32(uint32(l)<<16, uint32(t)<<16)),
			kotak("mdia",
				kotak("mdhd", b32(0, 0, 0, skala, 0), b16(0x55C4, 0)),
				kotak("hdlr", b32(0, 0), []byte(jenis), b32(0, 0, 0), []byte{0}),
				kotak("minf", kepala, kotak("dinf", kotak("dref", b32(0, 1), kotak("url ", b32(1)))),
					kotak("stbl", kotak("stsd", b32(0, 1), contoh), kotak("stts", b32(0, 0)), kotak("stsc", b32(0, 0)), kotak("stsz", b32(0, 0, 0)), kotak("stco", b32(0, 0))))))
	}
	avcC := kotak("avcC", []byte{1, sps[1], sps[2], sps[3], 0xFF, 0xE1}, b16(uint16(len(sps))), sps, []byte{1}, b16(uint16(len(pps))), pps)
	avc1 := kotak("avc1", b32(0), b16(0, 1), make([]byte, 16), b16(uint16(lebar), uint16(tinggi)), b32(0x480000, 0x480000, 0), b16(1), make([]byte, 32), b16(24, 0xFFFF), avcC)
	isi := [][]byte{kotak("mvhd", b32(0, 0, 0, 1000, 0, 0x10000), b16(0x100, 0), b32(0, 0), matriks, make([]byte, 24), b32(3)),
		jejak(1, 90_000, "vide", kotak("vmhd", b32(1, 0, 0)), avc1, 0, lebar, tinggi)}
	lanjut := [][]byte{kotak("trex", b32(0, 1, 1, 0, 0, 0))}
	if asc != nil {
		esds := kotak("esds", b32(0), []byte{3, byte(23 + len(asc)), 0, 2, 0, 4, byte(15 + len(asc)), 0x40, 0x15, 0, 0, 0}, b32(0, 0), []byte{5, byte(len(asc))}, asc, []byte{6, 1, 2})
		mp4a := kotak("mp4a", b32(0), b16(0, 1), b32(0, 0), b16(max(1, uint16(asc[1]>>3&0x0F)), 16), b32(0), b32(uint32(jam)<<16), esds)
		isi = append(isi, jejak(2, uint32(jam), "soun", kotak("smhd", b32(0, 0)), mp4a, 0x100, 0, 0))
		lanjut = append(lanjut, kotak("trex", b32(0, 2, 1, 0, 0, 0)))
	}
	return append(kotak("ftyp", []byte("iso5"), b32(1), []byte("iso5iso6mp41")), kotak("moov", append(isi, kotak("mvex", lanjut...))...)...)
}

// fragmen membungkus satu gambar atau satu frame suara.
func (m *mp4Muxer) fragmen(jejak uint32, waktu int64, lama uint32, kunci bool, isi []byte) []byte {
	m.urut++
	tanda := uint32(0x01010000) // bergantung pada gambar lain
	if kunci {
		tanda = 0x02000000
	}
	buat := func(letak uint32) []byte {
		return kotak("moof", kotak("mfhd", b32(0, m.urut)),
			kotak("traf", kotak("tfhd", b32(0x020000, jejak)), kotak("tfdt", b32(1<<24, uint32(waktu>>32), uint32(waktu))),
				kotak("trun", b32(0x701, 1, letak, lama, uint32(len(isi)), tanda))))
	}
	return append(buat(uint32(len(buat(0))+8)), kotak("mdat", isi)...)
}

type bit struct {
	b []byte
	i int
}

func (r *bit) satu() int {
	if r.i/8 >= len(r.b) {
		r.i++
		return 0
	}
	x := int(r.b[r.i/8]>>(7-r.i%8)) & 1
	r.i++
	return x
}

func (r *bit) banyak(n int) (x int) {
	for range n {
		x = x<<1 | r.satu()
	}
	return x
}

func (r *bit) ue() int {
	n := 0
	for r.satu() == 0 && n < 32 {
		n++
	}
	return 1<<n - 1 + r.banyak(n)
}

func (r *bit) se() int {
	if x := r.ue(); x&1 == 1 {
		return (x + 1) / 2
	} else {
		return -x / 2
	}
}

// ukuranSPS membaca lebar dan tinggi gambar dari SPS H.264.
func ukuranSPS(sps []byte) (lebar, tinggi int, err error) {
	r := &bit{b: bytes.ReplaceAll(sps[1:], []byte{0, 0, 3}, []byte{0, 0})}
	profil := r.banyak(24) >> 16
	r.ue()
	warna, terpisah := 1, 0
	switch profil {
	case 100, 110, 122, 244, 44, 83, 86, 118, 128, 138, 139, 134, 135:
		if warna = r.ue(); warna == 3 {
			terpisah = r.satu()
		}
		r.ue()
		r.ue()
		r.satu()
		if r.satu() == 1 {
			for i := range map[bool]int{true: 12, false: 8}[warna == 3] {
				if r.satu() == 0 {
					continue
				}
				akhir, lanjut := 8, 8
				for range map[bool]int{true: 16, false: 64}[i < 6] {
					if lanjut != 0 {
						lanjut = (akhir + r.se() + 256) % 256
					}
					if lanjut != 0 {
						akhir = lanjut
					}
				}
			}
		}
	}
	r.ue()
	switch r.ue() {
	case 0:
		r.ue()
	case 1:
		r.satu()
		r.se()
		r.se()
		for range min(r.ue(), 255) {
			r.se()
		}
	}
	r.ue()
	r.satu()
	lebar, tinggi = (r.ue()+1)*16, r.ue()+1
	utuh := r.satu()
	tinggi *= 16 * (2 - utuh)
	if utuh == 0 {
		r.satu()
	}
	r.satu()
	if r.satu() == 1 {
		x, y := 1, 2-utuh
		if terpisah == 0 && (warna == 1 || warna == 2) {
			x = 2
		}
		if terpisah == 0 && warna == 1 {
			y *= 2
		}
		kiri, kanan, atas, bawah := r.ue(), r.ue(), r.ue(), r.ue()
		lebar, tinggi = lebar-x*(kiri+kanan), tinggi-y*(atas+bawah)
	}
	if r.i > 8*len(r.b) || lebar < 16 || tinggi < 16 || lebar > 8192 || tinggi > 8192 {
		return 0, 0, errors.New("ukuran gambar kamera tidak terbaca")
	}
	return lebar, tinggi, nil
}
