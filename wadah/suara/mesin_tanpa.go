//go:build !cgo || (!linux && !darwin)

package main

import "errors"

// Supaya go vet dan go test tetap jalan di komputer tanpa kompiler C.
var errTanpaMesin = errors.New("program ini dibangun tanpa mesin suara")

type mesin struct{}

func muatPustaka(string) error              { return errTanpaMesin }
func bukaMesin(string, int) (*mesin, error) { return nil, errTanpaMesin }
func (*mesin) tutup()                       {}
func (*mesin) batal(bool)                   {}
func (*mesin) ucap([]int64, *gaya, mutu, float32, uint64) ([]float32, error) {
	return nil, errTanpaMesin
}
