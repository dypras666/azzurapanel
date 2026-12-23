package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// awanDemo meniru Cloudflare dan Let's Encrypt di komputer ini, supaya mode demo dan uji tidak menyentuh akun siapa pun.
type awanDemo struct {
	mu       sync.Mutex
	alamat   string
	token    map[string][]*akunAwan // satu akun atau lebih untuk tiap token
	nonce    map[string]bool
	akun     map[string]*ecdsa.PublicKey // akun Let's Encrypt menurut alamatnya
	pesanan  map[string]*pesananAwan
	kunciCA  *ecdsa.PrivateKey
	ca       *x509.Certificate
	berlaku  time.Duration // masa berlaku sertifikat yang diterbitkan
	mintaCF  int           // jumlah permintaan yang masuk ke Cloudflare tiruan
	tolakTXT int           // sekian bukti pertama dianggap belum terlihat
}

type akunAwan struct {
	akunCF
	zona   []*zonaAwan
	tunnel map[string]*tunnelAwan
}

type zonaAwan struct {
	zonaCF
	dns   []*rekamanCF
	lama  []rekamanCF // yang ditemukan pemindai
	https string
}

type tunnelAwan struct {
	ID     string          `json:"id"`
	Nama   string          `json:"name"`
	Setel  json.RawMessage `json:"-"`
	Dibuat time.Time       `json:"created_at"`
	Hapus  *time.Time      `json:"deleted_at"`
}

type pesananAwan struct {
	host, status, bukti, token string
	galat                      *galatACME
	pem                        []byte
}

// awan adalah server tiruan yang sedang dipakai.
var awan *awanDemo

func cloudflareDemo() (cf, acme string, err error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", "", err
	}
	a := &awanDemo{alamat: "http://" + l.Addr().String(), token: map[string][]*akunAwan{}, nonce: map[string]bool{}, akun: map[string]*ecdsa.PublicKey{}, pesanan: map[string]*pesananAwan{}, berlaku: 90 * 24 * time.Hour}
	if a.kunciCA, err = buatKunciEC(); err != nil {
		return "", "", err
	}
	kini := time.Now()
	t := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{Organization: []string{"Let's Encrypt (contoh)"}, CommonName: "Contoh E7"}, NotBefore: kini.Add(-time.Hour), NotAfter: kini.AddDate(5, 0, 0), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	b, err := x509.CreateCertificate(rand.Reader, t, t, &a.kunciCA.PublicKey, a.kunciCA)
	if err != nil {
		return "", "", err
	}
	if a.ca, err = x509.ParseCertificate(b); err != nil {
		return "", "", err
	}
	awan = a
	go http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if strings.HasPrefix(r.URL.Path, "/acme/") {
			a.layaniACME(w, r)
			return
		}
		a.mintaCF++
		a.layaniCF(w, r)
	}))
	return a.alamat, a.alamat + "/acme/directory", nil
}

func idAcak() string { return hex.EncodeToString(acak(16)) }

func buatZonaAwan(nama, status string, akun akunCF, isi ...rekamanCF) *zonaAwan {
	z := &zonaAwan{zonaCF: zonaCF{ID: idAcak(), Name: nama, Status: status, NameServer: []string{"dana.ns.cloudflare.com", "rob.ns.cloudflare.com"}, Account: akun}, https: "off"}
	if z.Plan.Name = "Free Website"; status != "active" {
		z.Dulu = []string{"ns1.tempatbeli.id", "ns2.tempatbeli.id"}
	}
	for _, x := range isi {
		x.ID, x.Name = idAcak(), namaLengkapDNS(x.Name, nama)
		if x.TTL == 0 {
			x.TTL = 1
		}
		z.dns = append(z.dns, &x)
	}
	return z
}

