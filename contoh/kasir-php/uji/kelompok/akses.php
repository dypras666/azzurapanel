<?php
declare(strict_types=1);

use Kasir\Layanan\Akses;
use Kasir\Rute;

$masuk = static fn(Alas $a, string $nama = 'kasir1', string $sandi = Alas::SANDI, string $ip = '192.0.2.10'): array => $a->pakai(Akses::class)->masuk(Alas::isi(['nama' => $nama, 'sandi' => $sandi]), $ip);

return ['uji' => [
    'masuk memberi sesi yang berakhir sendiri' => static function (Alas $a) use ($masuk): void {
        $h = $masuk($a, 'KASIR1');
        Alas::sama(['Kasir1', $a->id['PST']], [$h['pengguna']['nama'], $h['pengguna']['cabang']], 'siapa dan di mana');
        $s = $a->pakai(Akses::class);
        Alas::sama('Kasir1', $s->dariSesi($h['kunci'], '')?->nama, 'sesi dikenali');
        Alas::sama(null, $s->dariSesi($h['kunci'] . 'x', '')?->nama, 'kunci lain tidak');
        Alas::sama(0, $a->db->nilai('SELECT COUNT(*) FROM sesi WHERE sidik = ?', [$h['kunci']]), 'kuncinya tidak disimpan apa adanya');
        $a->jam('+13 hours +59 minutes');
        Alas::sama('Kasir1', $s->dariSesi($h['kunci'], '')?->nama, 'masih berlaku');
        $a->jam('+1 minute');
        Alas::sama(null, $s->dariSesi($h['kunci'], ''), 'sesudah 14 jam');
    },
    'keluar menghapus sesinya' => static function (Alas $a) use ($masuk): void {
        $h = $masuk($a);
        $a->pakai(Akses::class)->keluar($h['kunci']);
        Alas::sama(null, $a->pakai(Akses::class)->dariSesi($h['kunci'], ''), 'sesi hilang');
    },
    'kata sandi salah dibatasi delapan kali' => static function (Alas $a) use ($masuk): void {
        for ($i = 0; $i < 8; $i++) {
            Alas::tolak(401, 'salah', static fn() => $masuk($a, 'kasir1', 'keliru'));
        }
        Alas::tolak(429, 'Terlalu banyak', static fn() => $masuk($a));
        $masuk($a, 'kasir2');
        $a->jam('+16 minutes');
        $masuk($a);
        Alas::tolak(401, 'salah', static fn() => $masuk($a, 'tidak.ada'));
        Alas::tolak(401, 'salah', static fn() => $a->pakai(Akses::class)->masuk(Alas::isi(['nama' => 'kasir1', 'sandi' => ['x']]), ''));
    },
    'satu alamat yang mencoba banyak nama juga dibatasi' => static function (Alas $a) use ($masuk): void {
        $a->db->tambahBanyak('percobaan_masuk', ['nama_masuk', 'ip', 'waktu'], array_map(static fn(int $i): array => ["orang$i", '203.0.113.5', $a->t->waktu()], range(1, 40)));
        Alas::tolak(429, 'Terlalu banyak', static fn() => $masuk($a, 'kasir1', Alas::SANDI, '203.0.113.5'));
        $masuk($a);
    },
    'pengguna yang dinonaktifkan langsung keluar' => static function (Alas $a) use ($masuk): void {
        $h = $masuk($a);
        $g = $a->db->baris("SELECT id, nama, nama_masuk, peran_id FROM pengguna WHERE nama_masuk = 'kasir1'");
        $a->sebagai('pemilik');
        $a->pakai(Akses::class)->simpanPengguna($g['id'], Alas::isi(['cabang' => [$a->id['PST']], 'aktif' => false] + $g));
        Alas::sama(null, $a->pakai(Akses::class)->dariSesi($h['kunci'], ''), 'sesinya hilang');
        Alas::tolak(401, 'salah', static fn() => $masuk($a));
    },
    'akses cabang yang dicabut langsung berlaku' => static function (Alas $a) use ($masuk): void {
        $h = $masuk($a, 'manajer');
        $s = $a->pakai(Akses::class);
        Alas::sama($a->id['BRT'], $s->pindahCabang($h['kunci'], Alas::isi(['cabang_id' => $a->id['BRT']]))['cabang'], 'pindah cabang');
        Alas::sama($a->id['BRT'], $s->dariSesi($h['kunci'], '')?->cabang, 'diingat sesinya');
        $a->db->jalankan('DELETE FROM pengguna_cabang WHERE cabang_id = ?', [$a->id['BRT']]);
        Alas::sama(null, $s->dariSesi($h['kunci'], ''), 'sesi di cabang itu tidak berlaku lagi');
        $a->sebagai('kasir1');
        Alas::tolak(403, 'tidak punya akses', static fn() => $s->pindahCabang('x', Alas::isi(['cabang_id' => $a->id['BRT']])));
    },
    'ganti sandi mengeluarkan perangkat lain' => static function (Alas $a) use ($masuk): void {
        [$ini, $lain] = [$masuk($a)['kunci'], $masuk($a)['kunci']];
        $s = $a->pakai(Akses::class);
        Alas::tolak(400, 'lama salah', static fn() => $s->gantiSandi(Alas::isi(['lama' => 'x', 'baru' => 'sandi-baru-1']), $ini));
        Alas::tolak(400, '8 sampai 72', static fn() => $s->gantiSandi(Alas::isi(['lama' => Alas::SANDI, 'baru' => 'pendek']), $ini));
        $s->gantiSandi(Alas::isi(['lama' => Alas::SANDI, 'baru' => 'sandi-baru-1']), $ini);
        Alas::sama([true, false], [$s->dariSesi($ini, '') !== null, $s->dariSesi($lain, '') !== null], 'hanya perangkat ini yang tetap masuk');
        Alas::tolak(401, 'salah', static fn() => $masuk($a));
        $masuk($a, 'kasir1', 'sandi-baru-1');
    },
    'selalu ada yang bisa mengatur pengguna' => static function (Alas $a): void {
        $p = $a->sebagai('pemilik');
        $s = $a->pakai(Akses::class);
        $g = $a->db->baris('SELECT id, nama, nama_masuk, peran_id FROM pengguna WHERE id = ?', [$p->id]) + ['cabang' => $p->cabangBoleh];
        $kasir = $a->db->nilai("SELECT id FROM peran WHERE kode = 'kasir'");
        $di = static function (callable $kerja) use ($a): void { // uji ini memeriksa keadaan sesudah ditolak, jadi yang ditolak dibatalkan dulu
            $a->db->jalankan('SAVEPOINT coba');
            Alas::tolak(409, 'paling sedikit satu pengguna aktif', $kerja);
            $a->db->jalankan('ROLLBACK TO SAVEPOINT coba');
        };
        $di(static fn() => $s->simpanPengguna($p->id, Alas::isi(['aktif' => false] + $g)));
        $di(static fn() => $s->simpanPengguna($p->id, Alas::isi(['peran_id' => $kasir] + $g)));
        $di(static fn() => $s->simpanPeran($g['peran_id'], Alas::isi(['nama' => 'Pemilik', 'izin' => [1, 2]])));
        $s->simpanPengguna(null, Alas::isi(['nama' => 'Kedua', 'nama_masuk' => 'kedua', 'sandi' => Alas::SANDI] + $g));
        $s->simpanPengguna($p->id, Alas::isi(['aktif' => false] + $g));
        Alas::tolak(409, 'sudah dipakai', static fn() => $s->simpanPengguna(null, Alas::isi(['nama_masuk' => 'kasir1', 'sandi' => Alas::SANDI] + $g)));
        Alas::tolak(400, 'huruf kecil', static fn() => $s->simpanPengguna(null, Alas::isi(['nama_masuk' => 'a b', 'sandi' => Alas::SANDI] + $g)));
    },
    'peran bawaan dan yang masih dipakai tidak bisa dihapus' => static function (Alas $a): void {
        $a->sebagai('pemilik');
        $s = $a->pakai(Akses::class);
        $id = $s->simpanPeran(null, Alas::isi(['nama' => 'Magang', 'izin' => [1]]));
        Alas::tolak(409, 'bawaan', static fn() => $s->hapusPeran($a->db->nilai("SELECT id FROM peran WHERE kode = 'kasir'")));
        $a->db->jalankan("UPDATE pengguna SET peran_id = ? WHERE nama_masuk = 'kasir1'", [$id]);
        Alas::tolak(409, 'dipakai 1 pengguna', static fn() => $s->hapusPeran($id));
        $a->db->jalankan("UPDATE pengguna SET peran_id = 1 WHERE nama_masuk = 'kasir1'");
        $s->hapusPeran($id);
    },
    'izin tiap peran' => static function (Alas $a): void {
        foreach (['kasir1' => ['kasir.jual', 'piutang.terima'], 'gudang' => ['stok.transfer', 'beli.terima'], 'akuntan' => ['laporan.uang', 'jurnal.catat', 'hutang.bayar'], 'manajer' => ['harga.ubah', 'stok.sahkan', 'laporan.uang']] as $siapa => $boleh) {
            $p = $a->sebagai($siapa);
            Alas::sama([], array_values(array_filter($boleh, static fn(string $i): bool => !$p->boleh($i))), "$siapa boleh");
        }
        foreach (['kasir1' => ['kasir.potongan', 'shift.lihat', 'produk.ubah', 'harga.ubah', 'stok.transfer', 'beli.lihat', 'laporan.jual', 'laporan.uang', 'pengguna.ubah', 'setelan.ubah'], 'gudang' => ['kasir.jual', 'harga.ubah', 'stok.sahkan', 'hutang.bayar', 'laporan.uang', 'pengguna.ubah'],
            'akuntan' => ['kasir.jual', 'produk.ubah', 'stok.transfer', 'pengguna.ubah'], 'manajer' => ['pengguna.ubah', 'setelan.ubah', 'jurnal.catat']] as $siapa => $tidak) {
            $p = $a->sebagai($siapa);
            Alas::sama([], array_values(array_filter($tidak, $p->boleh(...))), "$siapa tidak boleh");
        }
        Alas::sama(count(Akses::IZIN), count($a->sebagai('pemilik')->izin), 'pemilik punya semuanya');
    },
    'setiap alamat API menunjuk ke metode yang ada dan izin yang dikenal' => static function (): void {
        foreach (Rute::SEMUA as $r => [$izin, $kelas, $metode, $argumen]) {
            Alas::benar($izin === '' || isset(Akses::IZIN[$izin]), "$r memakai izin $izin");
            $m = new ReflectionMethod($kelas, $metode);
            $n = strlen($argumen);
            Alas::benar($m->isPublic() && $n >= $m->getNumberOfRequiredParameters() && $n <= $m->getNumberOfParameters(), "$r memberi $n argumen ke $metode");
            Alas::sama(str_contains($r, '#'), str_contains($argumen, 'i'), "$r dan ID-nya");
            Alas::benar(str_starts_with($r, 'GET ') || $izin !== '', "$r mengubah data tapi tidak meminta izin");
        }
    },
]];
