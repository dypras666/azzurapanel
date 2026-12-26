<?php
declare(strict_types=1);

use Kasir\Inti\Basis;
use Kasir\Inti\Galat;
use Kasir\Inti\Isian;
use Kasir\Inti\Pelaku;
use Kasir\Inti\Toko;
use Kasir\Layanan\Akses;
use Kasir\Layanan\Awal;
use Kasir\Layanan\Hitung;
use Kasir\Layanan\Katalog;
use Kasir\Layanan\Mitra;
use Kasir\Layanan\Pembelian;
use Kasir\Layanan\Penjualan;
use Kasir\Layanan\Periksa;
use Kasir\Layanan\Promosi;
use Kasir\Layanan\Shift;
use Kasir\Layanan\Sistem;

/** Uji yang gagal. Pesannya menyebut apa yang diharapkan dan apa yang didapat. */
final class UjiGagal extends RuntimeException
{
}

/**
 * Toko kecil dengan angka yang mudah dihitung tangan, dan pembanding yang dipakai semua uji.
 *
 * Cabang PST (gudang T-PST dan G-PST, mesin PST1 dan PST2) dan BRT (gudang T-BRT, mesin BRT1). Hari ini selalu Kamis 24 Desember 2026 jam 10.00.
 *   kopi   10.000, mulai 5 buah 9.000, member 9.500, per dus (12) 100.000. PPN sudah termasuk. Stok T-PST: 100 @6.000 lalu 50 @7.000 yang lebih cepat kedaluwarsa
 *   gula   15.000 per kg, 16 per gram, bebas pajak. Stok T-PST: 10 kg @12.000
 *   sabun   5.000, PPN ditambahkan ke harga. Stok T-PST: 40 @3.000
 *   kaos   50.000, dua varian (m dan l). Stok T-PST: masing-masing 10 @30.000
 *   antar   7.500, jasa. paket 22.000, berisi 2 kopi dan 1 sabun
 */
final class Alas
{
    public const string SANDI = 'sandi-uji-8';
    public const array PEMASANGAN = ['toko' => 'Toko Uji', 'nama' => 'Pemilik', 'nama_masuk' => 'pemilik', 'sandi' => self::SANDI];

    public Toko $t;
    /** @var array<string, int> satuan jual, misalnya kopi, kopi.dus, gula.gram */
    public array $jual = [];
    /** @var array<string, int> varian */
    public array $varian = [];
    /** @var array<string, int> gudang, cabang, dan mesin menurut kodenya */
    public array $id = [];
    /** @var array<string, int> */
    public array $pelanggan = [];
    /** @var array<string, int> */
    public array $daftarHarga = [];
    /** @var array<string, int> */
    public array $produk = [];
    public int $pemasok = 0;

    public function __construct(public readonly Basis $db)
    {
        $this->baru();
    }

    /** Toko tanpa simpanan apa pun dari uji sebelumnya. */
    public function baru(): Toko
    {
        $this->t = new Toko($this->db);
        $this->jam('2026-12-24 10:00:00');
        return $this->t;
    }

    public function jam(string $waktu): void
    {
        $this->t->waktuTetap = $waktu[0] === '+' || $waktu[0] === '-' ? $this->t->kini()->modify($waktu) : new DateTimeImmutable($waktu);
    }

    /** Semua ID yang dikenal, supaya proses lain bisa memakai toko yang sama. @return array<string, mixed> */
    public function peta(): array
    {
        return ['jual' => $this->jual, 'varian' => $this->varian, 'id' => $this->id, 'pelanggan' => $this->pelanggan, 'daftarHarga' => $this->daftarHarga, 'produk' => $this->produk, 'pemasok' => $this->pemasok];
    }

    /** @param array<string, mixed> $peta */
    public function kenali(array $peta): void
    {
        foreach ($peta as $k => $v) {
            $this->$k = $v;
        }
    }

    /** @param array<string, mixed> $isi */
    public static function isi(array $isi = []): Isian
    {
        return new Isian($isi);
    }

