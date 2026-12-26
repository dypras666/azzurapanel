package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math"
	"math/rand"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Mode demo berisi data contoh di memori, supaya tampilan bisa dicoba di PC tanpa menyentuh STB.
type demo struct {
	mu     sync.Mutex
	mulai  time.Time
	wadah  []*Container
	rinci  map[string]SpekContainer
	image  []Image
	db     map[string][]DB // menurut nama server
	maria  map[string]KeadaanMaria
	versi  map[string]string        // versi lengkap tiap server MariaDB
	binlog map[string]bool          // server MariaDB yang perubahannya dicatat untuk replika
	ikut   map[string]SumberReplika // replika MariaDB beserta server utamanya
	app    map[string]KeadaanApp
	unit   []Layanan
	data   string // folder data panel
	zona   string
	utama  bool // replika PostgreSQL demo sudah dijadikan server utama
}

// alatDemo menyiapkan seluruh tiruan mode demo, termasuk npm, Cloudflare, dan Let's Encrypt tiruan.
func alatDemo(folder string) (alat, error) {
	err := registriDemo()
	if err != nil {
		return alat{}, err
	}
	if alamatCloudflare, alamatACME, err = cloudflareDemo(); err != nil {
		return alat{}, err
	}
	alamatPlugin = "" // katalog bawaan saja
	return buatDemo().alat(folder), nil
}

func (d *demo) alat(folder string) alat {
	d.data = folder
	return alat{sistem: d, wadah: wadahDemo{d}, maria: mariaDemo{d}, mesin: mesinDemo{d}, tunnel: &tunnelDemo{mulai: map[bool]time.Time{}, tanya: map[string]time.Time{}}, folderApp: filepath.Join(folder, "contoh-aplikasi"), folderBun: filepath.Join(folder, "contoh-bun"), folderNext: filepath.Join(folder, "contoh-next"), folderGo: filepath.Join(folder, "contoh-go"), folderPHP: filepath.Join(folder, "contoh-php"),
		mesinPlugin:  &pluginDemo{mati: map[string]bool{}, belum: map[string]bool{}, catatan: map[string]string{}},
		folderPlugin: filepath.Join(folder, "contoh-plugin"), folderSkrip: filepath.Join(folder, "contoh-skrip"), shell: bukaShellDemo,
		folderLokasi: filepath.Join(folder, "contoh-penyimpanan"), simpananLuar: &lokasiDemo{folder: filepath.Join(folder, "contoh-penyimpanan")}}
}

const (
	mb     = 1 << 20
	ipDemo = "192.168.1.50"
)

func buatDemo() *demo {
	kini := time.Now()
	lalu := func(j float64) time.Time { return kini.Add(-time.Duration(j * float64(time.Hour))) }
	d := &demo{mulai: lalu(75.4), rinci: map[string]SpekContainer{}, app: map[string]KeadaanApp{},
		maria: map[string]KeadaanMaria{serverUtama: {"jalan", 136 * mb, 0.6}}, versi: map[string]string{serverUtama: "11.8.9"}, binlog: map[string]bool{}, ikut: map[string]SumberReplika{}}
	d.wadah = []*Container{
		{ID: "3f1c0a9be7d2", Nama: "adminer", Image: "docker.io/library/adminer:latest", Keadaan: "berhenti", Port: []string{"8081:8080/tcp"}, Dibuat: lalu(70)},
		{ID: "a94d7be01c33", Nama: "pantau", Image: "docker.io/louislam/uptime-kuma:1", Keadaan: "jalan", Port: []string{"3001:3001/tcp"}, Dibuat: lalu(74), Mulai: lalu(74), Memori: 118 * mb, CPU: 1.4, PakaiProgram: PakaiProgram{256 * mb, 12, 96 * mb, 310 * mb, 84 * mb, 41 * mb, true, true}},
		{ID: "c02e55f6a871", Nama: "redis", Image: "docker.io/library/redis:7-alpine", Keadaan: "jalan", Port: []string{}, Dibuat: lalu(52), Mulai: lalu(30), Memori: 9 * mb, CPU: 0.3, PakaiProgram: PakaiProgram{64 * mb, 6, 14 * mb, 22 * mb, 3 * mb, 5 * mb, true, true}},
		{ID: "77b8e1d4f09a", Nama: "situs", Image: "docker.io/library/nginx:alpine", Keadaan: "jalan", Port: []string{"8080:80/tcp"}, Dibuat: lalu(73), Mulai: lalu(73), Memori: 7 * mb, CPU: 0.1, PakaiProgram: PakaiProgram{64 * mb, 5, 18 * mb, 1 * mb, 26 * mb, 412 * mb, true, true}},
		{ID: "e6a3920c5b1d", Nama: "sinkron-stok", Image: "ghcr.io/contoh/sinkron-stok:1.4", Keadaan: "gagal", KodeKeluar: 1, Port: []string{}, Dibuat: lalu(20), Mulai: lalu(20)},
	}
	d.rinci["pantau"] = SpekContainer{Volume: []string{"pantau-data:/app/data"}, Env: map[string]string{"TZ": "Asia/Jakarta"}, MemoriMB: 256, Otomatis: true}
	d.rinci["situs"] = SpekContainer{Volume: []string{"/srv/situs:/usr/share/nginx/html:ro"}, MemoriMB: 64, Otomatis: true}
	d.rinci["redis"] = SpekContainer{Volume: []string{"redis-data:/data"}, MemoriMB: 64, Otomatis: true, Perintah: []string{"redis-server", "--save", "300", "1"}}
	d.rinci["sinkron-stok"] = SpekContainer{Env: map[string]string{"DB_HOST": "host.containers.internal", "DB_PASSWORD": "(disembunyikan)"}, MemoriMB: 128}
	d.image = []Image{
		{ID: "1f9d3a02bb10", Nama: []string{"docker.io/library/adminer:latest"}, Ukuran: 118 * mb, Dibuat: lalu(400)},
		{ID: "8e21c7fa9034", Nama: []string{"docker.io/library/nginx:alpine"}, Ukuran: 52 * mb, Dibuat: lalu(300)},
		{ID: "c5b0de41a7f6", Nama: []string{"docker.io/library/redis:7-alpine"}, Ukuran: 41 * mb, Dibuat: lalu(500)},
		{ID: "40aa61e8d5c9", Nama: []string{"docker.io/library/python:3.13-slim"}, Ukuran: 134 * mb, Dibuat: lalu(900)},
		{ID: "b7731e0f42cd", Nama: []string{"docker.io/louislam/uptime-kuma:1"}, Ukuran: 412 * mb, Dibuat: lalu(800)},
		{ID: "d9034bc18e57", Nama: []string{"ghcr.io/contoh/sinkron-stok:1.4"}, Ukuran: 88 * mb, Dibuat: lalu(21)},
	}
	d.db = map[string][]DB{serverUtama: {
		{Nama: "blog", Ukuran: 18 * mb, Tabel: 12, Pengguna: []PenggunaDB{{"blog", true}}},
		{Nama: "stok_gudang", Ukuran: 236 * mb, Tabel: 41, Pengguna: []PenggunaDB{{"laporan", true}, {"stok_gudang", true}}},
		{Nama: "uji_coba", Ukuran: 16 << 10, Tabel: 0, Pengguna: []PenggunaDB{{"uji_coba", false}}},
	}}
	for _, u := range layananUtama {
		l := Layanan{Unit: u.unit, Nama: u.nama, Ket: u.nama, Keadaan: "jalan", Rinci: "running", Otomatis: true, BolehHenti: !janganHenti[u.unit]}
		switch u.unit {
		case "mariadb.service":
			l.Ket, l.Memori = "MariaDB 11.8 database server", 148*mb
		case "azzurapanel.service":
			l.Memori = 11 * mb
		case "podman.socket":
			l.Rinci = "listening"
		case "podman-restart.service":
			l.Keadaan, l.Rinci = "jalan", "exited"
		case "ssh.service":
			l.Memori = 5 * mb
		}
		d.unit = append(d.unit, l)
	}
	return d
}

