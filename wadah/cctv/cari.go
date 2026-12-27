package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Temuan adalah satu kamera yang ditemukan di jaringan.
type Temuan struct {
	IP          string `json:"ip"`
	Nama        string `json:"nama"`
	URL         string `json:"url"` // kosong kalau hanya port RTSP-nya yang diketahui terbuka
	PortOnvif   int    `json:"onvifPort"`
	PortRTSP    int    `json:"rtspPort"`
	V380        bool   `json:"v380"`
	IDPerangkat int64  `json:"deviceId"` // ID perangkat V380, 0 kalau tidak diketahui
}

const (
	tanyaV380    = "NVDEVSEARCH^100"
	jawabV380    = "NVDEVRESULT"
	portTanya    = 10008
	portJawab    = 10009 // kamera menjawab ke port ini, bukan ke port pengirim
	lamaCari     = 3 * time.Second
	portOnvifUDP = 8767 // tetap, supaya bisa dibuka di firewall: jawaban siaran tidak dikenali sebagai balasan
	ukuranUDP    = 64 << 10
)

// jaringan memberi alamat STB dan alamat siaran tiap jaringan rumah. Jembatan container dilewati.
func jaringan() (milik []netip.Prefix, siaran []net.IP) {
	siaran = []net.IP{net.IPv4bcast}
	l, _ := net.Interfaces()
	for _, i := range l {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || slices.ContainsFunc([]string{"podman", "docker", "veth", "br-", "cni"}, func(a string) bool { return strings.HasPrefix(i.Name, a) }) {
			continue
		}
		alamat, _ := i.Addrs()
		for _, a := range alamat {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil || !n.IP.IsPrivate() {
				continue
			}
			ip, b := n.IP.To4(), make(net.IP, 4)
			m := n.Mask[len(n.Mask)-4:]
			for j := range b {
				b[j] = ip[j] | ^m[j]
			}
			siaran = append(siaran, b)
			panjang, _ := n.Mask.Size()
			x, _ := netip.AddrFromSlice(ip)
			milik = append(milik, netip.PrefixFrom(x, max(panjang, 24))) // jaringan besar cukup dicari di /24-nya sendiri
		}
	}
	return milik, siaran
}

// uraiV380 membaca jawaban kamera. ID perangkat adalah satu-satunya kolom angka yang panjang.
func uraiV380(b []byte) int64 {
	f := strings.Split(string(b), "^")
	if f[0] != jawabV380 {
		return 0
	}
	for _, x := range f[1:] {
		if x = strings.TrimSpace(x); len(x) >= 7 && len(x) <= 10 {
			if n, err := strconv.ParseInt(x, 10, 64); err == nil && n > 0 {
				return n
			}
		}
	}
	return 0
}

var kunciV380 sync.Mutex // hanya satu pencarian yang bisa memegang port jawaban

// cariV380 menyiarkan pertanyaan V380 dan mengumpulkan jawabannya: IP ke ID perangkat.
func cariV380(ctx context.Context, siaran []net.IP, tanya, jawab int) (map[string]int64, error) {
	kunciV380.Lock()
	defer kunciV380.Unlock()
	c, err := net.ListenUDP("udp4", &net.UDPAddr{Port: jawab}) // Go menyalakan izin siaran sendiri
	if err != nil {
		return nil, fmt.Errorf("port %d untuk jawaban kamera V380 sedang dipakai: %w", jawab, err)
	}
	defer c.Close()
	lepas := context.AfterFunc(ctx, func() { c.Close() })
	defer lepas()
	out, buf := map[string]int64{}, make([]byte, 2048)
	mulai := time.Now()
	for i := range 3 { // siaran bisa hilang di WiFi, jadi ditanyakan tiga kali
		for _, ip := range siaran {
			_, _ = c.WriteToUDP([]byte(tanyaV380), &net.UDPAddr{IP: ip, Port: tanya})
		}
		_ = c.SetReadDeadline(mulai.Add(lamaCari * time.Duration(i+1) / 3))
		for {
			n, dari, err := c.ReadFromUDP(buf)
			if err != nil {
				break
			}
			if id := uraiV380(buf[:n]); id > 0 {
				out[dari.IP.String()] = id
			}
		}
	}
	return out, ctx.Err()
}

var (
	polaXAddrs = regexp.MustCompile(`XAddrs>\s*(http://[^\s<]+)`)
	polaNama   = regexp.MustCompile(`onvif://www\.onvif\.org/name/([^\s<]+)`)
	polaToken  = regexp.MustCompile(`Profiles[^>]*\btoken="([^"]+)"`)
	polaUri    = regexp.MustCompile(`Uri>\s*(rtsp://[^\s<]+)`)
)

func acakUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func cariOnvif(ctx context.Context) map[string]Temuan {
	out := map[string]Temuan{}
	c, err := net.ListenUDP("udp4", &net.UDPAddr{Port: portOnvifUDP})
	if err != nil {
		c, err = net.ListenUDP("udp4", nil)
	}
	if err != nil {
		return out
	}
	defer c.Close()
	lepas := context.AfterFunc(ctx, func() { c.Close() })
	defer lepas()
	tanya := `<?xml version="1.0" encoding="UTF-8"?><e:Envelope xmlns:e="http://www.w3.org/2003/05/soap-envelope" xmlns:w="http://schemas.xmlsoap.org/ws/2004/08/addressing" xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery" xmlns:dn="http://www.onvif.org/ver10/network/wsdl"><e:Header><w:MessageID>uuid:` + acakUUID() + `</w:MessageID><w:To>urn:schemas-xmlsoap-org:ws:2005:04:discovery</w:To><w:Action>http://schemas.xmlsoap.org/ws/2005/04/discovery/Probe</w:Action></e:Header><e:Body><d:Probe><d:Types>dn:NetworkVideoTransmitter</d:Types></d:Probe></e:Body></e:Envelope>`
	for range 2 {
		_, _ = c.WriteToUDP([]byte(tanya), &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 3702})
	}
	_ = c.SetReadDeadline(time.Now().Add(lamaCari))
	buf := make([]byte, ukuranUDP)
	for {
		n, dari, err := c.ReadFromUDP(buf)
		if err != nil {
			return out
		}
		m := polaXAddrs.FindSubmatch(buf[:n])
		if m == nil {
			continue
		}
		t := Temuan{IP: dari.IP.String(), PortOnvif: 80}
		if u, err := url.Parse(string(m[1])); err == nil && u.Port() != "" {
			t.PortOnvif, _ = strconv.Atoi(u.Port())
		}
		if x := polaNama.FindSubmatch(buf[:n]); x != nil {
			t.Nama, _ = url.PathUnescape(string(x[1]))
		}
		out[t.IP] = t
	}
}

// alamatOnvif menanyakan alamat RTSP stream utama. Kamera yang minta login dilewati.
func alamatOnvif(ctx context.Context, ip string, port int) string {
	ctx, batal := context.WithTimeout(ctx, 6*time.Second)
	defer batal()
	soap := func(isi string) string {
		r, err := http.NewRequestWithContext(ctx, "POST", "http://"+net.JoinHostPort(ip, strconv.Itoa(port))+"/onvif/media_service",
			bytes.NewBufferString(`<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body>`+isi+`</s:Body></s:Envelope>`))
		if err != nil {
			return ""
		}
		r.Header.Set("Content-Type", "application/soap+xml; charset=utf-8")
		j, err := http.DefaultClient.Do(r)
		if err != nil {
			return ""
		}
		defer j.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(j.Body, 1<<20))
		return string(b)
	}
	m := polaToken.FindStringSubmatch(soap(`<GetProfiles xmlns="http://www.onvif.org/ver10/media/wsdl"/>`))
	if m == nil {
		return ""
	}
	m = polaUri.FindStringSubmatch(soap(`<GetStreamUri xmlns="http://www.onvif.org/ver10/media/wsdl"><StreamSetup><Stream xmlns="http://www.onvif.org/ver10/schema">RTP-Unicast</Stream><Transport xmlns="http://www.onvif.org/ver10/schema"><Protocol>RTSP</Protocol></Transport></StreamSetup><ProfileToken>` + m[1] + `</ProfileToken></GetStreamUri>`))
	if m == nil {
		return ""
	}
	return strings.ReplaceAll(m[1], "&amp;", "&")
}

// cariRTSP mencoba port RTSP yang umum di semua alamat jaringan rumah.
func cariRTSP(ctx context.Context, milik []netip.Prefix) map[string]int {
	out, mu := map[string]int{}, sync.Mutex{}
	antre, tunggu := make(chan netip.AddrPort), sync.WaitGroup{}
	for range 64 {
		tunggu.Go(func() {
			d := net.Dialer{Timeout: 500 * time.Millisecond}
			for a := range antre {
				if c, err := d.DialContext(ctx, "tcp4", a.String()); err == nil {
					c.Close()
					mu.Lock()
					if n, ada := out[a.Addr().String()]; !ada || int(a.Port()) < n {
						out[a.Addr().String()] = int(a.Port())
					}
					mu.Unlock()
				}
			}
		})
	}
	for _, m := range milik {
		for ip := m.Masked().Addr().Next(); m.Contains(ip.Next()) && ctx.Err() == nil; ip = ip.Next() {
			if ip == m.Addr() {
				continue
			}
			for _, port := range []uint16{554, 8554, 10554} {
				antre <- netip.AddrPortFrom(ip, port)
			}
		}
	}
	close(antre)
	tunggu.Wait()
	return out
}

func urlV380(ip string, port int) string {
	return "rtsp://admin:@" + net.JoinHostPort(ip, strconv.Itoa(port)) + jalurV380
}

const jalurV380 = "/live/ch00_0"

