<?php
declare(strict_types=1);

namespace Kasir\Layanan;

use Kasir\Inti\Basis;
use Kasir\Inti\Galat;
use Kasir\Inti\Isian;
use Kasir\Inti\Toko;

/** Semua laporan. Penjualan yang dibatalkan tidak ikut dihitung, sedangkan retur dihitung di tanggal returnya. */
final class Laporan
{
    /** Omzet tanpa pembulatan tunai, yang punya akun sendiri. Dengan begini laporan per struk, per barang, dan laba rugi menyebut angka yang sama. */
    private const string OMZET = '(CAST(p.total AS SIGNED) - p.pembulatan)';

    /** Pengelompokan laporan penjualan: kunci, JOIN untuk mendapatkan kuncinya, tulisan namanya, JOIN untuk namanya, dan apakah dihitung per barang. */
    private const array KELOMPOK = [
        'hari' => ['p.tanggal', '', 'x.kunci', '', false],
        'jam' => ['HOUR(p.waktu)', '', "LPAD(x.kunci, 2, '0')", '', false],
        'cabang' => ['p.cabang_id', '', 'n.nama', 'JOIN cabang n ON n.id = x.kunci', false],
        'kasir' => ['p.pengguna_id', '', 'n.nama', 'JOIN pengguna n ON n.id = x.kunci', false],
        'pelanggan' => ['p.pelanggan_id', '', "COALESCE(n.nama, 'Tanpa nama')", 'LEFT JOIN pelanggan n ON n.id = x.kunci', false],
        'produk' => ['v.produk_id', 'JOIN varian v ON v.id = i.varian_id', 'n.nama', 'JOIN produk n ON n.id = x.kunci', true],
        'varian' => ['i.varian_id', '', "TRIM(CONCAT(n.nama, ' ', m.nama))", 'JOIN varian m ON m.id = x.kunci JOIN produk n ON n.id = m.produk_id', true],
        'kategori' => ['d.kategori_id', 'JOIN varian v ON v.id = i.varian_id JOIN produk d ON d.id = v.produk_id', 'n.nama', 'JOIN kategori n ON n.id = x.kunci', true],
        'merek' => ['d.merek_id', 'JOIN varian v ON v.id = i.varian_id JOIN produk d ON d.id = v.produk_id', "COALESCE(n.nama, 'Tanpa merek')", 'LEFT JOIN merek n ON n.id = x.kunci', true],
    ];

    public function __construct(private readonly Toko $t)
    {
    }

