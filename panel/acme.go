package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// Klien ACME (RFC 8555) secukupnya: meminta satu sertifikat dari Let's Encrypt dengan bukti berupa rekaman DNS.

var alamatACME = "https://acme-v02.api.letsencrypt.org/directory" // diganti saat uji dan di mode demo
var klienACME = &http.Client{Timeout: 40 * time.Second}

const urnACME = "urn:ietf:params:acme:error:"

type acme struct {
	alamat struct {
		Nonce   string `json:"newNonce"`
		Akun    string `json:"newAccount"`
		Pesanan string `json:"newOrder"`
	}
	kunci *ecdsa.PrivateKey
	kid   string // alamat akun
	nonce string
}

// akunACME disimpan supaya sertifikat berikutnya memakai akun yang sama.
type akunACME struct {
	Kunci  []byte `json:"kunci"`
	Kid    string `json:"kid"`
	Server string `json:"server"`
}

type galatACME struct {
	Jenis string `json:"type"`
	Rinci string `json:"detail"`
	Sub   []struct {
		Jenis string `json:"type"`
		Rinci string `json:"detail"`
	} `json:"subproblems"`
}

func (g *galatACME) Error() string {
	s := g.Rinci
	for _, x := range g.Sub {
		s += "; " + x.Rinci
	}
	return s
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func buatKunciEC() (*ecdsa.PrivateKey, error) { return ecdsa.GenerateKey(elliptic.P256(), rand.Reader) }

// titik memberi koordinat kunci umum, masing-masing 32 byte.
func titikEC(k *ecdsa.PublicKey) (x, y []byte, err error) {
	e, err := k.ECDH()
	if err != nil {
		return nil, nil, err
	}
	b := e.Bytes()
	return b[1:33], b[33:65], nil
}

func bukaACME(ctx context.Context, berkas string) (*acme, error) {
	a := &acme{}
	r, err := http.NewRequestWithContext(ctx, "GET", alamatACME, nil)
	if err != nil {
		return nil, err
	}
	resp, err := klienACME.Do(r)
	if err != nil {
		return nil, galat(502, "Let's Encrypt tidak bisa dihubungi. Periksa internet STB")
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&a.alamat); err != nil || resp.StatusCode != 200 || a.alamat.Pesanan == "" {
		return nil, galat(502, "Let's Encrypt sedang tidak melayani (kode %d). Coba lagi nanti", resp.StatusCode)
	}
	var s akunACME
	if b, err := os.ReadFile(berkas); err == nil && json.Unmarshal(b, &s) == nil && s.Server == alamatACME {
		if a.kunci, err = x509.ParseECPrivateKey(s.Kunci); err == nil {
			a.kid = s.Kid
			return a, nil
		}
	}
	if a.kunci, err = buatKunciEC(); err != nil {
		return nil, err
	}
	h, _, err := a.kirim(ctx, a.alamat.Akun, map[string]any{"termsOfServiceAgreed": true})
	if err != nil {
		return nil, err
	}
	if a.kid = h.Get("Location"); a.kid == "" {
		return nil, galat(502, "Let's Encrypt tidak memberi alamat akun")
	}
	s = akunACME{Kid: a.kid, Server: alamatACME}
	if s.Kunci, err = x509.MarshalECPrivateKey(a.kunci); err != nil {
		return nil, err
	}
	b, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	return a, tulisUtuh(berkas, b)
}

func (a *acme) jwk() (map[string]string, error) {
	x, y, err := titikEC(&a.kunci.PublicKey)
	return map[string]string{"crv": "P-256", "kty": "EC", "x": b64(x), "y": b64(y)}, err
}

// kirim menandatangani satu permintaan. isi nil berarti hanya membaca (POST-as-GET).
func (a *acme) kirim(ctx context.Context, alamat string, isi any) (http.Header, []byte, error) {
	muatan := ""
	if isi != nil {
		b, err := json.Marshal(isi)
		if err != nil {
			return nil, nil, err
		}
		muatan = b64(b)
	}
	for coba := 0; ; coba++ {
		if a.nonce == "" {
			r, err := http.NewRequestWithContext(ctx, "HEAD", a.alamat.Nonce, nil)
			if err != nil {
				return nil, nil, err
			}
			resp, err := klienACME.Do(r)
			if err != nil {
				return nil, nil, galat(502, "Let's Encrypt tidak bisa dihubungi. Periksa internet STB")
			}
			resp.Body.Close()
			a.nonce = resp.Header.Get("Replay-Nonce")
		}
		kepala := map[string]any{"alg": "ES256", "nonce": a.nonce, "url": alamat}
		a.nonce = "" // sekali pakai
		if a.kid != "" {
			kepala["kid"] = a.kid
		} else {
			j, err := a.jwk()
			if err != nil {
				return nil, nil, err
			}
			kepala["jwk"] = j
		}
		k, err := json.Marshal(kepala)
		if err != nil {
			return nil, nil, err
		}
		kb := b64(k)
		hash := sha256.Sum256([]byte(kb + "." + muatan))
		x, y, err := ecdsa.Sign(rand.Reader, a.kunci, hash[:])
		if err != nil {
			return nil, nil, err
		}
		ttd := make([]byte, 64)
		x.FillBytes(ttd[:32])
		y.FillBytes(ttd[32:])
		b, err := json.Marshal(map[string]string{"protected": kb, "payload": muatan, "signature": b64(ttd)})
		if err != nil {
			return nil, nil, err
		}
		r, err := http.NewRequestWithContext(ctx, "POST", alamat, bytes.NewReader(b))
		if err != nil {
			return nil, nil, err
		}
		r.Header.Set("Content-Type", "application/jose+json")
		resp, err := klienACME.Do(r)
		if err != nil {
			if ctx.Err() != nil {
				return nil, nil, ctx.Err()
			}
			return nil, nil, galat(502, "sambungan ke Let's Encrypt terputus. Coba lagi")
		}
		isi, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if err != nil {
			return nil, nil, galat(502, "sambungan ke Let's Encrypt terputus. Coba lagi")
		}
		a.nonce = resp.Header.Get("Replay-Nonce")
		if resp.StatusCode < 300 {
			return resp.Header, isi, nil
		}
		var g galatACME
		if json.Unmarshal(isi, &g) != nil || g.Jenis == "" {
			return nil, nil, galat(502, "Let's Encrypt menjawab kode %d", resp.StatusCode)
		}
		if g.Jenis == urnACME+"badNonce" && coba < 4 {
			continue
		}
		return nil, nil, &g
	}
}

func (a *acme) baca(ctx context.Context, alamat string, hasil any) (http.Header, error) {
	h, b, err := a.kirim(ctx, alamat, nil)
	if err != nil {
		return h, err
	}
	return h, json.Unmarshal(b, hasil)
}

type pesananACME struct {
	Status     string     `json:"status"`
	Otorisasi  []string   `json:"authorizations"`
	Selesaikan string     `json:"finalize"`
	Sertifikat string     `json:"certificate"`
	Galat      *galatACME `json:"error"`
}

type otorisasiACME struct {
	Status    string `json:"status"`
	Tantangan []struct {
		Jenis  string     `json:"type"`
		Alamat string     `json:"url"`
		Token  string     `json:"token"`
		Galat  *galatACME `json:"error"`
	} `json:"challenges"`
}

var jedaACME = 2 * time.Second // dipendekkan saat uji

// tunggu membaca berulang kali sampai keadaannya bukan lagi salah satu dari proses.
func (a *acme) tunggu(ctx context.Context, alamat string, hasil any, status *string, proses ...string) error {
	for i := 0; i < 45; i++ {
		h, err := a.baca(ctx, alamat, hasil)
		if err != nil {
			return err
		}
		masih := false
		for _, s := range proses {
			masih = masih || *status == s
		}
		if !masih {
			return nil
		}
		j := jedaACME
		if n, err := strconv.Atoi(h.Get("Retry-After")); err == nil && n > 0 && n <= 15 && j >= time.Second {
			j = time.Duration(n) * time.Second
		}
		if tidur(ctx, j); ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return galat(504, "Let's Encrypt terlalu lama memeriksa. Coba lagi nanti")
}

// errBukti: rekaman DNS-nya belum terlihat oleh Let's Encrypt, jadi layak dicoba sekali lagi dengan jeda lebih lama.
var errBukti = errors.New("rekaman bukti di DNS belum terlihat oleh Let's Encrypt")

// sertifikat meminta satu sertifikat untuk host. pasangTXT menaruh nilai bukti di _acme-challenge.<host> dan menunggu sampai tersebar.
func (a *acme) sertifikat(ctx context.Context, host string, kunci *ecdsa.PrivateKey, pasangTXT func(nilai string) error, lapor func(string)) ([]byte, error) {
	lapor("Meminta sertifikat untuk " + host)
	h, b, err := a.kirim(ctx, a.alamat.Pesanan, map[string]any{"identifiers": []map[string]string{{"type": "dns", "value": host}}})
	if err != nil {
		return nil, err
	}
	var o pesananACME
	if err := json.Unmarshal(b, &o); err != nil {
		return nil, err
	}
	pesanan := h.Get("Location")
	j, err := a.jwk()
	if err != nil {
		return nil, err
	}
	sidik, err := json.Marshal(j) // kunci peta diurutkan menurut abjad, persis seperti yang diminta RFC 7638
	if err != nil {
		return nil, err
	}
	s := sha256.Sum256(sidik)
	for _, u := range o.Otorisasi {
		var z otorisasiACME
		if _, err := a.baca(ctx, u, &z); err != nil {
			return nil, err
		}
		if z.Status == "valid" { // masih berlaku dari permintaan sebelumnya
			continue
		}
		alamat := ""
		for _, t := range z.Tantangan {
			if t.Jenis == "dns-01" {
				alamat = t.Alamat
				n := sha256.Sum256([]byte(t.Token + "." + b64(s[:])))
				if err := pasangTXT(b64(n[:])); err != nil {
					return nil, err
				}
			}
		}
		if alamat == "" {
			return nil, galat(502, "Let's Encrypt tidak menawarkan bukti lewat DNS")
		}
		lapor("Let's Encrypt memeriksa kepemilikan domain")
		if _, _, err := a.kirim(ctx, alamat, struct{}{}); err != nil {
			return nil, err
		}
		if err := a.tunggu(ctx, u, &z, &z.Status, "pending", "processing"); err != nil {
			return nil, err
		}
		if z.Status != "valid" {
			for _, t := range z.Tantangan {
				if t.Galat != nil {
					return nil, fmt.Errorf("%w: %s", errBukti, potong(t.Galat.Error(), 300))
				}
			}
			return nil, errBukti
		}
	}
	if err := a.tunggu(ctx, pesanan, &o, &o.Status, "pending"); err != nil {
		return nil, err
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{DNSNames: []string{host}}, kunci)
	if err != nil {
		return nil, err
	}
	if o.Status == "ready" {
		if _, _, err := a.kirim(ctx, o.Selesaikan, map[string]string{"csr": b64(csr)}); err != nil {
			return nil, err
		}
		if err := a.tunggu(ctx, pesanan, &o, &o.Status, "ready", "processing"); err != nil {
			return nil, err
		}
	}
	if o.Status != "valid" || o.Sertifikat == "" {
		if o.Galat != nil {
			return nil, o.Galat
		}
		return nil, galat(502, "Let's Encrypt tidak menerbitkan sertifikat (keadaan %s)", o.Status)
	}
	_, b, err = a.kirim(ctx, o.Sertifikat, nil)
	return b, err
}

// artikanACME menjelaskan penolakan Let's Encrypt.
func artikanACME(err error) error {
	var g *galatACME
	if errors.Is(err, errBukti) {
		return galat(502, "%v", err)
	}
	if !errors.As(err, &g) {
		return err
	}
	switch strings.TrimPrefix(g.Jenis, urnACME) {
	case "rateLimited":
		return galat(429, "Let's Encrypt menolak dulu karena terlalu sering diminta: %s", potong(g.Error(), 300))
	case "caa":
		return galat(409, "rekaman CAA di domain ini melarang Let's Encrypt. Hapus atau ubah rekaman itu dulu")
	case "rejectedIdentifier":
		return galat(400, "Let's Encrypt tidak mau membuat sertifikat untuk nama ini: %s", potong(g.Error(), 300))
	case "accountDoesNotExist":
		return galat(502, "akun Let's Encrypt di STB tidak dikenal lagi. Coba sekali lagi")
	}
	return galat(502, "Let's Encrypt menolak: %s", potong(g.Error(), 300))
}
