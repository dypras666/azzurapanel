// AzzrFileManager: menjelajah dan merapikan berkas aplikasi dan data plugin di STB.
// Halamannya milik plugin azzrfilemanager, jadi hanya muncul selama plugin itu aktif.
// Susunannya seperti pengelola berkas di panel hosting: bilah alat di atas, pohon folder di kiri, dan tabel isi
// folder dengan centang di kanan. Tidak ada pengatur waktu: daftar hanya diambil lagi setelah ada yang diubah.
import { h, ikon, lalu, persen, tanggal, jam, tombol, ukuran } from './dom.js';
import { en, kepala, kirimBerkas } from './bagian.js';
import { formulir, kabar, kerjakan, kolom, kotakGalat, lembar, memuat, minta, ruang, segarkan, tanya } from './inti.js';
import { editor } from './editor.js';

let di = ''; // folder yang sedang dibuka: kosong (daftar akar), lalu aplikasi/..., plugin/..., atau sistem/...
let isiKini = [], terpotong = false, saring = '', urut = { k: 'nama', naik: true };
const pilihan = new Set(); // nama butir yang dicentang di folder ini
const anak = new Map(); // jalur folder -> nama folder di dalamnya, untuk pohon
const terbuka = new Set(['']);
const el = {}; // bagian halaman yang digambar ulang sendiri-sendiri

const gabung = (a, b) => (a ? a + '/' + b : b);
// Di dalam folder sebuah aplikasi atau plugin isinya boleh diubah. Di atasnya hanya bisa dilihat.
// Akar sistem (seluruh isi STB) hanya bisa dilihat dan diunduh.
const diSistem = (jalur) => jalur === 'sistem' || jalur.startsWith('sistem/');
const bolehUbah = (jalur) => !diSistem(jalur) && jalur.split('/').length >= 3;
const namaAkar = { aplikasi: 'Kode aplikasi', plugin: 'Data plugin', sistem: 'Seluruh isi STB' };
const tampilNama = (jalur, nama) => (jalur.includes('/') ? nama : namaAkar[nama] || nama);
const akhiran = (nama) => (nama.includes('.') ? nama.slice(nama.lastIndexOf('.') + 1).toLowerCase() : nama.toLowerCase());
const butir = (nama) => isiKini.find((b) => b.nama === nama);
const terpilih = () => [...pilihan].map(butir).filter(Boolean);

const BAHASA = { json: 'json', sql: 'sql' };
for (const x of 'js mjs cjs ts tsx jsx css scss html htm xml svg go php java c h cpp rs vue'.split(' ')) BAHASA[x] = 'kode';
for (const x of 'sh bash py rb yml yaml toml ini conf cfg env service dockerfile makefile gitignore'.split(' ')) BAHASA[x] = 'skrip';
const JENIS = { js: 'JavaScript', mjs: 'JavaScript', ts: 'TypeScript', tsx: 'TypeScript', json: 'JSON', html: 'HTML', htm: 'HTML', css: 'CSS', md: 'Markdown', txt: 'Teks', log: 'Catatan', sql: 'SQL', csv: 'Tabel CSV',
  zip: 'Arsip ZIP', gz: 'Arsip', tar: 'Arsip', png: 'Gambar', jpg: 'Gambar', jpeg: 'Gambar', webp: 'Gambar', gif: 'Gambar', svg: 'Gambar SVG', pdf: 'PDF', sh: 'Skrip', py: 'Python', yml: 'YAML', yaml: 'YAML', db: 'Database', sqlite: 'Database', env: 'Setelan' };
const jenis = (b) => (b.folder ? 'Folder' : JENIS[akhiran(b.nama)] || (b.nama.includes('.') ? 'Berkas .' + akhiran(b.nama) : 'Berkas'));

function pergi(jalur) {
  di = jalur;
  saring = '';
  pilihan.clear();
  for (let j = jalur; ; j = j.slice(0, Math.max(0, j.lastIndexOf('/')))) {
    terbuka.add(j);
    if (!j) break;
  }
  segarkan();
}

