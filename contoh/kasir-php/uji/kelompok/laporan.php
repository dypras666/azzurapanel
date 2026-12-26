<?php
declare(strict_types=1);

use Kasir\Layanan\Gudang;
use Kasir\Layanan\Jurnal;
use Kasir\Layanan\Laporan;
use Kasir\Layanan\Mitra;
use Kasir\Layanan\Penjualan;

/** Dua hari berjualan di dua cabang, dengan piutang, pembatalan, dan retur di hari berikutnya. */
$cerita = static function (Alas $a): void {
    $a->sebagai('gudang');
    $g = $a->pakai(Gudang::class);
    $g->terima($g->kirim(Alas::isi(['dari_id' => $a->id['T-PST'], 'ke_id' => $a->id['T-BRT'], 'barang' => [['varian_id' => $a->varian['kopi'], 'jumlah' => 10]]])), Alas::isi());
    $a->bukaShift();
    $p = $a->jual(['kopi' => 2, 'gula' => 1]);
    $a->jual(['kaos.m' => 1], ['piutang' => 50_000], ['pelanggan_id' => $a->pelanggan['member']]);
    $a->pakai(Penjualan::class)->retur($a->jual(['sabun' => 1])['id'], Alas::isi(['alasan' => 'salah pilih']), true);
    $a->jam('2026-12-25 11:00:00');
    $a->pakai(Penjualan::class)->retur($p['id'], Alas::isi(['alasan' => 'x', 'barang' => [['rinci_id' => $p['barang'][0]['id'], 'jumlah' => 1]]]));
    $a->jual(['paket' => 1]);
    $a->jual(['sabun' => 1]); // 5.550 dibayar tunai 5.600
    $a->bukaShift('kasir3', 'BRT1');
    $a->jual(['kopi' => 1]);
    $a->sebagai('pemilik');
};
$semua = ['cabang_id' => 0, 'dari' => '2026-12-01', 'sampai' => '2026-12-31'];

