<?php
declare(strict_types=1);

use Kasir\Layanan\Jurnal;
use Kasir\Layanan\Pembelian;
use Kasir\Layanan\Penjualan;

$pesan = static function (Alas $a, array $barang, bool $kirim = true): array {
    $a->sebagai('gudang');
    $p = $a->pakai(Pembelian::class);
    $id = $p->buat(Alas::isi(['pemasok_id' => $a->pemasok, 'gudang_id' => $a->id['T-PST'], 'pesan' => $kirim, 'barang' => array_map(static fn(array $b): array => ['id' => $a->jual[$b[0]], 'jumlah' => $b[1], 'harga' => $b[2], 'pajak_bp' => $b[3] ?? 0], $barang)]));
    return [$id, $a->db->kolom('SELECT id FROM pembelian_rinci WHERE pembelian_id = ? ORDER BY id', [$id])];
};
$terima = static fn(Alas $a, int $id, array $barang): int => $a->pakai(Pembelian::class)->terima($id, Alas::isi(['barang' => array_map(static fn(int $r, int $n): array => ['rinci_id' => $r, 'jumlah' => $n], array_keys($barang), $barang)]));
$status = static fn(Alas $a, int $id): string => $a->db->nilai('SELECT status FROM pembelian WHERE id = ?', [$id]);

