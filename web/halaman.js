// Isi setiap halaman. Tiap halaman punya muat (mengambil data) dan tampil (menyusun tampilannya).
import { aturIkutZonaSTB, ikutZonaSTB, lokal, tj, tjs, zonaPerangkat } from './bahasa.js';
import { angka, h, ikon, lalu, lama, persen, pukul, tanggal, tombol, ukuran, waktu } from './dom.js';
import { halamanAplikasi, statusApp, urutApp } from './aplikasi.js';
import { bagianPakai, barisGanda, coba, en, gambarSTB, hidup, imagePendek, kepala, kosong, kotakLog, menuBawah, pakaiRAM, pemilihBahasa, pilahan, status, tautanPort, terpasang } from './bagian.js';
import { cadanganTerakhir, halamanDatabase, kunciDB, tautanDB } from './database.js';
import { alamatPanel as dasar, barisInternet, halamanDomain, kartuOnline } from './domain.js';
import { grafik, tulisLaju, tulisPersen } from './grafik.js';
import { ambil, formulir, info, kabar, kenali, kerjakan, kolom, kolomSandi, kotakGalat, lembar, minta, pantau, pilih, radio, ruang, salin, segarkan, tanya } from './inti.js';
import { aturWidget, bukaLatar, menyeret, pakaiTema, papan, temaKini, widgetJam, widgetTanggal } from './meja.js';
import { halamanPlugin, kartuVersi } from './plugin.js';
import { halamanTambahan } from './tambahan.js';
import { halamanTerminal } from './terminal.js';

// ---- ringkasan ----

let rentang = '1jam';
let gPakai, gJaringan;

// takar adalah widget kecil: cincin yang terisi sesuai pemakaian, dengan angkanya di tengah.
function takar(k, judul, nilai, isi, ket, tingkat = '') {
  return { k, judul, kelas: 'takar' + (tingkat && '.' + tingkat), kepala: tingkat && ikon('awas'), isi: [
    h('div.cincin', { role: 'img', 'aria-label': `${judul} ${nilai}` + ({ awas: tj(', perlu diperhatikan'), bahaya: tj(', gawat') }[tingkat] || '') },
      h('svg', { viewBox: '0 0 36 36', 'aria-hidden': 'true' }, h('circle.jalur', { cx: 18, cy: 18, r: 15.5 }), h('circle.terisi', { cx: 18, cy: 18, r: 15.5, pathLength: 100, 'stroke-dasharray': `${Math.max(1, Math.min(100, isi)).toFixed(1)} 100` })),
      h('strong', null, nilai)),
    h('p.ket', null, ket)] };
}
const tingkatan = (v, awas, bahaya) => (v >= bahaya ? 'bahaya' : v >= awas ? 'awas' : '');

function takarServer({ cpu, ram, disk }) {
  return [
    takar('cpu', 'CPU', persen(cpu.persen), cpu.persen, tj`${cpu.inti} inti` + (cpu.mhz ? `, ${angka(cpu.mhz)} MHz` : '')),
    takar('ram', 'RAM', persen(ram.persen), ram.persen, tj`${ukuran(ram.terpakai)} dari ${ukuran(ram.total)}`, tingkatan(ram.persen, 92, 97)),
    ...disk.map((d) => takar('disk:' + d.tempat, d.tempat === '/' ? tj('Penyimpanan') : d.tempat, persen(d.persen), d.persen, tj`sisa ${ukuran(d.total - d.terpakai)} dari ${ukuran(d.total)}`, tingkatan(d.persen, 85, 95))),
    cpu.suhu_c > 0 && takar('suhu', tj('Suhu'), angka(cpu.suhu_c) + ' °C', cpu.suhu_c, { '': tj('normal'), awas: tj('mulai panas'), bahaya: tj('terlalu panas') }[tingkatan(cpu.suhu_c, 75, 85)], tingkatan(cpu.suhu_c, 75, 85)),
  ];
}

// widgetSpek menulis perangkat keras dan perangkat lunak STB. Isinya nyaris tidak pernah berubah, jadi ikut jawaban yang sama dengan takaran.
function widgetSpek(s) {
  const { cpu, ram, swap, disk } = s;
  const baris = [
    [tj('Model perangkat'), s.model],
    [tj('Prosesor'), [cpu.nama, tj`${cpu.inti} inti`, cpu.arsitektur].filter(Boolean).join(', ')],
    ['RAM', ukuran(ram.total) + (swap.total ? tj`, swap ${ukuran(swap.total)}` : '')],
    [tj('Penyimpanan'), disk.length > 0 && h('ul', null, disk.map((d) => h('li', null, `${ukuran(d.total)} ${d.jenis}, ${d.alat.replace(/^\/dev\//, '')}` + (d.tempat === '/' ? '' : tj` di ${d.tempat}`))))],
    [tj('Sistem operasi'), s.os],
    ['Kernel', s.kernel],
    [tj('Nama host'), s.host],
    ['AzzuraPanel', info.versi],
  ].filter(([, v]) => v);
  return { k: 'spek', judul: tj('Spesifikasi'), u: 'u4', isi: h('dl.rinci', null, baris.map(([k, v]) => [h('dt', null, k), h('dd', null, v)])) };
}

// tujuanMasalah memberi halaman tempat satu masalah bisa dibereskan.
const tujuanMasalah = (x) => (['firewall', 'waf', 'pembaruan'].includes(x.bagian) ? 'plugin/' + x.bagian : x.bagian === 'plugin' && x.judul.startsWith('Plugin ') ? 'katalog' : x.bagian !== 'ringkasan' && halaman[x.bagian] && x.bagian);

