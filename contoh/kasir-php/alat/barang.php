<?php
declare(strict_types=1);

// Bahan data contoh. Semua merek, pemasok, dan nama orang di sini karangan.

return [
    'merek' => ['Rasanda', 'Lumbara', 'Kiranti Jaya', 'Tirtala', 'Segarana', 'Wanodya', 'Pelita Rasa', 'Griyana', 'Sutera Biru', 'Cakrawati', 'Arutala', 'Merapita', 'Danurasa', 'Nirmaya', 'Sekarlangit', 'Batangguh', 'Harsaya', 'Mustikaku', 'Randika', 'Pawitra'],
    // Tiap barang: nama, jumlah merek, harga terendah, harga tertinggi, umur simpan (hari, 0 = tidak kedaluwarsa), isi pak, isi dus, pilihan varian.
    'kategori' => [
        'Makanan' => [
            'Mi instan' => [['Mi goreng', 5, 2800, 3900, 240, 5, 40, ['Original', 'Pedas', 'Rendang', 'Ayam geprek']], ['Mi kuah', 5, 2700, 3700, 240, 5, 40, ['Ayam bawang', 'Soto', 'Kari ayam', 'Baso sapi']], ['Mi cup', 3, 5200, 7500, 240, 0, 24, ['Ayam', 'Seblak', 'Tom yam']]],
            'Camilan' => [['Keripik singkong', 4, 6500, 14500, 150, 0, 20, ['Balado 70 g', 'Asin 70 g', 'Jagung bakar 70 g', 'Balado 180 g']], ['Keripik kentang', 4, 8500, 19500, 180, 0, 20, ['Original 68 g', 'Rumput laut 68 g', 'Sapi panggang 68 g']], ['Kacang kulit', 3, 9000, 23000, 210, 0, 24, ['100 g', '250 g']], ['Wafer', 4, 2500, 12500, 270, 10, 60, ['Cokelat', 'Vanila', 'Stroberi']], ['Permen', 3, 6500, 9500, 540, 0, 40, ['Mint', 'Asam jawa', 'Kopi']]],
            'Biskuit dan roti' => [['Biskuit kelapa', 3, 8500, 12500, 300, 0, 24, ['150 g', '300 g']], ['Biskuit marie', 3, 7500, 11500, 300, 0, 24, ['120 g', '240 g']], ['Roti tawar', 2, 14500, 19500, 7, 0, 0, ['Putih', 'Gandum', 'Pandan']], ['Kue lapis', 2, 2000, 2800, 120, 12, 144, ['Pandan', 'Cokelat']]],
            'Bumbu dapur' => [['Kecap manis', 4, 9500, 24500, 540, 0, 12, ['135 ml', '275 ml', '520 ml']], ['Saus sambal', 4, 8500, 19500, 420, 0, 24, ['135 ml', '335 ml']], ['Bumbu racik', 4, 2200, 3500, 360, 12, 120, ['Nasi goreng', 'Rendang', 'Soto', 'Opor', 'Tumis']], ['Kaldu bubuk', 3, 4500, 12500, 480, 0, 48, ['Ayam 100 g', 'Sapi 100 g', 'Jamur 100 g']]],
            'Makanan kaleng' => [['Sarden', 3, 11500, 26500, 900, 0, 24, ['Tomat 155 g', 'Cabai 155 g', 'Tomat 425 g']], ['Kornet sapi', 3, 24500, 48500, 900, 0, 24, ['200 g', '340 g']]],
        ],
        'Minuman' => [
            'Air mineral' => [['Air mineral', 4, 2500, 6500, 540, 0, 24, ['330 ml', '600 ml', '1500 ml']], ['Air mineral galon', 2, 19500, 22500, 360, 0, 0, ['19 L']]],
            'Teh' => [['Teh botol', 4, 3800, 6500, 330, 0, 24, ['Melati 350 ml', 'Melati 500 ml', 'Lemon 350 ml', 'Tawar 350 ml']], ['Teh celup', 3, 7500, 14500, 720, 0, 48, ['Melati isi 25', 'Hijau isi 25']]],
            'Kopi' => [['Kopi sachet', 5, 1700, 2500, 540, 10, 120, ['Hitam gula', 'Susu', 'Mocca', 'Cappuccino']], ['Kopi botol', 3, 6500, 9500, 270, 0, 24, ['Latte 240 ml', 'Aren 240 ml']], ['Kopi bubuk', 3, 13500, 38500, 540, 0, 24, ['Robusta 165 g', 'Arabika 200 g']]],
            'Susu' => [['Susu UHT', 4, 5800, 19500, 210, 0, 40, ['Cokelat 200 ml', 'Stroberi 200 ml', 'Putih 200 ml', 'Putih 1 L']], ['Susu kental manis', 3, 11500, 16500, 360, 0, 48, ['Putih 370 g', 'Cokelat 370 g']], ['Susu bubuk', 3, 39500, 98500, 540, 0, 24, ['400 g', '800 g']]],
            'Minuman ringan' => [['Soda', 3, 5500, 15500, 300, 0, 24, ['Kola 390 ml', 'Jeruk 390 ml', 'Kola 1 L']], ['Minuman isotonik', 3, 5500, 8500, 300, 0, 24, ['350 ml', '500 ml']], ['Sirup', 3, 18500, 27500, 720, 0, 12, ['Cocopandan', 'Melon', 'Jeruk']]],
        ],
        'Bahan pokok' => [
            'Beras' => [['Beras premium', 4, 74500, 159500, 270, 0, 0, ['5 kg', '10 kg']], ['Beras medium', 2, 62500, 124500, 270, 0, 0, ['5 kg', '10 kg']]],
            'Minyak goreng' => [['Minyak goreng', 5, 18500, 41500, 480, 0, 12, ['1 L', '2 L']], ['Margarin', 3, 6500, 11500, 300, 0, 60, ['200 g']]],
            'Gula dan garam' => [['Gula pasir', 3, 17500, 19500, 720, 0, 20, ['1 kg']], ['Garam halus', 3, 2500, 5500, 900, 0, 40, ['250 g', '500 g']], ['Gula aren', 2, 13500, 24500, 300, 0, 24, ['Bubuk 250 g', 'Cetak 500 g']]],
            'Tepung' => [['Tepung terigu', 3, 12500, 15500, 300, 0, 12, ['1 kg']], ['Tepung bumbu', 3, 2500, 11500, 300, 0, 40, ['Serbaguna 80 g', 'Pedas 80 g', 'Serbaguna 210 g']], ['Tepung beras', 2, 8500, 11500, 300, 0, 20, ['500 g']]],
        ],
        'Perawatan diri' => [
            'Sabun' => [['Sabun batang', 4, 3500, 6500, 900, 0, 72, ['Melati', 'Lidah buaya', 'Susu']], ['Sabun cair', 4, 18500, 34500, 900, 0, 24, ['Melati 450 ml', 'Lemon 450 ml', 'Susu 450 ml']], ['Sabun cuci tangan', 3, 12500, 19500, 900, 0, 24, ['Apel 200 ml', 'Jeruk 200 ml']]],
            'Sampo' => [['Sampo', 4, 14500, 39500, 900, 0, 24, ['Antiketombe 160 ml', 'Halus 160 ml', 'Antiketombe 320 ml', 'Halus 320 ml']], ['Sampo sachet', 4, 900, 1500, 900, 12, 240, ['Antiketombe', 'Halus']]],
            'Perawatan gigi' => [['Pasta gigi', 4, 8500, 21500, 900, 0, 72, ['Mint 120 g', 'Herbal 120 g', 'Mint 190 g']], ['Sikat gigi', 3, 5500, 14500, 0, 0, 72, ['Lembut', 'Sedang']]],
            'Popok dan bayi' => [['Popok bayi', 3, 44500, 98500, 0, 0, 6, ['S isi 38', 'M isi 34', 'L isi 30', 'XL isi 26']], ['Bedak bayi', 3, 8500, 16500, 900, 0, 48, ['100 g', '200 g']]],
        ],
        'Rumah tangga' => [
            'Detergen' => [['Detergen bubuk', 4, 11500, 29500, 900, 0, 12, ['Bunga 770 g', 'Lemon 770 g', 'Bunga 1,8 kg']], ['Detergen cair', 3, 15500, 24500, 900, 0, 12, ['Bunga 700 ml', 'Lemon 700 ml']], ['Pelembut pakaian', 3, 9500, 27500, 900, 0, 12, ['Biru 800 ml', 'Merah muda 800 ml']]],
            'Pembersih' => [['Pembersih lantai', 4, 10500, 17500, 900, 0, 12, ['Pinus 780 ml', 'Sereh 780 ml', 'Apel 780 ml']], ['Sabun cuci piring', 4, 4500, 15500, 900, 0, 24, ['Jeruk nipis 210 ml', 'Jeruk nipis 755 ml']], ['Pewangi ruangan', 3, 14500, 32500, 900, 0, 24, ['Lavender', 'Kopi', 'Jeruk']]],
            'Tisu' => [['Tisu wajah', 4, 9500, 21500, 0, 0, 48, ['200 lembar', '360 lembar']], ['Tisu gulung', 3, 5500, 29500, 0, 0, 24, ['Satuan', 'Isi 8']]],
            'Peralatan dapur' => [['Spons cuci', 3, 3500, 9500, 0, 0, 48, ['Isi 1', 'Isi 3']], ['Plastik klip', 2, 6500, 14500, 0, 0, 40, ['Kecil', 'Sedang', 'Besar']], ['Korek api gas', 2, 3500, 6500, 0, 0, 50, ['Biasa']]],
        ],
        'Alat tulis' => [
            'Buku' => [['Buku tulis', 4, 3500, 7500, 0, 10, 200, ['38 lembar', '58 lembar']], ['Buku gambar', 2, 4500, 9500, 0, 0, 120, ['A4', 'A3']]],
            'Pena dan pensil' => [['Pulpen', 4, 2500, 6500, 0, 12, 144, ['Hitam', 'Biru', 'Merah']], ['Pensil', 3, 2000, 4500, 0, 12, 144, ['HB', '2B']], ['Spidol', 2, 7500, 11500, 0, 12, 144, ['Hitam', 'Biru', 'Merah']]],
        ],
        'Elektronik' => [
            'Baterai dan lampu' => [['Baterai', 3, 9500, 24500, 1500, 0, 48, ['AA isi 2', 'AAA isi 2', 'D isi 2']], ['Lampu LED', 4, 14500, 44500, 0, 0, 50, ['5 W', '9 W', '12 W', '15 W']]],
            'Aksesori ponsel' => [['Kabel data', 3, 14500, 39500, 0, 0, 100, ['USB-C 1 m', 'USB-C 2 m', 'Micro 1 m']], ['Kepala pengisi daya', 3, 29500, 79500, 0, 0, 50, ['10 W', '20 W']]],
        ],
    ],
    // Pakaian punya varian dari dua atribut, warna dan ukuran.
    'pakaian' => [['Kaos polos', 6, 39500, 69500], ['Kaos kerah', 5, 69500, 119500], ['Celana pendek', 4, 49500, 89500], ['Jaket tipis', 3, 129500, 199500], ['Kemeja', 4, 99500, 169500], ['Daster', 4, 45000, 79500]],
    'warna' => ['Hitam', 'Putih', 'Biru dongker', 'Abu-abu', 'Merah marun', 'Hijau botol'],
    'ukuran' => ['S', 'M', 'L', 'XL', 'XXL'],
    'curah' => [['Gula pasir curah', 17000], ['Beras curah', 13500], ['Kacang tanah curah', 28000], ['Kacang hijau curah', 24000], ['Tepung tapioka curah', 11500], ['Bawang merah curah', 36000], ['Bawang putih curah', 39000], ['Cabai kering curah', 78000]],
    'jasa' => [['Bungkus kado', 7500], ['Antar ke rumah', 10000], ['Isi ulang galon', 6000], ['Fotokopi', 500]],
    'pemasok' => ['Sumber Makmur Abadi', 'Mitra Niaga Sentosa', 'Karya Pangan Lestari', 'Tirta Segar Utama', 'Bersih Cemerlang', 'Sandang Rejeki', 'Cahaya Elektrindo', 'Pustaka Tulis Jaya', 'Lumbung Pokok Nusantara', 'Aneka Rasa Distribusi', 'Bintara Dagang', 'Harmoni Rumah Tangga'],
    'nama_depan' => ['Agus', 'Sari', 'Budi', 'Dewi', 'Rudi', 'Lestari', 'Hendra', 'Wulan', 'Joko', 'Ratna', 'Tono', 'Maya', 'Yusuf', 'Fitri', 'Bayu', 'Indah', 'Eko', 'Nita', 'Dimas', 'Rina', 'Galih', 'Tari', 'Arif', 'Winda', 'Slamet', 'Ayu', 'Rizal', 'Mega', 'Wahyu', 'Citra'],
    'nama_belakang' => ['Santoso', 'Wijaya', 'Pratama', 'Handayani', 'Saputra', 'Kusuma', 'Hidayat', 'Permata', 'Nugroho', 'Anggraini', 'Setiawan', 'Maharani', 'Firmansyah', 'Puspita', 'Gunawan', 'Utami'],
];
