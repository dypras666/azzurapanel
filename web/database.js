// Halaman Database, Cadangan, dan Server MariaDB.
import { angka, h, ikon, lalu, persen, tombol, ukuran } from './dom.js';
import { alamatDB, coba, en, kepala, kirimBerkas, kosong, kotakLog, pilahan, status, terpasang } from './bagian.js';
import { ambil, formulir, kabar, kerjakan, kolom, kolomSandi, kotakGalat, lembar, memuat, minta, pantau, pilih, radio, ruang, salin, segarkan, tanya } from './inti.js';

// Nama database boleh sama di dua server, jadi di luar server utama kuncinya memuat nama server.
const UTAMA = 'utama';
export const kunciDB = (x) => (x.server === UTAMA ? x.nama : x.server + '/' + x.nama);
export const tautanDB = (x) => '#/database/' + kunciDB(x).split('/').map(en).join('/');
const uraiDB = (k) => (k.includes('/') ? { server: k.split('/')[0], nama: k.split('/')[1] } : { server: UTAMA, nama: k });
const namaDB = (x) => (x.server === UTAMA ? x.nama : `${x.nama} di server ${x.server}`);
const pilihanDB = (db) => db.map((x) => [kunciDB(x), namaDB(x)]);
export function cadanganTerakhir(l) {
  const out = {};
  for (const c of l || []) if (c.jenis !== 'unggahan') out[kunciDB({ server: c.server, nama: c.db })] ??= c.waktu;
  return (x) => out[kunciDB(x)];
}

// Tab Isi data hanya ada selama plugin AzzrDbManager aktif.
export const pilahDB = (di) => pilahan('Bagian database', [['database', 'Database'], terpasang('dbm') && ['dbm', 'Isi data'], ['cadangan', 'Cadangan'], ['mariadb', 'Server']].filter(Boolean), di);
const cadangkan = (e, x) => kerjakan(e.currentTarget, async () => pantau(await minta('POST', 'cadangan', { nama: x.nama, server: x.server })));

const database = {
  judul: 'Database', ikon: 'database', jeda: 30000,
  muat: async () => { const [d, b] = await Promise.all([ambil('database', 2000), coba(ambil('cadangan', 2000))]); return { d: d.database, mati: d.server_mati || [], b: b.cadangan }; },
  tampil: ({ d, mati, b }) => {
    const akhir = cadanganTerakhir(b), banyak = mati.length > 0 || d.some((x) => x.server !== UTAMA);
    return [
      kepala('Database', [d.length > 0 && tombol('Impor SQL', () => impor(d), { ikon: 'unggah' }), h('a.tombol.utama', { href: '#/database/baru' }, ikon('tambah'), 'Buat database')]),
      pilahDB('database'),
      mati.length > 0 && h('p.antara', { kunci: 'mati' }, `Server ${mati.join(', ')} sedang mati, jadi databasenya tidak tampil. `, h('a', { href: '#/mariadb' }, 'Buka daftar server')),
      d.length ? h('ul.daftar.kotak', null, d.map((x) => h('li', { kunci: kunciDB(x) }, h('div.utama-baris', null, h('a.nama', { href: tautanDB(x) }, x.nama),
        h('div.ket', null, banyak && h('span', null, 'server ' + x.server), h('span', null, `${ukuran(x.ukuran)}, ${angka(x.tabel)} tabel`), h('span', null, akhir(x) ? 'dicadangkan ' + lalu(akhir(x)) : 'belum pernah dicadangkan'))),
        h('div.kanan', null, tombol('Cadangkan', (e) => cadangkan(e, x), { jenis: 'ringkas', 'aria-label': 'Cadangkan ' + namaDB(x) })))))
        : kosong('Belum ada database', 'Database MariaDB cocok dengan aplikasi PHP, WordPress, dan proyek di Laragon.', h('a.tombol.utama', { href: '#/database/baru' }, 'Buat database pertama')),
    ];
  },
  lembar: (kunci, tutup) => (kunci === 'baru' ? lembarDBBaru(tutup) : lembarDB(uraiDB(kunci), tutup)),
};

