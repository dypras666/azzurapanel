package main

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const domainUji = "contoh-toko.com" // aktif di Cloudflare tiruan, sedangkan tokobaru.id masih menunggu

func tokenCF(tanda string) string { return "uji_" + tanda + "_" + idAcak() }

// sambungCF menyambungkan panel ke Cloudflare tiruan dan memberi akunnya.
func (u *uji) sambungCF() *akunAwan {
	u.Helper()
	t := tokenCF("biasa")
	if r, isi := u.web("POST", "/api/v1/cloudflare", map[string]any{"token": t}); r.StatusCode != 200 {
		u.Fatalf("sambung: %d %s", r.StatusCode, isi)
	}
	awan.mu.Lock()
	defer awan.mu.Unlock()
	return awan.token[t][0]
}

// aturan memberi tujuan tiap nama di tunnel, "-" untuk nama yang tidak dikenal.
func (x *akunAwan) aturan() map[string]string {
	awan.mu.Lock()
	defer awan.mu.Unlock()
	out := map[string]string{}
	for _, t := range x.tunnel {
		var c struct{ Ingress []aturanCF }
		_ = json.Unmarshal(t.Setel, &c)
		for i, a := range c.Ingress {
			if a.Hostname == "" {
				if a.Hostname = "-"; i != len(c.Ingress)-1 {
					a.Service = "bukan yang terakhir: " + a.Service
				}
			}
			out[a.Hostname] = a.Service
		}
	}
	return out
}

func (x *akunAwan) dns(nama string) (l []rekamanCF) {
	awan.mu.Lock()
	defer awan.mu.Unlock()
	for _, z := range x.zona {
		for _, d := range z.dns {
			if d.Name == nama {
				l = append(l, *d)
			}
		}
	}
	return l
}

func (u *uji) tolak(status int, metode, jalur string, isi any, memuat string) {
	u.Helper()
	if r, b := u.web(metode, jalur, isi); r.StatusCode != status || !strings.Contains(b, memuat) {
		u.Errorf("%s %s %v: %d %s", metode, jalur, isi, r.StatusCode, b)
	}
}

func TestSambungCloudflare(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	u.tolak(409, "GET", "/api/v1/domain", nil, "belum disambungkan")
	u.tolak(409, "POST", "/api/v1/alamat", map[string]any{"host": "a.contoh-toko.com", "tujuan": "port", "port": 3000}, "belum disambungkan")
	for token, memuat := range map[string]string{"": "bukan token", "pendek": "bukan token", strings.Repeat("a1", 18) + "f": "Global API Key", tokenCF("salah"): "tidak dikenal", tokenCF("kurang"): "Cloudflare Tunnel: Edit"} {
		if r, isi := u.web("POST", "/api/v1/cloudflare", map[string]any{"token": token}); r.StatusCode < 400 || r.StatusCode == 401 || !strings.Contains(isi, memuat) {
			t.Errorf("%q: %d %s", token, r.StatusCode, isi)
		}
	}
	if r, _ := u.api("penuh", "POST", "/api/v1/cloudflare", map[string]any{"token": tokenCF("biasa")}); r.StatusCode != 403 {
		t.Errorf("token API tidak boleh menyambungkan Cloudflare: %d", r.StatusCode)
	}
	banyak := tokenCF("banyak")
	_, isi := u.web("POST", "/api/v1/cloudflare", map[string]any{"token": banyak})
	l, _ := urai(t, isi)["pilih"].([]any)
	if len(l) != 2 || u.p.simpan.Lihat().Cloudflare != nil {
		t.Fatalf("harus diminta memilih akun: %s", isi)
	}
	kedua := l[1].(map[string]any)
	if r, isi := u.web("POST", "/api/v1/cloudflare", map[string]any{"token": "Bearer " + banyak + " ", "akun": kedua["id"]}); r.StatusCode != 200 || urai(t, isi)["akun"] != kedua["name"] {
		t.Fatalf("%d %s", r.StatusCode, isi)
	}
	// Token tidak boleh keluar lagi lewat jalan mana pun.
	for _, j := range []string{"/api/v1/saya", "/api/v1/domain", "/api/v1/alamat", "/api/v1/ssl", "/api/v1/riwayat", "/api/v1/setelan", "/api/v1/sistem/periksa"} {
		if r, isi := u.web("GET", j, nil); r.StatusCode != 200 || strings.Contains(isi, banyak) {
			t.Errorf("%s: %d, token ikut terkirim: %v", j, r.StatusCode, strings.Contains(isi, banyak))
		}
	}
	if s, err := os.Stat(filepath.Join(u.p.folder, "panel.json")); err != nil || os.PathSeparator == '/' && s.Mode().Perm() != 0o600 {
		t.Errorf("berkas panel harus tertutup: %v %v", err, s)
	}
	if r, isi := u.web("DELETE", "/api/v1/cloudflare", nil); r.StatusCode != 200 || u.p.simpan.Lihat().Cloudflare != nil {
		t.Errorf("putus: %d %s", r.StatusCode, isi)
	}
}

