// Statistik: apa yang sedang berjalan di STB dan siapa pemakai CPU dan RAM terbesar. Halaman ini milik plugin
// jenis halaman "statistik". Selama terbuka, datanya diambil lagi tiap tiga detik; tab yang disembunyikan berhenti bertanya.
import { tj } from './bahasa.js';
import { angka, h, lama, persen, ukuran } from './dom.js';
import { en, hidup, kepala, kosong } from './bagian.js';
import { ambil, segarkan } from './inti.js';

const JENIS = { aplikasi: tj('Aplikasi'), container: tj('Container'), plugin: 'Plugin', layanan: tj('Layanan'), panel: tj('Panel'), sesi: tj('Sesi'), kernel: tj('Kernel'), sistem: tj('Sistem') };
const RINGKAS = 30, SEMUA = 300;
let lihat = 'pemilik', urut = 'cpu', semua = false;

const atur = (ubah) => () => { ubah(); segarkan(); };
const pilah = (nama, daftar, kini, pilih) => h('div.pilah', { role: 'group', 'aria-label': nama },
  daftar.map(([k, t]) => h('button', { type: 'button', 'aria-pressed': String(k === kini), onclick: atur(() => pilih(k)) }, t)));

// Tautan ke halaman tempat pemiliknya bisa diurus, kalau ada.
function namaPemilik(jenis, nama) {
  const ke = jenis === 'aplikasi' || jenis === 'container' ? jenis : '';
  return ke && hidup(ke) ? h('a', { href: `#/${ke}/${en(nama)}` }, nama) : nama;
}

// ukur adalah angka dengan batang kecil di bawahnya. Batangnya dibandingkan dengan yang terbesar di daftar,
// supaya pemakai terbesar langsung kelihatan walaupun angkanya kecil.
const ukur = (teks, nilai, puncak, kelas = '') => h('td.stat-ukur' + kelas, null, h('span', null, teks), h('i', { 'aria-hidden': 'true', gaya: { width: (puncak > 0 ? Math.min(100, nilai / puncak * 100) : 0) + '%' } }));
const terbesar = (l, k) => l.reduce((n, x) => Math.max(n, x[k]), 0);
const judulUrut = (k, teks) => h('th.stat-angka', { 'aria-sort': urut === k ? 'descending' : null }, h('button', { type: 'button', title: tj`Urutkan menurut ${teks}`, onclick: atur(() => { urut = k; }) }, teks + (urut === k ? ' ↓' : '')));
const bagiRAM = (n, total) => (total > 0 ? n / total * 100 : 0);

function meter(nama, nilai, isi, ket) {
  return h('div.meter', { kunci: nama }, h('dt', null, nama), h('dd', null, h('div.nilai', null, nilai),
    h('div.batang', { 'aria-hidden': 'true' }, h('i', { gaya: { width: Math.max(1.5, Math.min(100, isi)) + '%' } })), h('div.ket', null, h('span', null, ket))));
}

function tabelPemilik(l) {
  const cpu = terbesar(l, 'cpu_persen'), ram = terbesar(l, 'memori');
  return h('table.tabel', null, h('thead', null, h('tr', null, h('th', null, tj('Nama')), h('th', null, tj('Jenis')), judulUrut('cpu', 'CPU'), judulUrut('memori', 'RAM'), h('th.stat-angka.sempit-hilang', null, tj('Proses')))),
    h('tbody', null, l.map((x) => h('tr', { kunci: x.jenis + '/' + x.nama }, h('td.stat-nama', { title: x.unit || null }, namaPemilik(x.jenis, x.nama)), h('td', null, JENIS[x.jenis] || x.jenis),
      ukur(persen(x.cpu_persen), x.cpu_persen, cpu), ukur(ukuran(x.memori), x.memori, ram, '.ram'), h('td.stat-angka.sempit-hilang', null, angka(x.proses))))));
}

