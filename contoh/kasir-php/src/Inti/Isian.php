<?php
declare(strict_types=1);

namespace Kasir\Inti;

use DateTimeImmutable;

/** Isian dari browser. Tiap nilai diperiksa jenis dan batasnya sebelum dipakai, dan pesan galatnya menyebut nama bidangnya. */
final readonly class Isian
{
    /** @param array<string, mixed> $isi */
    public function __construct(private array $isi, private string $letak = '')
    {
    }

    public function ada(string $k): bool
    {
        return isset($this->isi[$k]) && $this->isi[$k] !== '';
    }

    public function teks(string $k, int $maks = 80, ?string $bawaan = null): string
    {
        $v = $this->isi[$k] ?? null;
        $s = is_string($v) || is_int($v) ? trim((string) $v) : '';
        if ($s === '' && $bawaan !== null) {
            return $bawaan;
        }
        if ($s === '' || !mb_check_encoding($s, 'UTF-8') || mb_strlen($s) > $maks || preg_match('/[\x00-\x08\x0B\x0C\x0E-\x1F]/', $s)) {
            $this->tolak($k, "wajib diisi, paling banyak $maks huruf");
        }
        return $s;
    }

    public function bulat(string $k, int $min = 0, int $maks = 100_000_000_000, ?int $bawaan = null): int
    {
        $v = $this->isi[$k] ?? null;
        if (($v === null || $v === '') && $bawaan !== null) {
            return $bawaan;
        }
        if (is_string($v) && preg_match('/^-?\d{1,15}$/', $v)) {
            $v = (int) $v;
        }
        if (!is_int($v) || $v < $min || $v > $maks) {
            $this->tolak($k, "harus angka bulat antara $min dan $maks");
        }
        return $v;
    }

    public function bulatAtauKosong(string $k, int $min = 1, int $maks = 100_000_000_000): ?int
    {
        return $this->ada($k) ? $this->bulat($k, $min, $maks) : null;
    }

    public function ya(string $k, bool $bawaan = false): bool
    {
        $v = $this->isi[$k] ?? $bawaan;
        return $v === true || $v === 1 || $v === '1';
    }

    /** @param list<string> $boleh */
    public function pilihan(string $k, array $boleh, ?string $bawaan = null): string
    {
        $v = $this->isi[$k] ?? $bawaan;
        if (!is_string($v) || !in_array($v, $boleh, true)) {
            $this->tolak($k, 'harus salah satu dari ' . implode(', ', $boleh));
        }
        return $v;
    }

    public function tanggal(string $k, ?string $bawaan = null): string
    {
        $v = $this->isi[$k] ?? '';
        if ($v === '' && $bawaan !== null) {
            return $bawaan;
        }
        $t = is_string($v) ? DateTimeImmutable::createFromFormat('!Y-m-d', $v) : false;
        if ($t === false || $t->format('Y-m-d') !== $v) {
            $this->tolak($k, 'harus tanggal seperti 2026-12-24');
        }
        return $v;
    }

    public function tanggalAtauKosong(string $k): ?string
    {
        return $this->ada($k) ? $this->tanggal($k) : null;
    }

    /** @return list<Isian> */
    public function daftar(string $k, int $min = 1, int $maks = 300): array
    {
        $v = $this->isi[$k] ?? [];
        if (!is_array($v) || !array_is_list($v) || count($v) < $min || count($v) > $maks) {
            $this->tolak($k, "harus berisi $min sampai $maks baris");
        }
        $out = [];
        foreach ($v as $i => $x) {
            if (!is_array($x)) {
                $this->tolak($k, 'berisi baris yang tidak terbaca');
            }
            $out[] = new self($x, $this->letak . $k . '[' . ($i + 1) . '].');
        }
        return $out;
    }

    /** Seperti daftar(), dengan ID di $kunci yang tidak boleh ditulis dua kali. @return array<int, Isian> ID ke barisnya */
    public function daftarMenurut(string $k, string $kunci, int $min = 1, int $maks = 300): array
    {
        $out = [];
        foreach ($this->daftar($k, $min, $maks) as $x) {
            $id = $x->bulat($kunci, 1);
            isset($out[$id]) && $this->tolak($k, 'memuat barang yang sama dua kali');
            $out[$id] = $x;
        }
        return $out;
    }

    /** @return list<int> */
    public function daftarId(string $k, int $maks = 500): array
    {
        $v = $this->isi[$k] ?? [];
        if (!is_array($v) || count($v) > $maks) {
            $this->tolak($k, 'harus daftar ID');
        }
        $out = [];
        foreach ($v as $x) {
            if (!is_int($x) || $x < 1) {
                $this->tolak($k, 'harus daftar ID');
            }
            $out[$x] = $x;
        }
        return array_values($out);
    }

    /** @return array<string, mixed> */
    public function mentah(): array
    {
        return $this->isi;
    }

    private function tolak(string $k, string $pesan): never
    {
        throw new Galat(400, str_replace('_', ' ', $k) . ' ' . $pesan, $this->letak . $k);
    }
}
