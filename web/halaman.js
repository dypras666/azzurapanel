// Isi setiap halaman. Tiap halaman punya muat (mengambil data) dan tampil (menyusun tampilannya).
import { angka, h, ikon, lalu, lama, persen, tanggal, tombol, ukuran, waktu } from './dom.js';
import { halamanAplikasi, statusApp, urutApp } from './aplikasi.js';
import { barisGanda, coba, en, gambarSTB, hidup, imagePendek, kepala, kosong, kotakLog, menuBawah, pilahan, status, tautanPort, terpasang } from './bagian.js';
import { cadanganTerakhir, halamanDatabase, kunciDB, tautanDB } from './database.js';
import { alamatPanel as dasar, barisInternet, halamanDomain } from './domain.js';
import { grafik, tulisLaju, tulisPersen } from './grafik.js';
import { ambil, formulir, info, kabar, kerjakan, kolom, kolomSandi, kotakGalat, lembar, minta, pantau, pilih, radio, ruang, salin, segarkan, tanya } from './inti.js';
import { aturWidget, bukaLatar, menyeret, pakaiTema, papan, temaKini, widgetJam, widgetTanggal } from './meja.js';
import { halamanPlugin, kartuVersi } from './plugin.js';
import { halamanTambahan } from './tambahan.js';

// ---- ringkasan ----

let rentang = '1jam';
let gPakai, gJaringan;

// takar adalah widget kecil: cincin yang terisi sesuai pemakaian, dengan angkanya di tengah.
function takar(k, judul, nilai, isi, ket, tingkat = '') {
  return { k, judul, kelas: 'takar' + (tingkat && '.' + tingkat), kepala: tingkat && ikon('awas'), isi: [
    h('div.cincin', { role: 'img', 'aria-label': `${judul} ${nilai}` + ({ awas: ', perlu diperhatikan', bahaya: ', gawat' }[tingkat] || '') },
      h('svg', { viewBox: '0 0 36 36', 'aria-hidden': 'true' }, h('circle.jalur', { cx: 18, cy: 18, r: 15.5 }), h('circle.terisi', { cx: 18, cy: 18, r: 15.5, pathLength: 100, 'stroke-dasharray': `${Math.max(1, Math.min(100, isi)).toFixed(1)} 100` })),
      h('strong', null, nilai)),
    h('p.ket', null, ket)] };
}
const tingkatan = (v, awas, bahaya) => (v >= bahaya ? 'bahaya' : v >= awas ? 'awas' : '');

function takarServer({ cpu, ram, disk }) {
  return [
    takar('cpu', 'CPU', persen(cpu.persen), cpu.persen, `${cpu.inti} inti` + (cpu.mhz ? `, ${angka(cpu.mhz)} MHz` : '')),
    takar('ram', 'RAM', persen(ram.persen), ram.persen, `${ukuran(ram.terpakai)} dari ${ukuran(ram.total)}`, tingkatan(ram.persen, 92, 97)),
    ...disk.map((d) => takar('disk:' + d.tempat, d.tempat === '/' ? 'Penyimpanan' : d.tempat, persen(d.persen), d.persen, `sisa ${ukuran(d.total - d.terpakai)} dari ${ukuran(d.total)}`, tingkatan(d.persen, 85, 95))),
    cpu.suhu_c > 0 && takar('suhu', 'Suhu', angka(cpu.suhu_c) + ' °C', cpu.suhu_c, { '': 'normal', awas: 'mulai panas', bahaya: 'terlalu panas' }[tingkatan(cpu.suhu_c, 75, 85)], tingkatan(cpu.suhu_c, 75, 85)),
  ];
}

// tujuanMasalah memberi halaman tempat satu masalah bisa dibereskan.
const tujuanMasalah = (x) => (['firewall', 'waf', 'pembaruan'].includes(x.bagian) ? 'plugin/' + x.bagian : x.bagian === 'plugin' && x.judul.startsWith('Plugin ') ? 'katalog' : x.bagian !== 'ringkasan' && halaman[x.bagian] && x.bagian);

