// Bahasa dan zona waktu tampilan. Teks di kode ditulis dalam bahasa Indonesia. Bahasa lain memakai kamus
// /bahasa/<kode>.json, yang hanya diambil kalau bahasanya dipilih, jadi panel berbahasa Indonesia tidak terbebani.
//
//   tj('Simpan')           teks tetap di kode
//   tj`Hapus ${nama}?`     teks dengan isian. Kunci kamusnya "Hapus {0}?"
//   tjs(pesan)             teks yang datang dari server: galat, langkah tugas, saran, keterangan plugin
//
// tj hanya menerima teks yang tertulis langsung di kode, karena uji TestBahasa memungutnya dari sana.
export const daftarBahasa = [['id', 'Bahasa Indonesia'], ['en', 'English']];
const lokalBahasa = { id: 'id-ID', en: 'en-GB' };

const ingat = (k) => { try { return localStorage.getItem(k) || ''; } catch { return ''; } };
function simpan(k, v) {
  try { if (v) localStorage.setItem(k, v); else localStorage.removeItem(k); } catch { /* hanya berlaku sampai halaman ditutup */ }
}

// Pilihan yang tersimpan selalu menang. Tanpa pilihan, dipakai bahasa pertama di browser yang ada di daftarBahasa,
// atau bahasa Inggris kalau tidak ada yang cocok. Browser lama menyebut bahasa Indonesia "in", bukan "id".
const didukung = (k) => daftarBahasa.some(([d]) => d === k);
function bahasaBrowser() {
  const l = (navigator.languages || []).map((x) => x.toLowerCase().split('-')[0]);
  return l.map((k) => (k === 'in' ? 'id' : k)).find(didukung) || 'en';
}

export const bahasa = didukung(ingat('bahasa')) ? ingat('bahasa') : bahasaBrowser();
export const lokal = lokalBahasa[bahasa];

let teks = null, server = null, bentuk = [];
if (bahasa !== 'id') {
  try {
    const k = await (await fetch(`/bahasa/${bahasa}.json`)).json();
    teks = new Map(Object.entries(k.teks));
    server = new Map(Object.entries(k.server));
    bentuk = Object.entries(k.pola);
  } catch { /* kamus tidak terambil: tampil dalam bahasa Indonesia */ }
}
document.documentElement.lang = bahasa;

// Bahasa Indonesia juga disimpan, supaya tetap terpakai di browser yang berbahasa lain.
// Halaman dimuat ulang karena judul halaman dan daftar pilihan disusun sekali saat modul dimuat.
export function gantiBahasa(k) {
  simpan('bahasa', k);
  location.reload();
}

// ---- teks tetap ----

// Isian di kamus: {0} nilai pertama, {0|satu|banyak} memilih kata menurut nilainya, untuk bahasa yang membedakan jamak.
const isian = /\{(\d+)(?:\|([^|{}]*)\|([^{}]*))?\}/g;
const kunciTemplat = new WeakMap();
const pilihIsian = (nilai, i, satu, banyak) => (satu === undefined ? nilai[i] : Number(nilai[i]) === 1 ? satu : banyak);

// tj('Simpan') atau tj`Hapus ${nama}?`. Kata yang artinya dua di bahasa lain diberi konteks, tj('Menyala', 'sejak'):
// tampilnya tetap "Menyala", tetapi kuncinya di kamus "Menyala@@sejak".
export function tj(s, ...nilai) {
  if (typeof s === 'string') return teks?.get(nilai.length ? s + '@@' + nilai[0] : s) ?? s;
  let k = kunciTemplat.get(s);
  if (k === undefined) kunciTemplat.set(s, k = s.reduce((a, b, i) => `${a}{${i - 1}}${b}`));
  const pola = teks?.get(k) ?? k;
  // Isian berupa elemen menghasilkan larik, supaya bisa langsung dijadikan isi h().
  if (!nilai.some((v) => v !== null && typeof v === 'object')) return pola.replace(isian, (_, i, satu, banyak) => String(pilihIsian(nilai, i, satu, banyak)));
  const out = [];
  let akhir = 0;
  for (const m of pola.matchAll(isian)) {
    out.push(pola.slice(akhir, m.index), pilihIsian(nilai, m[1], m[2], m[3]));
    akhir = m.index + m[0].length;
  }
  out.push(pola.slice(akhir));
  return out;
}

// ---- teks dari server ----

