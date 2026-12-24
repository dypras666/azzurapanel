package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

const ujiShell = "AZZURA_UJI_SHELL"

func init() { // proses anak yang meniru azzuraterminal@.service
	if os.Getenv(ujiShell) != "" {
		fmt.Fprintln(os.Stderr, jalankanShell())
		os.Exit(1)
	}
}

// TestShell membuka terminal semu dan shell sungguhan, sebagai pengguna yang menjalankan uji ini.
func TestShell(t *testing.T) {
	t.Parallel()
	fd, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	sini, sana := os.NewFile(uintptr(fd[0]), "panel"), os.NewFile(uintptr(fd[1]), "layanan")
	c, err := net.FileConn(sini)
	sini.Close()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	anak := exec.Command(os.Args[0])
	anak.Env, anak.Stdin, anak.Stderr, anak.SysProcAttr = append(os.Environ(), ujiShell+"=1"), sana, os.Stderr, &syscall.SysProcAttr{Setsid: true}
	if err := anak.Start(); err != nil {
		t.Fatal(err)
	}
	sana.Close()
	berhenti := make(chan error, 1)
	go func() { berhenti <- anak.Wait() }()
	_ = c.SetDeadline(time.Now().Add(20 * time.Second))
	s, err := terimaShell(c.(*net.UnixConn), 91, 33)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	_ = s.f.SetReadDeadline(time.Now().Add(20 * time.Second))
	semua := ""
	sampai := func(cari string) {
		t.Helper()
		b := make([]byte, 4096)
		for !strings.Contains(semua, cari) {
			n, err := s.Read(b)
			if semua += string(b[:n]); err != nil {
				t.Fatalf("%q tidak muncul: %v\n%q", cari, err, semua)
			}
		}
	}
	ketik := func(x string) {
		t.Helper()
		if _, err := s.Write([]byte(x)); err != nil {
			t.Fatal(err)
		}
	}
	ketik("stty size; echo tanda=$" + tandaTerminal + "=$TERM\r")
	sampai("33 91")
	sampai("tanda=1=xterm-256color")
	if err := s.Ukuran(120, 40); err != nil {
		t.Fatal(err)
	}
	ketik("stty size\r")
	sampai("40 120")
	ketik("sleep 60\r") // Ctrl+C hanya sampai kalau shell-nya punya terminal kendali
	time.Sleep(300 * time.Millisecond)
	ketik("\x03")
	ketik("echo sele''sai\r")
	sampai("selesai")
	// Menutup pegangannya, misalnya karena tab browser ditutup, mengakhiri shell-nya.
	s.Close()
	select {
	case <-berhenti:
	case <-time.After(10 * time.Second):
		_ = anak.Process.Kill()
		t.Error("shell tidak berhenti setelah terminalnya ditutup")
	}
}

func TestShellRoot(t *testing.T) {
	t.Parallel()
	d := t.TempDir()
	tulis(t, d, "passwd", "daemon:x:1:1::/:/bin/false\nroot:x:0:0:root:/root:/bin/sh\n")
	if p, r := shellRoot(d + "/passwd"); p != "/bin/sh" || r != "/root" {
		t.Error(p, r)
	}
	tulis(t, d, "passwd", "root:x:0:0:root:/akar:/bin/tidak-ada\n")
	if p, r := shellRoot(d + "/passwd"); p != "/bin/sh" || r != "/akar" {
		t.Error(p, r)
	}
}
