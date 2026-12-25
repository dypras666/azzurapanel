package main

import (
	"context"
	"math"
	"sort"
	"time"
)

// Proses tiruan untuk mode demo: container, aplikasi, dan server MariaDB contoh, ditambah beberapa proses sistem.
func (d *demo) Proses(context.Context) (*cuplikan, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	kini := time.Now()
	c := &cuplikan{t: kini, selang: 3, inti: 4, proses: map[int]*Proses{}}
	pid := 300
	tambah := func(jenis, milik, unit, nama, perintah string, memori uint64, cpu float64, utas int, mulai time.Time) {
		pid += 37
		// Tiap proses bergoyang sendiri, supaya urutannya berubah seperti di server sungguhan.
		goyang := 1 + 0.6*math.Sin(float64(kini.Unix())/7+float64(pid))
		c.proses[pid] = &Proses{PID: pid, Nama: nama, Perintah: perintah, Jenis: jenis, Milik: milik, kunci: unit, CPU: bulat1(cpu * goyang), Memori: memori, Utas: utas, Jalan: int64(kini.Sub(mulai).Seconds())}
	}
	tambah("sistem", "Sistem", "", "systemd", "systemd", 9*mb, 0.1, 1, d.mulai)
	tambah("kernel", "Kernel Linux", "", "kswapd0", "kswapd0", 0, 0.2, 1, d.mulai)
	tambah("layanan", "systemd-journald", "systemd-journald.service", "systemd-journal", "systemd-journald", 11*mb, 0.2, 1, d.mulai)
	tambah("layanan", "ssh", "ssh.service", "sshd", "sshd", 6*mb, 0, 1, d.mulai)
	tambah("panel", "AzzuraPanel", "azzurapanel.service", "azzurapanel", "azzurapanel", 24*mb, 1.1, 9, d.mulai)
	tambah("layanan", "azzurapanel-tunnel", "azzurapanel-tunnel.service", "cloudflared", "cloudflared tunnel", 31*mb, 0.8, 11, d.mulai)
	server := make([]string, 0, len(d.maria))
	for n := range d.maria {
		server = append(server, n)
	}
	sort.Strings(server)
	for _, n := range server {
		if x := d.maria[n]; x.Keadaan == "jalan" {
			if n == serverUtama {
				tambah("layanan", "mariadb", unitMaria, "mariadbd", "mariadbd", x.Memori, x.CPU, 14, d.mulai)
			} else {
				tambah("layanan", "mariadb-"+n, "", "mariadbd", "mariadbd", x.Memori, x.CPU, 12, d.mulai)
			}
		}
	}
	for _, w := range d.wadah {
		if w.Keadaan == "jalan" {
			tambah(jenisContainer, w.Nama, "", "conmon", "conmon", 2*mb, 0, 1, w.Mulai)
			tambah(jenisContainer, w.Nama, "", w.Nama, w.Nama, w.Memori, w.CPU, 7, w.Mulai)
		}
	}
	app := make([]string, 0, len(d.app))
	for n := range d.app {
		app = append(app, n)
	}
	sort.Strings(app)
	for _, n := range app {
		x, unit := d.app[n], "azzura-app@"+n+".service"
		s, _ := mesinDemo{d}.spek(n)
		switch {
		case x.Keadaan != "jalan":
		case s.Jenis == appNext:
			tambah("aplikasi", n, unit, "azzuranext", "azzuranext /srv/aplikasi/"+n, 7*mb, x.CPU/3, 5, x.Mulai)
			tambah("aplikasi", n, unit, "node", "node masuk.mjs", x.Memori-7*mb, x.CPU*2/3, 11, x.Mulai)
		case s.Jenis == appGo:
			tambah("aplikasi", n, unit, n, n, x.Memori, x.CPU, 7, x.Mulai)
		case s.Jenis == appPHP:
			tambah("aplikasi", n, unit, "azzuraphp", "azzuraphp "+n, 9*mb, x.CPU/5, 9, x.Mulai)
			tambah("aplikasi", n, unit, "php-fpm", "php-fpm: master process", 14*mb, 0, 1, x.Mulai)
			tambah("aplikasi", n, unit, "php-fpm", "php-fpm: pool situs", x.Memori-23*mb, x.CPU*4/5, 1, x.Mulai)
		default:
			tambah("aplikasi", n, unit, "bun", "bun run index.js", x.Memori, x.CPU, 6, x.Mulai)
		}
	}
	return c, nil
}
