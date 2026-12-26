// Pengguna, peran, setelan toko, cabang, gudang, mesin kasir, dan catatan perubahan.
import { h, api, ambil, angka, waktu, dialog, dialogFormulir, tanya, tabel, tanda, kartu, tombol, muat, gagal, pesan, bertab, formulir } from './inti.js';

const centangBanyak = (daftar, terpilih) => {
  const l = daftar.map(([id, nama]) => [id, h('input', { type: 'checkbox', checked: terpilih.includes(id) }), nama]);
  return { l, baca: () => l.filter(([, e]) => e.checked).map(([id]) => id) };
};

const tabPengguna = async (kotak) => {
  const segar = () => muat(kotak, () => tabPengguna(kotak));
  const d = await ambil('pengguna');
  const ubah = async (g) => (await dialogFormulir(g ? `Ubah ${g.nama}` : 'Pengguna baru', [{ k: 'nama', label: 'Nama', wajib: true }, { k: 'nama_masuk', label: 'Nama masuk', wajib: true, sifat: { autocapitalize: 'none' } }, { k: 'peran_id', label: 'Peran', jenis: 'pilih', wajib: true, pilihan: d.peran.map((p) => [p.id, p.nama]) }, { k: 'sandi', label: g ? 'Kata sandi baru' : 'Kata sandi', jenis: 'sandi', wajib: !g, ket: g ? 'Kosongkan kalau tidak diganti' : '8 sampai 72 huruf' },
    { k: 'cabang', label: 'Boleh membuka cabang', jenis: 'sendiri', isi: (v) => {
      const c = centangBanyak(d.cabang.map((x) => [x.id, x.nama]), v ?? []);
      return { e: h('div', { class: 'baris' }, c.l.map(([, e, n]) => h('label', { class: 'centang' }, e, n))), baca: c.baca };
    } }, { k: 'aktif', label: 'Boleh masuk', jenis: 'ya', bawaan: true }], g ? { ...g, sandi: '' } : { cabang: d.cabang.length === 1 ? [d.cabang[0].id] : [] }, (v) => api(g ? 'PUT' : 'POST', g ? `pengguna/${g.id}` : 'pengguna', { ...v, sandi: v.sandi || undefined }))) && (pesan('Pengguna disimpan'), segar());
  return kartu(null, h('div', { class: 'tumpuk' }, h('div', {}, tombol('Pengguna baru', () => ubah(), 'utama', 'tambah')), tabel([['Nama', (g) => [g.nama, h('div', { class: 'redup kecil' }, g.nama_masuk)]], ['Peran', (g) => g.peran], ['Cabang', (g) => g.cabang.map((c) => d.cabang.find((x) => x.id === c)?.kode).join(', ')], ['Terakhir masuk', (g) => (g.terakhir_masuk ? waktu(g.terakhir_masuk) : '-')], ['Status', (g) => (g.aktif ? tanda('Aktif', 'baik') : tanda('Dimatikan'))]], d.pengguna, { klik: ubah })));
};

