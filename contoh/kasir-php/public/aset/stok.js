// Stok per gudang, kartu stok, transfer antar gudang, dan opname.
import { h, saya, boleh, api, ambil, rp, angka, waktu, tgl, hariIni, dialog, tanya, tabel, tanda, kartu, tombol, rincian, pilihan, pilihanKategori, halaman as pindahHalaman, muat, gagal, pesan, tunda, bertab, cariBarang, formulir } from './inti.js';

const JENIS = { jual: 'Penjualan', retur_jual: 'Retur pelanggan', batal_jual: 'Penjualan batal', beli: 'Pembelian', retur_beli: 'Retur ke pemasok', kirim: 'Kirim transfer', terima: 'Terima transfer', opname: 'Opname', rusak: 'Rusak', awal: 'Stok awal' };
const pilihGudang = (gudang, semua) => gudang.filter((g) => semua || g.cabang_id === saya.cabang).map((g) => [g.id, `${g.nama} (${g.cabang})`]);

async function kartuStok(b, gudang) {
  try {
    const v = await ambil(`stok/${b.varian_id}`, { gudang_id: gudang });
    await dialog(v.nama, () => [rincian([['SKU', v.sku], ['Stok', `${angka(v.jumlah)} ${v.satuan}`]]), h('h2', {}, 'Batch'),
      tabel([['Batch', (x) => [x.kode || `#${x.id}`, h('div', { class: 'redup kecil' }, x.pemasok ?? '')]], ['Kedaluwarsa', (x) => [tgl(x.kedaluwarsa), ' ', x.kedaluwarsa && x.kedaluwarsa < hariIni() && tanda('Lewat', 'bahaya')]], ['Sisa', (x) => angka(x.sisa), 'angka'], boleh('laporan.uang') && ['Nilai', (x) => rp(x.nilai_sisa), 'angka']], v.batch, { kosong: 'Tidak ada stok' }),
      h('h2', {}, 'Riwayat'), tabel([['Waktu', (x) => waktu(x.waktu)], ['Asal', (x) => `${JENIS[x.jenis]} #${x.sumber_id}`], ['Batch', (x) => x.batch], ['Jumlah', (x) => (x.jumlah > 0 ? '+' : '') + angka(x.jumlah), 'angka'], ['Saldo', (x) => angka(x.saldo), 'angka']], v.mutasi)], { lebar: true });
  } catch (e) {
    gagal(e);
  }
}

async function tabStok() {
  const [gudang, p] = await Promise.all([ambil('gudang'), pilihan()]);
  const g = pilihGudang(gudang);
  const s = { gudang_id: g[0][0], cari: '', kategori_id: '', saring: 'semua', halaman: 1 };
  const kotak = h('div', { class: 'tumpuk' });
  const segar = () => muat(kotak, async () => {
    const d = await ambil('stok', s);
    return [tabel([['Barang', (x) => [x.nama, h('div', { class: 'redup kecil' }, x.sku)]], ['Kategori', (x) => x.kategori], ['Kedaluwarsa terdekat', (x) => (x.kedaluwarsa ? tgl(x.kedaluwarsa) : '-')], boleh('laporan.uang') && ['Nilai', (x) => rp(x.nilai), 'angka'], ['Stok', (x) => [x.jumlah <= x.stok_minimum && [tanda(x.jumlah === 0 ? 'Habis' : 'Tipis', x.jumlah === 0 ? 'bahaya' : 'awas'), ' '], `${angka(x.jumlah)} ${x.satuan}`], 'angka']], d.baris, { klik: (x) => kartuStok(x, s.gudang_id), kosong: 'Tidak ada barang yang cocok' }), pindahHalaman(d.jumlah, s.halaman, 50, (n) => ((s.halaman = n), segar()))];
  });
  const ganti = tunda((k, v) => (Object.assign(s, { [k]: v, halaman: 1 }), segar()), 200);
  const pilih = (k, label, l) => h('label', { class: 'bidang' }, h('span', {}, label), h('select', { onchange: (e) => ganti(k, e.target.value) }, l.map(([v, t]) => h('option', { value: v }, t))));
  segar();
  return kartu(null, h('div', { class: 'tumpuk' }, h('div', { class: 'formulir' }, pilih('gudang_id', 'Gudang', g), pilih('kategori_id', 'Kategori', [['', 'Semua'], ...pilihanKategori(p.kategori)]), pilih('saring', 'Tampilkan', [['semua', 'Semua barang'], ['tipis', 'Yang menipis'], ['kosong', 'Yang habis']]), h('label', { class: 'bidang' }, h('span', {}, 'Cari'), h('input', { type: 'search', oninput: (e) => ganti('cari', e.target.value) }))), kotak));
}

