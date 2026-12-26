<?php
declare(strict_types=1);

namespace Kasir\Layanan;

use Kasir\Inti\Basis;
use Kasir\Inti\Galat;
use Kasir\Inti\Isian;
use Kasir\Inti\Toko;
use Throwable;

/** Penjualan, pembayaran, retur, dan pembatalan. */
final class Penjualan
{
    public function __construct(private readonly Toko $t)
    {
    }

    /** @return array<string, mixed> struk */
    public function jual(Isian $isi): array
    {
        $kunci = $isi->teks('kunci', 36);
        if (!preg_match('/^[0-9a-f-]{36}$/', $kunci)) {
            throw new Galat(400, 'Kunci keranjang tidak sah', 'kunci');
        }
        $db = $this->t->db;
        if (($ada = $db->nilai('SELECT id FROM penjualan WHERE kunci = ?', [$kunci])) !== null) {
            return $this->lihat($ada); // tombol bayar terkirim dua kali
        }
        $shift = $this->t->pakai(Shift::class)->terbuka();
        $k = $this->t->pakai(Hitung::class)->keranjang($isi);
        [$bayar, $pembulatan, $dibayar, $kembali] = $this->susunBayar($isi, $k);
        $total = $k->total + $pembulatan;
        $minta = $this->kebutuhanStok($k->baris);
        try {
            $id = $db->transaksi(function () use ($kunci, $shift, $k, $bayar, $pembulatan, $dibayar, $kembali, $total, $minta, $isi): int {
                return $this->simpan($kunci, $shift, $k, $bayar, $pembulatan, $dibayar, $kembali, $total, $minta, $isi->bulatAtauKosong('tahan_id'));
            });
        } catch (Throwable $e) {
            if (Basis::kembar($e, 'penjualan_kunci')) { // dua permintaan yang sama datang bersamaan
                return $this->lihat($db->nilai('SELECT id FROM penjualan WHERE kunci = ?', [$kunci]));
            }
            throw $e;
        }
        return $this->lihat($id);
    }

