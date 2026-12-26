<?php
declare(strict_types=1);

namespace Kasir\Layanan;

use Kasir\Inti\Basis;
use Kasir\Inti\Galat;
use Kasir\Inti\Isian;
use Kasir\Inti\Toko;
use Throwable;

/** Setelan toko, cabang, gudang, mesin kasir, dan catatan perubahan. */
final class Sistem
{
    public function __construct(private readonly Toko $t)
    {
    }

    /** @return array<string, mixed> */
    public function lihat(): array
    {
        $db = $this->t->db;
        return ['setelan' => $this->t->semuaSetelan(), 'cabang' => $db->semua('SELECT id, kode, nama, alamat, telepon, aktif FROM cabang ORDER BY id'),
            'gudang' => $db->semua('SELECT g.id, g.cabang_id, g.kode, g.nama, g.jenis, g.aktif, (SELECT CAST(COALESCE(SUM(s.jumlah), 0) AS SIGNED) FROM stok s WHERE s.gudang_id = g.id) stok FROM gudang g ORDER BY g.id'),
            'mesin' => $db->semua('SELECT m.id, m.gudang_id, m.kode, m.nama, m.aktif, g.nama gudang FROM mesin m JOIN gudang g ON g.id = m.gudang_id ORDER BY m.id')];
    }

    /** @return array<string, string> */
    public function simpanSetelan(Isian $isi): array
    {
        $angka = ['bulat_tunai' => [1, 10_000], 'belanja_per_poin' => [1, 100_000_000], 'nilai_poin' => [1, 1_000_000], 'tempo_piutang' => [0, 365], 'hari_retur' => [0, 365], 'hari_kedaluwarsa' => [0, 730]];
        $baris = [];
        foreach (array_keys(Toko::SETELAN_BAWAAN) as $k) {
            if (array_key_exists($k, $isi->mentah())) {
                $baris[] = [$k, isset($angka[$k]) ? (string) $isi->bulat($k, ...$angka[$k]) : $isi->teks($k, 200, $k === 'nama_toko' ? null : '')];
            }
        }
        $this->t->db->tambahBanyak('setelan', ['kunci', 'nilai'], $baris, 'ON DUPLICATE KEY UPDATE nilai = VALUES(nilai)');
        $this->t->lupakanSetelan();
        $this->t->jejak('setelan.ubah', 'setelan', null, array_column($baris, 1, 0));
        return $this->t->semuaSetelan();
    }

    /** Cabang baru langsung mendapat gudang toko dan satu mesin kasir, dan pembuatnya bisa membukanya. */
    public function simpanCabang(?int $id, Isian $isi): int
    {
        $db = $this->t->db;
        $data = ['kode' => strtoupper($isi->teks('kode', 8)), 'nama' => $isi->teks('nama', 80), 'alamat' => $isi->teks('alamat', 200, ''), 'telepon' => $isi->teks('telepon', 30, ''), 'aktif' => $isi->ya('aktif', true)];
        return $this->simpan('cabang', $id, $data, fn(int $baru) => [
            $g = $db->tambah('gudang', ['cabang_id' => $baru, 'kode' => "T-$data[kode]", 'nama' => "Toko $data[nama]", 'jenis' => 'toko']),
            $db->tambah('mesin', ['gudang_id' => $g, 'kode' => "$data[kode]1", 'nama' => 'Kasir 1']),
            $db->jalankan('INSERT INTO pengguna_cabang (pengguna_id, cabang_id) VALUES (?, ?)', [$this->t->pelaku()->id, $baru]),
        ]);
    }

    public function simpanGudang(?int $id, Isian $isi): int
    {
        return $this->simpan('gudang', $id, ['cabang_id' => $isi->bulat('cabang_id', 1), 'kode' => strtoupper($isi->teks('kode', 12)), 'nama' => $isi->teks('nama', 80), 'jenis' => $isi->pilihan('jenis', ['toko', 'gudang'], 'toko'), 'aktif' => $isi->ya('aktif', true)]);
    }