func gelombang(t time.Time, dasar, tinggi float64) float64 {
	x := float64(t.Unix())
	v := dasar + tinggi*(0.5*math.Sin(x/310)+0.3*math.Sin(x/97+1)+0.2*math.Sin(x/23+2))
	if int64(x)%1700 < 90 {
		v += tinggi * 2.2
	}
	return math.Max(0.5, v)
}

func ringkasanDemo(t, mulai time.Time) *Ringkasan {
	cpu, ram := bulat1(math.Min(100, gelombang(t, 14, 9))), uint64(float64(1774)*(0.46+0.03*math.Sin(float64(t.Unix())/800)))
	r := &Ringkasan{Host: "azzura", Model: "Amlogic Meson GXL (S905X) P212 Development Board", OS: "Armbian 26.11 (Debian 13 trixie)", Kernel: "6.18.68-current-meson64", Nyala: int64(t.Sub(mulai).Seconds()), Waktu: t}
	r.CPU = CPU{Persen: cpu, Inti: 4, Beban: [3]float64{0.42, 0.38, 0.31}, MHz: 1512, Suhu: bulat1(51 + cpu/8), Nama: "Cortex-A53", Arsi: "arm64"}
	r.RAM, r.Swap = hitungPakai(1774*mb, ram*mb), hitungPakai(887*mb, 64*mb)
	r.Disk = []Disk{{Tempat: "/", Alat: "/dev/mmcblk1p2", Jenis: "ext4", Pakai: hitungPakai(28900*mb, 7350*mb)}}
	r.Jaringan = []Jaringan{{Nama: "eth0", Alamat: []string{ipDemo}, Turun: math.Round(gelombang(t, 42000, 38000)), Naik: math.Round(gelombang(t.Add(time.Minute), 18000, 15000))}}
	return r
}

// isiDemo menambah grafik, aplikasi, dan server MariaDB kedua sebagai contoh.
func (p *Panel) isiDemo() error {
	kini, d := time.Now(), p.sistem.(*demo)
	for t := kini.Add(-26 * time.Hour); t.Before(kini); t = t.Add(jedaTitik) {
		p.grafik.Tambah(ringkasanDemo(t, d.mulai))
	}
	d.maria["lama"], d.versi["lama"] = KeadaanMaria{"jalan", 94 * mb, 0.2}, "10.11.16"
	d.db["lama"] = []DB{{Nama: "toko_lama", Ukuran: 41 * mb, Tabel: 27, Pengguna: []PenggunaDB{{"toko_lama", true}}}}
	if _, err := p.spekMaria("lama"); err != nil {
		if err := p.simpan.Ubah(func(x *Data) error {
			x.MariaDB = append(x.MariaDB, SpekMaria{Nama: "lama", Seri: "10.11", Port: 3307, MemoriMB: 64, Dibuat: kini.Add(-60 * time.Hour)})
			return nil
		}); err != nil {
			return err
		}
	}
	for _, x := range []struct {
		SpekAplikasi
		contoh string
		k      KeadaanApp
	}{
		{SpekAplikasi{Nama: "api-kasir", Bun: "1.5.0", Port: 3000, MemoriMB: 256, Otomatis: true, Env: map[string]string{"DATABASE_URL": "mysql://api_kasir:contoh-saja@127.0.0.1:3306/api_kasir"}}, "api-mariadb", KeadaanApp{Keadaan: "jalan", Mulai: kini.Add(-50 * time.Hour), Memori: 34 * mb, CPU: 0.7, PakaiProgram: PakaiProgram{256 * mb, 11, 42 * mb, 5 * mb, 68 * mb, 190 * mb, true, true}}},
		{SpekAplikasi{Nama: "bot-pesan", Bun: "1.4.5", MemoriMB: 128, Otomatis: true, Env: map[string]string{"BOT_TOKEN": "contoh-saja"}}, "api-sqlite", KeadaanApp{Keadaan: "gagal", KodeKeluar: 1}},
		{SpekAplikasi{Nama: "catatan", Bun: "1.5.0", Port: 3002, MemoriMB: 128, Otomatis: true, Kompilasi: true}, "api-sqlite", KeadaanApp{Keadaan: "jalan", Mulai: kini.Add(-6 * time.Hour), Memori: 23 * mb, CPU: 0.2, PakaiProgram: PakaiProgram{128 * mb, 9, 31 * mb, 2 * mb, 0, 0, true, false}}},
		{SpekAplikasi{Nama: "portal-berita", Jenis: appNext, Port: 3003, MemoriMB: memoriNext, Otomatis: true, Env: map[string]string{"ALAMAT_API": "http://127.0.0.1:3000"}}, "", KeadaanApp{Keadaan: "jalan", Mulai: kini.Add(-20 * time.Hour), Memori: 103 * mb, CPU: 1.9, PakaiProgram: PakaiProgram{memoriNext * mb, 24, 118 * mb, 36 * mb, 214 * mb, 1310 * mb, true, true}}},
		{SpekAplikasi{Nama: "stok-gudang", Jenis: appGo, Port: 3004, MemoriMB: memoriGo, Otomatis: true, Env: map[string]string{}}, "", KeadaanApp{Keadaan: "jalan", Mulai: kini.Add(-9 * time.Hour), Memori: 9 * mb, CPU: 0.1, PakaiProgram: PakaiProgram{memoriGo * mb, 7, 6 * mb, 1 * mb, 12 * mb, 88 * mb, true, true}}},
		{SpekAplikasi{Nama: "kasir-toko", Jenis: appPHP, PHP: phpBawaan, Pekerja: pekerjaPHP, Port: 3005, MemoriMB: memoriApp, Otomatis: true, Env: map[string]string{"APP_KEY": "contoh-saja", "TZ": "Asia/Jakarta"}}, "", KeadaanApp{Keadaan: "jalan", Mulai: kini.Add(-31 * time.Hour), Memori: 38 * mb, CPU: 1.1, PakaiProgram: PakaiProgram{memoriApp * mb, 12, 46 * mb, 9 * mb, 52 * mb, 240 * mb, true, true}}},
	} {
		s := x.SpekAplikasi
		d.app[s.Nama] = x.k
		if _, err := p.spekApp(s.Nama); err == nil {
			continue
		}
		s.Dibuat = kini.Add(-70 * time.Hour)
		err := p.buatFolderApp(s.Nama)
		switch s.Jenis {
		case appNext:
			err = errorPertama(err, p.pasangNext(contextLatar, func(string) {}), p.tulisBerkasApp(s.Nama, berkasUnggahan, tarDemo(situsNextDemo("kX3fT9wQbL2v"))))
		case appGo:
			err = errorPertama(err, p.pasangGo(contextLatar, func(string) {}), p.tulisBerkasApp(s.Nama, "go.mod", []byte("module stok-gudang\n\ngo 1.27\n")), p.tulisBerkasApp(s.Nama, "main.go", []byte("package main\n\nfunc main() {}\n")))
		case appPHP:
			err = errorPertama(err, p.pasangPHP(contextLatar, s.PHP, func(string) {}), p.tulisBerkasApp(s.Nama, berkasUnggahan, tarDemo(situsPHPDemo)), p.tulisBerkasApp(s.Nama, berkasPerintah, []byte("$ php artisan migrate --force\n"+migrasiDemo)))
		default:
			err = errorPertama(err, p.pasangBun(contextLatar, s.Bun, func(string) {}), p.tulisContoh(s.Nama, x.contoh))
		}
		if err := errorPertama(err, p.simpanSpek(&s), mesinDemo{d}.Siapkan(contextLatar, s.Nama, s.Jenis)); err != nil {
			return err
		}
	}
	return p.lalin.isiDemo("api-kasir", kini)
}

