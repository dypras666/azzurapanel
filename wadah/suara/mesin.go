//go:build cgo && (linux || darwin)

package main

/*
#cgo CFLAGS: -std=gnu11 -O2
#cgo linux LDFLAGS: -ldl -lm
#include <stdlib.h>
#include "mesin.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

func galatC(p *C.char) error {
	if p == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(p))
	return errors.New(C.GoString(p))
}

func muatPustaka(letak string) error {
	c := C.CString(letak)
	defer C.free(unsafe.Pointer(c))
	return galatC(C.mesin_pustaka(c))
}

type mesin struct{ m *C.Mesin }

func bukaMesin(folder string, jalur int) (*mesin, error) {
	c := C.CString(folder)
	defer C.free(unsafe.Pointer(c))
	m := &mesin{}
	return m, galatC(C.mesin_buka(c, C.int(jalur), &m.m))
}

func (m *mesin) tutup() { C.mesin_tutup(m.m) }

func (m *mesin) batal(ya bool) {
	var n C.int
	if ya {
		n = 1
	}
	C.mesin_batal(m.m, n)
}

func (m *mesin) ucap(huruf []int64, g *gaya, mt mutu, cepat float32, benih uint64) ([]float32, error) {
	var wav *C.float
	var n C.int64_t
	err := galatC(C.mesin_ucap(m.m, (*C.int64_t)(&huruf[0]), C.int64_t(len(huruf)), (*C.float)(&g.ttl[0]), (*C.int64_t)(&dimTTL[0]),
		(*C.float)(&g.dp[0]), (*C.int64_t)(&dimDP[0]), C.int(mt.langkah), C.int(mt.terarah), C.float(mt.pangkat), C.float(cepat), C.uint64_t(benih), &wav, &n))
	defer C.free(unsafe.Pointer(wav))
	if err != nil {
		return nil, err
	}
	return append([]float32(nil), unsafe.Slice((*float32)(wav), int(n))...), nil
}
