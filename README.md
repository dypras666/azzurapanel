# AzzuraPanel

Panel server yang ringan untuk STB dan server kecil berprosesor arm64, misalnya STB Amlogic yang dipasangi Armbian. Satu program tanpa ketergantungan: halaman web yang nyaman di HP, API, dan MCP ada di dalamnya.

Dibuat untuk perangkat dengan RAM 1 sampai 2 GB. Diukur di STB Amlogic S905X dengan RAM 2 GB dan microSD:

| | |
| --- | --- |
| RAM panel | 15 sampai 20 MB |
| Ukuran unduhan | sekitar 4 MB |
| MariaDB dengan setelan hemat dari panel | sekitar 71 MB saat menganggur (bawaan Debian 118 MB) |
| Firewall | dijalankan kernel, tanpa proses tambahan |
| Bagian dan plugin yang dimatikan | tidak menjalankan apa pun |

![Tampilan di PC](docs/layar-pc.png)

<img src="docs/layar-hp.png" alt="Tampilan di HP" width="300">

Tampilannya seperti desktop: halaman Ringkasan berupa meja berisi widget yang bisa digeser dan disembunyikan, halaman lain terbuka sebagai jendela, dan gambar latarnya bisa diganti (ada beberapa bawaan, atau pakai foto sendiri). Susunan dan latar itu disimpan di browser masing-masing, jadi tidak membebani STB.
Panel bisa dipakai dalam bahasa Indonesia atau Inggris. Bahasanya dipilih di halaman masuk atau di Pengaturan dan berlaku per browser. Di Pengaturan juga ada zona waktu STB, dan pilihan apakah jam di panel mengikuti jam perangkat atau jam STB.

## Memasang

Butuh Debian 13 (trixie) atau Armbian yang berbasis Debian 13, prosesor arm64, dan systemd. Jalankan di server:

```sh
curl -fsSL https://github.com/dypras666/azzurapanel/releases/latest/download/pasang.sh | sudo bash
```

Pemasang mengunduh rilis terbaru, mencocokkan sha256-nya, memasang panel, lalu menampilkan alamat panel beserta kode awal. Buka alamat itu dari HP atau PC di jaringan yang sama, buat sandi, dan ikuti panduan penyiapannya. Di panduan itu kamu memilih bagian mana yang mau dipakai; paket Debian-nya baru diunduh saat itu.

Yang dipasang sejak awal hanya panelnya, ditambah dua bagian yang langsung menyala: optimasi STB dan pembaruan keamanan Debian. Untuk memasang bagian lain sekaligus:

```sh
curl -fsSL https://github.com/dypras666/azzurapanel/releases/latest/download/pasang.sh | sudo AZZURA_MODUL=aplikasi,database,container bash
```

| Variabel | Gunanya |
| --- | --- |
| `AZZURA_MODUL=a,b` | bagian yang langsung dinyalakan: `aplikasi`, `database`, `container`, `domain`, `optimasi`, `pembaruan`. Kosong berarti panel saja |
| `AZZURA_VERSI=1.2.3` | memasang rilis tertentu, bukan yang terbaru |
| `AZZURA_PAKSA=1` | tetap memasang di sistem yang bukan Debian 13, dengan risiko sendiri |

Panel memakai port 8088 (HTTP) dan 8443 (HTTPS). Datanya ada di `/var/lib/azzurapanel`.

## Bagian panel

Panel ini modular. Tiap bagian bisa dinyalakan dan dimatikan dari halaman **Plugin**. Bagian yang mati hilang dari menu, layanannya berhenti, dan datanya tetap ada.

| Bagian | Isinya | Penyimpanan | RAM |
| --- | --- | --- | --- |
| Aplikasi Bun | situs, API, dan bot JavaScript atau TypeScript, langsung di server tanpa container | Bun diunduh saat pertama dipakai | sesuai aplikasinya |
| MariaDB | database, pengguna, cadangan harian, pulihkan, impor `.sql`, dan beberapa versi MariaDB berdampingan | 200 MB | sekitar 71 MB |
| Container | program siap pakai dari Docker Hub, dijalankan Podman (bukan Docker) | 110 MB | 0 selama tidak ada container yang jalan |
| Domain dan SSL | membuka aplikasi ke internet lewat Cloudflare Tunnel, mengatur DNS di Cloudflare, dan sertifikat Let's Encrypt | cloudflared diunduh saat pertama dipakai | sesuai pemakaian |
| Mode Desktop (plugin dari katalog) | layar HDMI menjadi desktop ringan (menu Mulai, dok, aplikasi dibuka sebagai jendela) atau menampilkan satu aplikasi layar penuh, dipakai dengan keyboard dan mouse USB. Hanya satu browser ringan (cage dan cog), tanpa desktop lengkap, dan data browsernya di RAM supaya microSD awet | 494 MB | sekitar 240 MB selama menyala, 0 saat mati |
| Optimasi STB | setelan kernel supaya CPU, penyimpanan, dan RAM dipakai sebaik mungkin di perangkat kecil | 0 | 0 |
| Firewall | hanya port yang perlu yang terbuka, dengan nftables | 1 MB | 0 |
| WAF | menyaring permintaan ke alamat publik sebelum sampai ke aplikasi | 0 | di dalam panel |
| Pembaruan keamanan | tambalan keamanan Debian dipasang sendiri tiap hari | 0 | 0 di antara dua pemeriksaan |

