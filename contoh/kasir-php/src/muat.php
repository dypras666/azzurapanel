<?php
declare(strict_types=1);

// Memuat kelas Kasir\... dari folder ini. Tidak ada pustaka luar, jadi Composer tidak diperlukan.
spl_autoload_register(static function (string $kelas): void {
    if (str_starts_with($kelas, 'Kasir\\')) {
        require __DIR__ . '/' . strtr(substr($kelas, 6), '\\', '/') . '.php';
    }
});

date_default_timezone_set(Kasir\Inti\Lingkungan::ambil('TZ', 'Asia/Jakarta'));
mb_internal_encoding('UTF-8');
