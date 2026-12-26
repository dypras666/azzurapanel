<?php
declare(strict_types=1);

namespace Kasir\Layanan;

use Kasir\Inti\Basis;
use Kasir\Inti\Galat;
use Kasir\Inti\Isian;
use Kasir\Inti\Toko;
use Throwable;

/** Pelanggan beserta poin dan piutangnya, dan pemasok. */
final class Mitra
{
    public function __construct(private readonly Toko $t)
    {
    }

    /** @return array<string, mixed> */
    public function daftarPelanggan(Isian $q): array
    {
        $cari = '%' . $q->teks('cari', 60, '') . '%';
        $hal = $q->bulat('halaman', 1, 10_000, 1);
        $db = $this->t->db;
        $w = 'p.aktif = 1 AND (p.nama LIKE ? OR p.kode LIKE ? OR p.telepon LIKE ?)';
        return ['jumlah' => $db->nilai("SELECT COUNT(*) FROM pelanggan p WHERE $w", [$cari, $cari, $cari]), 'halaman' => $hal,
            'baris' => $db->semua("SELECT p.id, p.kode, p.nama, p.telepon, p.saldo_poin, p.saldo_piutang, p.batas_piutang, t.nama tingkat FROM pelanggan p JOIN tingkat_member t ON t.id = p.tingkat_id WHERE $w ORDER BY p.nama LIMIT 50 OFFSET " . ($hal - 1) * 50, [$cari, $cari, $cari])];
    }

    /** @return array<string, mixed> */
    public function lihatPelanggan(int $id): array
    {
        $db = $this->t->db;
        $p = $db->baris('SELECT p.*, t.nama tingkat FROM pelanggan p JOIN tingkat_member t ON t.id = p.tingkat_id WHERE p.id = ?', [$id]) ?? throw new Galat(404, 'Pelanggan tidak ada');
        $p['poin'] = $db->semua('SELECT m.jenis, m.jumlah, m.saldo, m.waktu, p.nomor FROM poin_mutasi m LEFT JOIN penjualan p ON p.id = m.penjualan_id WHERE m.pelanggan_id = ? ORDER BY m.id DESC LIMIT 30', [$id]);
        $p['piutang'] = $db->semua('SELECT u.id, u.jumlah, u.sisa, u.jatuh_tempo, p.nomor, p.waktu FROM piutang u JOIN penjualan p ON p.id = u.penjualan_id WHERE u.pelanggan_id = ? AND u.sisa > 0 ORDER BY u.jatuh_tempo, u.id', [$id]);
        $p['belanja'] = $db->semua("SELECT id, nomor, waktu, total FROM penjualan WHERE pelanggan_id = ? AND status = 'selesai' ORDER BY id DESC LIMIT 20", [$id]);
        return $p;
    }

    public function simpanPelanggan(?int $id, Isian $isi): int
    {
        $data = ['tingkat_id' => $isi->bulat('tingkat_id', 1), 'kode' => strtoupper($isi->teks('kode', 20)), 'nama' => $isi->teks('nama', 100), 'telepon' => $isi->teks('telepon', 30, ''), 'alamat' => $isi->teks('alamat', 200, ''), 'batas_piutang' => $isi->bulat('batas_piutang', 0, bawaan: 0)];
        return $this->simpan('pelanggan', 'pelanggan_kode', 'Kode pelanggan', $id, $data, ['dibuat' => $this->t->waktu()]);
    }

    /** Ubah saldo poin dan catat asalnya. Panggil di dalam transaksi. */
    public function poin(int $pelanggan, string $jenis, int $jumlah, ?int $penjualan): void
    {
        if ($jumlah === 0) {
            return;
        }
        $db = $this->t->db;
        $db->jalankan('UPDATE pelanggan SET saldo_poin = saldo_poin + ? WHERE id = ?', [$jumlah, $pelanggan]);
        $db->tambah('poin_mutasi', ['pelanggan_id' => $pelanggan, 'penjualan_id' => $penjualan, 'jenis' => $jenis, 'jumlah' => $jumlah, 'saldo' => $db->nilai('SELECT saldo_poin FROM pelanggan WHERE id = ?', [$pelanggan]), 'waktu' => $this->t->waktu()]);
    }

    public function ubahPoin(int $id, Isian $isi): void
    {
        $n = $isi->bulat('jumlah', -1_000_000, 1_000_000);
        $alasan = $isi->teks('alasan', 160);
        $this->t->db->transaksi(function () use ($id, $n, $alasan): void {
            $ada = $this->t->db->nilai('SELECT saldo_poin FROM pelanggan WHERE id = ? FOR UPDATE', [$id]) ?? throw new Galat(404, 'Pelanggan tidak ada');
            if ($ada + $n < 0) {
                throw new Galat(409, "Poin hanya $ada", 'jumlah');
            }
            $this->poin($id, 'ubah', $n, null);
            $this->t->jejak('pelanggan.poin', 'pelanggan', $id, ['jumlah' => $n, 'alasan' => $alasan]);
        });
    }

