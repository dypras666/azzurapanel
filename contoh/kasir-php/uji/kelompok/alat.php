<?php
declare(strict_types=1);

$jalankan = static fn(array $argumen, array $lingkungan = []): array => bersama([[dirname(__DIR__, 2) . '/alat/' . $argumen[0], ...array_slice($argumen, 1)]], $lingkungan)[0];

return [
    'kembalikan' => false,
    'siapkan' => static fn(Alas $a) => null, // mulai dari database yang benar-benar kosong
    'uji' => [
        'memasang dari terminal' => static function (Alas $a) use ($jalankan): void {
            [$kode, $keluaran] = $jalankan(['pasang.php']);
            Alas::benar($kode === 0 && str_contains($keluaran, 'Belum ada pengguna'), "tabel saja: $kode $keluaran");
            [$kode, $keluaran] = $jalankan(['pasang.php']);
            Alas::benar($kode === 0 && str_contains($keluaran, 'Tabel sudah yang terbaru'), "sekali lagi: $kode $keluaran");
            [$kode, $keluaran] = $jalankan(['pasang.php', 'Toko Uji', 'Budi', 'budi'], ['KASIR_SANDI' => 'x']);
            Alas::benar($kode === 1 && str_contains($keluaran, '8 sampai 72'), "sandi pendek: $kode $keluaran");
            [$kode, $keluaran] = $jalankan(['pasang.php', 'Toko Uji', 'Budi', 'budi'], ['KASIR_SANDI' => Alas::SANDI]);
            Alas::sama([0, "Selesai. Masuk sebagai budi.\n"], [$kode, $keluaran], 'dengan pemiliknya');
            [$kode, $keluaran] = $jalankan(['pasang.php', 'Toko Uji', 'Budi', 'budi'], ['KASIR_SANDI' => Alas::SANDI]);
            Alas::sama([1, "Aplikasi ini sudah dipasang\n"], [$kode, $keluaran], 'yang sudah dipasang tidak ditimpa');
        },
        'memeriksa dari terminal' => static function (Alas $a) use ($jalankan): void {
            [$kode, $keluaran] = $jalankan(['periksa.php']);
            Alas::benar($kode === 0 && str_contains($keluaran, 'Semua cocok'), "toko kosong: $kode $keluaran");
            $a->db->jalankan("INSERT INTO penomoran (awalan, terakhir) VALUES ('JL/X', 3)");
            [$kode, $keluaran] = $jalankan(['periksa.php']);
            Alas::benar($kode === 1 && str_contains($keluaran, 'SALAH  Nomor struk tidak ada yang terlewat'), "nomor yang hilang: $kode $keluaran");
        },
        'kueri yang mengunci tidak menggabungkan tabel' => static function (): void {
            $n = 0;
            foreach (glob(dirname(__DIR__, 2) . '/src/*/*.php') ?: [] as $berkas) {
                $potong = preg_split('/FOR UPDATE|LOCK IN SHARE MODE/', preg_replace('~^\s*(//|/?\*).*$~m', '', (string) file_get_contents($berkas)));
                foreach (array_slice($potong, 0, -1) as $p) {
                    $sql = substr($p, max((int) strrpos($p, "('SELECT"), (int) strrpos($p, '("SELECT')) + 2);
                    while (($tanpa = preg_replace('/\([^()]*\)/', '', $sql)) !== $sql) { // subkueri tidak ikut terkunci
                        $sql = $tanpa;
                    }
                    str_contains($sql, ' JOIN ') && throw new UjiGagal(basename($berkas) . ": $sql");
                    $n++;
                }
            }
            Alas::benar($n >= 20, "hanya $n kueri yang diperiksa");
        },
        'susunan databasenya' => static function (Alas $a): void {
            $satu = static fn(string $sql): array => $a->db->kolom($sql);
            Alas::sama([], $satu("SELECT t.table_name FROM information_schema.tables t LEFT JOIN information_schema.table_constraints c ON c.table_schema = t.table_schema AND c.table_name = t.table_name AND c.constraint_type = 'PRIMARY KEY' WHERE t.table_schema = DATABASE() AND c.constraint_name IS NULL"), 'tabel tanpa kunci utama');
            Alas::sama([], $satu("SELECT table_name FROM information_schema.tables WHERE table_schema = DATABASE() AND (engine <> 'InnoDB' OR table_collation <> 'utf8mb4_general_ci')"), 'tabel yang bukan InnoDB atau urutan hurufnya berbeda');
            $n = $a->db->baris("SELECT (SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE()) tabel, (SELECT COUNT(*) FROM information_schema.referential_constraints WHERE constraint_schema = DATABASE()) relasi");
            Alas::benar($n['tabel'] >= 72 && $n['relasi'] >= 120, "hanya $n[tabel] tabel dan $n[relasi] relasi");
        },
    ],
];
