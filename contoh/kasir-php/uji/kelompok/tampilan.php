<?php
declare(strict_types=1);

/*
 * Antarmuka ditulis tanpa langkah build, jadi tidak ada yang memberi tahu kalau sebuah modul memakai fungsi yang lupa diimpor.
 * Uji ini membaca berkasnya dan mencocokkan impor, ekspor, dan pemakaian.
 */

/** @return array<string, array{kode: string, ekspor: list<string>, impor: array<string, array{dari: string, asli: string}>}> */
$modul = static function (): array {
    $m = [];
    foreach (glob(dirname(__DIR__, 2) . '/public/aset/*.js') as $f) {
        $isi = (string) file_get_contents($f);
        preg_match_all('/^export (?:default )?(?:async )?(?:function|const|class) (\w+)/m', $isi, $ekspor);
        preg_match_all("/^import \{ ([^}]+) \} from '\.\/([\w.-]+)';$/m", $isi, $baris, PREG_SET_ORDER);
        $impor = [];
        foreach ($baris as [, $daftar, $dari]) {
            foreach (explode(', ', $daftar) as $x) {
                [$asli, $nama] = explode(' as ', $x) + [1 => $x];
                $impor[$nama] = ['dari' => $dari, 'asli' => $asli];
            }
        }
        // Komentar, teks, dan baris impor dibuang supaya yang tersisa hanya kode. Isi ${...} di dalam teks tetap ikut diperiksa.
        $kode = preg_replace(['/^import .*$/m', '#/\*.*?\*/#s', '#(?<![:\w\'"])//.*$#m', "/'(?:[^'\\\\\n]|\\\\.)*'/"], ['', '', '', "''"], $isi);
        $m[basename($f)] = ['kode' => $kode, 'ekspor' => $ekspor[1], 'impor' => $impor];
    }
    return $m;
};

$dipakai = static fn(string $nama, string $kode): bool => preg_match('/(?:(?<![\w$.])|(?<=\.\.\.))' . $nama . '(?![\w$])(?!\s*:)/', $kode) === 1;

return ['uji' => [
    'setiap impor ada di modul asalnya dan benar-benar dipakai' => static function () use ($modul, $dipakai): void {
        $salah = [];
        foreach ($m = $modul() as $f => $x) {
            foreach ($x['impor'] as $nama => ['dari' => $dari, 'asli' => $asli]) {
                in_array($asli, $m[$dari]['ekspor'] ?? [], true) || $salah[] = "$f mengimpor $asli yang tidak ada di $dari";
                $dipakai($nama, $x['kode']) || $salah[] = "$f mengimpor $nama tapi tidak memakainya";
            }
        }
        Alas::sama([], $salah, 'impor');
        Alas::benar(count($m) >= 14, 'semua modul terbaca');
    },
    'tidak ada modul yang memakai fungsi bersama tanpa mengimpornya' => static function () use ($modul, $dipakai): void {
        $m = $modul();
        $salah = [];
        foreach ($m as $f => $x) {
            foreach ($m['inti.js']['ekspor'] as $nama) {
                $sendiri = preg_match("/\b(?:const|let|function|class) $nama\b|[(,{ ]{$nama}[,)}] ?.*=>/", $x['kode']) === 1;
                $f === 'inti.js' || $sendiri || isset($x['impor'][$nama]) || !$dipakai($nama, $x['kode']) || $salah[] = "$f memakai $nama tanpa mengimpornya";
            }
        }
        Alas::sama([], $salah, 'pemakaian');
    },
    'alamat halaman yang dituju tautan memang ada' => static function () use ($modul): void {
        $m = $modul();
        preg_match_all('/^  (\w+): \[/m', $m['app.js']['kode'], $ada);
        $isi = implode("\n", array_map(static fn(string $f): string => (string) file_get_contents($f), glob(dirname(__DIR__, 2) . '/public/aset/*.js')));
        preg_match_all('~#/([a-z]+)~', $isi, $tuju);
        Alas::sama([], array_values(array_diff(array_unique($tuju[1]), $ada[1])), 'halaman tujuan');
    },
]];