    /** @template T of object @param class-string<T> $kelas @return T */
    public function pakai(string $kelas): object
    {
        return $this->t->pakai($kelas);
    }

    /** Pasang aplikasinya, lalu isi barang, mitra, dan stok. */
    public function siapkan(): void
    {
        $this->pakai(Awal::class)->pasang(self::isi(self::PEMASANGAN));
        $this->isiToko();
    }

    public function isiToko(): void
    {
        $db = $this->db;
        $this->sebagai('pemilik');
        $this->pakai(Sistem::class)->simpanCabang(null, self::isi(['kode' => 'BRT', 'nama' => 'Cabang Barat']));
        $this->id = $db->peta('SELECT kode, id FROM cabang') + $db->peta('SELECT kode, id FROM gudang') + $db->peta('SELECT kode, id FROM mesin');
        $peran = $db->peta('SELECT kode, id FROM peran');
        $sidik = $db->nilai("SELECT sandi FROM pengguna WHERE nama_masuk = 'pemilik'");
        foreach (['kasir1' => ['kasir', ['PST']], 'kasir2' => ['kasir', ['PST']], 'kasir3' => ['kasir', ['BRT']], 'manajer' => ['manajer', ['PST', 'BRT']], 'gudang' => ['gudang', ['PST', 'BRT']], 'akuntan' => ['akuntan', ['PST', 'BRT']]] as $n => [$p, $c]) {
            $id = $db->tambah('pengguna', ['peran_id' => $peran[$p], 'nama' => ucfirst($n), 'nama_masuk' => $n, 'sandi' => $sidik, 'dibuat' => $this->t->waktu()]);
            $db->tambahBanyak('pengguna_cabang', ['pengguna_id', 'cabang_id'], array_map(fn(string $k): array => [$id, $this->id[$k]], $c));
        }
        $this->sebagai('pemilik');
        $this->buatBarang();
        $this->pemasok = $this->pakai(Mitra::class)->simpanPemasok(null, self::isi(['kode' => 'P1', 'nama' => 'Pemasok Satu', 'tempo_hari' => 30]));
        $tingkat = $db->peta('SELECT nama, id FROM tingkat_member');
        foreach (['umum' => 'Umum', 'member' => 'Member', 'grosir' => 'Grosir'] as $k => $t) {
            $this->pelanggan[$k] = $this->pakai(Mitra::class)->simpanPelanggan(null, self::isi(['kode' => $k, 'nama' => "Pelanggan $t", 'tingkat_id' => $tingkat[$t], 'batas_piutang' => $k === 'umum' ? 0 : 100_000]));
        }
        $this->beli('T-PST', [['kopi', 100, 6000, '2027-07-01'], ['gula.kg', 10, 12000, '2027-03-01'], ['sabun', 40, 3000], ['kaos.m', 10, 30000], ['kaos.l', 10, 30000]]);
        $this->beli('T-PST', [['kopi', 50, 7000, '2027-03-01']]);
        $db->semua('ANALYZE TABLE ' . implode(', ', $db->kolom("SELECT table_name FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE'")));
    }

