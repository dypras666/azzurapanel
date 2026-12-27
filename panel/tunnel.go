package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Alamat publik membuka panel, aplikasi, atau container ke internet lewat Cloudflare Tunnel. STB yang menghubungi Cloudflare,
// jadi tidak perlu IP publik dan tidak ada port yang dibuka di router.

// AlamatPublik adalah satu nama di internet beserta tujuannya di STB.
type AlamatPublik struct {
	Host   string    `json:"host"`
	Tujuan string    `json:"tujuan"`         // panel, aplikasi, container, port
	Nama   string    `json:"nama,omitempty"` // nama aplikasi atau container
	Port   int       `json:"port,omitempty"`
	Domain string    `json:"domain,omitempty"`
	ZonaID string    `json:"zona_id,omitempty"`
	DNS    string    `json:"dns,omitempty"`   // ID rekaman DNS-nya
	Catat  bool      `json:"catat,omitempty"` // lalu lintasnya dicatat, jadi lewat pintu panel walau WAF mati
	Dibuat time.Time `json:"dibuat"`
}

func (a AlamatPublik) layanan() string {
	if a.Tujuan == "panel" {
		return "unix:" + SoketTunnel
	}
	return "http://127.0.0.1:" + strconv.Itoa(a.Port)
}

// hostPort memberi alamat publik yang membuka satu port STB, kosong kalau tidak ada. Alamat tetap didahulukan.
func (d Data) hostPort(port int) string {
	if d.Cloudflare != nil {
		for _, a := range d.Cloudflare.Alamat {
			if a.Tujuan != "panel" && a.Port == port {
				return a.Host
			}
		}
	}
	if d.Cepat != nil && d.Cepat.Tujuan != "panel" && d.Cepat.Port == port {
		return d.Cepat.Host
	}
	return ""
}

func (a AlamatPublik) sebutan() string {
	switch a.Tujuan {
	case "panel":
		return "panel ini"
	case "port":
		return "port " + strconv.Itoa(a.Port)
	}
	return a.Tujuan + " " + a.Nama
}

// ---- permintaan yang datang lewat tunnel ----

type tandaTunnel struct{}

// lewatTunnel melayani soket yang hanya bisa dipakai cloudflared. Hanya di sini IP dan skema yang disebut Cloudflare dipercaya.
func (p *Panel) lewatTunnel() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), tandaTunnel{}, true)))
	})
}

func dariTunnel(r *http.Request) bool  { return r.Context().Value(tandaTunnel{}) != nil }
func terenkripsi(r *http.Request) bool { return r.TLS != nil || dariTunnel(r) }

