package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func simpananUji(t *testing.T, l ...Kamera) *simpanan {
	t.Helper()
	s, err := bukaSimpanan(t.TempDir())
	if err == nil {
		err = s.ganti(func(x *setelan) error { x.Kamera = l; return nil })
	}
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func portUDP(t *testing.T) int {
	t.Helper()
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).Port
}

// Kamera V380 menjawab ke port tetap, bukan ke port pengirim, dan jawabannya bisa bercampur dengan paket lain.
func TestCariV380(t *testing.T) {
	kamera, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer kamera.Close()
	jawab := portUDP(t)
	go func() {
		b := make([]byte, 100)
		for {
			n, _, err := kamera.ReadFromUDP(b)
			if err != nil {
				return
			}
			if string(b[:n]) == "NVDEVSEARCH^100" {
				ke := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: jawab}
				_, _ = kamera.WriteToUDP([]byte("sampah^12345678"), ke)
				_, _ = kamera.WriteToUDP([]byte("NVDEVRESULT^100^A0:B1^192.168.1.20^8800^34567890^1"), ke)
			}
		}
	}()
	l, err := cariV380(t.Context(), []net.IP{net.IPv4(127, 0, 0, 1)}, kamera.LocalAddr().(*net.UDPAddr).Port, jawab)
	if err != nil || len(l) != 1 || l["127.0.0.1"] != 34567890 {
		t.Fatalf("%v %v", l, err)
	}
	for s, id := range map[string]int64{"NVDEVRESULT^1^12345": 0, "NVDEVRESULT": 0, "": 0, "NVDEVRESULT^-1234567": 0, "NVDEVRESULT^12345678901": 0, "NVDEVRESULT^x^1234567 ^": 1234567} {
		if n := uraiV380([]byte(s)); n != id {
			t.Errorf("%q: %d, seharusnya %d", s, n, id)
		}
	}
}

func TestKenaliV380(t *testing.T) {
	for isi, v380 := range map[string]bool{"s=streamed by the macro-video rtsp server\r\n": true, "s=Media Presentation\r\n": false} {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			if c, err := l.Accept(); err == nil {
				_, _ = bufio.NewReader(c).ReadString('\n')
				fmt.Fprintf(c, "RTSP/1.0 200 OK\r\nContent-Length: %d\r\n\r\n%s", len(isi), isi)
			}
		}()
		if kenaliV380(t.Context(), "127.0.0.1", l.Addr().(*net.TCPAddr).Port) != v380 {
			t.Errorf("%q", isi)
		}
		l.Close()
	}
}

func TestIPKameraBerubah(t *testing.T) {
	s := simpananUji(t, Kamera{Nama: "Depan", URL: "rtsp://admin:a%40b@192.168.1.20:554/live/ch00_0", IDPerangkat: 34567890},
		Kamera{Nama: "Lain", URL: "rtsp://192.168.1.30/x"})
	pindahkan(s, map[string]int64{"192.168.1.77": 34567890, "192.168.1.78": 999999999})
	l := s.lihat().Kamera
	if l[0].URL != "rtsp://admin:a%40b@192.168.1.77:554/live/ch00_0" || l[1].URL != "rtsp://192.168.1.30/x" {
		t.Errorf("%+v", l)
	}
}

func TestPeriksaKamera(t *testing.T) {
	for _, l := range [][]Kamera{{{URL: "http://1.2.3.4/"}}, {{URL: "rtsp://"}}, {{Nama: "a", URL: "rtsp://h/"}, {Nama: "A", URL: "rtsp://i/"}}, make([]Kamera, 10)} {
		if periksaKamera(l) == nil {
			t.Errorf("lolos: %+v", l)
		}
	}
	l := []Kamera{{URL: "rtsp://admin:@192.168.1.2:554/live/ch00_0"}}
	if err := periksaKamera(l); err != nil || l[0].Nama != "Kamera 1" || l[0].PortOnvif != 8899 {
		t.Errorf("%v %+v", err, l)
	}
	for nama, folder := range map[string]string{"..": "Kamera", "a/../b": "a_.._b", " Depan ": "Depan", "": "Kamera"} {
		if f := folderKamera(nama); f != folder {
			t.Errorf("%q: %q", nama, f)
		}
	}
}

