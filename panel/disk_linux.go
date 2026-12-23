package main

import "syscall"

func ukuranDisk(tempat string) (total, bebas, bolehPakai uint64, err error) {
	var s syscall.Statfs_t
	if err = syscall.Statfs(tempat, &s); err != nil {
		return
	}
	b := uint64(s.Bsize)
	return s.Blocks * b, s.Bfree * b, s.Bavail * b, nil
}
