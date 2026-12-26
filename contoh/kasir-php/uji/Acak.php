<?php
declare(strict_types=1);

use Kasir\Inti\Galat;
use Kasir\Inti\Isian;
use Kasir\Layanan\Gudang;
use Kasir\Layanan\Hitung;
use Kasir\Layanan\Jurnal;
use Kasir\Layanan\Katalog;
use Kasir\Layanan\Mitra;
use Kasir\Layanan\Pembelian;
use Kasir\Layanan\Penjualan;
use Kasir\Layanan\Shift;
use Random\Engine\Mt19937;
use Random\Randomizer;

/** Kejadian acak di toko, dari menjual sampai opname. Yang memang tidak boleh harus ditolak dengan rapi, dan catatannya harus tetap cocok. */
final class Acak
{
    private const array KASIR = [['kasir1', 'PST1', 'PST'], ['kasir2', 'PST2', 'PST'], ['kasir3', 'BRT1', 'BRT']];
    private const array GUDANG = ['T-PST' => 'PST', 'G-PST' => 'PST', 'T-BRT' => 'BRT'];
    private const array SERING = ['jual' => 40, 'retur' => 8, 'batal' => 4, 'kas' => 3, 'shift' => 3, 'beli' => 7, 'returBeli' => 4, 'hutang' => 4, 'kirim' => 6, 'terima' => 7, 'opname' => 4, 'sahkan' => 4, 'piutang' => 5, 'poin' => 2, 'harga' => 1];

    private readonly Randomizer $r;
    /** @var array<string, int> kejadian yang diterima */
    public array $diterima = [];

    public function __construct(private readonly Alas $a, int $benih)
    {
        $this->r = new Randomizer(new Mt19937($benih));
    }

    /** @return array<string, int> banyaknya kejadian yang diterima */
    public function jalan(int $n): array
    {
        $undian = array_merge(...array_map(static fn(string $k, int $x): array => array_fill(0, $x, $k), array_keys(self::SERING), self::SERING));
        for ($i = 0; $i < $n; $i++) {
            $k = $this->pilih($undian);
            try {
                $this->$k();
                $this->diterima[$k] = ($this->diterima[$k] ?? 0) + 1;
            } catch (Galat $e) {
                if ($e->status >= 500) {
                    throw $e;
                }
            }
        }
        return $this->diterima;
    }

    private function pilih(array $l): mixed
    {
        return $l === [] ? null : $l[$this->r->getInt(0, count($l) - 1)];
    }

    private function n(int $min, int $maks): int
    {
        return $this->r->getInt($min, max($min, $maks));
    }

    /** ID acak dari sebuah kueri, atau tolak kalau tidak ada. @param list<mixed> $isi @return array<string, mixed> */
    private function baris(string $sql, array $isi = []): array
    {
        return $this->pilih($this->a->db->semua($sql, $isi)) ?? throw new Galat(404, 'belum ada');
    }

    private function kasir(): array
    {
        $k = $this->pilih(self::KASIR);
        $this->a->sebagai($k[0]);
        return $k;
    }

    private function isi(array $x): Isian
    {
        return Alas::isi($x);
    }

    private function jual(): void
    {
        $a = $this->a;
        $this->kasir();
        $barang = [];
        foreach (array_slice($this->r->shuffleArray(['kopi', 'kopi.dus', 'gula', 'gula.gr', 'sabun', 'kaos.m', 'kaos.l', 'antar', 'paket']), 0, $this->n(1, 4)) as $b) {
            $barang[$b] = $b === 'gula.gr' ? $this->n(1, 400) : $this->n(1, 4);
        }
        $siapa = $this->pilih(['', 'umum', 'member', 'grosir', 'member']);
        $lain = ($siapa === '' ? [] : ['pelanggan_id' => $a->pelanggan[$siapa]]) + ($this->n(0, 6) === 0 ? ['voucher' => 'ACAK'] : []);
        $total = $a->pakai(Hitung::class)->keranjang($this->isi($a->keranjang($barang, $lain)))->total;
        $tunai = static fn(int $x): array => $x > 0 ? ['tunai' => $x] : [];
        $poin = min($total, 100 * $this->n(1, 12));
        $a->jual($barang, match ($siapa === '' ? $this->n(0, 2) : $this->n(0, 5)) {
            0, 1 => ['tunai' => intdiv($total + 99, 100) * 100 + 1000 * $this->n(0, 5)],
            2 => ['qris' => $total],
            3 => ['piutang' => $total],
            4 => ['piutang' => $h = intdiv($total, 2)] + $tunai($total - $h),
            5 => ['poin' => $poin - $poin % 100] + $tunai($total - $poin + $poin % 100),
        }, $lain);
    }

