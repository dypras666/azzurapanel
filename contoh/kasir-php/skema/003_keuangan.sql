-- Bagan akun, jurnal umum, dan cara bayar.

CREATE TABLE akun (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  induk_id INT UNSIGNED NULL,
  kode VARCHAR(12) NOT NULL,
  nama VARCHAR(80) NOT NULL,
  jenis ENUM('harta','kewajiban','modal','pendapatan','beban') NOT NULL,
  rinci TINYINT NOT NULL DEFAULT 1,
  UNIQUE KEY akun_kode (kode),
  CONSTRAINT akun_induk FOREIGN KEY (induk_id) REFERENCES akun (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE jurnal (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  cabang_id INT UNSIGNED NOT NULL,
  tanggal DATE NOT NULL,
  sumber VARCHAR(20) NOT NULL,
  sumber_id BIGINT UNSIGNED NOT NULL,
  ket VARCHAR(160) NOT NULL,
  pengguna_id INT UNSIGNED NULL,
  dibuat DATETIME NOT NULL,
  KEY jurnal_tanggal (tanggal, cabang_id),
  KEY jurnal_sumber (sumber, sumber_id),
  CONSTRAINT jurnal_cabang FOREIGN KEY (cabang_id) REFERENCES cabang (id),
  CONSTRAINT jurnal_pengguna FOREIGN KEY (pengguna_id) REFERENCES pengguna (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- cabang_id dan tanggal disalin dari jurnalnya, supaya neraca dan laba rugi cukup membaca satu indeks tanpa membuka jurnal satu per satu.
CREATE TABLE jurnal_rinci (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  jurnal_id BIGINT UNSIGNED NOT NULL,
  akun_id INT UNSIGNED NOT NULL,
  cabang_id INT UNSIGNED NOT NULL,
  tanggal DATE NOT NULL,
  debit BIGINT UNSIGNED NOT NULL DEFAULT 0,
  kredit BIGINT UNSIGNED NOT NULL DEFAULT 0,
  KEY jurnal_rinci_laporan (akun_id, cabang_id, tanggal, debit, kredit),
  CONSTRAINT jurnal_rinci_sisi CHECK ((debit = 0) <> (kredit = 0)),
  CONSTRAINT jurnal_rinci_jurnal FOREIGN KEY (jurnal_id) REFERENCES jurnal (id) ON DELETE CASCADE,
  CONSTRAINT jurnal_rinci_akun FOREIGN KEY (akun_id) REFERENCES akun (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE metode_bayar (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  kode VARCHAR(20) NOT NULL,
  nama VARCHAR(40) NOT NULL,
  jenis ENUM('tunai','nontunai','piutang','poin') NOT NULL,
  akun_id INT UNSIGNED NOT NULL,
  aktif TINYINT NOT NULL DEFAULT 1,
  UNIQUE KEY metode_kode (kode),
  CONSTRAINT metode_akun FOREIGN KEY (akun_id) REFERENCES akun (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;