    /**
     * @param array<string, mixed> $shift @param list<array{metode: array<string, mixed>, jumlah: int, rujukan: string}> $bayar
     * @param array<string, array{varian: int, jumlah: int}> $minta
     */
    private function simpan(string $kunci, array $shift, Keranjang $k, array $bayar, int $pembulatan, int $dibayar, int $kembali, int $total, array $minta, ?int $tahan): int
    {
        $db = $this->t->db;
        $pelaku = $this->t->pelaku();
        $this->t->pakai(Shift::class)->jaga($shift['id']);
        $piutang = array_sum(array_map(static fn(array $b): int => $b['metode']['jenis'] === 'piutang' ? $b['jumlah'] : 0, $bayar));
        $nilaiPoin = array_sum(array_map(static fn(array $b): int => $b['metode']['jenis'] === 'poin' ? $b['jumlah'] : 0, $bayar));
        $p = $k->pelanggan;
        $tukar = $nilaiPoin === 0 ? 0 : intdiv($nilaiPoin, (int) $this->t->setelan('nilai_poin'));
        $dapat = $p === null ? 0 : intdiv(intdiv(max(0, $total - $nilaiPoin), max(1, (int) $this->t->setelan('belanja_per_poin'))) * $p['pengali_poin_bp'], 10000);
        if ($p !== null) { // selalu dikunci lebih dulu, karena mencatat penjualannya nanti juga butuh baris pelanggan ini
            $saldo = $db->baris('SELECT saldo_piutang, batas_piutang, saldo_poin FROM pelanggan WHERE id = ? FOR UPDATE', [$p['id']]);
            if ($piutang > 0 && $saldo['saldo_piutang'] + $piutang > $saldo['batas_piutang']) {
                throw new Galat(409, "Batas piutang $p[nama] tinggal " . Hitung::rupiah(max(0, $saldo['batas_piutang'] - $saldo['saldo_piutang'])));
            }
            if ($tukar > $saldo['saldo_poin']) {
                throw new Galat(409, "Poin $p[nama] tinggal $saldo[saldo_poin]");
            }
        }

        $stok = $this->t->pakai(Stok::class);
        $ambil = $stok->rencana($shift['gudang_id'], $minta, $this->t->tanggal());
        $hpp = array_fill(0, count($k->baris), 0);
        $gerak = $perBaris = [];
        foreach ($ambil as $kunciMinta => $l) {
            $i = (int) $kunciMinta; // "3:57" adalah varian 57 untuk baris ke-3
            foreach ($l as $g) {
                $hpp[$i] += $g['nilai'];
                $perBaris[$i][] = $g;
                $gerak[] = ['jumlah' => -$g['jumlah'], 'nilai' => -$g['nilai']] + $g;
            }
        }

        $id = $db->tambah('penjualan', ['nomor' => $this->t->nomor('JL/' . $shift['mesin']), 'kunci' => $kunci, 'cabang_id' => $shift['cabang_id'], 'gudang_id' => $shift['gudang_id'], 'shift_id' => $shift['id'],
            'pengguna_id' => $pelaku->id, 'pelanggan_id' => $p['id'] ?? null, 'subtotal' => $k->subtotal, 'potongan' => $k->potongan, 'pajak' => $k->pajak, 'pembulatan' => $pembulatan, 'total' => $total,
            'hpp' => array_sum($hpp), 'dibayar' => $dibayar, 'kembali' => $kembali, 'poin' => $dapat, 'tanggal' => $this->t->tanggal(), 'waktu' => $this->t->waktu()]);
        $rinci = [];
        foreach ($k->baris as $i => $b) {
            $rinci[] = [$id, $b['varian_id'], $b['id'], $b['nama'], $b['satuan'], $b['isi'], $b['jumlah'], $b['harga'], $b['potongan'], $b['pajak'], $b['total'], $hpp[$i]];
        }
        $awal = $db->tambahBanyak('penjualan_rinci', ['penjualan_id', 'varian_id', 'varian_satuan_id', 'nama', 'satuan', 'isi', 'jumlah', 'harga', 'potongan', 'pajak', 'total', 'hpp'], $rinci);
        $batch = [];
        foreach ($perBaris as $i => $l) {
            foreach ($l as $g) {
                $batch[] = [$awal + $i, $g['batch'], $g['jumlah'], $g['nilai']];
            }
        }
        $db->tambahBanyak('penjualan_batch', ['penjualan_rinci_id', 'batch_id', 'jumlah', 'nilai'], $batch);
        $stok->terapkan($shift['gudang_id'], $gerak, 'jual', 'penjualan', $id);
        $db->tambahBanyak('pembayaran', ['penjualan_id', 'metode_id', 'jumlah', 'rujukan'], array_map(static fn(array $b): array => [$id, $b['metode']['id'], $b['jumlah'], $b['rujukan']], $bayar));
        $this->catatPromo($id, $k);

        $jurnal = [Jurnal::PENJUALAN => $k->pajak - $k->total, Jurnal::PPN_KELUARAN => -$k->pajak, Jurnal::PEMBULATAN => -$pembulatan, Jurnal::HPP => array_sum($hpp), Jurnal::PERSEDIAAN => -array_sum($hpp)];
        foreach ($bayar as $b) {
            $jurnal[$b['metode']['akun']] = ($jurnal[$b['metode']['akun']] ?? 0) + $b['jumlah'];
        }
        $jurnal[Jurnal::KAS_LACI] = ($jurnal[Jurnal::KAS_LACI] ?? 0) - $kembali;
        $this->t->pakai(Jurnal::class)->catat($shift['cabang_id'], 'penjualan', $id, 'Penjualan', $jurnal);

        if ($piutang > 0) {
            $db->tambah('piutang', ['penjualan_id' => $id, 'pelanggan_id' => $p['id'], 'jumlah' => $piutang, 'sisa' => $piutang, 'jatuh_tempo' => $this->t->kini()->modify('+' . (int) $this->t->setelan('tempo_piutang') . ' days')->format('Y-m-d')]);
            $db->jalankan('UPDATE pelanggan SET saldo_piutang = saldo_piutang + ? WHERE id = ?', [$piutang, $p['id']]);
        }
        if ($p !== null) {
            $mitra = $this->t->pakai(Mitra::class);
            $mitra->poin($p['id'], 'tukar', -$tukar, $id);
            $mitra->poin($p['id'], 'dapat', $dapat, $id);
        }
        if ($tahan !== null) {
            $db->jalankan('DELETE FROM penjualan_tahan WHERE id = ? AND cabang_id = ?', [$tahan, $shift['cabang_id']]);
        }
        return $id;
    }

