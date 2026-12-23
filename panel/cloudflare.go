package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Cloudflare dipakai untuk mengatur DNS domain, membuka alamat publik lewat tunnel, dan membuktikan kepemilikan domain
// saat meminta sertifikat. Semuanya ada di paket gratisnya.

var alamatCloudflare = "https://api.cloudflare.com/client/v4" // diganti saat uji dan di mode demo

// AkunCloudflare adalah sambungan ke akun pemilik STB. Tokennya harus dipakai lagi, jadi tidak bisa disimpan sebagai hash.
type AkunCloudflare struct {
	Token      string         `json:"token"`
	ID         string         `json:"id"`
	Nama       string         `json:"nama"`
	Tunnel     string         `json:"tunnel,omitempty"` // ID tunnel yang dibuat panel ini
	NamaTunnel string         `json:"nama_tunnel,omitempty"`
	Alamat     []AlamatPublik `json:"alamat,omitempty"`
	Diterapkan []string       `json:"diterapkan,omitempty"` // nama yang pernah ditulis panel ke tunnel itu
	Tertunda   bool           `json:"tertunda,omitempty"`   // tujuan terbaru belum sampai ke Cloudflare
}

// ---- klien ----

type cloudflare struct{ token string }

type galatCF struct {
	kode int
	err  error
}

func (g *galatCF) Error() string { return g.err.Error() }
func (g *galatCF) Unwrap() error { return g.err }

func statusGalat(err error) int {
	if g := (*Galat)(nil); errors.As(err, &g) {
		return g.Status
	}
	return 0
}

// artikanCF menjelaskan penolakan Cloudflare. Status 401 tidak pernah diteruskan, karena di panel itu berarti sesi habis.
func artikanCF(status, kode int, pesan string) error {
	var err error
	switch {
	case status == 429:
		err = galat(429, "Cloudflare meminta jeda karena terlalu banyak permintaan. Coba lagi beberapa menit lagi")
	case kode == 1000 || kode == 6003 || kode == 6111 || status == 401:
		err = galat(409, "token Cloudflare tidak dikenal: salah salin, sudah dicabut, atau sudah kedaluwarsa")
	case kode == 10000 || kode == 9109 || status == 403:
		err = galat(409, "token Cloudflare tidak punya izin untuk ini, atau sudah dicabut (%s)", pesan)
	case kode == 81053 || kode == 81054 || kode == 81057 || kode == 81058:
		err = galat(409, "sudah ada rekaman DNS dengan nama itu")
	case kode == 1061:
		err = galat(409, "domain itu sudah terdaftar di Cloudflare, mungkin di akun lain")
	case kode == 1049:
		err = galat(400, "domain itu belum terdaftar di mana pun. Beli atau daftarkan dulu domainnya")
	case status == 404:
		err = galat(404, "sudah tidak ada di Cloudflare: %s", pesan)
	default:
		err = galat(502, "Cloudflare menolak: %s (kode %d)", pesan, kode)
	}
	return &galatCF{kode, err}
}

