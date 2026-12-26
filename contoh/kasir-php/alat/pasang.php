<?php
declare(strict_types=1);

// Memasang tabel dan pemilik pertama dari terminal, atau menambahkan tabel baru sesudah aplikasi diperbarui.
//   php alat/pasang.php                                  hanya memperbarui tabel
//   php alat/pasang.php "Toko Azzura" "Budi" budi        memasang dari awal, kata sandi ditanyakan lewat KASIR_SANDI atau stdin

use Kasir\Inti\Basis;
use Kasir\Inti\Galat;
use Kasir\Inti\Isian;
use Kasir\Inti\Skema;
use Kasir\Inti\Toko;
use Kasir\Layanan\Awal;

require dirname(__DIR__) . '/src/muat.php';

try {
    $t = new Toko(Basis::dariLingkungan());
    if ($argc < 4) {
        $n = (new Skema($t->db))->pasang(static function (string $s): void { echo "$s\n"; });
        echo $n === 0 ? "Tabel sudah yang terbaru.\n" : "Selesai, $n perintah.\n";
        echo $t->pakai(Awal::class)->sudah() ? '' : "Belum ada pengguna. Buka aplikasinya di browser untuk membuat pemilik pertama.\n";
        exit(0);
    }
    $sandi = getenv('KASIR_SANDI') ?: '';
    if ($sandi === '') {
        fwrite(STDERR, 'Kata sandi (8 huruf atau lebih): ');
        $sandi = trim((string) fgets(STDIN));
    }
    $t->pakai(Awal::class)->pasang(new Isian(['toko' => $argv[1], 'nama' => $argv[2], 'nama_masuk' => $argv[3], 'sandi' => $sandi]));
    echo "Selesai. Masuk sebagai $argv[3].\n";
} catch (Galat $e) {
    fwrite(STDERR, $e->getMessage() . "\n");
    exit(1);
}
