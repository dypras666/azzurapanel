// Halaman Database, Cadangan, dan Server MariaDB.
import { lokal, tj } from './bahasa.js';
import { angka, h, ikon, lalu, persen, tombol, ukuran } from './dom.js';
import { alamatDB, coba, en, kepala, kirimBerkas, kosong, kotakLog, pilahan, status, terpasang } from './bagian.js';
import { lembarPindah, pilihLokasi } from './penyimpanan.js';
import { replikasiMaria } from './replikasi.js';
import { ambil, formulir, kabar, kerjakan, kolom, kolomSandi, kotakGalat, lembar, memuat, minta, pantau, pilih, radio, ruang, salin, segarkan, tanya } from './inti.js';

// Nama database boleh sama di dua server, jadi di luar server utama kuncinya memuat nama server.
const UTAMA = 'utama';
export const kunciDB = (x) => (x.server === UTAMA ? x.nama : x.server + '/' + x.nama);
export const tautanDB = (x) => '#/database/' + kunciDB(x).split('/').map(en).join('/');
const uraiDB = (k) => (k.includes('/') ? { server: k.split('/')[0], nama: k.split('/')[1] } : { server: UTAMA, nama: k });
const namaDB = (x) => (x.server === UTAMA ? x.nama : tj`${x.nama} di server ${x.server}`);
const pilihanDB = (db) => db.map((x) => [kunciDB(x), namaDB(x)]);
export function cadanganTerakhir(l) {
  const out = {};
  for (const c of l || []) if (c.jenis !== 'unggahan') out[kunciDB({ server: c.server, nama: c.db })] ??= c.waktu;
  return (x) => out[kunciDB(x)];
}

// Tab Isi data hanya ada selama plugin AzzrDbManager aktif.
export const pilahDB = (di) => pilahan(tj('Bagian database'), [['database', tj('Database')], terpasang('dbm') && ['dbm', tj('Isi data')], ['cadangan', tj('Cadangan')], ['mariadb', tj('Server')]].filter(Boolean), di);
const cadangkan = (e, x) => kerjakan(e.currentTarget, async () => pantau(await minta('POST', 'cadangan', { nama: x.nama, server: x.server })));

const database = {
  judul: tj('Database'), ikon: 'database', jeda: 30000,
  muat: async () => { const [d, b] = await Promise.all([ambil('database', 2000), coba(ambil('cadangan', 2000))]); return { d: d.database, mati: d.server_mati || [], b: b.cadangan }; },
  tampil: ({ d, mati, b }) => {
    const akhir = cadanganTerakhir(b), banyak = mati.length > 0 || d.some((x) => x.server !== UTAMA);
    return [
      kepala(tj('Database'), [d.length > 0 && tombol(tj('Impor SQL'), () => impor(d), { ikon: 'unggah' }), h('a.tombol.utama', { href: '#/database/baru' }, ikon('tambah'), tj('Buat database'))]),
      pilahDB('database'),
      mati.length > 0 && h('p.antara', { kunci: 'mati' }, tj`Server ${mati.join(', ')} sedang mati, jadi databasenya tidak tampil. `, h('a', { href: '#/mariadb' }, tj('Buka daftar server'))),
      d.length ? h('ul.daftar.kotak', null, d.map((x) => h('li', { kunci: kunciDB(x) }, h('div.utama-baris', null, h('a.nama', { href: tautanDB(x) }, x.nama),
        h('div.ket', null, banyak && h('span', null, tj('server ') + x.server), h('span', null, tj`${ukuran(x.ukuran)}, ${angka(x.tabel)} tabel`), h('span', null, akhir(x) ? tj('dicadangkan ') + lalu(akhir(x)) : tj('belum pernah dicadangkan')))),
        h('div.kanan', null, tombol(tj('Cadangkan'), (e) => cadangkan(e, x), { jenis: 'ringkas', 'aria-label': tj('Cadangkan ') + namaDB(x) })))))
        : kosong(tj('Belum ada database'), tj('Database MariaDB cocok dengan aplikasi PHP, WordPress, dan proyek di Laragon.'), h('a.tombol.utama', { href: '#/database/baru' }, tj('Buat database pertama'))),
    ];
  },
  lembar: (kunci, tutup) => (kunci === 'baru' ? lembarDBBaru(tutup) : lembarDB(uraiDB(kunci), tutup)),
};

