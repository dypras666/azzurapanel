// Bagian yang dipakai semua halaman: membuat elemen, memanggil API, dialog, formulir, dan tabel.

/** Buat elemen. Isi berupa teks selalu masuk sebagai teks, tidak pernah sebagai HTML. */
export function h(tag, sifat, ...isi) {
  const e = tag === 'svg' || tag.startsWith('svg:') ? document.createElementNS('http://www.w3.org/2000/svg', tag.replace('svg:', '')) : document.createElement(tag);
  for (const [k, v] of Object.entries(sifat ?? {})) {
    if (v === undefined || v === null || v === false) continue;
    if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
    else if (k === 'class') e.setAttribute('class', v);
    else if (k in e && typeof v !== 'string' && !(e instanceof SVGElement)) e[k] = v;
    else e.setAttribute(k, v === true ? '' : v);
  }
  e.append(...isi.flat(3).filter((x) => x !== undefined && x !== null && x !== false).map((x) => (x instanceof Node ? x : String(x))));
  return e;
}

export const saya = { izin: new Set() };
export const boleh = (izin) => izin === '' || saya.izin.has(izin);

export class GalatApi extends Error {
  constructor(status, pesan, bidang) {
    super(pesan);
    this.status = status;
    this.bidang = bidang;
  }
}

export async function api(metode, jalur, isi, tanda) {
  let r;
  let d;
  try {
    r = await fetch(`api/${jalur}`, metode === 'GET' ? { signal: tanda } : { method: metode, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(isi ?? {}), signal: tanda });
  } catch (e) {
    if (e.name === 'AbortError') throw e;
    throw new GalatApi(0, 'Server tidak terjangkau. Periksa sambungannya, lalu coba lagi');
  }
  try {
    d = await r.json();
  } catch (e) {
    if (e.name === 'AbortError') throw e;
  }
  if (r.ok && d !== undefined) return d;
  if (r.status === 401 && jalur !== 'masuk') dispatchEvent(new Event('sesi-habis'));
  throw new GalatApi(r.status, d?.galat ?? `Jawaban server tidak terbaca (${r.status})`, d?.bidang);
}
export const ambil = (jalur, kueri) => api('GET', kueri ? `${jalur}?${new URLSearchParams(Object.entries(kueri).filter(([, v]) => v !== undefined && v !== null && v !== ''))}` : jalur);

const angkaId = new Intl.NumberFormat('id-ID');
export const angka = (n) => angkaId.format(n ?? 0);
export const rp = (n) => (n < 0 ? '-' : '') + 'Rp' + angkaId.format(Math.abs(n ?? 0));
export const ringkas = (n) => {
  const a = Math.abs(n);
  const [bagi, akhiran] = a >= 1e9 ? [1e9, ' M'] : a >= 1e6 ? [1e6, ' jt'] : a >= 1e4 ? [1e3, ' rb'] : [1, ''];
  return (n / bagi).toLocaleString('id-ID', { maximumFractionDigits: bagi === 1 || a / bagi >= 100 ? 0 : 1 }) + akhiran;
};
const bulan = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des'];
// Spasinya spasi keras supaya tanggal tidak terpotong jadi tiga baris di kolom yang sempit.
export const tglPendek = (s) => `${+s.slice(8, 10)}\u00a0${bulan[+s.slice(5, 7) - 1]}`;
export const tgl = (s) => (s ? `${tglPendek(s)}\u00a0${s.slice(0, 4)}` : '-');
export const jam = (s) => (s ? s.slice(11, 16) : '');
export const waktu = (s) => (s ? `${tgl(s)}, ${jam(s)}` : '-');
export const hariIni = (geser = 0) => {
  const d = new Date(Date.now() + geser * 864e5);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
};
/** ID acak untuk keranjang. crypto.randomUUID tidak ada kalau halaman dibuka lewat http biasa di jaringan toko. */
export const idAcak = () => {
  const b = crypto.getRandomValues(new Uint8Array(16));
  b[6] = (b[6] & 15) | 64;
  b[8] = (b[8] & 63) | 128;
  return [...b].map((x) => x.toString(16).padStart(2, '0')).join('').replace(/^(.{8})(.{4})(.{4})(.{4})(.{12})$/, '$1-$2-$3-$4-$5');
};
export const tunda = (kerja, ms) => {
  let t;
  const nanti = (...a) => {
    clearTimeout(t);
    t = setTimeout(() => kerja(...a), ms);
  };
  nanti.batal = () => clearTimeout(t);
  return nanti;
};