// situsPHPDemo adalah isi arsip proyek Laravel kecil. Folder vendor tidak ikut, seperti kode yang diambil dari GitHub.
var situsPHPDemo = map[string]string{
	"artisan":           "#!/usr/bin/env php\n<?php\nrequire __DIR__ . '/vendor/autoload.php';\nexit((require __DIR__ . '/bootstrap/app.php')->handleCommand(new Symfony\\Component\\Console\\Input\\ArgvInput));\n",
	"bootstrap/app.php": "<?php\nreturn Illuminate\\Foundation\\Application::configure(dirname(__DIR__))->withRouting(web: __DIR__ . '/../routes/web.php')->create();\n",
	"composer.json":     "{\n    \"name\": \"toko/kasir\",\n    \"require\": {\n        \"php\": \"^8.3\",\n        \"laravel/framework\": \"^13.0\"\n    }\n}\n",
	"composer.lock":     "{\n    \"packages\": [\n        {\"name\": \"laravel/framework\", \"version\": \"v13.2.0\"},\n        {\"name\": \"monolog/monolog\", \"version\": \"3.10.0\"}\n    ]\n}\n",
	"database/migrations/2026_03_02_080000_buat_tabel_barang.php": "<?php\nuse Illuminate\\Database\\Migrations\\Migration;\nuse Illuminate\\Support\\Facades\\Schema;\n\nreturn new class extends Migration {\n    public function up(): void\n    {\n        Schema::create('barang', fn ($t) => $t->id());\n    }\n};\n",
	"public/index.php": "<?php\nrequire dirname(__DIR__) . '/vendor/autoload.php';\n(require dirname(__DIR__) . '/bootstrap/app.php')->handleRequest(Illuminate\\Http\\Request::capture());\n",
	"public/gaya.css":  "body{margin:0}\n",
	"routes/web.php":   "<?php\nRoute::view('/', 'kasir');\n",
}

// migrasiDemo adalah keluaran php artisan migrate untuk proyek itu.
const migrasiDemo = `
   INFO  Running migrations.

  2026_03_02_080000_buat_tabel_barang ................... 38.12ms DONE

Selesai dalam 2 detik
`

// composerDemo meniru Composer: pustakanya cukup satu berkas.
func composerDemo(ctx context.Context, folder string, f io.Writer) func(arg ...string) error {
	return func(arg ...string) error {
		if arg[0] != "install" {
			_, err := fmt.Fprintln(f, "Generating optimized autoload files")
			return err
		}
		var x struct {
			Packages []struct{ Name, Version string }
		}
		kunci := filepath.Join(folder, "composer.lock")
		if b, err := os.ReadFile(kunci); err != nil {
			fmt.Fprintln(f, "No composer.lock file present. Updating dependencies to latest instead of installing from lock file.")
			if err := os.WriteFile(kunci, []byte("{}"), 0o644); err != nil {
				return err
			}
		} else if err := json.Unmarshal(b, &x); err != nil {
			return err
		}
		fmt.Fprintf(f, "Package operations: %d installs, 0 updates, 0 removals\n", len(x.Packages))
		for _, p := range x.Packages {
			jeda(ctx, 700)
			fmt.Fprintf(f, "  - Installing %s (%s): Extracting archive\n", p.Name, p.Version)
		}
		fmt.Fprintln(f, "Generating optimized autoload files")
		muat := filepath.Join(folder, filepath.FromSlash(berkasMuat))
		return errorPertama(os.MkdirAll(filepath.Dir(muat), 0o755), os.WriteFile(muat, []byte("<?php\n"), 0o644))
	}
}