    private function buatBarang(): void
    {
        $db = $this->db;
        $satuan = $db->peta('SELECT kode, id FROM satuan');
        $pajak = $db->peta('SELECT kode, id FROM pajak');
        $this->daftarHarga = $db->peta('SELECT kode, id FROM daftar_harga');
        $k = $this->pakai(Katalog::class);
        $makanan = $k->simpanKategori(null, self::isi(['nama' => 'Makanan']));
        $kategori = ['minum' => $k->simpanKategori(null, self::isi(['nama' => 'Minuman', 'induk_id' => $makanan])), 'dapur' => $k->simpanKategori(null, self::isi(['nama' => 'Dapur', 'induk_id' => $makanan])), 'lain' => $k->simpanKategori(null, self::isi(['nama' => 'Kebutuhan']))];
        $this->id += ['kat.makanan' => $makanan, 'kat.minum' => $kategori['minum'], 'kat.dapur' => $kategori['dapur'], 'kat.lain' => $kategori['lain']];
        /** @param array<int, int> $h jumlah paling sedikit ke harganya */
        $harga = fn(array $h): array => array_map(fn(int $min, int $n): array => ['daftar_harga_id' => $this->daftarHarga['UMUM'], 'jumlah_min' => $min, 'harga' => $n], array_keys($h), $h);
        $buat = function (string $kode, string $nama, string $kat, string $pj, string $dasar, array $varian, string $jenis = 'barang') use ($k, $kategori, $pajak, $satuan): void {
            $this->produk[$kode] = $k->simpan(null, self::isi(['kode' => $kode, 'nama' => $nama, 'jenis' => $jenis, 'kategori_id' => $kategori[$kat], 'pajak_id' => $pajak[$pj], 'satuan_id' => $satuan[$dasar], 'stok_minimum' => 5, 'varian' => $varian]));
        };
        $s = static fn(string $kode, int $isi, bool $utama, array $harga, string $barcode = ''): array => ['satuan_id' => $satuan[$kode], 'isi' => $isi, 'utama' => $utama, 'harga' => $harga, 'barcode' => $barcode === '' ? [] : [['kode' => $barcode]]];
        $member = ['daftar_harga_id' => $this->daftarHarga['MEMBER'], 'jumlah_min' => 1, 'harga' => 9500];
        $buat('kopi', 'Kopi Tubruk', 'minum', 'PPN11', 'PCS', [['sku' => 'KOPI', 'satuan' => [$s('PCS', 1, true, [...$harga([1 => 10000, 5 => 9000]), $member], '2900000000018'), $s('DUS', 12, false, $harga([1 => 100000]), '2900000000025')]]]);
        $buat('gula', 'Gula Pasir', 'dapur', 'BEBAS', 'GR', [['sku' => 'GULA', 'satuan' => [$s('GR', 1, false, $harga([1 => 16])), $s('KG', 1000, true, $harga([1 => 15000]))]]]);
        $buat('sabun', 'Sabun Mandi', 'lain', 'PPN11X', 'PCS', [['sku' => 'SABUN', 'satuan' => [$s('PCS', 1, true, $harga([1 => 5000]))]]]);
        $buat('kaos', 'Kaos Polos', 'lain', 'PPN11', 'PCS', array_map(static fn(string $u): array => ['sku' => "KAOS-$u", 'nama' => $u, 'satuan' => [$s('PCS', 1, true, $harga([1 => 50000]))]], ['M', 'L']));
        $buat('antar', 'Antar ke Rumah', 'lain', 'BEBAS', 'JASA', [['sku' => 'ANTAR', 'satuan' => [$s('JASA', 1, true, $harga([1 => 7500]))]]], 'jasa');
        $sku = $db->peta('SELECT sku, id FROM varian');
        $buat('paket', 'Paket Pagi', 'minum', 'PPN11', 'PCS', [['sku' => 'PAKET', 'satuan' => [$s('PCS', 1, true, $harga([1 => 22000]))], 'paket' => [['varian_id' => $sku['KOPI'], 'jumlah' => 2], ['varian_id' => $sku['SABUN'], 'jumlah' => 1]]]], 'paket');
        foreach ($db->semua('SELECT v.sku, v.id varian, vs.id jual, s.kode satuan, vs.utama FROM varian v JOIN varian_satuan vs ON vs.varian_id = v.id JOIN satuan s ON s.id = vs.satuan_id') as $b) {
            $n = strtolower(strtr($b['sku'], '-', '.'));
            $this->varian[$n] = $b['varian'];
            $this->jual[$n . '.' . strtolower($b['satuan'])] = $b['jual'];
            $b['utama'] === 1 && $this->jual[$n] = $b['jual'];
        }
    }

