package main

import (
	"bufio"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Konektor melayani aplikasi TV CCTV Online: memberi daftar kamera dan meneruskan gambarnya. Percakapannya harus sama
// persis dengan ConnectorLink.kt di aplikasi itu, satu perintah per sambungan:
//
//	STB : CCTVK1 <salt> <nonce STB>
//	TV  : <perintah> <nonce TV> <tanda tangan>
//	STB : OK <tanda tangan> <panjang> lalu isinya, atau NO <alasan>
//
// Kodenya tidak pernah dikirim. Kedua pihak membuktikan mengetahuinya lewat tanda tangan HMAC.
const (
	portKonektor     = 8765
	portCariKonektor = 8766
	tandaKonektor    = "CCTVK1"
	maksTamu         = 48
	lamaDiam         = 30 * time.Second
)

type konektor struct {
	simpan *simpanan
	salt   []byte
	tamu   chan struct{}
	nonton atomic.Int32
	galat  atomic.Value // string

	mu    sync.Mutex
	kode  string
	kunci []byte
	gagal map[string]int
}

func buatKonektor(s *simpanan) *konektor {
	k := &konektor{simpan: s, salt: acak(16), tamu: make(chan struct{}, maksTamu), gagal: map[string]int{}}
	k.galat.Store("")
	return k
}

func acak(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

func tandai(kunci []byte, s string) []byte {
	h := hmac.New(sha256.New, kunci)
	io.WriteString(h, s)
	return h.Sum(nil)
}

// kunciKini menurunkan kunci dari kode. Sengaja lambat untuk menghambat penebakan, jadi hasilnya disimpan.
func (k *konektor) kunciKini() ([]byte, error) {
	kode := k.simpan.lihat().Kode
	k.mu.Lock()
	defer k.mu.Unlock()
	if kode != k.kode {
		b, err := pbkdf2.Key(sha1.New, kode, k.salt, 60_000, 32)
		if err != nil {
			return nil, err
		}
		k.kode, k.kunci = kode, b
	}
	return k.kunci, nil
}

func (k *konektor) mulai(ctx context.Context, port, portCari int) error {
	l, err := net.Listen("tcp", ":"+strconv.Itoa(port))
	if err != nil {
		k.galat.Store(err.Error())
		return err
	}
	context.AfterFunc(ctx, func() { l.Close() })
	go k.terima(ctx, l)
	if c, err := net.ListenUDP("udp4", &net.UDPAddr{Port: portCari}); err == nil { // tanpa ini TV masih bisa memakai IP
		context.AfterFunc(ctx, func() { c.Close() })
		go jawabPencari(ctx, c, port)
	}
	return nil
}

func (k *konektor) terima(ctx context.Context, l net.Listener) {
	for {
		c, err := l.Accept()
		if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			time.Sleep(200 * time.Millisecond)
			continue
		}
		select {
		case k.tamu <- struct{}{}:
			go func() {
				lepas := context.AfterFunc(ctx, func() { c.Close() })
				defer func() { lepas(); c.Close(); <-k.tamu }()
				_ = k.layani(ctx, c)
			}()
		default:
			c.Close()
		}
	}
}

func jawabPencari(ctx context.Context, c *net.UDPConn, port int) {
	b := make([]byte, 64)
	for {
		n, dari, err := c.ReadFromUDP(b)
		if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			time.Sleep(200 * time.Millisecond)
		} else if string(b[:n]) == tandaKonektor+"-CARI" {
			_, _ = c.WriteToUDP(fmt.Appendf(nil, "%s-ADA %d", tandaKonektor, port), dari)
		}
	}
}

