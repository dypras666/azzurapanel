<?php
declare(strict_types=1);

// Menjalankan semua uji di uji/kelompok/, beberapa proses sekaligus. Tiap proses memakai database sementaranya sendiri, yang
// dibuat sekarang dan dihapus lagi sesudahnya. Database lain di server yang sama tidak pernah disentuh.
//   DATABASE_URL=mysql://root@127.0.0.1:3306/apa_saja php uji/jalankan.php [kelompok atau kata di nama uji ...] [--serentak=4]
// Penggunanya harus boleh membuat dan menghapus database bernama uji_kasir_...

use Kasir\Inti\Basis;
use Kasir\Inti\Lingkungan;

require dirname(__DIR__) . '/src/muat.php';
require __DIR__ . '/Alas.php';
require __DIR__ . '/Acak.php';
require __DIR__ . '/Peramban.php';
require __DIR__ . '/Regu.php';

const AWALAN = 'uji_kasir_';

/** Alamat database yang sama dengan DATABASE_URL, dengan nama database lain. */
function alamat(string $nama): string
{
    $u = parse_url(Lingkungan::ambil('DATABASE_URL', 'mysql://root@127.0.0.1:3306/kasir'));
    $masuk = ($u['user'] ?? '') . (isset($u['pass']) ? ":$u[pass]" : '');
    return "mysql://$masuk@" . ($u['host'] ?? '127.0.0.1') . ':' . ($u['port'] ?? 3306) . "/$nama";
}

function pusat(): Basis
{
    static $b = null;
    return $b ??= Basis::sambung(alamat('information_schema'));
}

function hapus(string $nama): void
{
    if (!str_starts_with($nama, AWALAN)) {
        throw new LogicException("$nama bukan database uji");
    }
    pusat()->jalankan("DROP DATABASE IF EXISTS `$nama`");
}

/** Jalankan beberapa skrip PHP, sebanyak-banyaknya $serentak sekaligus. @param list<list<string>> $perintah @param array<string, string> $lingkungan @return list<array{int, string}> kode keluar dan keluaran, urut */
function bersama(array $perintah, array $lingkungan = [], int $serentak = PHP_INT_MAX, ?callable $selesai = null): array
{
    $jalan = $hasil = [];
    $tunggu = array_keys($perintah);
    while ($tunggu !== [] || $jalan !== []) {
        while ($tunggu !== [] && count($jalan) < $serentak) {
            $i = array_shift($tunggu);
            $berkas = tempnam(sys_get_temp_dir(), 'uji');
            $p = proc_open([PHP_BINARY, ...$perintah[$i]], [['file', PHP_OS_FAMILY === 'Windows' ? 'NUL' : '/dev/null', 'r'], ['file', $berkas, 'w'], ['redirect', 1]], $pipa, null, $lingkungan + getenv());
            $jalan[$i] = [$p, $berkas];
        }
        foreach ($jalan as $i => [$p, $berkas]) {
            $s = proc_get_status($p);
            if (!$s['running']) {
                proc_close($p);
                $hasil[$i] = [$s['exitcode'], (string) file_get_contents($berkas)];
                unlink($berkas);
                unset($jalan[$i]);
                $selesai && $selesai($i, ...$hasil[$i]);
            }
        }
        usleep(5000);
    }
    ksort($hasil);
    return $hasil;
}

/**
 * Jalankan beberapa kelompok di satu database sementara. Kelompok yang datanya tidak dikembalikan sesudah tiap uji ('kembalikan' => false) selalu sendirian.
 * @param list<string> $kelompok @param list<string> $saring
 */
function regu(array $kelompok, array $saring): int
{
    $basis = AWALAN . $kelompok[0] . '_' . bin2hex(random_bytes(3));
    pusat()->jalankan("CREATE DATABASE `$basis` CHARACTER SET utf8mb4");
    register_shutdown_function(static fn() => hapus($basis));
    putenv('DATABASE_URL=' . alamat($basis));
    $a = null;
    $gagal = 0;
    foreach ($kelompok as $nama) {
        $k = require __DIR__ . "/kelompok/$nama.php"; // ['uji' => [judul => fungsi], 'siapkan' => fungsi|null, 'kembalikan' => bool]
        if ($a === null) {
            $a = new Alas(Basis::dariLingkungan());
            ($k['siapkan'] ?? static fn(Alas $a) => $a->siapkan())($a);
        }
        echo "$nama\n";
        foreach ($k['uji'] as $judul => $uji) {
            if (cocokSaringan($nama, $judul, $saring)) {
                $gagal += satuUji($a, $judul, $uji, $k['kembalikan'] ?? true);
            }
        }
    }
    return $gagal;
}

