<?php
declare(strict_types=1);

namespace Kasir\Layanan;

use Kasir\Inti\Galat;
use Kasir\Inti\Isian;
use Kasir\Inti\Toko;

/** Pesanan ke pemasok, penerimaan barang (boleh bertahap), hutang, dan retur ke pemasok. */
final class Pembelian
{
    public function __construct(private readonly Toko $t)
    {
    }

    public function buat(Isian $isi): int
    {
        $db = $this->t->db;
        $pemasok = $db->nilai('SELECT id FROM pemasok WHERE id = ? AND aktif = 1', [$isi->bulat('pemasok_id', 1)]) ?? throw new Galat(404, 'Pemasok tidak ada', 'pemasok_id');
        $gudang = $this->t->pakai(Gudang::class)->milikCabang($isi->bulat('gudang_id', 1));
        $baris = [];
        $total = 0;
        foreach ($isi->daftarMenurut('barang', 'id') as $id => $x) {
            $baris[$id] = [$x->bulat('jumlah', 1, 1_000_000), $x->bulat('harga', 0, 10_000_000_000), $x->bulat('pajak_bp', 0, 10000, 0)];
            $total += self::jumlahkan(...$baris[$id])[2];
        }
        return $db->transaksi(function () use ($db, $pemasok, $gudang, $isi, $baris, $total): int {
            $id = $db->tambah('pembelian', ['nomor' => $this->t->nomor('PB'), 'pemasok_id' => $pemasok, 'gudang_id' => $gudang['id'], 'pengguna_id' => $this->t->pelaku()->id, 'status' => $isi->ya('pesan') ? 'dipesan' : 'draf',
                'total' => $total, 'catatan' => $isi->teks('catatan', 200, ''), 'tanggal' => $this->t->tanggal(), 'dibuat' => $this->t->waktu()]);
            $l = [];
            foreach ($baris as $vs => [$n, $harga, $bp]) {
                $l[] = [$id, $vs, $n, $harga, $bp];
            }
            $db->tambahBanyak('pembelian_rinci', ['pembelian_id', 'varian_satuan_id', 'jumlah', 'harga', 'pajak_bp'], $l);
            return $id;
        });
    }

    public function ubahStatus(int $id, string $status): void
    {
        $dari = $status === 'dipesan' ? ['draf'] : ['draf', 'dipesan'];
        $db = $this->t->db;
        $db->transaksi(function () use ($db, $id, $status, $dari): void {
            $p = $this->kunci($id);
            in_array($p['status'], $dari, true) || throw new Galat(409, "Pesanan ini sudah $p[status]");
            $db->ubah('pembelian', $id, ['status' => $status]);
        });
    }

