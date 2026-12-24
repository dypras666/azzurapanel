// Kerangka panel: bar menu, dok, jendela halaman, perpindahan halaman, dan pembaruan berkala.
import { h, ikon, tambal } from './dom.js';
import { hidup, kepala, kosong, menuBawah, terpasang } from './bagian.js';
import { gerbang, halaman, keluar, menuTambahan } from './halaman.js';
import { info, kotakGalat, memuat, minta, pantauYangJalan } from './inti.js';
import { aturWidget, bukaLatar, ingat, ingatan, menuApung, menuMeja, pakaiTema, temaKini, warnaApp } from './meja.js';
import { panduan } from './panduan.js';
import { tawarkanPembaruan } from './plugin.js';

const akar = document.getElementById('akar');
let isi, pita, rangka, judulBilah, judulJendela, jamBilah, kini = null, jam, jamDetak, lembarnya = null, giliran = 0, sebelumnya = '', menyiapkan = false, terakhir = null;

function baca() {
  let l = [];
  try { l = location.hash.replace(/^#\/?/, '').split('/').map(decodeURIComponent); } catch { /* alamat rusak: ke ringkasan */ }
  const nama = Object.hasOwn(halaman, l[0]) ? l[0] : 'ringkasan';
  return { nama, kunci: l.slice(1).join('/') };
}

// Tiap halaman tampil di dok sebagai lambang aplikasi. Namanya muncul saat ditunjuk, dan selalu terbaca pembaca layar.
function menu(daftar, di) {
  return daftar.map((k) => h('a', { href: '#/' + k, 'aria-current': k === di && 'page' }, h('span.app.w-' + warnaApp(k), null, ikon(halaman[k].ikon || k)), h('span.nama', null, halaman[k].judul)));
}

const keMeja = () => { location.hash = '#/ringkasan'; };
const bukaAtur = () => { aturWidget(true); keMeja(); };
function gantiPenuh() {
  ingat('jendela', rangka.classList.toggle('penuh') ? 'penuh' : '');
}

// Menu di lambang panel, seperti menu di pojok kiri atas desktop.
function menuPanel(e) {
  const t = temaKini();
  menuApung(e.currentTarget, [
    `AzzuraPanel ${info.versi} di ${info.host}`,
    null,
    ['Ganti latar…', bukaLatar, { ikon: 'latar' }],
    ['Atur widget…', bukaAtur, { ikon: 'widget' }],
    null,
    'Tema',
    ...[['', 'Ikuti perangkat'], ['terang', 'Terang'], ['gelap', 'Gelap']].map(([k, nama]) => [nama, () => pakaiTema(k), { centang: k === t }]),
    null,
    ['Pengaturan', () => { location.hash = '#/pengaturan'; }, { ikon: 'pengaturan' }],
    ['Keluar', () => keluar({ currentTarget: null }), { ikon: 'keluar' }],
  ]);
}

const HARI = ['Min', 'Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab'], BULAN = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des'];
// Jam di bar menu digambar ulang semenit sekali, tepat saat menitnya berganti.
function detak() {
  clearTimeout(jamDetak);
  const t = new Date(), dua = (n) => String(n).padStart(2, '0');
  jamBilah.replaceChildren(h('span.hari', null, `${HARI[t.getDay()]} ${t.getDate()} ${BULAN[t.getMonth()]}\u2002`), `${dua(t.getHours())}.${dua(t.getMinutes())}`);
  jamDetak = setTimeout(detak, 60000 - (Date.now() % 60000) + 50);
}

function susunKerangka() {
  isi = h('main.isi', { tabindex: '-1', oncontextmenu: (e) => { if (kini === 'ringkasan' && nyala(kini)) menuMeja(e); } });
  pita = h('div.pita-wadah');
  judulBilah = h('strong.bilah-judul');
  judulJendela = h('span.judul-jendela');
  jamBilah = h('time.bilah-jam');
  rangka = h('div.kerangka' + (ingatan('jendela') === 'penuh' ? '.penuh' : ''), null,
    h('header.bilah', null,
      h('button', { type: 'button', 'aria-label': 'Menu panel', title: 'Menu panel', 'aria-haspopup': 'menu', 'aria-expanded': 'false', onclick: menuPanel }, h('img', { src: '/ikon.svg', alt: '', width: 20, height: 20 })),
      judulBilah, h('span.bilah-host', null, info.host),
      h('button', { type: 'button', 'aria-label': 'Ganti latar', title: 'Ganti latar', onclick: bukaLatar }, ikon('latar')),
      jamBilah),
    pita,
    h('div.jendela', null,
      // Batang judul jendela: tutup dan kecilkan kembali ke meja, tombol hijau untuk layar penuh.
      h('div.batang-jendela', { ondblclick: (e) => { if (!e.target.closest('button')) gantiPenuh(); } },
        h('div.lampu', null,
          h('button.l-tutup', { type: 'button', 'aria-label': 'Tutup jendela dan kembali ke meja', title: 'Tutup', onclick: keMeja }),
          h('button.l-kecil', { type: 'button', 'aria-label': 'Kecilkan jendela ke dok', title: 'Kecilkan', onclick: keMeja }),
          h('button.l-besar', { type: 'button', 'aria-label': 'Layar penuh', title: 'Layar penuh', onclick: gantiPenuh })),
        judulJendela),
      isi),
    h('nav.dok.kaca', { 'aria-label': 'Menu utama', id: 'menu-dok' }),
    h('nav.bawah.kaca', { 'aria-label': 'Menu utama', id: 'menu-bawah' }));
  akar.replaceChildren(rangka);
  detak();
  tandaiSambungan(true);
}

function tandaiSambungan(ok) {
  pita?.replaceChildren(...[!ok && h('div.pita', { role: 'status' }, ikon('awas'), 'STB tidak bisa dihubungi. Mencoba lagi.'), info.demo && h('div.pita', null, 'Mode demo: semua data di sini hanya contoh.')].filter(Boolean));
}

function pasangMenu(nama) {
  const di = halaman[nama].induk || nama, bawah = menuBawah();
  document.getElementById('menu-dok').replaceChildren(...menu(['ringkasan', 'aplikasi', 'database', 'container', 'domain', 'layanan'].filter(hidup), di), ...menu(menuTambahan(), di), h('hr'), ...menu(['plugin', 'api', 'riwayat', 'pengaturan'], di));
  document.getElementById('menu-bawah').replaceChildren(...menu(bawah, bawah.includes(di) ? di : 'lainnya'));
}

const nyala = (nama) => hidup(halaman[nama].induk || nama);
// Halaman milik plugin hanya terbuka selama pluginnya terpasang dan aktif.
const lengkap = (nama) => !halaman[nama].plugin || terpasang(halaman[nama].plugin);

function lukis(data) {
  const H = halaman[kini], baru = h('div', { 'data-isi': kini }, H.tampil(data));
  // Formulir di Pengaturan tidak digambar ulang, supaya ketikan tidak hilang.
  if (isi.firstElementChild?.dataset.isi === kini && H.jeda) tambal(isi.firstElementChild, baru);
  else if (isi.firstElementChild?.dataset.isi !== kini) isi.replaceChildren(baru);
  H.pasca?.(isi, data);
}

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
    terakhir = { nama: kini, data };
    if (!H.tahan?.()) lukis(data); // misalnya selama widget sedang digeser, tampilannya tidak diganti dulu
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
    if (kini === 'ringkasan') aturWidget(false, true); // mode atur selesai begitu meja ditinggalkan
    kini = nama;
    giliran++;
    terakhir = null;
    pasangMenu(nama);
    // Ringkasan adalah mejanya sendiri. Halaman lain tampil sebagai jendela di atas meja.
    rangka.classList.toggle('di-meja', nama === 'ringkasan');
    judulBilah.textContent = H.judul;
    judulJendela.textContent = `${H.judul} \u2014 ${info.host}`;
    isi.replaceChildren(memuat());
    scrollTo(0, 0);
    isi.scrollTop = 0;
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
    clearTimeout(jamDetak);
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
// lukis menggambar ulang dengan data yang sudah ada, tanpa bertanya lagi ke STB. Dipakai saat susunan widget berubah.
addEventListener('lukis', () => { if (kini && terakhir?.nama === kini) lukis(terakhir.data); });
addEventListener('menu', () => { if (kini) { pasangMenu(kini); perbarui(giliran); } });
addEventListener('sambungan', (e) => tandaiSambungan(e.detail));
addEventListener('keluar', () => (kini || menyiapkan) && mulai());
addEventListener('panduan', () => { ulangPanduan = true; mulai(); });
document.addEventListener('visibilitychange', () => {
  if (document.hidden || !kini) return;
  detak();
  if (halaman[kini].jeda) perbarui(giliran);
});
mulai();
