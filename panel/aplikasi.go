package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

var contohAplikasi = map[string]bool{"web": true, "api-sqlite": true, "api-mariadb": true, "cbt-offline": true}

// Aplikasi adalah setelan satu aplikasi beserta keadaannya sekarang.
type Aplikasi struct {
	SpekAplikasi
	KeadaanApp
	Sibuk bool              `json:"sibuk"` // sedang dipasang atau diubah
	Hasil *HasilSiap        `json:"hasil,omitempty"`
	Mesin map[string]string `json:"mesin,omitempty"`          // versi lengkap azzuranext dan Node, atau azzuraphp dan PHP
	Saran string            `json:"saran_perintah,omitempty"` // yang masih harus dijalankan supaya situsnya bisa dibuka
}

const (
	maksIsiBerkas   = 512 << 10
	maksUnggahanApp = 512 << 20
	maksDaftarIsi   = 400
	maksCatatan     = 2 << 20
	memoriApp       = 256 // MB, batas bawaan
)

// ---- setelan ----

func (p *Panel) berkasSpek(nama string) string {
	return filepath.Join(p.folder, "aplikasi", nama+".json")
}

func (p *Panel) spekApp(nama string) (*SpekAplikasi, error) {
	b, err := os.ReadFile(p.berkasSpek(nama))
	if errors.Is(err, os.ErrNotExist) || !polaAplikasi.MatchString(nama) {
		return nil, galat(404, "aplikasi %s tidak ada", nama)
	}
	if err != nil {
		return nil, err
	}
	var s SpekAplikasi
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("setelan aplikasi %s rusak: %w", nama, err)
	}
	return &s, nil
}

func (p *Panel) simpanSpek(s *SpekAplikasi) error {
	if err := os.MkdirAll(filepath.Join(p.folder, "aplikasi"), 0o700); err != nil {
		return err
	}
	s.Diperbarui = time.Now()
	b, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return err
	}
	return tulisUtuh(p.berkasSpek(s.Nama), b)
}

func (p *Panel) semuaSpek() []SpekAplikasi {
	out := []SpekAplikasi{}
	l, _ := os.ReadDir(filepath.Join(p.folder, "aplikasi"))
	for _, x := range l {
		if n, ok := strings.CutSuffix(x.Name(), ".json"); ok {
			if s, err := p.spekApp(n); err == nil {
				out = append(out, *s)
			}
		}
	}
	return out
}

func (p *Panel) daftarApp(ctx context.Context) ([]Aplikasi, error) {
	spek, nama := p.semuaSpek(), []string{}
	for _, s := range spek {
		nama = append(nama, s.Nama)
	}
	k, err := p.mesin.Keadaan(ctx, nama)
	if err != nil {
		return nil, err
	}
	out := []Aplikasi{}
	for _, s := range spek {
		out = append(out, p.susunApp(s, k[s.Nama]))
	}
	return out, nil
}

func (p *Panel) susunApp(s SpekAplikasi, k KeadaanApp) Aplikasi {
	a := Aplikasi{SpekAplikasi: s, KeadaanApp: k}
	a.Env = nil
	p.kunciSibuk.Lock()
	a.Sibuk = p.sibuk[s.Nama]
	p.kunciSibuk.Unlock()
	if h := p.hasilApp(s.Nama); h.terpasang() {
		a.Hasil = &h
	} else if a.Keadaan != "jalan" {
		a.Keadaan = "belum dipasang"
	}
	switch s.Jenis {
	case appNext:
		a.Mesin = p.versiNext()
	case appPHP:
		t := p.versiPHP(s.PHP)
		a.Mesin, a.Saran = map[string]string{"php": t.Versi, "azzuraphp": t.Azzuraphp}, p.saranPerintah(&s)
	}
	return a
}

// hasilApp membaca hasil pemasangan terakhir. Kosong kalau kodenya belum pernah dipasang.
func (p *Panel) hasilApp(nama string) (h HasilSiap) {
	if s, err := p.bacaBerkasApp(nama, berkasHasil, 64<<10); err == nil {
		_ = json.Unmarshal([]byte(s), &h)
	}
	return h
}

// pesanApp menahan satu aplikasi supaya dua pekerjaan tidak mengubahnya bersamaan.
func (p *Panel) pesanApp(nama string) (func(), error) {
	p.kunciSibuk.Lock()
	defer p.kunciSibuk.Unlock()
	if p.sibuk[nama] {
		return nil, galat(409, "aplikasi %s sedang dikerjakan, tunggu sampai selesai", nama)
	}
	p.sibuk[nama] = true
	return func() {
		p.kunciSibuk.Lock()
		delete(p.sibuk, nama)
		p.kunciSibuk.Unlock()
	}, nil
}

// tugasApp menjalankan pekerjaan panjang untuk satu aplikasi. Fungsi siap dijalankan dulu, saat aplikasinya sudah ditahan.
func (p *Panel) tugasApp(judul, nama string, siap func() error, f func(ctx context.Context, lapor func(string)) (any, error)) (any, error) {
	lepas, err := p.pesanApp(nama)
	if err != nil {
		return nil, err
	}
	if siap != nil {
		if err := siap(); err != nil {
			lepas()
			return nil, err
		}
	}
	t, err := p.tugas.Mulai(judul, 40*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) {
		defer lepas()
		return f(ctx, lapor)
	})
	if err != nil {
		lepas()
		return nil, err
	}
	return t, nil
}

// ---- port ----

// portDipakai mengumpulkan semua port yang sudah ada pemiliknya di STB.
func (p *Panel) portDipakai(ctx context.Context) map[int]string {
	m := map[int]string{}
	for _, n := range p.sistem.PortDengar() {
		m[n] = "program lain di STB"
	}
	if l, err := p.wadahAda(ctx); err == nil {
		for _, c := range l {
			for _, q := range c.Port {
				n := 0
				if _, err := fmt.Sscanf(q, "%d:", &n); err == nil && strings.HasSuffix(q, "/tcp") {
					m[n] = "container " + c.Nama
				}
			}
		}
	}
	for _, s := range p.semuaSpek() {
		m[s.Port] = "aplikasi " + s.Nama
	}
	d := p.simpan.Lihat()
	for _, s := range d.MariaDB {
		m[s.Port] = "MariaDB " + s.Nama
	}
	for _, x := range p.pluginTerpasang() { // juga yang sedang dimatikan, supaya port-nya tidak diambil yang lain
		m[x.Port] = "plugin " + x.Manifes.Nama
		for _, y := range x.portSTB() {
			m[y.Port] = "plugin " + x.Manifes.Nama
		}
	}
	if d.Cloudflare != nil { // kalau dipakai program lain, program itu langsung terbuka ke internet
		for _, a := range d.Cloudflare.Alamat {
			if m[a.Port] == "" {
				m[a.Port] = "alamat publik " + a.Host
			}
		}
	}
	maps.Copy(m, portPanel)
	delete(m, 0)
	return m
}

