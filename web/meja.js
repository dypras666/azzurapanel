// Meja: gambar latar, tema, menu kecil ala desktop, dan widget Ringkasan yang bisa digeser.
// Semua pilihan di sini disimpan di browser (localStorage), jadi STB tidak ditanya dan tidak menyimpan apa-apa.
import { tj } from './bahasa.js';
import { bagianWaktu, h, ikon, pukul, tombol } from './dom.js';
import { barisSaklar, menyala } from './bagian.js';
import { kabar, lembar } from './inti.js';

const akar = document.documentElement;
const px = (n) => `${Math.round(n)}px`;
const tenang = () => matchMedia('(prefers-reduced-motion: reduce)').matches;
const lukis = () => dispatchEvent(new CustomEvent('lukis')); // gambar ulang halaman dengan data yang sudah ada

export function ingatan(k) {
  try { return localStorage.getItem(k); } catch { return null; }
}
// ingat menyimpan satu pilihan. Nilai kosong menghapusnya. Hasilnya false kalau browser menolak menyimpan.
export function ingat(k, v) {
  try {
    if (v == null || v === '') localStorage.removeItem(k); else localStorage.setItem(k, v);
    return true;
  } catch { return false; }
}

// ---- lambang aplikasi di dok ----

const WARNA = { ringkasan: 'biru', aplikasi: 'arang', database: 'jingga', container: 'toska', domain: 'nila', layanan: 'hijau', terminal: 'hitam', dbm: 'kuning', fm: 'langit', statistik: 'merah', asisten: 'ungu', wifi: 'biru', plugin: 'ungu', api: 'dadu', riwayat: 'jingga', pengaturan: 'abu', lainnya: 'abu' };
const WARNA_LAIN = ['biru', 'hijau', 'jingga', 'ungu', 'merah', 'toska', 'nila', 'dadu'];
// Halaman yang belum punya warna sendiri mendapat warna dari namanya, jadi selalu sama.
export const warnaApp = (k) => WARNA[k] || WARNA_LAIN[[...k].reduce((n, c) => (n * 31 + c.codePointAt(0)) % WARNA_LAIN.length, 0)];

// ---- tema ----

export const temaKini = () => akar.dataset.tema || '';
export function pakaiTema(k) {
  ingat('tema', k);
  if (k) akar.dataset.tema = k; else delete akar.dataset.tema;
  for (const b of document.querySelectorAll('[data-pilih-tema]')) b.setAttribute('aria-pressed', String(b.dataset.pilihTema === k));
}
// balikTema untuk tombol di bar menu: dari tampilan yang sedang terlihat ke kebalikannya.
export const balikTema = () => pakaiTema((temaKini() || (matchMedia('(prefers-color-scheme: dark)').matches ? 'gelap' : 'terang')) === 'gelap' ? 'terang' : 'gelap');

// ---- menu apung ----