    /** Terima barang. Tiap baris menjadi batch baru dengan tanggal kedaluwarsanya sendiri, dan nilainya menjadi hutang. */
    public function terima(int $id, Isian $isi): int
    {
        $db = $this->t->db;
        return $db->transaksi(function () use ($db, $id, $isi): int {
            $p = $this->kunci($id);
            in_array($p['status'], ['dipesan', 'sebagian'], true) || throw new Galat(409, $p['status'] === 'draf' ? 'Pesanan ini masih draf. Kirim pesanannya dulu' : "Pesanan ini sudah $p[status]");
            $rinci = [];
            foreach ($db->semua('SELECT r.id, r.jumlah, r.diterima, r.harga, r.pajak_bp, vs.varian_id, vs.isi, TRIM(CONCAT(p.nama, \' \', v.nama)) nama FROM pembelian_rinci r JOIN varian_satuan vs ON vs.id = r.varian_satuan_id JOIN varian v ON v.id = vs.varian_id JOIN produk p ON p.id = v.produk_id WHERE r.pembelian_id = ?', [$id]) as $r) {
                $rinci[$r['id']] = $r;
            }
            $masuk = $baris = $ubah = $harga = [];
            $nilai = $pajak = 0;
            foreach ($isi->daftar('barang', 1, 300) as $x) {
                $r = $rinci[$x->bulat('rinci_id', 1)] ?? throw new Galat(404, 'Barang itu tidak ada di pesanan ini', 'barang');
                $n = $x->bulat('jumlah', 1, 1_000_000);
                if ($r['diterima'] + $n > $r['jumlah']) {
                    throw new Galat(409, "$r[nama] tinggal " . ($r['jumlah'] - $r['diterima']) . ' yang belum diterima', 'barang');
                }
                $rinci[$r['id']]['diterima'] += $n;
                [$v, $t] = self::jumlahkan($n, $r['harga'], $r['pajak_bp']);
                $baris[] = [$r['id'], $r['varian_id'], $n, $n * $r['isi'], $v, $t];
                $masuk[] = ['varian' => $r['varian_id'], 'jumlah' => $n * $r['isi'], 'nilai' => $v, 'kedaluwarsa' => $x->tanggalAtauKosong('kedaluwarsa'), 'kode' => $x->teks('kode', 40, '')];
                $ubah[$r['id']]['diterima'] = ($ubah[$r['id']]['diterima'] ?? 0) + $n;
                $harga[$r['varian_id']] = [$p['pemasok_id'], $r['varian_id'], intdiv($r['harga'], $r['isi']), $this->t->waktu()];
                $nilai += $v;
                $pajak += $t;
            }
            $tid = $db->tambah('penerimaan', ['nomor' => $this->t->nomor('TB'), 'pembelian_id' => $id, 'gudang_id' => $p['gudang_id'], 'pengguna_id' => $this->t->pelaku()->id, 'faktur' => $isi->teks('faktur', 60, ''), 'nilai' => $nilai, 'pajak' => $pajak, 'waktu' => $this->t->waktu()]);
            $awal = $db->tambahBanyak('penerimaan_rinci', ['penerimaan_id', 'pembelian_rinci_id', 'varian_id', 'jumlah', 'jumlah_dasar', 'nilai', 'pajak'], array_map(static fn(array $b): array => [$tid, ...$b], $baris));
            foreach ($masuk as $i => $_) {
                $masuk[$i]['penerimaan'] = $awal + $i;
            }
            $this->t->pakai(Stok::class)->masuk($p['gudang_id'], $masuk, 'beli', 'penerimaan', $tid);
            $db->geser('pembelian_rinci', 'id', $ubah);
            $db->tambahBanyak('pemasok_varian', ['pemasok_id', 'varian_id', 'harga_terakhir', 'diperbarui'], array_values($harga), 'ON DUPLICATE KEY UPDATE harga_terakhir = VALUES(harga_terakhir), diperbarui = VALUES(diperbarui)');
            $selesai = array_filter($rinci, static fn(array $r): bool => $r['diterima'] < $r['jumlah']) === [];
            $db->ubah('pembelian', $id, ['status' => $selesai ? 'selesai' : 'sebagian']);
            if ($nilai + $pajak > 0) {
                $db->tambah('hutang', ['penerimaan_id' => $tid, 'pemasok_id' => $p['pemasok_id'], 'jumlah' => $nilai + $pajak, 'sisa' => $nilai + $pajak, 'jatuh_tempo' => $this->t->kini()->modify("+$p[tempo_hari] days")->format('Y-m-d')]);
            }
            $this->t->pakai(Jurnal::class)->catat($p['cabang_id'], 'penerimaan', $tid, "Terima barang $p[nomor]", [Jurnal::PERSEDIAAN => $nilai, Jurnal::PPN_MASUKAN => $pajak, Jurnal::HUTANG => -$nilai - $pajak]);
            return $tid;
        });
    }

