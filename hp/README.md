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

APK yang dibagikan harus ditandatangani dengan kunci rilis, karena pembaruan aplikasi hanya bisa dipasang kalau
kuncinya sama. Kuncinya tidak ada di repo: isi `storeFile`, `storePassword`, `keyAlias`, dan `keyPassword` di
`android/key.properties`, atau tunjuk berkasnya dengan variabel `AZZURA_KUNCI_HP`. Tanpa itu APK memakai kunci uji.

Ikon aplikasi memakai bentuk yang sama dengan `web/ikon.svg` dan ukuran gambar seperti `web/ikon-512.png`.