// punya memberi akun sebuah token. Isi awalnya sama untuk semua token yang bentuknya benar.
func (a *awanDemo) punya(token string) []*akunAwan {
	if strings.Contains(token, "salah") || !polaTokenCF.MatchString(token) {
		return nil
	}
	if a.token[token] == nil {
		buat := func(nama string) *akunAwan {
			k := akunCF{idAcak(), nama}
			return &akunAwan{akunCF: k, tunnel: map[string]*tunnelAwan{}, zona: []*zonaAwan{
				buatZonaAwan("contoh-toko.com", "active", k,
					rekamanCF{Type: "A", Name: "@", Content: "203.0.113.24", Proxied: true},
					rekamanCF{Type: "CNAME", Name: "www", Content: "contoh-toko.com", Proxied: true},
					rekamanCF{Type: "MX", Name: "@", Content: "mail.contoh-toko.com", Priority: new(int)},
					rekamanCF{Type: "A", Name: "mail", Content: "203.0.113.25"},
					rekamanCF{Type: "TXT", Name: "@", Content: `"v=spf1 mx -all"`},
					rekamanCF{Type: "CAA", Name: "@", Content: `0 issue "letsencrypt.org"`}),
				buatZonaAwan("tokobaru.id", "pending", k)}}
		}
		a.token[token] = []*akunAwan{buat("Toko Contoh")}
		if strings.Contains(token, "banyak") {
			a.token[token] = append(a.token[token], buat("Kantor Contoh"))
		}
	}
	return a.token[token]
}

func jawabCF(w http.ResponseWriter, status int, hasil any, kode int, pesan string) {
	j := map[string]any{"success": status < 400, "result": hasil, "errors": []any{}, "messages": []any{}, "result_info": map[string]int{"page": 1, "total_pages": 1}}
	if status >= 400 {
		j["errors"] = []any{map[string]any{"code": kode, "message": pesan}}
	}
	tulisJSON(w, status, j)
}

func (a *awanDemo) layaniCF(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	akun := a.punya(token)
	if akun == nil {
		if r.URL.Path == "/user/tokens/verify" {
			jawabCF(w, 401, nil, 1000, "Invalid API Token")
			return
		}
		jawabCF(w, 403, nil, 9109, "Invalid access token")
		return
	}
	ruas := pecahJalur(r.URL.Path)
	isi := map[string]any{}
	_ = json.NewDecoder(r.Body).Decode(&isi)
	hilang := func() { jawabCF(w, 404, nil, 1001, "not found") }
	switch {
	case r.URL.Path == "/user/tokens/verify":
		jawabCF(w, 200, map[string]string{"status": "active"}, 0, "")
	case r.URL.Path == "/accounts":
		l := []akunCF{}
		for _, x := range akun {
			l = append(l, x.akunCF)
		}
		jawabCF(w, 200, l, 0, "")
	case r.URL.Path == "/zones" && r.Method == "GET":
		l := []zonaCF{}
		for _, x := range akun {
			if q := r.URL.Query().Get("account.id"); q == "" || q == x.ID {
				for _, z := range x.zona {
					l = append(l, z.zonaCF)
				}
			}
		}
		jawabCF(w, 200, l, 0, "")
	case r.URL.Path == "/zones" && r.Method == "POST":
		nama := teksIsian(isi, "name")
		if slices.ContainsFunc(akun[0].zona, func(z *zonaAwan) bool { return z.Name == nama }) {
			jawabCF(w, 400, nil, 1061, nama+" already exists")
			return
		}
		z := buatZonaAwan(nama, "pending", akun[0].akunCF)
		z.lama = []rekamanCF{{Type: "A", Name: nama, Content: "198.51.100.7", TTL: 1}, {Type: "MX", Name: nama, Content: "mail." + nama, Priority: new(int), TTL: 1}, {Type: "TXT", Name: nama, Content: `"v=spf1 mx -all"`, TTL: 1}}
		akun[0].zona = append(akun[0].zona, z)
		jawabCF(w, 200, z.zonaCF, 0, "")
	case len(ruas) > 2 && ruas[0] == "zones":
		for _, x := range akun {
			for _, z := range x.zona {
				if z.ID == ruas[1] {
					a.layaniZona(w, r, z, ruas[2:], isi)
					return
				}
			}
		}
		hilang()
	case len(ruas) > 2 && ruas[0] == "accounts" && ruas[2] == "cfd_tunnel":
		if strings.Contains(token, "kurang") {
			jawabCF(w, 403, nil, 10000, "Authentication error")
			return
		}
		for _, x := range akun {
			if x.ID == ruas[1] {
				a.layaniTunnel(w, r, x, ruas[3:], isi)
				return
			}
		}
		hilang()
	default:
		hilang()
	}
}

