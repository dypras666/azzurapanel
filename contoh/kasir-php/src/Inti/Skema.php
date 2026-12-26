<?php
declare(strict_types=1);

namespace Kasir\Inti;

/** Memasang tabel dari folder skema/. Langkah yang sudah selesai dicatat, jadi pemasangan yang terputus bisa dilanjutkan. */
final class Skema
{
    public function __construct(private readonly Basis $db)
    {
    }

    /** @param callable(string): void|null $lapor @return int jumlah perintah yang dijalankan */
    public function pasang(?callable $lapor = null): int
    {
        $this->db->jalankan('CREATE TABLE IF NOT EXISTS migrasi (berkas VARCHAR(60) NOT NULL PRIMARY KEY, langkah INT UNSIGNED NOT NULL, selesai TINYINT NOT NULL DEFAULT 0) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci');
        $n = 0;
        foreach (glob(dirname(__DIR__, 2) . '/skema/*.sql') ?: [] as $jalur) {
            $berkas = basename($jalur);
            $ada = $this->db->baris('SELECT langkah, selesai FROM migrasi WHERE berkas = ?', [$berkas]);
            if (($ada['selesai'] ?? 0) === 1) {
                continue;
            }
            $isi = preg_replace('/^--.*$/m', '', (string) file_get_contents($jalur));
            $perintah = array_values(array_filter(array_map(trim(...), explode(";\n", $isi . "\n"))));
            if ($ada === null) {
                $this->db->jalankan('INSERT INTO migrasi (berkas, langkah) VALUES (?, 0)', [$berkas]);
            }
            foreach (array_slice($perintah, $ada['langkah'] ?? 0) as $p) {
                $this->db->jalankan($p);
                $this->db->jalankan('UPDATE migrasi SET langkah = langkah + 1 WHERE berkas = ?', [$berkas]);
                $n++;
            }
            $this->db->jalankan('UPDATE migrasi SET selesai = 1 WHERE berkas = ?', [$berkas]);
            $lapor && $lapor("$berkas: " . count($perintah) . ' perintah');
        }
        return $n;
    }
}
