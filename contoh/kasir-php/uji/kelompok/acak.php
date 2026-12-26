<?php
declare(strict_types=1);

use Kasir\Layanan\Jurnal;
use Kasir\Layanan\Laporan;

return ['uji' => [
    'ratusan kejadian acak tidak membuat satu angka pun selisih' => static function (Alas $a): void {
        $a->voucher($a->promo(['jenis' => 'persen', 'nilai' => 700, 'perlu_voucher' => true, 'min_belanja' => 20_000]), 'ACAK', ['kuota' => 15]);
        $a->promo(['jenis' => 'beli_gratis', 'beli' => 3, 'gratis' => 1, 'varian' => [$a->varian['sabun'], $a->varian['kopi']]]);
        $a->promo(['jenis' => 'persen', 'nilai' => 333, 'min_belanja' => 60_000, 'bisa_gabung' => true]);
        foreach ([['kasir1', 'PST1'], ['kasir2', 'PST2'], ['kasir3', 'BRT1']] as [$k, $m]) {
            $a->bukaShift($k, $m);
        }
        $x = new Acak($a, 2026);
        foreach (range(1, 10) as $i) {
            $x->jalan(45);
            $a->cocok(" sesudah " . $i * 45 . ' kejadian');
            $a->jam($i % 4 === 0 ? '+9 days' : '+3 hours'); // sesudah dua minggu ada struk yang tidak bisa diretur lagi, dan ada barang yang lewat masanya
        }
        foreach (['jual', 'retur', 'batal', 'kas', 'shift', 'beli', 'returBeli', 'hutang', 'kirim', 'terima', 'opname', 'sahkan', 'piutang', 'poin', 'harga'] as $k) {
            Alas::benar(($x->diterima[$k] ?? 0) > 0, "$k tidak pernah diterima");
        }
        $a->sebagai('pemilik');
        $l = $a->pakai(Laporan::class);
        $q = Alas::isi(['cabang_id' => 0, 'dari' => '2026-12-01', 'sampai' => '2027-11-30']);
        $r = $l->labaRugi($q);
        $j = $l->penjualan($q)['baris'];
        Alas::sama($r['laba_kotor'] + $a->saldo(Jurnal::SELISIH_STOK) + $a->saldo(Jurnal::BARANG_RUSAK), array_sum(array_column($j, 'laba')), 'laba di laporan penjualan dan di laba rugi');
        Alas::sama($r['laba_bersih'], $l->neraca(Alas::isi(['cabang_id' => 0]))['modal'][0]['jumlah'], 'laba bersih dan neraca');
    },
]];
