# Hasil uji kasir-php

|  | STB, container | STB, azzuraphp | PC, Laragon apa adanya | PC, setelan sama dengan STB |
|---|---|---|---|---|
| Perangkat | HG680P, Amlogic S905X 4 inti, RAM 2 GB | HG680P, Amlogic S905X 4 inti, RAM 2 GB | Ryzen 5 5500 6 inti, RAM 32 GB | Ryzen 5 5500 6 inti, RAM 32 GB |
| PHP | 8.3.38 FPM, 6 pekerja, OPcache | 8.3.38 FPM, paling banyak 6 pekerja, OPcache | 8.3.13, tanpa OPcache | 8.3.13, OPcache |
| Server web | nginx, container Podman | azzuraphp 0.2.0, tanpa container | Apache 2.4.62, 150 utas | Apache 2.4.62, 64 utas |
| Database | MariaDB 11.8.9 lewat jaringan container | MariaDB 11.8.9 lewat soket Unix | MySQL 8.0.30 | MySQL 8.0.30 |
| Sambungan database | tetap | tetap | baru tiap permintaan | tetap |
| Penyimpanan | microSD | microSD | HDD | HDD |
| Saat diuji | sambil melayani situs dan aplikasi lain | sambil melayani situs dan aplikasi lain | 5 dari 12 utas dipakai proses lain | 5 dari 12 utas dipakai proses lain |

## STB dan PC

<p>
<img src="grafik/laju.svg" alt="Permintaan yang dilayani" width="410">
<img src="grafik/struk.svg" alt="Penjualan yang tersimpan" width="410">
<img src="grafik/median.svg" alt="Waktu jawab, median" width="410">
<img src="grafik/p95.svg" alt="Waktu jawab, 95% tercepat" width="410">
<img src="grafik/kerja.svg" alt="Tiap pekerjaan, satu kasir" width="410">
<img src="grafik/cpu.svg" alt="PHP saja, tanpa database" width="410">
<img src="grafik/bagi.svg" alt="Waktunya habis di mana, satu kasir" width="410">
</p>

