<?php
declare(strict_types=1);

namespace Kasir;

use Kasir\Layanan\Akses;
use Kasir\Layanan\Gudang;
use Kasir\Layanan\Hitung;
use Kasir\Layanan\Jurnal;
use Kasir\Layanan\Katalog;
use Kasir\Layanan\Laporan;
use Kasir\Layanan\Mitra;
use Kasir\Layanan\Pembelian;
use Kasir\Layanan\Penjualan;
use Kasir\Layanan\Periksa;
use Kasir\Layanan\Promosi;
use Kasir\Layanan\Shift;
use Kasir\Layanan\Sistem;

/**
 * Semua alamat API dalam satu tabel. Kuncinya metode dan jalur sesudah /api/, dengan # di tempat ID.
 * Isinya: izin (kosong berarti cukup sudah masuk), kelas, metode, lalu urutan argumennya:
 * i = ID dari alamat, b = isian JSON, q = isian dari ?..., n = null (baris baru), y dan t = true dan false, d = status dipesan, x = status batal.
 */
final class Rute
{
    public const array SEMUA = [
        'GET kasir/cari' => ['kasir.jual', Katalog::class, 'cari', 'q'],
        'GET kasir/varian/#' => ['produk.lihat', Katalog::class, 'satuanVarian', 'i'],
        'POST kasir/hitung' => ['kasir.jual', Hitung::class, 'keranjang', 'b'],
        'GET kasir/tahan' => ['kasir.jual', Penjualan::class, 'daftarTahan', ''],
        'POST kasir/tahan' => ['kasir.jual', Penjualan::class, 'tahan', 'b'],
        'DELETE kasir/tahan/#' => ['kasir.jual', Penjualan::class, 'buangTahan', 'i'],
        'GET penjualan' => ['kasir.jual', Penjualan::class, 'daftar', 'q'],
        'POST penjualan' => ['kasir.jual', Penjualan::class, 'jual', 'b'],
        'GET penjualan/#' => ['kasir.jual', Penjualan::class, 'lihat', 'i'],
        'POST penjualan/#/retur' => ['kasir.retur', Penjualan::class, 'retur', 'ibt'],
        'POST penjualan/#/batal' => ['kasir.batal', Penjualan::class, 'retur', 'iby'],

        'GET shift/kini' => ['kasir.jual', Shift::class, 'sekarang', ''],
        'GET shift/mesin' => ['kasir.jual', Shift::class, 'mesin', ''],
        'GET shift' => ['', Shift::class, 'daftar', ''],
        'GET shift/#' => ['', Shift::class, 'lihat', 'i'],
        'POST shift/buka' => ['kasir.jual', Shift::class, 'buka', 'b'],
        'POST shift/tutup' => ['kasir.jual', Shift::class, 'tutup', 'b'],
        'POST shift/kas' => ['kasir.kas', Shift::class, 'catatKas', 'b'],

        'GET pilihan' => ['', Katalog::class, 'pilihan', ''],
        'POST pilihan' => ['produk.ubah', Katalog::class, 'tambahPilihan', 'b'],
        'GET varian' => ['produk.lihat', Katalog::class, 'cariVarian', 'q'],
        'GET produk' => ['produk.lihat', Katalog::class, 'daftar', 'q'],
        'GET produk/#' => ['produk.lihat', Katalog::class, 'lihat', 'i'],
        'POST produk' => ['produk.ubah', Katalog::class, 'simpan', 'nb'],
        'PUT produk/#' => ['produk.ubah', Katalog::class, 'simpan', 'ib'],
        'GET produk/#/harga' => ['produk.lihat', Katalog::class, 'riwayatHarga', 'i'],
        'POST harga/massal' => ['harga.ubah', Katalog::class, 'hargaMassal', 'b'],
        'POST kategori' => ['produk.ubah', Katalog::class, 'simpanKategori', 'nb'],
        'PUT kategori/#' => ['produk.ubah', Katalog::class, 'simpanKategori', 'ib'],

        'GET gudang' => ['', Gudang::class, 'daftarGudang', ''],
        'GET stok' => ['stok.lihat', Gudang::class, 'stok', 'q'],
        'GET stok/#' => ['stok.lihat', Gudang::class, 'kartu', 'iq'],
        'GET transfer' => ['stok.lihat', Gudang::class, 'daftarTransfer', ''],
        'GET transfer/#' => ['stok.lihat', Gudang::class, 'lihatTransfer', 'i'],
        'POST transfer' => ['stok.transfer', Gudang::class, 'kirim', 'b'],
        'POST transfer/#/terima' => ['stok.transfer', Gudang::class, 'terima', 'ib'],
        'GET opname' => ['stok.lihat', Gudang::class, 'daftarOpname', ''],
        'GET opname/#' => ['stok.lihat', Gudang::class, 'lihatOpname', 'i'],
        'POST opname' => ['stok.opname', Gudang::class, 'opname', 'b'],
        'POST opname/#/sahkan' => ['stok.sahkan', Gudang::class, 'sahkan', 'iy'],
        'POST opname/#/batal' => ['stok.sahkan', Gudang::class, 'sahkan', 'it'],

        'GET pembelian' => ['beli.lihat', Pembelian::class, 'daftar', 'q'],
        'GET pembelian/#' => ['beli.lihat', Pembelian::class, 'lihat', 'i'],
        'POST pembelian' => ['beli.ubah', Pembelian::class, 'buat', 'b'],
        'POST pembelian/#/pesan' => ['beli.ubah', Pembelian::class, 'ubahStatus', 'id'],
        'POST pembelian/#/batal' => ['beli.ubah', Pembelian::class, 'ubahStatus', 'ix'],
        'POST pembelian/#/terima' => ['beli.terima', Pembelian::class, 'terima', 'ib'],
        'POST penerimaan/#/retur' => ['beli.terima', Pembelian::class, 'retur', 'ib'],
        'GET hutang' => ['beli.lihat', Pembelian::class, 'hutang', ''],
        'POST hutang/#/bayar' => ['hutang.bayar', Pembelian::class, 'bayarHutang', 'ib'],
        'GET pemasok' => ['beli.lihat', Mitra::class, 'daftarPemasok', ''],
        'POST pemasok' => ['beli.ubah', Mitra::class, 'simpanPemasok', 'nb'],
        'PUT pemasok/#' => ['beli.ubah', Mitra::class, 'simpanPemasok', 'ib'],

        'GET pelanggan' => ['pelanggan.lihat', Mitra::class, 'daftarPelanggan', 'q'],
        'GET pelanggan/#' => ['pelanggan.lihat', Mitra::class, 'lihatPelanggan', 'i'],
        'POST pelanggan' => ['pelanggan.ubah', Mitra::class, 'simpanPelanggan', 'nb'],
        'PUT pelanggan/#' => ['pelanggan.ubah', Mitra::class, 'simpanPelanggan', 'ib'],
        'POST pelanggan/#/poin' => ['promo.ubah', Mitra::class, 'ubahPoin', 'ib'],
        'POST pelanggan/#/bayar' => ['piutang.terima', Mitra::class, 'bayarPiutang', 'ib'],

        'GET promo' => ['kasir.jual', Promosi::class, 'daftar', ''],
        'GET promo/#' => ['promo.ubah', Promosi::class, 'lihat', 'i'],
        'POST promo' => ['promo.ubah', Promosi::class, 'simpan', 'nb'],
        'PUT promo/#' => ['promo.ubah', Promosi::class, 'simpan', 'ib'],
        'POST promo/#/voucher' => ['promo.ubah', Promosi::class, 'buatVoucher', 'ib'],

        'GET dasbor' => ['', Laporan::class, 'dasbor', ''],
        'GET laporan/penjualan' => ['laporan.jual', Laporan::class, 'penjualan', 'q'],
        'GET laporan/abc' => ['laporan.jual', Laporan::class, 'abc', 'q'],
        'GET laporan/persediaan' => ['laporan.uang', Laporan::class, 'persediaan', 'q'],
        'GET laporan/umur' => ['laporan.uang', Laporan::class, 'umur', 'q'],
        'GET laporan/laba-rugi' => ['laporan.uang', Laporan::class, 'labaRugi', 'q'],
        'GET laporan/neraca' => ['laporan.uang', Laporan::class, 'neraca', 'q'],
        'GET laporan/buku-besar' => ['laporan.uang', Laporan::class, 'bukuBesar', 'q'],
        'GET jurnal/#' => ['laporan.uang', Jurnal::class, 'lihat', 'i'],
        'POST jurnal' => ['jurnal.catat', Jurnal::class, 'manual', 'b'],
        'GET laporan/periksa' => ['laporan.uang', Periksa::class, 'semua', ''],

        'GET pengguna' => ['pengguna.ubah', Akses::class, 'daftarPengguna', ''],
        'POST pengguna' => ['pengguna.ubah', Akses::class, 'simpanPengguna', 'nb'],
        'PUT pengguna/#' => ['pengguna.ubah', Akses::class, 'simpanPengguna', 'ib'],
        'POST peran' => ['pengguna.ubah', Akses::class, 'simpanPeran', 'nb'],
        'PUT peran/#' => ['pengguna.ubah', Akses::class, 'simpanPeran', 'ib'],
        'DELETE peran/#' => ['pengguna.ubah', Akses::class, 'hapusPeran', 'i'],
        'GET sistem' => ['setelan.ubah', Sistem::class, 'lihat', ''],
        'PUT sistem/setelan' => ['setelan.ubah', Sistem::class, 'simpanSetelan', 'b'],
        'POST sistem/cabang' => ['setelan.ubah', Sistem::class, 'simpanCabang', 'nb'],
        'PUT sistem/cabang/#' => ['setelan.ubah', Sistem::class, 'simpanCabang', 'ib'],
        'POST sistem/gudang' => ['setelan.ubah', Sistem::class, 'simpanGudang', 'nb'],
        'PUT sistem/gudang/#' => ['setelan.ubah', Sistem::class, 'simpanGudang', 'ib'],
        'POST sistem/mesin' => ['setelan.ubah', Sistem::class, 'simpanMesin', 'nb'],
        'PUT sistem/mesin/#' => ['setelan.ubah', Sistem::class, 'simpanMesin', 'ib'],
        'GET sistem/jejak' => ['jejak.lihat', Sistem::class, 'jejak', 'q'],
    ];
}
