// Alat kecil untuk menyusun halaman. Semua teks masuk sebagai teks biasa, tidak pernah sebagai HTML,
// jadi nama container atau isi log tidak bisa menyisipkan skrip.
import { lokal, tj, zonaTampil } from './bahasa.js';
const NS = 'http://www.w3.org/2000/svg';
const bagianSVG = new Set(['svg', 'path', 'g', 'line', 'circle', 'rect', 'text', 'use', 'polyline', 'title']);

export function h(tag, sifat, ...anak) {
  const [nama, ...kelas] = tag.split('.');
  const el = bagianSVG.has(nama) ? document.createElementNS(NS, nama) : document.createElement(nama);
  if (kelas.length) el.setAttribute('class', kelas.join(' '));
  for (const [k, v] of Object.entries(sifat || {})) {
    if (v == null || v === false) continue;
    if (k.startsWith('on')) dengar(el, k.slice(2), v);
    else if (k === 'gaya') for (const [a, b] of Object.entries(v)) el.style.setProperty(a, b);
    else if (k === 'kelas') el.classList.add(...String(v).split(' ').filter(Boolean));
    else if (k === 'nilai') el.value = v;
    else if (k === 'kunci') el.dataset.k = v;
    else el.setAttribute(k, v === true ? '' : v);
  }
  isi(el, anak);
  return el;
}

function isi(el, anak) {
  for (const a of anak.flat(9)) {
    if (a == null || a === false || a === '') continue;
    el.append(a.nodeType ? a : String(a));
  }
}

function dengar(el, kejadian, f) {
  el._aksi ||= {};
  if (!(kejadian in el._aksi)) el.addEventListener(kejadian, (e) => el._aksi[kejadian]?.(e));
  el._aksi[kejadian] = f;
}

// tambal menyesuaikan tampilan lama dengan yang baru tanpa membuang elemennya, jadi fokus,
// posisi gulir, dan tombol yang sedang ditekan tidak hilang tiap kali data diperbarui.
export function tambal(a, b) {
  if (a.nodeType !== b.nodeType || a.nodeName !== b.nodeName || a.dataset?.k !== b.dataset?.k || a.type !== b.type) {
    a.replaceWith(b);
    return b;
  }
  if (a.nodeType === 3) {
    if (a.data !== b.data) a.data = b.data;
    return a;
  }
  if (a.dataset.tetap != null && b.dataset.tetap != null) return a; // dikelola sendiri, misalnya grafik
  for (const x of [...a.attributes]) if (x.name !== 'open' && x.name !== 'style' && x.name !== 'aria-busy' && !b.hasAttribute(x.name)) a.removeAttribute(x.name);
  for (const x of b.attributes) if (x.name !== 'style' && a.getAttribute(x.name) !== x.value) a.setAttribute(x.name, x.value);
  if (a.style.cssText !== b.style.cssText) a.style.cssText = b.style.cssText;
  for (const [k, f] of Object.entries(b._aksi || {})) dengar(a, k, f);
  if (a._aksi) for (const k of Object.keys(a._aksi)) if (!b._aksi?.[k]) a._aksi[k] = null;

  const lama = new Map();
  for (const x of a.childNodes) if (x.dataset?.k) lama.set(x.dataset.k, x);
  let i = 0;
  for (const y of [...b.childNodes]) {
    const x = a.childNodes[i], k = y.dataset?.k;
    if (k && lama.has(k)) {
      const z = lama.get(k);
      lama.delete(k);
      if (z !== x) a.insertBefore(z, x || null);
      tambal(z, y);
    } else if (x && !k && !x.dataset?.k) tambal(x, y);
    else a.insertBefore(y, x || null);
    i++;
  }
  while (a.childNodes.length > i) a.lastChild.remove();
  return a;
}

export const ikon = (nama) => h('svg.ikon', { 'aria-hidden': 'true', focusable: 'false' }, h('use', { href: '#i-' + nama }));

export function tombol(teks, aksi, { ikon: i, jenis = '', ...sifat } = {}) {
  return h('button', { type: 'button', kelas: 'tombol ' + jenis, onclick: aksi, ...sifat }, i && ikon(i), h('span', null, teks));
}

// ---- angka dan waktu ----

