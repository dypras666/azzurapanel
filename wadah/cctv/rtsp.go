package main

import (
	"bufio"
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// penerima mendapat gambar dan suara utuh dari kamera. Isinya hanya berlaku selama pemanggilan.
type penerima interface {
	siap(audio []byte, jam int) // AudioSpecificConfig dan jam audio, kosong kalau tanpa suara
	video(gambar []byte, kunci bool, ts uint32) error
	audio(isi []byte, ts uint32) error
}

const (
	maksGambar = 4 << 20
	kanalVideo = 0
	kanalAudio = 2
	jedaHidup  = 8 * time.Second
	lamaKamera = 10 * time.Second // kamera yang diam selama ini dianggap putus
	batasJawab = 1 << 20
	namaKlien  = "AzzuraCCTV"
	maksKepala = 100
)

// rangkai menyusun paket RTP H.264 menjadi gambar Annex-B. Kamera V380 mengirim SPS, PPS, dan IDR sebagai satu NAL
// terpecah bertipe SPS dengan start code di dalamnya, jadi isinya disambung apa adanya dan tipe SPS ikut dianggap gambar kunci.
type rangkai struct {
	isi   []byte
	ts    uint32
	kunci bool
}

func (g *rangkai) awal(kepala byte) {
	if t := kepala & 0x1F; t == 5 || t == 7 {
		g.kunci = true
	}
	g.isi = append(g.isi, 0, 0, 0, 1, kepala)
}

func (g *rangkai) selesai(ke penerima) error {
	isi, kunci := g.isi, g.kunci
	g.isi, g.kunci = g.isi[:0], false
	if len(isi) == 0 {
		return nil
	}
	return ke.video(isi, kunci, g.ts)
}

// uraiRTP memberi isi satu paket RTP beserta waktu dan tanda akhir gambarnya.
func uraiRTP(b []byte) (isi []byte, ts uint32, akhir, sah bool) {
	if len(b) < 13 || b[0]>>6 != 2 {
		return nil, 0, false, false
	}
	awal := 12 + 4*int(b[0]&0x0F)
	if b[0]&0x10 != 0 {
		if awal+4 > len(b) {
			return nil, 0, false, false
		}
		awal += 4 + 4*int(binary.BigEndian.Uint16(b[awal+2:]))
	}
	ujung := len(b)
	if b[0]&0x20 != 0 {
		ujung -= int(b[len(b)-1])
	}
	if awal >= ujung {
		return nil, 0, false, false
	}
	return b[awal:ujung], binary.BigEndian.Uint32(b[4:]), b[1]&0x80 != 0, true
}

func (g *rangkai) paket(b []byte, ke penerima) error {
	isi, ts, akhir, sah := uraiRTP(b)
	if !sah {
		return nil
	}
	if len(g.isi) > 0 && ts != g.ts { // satu gambar = semua paket dengan waktu yang sama
		if err := g.selesai(ke); err != nil {
			return err
		}
	}
	g.ts = ts
	switch t := isi[0] & 0x1F; {
	case t >= 1 && t <= 23:
		g.awal(isi[0])
		g.isi = append(g.isi, isi[1:]...)
	case t == 24: // beberapa NAL kecil dalam satu paket
		for p := isi[1:]; len(p) > 2; {
			n := int(binary.BigEndian.Uint16(p))
			if p = p[2:]; n == 0 || n > len(p) {
				break
			}
			g.awal(p[0])
			g.isi = append(g.isi, p[1:n]...)
			p = p[n:]
		}
	case t == 28 && len(isi) > 2: // satu NAL besar dipecah ke banyak paket
		if isi[1]&0x80 != 0 {
			g.awal(isi[0]&0xE0 | isi[1]&0x1F)
		}
		g.isi = append(g.isi, isi[2:]...)
	}
	if len(g.isi) > maksGambar {
		return errors.New("gambar dari kamera terlalu besar")
	}
	if akhir {
		return g.selesai(ke)
	}
	return nil
}

// paketAudio memecah paket AAC-hbr: panjang kepala dalam bit, kepala 16 bit per frame, lalu isinya.
func paketAudio(b []byte, ke penerima) error {
	isi, ts, _, sah := uraiRTP(b)
	if !sah || len(isi) < 2 {
		return nil
	}
	n := int(binary.BigEndian.Uint16(isi)) / 16
	if 2+2*n > len(isi) {
		return nil
	}
	data := isi[2+2*n:]
	for i := range n {
		u := int(binary.BigEndian.Uint16(isi[2+2*i:])) >> 3
		if u == 0 || u > len(data) {
			return nil
		}
		if err := ke.audio(data[:u], ts+uint32(i)*1024); err != nil {
			return err
		}
		data = data[u:]
	}
	return nil
}

type jalur struct {
	jenis, codec, kendali string
	jam                   int
	fmtp                  map[string]string
}

func uraiSDP(s string) (l []jalur) {
	for b := range strings.Lines(s) {
		b = strings.TrimSpace(b)
		if x, ada := strings.CutPrefix(b, "m="); ada {
			j, _, _ := strings.Cut(x, " ")
			l = append(l, jalur{jenis: strings.ToLower(j), fmtp: map[string]string{}})
			continue
		}
		if len(l) == 0 {
			continue
		}
		t := &l[len(l)-1]
		if x, ada := strings.CutPrefix(b, "a=rtpmap:"); ada {
			_, x, _ = strings.Cut(x, " ")
			f := strings.Split(x, "/")
			t.codec = strings.ToUpper(strings.TrimSpace(f[0]))
			if len(f) > 1 {
				t.jam, _ = strconv.Atoi(strings.TrimSpace(f[1]))
			}
		} else if x, ada := strings.CutPrefix(b, "a=fmtp:"); ada {
			_, x, _ = strings.Cut(x, " ")
			for p := range strings.SplitSeq(x, ";") {
				k, v, _ := strings.Cut(p, "=")
				t.fmtp[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
			}
		} else if x, ada := strings.CutPrefix(b, "a=control:"); ada {
			t.kendali = strings.TrimSpace(x)
		}
	}
	return l
}

type rtsp struct {
	c                           net.Conn
	r                           *bufio.Reader
	urut                        int
	sesi                        string
	pengguna, sandi             string
	skema, realm, nonce, opaque string
}

type jawaban struct {
	kode   int
	alasan string
	kepala map[string]string
	isi    string
}

var polaTantangan = regexp.MustCompile(`(\w+)="([^"]*)"`)

func md5hex(s string) string { return fmt.Sprintf("%x", md5.Sum([]byte(s))) }

func (k *rtsp) kirim(cara, alamat string, tambahan ...string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s RTSP/1.0\r\nCSeq: %d\r\nUser-Agent: %s\r\n", cara, alamat, k.urut, namaKlien)
	k.urut++
	if k.sesi != "" {
		b.WriteString("Session: " + k.sesi + "\r\n")
	}
	switch k.skema {
	case "Basic":
		b.WriteString("Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte(k.pengguna+":"+k.sandi)) + "\r\n")
	case "Digest":
		h := md5hex(md5hex(k.pengguna+":"+k.realm+":"+k.sandi) + ":" + k.nonce + ":" + md5hex(cara+":"+alamat))
		fmt.Fprintf(&b, "Authorization: Digest username=\"%s\", realm=\"%s\", nonce=\"%s\", uri=\"%s\", response=\"%s\"", k.pengguna, k.realm, k.nonce, alamat, h)
		if k.opaque != "" {
			fmt.Fprintf(&b, ", opaque=\"%s\"", k.opaque)
		}
		b.WriteString("\r\n")
	}
	for _, t := range tambahan {
		b.WriteString(t + "\r\n")
	}
	b.WriteString("\r\n")
	_ = k.c.SetWriteDeadline(time.Now().Add(lamaKamera))
	_, err := io.WriteString(k.c, b.String())
	return err
}

func (k *rtsp) baris() (string, error) {
	b, err := k.r.ReadSlice('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(b), "\r\n"), nil
}

// terima membaca satu jawaban teks. Kode 0 berarti bukan jawaban, misalnya permintaan dari kamera.
func (k *rtsp) terima() (*jawaban, error) {
	var status string
	for i := 0; status == ""; i++ {
		var err error
		if status, err = k.baris(); err != nil {
			return nil, err
		} else if i > maksKepala {
			return nil, errors.New("jawaban RTSP tidak sah")
		}
	}
	j := &jawaban{kepala: map[string]string{}}
	if f := strings.SplitN(status, " ", 3); strings.HasPrefix(status, "RTSP/") && len(f) > 1 {
		j.kode, _ = strconv.Atoi(f[1])
		if len(f) > 2 {
			j.alasan = f[2]
		}
	}
	for i := 0; ; i++ {
		b, err := k.baris()
		if err != nil {
			return nil, err
		}
		if b == "" {
			break
		}
		if i > maksKepala {
			return nil, errors.New("jawaban RTSP tidak sah")
		}
		n, v, _ := strings.Cut(b, ":")
		n, v = strings.ToLower(strings.TrimSpace(n)), strings.TrimSpace(v)
		if n == "www-authenticate" && strings.HasPrefix(j.kepala[n], "Digest") { // Digest didahulukan kalau keduanya ditawarkan
			continue
		}
		j.kepala[n] = v
	}
	if n, _ := strconv.Atoi(j.kepala["content-length"]); n < 0 || n > batasJawab {
		return nil, errors.New("jawaban RTSP tidak sah")
	} else if n > 0 {
		b := make([]byte, n)
		if _, err := io.ReadFull(k.r, b); err != nil {
			return nil, err
		}
		j.isi = string(b)
	}
	return j, nil
}

// biner membaca satu paket yang diselipkan di antara jawaban.
func (k *rtsp) biner(b []byte) (kanal byte, isi []byte, err error) {
	var h [4]byte
	if _, err := io.ReadFull(k.r, h[:]); err != nil {
		return 0, nil, err
	}
	isi = b[:binary.BigEndian.Uint16(h[2:])]
	_, err = io.ReadFull(k.r, isi)
	return h[1], isi, err
}

func (k *rtsp) minta(cara, alamat string, tambahan ...string) (*jawaban, error) {
	buang := make([]byte, 1<<16)
	for ulang := false; ; ulang = true {
		if err := k.kirim(cara, alamat, tambahan...); err != nil {
			return nil, err
		}
		var j *jawaban
		for batas := time.Now().Add(lamaKamera); j == nil || j.kode == 0; {
			_ = k.c.SetReadDeadline(batas)
			b, err := k.r.Peek(1)
			if err != nil {
				return nil, err
			}
			if b[0] == '$' {
				_, _, err = k.biner(buang)
			} else {
				j, err = k.terima()
			}
			if err != nil {
				return nil, err
			}
		}
		if j.kode == 401 {
			t := j.kepala["www-authenticate"]
			if ulang || t == "" || k.pengguna == "" {
				return nil, errors.New("nama pengguna atau sandi kamera ditolak")
			}
			k.skema, k.realm, k.nonce, k.opaque = "Basic", "", "", ""
			if strings.HasPrefix(strings.ToLower(t), "digest") {
				k.skema = "Digest"
			}
			for _, m := range polaTantangan.FindAllStringSubmatch(t, -1) {
				switch strings.ToLower(m[1]) {
				case "realm":
					k.realm = m[2]
				case "nonce":
					k.nonce = m[2]
				case "opaque":
					k.opaque = m[2]
				}
			}
			continue
		}
		if j.kode < 200 || j.kode > 299 {
			return nil, fmt.Errorf("kamera menolak %s: %d %s", cara, j.kode, j.alasan)
		}
		return j, nil
	}
}

func alamatJalur(dasar, kendali string) string {
	switch {
	case strings.HasPrefix(strings.ToLower(kendali), "rtsp://"):
		return kendali
	case kendali == "" || kendali == "*":
		return dasar
	}
	return strings.TrimRight(dasar, "/") + "/" + kendali
}

// ambilAliran menyambung ke kamera dan meneruskan gambarnya sampai putus atau ctx dibatalkan.
func ambilAliran(ctx context.Context, alamat string, ke penerima) error {
	u, err := url.Parse(strings.TrimSpace(alamat))
	if err != nil || u.Hostname() == "" {
		return errors.New("alamat kamera tidak sah")
	}
	k := &rtsp{}
	if u.User != nil {
		k.pengguna = u.User.Username()
		k.sandi, _ = u.User.Password()
	}
	port := u.Port()
	if port == "" {
		port = "554"
	}
	d := net.Dialer{Timeout: 8 * time.Second}
	if k.c, err = d.DialContext(ctx, "tcp", net.JoinHostPort(u.Hostname(), port)); err != nil {
		return errors.New("kamera tidak menjawab")
	}
	defer k.c.Close()
	lepas := context.AfterFunc(ctx, func() { k.c.Close() })
	defer lepas()
	k.r = bufio.NewReaderSize(k.c, 1<<16)

	u.User, u.Host = nil, net.JoinHostPort(u.Hostname(), port)
	tujuan := u.String()
	if _, err := k.minta("OPTIONS", tujuan); err != nil {
		return err
	}
	j, err := k.minta("DESCRIBE", tujuan, "Accept: application/sdp")
	if err != nil {
		return err
	}
	dasar := tujuan
	for _, n := range []string{"content-location", "content-base"} {
		if j.kepala[n] != "" {
			dasar = j.kepala[n]
		}
	}
	var gambar, suara *jalur
	l := uraiSDP(j.isi)
	for i := range l {
		switch {
		case l[i].jenis == "video" && gambar == nil:
			gambar = &l[i]
		case l[i].jenis == "audio" && l[i].codec == "MPEG4-GENERIC" && suara == nil:
			suara = &l[i]
		}
	}
	if gambar == nil {
		return errors.New("kamera tidak mengirim gambar")
	}
	if gambar.codec != "H264" {
		return fmt.Errorf("format gambar %s belum didukung, atur kamera ke H.264", gambar.codec)
	}
	setel := func(t *jalur, kanal int) error {
		j, err := k.minta("SETUP", alamatJalur(dasar, t.kendali), fmt.Sprintf("Transport: RTP/AVP/TCP;unicast;interleaved=%d-%d", kanal, kanal+1))
		if err == nil && k.sesi == "" {
			s, _, _ := strings.Cut(j.kepala["session"], ";")
			k.sesi = strings.TrimSpace(s)
		}
		return err
	}
	if err := setel(gambar, kanalVideo); err != nil {
		return err
	}
	var asc []byte
	if suara != nil && suara.jam > 0 && (suara.fmtp["sizelength"] == "" || suara.fmtp["sizelength"] == "13") {
		if asc, _ = hex.DecodeString(suara.fmtp["config"]); len(asc) >= 2 {
			if err := setel(suara, kanalAudio); err != nil {
				return err
			}
			ke.siap(asc, suara.jam)
		}
	}
	if len(asc) < 2 {
		ke.siap(nil, 0)
	}
	if _, err := k.minta("PLAY", tujuan, "Range: npt=0.000-"); err != nil {
		return err
	}
	g, b, hidup := &rangkai{}, make([]byte, 1<<16), time.Now()
	for {
		_ = k.c.SetReadDeadline(time.Now().Add(lamaKamera))
		p, err := k.r.Peek(1)
		if err != nil {
			return putus(ctx, err)
		}
		if p[0] == '$' {
			kanal, isi, err := k.biner(b)
			if err == nil && kanal == kanalVideo {
				err = g.paket(isi, ke)
			} else if err == nil && kanal == kanalAudio {
				err = paketAudio(isi, ke)
			}
			if err != nil {
				return putus(ctx, err)
			}
		} else if _, err := k.terima(); err != nil { // jawaban tanda hidup
			return putus(ctx, err)
		}
		if time.Since(hidup) > jedaHidup {
			hidup = time.Now()
			if err := k.kirim("OPTIONS", tujuan); err != nil {
				return putus(ctx, err)
			}
		}
	}
}

func putus(ctx context.Context, err error) error {
	var n net.Error
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), errors.As(err, &n):
		return errors.New("sambungan ke kamera terputus")
	}
	return err
}