const GAMBAR = {
  kasir: 'M4 7h16v12H4zM8 7V4h8v3M8 12h8M8 15h4', dasbor: 'M4 13h6V4H4zM14 20h6V4h-6zM4 20h6v-3H4z', penjualan: 'M6 3h12v18l-3-2-3 2-3-2-3 2zM9 8h6M9 12h6', produk: 'M4 8l8-4 8 4v8l-8 4-8-4zM4 8l8 4 8-4M12 12v8',
  stok: 'M4 20V9l8-5 8 5v11M8 20v-7h8v7M8 16h8', beli: 'M3 5h2l2.500 10h10L20 8H6.500M9 20h.01M16 20h.01', pelanggan: 'M9 11a3.500 3.500 0 1 0 0-7 3.500 3.500 0 0 0 0 7zM3 20c0-3.500 2.500-5.500 6-5.500s6 2 6 5.500M16 5a3 3 0 0 1 0 6M18 14.500c2 .6 3 2.300 3 5.500',
  promo: 'M4 12V5h7l9 9-7 7zM8 9h.01', laporan: 'M5 20V10M10 20V4M15 20v-7M20 20V8', shift: 'M12 7v5l3 2M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18z', sistem: 'M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM12 3v3M12 18v3M4.200 7.500l2.600 1.500M17.200 15l2.600 1.500M4.200 16.500L6.800 15M17.200 9l2.600-1.500',
  cari: 'M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14zM20 20l-4-4', menu: 'M4 7h16M4 12h16M4 17h16', tambah: 'M12 5v14M5 12h14', tutup: 'M6 6l12 12M18 6L6 18', cetak: 'M7 8V3h10v5M7 17H4V8h16v9h-3M7 14h10v7H7z', keranjang: 'M3 5h2l2.500 10h10L20 8H6.500M9 20h.01M16 20h.01', orang: 'M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM4 20c0-4 3.500-6 8-6s8 2 8 6',
};
export const gambar = (nama) => h('svg', { viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', 'stroke-width': '1.8', 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true' }, h('svg:path', { d: GAMBAR[nama] }));

export function pesan(teks, jenis = '') {
  // Pakai popover supaya pesannya tetap terlihat di atas dialog yang sedang terbuka.
  let k = document.querySelector('.pesan');
  k ??= document.body.appendChild(h('div', { class: 'pesan', popover: 'manual', role: 'status' }));
  if (k.matches(':popover-open')) k.hidePopover();
  k.showPopover();
  const p = h('div', { class: jenis }, teks);
  k.append(p);
  setTimeout(() => {
    p.remove();
    if (!k.childElementCount && k.isConnected && k.matches(':popover-open')) k.hidePopover();
  }, jenis === 'bahaya' ? 6500 : 3200);
}
export const gagal = (e) => e.name === 'AbortError' || pesan(e.message, 'bahaya');

/** Dialog. isi menerima fungsi tutup, dan nilai yang diberikan ke tutup menjadi hasilnya. */
export function dialog(judul, bangun, { lebar = false, bawah } = {}) {
  return new Promise((selesai) => {
    let hasil;
    const tutup = (v) => {
      hasil = v;
      d.close();
    };
    const d = h('dialog', { class: lebar ? 'lebar' : '', 'aria-label': judul, onclose: () => (d.remove(), selesai(hasil)) });
    const kaki = bawah?.(tutup);
    d.append(h('div', {}, h('div', { class: 'dialog-atas' }, h('h2', {}, judul), h('button', { type: 'button', class: 'tombol polos mungil', 'aria-label': 'Tutup', onclick: () => tutup() }, gambar('tutup'))), h('div', { class: 'dialog-isi' }, bangun(tutup)), kaki && h('div', { class: 'dialog-bawah' }, kaki)));
    document.body.append(d);
    d.showModal();
  });
}
export const tanya = (judul, teks, tombol = 'Ya', bahaya = false) =>
  dialog(judul, () => h('p', {}, teks), { bawah: (t) => [h('button', { class: 'tombol', onclick: () => t(false) }, 'Tidak jadi'), h('button', { class: `tombol ${bahaya ? 'hapus' : 'utama'}`, onclick: () => t(true) }, tombol)] });