const ringkasan = {
  judul: tj('Ringkasan'), ikon: 'ringkasan', jeda: 5000,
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
    const daftar = (judul, ke, galatnya, l, baris, sepi) => hidup(ke) && { k: ke, judul, u: 'u4', kepala: l.length > 0 && h('a', { href: '#/' + ke }, tj('Lihat semua')), isi: galatnya ? kotakGalat(galatnya) : l.length ? h('ul.daftar', null, l.slice(0, 5).map(baris)) : sepi() };
    const pilihRentang = () => h('div.pilah', { role: 'group', 'aria-label': tj('Rentang waktu') }, [['1jam', tj('1 jam')], ['24jam', tj('24 jam')]].map(([k, t]) => h('button', { type: 'button', 'aria-pressed': String(k === rentang), onclick: () => { rentang = k; segarkan(); } }, t)));
    const [cpu, ram, ...takarLain] = takarServer(s);
    return papan([
      { k: 'status', judul: tj('Keadaan STB'), u: 'panjang', kelas: 'sapa', kepala: false, isi: [gambarSTB(tingkat), h('div', null, h('h1', null, l.length ? tj`Ada ${l.length} hal yang perlu dicek` : tj('Semua berjalan normal')),
        h('p', null, tj`${s.host} sudah menyala ${lama(s.nyala_detik)}` + (ip ? tj`, alamatnya ${ip}` : '')),
        info.pembaruan && h('a.baru', { href: '#/pengaturan/pembaruan' }, ikon('unduh'), tj`AzzuraPanel ${info.pembaruan} sudah tersedia`))] },
      l.length > 0 && { k: 'masalah', judul: tj('Perlu dicek'), u: 'lebar', wajib: true, isi: h('ul.masalah', null, l.map((x) => h('li.' + x.tingkat, null, ikon('awas'), h('strong', null, tjs(x.judul)), h('p', null, tjs(x.saran)),
        tujuanMasalah(x) && h('a.tombol.polos.ringkas', { href: '#/' + tujuanMasalah(x) }, tj('Buka ') + (halaman[x.bagian]?.judul || tj('setelan')))))) },
      widgetJam(), widgetTanggal(), cpu, ram,
      { k: 'pakai', judul: tj('CPU dan RAM'), u: 'u4', kepala: pilihRentang(), isi: h('div', { id: 'g-pakai', 'data-tetap': '1' }) },
      { k: 'jaringan', judul: tj('Jaringan'), u: 'u4', kepala: pilihRentang(), isi: h('div', { id: 'g-jaringan', 'data-tetap': '1' }) },
      ...takarLain, widgetSpek(s),
      daftar(tj('Aplikasi'), 'aplikasi', a.gagal, app, (x) => h('li', { kunci: x.nama }, h('div.utama-baris', null, h('a.nama', { href: '#/aplikasi/' + en(x.nama) }, x.nama)), h('div.kanan', null, x.keadaan === 'jalan' && !x.sibuk && h('span.ukur.boleh-hilang', null, ukuran(x.memori)), statusApp(x))),
        () => kosong(tj('Belum ada aplikasi'), tj('Jalankan situs, API, atau bot JavaScript langsung di STB. Paling hemat RAM.'), h('a.tombol', { href: '#/aplikasi/baru' }, tj('Buat aplikasi')))),
      daftar(tj('Database'), 'database', d.gagal, [...(d.database || [])].sort((p, q) => q.ukuran - p.ukuran), (x) => h('li', { kunci: kunciDB(x) }, h('div.utama-baris', null, h('a.nama', { href: tautanDB(x) }, x.nama)), h('div.ukur', null, ukuran(x.ukuran) + ', ' + (akhir(x) ? tj('dicadangkan ') + lalu(akhir(x)) : tj('belum dicadangkan')))),
        () => kosong(tj('Belum ada database'), tj('Buat database MariaDB beserta penggunanya dalam satu langkah.'), h('a.tombol', { href: '#/database/baru' }, tj('Buat database')))),
      daftar(tj('Container'), 'container', c.gagal, wadah, (x) => h('li', { kunci: x.nama }, h('div.utama-baris', null, h('a.nama', { href: '#/container/' + en(x.nama) }, x.nama)), h('div.kanan', null, statusWadah(x))),
        () => kosong(tj('Belum ada container'), tj('Untuk program siap pakai dari Docker Hub, misalnya Uptime Kuma atau Redis.'), h('a.tombol', { href: '#/container/baru' }, tj('Buat container')))),
    ].filter(Boolean));
  },
  tahan: menyeret, // selama widget digeser, tampilannya tidak diganti data baru
  pasca: (akar, { s, g }) => {
    if (g.gagal) return;
    // Titik terakhir memakai angka yang sama dengan meteran di atasnya.
    const kini = new Date(s.waktu) / 1000, tambah = (l, v) => (kini > g.waktu.at(-1) ? [...l, v] : l), laju = (k) => s.jaringan.reduce((n, j) => n + j[k], 0);
    const a = akar.querySelector('#g-pakai'), b = akar.querySelector('#g-jaringan'), t = tambah(g.waktu, kini);
    if (a) {
      if (!a.firstChild) a.append(gPakai = grafik({ judul: tj('CPU dan RAM'), puncak: 100, tulis: tulisPersen, seri: [{ nama: 'CPU' }, { nama: 'RAM' }] }));
      gPakai.perbarui(t, [tambah(g.cpu_persen, s.cpu.persen), tambah(g.ram_persen, s.ram.persen)]);
    }
    if (b) {
      if (!b.firstChild) b.append(gJaringan = grafik({ judul: tj('Jaringan'), tulis: tulisLaju, seri: [{ nama: tj('Unduh') }, { nama: tj('Unggah') }] }));
      gJaringan.perbarui(t, [tambah(g.turun_bps, laju('turun_bps')), tambah(g.naik_bps, laju('naik_bps'))]);
    }
  },
};

// ---- container ----

const urut = (c) => ({ gagal: 0, jalan: 1 }[c.keadaan] ?? 2);
const kataWadah = { jalan: tj('Jalan'), berhenti: tj('Berhenti'), dibuat: tj('Belum dinyalakan'), jeda: tj('Dijeda') };
const statusWadah = (c) => status(c.keadaan, c.keadaan === 'gagal' ? tj`Gagal, kode ${c.kode_keluar}` : kataWadah[c.keadaan] || c.keadaan);
const pilahWadah = (di) => pilahan(tj('Bagian container'), [['container', tj('Container')], ['image', tj('Image')]], di);

async function aksiWadah(e, nama, aksi) {
  await kerjakan(e.currentTarget, async () => {
    await minta('POST', `container/${en(nama)}/aksi`, { aksi });
    segarkan();
  });
}
const tombolWadah = (c) => (c.keadaan === 'jalan'
  ? tombol(tj('Hentikan'), (e) => aksiWadah(e, c.nama, 'henti'), { ikon: 'henti', jenis: 'ringkas', 'aria-label': tj('Hentikan ') + c.nama })
  : tombol(tj('Nyalakan'), (e) => aksiWadah(e, c.nama, 'mulai'), { ikon: 'mulai', jenis: 'ringkas', 'aria-label': tj('Nyalakan ') + c.nama }));

function jumlahPakai(l) {
  const j = l.filter((c) => c.keadaan === 'jalan'), total = (k) => j.reduce((n, c) => n + c[k], 0);
  return j.length > 0 && h('p.antara', { kunci: 'jumlah-pakai' }, tj`${j.length} container jalan, memakai RAM ${ukuran(total('memori'))} dan CPU ${persen(total('cpu_persen'))}.`);
}