func (p *Panel) cekPort(ctx context.Context, port int) error {
	if port < 1024 || port > 65535 {
		return galat(400, "port harus antara 1024 dan 65535")
	}
	if siapa := p.portDipakai(ctx)[port]; siapa != "" {
		return galat(409, "port %d sudah dipakai %s, pilih port lain", port, siapa)
	}
	return nil
}

func (p *Panel) cariPort(ctx context.Context, awal int) (int, error) {
	m := p.portDipakai(ctx)
	for n := awal; n < awal+500; n++ {
		if m[n] == "" {
			return n, nil
		}
	}
	return 0, galat(409, "tidak ada port kosong mulai dari %d", awal)
}

// ---- berkas aplikasi ----

// akarApp membuka folder aplikasi. Lewat os.Root, tautan yang dibuat aplikasi tidak bisa membawa panel keluar dari folder itu.
func (p *Panel) akarApp(nama string) (*os.Root, error) {
	r, err := os.OpenRoot(filepath.Join(p.folderApp, nama))
	if errors.Is(err, os.ErrNotExist) {
		return nil, galat(404, "folder aplikasi %s tidak ada", nama)
	}
	return r, err
}

func (p *Panel) buatFolderApp(nama string) error {
	d := filepath.Join(p.folderApp, nama, folderKerja)
	return os.MkdirAll(d, 0o775)
}

// bukaBiasa hanya membuka berkas biasa. Pipa bernama yang dipasang aplikasi tidak bisa menahan panel.
func bukaBiasa(r *os.Root, nama string) (*os.File, os.FileInfo, error) {
	f, err := r.OpenFile(nama, os.O_RDONLY|tanpaTunggu, 0)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, galat(404, "berkas %s tidak ada", nama)
		}
		return nil, nil, galat(400, "berkas %s tidak bisa dibuka", nama)
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		f.Close()
		return nil, nil, galat(400, "%s bukan berkas biasa", nama)
	}
	return f, st, nil
}

// folderMilikLain tidak ditampilkan dan tidak boleh ditulis dari panel, karena isinya buatan program.
var folderMilikLain = map[string]bool{folderKerja: true, "node_modules": true, ".git": true, ".next": true}

