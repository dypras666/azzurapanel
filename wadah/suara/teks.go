package main

import (
	"bufio"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// kamus mengubah teks menjadi nomor huruf yang dikenal modelnya. Berkasnya dibuat siapkan.py.
type kamus struct {
	nomor []int16         // menurut kode Unicode, -1 kalau tidak dikenal
	urai  map[rune]string // bentuk NFKD, misalnya é menjadi e dan tanda aksen, dan huruf hias menjadi huruf biasa
}

func bukaKamus(folder string) (*kamus, error) {
	b, err := os.ReadFile(filepath.Join(folder, "huruf.bin"))
	if err != nil {
		return nil, err
	}
	k := &kamus{nomor: make([]int16, len(b)/2), urai: map[rune]string{}}
	for i := range k.nomor {
		k.nomor[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
	}
	f, err := os.Open(filepath.Join(folder, "urai.txt"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	p := bufio.NewScanner(f)
	for p.Scan() {
		kode, isi, _ := strings.Cut(p.Text(), "\t")
		n, err := strconv.ParseInt(kode, 16, 32)
		if err != nil {
			return nil, errors.New("urai.txt rusak")
		}
		k.urai[rune(n)] = isi
	}
	return k, p.Err()
}

var gantiHuruf = strings.NewReplacer("–", "-", "—", "-", "‑", "-", "“", "", "”", "", `"`, "", "‘", "'", "’", "'", "´", "'", "`", "'",
	"_", " ", "[", " ", "]", " ", "|", " ", "/", " ", "#", " ", "→", " ", "←", " ", "<", " ", ">", " ")

func (k *kamus) rapikan(teks string) string {
	var b strings.Builder
	for _, r := range teks {
		if u, ada := k.urai[r]; ada {
			b.WriteString(u)
		} else {
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(gantiHuruf.Replace(b.String())), " ")
}

func (k *kamus) kenal(r rune) bool { return int(r) < len(k.nomor) && k.nomor[r] >= 0 }

// huruf menandai bahasanya, karena model yang sama dipakai untuk 31 bahasa.
func (k *kamus) huruf(teks, bahasa string) []int64 {
	if !strings.ContainsAny(teks[len(teks)-1:], ".!?;:,)") {
		teks += "."
	}
	var l []int64
	for _, r := range "<" + bahasa + ">" + teks + "</" + bahasa + ">" {
		if k.kenal(r) {
			l = append(l, int64(k.nomor[r]))
		}
	}
	return l
}

const maksPotong = 200 // huruf. Makin panjang sekali buat, makin besar RAM yang dipakai

var ujungKalimat = regexp.MustCompile(`[.!?;:]+\s+|,\s+`)

// potong membagi teks panjang di akhir kalimat, lalu di koma, lalu di spasi.
func (k *kamus) potong(teks string) []string {
	teks = k.rapikan(teks)
	if !strings.ContainsFunc(teks, func(r rune) bool { return (unicode.IsLetter(r) || unicode.IsNumber(r)) && k.kenal(r) }) {
		return nil
	}
	var l []string
	for {
		r := []rune(teks)
		if len(r) <= maksPotong {
			return append(l, teks)
		}
		awal := string(r[:maksPotong])
		batas := 0
		for _, i := range ujungKalimat.FindAllStringIndex(awal, -1) {
			if awal[i[0]] != ',' || batas < len(awal)/3 {
				batas = i[1]
			}
		}
		if batas < len(awal)/3 {
			batas = max(batas, strings.LastIndexByte(awal, ' ')+1)
		}
		if batas == 0 {
			batas = len(awal)
		}
		l = append(l, strings.TrimSpace(teks[:batas]))
		teks = strings.TrimSpace(teks[batas:])
	}
}

type gaya struct{ ttl, dp []float32 }

var dimTTL, dimDP = [3]int64{1, 50, 256}, [3]int64{1, 8, 16}

func bukaGaya(folder string) (map[string]*gaya, error) {
	l, _ := filepath.Glob(filepath.Join(folder, "*.suara"))
	if len(l) == 0 {
		return nil, errors.New("tidak ada suara di " + folder)
	}
	h := map[string]*gaya{}
	for _, f := range l {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		const nTTL, nDP = 50 * 256, 8 * 16
		if len(b) != 4*(nTTL+nDP) {
			return nil, errors.New(f + " rusak")
		}
		x := make([]float32, nTTL+nDP)
		for i := range x {
			x[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
		}
		h[strings.TrimSuffix(filepath.Base(f), ".suara")] = &gaya{x[:nTTL:nTTL], x[nTTL:]}
	}
	return h, nil
}

const hz = 44100

// buatWAV menyambung potongan dengan jeda pendek. Kalau ada yang kelewat keras, semuanya dikecilkan supaya tidak pecah.
func buatWAV(l [][]float32) []byte {
	const jeda = hz / 5
	n, puncak := jeda*(len(l)-1), float32(0)
	for _, x := range l {
		n += len(x)
		for _, v := range x {
			puncak = max(puncak, v, -v)
		}
	}
	kali := float32(32767)
	if puncak > 0.95 {
		kali *= 0.95 / puncak
	}
	b := make([]byte, 0, 44+2*n)
	le := binary.LittleEndian
	b = le.AppendUint32(append(b, "RIFF"...), uint32(36+2*n))
	b = le.AppendUint32(append(b, "WAVEfmt "...), 16)
	b = le.AppendUint16(le.AppendUint16(b, 1), 1)
	b = le.AppendUint32(le.AppendUint32(b, hz), hz*2)
	b = le.AppendUint16(le.AppendUint16(b, 2), 16)
	b = le.AppendUint32(append(b, "data"...), uint32(2*n))
	for i, x := range l {
		if i > 0 {
			b = append(b, make([]byte, 2*jeda)...)
		}
		for _, v := range x {
			b = le.AppendUint16(b, uint16(int16(v*kali)))
		}
	}
	return b
}

func namaSuara(m map[string]*gaya) []string {
	l := make([]string, 0, len(m))
	for n := range m {
		l = append(l, n)
	}
	slices.Sort(l)
	return l
}