export function caraSambung({ nama, pengguna, sandi, jaringan, port }) {
  const satu = (label, v) => h('div', null, h('span.label', null, label), salin(v, tj`Salin ${label.toLowerCase()}`));
  return h('div.kunci-nilai', null, satu(tj('Database'), nama), satu(tj('Pengguna'), pengguna), sandi && satu(tj('Sandi'), sandi),
    jaringan ? [satu(tj('Alamat dari PC atau HP'), `${alamatDB()}:${port}`), satu(tj('Alamat dari dalam container'), `host.containers.internal:${port}`)] : satu(tj('Alamat, hanya dari STB ini'), `127.0.0.1:${port}`),
    sandi && satu(tj('DATABASE_URL untuk aplikasi di STB'), `mysql://${en(pengguna)}:${en(sandi)}@127.0.0.1:${port}/${nama}`));
}

function lembarDBBaru(tutup) {
  const L = lembar(tj('Database baru'), { tutup, keras: true });
  const nama = kolom({ name: 'nama', placeholder: 'toko', maxlength: 48 }), orang = kolom({ name: 'pengguna', placeholder: tj('sama dengan nama database'), maxlength: 32 }), sandi = kolomSandi({ name: 'sandi', autocomplete: 'new-password', placeholder: tj('dibuatkan otomatis') }), letak = h('div', { hidden: true });
  const server = pilih({ name: 'server' }, [[UTAMA, tj('utama')]], UTAMA);
  L.isi(formulir([
    ruang(tj('Nama database'), nama, tj('Huruf kecil, angka, dan garis bawah.')), letak,
    radio('jaringan', tj('Dipakai dari mana?'), [['ya', tj('Container dan perangkat lain di rumah'), tj('Bisa dihubungi dari PC, HP, dan container. Tetap butuh sandi.')], ['tidak', tj('Hanya program di STB ini'), tj('Tidak bisa dihubungi dari container atau perangkat lain.')]], 'ya'),
    h('details.lanjut', null, h('summary', null, tj('Atur pengguna dan sandi sendiri')), h('div.isian', null, ruang(tj('Pengguna'), orang), ruang(tj('Sandi'), sandi, tj('Kosongkan supaya dibuatkan sandi yang kuat.')))),
  ], async (f) => {
    const r = await minta('POST', 'database', { nama: nama.value.trim(), pengguna: orang.value.trim() || undefined, sandi: sandi.value || undefined, jaringan: f.get('jaringan') === 'ya', server: server.value });
    segarkan();
    L.kaki(tombol(tj('Sudah saya simpan'), L.tutup, { jenis: 'utama' }));
    L.isi(h('h3', null, tj`Database ${r.nama} sudah jadi`), h('p.redup', { gaya: { margin: '.25rem 0 1rem' } }, tj('Simpan sandinya sekarang. Setelah lembar ini ditutup, sandi tidak bisa dilihat lagi, hanya bisa diganti.')), caraSambung(r));
  }, tj('Buat database'), { kaki: L.kaki }));
  nama.focus();
  // Pilihan server hanya muncul kalau memang ada lebih dari satu.
  coba(ambil('mariadb', 10000)).then(({ server: l = [] }) => {
    const hidup = l.filter((s) => s.keadaan === 'jalan');
    if (hidup.length < 2) return;
    server.replaceChildren(...hidup.map((s) => h('option', { value: s.nama }, tj`${judulServer(s)}, server ${s.nama}`)));
    letak.replaceChildren(ruang(tj('Server'), server, tj('Pilih versi MariaDB yang dibutuhkan aplikasinya.')));
    letak.hidden = false;
  }, () => {});
  return L;
}

