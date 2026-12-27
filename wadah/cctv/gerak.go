package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	lajuGerak  = 0.5
	lamaTekan  = 3 * time.Second // tombol yang ditahan dikabarkan tiap detik. Tanpa kabar selama ini kamera dihentikan
	wsseOnvif  = "http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-"
	skemaOnvif = "http://www.onvif.org/ver10/schema"
	ptzOnvif   = "http://www.onvif.org/ver20/ptz/wsdl"
)

var polaTeks = regexp.MustCompile(`<[^>]*Text[^>]*>([^<]+)<`)

// onvif menggerakkan satu kamera. Caranya sama dengan Onvif.kt di aplikasi TV, akunnya diambil dari alamat RTSP.
type onvif struct {
	dasar, pengguna, sandi string
	profil                 string
	masuk                  bool
}

func buatOnvif(k Kamera) (*onvif, error) {
	u, err := url.Parse(k.URL)
	if err != nil || u.Hostname() == "" {
		return nil, errors.New("alamat kamera tidak sah")
	}
	o := &onvif{dasar: "http://" + net.JoinHostPort(u.Hostname(), strconv.Itoa(k.PortOnvif)) + "/onvif/", pengguna: u.User.Username()}
	o.sandi, _ = u.User.Password()
	return o, nil
}

func (o *onvif) kirim(ctx context.Context, layanan, isi string) (int, string, error) {
	kepala := ""
	if o.masuk {
		var nama bytes.Buffer
		_ = xml.EscapeText(&nama, []byte(o.pengguna))
		n, t := acak(16), time.Now().UTC().Format("2006-01-02T15:04:05Z")
		h := sha1.Sum([]byte(string(n) + t + o.sandi))
		kepala = `<s:Header><Security xmlns="` + wsseOnvif + `wssecurity-secext-1.0.xsd"><UsernameToken><Username>` + nama.String() +
			`</Username><Password Type="` + wsseOnvif + `username-token-profile-1.0#PasswordDigest">` + base64.StdEncoding.EncodeToString(h[:]) +
			`</Password><Nonce EncodingType="` + wsseOnvif + `soap-message-security-1.0#Base64Binary">` + base64.StdEncoding.EncodeToString(n) +
			`</Nonce><Created xmlns="` + wsseOnvif + `wssecurity-utility-1.0.xsd">` + t + `</Created></UsernameToken></Security></s:Header>`
	}
	ctx, batal := context.WithTimeout(ctx, 6*time.Second)
	defer batal()
	r, err := http.NewRequestWithContext(ctx, "POST", o.dasar+layanan, strings.NewReader(`<?xml version="1.0" encoding="UTF-8"?><s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope">`+kepala+`<s:Body>`+isi+`</s:Body></s:Envelope>`))
	if err != nil {
		return 0, "", err
	}
	r.Header.Set("Content-Type", "application/soap+xml; charset=utf-8")
	j, err := http.DefaultClient.Do(r)
	if err != nil {
		return 0, "", errors.New("kamera tidak menjawab di port ONVIF")
	}
	defer j.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(j.Body, 1<<20))
	return j.StatusCode, string(b), nil
}

func (o *onvif) minta(ctx context.Context, layanan, isi string) (string, error) {
	kode, teks, err := o.kirim(ctx, layanan, isi)
	if err == nil && !o.masuk && o.pengguna != "" && (kode == 401 || kode > 299 && (strings.Contains(teks, "NotAuthorized") || strings.Contains(teks, "Unauthorized"))) {
		o.masuk = true
		kode, teks, err = o.kirim(ctx, layanan, isi)
	}
	if err != nil {
		return "", err
	}
	if kode < 200 || kode > 299 {
		alasan := fmt.Sprintf("kamera menolak (%d)", kode)
		if m := polaTeks.FindStringSubmatch(teks); m != nil {
			alasan += ": " + m[1][:min(len(m[1]), 100)]
		}
		return "", errors.New(alasan)
	}
	return teks, nil
}

// gerak dengan 0, 0 menghentikan kamera.
func (o *onvif) gerak(ctx context.Context, x, y float64) error {
	if o.profil == "" {
		s, err := o.minta(ctx, "media_service", `<GetProfiles xmlns="http://www.onvif.org/ver10/media/wsdl"/>`)
		if err != nil {
			return err
		}
		m := polaToken.FindStringSubmatch(s)
		if m == nil {
			return errors.New("kamera tidak punya profil ONVIF")
		}
		o.profil = m[1]
	}
	isi := `<Stop xmlns="` + ptzOnvif + `"><ProfileToken>` + o.profil + `</ProfileToken><PanTilt>true</PanTilt><Zoom>true</Zoom></Stop>`
	if x != 0 || y != 0 {
		isi = fmt.Sprintf(`<ContinuousMove xmlns="%s"><ProfileToken>%s</ProfileToken><Velocity><PanTilt xmlns="%s" x="%g" y="%g"/></Velocity></ContinuousMove>`, ptzOnvif, o.profil, skemaOnvif, x, y)
	}
	_, err := o.minta(ctx, "ptz_service", isi)
	return err
}

func arahGerak(s string, balik bool) (x, y float64, sah bool) {
	kiri := -lajuGerak
	if balik {
		kiri = lajuGerak
	}
	switch s {
	case "kiri":
		return kiri, 0, true
	case "kanan":
		return -kiri, 0, true
	case "atas":
		return 0, lajuGerak, true
	case "bawah":
		return 0, -lajuGerak, true
	}
	return 0, 0, s == "henti"
}

// layaniGerak menjalankan perintah satu penonton secara berurutan. Kamera selalu dihentikan kalau penontonnya hilang
// saat tombol masih ditahan, supaya tidak berputar terus.
func layaniGerak(ctx context.Context, k Kamera, perintah <-chan string, gagal func(error)) {
	o, err := buatOnvif(k)
	kini := "henti"
	lakukan := func(s string) {
		x, y, sah := arahGerak(s, k.BalikX)
		if !sah || s == kini {
			return
		}
		kini = s
		if err == nil {
			if e := o.gerak(context.WithoutCancel(ctx), x, y); e != nil {
				gagal(e)
			}
		} else {
			gagal(err)
		}
	}
	defer lakukan("henti")
	for {
		var habis <-chan time.Time
		if kini != "henti" {
			habis = time.After(lamaTekan)
		}
		select {
		case <-ctx.Done():
			return
		case <-habis:
			lakukan("henti")
		case s := <-perintah:
			lakukan(s)
		}
	}
}