let tutupMenu = null, barusan = null;
// menuApung menampilkan menu di bawah satu tombol, atau di titik {x, y} untuk klik kanan.
// Butirnya [teks, aksi, { ikon, centang }], null untuk garis pemisah, atau teks biasa untuk keterangan.
export function menuApung(di, butir) {
  tutupMenu?.();
  if (barusan === di) return void (barusan = null); // tombolnya ditekan lagi: cukup menutup
  const tombolnya = di instanceof Element ? di : null, asal = document.activeElement;
  const m = h('div.menu', { role: 'menu' }, butir.map((b) => {
    if (!b) return h('hr');
    if (typeof b === 'string') return h('small', null, b);
    const [teks, aksi, o = {}] = b, pilihan = o.centang != null;
    return h('button', { type: 'button', role: pilihan ? 'menuitemradio' : 'menuitem', 'aria-checked': pilihan ? String(o.centang) : null, onclick: () => { tutup(); aksi(); } },
      pilihan && h('span.menu-cek', null, o.centang && ikon('cek')), o.ikon && ikon(o.ikon), h('span', null, teks));
  }));
  const luar = (e) => {
    if (m.contains(e.target)) return;
    if (tombolnya?.contains(e.target)) { barusan = tombolnya; setTimeout(() => { barusan = null; }, 400); }
    tutup();
  };
  const tekan = (e) => {
    if (e.key === 'Escape') return tutup(true);
    if (e.key === 'Tab') return tutup();
    const arah = { ArrowDown: 1, ArrowUp: -1 }[e.key];
    if (!arah) return;
    const l = [...m.querySelectorAll('button')];
    l[(l.indexOf(document.activeElement) + arah + l.length) % l.length]?.focus();
    e.preventDefault();
  };
  const tutupSaja = () => tutup();
  function tutup(kembali) {
    document.removeEventListener('pointerdown', luar, true);
    removeEventListener('resize', tutupSaja);
    removeEventListener('hashchange', tutupSaja);
    removeEventListener('blur', tutupSaja);
    m.remove();
    tombolnya?.setAttribute('aria-expanded', 'false');
    tutupMenu = null;
    if (kembali) asal?.focus?.();
  }
  document.body.append(m);
  const r = m.getBoundingClientRect(), j = tombolnya?.getBoundingClientRect();
  const jepit = (n, maks) => Math.max(8, Math.min(n, maks - 8));
  m.style.left = px(jepit(j ? j.left : di.x, innerWidth - r.width));
  m.style.top = px(jepit(j ? j.bottom + 4 : di.y, innerHeight - r.height));
  tombolnya?.setAttribute('aria-expanded', 'true');
  m.addEventListener('keydown', tekan);
  document.addEventListener('pointerdown', luar, true);
  addEventListener('resize', tutupSaja);
  addEventListener('hashchange', tutupSaja);
  addEventListener('blur', tutupSaja);
  tutupMenu = tutup;
  m.querySelector('button')?.focus();
}

// ---- gambar latar ----

const LATAR = [['azzura', tj('Azzura')], ['bukit', tj('Bukit')], ['senja', tj('Senja')], ['fajar', tj('Fajar')], ['laut', tj('Laut')], ['hutan', tj('Hutan')], ['lavender', tj('Lavender')], ['bara', tj('Bara')], ['malam', tj('Malam')], ['grafit', tj('Grafit')], ['polos', tj('Polos')]];
const latarKini = () => akar.dataset.latar || 'azzura';
let adaGambar = !!ingatan('latar-gambar');

function pakaiLatar(k) {
  if (k === 'azzura') delete akar.dataset.latar; else akar.dataset.latar = k;
  ingat('latar', k === 'azzura' ? '' : k);
}

function bacaGambar(berkas) {
  return new Promise((ok, gagal) => {
    const r = new FileReader();
    r.onerror = () => gagal(new Error(tj('Berkasnya tidak bisa dibaca.')));
    r.onload = () => {
      const g = new Image();
      g.onerror = () => gagal(new Error(tj('Berkas itu bukan gambar yang dikenali browser ini. Pakai JPG, PNG, atau WebP.')));
      g.onload = () => (g.naturalWidth && g.naturalHeight ? ok(g) : g.onerror());
      g.src = r.result;
    };
    r.readAsDataURL(berkas);
  });
}

// perkecil menggambar ulang foto dengan sisi terpanjang tertentu, supaya muat disimpan di browser.
function perkecil(g, sisi, mutu) {
  const k = Math.min(1, sisi / Math.max(g.naturalWidth, g.naturalHeight)), c = document.createElement('canvas');
  c.width = Math.max(1, Math.round(g.naturalWidth * k));
  c.height = Math.max(1, Math.round(g.naturalHeight * k));
  const x = c.getContext('2d');
  x.fillStyle = '#1d2935'; // bagian tembus pandang di PNG
  x.fillRect(0, 0, c.width, c.height);
  x.drawImage(g, 0, 0, c.width, c.height);
  return c.toDataURL('image/jpeg', mutu);
}

async function gambarSendiri(berkas) {
  const g = await bacaGambar(berkas);
  let data, tersimpan = false;
  for (const [sisi, mutu] of [[1920, 0.82], [1600, 0.74], [1280, 0.68]]) { // makin kecil sampai browser mau menyimpannya
    data = perkecil(g, sisi, mutu);
    if ((tersimpan = ingat('latar-gambar', data))) break;
  }
  akar.style.setProperty('--gambar-sendiri', `url("${data}")`);
  adaGambar = true;
  pakaiLatar('sendiri');
  if (!tersimpan) kabar('gagal', tj('Gambar hanya terpasang sementara'), tj('Penyimpanan browser ini penuh atau dimatikan, jadi gambarnya hilang saat halaman ditutup.'), 10000);
}

