<?php
declare(strict_types=1);

use Kasir\Inti\Basis;
use Kasir\Inti\Galat;

/** Beberapa proses PHP yang sudah siap dan tinggal menunggu perintah, supaya pekerjaannya benar-benar dimulai bersamaan. */
final class Regu
{
    /** @var list<array{resource, array<int, resource>}> */
    private array $anggota = [];

    public function __construct(int $n)
    {
        for ($i = 0; $i < $n; $i++) {
            $p = proc_open([PHP_BINARY, __DIR__ . '/jalankan.php', '--pekerja=ya'], [['pipe', 'r'], ['pipe', 'w'], STDERR], $pipa, null, getenv());
            $this->anggota[] = [$p, $pipa];
        }
    }

    /**
     * Beri tiap anggota sederet panggilan, mulai bersamaan, lalu tunggu semuanya.
     * @param list<array{0: string, 1: list<array{0: string, 1: string, 2: list<mixed>}>}> $tugas pengguna, lalu kelas, metode, dan isinya
     * @return list<list<array{0: int, 1: mixed}>> 200 dan hasilnya, atau status dan pesan penolakannya
     */
    public function serentak(array $tugas): array
    {
        foreach ($tugas as $i => $t) {
            fwrite($this->anggota[$i][1][0], json_encode($t, JSON_THROW_ON_ERROR) . "\n");
        }
        return array_map(fn(int $i): array => json_decode((string) fgets($this->anggota[$i][1][1]), true) ?? throw new UjiGagal("pekerja $i berhenti di tengah"), array_keys($tugas));
    }

    public function bubar(): void
    {
        foreach ($this->anggota as [$p, $pipa]) {
            fclose($pipa[0]);
            fclose($pipa[1]);
            proc_close($p);
        }
        $this->anggota = [];
    }

    /** Isi proses anggotanya. */
    public static function pekerja(): void
    {
        $a = new Alas(Basis::dariLingkungan());
        while (($b = fgets(STDIN)) !== false) {
            [$siapa, $langkah] = json_decode($b, true);
            $a->baru();
            $hasil = [];
            foreach ($langkah as [$kelas, $metode, $isi]) {
                try {
                    $siapa === '' || $a->sebagai($siapa);
                    $hasil[] = [200, match ($kelas) {
                        Alas::class => $a->$metode(...$isi),
                        Acak::class => (new Acak($a, $isi[0]))->$metode($isi[1]),
                        default => $a->pakai($kelas)->$metode(...array_map(static fn(mixed $x): mixed => is_array($x) ? Alas::isi($x) : $x, $isi)),
                    }];
                } catch (Galat $e) {
                    $hasil[] = [$e->status, $e->getMessage()];
                } catch (Throwable $e) {
                    $hasil[] = [500, (string) $e];
                }
            }
            echo json_encode($hasil, JSON_THROW_ON_ERROR), "\n";
        }
    }
}
