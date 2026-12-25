package main

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// programUji menyusun program arm64 kecil dengan semua jenis relokasi yang dikenal. geser 0: PIE seperti keluaran linker. Selain
// itu: isi yang diharapkan setelah dipindah sejauh itu. lain adalah relokasi tambahan.
func programUji(t *testing.T, geser uint64, lain elf.Rela64) []byte {
	t.Helper()
	b := make([]byte, 0x1600)
	tulis := func(letak int, x ...any) {
		for _, v := range x {
			n, err := binary.Encode(b[letak:], binary.LittleEndian, v)
			if err != nil {
				t.Fatal(err)
			}
			letak += n
		}
	}
	a := func(x uint64) uint64 { return x + geser }
	jenis, pie, letakBagian, bagian := elf.ET_DYN, elf.DF_1_PIE, uint64(0x1500), uint16(3)
	padat, relatif, kosong := uint64(24), uint64(1), elf.Rela64{Off: 0x11308, Info: uint64(elf.R_AARCH64_RELATIVE), Addend: 0x240}
	if geser != 0 {
		jenis, pie, letakBagian, bagian, padat, relatif, kosong = elf.ET_EXEC, 0, 0, 0, 0, 0, elf.Rela64{}
	}
	h := elf.Header64{Type: uint16(jenis), Machine: uint16(elf.EM_AARCH64), Version: 1, Entry: a(0x200), Phoff: 64, Shoff: letakBagian,
		Ehsize: 64, Phentsize: 56, Phnum: 4, Shentsize: 64, Shnum: bagian, Shstrndx: min(bagian, 2)}
	copy(h.Ident[:], "\x7fELF\x02\x01\x01")
	tulis(0, h,
		elf.Prog64{Type: uint32(elf.PT_LOAD), Flags: uint32(elf.PF_R | elf.PF_X), Vaddr: a(0), Paddr: a(0), Filesz: 0x1000, Memsz: 0x1000, Align: 1 << 16},
		elf.Prog64{Type: uint32(elf.PT_LOAD), Flags: uint32(elf.PF_R | elf.PF_W), Off: 0x1000, Vaddr: a(0x11000), Paddr: a(0x11000), Filesz: 0x400, Memsz: 0x900, Align: 1 << 16},
		elf.Prog64{Type: uint32(elf.PT_DYNAMIC), Flags: uint32(elf.PF_R | elf.PF_W), Off: 0x1000, Vaddr: a(0x11000), Paddr: a(0x11000), Filesz: 0xe0, Memsz: 0xe0, Align: 8},
		elf.Prog64{Type: uint32(elf.PT_GNU_STACK), Flags: uint32(elf.PF_R | elf.PF_W), Align: 16})
	// Daftar padat: kata ke-0, lalu peta bit untuk kata ke-2 dan ke-63, lalu peta bit berikutnya untuk kata ke-64.
	tulis(0x400, uint64(0x11100), uint64(1<<63|1<<2|1), uint64(3))
	tulis(0x500, kosong, elf.Rela64{Off: a(0x11310), Info: 1<<32 | uint64(elf.R_AARCH64_GLOB_DAT)}, elf.Rela64{Off: a(0x11318), Info: uint64(elf.R_AARCH64_TLS_TPREL64), Addend: 16}, lain)
	tulis(0x580, elf.Rela64{Off: a(0x11320), Info: 1<<32 | uint64(elf.R_AARCH64_JUMP_SLOT)})
	tulis(0x600, elf.Sym64{}, elf.Sym64{Info: elf.ST_INFO(elf.STB_GLOBAL, elf.STT_FUNC)}, elf.Sym64{Info: elf.ST_INFO(elf.STB_GLOBAL, elf.STT_OBJECT), Shndx: 1, Value: a(0x11100)},
		elf.Sym64{Info: elf.ST_INFO(elf.STB_GLOBAL, elf.STT_TLS), Shndx: 1, Value: 8})
	tulis(0x700, []byte("\x00.dynsym\x00.shstrtab\x00"))
	for i, x := range [][2]uint64{{uint64(elf.DT_NEEDED), 1}, {uint64(elf.DT_SYMTAB), a(0x600)}, {uint64(dtRelr), a(0x400)}, {uint64(dtRelrSz), padat}, {uint64(elf.DT_RELA), a(0x500)},
		{uint64(elf.DT_RELASZ), 4 * 24}, {uint64(elf.DT_RELACOUNT), relatif}, {uint64(elf.DT_JMPREL), a(0x580)}, {uint64(elf.DT_PLTRELSZ), 24}, {uint64(elf.DT_FLAGS_1), uint64(elf.DF_1_NOW | pie)}} {
		tulis(0x1000+16*i, x)
	}
	tulis(0x1100, a(0x200), uint64(7), a(0x300))
	tulis(0x1100+63*8, a(0x210), a(0x220), kosong.Addend+int64(geser))
	if geser != 0 {
		tulis(0x1308, a(0x240)) // relokasi RELATIVE selesai di berkasnya
	}
	tulis(0x1320, a(0x280))
	tulis(0x1500, elf.Section64{}, elf.Section64{Name: 1, Type: uint32(elf.SHT_DYNSYM), Addr: 0x600, Off: 0x600, Size: 4 * 24, Entsize: 24}, elf.Section64{Name: 9, Type: uint32(elf.SHT_STRTAB), Off: 0x700, Size: 20})
	return b
}