/** Isian rupiah yang memberi titik ribuan sambil diketik. */
export function isianUang(nilai, sifat = {}) {
  const e = h('input', { inputmode: 'numeric', autocomplete: 'off', ...sifat, value: nilai || nilai === 0 ? angka(nilai) : '' });
  e.addEventListener('input', () => {
    const n = e.value.replace(/\D/g, '').slice(0, 13);
    e.value = n === '' ? '' : angka(+n);
  });
  return e;
}
export const bacaUang = (e) => (e.value.replace(/\D/g, '') === '' ? null : +e.value.replace(/\D/g, ''));

/**
 * Formulir dari daftar bidang: {k, label, jenis, wajib, pilihan, ket, penuh, isi, sifat}.
 * jenis: teks, panjang, angka, uang, persen, tanggal, jam, pilih, ya, sandi, atau elemen buatan sendiri lewat isi() dan baca().
 */
export function formulir(bidang, nilai = {}, { simpan, tombol = 'Simpan', batal } = {}) {
  const galat = h('div', { class: 'galat penuh', role: 'alert' });
  const alat = {};
  const kotak = bidang.filter(Boolean).map((b) => {
    const v = nilai[b.k] ?? b.bawaan;
    if (b.jenis === 'ya') {
      const e = h('input', { type: 'checkbox', checked: v === true || v === 1, ...b.sifat });
      alat[b.k] = { e, baca: () => e.checked };
      return h('label', { class: `centang ${b.penuh ? 'penuh' : ''}` }, e, h('span', {}, b.label, b.ket && h('small', { class: 'redup' }, ` ${b.ket}`)));
    }
    if (b.jenis === 'sendiri') {
      const { e, baca } = b.isi(v);
      alat[b.k] = { e, baca };
      return h('div', { class: `bidang ${b.penuh === false ? '' : 'penuh'}` }, b.label && h('span', {}, b.label), e, b.ket && h('small', {}, b.ket));
    }
    let e;
    let baca = () => e.value.trim();
    if (b.jenis === 'pilih') {
      e = h('select', { required: b.wajib, ...b.sifat }, !b.wajib && h('option', { value: '' }, b.kosong ?? '-'), (b.pilihan ?? []).map(([id, teks]) => h('option', { value: id, selected: String(id) === String(v ?? '') }, teks)));
      baca = () => (e.value === '' ? null : /^\d+$/.test(e.value) ? +e.value : e.value);
    } else if (b.jenis === 'uang') {
      e = isianUang(v, { required: b.wajib, ...b.sifat });
      baca = () => bacaUang(e);
    } else if (b.jenis === 'angka') {
      e = h('input', { type: 'number', step: 1, value: v ?? '', required: b.wajib, ...b.sifat });
      baca = () => (e.value === '' ? null : Math.trunc(+e.value));
    } else if (b.jenis === 'persen') {
      e = h('input', { type: 'number', step: 0.01, value: v === undefined || v === null ? '' : v / 100, required: b.wajib, ...b.sifat });
      baca = () => (e.value === '' ? null : Math.round(+e.value * 100));
    } else if (b.jenis === 'panjang') {
      e = h('textarea', { required: b.wajib, ...b.sifat }, v ?? '');
    } else {
      e = h('input', { type: { tanggal: 'date', jam: 'time', sandi: 'password' }[b.jenis] ?? 'text', value: b.jenis === 'jam' ? String(v ?? '').slice(0, 5) : (v ?? ''), required: b.wajib, autocomplete: b.jenis === 'sandi' ? 'new-password' : 'off', ...b.sifat });
    }
    alat[b.k] = { e, baca };
    return h('label', { class: `bidang ${b.penuh || b.jenis === 'panjang' ? 'penuh' : ''}` }, h('span', {}, b.label), e, b.ket && h('small', {}, b.ket));
  });
  const kirim = h('button', { class: 'tombol utama' }, tombol);
  const f = h('form', { class: 'formulir', novalidate: false }, kotak, galat, h('div', { class: 'baris penuh', style: 'justify-content:flex-end' }, batal && h('button', { type: 'button', class: 'tombol', onclick: batal }, 'Batal'), kirim));
  f.addEventListener('submit', async (ev) => {
    ev.preventDefault();
    galat.textContent = '';
    f.querySelectorAll('.salah').forEach((x) => x.classList.remove('salah'));
    kirim.disabled = true;
    try {
      await simpan(Object.fromEntries(Object.entries(alat).map(([k, a]) => [k, a.baca()])));
    } catch (e) {
      galat.textContent = e.message;
      const kena = e.bidang && alat[e.bidang.split(/[.[]/)[0]];
      if (kena) {
        kena.e.closest?.('.bidang')?.classList.add('salah');
        kena.e.focus?.();
      }
    } finally {
      kirim.disabled = false;
    }
  });
  f.alat = alat;
  return f;
}
/** Formulir di dalam dialog. Hasilnya jawaban API, atau undefined kalau ditutup. */
export const dialogFormulir = (judul, bidang, nilai, simpan, opsi = {}) => dialog(judul, (tutup) => [opsi.atas, formulir(bidang, nilai, { tombol: opsi.tombol, batal: () => tutup(), simpan: async (v) => tutup((await simpan(v)) ?? true) })], { lebar: opsi.lebar });

/** Tabel. kolom: [judul, isi(baris), kelas]. */
export function tabel(kolom, baris, { klik, kosong = 'Belum ada data', kaki } = {}) {
  kolom = kolom.filter(Boolean);
  if (!baris.length) return h('p', { class: 'kosong' }, kosong);
  const kepala = h('thead', {}, h('tr', {}, kolom.map(([j, , c]) => h('th', { class: c, scope: 'col' }, j))));
  const badan = h('tbody', {}, baris.map((b) => h('tr', klik ? { class: 'klik', tabindex: 0, onclick: () => klik(b), onkeydown: (e) => e.key === 'Enter' && klik(b) } : {}, kolom.map(([, isi, c]) => h('td', { class: c }, isi(b))))));
  return h('div', { class: 'gulung' }, h('table', {}, kepala, badan, kaki && h('tfoot', {}, h('tr', {}, kaki.map(([isi, c, lebar]) => h('td', { class: c, colspan: lebar }, isi))))));
}
export const rincian = (pasangan) => h('dl', { class: 'rinci' }, pasangan.filter(Boolean).map(([k, v]) => [h('dt', {}, k), h('dd', {}, v)]));
export const tanda = (teks, jenis = '') => h('span', { class: `tanda ${jenis}` }, teks);
export const kartu = (judul, ...isi) => h('section', { class: 'kartu' }, judul && h('h2', {}, judul), ...isi);
export const tombol = (teks, onclick, kelas = '', ikon) => h('button', { type: 'button', class: `tombol ${kelas}`, onclick }, ikon && gambar(ikon), teks);

/** Isi sebuah kotak dengan hasil kerja yang butuh waktu, dan tampilkan galatnya di tempat yang sama. */
export function muat(kotak, kerja) {
  kotak.classList.add('menunggu');
  return Promise.resolve().then(kerja).then((isi) => {
    if (isi !== undefined) kotak.replaceChildren(...[isi].flat(3).filter(Boolean));
  }).catch((e) => e.name === 'AbortError' || kotak.replaceChildren(h('div', { class: 'galat' }, e.message))).finally(() => kotak.classList.remove('menunggu'));
}

/** Halaman bertab. daftar: [kode, judul, izin, isi(kotak)]. */
export function bertab(daftar, terpilih, pindah) {
  daftar = daftar.filter(([, , izin]) => boleh(izin));
  const kini = daftar.find(([k]) => k === terpilih) ?? daftar[0];
  const kotak = h('div', { class: 'tumpuk' });
  const el = h('div', { class: 'tumpuk' }, h('div', { class: 'tab', role: 'tablist' }, daftar.map(([k, j]) => h('button', { role: 'tab', 'aria-selected': String(k === kini[0]), onclick: () => pindah(k) }, j))), kotak);
  muat(kotak, () => kini[3](kotak));
  return el;
}

/** Tombol pindah halaman untuk daftar yang panjang. */
export const halaman = (jumlah, kini, per, pindah) => jumlah > per && h('div', { class: 'baris', style: 'justify-content:flex-end' }, h('span', { class: 'redup kecil' }, `${angka((kini - 1) * per + 1)} sampai ${angka(Math.min(kini * per, jumlah))} dari ${angka(jumlah)}`),
  h('button', { class: 'tombol mungil', disabled: kini <= 1, onclick: () => pindah(kini - 1) }, 'Sebelumnya'), h('button', { class: 'tombol mungil', disabled: kini * per >= jumlah, onclick: () => pindah(kini + 1) }, 'Berikutnya'));

/** Kotak pencari yang menampilkan pilihan di bawahnya. cari(teks) memberi daftar, pilih(x) dipanggil saat dipilih. */
export function pencari({ petunjuk, cari, baris, pilih, sifat }) {
  let daftar = [];
  let sorot = 0;
  let ke = 0;
  let basi = false;
  const ul = h('ul', { role: 'listbox', hidden: true });
  const e = h('input', { type: 'search', placeholder: petunjuk, autocomplete: 'off', ...sifat });
  const ambilSatu = (x) => {
    ul.hidden = true;
    e.value = '';
    pilih(x);
  };
  const lukis = () => {
    ul.replaceChildren(...(daftar.length ? daftar.map((x, i) => h('li', { role: 'option', 'aria-selected': String(i === sorot), onmousedown: (ev) => (ev.preventDefault(), ambilSatu(x)) }, baris(x))) : [h('li', { class: 'redup' }, 'Tidak ditemukan')]));
    ul.hidden = false;
  };
  const jalan = async (langsung = false) => {
    const n = ++ke;
    try {
      const l = await cari(e.value.trim());
      if (n !== ke || document.activeElement !== e) return;
      basi = false;
      daftar = l;
      sorot = 0;
      if (langsung && l.length === 1) ambilSatu(l[0]);
      else lukis();
    } catch (x) {
      gagal(x);
    }
  };
  const nanti = tunda(jalan, 160);
  e.addEventListener('input', () => ((basi = true), nanti()));
  e.addEventListener('focus', () => nanti());
  e.addEventListener('blur', () => (ul.hidden = true));
  e.addEventListener('keydown', (ev) => {
    if (ev.key === 'ArrowDown' || ev.key === 'ArrowUp') {
      ev.preventDefault();
      sorot = Math.max(0, Math.min(daftar.length - 1, sorot + (ev.key === 'ArrowDown' ? 1 : -1)));
      lukis();
    } else if (ev.key === 'Enter') {
      ev.preventDefault();
      if (basi) nanti.batal(), jalan(true);
      else if (!ul.hidden && daftar[sorot]) ambilSatu(daftar[sorot]);
    } else if (ev.key === 'Escape' && !ul.hidden) {
      ev.preventDefault();
      ul.hidden = true;
    }
  });
  return h('div', { class: 'pencari' }, e, ul);
}
export const cariBarang = (pilih, sifat) => pencari({ petunjuk: 'Cari nama, SKU, atau pindai barcode', cari: (t) => ambil('varian', { cari: t }), baris: (x) => [h('span', {}, x.nama), h('span', { class: 'redup kecil' }, x.sku)], pilih, sifat });
export const cariPelanggan = (pilih, sifat) => pencari({ petunjuk: 'Cari nama, kode, atau telepon', cari: async (t) => (await ambil('pelanggan', { cari: t })).baris.slice(0, 20), baris: (x) => [h('span', {}, x.nama), h('span', { class: 'redup kecil' }, `${x.kode} · ${x.tingkat}`)], pilih, sifat });

let pilihanAda;
/** Kategori, merek, satuan, dan pilihan formulir lain. Disimpan sampai segarkan() dipanggil. */
export const pilihan = () => (pilihanAda ??= ambil('pilihan').catch((e) => ((pilihanAda = undefined), Promise.reject(e))));
export const segarkan = () => (pilihanAda = undefined);
/** Kategori sebagai pilihan bertingkat. */
export const pilihanKategori = (kategori) => {
  const out = [];
  const turun = (induk, dalam) => kategori.filter((k) => k.induk_id === induk).forEach((k) => (out.push([k.id, '\u2003'.repeat(dalam) + k.nama]), turun(k.id, dalam + 1)));
  turun(null, 0);
  return out;
};