function hapusGambar() {
  ingat('latar-gambar', '');
  akar.style.removeProperty('--gambar-sendiri');
  adaGambar = false;
  if (latarKini() === 'sendiri') pakaiLatar('azzura');
}

export function bukaLatar() {
  const L = lembar(tj('Gambar latar'));
  L.badan.closest('dialog').classList.add('bening'); // latar di belakang lembar tetap terlihat saat dipilih
  const berkas = h('input', { type: 'file', accept: 'image/jpeg,image/png,image/webp', hidden: true, onchange: async () => {
    const f = berkas.files[0];
    berkas.value = '';
    if (!f) return;
    try {
      await gambarSendiri(f);
    } catch (e) {
      kabar('gagal', tj('Gambar tidak terpasang'), e.message, 10000);
    }
    susun('sendiri');
  } });
  const kaca = barisSaklar(tj('Efek kaca'), tj('Bar menu, dok, dan widget tembus pandang dan memburamkan latar. Matikan kalau layar ini terasa berat.'), akar.dataset.kaca !== 'mati', (e) => {
    const nyala = !menyala(e.currentTarget);
    e.currentTarget.setAttribute('aria-checked', String(nyala));
    if (nyala) delete akar.dataset.kaca; else akar.dataset.kaca = 'mati';
    ingat('kaca', nyala ? 'nyala' : 'mati');
  });
  function susun(fokus) {
    const pilihan = h('div.pilih-latar', { role: 'group', 'aria-label': tj('Gambar latar') }, [...LATAR, adaGambar && ['sendiri', tj('Gambar sendiri')]].filter(Boolean).map(([k, t]) => h('button', { type: 'button', 'data-latar': k, 'aria-pressed': String(k === latarKini()), onclick: () => {
      pakaiLatar(k);
      for (const b of pilihan.children) b.setAttribute('aria-pressed', String(b.dataset.latar === k));
    } }, h('i'), t)));
    L.isi(h('div.isian', null,
      h('p.redup', null, tj('Pilihan ini disimpan di browser ini saja, jadi HP dan komputer bisa memakai latar yang berbeda.')),
      pilihan,
      h('div.ruang', null, h('div.deret', null, tombol(adaGambar ? tj('Ganti gambar sendiri') : tj('Pakai gambar sendiri'), () => berkas.click(), { ikon: 'unggah' }),
        adaGambar && tombol(tj('Hapus gambar sendiri'), () => { hapusGambar(); susun('azzura'); }, { ikon: 'hapus', jenis: 'hapus' })), berkas,
      h('p.bantu', null, tj('Fotonya diperkecil lalu disimpan di browser ini. Tidak ada yang dikirim ke STB.'))),
      kaca));
    if (fokus) pilihan.querySelector(`[data-latar="${fokus}"]`)?.focus();
  }
  susun();
  return L;
}

// ---- widget jam dan tanggal ----

const HARI = [tj('Minggu'), tj('Senin'), tj('Selasa'), tj('Rabu'), tj('Kamis'), tj('Jumat'), tj('Sabtu')];
const BULAN = [tj('Januari'), tj('Februari'), tj('Maret'), tj('April'), tj('Mei'), tj('Juni'), tj('Juli'), tj('Agustus'), tj('September'), tj('Oktober'), tj('November'), tj('Desember')];
// Dua belas tanda jam di tepi piringan. Tanda tiap tiga jam sedikit lebih panjang.
const TANDA = Array.from({ length: 12 }, (_, i) => {
  const s = Math.sin(i * Math.PI / 6), c = -Math.cos(i * Math.PI / 6), dalam = i % 3 ? 40 : 37;
  return `M${(50 + s * dalam).toFixed(1)} ${(50 + c * dalam).toFixed(1)}L${(50 + s * 43).toFixed(1)} ${(50 + c * 43).toFixed(1)}`;
}).join('');