func (a *awanDemo) layaniZona(w http.ResponseWriter, r *http.Request, z *zonaAwan, ruas []string, isi map[string]any) {
	kunci := r.Method + " " + strings.Join(ruas, "/")
	switch {
	case kunci == "PUT activation_check":
		if z.Status = "active"; z.Name == "tokobaru.id" && !cepatDemo { // di mode demo tetap menunggu
			z.Status = "pending"
		}
		jawabCF(w, 200, map[string]string{"id": z.ID}, 0, "")
	case kunci == "PATCH settings/always_use_https":
		z.https = teksIsian(isi, "value")
		jawabCF(w, 200, map[string]string{"id": "always_use_https", "value": z.https}, 0, "")
	case kunci == "GET settings/always_use_https":
		jawabCF(w, 200, map[string]string{"id": "always_use_https", "value": z.https}, 0, "")
	case ruas[0] != "dns_records":
		jawabCF(w, 404, nil, 1001, "not found")
	case kunci == "GET dns_records":
		l := []rekamanCF{}
		for _, x := range z.dns {
			if q := r.URL.Query().Get("name.exact"); q == "" || q == x.Name {
				l = append(l, *x)
			}
		}
		slices.SortStableFunc(l, func(a, b rekamanCF) int { return strings.Compare(a.Name, b.Name) })
		jawabCF(w, 200, l, 0, "")
	case kunci == "POST dns_records":
		x, kode := z.tambah(isi)
		if kode != 0 {
			jawabCF(w, 400, nil, kode, "An A, AAAA, or CNAME record with that host already exists.")
			return
		}
		jawabCF(w, 200, x, 0, "")
	case kunci == "POST dns_records/batch":
		cadangan, hasil := slices.Clone(z.dns), []*rekamanCF{}
		for _, h := range isi["deletes"].([]any) {
			id := h.(map[string]any)["id"]
			z.dns = slices.DeleteFunc(z.dns, func(x *rekamanCF) bool { return x.ID == id })
		}
		for _, h := range isi["posts"].([]any) {
			x, kode := z.tambah(h.(map[string]any))
			if kode != 0 {
				z.dns = cadangan
				jawabCF(w, 400, nil, kode, "An A, AAAA, or CNAME record with that host already exists.")
				return
			}
			hasil = append(hasil, x)
		}
		jawabCF(w, 200, map[string]any{"deletes": isi["deletes"], "posts": hasil}, 0, "")
	case kunci == "POST dns_records/scan/trigger":
		jawabCF(w, 200, nil, 0, "")
	case kunci == "GET dns_records/scan/review":
		jawabCF(w, 200, append([]rekamanCF{}, z.lama...), 0, "")
	case kunci == "POST dns_records/scan/review":
		for _, h := range isi["accepts"].([]any) {
			_, _ = z.tambah(h.(map[string]any))
		}
		z.lama = nil
		jawabCF(w, 200, nil, 0, "")
	case len(ruas) == 2:
		i := slices.IndexFunc(z.dns, func(x *rekamanCF) bool { return x.ID == ruas[1] })
		if i < 0 {
			jawabCF(w, 404, nil, 81044, "Record does not exist.")
			return
		}
		x := z.dns[i]
		switch r.Method {
		case "PATCH":
			b, _ := json.Marshal(isi)
			_ = json.Unmarshal(b, x)
		case "DELETE":
			z.dns = slices.Delete(z.dns, i, i+1)
		}
		jawabCF(w, 200, *x, 0, "")
	default:
		jawabCF(w, 404, nil, 1001, "not found")
	}
}

func (z *zonaAwan) tambah(isi map[string]any) (*rekamanCF, int) {
	b, _ := json.Marshal(isi)
	x := &rekamanCF{}
	_ = json.Unmarshal(b, x)
	alamat := func(j string) bool { return j == "A" || j == "AAAA" || j == "CNAME" }
	for _, y := range z.dns {
		switch {
		case y.Name != x.Name:
		case y.Type == x.Type && y.Content == x.Content:
			return nil, 81058
		case alamat(x.Type) && alamat(y.Type) && (x.Type == "CNAME" || y.Type == "CNAME"):
			return nil, 81053
		}
	}
	x.ID = idAcak()
	z.dns = append(z.dns, x)
	return x, 0
}

