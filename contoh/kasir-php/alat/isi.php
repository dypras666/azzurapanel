<?php
declare(strict_types=1);

// Mengisi data contoh dengan menjalankan tokonya hari demi hari: belanja ke pemasok, kirim ke cabang, buka shift, jual, retur,
// opname, lalu tutup shift. Semuanya lewat layanan yang sama dengan yang dipakai kasir, jadi stok, jurnal, dan laporannya cocok.
//   KASIR_SANDI=... php alat/isi.php [hari=90] [transaksi per cabang per hari=60] [benih=7]
// Benih yang sama selalu memberi data yang sama. Kalau aplikasinya belum dipasang, sekalian dipasang.

use Kasir\Inti\Basis;
use Kasir\Inti\Galat;
use Kasir\Inti\Isian;
use Kasir\Inti\Pelaku;
use Kasir\Inti\Toko;
use Kasir\Layanan\Akses;
use Kasir\Layanan\Awal;
use Kasir\Layanan\Gudang;
use Kasir\Layanan\Hitung;
use Kasir\Layanan\Jurnal;
use Kasir\Layanan\Katalog;
use Kasir\Layanan\Mitra;
use Kasir\Layanan\Pembelian;
use Kasir\Layanan\Penjualan;
use Kasir\Layanan\Periksa;
use Kasir\Layanan\Promosi;
use Kasir\Layanan\Shift;
use Kasir\Layanan\Sistem;
use Random\Engine\Mt19937;
use Random\Randomizer;

require dirname(__DIR__) . '/src/muat.php';

final class Isi
{
    private Toko $t;
    private Randomizer $acak;
    /** @var array<string, mixed> */
    private array $bahan;
    private DateTimeImmutable $hari;
    /** @var list<int> */
    private array $cabang = [];
    /** @var array<int, array{toko: int, mesin: list<int>, kasir: list<array{int, string}>}> */
    private array $toko = [];
    private int $pusat = 0;
    private int $pemilik = 0;
    /** @var array<int, array{bobot: float, modal: int, umur: int, pemasok: int, jual: list<array{int, int}>, dus: int}> varian ke sifatnya */
    private array $barang = [];
    /** @var list<float> */
    private array $tumpuk = [];
    /** @var list<int> */
    private array $urut = [];
    /** @var list<array{id: int, tingkat: string}> */
    private array $pelanggan = [];
    /** @var list<int> satuan jual paket dan jasa */
    private array $lain = [];
    private int $barcode = 0;
    /** @var array<string, int> */
    private array $hitung = ['penjualan' => 0, 'retur' => 0, 'batal' => 0, 'pesanan' => 0, 'transfer' => 0, 'opname' => 0, 'stok_kurang' => 0];

    public function __construct(private readonly int $lama, private readonly int $perHari, int $benih, private readonly string $sandi)
    {
        $this->t = new Toko(Basis::dariLingkungan());
        $this->acak = new Randomizer(new Mt19937($benih));
        $this->bahan = require __DIR__ . '/barang.php';
        $this->hari = (new DateTimeImmutable('today'))->modify("-$lama days");
    }

    public function jalan(): void
    {
        $db = $this->t->db;
        $this->jam('06:00');
        if (!$this->t->pakai(Awal::class)->sudah()) {
            $this->t->pakai(Awal::class)->pasang(new Isian(['toko' => 'Toko Azzura', 'nama' => 'Pemilik', 'nama_masuk' => 'pemilik', 'sandi' => $this->sandi]));
        }
        if ($db->nilai('SELECT COUNT(*) FROM penjualan') > 0 || $db->nilai('SELECT COUNT(*) FROM cabang') > 1) {
            throw new Galat(409, 'Database ini sudah berisi data. Pakai database yang kosong');
        }
        $this->pemilik = $db->nilai('SELECT id FROM pengguna ORDER BY id LIMIT 1');
        $this->langkah('cabang dan pengguna', $this->buatCabang(...));
        $this->langkah('produk', $this->buatProduk(...));
        $this->langkah('pemasok, pelanggan, promo', function (): void {
            $this->buatPelanggan();
            $this->buatPromo();
        });
        $this->langkah('belanja awal', $this->belanjaAwal(...));
        $db->semua('ANALYZE TABLE ' . implode(', ', $db->kolom("SELECT table_name FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE'")));
        $this->langkah("$this->lama hari berjualan", function (): void {
            for ($i = 0; $i < $this->lama; $i++) {
                $this->satuHari($i);
                $this->hari = $this->hari->modify('+1 day');
            }
        });
        $h = $this->t->pakai(Periksa::class)->semua();
        echo json_encode($this->hitung), "\n", $h['beres'] ? "Semua angka cocok.\n" : 'ADA YANG TIDAK COCOK: ' . json_encode(array_filter($h['hasil'], static fn(array $x): bool => $x['salah'] > 0)) . "\n";
        exit($h['beres'] ? 0 : 1);
    }

    private function langkah(string $nama, callable $kerja): void
    {
        $m = microtime(true);
        $k = $this->t->db->jumlahKueri;
        $kerja();
        printf("%-28s %6.1f dtk  %7d kueri\n", $nama, microtime(true) - $m, $this->t->db->jumlahKueri - $k);
    }

    private function jam(string $jam): void
    {
        $this->t->waktuTetap = new DateTimeImmutable($this->hari->format('Y-m-d') . " $jam");
    }

    /** @param array<string, mixed> $isi */
    private static function isi(array $isi): Isian
    {
        return new Isian($isi);
    }

