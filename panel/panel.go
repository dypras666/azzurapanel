package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// alat adalah bagian yang menyentuh server. Di mode demo dan saat uji diganti dengan tiruannya.
type alat struct {
	sistem               Sistem
	wadah                Wadah
	maria                PengurusMaria
	mesin                Mesin
	tunnel               MesinTunnel
	mesinPlugin          MesinPlugin
	folderApp, folderBun string
	folderNext           string // azzuranext dan Node
	folderGo             string // alat bangun Go dan simpanannya
	folderPHP            string // satu folder untuk tiap seri PHP
	folderPlugin         string // data tiap plugin
	folderLokasi         string // tempat disk USB dan NAS dipasang
	simpananLuar         MesinLokasi
	folderSkrip          string // skrip plugin jenis alat
	shell                func(ctx context.Context, kolom, baris int) (Shell, error)
	folderSistem         string // akar seluruh isi STB untuk pengelola berkas. Kosong: tidak dibuka (mode demo)
}

// Panel menyatukan web, API, dan MCP di atas satu daftar operasi yang sama.
type Panel struct {
	alat
	folder   string
	host     string
	demo     bool
	port     int // port HTTP, untuk contoh alamat API dan MCP
	portAman int // port HTTPS, 0 kalau dimatikan
	simpan   *Simpanan
	riwayat  *Riwayat
	batas    *Pembatas
	tugas    *antreTugas
	grafik   *Grafik
	web      map[string]*berkasWeb
	ops      []*Operasi
	perID    map[string]*Operasi

	rilis        simpananRilis
	simpananZona simpananZona
	gudang       gudangSertifikat
	sibuk        map[string]bool // aplikasi dan plugin yang sedang dikerjakan
	plugin       keadaanPlugin
	fw           keadaanFirewall
	wifi         keadaanWifi
	asisten      keadaanAsisten
	waf          keadaanWAF
	lalin        pencatatLalin
	pembaruan    keadaanPembaruan
	terminal     keadaanTerminal

	kunciCadangan sync.Mutex
	kunciKode     sync.Mutex
	kunciBun      sync.Mutex // satu pemasangan Bun atau mesin Next.js pada satu waktu
	kunciPort     sync.Mutex // dipegang sejak port dipilih sampai tercatat, supaya tidak ada dua pemilik
	kunciSibuk    sync.Mutex
	kunciSalin    sync.Mutex    // satu pemindahan data pada satu waktu
	kunciModul    sync.Mutex    // satu pemasangan bagian panel pada satu waktu
	giliran       chan struct{} // satu perubahan tunnel, alamat publik, atau sertifikat pada satu waktu
}

const maksIsian = 1 << 20

func buatPanel(folder string, x alat) (*Panel, error) {
	sim, err := bukaSimpanan(folder)
	if err != nil {
		return nil, err
	}
	p := &Panel{alat: x, folder: folder, simpan: sim, riwayat: bukaRiwayat(folder), batas: buatPembatas(), tugas: buatAntre(), grafik: &Grafik{}, sibuk: map[string]bool{}, giliran: make(chan struct{}, 1)}
	p.host, _ = os.Hostname()
	if p.web, err = muatWeb(); err != nil {
		return nil, err
	}
	p.lalin.muat(filepath.Join(folder, "rekap"))
	p.daftarkan()
	p.muatSertifikat()
	p.pulihkanPHP()
	// Sisa berkas yang terputus saat STB mati mendadak.
	for _, pola := range []string{filepath.Join(folder, ".baru-*"), filepath.Join(folder, "aplikasi", ".baru-*"), filepath.Join(folder, "aplikasi", "*.perintah"), filepath.Join(folder, "rekap", "*", ".baru-*"), filepath.Join(p.folderCadangan(), ".sedang-*"), filepath.Join(p.folderBun, ".unduh-*"), filepath.Join(p.folderNext, ".unduh-*"), filepath.Join(p.folderGo, ".unduh-*"), filepath.Join(p.folderPHP, ".unduh-*"), filepath.Join(p.folderPHP, "*.baru"), filepath.Join(p.folderPHP, "*.lama"), filepath.Join(folder, "ssl", ".baru-*"), filepath.Join(folder, "tunnel", ".baru-*"), filepath.Join(folder, "plugin", ".baru-*"), filepath.Join(folder, "plugin", "*.masukan")} {
		l, _ := filepath.Glob(pola)
		for _, f := range l {
			_ = os.RemoveAll(f)
		}
	}
	if sim.Lihat().Sandi == nil {
		if _, err := p.kodeAwal(); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// Latar menjalankan pencatat grafik, jadwal cadangan, dan penjaga domain sampai ctx berakhir.
func (p *Panel) Latar(ctx context.Context) {
	catat := func() {
		if r, err := p.sistem.Ringkasan(ctx); err == nil {
			p.grafik.Tambah(r)
		}
	}
	catat()
	cepat, lambat := time.NewTicker(jedaTitik), time.NewTicker(time.Minute)
	defer cepat.Stop()
	defer lambat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-cepat.C:
			catat()
		case t := <-lambat.C:
			if p.modulAktif("database") {
				go p.cadanganOtomatis(ctx, t)
			}
			if p.modulAktif("domain") {
				go p.jagaDomain(ctx, t)
			}
			go p.pemicuBerkala(ctx, t)
			go p.segarkanFirewall(ctx)
			p.aturDNSWifi()
			if w := p.simpan.Lihat().Wifi; wifiOtomatis && w != nil && (w.Darurat || p.daruratMenyala()) {
				go p.jagaWifi(ctx)
			}
			go p.cekPembaruan(ctx, t)
			go func() {
				if err := p.lalin.simpan(false); err != nil {
					log.Print("rekap lalu lintas tidak tersimpan: ", err)
				}
			}()
		}
	}
}

