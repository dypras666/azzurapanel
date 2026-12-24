package main

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// soketWeb adalah sisi server dari satu sambungan WebSocket (RFC 6455), secukupnya untuk halaman Terminal.
type soketWeb struct {
	c  net.Conn
	r  *bufio.Reader
	mu sync.Mutex // satu pengirim pada satu waktu
}

const (
	bingkaiTeks  = 1
	bingkaiData  = 2
	bingkaiTutup = 8
	bingkaiPing  = 9
	bingkaiPong  = 10

	maksBingkai     = 1 << 20 // satu tempelan besar masih muat
	batasDiamSoket  = 5 * time.Minute
	batasKirimSoket = 30 * time.Second
)

func punyaKata(h http.Header, kunci, kata string) bool {
	for _, v := range h.Values(kunci) {
		for _, x := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(x), kata) {
				return true
			}
		}
	}
	return false
}

// naikkanSoket mengubah permintaan HTTP menjadi WebSocket. Setelah berhasil, w tidak boleh dipakai lagi.
func naikkanSoket(w http.ResponseWriter, r *http.Request) (*soketWeb, error) {
	kunci := r.Header.Get("Sec-WebSocket-Key")
	if b, err := base64.StdEncoding.DecodeString(kunci); err != nil || len(b) != 16 || r.ProtoMajor != 1 || r.Header.Get("Sec-WebSocket-Version") != "13" ||
		!punyaKata(r.Header, "Connection", "upgrade") || !punyaKata(r.Header, "Upgrade", "websocket") {
		return nil, galat(400, "alamat ini hanya untuk WebSocket")
	}
	c, rw, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return nil, err
	}
	h := sha1.Sum([]byte(kunci + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	_ = c.SetDeadline(time.Now().Add(batasKirimSoket))
	if _, err := io.WriteString(c, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: "+base64.StdEncoding.EncodeToString(h[:])+"\r\n\r\n"); err != nil {
		c.Close()
		return nil, err
	}
	return &soketWeb{c: c, r: rw.Reader}, nil
}

func (s *soketWeb) kirim(jenis byte, isi []byte) error {
	b := make([]byte, 0, len(isi)+10)
	b = append(b, 0x80|jenis)
	switch n := len(isi); {
	case n < 126:
		b = append(b, byte(n))
	case n < 1<<16:
		b = binary.BigEndian.AppendUint16(append(b, 126), uint16(n))
	default:
		b = binary.BigEndian.AppendUint64(append(b, 127), uint64(n))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.c.SetWriteDeadline(time.Now().Add(batasKirimSoket))
	_, err := s.c.Write(append(b, isi...))
	return err
}

// tutup berpamitan lalu memutus sambungan. Aman dipanggil lebih dari sekali.
func (s *soketWeb) tutup() {
	_ = s.kirim(bingkaiTutup, []byte{3, 232}) // 1000: selesai dengan wajar
	s.c.Close()
}

var errBingkai = errors.New("bingkai WebSocket tidak sah")

// baca memberi satu pesan utuh berisi teks atau data. Ping dijawab di sini. Sambungan yang diam terlalu lama dianggap putus.
func (s *soketWeb) baca() (jenis byte, isi []byte, err error) {
	for {
		_ = s.c.SetReadDeadline(time.Now().Add(batasDiamSoket))
		var k [8]byte
		if _, err := io.ReadFull(s.r, k[:2]); err != nil {
			return 0, nil, err
		}
		akhir, op, n := k[0]&0x80 != 0, k[0]&0x0f, uint64(k[1]&0x7f)
		if k[0]&0x70 != 0 || k[1]&0x80 == 0 { // browser selalu menyamarkan kirimannya
			return 0, nil, errBingkai
		}
		switch n {
		case 126:
			if _, err := io.ReadFull(s.r, k[:2]); err != nil {
				return 0, nil, err
			}
			n = uint64(binary.BigEndian.Uint16(k[:2]))
		case 127:
			if _, err := io.ReadFull(s.r, k[:8]); err != nil {
				return 0, nil, err
			}
			n = binary.BigEndian.Uint64(k[:8])
		}
		if n > maksBingkai || uint64(len(isi))+n > maksBingkai || op >= 8 && (n > 125 || !akhir) {
			return 0, nil, errBingkai
		}
		var samar [4]byte
		if _, err := io.ReadFull(s.r, samar[:]); err != nil {
			return 0, nil, err
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(s.r, b); err != nil {
			return 0, nil, err
		}
		for i := range b {
			b[i] ^= samar[i&3]
		}
		switch {
		case op == bingkaiTutup:
			return 0, nil, io.EOF
		case op == bingkaiPing:
			if err := s.kirim(bingkaiPong, b); err != nil {
				return 0, nil, err
			}
			continue
		case op == bingkaiPong:
			continue
		case (op == bingkaiTeks || op == bingkaiData) && jenis == 0:
			jenis = op
		case op == 0 && jenis != 0: // lanjutan pesan yang dipotong browser
		default:
			return 0, nil, errBingkai
		}
		if isi = append(isi, b...); akhir {
			return jenis, isi, nil
		}
	}
}
