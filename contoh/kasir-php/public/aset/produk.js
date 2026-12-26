// Produk dengan varian, satuan bertingkat, barcode, harga per daftar, dan isi paket. Juga kategori dan ubah harga sekaligus.
import { h, boleh, api, ambil, rp, angka, waktu, dialog, dialogFormulir, tabel, tanda, kartu, tombol, gambar, pilihan, pilihanKategori, segarkan, halaman as pindahHalaman, muat, gagal, pesan, tunda, bertab, formulir, isianUang, bacaUang, cariBarang } from './inti.js';

const JENIS = { barang: 'Barang', jasa: 'Jasa', paket: 'Paket' };
const kecil = (label, e, gaya = '') => h('label', { class: 'bidang', style: gaya }, h('span', {}, label), e);
const pilih = (nilai, daftar, sifat = {}) => h('select', sifat, daftar.map(([v, t]) => h('option', { value: v, selected: String(v) === String(nilai) }, t)));

/** Satu satuan jual: isi, barcode, dan daftar harganya. */
function satuanJual(s, p, namaRadio, hapus) {
  const bolehHarga = boleh('harga.ubah');
  const satuan = pilih(s.satuan_id, p.satuan.map((x) => [x.id, `${x.nama} (${x.kode})`]));
  const isi = h('input', { type: 'number', min: 1, value: s.isi });
  const utama = h('input', { type: 'radio', name: namaRadio, checked: s.utama });
  const barcode = h('input', { value: s.barcode.join(', '), placeholder: 'Pisahkan dengan koma' });
  const harga = [];
  const kotakHarga = h('div', { class: 'tumpuk', style: 'gap:.4rem' });
  const tambahHarga = (x) => {
    const b = { daftar: pilih(x.daftar_harga_id, p.daftar_harga.map((d) => [d.id, d.nama]), { 'aria-label': 'Daftar harga', disabled: !bolehHarga }), min: h('input', { type: 'number', min: 1, value: x.jumlah_min, 'aria-label': 'Mulai jumlah', disabled: !bolehHarga }), harga: isianUang(x.harga, { 'aria-label': 'Harga', disabled: !bolehHarga }) };
    b.el = h('div', { style: 'display:grid;grid-template-columns:1.2fr 80px 1.2fr auto;gap:.4rem;align-items:center' }, b.daftar, b.min, b.harga, h('button', { type: 'button', class: 'tombol polos mungil', 'aria-label': 'Hapus harga', disabled: !bolehHarga, onclick: () => (harga.splice(harga.indexOf(b), 1), b.el.remove()) }, gambar('tutup')));
    harga.push(b);
    kotakHarga.append(b.el);
  };
  s.harga.forEach(tambahHarga);
  const el = h('div', { class: 'kartu', style: 'background:var(--angkat)' }, h('div', { class: 'formulir', style: 'grid-template-columns:repeat(auto-fit,minmax(130px,1fr))' }, kecil('Satuan', satuan), kecil('Isi satuan dasar', isi), kecil('Barcode', barcode, 'grid-column:span 2')),
    h('div', { class: 'baris', style: 'margin:.6rem 0' }, h('label', { class: 'centang regang' }, utama, 'Satuan yang muncul di kasir'), hapus && tombol('Hapus satuan', () => (el.remove(), hapus(o)), 'polos mungil hapus')),
    h('div', { class: 'redup kecil', style: 'display:grid;grid-template-columns:1.2fr 80px 1.2fr 40px;gap:.4rem;margin-bottom:.2rem' }, h('span', {}, 'Daftar harga'), h('span', {}, 'Mulai'), h('span', {}, 'Harga')), kotakHarga, bolehHarga && h('div', { style: 'margin-top:.4rem' }, tombol('Tambah harga', () => tambahHarga({ daftar_harga_id: p.daftar_harga[0].id, jumlah_min: harga.length ? 12 : 1, harga: null }), 'mungil')));
  const o = { el, baca: () => ({ satuan_id: +satuan.value, isi: +isi.value, utama: utama.checked, barcode: barcode.value.split(',').map((x) => x.trim()).filter(Boolean).map((kode) => ({ kode })), harga: harga.filter((x) => bacaUang(x.harga) !== null).map((x) => ({ daftar_harga_id: +x.daftar.value, jumlah_min: +x.min.value, harga: bacaUang(x.harga) })) }) };
  return o;
}