// situsNextDemo adalah isi arsip yang dibuat dari folder proyek Next.js, seperti petunjuk di halaman Aplikasi.
func situsNextDemo(build string) map[string]string {
	s, sharp := ".next/standalone/", paketSharp()
	return map[string]string{
		s + "server.js": "// dibuat oleh next build\n", s + "package.json": `{"name":"portal-berita","private":true}`,
		s + ".next/BUILD_ID": build, s + ".next/required-server-files.json": `{"config":{"output":"standalone"}}`,
		s + "node_modules/next/package.json":  `{"name":"next","version":"16.1.1"}`,
		s + "node_modules/sharp/package.json": `{"name":"sharp","version":"0.34.5","optionalDependencies":{"` + sharp[0] + `":"1.2.4","` + sharp[1] + `":"0.34.5"}}`,
		".next/static/" + build + "/app.css":  "body{margin:0}\n", "public/robots.txt": "User-agent: *\nAllow: /\n",
	}
}

var contextLatar = context.Background()

// cepatDemo menghapus jeda buatan saat uji otomatis.
var cepatDemo bool

func jeda(ctx context.Context, ms int) {
	if cepatDemo {
		return
	}
	tidur(ctx, time.Duration(ms+rand.Intn(ms/2+1))*time.Millisecond)
}

func (d *demo) Ringkasan(context.Context) (*Ringkasan, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	r := ringkasanDemo(time.Now(), d.mulai)
	if r.Zona = "Asia/Jakarta"; d.zona != "" {
		r.Zona = d.zona
	}
	if l, err := time.LoadLocation(r.Zona); err == nil {
		r.Waktu = r.Waktu.In(l)
	}
	return r, nil
}
func (d *demo) Zona() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.zona != "" {
		return d.zona
	}
	return "Asia/Jakarta"
}

func (d *demo) AturZona(_ context.Context, zona string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.zona = zona
	return nil
}

func (d *demo) Daya(context.Context, string) error {
	return galat(409, "mode demo tidak mematikan apa pun")
}

func (d *demo) Layanan(ctx context.Context) ([]Layanan, error) {
	jeda(ctx, 40)
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]Layanan{}, d.unit...), nil
}

func (d *demo) AksiLayanan(ctx context.Context, unit, aksi string) error {
	jeda(ctx, 300)
	d.mu.Lock()
	defer d.mu.Unlock()
	for i := range d.unit {
		if u := &d.unit[i]; u.Unit == unit {
			if aksi == "henti" && !u.BolehHenti {
				return galat(409, "%s tidak boleh dihentikan dari panel karena akan memutus akses ke STB", unit)
			}
			if u.Keadaan, u.Rinci = "jalan", "running"; aksi == "henti" {
				u.Keadaan, u.Rinci, u.Memori = "mati", "dead", 0
			}
			if unit == unitMaria {
				d.nyalakanMaria(serverUtama, aksi)
			}
			return nil
		}
	}
	return galat(404, "layanan %s tidak ada di daftar panel", unit)
}

func (d *demo) LogLayanan(ctx context.Context, unit string, baris int) (string, error) {
	return logDemo(strings.TrimSuffix(unit, ".service"), baris), nil
}

func logDemo(nama string, baris int) string {
	var s strings.Builder
	kini := time.Now()
	for i := 14; i >= 0; i-- {
		fmt.Fprintf(&s, "%s %s: contoh catatan ke-%d, semua berjalan normal\n", kini.Add(-time.Duration(i*37)*time.Second).Format("2006-01-02T15:04:05-07:00"), nama, 15-i)
	}
	return s.String()
}

type wadahDemo struct{ *demo }

func (d wadahDemo) cari(id string) (*Container, error) {
	for _, c := range d.wadah {
		if c.Nama == id || c.ID == id {
			return c, nil
		}
	}
	return nil, galat(404, "Podman: container %s tidak ada", id)
}

func (d wadahDemo) Daftar(ctx context.Context) ([]Container, error) {
	jeda(ctx, 30)
	d.mu.Lock()
	defer d.mu.Unlock()
	out := []Container{}
	for _, c := range d.wadah {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Nama < out[j].Nama })
	return out, nil
}

func (d wadahDemo) Lihat(_ context.Context, id string) (*RinciContainer, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	c, err := d.cari(id)
	if err != nil {
		return nil, err
	}
	s := d.rinci[c.Nama]
	r := &RinciContainer{ID: c.ID, Nama: c.Nama, Image: c.Image, Keadaan: c.Keadaan, KodeKeluar: c.KodeKeluar, Mulai: c.Mulai.Format(time.RFC3339), Otomatis: s.Otomatis, MemoriMaks: int64(s.MemoriMB) * mb, Perintah: s.Perintah, Env: s.Env, Volume: s.Volume}
	if r.Env == nil {
		r.Env = map[string]string{}
	}
	if c.Keadaan == "jalan" {
		r.IP = "10.88.0.4"
	}
	return r, nil
}

func (d wadahDemo) Aksi(ctx context.Context, id, aksi string) error {
	jeda(ctx, 400)
	d.mu.Lock()
	defer d.mu.Unlock()
	c, err := d.cari(id)
	if err != nil {
		return err
	}
	if aksi == "henti" {
		c.Keadaan, c.Memori, c.CPU, c.PakaiProgram = "berhenti", 0, 0, PakaiProgram{}
	} else {
		c.Keadaan, c.KodeKeluar, c.Mulai, c.Memori, c.CPU = "jalan", 0, time.Now(), 24*mb, 0.8
		c.PakaiProgram = PakaiProgram{MemoriMaks: uint64(d.rinci[c.Nama].MemoriMB) * mb, Proses: 4, DiskBaca: 6 * mb, DiskAda: true, JaringanAda: true}
	}
	return nil
}

func (d wadahDemo) Hapus(ctx context.Context, id string) error {
	jeda(ctx, 300)
	d.mu.Lock()
	defer d.mu.Unlock()
	c, err := d.cari(id)
	if err != nil {
		return err
	}
	sisa := []*Container{}
	for _, x := range d.wadah {
		if x != c {
			sisa = append(sisa, x)
		}
	}
	d.wadah = sisa
	return nil
}

func (d wadahDemo) Log(_ context.Context, id string, baris int) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	c, err := d.cari(id)
	if err != nil {
		return "", err
	}
	s := logDemo(c.Nama, baris)
	if c.Keadaan == "gagal" {
		s += time.Now().Format("2006-01-02T15:04:05-07:00") + " galat: tidak bisa terhubung ke host.containers.internal:3306 (access denied)\n"
	}
	return s, nil
}