// Server selalu menjawab dalam bahasa Indonesia. Kamusnya dua bagian: "server" untuk teks yang sama persis, dan "pola"
// yang kuncinya teks di kode Go apa adanya, termasuk %s dan %d, jadi "aplikasi %s tidak ada" cocok dengan
// "aplikasi toko tidak ada". Pencocokan memakai potongan teks tetapnya saja (tanpa regex), sehingga pesan sepanjang
// apa pun selesai dalam satu lintasan.
//
// Pola yang teks tetapnya sedikit, misalnya "%s dihapus", cocok dengan kalimat apa saja yang kebetulan berakhiran sama.
// Supaya hasilnya tidak campur dua bahasa, pola seperti itu hanya dipakai kalau isiannya memang berupa data (nama,
// angka, jalur) atau ikut terterjemahkan. Kalau tidak, pesannya dibiarkan utuh dalam bahasa Indonesia.
const reKata = /%(?:\[(\d+)\])?[-+# 0]*\d*(?:\.\d+)?([a-zA-Z%])/g;
let pola = null;
const hasilServer = new Map();

function susunPola() {
  pola = [];
  for (const [k, v] of bentuk) {
    const ruas = [''], jenis = [];
    let akhir = 0;
    for (const m of k.matchAll(reKata)) {
      ruas[ruas.length - 1] += k.slice(akhir, m.index);
      akhir = m.index + m[0].length;
      if (m[2] === '%') ruas[ruas.length - 1] += '%';
      else { jenis.push(m[2]); ruas.push(''); }
    }
    ruas[ruas.length - 1] += k.slice(akhir);
    const huruf = ruas.join('').replace(/[^a-zA-Z]/g, '').length;
    if (jenis.length && huruf && k !== v) pola.push({ ruas, jenis, v, tetap: ruas.reduce((a, b) => a + b.length, 0), ringan: huruf < 10 });
  }
  pola.sort((a, b) => b.tetap - a.tetap); // yang teks tetapnya paling panjang dicoba dulu
}

function cocok(p, s) {
  const r = p.ruas, n = r.length - 1, akhir = s.length - r[n].length;
  if (s.length < p.tetap || !s.startsWith(r[0]) || !s.endsWith(r[n])) return null;
  const t = [];
  let i = r[0].length;
  for (let k = 1; k < n; k++) {
    const j = s.indexOf(r[k], i);
    if (j < 0 || j + r[k].length > akhir) return null;
    t.push(s.slice(i, j));
    i = j + r[k].length;
  }
  if (i > akhir) return null;
  t.push(s.slice(i, akhir));
  return t.every((x, k) => p.jenis[k] !== 'd' || /^-?\d+$/.test(x)) ? t : null;
}

// Isian yang memuat kata biasa (huruf kecil semua) di antara spasi dianggap kalimat, bukan data.
const kalimat = /(^| )[a-z]{3,}( |$)/;

function alihServer(s, dalam) {
  const tepat = server.get(s);
  if (tepat !== undefined) return tepat;
  if (!pola) susunPola();
  for (const p of pola) {
    const t = cocok(p, s);
    if (!t) continue;
    // Isiannya bisa berupa pesan lain yang dibungkus, misalnya "tidak bisa menyimpan: disk penuh".
    const isi = t.map((x) => (dalam < 3 && x.includes(' ') ? alihServer(x, dalam + 1) : x));
    if (p.ringan && t.some((x, k) => isi[k] === x && x.includes(' ') && kalimat.test(x))) continue;
    let urut = 0;
    return p.v.replace(reKata, (_, ke, j) => (j === '%' ? '%' : isi[ke ? ke - 1 : urut++] ?? ''));
  }
  // Pesan yang membungkus pesan lain, misalnya "cadangan gagal: disk penuh", dicoba bagian demi bagian.
  const i = s.indexOf(': ');
  if (dalam < 3 && i > 0) {
    const a = s.slice(0, i), b = s.slice(i + 2), a2 = alihServer(a, dalam + 1), b2 = alihServer(b, dalam + 1);
    if (a2 !== a || b2 !== b) return a2 + ': ' + b2;
  }
  return s;
}

export function tjs(s) {
  if (!server || typeof s !== 'string' || !s) return s;
  let h = hasilServer.get(s);
  if (h === undefined) {
    if (hasilServer.size > 400) hasilServer.clear();
    hasilServer.set(s, h = alihServer(s, 0));
  }
  return h;
}

// ---- zona waktu tampilan ----

// Jam di panel mengikuti perangkat yang membukanya, kecuali diminta mengikuti jam STB. Zona STB baru diketahui
// setelah panel menjawab, jadi nilainya diisi lewat aturZonaSTB.
export const zonaPerangkat = Intl.DateTimeFormat().resolvedOptions().timeZone || '';
let ikutSTB = ingat('zona') === 'stb', zonaSTB = '';
export const ikutZonaSTB = () => ikutSTB;
export function aturIkutZonaSTB(v) {
  ikutSTB = !!v;
  simpan('zona', ikutSTB ? 'stb' : '');
}
export function aturZonaSTB(z) {
  zonaSTB = '';
  if (!z) return;
  try {
    new Intl.DateTimeFormat('id-ID', { timeZone: z });
    zonaSTB = z;
  } catch { /* nama yang tidak dikenal browser: ikuti perangkat */ }
}
// zonaTampil memberi nama zona untuk Intl. Kosong (undefined) berarti zona perangkat.
export const zonaTampil = () => (ikutSTB && zonaSTB) || undefined;