    private function sebagai(int $id, string $nama, int $cabang): void
    {
        $this->t->pelaku = Awal::pelakuPenuh($id, $nama, $cabang, $this->cabang);
    }

    private function antara(int $a, int $b): int
    {
        return $this->acak->getInt($a, $b);
    }

    private function mujur(int $persen): bool
    {
        return $this->acak->getInt(1, 100) <= $persen;
    }

    /** @template T @param list<T> $l @return T */
    private function pilih(array $l): mixed
    {
        return $l[$this->acak->getInt(0, count($l) - 1)];
    }

    private function buatCabang(): void
    {
        $db = $this->t->db;
        $this->cabang = [$db->nilai('SELECT id FROM cabang ORDER BY id LIMIT 1')];
        $this->sebagai($this->pemilik, 'Pemilik', $this->cabang[0]);
        $s = $this->t->pakai(Sistem::class);
        $db->ubah('cabang', $this->cabang[0], ['alamat' => 'Jalan Melati 1', 'telepon' => '021-555-0101']);
        foreach ([['BRT', 'Cabang Barat', 'Jalan Kenanga 12', '021-555-0102'], ['TMR', 'Cabang Timur', 'Jalan Cempaka 8', '021-555-0103']] as [$kode, $nama, $alamat, $telepon]) {
            $id = $s->simpanCabang(null, self::isi(['kode' => $kode, 'nama' => $nama, 'alamat' => $alamat, 'telepon' => $telepon]));
            $g = $db->nilai('SELECT id FROM gudang WHERE cabang_id = ?', [$id]);
            $s->simpanMesin(null, self::isi(['gudang_id' => $g, 'kode' => "{$kode}2", 'nama' => 'Kasir 2']));
            $this->cabang[] = $id;
        }
        $this->sebagai($this->pemilik, 'Pemilik', $this->cabang[0]);
        $peran = $db->peta('SELECT kode, id FROM peran');
        $sandi = self::isi(['sandi' => $this->sandi]);
        $sidik = Akses::sandiBaru($sandi, 'sandi'); // satu sidik untuk semua pengguna contoh, supaya tidak menghitung bcrypt berkali-kali
        $tambah = function (string $nama, string $masuk, string $p, array $cabang) use ($db, $peran, $sidik): int {
            $id = $db->tambah('pengguna', ['peran_id' => $peran[$p], 'nama' => $nama, 'nama_masuk' => $masuk, 'sandi' => $sidik, 'dibuat' => $this->t->waktu()]);
            $db->tambahBanyak('pengguna_cabang', ['pengguna_id', 'cabang_id'], array_map(static fn(int $c): array => [$id, $c], $cabang));
            return $id;
        };
        $tambah('Manajer', 'manajer', 'manajer', $this->cabang);
        $tambah('Petugas Gudang', 'gudang', 'gudang', $this->cabang);
        $tambah('Akuntan', 'akuntan', 'akuntan', $this->cabang);
        foreach ($this->cabang as $i => $c) {
            $kasir = [];
            for ($k = 1; $k <= 2; $k++) {
                $n = $i * 2 + $k;
                $kasir[] = [$tambah("Kasir $n", "kasir$n", 'kasir', [$c]), "Kasir $n"];
            }
            $this->toko[$c] = ['toko' => $db->nilai("SELECT id FROM gudang WHERE cabang_id = ? AND jenis = 'toko'", [$c]), 'mesin' => $db->kolom('SELECT m.id FROM mesin m JOIN gudang g ON g.id = m.gudang_id WHERE g.cabang_id = ? ORDER BY m.id', [$c]), 'kasir' => $kasir];
        }
        $this->pusat = $db->nilai("SELECT id FROM gudang WHERE jenis = 'gudang' ORDER BY id LIMIT 1");
    }

    private function kodeBatang(): string
    {
        $k = '29' . str_pad((string) ++$this->barcode, 10, '0', STR_PAD_LEFT); // awalan 20-29 dicadangkan untuk pemakaian sendiri
        $n = 0;
        foreach (str_split($k) as $i => $d) {
            $n += (int) $d * ($i % 2 === 0 ? 1 : 3);
        }
        return $k . (10 - $n % 10) % 10;
    }

