// Grafik garis kecil dalam SVG: satu sumbu, paling banyak dua seri, dengan penunjuk nilai dan tabel.
import { tj } from './bahasa.js';
import { h, angka, jam } from './dom.js';

// batasRapi memilih puncak sumbu yang enak dibaca, misalnya 100 KB/d, bukan 97,3 KB/d.
function batasRapi(maks, dasar) {
  if (maks <= 0) return dasar;
  const p = dasar ** Math.floor(Math.log(maks) / Math.log(dasar));
  for (const k of [1, 2, 4, 5, 10, 20, 50, 100, 200, 500]) if (k * p >= maks) return k * p;
  return dasar * p;
}

// tinggi dalam piksel. Yang lebih tinggi dipakai di halaman yang lega.
// batang: jumlah per jam, hari, atau bulan digambar sebagai batang. label(waktu, panjang) menulis nama tiap batangnya.
export function grafik({ judul, seri, puncak, dasar = 10, tulis, tinggi: T = 188, batang = false, label = (t) => jam(t * 1000), judulLabel = tj('Jam') }) {
  const legenda = h('ul.legenda');
  const kanvas = h('svg.lukisan', { role: 'img', tabindex: '0', 'aria-label': judul, gaya: { height: T + 'px' } });
  const petunjuk = h('div.petunjuk', { hidden: true });
  const badanTabel = h('div.gulir', { tabindex: '0' });
  const tabel = h('details', { ontoggle: () => tabel.open && isiTabel() }, h('summary', null, tj('Lihat sebagai tabel')), badanTabel);
  const el = h('figure.grafik.kotak', { 'data-tetap': '1' }, h('figcaption', null, h('h3', null, judul), legenda), kanvas, petunjuk, tabel);
  let data = { waktu: [], nilai: seri.map(() => []) }, lebar = 0, maks = 1, pilih = -1;
  const PAD = { kiri: 44, kanan: 12 + (batang ? 0 : 6.8 * Math.max(...seri.map((s) => s.nama.length))), atas: 10, bawah: 22 };

  const nilai = (v) => (v == null ? '-' : tulis(v));
  const x = (i) => PAD.kiri + (lebar - PAD.kiri - PAD.kanan) * (batang ? (i + 0.5) / data.waktu.length : data.waktu.length < 2 ? 1 : (data.waktu[i] - data.waktu[0]) / (data.waktu.at(-1) - data.waktu[0] || 1));
  const y = (v) => PAD.atas + (T - PAD.atas - PAD.bawah) * (1 - Math.min(v, maks) / maks);

  function gambar() {
    if (!lebar) return;
    const n = data.waktu.length, dasarY = y(0);
    maks = puncak || batasRapi(Math.max(0, ...data.nilai.flat()), dasar) || 1;
    kanvas.setAttribute('viewBox', `0 0 ${lebar} ${T}`);
    const isi = [], tanda = [0, maks / 2, maks];
    PAD.kiri = 12 + 5.8 * Math.max(...tanda.map((v) => tulis(v).length)); // selebar label terpanjang
    for (const v of tanda) isi.push(h('line.kisi', { x1: PAD.kiri, x2: lebar - PAD.kanan, y1: y(v), y2: y(v) }), h('text', { x: PAD.kiri - 8, y: y(v) + 4, 'text-anchor': 'end' }, tulis(v)));
    if (batang && n) gambarBatang(isi, n);
    else if (n > 1) {
      const banyak = lebar < 420 ? 3 : 5;
      for (let i = 0; i < banyak; i++) {
        const t = data.waktu[0] + (data.waktu.at(-1) - data.waktu[0]) * i / (banyak - 1);
        isi.push(h('text', { x: PAD.kiri + (lebar - PAD.kiri - PAD.kanan) * i / (banyak - 1), y: T - 5, 'text-anchor': i === 0 ? 'start' : i === banyak - 1 ? 'end' : 'middle' }, jam(t * 1000)));
      }
      const ujung = [];
      data.nilai.forEach((l, s) => {
        const k = s ? '.s2' : '';
        // Nilai null berarti tidak ada data: garisnya terputus di situ. Titik yang sendirian tetap tampak karena ujung garisnya bulat.
        let garis = '', luas = '';
        for (let i = 0; i < n; i++) {
          if (l[i] == null) continue;
          const awal = i, titik = [];
          for (; i < n && l[i] != null; i++) titik.push(`${x(i).toFixed(1)} ${y(l[i]).toFixed(1)}`);
          garis += `M${titik.join('L')}` + (titik.length === 1 ? 'h.01' : '');
          luas += `M${titik.join('L')}L${x(i - 1).toFixed(1)} ${dasarY}L${x(awal).toFixed(1)} ${dasarY}Z`;
        }
        isi.push(h('path.luas' + k, { d: luas }), h('path.garis' + k, { d: garis }));
        ujung.push({ s, k, py: y(l[n - 1] ?? 0), kosong: l[n - 1] == null });
      });
      // Nama di ujung garis digeser kalau kedua garis berdekatan, supaya tidak bertumpuk.
      const [a, b] = [...ujung].sort((p, q) => p.py - q.py);
      a.ny = a.py;
      if (b) {
        b.ny = b.py;
        const kurang = 14 - (b.py - a.py);
        if (kurang > 0) { a.ny -= kurang / 2; b.ny += kurang / 2; }
      }
      for (const u of ujung) isi.push(!u.kosong && h('circle.ujung' + u.k, { cx: x(n - 1), cy: u.py, r: 5 }), h('text.nama', { x: lebar - PAD.kanan + 9, y: Math.min(T - PAD.bawah, Math.max(12, u.ny + 4)) }, seri[u.s].nama));
    } else isi.push(h('text', { x: lebar / 2, y: T / 2, 'text-anchor': 'middle' }, tj('Mengumpulkan data, tunggu sebentar')));
    kanvas.replaceChildren(...isi.filter(Boolean));
    legenda.replaceChildren(...(batang && seri.length < 2 ? [] : seri).map((s, i) => h('li', null, h('i.kunci-seri' + (i ? '.s2' : '')), s.nama, !batang && h('b', null, n ? nilai(data.nilai[i][n - 1]) : '-'))));
    if (pilih >= 0) tunjuk(Math.min(pilih, n - 1));
  }

  function gambarBatang(isi, n) {
    const petak = (lebar - PAD.kiri - PAD.kanan) / n, tebal = Math.min(28, petak * 0.72 / seri.length), sela = Math.ceil(n / Math.max(2, Math.floor((lebar - PAD.kiri) / 52)));
    for (let i = 0; i < n; i++) {
      if (i % sela === 0) isi.push(h('text', { x: x(i), y: T - 5, 'text-anchor': 'middle' }, label(data.waktu[i])));
      data.nilai.forEach((l, s) => {
        if (!l[i]) return;
        const tinggi = Math.max(1.5, y(0) - y(l[i])); // yang kecil tetap kelihatan ada
        isi.push(h('rect.batang' + (s ? '.s2' : ''), { x: x(i) + tebal * (s - seri.length / 2), y: y(0) - tinggi, width: Math.max(1, tebal - 1), height: tinggi, rx: Math.min(2, tebal / 4) }));
      });
    }
  }

  function tunjuk(i) {
    kanvas.querySelectorAll('.tunjuk').forEach((e) => e.remove());
    pilih = i;
    petunjuk.hidden = i < 0 || data.waktu.length < 2;
    if (petunjuk.hidden) return;
    const px = x(i);
    kanvas.append(h('line.tunjuk', { x1: px, x2: px, y1: PAD.atas, y2: T - PAD.bawah }), ...data.nilai.flatMap((l, s) => (batang || l[i] == null ? [] : h('circle.ujung.tunjuk' + (s ? '.s2' : ''), { cx: px, cy: y(l[i]), r: 5 }))));
    petunjuk.replaceChildren(h('div.redup', null, label(data.waktu[i], true)), h('dl', null, seri.map((s, k) => [h('i.kunci-seri' + (k ? '.s2' : '')), h('dt', null, s.nama), h('dd', null, nilai(data.nilai[k][i]))])));
    const kotak = kanvas.getBoundingClientRect(), induk = el.getBoundingClientRect(), pw = petunjuk.offsetWidth;
    const kiri = kotak.left - induk.left + px;
    petunjuk.style.left = `${Math.max(8, Math.min(induk.width - pw - 8, kiri + (kiri + pw + 20 > induk.width ? -pw - 12 : 12)))}px`;
    petunjuk.style.top = `${kotak.top - induk.top + PAD.atas}px`;
  }

  function dekat(e) {
    const px = e.clientX - kanvas.getBoundingClientRect().left;
    let i = 0;
    for (let k = 1; k < data.waktu.length; k++) if (Math.abs(x(k) - px) < Math.abs(x(i) - px)) i = k;
    tunjuk(data.waktu.length ? i : -1);
  }
  kanvas.addEventListener('pointermove', dekat);
  kanvas.addEventListener('pointerdown', dekat);
  kanvas.addEventListener('pointerleave', () => tunjuk(-1));
  kanvas.addEventListener('blur', () => tunjuk(-1));
  kanvas.addEventListener('keydown', (e) => {
    const n = data.waktu.length, geser = { ArrowLeft: -1, ArrowRight: 1, Home: -n, End: n }[e.key];
    if (!geser || !n) return;
    e.preventDefault();
    tunjuk(Math.max(0, Math.min(n - 1, (pilih < 0 ? n - 1 : pilih) + geser)));
  });

  function isiTabel() {
    const n = data.waktu.length, lompat = batang ? 1 : Math.max(1, Math.ceil(n / 24)), baris = [];
    let akhir = n - 1;
    while (batang && akhir > 0 && data.nilai.every((l) => l[akhir] == null)) akhir--; // yang belum terjadi tidak ditulis
    for (let i = akhir; i >= 0; i -= lompat) baris.push(h('tr', null, h('td', null, label(data.waktu[i], true)), data.nilai.map((l) => h('td', null, nilai(l[i])))));
    badanTabel.replaceChildren(h('table', null, h('thead', null, h('tr', null, h('th', { scope: 'col' }, judulLabel), seri.map((s) => h('th', { scope: 'col' }, s.nama)))), h('tbody', null, baris)));
  }

  new ResizeObserver(([e]) => {
    const w = Math.round(e.contentRect.width);
    if (w && w !== lebar) { lebar = w; gambar(); }
  }).observe(kanvas);

  el.perbarui = (waktu, nilai) => {
    data = { waktu, nilai };
    gambar();
    if (tabel.open) isiTabel();
  };
  return el;
}

export const tulisPersen = (v) => angka(v, v < 10 && v % 1 ? 1 : 0) + '%';
export function tulisLaju(v) {
  if (v < 1000) return angka(v) + ' B/d';
  if (v < 1e6) return angka(v / 1000, v < 1e4 ? 1 : 0) + tj(' KB/d');
  return angka(v / 1e6, 1) + tj(' MB/d');
}
