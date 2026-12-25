// Kerangka panel: bar menu, dok, jendela halaman, perpindahan halaman, dan pembaruan berkala.
import { tj } from './bahasa.js';
import { bagianWaktu, h, ikon, pukul, tambal } from './dom.js';
import { hidup, kepala, kosong, menuBawah, terpasang } from './bagian.js';
import { gerbang, halaman, keluar, menuTambahan } from './halaman.js';
import { info, isiInfo, kotakGalat, memuat, minta, pantauYangJalan } from './inti.js';
import { aturWidget, balikTema, bukaLatar, ingat, ingatan, menuApung, menuMeja, pakaiTema, temaKini, warnaApp } from './meja.js';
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
    tj`AzzuraPanel ${info.versi} di ${info.host}`,
    null,
    [tj('Ganti latar…'), bukaLatar, { ikon: 'latar' }],
    [tj('Atur widget…'), bukaAtur, { ikon: 'widget' }],
    null,
    tj('Tema'),
    ...[['', tj('Ikuti perangkat')], ['terang', tj('Terang')], ['gelap', tj('Gelap')]].map(([k, nama]) => [nama, () => pakaiTema(k), { centang: k === t }]),
    null,
    [tj('Pengaturan'), () => { location.hash = '#/pengaturan'; }, { ikon: 'pengaturan' }],
    [tj('Keluar'), () => keluar({ currentTarget: null }), { ikon: 'keluar' }],
  ]);
}

const HARI = [tj('Min'), tj('Sen'), tj('Sel'), tj('Rab'), tj('Kam'), tj('Jum'), tj('Sab')], BULAN = [tj('Jan'), tj('Feb'), tj('Mar'), tj('Apr'), tj('Mei'), tj('Jun'), tj('Jul'), tj('Agu'), tj('Sep'), tj('Okt'), tj('Nov'), tj('Des')];
// Jam di bar menu digambar ulang semenit sekali, tepat saat menitnya berganti.
function detak() {
  clearTimeout(jamDetak);
  const t = bagianWaktu();
  jamBilah.replaceChildren(h('span.hari', null, `${HARI[t.hari]} ${t.tanggal} ${BULAN[t.bulan]}\u2002`), pukul(t.jam, t.menit));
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
      h('button', { type: 'button', 'aria-label': tj('Menu panel'), title: tj('Menu panel'), 'aria-haspopup': 'menu', 'aria-expanded': 'false', onclick: menuPanel }, h('img', { src: '/ikon.svg', alt: '', width: 20, height: 20 })),
      judulBilah, h('span.bilah-host', null, info.host),
      h('button', { type: 'button', 'aria-label': tj('Ganti latar'), title: tj('Ganti latar'), onclick: bukaLatar }, ikon('latar')),
      h('button', { type: 'button', 'aria-label': tj('Ganti tema terang atau gelap'), title: tj('Ganti tema terang atau gelap'), onclick: balikTema }, ikon('tema')),
      jamBilah),
    pita,
    h('div.jendela', null,
      // Batang judul jendela: tutup dan kecilkan kembali ke meja, tombol hijau melebarkan jendela sampai tepi layar.
      h('div.batang-jendela', { ondblclick: (e) => { if (!e.target.closest('button')) gantiPenuh(); } },
        h('div.lampu', null,
          h('button.l-tutup', { type: 'button', 'aria-label': tj('Tutup jendela dan kembali ke meja'), title: tj('Tutup'), onclick: keMeja }),
          h('button.l-kecil', { type: 'button', 'aria-label': tj('Kecilkan jendela ke dok'), title: tj('Kecilkan'), onclick: keMeja }),
          h('button.l-besar', { type: 'button', 'aria-label': tj('Perbesar jendela'), title: tj('Perbesar jendela'), onclick: gantiPenuh })),
        judulJendela),
      isi),
    h('nav.dok.kaca', { 'aria-label': tj('Menu utama'), id: 'menu-dok' }),
    h('nav.bawah.kaca', { 'aria-label': tj('Menu utama'), id: 'menu-bawah' }));
  akar.replaceChildren(rangka);
  detak();
  tandaiSambungan(true);
}

function tandaiSambungan(ok) {
  pita?.replaceChildren(...[!ok && h('div.pita', { role: 'status' }, ikon('awas'), tj('STB tidak bisa dihubungi. Mencoba lagi.')), info.demo && h('div.pita', null, tj('Mode demo: semua data di sini hanya contoh.'))].filter(Boolean));
}

function pasangMenu(nama) {
  const di = halaman[nama].induk || nama, bawah = menuBawah();
  document.getElementById('menu-dok').replaceChildren(...menu(['ringkasan', 'aplikasi', 'database', 'container', 'domain', 'layanan', 'terminal'].filter(hidup), di), ...menu(menuTambahan(), di), h('hr'), ...menu(['plugin', 'api', 'riwayat', 'pengaturan'], di));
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
    return void isi.replaceChildren(h('div', { 'data-isi': kini + '-mati' }, kepala(halaman[H.induk || kini].judul), kosong(tj('Bagian ini sedang mati'), tj('Bagian yang mati tidak memakai RAM. Datanya tetap ada dan bisa dinyalakan lagi kapan saja.'), h('a.tombol.utama', { href: '#/plugin' }, tj('Buka halaman Plugin')))));
  }
  if (!lengkap(kini)) {
    return void isi.replaceChildren(h('div', { 'data-isi': kini + '-lepas' }, kepala(H.judul), kosong(tj('Plugin halaman ini belum aktif'), tj('Halaman ini milik plugin yang belum dipasang atau sedang dimatikan. Selama begitu, ia tidak memakai apa pun di STB.'), h('a.tombol.utama', { href: '#/katalog' }, tj('Buka daftar plugin')))));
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
  const namaKunci = H.namaKunci ? H.namaKunci(kunci) : !['baru', 'sambung', 'tambah', 'replika.baru'].includes(kunci) && kunci;
  document.title = (namaKunci ? namaKunci + ' · ' : '') + H.judul + ' · AzzuraPanel';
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
  isiInfo(s);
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