// tanyaKonektor adalah sisi TV dari percakapan konektor, ditulis terpisah menurut ConnectorLink.kt.
func tanyaKonektor(t *testing.T, alamat, kode, perintah string) (c net.Conn, r *bufio.Reader, kepala string, isi []byte) {
	t.Helper()
	c, err := net.Dial("tcp", alamat)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	_ = c.SetDeadline(time.Now().Add(15 * time.Second))
	r = bufio.NewReader(c)
	b, _ := r.ReadString('\n')
	f := strings.Fields(b)
	if len(f) != 3 || f[0] != "CCTVK1" {
		t.Fatalf("salam: %q", b)
	}
	salt, _ := hex.DecodeString(f[1])
	kunci, _ := pbkdf2.Key(sha1.New, kode, salt, 60000, 32)
	nonce := strings.Repeat("ab", 16)
	catatan := f[2] + "|" + nonce + "|" + perintah
	fmt.Fprintf(c, "%s %s %x\n", perintah, nonce, tandai(kunci, "C|"+catatan))
	kepala, _ = r.ReadString('\n')
	f = strings.Fields(kepala)
	if f[0] != "OK" {
		return c, r, strings.TrimSpace(kepala), nil
	}
	if f[1] != hex.EncodeToString(tandai(kunci, "S|"+catatan)) {
		t.Fatal("tanda tangan STB salah")
	}
	if n, _ := strconv.Atoi(f[2]); n > 0 {
		b := make([]byte, n)
		if _, err := io.ReadFull(r, b); err != nil {
			t.Fatal(err)
		}
		blok, _ := aes.NewCipher(tandai(kunci, "E|"+catatan))
		g, _ := cipher.NewGCM(blok)
		if isi, err = g.Open(nil, b[:12], b[12:], nil); err != nil {
			t.Fatal(err)
		}
	}
	return c, r, "OK", isi
}

func TestKonektor(t *testing.T) {
	gema, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer gema.Close()
	go func() {
		for {
			c, err := gema.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); _, _ = io.Copy(c, c) }()
		}
	}()
	s := simpananUji(t, Kamera{Nama: "Depan", URL: "rtsp://admin:rahasia@" + gema.Addr().String() + "/live/ch00_0", IDPerangkat: 7654321})
	k := buatKonektor(s)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go k.terima(t.Context(), l)
	alamat, kode := l.Addr().String(), s.lihat().Kode

	_, _, _, isi := tanyaKonektor(t, alamat, kode, "CONFIG")
	var kamera []map[string]any
	if err := json.Unmarshal(isi, &kamera); err != nil || kamera[0]["deviceId"] != 7654321.0 || !strings.Contains(kamera[0]["url"].(string), "rahasia") {
		t.Fatalf("%v %s", err, isi)
	}
	if _, _, x, _ := tanyaKonektor(t, alamat, "SALAHKOD", "CONFIG"); x != "NO kode" {
		t.Errorf("kode salah: %s", x)
	}
	if _, _, x, _ := tanyaKonektor(t, alamat, kode, "STREAM 127.0.0.1:22"); x != "NO kamera tidak terdaftar di STB" {
		t.Errorf("tujuan bebas: %s", x)
	}
	c, r, x, _ := tanyaKonektor(t, alamat, kode, "STREAM "+gema.Addr().String())
	if x != "OK" {
		t.Fatal(x)
	}
	_, _ = io.WriteString(c, "OPTIONS\n")
	if b, _ := r.ReadString('\n'); b != "OPTIONS\n" {
		t.Errorf("terowongan: %q", b)
	}
}