const container = {
  judul: tj('Container'), ikon: 'container', jeda: 10000,
  muat: () => ambil('container', 2000),
  tampil: ({ container: l }) => [
    kepala(tj('Container'), h('a.tombol.utama', { href: '#/container/baru' }, ikon('tambah'), tj('Buat container'))),
    pilahWadah('container'),
    jumlahPakai(l),
    l.length ? h('ul.daftar.kotak', null, l.map((c) => h('li', { kunci: c.nama }, h('div.utama-baris', null, h('a.nama', { href: '#/container/' + en(c.nama) }, c.nama),
      h('div.ket', null, statusWadah(c), h('span', null, imagePendek(c.image)), c.keadaan === 'jalan' && h('span.ukur-hp', null, tj`RAM ${pakaiRAM(c)}, CPU ${persen(c.cpu_persen)}`), c.keadaan === 'jalan' && c.port.map(tautanPort))),
      h('div.kanan', null, c.keadaan === 'jalan' && h('div.ukur.boleh-hilang', null, h('div', null, pakaiRAM(c)), h('div', null, tj`CPU ${persen(c.cpu_persen)}`)), tombolWadah(c)))))
      : kosong(tj('Belum ada container'), tj('Container adalah aplikasi yang berjalan terpisah dari sistem, jadi mudah dipasang dan mudah dibuang.'), h('a.tombol.utama', { href: '#/container/baru' }, tj('Buat container pertama'))),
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
        ? [tombol(tj('Hentikan'), (e) => aksi(e, 'henti'), { ikon: 'henti' }), tombol(tj('Mulai ulang'), (e) => aksi(e, 'ulang'), { ikon: 'ulang' })]
        : tombol(tj('Nyalakan'), (e) => aksi(e, 'mulai'), { ikon: 'mulai', jenis: 'utama' }),
        tombol(tj('Hapus'), (e) => hapusWadah(e, nama, L), { ikon: 'hapus', jenis: 'hapus' })),
      c.keadaan === 'jalan' && c.proses != null && bagianPakai(c, tj('memakai jaringan STB langsung')),
      h('dl.rinci', null,
        h('dt', null, tj('Keadaan')), h('dd', null, statusWadah(c), r.kehabisan_memori && tj(' karena kehabisan memori'), r.galat && h('div.kecil', null, tjs(r.galat))),
        c.keadaan === 'jalan' && [h('dt', null, tj('Menyala', 'sejak')), h('dd', null, waktu(r.mulai))],
        h('dt', null, tj('Image')), h('dd', null, imagePendek(r.image)),
        c.port.length > 0 && [h('dt', null, tj('Port')), h('dd', null, h('ul', null, c.port.map((p) => h('li', null, c.keadaan === 'jalan' ? tautanPort(p) : p)))), c.port.some((p) => p.endsWith('/tcp')) && barisInternet(d, 'container', nama)],
        r.volume?.length > 0 && [h('dt', null, tj('Data')), h('dd', null, h('ul', null, r.volume.map((v) => h('li', null, h('code', null, v)))))],
        env.length > 0 && [h('dt', null, tj('Variabel')), h('dd', null, h('ul', null, env.map(([k, v]) => h('li', null, h('code', null, `${k}=${v}`)))))],
        h('dt', null, tj('Saat STB menyala')), h('dd', null, r.otomatis ? tj('ikut menyala sendiri') : tj('tidak ikut menyala'))),
      h('section.bagian', null, h('div.judul', null, h('h3', null, tj('Log'))), log.gagal ? kotakGalat(log.gagal) : kotakLog(log.log, tj('Log container'))),
    ];
  }, 4000);
  return L;
}

async function hapusWadah(e, nama, L) {
  const t = e.currentTarget;
  if (!(await tanya({ judul: tj`Hapus container ${nama}?`, isi: tj('Container dihentikan lalu dihapus. Data di volume dan folder /srv tetap ada, jadi container bisa dibuat lagi dengan data yang sama.'), ya: tj('Hapus container'), jenis: 'bahaya' }))) return;
  await kerjakan(t, async () => {
    await minta('DELETE', 'container/' + en(nama));
    L.tutup();
    segarkan();
    kabar('selesai', tj`Container ${nama} dihapus`);
  });
}

const contohWadah = [
  { nama: 'situs', label: tj('Nginx'), ket: tj('Web statis dari folder /srv/situs'), image: 'nginx:alpine', port: [['8080', '80']], volume: [['/srv/situs', '/usr/share/nginx/html', true]], memori: 64 },
  { nama: 'pantau', label: tj('Uptime Kuma'), ket: tj('Memantau situs dan memberi kabar'), image: 'louislam/uptime-kuma:1', port: [['3001', '3001']], volume: [['pantau-data', '/app/data', false]], memori: 256 },
  { nama: 'adminer', label: tj('Adminer'), ket: tj('Mengelola database lewat browser'), image: 'adminer:latest', port: [['8081', '8080']], env: [['ADMINER_DEFAULT_SERVER', 'host.containers.internal']], memori: 128 },
  { nama: 'redis', label: tj('Redis'), ket: tj('Penyimpanan cepat untuk aplikasi'), image: 'redis:7-alpine', port: [['6379', '6379']], volume: [['redis-data', '/data', false]], memori: 64 },
];

function lembarWadahBaru(tutup) {
  const L = lembar(tj('Container baru'), { tutup, keras: true });
  const nama = kolom({ name: 'nama', required: true, placeholder: 'situs' }), image = kolom({ name: 'image', required: true, placeholder: 'nginx:alpine' });
  const port = barisGanda(tj('Port'), tj('Kiri: port yang dibuka di STB. Kanan: port di dalam container.'), [tj('Port di STB'), '8080'], [tj('Port di container'), '80'], '→', { angka: true });
  const data = barisGanda(tj('Penyimpanan data'), tj('Kiri: nama bebas, atau folder di dalam /srv. Kanan: folder di dalam container. Data ini tetap ada walau container dihapus.'), [tj('Nama atau folder di STB'), 'data'], [tj('Folder di container'), '/data'], '→');
  const env = barisGanda(tj('Variabel'), tj('Pengaturan yang dibaca aplikasi, misalnya zona waktu atau alamat database.'), [tj('Nama variabel'), 'TZ'], [tj('Nilai'), 'Asia/Jakarta'], '=');
  const memori = pilih({ name: 'memori' }, [[64, '64 MB'], [128, '128 MB'], [256, '256 MB'], [512, '512 MB'], [1024, '1 GB'], [0, tj('Tanpa batas')]], 256);
  const cpu = pilih({ name: 'cpu' }, [[0, tj('Tanpa batas')], [0.5, tj('Setengah inti')], [1, tj('1 inti')], [2, tj('2 inti')]], 0);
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
    h('div.ruang', null, h('span.label', null, tj('Mulai dari contoh')), h('div.contoh', null, contohWadah.map((c) => h('button', { type: 'button', 'aria-pressed': 'false', onclick: (e) => pakai(c, e.currentTarget) }, h('strong', null, c.label), h('small', null, c.ket))))),
    ruang(tj('Nama'), nama, tj('Huruf, angka, dan tanda hubung.')),
    ruang(tj('Image'), image, tj('Dari Docker Hub atau alamat lengkap seperti ghcr.io/nama/aplikasi:1.0. Harus tersedia untuk arm64.')),
    port.el, data.el, env.el,
    ruang(tj('Batas memori'), memori, tj('Container dihentikan kalau melewati batas, supaya STB tidak ikut macet.')),
    h('label.centang', null, h('input', { type: 'checkbox', name: 'otomatis', checked: true }), tj('Nyalakan lagi sendiri setelah gagal atau STB menyala ulang')),
    h('details.lanjut', null, h('summary', null, tj('Pengaturan lanjutan')), h('div.isian', null, ruang(tj('Batas CPU'), cpu), ruang(tj('Perintah pengganti'), perintah, tj('Satu kata per baris. Biasanya tidak perlu diisi.')))),
  ], async (f) => {
    const t = await minta('POST', 'container', {
      nama: nama.value.trim(), image: image.value.trim(), port: port.nilai().map(([a, b]) => `${a}:${b}`), volume: data.nilai().map(([a, b, ro]) => `${a}:${b}${ro ? ':ro' : ''}`),
      env: Object.fromEntries(env.nilai()), memori_mb: Number(memori.value), cpu: Number(cpu.value), otomatis: f.has('otomatis'), perintah: perintah.value.split('\n').map((s) => s.trim()).filter(Boolean),
    });
    pantau(t);
    L.tutup();
  }, tj('Buat dan nyalakan'), { kaki: L.kaki }));
  nama.focus();
  return L;
}