func (d wadahDemo) Buat(ctx context.Context, s SpekContainer, lapor func(string)) (*Container, error) {
	if err := d.TarikImage(ctx, s.Image, lapor); err != nil {
		return nil, err
	}
	lapor("Membuat container " + s.Nama)
	jeda(ctx, 500)
	c := &Container{ID: pendek(hashKunci(s.Nama + time.Now().String())), Nama: s.Nama, Image: imageLengkap(s.Image), Keadaan: "jalan", Dibuat: time.Now(), Mulai: time.Now(), Memori: 21 * mb, CPU: 2.1, Port: []string{},
		PakaiProgram: PakaiProgram{MemoriMaks: uint64(s.MemoriMB) * mb, Proses: 4, DiskBaca: 6 * mb, DiskAda: true, JaringanAda: true}}
	for _, q := range s.Port {
		if !strings.Contains(q, "/") {
			q += "/tcp"
		}
		c.Port = append(c.Port, q)
	}
	lapor("Menyalakan container")
	jeda(ctx, 400)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.wadah = append(d.wadah, c)
	d.rinci[s.Nama] = s
	return c, nil
}

// hitungImage dipanggil saat kunci sudah dipegang.
func (d wadahDemo) hitungImage() {
	for i := range d.image {
		x := &d.image[i]
		x.Dipakai = 0
		for _, c := range d.wadah {
			if len(x.Nama) > 0 && c.Image == x.Nama[0] {
				x.Dipakai++
			}
		}
	}
}

func (d wadahDemo) Image(context.Context) ([]Image, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.hitungImage()
	return append([]Image{}, d.image...), nil
}

