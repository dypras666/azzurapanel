package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Lokasi penyimpanan adalah disk USB atau folder NAS (NFS) tempat data plugin dan server MariaDB tambahan boleh ditaruh.
// Tiap lokasi dipasang di /srv/penyimpanan/<nama> oleh azzurapenyimpanan@.service, karena panel sendiri tidak punya hak mount.
//
// Yang paling dijaga: database tidak boleh menyala dengan folder kosong saat disknya sedang tidak ada, karena ia akan
// membuat database baru yang kosong. Jadi folder data di lokasi luar hanya dibuat saat plugin dipasang atau dipindah.
// Setelah itu, folder yang tidak ada berarti galat.

const (
	FolderLokasi = "/srv/penyimpanan"
	isiPlugin    = "azzura-plugin"  // folder data plugin di dalam satu lokasi
	isiMaria     = "azzura-mariadb" // folder data server MariaDB tambahan di dalam satu lokasi
	labelLokasi  = "azzura-lokasi"  // label container yang datanya ada di lokasi luar
	unitLokasi   = "azzurapenyimpanan@"
	unitAtur     = "azzurapenyimpanan-atur@"
	logLokasi    = "/run/azzurapanel/penyimpanan.log"
	lokasiUSB    = "usb"
	lokasiNAS    = "nas"
	berkasSalin  = "salin.json"
)

var (
	polaLokasi = regexp.MustCompile(`^[a-z][a-z0-9]{0,19}$`) // tanpa tanda hubung: dipakai mentah di nama unit systemd
	polaUUID   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{3,63}$`)
	polaNFS    = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9.-]{0,252}):(/[A-Za-z0-9/_.-]{0,300})$`)
	// Hanya sistem berkas yang mengenal pemilik dan izin berkas. Database menolak menyala tanpa itu.
	fsDatabase = []string{"ext4", "xfs", "btrfs", "f2fs"}
)

// Lokasi adalah satu tempat penyimpanan yang didaftarkan pemilik STB.
type Lokasi struct {
	Nama   string    `json:"nama"`
	Jenis  string    `json:"jenis"`            // usb atau nas
	UUID   string    `json:"uuid,omitempty"`   // usb: tanda pengenal partisinya, tetap sama walau colokannya pindah
	FS     string    `json:"fs,omitempty"`     // usb
	Alamat string    `json:"alamat,omitempty"` // nas: server:/folder
	Dibuat time.Time `json:"dibuat"`
}

func (l *Lokasi) sah() bool {
	switch {
	case !polaLokasi.MatchString(l.Nama):
		return false
	case l.Jenis == lokasiUSB:
		return polaUUID.MatchString(l.UUID) && slices.Contains(fsDatabase, l.FS)
	}
	return l.Jenis == lokasiNAS && polaNFS.MatchString(l.Alamat) && !strings.Contains(l.Alamat, "..")
}

// DiskLuar adalah satu partisi yang sedang tercolok dan bukan bagian sistem.
type DiskLuar struct {
	Alat   string `json:"alat"` // sda1
	UUID   string `json:"uuid"`
	FS     string `json:"fs"`
	Label  string `json:"label"`
	Merek  string `json:"merek"`
	Ukuran uint64 `json:"ukuran"`
	Bisa   bool   `json:"bisa"`
	Alasan string `json:"alasan,omitempty"`
}

// TugasSalin dititipkan panel ke pembantu root untuk memindahkan data satu database.
type TugasSalin struct {
	Dari string `json:"dari"`
	Ke   string `json:"ke"`
}

// MesinLokasi mengerjakan yang menyentuh disk dan mount.
type MesinLokasi interface {
	Disk() []DiskLuar
	Terpasang(nama string) bool
	Ukur(nama string) (total, bebas uint64, err error)                    // tidak pernah menggantung walau NAS-nya mati
	Kerjakan(ctx context.Context, kerja string, lapor func(string)) error // pasang-<nama>, lepas-<nama>, atau salin
}

