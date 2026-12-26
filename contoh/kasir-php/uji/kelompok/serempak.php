<?php
declare(strict_types=1);

use Kasir\Layanan\Awal;
use Kasir\Layanan\Gudang;
use Kasir\Layanan\Jurnal;
use Kasir\Layanan\Mitra;
use Kasir\Layanan\Pembelian;
use Kasir\Layanan\Penjualan;
use Kasir\Layanan\Shift;

/** @var Regu|null $regu */
$regu = null;
$pasang = [];

/** Banyaknya jawaban menurut statusnya. @param list<list<array{0: int, 1: mixed}>> $h */
$jumlah = static function (array $h): array {
    $n = array_count_values(array_column(array_merge(...$h), 0));
    ksort($n);
    foreach (array_merge(...$h) as [$status, $isi]) {
        $status === 500 && throw new UjiGagal($isi);
    }
    return $n;
};
/** Semua pekerja melakukan hal yang sama. $langkah dipanggil untuk tiap pekerja. */
$semua = static function (callable $langkah, array $siapa = ['kasir1', 'kasir2', 'kasir1', 'kasir2', 'kasir1', 'kasir2']) use (&$regu): array {
    return $regu->serentak(array_map(static fn(string $s, int $i): array => [$s, $langkah($i)], $siapa, array_keys($siapa)));
};
$jual = static fn(Alas $a, array $barang, array $bayar, array $lain = []): array => [Penjualan::class, 'jual', [$a->keranjang($barang, $lain) + ['kunci' => Alas::kunci(), 'bayar' => array_map(static fn(string $m, int $n): array => ['metode' => $m, 'jumlah' => $n], array_keys($bayar), $bayar)]]];