    /** @return array<string, mixed> */
    public function dasbor(): array
    {
        $db = $this->t->db;
        $c = $this->t->pelaku()->cabang;
        $hari = $this->t->tanggal();
        $lalu = fn(int $n): string => $this->t->kini()->modify("-$n days")->format('Y-m-d');
        $uang = $this->t->pelaku()->boleh('laporan.uang');
        $ringkas = 'SELECT COUNT(*) transaksi, CAST(COALESCE(SUM(' . self::OMZET . '), 0) AS SIGNED) omzet, CAST(COALESCE(SUM(' . self::OMZET . " - p.pajak), 0) AS SIGNED) - CAST(COALESCE(SUM(p.hpp), 0) AS SIGNED) laba FROM penjualan p WHERE tanggal = ? AND cabang_id = ? AND status = 'selesai' AND waktu <= ?";
        // Hari ini belum selesai, jadi pembandingnya kemarin sampai jam yang sama.
        $out = ['tanggal' => $hari, 'hari_ini' => $db->baris($ringkas, [$hari, $c, $this->t->waktu()]), 'kemarin' => $db->baris($ringkas, [$lalu(1), $c, $this->t->kini()->modify('-1 day')->format('Y-m-d H:i:s')]),
            'retur' => $db->nilai("SELECT CAST(COALESCE(SUM(r.total - r.pembulatan), 0) AS SIGNED) FROM retur_jual r JOIN penjualan p ON p.id = r.penjualan_id WHERE r.tanggal = ? AND p.cabang_id = ? AND r.jenis = 'retur'", [$hari, $c]),
            'jam' => $db->semua('SELECT HOUR(waktu) jam, COUNT(*) transaksi, CAST(SUM(' . self::OMZET . ") AS SIGNED) omzet FROM penjualan p WHERE tanggal = ? AND cabang_id = ? AND status = 'selesai' GROUP BY HOUR(waktu) ORDER BY jam", [$hari, $c]),
            'harian' => $db->semua('SELECT tanggal, COUNT(*) transaksi, CAST(SUM(' . self::OMZET . ") AS SIGNED) omzet FROM penjualan p WHERE tanggal BETWEEN ? AND ? AND cabang_id = ? AND status = 'selesai' GROUP BY tanggal ORDER BY tanggal", [$lalu(29), $hari, $c]),
            'terlaris' => $db->semua("SELECT i.varian_id, MAX(i.nama) nama, CAST(SUM(i.jumlah * i.isi) AS SIGNED) jumlah, CAST(SUM(i.total) AS SIGNED) omzet FROM penjualan p JOIN penjualan_rinci i ON i.penjualan_id = p.id WHERE p.tanggal BETWEEN ? AND ? AND p.cabang_id = ? AND p.status = 'selesai' GROUP BY i.varian_id ORDER BY omzet DESC LIMIT 8", [$lalu(6), $hari, $c]),
            'menipis' => $db->semua("SELECT v.id, TRIM(CONCAT(p.nama, ' ', v.nama)) nama, s.jumlah, p.stok_minimum, u.kode satuan
                FROM (SELECT x.varian_id, CAST(SUM(x.jumlah) AS SIGNED) jumlah FROM stok x JOIN gudang g ON g.id = x.gudang_id WHERE g.cabang_id = ? GROUP BY x.varian_id) s
                JOIN varian v ON v.id = s.varian_id AND v.aktif = 1 JOIN produk p ON p.id = v.produk_id AND p.aktif = 1 AND p.jenis = 'barang' JOIN satuan u ON u.id = p.satuan_id
                WHERE s.jumlah <= p.stok_minimum ORDER BY s.jumlah / GREATEST(p.stok_minimum, 1), nama LIMIT 8", [$c]),
            'kedaluwarsa' => $this->batchKedaluwarsa($c, 8),
            'piutang' => $db->baris('SELECT COUNT(*) kali, CAST(COALESCE(SUM(u.sisa), 0) AS SIGNED) sisa FROM piutang u JOIN penjualan p ON p.id = u.penjualan_id WHERE u.sisa > 0 AND u.jatuh_tempo < ? AND p.cabang_id = ?', [$hari, $c]),
            'hutang' => $db->baris('SELECT COUNT(*) kali, CAST(COALESCE(SUM(h.sisa), 0) AS SIGNED) sisa FROM hutang h JOIN penerimaan t ON t.id = h.penerimaan_id JOIN gudang g ON g.id = t.gudang_id WHERE h.sisa > 0 AND h.jatuh_tempo < ? AND g.cabang_id = ?', [$this->t->kini()->modify('+7 days')->format('Y-m-d'), $c]),
            'shift' => $db->semua('SELECT s.id, m.kode mesin, g.nama kasir, s.dibuka FROM shift s JOIN mesin m ON m.id = s.mesin_buka JOIN gudang d ON d.id = m.gudang_id JOIN pengguna g ON g.id = s.pengguna_id WHERE d.cabang_id = ? ORDER BY s.dibuka', [$c])];
        if (!$uang) {
            unset($out['hari_ini']['laba'], $out['kemarin']['laba'], $out['hutang']);
        }
        return $out;
    }

    /** @return array<string, mixed> */
    public function penjualan(Isian $q): array
    {
        $kelompok = $q->pilihan('kelompok', [...array_keys(self::KELOMPOK), 'metode'], 'hari');
        [$dari, $sampai] = $this->rentang($q);
        $cabang = $this->cabang($q);
        $tanda = Basis::tanda(count($cabang));
        $db = $this->t->db;
        if ($kelompok === 'metode') {
            return ['dari' => $dari, 'sampai' => $sampai, 'kelompok' => $kelompok, 'baris' => $db->semua("SELECT m.id kunci, m.nama, COUNT(*) transaksi, CAST(SUM(b.jumlah - IF(m.jenis = 'tunai', p.kembali, 0)) AS SIGNED) omzet FROM penjualan p JOIN pembayaran b ON b.penjualan_id = p.id JOIN metode_bayar m ON m.id = b.metode_id
                WHERE p.tanggal BETWEEN ? AND ? AND p.cabang_id IN ($tanda) AND p.status = 'selesai' GROUP BY m.id, m.nama ORDER BY omzet DESC", [$dari, $sampai, ...$cabang])];
        }
        [$kunci, $gabung, $nama, $gabungNama, $perBarang] = self::KELOMPOK[$kelompok];
        $syarat = "BETWEEN ? AND ? AND p.cabang_id IN ($tanda)";
        // Penjualan dan retur dijumlahkan terpisah, karena tanggal retur bisa berbeda dari tanggal belanjanya. Namanya baru dicari sesudah barisnya tinggal sedikit.
        $jual = $perBarang
            ? "SELECT $kunci kunci, COUNT(DISTINCT i.penjualan_id) transaksi, SUM(i.jumlah * i.isi) jumlah, SUM(i.total) omzet, 0 retur, SUM(i.pajak) pajak, SUM(i.hpp) hpp FROM penjualan p JOIN penjualan_rinci i ON i.penjualan_id = p.id $gabung"
            : "SELECT $kunci kunci, COUNT(*) transaksi, 0 jumlah, SUM(" . self::OMZET . ") omzet, 0 retur, SUM(p.pajak) pajak, SUM(p.hpp) hpp FROM penjualan p";
        $retur = $perBarang
            ? "SELECT $kunci, 0, -SUM(y.jumlah * i.isi), 0, SUM(y.total), -SUM(y.pajak), -SUM(y.hpp) FROM retur_jual r JOIN retur_jual_rinci y ON y.retur_jual_id = r.id JOIN penjualan_rinci i ON i.id = y.penjualan_rinci_id JOIN penjualan p ON p.id = r.penjualan_id $gabung"
            : 'SELECT ' . ($kr = strtr($kunci, ['p.tanggal' => 'r.tanggal', 'p.waktu' => 'r.waktu'])) . ', 0, 0, 0, SUM(r.total - r.pembulatan), -SUM(r.pajak), -SUM(r.hpp) FROM retur_jual r JOIN penjualan p ON p.id = r.penjualan_id';
        $urut = in_array($kelompok, ['hari', 'jam'], true) ? 'x.kunci' : 'omzet DESC, x.kunci';
        $l = $db->semua("SELECT x.kunci, MAX($nama) nama, CAST(SUM(x.transaksi) AS SIGNED) transaksi, CAST(SUM(x.jumlah) AS SIGNED) jumlah, CAST(SUM(x.omzet) AS SIGNED) omzet, CAST(SUM(x.retur) AS SIGNED) retur, CAST(SUM(x.pajak) AS SIGNED) pajak, CAST(SUM(x.omzet - x.retur - x.pajak - x.hpp) AS SIGNED) laba
            FROM ($jual WHERE p.tanggal $syarat AND p.status = 'selesai' GROUP BY $kunci UNION ALL $retur WHERE r.tanggal $syarat AND r.jenis = 'retur' GROUP BY " . ($kr ?? $kunci) . ") x $gabungNama GROUP BY x.kunci ORDER BY $urut LIMIT 500", [$dari, $sampai, ...$cabang, $dari, $sampai, ...$cabang]);
        if (!$this->t->pelaku()->boleh('laporan.uang')) {
            $l = array_map(static fn(array $b): array => array_diff_key($b, ['laba' => 1]), $l);
        }
        return ['dari' => $dari, 'sampai' => $sampai, 'kelompok' => $kelompok, 'baris' => $l];
    }

    /** Kelas ABC: barang yang menyumbang 80% omzet, 15% berikutnya, lalu sisanya. @return array<string, mixed> */
    public function abc(Isian $q): array
    {
        [$dari, $sampai] = $this->rentang($q);
        $cabang = $this->cabang($q);
        $l = $this->t->db->semua('SELECT kunci, nama, jumlah, omzet, CAST(kumulatif AS SIGNED) kumulatif, CAST(semua AS SIGNED) semua, CASE WHEN kumulatif - omzet < semua * 0.8 THEN \'A\' WHEN kumulatif - omzet < semua * 0.95 THEN \'B\' ELSE \'C\' END kelas
            FROM (SELECT x.*, SUM(omzet) OVER (ORDER BY omzet DESC, kunci) kumulatif, SUM(omzet) OVER () semua
                FROM (SELECT i.varian_id kunci, MAX(i.nama) nama, CAST(SUM(i.jumlah * i.isi) AS SIGNED) jumlah, CAST(SUM(i.total) AS SIGNED) omzet FROM penjualan p JOIN penjualan_rinci i ON i.penjualan_id = p.id
                    WHERE p.tanggal BETWEEN ? AND ? AND p.cabang_id IN (' . Basis::tanda(count($cabang)) . ") AND p.status = 'selesai' GROUP BY i.varian_id) x) y ORDER BY omzet DESC, kunci", [$dari, $sampai, ...$cabang]);
        $kelas = [];
        foreach ($l as $b) {
            $kelas[$b['kelas']] ??= ['barang' => 0, 'omzet' => 0];
            $kelas[$b['kelas']]['barang']++;
            $kelas[$b['kelas']]['omzet'] += $b['omzet'];
        }
        $l = array_slice($l, 0, 300);
        $satuan = $l === [] ? [] : $this->t->db->peta('SELECT v.id, u.kode FROM varian v JOIN produk p ON p.id = v.produk_id JOIN satuan u ON u.id = p.satuan_id WHERE v.id IN (' . Basis::tanda(count($l)) . ')', array_column($l, 'kunci'));
        return ['dari' => $dari, 'sampai' => $sampai, 'kelas' => $kelas, 'baris' => array_map(static fn(array $b): array => $b + ['satuan' => $satuan[$b['kunci']]], $l)];
    }

    /** @return array<string, mixed> */
    public function labaRugi(Isian $q): array
    {
        [$dari, $sampai] = $this->rentang($q);
        $cabang = $this->cabang($q);
        $l = $this->t->db->semua("SELECT a.kode, a.nama, a.jenis, CAST(SUM(r.kredit) - SUM(r.debit) AS SIGNED) jumlah FROM akun a JOIN jurnal_rinci r ON r.akun_id = a.id
            WHERE r.tanggal BETWEEN ? AND ? AND r.cabang_id IN (" . Basis::tanda(count($cabang)) . ") AND a.jenis IN ('pendapatan', 'beban') GROUP BY a.id, a.kode, a.nama, a.jenis ORDER BY a.kode", [$dari, $sampai, ...$cabang]);
        $jumlah = static fn(string $awal): int => array_sum(array_map(static fn(array $b): int => str_starts_with($b['kode'], $awal) ? $b['jumlah'] : 0, $l));
        $penjualan = $jumlah('4-1');
        $hpp = $jumlah('5-1');
        return ['dari' => $dari, 'sampai' => $sampai, 'baris' => $l, 'penjualan' => $penjualan, 'hpp' => -$hpp, 'laba_kotor' => $penjualan + $hpp, 'laba_bersih' => array_sum(array_column($l, 'jumlah'))];
    }

    /** @return array<string, mixed> */
    public function neraca(Isian $q): array
    {
        $sampai = $q->tanggal('sampai', $this->t->tanggal());
        $cabang = $this->cabang($q);
        $l = $this->t->db->semua('SELECT a.kode, a.nama, a.jenis, r.jumlah FROM (SELECT akun_id, CAST(SUM(debit) - SUM(kredit) AS SIGNED) jumlah FROM jurnal_rinci WHERE tanggal <= ? AND cabang_id IN (' . Basis::tanda(count($cabang)) . ') GROUP BY akun_id) r
            JOIN akun a ON a.id = r.akun_id ORDER BY a.kode', [$sampai, ...$cabang]);
        $out = ['sampai' => $sampai, 'harta' => [], 'kewajiban' => [], 'modal' => [], 'jumlah_harta' => 0, 'jumlah_kewajiban' => 0, 'jumlah_modal' => 0];
        $laba = 0;
        foreach ($l as $b) {
            if (in_array($b['jenis'], ['pendapatan', 'beban'], true)) {
                $laba -= $b['jumlah'];
                continue;
            }
            $n = $b['jenis'] === 'harta' ? $b['jumlah'] : -$b['jumlah'];
            if ($n !== 0) {
                $out[$b['jenis']][] = ['kode' => $b['kode'], 'nama' => $b['nama'], 'jumlah' => $n];
                $out["jumlah_$b[jenis]"] += $n;
            }
        }
        $out['modal'][] = ['kode' => '', 'nama' => 'Laba berjalan', 'jumlah' => $laba];
        $out['jumlah_modal'] += $laba;
        return $out;
    }

    /** @return array<string, mixed> */
    public function bukuBesar(Isian $q): array
    {
        [$dari, $sampai] = $this->rentang($q);
        $cabang = $this->cabang($q);
        $db = $this->t->db;
        $akun = $db->semua('SELECT id, kode, nama, jenis FROM akun WHERE rinci = 1 ORDER BY kode');
        $id = $q->bulat('akun_id', 1, bawaan: $akun[0]['id'] ?? 0);
        $tanda = Basis::tanda(count($cabang));
        $awal = (int) $db->nilai("SELECT CAST(COALESCE(SUM(debit) - SUM(kredit), 0) AS SIGNED) FROM jurnal_rinci WHERE akun_id = ? AND tanggal < ? AND cabang_id IN ($tanda)", [$id, $dari, ...$cabang]);
        return ['dari' => $dari, 'sampai' => $sampai, 'akun' => $akun, 'akun_id' => $id, 'saldo_awal' => $awal, 'baris' => $db->semua("SELECT j.id, j.tanggal, j.sumber, j.sumber_id, j.ket, r.debit, r.kredit, r.saldo
            FROM (SELECT x.id, x.jurnal_id, x.tanggal, x.debit, x.kredit, CAST(? + SUM(CAST(x.debit AS SIGNED) - CAST(x.kredit AS SIGNED)) OVER (ORDER BY x.tanggal, x.id) AS SIGNED) saldo
                FROM jurnal_rinci x WHERE x.akun_id = ? AND x.tanggal BETWEEN ? AND ? AND x.cabang_id IN ($tanda) ORDER BY x.tanggal, x.id LIMIT 500) r
            JOIN jurnal j ON j.id = r.jurnal_id ORDER BY r.tanggal, r.id", [$awal, $id, $dari, $sampai, ...$cabang])];
    }

    /** Nilai persediaan per kategori dan gudang. @return array<string, mixed> */
    public function persediaan(Isian $q): array
    {
        $cabang = $this->cabang($q);
        return ['baris' => $this->t->db->semua('SELECT g.nama gudang, k.nama kategori, COUNT(DISTINCT b.varian_id) barang, CAST(SUM(b.sisa) AS SIGNED) jumlah, CAST(SUM(b.nilai_sisa) AS SIGNED) nilai FROM stok_batch b JOIN gudang g ON g.id = b.gudang_id JOIN varian v ON v.id = b.varian_id JOIN produk p ON p.id = v.produk_id JOIN kategori k ON k.id = p.kategori_id
            WHERE b.sisa > 0 AND g.cabang_id IN (' . Basis::tanda(count($cabang)) . ') GROUP BY g.id, g.nama, k.id, k.nama ORDER BY g.nama, nilai DESC', $cabang), 'kedaluwarsa' => array_merge(...array_map(fn(int $c): array => $this->batchKedaluwarsa($c, 100), $cabang))];
    }

    /** Umur piutang atau hutang yang belum lunas. @return array<string, mixed> */
    public function umur(Isian $q): array
    {
        $jenis = $q->pilihan('jenis', ['piutang', 'hutang'], 'piutang');
        $cabang = $this->cabang($q);
        [$dari, $id, $nama] = $jenis === 'piutang'
            ? ['piutang u JOIN pelanggan m ON m.id = u.pelanggan_id JOIN penjualan p ON p.id = u.penjualan_id WHERE p.cabang_id', 'm.id', 'm.nama']
            : ['hutang u JOIN pemasok m ON m.id = u.pemasok_id JOIN penerimaan t ON t.id = u.penerimaan_id JOIN gudang g ON g.id = t.gudang_id WHERE g.cabang_id', 'm.id', 'm.nama'];
        $kotak = static fn(string $syarat): string => "CAST(COALESCE(SUM(IF($syarat, u.sisa, 0)), 0) AS SIGNED)";
        $lewat = 'DATEDIFF(?, u.jatuh_tempo)';
        $h = $this->t->tanggal();
        return ['jenis' => $jenis, 'baris' => $this->t->db->semua("SELECT $id id, $nama nama, COUNT(*) kali, {$kotak("$lewat <= 0")} belum, {$kotak("$lewat BETWEEN 1 AND 30")} h30, {$kotak("$lewat BETWEEN 31 AND 60")} h60, {$kotak("$lewat > 60")} lebih, CAST(SUM(u.sisa) AS SIGNED) sisa
            FROM $dari IN (" . Basis::tanda(count($cabang)) . ") AND u.sisa > 0 GROUP BY $id, $nama ORDER BY sisa DESC LIMIT 200", [$h, $h, $h, $h, ...$cabang])];
    }

    /** @return list<array<string, mixed>> */
    private function batchKedaluwarsa(int $cabang, int $batas): array
    {
        return $this->t->db->semua("SELECT b.id, TRIM(CONCAT(p.nama, ' ', v.nama)) nama, b.kode, b.kedaluwarsa, b.sisa, u.kode satuan, g.nama gudang, DATEDIFF(b.kedaluwarsa, ?) hari FROM stok_batch b JOIN gudang g ON g.id = b.gudang_id JOIN varian v ON v.id = b.varian_id JOIN produk p ON p.id = v.produk_id JOIN satuan u ON u.id = p.satuan_id
            WHERE b.kedaluwarsa <= ? AND b.sisa > 0 AND g.cabang_id = ? ORDER BY b.kedaluwarsa, b.id LIMIT $batas", [$this->t->tanggal(), $this->t->kini()->modify('+' . (int) $this->t->setelan('hari_kedaluwarsa') . ' days')->format('Y-m-d'), $cabang]);
    }

    /** @return array{string, string} */
    private function rentang(Isian $q): array
    {
        $sampai = $q->tanggal('sampai', $this->t->tanggal());
        $dari = $q->tanggal('dari', substr($sampai, 0, 8) . '01');
        if ($dari > $sampai) {
            throw new Galat(400, 'Tanggal awal harus sebelum tanggal akhir', 'dari');
        }
        return [$dari, $sampai];
    }

    /** Cabang yang dilaporkan: yang sedang dibuka, cabang tertentu, atau semua yang boleh dilihat (cabang_id = 0). @return list<int> */
    private function cabang(Isian $q): array
    {
        $p = $this->t->pelaku();
        $c = $q->bulat('cabang_id', 0, bawaan: $p->cabang);
        if ($c === 0) {
            return $p->cabangBoleh;
        }
        $p->wajibCabang($c);
        return [$c];
    }
}
