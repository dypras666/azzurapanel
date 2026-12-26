-- Produk, varian, satuan jual, harga bertingkat, pemasok, dan pelanggan.

-- jalur berisi semua ID leluhur, misalnya /1/7/. Dengan begitu "semua yang di bawah kategori 1" cukup dicari dengan awalan.
CREATE TABLE kategori (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  induk_id INT UNSIGNED NULL,
  nama VARCHAR(60) NOT NULL,
  jalur VARCHAR(120) NOT NULL DEFAULT '/',
  urutan INT NOT NULL DEFAULT 0,
  KEY kategori_jalur (jalur),
  CONSTRAINT kategori_induk FOREIGN KEY (induk_id) REFERENCES kategori (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE merek (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  nama VARCHAR(60) NOT NULL,
  UNIQUE KEY merek_nama (nama)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE satuan (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  kode VARCHAR(10) NOT NULL,
  nama VARCHAR(40) NOT NULL,
  UNIQUE KEY satuan_kode (kode)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE pajak (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  kode VARCHAR(20) NOT NULL,
  nama VARCHAR(60) NOT NULL,
  persen_bp INT UNSIGNED NOT NULL,
  termasuk TINYINT NOT NULL DEFAULT 1,
  UNIQUE KEY pajak_kode (kode)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE produk (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  kategori_id INT UNSIGNED NOT NULL,
  merek_id INT UNSIGNED NULL,
  pajak_id INT UNSIGNED NOT NULL,
  satuan_id INT UNSIGNED NOT NULL,
  kode VARCHAR(30) NOT NULL,
  nama VARCHAR(120) NOT NULL,
  ket VARCHAR(500) NOT NULL DEFAULT '',
  jenis ENUM('barang','jasa','paket') NOT NULL DEFAULT 'barang',
  stok_minimum INT UNSIGNED NOT NULL DEFAULT 0,
  aktif TINYINT NOT NULL DEFAULT 1,
  dibuat DATETIME NOT NULL,
  UNIQUE KEY produk_kode (kode),
  KEY produk_nama (nama),
  CONSTRAINT produk_kategori FOREIGN KEY (kategori_id) REFERENCES kategori (id),
  CONSTRAINT produk_merek FOREIGN KEY (merek_id) REFERENCES merek (id) ON DELETE SET NULL,
  CONSTRAINT produk_pajak FOREIGN KEY (pajak_id) REFERENCES pajak (id),
  CONSTRAINT produk_satuan FOREIGN KEY (satuan_id) REFERENCES satuan (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE atribut (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  nama VARCHAR(40) NOT NULL,
  UNIQUE KEY atribut_nama (nama)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE atribut_nilai (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  atribut_id INT UNSIGNED NOT NULL,
  nilai VARCHAR(40) NOT NULL,
  UNIQUE KEY atribut_nilai_unik (atribut_id, nilai),
  CONSTRAINT atribut_nilai_atribut FOREIGN KEY (atribut_id) REFERENCES atribut (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE varian (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  produk_id INT UNSIGNED NOT NULL,
  sku VARCHAR(40) NOT NULL,
  nama VARCHAR(80) NOT NULL DEFAULT '',
  aktif TINYINT NOT NULL DEFAULT 1,
  UNIQUE KEY varian_sku (sku),
  KEY varian_cari (produk_id, aktif, nama, sku), -- pencarian di kasir cukup membaca indeks ini
  CONSTRAINT varian_produk FOREIGN KEY (produk_id) REFERENCES produk (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE varian_atribut (
  varian_id INT UNSIGNED NOT NULL,
  nilai_id INT UNSIGNED NOT NULL,
  PRIMARY KEY (varian_id, nilai_id),
  CONSTRAINT varian_atribut_varian FOREIGN KEY (varian_id) REFERENCES varian (id) ON DELETE CASCADE,
  CONSTRAINT varian_atribut_nilai FOREIGN KEY (nilai_id) REFERENCES atribut_nilai (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- Satu varian bisa dijual dalam beberapa satuan: pcs, pak isi 10, dus isi 40. isi adalah jumlah satuan dasarnya.
CREATE TABLE varian_satuan (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  varian_id INT UNSIGNED NOT NULL,
  satuan_id INT UNSIGNED NOT NULL,
  isi INT UNSIGNED NOT NULL DEFAULT 1,
  utama TINYINT NOT NULL DEFAULT 0,
  UNIQUE KEY varian_satuan_unik (varian_id, satuan_id),
  CONSTRAINT varian_satuan_isi CHECK (isi > 0),
  CONSTRAINT varian_satuan_varian FOREIGN KEY (varian_id) REFERENCES varian (id) ON DELETE CASCADE,
  CONSTRAINT varian_satuan_satuan FOREIGN KEY (satuan_id) REFERENCES satuan (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE barcode (
  kode VARCHAR(40) NOT NULL PRIMARY KEY,
  varian_satuan_id INT UNSIGNED NOT NULL,
  CONSTRAINT barcode_varian_satuan FOREIGN KEY (varian_satuan_id) REFERENCES varian_satuan (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- Isi sebuah paket. Stok yang berkurang saat paket terjual adalah stok isinya.
CREATE TABLE paket_isi (
  paket_varian_id INT UNSIGNED NOT NULL,
  isi_varian_id INT UNSIGNED NOT NULL,
  jumlah INT UNSIGNED NOT NULL,
  PRIMARY KEY (paket_varian_id, isi_varian_id),
  CONSTRAINT paket_isi_jumlah CHECK (jumlah > 0),
  CONSTRAINT paket_isi_paket FOREIGN KEY (paket_varian_id) REFERENCES varian (id) ON DELETE CASCADE,
  CONSTRAINT paket_isi_isi FOREIGN KEY (isi_varian_id) REFERENCES varian (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE daftar_harga (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  kode VARCHAR(20) NOT NULL,
  nama VARCHAR(60) NOT NULL,
  utama TINYINT NOT NULL DEFAULT 0,
  UNIQUE KEY daftar_harga_kode (kode)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- Harga bertingkat: yang dipakai adalah baris dengan jumlah_min terbesar yang masih terpenuhi.
CREATE TABLE harga (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  varian_satuan_id INT UNSIGNED NOT NULL,
  daftar_harga_id INT UNSIGNED NOT NULL,
  jumlah_min INT UNSIGNED NOT NULL DEFAULT 1,
  harga BIGINT UNSIGNED NOT NULL,
  UNIQUE KEY harga_unik (varian_satuan_id, daftar_harga_id, jumlah_min),
  CONSTRAINT harga_varian_satuan FOREIGN KEY (varian_satuan_id) REFERENCES varian_satuan (id) ON DELETE CASCADE,
  CONSTRAINT harga_daftar FOREIGN KEY (daftar_harga_id) REFERENCES daftar_harga (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE riwayat_harga (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  varian_satuan_id INT UNSIGNED NOT NULL,
  daftar_harga_id INT UNSIGNED NOT NULL,
  jumlah_min INT UNSIGNED NOT NULL,
  lama BIGINT UNSIGNED NULL,
  baru BIGINT UNSIGNED NULL,
  pengguna_id INT UNSIGNED NULL,
  waktu DATETIME NOT NULL,
  CONSTRAINT riwayat_harga_varian_satuan FOREIGN KEY (varian_satuan_id) REFERENCES varian_satuan (id) ON DELETE CASCADE,
  CONSTRAINT riwayat_harga_daftar FOREIGN KEY (daftar_harga_id) REFERENCES daftar_harga (id),
  CONSTRAINT riwayat_harga_pengguna FOREIGN KEY (pengguna_id) REFERENCES pengguna (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE pemasok (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  kode VARCHAR(20) NOT NULL,
  nama VARCHAR(100) NOT NULL,
  telepon VARCHAR(30) NOT NULL DEFAULT '',
  alamat VARCHAR(200) NOT NULL DEFAULT '',
  tempo_hari INT UNSIGNED NOT NULL DEFAULT 0,
  aktif TINYINT NOT NULL DEFAULT 1,
  UNIQUE KEY pemasok_kode (kode)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE pemasok_varian (
  pemasok_id INT UNSIGNED NOT NULL,
  varian_id INT UNSIGNED NOT NULL,
  harga_terakhir BIGINT UNSIGNED NOT NULL DEFAULT 0,
  diperbarui DATETIME NOT NULL,
  PRIMARY KEY (pemasok_id, varian_id),
  CONSTRAINT pemasok_varian_pemasok FOREIGN KEY (pemasok_id) REFERENCES pemasok (id) ON DELETE CASCADE,
  CONSTRAINT pemasok_varian_varian FOREIGN KEY (varian_id) REFERENCES varian (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE tingkat_member (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  nama VARCHAR(40) NOT NULL,
  daftar_harga_id INT UNSIGNED NOT NULL,
  pengali_poin_bp INT UNSIGNED NOT NULL DEFAULT 10000,
  UNIQUE KEY tingkat_nama (nama),
  CONSTRAINT tingkat_daftar_harga FOREIGN KEY (daftar_harga_id) REFERENCES daftar_harga (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE pelanggan (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  tingkat_id INT UNSIGNED NOT NULL,
  kode VARCHAR(20) NOT NULL,
  nama VARCHAR(100) NOT NULL,
  telepon VARCHAR(30) NOT NULL DEFAULT '',
  alamat VARCHAR(200) NOT NULL DEFAULT '',
  batas_piutang BIGINT UNSIGNED NOT NULL DEFAULT 0,
  saldo_piutang BIGINT NOT NULL DEFAULT 0,
  saldo_poin INT NOT NULL DEFAULT 0,
  aktif TINYINT NOT NULL DEFAULT 1,
  dibuat DATETIME NOT NULL,
  UNIQUE KEY pelanggan_kode (kode),
  KEY pelanggan_nama (nama),
  KEY pelanggan_telepon (telepon),
  CONSTRAINT pelanggan_tingkat FOREIGN KEY (tingkat_id) REFERENCES tingkat_member (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;