## Plugin

Plugin adalah kemampuan tambahan yang dipasang dari halaman **Plugin** dengan satu tombol. Yang tidak dipasang tidak ada di server, dan yang dimatikan tidak menjalankan apa pun. Ada dua jenis:

- **alat**: satu berkas JavaScript yang dijalankan Bun hanya saat dipicu (jadwal, tombol, atau kejadian di panel), lalu berhenti;
- **container**: resep container yang sudah diatur untuk perangkat kecil.

| Plugin | Jenis | Gunanya |
| --- | --- | --- |
| Cadangan Otomatis | alat | mengirim cadangan database ke S3 dan yang sejenis (Cloudflare R2, Backblaze B2, MinIO), ke Google Drive dan layanan lain lewat rclone, dan ke Telegram, dengan retensi |
| Notifikasi Telegram | alat | mengirim pesan saat panel menemukan masalah, misalnya penyimpanan hampir penuh |
| Uji Kecepatan | alat | mengukur kecepatan internet server |
| Adminer | container | Adminer 6.3, halaman web untuk melihat dan mengubah isi database |
| AzzrDbManager | halaman | pengelola isi database di dalam panel: tabel, baris, struktur, konsol SQL dengan editor berwarna, dan pengguna database beserta izinnya, tanpa proses tambahan |
| AzzrFileManager | halaman | pengelola berkas di dalam panel: pohon folder, unggah dan unduh, salin, pindah, ganti nama, kompres dan ekstrak ZIP, serta penyunting teks berwarna |
| AzzWifi Manager | halaman | WiFi bawaan STB sebagai hotspot atau penyambung ke jaringan lain, dengan halaman sambutan berisi tautan aplikasi, berita, logo, dan latar pilihan sendiri |
| Statistik | halaman | apa saja yang sedang berjalan di server dan siapa pemakai CPU dan RAM terbesar saat ini, per aplikasi, container, plugin, dan layanan atau per proses, tanpa proses tambahan |
| PostgreSQL | container | PostgreSQL dengan setelan untuk RAM kecil; versinya dipilih saat memasang: 18 (bawaan), 19, 17, atau 16 |
| Valkey | container | Valkey 9, pengganti Redis untuk cache dan antrean |
| Mosquitto | container | server MQTT untuk rumah pintar dan IoT (sensor, ESP32, Home Assistant), hemat RAM dan CPU |

Katalognya ada di folder [`plugin/`](plugin) repo ini. Panel mengambil katalog terbaru dari sini dan mencocokkan sha256 tiap skrip sebelum memasangnya.

## Keamanan

- **Firewall.** Aturannya ada di tabel nftables milik panel sendiri, jadi aturan lain di server tidak disentuh. Port SSH dan port panel selalu ikut dibuka. Bawaannya port hanya bisa dimasuki dari jaringan rumah, dan percobaan menebak sandi SSH dari internet diblokir sementara.
- **WAF.** Memeriksa alamat dan tajuk permintaan ke alamat publik: pemindai, percobaan menyusup lewat alamat web, dan serbuan permintaan dari satu alamat IP. Isi formulir dan berkas yang diunggah tidak diperiksa, jadi aplikasi tetap perlu diperbarui.
- **Pembaruan keamanan Debian.** Tiap hari, hanya paket dari arsip keamanan Debian, tanpa menghapus atau menambah paket lain. Layanan yang memakai pustaka lama dimulai ulang. Kernel dan paket boot tidak pernah disentuh, dan server tidak pernah dimulai ulang sendiri.
- **Pembaruan panel.** Panel memeriksa rilis baru sekali sehari dan memasangnya sendiri. Unduhan dicocokkan dengan sha256 dari rilis yang sama, dan kalau panel versi baru tidak mau menyala, versi lama dikembalikan. Bisa dimatikan di **Pengaturan**. Rilis belum ditandatangani: yang dipercaya adalah HTTPS ke GitHub Releases repo ini.
- **Panel.** Berjalan di dalam kotak pasir systemd, sandi disimpan sebagai hash, masuk bisa ditambah verifikasi dua langkah (kode dari aplikasi autentikator), dan token API punya tiga tingkat izin.

