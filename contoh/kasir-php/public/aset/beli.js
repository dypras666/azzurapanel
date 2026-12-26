// Pesanan ke pemasok, penerimaan barang, hutang, dan data pemasok.
import { h, boleh, api, ambil, saya, rp, angka, waktu, tgl, dialog, dialogFormulir, tanya, tabel, tanda, kartu, tombol, rincian, muat, gagal, pesan, bertab, cariBarang, formulir, isianUang, bacaUang } from './inti.js';
import { daftarIsian } from './stok.js';

const STATUS = { draf: ['Draf', ''], dipesan: ['Dipesan', 'awas'], sebagian: ['Diterima sebagian', 'awas'], selesai: ['Selesai', 'baik'], batal: ['Batal', 'bahaya'] };
const status = (s) => tanda(...STATUS[s]);

async function formulirPesan(tutup) {
  const [pemasok, gudang] = await Promise.all([ambil('pemasok'), ambil('gudang')]);
  const jumlah = h('strong', { class: 'angka' });
  const hitung = () => (jumlah.textContent = rp(l.baris.reduce((a, b) => a + (+b.n.value || 0) * (bacaUang(b.harga) ?? 0) * (b.ppn.checked ? 1.11 : 1), 0) | 0));
  const l = daftarIsian('Jumlah', { tambahan: [['Harga beli', (x) => isianUang(x.harga_beli ? x.harga_beli * x.isi : null, { style: 'width:130px', 'aria-label': `Harga beli ${x.nama}` }), 'harga'], ['PPN 11%', () => h('input', { type: 'checkbox', checked: true }), 'ppn']] });
  l.kotak.addEventListener('input', hitung);
  const pilih = async (v) => {
    const s = await ambil(`kasir/varian/${v.id}`);
    const x = s.length === 1 ? s[0] : await dialog(`Pesan ${v.nama} dalam satuan apa?`, (t) => tabel([['Satuan', (y) => y.nama], ['Isi', (y) => angka(y.isi), 'angka']], s, { klik: t }));
    if (x) (l.tambah({ id: x.id, nama: v.nama, sku: v.sku, satuan: `${x.satuan}${x.isi > 1 ? ` isi ${angka(x.isi)}` : ''}`, isi: x.isi, harga_beli: v.harga_beli }), hitung());
  };
  hitung();
  return formulir([{ k: 'pemasok_id', label: 'Pemasok', jenis: 'pilih', wajib: true, pilihan: pemasok.map((p) => [p.id, p.nama]) }, { k: 'gudang_id', label: 'Dikirim ke', jenis: 'pilih', wajib: true, pilihan: gudang.filter((g) => g.cabang_id === saya.cabang).map((g) => [g.id, g.nama]) }, { k: 'catatan', label: 'Catatan', penuh: true },
    { k: 'barang', jenis: 'sendiri', isi: () => ({ e: h('div', { class: 'tumpuk' }, cariBarang((x) => pilih(x).catch(gagal)), l.kotak, h('div', { class: 'kanan' }, 'Perkiraan total ', jumlah)), baca: () => l.baris.map((b) => ({ id: b.id, jumlah: +b.n.value, harga: bacaUang(b.harga), pajak_bp: b.ppn.checked ? 1100 : 0 })) }) }, { k: 'pesan', label: 'Langsung kirim ke pemasok, bukan draf', jenis: 'ya', bawaan: true, penuh: true }], {}, { tombol: 'Simpan pesanan', batal: () => tutup(), simpan: async (v) => tutup(await api('POST', 'pembelian', v)) });
}

function formulirTerima(p, tutup) {
  const isi = p.barang.filter((b) => b.jumlah > b.diterima).map((b) => ({ b, n: h('input', { type: 'number', min: 0, max: b.jumlah - b.diterima, value: b.jumlah - b.diterima, style: 'width:90px', 'aria-label': `Diterima ${b.nama}` }), kode: h('input', { maxlength: 40, style: 'width:120px', 'aria-label': `Kode batch ${b.nama}` }), habis: h('input', { type: 'date', style: 'width:150px', 'aria-label': `Kedaluwarsa ${b.nama}` }) }));
  return [tabel([['Barang', (x) => [x.b.nama, h('div', { class: 'redup kecil' }, `sisa ${angka(x.b.jumlah - x.b.diterima)} ${x.b.satuan}`)]], ['Diterima', (x) => x.n], ['Kode batch', (x) => x.kode], ['Kedaluwarsa', (x) => x.habis]], isi),
    formulir([{ k: 'faktur', label: 'Nomor faktur pemasok', penuh: true }], {}, { tombol: 'Terima barang', batal: () => tutup(), simpan: async (v) => tutup(await api('POST', `pembelian/${p.id}/terima`, { ...v, barang: isi.filter((x) => +x.n.value > 0).map((x) => ({ rinci_id: x.b.id, jumlah: +x.n.value, kode: x.kode.value.trim(), ...(x.habis.value && { kedaluwarsa: x.habis.value }) })) })) })];
}