    private function buatProduk(): void
    {
        $db = $this->t->db;
        $kat = $this->t->pakai(Katalog::class);
        $sat = $db->peta('SELECT kode, id FROM satuan');
        $pajak = $db->peta('SELECT kode, id FROM pajak');
        $daftar = $db->peta('SELECT kode, id FROM daftar_harga');
        $merek = [];
        foreach ($this->bahan['merek'] as $m) {
            $merek[] = $db->tambah('merek', ['nama' => $m]);
        }
        $mitra = $this->t->pakai(Mitra::class);
        $pemasok = [];
        foreach ($this->bahan['pemasok'] as $i => $nama) {
            $pemasok[] = $mitra->simpanPemasok(null, self::isi(['kode' => sprintf('PM%02d', $i + 1), 'nama' => $nama, 'telepon' => sprintf('021-555-%04d', 200 + $i), 'alamat' => "Kawasan Niaga Blok $i", 'tempo_hari' => $this->pilih([0, 14, 21, 30])]));
        }
        $harga = static function (int $h, int $isi, int $diskonBp) use ($daftar): array {
            $bulat = static fn(int $bp): int => max(100, intdiv($h * $isi * (10000 - $bp) + 500_000, 1_000_000) * 100);
            $out = [['daftar_harga_id' => $daftar['UMUM'], 'jumlah_min' => 1, 'harga' => $bulat($diskonBp)], ['daftar_harga_id' => $daftar['MEMBER'], 'jumlah_min' => 1, 'harga' => $bulat($diskonBp + 300)], ['daftar_harga_id' => $daftar['GROSIR'], 'jumlah_min' => 1, 'harga' => $bulat($diskonBp + 700)]];
            return $isi === 1 ? [...$out, ['daftar_harga_id' => $daftar['UMUM'], 'jumlah_min' => 6, 'harga' => $bulat(200)], ['daftar_harga_id' => $daftar['GROSIR'], 'jumlah_min' => 12, 'harga' => $bulat(950)]] : $out;
        };
        $no = 0;
        $catat = function (int $produk, int $h, int $umur, int $pm, float $bobot, int $dus): void {
            foreach ($this->t->db->semua('SELECT vs.id, vs.varian_id, vs.isi FROM varian_satuan vs JOIN varian v ON v.id = vs.varian_id WHERE v.produk_id = ? ORDER BY vs.varian_id, vs.isi', [$produk]) as $s) {
                $this->barang[$s['varian_id']] ??= ['bobot' => $bobot * $this->antara(20, 180) / 100, 'modal' => intdiv($h * $this->antara(70, 86), 100), 'umur' => $umur, 'pemasok' => $pm, 'jual' => [], 'dus' => max(1, $dus)];
                $this->barang[$s['varian_id']]['jual'][] = [$s['id'], $s['isi']];
            }
        };
        $urutan = 0;
        $pm = 0;
        foreach ($this->bahan['kategori'] as $induk => $anak) {
            $indukId = $kat->simpanKategori(null, self::isi(['nama' => $induk, 'urutan' => ++$urutan * 10]));
            foreach ($anak as $nama => $l) {
                $kid = $kat->simpanKategori(null, self::isi(['nama' => $nama, 'induk_id' => $indukId, 'urutan' => ++$urutan * 10]));
                foreach ($l as [$sebutan, $banyak, $min, $maks, $umur, $pak, $dus, $varian]) {
                    foreach ($this->acak->pickArrayKeys($merek, $banyak) as $m) {
                        $dasar = $this->antara(intdiv($min, 100), intdiv($maks, 100)) * 100;
                        $v = [];
                        $kode = sprintf('P%04d', ++$no);
                        foreach ($varian as $i => $vn) {
                            $h = intdiv($dasar * (preg_match('/(\d+) ?(L|kg)$/', $vn) ? 100 + $i * 35 : 100 + $i * 6), 100);
                            $satuan = [['satuan_id' => $sat['PCS'], 'isi' => 1, 'utama' => true, 'barcode' => [['kode' => $this->kodeBatang()]], 'harga' => $harga($h, 1, 0)]];
                            $pak > 0 && $satuan[] = ['satuan_id' => $sat[$pak === 12 ? 'LSN' : 'PAK'], 'isi' => $pak, 'barcode' => [['kode' => $this->kodeBatang()]], 'harga' => $harga($h, $pak, 300)];
                            $dus > 0 && $satuan[] = ['satuan_id' => $sat['DUS'], 'isi' => $dus, 'barcode' => [['kode' => $this->kodeBatang()]], 'harga' => $harga($h, $dus, 600)];
                            $v[] = ['sku' => "$kode-" . ($i + 1), 'nama' => $vn, 'satuan' => $satuan];
                        }
                        $id = $kat->simpan(null, self::isi(['kode' => $kode, 'nama' => "$sebutan " . $this->bahan['merek'][$m], 'kategori_id' => $kid, 'merek_id' => $merek[$m], 'pajak_id' => $pajak[$induk === 'Bahan pokok' ? 'BEBAS' : 'PPN11'], 'satuan_id' => $sat['PCS'], 'stok_minimum' => max(3, intdiv(30000, $dasar)), 'varian' => $v]));
                        $catat($id, $dasar, $umur, $pemasok[$pm % count($pemasok)], 60000 / ($dasar + 4000), $dus);
                    }
                }
                $pm++;
            }
        }
        $nilai = [];
        foreach (['Warna' => 'warna', 'Ukuran' => 'ukuran'] as $nama => $k) {
            $a = $db->tambah('atribut', ['nama' => $nama]);
            foreach ($this->bahan[$k] as $x) {
                $nilai[$x] = $db->tambah('atribut_nilai', ['atribut_id' => $a, 'nilai' => $x]);
            }
        }
        $kid = $kat->simpanKategori(null, self::isi(['nama' => 'Pakaian', 'urutan' => ++$urutan * 10]));
        foreach ($this->bahan['pakaian'] as [$sebutan, $banyak, $min, $maks]) {
            foreach ($this->acak->pickArrayKeys($merek, $banyak) as $m) {
                $dasar = $this->antara(intdiv($min, 500), intdiv($maks, 500)) * 500;
                $v = [];
                $kode = sprintf('P%04d', ++$no);
                foreach ($this->bahan['warna'] as $w) {
                    foreach ($this->bahan['ukuran'] as $u) {
                        $v[] = ['sku' => "$kode-" . (count($v) + 1), 'nama' => "$w $u", 'atribut' => [$nilai[$w], $nilai[$u]], 'satuan' => [['satuan_id' => $sat['PCS'], 'isi' => 1, 'utama' => true, 'barcode' => [['kode' => $this->kodeBatang()]], 'harga' => $harga($dasar + ($u === 'XXL' ? 5000 : 0), 1, 0)]]];
                    }
                }
                $id = $kat->simpan(null, self::isi(['kode' => $kode, 'nama' => "$sebutan " . $this->bahan['merek'][$m], 'kategori_id' => $kid, 'merek_id' => $merek[$m], 'pajak_id' => $pajak['PPN11'], 'satuan_id' => $sat['PCS'], 'stok_minimum' => 1, 'varian' => $v]));
                $catat($id, $dasar, 0, $pemasok[5], 0.12, 1);
            }
        }
        $kid = $kat->simpanKategori(null, self::isi(['nama' => 'Curah', 'urutan' => ++$urutan * 10]));
        foreach ($this->bahan['curah'] as [$nama, $h]) { // satuan dasarnya gram, dijual per kilogram atau per 100 gram
            $kode = sprintf('P%04d', ++$no);
            $satuan = [['satuan_id' => $sat['GR'], 'isi' => 1, 'harga' => [['daftar_harga_id' => $daftar['UMUM'], 'jumlah_min' => 1, 'harga' => intdiv($h + 999, 1000)]]], ['satuan_id' => $sat['KG'], 'isi' => 1000, 'utama' => true, 'barcode' => [['kode' => $this->kodeBatang()]], 'harga' => [['daftar_harga_id' => $daftar['UMUM'], 'jumlah_min' => 1, 'harga' => $h], ['daftar_harga_id' => $daftar['GROSIR'], 'jumlah_min' => 1, 'harga' => intdiv($h * 93, 10000) * 100]]]];
            $id = $kat->simpan(null, self::isi(['kode' => $kode, 'nama' => $nama, 'kategori_id' => $kid, 'pajak_id' => $pajak['BEBAS'], 'satuan_id' => $sat['GR'], 'stok_minimum' => 5000, 'varian' => [['sku' => "$kode-1", 'satuan' => $satuan]]]));
            $vid = $db->nilai('SELECT id FROM varian WHERE produk_id = ?', [$id]);
            $this->barang[$vid] = ['bobot' => 4.0, 'modal' => intdiv($h * 78, 100), 'umur' => 180, 'pemasok' => $pemasok[8], 'jual' => array_values(array_filter(array_map(static fn(array $s): ?array => $s['isi'] === 1000 ? [$s['id'], 1000] : null, $db->semua('SELECT id, isi FROM varian_satuan WHERE varian_id = ?', [$vid])))), 'dus' => 1];
        }
        $jasa = $kat->simpanKategori(null, self::isi(['nama' => 'Jasa', 'urutan' => ++$urutan * 10]));
        foreach ($this->bahan['jasa'] as [$nama, $h]) {
            $kode = sprintf('J%04d', ++$no);
            $kat->simpan(null, self::isi(['kode' => $kode, 'nama' => $nama, 'jenis' => 'jasa', 'kategori_id' => $jasa, 'pajak_id' => $pajak['BEBAS'], 'satuan_id' => $sat['JASA'], 'varian' => [['sku' => $kode, 'satuan' => [['satuan_id' => $sat['JASA'], 'isi' => 1, 'utama' => true, 'harga' => $harga($h, 1, 0)]]]]]));
        }
        $kid = $kat->simpanKategori(null, self::isi(['nama' => 'Paket hemat', 'urutan' => ++$urutan * 10]));
        $calon = array_keys(array_filter($this->barang, static fn(array $b): bool => $b['bobot'] > 4 && $b['dus'] > 1));
        $jual = $db->peta('SELECT vs.varian_id, h.harga FROM varian_satuan vs JOIN harga h ON h.varian_satuan_id = vs.id AND h.daftar_harga_id = ? AND h.jumlah_min = 1 WHERE vs.utama = 1', [$daftar['UMUM']]);
        for ($i = 1; $i <= 24; $i++) {
            $isi = [];
            foreach ($this->acak->pickArrayKeys($calon, $this->antara(2, 5)) as $k) {
                $isi[] = ['varian_id' => $calon[$k], 'jumlah' => $this->antara(1, 3)];
            }
            $h = intdiv(array_sum(array_map(static fn(array $x): int => $jual[$x['varian_id']] * $x['jumlah'], $isi)) * 92, 10000) * 100;
            $kode = sprintf('H%04d', ++$no);
            $id = $kat->simpan(null, self::isi(['kode' => $kode, 'nama' => "Paket hemat $i", 'jenis' => 'paket', 'kategori_id' => $kid, 'pajak_id' => $pajak['PPN11'], 'satuan_id' => $sat['PCS'], 'varian' => [['sku' => $kode, 'paket' => $isi, 'satuan' => [['satuan_id' => $sat['PCS'], 'isi' => 1, 'utama' => true, 'barcode' => [['kode' => $this->kodeBatang()]], 'harga' => $harga($h, 1, 0)]]]]]));
        }
        $this->lain = $db->kolom("SELECT vs.id FROM varian_satuan vs JOIN varian v ON v.id = vs.varian_id JOIN produk p ON p.id = v.produk_id WHERE p.jenis <> 'barang' ORDER BY vs.id");
        $n = 0.0;
        foreach ($this->barang as $v => $b) {
            $this->tumpuk[] = $n += $b['bobot'];
            $this->urut[] = $v;
        }
    }

