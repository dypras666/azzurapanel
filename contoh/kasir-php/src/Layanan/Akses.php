<?php
declare(strict_types=1);

namespace Kasir\Layanan;

use Kasir\Inti\Basis;
use Kasir\Inti\Galat;
use Kasir\Inti\Isian;
use Kasir\Inti\Pelaku;
use Kasir\Inti\Toko;
use Throwable;

/** Masuk, sesi, pengguna, peran, dan izin. */
final class Akses
{
    /** Izin yang dikenal aplikasi: kode ke kelompok dan keterangannya. */
    public const array IZIN = [
        'kasir.jual' => ['Kasir', 'Berjualan dan membuka shift sendiri'],
        'kasir.potongan' => ['Kasir', 'Memberi potongan harga manual'],
        'kasir.retur' => ['Kasir', 'Menerima retur dari pelanggan'],
        'kasir.batal' => ['Kasir', 'Membatalkan penjualan di shift yang sama'],
        'kasir.kas' => ['Kasir', 'Mencatat uang masuk dan keluar laci'],
        'shift.lihat' => ['Kasir', 'Melihat shift semua kasir'],
        'produk.lihat' => ['Produk', 'Melihat daftar produk'],
        'produk.ubah' => ['Produk', 'Menambah dan mengubah produk'],
        'harga.ubah' => ['Produk', 'Mengubah harga jual'],
        'promo.ubah' => ['Produk', 'Mengatur promo dan voucher'],
        'stok.lihat' => ['Persediaan', 'Melihat stok dan kartu stok'],
        'stok.opname' => ['Persediaan', 'Menghitung stok opname'],
        'stok.sahkan' => ['Persediaan', 'Mengesahkan hasil opname'],
        'stok.transfer' => ['Persediaan', 'Mengirim dan menerima transfer gudang'],
        'beli.lihat' => ['Pembelian', 'Melihat pesanan dan hutang'],
        'beli.ubah' => ['Pembelian', 'Membuat pesanan ke pemasok'],
        'beli.terima' => ['Pembelian', 'Menerima barang dan retur ke pemasok'],
        'hutang.bayar' => ['Pembelian', 'Membayar hutang pemasok'],
        'pelanggan.lihat' => ['Pelanggan', 'Melihat data pelanggan'],
        'pelanggan.ubah' => ['Pelanggan', 'Menambah dan mengubah pelanggan'],
        'piutang.terima' => ['Pelanggan', 'Menerima pembayaran piutang'],
        'laporan.jual' => ['Laporan', 'Melihat laporan penjualan dan stok'],
        'laporan.uang' => ['Laporan', 'Melihat laba, modal barang, dan jurnal'],
        'jurnal.catat' => ['Laporan', 'Menulis jurnal manual'],
        'pengguna.ubah' => ['Sistem', 'Mengatur pengguna dan peran'],
        'setelan.ubah' => ['Sistem', 'Mengubah setelan toko, cabang, dan mesin kasir'],
        'jejak.lihat' => ['Sistem', 'Melihat catatan perubahan'],
    ];

    private const string LAMA_SESI = '+14 hours';
    private const string SANDI_KOSONG = '$2y$10$usesomesillystringforeZBPJnVPTeq1nd4M7Gnd4gQ2WCTaeC3m'; // pembanding saat nama tidak ada, supaya lamanya sama

    public function __construct(private readonly Toko $t)
    {
    }