const ringkasan = {
  judul: 'Ringkasan', ikon: 'ringkasan', jeda: 5000,
  muat: async () => {
    const [s, m, g, a, c, d, b] = await Promise.all([ambil('sistem', 3000), coba(ambil('sistem/periksa', 25000)), coba(ambil(`sistem/grafik?rentang=${rentang}&titik=180`, 9000)),
      ...[['aplikasi', 'aplikasi', 14000], ['container', 'container', 14000], ['database', 'database', 55000], ['database', 'cadangan', 55000]].map(([bagian, jalur, umur]) => (hidup(bagian) ? coba(ambil(jalur, umur)) : {}))]);
    return { s, m, g, a, c, d, b };
  },
  // Ringkasan adalah meja berisi widget. Urutan di bawah ini urutan bawaan; pemilik bisa menggeser dan menyembunyikannya.
  tampil: ({ s, m, a, c, d, b }) => {
    const l = m.masalah || [], ip = s.jaringan.flatMap((j) => j.alamat)[0];
    const tingkat = l.some((x) => x.tingkat === 'bahaya') ? 'bahaya' : l.length ? 'awas' : '';
    const wadah = [...(c.container || [])].sort((p, q) => urut(p) - urut(q) || p.nama.localeCompare(q.nama)), app = [...(a.aplikasi || [])].sort((p, q) => urutApp(p) - urutApp(q) || p.nama.localeCompare(q.nama)), akhir = cadanganTerakhir(b.cadangan);
    const daftar = (judul, ke, galatnya, l, baris, sepi) => hidup(ke) && { k: ke, judul, u: 'u4', kepala: l.length > 0 && h('a', { href: '#/' + ke }, 'Lihat semua'), isi: galatnya ? kotakGalat(galatnya) : l.length ? h('ul.daftar', null, l.slice(0, 5).map(baris)) : sepi() };
    const pilihRentang = () => h('div.pilah', { role: 'group', 'aria-label': 'Rentang waktu' }, [['1jam', '1 jam'], ['24jam', '24 jam']].map(([k, t]) => h('button', { type: 'button', 'aria-pressed': String(k === rentang), onclick: () => { rentang = k; segarkan(); } }, t)));
    const [cpu, ram, ...takarLain] = takarServer(s);
    return papan([
      { k: 'status', judul: 'Keadaan STB', u: 'panjang', kelas: 'sapa', kepala: false, isi: [gambarSTB(tingkat), h('div', null, h('h1', null, l.length ? `Ada ${l.length} hal yang perlu dicek` : 'Semua berjalan normal'),
        h('p', null, `${s.host} sudah menyala ${lama(s.nyala_detik)}` + (ip ? `, alamatnya ${ip}` : '')),
        info.pembaruan && h('a.baru', { href: '#/pengaturan' }, ikon('unduh'), `AzzuraPanel ${info.pembaruan} sudah tersedia`))] },
      l.length > 0 && { k: 'masalah', judul: 'Perlu dicek', u: 'lebar', wajib: true, isi: h('ul.masalah', null, l.map((x) => h('li.' + x.tingkat, null, ikon('awas'), h('strong', null, x.judul), h('p', null, x.saran),
        tujuanMasalah(x) && h('a.tombol.polos.ringkas', { href: '#/' + tujuanMasalah(x) }, 'Buka ' + (halaman[x.bagian]?.judul || 'setelan'))))) },
      widgetJam(), widgetTanggal(), cpu, ram,
      { k: 'pakai', judul: 'CPU dan RAM', u: 'u4', kepala: pilihRentang(), isi: h('div', { id: 'g-pakai', 'data-tetap': '1' }) },
      { k: 'jaringan', judul: 'Jaringan', u: 'u4', kepala: pilihRentang(), isi: h('div', { id: 'g-jaringan', 'data-tetap': '1' }) },
      ...takarLain,
      daftar('Aplikasi', 'aplikasi', a.gagal, app, (x) => h('li', { kunci: x.nama }, h('div.utama-baris', null, h('a.nama', { href: '#/aplikasi/' + en(x.nama) }, x.nama)), h('div.kanan', null, x.keadaan === 'jalan' && !x.sibuk && h('span.ukur.boleh-hilang', null, ukuran(x.memori)), statusApp(x))),
        () => kosong('Belum ada aplikasi', 'Jalankan situs, API, atau bot JavaScript langsung di STB. Paling hemat RAM.', h('a.tombol', { href: '#/aplikasi/baru' }, 'Buat aplikasi'))),
      daftar('Database', 'database', d.gagal, [...(d.database || [])].sort((p, q) => q.ukuran - p.ukuran), (x) => h('li', { kunci: kunciDB(x) }, h('div.utama-baris', null, h('a.nama', { href: tautanDB(x) }, x.nama)), h('div.ukur', null, ukuran(x.ukuran) + ', ' + (akhir(x) ? 'dicadangkan ' + lalu(akhir(x)) : 'belum dicadangkan'))),
        () => kosong('Belum ada database', 'Buat database MariaDB beserta penggunanya dalam satu langkah.', h('a.tombol', { href: '#/database/baru' }, 'Buat database'))),
      daftar('Container', 'container', c.gagal, wadah, (x) => h('li', { kunci: x.nama }, h('div.utama-baris', null, h('a.nama', { href: '#/container/' + en(x.nama) }, x.nama)), h('div.kanan', null, statusWadah(x))),
        () => kosong('Belum ada container', 'Untuk program siap pakai dari Docker Hub, misalnya Uptime Kuma atau Redis.', h('a.tombol', { href: '#/container/baru' }, 'Buat container'))),
    ].filter(Boolean));
  },
  tahan: menyeret, // selama widget digeser, tampilannya tidak diganti data baru
  pasca: (akar, { s, g }) => {
    if (g.gagal) return;
    // Titik terakhir memakai angka yang sama dengan meteran di atasnya.
    const kini = new Date(s.waktu) / 1000, tambah = (l, v) => (kini > g.waktu.at(-1) ? [...l, v] : l), laju = (k) => s.jaringan.reduce((n, j) => n + j[k], 0);
    const a = akar.querySelector('#g-pakai'), b = akar.querySelector('#g-jaringan'), t = tambah(g.waktu, kini);
    if (a) {
      if (!a.firstChild) a.append(gPakai = grafik({ judul: 'CPU dan RAM', puncak: 100, tulis: tulisPersen, seri: [{ nama: 'CPU' }, { nama: 'RAM' }] }));
      gPakai.perbarui(t, [tambah(g.cpu_persen, s.cpu.persen), tambah(g.ram_persen, s.ram.persen)]);
    }
    if (b) {
      if (!b.firstChild) b.append(gJaringan = grafik({ judul: 'Jaringan', tulis: tulisLaju, seri: [{ nama: 'Unduh' }, { nama: 'Unggah' }] }));
      gJaringan.perbarui(t, [tambah(g.turun_bps, laju('turun_bps')), tambah(g.naik_bps, laju('naik_bps'))]);
    }
  },
};

// ---- container ----

