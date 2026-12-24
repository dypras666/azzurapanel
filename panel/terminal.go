package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Terminal adalah shell root STB di halaman panel. Panel sendiri berjalan di kotak pasir dan tidak bisa memberi hak itu,
// jadi shell-nya dijalankan systemd: azzuraterminal.socket menunggu tanpa proses apa pun, dan tiap sambungan ke soketnya
// melahirkan satu azzuraterminal@.service. Program itu membuka terminal semu (pty), menyerahkan pegangannya ke panel,
// lalu berubah menjadi shell. Panel hanya meneruskan isi pegangan itu ke browser lewat WebSocket.
//
// Hanya sesi web yang bisa membukanya: token API, MCP, dan plugin tidak. Sandi panel juga harus baru saja diketik,
// supaya browser yang ditinggal dalam keadaan masuk tidak langsung menjadi pintu ke root.

const (
	SoketTerminal     = "/run/azzurapanel/terminal.sock"
	unitTerminal      = "azzuraterminal.socket"
	tandaTerminal     = "AZZURA_TERMINAL" // variabel di shell yang dibuka dari panel
	maksTerminal      = 4                 // yang terbuka bersamaan
	umurSandiTerminal = 12 * time.Hour    // setelah itu sandi diminta lagi
)

// Shell adalah satu shell yang sedang terbuka.
type Shell interface {
	io.ReadWriteCloser
	Ukuran(kolom, baris int) error
}

type keadaanTerminal struct {
	mu   sync.Mutex
	buka map[*soketWeb]string // sambungan yang terbuka dan sesi pemiliknya
	uji  map[string]time.Time // sesi yang mengetik ulang sandinya, dan kapan
}

// terminalBoleh menjawab apakah sandi panel diketik di sesi ini belum terlalu lama, saat masuk atau di halaman Terminal.
func (p *Panel) terminalBoleh(sesi string) bool {
	p.terminal.mu.Lock()
	t := p.terminal.uji[sesi]
	p.terminal.mu.Unlock()
	for _, s := range p.simpan.Lihat().Sesi {
		if s.Hash == sesi {
			return time.Since(s.Dibuat) < umurSandiTerminal || time.Since(t) < umurSandiTerminal
		}
	}
	return false
}

// tutupTerminal memutus terminal milik sesi yang terpilih, misalnya sesi yang baru saja dikeluarkan.
func (p *Panel) tutupTerminal(pilih func(sesi string) bool) {
	p.terminal.mu.Lock()
	defer p.terminal.mu.Unlock()
	for s, sesi := range p.terminal.buka {
		if pilih(sesi) {
			go s.tutup() // yang jaringannya macet tidak boleh menahan yang lain
		}
	}
}

func (p *Panel) lihatTerminal(w http.ResponseWriter, r *http.Request) error {
	o, err := p.harusWeb(r)
	if err != nil {
		return err
	}
	if err := p.butuhModul("terminal"); err != nil {
		return err
	}
	tulisJSON(w, 200, map[string]any{"boleh": p.terminalBoleh(o.sesi), "dua_langkah": p.simpan.Lihat().DuaLangkah != nil})
	return nil
}

func (p *Panel) izinkanTerminal(w http.ResponseWriter, r *http.Request) error {
	o, err := p.harusWeb(r)
	if err != nil {
		return err
	}
	isi, err := bacaIsian(w, r)
	if err != nil {
		return err
	}
	if err := p.butuhModul("terminal"); err != nil {
		return err
	}
	kode := teksIsian(isi, "kode")
	if len(kode) > 40 {
		return galat(400, "kode verifikasinya terlalu panjang")
	}
	if p.simpan.Lihat().DuaLangkah != nil && kode == "" {
		return galat(400, "isi kode verifikasinya juga")
	}
	if err := p.sandiSekarang(r, teksIsian(isi, "sandi"), func() bool {
		_, err := p.pakaiKode(kode)
		return err == nil
	}); err != nil {
		if statusGalat(err) == 403 {
			p.catat(Catatan{Pelaku: o.Nama, Lewat: "web", IP: o.IP, Aksi: "Buka terminal"}, err)
		}
		return err
	}
	p.terminal.mu.Lock()
	if p.terminal.uji == nil {
		p.terminal.uji = map[string]time.Time{}
	}
	for k, t := range p.terminal.uji {
		if time.Since(t) > umurSandiTerminal {
			delete(p.terminal.uji, k)
		}
	}
	p.terminal.uji[o.sesi] = time.Now()
	p.terminal.mu.Unlock()
	tulisJSON(w, 200, beres("Terminal bisa dibuka"))
	return nil
}

