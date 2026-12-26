// Pelanggan, poin, dan piutang.
import { h, boleh, api, ambil, rp, angka, waktu, tgl, hariIni, dialog, dialogFormulir, tabel, tanda, kartu, tombol, rincian, pilihan, halaman as pindahHalaman, muat, gagal, pesan, tunda } from './inti.js';
import { pelangganBaru } from './kasir.js';

const JENIS = { dapat: 'Dari belanja', tukar: 'Ditukar', retur: 'Karena retur', ubah: 'Diubah petugas' };

async function buka(id, segar) {
  try {
    const [p, pil] = await Promise.all([ambil(`pelanggan/${id}`), pilihan()]);
    const aksi = await dialog(p.nama, () => [rincian([['Kode', p.kode], ['Tingkat', p.tingkat], ['Telepon', p.telepon || '-'], ['Alamat', p.alamat || '-'], ['Poin', angka(p.saldo_poin)], ['Piutang', `${rp(p.saldo_piutang)} dari batas ${rp(p.batas_piutang)}`]]),
      p.piutang.length > 0 && [h('h2', {}, 'Piutang yang belum lunas'), tabel([['Nota', (x) => x.nomor], ['Jatuh tempo', (x) => [tgl(x.jatuh_tempo), ' ', x.jatuh_tempo < hariIni() && tanda('Lewat', 'bahaya')]], ['Sisa', (x) => rp(x.sisa), 'angka']], p.piutang)],
      h('h2', {}, 'Belanja terakhir'), tabel([['Nota', (x) => x.nomor], ['Waktu', (x) => waktu(x.waktu)], ['Total', (x) => rp(x.total), 'angka']], p.belanja.slice(0, 8), { kosong: 'Belum pernah belanja' }),
      p.poin.length > 0 && h('details', {}, h('summary', {}, 'Riwayat poin'), tabel([['Waktu', (x) => waktu(x.waktu)], ['Asal', (x) => `${JENIS[x.jenis]} ${x.nomor ?? ''}`], ['Poin', (x) => (x.jumlah > 0 ? '+' : '') + angka(x.jumlah), 'angka'], ['Saldo', (x) => angka(x.saldo), 'angka']], p.poin))],
    { lebar: true, bawah: (t) => [boleh('promo.ubah') && tombol('Ubah poin', () => t('poin')), boleh('pelanggan.ubah') && tombol('Ubah data', () => t('ubah')), boleh('piutang.terima') && p.saldo_piutang > 0 && tombol('Terima pembayaran', () => t('bayar'), 'utama')].filter(Boolean) });
    let ok;
    if (aksi === 'ubah') ok = await pelangganBaru(pil, p);
    if (aksi === 'poin') ok = await dialogFormulir(`Poin ${p.nama}`, [{ k: 'jumlah', label: 'Tambah atau kurangi', jenis: 'angka', wajib: true, ket: 'Pakai tanda minus untuk mengurangi' }, { k: 'alasan', label: 'Alasan', wajib: true }], {}, (v) => api('POST', `pelanggan/${id}/poin`, v));
    if (aksi === 'bayar') ok = await dialogFormulir(`Pembayaran piutang ${p.nama}`, [{ k: 'jumlah', label: 'Jumlah', jenis: 'uang', wajib: true, bawaan: p.saldo_piutang }, { k: 'metode', label: 'Cara bayar', jenis: 'pilih', wajib: true, pilihan: pil.metode.filter((m) => ['tunai', 'nontunai'].includes(m.jenis)).map((m) => [m.kode, m.nama]), ket: 'Tunai masuk ke laci shift yang sedang buka' }], {}, (v) => api('POST', `pelanggan/${id}/bayar`, v), { tombol: 'Terima' });
    if (!ok) return;
    pesan(aksi === 'bayar' ? `Diterima. Sisa piutang ${rp(ok.sisa)}` : 'Tersimpan');
    segar();
    buka(id, segar);
  } catch (e) {
    gagal(e);
  }
}

export default async function pelanggan() {
  const s = { cari: '', halaman: 1 };
  const kotak = h('div', { class: 'tumpuk' });
  const segar = () => muat(kotak, async () => {
    const d = await ambil('pelanggan', s);
    return [tabel([['Nama', (p) => [p.nama, h('div', { class: 'redup kecil' }, p.kode)]], ['Tingkat', (p) => p.tingkat], ['Telepon', (p) => p.telepon], ['Poin', (p) => angka(p.saldo_poin), 'angka'], ['Piutang', (p) => (p.saldo_piutang ? rp(p.saldo_piutang) : '-'), 'angka']], d.baris, { klik: (p) => buka(p.id, segar), kosong: 'Tidak ada pelanggan yang cocok' }), pindahHalaman(d.jumlah, s.halaman, 50, (n) => ((s.halaman = n), segar()))];
  });
  const ganti = tunda((v) => ((s.cari = v), (s.halaman = 1), segar()), 200);
  segar();
  return [h('div', { class: 'kepala' }, h('h1', {}, 'Pelanggan'), boleh('pelanggan.ubah') && tombol('Pelanggan baru', async () => (await pelangganBaru(await pilihan())) && segar(), 'utama', 'tambah')), kartu(null, h('div', { class: 'tumpuk' }, h('input', { type: 'search', placeholder: 'Cari nama, kode, atau telepon', 'aria-label': 'Cari pelanggan', oninput: (e) => ganti(e.target.value) }), kotak))];
}