export const angka = (n, d = 0) => Number(n || 0).toLocaleString(lokal, { maximumFractionDigits: d });
export const persen = (n) => angka(n, n < 10 ? 1 : 0) + '%';

export function ukuran(b) {
  const s = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  for (b = Number(b) || 0; b >= 1000 && i < 4; i++) b /= 1024;
  return angka(b, i > 0 && b < 10 ? 1 : 0) + ' ' + s[i];
}

export function lama(d) {
  d = Math.max(0, Math.round(d));
  const hari = Math.floor(d / 86400), jam = Math.floor(d / 3600) % 24, mnt = Math.floor(d / 60) % 60;
  if (hari) return tj`${hari} hari` + (jam && hari < 30 ? tj` ${jam} jam` : '');
  if (jam) return tj`${jam} jam` + (mnt && jam < 6 ? tj` ${mnt} menit` : '');
  return mnt ? tj`${mnt} menit` : tj('kurang dari semenit');
}

// Jam dan tanggal ditulis menurut bahasa panel dan zona waktu pilihan: perangkat ini, atau STB.
// Pemformatnya disimpan, karena membuatnya jauh lebih mahal daripada memakainya.
let zonaPakai, fJam, fTanggal, fPecah;
function pemformat() {
  const z = zonaTampil();
  if (fJam && z === zonaPakai) return;
  zonaPakai = z;
  fJam = new Intl.DateTimeFormat(lokal, { hour: '2-digit', minute: '2-digit', timeZone: z });
  fTanggal = new Intl.DateTimeFormat(lokal, { day: 'numeric', month: 'short', year: 'numeric', timeZone: z });
  fPecah = new Intl.DateTimeFormat('en-GB', { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23', timeZone: z });
}
const tulisWaktu = (f, t) => { const w = new Date(t); return Number.isNaN(w.getTime()) ? '' : f.format(w); };
export const jam = (t) => (pemformat(), tulisWaktu(fJam, t));
// pukul menulis jam tanpa tanggal, misalnya jam cadangan harian: 02.00 dalam bahasa Indonesia, 02:00 dalam bahasa lain.
export const pukul = (j, m = 0) => String(j).padStart(2, '0') + (lokal === 'id-ID' ? '.' : ':') + String(m).padStart(2, '0');
export const tanggal = (t) => (pemformat(), tulisWaktu(fTanggal, t));
// pecahWaktu memberi angka-angka sebuah waktu di zona tampilan: year, month, day, hour, minute, second (dua digit).
export function pecahWaktu(t) {
  pemformat();
  const p = {};
  for (const x of fPecah.formatToParts(new Date(t))) p[x.type] = x.value;
  return p;
}
const hariKe = (t) => { const p = pecahWaktu(t); return `${p.year}-${p.month}-${p.day}`; };
// bagianWaktu memberi tanggal dan jam di zona tampilan sebagai angka, untuk jam di bar menu dan widget.
// bulan 0 sampai 11 dan hari 0 (Minggu) sampai 6, sama seperti Date.
export function bagianWaktu(t = new Date()) {
  const p = pecahWaktu(t), tahun = Number(p.year), bulan = p.month - 1, tgl = Number(p.day);
  return { tahun, bulan, tanggal: tgl, hari: new Date(Date.UTC(tahun, bulan, tgl)).getUTCDay(), jam: p.hour % 24, menit: Number(p.minute) };
}

export function lalu(t) {
  const w = new Date(t), kini = new Date(), d = (kini - w) / 1000;
  if (!t || w.getFullYear() < 2000) return tj('belum pernah');
  if (d < 60) return tj('baru saja');
  if (d < 3600) return tj`${Math.floor(d / 60)} menit lalu`;
  if (d < 6 * 3600) return tj`${Math.floor(d / 3600)} jam lalu`;
  if (Number.isNaN(d)) return '';
  const hari = hariKe(w);
  if (hari === hariKe(kini)) return tj('hari ini ') + jam(t);
  if (hari === hariKe(kini - 86400000)) return tj('kemarin ') + jam(t);
  return tanggal(t) + ' ' + jam(t);
}

export const waktu = (t) => h('time', { datetime: new Date(t).toISOString(), title: `${tanggal(t)} ${jam(t)}` }, lalu(t));
