// Uji beban: beberapa kasir berjualan bersamaan. Urutan kerjanya selalu sama di server mana pun, jadi hasilnya bisa dibandingkan.
//   KASIR_SANDI=... node uji/beban.mjs http://127.0.0.1:8080 --data-contoh --nama "Server A" --simpan hasil/server-a.json
// Pilihan lain: --tahap 1,5,10,25,50   --detik 8 (atau satu angka untuk tiap tahap: 8,5,4,3,3)   --pemilik pemilik   --kasir kasir1,kasir2
// Skrip ini menambah stok, membuka shift, dan mencatat ratusan penjualan. Jalankan hanya di database contoh (alat/isi.php).
import http from 'node:http';
import https from 'node:https';
import { mkdirSync, writeFileSync } from 'node:fs';
import { dirname } from 'node:path';

const pilih = { nama: 'server', tahap: '1,5,10,25,50', detik: '8', pemilik: 'pemilik', kasir: 'kasir1,kasir2,kasir3,kasir4,kasir5,kasir6' };
let alamat = '';
for (let i = 2; i < process.argv.length; i++) {
  const a = process.argv[i];
  if (a === '--data-contoh') pilih.contoh = true;
  else if (a.startsWith('--')) pilih[a.slice(2)] = process.argv[++i];
  else alamat = a.replace(/\/$/, '');
}
const berhenti = (pesan) => {
  console.error(pesan);
  process.exit(1);
};
if (!alamat || !pilih.contoh || !process.env.KASIR_SANDI) berhenti('Pakai: KASIR_SANDI=... node uji/beban.mjs <alamat> --data-contoh\n--data-contoh berarti kamu tahu datanya akan diubah. Jangan dipakai di toko sungguhan.');

// Persen tiap pekerjaan. Kira-kira seperti toko sungguhan: beberapa kali pindai dan hitung untuk satu kali bayar, sesekali atasan melihat laporan.
const KERJA = { pindai: 35, hitung: 30, cari: 10, bayar: 15, riwayat: 3, stok: 3, dasbor: 2, laporan: 2 };
const TAHAP = pilih.tahap.split(',').map(Number);
const DETIK = pilih.detik.split(',').map(Number);
const dasar = new URL(alamat);
const modul = dasar.protocol === 'https:' ? https : http;
let agen = new modul.Agent({ keepAlive: true, maxSockets: 50 });

/** Bilangan acak yang urutannya selalu sama untuk benih yang sama. */
const acakan = (benih) => () => {
  benih = (benih + 0x6d2b79f5) | 0;
  let t = Math.imul(benih ^ (benih >>> 15), 1 | benih);
  t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
  return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
};

const kirim = (metode, jalur, kuki, isi, ulang = true) => new Promise((beres, gagal) => {
  const badan = isi === undefined ? null : JSON.stringify(isi);
  const r = modul.request({ hostname: dasar.hostname, port: dasar.port, path: `${dasar.pathname.replace(/\/$/, '')}/api/${jalur}`, method: metode, agent: agen, timeout: 60_000,
    headers: { ...(kuki && { Cookie: kuki }), ...(badan !== null && { 'Content-Type': 'application/json', 'Content-Length': Buffer.byteLength(badan) }) } }, (j) => {
    const potong = [];
    j.on('data', (x) => potong.push(x));
    j.on('error', gagal);
    j.on('end', () => {
      const teks = Buffer.concat(potong).toString();
      let data;
      try { data = JSON.parse(teks); } catch { data = { galat: `Bukan JSON: ${teks.slice(0, 120)}` }; }
      const waktu = Object.fromEntries((j.headers['server-timing'] ?? '').split(', ').map((x) => x.split(';dur=')).filter((x) => x.length === 2).map(([k, v]) => [k, +v]));
      beres({ status: j.statusCode, data, waktu, kuki: j.headers['set-cookie']?.[0].split(';')[0], ukuran: teks.length });
    });
  });
  r.on('timeout', () => r.destroy(new Error('lebih dari 60 detik')));
  // Sambungan lama yang baru saja ditutup server boleh dicoba sekali lagi. Penjualan aman diulang karena punya kunci.
  r.on('error', (e) => (ulang && r.reusedSocket && e.code === 'ECONNRESET' ? kirim(metode, jalur, kuki, isi, false).then(beres, gagal) : gagal(e)));
  r.end(badan);
});
const minta = async (metode, jalur, kuki, isi) => {
  const j = await kirim(metode, jalur, kuki, isi).catch((e) => berhenti(`${metode} ${jalur}: ${e.message}`));
  if (j.status >= 400) berhenti(`${metode} ${jalur} dijawab ${j.status}: ${j.data.galat}`);
  return j;
};
const masuk = async (nama) => {
  const j = await minta('POST', 'masuk', undefined, { nama, sandi: process.env.KASIR_SANDI });
  return { kuki: j.kuki, saya: j.data };
};

