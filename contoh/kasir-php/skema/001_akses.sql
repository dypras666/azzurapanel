-- Cabang, gudang, pengguna, peran, dan pencatatan sistem.
-- Uang disimpan sebagai rupiah bulat, jumlah barang sebagai bilangan bulat dalam satuan dasar, persen dalam basis poin (11% = 1100).
-- Urutan huruf ditulis jelas (utf8mb4_general_ci), karena bawaan MySQL dan MariaDB berbeda, dan yang ini paling ringan untuk mencari dan mengurutkan.

CREATE TABLE cabang (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  kode VARCHAR(12) NOT NULL,
  nama VARCHAR(80) NOT NULL,
  alamat VARCHAR(200) NOT NULL DEFAULT '',
  telepon VARCHAR(30) NOT NULL DEFAULT '',
  aktif TINYINT NOT NULL DEFAULT 1,
  UNIQUE KEY cabang_kode (kode)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE gudang (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  cabang_id INT UNSIGNED NOT NULL,
  kode VARCHAR(12) NOT NULL,
  nama VARCHAR(80) NOT NULL,
  jenis ENUM('toko','gudang') NOT NULL DEFAULT 'toko',
  aktif TINYINT NOT NULL DEFAULT 1,
  UNIQUE KEY gudang_kode (kode),
  CONSTRAINT gudang_cabang FOREIGN KEY (cabang_id) REFERENCES cabang (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE peran (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  kode VARCHAR(20) NOT NULL,
  nama VARCHAR(60) NOT NULL,
  bawaan TINYINT NOT NULL DEFAULT 0,
  UNIQUE KEY peran_kode (kode)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE izin (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  kode VARCHAR(30) NOT NULL,
  kelompok VARCHAR(30) NOT NULL,
  ket VARCHAR(120) NOT NULL,
  UNIQUE KEY izin_kode (kode)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE peran_izin (
  peran_id INT UNSIGNED NOT NULL,
  izin_id INT UNSIGNED NOT NULL,
  PRIMARY KEY (peran_id, izin_id),
  CONSTRAINT peran_izin_peran FOREIGN KEY (peran_id) REFERENCES peran (id) ON DELETE CASCADE,
  CONSTRAINT peran_izin_izin FOREIGN KEY (izin_id) REFERENCES izin (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE pengguna (
  id INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  peran_id INT UNSIGNED NOT NULL,
  nama VARCHAR(80) NOT NULL,
  nama_masuk VARCHAR(40) NOT NULL,
  sandi VARCHAR(255) NOT NULL,
  aktif TINYINT NOT NULL DEFAULT 1,
  dibuat DATETIME NOT NULL,
  terakhir_masuk DATETIME NULL,
  UNIQUE KEY pengguna_masuk (nama_masuk),
  CONSTRAINT pengguna_peran FOREIGN KEY (peran_id) REFERENCES peran (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE pengguna_cabang (
  pengguna_id INT UNSIGNED NOT NULL,
  cabang_id INT UNSIGNED NOT NULL,
  PRIMARY KEY (pengguna_id, cabang_id),
  CONSTRAINT pengguna_cabang_pengguna FOREIGN KEY (pengguna_id) REFERENCES pengguna (id) ON DELETE CASCADE,
  CONSTRAINT pengguna_cabang_cabang FOREIGN KEY (cabang_id) REFERENCES cabang (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- Yang disimpan hanya sidik SHA-256 dari kunci sesi, jadi isi tabel ini tidak bisa dipakai untuk masuk.
CREATE TABLE sesi (
  sidik CHAR(64) NOT NULL PRIMARY KEY,
  pengguna_id INT UNSIGNED NOT NULL,
  cabang_id INT UNSIGNED NOT NULL,
  dibuat DATETIME NOT NULL,
  kedaluwarsa DATETIME NOT NULL,
  ip VARCHAR(45) NOT NULL DEFAULT '',
  KEY sesi_kedaluwarsa (kedaluwarsa),
  CONSTRAINT sesi_pengguna FOREIGN KEY (pengguna_id) REFERENCES pengguna (id) ON DELETE CASCADE,
  CONSTRAINT sesi_cabang FOREIGN KEY (cabang_id) REFERENCES cabang (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE percobaan_masuk (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  nama_masuk VARCHAR(40) NOT NULL,
  ip VARCHAR(45) NOT NULL,
  waktu DATETIME NOT NULL,
  KEY percobaan_nama (nama_masuk, waktu),
  KEY percobaan_ip (ip, waktu)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE setelan (
  kunci VARCHAR(40) NOT NULL PRIMARY KEY,
  nilai VARCHAR(500) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- Nomor dokumen dihitung per awalan. Penjualan memakai awalan per mesin kasir, jadi dua mesin tidak saling menunggu.
CREATE TABLE penomoran (
  awalan VARCHAR(40) NOT NULL PRIMARY KEY,
  terakhir INT UNSIGNED NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE jejak (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  pengguna_id INT UNSIGNED NULL,
  aksi VARCHAR(40) NOT NULL,
  objek VARCHAR(30) NOT NULL,
  objek_id BIGINT UNSIGNED NULL,
  rinci JSON NULL,
  ip VARCHAR(45) NOT NULL DEFAULT '',
  waktu DATETIME NOT NULL,
  KEY jejak_objek (objek, objek_id),
  KEY jejak_waktu (waktu),
  CONSTRAINT jejak_pengguna FOREIGN KEY (pengguna_id) REFERENCES pengguna (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;
