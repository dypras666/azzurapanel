package main

// tsMuxer membungkus H.264 dan AAC menjadi MPEG-TS, sama dengan rekaman aplikasi TV. TS dipilih karena berkasnya tetap
// bisa diputar walau terpotong saat listrik mati.
type tsMuxer struct {
	out      []byte
	hitung   [4]byte
	pes      []byte
	adts     []byte // kepala ADTS, kosong kalau tanpa suara
	jamSuara int
}

const (
	pidPMT   = 0x1000
	pidVideo = 0x100
	pidAudio = 0x101
	tundaPTS = 63_000 // jarak PCR ke PTS: waktu untuk pemutar menyiapkan gambar
)

// CRC MPEG memakai polinom IEEE dengan urutan bit terbalik, yang tidak ada di pustaka Go.
var tabelCRC = func() (t [256]uint32) {
	for i := range t {
		c := uint32(i) << 24
		for range 8 {
			if c&(1<<31) != 0 {
				c = c<<1 ^ 0x04C11DB7
			} else {
				c <<= 1
			}
		}
		t[i] = c
	}
	return t
}()

func crcMPEG(b []byte) uint32 {
	c := ^uint32(0)
	for _, x := range b {
		c = c<<8 ^ tabelCRC[byte(c>>24)^x]
	}
	return c
}

// suara menyiapkan kepala ADTS dari AudioSpecificConfig.
func (m *tsMuxer) suara(asc []byte, jam int) {
	m.adts, m.jamSuara = nil, jam
	if len(asc) < 2 {
		return
	}
	profil, frek, kanal := int(asc[0]>>3)-1, asc[0]&7<<1|asc[1]>>7, asc[1]>>3&0x0F
	if profil < 0 || profil > 3 {
		return
	}
	m.adts = []byte{0xFF, 0xF1, byte(profil)<<6 | frek<<2 | kanal>>2, kanal & 3 << 6, 0, 0x1F, 0xFC}
}

func (m *tsMuxer) kepala(pid int, ke int, awal, adaptasi bool) {
	b := [4]byte{0x47, byte(pid >> 8), byte(pid), 0x10 | m.hitung[ke]&0x0F}
	if awal {
		b[1] |= 0x40
	}
	if adaptasi {
		b[3] |= 0x20
	}
	m.hitung[ke]++
	m.out = append(m.out, b[:]...)
}

func (m *tsMuxer) bagian(pid, ke int, isi []byte) {
	ujung := len(m.out) + 188
	m.kepala(pid, ke, true, false)
	m.out = append(m.out, 0)
	m.out = append(m.out, isi...)
	c := crcMPEG(isi)
	m.out = append(m.out, byte(c>>24), byte(c>>16), byte(c>>8), byte(c))
	for len(m.out) < ujung {
		m.out = append(m.out, 0xFF)
	}
}

// tabel menulis PAT dan PMT. Ditaruh di depan tiap gambar kunci supaya pemutar bisa mulai dari mana saja.
func (m *tsMuxer) tabel() {
	m.bagian(0, 0, []byte{0, 0xB0, 0x0D, 0, 1, 0xC1, 0, 0, 0, 1, 0xE0 | pidPMT>>8, pidPMT & 0xFF})
	p := []byte{2, 0xB0, 18, 0, 1, 0xC1, 0, 0, 0xE0 | pidVideo>>8, pidVideo & 0xFF, 0xF0, 0, 0x1B, 0xE0 | pidVideo>>8, pidVideo & 0xFF, 0xF0, 0}
	if m.adts != nil {
		p[2] = 23
		p = append(p, 0x0F, 0xE0|pidAudio>>8, pidAudio&0xFF, 0xF0, 0)
	}
	m.bagian(pidPMT, 1, p)
}

func (m *tsMuxer) gambar(isi []byte, pts int64, kunci bool) {
	m.tulisPES(pidVideo, 2, 0xE0, pts, []byte{0, 0, 0, 1, 9, 0xF0}, isi, true, kunci)
}

func (m *tsMuxer) bunyi(isi []byte, pts int64) {
	n := len(isi) + 7
	m.adts[3] = m.adts[3]&0xC0 | byte(n>>11)
	m.adts[4] = byte(n >> 3)
	m.adts[5] = byte(n&7)<<5 | 0x1F
	m.tulisPES(pidAudio, 3, 0xC0, pts, m.adts, isi, false, false)
}

func (m *tsMuxer) tulisPES(pid, ke int, aliran byte, pts int64, awalan, isi []byte, denganPCR, kunci bool) {
	n := 8 + len(awalan) + len(isi)
	if n > 0xFFFF {
		n = 0 // "tidak dibatasi", hanya sah untuk gambar
	}
	m.pes = append(m.pes[:0], 0, 0, 1, aliran, byte(n>>8), byte(n), 0x80, 0x80, 5,
		0x21|byte(pts>>29)&0x0E, byte(pts>>22), byte(pts>>14)|1, byte(pts>>7), byte(pts<<1)|1)
	m.pes = append(append(m.pes, awalan...), isi...)
	for sisa, awal := m.pes, true; len(sisa) > 0; awal = false {
		ujung, adaptasi := len(m.out)+188, 0
		if awal && denganPCR {
			adaptasi = 8
		}
		if len(sisa) < 184-adaptasi {
			adaptasi = 184 - len(sisa)
		}
		m.kepala(pid, ke, awal, adaptasi > 0)
		if adaptasi > 0 {
			m.out = append(m.out, byte(adaptasi-1))
		}
		if adaptasi > 1 {
			tanda := byte(0)
			if awal && denganPCR {
				if tanda = 0x10; kunci {
					tanda |= 0x40
				}
			}
			if m.out = append(m.out, tanda); tanda != 0 {
				pcr := pts - tundaPTS
				m.out = append(m.out, byte(pcr>>25), byte(pcr>>17), byte(pcr>>9), byte(pcr>>1), byte(pcr&1)<<7|0x7E, 0)
			}
			for len(m.out) < ujung-184+adaptasi {
				m.out = append(m.out, 0xFF)
			}
		}
		k := ujung - len(m.out)
		m.out = append(m.out, sisa[:k]...)
		sisa = sisa[k:]
	}
}
