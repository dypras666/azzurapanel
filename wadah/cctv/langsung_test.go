package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/aes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// wsUji adalah sisi browser dari WebSocket.
type wsUji struct {
	c net.Conn
	r *bufio.Reader
}

func bukaWS(t *testing.T, alamat, asal, kue string) (*wsUji, int) {
	t.Helper()
	u, _ := url.Parse(alamat)
	c, err := net.Dial("tcp", u.Host)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	_ = c.SetDeadline(time.Now().Add(20 * time.Second))
	fmt.Fprintf(c, "GET %s HTTP/1.1\r\nHost: %s\r\nOrigin: %s\r\nCookie: %s=%s\r\nConnection: keep-alive, Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n\r\n", u.RequestURI(), u.Host, asal, kueMasuk, kue)
	r := bufio.NewReader(c)
	j, err := http.ReadResponse(r, nil)
	if err != nil {
		t.Fatal(err)
	}
	if j.StatusCode == 101 && j.Header.Get("Sec-WebSocket-Accept") != "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=" { // contoh dari RFC 6455
		t.Error("kunci WebSocket salah")
	}
	return &wsUji{c, r}, j.StatusCode
}

func (w *wsUji) kirim(jenis byte, isi []byte) {
	b := []byte{0x80 | jenis, 0x80 | 126, byte(len(isi) >> 8), byte(len(isi)), 1, 2, 3, 4}
	for i, x := range isi {
		b = append(b, x^byte(i&3+1))
	}
	_, _ = w.c.Write(b)
}

func (w *wsUji) baca() (jenis byte, isi []byte, err error) {
	var h [8]byte
	if _, err := io.ReadFull(w.r, h[:2]); err != nil {
		return 0, nil, err
	}
	jenis = h[0] & 15
	n := uint64(h[1])
	switch n {
	case 126:
		_, _ = io.ReadFull(w.r, h[:2])
		n = uint64(binary.BigEndian.Uint16(h[:]))
	case 127:
		_, _ = io.ReadFull(w.r, h[:])
		n = binary.BigEndian.Uint64(h[:])
	}
	isi = make([]byte, n)
	_, err = io.ReadFull(w.r, isi)
	return jenis, isi, err
}

