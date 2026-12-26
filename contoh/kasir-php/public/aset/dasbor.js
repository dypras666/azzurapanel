// Ringkasan hari ini untuk cabang yang sedang dibuka.
import { h, ambil, rp, angka, ringkas, tgl, tglPendek, waktu, kartu, tabel, tanda } from './inti.js';
import { batang, peringkat } from './grafik.js';

const beda = (kini, lalu) => {
  if (!lalu) return null;
  const p = Math.round(((kini - lalu) / lalu) * 100);
  return h('span', { class: `kecil ${p >= 0 ? 'naik' : 'turun'}` }, `${p >= 0 ? '▲' : '▼'} ${Math.abs(p)}% dari jam segini kemarin`);
};
const besar = (nama, nilai, ket) => h('div', { class: 'angka-besar' }, h('span', { class: 'redup' }, nama), h('strong', {}, nilai), ket);

export default async function dasbor() {
  const d = await ambil('dasbor');
  const [buka, tutup] = [Math.min(7, d.jam[0]?.jam ?? 7), Math.max(21, d.jam.at(-1)?.jam ?? 21)];
  const jam = Array.from({ length: tutup - buka + 1 }, (_, i) => i + buka).map((j) => ({ jam: j, ...(d.jam.find((x) => x.jam === j) ?? { omzet: 0, transaksi: 0 }) }));
  const rata = d.hari_ini.transaksi ? Math.round(d.hari_ini.omzet / d.hari_ini.transaksi) : 0;
  return [h('div', { class: 'kepala' }, h('h1', {}, 'Dasbor'), h('span', { class: 'redup' }, tgl(d.tanggal))),
    kartu(null, h('div', { class: 'pita' }, besar('Omzet hari ini', rp(d.hari_ini.omzet), beda(d.hari_ini.omzet, d.kemarin.omzet)), besar('Transaksi', angka(d.hari_ini.transaksi), beda(d.hari_ini.transaksi, d.kemarin.transaksi)), besar('Rata-rata belanja', rp(rata)),
      d.hari_ini.laba !== undefined && besar('Laba kotor', rp(d.hari_ini.laba), beda(d.hari_ini.laba, d.kemarin.laba)), d.retur > 0 && besar('Retur', rp(d.retur)))),
    h('div', { class: 'kisi' }, kartu('Omzet 30 hari', d.harian.length ? batang(d.harian.map((x) => ({ nama: `${tgl(x.tanggal)}, ${x.transaksi} transaksi`, nilai: x.omzet, sumbu: tglPendek(x.tanggal) })), { tulis: rp, sumbu: ringkas }) : h('p', { class: 'kosong' }, 'Belum ada penjualan')),
      kartu('Omzet per jam hari ini', d.jam.length ? batang(jam.map((x) => ({ nama: `Jam ${x.jam}, ${x.transaksi} transaksi`, nilai: x.omzet, sumbu: x.jam })), { tulis: rp, sumbu: ringkas }) : h('p', { class: 'kosong' }, 'Belum ada penjualan hari ini'))),
    h('div', { class: 'kisi' }, kartu('Terlaris 7 hari', d.terlaris.length ? peringkat(d.terlaris.map((x) => ({ nama: x.nama, nilai: x.omzet })), { tulis: ringkas }) : h('p', { class: 'kosong' }, 'Belum ada penjualan')),
      kartu('Stok menipis', tabel([['Barang', (x) => x.nama], ['Sisa', (x) => `${angka(x.jumlah)} ${x.satuan}`, 'angka'], ['Minimum', (x) => angka(x.stok_minimum), 'angka']], d.menipis, { kosong: 'Semua stok masih cukup' }))),
    h('div', { class: 'kisi' }, kartu('Hampir kedaluwarsa', tabel([['Barang', (x) => [x.nama, h('div', { class: 'redup kecil' }, `${x.gudang} · batch ${x.kode || '-'}`)]], ['Sisa', (x) => `${angka(x.sisa)} ${x.satuan}`, 'angka'], ['Tanggal', (x) => tanda(x.hari < 0 ? `lewat ${-x.hari} hari` : `${x.hari} hari lagi`, x.hari < 0 ? 'bahaya' : 'awas')]], d.kedaluwarsa, { kosong: 'Tidak ada yang mendekati masanya' })),
      kartu('Perlu diurus', h('dl', { class: 'rinci' }, h('dt', {}, 'Piutang lewat tempo'), h('dd', {}, d.piutang.kali ? `${d.piutang.kali} nota, ${rp(d.piutang.sisa)}` : 'Tidak ada'), d.hutang && [h('dt', {}, 'Hutang jatuh tempo 7 hari ini'), h('dd', {}, d.hutang.kali ? `${d.hutang.kali} faktur, ${rp(d.hutang.sisa)}` : 'Tidak ada')]),
        h('h2', { style: 'margin:1rem 0 .4rem' }, 'Kasir yang sedang buka'), tabel([['Mesin', (x) => x.mesin], ['Kasir', (x) => x.kasir], ['Sejak', (x) => waktu(x.dibuka)]], d.shift, { kosong: 'Tidak ada shift yang buka' })))];
}