return [
    'kembalikan' => false,
    'siapkan' => static function (Alas $a) use (&$regu, &$pasang): void {
        $regu = new Regu(6);
        $pasang = $regu->serentak(array_fill(0, 6, ['', [[Awal::class, 'pasang', [Alas::PEMASANGAN]]]]));
        $a->isiToko();
        $regu->serentak(array_fill(0, 6, ['', [[Alas::class, 'kenali', [$a->peta()]]]]));
    },
    'uji' => [
        'pemasangan yang ditekan bersamaan hanya jadi sekali' => static function (Alas $a) use (&$pasang, $jumlah): void {
            Alas::sama([200 => 1, 409 => 5], $jumlah($pasang), 'satu yang berhasil');
            Alas::sama(1, $a->db->nilai("SELECT COUNT(*) FROM pengguna WHERE nama_masuk = 'pemilik'"), 'satu pemilik');
        },
        'satu mesin tidak bisa dibuka dua kasir' => static function (Alas $a) use ($semua, $jumlah): void {
            $h = $semua(static fn(): array => [[Shift::class, 'buka', [['mesin_id' => $a->id['PST1'], 'modal' => 200_000]]]], ['kasir1', 'kasir2', 'manajer', 'kasir1', 'kasir2', 'manajer']);
            Alas::sama([200 => 1, 409 => 5], $jumlah($h), 'satu yang berhasil');
            $h = $semua(static fn(): array => [[Shift::class, 'tutup', [['uang_hitung' => 200_000]]]], ['kasir1', 'kasir2', 'manajer', 'kasir1', 'kasir2', 'manajer']);
            Alas::sama([200 => 1, 409 => 5], $jumlah($h), 'dan satu yang menutup');
            foreach ([['kasir1', 'PST1'], ['kasir2', 'PST2'], ['kasir3', 'BRT1']] as [$k, $m]) {
                $a->bukaShift($k, $m);
            }
            $a->cocok();
        },
        'barang terakhir tidak terjual dua kali' => static function (Alas $a) use ($semua, $jumlah, $jual): void {
            $h = $semua(static fn(): array => array_map(static fn() => $jual($a, ['kopi.dus' => 1], ['tunai' => 100_000]), range(1, 4)));
            Alas::sama([[200 => 12, 409 => 12], 6], [$jumlah($h), $a->stok('kopi')], '150 kopi hanya cukup untuk 12 dus');
            Alas::sama(12, count(array_unique(array_column(array_column(array_filter(array_merge(...$h), static fn(array $x): bool => $x[0] === 200), 1), 'nomor'))), 'nomor struknya berbeda semua');
            $a->cocok();
        },
        'tombol bayar yang terkirim enam kali hanya menjual sekali' => static function (Alas $a) use ($semua, $jumlah, $jual): void {
            $j = $jual($a, ['kopi' => 1], ['tunai' => 10_000]);
            $h = $semua(static fn(): array => [$j], array_fill(0, 6, 'kasir1'));
            Alas::sama([[200 => 6], 1, 5], [$jumlah($h), count(array_unique(array_column(array_column(array_merge(...$h), 1), 'id'))), $a->stok('kopi')], 'enam jawaban, satu struk');
            $a->cocok();
        },
        'voucher sekali pakai' => static function (Alas $a) use ($semua, $jumlah, $jual): void {
            $a->voucher($a->promo(['jenis' => 'potongan', 'nilai' => 5_000, 'min_belanja' => 10_000, 'perlu_voucher' => true]), 'CEPAT');
            Alas::sama(1, $jumlah($semua(static fn(): array => [$jual($a, ['gula' => 1], ['tunai' => 10_000], ['voucher' => 'CEPAT'])]))[200], 'satu yang kebagian');
            Alas::sama(1, $a->db->nilai("SELECT terpakai FROM voucher WHERE kode = 'CEPAT'"), 'terpakai');
        },
        'kuota promo tidak terlampaui' => static function (Alas $a) use ($semua, $jumlah, $jual): void {
            $p = $a->promo(['jenis' => 'potongan', 'nilai' => 1_000, 'varian' => [$a->varian['kaos.m']], 'kuota' => 3]);
            Alas::sama(3, $jumlah($semua(static fn(): array => [$jual($a, ['kaos.m' => 1], ['tunai' => 49_000])]))[200], 'tiga yang mendapat harga promo');
            Alas::sama([3, 3], [$a->db->nilai('SELECT terpakai FROM promo WHERE id = ?', [$p]), $a->db->nilai('SELECT COUNT(*) FROM penjualan_promo WHERE promo_id = ?', [$p])], 'terpakai');
        },
        'keranjang yang isinya bersilangan tidak saling mengunci' => static function (Alas $a) use ($semua, $jumlah, $jual): void {
            $a->beli('T-PST', [['kopi', 200, 6_500], ['gula', 60, 12_000], ['sabun', 200, 3_100], ['kaos.l', 60, 30_000]]);
            $barang = ['kopi', 'gula', 'sabun', 'kaos.l', 'paket'];
            $h = $semua(static fn(int $i): array => array_map(static function (int $n) use ($a, $jual, $barang, $i): array {
                $urut = [...array_slice($barang, ($i + $n) % 5), ...array_slice($barang, 0, ($i + $n) % 5)];
                return $jual($a, array_fill_keys($i % 2 === 0 ? $urut : array_reverse($urut), 1), ['qris' => 102_550]);
            }, range(0, 4)));
            Alas::sama([200 => 30], $jumlah($h), 'semuanya jadi');
            Alas::sama([5 + 200 - 90, 40 + 200 - 60], [$a->stok('kopi'), $a->stok('sabun')], 'stok');
            $a->cocok();
        },
        'batas piutang tidak terlampaui' => static function (Alas $a) use ($semua, $jumlah, $jual): void {
            $m = ['pelanggan_id' => $a->pelanggan['member']];
            Alas::sama([200 => 3, 409 => 3], $jumlah($semua(static fn(): array => [$jual($a, ['gula' => 2], ['piutang' => 30_000], $m)])), 'batasnya 100.000');
            Alas::sama(90_000, $a->saldo(Jurnal::PIUTANG), 'piutang');
        },
        'piutang tidak dibayar lebih dari sisanya' => static function (Alas $a) use ($semua, $jumlah): void {
            Alas::sama([200 => 3, 409 => 3], $jumlah($semua(static fn(): array => [[Mitra::class, 'bayarPiutang', [$a->pelanggan['member'], ['jumlah' => 25_000]]]])), '90.000 hanya cukup untuk tiga kali');
            Alas::sama(15_000, $a->saldo(Jurnal::PIUTANG), 'sisa piutang');
            $a->cocok();
        },
        'poin tidak ditukar dua kali' => static function (Alas $a) use ($semua, $jumlah, $jual): void {
            $a->sebagai('manajer');
            $a->pakai(Mitra::class)->ubahPoin($a->pelanggan['grosir'], Alas::isi(['jumlah' => 8, 'alasan' => 'uji']));
            Alas::sama([200 => 1, 409 => 5], $jumlah($semua(static fn(): array => [$jual($a, ['gula' => 1], ['poin' => 800, 'tunai' => 14_200], ['pelanggan_id' => $a->pelanggan['grosir']])])), 'delapan poin hanya sekali');
            $a->cocok();
        },
        'barang yang sama tidak diretur dua kali' => static function (Alas $a) use ($semua, $jumlah): void {
            $a->sebagai('kasir1');
            $p = $a->jual(['kaos.l' => 2]);
            Alas::sama([200 => 2, 409 => 4], $jumlah($semua(static fn(): array => [[Penjualan::class, 'retur', [$p['id'], ['alasan' => 'x', 'barang' => [['rinci_id' => $p['barang'][0]['id'], 'jumlah' => 1]]]]]])), 'dua buah, dua retur');
            $a->cocok();
        },
        'pesanan, transfer, dan hutang yang sama hanya diproses sekali' => static function (Alas $a) use ($semua, $jumlah): void {
            $petugas = array_fill(0, 6, 'gudang');
            $a->sebagai('gudang');
            $beli = $a->pakai(Pembelian::class);
            $id = $beli->buat(Alas::isi(['pemasok_id' => $a->pemasok, 'gudang_id' => $a->id['T-PST'], 'pesan' => true, 'barang' => [['id' => $a->jual['sabun'], 'jumlah' => 10, 'harga' => 3_000]]]));
            $r = $a->db->nilai('SELECT id FROM pembelian_rinci WHERE pembelian_id = ?', [$id]);
            Alas::sama([200 => 1, 409 => 5], $jumlah($semua(static fn(): array => [[Pembelian::class, 'terima', [$id, ['barang' => [['rinci_id' => $r, 'jumlah' => 10]]]]]], $petugas)), 'terima pesanan');
            $t = $a->pakai(Gudang::class)->kirim(Alas::isi(['dari_id' => $a->id['T-PST'], 'ke_id' => $a->id['G-PST'], 'barang' => [['varian_id' => $a->varian['sabun'], 'jumlah' => 7]]]));
            Alas::sama([200 => 1, 409 => 5], $jumlah($semua(static fn(): array => [[Gudang::class, 'terima', [$t, []]]], $petugas)), 'terima transfer');
            Alas::sama(7, $a->stok('sabun', 'G-PST'), 'stok tujuan');
            $h = $a->db->nilai('SELECT h.id FROM hutang h JOIN penerimaan p ON p.id = h.penerimaan_id WHERE p.pembelian_id = ?', [$id]);
            Alas::sama([200 => 1, 409 => 5], $jumlah($semua(static fn(): array => [[Pembelian::class, 'bayarHutang', [$h, ['jumlah' => 30_000]]]], array_fill(0, 6, 'manajer'))), 'bayar hutang');
            $a->cocok();
        },
        'laci yang ditutup di tengah retur dan pembayaran piutang' => static function (Alas $a) use ($semua, $jumlah): void {
            $a->sebagai('kasir2');
            $a->jual(['gula' => 4], ['piutang' => 60_000], ['pelanggan_id' => $a->pelanggan['member']]);
            for ($i = 0; $i < 6; $i++) { // siapa yang lebih dulu tergantung nasib, jadi diulang
                $a->sebagai('kasir1');
                $struk = [$a->jual(['sabun' => 1]), $a->jual(['sabun' => 2]), $a->jual(['gula' => 1])];
                $jumlah($semua(static fn(int $n): array => [match (true) {
                    $n === 3 => [Shift::class, 'tutup', [['uang_hitung' => 200_000]]],
                    $n > 3 => [Mitra::class, 'bayarPiutang', [$a->pelanggan['member'], ['jumlah' => 1_000]]],
                    default => [Penjualan::class, 'retur', [$struk[$n]['id'], ['alasan' => 'x', 'barang' => [['rinci_id' => $struk[$n]['barang'][0]['id'], 'jumlah' => 1]]]]],
                }], array_fill(0, 6, 'kasir1')));
                $a->cocok();
                $a->bukaShift();
            }
        },
        'membatalkan struk yang memakai voucher yang sama' => static function (Alas $a) use ($semua, $jumlah): void {
            $barang = ['kopi', 'gula', 'sabun', 'kaos.l', 'kaos.m', 'kopi']; // barangnya berbeda, jadi yang diperebutkan tinggal vouchernya
            $a->beli('T-PST', [['kopi', 40, 6_500], ['gula', 30, 12_000], ['sabun', 30, 3_100], ['kaos.l', 30, 30_000], ['kaos.m', 30, 30_000]]);
            $a->voucher($a->promo(['jenis' => 'potongan', 'nilai' => 500, 'perlu_voucher' => true]), 'RAMAI', ['kuota' => 30]);
            $a->sebagai('kasir1');
            $struk = array_map(static fn(string $b): array => array_map(static fn(): int => $a->jual([$b => 1], null, ['voucher' => 'RAMAI'])['id'], range(1, 5)), $barang);
            $h = $semua(static fn(int $i): array => array_map(static fn(int $id): array => [Penjualan::class, 'retur', [$id, ['alasan' => 'x'], true]], $struk[$i]), array_fill(0, 6, 'kasir1'));
            Alas::sama([[200 => 30], 0], [$jumlah($h), $a->db->nilai("SELECT terpakai FROM voucher WHERE kode = 'RAMAI'")], 'semuanya batal dan vouchernya utuh lagi');
            $a->cocok();
        },
        'transaksi yang bentrok diulang, galat lain tidak' => static function (Alas $a): void {
            $coba = static function (int $kode, int $gagal) use ($a): array {
                $n = 0;
                try {
                    $hasil = $a->db->transaksi(static function () use (&$n, $kode, $gagal): string {
                        if ($n++ < $gagal) {
                            $e = new PDOException('uji');
                            $e->errorInfo = ['HY000', $kode, 'uji'];
                            throw $e;
                        }
                        return 'jadi';
                    });
                } catch (PDOException) {
                    $hasil = 'gagal';
                }
                return [$hasil, $n];
            };
            Alas::sama([['jadi', 3], ['jadi', 3], ['jadi', 3], ['gagal', 5], ['gagal', 1]], [$coba(1205, 2), $coba(1213, 2), $coba(1020, 2), $coba(1213, 9), $coba(1062, 1)], 'hasil dan banyaknya percobaan');
        },
        'opname disahkan saat kasir berjualan' => static function (Alas $a) use ($semua, $jumlah, $jual): void {
            $a->sebagai('gudang');
            $awal = $a->stok('kopi');
            $o = $a->pakai(Gudang::class)->opname(Alas::isi(['gudang_id' => $a->id['T-PST'], 'barang' => [['varian_id' => $a->varian['kopi'], 'fisik' => $awal - 5], ['varian_id' => $a->varian['sabun'], 'fisik' => $a->stok('sabun') + 3]]]));
            $h = $semua(static fn(int $i): array => $i === 0 ? [[Gudang::class, 'sahkan', [$o, true]]] : array_map(static fn() => $jual($a, ['sabun' => 1, 'kopi' => 1], ['qris' => 15_550]), range(1, 3)), ['manajer', 'kasir1', 'kasir2', 'kasir1', 'kasir2', 'kasir1']);
            Alas::sama([[200 => 16], $awal - 5 - 15], [$jumlah($h), $a->stok('kopi')], 'selisihnya tetap 5');
            $a->cocok();
        },
        'enam orang mengerjakan hal acak bersamaan' => static function (Alas $a) use ($semua, $jumlah): void {
            $a->voucher($a->promo(['jenis' => 'persen', 'nilai' => 700, 'perlu_voucher' => true, 'min_belanja' => 20_000]), 'ACAK', ['kuota' => 10]);
            $benih = random_int(1, 1_000_000);
            $h = $semua(static fn(int $i): array => [[Acak::class, 'jalan', [$benih + $i, 70]]], array_fill(0, 6, ''));
            Alas::sama([200 => 6], $jumlah($h), "benih $benih");
            Alas::benar(array_sum(array_map(static fn(array $x): int => $x[0][1]['jual'] ?? 0, $h)) > 40, 'kebanyakan penjualan ditolak');
            $a->cocok(", benih $benih");
        },
    ],
];