func TestLangsung(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg tidak ada")
	}
	b, err := exec.Command(ff, "-v", "error", "-f", "lavfi", "-i", "testsrc=size=640x360:rate=10:duration=4", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-bf", "0", "-g", "10", "-x264-params", "aud=1:slices=1:sliced-threads=0:scenecut=0", "-f", "h264", "-").Output()
	if err != nil {
		t.Skip("ffmpeg tanpa libx264")
	}
	gambar := pecahGambar(b)
	b, _ = exec.Command(ff, "-v", "error", "-f", "lavfi", "-i", "sine=sample_rate=8000:duration=6", "-ac", "1", "-c:a", "aac", "-f", "adts", "-").Output()
	s := simpananUji(t, Kamera{Nama: "Depan & 1", URL: "rtsp://admin:p%40ss@" + kameraUji(t, gambar, pecahSuara(b), 20*time.Millisecond) + "/live/ch00_0"})
	r := &perekam{simpan: s, akar: t.TempDir()}
	w := httptest.NewServer(buatWeb(s, r, buatKonektor(s), "sandi-uji-123"))
	defer w.Close()
	alamat, kue := w.URL+"/api/langsung?kamera="+url.QueryEscape("Depan & 1"), buatIzin("sandi-uji-123", "sesi", time.Minute)
	if _, k := bukaWS(t, alamat, w.URL, "salah"); k != 401 {
		t.Errorf("terbuka tanpa masuk: %d", k)
	}
	for _, asal := range []string{"https://jahat.example", "", "null"} {
		if _, k := bukaWS(t, alamat, asal, kue); k != 403 {
			t.Errorf("asal %q diterima: %d", asal, k)
		}
	}
	if _, k := bukaWS(t, w.URL+"/api/langsung?kamera=Lain", w.URL, kue); k != 404 {
		t.Errorf("kamera lain: %d", k)
	}

	var tunggu sync.WaitGroup
	for n := range 2 { // dua penonton berbagi satu sambungan kamera
		p, k := bukaWS(t, alamat, w.URL, kue)
		if k != 101 {
			t.Fatal(k)
		}
		tunggu.Go(func() {
			var berkas bytes.Buffer
			codec, galat := "", ""
			for galat == "" {
				jenis, isi, err := p.baca()
				if err != nil {
					t.Error(err)
					return
				}
				if jenis == wsBiner {
					berkas.Write(isi)
					continue
				}
				var j map[string]string
				_ = json.Unmarshal(isi, &j)
				codec, galat = codec+j["codec"], j["galat"]
			}
			if !strings.HasPrefix(codec, "avc1.") || !strings.HasSuffix(codec, ",mp4a.40.2") || galat != "sambungan ke kamera terputus" {
				t.Errorf("codec %q, galat %q", codec, galat)
			}
			f := filepath.Join(t.TempDir(), "a.mp4")
			_ = os.WriteFile(f, berkas.Bytes(), 0o600)
			out, err := exec.Command("ffprobe", "-v", "error", "-count_frames", "-show_entries", "stream=codec_name,width,height,sample_rate,nb_read_frames", "-of", "default=nw=1", f).CombinedOutput()
			if err != nil {
				t.Errorf("%v %s", err, out)
			}
			for _, x := range []string{"codec_name=h264\nwidth=640\nheight=360\n", "codec_name=aac\nsample_rate=8000\n"} {
				if !strings.Contains(string(out), x) {
					t.Errorf("penonton %d tidak mendapat %q:\n%s", n, x, out)
				}
			}
			if out, err := exec.Command(ff, "-v", "error", "-i", f, "-f", "null", "-").CombinedOutput(); err != nil || len(out) > 0 {
				t.Errorf("gambarnya tidak bersih: %v %s", err, out)
			}
			t.Logf("penonton %d: %s", n, strings.ReplaceAll(string(out), "\n", " "))
		})
	}
	time.Sleep(100 * time.Millisecond)
	r.pusat.mu.Lock()
	if n := len(r.pusat.sumber); n != 1 {
		t.Errorf("%d sambungan ke kamera", n)
	}
	r.pusat.mu.Unlock()
	tunggu.Wait()

	if err := s.ganti(func(x *setelan) error { x.Sesi = "baru"; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, k := bukaWS(t, alamat, w.URL, kue); k != 401 {
		t.Errorf("sesi lama masih berlaku setelah semua dikeluarkan: %d", k)
	}
}

func TestUkuranSPS(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg tidak ada")
	}
	for _, x := range []struct{ profil, ukuran, tambahan string }{{"baseline", "640x360", ""}, {"main", "1920x1080", ""}, {"high", "1280x720", "cqm=jvt"}, {"high", "2304x1296", ""}, {"high", "322x242", ""}} {
		b, err := exec.Command(ff, "-v", "error", "-f", "lavfi", "-i", "testsrc=size="+x.ukuran+":rate=5:duration=0.4", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-profile:v", x.profil, "-x264-params", x.tambahan, "-f", "h264", "-").Output()
		if err != nil {
			t.Skip("ffmpeg tanpa libx264")
		}
		for _, n := range pecahNAL(b) {
			if n[0]&31 != 7 {
				continue
			}
			if l, tg, err := ukuranSPS(n); err != nil || fmt.Sprintf("%dx%d", l, tg) != x.ukuran {
				t.Errorf("%v: %dx%d %v", x, l, tg, err)
			}
			break
		}
	}
	for n := range 12 { // SPS rusak ditolak, bukan membuat program berhenti
		if _, _, err := ukuranSPS(append([]byte{0x67}, make([]byte, n)...)); err == nil {
			t.Error("SPS rusak diterima", n)
		}
	}
}

func TestGerak(t *testing.T) {
	perintah := make(chan string, 20)
	o := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		b, _ := io.ReadAll(q.Body)
		s := string(b)
		switch {
		case !strings.Contains(s, "PasswordDigest"):
			w.WriteHeader(400)
			_, _ = io.WriteString(w, "<Fault>NotAuthorized</Fault>")
		case strings.Contains(s, "GetProfiles"):
			_, _ = io.WriteString(w, `<trt:Profiles fixed="true" token="P0"><a/></trt:Profiles>`)
		case strings.Contains(s, "<Stop") && strings.Contains(s, "P0"):
			perintah <- "henti"
		case strings.Contains(s, "ContinuousMove") && strings.Contains(s, "P0"):
			_, s, _ = strings.Cut(s, ` x="`)
			s, _, _ = strings.Cut(s, `"/>`)
			perintah <- s
		}
	}))
	defer o.Close()
	u, _ := url.Parse(o.URL)
	port, _ := strconv.Atoi(u.Port())
	k := Kamera{URL: "rtsp://admin:a&b@127.0.0.1:554/x", PortOnvif: port, BalikX: true}
	ctx, batal := context.WithCancel(t.Context())
	c, beres := make(chan string), make(chan bool)
	go func() { layaniGerak(ctx, k, c, func(err error) { t.Error(err) }); close(beres) }()
	tunggu := func(mau string) {
		t.Helper()
		select {
		case s := <-perintah:
			if s != mau {
				t.Errorf("%q, seharusnya %q", s, mau)
			}
		case <-time.After(6 * time.Second):
			t.Fatalf("tidak ada perintah %q", mau)
		}
	}
	c <- "kiri"
	c <- "kiri" // kabar berkala tidak dikirim ulang ke kamera
	c <- "henti"
	c <- "aneh"
	c <- "atas"
	tunggu(`0.5" y="0`)
	tunggu("henti")
	tunggu(`0" y="0.5`)
	tunggu("henti") // tidak ada kabar lagi, jadi dihentikan sendiri
	c <- "bawah"
	tunggu(`0" y="-0.5`)
	batal() // penonton hilang saat tombol masih ditahan
	tunggu("henti")
	<-beres
}