let nomorVarian = 0;
function varianProduk(v, p, jenis, hapus) {
  const radio = `utama${++nomorVarian}`;
  const sku = h('input', { value: v.sku, maxlength: 40, required: true });
  const nama = h('input', { value: v.nama, maxlength: 80, placeholder: 'Misalnya: Merah L' });
  const aktif = h('input', { type: 'checkbox', checked: v.aktif });
  const atribut = p.atribut.map((a) => pilih(v.atribut.find((x) => a.nilai.some((n) => n.id === x.nilai_id))?.nilai_id ?? '', [['', '-'], ...a.nilai.map((n) => [n.id, n.nilai])]));
  const satuan = [];
  const kotakSatuan = h('div', { class: 'tumpuk' });
  const tambahSatuan = (s) => {
    const x = satuanJual(s, p, radio, satuan.length ? (o) => satuan.splice(satuan.indexOf(o), 1) : null);
    satuan.push(x);
    kotakSatuan.append(x.el);
  };
  v.satuan.forEach(tambahSatuan);
  const paket = v.paket.map((x) => ({ ...x, n: h('input', { type: 'number', min: 1, value: x.jumlah, style: 'width:90px' }) }));
  const kotakPaket = h('div');
  const lukisPaket = () => kotakPaket.replaceChildren(tabel([['Isi paket', (x) => x.nama], ['Jumlah', (x) => x.n], ['', (x) => tombol('Hapus', () => (paket.splice(paket.indexOf(x), 1), lukisPaket()), 'polos mungil hapus')]], paket, { kosong: 'Belum ada isi paket' }));
  lukisPaket();
  const bagianPaket = h('div', { class: 'tumpuk', hidden: jenis() !== 'paket' }, cariBarang((x) => {
    if (paket.some((y) => y.varian_id === x.id)) return;
    paket.push({ varian_id: x.id, nama: x.nama, n: h('input', { type: 'number', min: 1, value: 1, style: 'width:90px' }) });
    lukisPaket();
  }), kotakPaket);
  const el = h('fieldset', { class: 'kartu tumpuk', style: 'margin:0' }, h('div', { class: 'formulir', style: 'grid-template-columns:repeat(auto-fit,minmax(140px,1fr))' }, kecil('SKU', sku), kecil('Nama varian', nama), p.atribut.map((a, i) => a.nilai.length > 0 && kecil(a.nama, atribut[i]))),
    h('div', { class: 'baris' }, h('label', { class: 'centang regang' }, aktif, 'Dijual'), hapus && tombol('Buang varian', () => (el.remove(), hapus(o)), 'polos mungil hapus')), bagianPaket, kotakSatuan,
    h('div', {}, tombol('Tambah satuan', () => tambahSatuan({ satuan_id: p.satuan[1]?.id ?? p.satuan[0].id, isi: 12, utama: false, barcode: [], harga: [{ daftar_harga_id: p.daftar_harga[0].id, jumlah_min: 1, harga: null }] }), 'mungil', 'tambah')));
  const o = { el, ubahJenis: () => (bagianPaket.hidden = jenis() !== 'paket'), baca: () => ({ ...(v.id && { id: v.id }), sku: sku.value.trim(), nama: nama.value.trim(), aktif: aktif.checked, atribut: atribut.filter((x) => x.value).map((x) => +x.value), satuan: satuan.map((s) => s.baca()), ...(jenis() === 'paket' && { paket: paket.map((x) => ({ varian_id: x.varian_id, jumlah: +x.n.value })) }) }) };
  return o;
}

