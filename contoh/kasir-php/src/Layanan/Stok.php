<?php
declare(strict_types=1);

namespace Kasir\Layanan;

use Kasir\Inti\Basis;
use Kasir\Inti\Galat;
use Kasir\Inti\Toko;
use LogicException;

/**
 * Stok per gudang, per varian, dan per batch. Semua perubahan stok lewat kelas ini, supaya saldo, isi batch, dan kartu stok
 * selalu berubah bersama. Yang memanggil harus sudah berada di dalam transaksi.
 */
final class Stok
{
    /** Saldo yang sedang dikunci transaksi ini. @var array<int, array<int, int>> */
    private array $saldo = [];

    public function __construct(private readonly Toko $t)
    {
    }

    /**
     * Kunci saldo beberapa varian. Selalu urut menurut ID, jadi dua kasir yang menjual barang yang sama hanya saling menunggu
     * sebentar dan tidak saling mengunci.
     * @param list<int> $varian @return array<int, int>
     */
    public function kunci(int $gudang, array $varian): array
    {
        sort($varian);
        $l = $varian === [] ? [] : $this->t->db->peta('SELECT varian_id, jumlah FROM stok WHERE gudang_id = ? AND varian_id IN (' . Basis::tanda(count($varian)) . ') ORDER BY varian_id FOR UPDATE', [$gudang, ...$varian]);
        $this->saldo[$gudang] = $l + ($this->saldo[$gudang] ?? []);
        foreach ($l as $v => $n) {
            $this->saldo[$gudang][$v] = $n;
        }
        return $l;
    }

    /**
     * Pilih batch yang akan diambil: yang paling cepat kedaluwarsa dulu, lalu yang paling lama masuk. Belum mengubah apa pun.
     * Kalau $dijualPada diisi, batch yang sudah lewat masanya pada tanggal itu tidak ikut dipilih.
     * @param array<array-key, array{varian: int, jumlah: int}> $minta
     * @return array<array-key, list<array{batch: int, varian: int, jumlah: int, nilai: int}>>
     */
    public function rencana(int $gudang, array $minta, ?string $dijualPada = null): array
    {
        $butuh = [];
        foreach ($minta as $m) {
            $butuh[$m['varian']] = ($butuh[$m['varian']] ?? 0) + $m['jumlah'];
        }
        if ($butuh === []) {
            return [];
        }
        $this->kunci($gudang, array_keys($butuh));
        $batch = $ada = [];
        // Indeksnya ditentukan, karena di toko yang barangnya masih sedikit database lebih suka membaca seluruh tabel, dan batch barang lain ikut terkunci.
        $l = $this->t->db->semua('SELECT id, varian_id, sisa, nilai_sisa FROM stok_batch FORCE INDEX (stok_batch_ambil) WHERE gudang_id = ? AND varian_id IN (' . Basis::tanda(count($butuh)) . ') AND sisa > 0'
            . ($dijualPada === null ? '' : ' AND (kedaluwarsa IS NULL OR kedaluwarsa >= ?)') . ' ORDER BY varian_id, kedaluwarsa IS NULL, kedaluwarsa, id FOR UPDATE', [$gudang, ...array_keys($butuh), ...($dijualPada === null ? [] : [$dijualPada])]);
        foreach ($l as $b) {
            $batch[$b['varian_id']][] = $b;
            $ada[$b['varian_id']] = ($ada[$b['varian_id']] ?? 0) + $b['sisa'];
        }
        $kurang = array_filter($butuh, static fn(int $n, int $v): bool => ($ada[$v] ?? 0) < $n, ARRAY_FILTER_USE_BOTH);
        if ($kurang !== []) {
            throw new Galat(409, $this->pesanKurang(array_keys($kurang), $ada));
        }
        $out = [];
        foreach ($minta as $k => $m) {
            $out[$k] = [];
            $perlu = $m['jumlah'];
            foreach ($batch[$m['varian']] ?? [] as $i => $b) {
                if ($perlu === 0) {
                    break;
                }
                if ($b['sisa'] === 0) {
                    continue;
                }
                $n = min($perlu, $b['sisa']);
                $nilai = self::bagian($b['nilai_sisa'], $n, $b['sisa']);
                $batch[$m['varian']][$i]['sisa'] -= $n;
                $batch[$m['varian']][$i]['nilai_sisa'] -= $nilai;
                $perlu -= $n;
                $out[$k][] = ['batch' => $b['id'], 'varian' => $m['varian'], 'jumlah' => $n, 'nilai' => $nilai];
            }
        }
        return $out;
    }

    /**
     * Terapkan perubahan pada batch yang sudah ada. Jumlah dan nilai yang minus berarti keluar.
     * @param list<array{batch: int, varian: int, jumlah: int, nilai: int}> $gerak
     */
    public function terapkan(int $gudang, array $gerak, string $jenis, string $sumber, int $sumberId): void
    {
        if ($gerak === []) {
            return;
        }
        $perVarian = $perBatch = $mutasi = [];
        foreach ($gerak as $g) {
            $perVarian[$g['varian']]['jumlah'] = ($perVarian[$g['varian']]['jumlah'] ?? 0) + $g['jumlah'];
            $perBatch[$g['batch']]['sisa'] = ($perBatch[$g['batch']]['sisa'] ?? 0) + $g['jumlah'];
            $perBatch[$g['batch']]['nilai_sisa'] = ($perBatch[$g['batch']]['nilai_sisa'] ?? 0) + $g['nilai'];
        }
        foreach (array_keys($perVarian) as $v) {
            if (!isset($this->saldo[$gudang][$v])) {
                throw new LogicException("saldo varian $v belum dikunci");
            }
        }
        $this->t->db->geser('stok', 'varian_id', $perVarian, 'gudang_id = ?', [$gudang]);
        $this->t->db->geser('stok_batch', 'id', $perBatch);
        foreach ($gerak as $g) {
            $mutasi[] = [$g['batch'], $g['varian'], $g['jumlah'], $g['nilai']];
        }
        $this->catat($gudang, $mutasi, $jenis, $sumber, $sumberId);
    }