const image = {
  judul: tj('Image'), induk: 'container', jeda: 20000,
  muat: () => ambil('image', 2000),
  tampil: ({ image: l }) => {
    const bebas = l.filter((x) => !x.dipakai);
    return [
      kepala(tj('Container'), [bebas.length > 0 && tombol(tj('Bersihkan'), bersihkanImage, { ikon: 'hapus' }), tombol(tj('Unduh image'), unduhImage, { ikon: 'unduh', jenis: 'utama' })]),
      pilahWadah('image'),
      h('p.antara', null, l.length ? tj`${l.length} image memakai ${ukuran(l.reduce((n, x) => n + x.ukuran, 0))}. ` + (bebas.length ? tj`${bebas.length} tidak dipakai container mana pun.` : tj('Semuanya sedang dipakai.')) : tj('Image adalah berkas aplikasi yang dipakai untuk membuat container.')),
      l.length ? h('ul.daftar.kotak', null, l.map((x) => h('li', { kunci: x.id }, h('div.utama-baris', null, h('span.nama', null, x.nama[0] ? imagePendek(x.nama[0]) : tj('tanpa nama')),
        h('div.ket', null, h('span', null, ukuran(x.ukuran)), h('span', null, x.dipakai ? tj`dipakai ${x.dipakai} container` : tj('tidak dipakai')))),
        h('div.kanan', null, x.nama[0] && !x.nama[0].includes('@') && tombol(tj('Perbarui'), (e) => kerjakan(e.currentTarget, async () => pantau(await minta('POST', 'image', { image: x.nama[0] }))), { jenis: 'ringkas', 'aria-label': tj('Perbarui ') + x.nama[0] }),
          !x.dipakai && h('button.bulat', { type: 'button', 'aria-label': tj`Hapus image ${x.nama[0] || x.id}`, onclick: (e) => hapusImage(e, x) }, ikon('hapus'))))))
        : kosong(tj('Belum ada image'), tj('Image terunduh sendiri saat container dibuat.')),
    ];
  },
};
async function hapusImage(e, x) {
  const t = e.currentTarget, nama = x.nama[0] || x.id;
  if (await tanya({ judul: tj('Hapus image ini?'), isi: tj`${imagePendek(nama)} dihapus dari STB. Bisa diunduh lagi kapan saja.`, ya: tj('Hapus image'), jenis: 'bahaya' })) await kerjakan(t, async () => { await minta('DELETE', 'image', { image: nama }); segarkan(); });
}
async function bersihkanImage(e) {
  const t = e.currentTarget;
  if (await tanya({ judul: tj('Bersihkan image?'), isi: tj('Semua image yang tidak dipakai container mana pun akan dihapus. Bisa diunduh lagi kapan saja.'), ya: tj('Bersihkan'), jenis: 'bahaya' })) {
    await kerjakan(t, async () => { const r = await minta('POST', 'image/bersihkan'); segarkan(); kabar('selesai', r.pesan, tj`Lega ${ukuran(r.ukuran)}`); });
  }
}
function unduhImage() {
  const L = lembar(tj('Unduh image'), { keras: true }), k = kolom({ name: 'image', placeholder: 'nginx:alpine' });
  L.isi(formulir(ruang(tj('Nama image'), k, tj('Kalau image sudah ada, yang diunduh hanya pembaruannya. Container yang sedang jalan tetap memakai versi lama sampai dibuat ulang.')), async () => {
    pantau(await minta('POST', 'image', { image: k.value.trim() }));
    L.tutup();
  }, tj('Unduh'), { kaki: L.kaki }));
  k.focus();
}

// ---- layanan ----

const kataUnit = { jalan: tj('Jalan'), mati: tj('Mati'), gagal: tj('Gagal'), 'tidak terpasang': tj('Belum terpasang') };
const statusUnit = (x) => status(x.keadaan.replace(' ', '-'), kataUnit[x.keadaan] || x.keadaan);
async function aksiUnit(e, x, aksi) {
  const t = e.currentTarget;
  if (aksi === 'henti' && !(await tanya({ judul: tj`Hentikan ${tjs(x.nama)}?`, isi: x.unit === 'mariadb.service' ? tj('Semua aplikasi yang memakai database akan berhenti bekerja sampai dinyalakan lagi.') : tj('Bisa dinyalakan lagi kapan saja dari halaman ini.'), ya: tj('Hentikan'), jenis: 'bahaya' }))) return;
  await kerjakan(t, async () => { await minta('POST', `layanan/${en(x.unit)}/aksi`, { aksi }); segarkan(); });
}
const layanan = {
  judul: tj('Layanan'), ikon: 'layanan', jeda: 10000,
  muat: () => ambil('layanan', 2000),
  tampil: ({ layanan: l }) => [
    kepala(tj('Layanan'), null, tj('Program yang berjalan langsung di STB. Layanan lain muncul di sini kalau sedang gagal.')),
    h('ul.daftar.kotak', null, l.map((x) => h('li', { kunci: x.unit }, h('div.utama-baris', null, h('a.nama', { href: '#/layanan/' + en(x.unit) }, tjs(x.nama)),
      h('div.ket', null, statusUnit(x), x.memori > 0 && h('span', null, ukuran(x.memori)), h('span', null, x.unit))),
      h('div.kanan', null, x.keadaan === 'mati' || x.keadaan === 'gagal' ? tombol(tj('Nyalakan'), (e) => aksiUnit(e, x, 'mulai'), { ikon: 'mulai', jenis: 'ringkas', 'aria-label': tj('Nyalakan ') + x.nama }) : null)))),
  ],
  lembar: (unit, tutup) => {
    const L = lembar(tj('Layanan'), { tutup });
    L.hidupkan(async () => {
      const [{ layanan: l }, log] = await Promise.all([ambil('layanan', 2000), coba(minta('GET', `layanan/${en(unit)}/log?baris=200`))]), x = l.find((y) => y.unit === unit);
      if (!x) throw Object.assign(new Error(tj('Layanan tidak ada.')), { status: 404 });
      const aksi = async (e, a) => { await aksiUnit(e, x, a); L.segarkan(); };
      return [h('h3', null, tjs(x.nama)), h('div.deret', { gaya: { 'margin-top': '.75rem' } }, x.keadaan === 'jalan' ? [tombol(tj('Mulai ulang'), (e) => aksi(e, 'ulang'), { ikon: 'ulang' }), x.boleh_henti && tombol(tj('Hentikan'), (e) => aksi(e, 'henti'), { ikon: 'henti' })] : x.keadaan !== 'tidak terpasang' && tombol(tj('Nyalakan'), (e) => aksi(e, 'mulai'), { ikon: 'mulai', jenis: 'utama' })),
        h('dl.rinci', null, h('dt', null, tj('Keadaan')), h('dd', null, statusUnit(x)), h('dt', null, tj('Nama unit')), h('dd', null, h('code', null, x.unit)), x.memori > 0 && [h('dt', null, tj('Memori')), h('dd', null, ukuran(x.memori))], h('dt', null, tj('Saat STB menyala')), h('dd', null, x.otomatis ? tj('ikut menyala sendiri') : tj('menyala kalau dibutuhkan'))),
        h('section.bagian', null, h('div.judul', null, h('h3', null, tj('Log'))), log.gagal ? kotakGalat(log.gagal) : kotakLog(log.log, tj('Log layanan')))];
    }, 5000);
    return L;
  },
};

// ---- API & MCP ----

