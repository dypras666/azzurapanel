# kasir-php

Contoh aplikasi kasir untuk toko bercabang, ditulis dengan PHP 8.3 polos: tanpa framework, tanpa Composer, dan tanpa langkah build. Database-nya MariaDB atau MySQL, dengan 72 tabel dan 127 relasi.

[Hasil uji dalam grafik](uji/hasil.md)

## Isinya

- **Kasir**: pindai barcode atau cari nama, tahan dan lanjutkan belanjaan, beberapa cara bayar sekaligus (tunai, QRIS, kartu, transfer, poin, piutang), pembulatan tunai, struk, retur, dan pembatalan.
- **Shift**: buka dengan modal, kas masuk dan keluar, lalu tutup dengan menghitung isi laci. Selisihnya masuk jurnal.
- **Produk**: varian, beberapa satuan jual (buah, renteng, dus) dengan barcode masing-masing, barang timbang, paket, dan jasa.
- **Harga**: daftar harga per tingkat member, harga grosir menurut jumlah, ubah harga satu kategori sekaligus, dan riwayat harga.
- **Promo**: potongan persen, rupiah, beli X gratis Y, jam dan hari tertentu, batas pemakaian, dan voucher.
- **Persediaan**: beberapa gudang per cabang, batch dan kedaluwarsa (yang paling cepat kedaluwarsa keluar dulu), kartu stok, transfer antar cabang, dan opname.
- **Pembelian**: pesanan ke pemasok, terima sebagian, hutang dan pelunasannya, serta retur ke pemasok.
- **Pelanggan**: tingkat member, poin, dan piutang dengan batas.
- **Keuangan**: setiap transaksi membuat jurnal berpasangan sendiri. Ada laba rugi, neraca, buku besar, dan umur piutang.
- **Akses**: peran bisa dibuat sendiri dengan izin yang dicentang, pengguna dibatasi per cabang, dan perubahan penting tercatat di jejak.
- **Pemeriksaan data**: 20 pencocokan antara stok, batch, jurnal, piutang, hutang, dan poin, dari menu Laporan atau `alat/periksa.php`.

| Berkas skema | Tabel | Isinya |
|---|---:|---|
| `001_akses.sql` | 12 | cabang, gudang, pengguna, peran, izin, sesi, jejak |
| `002_katalog.sql` | 19 | produk, varian, satuan, barcode, harga, pemasok, pelanggan |
| `003_keuangan.sql` | 4 | akun, jurnal, cara bayar |
| `004_persediaan.sql` | 16 | pembelian, penerimaan, hutang, stok, batch, opname, transfer |
| `005_penjualan.sql` | 20 | promo, voucher, shift, penjualan, pembayaran, piutang, retur, poin |

Satu tabel lagi, `migrasi`, mencatat berkas skema yang sudah terpasang.

## Memasang di AzzuraPanel

Butuh AzzuraPanel 1.0.31 atau yang lebih baru, dan server database utama (MariaDB) di menu Database.

1. Di menu Aplikasi, pilih Buat aplikasi, lalu GitHub. Isi alamatnya dengan `https://github.com/dypras666/azzurapanel/tree/main/contoh/kasir-php`.
2. Pilih jenis "Situs atau API PHP", versi PHP 8.3, dan database MariaDB. Panel membuatkan database beserta sandinya, lalu mengisi `DATABASE_URL`.
3. Buat, buka alamatnya, lalu buat akun pemilik. Tabelnya dipasang saat itu juga.

Tambahkan variabel `DB_TETAP` berisi `1` di setelan aplikasinya supaya sambungan database dipakai ulang. Kalau alamatnya dibuka ke internet, isi `KASIR_KUNCI_PASANG` sebelum membuat akun pemilik.

### Sebagai container

Untuk panel yang lebih lama, aplikasi ini bisa berjalan di container berisi nginx dan PHP 8.3. Grafik "container" di hasil uji memakai susunan ini.

1. Di menu Database, buat database `kasir`. Pada "Dipakai dari mana?" pilih "Container dan perangkat lain di rumah", lalu catat sandinya.
2. Taruh isi folder ini di `/srv/kasir-php`.
3. Di menu Container, buat container baru:

| Isian | Nilai |
|---|---|
| Nama | `kasir-php` |
| Image | `serversideup/php:8.3-fpm-nginx-alpine` |
| Port | `8090` → `8080` |
| Penyimpanan data | `/srv/kasir-php` → `/var/www/html` |
| Batas memori | 256 MB |

4. Isi variabelnya, buat, lalu buka `http://alamat-stb:8090` dan buat akun pemilik.

