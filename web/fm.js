// AzzrFileManager: menjelajah dan merapikan berkas aplikasi dan data plugin di STB.
// Halamannya milik plugin azzrfilemanager, jadi hanya muncul selama plugin itu aktif.
// Susunannya seperti pengelola berkas di panel hosting: bilah alat di atas, pohon folder di kiri, dan tabel isi
// folder dengan centang di kanan. Tidak ada pengatur waktu: daftar hanya diambil lagi setelah ada yang diubah.
import { tj } from './bahasa.js';
import { h, ikon, lalu, persen, tanggal, jam, tombol, ukuran } from './dom.js';
import { en, kepala, kirimBerkas } from './bagian.js';
import { formulir, kabar, kerjakan, kolom, lembar, minta, ruang, segarkan, tanya } from './inti.js';
import { bukaKode } from './fmkode.js';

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
const namaAkar = { aplikasi: tj('Kode aplikasi'), plugin: tj('Data plugin'), sistem: tj('Seluruh isi STB') };
const tampilNama = (jalur, nama) => (jalur.includes('/') ? nama : namaAkar[nama] || nama);
const akhiran = (nama) => (nama.includes('.') ? nama.slice(nama.lastIndexOf('.') + 1).toLowerCase() : nama.toLowerCase());
const butir = (nama) => isiKini.find((b) => b.nama === nama);
const terpilih = () => [...pilihan].map(butir).filter(Boolean);

const BAHASA = { json: 'json', sql: 'sql' };
for (const x of tj('js mjs cjs ts tsx jsx css scss html htm xml svg go php java c h cpp rs vue md').split(' ')) BAHASA[x] = 'kode';
for (const x of tj('sh bash py rb yml yaml toml ini conf cfg env service dockerfile makefile gitignore').split(' ')) BAHASA[x] = 'skrip';
const JENIS = { js: 'JavaScript', mjs: 'JavaScript', ts: 'TypeScript', tsx: 'TypeScript', json: 'JSON', html: 'HTML', htm: 'HTML', css: 'CSS', md: tj('Markdown'), txt: tj('Teks'), log: tj('Catatan'), sql: 'SQL', csv: tj('Tabel CSV'),
  zip: tj('Arsip ZIP'), gz: tj('Arsip'), tar: tj('Arsip'), png: tj('Gambar'), jpg: tj('Gambar'), jpeg: tj('Gambar'), webp: tj('Gambar'), gif: tj('Gambar'), svg: tj('Gambar SVG'), pdf: 'PDF', sh: tj('Skrip'), py: tj('Python'), yml: 'YAML', yaml: 'YAML', db: tj('Database'), sqlite: tj('Database'), env: tj('Setelan') };
const jenis = (b) => (b.folder ? tj('Folder') : JENIS[akhiran(b.nama)] || (b.nama.includes('.') ? tj('Berkas .') + akhiran(b.nama) : tj('Berkas')));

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
    if (!n) throw new Error(tj('Isi dulu kolomnya.'));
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

// sunting membuka berkas di ruang sunting (web/fmkode.js). Di akar sistem berkasnya hanya bisa dilihat.
const sunting = (jalur) => bukaKode(jalur, { bahasa: BAHASA[akhiran(jalur.split('/').pop())] || 'polos', ubah: bolehUbah(jalur), unduh, buka: sunting });

