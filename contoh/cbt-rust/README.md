# cbt-rust

Contoh aplikasi berjenis **program jadi (biner)**: ujian berbasis komputer yang ditulis dengan Rust. Halaman siswanya mengikuti `contoh/cbt-offline` (soal diunduh sekali lewat antrean, dikerjakan tanpa jaringan), ditambah ruang staf.

Program jadi tidak dibangun di STB. Bangun di PC, lalu unggah arsipnya ke panel.

## Isinya

- **Halaman siswa** (`/`): masuk dengan nama, nomor, dan kelas, lalu mengerjakan tanpa jaringan.
- **Ruang staf** (`/admin`) dengan empat peran:

| Peran | Boleh |
|---|---|
| Admin | semuanya: akun staf, setelan, bank soal semua guru, hapus hasil |
| Guru | bank soal miliknya, menerbitkan ujian, mengoreksi esai, melihat nilai, mengunduh hasil |
| Wali kelas | melihat siswa dan nilai kelasnya saja |
| Pengawas | memantau peserta, mengunci dan membuka kunci, tanpa melihat nilai |

- **Bank soal**: soal dikelompokkan per mata pelajaran, bisa diketik satu per satu atau diimpor dari JSON. Ujian diterbitkan dari soal yang dicentang.
- **Enam jenis soal**: pilihan ganda, pilihan ganda kompleks, benar atau salah, menjodohkan, isian singkat, dan esai. Lima yang pertama dinilai otomatis (benar semua atau tidak dihitung). Esai diberi skor 0 sampai 100 oleh guru di menu Koreksi esai, dan nilai siswa ditahan sampai semua esainya dikoreksi.
- **Siapa yang online**: menu Pantau menghitung peserta yang online dan yang terputus (perangkat siswa mengirim kabar tiap 30 detik), dengan titik penanda di depan tiap nama. Klik nama untuk melihat log kegiatannya: masuk, unduh, mulai, pelanggaran, dikunci, dibuka, tersambung lagi, kirim.
- **Hapus log**: admin bisa membuang riwayat kegiatan supaya `data.jsonl` tetap kecil. Nilai, jawaban, skor esai, dan keadaan kunci tidak ikut terhapus.
- **Peran buatan sendiri**: selain empat peran bawaan, admin bisa menambah peran di menu Peran dan izin dan mencentang izinnya: melihat nilai dan laporan, mengunci dan membuka kunci, bank soal dan terbit ujian, hanya kelasnya sendiri, dan mengelola semuanya.
- **Laporan**: rekap per kelas, sebaran nilai, analisis tiap butir soal, dan daftar nilai. Semuanya bisa diunduh sebagai CSV atau dicetak. Admin bisa mengunduh cadangan seluruh hasil (JSON) dan memulihkannya lagi.
- **Impor soal dari dokumen**: bank soal menerima dokumen Word (.docx), teks (.txt), atau JSON. Template Word-nya diunduh dari tombol Unduh template. Dokumen dibaca di browser, jadi server tidak butuh pustaka tambahan. Gambar di dalam dokumen tidak ikut terimpor.
- **Gambar soal** dimampatkan di browser sebelum dikirim: sisi terpanjang paling besar 1000 piksel, disimpan sebagai WebP, paling besar sekitar 150 KB.
- **Pelanggaran dan kunci**: setiap kali siswa meninggalkan halaman ujian (pindah tab, membuka aplikasi lain), itu dicatat. Setelah mencapai batas (bawaan 3), ujiannya terkunci sampai pengawas membukanya. Waktu ujian tetap berjalan.
- Semua isian di ruang staf menyimpan sendiri. Yang belum lengkap menjadi draf di perangkat itu.

## Membangun

```sh
sh bangun.sh
```

Hasilnya `cbt-rust.tar.gz`, berisi program `cbt-rust` (statis, Linux arm64) dan folder `publik/`. Nama di kepala halaman bisa diganti dengan `NAMA="Ujian Kelas 9" sh bangun.sh`.

## Memasang di panel

1. Buka Aplikasi, lalu Buat aplikasi.
2. Pilih "Unggah kode", pilih `cbt-rust.tar.gz`, dan pada Jenis aplikasi pilih "Program jadi untuk Linux arm64".
3. Buat. Panel membuka arsip, memeriksa programnya, lalu menjalankannya di port yang dipilihkan.

Akun pertama bernama `admin`. Sandinya ada di log aplikasi, atau atur sendiri lewat variabel `SANDI_GURU`. Akun lain dibuat dari ruang staf.

Memperbarui: unggah arsip baru ke aplikasi yang sama. Data tidak ikut terhapus.

## Bentuk berkas impor

```json
{ "mapel": "IPS Kelas 9", "soal": [
  { "tanya": "...", "pilihan": ["...", "..."], "kunci": 0 },
  { "jenis": "pgk", "tanya": "...", "pilihan": ["...", "...", "..."], "kunci": [0, 2] },
  { "jenis": "bs", "tanya": "...", "kunci": 0 },
  { "jenis": "jodoh", "tanya": "...", "kiri": ["...", "..."], "kanan": ["...", "...", "..."], "kunci": [0, 1] },
  { "jenis": "isian", "tanya": "...", "kunci": ["jawaban", "ejaan lain"] },
  { "jenis": "esai", "tanya": "..." }
] }
```

Kunci dihitung dari 0. Pada `bs`, 0 berarti benar dan 1 berarti salah. Pada `jodoh`, kunci adalah nomor pasangan di `kanan` untuk tiap butir `kiri`; urutan `kanan` diacak saat ujian terbit. Tiap soal boleh punya `gambar` berupa `data:image/...`. Kunci tidak pernah dikirim ke siswa.

## Data

Semuanya berkas di folder aplikasi: `data.jsonl` (peserta dan jawabannya), `soal.json` (ujian yang sedang dipakai), `bank.json`, `staf.json` (sandi disimpan sebagai turunan PBKDF2, bukan sandinya), `peran.json` (peran buatan admin), dan `setelan.json`.

## Menguji

`uji.mjs` menguji server yang sedang jalan dari luar: peran, bank soal, antrean N siswa, pelanggaran, dan kunci. Uji ini menghapus semua peserta di server itu, jadi jangan diarahkan ke ujian sungguhan.

```sh
SANDI_GURU=... N=50 node uji.mjs http://127.0.0.1:3000
```

## Batasnya

- Pelanggaran dideteksi dari browser. Itu menahan siswa yang iseng, bukan yang berniat membongkar perangkatnya.
- Kunci dibuka lewat jaringan. Perangkat yang terkunci saat WiFi mati baru terbuka setelah tersambung lagi.
- Pustaka luar hanya `serde_json` dan `miniz_oxide`. SHA-256 dan PBKDF2 ditulis sendiri di `src/sandi.rs` dan diuji dengan vektor baku (`cargo test`).
