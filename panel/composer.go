package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Composer memasang pustaka PHP yang tidak ikut di kode aplikasinya. Programnya satu berkas, diunduh sekali bersama mesin PHP,
// lalu dijalankan peluncur saat aplikasi disiapkan, di kotak pasir yang sama. Tidak ada yang tertinggal setelah selesai.

// composerTeruji sudah dicoba di STB, dengan sidik jari dari halaman rilisnya. Sama untuk semua prosesor. Diganti saat uji.
var composerTeruji = rilisProgram{"2.11.4", "https://github.com/composer/composer/releases/download/2.11.4/composer.phar", "564e8ef1c09f08d3e3244b652e61379ee5153a8ea014debce0490ac9f81ec8de", 3846884}

const (
	berkasMuat      = "vendor/autoload.php"     // baru ada setelah pustakanya terpasang
	tandaComposer   = folderKerja + "/composer" // sidik susunan yang terakhir dipasang, atau tandaTanpaKunci
	tandaTanpaKunci = "tanpa composer.lock"     // pemasangannya sedang berjalan, dan composer.lock yang muncul bukan milik kodenya
	memoriComposer  = 512                       // MB. Menyusun versi untuk proyek Laravel di STB hanya butuh 67 MB
)

// errMemoriComposer: Composer berhenti karena melewati memoriComposer.
var errMemoriComposer = errors.New("Composer kehabisan memori")

// sidikComposer berganti kalau pustaka yang harus dipasang bisa berbeda: composer.json, composer.lock, atau seri PHP-nya
// berganti. Kosong kalau aplikasinya tidak butuh Composer.
func sidikComposer(f fs.FS, seri string) (string, error) {
	b, err := fs.ReadFile(f, "composer.json")
	if err != nil {
		return "", nil
	}
	var x struct{ Require, Autoload any } // PHP bisa menulis objek kosong sebagai [], jadi bentuknya diperiksa sendiri
	if err := json.Unmarshal(b, &x); err != nil {
		return "", galat(400, "composer.json tidak terbaca: %v", err)
	}
	paket, _ := x.Require.(map[string]any)
	muat, _ := x.Autoload.(map[string]any)
	butuh := len(muat) > 0
	for n := range paket {
		butuh = butuh || strings.Contains(n, "/") // sisanya hanya syarat versi PHP dan ekstensinya
	}
	if !butuh {
		return "", nil
	}
	kunci, _ := fs.ReadFile(f, "composer.lock")
	h := sha256.New()
	fmt.Fprintf(h, "%s\n%d\n%s%s", seri, len(b), b, kunci)
	return hex.EncodeToString(h.Sum(nil)), nil
}

// vendorIkut dipanggil sebelum kode yang baru dibuka. Fungsi hasilnya menjawab setelah itu, apakah folder vendor datang bersama
// kodenya dan bukan sisa pemasangan sebelumnya. Sisa composer.lock dari pemasangan yang terputus ikut dibuang.
func vendorIkut(folder string) func() bool {
	tanda := filepath.Join(folder, filepath.FromSlash(tandaComposer))
	if b, _ := os.ReadFile(tanda); string(b) == tandaTanpaKunci {
		_, _ = os.Remove(filepath.Join(folder, "composer.lock")), os.Remove(tanda)
	}
	waktu := func() (t time.Time) {
		if st, err := os.Stat(filepath.Join(folder, filepath.FromSlash(berkasMuat))); err == nil {
			t = st.ModTime()
		}
		return t
	}
	lama := waktu()
	return func() bool { kini := waktu(); return !kini.IsZero() && !kini.Equal(lama) }
}

