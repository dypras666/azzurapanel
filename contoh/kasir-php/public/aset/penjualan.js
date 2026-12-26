// Riwayat penjualan, struk, retur, dan pembatalan.
import { h, boleh, api, ambil, rp, angka, waktu, hariIni, dialog, tabel, tanda, kartu, tombol, formulir, halaman as pindahHalaman, muat, gagal, pesan, tunda, dialogFormulir } from './inti.js';
import { struk, cetak } from './struk.js';

const status = (p) => (p.status === 'batal' ? tanda('Batal', 'bahaya') : p.diretur > 0 ? tanda(p.diretur >= p.total ? 'Diretur semua' : 'Diretur sebagian', 'awas') : null);

function formulirRetur(p, tutup) {
  const bisa = p.barang.filter((b) => b.jumlah > b.diretur);
  const isi = bisa.map((b) => ({ b, n: h('input', { type: 'number', min: 0, max: b.jumlah - b.diretur, value: 0, style: 'width:80px', 'aria-label': `Jumlah retur ${b.nama}` }), layak: h('input', { type: 'checkbox', checked: true, 'aria-label': `${b.nama} masih layak jual` }) }));
  return [tabel([['Barang', (x) => [x.b.nama, h('div', { class: 'redup kecil' }, `dibeli ${angka(x.b.jumlah)} ${x.b.satuan}${x.b.diretur ? `, sudah diretur ${x.b.diretur}` : ''}`)]], ['Diretur', (x) => x.n], ['Layak jual', (x) => x.layak]], isi),
    formulir([{ k: 'alasan', label: 'Alasan', wajib: true, penuh: true }], {}, { tombol: 'Simpan retur', batal: () => tutup(), simpan: async (v) => tutup(await api('POST', `penjualan/${p.id}/retur`, { ...v, barang: isi.filter((x) => +x.n.value > 0).map((x) => ({ rinci_id: x.b.id, jumlah: +x.n.value, layak: x.layak.checked })) })) })];
}

async function buka(id, segar) {
  try {
    const p = await ambil(`penjualan/${id}`);
    const aksi = await dialog(p.nomor, () => struk(p), { bawah: (t) => [p.status === 'selesai' && boleh('kasir.batal') && !p.retur.length && tombol('Batalkan', () => t('batal'), 'hapus'), p.status === 'selesai' && boleh('kasir.retur') && p.barang.some((b) => b.jumlah > b.diretur) && tombol('Retur', () => t('retur')), tombol('Cetak', () => cetak(p), 'utama', 'cetak')].filter(Boolean) });
    let hasil;
    if (aksi === 'retur') hasil = await dialog(`Retur ${p.nomor}`, (t) => formulirRetur(p, t));
    if (aksi === 'batal') hasil = await dialogFormulir(`Batalkan ${p.nomor}?`, [{ k: 'alasan', label: 'Alasan', wajib: true, penuh: true, ket: 'Hanya bisa di shift yang sama. Stok dan uangnya dikembalikan.' }], {}, (v) => api('POST', `penjualan/${id}/batal`, v), { tombol: 'Batalkan penjualan' });
    if (!hasil) return;
    const r = hasil.retur.at(-1);
    const kembali = [r.tunai > 0 && `kembalikan ${rp(r.tunai)} tunai`, r.potong_piutang > 0 && `piutang berkurang ${rp(r.potong_piutang)}`, r.nilai_poin > 0 && `${rp(r.nilai_poin)} kembali jadi poin`].filter(Boolean);
    pesan([aksi === 'batal' ? 'Penjualan dibatalkan' : 'Retur disimpan', kembali.join(', ')].filter(Boolean).join(': '));
    segar();
    buka(id, segar);
  } catch (e) {
    gagal(e);
  }
}

export default async function penjualan() {
  const s = { dari: hariIni(), sampai: hariIni(), cari: '', halaman: 1 };
  const kotak = h('div', { class: 'tumpuk' });
  const segar = () => muat(kotak, async () => {
    const d = await ambil('penjualan', s);
    return [h('p', { class: 'redup' }, `${angka(d.jumlah)} transaksi, ${rp(d.total)}`), tabel([['Nomor', (p) => [p.nomor, ' ', status(p)]], ['Waktu', (p) => waktu(p.waktu)], ['Kasir', (p) => `${p.kasir} · ${p.mesin}`], ['Pelanggan', (p) => p.pelanggan ?? ''], ['Bayar', (p) => p.bayar], ['Barang', (p) => angka(p.barang), 'angka'], ['Total', (p) => rp(p.total), 'angka']], d.baris, { klik: (p) => buka(p.id, segar), kosong: 'Tidak ada penjualan di rentang ini' }),
      pindahHalaman(d.jumlah, s.halaman, 50, (n) => ((s.halaman = n), segar()))];
  });
  const ganti = tunda((k, v) => (Object.assign(s, { [k]: v, halaman: 1 }), segar()), 200);
  segar();
  return [h('div', { class: 'kepala' }, h('h1', {}, 'Penjualan')), kartu(null, h('div', { class: 'tumpuk' }, h('div', { class: 'formulir' }, h('label', { class: 'bidang' }, h('span', {}, 'Dari'), h('input', { type: 'date', value: s.dari, oninput: (e) => e.target.value && ganti('dari', e.target.value) })), h('label', { class: 'bidang' }, h('span', {}, 'Sampai'), h('input', { type: 'date', value: s.sampai, oninput: (e) => e.target.value && ganti('sampai', e.target.value) })), h('label', { class: 'bidang' }, h('span', {}, 'Cari'), h('input', { type: 'search', placeholder: 'Nomor struk atau pelanggan', oninput: (e) => ganti('cari', e.target.value) }))), kotak))];
}
