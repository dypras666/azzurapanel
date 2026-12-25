package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// lokasiDemo meniru disk USB dan NAS dengan folder biasa di data demo.
type lokasiDemo struct {
	folder string
	mu     sync.Mutex
	putus  map[string]bool
	gagal  error // dipakai uji: pekerjaan berikutnya gagal
}

func (d *lokasiDemo) Disk() []DiskLuar {
	return []DiskLuar{
		{Alat: "sda1", UUID: "3b1f0c52-7d1e-4c7a-9a55-0c2f7e9d1a10", FS: "ext4", Label: "data", Merek: "Contoh SSD", Ukuran: 240 << 30, Bisa: true},
		{Alat: "sdb1", UUID: "7A2C-91EF", FS: "exfat", Label: "FLASHDISK", Merek: "Contoh Flash", Ukuran: 32 << 30,
			Alasan: "formatnya exfat, yang tidak bisa menyimpan pemilik dan izin berkas. Database butuh ext4. Salin dulu isinya, lalu format ulang ke ext4"},
	}
}

func (d *lokasiDemo) Terpasang(nama string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := os.Stat(filepath.Join(d.folder, nama))
	return err == nil && !d.putus[nama]
}

func (d *lokasiDemo) Ukur(string) (total, bebas uint64, err error) { return 240 << 30, 171 << 30, nil }

func (d *lokasiDemo) Kerjakan(ctx context.Context, kerja string, lapor func(string)) error {
	d.mu.Lock()
	gagal := d.gagal
	d.mu.Unlock()
	if gagal != nil {
		return gagal
	}
	if kerja == "salin" {
		lapor("Menyalin 48 MB")
		jeda(ctx, 700)
		lapor("Memeriksa hasil salinan")
		jeda(ctx, 500)
		return d.salin()
	}
	apa, nama, _ := strings.Cut(kerja, "-")
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.putus, nama)
	if apa == "lepas" {
		_ = os.Remove(filepath.Join(d.folder, nama))
		return nil
	}
	lapor("Memasang " + nama)
	jeda(ctx, 500)
	return os.MkdirAll(filepath.Join(d.folder, nama), 0o755)
}

// salin menerjemahkan jalur STB di berkas tugas ke folder demo.
func (d *lokasiDemo) salin() error {
	b, err := os.ReadFile(filepath.Join(filepath.Dir(d.folder), berkasSalin))
	if err != nil {
		return err
	}
	var t TugasSalin
	if err := json.Unmarshal(b, &t); err != nil {
		return err
	}
	ke := func(s string) string {
		for _, x := range [][2]string{{FolderLokasi, d.folder}, {FolderPlugin, filepath.Join(filepath.Dir(d.folder), "contoh-plugin")}, {folderMaria, filepath.Join(filepath.Dir(d.folder), "mariadb")}} {
			if r, ok := strings.CutPrefix(s, x[0]+"/"); ok {
				return filepath.Join(x[1], filepath.FromSlash(r))
			}
		}
		return s
	}
	dari, tujuan := ke(t.Dari), ke(t.Ke)
	if err := os.MkdirAll(dari, 0o755); err != nil {
		return err
	}
	_ = os.Remove(tujuan)
	return os.CopyFS(tujuan, os.DirFS(dari))
}

// Jalankan meniru jawaban PostgreSQL di dalam container.
func (d wadahDemo) Jalankan(ctx context.Context, id, _ string, _, env []string) (string, error) {
	jeda(ctx, 150)
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, err := d.cari(id); err != nil {
		return "", err
	}
	sql := strings.Join(env, "\n")
	switch {
	case strings.Contains(sql, "pg_promote"):
		if d.utama {
			return "sudah\n", nil
		}
		d.utama = true
		return "true\n", nil
	case strings.Contains(sql, "pg_is_in_recovery"):
		if d.utama {
			return "f||0\n", nil
		}
		return "t|streaming|0\n", nil
	case strings.Contains(sql, "pg_replication_slots s"):
		return "azzura_5b0c1d2e3f4a|t|192.0.2.21|streaming|0|reserved\n", nil
	}
	return "", nil
}
