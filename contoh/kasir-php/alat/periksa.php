<?php
declare(strict_types=1);

// Mencocokkan stok, batch, jurnal, piutang, hutang, dan poin. Keluar dengan kode 1 kalau ada yang tidak cocok.

use Kasir\Inti\Basis;
use Kasir\Inti\Toko;
use Kasir\Layanan\Periksa;

require dirname(__DIR__) . '/src/muat.php';

$h = (new Toko(Basis::dariLingkungan()))->pakai(Periksa::class)->semua();
foreach ($h['hasil'] as $x) {
    echo $x['salah'] === 0 ? 'cocok  ' : 'SALAH  ', $x['nama'], $x['salah'] === 0 ? '' : " ($x[salah] baris, misalnya " . json_encode($x['contoh'][0]) . ')', "\n";
}
echo $h['beres'] ? "Semua cocok" : 'Ada yang tidak cocok', ", $h[lama_ms] ms\n";
exit($h['beres'] ? 0 : 1);
