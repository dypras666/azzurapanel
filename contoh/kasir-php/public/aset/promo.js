// Promo dan voucher.
import { h, saya, api, ambil, rp, angka, tgl, hariIni, dialog, dialogFormulir, tabel, tanda, kartu, tombol, gambar, pilihan, pilihanKategori, gagal, pesan, muat, formulir, isianUang, bacaUang, cariBarang } from './inti.js';

const JENIS = { persen: 'Potongan persen', potongan: 'Potongan rupiah', harga_khusus: 'Harga khusus', beli_gratis: 'Beli sekian gratis sekian' };
const HARI = ['Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab', 'Min'];
const isi = (p) => ({ persen: () => `${p.nilai / 100}%`, potongan: () => rp(p.nilai), harga_khusus: () => rp(p.nilai), beli_gratis: () => `Beli ${p.beli} gratis ${p.gratis}` })[p.jenis]();

const centangBanyak = (daftar, terpilih) => {
  const l = daftar.map(([id, nama]) => [id, h('input', { type: 'checkbox', checked: terpilih.includes(id) }), nama]);
  return { e: h('div', { class: 'baris' }, l.map(([, e, nama]) => h('label', { class: 'centang' }, e, nama))), baca: () => l.filter(([, e]) => e.checked).map(([id]) => id) };
};

function formulirPromo(d, p, tutup) {
  const jenis = h('select', {}, Object.entries(JENIS).map(([k, v]) => h('option', { value: k, selected: k === (d?.jenis ?? 'persen') }, v)));
  const persen = h('input', { type: 'number', min: 0.01, max: 100, step: 0.01, value: d?.jenis === 'persen' ? d.nilai / 100 : '' });
  const uang = isianUang(d && d.jenis !== 'persen' ? d.nilai : null);
  const beli = h('input', { type: 'number', min: 1, value: d?.beli || 2 });
  const gratis = h('input', { type: 'number', min: 1, value: d?.gratis || 1 });
  const nilai = h('div');
  const lukis = () => nilai.replaceChildren(...({ persen: [h('label', { class: 'bidang' }, h('span', {}, 'Persen'), persen)], potongan: [h('label', { class: 'bidang' }, h('span', {}, 'Potongan'), uang)], harga_khusus: [h('label', { class: 'bidang' }, h('span', {}, 'Harga per satuan dasar'), uang)], beli_gratis: [h('div', { class: 'formulir', style: 'grid-template-columns:1fr 1fr' }, h('label', { class: 'bidang' }, h('span', {}, 'Beli'), beli), h('label', { class: 'bidang' }, h('span', {}, 'Gratis'), gratis))] })[jenis.value]);
  jenis.addEventListener('change', lukis);
  lukis();
  const barang = [...(d?.barang ?? [])];
  const kotak = h('div', { class: 'baris' });
  const lukisBarang = () => kotak.replaceChildren(...barang.map((b) => h('span', { class: 'tanda' }, b.nama, ' ', h('button', { type: 'button', class: 'tombol polos mungil', style: 'min-height:24px;padding:0 .2rem', 'aria-label': `Hapus ${b.nama}`, onclick: () => (barang.splice(barang.indexOf(b), 1), lukisBarang()) }, gambar('tutup')))));
  lukisBarang();
  const kat = pilihanKategori(p.kategori);
  return formulir([{ k: 'nama', label: 'Nama promo', wajib: true, penuh: true }, { k: 'jenis', label: 'Jenis', jenis: 'sendiri', penuh: false, isi: () => ({ e: jenis, baca: () => jenis.value }) }, { k: 'nilai', jenis: 'sendiri', penuh: false, isi: () => ({ e: nilai, baca: () => (jenis.value === 'persen' ? Math.round(+persen.value * 100) : bacaUang(uang)) }) },
    { k: 'mulai', label: 'Mulai', jenis: 'tanggal', wajib: true, bawaan: hariIni() }, { k: 'selesai', label: 'Selesai', jenis: 'tanggal', wajib: true, bawaan: hariIni(30) }, { k: 'jam_mulai', label: 'Dari jam', jenis: 'jam', bawaan: '00:00' }, { k: 'jam_selesai', label: 'Sampai jam', jenis: 'jam', bawaan: '23:59' },
    { k: 'hari', label: 'Hari', jenis: 'sendiri', isi: (v) => {
      const c = centangBanyak(HARI.map((x, i) => [1 << i, x]), HARI.map((_, i) => 1 << i).filter((b) => ((v ?? 127) & b) !== 0));
      return { e: c.e, baca: () => c.baca().reduce((a, b) => a + b, 0) };
    } },
    { k: 'min_belanja', label: 'Belanja paling sedikit', jenis: 'uang', bawaan: 0 }, { k: 'maks_potongan', label: 'Potongan paling banyak', jenis: 'uang', ket: 'Kosongkan kalau tidak dibatasi' }, { k: 'kuota', label: 'Kuota pemakaian', jenis: 'angka', ket: 'Kosongkan kalau tidak dibatasi', sifat: { min: 1 } }, { k: 'prioritas', label: 'Prioritas', jenis: 'angka', bawaan: 0, ket: 'Yang lebih besar dihitung lebih dulu' },
    { k: 'varian', label: 'Hanya untuk barang ini', jenis: 'sendiri', isi: () => ({ e: h('div', { class: 'tumpuk' }, cariBarang((x) => barang.some((b) => b.id === x.id) || (barang.push(x), lukisBarang())), kotak), baca: () => barang.map((b) => b.id) }) },
    { k: 'kategori', label: 'Hanya untuk kategori ini', jenis: 'sendiri', isi: (v) => {
      const e = h('select', { multiple: true, size: Math.min(6, kat.length) }, kat.map(([id, n]) => h('option', { value: id, selected: (v ?? []).includes(id) }, n)));
      return { e, baca: () => [...e.selectedOptions].map((o) => +o.value) };
    }, ket: 'Tahan Ctrl untuk memilih lebih dari satu' },
    { k: 'tingkat', label: 'Hanya untuk tingkat pelanggan', jenis: 'sendiri', isi: (v) => centangBanyak(p.tingkat.map((t) => [t.id, t.nama]), v ?? []) }, { k: 'cabang', label: 'Hanya di cabang', jenis: 'sendiri', isi: (v) => centangBanyak(saya.daftar_cabang.map((c) => [c.id, c.nama]), v ?? []) },
    { k: 'perlu_voucher', label: 'Hanya dengan kode voucher', jenis: 'ya' }, { k: 'bisa_gabung', label: 'Boleh digabung dengan promo lain', jenis: 'ya' }, { k: 'aktif', label: 'Promo aktif', jenis: 'ya', bawaan: true }],
  d ?? {}, { tombol: 'Simpan promo', batal: () => tutup(), simpan: async (v) => tutup(await api(d ? 'PUT' : 'POST', d ? `promo/${d.id}` : 'promo', { ...v, beli: +beli.value, gratis: +gratis.value, min_belanja: v.min_belanja ?? 0, prioritas: v.prioritas ?? 0 })) });
}

