# Aplikasi HP AzzuraPanel

Aplikasi Android dan iOS untuk menemukan STB AzzuraPanel di jaringan, lalu membuka panelnya. Berguna saat STB
pindah jaringan dan alamat IP-nya berubah.

## Cara kerjanya

- Aplikasi membaca alamat HP di Wi-Fi, lalu mencoba semua alamat di subnet `/24` yang sama pada port 8088.
- Panel dikenali dari jawaban `GET /api/v1/saya`, jadi tidak perlu ubahan atau layanan tambahan di STB.
- Alamat `.1` dan `.254` dicoba lebih dulu. Kalau HP tersambung ke hotspot STB, di situlah STB-nya.
- STB yang tidak dapat jaringan memancarkan hotspot darurat (`AzzuraPanel-…`). Sambungkan HP ke sana, buka panelnya
  dari aplikasi, lalu pilih WiFi yang baru di halaman WiFi.
- Hotspot yang dipancarkan HP ikut dipindai, untuk STB yang menumpang ke hotspot HP.
- Jaringan data seluler tidak pernah dipindai.
- STB yang ketemu dibuka di dalam aplikasi. Alamat juga bisa diketik sendiri.

Di Android aplikasi diikat ke Wi-Fi selama dipakai, supaya Wi-Fi tanpa internet tetap bisa dijangkau.

## Bangun dan uji

Butuh Flutter 3.47 atau lebih baru.

```sh
cd hp
flutter analyze
flutter test
flutter build apk --release      # hasilnya di build/app/outputs/flutter-apk/
flutter build ios --release      # hanya di Mac dengan Xcode
```

APK rilis masih ditandatangani dengan kunci uji. Sebelum dibagikan, pasang kunci sendiri di
`android/app/build.gradle.kts`, karena pembaruan aplikasi hanya bisa dipasang kalau kuncinya sama.

Ikon aplikasi memakai bentuk yang sama dengan `web/ikon.svg` dan ukuran gambar seperti `web/ikon-512.png`.
