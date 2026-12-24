# AzzuraPanel

Panel server yang ringan untuk STB dan server kecil berprosesor arm64, misalnya STB Amlogic yang dipasangi Armbian. Satu program tanpa ketergantungan: halaman web yang nyaman di HP, API, dan MCP ada di dalamnya.

Diukur di STB Amlogic S905X dengan RAM 2 GB: panel memakai 15 sampai 20 MB RAM, unduhannya sekitar 4 MB, dan bagian yang dimatikan tidak menjalankan apa pun.

Tampilannya seperti desktop: Ringkasan berupa meja berisi widget yang bisa digeser, halaman lain terbuka sebagai jendela, dan latarnya bisa diganti. Bahasanya Indonesia atau Inggris, dipilih per browser.

![Ringkasan](docs/layar-ringkasan.png)

| Aplikasi | Isi database |
| --- | --- |
| ![Aplikasi](docs/layar-aplikasi.png) | ![Isi tabel database](docs/layar-database.png) |
| **Statistik** | **Berkas** |
| ![Statistik](docs/layar-statistik.png) | ![Pengelola berkas](docs/layar-berkas.png) |

<p>
<img src="docs/hp-ringkasan.png" alt="Ringkasan di HP" width="240">
<img src="docs/hp-aplikasi.png" alt="Aplikasi di HP" width="240">
<img src="docs/hp-statistik.png" alt="Statistik di HP" width="240">
</p>

## Memasang

Butuh Debian 13 (trixie) atau Armbian yang berbasis Debian 13, prosesor arm64, dan systemd.

```sh
curl -fsSL https://github.com/dypras666/azzurapanel/releases/latest/download/pasang.sh | sudo bash
```

Pemasang menampilkan alamat panel dan kode awal. Buka alamat itu dari HP atau PC di jaringan yang sama, buat sandi, lalu pilih bagian yang mau dipakai di panduannya. Panel memakai port 8088 (HTTP) dan 8443 (HTTPS), dan datanya ada di `/var/lib/azzurapanel`.

![Panduan penyiapan](docs/layar-panduan.png)

| Variabel pemasang | Gunanya |
| --- | --- |
| `AZZURA_MODUL=a,b` | bagian yang langsung dinyalakan: `aplikasi`, `database`, `container`, `domain`, `optimasi`, `pembaruan`. Tanpa variabel ini yang menyala `optimasi` dan `pembaruan`; kosong berarti panel saja |
| `AZZURA_VERSI=1.2.3` | memasang rilis tertentu, bukan yang terbaru |
| `AZZURA_PAKSA=1` | tetap memasang di sistem yang bukan Debian 13, dengan risiko sendiri |

Variabel ditulis setelah `sudo`, misalnya `sudo AZZURA_MODUL=aplikasi,database bash`.

## Bagian panel

Tiap bagian dinyalakan dan dimatikan dari halaman **Plugin**. Yang mati hilang dari menu, layanannya berhenti, dan datanya tetap ada.

| Bagian | Isinya | RAM |
| --- | --- | --- |
| Aplikasi Bun | situs, API, dan bot JavaScript atau TypeScript tanpa container | sesuai aplikasinya |
| MariaDB | database, pengguna, cadangan harian, impor `.sql`, dan beberapa versi berdampingan | sekitar 71 MB |
| Container | program siap pakai dari Docker Hub, dijalankan Podman | 0 selama tidak ada yang jalan |
| Domain dan SSL | Cloudflare Tunnel, DNS Cloudflare, dan sertifikat Let's Encrypt | sesuai pemakaian |
| Optimasi STB | setelan kernel untuk perangkat kecil | 0 |
| Firewall | hanya port yang perlu yang terbuka, dengan nftables | 0 |
| WAF | menyaring permintaan ke alamat publik sebelum sampai ke aplikasi | di dalam panel |
| Pembaruan keamanan | tambalan keamanan Debian dipasang sendiri tiap hari | 0 |

## Plugin

Kemampuan tambahan yang dipasang dari halaman **Plugin** dengan satu tombol. Yang tidak dipasang tidak ada di server. Katalognya ada di folder [`plugin/`](plugin), dan sha256 tiap skrip dicocokkan sebelum dipasang.

