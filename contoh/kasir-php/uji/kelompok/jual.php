<?php
declare(strict_types=1);

use Kasir\Layanan\Hitung;
use Kasir\Layanan\Jurnal;
use Kasir\Layanan\Mitra;
use Kasir\Layanan\Penjualan;
use Kasir\Layanan\Shift;

return ['uji' => [
    'penjualan tunai mengubah stok, laci, dan jurnal' => static function (Alas $a): void {
        $a->bukaShift();
        $p = $a->jual(['kopi' => 2, 'gula' => 1], ['tunai' => 50_000]);
        Alas::sama([35_000, 1_982, 50_000, 15_000], [$p['total'], $p['pajak'], $p['dibayar'], $p['kembali']], 'struk');
        Alas::sama([148, 9_000], [$a->stok('kopi'), $a->stok('gula')], 'stok, gula dalam gram');
        Alas::sama([235_000, -33_018, -1_982, 26_000, 1_764_000], array_map($a->saldo(...), [Jurnal::KAS_LACI, Jurnal::PENJUALAN, Jurnal::PPN_KELUARAN, Jurnal::HPP, Jurnal::PERSEDIAAN]), 'jurnal');
        Alas::benar(!isset($p['hpp']) && !isset($p['barang'][0]['hpp']), 'kasir tidak melihat modal barang');
        $a->sebagai('pemilik');
        Alas::sama(26_000, $a->pakai(Penjualan::class)->lihat($p['id'])['hpp'], 'pemilik melihatnya');
        $a->cocok();
    },
    'batch yang lebih cepat kedaluwarsa keluar lebih dulu' => static function (Alas $a): void {
        $a->bukaShift();
        $p = $a->jual(['kopi' => 55]);
        $a->sebagai('pemilik');
        Alas::sama([95, 50 * 7000 + 5 * 6000], [$a->stok('kopi'), $a->pakai(Penjualan::class)->lihat($p['id'])['hpp']], 'habiskan yang 7.000, lalu 5 dari yang 6.000');
        $a->cocok();
    },
    'barang yang lewat masanya tidak bisa dijual' => static function (Alas $a): void {
        $a->jam('2027-03-01 10:00:00');
        $a->bukaShift();
        $a->jual(['kopi' => 1]);
        Alas::sama(950_000 - 7_000, $a->nilaiStok('kopi'), 'hari terakhirnya masih boleh');
        $a->jam('2027-03-02 10:00:00');
        $a->jual(['kopi' => 1]);
        Alas::sama(950_000 - 13_000, $a->nilaiStok('kopi'), 'besoknya diambil dari batch lain');
        Alas::tolak(409, 'Stok kurang: Kopi Tubruk tinggal 99 PCS', static fn() => $a->jual(['kopi' => 100]));
        Alas::tolak(409, 'Gula Pasir tinggal 0 GR', static fn() => $a->jual(['gula' => 1]));
    },
    'pembulatan hanya untuk yang seluruhnya tunai' => static function (Alas $a): void {
        $a->bukaShift();
        $p = $a->jual(['sabun' => 1], ['tunai' => 5_600]);
        Alas::sama([5_600, 50], [$p['total'], $p['pembulatan']], 'naik ke 5.600');
        Alas::sama(5_550, $a->jual(['sabun' => 1], ['qris' => 5_550])['total'], 'QRIS persis');
        Alas::sama(5_550, $a->jual(['sabun' => 1], ['qris' => 3_000, 'tunai' => 2_550])['total'], 'campuran persis');
        Alas::sama(-50, $a->saldo(Jurnal::PEMBULATAN), 'dicatat sebagai pembulatan');
        $a->cocok();
    },
    'cara bayar campuran dan yang salah' => static function (Alas $a): void {
        $a->bukaShift();
        $p = $a->jual(['kopi' => 2, 'gula' => 1], ['qris' => 10_000, 'tunai' => 30_000]);
        Alas::sama(5_000, $p['kembali'], 'kembalian dari uang tunainya');
        Alas::sama([225_000, 10_000], [$a->saldo(Jurnal::KAS_LACI), $a->saldo(Jurnal::NONTUNAI)], 'laci dan QRIS');
        foreach ([[['tunai' => 9_900], 'kurang Rp100'], [[], 'kurang Rp10.000'], [['qris' => 10_001], 'lebih besar dari total'], [['pulsa' => 10_000], 'tidak dikenal'], [['tunai' => 0], 'jumlah harus angka bulat']] as [$bayar, $pesan]) {
            Alas::tolak(400, $pesan, static fn() => $a->jual(['kopi' => 1], $bayar));
        }
        Alas::tolak(400, 'dua kali', static fn() => $a->pakai(Penjualan::class)->jual(Alas::isi($a->keranjang(['kopi' => 1]) + ['kunci' => Alas::kunci(), 'bayar' => [['metode' => 'tunai', 'jumlah' => 5_000], ['metode' => 'tunai', 'jumlah' => 5_000]]])));
        $a->cocok();
    },
    'piutang punya batas dan jatuh tempo' => static function (Alas $a): void {
        $a->bukaShift();
        $m = ['pelanggan_id' => $a->pelanggan['member']];
        $p = $a->jual(['gula' => 2], ['piutang' => 30_000], $m);
        Alas::sama(['jumlah' => 30_000, 'sisa' => 30_000, 'jatuh_tempo' => '2027-01-23'], $p['piutang'], 'piutang di struk');
        Alas::sama(30_000, $a->saldo(Jurnal::PIUTANG, 'PST'), 'akun piutang');
        Alas::tolak(409, 'tinggal Rp70.000', static fn() => $a->jual(['kaos.m' => 2], ['piutang' => 100_000], $m));
        $a->jual(['kaos.m' => 2], ['piutang' => 70_000, 'tunai' => 30_000], $m);
        Alas::tolak(400, 'Pilih pelanggan dulu', static fn() => $a->jual(['kopi' => 1], ['piutang' => 10_000]));
        Alas::tolak(409, 'tinggal Rp0', static fn() => $a->jual(['kopi' => 1], ['piutang' => 10_000], ['pelanggan_id' => $a->pelanggan['umum']]));
        Alas::sama(['sisa' => 60_000], $a->pakai(Mitra::class)->bayarPiutang($a->pelanggan['member'], Alas::isi(['jumlah' => 40_000])), 'dibayar sebagian');
        Alas::sama([0, 60_000], $a->db->kolom('SELECT sisa FROM piutang ORDER BY id'), 'yang lebih dulu jatuh tempo lunas dulu');
        Alas::tolak(409, 'hanya Rp60.000', static fn() => $a->pakai(Mitra::class)->bayarPiutang($a->pelanggan['member'], Alas::isi(['jumlah' => 60_001])));
        $a->cocok();
    },
    'piutang yang dibayar di cabang lain' => static function (Alas $a): void {
        $a->bukaShift();
        $a->jual(['gula' => 2], ['piutang' => 30_000], ['pelanggan_id' => $a->pelanggan['member']]);
        $a->bukaShift('kasir3', 'BRT1');
        $a->pakai(Mitra::class)->bayarPiutang($a->pelanggan['member'], Alas::isi(['jumlah' => 30_000]));
        Alas::sama([0, 0, 30_000, -30_000], [$a->saldo(Jurnal::PIUTANG, 'PST'), $a->saldo(Jurnal::PIUTANG, 'BRT'), $a->saldo(Jurnal::ANTAR_CABANG, 'PST'), $a->saldo(Jurnal::ANTAR_CABANG, 'BRT')], 'piutang lunas di cabang asalnya');
        Alas::sama(230_000, $a->saldo(Jurnal::KAS_LACI, 'BRT'), 'uangnya ada di laci cabang ini');
        $a->cocok();
    },
    'poin didapat dan ditukar' => static function (Alas $a): void {
        $a->bukaShift();
        $m = ['pelanggan_id' => $a->pelanggan['member']];
        Alas::sama(7, $a->jual(['kaos.m' => 1], null, $m)['poin'], '50.000 = 5 poin, dikali 1,5');
        Alas::tolak(400, 'kelipatan Rp100', static fn() => $a->jual(['gula' => 1], ['poin' => 150, 'tunai' => 14_900], $m));
        Alas::tolak(409, 'tinggal 7', static fn() => $a->jual(['gula' => 1], ['poin' => 800, 'tunai' => 14_200], $m));
        $p = $a->jual(['gula' => 1], ['poin' => 700, 'tunai' => 14_300], $m);
        Alas::sama([1, 1], [$p['poin'], $p['saldo_poin']], 'dapat 1 dari 14.300 yang dibayar uang');
        Alas::sama(700, $a->saldo(Jurnal::BEBAN_POIN), 'beban poin');
        Alas::sama(['dapat', 'tukar', 'dapat'], $a->db->kolom('SELECT jenis FROM poin_mutasi ORDER BY id'), 'riwayat');
        $a->cocok();
    },
    'tombol bayar yang terkirim dua kali hanya menjual sekali' => static function (Alas $a): void {
        $a->bukaShift();
        $k = Alas::kunci();
        $p = $a->jual(['kopi' => 1], ['tunai' => 10_000], ['kunci' => $k]);
        $q = $a->jual(['kopi' => 1], ['tunai' => 10_000], ['kunci' => $k]);
        Alas::sama([$p['id'], $p['nomor'], 149], [$q['id'], $q['nomor'], $a->stok('kopi')], 'struk yang sama');
        Alas::tolak(400, 'Kunci keranjang', static fn() => $a->jual(['kopi' => 1], ['tunai' => 10_000], ['kunci' => 'abc']));
    },
    'paket mengurangi isinya, jasa tidak punya stok' => static function (Alas $a): void {
        $a->bukaShift();
        $p = $a->jual(['paket' => 2, 'antar' => 1, 'kopi' => 1], ['tunai' => 61_500]);
        Alas::sama([61_500, 0], [$p['total'], $p['kembali']], 'harga');
        Alas::sama([145, 38], [$a->stok('kopi'), $a->stok('sabun')], '2 paket berisi 4 kopi dan 2 sabun, ditambah 1 kopi');
        $a->sebagai('pemilik');
        $l = $a->pakai(Penjualan::class)->lihat($p['id']);
        Alas::sama([34_000, 0, 7_000], array_column($l['barang'], 'hpp'), 'modal tiap baris');
        Alas::sama(41_000, $l['hpp'], 'modal semuanya');
        $a->cocok();
    },
    'harga dari browser tidak dipercaya' => static function (Alas $a): void {
        $a->bukaShift();
        $p = $a->pakai(Penjualan::class)->jual(Alas::isi(['kunci' => Alas::kunci(), 'total' => 1, 'barang' => [['id' => $a->jual['kopi'], 'jumlah' => 1, 'harga' => 1, 'total' => 1, 'pajak' => 0]], 'bayar' => [['metode' => 'tunai', 'jumlah' => 10_000]]]));
        Alas::sama(10_000, $p['total'], 'harga asli');
    },
    'nomor struk urut per mesin dan per hari' => static function (Alas $a): void {
        $a->bukaShift();
        $n = [$a->jual(['kopi' => 1])['nomor'], $a->jual(['kopi' => 1])['nomor']];
        $a->bukaShift('kasir2', 'PST2');
        $n[] = $a->jual(['kopi' => 1])['nomor'];
        $a->sebagai('kasir1');
        $a->jam('2026-12-25 08:00:00');
        $n[] = $a->jual(['kopi' => 1])['nomor'];
        Alas::sama(['JL/PST1/261224/0001', 'JL/PST1/261224/0002', 'JL/PST2/261224/0001', 'JL/PST1/261225/0001'], $n, 'nomor');
        $a->cocok();
    },
    'keranjang yang ditahan bisa dilanjutkan kasir lain di cabang yang sama' => static function (Alas $a): void {
        $a->bukaShift();
        $p = $a->pakai(Penjualan::class);
        $p->tahan(Alas::isi($a->keranjang(['kopi' => 2], ['nama' => 'Meja 2'])));
        $l = $p->daftarTahan();
        Alas::sama(['Meja 2', 20_000, 2], [$l[0]['nama'], $l[0]['total'], $l[0]['isi']['barang'][0]['jumlah']], 'isi tahanan');
        Alas::sama(150, $a->stok('kopi'), 'stok belum berkurang');
        $a->sebagai('kasir3');
        Alas::sama([], $p->daftarTahan(), 'cabang lain tidak melihatnya');
        $a->bukaShift('kasir2', 'PST2');
        $a->jual(['kopi' => 2], null, ['tahan_id' => $l[0]['id']]);
        Alas::sama([], $p->daftarTahan(), 'hilang sesudah dibayar');
    },
    'tanpa shift tidak bisa berjualan' => static function (Alas $a): void {
        $a->sebagai('kasir1');
        Alas::tolak(409, 'Buka shift dulu', static fn() => $a->jual(['kopi' => 1]));
        $a->bukaShift();
        $a->pakai(Shift::class)->tutup(Alas::isi(['uang_hitung' => 200_000]));
        Alas::tolak(409, 'Buka shift dulu', static fn() => $a->jual(['kopi' => 1]));
    },
    'kasir cabang lain tidak bisa membuka struknya' => static function (Alas $a): void {
        $a->bukaShift();
        $k = Alas::kunci();
        $id = $a->jual(['kopi' => 1], null, ['kunci' => $k])['id'];
        $a->sebagai('kasir3');
        Alas::tolak(403, 'tidak punya akses', static fn() => $a->pakai(Penjualan::class)->lihat($id));
        Alas::tolak(403, 'tidak punya akses', static fn() => $a->jual(['kopi' => 1], ['tunai' => 10_000], ['kunci' => $k]));
        Alas::sama(0, $a->pakai(Penjualan::class)->daftar(Alas::isi())['jumlah'], 'daftarnya kosong');
    },
    'hitungan layar sama dengan yang disimpan' => static function (Alas $a): void {
        $a->promo(['jenis' => 'persen', 'nilai' => 730, 'min_belanja' => 20_000]);
        $a->bukaShift();
        $isi = $a->keranjang(['kopi' => 3, 'sabun' => 2, 'gula' => 1, 'paket' => 1]);
        $k = $a->pakai(Hitung::class)->keranjang(Alas::isi($isi))->untukLayar();
        $p = $a->pakai(Penjualan::class)->jual(Alas::isi($isi + ['kunci' => Alas::kunci(), 'bayar' => [['metode' => 'debit', 'jumlah' => $k['total']]]]));
        Alas::sama([$k['subtotal'], $k['potongan'], $k['pajak'], $k['total']], [$p['subtotal'], $p['potongan'], $p['pajak'], $p['total']], 'angka struk');
        Alas::sama(array_column($k['barang'], 'total'), array_column($p['barang'], 'total'), 'angka tiap baris');
        $a->cocok();
    },
]];
