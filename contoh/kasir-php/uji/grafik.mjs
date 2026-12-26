// Membuat grafik di uji/grafik/ dan halaman uji/hasil.md dari angka di uji/angka/. Jalankan: node uji/grafik.mjs
// Untuk menambah server pembanding, simpan hasil beban.mjs dan cpu.php dari server itu di uji/angka/, lalu jalankan lagi.
import { mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';

const SINI = new URL('./', import.meta.url), FOLDER = new URL('grafik/', SINI), LEBAR = 410, TEPI = 16, KANAN = LEBAR - TEPI;
const baca = (nama) => JSON.parse(readFileSync(new URL(`angka/${nama}`, SINI), 'utf8'));
const berkas = readdirSync(new URL('angka/', SINI)).filter((x) => x.endsWith('.json')).sort();
const { server: SERVER, sumber: SUMBER, kueri: KUERI, uji: UJI } = baca('keterangan.json');

// ---- angka ----

const tengah = (l) => { const u = l.filter((x) => x !== null).sort((a, b) => a - b), n = u.length >> 1; return u.length ? (u.length % 2 ? u[n] : (u[n - 1] + u[n]) / 2) : null; };
const beban = {}, cpu = {};
for (const f of berkas) {
  if (f.startsWith('beban-')) { const j = baca(f); (beban[j.nama] ??= []).push(j); }
  if (f.startsWith('cpu-')) { const j = baca(f); cpu[j.nama] = j; }
}
const nama = [...new Set([...Object.keys(SERVER), ...Object.keys(beban)])].filter((x) => beban[x]); // urutannya menentukan warna
const TAHAP = [...new Set(Object.values(beban).flat().flatMap((j) => j.tahap.map((t) => t.serentak)))].sort((x, y) => x - y);
/** Nilai tengah dari semua putaran, untuk satu server dan satu tahap. Kosong kalau tahap itu tidak diukur di sana. */
const nilai = (siapa, serentak, ambil) => tengah(beban[siapa].flatMap((j) => j.tahap.filter((t) => t.serentak === serentak).map(ambil)));
const KERJA = { pindai: 'Pindai barcode', cari: 'Cari barang', hitung: 'Hitung belanja', bayar: 'Bayar', riwayat: 'Riwayat struk', stok: 'Daftar stok', dasbor: 'Dasbor', laporan: 'Laporan 30 hari' };

// ---- gambar ----

rmSync(FOLDER, { recursive: true, force: true });
mkdirSync(FOLDER);
// Satu berkas untuk tampilan terang dan gelap. Warna menempel ke servernya, bukan ke urutan nilainya.
const GAYA = `<style>
text{font:13px system-ui,-apple-system,"Segoe UI",sans-serif;fill:#191919}
.judul{font-size:14px;font-weight:600}.angka{font-weight:600}.besar{font-size:28px;font-weight:600}.redup{fill:#666;font-size:12px}
.alas{fill:#fff;stroke:#e7e7e7}.kisi{stroke:#e7e7e7}.sumbu{stroke:#c2c2c2}.tunjuk{stroke:#949494;fill:none}
.w0{fill:#949494}.w1{fill:#257de0}.w2{fill:#f47230}.w3{fill:#00b894}.w4{fill:#f2a600}.w5{fill:#ee7fac}
.g{stroke-width:2;fill:none;stroke-linejoin:round;stroke-linecap:round}.g1{stroke:#257de0}.g2{stroke:#f47230}.g3{stroke:#00b894}.g4{stroke:#f2a600}.g5{stroke:#ee7fac}.titik{stroke:#fff;stroke-width:2}
@media(prefers-color-scheme:dark){text{fill:#efefef}.redup{fill:#9c9c9c}.alas{fill:#0d1117;stroke:#303030}.kisi{stroke:#303030}.sumbu{stroke:#474747}.tunjuk{stroke:#757575}
.w0{fill:#757575}.w1{fill:#338ced}.w2{fill:#e76624}.w3{fill:#00a888}.w4{fill:#d28e05}.w5{fill:#e24d8b}.g1{stroke:#338ced}.g2{stroke:#e76624}.g3{stroke:#00a888}.g4{stroke:#d28e05}.g5{stroke:#e24d8b}.titik{stroke:#0d1117}}
</style>`;
const angka = (n) => n === null ? '–' : new Intl.NumberFormat('id-ID', { maximumFractionDigits: Math.abs(n) >= 100 ? 0 : 1 }).format(n), b = (n) => Math.round(n * 10) / 10;
const teks = (x, y, isi, kelas = '', rata = '') => `<text x="${b(x)}" y="${b(y)}"${kelas && ` class="${kelas}"`}${rata && ` text-anchor="${rata}"`}>${isi}</text>`;
const daftar = {};
const kartu = (file, judul, satuan, tinggi, isi) => {
  daftar[file] = judul;
  writeFileSync(new URL(file + '.svg', FOLDER), `<svg xmlns="http://www.w3.org/2000/svg" width="${LEBAR}" height="${tinggi}" viewBox="0 0 ${LEBAR} ${tinggi}" role="img">
<title>${judul}</title>${GAYA}
<rect class="alas" x=".5" y=".5" width="${LEBAR - 1}" height="${tinggi - 1}" rx="8"/>
${teks(TEPI, 28, judul, 'judul')}${satuan && teks(KANAN, 28, satuan, 'redup', 'end')}
${isi}
</svg>
`);
};
const petunjuk = (isi) => `<title>${isi}</title>`;
// Batang mendatar dan tegak: siku di garis nol, ujungnya membulat.
const batang = (x, y, w, h, kelas, ket) => { w = Math.max(w, 1.5); const r = Math.min(4, w / 2, h / 2); return `<path class="${kelas}" d="M${x} ${b(y)}h${b(w - r)}a${b(r)} ${b(r)} 0 0 1 ${b(r)} ${b(r)}v${b(h - 2 * r)}a${b(r)} ${b(r)} 0 0 1 ${b(-r)} ${b(r)}h${b(r - w)}z">${petunjuk(ket)}</path>`; };
const tiang = (x, y0, w, h, kelas, ket) => { h = Math.max(h, 1.5); const r = Math.min(4, h / 2); return `<path class="${kelas}" d="M${b(x)} ${y0}v${b(r - h)}a${b(r)} ${b(r)} 0 0 1 ${b(r)} ${b(-r)}h${b(w - 2 * r)}a${b(r)} ${b(r)} 0 0 1 ${b(r)} ${b(r)}v${b(h - r)}z">${petunjuk(ket)}</path>`; };
/** Keterangan warna. Mengembalikan gambarnya dan garis bawahnya. */
const legenda = (seri, y = 50) => {
  let x = TEPI, isi = '';
  for (const s of seri) { const w = 18 + s.nama.length * 6.3 + 16; if (x + w > KANAN + 14 && x > TEPI) { x = TEPI; y += 19; } isi += `<circle class="${s.warna}" cx="${b(x + 5)}" cy="${y - 4}" r="5"/>` + teks(x + 16, y, s.nama, 'redup'); x += w; }
  return [isi, y];
};
const tik = (maks) => { const kasar = maks / 4, p = 10 ** Math.floor(Math.log10(kasar)), l = [1, 2, 2.5, 5, 10].map((x) => x * p).find((x) => x >= kasar); return Array.from({ length: Math.ceil(maks / l) + 1 }, (_, i) => i * l); };

/** Garis menurut jumlah kasir yang serentak. Tahap yang tidak diukur di satu server dilewati garisnya. */
function garis(file, judul, satuan, seri) {
  const [leg, bawah] = legenda(seri), t = tik(Math.max(...seri.flatMap((s) => s.nilai))), x0 = 52, x1 = KANAN - 46, y1 = bawah + 24, y0 = y1 + 140;
  const X = (i) => b(x0 + 10 + i * (x1 - x0 - 10) / (TAHAP.length - 1)), Y = (v) => b(y0 - v / t.at(-1) * (y0 - y1));
  let isi = leg + t.map((v) => teks(x0 - 8, Y(v) + 4, angka(v), 'redup', 'end') + `<path class="${v ? 'kisi' : 'sumbu'}" d="M${x0} ${Math.round(Y(v)) + .5}H${x1}"/>`).join('') + TAHAP.map((n, i) => teks(X(i), y0 + 18, n, 'redup', 'middle')).join('') + teks(b((x0 + x1) / 2), y0 + 36, 'kasir serentak', 'redup', 'middle');
  const ada = (s, f) => s.nilai.flatMap((v, i) => (v === null ? [] : [f(v, i)]));
  for (const [k, s] of seri.entries()) isi += `<path class="g g${k + 1}" d="M${ada(s, (v, i) => `${X(i)} ${Y(v)}`).join('L')}"/>` + ada(s, (v, i) => `<circle class="${s.warna} titik" cx="${X(i)}" cy="${Y(v)}" r="5">${petunjuk(`${s.nama}, ${TAHAP[i]} kasir: ${angka(v)} ${satuan}`)}</circle>`).join('');
  // Angka di ujung kanan. Yang berdempetan digeser dan diberi garis penunjuk.
  const ujung = seri.filter((s) => s.nilai.at(-1) !== null).map((s) => ({ v: s.nilai.at(-1), y: Y(s.nilai.at(-1)) })).sort((p, q) => q.y - p.y);
  let batas = Infinity;
  for (const u of ujung) { const y = Math.min(u.y, batas - 15); batas = y; isi += (Math.abs(y - u.y) > 2 ? `<path class="tunjuk" d="M${X(TAHAP.length - 1) + 7} ${u.y}L${x1 + 12} ${b(y)}"/>` : '') + teks(x1 + 14, y + 4.5, angka(u.v), 'angka'); }
  kartu(file, judul, satuan, y0 + 50, isi);
}
/** Batang berkelompok: satu kelompok untuk tiap baris, satu warna untuk tiap server. */
function kelompok(file, judul, satuan, seri, baris) {
  const [leg, bawah] = seri.length > 1 ? legenda(seri) : ['', 30], maks = Math.max(...baris.flatMap((x) => x[1])), lebar = KANAN - 48 - TEPI; let y = bawah + 14, isi = leg;
  for (const [ket, l] of baris) {
    isi += teks(TEPI, y + 12, ket); y += 19;
    for (const [i, v] of l.entries()) { if (v === null) continue; const w = v / maks * lebar; isi += batang(TEPI, y, w, 10, seri[i].warna, `${ket}, ${seri[i].nama}: ${angka(v)} ${satuan}`) + teks(TEPI + Math.max(w, 1.5) + 7, y + 9.5, angka(v), 'angka'); y += 14; }
    y += 9;
  }
  kartu(file, judul, satuan, y + 6, isi);
}
/** Tiang untuk satu server menurut jumlah kasir yang serentak. */
function kolom(file, judul, satuan, l, ket) {
  const y0 = 150, y1 = 62, maks = Math.max(...l), sel = (KANAN - TEPI) / l.length;
  kartu(file, judul, satuan, 190, l.map((v, i) => { const h = v / maks * (y0 - y1), x = TEPI + sel * i + sel / 2; return tiang(x - 12, y0, 24, h, 'w1', `${ket[i]} kasir: ${angka(v)} ${satuan}`) + teks(x, y0 - Math.max(h, 1.5) - 7, angka(v), 'angka', 'middle') + teks(x, y0 + 17, ket[i], 'redup', 'middle'); }).join('') + `<path class="sumbu" d="M${TEPI} ${y0 + .5}H${KANAN}"/>` + teks(LEBAR / 2, y0 + 33, 'kasir serentak', 'redup', 'middle'));
}
/** Satu ukuran untuk beberapa baris. */
function deretan(file, judul, satuan, baris) {
  const x0 = 150, lebar = KANAN - 36 - x0, maks = Math.max(...baris.map((x) => x[1])); let y = 44, isi = '';
  for (const [ket, v] of baris) { const w = v / maks * lebar; isi += teks(TEPI, y + 11, ket) + batang(x0, y, w, 14, 'w1', `${ket}: ${angka(v)} ${satuan}`) + teks(x0 + w + 7, y + 11.5, angka(v), 'angka'); y += 22; }
  kartu(file, judul, satuan, y + 8, isi + `<path class="sumbu" d="M${x0 - .5} 41V${y - 5}"/>`);
}
/** Angka tunggal, dua kolom. */
function ubin(file, judul, isi) {
  kartu(file, judul, '', 50 + Math.ceil(isi.length / 2) * 64, isi.map(([v, ket], i) => { const x = TEPI + (i % 2) * 192, y = 72 + (i >> 1) * 64; return teks(x, y, v, 'besar') + teks(x, y + 19, ket, 'redup'); }).join(''));
}

// ---- isi ----

const seri = nama.map((n, i) => ({ nama: n, warna: 'w' + (i + 1) }));
const menurut = (ambil) => seri.map((s) => ({ ...s, nilai: TAHAP.map((t) => nilai(s.nama, t, ambil)) }));
const laju = menurut((t) => t.per_detik), p50 = menurut((t) => t.p50), p95 = menurut((t) => t.p95), struk = menurut((t) => t.jual_per_menit);
garis('laju', 'Permintaan yang dilayani', 'per detik', laju);
garis('struk', 'Penjualan yang tersimpan', 'struk per menit', struk);
garis('median', 'Waktu jawab, median', 'ms', p50);
garis('p95', 'Waktu jawab, 95% tercepat', 'ms', p95);
const kerja = Object.entries(KERJA).map(([k, ket]) => [ket, seri.map((s) => nilai(s.nama, 1, (t) => t.jenis[k].p50))]);
kelompok('kerja', 'Tiap pekerjaan, satu kasir', 'ms', seri, kerja);
const bagi = [['PHP', (t) => t.server - t.db], ['Database', (t) => t.db], ['Server web dan jaringan', (t) => t.rata - t.server]].map(([ket, f]) => [ket, seri.map((s) => nilai(s.nama, 1, f))]);
kelompok('bagi', 'Waktunya habis di mana, satu kasir', 'ms', seri, bagi);
const seriCpu = Object.keys(cpu).sort((x, y) => nama.indexOf(x) - nama.indexOf(y)).map((n) => ({ nama: n, warna: 'w' + (nama.indexOf(n) + 1) }));
const cepat = Object.keys(cpu[seriCpu[0].nama].ms).map((k) => [k, seriCpu.map((s) => cpu[s.nama].ms[k])]);
kelompok('cpu', 'PHP saja, tanpa database', 'ms', seriCpu, cepat);

kolom('stb-cpu', 'CPU STB', '% dari empat inti', SUMBER.cpu, SUMBER.serentak);
kolom('stb-ram', 'RAM container kasir', 'MB', SUMBER.ram_mb, SUMBER.serentak);
kolom('stb-situs', 'Situs lain di STB yang sama', 'ms, waktu jawab', SUMBER.situs_ms, SUMBER.serentak);
kolom('stb-suhu', 'Suhu STB', '°C', SUMBER.suhu, SUMBER.serentak);

kelompok('kueri', 'Kueri sebelum dan sesudah dirapikan', 'ms, di STB', [{ nama: 'Sebelum', warna: 'w0' }, { nama: 'Sesudah', warna: 'w1' }], KUERI.map(([k, x, y]) => [k, [x, y]]));

const semua = Object.values(beban).flat(), dikirim = semua.flatMap((j) => j.tahap).reduce((n, t) => n + t.n + t.gagal, 0), gagal = semua.flatMap((j) => j.tahap).reduce((n, t) => n + t.gagal, 0), jual = semua.reduce((n, j) => n + j.jual.dijawab, 0), tercatat = semua.reduce((n, j) => n + j.jual.tercatat, 0);
const jumlah = Object.values(UJI.kelompok).reduce((n, x) => n + x, 0), bulat = (n) => new Intl.NumberFormat('id-ID').format(n);
ubin('lulus', 'Hasil', [...UJI.lulus.map(([ket, n]) => [`${n} / ${jumlah}`, `uji lulus, ${ket}`]), [`${bulat(gagal)} / ${bulat(dikirim)}`, 'permintaan gagal'], [`${bulat(tercatat)} / ${bulat(jual)}`, 'penjualan tercatat'], [`${semua.filter((j) => j.periksa.beres).length} / ${semua.length}`, 'putaran, data tetap cocok'], [String(UJI.pemeriksaan), 'pencocokan data tiap putaran']]);
deretan('uji', 'Uji otomatis', 'jumlah uji', Object.entries(UJI.kelompok).sort((x, y) => y[1] - x[1]));

// ---- halaman ----

const gambar = (...l) => `<p>\n${l.map((f) => `<img src="grafik/${f}.svg" alt="${daftar[f]}" width="${LEBAR}">`).join('\n')}\n</p>\n`;
const tabel = (kepala, baris) => `| ${kepala.join(' | ')} |\n|${kepala.map((_, i) => (i ? '---:' : '---')).join('|')}|\n${baris.map((x) => `| ${x.map((v) => (typeof v === 'number' || v === null ? angka(v) : v)).join(' | ')} |`).join('\n')}\n`;
const lipat = (judul, ...isi) => `<details>\n<summary>${judul}</summary>\n\n${isi.join('\n')}\n</details>\n`;
const perTahap = (judul, l) => tabel([judul, ...TAHAP.map(String)], l.map((s) => [s.nama, ...s.nilai]));
writeFileSync(new URL('hasil.md', SINI), `# Hasil uji kasir-php

${tabel(['', ...nama], Object.keys(SERVER[nama[0]]).map((k) => [k, ...nama.map((n) => SERVER[n]?.[k] ?? '')])).replaceAll('---:', '---')}
## ${new Intl.ListFormat('id').format(new Set(nama.map((n) => n.split(',')[0])))}

${gambar('laju', 'struk', 'median', 'p95', 'kerja', 'cpu', 'bagi')}
Beda container dan azzuraphp di STB: [hasil ukur azzuraphp](https://github.com/dypras666/azzuraphp/blob/main/uji/hasil.md)

${lipat('Tabel angka', perTahap('Permintaan per detik, menurut kasir serentak', laju), perTahap('Struk per menit', struk), perTahap('Waktu jawab, median (ms)', p50), perTahap('Waktu jawab, p95 (ms)', p95), tabel(['Satu kasir, median (ms)', ...nama], kerja.map(([k, l]) => [k, ...l])), tabel(['Satu kasir, rata-rata (ms)', ...nama], bagi.map(([k, l]) => [k, ...l])), tabel(['PHP saja (ms)', ...seriCpu.map((s) => s.nama)], cepat.map(([k, l]) => [k, ...l])))}
## STB saat dibebani, dengan container

${gambar('stb-cpu', 'stb-ram', 'stb-situs', 'stb-suhu')}
${lipat('Tabel angka', tabel(['Kasir serentak', ...SUMBER.serentak.map(String)], [['CPU (% dari empat inti)', ...SUMBER.cpu], ['CPU container kasir (% satu inti)', ...SUMBER.cpu_wadah], ['CPU MariaDB (% satu inti)', ...SUMBER.cpu_mariadb], ['RAM container kasir (MB)', ...SUMBER.ram_mb], ['RAM STB yang masih kosong (MB)', ...SUMBER.sisa_mb], ['Waktu jawab situs lain (ms)', ...SUMBER.situs_ms], ['Suhu tertinggi (°C)', ...SUMBER.suhu]]))}
## Kueri

${gambar('kueri')}
${lipat('Tabel angka', tabel(['Di STB (ms)', 'Sebelum', 'Sesudah'], KUERI))}
## Uji otomatis

${gambar('lulus', 'uji')}
${lipat('Tabel angka', tabel(['Kelompok', 'Jumlah uji'], [...Object.entries(UJI.kelompok), ['Semua', jumlah]]), tabel(['Server', 'Putaran', 'Permintaan', 'Gagal', 'Penjualan', 'Tercatat'], nama.map((n) => [n, beban[n].length, beban[n].flatMap((j) => j.tahap).reduce((a, t) => a + t.n + t.gagal, 0), beban[n].flatMap((j) => j.tahap).reduce((a, t) => a + t.gagal, 0), beban[n].reduce((a, j) => a + j.jual.dijawab, 0), beban[n].reduce((a, j) => a + j.jual.tercatat, 0)])))}
`.replace(/\n{3,}/g, '\n\n').trimEnd() + '\n');
console.log(`${Object.keys(daftar).length} grafik dan hasil.md dibuat dari ${semua.length} putaran di ${nama.length} server`);
