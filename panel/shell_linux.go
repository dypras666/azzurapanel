package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func ioctl(fd, minta uintptr, isi unsafe.Pointer) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, minta, uintptr(isi)); e != 0 {
		return e
	}
	return nil
}

// ---- sisi panel ----

// shellPty adalah pegangan terminal semu yang diserahkan azzuraterminal@.service ke panel.
type shellPty struct{ f *os.File }

func (s *shellPty) Read(b []byte) (int, error) { return s.f.Read(b) } // EIO berarti shell-nya sudah selesai
func (s *shellPty) Close() error               { return s.f.Close() }

func (s *shellPty) Write(b []byte) (int, error) {
	_ = s.f.SetWriteDeadline(time.Now().Add(5 * time.Second))
	n, err := s.f.Write(b)
	if errors.Is(err, os.ErrDeadlineExceeded) {
		err = errShellSibuk
	}
	return n, err
}

func (s *shellPty) Ukuran(kolom, baris int) error {
	u := [4]uint16{uint16(baris), uint16(kolom)}
	c, err := s.f.SyscallConn()
	if err != nil {
		return err
	}
	var gagal error
	if err := c.Control(func(fd uintptr) { gagal = ioctl(fd, syscall.TIOCSWINSZ, unsafe.Pointer(&u)) }); err != nil {
		return err
	}
	return gagal
}

func bukaShell(ctx context.Context, kolom, baris int) (Shell, error) {
	c, err := (&net.Dialer{}).DialContext(ctx, "unix", SoketTerminal)
	if err != nil {
		return nil, galat(502, "layanan terminal tidak menjawab. Matikan lalu nyalakan lagi bagian Terminal di halaman Plugin")
	}
	defer c.Close()
	if t, ada := ctx.Deadline(); ada {
		_ = c.SetDeadline(t)
	}
	s, err := terimaShell(c.(*net.UnixConn), kolom, baris)
	if err != nil {
		return nil, galat(502, "shell tidak bisa dibuka. Penyebabnya ada di log: journalctl -u 'azzuraterminal@*'")
	}
	return s, nil
}

// terimaShell mengambil pegangan pty, mengatur ukuran layarnya, lalu mempersilakan shell-nya mulai.
func terimaShell(c *net.UnixConn, kolom, baris int) (*shellPty, error) {
	b, oob := make([]byte, 1), make([]byte, syscall.CmsgSpace(4))
	_, n, _, _, err := c.ReadMsgUnix(b, oob)
	if err != nil {
		return nil, err
	}
	m, err := syscall.ParseSocketControlMessage(oob[:n])
	if err != nil || len(m) != 1 {
		return nil, errors.New("pegangan terminal tidak dikirim")
	}
	fd, err := syscall.ParseUnixRights(&m[0])
	if err != nil || len(fd) != 1 {
		return nil, errors.New("pegangan terminal tidak dikirim")
	}
	s := &shellPty{os.NewFile(uintptr(fd[0]), "pty")} // sudah nonblock, jadi Read berhenti saat ditutup
	if err := s.Ukuran(kolom, baris); err != nil {
		s.Close()
		return nil, err
	}
	if _, err := c.Write([]byte{1}); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// ---- sisi azzuraterminal@.service ----

// jalankanShell dipanggil systemd dengan soket panel sebagai masukan. Prosesnya diganti oleh shell, jadi selama terminal
// terbuka tidak ada program lain yang ikut tinggal di RAM.
func jalankanShell() error {
	m, err := syscall.Open("/dev/ptmx", syscall.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("/dev/ptmx: %w", err)
	}
	var kunci int32
	var nomor uint32
	if err := errorPertama(ioctl(uintptr(m), syscall.TIOCSPTLCK, unsafe.Pointer(&kunci)), ioctl(uintptr(m), syscall.TIOCGPTN, unsafe.Pointer(&nomor))); err != nil {
		return fmt.Errorf("terminal semu: %w", err)
	}
	s, err := syscall.Open(fmt.Sprintf("/dev/pts/%d", nomor), syscall.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("terminal semu: %w", err)
	}
	if err := errorPertama(syscall.SetNonblock(m, true), syscall.Sendmsg(0, []byte{1}, syscall.UnixRights(m), nil, 0)); err != nil {
		return fmt.Errorf("perintah ini hanya untuk dipakai systemd: %w", err)
	}
	var siap [1]byte
	if n, err := syscall.Read(0, siap[:]); err != nil || n != 1 {
		return errors.New("panel tidak jadi memakai terminal ini")
	}
	syscall.Close(m)
	_, _ = syscall.Setsid() // systemd biasanya sudah melakukannya
	if err := ioctl(uintptr(s), syscall.TIOCSCTTY, nil); err != nil {
		return fmt.Errorf("terminal kendali: %w", err)
	}
	program, rumah := shellRoot("/etc/passwd")
	if os.Chdir(rumah) != nil {
		_ = os.Chdir("/")
	}
	bahasa := os.Getenv("LANG")
	if bahasa == "" {
		bahasa = "C.UTF-8"
	}
	env := []string{"TERM=xterm-256color", "COLORTERM=truecolor", "LANG=" + bahasa, "HOME=" + rumah, "USER=root", "LOGNAME=root", "SHELL=" + program,
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", tandaTerminal + "=1"}
	for i := 0; i < 3; i++ {
		if err := syscall.Dup3(s, i, 0); err != nil {
			return err
		}
	}
	return syscall.Exec(program, []string{"-" + filepath.Base(program)}, env) // tanda hubung: shell login, jadi .profile dibaca
}

// shellRoot memberi shell dan folder rumah root menurut /etc/passwd.
func shellRoot(berkas string) (program, rumah string) {
	b, _ := os.ReadFile(berkas)
	program, rumah = "/bin/sh", "/root"
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Split(l, ":"); len(f) == 7 && f[2] == "0" {
			if st, err := os.Stat(f[6]); err == nil && st.Mode()&0o111 != 0 {
				program = f[6]
			}
			if f[5] != "" {
				rumah = f[5]
			}
			break
		}
	}
	return program, rumah
}
