<?php
declare(strict_types=1);

namespace Kasir\Inti;

/** Setelan dari variabel lingkungan. Kalau server web tidak meneruskannya, dibaca dari berkas .env di folder aplikasi. */
final class Lingkungan
{
    /** @var array<string, string>|null */
    private static ?array $berkas = null;

    public static function ambil(string $kunci, string $bawaan = ''): string
    {
        $v = getenv($kunci);
        return $v !== false && $v !== '' ? $v : (self::berkas()[$kunci] ?? $bawaan);
    }

    /** @return array<string, string> */
    private static function berkas(): array
    {
        if (self::$berkas !== null) {
            return self::$berkas;
        }
        self::$berkas = [];
        $jalur = dirname(__DIR__, 2) . '/.env';
        foreach (is_file($jalur) ? file($jalur, FILE_IGNORE_NEW_LINES | FILE_SKIP_EMPTY_LINES) : [] as $baris) {
            if (preg_match('/^\s*([A-Z][A-Z0-9_]*)\s*=\s*(.*?)\s*$/', $baris, $m)) {
                self::$berkas[$m[1]] = trim($m[2], '"\'');
            }
        }
        return self::$berkas;
    }
}
