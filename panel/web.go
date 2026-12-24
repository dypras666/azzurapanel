package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync"
)

type berkasWeb struct {
	jenis, etag string
	isi, padat  []byte // padat: versi gzip, disiapkan sekali saat panel mulai
	// Kamus bahasa baru dibaca dan dipadatkan saat pertama kali diminta, supaya panel yang hanya dipakai dalam
	// bahasa Indonesia tidak menyimpannya di RAM. Yang disimpan sesudah itu hanya versi gzip-nya.
	nanti  string // jalur berkasnya di isiWeb
	sekali sync.Once
}

var jenisWeb = map[string]string{".html": "text/html; charset=utf-8", ".css": "text/css; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".svg": "image/svg+xml", ".png": "image/png", ".webmanifest": "application/manifest+json", ".json": "application/json; charset=utf-8"}

func muatWeb() (map[string]*berkasWeb, error) {
	out := map[string]*berkasWeb{}
	err := fs.WalkDir(isiWeb, "web", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		nama := strings.TrimPrefix(p, "web")
		if strings.HasPrefix(p, "web/bahasa/") {
			out[nama] = &berkasWeb{jenis: jenisWeb[path.Ext(p)], nanti: p}
			return nil
		}
		b, err := isiWeb.ReadFile(p)
		if err != nil {
			return err
		}
		f := &berkasWeb{jenis: jenisWeb[path.Ext(p)], etag: etagWeb(b), isi: b}
		if path.Ext(p) != ".png" {
			f.padat = padatkan(b)
		}
		out[nama] = f
		return nil
	})
	return out, err
}

func etagWeb(b []byte) string {
	h := sha256.Sum256(b)
	return `"` + hex.EncodeToString(h[:8]) + `"`
}

func padatkan(b []byte) []byte {
	var z bytes.Buffer
	g, _ := gzip.NewWriterLevel(&z, gzip.BestCompression)
	_, _ = g.Write(b)
	_ = g.Close()
	return z.Bytes()
}

func (p *Panel) layaniWeb(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		tulisGalat(w, galat(405, "alamat ini hanya bisa dibuka, bukan dikirimi data"))
		return
	}
	jalur := r.URL.Path
	if jalur == "/" {
		jalur = "/index.html"
	}
	f := p.web[jalur]
	if f == nil {
		tulisGalat(w, galat(404, "halaman tidak ada"))
		return
	}
	if f.nanti != "" {
		f.sekali.Do(func() {
			b, _ := isiWeb.ReadFile(f.nanti)
			f.etag, f.padat = etagWeb(b), padatkan(b)
		})
	}
	h := w.Header()
	h.Set("Content-Type", f.jenis)
	h.Set("Cache-Control", "no-cache") // selalu ditanyakan ulang, jadi pembaruan panel langsung tampil
	h.Set("Vary", "Accept-Encoding")
	h.Set("ETag", f.etag)
	if strings.Contains(r.Header.Get("If-None-Match"), f.etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	b := f.isi
	if f.padat != nil && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		h.Set("Content-Encoding", "gzip")
		b = f.padat
	} else if f.nanti != "" {
		b, _ = isiWeb.ReadFile(f.nanti) // browser tanpa gzip sudah hampir tidak ada, jadi salinan utuhnya tidak disimpan
	}
	if r.Method == http.MethodGet {
		_, _ = w.Write(b)
	}
}
