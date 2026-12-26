package main

import (
	"crypto/rand"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os"
)

// Daftar relokasi yang dipadatkan belum punya nama di debug/elf.
const (
	dtRelrSz elf.DynTag = 35
	dtRelr   elf.DynTag = 36
)

// pindahAlamat memindahkan program arm64 yang alamatnya bebas (PIE) ke satu alamat acak yang tetap, lalu mengerjakan relokasinya
// langsung di berkasnya. Kalau dibiarkan, relokasi itu diulang tiap kali programnya dimulai, dan semua tabel yang berisi alamat
// tersalin ke RAM: 1,8 MB untuk tiap aplikasi PHP. Alamatnya berbeda di tiap pemasangan, jadi tetap tidak bisa ditebak dari luar.
// Berkasnya baru ditulis kalau semua isinya dikenali. Yang bukan PIE arm64 dibiarkan.
func pindahAlamat(berkas string) (err error) {
	f, err := os.OpenFile(berkas, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer func() { err = errorPertama(err, f.Close()) }()
	e, err := elf.NewFile(f)
	if err != nil || e.Type != elf.ET_DYN || e.Machine != elf.EM_AARCH64 {
		return nil
	}
	acak := make([]byte, 4)
	if _, err := rand.Read(acak); err != nil {
		return err
	}
	// 4 sampai 132 GB: jauh dari pustaka dan tumpukan, juga di kernel yang alamatnya hanya 39 bit.
	kata := binary.LittleEndian
	geser := uint64(4)<<30 + uint64(kata.Uint32(acak)>>11)<<16
	tambah := func(b []byte) { kata.PutUint64(b, kata.Uint64(b)+geser) }
	asing := func(x any) error { return fmt.Errorf("susunan programnya tidak dikenal: %v", x) }
	defer func() { // letak yang menunjuk ke luar programnya
		if x := recover(); x != nil {
			err = asing(x)
		}
	}()

	var tulis []func() error
	baca := func(letak int64, n uint64) ([]byte, error) {
		b := make([]byte, n)
		_, err := f.ReadAt(b, letak)
		tulis = append(tulis, func() error { _, err := f.WriteAt(b, letak); return err })
		return b, err
	}
	di := func(alamat, n uint64) ([]byte, error) {
		for _, p := range e.Progs {
			if p.Type == elf.PT_LOAD && alamat >= p.Vaddr && alamat-p.Vaddr < p.Filesz && n <= p.Filesz-(alamat-p.Vaddr) {
				return baca(int64(p.Off+alamat-p.Vaddr), n)
			}
		}
		return nil, asing(alamat)
	}
	kepala, err := baca(0, 64)
	if err != nil {
		return err
	}
	daftar, err := baca(int64(kata.Uint64(kepala[32:])), 56*uint64(len(e.Progs)))
	if err != nil {
		return err
	}
	var data []byte // bagian yang bisa ditulis. Semua yang direlokasi ada di sini
	var awal uint64
	for i, p := range e.Progs {
		if p.Type == elf.PT_LOAD && p.Flags&elf.PF_W != 0 {
			if data != nil {
				return asing(p.ProgHeader)
			}
			if data, err = di(p.Vaddr, p.Filesz); err != nil {
				return err
			}
			awal = p.Vaddr
		}
		if p.Type != elf.PT_GNU_STACK {
			tambah(daftar[56*i+16:]) // p_vaddr
			tambah(daftar[56*i+24:]) // p_paddr
		}
	}
	pada := func(alamat uint64) []byte { return data[alamat-awal:][:8] }

	dinamis := map[elf.DynTag][]byte{}
	for _, p := range e.Progs {
		for a := p.Vaddr; p.Type == elf.PT_DYNAMIC && kata.Uint64(pada(a)) != 0; a += 16 {
			dinamis[elf.DynTag(kata.Uint64(pada(a)))] = pada(a + 8)
		}
	}
	bagian := func(letak, ukuran elf.DynTag) ([]byte, error) {
		if dinamis[letak] == nil || dinamis[ukuran] == nil || kata.Uint64(dinamis[ukuran]) == 0 {
			return nil, nil
		}
		return di(kata.Uint64(dinamis[letak]), kata.Uint64(dinamis[ukuran]))
	}
	padat, err := bagian(dtRelr, dtRelrSz)
	if err != nil {
		return err
	}
	for lanjut := uint64(0); len(padat) >= 8; padat = padat[8:] {
		x := kata.Uint64(padat)
		if x&1 == 0 { // satu alamat, lalu diikuti peta bit untuk 63 kata sesudahnya
			tambah(pada(x))
			lanjut = x + 8
			continue
		}
		for i := range uint64(63) {
			if x>>(i+1)&1 != 0 {
				tambah(pada(lanjut + i*8))
			}
		}
		lanjut += 63 * 8
	}
	for _, x := range [][2]elf.DynTag{{elf.DT_RELA, elf.DT_RELASZ}, {elf.DT_JMPREL, elf.DT_PLTRELSZ}} {
		b, err := bagian(x[0], x[1])
		if err != nil {
			return err
		}
		for ; len(b) >= 24; b = b[24:] {
			switch jenis := elf.R_AARCH64(kata.Uint32(b[8:])); jenis {
			case elf.R_AARCH64_NONE:
				continue
			case elf.R_AARCH64_RELATIVE: // selesai di sini
				kata.PutUint64(pada(kata.Uint64(b)), kata.Uint64(b[16:])+geser)
				clear(b[:24])
				continue
			case elf.R_AARCH64_JUMP_SLOT:
				tambah(pada(kata.Uint64(b)))
			case elf.R_AARCH64_IRELATIVE:
				tambah(b[16:])
			case elf.R_AARCH64_ABS64, elf.R_AARCH64_GLOB_DAT, elf.R_AARCH64_COPY, elf.R_AARCH64_TLS_TPREL64, elf.R_AARCH64_TLSDESC:
			default:
				return asing(jenis)
			}
			tambah(b) // dikerjakan saat dimulai, karena menunggu alamat pustakanya
		}
	}
	if s := e.Section(".dynsym"); s != nil {
		b, err := di(s.Addr, s.Size)
		if err != nil {
			return err
		}
		for ; len(b) >= 24; b = b[24:] {
			if kata.Uint64(b[8:]) != 0 && elf.ST_TYPE(b[4]) != elf.STT_TLS && elf.SectionIndex(kata.Uint16(b[6:])) != elf.SHN_ABS {
				tambah(b[8:])
			}
		}
	}
	for t, b := range dinamis {
		switch t {
		case elf.DT_PLTGOT, elf.DT_HASH, elf.DT_GNU_HASH, elf.DT_STRTAB, elf.DT_SYMTAB, elf.DT_RELA, elf.DT_JMPREL, dtRelr, elf.DT_VERSYM, elf.DT_VERNEED, elf.DT_VERDEF,
			elf.DT_INIT, elf.DT_FINI, elf.DT_INIT_ARRAY, elf.DT_FINI_ARRAY, elf.DT_PREINIT_ARRAY, elf.DT_TLSDESC_PLT, elf.DT_TLSDESC_GOT:
			tambah(b)
		case dtRelrSz, elf.DT_RELACOUNT:
			clear(b)
		case elf.DT_FLAGS_1:
			kata.PutUint64(b, kata.Uint64(b)&^uint64(elf.DF_1_PIE))
		}
	}
	kata.PutUint16(kepala[16:], uint16(elf.ET_EXEC))
	tambah(kepala[24:])  // e_entry
	clear(kepala[40:48]) // daftar bagian hanya untuk penelusur galat, dan alamatnya sudah tidak cocok
	clear(kepala[60:64])
	for _, t := range tulis {
		if err := t(); err != nil {
			return err
		}
	}
	return f.Sync()
}