function lembarDB({ server, nama }, tutup) {
  const L = lembar(nama, { tutup });
  L.hidupkan(async () => {
    const [{ database: l }, { cadangan: b }] = await Promise.all([ambil('database', 2000), ambil('cadangan', 2000)]), d = l.find((x) => x.nama === nama && x.server === server);
    if (!d) throw Object.assign(new Error(tj('Database ini sudah tidak ada.')), { status: 404 });
    const punya = b.filter((x) => x.db === nama && x.server === server), port = d.port;
    return [
      h('div.deret', null, tombol(tj('Cadangkan'), (e) => cadangkan(e, d), { ikon: 'unduh', jenis: 'utama' }), terpasang('dbm') && h('a.tombol', { href: `#/dbm/${en(d.server)}/${en(d.nama)}` }, tj('Lihat isi')), tombol(tj('Impor SQL'), () => impor(l, kunciDB(d)), { ikon: 'unggah' }), tombol(tj('Salin ke versi lain'), () => salinDB(d), { ikon: 'salin' }),
        tombol(tj('Hapus'), (e) => hapusDB(e, d, L), { ikon: 'hapus', jenis: 'hapus' })),
      h('dl.rinci', null, h('dt', null, tj('Ukuran')), h('dd', null, ukuran(d.ukuran)), h('dt', null, tj('Tabel')), h('dd', null, angka(d.tabel)), h('dt', null, tj('Server')), h('dd', null, h('a', { href: '#/mariadb/' + en(server) }, server)),
        h('dt', null, tj('Alamat')), h('dd', null, d.pengguna.some((p) => p.jaringan) ? h('ul', null, h('li', null, tj('PC atau HP: '), h('code', null, `${alamatDB()}:${port}`)), h('li', null, tj('Container: '), h('code', null, `host.containers.internal:${port}`)), h('li', null, tj('Aplikasi di STB: '), h('code', null, `127.0.0.1:${port}`))) : h('code', null, `127.0.0.1:${port}`))),
      h('section.bagian', null, h('div.judul', null, h('h3', null, tj('Pengguna'))), d.pengguna.length ? h('ul.daftar.kotak', null, d.pengguna.map((p) => h('li', { kunci: p.nama + p.jaringan }, h('div.utama-baris', null, h('span.nama', null, p.nama), h('div.ket', null, p.jaringan ? tj('dari container dan jaringan rumah') : tj('hanya dari STB ini'))),
        h('div.kanan', null, tombol(tj('Ganti sandi'), () => gantiSandiDB(d, p), { jenis: 'ringkas' }))))) : h('p.redup', null, tj('Tidak ada pengguna khusus untuk database ini.'))),
      h('section.bagian', null, h('div.judul', null, h('h3', null, tj('Cadangan'))), punya.length ? daftarCadangan(punya.slice(0, 8), l) : h('p.redup', null, tj('Belum ada cadangan.'))),
    ];
  }, 8000);
  return L;
}

async function gantiSandiDB(d, p) {
  if (!(await tanya({ judul: tj`Ganti sandi ${p.nama}?`, isi: tj('Panel membuatkan sandi baru yang kuat. Aplikasi yang memakai sandi lama akan terputus sampai sandinya diperbarui.'), ya: tj('Ganti sandi') }))) return;
  await kerjakan(null, async () => {
    const r = await minta('POST', 'database/sandi', { pengguna: p.nama, server: d.server }), L = lembar(tj('Sandi baru'), { keras: true });
    L.kaki(tombol(tj('Sudah saya simpan'), L.tutup, { jenis: 'utama' }));
    L.isi(h('p.redup', { gaya: { 'margin-bottom': '1rem' } }, tj('Simpan sekarang. Setelah lembar ini ditutup, sandi tidak bisa dilihat lagi.')), caraSambung({ nama: d.nama, pengguna: p.nama, sandi: r.sandi, jaringan: p.jaringan, port: d.port }));
  });
}

async function hapusDB(e, d, L) {
  const t = e.currentTarget;
  if (await tanya({ judul: tj`Hapus database ${d.nama}?`, isi: tj('Isinya dicadangkan dulu, lalu database dan penggunanya dihapus. Aplikasi yang memakainya akan berhenti bekerja.'), ya: tj('Hapus database'), jenis: 'bahaya', ketik: d.nama })) {
    await kerjakan(t, async () => { pantau(await minta('DELETE', 'database/' + en(d.nama), { server: d.server })); L.tutup(); });
  }
}