// minta mengirim satu permintaan. Yang dikembalikan adalah jumlah halaman kalau jawabannya berupa daftar.
func (c cloudflare) minta(ctx context.Context, metode, jalur string, isi, hasil any) (int, error) {
	var b io.Reader
	if isi != nil {
		x, err := json.Marshal(isi)
		if err != nil {
			return 0, err
		}
		b = bytes.NewReader(x)
	}
	r, err := http.NewRequestWithContext(ctx, metode, alamatCloudflare+jalur, b)
	if err != nil {
		return 0, err
	}
	r.Header.Set("Authorization", "Bearer "+c.token)
	r.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return 0, galat(502, "Cloudflare tidak bisa dihubungi. Periksa sambungan internet STB")
	}
	defer resp.Body.Close()
	var j struct {
		Success bool
		Errors  []struct {
			Code    int
			Message string
			Rantai  []struct{ Message string } `json:"error_chain"`
		}
		Result json.RawMessage
		Info   struct {
			Halaman int `json:"total_pages"`
		} `json:"result_info"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&j); err != nil {
		return 0, galat(502, "Cloudflare menjawab kode %d tanpa penjelasan. Coba lagi sebentar lagi", resp.StatusCode)
	}
	if !j.Success || resp.StatusCode >= 400 {
		kode, pesan := 0, fmt.Sprintf("kode %d", resp.StatusCode)
		if len(j.Errors) > 0 {
			kode, pesan = j.Errors[0].Code, j.Errors[0].Message
			for _, x := range j.Errors[0].Rantai {
				pesan += ": " + x.Message
			}
		}
		return 0, artikanCF(resp.StatusCode, kode, potong(pesan, 300))
	}
	if hasil != nil && len(j.Result) > 0 {
		if err := json.Unmarshal(j.Result, hasil); err != nil {
			return 0, galat(502, "jawaban Cloudflare tidak terbaca")
		}
	}
	return j.Info.Halaman, nil
}

func semuaCF[T any](ctx context.Context, c cloudflare, jalur string, per int) ([]T, error) {
	out, sambung := []T{}, "?"
	if strings.Contains(jalur, "?") {
		sambung = "&"
	}
	for hal := 1; hal <= 40; hal++ {
		var l []T
		n, err := c.minta(ctx, "GET", fmt.Sprintf("%s%sper_page=%d&page=%d", jalur, sambung, per, hal), nil, &l)
		if err != nil {
			return nil, err
		}
		if out = append(out, l...); hal >= n {
			break
		}
	}
	return out, nil
}

type akunCF struct {
	ID   string `json:"id"`
	Nama string `json:"name"`
}

type zonaCF struct {
	ID         string
	Name       string
	Status     string
	Paused     bool
	NameServer []string `json:"name_servers"`
	Dulu       []string `json:"original_name_servers"`
	Account    akunCF
	Plan       struct{ Name string }
}

func (z zonaCF) keadaan() string {
	if z.Paused {
		return "dijeda"
	}
	if s, ada := map[string]string{"active": "aktif", "pending": "menunggu", "initializing": "menunggu", "moved": "pindah"}[z.Status]; ada {
		return s
	}
	return z.Status
}

// ---- sambungan ----

type simpananZona struct {
	mu    sync.Mutex
	t     time.Time
	token string
	isi   []zonaCF
}

// cf memberi klien dan akun yang tersambung.
func (p *Panel) cf() (cloudflare, AkunCloudflare, error) {
	if a := p.simpan.Lihat().Cloudflare; a != nil {
		return cloudflare{a.Token}, *a, nil
	}
	return cloudflare{}, AkunCloudflare{}, galat(409, "Cloudflare belum disambungkan. Buka halaman Domain di panel untuk menyambungkannya")
}

func (p *Panel) ubahCF(f func(a *AkunCloudflare) error) error {
	return p.simpan.Ubah(func(d *Data) error {
		if d.Cloudflare == nil {
			return galat(409, "Cloudflare sudah diputus")
		}
		return f(d.Cloudflare)
	})
}

// zona memberi semua domain di akun yang tersambung. Disimpan sebentar supaya Cloudflare tidak ditanya terus.
func (p *Panel) zona(ctx context.Context, segar bool) ([]zonaCF, error) {
	c, a, err := p.cf()
	if err != nil {
		return nil, err
	}
	s := &p.simpananZona
	s.mu.Lock()
	defer s.mu.Unlock()
	if !segar && s.token == c.token && time.Since(s.t) < time.Minute {
		return s.isi, nil
	}
	l, err := semuaCF[zonaCF](ctx, c, "/zones?account.id="+a.ID, 50)
	if err != nil {
		return nil, err
	}
	sort.Slice(l, func(i, j int) bool { return l[i].Name < l[j].Name })
	s.isi, s.t, s.token = l, time.Now(), c.token
	return l, nil
}

func (p *Panel) cariZona(ctx context.Context, nama string) (zonaCF, error) {
	l, err := p.zona(ctx, false)
	if err != nil {
		return zonaCF{}, err
	}
	for _, z := range l {
		if z.Name == nama {
			return z, nil
		}
	}
	return zonaCF{}, galat(404, "domain %s tidak ada di akun Cloudflare yang tersambung", nama)
}

// zonaAktif mencari domain induk sebuah nama, dan memastikan domain itu sudah dilayani Cloudflare.
func (p *Panel) zonaAktif(ctx context.Context, host string) (zonaCF, error) {
	for _, segar := range []bool{false, true} {
		l, err := p.zona(ctx, segar)
		if err != nil {
			return zonaCF{}, err
		}
		var z zonaCF
		for _, x := range l {
			if (host == x.Name || strings.HasSuffix(host, "."+x.Name)) && len(x.Name) > len(z.Name) {
				z = x
			}
		}
		switch k := z.keadaan(); {
		case z.ID != "" && k == "aktif":
			return z, nil
		case !segar: // mungkin baru saja ditambahkan atau baru saja aktif
		case z.ID == "":
			return zonaCF{}, galat(404, "%s bukan bagian dari domain di akun Cloudflare yang tersambung", host)
		case k == "menunggu" || k == "pindah":
			return zonaCF{}, galat(409, "domain %s belum aktif di Cloudflare. Di tempat membeli domain, ganti name server-nya menjadi %s", z.Name, strings.Join(z.NameServer, " dan "))
		default:
			return zonaCF{}, galat(409, "domain %s sedang %s di Cloudflare", z.Name, k)
		}
	}
	return zonaCF{}, errors.New("domain tidak bisa diperiksa")
}

var polaTokenCF = regexp.MustCompile(`^[A-Za-z0-9_-]{30,250}$`)
var polaIDCF = regexp.MustCompile(`^[a-f0-9]{32}$`)

// sambungCF hanya bisa dari halaman panel. Token diperiksa dulu, dan tidak pernah ditampilkan lagi.
func (p *Panel) sambungCF(w http.ResponseWriter, r *http.Request) error {
	o, err := p.harusWeb(r)
	if err != nil {
		return err
	}
	isi, err := bacaIsian(w, r)
	if err != nil {
		return err
	}
	token := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(teksIsian(isi, "token")), "Bearer "))
	if regexp.MustCompile(`^[a-f0-9]{37}$`).MatchString(token) {
		return galat(400, "itu Global API Key, yang bisa mengubah seluruh akun. Buat API Token lewat tombol di panel, lalu tempel hasilnya")
	}
	if !polaTokenCF.MatchString(token) {
		return galat(400, "itu bukan token Cloudflare. Salin seluruh token yang ditampilkan setelah menekan Create Token")
	}
	c := cloudflare{token}
	akun, err := c.akun(r.Context())
	if err != nil {
		return err
	}
	pilih := teksIsian(isi, "akun")
	if len(akun) > 1 && pilih == "" {
		tulisJSON(w, 200, map[string]any{"pilih": akun})
		return nil
	}
	i := 0
	if pilih != "" {
		if i = slices.IndexFunc(akun, func(a akunCF) bool { return a.ID == pilih }); i < 0 {
			return galat(400, "token itu tidak punya akses ke akun yang dipilih")
		}
	}
	if kurang, err := c.izinKurang(r.Context(), akun[i].ID); err != nil {
		return err
	} else if len(kurang) > 0 {
		return galat(409, "token itu belum punya izin %s. Tambahkan izinnya di halaman token Cloudflare, lalu coba lagi dengan token yang sama", strings.Join(kurang, " dan "))
	}
	selesai, err := p.gilirDomain(r.Context(), tungguTombolDomain)
	if err != nil {
		return err
	}
	defer selesai()
	err = p.simpan.Ubah(func(d *Data) error {
		if d.Cloudflare != nil && d.Cloudflare.ID != akun[i].ID && (len(d.Cloudflare.Alamat) > 0 || len(d.SSL) > 0) {
			return galat(409, "akun %s masih dipakai alamat publik atau sertifikat. Putuskan dulu sebelum pindah akun", d.Cloudflare.Nama)
		}
		if d.Cloudflare == nil || d.Cloudflare.ID != akun[i].ID {
			d.Cloudflare = &AkunCloudflare{}
		}
		d.Cloudflare.Token, d.Cloudflare.ID, d.Cloudflare.Nama = token, akun[i].ID, akun[i].Nama
		return nil
	})
	p.catat(Catatan{Pelaku: o.Nama, Lewat: "web", IP: o.IP, Aksi: "Sambungkan Cloudflare", Isian: "akun: " + akun[i].Nama}, err)
	if err != nil {
		return err
	}
	tulisJSON(w, 200, map[string]any{"pesan": "Cloudflare tersambung", "akun": akun[i].Nama})
	return nil
}

// akun mencari akun yang boleh diurus token ini, dari daftar akun dan dari domainnya.
func (c cloudflare) akun(ctx context.Context) ([]akunCF, error) {
	out, galatnya := []akunCF{}, error(nil)
	tambah := func(a akunCF) {
		if polaIDCF.MatchString(a.ID) && !slices.ContainsFunc(out, func(x akunCF) bool { return x.ID == a.ID }) {
			out = append(out, a)
		}
	}
	l, err := semuaCF[akunCF](ctx, c, "/accounts", 50)
	for _, a := range l {
		tambah(a)
	}
	galatnya = err
	z, err := semuaCF[zonaCF](ctx, c, "/zones", 50)
	for _, x := range z {
		tambah(x.Account)
	}
	if len(out) > 0 {
		return out, nil
	}
	if err := errorPertama(err, galatnya); err != nil && statusGalat(err) != 409 {
		return nil, err
	}
	// Cloudflare menjawab sama untuk token yang salah dan token yang kurang izin, jadi ditanyakan sekali lagi.
	if _, err := c.minta(ctx, "GET", "/user/tokens/verify", nil, nil); err != nil {
		return nil, galat(409, "token itu tidak dikenal Cloudflare. Salin seluruh token yang ditampilkan setelah menekan Create Token")
	}
	return nil, galat(409, "token itu tidak bisa melihat akun atau domain mana pun. Tambahkan izin Account Settings: Read dan Zone: Edit di halaman token Cloudflare, lalu coba lagi")
}

func (c cloudflare) izinKurang(ctx context.Context, akun string) (kurang []string, err error) {
	if _, err := c.minta(ctx, "GET", "/accounts/"+akun+"/cfd_tunnel?is_deleted=false&per_page=1", nil, nil); statusGalat(err) == 409 {
		kurang = append(kurang, "Cloudflare Tunnel: Edit")
	} else if err != nil {
		return nil, err
	}
	var z []zonaCF
	if _, err := c.minta(ctx, "GET", "/zones?per_page=1&account.id="+akun, nil, &z); err != nil && statusGalat(err) != 409 {
		return nil, err
	}
	if len(z) > 0 {
		if _, err := c.minta(ctx, "GET", "/zones/"+z[0].ID+"/dns_records?per_page=1", nil, nil); statusGalat(err) == 409 {
			kurang = append(kurang, "DNS: Edit")
		} else if err != nil {
			return nil, err
		}
	}
	return kurang, nil
}

// putusCF membersihkan yang dibuat panel di Cloudflare, lalu melupakan tokennya. Kalau Cloudflare menolak, tokennya tetap dilupakan.
func (p *Panel) putusCF(w http.ResponseWriter, r *http.Request) error {
	o, err := p.harusWeb(r)
	if err != nil {
		return err
	}
	c, a, err := p.cf()
	if err != nil {
		return err
	}
	selesai, err := p.gilirDomain(r.Context(), tungguTombolDomain)
	if err != nil {
		return err
	}
	defer selesai()
	ctx, batal := context.WithTimeout(context.Background(), 90*time.Second)
	defer batal()
	if err := p.tunnel.Hentikan(ctx, false); err != nil {
		return err
	}
	sisa := []string{}
	hapusDNS := func(host, zona, id string) {
		if _, err := c.minta(ctx, "DELETE", "/zones/"+zona+"/dns_records/"+id, nil, nil); err != nil && statusGalat(err) != 404 {
			sisa = append(sisa, "DNS "+host)
		}
	}
	for _, x := range a.Alamat {
		hapusDNS(x.Host, x.ZonaID, x.DNS)
	}
	for _, x := range p.simpan.Lihat().SSL {
		hapusDNS(x.Host, x.ZonaID, x.DNS)
	}
	if a.Tunnel != "" {
		if _, err := c.minta(ctx, "DELETE", "/accounts/"+a.ID+"/cfd_tunnel/"+a.Tunnel+"?cascade=true", nil, nil); err != nil && statusGalat(err) != 404 {
			sisa = append(sisa, "tunnel "+a.NamaTunnel)
		}
	}
	err = p.simpan.Ubah(func(d *Data) error { d.Cloudflare, d.SSL = nil, nil; return nil })
	p.catat(Catatan{Pelaku: o.Nama, Lewat: "web", IP: o.IP, Aksi: "Putuskan Cloudflare", Isian: "akun: " + a.Nama}, err)
	if err != nil {
		return err
	}
	p.muatSertifikat()
	pesan := "Cloudflare diputus. Token di Cloudflare masih ada, hapus di sana kalau tidak dipakai lagi"
	if len(sisa) > 0 {
		pesan = "Cloudflare diputus, tapi ini harus dihapus sendiri di dasbor Cloudflare: " + strings.Join(sisa, ", ")
	}
	tulisJSON(w, 200, map[string]any{"pesan": pesan, "sisa": sisa})
	return nil
}

// ---- DNS ----

// Domain adalah satu domain di akun Cloudflare.
type Domain struct {
	Nama       string   `json:"nama"`
	Keadaan    string   `json:"keadaan"` // aktif, menunggu (name server belum diganti), pindah, dijeda
	NameServer []string `json:"name_server"`
	Dulu       []string `json:"name_server_lama,omitempty"`
	Paket      string   `json:"paket"`
}

func (z zonaCF) domain() Domain {
	return Domain{z.Name, z.keadaan(), append([]string{}, z.NameServer...), z.Dulu, z.Plan.Name}
}

type rekamanCF struct {
	ID       string `json:"id,omitempty"`
	Type     string `json:"type"`
	Name     string `json:"name"`
	Content  string `json:"content"`
	Proxied  bool   `json:"proxied"`
	TTL      int    `json:"ttl"`
	Priority *int   `json:"priority,omitempty"`
	Comment  string `json:"comment,omitempty"`
}

// RekamanDNS adalah satu baris DNS seperti yang ditampilkan panel.
type RekamanDNS struct {
	ID        string `json:"id"`
	Jenis     string `json:"jenis"`
	Nama      string `json:"nama"`
	Isi       string `json:"isi"`
	Proxy     bool   `json:"proxy"` // lewat Cloudflare, jadi HTTPS-nya otomatis dan IP aslinya tersembunyi
	TTL       int    `json:"ttl"`   // detik, 1 berarti otomatis
	Prioritas *int   `json:"prioritas,omitempty"`
	Catatan   string `json:"catatan,omitempty"`
	Dipakai   string `json:"dipakai,omitempty"` // alamat atau sertifikat: diurus lewat halaman itu
	BisaUbah  bool   `json:"bisa_ubah"`
}

var jenisDNS = []string{"A", "AAAA", "CNAME", "TXT", "MX"}

// Teks TXT dikirim ke Cloudflare dalam potongan bertanda kutip, paling panjang 255 huruf tiap potong.
func kutipTXT(s string) string {
	l := []string{}
	for {
		n := min(len(s), 255)
		l = append(l, `"`+strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s[:n])+`"`)
		if s = s[n:]; s == "" {
			return strings.Join(l, " ")
		}
	}
}

func bukaTXT(s string) string {
	if !strings.HasPrefix(s, `"`) {
		return s
	}
	var out strings.Builder
	dalam := false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && dalam && i+1 < len(s):
			i++
			out.WriteByte(s[i])
		case c == '"':
			dalam = !dalam
		case dalam:
			out.WriteByte(c)
		}
	}
	return out.String()
}

