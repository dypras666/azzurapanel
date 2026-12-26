<?php
declare(strict_types=1);

namespace Kasir\Layanan;

use Kasir\Inti\Toko;

/**
 * Mencocokkan angka yang disimpan di lebih dari satu tempat. Setiap kueri mencari yang TIDAK cocok, jadi hasil yang kosong
 * berarti benar. Dipakai di halaman Laporan, di uji otomatis, dan sesudah uji beban.
 */
final class Periksa
{
    public function __construct(private readonly Toko $t)
    {
    }

    /** @return array<string, string> */
    private function kueri(): array
    {
        // Saldo akun di buku dibandingkan dengan catatan aslinya, untuk tiap cabang sendiri-sendiri.
        $cocok = static fn(string $akun, string $lain): string => "SELECT c.kode cabang, COALESCE(b.saldo, 0) buku, COALESCE(x.saldo, 0) catatan FROM cabang c
            LEFT JOIN (SELECT r.cabang_id, CAST(SUM(r.debit) AS SIGNED) - CAST(SUM(r.kredit) AS SIGNED) saldo FROM akun a JOIN jurnal_rinci r ON r.akun_id = a.id WHERE a.kode = '$akun' GROUP BY r.cabang_id) b ON b.cabang_id = c.id
            LEFT JOIN ($lain) x ON x.cabang_id = c.id WHERE COALESCE(b.saldo, 0) <> COALESCE(x.saldo, 0)";
        return [
            'Saldo stok sama dengan isi batch' => 'SELECT s.gudang_id, s.varian_id, s.jumlah, COALESCE(b.sisa, 0) batch FROM stok s LEFT JOIN (SELECT gudang_id, varian_id, SUM(sisa) sisa FROM stok_batch GROUP BY gudang_id, varian_id) b ON b.gudang_id = s.gudang_id AND b.varian_id = s.varian_id WHERE s.jumlah <> COALESCE(b.sisa, 0)',
            'Saldo stok sama dengan kartu stok' => 'SELECT s.gudang_id, s.varian_id, s.jumlah, COALESCE(m.jumlah, 0) mutasi FROM stok s LEFT JOIN (SELECT gudang_id, varian_id, SUM(jumlah) jumlah FROM stok_mutasi GROUP BY gudang_id, varian_id) m ON m.gudang_id = s.gudang_id AND m.varian_id = s.varian_id WHERE s.jumlah <> COALESCE(m.jumlah, 0)',
            'Isi dan nilai batch sama dengan mutasinya' => 'SELECT b.id, b.sisa, b.nilai_sisa, m.jumlah, m.nilai FROM stok_batch b LEFT JOIN (SELECT batch_id, SUM(jumlah) jumlah, SUM(nilai) nilai FROM stok_mutasi GROUP BY batch_id) m ON m.batch_id = b.id WHERE b.sisa <> COALESCE(m.jumlah, 0) OR b.nilai_sisa <> COALESCE(m.nilai, 0)',
            'Batch yang habis tidak menyimpan nilai' => 'SELECT id, nilai_sisa FROM stok_batch WHERE sisa = 0 AND nilai_sisa <> 0',
            'Setiap jurnal seimbang' => 'SELECT jurnal_id, SUM(debit) debit, SUM(kredit) kredit FROM jurnal_rinci GROUP BY jurnal_id HAVING debit <> kredit',
            'Cabang dan tanggal baris jurnal sama dengan jurnalnya' => 'SELECT r.id, r.cabang_id, r.tanggal, j.cabang_id cabang_jurnal, j.tanggal tanggal_jurnal FROM jurnal_rinci r JOIN jurnal j ON j.id = r.jurnal_id WHERE r.cabang_id <> j.cabang_id OR r.tanggal <> j.tanggal',
            'Akun persediaan sama dengan nilai batch' => $cocok(Jurnal::PERSEDIAAN, 'SELECT g.cabang_id, CAST(SUM(b.nilai_sisa) AS SIGNED) saldo FROM stok_batch b JOIN gudang g ON g.id = b.gudang_id GROUP BY g.cabang_id'),
            'Akun dalam perjalanan sama dengan transfer yang belum diterima' => $cocok(Jurnal::DALAM_PERJALANAN, "SELECT g.cabang_id, CAST(SUM(r.nilai) AS SIGNED) saldo FROM transfer t JOIN transfer_rinci r ON r.transfer_id = t.id JOIN gudang g ON g.id = t.dari_id WHERE t.status = 'dikirim' GROUP BY g.cabang_id"),
            'Akun antar cabang saling menutup' => "SELECT CAST(SUM(r.debit) AS SIGNED) debit, CAST(SUM(r.kredit) AS SIGNED) kredit FROM akun a JOIN jurnal_rinci r ON r.akun_id = a.id WHERE a.kode = '" . Jurnal::ANTAR_CABANG . "' HAVING debit <> kredit",
            'Akun piutang sama dengan sisa piutang' => $cocok(Jurnal::PIUTANG, 'SELECT p.cabang_id, CAST(SUM(u.sisa) AS SIGNED) saldo FROM piutang u JOIN penjualan p ON p.id = u.penjualan_id GROUP BY p.cabang_id'),
            'Saldo piutang pelanggan sama dengan rinciannya' => 'SELECT p.id, p.saldo_piutang, COALESCE(u.sisa, 0) rincian FROM pelanggan p LEFT JOIN (SELECT pelanggan_id, SUM(sisa) sisa FROM piutang GROUP BY pelanggan_id) u ON u.pelanggan_id = p.id WHERE p.saldo_piutang <> COALESCE(u.sisa, 0)',
            'Akun hutang sama dengan sisa hutang' => $cocok(Jurnal::HUTANG, 'SELECT g.cabang_id, -CAST(SUM(h.sisa) AS SIGNED) saldo FROM hutang h JOIN penerimaan t ON t.id = h.penerimaan_id JOIN gudang g ON g.id = t.gudang_id GROUP BY g.cabang_id'),
            'Poin pelanggan sama dengan riwayatnya' => 'SELECT p.id, p.saldo_poin, COALESCE(m.jumlah, 0) riwayat FROM pelanggan p LEFT JOIN (SELECT pelanggan_id, SUM(jumlah) jumlah FROM poin_mutasi GROUP BY pelanggan_id) m ON m.pelanggan_id = p.id WHERE p.saldo_poin <> COALESCE(m.jumlah, 0)',
            'Total penjualan sama dengan jumlah barisnya' => 'SELECT p.id, p.total, i.total baris, p.hpp, i.hpp hpp_baris FROM penjualan p JOIN (SELECT penjualan_id, SUM(total) total, SUM(pajak) pajak, SUM(potongan) potongan, SUM(hpp) hpp, SUM(harga * jumlah) bruto FROM penjualan_rinci GROUP BY penjualan_id) i ON i.penjualan_id = p.id
                WHERE CAST(p.total AS SIGNED) - p.pembulatan <> i.total OR p.pajak <> i.pajak OR p.potongan <> i.potongan OR p.hpp <> i.hpp OR p.subtotal <> i.bruto',
            'Modal barang terjual sama dengan batch yang diambil' => "SELECT i.id, i.hpp, COALESCE(b.nilai, 0) batch FROM penjualan_rinci i LEFT JOIN (SELECT penjualan_rinci_id, SUM(nilai) nilai FROM penjualan_batch GROUP BY penjualan_rinci_id) b ON b.penjualan_rinci_id = i.id WHERE i.hpp <> COALESCE(b.nilai, 0)",
            'Pembayaran dikurangi kembalian sama dengan total' => 'SELECT p.id, p.total, p.dibayar, p.kembali, COALESCE(b.jumlah, 0) bayar FROM penjualan p LEFT JOIN (SELECT penjualan_id, SUM(jumlah) jumlah FROM pembayaran GROUP BY penjualan_id) b ON b.penjualan_id = p.id WHERE p.dibayar <> p.total + p.kembali OR p.dibayar <> COALESCE(b.jumlah, 0)',
            'Jumlah yang diretur sama dengan nota returnya' => 'SELECT i.id, i.diretur, COALESCE(x.jumlah, 0) nota FROM penjualan_rinci i LEFT JOIN (SELECT penjualan_rinci_id, SUM(jumlah) jumlah FROM retur_jual_rinci GROUP BY penjualan_rinci_id) x ON x.penjualan_rinci_id = i.id WHERE i.diretur <> COALESCE(x.jumlah, 0)',
            'Laci shift yang tertutup sudah disetor semua' => $cocok(Jurnal::KAS_LACI, 'SELECT g.cabang_id, CAST(SUM(' . Shift::KAS . ') AS SIGNED) saldo FROM shift s JOIN mesin m ON m.id = s.mesin_id JOIN gudang g ON g.id = m.gudang_id WHERE s.ditutup IS NULL GROUP BY g.cabang_id'),
            'Promo dan voucher tidak melewati kuota' => 'SELECT id, terpakai, kuota FROM promo WHERE kuota IS NOT NULL AND terpakai > kuota UNION ALL SELECT id, terpakai, kuota FROM voucher WHERE terpakai > kuota',
            'Nomor struk tidak ada yang terlewat' => "SELECT n.awalan, n.terakhir, COALESCE(p.ada, 0) ada FROM penomoran n LEFT JOIN (SELECT LEFT(nomor, CHAR_LENGTH(nomor) - LOCATE('/', REVERSE(nomor))) awalan, COUNT(*) ada FROM penjualan GROUP BY 1) p ON p.awalan = n.awalan WHERE n.awalan LIKE 'JL/%' AND n.terakhir <> COALESCE(p.ada, 0)",
        ];
    }

    /** @return array{beres: bool, lama_ms: int, hasil: list<array{nama: string, salah: int, contoh: list<array<string, mixed>>}>} */
    public function semua(): array
    {
        $awal = hrtime(true);
        $hasil = [];
        foreach ($this->kueri() as $nama => $sql) {
            $l = $this->t->db->semua($sql . ' LIMIT 1000');
            $hasil[] = ['nama' => $nama, 'salah' => count($l), 'contoh' => array_slice($l, 0, 5)];
        }
        return ['beres' => array_sum(array_column($hasil, 'salah')) === 0, 'lama_ms' => intdiv(hrtime(true) - $awal, 1_000_000), 'hasil' => $hasil];
    }
}