return ['uji' => [
    'pesanan dari draf sampai selesai, diterima bertahap' => static function (Alas $a) use ($pesan, $terima, $status): void {
        [$id, [$r]] = $pesan($a, [['kopi.dus', 2, 72_000, 1100]], false);
        $p = $a->pakai(Pembelian::class);
        Alas::sama(['draf', 159_840], [$status($a, $id), $a->db->nilai('SELECT total FROM pembelian WHERE id = ?', [$id])], 'draf, 2 x 79.920');
        Alas::tolak(409, 'masih draf', static fn() => $terima($a, $id, [$r => 1]));
        $p->ubahStatus($id, 'dipesan');
        $terima($a, $id, [$r => 1]);
        Alas::sama(['sebagian', 162], [$status($a, $id), $a->stok('kopi')], 'satu dus berisi 12');
        Alas::tolak(409, 'sudah sebagian', static fn() => $p->ubahStatus($id, 'batal'));
        Alas::tolak(409, 'tinggal 1 yang belum', static fn() => $terima($a, $id, [$r => 2]));
        $terima($a, $id, [$r => 1]);
        Alas::sama('selesai', $status($a, $id), 'lengkap');
        Alas::tolak(409, 'sudah selesai', static fn() => $terima($a, $id, [$r => 1]));
        Alas::sama([950_000 + 144_000, 15_840, 6_000], [$a->nilaiStok('kopi'), $a->saldo(Jurnal::PPN_MASUKAN), $a->db->nilai('SELECT harga_terakhir FROM pemasok_varian WHERE varian_id = ?', [$a->varian['kopi']])], 'nilai tanpa pajak, pajak masukan, harga per buah');
        Alas::sama([79_920, 79_920], $a->db->kolom('SELECT jumlah FROM hutang ORDER BY id DESC LIMIT 2'), 'dua hutang');
        $a->cocok();
    },
    'pesanan yang belum dikirim bisa dibatalkan' => static function (Alas $a) use ($pesan, $terima): void {
        [$id, [$r]] = $pesan($a, [['kopi', 5, 6_000]]);
        $a->pakai(Pembelian::class)->ubahStatus($id, 'batal');
        Alas::tolak(409, 'sudah batal', static fn() => $terima($a, $id, [$r => 1]));
        Alas::tolak(409, 'sudah batal', static fn() => $a->pakai(Pembelian::class)->ubahStatus($id, 'dipesan'));
    },
    'pesanan yang tidak sah' => static function (Alas $a) use ($pesan): void {
        Alas::tolak(400, 'dua kali', static fn() => $pesan($a, [['kopi', 1, 1], ['kopi', 2, 1]]));
        Alas::tolak(400, 'harga harus angka', static fn() => $pesan($a, [['kopi', 1, -1]]));
        $a->sebagai('kasir3');
        Alas::tolak(403, 'tidak punya akses', static fn() => $a->pakai(Pembelian::class)->buat(Alas::isi(['pemasok_id' => $a->pemasok, 'gudang_id' => $a->id['T-PST'], 'barang' => [['id' => $a->jual['kopi'], 'jumlah' => 1, 'harga' => 1]]])));
    },
    'retur ke pemasok mengurangi hutang, lalu menjadi klaim' => static function (Alas $a) use ($pesan, $terima): void {
        [$id, [$r]] = $pesan($a, [['kopi.dus', 2, 72_000, 1100]]);
        $t = $terima($a, $id, [$r => 2]);
        $p = $a->pakai(Pembelian::class);
        $baris = $a->db->nilai('SELECT id FROM penerimaan_rinci WHERE penerimaan_id = ?', [$t]);
        $retur = static fn(int $n): int => $p->retur($t, Alas::isi(['alasan' => 'rusak', 'barang' => [['rinci_id' => $baris, 'jumlah' => $n]]]));
        $retur(10);
        $h = $a->db->baris('SELECT id, sisa FROM hutang WHERE penerimaan_id = ?', [$t]);
        Alas::sama([93_240, 164], [$h['sisa'], $a->stok('kopi')], '10 buah senilai 60.000 dan pajaknya 6.600');
        $a->sebagai('manajer');
        Alas::sama(['sisa' => 0], $p->bayarHutang($h['id'], Alas::isi(['jumlah' => 93_240])), 'dilunasi');
        $retur(5);
        Alas::sama([33_300, 9_240 - 3_300], [$a->saldo(Jurnal::KLAIM_PEMASOK), $a->saldo(Jurnal::PPN_MASUKAN)], 'jadi klaim');
        Alas::tolak(409, 'tinggal 9', static fn() => $retur(10));
        $a->cocok();
    },
    'yang sudah terjual tidak bisa diretur ke pemasok' => static function (Alas $a): void {
        $t = $a->beli('T-BRT', [['kopi', 5, 6_000]]);
        $a->bukaShift('kasir3', 'BRT1');
        $a->jual(['kopi' => 4]);
        $a->sebagai('manajer', 'BRT');
        $baris = $a->db->nilai('SELECT id FROM penerimaan_rinci WHERE penerimaan_id = ?', [$t]);
        Alas::tolak(409, 'tinggal 1', static fn() => $a->pakai(Pembelian::class)->retur($t, Alas::isi(['alasan' => 'x', 'barang' => [['rinci_id' => $baris, 'jumlah' => 2]]])));
    },
    'membayar hutang dari bank dan kas besar' => static function (Alas $a): void {
        $t = $a->beli('T-PST', [['sabun', 10, 3_000]]);
        $id = $a->db->nilai('SELECT id FROM hutang WHERE penerimaan_id = ?', [$t]);
        $a->sebagai('akuntan');
        $p = $a->pakai(Pembelian::class);
        Alas::sama(['sisa' => 20_000], $p->bayarHutang($id, Alas::isi(['jumlah' => 10_000])), 'sebagian');
        Alas::tolak(409, 'hanya Rp20.000', static fn() => $p->bayarHutang($id, Alas::isi(['jumlah' => 20_001])));
        $p->bayarHutang($id, Alas::isi(['jumlah' => 20_000, 'akun' => Jurnal::KAS_BESAR]));
        Alas::sama([-10_000, -20_000], [$a->saldo(Jurnal::BANK), $a->saldo(Jurnal::KAS_BESAR)], 'sumber uangnya');
        Alas::tolak(400, 'akun harus salah satu', static fn() => $p->bayarHutang($id, Alas::isi(['jumlah' => 1, 'akun' => Jurnal::KAS_LACI])));
        $a->cocok();
    },
    'barang bonus tanpa harga' => static function (Alas $a): void {
        $n = $a->db->nilai('SELECT COUNT(*) FROM hutang');
        $a->beli('T-BRT', [['kopi', 5, 0]]);
        Alas::sama($n, $a->db->nilai('SELECT COUNT(*) FROM hutang'), 'tidak ada hutang');
        $a->bukaShift('kasir3', 'BRT1');
        $p = $a->jual(['kopi' => 2]);
        $a->sebagai('pemilik', 'BRT');
        Alas::sama(0, $a->pakai(Penjualan::class)->lihat($p['id'])['hpp'], 'modalnya nol');
        $a->cocok();
    },
    'harga beli yang tidak habis dibagi tidak meninggalkan sisa nilai' => static function (Alas $a): void {
        $a->beli('T-BRT', [['kopi.dus', 1, 100_001]]);
        $a->bukaShift('kasir3', 'BRT1');
        for ($i = 0; $i < 12; $i++) {
            $a->jual(['kopi' => 1]);
        }
        Alas::sama([0, 0, 100_001], [$a->stok('kopi', 'T-BRT'), $a->nilaiStok('kopi', 'T-BRT'), $a->saldo(Jurnal::HPP, 'BRT')], '12 penjualan menghabiskan nilainya persis');
        $a->cocok();
    },
]];
