<?php
declare(strict_types=1);

namespace Kasir\Layanan;

use Kasir\Inti\Galat;
use Kasir\Inti\Isian;
use Kasir\Inti\Pelaku;
use Kasir\Inti\Skema;
use Kasir\Inti\Toko;
use PDOException;

/** Pemasangan pertama: tabel, peran dan izin, bagan akun, cara bayar, cabang pertama, dan pemiliknya. */
final class Awal
{
    private const array AKUN = [
        ['1-0000', 'Harta', 'harta', null], ['2-0000', 'Kewajiban', 'kewajiban', null], ['3-0000', 'Modal', 'modal', null], ['4-0000', 'Pendapatan', 'pendapatan', null], ['5-0000', 'Beban', 'beban', null],
        [Jurnal::KAS_BESAR, 'Kas besar', 'harta', '1-0000'], [Jurnal::KAS_LACI, 'Kas laci kasir', 'harta', '1-0000'], [Jurnal::BANK, 'Bank', 'harta', '1-0000'], [Jurnal::NONTUNAI, 'Kartu dan QRIS belum cair', 'harta', '1-0000'],
        [Jurnal::PIUTANG, 'Piutang pelanggan', 'harta', '1-0000'], [Jurnal::KLAIM_PEMASOK, 'Klaim ke pemasok', 'harta', '1-0000'], [Jurnal::PERSEDIAAN, 'Persediaan barang', 'harta', '1-0000'], [Jurnal::DALAM_PERJALANAN, 'Persediaan dalam perjalanan', 'harta', '1-0000'],
        [Jurnal::PPN_MASUKAN, 'PPN masukan', 'harta', '1-0000'], [Jurnal::ANTAR_CABANG, 'Antar cabang', 'harta', '1-0000'], [Jurnal::HUTANG, 'Hutang pemasok', 'kewajiban', '2-0000'], [Jurnal::PPN_KELUARAN, 'PPN keluaran', 'kewajiban', '2-0000'], [Jurnal::MODAL, 'Modal pemilik', 'modal', '3-0000'],
        [Jurnal::PENJUALAN, 'Penjualan', 'pendapatan', '4-0000'], [Jurnal::RETUR, 'Retur penjualan', 'pendapatan', '4-0000'], [Jurnal::PENDAPATAN_LAIN, 'Pendapatan lain', 'pendapatan', '4-0000'],
        [Jurnal::HPP, 'Harga pokok penjualan', 'beban', '5-0000'], [Jurnal::SELISIH_STOK, 'Selisih persediaan', 'beban', '5-0000'], [Jurnal::BARANG_RUSAK, 'Barang rusak', 'beban', '5-0000'], [Jurnal::BEBAN_POIN, 'Beban poin pelanggan', 'beban', '5-0000'],
        [Jurnal::SELISIH_KAS, 'Selisih kas', 'beban', '5-0000'], [Jurnal::PEMBULATAN, 'Pembulatan', 'beban', '5-0000'], [Jurnal::BEBAN_LAIN, 'Beban lain', 'beban', '5-0000'],
    ];
    private const array PERAN = [
        'pemilik' => ['Pemilik', null],
        'manajer' => ['Manajer toko', ['kasir.jual', 'kasir.potongan', 'kasir.retur', 'kasir.batal', 'kasir.kas', 'shift.lihat', 'produk.lihat', 'produk.ubah', 'harga.ubah', 'promo.ubah', 'stok.lihat', 'stok.opname', 'stok.sahkan', 'stok.transfer', 'beli.lihat', 'beli.ubah', 'beli.terima', 'hutang.bayar', 'pelanggan.lihat', 'pelanggan.ubah', 'piutang.terima', 'laporan.jual', 'laporan.uang', 'jejak.lihat']],
        'kasir' => ['Kasir', ['kasir.jual', 'kasir.retur', 'kasir.batal', 'kasir.kas', 'produk.lihat', 'stok.lihat', 'pelanggan.lihat', 'pelanggan.ubah', 'piutang.terima']],
        'gudang' => ['Petugas gudang', ['produk.lihat', 'produk.ubah', 'stok.lihat', 'stok.opname', 'stok.transfer', 'beli.lihat', 'beli.ubah', 'beli.terima']],
        'akuntan' => ['Akuntan', ['shift.lihat', 'produk.lihat', 'stok.lihat', 'beli.lihat', 'hutang.bayar', 'pelanggan.lihat', 'laporan.jual', 'laporan.uang', 'jurnal.catat', 'jejak.lihat']],
    ];
    private const array METODE = [['tunai', 'Tunai', 'tunai', Jurnal::KAS_LACI], ['qris', 'QRIS', 'nontunai', Jurnal::NONTUNAI], ['debit', 'Kartu debit', 'nontunai', Jurnal::NONTUNAI], ['kredit', 'Kartu kredit', 'nontunai', Jurnal::NONTUNAI], ['transfer', 'Transfer bank', 'nontunai', Jurnal::BANK], ['piutang', 'Piutang', 'piutang', Jurnal::PIUTANG], ['poin', 'Tukar poin', 'poin', Jurnal::BEBAN_POIN]];
    private const array SATUAN = [['PCS', 'Buah'], ['PAK', 'Pak'], ['RTG', 'Renteng'], ['DUS', 'Dus'], ['LSN', 'Lusin'], ['GR', 'Gram'], ['KG', 'Kilogram'], ['ML', 'Mililiter'], ['LTR', 'Liter'], ['JASA', 'Kali']];

    public function __construct(private readonly Toko $t)
    {
    }

    public function sudah(): bool
    {
        try {
            return $this->t->db->nilai('SELECT 1 FROM pengguna LIMIT 1') !== null;
        } catch (PDOException $e) {
            if (($e->errorInfo[1] ?? 0) === 1146) { // tabelnya belum ada
                return false;
            }
            throw $e;
        }
    }