func (k *konektor) layani(ctx context.Context, c net.Conn) error {
	_ = c.SetDeadline(time.Now().Add(15 * time.Second))
	nonce := hex.EncodeToString(acak(16))
	if _, err := fmt.Fprintf(c, "%s %x %s\n", tandaKonektor, k.salt, nonce); err != nil {
		return err
	}
	r := bufio.NewReaderSize(c, 1024)
	b, err := r.ReadSlice('\n')
	if err != nil {
		return err
	}
	f := strings.Split(strings.TrimSuffix(string(b), "\n"), " ")
	if len(f) < 3 {
		return errors.New("permintaan tidak dikenal")
	}
	perintah := strings.Join(f[:len(f)-2], " ")
	catatan := nonce + "|" + f[len(f)-2] + "|" + perintah
	kunci, err := k.kunciKini()
	if err != nil {
		return err
	}

	siapa, _, _ := net.SplitHostPort(c.RemoteAddr().String())
	k.mu.Lock()
	gagal := k.gagal[siapa]
	k.mu.Unlock()
	time.Sleep(min(time.Duration(gagal)*250*time.Millisecond, 4*time.Second)) // penebak kode diperlambat
	tanda, _ := hex.DecodeString(f[len(f)-1])
	sah := hmac.Equal(tanda, tandai(kunci, "C|"+catatan))
	k.mu.Lock()
	if sah {
		delete(k.gagal, siapa)
	} else {
		if len(k.gagal) > 500 {
			clear(k.gagal)
		}
		k.gagal[siapa] = gagal + 1
	}
	k.mu.Unlock()
	if !sah {
		_, err := io.WriteString(c, "NO kode\n")
		return err
	}

	jawab := tandai(kunci, "S|"+catatan)
	switch f[0] {
	case "CONFIG":
		l := k.simpan.lihat().Kamera
		if l == nil {
			l = []Kamera{}
		}
		isi, err := json.Marshal(l)
		if err != nil {
			return err
		}
		blok, err := aes.NewCipher(tandai(kunci, "E|"+catatan)) // kunci sendiri untuk tiap percakapan
		if err != nil {
			return err
		}
		g, err := cipher.NewGCM(blok)
		if err != nil {
			return err
		}
		iv := acak(g.NonceSize())
		isi = g.Seal(iv, iv, isi, nil)
		_, err = c.Write(append(fmt.Appendf(nil, "OK %x %d\n", jawab, len(isi)), isi...))
		return err
	case "STREAM":
		// Hanya kamera yang terdaftar, supaya konektor tidak menjadi pintu ke perangkat lain di rumah.
		tujuan := strings.TrimPrefix(perintah, "STREAM ")
		if !slices.ContainsFunc(k.simpan.lihat().Kamera, func(x Kamera) bool {
			host, port := x.alamat()
			return host+":"+strconv.Itoa(port) == tujuan
		}) {
			_, err := io.WriteString(c, "NO kamera tidak terdaftar di STB\n")
			return err
		}
		d := net.Dialer{Timeout: 4 * time.Second}
		kamera, err := d.DialContext(ctx, "tcp", tujuan)
		if err != nil {
			_, err := io.WriteString(c, "NO kamera tidak menjawab STB\n")
			return err
		}
		defer kamera.Close()
		if _, err := fmt.Fprintf(c, "OK %x 0\n", jawab); err != nil {
			return err
		}
		k.nonton.Add(1)
		defer k.nonton.Add(-1)
		terowongan(c, r, kamera)
		return nil
	}
	_, err = io.WriteString(c, "NO perintah tidak dikenal\n")
	return err
}

// terowongan menyalin dua arah sampai salah satu sisi putus, atau diam terlalu lama karena listriknya dicabut.
func terowongan(tv net.Conn, dariTV io.Reader, kamera net.Conn) {
	salin := func(ke, dari net.Conn, r io.Reader) {
		defer ke.Close()
		defer dari.Close()
		b := make([]byte, 32<<10)
		for {
			_ = dari.SetReadDeadline(time.Now().Add(lamaDiam)) // TV mengirim tanda hidup tiap 8 detik
			n, err := r.Read(b)
			if n > 0 {
				_ = ke.SetWriteDeadline(time.Now().Add(lamaDiam))
				if _, err := ke.Write(b[:n]); err != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}
	var t sync.WaitGroup
	t.Go(func() { salin(kamera, tv, dariTV) })
	salin(tv, kamera, kamera)
	t.Wait()
}