const urut = (c) => ({ gagal: 0, jalan: 1 }[c.keadaan] ?? 2);
const kataWadah = { jalan: 'Jalan', berhenti: 'Berhenti', dibuat: 'Belum dinyalakan', jeda: 'Dijeda' };
const statusWadah = (c) => status(c.keadaan, c.keadaan === 'gagal' ? `Gagal, kode ${c.kode_keluar}` : kataWadah[c.keadaan] || c.keadaan);
const pilahWadah = (di) => pilahan('Bagian container', [['container', 'Container'], ['image', 'Image']], di);

async function aksiWadah(e, nama, aksi) {
  await kerjakan(e.currentTarget, async () => {
    await minta('POST', `container/${en(nama)}/aksi`, { aksi });
    segarkan();
  });
}
const tombolWadah = (c) => (c.keadaan === 'jalan'
  ? tombol('Hentikan', (e) => aksiWadah(e, c.nama, 'henti'), { ikon: 'henti', jenis: 'ringkas', 'aria-label': 'Hentikan ' + c.nama })
  : tombol('Nyalakan', (e) => aksiWadah(e, c.nama, 'mulai'), { ikon: 'mulai', jenis: 'ringkas', 'aria-label': 'Nyalakan ' + c.nama }));

const container = {
  judul: 'Container', ikon: 'container', jeda: 10000,
  muat: () => ambil('container', 2000),
  tampil: ({ container: l }) => [
    kepala('Container', h('a.tombol.utama', { href: '#/container/baru' }, ikon('tambah'), 'Buat container')),
    pilahWadah('container'),
    l.length ? h('ul.daftar.kotak', null, l.map((c) => h('li', { kunci: c.nama }, h('div.utama-baris', null, h('a.nama', { href: '#/container/' + en(c.nama) }, c.nama),
      h('div.ket', null, statusWadah(c), h('span', null, imagePendek(c.image)), c.keadaan === 'jalan' && c.port.map(tautanPort))),
      h('div.kanan', null, c.keadaan === 'jalan' && h('div.ukur.boleh-hilang', null, h('div', null, ukuran(c.memori)), h('div', null, `CPU ${persen(c.cpu_persen)}`)), tombolWadah(c)))))
      : kosong('Belum ada container', 'Container adalah aplikasi yang berjalan terpisah dari sistem, jadi mudah dipasang dan mudah dibuang.', h('a.tombol.utama', { href: '#/container/baru' }, 'Buat container pertama')),
  ],
  lembar: (kunci, tutup) => (kunci === 'baru' ? lembarWadahBaru(tutup) : lembarWadah(kunci, tutup)),
};

function lembarWadah(nama, tutup) {
  const L = lembar(nama, { tutup });
  L.hidupkan(async () => {
    const [{ container: l }, r, log, d] = await Promise.all([ambil('container', 2000), minta('GET', 'container/' + en(nama)), coba(minta('GET', `container/${en(nama)}/log?baris=200`)), coba(ambil('alamat', 15000))]);
    const c = l.find((x) => x.nama === nama) || { ...r, port: [], memori: 0, cpu_persen: 0 }, env = Object.entries(r.env || {});
    const aksi = async (e, a) => { await aksiWadah(e, nama, a); L.segarkan(); };
    return [
      h('div.deret', null, c.keadaan === 'jalan'
        ? [tombol('Hentikan', (e) => aksi(e, 'henti'), { ikon: 'henti' }), tombol('Mulai ulang', (e) => aksi(e, 'ulang'), { ikon: 'ulang' })]
        : tombol('Nyalakan', (e) => aksi(e, 'mulai'), { ikon: 'mulai', jenis: 'utama' }),
        tombol('Hapus', (e) => hapusWadah(e, nama, L), { ikon: 'hapus', jenis: 'hapus' })),
      h('dl.rinci', null,
        h('dt', null, 'Keadaan'), h('dd', null, statusWadah(c), r.kehabisan_memori && ' karena kehabisan memori', r.galat && h('div.kecil', null, r.galat)),
        c.keadaan === 'jalan' && [h('dt', null, 'Menyala'), h('dd', null, waktu(r.mulai)), h('dt', null, 'Pemakaian'), h('dd', null, `${ukuran(c.memori)}` + (r.memori_maks ? ` dari batas ${ukuran(r.memori_maks)}` : ', tanpa batas') + `, CPU ${persen(c.cpu_persen)}`)],
        h('dt', null, 'Image'), h('dd', null, imagePendek(r.image)),
        c.port.length > 0 && [h('dt', null, 'Port'), h('dd', null, h('ul', null, c.port.map((p) => h('li', null, c.keadaan === 'jalan' ? tautanPort(p) : p)))), c.port.some((p) => p.endsWith('/tcp')) && barisInternet(d, 'container', nama)],
        r.volume?.length > 0 && [h('dt', null, 'Data'), h('dd', null, h('ul', null, r.volume.map((v) => h('li', null, h('code', null, v)))))],
        env.length > 0 && [h('dt', null, 'Variabel'), h('dd', null, h('ul', null, env.map(([k, v]) => h('li', null, h('code', null, `${k}=${v}`)))))],
        h('dt', null, 'Saat STB menyala'), h('dd', null, r.otomatis ? 'ikut menyala sendiri' : 'tidak ikut menyala')),
      h('section.bagian', null, h('div.judul', null, h('h3', null, 'Log')), log.gagal ? kotakGalat(log.gagal) : kotakLog(log.log, 'Log container')),
    ];
  }, 4000);
  return L;
}

async function hapusWadah(e, nama, L) {
  const t = e.currentTarget;
  if (!(await tanya({ judul: `Hapus container ${nama}?`, isi: 'Container dihentikan lalu dihapus. Data di volume dan folder /srv tetap ada, jadi container bisa dibuat lagi dengan data yang sama.', ya: 'Hapus container', jenis: 'bahaya' }))) return;
  await kerjakan(t, async () => {
    await minta('DELETE', 'container/' + en(nama));
    L.tutup();
    segarkan();
    kabar('selesai', `Container ${nama} dihapus`);
  });
}