async function lipat(jalur) {
  if (terbuka.delete(jalur)) return gambarPohon();
  terbuka.add(jalur);
  if (!anak.has(jalur)) await muatAnak(jalur);
  gambarPohon();
}

const muatAnak = (jalur) => minta('GET', 'fm?jalur=' + en(jalur)).then((r) => anak.set(jalur, r.isi.filter((b) => b.folder).map((b) => b.nama)), () => anak.set(jalur, []));

function tanyaNama(judul, label, awal, bantu, kirim, teksTombol) {
  const L = lembar(judul, { keras: true }), k = kolom({ name: 'nama', nilai: awal, maxlength: 380 });
  L.isi(formulir(ruang(label, k, bantu), async () => {
    const n = k.value.trim().replace(/\\/g, '/').replace(/^\/+|\/+$/g, '');
    if (!n) throw new Error('Isi dulu kolomnya.');
    const r = await kirim(n);
    L.tutup();
    if (r?.pesan) kabar('selesai', r.pesan);
    pilihan.clear();
    segarkan();
  }, teksTombol, { kaki: L.kaki }));
  k.focus();
  const nama = awal.slice(awal.lastIndexOf('/') + 1);
  k.setSelectionRange(awal.length - nama.length, nama.includes('.') ? awal.lastIndexOf('.') : awal.length); // akhiran berkas tidak ikut terpilih
}

function unduh(jalur) {
  const a = h('a', { href: '/api/v1/fm/unduh?jalur=' + en(jalur), download: jalur.split('/').pop(), hidden: true });
  document.body.append(a);
  a.click();
  a.remove();
}

async function sunting(jalur) {
  let kotor = false, ed;
  const nama = jalur.split('/').pop(), L = lembar(nama, { keras: true, jaga: () => kotor && 'Perubahan di berkas ini belum disimpan.' });
  L.badan.parentElement.classList.add('lebar');
  L.isi(memuat());
  let d;
  try {
    d = await minta('GET', 'fm/isi?jalur=' + en(jalur));
  } catch (e) {
    L.kaki(tombol('Unduh', () => unduh(jalur), { ikon: 'unduh' }));
    return L.isi(kotakGalat([413, 415].includes(e.status) ? e.message + '. Berkas seperti ini tidak bisa disunting di sini, tetapi bisa diunduh.' : e.message));
  }
  const bahasa = BAHASA[akhiran(nama)] || 'polos', tanda = h('span.redup', null, '');
  const simpan = (t) => kerjakan(t, async () => {
    const r = await minta('PUT', 'fm/isi', { jalur, isi: ed.nilai });
    kotor = false;
    tanda.textContent = '';
    kabar('selesai', r.pesan);
    segarkan();
  });
  const tSimpan = tombol('Simpan', (e) => simpan(e.currentTarget), { jenis: 'utama', title: 'Ctrl+S' });
  ed = editor({ nilai: d.isi, bahasa, baris: 24, label: 'Isi ' + jalur, bisaRapikan: bahasa === 'json' });
  ed.area.addEventListener('input', () => { kotor = true; tanda.textContent = ' · belum disimpan'; });
  ed.area.addEventListener('keydown', (e) => {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') { e.preventDefault(); simpan(tSimpan); }
  });
  L.isi(h('p.kecil.redup', { gaya: { 'overflow-wrap': 'anywhere', 'margin-bottom': '.5rem' } }, jalur, ' · ', ukuran(d.ukuran), tanda), ed.el);
  ed.area.readOnly = !bolehUbah(jalur);
  L.kaki(tombol('Unduh', () => unduh(jalur), { ikon: 'unduh' }), bolehUbah(jalur) && tSimpan);
  ed.area.setSelectionRange(0, 0); // mulai dari baris pertama, bukan dari ujung berkas
  ed.fokus();
}

