// AzzrFileManager: menjelajah dan merapikan berkas aplikasi dan data plugin di STB.
// Halamannya milik plugin azzrfilemanager, jadi hanya muncul selama plugin itu aktif.
import { h, ikon, lalu, persen, tombol, ukuran } from './dom.js';
import { en, kepala, kirimBerkas, kosong } from './bagian.js';
import { ambil, formulir, kabar, kerjakan, kolom, kotakGalat, lembar, memuat, minta, ruang, segarkan, tanya } from './inti.js';

let di = ''; // folder yang sedang dibuka: kosong (daftar akar), lalu aplikasi/... atau plugin/...

const gabung = (a, b) => (a ? a + '/' + b : b);
// Di dalam folder sebuah aplikasi atau plugin isinya boleh diubah. Di atasnya hanya bisa dilihat.
const bolehUbah = (jalur) => jalur.split('/').length >= 2;
const namaAkar = { aplikasi: 'Kode aplikasi', plugin: 'Data plugin' };

function pergi(jalur) {
  di = jalur;
  segarkan();
}

function remah() {
  const ruas = di ? di.split('/') : [];
  return h('nav.kecil', { 'aria-label': 'Letak folder', gaya: { margin: '0 0 .75rem', 'overflow-wrap': 'anywhere' } },
    h('button.tombol.polos.ringkas', { type: 'button', onclick: () => pergi('') }, 'Berkas'),
    ruas.map((r, i) => [' / ', i === ruas.length - 1 ? h('strong', null, r) : h('button.tombol.polos.ringkas', { type: 'button', onclick: () => pergi(ruas.slice(0, i + 1).join('/')) }, r)]));
}

function tanyaNama(judul, label, awal, bantu, kirim, teksTombol) {
  const L = lembar(judul, { keras: true }), k = kolom({ name: 'nama', nilai: awal, maxlength: 200 });
  L.isi(formulir(ruang(label, k, bantu), async () => {
    const n = k.value.trim().replace(/\\/g, '/').replace(/^\/+|\/+$/g, '');
    if (!n) throw new Error('Isi namanya dulu.');
    await kirim(n);
    L.tutup();
    segarkan();
  }, teksTombol, { kaki: L.kaki }));
  k.focus();
  k.setSelectionRange(0, awal.includes('.') ? awal.lastIndexOf('.') : awal.length); // akhiran berkas tidak ikut terpilih
}

function unduh(jalur) {
  const a = h('a', { href: '/api/v1/fm/unduh?jalur=' + en(jalur), download: jalur.split('/').pop(), hidden: true });
  document.body.append(a);
  a.click();
  a.remove();
}

async function sunting(jalur, baru) {
  let kotor = !!baru, isi = '';
  const L = lembar(jalur.split('/').pop(), { keras: true, jaga: () => kotor && 'Perubahan di berkas ini belum disimpan.' });
  L.isi(memuat());
  if (!baru) {
    try {
      isi = (await minta('GET', 'fm/isi?jalur=' + en(jalur))).isi;
    } catch (e) {
      L.kaki(tombol('Unduh', () => unduh(jalur), { ikon: 'unduh' }));
      return L.isi(kotakGalat([413, 415].includes(e.status) ? e.message + '. Berkas seperti ini tidak bisa disunting di sini, tetapi bisa diunduh.' : e.message));
    }
  }
  const t = h('textarea.editor', { 'aria-label': 'Isi ' + jalur, spellcheck: 'false', autocapitalize: 'none', autocomplete: 'off', wrap: 'off' });
  t.value = isi;
  t.addEventListener('input', () => { kotor = true; });
  L.isi(h('p.kecil.redup', { gaya: { 'overflow-wrap': 'anywhere' } }, jalur), t);
  L.kaki(tombol('Simpan', (e) => kerjakan(e.currentTarget, async () => {
    const r = await minta('PUT', 'fm/isi', { jalur, isi: t.value });
    kotor = false;
    kabar('selesai', r.pesan);
    segarkan();
  }), { jenis: 'utama' }));
}

function unggah() {
  const tujuan = di, pilihan = h('input', { type: 'file', multiple: true, hidden: true });
  pilihan.addEventListener('change', async () => {
    const l = [...pilihan.files];
    pilihan.remove();
    if (!l.length) return;
    const el = kabar('jalan', 'Mengunggah', l[0].name, 0), ket = el.querySelector('small');
    try {
      for (const [i, f] of l.entries()) {
        await kirimBerkas(f, `fm/unggah?jalur=${en(gabung(tujuan, f.name))}`, (p) => { ket.textContent = `${f.name} (${i + 1} dari ${l.length}): ${persen(Math.floor(p))}`; });
      }
      kabar('selesai', l.length > 1 ? `${l.length} berkas terunggah` : `${l[0].name} terunggah`);
    } catch (e) {
      kabar('gagal', 'Unggahan gagal', e.message, 12000);
    }
    el.remove();
    segarkan();
  });
  document.body.append(pilihan);
  pilihan.click();
}

