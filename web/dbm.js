// AzzrDbManager: melihat dan mengubah isi database. Halaman ini milik plugin jenis halaman "dbm".
// Tidak ada yang diperbarui berkala di sini: MariaDB hanya ditanya saat pemakai membuka, menyaring, atau menyimpan.
import { tj } from './bahasa.js';
import { angka, h, ikon, tombol, ukuran } from './dom.js';
import { en, kepala, kosong, status } from './bagian.js';
import { caraSambung, pilahDB } from './database.js';
import { editor } from './editor.js';
import { ambil, formulir, info, kabar, kerjakan, kolom, kolomSandi, kotakGalat, lembar, memuat, minta, pilih, radio, ruang, salin, tanya } from './inti.js';

const UTAMA = 'utama';
const CARA = [['berisi', tj('berisi')], ['sama', tj('sama dengan')], ['awal', tj('diawali')], ['beda', tj('bukan')], ['lebih', tj('lebih dari')], ['kurang', tj('kurang dari')], ['kosong', 'NULL'], ['terisi', tj('bukan NULL')]];
const JENIS_PANJANG = /^(tiny|medium|long)?text|^json|^varchar\((\d{3,})\)/;
const PENUH = () => info.izin === 'penuh';

// Alamatnya #/dbm/<server>/<database>[/t/<tabel>[/struktur] | /sql], atau #/dbm/~pengguna[/<server>] untuk pengguna database.
const AKUN = '~pengguna';
function rute() {
  let l = [];
  try { l = location.hash.replace(/^#\/?/, '').split('/').map(decodeURIComponent); } catch { /* alamat rusak: ke daftar database */ }
  if (l[1] === AKUN) return { akun: true, server: l[2] || UTAMA, db: '', lihat: '', tabel: '' };
  return { server: l[1] || '', db: l[2] || '', lihat: l[3] || '', tabel: l[3] === 't' ? l[4] || '' : '', struktur: l[5] === 'struktur' };
}
const alamat = (r, ...sisa) => '#/dbm/' + [r.server, r.db, ...sisa].map(en).join('/');
const api = (r, sisa = '') => `dbm/${en(r.db)}${sisa}`;
const diServer = (r, q = '') => (r.server === UTAMA ? q : (q ? q + '&' : '') + 'server=' + en(r.server));
const dengan = (jalur, q) => (q ? jalur + '?' + q : jalur);

const remah = (...l) => h('nav.remah', { 'aria-label': tj('Letak') }, l.filter(Boolean).map(([teks, href], i, semua) => [i > 0 && h('span', { 'aria-hidden': 'true' }, '/'), href && i < semua.length - 1 ? h('a', { href }, teks) : h('strong', null, teks)]));
const pilahLihat = (daftar, di) => h('div.pilah', { role: 'navigation', 'aria-label': tj('Tampilan') }, daftar.map(([href, teks, k]) => h('a', { href, 'aria-current': k === di && 'page' }, teks)));

// Keadaan tampilan tabel yang sedang dibuka. Diulang dari awal tiap pindah tabel.
let lihat = { kunci: '', mulai: 0, jumlah: 50, urut: '', turun: false, kolom: '', cara: 'berisi', nilai: '' };
const konsol = new Map(); // ketikan konsol SQL tiap database, supaya tidak hilang saat melihat tabel sebentar
let giliran = 0;

async function gambar() {
  const akar = document.getElementById('dbm');
  if (!akar) return;
  const r = rute(), nomor = ++giliran;
  akar.dataset.rute = location.hash;
  if (!akar.childElementCount) akar.replaceChildren(memuat());
  try {
    const isi = r.akun ? await halamanAkun(r) : !r.db ? await daftarDB() : r.lihat === 'sql' ? halamanSQL(r) : r.tabel ? await halamanTabel(r) : await daftarTabel(r);
    if (nomor === giliran && akar.isConnected) akar.replaceChildren(...[isi].flat(3).filter(Boolean));
  } catch (e) {
    if (nomor === giliran && akar.isConnected && e.status !== 401) akar.replaceChildren(remah([tj('Semua database'), '#/dbm'], r.db && [r.db, alamat(r)], r.tabel && [r.tabel]), kotakGalat(e.message, gambar));
  }
}

// ---- daftar database dan tabel ----

async function daftarDB() {
  const { database: l } = await ambil('database', 5000);
  if (!l.length) return kosong(tj('Belum ada database'), tj('Buat dulu di bagian Database, lalu isinya bisa dilihat dan diubah dari sini.'), h('a.tombol.utama', { href: '#/database/baru' }, tj('Buat database')));
  const banyak = l.some((x) => x.server !== UTAMA);
  return [pilahAtas('db'), h('p.antara', null, tj('Pilih database untuk melihat tabel, mengubah baris, atau menjalankan SQL. MariaDB hanya ditanya saat halaman ini dipakai.')),
    h('ul.daftar.kotak', null, l.map((x) => h('li', null, h('div.utama-baris', null, h('a.nama', { href: alamat({ server: x.server, db: x.nama }) }, x.nama),
      h('div.ket', null, banyak && h('span', null, tj('server ') + x.server), h('span', null, tj`${angka(x.tabel)} tabel`), h('span', null, ukuran(x.ukuran)))), h('div.kanan', null, ikon('kanan')))))];
}

const kepalaDB = (r, di) => [remah([tj('Semua database'), '#/dbm'], [r.server === UTAMA ? r.db : tj`${r.db} (server ${r.server})`]),
  h('div.dbm-alat', null, pilahLihat([[alamat(r), tj('Tabel'), 'tabel'], [alamat(r, 'sql'), 'SQL', 'sql']], di))];

async function daftarTabel(r) {
  const { tabel: l } = await minta('GET', dengan(api(r, '/tabel'), diServer(r)));
  const cari = l.length > 12 && kolom({ type: 'search', placeholder: tj('Cari tabel'), 'aria-label': tj('Cari tabel') }), daftar = h('ul.daftar.kotak');
  const isi = () => {
    const k = (cari?.value || '').toLowerCase(), cocok = l.filter((t) => t.nama.toLowerCase().includes(k));
    daftar.replaceChildren(...cocok.map((t) => h('li', null, h('div.utama-baris', null, h('a.nama', { href: alamat(r, 't', t.nama) }, t.nama),
      h('div.ket', null, t.view ? h('span', null, 'view') : [h('span', null, tj`sekitar ${angka(t.baris)} baris`), h('span', null, ukuran(t.ukuran)), h('span', null, t.mesin)], t.ket && h('span', null, t.ket))), h('div.kanan', null, ikon('kanan')))));
    daftar.hidden = !cocok.length;
  };
  if (cari) cari.addEventListener('input', isi);
  isi();
  return [kepalaDB(r, 'tabel'), cari && h('div.cari', null, cari),
    l.length ? daftar : kosong(tj('Database ini belum punya tabel'), tj('Buat tabel lewat SQL, atau impor berkas .sql di bagian Database.'), h('a.tombol.utama', { href: alamat(r, 'sql') }, tj('Buka konsol SQL')))];
}

// ---- tabel hasil ----

function sel(v, dipotong) {
  if (v === null) return h('td.nol', null, 'NULL');
  return h('td', { kelas: dipotong ? 'potong' : '', title: dipotong ? tj('Isinya lebih panjang. Buka barisnya untuk melihat semuanya.') : null }, v);
}
// tabelHasil menggambar kisi baris. kepalaKolom(nama, i) memberi isi tiap judul kolom; buka(baris) dipanggil saat satu baris dipilih.
function tabelHasil({ kolom: k, baris, dipotong = [], kepalaKolom = (n) => n, buka }) {
  const potong = new Set((dipotong || []).map(([i, j]) => i + ':' + j));
  return h('div.tabel-gulir', { tabindex: '0', role: 'region', 'aria-label': tj('Isi tabel') }, h('table.tabel', null,
    h('thead', null, h('tr', null, k.map((n, i) => h('th', { scope: 'col' }, kepalaKolom(n, i))))),
    h('tbody', null, baris.map((b, i) => h('tr', buka && { tabindex: '0', kelas: 'bisa', onclick: () => buka(b), onkeydown: (e) => { if (e.key === 'Enter') buka(b); } }, b.map((v, j) => sel(v, potong.has(i + ':' + j))))))));
}

// ---- isi satu tabel ----

async function halamanTabel(r) {
  const kunci = r.server + '/' + r.db + '/' + r.tabel;
  if (lihat.kunci !== kunci) lihat = { kunci, mulai: 0, jumlah: lihat.jumlah, urut: '', turun: false, kolom: '', cara: 'berisi', nilai: '' };
  const atas = [remah([tj('Semua database'), '#/dbm'], [r.db, alamat(r)], [r.tabel]),
    h('div.dbm-alat', null, pilahLihat([[alamat(r, 't', r.tabel), tj('Isi'), 'isi'], [alamat(r, 't', r.tabel, 'struktur'), tj('Struktur'), 'struktur']], r.struktur ? 'struktur' : 'isi'))];
  if (r.struktur) return [atas, await struktur(r)];
  if (info.izin === 'baca') return [atas, kosong(tj('Butuh izin kelola'), tj('Akun ini hanya boleh melihat struktur tabel, bukan isinya.'))];
  const q = new URLSearchParams({ mulai: lihat.mulai, jumlah: lihat.jumlah });
  if (lihat.urut) { q.set('urut', lihat.urut); if (lihat.turun) q.set('turun', 'true'); }
  if (lihat.kolom) { q.set('kolom', lihat.kolom); q.set('cara', lihat.cara); q.set('nilai', lihat.nilai); }
  const d = await minta('GET', dengan(api(r, `/tabel/${en(r.tabel)}/baris`), diServer(r, q.toString())));
  const nama = d.kolom.map((k) => k.nama), ubah = (v) => { Object.assign(lihat, v); gambar(); };
  const bisaUbah = d.kunci.length > 0;
  // Saringan: satu kolom, satu cara. Yang lebih rumit lewat konsol SQL.
  const pKolom = pilih({ 'aria-label': tj('Kolom yang disaring') }, [['', tj('Semua baris')], ...nama.map((n) => [n, n])], lihat.kolom), pCara = pilih({ 'aria-label': tj('Cara menyaring') }, CARA, lihat.cara),
    pNilai = kolom({ type: 'search', nilai: lihat.nilai, placeholder: 'nilai', 'aria-label': tj('Nilai saringan') });
  const atur = () => { pCara.hidden = !pKolom.value; pNilai.hidden = !pKolom.value || ['kosong', 'terisi'].includes(pCara.value); };
  pKolom.addEventListener('change', atur);
  pCara.addEventListener('change', atur);
  atur();
  const saring = h('form.dbm-saring', { onsubmit: (e) => { e.preventDefault(); ubah({ kolom: pKolom.value, cara: pCara.value, nilai: pNilai.value, mulai: 0 }); } }, pKolom, pCara, pNilai,
    h('button.tombol', { type: 'submit' }, tj('Saring')), lihat.kolom && tombol(tj('Lepas', 'saringan'), () => ubah({ kolom: '', nilai: '', mulai: 0 }), { jenis: 'polos' }));
  const urutkan = (n) => ubah(lihat.urut !== n ? { urut: n, turun: false, mulai: 0 } : lihat.turun ? { urut: '', turun: false, mulai: 0 } : { turun: true, mulai: 0 });
  const kepalaKolom = (n, i) => h('button', { type: 'button', title: tj`${d.kolom[i].jenis}. Tekan untuk mengurutkan`, 'aria-sort': lihat.urut === n ? (lihat.turun ? 'descending' : 'ascending') : null, onclick: () => urutkan(n) },
    d.kunci.includes(n) && h('span.kunci-kolom', { title: tj('Kunci utama') }, '#'), n, lihat.urut === n && h('span', { 'aria-hidden': 'true' }, lihat.turun ? ' ▼' : ' ▲'));
  const buka = (b) => lembarBaris(r, d, Object.fromEntries(d.kunci.map((k) => [k, b[nama.indexOf(k)]])));
  const awal = d.mulai + 1, akhir = d.mulai + d.baris.length;
  return [atas,
    h('div.dbm-alat', null, saring, h('span.dbm-kanan', null, bisaUbah && tombol(tj('Tambah baris'), () => lembarBaris(r, d, null), { ikon: 'tambah', jenis: 'utama' }))),
    !bisaUbah && h('p.antara', null, tj('Tabel ini tidak punya kunci utama, jadi barisnya hanya bisa dilihat. Untuk mengubahnya pakai konsol SQL.')),
    d.baris.length ? tabelHasil({ kolom: nama, baris: d.baris, dipotong: d.dipotong, kepalaKolom, buka: bisaUbah && buka }) : kosong(lihat.kolom ? tj('Tidak ada baris yang cocok') : tj('Tabel ini masih kosong'), lihat.kolom ? tj('Ubah atau lepas saringannya.') : ''),
    h('div.dbm-alat.dbm-kaki', null, h('span.redup', null, d.baris.length ? tj`Baris ${angka(awal)} sampai ${angka(akhir)}` : ''),
      h('span.dbm-kanan', null, pilih({ 'aria-label': tj('Baris tiap halaman'), onchange: (e) => ubah({ jumlah: Number(e.target.value), mulai: 0 }) }, [25, 50, 100, 200].map((n) => [n, n + tj(' baris')]), lihat.jumlah),
        tombol(tj('Sebelumnya'), () => ubah({ mulai: Math.max(0, lihat.mulai - lihat.jumlah) }), { disabled: lihat.mulai === 0 }), tombol(tj('Berikutnya'), () => ubah({ mulai: lihat.mulai + lihat.jumlah }), { disabled: !d.lagi })))];
}

async function struktur(r) {
  const d = await minta('GET', dengan(api(r, `/tabel/${en(r.tabel)}`), diServer(r)));
  return [
    tabelHasil({ kolom: [tj('Kolom'), tj('Jenis'), tj('Boleh NULL'), tj('Bawaan'), tj('Kunci'), tj('Tambahan'), tj('Keterangan')], baris: d.kolom.map((k) => [k.nama, k.jenis, k.boleh_kosong ? tj('ya') : tj('tidak'), k.bawaan, { PRI: tj('utama'), UNI: tj('unik'), MUL: tj('indeks') }[k.kunci] || '', k.tambahan, k.ket]) }),
    d.indeks.length > 0 && h('section.bagian', null, h('div.judul', null, h('h3', null, tj('Indeks'))),
      h('ul.daftar.kotak', null, d.indeks.map((i) => h('li', null, h('div.utama-baris', null, h('span.nama', null, i.nama), h('div.ket', null, h('span', null, i.unik ? tj('unik') : tj('boleh kembar')), h('span', null, i.kolom.join(', ')))))))),
    d.buat && h('section.bagian', null, h('div.judul', null, h('h3', null, tj('Perintah pembuatnya'))), salinPanjang(d.buat)),
  ];
}
const salinPanjang = (teks) => { const s = salin(teks, tj('Salin perintah')); s.classList.add('salin-panjang'); return s; };

// ---- menyunting satu baris ----

function lembarBaris(r, d, kunci) {
  let kotor = false;
  const L = lembar(kunci ? tj('Ubah baris') : tj('Baris baru'), { keras: true, jaga: () => kotor && tj('Perubahan di baris ini belum disimpan.') });
  const jalur = api(r, `/tabel/${en(r.tabel)}`);
  const susun = (nilai, dipotong) => {
    const isian = d.kolom.map((k, i) => {
      const awal = nilai ? nilai[i] : null, mati = k.biner || dipotong.includes(k.nama);
      const panjang = !mati && (JENIS_PANJANG.test(k.jenis) || (awal || '').length > 120 || (awal || '').includes('\n'));
      const tampakJSON = /^json/.test(k.jenis) || /^\s*[[{][\s\S]*[\]}]\s*$/.test(awal || '');
      const ed = panjang && editor({ nilai: awal ?? '', bahasa: tampakJSON ? 'json' : 'teks', baris: 6, label: k.nama });
      const masuk = ed ? ed.area : kolom({ nilai: awal ?? '', disabled: mati, 'aria-label': k.nama, placeholder: !kunci && (k.tambahan.includes('auto_increment') ? tj('diisi otomatis') : k.bawaan !== null ? tj('bawaan: ') + k.bawaan : '') });
      const nol = k.boleh_kosong && !mati && h('input', { type: 'checkbox', checked: kunci ? awal === null : false });
      let disentuh = false;
      masuk.addEventListener('input', () => { disentuh = kotor = true; if (nol) nol.checked = false; });
      if (nol) nol.addEventListener('change', () => { disentuh = kotor = true; });
      return { k, awal, mati, nol, disentuh: () => disentuh, nilai: () => masuk.value,
        el: h('div.ruang', null, h('div.dbm-label', null, h('label', { for: masuk.id || (masuk.id = 'dbm-k' + i) }, k.nama), h('span.redup.kecil', null, k.jenis + (d.kunci.includes(k.nama) ? tj(', kunci utama') : '')),
          nol && h('label.dbm-nol', null, nol, 'NULL')), ed ? ed.el : masuk,
        mati && h('p.bantu', null, k.biner ? tj('Data biner, tidak bisa diubah dari sini.') : tj('Isinya terlalu besar untuk disunting di sini. Ubah lewat konsol SQL.')), k.ket && h('p.bantu', null, k.ket)) };
    });
    const hapus = kunci && PENUH() && tombol(tj('Hapus baris'), async (e) => {
      const t = e.currentTarget;
      if (!(await tanya({ judul: tj('Hapus baris ini?'), isi: tj`Baris dengan ${Object.entries(kunci).map(([a, b]) => `${a} = ${b}`).join(', ')} dihapus dari ${r.tabel} untuk selamanya.`, ya: tj('Hapus baris'), jenis: 'bahaya' }))) return;
      await kerjakan(t, async () => { await minta('DELETE', dengan(jalur + '/baris', diServer(r)), { kunci: JSON.stringify(kunci) }); kotor = false; L.tutup(); kabar('selesai', tj('Baris dihapus')); gambar(); });
    }, { ikon: 'hapus', jenis: 'hapus' });
    L.isi(formulir(isian.map((x) => x.el), async () => {
      const kirim = {};
      for (const x of isian) {
        if (x.mati || !x.disentuh()) continue;
        const v = x.nol?.checked ? null : x.nilai();
        if (v !== x.awal || !kunci) kirim[x.k.nama] = v;
      }
      if (kunci && !Object.keys(kirim).length) throw new Error(tj('Belum ada yang diubah.'));
      const hasil = await minta('POST', dengan(jalur + '/baris', diServer(r)), { kunci: kunci ? JSON.stringify(kunci) : '', nilai: JSON.stringify(kirim) });
      kotor = false;
      L.tutup();
      kabar('selesai', hasil.pesan);
      gambar();
    }, kunci ? tj('Simpan') : tj('Tambah'), { kaki: (t) => L.kaki(hapus, t) }));
  };
  if (!kunci) return void susun(null, []);
  L.isi(memuat());
  minta('GET', dengan(jalur + '/satu', diServer(r, 'kunci=' + en(JSON.stringify(kunci))))).then((s) => L.hidup && susun(s.nilai, s.dipotong || []), (e) => L.hidup && L.isi(kotakGalat(e.message)));
}

// ---- pengguna database ----

const TINGKAT = [['cabut', tj('tidak ada')], ['baca', tj('baca saja')], ['tulis', tj('baca dan tulis')], ['penuh', tj('penuh')]];
const kataTingkat = { baca: tj('baca saja'), tulis: tj('baca dan tulis'), penuh: tj('penuh'), khusus: tj('khusus') };
const pilahAtas = (di) => h('div.dbm-alat', null, pilahLihat([['#/dbm', tj('Database'), 'db'], ['#/dbm/' + AKUN, tj('Pengguna'), 'akun']], di));
const jalurAkun = (r, sisa = '') => dengan('dbm-akun' + sisa, diServer(r));
const asalAkun = (a) => (a.jaringan ? tj('dari container dan jaringan rumah') : tj('hanya dari STB ini'));

async function halamanAkun(r) {
  const [{ akun, port }, { database: semua }] = await Promise.all([minta('GET', jalurAkun(r)), ambil('database', 5000)]);
  const server = [...new Set([UTAMA, ...semua.map((x) => x.server)])], db = semua.filter((x) => x.server === r.server).map((x) => x.nama);
  const ganti = server.length > 1 && pilih({ 'aria-label': tj('Server database'), onchange: (e) => { location.hash = `#/dbm/${AKUN}/${en(e.target.value)}`; } }, server.map((s) => [s, tj('server ') + s]), r.server);
  const ringkas = (a) => (a.global.length ? tj('semua database') : a.izin.length ? a.izin.map((z) => `${z.db}: ${kataTingkat[z.tingkat]}`).join(', ') : tj('belum punya izin'));
  const d = { r, port, db };
  return [pilahAtas('akun'),
    h('div.dbm-alat', null, h('p.antara.dbm-rapat', null, tj('Pengguna MariaDB dan database yang boleh dipakainya. Perubahan izin langsung berlaku.')),
      h('span.dbm-kanan', null, ganti, PENUH() && tombol(tj('Tambah pengguna'), () => lembarAkunBaru(d), { ikon: 'tambah', jenis: 'utama' }))),
    h('ul.daftar.kotak', null, akun.map((a) => h('li', null, h('div.utama-baris', null,
      h('button.nama.dbm-buka', { type: 'button', onclick: () => lembarAkun(d, a) }, a.nama),
      h('div.ket', null, !a.kelola && status('berhenti', tj('akun sistem')), h('span', null, asalAkun(a)), h('span', null, ringkas(a)))), h('div.kanan', null, ikon('kanan')))))];
}

function lembarAkun(d, a) {
  const L = lembar(a.nama, {}), { r } = d;
  const lain = a.izin.filter((z) => !d.db.includes(z.db));
  const baris = (n) => {
    const kini = a.izin.find((z) => z.db === n);
    let nilai = kini ? kini.tingkat : 'cabut';
    const p = pilih({ 'aria-label': tj('Izin di ') + n, disabled: !a.kelola || !PENUH() }, nilai === 'khusus' ? [...TINGKAT, ['khusus', tj('khusus')]] : TINGKAT, nilai);
    p.addEventListener('change', () => kerjakan(p, async () => {
      // Mencabut bisa memutus aplikasi yang sedang jalan, jadi ditanyakan dulu.
      if (p.value === 'cabut' && !(await tanya({ judul: tj`Cabut izin ${a.nama} di ${n}?`, isi: tj('Aplikasi yang memakai pengguna ini tidak bisa lagi membuka database itu, mulai saat ini juga.'), ya: tj('Cabut izin'), jenis: 'bahaya' }))) return void (p.value = nilai);
      try {
        await minta('PUT', jalurAkun(r, `/${en(a.nama)}/izin`), { db: n, tingkat: p.value });
        a.izin = a.izin.filter((z) => z.db !== n).concat(p.value === 'cabut' ? [] : [{ db: n, tingkat: p.value }]);
        kabar('selesai', p.value === 'cabut' ? tj`${a.nama} tidak lagi boleh memakai ${n}` : tj`Izin ${a.nama} di ${n}: ${kataTingkat[p.value]}`);
        nilai = p.value;
        gambar();
      } catch (e) {
        p.value = nilai;
        throw e;
      }
    }));
    return h('li', null, h('div.utama-baris', null, h('span.nama', null, n), kini?.hak && h('div.ket', null, kini.hak.join(', ').toLowerCase())), h('div.kanan', null, p));
  };
  const sandi = a.kelola && info.izin !== 'baca' && tombol(tj('Ganti sandi'), async () => {
    if (!(await tanya({ judul: tj`Ganti sandi ${a.nama}?`, isi: tj('Panel membuatkan sandi baru yang kuat. Aplikasi yang memakai sandi lama akan terputus sampai sandinya diperbarui.'), ya: tj('Ganti sandi') }))) return;
    await kerjakan(null, async () => {
      const h2 = await minta('POST', 'database/sandi', { pengguna: a.nama, server: r.server });
      tampilSandi(L, d, { pengguna: a.nama, sandi: h2.sandi, jaringan: a.jaringan }, tj('Sandi baru'));
    });
  });
  const hapus = a.kelola && PENUH() && tombol(tj('Hapus pengguna'), async (e) => {
    const t = e.currentTarget;
    if (!(await tanya({ judul: tj`Hapus pengguna ${a.nama}?`, isi: tj('Pengguna ini dihapus beserta semua izinnya. Databasenya tetap ada, tetapi aplikasi yang masih memakai pengguna ini akan gagal tersambung.'), ya: tj('Hapus pengguna'), jenis: 'bahaya', ketik: a.nama }))) return;
    await kerjakan(t, async () => { await minta('DELETE', jalurAkun(r, '/' + en(a.nama))); L.tutup(); kabar('selesai', tj`Pengguna ${a.nama} dihapus`); gambar(); });
  }, { ikon: 'hapus', jenis: 'hapus' });
  if (sandi || hapus) L.kaki(hapus, sandi);
  L.isi(
    h('dl.rinci', null, h('dt', null, tj('Masuk', 'akun')), h('dd', null, asalAkun(a) + (a.bersandi ? tj(', dengan sandi') : tj(', tanpa sandi'))), h('dt', null, tj('Asal')), h('dd', null, h('code', null, a.asal.join(', '))),
      a.global.length > 0 && [h('dt', null, tj('Semua database')), h('dd', null, a.global.join(', ').toLowerCase())]),
    !a.kelola && h('p.antara', null, tj('Akun ini dipakai sistem atau dibuat di luar panel, jadi tidak diubah dari sini. Kalau memang perlu, pakai konsol SQL.')),
    h('section.bagian', null, h('div.judul', null, h('h3', null, tj('Izin tiap database'))),
      d.db.length || lain.length ? h('ul.daftar.kotak', null, d.db.map(baris), lain.map((z) => baris(z.db))) : h('p.redup', null, tj('Server ini belum punya database.')),
      a.kelola && h('p.bantu', null, tj('Baca saja: hanya melihat data. Baca dan tulis: juga menambah, mengubah, dan menghapus baris. Penuh: juga membuat dan mengubah tabel.'))));
}

function tampilSandi(L, d, x, judul) {
  L.judul(judul);
  L.kaki(tombol(tj('Sudah saya simpan'), L.tutup, { jenis: 'utama' }));
  const satu = (label, v) => h('div', null, h('span.label', null, label), salin(v, tj`Salin ${label.toLowerCase()}`));
  L.isi(h('p.redup', { gaya: { 'margin-bottom': '1rem' } }, tj('Simpan sekarang. Setelah lembar ini ditutup, sandi tidak bisa dilihat lagi, hanya bisa diganti.')),
    x.db ? caraSambung({ nama: x.db, pengguna: x.pengguna, sandi: x.sandi, jaringan: x.jaringan, port: d.port }) : h('div.kunci-nilai', null, satu(tj('Pengguna'), x.pengguna), satu(tj('Sandi'), x.sandi)));
}

function lembarAkunBaru(d) {
  const L = lembar(tj('Pengguna baru'), { keras: true }), { r } = d;
  const nama = kolom({ name: 'nama', placeholder: 'kasir', maxlength: 32 }), sandi = kolomSandi({ name: 'sandi', autocomplete: 'new-password', placeholder: tj('dibuatkan otomatis') });
  const db = pilih({ name: 'db' }, [['', tj('belum, atur nanti')], ...d.db.map((n) => [n, n])], ''), tingkat = pilih({ name: 'tingkat' }, TINGKAT.slice(1), 'tulis');
  const rTingkat = ruang(tj('Izinnya'), tingkat, tj('Baca saja: hanya melihat data. Baca dan tulis: juga mengubah baris. Penuh: juga membuat dan mengubah tabel.'));
  rTingkat.hidden = true;
  db.addEventListener('change', () => { rTingkat.hidden = !db.value; });
  L.isi(formulir([
    ruang(tj('Nama pengguna'), nama, tj('Huruf kecil, angka, dan garis bawah.')),
    radio('jaringan', tj('Masuk dari mana?'), [['tidak', tj('Hanya program di STB ini'), tj('Tidak bisa dipakai dari container atau perangkat lain.')], ['ya', tj('Container dan perangkat lain di rumah'), tj('Bisa dipakai dari PC, HP, dan container. Tetap butuh sandi.')]], 'tidak'),
    ruang(tj('Sandi'), sandi, tj('Kosongkan supaya dibuatkan sandi yang kuat.')),
    ruang(tj('Boleh memakai database'), db), rTingkat,
  ], async (f) => {
    const x = await minta('POST', jalurAkun(r), { nama: nama.value.trim(), sandi: sandi.value || undefined, jaringan: f.get('jaringan') === 'ya' });
    gambar();
    let galat = '';
    if (db.value) await minta('PUT', jalurAkun(r, `/${en(x.pengguna)}/izin`), { db: db.value, tingkat: tingkat.value }).then(gambar, (e) => { galat = e.message; });
    tampilSandi(L, d, { pengguna: x.pengguna, sandi: x.sandi, jaringan: x.jaringan, db: galat ? '' : db.value }, tj`Pengguna ${x.pengguna} sudah jadi`);
    if (galat) kabar('gagal', tj('Izinnya belum terpasang'), galat);
  }, tj('Buat pengguna'), { kaki: L.kaki }));
  nama.focus();
}

// ---- konsol SQL ----

const BERBAHAYA = /^\s*(drop|truncate)\b|^\s*(delete|update)\b(?![\s\S]*\bwhere\b)/i;

function halamanSQL(r) {
  const k = r.server + '/' + r.db, hasil = h('div.dbm-hasil', { 'aria-live': 'polite' }), batas = pilih({ 'aria-label': tj('Baris terbanyak') }, [100, 200, 500].map((n) => [n, tj`paling banyak ${n} baris`]), 100);
  if (!PENUH()) return [kepalaDB(r, 'sql'), kosong(tj('Butuh izin penuh'), tj('Konsol SQL bisa mengubah dan menghapus apa saja, jadi hanya untuk akun dengan izin penuh.'))];
  const jalan = h('button.tombol.utama', { type: 'button', title: tj('Ctrl+Enter') }, ikon('mulai'), h('span', null, tj('Jalankan')));
  const jalankan = () => kerjakan(jalan, async () => {
    // Kalau ada teks yang dipilih, hanya itu yang dijalankan.
    const a = ed.area, q = (a.selectionEnd > a.selectionStart ? a.value.slice(a.selectionStart, a.selectionEnd) : a.value).trim();
    if (!q) return;
    if (BERBAHAYA.test(q) && !(await tanya({ judul: tj('Jalankan perintah ini?'), isi: tj('Perintah ini menghapus atau mengubah banyak data sekaligus dan tidak bisa dibatalkan. Pastikan sudah ada cadangan.'), ya: tj('Jalankan'), jenis: 'bahaya' }))) return;
    hasil.replaceChildren(memuat(tj('Menjalankan')));
    try {
      const d = await minta('POST', dengan(api(r, '/sql'), diServer(r)), { sql: q, jumlah: Number(batas.value) });
      hasil.replaceChildren(h('p.antara', null, d.kolom.length ? tj`${angka(d.baris.length)} baris${d.lagi ? tj(', masih ada lagi yang tidak ditampilkan') : ''}` : tj`Selesai, ${angka(d.berubah)} baris berubah${d.id_baru ? tj(', id baru ') + d.id_baru : ''}`, ` · ${angka(d.lama_ms)} ms`),
        d.kolom.length > 0 && tabelHasil(d));
    } catch (e) {
      if (e.status === 401) throw e;
      hasil.replaceChildren(kotakGalat(e.message));
    }
  });
  const ed = editor({ nilai: konsol.get(k) ?? '', bahasa: 'sql', baris: 9, jalankan, label: tj('Perintah SQL') });
  ed.area.addEventListener('input', () => konsol.set(k, ed.nilai));
  ed.area.placeholder = tj('SELECT * FROM nama_tabel LIMIT 50');
  jalan.onclick = jalankan;
  return [kepalaDB(r, 'sql'), ed.el, h('div.dbm-alat', null, jalan, batas, h('span.redup.kecil', null, tj('Satu perintah sekali jalan, berjalan sebagai root MariaDB dan dihentikan setelah 30 detik.'))), hasil];
}

addEventListener('hashchange', () => { if (/^#\/dbm(\/|$)/.test(location.hash)) gambar(); });

const dbm = {
  judul: tj('Isi data'), induk: 'database', plugin: 'dbm',
  muat: async () => ({}),
  tampil: () => [kepala(tj('Database')), pilahDB('dbm'), h('div', { id: 'dbm' })],
  pasca: (isi) => { if (isi.querySelector('#dbm')?.dataset.rute !== location.hash) gambar(); },
};

export const halamanDbm = { dbm };
