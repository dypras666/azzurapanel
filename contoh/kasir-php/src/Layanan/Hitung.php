<?php
declare(strict_types=1);

namespace Kasir\Layanan;

use Kasir\Inti\Basis;
use Kasir\Inti\Galat;
use Kasir\Inti\Isian;
use Kasir\Inti\Toko;

/**
 * Menghitung keranjang tanpa menulis apa pun: harga menurut tingkat member dan jumlah, promo, voucher, potongan manual, lalu
 * pajak. Layar kasir dan penyimpanan penjualan memakai hitungan yang sama, jadi harga dari browser tidak pernah dipercaya.
 *
 * Urutannya: harga, promo barang, potongan manual per baris, promo belanja dan voucher, potongan manual belanja, pajak.
 * Promo yang tidak bisa digabung bersaing, dan pelanggan mendapat yang paling besar. Yang bisa digabung dihitung dari sisanya.
 */
final class Hitung
{
    public function __construct(private readonly Toko $t)
    {
    }

    public function keranjang(Isian $isi): Keranjang
    {
        $pelaku = $this->t->pelaku();
        $k = new Keranjang();
        $k->pelanggan = $this->pelanggan($isi->bulatAtauKosong('pelanggan_id'));
        $k->baris = $this->baris($isi, $k->pelanggan['daftar_harga_id'] ?? null);
        [$promo, $voucher] = $this->promoBerlaku($pelaku->cabang, $k->pelanggan, $isi->teks('voucher', 30, ''));

        // Promo barang: hanya mengenai varian atau kategori yang dituju.
        $sisa = array_column($k->baris, 'bruto');
        $pakai = [];
        $terbaik = [];
        foreach ($promo as $p) {
            if ($p['menyeluruh'] || $p['bisa_gabung']) {
                continue;
            }
            foreach ($this->potonganBarang($p, $k->baris, $sisa) as $i => $n) {
                if ($n > ($terbaik[$i][1] ?? 0)) {
                    $terbaik[$i] = [$p['id'], $n];
                }
            }
        }
        foreach ($terbaik as $i => [$id, $n]) {
            $pakai[$id][$i] = $n;
            $sisa[$i] -= $n;
        }
        foreach ($promo as $p) {
            if ($p['menyeluruh'] || !$p['bisa_gabung']) {
                continue;
            }
            foreach ($this->potonganBarang($p, $k->baris, $sisa) as $i => $n) {
                $pakai[$p['id']][$i] = $n;
                $sisa[$i] -= $n;
            }
        }
        foreach ($k->baris as $i => $b) {
            if ($b['manual'] > 0) {
                $pelaku->wajib('kasir.potongan');
                if ($b['manual'] > $sisa[$i]) {
                    throw new Galat(400, "Potongan $b[nama] lebih besar dari harganya");
                }
                $pakai[0][$i] = $b['manual'];
                $sisa[$i] -= $b['manual'];
            }
        }

        // Promo belanja: mengenai seluruh keranjang, lalu dibagi rata ke barisnya supaya pajak dan retur tiap baris tetap tepat.
        $dasar = array_sum($sisa);
        $calon = [];
        foreach ($promo as $p) {
            if ($p['menyeluruh'] && !$p['bisa_gabung'] && ($n = self::potonganBelanja($p, $dasar)) > ($calon[1] ?? 0)) {
                $calon = [$p['id'], $n];
            }
        }
        $belanja = $calon === [] ? [] : [$calon[0] => $calon[1]];
        $tinggal = $dasar - array_sum($belanja);
        foreach ($promo as $p) {
            if ($p['menyeluruh'] && $p['bisa_gabung'] && $dasar >= $p['min_belanja'] && ($n = min(self::potonganBelanja($p, $tinggal, false), $tinggal)) > 0) {
                $belanja[$p['id']] = $n;
                $tinggal -= $n;
            }
        }
        $manual = $isi->bulat('potongan', 0, bawaan: 0);
        if ($manual > 0) {
            $pelaku->wajib('kasir.potongan');
            if ($manual > $tinggal) {
                throw new Galat(400, 'Potongan lebih besar dari total belanja', 'potongan');
            }
            $belanja[0] = $manual;
        }
        foreach ($belanja as $id => $n) {
            foreach (self::bagiRata($n, $sisa) as $i => $x) {
                $sisa[$i] -= $x;
                $pakai[$id][$i] = ($pakai[$id][$i] ?? 0) + $x;
            }
        }

        foreach ($k->baris as $i => &$b) {
            $neto = $sisa[$i];
            $b['potongan'] = $b['bruto'] - $neto;
            $b['pajak'] = $b['pajak_termasuk'] ? intdiv($neto * $b['pajak_bp'] + intdiv(10000 + $b['pajak_bp'], 2), 10000 + $b['pajak_bp']) : intdiv($neto * $b['pajak_bp'] + 5000, 10000);
            $b['total'] = $b['pajak_termasuk'] ? $neto : $neto + $b['pajak'];
            $k->subtotal += $b['bruto'];
            $k->potongan += $b['potongan'];
            $k->pajak += $b['pajak'];
            $k->total += $b['total'];
        }
        unset($b);
        $nama = array_column($promo, 'nama', 'id') + [0 => 'Potongan kasir'];
        foreach ($pakai as $id => $per) {
            if (($n = array_sum($per)) > 0) {
                $k->promo[] = ['promo_id' => $id ?: null, 'voucher_id' => $voucher !== null && $voucher['promo_id'] === $id ? $voucher['id'] : null, 'ket' => $nama[$id], 'potongan' => $n];
                foreach ($per as $i => $x) {
                    $x > 0 && !isset($belanja[$id]) && $k->baris[$i]['promo'][] = $nama[$id];
                }
            }
        }
        if ($voucher !== null && !in_array($voucher['id'], array_column($k->promo, 'voucher_id'), true)) {
            throw new Galat(400, $dasar < $voucher['min_belanja'] ? 'Voucher ini berlaku untuk belanja minimal ' . self::rupiah($voucher['min_belanja']) : 'Voucher ini tidak menambah potongan untuk keranjang ini', 'voucher');
        }
        return $k;
    }