func TestDNS(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	x := u.sambungCF()
	dns := "/api/v1/domain/" + domainUji + "/dns"
	for _, q := range []struct {
		isi    map[string]any
		status int
		mau    rekamanCF
	}{
		{map[string]any{"jenis": "A", "nama": "kasir", "isi": "192.168.1.50"}, 200, rekamanCF{Type: "A", Name: "kasir." + domainUji, Content: "192.168.1.50", TTL: 1}},
		{map[string]any{"jenis": "A", "nama": "kasir2", "isi": "192.168.1.50", "proxy": true}, 400, rekamanCF{}},
		{map[string]any{"jenis": "A", "nama": "vps", "isi": "198.51.100.9"}, 200, rekamanCF{Type: "A", Name: "vps." + domainUji, Content: "198.51.100.9", Proxied: true, TTL: 1}},
		{map[string]any{"jenis": "A", "nama": "ssh", "isi": "198.51.100.9", "proxy": false, "ttl": 300}, 200, rekamanCF{Type: "A", Name: "ssh." + domainUji, Content: "198.51.100.9", TTL: 300}},
		{map[string]any{"jenis": "A", "nama": "x", "isi": "2001:db8::1"}, 400, rekamanCF{}},
		{map[string]any{"jenis": "AAAA", "nama": "enam", "isi": "2001:db8::1"}, 200, rekamanCF{Type: "AAAA", Name: "enam." + domainUji, Content: "2001:db8::1", Proxied: true, TTL: 1}},
		{map[string]any{"jenis": "CNAME", "nama": "Toko", "isi": "Shops.Contoh.com."}, 200, rekamanCF{Type: "CNAME", Name: "toko." + domainUji, Content: "shops.contoh.com", Proxied: true, TTL: 1}},
		{map[string]any{"jenis": "CNAME", "nama": "x", "isi": "bukan nama"}, 400, rekamanCF{}},
		{map[string]any{"jenis": "MX", "nama": "@", "isi": "mx.zoho.com", "prioritas": 20}, 200, rekamanCF{Type: "MX", Name: domainUji, Content: "mx.zoho.com", TTL: 1}},
		{map[string]any{"jenis": "TXT", "nama": "_dmarc", "isi": `v=DMARC1; p="none"`}, 200, rekamanCF{Type: "TXT", Name: "_dmarc." + domainUji, Content: `"v=DMARC1; p=\"none\""`, TTL: 1}},
		{map[string]any{"jenis": "TXT", "nama": "panjang", "isi": strings.Repeat("a", 300)}, 200, rekamanCF{Type: "TXT", Name: "panjang." + domainUji, Content: `"` + strings.Repeat("a", 255) + `" "` + strings.Repeat("a", 45) + `"`, TTL: 1}},
		{map[string]any{"jenis": "A", "nama": "a b", "isi": "198.51.100.9"}, 400, rekamanCF{}},
		{map[string]any{"jenis": "NS", "nama": "x", "isi": "a.b.com"}, 400, rekamanCF{}},
		{map[string]any{"jenis": "CNAME", "nama": "vps", "isi": "lain.com"}, 409, rekamanCF{}},
	} {
		r, isi := u.web("POST", dns, q.isi)
		if r.StatusCode != q.status {
			t.Errorf("%v: %d %s", q.isi, r.StatusCode, isi)
			continue
		}
		if q.status != 200 {
			continue
		}
		l := x.dns(q.mau.Name)
		y := l[len(l)-1]
		if y.Type != q.mau.Type || y.Content != q.mau.Content || y.Proxied != q.mau.Proxied || y.TTL != q.mau.TTL || (y.Priority != nil) != (y.Type == "MX") {
			t.Errorf("%v menjadi %+v", q.isi, y)
		}
	}
	_, isi := u.api("baca", "GET", dns, nil)
	var h struct{ DNS []RekamanDNS }
	if err := json.Unmarshal([]byte(isi), &h); err != nil {
		t.Fatal(err)
	}
	cari := func(jenis, nama string) RekamanDNS {
		for _, d := range h.DNS {
			if d.Jenis == jenis && d.Nama == nama {
				return d
			}
		}
		t.Fatalf("%s %s tidak ada di daftar", jenis, nama)
		return RekamanDNS{}
	}
	if d := cari("TXT", "panjang."+domainUji); d.Isi != strings.Repeat("a", 300) {
		t.Errorf("TXT panjang harus tampil utuh: %q", d.Isi)
	}
	d := cari("TXT", "_dmarc."+domainUji)
	if d.Isi != `v=DMARC1; p="none"` {
		t.Errorf("TXT: %q", d.Isi)
	}
	// Mengubah satu isian tidak boleh mengubah yang lain.
	if r, isi := u.web("PUT", dns+"/"+d.ID, map[string]any{"ttl": 600}); r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, isi)
	}
	if y := x.dns("_dmarc." + domainUji)[0]; y.Content != `"v=DMARC1; p=\"none\""` || y.TTL != 600 {
		t.Errorf("%+v", y)
	}
	if v := cari("A", "ssh."+domainUji); true {
		if r, isi := u.web("PUT", dns+"/"+v.ID, map[string]any{"isi": "198.51.100.10"}); r.StatusCode != 200 || x.dns("ssh." + domainUji)[0].Proxied {
			t.Errorf("proxy ikut berubah: %d %s", r.StatusCode, isi)
		}
	}
	u.tolak(409, "PUT", dns+"/"+cari("CAA", domainUji).ID, map[string]any{"isi": "x"}, "dasbor Cloudflare")
	if r, _ := u.api("kelola", "DELETE", dns+"/"+d.ID, nil); r.StatusCode != 403 {
		t.Errorf("izin kelola tidak boleh menghapus DNS: %d", r.StatusCode)
	}
	if r, isi := u.web("DELETE", dns+"/"+d.ID, nil); r.StatusCode != 200 || len(x.dns("_dmarc."+domainUji)) != 0 {
		t.Errorf("%d %s", r.StatusCode, isi)
	}
	u.tolak(404, "GET", "/api/v1/domain/bukan-punyaku.com/dns", nil, "tidak ada di akun")

	// Domain baru membawa serta DNS lamanya.
	if h := u.selesai("POST", "/api/v1/domain", map[string]any{"domain": "warung-ku.com"}); h.Keadaan != "selesai" || len(x.dns("warung-ku.com")) != 3 {
		t.Errorf("%+v", h)
	}
	u.tolak(409, "POST", "/api/v1/alamat", map[string]any{"host": "a.warung-ku.com", "tujuan": "port", "port": 3000}, "dana.ns.cloudflare.com dan rob.ns.cloudflare.com")
	if r, isi := u.web("POST", "/api/v1/domain/warung-ku.com/periksa", nil); r.StatusCode != 200 || !strings.Contains(isi, "sudah aktif") {
		t.Errorf("%d %s", r.StatusCode, isi)
	}
	if h := u.selesai("POST", "/api/v1/domain", map[string]any{"domain": "warung-ku.com"}); !strings.Contains(h.Galat, "sudah terdaftar") {
		t.Errorf("%+v", h)
	}
	if _, isi := u.api("baca", "GET", dns, nil); urai(t, isi)["https"] != false {
		t.Errorf("https awalnya mati: %s", isi)
	}
	if r, _ := u.web("PUT", "/api/v1/domain/"+domainUji+"/https", map[string]any{"aktif": true}); r.StatusCode != 200 || x.zona[0].https != "on" {
		t.Errorf("https: %d %s", r.StatusCode, x.zona[0].https)
	}
	if _, isi := u.api("baca", "GET", dns, nil); urai(t, isi)["https"] != true {
		t.Errorf("https harus terbaca nyala: %s", isi)
	}
}