export function caraSambung({ nama, pengguna, sandi, jaringan, port }) {
  const satu = (label, v) => h('div', null, h('span.label', null, label), salin(v, `Salin ${label.toLowerCase()}`));
  return h('div.kunci-nilai', null, satu('Database', nama), satu('Pengguna', pengguna), sandi && satu('Sandi', sandi),
    jaringan ? [satu('Alamat dari PC atau HP', `${alamatDB()}:${port}`), satu('Alamat dari dalam container', `host.containers.internal:${port}`)] : satu('Alamat, hanya dari STB ini', `127.0.0.1:${port}`),
    sandi && satu('DATABASE_URL untuk aplikasi di STB', `mysql://${en(pengguna)}:${en(sandi)}@127.0.0.1:${port}/${nama}`));
}

function lembarDBBaru(tutup) {
  const L = lembar('Database baru', { tutup, keras: true });
  const nama = kolom({ name: 'nama', placeholder: 'toko', maxlength: 48 }), orang = kolom({ name: 'pengguna', placeholder: 'sama dengan nama database', maxlength: 32 }), sandi = kolomSandi({ name: 'sandi', autocomplete: 'new-password', placeholder: 'dibuatkan otomatis' }), letak = h('div', { hidden: true });
  const server = pilih({ name: 'server' }, [[UTAMA, 'utama']], UTAMA);
  L.isi(formulir([
    ruang('Nama database', nama, 'Huruf kecil, angka, dan garis bawah.'), letak,
    radio('jaringan', 'Dipakai dari mana?', [['ya', 'Container dan perangkat lain di rumah', 'Bisa dihubungi dari PC, HP, dan container. Tetap butuh sandi.'], ['tidak', 'Hanya program di STB ini', 'Tidak bisa dihubungi dari container atau perangkat lain.']], 'ya'),
    h('details.lanjut', null, h('summary', null, 'Atur pengguna dan sandi sendiri'), h('div.isian', null, ruang('Pengguna', orang), ruang('Sandi', sandi, 'Kosongkan supaya dibuatkan sandi yang kuat.'))),
  ], async (f) => {
    const r = await minta('POST', 'database', { nama: nama.value.trim(), pengguna: orang.value.trim() || undefined, sandi: sandi.value || undefined, jaringan: f.get('jaringan') === 'ya', server: server.value });
    segarkan();
    L.kaki(tombol('Sudah saya simpan', L.tutup, { jenis: 'utama' }));
    L.isi(h('h3', null, `Database ${r.nama} sudah jadi`), h('p.redup', { gaya: { margin: '.25rem 0 1rem' } }, 'Simpan sandinya sekarang. Setelah lembar ini ditutup, sandi tidak bisa dilihat lagi, hanya bisa diganti.'), caraSambung(r));
  }, 'Buat database', { kaki: L.kaki }));
  nama.focus();
  // Pilihan server hanya muncul kalau memang ada lebih dari satu.
  coba(ambil('mariadb', 10000)).then(({ server: l = [] }) => {
    const hidup = l.filter((s) => s.keadaan === 'jalan');
    if (hidup.length < 2) return;
    server.replaceChildren(...hidup.map((s) => h('option', { value: s.nama }, `${judulServer(s)}, server ${s.nama}`)));
    letak.replaceChildren(ruang('Server', server, 'Pilih versi MariaDB yang dibutuhkan aplikasinya.'));
    letak.hidden = false;
  }, () => {});
  return L;
}