function formulirProduk(d, p, tutup) {
  const jenis = pilih(d?.jenis ?? 'barang', Object.entries(JENIS));
  const daftar = [];
  const kotak = h('div', { class: 'tumpuk' });
  const tambah = (v) => {
    const x = varianProduk(v, p, () => jenis.value, daftar.length ? (o) => daftar.splice(daftar.indexOf(o), 1) : null);
    daftar.push(x);
    kotak.append(x.el);
  };
  const kosong = () => ({ sku: '', nama: '', aktif: 1, atribut: [], paket: [], satuan: [{ satuan_id: d?.satuan_id ?? p.satuan[0].id, isi: 1, utama: true, barcode: [], harga: [{ daftar_harga_id: p.daftar_harga[0].id, jumlah_min: 1, harga: null }] }] });
  (d?.varian ?? [kosong()]).forEach(tambah);
  jenis.addEventListener('change', () => daftar.forEach((v) => v.ubahJenis()));
  return formulir([{ k: 'nama', label: 'Nama produk', wajib: true }, { k: 'kode', label: 'Kode', wajib: true }, { k: 'jenis', label: 'Jenis', jenis: 'sendiri', penuh: false, isi: () => ({ e: jenis, baca: () => jenis.value }) }, { k: 'kategori_id', label: 'Kategori', jenis: 'pilih', wajib: true, pilihan: pilihanKategori(p.kategori) },
    { k: 'merek_id', label: 'Merek', jenis: 'pilih', kosong: 'Tanpa merek', pilihan: p.merek.map((m) => [m.id, m.nama]) }, { k: 'pajak_id', label: 'Pajak', jenis: 'pilih', wajib: true, pilihan: p.pajak.map((x) => [x.id, x.nama]) }, { k: 'satuan_id', label: 'Satuan dasar stok', jenis: 'pilih', wajib: true, pilihan: p.satuan.map((s) => [s.id, s.nama]) },
    { k: 'stok_minimum', label: 'Stok minimum', jenis: 'angka', bawaan: 0, sifat: { min: 0 } }, { k: 'ket', label: 'Keterangan', penuh: true }, { k: 'aktif', label: 'Produk aktif', jenis: 'ya', bawaan: true, penuh: true },
    { k: 'varian', label: 'Varian', jenis: 'sendiri', isi: () => ({ e: h('div', { class: 'tumpuk' }, kotak, h('div', {}, tombol('Tambah varian', () => tambah(kosong()), '', 'tambah'))), baca: () => daftar.map((v) => v.baca()) }) }], d ?? {}, { tombol: 'Simpan produk', batal: () => tutup(), simpan: async (v) => tutup(await api(d ? 'PUT' : 'POST', d ? `produk/${d.id}` : 'produk', v)) });
}

async function buka(id, segar) {
  try {
    const [d, p] = await Promise.all([id ? ambil(`produk/${id}`) : null, pilihan()]);
    if (d && !boleh('produk.ubah')) {
      return void dialog(d.nama, () => tabel([['SKU', (v) => v.sku], ['Varian', (v) => v.nama || '-'], ['Harga', (v) => v.satuan.map((s) => h('div', {}, `${s.kode}: ${rp(s.harga[0]?.harga)}`))], ['Stok', (v) => angka(v.stok), 'angka']], d.varian));
    }
    const ok = await dialog(d ? d.nama : 'Produk baru', (t) => [formulirProduk(d, p, t), d && h('details', { ontoggle: (e) => e.target.open && muat(e.target.lastChild, async () => tabel([['Waktu', (r) => waktu(r.waktu)], ['Barang', (r) => `${r.sku} ${r.satuan}`], ['Daftar', (r) => r.daftar + (r.jumlah_min > 1 ? ` mulai ${r.jumlah_min}` : '')], ['Dari', (r) => (r.lama === null ? '-' : rp(r.lama)), 'angka'], ['Menjadi', (r) => (r.baru === null ? 'dihapus' : rp(r.baru)), 'angka'], ['Oleh', (r) => r.oleh ?? 'Sistem']], await ambil(`produk/${id}/harga`), { kosong: 'Harga belum pernah berubah' })) }, h('summary', {}, 'Riwayat harga'), h('div'))], { lebar: true });
    if (ok) (pesan('Produk disimpan'), segarkan(), segar());
  } catch (e) {
    gagal(e);
  }
}