func TestAlamatPublik(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	x := u.sambungCF()
	u.selesai("POST", "/api/v1/aplikasi", map[string]any{"nama": "kasir", "sumber": "web"})
	if r, isi := u.web("POST", "/api/v1/aplikasi", map[string]any{"nama": "pekerja", "sumber": "kosong", "port": 0}); r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, isi)
	}
	host := "kasir." + domainUji

	for _, q := range []struct {
		isi    map[string]any
		status int
		memuat string
	}{
		{map[string]any{"host": host, "tujuan": "aplikasi"}, 400, "isi nama"},
		{map[string]any{"host": host, "tujuan": "aplikasi", "nama": "tidak-ada"}, 404, ""},
		{map[string]any{"host": host, "tujuan": "aplikasi", "nama": "pekerja"}, 409, "tidak memakai port"},
		{map[string]any{"host": host, "tujuan": "container", "nama": "redis"}, 409, "tidak membuka port"},
		{map[string]any{"host": host, "tujuan": "port", "port": 3306}, 409, "MariaDB"},
		{map[string]any{"host": host, "tujuan": "port", "port": 8088}, 409, "AzzuraPanel"},
		{map[string]any{"host": host, "tujuan": "port", "port": 20241}, 409, "AzzuraPanel"},
		{map[string]any{"host": "a.b." + domainUji, "tujuan": "aplikasi", "nama": "kasir"}, 400, "a-b." + domainUji},
		{map[string]any{"host": "kasir.tokobaru.id", "tujuan": "aplikasi", "nama": "kasir"}, 409, "name server"},
		{map[string]any{"host": "kasir.orang-lain.com", "tujuan": "aplikasi", "nama": "kasir"}, 404, "bukan bagian"},
		{map[string]any{"host": "www." + domainUji, "tujuan": "aplikasi", "nama": "kasir"}, 409, "sudah dipakai rekaman DNS CNAME"},
	} {
		u.tolak(q.status, "POST", "/api/v1/alamat", q.isi, q.memuat)
	}
	if r, _ := u.api("kelola", "POST", "/api/v1/alamat", map[string]any{"host": host, "tujuan": "aplikasi", "nama": "kasir"}); r.StatusCode != 403 {
		t.Errorf("membuka ke internet butuh izin penuh: %d", r.StatusCode)
	}
	if len(x.tunnel) != 0 {
		t.Error("tunnel tidak boleh dibuat sebelum ada yang dibuka")
	}

	h := u.selesai("POST", "/api/v1/alamat", map[string]any{"host": " https://" + strings.ToUpper(host) + "/ ", "tujuan": "aplikasi", "nama": "kasir"})
	if h.Keadaan != "selesai" || h.Hasil.(map[string]any)["menjawab"] != true {
		t.Fatalf("%+v", h)
	}
	if a := x.aturan(); len(a) != 2 || a[host] != "http://127.0.0.1:3000" || a["-"] != "http_status:404" {
		t.Errorf("%v", a)
	}
	var tunnel *tunnelAwan
	for _, y := range x.tunnel {
		tunnel = y
	}
	if d := x.dns(host); len(d) != 1 || d[0].Type != "CNAME" || !d[0].Proxied || d[0].Content != tunnel.ID+".cfargotunnel.com" {
		t.Errorf("%+v", d)
	}
	if k := u.p.tunnel.Keadaan(contextUji, false); k.Keadaan != "jalan" {
		t.Errorf("%+v", k)
	}
	u.tolak(409, "POST", "/api/v1/alamat", map[string]any{"host": host, "tujuan": "aplikasi", "nama": "kasir"}, "sudah menjadi alamat publik")
	id := x.dns(host)[0].ID
	u.tolak(409, "DELETE", "/api/v1/domain/"+domainUji+"/dns/"+id, nil, "milik alamat publik")
	u.tolak(409, "PUT", "/api/v1/domain/"+domainUji+"/dns/"+id, map[string]any{"isi": "x.com"}, "milik alamat publik")

	// Aturan yang ditambahkan sendiri di dasbor Cloudflare tidak boleh hilang, begitu juga setelan lain di tunnel itu.
	awan.mu.Lock()
	tunnel.Setel = json.RawMessage(`{"ingress":[{"hostname":"` + host + `","service":"http://127.0.0.1:3000"},{"hostname":"nas.contoh-toko.com","service":"http://192.168.1.9:80","originRequest":{"noTLSVerify":true}},{"service":"http_status:503"}],"warp-routing":{"enabled":true}}`)
	awan.mu.Unlock()
	if h := u.selesai("POST", "/api/v1/alamat", map[string]any{"host": "www." + domainUji, "tujuan": "container", "nama": "situs", "timpa": true}); h.Keadaan != "selesai" {
		t.Fatalf("%+v", h)
	}
	if a := x.aturan(); len(a) != 4 || a["www."+domainUji] != "http://127.0.0.1:8080" || a["nas."+domainUji] == "" || a["-"] != "http_status:503" {
		t.Errorf("%v", a)
	}
	if s := string(tunnel.Setel); !strings.Contains(s, "warp-routing") || !strings.Contains(s, "noTLSVerify") {
		t.Errorf("setelan lain hilang: %s", s)
	}
	if d := x.dns("www." + domainUji); len(d) != 1 || d[0].Content != tunnel.ID+".cfargotunnel.com" {
		t.Errorf("rekaman lama harus terganti: %+v", d)
	}

	// Aplikasi berganti port: tujuannya ikut. Aplikasi tanpa port tidak boleh ditinggal dengan alamat.
	u.tolak(409, "PUT", "/api/v1/aplikasi/kasir", map[string]any{"port": 0}, "alamat publik")
	if h := u.selesai("PUT", "/api/v1/aplikasi/kasir", map[string]any{"port": 3055}); h.Keadaan != "selesai" || x.aturan()[host] != "http://127.0.0.1:3055" {
		t.Errorf("%+v %v", h, x.aturan())
	}
	// Port milik alamat publik tidak boleh diambil program lain.
	if r, isi := u.web("POST", "/api/v1/aplikasi", map[string]any{"nama": "lain", "sumber": "web", "port": 8080}); r.StatusCode != 409 {
		t.Errorf("%d %s", r.StatusCode, isi)
	}

	// Menghapus aplikasi dan container sekaligus menutup alamatnya.
	if r, isi := u.web("DELETE", "/api/v1/aplikasi/kasir", nil); r.StatusCode >= 300 {
		t.Fatalf("%d %s", r.StatusCode, isi)
	} else if r.StatusCode == 202 {
		u.tungguTugas(isi)
	}
	if a := x.aturan(); a[host] != "" || len(x.dns(host)) != 0 || a["www."+domainUji] == "" {
		t.Errorf("alamat aplikasi yang dihapus masih terbuka: %v %v", a, x.dns(host))
	}
	if r, isi := u.web("DELETE", "/api/v1/container/situs", nil); r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, isi)
	}
	if a := x.aturan(); len(a) != 2 || a["nas."+domainUji] == "" || len(x.dns("www."+domainUji)) != 0 {
		t.Errorf("%v", a)
	}
	if k := u.p.tunnel.Keadaan(contextUji, false); k.Keadaan != "berhenti" {
		t.Errorf("tanpa alamat, cloudflared harus berhenti: %+v", k)
	}
	if n := len(u.p.simpan.Lihat().Cloudflare.Alamat); n != 0 {
		t.Errorf("masih tercatat %d alamat", n)
	}

	// Tunnel yang dihapus lewat dasbor dibuat lagi.
	awan.mu.Lock()
	delete(x.tunnel, tunnel.ID)
	awan.mu.Unlock()
	if h := u.selesai("POST", "/api/v1/alamat", map[string]any{"host": "pantau." + domainUji, "tujuan": "container", "nama": "pantau"}); h.Keadaan != "selesai" || len(x.tunnel) != 1 {
		t.Errorf("%+v", h)
	}
	if r, isi := u.web("DELETE", "/api/v1/cloudflare", nil); r.StatusCode != 200 || len(x.dns("pantau."+domainUji)) != 0 {
		t.Errorf("%d %s", r.StatusCode, isi)
	}
	for _, y := range x.tunnel {
		if y.Hapus == nil {
			t.Error("tunnel tidak dihapus saat Cloudflare diputus")
		}
	}
}

