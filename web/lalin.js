// Statistik satu aplikasi: pengunjung, permintaan, waktu jawab, CPU, dan RAM, sebagai halaman penuh di #/lalin/<nama>.
// Hanya bertanya ke STB selama halamannya terbuka. CPU dan RAM terkumpul sejak dibuka; lalu lintasnya diingat panel,
// jadi lima menit terakhir langsung tampak.
import { tj } from './bahasa.js';
import { angka, h, ikon, tombol } from './dom.js';
import { en, kepala, kosong } from './bagian.js';
import { grafik, tulisPersen } from './grafik.js';
import { kabar, kerjakan, minta, segarkan } from './inti.js';

const bulat = (v) => angka(v, v % 1 ? 1 : 0);
let nama = '', riwayat = [], g = {};

function rute() {
  try { return decodeURIComponent(location.hash.split('/')[2] || ''); } catch { return ''; /* alamat rusak: ke daftar aplikasi */ }
}

// tautanLalin adalah tombol ke halaman ini. Di daftar aplikasi ia ringkas dan hilang di layar HP yang sempit.
export const tautanLalin = (n, ringkas) => h('a.tombol' + (ringkas ? '.ringkas.boleh-hilang' : ''), { href: '#/lalin/' + en(n), 'aria-label': ringkas && tj('Statistik ') + n }, ikon('statistik'), tj('Statistik'));

const angkaBesar = (judul, nilai, ket, tingkat) => h('div.meter' + (tingkat ? '.' + tingkat : ''), { kunci: judul }, h('dt', null, judul), h('dd', null, h('div.nilai', null, nilai), h('div.ket', null, tingkat && ikon('awas'), h('span', null, ket))));
const setel = (n, aktif) => (e) => kerjakan(e.currentTarget, async () => { kabar('selesai', (await minta('PUT', `aplikasi/${en(n)}/lalin`, { aktif })).pesan); segarkan(); });

const lalin = {
  judul: tj('Statistik'), induk: 'aplikasi', jeda: 2000,
  muat: async () => {
    const n = rute();
    if (!n) return {};
    const [a, d] = await Promise.all([minta('GET', 'aplikasi/' + en(n)), minta('GET', `aplikasi/${en(n)}/lalin`)]);
    if (n !== nama) { nama = n; riwayat = []; g = {}; }
    riwayat.push([Date.now() / 1000, a.cpu_persen, a.memori_maks ? a.memori / a.memori_maks * 100 : null]);
    if (riwayat.length > 150) riwayat.shift();
    return { n, d };
  },
  tampil: ({ n, d }) => {
    if (!n) return [kepala(tj('Statistik')), kosong(tj('Pilih aplikasinya dulu'), tj('Statistik dibuka dari daftar aplikasi.'), h('a.tombol.utama', { href: '#/aplikasi' }, tj('Buka daftar aplikasi')))];
    const semenit = d.permintaan.slice(-60).reduce((x, y) => x + y, 0), jawab = d.jawab_ms.findLast((x) => x != null);
    return [
      h('nav.remah', { 'aria-label': tj('Letak') }, h('a', { href: '#/aplikasi' }, tj('Aplikasi')), h('span', { 'aria-hidden': 'true' }, '/'), h('strong', null, n)),
      kepala(tj('Statistik ') + n, h('a.tombol', { href: '#/aplikasi/' + en(n) }, tj('Rincian aplikasi')), tj('Lima menit terakhir, diperbarui tiap dua detik selama halaman ini terbuka.')),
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