type pesanTerminal struct {
	Kolom int    `json:"kolom,omitempty"`
	Baris int    `json:"baris,omitempty"`
	Galat string `json:"galat,omitempty"`
	Akhir bool   `json:"akhir,omitempty"` // shell-nya selesai, misalnya karena exit
}

func ukuranSah(kolom, baris int) bool {
	return kolom >= 2 && kolom <= 500 && baris >= 2 && baris <= 300
}

// sambungTerminal membuka satu shell. Isi terminal dikirim sebagai data, sedangkan ukuran layar dan kabar sebagai teks JSON.
func (p *Panel) sambungTerminal(w http.ResponseWriter, r *http.Request) error {
	// Permintaan WebSocket tidak membawa tajuk X-Azzura, jadi yang membuktikan asalnya adalah Origin, dan itu wajib ada.
	if r.Header.Get("Origin") == "" {
		return galat(403, "permintaan ditolak: tidak berasal dari halaman panel")
	}
	o, err := p.harusWeb(r)
	if err != nil {
		return err
	}
	if err := p.butuhModul("terminal"); err != nil {
		return err
	}
	if !p.terminalBoleh(o.sesi) {
		return galat(403, "ketik sandi panel dulu untuk membuka terminal")
	}
	kolom, _ := strconv.Atoi(r.URL.Query().Get("kolom"))
	baris, _ := strconv.Atoi(r.URL.Query().Get("baris"))
	if !ukuranSah(kolom, baris) {
		kolom, baris = 80, 24
	}
	s, err := naikkanSoket(w, r)
	if err != nil {
		return err
	}
	defer s.c.Close()
	kabar := func(m pesanTerminal) error {
		b, _ := json.Marshal(m)
		return s.kirim(bingkaiTeks, b)
	}
	// Mulai di sini jawabannya sudah bukan HTTP, jadi galat dikirim sebagai kabar.
	sh, err := p.bukaTerminal(s, o, kolom, baris)
	defer func() {
		p.terminal.mu.Lock()
		delete(p.terminal.buka, s)
		p.terminal.mu.Unlock()
	}()
	p.catat(Catatan{Pelaku: o.Nama, Lewat: "web", IP: o.IP, Aksi: "Buka terminal"}, err)
	if err != nil {
		_ = kabar(pesanTerminal{Galat: err.Error()})
		s.tutup()
		return nil
	}
	defer sh.Close() // menutup pegangannya membuat shell menerima SIGHUP, sama seperti jendela terminal yang ditutup

	go func() {
		b := make([]byte, 16<<10)
		for {
			n, err := sh.Read(b)
			if n > 0 && s.kirim(bingkaiData, b[:n]) != nil {
				s.c.Close()
				return
			}
			if err != nil {
				_ = kabar(pesanTerminal{Akhir: true})
				s.tutup()
				return
			}
		}
	}()
	for {
		jenis, isi, err := s.baca()
		if err != nil {
			return nil
		}
		if jenis == bingkaiData {
			if _, err := sh.Write(isi); err != nil && !errors.Is(err, errShellSibuk) {
				return nil
			}
			continue
		}
		var m pesanTerminal
		if json.Unmarshal(isi, &m) == nil && ukuranSah(m.Kolom, m.Baris) {
			_ = sh.Ukuran(m.Kolom, m.Baris)
		} else if kabar(pesanTerminal{}) != nil { // halaman menyapa berkala, supaya sambungan yang diam tidak diputus di jalan
			return nil
		}
	}
}

// errShellSibuk: program di terminal tidak membaca ketikan, jadi ketikannya dibuang dan sambungannya tetap hidup.
var errShellSibuk = errors.New("program di terminal tidak membaca ketikan")

func (p *Panel) bukaTerminal(s *soketWeb, o *Pelaku, kolom, baris int) (Shell, error) {
	p.terminal.mu.Lock()
	if len(p.terminal.buka) >= maksTerminal {
		p.terminal.mu.Unlock()
		return nil, galat(429, "sudah ada %d terminal yang terbuka. Tutup salah satunya dulu", maksTerminal)
	}
	if p.terminal.buka == nil {
		p.terminal.buka = map[*soketWeb]string{}
	}
	p.terminal.buka[s] = o.sesi
	p.terminal.mu.Unlock()
	// Dicek lagi setelah tercatat: sesi yang dikeluarkan tepat di sela-selanya tidak boleh lolos.
	if !p.terminalBoleh(o.sesi) || !p.modulAktif("terminal") {
		return nil, galat(403, "ketik sandi panel dulu untuk membuka terminal")
	}
	ctx, batal := context.WithTimeout(context.Background(), 10*time.Second)
	defer batal()
	return p.shell(ctx, kolom, baris)
}
