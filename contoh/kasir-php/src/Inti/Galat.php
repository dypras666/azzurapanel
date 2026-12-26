<?php
declare(strict_types=1);

namespace Kasir\Inti;

/** Kesalahan yang pesannya boleh dibaca pengguna. Selain ini, browser hanya menerima "kesalahan di dalam aplikasi". */
final class Galat extends \RuntimeException
{
    public function __construct(public readonly int $status, string $pesan, public readonly string $bidang = '')
    {
        parent::__construct($pesan);
    }
}