// ---- menjalankan operasi ----

func (o *Operasi) mengubah() bool { return o.Metode != http.MethodGet }

type kunciPemanggil struct{}

// dimintaLewatTunnel menjawab apakah operasi ini diminta lewat Cloudflare Tunnel, bukan langsung ke port panel.
func dimintaLewatTunnel(ctx context.Context) bool { return ctx.Value(tandaTunnel{}) != nil }

// pemanggil memberi siapa yang menjalankan operasi ini, atau nil kalau dijalankan panel sendiri.
func pemanggil(ctx context.Context) *Pelaku {
	o, _ := ctx.Value(kunciPemanggil{}).(*Pelaku)
	return o
}

func ringkasIsian(op *Operasi, a Arg) string {
	var l []string
	for _, q := range op.Param {
		v, ada := a[q.Nama]
		if !ada || q.Rahasia {
			continue
		}
		s := fmt.Sprint(v)
		if d, ok := v.([]string); ok {
			s = strings.Join(d, ", ")
		}
		if s != "" && s != fmt.Sprint(q.Bawaan) {
			l = append(l, q.Nama+": "+s)
		}
	}
	return potong(strings.Join(l, " · "), 300)
}

// Jalankan memeriksa izin dan isian, menjalankan operasi, lalu mencatat perubahan di riwayat.
func (p *Panel) Jalankan(ctx context.Context, o *Pelaku, op *Operasi, isian map[string]any) (any, error) {
	if o.Izin < op.Izin {
		return nil, galat(403, "token %q hanya punya izin %s, sedangkan ini butuh izin %s", o.Nama, o.Izin, op.Izin)
	}
	if err := o.bolehOp(op.ID); err != nil {
		return nil, err
	}
	if err := errorPertama(p.butuhModul(op.Modul), p.butuhHalaman(op.Halaman)); err != nil {
		return nil, err
	}
	a, err := op.periksa(isian)
	if err != nil {
		return nil, err
	}
	tunnel := ctx.Value(tandaTunnel{}) != nil
	if op.mengubah() {
		// Perubahan tetap diselesaikan walau browser ditutup di tengah jalan.
		ctx = context.Background()
		if tunnel {
			ctx = context.WithValue(ctx, tandaTunnel{}, true)
		}
	}
	ctx, batal := context.WithTimeout(context.WithValue(ctx, kunciPemanggil{}, o), 2*time.Minute)
	defer batal()
	hasil, err := op.Jalan(ctx, a)
	if err != nil {
		hasil = nil
	}
	if op.mengubah() && !op.Senyap {
		go p.segarkanFirewall(context.Background()) // port yang baru dipakai atau dilepas langsung ikut
		c := Catatan{Pelaku: o.Nama, Lewat: o.Lewat, IP: o.IP, Aksi: op.Judul, Isian: ringkasIsian(op, a)}
		if t, ok := hasil.(*Tugas); ok {
			go func() {
				akhir, e := p.tugas.Tunggu(context.Background(), t.ID, 7*time.Hour) // lebih lama dari tugas mana pun
				p.segarkanFirewall(context.Background())
				if e == nil && akhir.Galat != "" {
					e = errors.New(akhir.Galat)
				}
				p.catat(c, e)
			}()
		} else {
			p.catat(c, err)
		}
	}
	return hasil, err
}

func (p *Panel) catat(c Catatan, err error) {
	c.Hasil = "berhasil"
	if err != nil {
		c.Hasil, c.Alasan = "gagal", potong(err.Error(), 300)
	}
	p.riwayat.Tambah(c)
}

