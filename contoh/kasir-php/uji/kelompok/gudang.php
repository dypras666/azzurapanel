<?php
declare(strict_types=1);

use Kasir\Layanan\Gudang;
use Kasir\Layanan\Jurnal;
use Kasir\Layanan\Laporan;
use Kasir\Layanan\Sistem;

$kirim = static function (Alas $a, string $dari, string $ke, array $barang): int {
    return $a->pakai(Gudang::class)->kirim(Alas::isi(['dari_id' => $a->id[$dari], 'ke_id' => $a->id[$ke], 'barang' => array_map(static fn(string $v, int $n): array => ['varian_id' => $a->varian[$v], 'jumlah' => $n], array_keys($barang), $barang)]));
};
$terima = static function (Alas $a, int $id, array $barang = []): void {
    $a->pakai(Gudang::class)->terima($id, Alas::isi(['barang' => array_map(static fn(string $v, int $n): array => ['varian_id' => $a->varian[$v], 'diterima' => $n], array_keys($barang), $barang)]));
};
$opname = static fn(Alas $a, array $fisik): int => $a->pakai(Gudang::class)->opname(Alas::isi(['gudang_id' => $a->id['T-PST'], 'barang' => array_map(static fn(string $v, int $n): array => ['varian_id' => $a->varian[$v], 'fisik' => $n], array_keys($fisik), $fisik)]));

