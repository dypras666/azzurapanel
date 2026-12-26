<?php
declare(strict_types=1);

// php -S menyerahkan semua permintaan ke berkas ini, termasuk gambar dan skrip yang seharusnya dikirim apa adanya.
if (PHP_SAPI === 'cli-server' && is_file(__DIR__ . parse_url($_SERVER['REQUEST_URI'], PHP_URL_PATH)) && $_SERVER['REQUEST_URI'] !== '/index.php') {
    return false;
}

require dirname(__DIR__) . '/src/muat.php';
Kasir\Inti\Aplikasi::jalan();