func (p *Panel) susunDNS(x rekamanCF) RekamanDNS {
	r := RekamanDNS{ID: x.ID, Jenis: x.Type, Nama: x.Name, Isi: x.Content, Proxy: x.Proxied, TTL: x.TTL, Prioritas: x.Priority, Catatan: x.Comment, BisaUbah: slices.Contains(jenisDNS, x.Type)}
	if x.Type == "TXT" {
		r.Isi = bukaTXT(x.Content)
	}
	d := p.simpan.Lihat()
	if d.Cloudflare != nil && slices.ContainsFunc(d.Cloudflare.Alamat, func(a AlamatPublik) bool { return a.DNS == x.ID }) {
		r.Dipakai = "alamat"
	}
	if slices.ContainsFunc(d.SSL, func(s SertifikatLokal) bool { return s.DNS == x.ID }) {
		r.Dipakai = "sertifikat"
	}
	return r
}

var polaNamaDNS = regexp.MustCompile(`(?i)^(?:@|\*|(?:\*\.)?[a-z0-9_](?:[a-z0-9_-]{0,61}[a-z0-9_])?(?:\.[a-z0-9_](?:[a-z0-9_-]{0,61}[a-z0-9_])?)*)$`)

func namaLengkapDNS(nama, zona string) string {
	nama = strings.ToLower(strings.TrimSuffix(nama, "."))
	if nama == "@" || nama == zona {
		return zona
	}
	if strings.HasSuffix(nama, "."+zona) {
		return nama
	}
	return nama + "." + zona
}