const izinnya = [['baca', tj('Lihat saja'), tj('Melihat keadaan, daftar, dan log. Tidak bisa mengubah apa pun.')], ['kelola', tj('Kelola'), tj('Membuat, menyalakan, dan mencadangkan. Tidak bisa menghapus.')], ['penuh', tj('Penuh'), tj('Semua hal, termasuk menghapus dan mematikan STB.')]];
const namaIzin = Object.fromEntries(izinnya.map(([k, t]) => [k, t]));
const lencana = (k) => h('span.izin.' + k, null, namaIzin[k]);
// Klien API dan MCP menolak sertifikat buatan sendiri, jadi contohnya memakai HTTPS hanya kalau sertifikatnya tepercaya.
const jsonMCP = (t) => JSON.stringify({ mcpServers: { azzurapanel: { type: 'http', url: dasar() + '/mcp', headers: { Authorization: tj('Bearer ') + t } } } }, null, 2);

const api = {
  judul: 'API & MCP', ikon: 'api', jeda: 30000,
  muat: async () => { const [t, o] = await Promise.all([ambil('token', 2000), ambil('operasi', 3600000)]); return { t: t.token, o: o.operasi }; },
  tampil: ({ t, o }) => {
    const grup = {};
    for (const x of o) (grup[x.id.split('_')[0]] ??= []).push(x);
    return [
      kepala('API & MCP', tombol(tj('Buat token'), tokenBaru, { ikon: 'tambah', jenis: 'utama' }), tj('Lewat MCP, asisten AI bisa mengelola server ini. Lewat API, skrip dan aplikasi lain bisa melakukan hal yang sama. Keduanya memakai token.')),
      h('section', null, t.length ? h('ul.daftar.kotak', null, t.map((x) => h('li', { kunci: x.id }, h('div.utama-baris', null, h('span.nama', null, x.nama), h('div.ket', null, lencana(x.izin), h('span', null, x.terakhir ? tj('dipakai ') + lalu(x.terakhir) : tj('belum pernah dipakai')), h('span', null, !x.habis ? tj('tanpa batas waktu') : new Date(x.habis) > new Date() ? tj('berlaku sampai ') + tanggal(x.habis) : tj('sudah kedaluwarsa')))),
        h('div.kanan', null, tombol(tj('Cabut'), (e) => cabutToken(e, x), { jenis: 'ringkas hapus', 'aria-label': tj('Cabut token ') + x.nama })))))
        : kosong(tj('Belum ada token'), tj('Buat satu token untuk tiap asisten atau aplikasi, jadi bisa dicabut satu per satu.'), tombol(tj('Buat token pertama'), tokenBaru, { jenis: 'utama' }))),
      h('section.bagian', null, h('div.judul', null, h('h2', null, tj('Alamat'))), h('div.kotak.isi-kotak.kunci-nilai', null, h('div', null, h('span.label', null, 'MCP'), salin(dasar() + '/mcp')), h('div', null, h('span.label', null, 'API'), salin(dasar() + '/api/v1')),
        h('div', null, h('span.label', null, tj('Contoh memanggil API')), salin(tj`curl -H "Authorization: Bearer TOKEN_KAMU" ${dasar()}/api/v1/sistem`)),
        h('p.kecil.redup', null, tj('Dokumen lengkap untuk Postman, n8n, atau pembuat kode: '), h('a', { href: '/api/v1/openapi.json', target: '_blank', rel: 'noopener' }, 'openapi.json')))),
      h('section.bagian', null, h('div.judul', null, h('h2', null, tj`Kemampuan (${o.length})`)), h('p.antara', null, tj('Daftar yang sama berlaku untuk API dan MCP. Yang bisa dipakai tergantung izin tokennya.')),
        Object.entries(grup).map(([g, l]) => h('div.operasi.kotak', { gaya: { 'margin-bottom': '.75rem' }, kunci: g }, l.map((x) => h('details', { kunci: x.id }, h('summary', null, h('span', null, tjs(x.judul)), h('code', null, `${x.metode} ${x.jalur}`), lencana(x.izin)),
          h('div.rincian', null, h('p', null, tjs(x.ket)), h('p.kecil.redup', null, tj('Nama tool MCP: '), h('code', null, x.id)), x.isian.length > 0 && h('dl', null, x.isian.map((q) => [h('dt', null, h('code', null, q.nama), q.wajib ? tj(' (wajib)') : ''), h('dd', null, tjs(q.ket))])))))))),
    ];
  },
};

function tokenBaru() {
  const L = lembar(tj('Token baru'), { keras: true }), nama = kolom({ name: 'nama', placeholder: tj('Asisten di laptop'), maxlength: 40, autocapitalize: 'sentences' });
  L.isi(formulir([ruang(tj('Nama'), nama, tj('Supaya nanti ingat token ini dipakai di mana.')), radio('izin', tj('Boleh melakukan apa?'), izinnya, 'kelola'),
    ruang(tj('Masa berlaku'), pilih({ name: 'hari' }, [[30, tj('30 hari')], [90, tj('90 hari')], [365, tj('1 tahun')], [0, tj('Tanpa batas')]], 365))], async (f) => {
    const r = await minta('POST', 'token', { nama: nama.value, izin: f.get('izin'), hari: Number(f.get('hari')) });
    segarkan();
    L.kaki(tombol(tj('Sudah saya simpan'), L.tutup, { jenis: 'utama' }));
    L.isi(h('p.redup', { gaya: { 'margin-bottom': '1rem' } }, tj('Simpan sekarang. Setelah lembar ini ditutup, token tidak bisa dilihat lagi. Siapa pun yang memegangnya bisa memakai server ini.')),
      h('div.kunci-nilai', null, h('div', null, h('span.label', null, tj('Token')), salin(r.token, tj('Salin token'))),
        h('div', null, h('span.label', null, tj('Alamat MCP')), salin(dasar() + '/mcp', tj('Salin alamat MCP'))),
        h('div', null, h('span.label', null, tj('Contoh isi berkas pengaturan aplikasi MCP')), salin(jsonMCP(r.token), tj('Salin pengaturan')))));
  }, tj('Buat token'), { kaki: L.kaki }));
  nama.focus();
}
async function cabutToken(e, x) {
  const t = e.currentTarget;
  if (await tanya({ judul: tj`Cabut token ${x.nama}?`, isi: tj('Asisten atau aplikasi yang memakainya langsung tidak bisa masuk lagi.'), ya: tj('Cabut token'), jenis: 'bahaya' })) await kerjakan(t, async () => { await minta('DELETE', 'token/' + en(x.id)); segarkan(); });
}

// ---- riwayat ----

const riwayat = {
  judul: tj('Riwayat'), ikon: 'riwayat', jeda: 15000,
  muat: () => ambil('riwayat?jumlah=150', 2000),
  tampil: ({ riwayat: l }) => [
    kepala(tj('Riwayat'), null, tj('Semua perubahan, termasuk yang dilakukan asisten lewat MCP.')),
    l.length ? h('ul.daftar.kotak', null, l.map((c) => h('li', { kunci: c.waktu }, h('div.utama-baris', null, h('span.nama', null, tjs(c.aksi)), ' ', c.hasil === 'gagal' && status('gagal', tj('Gagal')),
      h('div.ket', null, c.isian && h('span', null, c.isian), c.alasan && h('span', null, tjs(c.alasan)))),
      h('div.ukur', null, h('div', null, waktu(c.waktu)), h('div', null, ({ web: tj('lewat panel'), api: tj('lewat API'), mcp: tj('lewat MCP'), otomatis: tj('jadwal'), plugin: tj('lewat plugin'), ssh: tj('lewat SSH') }[c.lewat] || c.lewat) + (c.lewat === 'api' || c.lewat === 'mcp' ? ', ' + c.pelaku : ''))))))
      : kosong(tj('Belum ada catatan'), tj('Setiap perubahan akan tercatat di sini.')),
  ],
};

