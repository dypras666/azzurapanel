// Halaman masuk dan pemasangan pertama.
import { h, api, ambil, formulir } from './inti.js';

const bungkus = (judul, ket, f) => h('div', { class: 'gerbang' }, h('div', { class: 'kartu', style: 'width:min(420px,100%)' }, h('h1', { style: 'margin-bottom:.3rem' }, judul), h('p', { class: 'redup', style: 'margin-bottom:1.1rem' }, ket), f));

export function masuk(selesai) {
  const f = formulir([{ k: 'nama', label: 'Nama masuk', wajib: true, penuh: true, sifat: { autocomplete: 'username', autocapitalize: 'none', autofocus: true } }, { k: 'sandi', label: 'Kata sandi', jenis: 'sandi', wajib: true, penuh: true, sifat: { autocomplete: 'current-password' } }], {}, { tombol: 'Masuk', simpan: async (v) => selesai(await api('POST', 'masuk', v)) });
  setTimeout(() => f.alat.nama.e.focus());
  return bungkus('Masuk ke kasir', 'Pakai nama dan kata sandi dari pemilik toko.', f);
}

export function pasang(selesai) {
  const tempat = h('div', {}, h('p', { class: 'redup' }, 'Memuat…'));
  ambil('awal').then(({ perlu_kunci }) => tempat.replaceChildren(formulir([
    { k: 'toko', label: 'Nama toko', wajib: true, penuh: true }, { k: 'nama', label: 'Nama kamu', wajib: true, penuh: true },
    { k: 'nama_masuk', label: 'Nama masuk', wajib: true, penuh: true, ket: 'Huruf kecil, angka, atau titik', sifat: { autocapitalize: 'none', pattern: '[a-z0-9._\\-]{3,40}' } }, { k: 'sandi', label: 'Kata sandi', jenis: 'sandi', wajib: true, penuh: true, ket: '8 sampai 72 huruf', sifat: { minlength: 8 } },
    perlu_kunci && { k: 'kunci', label: 'Kunci pemasangan', wajib: true, penuh: true, ket: 'Harus sama dengan KASIR_KUNCI_PASANG di server' },
  ], {}, { tombol: 'Pasang', simpan: async (v) => selesai(await api('POST', 'awal', v)) })));
  return bungkus('Pasang kasir', 'Tabel database dibuat sekarang, dan kamu menjadi pemilik tokonya.', tempat);
}