    /** @return array{kunci: string, pengguna: array<string, mixed>} kunci sesi untuk kuki */
    public function masuk(Isian $isi, string $ip): array
    {
        $db = $this->t->db;
        $nama = mb_strtolower($isi->teks('nama', 40));
        $sandi = $isi->mentah()['sandi'] ?? '';
        $sejak = $this->t->kini()->modify('-15 minutes')->format('Y-m-d H:i:s');
        if ($db->nilai('SELECT COUNT(*) FROM percobaan_masuk WHERE nama_masuk = ? AND waktu > ?', [$nama, $sejak]) >= 8 || $db->nilai('SELECT COUNT(*) FROM percobaan_masuk WHERE ip = ? AND waktu > ?', [$ip, $sejak]) >= 40) {
            throw new Galat(429, 'Terlalu banyak percobaan. Coba lagi 15 menit lagi');
        }
        $p = $db->baris('SELECT id, sandi FROM pengguna WHERE nama_masuk = ? AND aktif = 1', [$nama]);
        if (!password_verify(is_string($sandi) ? substr($sandi, 0, 200) : '', $p['sandi'] ?? self::SANDI_KOSONG) || $p === null) {
            $db->tambah('percobaan_masuk', ['nama_masuk' => $nama, 'ip' => $ip, 'waktu' => $this->t->waktu()]);
            throw new Galat(401, 'Nama atau kata sandi salah');
        }
        $db->ubah('pengguna', $p['id'], ['terakhir_masuk' => $this->t->waktu()] + (password_needs_rehash($p['sandi'], PASSWORD_DEFAULT) ? ['sandi' => password_hash($sandi, PASSWORD_DEFAULT)] : []));
        $cabang = $db->nilai('SELECT x.cabang_id FROM pengguna_cabang x JOIN cabang c ON c.id = x.cabang_id AND c.aktif = 1 WHERE x.pengguna_id = ? ORDER BY EXISTS (SELECT 1 FROM shift s JOIN mesin m ON m.id = s.mesin_id JOIN gudang g ON g.id = m.gudang_id WHERE s.pengguna_buka = x.pengguna_id AND g.cabang_id = x.cabang_id) DESC, x.cabang_id LIMIT 1', [$p['id']]) ?? throw new Galat(403, 'Pengguna ini belum punya cabang');
        $kunci = rtrim(strtr(base64_encode(random_bytes(32)), '+/', '-_'), '=');
        $db->jalankan('DELETE FROM sesi WHERE kedaluwarsa < ?', [$this->t->waktu()]);
        $db->jalankan('DELETE FROM percobaan_masuk WHERE nama_masuk = ? OR waktu < ?', [$nama, $sejak]);
        $db->tambah('sesi', ['sidik' => hash('sha256', $kunci), 'pengguna_id' => $p['id'], 'cabang_id' => $cabang, 'dibuat' => $this->t->waktu(), 'kedaluwarsa' => $this->t->kini()->modify(self::LAMA_SESI)->format('Y-m-d H:i:s'), 'ip' => $ip]);
        $this->t->pelaku = $this->dariSesi($kunci, $ip);
        return ['kunci' => $kunci, 'pengguna' => $this->saya()];
    }

