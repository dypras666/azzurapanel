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
	"net/url"
	"strings"
	"sync"
	"time"
)

// ws adalah sisi server WebSocket (RFC 6455) sebatas yang dipakai halaman ini: pesan pendek dari browser, tanpa kompresi.
type ws struct {
	c     net.Conn
	r     *bufio.Reader
	mu    sync.Mutex
	tutup bool // salam penutup sudah dikirim, setelah itu tidak boleh ada kiriman lagi
}

const (
	wsTeks  = 1
	wsBiner = 2
	wsTutup = 8
	wsPing  = 9
	wsPong  = 10

	maksPesan = 64 << 10
	lamaWS    = 60 * time.Second // browser menjawab ping tiap 20 detik, lebih lama dari ini berarti sudah pergi
)

func terimaWS(w http.ResponseWriter, q *http.Request) (*ws, error) {
	kunci := q.Header.Get("Sec-WebSocket-Key")
	if !strings.EqualFold(q.Header.Get("Upgrade"), "websocket") || !strings.Contains(strings.ToLower(q.Header.Get("Connection")), "upgrade") || q.Header.Get("Sec-WebSocket-Version") != "13" || kunci == "" {
		tolak(w, 400, "halaman ini harus dibuka dari browser")
		return nil, errors.New("bukan WebSocket")
	}
	// Browser mengirim kue juga untuk WebSocket dari situs lain, jadi asalnya harus halaman ini sendiri.
	if u, err := url.Parse(q.Header.Get("Origin")); err != nil || u.Host == "" || !strings.EqualFold(u.Host, q.Host) {
		tolak(w, 403, "dibuka dari situs lain")
		return nil, errors.New("asal lain")
	}
	c, rw, err := http.NewResponseController(w).Hijack()
	if err != nil {
		tolak(w, 500, err.Error())
		return nil, err
	}
	_ = c.SetDeadline(time.Now().Add(lamaWS))
	h := sha1.Sum([]byte(kunci + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	_, err = io.WriteString(c, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: "+base64.StdEncoding.EncodeToString(h[:])+"\r\n\r\n")
	if err != nil {
		c.Close()
		return nil, err
	}
	return &ws{c: c, r: rw.Reader}, nil
}

func (s *ws) kirim(jenis byte, isi []byte) error {
	b := []byte{0x80 | jenis}
	switch n := len(isi); {
	case n < 126:
		b = append(b, byte(n))
	case n <= 0xFFFF:
		b = binary.BigEndian.AppendUint16(append(b, 126), uint16(n))
	default:
		b = binary.BigEndian.AppendUint64(append(b, 127), uint64(n))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tutup {
		return net.ErrClosed
	}
	s.tutup = jenis == wsTutup
	_ = s.c.SetWriteDeadline(time.Now().Add(15 * time.Second))
	_, err := (&net.Buffers{b, isi}).WriteTo(s.c)
	return err
}

// baca memberi satu pesan utuh. Ping dijawab di sini.
func (s *ws) baca() (jenis byte, isi []byte, err error) {
	for {
		_ = s.c.SetReadDeadline(time.Now().Add(lamaWS))
		var h [8]byte
		if _, err := io.ReadFull(s.r, h[:2]); err != nil {
			return 0, nil, err
		}
		op, akhir, n := h[0]&0x0F, h[0]&0x80 != 0, uint64(h[1]&0x7F)
		if h[0]&0x70 != 0 || h[1]&0x80 == 0 {
			return 0, nil, errors.New("pesan WebSocket tidak sah")
		}
		switch n {
		case 126:
			_, err = io.ReadFull(s.r, h[:2])
			n = uint64(binary.BigEndian.Uint16(h[:]))
		case 127:
			_, err = io.ReadFull(s.r, h[:8])
			n = binary.BigEndian.Uint64(h[:])
		}
		if err != nil {
			return 0, nil, err
		}
		if n > maksPesan || uint64(len(isi))+n > maksPesan {
			return 0, nil, errors.New("pesan WebSocket terlalu besar")
		}
		var topeng [4]byte
		if _, err := io.ReadFull(s.r, topeng[:]); err != nil {
			return 0, nil, err
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(s.r, b); err != nil {
			return 0, nil, err
		}
		for i := range b {
			b[i] ^= topeng[i&3]
		}
		switch op {
		case wsTutup:
			_ = s.kirim(wsTutup, nil)
			return 0, nil, io.EOF
		case wsPing:
			if err := s.kirim(wsPong, b); err != nil {
				return 0, nil, err
			}
		case wsPong:
		case wsTeks, wsBiner, 0:
			if (op == 0) != (jenis != 0) {
				return 0, nil, errors.New("urutan pesan WebSocket tidak sah")
			}
			if op != 0 {
				jenis = op
			}
			if isi = append(isi, b...); akhir {
				return jenis, isi, nil
			}
		default:
			return 0, nil, errors.New("pesan WebSocket tidak dikenal")
		}
	}
}