    /** @return array<string, mixed>|null */
    private function pelanggan(?int $id): ?array
    {
        if ($id === null) {
            return null;
        }
        return $this->t->db->baris('SELECT p.id, p.kode, p.nama, p.tingkat_id, t.nama tingkat, t.daftar_harga_id, t.pengali_poin_bp, p.saldo_poin, p.saldo_piutang, p.batas_piutang
            FROM pelanggan p JOIN tingkat_member t ON t.id = p.tingkat_id WHERE p.id = ? AND p.aktif = 1', [$id]) ?? throw new Galat(404, 'Pelanggan tidak ada', 'pelanggan_id');
    }

    /** @return list<array<string, mixed>> */
    private function baris(Isian $isi, ?int $daftarHarga): array
    {
        $minta = [];
        foreach ($isi->daftar('barang', 1, 200) as $x) {
            $id = $x->bulat('id', 1);
            $minta[$id] = ['jumlah' => ($minta[$id]['jumlah'] ?? 0) + $x->bulat('jumlah', 1, 100_000), 'manual' => ($minta[$id]['manual'] ?? 0) + $x->bulat('potongan', 0, bawaan: 0)];
        }
        $tanda = Basis::tanda(count($minta));
        $l = [];
        // STRAIGHT_JOIN: selalu mulai dari ID yang diminta, tidak menunggu database memperbarui statistik tabelnya.
        foreach ($this->t->db->semua("SELECT STRAIGHT_JOIN vs.id, vs.varian_id, vs.isi, TRIM(CONCAT(p.nama, ' ', v.nama)) nama, s.kode satuan, p.jenis, p.kategori_id, k.jalur, j.persen_bp pajak_bp, j.termasuk pajak_termasuk
            FROM varian_satuan vs JOIN varian v ON v.id = vs.varian_id JOIN produk p ON p.id = v.produk_id JOIN satuan s ON s.id = vs.satuan_id JOIN kategori k ON k.id = p.kategori_id JOIN pajak j ON j.id = p.pajak_id
            WHERE vs.id IN ($tanda) AND v.aktif = 1 AND p.aktif = 1", array_keys($minta)) as $b) {
            $l[$b['id']] = $b;
        }
        $harga = [];
        foreach ($this->t->db->semua("SELECT STRAIGHT_JOIN h.varian_satuan_id, h.jumlah_min, h.harga, d.utama FROM harga h JOIN daftar_harga d ON d.id = h.daftar_harga_id
            WHERE h.varian_satuan_id IN ($tanda) AND (d.utama = 1 OR d.id = ?) ORDER BY h.varian_satuan_id, d.utama, h.jumlah_min DESC", [...array_keys($minta), $daftarHarga ?? 0]) as $h) {
            $harga[$h['varian_satuan_id']][] = $h;
        }
        $out = [];
        foreach ($minta as $id => $m) {
            $b = $l[$id] ?? throw new Galat(404, 'Ada barang yang sudah tidak dijual. Hapus dari keranjang lalu cari lagi', 'barang');
            // Dari tiap daftar diambil syarat jumlah terbesar yang terpenuhi, lalu yang termurah. Jadi member tidak pernah membayar lebih mahal dari harga umum.
            $dapat = [];
            foreach ($harga[$id] ?? [] as $h) {
                if ($m['jumlah'] >= $h['jumlah_min']) {
                    $dapat[$h['utama']] ??= $h['harga'];
                }
            }
            if ($dapat === []) {
                throw new Galat(409, "Harga $b[nama] belum diatur", 'barang');
            }
            $b['harga'] = min($dapat);
            $out[] = $b + $m + ['bruto' => $b['harga'] * $m['jumlah'], 'promo' => []];
        }
        return $out;
    }

    /**
     * Promo yang berlaku sekarang di cabang ini untuk pelanggan ini, beserta sasarannya.
     * @param array<string, mixed>|null $pelanggan
     * @return array{list<array<string, mixed>>, array<string, mixed>|null}
     */
    private function promoBerlaku(int $cabang, ?array $pelanggan, string $kode): array
    {
        $db = $this->t->db;
        $kini = $this->t->kini();
        $voucher = null;
        if ($kode !== '') {
            $voucher = $db->baris('SELECT v.id, v.promo_id, v.pelanggan_id, v.kuota, v.terpakai, v.kedaluwarsa, p.min_belanja FROM voucher v JOIN promo p ON p.id = v.promo_id WHERE v.kode = ?', [strtoupper($kode)]);
            $salah = match (true) {
                $voucher === null => 'Voucher tidak dikenal',
                $voucher['terpakai'] >= $voucher['kuota'] => 'Voucher sudah dipakai',
                $voucher['kedaluwarsa'] < $kini->format('Y-m-d') => 'Voucher sudah lewat masanya',
                $voucher['pelanggan_id'] !== null && $voucher['pelanggan_id'] !== ($pelanggan['id'] ?? null) => 'Voucher ini milik pelanggan lain',
                default => null,
            };
            $salah === null || throw new Galat(400, $salah, 'voucher');
        }
        $l = $db->semua('SELECT id, nama, jenis, nilai, beli, gratis, min_belanja, maks_potongan, hari, bisa_gabung FROM promo p
            WHERE aktif = 1 AND mulai <= ? AND selesai >= ? AND jam_mulai <= ? AND jam_selesai >= ? AND (kuota IS NULL OR terpakai < kuota) AND (perlu_voucher = 0 OR id = ?)
            AND (NOT EXISTS (SELECT 1 FROM promo_cabang x WHERE x.promo_id = p.id) OR EXISTS (SELECT 1 FROM promo_cabang x WHERE x.promo_id = p.id AND x.cabang_id = ?))
            AND (NOT EXISTS (SELECT 1 FROM promo_tingkat x WHERE x.promo_id = p.id) OR EXISTS (SELECT 1 FROM promo_tingkat x WHERE x.promo_id = p.id AND x.tingkat_id = ?))
            ORDER BY prioritas DESC, id', [$kini->format('Y-m-d'), $kini->format('Y-m-d'), $kini->format('H:i:s'), $kini->format('H:i:s'), $voucher['promo_id'] ?? 0, $cabang, $pelanggan['tingkat_id'] ?? 0]);
        $bit = 1 << ((int) $kini->format('N') - 1); // Senin = 1, Selasa = 2, Rabu = 4, sampai Minggu = 64
        $l = array_values(array_filter($l, static fn(array $p): bool => ($p['hari'] & $bit) !== 0));
        if ($voucher !== null && !in_array($voucher['promo_id'], array_column($l, 'id'), true)) {
            throw new Galat(400, 'Voucher ini belum berlaku di cabang, hari, atau jam ini', 'voucher');
        }
        if ($l === []) {
            return [[], $voucher];
        }
        $id = array_column($l, 'id');
        $tanda = Basis::tanda(count($id));
        $varian = $kategori = [];
        foreach ($db->semua("SELECT promo_id, varian_id, NULL kategori_id FROM promo_varian WHERE promo_id IN ($tanda) UNION ALL SELECT promo_id, NULL, kategori_id FROM promo_kategori WHERE promo_id IN ($tanda)", [...$id, ...$id]) as $s) {
            $s['varian_id'] !== null ? $varian[$s['promo_id']][$s['varian_id']] = true : $kategori[$s['promo_id']][] = '/' . $s['kategori_id'] . '/';
        }
        foreach ($l as &$p) {
            $p['varian'] = $varian[$p['id']] ?? [];
            $p['kategori'] = $kategori[$p['id']] ?? [];
            $p['menyeluruh'] = $p['varian'] === [] && $p['kategori'] === [] && in_array($p['jenis'], ['persen', 'potongan'], true);
        }
        return [$l, $voucher];
    }

    /**
     * Potongan sebuah promo barang untuk tiap baris yang dituju.
     * @param array<string, mixed> $p @param list<array<string, mixed>> $baris @param array<int, int> $sisa
     * @return array<int, int>
     */
    private function potonganBarang(array $p, array $baris, array $sisa): array
    {
        $kena = array_filter($baris, static function (array $b) use ($p): bool {
            if (isset($p['varian'][$b['varian_id']])) {
                return true;
            }
            foreach ($p['kategori'] as $j) {
                if (str_contains($b['jalur'], $j)) {
                    return true;
                }
            }
            return $p['varian'] === [] && $p['kategori'] === []; // beli X gratis Y tanpa sasaran berlaku untuk semua barang
        });
        if ($kena === [] || array_sum(array_column($kena, 'bruto')) < $p['min_belanja']) {
            return [];
        }
        $out = [];
        if ($p['jenis'] === 'beli_gratis') {
            $gratis = $p['beli'] + $p['gratis'] < 1 ? 0 : intdiv(array_sum(array_column($kena, 'jumlah')), $p['beli'] + $p['gratis']) * $p['gratis'];
            uasort($kena, static fn(array $a, array $b): int => $a['harga'] <=> $b['harga']); // yang digratiskan yang termurah
            foreach ($kena as $i => $b) {
                $n = min($gratis, $b['jumlah']);
                $out[$i] = min($n * $b['harga'], $sisa[$i]);
                $gratis -= $n;
            }
        } else {
            foreach ($kena as $i => $b) {
                $out[$i] = min($sisa[$i], match ($p['jenis']) {
                    'persen' => intdiv($sisa[$i] * $p['nilai'] + 5000, 10000),
                    'potongan' => $p['nilai'] * $b['jumlah'],
                    'harga_khusus' => max(0, $b['harga'] - $p['nilai']) * $b['jumlah'],
                });
            }
        }
        $out = array_filter($out);
        return $p['maks_potongan'] !== null && array_sum($out) > $p['maks_potongan'] ? self::bagiRata($p['maks_potongan'], $out) : $out;
    }

    /** @param array<string, mixed> $p */
    private static function potonganBelanja(array $p, int $dasar, bool $periksa = true): int
    {
        if ($periksa && $dasar < $p['min_belanja']) {
            return 0;
        }
        $n = $p['jenis'] === 'persen' ? intdiv($dasar * $p['nilai'] + 5000, 10000) : $p['nilai'];
        return min($n, $dasar, $p['maks_potongan'] ?? PHP_INT_MAX);
    }

    /**
     * Bagi sebuah jumlah menurut bobot tanpa ada rupiah yang hilang: sisa pembagian diberikan ke pecahan yang paling besar.
     * @param array<int, int> $bobot @return array<int, int>
     */
    public static function bagiRata(int $jumlah, array $bobot): array
    {
        $semua = array_sum($bobot);
        if ($semua === 0) {
            return array_map(static fn(): int => 0, $bobot);
        }
        $out = $pecahan = [];
        foreach ($bobot as $i => $b) {
            $out[$i] = intdiv($jumlah * $b, $semua);
            $pecahan[$i] = $jumlah * $b % $semua;
        }
        arsort($pecahan);
        $lebih = $jumlah - array_sum($out);
        foreach (array_keys($pecahan) as $i) {
            if ($lebih-- <= 0) {
                break;
            }
            $out[$i]++;
        }
        return $out;
    }

    public static function rupiah(int $n): string
    {
        return 'Rp' . number_format($n, 0, ',', '.');
    }
}