// ---- persiapan: barang yang dijual, stok yang cukup, dan shift yang terbuka ----
const pemilik = await masuk(pilih.pemilik);
const kategori = (await minta('GET', 'pilihan', pemilik.kuki)).data.kategori.filter((k) => k.produk > 0);
const pemasok = (await minta('GET', 'pemasok', pemilik.kuki)).data[0];
const pelanggan = (await minta('GET', 'pelanggan', pemilik.kuki)).data.baris.map((x) => x.id);
const barcode = [];
for (const p of (await minta('GET', 'produk', pemilik.kuki)).data.baris) {
  for (const v of (await minta('GET', `produk/${p.id}`, pemilik.kuki)).data.varian) barcode.push(...v.satuan.flatMap((x) => x.barcode));
}
const toko = {};
for (const c of pemilik.saya.daftar_cabang) {
  await minta('POST', 'saya/cabang', pemilik.kuki, { cabang_id: c.id });
  const gudang = (await minta('GET', 'shift/mesin', pemilik.kuki)).data.length ? (await minta('GET', 'gudang', pemilik.kuki)).data.find((g) => g.cabang_id === c.id && g.jenis === 'toko') : null;
  if (!gudang) continue;
  const barang = [];
  for (const k of kategori) {
    const d = (await minta('GET', `kasir/cari?gudang_id=${gudang.id}&kategori_id=${k.id}`, pemilik.kuki)).data.barang;
    barang.push(...d.filter((b) => b.jenis === 'barang' && b.harga > 0).slice(0, 5));
  }
  const { id } = (await minta('POST', 'pembelian', pemilik.kuki, { pemasok_id: pemasok.id, gudang_id: gudang.id, pesan: true, barang: barang.map((b) => ({ id: b.id, jumlah: 50_000, harga: Math.round(b.harga * 0.7) })) })).data;
  const rinci = (await minta('GET', `pembelian/${id}`, pemilik.kuki)).data.barang;
  const lusa = new Date(Date.now() + 400 * 864e5).toISOString().slice(0, 10);
  await minta('POST', `pembelian/${id}/terima`, pemilik.kuki, { barang: rinci.map((r) => ({ rinci_id: r.id, jumlah: r.jumlah, kedaluwarsa: lusa })) });
  toko[c.id] = { gudang: gudang.id, barang, kata: [...new Set(barang.map((b) => b.nama.split(' ')[0].toLowerCase()))] };
}
const kasir = [];
for (const nama of pilih.kasir.split(',')) {
  const k = await masuk(nama);
  let shift = (await minta('GET', 'shift/kini', k.kuki)).data;
  if (!shift) {
    const mesin = (await minta('GET', 'shift/mesin', k.kuki)).data.find((m) => m.dipakai === null) ?? berhenti(`Tidak ada mesin kasir yang kosong untuk ${nama}`);
    await minta('POST', 'shift/buka', k.kuki, { mesin_id: mesin.id, modal: 300_000 });
    shift = (await minta('GET', 'shift/kini', k.kuki)).data;
  }
  kasir.push({ ...k, toko: toko[k.saya.cabang], cabang: k.saya.cabang });
}
const jumlahJual = async () => {
  let n = 0;
  for (const c of new Set(kasir.map((k) => k.cabang))) {
    await minta('POST', 'saya/cabang', pemilik.kuki, { cabang_id: c });
    n += (await minta('GET', 'penjualan', pemilik.kuki)).data.jumlah;
  }
  return n;
};
const tigaPuluhHari = new Date(Date.now() - 30 * 864e5).toISOString().slice(0, 10);
const uuid = (r) => 'xxxxxxxx-xxxx-4xxx-8xxx-xxxxxxxxxxxx'.replace(/x/g, () => Math.floor(r() * 16).toString(16));
const PUTARAN = Date.now(); // supaya kunci penjualan tidak sama dengan uji sebelumnya