func (d wadahDemo) TarikImage(ctx context.Context, ref string, lapor func(string)) error {
	ref = imageLengkap(ref)
	lapor("Mengunduh " + ref)
	for _, s := range []string{"Getting image source signatures", "Copying blob sha256:9fda8d8052c6", "Copying blob sha256:5ab1a40e4b5c", "Copying config sha256:066c9d2c", "Writing manifest to image destination"} {
		jeda(ctx, 450)
		lapor(s)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, x := range d.image {
		if len(x.Nama) > 0 && x.Nama[0] == ref {
			return nil
		}
	}
	d.image = append(d.image, Image{ID: pendek(hashKunci(ref)), Nama: []string{ref}, Ukuran: 63 * mb, Dibuat: time.Now()})
	return nil
}

func (d wadahDemo) HapusImage(ctx context.Context, ref string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.hitungImage()
	for i, x := range d.image {
		if x.ID == ref || (len(x.Nama) > 0 && x.Nama[0] == ref) {
			if x.Dipakai > 0 {
				return galat(409, "Podman: image masih dipakai container")
			}
			d.image = append(append([]Image{}, d.image[:i]...), d.image[i+1:]...)
			return nil
		}
	}
	return galat(404, "Podman: image %s tidak ada", ref)
}

func (d wadahDemo) BersihkanImage(context.Context) (int, int64, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.hitungImage()
	n, u, sisa := 0, int64(0), []Image{}
	for _, x := range d.image {
		if x.Dipakai == 0 {
			n, u = n+1, u+x.Ukuran
		} else {
			sisa = append(sisa, x)
		}
	}
	d.image = sisa
	return n, u, nil
}

func (d *demo) PortDengar() []int { return []int{22, 53} }
func (d *demo) IPRumah() string   { return ipDemo }

// nyalakanMaria dipanggil saat kunci sudah dipegang.
func (d *demo) nyalakanMaria(nama, aksi string) {
	if d.maria[nama] = (KeadaanMaria{"jalan", 94 * mb, 0.4}); aksi == "henti" {
		d.maria[nama] = KeadaanMaria{Keadaan: "berhenti"}
	}
}

type mariaDemo struct{ *demo }

func (d mariaDemo) Basis(nama string) Basisdata { return dbDemo{d.demo, nama} }

func (d mariaDemo) Seri(context.Context) []SeriMaria {
	return append([]SeriMaria{{Seri: "13.1"}}, seriCadangan...)
}

func (d mariaDemo) Keadaan(ctx context.Context, _ bool) (map[string]KeadaanMaria, error) {
	jeda(ctx, 30)
	d.mu.Lock()
	defer d.mu.Unlock()
	return maps.Clone(d.maria), nil
}

func (d mariaDemo) Pasang(ctx context.Context, s SpekMaria, lapor func(string)) error {
	for _, x := range []string{"Mengunduh " + imageMaria + s.Seri, "Copying blob sha256:9fda8d8052c6", "Writing manifest to image destination", "Membuat server " + s.Nama, "Menyiapkan data untuk pertama kali, sekitar satu menit"} {
		lapor(x)
		jeda(ctx, 700)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.nyalakanMaria(s.Nama, "mulai")
	d.versi[s.Nama] = s.Seri + ".9"
	return nil
}

func (d mariaDemo) Pindah(ctx context.Context, s SpekMaria, lapor func(string)) error {
	lapor("Membuat server " + s.Nama)
	d.mu.Lock()
	d.binlog[s.Nama] = s.Binlog
	d.mu.Unlock()
	return d.Aksi(ctx, s.Nama, "mulai")
}

func (d mariaDemo) Aksi(ctx context.Context, nama, aksi string) error {
	jeda(ctx, 500)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.nyalakanMaria(nama, aksi)
	return nil
}

func (d mariaDemo) Log(_ context.Context, nama string, baris int) (string, error) {
	return logDemo("mariadbd", baris), nil
}

func (d mariaDemo) Lepas(_ context.Context, nama string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.maria, nama)
	delete(d.versi, nama)
	delete(d.db, nama)
	delete(d.binlog, nama)
	delete(d.ikut, nama)
	return nil
}

func (d mariaDemo) SQL(ctx context.Context, nama string, q ...string) (*HasilSQL, error) {
	jeda(ctx, 30)
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := (dbDemo{d.demo, nama}).hidup(); err != nil {
		return nil, err
	}
	h := &HasilSQL{}
	for _, x := range q {
		h = &HasilSQL{}
		switch {
		case x == "SELECT @@log_bin":
			h = hasilDemo(nil, [][]string{{map[bool]string{true: "1", false: "0"}[d.binlog[nama]]}})
		case x == "SHOW SLAVE STATUS":
			if _, ada := d.ikut[nama]; ada {
				h = hasilDemo([]string{"Slave_IO_Running", "Slave_SQL_Running", "Seconds_Behind_Master"}, [][]string{{"Yes", "Yes", "0"}})
			}
		case x == "RESET SLAVE ALL":
			delete(d.ikut, nama)
		case strings.Contains(x, "PROCESSLIST"):
			b := [][]string{}
			for _, s := range d.ikut {
				if s.Dari == nama {
					b = append(b, []string{"127.0.0.1:40112", "Master has sent all binlog to slave; waiting for more updates"})
				}
			}
			h = hasilDemo(nil, b)
		}
	}
	return h, nil
}

func (d mariaDemo) BinlogUtama(ctx context.Context, nyala bool, lapor func(string)) error {
	lapor("Memulai ulang MariaDB")
	jeda(ctx, 900)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.binlog[serverUtama] = nyala
	return nil
}

func (d mariaDemo) Sumber(ctx context.Context, s SumberReplika) (InfoSumber, error) {
	jeda(ctx, 200)
	d.mu.Lock()
	defer d.mu.Unlock()
	if s.Dari == "" {
		return InfoSumber{Versi: "11.8.9"}, nil
	}
	i := InfoSumber{Versi: d.versi[s.Dari]}
	for _, x := range d.db[s.Dari] {
		i.DB = append(i.DB, x.Nama)
	}
	return i, nil
}

func (d mariaDemo) Salin(ctx context.Context, nama string, s SumberReplika, lapor func(string)) error {
	i, err := d.Sumber(ctx, s)
	if err != nil {
		return err
	}
	for _, x := range []string{"Menyalin pengguna database", fmt.Sprintf("Menyalin %d database", len(i.DB)), "Menyambungkan ke server utama"} {
		lapor(x)
		jeda(ctx, 600)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.db[nama], d.ikut[nama] = slices.Clone(d.db[s.Dari]), s
	return nil
}

type mesinDemo struct{ *demo }

func (d mesinDemo) Keadaan(ctx context.Context, nama []string) (map[string]KeadaanApp, error) {
	jeda(ctx, 40)
	d.mu.Lock()
	defer d.mu.Unlock()
	out := map[string]KeadaanApp{}
	for _, n := range nama {
		if out[n] = d.app[n]; out[n].Keadaan == "" {
			out[n] = KeadaanApp{Keadaan: "berhenti"}
		}
	}
	return out, nil
}

func (d mesinDemo) spek(nama string) (s SpekAplikasi, err error) {
	b, err := os.ReadFile(filepath.Join(d.data, "aplikasi", nama+".json"))
	if err == nil {
		err = json.Unmarshal(b, &s)
	}
	return s, err
}

// Siapkan meniru peluncur: membuka unggahan, lalu menulis catatan pemasangan dan hasilnya di folder aplikasi.
func (d mesinDemo) Siapkan(ctx context.Context, nama, _ string) error {
	folder := filepath.Join(d.data, "contoh-aplikasi", nama)
	s, err := d.spek(nama)
	if err != nil {
		return err
	}
	f, err := os.Create(filepath.Join(folder, filepath.FromSlash(berkasCatatan)))
	if err != nil {
		return err
	}
	defer f.Close()
	gagal := func(err error) error {
		fmt.Fprintln(f, "GAGAL:", err)
		return errPasang
	}
	if s.Jenis == appNext {
		h, err := siapkanNext(ctx, s, folder, func(x string, a ...any) { fmt.Fprintf(f, x+"\n", a...) })
		if err != nil {
			return gagal(err)
		}
		b, _ := json.Marshal(h)
		return os.WriteFile(filepath.Join(folder, filepath.FromSlash(berkasHasil)), b, 0o644)
	}
	ikut := vendorIkut(folder)
	if u := filepath.Join(folder, filepath.FromSlash(berkasUnggahan)); adaBerkas(os.DirFS(folder), berkasUnggahan) {
		fmt.Fprintln(f, "Membuka berkas unggahan")
		var susun susunan
		if s.Jenis == appGo {
			susun = susunGo(folder)
		}
		n, err := bukaArsip(u, folder, susun)
		_ = os.Remove(u)
		if err != nil {
			return gagal(err)
		}
		fmt.Fprintf(f, "%d berkas dibuka\n", n)
	}
	if tanda := filepath.Join(folder, filepath.FromSlash(tandaAmbil)); s.GitHub != "" && adaBerkas(os.DirFS(folder), tandaAmbil) {
		fmt.Fprintln(f, "Mengambil kode dari "+s.GitHub)
		jeda(ctx, 900)
		_ = os.Remove(tanda)
		isi := map[string]string{"index.ts": "console.log(\"contoh dari GitHub\");\n"}
		if s.Jenis == appPHP {
			isi = situsPHPDemo
		}
		if _, err := bukaTar(bytes.NewReader(tarDemo(isi)), "", folder, nil); err != nil {
			return err
		}
	}
	if s.Jenis == appGo {
		modul, err := folderModul(os.DirFS(folder))
		if err != nil {
			return gagal(err)
		}
		fmt.Fprintln(f, "Membangun program Go. Yang pertama kali bisa beberapa menit")
		jeda(ctx, 900)
		b, _ := json.Marshal(HasilSiap{Jenis: appGo, Berkas: path.Join(modul, s.Jalankan)})
		return os.WriteFile(filepath.Join(folder, filepath.FromSlash(berkasHasil)), b, 0o644)
	}
	if s.Jenis == appPHP {
		h, err := siapkanPHP(s, folder, ikut(), func(x string, a ...any) { fmt.Fprintf(f, x+"\n", a...) }, composerDemo(ctx, folder, f))
		if err != nil {
			return gagal(err)
		}
		b, _ := json.Marshal(h)
		return os.WriteFile(filepath.Join(folder, filepath.FromSlash(berkasHasil)), b, 0o644)
	}
	if s.Jenis == appBiner {
		program, err := programBiner(os.DirFS(folder), s.Jalankan)
		if err != nil {
			return gagal(err)
		}
		fmt.Fprintln(f, "Program "+program+" siap dijalankan")
		b, _ := json.Marshal(HasilSiap{Jenis: appBiner, Berkas: program})
		return os.WriteFile(filepath.Join(folder, filepath.FromSlash(berkasHasil)), b, 0o644)
	}
	berkas, _, _, err := caraJalan(os.DirFS(folder), s.Jalankan)
	if err != nil {
		return gagal(err)
	}
	for _, x := range []string{"Memasang paket", "Mengompilasi " + berkas}[:1+map[bool]int{true: 1}[s.Kompilasi]] {
		fmt.Fprintln(f, x)
		jeda(ctx, 800)
	}
	b, _ := json.Marshal(HasilSiap{Bun: s.Bun, Berkas: berkas, Kompilasi: s.Kompilasi && bisaKompilasi(s.Bun)})
	return os.WriteFile(filepath.Join(folder, filepath.FromSlash(berkasHasil)), b, 0o644)
}

func (d mesinDemo) Atur(context.Context, SpekAplikasi) error { return nil }

func (d mesinDemo) Aksi(ctx context.Context, nama, aksi string) error {
	jeda(ctx, 300)
	s, err := d.spek(nama)
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.app[nama] = (KeadaanApp{Keadaan: "jalan", Mulai: time.Now(), Memori: 21 * mb, CPU: 0.9, PakaiProgram: PakaiProgram{MemoriMaks: uint64(s.MemoriMB) * mb, Proses: 9, DiskBaca: 8 * mb, DiskAda: true, JaringanAda: true}}); aksi == "henti" {
		d.app[nama] = KeadaanApp{Keadaan: "berhenti"}
	}
	return err
}

// Perintah meniru layanan perintah: hanya menulis catatannya. Perintah exit 3 gagal, supaya kegagalan juga bisa dicoba.
func (d mesinDemo) Perintah(ctx context.Context, nama string, mulai func()) error {
	mulai()
	b, err := os.ReadFile(filepath.Join(d.data, "aplikasi", nama+".perintah"))
	if err != nil {
		return err
	}
	var x PerintahApp
	if err := json.Unmarshal(b, &x); err != nil {
		return err
	}
	f, err := os.Create(filepath.Join(d.data, "contoh-aplikasi", nama, filepath.FromSlash(berkasPerintah)))
	if err != nil {
		return err
	}
	defer f.Close()
	fmt.Fprintln(f, "$ "+x.Perintah)
	jeda(ctx, 900)
	if kode, ok := strings.CutPrefix(x.Perintah, "exit "); ok {
		fmt.Fprintln(f, "GAGAL: perintahnya berhenti dengan kode "+kode)
		return errPerintah
	}
	if x.Perintah == siapLaravel {
		if err := os.WriteFile(filepath.Join(d.data, "contoh-aplikasi", nama, ".env"), []byte("APP_KEY=contoh-saja\n"), 0o644); err != nil {
			return err
		}
		fmt.Fprintln(f, "\n   INFO  Application key set successfully.")
	}
	if !strings.Contains(x.Perintah, "artisan migrate") {
		fmt.Fprintln(f, "Mode demo tidak menjalankan perintah sungguhan.\nSelesai dalam 1 detik")
		return nil
	}
	_, err = io.WriteString(f, migrasiDemo)
	return err
}

func (d mesinDemo) Lepas(_ context.Context, nama string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.app, nama)
	return nil
}

func (d mesinDemo) Log(_ context.Context, nama string, baris int) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	s := logDemo(nama, baris)
	if d.app[nama].Keadaan == "gagal" {
		s += time.Now().Format("2006-01-02T15:04:05-07:00") + " " + nama + ": error: 401 Unauthorized, BOT_TOKEN ditolak\n"
	}
	return s, nil
}

