// Halaman Aplikasi (kode JavaScript dan TypeScript yang dijalankan Bun) dan versi Bun.
import { angka, h, ikon, lalu, persen, tombol, ukuran, waktu } from './dom.js';
import { alamatDB, barisGanda, bukaPort, coba, en, kepala, kirimBerkas, kosong, kotakLog, pilahan, status } from './bagian.js';
import { barisInternet } from './domain.js';
import { ambil, formulir, info, kabar, kerjakan, kolom, kotakGalat, lembar, memuat, minta, pantau, pilih, ruang, segarkan, tanya } from './inti.js';

const kataApp = { jalan: 'Jalan', berhenti: 'Berhenti', 'belum dipasang': 'Belum dipasang' };
export function statusApp(a) {
  if (a.sibuk) return status('sibuk', 'Sedang dikerjakan');
  if (a.keadaan !== 'gagal') return status(a.keadaan.replace(' ', '-'), kataApp[a.keadaan] || a.keadaan);
  return status('gagal', a.kehabisan_memori ? 'Kehabisan memori' : a.kode_keluar ? `Gagal, kode ${a.kode_keluar}` : 'Terus berhenti');
}
export const urutApp = (a) => ({ gagal: 0, jalan: 1, berhenti: 2 }[a.keadaan] ?? 3);
const pilahApp = (di) => pilahan('Bagian aplikasi', [['aplikasi', 'Aplikasi'], ['bun', 'Versi Bun']], di);

const aksiApp = (e, nama, aksi) => kerjakan(e.currentTarget, async () => {
  try { await minta('POST', `aplikasi/${en(nama)}/aksi`, { aksi }); } finally { segarkan(); }
});
const pasangApp = (e, nama, ambilKode = false) => kerjakan(e.currentTarget, async () => pantau(await minta('POST', `aplikasi/${en(nama)}/pasang`, { ambil: ambilKode })));
function tombolApp(a) {
  if (a.sibuk) return null;
  if (a.keadaan === 'belum dipasang') return tombol('Pasang', (e) => pasangApp(e, a.nama, true), { ikon: 'mulai', jenis: 'ringkas', 'aria-label': 'Pasang ' + a.nama });
  return a.keadaan === 'jalan'
    ? tombol('Hentikan', (e) => aksiApp(e, a.nama, 'henti'), { ikon: 'henti', jenis: 'ringkas', 'aria-label': 'Hentikan ' + a.nama })
    : tombol('Nyalakan', (e) => aksiApp(e, a.nama, 'mulai'), { ikon: 'mulai', jenis: 'ringkas', 'aria-label': 'Nyalakan ' + a.nama });
}

const aplikasi = {
  judul: 'Aplikasi', ikon: 'aplikasi', jeda: 8000,
  muat: () => ambil('aplikasi', 2000),
  tampil: ({ aplikasi: l }) => [
    kepala('Aplikasi', h('a.tombol.utama', { href: '#/aplikasi/baru' }, ikon('tambah'), 'Buat aplikasi')),
    pilahApp('aplikasi'),
    l.length ? h('ul.daftar.kotak', null, l.map((a) => h('li', { kunci: a.nama }, h('div.utama-baris', null, h('a.nama', { href: '#/aplikasi/' + en(a.nama) }, a.nama),
      h('div.ket', null, statusApp(a), h('span', null, 'Bun ' + a.bun), a.keadaan === 'jalan' && a.port > 0 && bukaPort(a.port))),
      h('div.kanan', null, a.keadaan === 'jalan' && h('div.ukur.boleh-hilang', null, h('div', null, ukuran(a.memori)), h('div', null, `CPU ${persen(a.cpu_persen)}`)), tombolApp(a)))))
      : kosong('Belum ada aplikasi', 'Jalankan situs, API, atau bot JavaScript dan TypeScript langsung di STB. Tanpa container, jadi paling hemat RAM.', h('a.tombol.utama', { href: '#/aplikasi/baru' }, 'Buat aplikasi pertama')),
  ],
  lembar: (kunci, tutup) => (kunci === 'baru' ? lembarAppBaru(tutup) : lembarApp(kunci, tutup)),
};

// ---- rincian ----