func TestTunnelGagal(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	x := u.sambungCF()
	m := u.p.tunnel.(*tunnelDemo)
	m.gagal = true
	h := u.selesai("POST", "/api/v1/alamat", map[string]any{"host": "uji." + domainUji, "tujuan": "port", "port": 3000})
	if h.Keadaan != "gagal" || !strings.Contains(h.Galat, "Unable to establish connection") {
		t.Errorf("%+v", h)
	}
	_, isi := u.web("GET", "/api/v1/sistem/periksa", nil)
	if !strings.Contains(isi, "Alamat publik tidak bisa dibuka") {
		t.Errorf("tunnel yang putus harus dilaporkan: %s", isi)
	}
	m.mu.Lock()
	m.gagal = false
	m.mu.Unlock()
	if h := u.selesai("POST", "/api/v1/tunnel/ulang", nil); h.Keadaan != "selesai" || x.aturan()["uji."+domainUji] == "" {
		t.Errorf("%+v", h)
	}
}

// cloudflared yang tidak sempat berjalan tidak boleh dilaporkan sebagai masalah internet.
func TestGagalJalan(t *testing.T) {
	t.Parallel()
	const awal = "2026-12-23T20:07:58+07:00 kotak "
	for _, u := range []struct{ log, mau string }{
		{awal + "systemd[1]: Starting azzurapanel-tunnel-cepat.service - Cloudflare Tunnel untuk alamat sementara...\n" +
			awal + "(udflared)[412]: azzurapanel-tunnel-cepat.service: Failed to set up user namespacing: No such file or directory\n" +
			awal + "(udflared)[412]: azzurapanel-tunnel-cepat.service: Failed at step USER spawning /opt/azzurapanel/cloudflared/cloudflared: No such file or directory\n" +
			awal + "systemd[1]: azzurapanel-tunnel-cepat.service: Main process exited, code=exited, status=217/USER\n" +
			awal + "systemd[1]: azzurapanel-tunnel-cepat.service: Failed with result 'exit-code'.\n" +
			awal + "systemd[1]: Failed to start azzurapanel-tunnel-cepat.service - Cloudflare Tunnel untuk alamat sementara.\n",
			"Failed at step USER spawning /opt/azzurapanel/cloudflared/cloudflared: No such file or directory"},
		{awal + "systemd[1]: Started azzurapanel-tunnel-cepat.service - Cloudflare Tunnel untuk alamat sementara.\n" +
			awal + "cloudflared[77]: open /run/credentials/azzurapanel-tunnel-cepat.service/cepat.yml: no such file or directory\n" +
			awal + "systemd[1]: azzurapanel-tunnel-cepat.service: Main process exited, code=exited, status=1/FAILURE\n" +
			awal + "systemd[1]: azzurapanel-tunnel-cepat.service: Failed with result 'exit-code'.\n",
			"open /run/credentials/azzurapanel-tunnel-cepat.service/cepat.yml: no such file or directory"},
		{awal + "cloudflared[77]: 2026-12-23T13:14:06Z INF Requesting new quick Tunnel on trycloudflare.com...\n" +
			awal + "cloudflared[77]: 2026-12-23T13:14:09Z ERR Unable to establish connection with Cloudflare edge error=\"dial tcp: i/o timeout\"\n" +
			awal + "systemd[1]: azzurapanel-tunnel-cepat.service: Main process exited, code=exited, status=1/FAILURE\n", ""},
		{awal + "cloudflared[77]: 2026-12-23T13:14:06Z INF Requesting new quick Tunnel on trycloudflare.com...\n", ""},
		{"", ""},
	} {
		if s := gagalJalan(u.log); s != u.mau {
			t.Errorf("gagalJalan = %q, mau %q", s, u.mau)
		}
	}
}

