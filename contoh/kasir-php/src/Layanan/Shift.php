<?php
declare(strict_types=1);

namespace Kasir\Layanan;

use Kasir\Inti\Basis;
use Kasir\Inti\Galat;
use Kasir\Inti\Isian;
use Kasir\Inti\Toko;
use Throwable;

/** Shift kasir: modal laci, kas masuk dan keluar, lalu hitung uang saat tutup. */
final class Shift
{
    /** Uang yang seharusnya ada di laci shift s. */
    public const string KAS = "s.modal
        + (SELECT COALESCE(SUM(b.jumlah), 0) FROM pembayaran b JOIN metode_bayar m ON m.id = b.metode_id JOIN penjualan p ON p.id = b.penjualan_id WHERE p.shift_id = s.id AND m.jenis = 'tunai')
        - (SELECT COALESCE(SUM(p.kembali), 0) FROM penjualan p WHERE p.shift_id = s.id)
        - (SELECT COALESCE(SUM(r.tunai), 0) FROM retur_jual r WHERE r.shift_id = s.id)
        + (SELECT COALESCE(SUM(IF(k.jenis = 'masuk', k.jumlah, -k.jumlah)), 0) FROM kas_mutasi k WHERE k.shift_id = s.id)
        + (SELECT COALESCE(SUM(y.jumlah), 0) FROM piutang_bayar y JOIN metode_bayar m ON m.id = y.metode_id WHERE y.shift_id = s.id AND m.jenis = 'tunai')";

    public function __construct(private readonly Toko $t)
    {
    }

    /** Shift yang sedang dibuka pengguna ini. @return array<string, mixed> */
    public function terbuka(): array
    {
        return $this->sekarang() ?? throw new Galat(409, 'Buka shift dulu sebelum mulai berjualan');
    }

