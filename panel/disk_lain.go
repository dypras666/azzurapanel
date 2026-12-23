//go:build !linux

package main

import "errors"

// Hanya supaya panel bisa dibangun dan diuji di PC. Di STB dipakai disk_linux.go.
func ukuranDisk(string) (total, bebas, bolehPakai uint64, err error) {
	return 0, 0, 0, errors.New("ukuran disk hanya tersedia di Linux")
}
