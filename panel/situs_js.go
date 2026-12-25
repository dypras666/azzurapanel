package main

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"syscall/js"
	_ "time/tzdata" // browser tidak punya daftar zona waktu yang bisa dibaca Go
)

// Demo di situs (GitHub Pages) adalah panel ini sendiri dalam mode demo, dibangun menjadi WebAssembly dan berjalan
// di browser pengunjung. Tidak ada server: halaman web memanggil azzuraJawab lewat situs/demo/pekerja.js, dan semua
// berkas ada di memori (situs/demo/berkas.js), jadi muat ulang halaman mengembalikan isi demo seperti semula.

const sandiSitus = "azzura-demo"

// jawabanSitus menampung satu jawaban HTTP di memori.
type jawabanSitus struct {
	kepala http.Header
	status int
	isi    bytes.Buffer
}

func (j *jawabanSitus) Header() http.Header { return j.kepala }
func (j *jawabanSitus) WriteHeader(s int) {
	if j.status == 0 {
		j.status = s
	}
}
func (j *jawabanSitus) Write(b []byte) (int, error) { j.WriteHeader(200); return j.isi.Write(b) }

func main() {
	log.SetFlags(0)
	p, kue, err := panelSitus("/azzura")
	if err != nil {
		js.Global().Call("azzuraGagal", err.Error())
		return
	}
	// azzuraJawab(metode, alamat, kepala, isi, selesai): selesai menerima (status, kepala, isi).
	js.Global().Set("azzuraJawab", js.FuncOf(func(_ js.Value, a []js.Value) any {
		isi := make([]byte, a[3].Length())
		js.CopyBytesToGo(isi, a[3])
		r, err := http.NewRequest(a[0].String(), "http://localhost"+a[1].String(), bytes.NewReader(isi))
		if err != nil {
			a[4].Invoke(400, js.ValueOf(map[string]any{}), js.Global().Get("Uint8Array").New(0))
			return nil
		}
		kunci := js.Global().Get("Object").Call("keys", a[2])
		for i := range kunci.Length() {
			k := kunci.Index(i).String()
			r.Header.Set(k, a[2].Get(k).String())
		}
		r.RemoteAddr = "192.0.2.10:50000"
		selesai := a[4]
		go func() {
			if kue != nil {
				r.AddCookie(kue)
			}
			j := &jawabanSitus{kepala: http.Header{}}
			p.ServeHTTP(j, r)
			j.WriteHeader(200)
			// Browser tidak perlu tahu soal cookie: sesinya dipegang di sini.
			for _, c := range (&http.Response{Header: j.kepala}).Cookies() {
				if kue = c; c.MaxAge < 0 {
					kue = nil
				}
			}
			kepala := map[string]any{}
			for k := range j.kepala {
				if k != "Set-Cookie" {
					kepala[k] = j.kepala.Get(k)
				}
			}
			hasil := js.Global().Get("Uint8Array").New(j.isi.Len())
			js.CopyBytesToJS(hasil, j.isi.Bytes())
			selesai.Invoke(j.status, js.ValueOf(kepala), hasil)
		}()
		return nil
	}))
	js.Global().Set("azzuraTerminal", js.FuncOf(terminalSitus))
	go p.Latar(context.Background())
	js.Global().Call("azzuraSiap", versiContoh())
	select {}
}

// terminalSitus menghubungkan halaman Terminal ke shell contoh, karena di sini tidak ada WebSocket.
// azzuraTerminal(kolom, baris, terima) mengembalikan {tulis, ukuran, tutup}. terima mendapat isi layar, lalu null saat selesai.
func terminalSitus(_ js.Value, a []js.Value) any {
	sh, _ := bukaShellDemo(contextLatar, a[0].Int(), a[1].Int())
	terima := a[2]
	go func() {
		b := make([]byte, 4096)
		for {
			n, err := sh.Read(b)
			if err != nil {
				terima.Invoke(js.Null())
				return
			}
			isi := js.Global().Get("Uint8Array").New(n)
			js.CopyBytesToJS(isi, b[:n])
			terima.Invoke(isi)
		}
	}()
	// Tulisannya berurutan lewat satu saluran: shell contoh baru menerima yang berikutnya setelah jawabannya terbaca.
	antre := make(chan []byte, 256)
	go func() {
		for b := range antre {
			_, _ = sh.Write(b)
		}
	}()
	tutup := false
	return js.ValueOf(map[string]any{
		"tulis": js.FuncOf(func(_ js.Value, a []js.Value) any {
			b := make([]byte, a[0].Length())
			js.CopyBytesToGo(b, a[0])
			if !tutup {
				select {
				case antre <- b:
				default: // penuh, ketikannya dibuang
				}
			}
			return nil
		}),
		"ukuran": js.FuncOf(func(_ js.Value, a []js.Value) any {
			kolom, baris := a[0].Int(), a[1].Int()
			go func() { _ = sh.Ukuran(kolom, baris) }()
			return nil
		}),
		"tutup": js.FuncOf(func(js.Value, []js.Value) any {
			if !tutup {
				tutup = true
				close(antre)
				_ = sh.Close()
			}
			return nil
		}),
	})
}

// panelSitus menyiapkan panel demo yang sudah punya sandi dan sesi, jadi pengunjung langsung melihat isinya.
func panelSitus(folder string) (*Panel, *http.Cookie, error) {
	cepatDemo = true // tanpa jeda buatan selama menyiapkan isi
	x, err := alatDemo(folder)
	if err != nil {
		return nil, nil, err
	}
	p, err := buatPanel(folder, x)
	if err != nil {
		return nil, nil, err
	}
	p.demo, p.host, p.port, p.portAman = true, "azzura", 8088, 8443
	if err := p.isiDemo(); err != nil {
		return nil, nil, err
	}
	// Plugin yang punya halaman sendiri sudah terpasang, supaya langsung bisa dicoba.
	for _, id := range []string{"azzrfilemanager", "azzrdbmanager", "statistik", "azzwifimanager"} {
		m, err := p.cariKatalog(contextLatar, id)
		if err != nil {
			return nil, nil, err
		}
		if _, err := p.pasangPlugin(contextLatar, m, "", "", nil, func(string) {}); err != nil {
			return nil, nil, err
		}
	}
	cepatDemo = false
	putaranSandi = 1000 // sandi contoh yang tertulis di halaman, tidak ada yang perlu dilindungi
	h := buatHash(sandiSitus)
	if err := p.simpan.Ubah(func(d *Data) error { d.Sandi = h; return nil }); err != nil {
		return nil, nil, err
	}
	j := &jawabanSitus{kepala: http.Header{}}
	r, err := http.NewRequest(http.MethodGet, "http://localhost/", nil)
	if err != nil {
		return nil, nil, err
	}
	if err := p.mulaiSesi(j, r); err != nil {
		return nil, nil, err
	}
	return p, (&http.Response{Header: j.kepala}).Cookies()[0], nil
}
