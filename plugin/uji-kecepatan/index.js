// Uji Kecepatan: mengukur jeda, unduh, dan unggah ke server Cloudflare.
// Dipakai sedikit aliran yang besar, karena banyak permintaan kecil akan mengukur CPU STB, bukan internetnya.
import { readFileSync, renameSync, writeFileSync } from 'node:fs';
import { connect } from 'node:net';
import { join } from 'node:path';

const ALAMAT = process.env.AZZURA_UJI_KECEPATAN || 'https://speed.cloudflare.com'; // diganti hanya untuk uji
const ALIRAN = 4;
const LAMA = 9000; // milidetik tiap arah
const PEMANASAN = 1500; // awal unduhan tidak dihitung, kecepatannya masih naik
const MB = 1e6;
const BATAS = { kecil: 25 * MB, sedang: 60 * MB, besar: 100 * MB }; // tiap arah
const BERKAS = 25 * MB; // ukuran resmi halaman uji Cloudflare. Ukuran lain sebagian ditolak servernya
const POTONG = new Uint8Array(64 << 10);

class Gagal extends Error {}

const kini = () => performance.now();
const angka = (n) => n.toFixed(n < 10 ? 2 : 1).replace('.', ',');
const mbps = (byte, ms) => (byte * 8) / 1000 / ms;

function periksa(r) {
  if (r.ok) return r;
  throw new Gagal(r.status === 429 || r.status === 403
    ? 'Server uji sedang membatasi permintaan dari internet Anda. Coba lagi beberapa menit lagi.'
    : `Server uji sedang bermasalah (kode ${r.status}). Coba lagi nanti.`);
}

// Jeda diukur dari lama membuka sambungan. Jawaban web tidak dipakai karena memuat waktu kerja server uji.
async function ukurJeda() {
  const { hostname, port } = new URL(ALAMAT), l = [];
  for (let i = 0; i < 6; i++) {
    const t = kini();
    await new Promise((beres, gagal) => {
      const s = connect({ host: hostname, port: +port || 443 }, () => (s.destroy(), beres()));
      s.setTimeout(10_000, () => (s.destroy(), gagal(new Gagal('Server uji tidak menjawab dalam 10 detik. Coba lagi nanti.'))));
      s.on('error', gagal);
    });
    if (i) l.push(kini() - t); // yang pertama termasuk mencari alamat server
  }
  return l.sort((a, b) => a - b)[l.length >> 1];
}

async function ukurUnduh(batas) {
  const henti = new AbortController();
  const jam = setTimeout(() => henti.abort(), LAMA + 1000);
  let byte = 0, mulai = 0, awal = null, akhir = null;
  const alir = async () => {
    const r = periksa(await fetch(`${ALAMAT}/__down?bytes=${BERKAS}`, { signal: henti.signal }));
    for await (const b of r.body) {
      const t = kini();
      mulai ||= t;
      byte += b.length;
      if (!awal && (t - mulai >= PEMANASAN || byte >= batas / 4)) awal = { t, byte };
      akhir = { t, byte };
      if (t - mulai >= LAMA || byte >= batas) break;
    }
    henti.abort(); // satu aliran selesai berarti sambungan tidak lagi terisi penuh, dan kuota tidak perlu dipakai lagi
  };
  const hasil = await Promise.allSettled(Array.from({ length: ALIRAN }, alir));
  clearTimeout(jam);
  if (!awal || akhir.t - awal.t < 50) {
    const salah = hasil.find((h) => h.reason instanceof Gagal);
    throw salah?.reason ?? new Gagal('Unduhan terlalu lambat atau terputus, jadi tidak bisa diukur.');
  }
  return mbps(akhir.byte - awal.byte, akhir.t - awal.t);
}

// Isi unggahan dibuat sambil jalan, jadi tidak pernah utuh di RAM.
function isiUnggah(byte) {
  let sisa = byte;
  return new ReadableStream({
    type: 'bytes',
    pull(c) {
      const n = Math.min(sisa, POTONG.length);
      if (n) c.enqueue(POTONG.slice(0, n));
      if (!(sisa -= n)) c.close();
    },
  }, { highWaterMark: 0 });
}

// Waktunya dihitung sampai server menjawab sudah menerima semuanya, bukan sampai data masuk antrean STB.
async function unggah(byte, aliran, jeda, tunggu) {
  const t = kini();
  await Promise.all(Array.from({ length: aliran }, async () => {
    const r = await fetch(`${ALAMAT}/__up`, {
      method: 'POST', body: isiUnggah(Math.round(byte / aliran)), duplex: 'half',
      headers: { 'Content-Type': 'application/octet-stream' }, signal: AbortSignal.timeout(tunggu),
    });
    await periksa(r).arrayBuffer();
  }));
  return mbps(byte, Math.max(kini() - t - jeda, 1));
}

// Percobaan kecil menentukan seberapa besar unggahan yang memakan waktu sekitar LAMA.
async function ukurUnggah(batas, jeda) {
  let laju = await unggah(200_000, 1, jeda, 30_000);
  if (laju > 2) laju = Math.max(laju, await unggah(2 * MB, ALIRAN, jeda, 30_000));
  const byte = Math.min(batas, (laju * 1000 * LAMA) / 8);
  try {
    return await unggah(byte, ALIRAN, jeda, LAMA * 3);
  } catch (e) {
    if (e.name === 'TimeoutError') return laju; // sambungan melambat di tengah jalan: pakai hasil percobaan
    throw e;
  }
}

function catat(folder, hasil) {
  const f = join(folder || '.', 'riwayat.json');
  let lama = [];
  try {
    const x = JSON.parse(readFileSync(f, 'utf8'));
    if (Array.isArray(x)) lama = x;
  } catch {} // belum pernah diuji, atau berkasnya rusak: mulai dari awal
  try {
    writeFileSync(f + '.baru', JSON.stringify([...lama, hasil].slice(-20), null, 1) + '\n');
    renameSync(f + '.baru', f);
  } catch {
    console.log('Riwayat tidak bisa disimpan, hasil uji ini tetap berlaku.');
  }
}

async function utama() {
  const m = JSON.parse(await Bun.stdin.text());
  const batas = BATAS[m.setelan?.ukuran] ?? BATAS.sedang;
  console.log('Mengukur jeda');
  const jeda = await ukurJeda();
  console.log(`Jeda ${Math.round(jeda)} ms. Mengukur unduh`);
  const unduh = await ukurUnduh(batas);
  console.log(`Unduh ${angka(unduh)} Mbps. Mengukur unggah`);
  const naik = await ukurUnggah(batas, jeda);
  catat(m.folder, { waktu: new Date().toISOString(), unduh_mbps: +unduh.toFixed(2), unggah_mbps: +naik.toFixed(2), jeda_ms: Math.round(jeda) });
  return `Unduh ${angka(unduh)} Mbps, unggah ${angka(naik)} Mbps, jeda ${Math.round(jeda)} ms`;
}

try {
  console.log(await utama());
} catch (e) {
  console.log(e instanceof Gagal ? e.message : e.name === 'TimeoutError'
    ? 'Server uji terlalu lama menjawab. Coba lagi nanti.'
    : 'Server uji tidak bisa dihubungi atau sambungannya terputus. Periksa internet STB.');
  process.exitCode = 1;
}