    private function buatPelanggan(): void
    {
        $m = $this->t->pakai(Mitra::class);
        $tingkat = $this->t->db->peta('SELECT nama, id FROM tingkat_member');
        for ($i = 1; $i <= 400; $i++) {
            $t = match (true) { $i % 10 === 0 => 'Grosir', $i % 3 === 0 => 'Umum', default => 'Member' };
            $nama = $this->pilih($this->bahan['nama_depan']) . ' ' . $this->pilih($this->bahan['nama_belakang']);
            $id = $m->simpanPelanggan(null, self::isi(['kode' => sprintf('PL%04d', $i), 'nama' => $t === 'Grosir' ? "Warung $nama" : $nama, 'tingkat_id' => $tingkat[$t], 'telepon' => sprintf('0800-555-%04d', $i), 'batas_piutang' => $t === 'Grosir' ? 15_000_000 : ($t === 'Member' ? 1_000_000 : 0)]));
            $this->pelanggan[] = ['id' => $id, 'tingkat' => $t];
        }
    }

    private function buatPromo(): void
    {
        $db = $this->t->db;
        $p = $this->t->pakai(Promosi::class);
        $kat = $db->peta('SELECT nama, id FROM kategori');
        $tingkat = $db->peta('SELECT nama, id FROM tingkat_member');
        $a = $this->hari->format('Y-m-d');
        $z = $this->hari->modify('+' . ($this->lama + 60) . ' days')->format('Y-m-d');
        $masa = ['mulai' => $a, 'selesai' => $z];
        $laris = $db->kolom("SELECT v.id FROM varian v JOIN produk p ON p.id = v.produk_id WHERE p.jenis = 'barang' AND p.nama LIKE 'Teh botol%' ORDER BY v.id LIMIT 12");
        $minyak = $db->semua("SELECT v.id, h.harga FROM varian v JOIN produk p ON p.id = v.produk_id JOIN varian_satuan s ON s.varian_id = v.id AND s.utama = 1 JOIN harga h ON h.varian_satuan_id = s.id AND h.jumlah_min = 1 JOIN daftar_harga d ON d.id = h.daftar_harga_id AND d.utama = 1 WHERE p.nama LIKE 'Minyak goreng%' ORDER BY v.id LIMIT 1")[0];
        $p->simpan(null, self::isi(['nama' => 'Camilan Jumat 10%', 'jenis' => 'persen', 'nilai' => 1000, 'hari' => 16, 'maks_potongan' => 25000, 'kategori' => [$kat['Camilan']]] + $masa));
        $p->simpan(null, self::isi(['nama' => 'Teh botol beli 2 gratis 1', 'jenis' => 'beli_gratis', 'beli' => 2, 'gratis' => 1, 'varian' => $laris] + $masa));
        $p->simpan(null, self::isi(['nama' => 'Minyak goreng harga khusus', 'jenis' => 'harga_khusus', 'nilai' => intdiv($minyak['harga'] * 93, 10000) * 100, 'varian' => [$minyak['id']]] + $masa));
        $p->simpan(null, self::isi(['nama' => 'Sabun dan sampo hemat', 'jenis' => 'potongan', 'nilai' => 500, 'kategori' => [$kat['Sabun'], $kat['Sampo']], 'min_belanja' => 10000] + $masa));
        $p->simpan(null, self::isi(['nama' => 'Belanja 200 ribu diskon 5%', 'jenis' => 'persen', 'nilai' => 500, 'min_belanja' => 200000, 'maks_potongan' => 40000] + $masa));
        $p->simpan(null, self::isi(['nama' => 'Member akhir pekan', 'jenis' => 'persen', 'nilai' => 200, 'hari' => 96, 'min_belanja' => 50000, 'maks_potongan' => 20000, 'bisa_gabung' => true, 'tingkat' => [$tingkat['Member']]] + $masa));
        $p->simpan(null, self::isi(['nama' => 'Jam sepi', 'jenis' => 'persen', 'nilai' => 300, 'jam_mulai' => '13:30', 'jam_selesai' => '15:30', 'min_belanja' => 75000, 'maks_potongan' => 15000, 'cabang' => [$this->cabang[1]]] + $masa));
        $v = $p->simpan(null, self::isi(['nama' => 'Voucher 15 ribu', 'jenis' => 'potongan', 'nilai' => 15000, 'min_belanja' => 100000, 'perlu_voucher' => true, 'bisa_gabung' => true] + $masa));
        $p->buatVoucher($v, self::isi(['kode' => 'HEMAT15', 'kuota' => 5000, 'kedaluwarsa' => $z]));
        $p->buatVoucher($v, self::isi(['kode' => 'KENAL', 'jumlah' => 50, 'kedaluwarsa' => $z]));
    }

