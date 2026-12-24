// Statistik: apa yang sedang berjalan di STB dan siapa pemakai CPU dan RAM terbesar. Halaman ini milik plugin
// jenis halaman "statistik". Selama terbuka, datanya diambil lagi tiap tiga detik; tab yang disembunyikan berhenti bertanya.
import { angka, h, lama, persen, ukuran } from './dom.js';
import { en, hidup, kepala, kosong } from './bagian.js';
import { ambil, segarkan } from './inti.js';

const JENIS = { aplikasi: 'Aplikasi', container: 'Container', plugin: 'Plugin', layanan: 'Layanan', panel: 'Panel', sesi: 'Sesi', kernel: 'Kernel', sistem: 'Sistem' };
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
const judulUrut = (k, teks) => h('th.stat-angka', { 'aria-sort': urut === k ? 'descending' : null }, h('button', { type: 'button', title: `Urutkan menurut ${teks}`, onclick: atur(() => { urut = k; }) }, teks + (urut === k ? ' ↓' : '')));
const bagiRAM = (n, total) => (total > 0 ? n / total * 100 : 0);

function meter(nama, nilai, isi, ket) {
  return h('div.meter', { kunci: nama }, h('dt', null, nama), h('dd', null, h('div.nilai', null, nilai),
    h('div.batang', { 'aria-hidden': 'true' }, h('i', { gaya: { width: Math.max(1.5, Math.min(100, isi)) + '%' } })), h('div.ket', null, h('span', null, ket))));
}

function tabelPemilik(l) {
  const cpu = terbesar(l, 'cpu_persen'), ram = terbesar(l, 'memori');
  return h('table.tabel', null, h('thead', null, h('tr', null, h('th', null, 'Nama'), h('th', null, 'Jenis'), judulUrut('cpu', 'CPU'), judulUrut('memori', 'RAM'), h('th.stat-angka.sempit-hilang', null, 'Proses'))),
    h('tbody', null, l.map((x) => h('tr', { kunci: x.jenis + '/' + x.nama }, h('td.stat-nama', { title: x.unit || null }, namaPemilik(x.jenis, x.nama)), h('td', null, JENIS[x.jenis] || x.jenis),
      ukur(persen(x.cpu_persen), x.cpu_persen, cpu), ukur(ukuran(x.memori), x.memori, ram, '.ram'), h('td.stat-angka.sempit-hilang', null, angka(x.proses))))));
}

function tabelProses(l) {
  const cpu = terbesar(l, 'cpu_persen'), ram = terbesar(l, 'memori');
  return h('table.tabel', null, h('thead', null, h('tr', null, h('th', null, 'Program'), h('th', null, 'Milik'), judulUrut('cpu', 'CPU'), judulUrut('memori', 'RAM'), h('th.stat-angka.sempit-hilang', null, 'Utas'), h('th.sempit-hilang', null, 'Sudah jalan'), h('th.stat-angka.sempit-hilang', null, 'PID'))),
    h('tbody', null, l.map((x) => h('tr', { kunci: String(x.pid) }, h('td.stat-nama', { title: `${x.perintah || x.nama} (PID ${x.pid}, ${x.utas} utas, jalan ${lama(x.jalan_detik)})` }, x.perintah || x.nama), h('td', null, namaPemilik(x.jenis, x.milik)),
      ukur(persen(x.cpu_persen), x.cpu_persen, cpu), ukur(ukuran(x.memori), x.memori, ram, '.ram'), h('td.stat-angka.sempit-hilang', null, angka(x.utas)), h('td.sempit-hilang', null, lama(x.jalan_detik)), h('td.stat-angka.sempit-hilang', null, x.pid)))));
}

const statistik = {
  judul: 'Statistik', plugin: 'statistik', jeda: 3000,
  muat: async () => {
    const [s, d] = await Promise.all([ambil('sistem', 3000), ambil(`statistik/proses?urut=${urut}&jumlah=${semua ? SEMUA : RINGKAS}`, 2000)]);
    return { s, d };
  },
  tampil: ({ s, d }) => {
    const total = s.ram.total, puncak = (k) => d.kelompok.reduce((a, b) => (b[k] > a[k] ? b : a), d.kelompok[0]);
    const cpu = puncak('cpu_persen'), ram = puncak('memori'), sisa = d.jumlah - d.proses.length;
    return [
      kepala('Statistik', null, 'Apa yang sedang berjalan di server ini dan berapa CPU dan RAM yang dipakainya. Diperbarui tiap beberapa detik selama halaman ini terbuka.'),
      d.kelompok.length > 0 && h('dl.meter-kisi.kotak', null,
        meter('CPU', persen(s.cpu.persen), s.cpu.persen, `${s.cpu.inti} inti, ${angka(d.jumlah)} proses`),
        meter('RAM', persen(s.ram.persen), s.ram.persen, `${ukuran(s.ram.terpakai)} dari ${ukuran(total)}`),
        meter('CPU terbanyak', persen(cpu.cpu_persen), cpu.cpu_persen, `${cpu.nama} (${(JENIS[cpu.jenis] || cpu.jenis).toLowerCase()})`),
        meter('RAM terbanyak', ukuran(ram.memori), bagiRAM(ram.memori, total), `${ram.nama} (${(JENIS[ram.jenis] || ram.jenis).toLowerCase()})`)),
      h('section.bagian', { kunci: 'daftar' },
        h('div.judul', null, pilah('Tampilan', [['pemilik', 'Per pemilik'], ['proses', 'Per proses']], lihat, (k) => { lihat = k; }),
          pilah('Urutan', [['cpu', 'CPU'], ['memori', 'RAM']], urut, (k) => { urut = k; })),
        !d.kelompok.length ? kosong('Belum ada yang bisa ditampilkan', 'Daftar proses kosong.')
          : h('div.tabel-gulir.stat', { kunci: lihat }, lihat === 'pemilik' ? tabelPemilik(d.kelompok) : tabelProses(d.proses)),
        lihat === 'proses' && (sisa > 0 || semua) && h('p.stat-kaki', { kunci: 'kaki' }, sisa > 0 ? `${angka(d.proses.length)} teratas dari ${angka(d.jumlah)} proses. ` : `Semua ${angka(d.proses.length)} proses yang punya kegiatan. `,
          h('button.tombol.polos.ringkas', { type: 'button', onclick: atur(() => { semua = !semua; }) }, semua ? 'Tampilkan yang teratas saja' : 'Tampilkan lebih banyak')),
        h('p.stat-kaki', { kunci: 'ket' }, `CPU dihitung dari seluruh inti selama ${angka(d.selang_detik, 1)} detik terakhir: 100% berarti ${s.cpu.inti} inti penuh. Memori yang dipakai bersama terhitung di tiap proses.`)),
    ];
  },
};

export const halamanStatistik = { statistik };
