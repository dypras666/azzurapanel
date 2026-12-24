//go:build !js

package main

import "syscall"

// Yang hanya ada di sistem operasi sungguhan. Pasangannya untuk demo di browser ada di sinyal_js.go.
const (
	tanpaTunggu      = syscall.O_NONBLOCK
	sinyalPutus      = syscall.SIGHUP
	sinyalPipa       = syscall.SIGPIPE
	sinyalTakDikenal = syscall.SIGILL
)

// gantiProses mengganti program ini dengan program lain. Hanya kembali kalau gagal.
func gantiProses(program string, arg, env []string) error { return syscall.Exec(program, arg, env) }
