// Kerangka panel: menu, perpindahan halaman, dan pembaruan berkala.
import { h, ikon, tambal } from './dom.js';
import { hidup, kepala, kosong, menuBawah, terpasang } from './bagian.js';
import { gerbang, halaman, keluar, menuTambahan } from './halaman.js';
import { info, kotakGalat, memuat, minta, pantauYangJalan } from './inti.js';
import { panduan } from './panduan.js';
import { tawarkanPembaruan } from './plugin.js';

const akar = document.getElementById('akar');
let isi, pita, kini = null, jam, lembarnya = null, giliran = 0, sebelumnya = '', menyiapkan = false;

function baca() {
  let l = [];
  try { l = location.hash.replace(/^#\/?/, '').split('/').map(decodeURIComponent); } catch { /* alamat rusak: ke ringkasan */ }
  const nama = Object.hasOwn(halaman, l[0]) ? l[0] : 'ringkasan';
  return { nama, kunci: l.slice(1).join('/') };
}

function menu(daftar, di) {
  return daftar.map((k) => h('a', { href: '#/' + k, 'aria-current': k === di && 'page' }, ikon(halaman[k].ikon || k), h('span', null, halaman[k].judul)));
}

function susunKerangka() {
  const merek = () => h('a.merek', { href: '#/ringkasan' }, h('img', { src: '/ikon.svg', alt: '', width: 28, height: 28 }), 'AzzuraPanel');
  isi = h('main.isi', { tabindex: '-1' });
  pita = h('div');
  akar.replaceChildren(h('div.kerangka', null,
    h('aside.sisi', null, merek(), h('nav', { 'aria-label': 'Menu utama', id: 'menu-sisi' }), h('p.kaki', null, info.host, h('br'), `versi ${info.versi}`, h('br'), h('button.tombol.polos.ringkas', { type: 'button', onclick: keluar, gaya: { color: 'inherit', margin: '.5rem 0 0 -.75rem' } }, 'Keluar'))),
    h('div', null, h('header.atas', null, merek(), h('span.host', null, info.host)), pita, isi),
    h('nav.bawah', { 'aria-label': 'Menu utama', id: 'menu-bawah' })));
  tandaiSambungan(true);
}

function tandaiSambungan(ok) {
  pita?.replaceChildren(...[!ok && h('div.pita', { role: 'status' }, ikon('awas'), 'STB tidak bisa dihubungi. Mencoba lagi.'), info.demo && h('div.pita', null, 'Mode demo: semua data di sini hanya contoh.')].filter(Boolean));
}

function pasangMenu(nama) {
  const di = halaman[nama].induk || nama, bawah = menuBawah();
  document.getElementById('menu-sisi').replaceChildren(...menu(['ringkasan', 'aplikasi', 'database', 'container', 'domain', 'layanan'].filter(hidup), di), ...menu(menuTambahan(), di), h('hr'), ...menu(['plugin', 'api', 'riwayat', 'pengaturan'], di));
  document.getElementById('menu-bawah').replaceChildren(...menu(bawah, bawah.includes(di) ? di : 'lainnya'));
}

const nyala = (nama) => hidup(halaman[nama].induk || nama);
// Halaman milik plugin hanya terbuka selama pluginnya terpasang dan aktif.
const lengkap = (nama) => !halaman[nama].plugin || terpasang(halaman[nama].plugin);

async function perbarui(nomor) {
  clearTimeout(jam);
  const H = halaman[kini];
  if (!nyala(kini)) {
    return void isi.replaceChildren(h('div', { 'data-isi': kini + '-mati' }, kepala(halaman[H.induk || kini].judul), kosong('Bagian ini sedang mati', 'Bagian yang mati tidak memakai RAM. Datanya tetap ada dan bisa dinyalakan lagi kapan saja.', h('a.tombol.utama', { href: '#/plugin' }, 'Buka halaman Plugin'))));
  }
  if (!lengkap(kini)) {
    return void isi.replaceChildren(h('div', { 'data-isi': kini + '-lepas' }, kepala(H.judul), kosong('Plugin halaman ini belum aktif', 'Halaman ini milik plugin yang belum dipasang atau sedang dimatikan. Selama begitu, ia tidak memakai apa pun di STB.', h('a.tombol.utama', { href: '#/katalog' }, 'Buka daftar plugin'))));
  }
  try {
    const data = await H.muat();
    if (nomor !== giliran) return;
    const baru = h('div', { 'data-isi': kini }, H.tampil(data));
    // Formulir di Pengaturan tidak digambar ulang, supaya ketikan tidak hilang.
    if (isi.firstElementChild?.dataset.isi === kini && H.jeda) tambal(isi.firstElementChild, baru);
    else if (isi.firstElementChild?.dataset.isi !== kini) isi.replaceChildren(baru);
    H.pasca?.(isi, data);
  } catch (e) {
    if (nomor !== giliran) return;
    if (e.status !== 401 && isi.firstElementChild?.dataset.isi !== kini) isi.replaceChildren(h('div', null, h('div.kepala', null, h('h1', null, H.judul)), kotakGalat(e.message, () => perbarui(nomor))));
    if (!(e instanceof Error) || e.status === undefined) console.error(e);
  }
  if (nomor === giliran && (H.jeda || isi.querySelector('.galat'))) jam = setTimeout(() => (document.hidden ? null : perbarui(giliran)), H.jeda || 5000);
}

function pindah() {
  const { nama, kunci } = baca(), H = halaman[nama];
  if (kini !== nama) {
    kini = nama;
    giliran++;
    pasangMenu(nama);
    isi.replaceChildren(memuat());
    scrollTo(0, 0);
    if (sebelumnya) isi.focus({ preventScroll: true });
    perbarui(giliran);
  }
  document.title = (kunci && !['baru', 'sambung', 'tambah'].includes(kunci) ? kunci + ' · ' : '') + H.judul + ' · AzzuraPanel';
  if (lembarnya && lembarnya.kunci !== nama + '/' + kunci) {
    const L = lembarnya;
    lembarnya = null;
    L.lembar.tutup();
  }
  if (kunci && H.lembar && !lembarnya && nyala(nama) && lengkap(nama)) {
    const alamat = nama + '/' + kunci, asal = sebelumnya;
    lembarnya = { kunci: alamat, lembar: H.lembar(kunci, () => {
      if (lembarnya?.kunci !== alamat) return; // ditutup karena pindah halaman
      lembarnya = null;
      // Kembali ke halaman asal, jadi tombol kembali di HP tidak membuka lembar yang sama lagi.
      if (asal === nama) history.back();
      else location.replace('#/' + nama);
    }) };
  }
  sebelumnya = nama + (kunci && '/' + kunci);
}

let ulangPanduan = false; // wizard dibuka lagi dari Pengaturan
async function mulai() {
  let s;
  try {
    s = await minta('GET', 'saya');
  } catch (e) {
    akar.replaceChildren(h('main.isi', null, kotakGalat(e.message, mulai)));
    return void setTimeout(() => akar.querySelector('.galat') && mulai(), 4000);
  }
  Object.assign(info, s);
  menyiapkan = !s.siap || (s.masuk && (s.panduan || ulangPanduan));
  if (!s.masuk || menyiapkan) {
    clearTimeout(jam);
    giliran++;
    kini = null;
    document.querySelectorAll('dialog').forEach((d) => d.tutup());
    document.title = 'AzzuraPanel';
    akar.replaceChildren(menyiapkan ? panduan(s.masuk, () => { ulangPanduan = false; return mulai(); }) : gerbang(mulai));
    return;
  }
  kini = null;
  sebelumnya = '';
  susunKerangka();
  pindah();
  pantauYangJalan();
  tawarkanPembaruan();
}

addEventListener('hashchange', () => kini && pindah());
addEventListener('segarkan', () => kini && perbarui(giliran));
addEventListener('menu', () => { if (kini) { pasangMenu(kini); perbarui(giliran); } });
addEventListener('sambungan', (e) => tandaiSambungan(e.detail));
addEventListener('keluar', () => (kini || menyiapkan) && mulai());
addEventListener('panduan', () => { ulangPanduan = true; mulai(); });
document.addEventListener('visibilitychange', () => { if (!document.hidden && kini && halaman[kini].jeda) perbarui(giliran); });
mulai();