function unggah() {
  const tujuan = di, kotak = h('input', { type: 'file', multiple: true, hidden: true });
  kotak.addEventListener('change', async () => {
    const l = [...kotak.files];
    kotak.remove();
    if (!l.length) return;
    const k = kabar('jalan', 'Mengunggah', l[0].name, 0), ket = k.querySelector('small');
    try {
      for (const [i, f] of l.entries()) {
        await kirimBerkas(f, `fm/unggah?jalur=${en(gabung(tujuan, f.name))}`, (p) => { ket.textContent = `${f.name} (${i + 1} dari ${l.length}): ${persen(Math.floor(p))}`; });
      }
      kabar('selesai', l.length > 1 ? `${l.length} berkas terunggah` : `${l[0].name} terunggah`);
    } catch (e) {
      kabar('gagal', 'Unggahan gagal', e.message, 12000);
    }
    k.remove();
    segarkan();
  });
  document.body.append(kotak);
  kotak.click();
}

// satuPerSatu menjalankan satu permintaan untuk tiap butir yang dicentang. Berhenti di kegagalan pertama.
async function satuPerSatu(l, kerja, selesai) {
  let n = 0;
  try {
    for (const b of l) {
      await kerja(b);
      n++;
    }
    kabar('selesai', selesai(n));
  } catch (e) {
    kabar('gagal', n ? `Berhenti setelah ${n} dari ${l.length} butir` : 'Tidak berhasil', e.message, 12000);
  }
  pilihan.clear();
  segarkan();
}

async function hapusPilihan(e) {
  const l = terpilih(), t = e.currentTarget;
  const apa = l.length === 1 ? l[0].nama : `${l.length} butir`;
  if (!(await tanya({ judul: `Hapus ${apa}?`, isi: l.some((b) => b.folder) ? 'Folder dihapus beserta seluruh isinya. Tidak bisa dibatalkan.' : 'Dihapus dari STB dan tidak bisa dibatalkan.', ya: 'Hapus', jenis: 'bahaya' }))) return;
  kerjakan(t, () => satuPerSatu(l, (b) => minta('DELETE', 'fm', { jalur: gabung(di, b.nama) }), (n) => (n === 1 ? `${l[0].nama} dihapus` : `${n} butir dihapus`)));
}

const aksi = {
  baruBerkas: () => tanyaNama('Berkas baru', 'Nama berkas', '', 'Misalnya catatan.txt. Boleh memakai garis miring untuk sekaligus membuat foldernya.', async (n) => { await minta('PUT', 'fm/isi', { jalur: gabung(di, n), isi: '' }); sunting(gabung(di, n)); }, 'Buat'),
  baruFolder: () => tanyaNama('Folder baru', 'Nama folder', '', null, (n) => minta('POST', 'fm/folder', { jalur: gabung(di, n) }), 'Buat'),
  ganti: () => { const b = terpilih()[0]; tanyaNama(`Ganti nama ${b.nama}`, 'Nama baru', b.nama, null, (n) => minta('POST', 'fm/pindah', { dari: gabung(di, b.nama), ke: gabung(di, n) }), 'Simpan'); },
  salin: () => { const b = terpilih()[0]; tanyaNama(`Salin ${b.nama}`, 'Nama salinannya', b.nama.replace(/(\.[^.]*)?$/, '-salinan$1'), 'Boleh memakai garis miring untuk menaruhnya di folder lain di sini.', (n) => minta('POST', 'fm/salin', { dari: gabung(di, b.nama), ke: gabung(di, n) }), 'Salin'); },
  pindah: () => { const l = terpilih(); tanyaNama(l.length === 1 ? `Pindahkan ${l[0].nama}` : `Pindahkan ${l.length} butir`, 'Folder tujuan', di, 'Jalur lengkap foldernya, di aplikasi atau plugin yang sama atau yang lain di akar ini. Folder yang belum ada dibuatkan.',
    async (n) => { for (const b of l) await minta('POST', 'fm/pindah', { dari: gabung(di, b.nama), ke: gabung(n, b.nama) }); return { pesan: `${l.length} butir dipindah ke ${n}` }; }, 'Pindahkan'); },
  kompres: () => { const l = terpilih(); tanyaNama('Kompres ke ZIP', 'Nama arsip', (l.length === 1 ? l[0].nama.replace(/\.[^.]*$/, '') : di.split('/').pop()) + '.zip', 'Arsipnya dibuat di folder ini.',
    (n) => minta('POST', 'fm/kompres', { jalur: l.map((b) => gabung(di, b.nama)), ke: gabung(di, /\.zip$/i.test(n) ? n : n + '.zip') }), 'Kompres'); },
  ekstrak: () => { const b = terpilih()[0]; tanyaNama(`Ekstrak ${b.nama}`, 'Folder tujuan', gabung(di, b.nama.replace(/\.zip$/i, '')), 'Jalur lengkap foldernya. Berkas bernama sama di sana ditimpa.',
    (n) => minta('POST', 'fm/ekstrak', { jalur: gabung(di, b.nama), ke: n }), 'Ekstrak'); },
  unduh: async () => { for (const b of terpilih()) { unduh(gabung(di, b.nama)); await new Promise((r) => setTimeout(r, 400)); } },
};