// ---- HTTP ----

func (p *Panel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	// Hanya beranda di layar STB sendiri yang boleh menaruh panel dan aplikasi lokal di dalam jendela (iframe).
	bingkai, sumberBingkai := "DENY", "frame-ancestors 'none'"
	if dariLayar(r) {
		bingkai, sumberBingkai = "SAMEORIGIN", "frame-src 'self' http://127.0.0.1:*; frame-ancestors 'self'"
	}
	h.Set("X-Frame-Options", bingkai)
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; manifest-src 'self'; base-uri 'none'; form-action 'none'; "+sumberBingkai)
	h.Set("Permissions-Policy", "camera=(), microphone=(self), geolocation=(), payment=(), usb=()")
	defer func() {
		if x := recover(); x != nil {
			if x == http.ErrAbortHandler {
				panic(x)
			}
			log.Printf("kesalahan di %s %s: %v\n%s", r.Method, r.URL.Path, x, debug.Stack())
			tulisGalat(w, errors.New("kesalahan di dalam panel"))
		}
	}()
	if p.belokSambutan(w, r) {
		return
	}
	if !p.hostSah(r.Host) {
		tulisGalat(w, galat(http.StatusMisdirectedRequest, "alamat %q belum diizinkan. Buka panel lewat IP STB, atau tambahkan nama ini di Pengaturan", potong(r.Host, 100)))
		return
	}
	if p.keHTTPS(w, r) {
		return
	}
	switch jalur := r.URL.Path; {
	case jalur == "/mcp":
		p.layaniMCP(w, r)
	case jalur == "/api/v1" || strings.HasPrefix(jalur, "/api/"):
		p.layaniAPI(w, r)
	case jalur == "/sambutan" || strings.HasPrefix(jalur, "/sambutan/"):
		p.layaniSambutan(w, r)
	case jalur == "/layar.json" || strings.HasPrefix(jalur, "/layar/"):
		p.layaniLayar(w, r)
	case jalur == "/sehat":
		h.Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "ok\n")
	default:
		p.layaniWeb(w, r)
	}
}

var akhiranLokal = []string{"", ".local", ".lan", ".home", ".home.arpa", ".internal"}

// hostSah menahan serangan DNS rebinding: halaman web asing tidak bisa menyamar memakai nama domainnya sendiri.
func (p *Panel) hostSah(host string) bool {
	h, d := namaHost(host), p.simpan.Lihat()
	if h == "localhost" || net.ParseIP(h) != nil {
		return true
	}
	for _, a := range akhiranLokal {
		if p.host != "" && h == strings.ToLower(p.host)+a {
			return true
		}
	}
	return slices.Contains(d.Setelan.HostTambahan, h) || d.hostPublik(h)
}

func sebagaiGalat(err error) *Galat {
	var g *Galat
	if errors.As(err, &g) {
		// Pesan lengkap dipakai, termasuk penjelasan yang ditambahkan pembungkusnya.
		return &Galat{g.Status, err.Error()}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &Galat{504, "terlalu lama, dihentikan"}
	}
	return &Galat{500, err.Error()}
}

func tulisJSON(w http.ResponseWriter, status int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		status, b = 500, []byte(`{"galat":"jawaban tidak bisa disusun"}`)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(append(b, '\n'))
}

func tulisGalat(w http.ResponseWriter, err error) {
	g := sebagaiGalat(err)
	if g.Status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", `Bearer realm="AzzuraPanel"`)
	}
	tulisJSON(w, g.Status, map[string]any{"galat": g.Pesan})
}

func jenisJSON(r *http.Request) bool {
	m, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && m == "application/json"
}

func bacaIsian(w http.ResponseWriter, r *http.Request) (map[string]any, error) {
	out := map[string]any{}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maksIsian))
	if err != nil {
		return nil, galat(413, "isian terlalu besar, paling banyak 1 MB")
	}
	if len(strings.TrimSpace(string(b))) == 0 {
		return out, nil
	}
	if !jenisJSON(r) {
		return nil, galat(415, "kirim isian sebagai JSON dengan Content-Type: application/json")
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, galat(400, "JSON tidak terbaca: %v", err)
	}
	if out == nil {
		out = map[string]any{}
	}
	return out, nil
}

func ruasAlamat(r *http.Request) ([]string, error) {
	l := pecahJalur(strings.TrimPrefix(r.URL.EscapedPath(), "/api/v1"))
	for i, s := range l {
		t, err := url.PathUnescape(s)
		if err != nil {
			return nil, galat(400, "alamat tidak sah")
		}
		l[i] = t
	}
	return l, nil
}

