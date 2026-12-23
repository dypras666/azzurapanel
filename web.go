package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed web
var isiWeb embed.FS

type berkasWeb struct {
	jenis, etag string
	isi, padat  []byte // padat: versi gzip, disiapkan sekali saat panel mulai
}

var jenisWeb = map[string]string{".html": "text/html; charset=utf-8", ".css": "text/css; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".svg": "image/svg+xml", ".png": "image/png", ".webmanifest": "application/manifest+json"}

func muatWeb() (map[string]*berkasWeb, error) {
	out := map[string]*berkasWeb{}
	err := fs.WalkDir(isiWeb, "web", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := isiWeb.ReadFile(p)
		if err != nil {
			return err
		}
		h := sha256.Sum256(b)
		f := &berkasWeb{jenis: jenisWeb[path.Ext(p)], etag: `"` + hex.EncodeToString(h[:8]) + `"`, isi: b}
		if path.Ext(p) != ".png" {
			var z bytes.Buffer
			g, _ := gzip.NewWriterLevel(&z, gzip.BestCompression)
			_, _ = g.Write(b)
			_ = g.Close()
			f.padat = z.Bytes()
		}
		out[strings.TrimPrefix(p, "web")] = f
		return nil
	})
	return out, err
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
	}
	if r.Method == http.MethodGet {
		_, _ = w.Write(b)
	}
}
