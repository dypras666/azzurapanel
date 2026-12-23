package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"io"
	"regexp"
	"sort"
	"strings"
)

// bukaSQL menerima .sql polos atau .sql.gz, dikenali dari isinya, bukan dari namanya.
func bukaSQL(r io.Reader) (io.Reader, error) {
	b := bufio.NewReaderSize(r, 64<<10)
	awal, err := b.Peek(512)
	if len(awal) == 0 {
		if err != nil && err != io.EOF {
			return nil, err
		}
		return nil, galat(400, "berkasnya kosong")
	}
	switch {
	case bytes.HasPrefix(awal, []byte{0x1f, 0x8b}):
		z, err := gzip.NewReader(b)
		if err != nil {
			return nil, galat(400, "berkas .gz tidak terbaca: %v", err)
		}
		return z, nil
	case bytes.HasPrefix(awal, []byte("PK\x03\x04")):
		return nil, galat(400, "berkas .zip belum didukung, ekstrak dulu lalu unggah .sql-nya")
	case bytes.HasPrefix(awal, []byte{0xff, 0xfe}) || bytes.HasPrefix(awal, []byte{0xfe, 0xff}):
		return nil, galat(400, "berkas memakai pengodean UTF-16. Ekspor ulang dengan UTF-8")
	case bytes.IndexByte(awal, 0) >= 0:
		return nil, galat(400, "ini bukan berkas SQL")
	}
	return b, nil
}

// Ekspor dari HeidiSQL, phpMyAdmin, dan mysqldump sering menyertakan baris seperti ini di bagian atas.
var polaPilihDB = regexp.MustCompile("(?i)^\\s*(?:CREATE\\s+(?:DATABASE|SCHEMA)|DROP\\s+(?:DATABASE|SCHEMA)|USE)\\s+(?:/\\*![0-9]*\\s*IF\\s+(?:NOT\\s+)?EXISTS\\s*\\*/\\s*|IF\\s+(?:NOT\\s+)?EXISTS\\s+)?(?:`([^`]+)`|([A-Za-z0-9_$-]+))[^\\n]*$")

// saringSQL membuang baris yang memilih atau membuat database, supaya isi berkas masuk ke database yang
// dipilih di panel dan tidak diam-diam menimpa database lain. Nama yang dibuang dicatat di nama.
type saringSQL struct {
	r     *bufio.Reader
	awal  bool // sedang di awal baris
	buang bool
	sisa  []byte
	err   error
	nama  map[string]bool
}

func buatSaring(r io.Reader) *saringSQL {
	return &saringSQL{r: bufio.NewReaderSize(r, 256<<10), awal: true, nama: map[string]bool{}}
}

func (s *saringSQL) Read(p []byte) (int, error) {
	for len(s.sisa) == 0 {
		if s.err != nil {
			return 0, s.err
		}
		if s.awal {
			b, _ := s.r.Peek(400)
			if i := bytes.IndexByte(b, '\n'); i >= 0 {
				b = b[:i]
			}
			m := polaPilihDB.FindSubmatch(bytes.TrimRight(b, "\r"))
			if s.buang = m != nil; s.buang {
				s.nama[string(m[1])+string(m[2])] = true
			}
		}
		// Baris yang lebih panjang dari penampung dibaca bertahap: err-nya ErrBufferFull dan awal tetap false.
		b, err := s.r.ReadSlice('\n')
		s.awal = err == nil
		if err != nil && err != bufio.ErrBufferFull {
			s.err = err
		}
		if !s.buang {
			s.sisa = b
		}
	}
	n := copy(p, s.sisa)
	s.sisa = s.sisa[n:]
	return n, nil
}

// cekSatu menolak berkas yang berisi lebih dari satu database.
func (s *saringSQL) cekSatu() error {
	if len(s.nama) < 2 {
		return nil
	}
	l := []string{}
	for n := range s.nama {
		l = append(l, n)
	}
	sort.Strings(l)
	return galat(409, "berkas ini berisi beberapa database (%s). Ekspor satu per satu supaya tidak saling menimpa", potong(strings.Join(l, ", "), 200))
}