function gambarAlat() {
  const ubah = bolehUbah(gabung(di, 'x')), l = terpilih(), n = l.length, satu = n === 1 ? l[0] : null;
  const t = (teks, f, nyala, sifat = {}) => tombol(teks, f, { jenis: 'ringkas', disabled: !nyala, ...sifat });
  el.alat.replaceChildren(
    h('div.fm-kelompok', null,
      t('Unggah', unggah, ubah, { ikon: 'unggah', jenis: 'ringkas utama' }), t('Berkas', aksi.baruBerkas, ubah, { ikon: 'tambah', title: 'Berkas baru' }), t('Folder', aksi.baruFolder, ubah, { ikon: 'tambah', title: 'Folder baru' })),
    h('div.fm-kelompok', null,
      t(ubah ? 'Sunting' : 'Lihat', () => sunting(gabung(di, satu.nama)), satu && !satu.folder), t('Ganti nama', aksi.ganti, ubah && !!satu), t('Salin', aksi.salin, ubah && satu && !satu.folder, { ikon: 'salin', title: 'Menyalin satu berkas' }), t('Pindah', aksi.pindah, ubah && n > 0),
      t('Unduh', aksi.unduh, n > 0 && l.every((b) => !b.folder), { ikon: 'unduh', title: 'Folder diunduh dengan mengompresnya dulu' })),
    h('div.fm-kelompok', null,
      t('Kompres', aksi.kompres, ubah && n > 0, { title: 'Membuat arsip ZIP dari yang dicentang' }), t('Ekstrak', aksi.ekstrak, ubah && satu && /\.zip$/i.test(satu.nama), { title: 'Membuka isi arsip ZIP' }),
      t('Hapus', hapusPilihan, ubah && n > 0, { ikon: 'hapus', jenis: 'ringkas hapus' })),
    h('span.fm-jumlah.kecil.redup', { role: 'status' }, n ? `${n} dicentang` : ''));
}

function gambarPohon() {
  const simpul = (jalur, nama, tingkat) => {
    const buka = terbuka.has(jalur), l = anak.get(jalur);
    return h('li', null,
      h('div.fm-simpul' + (jalur === di ? '.kini' : ''), { gaya: { 'padding-left': tingkat * 0.875 + 'rem' } },
        h('button.fm-lipat' + (buka ? '.buka' : ''), { type: 'button', 'aria-label': (buka ? 'Tutup ' : 'Buka ') + nama, 'aria-expanded': String(buka), hidden: l && !l.length, onclick: () => lipat(jalur) }, ikon('kanan')),
        h('button.fm-nama', { type: 'button', 'aria-current': jalur === di ? 'true' : null, onclick: () => pergi(jalur) }, ikon('fm'), h('span', null, nama))),
      buka && l?.length > 0 && h('ul', null, l.map((x) => simpul(gabung(jalur, x), tampilNama(gabung(jalur, x), x), tingkat + 1))));
  };
  el.pohon.replaceChildren(h('ul', null, simpul('', 'Berkas', 0)));
}

