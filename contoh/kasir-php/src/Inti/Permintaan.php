<?php
declare(strict_types=1);

namespace Kasir\Inti;

/** Satu permintaan HTTP yang sudah dibaca. */
final readonly class Permintaan
{
    /** @param array<string, mixed> $kueri @param array<string, string> $kuki @param array<string, string> $kepala */
    public function __construct(public string $metode, public string $jalur, public array $kueri, public string $badan, public array $kuki, public string $ip, public array $kepala, public string $dasar = '')
    {
    }

    public static function dariServer(): self
    {
        $kepala = [];
        foreach ($_SERVER as $k => $v) {
            if (str_starts_with($k, 'HTTP_')) {
                $kepala[strtolower(strtr(substr($k, 5), '_', '-'))] = (string) $v;
            }
        }
        $kepala['content-type'] = (string) ($_SERVER['CONTENT_TYPE'] ?? '');
        $ip = (string) ($_SERVER['REMOTE_ADDR'] ?? '');
        // Alamat asli pengunjung hanya dipercaya kalau dikirim oleh proxy yang disebut di setelan.
        $proxy = array_filter(explode(',', Lingkungan::ambil('PROXY_DIPERCAYA')));
        if ($proxy !== [] && self::cocok($ip, $proxy) && filter_var($asli = trim(explode(',', $kepala['cf-connecting-ip'] ?? $kepala['x-real-ip'] ?? '')[0]), FILTER_VALIDATE_IP)) {
            $ip = $asli;
        }
        $badan = in_array($_SERVER['REQUEST_METHOD'] ?? 'GET', ['POST', 'PUT', 'DELETE'], true) ? (string) file_get_contents('php://input', length: 2_000_001) : '';
        $jalur = rawurldecode((string) parse_url($_SERVER['REQUEST_URI'] ?? '/', PHP_URL_PATH));
        $dasar = self::dasar($jalur);
        return new self($_SERVER['REQUEST_METHOD'] ?? 'GET', substr($jalur, strlen($dasar)) ?: '/', $_GET, $badan, array_filter($_COOKIE, is_string(...)), $ip, $kepala, $dasar);
    }

    /** Folder tempat aplikasi dipasang, misalnya /kasir. Kosong kalau punya domain sendiri. */
    private static function dasar(string $jalur): string
    {
        $skrip = (string) ($_SERVER['SCRIPT_NAME'] ?? '');
        if (!str_ends_with($skrip, '/index.php')) {
            return '';
        }
        $d = substr($skrip, 0, -10);
        if (!str_starts_with($jalur, "$d/") && str_ends_with($d, '/public')) {
            $d = substr($d, 0, -7); // folder public/ disembunyikan oleh .htaccess di atasnya
        }
        return str_starts_with($jalur, "$d/") ? $d : '';
    }

    /** @param list<string> $jaringan alamat IPv4 tunggal, blok seperti 10.88.0.0/16, atau alamat IPv6 persis */
    private static function cocok(string $ip, array $jaringan): bool
    {
        foreach ($jaringan as $j) {
            [$alamat, $bit] = explode('/', trim($j)) + [1 => '32'];
            if ($alamat === $ip) {
                return true;
            }
            $a = ip2long($ip);
            $b = ip2long($alamat);
            $topeng = (int) $bit <= 0 ? 0 : ~((1 << (32 - min(32, (int) $bit))) - 1);
            if ($a !== false && $b !== false && ($a & $topeng) === ($b & $topeng)) {
                return true;
            }
        }
        return false;
    }

    public function kepala(string $nama): string
    {
        return $this->kepala[$nama] ?? '';
    }

    public function aman(): bool
    {
        return ($_SERVER['HTTPS'] ?? '') === 'on' || $this->kepala('x-forwarded-proto') === 'https';
    }

    /** Isi JSON dari browser. */
    public function isian(): Isian
    {
        if (strlen($this->badan) > 2_000_000) {
            throw new Galat(413, 'Isian terlalu besar');
        }
        $isi = $this->badan === '' ? [] : json_decode($this->badan, true, 12);
        return is_array($isi) ? new Isian($isi) : throw new Galat(400, 'Isian bukan JSON yang sah');
    }
}
