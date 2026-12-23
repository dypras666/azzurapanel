package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Alamat publik mendapat sertifikat dari Cloudflare secara otomatis. Yang diurus di sini adalah sertifikat untuk membuka panel
// langsung dari jaringan rumah: nama seperti stb.contoh.com menunjuk ke IP rumah STB, dan sertifikatnya dari Let's Encrypt.

// SertifikatLokal adalah satu nama untuk jaringan rumah beserta sertifikatnya.
type SertifikatLokal struct {
	Host     string    `json:"host"`
	Domain   string    `json:"domain"`
	ZonaID   string    `json:"zona_id"`
	DNS      string    `json:"dns"` // ID rekaman A
	IP       string    `json:"ip"`
	Mulai    time.Time `json:"mulai"`
	Habis    time.Time `json:"habis"`
	Penerbit string    `json:"penerbit,omitempty"`
	Galat    string    `json:"galat,omitempty"` // penyebab gagal terakhir
	CobaLagi time.Time `json:"coba_lagi"`
	Dibuat   time.Time `json:"dibuat"`
}

// sisa memberi bagian masa berlaku yang belum terpakai, 1 berarti baru dan 0 berarti habis.
func (s SertifikatLokal) sisa() float64 {
	if !s.Habis.After(s.Mulai) {
		return 0
	}
	return max(0, float64(time.Until(s.Habis))/float64(s.Habis.Sub(s.Mulai)))
}

type gudangSertifikat struct {
	mu  sync.RWMutex
	isi map[string]*tls.Certificate
}

func (p *Panel) folderSSL() string            { return filepath.Join(p.folder, "ssl") }
func (p *Panel) berkasSSL(host string) string { return filepath.Join(p.folderSSL(), host+".pem") }
func (p *Panel) sertifikatUntuk(h string) *tls.Certificate {
	p.gudang.mu.RLock()
	defer p.gudang.mu.RUnlock()
	if c := p.gudang.isi[h]; c != nil && time.Now().Before(c.Leaf.NotAfter) {
		return c
	}
	return nil
}

// muatSertifikat membaca lagi semua sertifikat dari folder panel. Yang tidak terpakai lagi dihapus.
func (p *Panel) muatSertifikat() {
	m, simpan := map[string]*tls.Certificate{}, map[string]bool{"akun.json": true}
	for _, s := range p.simpan.Lihat().SSL {
		simpan[s.Host+".pem"] = true
		if b, err := os.ReadFile(p.berkasSSL(s.Host)); err == nil {
			if c, err := bacaSertifikat(b, s.Host); err == nil {
				m[s.Host] = c
			}
		}
	}
	l, _ := os.ReadDir(p.folderSSL())
	for _, x := range l {
		if !simpan[x.Name()] {
			_ = os.Remove(filepath.Join(p.folderSSL(), x.Name()))
		}
	}
	p.gudang.mu.Lock()
	p.gudang.isi = m
	p.gudang.mu.Unlock()
}

func bacaSertifikat(b []byte, host string) (*tls.Certificate, error) {
	c, err := tls.X509KeyPair(b, b)
	if err != nil {
		return nil, err
	}
	if c.Leaf == nil {
		if c.Leaf, err = x509.ParseCertificate(c.Certificate[0]); err != nil {
			return nil, err
		}
	}
	return &c, c.Leaf.VerifyHostname(host)
}

// pilihSertifikat memberi sertifikat menurut nama yang dibuka browser. Untuk IP dan nama lain dipakai yang dibuat sendiri.
func (p *Panel) pilihSertifikat(cadangan tls.Certificate) func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	return func(h *tls.ClientHelloInfo) (*tls.Certificate, error) {
		if c := p.sertifikatUntuk(strings.ToLower(h.ServerName)); c != nil {
			return c, nil
		}
		return &cadangan, nil
	}
}