return ['uji' => [
    'transfer membawa batch, kedaluwarsa, dan nilainya' => static function (Alas $a) use ($kirim, $terima): void {
        $a->sebagai('gudang');
        $id = $kirim($a, 'T-PST', 'G-PST', ['kopi' => 60]);
        Alas::sama([90, 0, 410_000], [$a->stok('kopi'), $a->stok('kopi', 'G-PST'), $a->saldo(Jurnal::DALAM_PERJALANAN)], 'sedang di jalan');
        $a->cocok(' di jalan');
        $terima($a, $id);
        Alas::sama([60, 410_000, 0, 1_790_000], [$a->stok('kopi', 'G-PST'), $a->nilaiStok('kopi', 'G-PST'), $a->saldo(Jurnal::DALAM_PERJALANAN), $a->saldo(Jurnal::PERSEDIAAN)], 'sudah sampai');
        Alas::sama([['2027-03-01', 50], ['2027-07-01', 10]], array_map(array_values(...), $a->db->semua('SELECT kedaluwarsa, sisa FROM stok_batch WHERE gudang_id = ? ORDER BY kedaluwarsa', [$a->id['G-PST']])), 'batchnya');
        Alas::sama(0, $a->saldo(Jurnal::ANTAR_CABANG), 'masih di cabang yang sama');
        $a->cocok();
    },
    'transfer antar cabang menjaga neraca tiap cabang' => static function (Alas $a) use ($kirim, $terima): void {
        $a->sebagai('gudang');
        $terima($a, $kirim($a, 'T-PST', 'T-BRT', ['kopi' => 10]));
        Alas::sama([1_720_000, 70_000, 70_000, -70_000], [$a->saldo(Jurnal::PERSEDIAAN, 'PST'), $a->saldo(Jurnal::PERSEDIAAN, 'BRT'), $a->saldo(Jurnal::ANTAR_CABANG, 'PST'), $a->saldo(Jurnal::ANTAR_CABANG, 'BRT')], 'nilai pindah, tagihan antar cabang');
        $a->sebagai('akuntan');
        foreach (['PST', 'BRT'] as $c) {
            $n = $a->pakai(Laporan::class)->neraca(Alas::isi(['cabang_id' => $a->id[$c]]));
            Alas::sama($n['jumlah_harta'], $n['jumlah_kewajiban'] + $n['jumlah_modal'], "neraca $c");
        }
        $a->cocok();
    },
    'kiriman yang kurang dicatat sebagai selisih penerima' => static function (Alas $a) use ($kirim, $terima): void {
        $a->sebagai('gudang');
        $id = $kirim($a, 'T-PST', 'T-BRT', ['kopi' => 10, 'sabun' => 5]);
        $terima($a, $id, ['kopi' => 8]);
        Alas::sama([8, 5, 14_000], [$a->stok('kopi', 'T-BRT'), $a->stok('sabun', 'T-BRT'), $a->saldo(Jurnal::SELISIH_STOK, 'BRT')], 'dua kopi hilang');
        Alas::tolak(409, 'sudah diterima', static fn() => $terima($a, $id));
        $a->cocok();
    },
    'transfer yang tidak sah' => static function (Alas $a) use ($kirim, $terima): void {
        $a->sebagai('gudang');
        Alas::tolak(409, 'Stok kurang', static fn() => $kirim($a, 'T-PST', 'G-PST', ['kopi' => 151]));
        Alas::tolak(400, 'tidak boleh sama', static fn() => $kirim($a, 'T-PST', 'T-PST', ['kopi' => 1]));
        $id = $kirim($a, 'T-PST', 'T-BRT', ['kopi' => 5]);
        Alas::tolak(400, 'lebih banyak dari yang dikirim', static fn() => $terima($a, $id, ['kopi' => 6]));
        $a->sebagai('kasir1');
        Alas::tolak(403, 'tidak punya akses', static fn() => $terima($a, $id));
        Alas::tolak(403, 'tidak punya akses', static fn() => $kirim($a, 'T-BRT', 'T-PST', ['kopi' => 1]));
    },
    'opname memakai selisih saat menghitung, bukan saat mengesahkan' => static function (Alas $a) use ($opname): void {
        $a->sebagai('gudang');
        $id = $opname($a, ['kopi' => 148, 'sabun' => 42, 'kaos.m' => 10]);
        $a->bukaShift();
        $a->jual(['kopi' => 3]);
        $a->sebagai('manajer');
        $a->pakai(Gudang::class)->sahkan($id, true);
        Alas::sama([145, 42, 10], [$a->stok('kopi'), $a->stok('sabun'), $a->stok('kaos.m')], '150 - 3 terjual - 2 hilang');
        Alas::sama(14_000 - 6_000, $a->saldo(Jurnal::SELISIH_STOK), 'hilang 2 kopi, lebih 2 sabun');
        Alas::tolak(409, 'sudah selesai', static fn() => $a->pakai(Gudang::class)->sahkan($id, true));
        $a->cocok();
    },
    'opname yang dibatalkan tidak mengubah apa pun' => static function (Alas $a) use ($opname): void {
        $a->sebagai('manajer');
        $id = $opname($a, ['kopi' => 0]);
        $a->pakai(Gudang::class)->sahkan($id, false);
        Alas::sama([150, 0], [$a->stok('kopi'), $a->saldo(Jurnal::SELISIH_STOK)], 'stok tetap');
        Alas::tolak(400, 'dua kali', static fn() => $a->pakai(Gudang::class)->opname(Alas::isi(['gudang_id' => $a->id['T-PST'], 'barang' => [['varian_id' => $a->varian['kopi'], 'fisik' => 1], ['varian_id' => $a->varian['kopi'], 'fisik' => 2]]])));
    },
    'opname barang yang belum pernah ada di gudang' => static function (Alas $a): void {
        $a->sebagai('manajer', 'BRT');
        $id = $a->pakai(Gudang::class)->opname(Alas::isi(['gudang_id' => $a->id['T-BRT'], 'barang' => [['varian_id' => $a->varian['kopi'], 'fisik' => 3]]]));
        $a->pakai(Gudang::class)->sahkan($id, true);
        Alas::sama([3, 21_000], [$a->stok('kopi', 'T-BRT'), $a->nilaiStok('kopi', 'T-BRT')], 'dinilai dengan harga beli terakhir');
        $a->cocok();
    },
    'kartu stok sama dengan saldonya' => static function (Alas $a) use ($kirim, $terima): void {
        $a->bukaShift();
        $a->jual(['kopi' => 3]);
        $a->sebagai('gudang');
        $terima($a, $kirim($a, 'T-PST', 'T-BRT', ['kopi' => 60]));
        $k = $a->pakai(Gudang::class)->kartu($a->varian['kopi'], Alas::isi(['gudang_id' => $a->id['T-PST']]));
        $m = $a->db->semua('SELECT jumlah, saldo FROM stok_mutasi WHERE gudang_id = ? AND varian_id = ? ORDER BY id', [$a->id['T-PST'], $a->varian['kopi']]);
        $saldo = 0;
        foreach ($m as $x) {
            $saldo += $x['jumlah'];
            Alas::sama($saldo, $x['saldo'], 'saldo berjalan');
        }
        Alas::sama([87, 87], [$saldo, $a->stok('kopi')], 'saldo akhir');
        Alas::benar(json_encode($k) !== false, 'kartu terbaca');
    },
    'gudang dan mesin yang sudah dipakai tidak bisa pindah cabang' => static function (Alas $a): void {
        $a->bukaShift();
        $a->sebagai('pemilik');
        $s = $a->pakai(Sistem::class);
        $gudang = static fn(string $c): array => ['cabang_id' => $a->id[$c], 'kode' => 'T-PST', 'nama' => 'Toko Pusat Baru'];
        Alas::tolak(409, 'tidak bisa dipindah ke cabang lain', static fn() => $s->simpanGudang($a->id['T-PST'], Alas::isi($gudang('BRT'))));
        $s->simpanGudang($a->id['T-PST'], Alas::isi($gudang('PST')));
        Alas::tolak(409, 'tidak bisa dipindah ke cabang lain', static fn() => $s->simpanMesin($a->id['PST1'], Alas::isi(['gudang_id' => $a->id['T-BRT'], 'kode' => 'PST1', 'nama' => 'x'])));
        $s->simpanMesin($a->id['PST1'], Alas::isi(['gudang_id' => $a->id['G-PST'], 'kode' => 'PST1', 'nama' => 'Kasir gudang']));
    },
]];