func TestTunnelCepat(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	u.tolak(409, "POST", "/api/v1/tunnel/cepat", map[string]any{"tujuan": "port", "port": 3306}, "MariaDB")
	h := u.selesai("POST", "/api/v1/tunnel/cepat", map[string]any{"tujuan": "container", "nama": "situs"})
	a, _ := h.Hasil.(map[string]any)["alamat"].(string)
	if h.Keadaan != "selesai" || !strings.HasSuffix(a, ".trycloudflare.com") {
		t.Fatalf("%+v", h)
	}
	host := strings.TrimPrefix(a, "https://")
	if u.p.hostSah(host) {
		t.Error("alamat aplikasi tidak boleh membuka panel")
	}
	if r, isi := u.web("DELETE", "/api/v1/tunnel/cepat", nil); r.StatusCode != 200 || u.p.simpan.Lihat().Cepat != nil {
		t.Errorf("%d %s", r.StatusCode, isi)
	}
	h = u.selesai("POST", "/api/v1/tunnel/cepat", map[string]any{"tujuan": "panel"})
	host = strings.TrimPrefix(h.Hasil.(map[string]any)["alamat"].(string), "https://")
	if !u.p.hostSah(host) || !u.p.simpan.Lihat().panelDiInternet() {
		t.Error("panel harus bisa dibuka lewat alamat sementaranya")
	}
	u.tolak(409, "POST", "/api/v1/sandi", map[string]any{"lama": sandiUji, "baru": "pendek123"}, "terbuka ke internet")
	// Tertutup sendiri, misalnya setelah 24 jam atau STB dinyalakan ulang.
	_ = u.p.tunnel.Hentikan(contextUji, true)
	u.p.jagaDomain(contextUji, time.Now())
	if u.p.hostSah(host) || u.p.simpan.Lihat().Cepat != nil {
		t.Error("alamat yang sudah tertutup harus dilupakan")
	}
}