/** Daftar barang yang bisa ditambah lewat pencarian. kolom: nama isian jumlahnya. */
export function daftarIsian(judulJumlah, { awal = 1, tambahan = [] } = {}) {
  const baris = [];
  const kotak = h('div');
  const lukis = () => kotak.replaceChildren(tabel([['Barang', (x) => [x.nama, h('div', { class: 'redup kecil' }, `${x.sku ?? ''} · ${x.satuan}`)]], [judulJumlah, (x) => x.n], ...tambahan.map(([j, , k]) => [j, (x) => x[k]]), ['', (x) => tombol('Hapus', () => (baris.splice(baris.indexOf(x), 1), lukis()), 'polos mungil hapus')]], baris, { kosong: 'Belum ada barang. Cari di atas untuk menambah.' }));
  const tambah = (x) => {
    if (baris.some((b) => b.id === x.id)) return pesan(`${x.nama} sudah ada di daftar`);
    const b = { ...x, n: h('input', { type: 'number', min: 0, value: x.awal ?? awal, style: 'width:100px', 'aria-label': `${judulJumlah} ${x.nama}` }) };
    for (const [, buat, k] of tambahan) b[k] = buat(x);
    baris.push(b);
    lukis();
    b.n.focus();
    b.n.select();
  };
  lukis();
  return { kotak, baris, tambah };
}

async function formulirTransfer(tutup) {
  const gudang = await ambil('gudang');
  const l = daftarIsian('Dikirim');
  return [formulir([{ k: 'dari_id', label: 'Dari', jenis: 'pilih', wajib: true, pilihan: pilihGudang(gudang) }, { k: 'ke_id', label: 'Ke', jenis: 'pilih', wajib: true, pilihan: pilihGudang(gudang, true) }, { k: 'catatan', label: 'Catatan', penuh: true }, { k: 'barang', jenis: 'sendiri', isi: () => ({ e: h('div', { class: 'tumpuk' }, cariBarang(l.tambah), l.kotak), baca: () => l.baris.map((b) => ({ varian_id: b.id, jumlah: +b.n.value })) }) }], {}, { tombol: 'Kirim', batal: () => tutup(), simpan: async (v) => tutup(await api('POST', 'transfer', v)) })];
}

async function bukaTransfer(id, segar) {
  try {
    const x = await ambil(`transfer/${id}`);
    const bisa = x.status === 'dikirim' && boleh('stok.transfer') && saya.daftar_cabang.some((c) => c.id === x.ke_cabang);
    const isi = x.barang.map((b) => ({ ...b, n: h('input', { type: 'number', min: 0, max: b.jumlah, value: b.jumlah, style: 'width:100px', 'aria-label': `Diterima ${b.nama}` }) }));
    const ok = await dialog(x.nomor, () => [rincian([['Dari', x.dari], ['Ke', x.ke], ['Dikirim', waktu(x.dikirim)], ['Diterima', x.diterima ? waktu(x.diterima) : tanda('Dalam perjalanan', 'awas')], x.catatan && ['Catatan', x.catatan]]), tabel([['Barang', (b) => b.nama], ['Dikirim', (b) => `${angka(b.jumlah)} ${b.satuan}`, 'angka'], ['Diterima', (b) => (bisa ? b.n : [angka(b.diterima), ' ', b.diterima !== null && b.diterima < b.jumlah && tanda(`kurang ${b.jumlah - b.diterima}`, 'bahaya')]), bisa ? '' : 'angka']], isi)],
      { lebar: true, bawah: (t) => bisa && tombol('Terima barang', () => api('POST', `transfer/${id}/terima`, { barang: isi.map((b) => ({ varian_id: b.varian_id, diterima: +b.n.value })) }).then(() => t(true)).catch(gagal), 'utama') });
    if (ok) (pesan('Transfer diterima'), segar());
  } catch (e) {
    gagal(e);
  }
}

const tabTransfer = async (kotak) => {
  const segar = () => muat(kotak, () => tabTransfer(kotak));
  const l = await ambil('transfer');
  return kartu(null, h('div', { class: 'tumpuk' }, boleh('stok.transfer') && h('div', { class: 'baris' }, tombol('Kirim barang', async () => {
    const t = await dialog('Kirim barang ke gudang lain', (tutup) => {
      const k = h('div', { class: 'tumpuk' });
      muat(k, () => formulirTransfer(tutup));
      return k;
    }, { lebar: true });
    if (t) (pesan('Barang dikirim'), segar());
  }, 'utama', 'tambah')), tabel([['Nomor', (x) => x.nomor], ['Dari', (x) => x.dari], ['Ke', (x) => x.ke], ['Dikirim', (x) => waktu(x.dikirim)], ['Barang', (x) => angka(x.barang), 'angka'], ['Status', (x) => (x.status === 'diterima' ? tanda('Diterima', 'baik') : tanda('Dalam perjalanan', 'awas'))]], l, { klik: (x) => bukaTransfer(x.id, segar), kosong: 'Belum ada transfer' })));
};