    private function catatPromo(int $id, Keranjang $k): void
    {
        $db = $this->t->db;
        $baris = [];
        foreach ($k->promo as $x) {
            $baris[] = [$id, $x['promo_id'], $x['voucher_id'], $x['ket'], $x['potongan']];
            // Kuota diperiksa lagi saat menyimpan, karena promo terakhir bisa diambil kasir lain sesudah keranjang dihitung.
            if ($x['promo_id'] !== null) {
                $db->jalankan('UPDATE promo SET terpakai = terpakai + 1 WHERE id = ? AND kuota IS NOT NULL AND terpakai < kuota', [$x['promo_id']])->rowCount() === 1
                    || $db->nilai('SELECT kuota FROM promo WHERE id = ?', [$x['promo_id']]) === null || throw new Galat(409, "Kuota promo $x[ket] baru saja habis");
            }
            if ($x['voucher_id'] !== null && $db->jalankan('UPDATE voucher SET terpakai = terpakai + 1 WHERE id = ? AND terpakai < kuota', [$x['voucher_id']])->rowCount() !== 1) {
                throw new Galat(409, 'Voucher baru saja dipakai di kasir lain');
            }
        }
        $db->tambahBanyak('penjualan_promo', ['penjualan_id', 'promo_id', 'voucher_id', 'ket', 'potongan'], $baris);
    }

    /**
     * Periksa pembayaran. Pembulatan hanya berlaku kalau seluruhnya tunai, dan kembalian hanya bisa berasal dari uang tunai.
     * @return array{list<array{metode: array<string, mixed>, jumlah: int, rujukan: string}>, int, int, int}
     */
    private function susunBayar(Isian $isi, Keranjang $k): array
    {
        $metode = [];
        foreach ($this->t->db->semua('SELECT m.id, m.kode, m.nama, m.jenis, a.kode akun FROM metode_bayar m JOIN akun a ON a.id = m.akun_id WHERE m.aktif = 1') as $m) {
            $metode[$m['kode']] = $m;
        }
        $bayar = [];
        $tunai = $lain = 0;
        foreach ($isi->daftar('bayar', 0, 10) as $x) {
            $m = $metode[$x->teks('metode', 20)] ?? throw new Galat(400, 'Cara bayar tidak dikenal', 'bayar');
            $n = $x->bulat('jumlah', 1);
            if (isset($bayar[$m['kode']])) {
                throw new Galat(400, "Pembayaran $m[nama] ditulis dua kali", 'bayar');
            }
            if (in_array($m['jenis'], ['piutang', 'poin'], true) && $k->pelanggan === null) {
                throw new Galat(400, "Pilih pelanggan dulu untuk membayar dengan $m[nama]", 'pelanggan_id');
            }
            if ($m['jenis'] === 'poin' && $n % max(1, (int) $this->t->setelan('nilai_poin')) !== 0) {
                throw new Galat(400, 'Penukaran poin harus kelipatan ' . Hitung::rupiah((int) $this->t->setelan('nilai_poin')), 'bayar');
            }
            $m['jenis'] === 'tunai' ? $tunai += $n : $lain += $n;
            $bayar[$m['kode']] = ['metode' => $m, 'jumlah' => $n, 'rujukan' => $x->teks('rujukan', 60, '')];
        }
        $pembulatan = 0;
        $bulat = (int) $this->t->setelan('bulat_tunai');
        if ($lain === 0 && $bulat > 1) {
            $pembulatan = intdiv($k->total + intdiv($bulat, 2), $bulat) * $bulat - $k->total;
        }
        $total = $k->total + $pembulatan;
        if ($lain > $total) {
            throw new Galat(400, 'Pembayaran nontunai lebih besar dari total ' . Hitung::rupiah($total), 'bayar');
        }
        if ($tunai + $lain < $total) {
            throw new Galat(400, 'Pembayaran kurang ' . Hitung::rupiah($total - $tunai - $lain), 'bayar');
        }
        return [array_values($bayar), $pembulatan, $tunai + $lain, $tunai + $lain - $total];
    }