export default async function promo(_, akar) {
  const segar = () => muat(akar, () => promo(_, akar));
  const buka = async (id) => {
    try {
      const [d, p] = await Promise.all([id ? ambil(`promo/${id}`) : null, pilihan()]);
      const hasil = await dialog(d ? d.nama : 'Promo baru', (t) => [formulirPromo(d, p, t), d?.perlu_voucher && [h('h2', {}, 'Voucher'), h('div', {}, tombol('Buat voucher', () => t('voucher'), 'mungil', 'tambah')), tabel([['Kode', (v) => h('code', {}, v.kode)], ['Dipakai', (v) => `${v.terpakai} dari ${v.kuota}`, 'angka'], ['Sampai', (v) => tgl(v.kedaluwarsa)], ['Khusus', (v) => v.pelanggan ?? '']], d.voucher, { kosong: 'Belum ada voucher' })]], { lebar: true });
      if (hasil === 'voucher') {
        const v = await dialogFormulir('Buat voucher', [{ k: 'kode', label: 'Kode atau awalan', wajib: true, sifat: { maxlength: 18, autocapitalize: 'characters' }, ket: 'Kalau lebih dari satu, huruf acak ditambah di belakangnya' }, { k: 'jumlah', label: 'Banyaknya voucher', jenis: 'angka', bawaan: 1, sifat: { min: 1, max: 500 } }, { k: 'kuota', label: 'Tiap voucher bisa dipakai', jenis: 'angka', bawaan: 1, sifat: { min: 1 } }, { k: 'kedaluwarsa', label: 'Sampai tanggal', jenis: 'tanggal', wajib: true, bawaan: d.selesai }], {}, (x) => api('POST', `promo/${id}/voucher`, x), { tombol: 'Buat' });
        if (v) pesan(`${v.kode.length} voucher dibuat`);
        return buka(id);
      }
      if (hasil) (pesan('Promo disimpan'), segar());
    } catch (e) {
      gagal(e);
    }
  };
  const l = await ambil('promo');
  return [h('div', { class: 'kepala' }, h('h1', {}, 'Promo'), tombol('Promo baru', () => buka(null), 'utama', 'tambah')), kartu(null, tabel([['Promo', (p) => [p.nama, h('div', { class: 'redup kecil' }, JENIS[p.jenis])]], ['Isi', isi], ['Berlaku', (p) => `${tgl(p.mulai)} sampai ${tgl(p.selesai)}`], ['Status', (p) => [p.berlaku ? tanda('Berlaku', 'baik') : tanda(p.aktif ? 'Di luar masa' : 'Dimatikan'), p.perlu_voucher ? [' ', tanda(`${p.voucher} voucher`)] : null]], ['Dipakai', (p) => angka(p.kali), 'angka'], ['Potongan', (p) => rp(p.potongan), 'angka']], l, { klik: (p) => buka(p.id), kosong: 'Belum ada promo' }))];
}
