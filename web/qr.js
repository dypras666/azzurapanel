// Pembuat kode QR kecil untuk alamat aplikasi autentikator: mode byte, koreksi tingkat L, versi 1 sampai 9
// (paling banyak 230 byte). Dimuat hanya saat verifikasi dua langkah dinyalakan.
import { h } from './dom.js';

// [jumlah blok, byte koreksi tiap blok] untuk versi 1-9 di tingkat L.
const BLOK = [[1, 7], [1, 10], [1, 15], [1, 20], [1, 26], [2, 18], [2, 20], [2, 24], [2, 30]];

function jumlahByte(v) {
  let n = (16 * v + 128) * v + 64;
  if (v >= 2) { const a = Math.floor(v / 7) + 2; n -= (25 * a - 10) * a - 55; }
  if (v >= 7) n -= 36;
  return n >> 3;
}

// Perkalian di GF(256) dengan polinom 0x11D, dipakai kode Reed-Solomon.
function kali(x, y) {
  let z = 0;
  for (let i = 7; i >= 0; i--) { z = (z << 1) ^ ((z >>> 7) * 0x11D); z ^= ((y >>> i) & 1) * x; }
  return z;
}
function pembagi(n) {
  const p = new Array(n).fill(0);
  p[n - 1] = 1;
  for (let i = 0, akar = 1; i < n; i++, akar = kali(akar, 2)) for (let j = 0; j < n; j++) p[j] = kali(p[j], akar) ^ (j + 1 < n ? p[j + 1] : 0);
  return p;
}
function sisa(data, p) {
  const s = p.map(() => 0);
  for (const b of data) { const f = b ^ s.shift(); s.push(0); p.forEach((c, i) => { s[i] ^= kali(c, f); }); }
  return s;
}

// susun mengubah teks menjadi deretan byte: data berselang-seling per blok, lalu byte koreksinya.
function susun(byte, v) {
  const [nBlok, nKoreksi] = BLOK[v - 1], total = jumlahByte(v), muat = total - nBlok * nKoreksi, bit = [];
  const tulis = (x, n) => { for (let i = n - 1; i >= 0; i--) bit.push((x >>> i) & 1); };
  tulis(4, 4);
  tulis(byte.length, 8);
  for (const b of byte) tulis(b, 8);
  tulis(0, Math.min(4, muat * 8 - bit.length));
  tulis(0, (8 - bit.length % 8) % 8);
  for (let x = 0xEC; bit.length < muat * 8; x ^= 0xFD) tulis(x, 8);
  const data = [];
  for (let i = 0; i < bit.length; i += 8) data.push(bit.slice(i, i + 8).reduce((a, b) => a << 1 | b, 0));

  const blok = [], p = pembagi(nKoreksi), pendek = nBlok - total % nBlok, pjg = Math.floor(total / nBlok) - nKoreksi;
  for (let i = 0, k = 0; i < nBlok; i++) {
    const d = data.slice(k, k + pjg + (i < pendek ? 0 : 1));
    k += d.length;
    blok.push({ d, k: sisa(d, p) });
  }
  const out = [];
  for (let i = 0; i <= pjg; i++) for (const b of blok) if (i < b.d.length) out.push(b.d[i]);
  for (let i = 0; i < nKoreksi; i++) for (const b of blok) out.push(b.k[i]);
  return out;
}

const TOPENG = [(x, y) => (x + y) % 2, (x, y) => y % 2, (x) => x % 3, (x, y) => (x + y) % 3, (x, y) => (Math.floor(x / 3) + Math.floor(y / 2)) % 2,
  (x, y) => x * y % 2 + x * y % 3, (x, y) => (x * y % 2 + x * y % 3) % 2, (x, y) => ((x + y) % 2 + x * y % 3) % 2];

// nilai menghitung seberapa buruk sebuah pola: deretan panjang sewarna dan kotak 2x2 sewarna menyulitkan pemindai.
function nilai(m) {
  const n = m.length;
  let jelek = 0;
  for (let a = 0; a < n; a++) {
    for (const baris of [true, false]) {
      let deret = 0, warna = -1;
      for (let b = 0; b < n; b++) {
        const w = baris ? m[a][b] : m[b][a];
        if (w === warna) { if (++deret === 5) jelek += 3; else if (deret > 5) jelek++; } else { warna = w; deret = 1; }
      }
    }
  }
  for (let y = 0; y < n - 1; y++) for (let x = 0; x < n - 1; x++) if (m[y][x] === m[y][x + 1] && m[y][x] === m[y + 1][x] && m[y][x] === m[y + 1][x + 1]) jelek += 3;
  return jelek;
}