func (a *awanDemo) layaniTunnel(w http.ResponseWriter, r *http.Request, x *akunAwan, ruas []string, isi map[string]any) {
	if len(ruas) == 0 {
		if r.Method == "POST" {
			t := &tunnelAwan{ID: idAcak(), Nama: teksIsian(isi, "name"), Dibuat: time.Now(), Setel: json.RawMessage(`null`)}
			x.tunnel[t.ID] = t
			jawabCF(w, 200, t, 0, "")
			return
		}
		jawabCF(w, 200, []any{}, 0, "")
		return
	}
	t := x.tunnel[ruas[0]]
	if t == nil {
		jawabCF(w, 404, nil, 1055, "Tunnel not found")
		return
	}
	switch kunci := r.Method + " " + strings.Join(ruas[1:], "/"); kunci {
	case "GET ":
		jawabCF(w, 200, t, 0, "")
	case "DELETE ":
		kini := time.Now()
		t.Hapus = &kini
		jawabCF(w, 200, t, 0, "")
	case "GET token":
		jawabCF(w, 200, base64.StdEncoding.EncodeToString([]byte(t.ID)), 0, "")
	case "GET configurations":
		jawabCF(w, 200, map[string]any{"tunnel_id": t.ID, "config": t.Setel}, 0, "")
	case "PUT configurations":
		t.Setel, _ = json.Marshal(isi["config"])
		jawabCF(w, 200, map[string]any{"tunnel_id": t.ID, "config": t.Setel}, 0, "")
	default:
		jawabCF(w, 404, nil, 1001, "not found")
	}
}

// ---- Let's Encrypt tiruan ----

func (a *awanDemo) tolakACME(w http.ResponseWriter, status int, jenis, pesan string) {
	tulisJSON(w, status, map[string]any{"type": urnACME + jenis, "detail": pesan, "status": status})
}