/** Saringan yang sama dengan nama sebuah kelompok memilih kelompok itu, selain itu dicari di judul ujinya. @param list<string> $saring */
function cocokSaringan(string $kelompok, string $judul, array $saring): bool
{
    return $saring === [] || in_array($kelompok, $saring, true) || array_filter($saring, static fn(string $s): bool => !is_file(__DIR__ . "/kelompok/$s.php") && stripos($judul, $s) !== false) !== [];
}

function satuUji(Alas $a, string $judul, callable $uji, bool $kembalikan): int
{
    $a->baru();
    $mulai = hrtime(true);
    $salah = null;
    try {
        if ($kembalikan) { // semua perubahan dibatalkan, jadi uji berikutnya mulai dari toko yang sama
            try {
                $a->db->transaksi(static function () use ($a, $uji): never {
                    $uji($a);
                    throw new Kembalikan();
                });
            } catch (Kembalikan) {
            }
        } else {
            $uji($a);
        }
    } catch (Throwable $e) {
        $salah = $e;
    }
    printf("  %s %s (%d ms)\n", $salah === null ? 'lulus' : 'GAGAL', $judul, intdiv(hrtime(true) - $mulai, 1_000_000));
    if ($salah === null) {
        return 0;
    }
    $jejak = [['file' => $salah->getFile(), 'line' => $salah->getLine()], ...$salah->getTrace()];
    $letak = array_values(array_filter($jejak, static fn(array $x): bool => str_contains($x['file'] ?? '', 'kelompok')))[0] ?? $jejak[0];
    echo '        ', $salah instanceof UjiGagal ? '' : $salah::class . ': ', $salah->getMessage(), "\n        di ", basename($letak['file']), ':', $letak['line'], "\n";
    return 1;
}

final class Kembalikan extends Exception
{
}

$saring = array_values(array_filter(array_slice($argv, 1), static fn(string $a): bool => $a[0] !== '-'));
$pilihan = [];
foreach (array_slice($argv, 1) as $x) {
    preg_match('/^--([a-z]+)=(.*)$/', $x, $m) && $pilihan[$m[1]] = $m[2];
}
if (isset($pilihan['pekerja'])) {
    Regu::pekerja();
    exit(0);
}
if (isset($pilihan['regu'])) {
    exit(regu(explode(',', $pilihan['regu']), $saring) > 0 ? 1 : 0);
}

$bersama = $tugas = [];
foreach (glob(__DIR__ . '/kelompok/*.php') ?: [] as $f) {
    $nama = basename($f, '.php');
    $k = require $f;
    if (array_filter(array_keys($k['uji']), static fn(string $j): bool => cocokSaringan($nama, $j, $saring)) === []) {
        continue;
    }
    ($k['kembalikan'] ?? true) ? $bersama[] = $nama : $tugas[] = [$nama];
}
$tugas = [...($bersama === [] ? [] : [$bersama]), ...$tugas]; // memasang database baru jauh lebih lama dari ujinya, jadi yang bisa berbagi dijalankan bersama
$serentak = max(1, (int) ($pilihan['serentak'] ?? 4));
$mulai = hrtime(true);
$lulus = $gagal = 0;
bersama(array_map(static fn(array $t): array => [__FILE__, '--regu=' . implode(',', $t), ...$saring], $tugas), [], $serentak, static function (int $i, int $kode, string $keluaran) use ($tugas, &$lulus, &$gagal): void {
    $lulus += preg_match_all('/^  lulus /m', $keluaran);
    $g = preg_match_all('/^  GAGAL /m', $keluaran);
    $gagal += $g > 0 ? $g : (int) ($kode !== 0);
    echo $keluaran, $kode === 0 || $g > 0 ? '' : implode(', ', $tugas[$i]) . " berhenti di tengah\n";
});
printf("%d lulus, %d gagal, %.1f detik\n", $lulus, $gagal, (hrtime(true) - $mulai) / 1e9);
exit($gagal > 0 || $lulus === 0 ? 1 : 0);
