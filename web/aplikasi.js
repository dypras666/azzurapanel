// Halaman Aplikasi (kode yang dijalankan Bun, aplikasi PHP dan Go, program jadi, dan situs Next.js), versi Bun dan PHP, mesin Next.js, dan alat bangun Go.
import { tj, tjs } from './bahasa.js';
import { angka, h, ikon, lalu, persen, tombol, ukuran, waktu } from './dom.js';
import { alamatDB, bagianPakai, barisGanda, bukaPort, coba, en, kepala, kirimBerkas, kosong, kotakLog, pakaiRAM, pilahan, status } from './bagian.js';
import { barisInternet } from './domain.js';
import { halamanLalin, tautanLalin } from './lalin.js';
import { ambil, formulir, info, kabar, kerjakan, kolom, kotakGalat, lembar, memuat, minta, pantau, pilih, ruang, salin, segarkan, tanya } from './inti.js';

const kataApp = { jalan: tj('Jalan'), berhenti: tj('Berhenti'), 'belum dipasang': tj('Belum dipasang') };
export function statusApp(a) {
  if (a.sibuk) return status('sibuk', tj('Sedang dikerjakan'));
  if (a.keadaan !== 'gagal') return status(a.keadaan.replace(' ', '-'), kataApp[a.keadaan] || a.keadaan);
  return status('gagal', a.kehabisan_memori ? tj('Kehabisan memori') : a.kode_keluar ? tj`Gagal, kode ${a.kode_keluar}` : tj('Terus berhenti'));
}
const jenisApp = (a) => (a.jenis === 'next' ? 'Next.js' : a.jenis === 'go' ? 'Go' : a.jenis === 'php' ? 'PHP ' + (a.mesin?.php || a.php) : a.jenis === 'biner' ? tj('Program jadi') : tj('Bun ') + a.bun);
const versiNext = (v) => `azzuranext ${v.azzuranext}, Node ${v.node}`;
export const urutApp = (a) => ({ gagal: 0, jalan: 1, berhenti: 2 }[a.keadaan] ?? 3);
const pilahApp = (di) => pilahan(tj('Bagian aplikasi'), [['aplikasi', tj('Aplikasi')], ['bun', tj('Bun dan PHP')]], di);

const aksiApp = (e, nama, aksi) => kerjakan(e.currentTarget, async () => {
  try { await minta('POST', `aplikasi/${en(nama)}/aksi`, { aksi }); } finally { segarkan(); }
});
const pasangApp = (e, nama, ambilKode = false) => kerjakan(e.currentTarget, async () => pantau(await minta('POST', `aplikasi/${en(nama)}/pasang`, { ambil: ambilKode })));
function tombolApp(a) {
  if (a.sibuk) return null;
  if (a.keadaan === 'belum dipasang') return tombol(tj('Pasang'), (e) => pasangApp(e, a.nama, true), { ikon: 'mulai', jenis: 'ringkas', 'aria-label': tj('Pasang ') + a.nama });
  return a.keadaan === 'jalan'
    ? tombol(tj('Hentikan'), (e) => aksiApp(e, a.nama, 'henti'), { ikon: 'henti', jenis: 'ringkas', 'aria-label': tj('Hentikan ') + a.nama })
    : tombol(tj('Nyalakan'), (e) => aksiApp(e, a.nama, 'mulai'), { ikon: 'mulai', jenis: 'ringkas', 'aria-label': tj('Nyalakan ') + a.nama });
}