function tabelProses(l) {
  const cpu = terbesar(l, 'cpu_persen'), ram = terbesar(l, 'memori');
  return h('table.tabel', null, h('thead', null, h('tr', null, h('th', null, tj('Program')), h('th', null, tj('Milik')), judulUrut('cpu', 'CPU'), judulUrut('memori', 'RAM'), h('th.stat-angka.sempit-hilang', null, tj('Utas')), h('th.sempit-hilang', null, tj('Sudah jalan')), h('th.stat-angka.sempit-hilang', null, 'PID'))),
    h('tbody', null, l.map((x) => h('tr', { kunci: String(x.pid) }, h('td.stat-nama', { title: tj`${x.perintah || x.nama} (PID ${x.pid}, ${x.utas} utas, jalan ${lama(x.jalan_detik)})` }, x.perintah || x.nama), h('td', null, namaPemilik(x.jenis, x.milik)),
      ukur(persen(x.cpu_persen), x.cpu_persen, cpu), ukur(ukuran(x.memori), x.memori, ram, '.ram'), h('td.stat-angka.sempit-hilang', null, angka(x.utas)), h('td.sempit-hilang', null, lama(x.jalan_detik)), h('td.stat-angka.sempit-hilang', null, x.pid)))));
}

const statistik = {
  judul: tj('Statistik'), plugin: 'statistik', jeda: 3000,
  muat: async () => {
    const [s, d] = await Promise.all([ambil('sistem', 3000), ambil(`statistik/proses?urut=${urut}&jumlah=${semua ? SEMUA : RINGKAS}`, 2000)]);
    return { s, d };
  },
  tampil: ({ s, d }) => {
    const total = s.ram.total, puncak = (k) => d.kelompok.reduce((a, b) => (b[k] > a[k] ? b : a), d.kelompok[0]);
    const cpu = puncak('cpu_persen'), ram = puncak('memori'), sisa = d.jumlah - d.proses.length;
    return [
      kepala(tj('Statistik'), null, tj('Apa yang sedang berjalan di server ini dan berapa CPU dan RAM yang dipakainya. Diperbarui tiap beberapa detik selama halaman ini terbuka.')),
      d.kelompok.length > 0 && h('dl.meter-kisi.kotak', null,
        meter('CPU', persen(s.cpu.persen), s.cpu.persen, tj`${s.cpu.inti} inti, ${angka(d.jumlah)} proses`),
        meter('RAM', persen(s.ram.persen), s.ram.persen, tj`${ukuran(s.ram.terpakai)} dari ${ukuran(total)}`),
        meter(tj('CPU terbanyak'), persen(cpu.cpu_persen), cpu.cpu_persen, `${cpu.nama} (${(JENIS[cpu.jenis] || cpu.jenis).toLowerCase()})`),
        meter(tj('RAM terbanyak'), ukuran(ram.memori), bagiRAM(ram.memori, total), `${ram.nama} (${(JENIS[ram.jenis] || ram.jenis).toLowerCase()})`)),
      h('section.bagian', { kunci: 'daftar' },
        h('div.judul', null, pilah(tj('Tampilan'), [['pemilik', tj('Per pemilik')], ['proses', tj('Per proses')]], lihat, (k) => { lihat = k; }),
          pilah(tj('Urutan'), [['cpu', 'CPU'], ['memori', 'RAM']], urut, (k) => { urut = k; })),
        !d.kelompok.length ? kosong(tj('Belum ada yang bisa ditampilkan'), tj('Daftar proses kosong.'))
          : h('div.tabel-gulir.stat', { kunci: lihat }, lihat === 'pemilik' ? tabelPemilik(d.kelompok) : tabelProses(d.proses)),
        lihat === 'proses' && (sisa > 0 || semua) && h('p.stat-kaki', { kunci: 'kaki' }, sisa > 0 ? tj`${angka(d.proses.length)} teratas dari ${angka(d.jumlah)} proses. ` : tj`Semua ${angka(d.proses.length)} proses yang punya kegiatan. `,
          h('button.tombol.polos.ringkas', { type: 'button', onclick: atur(() => { semua = !semua; }) }, semua ? tj('Tampilkan yang teratas saja') : tj('Tampilkan lebih banyak'))),
        h('p.stat-kaki', { kunci: 'ket' }, tj`CPU dihitung dari seluruh inti selama ${angka(d.selang_detik, 1)} detik terakhir: 100% berarti ${s.cpu.inti} inti penuh. Memori yang dipakai bersama terhitung di tiap proses.`)),
    ];
  },
};

export const halamanStatistik = { statistik };