func TestPanelDariInternet(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	x := u.sambungCF()
	host := "panel." + domainUji
	buka := map[string]any{"host": host, "tujuan": "panel"}
	_ = u.p.simpan.Ubah(func(d *Data) error { d.SandiKuat = false; return nil })
	u.tolak(409, "POST", "/api/v1/alamat", buka, "minimal 12 huruf")
	_ = u.p.simpan.Ubah(func(d *Data) error { d.SandiKuat = true; return nil })

	s := httptest.NewServer(u.p.lewatTunnel())
	defer s.Close()
	minta := func(metode, jalur string, isi any, ubah ...func(*http.Request)) (*http.Response, string) {
		t.Helper()
		lama := u.s
		u.s = s
		defer func() { u.s = lama }()
		return u.minta(metode, jalur, isi, append([]func(*http.Request){func(r *http.Request) {
			r.Host = host
			r.Header.Set("CF-Connecting-IP", "203.0.113.77")
			r.Header.Set("X-Forwarded-Proto", "https")
		}}, ubah...)...)
	}
	if r, _ := minta("GET", "/", nil); r.StatusCode != 421 {
		t.Errorf("sebelum dibuka: %d", r.StatusCode)
	}
	if h := u.selesai("POST", "/api/v1/alamat", buka); h.Keadaan != "selesai" || x.aturan()[host] != "unix:"+SoketTunnel {
		t.Fatalf("%+v %v", h, x.aturan())
	}
	if r, _ := minta("GET", "/", nil); r.StatusCode != 200 || r.Header.Get("Strict-Transport-Security") == "" {
		t.Errorf("%d %v", r.StatusCode, r.Header)
	}
	polos := func(r *http.Request) { r.Header.Set("X-Forwarded-Proto", "http") }
	if r, _ := minta("GET", "/?a=1", nil, polos); r.StatusCode != 307 || r.Header.Get("Location") != "https://"+host+"/?a=1" {
		t.Errorf("%d %v", r.StatusCode, r.Header)
	}
	if r, _ := minta("POST", "/api/v1/masuk", map[string]any{"sandi": sandiUji}, tajukWeb, polos); r.StatusCode != 403 {
		t.Errorf("sandi lewat http: %d", r.StatusCode)
	}
	r, isi := minta("POST", "/api/v1/masuk", map[string]any{"sandi": sandiUji}, tajukWeb)
	if r.StatusCode != 200 || len(r.Cookies()) != 1 || !r.Cookies()[0].Secure || !strings.HasPrefix(r.Cookies()[0].Name, "__Host-") {
		t.Fatalf("%d %s %v", r.StatusCode, isi, r.Cookies())
	}
	kue := r.Cookies()[0]
	_, isi = minta("GET", "/api/v1/saya", nil, func(r *http.Request) { r.AddCookie(kue) })
	if m := urai(t, isi); m["masuk"] != true || m["dari_internet"] != true || m["tepercaya"] != true || m["ip"] != ipDemo {
		t.Errorf("%s", isi)
	}
	_, isi = u.web("GET", "/api/v1/riwayat", nil)
	if !strings.Contains(isi, "203.0.113.77") {
		t.Errorf("riwayat harus mencatat IP pengunjung yang sebenarnya: %s", isi)
	}
	// Di jaringan rumah, tajuk Cloudflare bisa dipalsukan siapa saja, jadi diabaikan.
	r, _ = u.minta("POST", "/api/v1/masuk", map[string]any{"sandi": sandiUji}, tajukWeb, func(r *http.Request) {
		r.Header.Set("CF-Connecting-IP", "198.51.100.200")
		r.Header.Set("X-Forwarded-Proto", "https")
	})
	if _, isi = u.web("GET", "/api/v1/riwayat", nil); r.Cookies()[0].Secure || strings.Contains(isi, "198.51.100.200") {
		t.Error("tajuk palsu dari jaringan rumah dipercaya")
	}

	// Penebak yang berganti-ganti alamat dihentikan, sementara pemiliknya tetap bisa masuk dari rumah.
	tahan := 0
	for i := 0; i < 60; i++ {
		r, _ := minta("POST", "/api/v1/masuk", map[string]any{"sandi": "tebakan"}, tajukWeb, func(r *http.Request) { r.Header.Set("CF-Connecting-IP", fmt.Sprintf("198.51.100.%d", i)) })
		if r.StatusCode == 429 {
			tahan++
		}
	}
	if tahan != 60-maksGagalLuar {
		t.Errorf("%d dari 60 tebakan ditahan", tahan)
	}
	if r, _ := minta("POST", "/api/v1/masuk", map[string]any{"sandi": sandiUji}, tajukWeb); r.StatusCode != 429 {
		t.Errorf("harus ditahan dulu: %d", r.StatusCode)
	}
	if r, isi := u.minta("POST", "/api/v1/masuk", map[string]any{"sandi": sandiUji}, tajukWeb); r.StatusCode != 200 {
		t.Errorf("dari jaringan rumah harus tetap bisa: %d %s", r.StatusCode, isi)
	}
	// Satu pelanggan IPv6 punya jutaan alamat, jadi dihitung per jaringan.
	b := buatPembatas()
	for i := 0; i < 20; i++ {
		b.Gagal(fmt.Sprintf("2001:db8:1:2::%x", i))
	}
	if b.Sisa("2001:db8:1:2:ffff::1") == 0 || b.Sisa("2001:db8:1:3::1") != 0 {
		t.Error("pembatas IPv6")
	}
	if r, _ := u.web("DELETE", "/api/v1/alamat/"+host, nil); r.StatusCode != 200 || u.p.hostSah(host) {
		t.Errorf("setelah dilepas: %d", r.StatusCode)
	}
}