async function salinDB(d) {
  const L = lembar(tj('Salin ') + d.nama, { keras: true });
  L.isi(memuat());
  try {
    const lain = (await ambil('mariadb', 5000)).server.filter((s) => s.keadaan === 'jalan' && s.nama !== d.server);
    if (!lain.length) return void L.isi(h('p', null, tj('Belum ada server MariaDB lain yang menyala. Tambah versi yang mau dicoba dulu, lalu salin database ini ke sana. Yang asli tidak berubah.')), h('p', { gaya: { 'margin-top': '1rem' } }, h('a.tombol.utama', { href: '#/mariadb/baru', onclick: L.tutup }, tj('Tambah versi'))));
    const ke = pilih({ name: 'ke' }, lain.map((s) => [s.nama, tj`${judulServer(s)}, server ${s.nama}`]), lain[0].nama), nama = kolom({ name: 'nama', nilai: d.nama, maxlength: 48 });
    L.isi(formulir([h('p.redup', null, tj('Isi database disalin beserta pengguna dan sandinya. Yang asli tidak berubah, jadi cocok untuk mencoba versi MariaDB lain.')), ruang(tj('Ke server'), ke), ruang(tj('Nama di sana'), nama)], async () => {
      const n = nama.value.trim();
      pantau(await minta('POST', `database/${en(d.nama)}/salin`, { server: d.server, ke: ke.value, nama_baru: n && n !== d.nama ? n : undefined }));
      L.tutup();
    }, tj('Salin'), { kaki: L.kaki }));
  } catch (e) { L.isi(kotakGalat(e.message)); }
}

// ---- cadangan ----

const namaJenis = { otomatis: tj('harian'), manual: tj('manual'), 'sebelum-hapus': tj('sebelum dihapus'), 'sebelum-pulih': tj('sebelum dipulihkan'), 'sebelum-perbarui': tj('sebelum server diperbarui'), unggahan: tj('unggahan') };
function daftarCadangan(l, db, denganNama) {
  return h('ul.daftar.kotak', null, l.map((c) => h('li', { kunci: c.berkas }, h('div.utama-baris', null, h('span.nama', null, denganNama ? c.db : lalu(c.waktu)),
    h('div.ket', null, denganNama && h('span', null, lalu(c.waktu)), denganNama && c.server !== UTAMA && h('span', null, tj('server ') + c.server), h('span', null, namaJenis[c.jenis]), h('span', null, ukuran(c.ukuran)))),
    h('div.kanan', { gaya: { gap: '0' } }, h('a.bulat', { href: `/api/v1/cadangan/${en(c.berkas)}/unduh`, download: c.berkas, 'aria-label': tj`Unduh cadangan ${c.db}`, title: tj('Unduh') }, ikon('unduh')),
      h('button.bulat', { type: 'button', 'aria-label': tj`Hapus cadangan ${c.db}`, title: tj('Hapus'), onclick: (e) => hapusCadangan(e, c) }, ikon('hapus')),
      tombol(tj('Pulihkan'), () => pulihkan(c, db), { jenis: 'ringkas', 'aria-label': tj`Pulihkan cadangan ${c.db}`, gaya: { 'margin-left': '.375rem' } })))));
}

function pulihkan(c, db) {
  const L = lembar(tj('Pulihkan cadangan'), { keras: true }), tujuan = pilih({ name: 'nama' }, pilihanDB(db), kunciDB({ server: c.server, nama: c.db }));
  if (!db.length) return void L.isi(h('p', null, tj`Buat dulu database bernama ${c.db}, lalu pulihkan cadangan ini ke sana.`), h('p', { gaya: { 'margin-top': '1rem' } }, h('a.tombol.utama', { href: '#/database/baru', onclick: L.tutup }, tj('Buat database'))));
  L.isi(formulir([h('p.redup', null, tj`Cadangan ${c.db}, ${lalu(c.waktu)}, ${ukuran(c.ukuran)}.`), ruang(tj('Pulihkan ke database'), tujuan, tj('Tabel yang bernama sama akan ditimpa. Isi yang sekarang dicadangkan dulu, jadi masih bisa dikembalikan.'))], async () => {
    pantau(await minta('POST', `cadangan/${en(c.berkas)}/pulihkan`, uraiDB(tujuan.value)));
    L.tutup();
  }, tj('Pulihkan'), { kaki: L.kaki }));
}
async function hapusCadangan(e, c) {
  const t = e.currentTarget;
  if (await tanya({ judul: tj('Hapus cadangan ini?'), isi: tj`Cadangan ${c.db} dari ${lalu(c.waktu)} dihapus untuk selamanya.`, ya: tj('Hapus cadangan'), jenis: 'bahaya' })) await kerjakan(t, async () => { await minta('DELETE', 'cadangan/' + en(c.berkas)); segarkan(); });
}