func TestPindahAlamat(t *testing.T) {
	t.Parallel()
	berkas, pernah := filepath.Join(t.TempDir(), "program"), map[uint64]bool{}
	pindah := func(isi []byte) ([]byte, error) {
		t.Helper()
		if err := os.WriteFile(berkas, isi, 0o755); err != nil {
			t.Fatal(err)
		}
		galat := pindahAlamat(berkas)
		b, err := os.ReadFile(berkas)
		if err != nil {
			t.Fatal(err)
		}
		return b, galat
	}
	asli := programUji(t, 0, elf.Rela64{})
	for range 8 {
		b, err := pindah(asli)
		if err != nil {
			t.Fatal(err)
		}
		geser := binary.LittleEndian.Uint64(b[24:]) - 0x200
		if geser < 4<<30 || geser >= 132<<30 || geser%(1<<16) != 0 || pernah[geser] {
			t.Errorf("dipindah sejauh %#x", geser)
		}
		pernah[geser] = true
		if mau := programUji(t, geser, elf.Rela64{}); !bytes.Equal(b, mau) {
			for i := 0; i < len(b); i += 8 {
				if !bytes.Equal(b[i:i+8], mau[i:i+8]) {
					t.Errorf("%#x: %x, harusnya %x", i, b[i:i+8], mau[i:i+8])
				}
			}
		}
	}
	// Yang bukan PIE dan yang susunannya tidak dikenal tidak diubah sama sekali.
	for _, x := range []struct {
		isi   []byte
		galat string
	}{
		{[]byte("bukan program"), "<nil>"},
		{programUji(t, 4<<30, elf.Rela64{}), "<nil>"},
		{programUji(t, 0, elf.Rela64{Off: 0x11328, Info: uint64(elf.R_AARCH64_ABS32)}), "tidak dikenal: R_AARCH64_ABS32"},
		{programUji(t, 0, elf.Rela64{Off: 0x200, Info: uint64(elf.R_AARCH64_RELATIVE)}), "tidak dikenal: runtime error"},
	} {
		if b, err := pindah(x.isi); !strings.Contains(fmt.Sprint(err), x.galat) || !bytes.Equal(b, x.isi) {
			t.Errorf("%s: %v, berubah %v", x.galat, err, !bytes.Equal(b, x.isi))
		}
	}
}

// TestPindahAlamatAsli menjalankan program Debian yang sudah dipindah. Hanya bisa di Linux arm64.
func TestPindahAlamatAsli(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "arm64" {
		t.Skip("bukan Linux arm64")
	}
	for _, x := range []string{"/usr/bin/sort", "/usr/bin/tar", "/usr/bin/bash"} {
		isi, err := os.ReadFile(x)
		if err != nil || len(isi) < 20 || elf.Machine(binary.LittleEndian.Uint16(isi[18:])) != elf.EM_AARCH64 {
			t.Logf("%s dilewati: %v", x, err)
			continue
		}
		berkas := filepath.Join(t.TempDir(), "program")
		if err := errorPertama(os.WriteFile(berkas, isi, 0o755), pindahAlamat(berkas)); err != nil {
			t.Errorf("%s: %v", x, err)
			continue
		}
		mau, err1 := exec.Command(x, "--version").Output()
		dapat, err2 := exec.Command(berkas, "--version").Output()
		if err := errorPertama(err1, err2); err != nil || len(mau) == 0 || !bytes.Equal(mau, dapat) {
			t.Errorf("%s: %v\n%s", x, err, dapat)
		}
	}
}