// matriksQR memberi kotak-kotak kode QR (1 gelap, 0 terang). topeng hanya diisi oleh pengujian.
export function matriksQR(teks, topeng) {
  const byte = [...new TextEncoder().encode(teks)];
  let v = 1;
  while (v <= 9 && byte.length > jumlahByte(v) - BLOK[v - 1][0] * BLOK[v - 1][1] - 2) v++;
  if (v > 9) throw new Error('teks terlalu panjang untuk kode QR');
  const n = v * 4 + 17, m = Array.from({ length: n }, () => new Array(n).fill(0)), tetap = Array.from({ length: n }, () => new Array(n).fill(false));
  const pasang = (x, y, w) => { if (x >= 0 && x < n && y >= 0 && y < n) { m[y][x] = w ? 1 : 0; tetap[y][x] = true; } };

  for (let i = 0; i < n; i++) { pasang(6, i, i % 2 === 0); pasang(i, 6, i % 2 === 0); }
  for (const [cx, cy] of [[3, 3], [n - 4, 3], [3, n - 4]]) for (let dy = -4; dy <= 4; dy++) for (let dx = -4; dx <= 4; dx++) { const d = Math.max(Math.abs(dx), Math.abs(dy)); pasang(cx + dx, cy + dy, d !== 2 && d !== 4); }
  if (v >= 2) {
    const a = Math.floor(v / 7) + 2, langkah = Math.ceil((v * 4 + 4) / (a * 2 - 2)) * 2, pos = [6];
    for (let p = n - 7; pos.length < a; p -= langkah) pos.splice(1, 0, p);
    pos.forEach((cx, i) => pos.forEach((cy, j) => {
      if ((i === 0 && j === 0) || (i === 0 && j === a - 1) || (i === a - 1 && j === 0)) return;
      for (let dy = -2; dy <= 2; dy++) for (let dx = -2; dx <= 2; dx++) pasang(cx + dx, cy + dy, Math.max(Math.abs(dx), Math.abs(dy)) !== 1);
    }));
  }
  if (v >= 7) {
    let r = v;
    for (let i = 0; i < 12; i++) r = (r << 1) ^ ((r >>> 11) * 0x1F25);
    const bit = v << 12 | r;
    for (let i = 0; i < 18; i++) { const a = n - 11 + i % 3, b = Math.floor(i / 3), w = (bit >>> i) & 1; pasang(a, b, w); pasang(b, a, w); }
  }
  // Keterangan format: tingkat koreksi L dan nomor topeng, ditulis dua kali.
  const format = (t) => {
    const data = 1 << 3 | t;
    let r = data;
    for (let i = 0; i < 10; i++) r = (r << 1) ^ ((r >>> 9) * 0x537);
    const bit = (data << 10 | r) ^ 0x5412, b = (i) => (bit >>> i) & 1;
    for (let i = 0; i <= 5; i++) pasang(8, i, b(i));
    pasang(8, 7, b(6)); pasang(8, 8, b(7)); pasang(7, 8, b(8));
    for (let i = 9; i < 15; i++) pasang(14 - i, 8, b(i));
    for (let i = 0; i < 8; i++) pasang(n - 1 - i, 8, b(i));
    for (let i = 8; i < 15; i++) pasang(8, n - 15 + i, b(i));
    pasang(8, n - 8, 1);
  };
  format(0); // menandai tempatnya dulu, isinya ditulis setelah topeng dipilih

  const data = susun(byte, v);
  for (let kanan = n - 1, i = 0; kanan >= 1; kanan -= 2) {
    if (kanan === 6) kanan = 5;
    for (let t = 0; t < n; t++) for (let j = 0; j < 2; j++) {
      const x = kanan - j, y = ((kanan + 1) & 2) === 0 ? n - 1 - t : t;
      if (!tetap[y][x] && i < data.length * 8) { m[y][x] = (data[i >>> 3] >>> (7 - (i & 7))) & 1; i++; }
    }
  }
  const balik = (t) => { for (let y = 0; y < n; y++) for (let x = 0; x < n; x++) if (!tetap[y][x] && TOPENG[t](x, y) === 0) m[y][x] ^= 1; };
  let pilih = topeng;
  if (pilih == null) {
    let kecil = Infinity;
    for (let t = 0; t < 8; t++) { balik(t); format(t); const s = nilai(m); if (s < kecil) { kecil = s; pilih = t; } balik(t); }
  }
  balik(pilih);
  format(pilih);
  return m;
}

// gambarQR memberi gambar SVG hitam di atas putih, juga di tema gelap, supaya kamera HP mudah membacanya.
export function gambarQR(teks, label) {
  const m = matriksQR(teks), n = m.length, tepi = 4;
  let d = '';
  m.forEach((baris, y) => baris.forEach((w, x) => { if (w) d += `M${x + tepi} ${y + tepi}h1v1h-1z`; }));
  return h('svg.qr', { viewBox: `0 0 ${n + tepi * 2} ${n + tepi * 2}`, role: 'img', 'aria-label': label, 'shape-rendering': 'crispEdges' },
    h('rect', { width: '100%', height: '100%', fill: '#fff' }), h('path', { d, fill: '#000' }));
}