    /**
     * Barang yang harus diambil dari gudang. Paket diurai menjadi isinya, jasa dilewati.
     * @param list<array<string, mixed>> $baris @return array<string, array{varian: int, jumlah: int}>
     */
    private function kebutuhanStok(array $baris): array
    {
        $paket = array_column(array_filter($baris, static fn(array $b): bool => $b['jenis'] === 'paket'), 'varian_id');
        $isi = [];
        foreach ($paket === [] ? [] : $this->t->db->semua('SELECT paket_varian_id, isi_varian_id, jumlah FROM paket_isi WHERE paket_varian_id IN (' . Basis::tanda(count($paket)) . ')', $paket) as $x) {
            $isi[$x['paket_varian_id']][] = $x;
        }
        $out = [];
        foreach ($baris as $i => $b) {
            if ($b['jenis'] === 'barang') {
                $out["$i:$b[varian_id]"] = ['varian' => $b['varian_id'], 'jumlah' => $b['jumlah'] * $b['isi']];
            } elseif ($b['jenis'] === 'paket') {
                foreach ($isi[$b['varian_id']] ?? throw new Galat(409, "Isi paket $b[nama] belum diatur") as $x) {
                    $out["$i:$x[isi_varian_id]"] = ['varian' => $x['isi_varian_id'], 'jumlah' => $b['jumlah'] * $b['isi'] * $x['jumlah']];
                }
            }
        }
        return $out;
    }