function lembarDB({ server, nama }, tutup) {
  const L = lembar(nama, { tutup });
  L.hidupkan(async () => {
    const [{ database: l }, { cadangan: b }] = await Promise.all([ambil('database', 2000), ambil('cadangan', 2000)]), d = l.find((x) => x.nama === nama && x.server === server);
    if (!d) throw Object.assign(new Error('Database ini sudah tidak ada.'), { status: 404 });
    const punya = b.filter((x) => x.db === nama && x.server === server), port = d.port;
    return [
      h('div.deret', null, tombol('Cadangkan', (e) => cadangkan(e, d), { ikon: 'unduh', jenis: 'utama' }), terpasang('dbm') && h('a.tombol', { href: `#/dbm/${en(d.server)}/${en(d.nama)}` }, 'Lihat isi'), tombol('Impor SQL', () => impor(l, kunciDB(d)), { ikon: 'unggah' }), tombol('Salin ke versi lain', () => salinDB(d), { ikon: 'salin' }),
        tombol('Hapus', (e) => hapusDB(e, d, L), { ikon: 'hapus', jenis: 'hapus' })),
      h('dl.rinci', null, h('dt', null, 'Ukuran'), h('dd', null, ukuran(d.ukuran)), h('dt', null, 'Tabel'), h('dd', null, angka(d.tabel)), h('dt', null, 'Server'), h('dd', null, h('a', { href: '#/mariadb/' + en(server) }, server)),
        h('dt', null, 'Alamat'), h('dd', null, d.pengguna.some((p) => p.jaringan) ? h('ul', null, h('li', null, 'PC atau HP: ', h('code', null, `${alamatDB()}:${port}`)), h('li', null, 'Container: ', h('code', null, `host.containers.internal:${port}`)), h('li', null, 'Aplikasi di STB: ', h('code', null, `127.0.0.1:${port}`))) : h('code', null, `127.0.0.1:${port}`))),
      h('section.bagian', null, h('div.judul', null, h('h3', null, 'Pengguna')), d.pengguna.length ? h('ul.daftar.kotak', null, d.pengguna.map((p) => h('li', { kunci: p.nama + p.jaringan }, h('div.utama-baris', null, h('span.nama', null, p.nama), h('div.ket', null, p.jaringan ? 'dari container dan jaringan rumah' : 'hanya dari STB ini')),
        h('div.kanan', null, tombol('Ganti sandi', () => gantiSandiDB(d, p), { jenis: 'ringkas' }))))) : h('p.redup', null, 'Tidak ada pengguna khusus untuk database ini.')),
      h('section.bagian', null, h('div.judul', null, h('h3', null, 'Cadangan')), punya.length ? daftarCadangan(punya.slice(0, 8), l) : h('p.redup', null, 'Belum ada cadangan.')),
    ];
  }, 8000);
  return L;
}

async function gantiSandiDB(d, p) {
  if (!(await tanya({ judul: `Ganti sandi ${p.nama}?`, isi: 'Panel membuatkan sandi baru yang kuat. Aplikasi yang memakai sandi lama akan terputus sampai sandinya diperbarui.', ya: 'Ganti sandi' }))) return;
  await kerjakan(null, async () => {
    const r = await minta('POST', 'database/sandi', { pengguna: p.nama, server: d.server }), L = lembar('Sandi baru', { keras: true });
    L.kaki(tombol('Sudah saya simpan', L.tutup, { jenis: 'utama' }));
    L.isi(h('p.redup', { gaya: { 'margin-bottom': '1rem' } }, 'Simpan sekarang. Setelah lembar ini ditutup, sandi tidak bisa dilihat lagi.'), caraSambung({ nama: d.nama, pengguna: p.nama, sandi: r.sandi, jaringan: p.jaringan, port: d.port }));
  });
}

async function hapusDB(e, d, L) {
  const t = e.currentTarget;
  if (await tanya({ judul: `Hapus database ${d.nama}?`, isi: 'Isinya dicadangkan dulu, lalu database dan penggunanya dihapus. Aplikasi yang memakainya akan berhenti bekerja.', ya: 'Hapus database', jenis: 'bahaya', ketik: d.nama })) {
    await kerjakan(t, async () => { pantau(await minta('DELETE', 'database/' + en(d.nama), { server: d.server })); L.tutup(); });
  }
}

async function salinDB(d) {
  const L = lembar('Salin ' + d.nama, { keras: true });
  L.isi(memuat());
  try {
    const lain = (await ambil('mariadb', 5000)).server.filter((s) => s.keadaan === 'jalan' && s.nama !== d.server);
    if (!lain.length) return void L.isi(h('p', null, 'Belum ada server MariaDB lain yang menyala. Tambah versi yang mau dicoba dulu, lalu salin database ini ke sana. Yang asli tidak berubah.'), h('p', { gaya: { 'margin-top': '1rem' } }, h('a.tombol.utama', { href: '#/mariadb/baru', onclick: L.tutup }, 'Tambah versi')));
    const ke = pilih({ name: 'ke' }, lain.map((s) => [s.nama, `${judulServer(s)}, server ${s.nama}`]), lain[0].nama), nama = kolom({ name: 'nama', nilai: d.nama, maxlength: 48 });
    L.isi(formulir([h('p.redup', null, 'Isi database disalin beserta pengguna dan sandinya. Yang asli tidak berubah, jadi cocok untuk mencoba versi MariaDB lain.'), ruang('Ke server', ke), ruang('Nama di sana', nama)], async () => {
      const n = nama.value.trim();
      pantau(await minta('POST', `database/${en(d.nama)}/salin`, { server: d.server, ke: ke.value, nama_baru: n && n !== d.nama ? n : undefined }));
      L.tutup();
    }, 'Salin', { kaki: L.kaki }));
  } catch (e) { L.isi(kotakGalat(e.message)); }
}