function impor(db, terpilih) {
  const L = lembar(tj('Impor SQL'), { keras: true }), berkas = h('input', { type: 'file', accept: '.sql,.gz', name: 'berkas' }), tujuan = pilih({ name: 'nama' }, pilihanDB(db), terpilih || kunciDB(db[0]));
  L.isi(formulir([ruang(tj('Berkas'), berkas, tj('Hasil ekspor .sql atau .sql.gz dari HeidiSQL, phpMyAdmin, atau mysqldump.')), ruang(tj('Masukkan ke database'), tujuan, tj('Tabel yang bernama sama akan ditimpa. Isi yang sekarang dicadangkan dulu.'))], async (f, t) => {
    const b = berkas.files[0], ke = uraiDB(tujuan.value);
    if (!b) throw new Error(tj('Pilih berkasnya dulu.'));
    const semula = t.textContent;
    try {
      const c = await kirimBerkas(b, `cadangan/unggah?nama=${en(ke.nama)}&server=${en(ke.server)}`, (p) => { t.textContent = p < 100 ? tj`Mengunggah ${persen(Math.floor(p))}` : tj('Memeriksa berkas'); });
      pantau(await minta('POST', `cadangan/${en(c.berkas)}/pulihkan`, ke));
      L.tutup();
    } finally { t.textContent = semula; }
  }, tj('Impor'), { kaki: L.kaki }));
}

const cadangan = {
  judul: tj('Cadangan'), induk: 'database', jeda: 30000,
  muat: async () => { const [b, d, s] = await Promise.all([ambil('cadangan', 2000), coba(ambil('database', 10000)), ambil('setelan', 10000)]); return { b: b.cadangan, d: d.database || [], s }; },
  tampil: ({ b, d, s }) => [
    kepala(tj('Database'), d.length > 0 && tombol(tj('Impor SQL'), () => impor(d), { ikon: 'unggah' })),
    pilahDB('cadangan'),
    h('p.antara', null, s.cadangan_aktif ? tj`Semua database dicadangkan tiap hari pukul ${String(s.cadangan_jam).padStart(2, '0')}.00, dan ${s.cadangan_simpan} cadangan terakhir disimpan. ` : tj('Cadangan harian sedang dimatikan. '),
      h('a', { href: '#/pengaturan/cadangan' }, tj('Ubah jadwal')), tj('. Berkasnya ada di penyimpanan STB yang sama, jadi sesekali unduh ke PC.')),
    b.length ? daftarCadangan(b, d, true) : kosong(tj('Belum ada cadangan'), tj('Cadangan harian akan muncul di sini. Bisa juga dibuat sekarang dari daftar database.')),
  ],
};

// ---- server MariaDB ----

const judulServer = (s) => (tj('MariaDB ') + (s.versi || s.seri || '')).trim();
const statusServer = (s) => status(s.keadaan, { jalan: tj('Jalan'), berhenti: tj('Mati'), gagal: tj('Gagal') }[s.keadaan] || s.keadaan);
const sampai = (t) => (t ? tj('diperbarui sampai ') + new Date(t).toLocaleDateString(lokal, { month: 'long', year: 'numeric' }) : tj('rilis singkat'));
const pilihanSeri = (l) => l.map((x) => [x.seri, `${x.seri}${x.lts ? tj(' LTS') : ''}, ${sampai(x.habis)}`]);
const pilihanCache = (kini) => [...new Set([16, 32, 64, 128, 256, 512, kini])].filter(Boolean).sort((a, b) => a - b).map((n) => [n, n + ' MB']);
const banding = (a, b) => a.localeCompare(b, undefined, { numeric: true });

async function aksiServer(e, s, aksi) {
  const t = e.currentTarget;
  if (aksi === 'henti' && !(await tanya({ judul: tj`Hentikan server ${s.nama}?`, isi: tj('Semua aplikasi yang memakai database di server ini berhenti bekerja sampai dinyalakan lagi.'), ya: tj('Hentikan'), jenis: 'bahaya' }))) return;
  await kerjakan(t, async () => { try { await minta('POST', `mariadb/${en(s.nama)}/aksi`, { aksi }); } finally { segarkan(); } });
}

