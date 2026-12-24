package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

const (
	folderJalanWifi    = "/run/azzurawifi" // dibuat systemd (RuntimeDirectory), hanya bisa dibaca root
	berkasJaringanWifi = "/run/systemd/network/05-azzurawifi.network"
)

// wifiRoot dijalankan azzurawifi.service dan azzurawifi-pindai.service sebagai root.
func wifiRoot(folder, kata string) error {
	switch kata {
	case "nyala":
		return nyalakanWifiRoot(folder)
	case "mati":
		bersihkanWifi()
		return nil
	case "pindai":
		return pindaiRoot(folder)
	}
	return errors.New("perintah ini hanya untuk dipakai systemd")
}

func diam(nama string, arg ...string) {
	c, batal := context.WithTimeout(context.Background(), 20*time.Second)
	defer batal()
	_ = exec.CommandContext(c, nama, arg...).Run()
}

// adaWifi memastikan nama itu benar-benar perangkat WiFi, bukan kabel LAN.
func adaWifi(antarmuka string) bool {
	_, err := os.Stat("/sys/class/net/" + antarmuka + "/wireless")
	if err != nil {
		_, err = os.Stat("/sys/class/net/" + antarmuka + "/phy80211")
	}
	return polaAntarmuka.MatchString(antarmuka) && err == nil
}

// bersihkanWifi mengembalikan antarmuka WiFi ke keadaan mati: berkas jaringan, alamat, dan aturan beloknya dibuang.
// Antarmukanya dibaca dari berkas jaringan yang dulu ditulis, jadi tetap benar walau wifi.json sudah berubah.
func bersihkanWifi() {
	b, err := os.ReadFile(berkasJaringanWifi)
	_ = os.Remove(berkasJaringanWifi)
	if c, e := exec.LookPath("nft"); e == nil {
		k := exec.Command(c, "-f", "-")
		k.Stdin = strings.NewReader(cabutBelok + "\n")
		_ = k.Run()
	}
	if err != nil {
		return
	}
	diam("networkctl", "reload")
	for _, l := range strings.Split(string(b), "\n") {
		if a, ada := strings.CutPrefix(l, "Name="); ada && adaWifi(a) {
			diam("ip", "addr", "flush", "dev", a)
			diam("ip", "link", "set", a, "down")
		}
	}
}

func nyalakanWifiRoot(folder string) error {
	s, err := bacaWifi(filepath.Join(folder, berkasWifi))
	if err != nil {
		return fmt.Errorf("setelan WiFi tidak bisa dipakai: %w", err)
	}
	bersihkanWifi()
	if s.Mode == wifiMati {
		return nil
	}
	if !adaWifi(s.Antarmuka) {
		return fmt.Errorf("%s bukan perangkat WiFi di STB ini", s.Antarmuka)
	}
	program, naskah, berkas := "hostapd", naskahHostapd(s), "hostapd.conf"
	if s.Mode == wifiSambung {
		program, naskah, berkas = "wpa_supplicant", naskahSupplicant(s), "wpa.conf"
	} else if err := hotspotBebas(s.Antarmuka); err != nil {
		return err
	}
	jalur, err := exec.LookPath(program)
	if err != nil {
		return fmt.Errorf("%s belum terpasang", program)
	}
	berkas = filepath.Join(folderJalanWifi, berkas)
	if err := errors.Join(os.MkdirAll(folderJalanWifi, 0o700), os.WriteFile(berkas, []byte(naskah), 0o600)); err != nil {
		return err
	}
	if err := errors.Join(os.MkdirAll(filepath.Dir(berkasJaringanWifi), 0o755), os.WriteFile(berkasJaringanWifi, []byte(naskahJaringan(s)), 0o644)); err != nil {
		return err
	}
	if s.Mode == wifiHotspot {
		if c, e := exec.LookPath("nft"); e == nil {
			k := exec.Command(c, "-f", "-")
			k.Stdin = strings.NewReader(naskahBelok(s))
			if b, e := k.CombinedOutput(); e != nil {
				fmt.Println("aturan belok hotspot tidak terpasang, halaman sambutan tidak muncul sendiri:", strings.TrimSpace(string(b)))
			}
		}
	}
	// reload hanya membaca ulang berkas jaringan. Antarmuka lain, termasuk kabel LAN, tidak diatur ulang.
	diam("networkctl", "reload")
	diam("networkctl", "reconfigure", s.Antarmuka)
	// Proses ini berubah menjadi hostapd atau wpa_supplicant, jadi tidak ada yang tinggal di antaranya.
	arg := []string{program, berkas}
	if s.Mode == wifiSambung {
		arg = []string{program, "-i", s.Antarmuka, "-D", "nl80211", "-c", berkas}
	}
	return syscall.Exec(jalur, arg, os.Environ())
}

// hotspotBebas menolak kalau jaringan hotspot sudah dipakai antarmuka lain, supaya rute ke sana tidak tertukar.
func hotspotBebas(antarmuka string) error {
	l, _ := net.Interfaces()
	for _, x := range l {
		if x.Name == antarmuka {
			continue
		}
		a, _ := x.Addrs()
		for _, y := range a {
			if n, err := netip.ParsePrefix(y.String()); err == nil && n.Addr().Is4() && (jaringanHotspot.Masked().Contains(n.Addr()) || n.Masked().Contains(jaringanHotspot.Addr())) {
				return fmt.Errorf("jaringan %s sudah dipakai %s, jadi hotspot tidak dinyalakan", jaringanHotspot.Masked(), x.Name)
			}
		}
	}
	return nil
}

// pindaiRoot menulis jaringan WiFi di sekitar sebagai JSON ke keluarannya, yang dibaca panel.
func pindaiRoot(folder string) error {
	// Yang tersimpan dicoba lebih dulu, lalu yang lain: selama hotspot menyala, antarmukanya sering menolak memindai.
	pilihan := []string{}
	if s, err := bacaWifi(filepath.Join(folder, berkasWifi)); err == nil && adaWifi(s.Antarmuka) {
		pilihan = append(pilihan, s.Antarmuka)
	}
	l, _ := net.Interfaces()
	for _, x := range l {
		if adaWifi(x.Name) && !slices.Contains(pilihan, x.Name) {
			pilihan = append(pilihan, x.Name)
		}
	}
	err := errors.New("STB ini tidak punya WiFi")
	for i, x := range pilihan {
		b, e := pindaiAntarmuka(x)
		if e == nil {
			return json.NewEncoder(os.Stdout).Encode(map[string]any{"jaringan": uraiPindai(string(b))})
		}
		if i == 0 {
			err = e
		}
	}
	return err
}

func pindaiAntarmuka(antarmuka string) ([]byte, error) {
	// Perangkat yang tadinya mati dimatikan lagi setelah dipindai, supaya radionya tidak menyala tanpa dipakai.
	if x, err := net.InterfaceByName(antarmuka); err == nil && x.Flags&net.FlagUp == 0 {
		diam("ip", "link", "set", antarmuka, "up")
		defer diam("ip", "link", "set", antarmuka, "down")
	}
	c, batal := context.WithTimeout(context.Background(), 15*time.Second)
	defer batal()
	b, err := exec.CommandContext(c, "iw", "dev", antarmuka, "scan").CombinedOutput()
	if err != nil {
		if strings.Contains(string(b), "busy") {
			return nil, errors.New("perangkat WiFi sedang sibuk. Coba lagi beberapa detik lagi, atau matikan dulu hotspotnya")
		}
		return nil, fmt.Errorf("pemindaian gagal: %s", potong(strings.TrimSpace(string(b)), 200))
	}
	return b, nil
}