// lengkapiDNS memeriksa isi rekaman menurut jenisnya. proxy boleh nil, supaya dipilihkan yang wajar.
func lengkapiDNS(x *rekamanCF, proxy *bool) error {
	bisaProxy := true
	x.Content = strings.TrimSpace(x.Content)
	switch x.Type {
	case "A", "AAAA":
		ip, err := netip.ParseAddr(x.Content)
		if err != nil || ip.Is4() != (x.Type == "A") {
			return galat(400, "isi rekaman %s harus berupa alamat %s", x.Type, map[string]string{"A": "IPv4, misalnya 203.0.113.10", "AAAA": "IPv6, misalnya 2001:db8::10"}[x.Type])
		}
		if bisaProxy = !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast(); !bisaProxy && proxy != nil && *proxy {
			return galat(400, "%s adalah alamat jaringan rumah, jadi tidak bisa lewat proxy Cloudflare. Pakai alamat publik di halaman Domain untuk membukanya ke internet", x.Content)
		}
	case "CNAME", "MX":
		if x.Content = strings.ToLower(strings.TrimSuffix(x.Content, ".")); !polaHost.MatchString(strings.ReplaceAll(x.Content, "_", "a")) || !strings.Contains(x.Content, ".") {
			return galat(400, "isi rekaman %s harus berupa nama, misalnya tujuan.contoh.com", x.Type)
		}
		if x.Type == "MX" {
			if bisaProxy = false; x.Priority == nil {
				n := 10
				x.Priority = &n
			}
		}
	case "TXT":
		bisaProxy, x.Content = false, kutipTXT(x.Content)
	}
	if x.Type != "MX" {
		x.Priority = nil
	}
	if x.Proxied = bisaProxy; bisaProxy && proxy != nil {
		x.Proxied = *proxy
	}
	if x.Proxied || x.TTL == 0 {
		x.TTL = 1
	}
	return nil
}