async function hapus(e, b) {
  const t = e.currentTarget, jalur = gabung(di, b.nama);
  if (!(await tanya({ judul: `Hapus ${b.nama}?`, isi: b.folder ? 'Folder ini dihapus beserta seluruh isinya. Tidak bisa dibatalkan.' : 'Berkas ini dihapus dari STB. Tidak bisa dibatalkan.', ya: 'Hapus', jenis: 'bahaya' }))) return false;
  return (await kerjakan(t, async () => {
    const r = await minta('DELETE', 'fm', { jalur });
    kabar('selesai', r.pesan);
    segarkan();
    return true;
  })) === true;
}

// lembarButir menampilkan yang bisa dilakukan pada satu berkas atau folder.
function lembarButir(b) {
  const jalur = gabung(di, b.nama), L = lembar(b.nama), ubah = bolehUbah(jalur);
  const pindah = (salin) => tanyaNama(salin ? `Salin ${b.nama}` : `Ganti nama ${b.nama}`, salin ? 'Nama salinannya' : 'Nama baru', salin ? b.nama.replace(/(\.[^.]*)?$/, '-salinan$1') : b.nama,
    'Boleh memakai garis miring untuk memindahkannya ke folder lain di sini, misalnya arsip/' + b.nama + '.',
    (n) => minta('POST', salin ? 'fm/salin' : 'fm/pindah', { dari: jalur, ke: gabung(di, n) }).then((r) => { L.tutup(); kabar('selesai', r.pesan); }), salin ? 'Salin' : 'Simpan');
  L.isi(
    h('dl.rinci', null, h('dt', null, 'Letak'), h('dd', { gaya: { 'overflow-wrap': 'anywhere' } }, jalur),
      !b.folder && [h('dt', null, 'Ukuran'), h('dd', null, ukuran(b.ukuran))],
      h('dt', null, 'Diubah'), h('dd', null, lalu(b.waktu))),
    h('div.deret', { gaya: { 'margin-top': '1rem' } },
      b.folder ? tombol('Buka', () => { L.tutup(); pergi(jalur); }, { jenis: 'utama' }) : [tombol('Sunting', () => { L.tutup(); sunting(jalur); }, { jenis: 'utama' }), tombol('Unduh', () => unduh(jalur), { ikon: 'unduh' })],
      ubah && tombol('Ganti nama', () => pindah(false)),
      ubah && !b.folder && tombol('Salin', () => pindah(true), { ikon: 'salin' }),
      ubah && tombol('Hapus', async (e) => { if (await hapus(e, b)) L.tutup(); }, { ikon: 'hapus', jenis: 'hapus' })),
    !ubah && h('p.kecil.redup', { gaya: { 'margin-top': '1rem' } }, 'Folder aplikasi dan folder data plugin dibuat dan dihapus dari halaman Aplikasi dan Plugin, bukan dari sini.'));
}

const fm = {
  judul: 'Berkas', ikon: 'fm', plugin: 'fm', jeda: 15000,
  muat: () => ambil('fm?jalur=' + en(di), 1000).catch((e) => {
    if (e.status !== 404 || !di) throw e;
    di = di.split('/').slice(0, -1).join('/'); // foldernya sudah dihapus: naik satu tingkat
    return ambil('fm?jalur=' + en(di));
  }),
  tampil: ({ isi, terpotong }) => {
    const ubah = bolehUbah(gabung(di, 'x'));
    return [
      kepala('Berkas', ubah && [
        tombol('Unggah', unggah, { ikon: 'unggah', jenis: 'utama' }),
        tombol('Berkas baru', () => tanyaNama('Berkas baru', 'Nama berkas', '', 'Misalnya catatan.txt.', async (n) => { await minta('PUT', 'fm/isi', { jalur: gabung(di, n), isi: '' }); sunting(gabung(di, n)); }, 'Buat'), { ikon: 'tambah' }),
        tombol('Folder baru', () => tanyaNama('Folder baru', 'Nama folder', '', null, (n) => minta('POST', 'fm/folder', { jalur: gabung(di, n) }), 'Buat'), { ikon: 'tambah' }),
      ], !di && 'Kode aplikasi dan data plugin di STB ini.'),
      remah(),
      terpotong && h('div.catatan', null, ikon('awas'), h('span', null, 'Folder ini berisi lebih dari 1.000 butir. Yang ditampilkan hanya 1.000 yang pertama.')),
      isi.length ? h('ul.daftar.kotak', null, isi.map((b) => h('li', { kunci: b.nama }, h('div.utama-baris', null,
        h('button.tombol.polos.ringkas.nama', { type: 'button', gaya: { 'text-align': 'left', 'overflow-wrap': 'anywhere' }, onclick: () => (b.folder ? pergi(gabung(di, b.nama)) : lembarButir(b)) }, (di ? b.nama : namaAkar[b.nama] || b.nama) + (b.folder ? '/' : '')),
        h('div.ket', null, h('span', null, b.folder ? 'folder' : ukuran(b.ukuran)), b.waktu && !b.waktu.startsWith('0001') && h('span', null, 'diubah ' + lalu(b.waktu)))),
      di && h('div.kanan', null, h('button.bulat', { type: 'button', 'aria-label': 'Pilihan untuk ' + b.nama, title: 'Pilihan', onclick: () => lembarButir(b) }, ikon('lainnya'))))))
        : kosong('Folder ini kosong', ubah ? 'Unggah berkas dari perangkat ini, atau buat berkas dan folder baru.' : 'Belum ada isinya.'),
    ];
  },
};

export const halamanFm = { fm };