Tidak ada perangkat lunak yang bisa menjamin bebas celah. Yang dilakukan panel ini adalah menutup pintu yang tidak perlu dan memasang tambalan secepat mungkin.

## Perintah di server

| Perintah | Gunanya |
| --- | --- |
| `azzurapanel info` | versi, alamat panel, bagian yang menyala, dan hasil pembaruan terakhir |
| `sudo azzurapanel reset-sandi` | lupa sandi atau kehilangan HP autentikator: menghapus sandi panel dan verifikasi dua langkah, lalu menampilkan alamat untuk membuat sandi baru. Token API tetap berlaku |
| `sudo azzurapanel perbarui` | memperbarui panel sekarang juga |
| `sudo azzurapanel kode` | menampilkan kode awal yang belum dipakai |
| `journalctl -u azzurapanel` | log panel |

## API dan MCP

Halaman web, API, dan MCP memakai daftar operasi yang sama, jadi semua yang bisa dilakukan di web bisa juga lewat API dan oleh asisten AI.

Buat token di menu **API & MCP**. Izinnya `baca` (hanya melihat), `kelola` (membuat dan mengatur), atau `penuh` (termasuk menghapus). Token tidak bisa membuat token lain atau mengganti sandi.

```sh
curl -H "Authorization: Bearer TOKEN" http://ALAMAT:8088/api/v1/sistem
```

Daftar lengkap alamat API ada di `/api/v1/openapi.json`.

Untuk MCP, tambahkan server HTTP di klien MCP yang kamu pakai:

| | |
| --- | --- |
| Alamat | `http://ALAMAT:8088/mcp` |
| Tajuk | `Authorization: Bearer TOKEN` |

## Mencopot

```sh
sudo sh /opt/azzurapanel/copot.sh
```

Panel, layanannya, dan aturan firewall-nya dilepas. Data panel, kode aplikasi, container, dan database dibiarkan. Untuk ikut menghapus data panel dan kode aplikasi:

```sh
sudo AZZURA_HAPUS_DATA=1 sh /opt/azzurapanel/copot.sh
```

Database MariaDB dan paket Debian tidak pernah dihapus skrip ini.

## Mengembangkan

Butuh Go 1.27 atau lebih baru. Tidak ada pustaka luar.

```sh
go run ./panel -demo -data ./data-uji    # panel dengan data contoh, hanya bisa dibuka dari komputer itu
go vet ./... && go test ./...            # pemeriksaan
./bangun.sh                              # berkas rilis di dist/
```

| Folder | Isinya |
| --- | --- |
| `panel/` | kode Go panel: operasi, API, MCP, dan mesin tiap bagian |
| `web/` | halaman web, tanpa kerangka kerja dan tanpa langkah bangun |
| `pasang/` | pemasang di dalam arsip rilis, berkas layanan systemd, dan skrip copot |
| `plugin/` | katalog plugin |
| `contoh/` | contoh aplikasi yang bisa dipasang dari panel |
| `pasang.sh` | pemasang satu baris |
| `tanam.go` | menanam `web/`, `plugin/`, dan `contoh/` ke dalam program |

### Bahasa

Teks di kode tetap ditulis dalam bahasa Indonesia. Terjemahannya ada di `web/bahasa/<kode>.json`, satu berkas untuk satu bahasa.

- Di `web/`, teks yang tampil dibungkus `tj('Simpan')` atau `` tj`Hapus ${nama}?` ``. Teks yang datang dari server (pesan galat, judul tugas, keterangan plugin) dilewatkan ke `tjs(...)`.
- Server selalu menjawab dalam bahasa Indonesia. Pencocokan ke bahasa lain terjadi di browser, jadi STB tidak terbebani.
- `go test ./panel` gagal kalau ada teks yang belum punya terjemahan. Jalankan `AZZURA_TULIS_BAHASA=1 go test -run TestBahasa ./panel` untuk menambahkan kuncinya ke kamus, lalu isi terjemahan yang masih kosong.
- Bahasa baru: salin `web/bahasa/en.json` menjadi `web/bahasa/<kode>.json`, terjemahkan isinya, lalu daftarkan kodenya di `daftarBahasa` (`web/bahasa.js`).

Rilis dibuat GitHub Actions saat tag `v1.2.3` didorong. Nomor di tag harus sama dengan `Versi` di `panel/inti.go`.

## Lisensi

[MIT](LICENSE)