// ---- pengaturan ----

// Zona Indonesia ditaruh paling atas. Sisanya daftar milik browser, dikelompokkan menurut wilayahnya.
const zonaIndonesia = [['Asia/Jakarta', 'WIB'], ['Asia/Makassar', 'WITA'], ['Asia/Jayapura', 'WIT']];
let zonaLain = null;
function kelompokZona() {
  if (zonaLain) return zonaLain;
  let l = [];
  try { l = Intl.supportedValuesOf('timeZone'); } catch { /* browser lama: hanya zona Indonesia dan UTC */ }
  const k = new Map();
  for (const z of l.includes('UTC') ? l : [...l, 'UTC']) {
    if (zonaIndonesia.some(([i]) => i === z)) continue;
    const w = z.includes('/') ? z.slice(0, z.indexOf('/')) : tj('Lainnya');
    k.set(w, [...(k.get(w) || []), z]);
  }
  return zonaLain = [...k];
}
// jamDi memberi jam saat ini di satu zona. Kosong kalau browser tidak mengenal nama zonanya.
function jamDi(z) {
  try { return new Intl.DateTimeFormat(lokal, { hour: '2-digit', minute: '2-digit', timeZone: z }).format(new Date()); } catch { return ''; }
}

function bahasaDanWaktu() {
  const dikenal = (z) => zonaIndonesia.some(([i]) => i === z) || kelompokZona().some(([, l]) => l.includes(z));
  const pilihZona = () => h('select', { name: 'zona' }, info.zona && !dikenal(info.zona) && h('option', { value: info.zona, selected: true }, info.zona),
    h('optgroup', { label: 'Indonesia' }, zonaIndonesia.map(([z, n]) => h('option', { value: z, selected: z === info.zona }, `${n} · ${z}`))),
    kelompokZona().map(([w, l]) => h('optgroup', { label: w }, l.map((z) => h('option', { value: z, selected: z === info.zona }, z.slice(z.indexOf('/') + 1).replaceAll('_', ' '))))));
  const ket = () => [jamDi(info.zona) ? tj`Di STB sekarang pukul ${jamDi(info.zona)} (${info.zona}). ` : '', zonaPerangkat && tj`Perangkat ini memakai zona ${zonaPerangkat}, pukul ${jamDi(zonaPerangkat)}.`];
  const zona = pilihZona(), bantu = h('p.bantu', null, ket());
  const ikut = (stb) => h('button', { type: 'button', 'aria-pressed': String(stb === ikutZonaSTB()), onclick: (e) => {
    aturIkutZonaSTB(stb);
    for (const b of e.currentTarget.parentElement.children) b.setAttribute('aria-pressed', String(b === e.currentTarget));
    segarkan();
  } }, stb ? tj('Jam STB') : tj('Jam perangkat ini'));
  return h('section.bagian', null, h('div.judul', null, h('h2', null, tj('Bahasa dan zona waktu'))), h('div.kotak.isi-kotak.isian', null,
    ruang('Bahasa / Language', pemilihBahasa({ name: 'bahasa' }), tj('Pilihan ini hanya berlaku di browser ini.')),
    formulir([ruang(tj('Zona waktu STB'), zona, tj('Menentukan jam cadangan harian dan jam di log.'))], async () => {
      const r = await minta('PUT', 'sistem/zona', { zona: zona.value });
      await kenali();
      bantu.replaceChildren(...ket());
      kabar('selesai', r.pesan);
    }, tj('Simpan zona waktu')),
    h('div.ruang', null, h('span.label', null, tj('Jam yang ditampilkan di panel')), h('div', null, h('div.pilah', { role: 'group', 'aria-label': tj('Jam yang ditampilkan di panel') }, ikut(false), ikut(true))), bantu)));
}