func (p *Panel) lokasi(nama string) (*Lokasi, error) {
	for _, l := range p.simpan.Lihat().Lokasi {
		if l.Nama == nama {
			return &l, nil
		}
	}
	return nil, galat(404, "lokasi penyimpanan %s tidak ada", potong(nama, 40))
}

// lokasiSiap memastikan lokasi itu sedang terpasang dan menjawab. Nama kosong berarti penyimpanan STB sendiri.
func (p *Panel) lokasiSiap(nama string) error {
	if nama == "" {
		return nil
	}
	if _, err := p.lokasi(nama); err != nil {
		return err
	}
	if !p.simpananLuar.Terpasang(nama) {
		return galat(409, "lokasi %s sedang tidak tersambung. Colokkan disknya atau nyalakan NAS-nya, lalu sambungkan lagi di halaman Penyimpanan", nama)
	}
	if _, _, err := p.simpananLuar.Ukur(nama); err != nil {
		return galat(409, "lokasi %s tidak menjawab: %v", nama, err)
	}
	return nil
}

// folderData memberi folder data satu plugin: di STB, atau di lokasi luar.
func (p *Panel) folderData(id, lokasi string) string {
	if lokasi == "" {
		return filepath.Join(p.folderPlugin, id)
	}
	return filepath.Join(p.folderLokasi, lokasi, isiPlugin, id)
}

// jalurData sama dengan folderData, tetapi seperti yang dilihat Podman dan pembantu root di STB.
func jalurData(id, lokasi string) string {
	if lokasi == "" {
		return FolderPlugin + "/" + id
	}
	return FolderLokasi + "/" + lokasi + "/" + isiPlugin + "/" + id
}

// jalurMaria memberi folder data satu server MariaDB tambahan. Soketnya selalu di STB.
func jalurMaria(nama, lokasi string) string {
	if lokasi == "" {
		return folderMaria + "/" + nama + "/data"
	}
	return FolderLokasi + "/" + lokasi + "/" + isiMaria + "/" + nama
}

// buatFolderLokasi membuat folder data baru di lokasi luar, untuk plugin (isiPlugin) atau MariaDB (isiMaria).
// Yang sudah ada isinya ditolak, supaya tidak tertimpa.
func (p *Panel) buatFolderLokasi(bagian, id, lokasi string) error {
	if err := p.lokasiSiap(lokasi); err != nil {
		return err
	}
	d := filepath.Join(p.folderLokasi, lokasi, bagian, id)
	if l, _ := os.ReadDir(d); len(l) > 0 {
		return galat(409, "di lokasi %s sudah ada data %s dari pemasangan sebelumnya. Pindahkan atau hapus dulu folder %s", lokasi, id, FolderLokasi+"/"+lokasi+"/"+bagian+"/"+id)
	}
	if err := os.MkdirAll(filepath.Dir(d), 0o700); err != nil {
		return galat(502, "folder data tidak bisa dibuat di lokasi %s: %v", lokasi, err)
	}
	if err := os.Mkdir(d, 0o770); err != nil && !errors.Is(err, os.ErrExist) {
		return galat(502, "folder data tidak bisa dibuat di lokasi %s: %v", lokasi, err)
	}
	return nil
}

// salinData memindahkan data lewat pembantu root, karena hanya ia yang boleh mempertahankan pemilik berkasnya.
func (p *Panel) salinData(ctx context.Context, dari, ke string, lapor func(string)) error {
	p.kunciSalin.Lock()
	defer p.kunciSalin.Unlock()
	b, err := json.Marshal(TugasSalin{dari, ke})
	if err != nil {
		return err
	}
	f := filepath.Join(p.folder, berkasSalin)
	if err := tulisUtuh(f, b); err != nil {
		return err
	}
	defer os.Remove(f)
	return p.simpananLuar.Kerjakan(ctx, "salin", lapor)
}

// pemakaiLokasi menyebut plugin dan server MariaDB yang datanya ada di satu lokasi.
func (p *Panel) pemakaiLokasi(nama string) []string {
	out := []string{}
	for _, x := range p.pluginTerpasang() {
		if x.Lokasi == nama {
			out = append(out, x.Manifes.Nama)
		}
	}
	for _, s := range p.simpan.Lihat().MariaDB {
		if s.Lokasi == nama {
			out = append(out, "MariaDB "+s.Nama)
		}
	}
	return out
}

