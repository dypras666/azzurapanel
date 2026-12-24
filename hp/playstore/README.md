# Bahan Play Store

Teks dan jawaban untuk Play Console. Gambarnya ada di `gambar/`.

| Berkas | Dipakai untuk |
| --- | --- |
| `gambar/ikon-512.png` | Ikon aplikasi, 512 x 512 |
| `gambar/unggulan-1024x500.png` | Grafis unggulan |
| `gambar/layar-*.png` | Tangkapan layar ponsel |
| `kebijakan-privasi.md` | Halaman kebijakan privasi, harus bisa dibuka umum |

## Listingan, bahasa Indonesia (id)

Nama aplikasi (paling banyak 30 huruf):

> AzzuraPanel

Deskripsi singkat (paling banyak 80 huruf):

> Temukan dan kelola server STB AzzuraPanel di jaringan rumah dari HP.

Deskripsi lengkap:

> AzzuraPanel mengubah STB bekas menjadi server rumah. Aplikasi ini menemukan STB itu di jaringan kamu, lalu membuka panelnya, jadi kamu tidak perlu lagi mencari alamat IP-nya.
>
> YANG BISA DILAKUKAN
> • Mencari STB AzzuraPanel di Wi-Fi yang sama secara otomatis
> • Tetap ketemu walau alamat IP STB berubah
> • Membuka panel lewat hotspot STB, walau Wi-Fi itu tidak punya internet
> • Mengetik alamat sendiri kalau STB ada di jaringan lain
> • Mengelola aplikasi, database, container, berkas, dan domain dari panelnya
> • Mencoba demo dengan data contoh sebelum punya server
>
> YANG DIBUTUHKAN
> Aplikasi ini butuh server AzzuraPanel milik kamu sendiri yang sudah terpasang di STB arm64 atau perangkat lain dengan Debian atau Armbian. Tanpa server itu, yang bisa dibuka hanya demonya. AzzuraPanel gratis dan kodenya terbuka: github.com/dypras666/azzurapanel
>
> PRIVASI
> Tanpa iklan, tanpa pelacak, dan tanpa akun. Aplikasi hanya berbicara dengan server milik kamu. Demo dimuat dari GitHub Pages kalau kamu membukanya.

## Listing, English (en-US)

App name: `AzzuraPanel`

Short description:

> Find and manage your AzzuraPanel home server on your local network.

Full description:

> AzzuraPanel turns an old TV box into a home server. This app finds that box on your network and opens its panel, so you never have to look up its IP address again.
>
> WHAT IT DOES
> • Finds AzzuraPanel servers on the same Wi-Fi automatically
> • Still finds them after their IP address changes
> • Opens the panel through the box's own hotspot, even without internet
> • Lets you type an address when the box is on another network
> • Manage apps, databases, containers, files, and domains from the panel
> • Try a demo with sample data before you have a server
>
> WHAT YOU NEED
> This app needs your own AzzuraPanel server, installed on an arm64 TV box or another device running Debian or Armbian. Without one, only the demo works. AzzuraPanel is free and open source: github.com/dypras666/azzurapanel
>
> PRIVACY
> No ads, no trackers, no account. The app only talks to your own server. The demo is loaded from GitHub Pages when you open it.

## Isian Play Console

| Bagian | Isi |
| --- | --- |
| Nama paket | `io.github.dypras666.azzurapanel` (tidak bisa diganti setelah terbit) |
| Kategori | Alat (Tools) |
| Gratis atau berbayar | Gratis |
| Iklan | Tidak ada |
| Keamanan data | Tidak mengumpulkan dan tidak membagikan data. Data hanya dikirim ke server milik pengguna sendiri |
| Target usia | 18 tahun ke atas |
| Rating konten | Kategori utilitas. Konten online "Ya", yang lain "Tidak" |
| Akses aplikasi | Sebagian fitur dibatasi: butuh server AzzuraPanel. Peninjau memakai demo, petunjuknya di bawah |
| Kebijakan privasi | Alamat `kebijakan-privasi.md` di GitHub |

Petunjuk untuk peninjau di Detail login:

> No account is needed. Tap "Coba demo" (Try demo) on the first screen to open a full demo panel with sample data. It needs an internet connection. If the demo ever asks for a password, use `azzura-demo`. Finding a real server requires an AzzuraPanel device on the same Wi-Fi network.

## Membangun

Naikkan nomor sesudah tanda `+` di `version` pada `pubspec.yaml` setiap kali mengunggah, lalu:

```sh
flutter build appbundle --release    # hasilnya build/app/outputs/bundle/release/app-release.aab
```

Saat membuat aplikasi di Play Console, pilih memakai kunci tanda tangan sendiri (kunci rilis yang sama dengan APK di
GitHub). Kalau kuncinya dibuatkan Google, aplikasi dari Play Store dan APK dari GitHub tidak bisa saling memperbarui.
