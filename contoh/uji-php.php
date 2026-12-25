<?php
// Dijalankan panel sekali setelah PHP dipasang, untuk memastikan ekstensinya lengkap dan jalan di prosesor server.
$galat = [];
$ada = array_map('strtolower', get_loaded_extensions());
foreach (['apcu', 'bcmath', 'curl', 'exif', 'fileinfo', 'gd', 'gmp', 'iconv', 'intl', 'mbstring', 'mysqli', 'openssl', 'pdo_mysql', 'pdo_sqlite', 'redis', 'soap', 'sodium', 'sqlite3', 'xml', 'zend opcache', 'zip'] as $nama) {
    if (!in_array($nama, $ada, true)) {
        $galat[] = "ekstensi $nama tidak ada";
    }
}
$uji = [
    'curl' => fn() => curl_init('https://127.0.0.1/') !== false,
    'gd' => function () {
        ob_start();
        $jadi = imagewebp(imagecreatetruecolor(16, 16));
        return $jadi && strlen(ob_get_clean()) > 0;
    },
    'intl' => fn() => (new NumberFormatter('id_ID', NumberFormatter::DECIMAL))->format(1234.5) === '1.234,5',
    'mbstring' => fn() => mb_strtoupper('é') === 'É',
    'opcache' => fn() => opcache_get_status(false)['opcache_enabled'] === true,
    'openssl' => function () {
        [$kunci, $awal] = [random_bytes(32), random_bytes(12)];
        return openssl_decrypt(openssl_encrypt('uji', 'aes-256-gcm', $kunci, 0, $awal, $tanda), 'aes-256-gcm', $kunci, 0, $awal, $tanda) === 'uji';
    },
    'sandi' => fn() => password_verify('uji', password_hash('uji', PASSWORD_DEFAULT, ['cost' => 4])),
    'sqlite' => fn() => (new PDO('sqlite::memory:'))->query('SELECT 6 * 7')->fetchColumn() == 42,
    'xml' => fn() => (string) simplexml_load_string('<a><b>uji</b></a>')->b === 'uji',
];
foreach ($uji as $nama => $coba) {
    try {
        if (!$coba()) {
            $galat[] = "$nama salah menghitung";
        }
    } catch (Throwable $e) {
        $galat[] = "$nama: {$e->getMessage()}";
    }
}
http_response_code($galat ? 500 : 200);
echo 'PHP ', PHP_VERSION, $galat ? ' tidak lulus: ' . implode(', ', $galat) : ' jalan di prosesor ini', "\n";