func TestSSL(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	x := u.sambungCF()
	u.p.portAman = 8443
	host := "stb." + domainUji
	bersih := func() {
		t.Helper()
		if l := x.dns("_acme-challenge." + host); len(l) != 0 {
			t.Errorf("rekaman bukti tertinggal: %+v", l)
		}
	}
	u.tolak(409, "POST", "/api/v1/ssl", map[string]any{"host": "www." + domainUji}, "sudah dipakai rekaman DNS")
	u.tolak(404, "POST", "/api/v1/ssl", map[string]any{"host": "stb.orang-lain.com"}, "bukan bagian")

	// Buktinya tidak pernah terlihat: tidak ada yang boleh tertinggal.
	awan.mu.Lock()
	awan.tolakTXT = 2
	awan.mu.Unlock()
	if h := u.selesai("POST", "/api/v1/ssl", map[string]any{"host": host}); h.Keadaan != "gagal" || !strings.Contains(h.Galat, "belum terlihat") {
		t.Errorf("%+v", h)
	}
	if bersih(); len(x.dns(host)) != 0 || len(u.p.simpan.Lihat().SSL) != 0 {
		t.Error("nama yang gagal harus dibersihkan")
	}
	// Terlihat di percobaan kedua.
	awan.mu.Lock()
	awan.tolakTXT = 1
	awan.mu.Unlock()
	if h := u.selesai("POST", "/api/v1/ssl", map[string]any{"host": host}); h.Keadaan != "selesai" {
		t.Fatalf("%+v", h)
	}
	bersih()
	if d := x.dns(host); len(d) != 1 || d[0].Type != "A" || d[0].Content != ipDemo || d[0].Proxied {
		t.Errorf("%+v", d)
	}
	cadangan, err := sertifikat(t.TempDir(), "azzura")
	if err != nil {
		t.Fatal(err)
	}
	ambil := u.p.pilihSertifikat(cadangan)
	if c, _ := ambil(&tls.ClientHelloInfo{ServerName: strings.ToUpper(host)}); c.Leaf == nil || c.Leaf.VerifyHostname(host) != nil || len(c.Certificate) != 2 {
		t.Error("sertifikat untuk nama itu harus lengkap dengan perantaranya")
	}
	for _, n := range []string{"", "lain." + domainUji} {
		if c, _ := ambil(&tls.ClientHelloInfo{ServerName: n}); c.Certificate[0][20] != cadangan.Certificate[0][20] || &c.Certificate[0][0] != &cadangan.Certificate[0][0] {
			t.Errorf("%q harus memakai sertifikat buatan sendiri", n)
		}
	}
	// http di nama itu dialihkan, sedangkan lewat IP tidak.
	if r, _ := u.minta("GET", "/api", nil, func(r *http.Request) { r.Host = host + ":8088" }); r.StatusCode != 307 || r.Header.Get("Location") != "https://"+host+":8443/api" || r.Header.Get("Strict-Transport-Security") != "" {
		t.Errorf("%d %v", r.StatusCode, r.Header)
	}
	if r, _ := u.minta("GET", "/", nil, func(r *http.Request) { r.Host = "192.168.1.50:8088" }); r.StatusCode != 200 {
		t.Errorf("lewat IP: %d", r.StatusCode)
	}
	_, isi := u.api("baca", "GET", "/api/v1/ssl", nil)
	if m := urai(t, isi)["rumah"].([]any)[0].(map[string]any); m["berlaku"] != true || m["alamat"] != "https://"+host+":8443" || !strings.Contains(m["penerbit"].(string), "Let's Encrypt") {
		t.Errorf("%s", isi)
	}
	u.tolak(409, "POST", "/api/v1/ssl/"+host+"/perbarui", nil, "baru saja dibuat")

	// Bukan waktunya diperpanjang, lalu waktunya diperpanjang.
	lihat := func() SertifikatLokal { return u.p.simpan.Lihat().SSL[0] }
	lama, kini := lihat().Mulai, time.Date(2026, 12, 23, 10, 5, 0, 0, time.UTC)
	seri := func() string { return u.p.sertifikatUntuk(host).Leaf.SerialNumber.String() }
	s := seri()
	if u.p.jagaDomain(contextUji, kini); seri() != s {
		t.Error("diperpanjang padahal masih baru")
	}
	_ = u.p.ubahSSL(host, func(s *SertifikatLokal) {
		s.Mulai, s.Habis = time.Now().Add(-70*24*time.Hour), time.Now().Add(20*24*time.Hour)
	})
	awan.mu.Lock()
	awan.tolakTXT = 2
	awan.mu.Unlock()
	if u.p.jagaDomain(contextUji, kini); lihat().Galat == "" || !lihat().CobaLagi.After(kini.Add(5*time.Hour)) || seri() != s {
		t.Errorf("gagal diperpanjang harus dicatat dan dicoba lagi nanti: %+v", lihat())
	}
	if _, isi := u.web("GET", "/api/v1/sistem/periksa", nil); !strings.Contains(isi, "belum bisa diperpanjang") {
		t.Errorf("%s", isi)
	}
	if u.p.jagaDomain(contextUji, kini.Add(time.Hour)); seri() != s {
		t.Error("dicoba lagi terlalu cepat")
	}
	if u.p.jagaDomain(contextUji, kini.Add(7*time.Hour)); seri() == s || lihat().Galat != "" || lihat().Mulai.Before(lama) {
		t.Errorf("harus diperpanjang: %+v", lihat())
	}
	bersih()
	// STB mendapat IP lain dari router.
	_ = u.p.ubahSSL(host, func(s *SertifikatLokal) { s.IP = "192.168.1.200" })
	awan.mu.Lock()
	for _, z := range x.zona {
		for _, d := range z.dns {
			if d.Name == host {
				d.Content = "192.168.1.200"
			}
		}
	}
	awan.mu.Unlock()
	if u.p.jagaDomain(contextUji, kini); lihat().IP != ipDemo || x.dns(host)[0].Content != ipDemo {
		t.Errorf("%+v %+v", lihat(), x.dns(host))
	}
	// Dimuat lagi setelah panel dinyalakan ulang.
	p2, err := buatPanel(u.p.folder, buatDemo().alat(u.p.folder))
	if err != nil || p2.sertifikatUntuk(host) == nil {
		t.Errorf("sertifikat hilang setelah panel mulai lagi: %v", err)
	}
	u.tolak(409, "DELETE", "/api/v1/domain/"+domainUji+"/dns/"+x.dns(host)[0].ID, nil, "dipakai sertifikat")
	if r, isi := u.web("DELETE", "/api/v1/ssl/"+host, nil); r.StatusCode != 200 || u.p.sertifikatUntuk(host) != nil || len(x.dns(host)) != 0 {
		t.Errorf("%d %s", r.StatusCode, isi)
	}
	if l, _ := filepath.Glob(filepath.Join(u.p.folderSSL(), "*.pem")); len(l) != 0 {
		t.Errorf("berkas sertifikat tertinggal: %v", l)
	}
	if !slices.Equal(jedaSebar, []time.Duration{0, 0}) {
		t.Error("jeda uji berubah")
	}
}