func cekJalur(s string) (string, error) {
	s = path.Clean(strings.TrimPrefix(strings.ReplaceAll(s, `\`, "/"), "./"))
	awal, _, _ := strings.Cut(s, "/")
	if !fs.ValidPath(s) || s == "." || folderMilikLain[awal] {
		return "", galat(400, "nama berkas %q tidak sah. Pakai nama di dalam folder aplikasi, misalnya src/index.ts", potong(s, 80))
	}
	return s, nil
}

// berkasSesi mengenali berkas sesi PHP dan CodeIgniter. Namanya memuat isi cookie pengunjung yang sedang masuk ke situs itu, jadi
// tidak ikut di daftar berkas, yang terbuka untuk izin baca.
func berkasSesi(nama string) bool {
	return strings.HasPrefix(nama, "sess_") || strings.HasPrefix(nama, "ci_session")
}

type BerkasApp struct {
	Jalur  string    `json:"jalur"`
	Ukuran int64     `json:"ukuran"`
	Waktu  time.Time `json:"waktu"`
}

func (p *Panel) isiFolderApp(nama string) (out []BerkasApp, lebih bool, err error) {
	r, err := p.akarApp(nama)
	if err != nil {
		return nil, false, err
	}
	defer r.Close()
	out = []BerkasApp{}
	err = fs.WalkDir(r.FS(), ".", func(s string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // folder yang hilang di tengah jalan dilewati
		}
		if d.IsDir() {
			if folderMilikLain[d.Name()] || s == "vendor" && adaBerkas(r.FS(), berkasMuat) { // pustaka Composer
				return fs.SkipDir
			}
			return nil
		}
		if berkasSesi(d.Name()) {
			return nil
		}
		if len(out) >= maksDaftarIsi {
			lebih = true
			return fs.SkipAll
		}
		if st, err := d.Info(); err == nil && st.Mode().IsRegular() {
			out = append(out, BerkasApp{s, st.Size(), st.ModTime()})
		}
		return nil
	})
	return out, lebih, err
}

func (p *Panel) bacaBerkasApp(nama, jalur string, maks int64) (string, error) {
	r, err := p.akarApp(nama)
	if err != nil {
		return "", err
	}
	defer r.Close()
	f, st, err := bukaBiasa(r, jalur)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if st.Size() > maks {
		return "", galat(413, "berkas %s terlalu besar untuk dibuka di sini, %d KB", jalur, st.Size()>>10)
	}
	b, err := io.ReadAll(io.LimitReader(f, maks))
	if err != nil {
		return "", err
	}
	if !utf8.Valid(b) || strings.ContainsRune(string(b), 0) {
		return "", galat(415, "%s bukan berkas teks", jalur)
	}
	return string(b), nil
}

// polaWarna adalah kode terminal. Sebagian perintah, misalnya artisan, tetap menulisnya walau keluarannya bukan terminal.
var polaWarna = regexp.MustCompile("\x1b\\[[0-9;?]*[A-Za-z]")

// catatanApp membaca baris terakhir sebuah catatan di folder aplikasi. Kosong kalau catatannya belum ada.
func (p *Panel) catatanApp(nama, berkas string, baris int) (string, error) {
	r, err := p.akarApp(nama)
	if err == nil {
		defer r.Close()
		var f *os.File
		var st os.FileInfo
		if f, st, err = bukaBiasa(r, berkas); err == nil {
			defer f.Close()
			b, err := io.ReadAll(io.NewSectionReader(f, max(0, st.Size()-maksCatatan), maksCatatan))
			l := strings.Split(strings.TrimSpace(polaWarna.ReplaceAllString(strings.ToValidUTF8(string(b), "\uFFFD"), "")), "\n")
			return strings.Join(l[max(0, len(l)-baris):], "\n"), err
		}
	}
	if g := (*Galat)(nil); errors.As(err, &g) && g.Status == 404 {
		err = nil
	}
	return "", err
}

// tulisBerkasApp menulis lewat berkas sementara, jadi aplikasi yang sedang jalan tidak pernah membaca berkas setengah jadi.
func (p *Panel) tulisBerkasApp(nama, jalur string, isi []byte) error {
	r, err := p.akarApp(nama)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := r.MkdirAll(folderKerja, 0o775); err != nil {
		return err
	}
	if d := path.Dir(jalur); d != "." {
		if err := r.MkdirAll(d, 0o775); err != nil {
			return galat(400, "folder %s tidak bisa dibuat", d)
		}
	}
	if st, err := r.Lstat(jalur); err == nil && st.IsDir() {
		return galat(409, "%s adalah folder", jalur)
	}
	s := folderKerja + "/tulis-" + pendek(hashKunci(jalur))
	defer r.Remove(s)
	if err := tulisBaru(r, s, isi); err != nil {
		return err
	}
	return r.Rename(s, jalur)
}

// tulisBaru selalu membuat berkas baru, jadi tautan atau pipa yang ditaruh aplikasi di nama itu tidak ikut dipakai.
func tulisBaru(r *os.Root, nama string, isi []byte) error {
	_ = r.Remove(nama)
	f, err := r.OpenFile(nama, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o664)
	if err != nil {
		return err
	}
	_, err = f.Write(isi)
	if e := f.Close(); err == nil {
		err = e
	}
	return err
}

func (p *Panel) tulisContoh(nama, contoh string) error {
	akar, err := fs.Sub(isiContoh, "contoh/"+contoh)
	if err != nil {
		return err
	}
	return fs.WalkDir(akar, ".", func(s string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(akar, s)
		if err != nil {
			return err
		}
		return p.tulisBerkasApp(nama, s, []byte(strings.ReplaceAll(string(b), "NAMA_APLIKASI", nama)))
	})
}

// ---- memasang dan menjalankan ----

const maksBarisCatatan = 64 << 10

// ikutiCatatan meneruskan catatan pemasangan ke daftar kemajuan tugas selama pemasangan berjalan.
func (p *Panel) ikutiCatatan(nama string, lapor func(string)) (selesai func() string) {
	berhenti, beres := make(chan struct{}), make(chan struct{})
	posisi, sisa, gagal := int64(0), "", ""
	baca := func() {
		r, err := p.akarApp(nama)
		if err != nil {
			return
		}
		defer r.Close()
		f, _, err := bukaBiasa(r, berkasCatatan)
		if err != nil {
			return
		}
		defer f.Close()
		b, _ := io.ReadAll(io.NewSectionReader(f, posisi, 1<<20))
		posisi += int64(len(b))
		sisa += strings.ToValidUTF8(string(b), "\uFFFD")
		for {
			baris, lain, ada := strings.Cut(sisa, "\n")
			if !ada {
				sisa = sisa[max(0, len(sisa)-maksBarisCatatan):] // keluaran tanpa ganti baris tidak boleh menumpuk di RAM
				return
			}
			sisa = lain
			if g, ok := strings.CutPrefix(baris, "GAGAL: "); ok {
				gagal = potong(g, 300)
			} else if baris = strings.TrimSpace(polaWarna.ReplaceAllString(baris, "")); baris != "" {
				lapor(potong(baris, 200))
			}
		}
	}
	go func() {
		defer close(beres)
		t := time.NewTicker(500 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				baca()
			case <-berhenti:
				baca()
				return
			}
		}
	}()
	return func() string {
		close(berhenti)
		<-beres
		return gagal
	}
}

// pasangMesin memasang yang menjalankan aplikasinya kalau belum ada: Bun, azzuranext, Go, atau PHP.
func (p *Panel) pasangMesin(ctx context.Context, s *SpekAplikasi, lapor func(string)) error {
	switch s.Jenis {
	case "":
		return p.pasangBun(ctx, s.Bun, lapor)
	case appNext:
		return p.pasangNext(ctx, lapor)
	case appGo:
		return p.pasangGo(ctx, lapor)
	case appPHP:
		return p.pasangPHP(ctx, s.PHP, lapor)
	}
	return nil
}

// pasangApp menyiapkan kode aplikasi, lalu menjalankannya.
func (p *Panel) pasangApp(ctx context.Context, s *SpekAplikasi, lapor func(string)) (any, error) {
	err := p.pasangMesin(ctx, s, lapor)
	if err != nil {
		return nil, err
	}
	if r, err := p.akarApp(s.Nama); err == nil {
		_ = r.Remove(berkasCatatan)
		r.Close()
	}
	selesai := p.ikutiCatatan(s.Nama, lapor)
	err = p.mesin.Siapkan(ctx, s.Nama, s.Jenis)
	sebab := selesai()
	if errors.Is(err, errPasang) && sebab != "" {
		return nil, galat(502, "%s. Rinciannya ada di catatan pemasangan", sebab)
	}
	if err != nil {
		return nil, err
	}
	hasil, err := p.jalankanApp(ctx, s, lapor)
	if err == nil && s.Jenis == appNext { // kalau gagal menyala, buangBasi masih membutuhkan hasil build yang lama
		p.buangLama(s.Nama)
	}
	if saran := p.saranPerintah(s); err == nil && saran != "" {
		return beres("Aplikasi %s terpasang di port %d. Sebelum dibuka, jalankan ini di bagian Perintah: %s", s.Nama, s.Port, saran), nil
	}
	if err == nil && (s.Jenis == appNext || s.Jenis == appPHP) {
		err = p.cobaDepan(ctx, s, lapor)
	}
	return hasil, err
}

// cobaDepan membuka halaman depan situs Next.js atau PHP. Port keduanya terbuka seketika, jadi baru di sini ketahuan apakah
// halamannya bisa disusun. Halaman Next.js sekaligus tersimpan sebelum pengunjung pertama datang.
func (p *Panel) cobaDepan(ctx context.Context, s *SpekAplikasi, lapor func(string)) error {
	lapor("Membuka halaman depan")
	kode := p.mesin.Jawab(ctx, s.Port)
	if kode > 0 && kode < 500 {
		return nil
	}
	log, _ := p.mesin.Log(ctx, s.Nama, 12)
	log = strings.TrimSpace(log)
	if kode > 0 {
		return galat(502, "situs %s menyala, tetapi halaman depannya menjawab kode %d. Log terakhir:\n%s", s.Nama, kode, log)
	}
	return galat(502, "situs %s menyala, tetapi halaman depannya tidak menjawab. Log terakhir:\n%s", s.Nama, log)
}

func (p *Panel) jalankanApp(ctx context.Context, s *SpekAplikasi, lapor func(string)) (any, error) {
	if err := p.mesin.Atur(ctx, *s); err != nil {
		return nil, err
	}
	lapor("Menyalakan " + s.Nama)
	if err := p.mesin.Aksi(ctx, s.Nama, "ulang"); err != nil {
		return nil, err
	}
	return p.tungguApp(ctx, s)
}

func tidur(ctx context.Context, lama time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(lama):
	}
}

// tungguApp memastikan aplikasi benar-benar jalan dan membuka port-nya, bukan sekadar dinyalakan.
func (p *Panel) tungguApp(ctx context.Context, s *SpekAplikasi) (any, error) {
	for mulai := time.Now(); ; tidur(ctx, 250*time.Millisecond) {
		k, err := p.mesin.Keadaan(ctx, []string{s.Nama})
		if err != nil {
			return nil, err
		}
		lama := time.Since(mulai)
		switch x := k[s.Nama]; {
		case x.Keadaan != "jalan":
			log, _ := p.mesin.Log(ctx, s.Nama, 12)
			sebab := fmt.Sprintf("berhenti sendiri dengan kode %d", x.KodeKeluar)
			switch {
			case x.Kehabisan:
				sebab = fmt.Sprintf("kehabisan memori, batasnya %d MB", s.MemoriMB)
			case x.KodeKeluar == 0:
				sebab = "langsung selesai, padahal harus terus berjalan seperti server atau bot"
			}
			return nil, galat(502, "aplikasi %s %s. Log terakhir:\n%s", s.Nama, sebab, strings.TrimSpace(log))
		case s.Port > 0 && p.mesin.Terbuka(s.Port):
			return map[string]any{"pesan": fmt.Sprintf("Aplikasi %s jalan di port %d", s.Nama, s.Port), "nama": s.Nama, "port": s.Port}, nil
		case s.Port == 0 && lama > 2*time.Second:
			return map[string]any{"pesan": "Aplikasi " + s.Nama + " jalan", "nama": s.Nama}, nil
		case lama > 25*time.Second && s.Jenis == appGo:
			return map[string]any{"pesan": fmt.Sprintf("Aplikasi %s jalan, tetapi port %d belum dibuka. Pastikan kodenya membaca variabel PORT", s.Nama, s.Port), "nama": s.Nama, "port": s.Port}, nil
		case lama > 25*time.Second:
			return map[string]any{"pesan": fmt.Sprintf("Aplikasi %s jalan, tetapi port %d belum dibuka. Pastikan kodenya memakai process.env.PORT", s.Nama, s.Port), "nama": s.Nama, "port": s.Port}, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
}

// databaseApp membuatkan database untuk aplikasi dan mengisi DATABASE_URL. Fungsi batal membuangnya lagi selagi masih kosong.
func (p *Panel) databaseApp(ctx context.Context, s *SpekAplikasi, server string) (batal func(), err error) {
	if err := p.bolehTulis(server); err != nil {
		return nil, err
	}
	db, port, err := p.basis(server)
	if err != nil {
		return nil, err
	}
	nama := strings.ReplaceAll(s.Nama, "-", "_")
	orang := nama
	if len(orang) > 32 {
		orang = orang[:32]
	}
	sandi := sandiAcak(24)
	if err := db.Buat(ctx, nama, orang, sandi, false); err != nil {
		return nil, err
	}
	alamat := "127.0.0.1"
	if s.Jenis == appPHP && port == PortDB {
		alamat = "localhost" // bagi PHP artinya soket Unix (setelanPHP), yang memakai CPU lebih sedikit daripada TCP
	}
	s.Env["DATABASE_URL"] = fmt.Sprintf("mysql://%s:%s@%s:%d/%s", orang, sandi, alamat, port, nama)
	return func() {
		c, selesai := context.WithTimeout(context.Background(), 20*time.Second)
		defer selesai()
		_ = db.Hapus(c, nama)
	}, nil
}

var polaEnvApp = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)

func (p *Panel) opsAplikasi() []*Operasi {
	nama := Param{Nama: "nama", Jenis: "string", Ket: "Nama aplikasi: huruf kecil, angka, dan tanda hubung", Wajib: true, Pola: polaAplikasi, PolaKet: "pakai huruf kecil, angka, dan tanda hubung, diawali huruf", Maks: 32}
	setelan := []Param{
		{Nama: "jenis", Jenis: "string", Ket: "bun: kode JavaScript atau TypeScript yang dijalankan Bun. biner: program jadi untuk Linux arm64 (misalnya hasil Rust, Go, atau C) yang dibangun di luar STB dan diunggah sebagai arsip. next: situs Next.js yang sudah dibangun di luar STB dengan output standalone dan diunggah sebagai arsip, dilayani azzuranext yang hemat RAM. go: kode Go dengan go.mod, dari arsip atau GitHub, dibangun di STB oleh AzzrGo tanpa cgo. php: situs atau API PHP, dengan OPcache menyala; pustaka di composer.json dipasang di STB kalau folder vendor tidak ikut. Versi Bun dan kompilasi hanya untuk jenis bun", Pilihan: []string{"bun", appBiner, appNext, appGo, appPHP}},
		{Nama: "bun", Jenis: "string", Ket: "Versi Bun, misalnya 1.5.0. Dipasang sendiri kalau belum ada. Kosongkan untuk versi terbaru yang sudah terpasang; aplikasi dengan versi yang sama berbagi RAM", Pola: polaVersiBun, PolaKet: "contoh yang benar 1.5.0"},
		{Nama: "php", Jenis: "string", Ket: "Seri PHP untuk jenis php, misalnya 8.3. Dipasang sendiri kalau belum ada. Daftarnya ada di php_daftar", Pola: polaSeriPHP, PolaKet: "contoh yang benar 8.3"},
		{Nama: "pekerja", Jenis: "integer", Ket: fmt.Sprintf("Untuk jenis php: berapa permintaan yang dikerjakan bersamaan, sisanya antre. Tiap pekerja memakai RAM sendiri, tetapi hanya menyala selama dibutuhkan. Bawaannya %d", pekerjaPHP), Min: 1, Maks: maksPekerja},
		{Nama: "tanpa_ekstensi", Jenis: "daftar", Ket: "Untuk jenis php: ekstensi yang tidak dimuat, supaya RAM-nya lebih hemat, misalnya intl, curl, dan gd. Daftar ini menggantikan yang lama, dan kosong berarti semua ekstensi dimuat. Ekstensi yang dibutuhkan ekstensi lain tetap dimuat. Pilihannya ada di php_daftar", Pola: polaEkstensiPHP, PolaKet: "contoh yang benar intl"},
		{Nama: "port", Jenis: "integer", Ket: "Port aplikasi, diberikan ke kode sebagai process.env.PORT. Kosongkan supaya dipilihkan mulai dari 3000. 0 untuk aplikasi tanpa port, misalnya bot", Min: 0, Maks: 65535},
		{Nama: "jalankan", Jenis: "string", Ket: "Berkas utama seperti index.ts, atau nama skrip di package.json. Untuk jenis biner: nama programnya di folder aplikasi. Untuk jenis next: folder situsnya di monorepo, misalnya apps/web. Untuk jenis go: folder yang berisi package main, misalnya cmd/server. Untuk jenis php: folder web yang dibuka ke pengunjung, bawaannya public kalau ada, dan titik berarti folder aplikasinya sendiri. Kosongkan supaya dicari sendiri", Pola: polaJalankan, PolaKet: "contoh yang benar src/index.ts, start, atau public"},
		{Nama: "env", Jenis: "peta", Ket: "Variabel lingkungan. Daftar ini menggantikan yang lama; nilai " + tersamar + " berarti tidak diubah", Pola: polaEnvApp, PolaKet: "pakai huruf, angka, dan garis bawah", Rahasia: true},
		{Nama: "memori_mb", Jenis: "integer", Ket: "Batas memori dalam MB. 0 berarti tanpa batas", Min: 0, Maks: 8192},
		{Nama: "otomatis", Jenis: "boolean", Ket: "Ikut menyala saat STB menyala"},
		{Nama: "kompilasi", Jenis: "boolean", Ket: "Kompilasi AOT dari Bun 1.5 (masih eksperimen): aplikasi dengan banyak pustaka lebih cepat menyala dan lebih hemat RAM. Kalau gagal, dijalankan dengan cara biasa"},
		{Nama: "github", Jenis: "string", Ket: "Alamat repositori GitHub yang terbuka untuk umum, misalnya https://github.com/nama/proyek, .../tree/cabang, atau .../tree/cabang/folder untuk satu folder saja", Pola: polaGitHub, PolaKet: "contoh yang benar https://github.com/nama/proyek"},
	}
	bawaan := append([]Param{}, setelan...)
	for i := range bawaan {
		switch bawaan[i].Nama {
		case "memori_mb":
			bawaan[i].Ket += fmt.Sprintf(". Bawaannya %d, %d untuk situs Next.js, dan %d untuk aplikasi Go", memoriApp, memoriNext, memoriGo)
		case "otomatis":
			bawaan[i].Bawaan = true
		case "kompilasi":
			bawaan[i].Bawaan = false
		case "jenis":
			bawaan[i].Bawaan = "bun"
		}
	}
	jalur := Param{Nama: "jalur", Jenis: "string", Ket: "Nama berkas di dalam folder aplikasi, misalnya src/index.ts", Wajib: true, Maks: 300}

	// isiSpek menerapkan isian ke setelan. Yang tidak dikirim tidak diubah.
	isiSpek := func(ctx context.Context, s *SpekAplikasi, a Arg) error {
		if _, ada := a["jenis"]; ada {
			// Jenis bun disimpan kosong. Arti kolom jalankan berbeda di tiap jenis, jadi isian lamanya tidak dibawa.
			if jenis := strings.TrimPrefix(a.S("jenis"), "bun"); jenis != s.Jenis {
				s.Jenis, s.Jalankan = jenis, ""
			}
		}
		if s.Jenis != "" {
			s.Bun = ""
		} else if a.S("bun") != "" {
			s.Bun = a.S("bun")
		} else if s.Bun == "" {
			v, err := p.bunBawaan(ctx)
			if err != nil {
				return err
			}
			s.Bun = v
		}
		if s.Jenis != appPHP {
			s.PHP, s.Pekerja, s.Tanpa = "", 0, nil
		} else {
			s.Pekerja = cmp.Or(a.I("pekerja"), s.Pekerja, pekerjaPHP)
			if php := cmp.Or(a.S("php"), s.PHP, phpBawaan); php != s.PHP {
				if err := adaPHP(php); err != nil {
					return err
				}
				s.PHP = php
			}
			if _, ada := a["tanpa_ekstensi"]; ada {
				var err error
				if s.Tanpa, err = tanpaEkstensi(s.PHP, a.L("tanpa_ekstensi")); err != nil {
					return err
				}
			}
		}
		if _, ada := a["jalankan"]; ada {
			s.Jalankan = a.S("jalankan")
		}
		if _, ada := a["memori_mb"]; ada {
			if s.MemoriMB = a.I("memori_mb"); s.MemoriMB > 0 && s.MemoriMB < 48 {
				return galat(400, "batas memori paling kecil 48 MB")
			}
		}
		if _, ada := a["otomatis"]; ada {
			s.Otomatis = a.B("otomatis")
		}
		if _, ada := a["kompilasi"]; ada {
			s.Kompilasi = a.B("kompilasi")
		}
		if s.Jenis != "" {
			s.Kompilasi = false
		}
		if _, ada := a["github"]; ada {
			s.GitHub = a.S("github")
		} else if s.Jenis == appNext {
			s.GitHub = "" // hasil build-nya diunggah
		}
		if _, ada := a["env"]; ada {
			baru := map[string]string{}
			for k, v := range a.P("env") {
				if lama, ada := s.Env[k]; ada && v == samarkan(k, lama) {
					v = lama // tidak diubah
				} else if strings.Contains(v, tersamar) {
					return galat(400, "isi nilai %s selengkapnya, termasuk sandinya", k)
				}
				if k != "PORT" { // selalu diisi panel
					baru[k] = v
				}
			}
			s.Env = baru
		}
		if port, ada := a["port"].(int); ada && port != s.Port {
			if port > 0 {
				if err := p.cekPort(ctx, port); err != nil {
					return err
				}
			}
			s.Port = port
		}
		return nil
	}

	return []*Operasi{
		{ID: "aplikasi_daftar", Judul: "Daftar aplikasi", Metode: "GET", Jalur: "/aplikasi", Izin: IzinBaca,
			Ket: "Aplikasi yang berjalan langsung di STB: kode JavaScript dan TypeScript dengan Bun, PHP, program jadi, aplikasi Go, dan situs Next.js, beserta keadaan, port, versi mesinnya, serta pemakaian memori, CPU, disk, dan jaringannya. Disk dan jaringan dalam byte sejak dinyalakan, dan hanya berlaku kalau disk_terhitung dan jaringan_terhitung bernilai true.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				l, err := p.daftarApp(ctx)
				return map[string]any{"aplikasi": l}, err
			}},
		{ID: "aplikasi_lihat", Judul: "Rincian aplikasi", Metode: "GET", Jalur: "/aplikasi/{nama}", Izin: IzinBaca, Param: []Param{nama},
			Ket: "Setelan dan keadaan satu aplikasi. Nilai variabel yang tampak seperti sandi disembunyikan.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				s, err := p.spekApp(a.S("nama"))
				if err != nil {
					return nil, err
				}
				k, err := p.mesin.Keadaan(ctx, []string{s.Nama})
				if err != nil {
					return nil, err
				}
				x := p.susunApp(*s, k[s.Nama])
				x.Env = map[string]string{}
				for k, v := range s.Env {
					x.Env[k] = samarkan(k, v)
				}
				return x, nil
			}},
		{ID: "aplikasi_buat", Judul: "Buat aplikasi", Metode: "POST", Jalur: "/aplikasi", Izin: IzinKelola,
			Ket: "Membuat aplikasi Bun dari contoh, dari GitHub, atau kosong. Kalau kosong, isi kodenya dengan aplikasi_tulis atau unggah arsipnya, lalu panggil aplikasi_pasang. Program jadi (jenis biner) dan hasil build Next.js (jenis next) juga masuk lewat sumber kosong dan unggahan arsip. Kode Go (jenis go) dan PHP (jenis php) lewat sumber github, atau kosong lalu unggah. Berjalan sebagai tugas.",
			Param: append([]Param{nama,
				{Nama: "sumber", Jenis: "string", Ket: "web: situs dengan server kecil. api-sqlite: API dengan database SQLite, paling hemat. api-mariadb: API dengan MariaDB. cbt-offline: ujian (CBT) yang dikerjakan tanpa jaringan, soal diunduh dan jawaban dikirim lewat antrean satu per satu. github: ambil dari isian github. kosong: kodenya menyusul", Pilihan: []string{"web", "api-sqlite", "api-mariadb", "cbt-offline", "github", "kosong"}, Bawaan: "web"},
				{Nama: "database", Jenis: "string", Ket: "Nama server MariaDB, misalnya utama. Panel membuatkan database dan mengisi DATABASE_URL. Kosongkan kalau tidak perlu", Pola: polaServer, PolaKet: "pakai nama dari mariadb_daftar"}}, bawaan...),
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				p.kunciPort.Lock()
				defer p.kunciPort.Unlock()
				n, sumber, server := a.S("nama"), a.S("sumber"), a.S("database")
				if _, err := p.spekApp(n); err == nil {
					return nil, galat(409, "aplikasi bernama %s sudah ada", n)
				}
				if sumber == "github" && a.S("github") == "" {
					return nil, galat(400, "isi alamat GitHub-nya")
				}
				if a.S("jenis") != "bun" && contohAplikasi[sumber] {
					return nil, galat(400, "contoh %s adalah aplikasi Bun. Untuk jenis lain, pilih sumber kosong lalu unggah arsipnya", sumber)
				}
				if sumber == "api-mariadb" && server == "" {
					server = serverUtama
				}
				if server != "" {
					if err := p.butuhModul("database"); err != nil {
						return nil, err
					}
				}
				s := &SpekAplikasi{Nama: n, Env: map[string]string{}, MemoriMB: memoriApp, Dibuat: time.Now()}
				if a.S("jenis") == appNext {
					s.MemoriMB = memoriNext
				} else if a.S("jenis") == appGo {
					s.MemoriMB = memoriGo
				}
				if err := isiSpek(ctx, s, a); err != nil {
					return nil, err
				}
				if _, ada := a["port"]; !ada {
					port, err := p.cariPort(ctx, 3000)
					if err != nil {
						return nil, err
					}
					s.Port = port
				}
				if err := errorPertama(s.cekNext(), s.cekPHP()); err != nil {
					return nil, err
				}
				if err := p.buatFolderApp(n); err != nil {
					return nil, err
				}
				isi, _, err := p.isiFolderApp(n)
				if err != nil {
					return nil, err
				}
				if len(isi) > 0 && contohAplikasi[sumber] {
					return nil, galat(409, "folder %s/%s sudah berisi %d berkas. Pakai nama lain, atau pilih sumber kosong untuk memakai isinya", FolderAplikasi, n, len(isi))
				}
				batal := func() {}
				if server != "" {
					if batal, err = p.databaseApp(ctx, s, server); err != nil {
						return nil, err
					}
				}
				switch {
				case contohAplikasi[sumber]:
					err = p.tulisContoh(n, sumber)
				case sumber == "github":
					err = p.tandaiAmbil(n)
				}
				if err == nil {
					err = p.simpanSpek(s)
				}
				if err != nil {
					batal()
					return nil, err
				}
				if sumber == "kosong" && len(isi) == 0 {
					return map[string]any{"pesan": "Aplikasi " + n + " dibuat. Isi kodenya, lalu pasang", "nama": n, "port": s.Port, "folder": FolderAplikasi + "/" + n}, nil
				}
				return p.tugasApp("Membuat aplikasi "+n, n, nil, func(ctx context.Context, lapor func(string)) (any, error) { return p.pasangApp(ctx, s, lapor) })
			}},
		{ID: "aplikasi_ubah", Judul: "Ubah setelan aplikasi", Metode: "PUT", Jalur: "/aplikasi/{nama}", Izin: IzinKelola, Param: append([]Param{nama}, setelan...),
			Ket: "Mengubah versi Bun atau PHP, port, variabel, batas memori, dan setelan lain. Isian yang tidak dikirim tidak berubah. Aplikasi dipasang ulang kalau perlu, lalu dinyalakan ulang. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				nama := a.S("nama")
				if _, err := p.spekApp(nama); err != nil {
					return nil, err
				}
				var s *SpekAplikasi
				var lama SpekAplikasi
				var k map[string]KeadaanApp
				return p.tugasApp("Mengubah aplikasi "+nama, nama, func() (err error) {
					p.kunciPort.Lock()
					defer p.kunciPort.Unlock()
					if s, err = p.spekApp(nama); err != nil {
						return err
					}
					lama = *s
					if err = errorPertama(isiSpek(ctx, s, a), s.cekNext(), s.cekPHP()); err != nil {
						return err
					}
					if s.Port == 0 && lama.Port > 0 && p.adaAlamat("aplikasi", nama) {
						return galat(409, "aplikasi ini punya alamat publik. Lepas dulu alamatnya di halaman Domain")
					}
					if k, err = p.mesin.Keadaan(ctx, []string{nama}); err != nil {
						return err
					}
					return p.simpanSpek(s)
				}, func(ctx context.Context, lapor func(string)) (any, error) {
					siap := p.hasilApp(nama).terpasang()
					if siap && (s.Jenis != lama.Jenis || s.Bun != lama.Bun || s.PHP != lama.PHP) {
						// Dengan setelan lama aplikasinya masih bisa dinyalakan, misalnya kalau unduhannya gagal.
						if err := p.pasangMesin(ctx, s, lapor); err != nil {
							return nil, errorPertama(p.simpanSpek(&lama), err)
						}
					}
					if s.Port != lama.Port {
						if err := p.pindahkanPort(ctx, nama, s.Port); err != nil {
							lapor("Alamat publiknya belum ikut pindah port, dicoba lagi sendiri: " + err.Error())
						}
					}
					if siap && (s.Jenis != lama.Jenis || s.Bun != lama.Bun || s.PHP != lama.PHP || s.Kompilasi != lama.Kompilasi || s.Jalankan != lama.Jalankan) {
						return p.pasangApp(ctx, s, lapor)
					}
					if siap && k[nama].Keadaan != "berhenti" {
						return p.jalankanApp(ctx, s, lapor)
					}
					return beres("Setelan %s disimpan", nama), p.mesin.Atur(ctx, *s)
				})
			}},
		{ID: "aplikasi_pasang", Judul: "Pasang kode aplikasi", Metode: "POST", Jalur: "/aplikasi/{nama}/pasang", Izin: IzinKelola, Param: []Param{nama,
			{Nama: "ambil", Jenis: "boolean", Ket: "Ambil dulu kode terbaru dari GitHub, kalau aplikasinya memakai GitHub", Bawaan: true}},
			Ket: "Memasang paket, menjalankan skrip build kalau ada, lalu menyalakan ulang aplikasi. Panggil ini setelah mengubah kode. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				s, err := p.spekApp(a.S("nama"))
				if err != nil {
					return nil, err
				}
				return p.tugasApp("Memasang aplikasi "+s.Nama, s.Nama, nil, func(ctx context.Context, lapor func(string)) (any, error) {
					if s.GitHub != "" && a.B("ambil") {
						if err := p.tandaiAmbil(s.Nama); err != nil {
							return nil, err
						}
					}
					return p.pasangApp(ctx, s, lapor)
				})
			}},
		{ID: "aplikasi_aksi", Judul: "Nyalakan atau hentikan aplikasi", Metode: "POST", Jalur: "/aplikasi/{nama}/aksi", Izin: IzinKelola,
			Param: []Param{nama, {Nama: "aksi", Jenis: "string", Ket: "mulai, henti, atau ulang (mulai ulang)", Wajib: true, Pilihan: []string{"mulai", "henti", "ulang"}}},
			Ket:   "Menyalakan, menghentikan, atau memulai ulang aplikasi. Kalau aplikasinya langsung berhenti lagi, log terakhirnya ikut ditampilkan.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				s, err := p.spekApp(a.S("nama"))
				if err != nil {
					return nil, err
				}
				lepas, err := p.pesanApp(s.Nama)
				if err != nil {
					return nil, err
				}
				defer lepas()
				if a.S("aksi") != "henti" && !p.hasilApp(s.Nama).terpasang() {
					return nil, galat(409, "kode aplikasi %s belum dipasang", s.Nama)
				}
				if err := p.mesin.Aksi(ctx, s.Nama, a.S("aksi")); err != nil {
					return nil, err
				}
				if a.S("aksi") == "henti" {
					return beres("Aplikasi %s sudah dihentikan", s.Nama), nil
				}
				return p.tungguApp(ctx, s)
			}},
		{ID: "aplikasi_log", Judul: "Log aplikasi", Metode: "GET", Jalur: "/aplikasi/{nama}/log", Izin: IzinBaca, Param: []Param{nama,
			{Nama: "bagian", Jenis: "string", Ket: "jalan: keluaran aplikasi. pasang: catatan pemasangan terakhir", Pilihan: []string{"jalan", "pasang"}, Bawaan: "jalan"},
			{Nama: "baris", Jenis: "integer", Ket: "Jumlah baris terakhir", Min: 1, Maks: 2000, Bawaan: 200}},
			Ket: "Keluaran terakhir aplikasi, atau catatan pemasangannya.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				s, err := p.spekApp(a.S("nama"))
				if err != nil {
					return nil, err
				}
				if a.S("bagian") == "jalan" {
					l, err := p.mesin.Log(ctx, s.Nama, a.I("baris"))
					return map[string]any{"log": l}, err
				}
				l, err := p.catatanApp(s.Nama, berkasCatatan, a.I("baris"))
				return map[string]any{"log": l}, err
			}},
		{ID: "aplikasi_berkas", Judul: "Daftar berkas aplikasi", Metode: "GET", Jalur: "/aplikasi/{nama}/berkas", Izin: IzinBaca, Param: []Param{nama},
			Ket: "Berkas di folder aplikasi, tanpa node_modules, vendor buatan Composer, dan .next.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				if _, err := p.spekApp(a.S("nama")); err != nil {
					return nil, err
				}
				l, lebih, err := p.isiFolderApp(a.S("nama"))
				return map[string]any{"folder": FolderAplikasi + "/" + a.S("nama"), "berkas": l, "terpotong": lebih}, err
			}},
		{ID: "aplikasi_baca", Judul: "Baca berkas aplikasi", Metode: "GET", Jalur: "/aplikasi/{nama}/berkas/isi", Izin: IzinKelola, Param: []Param{nama, jalur},
			Ket: "Isi satu berkas teks aplikasi, paling besar 512 KB.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				j, err := cekJalur(a.S("jalur"))
				if err != nil {
					return nil, err
				}
				if _, err := p.spekApp(a.S("nama")); err != nil {
					return nil, err
				}
				isi, err := p.bacaBerkasApp(a.S("nama"), j, maksIsiBerkas)
				return map[string]any{"jalur": j, "isi": isi}, err
			}},
		{ID: "aplikasi_tulis", Judul: "Tulis berkas aplikasi", Metode: "PUT", Jalur: "/aplikasi/{nama}/berkas/isi", Izin: IzinKelola,
			Param: []Param{nama, jalur, {Nama: "isi", Jenis: "teks", Ket: "Seluruh isi berkas, menggantikan yang lama", Wajib: true, Maks: maksIsiBerkas, Rahasia: true}},
			Ket:   "Membuat atau mengganti satu berkas teks di folder aplikasi. Setelah selesai mengubah kode, panggil aplikasi_pasang supaya dipakai.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				j, err := cekJalur(a.S("jalur"))
				if err != nil {
					return nil, err
				}
				if _, err := p.spekApp(a.S("nama")); err != nil {
					return nil, err
				}
				if err := p.buatFolderApp(a.S("nama")); err != nil {
					return nil, err
				}
				return beres("Berkas %s disimpan", j), p.tulisBerkasApp(a.S("nama"), j, []byte(a.S("isi")))
			}},
		{ID: "aplikasi_hapus", Judul: "Hapus aplikasi", Metode: "DELETE", Jalur: "/aplikasi/{nama}", Izin: IzinPenuh, Param: []Param{nama,
			{Nama: "hapus_berkas", Jenis: "boolean", Ket: "true: folder kode dan datanya ikut dihapus selamanya. false: foldernya dibiarkan", Bawaan: false}},
			Ket: "Menghentikan dan menghapus aplikasi beserta alamat publiknya. Rekap statistiknya ikut dihapus. Foldernya tetap ada kecuali diminta ikut dihapus. Database tidak ikut dihapus.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				s, err := p.spekApp(a.S("nama"))
				if err != nil {
					return nil, err
				}
				lepas, err := p.pesanApp(s.Nama)
				if err != nil {
					return nil, err
				}
				defer lepas()
				if err := p.lepasTujuan(ctx, "aplikasi", s.Nama); err != nil {
					return nil, err
				}
				if err := p.mesin.Lepas(ctx, s.Nama); err != nil {
					return nil, err
				}
				if err := os.Remove(p.berkasSpek(s.Nama)); err != nil {
					return nil, err
				}
				lupa := p.lalin.lupakan(s.Nama) // galatnya dilaporkan paling akhir, supaya foldernya tetap diurus
				r, err := os.OpenRoot(p.folderApp)
				if err != nil {
					return nil, err
				}
				defer r.Close()
				if a.B("hapus_berkas") {
					return beres("Aplikasi %s dan foldernya dihapus", s.Nama), errorPertama(r.RemoveAll(s.Nama), lupa)
				}
				// Tanpa hasil pemasangan, folder yang dipakai lagi nanti akan dipasang dari awal.
				_ = r.Remove(s.Nama + "/" + berkasHasil)
				return beres("Aplikasi %s dihapus. Foldernya masih ada di %s/%s", s.Nama, FolderAplikasi, s.Nama), lupa
			}},
	}
}

func (p *Panel) tandaiAmbil(nama string) error {
	r, err := p.akarApp(nama)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := r.MkdirAll(folderKerja, 0o775); err != nil {
		return err
	}
	return tulisBaru(r, tandaAmbil, nil)
}

// unggahApp menerima arsip .zip atau .tar.gz dari browser atau API, lalu memasangnya.
func (p *Panel) unggahApp(nama string) func(http.ResponseWriter, *http.Request) error {
	return func(w http.ResponseWriter, r *http.Request) error {
		o, err := p.siapa(r, "api")
		if err != nil {
			return err
		}
		if o.Izin < IzinKelola {
			return galat(403, "mengunggah kode butuh izin kelola")
		}
		if err := errorPertama(o.bolehOp("aplikasi_unggah"), p.butuhModul("aplikasi")); err != nil {
			return err
		}
		s, err := p.spekApp(nama)
		if err != nil {
			return err
		}
		if err := p.buatFolderApp(nama); err != nil {
			return err
		}
		ukuran, err := p.simpanArsipApp(nama, http.MaxBytesReader(w, r.Body, maksUnggahanApp))
		c := Catatan{Pelaku: o.Nama, Lewat: o.Lewat, IP: o.IP, Aksi: "Unggah kode aplikasi", Isian: fmt.Sprintf("nama: %s · %d KB", nama, ukuran>>10)}
		if err != nil {
			p.catat(c, err)
			return err
		}
		t, err := p.tugasApp("Memasang aplikasi "+nama, nama, nil, func(ctx context.Context, lapor func(string)) (any, error) {
			h, err := p.pasangApp(ctx, s, lapor)
			p.catat(c, err)
			return h, err
		})
		if err != nil {
			return err
		}
		tulisJSON(w, http.StatusAccepted, t)
		return nil
	}
}

func (p *Panel) simpanArsipApp(nama string, isi io.Reader) (int64, error) {
	r, err := p.akarApp(nama)
	if err != nil {
		return 0, err
	}
	defer r.Close()
	s := berkasUnggahan + "-" + sandiAcak(6)
	defer r.Remove(s)
	f, err := r.OpenFile(s, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o664)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(f, isi)
	if e := f.Close(); err == nil {
		err = e
	}
	if x := (*http.MaxBytesError)(nil); errors.As(err, &x) {
		return n, galat(413, "arsipnya lebih dari %d MB", maksUnggahanApp>>20)
	}
	if err != nil {
		return n, galat(400, "unggahan terputus: %v", err)
	}
	if n < 4 {
		return n, galat(400, "arsipnya kosong")
	}
	return n, r.Rename(s, berkasUnggahan)
}

// periksaApp melaporkan aplikasi yang gagal.
func (p *Panel) periksaApp(ctx context.Context, tambah func(tingkat, bagian, saran, judul string, a ...any)) {
	l, err := p.daftarApp(ctx)
	if err != nil {
		return
	}
	sort.Slice(l, func(i, j int) bool { return l[i].Nama < l[j].Nama })
	for _, a := range l {
		switch {
		case a.Keadaan != "gagal" || a.Sibuk:
		case a.Kehabisan:
			tambah("bahaya", "aplikasi", "Naikkan batas memorinya, atau cari bagian yang menyimpan terlalu banyak data di memori.", "Aplikasi %s kehabisan memori", a.Nama)
		case a.Ulang > 1:
			tambah("bahaya", "aplikasi", "Buka log-nya untuk melihat penyebab.", "Aplikasi %s terus berhenti sendiri, sudah dicoba lagi %d kali", a.Nama, a.Ulang)
		default:
			tambah("bahaya", "aplikasi", "Buka log-nya untuk melihat penyebab.", "Aplikasi %s berhenti sendiri (kode %d)", a.Nama, a.KodeKeluar)
		}
	}
}