function unggah() {
  const tujuan = di, kotak = h('input', { type: 'file', multiple: true, hidden: true });
  kotak.addEventListener('change', async () => {
    const l = [...kotak.files];
    kotak.remove();
    if (!l.length) return;
    const k = kabar('jalan', tj('Mengunggah'), l[0].name, 0), ket = k.querySelector('small');
    try {
      for (const [i, f] of l.entries()) {
        await kirimBerkas(f, `fm/unggah?jalur=${en(gabung(tujuan, f.name))}`, (p) => { ket.textContent = tj`${f.name} (${i + 1} dari ${l.length}): ${persen(Math.floor(p))}`; });
      }
      kabar('selesai', l.length > 1 ? tj`${l.length} berkas terunggah` : tj`${l[0].name} terunggah`);
    } catch (e) {
      kabar('gagal', tj('Unggahan gagal'), e.message, 12000);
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
    kabar('gagal', n ? tj`Berhenti setelah ${n} dari ${l.length} butir` : tj('Tidak berhasil'), e.message, 12000);
  }
  pilihan.clear();
  segarkan();
}

async function hapusPilihan(e) {
  const l = terpilih(), t = e.currentTarget;
  const apa = l.length === 1 ? l[0].nama : tj`${l.length} butir`;
  if (!(await tanya({ judul: tj`Hapus ${apa}?`, isi: l.some((b) => b.folder) ? tj('Folder dihapus beserta seluruh isinya. Tidak bisa dibatalkan.') : tj('Dihapus dari STB dan tidak bisa dibatalkan.'), ya: tj('Hapus'), jenis: 'bahaya' }))) return;
  kerjakan(t, () => satuPerSatu(l, (b) => minta('DELETE', 'fm', { jalur: gabung(di, b.nama) }), (n) => (n === 1 ? tj`${l[0].nama} dihapus` : tj`${n} butir dihapus`)));
}

const aksi = {
  baruBerkas: () => tanyaNama(tj('Berkas baru'), tj('Nama berkas'), '', tj('Misalnya catatan.txt. Boleh memakai garis miring untuk sekaligus membuat foldernya.'), async (n) => { await minta('PUT', 'fm/isi', { jalur: gabung(di, n), isi: '' }); sunting(gabung(di, n)); }, tj('Buat')),
  baruFolder: () => tanyaNama(tj('Folder baru'), tj('Nama folder'), '', null, (n) => minta('POST', 'fm/folder', { jalur: gabung(di, n) }), tj('Buat')),
  ganti: () => { const b = terpilih()[0]; tanyaNama(tj`Ganti nama ${b.nama}`, tj('Nama baru'), b.nama, null, (n) => minta('POST', 'fm/pindah', { dari: gabung(di, b.nama), ke: gabung(di, n) }), tj('Simpan')); },
  salin: () => { const b = terpilih()[0]; tanyaNama(tj`Salin ${b.nama}`, tj('Nama salinannya'), b.nama.replace(/(\.[^.]*)?$/, '-salinan$1'), tj('Boleh memakai garis miring untuk menaruhnya di folder lain di sini.'), (n) => minta('POST', 'fm/salin', { dari: gabung(di, b.nama), ke: gabung(di, n) }), tj('Salin')); },
  pindah: () => { const l = terpilih(); tanyaNama(l.length === 1 ? tj`Pindahkan ${l[0].nama}` : tj`Pindahkan ${l.length} butir`, tj('Folder tujuan'), di, tj('Jalur lengkap foldernya, di aplikasi atau plugin yang sama atau yang lain di akar ini. Folder yang belum ada dibuatkan.'),
    async (n) => { for (const b of l) await minta('POST', 'fm/pindah', { dari: gabung(di, b.nama), ke: gabung(n, b.nama) }); return { pesan: tj`${l.length} butir dipindah ke ${n}` }; }, tj('Pindahkan')); },
  kompres: () => { const l = terpilih(); tanyaNama(tj('Kompres ke ZIP'), tj('Nama arsip'), (l.length === 1 ? l[0].nama.replace(/\.[^.]*$/, '') : di.split('/').pop()) + '.zip', tj('Arsipnya dibuat di folder ini.'),
    (n) => minta('POST', 'fm/kompres', { jalur: l.map((b) => gabung(di, b.nama)), ke: gabung(di, /\.zip$/i.test(n) ? n : n + '.zip') }), tj('Kompres')); },
  ekstrak: () => { const b = terpilih()[0]; tanyaNama(tj`Ekstrak ${b.nama}`, tj('Folder tujuan'), gabung(di, b.nama.replace(/\.zip$/i, '')), tj('Jalur lengkap foldernya. Berkas bernama sama di sana ditimpa.'),
    (n) => minta('POST', 'fm/ekstrak', { jalur: gabung(di, b.nama), ke: n }), tj('Ekstrak')); },
  unduh: async () => { for (const b of terpilih()) { unduh(gabung(di, b.nama)); await new Promise((r) => setTimeout(r, 400)); } },
};

function gambarAlat() {
  const ubah = bolehUbah(gabung(di, 'x')), l = terpilih(), n = l.length, satu = n === 1 ? l[0] : null;
  const t = (teks, f, nyala, sifat = {}) => tombol(teks, f, { jenis: 'ringkas', disabled: !nyala, ...sifat });
  // Di HP hanya tombol yang bisa dipakai yang tampil: tiga tombol buat baru, atau bilah pilihan di bawah layar begitu ada yang dicentang.
  const hp = 'ringkas ikon-hp'; // ikonnya hanya tampil di bilah pilihan HP
  el.alat.classList.toggle('dipilih', n > 0);
  el.akar.classList.toggle('ada-pilihan', n > 0);
  el.alat.replaceChildren(
    h('div.fm-kelompok.fm-buat', null,
      t(tj('Unggah'), unggah, ubah, { ikon: 'unggah', jenis: 'ringkas utama' }), t(tj('Berkas'), aksi.baruBerkas, ubah, { ikon: 'tambah', title: tj('Berkas baru') }), t(tj('Folder'), aksi.baruFolder, ubah, { ikon: 'tambah', title: tj('Folder baru') })),
    h('div.fm-kelompok', null,
      t(ubah ? tj('Sunting') : tj('Lihat'), () => sunting(gabung(di, satu.nama)), satu && !satu.folder, { ikon: ubah ? 'sunting' : 'mata', jenis: hp }), t(tj('Ganti nama'), aksi.ganti, ubah && !!satu, { ikon: 'nama', jenis: hp }), t(tj('Salin'), aksi.salin, ubah && satu && !satu.folder, { ikon: 'salin', title: tj('Menyalin satu berkas') }), t(tj('Pindah'), aksi.pindah, ubah && n > 0, { ikon: 'pindah', jenis: hp }),
      t(tj('Unduh'), aksi.unduh, n > 0 && l.every((b) => !b.folder), { ikon: 'unduh', title: tj('Folder diunduh dengan mengompresnya dulu') })),
    h('div.fm-kelompok', null,
      t(tj('Kompres'), aksi.kompres, ubah && n > 0, { ikon: 'kompres', jenis: hp, title: tj('Membuat arsip ZIP dari yang dicentang') }), t(tj('Ekstrak'), aksi.ekstrak, ubah && satu && /\.zip$/i.test(satu.nama), { ikon: 'ekstrak', jenis: hp, title: tj('Membuka isi arsip ZIP') }),
      t(tj('Hapus'), hapusPilihan, ubah && n > 0, { ikon: 'hapus', jenis: 'ringkas hapus' })),
    h('span.fm-jumlah.kecil.redup', { role: 'status' }, n ? tj`${n} dicentang` : ''),
    n ? h('button.tombol.polos.ringkas.fm-batal', { type: 'button', onclick: () => { pilihan.clear(); gambarTabel(); gambarAlat(); } }, tj('Batal')) : '');
}

function gambarPohon() {
  const simpul = (jalur, nama, tingkat) => {
    const buka = terbuka.has(jalur), l = anak.get(jalur);
    return h('li', null,
      h('div.fm-simpul' + (jalur === di ? '.kini' : ''), { gaya: { 'padding-left': tingkat * 0.875 + 'rem' } },
        h('button.fm-lipat' + (buka ? '.buka' : ''), { type: 'button', 'aria-label': (buka ? tj('Tutup ') : tj('Buka ')) + nama, 'aria-expanded': String(buka), hidden: l && !l.length, onclick: () => lipat(jalur) }, ikon('kanan')),
        h('button.fm-nama', { type: 'button', 'aria-current': jalur === di ? 'true' : null, onclick: () => pergi(jalur) }, ikon('fm'), h('span', null, nama))),
      buka && l?.length > 0 && h('ul', null, l.map((x) => simpul(gabung(jalur, x), tampilNama(gabung(jalur, x), x), tingkat + 1))));
  };
  el.pohon.replaceChildren(h('ul', null, simpul('', tj('Berkas'), 0)));
}

function gambarRemah() {
  const ruas = di ? di.split('/') : [], cari = h('input', { type: 'search', placeholder: tj('Saring nama'), 'aria-label': tj('Saring nama di folder ini'), autocomplete: 'off', autocapitalize: 'none', spellcheck: 'false' });
  cari.value = saring;
  cari.addEventListener('input', () => { saring = cari.value.trim().toLowerCase(); gambarTabel(); });
  el.remah.replaceChildren(
    h('nav.fm-remah', { 'aria-label': tj('Letak folder') },
      h('button.tombol.polos.ringkas', { type: 'button', onclick: () => pergi('') }, tj('Berkas')),
      ruas.map((r, i) => [h('span.redup', null, '/'), i === ruas.length - 1 ? h('strong', null, tampilNama(ruas.slice(0, i + 1).join('/'), r)) : h('button.tombol.polos.ringkas', { type: 'button', onclick: () => pergi(ruas.slice(0, i + 1).join('/')) }, tampilNama(ruas.slice(0, i + 1).join('/'), r))])),
    cari, h('button.bulat', { type: 'button', 'aria-label': tj('Muat ulang'), title: tj('Muat ulang'), onclick: () => segarkan() }, ikon('ulang')));
  const jalan = el.remah.firstChild;
  jalan.scrollLeft = jalan.scrollWidth; // di HP jalurnya satu baris: yang tampil ujungnya, yaitu folder yang sedang dibuka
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
  const semua = h('input', { type: 'checkbox', 'aria-label': tj('Centang semua'), disabled: !centang || !l.length });
  semua.checked = l.length > 0 && l.every((b) => pilihan.has(b.nama));
  semua.addEventListener('change', () => { for (const b of l) semua.checked ? pilihan.add(b.nama) : pilihan.delete(b.nama); gambarTabel(); gambarAlat(); });
  const baris = (b) => {
    const kotak = centang && h('input', { type: 'checkbox', 'aria-label': tj('Centang ') + b.nama });
    const tr = h('tr' + (pilihan.has(b.nama) ? '.pilih' : ''), null,
      h('td.fm-centang', null, kotak),
      h('td.fm-kolom-nama', null, h('button', { type: 'button', title: b.folder ? tj('Buka folder') : ubah ? tj('Sunting') : tj('Lihat'), onclick: () => (b.folder ? pergi(gabung(di, b.nama)) : sunting(gabung(di, b.nama))) }, ikon(b.folder ? 'fm' : 'dok'), h('span', null, tampilNama(gabung(di, b.nama), b.nama)))),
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
    terpotong && h('div.catatan', null, ikon('awas'), h('span', null, tj('Folder ini berisi lebih dari 1.000 butir. Yang ditampilkan hanya 1.000 yang pertama.'))),
    h('table.fm-tabel', null,
      h('thead', null, h('tr', null, h('th.fm-centang', null, semua), kepalaKolom('nama', tj('Nama')), kepalaKolom('ukuran', tj('Ukuran'), '.fm-angka'), kepalaKolom('waktu', tj('Diubah'), '.fm-waktu'), kepalaKolom('jenis', tj('Jenis'), '.fm-jenis'))),
      h('tbody', null,
        di && h('tr', null, h('td.fm-centang'), h('td.fm-kolom-nama', { colspan: '4' }, h('button', { type: 'button', onclick: () => pergi(di.slice(0, Math.max(0, di.lastIndexOf('/')))) }, ikon('kiri'), h('span', null, tj('Naik satu tingkat'))))),
        l.map(baris))),
    !l.length && h('p.fm-kosong.redup', null, saring ? tj('Tidak ada nama yang cocok.') : ubah ? tj('Folder ini kosong. Unggah berkas, atau buat berkas dan folder baru.') : tj('Belum ada isinya.')),
    !ubah && di && h('p.kecil.redup', { gaya: { margin: '.75rem .25rem 0' } }, tj('Folder aplikasi dan folder data plugin dibuat dan dihapus dari halaman Aplikasi dan Plugin. Buka salah satunya untuk mengubah isinya.'))].filter(Boolean));
}

const fm = {
  judul: tj('Berkas'), ikon: 'fm', plugin: 'fm',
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
  tampil: () => [kepala(tj('Berkas'), null, tj('Kode aplikasi, data plugin, dan seluruh isi STB ini.')), h('div.fm-akar', { 'data-tetap': '' })],
  pasca: (isi, d) => {
    const akar = isi.querySelector('.fm-akar');
    if (!akar) return;
    if (el.akar !== akar) {
      Object.assign(el, { akar, alat: h('div.fm-alat', { role: 'toolbar', 'aria-label': tj('Alat berkas') }), pohon: h('nav.fm-pohon', { 'aria-label': tj('Pohon folder') }), remah: h('div.fm-atas'), tabel: h('div.fm-daftar') });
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