func (p *Panel) periksaLokasi(tambah func(tingkat, bagian, saran, judul string, a ...any)) {
	for _, l := range p.simpan.Lihat().Lokasi {
		if !p.simpananLuar.Terpasang(l.Nama) {
			tingkat, pakai := "awas", p.pemakaiLokasi(l.Nama)
			if len(pakai) > 0 {
				tingkat = "bahaya"
			}
			tambah(tingkat, "penyimpanan", "Periksa colokan USB atau NAS-nya, lalu tekan Sambungkan di halaman Penyimpanan. Data di dalamnya tidak disentuh.", "Lokasi penyimpanan %s tidak tersambung", l.Nama)
			continue
		}
		total, bebas, err := p.simpananLuar.Ukur(l.Nama)
		if err != nil {
			tambah("bahaya", "penyimpanan", "Periksa colokan USB atau NAS-nya. Database yang datanya di sana ikut berhenti menjawab.", "Lokasi penyimpanan %s tidak menjawab", l.Nama)
		} else if total > 0 && bebas < total/20 {
			tambah("bahaya", "penyimpanan", "Hapus berkas yang tidak dipakai di disk itu. Database bisa berhenti kalau disk penuh.", "Lokasi penyimpanan %s hampir penuh", l.Nama)
		}
	}
}

