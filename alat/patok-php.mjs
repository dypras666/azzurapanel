// Memperbarui patokan PHP yang dipasang panel (pasang/php.json) ke satu rilis azzuraphp-mesin, beserta sidik jarinya.
// Pakai: node alat/patok-php.mjs [tag]     Tanpa tag, yang dipakai rilis terbaru. Setelah itu coba di STB, lalu ikutkan ke rilis
// panel berikutnya.
import { createHash } from 'node:crypto';
import { writeFileSync } from 'node:fs';

const REPO = 'dypras666/azzuraphp-mesin';
// Ekstensi yang bisa tidak dimuat, beserta ekstensi lain yang dibutuhkannya. Yang tidak ada di sini selalu dimuat. zip termasuk
// yang selalu dimuat: Composer membuka paketnya dengan itu, karena STB belum tentu punya unzip.
const EKSTENSI = {
  apcu: [], bcmath: [], curl: [], fileinfo: [], ftp: [], gd: [], gettext: [], gmp: [], igbinary: [], intl: [], msgpack: [], mysqli: ['mysqlnd'], mysqlnd: [],
  pdo: [], pdo_mysql: ['mysqlnd', 'pdo'], pdo_sqlite: ['pdo'], redis: ['igbinary', 'msgpack'], soap: [], sqlite3: [],
};

const ambil = async (alamat) => {
  const j = await fetch(alamat);
  if (!j.ok) throw new Error(`${alamat} menjawab kode ${j.status}`);
  return Buffer.from(await j.arrayBuffer());
};

const [tag] = process.argv.slice(2);
const rilis = JSON.parse(await ambil(`https://api.github.com/repos/${REPO}/releases/${tag ? 'tags/' + tag : 'latest'}`));
const arm64 = {};
for (const x of rilis.assets.sort((a, b) => (a.name < b.name ? -1 : 1))) {
  const versi = x.name.match(/^php-(\d+\.\d+\.\d+)-linux-arm64\.tar\.gz$/)?.[1];
  if (!versi) continue;
  const isi = await ambil(x.browser_download_url), sha256 = createHash('sha256').update(isi).digest('hex');
  if (x.digest !== 'sha256:' + sha256) throw new Error(`sidik jari ${x.name} tidak cocok dengan yang dicatat GitHub`);
  arm64[versi.replace(/\.\d+$/, '')] = { versi, alamat: x.browser_download_url, ukuran: isi.length, sha256, ekstensi: EKSTENSI };
  console.log(`PHP ${versi} dari ${rilis.tag_name}: ${(isi.length / 1048576).toFixed(1)} MB`);
}
if (!Object.keys(arm64).length) throw new Error(`rilis ${rilis.tag_name} tidak berisi PHP`);

// Satu baris satu ekstensi, supaya perubahannya mudah dibaca di riwayat git.
writeFileSync(new URL('../pasang/php.json', import.meta.url), JSON.stringify({ arm64 }, null, 2).replace(/\[\s+([^\]]*?)\s+\]/g, (_, l) => `[${l.replace(/\s+/g, ' ')}]`) + '\n');
