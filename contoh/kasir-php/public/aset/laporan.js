// Laporan penjualan dan keuangan. Setiap laporan dibuka dari alamatnya sendiri, misalnya #/laporan/neraca.
import { h, saya, boleh, api, ambil, rp, angka, ringkas, tgl, tglPendek, waktu, hariIni, dialog, dialogFormulir, tabel, tanda, kartu, tombol, rincian, muat, gagal, pesan, bertab, isianUang, bacaUang } from './inti.js';
import { batang, peringkat } from './grafik.js';

const awalBulan = () => `${hariIni().slice(0, 8)}01`;
const s = { dari: awalBulan(), sampai: hariIni(), cabang_id: '', kelompok: 'hari', jenis: 'piutang', akun_id: '' };
const persen = (a, b) => (b ? `${((a / b) * 100).toLocaleString('id-ID', { maximumFractionDigits: 1 })}%` : '-');

/** Baris saringan di atas laporan. Pilihannya dipakai bersama oleh semua laporan. */
function saringan(kotak, ambilIsi, { rentang = true, tambahan = [] } = {}) {
  const segar = () => muat(kotak, ambilIsi);
  const isian = (k, label, e) => h('label', { class: 'bidang' }, h('span', {}, label), (e.addEventListener('change', () => ((s[k] = e.value), segar())), e));
  const cepat = [['Hari ini', () => [hariIni(), hariIni()]], ['7 hari', () => [hariIni(-6), hariIni()]], ['Bulan ini', () => [awalBulan(), hariIni()]], ['90 hari', () => [hariIni(-89), hariIni()]]];
  const dari = h('input', { type: 'date', value: s.dari });
  const sampai = h('input', { type: 'date', value: s.sampai });
  segar();
  return h('div', { class: 'tumpuk' }, h('div', { class: 'formulir', style: 'grid-template-columns:repeat(auto-fit,minmax(135px,1fr))' }, rentang === true && isian('dari', 'Dari', dari), rentang && isian('sampai', rentang === true ? 'Sampai' : 'Per tanggal', sampai),
    saya.daftar_cabang.length > 1 && isian('cabang_id', 'Cabang', h('select', {}, [['', 'Yang sedang dibuka'], ...saya.daftar_cabang.map((c) => [c.id, c.nama]), ['0', 'Semua cabang']].map(([v, t]) => h('option', { value: v, selected: String(s.cabang_id) === String(v) }, t)))), tambahan.map(([k, label, l]) => isian(k, label, h('select', {}, l.map(([v, t]) => h('option', { value: v, selected: String(s[k]) === String(v) }, t)))))),
  rentang === true && h('div', { class: 'baris' }, cepat.map(([t, f]) => tombol(t, () => {
    [s.dari, s.sampai] = f();
    dari.value = s.dari;
    sampai.value = s.sampai;
    segar();
  }, 'mungil'))));
}
const kueri = (...k) => Object.fromEntries(k.map((x) => [x, s[x]]));
const denganTabel = (judul, grafik, tabel) => [kartu(judul, grafik), kartu(null, tabel)];

const KELOMPOK = [['hari', 'Tanggal'], ['jam', 'Jam'], ['cabang', 'Cabang'], ['kasir', 'Kasir'], ['pelanggan', 'Pelanggan'], ['metode', 'Cara bayar'], ['kategori', 'Kategori'], ['merek', 'Merek'], ['produk', 'Produk'], ['varian', 'Varian']];
function penjualan() {
  const kotak = h('div', { class: 'tumpuk' });
  return [kartu(null, saringan(kotak, async () => {
    const d = await ambil('laporan/penjualan', kueri('dari', 'sampai', 'cabang_id', 'kelompok'));
    if (!d.baris.length) return kartu(null, h('p', { class: 'kosong' }, 'Tidak ada penjualan di rentang ini'));
    const hari = d.kelompok === 'hari';
    const nama = (b) => (hari ? tgl(b.nama) : d.kelompok === 'jam' ? `Jam ${b.nama}` : b.nama);
    const jumlah = (k) => d.baris.reduce((a, b) => a + (b[k] ?? 0), 0);
    const judul = KELOMPOK.find(([k]) => k === d.kelompok)[1];
    const barang = ['produk', 'varian', 'kategori', 'merek'].includes(d.kelompok);
    const uang = d.kelompok !== 'metode';
    const grafik = hari || d.kelompok === 'jam' ? batang(d.baris.map((b) => ({ nama: nama(b), nilai: b.omzet, sumbu: hari ? tglPendek(b.nama) : b.nama })), { tulis: rp, sumbu: ringkas, tinggi: 240 }) : peringkat(d.baris.slice(0, 12).map((b) => ({ nama: nama(b), nilai: b.omzet })), { tulis: ringkas });
    return denganTabel(`Omzet per ${judul.toLowerCase()}`, grafik, tabel([[judul, nama], ['Transaksi', (b) => angka(b.transaksi), 'angka'], barang && ['Jumlah', (b) => angka(b.jumlah), 'angka'], ['Omzet', (b) => rp(b.omzet), 'angka'], uang && ['Retur', (b) => (b.retur ? rp(b.retur) : '-'), 'angka'], uang && ['PPN', (b) => rp(b.pajak), 'angka'], uang && boleh('laporan.uang') && ['Laba kotor', (b) => rp(b.laba), 'angka'], uang && boleh('laporan.uang') && ['Margin', (b) => persen(b.laba, b.omzet - b.retur - b.pajak), 'angka']], d.baris,
      { kaki: [['Jumlah'], [barang || d.kelompok === 'metode' ? '' : angka(jumlah('transaksi')), 'angka'], barang && [d.kelompok === 'kategori' || d.kelompok === 'merek' ? '' : angka(jumlah('jumlah')), 'angka'], [rp(jumlah('omzet')), 'angka'], uang && [rp(jumlah('retur')), 'angka'], uang && [rp(jumlah('pajak')), 'angka'], uang && boleh('laporan.uang') && [rp(jumlah('laba')), 'angka'], uang && boleh('laporan.uang') && [persen(jumlah('laba'), jumlah('omzet') - jumlah('retur') - jumlah('pajak')), 'angka']].filter(Boolean) }));
  }, { tambahan: [['kelompok', 'Kelompokkan per', KELOMPOK]] })), kotak];
}