    private function retur(): void
    {
        $k = $this->kasir();
        $p = $this->a->pakai(Penjualan::class);
        $s = $p->lihat($this->baris('SELECT id FROM penjualan WHERE cabang_id = ? ORDER BY id DESC LIMIT 40', [$this->a->id[$k[2]]])['id']);
        $barang = [];
        foreach ($s['barang'] as $b) {
            if ($this->n(0, 1) === 1) {
                $barang[] = ['rinci_id' => $b['id'], 'jumlah' => $this->n(1, $b['jumlah'] - $b['diretur']), 'layak' => $this->n(0, 3) > 0];
            }
        }
        $p->retur($s['id'], $this->isi(['alasan' => 'acak', 'barang' => $barang]));
    }

    private function batal(): void
    {
        $k = $this->kasir();
        $this->a->pakai(Penjualan::class)->retur($this->baris('SELECT p.id FROM penjualan p JOIN shift s ON s.id = p.shift_id WHERE s.mesin_id = ? AND s.pengguna_buka IS NOT NULL ORDER BY p.id DESC LIMIT 3', [$this->a->id[$k[1]]])['id'], $this->isi(['alasan' => 'acak']), true);
    }

    private function kas(): void
    {
        $this->kasir();
        $this->a->pakai(Shift::class)->catatKas($this->isi(['jenis' => $this->pilih(['masuk', 'keluar']), 'jumlah' => 500 * $this->n(1, 60), 'ket' => 'acak']));
    }

    private function shift(): void
    {
        $k = $this->kasir();
        $s = $this->a->pakai(Shift::class);
        $s->tutup($this->isi(['uang_hitung' => max(0, $s->kas($s->terbuka()['id']) + 100 * $this->n(-3, 3))]));
        $s->buka($this->isi(['mesin_id' => $this->a->id[$k[1]], 'modal' => 200_000]));
    }

    private function beli(): void
    {
        $a = $this->a;
        $g = $this->pilih(array_keys(self::GUDANG));
        $a->sebagai('gudang', self::GUDANG[$g]);
        $p = $a->pakai(Pembelian::class);
        $barang = array_map(fn(string $b): array => ['id' => $a->jual[$b], 'jumlah' => $this->n(1, 12), 'harga' => $this->n(0, 40_000), 'pajak_bp' => $this->pilih([0, 1100])], array_slice($this->r->shuffleArray(['kopi', 'kopi.dus', 'gula', 'sabun', 'kaos.m', 'kaos.l']), 0, $this->n(1, 3)));
        $id = $p->buat($this->isi(['pemasok_id' => $a->pemasok, 'gudang_id' => $a->id[$g], 'pesan' => true, 'barang' => $barang]));
        foreach ([1, 2] as $_) {
            $sisa = $a->db->semua('SELECT id, jumlah - diterima sisa FROM pembelian_rinci WHERE pembelian_id = ? AND jumlah > diterima ORDER BY id', [$id]);
            $p->terima($id, $this->isi(['barang' => array_map(fn(array $x): array => ['rinci_id' => $x['id'], 'jumlah' => $this->n(1, $x['sisa']), 'kedaluwarsa' => $this->pilih([null, '2027-02-01', '2027-06-01'])], $sisa)]));
        }
    }

    private function returBeli(): void
    {
        $g = $this->pilih(array_keys(self::GUDANG));
        $this->a->sebagai('gudang', self::GUDANG[$g]);
        $x = $this->baris('SELECT r.id, r.penerimaan_id FROM penerimaan_rinci r JOIN penerimaan t ON t.id = r.penerimaan_id WHERE t.gudang_id = ? ORDER BY r.id', [$this->a->id[$g]]);
        $this->a->pakai(Pembelian::class)->retur($x['penerimaan_id'], $this->isi(['alasan' => 'acak', 'barang' => [['rinci_id' => $x['id'], 'jumlah' => $this->n(1, 5)]]]));
    }

