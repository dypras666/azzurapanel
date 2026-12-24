package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Mode desktop menampilkan satu halaman web layar penuh di HDMI, untuk dipakai dengan keyboard dan mouse USB.
// Bentuknya plugin jenis layar: halamannya (meja berikon, menu Mulai, dok, jendela) dibawa plugin dan bisa diperbarui
// dari katalog tanpa menunggu rilis panel. Aplikasi dibuka sebagai jendela (iframe) di halaman itu, jadi tetap hanya
// satu browser yang berjalan.
//
// Yang dibawa plugin hanya halaman web. Mesinnya tetap milik panel dan tidak bisa diubah manifes: paket cage (penampil
// Wayland untuk satu program) dan cog (WPE WebKit), serta layanan azzuradesktop.service. Jadi plugin dari katalog
// tidak pernah bisa memasang paket Debian atau layanan lain.
// Diukur di STB S905X dengan RAM 2 GB: sekitar 240 MB RAM saat menampilkan halaman panel dengan GPU, dan CPU diam di 0%
// selama halamannya tidak beranimasi. Tanpa GPU (pixman) lebih boros: 313 MB dan 64% satu inti.
// Profil dan cache browser ada di RAM (/run), jadi microSD tidak ditulisi.

const (
	unitDesktop   = "azzuradesktop.service"
	berkasDesktop = "desktop.alamat" // disalin azzuradesktop.service ke /run saat menyala
	maksBerkasWeb = 16
)

var polaBerkasWeb = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,40}\.(?:html|css|js|svg|png)$`)

// pluginLayar memberi plugin yang sedang memakai layar HDMI, atau nil.
func (p *Panel) pluginLayar() *PluginTerpasang {
	for _, x := range p.pluginTerpasang() {
		if x.Manifes.Jenis == "layar" && x.Aktif {
			return x
		}
	}
	return nil
}

// alamatDesktop memberi alamat yang ditampilkan di layar: pilihan pemilik STB, atau beranda plugin.
func (p *Panel) alamatDesktop(x *PluginTerpasang) string {
	if x != nil && x.Setelan["alamat"] != "" {
		return x.Setelan["alamat"]
	}
	return p.alamatBeranda()
}

// alamatBeranda adalah halaman plugin layar: jam dan ikon aplikasi di STB ini.
func (p *Panel) alamatBeranda() string { return fmt.Sprintf("http://127.0.0.1:%d/layar/", p.port) }

// dariLayar benar kalau permintaan datang dari browser di STB ini sendiri, bukan dari jaringan atau tunnel.
func dariLayar(r *http.Request) bool {
	a, err := netip.ParseAddrPort(r.RemoteAddr)
	return err == nil && a.Addr().Unmap().IsLoopback() && !dariTunnel(r)
}

// layaniLayar memberi halaman plugin layar (/layar/...) dan isi berandanya (/layar.json).
// Belum ada yang login di layar HDMI, jadi hanya dijawab untuk browser di STB ini sendiri.
func (p *Panel) layaniLayar(w http.ResponseWriter, r *http.Request) {
	if !dariLayar(r) {
		tulisGalat(w, galat(403, "beranda hanya untuk layar STB ini"))
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		tulisGalat(w, galat(405, "alamat ini hanya bisa dibuka, bukan dikirimi data"))
		return
	}
	if r.URL.Path == "/layar.json" {
		tulisJSON(w, 200, map[string]any{"host": p.host, "aplikasi": p.pilihanDesktop()[1:]})
		return
	}
	x, nama := p.pluginLayar(), cmp.Or(strings.TrimPrefix(r.URL.Path, "/layar/"), "index.html")
	if x == nil {
		tulisGalat(w, galat(404, "Mode Desktop belum dipasang atau sedang mati. Pasang dari halaman Plugin di panel"))
		return
	}
	// Hanya nama yang tercatat di manifes yang dibuka, jadi alamatnya tidak bisa menunjuk berkas lain.
	if _, ada := x.Manifes.Web[nama]; !ada {
		tulisGalat(w, galat(404, "halaman tidak ada"))
		return
	}
	b, err := os.ReadFile(filepath.Join(p.folderSkrip, x.Manifes.ID, "web", nama))
	if err != nil {
		tulisGalat(w, galat(404, "halaman %s hilang dari STB. Pasang ulang plugin %s", nama, x.Manifes.Nama))
		return
	}
	w.Header().Set("Content-Type", jenisWeb[path.Ext(nama)])
	w.Header().Set("Cache-Control", "no-cache")
	if r.Method == http.MethodGet {
		_, _ = w.Write(b)
	}
}

// cekAlamatDesktop hanya menerima alamat web biasa. Alamat ini menjadi satu isian perintah browser di layar.
func cekAlamatDesktop(s string) error {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(s, " \"'\\`$\n\r\t") {
		return galat(400, "alamat %q tidak sah. Contoh yang benar: http://127.0.0.1:3000/", s)
	}
	return nil
}

// tulisDesktop menaruh alamat untuk layanan layar. Hasilnya true kalau isinya berubah.
func (p *Panel) tulisDesktop(alamat string) (bool, error) {
	b, tujuan := []byte(alamat+"\n"), filepath.Join(p.folder, berkasDesktop)
	if lama, err := os.ReadFile(tujuan); err == nil && bytes.Equal(lama, b) {
		return false, nil
	}
	if err := tulisUtuh(tujuan, b); err != nil {
		return false, fmt.Errorf("alamat layar gagal ditulis: %w", err)
	}
	return true, nil
}