function formulirRetur(t, tutup) {
  const isi = t.barang.filter((b) => b.sisa > 0).map((b) => ({ b, n: h('input', { type: 'number', min: 0, max: b.sisa, value: 0, style: 'width:90px', 'aria-label': `Retur ${b.nama}` }) }));
  return [tabel([['Barang', (x) => [x.b.nama, h('div', { class: 'redup kecil' }, `batch ${x.b.kode || '-'}, sisa ${angka(x.b.sisa)}`)]], ['Dikembalikan', (x) => x.n]], isi, { kosong: 'Semua barang dari penerimaan ini sudah terjual atau dipindahkan' }),
    formulir([{ k: 'alasan', label: 'Alasan', wajib: true, penuh: true }], {}, { tombol: 'Kembalikan ke pemasok', batal: () => tutup(), simpan: async (v) => tutup(await api('POST', `penerimaan/${t.id}/retur`, { ...v, barang: isi.filter((x) => +x.n.value > 0).map((x) => ({ rinci_id: x.b.id, jumlah: +x.n.value })) })) })];
}

const bayar = (id, sisa, nama) => dialogFormulir(`Bayar hutang ${nama}`, [{ k: 'jumlah', label: 'Jumlah', jenis: 'uang', wajib: true, bawaan: sisa }, { k: 'akun', label: 'Dari', jenis: 'pilih', wajib: true, pilihan: [['1-1200', 'Bank'], ['1-1000', 'Kas besar']] }, { k: 'rujukan', label: 'Nomor bukti', penuh: true }], { akun: '1-1200' }, (v) => api('POST', `hutang/${id}/bayar`, v), { tombol: 'Bayar' });

async function buka(id, segar) {
  try {
    const p = await ambil(`pembelian/${id}`);
    const lagi = (ok, teks) => ok && (pesan(teks), segar(), buka(id, segar));
    const aksi = await dialog(p.nomor, (tutup) => [rincian([['Pemasok', p.pemasok], ['Gudang', p.gudang], ['Tanggal', tgl(p.tanggal)], ['Status', status(p.status)], ['Total', rp(p.total)], p.catatan && ['Catatan', p.catatan]]),
      tabel([['Barang', (b) => [b.nama, h('div', { class: 'redup kecil' }, b.sku)]], ['Dipesan', (b) => `${angka(b.jumlah)} ${b.satuan}`, 'angka'], ['Diterima', (b) => angka(b.diterima), 'angka'], ['Harga', (b) => rp(b.harga), 'angka'], ['Jumlah', (b) => rp(b.jumlah * b.harga), 'angka']], p.barang),
      p.penerimaan.length > 0 && [h('h2', {}, 'Penerimaan'), tabel([['Nomor', (t) => [t.nomor, h('div', { class: 'redup kecil' }, `${waktu(t.waktu)} · ${t.penerima}${t.faktur ? ` · ${t.faktur}` : ''}`)]], ['Nilai', (t) => rp(t.nilai + t.pajak), 'angka'], ['Hutang', (t) => (t.hutang ? [rp(t.hutang), h('div', { class: 'redup kecil' }, `tempo ${tgl(t.jatuh_tempo)}`)] : tanda('Lunas', 'baik')), 'angka'], ['', (t) => h('div', { class: 'baris' }, boleh('beli.terima') && tombol('Retur', () => tutup(['retur', t]), 'mungil'), t.hutang > 0 && boleh('hutang.bayar') && tombol('Bayar', () => tutup(['bayar', t]), 'mungil'))]], p.penerimaan)]],
    { lebar: true, bawah: (t) => [['draf', 'dipesan'].includes(p.status) && boleh('beli.ubah') && tombol('Batalkan', () => t(['batal']), 'hapus'), p.status === 'draf' && boleh('beli.ubah') && tombol('Kirim ke pemasok', () => t(['pesan']), 'utama'), ['dipesan', 'sebagian'].includes(p.status) && boleh('beli.terima') && tombol('Terima barang', () => t(['terima']), 'utama')].filter(Boolean) });
    if (!aksi) return;
    const [apa, t] = aksi;
    if (apa === 'terima') lagi(await dialog(`Terima ${p.nomor}`, (x) => formulirTerima(p, x), { lebar: true }), 'Barang masuk ke gudang');
    if (apa === 'retur') lagi(await dialog(`Retur ${t.nomor}`, (x) => formulirRetur(t, x), { lebar: true }), 'Retur disimpan');
    if (apa === 'bayar') lagi(await bayar(t.hutang_id, t.hutang, p.pemasok), 'Pembayaran disimpan');
    if (apa === 'pesan') lagi(await api('POST', `pembelian/${id}/pesan`), 'Pesanan dikirim');
    if (apa === 'batal' && (await tanya('Batalkan pesanan?', `${p.nomor} tidak bisa diterima lagi sesudah dibatalkan.`, 'Batalkan pesanan', true))) lagi(await api('POST', `pembelian/${id}/batal`), 'Pesanan dibatalkan');
  } catch (e) {
    gagal(e);
  }
}