    /** Perkiraan jumlah terjual sebuah varian per hari di satu cabang, dalam satuan dasar. */
    private function laju(int $v): float
    {
        return $this->barang[$v]['bobot'] / end($this->tumpuk) * $this->perHari * 4.6 * ($this->barang[$v]['jual'][0][1]) * 1.6;
    }

    private function belanjaAwal(): void
    {
        $this->t->pakai(Jurnal::class)->manual(self::isi(['ket' => 'Setoran modal awal', 'baris' => [['akun' => Jurnal::BANK, 'debit' => 3_000_000_000], ['akun' => Jurnal::KAS_BESAR, 'debit' => 150_000_000], ['akun' => Jurnal::MODAL, 'kredit' => 3_150_000_000]]]));
        $butuh = [];
        foreach ($this->barang as $v => $b) {
            $butuh[$v] = (int) ceil($this->laju($v) * 3 * 24) + 3 * 4 * $b['jual'][0][1];
        }
        $this->pesan($butuh);
        foreach ($this->cabang as $c) {
            $this->isiToko($c, 14);
        }
    }

    /** Pesan ke pemasok lalu langsung diterima di gudang pusat. @param array<int, int> $butuh varian ke jumlah satuan dasar */
    private function pesan(array $butuh): void
    {
        $beli = $this->t->pakai(Pembelian::class);
        $per = [];
        foreach ($butuh as $v => $n) {
            $b = $this->barang[$v];
            [$vs, $isi] = end($b['jual']); // pesan dalam satuan terbesar
            $per[$b['pemasok']][] = ['id' => $vs, 'varian' => $v, 'jumlah' => max(1, intdiv($n + $isi - 1, $isi)), 'harga' => intdiv($b['modal'] * $isi, $b['jual'][0][1]), 'pajak_bp' => $b['umur'] === 0 || $isi === 1000 ? 0 : 1100];
        }
        foreach ($per as $pemasok => $l) {
            foreach (array_chunk($l, 250) as $sebagian) {
                $id = $beli->buat(self::isi(['pemasok_id' => $pemasok, 'gudang_id' => $this->pusat, 'pesan' => true, 'barang' => array_map(static fn(array $x): array => array_diff_key($x, ['varian' => 1]), $sebagian)]));
                $terima = [];
                foreach ($this->t->db->kolom('SELECT id FROM pembelian_rinci WHERE pembelian_id = ? ORDER BY id', [$id]) as $i => $r) {
                    $umur = $this->barang[$sebagian[$i]['varian']]['umur'];
                    $terima[] = ['rinci_id' => $r, 'jumlah' => $sebagian[$i]['jumlah'], 'kode' => 'B' . $this->hari->format('ymd') . sprintf('%03d', $i + 1)] + ($umur === 0 ? [] : ['kedaluwarsa' => $this->hari->modify('+' . intdiv($umur * $this->antara(60, 100), 100) . ' days')->format('Y-m-d')]);
                }
                $beli->terima($id, self::isi(['faktur' => 'FK-' . $this->hari->format('ymd') . "-$id", 'barang' => $terima]));
                $this->hitung['pesanan']++;
            }
        }
    }