const contohWadah = [
  { nama: 'situs', label: 'Nginx', ket: 'Web statis dari folder /srv/situs', image: 'nginx:alpine', port: [['8080', '80']], volume: [['/srv/situs', '/usr/share/nginx/html', true]], memori: 64 },
  { nama: 'pantau', label: 'Uptime Kuma', ket: 'Memantau situs dan memberi kabar', image: 'louislam/uptime-kuma:1', port: [['3001', '3001']], volume: [['pantau-data', '/app/data', false]], memori: 256 },
  { nama: 'adminer', label: 'Adminer', ket: 'Mengelola database lewat browser', image: 'adminer:latest', port: [['8081', '8080']], env: [['ADMINER_DEFAULT_SERVER', 'host.containers.internal']], memori: 128 },
  { nama: 'redis', label: 'Redis', ket: 'Penyimpanan cepat untuk aplikasi', image: 'redis:7-alpine', port: [['6379', '6379']], volume: [['redis-data', '/data', false]], memori: 64 },
];

function lembarWadahBaru(tutup) {
  const L = lembar('Container baru', { tutup, keras: true });
  const nama = kolom({ name: 'nama', required: true, placeholder: 'situs' }), image = kolom({ name: 'image', required: true, placeholder: 'nginx:alpine' });
  const port = barisGanda('Port', 'Kiri: port yang dibuka di STB. Kanan: port di dalam container.', ['Port di STB', '8080'], ['Port di container', '80'], '→', { angka: true });
  const data = barisGanda('Penyimpanan data', 'Kiri: nama bebas, atau folder di dalam /srv. Kanan: folder di dalam container. Data ini tetap ada walau container dihapus.', ['Nama atau folder di STB', 'data'], ['Folder di container', '/data'], '→');
  const env = barisGanda('Variabel', 'Pengaturan yang dibaca aplikasi, misalnya zona waktu atau alamat database.', ['Nama variabel', 'TZ'], ['Nilai', 'Asia/Jakarta'], '=');
  const memori = pilih({ name: 'memori' }, [[64, '64 MB'], [128, '128 MB'], [256, '256 MB'], [512, '512 MB'], [1024, '1 GB'], [0, 'Tanpa batas']], 256);
  const cpu = pilih({ name: 'cpu' }, [[0, 'Tanpa batas'], [0.5, 'Setengah inti'], [1, '1 inti'], [2, '2 inti']], 0);
  const perintah = h('textarea', { name: 'perintah', spellcheck: 'false', autocapitalize: 'none', rows: 3 });
  const pakai = (c, el) => {
    nama.value = c.nama;
    image.value = c.image;
    port.atur(c.port);
    data.atur(c.volume);
    env.atur(c.env);
    memori.value = c.memori;
    for (const b of el.parentElement.children) b.setAttribute('aria-pressed', String(b === el));
  };
  L.isi(formulir([
    h('div.ruang', null, h('span.label', null, 'Mulai dari contoh'), h('div.contoh', null, contohWadah.map((c) => h('button', { type: 'button', 'aria-pressed': 'false', onclick: (e) => pakai(c, e.currentTarget) }, h('strong', null, c.label), h('small', null, c.ket))))),
    ruang('Nama', nama, 'Huruf, angka, dan tanda hubung.'),
    ruang('Image', image, 'Dari Docker Hub atau alamat lengkap seperti ghcr.io/nama/aplikasi:1.0. Harus tersedia untuk arm64.'),
    port.el, data.el, env.el,
    ruang('Batas memori', memori, 'Container dihentikan kalau melewati batas, supaya STB tidak ikut macet.'),
    h('label.centang', null, h('input', { type: 'checkbox', name: 'otomatis', checked: true }), 'Nyalakan lagi sendiri setelah gagal atau STB menyala ulang'),
    h('details.lanjut', null, h('summary', null, 'Pengaturan lanjutan'), h('div.isian', null, ruang('Batas CPU', cpu), ruang('Perintah pengganti', perintah, 'Satu kata per baris. Biasanya tidak perlu diisi.'))),
  ], async (f) => {
    const t = await minta('POST', 'container', {
      nama: nama.value.trim(), image: image.value.trim(), port: port.nilai().map(([a, b]) => `${a}:${b}`), volume: data.nilai().map(([a, b, ro]) => `${a}:${b}${ro ? ':ro' : ''}`),
      env: Object.fromEntries(env.nilai()), memori_mb: Number(memori.value), cpu: Number(cpu.value), otomatis: f.has('otomatis'), perintah: perintah.value.split('\n').map((s) => s.trim()).filter(Boolean),
    });
    pantau(t);
    L.tutup();
  }, 'Buat dan nyalakan', { kaki: L.kaki }));
  nama.focus();
  return L;
}

