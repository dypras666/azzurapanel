<?php
declare(strict_types=1);

namespace Kasir\Inti;

use PDO;
use PDOException;
use PDOStatement;
use Throwable;

/** Sambungan ke MariaDB atau MySQL. Semua nilai lewat parameter, tidak pernah ditempel ke teks SQL. */
final class Basis
{
    public int $jumlahKueri = 0;
    public int $lamaKueri = 0; // nanodetik
    /** @var array<string, PDOStatement> */
    private array $siap = [];

    public function __construct(private readonly PDO $pdo)
    {
    }

    public static function dariLingkungan(): self
    {
        return self::sambung(Lingkungan::ambil('DATABASE_URL', 'mysql://root@127.0.0.1:3306/kasir'), Lingkungan::ambil('DB_TETAP', '0') === '1');
    }

    /** $tetap memakai lagi sambungan dari permintaan sebelumnya. PHP membatalkan transaksi yang tertinggal di sambungan itu. */
    public static function sambung(string $alamat, bool $tetap = false): self
    {
        $u = parse_url($alamat);
        if (!is_array($u) || !in_array($u['scheme'] ?? '', ['mysql', 'mariadb'], true) || trim($u['path'] ?? '', '/') === '') {
            throw new Galat(500, 'DATABASE_URL harus berbentuk mysql://pengguna:sandi@alamat:3306/nama_database');
        }
        $dsn = sprintf('mysql:host=%s;port=%d;dbname=%s;charset=utf8mb4', $u['host'] ?? '127.0.0.1', $u['port'] ?? 3306, rawurldecode(trim($u['path'], '/')));
        $perintahAwal = PHP_VERSION_ID >= 80400 ? \Pdo\Mysql::ATTR_INIT_COMMAND : PDO::MYSQL_ATTR_INIT_COMMAND;
        $batas = hrtime(true) + 3_000_000_000;
        for ($coba = 0; ; $coba++) {
            try {
                // Tanda @: sambungan tetap yang sudah diputus server memberi peringatan dulu, lalu PDO menyambung lagi sendiri.
                return new self(@new PDO($dsn, rawurldecode($u['user'] ?? ''), rawurldecode($u['pass'] ?? ''), [
                    PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION,
                    PDO::ATTR_DEFAULT_FETCH_MODE => PDO::FETCH_ASSOC,
                    PDO::ATTR_EMULATE_PREPARES => true, // satu kali bolak-balik per kueri, bukan dua. Angka tetap datang sebagai int
                    PDO::ATTR_PERSISTENT => $tetap,
                    PDO::ATTR_TIMEOUT => 5,
                    $perintahAwal => "SET SESSION sql_mode = 'STRICT_TRANS_TABLES,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION'",
                ]));
            } catch (PDOException $e) {
                // 1040 dan 1203: jatah sambungan server sedang habis. Saat ramai biasanya longgar lagi dalam hitungan milidetik.
                if (hrtime(true) < $batas && in_array((int) $e->getCode(), [1040, 1203], true)) {
                    usleep(random_int(5_000, 10_000) << min($coba, 3));
                    continue;
                }
                error_log('kasir: database tidak terjangkau: ' . $e->getMessage());
                throw new Galat(503, 'Database belum bisa dihubungi');
            }
        }
    }

    /** @param list<mixed> $isi */
    public function jalankan(string $sql, array $isi = []): PDOStatement
    {
        $awal = hrtime(true);
        if (count($this->siap) > 300) { // hanya terjadi di pekerjaan panjang seperti mengisi data contoh
            $this->siap = [];
        }
        $st = $this->siap[$sql] ??= $this->pdo->prepare($sql);
        foreach ($isi as $i => $v) {
            $st->bindValue($i + 1, is_bool($v) ? (int) $v : $v, match (true) {
                is_int($v), is_bool($v) => PDO::PARAM_INT,
                $v === null => PDO::PARAM_NULL,
                default => PDO::PARAM_STR,
            });
        }
        $st->execute();
        $this->jumlahKueri++;
        $this->lamaKueri += hrtime(true) - $awal;
        return $st;
    }

    /** @param list<mixed> $isi @return list<array<string, mixed>> */
    public function semua(string $sql, array $isi = []): array
    {
        return $this->jalankan($sql, $isi)->fetchAll();
    }

    /** @param list<mixed> $isi @return array<string, mixed>|null */
    public function baris(string $sql, array $isi = []): ?array
    {
        $st = $this->jalankan($sql, $isi);
        $b = $st->fetch();
        $st->closeCursor();
        return $b === false ? null : $b;
    }

    /** @param list<mixed> $isi */
    public function nilai(string $sql, array $isi = []): mixed
    {
        $b = $this->baris($sql, $isi);
        return $b === null ? null : reset($b);
    }

    /** Hasil dua kolom menjadi peta kolom pertama ke kolom kedua. @param list<mixed> $isi @return array<int|string, mixed> */
    public function peta(string $sql, array $isi = []): array
    {
        return $this->jalankan($sql, $isi)->fetchAll(PDO::FETCH_KEY_PAIR);
    }

    /** @param list<mixed> $isi @return list<mixed> */
    public function kolom(string $sql, array $isi = []): array
    {
        return $this->jalankan($sql, $isi)->fetchAll(PDO::FETCH_COLUMN);
    }