function abc() {
  const kotak = h('div', { class: 'tumpuk' });
  const ARTI = { A: ['Penyumbang 80% omzet', 'baik'], B: ['Penyumbang 15% berikutnya', 'awas'], C: ['Sisanya', ''] };
  return [kartu(null, saringan(kotak, async () => {
    const d = await ambil('laporan/abc', kueri('dari', 'sampai', 'cabang_id'));
    if (!d.baris.length) return kartu(null, h('p', { class: 'kosong' }, 'Tidak ada penjualan di rentang ini'));
    return [kartu(null, h('div', { class: 'pita' }, Object.entries(ARTI).map(([k, [arti]]) => d.kelas[k] && h('div', { class: 'angka-besar' }, h('span', { class: 'redup' }, `Kelas ${k}`), h('strong', {}, `${angka(d.kelas[k].barang)} barang`), h('span', { class: 'redup kecil' }, `${arti}, ${rp(d.kelas[k].omzet)}`))))),
      kartu(null, tabel([['Kelas', (b) => tanda(b.kelas, ARTI[b.kelas][1])], ['Barang', (b) => b.nama], ['Terjual', (b) => `${angka(b.jumlah)} ${b.satuan}`, 'angka'], ['Omzet', (b) => rp(b.omzet), 'angka'], ['Kumulatif', (b) => persen(b.kumulatif, b.semua), 'angka']], d.baris))];
  })), kotak];
}

function labaRugi() {
  const kotak = h('div', { class: 'tumpuk' });
  return [kartu(null, saringan(kotak, async () => {
    const d = await ambil('laporan/laba-rugi', kueri('dari', 'sampai', 'cabang_id'));
    const bagian = (awal) => d.baris.filter((b) => b.kode.startsWith(awal));
    const lain = d.baris.filter((b) => !b.kode.startsWith('4-1') && !b.kode.startsWith('5-1'));
    const baris = (b) => [h('dt', {}, `${b.kode} ${b.nama}`), h('dd', {}, rp(b.jumlah))];
    const jumlah = (t, n) => [h('dt', { class: 'tebal', style: 'color:var(--tinta)' }, t), h('dd', { class: `tebal ${n < 0 ? 'bahaya' : ''}` }, rp(n))];
    return kartu(`Laba rugi ${tgl(d.dari)} sampai ${tgl(d.sampai)}`, h('dl', { class: 'rinci', style: 'max-width:640px' }, bagian('4-1').map(baris), jumlah('Penjualan bersih', d.penjualan), bagian('5-1').map(baris), jumlah('Laba kotor', d.laba_kotor), lain.map(baris), jumlah('Laba bersih', d.laba_bersih)));
  })), kotak];
}

