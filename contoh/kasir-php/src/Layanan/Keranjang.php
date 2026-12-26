<?php
declare(strict_types=1);

namespace Kasir\Layanan;

/** Hasil hitungan sebuah keranjang. */
final class Keranjang
{
    /** @var list<array<string, mixed>> */
    public array $baris = [];
    /** @var list<array{promo_id: ?int, voucher_id: ?int, ket: string, potongan: int}> */
    public array $promo = [];
    /** @var array<string, mixed>|null */
    public ?array $pelanggan = null;
    public int $subtotal = 0;
    public int $potongan = 0;
    public int $pajak = 0;
    public int $total = 0;

    /** @return array<string, mixed> */
    public function untukLayar(): array
    {
        return ['barang' => array_map(static fn(array $b): array => array_intersect_key($b, array_flip(['id', 'varian_id', 'nama', 'satuan', 'isi', 'jumlah', 'harga', 'potongan', 'pajak', 'total', 'promo'])), $this->baris),
            'promo' => $this->promo, 'pelanggan' => $this->pelanggan, 'subtotal' => $this->subtotal, 'potongan' => $this->potongan, 'pajak' => $this->pajak, 'total' => $this->total];
    }
}