const image = {
  judul: 'Image', induk: 'container', jeda: 20000,
  muat: () => ambil('image', 2000),
  tampil: ({ image: l }) => {
    const bebas = l.filter((x) => !x.dipakai);
    return [
      kepala('Container', [bebas.length > 0 && tombol('Bersihkan', bersihkanImage, { ikon: 'hapus' }), tombol('Unduh image', unduhImage, { ikon: 'unduh', jenis: 'utama' })]),
      pilahWadah('image'),
      h('p.antara', null, l.length ? `${l.length} image memakai ${ukuran(l.reduce((n, x) => n + x.ukuran, 0))}. ` + (bebas.length ? `${bebas.length} tidak dipakai container mana pun.` : 'Semuanya sedang dipakai.') : 'Image adalah berkas aplikasi yang dipakai untuk membuat container.'),
      l.length ? h('ul.daftar.kotak', null, l.map((x) => h('li', { kunci: x.id }, h('div.utama-baris', null, h('span.nama', null, x.nama[0] ? imagePendek(x.nama[0]) : 'tanpa nama'),
        h('div.ket', null, h('span', null, ukuran(x.ukuran)), h('span', null, x.dipakai ? `dipakai ${x.dipakai} container` : 'tidak dipakai'))),
        h('div.kanan', null, x.nama[0] && !x.nama[0].includes('@') && tombol('Perbarui', (e) => kerjakan(e.currentTarget, async () => pantau(await minta('POST', 'image', { image: x.nama[0] }))), { jenis: 'ringkas', 'aria-label': 'Perbarui ' + x.nama[0] }),
          !x.dipakai && h('button.bulat', { type: 'button', 'aria-label': `Hapus image ${x.nama[0] || x.id}`, onclick: (e) => hapusImage(e, x) }, ikon('hapus'))))))
        : kosong('Belum ada image', 'Image terunduh sendiri saat container dibuat.'),
    ];
  },
};
async function hapusImage(e, x) {
  const t = e.currentTarget, nama = x.nama[0] || x.id;
  if (await tanya({ judul: 'Hapus image ini?', isi: `${imagePendek(nama)} dihapus dari STB. Bisa diunduh lagi kapan saja.`, ya: 'Hapus image', jenis: 'bahaya' })) await kerjakan(t, async () => { await minta('DELETE', 'image', { image: nama }); segarkan(); });
}
async function bersihkanImage(e) {
  const t = e.currentTarget;
  if (await tanya({ judul: 'Bersihkan image?', isi: 'Semua image yang tidak dipakai container mana pun akan dihapus. Bisa diunduh lagi kapan saja.', ya: 'Bersihkan', jenis: 'bahaya' })) {
    await kerjakan(t, async () => { const r = await minta('POST', 'image/bersihkan'); segarkan(); kabar('selesai', r.pesan, `Lega ${ukuran(r.ukuran)}`); });
  }
}
function unduhImage() {
  const L = lembar('Unduh image', { keras: true }), k = kolom({ name: 'image', placeholder: 'nginx:alpine' });
  L.isi(formulir(ruang('Nama image', k, 'Kalau image sudah ada, yang diunduh hanya pembaruannya. Container yang sedang jalan tetap memakai versi lama sampai dibuat ulang.'), async () => {
    pantau(await minta('POST', 'image', { image: k.value.trim() }));
    L.tutup();
  }, 'Unduh', { kaki: L.kaki }));
  k.focus();
}

// ---- layanan ----

const kataUnit = { jalan: 'Jalan', mati: 'Mati', gagal: 'Gagal', 'tidak terpasang': 'Belum terpasang' };
const statusUnit = (x) => status(x.keadaan.replace(' ', '-'), kataUnit[x.keadaan] || x.keadaan);
async function aksiUnit(e, x, aksi) {
  const t = e.currentTarget;
  if (aksi === 'henti' && !(await tanya({ judul: `Hentikan ${x.nama}?`, isi: x.unit === 'mariadb.service' ? 'Semua aplikasi yang memakai database akan berhenti bekerja sampai dinyalakan lagi.' : 'Bisa dinyalakan lagi kapan saja dari halaman ini.', ya: 'Hentikan', jenis: 'bahaya' }))) return;
  await kerjakan(t, async () => { await minta('POST', `layanan/${en(x.unit)}/aksi`, { aksi }); segarkan(); });
}
const layanan = {
  judul: 'Layanan', ikon: 'layanan', jeda: 10000,
  muat: () => ambil('layanan', 2000),
  tampil: ({ layanan: l }) => [
    kepala('Layanan', null, 'Program yang berjalan langsung di STB. Layanan lain muncul di sini kalau sedang gagal.'),
    h('ul.daftar.kotak', null, l.map((x) => h('li', { kunci: x.unit }, h('div.utama-baris', null, h('a.nama', { href: '#/layanan/' + en(x.unit) }, x.nama),
      h('div.ket', null, statusUnit(x), x.memori > 0 && h('span', null, ukuran(x.memori)), h('span', null, x.unit))),
      h('div.kanan', null, x.keadaan === 'mati' || x.keadaan === 'gagal' ? tombol('Nyalakan', (e) => aksiUnit(e, x, 'mulai'), { ikon: 'mulai', jenis: 'ringkas', 'aria-label': 'Nyalakan ' + x.nama }) : null)))),
  ],
  lembar: (unit, tutup) => {
    const L = lembar('Layanan', { tutup });
    L.hidupkan(async () => {
      const [{ layanan: l }, log] = await Promise.all([ambil('layanan', 2000), coba(minta('GET', `layanan/${en(unit)}/log?baris=200`))]), x = l.find((y) => y.unit === unit);
      if (!x) throw Object.assign(new Error('Layanan tidak ada.'), { status: 404 });
      const aksi = async (e, a) => { await aksiUnit(e, x, a); L.segarkan(); };
      return [h('h3', null, x.nama), h('div.deret', { gaya: { 'margin-top': '.75rem' } }, x.keadaan === 'jalan' ? [tombol('Mulai ulang', (e) => aksi(e, 'ulang'), { ikon: 'ulang' }), x.boleh_henti && tombol('Hentikan', (e) => aksi(e, 'henti'), { ikon: 'henti' })] : x.keadaan !== 'tidak terpasang' && tombol('Nyalakan', (e) => aksi(e, 'mulai'), { ikon: 'mulai', jenis: 'utama' })),
        h('dl.rinci', null, h('dt', null, 'Keadaan'), h('dd', null, statusUnit(x)), h('dt', null, 'Nama unit'), h('dd', null, h('code', null, x.unit)), x.memori > 0 && [h('dt', null, 'Memori'), h('dd', null, ukuran(x.memori))], h('dt', null, 'Saat STB menyala'), h('dd', null, x.otomatis ? 'ikut menyala sendiri' : 'menyala kalau dibutuhkan')),
        h('section.bagian', null, h('div.judul', null, h('h3', null, 'Log')), log.gagal ? kotakGalat(log.gagal) : kotakLog(log.log, 'Log layanan'))];
    }, 5000);
    return L;
  },
};