func (p *Panel) opsPenyimpanan() []*Operasi {
	nama := Param{Nama: "nama", Jenis: "string", Ket: "Nama lokasi dari penyimpanan_daftar", Wajib: true, Pola: polaLokasi, PolaKet: "pakai huruf kecil dan angka, diawali huruf"}
	baru := nama
	baru.Ket = "Nama lokasi baru, misalnya ssd atau nas1"
	return []*Operasi{
		{ID: "penyimpanan_daftar", Judul: "Daftar lokasi penyimpanan", Metode: "GET", Jalur: "/penyimpanan", Izin: IzinBaca,
			Ket: "Disk USB dan NAS yang bisa dipakai menyimpan data database, isinya, siapa yang memakainya, dan partisi USB yang sedang tercolok.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				out, dipakai := []map[string]any{}, map[string]bool{}
				for _, l := range p.simpan.Lihat().Lokasi {
					x := map[string]any{"nama": l.Nama, "jenis": l.Jenis, "fs": l.FS, "alamat": l.Alamat, "uuid": l.UUID, "folder": FolderLokasi + "/" + l.Nama,
						"dipakai": p.pemakaiLokasi(l.Nama), "tersambung": false}
					dipakai[l.UUID] = true
					if p.simpananLuar.Terpasang(l.Nama) {
						if total, bebas, err := p.simpananLuar.Ukur(l.Nama); err != nil {
							x["galat"] = err.Error()
						} else {
							x["tersambung"], x["total"], x["bebas"] = true, total, bebas
						}
					}
					out = append(out, x)
				}
				disk := slices.DeleteFunc(p.simpananLuar.Disk(), func(d DiskLuar) bool { return dipakai[d.UUID] && d.UUID != "" })
				return map[string]any{"lokasi": out, "disk": disk}, nil
			}},
		{ID: "penyimpanan_tambah", Judul: "Tambah lokasi penyimpanan", Metode: "POST", Jalur: "/penyimpanan", Izin: IzinPenuh,
			Ket: "Mendaftarkan partisi USB (ext4, xfs, btrfs, atau f2fs) atau folder NAS lewat NFS, lalu memasangnya sekarang dan tiap kali STB menyala. Isi disk tidak dihapus dan tidak diformat. NAS harus mengizinkan root (no_root_squash). Berjalan sebagai tugas.",
			Param: []Param{baru,
				{Nama: "jenis", Jenis: "string", Ket: "usb atau nas", Wajib: true, Pilihan: []string{lokasiUSB, lokasiNAS}},
				{Nama: "uuid", Jenis: "string", Ket: "Untuk usb: UUID partisi dari penyimpanan_daftar", Pola: polaUUID, PolaKet: "pakai uuid dari penyimpanan_daftar"},
				{Nama: "alamat", Jenis: "string", Ket: "Untuk nas: alamat folder NFS, misalnya 192.0.2.10:/volume1/azzura", Pola: polaNFS, PolaKet: "contoh yang benar 192.0.2.10:/volume1/azzura"}},
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				l := Lokasi{Nama: a.S("nama"), Jenis: a.S("jenis"), Dibuat: time.Now()}
				if l.Jenis == lokasiUSB {
					d := p.simpananLuar.Disk()
					i := slices.IndexFunc(d, func(d DiskLuar) bool { return d.UUID != "" && d.UUID == a.S("uuid") })
					if i < 0 {
						return nil, galat(404, "disk USB itu sedang tidak tercolok")
					}
					if !d[i].Bisa {
						return nil, galat(409, "disk itu belum bisa dipakai: %s", d[i].Alasan)
					}
					l.UUID, l.FS = d[i].UUID, d[i].FS
				} else {
					l.Alamat = a.S("alamat")
				}
				if !l.sah() {
					return nil, galat(400, "alamat NAS-nya belum benar. Contoh yang benar: 192.0.2.10:/volume1/azzura")
				}
				if err := p.simpan.Ubah(func(d *Data) error {
					for _, x := range d.Lokasi {
						if x.Nama == l.Nama || l.UUID != "" && x.UUID == l.UUID || l.Alamat != "" && x.Alamat == l.Alamat {
							return galat(409, "nama, disk, atau folder itu sudah terdaftar sebagai lokasi %s", x.Nama)
						}
					}
					d.Lokasi = append(d.Lokasi, l)
					return nil
				}); err != nil {
					return nil, err
				}
				batal := func() { _ = p.lupakanLokasi(l.Nama) }
				t, err := p.tugas.Mulai("Menambah lokasi "+l.Nama, 30*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) {
					if err := p.simpananLuar.Kerjakan(ctx, "pasang-"+l.Nama, lapor); err != nil {
						c, selesai := context.WithTimeout(context.Background(), time.Minute)
						defer selesai()
						_ = p.simpananLuar.Kerjakan(c, "lepas-"+l.Nama, func(string) {})
						batal()
						return nil, err
					}
					return beres("Lokasi %s siap dipakai", l.Nama), nil
				})
				if err != nil {
					batal()
				}
				return t, err
			}},
		{ID: "penyimpanan_sambung", Judul: "Sambungkan lagi lokasi penyimpanan", Metode: "POST", Jalur: "/penyimpanan/{nama}/sambung", Izin: IzinKelola, Param: []Param{nama},
			Ket: "Memasang lagi disk USB atau NAS yang sempat putus, lalu menyalakan database yang datanya ada di sana. Berjalan sebagai tugas.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				l, err := p.lokasi(a.S("nama"))
				if err != nil {
					return nil, err
				}
				return p.tugas.Mulai("Menyambungkan lokasi "+l.Nama, 30*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) {
					return beres("Lokasi %s tersambung", l.Nama), p.simpananLuar.Kerjakan(ctx, "pasang-"+l.Nama, lapor)
				})
			}},
		{ID: "penyimpanan_lepas", Judul: "Lepas lokasi penyimpanan", Metode: "DELETE", Jalur: "/penyimpanan/{nama}", Izin: IzinPenuh, Param: []Param{nama},
			Ket: "Melepas disk USB atau NAS dari panel, supaya aman dicabut. Isinya tidak dihapus. Ditolak kalau masih dipakai database.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				l, err := p.lokasi(a.S("nama"))
				if err != nil {
					return nil, err
				}
				if pakai := p.pemakaiLokasi(l.Nama); len(pakai) > 0 {
					return nil, galat(409, "lokasi %s masih dipakai %s. Pindahkan dulu datanya", l.Nama, strings.Join(pakai, ", "))
				}
				return p.tugas.Mulai("Melepas lokasi "+l.Nama, 10*time.Minute, func(ctx context.Context, lapor func(string)) (any, error) {
					if err := p.simpananLuar.Kerjakan(ctx, "lepas-"+l.Nama, lapor); err != nil {
						return nil, err
					}
					return beres("Lokasi %s dilepas. Isinya tidak dihapus", l.Nama), p.lupakanLokasi(l.Nama)
				})
			}},
	}
}