// bukaIMA mendekode satu blok ADPCM, ditulis terpisah dari penyandinya.
func bukaIMA(b []byte) (l []int16) {
	kira, i := int(int16(binary.LittleEndian.Uint16(b))), int(b[2])
	l = append(l, int16(kira))
	for _, x := range b[4:] {
		for _, v := range []byte{x & 15, x >> 4} {
			d := langkahIMA[i] >> 3
			if v&4 != 0 {
				d += langkahIMA[i]
			}
			if v&2 != 0 {
				d += langkahIMA[i] >> 1
			}
			if v&1 != 0 {
				d += langkahIMA[i] >> 2
			}
			if v&8 != 0 {
				d = -d
			}
			kira = min(max(kira+d, -32768), 32767)
			i = min(max(i+indeksIMA[v&7], 0), 88)
			l = append(l, int16(kira))
		}
	}
	return l
}

func bukaECB(kunci, isi []byte) []byte {
	b, _ := aes.NewCipher(kunci)
	out := make([]byte, len(isi))
	for i := 0; i < len(isi); i += 16 {
		b.Decrypt(out[i:], isi[i:])
	}
	return out
}

func TestBicara(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer lis.Close()
	suara := make(chan []int16, 500)
	go func() { // speaker kamera tiruan
		for {
			c, err := lis.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				h := make([]byte, 4)
				if _, err := io.ReadFull(c, h); err != nil {
					return
				}
				if binary.LittleEndian.Uint32(h) == 1167 {
					b := make([]byte, 516)
					_, _ = io.ReadFull(c, b)
					sandi := bytes.TrimRight(bukaECB([]byte("macrovideo+*#!^@"), bukaECB(b[77:93], b[93:141])), "\x00")
					j := make([]byte, 64)
					binary.LittleEndian.PutUint32(j[4:], 1012)
					if string(sandi) == "rahasia" && binary.LittleEndian.Uint32(b[9:]) == 34567890 {
						binary.LittleEndian.PutUint32(j[4:], 1001)
						j[12] = 31
						copy(j[13:], "KUNC")
					}
					_, _ = c.Write(j)
					return
				}
				b := make([]byte, 81)
				if _, err := io.ReadFull(c, b); err != nil || string(b[4:8]) != "KUNC" {
					t.Errorf("salam bicara salah: %x", b)
				}
				kunci := append([]byte("KUNC"), 0x5C, 0x79, 0x14, 0x2C, 0x46, 0x23, 0x81, 0x61, 0xF0, 0x0D, 0x80, 0x82)
				for p := make([]byte, 272); ; {
					if _, err := io.ReadFull(c, p); err != nil {
						return
					}
					suara <- bukaIMA(bukaECB(kunci, p[16:]))
				}
			}()
		}
	}()
	s := simpananUji(t, Kamera{Nama: "A", URL: "rtsp://127.0.0.1:1/x", IDPerangkat: 34567890, SandiPerangkat: "rahasia"})
	l := buatLangsung(s, &pusat{})
	l.port = lis.Addr().(*net.TCPAddr).Port
	kabar := make(chan string, 20)
	masuk := make(chan pesanWS, 100)
	ctx, batal := context.WithCancel(t.Context())
	defer batal()
	k := s.lihat().Kamera[0]
	layani := func(ctx context.Context, k Kamera, masuk chan pesanWS) {
		l.layaniBicara(ctx, k, masuk, func(m map[string]any) { kabar <- fmt.Sprint(m["bicara"], m["pesan"]) })
	}
	go layani(ctx, k, masuk)
	masuk <- pesanWS{wsTeks, []byte{1}}
	if x := <-kabar; !strings.HasPrefix(x, "siap") {
		t.Fatal(x)
	}
	lain := make(chan pesanWS, 1)
	go layani(ctx, k, lain)
	lain <- pesanWS{wsTeks, []byte{1}}
	if x := <-kabar; !strings.Contains(x, "perangkat lain") {
		t.Error(x)
	}
	for i := range 40 { // dua detik nada 500 Hz yang pelan
		b := []byte{}
		for j := range 400 {
			b = binary.LittleEndian.AppendUint16(b, uint16(int16(2500*math.Sin(2*math.Pi*500*float64(i*400+j)/8000))))
		}
		masuk <- pesanWS{wsBiner, b}
		time.Sleep(50 * time.Millisecond)
	}
	masuk <- pesanWS{wsTeks, nil}
	time.Sleep(700 * time.Millisecond)
	batal()
	keras, silang, n := 0, 0, 0
	for len(suara) > 0 {
		b := <-suara
		puncak := 0
		for i, v := range b {
			puncak = max(puncak, int(v), -int(v))
			if i > 0 && (v >= 0) != (b[i-1] >= 0) {
				silang++
			}
		}
		if puncak > 5000 {
			keras++
		} else {
			for i := range b {
				if i > 0 && (b[i] >= 0) != (b[i-1] >= 0) {
					silang--
				}
			}
		}
		n++
	}
	// 2 detik = 32 blok, dan nada 500 Hz melewati nol 1000 kali per detik, yaitu 63 kali per blok.
	if keras < 28 || keras > 34 || silang/keras < 60 || silang/keras > 66 {
		t.Errorf("%d blok, %d berisi suara, %d kali lewat nol", n, keras, silang)
	}

	k.SandiPerangkat = "salah"
	k.URL += "2"
	c := make(chan pesanWS, 1)
	ctx, batal = context.WithCancel(t.Context())
	defer batal()
	go layani(ctx, k, c)
	c <- pesanWS{wsTeks, []byte{1}}
	if x := <-kabar; !strings.Contains(x, "sandi perangkat V380 salah") {
		t.Error(x)
	}
}
