package main

import (
	"net"
	"net/netip"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
)

// semuaPendengar membaca port yang sedang ditunggui program di STB, kecuali yang hanya melayani container.
func semuaPendengar() []pendengar {
	out := []pendengar{}
	for _, f := range []string{"tcp", "tcp6", "udp", "udp6"} {
		b, _ := os.ReadFile("/proc/net/" + f)
		out = append(out, uraiSoket(f[:3], string(b))...)
	}
	jembatan := []netip.Addr{}
	l, _ := net.Interfaces()
	for _, x := range l {
		if strings.HasPrefix(x.Name, "podman") {
			a, _ := x.Addrs()
			for _, y := range a {
				if n, err := netip.ParsePrefix(y.String()); err == nil {
					jembatan = append(jembatan, n.Addr())
				}
			}
		}
	}
	return slices.DeleteFunc(out, func(x pendengar) bool { return slices.Contains(jembatan, x.Alamat) })
}

// programSoket mencocokkan nomor soket dengan nama programnya. Dari kotak pasir panel sebagian besar tidak terbaca.
func programSoket() map[string]string {
	out := map[string]string{}
	l, _ := filepath.Glob("/proc/[0-9]*")
	for _, d := range l {
		fd, _ := os.ReadDir(d + "/fd")
		nama := ""
		for _, x := range fd {
			s, err := os.Readlink(d + "/fd/" + x.Name())
			if os.IsPermission(err) {
				break
			}
			if s, ok := strings.CutPrefix(s, "socket:["); ok {
				if nama == "" {
					b, _ := os.ReadFile(d + "/comm")
					nama = strings.TrimSpace(string(b))
				}
				// Soket yang dibukakan systemd juga dipegang systemd. Nama program yang memakainya lebih berguna.
				if s = strings.TrimSuffix(s, "]"); out[s] == "" || out[s] == "systemd" {
					out[s] = nama
				}
			}
		}
	}
	return out
}

func namaUID(uid string) string {
	if uid == "0" {
		return ""
	}
	u, err := user.LookupId(uid)
	if err != nil {
		return ""
	}
	return u.Username
}

// portSSHJalan memberi port yang benar-benar sedang ditunggui sshd. Kosong saat STB baru menyala, karena sshd belum jalan.
func portSSHJalan() []int {
	out, program := []int{}, programSoket()
	for _, x := range semuaPendengar() {
		if n := program[x.inode]; x.Proto == "tcp" && !x.Alamat.IsLoopback() && (n == "sshd" || n == "dropbear") {
			out = append(out, x.Port)
		}
	}
	return out
}
