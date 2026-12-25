// Halaman Penyimpanan: disk USB dan NAS untuk data database, dan memindahkan data ke sana.
import { tj, tjs } from './bahasa.js';
import { h, tombol, ukuran } from './dom.js';
import { coba, en, kepala, kosong, pilahan, status } from './bagian.js';
import { ambil, formulir, kerjakan, kolom, kotakGalat, lembar, memuat, minta, pantau, pilih, radio, ruang, segarkan, tanya } from './inti.js';

export const pilahPlugin = (di) => pilahan(tj('Isi halaman plugin'), [['plugin', tj('Bagian panel')], ['katalog', tj('Plugin')], ['penyimpanan', tj('Penyimpanan')]], di);

const sebutJenis = (l) => (l.jenis === 'nas' ? 'NAS ' + l.alamat : tj('Disk USB, ') + l.fs);
const pilihanLokasi = (l) => [['', tj('Penyimpanan STB')], ...l.map((x) => [x.nama, `${x.nama} (${x.tersambung ? tj`sisa ${ukuran(x.bebas)}` : tj('tidak tersambung')})`])];

// pilihLokasi memberi isian tempat data untuk pemasangan baru. Kalau belum ada lokasi lain, isinya hanya petunjuk.
export async function pilihLokasi() {
  const { lokasi: l = [] } = await coba(ambil('penyimpanan', 5000)), k = l.length > 0 && pilih({ name: 'lokasi' }, pilihanLokasi(l), '');
  return {
    el: k ? ruang(tj('Tempat data'), k, tj('Selama disk atau NAS-nya tidak tersambung, database ini ikut berhenti.'))
      : h('p.bantu', null, tj('Datanya disimpan di STB. Untuk memakai disk USB atau NAS, tambahkan dulu di '), h('a', { href: '#/penyimpanan' }, tj('halaman Penyimpanan')), '.'),
    nilai: () => (k ? k.value : ''),
  };
}

export function lembarPindah(nama, alamat, kini, selesai) {
  const L = lembar(tj('Pindahkan data ') + nama, { keras: true });
  L.isi(memuat());
  ambil('penyimpanan', 2000).then(({ lokasi: l }) => {
    const tujuan = pilihanLokasi(l).filter(([k]) => k !== (kini || ''));
    if (!tujuan.length) return void L.isi(h('p', null, tj('Belum ada tempat lain. Tambahkan disk USB atau NAS dulu.')), h('p', { gaya: { 'margin-top': '1rem' } }, h('a.tombol.utama', { href: '#/penyimpanan', onclick: L.tutup }, tj('Buka Penyimpanan'))));
    const ke = pilih({ name: 'lokasi' }, tujuan, tujuan[0][0]);
    L.isi(formulir([
      h('p.redup', null, tj('Database berhenti selama datanya disalin dan diperiksa. Kalau gagal, database menyala lagi dengan data yang lama.')),
      ruang(tj('Pindahkan ke'), ke),
      radio('lama', tj('Data lama'), [['simpan', tj('Simpan dulu'), tj('Folder lamanya diberi nama lain dan tetap memakai tempat.')], ['hapus', tj('Hapus setelah berhasil'), tj('Dihapus setelah database menyala dengan salinannya.')]], 'simpan'),
    ], async (f) => {
      const t = await minta('POST', alamat + '/pindah', { lokasi: ke.value || undefined, hapus_lama: f.get('lama') === 'hapus' });
      L.tutup();
      pantau(t, selesai);
    }, tj('Pindahkan'), { kaki: L.kaki }));
  }).catch((e) => L.isi(kotakGalat(e.message)));
}

async function lepasLokasi(e, l) {
  const t = e.currentTarget;
  if (await tanya({ judul: tj`Lepas ${l.nama}?`, isi: tj('Setelah dilepas, disknya aman dicabut. Isinya tidak dihapus.'), ya: tj('Lepas') })) await kerjakan(t, async () => { await pantau(await minta('DELETE', 'penyimpanan/' + en(l.nama))); segarkan(); });
}