// kameraUji adalah kamera V380 tiruan: minta login Digest dan membungkus SPS, PPS, dan IDR sebagai satu NAL bertipe SPS
// dengan start code di dalamnya. Tiap gambar adalah Annex-B, gambar kunci diawali SPS.
func kameraUji(t *testing.T, gambar, suara [][]byte, jeda time.Duration) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	layani := func(c net.Conn) {
		defer c.Close()
		r := bufio.NewReader(c)
		for {
			var baris []string
			for {
				b, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if b = strings.TrimSpace(b); b == "" {
					break
				}
				baris = append(baris, b)
			}
			f, semua := strings.Fields(baris[0]), strings.Join(baris, "\n")
			_, urut, _ := strings.Cut(baris[1], " ")
			jawab := func(kode, kepala, isi string) {
				fmt.Fprintf(c, "RTSP/1.0 %s\r\nCSeq: %s\r\n%sContent-Length: %d\r\n\r\n%s", kode, urut, kepala, len(isi), isi)
			}
			h := md5hex(md5hex("admin:ipc:p@ss") + ":n1:" + md5hex(f[0]+":"+f[1]))
			switch {
			case f[0] == "OPTIONS":
				jawab("200 OK", "", "")
			case !strings.Contains(semua, `response="`+h+`"`):
				jawab("401 Unauthorized", "WWW-Authenticate: Digest realm=\"ipc\", nonce=\"n1\"\r\n", "")
			case f[0] == "DESCRIBE":
				jawab("200 OK", "", "v=0\r\nm=video 0 RTP/AVP 96\r\na=rtpmap:96 H264/90000\r\na=control:track1\r\nm=audio 0 RTP/AVP 97\r\na=rtpmap:97 MPEG4-GENERIC/8000/1\r\na=fmtp:97 mode=AAC-hbr;config=1588;sizelength=13;indexlength=3\r\na=control:track2\r\n")
			case f[0] == "SETUP":
				jawab("200 OK", "Session: 42;timeout=60\r\n", "")
			case f[0] == "PLAY":
				jawab("200 OK", "", "")
				kirim := func(kanal byte, ts uint32, akhir bool, isi []byte) {
					p := append([]byte{'$', kanal, 0, 0, 0x80, 96, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}, isi...)
					binary.BigEndian.PutUint16(p[2:], uint16(len(p)-4))
					binary.BigEndian.PutUint32(p[8:], ts)
					if akhir {
						p[5] |= 0x80
					}
					_, _ = c.Write(p)
				}
				go func() {
					for i, g := range gambar {
						ts := uint32(0xFFFFFFFF-9000) + uint32(i)*9000 // melewati batas 32 bit
						nal := g[4:]
						for p, awal := nal[1:], byte(0x80); len(p) > 0; awal = 0 {
							n := min(len(p), 1200)
							kirim(0, ts, n == len(p), append([]byte{nal[0]&0xE0 | 28, awal | nal[0]&0x1F}, p[:n]...))
							p = p[n:]
						}
						if i < len(suara) {
							kirim(2, uint32(i)*1024, true, append([]byte{0, 16, byte(len(suara[i]) >> 5), byte(len(suara[i]) << 3)}, suara[i]...))
						}
						time.Sleep(jeda)
					}
					c.Close()
				}()
			}
		}
	}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go layani(c)
		}
	}()
	return l.Addr().String()
}

// pecahGambar memecah aliran Annex-B dari ffmpeg menjadi gambar-gambar, menurut AUD di depan tiap gambar.
func pecahGambar(b []byte) (l [][]byte) {
	for _, g := range bytes.Split(b, []byte{0, 0, 0, 1, 9})[1:] {
		if i := bytes.Index(g, []byte{0, 0, 0, 1}); i >= 0 {
			l = append(l, g[i:])
		} else if i := bytes.Index(g, []byte{0, 0, 1}); i >= 0 {
			l = append(l, append([]byte{0}, g[i:]...))
		}
	}
	return l
}

// pecahSuara mengambil isi tiap frame dari aliran ADTS.
func pecahSuara(b []byte) (l [][]byte) {
	for len(b) > 7 {
		n := int(b[3]&3)<<11 | int(b[4])<<3 | int(b[5])>>5
		if n <= 7 || n > len(b) {
			break
		}
		l = append(l, b[7:n])
		b = b[n:]
	}
	return l
}