func (p *Panel) layaniAPI(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.URL.Path, "/api/v1") {
		tulisGalat(w, galat(404, "alamat API dimulai dari /api/v1"))
		return
	}
	ruas, err := ruasAlamat(r)
	if err != nil {
		tulisGalat(w, err)
		return
	}
	jalur := strings.Join(ruas, "/")
	if f := p.khusus(r.Method, ruas); f != nil {
		if err := f(w, r); err != nil {
			tulisGalat(w, err)
		}
		return
	}
	o, err := p.siapa(r, "api")
	if err != nil {
		tulisGalat(w, err)
		return
	}
	var boleh []string
	for _, op := range p.ops {
		isi, cocok := op.cocok(ruas)
		if !cocok {
			continue
		}
		if op.Metode != r.Method {
			boleh = append(boleh, op.Metode)
			continue
		}
		p.layaniOperasi(w, r, o, op, isi)
		return
	}
	if len(boleh) > 0 {
		sort.Strings(boleh)
		w.Header().Set("Allow", strings.Join(boleh, ", "))
		tulisGalat(w, galat(405, "alamat ini hanya menerima %s", strings.Join(boleh, ", ")))
		return
	}
	tulisGalat(w, galat(404, "alamat /api/v1/%s tidak ada. Daftarnya di /api/v1/openapi.json", potong(jalur, 100)))
}

func (p *Panel) layaniOperasi(w http.ResponseWriter, r *http.Request, o *Pelaku, op *Operasi, isi map[string]any) {
	isian := map[string]any{}
	if op.mengubah() {
		b, err := bacaIsian(w, r)
		if err != nil {
			tulisGalat(w, err)
			return
		}
		isian = b
	}
	for k, v := range r.URL.Query() {
		if len(v) > 0 {
			isian[k] = v[0]
		}
	}
	for k, v := range isi { // yang ada di alamat selalu menang
		isian[k] = v
	}
	hasil, err := p.Jalankan(r.Context(), o, op, isian)
	if err != nil {
		tulisGalat(w, err)
		return
	}
	status := http.StatusOK
	if t, ok := hasil.(*Tugas); ok && op.mengubah() {
		status = http.StatusAccepted
		w.Header().Set("Location", "/api/v1/tugas/"+t.ID)
	}
	tulisJSON(w, status, hasil)
}

// khusus berisi alamat yang bukan operasi: masuk, sandi, verifikasi dua langkah, token, setelan, serta unduh dan unggah berkas.
// Token API tidak bisa membuat token lain atau mengganti sandi.
func (p *Panel) khusus(metode string, ruas []string) func(http.ResponseWriter, *http.Request) error {
	switch kunci := metode + " " + strings.Join(ruas, "/"); {
	case kunci == "GET saya":
		return p.saya
	case kunci == "POST siapkan":
		return p.siapkan
	case kunci == "POST masuk":
		return p.masuk
	case kunci == "POST keluar":
		return p.keluar
	case kunci == "POST sandi":
		return p.gantiSandi
	case kunci == "POST dua-langkah/siapkan":
		return p.siapkanDuaLangkah
	case kunci == "POST dua-langkah":
		return p.nyalakanDuaLangkah
	case kunci == "POST dua-langkah/matikan":
		return p.matikanDuaLangkah
	case kunci == "POST dua-langkah/cadangan":
		return p.gantiCadangan
	case kunci == "GET token":
		return p.daftarToken
	case kunci == "POST token":
		return p.buatToken
	case metode == "DELETE" && len(ruas) == 2 && ruas[0] == "token":
		return p.hapusToken(ruas[1])
	case kunci == "POST panduan":
		return p.tutupPanduan
	case kunci == "POST cloudflare":
		return p.sambungCF
	case kunci == "DELETE cloudflare":
		return p.putusCF
	case kunci == "GET setelan":
		return p.lihatSetelan
	case kunci == "PUT setelan":
		return p.ubahSetelan
	case kunci == "GET operasi":
		return p.daftarOperasi
	case kunci == "GET openapi.json":
		return p.openAPI
	case metode == "GET" && len(ruas) == 3 && ruas[0] == "cadangan" && ruas[2] == "unduh":
		return p.unduh(ruas[1])
	case kunci == "POST cadangan/unggah":
		return p.unggah
	case metode == "POST" && len(ruas) == 3 && ruas[0] == "aplikasi" && ruas[2] == "unggah":
		return p.unggahApp(ruas[1])
	case kunci == "POST wifi/gambar":
		return p.unggahGambarSambutan
	case kunci == "GET fm/unduh":
		return p.unduhFM
	case kunci == "POST fm/unggah":
		return p.unggahFM
	case kunci == "GET terminal":
		return p.lihatTerminal
	case kunci == "POST terminal":
		return p.izinkanTerminal
	case kunci == "GET terminal/sambung":
		return p.sambungTerminal
	}
	return nil
}