Beda container dan azzuraphp di STB: [hasil ukur azzuraphp](https://github.com/dypras666/azzuraphp/blob/main/uji/hasil.md)

<details>
<summary>Tabel angka</summary>

| Permintaan per detik, menurut kasir serentak | 1 | 5 | 10 | 25 | 50 |
|---|---:|---:|---:|---:|---:|
| STB, container | 32,6 | 98,3 | 100 | 95,8 | 88 |
| STB, azzuraphp | 38,8 | – | 122 | – | 115 |
| PC, Laragon apa adanya | 72,8 | 308 | 557 | 552 | 556 |
| PC, setelan sama dengan STB | 137 | 539 | 708 | 1.079 | 1.040 |

| Struk per menit | 1 | 5 | 10 | 25 | 50 |
|---|---:|---:|---:|---:|---:|
| STB, container | 328 | 801 | 878 | 899 | 773 |
| STB, azzuraphp | 359 | – | 994 | – | 1.093 |
| PC, Laragon apa adanya | 704 | 2.800 | 4.597 | 5.464 | 5.516 |
| PC, setelan sama dengan STB | 1.230 | 4.893 | 6.291 | 9.969 | 9.552 |

| Waktu jawab, median (ms) | 1 | 5 | 10 | 25 | 50 |
|---|---:|---:|---:|---:|---:|
| STB, container | 18,9 | 34,6 | 80,3 | 242 | 541 |
| STB, azzuraphp | 16,7 | – | 69,9 | – | 423 |
| PC, Laragon apa adanya | 10 | 11,7 | 13,3 | 25,7 | 31,8 |
| PC, setelan sama dengan STB | 3,4 | 3,9 | 4,5 | 8,6 | 25 |

| Waktu jawab, p95 (ms) | 1 | 5 | 10 | 25 | 50 |
|---|---:|---:|---:|---:|---:|
| STB, container | 78,7 | 132 | 207 | 403 | 756 |
| STB, azzuraphp | 62 | – | 165 | – | 543 |
| PC, Laragon apa adanya | 28,1 | 32,1 | 35,4 | 137 | 417 |
| PC, setelan sama dengan STB | 24 | 26,4 | 27,8 | 87,3 | 198 |

| Satu kasir, median (ms) | STB, container | STB, azzuraphp | PC, Laragon apa adanya | PC, setelan sama dengan STB |
|---|---:|---:|---:|---:|
| Pindai barcode | 14,5 | 12,5 | 9,2 | 2,6 |
| Cari barang | 27,4 | 25,5 | 12,1 | 5,3 |
| Hitung belanja | 18,8 | 16,6 | 8,9 | 3,3 |
| Bayar | 70,5 | 58,2 | 18,4 | 10,3 |
| Riwayat struk | 22,3 | 25,2 | 9,4 | 4,1 |
| Daftar stok | 36,1 | 31,2 | 13,4 | 7,1 |
| Dasbor | 91,3 | 94,3 | 34,2 | 23,4 |
| Laporan 30 hari | 31,7 | 30,6 | 19,6 | 13,2 |

| Satu kasir, rata-rata (ms) | STB, container | STB, azzuraphp | PC, Laragon apa adanya | PC, setelan sama dengan STB |
|---|---:|---:|---:|---:|
| PHP | 2,7 | 2,2 | 7,1 | 0,4 |
| Database | 23,7 | 20 | 4,4 | 5,5 |
| Server web dan jaringan | 4,3 | 3,5 | 2,3 | 1,3 |

| PHP saja (ms) | STB, container | STB, azzuraphp | PC, Laragon apa adanya | PC, setelan sama dengan STB |
|---|---:|---:|---:|---:|
| Hitungan | 132 | 127 | 33,3 | 29,5 |
| Array dan urut | 710 | 749 | 67,5 | 72 |
| Teks dan regex | 234 | 230 | 29,3 | 28,2 |
| JSON | 398 | 391 | 47,7 | 44 |
| Objek dan fungsi | 505 | 570 | 80 | 77,7 |
| Sidik SHA-256 | 570 | 551 | 82,5 | 80,4 |
| Kata sandi (bcrypt) | 185 | 159 | 48,9 | 48,6 |

</details>

## STB saat dibebani, dengan container

<p>
<img src="grafik/stb-cpu.svg" alt="CPU STB" width="410">
<img src="grafik/stb-ram.svg" alt="RAM container kasir" width="410">
<img src="grafik/stb-situs.svg" alt="Situs lain di STB yang sama" width="410">
<img src="grafik/stb-suhu.svg" alt="Suhu STB" width="410">
</p>

<details>
<summary>Tabel angka</summary>

| Kasir serentak | 1 | 5 | 10 | 25 | 50 |
|---|---:|---:|---:|---:|---:|
| CPU (% dari empat inti) | 36 | 94 | 99 | 99 | 99 |
| CPU container kasir (% satu inti) | 21 | 70 | 76 | 73 | 68 |
| CPU MariaDB (% satu inti) | 61 | 226 | 232 | 221 | 208 |
| RAM container kasir (MB) | 30,5 | 30,5 | 31 | 31,4 | 31,7 |
| RAM STB yang masih kosong (MB) | 688 | 687 | 686 | 685 | 685 |
| Waktu jawab situs lain (ms) | 5,7 | 9 | 10 | 10 | 11,1 |
| Suhu tertinggi (°C) | 64 | 68 | 69 | 70 | 71 |

</details>

## Kueri

<p>
<img src="grafik/kueri.svg" alt="Kueri sebelum dan sesudah dirapikan" width="410">
</p>

<details>
<summary>Tabel angka</summary>

| Di STB (ms) | Sebelum | Sesudah |
|---|---:|---:|
| Neraca | 2.219 | 521 |
| Laba rugi, 90 hari | 1.702 | 360 |
| Penjualan per produk, 90 hari | 1.542 | 1.039 |
| Analisis ABC, 90 hari | 1.194 | 1.062 |
| Layar awal kasir | 522 | 61 |
| Buku besar satu akun, 90 hari | 346 | 192 |
| Daftar transfer | 199 | 153 |
| Dasbor | 189 | 88 |
| Daftar stok | 187 | 47 |
| Penjualan per hari, 90 hari | 127 | 90 |
| Cari barang | 46 | 23 |

</details>

## Uji otomatis

<p>
<img src="grafik/lulus.svg" alt="Hasil" width="410">
<img src="grafik/uji.svg" alt="Uji otomatis" width="410">
</p>

<details>
<summary>Tabel angka</summary>

| Kelompok | Jumlah uji |
|---|---:|
| Alat dan skema | 4 |
| Serempak | 17 |
| HTTP dan keamanan | 11 |
| Jualan acak | 1 |
| Akses dan sandi | 11 |
| Pembelian | 8 |
| Gudang | 9 |
| Hitungan harga | 12 |
| Penjualan | 16 |
| Produk dan harga | 11 |
| Laporan | 9 |
| Retur | 10 |
| Shift dan kas | 6 |
| Tampilan | 3 |
| Semua | 128 |

| Server | Putaran | Permintaan | Gagal | Penjualan | Tercatat |
|---|---:|---:|---:|---:|---:|
| STB, container | 5 | 16.454 | 0 | 2.434 | 2.434 |
| STB, azzuraphp | 3 | 6.724 | 0 | 995 | 995 |
| PC, Laragon apa adanya | 3 | 22.712 | 0 | 3.476 | 3.476 |
| PC, setelan sama dengan STB | 3 | 83.367 | 0 | 12.685 | 12.685 |

</details>
