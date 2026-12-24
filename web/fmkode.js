// Ruang sunting AzzrFileManager: beberapa berkas terbuka sebagai tab, penjelajah folder di samping, dan bilah
// keterangan di bawah. Semuanya di browser; server hanya dipanggil saat membuka folder, membuka berkas, dan menyimpan.
import { tj } from './bahasa.js';
import { h, ikon, tombol, ukuran } from './dom.js';
import { en } from './bagian.js';
import { kabar, kerjakan, lembar, minta, segarkan, tanya } from './inti.js';
import { editor } from './editor.js';

const MAKS_TAB = 12; // tiap tab menyimpan isi berkasnya di memori browser
const NAMA_BAHASA = { json: 'JSON', sql: 'SQL', kode: tj('Kode'), skrip: tj('Skrip'), polos: tj('Teks') };
let ruang = null; // { L, tab: [], aktif, folder, isiFolder, el: {} }

const namaDari = (jalur) => jalur.slice(jalur.lastIndexOf('/') + 1);
const indukDari = (jalur) => jalur.slice(0, Math.max(0, jalur.lastIndexOf('/')));

// bukaKode membuka satu berkas di ruang sunting. bahasa: pewarnaan untuk berkas ini, ubah: boleh disimpan atau tidak,
// unduh(jalur) dan buka(jalur): cara mengunduh dan membuka berkas lain dari penjelajah (aturannya ada di fm.js).
export async function bukaKode(jalur, { bahasa, ubah, unduh, buka }) {
  if (!ruang) buatRuang(unduh, buka);
  const R = ruang, ada = R.tab.find((t) => t.jalur === jalur);
  if (ada) return aktifkan(ada);
  if (R.tab.length >= MAKS_TAB) return kabar('gagal', tj('Terlalu banyak tab'), tj`Paling banyak ${MAKS_TAB} berkas terbuka sekaligus. Tutup salah satu dulu.`);
  let d;
  try {
    d = await minta('GET', 'fm/isi?jalur=' + en(jalur));
  } catch (e) {
    kabar('gagal', namaDari(jalur) + tj(' tidak bisa dibuka'), [413, 415].includes(e.status) ? e.message + tj('. Berkas seperti ini bisa diunduh.') : e.message, 9000);
    if (ruang === R && !R.tab.length) R.L.tutup();
    return;
  }
  if (ruang !== R) return; // ruangnya keburu ditutup
  const ed = editor({ nilai: d.isi, bahasa, baris: 24, label: tj('Isi ') + jalur, bisaRapikan: bahasa === 'json' });
  const t = { jalur, nama: namaDari(jalur), ed, bahasa, ubah, kotor: false, ukuran: d.ukuran };
  ed.area.readOnly = !ubah;
  ed.area.addEventListener('input', () => { if (!t.kotor) { t.kotor = true; gambarTab(); gambarKaki(); } });
  ed.area.setSelectionRange(0, 0); // mulai dari baris pertama, bukan dari ujung berkas
  R.tab.push(t);
  if (!R.folder) bukaFolder(indukDari(jalur));
  aktifkan(t);
}

function buatRuang(unduh, buka) {
  const R = ruang = { tab: [], aktif: null, folder: '', isiFolder: null, unduh, buka, el: {} };
  R.L = lembar(tj('Penyunting'), {
    keras: true,
    tutup: () => { if (ruang === R) ruang = null; if (document.fullscreenElement) document.exitFullscreen().catch(() => {}); },
    jaga: () => { const n = R.tab.filter((t) => t.kotor).length; return n > 0 && tj`${n} berkas belum disimpan.`; },
  });
  R.L.badan.parentElement.classList.add('lebar', 'kode');
  Object.assign(R.el, { samping: h('nav.kode-samping', { 'aria-label': tj('Penjelajah folder') }), tab: h('div.kode-tab', { role: 'tablist', 'aria-label': tj('Berkas terbuka') }), wadah: h('div.kode-wadah'), kaki: h('div.kode-kaki') });
  // Layar penuh: lembarnya melebar selebar jendela, dan browser diminta masuk mode layar penuh kalau diizinkan.
  const kotak = R.L.badan.parentElement;
  const tPenuh = tombol(tj('Layar penuh'), async () => {
    const penuh = kotak.classList.toggle('penuh');
    tPenuh.lastChild.textContent = penuh ? tj('Kecilkan', 'penyunting') : tj('Layar penuh');
    try {
      if (penuh) await document.documentElement.requestFullscreen?.();
      else if (document.fullscreenElement) await document.exitFullscreen();
    } catch { /* browser menolak: lembar tetap melebar selebar jendela */ }
    R.aktif?.ed.fokus();
  }, { jenis: 'polos ringkas', title: tj('Penyunting memenuhi layar') });
  R.L.isi(h('div.kode', null, R.el.samping, h('div.kode-utama', null, h('div.kode-atas', null, R.el.tab, tPenuh), R.el.wadah, R.el.kaki)));
  R.L.badan.parentElement.addEventListener('keydown', (e) => {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') { e.preventDefault(); simpan(); }
  });
}