func (d mesinDemo) UjiBun(ctx context.Context, versi string) error {
	jeda(ctx, 600)
	if versi == "1.3.10" { // supaya penolakan juga bisa dicoba
		return galat(409, "Bun %s tidak bisa jalan di prosesor STB ini (Illegal instruction). Pilih versi lain", versi)
	}
	return nil
}

func (d mesinDemo) UjiNext(ctx context.Context) error {
	jeda(ctx, 600)
	return nil
}

func (d mesinDemo) UjiPHP(ctx context.Context, _ string) error {
	jeda(ctx, 600)
	return nil
}

func (d mesinDemo) Terbuka(int) bool { return true }

func (d mesinDemo) Jawab(ctx context.Context, _ int) int {
	jeda(ctx, 900)
	return 200
}

// tarDemo membuat arsip .tar.gz kecil.
func tarDemo(isi map[string]string) []byte {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	t := tar.NewWriter(z)
	for nama, s := range isi {
		_ = t.WriteHeader(&tar.Header{Name: nama, Mode: 0o755, Size: int64(len(s)), Typeflag: tar.TypeReg})
		_, _ = io.WriteString(t, s)
	}
	_ = t.Close()
	_ = z.Close()
	return b.Bytes()
}

// registriDemo meniru npm dan tempat unduhan azzuranext, Node, Go, azzuraphp, Composer, dan PHP di komputer ini, lalu mengarahkan
// panel ke sana, supaya mode demo dan uji tidak mengunduh yang sebenarnya.
func registriDemo() error {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	alamat := "http://" + l.Addr().String()
	arsip, dist := map[string][]byte{}, map[string]any{}
	paket := func(jalur, versi string, isi []byte) map[string]any {
		h := sha512.Sum512(isi)
		arsip[jalur] = isi
		return map[string]any{"version": versi, "dist": map[string]any{"tarball": alamat + jalur, "integrity": "sha512-" + base64.StdEncoding.EncodeToString(h[:])}}
	}
	for _, v := range []string{"1.3.7", "1.3.10", "1.3.14", "1.4.5", "1.5.0", "1.6.0-canary.20261220"} {
		dist[v] = paket("/unduh/"+v, v, tarDemo(map[string]string{"package/package.json": "{}", "package/bin/bun": strings.Repeat("bukan Bun sungguhan "+v+"\n", 20000)}))
	}
	sharp := map[string]any{} // versi berapa pun
	for _, nama := range paketSharp() {
		sharp["/"+nama] = paket("/unduh/"+path.Base(nama), "1.0.0", tarDemo(map[string]string{"package/package.json": "{}", "package/lib/sharp.node": "bukan sharp sungguhan"}))
	}
	mesin := []bagianNext{{"azzuranext", "azzuranext", rilisProgram{versi: nextTeruji["arm64"][0].versi}, ""}, {"node", "Node", rilisProgram{versi: "24.24.0"}, "node/bin/node"}}
	for i := range mesin {
		b := &mesin[i]
		isi := []byte(strings.Repeat("bukan "+b.nama+" sungguhan\n", 20000))
		if b.dalam != "" {
			isi = tarDemo(map[string]string{"node/LICENSE": "contoh", b.dalam: string(isi)})
		}
		h := sha256.Sum256(isi)
		arsip["/unduh/"+b.berkas] = isi
		b.alamat, b.cap, b.ukuran = alamat+"/unduh/"+b.berkas, hex.EncodeToString(h[:]), int64(len(isi))
	}
	isiGo := tarDemo(map[string]string{"go/bin/go": strings.Repeat("bukan Go sungguhan\n", 20000), "go/bin/gofmt": "tidak dipakai", "go/VERSION": "go1.27.5"})
	capGo := sha256.Sum256(isiGo)
	arsip["/unduh/go"] = isiGo
	pelayan := []byte(strings.Repeat("bukan azzuraphp sungguhan\n", 20000))
	arsip["/unduh/azzuraphp"] = pelayan
	capPelayan := sha256.Sum256(pelayan)
	isiComposer := []byte(strings.Repeat("bukan Composer sungguhan\n", 9000))
	arsip["/unduh/composer.phar"] = isiComposer
	capComposer := sha256.Sum256(isiComposer)
	php := map[string]rilisPHP{}
	for seri, versi := range map[string]string{"8.3": "8.3.38", "8.4": "8.4.29", "8.5": "8.5.14", "8.6": "8.6.1"} {
		isi := tarDemo(map[string]string{"lisensi.txt": "contoh", "php": strings.Repeat("bukan PHP "+versi+" sungguhan\n", 40000)})
		h := sha256.Sum256(isi)
		arsip["/unduh/php-"+versi] = isi
		php[seri] = rilisPHP{versi, alamat + "/unduh/php-" + versi, hex.EncodeToString(h[:]), int64(len(isi)), phpTeruji()["arm64"][seri].Ekstensi}
	}
	go http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v, ada := strings.CutPrefix(r.URL.Path, "/"+paketBun())
		switch {
		case arsip[r.URL.Path] != nil:
			_, _ = w.Write(arsip[r.URL.Path])
		case sharp[path.Dir(r.URL.Path)] != nil:
			tulisJSON(w, 200, sharp[path.Dir(r.URL.Path)])
		case ada && v == "":
			tulisJSON(w, 200, map[string]any{"name": paketBun(), "versions": dist, "dist-tags": map[string]string{"latest": "1.5.0"}})
		case ada && dist[strings.TrimPrefix(v, "/")] != nil:
			tulisJSON(w, 200, dist[strings.TrimPrefix(v, "/")])
		default:
			http.NotFound(w, r)
		}
	}))
	alamatRegistri, nextTeruji = alamat, map[string][]bagianNext{runtime.GOARCH: mesin}
	goTeruji = map[string]rilisProgram{runtime.GOARCH: {"1.27.5", alamat + "/unduh/go", hex.EncodeToString(capGo[:]), int64(len(isiGo))}}
	azzuraphpTeruji = map[string]rilisProgram{runtime.GOARCH: {azzuraphpTeruji["arm64"].versi, alamat + "/unduh/azzuraphp", hex.EncodeToString(capPelayan[:]), int64(len(pelayan))}}
	composerTeruji = rilisProgram{"2.11.4", alamat + "/unduh/composer.phar", hex.EncodeToString(capComposer[:]), int64(len(isiComposer))}
	phpTeruji = func() map[string]map[string]rilisPHP { return map[string]map[string]rilisPHP{runtime.GOARCH: php} }
	return nil
}