// ---- cadangan ----

const namaJenis = { otomatis: 'harian', manual: 'manual', 'sebelum-hapus': 'sebelum dihapus', 'sebelum-pulih': 'sebelum dipulihkan', 'sebelum-perbarui': 'sebelum server diperbarui', unggahan: 'unggahan' };
function daftarCadangan(l, db, denganNama) {
  return h('ul.daftar.kotak', null, l.map((c) => h('li', { kunci: c.berkas }, h('div.utama-baris', null, h('span.nama', null, denganNama ? c.db : lalu(c.waktu)),
    h('div.ket', null, denganNama && h('span', null, lalu(c.waktu)), denganNama && c.server !== UTAMA && h('span', null, 'server ' + c.server), h('span', null, namaJenis[c.jenis]), h('span', null, ukuran(c.ukuran)))),
    h('div.kanan', { gaya: { gap: '0' } }, h('a.bulat', { href: `/api/v1/cadangan/${en(c.berkas)}/unduh`, download: c.berkas, 'aria-label': `Unduh cadangan ${c.db}`, title: 'Unduh' }, ikon('unduh')),
      h('button.bulat', { type: 'button', 'aria-label': `Hapus cadangan ${c.db}`, title: 'Hapus', onclick: (e) => hapusCadangan(e, c) }, ikon('hapus')),
      tombol('Pulihkan', () => pulihkan(c, db), { jenis: 'ringkas', 'aria-label': `Pulihkan cadangan ${c.db}`, gaya: { 'margin-left': '.375rem' } })))));
}

function pulihkan(c, db) {
  const L = lembar('Pulihkan cadangan', { keras: true }), tujuan = pilih({ name: 'nama' }, pilihanDB(db), kunciDB({ server: c.server, nama: c.db }));
  if (!db.length) return void L.isi(h('p', null, `Buat dulu database bernama ${c.db}, lalu pulihkan cadangan ini ke sana.`), h('p', { gaya: { 'margin-top': '1rem' } }, h('a.tombol.utama', { href: '#/database/baru', onclick: L.tutup }, 'Buat database')));
  L.isi(formulir([h('p.redup', null, `Cadangan ${c.db}, ${lalu(c.waktu)}, ${ukuran(c.ukuran)}.`), ruang('Pulihkan ke database', tujuan, 'Tabel yang bernama sama akan ditimpa. Isi yang sekarang dicadangkan dulu, jadi masih bisa dikembalikan.')], async () => {
    pantau(await minta('POST', `cadangan/${en(c.berkas)}/pulihkan`, uraiDB(tujuan.value)));
    L.tutup();
  }, 'Pulihkan', { kaki: L.kaki }));
}
async function hapusCadangan(e, c) {
  const t = e.currentTarget;
  if (await tanya({ judul: 'Hapus cadangan ini?', isi: `Cadangan ${c.db} dari ${lalu(c.waktu)} dihapus untuk selamanya.`, ya: 'Hapus cadangan', jenis: 'bahaya' })) await kerjakan(t, async () => { await minta('DELETE', 'cadangan/' + en(c.berkas)); segarkan(); });
}

