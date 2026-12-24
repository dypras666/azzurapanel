// Panggilan API, kabar, dialog, lembar samping, dan pemantau tugas.
import { aturZonaSTB, tj, tjs } from './bahasa.js';
import { h, ikon, tambal, tombol } from './dom.js';

export const info = {};
// isiInfo mencatat keterangan panel dari jawaban "saya", termasuk zona waktu STB yang dipakai untuk menulis jam.
export function isiInfo(s) {
  Object.assign(info, s);
  aturZonaSTB(s.zona);
}

// Server menyebut isian dengan nama API-nya, sedangkan di halaman dipakai nama yang tertulis di formulir.
const namaIsian = { host_tambahan: tj('alamat'), memori_mb: tj('batas memori'), cadangan_simpan: tj('jumlah cadangan') };
export class GalatAPI extends Error {
  constructor(status, pesan) {
    const s = tjs(pesan).replace(/^[a-z_]+/, (n) => namaIsian[n] || n);
    super(/^\S+\.\S/.test(s) ? s : s[0].toUpperCase() + s.slice(1)); // nama domain di awal kalimat dibiarkan
    this.status = status;
    this.asli = pesan; // sebelum diterjemahkan, untuk mengenali jenis galatnya
  }
}

const siarkan = (nama, detail) => dispatchEvent(new CustomEvent(nama, { detail }));
let tersambung = true;
function tandai(v) {
  if (v !== tersambung) siarkan('sambungan', tersambung = v);
}

export async function minta(metode, jalur, isi) {
  const o = { method: metode, headers: {}, cache: 'no-store' };
  if (metode !== 'GET') {
    o.headers['X-Azzura'] = '1';
    o.headers['Content-Type'] = 'application/json';
    o.body = JSON.stringify(isi ?? {});
  }
  let r;
  try {
    r = await fetch('/api/v1/' + jalur, o);
  } catch {
    tandai(false);
    throw new GalatAPI(0, tj('STB tidak bisa dihubungi. Pastikan masih menyala dan ada di jaringan yang sama.'));
  }
  tandai(true);
  const data = await r.json().catch(() => ({}));
  if (r.ok) return data;
  if (r.status === 401) siarkan('keluar');
  throw new GalatAPI(r.status, data.galat || tj`Permintaan gagal (kode ${r.status}).`);
}

// ambil memakai lagi jawaban terakhir selama umurnya belum lewat, supaya STB tidak ditanya terus.
const simpanan = new Map();
export function ambil(jalur, umur = 0) {
  const s = simpanan.get(jalur);
  if (s && Date.now() - s.t < umur) return s.janji;
  const janji = minta('GET', jalur);
  simpanan.set(jalur, { t: Date.now(), janji });
  janji.catch(() => simpanan.delete(jalur));
  return janji;
}
export function segarkan() {
  simpanan.clear();
  siarkan('segarkan');
}

// kenali mengambil lagi keterangan panel, misalnya bagian mana yang menyala, lalu menu disusun ulang.
let mengenali = null;
export function kenali() {
  return mengenali ||= minta('GET', 'saya').then((s) => { isiInfo(s); siarkan('menu'); }).catch(() => { /* menu lama dipakai dulu */ }).finally(() => { mengenali = null; });
}

// ---- kabar singkat ----

const wadah = document.getElementById('kabar');
function naikkan() { // supaya tetap terlihat di atas dialog yang sedang terbuka
  if (!wadah.showPopover) return;
  if (wadah.matches(':popover-open')) wadah.hidePopover();
  if (wadah.childElementCount) wadah.showPopover();
}
function buang(el) {
  el.remove();
  if (!wadah.childElementCount && wadah.showPopover && wadah.matches(':popover-open')) wadah.hidePopover();
}
export function kabar(jenis, judul, ket, lama = 6000) {
  const el = h('div.kabar.' + jenis, null, ikon({ selesai: 'cek', gagal: 'awas', jalan: 'ulang' }[jenis]), h('div', null, h('strong', null, tjs(judul)), h('small', null, tjs(ket) || '')),
    h('button.bulat', { type: 'button', 'aria-label': tj('Tutup kabar'), onclick: () => buang(el) }, ikon('tutup')));
  if (!ket) el.querySelector('small').remove();
  wadah.append(el);
  naikkan();
  if (lama) setTimeout(() => buang(el), lama);
  return el;
}