func (a *awanDemo) layaniACME(w http.ResponseWriter, r *http.Request) {
	n := b64(acak(12))
	a.nonce[n] = true
	w.Header().Set("Replay-Nonce", n)
	dasar := a.alamat + "/acme/"
	ruas := pecahJalur(strings.TrimPrefix(r.URL.Path, "/acme/"))
	switch ruas[0] {
	case "directory":
		tulisJSON(w, 200, map[string]string{"newNonce": dasar + "nonce", "newAccount": dasar + "akun", "newOrder": dasar + "pesan"})
		return
	case "nonce":
		return
	}
	isi, kid, tolak := a.periksaJWS(r)
	if tolak != "" {
		a.tolakACME(w, 400, tolak, "permintaan tidak sah: "+tolak)
		return
	}
	if ruas[0] == "akun" {
		w.Header().Set("Location", kid)
		tulisJSON(w, 201, map[string]string{"status": "valid"})
		return
	}
	if ruas[0] == "pesan" {
		var x struct{ Identifiers []struct{ Value string } }
		if json.Unmarshal(isi, &x) != nil || len(x.Identifiers) != 1 {
			a.tolakACME(w, 400, "malformed", "nama tidak terbaca")
			return
		}
		id := idAcak()
		a.pesanan[id] = &pesananAwan{host: x.Identifiers[0].Value, status: "pending", bukti: "pending", token: b64(acak(18))}
		w.Header().Set("Location", dasar+"lihat/"+id)
		tulisJSON(w, 201, map[string]any{"status": "pending", "authorizations": []string{dasar + "izin/" + id}, "finalize": dasar + "akhir/" + id})
		return
	}
	var o *pesananAwan
	if len(ruas) == 2 {
		o = a.pesanan[ruas[1]]
	}
	if o == nil {
		a.tolakACME(w, 404, "malformed", "tidak ada")
		return
	}
	id := ruas[1]
	tantangan := map[string]any{"type": "dns-01", "url": dasar + "bukti/" + id, "token": o.token, "status": o.bukti}
	if o.galat != nil {
		tantangan["error"] = o.galat
	}
	lihat := map[string]any{"status": o.status, "authorizations": []string{dasar + "izin/" + id}, "finalize": dasar + "akhir/" + id, "certificate": dasar + "ambil/" + id}
	switch ruas[0] {
	case "izin":
		tulisJSON(w, 200, map[string]any{"status": o.bukti, "challenges": []any{map[string]any{"type": "http-01", "url": dasar + "lain/" + id, "token": o.token}, tantangan}})
	case "bukti":
		k := a.akun[kid]
		x, y, _ := titikEC(k)
		s := sha256.Sum256([]byte(fmt.Sprintf(`{"crv":"P-256","kty":"EC","x":"%s","y":"%s"}`, b64(x), b64(y))))
		h := sha256.Sum256([]byte(o.token + "." + b64(s[:])))
		if o.bukti, o.status = "invalid", "invalid"; a.tolakTXT > 0 {
			a.tolakTXT--
		} else if a.adaTXT("_acme-challenge."+o.host, b64(h[:])) {
			o.bukti, o.status = "valid", "ready"
		}
		if o.bukti == "invalid" {
			o.galat = &galatACME{Jenis: urnACME + "dns", Rinci: "DNS problem: NXDOMAIN looking up TXT for _acme-challenge." + o.host}
		}
		tulisJSON(w, 200, tantangan)
	case "akhir":
		if o.status != "ready" {
			a.tolakACME(w, 403, "orderNotReady", "belum siap")
			return
		}
		var x struct{ Csr string }
		_ = json.Unmarshal(isi, &x)
		if o.pem = a.terbitkan(x.Csr, o.host); o.pem == nil {
			a.tolakACME(w, 400, "badCSR", "CSR tidak cocok")
			return
		}
		o.status, lihat["status"] = "valid", "valid"
		tulisJSON(w, 200, lihat)
	case "lihat":
		tulisJSON(w, 200, lihat)
	case "ambil":
		w.Header().Set("Content-Type", "application/pem-certificate-chain")
		_, _ = w.Write(o.pem)
	default:
		a.tolakACME(w, 404, "malformed", "tidak ada")
	}
}

func (a *awanDemo) adaTXT(nama, nilai string) bool {
	for _, l := range a.token {
		for _, x := range l {
			for _, z := range x.zona {
				for _, d := range z.dns {
					if d.Type == "TXT" && d.Name == nama && bukaTXT(d.Content) == nilai {
						return true
					}
				}
			}
		}
	}
	return false
}

func (a *awanDemo) terbitkan(csr, host string) []byte {
	b, _ := base64.RawURLEncoding.DecodeString(csr)
	c, err := x509.ParseCertificateRequest(b)
	if err != nil || c.CheckSignature() != nil || !slices.Equal(c.DNSNames, []string{host}) {
		return nil
	}
	kini := time.Now()
	t := &x509.Certificate{SerialNumber: new(big.Int).SetBytes(acak(16)), NotBefore: kini.Add(-time.Hour), NotAfter: kini.Add(a.berlaku), DNSNames: c.DNSNames, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	x, err := x509.CreateCertificate(rand.Reader, t, a.ca, c.PublicKey, a.kunciCA)
	if err != nil {
		return nil
	}
	return append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: x}), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: a.ca.Raw})...)
}