    /** Kirim barang dari gudang pusat supaya stok toko cukup untuk sekian hari. */
    private function isiToko(int $cabang, int $hari): void
    {
        $db = $this->t->db;
        $g = $this->t->pakai(Gudang::class);
        $ada = $db->peta('SELECT varian_id, jumlah FROM stok WHERE gudang_id = ?', [$this->toko[$cabang]['toko']]);
        $pusat = $db->peta("SELECT varian_id, CAST(SUM(sisa) AS SIGNED) FROM stok_batch WHERE gudang_id = ? AND sisa > 0 GROUP BY varian_id", [$this->pusat]);
        $kirim = [];
        foreach ($this->barang as $v => $b) {
            $target = (int) ceil($this->laju($v) * $hari) + 2 * $b['jual'][0][1];
            $kurang = $target - ($ada[$v] ?? 0);
            $n = min($kurang, $pusat[$v] ?? 0);
            if ($n > 0 && $kurang >= $target / 3) {
                $kirim[] = ['varian_id' => $v, 'jumlah' => $n];
            }
        }
        foreach (array_chunk($kirim, 250) as $l) {
            $id = $g->kirim(self::isi(['dari_id' => $this->pusat, 'ke_id' => $this->toko[$cabang]['toko'], 'barang' => $l]));
            $g->terima($id, self::isi(['barang' => $this->mujur(15) && $l[0]['jumlah'] > 3 ? [['varian_id' => $l[0]['varian_id'], 'diterima' => $l[0]['jumlah'] - 1]] : []]));
            $this->hitung['transfer']++;
        }
    }

    private function satuHari(int $ke): void
    {
        $db = $this->t->db;
        $this->jam('06:30');
        $this->sebagai($this->pemilik, 'Pemilik', $this->cabang[0]);
        if ($ke > 0 && $ke % 7 === 0) { // belanja mingguan untuk barang yang mulai tipis di gudang pusat
            $ada = $db->peta('SELECT varian_id, jumlah FROM stok WHERE gudang_id = ?', [$this->pusat]);
            $butuh = [];
            foreach ($this->barang as $v => $b) {
                $target = (int) ceil($this->laju($v) * 3 * 16) + 6 * $b['jual'][0][1];
                ($ada[$v] ?? 0) < $target / 2 && $butuh[$v] = $target - ($ada[$v] ?? 0);
            }
            $this->pesan($butuh);
            foreach ($db->semua('SELECT id, sisa FROM hutang WHERE sisa > 0 AND jatuh_tempo <= ?', [$this->t->tanggal()]) as $h) {
                $this->t->pakai(Pembelian::class)->bayarHutang($h['id'], self::isi(['jumlah' => $h['sisa'], 'rujukan' => 'TRF-' . $this->hari->format('ymd') . "-$h[id]"]));
            }
        }
        foreach ($this->cabang as $c) {
            $ke > 0 && $ke % 3 === 0 && $this->isiToko($c, 9);
            $this->jualan($c, $ke);
        }
    }