const mariadb = {
  judul: tj('Server MariaDB'), induk: 'database', jeda: 15000,
  muat: async () => { const [m, d] = await Promise.all([ambil('mariadb', 2000), coba(ambil('database', 10000))]); return { l: m.server, d: d.database || [] }; },
  tampil: ({ l, d }) => [
    kepala(tj('Database'), h('div.deret', null, h('a.tombol', { href: '#/mariadb/replika.baru' }, tj('Tambah replika')), h('a.tombol.utama', { href: '#/mariadb/baru' }, ikon('tambah'), tj('Tambah versi')))),
    pilahDB('mariadb'),
    h('p.antara', null, tj('Beberapa versi MariaDB bisa berjalan berdampingan, masing-masing dengan port dan data sendiri. Satu server sudah cukup kalau aplikasinya tidak meminta versi tertentu.')),
    h('ul.daftar.kotak', null, l.map((s) => h('li', { kunci: s.nama }, h('div.utama-baris', null, h('a.nama', { href: '#/mariadb/' + en(s.nama) }, judulServer(s)),
      h('div.ket', null, statusServer(s), h('span', null, tj('server ') + s.nama), s.replika && h('span', null, tj('replika')), h('span', null, tj('port ') + s.port), h('span', null, tj`${angka(d.filter((x) => x.server === s.nama).length)} database`))),
      h('div.kanan', null, s.keadaan === 'jalan' ? h('div.ukur', null, h('div', null, ukuran(s.memori)), h('div', null, tj`CPU ${persen(s.cpu_persen)}`)) : tombol(tj('Nyalakan'), (e) => aksiServer(e, s, 'mulai'), { ikon: 'mulai', jenis: 'ringkas', 'aria-label': tj('Nyalakan server ') + s.nama }))))),
  ],
  lembar: (kunci, tutup) => (kunci === 'baru' ? lembarServerBaru(tutup) : kunci === 'replika.baru' ? lembarReplikaBaru(tutup) : lembarServer(kunci, tutup)),
};

function lembarServer(nama, tutup) {
  const L = lembar(tj('Server ') + nama, { tutup });
  const rahasia = {};
  L.hidupkan(async () => {
    const [{ server: l, tersedia }, { database: d = [] }, log, r] = await Promise.all([ambil('mariadb', 2000), coba(ambil('database', 10000)), coba(minta('GET', `mariadb/${en(nama)}/log?baris=200`)), coba(minta('GET', `mariadb/${en(nama)}/replikasi`))]), s = l.find((x) => x.nama === nama);
    if (!s) throw Object.assign(new Error(tj('Server ini sudah tidak ada.')), { status: 404 });
    const punya = d.filter((x) => x.server === nama), dukung = tersedia.find((x) => x.seri === s.seri), aksi = async (e, a) => { await aksiServer(e, s, a); L.segarkan(); };
    return [
      h('div.deret', null, s.keadaan === 'jalan' ? [tombol(tj('Mulai ulang'), (e) => aksi(e, 'ulang'), { ikon: 'ulang' }), tombol(tj('Hentikan'), (e) => aksi(e, 'henti'), { ikon: 'henti' })] : tombol(tj('Nyalakan'), (e) => aksi(e, 'mulai'), { ikon: 'mulai', jenis: 'utama' }),
        !s.utama && [tombol(tj('Perbarui'), () => perbaruiServer(s, tersedia), { ikon: 'unduh' }), tombol(tj('Pindahkan data'), () => lembarPindah(tj('server ') + s.nama, 'mariadb/' + en(s.nama), s.lokasi, () => { if (L.hidup) L.segarkan(); }), { ikon: 'pindah' }), tombol(tj('Hapus'), (e) => hapusServer(e, s, punya, L), { ikon: 'hapus', jenis: 'hapus' })]),
      h('dl.rinci', null, h('dt', null, tj('Keadaan')), h('dd', null, statusServer(s)), h('dt', null, tj('Versi')), h('dd', null, judulServer(s), dukung && h('div.kecil.redup', null, `${dukung.lts ? tj('LTS, ') : ''}${sampai(dukung.habis)}`)),
        h('dt', null, tj('Port')), h('dd', null, s.port), s.keadaan === 'jalan' && [h('dt', null, tj('Pemakaian')), h('dd', null, tj`${ukuran(s.memori)}, CPU ${persen(s.cpu_persen)}`)], s.memori_mb > 0 && [h('dt', null, tj('Cache data')), h('dd', null, s.memori_mb + ' MB')],
        !s.utama && [h('dt', null, tj('Tempat data')), h('dd', null, s.lokasi || tj('Penyimpanan STB'))],
        h('dt', null, tj('Database')), h('dd', null, punya.length ? h('ul', null, punya.map((x) => h('li', null, h('a', { href: tautanDB(x) }, x.nama)))) : s.keadaan === 'jalan' ? tj('belum ada') : tj('tidak terbaca karena server mati')),
        s.utama && [h('dt', null, tj('Pembaruan')), h('dd', null, tj('ikut pembaruan Debian di STB'))]),
      s.keadaan === 'jalan' && replikasiMaria(s, r, rahasia, () => { if (L.hidup) L.segarkan(); }),
      h('section.bagian', null, h('div.judul', null, h('h3', null, tj('Log'))), log.gagal ? kotakGalat(log.gagal) : kotakLog(log.log, tj('Log server'))),
    ];
  }, 6000);
  return L;
}