func (p *Panel) harusWeb(r *http.Request) (*Pelaku, error) {
	o, err := p.siapa(r, "api")
	if err != nil {
		return nil, err
	}
	if o.Lewat != "web" {
		return nil, galat(403, "ini hanya bisa dilakukan dari halaman panel, bukan dengan token")
	}
	return o, nil
}

// sebelumMasuk memeriksa permintaan yang belum punya sesi: harus dari halaman panel sendiri.
func sebelumMasuk(r *http.Request) error {
	if !asalSah(r) || r.Header.Get(tajukTulis) == "" {
		return galat(403, "permintaan ditolak: tidak berasal dari halaman panel")
	}
	return nil
}

func teksIsian(m map[string]any, n string) string { s, _ := m[n].(string); return s }

func (p *Panel) saya(w http.ResponseWriter, r *http.Request) error {
	o, err := p.siapa(r, "api")
	if g := (*Galat)(nil); errors.As(err, &g) && g.Status != 401 {
		return err
	}
	out := map[string]any{"siap": p.simpan.Lihat().Sandi != nil, "masuk": err == nil}
	if err == nil {
		out["nama"], out["izin"], out["versi"], out["host"], out["demo"], out["port_http"] = o.Nama, o.Izin.String(), Versi, p.host, p.demo, p.port
		out["panduan"] = o.Lewat == "web" && p.simpan.Lihat().Panduan
		out["ip"], out["dari_internet"], out["port_https"] = p.sistem.IPRumah(), dariTunnel(r), p.portAman
		out["modul"], out["halaman"] = p.semuaModulAktif(), p.halamanAktif()
		out["pembaruan"] = p.pembaruanBaru()
		// Dengan zona STB, panel bisa menampilkan jam menurut STB dan bukan menurut perangkat yang membukanya.
		out["zona"] = p.sistem.Zona()
		out["tepercaya"] = dariTunnel(r) || r.TLS != nil && p.sertifikatUntuk(namaHost(r.Host)) != nil // sertifikatnya diterima browser dan program lain
	}
	tulisJSON(w, 200, out)
	return nil
}

func (p *Panel) berkasKode() string { return filepath.Join(p.folder, "kode-awal") }

// kodeAwal membuktikan bahwa yang membuat sandi pertama kali memang pemilik STB, bukan orang lain di jaringan.
func (p *Panel) kodeAwal() (string, error) {
	p.kunciKode.Lock()
	defer p.kunciKode.Unlock()
	if b, err := os.ReadFile(p.berkasKode()); err == nil && len(strings.TrimSpace(string(b))) == 8 {
		return strings.TrimSpace(string(b)), nil
	}
	k := angkaAcak(8)
	return k, tulisUtuh(p.berkasKode(), []byte(k+"\n"))
}

func (p *Panel) siapkan(w http.ResponseWriter, r *http.Request) error {
	if err := sebelumMasuk(r); err != nil {
		return err
	}
	isi, err := bacaIsian(w, r)
	if err != nil {
		return err
	}
	if p.simpan.Lihat().Sandi != nil {
		return galat(409, "panel sudah punya sandi, silakan masuk")
	}
	kode, err := p.kodeAwal()
	if err != nil {
		return err
	}
	sandi := teksIsian(isi, "sandi")
	if err := cekSandiBaru(sandi); err != nil {
		return err
	}
	diketik := strings.ReplaceAll(strings.ReplaceAll(teksIsian(isi, "kode"), " ", ""), "-", "")
	if err := p.ujiSandi(r, func() bool { return hashKunci(diketik) == hashKunci(kode) }); err != nil {
		if g := sebagaiGalat(err); g.Status == 401 {
			return galat(403, "kode awal tidak cocok")
		}
		return err
	}
	h := buatHash(sandi)
	if err := p.simpan.Ubah(func(d *Data) error {
		if d.Sandi != nil {
			return galat(409, "panel sudah punya sandi, silakan masuk")
		}
		d.Sandi, d.Panduan = h, true
		return nil
	}); err != nil {
		return err
	}
	_ = os.Remove(p.berkasKode())
	p.catat(Catatan{Pelaku: "admin", Lewat: "web", IP: ipDari(r), Aksi: "Buat sandi panel"}, nil)
	if err := p.mulaiSesi(w, r); err != nil {
		return err
	}
	tulisJSON(w, 200, beres("Panel siap dipakai"))
	return nil
}

