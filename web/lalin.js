// Statistik satu aplikasi: pengunjung, permintaan, waktu jawab, CPU, dan RAM, sebagai halaman penuh di #/lalin/<nama>.
// Hanya bertanya ke STB selama halamannya terbuka. CPU dan RAM terkumpul sejak dibuka; lalu lintasnya diingat panel,
// jadi lima menit terakhir langsung tampak. Rekap per hari, minggu, bulan, dan tahun disimpan panel (panel/rekap.go).
import { lokal, tj } from './bahasa.js';
import { angka, h, ikon, jam, pecahWaktu, pukul, tombol } from './dom.js';
import { en, kepala, kosong } from './bagian.js';
import { grafik, tulisPersen } from './grafik.js';
import { kabar, kerjakan, minta, segarkan } from './inti.js';

const bulat = (v) => angka(v, v % 1 ? 1 : 0);
let nama = '', riwayat = [], g = {};
let lihat = 'langsung', hari = '', saring = 'semua'; // hari kosong berarti hari ini menurut STB

function rute() {
  try { return decodeURIComponent(location.hash.split('/')[2] || ''); } catch { return ''; /* alamat rusak: ke daftar aplikasi */ }
}

// tautanLalin adalah tombol ke halaman ini. Di daftar aplikasi ia ringkas dan hilang di layar HP yang sempit.
export const tautanLalin = (n, ringkas) => h('a.tombol' + (ringkas ? '.ringkas.boleh-hilang' : ''), { href: '#/lalin/' + en(n), 'aria-label': ringkas && tj('Statistik ') + n }, ikon('statistik'), tj('Statistik'));

const angkaBesar = (judul, nilai, ket, tingkat) => h('div.meter' + (tingkat ? '.' + tingkat : ''), { kunci: judul }, h('dt', null, judul), h('dd', null, h('div.nilai', null, nilai), h('div.ket', null, tingkat && ikon('awas'), h('span', null, ket))));
const setel = (n, aktif) => (e) => kerjakan(e.currentTarget, async () => { kabar('selesai', (await minta('PUT', `aplikasi/${en(n)}/lalin`, { aktif })).pesan); segarkan(); });

const TAMPILAN = [['langsung', tj('Langsung')], ['hari', tj('Harian')], ['minggu', tj('Mingguan')], ['bulan', tj('Bulanan')], ['tahun', tj('Tahunan')]];
const pilah = (judul, daftar, kini, pilih) => h('div.pilah', { role: 'group', 'aria-label': judul }, daftar.map(([k, t]) => h('button', { type: 'button', 'aria-pressed': String(k === kini), onclick: () => pilih(k) }, t)));

