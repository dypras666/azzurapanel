// Uji beban untuk cbt-rust yang sedang jalan: N siswa masuk bersamaan, mengunduh soal lewat antrean, mengabari
// sekali, lalu mengirim jawaban lewat antrean. Hasil sebelumnya dihapus dulu, jadi jangan dipakai di ujian sungguhan.
//   SANDI_GURU=... node beban.mjs http://127.0.0.1:3000 100 150 200
// SEKALIGUS (bawaan 256) membatasi berapa permintaan yang berjalan bersamaan dari mesin penguji. Alamat boleh lebih
// dari satu, dipisah koma, untuk server yang sama lewat beberapa jalur; permintaan dibagi rata ke semuanya.
import http from 'node:http';
import { inflateSync } from 'node:zlib';

const daftarAlamat = (process.argv[2] || 'http://127.0.0.1:3000').split(',').map((x) => x.replace(/\/$/, ''));
let giliranAlamat = 0;
const tahap = process.argv.slice(3).map(Number).filter(Boolean);
const SEKALIGUS = Number(process.env.SEKALIGUS || 256);
const tidur = (ms) => new Promise((r) => setTimeout(r, ms));
const acak = () => [...crypto.getRandomValues(new Uint8Array(16))].map((b) => b.toString(16).padStart(2, '0')).join('');

let jalan = 0;
const tunggu = [];
let lama = [];
let putus = 0;
function panggil(url, cara, isi, token) {
  const badan = isi ? JSON.stringify(isi) : '';
  const kepala = { ...(token ? { Authorization: 'Bearer ' + token } : {}), ...(isi ? { 'Content-Type': 'application/json', 'Content-Length': Buffer.byteLength(badan) } : {}) };
  return new Promise((beres, gagal) => {
    const r = http.request(url, { method: cara, headers: kepala, agent: false, timeout: 60000 }, (j) => {
      const potong = [];
      j.on('data', (x) => potong.push(x));
      j.on('error', gagal);
      j.on('end', () => {
        let data = {};
        const mentah = Buffer.concat(potong);
        try { data = JSON.parse((j.headers['content-encoding'] === 'deflate' ? inflateSync(mentah) : mentah).toString()); } catch { /* bukan JSON */ }
        beres({ status: j.statusCode, data });
      });
    });
    r.on('timeout', () => r.destroy(new Error('terlalu lama')));
    r.on('error', gagal);
    r.end(badan);
  });
}
async function minta(cara, jalur, isi, token) {
  if (jalan >= SEKALIGUS) await new Promise((r) => tunggu.push(r));
  jalan++;
  try {
    for (let coba = 0; ; coba++) {
      const t = performance.now();
      try {
        const { status, data } = await panggil(daftarAlamat[giliranAlamat++ % daftarAlamat.length] + jalur, cara, isi, token);
        lama.push(performance.now() - t);
        return { status, data };
      } catch (e) {
        putus++;
        if (coba >= 5) return { status: 0, data: { galat: e.message } };
        await tidur(200 * (coba + 1));
      }
    }
  } finally {
    jalan--;
    tunggu.shift()?.();
  }
}
async function lewat(id, jenis, kerja) {
  for (let putar = 0; putar < 2000; putar++) {
    let t = (await minta('POST', '/api/antre', { peserta: id, jenis })).data;
    while (t.tiket && t.posisi !== 0) {
      await tidur(t.tunggu || 300);
      const k = await minta('GET', '/api/antre/' + t.tiket);
      if (k.status !== 200) break;
      t = k.data;
    }
    if (t.tiket && t.posisi === 0) {
      const j = await kerja(t.tiket);
      if (j.status === 200) return j;
    } else await tidur(300 + Math.random() * 400); // antrean penuh: coba lagi sebentar
  }
  return { status: 0, data: {} };
}

const pintu = await minta('POST', '/api/staf/masuk', { nama: 'admin', sandi: process.env.SANDI_GURU || '' });
const admin = pintu.data.token;
if (!admin) {
  console.log(`Tidak bisa masuk sebagai admin (${pintu.status || 'server tidak terjangkau'}: ${pintu.data.galat || ''}). Isi SANDI_GURU.`);
  process.exit(1);
}
const info = (await minta('GET', '/api/ujian')).data;
const urut = (a, p) => Math.round([...a].sort((x, y) => x - y)[Math.min(a.length - 1, Math.floor(a.length * p))] || 0);
console.log(`Ujian "${info.judul}", ${info.soal} soal. Paling banyak ${SEKALIGUS} permintaan sekaligus.`);
console.log('siswa | selesai | gagal | unduh semua (dtk) | kirim semua (dtk) | permintaan | per detik | median (md) | p95 (md) | sambungan diulang');
let gagalSemua = 0;
for (const n of tahap) {
  await minta('DELETE', '/api/staf/hasil', null, admin);
  lama = [];
  putus = 0;
  const siswa = Array.from({ length: n }, (_, i) => ({ id: acak(), nama: `Siswa Beban ${i + 1}`, nomor: String(10000 + i), kelas: (info.kelas || [])[i % (info.kelas?.length || 1)] || '' }));
  const awal = performance.now();
  await Promise.all(siswa.map(async (s) => {
    s.masuk = (await minta('POST', '/api/masuk', s)).status === 200;
    const p = await lewat(s.id, 'unduh', async (tiket) => {
      const j = await minta('GET', '/api/paket?tiket=' + tiket);
      await minta('DELETE', '/api/antre/' + tiket);
      return j;
    });
    s.paket = p.data;
  }));
  const unduh = (performance.now() - awal) / 1000;
  const tengah = performance.now();
  await Promise.all(siswa.map(async (s) => {
    if (!s.paket?.soal) return;
    await minta('POST', '/api/kabar', { peserta: s.id, langgar: 0, jawab: s.paket.soal.length });
    const jawaban = Object.fromEntries(s.paket.soal.map((_, i) => [i + 1, 0]));
    const j = await lewat(s.id, 'kirim', (tiket) => minta('POST', '/api/kirim', { peserta: s.id, tiket, versi: s.paket.versi, jawaban, mulai: Date.now() - 60000, selesai: Date.now() }));
    s.beres = j.data.terkirim === true;
  }));
  const kirim = (performance.now() - tengah) / 1000;
  const total = (performance.now() - awal) / 1000;
  const tercatat = (await minta('GET', '/api/staf/pantau', null, admin)).data.peserta.filter((p) => p.kirim).length;
  const gagal = n - tercatat;
  gagalSemua += gagal + (siswa.filter((s) => s.beres).length === tercatat ? 0 : 1);
  console.log([n, tercatat, gagal, unduh.toFixed(1), kirim.toFixed(1), lama.length, Math.round(lama.length / total), urut(lama, 0.5), urut(lama, 0.95), putus].join(' | '));
}
await minta('DELETE', '/api/staf/hasil', null, admin);
process.exitCode = gagalSemua ? 1 : 0;
