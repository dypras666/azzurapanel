// Kerangka aplikasi: memeriksa sesi, menampilkan menu menurut izin, dan memuat halaman yang dibuka.
import { h, saya, boleh, api, ambil, gambar, muat, pesan, gagal, dialogFormulir, segarkan } from './inti.js';

// kode: [judul, izin (salah satu cukup), modul]
const HALAMAN = {
  kasir: ['Kasir', ['kasir.jual'], () => import('./kasir.js')],
  dasbor: ['Dasbor', ['laporan.jual', 'laporan.uang'], () => import('./dasbor.js')],
  penjualan: ['Penjualan', ['kasir.jual'], () => import('./penjualan.js')],
  shift: ['Shift', ['kasir.jual', 'shift.lihat'], () => import('./shift.js')],
  produk: ['Produk', ['produk.lihat'], () => import('./produk.js')],
  stok: ['Stok', ['stok.lihat'], () => import('./stok.js')],
  beli: ['Pembelian', ['beli.lihat'], () => import('./beli.js')],
  pelanggan: ['Pelanggan', ['pelanggan.lihat'], () => import('./pelanggan.js')],
  promo: ['Promo', ['promo.ubah'], () => import('./promo.js')],
  laporan: ['Laporan', ['laporan.jual', 'laporan.uang'], () => import('./laporan.js')],
  sistem: ['Sistem', ['pengguna.ubah', 'setelan.ubah', 'jejak.lihat'], () => import('./sistem.js')],
};
const akar = document.getElementById('app');
const terbuka = () => Object.keys(HALAMAN).filter((k) => HALAMAN[k][1].some(boleh));

const pakaiSaya = (s) => {
  Object.assign(saya, s, { izin: new Set(s.izin) });
  document.title = s.toko.nama;
};

async function mulai() {
  try {
    pakaiSaya(await ambil('saya'));
  } catch (e) {
    if (e.status !== 401) {
      const { terpasang } = await ambil('awal').catch(() => ({}));
      if (terpasang === false) return gerbang('pasang');
      return akar.replaceChildren(h('div', { class: 'tengah' }, h('p', {}, e.message), h('p', { style: 'margin-top:1rem' }, h('button', { class: 'tombol', onclick: mulai }, 'Coba lagi'))));
    }
    const { terpasang } = await ambil('awal');
    return gerbang(terpasang ? 'masuk' : 'pasang');
  }
  rangka();
}

async function gerbang(jenis) {
  const m = await import('./masuk.js');
  akar.replaceChildren(m[jenis]((s) => {
    pakaiSaya(s);
    segarkan();
    rangka();
  }));
}

const tautan = (k) => h('a', { href: `#/${k}`, 'data-hal': k }, gambar(k), HALAMAN[k][0]);
let isi;
let sisi;

function rangka() {
  const boleh = terbuka();
  isi = h('main', { class: 'isi' });
  sisi = h('nav', { class: 'sisi', 'aria-label': 'Menu' }, h('div', { class: 'toko' }, h('strong', {}, saya.toko.nama), h('span', { class: 'redup kecil' }, saya.daftar_cabang.find((c) => c.id === saya.cabang)?.nama)), boleh.map(tautan),
    h('div', { class: 'akun' }, saya.daftar_cabang.length > 1 && h('select', { 'aria-label': 'Pindah cabang', onchange: (e) => pindahCabang(+e.target.value) }, saya.daftar_cabang.map((c) => h('option', { value: c.id, selected: c.id === saya.cabang }, c.nama))),
      h('div', {}, h('div', { class: 'tebal' }, saya.nama), h('div', { class: 'redup kecil' }, saya.peran)),
      h('div', { class: 'baris' }, h('button', { class: 'tombol mungil', onclick: gantiSandi }, 'Ganti sandi'), h('button', { class: 'tombol mungil', onclick: keluar }, 'Keluar'))));
  const utama = boleh.slice(0, 4);
  akar.replaceChildren(h('div', { class: 'rangka' }, sisi, isi, h('nav', { class: 'bawah', 'aria-label': 'Menu utama' }, utama.map(tautan), h('button', { onclick: () => sisi.classList.toggle('buka') }, gambar('menu'), 'Lainnya'))));
  arahkan();
}

let urutan = 0;
async function arahkan() {
  if (!isi?.isConnected) return;
  const [kode, ...sisa] = decodeURIComponent(location.hash.replace(/^#\/?/, '')).split('/');
  const boleh = terbuka();
  if (!boleh.includes(kode)) {
    if (!boleh.length) return isi.replaceChildren(h('p', { class: 'tengah' }, 'Peranmu belum punya izin apa pun. Minta pemilik toko mengaturnya.'));
    return location.replace(`#/${boleh[0]}`);
  }
  const n = ++urutan;
  sisi.classList.remove('buka');
  document.querySelectorAll('[data-hal]').forEach((a) => (a.dataset.hal === kode ? a.setAttribute('aria-current', 'page') : a.removeAttribute('aria-current')));
  dispatchEvent(new Event('ganti-halaman'));
  const baru = h('main', { class: `isi ${kode === 'kasir' ? 'lebar' : ''}` });
  isi.replaceWith(baru);
  isi = baru;
  await muat(baru, async () => {
    const m = await HALAMAN[kode][2]();
    if (n !== urutan) return undefined;
    return m.default(sisa, baru);
  });
}
addEventListener('hashchange', arahkan);
addEventListener('sesi-habis', () => gerbang('masuk'));

async function pindahCabang(id) {
  try {
    pakaiSaya(await api('POST', 'saya/cabang', { cabang_id: id }));
    rangka();
  } catch (e) {
    gagal(e);
  }
}
async function keluar() {
  try {
    await api('POST', 'keluar');
  } catch (e) {
    if (e.status !== 401) return gagal(e);
  }
  sessionStorage.clear();
  gerbang('masuk');
}
async function gantiSandi() {
  const h = await dialogFormulir('Ganti kata sandi', [{ k: 'lama', label: 'Kata sandi sekarang', jenis: 'sandi', wajib: true, penuh: true, sifat: { autocomplete: 'current-password' } }, { k: 'baru', label: 'Kata sandi baru', jenis: 'sandi', wajib: true, penuh: true, ket: '8 sampai 72 huruf' }], {}, (v) => api('POST', 'saya/sandi', v), { tombol: 'Ganti' });
  if (h) pesan('Kata sandi diganti. Perangkat lain sudah dikeluarkan');
}

mulai();