function gambarRemah() {
  const ruas = di ? di.split('/') : [], cari = h('input', { type: 'search', placeholder: 'Saring nama', 'aria-label': 'Saring nama di folder ini', autocomplete: 'off', autocapitalize: 'none', spellcheck: 'false' });
  cari.value = saring;
  cari.addEventListener('input', () => { saring = cari.value.trim().toLowerCase(); gambarTabel(); });
  el.remah.replaceChildren(
    h('nav.fm-remah', { 'aria-label': 'Letak folder' },
      h('button.tombol.polos.ringkas', { type: 'button', onclick: () => pergi('') }, 'Berkas'),
      ruas.map((r, i) => [h('span.redup', null, '/'), i === ruas.length - 1 ? h('strong', null, tampilNama(ruas.slice(0, i + 1).join('/'), r)) : h('button.tombol.polos.ringkas', { type: 'button', onclick: () => pergi(ruas.slice(0, i + 1).join('/')) }, tampilNama(ruas.slice(0, i + 1).join('/'), r))])),
    cari, h('button.bulat', { type: 'button', 'aria-label': 'Muat ulang', title: 'Muat ulang', onclick: () => segarkan() }, ikon('ulang')));
}

function tandai(nama, ya) {
  if (ya) pilihan.add(nama);
  else pilihan.delete(nama);
  gambarAlat();
}

function gambarTabel() {
  const ubah = bolehUbah(gabung(di, 'x')), centang = ubah || diSistem(di);
  const l = isiKini.filter((b) => !saring || b.nama.toLowerCase().includes(saring)).sort((a, b) => {
    if (a.folder !== b.folder) return a.folder ? -1 : 1;
    const x = urut.k === 'ukuran' ? a.ukuran - b.ukuran : urut.k === 'waktu' ? new Date(a.waktu) - new Date(b.waktu) : urut.k === 'jenis' ? jenis(a).localeCompare(jenis(b)) : 0;
    return (x || a.nama.localeCompare(b.nama, 'id', { numeric: true, sensitivity: 'base' })) * (urut.naik ? 1 : -1);
  });
  const kepalaKolom = (k, teks, kelas = '') => h('th' + kelas, { scope: 'col', 'aria-sort': urut.k === k ? (urut.naik ? 'ascending' : 'descending') : null },
    h('button', { type: 'button', onclick: () => { urut = { k, naik: urut.k === k ? !urut.naik : true }; gambarTabel(); } }, teks, urut.k === k && h('span', { 'aria-hidden': 'true' }, urut.naik ? ' ▲' : ' ▼')));
  const semua = h('input', { type: 'checkbox', 'aria-label': 'Centang semua', disabled: !centang || !l.length });
  semua.checked = l.length > 0 && l.every((b) => pilihan.has(b.nama));
  semua.addEventListener('change', () => { for (const b of l) semua.checked ? pilihan.add(b.nama) : pilihan.delete(b.nama); gambarTabel(); gambarAlat(); });
  const baris = (b) => {
    const kotak = centang && h('input', { type: 'checkbox', 'aria-label': 'Centang ' + b.nama });
    const tr = h('tr' + (pilihan.has(b.nama) ? '.pilih' : ''), null,
      h('td.fm-centang', null, kotak),
      h('td.fm-kolom-nama', null, h('button', { type: 'button', title: b.folder ? 'Buka folder' : ubah ? 'Sunting' : 'Lihat', onclick: () => (b.folder ? pergi(gabung(di, b.nama)) : sunting(gabung(di, b.nama))) }, ikon(b.folder ? 'fm' : 'dok'), h('span', null, tampilNama(gabung(di, b.nama), b.nama)))),
      h('td.fm-angka', null, b.folder ? '' : ukuran(b.ukuran)),
      h('td.fm-waktu', { title: b.waktu && !b.waktu.startsWith('0001') ? `${tanggal(b.waktu)} ${jam(b.waktu)}` : null }, b.waktu && !b.waktu.startsWith('0001') ? lalu(b.waktu) : ''),
      h('td.fm-jenis', null, jenis(b)));
    if (kotak) {
      kotak.checked = pilihan.has(b.nama);
      kotak.addEventListener('change', () => { tr.classList.toggle('pilih', kotak.checked); tandai(b.nama, kotak.checked); semua.checked = l.every((x) => pilihan.has(x.nama)); });
    }
    return tr;
  };
  el.tabel.replaceChildren(...[
    terpotong && h('div.catatan', null, ikon('awas'), h('span', null, 'Folder ini berisi lebih dari 1.000 butir. Yang ditampilkan hanya 1.000 yang pertama.')),
    h('table.fm-tabel', null,
      h('thead', null, h('tr', null, h('th.fm-centang', null, semua), kepalaKolom('nama', 'Nama'), kepalaKolom('ukuran', 'Ukuran', '.fm-angka'), kepalaKolom('waktu', 'Diubah', '.fm-waktu'), kepalaKolom('jenis', 'Jenis', '.fm-jenis'))),
      h('tbody', null,
        di && h('tr', null, h('td.fm-centang'), h('td.fm-kolom-nama', { colspan: '4' }, h('button', { type: 'button', onclick: () => pergi(di.slice(0, Math.max(0, di.lastIndexOf('/')))) }, ikon('kiri'), h('span', null, 'Naik satu tingkat')))),
        l.map(baris))),
    !l.length && h('p.fm-kosong.redup', null, saring ? 'Tidak ada nama yang cocok.' : ubah ? 'Folder ini kosong. Unggah berkas, atau buat berkas dan folder baru.' : 'Belum ada isinya.'),
    !ubah && di && h('p.kecil.redup', { gaya: { margin: '.75rem .25rem 0' } }, 'Folder aplikasi dan folder data plugin dibuat dan dihapus dari halaman Aplikasi dan Plugin. Buka salah satunya untuk mengubah isinya.')].filter(Boolean));
}

