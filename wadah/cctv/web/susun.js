// Menghitung letak gambar 16:9 supaya semuanya muat di dinding dan sebesar mungkin.
const SELA = 2, tinggi = w => w * 9 / 16;

// kisi memberi kotak yang sama besar. Baris terakhir yang tidak penuh diletakkan di tengah.
export function kisi(n, W, H) {
  let w = 0, kolom = 1;
  for (let k = 1; k <= n; k++) {
    const b = Math.ceil(n / k), x = Math.min((W - SELA * (k - 1)) / k, (H - SELA * (b - 1)) / b * 16 / 9);
    if (x > w) { w = x; kolom = k; }
  }
  const h = tinggi(w), baris = Math.ceil(n / kolom), y0 = (H - baris * h - (baris - 1) * SELA) / 2;
  return Array.from({ length: n }, (_, i) => {
    const b = Math.floor(i / kolom), isi = Math.min(kolom, n - b * kolom);
    return { x: (W - isi * w - (isi - 1) * SELA) / 2 + (i % kolom) * (w + SELA), y: y0 + b * (h + SELA), w, h };
  });
}

// utama memberi satu kotak besar, lalu sisanya kecil di samping atau di bawahnya, mana yang lebih memenuhi dinding.
export function utama(n, W, H) {
  const kecil = n - 1;
  let baik;
  for (let s = 88; kecil && s <= W / 2; s += 4) {
    const t = tinggi(s), kolom = Math.min(kecil, Math.floor((W + SELA) / (s + SELA))), baris = Math.ceil(kecil / kolom);
    const muat = Math.min(kecil, Math.floor((H + SELA) / (t + SELA))), lajur = Math.ceil(kecil / muat);
    for (const [samping, m] of [[false, Math.min(W, (H - baris * (t + SELA)) * 16 / 9)], [true, Math.min(H * 16 / 9, W - lajur * (s + SELA))]]) {
      const nilai = m * m + kecil * s * s;
      if (m >= 1.8 * s && (!baik || nilai > baik.nilai)) baik = { nilai, samping, m, s, t, kolom, baris, muat, lajur };
    }
  }
  if (!baik) return kisi(n, W, H);
  const { samping, m, s, t, kolom, baris, muat, lajur } = baik, M = tinggi(m);
  const lebar = samping ? m + lajur * (s + SELA) : m, jumlah = samping ? M : M + baris * (t + SELA);
  const x0 = (W - lebar) / 2, y0 = Math.max(0, (H - jumlah) / 2), lebarBawah = kolom * s + (kolom - 1) * SELA;
  return [{ x: x0, y: y0, w: m, h: M }, ...Array.from({ length: kecil }, (_, i) => samping
    ? { x: x0 + m + SELA + Math.floor(i / muat) * (s + SELA), y: Math.max(0, (H - Math.max(M, muat * (t + SELA) - SELA)) / 2) + (i % muat) * (t + SELA), w: s, h: t }
    : { x: Math.min(x0, W - lebarBawah) + (i % kolom) * (s + SELA), y: y0 + M + SELA + Math.floor(i / kolom) * (t + SELA), w: s, h: t })];
}