async function tabProduk() {
  const p = await pilihan();
  const s = { cari: '', kategori_id: '', nonaktif: '', halaman: 1 };
  const kotak = h('div', { class: 'tumpuk' });
  const segar = () => muat(kotak, async () => {
    const d = await ambil('produk', s);
    return [tabel([['Produk', (x) => [x.nama, h('div', { class: 'redup kecil' }, x.kode)]], ['Jenis', (x) => (x.jenis === 'barang' ? '' : tanda(JENIS[x.jenis]))], ['Kategori', (x) => x.kategori], ['Merek', (x) => x.merek ?? '-'], ['Varian', (x) => angka(x.varian), 'angka'], ['Harga mulai', (x) => (x.harga === null ? '-' : rp(x.harga)), 'angka'], ['Stok semua gudang', (x) => (x.jenis === 'barang' ? angka(x.stok) : '-'), 'angka']], d.baris, { klik: (x) => buka(x.id, segar), kosong: 'Tidak ada produk yang cocok' }), pindahHalaman(d.jumlah, s.halaman, 50, (n) => ((s.halaman = n), segar()))];
  });
  const ganti = tunda((k, v) => (Object.assign(s, { [k]: v, halaman: 1 }), segar()), 200);
  segar();
  return kartu(null, h('div', { class: 'tumpuk' }, h('div', { class: 'formulir' }, kecil('Cari', h('input', { type: 'search', placeholder: 'Nama, kode, atau SKU', oninput: (e) => ganti('cari', e.target.value) })), kecil('Kategori', pilih('', [['', 'Semua'], ...pilihanKategori(p.kategori)], { onchange: (e) => ganti('kategori_id', e.target.value) })), kecil('Tampilkan', pilih('', [['', 'Yang dijual'], ['1', 'Yang dinonaktifkan']], { onchange: (e) => ganti('nonaktif', e.target.value) }))),
    boleh('produk.ubah') && h('div', {}, tombol('Produk baru', () => buka(null, segar), 'utama', 'tambah')), kotak));
}

const tabKategori = async (kotak) => {
  segarkan();
  const p = await pilihan();
  const segar = () => muat(kotak, () => tabKategori(kotak));
  const ubah = async (k) => (await dialogFormulir(k ? 'Ubah kategori' : 'Kategori baru', [{ k: 'nama', label: 'Nama', wajib: true }, { k: 'induk_id', label: 'Di bawah', jenis: 'pilih', kosong: 'Tidak ada, kategori utama', pilihan: pilihanKategori(p.kategori.filter((x) => !k || !x.jalur.startsWith(k.jalur))) }, { k: 'urutan', label: 'Urutan', jenis: 'angka', bawaan: 0 }], k, (v) => api(k ? 'PUT' : 'POST', k ? `kategori/${k.id}` : 'kategori', v))) && (pesan('Kategori disimpan'), segar());
  const lain = async (jenis, judul, bidang = []) => (await dialogFormulir(judul, [{ k: 'nama', label: 'Nama', wajib: true }, ...bidang], {}, (v) => api('POST', 'pilihan', { jenis, ...v }))) && (pesan('Tersimpan'), segar());
  const bolehUbah = boleh('produk.ubah');
  const keping = (l) => h('p', {}, l.length ? l.join(', ') : 'Belum ada');
  return h('div', { class: 'kisi' }, kartu('Kategori', h('div', { class: 'tumpuk' }, bolehUbah && h('div', {}, tombol('Kategori baru', () => ubah(), 'utama', 'tambah')), tabel([['Nama', ([, nama]) => nama], ['Produk', ([id]) => angka(p.kategori.find((k) => k.id === id).produk), 'angka']], pilihanKategori(p.kategori), { klik: bolehUbah ? ([id]) => ubah(p.kategori.find((k) => k.id === id)) : undefined }))),
    h('div', { class: 'tumpuk' }, kartu('Merek', h('div', { class: 'tumpuk' }, keping(p.merek.map((m) => m.nama)), bolehUbah && h('div', {}, tombol('Tambah merek', () => lain('merek', 'Merek baru'), 'mungil')))), kartu('Satuan', h('div', { class: 'tumpuk' }, keping(p.satuan.map((s) => `${s.nama} (${s.kode})`)), bolehUbah && h('div', {}, tombol('Tambah satuan', () => lain('satuan', 'Satuan baru', [{ k: 'kode', label: 'Singkatan', wajib: true, sifat: { maxlength: 10 } }]), 'mungil')))),
      p.atribut.map((a) => kartu(a.nama, h('div', { class: 'tumpuk' }, keping(a.nilai.map((n) => n.nilai)), bolehUbah && h('div', {}, tombol(`Tambah ${a.nama.toLowerCase()}`, () => lain('atribut_nilai', `${a.nama} baru`, [{ k: 'atribut_id', jenis: 'sendiri', isi: () => ({ e: '', baca: () => a.id }) }]), 'mungil'))))), bolehUbah && h('div', {}, tombol('Tambah jenis atribut', () => lain('atribut', 'Atribut baru'), 'mungil'))));
};

