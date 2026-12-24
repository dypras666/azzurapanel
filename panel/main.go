package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const bantuan = `AzzuraPanel %s

Pakai:
  azzurapanel [pilihan]          menjalankan panel
  azzurapanel info               versi, alamat, dan keadaan panel
  azzurapanel kode               menampilkan kode awal untuk membuat sandi pertama
  azzurapanel reset-sandi        menghapus sandi panel dan verifikasi dua langkah, lalu menampilkan alamat untuk membuat sandi baru
  azzurapanel perbarui           memasang versi terbaru dari GitHub
  azzurapanel versi

Pilihan:
`

func main() {
	log.SetFlags(0) // waktu sudah dicatat oleh systemd
	f := flag.NewFlagSet("azzurapanel", flag.ExitOnError)
	folder := f.String("data", "/var/lib/azzurapanel", "folder data panel")
	alamat := f.String("http", ":8088", "alamat HTTP")
	aman := f.String("https", ":8443", "alamat HTTPS dengan sertifikat buatan sendiri, kosongkan untuk mematikan")
	soket := f.String("podman", "/run/podman/podman.sock", "soket Podman")
	demo := f.Bool("demo", false, "pakai data contoh, hanya bisa dibuka dari komputer ini")
	f.Usage = func() { fmt.Fprintf(f.Output(), bantuan, Versi); f.PrintDefaults() }
	kata, sisa := "", os.Args[1:]
	if len(sisa) > 0 && !strings.HasPrefix(sisa[0], "-") {
		kata, sisa = sisa[0], sisa[1:]
	}
	_ = f.Parse(sisa)
	var err error
	switch kata {
	case "":
		err = layani(*folder, *alamat, *aman, *soket, *demo)
	case "kode":
		err = tampilkanKode(*folder, false)
	case "reset-sandi", "lupa-sandi":
		err = resetSandi(*folder)
	case "info":
		err = infoPanel(*folder)
	case "perbarui":
		err = perbaruiRoot(*folder)
	case "modul", "optimasi", "firewall", "keamanan", "wifi": // dipanggil layanan azzuramodul@, azzuraoptimasi, azzurafirewall, azzurakeamanan, dan azzurawifi
		if err = sebagaiRoot(kata, f.Arg(0), *folder); err != nil {
			fmt.Println("GAGAL: " + err.Error()) // dibaca panel dari catatan layanannya
			os.Exit(1)
		}
	case "versi":
		fmt.Println(Versi)
	case "sehat": // dipakai pemasang untuk menunggu panel siap
		err = cekSehat(*alamat)
	case "app": // dipanggil layanan azzura-app@, azzura-siap@, dan azzura-bun@
		if f.NArg() != 2 {
			err = errors.New("perintah ini hanya untuk dipakai systemd")
			break
		}
		err = luncurkan(f.Arg(0), f.Arg(1))
	default:
		f.Usage()
		os.Exit(2)
	}
	if err != nil {
		log.Fatal("gagal: ", err)
	}
}

// cekSehat berhasil kalau panel di STB ini sudah menjawab.
func cekSehat(alamat string) error {
	_, port, err := net.SplitHostPort(alamat)
	if err != nil {
		return err
	}
	tujuan := "http://" + net.JoinHostPort("127.0.0.1", port) + "/sehat"
	if a := os.Getenv("AZZURA_ALAMAT"); a != "" {
		tujuan = a
	}
	r, err := (&http.Client{Timeout: 3 * time.Second}).Get(tujuan)
	if err != nil {
		return errors.New("panel belum menjawab")
	}
	r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("panel menjawab kode %d", r.StatusCode)
	}
	return nil
}

// sebagaiRoot mengerjakan yang butuh hak root penuh, di luar kotak pasir panel.
func sebagaiRoot(kata, arg, folder string) error {
	switch {
	case kata == "modul" && arg != "":
		return pasangModul(arg)
	case kata == "optimasi" && (arg == "nyala" || arg == "mati"):
		return setelMesin(arg == "mati")
	case kata == "firewall" && (arg == "nyala" || arg == "mati"):
		return firewallRoot(folder, arg)
	case kata == "keamanan" && arg == "":
		return keamananRoot(folder)
	case kata == "wifi" && arg == "siapkan": // dipakai pemasang, satu kali di pemasangan pertama
		s, err := siapkanWifiAwal(folder, (&Panel{}).antarmukaWifi())
		if err == nil {
			fmt.Println(s.SSID, s.SandiAwal)
		}
		return err
	case kata == "wifi":
		return wifiRoot(folder, arg)
	}
	return errors.New("perintah ini hanya untuk dipakai systemd")
}

