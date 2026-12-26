<?php
declare(strict_types=1);

use Kasir\Layanan\Hitung;
use Kasir\Layanan\Keranjang;
use Random\Engine\Mt19937;
use Random\Randomizer;

$hitung = static function (Alas $a, array $barang, array $lain = []): Keranjang {
    $a->t->pelaku ?? $a->sebagai('kasir1');
    return $a->pakai(Hitung::class)->keranjang(Alas::isi($a->keranjang($barang, $lain)));
};

return ['uji' => [
    'harga mengikuti jumlah, satuan, dan tingkat member' => static function (Alas $a) use ($hitung): void {
        $member = ['pelanggan_id' => $a->pelanggan['member']];
        foreach ([[['kopi' => 4], [], 40_000], [['kopi' => 5], [], 45_000], [['kopi.dus' => 1], [], 100_000], [['gula' => 2], [], 30_000], [['gula.gr' => 250], [], 4_000],
            [['kopi' => 1], $member, 9_500], [['gula' => 1], $member, 15_000]] as [$barang, $lain, $total]) {
            Alas::sama($total, $hitung($a, $barang, $lain)->total, json_encode($barang) . ($lain === [] ? '' : ' member'));
        }
        Alas::sama(45_000, $hitung($a, ['kopi' => 5], $member)->total, 'member yang membeli banyak tidak membayar lebih mahal dari harga umum');
        $k = $a->pakai(Hitung::class)->keranjang(Alas::isi(['barang' => [['id' => $a->jual['kopi'], 'jumlah' => 2], ['id' => $a->jual['kopi'], 'jumlah' => 3]]]));
        Alas::sama([1, 45_000], [count($k->baris), $k->total], 'barang yang sama digabung dulu, baru dicari harganya');
    },
    'pajak yang sudah termasuk dan yang ditambahkan' => static function (Alas $a) use ($hitung): void {
        $k = $hitung($a, ['kopi' => 1]);
        Alas::sama([10_000, 991], [$k->total, $k->pajak], 'kopi');
        $k = $hitung($a, ['sabun' => 1]);
        Alas::sama([5_000, 550, 5_550], [$k->subtotal, $k->pajak, $k->total], 'sabun');
        $k = $hitung($a, ['kopi' => 1, 'sabun' => 1, 'gula' => 1]);
        Alas::sama([30_550, 1_541], [$k->total, $k->pajak], 'campuran');
    },
    'promo barang: yang terbesar menang, yang bisa digabung dihitung dari sisanya' => static function (Alas $a) use ($hitung): void {
        $a->promo(['nama' => 'A', 'jenis' => 'persen', 'nilai' => 1000, 'kategori' => [$a->id['kat.makanan']]]);
        Alas::sama([1_000, 1_500], [$hitung($a, ['kopi' => 1])->potongan, $hitung($a, ['gula' => 1])->potongan], 'promo kategori induk mengenai anaknya');
        Alas::sama(0, $hitung($a, ['sabun' => 1])->potongan, 'kategori lain tidak kena');
        $a->promo(['nama' => 'B', 'jenis' => 'potongan', 'nilai' => 1500, 'varian' => [$a->varian['kopi']]]);
        Alas::sama(['B'], $hitung($a, ['kopi' => 1])->baris[0]['promo'], 'potongan 1.500 mengalahkan 10%');
        $a->promo(['nama' => 'C', 'jenis' => 'persen', 'nilai' => 1000, 'varian' => [$a->varian['kopi']], 'bisa_gabung' => true]);
        $k = $hitung($a, ['kopi' => 1]);
        Alas::sama([2_350, 7_650], [$k->potongan, $k->total], '1.500 lalu 10% dari 8.500');
    },
    'beli dua gratis satu menggratiskan yang termurah' => static function (Alas $a) use ($hitung): void {
        $a->promo(['jenis' => 'beli_gratis', 'beli' => 2, 'gratis' => 1, 'varian' => [$a->varian['kopi'], $a->varian['sabun']]]);
        Alas::sama(0, $hitung($a, ['kopi' => 2])->potongan, 'baru dua');
        $k = $hitung($a, ['kopi' => 2, 'sabun' => 1]);
        Alas::sama([5_000, 20_000], [$k->potongan, $k->total], 'yang gratis sabun, termasuk pajaknya');
        Alas::sama([18_000, 45_000], [($k = $hitung($a, ['kopi' => 7]))->potongan, $k->total], 'tujuh kopi, dua gratis');
    },
    'harga khusus' => static function (Alas $a) use ($hitung): void {
        $a->promo(['jenis' => 'harga_khusus', 'nilai' => 8000, 'varian' => [$a->varian['kopi']]]);
        $a->promo(['jenis' => 'harga_khusus', 'nilai' => 60_000, 'varian' => [$a->varian['kaos.m']]]);
        Alas::sama([4_000, 5_000], [$hitung($a, ['kopi' => 2])->potongan, $hitung($a, ['kopi' => 5])->potongan], 'selisih dari harga yang berlaku');
        Alas::sama(0, $hitung($a, ['kaos.m' => 1])->potongan, 'harga khusus yang lebih mahal tidak dipakai');
        Alas::tolak(400, 'harus menyebut barangnya', static fn() => $a->promo(['jenis' => 'harga_khusus', 'nilai' => 1]));
    },
    'promo belanja punya syarat, batas, dan dibagi rata ke barisnya' => static function (Alas $a) use ($hitung): void {
        $a->promo(['jenis' => 'persen', 'nilai' => 500, 'min_belanja' => 100_000]);
        Alas::sama([0, 5_000], [$hitung($a, ['kaos.m' => 1])->potongan, $hitung($a, ['kaos.m' => 2])->potongan], 'mulai 100.000');
        $k = $hitung($a, ['kaos.m' => 2, 'gula' => 1]);
        Alas::sama([5_000, 750], array_column($k->baris, 'potongan'), 'dibagi menurut nilainya');
        $a->promo(['jenis' => 'persen', 'nilai' => 2000, 'min_belanja' => 100_000, 'maks_potongan' => 6_000]);
        Alas::sama(6_000, $hitung($a, ['kaos.m' => 2])->potongan, '20% dibatasi 6.000 masih lebih besar dari 5%');
    },
    'promo hanya berlaku di hari, jam, tanggal, cabang, dan tingkatnya' => static function (Alas $a) use ($hitung): void {
        $dasar = ['jenis' => 'potongan', 'nilai' => 1000, 'varian' => [$a->varian['kopi']]];
        $coba = static function (array $syarat, bool $harap, string $apa, array $lain = []) use ($a, $dasar, $hitung): void {
            $id = $a->promo($syarat + $dasar);
            Alas::sama($harap ? 1000 : 0, $hitung($a, ['kopi' => 1], $lain)->potongan, $apa);
            $a->db->jalankan('UPDATE promo SET aktif = 0 WHERE id = ?', [$id]);
        };
        $coba(['hari' => 8], true, 'Kamis');
        $coba(['hari' => 127 - 8], false, 'semua hari selain Kamis');
        $coba(['jam_mulai' => '10:00', 'jam_selesai' => '12:00'], true, 'jam 10 sampai 12');
        $coba(['jam_mulai' => '10:01'], false, 'belum mulai');
        $coba(['jam_selesai' => '09:59'], false, 'sudah lewat');
        $coba(['mulai' => '2026-12-24', 'selesai' => '2026-12-24'], true, 'hanya hari ini');
        $coba(['mulai' => '2026-12-25'], false, 'mulai besok');
        $coba(['selesai' => '2026-12-23'], false, 'selesai kemarin');
        $coba(['cabang' => [$a->id['PST']]], true, 'cabang ini');
        $coba(['cabang' => [$a->id['BRT']]], false, 'cabang lain');
        $member = $a->db->nilai("SELECT id FROM tingkat_member WHERE nama = 'Member'");
        $coba(['tingkat' => [$member]], false, 'bukan member');
        $coba(['tingkat' => [$member]], true, 'member', ['pelanggan_id' => $a->pelanggan['member']]);
        Alas::tolak(400, 'sesudah tanggal mulai', static fn() => $a->promo(['mulai' => '2026-12-20', 'selesai' => '2026-12-19'] + $dasar));
    },
    'voucher' => static function (Alas $a) use ($hitung): void {
        $p = $a->promo(['nama' => 'Voucher', 'jenis' => 'potongan', 'nilai' => 10_000, 'min_belanja' => 50_000, 'perlu_voucher' => true]);
        $a->voucher($p, 'HEMAT');
        $a->voucher($p, 'BASI', ['kedaluwarsa' => '2026-12-23']);
        $a->voucher($p, 'MILIK', ['pelanggan_id' => $a->pelanggan['grosir']]);
        $a->voucher($p, 'HABIS');
        $a->db->jalankan("UPDATE voucher SET terpakai = kuota WHERE kode = 'HABIS'");
        Alas::sama([0, 10_000], [$hitung($a, ['kaos.m' => 1])->potongan, $hitung($a, ['kaos.m' => 1], ['voucher' => 'hemat'])->potongan], 'hanya dengan kodenya, huruf kecil boleh');
        Alas::sama(10_000, $hitung($a, ['kaos.m' => 1], ['voucher' => 'MILIK', 'pelanggan_id' => $a->pelanggan['grosir']])->potongan, 'pemiliknya');
        foreach (['ANEH' => 'tidak dikenal', 'BASI' => 'lewat masanya', 'HABIS' => 'sudah dipakai', 'MILIK' => 'milik pelanggan lain'] as $kode => $pesan) {
            Alas::tolak(400, $pesan, static fn() => $hitung($a, ['kaos.m' => 1], ['voucher' => $kode]));
        }
        Alas::tolak(400, 'minimal Rp50.000', static fn() => $hitung($a, ['kopi' => 1], ['voucher' => 'HEMAT']));
        $a->promo(['nama' => 'Lebih besar', 'jenis' => 'potongan', 'nilai' => 20_000, 'min_belanja' => 50_000]);
        Alas::tolak(400, 'tidak menambah potongan', static fn() => $hitung($a, ['kaos.m' => 1], ['voucher' => 'HEMAT']));
        Alas::tolak(409, 'sudah ada', static fn() => $a->voucher($p, 'HEMAT'));
        $a->voucher($p, 'BANYAK', ['jumlah' => 50]);
        Alas::sama(50, $a->db->nilai("SELECT COUNT(DISTINCT kode) FROM voucher WHERE kode LIKE 'BANYAK-%'"), 'lima puluh kode acak');
    },
    'potongan manual butuh izin dan tidak melebihi harganya' => static function (Alas $a) use ($hitung): void {
        $baris = ['kopi' => ['jumlah' => 1, 'potongan' => 1_000]];
        Alas::tolak(403, 'tidak punya izin', static fn() => $hitung($a, $baris));
        Alas::tolak(403, 'tidak punya izin', static fn() => $hitung($a, ['kopi' => 1], ['potongan' => 1]));
        $a->sebagai('manajer');
        Alas::sama(9_000, $hitung($a, $baris)->total, 'potongan baris');
        Alas::sama(7_000, $hitung($a, $baris, ['potongan' => 2_000])->total, 'ditambah potongan belanja');
        Alas::sama(0, $hitung($a, ['kopi' => 1], ['potongan' => 10_000])->total, 'boleh sampai gratis');
        Alas::tolak(400, 'lebih besar dari harganya', static fn() => $hitung($a, ['kopi' => ['jumlah' => 1, 'potongan' => 10_001]]));
        Alas::tolak(400, 'lebih besar dari total', static fn() => $hitung($a, ['kopi' => 1], ['potongan' => 10_001]));
    },
    'jumlah yang aneh ditolak' => static function (Alas $a): void {
        $a->sebagai('kasir1');
        foreach ([0, -1, 1.5, 'abc', '1e3', null, true, [], 100_001, PHP_INT_MAX] as $n) {
            Alas::tolak(400, 'jumlah harus angka bulat', static fn() => $a->pakai(Hitung::class)->keranjang(Alas::isi(['barang' => [['id' => $a->jual['kopi'], 'jumlah' => $n]]])));
        }
        Alas::tolak(400, 'barang harus berisi', static fn() => $a->pakai(Hitung::class)->keranjang(Alas::isi(['barang' => []])));
        Alas::tolak(400, 'barang harus berisi', static fn() => $a->pakai(Hitung::class)->keranjang(Alas::isi(['barang' => 'x'])));
        Alas::tolak(404, 'tidak dijual', static fn() => $a->pakai(Hitung::class)->keranjang(Alas::isi(['barang' => [['id' => 999_999, 'jumlah' => 1]]])));
        $a->db->jalankan('UPDATE produk SET aktif = 0 WHERE id = ?', [$a->produk['kopi']]);
        Alas::tolak(404, 'tidak dijual', static fn() => $a->pakai(Hitung::class)->keranjang(Alas::isi(['barang' => [['id' => $a->jual['kopi'], 'jumlah' => 1]]])));
    },
    'membagi rata tidak kehilangan satu rupiah pun' => static function (): void {
        Alas::sama([34, 33, 33], Hitung::bagiRata(100, [1, 1, 1]), '100 dibagi tiga');
        $r = new Randomizer(new Mt19937(11));
        for ($i = 0; $i < 3000; $i++) {
            $bobot = array_map(static fn() => $r->getInt(0, 100_000), range(1, $r->getInt(1, 12)));
            $semua = array_sum($bobot);
            $n = $r->getInt(0, $semua);
            $h = Hitung::bagiRata($n, $bobot);
            Alas::sama($semua === 0 ? 0 : $n, array_sum($h), 'jumlahnya tetap');
            foreach ($h as $j => $x) {
                Alas::benar($x >= 0 && $x <= $bobot[$j] && ($semua === 0 || abs($x - $n * $bobot[$j] / $semua) < 1), "bagian $j dari " . json_encode([$n, $bobot]));
            }
        }
    },
    'keranjang acak selalu cocok hitungannya' => static function (Alas $a) use ($hitung): void {
        $r = new Randomizer(new Mt19937(5));
        $a->sebagai('manajer');
        $barang = ['kopi', 'kopi.dus', 'gula', 'gula.gr', 'sabun', 'kaos.m', 'kaos.l', 'antar', 'paket'];
        for ($babak = 0; $babak < 12; $babak++) {
            $a->db->jalankan('UPDATE promo SET aktif = 0');
            for ($i = $r->getInt(0, 6); $i > 0; $i--) {
                $j = ['persen', 'potongan', 'harga_khusus', 'beli_gratis'][$r->getInt(0, 3)];
                $varian = $j === 'harga_khusus' || $r->getInt(0, 1) ? array_values(array_unique(array_map(static fn() => array_values($a->varian)[$r->getInt(0, count($a->varian) - 1)], [1, 2, 3]))) : [];
                $a->promo(['nama' => "$j$i", 'jenis' => $j, 'nilai' => $j === 'persen' ? $r->getInt(1, 9000) : $r->getInt(1, 20_000), 'beli' => $r->getInt(1, 3), 'gratis' => $r->getInt(1, 2), 'varian' => $varian,
                    'min_belanja' => $r->getInt(0, 1) * $r->getInt(0, 80_000), 'maks_potongan' => $r->getInt(0, 2) ? null : $r->getInt(1, 30_000), 'bisa_gabung' => (bool) $r->getInt(0, 1), 'prioritas' => $r->getInt(-5, 5)]);
            }
            for ($n = 0; $n < 40; $n++) {
                $isi = [];
                foreach (array_slice($r->shuffleArray($barang), 0, $r->getInt(1, 6)) as $b) {
                    $isi[$b] = $r->getInt(1, 9);
                }
                $k = $hitung($a, $isi, $r->getInt(0, 1) ? ['pelanggan_id' => $a->pelanggan['member']] : []);
                $saat = "babak $babak, " . json_encode($isi);
                $kolom = static fn(string $x): int => array_sum(array_column($k->baris, $x));
                Alas::sama([$kolom('bruto'), $kolom('potongan'), $kolom('pajak'), $kolom('total')], [$k->subtotal, $k->potongan, $k->pajak, $k->total], "jumlah baris, $saat");
                Alas::sama($k->potongan, array_sum(array_column($k->promo, 'potongan')), "jumlah promo, $saat");
                foreach ($k->baris as $b) {
                    $neto = $b['bruto'] - $b['potongan'];
                    Alas::benar($neto >= 0 && $b['potongan'] >= 0 && $b['pajak'] >= 0, "tidak ada yang minus, $saat");
                    Alas::sama($neto + ($b['pajak_termasuk'] ? 0 : $b['pajak']), $b['total'], "total $b[nama], $saat");
                    $tepat = $b['pajak_termasuk'] ? $neto - $neto * 10000 / (10000 + $b['pajak_bp']) : $neto * $b['pajak_bp'] / 10000;
                    Alas::benar(abs($b['pajak'] - $tepat) <= 0.5 + 1e-9, "pajak $b[nama], $saat");
                }
            }
        }
    },
]];