| Plugin | Jenis | Gunanya |
| --- | --- | --- |
| Cadangan Otomatis | alat | mengirim cadangan database ke S3 dan sejenisnya, ke rclone (Google Drive dan lain-lain), dan ke Telegram |
| Notifikasi Telegram | alat | mengirim pesan saat panel menemukan masalah |
| Uji Kecepatan | alat | mengukur kecepatan internet server |
| AzzrDbManager | halaman | melihat dan mengubah isi database, konsol SQL, dan pengguna database beserta izinnya |
| AzzrFileManager | halaman | pengelola berkas: unggah, unduh, salin, pindah, ZIP, dan penyunting teks |
| AzzWifi Manager | halaman | WiFi bawaan STB sebagai hotspot atau penyambung ke jaringan lain, dengan halaman sambutan |
| Statistik | halaman | pemakai CPU dan RAM terbesar saat ini, per aplikasi, container, layanan, atau proses |
| Adminer | container | halaman web pengelola database |
| PostgreSQL | container | PostgreSQL 16 sampai 19 dengan setelan untuk RAM kecil |
| Valkey | container | pengganti Redis untuk cache dan antrean |
| Mosquitto | container | server MQTT untuk rumah pintar dan IoT |
| Mode Desktop | layar | layar HDMI menjadi desktop ringan atau menampilkan satu aplikasi layar penuh (494 MB, sekitar 240 MB RAM selama menyala) |

Jenis **alat** hanya berjalan saat dipicu lalu berhenti, dan jenis **halaman** tidak menambah proses apa pun.

## Keamanan

- **Firewall.** Tabel nftables milik panel sendiri, jadi aturan lain tidak disentuh. Bawaannya port hanya bisa dimasuki dari jaringan rumah, dan percobaan menebak sandi SSH diblokir sementara.
- **WAF.** Menolak pemindai, percobaan menyusup lewat alamat web, dan serbuan permintaan. Isi formulir dan berkas unggahan tidak diperiksa.
- **Pembaruan Debian.** Hanya paket dari arsip keamanan. Kernel tidak disentuh dan server tidak pernah dimulai ulang sendiri.
- **Pembaruan panel.** Sekali sehari, dicocokkan dengan sha256, dan versi lama dikembalikan kalau versi baru tidak mau menyala. Bisa dimatikan di **Pengaturan**. Rilis belum ditandatangani.
- **Panel.** Kotak pasir systemd, sandi disimpan sebagai hash, verifikasi dua langkah, dan token API dengan tiga tingkat izin.

## Perintah di server

| Perintah | Gunanya |
| --- | --- |
| `azzurapanel info` | versi, alamat panel, bagian yang menyala, dan hasil pembaruan terakhir |
| `sudo azzurapanel kode` | menampilkan kode awal yang belum dipakai |
| `sudo azzurapanel perbarui` | memperbarui panel sekarang juga |
| `sudo azzurapanel reset-sandi` | lupa sandi atau kehilangan HP autentikator: menghapus sandi dan verifikasi dua langkah. Token API tetap berlaku |
| `journalctl -u azzurapanel` | log panel |
| `sudo sh /opt/azzurapanel/copot.sh` | mencopot panel. Data dibiarkan; tambahkan `AZZURA_HAPUS_DATA=1` setelah `sudo` untuk ikut menghapus data panel dan kode aplikasi. Database MariaDB tidak pernah dihapus |

## API dan MCP

Web, API, dan MCP memakai daftar operasi yang sama. Buat token di menu **API & MCP** dengan izin `baca`, `kelola`, atau `penuh` (termasuk menghapus).

```sh
curl -H "Authorization: Bearer TOKEN" http://ALAMAT:8088/api/v1/sistem
```

Daftar alamat API ada di `/api/v1/openapi.json`. Untuk MCP, tambahkan server HTTP `http://ALAMAT:8088/mcp` dengan tajuk yang sama di klien MCP yang kamu pakai.

## Mengembangkan

Butuh Go 1.27 atau lebih baru, tanpa pustaka luar.

```sh
go run ./panel -demo -data ./data-uji    # panel dengan data contoh, hanya bisa dibuka dari komputer itu
go vet ./... && go test ./...            # pemeriksaan
./bangun.sh                              # berkas rilis di dist/
```

Kode Go ada di `panel/`, halaman web di `web/` (tanpa kerangka kerja dan tanpa langkah bangun), katalog plugin di `plugin/`, contoh aplikasi di `contoh/`, dan pemasang beserta berkas systemd di `pasang/`. Teks di kode ditulis dalam bahasa Indonesia, dan terjemahannya ada di `web/bahasa/<kode>.json`. `go test ./panel` gagal kalau ada teks yang belum punya terjemahan; jalankan `AZZURA_TULIS_BAHASA=1 go test -run TestBahasa ./panel` untuk menambahkan kuncinya, lalu isi yang masih kosong. Bahasa baru didaftarkan di `daftarBahasa` (`web/bahasa.js`).

Rilis dibuat GitHub Actions saat tag `v1.2.3` didorong; nomornya harus sama dengan `Versi` di `panel/inti.go`.

## Lisensi

[MIT](LICENSE)
