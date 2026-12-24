package main

import "syscall"

// Di browser tidak ada proses lain, jadi nilainya tidak pernah terpakai. Lihat situs_js.go.
const (
	tanpaTunggu      = 0
	sinyalPutus      = syscall.SIGTERM
	sinyalPipa       = syscall.SIGTERM
	sinyalTakDikenal = syscall.SIGTERM
)

func gantiProses(string, []string, []string) error { return syscall.ENOSYS }
