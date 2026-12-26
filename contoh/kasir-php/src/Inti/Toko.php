<?php
declare(strict_types=1);

namespace Kasir\Inti;

use DateTimeImmutable;

/** Yang dipakai bersama oleh semua layanan selama satu permintaan: database, setelan, pelaku, dan jam. */
final class Toko
{
    public ?Pelaku $pelaku = null;
    /** Diisi saat mengisi data contoh dan saat menguji, supaya transaksi bisa dibuat pada tanggal tertentu. */
    public ?DateTimeImmutable $waktuTetap = null;
    /** @var array<class-string, object> */
    private array $layanan = [];
    /** @var array<string, string>|null */
    private ?array $setelan = null;

    public const array SETELAN_BAWAAN = [
        'nama_toko' => 'Toko Azzura',
        'kaki_struk' => 'Terima kasih sudah berbelanja',
        'npwp' => '',
        'bulat_tunai' => '100',      // total tunai dibulatkan ke kelipatan ini
        'belanja_per_poin' => '10000', // satu poin untuk tiap kelipatan ini
        'nilai_poin' => '100',       // rupiah per poin saat ditukar
        'tempo_piutang' => '30',     // hari
        'hari_retur' => '14',
        'hari_kedaluwarsa' => '30',  // batch yang habis masanya dalam sekian hari ditandai
    ];

    public function __construct(public readonly Basis $db)
    {
    }

    /** @template T of object @param class-string<T> $kelas @return T */
    public function pakai(string $kelas): object
    {
        return $this->layanan[$kelas] ??= new $kelas($this);
    }

    public function pelaku(): Pelaku
    {
        return $this->pelaku ?? throw new Galat(401, 'Masuk dulu');
    }

    public function kini(): DateTimeImmutable
    {
        return $this->waktuTetap ?? new DateTimeImmutable();
    }

    public function waktu(): string
    {
        return $this->kini()->format('Y-m-d H:i:s');
    }

    public function tanggal(): string
    {
        return $this->kini()->format('Y-m-d');
    }

    public function setelan(string $kunci): string
    {
        $this->setelan ??= $this->db->peta('SELECT kunci, nilai FROM setelan') + self::SETELAN_BAWAAN;
        return $this->setelan[$kunci];
    }

    /** @return array<string, string> */
    public function semuaSetelan(): array
    {
        $this->setelan('nama_toko');
        return $this->setelan;
    }

    public function lupakanSetelan(): void
    {
        $this->setelan = null;
    }

    /** Catat siapa melakukan apa. @param array<string, mixed> $rinci */
    public function jejak(string $aksi, string $objek, ?int $id, array $rinci = []): void
    {
        $this->db->tambah('jejak', ['pengguna_id' => $this->pelaku?->id, 'aksi' => $aksi, 'objek' => $objek, 'objek_id' => $id,
            'rinci' => $rinci === [] ? null : json_encode($rinci, JSON_UNESCAPED_UNICODE | JSON_THROW_ON_ERROR), 'ip' => $this->pelaku->ip ?? '', 'waktu' => $this->waktu()]);
    }

    /** Nomor dokumen berikutnya, misalnya JL/K1/261224/0001. Harus dipanggil di dalam transaksi supaya nomor yang batal dipakai lagi. */
    public function nomor(string $jenis): string
    {
        $awalan = $jenis . '/' . $this->kini()->format('ymd');
        $this->db->jalankan('INSERT INTO penomoran (awalan, terakhir) VALUES (?, LAST_INSERT_ID(1)) ON DUPLICATE KEY UPDATE terakhir = LAST_INSERT_ID(terakhir + 1)', [$awalan]);
        return sprintf('%s/%04d', $awalan, $this->db->idTerakhir());
    }
}