// periksaJWS menolak permintaan yang tanda tangan, nonce, atau alamatnya salah, seperti server yang sebenarnya.
func (a *awanDemo) periksaJWS(r *http.Request) (isi []byte, kid, tolak string) {
	var j struct{ Protected, Payload, Signature string }
	if json.NewDecoder(r.Body).Decode(&j) != nil || r.Header.Get("Content-Type") != "application/jose+json" {
		return nil, "", "malformed"
	}
	buka := func(s string) []byte { b, _ := base64.RawURLEncoding.DecodeString(s); return b }
	var k struct {
		Alg, Nonce, URL, Kid string
		JWK                  *struct{ X, Y string }
	}
	if json.Unmarshal(buka(j.Protected), &k) != nil || k.Alg != "ES256" || k.URL != a.alamat+r.URL.Path {
		return nil, "", "malformed"
	}
	if !a.nonce[k.Nonce] {
		return nil, "", "badNonce"
	}
	delete(a.nonce, k.Nonce)
	kunci := a.akun[k.Kid]
	if k.JWK != nil {
		kunci = &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(buka(k.JWK.X)), Y: new(big.Int).SetBytes(buka(k.JWK.Y))}
	}
	if kunci == nil {
		return nil, "", "accountDoesNotExist"
	}
	h, s := sha256.Sum256([]byte(j.Protected+"."+j.Payload)), buka(j.Signature)
	if len(s) != 64 || !ecdsa.Verify(kunci, h[:], new(big.Int).SetBytes(s[:32]), new(big.Int).SetBytes(s[32:])) {
		return nil, "", "malformed"
	}
	if k.JWK != nil {
		k.Kid = a.alamat + "/acme/orang/" + idAcak()
		a.akun[k.Kid] = kunci
	}
	return buka(j.Payload), k.Kid, ""
}

// ---- cloudflared tiruan ----

type tunnelDemo struct {
	mu    sync.Mutex
	versi string
	mulai map[bool]time.Time
	host  string
	tanya map[string]time.Time // kapan sebuah alamat pertama kali diperiksa
	gagal bool                 // untuk menguji STB yang tidak bisa tersambung
}

func (t *tunnelDemo) Versi() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.versi
}

func (t *tunnelDemo) Pasang(ctx context.Context, terbaru bool, lapor func(string)) error {
	for i := 20; i <= 100; i += 40 {
		lapor(fmt.Sprintf("Mengunduh cloudflared %s, %d%%", cloudflaredTeruji["arm64"].versi, i))
		jeda(ctx, 700)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.versi = cloudflaredTeruji["arm64"].versi
	return nil
}

func (t *tunnelDemo) Nyalakan(_ context.Context, cepat bool, isi string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.mulai[cepat] = time.Now(); cepat {
		t.host = "contoh-warung-" + hex.EncodeToString(acak(3)) + ".trycloudflare.com"
	}
	return nil
}

func (t *tunnelDemo) Hentikan(_ context.Context, cepat bool) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.mulai, cepat)
	return nil
}

func (t *tunnelDemo) Keadaan(_ context.Context, cepat bool) KeadaanTunnel {
	t.mu.Lock()
	defer t.mu.Unlock()
	m, ada := t.mulai[cepat]
	switch {
	case !ada:
		return KeadaanTunnel{Keadaan: "berhenti"}
	case t.gagal:
		return KeadaanTunnel{Keadaan: "gagal"}
	case !cepatDemo && time.Since(m) < 3*time.Second:
		return KeadaanTunnel{Keadaan: "menyambung", Mulai: &m, Memori: 12 * mb}
	}
	k := KeadaanTunnel{Keadaan: "jalan", Sambungan: 4, Mulai: &m, Memori: 27 * mb, CPU: 0.3}
	if cepat {
		k.Sambungan, k.Host = 1, t.host
	}
	return k
}

func (t *tunnelDemo) Log(_ context.Context, cepat bool, baris int) (string, error) {
	s := time.Now().Add(-9 * time.Minute).UTC().Format("2006-01-02T15:04:05Z")
	l := s + " INF Starting tunnel\n" + s + " INF Registered tunnel connection connIndex=0 location=cgk01 protocol=quic\n" + s + " INF Registered tunnel connection connIndex=1 location=sin11 protocol=quic\n"
	if t.gagal {
		l += s + " ERR Unable to establish connection with Cloudflare edge error=\"i/o timeout\"\n"
	}
	return l, nil
}

func (t *tunnelDemo) Cek(_ context.Context, host string) (*SertifikatHost, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.tanya[host].IsZero() {
		t.tanya[host] = time.Now()
	}
	if !cepatDemo && time.Since(t.tanya[host]) < 4*time.Second {
		return nil, galat(502, "sertifikatnya belum siap di Cloudflare")
	}
	return &SertifikatHost{"Google Trust Services", time.Now().Add(74 * 24 * time.Hour).Truncate(time.Hour)}, nil
}