const fm = {
  judul: 'Berkas', ikon: 'fm', plugin: 'fm',
  muat: async () => {
    const d = await minta('GET', 'fm?jalur=' + en(di)).catch((e) => {
      if (e.status !== 404 || !di) throw e;
      di = di.slice(0, Math.max(0, di.lastIndexOf('/'))); // foldernya sudah dihapus: naik satu tingkat
      return minta('GET', 'fm?jalur=' + en(di));
    });
    // Folder di atas yang sedang dibuka ikut diambil sekali, supaya pohonnya terbuka sampai ke sini.
    const atas = [];
    for (let j = di; j; ) { j = j.slice(0, Math.max(0, j.lastIndexOf('/'))); if (!anak.has(j)) atas.push(j); terbuka.add(j); }
    await Promise.all(atas.map(muatAnak));
    return d;
  },
  tampil: () => [kepala('Berkas', null, 'Kode aplikasi, data plugin, dan seluruh isi STB ini.'), h('div.fm-akar', { 'data-tetap': '' })],
  pasca: (isi, d) => {
    const akar = isi.querySelector('.fm-akar');
    if (!akar) return;
    if (el.akar !== akar) {
      Object.assign(el, { akar, alat: h('div.fm-alat', { role: 'toolbar', 'aria-label': 'Alat berkas' }), pohon: h('nav.fm-pohon', { 'aria-label': 'Pohon folder' }), remah: h('div.fm-atas'), tabel: h('div.fm-daftar') });
      akar.replaceChildren(el.alat, h('div.fm', null, el.pohon, h('div.fm-isi', null, el.remah, el.tabel)));
    }
    isiKini = d.isi;
    terpotong = d.terpotong;
    anak.set(di, d.isi.filter((b) => b.folder).map((b) => b.nama));
    for (const n of [...pilihan]) if (!butir(n)) pilihan.delete(n);
    gambarAlat();
    gambarPohon();
    gambarRemah();
    gambarTabel();
  },
};

export const halamanFm = { fm };