    /** Kembalikan barang ke pemasok. Nilainya mengurangi hutang, dan kalau hutangnya sudah lunas menjadi klaim ke pemasok. */
    public function retur(int $penerimaan, Isian $isi): int
    {
        $db = $this->t->db;
        $alasan = $isi->teks('alasan', 160);
        return $db->transaksi(function () use ($db, $penerimaan, $isi, $alasan): int {
            $t = $db->baris('SELECT t.id, t.nomor, t.gudang_id, (SELECT g.cabang_id FROM gudang g WHERE g.id = t.gudang_id) cabang_id FROM penerimaan t WHERE t.id = ? FOR UPDATE', [$penerimaan]) ?? throw new Galat(404, 'Penerimaan tidak ada');
            $this->t->pelaku()->wajibCabang($t['cabang_id']);
            $minta = [];
            foreach ($isi->daftarMenurut('barang', 'rinci_id') as $r => $x) {
                $minta[$r] = $x->bulat('jumlah', 1);
            }
            $batch = [];
            foreach ($db->semua('SELECT r.id, r.varian_id, r.jumlah_dasar, r.pajak, b.id batch_id FROM penerimaan_rinci r JOIN stok_batch b ON b.penerimaan_rinci_id = r.id AND b.gudang_id = ? WHERE r.penerimaan_id = ? ORDER BY r.varian_id', [$t['gudang_id'], $penerimaan]) as $b) {
                $batch[$b['id']] = $b;
            }
            $stok = $this->t->pakai(Stok::class);
            $stok->kunci($t['gudang_id'], array_values(array_unique(array_map(static fn(int $r): int => ($batch[$r] ?? throw new Galat(404, 'Barang itu tidak ada di penerimaan ini'))['varian_id'], array_keys($minta)))));
            $gerak = $baris = [];
            $nilai = $pajak = 0;
            foreach ($minta as $r => $n) {
                $b = $batch[$r];
                $s = $db->baris('SELECT sisa, nilai_sisa FROM stok_batch WHERE id = ? FOR UPDATE', [$b['batch_id']]);
                $n <= $s['sisa'] || throw new Galat(409, "Batch itu tinggal $s[sisa], sisanya sudah terjual atau dipindahkan");
                $v = Stok::bagian($s['nilai_sisa'], $n, $s['sisa']);
                $p = Stok::bagian($b['pajak'], $n, $b['jumlah_dasar']);
                $gerak[] = ['batch' => $b['batch_id'], 'varian' => $b['varian_id'], 'jumlah' => -$n, 'nilai' => -$v];
                $baris[] = [$r, $b['batch_id'], $n, $v, $p];
                $nilai += $v;
                $pajak += $p;
            }
            $id = $db->tambah('retur_beli', ['nomor' => $this->t->nomor('RB'), 'penerimaan_id' => $penerimaan, 'pengguna_id' => $this->t->pelaku()->id, 'alasan' => $alasan, 'nilai' => $nilai, 'pajak' => $pajak, 'waktu' => $this->t->waktu()]);
            $db->tambahBanyak('retur_beli_rinci', ['retur_beli_id', 'penerimaan_rinci_id', 'batch_id', 'jumlah', 'nilai', 'pajak'], array_map(static fn(array $b): array => [$id, ...$b], $baris));
            $stok->terapkan($t['gudang_id'], $gerak, 'retur_beli', 'retur_beli', $id);
            $h = $db->baris('SELECT id, sisa FROM hutang WHERE penerimaan_id = ? FOR UPDATE', [$penerimaan]);
            $potong = min($nilai + $pajak, $h['sisa'] ?? 0);
            if ($potong > 0) {
                $db->jalankan('UPDATE hutang SET sisa = sisa - ? WHERE id = ?', [$potong, $h['id']]);
            }
            $this->t->pakai(Jurnal::class)->catat($t['cabang_id'], 'retur_beli', $id, "Retur ke pemasok $t[nomor]", [Jurnal::HUTANG => $potong, Jurnal::KLAIM_PEMASOK => $nilai + $pajak - $potong, Jurnal::PERSEDIAAN => -$nilai, Jurnal::PPN_MASUKAN => -$pajak]);
            $this->t->jejak('beli.retur', 'penerimaan', $penerimaan, ['nilai' => $nilai + $pajak, 'alasan' => $alasan]);
            return $id;
        });
    }

    /** @return array{sisa: int} */
    public function bayarHutang(int $id, Isian $isi): array
    {
        $db = $this->t->db;
        $jumlah = $isi->bulat('jumlah', 1);
        $akun = $isi->pilihan('akun', [Jurnal::KAS_BESAR, Jurnal::BANK], Jurnal::BANK);
        return $db->transaksi(function () use ($db, $id, $jumlah, $akun, $isi): array {
            $h = $db->baris('SELECT h.sisa, (SELECT p.nama FROM pemasok p WHERE p.id = h.pemasok_id) nama, (SELECT g.cabang_id FROM penerimaan t JOIN gudang g ON g.id = t.gudang_id WHERE t.id = h.penerimaan_id) cabang_id FROM hutang h WHERE h.id = ? FOR UPDATE', [$id]) ?? throw new Galat(404, 'Hutang tidak ada');
            $this->t->pelaku()->wajibCabang($h['cabang_id']);
            $jumlah <= $h['sisa'] || throw new Galat(409, 'Sisa hutangnya hanya ' . Hitung::rupiah($h['sisa']), 'jumlah');
            $jurnal = $this->t->pakai(Jurnal::class);
            $b = $db->tambah('hutang_bayar', ['hutang_id' => $id, 'akun_id' => $jurnal->idAkun([$akun])[$akun], 'pengguna_id' => $this->t->pelaku()->id, 'jumlah' => $jumlah, 'rujukan' => $isi->teks('rujukan', 60, ''), 'waktu' => $this->t->waktu()]);
            $db->jalankan('UPDATE hutang SET sisa = sisa - ? WHERE id = ?', [$jumlah, $id]);
            $jurnal->catat($h['cabang_id'], 'hutang_bayar', $b, "Bayar hutang $h[nama]", [Jurnal::HUTANG => $jumlah, $akun => -$jumlah]);
            return ['sisa' => $h['sisa'] - $jumlah];
        });
    }