// kerjakan menandai tombol sedang bekerja dan menampilkan penyebabnya kalau gagal.
export async function kerjakan(t, f) {
  if (t?.getAttribute('aria-busy') === 'true') return undefined;
  t?.setAttribute('aria-busy', 'true');
  try {
    return await f();
  } catch (e) {
    if (e.status !== 401) kabar('gagal', tj('Tidak berhasil'), e.message, 12000);
    return undefined;
  } finally {
    t?.removeAttribute('aria-busy');
  }
}

// ---- tugas panjang ----

const jeda = (ms) => new Promise((ok) => setTimeout(ok, ms));
// ikuti menunggu satu tugas sampai selesai sambil melaporkan langkah yang sedang dikerjakan.
export async function ikuti(id, lapor) {
  await jeda(300);
  for (;;) {
    let x;
    try {
      x = await minta('GET', 'tugas/' + id);
    } catch (e) {
      if (e.status !== 0 && e.status < 500) throw e;
      await jeda(3000);
      continue;
    }
    if (x.selesai) return x;
    lapor(tjs(x.pesan.at(-1)) || tj('Menunggu giliran'));
    await jeda(1000);
  }
}

const dipantau = new Set();
export async function pantau(t, selesai) {
  if (!t?.id || dipantau.has(t.id)) return;
  dipantau.add(t.id);
  const el = kabar('jalan', t.judul, tj('Memulai'), 0), ket = el.querySelector('small');
  try {
    const x = await ikuti(t.id, (s) => { if (ket.textContent !== s) ket.textContent = s; });
    segarkan();
    if (x.keadaan === 'gagal') kabar('gagal', tjs(x.judul) + tj(' gagal'), x.galat, 20000);
    else kabar('selesai', tjs(x.judul) + tj(' selesai'), x.hasil?.pesan);
    selesai?.(x);
  } catch { /* tugasnya sudah tidak tercatat, atau sesinya habis */ }
  dipantau.delete(t.id);
  buang(el);
}
export async function pantauYangJalan() {
  try {
    for (const t of (await minta('GET', 'tugas')).tugas) if (!t.selesai) pantau(t, kenali); // bisa jadi yang ditunggu bagian panel yang sedang dipasang
  } catch { /* dicoba lagi saat halaman dibuka berikutnya */ }
}

// ---- dialog ----

let nomor = 0;
// beres dijalankan sekali saat dialog ditutup, lewat tombol, lewat Escape, atau lewat tombol kembali.
// jaga boleh memberi alasan supaya ditanyakan dulu, misalnya karena ada ketikan yang belum disimpan.
function buatDialog(kelas, judulTeks, isi, beres, { keras, jaga } = {}) {
  const id = 'judul-' + ++nomor;
  let sudah = false;
  // Tidak menunggu kejadian close, karena browser baru mengirimnya saat layar digambar lagi.
  const tutup = () => {
    if (sudah) return;
    sudah = true;
    if (d.open) d.close();
    d.remove();
    beres();
  };
  const mauTutup = async () => {
    const alasan = jaga?.();
    if (!alasan || await tanya({ judul: tj('Tutup tanpa menyimpan?'), isi: alasan, ya: tj('Tutup'), jenis: 'bahaya' })) tutup();
  };
  const d = h('dialog.' + kelas, { 'aria-labelledby': id }, isi(h('h2', { id, tabindex: '-1' }, judulTeks), mauTutup));
  d.tutup = tutup;
  d.addEventListener('cancel', (e) => { // tombol Escape, atau tombol kembali di Android
    if (e.target !== d) return; // batal memilih berkas juga mengirim kejadian bernama sama
    if (jaga?.()) e.preventDefault();
    mauTutup();
  });
  d.addEventListener('close', tutup);
  let awal = null;
  d.addEventListener('pointerdown', (e) => { awal = e.target; });
  d.addEventListener('click', (e) => { if (!keras && e.target === d && awal === d) tutup(); });
  document.body.append(d);
  d.showModal();
  return d;
}

