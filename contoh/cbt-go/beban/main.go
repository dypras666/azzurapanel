// beban meniru peserta cbt-go: masuk, mengambil soal, menyimpan jawaban berkala, lalu mengirim. Tiap peserta memakai
// sambungannya sendiri dan nilainya dicocokkan dengan kunci. Pesertanya ikut tercatat, jadi jangan dipakai di ujian sungguhan.
//
//	go run ./beban -alamat http://127.0.0.1:3000 -n 500
package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	mr "math/rand/v2"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	alamat = flag.String("alamat", "http://127.0.0.1:3000", "alamat aplikasi")
	n      = flag.Int("n", 100, "jumlah peserta")
	masuk  = flag.Duration("masuk", 10*time.Second, "semua peserta masuk dalam waktu ini")
	kerja  = flag.Duration("kerja", 30*time.Second, "lama mengerjakan")
	jeda   = flag.Duration("jeda", 10*time.Second, "jeda antar simpan tiap peserta")
	kirim  = flag.Duration("kirim", 5*time.Second, "semua peserta mengirim dalam waktu ini")
	naskah = flag.String("soal", "soal.json", "berkas soal beserta kuncinya")
	json_  = flag.Bool("json", false, "tulis hasil sebagai JSON")

	mu      sync.Mutex
	lama    = map[string][]float64{}
	sebab   = map[string]int{}
	ulang   atomic.Int64
	sukses  atomic.Int64
	beda    atomic.Int64
	kunci   string
	pilihan []int
)

type peserta struct {
	id string
	c  *http.Client
}

func (p *peserta) minta(jenis, cara, jalur string, badan, ke any) bool {
	var isi []byte
	if badan != nil {
		isi, _ = json.Marshal(badan)
	}
	mulai := time.Now() // termasuk waktu mengulang, karena itulah yang dirasakan peserta
	var akhir string
	for coba := range 5 {
		if coba > 0 {
			ulang.Add(1)
			time.Sleep(time.Duration(coba) * 300 * time.Millisecond)
		}
		r, _ := http.NewRequest(cara, *alamat+jalur, bytes.NewReader(isi))
		r.Header.Set("Authorization", "Bearer "+p.id)
		j, err := p.c.Do(r)
		if err != nil {
			akhir = err.Error()
			if i := strings.LastIndex(akhir, ": "); i >= 0 {
				akhir = akhir[i+2:]
			}
			continue
		}
		b, err := io.ReadAll(j.Body)
		j.Body.Close()
		if err != nil || j.StatusCode >= 500 {
			akhir = "HTTP " + strconv.Itoa(j.StatusCode)
			continue
		}
		if j.StatusCode >= 300 || (ke != nil && json.Unmarshal(b, ke) != nil) {
			akhir = "HTTP " + strconv.Itoa(j.StatusCode)
			break
		}
		mu.Lock()
		lama[jenis] = append(lama[jenis], float64(time.Since(mulai).Microseconds())/1000)
		mu.Unlock()
		return true
	}
	mu.Lock()
	sebab[jenis+": "+akhir]++
	mu.Unlock()
	return false
}

func jalan(i int, awal time.Time) {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	t := &http.Transport{MaxIdleConnsPerHost: 1, DialContext: (&net.Dialer{Timeout: 15 * time.Second}).DialContext, IdleConnTimeout: 14 * time.Second}
	defer t.CloseIdleConnections()
	p := &peserta{hex.EncodeToString(b), &http.Client{Transport: t, Timeout: 30 * time.Second}}

	time.Sleep(time.Until(awal.Add(time.Duration(mr.Int64N(int64(*masuk))))))
	if !p.minta("masuk", "POST", "/api/masuk", map[string]string{"id": p.id, "nomor": fmt.Sprintf("uji-%05d", i), "nama": fmt.Sprintf("Peserta Uji %d", i), "kelas": fmt.Sprintf("Kelas %d", i%30+1)}, &struct{}{}) {
		return
	}
	var s struct{ Soal []json.RawMessage }
	if !p.minta("soal", "GET", "/api/soal", nil, &s) || len(s.Soal) != len(kunci) {
		return
	}
	jawab, benar := bytes.Repeat([]byte("-"), len(kunci)), 0
	mulaiKirim := awal.Add(*masuk + *kerja)
	simpan := max(1, int(*kerja / *jeda))
	for k := range simpan {
		nanti := time.Now().Add(time.Duration(float64(*jeda) * (0.75 + mr.Float64()/2)))
		if nanti.After(mulaiKirim) {
			break
		}
		time.Sleep(time.Until(nanti))
		for x := k * len(kunci) / simpan; x < (k+1)*len(kunci)/simpan; x++ {
			if jawab[x] = byte('A' + mr.IntN(pilihan[x])); jawab[x] == kunci[x] {
				benar++
			}
		}
		p.minta("simpan", "POST", "/api/simpan", map[string]string{"jawab": string(jawab)}, nil)
	}
	time.Sleep(time.Until(mulaiKirim.Add(time.Duration(mr.Int64N(int64(*kirim))))))
	var h struct{ Benar, Jumlah int }
	if !p.minta("kirim", "POST", "/api/kirim", map[string]string{"jawab": string(jawab)}, &h) {
		return
	}
	if h.Benar != benar || h.Jumlah != len(kunci) {
		beda.Add(1)
		return
	}
	sukses.Add(1)
}

func main() {
	flag.Parse()
	b, err := os.ReadFile(*naskah)
	var s struct {
		Soal []struct {
			Pilihan []string
			Kunci   string
		}
	}
	if err != nil || json.Unmarshal(b, &s) != nil {
		fmt.Fprintln(os.Stderr, "berkas soal tidak terbaca:", *naskah)
		os.Exit(2)
	}
	for _, x := range s.Soal {
		kunci += x.Kunci
		pilihan = append(pilihan, len(x.Pilihan))
	}
	var g sync.WaitGroup
	awal := time.Now()
	for i := range *n {
		g.Go(func() { jalan(i+1, awal) })
	}
	g.Wait()
	total := time.Since(awal).Seconds()
	h := map[string]any{"peserta": *n, "sukses": sukses.Load(), "nilai_beda": beda.Load(), "diulang": ulang.Load(), "detik": total, "gagal": sebab}
	jumlah := 0
	for k, l := range lama {
		slices.Sort(l)
		jumlah += len(l)
		p := func(q float64) float64 { return l[min(len(l)-1, int(float64(len(l))*q))] }
		h[k] = map[string]any{"jumlah": len(l), "p50": p(.5), "p95": p(.95), "p99": p(.99), "maks": l[len(l)-1]}
	}
	h["permintaan"] = jumlah
	if *json_ {
		_ = json.NewEncoder(os.Stdout).Encode(h)
	} else {
		k, _ := json.MarshalIndent(h, "", "  ")
		fmt.Println(string(k))
	}
	if sukses.Load() != int64(*n) {
		os.Exit(1)
	}
}
