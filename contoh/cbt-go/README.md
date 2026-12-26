# cbt-go

Contoh **Aplikasi Go** untuk AzzuraPanel: ujian pilihan ganda untuk ribuan peserta. Hanya pustaka standar Go, dibangun langsung di STB.

![Hasil uji beban](uji/hasil.svg)

## Memasang

1. Bungkus: `tar czf cbt-go.tar.gz go.mod *.go soal.json publik`
2. Di panel: Aplikasi, Buat aplikasi, **Aplikasi Go**, pilih arsipnya, lalu Buat aplikasi.
3. Peserta membuka alamat aplikasinya. Pengawas membuka `/pengawas`; sandinya ada di log aplikasi, atau atur lewat variabel `SANDI_PENGAWAS`.

Memperbarui: unggah arsip baru. Data ujian tidak terhapus, tetapi `soal.json` ikut diganti.

## Isinya

- **Peserta**: masuk dengan nomor, nama, dan kelas. Soal diacak per nomor. Jawaban disimpan di perangkat dan dikabarkan ke server, jadi jaringan yang putus sebentar tidak mengganggu.
- **Pengawas**: jumlah yang mengerjakan dan selesai, cari peserta, lepas perangkat (kalau peserta ganti HP), dan unduh hasil CSV.
- **Soal**: ubah `soal.json` (judul, menit, pertanyaan, 2 sampai 6 pilihan, kunci berupa huruf), lalu mulai ulang aplikasinya. Kunci tidak pernah dikirim ke peserta. Tiap naskah punya berkas hasil sendiri di `data/`.

## Kenapa ringan

- Semua keadaan ada di ingatan. Paket soal dimampatkan sekali untuk semua peserta.
- Jawaban sementara ditulis borongan tiap 30 detik. Jawaban akhir ditulis bersama-sama tiap seperlima detik, dan peserta baru diberi tahu setelah jawabannya ada di disk.
- Sambungan yang menganggur dilepas setelah 3 detik. Dengan 15 detik, RAM puncak untuk 5.000 peserta 127 MB, bukan 77 MB.

## Hasil uji

<details><summary>Angka lengkap</summary>

| Peserta | Selesai | Permintaan | Diulang | Masuk p50 / p95 (md) | Kirim p50 / p95 (md) | RAM puncak (MB) | CPU (% dari 4 inti) | Tulis (MB) |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 100 | 100 | 600 | 1 | 82 / 218 | 198 / 519 | 8 | 0,4 | 0,4 |
| 500 | 500 | 2.956 | 0 | 143 / 772 | 124 / 217 | 11 | 2,2 | 0,6 |
| 1.000 | 1.000 | 5.939 | 1 | 131 / 769 | 148 / 274 | 16 | 3,9 | 0,7 |
| 2.000 | 2.000 | 11.829 | 0 | 125 / 220 | 130 / 218 | 28 | 7,4 | 1 |
| 3.000 | 3.000 | 17.779 | 0 | 127 / 220 | 136 / 221 | 39 | 10,5 | 1,3 |
| 5.000 | 5.000 | 29.400 | 2 | 174 / 1.145 | 134 / 219 | 77 | 14,3 | 1,8 |

Serbuan: 5.000 peserta masuk dalam 5 detik dan mengirim dalam 3 detik. Selesai 5.000, kirim p50 / p95 657 / 1.064 md, RAM puncak 87 MB.

</details>

Tiap tahap 53 detik: semua masuk dalam 15 detik, menyimpan tiap 10 detik, dan mengirim dalam 8 detik. Nilai dari server dicocokkan dengan kunci untuk tiap peserta. Pesertanya ditiru satu PC lewat kabel, jadi WiFi tidak ikut diuji. Layanan lain di STB sedang dipakai selama uji.

```sh
go run ./beban -alamat http://alamat-stb:3006 -n 500
```

Alur yang sama diulang dengan [k6](https://k6.io) 2.4.0 (`uji/k6.js`), tanpa permintaan yang gagal:

| Peserta | Selesai | Permintaan | Masuk p95 (md) | Simpan p95 (md) | Kirim p95 (md) | RAM puncak (MB) |
|---:|---:|---:|---:|---:|---:|---:|
| 100 | 100 | 594 | 208 | 5 | 214 | 8 |
| 1.000 | 1.000 | 5.926 | 243 | 2 | 871 | 17 |
| 3.000 | 3.000 | 17.800 | 243 | 5 | 551 | 45 |
| 5.000 | 5.000 | 29.611 | 372 | 20 | 256 | 66 |

```sh
k6 run -e ALAMAT=http://alamat-stb:3006 -e N=500 uji/k6.js
```

Peserta tiruannya ikut tercatat, jadi jangan diarahkan ke ujian sungguhan.

## Batasnya

- Siapa pun yang bisa membuka alamatnya bisa mendaftar dengan nomor apa saja; belum ada daftar peserta resmi.
- Jawaban yang dibuat tanpa jaringan harus terkirim paling lambat satu menit setelah waktu habis. Lewat dari itu, yang dinilai adalah simpanan terakhir di server.
- Paling banyak 10.000 peserta per naskah.
