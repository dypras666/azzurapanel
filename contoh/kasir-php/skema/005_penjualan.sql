-- Promo, voucher, shift kasir, penjualan, retur, piutang, dan poin.

CREATE TABLE promo (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  nama VARCHAR(80) NOT NULL,
  jenis ENUM('persen','potongan','harga_khusus','beli_gratis') NOT NULL,
  nilai BIGINT UNSIGNED NOT NULL DEFAULT 0,
  beli INT UNSIGNED NOT NULL DEFAULT 0,
  gratis INT UNSIGNED NOT NULL DEFAULT 0,
  min_belanja BIGINT UNSIGNED NOT NULL DEFAULT 0,
  maks_potongan BIGINT UNSIGNED NULL,
  mulai DATE NOT NULL,
  selesai DATE NOT NULL,
  jam_mulai TIME NOT NULL DEFAULT '00:00:00',
  jam_selesai TIME NOT NULL DEFAULT '23:59:59',
  hari TINYINT UNSIGNED NOT NULL DEFAULT 127,
  prioritas INT NOT NULL DEFAULT 0,
  bisa_gabung TINYINT NOT NULL DEFAULT 0,
  perlu_voucher TINYINT NOT NULL DEFAULT 0,
  kuota INT UNSIGNED NULL,
  terpakai INT UNSIGNED NOT NULL DEFAULT 0,
  aktif TINYINT NOT NULL DEFAULT 1,
  KEY promo_berlaku (aktif, mulai, selesai)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- Empat tabel berikut membatasi promo. Yang tidak punya baris di sini berlaku untuk semua.
CREATE TABLE promo_cabang (
  promo_id INT UNSIGNED NOT NULL,
  cabang_id INT UNSIGNED NOT NULL,
  PRIMARY KEY (promo_id, cabang_id),
  CONSTRAINT promo_cabang_promo FOREIGN KEY (promo_id) REFERENCES promo (id) ON DELETE CASCADE,
  CONSTRAINT promo_cabang_cabang FOREIGN KEY (cabang_id) REFERENCES cabang (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE promo_tingkat (
  promo_id INT UNSIGNED NOT NULL,
  tingkat_id INT UNSIGNED NOT NULL,
  PRIMARY KEY (promo_id, tingkat_id),
  CONSTRAINT promo_tingkat_promo FOREIGN KEY (promo_id) REFERENCES promo (id) ON DELETE CASCADE,
  CONSTRAINT promo_tingkat_tingkat FOREIGN KEY (tingkat_id) REFERENCES tingkat_member (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE promo_varian (
  promo_id INT UNSIGNED NOT NULL,
  varian_id INT UNSIGNED NOT NULL,
  PRIMARY KEY (promo_id, varian_id),
  CONSTRAINT promo_varian_promo FOREIGN KEY (promo_id) REFERENCES promo (id) ON DELETE CASCADE,
  CONSTRAINT promo_varian_varian FOREIGN KEY (varian_id) REFERENCES varian (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE promo_kategori (
  promo_id INT UNSIGNED NOT NULL,
  kategori_id INT UNSIGNED NOT NULL,
  PRIMARY KEY (promo_id, kategori_id),
  CONSTRAINT promo_kategori_promo FOREIGN KEY (promo_id) REFERENCES promo (id) ON DELETE CASCADE,
  CONSTRAINT promo_kategori_kategori FOREIGN KEY (kategori_id) REFERENCES kategori (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE voucher (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  promo_id INT UNSIGNED NOT NULL,
  pelanggan_id INT UNSIGNED NULL,
  kode VARCHAR(30) NOT NULL,
  kuota INT UNSIGNED NOT NULL DEFAULT 1,
  terpakai INT UNSIGNED NOT NULL DEFAULT 0,
  kedaluwarsa DATE NOT NULL,
  UNIQUE KEY voucher_kode (kode),
  CONSTRAINT voucher_kuota CHECK (terpakai <= kuota),
  CONSTRAINT voucher_promo FOREIGN KEY (promo_id) REFERENCES promo (id) ON DELETE CASCADE,
  CONSTRAINT voucher_pelanggan FOREIGN KEY (pelanggan_id) REFERENCES pelanggan (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE mesin (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  gudang_id INT UNSIGNED NOT NULL,
  kode VARCHAR(12) NOT NULL,
  nama VARCHAR(60) NOT NULL,
  aktif TINYINT NOT NULL DEFAULT 1,
  UNIQUE KEY mesin_kode (kode),
  CONSTRAINT mesin_gudang FOREIGN KEY (gudang_id) REFERENCES gudang (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- mesin_buka dan pengguna_buka hanya terisi selama shift terbuka. Karena unik, satu mesin dan satu kasir
-- tidak mungkin punya dua shift terbuka sekaligus.
CREATE TABLE shift (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  mesin_id INT UNSIGNED NOT NULL,
  pengguna_id INT UNSIGNED NOT NULL,
  mesin_buka INT UNSIGNED NULL,
  pengguna_buka INT UNSIGNED NULL,
  modal BIGINT UNSIGNED NOT NULL,
  dibuka DATETIME NOT NULL,
  ditutup DATETIME NULL,
  uang_sistem BIGINT NULL,
  uang_hitung BIGINT UNSIGNED NULL,
  catatan VARCHAR(200) NOT NULL DEFAULT '',
  UNIQUE KEY shift_mesin_buka (mesin_buka),
  UNIQUE KEY shift_pengguna_buka (pengguna_buka),
  KEY shift_dibuka (dibuka),
  CONSTRAINT shift_mesin FOREIGN KEY (mesin_id) REFERENCES mesin (id),
  CONSTRAINT shift_pengguna FOREIGN KEY (pengguna_id) REFERENCES pengguna (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE kas_mutasi (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  shift_id BIGINT UNSIGNED NOT NULL,
  akun_id INT UNSIGNED NOT NULL,
  pengguna_id INT UNSIGNED NOT NULL,
  jenis ENUM('masuk','keluar') NOT NULL,
  jumlah BIGINT UNSIGNED NOT NULL,
  ket VARCHAR(160) NOT NULL,
  waktu DATETIME NOT NULL,
  CONSTRAINT kas_mutasi_shift FOREIGN KEY (shift_id) REFERENCES shift (id),
  CONSTRAINT kas_mutasi_akun FOREIGN KEY (akun_id) REFERENCES akun (id),
  CONSTRAINT kas_mutasi_pengguna FOREIGN KEY (pengguna_id) REFERENCES pengguna (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- kunci dibuat browser untuk tiap keranjang. Kalau tombol bayar terkirim dua kali, yang kedua mendapat struk yang sama.
CREATE TABLE penjualan (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  nomor VARCHAR(40) NOT NULL,
  kunci CHAR(36) NOT NULL,
  cabang_id INT UNSIGNED NOT NULL,
  gudang_id INT UNSIGNED NOT NULL,
  shift_id BIGINT UNSIGNED NOT NULL,
  pengguna_id INT UNSIGNED NOT NULL,
  pelanggan_id INT UNSIGNED NULL,
  status ENUM('selesai','batal') NOT NULL DEFAULT 'selesai',
  subtotal BIGINT UNSIGNED NOT NULL,
  potongan BIGINT UNSIGNED NOT NULL,
  pajak BIGINT UNSIGNED NOT NULL,
  pembulatan INT NOT NULL DEFAULT 0,
  total BIGINT UNSIGNED NOT NULL,
  hpp BIGINT UNSIGNED NOT NULL,
  dibayar BIGINT UNSIGNED NOT NULL,
  kembali BIGINT UNSIGNED NOT NULL,
  poin INT UNSIGNED NOT NULL DEFAULT 0,
  tanggal DATE NOT NULL,
  waktu DATETIME NOT NULL,
  UNIQUE KEY penjualan_nomor (nomor),
  UNIQUE KEY penjualan_kunci (kunci),
  KEY penjualan_tanggal (tanggal, cabang_id, status, total, pembulatan, pajak, hpp), -- laporan harian cukup membaca indeks ini
  KEY penjualan_cabang_waktu (cabang_id, id),
  KEY penjualan_shift (shift_id, status, total),
  CONSTRAINT penjualan_cabang FOREIGN KEY (cabang_id) REFERENCES cabang (id),
  CONSTRAINT penjualan_gudang FOREIGN KEY (gudang_id) REFERENCES gudang (id),
  CONSTRAINT penjualan_shift FOREIGN KEY (shift_id) REFERENCES shift (id),
  CONSTRAINT penjualan_pengguna FOREIGN KEY (pengguna_id) REFERENCES pengguna (id),
  CONSTRAINT penjualan_pelanggan FOREIGN KEY (pelanggan_id) REFERENCES pelanggan (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE penjualan_rinci (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  penjualan_id BIGINT UNSIGNED NOT NULL,
  varian_id INT UNSIGNED NOT NULL,
  varian_satuan_id INT UNSIGNED NOT NULL,
  nama VARCHAR(220) NOT NULL,
  satuan VARCHAR(10) NOT NULL,
  isi INT UNSIGNED NOT NULL,
  jumlah INT UNSIGNED NOT NULL,
  harga BIGINT UNSIGNED NOT NULL,
  potongan BIGINT UNSIGNED NOT NULL,
  pajak BIGINT UNSIGNED NOT NULL,
  total BIGINT UNSIGNED NOT NULL,
  hpp BIGINT UNSIGNED NOT NULL,
  diretur INT UNSIGNED NOT NULL DEFAULT 0,
  KEY penjualan_rinci_laporan (penjualan_id, varian_id, jumlah, isi, total, pajak, hpp),
  CONSTRAINT penjualan_rinci_jumlah CHECK (jumlah > 0 AND diretur <= jumlah),
  CONSTRAINT penjualan_rinci_penjualan FOREIGN KEY (penjualan_id) REFERENCES penjualan (id) ON DELETE CASCADE,
  CONSTRAINT penjualan_rinci_varian FOREIGN KEY (varian_id) REFERENCES varian (id),
  CONSTRAINT penjualan_rinci_varian_satuan FOREIGN KEY (varian_satuan_id) REFERENCES varian_satuan (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- Batch yang terpakai di tiap baris penjualan. Untuk paket, isinya batch dari barang di dalam paket.
CREATE TABLE penjualan_batch (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  penjualan_rinci_id BIGINT UNSIGNED NOT NULL,
  batch_id BIGINT UNSIGNED NOT NULL,
  jumlah BIGINT UNSIGNED NOT NULL,
  nilai BIGINT UNSIGNED NOT NULL,
  kembali BIGINT UNSIGNED NOT NULL DEFAULT 0,
  nilai_kembali BIGINT UNSIGNED NOT NULL DEFAULT 0,
  CONSTRAINT penjualan_batch_kembali CHECK (kembali <= jumlah AND nilai_kembali <= nilai),
  CONSTRAINT penjualan_batch_rinci FOREIGN KEY (penjualan_rinci_id) REFERENCES penjualan_rinci (id) ON DELETE CASCADE,
  CONSTRAINT penjualan_batch_batch FOREIGN KEY (batch_id) REFERENCES stok_batch (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE penjualan_promo (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  penjualan_id BIGINT UNSIGNED NOT NULL,
  promo_id INT UNSIGNED NULL,
  voucher_id INT UNSIGNED NULL,
  ket VARCHAR(80) NOT NULL,
  potongan BIGINT UNSIGNED NOT NULL,
  CONSTRAINT penjualan_promo_penjualan FOREIGN KEY (penjualan_id) REFERENCES penjualan (id) ON DELETE CASCADE,
  CONSTRAINT penjualan_promo_promo FOREIGN KEY (promo_id) REFERENCES promo (id) ON DELETE SET NULL,
  CONSTRAINT penjualan_promo_voucher FOREIGN KEY (voucher_id) REFERENCES voucher (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE pembayaran (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  penjualan_id BIGINT UNSIGNED NOT NULL,
  metode_id INT UNSIGNED NOT NULL,
  jumlah BIGINT UNSIGNED NOT NULL,
  rujukan VARCHAR(60) NOT NULL DEFAULT '',
  CONSTRAINT pembayaran_penjualan FOREIGN KEY (penjualan_id) REFERENCES penjualan (id) ON DELETE CASCADE,
  CONSTRAINT pembayaran_metode FOREIGN KEY (metode_id) REFERENCES metode_bayar (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- Keranjang yang ditahan belum menyentuh stok maupun uang, jadi cukup disimpan sebagai isiannya.
CREATE TABLE penjualan_tahan (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  cabang_id INT UNSIGNED NOT NULL,
  pengguna_id INT UNSIGNED NOT NULL,
  pelanggan_id INT UNSIGNED NULL,
  nama VARCHAR(60) NOT NULL,
  isi JSON NOT NULL,
  total BIGINT UNSIGNED NOT NULL,
  waktu DATETIME NOT NULL,
  CONSTRAINT tahan_cabang FOREIGN KEY (cabang_id) REFERENCES cabang (id),
  CONSTRAINT tahan_pengguna FOREIGN KEY (pengguna_id) REFERENCES pengguna (id),
  CONSTRAINT tahan_pelanggan FOREIGN KEY (pelanggan_id) REFERENCES pelanggan (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE piutang (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  penjualan_id BIGINT UNSIGNED NOT NULL,
  pelanggan_id INT UNSIGNED NOT NULL,
  jumlah BIGINT UNSIGNED NOT NULL,
  sisa BIGINT UNSIGNED NOT NULL,
  jatuh_tempo DATE NOT NULL,
  UNIQUE KEY piutang_penjualan_unik (penjualan_id),
  KEY piutang_tempo (sisa, jatuh_tempo),
  CONSTRAINT piutang_sisa CHECK (sisa <= jumlah),
  CONSTRAINT piutang_penjualan FOREIGN KEY (penjualan_id) REFERENCES penjualan (id),
  CONSTRAINT piutang_pelanggan FOREIGN KEY (pelanggan_id) REFERENCES pelanggan (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE piutang_bayar (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  piutang_id BIGINT UNSIGNED NOT NULL,
  shift_id BIGINT UNSIGNED NULL,
  metode_id INT UNSIGNED NOT NULL,
  pengguna_id INT UNSIGNED NOT NULL,
  jumlah BIGINT UNSIGNED NOT NULL,
  waktu DATETIME NOT NULL,
  CONSTRAINT piutang_bayar_piutang FOREIGN KEY (piutang_id) REFERENCES piutang (id),
  CONSTRAINT piutang_bayar_shift FOREIGN KEY (shift_id) REFERENCES shift (id),
  CONSTRAINT piutang_bayar_metode FOREIGN KEY (metode_id) REFERENCES metode_bayar (id),
  CONSTRAINT piutang_bayar_pengguna FOREIGN KEY (pengguna_id) REFERENCES pengguna (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE retur_jual (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  nomor VARCHAR(40) NOT NULL,
  penjualan_id BIGINT UNSIGNED NOT NULL,
  shift_id BIGINT UNSIGNED NOT NULL,
  pengguna_id INT UNSIGNED NOT NULL,
  jenis ENUM('retur','batal') NOT NULL DEFAULT 'retur',
  alasan VARCHAR(160) NOT NULL,
  total BIGINT UNSIGNED NOT NULL,
  pajak BIGINT UNSIGNED NOT NULL,
  pembulatan INT NOT NULL DEFAULT 0,
  hpp BIGINT UNSIGNED NOT NULL,
  tunai BIGINT UNSIGNED NOT NULL,
  potong_piutang BIGINT UNSIGNED NOT NULL,
  nilai_poin BIGINT UNSIGNED NOT NULL,
  poin INT NOT NULL DEFAULT 0,
  tanggal DATE NOT NULL,
  waktu DATETIME NOT NULL,
  UNIQUE KEY retur_jual_nomor (nomor),
  KEY retur_jual_tanggal (tanggal),
  CONSTRAINT retur_jual_penjualan FOREIGN KEY (penjualan_id) REFERENCES penjualan (id),
  CONSTRAINT retur_jual_shift FOREIGN KEY (shift_id) REFERENCES shift (id),
  CONSTRAINT retur_jual_pengguna FOREIGN KEY (pengguna_id) REFERENCES pengguna (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE retur_jual_rinci (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  retur_jual_id BIGINT UNSIGNED NOT NULL,
  penjualan_rinci_id BIGINT UNSIGNED NOT NULL,
  jumlah INT UNSIGNED NOT NULL,
  total BIGINT UNSIGNED NOT NULL,
  pajak BIGINT UNSIGNED NOT NULL,
  hpp BIGINT UNSIGNED NOT NULL,
  layak TINYINT NOT NULL DEFAULT 1,
  CONSTRAINT retur_jual_rinci_retur FOREIGN KEY (retur_jual_id) REFERENCES retur_jual (id) ON DELETE CASCADE,
  CONSTRAINT retur_jual_rinci_rinci FOREIGN KEY (penjualan_rinci_id) REFERENCES penjualan_rinci (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE poin_mutasi (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  pelanggan_id INT UNSIGNED NOT NULL,
  penjualan_id BIGINT UNSIGNED NULL,
  jenis ENUM('dapat','tukar','retur','ubah') NOT NULL,
  jumlah INT NOT NULL,
  saldo INT NOT NULL,
  waktu DATETIME NOT NULL,
  CONSTRAINT poin_mutasi_pelanggan FOREIGN KEY (pelanggan_id) REFERENCES pelanggan (id) ON DELETE CASCADE,
  CONSTRAINT poin_mutasi_penjualan FOREIGN KEY (penjualan_id) REFERENCES penjualan (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;