func (p *Panel) ubahSSL(host string, f func(s *SertifikatLokal)) error {
	return p.simpan.Ubah(func(d *Data) error {
		for i := range d.SSL {
			if d.SSL[i].Host == host {
				f(&d.SSL[i])
				return nil
			}
		}
		return galat(404, "%s sudah dihapus", host)
	})
}

var jedaSebar = []time.Duration{10 * time.Second, 45 * time.Second} // waktu supaya rekaman DNS tersebar, dipendekkan saat uji

// mintaSertifikat membuktikan kepemilikan domain lewat rekaman TXT di Cloudflare, lalu menyimpan sertifikatnya.
func (p *Panel) mintaSertifikat(ctx context.Context, s SertifikatLokal, lapor func(string)) error {
	c, _, err := p.cf()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(p.folderSSL(), 0o700); err != nil {
		return err
	}
	akun := filepath.Join(p.folderSSL(), "akun.json")
	a, err := bukaACME(ctx, akun)
	if err != nil {
		return artikanACME(err)
	}
	kunci, err := buatKunciEC()
	if err != nil {
		return err
	}
	var rantai []byte
	for i, lama := range jedaSebar {
		txt := ""
		rantai, err = a.sertifikat(ctx, s.Host, kunci, func(nilai string) error {
			lapor("Menaruh bukti kepemilikan di DNS")
			var r rekamanCF
			if _, err := c.minta(ctx, "POST", "/zones/"+s.ZonaID+"/dns_records", rekamanCF{Type: "TXT", Name: "_acme-challenge." + s.Host, Content: kutipTXT(nilai), TTL: 60, Comment: catatanDNS}, &r); err != nil {
				return err
			}
			txt = r.ID
			tidur(ctx, lama)
			return ctx.Err()
		}, lapor)
		if txt != "" { // selalu dibersihkan, juga kalau tadi gagal atau dibatalkan
			x, batal := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
			_, _ = c.minta(x, "DELETE", "/zones/"+s.ZonaID+"/dns_records/"+txt, nil, nil)
			batal()
		}
		if !errors.Is(err, errBukti) || i == len(jedaSebar)-1 {
			break
		}
		lapor("Buktinya belum terlihat, dicoba sekali lagi")
	}
	if err != nil {
		var g *galatACME
		if errors.As(err, &g) && strings.HasSuffix(g.Jenis, "accountDoesNotExist") {
			_ = os.Remove(akun)
		}
		return artikanACME(err)
	}
	k, err := x509.MarshalECPrivateKey(kunci)
	if err != nil {
		return err
	}
	b := append(bytes.TrimSpace(rantai), '\n')
	b = append(b, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: k})...)
	x, err := bacaSertifikat(b, s.Host)
	if err != nil {
		return galat(502, "sertifikat dari Let's Encrypt tidak cocok: %v", err)
	}
	if err := tulisUtuh(p.berkasSSL(s.Host), b); err != nil {
		return err
	}
	if err := p.ubahSSL(s.Host, func(s *SertifikatLokal) {
		s.Mulai, s.Habis, s.Penerbit, s.Galat, s.CobaLagi = x.Leaf.NotBefore, x.Leaf.NotAfter, strings.Join(x.Leaf.Issuer.Organization, " "), "", time.Time{}
	}); err != nil {
		return err
	}
	p.muatSertifikat()
	return nil
}