// pasangComposer memasang pustaka kalau belum ada, atau kalau susunannya berganti sejak terakhir dipasang. Folder vendor yang
// datang bersama kodenya dipakai apa adanya.
func pasangComposer(folder, seri string, ikut bool, lapor func(string, ...any), composer func(arg ...string) error) error {
	f, tanda := os.DirFS(folder), filepath.Join(folder, filepath.FromSlash(tandaComposer))
	sidik, err := sidikComposer(f, seri)
	if err != nil || sidik == "" {
		return err
	}
	lama, _ := os.ReadFile(tanda)
	bawaan := sidik + " bawaan" // folder vendor-nya dari kode, bukan dipasang di sini
	switch ada := adaBerkas(f, berkasMuat); {
	case ada && ikut:
		lapor("Pustaka Composer sudah ikut di kodenya")
		sidik = bawaan
	case ada && string(lama) == bawaan:
		lapor("Pustaka Composer tidak berubah")
		sidik = bawaan
	case ada && string(lama) == sidik:
		lapor("Pustaka Composer tidak berubah")
		// Kode barunya bisa membawa kelas baru, dan daftar paket Laravel dari PC di bootstrap/cache menyebut paket pengembangan
		// yang tidak ada di sini. Tanpa --no-dev, karena Composer mengikuti cara folder vendor-nya dipasang.
		if err := composer("dump-autoload", "--optimize"); err != nil {
			return err
		}
	default:
		_ = os.Remove(tanda) // kalau terputus di tengah, nanti diulang
		berkunci := adaBerkas(f, "composer.lock")
		if berkunci {
			lapor("Memasang pustaka dengan Composer")
		} else {
			lapor("Memasang pustaka dengan Composer. composer.lock tidak ada, jadi versinya disusun dulu di sini")
			_ = os.WriteFile(tanda, []byte(tandaTanpaKunci), 0o644)
		}
		err := composer("install", "--no-dev", "--no-progress", "--prefer-dist", "--optimize-autoloader")
		if !berkunci {
			// Yang dibuat di sini tidak disimpan. Kalau disimpan, paket yang nanti ditambahkan di composer.json akan ditolak.
			_, _ = os.Remove(filepath.Join(folder, "composer.lock")), os.Remove(tanda)
			if errors.Is(err, errMemoriComposer) {
				return galat(507, "menyusun versi pustakanya terlalu berat untuk STB ini. Jalankan composer update di PC, lalu sertakan berkas composer.lock di kodenya")
			}
		}
		if err != nil {
			return err
		}
	}
	return os.WriteFile(tanda, []byte(sidik), 0o644)
}

// envComposer berlaku untuk pemasangan dan perintah sekali jalan. Tidak ada yang bisa menjawab pertanyaannya, dan paket yang
// diunduh tidak ditulis dua kali ke kartu memori.
func envComposer(kerja string) []string {
	return []string{"COMPOSER_NO_INTERACTION=1", "COMPOSER_MEMORY_LIMIT=" + strconv.Itoa(memoriComposer) + "M",
		"COMPOSER_CACHE_DIR=" + kerja + "/cache", "COMPOSER_CACHE_READ_ONLY=1"}
}

// luncurkanComposer menjalankan Composer dengan PHP aplikasinya. Keluarannya masuk ke catatan pemasangan.
func luncurkanComposer(mesin, kerja string, env []string, catatan *os.File) func(arg ...string) error {
	return func(arg ...string) error {
		c := exec.Command(mesin+"/php", append([]string{mesin + "/composer"}, arg...)...)
		c.Env, c.Stdout, c.Stderr = append(envComposer(kerja), env...), catatan, catatan // variabel milik aplikasinya menang
		err := c.Run()
		_ = os.RemoveAll(kerja + "/cache")
		if err == nil {
			return nil
		}
		ekor := make([]byte, 4<<10)
		if st, e := catatan.Stat(); e == nil {
			n, _ := catatan.ReadAt(ekor, max(0, st.Size()-int64(len(ekor))))
			if strings.Contains(string(ekor[:n]), "Allowed memory size of "+strconv.Itoa(memoriComposer<<20)) {
				return errMemoriComposer
			}
		}
		return fmt.Errorf("composer %s gagal: %w", arg[0], err)
	}
}