function lembarServerBaru(tutup) {
  const L = lembar(tj('Tambah versi MariaDB'), { tutup, keras: true });
  L.isi(memuat());
  (async () => {
    const [{ server: l, tersedia }, s, lokasi] = await Promise.all([ambil('mariadb', 2000), coba(ambil('sistem', 10000)), pilihLokasi()]);
    if (!L.hidup) return;
    const utama = l.find((x) => x.utama), usul = tersedia.find((x) => x.lts && x.seri !== utama?.seri) || tersedia[0], namaSeri = (v) => { let n = 'v' + v.replace('.', '-'); while (l.some((x) => x.nama === n)) n += 'b'; return n; };
    const seri = pilih({ name: 'seri' }, pilihanSeri(tersedia), usul?.seri), nama = kolom({ name: 'nama', nilai: namaSeri(seri.value), maxlength: 20 }), cache = pilih({ name: 'memori' }, pilihanCache(), 64), port = kolom({ name: 'port', inputmode: 'numeric', maxlength: 5, placeholder: tj('dipilihkan mulai dari 3307') });
    let terisi = nama.value;
    seri.addEventListener('change', () => { if (nama.value === terisi) nama.value = terisi = namaSeri(seri.value); });
    L.isi(formulir([
      h('p.redup', null, tj('Tiap server memakai sekitar 100 MB RAM walau sedang tidak dipakai.') + (s.ram ? tj` RAM yang masih lega sekarang ${ukuran(s.ram.total - s.ram.terpakai)}.` : '')),
      ruang(tj('Versi'), seri, tj('Pilih yang diminta aplikasinya. LTS adalah versi yang diperbarui bertahun-tahun.')), ruang(tj('Nama server'), nama, tj('Huruf kecil, angka, dan tanda hubung.')), ruang(tj('Cache data'), cache, tj('RAM untuk data yang sering dibaca. Bisa diubah nanti.')), lokasi.el,
      h('details.lanjut', null, h('summary', null, tj('Pengaturan lanjutan')), h('div.isian', null, ruang(tj('Port'), port))),
    ], async () => {
      if (port.value.trim() && !/^\d+$/.test(port.value.trim())) throw new Error(tj('Port harus berupa angka.'));
      pantau(await minta('POST', 'mariadb', { nama: nama.value.trim(), seri: seri.value, memori_mb: Number(cache.value), port: Number(port.value) || undefined, lokasi: lokasi.nilai() || undefined }));
      L.tutup();
    }, tj('Tambah server'), { kaki: L.kaki }));
  })().catch((e) => L.isi(kotakGalat(e.message)));
  return L;
}