// ---- API & MCP ----

const izinnya = [['baca', 'Lihat saja', 'Melihat keadaan, daftar, dan log. Tidak bisa mengubah apa pun.'], ['kelola', 'Kelola', 'Membuat, menyalakan, dan mencadangkan. Tidak bisa menghapus.'], ['penuh', 'Penuh', 'Semua hal, termasuk menghapus dan mematikan STB.']];
const namaIzin = Object.fromEntries(izinnya.map(([k, t]) => [k, t]));
const lencana = (k) => h('span.izin.' + k, null, namaIzin[k]);
// Klien API dan MCP menolak sertifikat buatan sendiri, jadi contohnya memakai HTTPS hanya kalau sertifikatnya tepercaya.
const jsonMCP = (t) => JSON.stringify({ mcpServers: { azzurapanel: { type: 'http', url: dasar() + '/mcp', headers: { Authorization: 'Bearer ' + t } } } }, null, 2);

const api = {
  judul: 'API & MCP', ikon: 'api', jeda: 30000,
  muat: async () => { const [t, o] = await Promise.all([ambil('token', 2000), ambil('operasi', 3600000)]); return { t: t.token, o: o.operasi }; },
  tampil: ({ t, o }) => {
    const grup = {};
    for (const x of o) (grup[x.id.split('_')[0]] ??= []).push(x);
    return [
      kepala('API & MCP', tombol('Buat token', tokenBaru, { ikon: 'tambah', jenis: 'utama' }), 'Lewat MCP, asisten AI bisa mengelola server ini. Lewat API, skrip dan aplikasi lain bisa melakukan hal yang sama. Keduanya memakai token.'),
      h('section', null, t.length ? h('ul.daftar.kotak', null, t.map((x) => h('li', { kunci: x.id }, h('div.utama-baris', null, h('span.nama', null, x.nama), h('div.ket', null, lencana(x.izin), h('span', null, x.terakhir ? 'dipakai ' + lalu(x.terakhir) : 'belum pernah dipakai'), h('span', null, !x.habis ? 'tanpa batas waktu' : new Date(x.habis) > new Date() ? 'berlaku sampai ' + tanggal(x.habis) : 'sudah kedaluwarsa'))),
        h('div.kanan', null, tombol('Cabut', (e) => cabutToken(e, x), { jenis: 'ringkas hapus', 'aria-label': 'Cabut token ' + x.nama })))))
        : kosong('Belum ada token', 'Buat satu token untuk tiap asisten atau aplikasi, jadi bisa dicabut satu per satu.', tombol('Buat token pertama', tokenBaru, { jenis: 'utama' }))),
      h('section.bagian', null, h('div.judul', null, h('h2', null, 'Alamat')), h('div.kotak.isi-kotak.kunci-nilai', null, h('div', null, h('span.label', null, 'MCP'), salin(dasar() + '/mcp')), h('div', null, h('span.label', null, 'API'), salin(dasar() + '/api/v1')),
        h('div', null, h('span.label', null, 'Contoh memanggil API'), salin(`curl -H "Authorization: Bearer TOKEN_KAMU" ${dasar()}/api/v1/sistem`)),
        h('p.kecil.redup', null, 'Dokumen lengkap untuk Postman, n8n, atau pembuat kode: ', h('a', { href: '/api/v1/openapi.json', target: '_blank', rel: 'noopener' }, 'openapi.json')))),
      h('section.bagian', null, h('div.judul', null, h('h2', null, `Kemampuan (${o.length})`)), h('p.antara', null, 'Daftar yang sama berlaku untuk API dan MCP. Yang bisa dipakai tergantung izin tokennya.'),
        Object.entries(grup).map(([g, l]) => h('div.operasi.kotak', { gaya: { 'margin-bottom': '.75rem' }, kunci: g }, l.map((x) => h('details', { kunci: x.id }, h('summary', null, h('span', null, x.judul), h('code', null, `${x.metode} ${x.jalur}`), lencana(x.izin)),
          h('div.rincian', null, h('p', null, x.ket), h('p.kecil.redup', null, 'Nama tool MCP: ', h('code', null, x.id)), x.isian.length > 0 && h('dl', null, x.isian.map((q) => [h('dt', null, h('code', null, q.nama), q.wajib ? ' (wajib)' : ''), h('dd', null, q.ket)])))))))),
    ];
  },
};

