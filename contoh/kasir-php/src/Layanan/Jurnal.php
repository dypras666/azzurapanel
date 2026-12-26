<?php
declare(strict_types=1);

namespace Kasir\Layanan;

use Kasir\Inti\Basis;
use Kasir\Inti\Galat;
use Kasir\Inti\Isian;
use Kasir\Inti\Toko;
use LogicException;

/** Jurnal umum. Setiap transaksi yang menyentuh uang atau persediaan dicatat di sini, di dalam transaksi database yang sama. */
final class Jurnal
{
    public const string KAS_BESAR = '1-1000';
    public const string KAS_LACI = '1-1100';
    public const string BANK = '1-1200';
    public const string NONTUNAI = '1-1210';
    public const string PIUTANG = '1-1300';
    public const string KLAIM_PEMASOK = '1-1310';
    public const string PERSEDIAAN = '1-1400';
    public const string DALAM_PERJALANAN = '1-1410';
    public const string PPN_MASUKAN = '1-1500';
    public const string ANTAR_CABANG = '1-1900';
    public const string HUTANG = '2-1000';
    public const string PPN_KELUARAN = '2-1100';
    public const string MODAL = '3-1000';
    public const string PENJUALAN = '4-1000';
    public const string RETUR = '4-1100';
    public const string PENDAPATAN_LAIN = '4-9000';
    public const string HPP = '5-1000';
    public const string SELISIH_STOK = '5-1100';
    public const string BARANG_RUSAK = '5-1200';
    public const string BEBAN_POIN = '5-2000';
    public const string SELISIH_KAS = '5-2100';
    public const string PEMBULATAN = '5-2200';
    public const string BEBAN_LAIN = '5-9000';

    /** Akun yang saldonya punya rincian di tabel lain, jadi hanya boleh berubah lewat transaksinya. */
    private const array DIJAGA = [self::KAS_LACI, self::PIUTANG, self::PERSEDIAAN, self::DALAM_PERJALANAN, self::ANTAR_CABANG, self::HUTANG];

    /** @var array<string, int> */
    private array $id = [];

    public function __construct(private readonly Toko $t)
    {
    }

    /** @param array<string, int> $baris kode akun ke jumlah: plus untuk debit, minus untuk kredit. Yang nol dilewati. */
    public function catat(int $cabang, string $sumber, int $sumberId, string $ket, array $baris): void
    {
        $baris = array_filter($baris);
        if (array_sum($baris) !== 0) {
            throw new LogicException("jurnal $sumber $sumberId tidak seimbang: " . json_encode($baris));
        }
        if ($baris === []) {
            return;
        }
        $id = $this->idAkun(array_keys($baris));
        $db = $this->t->db;
        $j = $db->tambah('jurnal', ['cabang_id' => $cabang, 'tanggal' => $this->t->tanggal(), 'sumber' => $sumber, 'sumber_id' => $sumberId, 'ket' => mb_substr($ket, 0, 160), 'pengguna_id' => $this->t->pelaku?->id, 'dibuat' => $this->t->waktu()]);
        $isi = [];
        foreach ($baris as $kode => $n) {
            $isi[] = [$j, $id[$kode], $cabang, $this->t->tanggal(), max($n, 0), max(-$n, 0)];
        }
        $db->tambahBanyak('jurnal_rinci', ['jurnal_id', 'akun_id', 'cabang_id', 'tanggal', 'debit', 'kredit'], $isi);
    }

    /** Jurnal yang ditulis sendiri, misalnya setoran modal, bayar listrik, atau pencairan QRIS ke bank. */
    public function manual(Isian $isi): int
    {
        $db = $this->t->db;
        $baris = [];
        foreach ($isi->daftar('baris', 2, 40) as $x) {
            $kode = $x->teks('akun', 12);
            in_array($kode, self::DIJAGA, true) && throw new Galat(400, "Akun $kode hanya berubah lewat transaksinya", 'baris');
            $baris[$kode] = ($baris[$kode] ?? 0) + $x->bulat('debit', 0, bawaan: 0) - $x->bulat('kredit', 0, bawaan: 0);
        }
        if (array_sum($baris) !== 0 || array_filter($baris) === []) {
            throw new Galat(400, 'Jumlah debit dan kredit harus sama', 'baris');
        }
        $ket = $isi->teks('ket', 160);
        return $db->transaksi(function () use ($db, $baris, $ket): int {
            $id = $db->tambah('jejak', ['pengguna_id' => $this->t->pelaku()->id, 'aksi' => 'jurnal.manual', 'objek' => 'jurnal', 'rinci' => json_encode($baris, JSON_THROW_ON_ERROR), 'ip' => $this->t->pelaku()->ip, 'waktu' => $this->t->waktu()]);
            $this->catat($this->t->pelaku()->cabang, 'manual', $id, $ket, $baris);
            return $id;
        });
    }

    /** @return array<string, mixed> */
    public function lihat(int $id): array
    {
        $db = $this->t->db;
        $j = $db->baris('SELECT j.id, j.cabang_id, j.tanggal, j.sumber, j.sumber_id, j.ket, j.dibuat, c.nama cabang, p.nama pengguna FROM jurnal j JOIN cabang c ON c.id = j.cabang_id LEFT JOIN pengguna p ON p.id = j.pengguna_id WHERE j.id = ?', [$id]) ?? throw new Galat(404, 'Jurnal tidak ada');
        $this->t->pelaku()->wajibCabang($j['cabang_id']);
        $j['baris'] = $db->semua('SELECT a.kode, a.nama, r.debit, r.kredit FROM jurnal_rinci r JOIN akun a ON a.id = r.akun_id WHERE r.jurnal_id = ? ORDER BY r.id', [$id]);
        return $j;
    }

    /** @param list<string> $kode @return array<string, int> */
    public function idAkun(array $kode): array
    {
        $cari = array_values(array_diff($kode, array_keys($this->id)));
        if ($cari !== []) {
            $this->id += $this->t->db->peta('SELECT kode, id FROM akun WHERE rinci = 1 AND kode IN (' . Basis::tanda(count($cari)) . ')', $cari);
        }
        foreach ($kode as $k) {
            isset($this->id[$k]) || throw new Galat(400, "Akun $k tidak ada");
        }
        return $this->id;
    }
}