const tabPeran = async (kotak) => {
  const segar = () => muat(kotak, () => tabPeran(kotak));
  const d = await ambil('pengguna');
  const kelompok = [...new Set(d.izin.map((i) => i.kelompok))];
  const ubah = async (p) => {
    const ok = await dialog(p ? `Peran ${p.nama}` : 'Peran baru', (t) => formulir([{ k: 'nama', label: 'Nama peran', wajib: true, penuh: true }, { k: 'izin', jenis: 'sendiri', isi: () => {
      const c = centangBanyak(d.izin.map((i) => [i.id, i.ket]), d.izin.filter((i) => p?.izin.includes(i.kode)).map((i) => i.id));
      return { e: h('div', { class: 'kisi', style: 'grid-template-columns:repeat(auto-fit,minmax(240px,1fr))' }, kelompok.map((k) => h('div', {}, h('h2', {}, k), c.l.filter(([id]) => d.izin.find((i) => i.id === id).kelompok === k).map(([, e, n]) => h('label', { class: 'centang' }, e, n))))), baca: c.baca };
    } }], p ?? {}, { batal: () => t(), simpan: async (v) => t(await api(p ? 'PUT' : 'POST', p ? `peran/${p.id}` : 'peran', v)) }), { lebar: true, bawah: (t) => p && !p.bawaan && !p.pengguna && tombol('Hapus peran', () => t('hapus'), 'hapus') });
    if (ok === 'hapus') {
      if (!(await tanya('Hapus peran?', `Peran ${p.nama} akan dihapus.`, 'Hapus', true))) return;
      await api('DELETE', `peran/${p.id}`).catch(gagal);
    }
    if (ok) (pesan('Tersimpan'), segar());
  };
  return kartu(null, h('div', { class: 'tumpuk' }, h('div', {}, tombol('Peran baru', () => ubah(), 'utama', 'tambah')), tabel([['Peran', (p) => p.nama], ['Izin', (p) => `${p.izin.length} dari ${d.izin.length}`, 'angka'], ['Pengguna', (p) => angka(p.pengguna), 'angka']], d.peran, { klik: ubah })));
};

const tabToko = async (kotak) => {
  const segar = () => muat(kotak, () => tabToko(kotak));
  const d = await ambil('sistem');
  const simpan = (jalur, judul, bidang, x) => dialogFormulir(judul, bidang, x, (v) => api(x ? 'PUT' : 'POST', x ? `sistem/${jalur}/${x.id}` : `sistem/${jalur}`, v)).then((ok) => ok && (pesan('Tersimpan'), segar()));
  const aktif = { k: 'aktif', label: 'Aktif', jenis: 'ya', bawaan: true };
  const cabang = (x) => simpan('cabang', x ? 'Ubah cabang' : 'Cabang baru', [{ k: 'nama', label: 'Nama', wajib: true }, { k: 'kode', label: 'Kode', wajib: true, sifat: { maxlength: 8 } }, { k: 'telepon', label: 'Telepon' }, { k: 'alamat', label: 'Alamat', penuh: true }, aktif], x);
  const gudang = (x) => simpan('gudang', x ? 'Ubah gudang' : 'Gudang baru', [{ k: 'nama', label: 'Nama', wajib: true }, { k: 'kode', label: 'Kode', wajib: true }, { k: 'cabang_id', label: 'Cabang', jenis: 'pilih', wajib: true, pilihan: d.cabang.map((c) => [c.id, c.nama]) }, { k: 'jenis', label: 'Jenis', jenis: 'pilih', wajib: true, pilihan: [['toko', 'Rak toko'], ['gudang', 'Gudang belakang']] }, aktif], x);
  const mesin = (x) => simpan('mesin', x ? 'Ubah mesin kasir' : 'Mesin kasir baru', [{ k: 'nama', label: 'Nama', wajib: true }, { k: 'kode', label: 'Kode', wajib: true }, { k: 'gudang_id', label: 'Mengambil stok dari', jenis: 'pilih', wajib: true, pilihan: d.gudang.map((g) => [g.id, g.nama]) }, aktif], x);
  const status = ['', (x) => (x.aktif ? '' : tanda('Nonaktif'))];
  return h('div', { class: 'kisi' }, kartu('Toko', formulir([{ k: 'nama_toko', label: 'Nama toko', wajib: true, penuh: true }, { k: 'kaki_struk', label: 'Tulisan di bawah struk', penuh: true }, { k: 'npwp', label: 'NPWP' }, { k: 'bulat_tunai', label: 'Pembulatan tunai (Rp)', jenis: 'angka', sifat: { min: 1 } }, { k: 'belanja_per_poin', label: 'Belanja untuk 1 poin (Rp)', jenis: 'angka', sifat: { min: 1 } }, { k: 'nilai_poin', label: 'Nilai 1 poin (Rp)', jenis: 'angka', sifat: { min: 1 } }, { k: 'tempo_piutang', label: 'Tempo piutang (hari)', jenis: 'angka', sifat: { min: 0 } }, { k: 'hari_retur', label: 'Batas retur (hari)', jenis: 'angka', sifat: { min: 0 } }, { k: 'hari_kedaluwarsa', label: 'Ingatkan kedaluwarsa (hari)', jenis: 'angka', sifat: { min: 0 } }], d.setelan, { simpan: async (v) => (await api('PUT', 'sistem/setelan', v), pesan('Setelan disimpan')) })),
    h('div', { class: 'tumpuk' }, kartu('Cabang', h('div', { class: 'tumpuk' }, tabel([['Nama', (x) => x.nama], ['Kode', (x) => x.kode], ['Alamat', (x) => x.alamat], status], d.cabang, { klik: cabang }), h('div', {}, tombol('Tambah cabang', () => cabang(), 'mungil')))), kartu('Gudang', h('div', { class: 'tumpuk' }, tabel([['Nama', (x) => x.nama], ['Kode', (x) => x.kode], ['Stok', (x) => angka(x.stok), 'angka'], status], d.gudang, { klik: gudang }), h('div', {}, tombol('Tambah gudang', () => gudang(), 'mungil')))), kartu('Mesin kasir', h('div', { class: 'tumpuk' }, tabel([['Nama', (x) => x.nama], ['Kode', (x) => x.kode], ['Gudang', (x) => x.gudang], status], d.mesin, { klik: mesin }), h('div', {}, tombol('Tambah mesin', () => mesin(), 'mungil'))))));
};

