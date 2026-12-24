# cbt-rust

Contoh aplikasi berjenis **program jadi (biner)**: ujian berbasis komputer yang sama dengan `contoh/cbt-offline`, ditulis dengan Rust. API-nya sama, jadi halaman siswa dan guru diambil dari `../cbt-offline/publik` tanpa diubah.

Program jadi tidak dibangun di STB. Bangun di PC, lalu unggah arsipnya ke panel.

## Membangun

```sh
sh bangun.sh
```

Hasilnya `cbt-rust.tar.gz`, berisi program `cbt-rust` (statis, Linux arm64) dan folder `publik/`. Nama di kepala halaman bisa diganti dengan `NAMA="Ujian Kelas 9" sh bangun.sh`.

## Memasang di panel

1. Buka Aplikasi, lalu Buat aplikasi.
2. Pilih "Unggah kode", pilih `cbt-rust.tar.gz`, dan pada Jenis aplikasi pilih "Program jadi untuk Linux arm64".
3. Buat. Panel membuka arsip, memeriksa programnya, lalu menjalankannya di port yang dipilihkan.

Sandi halaman guru (`/guru`) ada di log aplikasi, atau atur sendiri lewat variabel `SANDI_GURU`.

## Bedanya dengan versi Bun

| | cbt-offline (Bun) | cbt-rust |
|---|---|---|
| Penyimpanan | SQLite (`data.sqlite`) | catatan baris demi baris (`data.jsonl`) |
| Pustaka luar | tidak ada | `serde_json`, `miniz_oxide` |
| Dipasang | langsung dari panel | dibangun di PC, lalu diunggah |

Soal contoh dibuatkan di `soal.json` saat pertama dijalankan, dan bisa diganti dari halaman guru.