    /** Tambah satu baris, lalu beri ID-nya. @param array<string, mixed> $data */
    public function tambah(string $tabel, array $data): int
    {
        $this->jalankan("INSERT INTO $tabel (" . implode(', ', array_keys($data)) . ') VALUES (' . self::tanda(count($data)) . ')', array_values($data));
        return $this->idTerakhir();
    }

    /**
     * Tambah banyak baris dalam satu perintah, lalu beri ID baris pertamanya. InnoDB menjamin ID dari satu INSERT ... VALUES
     * berurutan, jadi baris ke-n mendapat ID pertama + n.
     * @param list<string> $kolom @param list<list<mixed>> $baris
     */
    public function tambahBanyak(string $tabel, array $kolom, array $baris, string $akhiran = ''): int
    {
        if ($baris === []) {
            return 0;
        }
        $satu = '(' . self::tanda(count($kolom)) . ')';
        $this->jalankan("INSERT INTO $tabel (" . implode(', ', $kolom) . ') VALUES ' . implode(', ', array_fill(0, count($baris), $satu)) . " $akhiran", array_merge(...$baris));
        return $this->idTerakhir();
    }

    /** @param array<string, mixed> $data */
    public function ubah(string $tabel, int $id, array $data): int
    {
        if ($data === []) {
            return 0;
        }
        return $this->jalankan("UPDATE $tabel SET " . implode(', ', array_map(static fn(string $k): string => "$k = ?", array_keys($data))) . ' WHERE id = ?', [...array_values($data), $id])->rowCount();
    }

    /**
     * Tambah atau kurangi beberapa baris sekaligus dengan selisih yang berbeda-beda, dalam satu perintah.
     * @param array<int, array<string, int>> $selisih ID ke kolom ke selisih @param list<mixed> $isiSyarat
     */
    public function geser(string $tabel, string $kunci, array $selisih, string $syarat = '', array $isiSyarat = []): void
    {
        if ($selisih === []) {
            return;
        }
        $bagian = $isi = [];
        foreach (array_keys(reset($selisih)) as $kolom) {
            $bagian[] = "$kolom = $kolom + CASE $kunci" . str_repeat(' WHEN ? THEN ?', count($selisih)) . ' END';
            foreach ($selisih as $id => $s) {
                array_push($isi, $id, $s[$kolom]);
            }
        }
        $this->jalankan("UPDATE $tabel SET " . implode(', ', $bagian) . " WHERE $kunci IN (" . self::tanda(count($selisih)) . ')' . ($syarat === '' ? '' : " AND $syarat"), [...$isi, ...array_keys($selisih), ...$isiSyarat]);
    }

    public function idTerakhir(): int
    {
        return (int) $this->pdo->lastInsertId();
    }

    /** Tanda tanya sebanyak n untuk IN (...) dan VALUES (...). */
    public static function tanda(int $n): string
    {
        return implode(', ', array_fill(0, $n, '?'));
    }

    /**
     * Jalankan semuanya, atau tidak sama sekali. Kalau dua transaksi bentrok, database membatalkan salah satunya
     * dan yang dibatalkan dicoba lagi di sini. Panggilan di dalam transaksi lain ikut transaksi itu.
     * Supaya jarang bentrok, urutan menguncinya selalu shift, pelanggan, stok, lalu piutang. SELECT ... FOR UPDATE jangan memakai JOIN:
     * tabel yang ikut digabung (gudang, pemasok) juga akan terkunci, padahal setiap penjualan di gudang itu membutuhkannya.
     * @template T @param callable(): T $kerja @return T
     */
    public function transaksi(callable $kerja): mixed
    {
        if ($this->pdo->inTransaction()) {
            return $kerja();
        }
        for ($coba = 1; ; $coba++) {
            // READ COMMITTED: kunci hanya mengenai baris yang dibaca, bukan celah di antaranya, jadi kasir jarang saling menunggu.
            $this->pdo->exec('SET TRANSACTION ISOLATION LEVEL READ COMMITTED');
            $this->pdo->beginTransaction();
            try {
                $hasil = $kerja();
                $awal = hrtime(true);
                $this->pdo->commit();
                $this->lamaKueri += hrtime(true) - $awal;
                return $hasil;
            } catch (Throwable $e) {
                if ($this->pdo->inTransaction()) {
                    $this->pdo->rollBack();
                }
                if ($coba >= 5 || !self::bentrok($e)) {
                    throw $e;
                }
                usleep(random_int(2_000, 15_000) * $coba);
            }
        }
    }

    /** Bentrok dengan transaksi lain: kelamaan menunggu, saling mengunci, atau (MariaDB 11.6 ke atas) barisnya keburu diubah. */
    private static function bentrok(Throwable $e): bool
    {
        return $e instanceof PDOException && in_array($e->errorInfo[1] ?? 0, [1205, 1213, 1020], true);
    }

    /**
     * Apakah galat ini karena nilai yang harus unik sudah ada. $indeks membatasi ke satu indeks bernama.
     * Kunci utama tidak bisa dikenali begini: MySQL menulis 'barcode.PRIMARY', MariaDB hanya 'PRIMARY'.
     */
    public static function kembar(Throwable $e, string $indeks = ''): bool
    {
        return $e instanceof PDOException && ($e->errorInfo[1] ?? 0) === 1062 && ($indeks === '' || str_contains((string) strrchr($e->getMessage(), ' '), $indeks));
    }
}
