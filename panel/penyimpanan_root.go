package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Berkas ini dijalankan azzurapenyimpanan@.service dan azzurapenyimpanan-atur@.service sebagai root, di luar kotak pasir panel.
// Isian dari panel diperiksa lagi di sini.

const (
	folderUnit = "/etc/systemd/system"
	alatUUID   = "/dev/disk/by-uuid/"
)

func perintahRoot(nama string, arg ...string) (string, error) {
	c := exec.Command(nama, arg...)
	c.Env = append(os.Environ(), "LC_ALL=C.UTF-8")
	b, err := c.CombinedOutput()
	if s := strings.TrimSpace(string(b)); err != nil && s != "" {
		return s, fmt.Errorf("%s: %s", nama, potong(s, 300))
	}
	return strings.TrimSpace(string(b)), err
}

func penyimpananRoot(folder, kerja string) error {
	s, err := bukaSimpanan(folder)
	if err != nil {
		return err
	}
	if kerja == "salin" {
		return salinRoot(folder)
	}
	apa, nama, ada := strings.Cut(kerja, "-")
	if !ada {
		apa, nama = "nyala", kerja
	}
	for _, l := range s.Lihat().Lokasi {
		if l.Nama != nama || !l.sah() {
			continue
		}
		switch apa {
		case "nyala":
			return pasangLokasi(&l, true)
		case "pasang":
			return pasangLokasi(&l, false)
		case "lepas":
			return lepasLokasi(&l)
		}
	}
	return fmt.Errorf("lokasi penyimpanan %q tidak dikenal", potong(kerja, 60))
}

// argMount menyusun perintah mount. noexec tidak dipakai, karena ada plugin yang menyimpan programnya di folder data.
// NFS memakai "hard": tulisan yang gagal diulang terus, bukan dibuang diam-diam, karena database bisa rusak karenanya.
func argMount(l *Lokasi) []string {
	titik := FolderLokasi + "/" + l.Nama
	if l.Jenis == lokasiNAS {
		return []string{"-t", "nfs", "-o", "hard,nosuid,nodev,noatime,retry=0,_netdev", l.Alamat, titik}
	}
	return []string{"-t", l.FS, "-o", "nosuid,nodev,noatime", alatUUID + l.UUID, titik}
}

// tautanLokasi memberi letak tautan yang membuat systemd memasang lokasi ini sendiri: saat STB menyala, dan untuk USB
// juga saat disknya dicolokkan lagi.
func tautanLokasi(l *Lokasi) []string {
	u := unitLokasi + l.Nama + ".service"
	out := []string{folderUnit + "/multi-user.target.wants/" + u}
	if l.Jenis == lokasiUSB {
		out = append(out, folderUnit+"/dev-disk-by\\x2duuid-"+strings.ReplaceAll(l.UUID, "-", `\x2d`)+".device.wants/"+u)
	}
	return out
}

func pasangLokasi(l *Lokasi, otomatis bool) error {
	titik, m := FolderLokasi+"/"+l.Nama, buatMesinLokasi()
	if err := os.MkdirAll(titik, 0o755); err != nil {
		return err
	}
	baru := false
	if l.Jenis == lokasiNAS { // didahulukan: menyentuh NAS yang mati bisa menggantung
		if err := siapkanNFS(l, otomatis); err != nil {
			return err
		}
	}
	if l.Jenis == lokasiUSB && m.Terpasang(l.Nama) {
		if err := ujiTulis(titik); err != nil { // sisa disk yang tadi dicabut
			fmt.Println("Melepas sambungan lama yang sudah putus")
			if _, err := perintahRoot("umount", "-l", titik); err != nil {
				return err
			}
		}
	}
	if !m.Terpasang(l.Nama) {
		if l.Jenis == lokasiUSB {
			for i := 0; ; i++ {
				if _, err := os.Stat(alatUUID + l.UUID); err == nil {
					break
				}
				if !otomatis || i >= 15 { // saat STB baru menyala, disk USB kadang baru terbaca beberapa detik kemudian
					return errors.New("disk USB-nya tidak tercolok")
				}
				time.Sleep(time.Second)
			}
		}
		// Selama disknya tidak ada, folder ini tidak bisa diisi siapa pun, jadi data tidak nyasar ke microSD.
		if isi, err := os.ReadDir(titik); err != nil || len(isi) > 0 {
			return fmt.Errorf("folder %s berisi berkas lain, jadi tidak dipakai", titik)
		}
		_, _ = perintahRoot("chattr", "+i", titik)
		fmt.Println("Memasang " + l.Nama)
		if _, err := perintahRoot("mount", argMount(l)...); err != nil {
			return err
		}
		baru = true
	}
	if err := ujiTulis(titik); err != nil {
		return err
	}
	if !otomatis {
		if err := buatTautan(l); err != nil {
			return err
		}
	}
	return nyalakanPemakai(l.Nama, baru)
}