    private function hutang(): void
    {
        $x = $this->baris('SELECT h.id, h.sisa, c.kode FROM hutang h JOIN penerimaan t ON t.id = h.penerimaan_id JOIN gudang g ON g.id = t.gudang_id JOIN cabang c ON c.id = g.cabang_id WHERE h.sisa > 0 ORDER BY h.id');
        $this->a->sebagai('manajer', $x['kode']);
        $this->a->pakai(Pembelian::class)->bayarHutang($x['id'], $this->isi(['jumlah' => $this->n(1, $x['sisa']), 'akun' => $this->pilih([Jurnal::KAS_BESAR, Jurnal::BANK])]));
    }

    private function kirim(): void
    {
        [$dari, $ke] = $this->r->shuffleArray(array_keys(self::GUDANG));
        $this->a->sebagai('gudang', self::GUDANG[$dari]);
        $this->a->pakai(Gudang::class)->kirim($this->isi(['dari_id' => $this->a->id[$dari], 'ke_id' => $this->a->id[$ke], 'barang' => array_map(fn(string $v): array => ['varian_id' => $this->a->varian[$v], 'jumlah' => $this->n(1, 20)], array_slice($this->r->shuffleArray(['kopi', 'gula', 'sabun', 'kaos.m', 'kaos.l']), 0, $this->n(1, 3)))]));
    }

    private function terima(): void
    {
        $x = $this->baris("SELECT t.id, c.kode FROM transfer t JOIN gudang g ON g.id = t.ke_id JOIN cabang c ON c.id = g.cabang_id WHERE t.status = 'dikirim' ORDER BY t.id");
        $this->a->sebagai('gudang', $x['kode']);
        $kurang = array_filter($this->a->db->semua('SELECT varian_id, jumlah FROM transfer_rinci WHERE transfer_id = ? ORDER BY id', [$x['id']]), fn(): bool => $this->n(0, 2) === 0);
        $this->a->pakai(Gudang::class)->terima($x['id'], $this->isi(['barang' => array_values(array_map(fn(array $b): array => ['varian_id' => $b['varian_id'], 'diterima' => $this->n(0, $b['jumlah'])], $kurang))]));
    }

    private function opname(): void
    {
        $g = $this->pilih(array_keys(self::GUDANG));
        $this->a->sebagai('gudang', self::GUDANG[$g]);
        $this->a->pakai(Gudang::class)->opname($this->isi(['gudang_id' => $this->a->id[$g], 'barang' => array_map(fn(string $v): array => ['varian_id' => $this->a->varian[$v], 'fisik' => max(0, $this->a->stok($v, $g) + $this->n(-4, 4))], array_slice($this->r->shuffleArray(['kopi', 'gula', 'sabun', 'kaos.m', 'kaos.l']), 0, $this->n(1, 5)))]));
    }

    private function sahkan(): void
    {
        $x = $this->baris("SELECT o.id, c.kode FROM opname o JOIN gudang g ON g.id = o.gudang_id JOIN cabang c ON c.id = g.cabang_id WHERE o.status = 'hitung' ORDER BY o.id");
        $this->a->sebagai('manajer', $x['kode']);
        $this->a->pakai(Gudang::class)->sahkan($x['id'], $this->n(0, 4) > 0);
    }

    private function piutang(): void
    {
        $this->kasir();
        $x = $this->baris('SELECT pelanggan_id id, CAST(SUM(sisa) AS SIGNED) sisa FROM piutang WHERE sisa > 0 GROUP BY pelanggan_id ORDER BY pelanggan_id');
        $this->a->pakai(Mitra::class)->bayarPiutang($x['id'], $this->isi(['jumlah' => $this->n(1, $x['sisa']), 'metode' => $this->pilih(['tunai', 'transfer'])]));
    }

    private function poin(): void
    {
        $this->a->sebagai('manajer');
        $this->a->pakai(Mitra::class)->ubahPoin($this->a->pelanggan['member'], $this->isi(['jumlah' => $this->pilih([-3, 5, 10]), 'alasan' => 'acak']));
    }

    private function harga(): void
    {
        $this->a->sebagai('manajer');
        $this->a->pakai(Katalog::class)->hargaMassal($this->isi(['kategori_id' => $this->a->id['kat.lain'], 'daftar_harga_id' => $this->a->daftarHarga['UMUM'], 'persen_bp' => $this->pilih([-500, 500]), 'bulat' => 100]));
    }
}