    /** Pasang semuanya. Hanya bisa sekali, dan dua permintaan yang datang bersamaan saling menunggu. */
    public function pasang(Isian $isi): int
    {
        $db = $this->t->db;
        $toko = $isi->teks('toko', 80);
        $nama = $isi->teks('nama', 80);
        $masuk = mb_strtolower($isi->teks('nama_masuk', 40));
        if (!preg_match('/^[a-z0-9._-]{3,40}$/', $masuk)) {
            throw new Galat(400, 'Nama masuk hanya boleh huruf kecil, angka, titik, dan tanda hubung, paling sedikit 3', 'nama_masuk');
        }
        $sandi = Akses::sandiBaru($isi, 'sandi');
        $kunci = 'kasir-' . md5($db->nilai('SELECT DATABASE()')); // kunci MySQL berlaku untuk satu server, jadi harus menyebut databasenya
        if ($db->nilai('SELECT GET_LOCK(?, 30)', [$kunci]) !== 1) {
            throw new Galat(409, 'Pemasangan sedang berjalan');
        }
        try {
            $this->sudah() && throw new Galat(409, 'Aplikasi ini sudah dipasang');
            (new Skema($db))->pasang();
            return $db->transaksi(fn(): int => $this->isi($toko, $nama, $masuk, $sandi));
        } finally {
            $db->nilai('SELECT RELEASE_LOCK(?)', [$kunci]);
        }
    }

    private function isi(string $toko, string $nama, string $masuk, string $sandi): int
    {
        $db = $this->t->db;
        $izin = [];
        foreach (Akses::IZIN as $kode => [$kelompok, $ket]) {
            $izin[$kode] = $db->tambah('izin', ['kode' => $kode, 'kelompok' => $kelompok, 'ket' => $ket]);
        }
        $peran = [];
        foreach (self::PERAN as $kode => [$sebutan, $boleh]) {
            $peran[$kode] = $db->tambah('peran', ['kode' => $kode, 'nama' => $sebutan, 'bawaan' => 1]);
            $db->tambahBanyak('peran_izin', ['peran_id', 'izin_id'], array_map(static fn(string $i): array => [$peran[$kode], $izin[$i]], $boleh ?? array_keys($izin)));
        }
        $akun = [];
        foreach (self::AKUN as [$kode, $sebutan, $jenis, $induk]) {
            $akun[$kode] = $db->tambah('akun', ['kode' => $kode, 'nama' => $sebutan, 'jenis' => $jenis, 'induk_id' => $induk === null ? null : $akun[$induk], 'rinci' => $induk !== null]);
        }
        $db->tambahBanyak('metode_bayar', ['kode', 'nama', 'jenis', 'akun_id'], array_map(static fn(array $m): array => [$m[0], $m[1], $m[2], $akun[$m[3]]], self::METODE));
        $db->tambahBanyak('satuan', ['kode', 'nama'], self::SATUAN);
        $db->tambahBanyak('pajak', ['kode', 'nama', 'persen_bp', 'termasuk'], [['BEBAS', 'Bebas pajak', 0, 1], ['PPN11', 'PPN 11%, harga sudah termasuk', 1100, 1], ['PPN11X', 'PPN 11%, ditambahkan ke harga', 1100, 0]]);
        $umum = $db->tambah('daftar_harga', ['kode' => 'UMUM', 'nama' => 'Harga umum', 'utama' => 1]);
        $member = $db->tambah('daftar_harga', ['kode' => 'MEMBER', 'nama' => 'Harga member']);
        $grosir = $db->tambah('daftar_harga', ['kode' => 'GROSIR', 'nama' => 'Harga grosir']);
        $db->tambahBanyak('tingkat_member', ['nama', 'daftar_harga_id', 'pengali_poin_bp'], [['Umum', $umum, 10000], ['Member', $member, 15000], ['Grosir', $grosir, 5000]]);
        $this->t->pakai(Katalog::class)->simpanKategori(null, new Isian(['nama' => 'Lain-lain', 'urutan' => 1000]));
        $cabang = $db->tambah('cabang', ['kode' => 'PST', 'nama' => 'Pusat']);
        $gudang = $db->tambah('gudang', ['cabang_id' => $cabang, 'kode' => 'T-PST', 'nama' => 'Toko Pusat', 'jenis' => 'toko']);
        $db->tambah('gudang', ['cabang_id' => $cabang, 'kode' => 'G-PST', 'nama' => 'Gudang Pusat', 'jenis' => 'gudang']);
        $db->tambahBanyak('mesin', ['gudang_id', 'kode', 'nama'], [[$gudang, 'PST1', 'Kasir 1'], [$gudang, 'PST2', 'Kasir 2']]);
        $id = $db->tambah('pengguna', ['peran_id' => $peran['pemilik'], 'nama' => $nama, 'nama_masuk' => $masuk, 'sandi' => $sandi, 'dibuat' => $this->t->waktu()]);
        $db->jalankan('INSERT INTO pengguna_cabang (pengguna_id, cabang_id) VALUES (?, ?)', [$id, $cabang]);
        $db->jalankan("INSERT INTO setelan (kunci, nilai) VALUES ('nama_toko', ?)", [$toko]);
        $this->t->lupakanSetelan();
        return $id;
    }

    /** Pelaku dengan semua izin, dipakai saat mengisi data contoh dan saat menguji. */
    public static function pelakuPenuh(int $id, string $nama, int $cabang, array $cabangBoleh): Pelaku
    {
        return new Pelaku($id, $nama, 'Pemilik', $cabang, $cabangBoleh, array_fill_keys(array_keys(Akses::IZIN), true));
    }
}