    /** Dipanggil di setiap permintaan, jadi semuanya dalam satu kueri. */
    public function dariSesi(string $kunci, string $ip): ?Pelaku
    {
        $s = $this->t->db->baris("SELECT g.id, g.nama, p.nama peran, s.cabang_id,
            (SELECT GROUP_CONCAT(i.kode) FROM peran_izin x JOIN izin i ON i.id = x.izin_id WHERE x.peran_id = g.peran_id) izin,
            (SELECT GROUP_CONCAT(x.cabang_id) FROM pengguna_cabang x WHERE x.pengguna_id = g.id) cabang
            FROM sesi s JOIN pengguna g ON g.id = s.pengguna_id AND g.aktif = 1 JOIN peran p ON p.id = g.peran_id WHERE s.sidik = ? AND s.kedaluwarsa > ?", [hash('sha256', $kunci), $this->t->waktu()]);
        if ($s === null) {
            return null;
        }
        $cabang = array_map(intval(...), explode(',', $s['cabang'] ?? ''));
        return in_array($s['cabang_id'], $cabang, true) ? new Pelaku($s['id'], $s['nama'], $s['peran'], $s['cabang_id'], $cabang, array_fill_keys(explode(',', $s['izin'] ?? ''), true), $ip) : null;
    }

    public function keluar(string $kunci): void
    {
        $this->t->db->jalankan('DELETE FROM sesi WHERE sidik = ?', [hash('sha256', $kunci)]);
    }

    /** @return array<string, mixed> */
    public function pindahCabang(string $kunci, Isian $isi): array
    {
        $cabang = $isi->bulat('cabang_id', 1);
        $this->t->pelaku()->wajibCabang($cabang);
        $this->t->db->jalankan('UPDATE sesi SET cabang_id = ? WHERE sidik = ?', [$cabang, hash('sha256', $kunci)]);
        $this->t->pelaku = $this->dariSesi($kunci, $this->t->pelaku()->ip);
        return $this->saya();
    }

    /** Yang dibutuhkan antarmuka saat dibuka. @return array<string, mixed> */
    public function saya(): array
    {
        $p = $this->t->pelaku();
        $s = $this->t->semuaSetelan();
        return ['id' => $p->id, 'nama' => $p->nama, 'peran' => $p->peran, 'cabang' => $p->cabang, 'izin' => array_keys($p->izin),
            'daftar_cabang' => $this->t->db->semua('SELECT id, kode, nama FROM cabang WHERE aktif = 1 AND id IN (' . Basis::tanda(count($p->cabangBoleh)) . ') ORDER BY nama', $p->cabangBoleh),
            'toko' => ['nama' => $s['nama_toko'], 'kaki_struk' => $s['kaki_struk'], 'npwp' => $s['npwp'], 'bulat_tunai' => (int) $s['bulat_tunai'], 'nilai_poin' => (int) $s['nilai_poin'], 'hari_retur' => (int) $s['hari_retur']]];
    }

    public function gantiSandi(Isian $isi, string $kunci): void
    {
        $db = $this->t->db;
        $id = $this->t->pelaku()->id;
        if (!password_verify((string) ($isi->mentah()['lama'] ?? ''), $db->nilai('SELECT sandi FROM pengguna WHERE id = ?', [$id]))) {
            throw new Galat(400, 'Kata sandi lama salah', 'lama');
        }
        $db->ubah('pengguna', $id, ['sandi' => self::sandiBaru($isi, 'baru')]);
        $db->jalankan('DELETE FROM sesi WHERE pengguna_id = ? AND sidik <> ?', [$id, hash('sha256', $kunci)]);
        $this->t->jejak('sandi.ganti', 'pengguna', $id);
    }

    /** @return array<string, mixed> */
    public function daftarPengguna(): array
    {
        $db = $this->t->db;
        $cabang = [];
        foreach ($db->semua('SELECT pengguna_id, cabang_id FROM pengguna_cabang') as $x) {
            $cabang[$x['pengguna_id']][] = $x['cabang_id'];
        }
        $izin = [];
        foreach ($db->semua('SELECT x.peran_id, i.kode FROM peran_izin x JOIN izin i ON i.id = x.izin_id') as $x) {
            $izin[$x['peran_id']][] = $x['kode'];
        }
        return ['pengguna' => array_map(static fn(array $g): array => $g + ['cabang' => $cabang[$g['id']] ?? []], $db->semua('SELECT g.id, g.nama, g.nama_masuk, g.aktif, g.peran_id, p.nama peran, g.dibuat, g.terakhir_masuk FROM pengguna g JOIN peran p ON p.id = g.peran_id ORDER BY g.aktif DESC, g.nama')),
            'peran' => array_map(static fn(array $p): array => $p + ['izin' => $izin[$p['id']] ?? []], $db->semua('SELECT id, kode, nama, bawaan, (SELECT COUNT(*) FROM pengguna g WHERE g.peran_id = peran.id) pengguna FROM peran ORDER BY id')),
            'izin' => $db->semua('SELECT id, kode, kelompok, ket FROM izin ORDER BY id'), 'cabang' => $db->semua('SELECT id, kode, nama FROM cabang ORDER BY nama')];
    }

    public function simpanPengguna(?int $id, Isian $isi): int
    {
        $db = $this->t->db;
        $data = ['nama' => $isi->teks('nama', 80), 'nama_masuk' => mb_strtolower($isi->teks('nama_masuk', 40)), 'peran_id' => $isi->bulat('peran_id', 1), 'aktif' => $isi->ya('aktif', true)];
        if (!preg_match('/^[a-z0-9._-]{3,40}$/', $data['nama_masuk'])) {
            throw new Galat(400, 'Nama masuk hanya boleh huruf kecil, angka, titik, dan tanda hubung, paling sedikit 3', 'nama_masuk');
        }
        $cabang = $isi->daftarId('cabang', 200);
        if ($cabang === []) {
            throw new Galat(400, 'Pilih paling sedikit satu cabang', 'cabang');
        }
        if ($id === null || $isi->ada('sandi')) {
            $data['sandi'] = self::sandiBaru($isi, 'sandi');
        }
        try {
            return $db->transaksi(function () use ($db, $id, $data, $cabang): int {
                if ($id === null) {
                    $id = $db->tambah('pengguna', $data + ['dibuat' => $this->t->waktu()]);
                } else {
                    $db->nilai('SELECT id FROM pengguna WHERE id = ? FOR UPDATE', [$id]) ?? throw new Galat(404, 'Pengguna tidak ada');
                    $db->ubah('pengguna', $id, $data);
                    if (!$data['aktif'] || isset($data['sandi'])) {
                        $db->jalankan('DELETE FROM sesi WHERE pengguna_id = ?', [$id]);
                    }
                }
                $db->jalankan('DELETE FROM pengguna_cabang WHERE pengguna_id = ?', [$id]);
                $db->tambahBanyak('pengguna_cabang', ['pengguna_id', 'cabang_id'], array_map(static fn(int $c): array => [$id, $c], $cabang));
                $this->wajibAdaPengatur();
                $this->t->jejak('pengguna.simpan', 'pengguna', $id, ['nama' => $data['nama']]);
                return $id;
            });
        } catch (Throwable $e) {
            throw Basis::kembar($e, 'pengguna_masuk') ? new Galat(409, "Nama masuk $data[nama_masuk] sudah dipakai", 'nama_masuk') : $e;
        }
    }

    public function simpanPeran(?int $id, Isian $isi): int
    {
        $db = $this->t->db;
        $nama = $isi->teks('nama', 60);
        $izin = $isi->daftarId('izin');
        return $db->transaksi(function () use ($db, $id, $nama, $izin): int {
            if ($id === null) {
                $id = $db->tambah('peran', ['kode' => 'p' . bin2hex(random_bytes(6)), 'nama' => $nama]);
            } else {
                $db->nilai('SELECT id FROM peran WHERE id = ? FOR UPDATE', [$id]) ?? throw new Galat(404, 'Peran tidak ada');
                $db->ubah('peran', $id, ['nama' => $nama]);
            }
            $db->jalankan('DELETE FROM peran_izin WHERE peran_id = ?', [$id]);
            $db->tambahBanyak('peran_izin', ['peran_id', 'izin_id'], array_map(static fn(int $i): array => [$id, $i], $izin));
            $this->wajibAdaPengatur();
            $this->t->jejak('peran.simpan', 'peran', $id, ['nama' => $nama, 'izin' => count($izin)]);
            return $id;
        });
    }

    public function hapusPeran(int $id): void
    {
        $db = $this->t->db;
        $p = $db->baris('SELECT bawaan, (SELECT COUNT(*) FROM pengguna g WHERE g.peran_id = peran.id) dipakai FROM peran WHERE id = ?', [$id]) ?? throw new Galat(404, 'Peran tidak ada');
        if ($p['bawaan'] === 1 || $p['dipakai'] > 0) {
            throw new Galat(409, $p['bawaan'] === 1 ? 'Peran bawaan tidak bisa dihapus' : "Peran ini masih dipakai $p[dipakai] pengguna");
        }
        $db->jalankan('DELETE FROM peran WHERE id = ?', [$id]);
    }

    /** Jangan sampai semua orang terkunci di luar halaman pengguna. */
    private function wajibAdaPengatur(): void
    {
        if ($this->t->db->nilai("SELECT 1 FROM pengguna g JOIN peran_izin x ON x.peran_id = g.peran_id JOIN izin i ON i.id = x.izin_id AND i.kode = 'pengguna.ubah' JOIN pengguna_cabang c ON c.pengguna_id = g.id WHERE g.aktif = 1 LIMIT 1") === null) {
            throw new Galat(409, 'Harus ada paling sedikit satu pengguna aktif yang bisa mengatur pengguna');
        }
    }

    public static function sandiBaru(Isian $isi, string $k): string
    {
        $s = $isi->mentah()[$k] ?? '';
        if (!is_string($s) || strlen($s) < 8 || strlen($s) > 72) {
            throw new Galat(400, 'Kata sandi harus 8 sampai 72 huruf', $k);
        }
        return password_hash($s, PASSWORD_DEFAULT);
    }
}