const PERBUATAN = {
  'beli.retur': 'Retur ke pemasok', 'cabang.simpan': 'Ubah cabang', 'gudang.simpan': 'Ubah gudang', 'harga.massal': 'Ubah harga massal', 'mesin.simpan': 'Ubah mesin kasir', 'pelanggan.poin': 'Ubah poin', 'pengguna.simpan': 'Ubah pengguna',
  'penjualan.batal': 'Batalkan penjualan', 'penjualan.retur': 'Retur penjualan', 'peran.simpan': 'Ubah peran', 'produk.simpan': 'Ubah produk', 'promo.simpan': 'Ubah promo', 'sandi.ganti': 'Ganti kata sandi', 'setelan.ubah': 'Ubah setelan',
  'shift.tutup': 'Tutup shift', 'stok.opname': 'Sahkan opname', 'voucher.buat': 'Buat voucher',
};
const isiJejak = (v) => (typeof v === 'number' ? angka(v) : typeof v === 'object' ? JSON.stringify(v) : v);

const tabJejak = async (kotak, hal = 1) => {
  const d = await ambil('sistem/jejak', { halaman: hal });
  const ke = (n) => muat(kotak, () => tabJejak(kotak, n));
  return kartu(null, tabel([['Waktu', (j) => waktu(j.waktu)], ['Pengguna', (j) => j.pengguna ?? 'Sistem'], ['Perbuatan', (j) => PERBUATAN[j.aksi] ?? j.aksi], ['Rincian', (j) => h('div', { class: 'kecil redup', style: 'word-break:break-word;min-width:200px' }, j.rinci ? Object.entries(j.rinci).map(([k, v]) => `${k.replaceAll('_', ' ')}: ${isiJejak(v)}`).join(', ') : `#${j.objek_id ?? '-'}`)], ['Alamat', (j) => j.ip]], d.baris), h('div', { class: 'baris', style: 'justify-content:flex-end' }, hal > 1 && tombol('Lebih baru', () => ke(hal - 1), 'mungil'), d.baris.length === 100 && tombol('Lebih lama', () => ke(hal + 1), 'mungil')));
};

export default async function sistem([tab]) {
  return [h('div', { class: 'kepala' }, h('h1', {}, 'Sistem')), bertab([['pengguna', 'Pengguna', 'pengguna.ubah', tabPengguna], ['peran', 'Peran dan izin', 'pengguna.ubah', tabPeran], ['toko', 'Toko dan cabang', 'setelan.ubah', tabToko], ['jejak', 'Catatan perubahan', 'jejak.lihat', tabJejak]], tab, (k) => (location.hash = `#/sistem/${k}`))];
}