// pilihanDesktop memberi yang bisa dibuka dari layar: beranda, panel ini, pengelola berkas (kalau pluginnya aktif), dan aplikasi yang punya port.
func (p *Panel) pilihanDesktop() []map[string]any {
	out := []map[string]any{{"nama": "Beranda", "alamat": p.alamatBeranda()}, {"nama": "AzzuraPanel", "alamat": fmt.Sprintf("http://127.0.0.1:%d/", p.port)}}
	if slices.Contains(p.halamanAktif(), "fm") { // pengelola berkas hanya ada selama plugin AzzrFileManager aktif
		out = append(out, map[string]any{"nama": "Berkas", "alamat": fmt.Sprintf("http://127.0.0.1:%d/#/fm", p.port)})
	}
	if p.modulAktif("aplikasi") {
		for _, s := range p.semuaSpek() {
			if s.Port > 0 {
				out = append(out, map[string]any{"nama": s.Nama, "alamat": fmt.Sprintf("http://127.0.0.1:%d/", s.Port)})
			}
		}
	}
	return out
}

// periksaWeb memeriksa daftar halaman di manifes plugin layar.
func periksaWeb(m *Manifes) error {
	if len(m.Web) == 0 || len(m.Web) > maksBerkasWeb || m.Web["index.html"].SHA256 == "" {
		return fmt.Errorf("plugin layar harus membawa index.html dan paling banyak %d berkas web", maksBerkasWeb)
	}
	for n, b := range m.Web {
		if !polaBerkasWeb.MatchString(n) || !polaHash.MatchString(b.SHA256) || b.Ukuran <= 0 || b.Ukuran > maksSkrip {
			return fmt.Errorf("berkas web %q tidak sah", potong(n, 40))
		}
	}
	return nil
}

// ambilWeb memberi satu halaman plugin layar yang isinya persis seperti yang dicatat katalog.
func (p *Panel) ambilWeb(ctx context.Context, m *Manifes, nama string) ([]byte, error) {
	catat := m.Web[nama]
	cocok := func(b []byte) bool {
		h := sha256.Sum256(b)
		return len(b) == catat.Ukuran && hex.EncodeToString(h[:]) == catat.SHA256
	}
	jalur := m.ID + "/web/" + nama
	if b, err := pluginBawaan.ReadFile("plugin/" + jalur); err == nil && cocok(b) {
		return b, nil
	}
	if alamatPlugin == "" {
		return nil, galat(502, "halaman %s milik plugin %s tidak ada di panel ini", nama, m.Nama)
	}
	r, err := ambilHTTP(ctx, alamatPlugin+"/"+jalur, "")
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, maksSkrip+1))
	if err != nil {
		return nil, galat(502, "halaman %s milik plugin %s tidak terunduh sampai selesai", nama, m.Nama)
	}
	if !cocok(b) {
		return nil, galat(502, "halaman %s milik plugin %s berbeda dari yang dicatat katalog, jadi tidak dipasang", nama, m.Nama)
	}
	return b, nil
}

// pasangWeb menaruh halaman plugin layar di STB dan membuang halaman versi lama yang sudah tidak dipakai.
func (p *Panel) pasangWeb(ctx context.Context, m *Manifes) error {
	isi := map[string][]byte{}
	for nama := range m.Web { // semuanya diambil dulu, supaya pembaruan yang gagal di tengah tidak meninggalkan halaman campuran
		b, err := p.ambilWeb(ctx, m, nama)
		if err != nil {
			return err
		}
		isi[nama] = b
	}
	folder := filepath.Join(p.folderSkrip, m.ID, "web")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	for nama, b := range isi {
		f := filepath.Join(folder, nama)
		if err := errorPertama(tulisUtuh(f, b), os.Chmod(f, 0o644)); err != nil {
			return err
		}
	}
	lama, _ := os.ReadDir(folder)
	for _, f := range lama {
		if _, ada := isi[f.Name()]; !ada {
			_ = os.Remove(filepath.Join(folder, f.Name()))
		}
	}
	return nil
}

// nyalakanLayar menyalakan layar HDMI untuk satu plugin, atau mengganti halamannya kalau sudah menyala.
// Paket browsernya dipasang dulu kalau belum ada.
func (p *Panel) nyalakanLayar(ctx context.Context, x *PluginTerpasang, lapor func(string)) error {
	for _, y := range p.pluginTerpasang() {
		if y.Manifes.Jenis == "layar" && y.Aktif && y.Manifes.ID != x.Manifes.ID {
			return galat(409, "layar HDMI sedang dipakai plugin %s. Matikan dulu plugin itu", y.Manifes.Nama)
		}
	}
	alamat := p.alamatDesktop(x)
	if err := cekAlamatDesktop(alamat); err != nil {
		return err
	}
	berubah, err := p.tulisDesktop(alamat)
	if err != nil {
		return err
	}
	p.kunciModul.Lock()
	defer p.kunciModul.Unlock()
	if !p.modulAktif("desktop") {
		return p.nyalakanModul(ctx, []string{"desktop"}, lapor)
	}
	if berubah {
		lapor("Mengganti halaman di layar")
		return p.mesinPlugin.Segarkan(ctx, unitDesktop, false)
	}
	return nil
}

// matikanLayar menghentikan browser di HDMI. Paketnya tetap terpasang, jadi menyalakannya lagi cepat.
// Untuk melegakan penyimpanan, paketnya dicopot dengan modul_copot.
func (p *Panel) matikanLayar(ctx context.Context) error {
	p.kunciModul.Lock()
	defer p.kunciModul.Unlock()
	if err := p.mesinPlugin.Unit(ctx, []string{unitDesktop}, false); err != nil {
		return err
	}
	return p.simpan.Ubah(func(d *Data) error {
		if !slices.Contains(d.ModulMati, "desktop") {
			d.ModulMati = append(d.ModulMati, "desktop")
		}
		return nil
	})
}