func siapkanNFS(l *Lokasi, otomatis bool) error {
	host := polaNFS.FindStringSubmatch(l.Alamat)[1]
	c, err := net.DialTimeout("tcp", net.JoinHostPort(host, "2049"), 5*time.Second) // mount sendiri bisa menunggu beberapa menit
	if err != nil {
		return fmt.Errorf("NAS %s tidak menjawab di port NFS (2049). Pastikan NAS menyala dan NFS-nya aktif", host)
	}
	c.Close()
	if _, err := exec.LookPath("mount.nfs"); err == nil || otomatis {
		return nil
	}
	fmt.Println("Memasang paket nfs-common")
	if err := jalankanApt("update"); err != nil {
		return errors.New("daftar paket Debian tidak bisa diambil. Periksa sambungan internet STB")
	}
	return jalankanApt("-y", "--no-install-recommends", "install", "nfs-common")
}

// ujiTulis memastikan lokasi bisa ditulisi dan pemilik berkasnya bisa diganti, seperti yang dilakukan image database saat mulai.
func ujiTulis(titik string) error {
	f, err := os.CreateTemp(titik, ".azzura-uji-")
	if err != nil {
		return fmt.Errorf("lokasi ini tidak bisa ditulisi. Kalau NAS, izinkan alamat STB menulis dan matikan root squash: %w", err)
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString("uji")
	if err = errorPertama(err, f.Sync(), f.Close()); err != nil {
		return fmt.Errorf("lokasi ini tidak bisa ditulisi: %w", err)
	}
	if err := os.Chown(f.Name(), 70, 70); err == nil {
		if s, err := perintahRoot("stat", "-c", "%u:%g", f.Name()); err == nil && s == "70:70" {
			return nil
		}
	}
	return errors.New("pemilik berkas di lokasi ini tidak bisa diubah, padahal database membutuhkannya. Di NAS, setel ekspor NFS-nya ke no_root_squash (di Synology: Squash, No mapping)")
}

func buatTautan(l *Lokasi) error {
	for _, t := range tautanLokasi(l) {
		if err := os.MkdirAll(filepath.Dir(t), 0o755); err != nil {
			return err
		}
		if err := os.Symlink(folderUnit+"/"+unitLokasi+".service", t); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	_, err := perintahRoot("systemctl", "daemon-reload")
	return err
}

func lepasLokasi(l *Lokasi) error {
	titik, m := FolderLokasi+"/"+l.Nama, buatMesinLokasi()
	if m.Terpasang(l.Nama) {
		fmt.Println("Melepas " + l.Nama)
		if s, err := perintahRoot("umount", titik); err != nil {
			if strings.Contains(s, "busy") {
				return errors.New("lokasi ini masih dipakai program lain di STB, jadi belum dilepas")
			}
			return err
		}
	}
	for _, t := range tautanLokasi(l) {
		_ = os.Remove(t)
		if strings.HasSuffix(filepath.Dir(t), ".device.wants") {
			_ = os.Remove(filepath.Dir(t))
		}
	}
	_, _ = perintahRoot("chattr", "-i", titik)
	_ = os.Remove(titik) // hanya terhapus kalau kosong
	_, err := perintahRoot("systemctl", "daemon-reload")
	return err
}

// nyalakanPemakai menyalakan container yang datanya ada di lokasi ini. Yang masih jalan dengan sambungan lama dimulai ulang.
func nyalakanPemakai(nama string, baru bool) error {
	if _, err := exec.LookPath("podman"); err != nil {
		return nil
	}
	s, err := perintahRoot("podman", "ps", "-a", "--filter", "label="+labelLokasi+"="+nama, "--filter", "restart-policy=always", "--format", "{{.Names}} {{.State}}")
	if err != nil {
		return err
	}
	// Lewat soket, bukan perintah podman: container yang dinyalakan dari sini akan mewarisi prioritas rendah unit ini
	// dan ikut dihentikan begitu unitnya selesai.
	w := buatPodman(soketPodman)
	ctx, batal := context.WithTimeout(context.Background(), 3*time.Minute)
	defer batal()
	var gagal error
	for _, b := range strings.Split(s, "\n") {
		c, keadaan, ada := strings.Cut(strings.TrimSpace(b), " ")
		if !ada || !strings.HasPrefix(c, awalanPlugin) && !strings.HasPrefix(c, awalanMaria) || keadaan == "running" && !baru {
			continue
		}
		fmt.Println("Menyalakan " + c)
		aksi := map[bool]string{true: "ulang", false: "mulai"}[keadaan == "running"]
		if err := w.Aksi(ctx, c, aksi); err != nil {
			gagal = err
		}
	}
	return gagal
}

// ---- memindahkan data ----

var polaJalurData = regexp.MustCompile(`^(?:/srv/plugin/[a-z][a-z0-9-]{1,30}|/srv/mariadb/[a-z][a-z0-9-]{0,19}/data|/srv/penyimpanan/([a-z][a-z0-9]{0,19})/(?:azzura-plugin|azzura-mariadb)/[a-z][a-z0-9-]{0,30})$`)

func salinRoot(folder string) error {
	b, err := os.ReadFile(filepath.Join(folder, berkasSalin))
	if err != nil {
		return err
	}
	var t TugasSalin
	if err := json.Unmarshal(b, &t); err != nil {
		return err
	}
	m := buatMesinLokasi()
	for _, x := range []string{t.Dari, t.Ke} {
		c := polaJalurData.FindStringSubmatch(x)
		if c == nil {
			return fmt.Errorf("folder %q bukan folder data", potong(x, 100))
		}
		if c[1] != "" && !m.Terpasang(c[1]) {
			return fmt.Errorf("lokasi %s sedang tidak tersambung", c[1])
		}
		if nyata, err := filepath.EvalSymlinks(path.Dir(x)); err == nil && nyata != path.Dir(x) {
			return fmt.Errorf("folder %s berisi tautan ke tempat lain", x)
		}
	}
	return salinFolder(t.Dari, t.Ke)
}

// salinFolder menyalin satu folder data, memeriksa isinya, baru memberinya nama yang sebenarnya. Aslinya tidak diubah.
func salinFolder(dari, ke string) error {
	if l, _ := os.ReadDir(ke); len(l) > 0 {
		return fmt.Errorf("folder tujuan %s sudah berisi", ke)
	}
	besar, err := besarFolder(dari)
	if err != nil {
		return err
	}
	induk, sementara := filepath.Dir(ke), ke+".sementara"
	if err := os.MkdirAll(induk, 0o700); err != nil {
		return err
	}
	if _, _, bebas, err := ukuranDisk(induk); err != nil {
		return err
	} else if bebas < besar+besar/10+64<<20 {
		return fmt.Errorf("tempatnya tidak cukup: datanya %d MB, sisa di tujuan %d MB", besar>>20, bebas>>20)
	}
	if err := os.RemoveAll(sementara); err != nil {
		return err
	}
	beres := false
	defer func() {
		if !beres {
			_ = os.RemoveAll(sementara)
		}
	}()
	fmt.Printf("Menyalin %d MB\n", besar>>20)
	if _, err := perintahRoot("cp", "-a", "--", dari, sementara); err != nil {
		return err
	}
	if _, err := perintahRoot("sync", "-f", sementara); err != nil {
		return err
	}
	fmt.Println("Memeriksa hasil salinan")
	if err := samaFolder(dari, sementara); err != nil {
		return err
	}
	_ = os.Remove(ke) // folder kosong yang sudah ada
	if err := os.Rename(sementara, ke); err != nil {
		return err
	}
	beres = true
	_, err = perintahRoot("sync", "-f", ke)
	return err
}

func besarFolder(d string) (n uint64, err error) {
	err = filepath.WalkDir(d, func(_ string, e fs.DirEntry, err error) error {
		if err != nil || !e.Type().IsRegular() {
			return err
		}
		i, err := e.Info()
		if err == nil {
			n += uint64(i.Size())
		}
		return err
	})
	return n, err
}

// samaFolder membandingkan dua folder berkas demi berkas: nama, jenis, izin, dan isinya.
func samaFolder(a, b string) error {
	hitung := func(d string) (n int, err error) {
		err = filepath.WalkDir(d, func(string, fs.DirEntry, error) error { n++; return nil })
		return n, err
	}
	err := filepath.WalkDir(a, func(f string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(a, f)
		if err != nil {
			return err
		}
		x, err := e.Info()
		if err != nil {
			return err
		}
		y, err := os.Lstat(filepath.Join(b, rel))
		if err != nil || x.Mode() != y.Mode() || x.Mode().IsRegular() && x.Size() != y.Size() {
			return fmt.Errorf("salinan %s tidak sama dengan aslinya", rel)
		}
		if !x.Mode().IsRegular() {
			return nil
		}
		return samaBerkas(f, filepath.Join(b, rel), rel)
	})
	if err != nil {
		return err
	}
	n, _ := hitung(a)
	if k, _ := hitung(b); n != k {
		return errors.New("jumlah berkas di salinan tidak sama dengan aslinya")
	}
	return nil
}

func samaBerkas(a, b, nama string) error {
	x, err := os.Open(a)
	if err != nil {
		return err
	}
	defer x.Close()
	y, err := os.Open(b)
	if err != nil {
		return err
	}
	defer y.Close()
	p, q := make([]byte, 256<<10), make([]byte, 256<<10)
	for {
		n, e1 := io.ReadFull(x, p)
		k, e2 := io.ReadFull(y, q)
		if !bytes.Equal(p[:n], q[:k]) {
			return fmt.Errorf("isi salinan %s tidak sama dengan aslinya", nama)
		}
		selesai := func(e error) bool { return errors.Is(e, io.EOF) || errors.Is(e, io.ErrUnexpectedEOF) }
		switch {
		case selesai(e1) && selesai(e2):
			return nil
		case e1 != nil && !selesai(e1):
			return e1
		case e2 != nil && !selesai(e2):
			return e2
		case e1 != nil || e2 != nil:
			return fmt.Errorf("isi salinan %s tidak sama dengan aslinya", nama)
		}
	}
}