    /**
     * Barang masuk sebagai batch baru.
     * @param list<array{varian: int, jumlah: int, nilai: int, kedaluwarsa?: ?string, kode?: string, penerimaan?: ?int}> $barang
     * @return list<int> ID batch, urut seperti $barang
     */
    public function masuk(int $gudang, array $barang, string $jenis, string $sumber, int $sumberId): array
    {
        $barang = array_values(array_filter($barang, static fn(array $b): bool => $b['jumlah'] > 0));
        if ($barang === []) {
            return [];
        }
        $db = $this->t->db;
        $varian = array_values(array_unique(array_column($barang, 'varian')));
        sort($varian);
        $db->tambahBanyak('stok', ['gudang_id', 'varian_id', 'jumlah'], array_map(static fn(int $v): array => [$gudang, $v, 0], $varian), 'ON DUPLICATE KEY UPDATE jumlah = jumlah');
        $this->kunci($gudang, $varian);
        $waktu = $this->t->waktu();
        $awal = $db->tambahBanyak('stok_batch', ['gudang_id', 'varian_id', 'penerimaan_rinci_id', 'kode', 'kedaluwarsa', 'masuk', 'sisa', 'nilai_sisa', 'dibuat'],
            array_map(static fn(array $b): array => [$gudang, $b['varian'], $b['penerimaan'] ?? null, $b['kode'] ?? '', $b['kedaluwarsa'] ?? null, $b['jumlah'], $b['jumlah'], $b['nilai'], $waktu], $barang));
        $perVarian = $mutasi = $id = [];
        foreach ($barang as $i => $b) {
            $id[] = $awal + $i;
            $perVarian[$b['varian']]['jumlah'] = ($perVarian[$b['varian']]['jumlah'] ?? 0) + $b['jumlah'];
            $mutasi[] = [$awal + $i, $b['varian'], $b['jumlah'], $b['nilai']];
        }
        $db->geser('stok', 'varian_id', $perVarian, 'gudang_id = ?', [$gudang]);
        $this->catat($gudang, $mutasi, $jenis, $sumber, $sumberId);
        return $id;
    }

    /** Nilai satu satuan dasar menurut isi gudang, atau harga beli terakhir kalau stoknya kosong. Dipakai saat opname menemukan barang lebih. */
    public function nilaiSatuan(int $gudang, int $varian, int $jumlah): int
    {
        $b = $this->t->db->baris('SELECT CAST(COALESCE(SUM(nilai_sisa), 0) AS SIGNED) nilai, CAST(COALESCE(SUM(sisa), 0) AS SIGNED) sisa FROM stok_batch WHERE gudang_id = ? AND varian_id = ? AND sisa > 0', [$gudang, $varian]);
        if ($b['sisa'] > 0) {
            return self::bagian($b['nilai'], $jumlah, $b['sisa']);
        }
        $r = $this->t->db->baris('SELECT nilai, jumlah_dasar FROM penerimaan_rinci WHERE varian_id = ? ORDER BY id DESC LIMIT 1', [$varian]);
        return $r === null ? 0 : self::bagian($r['nilai'], $jumlah, $r['jumlah_dasar']);
    }

    /** Bagian $n dari $dari untuk sebuah nilai, dibulatkan ke rupiah terdekat. Mengambil semuanya selalu memberi seluruh nilainya. */
    public static function bagian(int $nilai, int $n, int $dari): int
    {
        return $n === $dari ? $nilai : intdiv($nilai * $n + intdiv($dari, 2), $dari);
    }

    /** @param list<array{int, int, int, int}> $gerak batch, varian, jumlah, nilai */
    private function catat(int $gudang, array $gerak, string $jenis, string $sumber, int $sumberId): void
    {
        $waktu = $this->t->waktu();
        $baris = [];
        foreach ($gerak as [$batch, $varian, $jumlah, $nilai]) {
            $this->saldo[$gudang][$varian] += $jumlah;
            $baris[] = [$gudang, $varian, $batch, $jenis, $jumlah, $nilai, $this->saldo[$gudang][$varian], $sumber, $sumberId, $waktu];
        }
        $this->t->db->tambahBanyak('stok_mutasi', ['gudang_id', 'varian_id', 'batch_id', 'jenis', 'jumlah', 'nilai', 'saldo', 'sumber', 'sumber_id', 'waktu'], $baris);
    }

    /** @param list<int> $varian @param array<int, int> $ada */
    private function pesanKurang(array $varian, array $ada): string
    {
        $l = $this->t->db->semua("SELECT v.id, TRIM(CONCAT(p.nama, ' ', v.nama)) nama, s.kode satuan FROM varian v JOIN produk p ON p.id = v.produk_id JOIN satuan s ON s.id = p.satuan_id WHERE v.id IN (" . Basis::tanda(count($varian)) . ') ORDER BY p.nama', $varian);
        return 'Stok kurang: ' . implode(', ', array_map(static fn(array $b): string => $b['nama'] . ' tinggal ' . ($ada[$b['id']] ?? 0) . ' ' . $b['satuan'], $l));
    }
}