function impor(db, terpilih) {
  const L = lembar('Impor SQL', { keras: true }), berkas = h('input', { type: 'file', accept: '.sql,.gz', name: 'berkas' }), tujuan = pilih({ name: 'nama' }, pilihanDB(db), terpilih || kunciDB(db[0]));
  L.isi(formulir([ruang('Berkas', berkas, 'Hasil ekspor .sql atau .sql.gz dari HeidiSQL, phpMyAdmin, atau mysqldump.'), ruang('Masukkan ke database', tujuan, 'Tabel yang bernama sama akan ditimpa. Isi yang sekarang dicadangkan dulu.')], async (f, t) => {
    const b = berkas.files[0], ke = uraiDB(tujuan.value);
    if (!b) throw new Error('Pilih berkasnya dulu.');
    const semula = t.textContent;
    try {
      const c = await kirimBerkas(b, `cadangan/unggah?nama=${en(ke.nama)}&server=${en(ke.server)}`, (p) => { t.textContent = p < 100 ? `Mengunggah ${persen(Math.floor(p))}` : 'Memeriksa berkas'; });
      pantau(await minta('POST', `cadangan/${en(c.berkas)}/pulihkan`, ke));
      L.tutup();
    } finally { t.textContent = semula; }
  }, 'Impor', { kaki: L.kaki }));
}

const cadangan = {
  judul: 'Cadangan', induk: 'database', jeda: 30000,
  muat: async () => { const [b, d, s] = await Promise.all([ambil('cadangan', 2000), coba(ambil('database', 10000)), ambil('setelan', 10000)]); return { b: b.cadangan, d: d.database || [], s }; },
  tampil: ({ b, d, s }) => [
    kepala('Database', d.length > 0 && tombol('Impor SQL', () => impor(d), { ikon: 'unggah' })),
    pilahDB('cadangan'),
    h('p.antara', null, s.cadangan_aktif ? `Semua database dicadangkan tiap hari pukul ${String(s.cadangan_jam).padStart(2, '0')}.00, dan ${s.cadangan_simpan} cadangan terakhir disimpan. ` : 'Cadangan harian sedang dimatikan. ',
      h('a', { href: '#/pengaturan' }, 'Ubah jadwal'), '. Berkasnya ada di penyimpanan STB yang sama, jadi sesekali unduh ke PC.'),
    b.length ? daftarCadangan(b, d, true) : kosong('Belum ada cadangan', 'Cadangan harian akan muncul di sini. Bisa juga dibuat sekarang dari daftar database.'),
  ],
};

// ---- server MariaDB ----

const judulServer = (s) => ('MariaDB ' + (s.versi || s.seri || '')).trim();
const statusServer = (s) => status(s.keadaan, { jalan: 'Jalan', berhenti: 'Mati', gagal: 'Gagal' }[s.keadaan] || s.keadaan);
const sampai = (t) => (t ? 'diperbarui sampai ' + new Date(t).toLocaleDateString('id-ID', { month: 'long', year: 'numeric' }) : 'rilis singkat');
const pilihanSeri = (l) => l.map((x) => [x.seri, `${x.seri}${x.lts ? ' LTS' : ''}, ${sampai(x.habis)}`]);
const pilihanCache = (kini) => [...new Set([16, 32, 64, 128, 256, 512, kini])].filter(Boolean).sort((a, b) => a - b).map((n) => [n, n + ' MB']);
const banding = (a, b) => a.localeCompare(b, undefined, { numeric: true });

async function aksiServer(e, s, aksi) {
  const t = e.currentTarget;
  if (aksi === 'henti' && !(await tanya({ judul: `Hentikan server ${s.nama}?`, isi: 'Semua aplikasi yang memakai database di server ini berhenti bekerja sampai dinyalakan lagi.', ya: 'Hentikan', jenis: 'bahaya' }))) return;
  await kerjakan(t, async () => { try { await minta('POST', `mariadb/${en(s.nama)}/aksi`, { aksi }); } finally { segarkan(); } });
}

