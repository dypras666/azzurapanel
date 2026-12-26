<?php
declare(strict_types=1);

namespace Kasir\Layanan;

use Kasir\Inti\Basis;
use Kasir\Inti\Galat;
use Kasir\Inti\Isian;
use Kasir\Inti\Toko;
use PDOException;
use Throwable;

/** Produk, varian, satuan jual, barcode, dan harga. */
final class Katalog
{
    private const string NAMA = "TRIM(CONCAT(p.nama, ' ', v.nama))";

    public function __construct(private readonly Toko $t)
    {
    }

    /** Pencarian di layar kasir. Barcode yang cocok langsung memberi satu barang, selain itu setiap kata dicari di nama dan SKU. @return array<string, mixed> */
    public function cari(Isian $q): array
    {
        $db = $this->t->db;
        $gudang = $this->t->pakai(Gudang::class)->milikCabang($q->bulat('gudang_id', 1))['id'];
        $cari = $q->teks('cari', 60, '');
        $persis = $cari !== '' && preg_match('/^[0-9A-Za-z-]{6,40}$/', $cari) ? $db->nilai('SELECT varian_satuan_id FROM barcode WHERE kode = ?', [$cari]) : null;
        $syarat = ['v.aktif = 1', 'p.aktif = 1', $persis === null ? 'vs.utama = 1' : 'vs.id = ?'];
        $isi = [$gudang, $gudang];
        if ($persis !== null) {
            $isi[] = $persis;
        } else {
            foreach (array_slice(preg_split('/\s+/', $cari, -1, PREG_SPLIT_NO_EMPTY), 0, 5) as $kata) {
                $syarat[] = '(p.nama LIKE ? OR v.nama LIKE ? OR v.sku LIKE ?)';
                array_push($isi, "%$kata%", "%$kata%", "$kata%");
            }
            if (($k = $q->bulatAtauKosong('kategori_id')) !== null) {
                $syarat[] = 'k.jalur LIKE ?';
                $isi[] = "%/$k/%";
            }
        }
        // Barisnya dipilih dulu, baru harga dan stoknya dicari. Tanpa itu MariaDB menghitung harga dan stok semua barang sebelum mengambil 40 yang teratas.
        return ['persis' => $persis !== null, 'barang' => $db->semua("SELECT q.id, q.varian_id, q.isi, s.kode satuan, q.nama, q.sku, q.jenis,
            (SELECT h.harga FROM harga h WHERE h.varian_satuan_id = q.id AND h.daftar_harga_id = (SELECT MIN(d.id) FROM daftar_harga d WHERE d.utama = 1) ORDER BY h.jumlah_min LIMIT 1) harga,
            (SELECT COUNT(*) FROM varian_satuan x WHERE x.varian_id = q.varian_id) satuan_ada,
            CAST(CASE q.jenis WHEN 'jasa' THEN NULL WHEN 'barang' THEN COALESCE((SELECT z.jumlah FROM stok z WHERE z.gudang_id = ? AND z.varian_id = q.varian_id), 0)
                ELSE (SELECT MIN(COALESCE(z.jumlah, 0) DIV i.jumlah) FROM paket_isi i LEFT JOIN stok z ON z.gudang_id = ? AND z.varian_id = i.isi_varian_id WHERE i.paket_varian_id = q.varian_id) END AS SIGNED) stok
            FROM (SELECT vs.id, vs.varian_id, vs.isi, vs.satuan_id, " . self::NAMA . ' nama, v.sku, p.jenis, p.nama urut
                FROM produk p JOIN varian v ON v.produk_id = p.id JOIN varian_satuan vs ON vs.varian_id = v.id JOIN kategori k ON k.id = p.kategori_id
                WHERE ' . implode(' AND ', $syarat) . ' ORDER BY p.nama, v.id LIMIT 40) q JOIN satuan s ON s.id = q.satuan_id ORDER BY q.urut, q.varian_id', $isi)];
    }

    /** Pencarian barang untuk formulir pembelian, transfer, opname, promo, dan paket. @return list<array<string, mixed>> */
    public function cariVarian(Isian $q): array
    {
        $syarat = ["p.jenis = 'barang'", 'v.aktif = 1', 'p.aktif = 1'];
        $isi = [];
        $cari = $q->teks('cari', 60, '');
        foreach (array_slice(preg_split('/\s+/', $cari, -1, PREG_SPLIT_NO_EMPTY), 0, 5) as $kata) {
            $syarat[] = '(p.nama LIKE ? OR v.nama LIKE ? OR v.sku LIKE ? OR EXISTS (SELECT 1 FROM varian_satuan x JOIN barcode b ON b.varian_satuan_id = x.id WHERE x.varian_id = v.id AND b.kode = ?))';
            array_push($isi, "%$kata%", "%$kata%", "$kata%", $kata);
        }
        return $this->t->db->semua('SELECT q.id, q.sku, q.satuan, q.nama, (SELECT x.harga_terakhir FROM pemasok_varian x WHERE x.varian_id = q.id ORDER BY x.diperbarui DESC LIMIT 1) harga_beli
            FROM (SELECT v.id, v.sku, s.kode satuan, ' . self::NAMA . ' nama, p.nama urut FROM produk p JOIN varian v ON v.produk_id = p.id JOIN satuan s ON s.id = p.satuan_id WHERE ' . implode(' AND ', $syarat) . ' ORDER BY p.nama, v.id LIMIT 20) q ORDER BY q.urut, q.id', $isi);
    }

    /** Semua satuan jual sebuah varian beserta harganya. @return list<array<string, mixed>> */
    public function satuanVarian(int $varian): array
    {
        $l = $this->t->db->semua('SELECT vs.id, vs.varian_id, vs.isi, vs.utama, s.kode satuan, s.nama, ' . self::NAMA . ' barang FROM varian_satuan vs JOIN satuan s ON s.id = vs.satuan_id JOIN varian v ON v.id = vs.varian_id JOIN produk p ON p.id = v.produk_id WHERE vs.varian_id = ? ORDER BY vs.isi', [$varian]);
        $harga = $this->t->db->semua('SELECT h.varian_satuan_id, h.jumlah_min, h.harga, d.kode daftar FROM harga h JOIN daftar_harga d ON d.id = h.daftar_harga_id JOIN varian_satuan vs ON vs.id = h.varian_satuan_id WHERE vs.varian_id = ? ORDER BY d.utama DESC, d.id, h.jumlah_min', [$varian]);
        foreach ($l as &$s) {
            $s['harga'] = array_values(array_filter($harga, static fn(array $h): bool => $h['varian_satuan_id'] === $s['id']));
        }
        return $l;
    }

    /** @return array<string, mixed> */
    public function daftar(Isian $q): array
    {
        $syarat = [$q->ya('nonaktif') ? 'p.aktif = 0' : 'p.aktif = 1'];
        $isi = [];
        if (($cari = $q->teks('cari', 60, '')) !== '') {
            $syarat[] = '(p.nama LIKE ? OR p.kode LIKE ? OR EXISTS (SELECT 1 FROM varian v WHERE v.produk_id = p.id AND v.sku LIKE ?))';
            array_push($isi, "%$cari%", "$cari%", "$cari%");
        }
        if (($k = $q->bulatAtauKosong('kategori_id')) !== null) {
            $syarat[] = 'k.jalur LIKE ?';
            $isi[] = "%/$k/%";
        }
        $hal = $q->bulat('halaman', 1, 10_000, 1);
        $dari = 'FROM produk p JOIN kategori k ON k.id = p.kategori_id LEFT JOIN merek m ON m.id = p.merek_id WHERE ' . implode(' AND ', $syarat);
        $db = $this->t->db;
        return ['jumlah' => $db->nilai("SELECT COUNT(*) $dari", $isi), 'halaman' => $hal,
            'baris' => $db->semua("SELECT p.id, p.kode, p.nama, p.jenis, k.nama kategori, m.nama merek, (SELECT COUNT(*) FROM varian v WHERE v.produk_id = p.id AND v.aktif = 1) varian,
                (SELECT MIN(h.harga) FROM varian v JOIN varian_satuan s ON s.varian_id = v.id AND s.utama = 1 JOIN harga h ON h.varian_satuan_id = s.id JOIN daftar_harga d ON d.id = h.daftar_harga_id AND d.utama = 1 WHERE v.produk_id = p.id) harga,
                (SELECT CAST(COALESCE(SUM(t.jumlah), 0) AS SIGNED) FROM varian v JOIN stok t ON t.varian_id = v.id WHERE v.produk_id = p.id) stok $dari ORDER BY p.nama, p.id LIMIT 50 OFFSET " . ($hal - 1) * 50, $isi)];
    }

    /** @return array<string, mixed> */
    public function lihat(int $id): array
    {
        $db = $this->t->db;
        $p = $db->baris('SELECT p.*, k.nama kategori, m.nama merek FROM produk p JOIN kategori k ON k.id = p.kategori_id LEFT JOIN merek m ON m.id = p.merek_id WHERE p.id = ?', [$id]) ?? throw new Galat(404, 'Produk tidak ada');
        $kelompok = static function (array $l, string $k): array {
            $out = [];
            foreach ($l as $x) {
                $out[$x[$k]][] = $x;
            }
            return $out;
        };
        $dariProduk = 'JOIN varian v ON v.id = vs.varian_id WHERE v.produk_id = ?';
        $harga = $kelompok($db->semua("SELECT h.varian_satuan_id, h.daftar_harga_id, h.jumlah_min, h.harga FROM harga h JOIN varian_satuan vs ON vs.id = h.varian_satuan_id $dariProduk ORDER BY h.daftar_harga_id, h.jumlah_min", [$id]), 'varian_satuan_id');
        $barcode = $kelompok($db->semua("SELECT b.varian_satuan_id, b.kode FROM barcode b JOIN varian_satuan vs ON vs.id = b.varian_satuan_id $dariProduk", [$id]), 'varian_satuan_id');
        $satuan = $kelompok($db->semua("SELECT vs.id, vs.varian_id, vs.satuan_id, vs.isi, vs.utama, s.kode FROM varian_satuan vs JOIN satuan s ON s.id = vs.satuan_id $dariProduk ORDER BY vs.isi", [$id]), 'varian_id');
        $atribut = $kelompok($db->semua('SELECT x.varian_id, x.nilai_id, a.nama atribut, n.nilai FROM varian_atribut x JOIN atribut_nilai n ON n.id = x.nilai_id JOIN atribut a ON a.id = n.atribut_id JOIN varian v ON v.id = x.varian_id WHERE v.produk_id = ? ORDER BY a.id', [$id]), 'varian_id');
        $paket = $kelompok($db->semua('SELECT i.paket_varian_id, i.isi_varian_id varian_id, i.jumlah, ' . self::NAMA . ' nama FROM paket_isi i JOIN varian x ON x.id = i.paket_varian_id JOIN varian v ON v.id = i.isi_varian_id JOIN produk p ON p.id = v.produk_id WHERE x.produk_id = ?', [$id]), 'paket_varian_id');
        $p['varian'] = $db->semua('SELECT v.id, v.sku, v.nama, v.aktif, (SELECT CAST(COALESCE(SUM(s.jumlah), 0) AS SIGNED) FROM stok s WHERE s.varian_id = v.id) stok FROM varian v WHERE v.produk_id = ? ORDER BY v.id', [$id]);
        foreach ($p['varian'] as &$v) {
            $v['atribut'] = $atribut[$v['id']] ?? [];
            $v['paket'] = $paket[$v['id']] ?? [];
            $v['satuan'] = array_map(static fn(array $s): array => $s + ['barcode' => array_column($barcode[$s['id']] ?? [], 'kode'), 'harga' => $harga[$s['id']] ?? []], $satuan[$v['id']] ?? []);
        }
        return $p;
    }

    /** Simpan produk beserta semua varian, satuan, barcode, harga, dan isi paketnya sekaligus. */
    public function simpan(?int $id, Isian $isi): int
    {
        $db = $this->t->db;
        $data = ['kategori_id' => $isi->bulat('kategori_id', 1), 'merek_id' => $isi->bulatAtauKosong('merek_id'), 'pajak_id' => $isi->bulat('pajak_id', 1), 'satuan_id' => $isi->bulat('satuan_id', 1), 'kode' => strtoupper($isi->teks('kode', 30)), 'nama' => $isi->teks('nama', 120),
            'ket' => $isi->teks('ket', 500, ''), 'jenis' => $isi->pilihan('jenis', ['barang', 'jasa', 'paket'], 'barang'), 'stok_minimum' => $isi->bulat('stok_minimum', 0, 1_000_000_000, 0), 'aktif' => $isi->ya('aktif', true)];
        $varian = $isi->daftar('varian', 1, 200);
        try {
            return $db->transaksi(function () use ($db, $id, $data, $varian): int {
                if ($id === null) {
                    $id = $db->tambah('produk', $data + ['dibuat' => $this->t->waktu()]);
                } else {
                    $lama = $db->baris('SELECT jenis, satuan_id FROM produk WHERE id = ? FOR UPDATE', [$id]) ?? throw new Galat(404, 'Produk tidak ada');
                    if (($lama['jenis'] !== $data['jenis'] || $lama['satuan_id'] !== $data['satuan_id']) && $db->nilai('SELECT 1 FROM stok_mutasi m JOIN varian v ON v.id = m.varian_id WHERE v.produk_id = ? LIMIT 1', [$id]) !== null) {
                        throw new Galat(409, 'Jenis dan satuan dasar tidak bisa diganti karena produk ini sudah punya riwayat stok');
                    }
                    $db->ubah('produk', $id, $data);
                    // Dilepas semua dulu, supaya barcode bisa pindah satuan atau varian di dalam produk yang sama.
                    $db->jalankan('DELETE b FROM barcode b JOIN varian_satuan vs ON vs.id = b.varian_satuan_id JOIN varian v ON v.id = vs.varian_id WHERE v.produk_id = ?', [$id]);
                }
                $punya = array_flip($db->kolom('SELECT id FROM varian WHERE produk_id = ?', [$id]));
                foreach ($varian as $v) {
                    $vid = $v->bulatAtauKosong('id');
                    $kolom = ['sku' => strtoupper($v->teks('sku', 40)), 'nama' => $v->teks('nama', 80, ''), 'aktif' => $v->ya('aktif', true)];
                    if ($vid === null) {
                        $vid = $db->tambah('varian', $kolom + ['produk_id' => $id]);
                    } else {
                        isset($punya[$vid]) || throw new Galat(404, 'Varian itu bukan milik produk ini', 'varian');
                        $db->ubah('varian', $vid, $kolom);
                        unset($punya[$vid]);
                    }
                    $db->jalankan('DELETE FROM varian_atribut WHERE varian_id = ?', [$vid]);
                    $db->tambahBanyak('varian_atribut', ['varian_id', 'nilai_id'], array_map(static fn(int $n): array => [$vid, $n], $v->daftarId('atribut')));
                    $this->simpanSatuan($vid, $data['satuan_id'], $v->daftar('satuan', 1, 12));
                    $this->simpanPaket($vid, $data['jenis'], $v);
                }
                foreach (array_keys($punya) as $vid) { // varian yang dibuang dari formulir dinonaktifkan, karena riwayatnya masih dipakai
                    $db->ubah('varian', $vid, ['aktif' => 0]);
                }
                $this->t->jejak('produk.simpan', 'produk', $id, ['nama' => $data['nama']]);
                return $id;
            });
        } catch (Throwable $e) {
            throw match (true) {
                Basis::kembar($e, 'produk_kode') => new Galat(409, "Kode produk $data[kode] sudah dipakai", 'kode'),
                Basis::kembar($e, 'varian_sku') => new Galat(409, 'Ada SKU yang sudah dipakai produk lain', 'varian'),
                $e instanceof PDOException && ($e->errorInfo[1] ?? 0) === 1452 => new Galat(400, 'Kategori, merek, pajak, satuan, atau atribut yang dipilih sudah tidak ada'),
                default => $e,
            };
        }
    }

    /** @param list<string> $kode */
    private function simpanBarcode(int $vs, array $kode): void
    {
        $db = $this->t->db;
        if ($kode !== [] && ($x = $db->baris('SELECT b.kode, ' . self::NAMA . ' nama FROM barcode b JOIN varian_satuan vs ON vs.id = b.varian_satuan_id JOIN varian v ON v.id = vs.varian_id JOIN produk p ON p.id = v.produk_id WHERE b.kode IN (' . Basis::tanda(count($kode)) . ') LIMIT 1', $kode)) !== null) {
            throw new Galat(409, "Barcode $x[kode] sudah dipakai $x[nama]", 'varian');
        }
        try {
            $db->tambahBanyak('barcode', ['kode', 'varian_satuan_id'], array_map(static fn(string $k): array => [$k, $vs], $kode));
        } catch (Throwable $e) { // didahului orang lain di antara pemeriksaan dan penyimpanan
            throw Basis::kembar($e) ? new Galat(409, 'Ada barcode yang sudah dipakai barang lain', 'varian') : $e;
        }
    }

    /** @param list<Isian> $satuan */
    private function simpanSatuan(int $varian, int $dasar, array $satuan): void
    {
        $db = $this->t->db;
        $lama = [];
        foreach ($db->semua('SELECT id, satuan_id, isi FROM varian_satuan WHERE varian_id = ?', [$varian]) as $s) {
            $lama[$s['satuan_id']] = $s;
        }
        $utama = 0;
        $dasarAda = false;
        foreach ($satuan as $s) {
            $sid = $s->bulat('satuan_id', 1);
            $isi = $s->bulat('isi', 1, 1_000_000, 1);
            $u = $s->ya('utama');
            $utama += (int) $u;
            $dasarAda = $dasarAda || $sid === $dasar;
            if ($sid === $dasar && $isi !== 1) {
                throw new Galat(400, 'Isi satuan dasar harus 1', 'varian');
            }
            if (!isset($lama[$sid])) {
                $vs = $db->tambah('varian_satuan', ['varian_id' => $varian, 'satuan_id' => $sid, 'isi' => $isi, 'utama' => $u]);
            } else {
                $vs = $lama[$sid]['id'];
                if ($lama[$sid]['isi'] !== $isi && $db->nilai('SELECT 1 FROM pembelian_rinci WHERE varian_satuan_id = ? UNION ALL SELECT 1 FROM penjualan_rinci WHERE varian_satuan_id = ? LIMIT 1', [$vs, $vs]) !== null) {
                    throw new Galat(409, 'Isi satuan yang sudah pernah dipakai transaksi tidak bisa diganti. Tambah satuan baru', 'varian');
                }
                $db->ubah('varian_satuan', $vs, ['isi' => $isi, 'utama' => $u]);
                unset($lama[$sid]);
            }
            $this->simpanBarcode($vs, array_values(array_unique(array_filter(array_map(static fn(Isian $b): string => $b->teks('kode', 40), $s->daftar('barcode', 0, 10))))));
            $harga = [];
            foreach ($s->daftar('harga', 0, 40) as $h) {
                $harga[$h->bulat('daftar_harga_id', 1) . ':' . $h->bulat('jumlah_min', 1, 1_000_000, 1)] = $h->bulat('harga', 0, 100_000_000_000);
            }
            $this->aturHarga($vs, $harga);
        }
        if ($utama !== 1 || !$dasarAda) {
            throw new Galat(400, 'Setiap varian butuh satuan dasarnya dan tepat satu satuan utama', 'varian');
        }
        foreach ($lama as $s) {
            try {
                $db->jalankan('DELETE FROM varian_satuan WHERE id = ?', [$s['id']]);
            } catch (PDOException) {
                throw new Galat(409, 'Satuan yang sudah pernah dipakai transaksi tidak bisa dihapus', 'varian');
            }
        }
    }

    /** Samakan harga sebuah satuan jual dengan $baru dan catat tiap perubahannya. @param array<string, int> $baru "daftar:jumlah_min" ke harga */
    private function aturHarga(int $vs, array $baru): void
    {
        $db = $this->t->db;
        $lama = $db->peta("SELECT CONCAT(daftar_harga_id, ':', jumlah_min), harga FROM harga WHERE varian_satuan_id = ?", [$vs]);
        $riwayat = $simpan = [];
        foreach ($baru + $lama as $k => $_) {
            $l = $lama[$k] ?? null;
            $b = $baru[$k] ?? null;
            if ($l === $b) {
                continue;
            }
            [$daftar, $min] = array_map(intval(...), explode(':', (string) $k));
            $riwayat[] = [$vs, $daftar, $min, $l, $b, $this->t->pelaku?->id, $this->t->waktu()];
            if ($b === null) {
                $db->jalankan('DELETE FROM harga WHERE varian_satuan_id = ? AND daftar_harga_id = ? AND jumlah_min = ?', [$vs, $daftar, $min]);
            } else {
                $simpan[] = [$vs, $daftar, $min, $b];
            }
        }
        if ($riwayat !== []) {
            $this->t->pelaku()->wajib('harga.ubah');
            $db->tambahBanyak('harga', ['varian_satuan_id', 'daftar_harga_id', 'jumlah_min', 'harga'], $simpan, 'ON DUPLICATE KEY UPDATE harga = VALUES(harga)');
            $db->tambahBanyak('riwayat_harga', ['varian_satuan_id', 'daftar_harga_id', 'jumlah_min', 'lama', 'baru', 'pengguna_id', 'waktu'], $riwayat);
        }
    }

    private function simpanPaket(int $varian, string $jenis, Isian $v): void
    {
        $db = $this->t->db;
        $db->jalankan('DELETE FROM paket_isi WHERE paket_varian_id = ?', [$varian]);
        if ($jenis !== 'paket') {
            return;
        }
        $isi = [];
        foreach ($v->daftar('paket', 1, 50) as $x) {
            $isi[$x->bulat('varian_id', 1)] = $x->bulat('jumlah', 1, 100_000);
        }
        if ($db->nilai("SELECT COUNT(*) FROM varian v JOIN produk p ON p.id = v.produk_id WHERE p.jenis = 'barang' AND v.id IN (" . Basis::tanda(count($isi)) . ')', array_keys($isi)) !== count($isi)) {
            throw new Galat(400, 'Isi paket harus barang biasa, bukan jasa atau paket lain', 'varian');
        }
        $db->tambahBanyak('paket_isi', ['paket_varian_id', 'isi_varian_id', 'jumlah'], array_map(static fn(int $i, int $n): array => [$varian, $i, $n], array_keys($isi), $isi));
    }

    /**
     * Naikkan atau turunkan harga satu kategori sekaligus. Dengan coba = true hanya dihitung, belum disimpan.
     * @return array<string, mixed>
     */
    public function hargaMassal(Isian $isi): array
    {
        $db = $this->t->db;
        $kategori = $isi->bulat('kategori_id', 1);
        $daftar = $isi->bulat('daftar_harga_id', 1);
        $bp = $isi->bulat('persen_bp', -9000, 50000);
        $bulat = $isi->bulat('bulat', 1, 100_000, 100);
        return $db->transaksi(function () use ($db, $isi, $kategori, $daftar, $bp, $bulat): array {
            $isi->ya('coba') || $db->kolom('SELECT id FROM harga WHERE daftar_harga_id = ? ORDER BY id FOR UPDATE', [$daftar]);
            $l = $db->semua('SELECT h.id, h.varian_satuan_id, h.jumlah_min, h.harga lama, ' . self::NAMA . ' nama, s.kode satuan FROM harga h JOIN varian_satuan vs ON vs.id = h.varian_satuan_id JOIN satuan s ON s.id = vs.satuan_id JOIN varian v ON v.id = vs.varian_id JOIN produk p ON p.id = v.produk_id JOIN kategori k ON k.id = p.kategori_id
                WHERE h.daftar_harga_id = ? AND k.jalur LIKE ? AND p.aktif = 1 ORDER BY h.id', [$daftar, "%/$kategori/%"]);
            foreach ($l as &$h) {
                $b = $h['lama'] < $bulat ? 1 : $bulat; // harga per gram yang lebih kecil dari pembulatannya cukup dibulatkan ke rupiah
                $h['baru'] = max($b, intdiv(intdiv($h['lama'] * (10000 + $bp) * 2 + 10000, 20000) + intdiv($b, 2), $b) * $b);
            }
            unset($h);
            $ubah = array_values(array_filter($l, static fn(array $h): bool => $h['baru'] !== $h['lama']));
            if (!$isi->ya('coba')) {
                foreach (array_chunk($ubah, 500) as $sebagian) {
                    $db->geser('harga', 'id', array_column(array_map(static fn(array $h): array => [$h['id'], ['harga' => $h['baru'] - $h['lama']]], $sebagian), 1, 0));
                    $db->tambahBanyak('riwayat_harga', ['varian_satuan_id', 'daftar_harga_id', 'jumlah_min', 'lama', 'baru', 'pengguna_id', 'waktu'], array_map(fn(array $h): array => [$h['varian_satuan_id'], $daftar, $h['jumlah_min'], $h['lama'], $h['baru'], $this->t->pelaku()->id, $this->t->waktu()], $sebagian));
                }
                $this->t->jejak('harga.massal', 'kategori', $kategori, ['persen_bp' => $bp, 'jumlah' => count($ubah)]);
            }
            return ['diperiksa' => count($l), 'berubah' => count($ubah), 'contoh' => array_slice($ubah, 0, 50)];
        });
    }

    /** @return list<array<string, mixed>> */
    public function riwayatHarga(int $produk): array
    {
        return $this->t->db->semua('SELECT r.waktu, r.jumlah_min, r.lama, r.baru, d.nama daftar, s.kode satuan, v.sku, g.nama oleh FROM riwayat_harga r JOIN varian_satuan vs ON vs.id = r.varian_satuan_id JOIN satuan s ON s.id = vs.satuan_id JOIN varian v ON v.id = vs.varian_id JOIN daftar_harga d ON d.id = r.daftar_harga_id LEFT JOIN pengguna g ON g.id = r.pengguna_id
            WHERE v.produk_id = ? ORDER BY r.id DESC LIMIT 100', [$produk]);
    }

    /** Pilihan untuk formulir. @return array<string, list<array<string, mixed>>> */
    public function pilihan(): array
    {
        $db = $this->t->db;
        $nilai = [];
        foreach ($db->semua('SELECT id, atribut_id, nilai FROM atribut_nilai ORDER BY atribut_id, id') as $n) {
            $nilai[$n['atribut_id']][] = $n;
        }
        return ['kategori' => $db->semua('SELECT id, induk_id, nama, jalur, (SELECT COUNT(*) FROM produk p WHERE p.kategori_id = kategori.id AND p.aktif = 1) produk FROM kategori ORDER BY urutan, nama'),
            'merek' => $db->semua('SELECT id, nama FROM merek ORDER BY nama'), 'satuan' => $db->semua('SELECT id, kode, nama FROM satuan ORDER BY id'), 'pajak' => $db->semua('SELECT id, kode, nama, persen_bp, termasuk FROM pajak ORDER BY id'),
            'daftar_harga' => $db->semua('SELECT id, kode, nama, utama FROM daftar_harga ORDER BY utama DESC, id'), 'tingkat' => $db->semua('SELECT id, nama, pengali_poin_bp FROM tingkat_member ORDER BY id'),
            'atribut' => array_map(static fn(array $a): array => $a + ['nilai' => $nilai[$a['id']] ?? []], $db->semua('SELECT id, nama FROM atribut ORDER BY id')),
            'metode' => $db->semua('SELECT id, kode, nama, jenis FROM metode_bayar WHERE aktif = 1 ORDER BY id')];
    }

    public function simpanKategori(?int $id, Isian $isi): int
    {
        $db = $this->t->db;
        $data = ['nama' => $isi->teks('nama', 60), 'induk_id' => $isi->bulatAtauKosong('induk_id'), 'urutan' => $isi->bulat('urutan', -1000, 1000, 0)];
        return $db->transaksi(function () use ($db, $id, $data): int {
            $induk = $data['induk_id'] === null ? '/' : ($db->nilai('SELECT jalur FROM kategori WHERE id = ? FOR UPDATE', [$data['induk_id']]) ?? throw new Galat(404, 'Kategori induk tidak ada', 'induk_id'));
            if (substr_count($induk, '/') > 6) {
                throw new Galat(400, 'Kategori paling dalam enam tingkat', 'induk_id');
            }
            if ($id === null) {
                $id = $db->tambah('kategori', $data);
                $db->ubah('kategori', $id, ['jalur' => "$induk$id/"]);
                return $id;
            }
            $lama = $db->nilai('SELECT jalur FROM kategori WHERE id = ? FOR UPDATE', [$id]) ?? throw new Galat(404, 'Kategori tidak ada');
            if (str_contains($induk, "/$id/")) {
                throw new Galat(400, 'Kategori tidak bisa dipindah ke bawah dirinya sendiri', 'induk_id');
            }
            $db->ubah('kategori', $id, $data);
            $db->jalankan('UPDATE kategori SET jalur = CONCAT(?, SUBSTRING(jalur, ?)) WHERE jalur LIKE ?', ["$induk$id/", strlen($lama) + 1, "$lama%"]);
            return $id;
        });
    }

    /** Merek, satuan, dan nilai atribut cukup ditambah lewat nama. @return array{id: int} */
    public function tambahPilihan(Isian $isi): array
    {
        $jenis = $isi->pilihan('jenis', ['merek', 'satuan', 'atribut', 'atribut_nilai']);
        $nama = $isi->teks('nama', 40);
        $data = match ($jenis) {
            'merek', 'atribut' => ['nama' => $nama],
            'satuan' => ['kode' => strtoupper($isi->teks('kode', 10)), 'nama' => $nama],
            'atribut_nilai' => ['atribut_id' => $isi->bulat('atribut_id', 1), 'nilai' => $nama],
        };
        try {
            return ['id' => $this->t->db->tambah($jenis, $data)];
        } catch (Throwable $e) {
            throw Basis::kembar($e) ? new Galat(409, "$nama sudah ada", 'nama') : $e;
        }
    }
}