async function bukaOpname(id, segar) {
  try {
    const o = await ambil(`opname/${id}`);
    const beda = o.barang.filter((b) => b.selisih !== 0);
    const aksi = await dialog(o.nomor, () => [rincian([['Gudang', o.gudang], ['Dihitung', waktu(o.dibuat)], ['Barang', `${o.barang.length}, ${beda.length} berselisih`], o.catatan && ['Catatan', o.catatan]]), tabel([['Barang', (b) => b.nama], ['Tercatat', (b) => angka(b.tercatat), 'angka'], ['Fisik', (b) => angka(b.fisik), 'angka'], ['Selisih', (b) => (b.selisih === 0 ? '-' : h('strong', { class: b.selisih < 0 ? 'bahaya' : '' }, (b.selisih > 0 ? '+' : '') + angka(b.selisih))), 'angka'], boleh('laporan.uang') && o.status === 'sah' && ['Nilai', (b) => rp(b.nilai), 'angka']], [...beda, ...o.barang.filter((b) => b.selisih === 0)])],
      { lebar: true, bawah: (t) => o.status === 'hitung' && boleh('stok.sahkan') && [tombol('Buang hitungan ini', () => t('batal'), 'hapus'), tombol('Sahkan', () => t('sahkan'), 'utama')] });
    if (!aksi || !(await tanya(aksi === 'sahkan' ? 'Sahkan opname?' : 'Buang hitungan?', aksi === 'sahkan' ? `Stok ${beda.length} barang akan disesuaikan dengan hasil hitung.` : 'Stok tidak berubah dan hitungan ini ditandai batal.', aksi === 'sahkan' ? 'Sahkan' : 'Buang'))) return;
    await api('POST', `opname/${id}/${aksi}`);
    pesan('Tersimpan');
    segar();
  } catch (e) {
    gagal(e);
  }
}

const tabOpname = async (kotak) => {
  const segar = () => muat(kotak, () => tabOpname(kotak));
  const [l, gudang] = await Promise.all([ambil('opname'), ambil('gudang')]);
  return kartu(null, h('div', { class: 'tumpuk' }, boleh('stok.opname') && h('div', { class: 'baris' }, tombol('Hitung stok', async () => {
    const t = await dialog('Hitung stok', (tutup) => {
      const d = daftarIsian('Jumlah di rak', { awal: '' });
      return formulir([{ k: 'gudang_id', label: 'Gudang', jenis: 'pilih', wajib: true, pilihan: pilihGudang(gudang) }, { k: 'catatan', label: 'Catatan' }, { k: 'barang', jenis: 'sendiri', isi: () => ({ e: h('div', { class: 'tumpuk' }, cariBarang(d.tambah), d.kotak), baca: () => d.baris.map((b) => ({ varian_id: b.id, fisik: b.n.value === '' ? null : +b.n.value })) }) }], { gudang_id: pilihGudang(gudang)[0][0] }, { tombol: 'Simpan hitungan', batal: () => tutup(), simpan: async (v) => tutup(await api('POST', 'opname', v)) });
    }, { lebar: true });
    if (t) (pesan('Hitungan disimpan dan menunggu disahkan'), segar());
  }, 'utama', 'tambah')), tabel([['Nomor', (o) => o.nomor], ['Gudang', (o) => o.gudang], ['Petugas', (o) => o.petugas], ['Dihitung', (o) => waktu(o.dibuat)], ['Barang', (o) => angka(o.barang), 'angka'], boleh('laporan.uang') && ['Nilai selisih', (o) => (o.status === 'sah' ? rp(o.nilai) : '-'), 'angka'], ['Status', (o) => ({ hitung: tanda('Menunggu disahkan', 'awas'), sah: tanda('Sah', 'baik'), batal: tanda('Dibuang') })[o.status]]], l, { klik: (o) => bukaOpname(o.id, segar), kosong: 'Belum ada opname' })));
};

export default async function stok([tab]) {
  return [h('div', { class: 'kepala' }, h('h1', {}, 'Stok')), bertab([['stok', 'Stok', 'stok.lihat', tabStok], ['transfer', 'Transfer', 'stok.lihat', tabTransfer], ['opname', 'Opname', 'stok.lihat', tabOpname]], tab, (k) => (location.hash = `#/stok/${k}`))];
}
