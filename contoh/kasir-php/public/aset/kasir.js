// Layar kasir: cari atau pindai barang, isi keranjang, lalu bayar. Semua hitungan harga dan promo dilakukan server.
import { h, saya, boleh, api, ambil, gambar, rp, angka, ringkas, jam, idAcak, tunda, pesan, gagal, dialog, dialogFormulir, tanya, tombol, tabel, pilihan, isianUang, bacaUang, cariPelanggan } from './inti.js';
import { tampilkanStruk } from './struk.js';
import { formulirBuka } from './shift.js';

const LACI = 'keranjang';
const kosong = () => ({ kunci: idAcak(), barang: [], pelanggan: null, voucher: '', potongan: 0, tahan_id: null });
/** Stok dari server memakai satuan terkecil. Yang ditampilkan adalah berapa kali satuan jualnya masih cukup. Jasa tidak punya stok. */
const sisa = (b) => (typeof b.stok === 'number' ? Math.floor(b.stok / b.isi) : null);

export default async function kasir() {
  const shift = await ambil('shift/kini');
  if (!shift) return h('div', { class: 'gerbang' }, await formulirBuka(() => dispatchEvent(new HashChangeEvent('hashchange'))));
  return layar(shift, await pilihan());
}

function layar(shift, p) {
  let k = { ...kosong(), ...JSON.parse(sessionStorage.getItem(LACI + shift.id) ?? '{}') };
  let hasil = null;
  let kategori = null;
  let ke = 0;
  let pencarian;

  const isianCari = h('input', { type: 'search', placeholder: 'Cari barang atau pindai barcode', autocomplete: 'off', enterkeyhint: 'search', 'aria-label': 'Cari barang' });
  const rak = h('div', { class: 'barang' });
  const atas = h('div', { class: 'atas' });
  const daftar = h('div', { class: 'daftar' });
  const jumlahan = h('div', { class: 'jumlahan' });
  const tombolBawah = h('button', { class: 'tombol utama', onclick: () => pos.classList.add('lihat-keranjang') });

  // ---- rak barang ----
  const cari = async (langsung = false) => {
    pencarian?.abort();
    pencarian = new AbortController();
    try {
      const d = await api('GET', `kasir/cari?${new URLSearchParams({ gudang_id: shift.gudang_id, cari: isianCari.value.trim(), ...(kategori && { kategori_id: kategori }) })}`, undefined, pencarian.signal);
      if ((d.persis && isianCari.value.trim() !== '') || (langsung && d.barang.length === 1)) {
        tambah(d.barang[0]);
        isianCari.value = '';
        return cari();
      }
      if (langsung && !d.barang.length) pesan('Barang tidak ditemukan', 'bahaya');
      rak.replaceChildren(...(d.barang.length ? d.barang.map((b) => h('button', { class: `label ${sisa(b) === 0 ? 'habis' : ''}`, onclick: () => tambah(b) }, h('span', { class: 'nama' }, b.nama), h('span', { class: 'sku' }, h('span', {}, b.sku), sisa(b) !== null && h('span', {}, sisa(b) === 0 ? 'habis' : `${angka(sisa(b))} ${b.satuan}`)), h('span', { class: 'harga' }, b.harga === null ? 'tanpa harga' : rp(b.harga), h('small', {}, b.satuan)))) : [h('p', { class: 'kosong', style: 'grid-column:1/-1' }, isianCari.value.trim() || kategori ? 'Tidak ada barang yang cocok' : ['Belum ada barang yang dijual. ', boleh('produk.ubah') && h('a', { href: '#/produk' }, 'Tambah produk')])]));
    } catch (e) {
      gagal(e);
    }
  };
  const cariNanti = tunda(cari, 140);
  isianCari.addEventListener('input', () => cariNanti());
  isianCari.addEventListener('keydown', (e) => {
    if (e.key === 'Enter') {
      e.preventDefault();
      cariNanti.batal();
      if (isianCari.value.trim()) cari(true);
    }
  });

  // ---- keranjang ----
  const tambah = (b) => {
    const ada = k.barang.find((x) => x.id === b.id);
    if (ada) ada.jumlah++;
    else k.barang.push({ id: b.id, varian_id: b.varian_id, nama: b.nama, satuan: b.satuan, isi: b.isi, satuan_ada: b.satuan_ada ?? 1, stok: b.stok, harga: b.harga ?? 0, jumlah: 1, potongan: 0 });
    for (const x of k.barang) if (x.varian_id === b.varian_id) x.stok = b.stok;
    ubah();
    daftar.scrollTop = daftar.scrollHeight;
  };
  const isian = () => ({ barang: k.barang.map(({ id, jumlah, potongan }) => ({ id, jumlah, ...(potongan > 0 && { potongan }) })), ...(k.pelanggan && { pelanggan_id: k.pelanggan.id }), ...(k.voucher && { voucher: k.voucher }), ...(k.potongan > 0 && { potongan: k.potongan }) });
  const hitung = tunda(async () => {
    if (!k.barang.length) return;
    const n = ++ke;
    try {
      const d = await api('POST', 'kasir/hitung', isian());
      if (n !== ke) return;
      hasil = d;
    } catch (e) {
      if (n !== ke) return;
      if (e.bidang === 'voucher') {
        k.voucher = '';
        ubah();
      }
      hasil = null;
      gagal(e);
    }
    lukis();
  }, 130);
  const ubah = () => {
    sessionStorage.setItem(LACI + shift.id, JSON.stringify(k));
    hasil = null;
    ke++;
    lukis();
    hitung();
  };
  const buangSemua = () => {
    k = kosong();
    pos.classList.remove('lihat-keranjang');
    ubah();
    isianCari.focus();
  };

  // Jumlah satu varian di seluruh keranjang, dalam satuan terkecil: 1 dus dan 2 pcs barang yang sama memakai stok yang sama.
  const diminta = (b) => k.barang.reduce((a, x) => a + (x.varian_id === b.varian_id ? x.jumlah * x.isi : 0), 0);
  const barisBelanja = (b) => {
    const x = hasil?.barang.find((y) => y.id === b.id);
    const isiJumlah = h('input', { inputmode: 'numeric', value: b.jumlah, 'aria-label': `Jumlah ${b.nama}`, onfocus: (e) => e.target.select(), onchange: (e) => atur(b, Math.min(100000, Math.max(0, Math.trunc(+e.target.value) || 0))) });
    return h('div', { class: 'belanja' }, h('div', { class: 'nama' }, b.nama), h('div', { class: 'jumlah' }, rp((x?.harga ?? b.harga) * b.jumlah)),
      h('div', { class: 'baris' }, h('div', { class: 'takar' }, h('button', { 'aria-label': 'Kurangi', onclick: () => atur(b, b.jumlah - 1) }, '−'), isiJumlah, h('button', { 'aria-label': 'Tambah', onclick: () => atur(b, b.jumlah + 1) }, '+')), h('button', { class: 'satuan', disabled: b.satuan_ada < 2, onclick: () => pilihSatuan(b) }, `${b.satuan} x ${angka(x?.harga ?? b.harga)}`)),
      h('div', { class: 'baris', style: 'justify-content:flex-end;gap:0' }, boleh('kasir.potongan') && h('button', { class: 'tombol polos mungil', onclick: () => aturPotongan(b) }, b.potongan ? `-${ringkas(b.potongan)}` : 'Potong'), h('button', { class: 'tombol polos mungil', 'aria-label': `Hapus ${b.nama}`, onclick: () => atur(b, 0) }, gambar('tutup'))),
      x?.promo?.length > 0 && h('div', { class: 'promo' }, x.promo.join(', ')),
      sisa(b) !== null && diminta(b) > b.stok && h('div', { class: 'promo kurang' }, b.stok <= 0 ? 'Stok habis' : sisa(b) === 0 ? `Stok kurang dari 1 ${b.satuan}` : `Stok tinggal ${angka(sisa(b))} ${b.satuan}`));
  };
  const atur = (b, n) => {
    if (n <= 0) k.barang = k.barang.filter((x) => x !== b);
    else b.jumlah = n;
    ubah();
  };

  const lukis = () => {
    const banyak = k.barang.reduce((a, b) => a + b.jumlah, 0);
    const kira = k.barang.reduce((a, b) => a + b.harga * b.jumlah - b.potongan, 0) - k.potongan;
    const total = hasil?.total ?? kira;
    atas.replaceChildren(h('div', { class: 'baris' }, h('strong', { class: 'regang' }, `${shift.mesin} · shift dari ${jam(shift.dibuka)}`), h('button', { class: 'tombol polos mungil', onclick: bukaTahan }, 'Ditahan'), h('button', { class: 'tombol polos mungil layar-kecil', onclick: () => pos.classList.remove('lihat-keranjang') }, 'Barang')),
      k.pelanggan ? h('div', { class: 'baris' }, gambarKecil('orang'), h('span', { class: 'regang' }, h('strong', {}, k.pelanggan.nama), h('span', { class: 'redup kecil' }, ` ${k.pelanggan.tingkat ?? ''} · ${angka(k.pelanggan.saldo_poin)} poin`)), h('button', { class: 'tombol polos mungil', 'aria-label': 'Lepas pelanggan', onclick: () => ((k.pelanggan = null), ubah()) }, gambar('tutup')))
        : boleh('pelanggan.lihat') && h('button', { class: 'tombol mungil', onclick: pilihPelanggan }, gambar('orang'), 'Pilih pelanggan'));
    daftar.replaceChildren(...(k.barang.length ? k.barang.map(barisBelanja) : [h('p', { class: 'kosong' }, 'Keranjang masih kosong. Pindai barcode atau pilih barangnya.')]));
    jumlahan.classList.toggle('menunggu', k.barang.length > 0 && !hasil);
    jumlahan.replaceChildren(...[hasil && hasil.potongan > 0 && h('div', {}, h('span', {}, 'Subtotal'), h('span', {}, rp(hasil.subtotal))),
      ...(hasil?.promo ?? []).map((x) => h('div', { class: 'kecil' }, h('span', {}, x.ket), h('span', {}, `-${rp(x.potongan)}`))),
      hasil && hasil.pajak > 0 && h('div', { class: 'redup kecil' }, h('span', {}, 'PPN'), h('span', {}, rp(hasil.pajak))),
      h('div', { class: 'total' }, h('span', {}, `Total ${banyak} barang`), rp(total)),
      h('div', { class: 'baris', style: 'justify-content:start' }, h('button', { class: 'tombol mungil', disabled: !k.barang.length, onclick: isiVoucher }, k.voucher ? `Voucher ${k.voucher}` : 'Voucher'), boleh('kasir.potongan') && h('button', { class: 'tombol mungil', disabled: !k.barang.length, onclick: () => aturPotongan(null) }, k.potongan ? `Potongan ${ringkas(k.potongan)}` : 'Potongan'),
        h('button', { class: 'tombol mungil', disabled: !k.barang.length, onclick: tahan }, 'Tahan'), h('button', { class: 'tombol mungil hapus', disabled: !k.barang.length, onclick: kosongkan }, 'Kosongkan')),
      h('button', { class: 'tombol utama bayar', disabled: !k.barang.length || !hasil, onclick: bayar }, 'Bayar')].filter(Boolean));
    tombolBawah.replaceChildren(h('span', {}, `Keranjang (${banyak})`), h('strong', {}, rp(total)));
  };
  const gambarKecil = (n) => {
    const g = gambar(n);
    g.setAttribute('width', 18);
    g.setAttribute('height', 18);
    return g;
  };

  // ---- dialog ----
  const pilihSatuan = async (b) => {
    try {
      const l = await ambil(`kasir/varian/${b.varian_id}`);
      const s = await dialog(b.nama, (t) => tabel([['Satuan', (x) => x.nama], ['Isi', (x) => angka(x.isi), 'angka'], ['Harga', (x) => rp(x.harga[0]?.harga), 'angka']], l, { klik: t }));
      if (!s || s.id === b.id) return;
      const sama = k.barang.find((x) => x.id === s.id);
      if (sama) {
        sama.jumlah += b.jumlah;
        k.barang = k.barang.filter((x) => x !== b);
      } else Object.assign(b, { id: s.id, isi: s.isi, satuan: s.satuan, harga: s.harga[0]?.harga ?? 0, potongan: 0 });
      ubah();
    } catch (e) {
      gagal(e);
    }
  };
  const pilihPelanggan = () => dialog('Pilih pelanggan', (t) => [cariPelanggan((x) => {
    k.pelanggan = x;
    t();
    ubah();
  }, { autofocus: true }), h('div', { style: 'min-height:260px' }, boleh('pelanggan.ubah') && tombol('Pelanggan baru', async () => {
    const d = await pelangganBaru(p);
    if (!d) return;
    k.pelanggan = d;
    t();
    ubah();
  }, 'mungil', 'tambah'))]);
  const isiVoucher = async () => {
    const v = await dialogFormulir('Voucher', [{ k: 'voucher', label: 'Kode voucher', penuh: true, sifat: { autofocus: true, autocapitalize: 'characters' }, ket: 'Kosongkan untuk melepas voucher' }], { voucher: k.voucher }, async (x) => x, { tombol: 'Pakai' });
    if (!v) return;
    k.voucher = v.voucher.toUpperCase();
    ubah();
  };
  const aturPotongan = async (b) => {
    const v = await dialogFormulir(b ? `Potongan ${b.nama}` : 'Potongan belanja', [{ k: 'n', label: 'Jumlah potongan', jenis: 'uang', penuh: true, sifat: { autofocus: true } }], { n: b ? b.potongan : k.potongan }, async (x) => x, { tombol: 'Pakai' });
    if (!v) return;
    if (b) b.potongan = v.n ?? 0;
    else k.potongan = v.n ?? 0;
    ubah();
  };
  const kosongkan = async () => (await tanya('Kosongkan keranjang?', 'Semua barang di keranjang ini akan dihapus.', 'Kosongkan', true)) && buangSemua();
  const tahan = async () => {
    const v = await dialogFormulir('Tahan keranjang', [{ k: 'nama', label: 'Nama atau ciri pembeli', wajib: true, penuh: true, sifat: { autofocus: true, maxlength: 60 } }], { nama: k.pelanggan?.nama }, (x) => api('POST', 'kasir/tahan', { ...isian(), ...x }), { tombol: 'Tahan' });
    if (v) {
      buangSemua();
      pesan('Keranjang ditahan');
    }
  };
  const bukaTahan = async () => {
    try {
      const l = await ambil('kasir/tahan');
      const x = await dialog('Keranjang yang ditahan', (t) => tabel([['Nama', (b) => b.nama], ['Jam', (b) => jam(b.waktu)], ['Kasir', (b) => b.kasir], ['Total', (b) => rp(b.total), 'angka'], ['', (b) => tombol('Hapus', async (e) => {
        e.stopPropagation();
        await api('DELETE', `kasir/tahan/${b.id}`).catch(gagal);
        t();
        bukaTahan();
      }, 'polos mungil hapus')]], l, { klik: t, kosong: 'Tidak ada keranjang yang ditahan' }));
      if (!x) return;
      if (k.barang.length && !(await tanya('Ganti keranjang?', 'Keranjang yang sekarang belum dibayar dan akan diganti.', 'Ganti'))) return;
      const d = await api('POST', 'kasir/hitung', x.isi);
      k = { ...kosong(), voucher: x.isi.voucher ?? '', potongan: x.isi.potongan ?? 0, pelanggan: d.pelanggan, tahan_id: x.id, barang: d.barang.map((b) => ({ id: b.id, varian_id: b.varian_id, nama: b.nama, satuan: b.satuan, isi: b.isi, satuan_ada: 2, harga: b.harga, jumlah: b.jumlah, potongan: x.isi.barang.find((y) => y.id === b.id)?.potongan ?? 0 })) };
      ubah();
    } catch (e) {
      gagal(e);
    }
  };
  const bayar = async () => {
    if (!hasil) return;
    const struk = await dialogBayar({ hasil, pelanggan: hasil.pelanggan, metode: p.metode, kirim: (b) => api('POST', 'penjualan', { ...isian(), kunci: k.kunci, bayar: b, ...(k.tahan_id && { tahan_id: k.tahan_id }) }) });
    if (!struk) return;
    buangSemua();
    cari();
    await tampilkanStruk(struk, 'Pembayaran diterima', 'Transaksi baru');
    isianCari.focus();
  };

  // ---- susunan layar ----
  const induk = p.kategori.filter((x) => x.induk_id === null && (x.produk > 0 || p.kategori.some((y) => y.jalur.startsWith(x.jalur) && y.produk > 0)));
  const keping = h('div', { class: 'keping' }, [{ id: null, nama: 'Semua' }, ...induk].map((x) => h('button', { 'aria-pressed': String(x.id === kategori), onclick: (e) => {
    kategori = x.id;
    keping.querySelectorAll('button').forEach((b) => b.setAttribute('aria-pressed', String(b === e.target)));
    cari();
  } }, x.nama)));
  const pos = h('div', { class: 'pos' }, h('div', { class: 'rak' }, h('div', { class: 'baris' }, h('div', { class: 'cari' }, gambar('cari'), isianCari)), keping, rak, h('div', { class: 'pos-bawah' }, tombolBawah)), h('div', { class: 'keranjang' }, atas, daftar, jumlahan));
  const pintasan = (e) => {
    if (document.querySelector('dialog[open]')) return;
    if (e.key === 'F2') (e.preventDefault(), isianCari.focus(), isianCari.select());
    if (e.key === 'F4' && boleh('pelanggan.lihat')) (e.preventDefault(), pilihPelanggan());
    if (e.key === 'F8' && k.barang.length) (e.preventDefault(), tahan());
    if (e.key === 'F9') (e.preventDefault(), bayar());
  };
  addEventListener('keydown', pintasan);
  addEventListener('ganti-halaman', () => removeEventListener('keydown', pintasan), { once: true });
  lukis();
  hitung();
  cari();
  if (matchMedia('(min-width: 861px)').matches) setTimeout(() => isianCari.focus());
  return pos;
}

