-- Pembelian, penerimaan, hutang, stok per batch, opname, dan transfer antar gudang.

CREATE TABLE pembelian (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  nomor VARCHAR(40) NOT NULL,
  pemasok_id INT UNSIGNED NOT NULL,
  gudang_id INT UNSIGNED NOT NULL,
  pengguna_id INT UNSIGNED NOT NULL,
  status ENUM('draf','dipesan','sebagian','selesai','batal') NOT NULL DEFAULT 'draf',
  total BIGINT UNSIGNED NOT NULL DEFAULT 0,
  catatan VARCHAR(200) NOT NULL DEFAULT '',
  tanggal DATE NOT NULL,
  dibuat DATETIME NOT NULL,
  UNIQUE KEY pembelian_nomor (nomor),
  KEY pembelian_status (status, tanggal),
  CONSTRAINT pembelian_pemasok FOREIGN KEY (pemasok_id) REFERENCES pemasok (id),
  CONSTRAINT pembelian_gudang FOREIGN KEY (gudang_id) REFERENCES gudang (id),
  CONSTRAINT pembelian_pengguna FOREIGN KEY (pengguna_id) REFERENCES pengguna (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE pembelian_rinci (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  pembelian_id BIGINT UNSIGNED NOT NULL,
  varian_satuan_id INT UNSIGNED NOT NULL,
  jumlah INT UNSIGNED NOT NULL,
  diterima INT UNSIGNED NOT NULL DEFAULT 0,
  harga BIGINT UNSIGNED NOT NULL,
  pajak_bp INT UNSIGNED NOT NULL DEFAULT 0,
  UNIQUE KEY pembelian_rinci_unik (pembelian_id, varian_satuan_id),
  CONSTRAINT pembelian_rinci_jumlah CHECK (jumlah > 0 AND diterima <= jumlah),
  CONSTRAINT pembelian_rinci_pembelian FOREIGN KEY (pembelian_id) REFERENCES pembelian (id) ON DELETE CASCADE,
  CONSTRAINT pembelian_rinci_varian_satuan FOREIGN KEY (varian_satuan_id) REFERENCES varian_satuan (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE penerimaan (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  nomor VARCHAR(40) NOT NULL,
  pembelian_id BIGINT UNSIGNED NOT NULL,
  gudang_id INT UNSIGNED NOT NULL,
  pengguna_id INT UNSIGNED NOT NULL,
  faktur VARCHAR(60) NOT NULL DEFAULT '',
  nilai BIGINT UNSIGNED NOT NULL,
  pajak BIGINT UNSIGNED NOT NULL,
  waktu DATETIME NOT NULL,
  UNIQUE KEY penerimaan_nomor (nomor),
  CONSTRAINT penerimaan_pembelian FOREIGN KEY (pembelian_id) REFERENCES pembelian (id),
  CONSTRAINT penerimaan_gudang FOREIGN KEY (gudang_id) REFERENCES gudang (id),
  CONSTRAINT penerimaan_pengguna FOREIGN KEY (pengguna_id) REFERENCES pengguna (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE penerimaan_rinci (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  penerimaan_id BIGINT UNSIGNED NOT NULL,
  pembelian_rinci_id BIGINT UNSIGNED NOT NULL,
  varian_id INT UNSIGNED NOT NULL,
  jumlah INT UNSIGNED NOT NULL,
  jumlah_dasar INT UNSIGNED NOT NULL,
  nilai BIGINT UNSIGNED NOT NULL,
  pajak BIGINT UNSIGNED NOT NULL,
  CONSTRAINT penerimaan_rinci_penerimaan FOREIGN KEY (penerimaan_id) REFERENCES penerimaan (id) ON DELETE CASCADE,
  CONSTRAINT penerimaan_rinci_pesanan FOREIGN KEY (pembelian_rinci_id) REFERENCES pembelian_rinci (id),
  CONSTRAINT penerimaan_rinci_varian FOREIGN KEY (varian_id) REFERENCES varian (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE hutang (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  penerimaan_id BIGINT UNSIGNED NOT NULL,
  pemasok_id INT UNSIGNED NOT NULL,
  jumlah BIGINT UNSIGNED NOT NULL,
  sisa BIGINT UNSIGNED NOT NULL,
  jatuh_tempo DATE NOT NULL,
  UNIQUE KEY hutang_penerimaan_unik (penerimaan_id),
  KEY hutang_tempo (sisa, jatuh_tempo),
  CONSTRAINT hutang_sisa CHECK (sisa <= jumlah),
  CONSTRAINT hutang_penerimaan FOREIGN KEY (penerimaan_id) REFERENCES penerimaan (id),
  CONSTRAINT hutang_pemasok FOREIGN KEY (pemasok_id) REFERENCES pemasok (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE hutang_bayar (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  hutang_id BIGINT UNSIGNED NOT NULL,
  akun_id INT UNSIGNED NOT NULL,
  pengguna_id INT UNSIGNED NOT NULL,
  jumlah BIGINT UNSIGNED NOT NULL,
  rujukan VARCHAR(60) NOT NULL DEFAULT '',
  waktu DATETIME NOT NULL,
  CONSTRAINT hutang_bayar_hutang FOREIGN KEY (hutang_id) REFERENCES hutang (id),
  CONSTRAINT hutang_bayar_akun FOREIGN KEY (akun_id) REFERENCES akun (id),
  CONSTRAINT hutang_bayar_pengguna FOREIGN KEY (pengguna_id) REFERENCES pengguna (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- Saldo stok. Baris ini yang dikunci lebih dulu di setiap transaksi, jadi stok tidak mungkin minus walau dua kasir menjual bersamaan.
CREATE TABLE stok (
  gudang_id INT UNSIGNED NOT NULL,
  varian_id INT UNSIGNED NOT NULL,
  jumlah BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (gudang_id, varian_id),
  CONSTRAINT stok_tidak_minus CHECK (jumlah >= 0),
  CONSTRAINT stok_gudang FOREIGN KEY (gudang_id) REFERENCES gudang (id),
  CONSTRAINT stok_varian FOREIGN KEY (varian_id) REFERENCES varian (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- Nilai disimpan per batch sebagai sisa nilai, bukan harga satuan, jadi pembagian yang tidak habis tidak pernah hilang.
CREATE TABLE stok_batch (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  gudang_id INT UNSIGNED NOT NULL,
  varian_id INT UNSIGNED NOT NULL,
  penerimaan_rinci_id BIGINT UNSIGNED NULL,
  kode VARCHAR(40) NOT NULL DEFAULT '',
  kedaluwarsa DATE NULL,
  masuk BIGINT UNSIGNED NOT NULL,
  sisa BIGINT UNSIGNED NOT NULL,
  nilai_sisa BIGINT UNSIGNED NOT NULL,
  dibuat DATETIME NOT NULL,
  KEY stok_batch_ambil (gudang_id, varian_id, sisa),
  KEY stok_batch_kedaluwarsa (kedaluwarsa, sisa),
  CONSTRAINT stok_batch_gudang FOREIGN KEY (gudang_id) REFERENCES gudang (id),
  CONSTRAINT stok_batch_varian FOREIGN KEY (varian_id) REFERENCES varian (id),
  CONSTRAINT stok_batch_penerimaan FOREIGN KEY (penerimaan_rinci_id) REFERENCES penerimaan_rinci (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE stok_mutasi (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  gudang_id INT UNSIGNED NOT NULL,
  varian_id INT UNSIGNED NOT NULL,
  batch_id BIGINT UNSIGNED NOT NULL,
  jenis ENUM('jual','retur_jual','batal_jual','beli','retur_beli','kirim','terima','opname','rusak','awal') NOT NULL,
  jumlah BIGINT NOT NULL,
  nilai BIGINT NOT NULL,
  saldo BIGINT NOT NULL,
  sumber VARCHAR(20) NOT NULL,
  sumber_id BIGINT UNSIGNED NOT NULL,
  waktu DATETIME NOT NULL,
  KEY stok_mutasi_kartu (varian_id, gudang_id, id),
  KEY stok_mutasi_sumber (sumber, sumber_id),
  CONSTRAINT stok_mutasi_gudang FOREIGN KEY (gudang_id) REFERENCES gudang (id),
  CONSTRAINT stok_mutasi_varian FOREIGN KEY (varian_id) REFERENCES varian (id),
  CONSTRAINT stok_mutasi_batch FOREIGN KEY (batch_id) REFERENCES stok_batch (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE retur_beli (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  nomor VARCHAR(40) NOT NULL,
  penerimaan_id BIGINT UNSIGNED NOT NULL,
  pengguna_id INT UNSIGNED NOT NULL,
  alasan VARCHAR(160) NOT NULL,
  nilai BIGINT UNSIGNED NOT NULL,
  pajak BIGINT UNSIGNED NOT NULL,
  waktu DATETIME NOT NULL,
  UNIQUE KEY retur_beli_nomor (nomor),
  CONSTRAINT retur_beli_penerimaan FOREIGN KEY (penerimaan_id) REFERENCES penerimaan (id),
  CONSTRAINT retur_beli_pengguna FOREIGN KEY (pengguna_id) REFERENCES pengguna (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE retur_beli_rinci (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  retur_beli_id BIGINT UNSIGNED NOT NULL,
  penerimaan_rinci_id BIGINT UNSIGNED NOT NULL,
  batch_id BIGINT UNSIGNED NOT NULL,
  jumlah BIGINT UNSIGNED NOT NULL,
  nilai BIGINT UNSIGNED NOT NULL,
  pajak BIGINT UNSIGNED NOT NULL,
  CONSTRAINT retur_beli_rinci_retur FOREIGN KEY (retur_beli_id) REFERENCES retur_beli (id) ON DELETE CASCADE,
  CONSTRAINT retur_beli_rinci_penerimaan FOREIGN KEY (penerimaan_rinci_id) REFERENCES penerimaan_rinci (id),
  CONSTRAINT retur_beli_rinci_batch FOREIGN KEY (batch_id) REFERENCES stok_batch (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE opname (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  nomor VARCHAR(40) NOT NULL,
  gudang_id INT UNSIGNED NOT NULL,
  pengguna_id INT UNSIGNED NOT NULL,
  disahkan_id INT UNSIGNED NULL,
  status ENUM('hitung','sah','batal') NOT NULL DEFAULT 'hitung',
  catatan VARCHAR(200) NOT NULL DEFAULT '',
  dibuat DATETIME NOT NULL,
  selesai DATETIME NULL,
  UNIQUE KEY opname_nomor (nomor),
  CONSTRAINT opname_gudang FOREIGN KEY (gudang_id) REFERENCES gudang (id),
  CONSTRAINT opname_pengguna FOREIGN KEY (pengguna_id) REFERENCES pengguna (id),
  CONSTRAINT opname_disahkan FOREIGN KEY (disahkan_id) REFERENCES pengguna (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE opname_rinci (
  opname_id BIGINT UNSIGNED NOT NULL,
  varian_id INT UNSIGNED NOT NULL,
  tercatat BIGINT NOT NULL,
  fisik BIGINT UNSIGNED NOT NULL,
  selisih BIGINT NULL,
  nilai BIGINT NULL,
  PRIMARY KEY (opname_id, varian_id),
  CONSTRAINT opname_rinci_opname FOREIGN KEY (opname_id) REFERENCES opname (id) ON DELETE CASCADE,
  CONSTRAINT opname_rinci_varian FOREIGN KEY (varian_id) REFERENCES varian (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE transfer (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  nomor VARCHAR(40) NOT NULL,
  dari_id INT UNSIGNED NOT NULL,
  ke_id INT UNSIGNED NOT NULL,
  pengirim_id INT UNSIGNED NOT NULL,
  penerima_id INT UNSIGNED NULL,
  status ENUM('dikirim','diterima') NOT NULL DEFAULT 'dikirim',
  catatan VARCHAR(200) NOT NULL DEFAULT '',
  dikirim DATETIME NOT NULL,
  diterima DATETIME NULL,
  UNIQUE KEY transfer_nomor (nomor),
  CONSTRAINT transfer_beda CHECK (dari_id <> ke_id),
  CONSTRAINT transfer_dari FOREIGN KEY (dari_id) REFERENCES gudang (id),
  CONSTRAINT transfer_ke FOREIGN KEY (ke_id) REFERENCES gudang (id),
  CONSTRAINT transfer_pengirim FOREIGN KEY (pengirim_id) REFERENCES pengguna (id),
  CONSTRAINT transfer_penerima FOREIGN KEY (penerima_id) REFERENCES pengguna (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE transfer_rinci (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  transfer_id BIGINT UNSIGNED NOT NULL,
  varian_id INT UNSIGNED NOT NULL,
  jumlah BIGINT UNSIGNED NOT NULL,
  diterima BIGINT UNSIGNED NULL,
  nilai BIGINT UNSIGNED NOT NULL,
  UNIQUE KEY transfer_rinci_unik (transfer_id, varian_id),
  KEY transfer_rinci_nilai (transfer_id, nilai),
  CONSTRAINT transfer_rinci_transfer FOREIGN KEY (transfer_id) REFERENCES transfer (id) ON DELETE CASCADE,
  CONSTRAINT transfer_rinci_varian FOREIGN KEY (varian_id) REFERENCES varian (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- Batch asal ikut dicatat supaya tanggal kedaluwarsa dan nilainya terbawa ke gudang tujuan.
CREATE TABLE transfer_batch (
  transfer_rinci_id BIGINT UNSIGNED NOT NULL,
  batch_id BIGINT UNSIGNED NOT NULL,
  jumlah BIGINT UNSIGNED NOT NULL,
  nilai BIGINT UNSIGNED NOT NULL,
  PRIMARY KEY (transfer_rinci_id, batch_id),
  CONSTRAINT transfer_batch_rinci FOREIGN KEY (transfer_rinci_id) REFERENCES transfer_rinci (id) ON DELETE CASCADE,
  CONSTRAINT transfer_batch_batch FOREIGN KEY (batch_id) REFERENCES stok_batch (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;