function tokenBaru() {
  const L = lembar('Token baru', { keras: true }), nama = kolom({ name: 'nama', placeholder: 'Asisten di laptop', maxlength: 40, autocapitalize: 'sentences' });
  L.isi(formulir([ruang('Nama', nama, 'Supaya nanti ingat token ini dipakai di mana.'), radio('izin', 'Boleh melakukan apa?', izinnya, 'kelola'),
    ruang('Masa berlaku', pilih({ name: 'hari' }, [[30, '30 hari'], [90, '90 hari'], [365, '1 tahun'], [0, 'Tanpa batas']], 365))], async (f) => {
    const r = await minta('POST', 'token', { nama: nama.value, izin: f.get('izin'), hari: Number(f.get('hari')) });
    segarkan();
    L.kaki(tombol('Sudah saya simpan', L.tutup, { jenis: 'utama' }));
    L.isi(h('p.redup', { gaya: { 'margin-bottom': '1rem' } }, 'Simpan sekarang. Setelah lembar ini ditutup, token tidak bisa dilihat lagi. Siapa pun yang memegangnya bisa memakai server ini.'),
      h('div.kunci-nilai', null, h('div', null, h('span.label', null, 'Token'), salin(r.token, 'Salin token')),
        h('div', null, h('span.label', null, 'Alamat MCP'), salin(dasar() + '/mcp', 'Salin alamat MCP')),
        h('div', null, h('span.label', null, 'Contoh isi berkas pengaturan aplikasi MCP'), salin(jsonMCP(r.token), 'Salin pengaturan'))));
  }, 'Buat token', { kaki: L.kaki }));
  nama.focus();
}
async function cabutToken(e, x) {
  const t = e.currentTarget;
  if (await tanya({ judul: `Cabut token ${x.nama}?`, isi: 'Asisten atau aplikasi yang memakainya langsung tidak bisa masuk lagi.', ya: 'Cabut token', jenis: 'bahaya' })) await kerjakan(t, async () => { await minta('DELETE', 'token/' + en(x.id)); segarkan(); });
}

// ---- riwayat ----

const riwayat = {
  judul: 'Riwayat', ikon: 'riwayat', jeda: 15000,
  muat: () => ambil('riwayat?jumlah=150', 2000),
  tampil: ({ riwayat: l }) => [
    kepala('Riwayat', null, 'Semua perubahan, termasuk yang dilakukan asisten lewat MCP.'),
    l.length ? h('ul.daftar.kotak', null, l.map((c) => h('li', { kunci: c.waktu }, h('div.utama-baris', null, h('span.nama', null, c.aksi), ' ', c.hasil === 'gagal' && status('gagal', 'Gagal'),
      h('div.ket', null, c.isian && h('span', null, c.isian), c.alasan && h('span', null, c.alasan))),
      h('div.ukur', null, h('div', null, waktu(c.waktu)), h('div', null, ({ web: 'lewat panel', api: 'lewat API', mcp: 'lewat MCP', otomatis: 'jadwal', plugin: 'lewat plugin', ssh: 'lewat SSH' }[c.lewat] || c.lewat) + (c.lewat === 'api' || c.lewat === 'mcp' ? ', ' + c.pelaku : ''))))))
      : kosong('Belum ada catatan', 'Setiap perubahan akan tercatat di sini.'),
  ],
};

// ---- pengaturan ----