function neraca() {
  const kotak = h('div', { class: 'tumpuk' });
  return [kartu(null, saringan(kotak, async () => {
    const d = await ambil('laporan/neraca', kueri('sampai', 'cabang_id'));
    const sisi = (judul, l, n) => kartu(judul, h('dl', { class: 'rinci' }, l.map((b) => [h('dt', {}, `${b.kode} ${b.nama}`), h('dd', {}, rp(b.jumlah))]), h('dt', { class: 'tebal', style: 'color:var(--tinta)' }, 'Jumlah'), h('dd', { class: 'tebal' }, rp(n))));
    const beda = d.jumlah_harta - d.jumlah_kewajiban - d.jumlah_modal;
    return [h('div', { class: 'kisi' }, sisi('Harta', d.harta, d.jumlah_harta), h('div', { class: 'tumpuk' }, sisi('Kewajiban', d.kewajiban, d.jumlah_kewajiban), sisi('Modal', d.modal, d.jumlah_modal))), h('div', {}, beda === 0 ? tanda('Harta sama dengan kewajiban ditambah modal', 'baik') : tanda(`Selisih ${rp(beda)}`, 'bahaya'))];
  }, { rentang: 'sampai' })), kotak];
}

const lihatJurnal = async (id) => {
  try {
    const j = await ambil(`jurnal/${id}`);
    await dialog(`Jurnal #${j.id}`, () => [rincian([['Tanggal', tgl(j.tanggal)], ['Keterangan', j.ket], ['Cabang', j.cabang], ['Dicatat', `${waktu(j.dibuat)}${j.pengguna ? ` oleh ${j.pengguna}` : ''}`]]), tabel([['Akun', (r) => `${r.kode} ${r.nama}`], ['Debit', (r) => (r.debit ? rp(r.debit) : ''), 'angka'], ['Kredit', (r) => (r.kredit ? rp(r.kredit) : ''), 'angka']], j.baris)]);
  } catch (e) {
    gagal(e);
  }
};
async function bukuBesar() {
  const kotak = h('div', { class: 'tumpuk' });
  const awal = await ambil('laporan/buku-besar', kueri('dari', 'sampai', 'cabang_id', 'akun_id'));
  s.akun_id ||= awal.akun_id;
  const segar = async () => {
    const d = await ambil('laporan/buku-besar', kueri('dari', 'sampai', 'cabang_id', 'akun_id'));
    return kartu(null, h('div', { class: 'tumpuk' }, h('p', { class: 'redup' }, `Saldo sebelum ${tgl(d.dari)}: ${rp(d.saldo_awal)}`), tabel([['Tanggal', (b) => tgl(b.tanggal)], ['Keterangan', (b) => b.ket], ['Debit', (b) => (b.debit ? rp(b.debit) : ''), 'angka'], ['Kredit', (b) => (b.kredit ? rp(b.kredit) : ''), 'angka'], ['Saldo', (b) => rp(b.saldo), 'angka']], d.baris, { klik: (b) => lihatJurnal(b.id), kosong: 'Tidak ada mutasi di rentang ini' }), d.baris.length === 500 && h('p', { class: 'redup kecil' }, 'Ditampilkan 500 baris pertama. Persempit rentang tanggalnya untuk melihat yang lain.')));
  };
  const tulis = async () => {
    const baris = [];
    const isi = h('div', { class: 'tumpuk', style: 'gap:.4rem' });
    const beda = h('p', { class: 'redup kanan' });
    const hitung = () => {
      const n = baris.reduce((a, b) => a + (bacaUang(b.debit) ?? 0) - (bacaUang(b.kredit) ?? 0), 0);
      beda.textContent = n === 0 ? 'Debit dan kredit sudah sama' : `Selisih ${rp(n)}`;
    };
    const tambah = () => {
      const b = { akun: h('select', { 'aria-label': 'Akun' }, awal.akun.map((a) => h('option', { value: a.kode }, `${a.kode} ${a.nama}`))), debit: isianUang(null, { placeholder: 'Debit', 'aria-label': 'Debit' }), kredit: isianUang(null, { placeholder: 'Kredit', 'aria-label': 'Kredit' }) };
      baris.push(b);
      isi.append(h('div', { style: 'display:grid;grid-template-columns:2fr 1fr 1fr;gap:.4rem' }, b.akun, b.debit, b.kredit));
    };
    isi.addEventListener('input', hitung);
    tambah();
    tambah();
    hitung();
    const ok = await dialogFormulir('Jurnal manual', [{ k: 'ket', label: 'Keterangan', wajib: true, penuh: true }, { k: 'baris', jenis: 'sendiri', isi: () => ({ e: h('div', { class: 'tumpuk' }, isi, h('div', { class: 'baris' }, h('span', { class: 'regang' }, tombol('Tambah baris', tambah, 'mungil')), beda)), baca: () => baris.map((b) => ({ akun: b.akun.value, debit: bacaUang(b.debit) ?? 0, kredit: bacaUang(b.kredit) ?? 0 })).filter((b) => b.debit || b.kredit) }) }], {}, (v) => api('POST', 'jurnal', v), { lebar: true });
    if (ok) (pesan('Jurnal disimpan'), muat(kotak, segar));
  };
  return [kartu(null, h('div', { class: 'tumpuk' }, saringan(kotak, segar, { tambahan: [['akun_id', 'Akun', awal.akun.map((a) => [a.id, `${a.kode} ${a.nama}`])]] }), boleh('jurnal.catat') && h('div', {}, tombol('Tulis jurnal manual', tulis, 'mungil')))), kotak];
}