const pengaturan = {
  judul: tj('Pengaturan'), ikon: 'pengaturan',
  muat: () => ambil('setelan', 0),
  tampil: (s) => {
    const jamnya = pilih({ name: 'jam' }, Array.from({ length: 24 }, (_, i) => [i, pukul(i)]), s.cadangan_jam), simpan = pilih({ name: 'simpan' }, [3, 7, 14, 30].concat([3, 7, 14, 30].includes(s.cadangan_simpan) ? [] : s.cadangan_simpan).map((n) => [n, tj`${n} hari terakhir`]), s.cadangan_simpan);
    const host = kolom({ name: 'host', nilai: s.host_tambahan.join(', '), placeholder: 'panel.rumah.net' });
    const kirim = async (ubah) => { Object.assign(s, await minta('PUT', 'setelan', { cadangan_aktif: s.cadangan_aktif, cadangan_jam: s.cadangan_jam, cadangan_simpan: s.cadangan_simpan, host_tambahan: s.host_tambahan, ...ubah })); segarkan(); kabar('selesai', tj('Pengaturan disimpan')); };
    const lama2 = kolomSandi({ name: 'lama', autocomplete: 'current-password' }), baru = kolomSandi({ name: 'baru', autocomplete: 'new-password' });
    const di = (k, ...bagian) => bagian.map((b) => b && (b.dataset.kelompok = k, b));
    return [
      kepala(tj('Pengaturan')),
      h('div.atur', null, h('nav.atur-menu', { 'aria-label': tj('Bagian pengaturan') }, kelompokAtur().map(([k, t, i]) => h('a', { href: '#/pengaturan/' + k, 'data-k': k }, ikon(i), h('span', null, t), k === 'pembaruan' && info.pembaruan && h('span.titik-baru', { title: tj('Ada versi baru') })))), h('div.atur-isi', null,
      di('cadangan', hidup('database') && h('section.bagian', null, h('div.judul', null, h('h2', null, tj('Cadangan harian'))), h('div.kotak.isi-kotak', null, formulir([h('label.centang', null, h('input', { type: 'checkbox', name: 'aktif', checked: s.cadangan_aktif }), tj('Cadangkan semua database tiap hari')),
        h('div.dua.rapat', null, ruang(tj('Mulai pukul'), jamnya), ruang(tj('Simpan'), simpan)), info.zona && h('p.bantu', null, tj`Jamnya menurut jam STB, zona waktu ${info.zona}.`)], (f) => kirim({ cadangan_aktif: f.has('aktif'), cadangan_jam: Number(jamnya.value), cadangan_simpan: Number(simpan.value) }), tj('Simpan jadwal'))))),
      di('umum', h('section.bagian', null, h('div.judul', null, h('h2', null, tj('Tampilan', 'pengaturan'))), h('div.kotak.isi-kotak.isian', null,
        h('div.ruang', null, h('span.label', null, tj('Tema')), h('div.tema-pilih', { role: 'group', 'aria-label': tj('Tema') }, [['', tj('Ikuti perangkat')], ['terang', tj('Terang')], ['gelap', tj('Gelap')]].map(([k, t]) => h('button', { type: 'button', 'data-pilih-tema': k, 'aria-pressed': String(k === temaKini()), onclick: () => pakaiTema(k) }, h('span.tema-contoh', { 'aria-hidden': 'true' }), t)))),
        h('p.redup', null, tj('Gambar latar dan susunan widget di Ringkasan disimpan di browser ini, jadi tiap perangkat bisa berbeda.')),
        h('div.deret', null, tombol(tj('Ganti latar'), bukaLatar, { ikon: 'latar' }), tombol(tj('Atur widget'), () => { aturWidget(true); location.hash = '#/ringkasan'; }, { ikon: 'widget' })))),
      bahasaDanWaktu()),
      di('keamanan', h('section.bagian', null, h('div.judul', null, h('h2', null, tj('Sandi panel'))), h('div.kotak.isi-kotak', null, formulir([kolom({ name: 'nama', nilai: 'admin', autocomplete: 'username', hidden: true, type: 'text' }), ruang(tj('Sandi sekarang'), lama2), ruang(tj('Sandi baru'), baru, tj('Minimal 8 huruf atau angka. Perangkat lain yang sedang masuk akan dikeluarkan.'))], async () => {
        const r = await minta('POST', 'sandi', { lama: lama2.value, baru: baru.value });
        lama2.value = baru.value = '';
        kabar('selesai', r.pesan);
      }, tj('Ganti sandi')))), bagianDuaLangkah(s)),
      di('akses', hidup('domain') && h('section.bagian', null, h('div.judul', null, h('h2', null, tj('Panel online'))), kartuOnline()),
      h('section.bagian', null, h('div.judul', null, h('h2', null, tj('Alamat tambahan'))), h('div.kotak.isi-kotak', null, formulir(ruang(tj('Nama domain'), host, tj('Isi kalau panel dibuka lewat nama yang diatur sendiri, misalnya Tailscale. Yang dibuat di halaman Domain tidak perlu ditulis di sini. Pisahkan dengan koma.')), () => kirim({ host_tambahan: host.value.toLowerCase().split(/[\s,]+/).filter(Boolean) }), tj('Simpan alamat'))))),
      di('pembaruan', h('section.bagian', null, h('div.judul', null, h('h2', null, tj('Pembaruan panel'))), kartuVersi())),
      di('sistem', h('section.bagian', null, h('div.judul', null, h('h2', null, 'STB')), h('div.kotak.isi-kotak.isian', null, h('p.redup', null, tj('Container dan database ikut berhenti sebentar saat STB dinyalakan ulang.')), h('div.deret', null, tombol(tj('Nyalakan ulang'), (e) => daya(e, 'mulai-ulang'), { ikon: 'ulang' }), tombol(tj('Matikan'), (e) => daya(e, 'matikan'), { ikon: 'daya', jenis: 'hapus' }), tombol(tj('Keluar dari panel'), keluar, { ikon: 'keluar' })))),
      h('section.bagian', null, h('div.judul', null, h('h2', null, tj('Panduan penyiapan'))), h('div.kotak.isi-kotak.isian', null, h('p.redup', null, tj('Memilih fitur, mengecek STB, mengatur cadangan, membuat aplikasi atau database pertama, dan membuat token, langkah demi langkah.')), h('div', null, tombol(tj('Buka panduan'), () => dispatchEvent(new CustomEvent('panduan')), { ikon: 'kanan' }))))))),
    ];
  },
  pasca: (akar) => pilihKelompok(akar),
  namaKunci: (k) => kelompokAtur().find(([x]) => x === k)?.[1] || '',
};
// Pengaturan dibagi per kelompok supaya tidak jadi satu halaman panjang. Kelompoknya ikut alamat (#/pengaturan/keamanan),
// jadi tombol kembali dan tautan dari halaman lain langsung sampai ke tempatnya.
const kelompokAtur = () => [['umum', tj('Umum'), 'pengaturan'], ['keamanan', tj('Keamanan'), 'kunci'], ['akses', tj('Akses'), 'domain'], hidup('database') && ['cadangan', tj('Cadangan'), 'database'], ['pembaruan', tj('Pembaruan'), 'unduh'], ['sistem', tj('Sistem'), 'daya']].filter(Boolean);
function pilihKelompok(akar) {
  const menu = akar.querySelector('.atur-menu');
  if (!menu) return;
  const mau = location.hash.split('/')[2], k = kelompokAtur().some(([x]) => x === mau) ? mau : 'umum';
  for (const a of menu.children) if (a.dataset.k === k) a.setAttribute('aria-current', 'page'); else a.removeAttribute('aria-current');
  if (menu.scrollWidth > menu.clientWidth) menu.querySelector('[aria-current]').scrollIntoView({ block: 'nearest', inline: 'nearest' }); // deretan di layar sempit
  for (const b of akar.querySelectorAll('.atur-isi > [data-kelompok]')) b.hidden = b.dataset.kelompok !== k;
}
addEventListener('hashchange', () => {
  const isi = location.hash.startsWith('#/pengaturan') && document.querySelector('main.isi');
  if (!isi || !isi.querySelector('.atur-menu')) return;
  pilihKelompok(isi);
  isi.scrollTop = 0;
  scrollTo(0, 0);
});
// ---- verifikasi dua langkah ----

// Halaman Pengaturan tidak digambar ulang sendiri, jadi bagian ini memperbarui isinya sendiri setelah berubah.
function bagianDuaLangkah(s) {
  const kotak = h('div.kotak.isi-kotak.isian');
  const ubah = (x) => { Object.assign(s, x); gambar(); };
  const gambar = () => kotak.replaceChildren(...(s.dua_langkah
    ? [h('p', null, h('strong', null, tj('Menyala. ')), tj('Selain sandi, masuk ke panel butuh kode dari aplikasi autentikator di HP.')),
      h('p.redup', null, s.kode_cadangan ? tj`Kode cadangan yang belum dipakai: ${s.kode_cadangan}.` : tj('Kode cadangan sudah habis. Buat yang baru supaya tetap bisa masuk kalau HP-nya hilang.')),
      h('div.deret', null, tombol(tj('Buat kode cadangan baru'), () => denganSandi(tj('Kode cadangan baru'), tj('Kode cadangan yang lama langsung tidak berlaku.'), tj('Buat kode baru'), 'dua-langkah/cadangan', ubah)), tombol(tj('Matikan'), () => denganSandi(tj('Matikan verifikasi dua langkah'), tj('Setelah dimatikan, masuk ke panel cukup dengan sandi.'), tj('Matikan'), 'dua-langkah/matikan', ubah), { jenis: 'hapus' }))]
    : [h('p.redup', null, tj('Selain sandi, masuk ke panel butuh kode 6 angka dari aplikasi autentikator di HP, misalnya Google Authenticator, Aegis, atau 2FAS. Disarankan kalau panel dibuka ke internet. Token API dan MCP tidak terpengaruh.')),
      h('div', null, tombol(tj('Nyalakan'), (e) => nyalakanDuaLangkah(e, ubah), { jenis: 'utama' }))]));
  gambar();
  return h('section.bagian', null, h('div.judul', null, h('h2', null, tj('Verifikasi dua langkah'))), kotak);
}

