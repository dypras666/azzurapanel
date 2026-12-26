// Grafik kecil untuk dasbor dan laporan. Satu warna untuk satu deret, dan angka lengkapnya selalu ada di tabel.
import { h } from './inti.js';

const tangga = (maks) => {
  if (maks <= 0) return [0, 1];
  const kasar = maks / 3;
  const pangkat = 10 ** Math.floor(Math.log10(kasar));
  const langkah = [1, 2, 2.5, 5, 10].map((x) => x * pangkat).find((x) => x >= kasar);
  const out = [];
  for (let i = 0; i <= Math.ceil(maks / langkah - 1e-9); i++) out.push(i * langkah);
  return out;
};

const denganPetunjuk = (svg) => {
  const kotak = h('div', { class: 'grafik' }, svg);
  let p;
  const tutup = () => (p?.remove(), (p = undefined));
  kotak.tampilkan = (e, nilai, nama) => {
    tutup();
    p = h('div', { class: 'petunjuk' }, h('strong', {}, nilai), nama);
    const a = kotak.getBoundingClientRect();
    const b = e.querySelector('.batang').getBoundingClientRect();
    p.style.left = `${Math.max(60, Math.min(a.width - 60, b.left + b.width / 2 - a.left))}px`;
    p.style.top = `${b.top - a.top}px`;
    kotak.append(p);
  };
  kotak.tutup = tutup;
  return kotak;
};
const bisaDisorot = (g, kotak, nilai, nama) => {
  g.setAttribute('tabindex', '0');
  g.setAttribute('role', 'img');
  g.setAttribute('aria-label', `${nama}: ${nilai}`);
  for (const e of ['pointerenter', 'focus']) g.addEventListener(e, () => kotak().tampilkan(g, nilai, nama));
  for (const e of ['pointerleave', 'blur']) g.addEventListener(e, () => kotak().tutup());
  return g;
};
const ujungAtas = (x, y, l, t) => {
  const r = Math.min(4, l / 2, t);
  return `M${x} ${y + t}V${y + r}Q${x} ${y} ${x + r} ${y}H${x + l - r}Q${x + l} ${y} ${x + l} ${y + r}V${y + t}Z`;
};

/** Gambar ulang setiap lebar kotaknya berubah, supaya tulisannya tetap seukuran tulisan lain di halaman. */
const selebarKotak = (tinggi, gambar) => {
  const kotak = denganPetunjuk(h('svg', { viewBox: `0 0 320 ${tinggi}`, role: 'group' }));
  let lama = 0;
  new ResizeObserver(([e]) => {
    const lebar = Math.max(240, Math.round(e.contentRect.width));
    if (!e.contentRect.width || lebar === lama) return;
    lama = lebar;
    kotak.tutup();
    const svg = kotak.querySelector('svg');
    svg.setAttribute('viewBox', `0 0 ${lebar} ${tinggi}`);
    svg.replaceChildren(...gambar(lebar, kotak).flat(2).filter(Boolean));
  }).observe(kotak);
  return kotak;
};

/** Grafik batang tegak. data: [{nama, nilai, sumbu}]. Tulisan sumbu yang tidak muat dilewati. */
export function batang(data, { tinggi = 210, tulis = String, sumbu = tulis } = {}) {
  return selebarKotak(tinggi, (lebar, kotak) => {
    const [kiri, bawah, atas] = [50, 24, 18];
    const garis = tangga(Math.max(...data.map((d) => d.nilai), 0));
    const y = (n) => atas + (tinggi - atas - bawah) * (1 - n / garis.at(-1));
    const petak = (lebar - kiri) / data.length;
    const l = Math.min(24, Math.max(2, petak - 2));
    const tertinggi = data.reduce((a, d, i) => (d.nilai > (data[a]?.nilai ?? 0) ? i : a), -1);
    const jarak = Math.max(1, Math.ceil((Math.max(...data.map((d) => String(d.sumbu ?? '').length)) * 6.5 + 14) / petak));
    return [garis.map((n) => [h('svg:line', { class: n === 0 ? 'dasar' : 'kisi', x1: kiri, x2: lebar, y1: y(n), y2: y(n) }), h('svg:text', { x: kiri - 8, y: y(n) + 4, 'text-anchor': 'end' }, sumbu(n))]),
      data.map((d, i) => {
        const x = kiri + petak * i;
        return bisaDisorot(h('svg:g', {}, h('svg:rect', { x, y: atas, width: petak, height: tinggi - atas - bawah, fill: 'transparent' }), h('svg:path', { class: 'batang', d: ujungAtas(x + (petak - l) / 2, y(d.nilai), l, y(0) - y(d.nilai)) }),
          i === tertinggi && h('svg:text', { class: 'nilai', x: Math.min(lebar - 20, Math.max(kiri + 20, x + petak / 2)), y: y(d.nilai) - 5, 'text-anchor': 'middle' }, sumbu(d.nilai)), i % jarak === 0 && h('svg:text', { x: x + petak / 2, y: tinggi - 6, 'text-anchor': 'middle' }, d.sumbu)), () => kotak, tulis(d.nilai), d.nama);
      })];
  });
}

/** Batang mendatar untuk peringkat. data: [{nama, nilai}]. */
export function peringkat(data, { tulis = String } = {}) {
  const t = 30;
  return selebarKotak(data.length * t, (lebar, kotak) => {
    const nama = Math.min(230, Math.round(lebar * 0.46));
    const huruf = Math.floor((nama - 12) / 6);
    const maks = Math.max(...data.map((d) => d.nilai), 1);
    return data.map((d, i) => {
      const p = Math.max(2, (d.nilai / maks) * (lebar - nama - 58));
      const y = i * t + 8;
      const r = Math.min(4, p);
      return bisaDisorot(h('svg:g', {}, h('svg:rect', { x: 0, y: i * t, width: lebar, height: t, fill: 'transparent' }), h('svg:text', { x: nama - 10, y: y + 11, 'text-anchor': 'end' }, d.nama.length > huruf ? `${d.nama.slice(0, huruf - 1)}…` : d.nama),
        h('svg:path', { class: 'batang', d: `M${nama} ${y}H${nama + p - r}Q${nama + p} ${y} ${nama + p} ${y + r}V${y + 14 - r}Q${nama + p} ${y + 14} ${nama + p - r} ${y + 14}H${nama}Z` }), h('svg:text', { class: 'nilai', x: nama + p + 7, y: y + 11 }, tulis(d.nilai))), () => kotak, tulis(d.nilai), d.nama);
    });
  });
}
