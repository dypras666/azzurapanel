// Memperbarui daftar paket PHP yang dipasang panel (pasang/php.json): versi terbaru tiap seri beserta sidik jarinya.
// Pakai: node alat/patok-php.mjs     Setelah itu coba di STB, lalu ikutkan ke rilis panel berikutnya.
//
// Paketnya dari https://pkg.henderkes.com, repositori yang dipakai FrankenPHP di petunjuk pasangnya. Tanda tangan
// indeksnya dicocokkan dengan kunci di bawah, jadi butuh gpg (ikut terpasang bersama Git untuk Windows).
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

// Seri yang dibawa panel, dan sidik jari kunci repositorinya. Tiap seri punya kunci sendiri.
const SERI = {
  8.3: '1C26297F923249FF55BB232AB69B33CCB6897927',
  8.4: '84C55642FCEBE5C81B8ECAF984A79E3970A7B254',
};
const EKSTENSI = ['apcu', 'bcmath', 'curl', 'fileinfo', 'ftp', 'gd', 'gettext', 'gmp', 'igbinary', 'intl', 'msgpack', 'mysqli', 'mysqlnd', 'pdo', 'pdo-mysql', 'pdo-sqlite', 'redis', 'soap', 'sqlite3', 'zip'];

const banding = (a, b) => a.localeCompare(b, undefined, { numeric: true });
const ambil = async (alamat) => {
  const j = await fetch(alamat);
  if (!j.ok) throw new Error(`${alamat} menjawab kode ${j.status}`);
  return Buffer.from(await j.arrayBuffer());
};

// indeks mengembalikan daftar paket yang tanda tangannya sudah dicocokkan.
async function indeks(akar, kunci) {
  const d = mkdtempSync(join(tmpdir(), 'patok-php-'));
  try {
    writeFileSync(join(d, 'kunci'), await ambil(`${akar}repository.key`));
    writeFileSync(join(d, 'InRelease'), await ambil(`${akar}dists/php-zts/InRelease`));
    const gpg = (...arg) => execFileSync('gpg', ['--homedir', '.', '--batch', '--no-tty', ...arg], { cwd: d, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] });
    gpg('--import', 'kunci');
    const status = gpg('--status-fd', '1', '--output', 'isi', '--decrypt', 'InRelease');
    if (!status.split('\n').some((b) => b.includes(' VALIDSIG ') && b.includes(kunci))) throw new Error('tanda tangan indeksnya bukan dari kunci yang dikenal');
    const isi = readFileSync(join(d, 'isi'), 'utf8');
    const nama = 'main/binary-arm64/Packages';
    const cap = isi.slice(isi.indexOf('SHA256:')).split('\n').map((b) => b.trim().split(/\s+/)).find((k) => k[2] === nama)?.[0];
    const paket = await ambil(`${akar}dists/php-zts/${nama}`);
    if (createHash('sha256').update(paket).digest('hex') !== cap) throw new Error('daftar paketnya tidak cocok dengan indeks yang ditandatangani');
    return paket.toString();
  } finally {
    rmSync(d, { recursive: true, force: true });
  }
}

// lengkap mencari semua paket yang dibutuhkan, termasuk pustaka yang dibutuhkan pustaka lain.
function lengkap(daftar, minta) {
  const per = {}, beri = {}, hasil = new Map();
  for (const blok of daftar.split(/\n\n+/)) {
    const f = Object.fromEntries(blok.split('\n').map((b) => b.match(/^([A-Za-z0-9-]+): (.*)$/)).filter(Boolean).map((m) => [m[1], m[2]]));
    if (f.Package && !f.Package.endsWith('-debuginfo')) (per[f.Package] ??= []).push(f);
  }
  for (const n in per) {
    per[n].sort((a, b) => banding(b.Version, a.Version));
    for (const p of (per[n][0].Provides ?? '').split(/,\s*/)) if (p) (beri[p.split(' ')[0]] ??= []).push(n);
  }
  const tambah = (nama, wajib) => {
    const n = per[nama] ? nama : beri[nama]?.sort()[0];
    if (!n) {
      if (wajib) throw new Error(`paket ${nama} tidak ada`);
      return; // libc6 dan sejenisnya, milik sistem
    }
    if (hasil.has(n)) return;
    hasil.set(n, per[n][0]);
    for (const d of (per[n][0].Depends ?? '').split(/,\s*/)) if (d) tambah(d.split('|')[0].trim().split(/[ (]/)[0], false);
  };
  minta.forEach((n) => tambah(n, true));
  return [...hasil.values()];
}

const arm64 = {};
for (const [s, kunci] of Object.entries(SERI)) {
  const akar = `https://pkg.henderkes.com/api/packages/${s.replace('.', '')}/debian/`;
  const paket = lengkap(await indeks(akar, kunci), ['php-zts-fpm', 'php-zts-cli', ...EKSTENSI.map((e) => `php-zts-${e}`)]);
  const folder = 'pool/php-zts/main/';
  arm64[s] = {
    versi: paket[0].Version.split('-')[0],
    alamat: akar + folder,
    paket: paket.map((f) => {
      if (!f.Filename.startsWith(folder)) throw new Error(`letak ${f.Package} tidak dikenal: ${f.Filename}`);
      return { nama: f.Filename.slice(folder.length), ukuran: +f.Size, sha256: f.SHA256 };
    }),
  };
  console.log(`PHP ${arm64[s].versi}: ${paket.length} paket, ${(paket.reduce((n, f) => n + +f.Size, 0) / 1048576).toFixed(1)} MB`);
}

// Satu baris satu paket, supaya perubahannya mudah dibaca di riwayat git.
const baris = Object.entries(arm64).map(([s, r]) => `    ${JSON.stringify(s)}: {\n      "versi": ${JSON.stringify(r.versi)},\n      "alamat": ${JSON.stringify(r.alamat)},\n      "paket": [\n${r.paket.map((x) => '        ' + JSON.stringify(x)).join(',\n')}\n      ]\n    }`);
writeFileSync(new URL('../pasang/php.json', import.meta.url), `{\n  "arm64": {\n${baris.join(',\n')}\n  }\n}\n`);
