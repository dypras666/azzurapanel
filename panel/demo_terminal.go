package main

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"unicode/utf8"
)

// shellDemo meniru shell untuk mode demo dan uji. Tidak ada perintah sungguhan yang dijalankan.
type shellDemo struct {
	r            *io.PipeReader
	w            *io.PipeWriter
	mu           sync.Mutex
	baris        []byte
	kolom, layar int
}

const undanganDemo = "\x1b[1;32mroot@stb-demo\x1b[0m:\x1b[1;34m~\x1b[0m# "

func bukaShellDemo(_ context.Context, kolom, baris int) (Shell, error) {
	r, w := io.Pipe()
	s := &shellDemo{r: r, w: w, kolom: kolom, layar: baris}
	go s.tulis("Terminal contoh. Ketik \x1b[1mbantuan\x1b[0m untuk daftar perintahnya.\r\n" + undanganDemo)
	return s, nil
}

func (s *shellDemo) tulis(t string)             { _, _ = io.WriteString(s.w, t) }
func (s *shellDemo) Read(b []byte) (int, error) { return s.r.Read(b) }
func (s *shellDemo) Close() error               { return s.r.Close() }

func (s *shellDemo) Ukuran(kolom, baris int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.kolom, s.layar = kolom, baris
	return nil
}

func (s *shellDemo) Write(b []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range b {
		switch {
		case c == '\r':
			l := strings.TrimSpace(string(s.baris))
			s.baris = nil
			if l == "exit" {
				s.tulis("\r\nlogout\r\n")
				return len(b), s.w.Close()
			}
			s.tulis("\r\n" + s.jawab(l) + undanganDemo)
		case c == 3:
			s.baris = nil
			s.tulis("^C\r\n" + undanganDemo)
		case c == 127:
			if len(s.baris) > 0 {
				_, n := utf8.DecodeLastRune(s.baris)
				s.baris = s.baris[:len(s.baris)-n]
				s.tulis("\b \b")
			}
		case c >= 32:
			s.baris = append(s.baris, c)
			_, _ = s.w.Write([]byte{c})
		}
	}
	return len(b), nil
}

func (s *shellDemo) jawab(l string) string {
	switch l {
	case "":
		return ""
	case "bantuan":
		return "uname, ls, ukuran, warna, clear, exit\r\n"
	case "uname":
		return "Linux\r\n"
	case "ls":
		return "\x1b[1;34maplikasi\x1b[0m  catatan.txt  \x1b[1;32mcadangkan.sh\x1b[0m\r\n"
	case "ukuran":
		return fmt.Sprintf("%d kolom, %d baris\r\n", s.kolom, s.layar)
	case "clear":
		return "\x1b[H\x1b[2J\x1b[3J"
	case "warna":
		var t strings.Builder
		for i := 0; i < 16; i++ {
			fmt.Fprintf(&t, "\x1b[48;5;%dm  \x1b[0m", i)
		}
		return t.String() + "\r\n"
	}
	return potong(l, 60) + ": perintah tidak ada di mode demo\r\n"
}