// Jarumnya hanya jam dan menit, jadi cukup digambar ulang bersama data Ringkasan.
export function widgetJam(t = new Date()) {
  const { jam: j, menit: m } = bagianWaktu(t), tulis = pukul(j, m);
  return { k: 'jam', judul: tj('Jam'), kelas: 'w-jam', kepala: false, isi: [
    h('svg.muka-jam', { viewBox: '0 0 100 100', role: 'img', 'aria-label': tj('Pukul ') + tulis },
      h('circle.piring', { cx: 50, cy: 50, r: 47.5 }), h('path.angka', { d: TANDA }),
      h('line.jarum', { x1: 50, y1: 50, x2: 50, y2: 27, transform: `rotate(${(j % 12 + m / 60) * 30} 50 50)` }),
      h('line.jarum.menit', { x1: 50, y1: 50, x2: 50, y2: 14, transform: `rotate(${m * 6} 50 50)` }),
      h('circle.poros', { cx: 50, cy: 50, r: 2.8 })),
    h('p', null, tulis)] };
}

export function widgetTanggal(w = new Date()) {
  const t = bagianWaktu(w);
  return { k: 'tanggal', judul: tj('Tanggal'), kelas: 'w-tanggal', kepala: false, isi: [
    h('div.hari', null, HARI[t.hari]), h('div.tgl', null, t.tanggal), h('div.bulan', null, `${BULAN[t.bulan]} ${t.tahun}`)] };
}

// ---- susunan widget ----

const UKURAN = ['u2', 'u4', 'panjang', 'lebar'];
const TAK_SERET = 'button, input, select, textarea, summary, .lukisan, .gulir';
let tata = bacaTata(), mengatur = false, seret = null;
const kenal = new Map(); // widget yang terakhir digambar, untuk menu klik kanan

function bacaTata() {
  try {
    const t = JSON.parse(ingatan('meja') || '{}'), teks = (l) => (Array.isArray(l) ? l.filter((x) => typeof x === 'string') : []);
    return { urut: teks(t.urut), sembunyi: teks(t.sembunyi) };
  } catch { return { urut: [], sembunyi: [] }; }
}
const simpanTata = () => ingat('meja', tata.urut.length || tata.sembunyi.length ? JSON.stringify(tata) : '');

// urutkan memberi urutan semua widget: yang sudah pernah diatur mengikuti simpanan, yang baru muncul
// (misalnya penyimpanan tambahan) ditaruh sesudah tetangganya di urutan bawaan.
function urutkan(bawaan) {
  const out = tata.urut.filter((k) => bawaan.includes(k));
  bawaan.forEach((k, i) => {
    if (out.includes(k)) return;
    const sebelum = bawaan.slice(0, i).reverse().find((x) => out.includes(x));
    out.splice(sebelum ? out.indexOf(sebelum) + 1 : 0, 0, k);
  });
  return out;
}

// catatUrut menyimpan urutan widget yang terlihat. Yang sedang tidak terlihat tetap di tempat lamanya.
function catatUrut(terlihat) {
  const antre = [...terlihat], baru = urutkan([...kenal.keys()]).map((k) => (terlihat.includes(k) ? antre.shift() : k));
  tata.urut = [...baru, ...tata.urut.filter((k) => !baru.includes(k))]; // yang sedang tidak ada di STB, misalnya flashdisk yang dicabut, tetap diingat
  simpanTata();
}
const diLayar = (kisi) => [...kisi.children].filter((x) => x.classList.contains('widget')).map((x) => x.dataset.k);

function sembunyikan(k) {
  if (!tata.sembunyi.includes(k)) tata.sembunyi.push(k);
  simpanTata();
  lukis();
}
function munculkan(k) {
  tata.sembunyi = tata.sembunyi.filter((x) => x !== k);
  simpanTata();
  lukis();
}
// diam: hanya mengganti keadaannya, tanpa menggambar ulang. Dipakai saat Ringkasan ditinggalkan.
export function aturWidget(nyala, diam) {
  mengatur = nyala;
  if (!diam) lukis();
}
export const menyeret = () => seret !== null;

// pindahHalus mengubah susunan lalu meluncurkan widget lain ke tempat barunya, supaya perpindahannya terbaca.
// Luncuran yang belum selesai diteruskan dari tempat widget itu sedang terlihat, tidak diulang dari awal.
const luncur = new WeakMap();
function pindahHalus(kisi, ubah) {
  const anak = [...kisi.children].filter((x) => x.classList.contains('widget') && !x.classList.contains('diseret')), lama = anak.map((x) => x.getBoundingClientRect());
  ubah();
  for (const x of anak) luncur.get(x)?.cancel();
  if (tenang()) return;
  anak.forEach((x, i) => {
    const b = x.getBoundingClientRect(), dx = lama[i].left - b.left, dy = lama[i].top - b.top;
    if (Math.abs(dx) < 0.5 && Math.abs(dy) < 0.5) return;
    luncur.set(x, x.animate([{ transform: `translate(${dx}px, ${dy}px)` }, { transform: 'none' }], { duration: 200, easing: 'cubic-bezier(.2, .8, .3, 1)' }));
  });
}