func ipDari(r *http.Request) string {
	if dariTunnel(r) {
		if ip, err := netip.ParseAddr(r.Header.Get("CF-Connecting-IP")); err == nil {
			return ip.Unmap().String()
		}
		return "internet"
	}
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

// soketTunnel menerima soket yang dibukakan systemd lewat azzurapanel.socket. Kosong kalau panel dijalankan tanpa itu.
func soketTunnel() (net.Listener, error) {
	if os.Getenv("LISTEN_PID") != strconv.Itoa(os.Getpid()) || os.Getenv("LISTEN_FDS") != "1" {
		return nil, nil
	}
	for _, k := range []string{"LISTEN_PID", "LISTEN_FDS", "LISTEN_FDNAMES"} {
		_ = os.Unsetenv(k)
	}
	f := os.NewFile(3, "tunnel")
	defer f.Close() // salinannya dipakai Listener dan tidak ikut terbawa ke program yang dipanggil panel
	return net.FileListener(f)
}

// keHTTPS mengalihkan ke alamat yang terenkripsi: selalu untuk pengunjung dari internet, dan di jaringan rumah kalau namanya punya sertifikat.
func (p *Panel) keHTTPS(w http.ResponseWriter, r *http.Request) bool {
	h, tujuan := namaHost(r.Host), ""
	if dariTunnel(r) {
		if r.Header.Get("X-Forwarded-Proto") != "http" {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
			return false
		}
		tujuan = "https://" + h
	} else {
		if r.TLS != nil || p.portAman == 0 || p.sertifikatUntuk(h) == nil {
			return false
		}
		tujuan = fmt.Sprintf("https://%s:%d", h, p.portAman)
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if !dariTunnel(r) {
			return false
		}
		tulisGalat(w, galat(403, "pakai %s", tujuan))
		return true
	}
	http.Redirect(w, r, tujuan+r.URL.RequestURI(), http.StatusTemporaryRedirect)
	return true
}

func namaHost(s string) string {
	if h, _, err := net.SplitHostPort(s); err == nil {
		s = h
	}
	return strings.ToLower(strings.TrimSuffix(strings.Trim(s, "[]"), "."))
}

// hostPublik menjawab apakah nama ini dibuatkan panel untuk membuka panel itu sendiri.
func (d Data) hostPublik(h string) bool {
	if d.Cepat != nil && d.Cepat.Tujuan == "panel" && d.Cepat.Host == h {
		return true
	}
	if d.Cloudflare != nil && slices.ContainsFunc(d.Cloudflare.Alamat, func(a AlamatPublik) bool { return a.Tujuan == "panel" && a.Host == h }) {
		return true
	}
	return slices.ContainsFunc(d.SSL, func(s SertifikatLokal) bool { return s.Host == h })
}

// ---- mengatur tunnel ----

const (
	tungguTombolDomain = 20 * time.Second // yang ditunggu orang di depan layar
	tungguTugasDomain  = 5 * time.Minute
)

// gilirDomain menunggu giliran mengubah tunnel, alamat publik, atau sertifikat, karena perubahannya tidak boleh saling menimpa.
func (p *Panel) gilirDomain(ctx context.Context, tunggu time.Duration) (selesai func(), err error) {
	lepas := sync.OnceFunc(func() { <-p.giliran })
	select {
	case p.giliran <- struct{}{}:
		return lepas, nil
	default:
	}
	t := time.NewTimer(tunggu)
	defer t.Stop()
	select {
	case p.giliran <- struct{}{}:
		return lepas, nil
	case <-t.C:
	case <-ctx.Done():
	}
	return nil, galat(409, "masih ada perubahan domain yang berjalan. Coba lagi sebentar lagi")
}

func namaTunnel(host string) string { return "azzurapanel-" + host }

type aturanCF struct {
	Hostname string          `json:"hostname,omitempty"`
	Path     string          `json:"path,omitempty"`
	Service  string          `json:"service"`
	Asal     json.RawMessage `json:"originRequest,omitempty"`
}

// terapkanTunnel menulis tujuan semua alamat ke Cloudflare. Aturan yang ditambahkan sendiri lewat dasbor Cloudflare dibiarkan.
func (p *Panel) terapkanTunnel(ctx context.Context) error {
	c, a, err := p.cf()
	if err != nil {
		return err
	}
	jalur := "/accounts/" + a.ID + "/cfd_tunnel/" + a.Tunnel + "/configurations"
	var kini struct{ Config map[string]json.RawMessage }
	if _, err := c.minta(ctx, "GET", jalur, nil, &kini); err != nil {
		return err
	}
	lama, milik := []aturanCF{}, map[string]bool{}
	if x := kini.Config["ingress"]; len(x) > 0 {
		if err := json.Unmarshal(x, &lama); err != nil {
			return galat(502, "setelan tunnel di Cloudflare tidak terbaca")
		}
	}
	for _, h := range a.Diterapkan {
		milik[h] = true
	}
	aturan, nama := []aturanCF{}, []string{}
	for _, x := range a.Alamat {
		milik[x.Host] = true
		aturan, nama = append(aturan, aturanCF{Hostname: x.Host, Service: p.layananAlamat(x)}), append(nama, x.Host)
	}
	akhir := aturanCF{Service: "http_status:404"} // wajib ada: menjawab nama yang tidak dikenal
	for _, x := range lama {
		if x.Hostname == "" && x.Path == "" {
			akhir = x
		} else if !milik[x.Hostname] {
			aturan = append(aturan, x)
		}
	}
	b, err := json.Marshal(append(aturan, akhir))
	if err != nil {
		return err
	}
	if kini.Config == nil {
		kini.Config = map[string]json.RawMessage{}
	}
	kini.Config["ingress"] = b
	// Dicatat sebelum dan sesudah, jadi aturan yang tertinggal karena sambungan putus tetap dikenali sebagai milik panel.
	semua := slices.Compact(slices.Sorted(slices.Values(append(append([]string{}, a.Diterapkan...), nama...))))
	if err := p.ubahCF(func(a *AkunCloudflare) error { a.Diterapkan, a.Tertunda = semua, true; return nil }); err != nil {
		return err
	}
	if _, err := c.minta(ctx, "PUT", jalur, map[string]any{"config": kini.Config}, nil); err != nil {
		return err
	}
	return p.ubahCF(func(a *AkunCloudflare) error { a.Diterapkan, a.Tertunda = nama, false; return nil })
}

// siapkanTunnel memasang cloudflared dan membuat tunnel di Cloudflare kalau belum ada.
func (p *Panel) siapkanTunnel(ctx context.Context, lapor func(string)) error {
	if p.tunnel.Versi() == "" {
		if err := p.tunnel.Pasang(ctx, false, lapor); err != nil {
			return err
		}
	}
	c, a, err := p.cf()
	if err != nil {
		return err
	}
	if a.Tunnel != "" {
		var t struct {
			Dihapus *time.Time `json:"deleted_at"`
		}
		_, err := c.minta(ctx, "GET", "/accounts/"+a.ID+"/cfd_tunnel/"+a.Tunnel, nil, &t)
		if err == nil && t.Dihapus == nil {
			return nil
		}
		if err != nil && statusGalat(err) != 404 {
			return err
		}
		// Terhapus lewat dasbor Cloudflare, jadi dibuat lagi.
	}
	lapor("Membuat tunnel di Cloudflare")
	var t struct{ ID string }
	nama := namaTunnel(p.host) + "-" + hex.EncodeToString(acak(2))
	if _, err := c.minta(ctx, "POST", "/accounts/"+a.ID+"/cfd_tunnel", map[string]string{"name": nama, "config_src": "cloudflare"}, &t); err != nil {
		return err
	}
	if err := p.ubahCF(func(a *AkunCloudflare) error { a.Tunnel, a.NamaTunnel, a.Diterapkan = t.ID, nama, nil; return nil }); err != nil {
		return err
	}
	for _, x := range a.Alamat { // rekaman DNS lama masih menunjuk ke tunnel yang sudah hilang
		if x.DNS != "" {
			if _, err := c.minta(ctx, "PATCH", "/zones/"+x.ZonaID+"/dns_records/"+x.DNS, map[string]string{"content": tujuanDNS(t.ID)}, nil); err != nil && statusGalat(err) != 404 {
				return err
			}
		}
	}
	return p.nyalakanTunnel(ctx)
}

func tujuanDNS(tunnel string) string { return tunnel + ".cfargotunnel.com" }

func (p *Panel) nyalakanTunnel(ctx context.Context) error {
	c, a, err := p.cf()
	if err != nil {
		return err
	}
	var token string
	if _, err := c.minta(ctx, "GET", "/accounts/"+a.ID+"/cfd_tunnel/"+a.Tunnel+"/token", nil, &token); err != nil {
		return err
	}
	return p.tunnel.Nyalakan(ctx, false, token)
}

// tungguTunnel menunggu sampai cloudflared tersambung ke Cloudflare.
func (p *Panel) tungguTunnel(ctx context.Context, cepat bool) (KeadaanTunnel, error) {
	var k KeadaanTunnel
	for i := 0; i < 50; i++ {
		if k = p.tunnel.Keadaan(ctx, cepat); k.Keadaan == "jalan" && k.Sambungan > 0 && (!cepat || k.Host != "") {
			return k, nil
		}
		if k.Keadaan == "gagal" && i > 3 {
			break
		}
		if tidur(ctx, jedaTunnel); ctx.Err() != nil {
			return k, ctx.Err()
		}
	}
	l, _ := p.tunnel.Log(ctx, cepat, 40)
	if s := gagalJalan(l); s != "" && k.Keadaan == "gagal" {
		return k, galat(502, "cloudflared berhenti sebelum sempat tersambung, jadi ini bukan soal internet. Catatan terakhirnya: %s", s)
	}
	return k, galat(502, "cloudflared tidak bisa tersambung ke Cloudflare. Periksa internet STB.%s", alasanTunnel(l))
}

var jedaTunnel = time.Second // dipendekkan saat uji

// gagalJalan mengambil baris terakhir yang berarti saat cloudflared berhenti tanpa sempat melapor sendiri, misalnya
// programnya rusak atau kotak pasirnya ditolak kernel. Tanpa ini pemilik disuruh memeriksa internet padahal masalahnya
// ada di STB. Kosong kalau cloudflared sempat berjalan: alasannya lalu dicari alasanTunnel.
func gagalJalan(l string) string {
	b := strings.Split(strings.TrimSpace(l), "\n")
lagi:
	for i := len(b) - 1; i >= 0; i-- {
		_, s, ok := strings.Cut(b[i], "]: ") // "waktu host program[pid]: pesan"
		if !ok {
			continue
		}
		for _, k := range []string{" INF ", " WRN ", " ERR ", " DBG "} {
			if strings.Contains(s, k) {
				return ""
			}
		}
		for _, k := range []string{"Main process exited", "Failed with result", "Failed to start ", "Starting ", "Started ", "Stopped ", "Stopping ", "Scheduled restart job", "Deactivated successfully", "Consumed "} {
			if strings.Contains(s, k) {
				continue lagi // catatan systemd yang tidak menyebut sebabnya
			}
		}
		if _, t, ok := strings.Cut(s, ".service: "); ok {
			s = t
		}
		return potong(s, 300)
	}
	return ""
}

func alasanTunnel(l string) string {
	b := strings.Split(strings.TrimSpace(l), "\n")
	for i := len(b) - 1; i >= 0; i-- {
		if _, s, ok := strings.Cut(b[i], " ERR "); ok {
			return " Catatan terakhirnya: " + potong(s, 300)
		}
	}
	return ""
}

// ---- tujuan ----

func (p *Panel) portTerlarang(n int) string {
	if s := portPanel[n]; s != "" {
		return s
	}
	if n == p.port || n == p.portAman || n == portMetrik || n == portMetrikCepat {
		return "AzzuraPanel"
	}
	for _, s := range p.simpan.Lihat().MariaDB {
		if s.Port == n {
			return "MariaDB " + s.Nama
		}
	}
	return ""
}

// cekTujuan memastikan tujuannya ada dan boleh dibuka ke internet.
func (p *Panel) cekTujuan(ctx context.Context, a Arg) (AlamatPublik, error) {
	x := AlamatPublik{Tujuan: a.S("tujuan"), Nama: a.S("nama"), Port: a.I("port"), Dibuat: time.Now()}
	if x.Nama == "" && (x.Tujuan == "aplikasi" || x.Tujuan == "container") {
		return x, galat(400, "isi nama %s-nya", x.Tujuan)
	}
	switch x.Tujuan {
	case "panel":
		x.Nama, x.Port = "", 0
	case "aplikasi":
		s, err := p.spekApp(x.Nama)
		if err != nil {
			return x, err
		}
		if x.Port = s.Port; s.Port == 0 {
			return x, galat(409, "aplikasi %s tidak memakai port, jadi tidak ada yang bisa dibuka", x.Nama)
		}
	case "container":
		if strings.HasPrefix(x.Nama, awalanMaria) {
			return x, galat(409, "server database tidak dibuka ke internet")
		}
		l, err := p.wadah.Daftar(ctx)
		if err != nil {
			return x, err
		}
		i := slices.IndexFunc(l, func(c Container) bool { return c.Nama == x.Nama })
		if i < 0 {
			return x, galat(404, "container %s tidak ada", x.Nama)
		}
		port := []string{}
		for _, q := range l[i].Port {
			if n, _, ok := strings.Cut(q, ":"); ok && strings.HasSuffix(q, "/tcp") {
				port = append(port, n)
			}
		}
		switch {
		case len(port) == 0:
			return x, galat(409, "container %s tidak membuka port di STB. Buat ulang dengan port, misalnya 8080:80", x.Nama)
		case x.Port == 0 && len(port) == 1:
			x.Port, _ = strconv.Atoi(port[0])
		case !slices.Contains(port, strconv.Itoa(x.Port)):
			return x, galat(400, "pilih port container %s: %s", x.Nama, strings.Join(port, ", "))
		}
	case "port":
		if x.Nama = ""; x.Port == 0 {
			return x, galat(400, "isi port-nya")
		}
		if !p.mesin.Terbuka(x.Port) {
			return x, galat(409, "tidak ada yang menjawab di port %d STB", x.Port)
		}
	}
	if s := p.portTerlarang(x.Port); x.Port > 0 && s != "" {
		return x, galat(409, "port %d milik %s, tidak boleh dibuka lewat cara ini", x.Port, s)
	}
	return x, nil
}

// cekHost menolak nama yang tidak akan mendapat sertifikat gratis atau yang sudah dipakai.
func (p *Panel) cekHost(ctx context.Context, host string, timpa bool) (zonaCF, []rekamanCF, error) {
	z, err := p.zonaAktif(ctx, host)
	if err != nil {
		return z, nil, err
	}
	if n := strings.TrimSuffix(strings.TrimSuffix(host, z.Name), "."); strings.Contains(n, ".") {
		return z, nil, galat(400, "sertifikat gratis Cloudflare hanya sampai satu tingkat. Pakai %s.%s", strings.ReplaceAll(n, ".", "-"), z.Name)
	}
	d := p.simpan.Lihat()
	if slices.ContainsFunc(d.Cloudflare.Alamat, func(a AlamatPublik) bool { return a.Host == host }) {
		return z, nil, galat(409, "%s sudah menjadi alamat publik", host)
	}
	if slices.ContainsFunc(d.SSL, func(s SertifikatLokal) bool { return s.Host == host }) {
		return z, nil, galat(409, "%s sudah dipakai untuk membuka panel dari jaringan rumah", host)
	}
	c, _, err := p.cf()
	if err != nil {
		return z, nil, err
	}
	l, err := semuaCF[rekamanCF](ctx, c, "/zones/"+z.ID+"/dns_records?name.exact="+url.QueryEscape(host), 100)
	if err != nil {
		return z, nil, err
	}
	bentrok := []rekamanCF{}
	for _, r := range l {
		if r.Type == "A" || r.Type == "AAAA" || r.Type == "CNAME" {
			bentrok = append(bentrok, r)
		}
	}
	if len(bentrok) > 0 && !timpa {
		return z, bentrok, galat(409, "%s sudah dipakai rekaman DNS %s ke %s. Pakai nama lain, atau pilih ganti rekaman lama", host, bentrok[0].Type, bentrok[0].Content)
	}
	return z, bentrok, nil
}

// gantiDNS menghapus rekaman yang bentrok dan membuat yang baru dalam satu langkah, jadi tidak ada saat namanya kosong.
func (c cloudflare) gantiDNS(ctx context.Context, zona string, hapus []rekamanCF, baru rekamanCF) (string, error) {
	buang := []map[string]string{}
	for _, r := range hapus {
		buang = append(buang, map[string]string{"id": r.ID})
	}
	var h struct{ Posts []rekamanCF }
	if _, err := c.minta(ctx, "POST", "/zones/"+zona+"/dns_records/batch", map[string]any{"deletes": buang, "posts": []rekamanCF{baru}}, &h); err != nil {
		return "", err
	}
	if len(h.Posts) != 1 {
		return "", galat(502, "Cloudflare tidak memberi rekaman DNS yang baru")
	}
	return h.Posts[0].ID, nil
}

const catatanDNS = "Dibuat AzzuraPanel"

// terbitkan membuka satu alamat: aturan di tunnel dulu, lalu DNS, lalu memastikan alamatnya benar-benar menjawab.
func (p *Panel) terbitkan(ctx context.Context, x AlamatPublik, timpa bool, lapor func(string)) (any, error) {
	selesai, err := p.gilirDomain(ctx, tungguTugasDomain)
	if err != nil {
		return nil, err
	}
	defer selesai()
	z, bentrok, err := p.cekHost(ctx, x.Host, timpa)
	if err != nil {
		return nil, err
	}
	if err := p.siapkanTunnel(ctx, lapor); err != nil {
		return nil, err
	}
	c, a, err := p.cf()
	if err != nil {
		return nil, err
	}
	lapor("Mengatur DNS dan tunnel untuk " + x.Host)
	x.Domain, x.ZonaID = z.Name, z.ID
	batal := func(err error) (any, error) {
		_ = p.ubahCF(func(a *AkunCloudflare) error {
			a.Alamat = slices.DeleteFunc(a.Alamat, func(y AlamatPublik) bool { return y.Host == x.Host })
			return nil
		})
		return nil, err
	}
	if err := p.ubahCF(func(a *AkunCloudflare) error { a.Alamat = append(a.Alamat, x); return nil }); err != nil {
		return nil, err
	}
	if err := p.terapkanTunnel(ctx); err != nil {
		return batal(err)
	}
	id, err := c.gantiDNS(ctx, z.ID, bentrok, rekamanCF{Type: "CNAME", Name: x.Host, Content: tujuanDNS(a.Tunnel), Proxied: true, TTL: 1, Comment: catatanDNS})
	if err != nil {
		_, _ = batal(nil)
		_ = p.terapkanTunnel(ctx)
		return nil, err
	}
	if err := p.ubahCF(func(a *AkunCloudflare) error {
		for i := range a.Alamat {
			if a.Alamat[i].Host == x.Host {
				a.Alamat[i].DNS = id
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if k := p.tunnel.Keadaan(ctx, false); k.Keadaan == "berhenti" || k.Keadaan == "gagal" {
		if err := p.nyalakanTunnel(ctx); err != nil {
			return nil, err
		}
	}
	lapor("Menyambungkan STB ke Cloudflare")
	if _, err := p.tungguTunnel(ctx, false); err != nil {
		return nil, fmt.Errorf("alamatnya sudah dibuat, tapi %w", err)
	}
	selesai() // tinggal menunggu, jadi perubahan lain boleh jalan
	return p.tungguAlamat(ctx, x, lapor), nil
}

// tungguAlamat membuka alamatnya dari luar sampai menjawab. Kalau belum juga, hasilnya tetap berhasil dengan penjelasan.
func (p *Panel) tungguAlamat(ctx context.Context, x AlamatPublik, lapor func(string)) map[string]any {
	alamat, akhir := "https://"+x.Host, error(nil)
	lapor("Memeriksa " + alamat)
	for i := 0; i < 20; i++ {
		s, err := p.tunnel.Cek(ctx, x.Host)
		if akhir = err; err == nil {
			return map[string]any{"pesan": alamat + " sudah bisa dibuka dari mana saja", "alamat": alamat, "menjawab": true, "sertifikat": s}
		}
		if tidur(ctx, 3*jedaTunnel); ctx.Err() != nil {
			break
		}
	}
	return map[string]any{"pesan": fmt.Sprintf("%s sudah diatur, tapi %v. Biasanya siap dalam beberapa menit", alamat, akhir), "alamat": alamat, "menjawab": false}
}

// lepasAlamat menutup alamat yang cocok. Aturan di tunnel dicabut lebih dulu, jadi aksesnya langsung tertutup.
func (p *Panel) lepasAlamat(ctx context.Context, cocok func(AlamatPublik) bool) ([]string, error) {
	c, a, err := p.cf()
	if err != nil {
		return nil, nil // tidak tersambung, jadi tidak ada alamat
	}
	buang, nama := []AlamatPublik{}, []string{}
	for _, x := range a.Alamat {
		if cocok(x) {
			buang, nama = append(buang, x), append(nama, x.Host)
		}
	}
	if len(buang) == 0 {
		return nil, nil
	}
	if err := p.ubahCF(func(a *AkunCloudflare) error { a.Alamat = slices.DeleteFunc(a.Alamat, cocok); return nil }); err != nil {
		return nil, err
	}
	if err := p.terapkanTunnel(ctx); err != nil && statusGalat(err) != 404 { // 404: tunnel-nya sudah dihapus dari dasbor
		_ = p.ubahCF(func(a *AkunCloudflare) error { a.Alamat = append(a.Alamat, buang...); return nil })
		return nil, fmt.Errorf("alamat publik %s belum bisa dilepas: %w", strings.Join(nama, ", "), err)
	}
	for _, x := range buang {
		if x.DNS == "" {
			continue
		}
		if _, e := c.minta(ctx, "DELETE", "/zones/"+x.ZonaID+"/dns_records/"+x.DNS, nil, nil); e != nil && statusGalat(e) != 404 {
			err = errors.Join(err, fmt.Errorf("aksesnya sudah ditutup, tapi rekaman DNS %s harus dihapus sendiri: %w", x.Host, e))
		}
	}
	if len(buang) == len(a.Alamat) { // tidak ada yang tersisa, jadi RAM-nya dibebaskan
		err = errors.Join(err, p.tunnel.Hentikan(ctx, false))
	}
	return nama, err
}

// lepasTujuan dipanggil sebelum aplikasi atau container dihapus, supaya port-nya tidak tetap terbuka ke internet untuk pemilik berikutnya.
func (p *Panel) lepasTujuan(ctx context.Context, tujuan, nama string) error {
	cocok := func(a AlamatPublik) bool { return a.Tujuan == tujuan && a.Nama == nama }
	if x := p.simpan.Lihat().Cepat; !p.adaAlamat(tujuan, nama) && (x == nil || !cocok(*x)) {
		return nil
	}
	selesai, err := p.gilirDomain(ctx, tungguTombolDomain)
	if err != nil {
		return err
	}
	defer selesai()
	if x := p.simpan.Lihat().Cepat; x != nil && cocok(*x) {
		if err := p.hentikanCepat(ctx); err != nil {
			return err
		}
	}
	_, err = p.lepasAlamat(ctx, cocok)
	return err
}

func (p *Panel) adaAlamat(tujuan, nama string) bool {
	c := p.simpan.Lihat().Cloudflare
	return c != nil && slices.ContainsFunc(c.Alamat, func(a AlamatPublik) bool { return a.Tujuan == tujuan && a.Nama == nama })
}

// pindahkanPort mengikuti aplikasi yang berganti port.
func (p *Panel) pindahkanPort(ctx context.Context, nama string, port int) error {
	selesai, err := p.gilirDomain(ctx, tungguTugasDomain)
	if err != nil {
		return err
	}
	defer selesai()
	milik := func(a AlamatPublik) bool { return a.Tujuan == "aplikasi" && a.Nama == nama && a.Port != port }
	d := p.simpan.Lihat()
	if d.Cepat != nil && milik(*d.Cepat) {
		if err := p.hentikanCepat(ctx); err != nil {
			return err
		}
	}
	if d.Cloudflare == nil || !slices.ContainsFunc(d.Cloudflare.Alamat, milik) {
		return nil
	}
	if err := p.ubahCF(func(a *AkunCloudflare) error {
		for i := range a.Alamat {
			if milik(a.Alamat[i]) {
				a.Alamat[i].Port = port
			}
		}
		a.Tertunda = true
		return nil
	}); err != nil {
		return err
	}
	return p.terapkanTunnel(ctx)
}

// layananAlamat memberi tujuan cloudflared untuk satu alamat: lewat pintu WAF kalau bagian itu menyala atau lalu lintasnya
// dicatat, kalau tidak langsung ke programnya.
func (p *Panel) layananAlamat(a AlamatPublik) string {
	if p.lewatPintu(a) {
		return "http://127.0.0.1:" + strconv.Itoa(PortWAF)
	}
	return a.layanan()
}

// arahkanUlang menulis ulang tujuan semua alamat publik, setelah WAF dinyalakan, dimatikan, atau pengecualiannya diubah.
// Selama belum berhasil, permintaan tetap sampai: WAF yang mati meneruskan semuanya tanpa memeriksa.
func (p *Panel) arahkanUlang(ctx context.Context) error {
	if c := p.simpan.Lihat().Cloudflare; c == nil || c.Tunnel == "" || len(c.Alamat) == 0 {
		return nil
	}
	selesai, err := p.gilirDomain(ctx, tungguTombolDomain)
	if err != nil {
		_ = p.ubahCF(func(a *AkunCloudflare) error { a.Tertunda = true; return nil }) // dicoba lagi oleh penjaga domain
		return err
	}
	defer selesai()
	if err := p.terapkanTunnel(ctx); err != nil {
		_ = p.ubahCF(func(a *AkunCloudflare) error { a.Tertunda = true; return nil }) // dicoba lagi oleh penjaga domain
		return err
	}
	return nil
}

// ---- tunnel cepat ----

func (p *Panel) bukaCepat(ctx context.Context, x AlamatPublik, lapor func(string)) (any, error) {
	selesai, err := p.gilirDomain(ctx, tungguTugasDomain)
	if err != nil {
		return nil, err
	}
	defer selesai()
	if p.tunnel.Versi() == "" {
		if err := p.tunnel.Pasang(ctx, false, lapor); err != nil {
			return nil, err
		}
	}
	x.Host = ""
	if err := p.simpan.Ubah(func(d *Data) error { d.Cepat = &x; return nil }); err != nil {
		return nil, err
	}
	lapor("Meminta alamat sementara dari Cloudflare")
	if err := p.tunnel.Nyalakan(ctx, true, p.layananAlamat(x)); err != nil {
		return nil, err
	}
	k, err := p.tungguTunnel(ctx, true)
	if err != nil {
		_ = p.hentikanCepat(ctx)
		return nil, err
	}
	x.Host = k.Host
	if err := p.simpan.Ubah(func(d *Data) error { d.Cepat = &x; return nil }); err != nil {
		return nil, err
	}
	selesai()
	return p.tungguAlamat(ctx, x, lapor), nil
}

func (p *Panel) hentikanCepat(ctx context.Context) error {
	if err := p.tunnel.Hentikan(ctx, true); err != nil {
		return err
	}
	return p.simpan.Ubah(func(d *Data) error { d.Cepat = nil; return nil })
}

// ---- operasi ----

func (p *Panel) opsTunnel() []*Operasi {
	host := Param{Nama: "host", Jenis: "string", Alamat: true, Ket: "Alamat lengkap, misalnya kasir.contoh.com. Domainnya harus ada di akun Cloudflare yang tersambung, dan paling banyak satu tingkat subdomain", Wajib: true, Pola: polaHost, PolaKet: "contoh yang benar kasir.contoh.com", Maks: 253}
	tujuan := []Param{
		{Nama: "tujuan", Jenis: "string", Ket: "Yang dibuka: aplikasi (isi nama), container (isi nama, dan port kalau lebih dari satu), port (isi port STB), atau panel ini sendiri", Wajib: true, Pilihan: []string{"aplikasi", "container", "port", "panel"}},
		{Nama: "nama", Jenis: "string", Ket: "Nama aplikasi atau container", Pola: polaContainer, PolaKet: "pakai nama dari daftar"},
		{Nama: "port", Jenis: "integer", Ket: "Port di STB", Min: 1, Maks: 65535},
	}
	return []*Operasi{
		{ID: "alamat_daftar", Judul: "Daftar alamat publik", Metode: "GET", Jalur: "/alamat", Izin: IzinBaca,
			Ket: "Alamat di internet yang membuka panel, aplikasi, atau container di STB ini, beserta keadaan Cloudflare Tunnel dan alamat sementara yang sedang terbuka.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				d := p.simpan.Lihat()
				out := map[string]any{"tersambung": d.Cloudflare != nil, "alamat": []AlamatPublik{}, "cloudflared": p.tunnel.Versi(), "cepat": nil}
				if d.Cloudflare != nil {
					out["akun"], out["alamat"], out["tunnel"] = d.Cloudflare.Nama, append([]AlamatPublik{}, d.Cloudflare.Alamat...), p.tunnel.Keadaan(ctx, false)
				}
				if d.Cepat != nil {
					if k := p.tunnel.Keadaan(ctx, true); k.Keadaan != "berhenti" {
						out["cepat"] = map[string]any{"alamat": d.Cepat, "keadaan": k}
					}
				}
				return out, nil
			}},
		{ID: "alamat_buat", Judul: "Buat alamat publik", Metode: "POST", Jalur: "/alamat", Izin: IzinPenuh,
			Param: append(append([]Param{host}, tujuan...), Param{Nama: "timpa", Jenis: "boolean", Ket: "true: ganti rekaman DNS lama kalau namanya sudah dipakai", Bawaan: false}),
			Ket:   "Membuka aplikasi, container, port, atau panel ini ke internet lewat Cloudflare Tunnel, lengkap dengan HTTPS. Siapa pun yang tahu alamatnya bisa membukanya. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				x, err := p.cekTujuan(ctx, a)
				if err != nil {
					return nil, err
				}
				x.Host = a.S("host")
				if _, _, err := p.cekHost(ctx, x.Host, a.B("timpa")); err != nil {
					return nil, err
				}
				return p.tugas.Mulai("Membuka "+x.Host, 10*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) {
					return p.terbitkan(ctx, x, a.B("timpa"), lapor)
				})
			}},
		{ID: "alamat_hapus", Judul: "Lepas alamat publik", Metode: "DELETE", Jalur: "/alamat/{host}", Izin: IzinPenuh, Param: []Param{host},
			Ket: "Menutup satu alamat publik dan menghapus rekaman DNS-nya. Aplikasinya sendiri tidak berubah.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				selesai, err := p.gilirDomain(ctx, tungguTombolDomain)
				if err != nil {
					return nil, err
				}
				defer selesai()
				l, err := p.lepasAlamat(ctx, func(x AlamatPublik) bool { return x.Host == a.S("host") })
				if err == nil && len(l) == 0 {
					return nil, galat(404, "%s bukan alamat publik di panel ini", a.S("host"))
				}
				return beres("Alamat %s sudah dilepas", a.S("host")), err
			}},
		{ID: "tunnel_cepat", Judul: "Buka alamat sementara", Metode: "POST", Jalur: "/tunnel/cepat", Izin: IzinPenuh, Param: tujuan,
			Ket: "Membuka satu tujuan ke internet dengan alamat acak trycloudflare.com, tanpa akun dan tanpa domain. Untuk mencoba saja: alamatnya berganti tiap kali dibuka dan tertutup sendiri setelah 24 jam. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				x, err := p.cekTujuan(ctx, a)
				if err != nil {
					return nil, err
				}
				return p.tugas.Mulai("Membuka alamat sementara", 10*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) { return p.bukaCepat(ctx, x, lapor) })
			}},
		{ID: "tunnel_cepat_tutup", Judul: "Tutup alamat sementara", Metode: "DELETE", Jalur: "/tunnel/cepat", Izin: IzinPenuh,
			Ket: "Menutup alamat sementara trycloudflare.com.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				selesai, err := p.gilirDomain(ctx, tungguTombolDomain)
				if err != nil {
					return nil, err
				}
				defer selesai()
				return beres("Alamat sementara ditutup"), p.hentikanCepat(ctx)
			}},
		{ID: "tunnel_ulang", Judul: "Sambungkan ulang tunnel", Metode: "POST", Jalur: "/tunnel/ulang", Izin: IzinKelola,
			Param: []Param{{Nama: "perbarui", Jenis: "boolean", Ket: "Pasang dulu cloudflared versi terbaru", Bawaan: false}},
			Ket:   "Memulai ulang Cloudflare Tunnel, dan kalau diminta memperbarui cloudflared lebih dulu. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				return p.tugas.Mulai(map[bool]string{true: "Memperbarui cloudflared", false: "Menyambungkan ulang tunnel"}[a.B("perbarui")], 10*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) {
					selesai, err := p.gilirDomain(ctx, tungguTugasDomain)
					if err != nil {
						return nil, err
					}
					defer selesai()
					lama := p.tunnel.Versi()
					if a.B("perbarui") {
						if err := p.tunnel.Pasang(ctx, true, lapor); err != nil {
							return nil, err
						}
						if lama == p.tunnel.Versi() {
							return beres("cloudflared %s sudah yang terbaru", lama), nil
						}
					}
					if d := p.simpan.Lihat(); d.Cloudflare != nil && len(d.Cloudflare.Alamat) > 0 {
						lapor("Menyambungkan STB ke Cloudflare")
						if err := p.siapkanTunnel(ctx, lapor); err != nil {
							return nil, err
						}
						if err := p.terapkanTunnel(ctx); err != nil {
							return nil, err
						}
						if err := p.nyalakanTunnel(ctx); err != nil {
							return nil, err
						}
						if _, err := p.tungguTunnel(ctx, false); err != nil {
							return nil, err
						}
						return beres("Tunnel tersambung dengan cloudflared %s", p.tunnel.Versi()), nil
					}
					return beres("cloudflared %s siap dipakai", p.tunnel.Versi()), nil
				})
			}},
		{ID: "tunnel_log", Judul: "Log tunnel", Metode: "GET", Jalur: "/tunnel/log", Izin: IzinBaca, Param: []Param{
			{Nama: "cepat", Jenis: "boolean", Ket: "true: log alamat sementara", Bawaan: false},
			{Nama: "baris", Jenis: "integer", Ket: "Jumlah baris terakhir", Min: 1, Maks: 2000, Bawaan: 200}},
			Ket: "Catatan terakhir cloudflared.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				l, err := p.tunnel.Log(ctx, a.B("cepat"), a.I("baris"))
				return map[string]any{"log": l}, err
			}},
	}
}

// periksaDomain melaporkan tunnel yang putus dan sertifikat yang gagal diperpanjang.
func (p *Panel) periksaDomain(ctx context.Context, tambah func(tingkat, bagian, saran, judul string, a ...any)) {
	d := p.simpan.Lihat()
	if d.Cloudflare == nil {
		return
	}
	if len(d.Cloudflare.Alamat) > 0 {
		if k := p.tunnel.Keadaan(ctx, false); k.Keadaan != "jalan" && (k.Mulai == nil || time.Since(*k.Mulai) > time.Minute) {
			tambah("bahaya", "domain", "Periksa internet STB, lalu sambungkan ulang di halaman Domain.", "Alamat publik tidak bisa dibuka karena tunnel %s", map[string]string{"menyambung": "belum tersambung", "berhenti": "berhenti", "gagal": "gagal"}[k.Keadaan])
		}
	}
	for _, s := range d.SSL {
		if s.Galat != "" && s.sisa() < 1.0/4 {
			tambah("awas", "ssl", "Buka halaman Domain, bagian SSL, untuk melihat penyebabnya.", "Sertifikat %s belum bisa diperpanjang", s.Host)
		}
	}
}