// lembar adalah panel samping di PC dan lembar bawah di HP.
export function lembar(judul, { tutup, keras, jaga } = {}) {
  const badan = h('div.badan');
  let jam;
  const d = buatDialog('lembar', judul, (j, t) => [h('header', null, j, h('button.bulat', { type: 'button', 'aria-label': tj('Tutup'), onclick: t }, ikon('tutup'))), badan], () => { clearTimeout(jam); tutup?.(); }, { keras, jaga });
  if (!keras) d.querySelector('h2').focus();
  const L = {
    badan,
    tutup: d.tutup,
    judul: (t) => { d.querySelector('h2').textContent = t; },
    get hidup() { return d.isConnected && d.open; },
    kaki: (...tombolnya) => { d.querySelector('footer')?.remove(); d.append(h('footer', null, tombolnya)); },
    isi: (...x) => badan.replaceChildren(...x.flat().filter(Boolean)),
    // hidupkan memperbarui isi lembar secara berkala selama masih terbuka.
    hidupkan: (f, jeda) => {
      const putar = async () => {
        clearTimeout(jam);
        try {
          const baru = h('div', null, await f());
          if (!L.hidup) return;
          const log = badan.querySelector('.log'), diBawah = !log || log.scrollHeight - log.scrollTop - log.clientHeight < 40;
          if (badan.firstElementChild?.dataset.isi) { baru.dataset.isi = '1'; tambal(badan.firstElementChild, baru); } else { baru.dataset.isi = '1'; badan.replaceChildren(baru); }
          const kini = badan.querySelector('.log');
          if (kini && diBawah) kini.scrollTop = kini.scrollHeight;
        } catch (e) {
          if (!L.hidup) return;
          if (e.status === 404) return d.tutup();
          if (!badan.firstElementChild?.dataset.isi) badan.replaceChildren(kotakGalat(e.message));
        }
        if (jeda) jam = setTimeout(() => (document.hidden ? (jam = setTimeout(putar, jeda)) : putar()), jeda);
      };
      badan.replaceChildren(memuat());
      L.segarkan = putar;
      return putar();
    },
  };
  return L;
}

// tanya meminta kepastian. Untuk yang tidak bisa dibatalkan, namanya harus diketik ulang.
export function tanya({ judul, isi, ya, tidak = tj('Batal'), jenis = 'utama', ketik, tambahan }) {
  return new Promise((jawab) => {
    let hasil = false;
    const kolom = ketik && h('input', { type: 'text', autocomplete: 'off', autocapitalize: 'none', spellcheck: 'false', id: 'ketik-ulang' });
    const setuju = h('button.tombol.' + jenis, { type: 'submit', disabled: !!ketik }, ya);
    if (kolom) kolom.addEventListener('input', () => { setuju.disabled = kolom.value.trim() !== ketik; });
    const d = buatDialog('tanya', judul, (j, t) => [j, h('p.redup', null, isi), h('form.isian', { onsubmit: (e) => { e.preventDefault(); if (setuju.disabled) return; hasil = true; t(); } },
      tambahan, kolom && h('div.ruang', null, h('label', { for: 'ketik-ulang' }, tj('Ketik '), h('code', null, ketik), tj(' untuk melanjutkan')), kolom),
      h('div.aksi', null, h('button.tombol', { type: 'button', onclick: t }, tidak), setuju))], () => jawab(hasil));
    (kolom || d.querySelector('.aksi .tombol')).focus();
  });
}

// ---- potongan yang sering dipakai ----

export const memuat = (teks = tj('Memuat')) => h('div.memuat', { role: 'status' }, ikon('ulang'), teks);
export const kotakGalat = (pesan, ulangi) => h('div', null, h('div.galat', { role: 'alert' }, ikon('awas'), h('span', null, tjs(pesan))), ulangi && h('p', { gaya: { 'margin-top': '.75rem' } }, tombol(tj('Coba lagi'), ulangi, { ikon: 'ulang' })));