| Variabel | Nilai |
|---|---|
| `DATABASE_URL` | `mysql://kasir:SANDI@host.containers.internal:3306/kasir` |
| `DB_TETAP` | `1` |
| `TZ` dan `PHP_DATE_TIMEZONE` | `Asia/Jakarta` |
| `PHP_OPCACHE_ENABLE` | `1` |
| `PHP_FPM_PM_CONTROL` | `static` |
| `PHP_FPM_PM_MAX_CHILDREN` | `6` |
| `NGINX_ACCESS_LOG` | `/dev/null` |

Setelah berkas PHP diganti, mulai ulang containernya, karena image ini tidak memeriksa perubahan berkas.

## Memasang di Laragon

1. Taruh folder ini di `C:\laragon\www\kasir-php`.
2. Buat database `kasir` di HeidiSQL.
3. Buka `http://localhost/kasir-php/` dan buat akun pemilik.

Kalau MySQL-nya memakai sandi, buat berkas `.env` di folder aplikasi berisi `DATABASE_URL=mysql://pengguna:sandi@127.0.0.1:3306/kasir`.

## Memasang di VPS atau panel lain

Butuh PHP 8.3 dengan `pdo_mysql` dan `mbstring`, serta MySQL atau MariaDB. Yang sudah diuji: MySQL 8.0 dan MariaDB 11.8. Arahkan folder web ke `public/`. Di Apache, `.htaccess`-nya sudah ada. Di nginx:

```nginx
root /jalur/kasir-php/public;
location / { try_files $uri /index.php$is_args$args; }
location = /index.php {
  include fastcgi_params;
  fastcgi_param SCRIPT_FILENAME $document_root/index.php;
  fastcgi_pass unix:/run/php/php8.3-fpm.sock;
}
```

## Variabel

| Nama | Bawaan | Kegunaan |
|---|---|---|
| `DATABASE_URL` | `mysql://root@127.0.0.1:3306/kasir` | alamat database |
| `DB_TETAP` | `0` | `1` memakai lagi sambungan database. Pakai hanya kalau jumlah pekerja PHP lebih kecil dari `max_connections` |
| `TZ` | `Asia/Jakarta` | zona waktu toko |
| `KASIR_KUNCI_PASANG` | kosong | kalau diisi, akun pemilik hanya bisa dibuat dengan kunci ini. Isi kalau alamatnya bisa dibuka dari internet |
| `PROXY_DIPERCAYA` | kosong | alamat reverse proxy, dipisah koma, supaya alamat pengunjung yang asli terbaca |
| `KASIR_WAKTU` | `0` | `1` menambahkan lama PHP dan database ke setiap jawaban, untuk mengukur |

Semuanya juga bisa ditulis di berkas `.env`.

## Dari terminal

```sh
php alat/pasang.php                          # memasang atau memperbarui tabel
KASIR_SANDI=... php alat/isi.php 90 60       # data contoh: 90 hari, 60 transaksi per cabang per hari
php alat/periksa.php                         # mencocokkan stok, uang, dan jurnal
```

Data contoh hanya bisa diisikan ke database yang masih kosong. Akunnya `pemilik`, `manajer`, `akuntan`, `gudang`, dan `kasir1` sampai `kasir6`, semuanya memakai sandi dari `KASIR_SANDI`.

## Menguji

```sh
php uji/jalankan.php --serentak=4            # semua uji, di database sementara yang dihapus lagi
node uji/grafik.mjs                          # membuat ulang grafik dari uji/angka/
```

Untuk menambah server pembanding ke grafik, jalankan ini di server itu, lalu taruh hasilnya di `uji/angka/`:

```sh
KASIR_SANDI=... node uji/beban.mjs http://127.0.0.1:8090 --data-contoh --nama "Server A" --simpan beban-server-a-1.json
php uji/cpu.php "Server A" > cpu-server-a.json
```

`beban.mjs` mencatat ribuan penjualan, jadi arahkan hanya ke database contoh. Urutan kerjanya sama di server mana pun, sehingga hasil dua server bisa dibandingkan langsung.

Di Windows tanpa `DB_TETAP=1`, setiap permintaan memakai satu port sementara selama dua menit, dan jatahnya hanya 16 ribu. Pendekkan tahapnya dengan `--detik 8,5,4,3,3`, lalu beri jeda sebelum mengulang.

## Batasnya

- Kasir harus tersambung ke server. Belum ada mode tanpa jaringan.
- Struk dicetak lewat dialog cetak browser.
- QRIS dan kartu hanya dicatat, tidak tersambung ke penyedia pembayaran.