async function tabHarga() {
  const p = await pilihan();
  const hasil = h('div', { class: 'tumpuk' });
  const f = formulir([{ k: 'kategori_id', label: 'Kategori', jenis: 'pilih', wajib: true, pilihan: pilihanKategori(p.kategori) }, { k: 'daftar_harga_id', label: 'Daftar harga', jenis: 'pilih', wajib: true, pilihan: p.daftar_harga.map((d) => [d.id, d.nama]) }, { k: 'persen_bp', label: 'Naik atau turun (%)', jenis: 'persen', wajib: true, ket: 'Pakai tanda minus untuk menurunkan' }, { k: 'bulat', label: 'Dibulatkan ke', jenis: 'pilih', wajib: true, pilihan: [[1, 'Tidak dibulatkan'], [50, 'Rp50'], [100, 'Rp100'], [500, 'Rp500'], [1000, 'Rp1.000']] }], { bulat: 100, daftar_harga_id: p.daftar_harga[0].id }, { tombol: 'Lihat hasilnya dulu', simpan: async (v) => {
    const d = await api('POST', 'harga/massal', { ...v, coba: true });
    hasil.replaceChildren(h('p', {}, `${angka(d.berubah)} dari ${angka(d.diperiksa)} harga akan berubah.${d.berubah > d.contoh.length ? ` Ini ${d.contoh.length} yang pertama.` : ''}`), tabel([['Barang', (x) => `${x.nama} (${x.satuan})`], ['Mulai', (x) => angka(x.jumlah_min), 'angka'], ['Sekarang', (x) => rp(x.lama), 'angka'], ['Menjadi', (x) => rp(x.baru), 'angka']], d.contoh), d.berubah > 0 && h('div', { class: 'baris' }, tombol(`Ubah ${angka(d.berubah)} harga`, async () => {
      try {
        const x = await api('POST', 'harga/massal', { ...v, coba: false });
        pesan(`${angka(x.berubah)} harga diubah`);
        hasil.replaceChildren();
      } catch (e) {
        gagal(e);
      }
    }, 'utama')));
  } });
  return kartu('Ubah harga satu kategori sekaligus', h('div', { class: 'tumpuk' }, f, hasil));
}

export default async function produk([tab]) {
  return [h('div', { class: 'kepala' }, h('h1', {}, 'Produk')), bertab([['daftar', 'Daftar', 'produk.lihat', tabProduk], ['kategori', 'Kategori dan pilihan', 'produk.lihat', tabKategori], ['harga', 'Ubah harga', 'harga.ubah', tabHarga]], tab, (k) => (location.hash = `#/produk/${k}`))];
}
