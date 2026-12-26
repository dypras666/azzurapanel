// Shift kasir: buka, kas masuk dan keluar, lalu tutup dengan menghitung uang di laci.
import { h, boleh, api, ambil, rp, angka, waktu, jam, pesan, gagal, dialogFormulir, dialog, tabel, tanda, kartu, rincian, formulir, tombol } from './inti.js';

export async function formulirBuka(selesai) {
  const mesin = await ambil('shift/mesin');
  const bebas = mesin.filter((m) => !m.dipakai);
  return h('div', { class: 'kartu', style: 'width:min(420px,100%)' }, h('h1', { style: 'margin-bottom:.3rem' }, 'Buka shift'), h('p', { class: 'redup', style: 'margin-bottom:1.1rem' }, bebas.length ? 'Pilih mesin kasir, lalu hitung uang modal di laci.' : 'Semua mesin kasir di cabang ini sedang dipakai.'),
    bebas.length > 0 && formulir([{ k: 'mesin_id', label: 'Mesin kasir', jenis: 'pilih', wajib: true, penuh: true, pilihan: bebas.map((m) => [m.id, `${m.kode} · ${m.nama}`]) }, { k: 'modal', label: 'Uang modal di laci', jenis: 'uang', wajib: true, penuh: true }], { mesin_id: bebas[0].id }, { tombol: 'Buka shift', simpan: async (v) => {
      await api('POST', 'shift/buka', v);
      selesai();
    } }),
    mesin.some((m) => m.dipakai) && h('p', { class: 'redup kecil', style: 'margin-top:1rem' }, 'Sedang dipakai: ', mesin.filter((m) => m.dipakai).map((m) => `${m.kode} oleh ${m.dipakai}`).join(', ')));
}

const selisih = (s) => {
  const n = s.uang_hitung - s.uang_sistem;
  return n === 0 ? tanda('Pas', 'baik') : tanda(`${n > 0 ? 'Lebih' : 'Kurang'} ${rp(Math.abs(n))}`, n < 0 ? 'bahaya' : 'awas');
};

function lihat(s) {
  return [rincian([['Kasir', s.kasir], ['Mesin', `${s.mesin} · ${s.mesin_nama}`], ['Dibuka', waktu(s.dibuka)], ['Ditutup', s.ditutup ? waktu(s.ditutup) : tanda('Masih buka', 'awas')], ['Penjualan', `${angka(s.penjualan.jumlah)} transaksi, ${rp(s.penjualan.total)}`], s.retur.jumlah > 0 && ['Retur dan batal', `${s.retur.jumlah} kali, ${rp(s.retur.total)}`]]),
    h('h2', {}, 'Penerimaan'), tabel([['Cara bayar', (m) => m.nama], ['Kali', (m) => angka(m.kali), 'angka'], ['Jumlah', (m) => rp(m.jumlah), 'angka']], s.metode, { kosong: 'Belum ada penjualan' }),
    s.kas_mutasi.length > 0 && [h('h2', {}, 'Kas masuk dan keluar'), tabel([['Jam', (k) => jam(k.waktu)], ['Keterangan', (k) => k.ket], ['Akun', (k) => k.akun], ['Jumlah', (k) => (k.jenis === 'masuk' ? '' : '-') + rp(k.jumlah), 'angka']], s.kas_mutasi)],
    h('h2', {}, 'Laci'), rincian([['Modal awal', rp(s.modal)], s.kas !== undefined && ['Seharusnya di laci', rp(s.ditutup ? s.uang_sistem : s.kas)], s.ditutup && ['Hasil hitung', rp(s.uang_hitung)], s.ditutup && ['Selisih', selisih(s)], s.catatan && ['Catatan', s.catatan]])];
}

export default async function halaman(_, akar) {
  const segar = () => akar.replaceChildren(h('p', { class: 'tengah' }, 'Memuat…')) ?? halaman(_, akar).then((x) => akar.replaceChildren(...x)).catch(gagal);
  const kini = boleh('kasir.jual') ? await ambil('shift/kini').catch((e) => (pesan(e.message, 'bahaya'), null)) : null;
  const [daftar, rinci] = await Promise.all([ambil('shift'), kini ? ambil(`shift/${kini.id}`) : null]);
  const kas = async () => (await dialogFormulir('Kas masuk atau keluar', [{ k: 'jenis', label: 'Jenis', jenis: 'pilih', wajib: true, pilihan: [['keluar', 'Uang keluar dari laci'], ['masuk', 'Uang masuk ke laci']] }, { k: 'jumlah', label: 'Jumlah', jenis: 'uang', wajib: true }, { k: 'akun', label: 'Dicatat sebagai', jenis: 'pilih', kosong: 'Otomatis', pilihan: [['5-9000', 'Beban lain'], ['1-1000', 'Setoran atau ambilan kas besar'], ['4-9000', 'Pendapatan lain']] }, { k: 'ket', label: 'Keterangan', wajib: true, penuh: true }], { jenis: 'keluar' }, (v) => api('POST', 'shift/kas', { ...v, akun: v.akun ?? undefined }))) && segar();
  const tutup = async () => {
    const s = await dialogFormulir('Tutup shift', [{ k: 'uang_hitung', label: 'Uang di laci sekarang, termasuk modal', jenis: 'uang', wajib: true, penuh: true, sifat: { autofocus: true } }, { k: 'catatan', label: 'Catatan', jenis: 'panjang' }], {}, (v) => api('POST', 'shift/tutup', v), { tombol: 'Tutup shift' });
    if (!s) return;
    await dialog('Shift ditutup', () => lihat(s));
    segar();
  };
  return [h('div', { class: 'kepala' }, h('h1', {}, 'Shift')),
    kini ? kartu('Shift kamu yang sedang buka', h('div', { class: 'tumpuk' }, lihat(rinci), h('div', { class: 'baris' }, boleh('kasir.kas') && tombol('Kas masuk atau keluar', kas), tombol('Tutup shift', tutup, 'utama')))) : boleh('kasir.jual') && await formulirBuka(segar),
    kartu(boleh('shift.lihat') ? 'Riwayat semua kasir' : 'Riwayat kamu', tabel([['Dibuka', (s) => waktu(s.dibuka)], ['Mesin', (s) => s.mesin], ['Kasir', (s) => s.kasir], ['Transaksi', (s) => angka(s.transaksi), 'angka'], ['Omzet', (s) => rp(s.total), 'angka'], ['Laci', (s) => (s.ditutup ? selisih(s) : tanda('Masih buka', 'awas'))]], daftar, { klik: (s) => ambil(`shift/${s.id}`).then((x) => dialog(`Shift ${s.mesin}`, () => lihat(x))).catch(gagal) }))];
}