    /** @return array<string, mixed> */
    public function lihat(int $id): array
    {
        $db = $this->t->db;
        $p = $db->baris('SELECT p.id, p.nomor, p.status, p.subtotal, p.potongan, p.pajak, p.pembulatan, p.total, p.hpp, p.dibayar, p.kembali, p.poin, p.waktu, p.tanggal, p.cabang_id, p.shift_id, p.pelanggan_id,
            c.nama cabang, c.alamat, c.telepon, g.nama kasir, m.kode mesin, l.nama pelanggan, l.kode pelanggan_kode, l.saldo_poin
            FROM penjualan p JOIN cabang c ON c.id = p.cabang_id JOIN pengguna g ON g.id = p.pengguna_id JOIN shift s ON s.id = p.shift_id JOIN mesin m ON m.id = s.mesin_id LEFT JOIN pelanggan l ON l.id = p.pelanggan_id
            WHERE p.id = ?', [$id]) ?? throw new Galat(404, 'Penjualan tidak ada');
        $this->t->pelaku()->wajibCabang($p['cabang_id']);
        $p['barang'] = $db->semua('SELECT id, varian_id, varian_satuan_id, nama, satuan, isi, jumlah, harga, potongan, pajak, total, hpp, diretur FROM penjualan_rinci WHERE penjualan_id = ? ORDER BY id', [$id]);
        $p['bayar'] = $db->semua('SELECT m.kode, m.nama, m.jenis, b.jumlah, b.rujukan FROM pembayaran b JOIN metode_bayar m ON m.id = b.metode_id WHERE b.penjualan_id = ? ORDER BY b.id', [$id]);
        $p['promo'] = $db->semua('SELECT x.ket, x.potongan, v.kode voucher FROM penjualan_promo x LEFT JOIN voucher v ON v.id = x.voucher_id WHERE x.penjualan_id = ? ORDER BY x.id', [$id]);
        $p['retur'] = $db->semua('SELECT r.id, r.nomor, r.jenis, r.alasan, r.total, r.tunai, r.potong_piutang, r.nilai_poin, r.waktu, g.nama petugas FROM retur_jual r JOIN pengguna g ON g.id = r.pengguna_id WHERE r.penjualan_id = ? ORDER BY r.id', [$id]);
        $p['piutang'] = $db->baris('SELECT jumlah, sisa, jatuh_tempo FROM piutang WHERE penjualan_id = ?', [$id]);
        if (!$this->t->pelaku()->boleh('laporan.uang')) {
            unset($p['hpp']);
            foreach ($p['barang'] as &$b) {
                unset($b['hpp']);
            }
        }
        return $p;
    }

    /** @return array<string, mixed> */
    public function daftar(Isian $q): array
    {
        $dari = $q->tanggal('dari', $this->t->tanggal());
        $sampai = $q->tanggal('sampai', $this->t->tanggal());
        $syarat = ['p.cabang_id = ?', 'p.tanggal BETWEEN ? AND ?'];
        $isi = [$this->t->pelaku()->cabang, $dari, $sampai];
        if (($cari = $q->teks('cari', 60, '')) !== '') {
            $syarat[] = '(p.nomor LIKE ? OR l.nama LIKE ?)';
            array_push($isi, "%$cari%", "%$cari%");
        }
        if (($id = $q->bulatAtauKosong('shift_id')) !== null) {
            $syarat[] = 'p.shift_id = ?';
            $isi[] = $id;
        }
        $hal = $q->bulat('halaman', 1, 10_000, 1);
        $w = implode(' AND ', $syarat);
        $db = $this->t->db;
        $jumlah = $db->baris("SELECT COUNT(*) jumlah, CAST(COALESCE(SUM(IF(p.status = 'selesai', p.total, 0)), 0) AS SIGNED) total FROM penjualan p LEFT JOIN pelanggan l ON l.id = p.pelanggan_id WHERE $w", $isi);
        return $jumlah + ['halaman' => $hal, 'baris' => $db->semua("SELECT p.id, p.nomor, p.waktu, p.status, p.total, p.potongan, g.nama kasir, m.kode mesin, l.nama pelanggan,
            (SELECT CAST(SUM(r.jumlah) AS SIGNED) FROM penjualan_rinci r WHERE r.penjualan_id = p.id) barang,
            (SELECT GROUP_CONCAT(b.nama ORDER BY y.id SEPARATOR ', ') FROM pembayaran y JOIN metode_bayar b ON b.id = y.metode_id WHERE y.penjualan_id = p.id) bayar,
            (SELECT CAST(COALESCE(SUM(x.total), 0) AS SIGNED) FROM retur_jual x WHERE x.penjualan_id = p.id) diretur
            FROM penjualan p JOIN pengguna g ON g.id = p.pengguna_id JOIN shift s ON s.id = p.shift_id JOIN mesin m ON m.id = s.mesin_id LEFT JOIN pelanggan l ON l.id = p.pelanggan_id
            WHERE $w ORDER BY p.id DESC LIMIT 50 OFFSET " . ($hal - 1) * 50, $isi)];
    }

    /**
     * Kembalikan sebagian atau seluruh barang. Uangnya mengurangi piutang dulu, lalu poin yang ditukar, sisanya tunai dari laci.
     * @return array<string, mixed>
     */
    public function retur(int $id, Isian $isi, bool $batal = false): array
    {
        $shift = $this->t->pakai(Shift::class)->terbuka();
        $alasan = $isi->teks('alasan', 160);
        $db = $this->t->db;
        $db->transaksi(function () use ($id, $isi, $batal, $shift, $alasan, $db): void {
            $this->t->pakai(Shift::class)->jaga($shift['id']);
            $p = $db->baris('SELECT id, nomor, cabang_id, gudang_id, shift_id, pelanggan_id, status, pajak, pembulatan, total, poin, tanggal FROM penjualan WHERE id = ? FOR UPDATE', [$id]) ?? throw new Galat(404, 'Penjualan tidak ada');
            $this->t->pelaku()->wajibCabang($p['cabang_id']);
            $lama = $db->baris('SELECT COUNT(*) kali, CAST(COALESCE(SUM(total), 0) AS SIGNED) total, CAST(COALESCE(SUM(pajak), 0) AS SIGNED) pajak, CAST(COALESCE(SUM(nilai_poin), 0) AS SIGNED) nilai_poin, CAST(COALESCE(SUM(poin), 0) AS SIGNED) poin FROM retur_jual WHERE penjualan_id = ?', [$id]);
            if ($p['status'] === 'batal') {
                throw new Galat(409, 'Penjualan ini sudah dibatalkan');
            }
            if ($p['cabang_id'] !== $shift['cabang_id']) {
                throw new Galat(409, 'Retur harus di cabang tempat barang dibeli');
            }
            if ($batal && ($lama['kali'] > 0 || $p['shift_id'] !== $shift['id'])) {
                throw new Galat(409, 'Hanya penjualan di shift ini yang belum pernah diretur yang bisa dibatalkan. Pakai retur');
            }
            if (!$batal && $p['tanggal'] < $this->t->kini()->modify('-' . (int) $this->t->setelan('hari_retur') . ' days')->format('Y-m-d')) {
                throw new Galat(409, 'Sudah lewat ' . $this->t->setelan('hari_retur') . ' hari sejak pembelian');
            }
            // Urutan mengunci selalu shift, pelanggan, stok, lalu piutang, sama seperti saat menjual dan menerima pembayaran.
            $p['pelanggan_id'] === null || $db->baris('SELECT id FROM pelanggan WHERE id = ? FOR UPDATE', [$p['pelanggan_id']]);
            $rinci = [];
            foreach ($db->semua('SELECT id, nama, jumlah, total, pajak, diretur FROM penjualan_rinci WHERE penjualan_id = ? ORDER BY id', [$id]) as $r) {
                $rinci[$r['id']] = $r;
            }
            $minta = [];
            if ($batal) {
                foreach ($rinci as $r) {
                    $minta[$r['id']] = [$r['jumlah'], true];
                }
            } else {
                foreach ($isi->daftarMenurut('barang', 'rinci_id', 1, 200) as $r => $x) {
                    $minta[$r] = [$x->bulat('jumlah', 1, 100_000), $x->ya('layak', true)];
                }
            }
            $baris = [];
            $total = $pajak = 0;
            foreach ($minta as $rid => [$n, $layak]) {
                $r = $rinci[$rid] ?? throw new Galat(404, 'Barang itu tidak ada di struk ini');
                if ($r['diretur'] + $n > $r['jumlah']) {
                    throw new Galat(409, "$r[nama] hanya bisa diretur " . ($r['jumlah'] - $r['diretur']) . ' lagi');
                }
                // Dihitung dari jumlah kumulatif, jadi retur satu per satu berakhir di angka yang persis sama dengan retur sekaligus.
                $bagian = static fn(int $nilai): int => Stok::bagian($nilai, $r['diretur'] + $n, $r['jumlah']) - Stok::bagian($nilai, $r['diretur'], $r['jumlah']);
                $baris[$rid] = ['jumlah' => $n, 'layak' => $layak, 'total' => $bagian($r['total']), 'pajak' => $bagian($r['pajak']), 'sebelum' => $r['diretur'], 'dari' => $r['jumlah']];
                $total += $baris[$rid]['total'];
                $pajak += $baris[$rid]['pajak'];
                $rinci[$rid]['diretur'] += $n;
            }
            $habis = array_filter($rinci, static fn(array $r): bool => $r['diretur'] < $r['jumlah']) === [];
            $pembulatan = $habis ? $p['total'] - $lama['total'] - $total : 0; // kalau semua kembali, uangnya sama persis dengan yang dibayar
            $total += $pembulatan;

            $rid = $db->tambah('retur_jual', ['nomor' => $this->t->nomor('RJ/' . $shift['mesin']), 'penjualan_id' => $id, 'shift_id' => $shift['id'], 'pengguna_id' => $this->t->pelaku()->id, 'jenis' => $batal ? 'batal' : 'retur', 'alasan' => $alasan,
                'total' => $total, 'pajak' => $pajak, 'pembulatan' => $pembulatan, 'hpp' => 0, 'tunai' => 0, 'potong_piutang' => 0, 'nilai_poin' => 0, 'poin' => 0, 'tanggal' => $this->t->tanggal(), 'waktu' => $this->t->waktu()]);
            [$hppLayak, $hppRusak, $hppBaris] = $this->kembalikanStok($p['gudang_id'], $baris, $batal ? 'batal_jual' : 'retur_jual', $rid);
            $isiRinci = $ubah = [];
            foreach ($baris as $r => $b) {
                $isiRinci[] = [$rid, $r, $b['jumlah'], $b['total'], $b['pajak'], $hppBaris[$r], (int) $b['layak']];
                $ubah[$r] = ['diretur' => $b['jumlah']];
            }
            $db->tambahBanyak('retur_jual_rinci', ['retur_jual_id', 'penjualan_rinci_id', 'jumlah', 'total', 'pajak', 'hpp', 'layak'], $isiRinci);
            $db->geser('penjualan_rinci', 'id', $ubah);

            $piutang = $db->baris('SELECT id, sisa FROM piutang WHERE penjualan_id = ? FOR UPDATE', [$id]);
            $potong = min($total, $piutang['sisa'] ?? 0);
            $dibayarPoin = (int) $db->nilai("SELECT CAST(COALESCE(SUM(b.jumlah), 0) AS SIGNED) FROM pembayaran b JOIN metode_bayar m ON m.id = b.metode_id WHERE b.penjualan_id = ? AND m.jenis = 'poin'", [$id]);
            $satu = max(1, (int) $this->t->setelan('nilai_poin'));
            $nilaiPoin = intdiv(min($total - $potong, $dibayarPoin - $lama['nilai_poin']), $satu) * $satu;
            $tunai = $total - $potong - $nilaiPoin;
            if ($potong > 0) {
                $db->jalankan('UPDATE piutang SET sisa = sisa - ? WHERE id = ?', [$potong, $piutang['id']]);
                $db->jalankan('UPDATE pelanggan SET saldo_piutang = saldo_piutang - ? WHERE id = ?', [$potong, $p['pelanggan_id']]);
            }
            $tarik = 0;
            if ($p['pelanggan_id'] !== null) {
                // Poin yang didapat ditarik sebanding dengan nilai yang diretur, poin yang ditukar dikembalikan.
                $tarik = $p['total'] === 0 ? 0 : intdiv($p['poin'] * ($lama['total'] + $total), $p['total']) - $lama['poin'];
                $this->t->pakai(Mitra::class)->poin($p['pelanggan_id'], 'retur', intdiv($nilaiPoin, $satu) - $tarik, $id);
            }
            $db->ubah('retur_jual', $rid, ['hpp' => $hppLayak + $hppRusak, 'tunai' => $tunai, 'potong_piutang' => $potong, 'nilai_poin' => $nilaiPoin, 'poin' => $tarik]);
            if ($batal) {
                $db->ubah('penjualan', $id, ['status' => 'batal']);
                // Pelanggan boleh memakai voucher dan jatah promonya lagi.
                $db->jalankan('UPDATE voucher SET terpakai = terpakai - 1 WHERE terpakai > 0 AND id IN (SELECT x.voucher_id FROM penjualan_promo x WHERE x.penjualan_id = ?)', [$id]);
                $db->jalankan('UPDATE promo SET terpakai = terpakai - 1 WHERE terpakai > 0 AND kuota IS NOT NULL AND id IN (SELECT x.promo_id FROM penjualan_promo x WHERE x.penjualan_id = ?)', [$id]);
            }
            $this->t->pakai(Jurnal::class)->catat($p['cabang_id'], 'retur_jual', $rid, ($batal ? 'Batal ' : 'Retur ') . $p['nomor'], [
                Jurnal::RETUR => $total - $pembulatan - $pajak, Jurnal::PPN_KELUARAN => $pajak, Jurnal::PEMBULATAN => $pembulatan, Jurnal::KAS_LACI => -$tunai, Jurnal::PIUTANG => -$potong, Jurnal::BEBAN_POIN => -$nilaiPoin,
                Jurnal::PERSEDIAAN => $hppLayak, Jurnal::BARANG_RUSAK => $hppRusak, Jurnal::HPP => -$hppLayak - $hppRusak]);
            $this->t->jejak($batal ? 'penjualan.batal' : 'penjualan.retur', 'penjualan', $id, ['nomor' => $p['nomor'], 'total' => $total, 'alasan' => $alasan]);
        });
        return $this->lihat($id);
    }

    /**
     * Kembalikan barang ke batch asalnya, dari batch yang terakhir diambil. Barang yang tidak layak jual dicatat sebagai barang rusak.
     * @param array<int, array<string, mixed>> $baris ID rinci ke jumlah retur @return array{int, int, array<int, int>} HPP yang kembali ke stok, HPP yang rusak, HPP per baris
     */
    private function kembalikanStok(int $gudang, array $baris, string $jenis, int $returId): array
    {
        $db = $this->t->db;
        $per = [];
        foreach ($db->semua('SELECT x.id, x.penjualan_rinci_id, x.batch_id, x.jumlah, x.nilai, x.kembali, x.nilai_kembali, b.varian_id FROM penjualan_batch x JOIN stok_batch b ON b.id = x.batch_id
            WHERE x.penjualan_rinci_id IN (' . Basis::tanda(count($baris)) . ') ORDER BY x.id DESC', array_keys($baris)) as $x) {
            $per[$x['penjualan_rinci_id']][$x['varian_id']][] = $x;
        }
        $gerak = $ubah = [];
        $layak = $rusak = 0;
        $hpp = array_fill_keys(array_keys($baris), 0);
        foreach ($per as $rid => $varian) {
            $b = $baris[$rid];
            foreach ($varian as $v => $l) {
                $perlu = intdiv(array_sum(array_column($l, 'jumlah')) * $b['jumlah'], $b['dari']); // selalu habis dibagi
                foreach ($l as $x) {
                    $n = min($perlu, $x['jumlah'] - $x['kembali']);
                    if ($n <= 0) {
                        continue;
                    }
                    $nilai = Stok::bagian($x['nilai'], $x['kembali'] + $n, $x['jumlah']) - $x['nilai_kembali'];
                    $ubah[$x['id']] = ['kembali' => $n, 'nilai_kembali' => $nilai];
                    $hpp[$rid] += $nilai;
                    $perlu -= $n;
                    if ($b['layak']) {
                        $gerak[] = ['batch' => $x['batch_id'], 'varian' => $v, 'jumlah' => $n, 'nilai' => $nilai];
                        $layak += $nilai;
                    } else {
                        $rusak += $nilai;
                    }
                }
            }
        }
        $db->geser('penjualan_batch', 'id', $ubah);
        $stok = $this->t->pakai(Stok::class);
        $stok->kunci($gudang, array_values(array_unique(array_column($gerak, 'varian'))));
        $stok->terapkan($gudang, $gerak, $jenis, 'retur_jual', $returId);
        return [$layak, $rusak, $hpp];
    }

    /** Simpan keranjang untuk dilanjutkan nanti. Stok belum berkurang. @return array<string, mixed> */
    public function tahan(Isian $isi): array
    {
        $k = $this->t->pakai(Hitung::class)->keranjang($isi);
        $p = $this->t->pelaku();
        $simpan = array_intersect_key($isi->mentah(), array_flip(['barang', 'pelanggan_id', 'voucher', 'potongan']));
        $id = $this->t->db->tambah('penjualan_tahan', ['cabang_id' => $p->cabang, 'pengguna_id' => $p->id, 'pelanggan_id' => $k->pelanggan['id'] ?? null, 'nama' => $isi->teks('nama', 60, $k->pelanggan['nama'] ?? 'Tanpa nama'),
            'isi' => json_encode($simpan, JSON_THROW_ON_ERROR | JSON_UNESCAPED_UNICODE), 'total' => $k->total, 'waktu' => $this->t->waktu()]);
        return ['id' => $id];
    }

    /** @return list<array<string, mixed>> */
    public function daftarTahan(): array
    {
        return array_map(static fn(array $x): array => ['isi' => json_decode($x['isi'], true)] + $x,
            $this->t->db->semua('SELECT x.id, x.nama, x.isi, x.total, x.waktu, g.nama kasir FROM penjualan_tahan x JOIN pengguna g ON g.id = x.pengguna_id WHERE x.cabang_id = ? ORDER BY x.id DESC LIMIT 50', [$this->t->pelaku()->cabang]));
    }

    public function buangTahan(int $id): void
    {
        $this->t->db->jalankan('DELETE FROM penjualan_tahan WHERE id = ? AND cabang_id = ?', [$id, $this->t->pelaku()->cabang])->rowCount() === 1 || throw new Galat(404, 'Keranjang itu sudah tidak ada');
    }
}
