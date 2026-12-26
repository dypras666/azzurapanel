<?php
declare(strict_types=1);

use Kasir\Layanan\Jurnal;
use Kasir\Layanan\Shift;

return ['uji' => [
    'laci dihitung dari modal, tunai, kas masuk, dan kas keluar' => static function (Alas $a): void {
        $a->bukaShift();
        $a->jual(['kopi' => 1], ['tunai' => 20_000]);
        $a->jual(['kopi' => 1], ['qris' => 10_000]);
        $s = $a->pakai(Shift::class);
        $s->catatKas(Alas::isi(['jenis' => 'keluar', 'jumlah' => 15_000, 'ket' => 'Beli galon']));
        $s->catatKas(Alas::isi(['jenis' => 'masuk', 'jumlah' => 50_000, 'ket' => 'Tambah uang receh']));
        $h = $s->tutup(Alas::isi(['uang_hitung' => 244_000]));
        Alas::sama([245_000, 244_000], [$h['uang_sistem'], $h['uang_hitung']], 'seharusnya dan nyatanya');
        Alas::sama([0, 1_000, 15_000, -6_000], array_map($a->saldo(...), [Jurnal::KAS_LACI, Jurnal::SELISIH_KAS, Jurnal::BEBAN_LAIN, Jurnal::KAS_BESAR]), 'laci kosong, selisih 1.000');
        $a->cocok();
    },
    'uang lebih saat tutup' => static function (Alas $a): void {
        $a->bukaShift();
        $a->pakai(Shift::class)->tutup(Alas::isi(['uang_hitung' => 200_500, 'catatan' => 'lebih']));
        Alas::sama([-500, 0], [$a->saldo(Jurnal::SELISIH_KAS), $a->saldo(Jurnal::KAS_LACI)], 'selisih lebih');
        $a->cocok();
    },
    'satu mesin satu shift, satu kasir satu shift' => static function (Alas $a): void {
        $a->bukaShift();
        Alas::tolak(409, 'masih dipakai kasir lain', static fn() => $a->bukaShift('kasir2', 'PST1'));
        Alas::tolak(409, 'masih punya shift', static fn() => $a->bukaShift('kasir1', 'PST2'));
        Alas::tolak(404, 'tidak ada di cabang ini', static fn() => $a->bukaShift('kasir2', 'BRT1'));
        Alas::tolak(400, 'modal harus angka', static fn() => $a->bukaShift('kasir2', 'PST2', -1));
        Alas::sama(['PST1' => 'Kasir1', 'PST2' => null], array_column($a->pakai(Shift::class)->mesin(), 'dipakai', 'kode'), 'daftar mesin');
    },
    'uang keluar tidak bisa melebihi isi laci' => static function (Alas $a): void {
        $a->bukaShift();
        $keluar = static fn(int $n) => $a->pakai(Shift::class)->catatKas(Alas::isi(['jenis' => 'keluar', 'jumlah' => $n, 'ket' => 'x']));
        Alas::tolak(409, 'hanya Rp200.000', static fn() => $keluar(200_001));
        $keluar(200_000);
        Alas::tolak(409, 'hanya Rp0', static fn() => $keluar(1));
    },
    'kasir menghitung dulu, baru tahu angka seharusnya' => static function (Alas $a): void {
        $id = $a->bukaShift()['id'];
        $s = $a->pakai(Shift::class);
        Alas::benar(!array_key_exists('kas', $s->lihat($id)), 'kasir belum melihat angkanya');
        $a->sebagai('kasir2');
        Alas::tolak(403, 'tidak punya izin', static fn() => $s->lihat($id));
        Alas::sama(0, count($s->daftar()), 'shift orang lain tidak ada di daftarnya');
        $a->sebagai('manajer');
        Alas::sama([200_000, 1], [$s->lihat($id)['kas'], count($s->daftar())], 'manajer melihatnya');
        $a->sebagai('manajer', 'BRT');
        Alas::sama(0, count($s->daftar()), 'daftar hanya untuk cabang yang dibuka');
    },
    'pindah cabang saat shift masih terbuka' => static function (Alas $a): void {
        $a->bukaShift('manajer');
        $a->sebagai('manajer', 'BRT');
        Alas::tolak(409, 'masih terbuka di Pusat', static fn() => $a->jual(['kopi' => 1]));
        Alas::tolak(409, 'masih terbuka di Pusat', static fn() => $a->pakai(Shift::class)->tutup(Alas::isi(['uang_hitung' => 0])));
    },
]];
