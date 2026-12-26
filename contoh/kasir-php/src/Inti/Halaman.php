<?php
declare(strict_types=1);

namespace Kasir\Inti;

/** Kerangka HTML antarmuka. Skrip dan gaya diberi penanda versi, jadi browser boleh menyimpannya tanpa takut memakai yang lama. */
final class Halaman
{
    public static function kirim(Permintaan $p): void
    {
        if ($p->jalur !== '/' && $p->jalur !== '/index.php') {
            http_response_code(404);
            header('Content-Type: text/plain; charset=utf-8');
            echo 'Tidak ada apa-apa di alamat ini.';
            return;
        }
        $folder = dirname(__DIR__, 2) . '/public/aset/';
        $peta = [];
        foreach (glob($folder . '*.js') ?: [] as $j) {
            $n = basename($j);
            $peta["$p->dasar/aset/$n"] = "$p->dasar/aset/$n?v=" . dechex((int) filemtime($j));
        }
        $impor = json_encode(['imports' => $peta], JSON_UNESCAPED_SLASHES | JSON_THROW_ON_ERROR);
        $gaya = "$p->dasar/aset/gaya.css?v=" . dechex((int) filemtime($folder . 'gaya.css'));
        header('Content-Type: text/html; charset=utf-8');
        header('Cache-Control: no-cache');
        header("Content-Security-Policy: default-src 'self'; script-src 'self' 'sha256-" . base64_encode(hash('sha256', $impor, true)) . "'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; base-uri 'self'; form-action 'self'; frame-ancestors 'none'");
        echo <<<HTML
            <!doctype html>
            <html lang="id">
            <head>
            <meta charset="utf-8">
            <meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
            <meta name="color-scheme" content="light dark">
            <title>Kasir</title>
            <base href="$p->dasar/">
            <link rel="icon" href="aset/ikon.svg" type="image/svg+xml">
            <link rel="stylesheet" href="$gaya">
            <script type="importmap">$impor</script>
            <script type="module" src="{$peta["$p->dasar/aset/app.js"]}"></script>
            </head>
            <body><div id="app"><p class="tengah">Memuat…</p></div><noscript>Aplikasi ini butuh JavaScript.</noscript></body>
            </html>
            HTML;
    }
}