// Tanggal rekap datang sebagai 2026-12-25 menurut STB. Dihitung sebagai UTC supaya zona waktu browser tidak menggesernya.
const keUTC = (s) => new Date(s.slice(0, 10) + 'T00:00:00Z');
const bentukTgl = (o) => { let f; return (s) => (f ||= new Intl.DateTimeFormat(lokal, { ...o, timeZone: 'UTC' })).format(keUTC(s)); };
const tglPanjang = bentukTgl({ weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' }), tglPendek = bentukTgl({ day: 'numeric', month: 'short', year: 'numeric' });
const hariPendek = bentukTgl({ weekday: 'short', day: 'numeric' }), angkaHari = bentukTgl({ day: 'numeric' }), bulanPendek = bentukTgl({ month: 'short' }), bulanPanjang = bentukTgl({ month: 'long', year: 'numeric' });

// geser memberi hari terakhir di rentang sebelum atau sesudahnya, supaya pindah dari tahunan ke bulanan membuka bulan
// yang paling baru. Kosong kalau hari ini ada di dalamnya.
function geser(d, arah) {
  const t = keUTC(arah < 0 ? d.dari : d.sampai);
  t.setUTCDate(t.getUTCDate() + arah);
  if (arah > 0 && d.rentang === 'tahun') t.setUTCMonth(11, 31);
  if (arah > 0 && d.rentang === 'bulan') t.setUTCMonth(t.getUTCMonth() + 1, 0);
  if (arah > 0 && d.rentang === 'minggu') t.setUTCDate(t.getUTCDate() + 6);
  const s = t.toISOString().slice(0, 10);
  return s >= d.kini.slice(0, 10) ? '' : s;
}
const namaRentang = (d) => ({ hari: () => tglPanjang(d.dari), minggu: () => `${tglPendek(d.dari)} \u2013 ${tglPendek(d.sampai)}`, bulan: () => bulanPanjang(d.dari), tahun: () => d.dari.slice(0, 4) })[d.rentang]();
const namaTitik = (w, panjang) => {
  if (lihat === 'hari') return pukul(w.slice(11, 13));
  if (lihat === 'tahun') return panjang ? bulanPanjang(w) : bulanPendek(w);
  return panjang ? tglPanjang(w) : lihat === 'minggu' ? hariPendek(w) : angkaHari(w);
};

const STATUS = { 400: tj('Permintaan tidak sah'), 401: tj('Belum masuk'), 403: tj('Tidak diizinkan'), 404: tj('Tidak ditemukan'), 405: tj('Metode tidak diterima'), 413: tj('Kiriman terlalu besar'), 429: tj('Terlalu sering'), 500: tj('Galat di program'), 502: tj('Program tidak menjawab'), 503: tj('Sedang tidak tersedia'), 504: tj('Terlalu lama menjawab') };
const JENIS = [['semua', tj('Semua')], ['server', tj('Galat server')], ['halaman', tj('Galat permintaan')], ['waf', tj('Ditolak WAF')]];

const tglJam = (t) => { const w = pecahWaktu(t); return `${Number(w.day)} ${bulanPendek(`${w.year}-${w.month}-01`)} ${jam(t)}`; };

function catatanGalat(n, l) {
  const pilihan = l.filter((x) => saring === 'semua' || x.jenis === saring);
  return h('section.bagian', { kunci: 'galat' },
    h('div.judul', null, h('h2', null, tj('Log galat')), h('a.tombol.ringkas', { href: '#/aplikasi/' + en(n) }, ikon('log'), tj('Log program'))),
    h('div.pilahan.gulir-datar', null, pilah(tj('Jenis galat'), JENIS, saring, (k) => { saring = k; dispatchEvent(new Event('lukis')); })),
    !pilihan.length ? kosong(tj('Tidak ada galat'), tj('Tidak ada permintaan yang gagal di rentang ini.'))
      : h('div.tabel-gulir.stat.log-galat', null, h('table.tabel', null,
        h('thead', null, h('tr', null, h('th', null, tj('Terakhir', 'galat')), h('th', null, tj('Jawaban')), h('th', null, tj('Alamat')), h('th.stat-angka', null, tj('Jumlah')))),
        h('tbody', null, pilihan.map((x) => h('tr', { kunci: [x.jenis, x.status, x.metode, x.jalur, x.aturan].join(' ') },
          h('td.waktu', null, (lihat === 'hari' ? jam : tglJam)(x.terakhir * 1000)),
          h('td', { title: x.aturan || null }, `${x.status} `, h('span.redup', null, x.jenis === 'waf' ? tj('Ditolak WAF') : STATUS[x.status] || '')),
          h('td.stat-nama', { title: `${x.metode} ${x.jalur}` }, `${x.metode} ${x.jalur}`), h('td.stat-angka', null, angka(x.jumlah))))))));
}

function rekap(n, d) {
  const t = d.total, s = d.sebelumnya, dulu = (v) => (s ? tj`sebelumnya ${v(s)}` : tj('belum ada pembanding'));
  const ms = (x) => (x.jawab_ms == null ? '-' : angka(x.jawab_ms) + ' ms');
  if (!d.sejak) return [kosong(tj('Belum ada rekap'), d.tercatat ? tj('Rekap mulai terisi begitu ada pengunjung.') : tj('Rekap terisi selama pengunjung dicatat. Nyalakan di tampilan Langsung.'))];
  return [
    h('div.rekap-pilih', { kunci: 'pilih' },
      tombol(tj('Sebelumnya'), () => { hari = geser(d, -1); segarkan(); }, { ikon: 'kiri', jenis: 'ringkas', disabled: d.dari <= d.sejak }),
      h('strong', { 'aria-live': 'polite' }, namaRentang(d)),
      tombol(tj('Berikutnya'), () => { hari = geser(d, 1); segarkan(); }, { ikon: 'kanan', jenis: 'ringkas', disabled: d.sampai >= d.kini.slice(0, 10) })),
    h('dl.meter-kisi.kotak', { kunci: 'angka-rekap' },
      angkaBesar(tj('Pengunjung'), angka(t.pengunjung), dulu((x) => angka(x.pengunjung))),
      angkaBesar(tj('Permintaan'), angka(t.permintaan), dulu((x) => angka(x.permintaan))),
      angkaBesar(tj('Waktu jawab'), ms(t), dulu(ms)),
      angkaBesar(tj('Galat server'), angka(t.galat_server), dulu((x) => angka(x.galat_server)), t.galat_server > 0 && 'awas')),
    h('div.lalin', { id: 'g-lalin', kunci: `rekap-${lihat}-${n}`, 'data-tetap': '1' }),
    catatanGalat(n, d.galat),
    h('p.stat-kaki', { kunci: 'kaki-rekap' }, tj`Dicatat sejak ${tglPendek(d.sejak)}. Jumlah pengunjung adalah taksiran.`, !d.tercatat && ' ' + tj('Saat ini pengunjung tidak dicatat.')),
  ];
}

function gambarRekap(el, d) {
  if (!el.firstChild) {
    const buat = (judul, seri, tulis = bulat, tinggi = 220) => grafik({ judul, tulis, tinggi, seri: seri.map((x) => ({ nama: x })), batang: true, label: namaTitik, judulLabel: tj('Waktu') });
    g = { tamu: buat(tj('Pengunjung'), [tj('Pengunjung')], bulat, 260), minta: buat(tj('Permintaan'), [tj('Permintaan')]), jawab: buat(tj('Waktu jawab, 95% permintaan'), [tj('Jawab')], (v) => bulat(v) + ' ms'), galat: buat(tj('Jawaban galat'), [tj('Galat server'), tj('Galat permintaan')]), waf: buat(tj('Ditolak WAF'), [tj('Ditolak')]) };
    g.tamu.classList.add('lebar');
    el.append(g.tamu, g.minta, g.jawab, g.galat, g.waf);
  }
  if (g.isi === d) return;
  g.isi = d;
  g.waf.hidden = !d.total.ditolak; // tanpa WAF grafiknya selalu kosong
  g.galat.classList.toggle('lebar', g.waf.hidden);
  const waktu = d.titik.map((x) => x.waktu), ambil = (k) => d.titik.map((x) => (x.waktu > d.kini ? null : x[k]));
  g.tamu.perbarui(waktu, [ambil('pengunjung')]);
  g.minta.perbarui(waktu, [ambil('permintaan')]);
  g.jawab.perbarui(waktu, [ambil('jawab_ms')]);
  g.galat.perbarui(waktu, [ambil('galat_server'), ambil('galat_halaman')]);
  g.waf.perbarui(waktu, [ambil('ditolak')]);
}

const lalin = {
  judul: tj('Statistik'), induk: 'aplikasi',
  get jeda() { return { langsung: 2000, hari: 60000 }[lihat] || 300000; }, // rekap dibaca dari microSD dan jarang berubah
  muat: async () => {
    const n = rute();
    if (!n) return {};
    if (lihat !== 'langsung') {
      if (n !== nama) { nama = n; riwayat = []; g = {}; hari = ''; }
      const diminta = [lihat, hari].join(), d = await minta('GET', `aplikasi/${en(n)}/rekap?rentang=${lihat}` + (hari && '&tanggal=' + hari));
      return diminta === [lihat, hari].join() && n === rute() ? { n, d } : lalin.muat(); // pilihannya berganti selama menunggu
    }
    const [a, d] = await Promise.all([minta('GET', 'aplikasi/' + en(n)), minta('GET', `aplikasi/${en(n)}/lalin`)]);
    if (lihat !== 'langsung' || n !== rute()) return lalin.muat();
    if (n !== nama) { nama = n; riwayat = []; g = {}; hari = ''; }
    riwayat.push([Date.now() / 1000, a.cpu_persen, a.memori_maks ? a.memori / a.memori_maks * 100 : null]);
    if (riwayat.length > 150) riwayat.shift();
    return { n, d };
  },
  tampil: ({ n, d }) => {
    if (!n) return [kepala(tj('Statistik')), kosong(tj('Pilih aplikasinya dulu'), tj('Statistik dibuka dari daftar aplikasi.'), h('a.tombol.utama', { href: '#/aplikasi' }, tj('Buka daftar aplikasi')))];
    const kepalanya = [
      h('nav.remah', { 'aria-label': tj('Letak') }, h('a', { href: '#/aplikasi' }, tj('Aplikasi')), h('span', { 'aria-hidden': 'true' }, '/'), h('strong', null, n)),
      kepala(tj('Statistik ') + n, h('a.tombol', { href: '#/aplikasi/' + en(n) }, tj('Rincian aplikasi')), lihat === 'langsung' && tj('Lima menit terakhir, diperbarui tiap dua detik selama halaman ini terbuka.')),
      h('div.pilahan.gulir-datar', { kunci: 'tampilan' }, pilah(tj('Tampilan'), TAMPILAN, lihat, (k) => { lihat = k; segarkan(); })),
    ];
    if (d.rentang) return [...kepalanya, ...rekap(n, d)];
    const semenit = d.permintaan.slice(-60).reduce((x, y) => x + y, 0), jawab = d.jawab_ms.findLast((x) => x != null);
    return [
      ...kepalanya,
      d.tercatat ? h('dl.meter-kisi.kotak', { kunci: 'angka' },
        angkaBesar(tj('Pengunjung aktif'), angka(d.pengunjung), tj('semenit terakhir')),
        angkaBesar(tj('Permintaan semenit'), angka(semenit), tj`puncaknya ${angka(Math.max(...d.permintaan.slice(-60)))} per detik`),
        angkaBesar(tj('Waktu jawab'), jawab == null ? '-' : angka(jawab) + ' ms', tj('95% permintaan lebih cepat dari ini')),
        angkaBesar(tj('Jawaban galat'), angka(d.galat), tj('dalam lima menit'), d.galat > 0 && 'awas'))
        : h('p.antara', { kunci: 'ket' }, d.ada_alamat ? [tj('Pengunjung belum dicatat. Kalau dicatat, alamat publiknya lewat panel dulu, jadi ikut terputus beberapa detik saat panel diperbarui. '), tombol(tj('Catat pengunjung'), setel(n, true), { ikon: 'mulai', jenis: 'ringkas' })]
          : tj('Pengunjung bisa dicatat setelah aplikasi ini punya alamat publik.')),
      h('div.lalin', { id: 'g-lalin', kunci: 'grafik-' + n, 'data-tetap': '1' }),
      d.tercatat && !d.lewat_waf && h('p.stat-kaki', { kunci: 'kaki' }, tombol(tj('Berhenti mencatat'), setel(n, false), { jenis: 'ringkas' })),
    ];
  },
  pasca: (akar, { n, d }) => {
    const el = akar.querySelector('#g-lalin');
    if (!n || !el) return;
    if (d.rentang) return void gambarRekap(el, d);
    if (!el.firstChild) {
      g = {
        minta: grafik({ judul: tj('Permintaan per detik'), tulis: bulat, tinggi: 300, seri: [{ nama: tj('Permintaan') }] }),
        jawab: grafik({ judul: tj('Waktu jawab, 95% permintaan'), tulis: (v) => bulat(v) + ' ms', tinggi: 220, seri: [{ nama: tj('Jawab') }] }),
        pakai: grafik({ judul: tj('CPU dan RAM'), puncak: 100, tulis: tulisPersen, tinggi: 220, seri: [{ nama: 'CPU' }, { nama: 'RAM' }] }),
      };
      g.minta.classList.add('lebar');
      el.append(g.minta, g.jawab, g.pakai);
    }
    g.minta.hidden = g.jawab.hidden = !d.tercatat;
    g.pakai.classList.toggle('lebar', !d.tercatat);
    if (d.tercatat) {
      g.minta.perbarui(d.waktu, [d.permintaan]);
      g.jawab.perbarui(d.waktu, [d.jawab_ms]);
    }
    g.pakai.perbarui(riwayat.map((r) => r[0]), [riwayat.map((r) => r[1]), riwayat.map((r) => r[2])]);
  },
};

// Pindah dari satu aplikasi ke aplikasi lain tidak mengganti halamannya, jadi isinya diminta ulang di sini.
addEventListener('hashchange', () => { if (/^#\/lalin\/./.test(location.hash) && nama && rute() !== nama) segarkan(); });

export const halamanLalin = { lalin };
