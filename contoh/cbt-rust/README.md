# cbt-rust

Contoh aplikasi berjenis **program jadi (biner)**: ujian berbasis komputer yang ditulis dengan Rust. Halaman siswanya mengikuti `contoh/cbt-offline` (soal diunduh sekali lewat antrean, dikerjakan tanpa jaringan), ditambah ruang staf.

Program jadi tidak dibangun di STB. Bangun di PC, lalu unggah arsipnya ke panel.

## Isinya

- **Halaman siswa** (`/`): masuk dengan nama, nomor, dan kelas (atau nomor dan sandi kalau daftar peserta dipakai), lalu mengerjakan tanpa jaringan.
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
- **Daftar peserta resmi**: admin mengimpor daftar siswa dari CSV (ada templatenya). Begitu daftar terisi, siswa masuk dengan nomor dan sandi dari daftar, namanya diambil dari daftar, dan satu nomor hanya bisa dipakai di satu perangkat sampai pengawas melepasnya.
- **Buka tutup ujian**: pengawas dan admin bisa menutup atau membuka ujian per kelas atau semua kelas sekaligus. Kelas yang ditutup tidak bisa masuk, dan yang sedang mengerjakan tertahan sampai dibuka lagi. Admin juga bisa memasang jam buka dan jam tutup.
- **Kumpulkan jawaban**: perangkat siswa mengabarkan jawabannya tiap 30 detik, jadi pengawas bisa mengumpulkan jawaban satu siswa, semua yang waktunya habis, atau semuanya. Kalau HP siswa mati di tengah ujian, jawaban terakhirnya masih ada di server.
- **Arsip**: hasil ujian lama disimpan otomatis ke arsip sebelum dihapus atau diganti ujian baru, dan laporannya tetap bisa dibuka.
- **Setelan lain**: nilai tuntas (KKM), acak urutan pilihan jawaban per siswa, layar penuh, dan jejak staf (siapa mengubah apa).
- **Antrean**: unduh soal dan kirim jawaban dilayani 16 perangkat sekaligus, yang lain menunggu giliran dan melihat nomor antreannya. STB tetap ringan walau ratusan siswa menekan tombol bersamaan.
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

## Mode demo