type dbDemo struct {
	*demo
	server string
}

func (d dbDemo) hidup() error {
	if d.maria[d.server].Keadaan != "jalan" {
		return galat(503, "MariaDB belum jalan. Nyalakan dulu di halaman Database, bagian Server")
	}
	return nil
}

func (d dbDemo) Versi(context.Context) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.versi[d.server], d.hidup()
}

func (d dbDemo) Akun(_ context.Context, nama, baru string) ([]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, x := range d.db[d.server] {
		if x.Nama == nama && len(x.Pengguna) > 0 {
			return []string{x.Pengguna[0].Nama}, nil
		}
	}
	return nil, nil
}

func (d dbDemo) BuatDari(ctx context.Context, nama string, akun []string) error {
	return d.Buat(ctx, nama, append(akun, nama)[0], sandiAcak(20), true)
}

func (d dbDemo) Daftar(ctx context.Context) ([]DB, error) {
	jeda(ctx, 40)
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.hidup(); err != nil {
		return nil, err
	}
	out := append([]DB{}, d.db[d.server]...)
	sort.Slice(out, func(i, j int) bool { return out[i].Nama < out[j].Nama })
	return out, nil
}

func (d dbDemo) Buat(ctx context.Context, nama, orang, sandi string, jaringan bool) error {
	if err := errorPertama(cekNamaDB(nama), cekPenggunaDB(orang), cekSandiDB(sandi)); err != nil {
		return err
	}
	jeda(ctx, 250)
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.hidup(); err != nil {
		return err
	}
	for _, x := range d.db[d.server] {
		if x.Nama == nama {
			return galat(409, "database %s sudah ada", nama)
		}
	}
	d.db[d.server] = append(d.db[d.server], DB{Nama: nama, Ukuran: 16 << 10, Pengguna: []PenggunaDB{{orang, jaringan}}})
	return nil
}

func (d dbDemo) GantiSandi(ctx context.Context, orang, sandi string) error {
	return errorPertama(cekPenggunaDB(orang), cekSandiDB(sandi))
}

func (d dbDemo) Hapus(ctx context.Context, nama string) error {
	jeda(ctx, 300)
	d.mu.Lock()
	defer d.mu.Unlock()
	sisa := []DB{}
	for _, x := range d.db[d.server] {
		if x.Nama != nama {
			sisa = append(sisa, x)
		}
	}
	d.db[d.server] = sisa
	return nil
}

func (d dbDemo) Cadangkan(ctx context.Context, nama string, w io.Writer) error {
	jeda(ctx, 700)
	_, err := fmt.Fprintf(w, "-- Cadangan contoh untuk %s\nCREATE TABLE `contoh` (`id` int PRIMARY KEY);\nINSERT INTO `contoh` VALUES (1),(2),(3);\n", nama)
	return err
}

func (d dbDemo) Pulihkan(ctx context.Context, nama string, r io.Reader) error {
	jeda(ctx, 700)
	_, err := io.Copy(io.Discard, r)
	return err
}