function lembarReplikaBaru(tutup) {
  const L = lembar(tj('Tambah replika MariaDB'), { tutup, keras: true });
  L.isi(memuat());
  (async () => {
    const [{ server: l }, lokasi] = await Promise.all([ambil('mariadb', 2000), pilihLokasi()]);
    if (!L.hidup) return;
    const asal = l.filter((x) => !x.replika), LAIN = '-', namaBaru = () => { let n = 'replika', i = 2; while (l.some((x) => x.nama === n)) n = 'replika' + i++; return n; };
    const dari = pilih({ name: 'dari' }, [...asal.map((x) => [x.nama, tj`Server ${x.nama} di STB ini`]), [LAIN, tj('Server di STB lain')]], asal[0]?.nama), nama = kolom({ name: 'nama', nilai: namaBaru(), maxlength: 20 }), cache = pilih({ name: 'memori' }, pilihanCache(), 64);
    const alamat = kolom({ name: 'alamat', placeholder: '192.168.1.50' }), port = kolom({ name: 'port_utama', inputmode: 'numeric', maxlength: 5, nilai: '3306' }), sandi = kolom({ name: 'sandi', autocomplete: 'off', maxlength: 64 });
    const jauh = h('div.isian', null, ruang(tj('Alamat server utama'), alamat, tj('Alamat IP STB-nya di jaringan rumah.')), ruang(tj('Port'), port), ruang(tj('Sandi replikasi'), sandi, tj('Ada di server utama: Database, Server, buka servernya, bagian Replikasi.')));
    const atur = () => { jauh.hidden = dari.value !== LAIN; };
    dari.addEventListener('change', atur); atur();
    L.isi(formulir([
      h('p.redup', null, tj('Semua database dan penggunanya disalin, lalu terus mengikuti server utama. Butuh sekitar 100 MB RAM dan ruang sebesar databasenya. Server utamanya harus sudah membuka replikasi.')),
      ruang(tj('Mengikuti'), dari), jauh, ruang(tj('Nama server'), nama, tj('Huruf kecil, angka, dan tanda hubung.')), ruang(tj('Cache data'), cache, tj('RAM untuk data yang sering dibaca. Bisa diubah nanti.')), lokasi.el,
    ], async () => {
      const lain = dari.value === LAIN;
      if (lain && !/^\d+$/.test(port.value.trim())) throw new Error(tj('Port harus berupa angka.'));
      pantau(await minta('POST', 'mariadb-replika', { nama: nama.value.trim(), memori_mb: Number(cache.value), lokasi: lokasi.nilai() || undefined, ...(lain ? { alamat: alamat.value.trim(), port_utama: Number(port.value), sandi: sandi.value.trim() } : { dari: dari.value }) }));
      L.tutup();
    }, tj('Tambah replika'), { kaki: L.kaki }));
  })().catch((e) => L.isi(kotakGalat(e.message)));
  return L;
}

function perbaruiServer(s, tersedia) {
  const L = lembar(tj('Perbarui server ') + s.nama, { keras: true }), l = tersedia.filter((x) => banding(x.seri, s.seri) >= 0);
  if (!l.some((x) => x.seri === s.seri)) l.push({ seri: s.seri });
  const seri = pilih({ name: 'seri' }, l.map((x) => [x.seri, x.seri === s.seri ? tj`${x.seri}, rilis terbaru` : pilihanSeri([x])[0][1]]), s.seri), cache = pilih({ name: 'memori' }, pilihanCache(s.memori_mb), s.memori_mb);
  L.isi(formulir([h('p.redup', null, tj('Semua database di server ini dicadangkan dulu, lalu server berhenti sebentar selama diperbarui.')), ruang(tj('Versi'), seri, tj('Setelah naik ke versi yang lebih baru, server tidak bisa kembali ke versi lama. Untuk mencoba dulu, tambah server baru lalu salin databasenya.')), ruang(tj('Cache data'), cache)], async () => {
    pantau(await minta('POST', `mariadb/${en(s.nama)}/perbarui`, { seri: seri.value, memori_mb: Number(cache.value) }));
    L.tutup();
  }, tj('Perbarui'), { kaki: L.kaki }));
}

async function hapusServer(e, s, punya, L) {
  const t = e.currentTarget, tanpa = h('input', { type: 'checkbox' }), hidup = s.keadaan === 'jalan';
  if (!(await tanya({ judul: tj`Hapus server ${s.nama}?`, isi: (punya.length ? tj`${punya.length} database di dalamnya dicadangkan dulu, lalu server` : tj('Isinya dicadangkan dulu, lalu server')) + tj(' beserta datanya dihapus. Aplikasi yang memakainya berhenti bekerja.'),
    tambahan: !hidup && h('label.centang', null, tanpa, tj('Hapus tanpa dicadangkan, karena server tidak bisa menyala')), ya: tj('Hapus server'), jenis: 'bahaya', ketik: s.nama }))) return;
  await kerjakan(t, async () => { pantau(await minta('DELETE', 'mariadb/' + en(s.nama), { tanpa_cadangan: tanpa.checked })); L.tutup(); });
}

export const halamanDatabase = { database, cadangan, mariadb };