func TestRekam(t *testing.T) {
	gambar := [][]byte{{0, 0, 0, 1, 0x41, 9, 9}} // gambar sebelum gambar kunci dibuang
	var suara [][]byte
	ff, err := exec.LookPath("ffmpeg")
	if err == nil {
		b, err := exec.Command(ff, "-v", "error", "-f", "lavfi", "-i", "testsrc=size=320x240:rate=10:duration=3", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-bf", "0", "-g", "10", "-x264-params", "aud=1:slices=1:sliced-threads=0:scenecut=0", "-f", "h264", "-").Output()
		if err != nil {
			ff = ""
		} else {
			gambar = append(gambar, pecahGambar(b)...)
			b, _ = exec.Command(ff, "-v", "error", "-f", "lavfi", "-i", "sine=sample_rate=8000:duration=3", "-ac", "1", "-c:a", "aac", "-f", "adts", "-").Output()
			suara = pecahSuara(b)
		}
	}
	if len(gambar) < 2 {
		ff = ""
		gambar = append(gambar, append([]byte{0, 0, 0, 1, 0x67, 1, 2, 0, 0, 0, 1, 0x68, 3, 0, 0, 0, 1, 0x65}, bytes.Repeat([]byte{7}, 5000)...), []byte{0, 0, 0, 1, 0x41, 5, 5})
	}
	s := simpananUji(t, Kamera{Nama: "Depan/1", URL: "rtsp://admin:p%40ss@" + kameraUji(t, gambar, suara, 10*time.Millisecond) + "/live/ch00_0", Rekam: true})
	r := &perekam{simpan: s, akar: t.TempDir()}
	ctx, batal := context.WithCancel(t.Context())
	beres := make(chan struct{})
	go func() { r.jalan(ctx); close(beres) }()
	for batas := time.Now().Add(10 * time.Second); r.lihat("Depan/1").Status != "gagal"; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(batas) {
			t.Fatalf("%+v", r.lihat("Depan/1"))
		}
	}
	batal()
	<-beres
	r.tunggu.Wait()
	if p := r.lihat("Depan/1").Pesan; p != "sambungan ke kamera terputus" {
		t.Errorf("pesan: %s", p)
	}
	l := r.semua()
	if len(l) != 1 || !strings.HasPrefix(l[0].letak, "Depan_1/") {
		t.Fatalf("%+v", l)
	}
	berkas := filepath.Join(r.akar, l[0].letak)
	b, _ := os.ReadFile(berkas)
	if len(b) == 0 || len(b)%188 != 0 {
		t.Fatalf("panjang %d", len(b))
	}
	for i := 0; i < len(b); i += 188 {
		if b[i] != 0x47 {
			t.Fatalf("paket %d rusak", i/188)
		}
	}
	if ff == "" {
		t.Log("ffmpeg tidak ada, gambarnya tidak didekode")
		return
	}
	out, err := exec.Command("ffprobe", "-v", "error", "-count_frames", "-select_streams", "v", "-show_entries", "stream=codec_name,width,nb_read_frames:format=duration", "-of", "default=nw=1", berkas).CombinedOutput()
	if err != nil {
		t.Fatalf("%v %s", err, out)
	}
	for _, x := range []string{"codec_name=h264", "width=320", fmt.Sprint("nb_read_frames=", len(gambar)-1)} {
		if !strings.Contains(string(out), x) {
			t.Errorf("tidak ada %s:\n%s", x, out)
		}
	}
	if out, err := exec.Command(ff, "-v", "error", "-i", berkas, "-map", "0", "-f", "null", "-").CombinedOutput(); err != nil || len(out) > 0 {
		t.Errorf("rekamannya tidak bersih: %v %s", err, out)
	}
}