    public function simpanMesin(?int $id, Isian $isi): int
    {
        return $this->simpan('mesin', $id, ['gudang_id' => $isi->bulat('gudang_id', 1), 'kode' => strtoupper($isi->teks('kode', 12)), 'nama' => $isi->teks('nama', 60), 'aktif' => $isi->ya('aktif', true)]);
    }

    /** @return array<string, mixed> */
    public function jejak(Isian $q): array
    {
        $syarat = ['1 = 1'];
        $isi = [];
        if (($o = $q->teks('objek', 30, '')) !== '') {
            $syarat[] = 'j.objek = ?';
            $isi[] = $o;
        }
        if (($p = $q->bulatAtauKosong('pengguna_id')) !== null) {
            $syarat[] = 'j.pengguna_id = ?';
            $isi[] = $p;
        }
        $hal = $q->bulat('halaman', 1, 10_000, 1);
        return ['halaman' => $hal, 'baris' => array_map(static fn(array $j): array => ['rinci' => $j['rinci'] === null ? null : json_decode($j['rinci'], true)] + $j,
            $this->t->db->semua('SELECT j.id, j.aksi, j.objek, j.objek_id, j.rinci, j.ip, j.waktu, p.nama pengguna FROM jejak j LEFT JOIN pengguna p ON p.id = j.pengguna_id WHERE ' . implode(' AND ', $syarat) . ' ORDER BY j.id DESC LIMIT 100 OFFSET ' . ($hal - 1) * 100, $isi))];
    }

    /** Stok, shift, dan jurnal yang sudah ada tercatat di cabangnya, jadi tempatnya tidak boleh ikut pindah. @param array<string, mixed> $lama @param array<string, mixed> $baru */
    private function jagaCabang(string $tabel, array $lama, array $baru): void
    {
        $db = $this->t->db;
        if ($tabel === 'gudang' && $lama['cabang_id'] !== $baru['cabang_id'] && $db->nilai('SELECT 1 FROM stok_mutasi WHERE gudang_id = ? UNION ALL SELECT 1 FROM mesin WHERE gudang_id = ? LIMIT 1', [$lama['id'], $lama['id']]) !== null) {
            throw new Galat(409, 'Gudang yang sudah punya stok atau mesin kasir tidak bisa dipindah ke cabang lain. Buat gudang baru, lalu kirim barangnya', 'cabang_id');
        }
        if ($tabel === 'mesin' && $lama['gudang_id'] !== $baru['gudang_id'] && $db->nilai('SELECT 1 FROM shift WHERE mesin_id = ? LIMIT 1', [$lama['id']]) !== null
            && $db->nilai('SELECT COUNT(DISTINCT cabang_id) FROM gudang WHERE id IN (?, ?)', [$lama['gudang_id'], $baru['gudang_id']]) > 1) {
            throw new Galat(409, 'Mesin kasir yang sudah pernah dipakai tidak bisa dipindah ke cabang lain. Buat mesin baru', 'gudang_id');
        }
    }

    /** @param array<string, mixed> $data @param (callable(int): mixed)|null $sesudahBaru */
    private function simpan(string $tabel, ?int $id, array $data, ?callable $sesudahBaru = null): int
    {
        $db = $this->t->db;
        try {
            return $db->transaksi(function () use ($db, $tabel, $id, $data, $sesudahBaru): int {
                if ($id === null) {
                    $id = $db->tambah($tabel, $data);
                    $sesudahBaru && $sesudahBaru($id);
                } else {
                    $lama = $db->baris("SELECT * FROM $tabel WHERE id = ? FOR UPDATE", [$id]) ?? throw new Galat(404, ucfirst($tabel) . ' tidak ada');
                    $this->jagaCabang($tabel, $lama, $data);
                    $db->ubah($tabel, $id, $data);
                }
                $this->t->jejak("$tabel.simpan", $tabel, $id, ['nama' => $data['nama']]);
                return $id;
            });
        } catch (Throwable $e) {
            throw Basis::kembar($e) ? new Galat(409, "Kode $data[kode] sudah dipakai", 'kode') : $e;
        }
    }
}
