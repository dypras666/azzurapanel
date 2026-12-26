<?php
declare(strict_types=1);

namespace Kasir\Inti;

use ErrorException;
use Kasir\Layanan\Akses;
use Kasir\Layanan\Awal;
use Kasir\Layanan\Keranjang;
use Kasir\Rute;
use PDOException;
use Throwable;

/** Menerjemahkan permintaan HTTP menjadi panggilan layanan, dan hasilnya menjadi JSON. */
final class Aplikasi
{
    private const string KUKI = 'kasir_sesi';
    private const int UMUR_KUKI = 14 * 3600;

    private ?Toko $toko = null;

    public static function jalan(): void
    {
        $awal = hrtime(true);
        ini_set('display_errors', '0'); // galat hanya ditulis ke catatan server, tidak pernah ke jawaban
        set_error_handler(static fn(int $jenis, string $pesan, string $berkas, int $baris): bool => (error_reporting() & $jenis) === 0 ? false : throw new ErrorException($pesan, 0, $jenis, $berkas, $baris), E_WARNING | E_NOTICE);
        $p = Permintaan::dariServer();
        header('X-Content-Type-Options: nosniff');
        header('Referrer-Policy: same-origin');
        header('X-Frame-Options: DENY');
        if (!str_starts_with($p->jalur, '/api/')) {
            Halaman::kirim($p);
            return;
        }
        $a = new self();
        try {
            [$status, $isi] = [200, $a->layani($p)];
        } catch (Galat $e) {
            [$status, $isi] = [$e->status, ['galat' => $e->getMessage()] + ($e->bidang === '' ? [] : ['bidang' => $e->bidang])];
        } catch (Throwable $e) {
            $kode = bin2hex(random_bytes(4));
            error_log("kasir [$kode] $p->metode $p->jalur: $e");
            [$status, $pesan] = match ($e instanceof PDOException ? $e->errorInfo[1] ?? 0 : 0) {
                1452 => [400, 'Ada pilihan yang sudah tidak ada. Muat ulang halamannya'], // ID yang dikirim baru saja dihapus orang lain
                1146, 1054 => [503, 'Database belum dipasang atau belum diperbarui. Jalankan alat/pasang.php'], // tabel atau kolomnya belum ada
                default => [500, "Ada kesalahan di dalam aplikasi. Kode $kode ada di catatan server"],
            };
            $isi = ['galat' => $pesan];
        }
        http_response_code($status);
        header('Content-Type: application/json; charset=utf-8');
        header('Cache-Control: no-store');
        if (Lingkungan::ambil('KASIR_WAKTU') === '1') {
            header(sprintf('Server-Timing: total;dur=%.2f, db;dur=%.2f, kueri;dur=%d', (hrtime(true) - $awal) / 1e6, ($a->toko->db->lamaKueri ?? 0) / 1e6, $a->toko->db->jumlahKueri ?? 0));
        }
        echo json_encode($isi, JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES | JSON_THROW_ON_ERROR);
    }

    private function layani(Permintaan $p): mixed
    {
        $jalur = substr($p->jalur, 5);
        if ($jalur === 'sehat') {
            Basis::dariLingkungan()->nilai('SELECT 1');
            return ['sehat' => true];
        }
        if ($p->metode !== 'GET') {
            $this->periksaAsal($p);
        }
        $t = $this->toko = new Toko(Basis::dariLingkungan());
        $akses = $t->pakai(Akses::class);
        $kunci = $p->kuki[self::KUKI] ?? '';
        switch ("$p->metode $jalur") {
            case 'POST masuk':
                $h = $akses->masuk($p->isian(), $p->ip);
                $this->kuki($p, $h['kunci'], self::UMUR_KUKI);
                return $h['pengguna'];
            case 'GET awal':
                return ['terpasang' => $t->pakai(Awal::class)->sudah(), 'perlu_kunci' => Lingkungan::ambil('KASIR_KUNCI_PASANG') !== ''];
            case 'POST awal':
                $isi = $p->isian();
                $wajib = Lingkungan::ambil('KASIR_KUNCI_PASANG');
                if ($wajib !== '' && !hash_equals($wajib, $isi->teks('kunci', 200, ''))) {
                    throw new Galat(403, 'Kunci pemasangan salah', 'kunci');
                }
                set_time_limit(300); // di disk yang lambat, membuat semua tabel bisa lebih lama dari batas bawaan PHP
                $t->pakai(Awal::class)->pasang($isi);
                $h = $akses->masuk(new Isian(['nama' => $isi->teks('nama_masuk', 40), 'sandi' => $isi->mentah()['sandi']]), $p->ip);
                $this->kuki($p, $h['kunci'], self::UMUR_KUKI);
                return $h['pengguna'];
        }
        $t->pelaku = $kunci === '' ? null : $akses->dariSesi($kunci, $p->ip);
        if ($t->pelaku === null) {
            throw new Galat(401, 'Masuk dulu');
        }
        switch ("$p->metode $jalur") {
            case 'GET saya':
                return $akses->saya();
            case 'POST keluar':
                $akses->keluar($kunci);
                $this->kuki($p, '', -1);
                return ['ok' => true];
            case 'POST saya/cabang':
                return $akses->pindahCabang($kunci, $p->isian());
            case 'POST saya/sandi':
                $akses->gantiSandi($p->isian(), $kunci);
                return ['ok' => true];
        }
        return $this->arahkan($p, $jalur, $t);
    }

    private function arahkan(Permintaan $p, string $jalur, Toko $t): mixed
    {
        $id = null;
        $pola = preg_replace_callback('~(?<=/)(\d{1,18})(?=/|$)~', static function (array $m) use (&$id): string {
            $id ??= (int) $m[1];
            return '#';
        }, $jalur, 1);
        $r = Rute::SEMUA["$p->metode $pola"] ?? throw new Galat(404, 'Alamat API ini tidak ada');
        [$izin, $kelas, $metode, $argumen] = $r;
        if ($izin !== '') {
            $t->pelaku()->wajib($izin);
        }
        $nilai = array_map(static fn(string $a): mixed => match ($a) {
            'i' => $id,
            'b' => $p->isian(),
            'q' => new Isian($p->kueri),
            'n' => null,
            'y' => true,
            't' => false,
            'd' => 'dipesan',
            'x' => 'batal',
        }, $argumen === '' ? [] : str_split($argumen));
        $h = $t->pakai($kelas)->$metode(...$nilai);
        return match (true) {
            $h instanceof Keranjang => $h->untukLayar(),
            is_int($h) => ['id' => $h],
            $h === null && $metode !== 'sekarang' => ['ok' => true],
            default => $h,
        };
    }

    /** Perintah yang mengubah data harus datang dari halaman aplikasi ini sendiri. */
    private function periksaAsal(Permintaan $p): void
    {
        if (!str_starts_with(strtolower($p->kepala('content-type')), 'application/json')) {
            throw new Galat(415, 'Kirim isian sebagai application/json');
        }
        $asal = $p->kepala('origin');
        if ($asal !== '' && strcasecmp((string) preg_replace('~^https?://~i', '', $asal), $p->kepala('host')) !== 0) {
            throw new Galat(403, 'Permintaan dari situs lain ditolak');
        }
    }

    private function kuki(Permintaan $p, string $isi, int $umur): void
    {
        setcookie(self::KUKI, $isi, ['expires' => $umur < 0 ? 1 : time() + $umur, 'path' => "$p->dasar/", 'httponly' => true, 'samesite' => 'Strict', 'secure' => $p->aman()]);
    }
}