    /** @return list<array<string, mixed>> */
    public function daftar(Isian $q): array
    {
        $status = $q->pilihan('status', ['semua', 'draf', 'dipesan', 'sebagian', 'selesai', 'batal'], 'semua');
        return $this->t->db->semua('SELECT b.id, b.nomor, b.tanggal, b.status, b.total, p.nama pemasok, g.nama gudang, (SELECT COUNT(*) FROM pembelian_rinci r WHERE r.pembelian_id = b.id) barang,
            (SELECT CAST(COALESCE(SUM(h.sisa), 0) AS SIGNED) FROM penerimaan t JOIN hutang h ON h.penerimaan_id = t.id WHERE t.pembelian_id = b.id) hutang
            FROM pembelian b JOIN pemasok p ON p.id = b.pemasok_id JOIN gudang g ON g.id = b.gudang_id WHERE g.cabang_id = ?' . ($status === 'semua' ? '' : ' AND b.status = ?') . ' ORDER BY b.id DESC LIMIT 100',
            $status === 'semua' ? [$this->t->pelaku()->cabang] : [$this->t->pelaku()->cabang, $status]);
    }

    /** @return array<string, mixed> */
    public function lihat(int $id): array
    {
        $db = $this->t->db;
        $p = $db->baris('SELECT b.*, p.nama pemasok, p.tempo_hari, g.nama gudang, g.cabang_id, u.nama pembuat FROM pembelian b JOIN pemasok p ON p.id = b.pemasok_id JOIN gudang g ON g.id = b.gudang_id JOIN pengguna u ON u.id = b.pengguna_id WHERE b.id = ?', [$id]) ?? throw new Galat(404, 'Pesanan tidak ada');
        $this->t->pelaku()->wajibCabang($p['cabang_id']);
        $p['barang'] = $db->semua("SELECT r.id, r.jumlah, r.diterima, r.harga, r.pajak_bp, vs.varian_id, vs.isi, s.kode satuan, v.sku, TRIM(CONCAT(k.nama, ' ', v.nama)) nama FROM pembelian_rinci r JOIN varian_satuan vs ON vs.id = r.varian_satuan_id JOIN satuan s ON s.id = vs.satuan_id JOIN varian v ON v.id = vs.varian_id JOIN produk k ON k.id = v.produk_id WHERE r.pembelian_id = ? ORDER BY r.id", [$id]);
        $p['penerimaan'] = $db->semua('SELECT t.id, t.nomor, t.faktur, t.waktu, t.nilai, t.pajak, u.nama penerima, h.id hutang_id, h.sisa hutang, h.jatuh_tempo FROM penerimaan t JOIN pengguna u ON u.id = t.pengguna_id LEFT JOIN hutang h ON h.penerimaan_id = t.id WHERE t.pembelian_id = ? ORDER BY t.id', [$id]);
        foreach ($p['penerimaan'] as &$t) {
            $t['barang'] = $db->semua("SELECT r.id, r.jumlah_dasar, r.nilai, r.pajak, b.kode, b.kedaluwarsa, b.sisa, TRIM(CONCAT(k.nama, ' ', v.nama)) nama FROM penerimaan_rinci r JOIN stok_batch b ON b.penerimaan_rinci_id = r.id AND b.gudang_id = ? JOIN varian v ON v.id = r.varian_id JOIN produk k ON k.id = v.produk_id WHERE r.penerimaan_id = ? ORDER BY r.id", [$p['gudang_id'], $t['id']]);
        }
        return $p;
    }

    /** @return list<array<string, mixed>> */
    public function hutang(): array
    {
        return $this->t->db->semua('SELECT h.id, h.jumlah, h.sisa, h.jatuh_tempo, DATEDIFF(?, h.jatuh_tempo) lewat, p.nama pemasok, t.nomor, t.faktur, t.waktu, b.id pembelian_id FROM hutang h JOIN pemasok p ON p.id = h.pemasok_id JOIN penerimaan t ON t.id = h.penerimaan_id JOIN pembelian b ON b.id = t.pembelian_id JOIN gudang g ON g.id = t.gudang_id
            WHERE h.sisa > 0 AND g.cabang_id = ? ORDER BY h.jatuh_tempo, h.id LIMIT 200', [$this->t->tanggal(), $this->t->pelaku()->cabang]);
    }

    /** @return array<string, mixed> */
    private function kunci(int $id): array
    {
        $p = $this->t->db->baris('SELECT b.id, b.nomor, b.status, b.pemasok_id, b.gudang_id, (SELECT g.cabang_id FROM gudang g WHERE g.id = b.gudang_id) cabang_id, (SELECT p.tempo_hari FROM pemasok p WHERE p.id = b.pemasok_id) tempo_hari FROM pembelian b WHERE b.id = ? FOR UPDATE', [$id]) ?? throw new Galat(404, 'Pesanan tidak ada');
        $this->t->pelaku()->wajibCabang($p['cabang_id']);
        return $p;
    }

    /** @return array{int, int, int} nilai barang, pajak, jumlah keduanya */
    private static function jumlahkan(int $jumlah, int $harga, int $pajakBp): array
    {
        $nilai = $jumlah * $harga;
        $pajak = intdiv($nilai * $pajakBp + 5000, 10000);
        return [$nilai, $pajak, $nilai + $pajak];
    }
}