const aplikasi = {
  judul: tj('Aplikasi'), ikon: 'aplikasi', jeda: 8000,
  muat: () => ambil('aplikasi', 2000),
  tampil: ({ aplikasi: l }) => [
    kepala(tj('Aplikasi'), h('a.tombol.utama', { href: '#/aplikasi/baru' }, ikon('tambah'), tj('Buat aplikasi'))),
    pilahApp('aplikasi'),
    l.length ? h('ul.daftar.kotak', null, l.map((a) => h('li', { kunci: a.nama }, h('div.utama-baris', null, h('a.nama', { href: '#/aplikasi/' + en(a.nama) }, a.nama),
      h('div.ket', null, statusApp(a), h('span', null, jenisApp(a)), a.keadaan === 'jalan' && h('span.ukur-hp', null, tj`RAM ${pakaiRAM(a)}, CPU ${persen(a.cpu_persen)}`), a.keadaan === 'jalan' && a.port > 0 && bukaPort(a.port))),
      h('div.kanan', null, a.keadaan === 'jalan' && h('div.ukur.boleh-hilang', null, h('div', null, pakaiRAM(a)), h('div', null, tj`CPU ${persen(a.cpu_persen)}`)), a.keadaan === 'jalan' && tautanLalin(a.nama, true), tombolApp(a)))))
      : kosong(tj('Belum ada aplikasi'), tj('Jalankan situs, API, atau bot JavaScript dan TypeScript langsung di STB. Tanpa container, jadi paling hemat RAM.'), h('a.tombol.utama', { href: '#/aplikasi/baru' }, tj('Buat aplikasi pertama'))),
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
    const [log, d] = await Promise.all([coba(minta('GET', `aplikasi/${en(nama)}/` + (di === 'perintah' ? 'perintah?baris=200' : `log?bagian=${di}&baris=200`))), coba(ambil('alamat', 15000))]), luar = info.dari_internet && d.alamat?.find((x) => x.tujuan === 'aplikasi' && x.nama === nama), env = Object.keys(a.env || {}), siap = a.keadaan !== 'belum dipasang', r = a.hasil || {};
    const aksi = async (e, x) => { await aksiApp(e, nama, x); L.segarkan(); };
    return [
      a.sibuk ? memuat(tj('Sedang dikerjakan')) : h('div.deret', null,
        a.keadaan === 'jalan' && a.port > 0 && h('a.tombol.utama', { href: luar ? 'https://' + luar.host : `http://${alamatDB()}:${a.port}`, target: '_blank', rel: 'noopener' }, ikon('luar'), tj('Buka')),
        a.keadaan === 'jalan' ? [tombol(tj('Mulai ulang'), (e) => aksi(e, 'ulang'), { ikon: 'ulang' }), tombol(tj('Hentikan'), (e) => aksi(e, 'henti'), { ikon: 'henti' })]
          : siap ? tombol(tj('Nyalakan'), (e) => aksi(e, 'mulai'), { ikon: 'mulai', jenis: 'utama' }) : tombol(tj('Pasang dan nyalakan'), (e) => pasangApp(e, nama, true), { ikon: 'mulai', jenis: 'utama' }),
        a.keadaan === 'jalan' && tautanLalin(nama),
        tombol(tj('Setelan'), () => ubahApp(nama, L), { ikon: 'pengaturan' }), tombol(tj('Hapus'), (e) => hapusApp(e, nama, L), { ikon: 'hapus', jenis: 'hapus' })),
      a.keadaan === 'gagal' && h('div.galat', { gaya: { 'margin-top': '1rem' } }, ikon('awas'), h('span', null, a.kehabisan_memori
        ? tj`Dihentikan karena melewati batas memori ${angka(a.memori_mb)} MB. Naikkan batasnya di Setelan, atau cari bagian kode yang terus menumpuk data.`
        : (a.dicoba_lagi > 0 ? tj`Aplikasi berhenti sendiri dan sudah dicoba lagi ${angka(a.dicoba_lagi)} kali. ` : tj('Aplikasi berhenti sendiri. ')) + tj('Penyebabnya biasanya ada di baris terakhir log.'))),
      a.keadaan === 'jalan' && bagianPakai(a, tj('terhitung setelah dimulai ulang')),
      h('dl.rinci', null,
        h('dt', null, tj('Keadaan')), h('dd', null, statusApp(a)),
        a.keadaan === 'jalan' && [h('dt', null, tj('Menyala', 'sejak')), h('dd', null, waktu(a.mulai))],
        a.jenis ? [h('dt', null, tj('Jenis')), h('dd', null, jenisApp(a))] : [h('dt', null, tj('Versi Bun')), h('dd', null, a.bun, r.kompilasi && tj(', dikompilasi'))],
        (a.mesin?.node || a.mesin?.azzuraphp) && [h('dt', null, tj('Dilayani')), h('dd', null, a.mesin.node ? versiNext(a.mesin) : 'azzuraphp ' + a.mesin.azzuraphp)],
        a.pekerja > 0 && [h('dt', null, tj('Pekerja')), h('dd', null, a.pekerja)],
        a.tanpa_ekstensi && [h('dt', null, tj('Tanpa ekstensi')), h('dd', null, a.tanpa_ekstensi.join(', '))],
        r.build && [h('dt', null, tj('Nomor build')), h('dd', null, h('code', null, r.build))],
        a.port > 0 && [h('dt', null, tj('Port')), h('dd', null, a.keadaan === 'jalan' ? bukaPort(a.port) : a.port), siap && barisInternet(d, 'aplikasi', nama)],
        r.berkas && r.berkas !== '.' && [h('dt', null, { next: tj('Folder situs'), go: tj('Folder program'), php: tj('Folder web') }[a.jenis] || tj('Berkas utama')), h('dd', null, h('code', null, r.berkas))],
        env.length > 0 && [h('dt', null, tj('Variabel')), h('dd', null, h('ul', null, env.map((k) => h('li', null, h('code', null, `${k}=${a.env[k]}`)))))],
        h('dt', null, tj('Saat STB menyala')), h('dd', null, a.otomatis ? tj('ikut menyala sendiri') : tj('tidak ikut menyala')),
        r.catatan && [h('dt', null, tj('Catatan', 'keterangan')), h('dd', null, tjs(r.catatan))]),
      h('section.bagian', null, h('div.judul', null, h('h3', null, tj('Kode'))),
        h('p.antara', null, a.github ? [tj('Diambil dari '), h('a', { href: a.github, target: '_blank', rel: 'noopener' }, a.github.replace(/^https:\/\/github\.com\//, '')), '. '] : null, tj('Foldernya '), h('code', null, '/srv/aplikasi/' + nama), '.'),
        h('div.deret', null, tombol(tj('Lihat berkas'), () => berkasApp(nama, a.jenis, L), { ikon: 'log' }), tombol(tj('Unggah'), () => unggahApp(nama, a.jenis), { ikon: 'unggah' }),
          a.github ? tombol(tj('Ambil yang terbaru'), (e) => pasangApp(e, nama, true), { ikon: 'unduh' }) : siap && tombol(tj('Pasang ulang'), (e) => pasangApp(e, nama), { ikon: 'ulang' }))),
      a.mesin?.azzuraphp && bagianPerintah(a, () => { bagian = 'perintah'; L.segarkan(); }, () => L.hidup && L.segarkan()),
      h('section.bagian', null, h('div.judul', null, h('h3', null, tj('Log')), h('div.pilah', { role: 'group', 'aria-label': tj('Isi log') }, [['jalan', tj('Aplikasi')], ['pasang', tj('Pemasangan')], a.mesin?.azzuraphp && ['perintah', tj('Perintah')]].filter(Boolean).map(([k, t]) => h('button', { type: 'button', 'aria-pressed': String(k === di), onclick: () => { bagian = k; L.segarkan(); } }, t)))),
        log.gagal ? kotakGalat(log.gagal) : kotakLog(log.log, tj('Log aplikasi'))),
    ];
  }, 4000);
  return L;
}

// Hanya untuk aplikasi PHP. Kolomnya diganti yang baru saat sarannya muncul dan setelah dipakai. Selain itu ketikannya dibiarkan.
const bagianPerintah = (a, mulai, selesai) => h('section.bagian', null, h('div.judul', null, h('h3', null, tj('Perintah'))),
  h('p.antara', null, a.saran_perintah ? tj('Proyek Laravel ini belum punya kunci enkripsi dan tabel database, jadi situsnya belum bisa dibuka. Perintah di bawah membuat keduanya.')
    : tj('Dijalankan di folder aplikasi dengan PHP dan variabelnya, paling lama 10 menit. Tidak ada yang bisa menjawab pertanyaannya, jadi pakai pilihan seperti --force.')),
  h('form.samping', { onsubmit: (e) => {
    e.preventDefault();
    const perintah = e.target.elements.perintah.value.trim();
    if (perintah) kerjakan(e.submitter, async () => { pantau(await minta('POST', `aplikasi/${en(a.nama)}/perintah`, { perintah }), selesai); mulai(); });
  } }, kolom({ name: 'perintah', kunci: a.saran_perintah ? 'saran' : 'perintah', nilai: a.saran_perintah || '', placeholder: 'php artisan migrate --force', 'aria-label': tj('Perintah'), maxlength: 2000 }),
  h('button.tombol', { type: 'submit', disabled: a.sibuk }, tj('Jalankan'))));

async function hapusApp(e, nama, L) {
  const t = e.currentTarget, ikut = h('input', { type: 'checkbox' });
  if (!(await tanya({ judul: tj`Hapus aplikasi ${nama}?`, isi: tj('Aplikasi dihentikan dan dihapus dari daftar. Foldernya dibiarkan, jadi aplikasi bisa dibuat lagi dengan kode yang sama. Rekap statistiknya ikut dihapus, databasenya tidak.'),
    tambahan: h('label.centang', null, ikut, tj('Hapus juga folder kode dan datanya untuk selamanya')), ya: tj('Hapus aplikasi'), jenis: 'bahaya' }))) return;
  await kerjakan(t, async () => {
    const r = await minta('DELETE', 'aplikasi/' + en(nama), { hapus_berkas: ikut.checked });
    L.tutup();
    segarkan();
    kabar('selesai', r.pesan);
  });
}

// Perintahnya sama di Windows, macOS, dan Linux.
const petunjukNext = () => h('div.ruang', null, h('span.label', null, tj('Buat arsipnya di PC, setelah next build')), salin('tar -czf situs.tar.gz .next/standalone .next/static public', tj('Salin perintah')),
  h('p.bantu', null, tj("Jalankan di folder proyeknya. next.config harus berisi output: 'standalone'. Variabel NEXT_PUBLIC_ diisi di PC, karena ikut tertanam saat build.")));

function unggahApp(nama, jenis) {
  const L = lembar(tj('Unggah kode ') + nama, { keras: true }), berkas = h('input', { type: 'file', accept: '.zip,.tar.gz,.tgz', name: 'berkas' }), next = jenis === 'next';
  L.isi(formulir([next && petunjukNext(), ruang(tj('Berkas'), berkas, next ? tj('Build lama diganti seluruhnya. Situs mati beberapa detik saat dinyalakan ulang.')
    : jenis === 'go' ? tj('Arsip .zip atau .tar.gz berisi proyeknya, termasuk go.mod dan go.sum. Kode Go yang lama diganti, berkas lain dibiarkan.')
    : jenis === 'php' ? tj('Arsip .zip atau .tar.gz berisi proyeknya. Folder vendor boleh tidak ikut, nanti dipasang Composer di STB. Berkas yang bernama sama akan ditimpa.')
    : tj('Arsip .zip atau .tar.gz berisi proyeknya, tanpa node_modules. Berkas yang bernama sama akan ditimpa, lalu aplikasi dipasang ulang.'))], async (f, t) => {
    if (!berkas.files[0]) throw new Error(tj('Pilih berkasnya dulu.'));
    pantau(await kirimKode(nama, berkas.files[0], t));
    L.tutup();
  }, tj('Unggah dan pasang'), { kaki: L.kaki }));
}
async function kirimKode(nama, berkas, t) {
  const semula = t.textContent;
  try {
    return await kirimBerkas(berkas, `aplikasi/${en(nama)}/unggah`, (p) => { t.textContent = p < 100 ? tj`Mengunggah ${persen(Math.floor(p))}` : tj('Membuka arsip'); });
  } finally { t.textContent = semula; }
}

// ---- setelan yang dipakai saat membuat dan mengubah ----

const batasMemori = [[64, '64 MB'], [128, '128 MB'], [256, '256 MB'], [512, '512 MB'], [1024, '1 GB'], [0, tj('Tanpa batas')]];
export function pilihanBun({ terpasang, tersedia }, kini) {
  const ada = terpasang.map((b) => b.versi), l = [...ada, ...tersedia.filter((v) => !ada.includes(v))];
  if (kini && !l.includes(kini)) l.unshift(kini);
  l.sort((a, b) => b.localeCompare(a, undefined, { numeric: true }));
  return l.map((v) => [v, ada.includes(v) ? v + tj(', sudah terpasang') : v]);
}
function pilihanPHP(l, kini) {
  const isi = l.map((m) => [m.seri, `PHP ${m.versi || m.tersedia}` + (m.versi ? tj(', sudah terpasang') : '')]);
  return !kini || l.some((m) => m.seri === kini) ? isi : [[kini, 'PHP ' + kini], ...isi];
}
/** Pilihan ekstensi PHP. semua berisi nama ekstensi dan ekstensi lain yang dibutuhkannya, tanpa adalah yang tidak dimuat. */
function pilihanEkstensi(semua, tanpa) {
  const kotak = Object.fromEntries(Object.keys(semua).sort().map((n) => [n, h('input', { type: 'checkbox', value: n, checked: !tanpa.includes(n) })])), jumlah = h('span.redup');
  const lepas = () => Object.keys(kotak).filter((n) => !kotak[n].checked), hitung = () => { jumlah.textContent = lepas().length ? tj`${angka(lepas().length)} tidak dimuat` : tj('semua dimuat'); };
  // Ekstensi yang butuh ekstensi lain ikut membawanya, dan ikut lepas bersamanya.
  const ikut = (n, nyala) => {
    if (kotak[n]) kotak[n].checked = nyala;
    for (const x in semua) if (nyala ? semua[n].includes(x) : semua[x].includes(n) && kotak[x].checked) ikut(x, nyala);
  };
  const el = h('details.lanjut', { onchange: (e) => { ikut(e.target.value, e.target.checked); hitung(); } }, h('summary', null, tj('Ekstensi PHP'), jumlah), h('fieldset.ruang', { 'aria-label': tj('Ekstensi yang dimuat') },
    h('div.ekstensi', null, Object.entries(kotak).map(([n, k]) => h('label.centang', null, k, n))), h('p.bantu', null, tj('Ekstensi yang tidak dipakai kodenya bisa dilepas supaya RAM-nya lebih hemat. Kalau ragu, biarkan semuanya.'))));
  hitung();
  return { el, lepas };
}
function isianApp(a, bun, php) {
  const memori = batasMemori.some(([v]) => v === a.memori_mb) ? batasMemori : [...batasMemori.slice(0, -1), [a.memori_mb, a.memori_mb + ' MB'], batasMemori.at(-1)].sort((x, y) => (x[0] || 1e9) - (y[0] || 1e9));
  const o = {
    jenis: pilih({ name: 'jenis' }, [['bun', tj('Kode JavaScript atau TypeScript (Bun)')], ['php', tj('Situs atau API PHP')], ['next', tj('Situs Next.js yang sudah dibangun di PC')], ['go', tj('Kode Go, dibangun di STB (AzzrGo)')], ['biner', tj('Program jadi untuk Linux arm64')]], a.jenis || 'bun'),
    bun: pilih({ name: 'bun' }, pilihanBun(bun, a.bun), a.bun), php: pilih({ name: 'php' }, pilihanPHP(php, a.php), a.php || '8.3'), memori: pilih({ name: 'memori' }, memori, a.memori_mb),
    port: kolom({ name: 'port', inputmode: 'numeric', maxlength: 5, nilai: a.port ?? '', placeholder: tj('dipilihkan otomatis') }), jalankan: kolom({ name: 'jalankan', nilai: !['next', 'php', 'go'].includes(a.jenis) && a.jalankan || '', placeholder: tj('dicari sendiri') }),
    situs: kolom({ name: 'situs', nilai: a.jenis === 'next' && a.jalankan || '', placeholder: tj('dicari sendiri') }),
    paket: kolom({ name: 'paket', nilai: a.jenis === 'go' && a.jalankan || '', placeholder: tj('dicari sendiri') }),
    web: kolom({ name: 'web', nilai: a.jenis === 'php' && a.jalankan || '', placeholder: tj('dicari sendiri') }), pekerja: kolom({ name: 'pekerja', inputmode: 'numeric', maxlength: 2, nilai: a.pekerja || 4 }),
    env: barisGanda(tj('Variabel'), tj('Dibaca kode lewat process.env, atau getenv() di PHP. Sandi yang sudah tersimpan tampil sebagai (disembunyikan) dan tidak berubah kalau dibiarkan.'), [tj('Nama variabel'), 'KUNCI_API'], [tj('Nilai'), ''], '='),
  };
  o.env.atur(Object.entries(a.env || {}));
  const rJalankan = ruang(tj('Berkas atau skrip utama'), o.jalankan, tj('Misalnya src/index.ts, atau nama skrip di package.json.')), rSitus = ruang(tj('Folder situs'), o.situs, tj('Hanya untuk monorepo yang berisi beberapa situs, misalnya apps/web.')), rPaket = ruang(tj('Folder program'), o.paket, tj('Folder yang berisi package main, misalnya cmd/server.'));
  const rWeb = ruang(tj('Folder web'), o.web, tj('Folder yang dibuka ke pengunjung. Bawaannya public, atau folder utamanya kalau public tidak ada. Aturan di .htaccess ikut dijalankan.')), rPekerja = ruang(tj('Pekerja'), o.pekerja, tj('Berapa permintaan yang dikerjakan bersamaan, sisanya antre. Tiap pekerja memakai RAM sendiri selama sibuk.')), rPort = ruang(tj('Port'), o.port, ' ');
  o.ekstensi = pilihanEkstensi(Object.assign({}, ...php.map((m) => m.ekstensi)), a.tanpa_ekstensi || []);
  o.lanjut = [rPort, rJalankan, rSitus, rPaket, rWeb, rPekerja, o.ekstensi.el, o.env.el];
  const kompilasi = h('label.centang', null, h('input', { type: 'checkbox', name: 'kompilasi', checked: a.kompilasi }), h('span', null, tj('Kompilasi supaya lebih cepat menyala'), h('small', null, tj('Fitur percobaan Bun 1.5. Kalau gagal, dijalankan dengan cara biasa.'))));
  o.lanjut.push(kompilasi);
  o.rJenis = ruang(tj('Jenis aplikasi'), o.jenis, tj('Program jadi dan situs Next.js dibangun di luar STB, lalu diunggah sebagai arsip. Bun tidak dipakai.'));
  let memoriSendiri = !!a.nama;
  o.memori.addEventListener('change', () => { memoriSendiri = true; });
  o.aturJenis = () => { // hanya isian milik jenis yang dipilih yang tampil
    const jenis = o.jenis.value;
    for (const [el, ...milik] of [[o.bun.closest('.ruang'), 'bun'], [o.php.closest('.ruang'), 'php'], [kompilasi, 'bun'], [rJalankan, 'bun', 'biner'], [rSitus, 'next'], [rPaket, 'go'], [rWeb, 'php'], [rPekerja, 'php'], [o.ekstensi.el, 'php']]) if (el) el.hidden = !milik.includes(jenis);
    rPort.querySelector('.bantu').textContent = jenis === 'php' ? tj('Aplikasi dibuka lewat port ini.') : tj('Diberikan ke kode sebagai process.env.PORT. Isi 0 untuk aplikasi tanpa halaman, misalnya bot.');
    if (!memoriSendiri) o.memori.value = { next: '512', go: '128' }[jenis] || '256';
  };
  o.jenis.addEventListener('change', o.aturJenis);
  o.otomatis = h('label.centang', null, h('input', { type: 'checkbox', name: 'otomatis', checked: a.otomatis }), tj('Ikut menyala saat STB menyala'));
  o.nilai = (f) => {
    const port = o.port.value.trim();
    if (port && !/^\d+$/.test(port)) throw new Error(tj('Port harus berupa angka.'));
    const jenis = o.jenis.value, bun = jenis === 'bun', php = jenis === 'php', pekerja = Number(o.pekerja.value);
    if (php && !(pekerja >= 1 && pekerja <= 32)) throw new Error(tj('Pekerja harus berupa angka 1 sampai 32.'));
    return { jenis, bun: bun ? o.bun.value || undefined : undefined, ...(php && { php: o.php.value || undefined, pekerja, tanpa_ekstensi: o.ekstensi.lepas() }), memori_mb: Number(o.memori.value), port: port === '' ? undefined : Number(port), jalankan: ({ next: o.situs, go: o.paket, php: o.web }[jenis] || o.jalankan).value.trim(), env: Object.fromEntries(o.env.nilai()), otomatis: f.has('otomatis'), kompilasi: bun && f.has('kompilasi') };
  };
  return o;
}

async function ubahApp(nama, induk) {
  const L = lembar(tj('Setelan ') + nama, { keras: true });
  L.isi(memuat());
  try {
    const [a, bun, { php }] = await Promise.all([minta('GET', 'aplikasi/' + en(nama)), ambil('bun', 60000), ambil('php', 60000)]), o = isianApp(a, bun, php), github = a.github && kolom({ name: 'github', nilai: a.github });
    L.isi(formulir([o.rJenis, ruang(tj('Versi Bun'), o.bun, tj('Versi yang belum ada diunduh sendiri. Aplikasi dengan versi yang sama berbagi RAM.')), ruang(tj('Versi PHP'), o.php, tj('Versi yang belum ada diunduh sendiri.')), ruang(tj('Batas memori'), o.memori, tj('Aplikasi dimulai ulang kalau melewati batas, supaya STB tidak ikut macet.')), github && ruang(tj('Alamat GitHub'), github), o.lanjut, o.otomatis], async (f) => {
      const isi = o.nilai(f);
      if (isi.port === undefined) delete isi.port;
      pantau(await minta('PUT', 'aplikasi/' + en(nama), github ? { ...isi, github: isi.jenis === 'next' ? '' : github.value.trim() } : isi), () => induk.hidup && induk.segarkan());
      L.tutup();
    }, tj('Simpan'), { kaki: L.kaki }));
    o.aturJenis();
  } catch (e) { L.isi(kotakGalat(e.message)); }
}

// ---- aplikasi baru ----

const sumberApp = [
  { id: 'web', nama: 'situs', label: tj('Situs'), ket: tj('Halaman web dengan server kecil') },
  { id: 'api-sqlite', nama: 'catatan', label: tj('API dan SQLite'), ket: tj('Paling hemat, datanya satu berkas') },
  { id: 'api-mariadb', nama: 'toko', label: tj('API dan MariaDB'), ket: tj('Database dan sandinya dibuatkan') },
  { id: 'cbt-offline', nama: 'ujian', label: tj('Ujian (CBT)'), ket: tj('Dikerjakan tanpa jaringan, unduh dan kirim lewat antrean') },
  { id: 'php', nama: '', label: tj('Aplikasi PHP'), ket: tj('Unggah kodenya, tanpa container') },
  { id: 'next', nama: '', label: tj('Situs Next.js'), ket: tj('Dibangun di PC, hemat RAM di STB') },
  { id: 'go', nama: '', label: tj('Aplikasi Go'), ket: tj('Dibangun di STB, paling hemat RAM') },
  { id: 'github', nama: '', label: tj('Dari GitHub'), ket: tj('Repositori yang terbuka untuk umum') },
  { id: 'unggah', nama: '', label: tj('Unggah kode'), ket: tj('Arsip .zip atau .tar.gz') },
  { id: 'kosong', nama: '', label: tj('Kosong'), ket: tj('Kodenya ditulis di sini atau lewat API') },
];
const jadikanNama = (s) => s.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^[^a-z]+|-+$/g, '').slice(0, 32);

function lembarAppBaru(tutup) {
  const L = lembar(tj('Aplikasi baru'), { tutup, keras: true });
  L.isi(memuat());
  siapkanAppBaru(L).catch((e) => L.isi(kotakGalat(e.message)));
  return L;
}
async function siapkanAppBaru(L) {
  const [bun, { php }, maria] = await Promise.all([ambil('bun', 60000), ambil('php', 60000), coba(ambil('mariadb', 10000))]);
  if (!L.hidup) return;
  const server = (maria.server || []).filter((s) => s.keadaan === 'jalan'), o = isianApp({ memori_mb: 256, otomatis: true, bun: bun.terpasang[0]?.versi || bun.tersedia[0] || '' }, bun, php);
  let sumber = 'web', terisi = 'situs', sudah = '';
  const nama = kolom({ name: 'nama', nilai: terisi, maxlength: 32 }), github = kolom({ name: 'github', placeholder: 'https://github.com/nama/proyek', inputmode: 'url' }), berkas = h('input', { type: 'file', accept: '.zip,.tar.gz,.tgz', name: 'berkas' });
  const db = pilih({ name: 'database' }, [['', tj('Tidak perlu')], ...server.map((s) => [s.nama, tj`MariaDB ${s.versi || s.seri}, server ${s.nama}`])], '');
  const isiNama = (v) => { if (nama.value === '' || nama.value === terisi) nama.value = terisi = v; }; // ketikan sendiri tidak ditimpa
  github.addEventListener('input', () => {
    const r = github.value.trim().replace(/^(https?:\/\/)?(www\.)?github\.com\//, '').split('/').filter(Boolean);
    isiNama(jadikanNama((r.length > 4 ? r.at(-1) : r[1])?.replace(/\.git$/, '') || '')); // alamat folder: nama foldernya
  });
  berkas.addEventListener('change', () => isiNama(jadikanNama((berkas.files[0]?.name || '').replace(/\.(zip|tgz|tar\.gz)$/i, ''))));
  const rGithub = ruang(tj('Alamat GitHub'), github, tj('Untuk cabang atau folder tertentu, tempel alamat halamannya, misalnya .../tree/main/contoh/api.')), rBerkas = ruang(tj('Berkas'), berkas, ' '), rNext = petunjukNext(), rDB = ruang(tj('Database MariaDB'), db, tj('Panel membuatkan database beserta sandinya, lalu mengisi DATABASE_URL.'));
  const contoh = h('div.contoh', null, sumberApp.map((s) => h('button', { type: 'button', 'aria-pressed': String(s.id === sumber), onclick: () => {
    sumber = s.id;
    for (const b of contoh.children) b.setAttribute('aria-pressed', String(b.dataset.id === sumber));
    isiNama(s.nama);
    susun();
  }, 'data-id': s.id }, h('strong', null, s.label), h('small', null, s.ket))));
  const diunggah = () => ['unggah', 'next', 'php', 'go'].includes(sumber);
  const susun = () => {
    // Contoh bawaan semuanya aplikasi Bun. Program jadi hanya masuk lewat unggahan, GitHub, atau folder kosong.
    o.rJenis.hidden = !['github', 'unggah', 'kosong'].includes(sumber);
    if (['next', 'php', 'go'].includes(sumber)) o.jenis.value = sumber; else if (o.rJenis.hidden) o.jenis.value = 'bun';
    o.aturJenis();
    const next = o.jenis.value === 'next';
    rGithub.hidden = sumber !== 'github';
    rBerkas.hidden = !diunggah();
    rNext.hidden = rBerkas.hidden || !next;
    rBerkas.querySelector('.bantu').textContent = { next: tj('Berkas situs.tar.gz tadi. Paling besar 512 MB.'), go: tj('Arsip proyek Go-nya, termasuk go.mod dan go.sum. Bangun pertama di STB bisa beberapa menit.'),
      php: tj('Arsip .zip atau .tar.gz berisi proyeknya. Folder vendor boleh tidak ikut, nanti dipasang Composer di STB. Paling besar 512 MB.') }[o.jenis.value] || tj('Isi proyeknya, tanpa node_modules. Paling besar 512 MB.');
    rDB.hidden = sumber === 'web' || sumber === 'api-sqlite' || sumber === 'cbt-offline';
    db.options[0].hidden = db.options[0].disabled = sumber === 'api-mariadb';
    if (sumber === 'api-mariadb' && !db.value && server.length) db.value = server[0].nama;
  };
  o.jenis.addEventListener('change', susun);
  L.isi(formulir([
    h('div.ruang', null, h('span.label', null, tj('Mulai dari')), contoh), rGithub, o.rJenis, rNext, rBerkas,
    ruang(tj('Nama'), nama, tj('Huruf kecil, angka, dan tanda hubung.')), rDB,
    h('div.dua.rapat', null, ruang(tj('Versi Bun'), o.bun), ruang(tj('Versi PHP'), o.php), ruang(tj('Batas memori'), o.memori)), o.otomatis,
    h('details.lanjut', null, h('summary', null, tj('Pengaturan lanjutan')), h('div.isian', null, o.lanjut)),
  ], async (f, t) => {
    const n = nama.value.trim();
    if (sumber === 'github' && !github.value.trim()) throw new Error(tj('Isi alamat GitHub-nya dulu.'));
    const unggah = diunggah();
    if (unggah && !berkas.files[0]) throw new Error(tj('Pilih berkasnya dulu.'));
    if (sumber === 'api-mariadb' && !server.length) throw new Error(tj('Tidak ada server MariaDB yang menyala. Nyalakan dulu di halaman Database, bagian Server.'));
    // Kalau unggahannya terputus, aplikasinya sudah telanjur dibuat, jadi percobaan berikutnya cukup mengunggah.
    if (sudah !== n) {
      const r = await minta('POST', 'aplikasi', { ...o.nilai(f), nama: n, sumber: unggah ? 'kosong' : sumber, github: sumber === 'github' ? github.value.trim() : undefined, database: rDB.hidden ? undefined : db.value || undefined });
      if (r.id) pantau(r); else if (sumber === 'kosong') kabar('selesai', r.pesan);
      sudah = n;
    }
    if (unggah) pantau(await kirimKode(n, berkas.files[0], t));
    segarkan();
    location.replace('#/aplikasi/' + en(n));
  }, tj('Buat aplikasi'), { kaki: L.kaki }));
  susun();
  nama.focus();
}

// ---- berkas ----

const berkasAwal = (jenis) => (jenis === 'php' ? ['public/index.php', "<?php\n\necho 'Halo dari STB';\n"]
  : ['index.ts', 'const port = Number(process.env.PORT);\n\nBun.serve({\n  port,\n  fetch: () => new Response("Halo dari STB"),\n});\n\nconsole.log(`Siap di port ${port}`);\n']);

function berkasApp(nama, jenis, induk) {
  let kotor = false;
  const alamat = `aplikasi/${en(nama)}/berkas`;
  const L = lembar(tj('Berkas ') + nama, { keras: true, jaga: () => kotor && tj('Perubahan di berkas ini belum disimpan.') });
  const pasang = (e) => kerjakan(e.currentTarget, async () => {
    if (kotor) await L.simpan();
    pantau(await minta('POST', `aplikasi/${en(nama)}/pasang`, { ambil: false }), () => induk.hidup && induk.segarkan());
    L.tutup();
  });
  const daftar = async () => {
    if (kotor && !(await tanya({ judul: tj('Buang perubahan?'), isi: tj('Perubahan di berkas ini belum disimpan.'), ya: tj('Buang'), jenis: 'bahaya' }))) return;
    kotor = false;
    L.isi(memuat());
    try {
      const { folder, berkas, terpotong } = await minta('GET', alamat);
      L.kaki(tombol(tj('Berkas baru'), baru, { ikon: 'tambah' }), berkas.length > 0 && tombol(tj('Pasang dan jalankan'), pasang, { jenis: 'utama' }));
      L.isi(h('p.antara', { gaya: { 'margin-top': '0' } }, h('code', null, folder), terpotong && tj('. Hanya sebagian yang ditampilkan karena berkasnya sangat banyak.')),
        berkas.length ? h('ul.daftar.kotak', null, berkas.map((b) => h('li', { kunci: b.jalur }, h('button.nama.tekan', { type: 'button', onclick: () => buka(b.jalur) }, b.jalur), h('div.ukur', null, ukuran(b.ukuran) + ', ' + lalu(b.waktu)))))
          : kosong(tj('Folder ini masih kosong'), tj('Tulis berkas pertama di sini, atau unggah arsip proyeknya.'), tombol(tj('Tulis ') + berkasAwal(jenis)[0], () => sunting(...berkasAwal(jenis), true), { jenis: 'utama' })));
    } catch (e) { L.isi(kotakGalat(e.message, daftar)); }
  };
  const buka = async (jalur) => {
    L.isi(memuat());
    L.kaki(tombol(tj('Kembali'), daftar));
    try { sunting(jalur, (await minta('GET', `${alamat}/isi?jalur=${en(jalur)}`)).isi); } catch (e) { L.isi(kotakGalat(e.message)); }
  };
  const sunting = (jalur, isi, belumAda) => {
    const t = h('textarea.editor', { 'aria-label': tj('Isi ') + jalur, spellcheck: 'false', autocapitalize: 'none', autocomplete: 'off', wrap: 'off' });
    t.value = isi;
    kotor = !!belumAda;
    L.simpan = async () => { await minta('PUT', `${alamat}/isi`, { jalur, isi: t.value }); kotor = false; };
    const simpan = (e) => kerjakan(e.currentTarget, async () => { await L.simpan(); kabar('selesai', tj`${jalur} disimpan`, tj('Tekan Pasang dan jalankan supaya dipakai.')); });
    t.addEventListener('input', () => { kotor = true; });
    t.addEventListener('keydown', (e) => { if ((e.ctrlKey || e.metaKey) && e.key === 's') { e.preventDefault(); L.simpan().then(() => kabar('selesai', tj`${jalur} disimpan`), (g) => kabar('gagal', tj('Tidak tersimpan'), g.message, 12000)); } });
    L.kaki(tombol(tj('Kembali'), daftar), tombol(tj('Simpan'), simpan), tombol(tj('Pasang dan jalankan'), pasang, { jenis: 'utama' }));
    L.isi(h('div.penyunting', null, h('code', null, jalur), t));
    t.focus();
    t.setSelectionRange(0, 0);
  };
  const baru = () => {
    const k = kolom({ name: 'jalur', placeholder: 'src/index.ts' });
    L.kaki(tombol(tj('Kembali'), daftar));
    L.isi(formulir(ruang(tj('Nama berkas'), k, tj('Boleh dengan folder di depannya.')), async () => {
      const j = k.value.trim();
      if (!j) throw new Error(tj('Isi nama berkasnya dulu.'));
      sunting(j, '', true);
    }, tj('Lanjut')));
    k.focus();
  };
  daftar();
}

// ---- versi Bun dan PHP ----

const pemakai = (m) => h('span', null, m.dipakai.length ? tj('dipakai ') + m.dipakai.join(', ') : tj('tidak dipakai'));
const pasangBun = (e, versi) => kerjakan(e?.currentTarget, async () => pantau(await minta('POST', 'bun', { versi })));
const bun = {
  judul: tj('Bun dan PHP'), induk: 'aplikasi', jeda: 20000,
  muat: async () => { const [b, next, go, php] = await Promise.all(['bun', 'next', 'go', 'php'].map((x) => ambil(x, 2000))); return { ...b, next, go, ...php }; },
  tampil: ({ terpasang: l, tersedia, catatan, next, go, php }) => {
    const ada = l.map((b) => b.versi), lain = tersedia.filter((v) => !ada.includes(v)).slice(0, 12);
    return [
      kepala(tj('Aplikasi'), tombol(tj('Pasang versi lain'), pasangLain, { ikon: 'unduh' })),
      pilahApp('bun'),
      h('p.antara', null, tj('Tiap aplikasi boleh memakai versi yang berbeda. Versi yang dipilih aplikasi dipasang sendiri, jadi halaman ini hanya untuk mengatur ruang.')),
      l.length ? h('ul.daftar.kotak', null, l.map((b) => h('li', { kunci: b.versi }, h('div.utama-baris', null, h('span.nama', null, tj('Bun ') + b.versi),
        h('div.ket', null, h('span', null, ukuran(b.ukuran)), pemakai(b))),
        !b.dipakai.length && h('button.bulat', { type: 'button', 'aria-label': tj`Hapus Bun ${b.versi}`, title: tj('Hapus'), onclick: (e) => hapusBun(e, b.versi) }, ikon('hapus')))))
        : kosong(tj('Belum ada versi yang terpasang'), tj('Bun terpasang sendiri saat aplikasi pertama dibuat.'), h('a.tombol.utama', { href: '#/aplikasi/baru' }, tj('Buat aplikasi'))),
      php.length > 0 && h('section.bagian', { kunci: 'php' }, h('div.judul', null, h('h2', null, tj('Versi PHP'))),
        h('ul.daftar.kotak', null, php.map((m) => h('li', { kunci: m.seri }, h('div.utama-baris', null, h('span.nama', null, `PHP ${m.versi || m.tersedia}`),
          h('div.ket', null, m.versi ? [h('span', null, 'azzuraphp ' + m.azzuraphp), h('span', null, ukuran(m.ukuran)), pemakai(m)] : h('span', null, tj('belum terpasang')))),
          h('div.kanan', null, (m.usang || !m.versi) && tombol(m.versi ? tj('Perbarui') : tj('Pasang'), (e) => kerjakan(e.currentTarget, async () => pantau(await minta('POST', 'php', { seri: m.seri }))), { ikon: 'unduh', jenis: 'ringkas', 'aria-label': (m.versi ? tj('Perbarui ') : tj('Pasang ')) + 'PHP ' + m.seri }),
            m.versi && !m.dipakai.length && h('button.bulat', { type: 'button', 'aria-label': tj('Hapus ') + 'PHP ' + m.versi, title: tj('Hapus'), onclick: (e) => hapusPHP(e, m) }, ikon('hapus'))))))),
      next.versi.node && h('section.bagian', { kunci: 'next' }, h('div.judul', null, h('h2', null, tj('Mesin Next.js'))),
        h('ul.daftar.kotak', null, h('li', { kunci: 'next' }, h('div.utama-baris', null, h('span.nama', null, versiNext(next.versi)),
          h('div.ket', null, h('span', null, ukuran(next.ukuran)), pemakai(next))),
          next.usang && tombol(tj('Perbarui'), (e) => kerjakan(e.currentTarget, async () => pantau(await minta('POST', 'next'))), { ikon: 'unduh', jenis: 'ringkas' }),
          !next.dipakai.length && h('button.bulat', { type: 'button', 'aria-label': tj('Hapus mesin Next.js'), title: tj('Hapus'), onclick: hapusNext }, ikon('hapus'))))),
      go.versi && h('section.bagian', { kunci: 'go' }, h('div.judul', null, h('h2', null, tj('Alat bangun Go'))),
        h('ul.daftar.kotak', null, h('li', { kunci: 'go' }, h('div.utama-baris', null, h('span.nama', null, 'Go ' + go.versi),
          h('div.ket', null, h('span', null, ukuran(go.ukuran + go.simpanan)), pemakai(go))),
          h('button.bulat', { type: 'button', 'aria-label': tj('Hapus alat bangun Go'), title: tj('Hapus'), onclick: hapusGo }, ikon('hapus'))))),
      catatan ? h('div', { gaya: { 'margin-top': '1rem' } }, kotakGalat(catatan)) : lain.length > 0 && h('section.bagian', null, h('div.judul', null, h('h2', null, tj('Bisa dipasang'))),
        h('ul.daftar.kotak', null, lain.map((v) => h('li', { kunci: v }, h('span.nama', null, tj('Bun ') + v), tombol(tj('Pasang'), (e) => pasangBun(e, v), { jenis: 'ringkas', 'aria-label': tj('Pasang Bun ') + v }))))),
    ];
  },
};
function pasangLain() {
  const L = lembar(tj('Pasang versi Bun'), { keras: true }), k = kolom({ name: 'versi', placeholder: '1.5.0', inputmode: 'decimal' });
  L.isi(formulir(ruang(tj('Nomor versi'), k, tj('Diunduh dari rilis resmi Bun, lalu diuji dulu di prosesor STB ini sebelum bisa dipakai.')), async () => {
    pantau(await minta('POST', 'bun', { versi: k.value.trim() }));
    L.tutup();
  }, tj('Pasang'), { kaki: L.kaki }));
  k.focus();
}
async function hapusBun(e, versi) {
  const t = e.currentTarget;
  if (await tanya({ judul: tj`Hapus Bun ${versi}?`, isi: tj('Tidak ada aplikasi yang memakainya. Bisa dipasang lagi kapan saja.'), ya: tj('Hapus'), jenis: 'bahaya' })) await kerjakan(t, async () => { const r = await minta('DELETE', 'bun/' + en(versi)); segarkan(); kabar('selesai', r.pesan); });
}

async function hapusPHP(e, m) {
  const t = e.currentTarget;
  if (await tanya({ judul: tj`Hapus PHP ${m.versi}?`, isi: tj('Tidak ada aplikasi yang memakainya. Bisa dipasang lagi kapan saja.'), ya: tj('Hapus'), jenis: 'bahaya' })) await kerjakan(t, async () => { const r = await minta('DELETE', 'php/' + en(m.seri)); segarkan(); kabar('selesai', r.pesan); });
}

async function hapusNext(e) {
  const t = e.currentTarget;
  if (await tanya({ judul: tj('Hapus mesin Next.js?'), isi: tj('Tidak ada situs yang memakainya. Dipasang lagi sendiri saat ada situs Next.js yang diunggah.'), ya: tj('Hapus'), jenis: 'bahaya' })) await kerjakan(t, async () => { const r = await minta('DELETE', 'next'); segarkan(); kabar('selesai', r.pesan); });
}

async function hapusGo(e) {
  const t = e.currentTarget;
  if (await tanya({ judul: tj('Hapus alat bangun Go?'), isi: tj('Aplikasi Go yang sudah dibangun tetap jalan. Alatnya dipasang lagi sendiri saat ada yang harus dibangun, dan bangun pertamanya kembali lama.'), ya: tj('Hapus'), jenis: 'bahaya' })) await kerjakan(t, async () => { const r = await minta('DELETE', 'go'); segarkan(); kabar('selesai', r.pesan); });
}

export const halamanAplikasi = { aplikasi, bun, ...halamanLalin };