    /** Berperan sebagai seorang pengguna, dengan izin yang sebenarnya dari perannya. */
    public function sebagai(string $nama, string $cabang = ''): Pelaku
    {
        $db = $this->db;
        $g = $db->baris('SELECT g.id, g.nama, g.peran_id, p.nama peran FROM pengguna g JOIN peran p ON p.id = g.peran_id WHERE g.nama_masuk = ?', [$nama]);
        $boleh = $db->kolom('SELECT cabang_id FROM pengguna_cabang WHERE pengguna_id = ? ORDER BY cabang_id', [$g['id']]);
        return $this->t->pelaku = new Pelaku($g['id'], $g['nama'], $g['peran'], $cabang === '' ? $boleh[0] : $this->id[$cabang], $boleh, array_fill_keys($db->kolom('SELECT i.kode FROM peran_izin x JOIN izin i ON i.id = x.izin_id WHERE x.peran_id = ?', [$g['peran_id']]), true), '192.0.2.10');
    }

    /** Pesan ke pemasok dan terima semuanya. @param list<array{0: string, 1: int, 2: int, 3?: ?string, 4?: int}> $barang satuan jual, jumlah, harga, kedaluwarsa, pajak */
    public function beli(string $gudang, array $barang): int
    {
        $lama = $this->t->pelaku;
        $this->sebagai('pemilik', $this->db->nilai('SELECT c.kode FROM gudang g JOIN cabang c ON c.id = g.cabang_id WHERE g.id = ?', [$this->id[$gudang]]));
        $p = $this->pakai(Pembelian::class);
        $id = $p->buat(self::isi(['pemasok_id' => $this->pemasok, 'gudang_id' => $this->id[$gudang], 'pesan' => true, 'barang' => array_map(fn(array $b): array => ['id' => $this->jual[$b[0]], 'jumlah' => $b[1], 'harga' => $b[2], 'pajak_bp' => $b[4] ?? 0], $barang)]));
        $rinci = $this->db->peta('SELECT varian_satuan_id, id FROM pembelian_rinci WHERE pembelian_id = ?', [$id]);
        $t = $p->terima($id, self::isi(['faktur' => 'FK', 'barang' => array_map(fn(array $b): array => ['rinci_id' => $rinci[$this->jual[$b[0]]], 'jumlah' => $b[1], 'kedaluwarsa' => $b[3] ?? null, 'kode' => strtoupper($b[0])], $barang)]));
        $this->t->pelaku = $lama;
        return $t;
    }

    public function bukaShift(string $kasir = 'kasir1', string $mesin = 'PST1', int $modal = 200_000): array
    {
        $this->sebagai($kasir);
        return $this->pakai(Shift::class)->buka(self::isi(['mesin_id' => $this->id[$mesin], 'modal' => $modal]));
    }

    /** @param array<string, int|array<string, int>> $barang nama ke jumlah, atau ke [jumlah, potongan] @param array<string, mixed> $lain @return array<string, mixed> */
    public function keranjang(array $barang, array $lain = []): array
    {
        $l = [];
        foreach ($barang as $n => $j) {
            $l[] = ['id' => $this->jual[$n]] + (is_array($j) ? $j : ['jumlah' => $j]);
        }
        return $lain + ['barang' => $l];
    }

    /** Jual. Kalau pembayarannya tidak disebut, dibayar tunai uang pas. @param array<string, mixed> $barang @param array<string, int>|null $bayar @param array<string, mixed> $lain @return array<string, mixed> */
    public function jual(array $barang, ?array $bayar = null, array $lain = []): array
    {
        $isi = $this->keranjang($barang, $lain);
        if ($bayar === null) {
            $total = $this->pakai(Hitung::class)->keranjang(self::isi($isi))->total;
            $bayar = ['tunai' => intdiv($total + 50, 100) * 100];
        }
        return $this->pakai(Penjualan::class)->jual(self::isi($isi + ['kunci' => self::kunci(), 'bayar' => array_map(static fn(string $m, int $n): array => ['metode' => $m, 'jumlah' => $n], array_keys($bayar), $bayar)]));
    }