// rekamanBebas menjaga rekaman milik alamat publik dan sertifikat, supaya keduanya tidak rusak diam-diam.
func (p *Panel) rekamanBebas(ctx context.Context, c cloudflare, z zonaCF, id string) (rekamanCF, error) {
	var x rekamanCF
	if _, err := c.minta(ctx, "GET", "/zones/"+z.ID+"/dns_records/"+id, nil, &x); err != nil {
		return x, err
	}
	switch p.susunDNS(x).Dipakai {
	case "alamat":
		return x, galat(409, "rekaman ini milik alamat publik %s. Lepas alamatnya lewat halaman Domain", x.Name)
	case "sertifikat":
		return x, galat(409, "rekaman ini dipakai sertifikat %s. Hapus sertifikatnya lewat halaman Domain, bagian SSL", x.Name)
	}
	return x, nil
}

var jedaPindai = 2500 * time.Millisecond // dipendekkan saat uji

// pindaiDNS menyalin rekaman DNS lama yang ditemukan Cloudflare, supaya situs dan email yang sudah jalan tidak putus saat domain pindah.
func (c cloudflare) pindaiDNS(ctx context.Context, zona string, lapor func(string)) (int, error) {
	if _, err := c.minta(ctx, "POST", "/zones/"+zona+"/dns_records/scan/trigger", struct{}{}, nil); err != nil {
		return 0, err
	}
	var l []json.RawMessage
	for i, sama := 0, 0; i < 12 && sama < 3; i++ { // hasilnya datang bertahap, selesai kalau tidak bertambah lagi
		tidur(ctx, jedaPindai)
		var baru []json.RawMessage
		if _, err := c.minta(ctx, "GET", "/zones/"+zona+"/dns_records/scan/review", nil, &baru); err != nil {
			return 0, err
		}
		if len(baru) != len(l) {
			lapor(fmt.Sprintf("Menemukan %d rekaman DNS lama", len(baru)))
			sama = 0
		} else if len(baru) > 0 || i > 3 {
			sama++
		}
		l = baru
	}
	if len(l) == 0 {
		return 0, nil
	}
	_, err := c.minta(ctx, "POST", "/zones/"+zona+"/dns_records/scan/review", map[string]any{"accepts": l}, nil)
	return len(l), err
}

