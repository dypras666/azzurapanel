<?php
declare(strict_types=1);

/*
 * Kecepatan PHP saja, tanpa database dan tanpa web server. Keluarannya JSON.
 *   php uji/cpu.php "Server A" > uji/angka/cpu-server-a.json
 * Setiap kerja diulang lima kali, dan yang dicatat adalah yang tercepat, supaya gangguan sesaat tidak ikut terhitung.
 */
$kerja = [
    'Hitungan' => static function (): int {
        $n = 0;
        for ($i = 1; $i < 1_500_000; $i++) {
            $n = ($n * 31 + $i % 7) % 1_000_003;
        }
        return $n;
    },
    'Array dan urut' => static function (): int {
        mt_srand(7);
        $l = [];
        for ($i = 0; $i < 20_000; $i++) {
            $l[] = ['id' => $i, 'harga' => mt_rand(100, 900_000), 'nama' => 'Barang ' . ($i % 977)];
        }
        usort($l, static fn(array $a, array $b): int => [$a['nama'], $a['harga']] <=> [$b['nama'], $b['harga']]);
        return $l[100]['id'];
    },
    'Teks dan regex' => static function (): int {
        $n = 0;
        for ($i = 0; $i < 60_000; $i++) {
            $s = ucwords(str_replace('_', ' ', "barang_nomor_{$i}_warna_biru"));
            $n += preg_match('/(\d+) Warna (\w+)/', $s, $m) + strlen($m[2]) + mb_strlen($s);
        }
        return $n;
    },
    'JSON' => static function (): int {
        $l = array_map(static fn(int $i): array => ['id' => $i, 'nama' => "Kopi bubuk $i", 'harga' => $i * 125, 'stok' => [$i, $i + 1, null], 'aktif' => true], range(1, 2_000));
        $n = 0;
        for ($i = 0; $i < 15; $i++) {
            $n += count(json_decode(json_encode($l, JSON_THROW_ON_ERROR), true));
        }
        return $n;
    },
    'Objek dan fungsi' => static function (): int {
        $o = new class {
            private int $n = 0;
            public function tambah(int $x): static
            {
                $this->n += $x;
                return $this;
            }
            public function hasil(): int
            {
                return $this->n;
            }
        };
        for ($i = 0; $i < 700_000; $i++) {
            $o->tambah($i & 3)->tambah(1);
        }
        return $o->hasil();
    },
    'Sidik SHA-256' => static function (): string {
        $s = str_repeat('kasir', 200);
        for ($i = 0; $i < 20_000; $i++) {
            $s = hash('sha256', $s) . $s;
            $s = substr($s, 0, 1_000);
        }
        return $s;
    },
    'Kata sandi (bcrypt)' => static fn(): string => password_hash('kasir', PASSWORD_BCRYPT, ['cost' => 10]),
];
$hasil = [];
foreach ($kerja as $nama => $f) {
    $terbaik = INF;
    for ($i = 0; $i < 5; $i++) {
        $awal = hrtime(true);
        $f();
        $terbaik = min($terbaik, (hrtime(true) - $awal) / 1e6);
    }
    $hasil[$nama] = round($terbaik, 2);
}
echo json_encode(['nama' => $argv[1] ?? 'server', 'php' => PHP_VERSION, 'mesin' => php_uname('m'), 'sistem' => PHP_OS_FAMILY, 'aman_utas' => (bool) PHP_ZTS, 'opcache' => function_exists('opcache_get_status') && (bool) ini_get('opcache.enable_cli'), 'ms' => $hasil], JSON_PRETTY_PRINT | JSON_UNESCAPED_UNICODE), "\n";