    public static function kunci(): string
    {
        $h = bin2hex(random_bytes(16));
        return implode('-', [substr($h, 0, 8), substr($h, 8, 4), substr($h, 12, 4), substr($h, 16, 4), substr($h, 20)]);
    }

    /** @param array<string, mixed> $isi */
    public function promo(array $isi): int
    {
        $lama = $this->t->pelaku;
        $this->sebagai('pemilik');
        $id = $this->pakai(Promosi::class)->simpan(null, self::isi($isi + ['nama' => 'Promo uji', 'mulai' => '2026-12-01', 'selesai' => '2026-12-31']));
        $this->t->pelaku = $lama;
        return $id;
    }

    /** @param array<string, mixed> $isi */
    public function voucher(int $promo, string $kode, array $isi = []): void
    {
        $lama = $this->t->pelaku;
        $this->sebagai('pemilik');
        $this->pakai(Promosi::class)->buatVoucher($promo, self::isi($isi + ['kode' => $kode, 'kedaluwarsa' => '2026-12-31']));
        $this->t->pelaku = $lama;
    }

    public function stok(string $varian, string $gudang = 'T-PST'): int
    {
        return $this->db->nilai('SELECT jumlah FROM stok WHERE gudang_id = ? AND varian_id = ?', [$this->id[$gudang], $this->varian[$varian]]) ?? 0;
    }

    public function nilaiStok(string $varian, string $gudang = 'T-PST'): int
    {
        return $this->db->nilai('SELECT CAST(COALESCE(SUM(nilai_sisa), 0) AS SIGNED) FROM stok_batch WHERE gudang_id = ? AND varian_id = ?', [$this->id[$gudang], $this->varian[$varian]]);
    }

    /** Saldo sebuah akun, debit positif. */
    public function saldo(string $akun, string $cabang = ''): int
    {
        return $this->db->nilai('SELECT CAST(COALESCE(SUM(r.debit), 0) AS SIGNED) - CAST(COALESCE(SUM(r.kredit), 0) AS SIGNED) FROM jurnal_rinci r JOIN akun a ON a.id = r.akun_id WHERE a.kode = ?' . ($cabang === '' ? '' : ' AND r.cabang_id = ' . $this->id[$cabang]), [$akun]);
    }

    /** Semua angka yang disimpan di dua tempat harus cocok. */
    public function cocok(string $saat = ''): void
    {
        $h = $this->pakai(Periksa::class)->semua();
        foreach ($h['hasil'] as $x) {
            if ($x['salah'] > 0) {
                throw new UjiGagal("tidak cocok$saat: $x[nama], misalnya " . json_encode($x['contoh'][0]));
            }
        }
    }

    // ---- pembanding ----

    public static function sama(mixed $harap, mixed $nyata, string $apa): void
    {
        if ($harap !== $nyata) {
            throw new UjiGagal("$apa: harusnya " . json_encode($harap, JSON_UNESCAPED_UNICODE) . ', ternyata ' . json_encode($nyata, JSON_UNESCAPED_UNICODE | JSON_PARTIAL_OUTPUT_ON_ERROR));
        }
    }

    public static function benar(bool $nyata, string $apa): void
    {
        $nyata || throw new UjiGagal($apa);
    }

    /** Pastikan kerja ini ditolak dengan status dan pesan tertentu. */
    public static function tolak(int $status, string $pesan, callable $kerja): Galat
    {
        try {
            $kerja();
        } catch (Galat $e) {
            if ($e->status !== $status || !str_contains($e->getMessage(), $pesan)) {
                throw new UjiGagal("harusnya ditolak $status \"$pesan\", ternyata $e->status \"{$e->getMessage()}\"");
            }
            return $e;
        }
        throw new UjiGagal("harusnya ditolak $status \"$pesan\", ternyata diterima");
    }
}
