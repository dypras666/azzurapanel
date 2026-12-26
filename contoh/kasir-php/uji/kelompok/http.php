<?php
declare(strict_types=1);

use Kasir\Inti\Lingkungan;
use Kasir\Inti\Permintaan;
use Kasir\Layanan\Akses;
use Kasir\Rute;

/** @var ServerUji|null $server */
$server = null;
$pemasangan = [];
$buka = static function (string $siapa = '') use (&$server): Peramban {
    $p = new Peramban($server->alamat);
    return $siapa === '' ? $p : $p->masuk($siapa);
};

return [
    'kembalikan' => false,
    'siapkan' => static function (Alas $a) use (&$server, &$pemasangan, $buka): void {
        $server = new ServerUji(['KASIR_KUNCI_PASANG' => 'kunci-uji', 'KASIR_WAKTU' => '1', 'PROXY_DIPERCAYA' => '127.0.0.1']);
        register_shutdown_function($server->tutup(...));
        $p = $buka();
        $p->kuki['kasir_sesi'] = 'kuki-lama';
        $pemasangan = ['saya' => $p->minta('GET', 'saya'), 'awal' => $p->minta('GET', 'awal'), 'tanpa kunci' => $p->minta('POST', 'awal', Alas::PEMASANGAN), 'sandi pendek' => $p->minta('POST', 'awal', ['kunci' => 'kunci-uji', 'sandi' => 'x'] + Alas::PEMASANGAN),
            'betul' => $p->minta('POST', 'awal', ['kunci' => 'kunci-uji'] + Alas::PEMASANGAN), 'lagi' => $p->minta('POST', 'awal', ['kunci' => 'kunci-uji'] + Alas::PEMASANGAN), 'sesudahnya' => $p->minta('GET', 'saya')];
        $a->jam(date('Y-m-d H:i:s')); // servernya memakai jam sungguhan
        $a->isiToko();
    },
    'uji' => [
        'pemasangan pertama lewat browser' => static function () use (&$pemasangan): void {
            Alas::sama(['saya' => 503, 'awal' => 200, 'tanpa kunci' => 403, 'sandi pendek' => 400, 'betul' => 200, 'lagi' => 409, 'sesudahnya' => 200], array_map(static fn(array $x): int => $x[0], $pemasangan), 'status');
            Alas::sama(['terpasang' => false, 'perlu_kunci' => true], $pemasangan['awal'][1], 'sebelum dipasang');
            Alas::sama(['sandi', 'Pemilik'], [$pemasangan['sandi pendek'][1]['bidang'], $pemasangan['sesudahnya'][1]['nama']], 'bidang yang salah, dan langsung masuk sesudah memasang');
        },
        'kuki sesi' => static function (Alas $a) use ($buka): void {
            $p = $buka('kasir1');
            $k = $p->kepala('Set-Cookie');
            Alas::benar(str_contains($k, 'HttpOnly') && str_contains($k, 'SameSite=Strict') && !stripos($k, 'secure'), "kuki lewat http: $k");
            $p->minta('POST', 'masuk', ['nama' => 'kasir1', 'sandi' => Alas::SANDI], ['X-Forwarded-Proto' => 'https', 'CF-Connecting-IP' => '203.0.113.9']);
            Alas::benar(stripos($p->kepala('Set-Cookie'), 'secure') !== false, 'kuki lewat https: ' . $p->kepala('Set-Cookie'));
            Alas::sama('203.0.113.9', $a->db->nilai('SELECT ip FROM sesi ORDER BY dibuat DESC, ip DESC LIMIT 1'), 'alamat pengunjung dari proxy yang dipercaya');
            Alas::sama([200, 'Kasir1'], [($h = $p->minta('GET', 'saya'))[0], $h[1]['nama']], 'dikenali');
            Alas::sama([200, 401], [$p->minta('POST', 'keluar')[0], $p->minta('GET', 'saya')[0]], 'keluar');
            Alas::sama(401, $p->minta('POST', 'masuk', ['nama' => 'kasir1', 'sandi' => 'salah'])[0], 'sandi salah');
        },
        'permintaan yang salah bentuk' => static function (Alas $a) use (&$server, $buka): void {
            $p = $buka('pemilik');
            $json = ['Content-Type' => 'application/json'];
            $asal = $server->alamat;
            foreach ([
                [404, 'GET', 'tidak/ada', '', []], [404, 'DELETE', 'produk/1', '', $json], [404, 'GET', 'produk/999999999999999999', '', []], [404, 'GET', 'produk/1/2', '', []], [404, 'PATCH', 'produk/1', '{}', $json],
                [415, 'POST', 'kasir/hitung', '{}', []], [415, 'POST', 'kasir/hitung', 'a=1', ['Content-Type' => 'application/x-www-form-urlencoded']],
                [403, 'POST', 'kasir/hitung', '{}', $json + ['Origin' => 'https://situs-lain.example']], [403, 'POST', 'kasir/hitung', '{}', $json + ['Origin' => 'null']], [400, 'POST', 'kasir/hitung', '{}', $json + ['Origin' => $asal]],
                [400, 'POST', 'kasir/hitung', '{rusak', $json], [400, 'POST', 'kasir/hitung', '"teks"', $json], [400, 'POST', 'kasir/hitung', str_repeat('[', 50) . str_repeat(']', 50), $json], [413, 'POST', 'kasir/hitung', '"' . str_repeat('a', 2_000_010) . '"', $json],
                [400, 'POST', 'kasir/hitung', "{\"barang\":[{\"id\":1,\"jumlah\":1}],\"voucher\":\"\u{0}\"}", $json],
                [400, 'GET', 'kasir/cari?gudang_id=' . $a->id['T-PST'] . '&cari=%FF%FE', '', []], [200, 'GET', 'kasir/cari?gudang_id=' . $a->id['T-PST'] . '&cari[]=x', '', []], [400, 'GET', 'kasir/cari?gudang_id[]=1', '', []],
                [400, 'GET', 'laporan/penjualan?dari=2026-02-31', '', []], [400, 'GET', 'laporan/penjualan?kelompok=sandi', '', []], [200, 'GET', 'produk?hal=99999999999999999999', '', []], [200, 'GET', 'produk?hal=-3', '', []],
                [200, 'GET', 'produk?cari=' . rawurlencode("' OR 1=1 --"), '', []], [200, 'GET', 'produk?cari=' . rawurlencode('%_\\'), '', []],
            ] as [$harap, $metode, $jalur, $badan, $kepala]) {
                Alas::sama($harap, $p->ambil($metode, "/api/$jalur", $badan, $kepala)[0], "$metode $jalur " . substr($badan, 0, 30) . ' ' . json_encode($kepala) . ' ' . substr($p->mentah, 0, 200));
            }
            Alas::sama([], $p->minta('GET', 'produk?cari=' . rawurlencode("' OR 1=1 --"))[1]['baris'] ?? null, 'tanda kutip hanya teks biasa');
        },
        'halaman, berkas, dan alamat yang mencoba keluar folder' => static function () use ($buka): void {
            $p = $buka();
            [$status, $isi] = $p->ambil('GET', '/');
            Alas::sama([200, 'nosniff', 'DENY'], [$status, $p->kepala('X-Content-Type-Options'), $p->kepala('X-Frame-Options')], 'halaman utama');
            Alas::benar(str_contains($p->kepala('Content-Security-Policy'), "script-src 'self' 'sha256-") && str_contains($isi, 'type="importmap"'), 'CSP');
            preg_match('/src="([^"]+app\.js[^"]*)"/', $isi, $m);
            Alas::sama([200, true], [$p->ambil('GET', "/$m[1]")[0] === 200 ? 200 : $p->ambil('GET', $m[1])[0], str_contains($p->mentah, 'import')], 'skripnya');
            foreach (['/tidak/ada', '/../src/muat.php', '/%2e%2e/src/muat.php', '/..%2f..%2fsrc/muat.php', '/aset/../../src/muat.php', '/index.php/../../src/muat.php', '/..%5c..%5csrc%5cmuat.php', '/.env', '/src/muat.php', '/skema/001_akses.sql', '//etc/passwd', '/aset/', '/aset'] as $j) {
                $s = $p->ambil('GET', $j)[0];
                Alas::benar($s === 404 && !str_contains($p->mentah, '<?php') && !str_contains($p->mentah, 'CREATE TABLE'), "$j menjawab $s " . substr($p->mentah, 0, 80));
            }
        },
        'jualan dari masuk sampai laporan' => static function (Alas $a) use ($buka): void {
            $p = $buka('kasir1');
            $ok = static function (string $metode, string $jalur, mixed $isi = null) use (&$p): mixed {
                [$status, $h] = $p->minta($metode, $jalur, $isi);
                return $status === 200 ? $h : throw new UjiGagal("$metode $jalur: $status " . ($h['galat'] ?? ''));
            };
            Alas::sama(null, $ok('GET', 'shift/kini'), 'belum ada shift');
            $s = $ok('POST', 'shift/buka', ['mesin_id' => $a->id['PST1'], 'modal' => 100_000]);
            $b = $ok('GET', 'kasir/cari?cari=sabun&gudang_id=' . $s['gudang_id'])['barang'][0];
            Alas::sama([5_000, 40], [$b['harga'], $b['stok']], 'hasil pencarian');
            $isi = ['barang' => [['id' => $b['id'], 'jumlah' => 2], ['id' => $a->jual['kaos.m'], 'jumlah' => 1]]];
            $k = $ok('POST', 'kasir/hitung', $isi);
            Alas::sama(61_100, $k['total'], 'keranjang');
            $j = $ok('POST', 'penjualan', $isi + ['kunci' => Alas::kunci(), 'bayar' => [['metode' => 'tunai', 'jumlah' => 70_000]]]);
            Alas::sama([61_100, 8_900], [$j['total'], $j['kembali']], 'struk');
            Alas::sama(1, count($ok('GET', 'penjualan')['baris']), 'riwayat');
            $r = $ok('POST', "penjualan/$j[id]/retur", ['alasan' => 'sobek', 'barang' => [['rinci_id' => $j['barang'][1]['id'], 'jumlah' => 1, 'layak' => false]]]);
            Alas::sama(50_000, $r['retur'][0]['total'], 'retur');
            $t = $ok('POST', 'shift/tutup', ['uang_hitung' => 111_100]);
            Alas::sama([111_100, 111_100], [$t['uang_sistem'], $t['uang_hitung']], 'tutup laci');
            $p = $buka('akuntan');
            $l = $ok('GET', 'laporan/laba-rugi');
            Alas::sama([10_000, 6_000, 30_000], [$l['penjualan'], array_column($l['baris'], 'jumlah', 'kode')['5-1000'] * -1, array_column($l['baris'], 'jumlah', 'kode')['5-1200'] * -1], 'dua sabun terjual, satu kaos rusak');
            Alas::sama(true, $ok('GET', 'laporan/periksa')['beres'], 'pemeriksaan');
        },
        'setiap peran ditolak di luar izinnya, dan hanya di sana' => static function (Alas $a) use ($buka): void {
            foreach (['kasir1', 'gudang', 'akuntan', 'manajer', 'pemilik'] as $siapa) {
                $p = $buka($siapa);
                $orang = $a->sebagai($siapa);
                foreach (Rute::SEMUA as $r => [$izin]) {
                    [$metode, $jalur] = explode(' ', strtr($r, ['#' => '999999999']));
                    [$status, $h] = $p->minta($metode, $jalur);
                    Alas::sama($izin !== '' && !$orang->boleh($izin), $status === 403, "$siapa $r menjawab $status " . json_encode($h['galat'] ?? ''));
                    Alas::benar($status < 500, "$siapa $r menjawab $status");
                }
            }
            $p = $buka();
            foreach (array_keys(Rute::SEMUA) as $r) {
                [$metode, $jalur] = explode(' ', strtr($r, ['#' => '1']));
                Alas::sama(401, $p->minta($metode, $jalur)[0], "tanpa masuk $r");
            }
        },
        'angka di jawaban selalu bertipe angka' => static function (Alas $a) use ($buka): void {
            $a->jam(date('Y-m-d H:i:s'));
            foreach ([['kasir1', 'PST1'], ['kasir2', 'PST2'], ['kasir3', 'BRT1']] as [$k, $m]) {
                $a->bukaShift($k, $m);
            }
            (new Acak($a, 7))->jalan(150);
            $a->promo(['jenis' => 'persen', 'nilai' => 100, 'varian' => [$a->varian['kopi']], 'mulai' => date('Y-m-d'), 'selesai' => date('Y-m-d')]);
            $a->db->jalankan('UPDATE pelanggan SET telepon = ?', ['081200000000']);
            $p = $buka('pemilik');
            $id = static fn(string $t): int => $a->db->nilai("SELECT MAX(id) FROM $t");
            $contoh = ['kasir/varian/#' => $a->varian['kopi'], 'penjualan/#' => $id('penjualan'), 'shift/#' => $id('shift'), 'produk/#' => $a->produk['kopi'], 'produk/#/harga' => $a->produk['kopi'], 'stok/#' => $a->varian['kopi'], 'transfer/#' => $id('transfer'), 'opname/#' => $id('opname'),
                'pembelian/#' => $id('pembelian'), 'pelanggan/#' => $a->pelanggan['member'], 'promo/#' => $id('promo'), 'jurnal/#' => $id('jurnal')];
            $tambahan = ['kasir/cari' => 'gudang_id=' . $a->id['T-PST'], 'stok/#' => 'gudang_id=' . $a->id['T-PST'], 'stok' => 'gudang_id=' . $a->id['T-PST'], 'laporan/buku-besar' => 'akun_id=' . $a->db->nilai("SELECT id FROM akun WHERE kode = '1-1400'")];
            $periksa = static function (mixed $x, string $letak) use (&$periksa): void {
                if (is_array($x)) {
                    foreach ($x as $k => $v) {
                        $periksa($v, "$letak.$k");
                    }
                } elseif (is_string($x) && preg_match('/^-?\d+(\.\d+)?$/', $x) && !preg_match('/^sistem\.setelan\.|\.(kode|sku|barcode(\.\d+)?|telepon|faktur|rujukan|nilai_poin|[a-z_]*nama)$/', $letak)) {
                    throw new UjiGagal("$letak berisi teks \"$x\"");
                }
            };
            $n = 0;
            foreach (array_keys(Rute::SEMUA) as $r) {
                if (!str_starts_with($r, 'GET ')) {
                    continue;
                }
                $j = substr($r, 4);
                [$status, $h] = $p->minta('GET', strtr($j, ['#' => (string) ($contoh[$j] ?? '#')]) . (isset($tambahan[$j]) ? "?$tambahan[$j]" : ''));
                Alas::sama(200, $status, "$r " . json_encode($h['galat'] ?? ''));
                $periksa($h, $j);
                $n++;
            }
            Alas::benar($n > 40, "hanya $n alamat yang diperiksa");
            $a->cocok();
        },
        'galat di dalam aplikasi tidak membocorkan rinciannya' => static function (Alas $a) use (&$server, $buka): void {
            $p = $buka('pemilik');
            $a->db->jalankan('RENAME TABLE penjualan_tahan TO uji_x');
            Alas::sama(503, $p->minta('GET', 'kasir/tahan')[0], 'tabel yang belum ada berarti database belum diperbarui');
            $a->db->jalankan('CREATE VIEW penjualan_tahan AS SELECT * FROM uji_x'); // tampilan yang tabelnya hilang memberi galat yang tidak dikenal
            $a->db->jalankan('RENAME TABLE uji_x TO uji_y');
            [$status, $h] = $p->minta('GET', 'kasir/tahan');
            $a->db->jalankan('DROP VIEW penjualan_tahan');
            $a->db->jalankan('RENAME TABLE uji_y TO penjualan_tahan');
            Alas::sama([500, 1], [$status, preg_match('/^Ada kesalahan di dalam aplikasi\. Kode ([0-9a-f]{8}) ada di catatan server$/', $h['galat'], $m)], json_encode($h));
            Alas::benar(str_contains((string) file_get_contents($server->log), "kasir [$m[1]] GET /api/kasir/tahan"), 'kodenya ada di catatan server');
            Alas::sama(200, $p->minta('GET', 'kasir/tahan')[0], 'sesudah dibetulkan');
        },
        'lama pengerjaan hanya diberitahukan kalau diminta' => static function () use ($buka): void {
            $p = $buka('kasir1');
            $p->minta('GET', 'pilihan');
            Alas::benar(preg_match('/^total;dur=[\d.]+, db;dur=[\d.]+, kueri;dur=\d+$/', $p->kepala('Server-Timing')) === 1, $p->kepala('Server-Timing'));
            Alas::sama('no-store', $p->kepala('Cache-Control'), 'jawaban API tidak disimpan browser');
        },
        'database yang mati dijawab 503' => static function (): void {
            $s = new ServerUji(['DATABASE_URL' => 'mysql://root@127.0.0.1:1/kosong', 'KASIR_WAKTU' => '']);
            try {
                $p = new Peramban($s->alamat);
                Alas::sama([503, ['galat' => 'Database belum bisa dihubungi']], $p->minta('GET', 'sehat'), 'jawaban');
                Alas::sama('', $p->kepala('Server-Timing'), 'lama pengerjaan tidak dikirim');
                Alas::sama(200, $p->ambil('GET', '/')[0], 'halamannya tetap terbuka');
            } finally {
                $s->tutup();
            }
        },
        'alamat pengunjung dan folder pemasangan' => static function (): void {
            $baca = static function (array $s, string $proxy = ''): Permintaan {
                putenv("PROXY_DIPERCAYA=$proxy");
                $_SERVER = $s + ['REQUEST_METHOD' => 'GET', 'REMOTE_ADDR' => '10.88.0.1', 'HTTP_CF_CONNECTING_IP' => '203.0.113.7', 'SCRIPT_NAME' => '/index.php', 'REQUEST_URI' => '/api/saya?x=1'];
                return Permintaan::dariServer();
            };
            $asli = $_SERVER;
            Alas::sama('10.88.0.1', $baca([])->ip, 'tanpa proxy yang dipercaya');
            Alas::sama('203.0.113.7', $baca([], '192.0.2.1, 10.88.0.0/16')->ip, 'proxy di jaringan yang dipercaya');
            Alas::sama('198.51.100.1', $baca(['REMOTE_ADDR' => '198.51.100.1'], '10.88.0.0/16')->ip, 'proxy lain');
            Alas::sama('10.88.0.1', $baca(['HTTP_CF_CONNECTING_IP' => 'bukan-ip'], '10.88.0.0/16')->ip, 'alamat yang tidak sah');
            foreach ([['/index.php', '/api/saya', '', '/api/saya'], ['/kasir/public/index.php', '/kasir/public/api/saya', '/kasir/public', '/api/saya'], ['/kasir/public/index.php', '/kasir/api/saya', '/kasir', '/api/saya'], ['/kasir/public/index.php', '/kasir/', '/kasir', '/'], ['/kasir/index.php', '/kasir/api/penjualan/5', '/kasir', '/api/penjualan/5']] as [$skrip, $uri, $dasar, $jalur]) {
                $p = $baca(['SCRIPT_NAME' => $skrip, 'REQUEST_URI' => $uri]);
                Alas::sama([$dasar, $jalur], [$p->dasar, $p->jalur], "$skrip $uri");
            }
            $_SERVER = $asli;
            putenv('PROXY_DIPERCAYA');
            Alas::sama('bawaan', Lingkungan::ambil('KASIR_TIDAK_ADA', 'bawaan'), 'setelan yang tidak ada');
            Alas::benar(strlen(implode(',', array_keys(Akses::IZIN))) < 1024, 'daftar izin muat di GROUP_CONCAT');
        },
    ],
];