// langkah memindahkan widget satu tempat ke kiri atau kanan. Untuk keyboard dan layar yang sulit dipakai menggeser.
function langkah(e, arah) {
  const w = e.currentTarget.closest('.widget'), kisi = w.parentNode, tetangga = arah < 0 ? w.previousElementSibling : w.nextElementSibling;
  if (!tetangga?.classList.contains('widget')) return;
  pindahHalus(kisi, () => (arah < 0 ? tetangga.before(w) : tetangga.after(w)));
  catatUrut(diLayar(kisi));
  e.currentTarget.focus();
}

// papan menyusun widget Ringkasan. Tiap widget: { k, judul, u (ukuran), kelas, kepala (isi kanan judul, false = tanpa judul), isi, wajib }.
export function papan(daftar) {
  kenal.clear();
  for (const w of daftar) kenal.set(w.k, w);
  const urut = urutkan(daftar.map((w) => w.k)), tampak = urut.filter((k) => kenal.get(k).wajib || !tata.sembunyi.includes(k));
  const simpanan = urut.filter((k) => !tampak.includes(k));
  const bungkus = (w) => h('section.widget' + (w.u ? '.' + w.u : '') + (w.kelas ? '.' + w.kelas : ''), { kunci: w.k, 'aria-label': w.judul },
    w.kepala !== false && h('header', null, h('h2', null, w.judul), w.kepala), w.isi,
    // Tombol atur ditaruh paling akhir, supaya isi widget tidak ikut dibuat ulang saat mode atur dibuka atau ditutup.
    mengatur && h('div.alat-widget', { kunci: 'alat' },
      !w.wajib && h('button.buang', { type: 'button', 'aria-label': tj`Sembunyikan widget ${w.judul}`, title: tj('Sembunyikan'), onclick: () => sembunyikan(w.k) }, ikon('kurang')),
      h('button.ke-kiri', { type: 'button', 'aria-label': tj`Pindahkan widget ${w.judul} ke depan`, title: tj('Pindah ke depan'), onclick: (e) => langkah(e, -1) }, ikon('kiri')),
      h('button', { type: 'button', 'aria-label': tj`Pindahkan widget ${w.judul} ke belakang`, title: tj('Pindah ke belakang'), onclick: (e) => langkah(e, 1) }, ikon('kanan'))));
  return [
    h('div.kisi' + (mengatur ? '.atur' : ''), { kunci: 'kisi', onpointerdown: mulaiSeret, ontouchmove: (e) => { if (seret) e.preventDefault(); }, ondragstart: (e) => e.preventDefault() }, tampak.map((k) => bungkus(kenal.get(k)))),
    mengatur
      ? h('div.laci.kaca', { kunci: 'laci', role: 'group', 'aria-label': tj('Mengatur widget') },
        h('p', null, h('strong', null, tj('Mengatur widget. ')), tj('Geser widget ke tempat yang kamu mau, atau pakai panah di pojoknya. Tombol minus menyembunyikannya.')),
        h('div.deret', null, simpanan.map((k) => tombol(kenal.get(k).judul, () => munculkan(k), { ikon: 'tambah', jenis: 'ringkas', 'aria-label': tj`Tampilkan widget ${kenal.get(k).judul}` })),
          tombol(tj('Susunan awal'), () => { tata = { urut: [], sembunyi: [] }; simpanTata(); lukis(); }, { ikon: 'ulang', jenis: 'ringkas', 'aria-label': tj('Kembalikan susunan awal') }), tombol(tj('Selesai'), () => aturWidget(false), { jenis: 'utama ringkas' })))
      : h('div.kaki-meja', { kunci: 'kaki' },
        h('button.pil.kaca', { type: 'button', onclick: () => aturWidget(true) }, ikon('widget'), tj('Atur widget')),
        h('button.pil.kaca', { type: 'button', onclick: bukaLatar }, ikon('latar'), tj('Ganti latar'))),
  ];
}