function persediaan() {
  const kotak = h('div', { class: 'tumpuk' });
  return [kartu(null, saringan(kotak, async () => {
    const d = await ambil('laporan/persediaan', kueri('cabang_id'));
    const total = d.baris.reduce((a, b) => a + b.nilai, 0);
    return [kartu('Nilai persediaan', tabel([['Gudang', (b) => b.gudang], ['Kategori', (b) => b.kategori], ['Barang', (b) => angka(b.barang), 'angka'], ['Jumlah', (b) => angka(b.jumlah), 'angka'], ['Nilai modal', (b) => rp(b.nilai), 'angka']], d.baris, { kaki: [['Jumlah', '', 4], [rp(total), 'angka']] })),
      kartu('Mendekati atau lewat kedaluwarsa', tabel([['Barang', (b) => b.nama], ['Gudang', (b) => b.gudang], ['Batch', (b) => b.kode || `#${b.id}`], ['Sisa', (b) => `${angka(b.sisa)} ${b.satuan}`, 'angka'], ['Tanggal', (b) => [tgl(b.kedaluwarsa), ' ', b.hari < 0 && tanda('Lewat', 'bahaya')]]], d.kedaluwarsa, { kosong: 'Tidak ada' }))];
  }, { rentang: false })), kotak];
}

function umur() {
  const kotak = h('div', { class: 'tumpuk' });
  return [kartu(null, saringan(kotak, async () => {
    const d = await ambil('laporan/umur', kueri('jenis', 'cabang_id'));
    const n = (k) => d.baris.reduce((a, b) => a + b[k], 0);
    const kolom = [['belum', 'Belum jatuh tempo'], ['h30', 'Lewat 1-30 hari'], ['h60', '31-60 hari'], ['lebih', 'Lebih dari 60 hari'], ['sisa', 'Jumlah']];
    return kartu(d.jenis === 'piutang' ? 'Piutang pelanggan' : 'Hutang ke pemasok', tabel([['Nama', (b) => b.nama], ['Nota', (b) => angka(b.kali), 'angka'], ...kolom.map(([k, t]) => [t, (b) => (b[k] ? rp(b[k]) : '-'), 'angka'])], d.baris, { kosong: 'Semuanya sudah lunas', kaki: [['Jumlah'], [angka(n('kali')), 'angka'], ...kolom.map(([k]) => [rp(n(k)), 'angka'])] }));
  }, { rentang: false, tambahan: [['jenis', 'Tampilkan', [['piutang', 'Piutang pelanggan'], ['hutang', 'Hutang pemasok']]]] })), kotak];
}

async function periksa() {
  const d = await ambil('laporan/periksa');
  return kartu('Pemeriksaan data', h('div', { class: 'tumpuk' }, h('p', {}, d.beres ? tanda('Semua angka cocok', 'baik') : tanda('Ada yang tidak cocok', 'bahaya'), h('span', { class: 'redup' }, ` ${d.hasil.length} pemeriksaan, ${angka(d.lama_ms)} milidetik`)), tabel([['Pemeriksaan', (b) => b.nama], ['Hasil', (b) => (b.salah ? [tanda(`${angka(b.salah)} tidak cocok`, 'bahaya'), h('pre', { class: 'kecil', style: 'white-space:pre-wrap;margin:.4rem 0 0' }, JSON.stringify(b.contoh, null, 1))] : tanda('Cocok', 'baik'))]], d.hasil)));
}

export default async function laporan([tab]) {
  return [h('div', { class: 'kepala' }, h('h1', {}, 'Laporan'), tombol('Cetak', () => print(), '', 'cetak')), bertab([['penjualan', 'Penjualan', 'laporan.jual', penjualan], ['abc', 'Kelas ABC', 'laporan.jual', abc], ['laba-rugi', 'Laba rugi', 'laporan.uang', labaRugi], ['neraca', 'Neraca', 'laporan.uang', neraca], ['buku-besar', 'Buku besar', 'laporan.uang', bukuBesar], ['persediaan', 'Persediaan', 'laporan.uang', persediaan], ['umur', 'Piutang dan hutang', 'laporan.uang', umur], ['periksa', 'Periksa data', 'laporan.uang', periksa]], tab, (k) => (location.hash = `#/laporan/${k}`))];
}