function lembarApp(nama, tutup) {
  const L = lembar(nama, { tutup });
  let bagian = '';
  L.hidupkan(async () => {
    const a = await minta('GET', 'aplikasi/' + en(nama));
    // Selama belum pernah jalan, yang berguna adalah catatan pemasangannya.
    const di = bagian || (a.keadaan === 'belum dipasang' || (a.sibuk && a.keadaan !== 'jalan') ? 'pasang' : 'jalan');
    const [log, d] = await Promise.all([coba(minta('GET', `aplikasi/${en(nama)}/log?bagian=${di}&baris=200`)), coba(ambil('alamat', 15000))]), luar = info.dari_internet && d.alamat?.find((x) => x.tujuan === 'aplikasi' && x.nama === nama), env = Object.keys(a.env || {}), siap = a.keadaan !== 'belum dipasang', r = a.hasil || {};
    const aksi = async (e, x) => { await aksiApp(e, nama, x); L.segarkan(); };
    return [
      a.sibuk ? memuat('Sedang dikerjakan') : h('div.deret', null,
        a.keadaan === 'jalan' && a.port > 0 && h('a.tombol.utama', { href: luar ? 'https://' + luar.host : `http://${alamatDB()}:${a.port}`, target: '_blank', rel: 'noopener' }, ikon('luar'), 'Buka'),
        a.keadaan === 'jalan' ? [tombol('Mulai ulang', (e) => aksi(e, 'ulang'), { ikon: 'ulang' }), tombol('Hentikan', (e) => aksi(e, 'henti'), { ikon: 'henti' })]
          : siap ? tombol('Nyalakan', (e) => aksi(e, 'mulai'), { ikon: 'mulai', jenis: 'utama' }) : tombol('Pasang dan nyalakan', (e) => pasangApp(e, nama, true), { ikon: 'mulai', jenis: 'utama' }),
        tombol('Setelan', () => ubahApp(nama, L), { ikon: 'pengaturan' }), tombol('Hapus', (e) => hapusApp(e, nama, L), { ikon: 'hapus', jenis: 'hapus' })),
      a.keadaan === 'gagal' && h('div.galat', { gaya: { 'margin-top': '1rem' } }, ikon('awas'), h('span', null, a.kehabisan_memori
        ? `Dihentikan karena melewati batas memori ${angka(a.memori_mb)} MB. Naikkan batasnya di Setelan, atau cari bagian kode yang terus menumpuk data.`
        : (a.dicoba_lagi > 0 ? `Aplikasi berhenti sendiri dan sudah dicoba lagi ${angka(a.dicoba_lagi)} kali. ` : 'Aplikasi berhenti sendiri. ') + 'Penyebabnya biasanya ada di baris terakhir log.')),
      h('dl.rinci', null,
        h('dt', null, 'Keadaan'), h('dd', null, statusApp(a)),
        a.keadaan === 'jalan' && [h('dt', null, 'Menyala'), h('dd', null, waktu(a.mulai)), h('dt', null, 'Pemakaian'), h('dd', null, ukuran(a.memori) + (a.memori_mb ? ` dari batas ${angka(a.memori_mb)} MB` : ', tanpa batas') + `, CPU ${persen(a.cpu_persen)}`)],
        h('dt', null, 'Versi Bun'), h('dd', null, a.bun, r.kompilasi && ', dikompilasi'),
        a.port > 0 && [h('dt', null, 'Port'), h('dd', null, a.keadaan === 'jalan' ? bukaPort(a.port) : a.port), siap && barisInternet(d, 'aplikasi', nama)],
        r.berkas && [h('dt', null, 'Berkas utama'), h('dd', null, h('code', null, r.berkas))],
        env.length > 0 && [h('dt', null, 'Variabel'), h('dd', null, h('ul', null, env.map((k) => h('li', null, h('code', null, `${k}=${a.env[k]}`)))))],
        h('dt', null, 'Saat STB menyala'), h('dd', null, a.otomatis ? 'ikut menyala sendiri' : 'tidak ikut menyala'),
        r.catatan && [h('dt', null, 'Catatan'), h('dd', null, r.catatan)]),
      h('section.bagian', null, h('div.judul', null, h('h3', null, 'Kode')),
        h('p.antara', null, a.github ? ['Diambil dari ', h('a', { href: a.github, target: '_blank', rel: 'noopener' }, a.github.replace(/^https:\/\/github\.com\//, '')), '. '] : null, 'Foldernya ', h('code', null, '/srv/aplikasi/' + nama), '.'),
        h('div.deret', null, tombol('Lihat berkas', () => berkasApp(nama, L), { ikon: 'log' }), tombol('Unggah', () => unggahApp(nama), { ikon: 'unggah' }),
          a.github ? tombol('Ambil yang terbaru', (e) => pasangApp(e, nama, true), { ikon: 'unduh' }) : siap && tombol('Pasang ulang', (e) => pasangApp(e, nama), { ikon: 'ulang' }))),
      h('section.bagian', null, h('div.judul', null, h('h3', null, 'Log'), h('div.pilah', { role: 'group', 'aria-label': 'Isi log' }, [['jalan', 'Aplikasi'], ['pasang', 'Pemasangan']].map(([k, t]) => h('button', { type: 'button', 'aria-pressed': String(k === di), onclick: () => { bagian = k; L.segarkan(); } }, t)))),
        log.gagal ? kotakGalat(log.gagal) : kotakLog(log.log, 'Log aplikasi')),
    ];
  }, 4000);
  return L;
}

async function hapusApp(e, nama, L) {
  const t = e.currentTarget, ikut = h('input', { type: 'checkbox' });
  if (!(await tanya({ judul: `Hapus aplikasi ${nama}?`, isi: 'Aplikasi dihentikan dan dihapus dari daftar. Foldernya dibiarkan, jadi aplikasi bisa dibuat lagi dengan kode yang sama. Database tidak ikut dihapus.',
    tambahan: h('label.centang', null, ikut, 'Hapus juga folder kode dan datanya untuk selamanya'), ya: 'Hapus aplikasi', jenis: 'bahaya' }))) return;
  await kerjakan(t, async () => {
    const r = await minta('DELETE', 'aplikasi/' + en(nama), { hapus_berkas: ikut.checked });
    L.tutup();
    segarkan();
    kabar('selesai', r.pesan);
  });
}

function unggahApp(nama) {
  const L = lembar('Unggah kode ' + nama, { keras: true }), berkas = h('input', { type: 'file', accept: '.zip,.tar.gz,.tgz', name: 'berkas' });
  L.isi(formulir(ruang('Berkas', berkas, 'Arsip .zip atau .tar.gz berisi proyeknya, tanpa node_modules. Berkas yang bernama sama akan ditimpa, lalu aplikasi dipasang ulang.'), async (f, t) => {
    if (!berkas.files[0]) throw new Error('Pilih berkasnya dulu.');
    pantau(await kirimKode(nama, berkas.files[0], t));
    L.tutup();
  }, 'Unggah dan pasang', { kaki: L.kaki }));
}
async function kirimKode(nama, berkas, t) {
  const semula = t.textContent;
  try {
    return await kirimBerkas(berkas, `aplikasi/${en(nama)}/unggah`, (p) => { t.textContent = p < 100 ? `Mengunggah ${persen(Math.floor(p))}` : 'Membuka arsip'; });
  } finally { t.textContent = semula; }
}

// ---- setelan yang dipakai saat membuat dan mengubah ----

const batasMemori = [[64, '64 MB'], [128, '128 MB'], [256, '256 MB'], [512, '512 MB'], [1024, '1 GB'], [0, 'Tanpa batas']];
export function pilihanBun({ terpasang, tersedia }, kini) {
  const ada = terpasang.map((b) => b.versi), l = [...ada, ...tersedia.filter((v) => !ada.includes(v))];
  if (kini && !l.includes(kini)) l.unshift(kini);
  l.sort((a, b) => b.localeCompare(a, undefined, { numeric: true }));
  return l.map((v) => [v, ada.includes(v) ? v + ', sudah terpasang' : v]);
}
function isianApp(a, bun) {
  const memori = batasMemori.some(([v]) => v === a.memori_mb) ? batasMemori : [...batasMemori.slice(0, -1), [a.memori_mb, a.memori_mb + ' MB'], batasMemori.at(-1)].sort((x, y) => (x[0] || 1e9) - (y[0] || 1e9));
  const o = {
    bun: pilih({ name: 'bun' }, pilihanBun(bun, a.bun), a.bun), memori: pilih({ name: 'memori' }, memori, a.memori_mb),
    port: kolom({ name: 'port', inputmode: 'numeric', maxlength: 5, nilai: a.port ?? '', placeholder: 'dipilihkan otomatis' }), jalankan: kolom({ name: 'jalankan', nilai: a.jalankan || '', placeholder: 'dicari sendiri' }),
    env: barisGanda('Variabel', 'Dibaca kode lewat process.env. Sandi yang sudah tersimpan tampil sebagai (disembunyikan) dan tidak berubah kalau dibiarkan.', ['Nama variabel', 'KUNCI_API'], ['Nilai', ''], '='),
  };
  o.env.atur(Object.entries(a.env || {}));
  o.lanjut = [ruang('Port', o.port, 'Diberikan ke kode sebagai process.env.PORT. Isi 0 untuk aplikasi tanpa halaman, misalnya bot.'), ruang('Berkas atau skrip utama', o.jalankan, 'Misalnya src/index.ts, atau nama skrip di package.json.'), o.env.el,
    h('label.centang', null, h('input', { type: 'checkbox', name: 'kompilasi', checked: a.kompilasi }), h('span', null, 'Kompilasi supaya lebih cepat menyala', h('small', null, 'Fitur percobaan Bun 1.5. Kalau gagal, dijalankan dengan cara biasa.')))];
  o.otomatis = h('label.centang', null, h('input', { type: 'checkbox', name: 'otomatis', checked: a.otomatis }), 'Ikut menyala saat STB menyala');
  o.nilai = (f) => {
    const port = o.port.value.trim();
    if (port && !/^\d+$/.test(port)) throw new Error('Port harus berupa angka.');
    return { bun: o.bun.value || undefined, memori_mb: Number(o.memori.value), port: port === '' ? undefined : Number(port), jalankan: o.jalankan.value.trim(), env: Object.fromEntries(o.env.nilai()), otomatis: f.has('otomatis'), kompilasi: f.has('kompilasi') };
  };
  return o;
}

async function ubahApp(nama, induk) {
  const L = lembar('Setelan ' + nama, { keras: true });
  L.isi(memuat());
  try {
    const [a, bun] = await Promise.all([minta('GET', 'aplikasi/' + en(nama)), ambil('bun', 60000)]), o = isianApp(a, bun), github = a.github && kolom({ name: 'github', nilai: a.github });
    L.isi(formulir([ruang('Versi Bun', o.bun, 'Versi yang belum ada diunduh sendiri. Aplikasi dengan versi yang sama berbagi RAM.'), ruang('Batas memori', o.memori, 'Aplikasi dimulai ulang kalau melewati batas, supaya STB tidak ikut macet.'), github && ruang('Alamat GitHub', github), o.lanjut, o.otomatis], async (f) => {
      const isi = o.nilai(f);
      if (isi.port === undefined) delete isi.port;
      pantau(await minta('PUT', 'aplikasi/' + en(nama), github ? { ...isi, github: github.value.trim() } : isi), () => induk.hidup && induk.segarkan());
      L.tutup();
    }, 'Simpan', { kaki: L.kaki }));
  } catch (e) { L.isi(kotakGalat(e.message)); }
}

// ---- aplikasi baru ----

const sumberApp = [
  { id: 'web', nama: 'situs', label: 'Situs', ket: 'Halaman web dengan server kecil' },
  { id: 'api-sqlite', nama: 'catatan', label: 'API dan SQLite', ket: 'Paling hemat, datanya satu berkas' },
  { id: 'api-mariadb', nama: 'toko', label: 'API dan MariaDB', ket: 'Database dan sandinya dibuatkan' },
  { id: 'cbt-offline', nama: 'ujian', label: 'Ujian (CBT)', ket: 'Dikerjakan tanpa jaringan, unduh dan kirim lewat antrean' },
  { id: 'github', nama: '', label: 'Dari GitHub', ket: 'Repositori yang terbuka untuk umum' },
  { id: 'unggah', nama: '', label: 'Unggah kode', ket: 'Arsip .zip atau .tar.gz' },
  { id: 'kosong', nama: '', label: 'Kosong', ket: 'Kodenya ditulis di sini atau lewat API' },
];
const jadikanNama = (s) => s.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^[^a-z]+|-+$/g, '').slice(0, 32);

function lembarAppBaru(tutup) {
  const L = lembar('Aplikasi baru', { tutup, keras: true });
  L.isi(memuat());
  siapkanAppBaru(L).catch((e) => L.isi(kotakGalat(e.message)));
  return L;
}
async function siapkanAppBaru(L) {
  const [bun, maria] = await Promise.all([ambil('bun', 60000), coba(ambil('mariadb', 10000))]);
  if (!L.hidup) return;
  const server = (maria.server || []).filter((s) => s.keadaan === 'jalan'), o = isianApp({ memori_mb: 256, otomatis: true, bun: bun.terpasang[0]?.versi || bun.tersedia[0] || '' }, bun);
  let sumber = 'web', terisi = 'situs', sudah = '';
  const nama = kolom({ name: 'nama', nilai: terisi, maxlength: 32 }), github = kolom({ name: 'github', placeholder: 'https://github.com/nama/proyek', inputmode: 'url' }), berkas = h('input', { type: 'file', accept: '.zip,.tar.gz,.tgz', name: 'berkas' });
  const db = pilih({ name: 'database' }, [['', 'Tidak perlu'], ...server.map((s) => [s.nama, `MariaDB ${s.versi || s.seri}, server ${s.nama}`])], '');
  const isiNama = (v) => { if (nama.value === '' || nama.value === terisi) nama.value = terisi = v; }; // ketikan sendiri tidak ditimpa
  github.addEventListener('input', () => isiNama(jadikanNama(github.value.trim().replace(/^(https?:\/\/)?(www\.)?github\.com\//, '').split('/')[1]?.replace(/\.git$/, '') || '')));
  berkas.addEventListener('change', () => isiNama(jadikanNama((berkas.files[0]?.name || '').replace(/\.(zip|tgz|tar\.gz)$/i, ''))));
  const rGithub = ruang('Alamat GitHub', github, 'Untuk cabang tertentu, tempel alamat halamannya, misalnya .../tree/dev.'), rBerkas = ruang('Berkas', berkas, 'Isi proyeknya, tanpa node_modules. Paling besar 512 MB.'), rDB = ruang('Database MariaDB', db, 'Panel membuatkan database beserta sandinya, lalu mengisi DATABASE_URL.');
  const contoh = h('div.contoh', null, sumberApp.map((s) => h('button', { type: 'button', 'aria-pressed': String(s.id === sumber), onclick: () => {
    sumber = s.id;
    for (const b of contoh.children) b.setAttribute('aria-pressed', String(b.dataset.id === sumber));
    isiNama(s.nama);
    susun();
  }, 'data-id': s.id }, h('strong', null, s.label), h('small', null, s.ket))));
  const susun = () => {
    rGithub.hidden = sumber !== 'github';
    rBerkas.hidden = sumber !== 'unggah';
    rDB.hidden = sumber === 'web' || sumber === 'api-sqlite' || sumber === 'cbt-offline';
    db.options[0].hidden = db.options[0].disabled = sumber === 'api-mariadb';
    if (sumber === 'api-mariadb' && !db.value && server.length) db.value = server[0].nama;
  };
  susun();
  L.isi(formulir([
    h('div.ruang', null, h('span.label', null, 'Mulai dari'), contoh), rGithub, rBerkas,
    ruang('Nama', nama, 'Huruf kecil, angka, dan tanda hubung.'), rDB,
    h('div.dua.rapat', null, ruang('Versi Bun', o.bun), ruang('Batas memori', o.memori)), o.otomatis,
    h('details.lanjut', null, h('summary', null, 'Pengaturan lanjutan'), h('div.isian', null, o.lanjut)),
  ], async (f, t) => {
    const n = nama.value.trim();
    if (sumber === 'github' && !github.value.trim()) throw new Error('Isi alamat GitHub-nya dulu.');
    if (sumber === 'unggah' && !berkas.files[0]) throw new Error('Pilih berkasnya dulu.');
    if (sumber === 'api-mariadb' && !server.length) throw new Error('Tidak ada server MariaDB yang menyala. Nyalakan dulu di halaman Database, bagian Server.');
    // Kalau unggahannya terputus, aplikasinya sudah telanjur dibuat, jadi percobaan berikutnya cukup mengunggah.
    if (sudah !== n) {
      const r = await minta('POST', 'aplikasi', { ...o.nilai(f), nama: n, sumber: sumber === 'unggah' ? 'kosong' : sumber, github: sumber === 'github' ? github.value.trim() : undefined, database: rDB.hidden ? undefined : db.value || undefined });
      if (r.id) pantau(r); else if (sumber === 'kosong') kabar('selesai', r.pesan);
      sudah = n;
    }
    if (sumber === 'unggah') pantau(await kirimKode(n, berkas.files[0], t));
    segarkan();
    location.replace('#/aplikasi/' + en(n));
  }, 'Buat aplikasi', { kaki: L.kaki }));
  nama.focus();
}

// ---- berkas ----

const isiAwal = 'const port = Number(process.env.PORT);\n\nBun.serve({\n  port,\n  fetch: () => new Response("Halo dari STB"),\n});\n\nconsole.log(`Siap di port ${port}`);\n';

function berkasApp(nama, induk) {
  let kotor = false;
  const alamat = `aplikasi/${en(nama)}/berkas`;
  const L = lembar('Berkas ' + nama, { keras: true, jaga: () => kotor && 'Perubahan di berkas ini belum disimpan.' });
  const pasang = (e) => kerjakan(e.currentTarget, async () => {
    if (kotor) await L.simpan();
    pantau(await minta('POST', `aplikasi/${en(nama)}/pasang`, { ambil: false }), () => induk.hidup && induk.segarkan());
    L.tutup();
  });
  const daftar = async () => {
    if (kotor && !(await tanya({ judul: 'Buang perubahan?', isi: 'Perubahan di berkas ini belum disimpan.', ya: 'Buang', jenis: 'bahaya' }))) return;
    kotor = false;
    L.isi(memuat());
    try {
      const { folder, berkas, terpotong } = await minta('GET', alamat);
      L.kaki(tombol('Berkas baru', baru, { ikon: 'tambah' }), berkas.length > 0 && tombol('Pasang dan jalankan', pasang, { jenis: 'utama' }));
      L.isi(h('p.antara', { gaya: { 'margin-top': '0' } }, h('code', null, folder), terpotong && '. Hanya sebagian yang ditampilkan karena berkasnya sangat banyak.'),
        berkas.length ? h('ul.daftar.kotak', null, berkas.map((b) => h('li', { kunci: b.jalur }, h('button.nama.tekan', { type: 'button', onclick: () => buka(b.jalur) }, b.jalur), h('div.ukur', null, ukuran(b.ukuran) + ', ' + lalu(b.waktu)))))
          : kosong('Folder ini masih kosong', 'Tulis berkas pertama di sini, atau unggah arsip proyeknya.', tombol('Tulis index.ts', () => sunting('index.ts', isiAwal, true), { jenis: 'utama' })));
    } catch (e) { L.isi(kotakGalat(e.message, daftar)); }
  };
  const buka = async (jalur) => {
    L.isi(memuat());
    L.kaki(tombol('Kembali', daftar));
    try { sunting(jalur, (await minta('GET', `${alamat}/isi?jalur=${en(jalur)}`)).isi); } catch (e) { L.isi(kotakGalat(e.message)); }
  };
  const sunting = (jalur, isi, belumAda) => {
    const t = h('textarea.editor', { 'aria-label': 'Isi ' + jalur, spellcheck: 'false', autocapitalize: 'none', autocomplete: 'off', wrap: 'off' });
    t.value = isi;
    kotor = !!belumAda;
    L.simpan = async () => { await minta('PUT', `${alamat}/isi`, { jalur, isi: t.value }); kotor = false; };
    const simpan = (e) => kerjakan(e.currentTarget, async () => { await L.simpan(); kabar('selesai', `${jalur} disimpan`, 'Tekan Pasang dan jalankan supaya dipakai.'); });
    t.addEventListener('input', () => { kotor = true; });
    t.addEventListener('keydown', (e) => { if ((e.ctrlKey || e.metaKey) && e.key === 's') { e.preventDefault(); L.simpan().then(() => kabar('selesai', `${jalur} disimpan`), (g) => kabar('gagal', 'Tidak tersimpan', g.message, 12000)); } });
    L.kaki(tombol('Kembali', daftar), tombol('Simpan', simpan), tombol('Pasang dan jalankan', pasang, { jenis: 'utama' }));
    L.isi(h('div.penyunting', null, h('code', null, jalur), t));
    t.focus();
    t.setSelectionRange(0, 0);
  };
  const baru = () => {
    const k = kolom({ name: 'jalur', placeholder: 'src/index.ts' });
    L.kaki(tombol('Kembali', daftar));
    L.isi(formulir(ruang('Nama berkas', k, 'Boleh dengan folder di depannya.'), async () => {
      const j = k.value.trim();
      if (!j) throw new Error('Isi nama berkasnya dulu.');
      sunting(j, '', true);
    }, 'Lanjut'));
    k.focus();
  };
  daftar();
}

// ---- versi Bun ----

const pasangBun = (e, versi) => kerjakan(e?.currentTarget, async () => pantau(await minta('POST', 'bun', { versi })));
const bun = {
  judul: 'Versi Bun', induk: 'aplikasi', jeda: 20000,
  muat: () => ambil('bun', 2000),
  tampil: ({ terpasang: l, tersedia, catatan }) => {
    const ada = l.map((b) => b.versi), lain = tersedia.filter((v) => !ada.includes(v)).slice(0, 12);
    return [
      kepala('Aplikasi', tombol('Pasang versi lain', pasangLain, { ikon: 'unduh' })),
      pilahApp('bun'),
      h('p.antara', null, 'Tiap aplikasi boleh memakai versi yang berbeda. Versi yang dipilih aplikasi dipasang sendiri, jadi halaman ini hanya untuk mengatur ruang.'),
      l.length ? h('ul.daftar.kotak', null, l.map((b) => h('li', { kunci: b.versi }, h('div.utama-baris', null, h('span.nama', null, 'Bun ' + b.versi),
        h('div.ket', null, h('span', null, ukuran(b.ukuran)), h('span', null, b.dipakai.length ? 'dipakai ' + b.dipakai.join(', ') : 'tidak dipakai'))),
        !b.dipakai.length && h('button.bulat', { type: 'button', 'aria-label': `Hapus Bun ${b.versi}`, title: 'Hapus', onclick: (e) => hapusBun(e, b.versi) }, ikon('hapus')))))
        : kosong('Belum ada versi yang terpasang', 'Bun terpasang sendiri saat aplikasi pertama dibuat.', h('a.tombol.utama', { href: '#/aplikasi/baru' }, 'Buat aplikasi')),
      catatan ? h('div', { gaya: { 'margin-top': '1rem' } }, kotakGalat(catatan)) : lain.length > 0 && h('section.bagian', null, h('div.judul', null, h('h2', null, 'Bisa dipasang')),
        h('ul.daftar.kotak', null, lain.map((v) => h('li', { kunci: v }, h('span.nama', null, 'Bun ' + v), tombol('Pasang', (e) => pasangBun(e, v), { jenis: 'ringkas', 'aria-label': 'Pasang Bun ' + v }))))),
    ];
  },
};
function pasangLain() {
  const L = lembar('Pasang versi Bun', { keras: true }), k = kolom({ name: 'versi', placeholder: '1.5.0', inputmode: 'decimal' });
  L.isi(formulir(ruang('Nomor versi', k, 'Diunduh dari rilis resmi Bun, lalu diuji dulu di prosesor STB ini sebelum bisa dipakai.'), async () => {
    pantau(await minta('POST', 'bun', { versi: k.value.trim() }));
    L.tutup();
  }, 'Pasang', { kaki: L.kaki }));
  k.focus();
}
async function hapusBun(e, versi) {
  const t = e.currentTarget;
  if (await tanya({ judul: `Hapus Bun ${versi}?`, isi: 'Tidak ada aplikasi yang memakainya. Bisa dipasang lagi kapan saja.', ya: 'Hapus', jenis: 'bahaya' })) await kerjakan(t, async () => { const r = await minta('DELETE', 'bun/' + en(versi)); segarkan(); kabar('selesai', r.pesan); });
}

export const halamanAplikasi = { aplikasi, bun };