/** Satu permintaan yang dipilih acak menurut KERJA. */
const susun = (r, k) => {
  let sisa = r() * 100;
  const jenis = Object.keys(KERJA).find((x) => (sisa -= KERJA[x]) < 0);
  const satu = (l) => l[Math.floor(r() * l.length)];
  const belanja = () => ({ barang: [...new Set(Array.from({ length: 1 + Math.floor(r() * 6) }, () => satu(k.toko.barang).id))].map((id) => ({ id, jumlah: 1 + Math.floor(r() * 3) })), ...(r() < 0.2 && pelanggan.length && { pelanggan_id: satu(pelanggan) }) });
  switch (jenis) {
    case 'pindai': return [jenis, 'GET', `kasir/cari?gudang_id=${k.toko.gudang}&cari=${encodeURIComponent(satu(barcode))}`, k.kuki];
    case 'cari': return [jenis, 'GET', `kasir/cari?gudang_id=${k.toko.gudang}&cari=${encodeURIComponent(r() < 0.3 ? '' : satu(k.toko.kata))}`, k.kuki]; // yang kosong adalah layar awal kasir
    case 'hitung': return [jenis, 'POST', 'kasir/hitung', k.kuki, belanja()];
    case 'bayar': return [jenis, 'POST', 'penjualan', k.kuki, { ...belanja(), kunci: uuid(r), bayar: [{ metode: 'tunai', jumlah: 20_000_000 }] }];
    case 'riwayat': return [jenis, 'GET', 'penjualan', k.kuki];
    case 'stok': return [jenis, 'GET', `stok?gudang_id=${k.toko.gudang}&cari=${encodeURIComponent(satu(k.toko.kata))}`, pemilik.kuki];
    case 'dasbor': return [jenis, 'GET', 'dasbor', pemilik.kuki];
    default: return [jenis, 'GET', `laporan/penjualan?kelompok=hari&dari=${tigaPuluhHari}`, pemilik.kuki];
  }
};
const urut = (l) => [...l].sort((a, b) => a - b);
const persentil = (l, p) => (l.length ? +l[Math.min(l.length - 1, Math.ceil(l.length * p) - 1)].toFixed(1) : null);
const rata = (l) => (l.length ? +(l.reduce((a, b) => a + b, 0) / l.length).toFixed(1) : null);

