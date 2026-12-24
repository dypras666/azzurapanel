# AzzuraPanel

Panel server yang ringan untuk STB dan server kecil berprosesor arm64, misalnya STB Amlogic yang dipasangi Armbian. Satu program tanpa ketergantungan: halaman web yang nyaman di HP, API, dan MCP ada di dalamnya.

Diukur di STB Amlogic S905X dengan RAM 2 GB: panel memakai 15 sampai 20 MB RAM, unduhannya sekitar 4 MB, dan bagian yang dimatikan tidak menjalankan apa pun.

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

Pemasang menampilkan alamat panel dan kode awal. Buka alamat itu dari HP atau PC di jaringan yang sama, buat sandi, lalu pilih bagian yang mau dipakai.

## Yang ada di dalamnya

- **Aplikasi Bun, MariaDB, dan container Podman**, masing-masing bisa dimatikan supaya tidak memakai RAM.
- **Domain dan SSL** lewat Cloudflare Tunnel dan Let's Encrypt.
- **Plugin** yang dipasang dengan satu tombol: pengelola database dan berkas, statistik, WiFi hotspot, cadangan otomatis, PostgreSQL, Valkey, MQTT, dan Mode Desktop di HDMI.
- **Keamanan**: firewall, WAF, tambalan Debian otomatis, dan verifikasi dua langkah.
- **API dan MCP** dengan daftar operasi yang sama seperti halaman webnya.

## Dokumentasi

Penjelasan lengkapnya ada di [wiki](https://github.com/dypras666/azzurapanel/wiki):

- [Memasang](https://github.com/dypras666/azzurapanel/wiki/Memasang): pilihan pemasang dan cara mencopot
- [Bagian panel](https://github.com/dypras666/azzurapanel/wiki/Bagian-panel)
- [Plugin](https://github.com/dypras666/azzurapanel/wiki/Plugin)
- [Keamanan](https://github.com/dypras666/azzurapanel/wiki/Keamanan)
- [Perintah di server](https://github.com/dypras666/azzurapanel/wiki/Perintah-di-server)
- [API dan MCP](https://github.com/dypras666/azzurapanel/wiki/API-dan-MCP)
- [Mengembangkan](https://github.com/dypras666/azzurapanel/wiki/Mengembangkan)

## Lisensi

[MIT](LICENSE)
