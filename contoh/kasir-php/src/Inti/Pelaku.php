<?php
declare(strict_types=1);

namespace Kasir\Inti;

/** Pengguna yang sedang bekerja, beserta cabang yang sedang dibuka dan izin dari perannya. */
final readonly class Pelaku
{
    /** @param array<string, true> $izin @param list<int> $cabangBoleh */
    public function __construct(
        public int $id,
        public string $nama,
        public string $peran,
        public int $cabang,
        public array $cabangBoleh,
        public array $izin,
        public string $ip = '',
    ) {
    }

    public function boleh(string $izin): bool
    {
        return isset($this->izin[$izin]);
    }

    public function wajib(string $izin): void
    {
        if (!$this->boleh($izin)) {
            throw new Galat(403, "Peran $this->peran tidak punya izin untuk ini");
        }
    }

    public function wajibCabang(int $cabang): void
    {
        if (!in_array($cabang, $this->cabangBoleh, true)) {
            throw new Galat(403, 'Kamu tidak punya akses ke cabang itu');
        }
    }
}
