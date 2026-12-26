<?php
declare(strict_types=1);

use Kasir\Layanan\Jurnal;
use Kasir\Layanan\Penjualan;
use Kasir\Layanan\Shift;

/** Retur beberapa baris struk: urutan baris ke jumlahnya, atau ke [jumlah, layak]. */
$retur = static fn(Alas $a, array $p, array $barang, bool $batal = false): array => $a->pakai(Penjualan::class)->retur($p['id'], Alas::isi(['alasan' => 'uji', 'barang' => array_map(
    static fn(int $i, int|array $n): array => ['rinci_id' => $p['barang'][$i]['id'], 'jumlah' => is_array($n) ? $n[0] : $n, 'layak' => is_array($n) ? $n[1] : true], array_keys($barang), $barang)]), $batal);

return ['uji' => [
    'retur satu per satu berakhir di uang dan modal yang sama persis' => static function (Alas $a) use ($retur): void {
        $a->bukaShift('manajer');
        $p = $a->jual(['kopi' => ['jumlah' => 3, 'potongan' => 1_000]]);
        Alas::sama(29_000, $p['total'], 'dibayar');
        $h = null;
        for ($i = 0; $i < 3; $i++) {
            $h = $retur($a, $p, [0 => 1]);
        }
        Alas::sama([9_667, 9_666, 9_667], array_column($h['retur'], 'total'), 'tiap retur');
        Alas::sama([150, 950_000, 200_000], [$a->stok('kopi'), $a->nilaiStok('kopi'), $a->saldo(Jurnal::KAS_LACI)], 'stok, nilainya, dan laci kembali seperti semula');
        Alas::sama([0, 0, 0], array_map($a->saldo(...), [Jurnal::PPN_KELUARAN, Jurnal::HPP, Jurnal::PEMBULATAN]), 'pajak dan modal habis');
        $a->cocok();
    },
    'pembulatan tunai ikut kembali saat semuanya diretur' => static function (Alas $a) use ($retur): void {
        $a->bukaShift();
        $p = $a->jual(['sabun' => 3]);
        Alas::sama(16_700, $p['total'], 'dibayar');
        $retur($a, $p, [0 => 2]);
        $h = $retur($a, $p, [0 => 1]);
        Alas::sama(16_700, array_sum(array_column($h['retur'], 'total')), 'jumlah retur');
        Alas::sama(0, $a->saldo(Jurnal::PEMBULATAN), 'akun pembulatan');
        $a->cocok();
    },
    'barang yang tidak layak jual tidak kembali ke stok' => static function (Alas $a) use ($retur): void {
        $a->bukaShift();
        $p = $a->jual(['kopi' => 2]);
        $retur($a, $p, [0 => [1, false]]);
        Alas::sama([148, 7_000, 7_000], [$a->stok('kopi'), $a->saldo(Jurnal::BARANG_RUSAK), $a->saldo(Jurnal::HPP)], 'satu dicatat rusak, satu tetap terjual');
        $a->cocok();
    },
    'retur yang tidak boleh' => static function (Alas $a) use ($retur): void {
        $a->bukaShift();
        $p = $a->jual(['kopi' => 2]);
        Alas::tolak(409, 'hanya bisa diretur 2 lagi', static fn() => $retur($a, $p, [0 => 3]));
        $dua = ['rinci_id' => $p['barang'][0]['id'], 'jumlah' => 1];
        Alas::tolak(400, 'dua kali', static fn() => $a->pakai(Penjualan::class)->retur($p['id'], Alas::isi(['alasan' => 'x', 'barang' => [$dua, $dua]])));
        Alas::tolak(404, 'tidak ada di struk ini', static fn() => $a->pakai(Penjualan::class)->retur($p['id'], Alas::isi(['alasan' => 'x', 'barang' => [['rinci_id' => 999_999, 'jumlah' => 1]]])));
        Alas::tolak(400, 'alasan wajib', static fn() => $a->pakai(Penjualan::class)->retur($p['id'], Alas::isi(['barang' => [$dua]])));
        Alas::tolak(404, 'Penjualan tidak ada', static fn() => $a->pakai(Penjualan::class)->retur(999_999, Alas::isi(['alasan' => 'x', 'barang' => [$dua]])));
        $a->jam('2027-01-07 10:00:00');
        $retur($a, $p, [0 => 1]);
        $a->jam('2027-01-08 10:00:00');
        Alas::tolak(409, 'lewat 14 hari', static fn() => $retur($a, $p, [0 => 1]));
    },
    'uang retur mengurangi piutang dulu, baru tunai' => static function (Alas $a) use ($retur): void {
        $a->bukaShift();
        $p = $a->jual(['gula' => 2], ['piutang' => 20_000, 'tunai' => 10_000], ['pelanggan_id' => $a->pelanggan['member']]);
        $h = $retur($a, $p, [0 => 1]);
        Alas::sama([15_000, 0, 5_000], [$h['retur'][0]['potong_piutang'], $h['retur'][0]['tunai'], $h['piutang']['sisa']], 'yang pertama');
        $h = $retur($a, $p, [0 => 1]);
        Alas::sama([5_000, 10_000, 0], [$h['retur'][1]['potong_piutang'], $h['retur'][1]['tunai'], $h['piutang']['sisa']], 'yang kedua');
        Alas::sama([0, 200_000], [$a->saldo(Jurnal::PIUTANG), $a->saldo(Jurnal::KAS_LACI)], 'akunnya');
        $a->cocok();
    },
    'poin ditarik dan yang ditukar dikembalikan' => static function (Alas $a) use ($retur): void {
        $a->bukaShift();
        $m = ['pelanggan_id' => $a->pelanggan['member']];
        $p = $a->jual(['kaos.m' => 1, 'kaos.l' => 1], null, $m);
        Alas::sama([15, 15], [$p['poin'], $p['saldo_poin']], 'dapat 15');
        Alas::sama(8, $retur($a, $p, [0 => 1])['saldo_poin'], 'separuh diretur, ditarik 7');
        $q = $a->jual(['gula' => 1], ['poin' => 800, 'tunai' => 14_200], $m);
        Alas::sama(1, $q['saldo_poin'], 'ditukar 8, dapat 1');
        $h = $retur($a, $q, [0 => 1]);
        Alas::sama([800, 14_200, 8], [$h['retur'][0]['nilai_poin'], $h['retur'][0]['tunai'], $h['saldo_poin']], 'poin kembali sebagai poin, uang sebagai uang');
        Alas::sama(0, $retur($a, $p, [1 => 1])['saldo_poin'], 'sisanya ditarik semua');
        Alas::sama(0, $a->saldo(Jurnal::BEBAN_POIN), 'beban poin');
        $a->cocok();
    },
    'pembatalan mengembalikan semuanya, termasuk voucher' => static function (Alas $a) use ($retur): void {
        $promo = $a->promo(['jenis' => 'potongan', 'nilai' => 5_000, 'min_belanja' => 20_000, 'perlu_voucher' => true, 'kuota' => 1]);
        $a->voucher($promo, 'SEKALI');
        $a->bukaShift();
        $p = $a->jual(['kopi' => 2, 'sabun' => 1], null, ['voucher' => 'SEKALI']);
        Alas::tolak(400, 'sudah dipakai', static fn() => $a->jual(['kopi' => 2], null, ['voucher' => 'SEKALI']));
        $h = $retur($a, $p, [], true);
        Alas::sama(['batal', 'batal'], [$h['status'], $h['retur'][0]['jenis']], 'status');
        Alas::sama([150, 40, 200_000, 0], [$a->stok('kopi'), $a->stok('sabun'), $a->saldo(Jurnal::KAS_LACI), $a->saldo(Jurnal::HPP)], 'stok dan uang');
        Alas::tolak(409, 'sudah dibatalkan', static fn() => $retur($a, $p, [], true));
        Alas::tolak(409, 'sudah dibatalkan', static fn() => $retur($a, $p, [0 => 1]));
        $a->jual(['kopi' => 2], null, ['voucher' => 'SEKALI']);
        $a->cocok();
    },
    'yang bisa dibatalkan hanya penjualan di shift ini yang belum diretur' => static function (Alas $a) use ($retur): void {
        $a->bukaShift();
        $p = $a->jual(['kopi' => 2]);
        $q = $a->jual(['kopi' => 2]);
        $retur($a, $p, [0 => 1]);
        Alas::tolak(409, 'Pakai retur', static fn() => $retur($a, $p, [], true));
        $a->bukaShift('kasir2', 'PST2');
        Alas::tolak(409, 'Pakai retur', static fn() => $retur($a, $q, [], true));
        $retur($a, $q, [0 => 2]);
        Alas::sama([230_000, 180_000], $a->db->kolom('SELECT CAST(' . Shift::KAS . ' AS SIGNED) FROM shift s ORDER BY s.id'), 'uang retur keluar dari laci yang melayani');
        $a->cocok();
    },
    'retur paket mengembalikan isinya ke batch asal' => static function (Alas $a) use ($retur): void {
        $a->bukaShift();
        $a->jual(['kopi' => 47]);
        $p = $a->jual(['paket' => 3]);
        Alas::sama(50 * 7000 + 3 * 6000, 950_000 - $a->nilaiStok('kopi'), 'paketnya memakai dua batch kopi');
        $retur($a, $p, [0 => 1]);
        $retur($a, $p, [0 => 2]);
        Alas::sama([103, 40, 950_000 - 47 * 7000, 120_000], [$a->stok('kopi'), $a->stok('sabun'), $a->nilaiStok('kopi'), $a->nilaiStok('sabun')], 'stok dan nilainya');
        Alas::sama([3, 100], $a->db->kolom('SELECT sisa FROM stok_batch WHERE varian_id = ? ORDER BY kedaluwarsa', [$a->varian['kopi']]), 'batch asalnya');
        $a->cocok();
    },
    'retur harus di cabang tempat membeli' => static function (Alas $a) use ($retur): void {
        $a->bukaShift();
        $p = $a->jual(['kopi' => 1]);
        $a->bukaShift('kasir3', 'BRT1');
        Alas::tolak(403, 'tidak punya akses', static fn() => $retur($a, $p, [0 => 1]));
        $a->sebagai('manajer', 'BRT');
        $a->db->jalankan('UPDATE shift SET pengguna_buka = NULL, mesin_buka = NULL WHERE mesin_id = ?', [$a->id['BRT1']]);
        $a->pakai(Shift::class)->buka(Alas::isi(['mesin_id' => $a->id['BRT1'], 'modal' => 0]));
        Alas::tolak(409, 'di cabang tempat barang dibeli', static fn() => $retur($a, $p, [0 => 1]));
    },
]];