    /** @return array<string, mixed>|null */
    public function sekarang(): ?array
    {
        $s = $this->t->db->baris('SELECT s.id, s.modal, s.dibuka, m.id mesin_id, m.kode mesin, m.nama mesin_nama, m.gudang_id, g.cabang_id, c.nama cabang FROM shift s JOIN mesin m ON m.id = s.mesin_id JOIN gudang g ON g.id = m.gudang_id JOIN cabang c ON c.id = g.cabang_id
            WHERE s.pengguna_buka = ?', [$this->t->pelaku()->id]);
        if ($s !== null && $s['cabang_id'] !== $this->t->pelaku()->cabang) {
            throw new Galat(409, "Shift kamu masih terbuka di $s[cabang]. Pindah ke cabang itu dulu");
        }
        return $s;
    }

    /**
     * Pastikan shift ini tetap terbuka sampai transaksinya selesai. Wajib dipanggil di awal setiap transaksi yang menyentuh uang di laci,
     * supaya laci tidak bisa ditutup dari perangkat lain di tengah-tengahnya.
     */
    public function jaga(int $id): void
    {
        $this->t->db->baris('SELECT id FROM shift WHERE id = ? AND ditutup IS NULL LOCK IN SHARE MODE', [$id]) ?? throw new Galat(409, 'Shift sudah ditutup. Buka shift baru dulu');
    }

    /** @return array<string, mixed> */
    public function buka(Isian $isi): array
    {
        $db = $this->t->db;
        $p = $this->t->pelaku();
        $mesin = $db->baris('SELECT m.id, m.kode, m.aktif, g.cabang_id FROM mesin m JOIN gudang g ON g.id = m.gudang_id WHERE m.id = ?', [$isi->bulat('mesin_id', 1)]);
        if ($mesin === null || $mesin['aktif'] !== 1 || $mesin['cabang_id'] !== $p->cabang) {
            throw new Galat(404, 'Mesin kasir itu tidak ada di cabang ini', 'mesin_id');
        }
        $modal = $isi->bulat('modal', 0, 1_000_000_000);
        try {
            $db->transaksi(function () use ($db, $p, $mesin, $modal): void {
                $id = $db->tambah('shift', ['mesin_id' => $mesin['id'], 'pengguna_id' => $p->id, 'mesin_buka' => $mesin['id'], 'pengguna_buka' => $p->id, 'modal' => $modal, 'dibuka' => $this->t->waktu()]);
                $this->t->pakai(Jurnal::class)->catat($mesin['cabang_id'], 'shift', $id, "Modal laci $mesin[kode]", [Jurnal::KAS_LACI => $modal, Jurnal::KAS_BESAR => -$modal]);
            });
        } catch (Throwable $e) {
            throw match (true) {
                Basis::kembar($e, 'shift_mesin_buka') => new Galat(409, "Mesin $mesin[kode] masih dipakai kasir lain"),
                Basis::kembar($e, 'shift_pengguna_buka') => new Galat(409, 'Kamu masih punya shift yang terbuka'),
                default => $e,
            };
        }
        return $this->terbuka();
    }

    /** @return array<string, mixed> */
    public function tutup(Isian $isi): array
    {
        $db = $this->t->db;
        $shift = $this->terbuka();
        $hitung = $isi->bulat('uang_hitung', 0, 1_000_000_000_000);
        $catatan = $isi->teks('catatan', 200, '');
        $db->transaksi(function () use ($db, $shift, $hitung, $catatan): void {
            $db->baris('SELECT id FROM shift WHERE id = ? AND ditutup IS NULL FOR UPDATE', [$shift['id']]) ?? throw new Galat(409, 'Shift sudah ditutup');
            $sistem = $this->kas($shift['id']);
            $db->ubah('shift', $shift['id'], ['mesin_buka' => null, 'pengguna_buka' => null, 'ditutup' => $this->t->waktu(), 'uang_sistem' => $sistem, 'uang_hitung' => $hitung, 'catatan' => $catatan]);
            $this->t->pakai(Jurnal::class)->catat($shift['cabang_id'], 'shift', $shift['id'], "Setoran laci $shift[mesin]", [Jurnal::KAS_BESAR => $hitung, Jurnal::KAS_LACI => -$sistem, Jurnal::SELISIH_KAS => $sistem - $hitung]);
            $this->t->jejak('shift.tutup', 'shift', $shift['id'], ['sistem' => $sistem, 'hitung' => $hitung]);
        });
        return $this->lihat($shift['id']);
    }

    /** Uang yang seharusnya ada di laci. */
    public function kas(int $id): int
    {
        return (int) $this->t->db->nilai('SELECT CAST(' . self::KAS . ' AS SIGNED) FROM shift s WHERE s.id = ?', [$id]);
    }

    /** Uang masuk atau keluar laci di luar penjualan, misalnya beli galon atau setoran di tengah hari. */
    public function catatKas(Isian $isi): void
    {
        $db = $this->t->db;
        $shift = $this->terbuka();
        $jenis = $isi->pilihan('jenis', ['masuk', 'keluar']);
        $jumlah = $isi->bulat('jumlah', 1, 1_000_000_000);
        $ket = $isi->teks('ket', 160);
        $akun = $isi->pilihan('akun', [Jurnal::KAS_BESAR, Jurnal::BEBAN_LAIN, Jurnal::PENDAPATAN_LAIN], $jenis === 'keluar' ? Jurnal::BEBAN_LAIN : Jurnal::KAS_BESAR);
        $db->transaksi(function () use ($db, $shift, $jenis, $jumlah, $ket, $akun): void {
            $db->baris('SELECT id FROM shift WHERE id = ? AND ditutup IS NULL FOR UPDATE', [$shift['id']]) ?? throw new Galat(409, 'Shift sudah ditutup');
            if ($jenis === 'keluar' && $jumlah > ($ada = $this->kas($shift['id']))) {
                throw new Galat(409, 'Uang di laci hanya ' . Hitung::rupiah($ada), 'jumlah');
            }
            $jurnal = $this->t->pakai(Jurnal::class);
            $id = $db->tambah('kas_mutasi', ['shift_id' => $shift['id'], 'akun_id' => $jurnal->idAkun([$akun])[$akun], 'pengguna_id' => $this->t->pelaku()->id, 'jenis' => $jenis, 'jumlah' => $jumlah, 'ket' => $ket, 'waktu' => $this->t->waktu()]);
            $n = $jenis === 'masuk' ? $jumlah : -$jumlah;
            $jurnal->catat($shift['cabang_id'], 'kas', $id, $ket, [Jurnal::KAS_LACI => $n, $akun => -$n]);
        });
    }

    /** @return array<string, mixed> */
    public function lihat(int $id): array
    {
        $db = $this->t->db;
        $s = $db->baris('SELECT s.id, s.modal, s.dibuka, s.ditutup, s.uang_sistem, s.uang_hitung, s.catatan, s.pengguna_id, m.kode mesin, m.nama mesin_nama, g.cabang_id, p.nama kasir, CAST(' . self::KAS . ' AS SIGNED) kas
            FROM shift s JOIN mesin m ON m.id = s.mesin_id JOIN gudang g ON g.id = m.gudang_id JOIN pengguna p ON p.id = s.pengguna_id WHERE s.id = ?', [$id]) ?? throw new Galat(404, 'Shift tidak ada');
        $this->t->pelaku()->wajibCabang($s['cabang_id']);
        if ($s['pengguna_id'] !== $this->t->pelaku()->id) {
            $this->t->pelaku()->wajib('shift.lihat');
        }
        if ($s['ditutup'] === null && !$this->t->pelaku()->boleh('shift.lihat')) {
            unset($s['kas']); // kasir menghitung laci dulu, baru tahu berapa seharusnya
        }
        $s['penjualan'] = $db->baris("SELECT COUNT(*) jumlah, CAST(COALESCE(SUM(total), 0) AS SIGNED) total FROM penjualan WHERE shift_id = ? AND status = 'selesai'", [$id]);
        $s['metode'] = $db->semua("SELECT m.nama, m.jenis, COUNT(*) kali, CAST(SUM(b.jumlah - IF(m.jenis = 'tunai', p.kembali, 0)) AS SIGNED) jumlah FROM pembayaran b JOIN metode_bayar m ON m.id = b.metode_id JOIN penjualan p ON p.id = b.penjualan_id WHERE p.shift_id = ? GROUP BY m.id, m.nama, m.jenis ORDER BY m.id", [$id]);
        $s['kas_mutasi'] = $db->semua('SELECT k.jenis, k.jumlah, k.ket, k.waktu, a.nama akun FROM kas_mutasi k JOIN akun a ON a.id = k.akun_id WHERE k.shift_id = ? ORDER BY k.id', [$id]);
        $s['retur'] = $db->baris('SELECT COUNT(*) jumlah, CAST(COALESCE(SUM(total), 0) AS SIGNED) total, CAST(COALESCE(SUM(tunai), 0) AS SIGNED) tunai FROM retur_jual WHERE shift_id = ?', [$id]);
        return $s;
    }

    /** @return list<array<string, mixed>> */
    public function daftar(): array
    {
        $p = $this->t->pelaku();
        return $this->t->db->semua('SELECT s.id, s.dibuka, s.ditutup, s.modal, s.uang_sistem, s.uang_hitung, m.kode mesin, g.nama kasir, (SELECT COUNT(*) FROM penjualan x WHERE x.shift_id = s.id) transaksi,
            (SELECT CAST(COALESCE(SUM(x.total), 0) AS SIGNED) FROM penjualan x WHERE x.shift_id = s.id AND x.status = \'selesai\') total
            FROM shift s JOIN mesin m ON m.id = s.mesin_id JOIN gudang d ON d.id = m.gudang_id JOIN pengguna g ON g.id = s.pengguna_id
            WHERE d.cabang_id = ?' . ($p->boleh('shift.lihat') ? '' : ' AND s.pengguna_id = ' . $p->id) . ' ORDER BY s.id DESC LIMIT 60', [$p->cabang]);
    }

    /** @return list<array<string, mixed>> mesin kasir di cabang ini, beserta siapa yang sedang memakainya */
    public function mesin(): array
    {
        return $this->t->db->semua('SELECT m.id, m.kode, m.nama, p.nama dipakai FROM mesin m JOIN gudang g ON g.id = m.gudang_id LEFT JOIN shift s ON s.mesin_buka = m.id LEFT JOIN pengguna p ON p.id = s.pengguna_id WHERE g.cabang_id = ? AND m.aktif = 1 ORDER BY m.kode', [$this->t->pelaku()->cabang]);
    }
}