const jalankan = async (serentak, detik, benih) => {
  agen.destroy();
  agen = new modul.Agent({ keepAlive: true, maxSockets: serentak });
  const catatan = [];
  const galat = {};
  const awal = performance.now();
  await Promise.all(Array.from({ length: serentak }, async (_, i) => {
    const r = acakan(PUTARAN + benih * 1000 + i);
    const urutan = acakan(benih * 1000 + i);
    while (performance.now() - awal < detik * 1000) {
      const [jenis, metode, jalur, kuki, isi] = susun(urutan, kasir[i % kasir.length]);
      if (isi?.kunci) isi.kunci = uuid(r);
      const t = performance.now();
      let j;
      try { j = await kirim(metode, jalur, kuki, isi); } catch (e) { j = { status: 0, data: { galat: e.message }, waktu: {} }; }
      const beres = j.status >= 200 && j.status < 300;
      if (!beres) galat[`${jenis} ${j.status} ${j.data.galat}`] = (galat[`${jenis} ${j.status} ${j.data.galat}`] ?? 0) + 1;
      catatan.push({ jenis, beres, ms: performance.now() - t, ...j.waktu, ukuran: j.ukuran });
    }
  }));
  const lama = (performance.now() - awal) / 1000;
  const ringkas = (l) => {
    const ms = urut(l.map((x) => x.ms));
    return { n: l.length, p50: persentil(ms, 0.5), p95: persentil(ms, 0.95), p99: persentil(ms, 0.99), rata: rata(ms), server: rata(l.map((x) => x.total ?? 0)), db: rata(l.map((x) => x.db ?? 0)), kueri: rata(l.map((x) => x.kueri ?? 0)) };
  };
  const beres = catatan.filter((x) => x.beres);
  return { serentak, detik: +lama.toFixed(2), kapan: new Date(Date.now() - lama * 1000).toISOString(), per_detik: +(beres.length / lama).toFixed(1), jual_per_menit: Math.round(beres.filter((x) => x.jenis === 'bayar').length / lama * 60), gagal: catatan.length - beres.length, galat,
    ...ringkas(beres), jenis: Object.fromEntries(Object.keys(KERJA).map((k) => [k, ringkas(beres.filter((x) => x.jenis === k))])) };
};

console.log(`${pilih.nama}: ${kasir.length} kasir, ${Object.values(toko).reduce((a, t) => a + t.barang.length, 0)} barang di ${Object.keys(toko).length} toko`);
await jalankan(Math.min(5, Math.max(...TAHAP)), 3, 99); // pemanasan, hasilnya tidak dipakai
const hasil = [];
const sebelum = await jumlahJual();
console.log('serentak  per detik  jual/menit  p50 ms  p95 ms  p99 ms  gagal');
for (const [i, n] of TAHAP.entries()) {
  const h = await jalankan(n, DETIK[i] ?? DETIK.at(-1), i + 1);
  hasil.push(h);
  console.log([String(n).padStart(8), String(h.per_detik).padStart(10), String(h.jual_per_menit).padStart(11), String(h.p50).padStart(7), String(h.p95).padStart(7), String(h.p99).padStart(7), String(h.gagal).padStart(6)].join(' '), h.gagal ? JSON.stringify(h.galat).slice(0, 300) : '');
}
const tercatat = (await jumlahJual()) - sebelum;
const jual = hasil.reduce((a, h) => a + h.jenis.bayar.n, 0);
const periksa = (await minta('GET', 'laporan/periksa', pemilik.kuki)).data;
console.log(`Penjualan dijawab berhasil ${jual}, tercatat di database ${tercatat}. Pemeriksaan data: ${periksa.beres ? 'semua cocok' : 'ADA YANG SALAH'} (${periksa.lama_ms} ms).`);
if (pilih.simpan) {
  mkdirSync(dirname(pilih.simpan), { recursive: true });
  writeFileSync(pilih.simpan, JSON.stringify({ nama: pilih.nama, kapan: new Date().toISOString(), kerja: KERJA, tahap: hasil, jual: { dijawab: jual, tercatat }, periksa: { beres: periksa.beres, lama_ms: periksa.lama_ms, salah: periksa.hasil.filter((x) => x.salah) } }, null, 1));
}
agen.destroy();
process.exitCode = periksa.beres && tercatat === jual && hasil.every((h) => h.gagal === 0) ? 0 : 1;