export const pelangganBaru = async (p, data) => {
  const d = await dialogFormulir(data ? 'Ubah pelanggan' : 'Pelanggan baru', [
    { k: 'nama', label: 'Nama', wajib: true }, { k: 'telepon', label: 'Telepon', sifat: { inputmode: 'tel' } }, { k: 'kode', label: 'Kode', wajib: true, bawaan: `PL${Date.now().toString(36).toUpperCase().slice(-6)}` },
    { k: 'tingkat_id', label: 'Tingkat', jenis: 'pilih', wajib: true, pilihan: p.tingkat.map((t) => [t.id, t.nama]) }, { k: 'batas_piutang', label: 'Batas piutang', jenis: 'uang', bawaan: 0 }, { k: 'alamat', label: 'Alamat', penuh: true },
  ], data, async (v) => ({ ...v, ...(await api(data ? 'PUT' : 'POST', data ? `pelanggan/${data.id}` : 'pelanggan', { ...v, batas_piutang: v.batas_piutang ?? 0 })) }));
  return d && { ...d, saldo_poin: data?.saldo_poin ?? 0, tingkat: p.tingkat.find((t) => t.id === d.tingkat_id)?.nama };
};

function dialogBayar({ hasil, pelanggan, metode, kirim }) {
  const boleh = metode.filter((m) => pelanggan || !['piutang', 'poin'].includes(m.jenis));
  const bulat = saya.toko.bulat_tunai;
  const totalTunai = Math.floor((hasil.total + Math.floor(bulat / 2)) / bulat) * bulat;
  let baris = [{ metode: 'tunai', jumlah: null }];
  const info = h('div', {});
  const kotak = h('div', { class: 'tumpuk' });
  const galat = h('div', { class: 'galat', role: 'alert' });
  let selesai;
  const jenis = (b) => metode.find((m) => m.kode === b.metode).jenis;
  const total = () => (baris.every((b) => jenis(b) === 'tunai') ? totalTunai : hasil.total);
  const lunas = () => baris.reduce((a, b) => a + (b.jumlah ?? 0), 0) - total();
  const tombolKirim = h('button', { class: 'tombol utama', style: 'min-height:48px;flex:1', onclick: () => jalan() }, 'Selesaikan pembayaran');
  const segar = () => {
    const s = lunas();
    info.replaceChildren(h('div', { class: 'baris', style: 'justify-content:space-between;align-items:flex-end' }, h('div', {}, h('div', { class: 'redup' }, 'Total'), h('div', { class: 'besar' }, rp(total()))), h('div', { class: 'kanan' }, h('div', { class: 'redup' }, s < 0 ? 'Kurang' : 'Kembali'), h('div', { class: `besar ${s < 0 ? 'bahaya' : ''}` }, rp(Math.abs(s))))));
    tombolKirim.disabled = s < 0;
  };
  const lukis = () => {
    kotak.replaceChildren(...baris.map((b, i) => {
      const uang = isianUang(b.jumlah, { 'aria-label': 'Jumlah', oninput: () => ((b.jumlah = bacaUang(uang)), segar()), onfocus: () => uang.select() });
      b.fokus = uang;
      const lain = () => baris.filter((x) => x !== b).reduce((a, x) => a + (x.jumlah ?? 0), 0);
      const isi = (n) => ((b.jumlah = n), (uang.value = angka(n)), segar(), uang.focus());
      const t = total() - lain();
      const cepat = [...new Set([t, ...[5000, 10000, 20000, 50000, 100000].map((p) => Math.ceil(t / p) * p)])].filter((n) => n > 0).slice(0, 5);
      return h('div', { class: 'tumpuk', style: 'gap:.5rem' }, h('div', { class: 'bayaran' }, h('label', { class: 'bidang' }, h('span', {}, 'Cara bayar'), h('select', { onchange: (e) => {
        b.metode = e.target.value;
        b.rujukan = '';
        b.jumlah = jenis(b) === 'tunai' ? null : jenis(b) === 'poin' ? Math.min(Math.floor((hasil.total - lain()) / saya.toko.nilai_poin), pelanggan.saldo_poin) * saya.toko.nilai_poin : Math.max(0, hasil.total - lain());
        lukis();
      } }, boleh.map((m) => h('option', { value: m.kode, selected: m.kode === b.metode }, m.nama)))), h('label', { class: 'bidang' }, h('span', {}, 'Jumlah'), uang), baris.length > 1 ? h('button', { class: 'tombol polos', 'aria-label': 'Hapus cara bayar ini', onclick: () => ((baris = baris.filter((x) => x !== b)), lukis()) }, gambar('tutup')) : h('span')),
      jenis(b) === 'tunai' ? h('div', { class: 'uang' }, cepat.map((n) => h('button', { class: 'tombol', onclick: () => isi(n) }, n === t ? 'Uang pas' : rp(n)))) : jenis(b) === 'nontunai' ? h('input', { placeholder: 'Nomor rujukan (boleh kosong)', maxlength: 60, value: b.rujukan ?? '', oninput: (e) => (b.rujukan = e.target.value) }) : h('p', { class: 'redup kecil' }, jenis(b) === 'poin' ? `${pelanggan.nama} punya ${angka(pelanggan.saldo_poin)} poin, senilai ${rp(pelanggan.saldo_poin * saya.toko.nilai_poin)}` : `Batas piutang ${pelanggan.nama} tinggal ${rp(pelanggan.batas_piutang - pelanggan.saldo_piutang)}`));
    }), baris.length < 4 && h('button', { class: 'tombol mungil', style: 'justify-self:start', onclick: () => {
      baris.push({ metode: boleh.find((m) => !baris.some((b) => b.metode === m.kode))?.kode ?? 'qris', jumlah: Math.max(0, -lunas()) || null });
      lukis();
    } }, gambar('tambah'), 'Bagi ke cara bayar lain'));
    segar();
  };
  const jalan = async () => {
    galat.textContent = '';
    tombolKirim.disabled = true;
    try {
      selesai(await kirim(baris.filter((b) => b.jumlah > 0).map((b) => ({ metode: b.metode, jumlah: b.jumlah, ...(b.rujukan && { rujukan: b.rujukan }) }))));
    } catch (e) {
      galat.textContent = e.message;
      segar();
    }
  };
  lukis();
  const d = dialog('Pembayaran', (t) => {
    selesai = t;
    return h('form', { class: 'tumpuk', onsubmit: (e) => (e.preventDefault(), tombolKirim.disabled || jalan()) }, info, kotak, galat, h('button', { hidden: true }));
  }, { bawah: () => tombolKirim });
  setTimeout(() => baris[0].fokus.focus());
  return d;
}