func (p *Panel) masuk(w http.ResponseWriter, r *http.Request) error {
	if err := sebelumMasuk(r); err != nil {
		return err
	}
	isi, err := bacaIsian(w, r)
	if err != nil {
		return err
	}
	h := p.simpan.Lihat().Sandi
	if h == nil {
		return galat(409, "panel belum punya sandi")
	}
	sandi, kode := teksIsian(isi, "sandi"), teksIsian(isi, "kode")
	if sandi == "" || len(sandi) > 1000 {
		return galat(400, "isi sandinya dulu")
	}
	if len(kode) > 40 {
		return galat(400, "kode verifikasinya terlalu panjang")
	}
	duaLangkah, salah, cadangan := p.simpan.Lihat().DuaLangkah != nil, "sandi salah", false
	err = p.ujiBertahap(r, func() (err error) {
		switch {
		case !h.cocok(sandi):
			return errors.New(salah)
		case !duaLangkah:
			return nil
		case kode == "":
			return errKurangKode
		}
		if cadangan, err = p.pakaiKode(kode); err != nil {
			salah = "kode verifikasi salah"
		}
		return err
	})
	if err == errKurangKode { // halaman masuk lalu meminta kodenya dan mengirim ulang bersama sandi
		tulisJSON(w, 200, map[string]any{"butuh_kode": true})
		return nil
	}
	if err != nil {
		if g := sebagaiGalat(err); g.Status == 401 {
			p.catat(Catatan{Pelaku: "tidak dikenal", Lewat: "web", IP: ipDari(r), Aksi: "Masuk"}, errors.New(salah))
			return galat(403, "%s", salah)
		}
		return err
	}
	if err := p.mulaiSesi(w, r); err != nil {
		return err
	}
	c := Catatan{Pelaku: "admin", Lewat: "web", IP: ipDari(r), Aksi: "Masuk"}
	if dl := p.simpan.Lihat().DuaLangkah; cadangan && dl != nil {
		c.Isian = fmt.Sprintf("dengan kode cadangan, sisa %d", len(dl.Cadangan))
	}
	p.catat(c, nil)
	tulisJSON(w, 200, beres("Berhasil masuk"))
	return nil
}

func (p *Panel) keluar(w http.ResponseWriter, r *http.Request) error {
	o, err := p.harusWeb(r)
	if err != nil {
		return err
	}
	if err := p.simpan.Ubah(func(d *Data) error {
		d.Sesi = sisaSesi(d.Sesi, func(s Sesi) bool { return s.Hash != o.sesi })
		return nil
	}); err != nil {
		return err
	}
	p.tutupTerminal(func(sesi string) bool { return sesi == o.sesi })
	http.SetCookie(w, &http.Cookie{Name: namaCookie(r), Path: "/", HttpOnly: true, Secure: terenkripsi(r), SameSite: http.SameSiteStrictMode, MaxAge: -1})
	tulisJSON(w, 200, beres("Sudah keluar"))
	return nil
}

func sisaSesi(l []Sesi, simpan func(Sesi) bool) []Sesi {
	out := []Sesi{}
	for _, s := range l {
		if simpan(s) {
			out = append(out, s)
		}
	}
	return out
}

func (p *Panel) gantiSandi(w http.ResponseWriter, r *http.Request) error {
	o, err := p.harusWeb(r)
	if err != nil {
		return err
	}
	isi, err := bacaIsian(w, r)
	if err != nil {
		return err
	}
	lama, baru := p.simpan.Lihat().Sandi, teksIsian(isi, "baru")
	if err := cekSandiBaru(baru); err != nil {
		return err
	}
	if err := p.ujiSandi(r, func() bool { return lama != nil && lama.cocok(teksIsian(isi, "lama")) }); err != nil {
		if g := sebagaiGalat(err); g.Status == 401 {
			return galat(403, "sandi yang sekarang salah")
		}
		return err
	}
	h := buatHash(baru)
	err = p.simpan.Ubah(func(d *Data) error {
		d.Sandi = h
		d.Sesi = sisaSesi(d.Sesi, func(s Sesi) bool { return s.Hash == o.sesi })
		return nil
	})
	p.tutupTerminal(func(sesi string) bool { return sesi != o.sesi })
	p.catat(Catatan{Pelaku: o.Nama, Lewat: "web", IP: o.IP, Aksi: "Ganti sandi panel"}, err)
	if err != nil {
		return err
	}
	tulisJSON(w, 200, beres("Sandi diganti. Perangkat lain sudah dikeluarkan"))
	return nil
}

var polaNamaToken = regexp.MustCompile(`^[\pL\pN][\pL\pN ._()/-]{0,39}$`)