// buatSSL menyiapkan nama untuk jaringan rumah: rekaman A ke IP STB, lalu sertifikatnya.
func (p *Panel) buatSSL(ctx context.Context, host string, timpa bool, lapor func(string)) (any, error) {
	z, bentrok, err := p.cekHostRumah(ctx, host, timpa)
	if err != nil {
		return nil, err
	}
	ip := p.sistem.IPRumah()
	if ip == "" {
		return nil, galat(409, "alamat IP STB di jaringan rumah tidak ditemukan")
	}
	c, _, err := p.cf()
	if err != nil {
		return nil, err
	}
	lapor("Mengarahkan " + host + " ke " + ip)
	id, err := c.gantiDNS(ctx, z.ID, bentrok, rekamanCF{Type: "A", Name: host, Content: ip, TTL: 1, Comment: catatanDNS})
	if err != nil {
		return nil, err
	}
	s := SertifikatLokal{Host: host, Domain: z.Name, ZonaID: z.ID, DNS: id, IP: ip, Dibuat: time.Now()}
	if err := p.simpan.Ubah(func(d *Data) error { d.SSL = append(d.SSL, s); return nil }); err != nil {
		return nil, err
	}
	if err := p.mintaSertifikat(ctx, s, lapor); err != nil {
		_ = p.hapusSSL(context.WithoutCancel(ctx), host)
		return nil, err
	}
	return map[string]any{"pesan": "Dari jaringan rumah, panel sekarang bisa dibuka di " + p.alamatRumah(host) + " tanpa peringatan", "alamat": p.alamatRumah(host)}, nil
}

func (p *Panel) alamatRumah(host string) string {
	return fmt.Sprintf("https://%s:%d", host, p.portAman)
}

func (p *Panel) cekHostRumah(ctx context.Context, host string, timpa bool) (zonaCF, []rekamanCF, error) {
	z, err := p.zonaAktif(ctx, host)
	if err != nil {
		return z, nil, err
	}
	d := p.simpan.Lihat()
	if slices.ContainsFunc(d.SSL, func(s SertifikatLokal) bool { return s.Host == host }) {
		return z, nil, galat(409, "%s sudah punya sertifikat", host)
	}
	if slices.ContainsFunc(d.Cloudflare.Alamat, func(a AlamatPublik) bool { return a.Host == host }) {
		return z, nil, galat(409, "%s sudah menjadi alamat publik. Pakai nama lain, misalnya stb.%s", host, z.Name)
	}
	c, _, err := p.cf()
	if err != nil {
		return z, nil, err
	}
	l, err := semuaCF[rekamanCF](ctx, c, "/zones/"+z.ID+"/dns_records?name.exact="+url.QueryEscape(host), 100)
	if err != nil {
		return z, nil, err
	}
	l = slices.DeleteFunc(l, func(r rekamanCF) bool { return r.Type != "A" && r.Type != "AAAA" && r.Type != "CNAME" })
	if len(l) > 0 && !timpa {
		return z, l, galat(409, "%s sudah dipakai rekaman DNS %s ke %s. Pakai nama lain, atau pilih ganti rekaman lama", host, l[0].Type, l[0].Content)
	}
	return z, l, nil
}

func (p *Panel) hapusSSL(ctx context.Context, host string) error {
	i := slices.IndexFunc(p.simpan.Lihat().SSL, func(s SertifikatLokal) bool { return s.Host == host })
	if i < 0 {
		return galat(404, "%s tidak punya sertifikat di panel ini", host)
	}
	s := p.simpan.Lihat().SSL[i]
	if c, _, err := p.cf(); err == nil && s.DNS != "" {
		if _, err := c.minta(ctx, "DELETE", "/zones/"+s.ZonaID+"/dns_records/"+s.DNS, nil, nil); err != nil && statusGalat(err) != 404 {
			return fmt.Errorf("rekaman DNS-nya belum bisa dihapus: %w", err)
		}
	}
	err := p.simpan.Ubah(func(d *Data) error {
		d.SSL = slices.DeleteFunc(d.SSL, func(x SertifikatLokal) bool { return x.Host == host })
		return nil
	})
	p.muatSertifikat()
	return err
}