func TestBersihkan(t *testing.T) {
	r := &perekam{akar: t.TempDir(), hari: 7}
	kini := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local)
	tulis := func(l ...string) {
		for _, x := range l {
			p := filepath.Join(r.akar, x)
			_ = os.MkdirAll(filepath.Dir(p), 0o755)
			if err := os.WriteFile(p, make([]byte, 1000), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	tulis("A/2026-12-19/10-00-00.ts", "A/2026-12-20/11-59-59.ts", "A/2026-12-20/12-00-01.ts", "B/2026-12-27/11-00-00.ts", "B/2020-01-01/catatan.txt", "liburan.ts")
	r.bersihkan(kini)
	l := []string{}
	for _, b := range r.semua() {
		l = append(l, b.letak)
	}
	if s := strings.Join(l, " "); s != "A/2026-12-20/12-00-01.ts B/2026-12-27/11-00-00.ts" {
		t.Errorf("tersisa: %s", s)
	}
	for _, x := range []string{"B/2020-01-01/catatan.txt", "liburan.ts"} {
		if _, err := os.Stat(filepath.Join(r.akar, x)); err != nil {
			t.Errorf("berkas yang bukan rekaman ikut terhapus: %s", x)
		}
	}
	if _, err := os.Stat(filepath.Join(r.akar, "A/2026-12-19")); err == nil {
		t.Error("folder tanggal yang kosong tertinggal")
	}
}

func TestWeb(t *testing.T) {
	s := simpananUji(t)
	r := &perekam{simpan: s, akar: t.TempDir()}
	_ = os.MkdirAll(filepath.Join(r.akar, "Depan", "2026-12-27"), 0o755)
	_ = os.WriteFile(filepath.Join(r.akar, "Depan", "2026-12-27", "10-00-00.ts"), []byte("GGG"), 0o644)
	w := httptest.NewServer(buatWeb(s, r, buatKonektor(s), "sandi-uji-123"))
	defer w.Close()
	klien := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	masuk := func(izin string) string {
		j, err := klien.Get(w.URL + "/masuk?izin=" + izin)
		if err != nil {
			t.Fatal(err)
		}
		j.Body.Close()
		if len(j.Cookies()) == 0 {
			return ""
		}
		k := j.Cookies()[0]
		if j.StatusCode != 303 || j.Header.Get("Location") != "/" || !k.HttpOnly || k.SameSite != http.SameSiteLaxMode {
			t.Errorf("jawaban masuk: %d %v %+v", j.StatusCode, j.Header, k)
		}
		return k.Value
	}
	minta := func(cara, jalur, sesi, isi string, kepala ...string) (int, string) {
		q, _ := http.NewRequest(cara, w.URL+jalur, strings.NewReader(isi))
		if sesi != "" {
			q.AddCookie(&http.Cookie{Name: kueMasuk, Value: sesi})
		}
		for i := 0; i < len(kepala); i += 2 {
			q.Header.Set(kepala[i], kepala[i+1])
		}
		j, err := http.DefaultClient.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		defer j.Body.Close()
		b, _ := io.ReadAll(j.Body)
		return j.StatusCode, string(b)
	}
	const rahasia = "sandi-uji-123"
	izin := buatIzin(rahasia, "masuk", time.Minute)
	sandi := masuk(izin)
	if sandi == "" {
		t.Fatal("izin dari panel ditolak")
	}
	for nama, x := range map[string]string{"dipakai dua kali": izin, "kedaluwarsa": buatIzin(rahasia, "masuk", -time.Second), "dari sandi lain": buatIzin("sandi-lain-456", "masuk", time.Minute),
		"kue sesi": sandi, "waktunya diubah": "9" + buatIzin(rahasia, "masuk", time.Minute), "kosong": "", "aneh": "a.b"} {
		if masuk(x) != "" {
			t.Errorf("izin %s diterima", nama)
		}
	}
	for _, j := range []string{"/", "/api/keadaan", "/rekaman/Depan/2026-12-27/10-00-00.ts"} {
		if k, _ := minta("GET", j, "", ""); k != 401 {
			t.Errorf("%s terbuka tanpa masuk: %d", j, k)
		}
		if k, isi := minta("GET", j, sandi, ""); k != 200 {
			t.Errorf("%s: %d %s", j, k, isi)
		}
	}
	for _, x := range []string{"salah", buatIzin(rahasia, "masuk", time.Minute), buatIzin(rahasia, "sesi", -time.Second)} {
		if k, _ := minta("GET", "/api/keadaan", x, ""); k != 401 {
			t.Error("sesi yang tidak sah diterima:", x)
		}
	}
	if _, isi := minta("GET", "/", "", ""); !strings.Contains(isi, "Buka dari AzzuraPanel") {
		t.Error("yang belum masuk tidak diberi tahu caranya")
	}
	kamera := `[{"name":"Depan","url":"rtsp://admin:@192.168.1.2:554/live/ch00_0","rekam":true}]`
	if k, _ := minta("PUT", "/api/kamera", sandi, kamera, "Sec-Fetch-Site", "cross-site"); k != 403 {
		t.Errorf("situs lain bisa mengubah kamera: %d", k)
	}
	if k, isi := minta("PUT", "/api/kamera", sandi, kamera); k != 200 || len(s.lihat().Kamera) != 1 {
		t.Errorf("%d %s", k, isi)
	}
	if k, _ := minta("GET", "/rekaman/..%2f/2026-12-27/10-00-00.ts", sandi, ""); k == 200 {
		t.Error("keluar dari folder rekaman")
	}
}
