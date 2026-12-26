<?php
declare(strict_types=1);

use Kasir\Layanan\Katalog;

/** Isi formulir produk seperti yang dikirim layar. @return array<string, mixed> */
$formulir = static function (Alas $a, string $kode): array {
    $p = $a->pakai(Katalog::class)->lihat($a->produk[$kode]);
    foreach ($p['varian'] as &$v) {
        $v['atribut'] = array_column($v['atribut'], 'nilai_id');
        foreach ($v['satuan'] as &$s) {
            $s['barcode'] = array_map(static fn(string $k): array => ['kode' => $k], $s['barcode']);
        }
        unset($s);
    }
    return $p;
};
$simpan = static fn(Alas $a, ?string $kode, array $isi): int => $a->pakai(Katalog::class)->simpan($kode === null ? null : $a->produk[$kode], Alas::isi($isi));
$cari = static fn(Alas $a, array $q): array => $a->pakai(Katalog::class)->cari(Alas::isi($q + ['gudang_id' => $a->id['T-PST']]));

return ['uji' => [
    'pencarian kasir lewat nama, SKU, barcode, dan kategori' => static function (Alas $a) use ($cari): void {
        $a->sebagai('kasir1');
        $nama = static fn(array $h): array => array_column($h['barang'], 'nama');
        Alas::sama(['Kopi Tubruk'], $nama($cari($a, ['cari' => 'tub kop'])), 'kata acak urutan');
        Alas::sama(['Kaos Polos M'], $nama($cari($a, ['cari' => 'KAOS-M'])), 'SKU');
        $h = $cari($a, ['cari' => '2900000000025']);
        Alas::sama([true, 'DUS', 100_000, 150, 12], [$h['persis'], ...array_map(static fn(string $k): mixed => $h['barang'][0][$k], ['satuan', 'harga', 'stok', 'isi'])], 'barcode dus: stoknya tetap dalam satuan terkecil');
        Alas::sama(['Gula Pasir', 'Kopi Tubruk', 'Paket Pagi'], $nama($cari($a, ['kategori_id' => $a->id['kat.makanan']])), 'kategori induk');
        Alas::sama([7, []], [count($nama($cari($a, []))), $nama($cari($a, ['cari' => 'tidak ada']))], 'semua barang utama, dan yang tidak ada');
    },
    'stok paket dihitung dari isinya, jasa tidak punya stok' => static function (Alas $a) use ($cari): void {
        $a->sebagai('kasir1');
        $s = array_column($cari($a, [])['barang'], 'stok', 'nama');
        Alas::sama([40, null, 10_000], [$s['Paket Pagi'], $s['Antar ke Rumah'], $s['Gula Pasir']], '40 sabun membatasi paketnya, gula 10 kg dihitung dalam gram');
    },
    'kode, SKU, dan barcode tidak boleh kembar' => static function (Alas $a) use ($formulir, $simpan): void {
        $a->sebagai('manajer');
        $p = $formulir($a, 'sabun');
        Alas::tolak(409, 'Kode produk KOPI', static fn() => $simpan($a, 'sabun', ['kode' => 'kopi'] + $p));
        $q = $p;
        $q['varian'][0]['sku'] = 'GULA';
        Alas::tolak(409, 'SKU', static fn() => $simpan($a, 'sabun', $q));
        $q = $p;
        $q['varian'][0]['satuan'][0]['barcode'] = [['kode' => '2900000000018']];
        Alas::tolak(409, 'Barcode 2900000000018 sudah dipakai Kopi Tubruk', static fn() => $simpan($a, 'sabun', $q));
    },
    'barcode bisa bertukar satuan di produk yang sama' => static function (Alas $a) use ($formulir, $simpan): void {
        $a->sebagai('manajer');
        $p = $formulir($a, 'kopi');
        $isi = static fn(array $p): array => array_map(static fn(array $s): array => $s['barcode'], $p['varian'][0]['satuan']);
        $awal = $isi($p);
        $p['varian'][0]['satuan'][0]['barcode'] = $awal[1];
        $p['varian'][0]['satuan'][1]['barcode'] = $awal[0];
        $simpan($a, 'kopi', $p);
        Alas::sama([$awal[1], $awal[0]], array_slice($isi($formulir($a, 'kopi')), 0, 2), 'barcode bertukar');
    },
    'satuan harus masuk akal' => static function (Alas $a) use ($formulir, $simpan): void {
        $a->sebagai('manajer');
        $p = $formulir($a, 'kopi');
        $ubah = static function (callable $f) use ($p): array {
            $f($p['varian'][0]['satuan']);
            return $p;
        };
        Alas::tolak(400, 'tepat satu satuan utama', static fn() => $simpan($a, 'kopi', $ubah(static function (array &$s): void { $s[1]['utama'] = 1; })));
        Alas::tolak(400, 'satuan dasarnya', static fn() => $simpan($a, 'kopi', $ubah(static function (array &$s): void { $s = [['utama' => 1] + $s[1]]; })));
        Alas::tolak(400, 'harus 1', static fn() => $simpan($a, 'kopi', $ubah(static function (array &$s): void { $s[0]['isi'] = 2; })));
        $a->beli('T-PST', [['kopi.dus', 1, 60_000]]);
        Alas::tolak(409, 'tidak bisa diganti', static fn() => $simpan($a, 'kopi', $ubah(static function (array &$s): void { $s[1]['isi'] = 24; })));
        Alas::tolak(409, 'tidak bisa dihapus', static fn() => $simpan($a, 'kopi', $ubah(static function (array &$s): void { unset($s[1]); })));
        Alas::tolak(409, 'sudah punya riwayat stok', static fn() => $simpan($a, 'kopi', ['jenis' => 'jasa'] + $p));
    },
    'perubahan harga dicatat dan butuh izin' => static function (Alas $a) use ($formulir, $simpan): void {
        $a->sebagai('gudang');
        $p = $formulir($a, 'kopi');
        $awal = $a->db->nilai('SELECT COUNT(*) FROM riwayat_harga');
        $simpan($a, 'kopi', ['nama' => 'Kopi Tubruk Asli'] + $p);
        Alas::sama($awal, $a->db->nilai('SELECT COUNT(*) FROM riwayat_harga'), 'mengganti nama tidak menyentuh harga');
        $p['varian'][0]['satuan'][0]['harga'][0]['harga'] = 11_000;
        Alas::tolak(403, 'tidak punya izin', static fn() => $simpan($a, 'kopi', $p));
        $a->sebagai('manajer');
        $simpan($a, 'kopi', $p);
        $r = $a->pakai(Katalog::class)->riwayatHarga($a->produk['kopi'])[0];
        Alas::sama([10_000, 11_000, 'Manajer'], [$r['lama'], $r['baru'], $r['oleh']], 'riwayat');
        $a->bukaShift();
        Alas::sama(11_000, $a->jual(['kopi' => 1])['total'], 'harga baru dipakai');
    },
    'varian yang dibuang dari formulir hanya dinonaktifkan' => static function (Alas $a) use ($formulir, $simpan, $cari): void {
        $a->sebagai('manajer');
        $p = $formulir($a, 'kaos');
        unset($p['varian'][1]);
        $simpan($a, 'kaos', ['varian' => array_values($p['varian'])] + $p);
        Alas::sama([1, 0], $a->db->kolom('SELECT aktif FROM varian WHERE produk_id = ? ORDER BY id', [$a->produk['kaos']]), 'M aktif, L tidak');
        $a->sebagai('kasir1');
        Alas::sama(1, count($cari($a, ['cari' => 'kaos'])['barang']), 'tidak muncul di kasir');
        Alas::sama(10, $a->stok('kaos.l'), 'stoknya masih tercatat');
    },
    'paket hanya boleh berisi barang biasa' => static function (Alas $a) use ($formulir, $simpan): void {
        $a->sebagai('manajer');
        $p = $formulir($a, 'paket');
        foreach (['antar', 'paket'] as $isi) {
            $p['varian'][0]['paket'] = [['varian_id' => $a->varian[$isi], 'jumlah' => 1]];
            Alas::tolak(400, 'harus barang biasa', static fn() => $simpan($a, 'paket', $p));
        }
        $p['varian'][0]['paket'] = [];
        Alas::tolak(400, 'paket harus berisi', static fn() => $simpan($a, 'paket', $p));
    },
    'mengubah harga satu kategori sekaligus' => static function (Alas $a): void {
        $a->sebagai('manajer');
        $isi = ['kategori_id' => $a->id['kat.makanan'], 'daftar_harga_id' => $a->daftarHarga['UMUM'], 'persen_bp' => 1000, 'bulat' => 100];
        $harga = static fn(): array => $a->db->kolom('SELECT h.harga FROM harga h JOIN varian_satuan vs ON vs.id = h.varian_satuan_id WHERE h.daftar_harga_id = ? AND vs.varian_id IN (?, ?) ORDER BY h.id', [$a->daftarHarga['UMUM'], $a->varian['kopi'], $a->varian['gula']]);
        $lama = $harga();
        $k = $a->pakai(Katalog::class);
        Alas::sama(['diperiksa' => 6, 'berubah' => 6], array_diff_key($k->hargaMassal(Alas::isi($isi + ['coba' => true])), ['contoh' => 1]), 'coba dulu');
        Alas::sama($lama, $harga(), 'belum berubah');
        $k->hargaMassal(Alas::isi($isi));
        Alas::sama([11_000, 9_900, 110_000, 18, 16_500], $harga(), 'naik 10%, gula per gram 16 menjadi 18, bukan 100');
        Alas::sama(9_500, $a->db->nilai('SELECT harga FROM harga WHERE daftar_harga_id = ?', [$a->daftarHarga['MEMBER']]), 'harga member tidak ikut');
    },
    'kategori bisa dipindah beserta anaknya, tapi tidak ke bawah dirinya' => static function (Alas $a): void {
        $a->sebagai('manajer');
        $k = $a->pakai(Katalog::class);
        [$makanan, $minum, $lain] = [$a->id['kat.makanan'], $a->id['kat.minum'], $a->id['kat.lain']];
        Alas::tolak(400, 'ke bawah dirinya', static fn() => $k->simpanKategori($makanan, Alas::isi(['nama' => 'Makanan', 'induk_id' => $minum])));
        $k->simpanKategori($makanan, Alas::isi(['nama' => 'Makanan', 'induk_id' => $lain]));
        Alas::sama("/$lain/$makanan/$minum/", $a->db->nilai('SELECT jalur FROM kategori WHERE id = ?', [$minum]), 'jalur anaknya ikut');
    },
    'pencarian varian untuk formulir' => static function (Alas $a): void {
        $a->sebagai('gudang');
        $cari = static fn(string $q): array => array_column($a->pakai(Katalog::class)->cariVarian(Alas::isi(['cari' => $q])), 'sku');
        Alas::sama(['GULA', 'KAOS-M', 'KAOS-L', 'KOPI', 'SABUN'], $cari(''), 'tanpa jasa dan paket');
        Alas::sama([['KOPI'], ['KOPI'], []], [$cari('2900000000025'), $cari('kopi tub'), $cari('2900')], 'barcode harus persis');
    },
]];