// jagaDomain berjalan tiap menit: memperpanjang sertifikat, mengikuti IP STB yang berubah, mengulang aturan tunnel yang tertunda,
// dan melupakan alamat sementara yang sudah tertutup.
func (p *Panel) jagaDomain(ctx context.Context, kini time.Time) {
	d := p.simpan.Lihat()
	if d.Cloudflare == nil && d.Cepat == nil || kini.Year() < 2026 {
		return
	}
	selesai, err := p.gilirDomain(ctx, 0)
	if err != nil {
		return
	}
	defer selesai()
	d = p.simpan.Lihat()
	if d.Cepat != nil {
		if k := p.tunnel.Keadaan(ctx, true).Keadaan; k == "berhenti" || k == "gagal" {
			_ = p.hentikanCepat(ctx)
		}
	}
	if d.Cloudflare == nil {
		return
	}
	if d.Cloudflare.Tertunda && len(d.Cloudflare.Alamat) > 0 && kini.Minute()%5 == 0 {
		_ = p.terapkanTunnel(ctx)
	}
	ip := ""
	if len(d.SSL) > 0 && kini.Minute()%5 == 0 {
		ip = p.sistem.IPRumah()
	}
	for _, s := range d.SSL {
		if ip != "" && ip != s.IP && s.DNS != "" {
			c := cloudflare{d.Cloudflare.Token}
			_, err := c.minta(ctx, "PATCH", "/zones/"+s.ZonaID+"/dns_records/"+s.DNS, map[string]string{"content": ip}, nil)
			if err == nil {
				err = p.ubahSSL(s.Host, func(s *SertifikatLokal) { s.IP = ip })
			}
			p.catat(Catatan{Pelaku: "jadwal", Lewat: "otomatis", Aksi: "Sesuaikan IP rumah", Isian: s.Host + " ke " + ip}, err)
		}
		if s.sisa() > 1.0/3 || kini.Before(s.CobaLagi) {
			continue
		}
		x, batal := context.WithTimeout(ctx, 6*time.Minute)
		err := p.mintaSertifikat(x, s, func(string) {})
		batal()
		if err != nil {
			_ = p.ubahSSL(s.Host, func(s *SertifikatLokal) { s.Galat, s.CobaLagi = potong(err.Error(), 400), kini.Add(6*time.Hour) })
		}
		p.catat(Catatan{Pelaku: "jadwal", Lewat: "otomatis", Aksi: "Perpanjang sertifikat", Isian: s.Host}, err)
	}
}

// ---- operasi ----

