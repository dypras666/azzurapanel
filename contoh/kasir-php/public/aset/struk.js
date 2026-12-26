// Struk belanja, untuk layar dan untuk printer 58 atau 80 mm.
import { h, saya, angka, rp, tgl, waktu, dialog, tombol } from './inti.js';

const dua = (a, b, kelas = '') => h('div', { class: `dua ${kelas}` }, h('span', {}, a), h('span', {}, b));

export function struk(p) {
  const t = saya.toko;
  return h('div', { class: 'struk' },
    h('header', {}, h('strong', {}, t.nama), h('div', {}, p.cabang), p.alamat && h('div', {}, p.alamat), p.telepon && h('div', {}, p.telepon), t.npwp && h('div', {}, `NPWP ${t.npwp}`)), h('hr'),
    dua(p.nomor, ''), dua(waktu(p.waktu), p.kasir), p.pelanggan && dua('Pelanggan', p.pelanggan), p.status === 'batal' && h('strong', {}, '*** DIBATALKAN ***'), h('hr'),
    p.barang.map((b) => [h('div', {}, b.nama), dua(`  ${angka(b.jumlah)} ${b.satuan} x ${angka(b.harga)}`, angka(b.harga * b.jumlah)), b.diretur > 0 && dua('  Diretur', `${angka(b.diretur)} ${b.satuan}`)]), h('hr'),
    dua('Subtotal', angka(p.subtotal)), p.promo.map((x) => dua(x.voucher ? `${x.ket} (${x.voucher})` : x.ket, `-${angka(x.potongan)}`)),
    p.pajak > 0 && dua('Termasuk PPN', angka(p.pajak)), p.pembulatan !== 0 && dua('Pembulatan', angka(p.pembulatan)), dua('TOTAL', rp(p.total), 'akhir'),
    p.bayar.map((b) => dua(b.nama, angka(b.jumlah))), p.kembali > 0 && dua('Kembali', angka(p.kembali)), p.piutang && dua('Jatuh tempo', tgl(p.piutang.jatuh_tempo)), p.poin > 0 && dua('Poin didapat', angka(p.poin)),
    p.retur.map((r) => [h('hr'), dua(r.jenis === 'batal' ? 'Dibatalkan' : `Retur ${r.nomor}`, angka(r.total)), [['Tunai', r.tunai], ['Potong piutang', r.potong_piutang], ['Kembali jadi poin', r.nilai_poin]].map(([k, n]) => n > 0 && dua(`  ${k}`, angka(n))), dua(waktu(r.waktu), r.petugas)]), h('hr'), h('footer', {}, t.kaki_struk));
}

export function cetak(p) {
  document.querySelector('.cetak')?.remove();
  const k = h('div', { class: 'cetak' }, struk(p));
  document.body.append(k);
  addEventListener('afterprint', () => k.remove(), { once: true });
  print();
}

export const tampilkanStruk = (p, judul = 'Struk', lanjut = 'Tutup') =>
  dialog(judul, () => [p.kembali > 0 && h('div', { class: 'tengah', style: 'padding:0' }, h('div', { class: 'redup' }, 'Kembalian'), h('div', { class: 'besar' }, rp(p.kembali))), struk(p)],
    { bawah: (t) => [tombol('Cetak', () => cetak(p), '', 'cetak'), h('button', { class: 'tombol utama', autofocus: true, onclick: () => t() }, lanjut)] });
