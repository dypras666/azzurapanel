<?php
declare(strict_types=1);

namespace Kasir\Layanan;

use Kasir\Inti\Basis;
use Kasir\Inti\Galat;
use Kasir\Inti\Isian;
use Kasir\Inti\Toko;
use Throwable;

/** Mengatur promo dan voucher. Cara menghitungnya ada di Hitung. */
final class Promosi
{
    /** Tabel pembatas promo ke kolomnya. */
    private const array SASARAN = ['cabang' => 'cabang_id', 'tingkat' => 'tingkat_id', 'varian' => 'varian_id', 'kategori' => 'kategori_id'];

    public function __construct(private readonly Toko $t)
    {
    }

    /** @return list<array<string, mixed>> */
    public function daftar(): array
    {
        return $this->t->db->semua("SELECT p.*, (p.aktif = 1 AND ? BETWEEN p.mulai AND p.selesai AND (p.kuota IS NULL OR p.terpakai < p.kuota)) berlaku, (SELECT COUNT(*) FROM voucher v WHERE v.promo_id = p.id) voucher,
            (SELECT COUNT(*) FROM penjualan_promo x WHERE x.promo_id = p.id) kali, (SELECT CAST(COALESCE(SUM(x.potongan), 0) AS SIGNED) FROM penjualan_promo x WHERE x.promo_id = p.id) potongan
            FROM promo p ORDER BY berlaku DESC, p.selesai DESC, p.id DESC LIMIT 200", [$this->t->tanggal()]);
    }

    /** @return array<string, mixed> */
    public function lihat(int $id): array
    {
        $db = $this->t->db;
        $p = $db->baris('SELECT * FROM promo WHERE id = ?', [$id]) ?? throw new Galat(404, 'Promo tidak ada');
        foreach (self::SASARAN as $k => $kolom) {
            $p[$k] = $db->kolom("SELECT $kolom FROM promo_$k WHERE promo_id = ?", [$id]);
        }
        $p['barang'] = $db->semua("SELECT v.id, v.sku, TRIM(CONCAT(p.nama, ' ', v.nama)) nama FROM promo_varian x JOIN varian v ON v.id = x.varian_id JOIN produk p ON p.id = v.produk_id WHERE x.promo_id = ? ORDER BY p.nama, v.id", [$id]);
        $p['voucher'] = $db->semua('SELECT v.id, v.kode, v.kuota, v.terpakai, v.kedaluwarsa, l.nama pelanggan FROM voucher v LEFT JOIN pelanggan l ON l.id = v.pelanggan_id WHERE v.promo_id = ? ORDER BY v.id DESC LIMIT 200', [$id]);
        return $p;
    }

    public function simpan(?int $id, Isian $isi): int
    {
        $jenis = $isi->pilihan('jenis', ['persen', 'potongan', 'harga_khusus', 'beli_gratis']);
        $gratis = $jenis === 'beli_gratis';
        $data = ['nama' => $isi->teks('nama', 80), 'jenis' => $jenis, 'nilai' => $gratis ? 0 : $isi->bulat('nilai', 1, $jenis === 'persen' ? 10000 : 1_000_000_000), 'beli' => $gratis ? $isi->bulat('beli', 1, 1000) : 0, 'gratis' => $gratis ? $isi->bulat('gratis', 1, 1000) : 0,
            'min_belanja' => $isi->bulat('min_belanja', 0, bawaan: 0), 'maks_potongan' => $isi->bulatAtauKosong('maks_potongan'), 'mulai' => $isi->tanggal('mulai'), 'selesai' => $isi->tanggal('selesai'),
            'jam_mulai' => self::jam($isi, 'jam_mulai', '00:00') . ':00', 'jam_selesai' => self::jam($isi, 'jam_selesai', '23:59') . ':59', 'hari' => $isi->bulat('hari', 1, 127, 127), 'prioritas' => $isi->bulat('prioritas', -100, 100, 0),
            'bisa_gabung' => $isi->ya('bisa_gabung'), 'perlu_voucher' => $isi->ya('perlu_voucher'), 'kuota' => $isi->bulatAtauKosong('kuota', 1, 10_000_000), 'aktif' => $isi->ya('aktif', true)];
        if ($data['selesai'] < $data['mulai']) {
            throw new Galat(400, 'Tanggal selesai harus sesudah tanggal mulai', 'selesai');
        }
        $sasaran = array_map(static fn(string $k): array => $isi->daftarId($k), array_combine(array_keys(self::SASARAN), array_keys(self::SASARAN)));
        if ($jenis === 'harga_khusus' && $sasaran['varian'] === []) {
            throw new Galat(400, 'Harga khusus harus menyebut barangnya', 'varian');
        }
        $db = $this->t->db;
        return $db->transaksi(function () use ($db, $id, $data, $sasaran): int {
            if ($id === null) {
                $id = $db->tambah('promo', $data);
            } else {
                $db->nilai('SELECT id FROM promo WHERE id = ? FOR UPDATE', [$id]) ?? throw new Galat(404, 'Promo tidak ada');
                $db->ubah('promo', $id, $data);
            }
            foreach (self::SASARAN as $k => $kolom) {
                $db->jalankan("DELETE FROM promo_$k WHERE promo_id = ?", [$id]);
                $db->tambahBanyak("promo_$k", ['promo_id', $kolom], array_map(static fn(int $x): array => [$id, $x], $sasaran[$k]));
            }
            $this->t->jejak('promo.simpan', 'promo', $id, ['nama' => $data['nama']]);
            return $id;
        });
    }

    /** Buat satu voucher dengan kode sendiri, atau banyak sekaligus dengan kode acak. @return array{kode: list<string>} */
    public function buatVoucher(int $promo, Isian $isi): array
    {
        $db = $this->t->db;
        $db->nilai('SELECT id FROM promo WHERE id = ?', [$promo]) ?? throw new Galat(404, 'Promo tidak ada');
        $awalan = strtoupper($isi->teks('kode', 18));
        if (!preg_match('/^[A-Z0-9-]+$/', $awalan)) {
            throw new Galat(400, 'Kode voucher hanya boleh huruf, angka, dan tanda hubung', 'kode');
        }
        $n = $isi->bulat('jumlah', 1, 500, 1);
        $kode = $n === 1 ? [$awalan] : [];
        while (count($kode) < $n) {
            $acak = '';
            for ($i = 0; $i < 8; $i++) {
                $acak .= 'ABCDEFGHJKLMNPQRSTUVWXYZ23456789'[random_int(0, 31)]; // tanpa huruf dan angka yang mirip
            }
            $kode["$awalan-$acak"] = "$awalan-$acak";
        }
        $kode = array_values($kode);
        $tetap = [$promo, $isi->bulatAtauKosong('pelanggan_id'), $isi->bulat('kuota', 1, 1_000_000, 1), $isi->tanggal('kedaluwarsa')];
        try {
            $db->tambahBanyak('voucher', ['kode', 'promo_id', 'pelanggan_id', 'kuota', 'kedaluwarsa'], array_map(static fn(string $k): array => [$k, ...$tetap], $kode));
        } catch (Throwable $e) {
            throw Basis::kembar($e, 'voucher_kode') ? new Galat(409, 'Kode voucher itu sudah ada', 'kode') : $e;
        }
        $this->t->jejak('voucher.buat', 'promo', $promo, ['jumlah' => $n]);
        return ['kode' => $kode];
    }

    private static function jam(Isian $isi, string $k, string $bawaan): string
    {
        $v = substr($isi->teks($k, 8, $bawaan), 0, 5);
        return preg_match('/^([01]\d|2[0-3]):[0-5]\d$/', $v) ? $v : throw new Galat(400, str_replace('_', ' ', $k) . ' harus seperti 08:30', $k);
    }
}