func (p *Panel) lupakanLokasi(nama string) error {
	return p.simpan.Ubah(func(d *Data) error {
		d.Lokasi = slices.DeleteFunc(slices.Clone(d.Lokasi), func(l Lokasi) bool { return l.Nama == nama })
		return nil
	})
}

// paramLokasi adalah isian lokasi data yang dipakai bersama oleh plugin dan MariaDB.
func paramLokasi(ket string) Param {
	return Param{Nama: "lokasi", Jenis: "string", Ket: ket, Pola: polaLokasi, PolaKet: "pakai nama dari penyimpanan_daftar"}
}

// namaLama memberi nama untuk data lama yang disisihkan setelah dipindah.
func namaLama(jalur string, kini time.Time) string {
	return jalur + ".lama-" + kini.Format("20060102-150405")
}

// sebutLokasi memberi nama lokasi untuk ditampilkan.
func sebutLokasi(l string) string {
	if l == "" {
		return "penyimpanan STB"
	}
	return "lokasi " + l
}

// pindahPlugin memindahkan data satu plugin container. Data lama baru dilepas setelah container-nya jalan dengan salinannya,
// dan kalau ada yang gagal, plugin dinyalakan lagi dengan data lama.
func (p *Panel) pindahPlugin(ctx context.Context, id, ke string, hapusLama bool, lapor func(string)) (any, error) {
	x, err := p.bacaPlugin(id)
	if err != nil {
		return nil, err
	}
	dari := x.Lokasi
	if dari == ke {
		return nil, galat(409, "data %s memang sudah di %s", x.Manifes.Nama, sebutLokasi(ke))
	}
	if err := errorPertama(p.lokasiSiap(dari), p.lokasiSiap(ke)); err != nil {
		return nil, err
	}
	if l, _ := os.ReadDir(p.folderData(id, ke)); len(l) > 0 {
		return nil, galat(409, "di %s sudah ada data %s. Pindahkan atau hapus dulu folder %s", sebutLokasi(ke), x.Manifes.Nama, jalurData(id, ke))
	}
	if x.Aktif {
		lapor("Menghentikan " + x.Manifes.Nama)
		if err := p.matikanWadah(ctx, id); err != nil {
			return nil, err
		}
	}
	balik := func(sebab error) (any, error) {
		c, selesai := context.WithTimeout(context.Background(), 5*time.Minute)
		defer selesai()
		x.Lokasi = dari
		_ = p.simpanPlugin(x)
		if x.Aktif {
			if err := p.nyalakanWadah(c, x, func(string) {}); err != nil {
				return nil, galat(502, "data tidak jadi dipindah: %v. %s juga belum menyala lagi: %v", sebab, x.Manifes.Nama, err)
			}
		}
		return nil, galat(502, "data tidak jadi dipindah, dan %s tetap memakai data yang lama: %v", x.Manifes.Nama, sebab)
	}
	if err := p.salinData(ctx, jalurData(id, dari), jalurData(id, ke), lapor); err != nil {
		return balik(err)
	}
	x.Lokasi = ke
	if err := p.simpanPlugin(x); err != nil {
		return balik(err)
	}
	if x.Aktif {
		err := p.nyalakanWadah(ctx, x, lapor)
		if err == nil {
			err = p.wadahBertahan(ctx, awalanPlugin+id, lapor)
		}
		if err != nil {
			_ = p.matikanWadah(context.WithoutCancel(ctx), id)
			_ = os.RemoveAll(p.folderData(id, ke)) // salinan yang tidak terpakai. Aslinya masih utuh
			return balik(err)
		}
	}
	return beres("Data %s sekarang ada di %s%s", x.Manifes.Nama, sebutLokasi(ke), p.sisihkan(p.folderData(id, dari), jalurData(id, dari), hapusLama)), nil
}