    private function jualan(int $c, int $ke): void
    {
        $t = $this->toko[$c];
        $shift = $this->t->pakai(Shift::class);
        $akhirPekan = (int) $this->hari->format('N') >= 6;
        $jumlah = max(1, (int) round($this->perHari * ($akhirPekan ? 1.35 : 0.9) * $this->antara(85, 115) / 100));
        $jam = [];
        for ($i = 0; $i < $jumlah; $i++) { // ramai menjelang siang dan sesudah pulang kerja
            $h = $this->pilih([8, 9, 9, 10, 10, 11, 11, 11, 12, 12, 13, 14, 15, 16, 16, 17, 17, 17, 18, 18, 18, 19, 19, 19, 20, 20]);
            $jam[] = sprintf('%02d:%02d:%02d', $h, $this->antara(0, 59), $this->antara(0, 59));
        }
        sort($jam);
        foreach ($t['kasir'] as $i => [$id, $nama]) {
            $this->jam('07:4' . $i);
            $this->sebagai($id, $nama, $c);
            $shift->buka(self::isi(['mesin_id' => $t['mesin'][$i], 'modal' => 300_000]));
        }
        $jual = $this->t->pakai(Penjualan::class);
        $terakhir = [];
        foreach ($jam as $j) {
            $k = $this->antara(0, 1);
            $this->jam($j);
            $this->sebagai($t['kasir'][$k][0], $t['kasir'][$k][1], $c);
            $id = $this->satuPenjualan();
            if ($id === null) {
                continue;
            }
            if ($this->antara(1, 1000) <= 5) {
                $jual->retur($id, self::isi(['alasan' => 'Salah masukkan barang']), true);
                $this->hitung['batal']++;
            } else {
                $terakhir[] = $id;
            }
            if (count($terakhir) > 3 && $this->mujur(2)) {
                $this->satuRetur($this->pilih($terakhir));
            }
        }
        foreach ($t['kasir'] as $i => [$id, $nama]) {
            $this->jam('21:1' . $i);
            $this->sebagai($id, $nama, $c);
            if ($this->mujur(30)) {
                $shift->catatKas(self::isi(['jenis' => 'keluar', 'jumlah' => $this->antara(10, 60) * 1000, 'ket' => $this->pilih(['Beli galon dan gula', 'Ongkos parkir kiriman', 'Beli plastik'])]));
            }
            if ($i === 0 && $this->mujur(40)) {
                foreach ($this->t->db->semua('SELECT p.id, p.saldo_piutang FROM pelanggan p WHERE p.saldo_piutang > 0 AND EXISTS (SELECT 1 FROM piutang u JOIN penjualan j ON j.id = u.penjualan_id WHERE u.pelanggan_id = p.id AND u.sisa > 0 AND j.cabang_id = ? AND j.tanggal < ?) ORDER BY p.id LIMIT 2', [$c, $this->hari->modify('-10 days')->format('Y-m-d')]) as $p) {
                    $this->t->pakai(Mitra::class)->bayarPiutang($p['id'], self::isi(['jumlah' => $this->mujur(60) ? $p['saldo_piutang'] : max(1, intdiv($p['saldo_piutang'], 2)), 'metode' => $this->pilih(['tunai', 'transfer'])]));
                }
            }
            $s = $shift->terbuka();
            $selisih = $this->mujur(85) ? 0 : $this->antara(-8, 5) * 500;
            $shift->tutup(self::isi(['uang_hitung' => max(0, $shift->kas($s['id']) + $selisih)]));
        }
        if ($ke % 14 === 13) {
            $this->jam('21:30');
            $this->sebagai($this->pemilik, 'Pemilik', $c);
            $this->satuOpname($t['toko']);
        }
    }

    private function satuPenjualan(): ?int
    {
        $p = $this->mujur(35) ? $this->pilih($this->pelanggan) : null;
        $grosir = ($p['tingkat'] ?? '') === 'Grosir';
        $barang = [];
        $banyak = $this->pilih([1, 1, 2, 2, 2, 3, 3, 3, 4, 4, 5, 6, 7, 9]) + ($grosir ? 4 : 0);
        for ($i = 0; $i < $banyak; $i++) {
            $b = $this->barang[$this->barangAcak()]['jual'];
            $satuan = count($b) > 1 && $this->mujur($grosir ? 45 : 5) ? $this->pilih(array_slice($b, 1)) : $b[0];
            $n = $satuan[1] >= 24 ? 1 : $this->pilih($grosir ? [2, 3, 5, 6, 12] : [1, 1, 1, 1, 1, 2, 2, 3]);
            $barang[$satuan[0]] = ['id' => $satuan[0], 'jumlah' => $n, 'dasar' => $n * $satuan[1]];
        }
        $barang = $this->yangAda($barang);
        if ($this->mujur(7) || $barang === []) {
            $barang[] = ['id' => $this->pilih($this->lain), 'jumlah' => 1];
        }
        $isi = ['kunci' => $this->kunci(), 'barang' => array_values($barang)] + ($p === null ? [] : ['pelanggan_id' => $p['id']]);
        try {
            $k = $this->t->pakai(Hitung::class)->keranjang(self::isi($isi));
            if ($k->total >= 100_000 && $this->mujur(4)) {
                $isi['voucher'] = 'HEMAT15';
                $k = $this->t->pakai(Hitung::class)->keranjang(self::isi($isi));
            }
            $isi['bayar'] = $this->bayar($k->total, $p, $k->pelanggan);
            $this->hitung['penjualan']++;
            return $this->t->pakai(Penjualan::class)->jual(self::isi($isi))['id'];
        } catch (Galat $e) {
            if (!str_starts_with($e->getMessage(), 'Stok kurang') && !str_starts_with($e->getMessage(), 'Batas piutang')) {
                throw $e;
            }
            $this->hitung['penjualan']--;
            $alasan = str_starts_with($e->getMessage(), 'Stok') ? 'stok_kurang' : 'batas_piutang';
            $this->hitung[$alasan] = ($this->hitung[$alasan] ?? 0) + 1;
            return null;
        }
    }