`MODE_DEMO=1` membuat aplikasi ini aman dibuka untuk umum, seperti [demo di STB asli](https://dypras666.github.io/azzurapanel/aplikasi/). Pasang di aplikasi tersendiri: semua isinya, termasuk akun dan arsip, kembali ke folder `awal/` setiap satu jam (`DEMO_MENIT` mengubah jedanya, 1 sampai 1440 menit). Akun `admin`, `guru`, `wali`, dan `pengawas` memakai sandi `demo1234`, ditampilkan di halaman masuk, dan tidak bisa diubah. Nama siswa diganti menjadi Tamu, gambar baru dan pemulihan cadangan ditolak.

Mode ini menolak menyala di folder yang sudah berisi data ujian. `uji-demo.mjs` mengujinya dari luar.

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

Semuanya berkas di folder aplikasi: `data.jsonl` (peserta dan jawabannya), `soal.json` (ujian yang sedang dipakai), `bank.json`, `staf.json` (sandi disimpan sebagai turunan PBKDF2, bukan sandinya), `peran.json` (peran buatan admin), `peserta.json` (daftar peserta dan sandinya), `setelan.json`, `staf.jsonl` (jejak staf), dan folder `arsip/`.

## Menguji

`uji.mjs` menguji server yang sedang jalan dari luar: peran, bank soal, antrean N siswa, pelanggaran, dan kunci. Uji ini menghapus semua peserta di server itu, jadi jangan diarahkan ke ujian sungguhan.

```sh
SANDI_GURU=... N=50 node uji.mjs http://127.0.0.1:3000
```

`beban.mjs` menguji beban: N siswa masuk bersamaan, mengunduh soal, mengabari, lalu mengirim jawaban.

```sh
SANDI_GURU=... node beban.mjs http://127.0.0.1:3000 100 500 1000
```

### Hasil uji beban

Perangkat: STB Fiberhome HG680P (Amlogic S905X, 4 inti Cortex-A53, RAM 2 GB), Armbian berbasis Debian 13, berjalan dari microSD bersama AzzuraPanel dan layanan lain yang sedang hidup. Aplikasinya dibatasi 128 MB.

| Siswa | Selesai | Gagal | Semua selesai unduh | Semua selesai kirim | Permintaan per detik | Balasan tengah (median) | Balasan 95% | RAM puncak aplikasi |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 100 | 100 | 0 | 3,0 dtk | 2,7 dtk | 155 | 39 md | 84 md | 2,8 MB |
| 150 | 150 | 0 | 4,3 dtk | 4,2 dtk | 155 | 48 md | 141 md | 3,1 MB |
| 200 | 200 | 0 | 5,9 dtk | 6,0 dtk | 149 | 50 md | 207 md | 4,0 MB |
| 300 | 300 | 0 | 10,0 dtk | 9,3 dtk | 139 | 70 md | 372 md | 5,1 MB |
| 500 | 500 | 0 | 14,9 dtk | 14,7 dtk | 165 | 50 md | 110 md | 7,3 MB |
| 750 | 750 | 0 | 21,9 dtk | 21,7 dtk | 183 | 48 md | 108 md | 10,2 MB |
| 1000 | 1000 | 0 | 29,1 dtk | 28,8 dtk | 198 | 42 md | 117 md | 13,3 MB |
| 1500 | 1500 | 0 | 45,3 dtk | 43,5 dtk | 226 | 48 md | 201 md | 19,0 MB |
| 2000 | 2000 | 0 | 58,8 dtk | 57,5 dtk | 258 | 41 md | 142 md | 25,4 MB |

Ujiannya 40 soal bergambar dengan paket 6 KB. Semua siswa masuk dan menekan unduh pada saat yang sama, lalu semuanya mengirim pada saat yang sama. RAM puncak dihitung sejak aplikasi dinyalakan, jadi angkanya tidak pernah turun antar tahap.

Yang perlu diingat saat membaca angka ini: siswanya ditiru oleh satu PC lewat terowongan SSH, paling banyak 160 permintaan sekaligus. Beberapa tahap diulang karena program peniru di PC itu berhenti sendiri; aplikasi di STB tetap jalan sepanjang uji. WiFi tidak ikut diuji. Di kelas sungguhan, titik akses WiFi biasanya kewalahan lebih dulu daripada STB, jadi ratusan HP butuh beberapa titik akses.

## Batasnya

- Hanya satu ujian yang aktif pada satu waktu. Untuk beberapa ujian sekaligus, pasang beberapa aplikasi di port berbeda.
- Semua soal berbobot sama, dan pilihan ganda kompleks serta menjodohkan dinilai benar semua atau tidak dihitung.
- Sandi peserta disimpan apa adanya di `peserta.json` supaya bisa dicetak di kartu peserta. Sandi staf tetap disimpan sebagai turunannya.
- Jawaban sementara yang dikabarkan perangkat siswa hanya ada di ingatan. Kalau aplikasi dimulai ulang di tengah ujian, siswa tetap bisa mengirim dari perangkatnya, tetapi pengawas baru bisa mengumpulkan setelah kabar berikutnya masuk.
- Sesi masuk staf hilang kalau aplikasi dimulai ulang; staf tinggal masuk lagi.

- Pelanggaran dideteksi dari browser. Itu menahan siswa yang iseng, bukan yang berniat membongkar perangkatnya.
- Kunci dibuka lewat jaringan. Perangkat yang terkunci saat WiFi mati baru terbuka setelah tersambung lagi.
- Pustaka luar hanya `serde_json` dan `miniz_oxide`. SHA-256 dan PBKDF2 ditulis sendiri di `src/sandi.rs` dan diuji dengan vektor baku (`cargo test`).