function aktifkan(t) {
  const R = ruang;
  R.aktif = t;
  R.el.wadah.replaceChildren(t ? t.ed.el : h('p.kosong-kode.redup', null, tj('Pilih berkas di penjelajah untuk membukanya.')));
  R.L.judul(t ? t.nama : tj('Penyunting'));
  gambarTab();
  gambarKaki();
  gambarSamping();
  t?.ed.fokus();
}

async function tutupTab(t) {
  const R = ruang;
  if (t.kotor && !await tanya({ judul: tj`Tutup ${t.nama} tanpa menyimpan?`, isi: tj('Perubahan di berkas ini belum disimpan.'), ya: tj('Tutup'), jenis: 'bahaya' })) return;
  if (ruang !== R) return;
  const i = R.tab.indexOf(t);
  R.tab.splice(i, 1);
  if (!R.tab.length) return R.L.tutup();
  if (R.aktif === t) aktifkan(R.tab[Math.min(i, R.tab.length - 1)]);
  else gambarTab();
}

function simpan(tombolnya) {
  const R = ruang, t = R?.aktif;
  if (!t || !t.ubah) return;
  return kerjakan(tombolnya || R.el.kaki.querySelector('.utama'), async () => {
    const r = await minta('PUT', 'fm/isi', { jalur: t.jalur, isi: t.ed.nilai });
    t.kotor = false;
    t.ukuran = r.ukuran;
    kabar('selesai', r.pesan);
    if (ruang === R) { gambarTab(); gambarKaki(); }
    segarkan();
  });
}

function gambarTab() {
  const R = ruang;
  R.el.tab.replaceChildren(...R.tab.map((t) => h('div.kode-tab-butir' + (t === R.aktif ? '.kini' : ''), null,
    h('button.kode-tab-nama', { type: 'button', role: 'tab', 'aria-selected': String(t === R.aktif), title: t.jalur, onclick: () => aktifkan(t) },
      t.kotor && h('span.kode-kotor', { title: tj('Belum disimpan') }, '●'), t.nama),
    h('button.kode-tab-tutup', { type: 'button', 'aria-label': tj('Tutup ') + t.nama, onclick: () => tutupTab(t) }, ikon('tutup')))));
}

function gambarKaki() {
  const R = ruang, t = R.aktif;
  if (!t) return R.el.kaki.replaceChildren();
  R.el.kaki.replaceChildren(
    h('span.kode-letak.kecil.redup', { title: t.jalur }, t.jalur, ' · ', NAMA_BAHASA[t.bahasa] || tj('Teks'), ' · ', ukuran(t.ukuran), !t.ubah && tj(' · hanya baca'), t.kotor && tj(' · belum disimpan')),
    h('span.kode-aksi', null, tombol(tj('Unduh'), () => R.unduh(t.jalur), { ikon: 'unduh', jenis: 'ringkas' }),
      t.ubah && tombol(tj('Simpan'), (e) => simpan(e.currentTarget), { jenis: 'utama ringkas', title: tj('Ctrl+S') })));
}

async function bukaFolder(jalur) {
  const R = ruang;
  R.folder = jalur;
  R.isiFolder = null;
  gambarSamping();
  try {
    const d = await minta('GET', 'fm?jalur=' + en(jalur));
    if (ruang !== R || R.folder !== jalur) return;
    R.isiFolder = d.isi;
  } catch (e) {
    if (ruang !== R || R.folder !== jalur) return;
    R.isiFolder = [];
    kabar('gagal', tj('Folder tidak bisa dibuka'), e.message);
  }
  gambarSamping();
}

function gambarSamping() {
  const R = ruang, buka = new Set(R.tab.map((t) => t.jalur));
  const baris = (teks, gambar, klik, kelas = '') => h('li', null, h('button.kode-butir' + kelas, { type: 'button', title: teks, onclick: klik }, ikon(gambar), h('span', null, teks)));
  R.el.samping.replaceChildren(
    h('p.kode-folder.kecil', { title: R.folder }, R.folder || tj('Berkas')),
    h('ul', null,
      R.folder && baris('..', 'fm', () => bukaFolder(indukDari(R.folder))),
      !R.isiFolder ? h('li.kecil.redup', null, tj('Memuat')) : R.isiFolder.map((b) => {
        const j = R.folder ? R.folder + '/' + b.nama : b.nama;
        return b.folder ? baris(b.nama, 'fm', () => bukaFolder(j)) : baris(b.nama, 'dok', () => R.buka(j), (j === R.aktif?.jalur ? '.kini' : '') + (buka.has(j) ? '.terbuka' : ''));
      })));
}