return ['uji' => [
    'penjualan per hari' => static function (Alas $a) use ($cerita, $semua): void {
        $cerita($a);
        $l = $a->pakai(Laporan::class)->penjualan(Alas::isi($semua))['baris'];
        Alas::sama(['2026-12-24', 2, 85_000, 0, 6_937, 22_063], array_values(array_diff_key($l[0], ['nama' => 1, 'jumlah' => 1])), 'hari pertama, yang batal tidak dihitung');
        Alas::sama(['2026-12-25', 3, 37_550, 10_000, 2_730, 4_820], array_values(array_diff_key($l[1], ['nama' => 1, 'jumlah' => 1])), 'hari kedua, retur dihitung di tanggalnya');
    },
    'semua pengelompokan berjumlah sama, dan sama dengan laba rugi' => static function (Alas $a) use ($cerita, $semua): void {
        $cerita($a);
        $l = $a->pakai(Laporan::class);
        foreach (['hari', 'jam', 'cabang', 'kasir', 'pelanggan', 'produk', 'varian', 'kategori', 'merek'] as $k) {
            $b = $l->penjualan(Alas::isi($semua + ['kelompok' => $k]))['baris'];
            Alas::sama([122_550, 10_000, 26_883], array_map(static fn(string $x): int => array_sum(array_column($b, $x)), ['omzet', 'retur', 'laba']), "per $k");
        }
        Alas::sama(122_600, array_sum(array_column($l->penjualan(Alas::isi($semua + ['kelompok' => 'metode']))['baris'], 'omzet')), 'per cara bayar, dengan pembulatannya');
        $r = $l->labaRugi(Alas::isi($semua));
        Alas::sama([102_883, 76_000, 26_883, 26_933], [$r['penjualan'], $r['hpp'], $r['laba_kotor'], $r['laba_bersih']], 'laba rugi');
    },
    'neraca seimbang di tiap cabang dan cocok dengan umur piutang serta hutang' => static function (Alas $a) use ($cerita): void {
        $cerita($a);
        $l = $a->pakai(Laporan::class);
        foreach ([0, $a->id['PST'], $a->id['BRT']] as $c) {
            $n = $l->neraca(Alas::isi(['cabang_id' => $c]));
            Alas::sama($n['jumlah_harta'], $n['jumlah_kewajiban'] + $n['jumlah_modal'], "neraca cabang $c");
            $akun = array_column([...$n['harta'], ...$n['kewajiban']], 'jumlah', 'kode');
            foreach ([['piutang', Jurnal::PIUTANG], ['hutang', Jurnal::HUTANG]] as [$jenis, $kode]) {
                Alas::sama($akun[$kode] ?? 0, array_sum(array_column($l->umur(Alas::isi(['cabang_id' => $c, 'jenis' => $jenis]))['baris'], 'sisa')), "$jenis cabang $c");
            }
        }
        Alas::sama($l->neraca(Alas::isi(['cabang_id' => 0]))['modal'][0]['jumlah'], 26_933, 'laba berjalan');
    },
    'umur piutang bergeser sesuai tanggalnya' => static function (Alas $a) use ($cerita): void {
        $cerita($a);
        foreach (['2027-01-23' => 'belum', '2027-01-24' => 'h30', '2027-02-22' => 'h30', '2027-02-23' => 'h60', '2027-03-24' => 'h60', '2027-03-25' => 'lebih'] as $hari => $kotak) {
            $a->jam("$hari 08:00:00");
            $b = $a->pakai(Laporan::class)->umur(Alas::isi())['baris'][0];
            Alas::sama([$kotak => 50_000], array_filter(array_intersect_key($b, ['belum' => 1, 'h30' => 1, 'h60' => 1, 'lebih' => 1])), $hari);
        }
    },
    'buku besar berakhir di saldo akunnya' => static function (Alas $a) use ($cerita, $semua): void {
        $cerita($a);
        foreach ([Jurnal::KAS_LACI, Jurnal::PERSEDIAAN, Jurnal::PPN_KELUARAN] as $kode) {
            $id = $a->db->nilai('SELECT id FROM akun WHERE kode = ?', [$kode]);
            $b = $a->pakai(Laporan::class)->bukuBesar(Alas::isi(['akun_id' => $id] + $semua))['baris'];
            Alas::sama($a->saldo($kode), end($b)['saldo'], $kode);
            $besok = $a->pakai(Laporan::class)->bukuBesar(Alas::isi(['akun_id' => $id, 'cabang_id' => 0, 'dari' => '2026-12-25', 'sampai' => '2026-12-31']));
            Alas::sama($a->saldo($kode), end($besok['baris'])['saldo'], "$kode dengan saldo awal");
        }
    },
    'kelas ABC' => static function (Alas $a) use ($cerita, $semua): void {
        $cerita($a);
        $r = $a->pakai(Laporan::class)->abc(Alas::isi($semua));
        Alas::sama(['A' => ['barang' => 3, 'omzet' => 102_000], 'B' => ['barang' => 1, 'omzet' => 15_000], 'C' => ['barang' => 1, 'omzet' => 5_550]], $r['kelas'], 'kelas');
        Alas::sama([50_000, 80_000, 102_000, 117_000, 122_550], array_column($r['baris'], 'kumulatif'), 'kumulatif');
    },
    'dasbor dan laporan mengikuti izin serta cabang' => static function (Alas $a) use ($cerita): void {
        $cerita($a);
        $l = $a->pakai(Laporan::class);
        $a->sebagai('kasir1');
        $d = $l->dasbor();
        Alas::sama(['transaksi' => 2, 'omzet' => 27_550], $d['hari_ini'], 'kasir melihat omzet cabangnya tanpa laba');
        Alas::sama(['transaksi' => 2, 'omzet' => 85_000], $d['kemarin'], 'kemarin sampai jam yang sama');
        Alas::benar(!isset($d['hutang']), 'dan tanpa hutang');
        $a->sebagai('kasir3');
        Alas::tolak(403, 'tidak punya akses', static fn() => $l->penjualan(Alas::isi(['cabang_id' => $a->id['PST']])));
        Alas::sama(10_000, array_sum(array_column($l->penjualan(Alas::isi(['cabang_id' => 0, 'dari' => '2026-12-01']))['baris'], 'omzet')), 'semua cabang berarti semua yang boleh');
        Alas::tolak(400, 'sebelum tanggal akhir', static fn() => $l->penjualan(Alas::isi(['dari' => '2026-12-31', 'sampai' => '2026-12-01'])));
    },
    'nilai persediaan dan barang yang mendekati kedaluwarsa' => static function (Alas $a): void {
        $a->sebagai('pemilik');
        Alas::sama(1_790_000, array_sum(array_column($a->pakai(Laporan::class)->persediaan(Alas::isi())['baris'], 'nilai')), 'nilai');
        Alas::sama([], $a->pakai(Laporan::class)->persediaan(Alas::isi())['kedaluwarsa'], 'belum ada yang dekat');
        $a->jam('2027-01-30 08:00:00');
        Alas::sama([30, 30], array_column($a->pakai(Laporan::class)->persediaan(Alas::isi())['kedaluwarsa'], 'hari'), 'kopi dan gula tinggal 30 hari');
    },
    'jurnal manual harus seimbang dan tidak menyentuh akun yang dijaga' => static function (Alas $a): void {
        $a->sebagai('akuntan');
        $j = $a->pakai(Jurnal::class);
        $tulis = static fn(array $b): int => $j->manual(Alas::isi(['ket' => 'uji', 'baris' => array_map(static fn(array $x): array => ['akun' => $x[0], 'debit' => $x[1], 'kredit' => $x[2]], $b)]));
        $tulis([[Jurnal::KAS_BESAR, 1_000_000, 0], [Jurnal::MODAL, 0, 1_000_000]]);
        Alas::sama([1_000_000, -1_000_000], [$a->saldo(Jurnal::KAS_BESAR), $a->saldo(Jurnal::MODAL)], 'setoran modal');
        Alas::tolak(400, 'debit dan kredit harus sama', static fn() => $tulis([[Jurnal::KAS_BESAR, 5, 0], [Jurnal::MODAL, 0, 4]]));
        foreach ([Jurnal::PERSEDIAAN, Jurnal::PIUTANG, Jurnal::HUTANG, Jurnal::KAS_LACI, Jurnal::ANTAR_CABANG] as $kode) {
            Alas::tolak(400, 'hanya berubah lewat transaksinya', static fn() => $tulis([[$kode, 5, 0], [Jurnal::MODAL, 0, 5]]));
        }
    },
]];