const mariadb = {
  judul: 'Server MariaDB', induk: 'database', jeda: 15000,
  muat: async () => { const [m, d] = await Promise.all([ambil('mariadb', 2000), coba(ambil('database', 10000))]); return { l: m.server, d: d.database || [] }; },
  tampil: ({ l, d }) => [
    kepala('Database', h('a.tombol.utama', { href: '#/mariadb/baru' }, ikon('tambah'), 'Tambah versi')),
    pilahDB('mariadb'),
    h('p.antara', null, 'Beberapa versi MariaDB bisa berjalan berdampingan, masing-masing dengan port dan data sendiri. Satu server sudah cukup kalau aplikasinya tidak meminta versi tertentu.'),
    h('ul.daftar.kotak', null, l.map((s) => h('li', { kunci: s.nama }, h('div.utama-baris', null, h('a.nama', { href: '#/mariadb/' + en(s.nama) }, judulServer(s)),
      h('div.ket', null, statusServer(s), h('span', null, 'server ' + s.nama), h('span', null, 'port ' + s.port), h('span', null, `${angka(d.filter((x) => x.server === s.nama).length)} database`))),
      h('div.kanan', null, s.keadaan === 'jalan' ? h('div.ukur', null, h('div', null, ukuran(s.memori)), h('div', null, `CPU ${persen(s.cpu_persen)}`)) : tombol('Nyalakan', (e) => aksiServer(e, s, 'mulai'), { ikon: 'mulai', jenis: 'ringkas', 'aria-label': 'Nyalakan server ' + s.nama }))))),
  ],
  lembar: (kunci, tutup) => (kunci === 'baru' ? lembarServerBaru(tutup) : lembarServer(kunci, tutup)),
};

function lembarServer(nama, tutup) {
  const L = lembar('Server ' + nama, { tutup });
  L.hidupkan(async () => {
    const [{ server: l, tersedia }, { database: d = [] }, log] = await Promise.all([ambil('mariadb', 2000), coba(ambil('database', 10000)), coba(minta('GET', `mariadb/${en(nama)}/log?baris=200`))]), s = l.find((x) => x.nama === nama);
    if (!s) throw Object.assign(new Error('Server ini sudah tidak ada.'), { status: 404 });
    const punya = d.filter((x) => x.server === nama), dukung = tersedia.find((x) => x.seri === s.seri), aksi = async (e, a) => { await aksiServer(e, s, a); L.segarkan(); };
    return [
      h('div.deret', null, s.keadaan === 'jalan' ? [tombol('Mulai ulang', (e) => aksi(e, 'ulang'), { ikon: 'ulang' }), tombol('Hentikan', (e) => aksi(e, 'henti'), { ikon: 'henti' })] : tombol('Nyalakan', (e) => aksi(e, 'mulai'), { ikon: 'mulai', jenis: 'utama' }),
        !s.utama && [tombol('Perbarui', () => perbaruiServer(s, tersedia), { ikon: 'unduh' }), tombol('Hapus', (e) => hapusServer(e, s, punya, L), { ikon: 'hapus', jenis: 'hapus' })]),
      h('dl.rinci', null, h('dt', null, 'Keadaan'), h('dd', null, statusServer(s)), h('dt', null, 'Versi'), h('dd', null, judulServer(s), dukung && h('div.kecil.redup', null, `${dukung.lts ? 'LTS, ' : ''}${sampai(dukung.habis)}`)),
        h('dt', null, 'Port'), h('dd', null, s.port), s.keadaan === 'jalan' && [h('dt', null, 'Pemakaian'), h('dd', null, `${ukuran(s.memori)}, CPU ${persen(s.cpu_persen)}`)], s.memori_mb > 0 && [h('dt', null, 'Cache data'), h('dd', null, s.memori_mb + ' MB')],
        h('dt', null, 'Database'), h('dd', null, punya.length ? h('ul', null, punya.map((x) => h('li', null, h('a', { href: tautanDB(x) }, x.nama)))) : s.keadaan === 'jalan' ? 'belum ada' : 'tidak terbaca karena server mati'),
        s.utama && [h('dt', null, 'Pembaruan'), h('dd', null, 'ikut pembaruan Debian di STB')]),
      h('section.bagian', null, h('div.judul', null, h('h3', null, 'Log')), log.gagal ? kotakGalat(log.gagal) : kotakLog(log.log, 'Log server')),
    ];
  }, 6000);
  return L;
}

