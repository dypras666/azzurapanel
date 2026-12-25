// Bagian Replikasi di lembar plugin PostgreSQL dan PostgreSQL Replika.
import { tj, tjs } from './bahasa.js';
import { h, tombol, ukuran } from './dom.js';
import { status } from './bagian.js';
import { kabar, kerjakan, memuat, minta, salin, tanya } from './inti.js';

const baris = (judul, isi) => h('div', null, h('span.label', null, judul), salin(String(isi), tj('Salin ') + judul));
const sambungan = (d) => h('div.kunci-nilai', null, baris(tj('Alamat dari STB lain'), d.ip), baris(tj('Port'), d.port), baris(tj('Sandi replikasi'), d.sandi));

export function bagianReplikasi(x, hidup) {
  const isi = h('div', null, memuat()), alamat = `plugin/${x.id}/replikasi`;
  const gambar = async () => {
    let l;
    try { l = susun(await minta('GET', alamat)); } catch (e) { l = [h('p.bantu.awas', null, tjs(e.message)), tombol(tj('Coba lagi'), gambar, { ikon: 'ulang', jenis: 'ringkas' })]; }
    if (hidup()) isi.replaceChildren(...l.flat().filter(Boolean));
  };
  const buka = (e) => kerjakan(e.currentTarget, async () => { const d = await minta('POST', alamat); await gambar(); isi.append(sambungan(d)); });
  const tutup = async (e) => {
    const t = e.currentTarget;
    if (await tanya({ judul: tj('Tutup replikasi?'), isi: tj('Semua replika berhenti mengikuti perubahan. Data yang sudah tersalin tetap ada. Untuk memakainya lagi, replikanya harus dipasang ulang.'), ya: tj('Tutup replikasi'), jenis: 'bahaya' })) await kerjakan(t, async () => { const r = await minta('DELETE', alamat); kabar('selesai', r.pesan); await gambar(); });
  };
  const jadikan = async (e) => {
    const t = e.currentTarget;
    if (await tanya({ judul: tj('Jadikan server utama?'), isi: tj('Pastikan server utama yang lama sudah mati, supaya tidak ada dua server yang sama-sama ditulisi. Setelah ini, arahkan aplikasi ke port server ini. Tidak bisa dibatalkan.'), ya: tj('Jadikan server utama'), jenis: 'bahaya' })) await kerjakan(t, async () => { const r = await minta('POST', alamat + '/utama'); kabar('selesai', r.pesan); await gambar(); });
  };
  const susun = (d) => {
    if (!d.siap) return [h('p', null, status('sibuk', tj('Belum siap'))), h('p.bantu', null, tj('Isi server utama mungkin masih disalin. Kemajuan dan penyebab gagalnya ada di Catatan.')), tombol(tj('Periksa lagi'), gambar, { ikon: 'ulang', jenis: 'ringkas' })];
    if (x.replikasi === 'replika') {
      if (d.peran === 'utama') return [h('p', null, status('jalan', tj('Sudah menjadi server utama')))];
      return [h('p', null, d.tersambung ? status('jalan', d.tertinggal_detik > 0 ? tj`Mengikuti server utama, tertinggal ${d.tertinggal_detik} detik` : tj('Mengikuti server utama')) : status('gagal', tj('Server utama tidak tersambung'))),
        h('div.deret', { gaya: { 'margin-top': '.75rem' } }, tombol(tj('Jadikan server utama'), jadikan))];
    }
    if (!d.terbuka) return [h('p.redup', null, tj('Salinan database yang selalu ikut berubah, di disk lain atau di STB lain. Buka replikasi di sini, lalu pasang plugin PostgreSQL Replika.')), h('div.deret', { gaya: { 'margin-top': '.75rem' } }, tombol(tj('Buka replikasi'), buka, { jenis: 'utama' }))];
    return [d.replika.length ? h('ul.daftar.kotak', null, d.replika.map((r) => h('li', null, h('div.utama-baris', null, h('span.nama', null, r.alamat || r.nama),
      h('div.ket', null, r.putus ? status('gagal', tj('Tertinggal terlalu jauh, pasang ulang replikanya')) : r.tersambung ? status('jalan', tj('Tersambung')) : status('berhenti', tj('Terputus')), (r.tertinggal > 0 || r.tersambung) && h('span', null, r.tertinggal > 0 ? tj`tertinggal ${ukuran(r.tertinggal)}` : tj('sama persis')))))))
      : h('p.redup', null, tj('Belum ada replika. Pasang plugin PostgreSQL Replika dengan versi yang sama, lalu isi alamat, port, dan sandi replikasinya.')),
    h('div.deret', { gaya: { 'margin-top': '.75rem', 'margin-bottom': '.75rem' } }, tombol(tj('Lihat sandi replikasi'), buka, { ikon: 'mata' }), tombol(tj('Tutup replikasi'), tutup, { jenis: 'hapus' }))];
  };
  gambar();
  return h('section.bagian', null, h('div.judul', null, h('h3', null, tj('Replikasi'))), isi);
}