const tabPesanan = async (kotak) => {
  const segar = () => muat(kotak, () => tabPesanan(kotak));
  const l = await ambil('pembelian');
  return kartu(null, h('div', { class: 'tumpuk' }, boleh('beli.ubah') && h('div', { class: 'baris' }, tombol('Pesanan baru', async () => {
    const x = await dialog('Pesanan baru', (t) => {
      const k = h('div', { class: 'tumpuk' });
      muat(k, () => formulirPesan(t));
      return k;
    }, { lebar: true });
    if (x) (pesan('Pesanan disimpan'), segar());
  }, 'utama', 'tambah')), tabel([['Nomor', (b) => b.nomor], ['Tanggal', (b) => tgl(b.tanggal)], ['Pemasok', (b) => b.pemasok], ['Gudang', (b) => b.gudang], ['Barang', (b) => angka(b.barang), 'angka'], ['Total', (b) => rp(b.total), 'angka'], ['Hutang', (b) => (b.hutang ? rp(b.hutang) : '-'), 'angka'], ['Status', (b) => status(b.status)]], l, { klik: (b) => buka(b.id, segar), kosong: 'Belum ada pesanan' })));
};

const tabHutang = async (kotak) => {
  const segar = () => muat(kotak, () => tabHutang(kotak));
  const l = await ambil('hutang');
  return kartu(null, tabel([['Pemasok', (x) => x.pemasok], ['Faktur', (x) => [x.faktur || x.nomor, h('div', { class: 'redup kecil' }, tgl(x.waktu))]], ['Jatuh tempo', (x) => [tgl(x.jatuh_tempo), ' ', x.lewat > 0 && tanda(`lewat ${x.lewat} hari`, 'bahaya')]], ['Sisa', (x) => rp(x.sisa), 'angka'], boleh('hutang.bayar') && ['', (x) => tombol('Bayar', async () => (await bayar(x.id, x.sisa, x.pemasok)) && (pesan('Pembayaran disimpan'), segar()), 'mungil')]], l, { kosong: 'Tidak ada hutang', kaki: l.length ? [['Jumlah', '', 3], [rp(l.reduce((a, x) => a + x.sisa, 0)), 'angka'], boleh('hutang.bayar') && ['']].filter(Boolean) : undefined }));
};

const tabPemasok = async (kotak) => {
  const segar = () => muat(kotak, () => tabPemasok(kotak));
  const l = await ambil('pemasok');
  const ubah = async (p) => (await dialogFormulir(p ? 'Ubah pemasok' : 'Pemasok baru', [{ k: 'nama', label: 'Nama', wajib: true }, { k: 'kode', label: 'Kode', wajib: true }, { k: 'telepon', label: 'Telepon' }, { k: 'tempo_hari', label: 'Tempo pembayaran (hari)', jenis: 'angka', bawaan: 0, sifat: { min: 0, max: 365 } }, { k: 'alamat', label: 'Alamat', penuh: true }], p, (v) => api(p ? 'PUT' : 'POST', p ? `pemasok/${p.id}` : 'pemasok', v))) && (pesan('Pemasok disimpan'), segar());
  return kartu(null, h('div', { class: 'tumpuk' }, boleh('beli.ubah') && h('div', { class: 'baris' }, tombol('Pemasok baru', () => ubah(), 'utama', 'tambah')), tabel([['Nama', (p) => [p.nama, h('div', { class: 'redup kecil' }, p.kode)]], ['Telepon', (p) => p.telepon], ['Tempo', (p) => (p.tempo_hari ? `${p.tempo_hari} hari` : 'Tunai')], ['Barang', (p) => angka(p.barang), 'angka'], ['Hutang', (p) => (p.hutang ? rp(p.hutang) : '-'), 'angka']], l, { klik: boleh('beli.ubah') ? ubah : undefined })));
};

export default async function beli([tab]) {
  return [h('div', { class: 'kepala' }, h('h1', {}, 'Pembelian')), bertab([['pesanan', 'Pesanan', 'beli.lihat', tabPesanan], ['hutang', 'Hutang', 'beli.lihat', tabHutang], ['pemasok', 'Pemasok', 'beli.lihat', tabPemasok]], tab, (k) => (location.hash = `#/beli/${k}`))];
}