func (p *Panel) opsSSL() []*Operasi {
	host := Param{Nama: "host", Jenis: "string", Alamat: true, Ket: "Nama untuk membuka panel dari jaringan rumah, misalnya stb.contoh.com. Domainnya harus ada di akun Cloudflare yang tersambung", Wajib: true, Pola: polaHost, PolaKet: "contoh yang benar stb.contoh.com", Maks: 253}
	return []*Operasi{
		{ID: "ssl_daftar", Judul: "Daftar sertifikat", Metode: "GET", Jalur: "/ssl", Izin: IzinBaca,
			Ket: "Sertifikat HTTPS yang dipakai: milik alamat publik (dari Cloudflare, otomatis) dan milik panel di jaringan rumah (dari Let's Encrypt, diperpanjang otomatis).",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				d := p.simpan.Lihat()
				rumah := []map[string]any{}
				for _, s := range d.SSL {
					rumah = append(rumah, map[string]any{"host": s.Host, "alamat": p.alamatRumah(s.Host), "ip": s.IP, "domain": s.Domain, "habis": s.Habis, "penerbit": s.Penerbit, "galat": s.Galat, "berlaku": p.sertifikatUntuk(s.Host) != nil})
				}
				publik := []map[string]any{}
				if d.Cloudflare != nil {
					type hasil struct {
						s   *SertifikatHost
						err error
					}
					l := make([]chan hasil, len(d.Cloudflare.Alamat))
					for i, x := range d.Cloudflare.Alamat {
						l[i] = make(chan hasil, 1)
						go func() {
							c, batal := context.WithTimeout(ctx, 8*time.Second)
							defer batal()
							s, err := p.tunnel.Cek(c, x.Host)
							l[i] <- hasil{s, err}
						}()
					}
					for i, x := range d.Cloudflare.Alamat {
						h, m := <-l[i], map[string]any{"host": x.Host, "alamat": "https://" + x.Host, "domain": x.Domain, "berlaku": false}
						if h.s != nil && !h.s.Habis.IsZero() {
							m["habis"], m["penerbit"], m["berlaku"] = h.s.Habis, h.s.Penerbit, true
						}
						if h.err != nil {
							m["galat"] = h.err.Error()
						}
						publik = append(publik, m)
					}
				}
				return map[string]any{"tersambung": d.Cloudflare != nil, "publik": publik, "rumah": rumah, "port_https": p.portAman}, nil
			}},
		{ID: "ssl_buat", Judul: "Buat sertifikat panel", Metode: "POST", Jalur: "/ssl", Izin: IzinPenuh,
			Param: []Param{host, {Nama: "timpa", Jenis: "boolean", Ket: "true: ganti rekaman DNS lama kalau namanya sudah dipakai", Bawaan: false}},
			Ket:   "Membuat nama untuk membuka panel dari jaringan rumah tanpa peringatan browser: rekaman DNS ke IP rumah STB dan sertifikat Let's Encrypt yang diperpanjang otomatis. Dengan ini syarat layanan Let's Encrypt disetujui. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				if p.portAman == 0 {
					return nil, galat(409, "HTTPS di panel ini dimatikan")
				}
				h := a.S("host")
				if _, _, err := p.cekHostRumah(ctx, h, a.B("timpa")); err != nil {
					return nil, err
				}
				return p.tugas.Mulai("Membuat sertifikat "+h, 10*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) {
					selesai, err := p.gilirDomain(ctx, tungguTugasDomain)
					if err != nil {
						return nil, err
					}
					defer selesai()
					return p.buatSSL(ctx, h, a.B("timpa"), lapor)
				})
			}},
		{ID: "ssl_perbarui", Judul: "Perpanjang sertifikat", Metode: "POST", Jalur: "/ssl/{host}/perbarui", Izin: IzinKelola, Param: []Param{host},
			Ket: "Memperpanjang sertifikat sekarang juga. Biasanya tidak perlu, karena diperpanjang sendiri sebulan sebelum habis. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				h := a.S("host")
				l := p.simpan.Lihat().SSL
				i := slices.IndexFunc(l, func(s SertifikatLokal) bool { return s.Host == h })
				if i < 0 {
					return nil, galat(404, "%s tidak punya sertifikat di panel ini", h)
				}
				// Let's Encrypt hanya memberi lima sertifikat per minggu untuk nama yang sama.
				if l[i].Galat == "" && time.Since(l[i].Mulai) < 24*time.Hour+time.Hour {
					return nil, galat(409, "sertifikat %s baru saja dibuat dan masih berlaku sampai %s", h, l[i].Habis.Format("2 Jan 2006"))
				}
				return p.tugas.Mulai("Memperpanjang sertifikat "+h, 10*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) {
					selesai, err := p.gilirDomain(ctx, tungguTugasDomain)
					if err != nil {
						return nil, err
					}
					defer selesai()
					if err := p.mintaSertifikat(ctx, l[i], lapor); err != nil {
						_ = p.ubahSSL(h, func(s *SertifikatLokal) { s.Galat, s.CobaLagi = potong(err.Error(), 400), time.Now().Add(6*time.Hour) })
						return nil, err
					}
					return beres("Sertifikat %s sudah diperpanjang", h), nil
				})
			}},
		{ID: "ssl_hapus", Judul: "Hapus sertifikat", Metode: "DELETE", Jalur: "/ssl/{host}", Izin: IzinPenuh, Param: []Param{host},
			Ket: "Menghapus sertifikat panel dan rekaman DNS ke IP rumah. Panel tetap bisa dibuka lewat IP-nya.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				selesai, err := p.gilirDomain(ctx, tungguTombolDomain)
				if err != nil {
					return nil, err
				}
				defer selesai()
				return beres("Sertifikat %s dihapus", a.S("host")), p.hapusSSL(ctx, a.S("host"))
			}},
	}
}