func tampilkanKode(folder string, hapus bool) error {
	s, err := bukaSimpanan(folder)
	if err != nil {
		return err
	}
	if hapus {
		if err := s.Ubah(func(d *Data) error { d.Sandi, d.Sesi, d.DuaLangkah = nil, nil, nil; return nil }); err != nil {
			return err
		}
	} else if s.Lihat().Sandi != nil {
		return errors.New("panel sudah punya sandi. Kalau lupa, jalankan: azzurapanel lupa-sandi")
	}
	k, err := (&Panel{folder: folder, simpan: s}).kodeAwal()
	if err != nil {
		return err
	}
	fmt.Println(k)
	if hapus {
		fmt.Fprintln(os.Stderr, "Sandi dihapus. Jalankan: systemctl restart azzurapanel, lalu buka panel dan pakai kode di atas.")
	}
	return nil
}

func layani(folder, alamat, aman, soket string, demo bool) error {
	w := buatPodman(soket)
	x := alat{sistem: &sistemAsli{akar: "/"}, wadah: w, maria: &mariaPodman{podman: w}, mesin: buatMesin(), tunnel: buatCloudflared(FolderCloudflared, folder), folderApp: FolderAplikasi, folderBun: FolderBun,
		mesinPlugin: mesinPluginAsli{}, folderPlugin: FolderPlugin, folderSkrip: FolderSkrip, folderSistem: "/"}
	if demo {
		// Mode demo tidak pernah dibuka ke jaringan.
		for _, a := range []*string{&alamat, &aman} {
			if *a != "" {
				_, port, err := net.SplitHostPort(*a)
				if err != nil {
					return err
				}
				*a = net.JoinHostPort("127.0.0.1", port)
			}
		}
		var err error
		if alamatRegistri, err = registriDemo(); err != nil {
			return err
		}
		if alamatCloudflare, alamatACME, err = cloudflareDemo(); err != nil {
			return err
		}
		x = buatDemo().alat(folder)
		alamatPlugin = "" // katalog bawaan saja
	}
	p, err := buatPanel(folder, x)
	if err != nil {
		return err
	}
	p.demo = demo
	if _, port, err := net.SplitHostPort(alamat); err == nil {
		p.port, _ = strconv.Atoi(port)
	}
	if _, port, err := net.SplitHostPort(aman); err == nil {
		p.portAman, _ = strconv.Atoi(port)
	}
	if demo {
		if err := p.isiDemo(); err != nil {
			return err
		}
	}
	ctx, batal := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer batal()
	go p.Latar(ctx)
	if !demo {
		if err := p.layaniWAF(ctx); err != nil {
			log.Print("WAF tidak bisa disiapkan: ", err)
		}
	}

	server := func(a string) *http.Server {
		return &http.Server{Addr: a, Handler: p, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second, MaxHeaderBytes: 32 << 10,
			ErrorLog: log.New(tanpaBising{}, "", 0)}
	}
	gagal, jalan := make(chan error, 3), []*http.Server{server(alamat)}
	go func() { gagal <- jalan[0].ListenAndServe() }()
	if aman != "" {
		c, err := sertifikat(folder, p.host)
		if err != nil {
			return fmt.Errorf("sertifikat: %w", err)
		}
		h := server(aman)
		h.TLSConfig = &tls.Config{GetCertificate: p.pilihSertifikat(c), MinVersion: tls.VersionTLS12}
		jalan = append(jalan, h)
		go func() { gagal <- h.ListenAndServeTLS("", "") }()
	}
	if l, err := soketTunnel(); err != nil {
		return fmt.Errorf("soket tunnel: %w", err)
	} else if l != nil {
		h := server("")
		h.Handler = p.lewatTunnel()
		jalan = append(jalan, h)
		go func() { gagal <- h.Serve(l) }()
	}
	log.Printf("AzzuraPanel %s siap di http %s dan https %s", Versi, alamat, aman)
	select {
	case err := <-gagal:
		return err
	case <-ctx.Done():
	}
	tutup, batal2 := context.WithTimeout(context.Background(), 8*time.Second)
	defer batal2()
	for _, h := range jalan {
		_ = h.Shutdown(tutup)
	}
	return nil
}

// tanpaBising membuang pesan TLS yang muncul tiap kali browser menolak sertifikat buatan sendiri.
type tanpaBising struct{}

func (tanpaBising) Write(b []byte) (int, error) {
	if !strings.Contains(string(b), "TLS handshake error") {
		log.Print(strings.TrimSpace(string(b)))
	}
	return len(b), nil
}