// sisihkan menghapus data lama yang sudah dipindah, atau hanya mengganti namanya.
func (p *Panel) sisihkan(folder, jalur string, hapus bool) string {
	if hapus {
		if err := os.RemoveAll(folder); err != nil {
			return ". Data lama di " + jalur + " belum terhapus: " + err.Error()
		}
		return ". Data lama sudah dihapus"
	}
	kini := time.Now()
	if err := os.Rename(folder, namaLama(folder, kini)); err != nil {
		return ". Data lama masih ada di " + jalur
	}
	return ". Data lama masih disimpan di " + namaLama(jalur, kini)
}

// jedaBertahan: container yang datanya rusak biasanya berhenti dalam beberapa detik pertama.
var jedaBertahan = 8 * time.Second

// wadahBertahan memastikan container yang baru dinyalakan tidak langsung berhenti atau dinyalakan berulang.
func (p *Panel) wadahBertahan(ctx context.Context, nama string, lapor func(string)) error {
	lapor("Memastikan database menyala dengan data yang baru")
	cari := func() (*Container, error) {
		l, err := p.wadah.Daftar(ctx)
		if err != nil {
			return nil, err
		}
		for i := range l {
			if l[i].Nama == nama && l[i].Keadaan == "jalan" {
				return &l[i], nil
			}
		}
		log, _ := p.wadah.Log(ctx, nama, 8)
		return nil, galat(502, "container-nya berhenti lagi. Log terakhir:\n%s", strings.TrimSpace(log))
	}
	awal, err := cari()
	if err != nil {
		return err
	}
	tidur(ctx, jedaBertahan)
	akhir, err := cari()
	if err != nil {
		return err
	}
	if !awal.Mulai.Equal(akhir.Mulai) {
		log, _ := p.wadah.Log(ctx, nama, 8)
		return galat(502, "container-nya terus dimulai ulang. Log terakhir:\n%s", strings.TrimSpace(log))
	}
	return ctx.Err()
}

// ---- mesin yang sebenarnya ----

type mesinLokasi struct {
	akar   string
	mu     sync.Mutex
	diukur map[string]bool // yang sedang ditunggu jawabannya, supaya NAS yang mati tidak menumpuk utas
}

func buatMesinLokasi() *mesinLokasi { return &mesinLokasi{akar: "/", diukur: map[string]bool{}} }

func (m *mesinLokasi) baca(f ...string) string {
	b, _ := os.ReadFile(filepath.Join(append([]string{m.akar}, f...)...))
	return strings.TrimSpace(string(b))
}

// titikMount membaca sumber dan tempat tiap mount yang ada sekarang.
func (m *mesinLokasi) titikMount() map[string]string {
	out := map[string]string{}
	for _, l := range strings.Split(m.baca("proc", "self", "mounts"), "\n") {
		if f := strings.Fields(l); len(f) >= 3 {
			out[f[1]] = f[0]
		}
	}
	return out
}

func (m *mesinLokasi) Terpasang(nama string) bool {
	_, ada := m.titikMount()[FolderLokasi+"/"+nama]
	return ada
}

func (m *mesinLokasi) Ukur(nama string) (total, bebas uint64, err error) {
	m.mu.Lock()
	if m.diukur[nama] {
		m.mu.Unlock()
		return 0, 0, errors.New("masih menunggu jawaban")
	}
	m.diukur[nama] = true
	m.mu.Unlock()
	type hasil struct {
		total, bebas uint64
		err          error
	}
	c := make(chan hasil, 1)
	go func() { // statfs ke NAS yang mati bisa menggantung lama
		t, _, b, err := ukuranDisk(filepath.Join(m.akar, FolderLokasi, nama))
		m.mu.Lock()
		delete(m.diukur, nama)
		m.mu.Unlock()
		c <- hasil{t, b, err}
	}()
	t := time.NewTimer(3 * time.Second)
	defer t.Stop()
	select {
	case h := <-c:
		return h.total, h.bebas, h.err
	case <-t.C:
		return 0, 0, errors.New("tidak ada jawaban dalam 3 detik")
	}
}