function kodeCadangan(L, r, ubah) {
  ubah({ dua_langkah: true, kode_cadangan: r.kode_cadangan.length });
  L.judul(tj('Simpan kode cadangan'));
  L.kaki(tombol(tj('Sudah saya simpan'), L.tutup, { jenis: 'utama' }));
  L.isi(h('p.redup', { gaya: { 'margin-bottom': '1rem' } }, tj('Tiap kode bisa dipakai satu kali sebagai pengganti kode dari HP, misalnya saat HP hilang atau rusak. Simpan di tempat yang aman, jangan di HP yang sama. Setelah lembar ini ditutup, kode tidak bisa dilihat lagi.')),
    salin(r.kode_cadangan.join('\n'), tj('Salin kode cadangan')));
}

async function nyalakanDuaLangkah(e, ubah) {
  const d = await kerjakan(e.currentTarget, async () => { const [r, q] = await Promise.all([minta('POST', 'dua-langkah/siapkan'), import('./qr.js')]); return { ...r, qr: q.gambarQR(r.alamat, tj('Kode QR untuk aplikasi autentikator')) }; });
  if (!d) return;
  const L = lembar(tj('Nyalakan verifikasi dua langkah'), { keras: true }), sandi = kolomSandi({ name: 'sandi', autocomplete: 'current-password' }), kode = kolom({ name: 'kode', inputmode: 'numeric', autocomplete: 'one-time-code', maxlength: 7, placeholder: tj('6 angka') });
  L.isi(formulir([
    h('ol.tahap', null,
      h('li', null, h('strong', null, tj('Pindai kode ini dengan aplikasi autentikator')), h('p', null, tj('Misalnya Google Authenticator, Aegis, atau 2FAS. Kalau panel ini dibuka di HP yang sama, '), h('a', { href: d.alamat }, tj('buka langsung di aplikasinya')), '.'), d.qr,
        h('details.lanjut', null, h('summary', null, tj('Tidak bisa memindai?')), h('p.redup.kecil', { gaya: { margin: '.5rem 0' } }, tj('Pilih "masukkan kunci penyiapan" di aplikasinya, jenis berbasis waktu, lalu ketik kunci ini:')), salin(d.rahasia.match(/.{4}/g).join(' '), tj('Salin kunci')))),
      h('li', null, h('strong', null, tj('Isi kode yang muncul di aplikasi')), h('p', null, tj('Ini memastikan HP dan STB menghitung kode yang sama. Jam di keduanya harus tepat.')))),
    kolom({ name: 'nama', nilai: 'admin', autocomplete: 'username', hidden: true }), ruang(tj('Kode dari aplikasi'), kode), ruang(tj('Sandi panel'), sandi, tj('Perangkat lain yang sedang masuk akan dikeluarkan.'))], async () => {
    kodeCadangan(L, await minta('POST', 'dua-langkah', { rahasia: d.rahasia, kode: kode.value.trim(), sandi: sandi.value }), ubah);
  }, tj('Nyalakan'), { kaki: L.kaki }));
}

function denganSandi(judul, ket, teksTombol, jalur, ubah) {
  const L = lembar(judul), sandi = kolomSandi({ name: 'sandi', autocomplete: 'current-password' });
  L.isi(formulir([h('p.redup', null, ket), kolom({ name: 'nama', nilai: 'admin', autocomplete: 'username', hidden: true }), ruang(tj('Sandi panel'), sandi)], async () => {
    const r = await minta('POST', jalur, { sandi: sandi.value });
    if (r.kode_cadangan) return kodeCadangan(L, r, ubah);
    ubah({ dua_langkah: false, kode_cadangan: 0 });
    kabar('selesai', r.pesan);
    L.tutup();
  }, teksTombol, { kaki: L.kaki }));
  sandi.focus();
}

async function daya(e, aksi) {
  const t = e.currentTarget, mati = aksi === 'matikan';
  if (!(await tanya({ judul: mati ? tj('Matikan STB?') : tj('Nyalakan ulang STB?'), isi: mati ? tj('Semua container dan database berhenti. Untuk menyalakannya lagi, tekan tombol di STB atau cabut pasang adaptornya.') : tj('Panel, container, dan database tidak bisa dibuka selama sekitar satu menit.'), ya: mati ? tj('Matikan') : tj('Nyalakan ulang'), jenis: mati ? 'bahaya' : 'utama' }))) return;
  await kerjakan(t, async () => { const r = await minta('POST', 'sistem/daya', { aksi }); kabar('selesai', r.pesan, null, 15000); });
}
export const keluar = (e) => kerjakan(e.currentTarget, async () => { await minta('POST', 'keluar'); dispatchEvent(new CustomEvent('keluar')); });

const lainnya = {
  judul: tj('Lainnya'), ikon: 'lainnya', muat: async () => ({}),
  tampil: () => [kepala(tj('Lainnya')), h('ul.daftar.kotak', null, ['aplikasi', 'database', 'container', 'domain', ...menuTambahan(), 'plugin', 'layanan', 'terminal', 'api', 'riwayat', 'pengaturan'].filter((k) => hidup(k) && !menuBawah().includes(k)).map((k) => h('li', { kunci: k }, h('div.utama-baris.deret', { gaya: { 'align-items': 'center', 'min-height': '32px' } }, ikon(halaman[k].ikon || k), h('a.nama', { href: '#/' + k }, halaman[k].judul)), ikon('kanan')))),
    h('p.kecil.redup', { gaya: { margin: '1rem 0' } }, tj`AzzuraPanel ${info.versi} di ${info.host}`), tombol(tj('Keluar dari panel'), keluar, { ikon: 'keluar' })],
};

export const halaman = { ringkasan, ...halamanAplikasi, container, image, ...halamanDatabase, ...halamanDomain, layanan, ...halamanTerminal, ...halamanPlugin, ...halamanTambahan, api, riwayat, pengaturan, lainnya };

// menuTambahan memberi halaman milik plugin yang sedang aktif dan punya tempat sendiri di menu.
// Halaman yang punya induk tidak ikut: ia dibuka dari halaman induknya.
export const menuTambahan = () => Object.keys(halamanTambahan).filter((k) => !halaman[k].induk && terpasang(halaman[k].plugin));

// ---- masuk ----

export function gerbang(selesai) {
  const sandi = kolomSandi({ name: 'sandi', autocomplete: 'current-password', required: true });
  // Kolom kode baru muncul kalau panel memintanya, yaitu saat verifikasi dua langkah menyala dan sandinya benar.
  const kode = kolom({ name: 'kode', inputmode: 'numeric', autocomplete: 'one-time-code', maxlength: 20, placeholder: tj('6 angka') }), letakKode = h('div', { hidden: true }, ruang(tj('Kode verifikasi'), kode, tj('Lihat di aplikasi autentikator di HP. Kalau HP-nya tidak ada, isi salah satu kode cadangan.')));
  const el = h('main.gerbang', null, h('div.kartu', null, gambarSTB(), h('h1', null, tj('Masuk ke AzzuraPanel')), h('p.antar', null, tj('Server STB kamu ada di balik pintu ini.')),
    formulir([h('input', { type: 'text', name: 'nama', autocomplete: 'username', value: 'admin', hidden: true }), ruang(tj('Sandi'), sandi), letakKode], async () => {
      const r = await minta('POST', 'masuk', { sandi: sandi.value, kode: letakKode.hidden ? undefined : kode.value.trim() });
      if (!r.butuh_kode) return selesai();
      letakKode.hidden = false;
      kode.focus();
    }, tj('Masuk')), pemilihBahasa({ kelas: 'bahasa' })));
  setTimeout(() => sandi.focus(), 0);
  return el;
}