function lembarTambah(tutup) {
  const L = lembar(tj('Tambah penyimpanan'), { tutup, keras: true });
  const gambar = async () => {
    const { disk } = await ambil('penyimpanan', 0), bisa = disk.filter((d) => d.bisa), tidak = disk.filter((d) => !d.bisa);
    if (!L.hidup) return;
    const sebut = (d) => [d.label || d.merek || d.alat, ukuran(d.ukuran), d.fs, d.alat].join(', ');
    const jenis = radio('jenis', tj('Jenis'), [['usb', tj('Disk USB'), tj('SSD, harddisk, atau flashdisk yang tercolok di STB. SSD paling awet untuk database.')], ['nas', tj('NAS di jaringan rumah'), tj('Lewat NFS. Pakai kabel LAN, karena database ikut terhenti kalau jaringannya putus.')]], 'usb');
    const nama = kolom({ name: 'nama', maxlength: 20, placeholder: 'ssd' }), uuid = bisa.length > 0 && pilih({ name: 'uuid' }, bisa.map((d) => [d.uuid, sebut(d)]), bisa[0].uuid), alamat = kolom({ name: 'alamat', placeholder: '192.0.2.10:/volume1/azzura' });
    const usb = h('div.isian', null, uuid ? ruang(tj('Disk'), uuid, tj('Isinya tidak dihapus. Data database ditaruh di folder tersendiri.')) : h('p.bantu.awas', null, tj('Belum ada disk USB yang bisa dipakai. Disknya harus sudah diformat ext4.')),
      tidak.length > 0 && h('ul.daftar.kotak', null, tidak.map((d) => h('li', null, h('div.utama-baris', null, h('span.nama', null, sebut(d)), h('p.uraian', null, tj('Belum bisa dipakai: ') + tjs(d.alasan)))))));
    const nas = h('div.isian', { hidden: true }, ruang(tj('Alamat folder NFS'), alamat, tj('Di setelan NFS NAS, izinkan alamat STB membaca dan menulis, dengan no_root_squash. Di Synology pilihannya "Squash: No mapping".')));
    const susun = () => { const n = jenis.querySelector(':checked').value === 'nas'; nas.hidden = !n; usb.hidden = n; };
    jenis.addEventListener('change', susun);
    L.isi(formulir([jenis, usb, nas, ruang(tj('Nama'), nama, tj('Huruf kecil dan angka, misalnya ssd atau nas1.'))], async (f) => {
      const n = f.get('jenis') === 'nas';
      if (!n && !uuid) throw new Error(tj('Belum ada disk USB yang bisa dipakai.'));
      const t = await minta('POST', 'penyimpanan', { nama: nama.value.trim(), jenis: f.get('jenis'), ...(n ? { alamat: alamat.value.trim() } : { uuid: uuid.value }) });
      L.tutup();
      pantau(t, segarkan);
    }, tj('Tambah'), { kaki: L.kaki }));
  };
  L.isi(memuat());
  gambar().catch((e) => L.isi(kotakGalat(e.message)));
  return L;
}

const penyimpanan = {
  judul: tj('Penyimpanan'), induk: 'plugin', jeda: 15000,
  muat: () => ambil('penyimpanan', 2000),
  tampil: ({ lokasi: l }) => [
    kepala(tj('Plugin'), h('a.tombol.utama', { href: '#/penyimpanan/baru' }, tj('Tambah')), tj('Disk USB dan NAS untuk menyimpan data database. Pilih tempatnya saat memasang database, atau pindahkan yang sudah ada.')),
    pilahPlugin('penyimpanan'),
    l.length ? h('ul.daftar.kotak', null, l.map((x) => h('li', { kunci: x.nama }, h('div.utama-baris', null, h('span.nama', null, x.nama),
      h('div.ket', null, x.tersambung ? status('jalan', tj('Tersambung')) : status('gagal', tj('Tidak tersambung')), h('span', null, sebutJenis(x)), x.tersambung && h('span', null, tj`sisa ${ukuran(x.bebas)} dari ${ukuran(x.total)}`), h('span', null, x.dipakai.length ? tj('dipakai ') + x.dipakai.join(', ') : tj('belum dipakai')))),
      h('div.kanan', null, !x.tersambung && tombol(tj('Sambungkan'), (e) => kerjakan(e.currentTarget, async () => { try { await pantau(await minta('POST', `penyimpanan/${en(x.nama)}/sambung`)); } finally { segarkan(); } }), { jenis: 'ringkas utama', 'aria-label': tj('Sambungkan ') + x.nama }),
        !x.dipakai.length && tombol(tj('Lepas'), (e) => lepasLokasi(e, x), { jenis: 'ringkas', 'aria-label': tj('Lepas ') + x.nama })))))
      : kosong(tj('Semua data masih di STB'), tj('Colokkan SSD atau harddisk USB berformat ext4, atau siapkan folder NFS di NAS, lalu tambahkan di sini.')),
  ],
  lembar: (_, tutup) => lembarTambah(tutup),
};

export const halamanPenyimpanan = { penyimpanan };