func (p *Panel) daftarToken(w http.ResponseWriter, r *http.Request) error {
	if _, err := p.harusWeb(r); err != nil {
		return err
	}
	out := []map[string]any{}
	for _, t := range p.simpan.Lihat().Token {
		out = append(out, map[string]any{"id": t.ID, "nama": t.Nama, "izin": t.Izin, "dibuat": t.Dibuat, "habis": t.Habis, "terakhir": t.Terakhir})
	}
	tulisJSON(w, 200, map[string]any{"token": out})
	return nil
}

func (p *Panel) buatToken(w http.ResponseWriter, r *http.Request) error {
	o, err := p.harusWeb(r)
	if err != nil {
		return err
	}
	isi, err := bacaIsian(w, r)
	if err != nil {
		return err
	}
	nama, izin := strings.TrimSpace(teksIsian(isi, "nama")), teksIsian(isi, "izin")
	hari, _ := isi["hari"].(float64)
	if !polaNamaToken.MatchString(nama) {
		return galat(400, "beri nama token, paling panjang 40 huruf, misalnya asisten di laptop")
	}
	if _, ok := izinDari(izin); !ok {
		return galat(400, "izin harus baca, kelola, atau penuh")
	}
	if hari < 0 || hari > 3650 {
		return galat(400, "masa berlaku paling lama 3650 hari")
	}
	kunci := awalanToken + kunciAcak()
	t := Token{ID: hex.EncodeToString(acak(5)), Nama: nama, Izin: izin, Hash: hashKunci(kunci), Dibuat: time.Now()}
	if hari > 0 {
		h := t.Dibuat.Add(time.Duration(hari*24) * time.Hour)
		t.Habis = &h
	}
	err = p.simpan.Ubah(func(d *Data) error {
		if len(d.Token) >= maksToken {
			return galat(409, "token sudah %d, hapus yang tidak dipakai dulu", maksToken)
		}
		for _, x := range d.Token {
			if strings.EqualFold(x.Nama, nama) {
				return galat(409, "token bernama %q sudah ada", nama)
			}
		}
		d.Token = append(d.Token, t)
		return nil
	})
	p.catat(Catatan{Pelaku: o.Nama, Lewat: "web", IP: o.IP, Aksi: "Buat token", Isian: "nama: " + nama + " · izin: " + izin}, err)
	if err != nil {
		return err
	}
	tulisJSON(w, 201, map[string]any{"id": t.ID, "nama": nama, "izin": izin, "habis": t.Habis, "token": kunci})
	return nil
}

func (p *Panel) hapusToken(id string) func(http.ResponseWriter, *http.Request) error {
	return func(w http.ResponseWriter, r *http.Request) error {
		o, err := p.harusWeb(r)
		if err != nil {
			return err
		}
		nama := ""
		err = p.simpan.Ubah(func(d *Data) error {
			sisa := []Token{}
			for _, t := range d.Token {
				if t.ID == id {
					nama = t.Nama
				} else {
					sisa = append(sisa, t)
				}
			}
			if nama == "" {
				return galat(404, "token itu sudah tidak ada")
			}
			d.Token = sisa
			return nil
		})
		if nama != "" {
			p.catat(Catatan{Pelaku: o.Nama, Lewat: "web", IP: o.IP, Aksi: "Cabut token", Isian: "nama: " + nama}, err)
		}
		if err != nil {
			return err
		}
		tulisJSON(w, 200, beres("Token %s dicabut", nama))
		return nil
	}
}

// tutupPanduan mencatat bahwa wizard penyiapan sudah selesai atau dilewati, jadi tidak muncul lagi saat panel dibuka.
func (p *Panel) tutupPanduan(w http.ResponseWriter, r *http.Request) error {
	if _, err := p.harusWeb(r); err != nil {
		return err
	}
	if p.simpan.Lihat().Panduan {
		if err := p.simpan.Ubah(func(d *Data) error { d.Panduan = false; return nil }); err != nil {
			return err
		}
	}
	tulisJSON(w, 200, beres("Panduan ditutup"))
	return nil
}

func (p *Panel) lihatSetelan(w http.ResponseWriter, r *http.Request) error {
	if _, err := p.harusWeb(r); err != nil {
		return err
	}
	d := p.simpan.Lihat()
	s := d.Setelan
	if s.HostTambahan == nil {
		s.HostTambahan = []string{}
	}
	out := struct {
		Setelan
		DuaLangkah   bool `json:"dua_langkah"`
		KodeCadangan int  `json:"kode_cadangan"`
	}{Setelan: s}
	if d.DuaLangkah != nil {
		out.DuaLangkah, out.KodeCadangan = true, len(d.DuaLangkah.Cadangan)
	}
	tulisJSON(w, 200, out)
	return nil
}