// kenaliV380 menanyai server RTSP dan mengenali kamera V380 dari nama servernya. Ini jalan cadangan saat jawaban siarannya
// ditahan firewall atau WiFi, jadi ID perangkatnya tidak ikut diketahui.
func kenaliV380(ctx context.Context, ip string, port int) bool {
	d := net.Dialer{Timeout: 2 * time.Second}
	alamat := net.JoinHostPort(ip, strconv.Itoa(port))
	c, err := d.DialContext(ctx, "tcp", alamat)
	if err != nil {
		return false
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(4 * time.Second))
	k := &rtsp{c: c, r: bufio.NewReader(c)}
	if k.kirim("DESCRIBE", "rtsp://"+alamat+jalurV380, "Accept: application/sdp") != nil {
		return false
	}
	j, err := k.terima()
	return err == nil && (strings.Contains(j.isi, "macro-video") || strings.Contains(j.kepala["server"], "macro-video"))
}

// cariKamera menjalankan ketiga cara sekaligus. peringatan terisi kalau pencarian V380 tidak bisa dilakukan.
func cariKamera(ctx context.Context) (l []Temuan, peringatan string) {
	milik, siaran := jaringan()
	var (
		v380   map[string]int64
		galat  error
		onvif  map[string]Temuan
		rtsp   map[string]int
		tunggu sync.WaitGroup
		mu     sync.Mutex
	)
	tunggu.Go(func() { v380, galat = cariV380(ctx, siaran, portTanya, portJawab) })
	tunggu.Go(func() { onvif = cariOnvif(ctx) })
	tunggu.Go(func() { rtsp = cariRTSP(ctx, milik) })
	tunggu.Wait()
	if galat != nil {
		peringatan = galat.Error()
	}
	for _, t := range onvif {
		if v380[t.IP] == 0 { // alamat V380 sudah pasti, dan ONVIF-nya memberi alamat tanpa nama pengguna
			tunggu.Go(func() {
				u := alamatOnvif(ctx, t.IP, t.PortOnvif)
				mu.Lock()
				defer mu.Unlock()
				t.URL = u
				l = append(l, t)
			})
		}
	}
	tunggu.Wait()
	for ip, id := range v380 {
		t := onvif[ip]
		t.IP, t.V380, t.IDPerangkat, t.URL, t.PortOnvif = ip, true, id, urlV380(ip, 554), cmp.Or(t.PortOnvif, 8899)
		if t.Nama == "" || t.Nama == "IP-Camera" {
			t.Nama = "Kamera V380"
		}
		l = append(l, t)
	}
	for ip, port := range rtsp {
		if i := slices.IndexFunc(l, func(t Temuan) bool { return t.IP == ip }); i >= 0 {
			l[i].PortRTSP = port
		} else {
			l = append(l, Temuan{IP: ip, PortRTSP: port})
		}
	}
	for i := range l {
		if t := &l[i]; t.PortRTSP > 0 && !t.V380 {
			tunggu.Go(func() {
				if kenaliV380(ctx, t.IP, t.PortRTSP) {
					t.V380, t.Nama, t.URL, t.PortOnvif = true, "Kamera V380", urlV380(t.IP, t.PortRTSP), cmp.Or(t.PortOnvif, 8899)
				}
			})
		}
	}
	tunggu.Wait()
	urutan := func(t Temuan) int { // V380 di depan, lalu yang alamatnya sudah pasti
		switch {
		case t.V380:
			return 0
		case t.URL != "":
			return 1
		}
		return 2
	}
	slices.SortFunc(l, func(a, b Temuan) int {
		return cmp.Or(urutan(a)-urutan(b), netip.MustParseAddr(a.IP).Compare(netip.MustParseAddr(b.IP)))
	})
	return l, peringatan
}

// jagaAlamat memindahkan kamera V380 ke IP barunya saat router mengganti alamatnya. Kamera dikenali dari ID perangkatnya,
// dan pencarian hanya dilakukan kalau ada kamera V380 yang tidak menjawab.
func jagaAlamat(ctx context.Context, s *simpanan, r *perekam) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
		hilang := false
		for _, k := range s.lihat().Kamera {
			host, port := k.alamat()
			if k.IDPerangkat > 0 && !r.tersambung(k.Nama) {
				d := net.Dialer{Timeout: 3 * time.Second}
				c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
				if err != nil {
					hilang = true
				} else {
					c.Close()
				}
			}
		}
		if !hilang {
			continue
		}
		_, siaran := jaringan()
		if ada, err := cariV380(ctx, siaran, portTanya, portJawab); err == nil {
			pindahkan(s, ada)
		}
	}
}

// pindahkan memperbarui IP kamera yang ID-nya ditemukan di alamat lain.
func pindahkan(s *simpanan, ada map[string]int64) {
	baru := map[int64]string{}
	for ip, id := range ada {
		baru[id] = ip
	}
	perlu := func(k *Kamera) string {
		host, _ := k.alamat()
		if ip := baru[k.IDPerangkat]; k.IDPerangkat > 0 && ip != "" && ip != host {
			return ip
		}
		return ""
	}
	if l := s.lihat().Kamera; !slices.ContainsFunc(l, func(k Kamera) bool { return perlu(&k) != "" }) {
		return
	}
	_ = s.ganti(func(x *setelan) error {
		for i := range x.Kamera {
			if ip := perlu(&x.Kamera[i]); ip != "" {
				x.Kamera[i].pindahKe(ip)
			}
		}
		return nil
	})
}