// menuMeja adalah menu klik kanan di Ringkasan. Di atas tautan dan isian, menu browser yang muncul seperti biasa.
export function menuMeja(e) {
  if (e.target.closest('a, button, input, textarea, select, summary, .lukisan, dialog')) return;
  e.preventDefault();
  const w = kenal.get(e.target.closest('.kisi > .widget')?.dataset.k), butir = [];
  if (w && !w.wajib) butir.push([tj`Sembunyikan widget ${w.judul}`, () => sembunyikan(w.k), { ikon: 'kurang' }], null);
  butir.push([mengatur ? tj('Selesai mengatur widget') : tj('Atur widget…'), () => aturWidget(!mengatur), { ikon: 'widget' }], [tj('Ganti latar…'), bukaLatar, { ikon: 'latar' }]);
  menuApung({ x: e.clientX, y: e.clientY }, butir);
}

// ---- menggeser widget ----

// Dengan mouse, widget terangkat setelah digeser beberapa piksel. Dengan jari, widget ditahan sebentar dulu,
// supaya menggulir halaman tetap bisa seperti biasa.
function mulaiSeret(e) {
  if (seret || !e.isPrimary || e.button !== 0) return;
  const kisi = e.currentTarget, w = e.target.closest('.widget');
  if (!w || w.parentNode !== kisi || e.target.closest(mengatur ? '.alat-widget' : TAK_SERET)) return;
  const jari = e.pointerType !== 'mouse', awal = { x: e.clientX, y: e.clientY };
  let s = null, tunggu = 0, bingkai = 0;

  const isi = kisi.closest('.isi');
  const wadah = () => (isi && getComputedStyle(isi).overflowY === 'auto' ? isi : document.scrollingElement); // di PC yang bergulir isi jendelanya, di HP halamannya
  const taruhCelah = (i) => (i < s.lain.length ? s.lain[i].before(s.celah) : kisi.append(s.celah));

  // ukurTempat mencoba celah di tiap urutan yang mungkin dan mencatat titik tengahnya, diukur dari pojok kisi.
  // Selama menggeser, widget lain tidak berganti urutan, jadi cukup diukur sekali. Sesudah itu memilih tempat
  // tinggal hitungan saja, tanpa menata ulang halaman di tiap gerakan.
  const ukurTempat = () => {
    const g = wadah(), gulir = g.scrollTop;
    s.tempat = Array.from({ length: s.lain.length + 1 }, (_, i) => {
      taruhCelah(i);
      const k = kisi.getBoundingClientRect(), c = s.celah.getBoundingClientRect();
      return { x: c.left + c.width / 2 - k.left, y: c.top + c.height / 2 - k.top };
    });
    taruhCelah(s.di);
    g.scrollTop = gulir; // tinggi kisi sempat berubah-ubah saat dicoba
    s.lebarKisi = kisi.clientWidth;
  };

  const angkat = (x, y) => {
    const r = w.getBoundingClientRect(), celah = h('div.celah'), semua = [...kisi.children];
    for (const u of UKURAN) if (w.classList.contains(u)) celah.classList.add(u);
    celah.style.minHeight = px(r.height);
    for (const [k, v] of [['left', r.left], ['top', r.top], ['width', r.width], ['height', r.height]]) w.style.setProperty(k, px(v));
    w.classList.add('diseret');
    akar.classList.add('menyeret');
    getSelection()?.removeAllRanges(); // teks yang ikut terpilih saat mulai menggeser
    if (!jari) try { kisi.setPointerCapture(e.pointerId); } catch { /* penunjuknya sudah lepas */ }
    else navigator.vibrate?.(12);
    seret = s = { celah, lain: semua.filter((el) => el !== w), di: semua.indexOf(w), dx: x - r.left, dy: y - r.top, lebar: r.width, tinggi: r.height, x, y, kunci: 0 };
    ukurTempat();
  };

  // cariTempat memilih tempat yang paling dekat dengan tengah widget yang sedang dibawa, supaya celahnya selalu
  // ada di bawah widget itu dan widget lain menyingkir dari sana. Tempat yang sekarang diberi sedikit kelonggaran
  // supaya celah tidak berpindah bolak-balik di perbatasan. Sesudah itu halaman digulir kalau penunjuk ada di tepi layar.
  const cariTempat = () => {
    bingkai = 0;
    if (!s) return;
    const kini = performance.now(), terkunci = kini < s.kunci; // terkunci: widget lain masih meluncur
    if (!terkunci) {
      if (kisi.clientWidth !== s.lebarKisi) ukurTempat(); // layar diputar atau jendela diubah ukurannya
      const k = kisi.getBoundingClientRect(), tx = s.x - s.dx + s.lebar / 2 - k.left, ty = s.y - s.dy + s.tinggi / 2 - k.top;
      let pilih = s.di, dekat = Infinity;
      s.tempat.forEach((t, i) => {
        const d = Math.hypot(t.x - tx, t.y - ty) - (i === s.di ? 16 : 0);
        if (d < dekat) { dekat = d; pilih = i; }
      });
      if (pilih !== s.di) {
        s.di = pilih;
        pindahHalus(kisi, () => taruhCelah(pilih));
        s.kunci = kini + 130;
      }
    }
    const g = wadah(), atas = g === isi ? isi.getBoundingClientRect().top : 0, laju = s.y < atas + 70 ? -14 : s.y > innerHeight - 100 ? 14 : 0, dulu = g.scrollTop;
    if (laju) g.scrollTop += laju;
    if (terkunci || g.scrollTop !== dulu) bingkai = requestAnimationFrame(cariTempat);
  };

  const gerak = (ev) => {
    if (ev.pointerId !== e.pointerId) return;
    if (!s) {
      const jauh = Math.hypot(ev.clientX - awal.x, ev.clientY - awal.y);
      if (jari) { if (jauh > 8) bersih(); return; } // jarinya sudah bergerak: itu menggulir, bukan menggeser widget
      if (jauh < 6) return;
      angkat(ev.clientX, ev.clientY);
    }
    s.x = ev.clientX;
    s.y = ev.clientY;
    w.style.setProperty('left', px(s.x - s.dx));
    w.style.setProperty('top', px(s.y - s.dy));
    bingkai ||= requestAnimationFrame(cariTempat);
  };

  const taruh = (jadi) => {
    const dari = w.getBoundingClientRect();
    for (const k of ['left', 'top', 'width', 'height']) w.style.removeProperty(k);
    w.classList.remove('diseret');
    akar.classList.remove('menyeret');
    if (jadi) s.celah.replaceWith(w); else s.celah.remove(); // dibatalkan: widget tetap di tempat asalnya
    const ke = w.getBoundingClientRect();
    if (!tenang()) w.animate([{ transform: `translate(${dari.left - ke.left}px, ${dari.top - ke.top}px)`, zIndex: 5 }, { transform: 'none', zIndex: 5 }], { duration: 180, easing: 'cubic-bezier(.2, .8, .3, 1)' });
    if (jadi) catatUrut(diLayar(kisi));
    // Klik yang menyusul lepasnya tombol tidak boleh membuka tautan di bawah penunjuk.
    const telan = (ev) => { ev.preventDefault(); ev.stopPropagation(); };
    addEventListener('click', telan, { capture: true, once: true });
    setTimeout(() => removeEventListener('click', telan, true), 350);
  };

  const lepas = (ev) => { if (ev.pointerId === e.pointerId) bersih(ev.type === 'pointerup'); };
  const tombolBatal = (ev) => { if (ev.key === 'Escape') bersih(false); };
  const tanpaMenu = (ev) => { ev.preventDefault(); ev.stopPropagation(); }; // tahan lama di HP tidak membuka menu browser

  function bersih(jadi) {
    clearTimeout(tunggu);
    cancelAnimationFrame(bingkai);
    removeEventListener('pointermove', gerak);
    removeEventListener('pointerup', lepas);
    removeEventListener('pointercancel', lepas);
    removeEventListener('keydown', tombolBatal);
    if (jari) removeEventListener('contextmenu', tanpaMenu, true);
    if (s) taruh(jadi);
    seret = s = null;
  }

  addEventListener('pointermove', gerak);
  addEventListener('pointerup', lepas);
  addEventListener('pointercancel', lepas);
  addEventListener('keydown', tombolBatal);
  if (jari) {
    addEventListener('contextmenu', tanpaMenu, true);
    tunggu = setTimeout(() => angkat(awal.x, awal.y), 320);
  }
}