const pengaturan = {
  judul: 'Pengaturan', ikon: 'pengaturan',
  muat: () => ambil('setelan', 0),
  tampil: (s) => {
    const jamnya = pilih({ name: 'jam' }, Array.from({ length: 24 }, (_, i) => [i, `${String(i).padStart(2, '0')}.00`]), s.cadangan_jam), simpan = pilih({ name: 'simpan' }, [3, 7, 14, 30].concat([3, 7, 14, 30].includes(s.cadangan_simpan) ? [] : s.cadangan_simpan).map((n) => [n, `${n} hari terakhir`]), s.cadangan_simpan);
    const host = kolom({ name: 'host', nilai: s.host_tambahan.join(', '), placeholder: 'panel.rumah.net' });
    const kirim = async (ubah) => { Object.assign(s, await minta('PUT', 'setelan', { cadangan_aktif: s.cadangan_aktif, cadangan_jam: s.cadangan_jam, cadangan_simpan: s.cadangan_simpan, host_tambahan: s.host_tambahan, ...ubah })); segarkan(); kabar('selesai', 'Pengaturan disimpan'); };
    const lama2 = kolomSandi({ name: 'lama', autocomplete: 'current-password' }), baru = kolomSandi({ name: 'baru', autocomplete: 'new-password' });
    const versi = h('section.bagian', null, h('div.judul', null, h('h2', null, 'Pembaruan panel')), kartuVersi());
    return [
      kepala('Pengaturan'),
      info.pembaruan && versi, // didahulukan kalau ada yang baru
      hidup('database') && h('section.bagian', null, h('div.judul', null, h('h2', null, 'Cadangan harian')), h('div.kotak.isi-kotak', null, formulir([h('label.centang', null, h('input', { type: 'checkbox', name: 'aktif', checked: s.cadangan_aktif }), 'Cadangkan semua database tiap hari'),
        h('div.dua.rapat', null, ruang('Mulai pukul', jamnya), ruang('Simpan', simpan))], (f) => kirim({ cadangan_aktif: f.has('aktif'), cadangan_jam: Number(jamnya.value), cadangan_simpan: Number(simpan.value) }), 'Simpan jadwal'))),
      h('section.bagian', null, h('div.judul', null, h('h2', null, 'Tampilan')), h('div.kotak.isi-kotak.isian', null,
        h('div', null, h('div.pilah', { role: 'group', 'aria-label': 'Tema' }, [['', 'Ikuti perangkat'], ['terang', 'Terang'], ['gelap', 'Gelap']].map(([k, t]) => h('button', { type: 'button', 'aria-pressed': String(k === temaKini()), onclick: (e) => {
          pakaiTema(k);
          for (const b of e.currentTarget.parentElement.children) b.setAttribute('aria-pressed', String(b === e.currentTarget));
        } }, t)))),
        h('p.redup', null, 'Gambar latar dan susunan widget di Ringkasan disimpan di browser ini, jadi tiap perangkat bisa berbeda.'),
        h('div.deret', null, tombol('Ganti latar', bukaLatar, { ikon: 'latar' }), tombol('Atur widget', () => { aturWidget(true); location.hash = '#/ringkasan'; }, { ikon: 'widget' })))),
      h('section.bagian', null, h('div.judul', null, h('h2', null, 'Sandi panel')), h('div.kotak.isi-kotak', null, formulir([kolom({ name: 'nama', nilai: 'admin', autocomplete: 'username', hidden: true, type: 'text' }), ruang('Sandi sekarang', lama2), ruang('Sandi baru', baru, 'Minimal 8 huruf atau angka, dan minimal 12 kalau panel dibuka ke internet. Perangkat lain yang sedang masuk akan dikeluarkan.')], async () => {
        const r = await minta('POST', 'sandi', { lama: lama2.value, baru: baru.value });
        lama2.value = baru.value = '';
        info.sandi_kuat = r.sandi_kuat;
        kabar('selesai', r.pesan);
      }, 'Ganti sandi'))),
      h('section.bagian', null, h('div.judul', null, h('h2', null, 'Alamat tambahan')), h('div.kotak.isi-kotak', null, formulir(ruang('Nama domain', host, 'Isi kalau panel dibuka lewat nama yang diatur sendiri, misalnya Tailscale. Yang dibuat di halaman Domain tidak perlu ditulis di sini. Pisahkan dengan koma.'), () => kirim({ host_tambahan: host.value.toLowerCase().split(/[\s,]+/).filter(Boolean) }), 'Simpan alamat'))),
      !info.pembaruan && versi,
      h('section.bagian', null, h('div.judul', null, h('h2', null, 'STB')), h('div.kotak.isi-kotak.isian', null, h('p.redup', null, 'Container dan database ikut berhenti sebentar saat STB dinyalakan ulang.'), h('div.deret', null, tombol('Nyalakan ulang', (e) => daya(e, 'mulai-ulang'), { ikon: 'ulang' }), tombol('Matikan', (e) => daya(e, 'matikan'), { ikon: 'daya', jenis: 'hapus' }), tombol('Keluar dari panel', keluar, { ikon: 'keluar' })))),
      h('section.bagian', null, h('div.judul', null, h('h2', null, 'Panduan penyiapan')), h('div.kotak.isi-kotak.isian', null, h('p.redup', null, 'Memilih fitur, mengecek STB, mengatur cadangan, membuat aplikasi atau database pertama, dan membuat token, langkah demi langkah.'), h('div', null, tombol('Buka panduan', () => dispatchEvent(new CustomEvent('panduan')), { ikon: 'kanan' })))),
    ];
  },
};
async function daya(e, aksi) {
  const t = e.currentTarget, mati = aksi === 'matikan';
  if (!(await tanya({ judul: mati ? 'Matikan STB?' : 'Nyalakan ulang STB?', isi: mati ? 'Semua container dan database berhenti. Untuk menyalakannya lagi, tekan tombol di STB atau cabut pasang adaptornya.' : 'Panel, container, dan database tidak bisa dibuka selama sekitar satu menit.', ya: mati ? 'Matikan' : 'Nyalakan ulang', jenis: mati ? 'bahaya' : 'utama' }))) return;
  await kerjakan(t, async () => { const r = await minta('POST', 'sistem/daya', { aksi }); kabar('selesai', r.pesan, null, 15000); });
}
export const keluar = (e) => kerjakan(e.currentTarget, async () => { await minta('POST', 'keluar'); dispatchEvent(new CustomEvent('keluar')); });

const lainnya = {
  judul: 'Lainnya', ikon: 'lainnya', muat: async () => ({}),
  tampil: () => [kepala('Lainnya'), h('ul.daftar.kotak', null, ['aplikasi', 'database', 'container', 'domain', ...menuTambahan(), 'plugin', 'layanan', 'api', 'riwayat', 'pengaturan'].filter((k) => hidup(k) && !menuBawah().includes(k)).map((k) => h('li', { kunci: k }, h('div.utama-baris.deret', { gaya: { 'align-items': 'center', 'min-height': '32px' } }, ikon(halaman[k].ikon || k), h('a.nama', { href: '#/' + k }, halaman[k].judul)), ikon('kanan')))),
    h('p.kecil.redup', { gaya: { margin: '1rem 0' } }, `AzzuraPanel ${info.versi} di ${info.host}`), tombol('Keluar dari panel', keluar, { ikon: 'keluar' })],
};

export const halaman = { ringkasan, ...halamanAplikasi, container, image, ...halamanDatabase, ...halamanDomain, layanan, ...halamanPlugin, ...halamanTambahan, api, riwayat, pengaturan, lainnya };

// menuTambahan memberi halaman milik plugin yang sedang aktif dan punya tempat sendiri di menu.
// Halaman yang punya induk tidak ikut: ia dibuka dari halaman induknya.
export const menuTambahan = () => Object.keys(halamanTambahan).filter((k) => !halaman[k].induk && terpasang(halaman[k].plugin));

// ---- masuk ----

export function gerbang(selesai) {
  const sandi = kolomSandi({ name: 'sandi', autocomplete: 'current-password', required: true });
  const el = h('main.gerbang', null, h('div.kartu', null, gambarSTB(), h('h1', null, 'Masuk ke AzzuraPanel'), h('p.antar', null, 'Server STB kamu ada di balik pintu ini.'),
    formulir([h('input', { type: 'text', name: 'nama', autocomplete: 'username', value: 'admin', hidden: true }), ruang('Sandi', sandi)], async () => { await minta('POST', 'masuk', { sandi: sandi.value }); await selesai(); }, 'Masuk')));
  setTimeout(() => sandi.focus(), 0);
  return el;
}