function lembarServerBaru(tutup) {
  const L = lembar('Tambah versi MariaDB', { tutup, keras: true });
  L.isi(memuat());
  (async () => {
    const [{ server: l, tersedia }, s] = await Promise.all([ambil('mariadb', 2000), coba(ambil('sistem', 10000))]);
    if (!L.hidup) return;
    const utama = l.find((x) => x.utama), usul = tersedia.find((x) => x.lts && x.seri !== utama?.seri) || tersedia[0], namaSeri = (v) => { let n = 'v' + v.replace('.', '-'); while (l.some((x) => x.nama === n)) n += 'b'; return n; };
    const seri = pilih({ name: 'seri' }, pilihanSeri(tersedia), usul?.seri), nama = kolom({ name: 'nama', nilai: namaSeri(seri.value), maxlength: 20 }), cache = pilih({ name: 'memori' }, pilihanCache(), 64), port = kolom({ name: 'port', inputmode: 'numeric', maxlength: 5, placeholder: 'dipilihkan mulai dari 3307' });
    let terisi = nama.value;
    seri.addEventListener('change', () => { if (nama.value === terisi) nama.value = terisi = namaSeri(seri.value); });
    L.isi(formulir([
      h('p.redup', null, 'Tiap server memakai sekitar 100 MB RAM walau sedang tidak dipakai.' + (s.ram ? ` RAM yang masih lega sekarang ${ukuran(s.ram.total - s.ram.terpakai)}.` : '')),
      ruang('Versi', seri, 'Pilih yang diminta aplikasinya. LTS adalah versi yang diperbarui bertahun-tahun.'), ruang('Nama server', nama, 'Huruf kecil, angka, dan tanda hubung.'), ruang('Cache data', cache, 'RAM untuk data yang sering dibaca. Bisa diubah nanti.'),
      h('details.lanjut', null, h('summary', null, 'Pengaturan lanjutan'), h('div.isian', null, ruang('Port', port))),
    ], async () => {
      if (port.value.trim() && !/^\d+$/.test(port.value.trim())) throw new Error('Port harus berupa angka.');
      pantau(await minta('POST', 'mariadb', { nama: nama.value.trim(), seri: seri.value, memori_mb: Number(cache.value), port: Number(port.value) || undefined }));
      L.tutup();
    }, 'Tambah server', { kaki: L.kaki }));
  })().catch((e) => L.isi(kotakGalat(e.message)));
  return L;
}

function perbaruiServer(s, tersedia) {
  const L = lembar('Perbarui server ' + s.nama, { keras: true }), l = tersedia.filter((x) => banding(x.seri, s.seri) >= 0);
  if (!l.some((x) => x.seri === s.seri)) l.push({ seri: s.seri });
  const seri = pilih({ name: 'seri' }, l.map((x) => [x.seri, x.seri === s.seri ? `${x.seri}, rilis terbaru` : pilihanSeri([x])[0][1]]), s.seri), cache = pilih({ name: 'memori' }, pilihanCache(s.memori_mb), s.memori_mb);
  L.isi(formulir([h('p.redup', null, 'Semua database di server ini dicadangkan dulu, lalu server berhenti sebentar selama diperbarui.'), ruang('Versi', seri, 'Setelah naik ke versi yang lebih baru, server tidak bisa kembali ke versi lama. Untuk mencoba dulu, tambah server baru lalu salin databasenya.'), ruang('Cache data', cache)], async () => {
    pantau(await minta('POST', `mariadb/${en(s.nama)}/perbarui`, { seri: seri.value, memori_mb: Number(cache.value) }));
    L.tutup();
  }, 'Perbarui', { kaki: L.kaki }));
}

async function hapusServer(e, s, punya, L) {
  const t = e.currentTarget, tanpa = h('input', { type: 'checkbox' }), hidup = s.keadaan === 'jalan';
  if (!(await tanya({ judul: `Hapus server ${s.nama}?`, isi: (punya.length ? `${punya.length} database di dalamnya dicadangkan dulu, lalu server` : 'Isinya dicadangkan dulu, lalu server') + ' beserta datanya dihapus. Aplikasi yang memakainya berhenti bekerja.',
    tambahan: !hidup && h('label.centang', null, tanpa, 'Hapus tanpa dicadangkan, karena server tidak bisa menyala'), ya: 'Hapus server', jenis: 'bahaya', ketik: s.nama }))) return;
  await kerjakan(t, async () => { pantau(await minta('DELETE', 'mariadb/' + en(s.nama), { tanpa_cadangan: tanpa.checked })); L.tutup(); });
}

export const halamanDatabase = { database, cadangan, mariadb };