// uraiUdev membaca nilai yang dicatat udev, yang huruf khususnya ditulis \x20.
func uraiUdev(s string) string {
	out := strings.Builder{}
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) && s[i+1] == 'x' {
			if n, err := strconv.ParseUint(s[i+2:i+4], 16, 8); err == nil {
				out.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		out.WriteByte(s[i])
	}
	return strings.TrimSpace(strings.ToValidUTF8(out.String(), "\uFFFD"))
}

// Disk memberi partisi yang bukan bagian sistem, dari catatan kernel dan udev. Isi disknya tidak dibaca.
func (m *mesinLokasi) Disk() []DiskLuar {
	sistem := map[string]bool{}
	for tempat, alat := range m.titikMount() {
		if !strings.HasPrefix(tempat, FolderLokasi+"/") && (tempat == "/" || tempat == "/boot" || strings.HasPrefix(tempat, "/boot/") || tempat == "/var" || tempat == "/usr" || tempat == "/srv") {
			sistem[strings.TrimPrefix(alat, "/dev/")] = true
		}
	}
	l, _ := os.ReadDir(filepath.Join(m.akar, "sys", "class", "block"))
	out := []DiskLuar{}
	for _, e := range l {
		n := e.Name()
		if strings.HasPrefix(n, "zram") || strings.HasPrefix(n, "loop") || strings.HasPrefix(n, "ram") || sistem[n] {
			continue
		}
		udev := map[string]string{}
		for _, b := range strings.Split(m.baca("run", "udev", "data", "b"+m.baca("sys", "class", "block", n, "dev")), "\n") {
			if k, v, ok := strings.Cut(strings.TrimPrefix(b, "E:"), "="); ok && strings.HasPrefix(b, "E:") {
				udev[k] = v
			}
		}
		if udev["ID_FS_USAGE"] != "filesystem" {
			continue
		}
		sektor, _ := strconv.ParseUint(m.baca("sys", "class", "block", n, "size"), 10, 64)
		d := DiskLuar{Alat: n, UUID: uraiUdev(udev["ID_FS_UUID_ENC"]), FS: udev["ID_FS_TYPE"], Label: uraiUdev(udev["ID_FS_LABEL_ENC"]), Ukuran: sektor * 512,
			Merek: strings.TrimSpace(uraiUdev(udev["ID_VENDOR_ENC"]) + " " + uraiUdev(udev["ID_MODEL_ENC"]))}
		switch {
		case !slices.Contains(fsDatabase, d.FS):
			d.Alasan = "formatnya " + d.FS + ", yang tidak bisa menyimpan pemilik dan izin berkas. Database butuh ext4. Salin dulu isinya, lalu format ulang ke ext4"
		case !polaUUID.MatchString(d.UUID):
			d.Alasan = "partisinya tidak punya UUID"
		default:
			d.Bisa = true
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Alat < out[j].Alat })
	return out
}

func (m *mesinLokasi) Kerjakan(ctx context.Context, kerja string, lapor func(string)) error {
	unit := unitAtur + kerja + ".service"
	_, _ = jalankan(ctx, nil, "systemctl", "reset-failed", unit)
	selesai := ikutiBerkas(logLokasi, lapor)
	_, err := jalankan(ctx, nil, "systemctl", "start", unit)
	sebab := selesai()
	if err != nil { // galatnya sudah sampai ke pemilik, jadi unitnya tidak perlu tampil sebagai layanan yang gagal
		defer jalankan(context.WithoutCancel(ctx), nil, "systemctl", "reset-failed", unit)
	}
	if ctx.Err() != nil {
		c, batal := context.WithTimeout(context.Background(), 30*time.Second)
		defer batal()
		_, _ = jalankan(c, nil, "systemctl", "stop", unit)
		return galat(504, "terlalu lama, dihentikan")
	}
	if err != nil && sebab != "" {
		return galat(502, "%s", sebab)
	}
	return err
}