export async function keClipboard(teks, dekat) {
  try {
    await navigator.clipboard.writeText(teks);
    return true;
  } catch { /* lewat HTTP biasa browser tidak menyediakannya, jadi pakai cara lama */ }
  const t = h('textarea', { readonly: true, 'aria-hidden': 'true', gaya: { position: 'fixed', opacity: '0', left: '0', top: '0' } });
  t.value = teks;
  (dekat.closest('dialog') || document.body).append(t);
  t.select();
  const ok = document.execCommand('copy');
  t.remove();
  dekat.focus();
  return ok;
}
export function salin(teks, label = tj('Salin')) {
  const t = h('button.bulat', { type: 'button', 'aria-label': label, title: label, onclick: async () => {
    const ok = await keClipboard(teks, t);
    t.replaceChildren(ikon(ok ? 'cek' : 'awas'));
    t.setAttribute('aria-label', ok ? tj('Tersalin') : tj('Gagal menyalin, pilih teksnya secara manual'));
    setTimeout(() => { t.replaceChildren(ikon('salin')); t.setAttribute('aria-label', label); }, 1600);
  } }, ikon('salin'));
  return h('div.salin', null, h('code', null, teks), t);
}

export function ruang(label, kolom, bantu) {
  const id = kolom.id || (kolom.id = 'isian-' + ++nomor);
  if (bantu) kolom.setAttribute('aria-describedby', id + '-bantu');
  return h('div.ruang', null, h('label', { for: id }, label), kolom.dataset.samping ? h('div.samping', null, kolom, kolom.pasangan) : kolom, bantu && h('p.bantu', { id: id + '-bantu' }, bantu));
}
export const kolom = (sifat) => h('input', { type: 'text', autocomplete: 'off', autocapitalize: 'none', spellcheck: 'false', ...sifat });
export function kolomSandi(sifat) {
  const k = h('input', { type: 'password', autocapitalize: 'none', spellcheck: 'false', ...sifat });
  k.dataset.samping = '1';
  k.pasangan = h('button.bulat', { type: 'button', 'aria-label': tj('Tampilkan sandi'), 'aria-pressed': 'false', onclick: () => {
    const lihat = k.type === 'password';
    k.type = lihat ? 'text' : 'password';
    k.pasangan.setAttribute('aria-pressed', String(lihat));
  } }, ikon('mata'));
  return k;
}
export const pilih = (sifat, daftar, terpilih) => h('select', sifat, daftar.map(([v, t]) => h('option', { value: v, selected: String(v) === String(terpilih) }, t)));
export function radio(nama, judul, daftar, terpilih) {
  return h('fieldset.ruang', null, h('legend', null, judul), daftar.map(([v, t, ket]) => h('label.pilihan', null, h('input', { type: 'radio', name: nama, value: v, checked: v === terpilih }), h('span', null, t), ket && h('small', null, ket))));
}

// formulir menampilkan kesalahan di tempatnya dan menjaga supaya tombol tidak tertekan dua kali.
export function formulir(isi, kirim, tombolTeks, { kaki } = {}) {
  const pesan = h('div.pesan'), setuju = h('button.tombol.utama', { type: 'submit' }, tombolTeks);
  const f = h('form.isian', { novalidate: true, onsubmit: async (e) => {
    e.preventDefault();
    if (setuju.getAttribute('aria-busy') === 'true') return;
    pesan.replaceChildren();
    setuju.setAttribute('aria-busy', 'true');
    try {
      await kirim(new FormData(f), setuju);
    } catch (g) {
      pesan.replaceChildren(kotakGalat(g.message));
      pesan.scrollIntoView({ block: 'nearest' });
    }
    setuju.removeAttribute('aria-busy');
  } }, isi, pesan);
  if (kaki) {
    f.id = 'formulir-' + ++nomor;
    setuju.setAttribute('form', f.id);
    kaki(setuju);
  } else f.append(h('div', null, setuju));
  return f;
}