    /** Terima pembayaran piutang, melunasi yang jatuh temponya paling dekat dulu. Tunai masuk ke laci shift yang sedang terbuka. @return array{sisa: int} */
    public function bayarPiutang(int $id, Isian $isi): array
    {
        $db = $this->t->db;
        $jumlah = $isi->bulat('jumlah', 1);
        $m = $db->baris("SELECT m.id, m.jenis, a.kode akun FROM metode_bayar m JOIN akun a ON a.id = m.akun_id WHERE m.kode = ? AND m.aktif = 1 AND m.jenis IN ('tunai', 'nontunai')", [$isi->teks('metode', 20, 'tunai')]) ?? throw new Galat(400, 'Cara bayar tidak dikenal', 'metode');
        $shift = $m['jenis'] === 'tunai' ? $this->t->pakai(Shift::class)->terbuka() : null;
        return $db->transaksi(function () use ($db, $id, $jumlah, $m, $shift): array {
            $shift === null || $this->t->pakai(Shift::class)->jaga($shift['id']);
            $p = $db->baris('SELECT nama, saldo_piutang FROM pelanggan WHERE id = ? FOR UPDATE', [$id]) ?? throw new Galat(404, 'Pelanggan tidak ada');
            if ($jumlah > $p['saldo_piutang']) {
                throw new Galat(409, "Piutang $p[nama] hanya " . Hitung::rupiah($p['saldo_piutang']), 'jumlah');
            }
            $sisa = $jumlah;
            $awal = null;
            $milik = []; // cabang yang memberi piutang ke jumlah yang dilunasi
            foreach ($db->semua('SELECT u.id, u.sisa, (SELECT p.cabang_id FROM penjualan p WHERE p.id = u.penjualan_id) cabang_id FROM piutang u WHERE u.pelanggan_id = ? AND u.sisa > 0 ORDER BY u.jatuh_tempo, u.id FOR UPDATE', [$id]) as $u) {
                $n = min($sisa, $u['sisa']);
                if ($n === 0) {
                    break;
                }
                $db->jalankan('UPDATE piutang SET sisa = sisa - ? WHERE id = ?', [$n, $u['id']]);
                $b = $db->tambah('piutang_bayar', ['piutang_id' => $u['id'], 'shift_id' => $shift['id'] ?? null, 'metode_id' => $m['id'], 'pengguna_id' => $this->t->pelaku()->id, 'jumlah' => $n, 'waktu' => $this->t->waktu()]);
                $awal ??= $b;
                $milik[$u['cabang_id']] = ($milik[$u['cabang_id']] ?? 0) + $n;
                $sisa -= $n;
            }
            $db->jalankan('UPDATE pelanggan SET saldo_piutang = saldo_piutang - ? WHERE id = ?', [$jumlah, $id]);
            // Piutang boleh dibayar di cabang mana saja. Uangnya masuk ke cabang ini, dan cabang yang memberi piutang menagihnya lewat akun antar cabang.
            $sini = $this->t->pelaku()->cabang;
            $jurnal = $this->t->pakai(Jurnal::class);
            $jurnal->catat($sini, 'piutang_bayar', $awal, "Bayar piutang $p[nama]", [$m['akun'] => $jumlah, Jurnal::PIUTANG => -($milik[$sini] ?? 0), Jurnal::ANTAR_CABANG => ($milik[$sini] ?? 0) - $jumlah]);
            foreach (array_diff_key($milik, [$sini => 1]) as $c => $n) {
                $jurnal->catat($c, 'piutang_bayar', $awal, "$p[nama] bayar piutang di cabang lain", [Jurnal::ANTAR_CABANG => $n, Jurnal::PIUTANG => -$n]);
            }
            return ['sisa' => $p['saldo_piutang'] - $jumlah];
        });
    }

    /** @return list<array<string, mixed>> */
    public function daftarPemasok(): array
    {
        return $this->t->db->semua('SELECT p.id, p.kode, p.nama, p.telepon, p.alamat, p.tempo_hari, (SELECT CAST(COALESCE(SUM(h.sisa), 0) AS SIGNED) FROM hutang h WHERE h.pemasok_id = p.id AND h.sisa > 0) hutang, (SELECT COUNT(*) FROM pemasok_varian v WHERE v.pemasok_id = p.id) barang FROM pemasok p WHERE p.aktif = 1 ORDER BY p.nama');
    }

    public function simpanPemasok(?int $id, Isian $isi): int
    {
        return $this->simpan('pemasok', 'pemasok_kode', 'Kode pemasok', $id, ['kode' => strtoupper($isi->teks('kode', 20)), 'nama' => $isi->teks('nama', 100), 'telepon' => $isi->teks('telepon', 30, ''), 'alamat' => $isi->teks('alamat', 200, ''), 'tempo_hari' => $isi->bulat('tempo_hari', 0, 365, 0)]);
    }

    /** @param array<string, mixed> $data @param array<string, mixed> $baru */
    private function simpan(string $tabel, string $indeks, string $sebutan, ?int $id, array $data, array $baru = []): int
    {
        $db = $this->t->db;
        try {
            if ($id === null) {
                $id = $db->tambah($tabel, $data + $baru);
            } else {
                $db->nilai("SELECT id FROM $tabel WHERE id = ?", [$id]) ?? throw new Galat(404, ucfirst($tabel) . ' tidak ada');
                $db->ubah($tabel, $id, $data);
            }
        } catch (Throwable $e) {
            throw Basis::kembar($e, $indeks) ? new Galat(409, "$sebutan $data[kode] sudah dipakai", 'kode') : $e;
        }
        $this->t->jejak("$tabel.simpan", $tabel, $id, ['nama' => $data['nama']]);
        return $id;
    }
}