    /** Pembeli mengambil dari rak, jadi yang stoknya kurang tidak ikut masuk keranjang. @param array<int, array<string, int>> $barang @return array<int, array<string, int>> */
    private function yangAda(array $barang): array
    {
        $ada = $this->t->db->peta('SELECT vs.id, s.jumlah FROM varian_satuan vs JOIN stok s ON s.varian_id = vs.varian_id AND s.gudang_id = ? WHERE vs.id IN (' . Basis::tanda(count($barang)) . ')', [$this->toko[$this->t->pelaku()->cabang]['toko'], ...array_keys($barang)]);
        return array_filter($barang, static fn(array $b): bool => ($ada[$b['id']] ?? 0) >= $b['dasar']);
    }

    /** @param array<string, mixed>|null $p @param array<string, mixed>|null $data @return list<array<string, mixed>> */
    private function bayar(int $total, ?array $p, ?array $data): array
    {
        if ($p !== null && $p['tingkat'] !== 'Umum' && $total > 50_000 && $data['saldo_piutang'] + $total <= $data['batas_piutang'] && $this->mujur($p['tingkat'] === 'Grosir' ? 40 : 6)) {
            return [['metode' => 'piutang', 'jumlah' => $total]];
        }
        if ($data !== null && $data['saldo_poin'] >= 100 && $total > 20_000 && $this->mujur(20)) {
            $poin = min(intdiv($total, 200), $data['saldo_poin']) * 100;
            return [['metode' => 'poin', 'jumlah' => $poin], ['metode' => 'qris', 'jumlah' => $total - $poin, 'rujukan' => 'QR' . $this->antara(100000, 999999)]];
        }
        $cara = $this->antara(1, 100);
        if ($cara <= 32) {
            return [['metode' => 'qris', 'jumlah' => $total, 'rujukan' => 'QR' . $this->antara(100000, 999999)]];
        }
        if ($cara <= 42) {
            return [['metode' => $this->pilih(['debit', 'debit', 'kredit', 'transfer']), 'jumlah' => $total, 'rujukan' => 'K' . $this->antara(100000, 999999)]];
        }
        $bulat = intdiv($total + 99, 100) * 100;
        $pecahan = $this->pilih([1000, 5000, 10000, 50000, 100000]);
        return [['metode' => 'tunai', 'jumlah' => $this->mujur(25) ? $bulat : intdiv($bulat + $pecahan - 1, $pecahan) * $pecahan]];
    }

    private function satuRetur(int $id): void
    {
        $r = $this->t->db->baris('SELECT id, jumlah - diretur sisa FROM penjualan_rinci WHERE penjualan_id = ? ORDER BY id LIMIT 1', [$id]);
        if ($r['sisa'] > 0) {
            $this->t->pakai(Penjualan::class)->retur($id, self::isi(['alasan' => $this->pilih(['Kemasan rusak', 'Salah beli', 'Tidak cocok ukurannya']), 'barang' => [['rinci_id' => $r['id'], 'jumlah' => 1, 'layak' => $this->mujur(70)]]]));
            $this->hitung['retur']++;
        }
    }

    private function satuOpname(int $gudang): void
    {
        $g = $this->t->pakai(Gudang::class);
        $l = [];
        foreach ($this->acak->pickArrayKeys($this->barang, 60) as $v) {
            $n = $this->t->db->nilai('SELECT jumlah FROM stok WHERE gudang_id = ? AND varian_id = ?', [$gudang, $v]) ?? 0;
            $l[] = ['varian_id' => $v, 'fisik' => max(0, $n + $this->pilih([0, 0, 0, 0, 0, 0, 0, -1, -1, 1]))];
        }
        $g->sahkan($g->opname(self::isi(['gudang_id' => $gudang, 'barang' => $l])), true);
        $this->hitung['opname']++;
    }

    private function barangAcak(): int
    {
        $x = $this->acak->getInt(0, 1_000_000_000) / 1_000_000_000 * end($this->tumpuk);
        $a = 0;
        $z = count($this->tumpuk) - 1;
        while ($a < $z) {
            $m = intdiv($a + $z, 2);
            $this->tumpuk[$m] < $x ? $a = $m + 1 : $z = $m;
        }
        return $this->urut[$a];
    }

    private function kunci(): string
    {
        return preg_replace('/^(.{8})(.{4})(.{4})(.{4})(.{12})$/', '$1-$2-$3-$4-$5', bin2hex($this->acak->getBytes(16)));
    }
}

try {
    $sandi = getenv('KASIR_SANDI') ?: '';
    $dibuat = $sandi === '';
    $sandi = $dibuat ? bin2hex(random_bytes(6)) : $sandi;
    $dibuat && print("Kata sandi semua pengguna contoh: $sandi\n");
    (new Isi((int) ($argv[1] ?? 90), (int) ($argv[2] ?? 60), (int) ($argv[3] ?? 7), $sandi))->jalan();
} catch (Galat $e) {
    fwrite(STDERR, $e->getMessage() . "\n");
    exit(1);
}
