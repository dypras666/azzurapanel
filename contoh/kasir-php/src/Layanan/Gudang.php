<?php
declare(strict_types=1);

namespace Kasir\Layanan;

use Kasir\Inti\Basis;
use Kasir\Inti\Galat;
use Kasir\Inti\Isian;
use Kasir\Inti\Toko;

/** Melihat stok, transfer antar gudang, dan opname. */
final class Gudang
{
    public function __construct(private readonly Toko $t)
    {
    }

    /** @return array<string, mixed> */
    public function milikCabang(int $id): array
    {
        $g = $this->t->db->baris('SELECT id, kode, nama, cabang_id FROM gudang WHERE id = ? AND aktif = 1', [$id]) ?? throw new Galat(404, 'Gudang tidak ada', 'gudang_id');
        $this->t->pelaku()->wajibCabang($g['cabang_id']);
        return $g;
    }

    /** @return array<string, mixed> */
    public function stok(Isian $q): array
    {
        $gudang = $this->milikCabang($q->bulat('gudang_id', 1))['id'];
        $syarat = ["p.jenis = 'barang'", 'v.aktif = 1'];
        $isi = [];
        if (($cari = $q->teks('cari', 60, '')) !== '') {
            $syarat[] = '(p.nama LIKE ? OR v.nama LIKE ? OR v.sku LIKE ?)';
            array_push($isi, "%$cari%", "%$cari%", "%$cari%");
        }
        if (($k = $q->bulatAtauKosong('kategori_id')) !== null) {
            $syarat[] = 'k.jalur LIKE ?';
            $isi[] = "%/$k/%";
        }
        $saring = $q->pilihan('saring', ['semua', 'tipis', 'kosong'], 'semua');
        $saring === 'tipis' && $syarat[] = 'COALESCE(s.jumlah, 0) <= p.stok_minimum';
        $saring === 'kosong' && $syarat[] = 'COALESCE(s.jumlah, 0) = 0';
        $hal = $q->bulat('halaman', 1, 10_000, 1);
        $dari = 'FROM varian v JOIN produk p ON p.id = v.produk_id JOIN kategori k ON k.id = p.kategori_id JOIN satuan u ON u.id = p.satuan_id LEFT JOIN stok s ON s.varian_id = v.id AND s.gudang_id = ? WHERE ' . implode(' AND ', $syarat);
        $db = $this->t->db;
        return ['jumlah' => $db->nilai("SELECT COUNT(*) $dari", [$gudang, ...$isi]), 'halaman' => $hal,
            'baris' => $db->semua("SELECT q.varian_id, q.sku, q.nama, q.kategori, q.satuan, q.stok_minimum, q.jumlah,
                (SELECT CAST(COALESCE(SUM(b.nilai_sisa), 0) AS SIGNED) FROM stok_batch b WHERE b.gudang_id = ? AND b.varian_id = q.varian_id AND b.sisa > 0) nilai,
                (SELECT MIN(b.kedaluwarsa) FROM stok_batch b WHERE b.gudang_id = ? AND b.varian_id = q.varian_id AND b.sisa > 0) kedaluwarsa
                FROM (SELECT v.id varian_id, v.sku, TRIM(CONCAT(p.nama, ' ', v.nama)) nama, k.nama kategori, u.kode satuan, p.stok_minimum, COALESCE(s.jumlah, 0) jumlah, p.nama urut $dari ORDER BY p.nama, v.id LIMIT 50 OFFSET " . ($hal - 1) * 50 . ') q ORDER BY q.urut, q.varian_id', [$gudang, $gudang, $gudang, ...$isi])];
    }

    /** Kartu stok satu varian: batch yang ada sekarang dan riwayat keluar masuknya. @return array<string, mixed> */
    public function kartu(int $varian, Isian $q): array
    {
        $gudang = $this->milikCabang($q->bulat('gudang_id', 1))['id'];
        $db = $this->t->db;
        $v = $db->baris("SELECT v.id, v.sku, TRIM(CONCAT(p.nama, ' ', v.nama)) nama, u.kode satuan, COALESCE(s.jumlah, 0) jumlah FROM varian v JOIN produk p ON p.id = v.produk_id JOIN satuan u ON u.id = p.satuan_id LEFT JOIN stok s ON s.varian_id = v.id AND s.gudang_id = ? WHERE v.id = ?", [$gudang, $varian]) ?? throw new Galat(404, 'Barang tidak ada');
        $v['batch'] = $db->semua('SELECT b.id, b.kode, b.kedaluwarsa, b.masuk, b.sisa, b.nilai_sisa, b.dibuat, m.nama pemasok FROM stok_batch b LEFT JOIN penerimaan_rinci r ON r.id = b.penerimaan_rinci_id LEFT JOIN penerimaan t ON t.id = r.penerimaan_id LEFT JOIN pembelian x ON x.id = t.pembelian_id LEFT JOIN pemasok m ON m.id = x.pemasok_id
            WHERE b.gudang_id = ? AND b.varian_id = ? AND b.sisa > 0 ORDER BY b.kedaluwarsa IS NULL, b.kedaluwarsa, b.id', [$gudang, $varian]);
        $v['mutasi'] = $db->semua('SELECT m.id, m.jenis, m.jumlah, m.nilai, m.saldo, m.sumber, m.sumber_id, m.waktu, b.kode batch FROM stok_mutasi m JOIN stok_batch b ON b.id = m.batch_id WHERE m.varian_id = ? AND m.gudang_id = ? ORDER BY m.id DESC LIMIT 100', [$varian, $gudang]);
        return $v;
    }

    /** @return list<array<string, mixed>> */
    public function daftarGudang(): array
    {
        $c = $this->t->pelaku()->cabangBoleh;
        return $this->t->db->semua('SELECT g.id, g.kode, g.nama, g.jenis, g.cabang_id, c.nama cabang FROM gudang g JOIN cabang c ON c.id = g.cabang_id WHERE g.aktif = 1 AND g.cabang_id IN (' . Basis::tanda(count($c)) . ') ORDER BY c.nama, g.nama', $c);
    }

    // ---- transfer ----

    /** Barang langsung keluar dari gudang asal, dan nilainya menunggu di akun persediaan dalam perjalanan sampai diterima. */
    public function kirim(Isian $isi): int
    {
        $db = $this->t->db;
        $dari = $this->milikCabang($isi->bulat('dari_id', 1));
        $ke = $db->baris('SELECT id, nama FROM gudang WHERE id = ? AND aktif = 1', [$isi->bulat('ke_id', 1)]) ?? throw new Galat(404, 'Gudang tujuan tidak ada', 'ke_id');
        $dari['id'] !== $ke['id'] || throw new Galat(400, 'Gudang asal dan tujuan tidak boleh sama', 'ke_id');
        $minta = [];
        foreach ($isi->daftar('barang', 1, 300) as $x) {
            $v = $x->bulat('varian_id', 1);
            $minta[$v] = ['varian' => $v, 'jumlah' => ($minta[$v]['jumlah'] ?? 0) + $x->bulat('jumlah', 1)];
        }
        return $db->transaksi(function () use ($db, $dari, $ke, $isi, $minta): int {
            $stok = $this->t->pakai(Stok::class);
            $ambil = $stok->rencana($dari['id'], $minta);
            $id = $db->tambah('transfer', ['nomor' => $this->t->nomor('TR'), 'dari_id' => $dari['id'], 'ke_id' => $ke['id'], 'pengirim_id' => $this->t->pelaku()->id, 'catatan' => $isi->teks('catatan', 200, ''), 'dikirim' => $this->t->waktu()]);
            $rinci = $batch = $gerak = [];
            foreach ($ambil as $v => $l) {
                $rinci[] = [$id, $v, $minta[$v]['jumlah'], array_sum(array_column($l, 'nilai'))];
            }
            $awal = $db->tambahBanyak('transfer_rinci', ['transfer_id', 'varian_id', 'jumlah', 'nilai'], $rinci);
            foreach (array_values($ambil) as $i => $l) {
                foreach ($l as $g) {
                    $batch[] = [$awal + $i, $g['batch'], $g['jumlah'], $g['nilai']];
                    $gerak[] = ['jumlah' => -$g['jumlah'], 'nilai' => -$g['nilai']] + $g;
                }
            }
            $db->tambahBanyak('transfer_batch', ['transfer_rinci_id', 'batch_id', 'jumlah', 'nilai'], $batch);
            $stok->terapkan($dari['id'], $gerak, 'kirim', 'transfer', $id);
            $nilai = array_sum(array_column($rinci, 3));
            $this->t->pakai(Jurnal::class)->catat($dari['cabang_id'], 'transfer', $id, "Kirim ke $ke[nama]", [Jurnal::DALAM_PERJALANAN => $nilai, Jurnal::PERSEDIAAN => -$nilai]);
            return $id;
        });
    }

    /** Terima kiriman. Yang kurang dari jumlah kirim dicatat sebagai selisih persediaan. */
    public function terima(int $id, Isian $isi): void
    {
        $db = $this->t->db;
        $db->transaksi(function () use ($db, $id, $isi): void {
            $x = $db->baris('SELECT x.id, x.nomor, x.ke_id, x.status, (SELECT g.cabang_id FROM gudang g WHERE g.id = x.ke_id) cabang_id, (SELECT g.nama FROM gudang g WHERE g.id = x.ke_id) ke, (SELECT g.cabang_id FROM gudang g WHERE g.id = x.dari_id) cabang_dari FROM transfer x WHERE x.id = ? FOR UPDATE', [$id]) ?? throw new Galat(404, 'Transfer tidak ada');
            $this->t->pelaku()->wajibCabang($x['cabang_id']);
            $x['status'] === 'dikirim' || throw new Galat(409, 'Transfer ini sudah diterima');
            $datang = [];
            foreach ($isi->daftarMenurut('barang', 'varian_id', 0) as $v => $b) {
                $datang[$v] = $b->bulat('diterima', 0);
            }
            $masuk = $ubah = [];
            $kirim = $terima = 0;
            $batch = [];
            foreach ($db->semua('SELECT t.transfer_rinci_id, t.jumlah, t.nilai, b.kode, b.kedaluwarsa FROM transfer_batch t JOIN transfer_rinci r ON r.id = t.transfer_rinci_id JOIN stok_batch b ON b.id = t.batch_id WHERE r.transfer_id = ? ORDER BY t.transfer_rinci_id, b.kedaluwarsa IS NULL, b.kedaluwarsa, b.id', [$id]) as $b) {
                $batch[$b['transfer_rinci_id']][] = $b;
            }
            foreach ($db->semua('SELECT id, varian_id, jumlah, nilai FROM transfer_rinci WHERE transfer_id = ? ORDER BY varian_id', [$id]) as $r) {
                $n = $datang[$r['varian_id']] ?? $r['jumlah'];
                $n <= $r['jumlah'] || throw new Galat(400, 'Yang diterima lebih banyak dari yang dikirim', 'barang');
                $n === $r['jumlah'] || $ubah[$r['id']] = $n;
                $kirim += $r['nilai'];
                foreach ($batch[$r['id']] as $b) {
                    $ambil = min($n, $b['jumlah']);
                    if ($ambil > 0) {
                        $nilai = Stok::bagian($b['nilai'], $ambil, $b['jumlah']);
                        $masuk[] = ['varian' => $r['varian_id'], 'jumlah' => $ambil, 'nilai' => $nilai, 'kedaluwarsa' => $b['kedaluwarsa'], 'kode' => $b['kode']];
                        $terima += $nilai;
                        $n -= $ambil;
                    }
                }
            }
            $this->t->pakai(Stok::class)->masuk($x['ke_id'], $masuk, 'terima', 'transfer', $id);
            $db->jalankan('UPDATE transfer_rinci SET diterima = jumlah WHERE transfer_id = ?', [$id]);
            foreach ($ubah as $r => $n) {
                $db->ubah('transfer_rinci', $r, ['diterima' => $n]);
            }
            $db->ubah('transfer', $id, ['status' => 'diterima', 'penerima_id' => $this->t->pelaku()->id, 'diterima' => $this->t->waktu()]);
            // Kalau pindah cabang, cabang asal menagih cabang tujuan lewat akun antar cabang, supaya neraca tiap cabang tetap benar.
            $jurnal = $this->t->pakai(Jurnal::class);
            $lawan = $x['cabang_dari'] === $x['cabang_id'] ? Jurnal::DALAM_PERJALANAN : Jurnal::ANTAR_CABANG;
            $jurnal->catat($x['cabang_id'], 'transfer', $id, "Terima $x[nomor]", [Jurnal::PERSEDIAAN => $terima, Jurnal::SELISIH_STOK => $kirim - $terima, $lawan => -$kirim]);
            if ($lawan === Jurnal::ANTAR_CABANG) {
                $jurnal->catat($x['cabang_dari'], 'transfer', $id, "$x[nomor] diterima $x[ke]", [Jurnal::ANTAR_CABANG => $kirim, Jurnal::DALAM_PERJALANAN => -$kirim]);
            }
        });
    }

    /** @return list<array<string, mixed>> */
    public function daftarTransfer(): array
    {
        $c = $this->t->pelaku()->cabang;
        return $this->t->db->semua('SELECT x.id, x.nomor, x.status, x.dikirim, x.diterima, a.nama dari, b.nama ke, b.cabang_id ke_cabang, p.nama pengirim, (SELECT COUNT(*) FROM transfer_rinci r WHERE r.transfer_id = x.id) barang, (SELECT CAST(COALESCE(SUM(r.nilai), 0) AS SIGNED) FROM transfer_rinci r WHERE r.transfer_id = x.id) nilai
            FROM transfer x JOIN gudang a ON a.id = x.dari_id JOIN gudang b ON b.id = x.ke_id JOIN pengguna p ON p.id = x.pengirim_id WHERE a.cabang_id = ? OR b.cabang_id = ? ORDER BY x.id DESC LIMIT 100', [$c, $c]);
    }

    /** @return array<string, mixed> */
    public function lihatTransfer(int $id): array
    {
        $db = $this->t->db;
        $x = $db->baris('SELECT x.id, x.nomor, x.status, x.catatan, x.dikirim, x.diterima, a.nama dari, a.cabang_id dari_cabang, b.nama ke, b.cabang_id ke_cabang FROM transfer x JOIN gudang a ON a.id = x.dari_id JOIN gudang b ON b.id = x.ke_id WHERE x.id = ?', [$id]) ?? throw new Galat(404, 'Transfer tidak ada');
        in_array($x['dari_cabang'], $this->t->pelaku()->cabangBoleh, true) || $this->t->pelaku()->wajibCabang($x['ke_cabang']);
        $x['barang'] = $db->semua("SELECT r.varian_id, r.jumlah, r.diterima, r.nilai, v.sku, u.kode satuan, TRIM(CONCAT(p.nama, ' ', v.nama)) nama FROM transfer_rinci r JOIN varian v ON v.id = r.varian_id JOIN produk p ON p.id = v.produk_id JOIN satuan u ON u.id = p.satuan_id WHERE r.transfer_id = ? ORDER BY r.id", [$id]);
        return $x;
    }

    // ---- opname ----

    public function opname(Isian $isi): int
    {
        $gudang = $this->milikCabang($isi->bulat('gudang_id', 1));
        $fisik = [];
        foreach ($isi->daftarMenurut('barang', 'varian_id', 1, 1000) as $v => $x) {
            $fisik[$v] = $x->bulat('fisik', 0);
        }
        $db = $this->t->db;
        return $db->transaksi(function () use ($db, $gudang, $fisik, $isi): int {
            $ada = $db->peta('SELECT varian_id, jumlah FROM stok WHERE gudang_id = ? AND varian_id IN (' . Basis::tanda(count($fisik)) . ')', [$gudang['id'], ...array_keys($fisik)]);
            $id = $db->tambah('opname', ['nomor' => $this->t->nomor('OP'), 'gudang_id' => $gudang['id'], 'pengguna_id' => $this->t->pelaku()->id, 'catatan' => $isi->teks('catatan', 200, ''), 'dibuat' => $this->t->waktu()]);
            $l = [];
            foreach ($fisik as $v => $n) {
                $l[] = [$id, $v, $ada[$v] ?? 0, $n];
            }
            $db->tambahBanyak('opname_rinci', ['opname_id', 'varian_id', 'tercatat', 'fisik'], $l);
            return $id;
        });
    }

    /**
     * Sahkan opname. Yang dipakai adalah selisih saat barang dihitung, jadi penjualan yang terjadi di antara menghitung dan
     * mengesahkan tidak ikut terhapus.
     */
    public function sahkan(int $id, bool $setuju): void
    {
        $db = $this->t->db;
        $db->transaksi(function () use ($db, $id, $setuju): void {
            $o = $db->baris('SELECT o.id, o.nomor, o.gudang_id, o.status, (SELECT g.cabang_id FROM gudang g WHERE g.id = o.gudang_id) cabang_id FROM opname o WHERE o.id = ? FOR UPDATE', [$id]) ?? throw new Galat(404, 'Opname tidak ada');
            $this->t->pelaku()->wajibCabang($o['cabang_id']);
            $o['status'] === 'hitung' || throw new Galat(409, 'Opname ini sudah selesai');
            $selesai = ['status' => $setuju ? 'sah' : 'batal', 'disahkan_id' => $this->t->pelaku()->id, 'selesai' => $this->t->waktu()];
            if (!$setuju) {
                $db->ubah('opname', $id, $selesai);
                return;
            }
            $kurang = $lebih = $nilai = [];
            foreach ($db->semua('SELECT varian_id, tercatat, fisik FROM opname_rinci WHERE opname_id = ? ORDER BY varian_id', [$id]) as $r) {
                $s = $r['fisik'] - $r['tercatat'];
                $nilai[$r['varian_id']] = [$s, 0];
                $s < 0 && $kurang[$r['varian_id']] = ['varian' => $r['varian_id'], 'jumlah' => -$s];
                $s > 0 && $lebih[$r['varian_id']] = $s;
            }
            $stok = $this->t->pakai(Stok::class);
            $stok->kunci($o['gudang_id'], array_keys($nilai)); // yang kurang dan yang lebih dikunci sekaligus, supaya urutannya sama dengan saat menjual
            $gerak = [];
            foreach ($stok->rencana($o['gudang_id'], $kurang) as $v => $l) {
                foreach ($l as $g) {
                    $gerak[] = ['jumlah' => -$g['jumlah'], 'nilai' => -$g['nilai']] + $g;
                    $nilai[$v][1] -= $g['nilai'];
                }
            }
            $masuk = [];
            foreach ($lebih as $v => $n) {
                $nilai[$v][1] = $stok->nilaiSatuan($o['gudang_id'], $v, $n);
                $masuk[] = ['varian' => $v, 'jumlah' => $n, 'nilai' => $nilai[$v][1], 'kode' => $o['nomor']];
            }
            $stok->terapkan($o['gudang_id'], $gerak, 'opname', 'opname', $id);
            $stok->masuk($o['gudang_id'], $masuk, 'opname', 'opname', $id);
            foreach ($nilai as $v => [$s, $n]) {
                $db->jalankan('UPDATE opname_rinci SET selisih = ?, nilai = ? WHERE opname_id = ? AND varian_id = ?', [$s, $n, $id, $v]);
            }
            $db->ubah('opname', $id, $selesai);
            $jumlah = array_sum(array_column($nilai, 1));
            $this->t->pakai(Jurnal::class)->catat($o['cabang_id'], 'opname', $id, "Selisih opname $o[nomor]", [Jurnal::PERSEDIAAN => $jumlah, Jurnal::SELISIH_STOK => -$jumlah]);
            $this->t->jejak('stok.opname', 'opname', $id, ['nilai' => $jumlah]);
        });
    }

    /** @return list<array<string, mixed>> */
    public function daftarOpname(): array
    {
        return $this->t->db->semua('SELECT o.id, o.nomor, o.status, o.dibuat, o.selesai, g.nama gudang, p.nama petugas, s.nama pengesah, (SELECT COUNT(*) FROM opname_rinci r WHERE r.opname_id = o.id) barang, (SELECT CAST(COALESCE(SUM(r.nilai), 0) AS SIGNED) FROM opname_rinci r WHERE r.opname_id = o.id) nilai
            FROM opname o JOIN gudang g ON g.id = o.gudang_id JOIN pengguna p ON p.id = o.pengguna_id LEFT JOIN pengguna s ON s.id = o.disahkan_id WHERE g.cabang_id = ? ORDER BY o.id DESC LIMIT 100', [$this->t->pelaku()->cabang]);
    }

    /** @return array<string, mixed> */
    public function lihatOpname(int $id): array
    {
        $db = $this->t->db;
        $o = $db->baris('SELECT o.*, g.nama gudang, g.cabang_id FROM opname o JOIN gudang g ON g.id = o.gudang_id WHERE o.id = ?', [$id]) ?? throw new Galat(404, 'Opname tidak ada');
        $this->t->pelaku()->wajibCabang($o['cabang_id']);
        $o['barang'] = $db->semua("SELECT r.varian_id, r.tercatat, r.fisik, CAST(r.fisik AS SIGNED) - r.tercatat selisih, r.nilai, v.sku, u.kode satuan, TRIM(CONCAT(p.nama, ' ', v.nama)) nama FROM opname_rinci r JOIN varian v ON v.id = r.varian_id JOIN produk p ON p.id = v.produk_id JOIN satuan u ON u.id = p.satuan_id WHERE r.opname_id = ? ORDER BY p.nama, v.id", [$id]);
        return $o;
    }
}
