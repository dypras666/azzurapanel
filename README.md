# AzzuraPanel

**Bahasa Indonesia** · [English](README.en.md)

Panel server yang ringan untuk STB dan server kecil berprosesor arm64. Satu program tanpa ketergantungan: halaman web yang nyaman di HP, API, dan MCP ada di dalamnya. Panelnya sendiri memakai 15 sampai 20 MB RAM.

![Ringkasan](docs/layar-ringkasan.png)

**[Coba demonya di browser](https://dypras666.github.io/azzurapanel/)** · [Live demo in English](https://dypras666.github.io/azzurapanel/en/)

## Yang bisa dijalankan

| Untuk aplikasi | Versi |
| --- | --- |
| PHP | **8.3**, **8.4**, **8.5**, dan **8.6**, dipilih per aplikasi. Ada OPcache, Composer 2, dan ekstensi seperti MySQL, SQLite, Redis, GD, intl, dan SOAP. Cocok untuk Laravel |
| JavaScript dan TypeScript | **Bun 1.3.9** sampai yang terbaru, dipilih per aplikasi |
| Next.js | hasil build `standalone`, dijalankan dengan **Node.js 24** |
| Go | **1.27**, dibangun langsung di perangkat |
| Rust, C, dan lainnya | program jadi untuk Linux arm64 |
| Container | image arm64 dari Docker Hub dan registry lain, lewat Podman |

| Database dan layanan | Versi |
| --- | --- |
| MariaDB | **11.8** dari Debian sebagai server utama. Bisa ditambah **10.11**, **11.4**, **11.8**, **12.3**, dan **13.1**, berjalan berdampingan |
| PostgreSQL | **16**, **17**, **18**, dan **19** |
| Valkey (pengganti Redis) | **9.2** |
| Mosquitto (MQTT) | **2.1** |
| AzzrMySqlRust | database berbahasa MySQL 8 yang ditulis dengan Rust |
| AzzrPgRust | setara PostgreSQL 18, ditulis dengan Rust, masih beta |

MariaDB dan Bun mengikuti daftar rilis resminya, jadi pilihan di panel bisa lebih baru dari tabel ini. Selain MariaDB, semua database dan layanan di atas dipasang dari halaman **Plugin**.

## Perangkat yang cocok

Syaratnya tiga: prosesor **arm64 (64-bit)**, sistem **Debian 13 (trixie)** atau turunannya seperti Armbian, dan **systemd**.

| Perangkat | Keadaan |
| --- | --- |
| STB Fiberhome HG680P (Amlogic S905X, RAM 2 GB) dengan Armbian | sudah diuji, semua angka di dokumentasi diukur di sini |
| STB Amlogic lain yang bisa dipasangi Armbian 64-bit (S905X, S905W, S905X2, dan sejenisnya) | seharusnya cocok, belum diuji |
| Papan arm64 lain dengan Debian 13: Raspberry Pi 3, 4, 5, Orange Pi, dan sejenisnya | seharusnya cocok, belum diuji |
| VPS arm64 dengan Debian 13 | seharusnya cocok, belum diuji |
| Sistem 32-bit (armhf) dan PC atau server x86 | tidak didukung |

Panel ini dibuat untuk perangkat dengan RAM 1 sampai 2 GB.

## Yang harus disiapkan

- Perangkat arm64 seperti di atas, dengan Debian 13 atau Armbian berbasis Debian 13 yang sudah menyala. Untuk STB, Armbian biasanya dijalankan dari microSD.
- Ruang kosong sekitar 300 MB di penyimpanan sistem. Bagian seperti MariaDB (200 MB) dan container (110 MB) butuh tambahan.
- Sambungan internet di perangkat, untuk mengunduh panel dan paket Debian.
- Akses terminal sebagai root atau lewat `sudo`, biasanya lewat SSH.
- HP atau PC di jaringan yang sama, untuk membuka panelnya.

## Alurnya

1. **Pasang.** Jalankan di terminal perangkat:

   ```sh
   curl -fsSL https://github.com/dypras666/azzurapanel/releases/latest/download/pasang.sh | sudo bash
   ```

   Pemasang memeriksa perangkatnya, mengunduh rilis terbaru, lalu menampilkan alamat panel dan kode awal. Kalau perangkatnya punya WiFi, tampil juga nama dan sandi **hotspot darurat**: WiFi yang dipancarkan perangkat itu sendiri saat tidak dapat jaringan, misalnya setelah dipindah, supaya panel tetap bisa dibuka di `http://10.77.0.1:8088`.
2. **Buka panel.** Buka alamat itu (port 8088) dari HP atau PC, masukkan kode awal, dan buat sandi.
3. **Pilih yang dipakai.** Panduan di panel menanyakan bagian mana yang mau dinyalakan: aplikasi, database, container, domain, dan terminal. Paketnya baru diunduh saat dipilih, dan semuanya bisa diubah nanti.
4. **Isi.** Buat aplikasi atau database pertama, atau pasang plugin dari halaman **Plugin**.
5. **Buka ke internet (kalau perlu).** Sambungkan Cloudflare di halaman **Domain** supaya aplikasi bisa dibuka dari luar tanpa IP publik.

Setelah itu panel memperbarui diri sendiri dari rilis di repo ini.

## Menyimpan data database di USB atau NAS

Data PostgreSQL, Valkey, Mosquitto, dan server MariaDB tambahan bisa ditaruh di disk USB (ext4, XFS, Btrfs, atau F2FS) atau di NAS lewat NFS. Tambahkan disknya di halaman **Plugin**, bagian **Penyimpanan**, lalu pilih saat memasang databasenya, atau tekan **Pindahkan data** untuk yang sudah ada. Selama disknya tidak tersambung, database itu berhenti dan tidak pernah menulis ke penyimpanan STB. Begitu disknya kembali, database menyala lagi sendiri.

PostgreSQL dan MariaDB juga bisa punya replika yang selalu mengikuti server utamanya, di STB yang sama atau di STB lain: buka **Replikasi** di plugin PostgreSQL, lalu pasang plugin PostgreSQL Replika. Untuk MariaDB, buka **Database**, bagian **Server**, pilih servernya, lalu **Buka replikasi** dan **Tambah replika**. Membuka replikasi MariaDB memulai ulang servernya sekali dan membuat penyimpanan data lebih lambat, sekitar tiga kali di hard disk yang diuji. Replika bukan pengganti cadangan, karena data yang terhapus di server utama ikut terhapus di sana.

## Contoh: situs Next.js

Situs Next.js dibangun di PC, lalu hasilnya diunggah di halaman **Aplikasi** (Buat aplikasi, lalu Situs Next.js). Isi `output: 'standalone'` di `next.config`, lalu jalankan di folder proyeknya:

```sh
npx next build
tar -czf situs.tar.gz .next/standalone .next/static public
```

Hapus `public` dari perintahnya kalau proyeknya tidak punya folder itu. Di STB situsnya dilayani [azzuranext](https://github.com/dypras666/azzuranext), program Rust yang menjawab hampir semua pengunjung dari simpanan di disk. Situs kecil dengan Next.js 16 memakai 56 MB RAM di HG680P, dan halaman yang sudah tersimpan dijawab dalam 2 milidetik.

## Contoh: aplikasi Go

Kode Go cukup diunggah sebagai arsip (Buat aplikasi, lalu Aplikasi Go) atau diambil dari GitHub, asalkan ada `go.mod` dan programnya membuka port dari variabel `PORT`. AzzrGo membangunnya di STB lalu menjalankan hasilnya langsung, tanpa proses tambahan. API kecil memakai 7 MB RAM di HG680P.

Alat bangunnya diunduh sekali dan memakai 112 MB penyimpanan. Bangun pertama butuh sekitar dua menit dan 340 MB RAM, sesudahnya beberapa detik. Program yang sedang jalan baru diganti kalau bangunnya berhasil. Pustaka yang butuh cgo tidak bisa dibangun di STB. Untuk itu, bangun di PC dan pakai jenis **Program jadi**.

## Contoh: situs PHP

Arsipkan folder proyeknya menjadi `.zip` atau `.tar.gz`, lalu unggah di halaman **Aplikasi** (Buat aplikasi, lalu Aplikasi PHP), atau ambil dari GitHub. Yang dibuka ke pengunjung hanya folder `public`, atau folder lain yang diisi di kolom Folder web. Kalau index-nya tidak ada di `public`, yang dibuka folder utamanya, jadi jangan menaruh cadangan database di sana.

Proyek yang memakai Composer boleh tanpa folder `vendor`. Pustakanya dipasang di STB, dan baru dipasang ulang kalau `composer.json` atau `composer.lock` berubah. Laravel dengan 78 paket selesai dalam setengah menit dan memakai 96 MB RAM di HG680P. Sertakan `composer.lock` supaya versinya sama dengan di PC dan tidak perlu disusun dulu di STB. Kalau tampilannya memakai Vite, sertakan juga `public/build` hasil `npm run build`, karena bagian itu tidak dibangun di STB.

Perintah seperti `php artisan migrate --force` dijalankan dari bagian **Perintah** di halaman aplikasinya, sebagai pengguna aplikasi di kotak pasirnya, bukan root. Proyek Laravel yang baru dipasang masih butuh kunci enkripsi dan tabel database. Perintah untuk membuat keduanya sudah terisi di sana. Kalau database MariaDB dipilih saat aplikasinya dibuat, Laravel langsung memakainya. Kalau tidak, yang dipakai SQLite.

Tersedia PHP 8.3, 8.4, 8.5, dan 8.6 dengan OPcache dan ekstensi yang lazim, termasuk MySQL, GD, dan intl. Situsnya dilayani [azzuraphp](https://github.com/dypras666/azzuraphp) tanpa container dan tanpa nginx, dan aturan di `.htaccess` ikut dijalankan. Pekerja PHP dinyalakan saat ada pengunjung, lalu dihentikan setelah satu menit menganggur.

PHP-nya [dibangun khusus untuk STB](https://github.com/dypras666/azzuraphp-list). Ekstensi yang tidak dipakai bisa dilepas di setelan aplikasinya supaya RAM-nya lebih hemat.

## Contoh: ujian sekolah (CBT)

[contoh/cbt-rust](contoh/cbt-rust) adalah aplikasi ujian yang ditulis dengan Rust: ada ruang admin, guru, wali kelas, dan pengawas, bank soal, serta laporan. Di STB Fiberhome HG680P (RAM 2 GB), uji beban dengan 2000 siswa tiruan selesai tanpa kiriman yang gagal. [Coba demonya di STB asli](https://dypras666.github.io/azzurapanel/aplikasi/). [Hasil lengkap dan cara mengujinya](contoh/cbt-rust#hasil-uji-beban).

## Dokumentasi

Rinciannya ada di [wiki](https://github.com/dypras666/azzurapanel/wiki): [Memasang](https://github.com/dypras666/azzurapanel/wiki/Memasang) · [Bagian panel](https://github.com/dypras666/azzurapanel/wiki/Bagian-panel) · [Plugin](https://github.com/dypras666/azzurapanel/wiki/Plugin) · [Keamanan](https://github.com/dypras666/azzurapanel/wiki/Keamanan) · [Perintah di server](https://github.com/dypras666/azzurapanel/wiki/Perintah-di-server) · [API dan MCP](https://github.com/dypras666/azzurapanel/wiki/API-dan-MCP) · [Mengembangkan](https://github.com/dypras666/azzurapanel/wiki/Mengembangkan)

## Tanya jawab

Punya pertanyaan? Tulis di [Q&A](https://github.com/dypras666/azzurapanel/discussions/categories/q-a). Kalau menemukan kesalahan, laporkan di [Issues](https://github.com/dypras666/azzurapanel/issues).

## Lisensi

[MIT](LICENSE)