func (p *Panel) opsDomain() []*Operasi {
	domain := Param{Nama: "domain", Jenis: "string", Alamat: true, Ket: "Nama domain di Cloudflare, misalnya contoh.com", Wajib: true, Pola: polaHost, PolaKet: "contoh yang benar contoh.com", Maks: 253}
	id := Param{Nama: "id", Jenis: "string", Ket: "ID rekaman dari dns_daftar", Wajib: true, Pola: polaIDCF, PolaKet: "pakai ID dari dns_daftar"}
	isian := []Param{
		{Nama: "isi", Jenis: "string", Ket: "A: alamat IPv4. AAAA: alamat IPv6. CNAME dan MX: nama tujuan. TXT: teksnya, tanpa tanda kutip", Maks: 2000},
		{Nama: "proxy", Jenis: "boolean", Ket: "Lewat Cloudflare: HTTPS otomatis dan IP aslinya tersembunyi. Hanya untuk A, AAAA, dan CNAME yang melayani web. Bawaannya true, kecuali untuk alamat jaringan rumah"},
		{Nama: "ttl", Jenis: "integer", Ket: "Lama disimpan di resolver, dalam detik. 1 berarti otomatis", Min: 1, Maks: 86400},
		{Nama: "prioritas", Jenis: "integer", Ket: "Hanya untuk MX. Angka kecil didahulukan", Min: 0, Maks: 65535},
		{Nama: "catatan", Jenis: "string", Ket: "Catatan untuk diri sendiri", Maks: 100},
	}
	proxy := func(a Arg) *bool {
		if b, ada := a["proxy"].(bool); ada {
			return &b
		}
		return nil
	}
	isi := func(x *rekamanCF, a Arg) {
		if n, ada := a["ttl"].(int); ada {
			x.TTL = n
		}
		if n, ada := a["prioritas"].(int); ada {
			x.Priority = &n
		}
		if s, ada := a["catatan"].(string); ada {
			x.Comment = s
		}
	}
	siap := func(ctx context.Context, a Arg) (cloudflare, zonaCF, error) {
		c, _, err := p.cf()
		if err != nil {
			return c, zonaCF{}, err
		}
		z, err := p.cariZona(ctx, a.S("domain"))
		return c, z, err
	}
	return []*Operasi{
		{ID: "domain_daftar", Judul: "Daftar domain", Metode: "GET", Jalur: "/domain", Izin: IzinBaca,
			Ket: "Domain di akun Cloudflare yang tersambung, beserta keadaan dan name server-nya. Domain berkeadaan menunggu baru aktif setelah name server itu dipasang di tempat membeli domain.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				l, err := p.zona(ctx, false)
				out := []Domain{}
				for _, z := range l {
					out = append(out, z.domain())
				}
				return map[string]any{"domain": out}, err
			}},
		{ID: "domain_tambah", Judul: "Tambah domain", Metode: "POST", Jalur: "/domain", Izin: IzinPenuh, Param: []Param{domain},
			Ket: "Menambahkan domain ke Cloudflare dengan paket gratis, menyalin rekaman DNS lamanya, lalu memberi dua name server yang harus dipasang di tempat membeli domain. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				c, akun, err := p.cf()
				if err != nil {
					return nil, err
				}
				nama := a.S("domain")
				if !strings.Contains(nama, ".") {
					return nil, galat(400, "tulis domain lengkap, misalnya contoh.com")
				}
				return p.tugas.Mulai("Menambahkan domain "+nama, 5*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) {
					lapor("Mendaftarkan domain di Cloudflare")
					var z zonaCF
					if _, err := c.minta(ctx, "POST", "/zones", map[string]any{"name": nama, "account": map[string]string{"id": akun.ID}, "type": "full"}, &z); err != nil {
						return nil, err
					}
					p.simpananZona.mu.Lock()
					p.simpananZona.t = time.Time{}
					p.simpananZona.mu.Unlock()
					lapor("Mencari rekaman DNS yang sudah ada")
					n, err := c.pindaiDNS(ctx, z.ID, lapor)
					hasil := map[string]any{"domain": z.domain(), "disalin": n, "pesan": fmt.Sprintf("Domain %s ditambahkan, %d rekaman DNS lama ikut disalin. Periksa dulu daftar DNS-nya, baru ganti name server menjadi %s", nama, n, strings.Join(z.NameServer, " dan "))}
					if err != nil {
						hasil["pesan"] = fmt.Sprintf("Domain %s ditambahkan, tapi rekaman DNS lamanya tidak bisa disalin (%v). Isi dulu DNS-nya, baru ganti name server menjadi %s", nama, err, strings.Join(z.NameServer, " dan "))
					}
					return hasil, nil
				})
			}},
		{ID: "domain_periksa", Judul: "Periksa name server domain", Metode: "POST", Jalur: "/domain/{domain}/periksa", Izin: IzinKelola, Param: []Param{domain},
			Ket: "Meminta Cloudflare memeriksa lagi apakah name server domain sudah diganti.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				c, z, err := siap(ctx, a)
				if err != nil {
					return nil, err
				}
				if z.Status != "active" {
					if _, err := c.minta(ctx, "PUT", "/zones/"+z.ID+"/activation_check", struct{}{}, nil); err != nil && statusGalat(err) != 429 {
						return nil, err
					}
				}
				if _, err := p.zona(ctx, true); err != nil {
					return nil, err
				}
				if z, err = p.cariZona(ctx, z.Name); err != nil {
					return nil, err
				}
				if z.keadaan() == "aktif" {
					return map[string]any{"pesan": "Domain " + z.Name + " sudah aktif", "domain": z.domain()}, nil
				}
				return map[string]any{"pesan": "Belum aktif. Setelah name server diganti, biasanya perlu beberapa menit sampai 24 jam", "domain": z.domain()}, nil
			}},
		{ID: "domain_https", Judul: "Selalu pakai HTTPS", Metode: "PUT", Jalur: "/domain/{domain}/https", Izin: IzinPenuh,
			Param: []Param{domain, {Nama: "aktif", Jenis: "boolean", Ket: "true: pengunjung http:// selalu dialihkan ke https://", Wajib: true}},
			Ket:   "Mengatur Always Use HTTPS di Cloudflare. Berlaku untuk semua situs di domain itu yang lewat proxy Cloudflare.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				c, z, err := siap(ctx, a)
				if err != nil {
					return nil, err
				}
				if _, err := c.minta(ctx, "PATCH", "/zones/"+z.ID+"/settings/always_use_https", map[string]string{"value": map[bool]string{true: "on", false: "off"}[a.B("aktif")]}, nil); err != nil {
					return nil, err
				}
				return beres("%s", map[bool]string{true: "Semua alamat di " + z.Name + " sekarang selalu lewat HTTPS", false: "HTTPS di " + z.Name + " tidak dipaksa lagi"}[a.B("aktif")]), nil
			}},
		{ID: "dns_daftar", Judul: "Daftar DNS", Metode: "GET", Jalur: "/domain/{domain}/dns", Izin: IzinBaca, Param: []Param{domain},
			Ket: "Semua rekaman DNS sebuah domain, dan apakah pengunjungnya selalu dialihkan ke HTTPS (null kalau tidak terbaca). Yang bertanda dipakai diurus panel lewat alamat publik atau sertifikat.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				c, z, err := siap(ctx, a)
				if err != nil {
					return nil, err
				}
				https := make(chan any, 1)
				go func() {
					var s struct{ Value string }
					if _, err := c.minta(ctx, "GET", "/zones/"+z.ID+"/settings/always_use_https", nil, &s); err != nil {
						https <- nil
						return
					}
					https <- s.Value == "on"
				}()
				l, err := semuaCF[rekamanCF](ctx, c, "/zones/"+z.ID+"/dns_records?order=name", 500)
				if err != nil {
					return nil, err
				}
				out := []RekamanDNS{}
				for _, x := range l {
					out = append(out, p.susunDNS(x))
				}
				return map[string]any{"domain": z.domain(), "https": <-https, "dns": out}, nil
			}},
		{ID: "dns_tambah", Judul: "Tambah DNS", Metode: "POST", Jalur: "/domain/{domain}/dns", Izin: IzinPenuh,
			Param: append([]Param{domain,
				{Nama: "jenis", Jenis: "string", Ket: "A, AAAA, CNAME, TXT, atau MX", Wajib: true, Pilihan: jenisDNS},
				{Nama: "nama", Jenis: "string", Ket: "@ untuk domainnya sendiri, atau subdomain seperti www", Wajib: true, Pola: polaNamaDNS, PolaKet: "contoh yang benar @, www, atau _dmarc", Maks: 253}}, isian...),
			Ket: "Menambah satu rekaman DNS. Untuk membuka aplikasi di STB ke internet, pakai alamat_buat, bukan ini.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				c, z, err := siap(ctx, a)
				if err != nil {
					return nil, err
				}
				if a.S("isi") == "" {
					return nil, galat(400, "isi wajib diisi")
				}
				x := rekamanCF{Type: a.S("jenis"), Name: namaLengkapDNS(a.S("nama"), z.Name), Content: a.S("isi")}
				isi(&x, a)
				if err := lengkapiDNS(&x, proxy(a)); err != nil {
					return nil, err
				}
				var baru rekamanCF
				if _, err := c.minta(ctx, "POST", "/zones/"+z.ID+"/dns_records", x, &baru); err != nil {
					return nil, err
				}
				return map[string]any{"pesan": fmt.Sprintf("DNS %s %s ditambahkan", x.Type, x.Name), "dns": p.susunDNS(baru)}, nil
			}},
		{ID: "dns_ubah", Judul: "Ubah DNS", Metode: "PUT", Jalur: "/domain/{domain}/dns/{id}", Izin: IzinPenuh, Param: append([]Param{domain, id}, isian...),
			Ket: "Mengubah isi satu rekaman DNS. Isian yang tidak dikirim tidak berubah. Untuk mengganti jenis atau namanya, hapus lalu tambah lagi.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				c, z, err := siap(ctx, a)
				if err != nil {
					return nil, err
				}
				x, err := p.rekamanBebas(ctx, c, z, a.S("id"))
				if err != nil {
					return nil, err
				}
				if !slices.Contains(jenisDNS, x.Type) {
					return nil, galat(409, "rekaman %s hanya bisa diubah di dasbor Cloudflare", x.Type)
				}
				if x.Type == "TXT" {
					x.Content = bukaTXT(x.Content)
				}
				if s := a.S("isi"); s != "" {
					x.Content = s
				}
				q := proxy(a)
				if lama := x.Proxied; q == nil {
					q = &lama
				}
				isi(&x, a)
				if err := lengkapiDNS(&x, q); err != nil {
					return nil, err
				}
				var baru rekamanCF
				ubah := map[string]any{"type": x.Type, "name": x.Name, "content": x.Content, "proxied": x.Proxied, "ttl": x.TTL, "comment": x.Comment}
				if x.Priority != nil {
					ubah["priority"] = *x.Priority
				}
				if _, err := c.minta(ctx, "PATCH", "/zones/"+z.ID+"/dns_records/"+x.ID, ubah, &baru); err != nil {
					return nil, err
				}
				return map[string]any{"pesan": fmt.Sprintf("DNS %s %s diubah", x.Type, x.Name), "dns": p.susunDNS(baru)}, nil
			}},
		{ID: "dns_hapus", Judul: "Hapus DNS", Metode: "DELETE", Jalur: "/domain/{domain}/dns/{id}", Izin: IzinPenuh, Param: []Param{domain, id},
			Ket: "Menghapus satu rekaman DNS.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				c, z, err := siap(ctx, a)
				if err != nil {
					return nil, err
				}
				x, err := p.rekamanBebas(ctx, c, z, a.S("id"))
				if err != nil {
					return nil, err
				}
				_, err = c.minta(ctx, "DELETE", "/zones/"+z.ID+"/dns_records/"+x.ID, nil, nil)
				return beres("DNS %s %s dihapus", x.Type, x.Name), err
			}},
	}
}