var polaHost = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)*$`)

func (p *Panel) ubahSetelan(w http.ResponseWriter, r *http.Request) error {
	o, err := p.harusWeb(r)
	if err != nil {
		return err
	}
	isi, err := bacaIsian(w, r)
	if err != nil {
		return err
	}
	bentuk := Operasi{Param: []Param{
		{Nama: "cadangan_aktif", Jenis: "boolean", Wajib: true},
		{Nama: "cadangan_jam", Jenis: "integer", Wajib: true, Min: 0, Maks: 23},
		{Nama: "cadangan_simpan", Jenis: "integer", Wajib: true, Min: 1, Maks: 60},
		{Nama: "host_tambahan", Jenis: "daftar", Pola: polaHost, PolaKet: "contoh yang benar panel.rumah.net", Bawaan: []string{}},
	}}
	a, err := bentuk.periksa(isi)
	if err != nil {
		return err
	}
	err = p.simpan.Ubah(func(d *Data) error {
		s := &d.Setelan
		s.CadanganAktif, s.CadanganJam, s.CadanganSimpan, s.HostTambahan = a.B("cadangan_aktif"), a.I("cadangan_jam"), a.I("cadangan_simpan"), a.L("host_tambahan")
		return nil
	})
	p.catat(Catatan{Pelaku: o.Nama, Lewat: "web", IP: o.IP, Aksi: "Ubah pengaturan"}, err)
	if err != nil {
		return err
	}
	return p.lihatSetelan(w, r)
}

func (p *Panel) daftarOperasi(w http.ResponseWriter, r *http.Request) error {
	o, err := p.siapa(r, "api")
	if err != nil {
		return err
	}
	out, tersedia := []map[string]any{}, p.opTersedia()
	for _, op := range p.ops {
		if !tersedia(op) || o.bolehOp(op.ID) != nil {
			continue
		}
		isi := []map[string]any{}
		for _, q := range op.Param {
			isi = append(isi, map[string]any{"nama": q.Nama, "jenis": q.Jenis, "ket": q.Ket, "wajib": q.Wajib})
		}
		out = append(out, map[string]any{"id": op.ID, "judul": op.Judul, "ket": op.Ket, "metode": op.Metode, "jalur": "/api/v1" + op.Jalur, "izin": op.Izin.String(), "isian": isi})
	}
	tulisJSON(w, 200, map[string]any{"operasi": out})
	return nil
}

func (p *Panel) unduh(nama string) func(http.ResponseWriter, *http.Request) error {
	return func(w http.ResponseWriter, r *http.Request) error {
		o, err := p.siapa(r, "api")
		if err != nil {
			return err
		}
		// Cadangan berisi seluruh isi database, jadi token yang hanya boleh melihat tidak cukup.
		if o.Izin < IzinKelola {
			return galat(403, "mengunduh cadangan butuh izin kelola")
		}
		if err := errorPertama(o.bolehOp("cadangan_unduh"), p.butuhModul("database")); err != nil {
			return err
		}
		s, err := p.berkasCadangan(nama)
		if err != nil {
			return err
		}
		f, err := os.Open(s)
		if err != nil {
			return err
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			return err
		}
		p.catat(Catatan{Pelaku: o.Nama, Lewat: o.Lewat, IP: o.IP, Aksi: "Unduh cadangan", Isian: "berkas: " + nama}, nil)
		w.Header().Set("Content-Type", "application/gzip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+nama+`"`)
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, "", st.ModTime(), f)
		return nil
	}
}

func (p *Panel) unggah(w http.ResponseWriter, r *http.Request) error {
	o, err := p.siapa(r, "api")
	if err != nil {
		return err
	}
	if o.Izin < IzinKelola {
		return galat(403, "mengunggah cadangan butuh izin kelola")
	}
	if err := errorPertama(o.bolehOp("cadangan_unggah"), p.butuhModul("database")); err != nil {
		return err
	}
	db, server := r.URL.Query().Get("nama"), r.URL.Query().Get("server")
	if server == "" {
		server = serverUtama
	}
	if _, _, err := p.basis(server); err != nil {
		return err
	}
	c, err := p.simpanUnggahan(server, db, http.MaxBytesReader(w, r.Body, 8<<30))
	p.catat(Catatan{Pelaku: o.Nama, Lewat: o.Lewat, IP: o.IP, Aksi: "Unggah cadangan", Isian: "nama: " + potong(db, 60)}, err)
	if err != nil {
		return err
	}
	tulisJSON(w, 201, c)
	return nil
}
