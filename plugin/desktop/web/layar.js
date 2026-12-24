// Beranda layar HDMI: meja berikon, menu Mulai, taskbar, dan jendela, dengan pintasan keyboard seperti desktop biasa.
// Aplikasi dibuka sebagai jendela (iframe) di halaman ini, karena layar hanya menjalankan satu browser.
// Tanpa animasi; yang berjalan hanya satu pengatur waktu per menit.
const el = (id) => document.getElementById(id);
const dua = (n) => String(n).padStart(2, '0');
const px = (n) => `${Math.round(n)}px`;
const hari = ['Minggu', 'Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat', 'Sabtu'];
const bulan = ['Januari', 'Februari', 'Maret', 'April', 'Mei', 'Juni', 'Juli', 'Agustus', 'September', 'Oktober', 'November', 'Desember'];

// Tiap jendela adalah satu halaman yang tetap hidup, jadi jumlahnya dibatasi supaya RAM STB tidak habis.
const MAKS_JENDELA = 4;

function buat(tag, kelas, teks) {
  const e = document.createElement(tag);
  if (kelas) e.className = kelas;
  if (teks != null) e.textContent = teks;
  if (tag === 'button') e.type = 'button';
  return e;
}

// warna dipilih dari nama, jadi ikon yang sama selalu berwarna sama.
const warna = (s) => 'w' + [...s].reduce((n, c) => (n * 31 + c.codePointAt(0)) % 6, 0);

// lambang: gambar panel untuk panel ini sendiri, huruf pertama berwarna untuk aplikasi lain.
function lambang(x) {
  if (x.alamat !== location.origin + '/') return buat('span', 'kotak ' + warna(x.nama), [...x.nama.trim()][0]?.toUpperCase() || '?');
  const g = buat('img', 'kotak');
  g.src = '/ikon.svg';
  g.alt = '';
  return g;
}

function jam() {
  const t = new Date();
  el('jam').textContent = `${dua(t.getHours())}.${dua(t.getMinutes())}`;
  el('tanggal').textContent = `${dua(t.getDate())}/${dua(t.getMonth() + 1)}/${t.getFullYear()}`;
  el('baki').title = `${hari[t.getDay()]}, ${t.getDate()} ${bulan[t.getMonth()]} ${t.getFullYear()}`;
}

let jedaKabar = 0;
function kabari(teks) {
  clearTimeout(jedaKabar);
  el('kabar').textContent = teks || '';
  el('kabar').hidden = !teks;
  if (teks) jedaKabar = setTimeout(kabari, 6000);
}

async function salin(teks) {
  try {
    await navigator.clipboard.writeText(teks);
    kabari(`Alamat disalin: ${teks}`);
  } catch {
    kabari('Alamat tidak bisa disalin di browser ini.');
  }
}

// tetangga mencari unsur terdekat ke arah tombol panah, supaya ikon dan menu bisa dijelajahi dengan keyboard.
function tetangga(daftar, dari, k) {
  const tengah = (e) => { const r = e.getBoundingClientRect(); return [r.left + r.width / 2, r.top + r.height / 2]; };
  const [x, y] = tengah(dari), datar = k === 'ArrowLeft' || k === 'ArrowRight', maju = k === 'ArrowRight' || k === 'ArrowDown';
  let hasil = null, terdekat = Infinity;
  for (const e of daftar) {
    if (e === dari) continue;
    const [a, b] = tengah(e), utama = (datar ? a - x : b - y) * (maju ? 1 : -1), nilai = utama + 3 * Math.abs(datar ? b - y : a - x);
    if (utama >= 4 && nilai < terdekat) [hasil, terdekat] = [e, nilai];
  }
  return hasil;
}

// ---- jendela ----

const jendela = new Map(); // alamat -> jendela yang terbuka, urut seperti di taskbar
let kini = null, puncak = 1, urut = 0;

// urutan: jendela dari yang paling baru dipakai.
const urutan = () => [...jendela.values()].sort((a, b) => b.kotak.style.zIndex - a.kotak.style.zIndex);

function tandai() {
  for (const j of jendela.values()) {
    const aktif = j === kini && !j.kotak.hidden;
    j.kotak.classList.toggle('aktif', aktif);
    j.tugas.setAttribute('aria-pressed', String(aktif));
  }
}

function tampil(j) {
  j.kotak.hidden = false;
  j.kotak.style.zIndex = ++puncak;
  kini = j;
  tandai();
}

// Setelah satu jendela pergi, jendela di bawahnya yang menjadi aktif.
function gantiAktif(j) {
  if (kini === j) kini = urutan().find((x) => x !== j && !x.kotak.hidden) || null;
  tandai();
}

function kecilkan(j) {
  j.kotak.hidden = true;
  gantiAktif(j);
}

function tutup(j) {
  j.kotak.remove();
  j.tugas.parentNode.remove();
  jendela.delete(j.alamat);
  gantiAktif(j);
}

// letak: 'penuh', 'kiri', 'kanan', atau '' untuk jendela lepas yang bisa digeser dan diubah ukurannya.
function letak(j, mana) {
  if (!mana && !j.kotak.style.width) {
    const n = urut++ % 5; // jendela berikutnya sedikit bergeser, supaya tidak saling menutupi persis
    Object.assign(j.kotak.style, { left: `${10 + 3 * n}%`, top: `${6 + 4 * n}%`, width: '64%', height: '72%' });
  }
  j.kotak.dataset.letak = mana;
  j.besar.title = mana === 'penuh' ? 'Pulihkan ukuran' : 'Layar penuh';
  j.besar.setAttribute('aria-label', j.besar.title);
}

const gantiPenuh = (j) => letak(j, j.kotak.dataset.letak === 'penuh' ? '' : 'penuh');
const klikTugas = (j) => (j === kini && !j.kotak.hidden ? kecilkan(j) : tampil(j));

// tampilkanMeja mengecilkan semua jendela. Dipanggil lagi, jendela yang tadi terlihat dikembalikan.
let tadi = [];
function tampilkanMeja() {
  const terlihat = urutan().filter((j) => !j.kotak.hidden);
  if (terlihat.length) {
    tadi = terlihat;
    terlihat.forEach(kecilkan);
    return;
  }
  tadi.filter((j) => jendela.get(j.alamat) === j).reverse().forEach(tampil);
  tadi = [];
}

// geser memindahkan jendela dengan menyeret batang judulnya. Penunjuk ditangkap batang, jadi tidak lepas saat melewati isi jendela.
// Dilepas di tepi atas layar jendela menjadi penuh, di tepi kiri atau kanan menempel separuh layar.
function geser(j, e) {
  tampil(j);
  if (e.button !== 0 || e.target.closest('button')) return;
  const m = el('meja').getBoundingClientRect(), jepit = (n, bawah, atas) => Math.min(Math.max(n, bawah), atas);
  let k = j.kotak.getBoundingClientRect(), dx = e.clientX - k.left, dy = e.clientY - k.top, jalan = false, tuju = '';
  const awal = [e.clientX, e.clientY];
  const pindah = (e) => {
    if (!jalan) {
      if (Math.abs(e.clientX - awal[0]) + Math.abs(e.clientY - awal[1]) < 8) return;
      jalan = true;
      if (j.kotak.dataset.letak) { // jendela yang penuh atau menempel dilepas dulu, dengan batang judul tetap di bawah penunjuk
        const bagian = dx / k.width;
        letak(j, '');
        k = j.kotak.getBoundingClientRect();
        dx = bagian * k.width;
      }
    }
    j.kotak.style.left = px(jepit(e.clientX - dx - m.left, 80 - k.width, m.width - 80));
    j.kotak.style.top = px(jepit(e.clientY - dy - m.top, 0, m.height - 40));
    tuju = e.clientY <= m.top + 4 ? 'penuh' : e.clientX <= m.left + 4 ? 'kiri' : e.clientX >= m.right - 5 ? 'kanan' : '';
    el('bayang').dataset.letak = tuju;
    el('bayang').hidden = !tuju;
  };
  const lepas = () => {
    j.batang.removeEventListener('pointermove', pindah);
    j.batang.removeEventListener('pointerup', lepas);
    j.batang.removeEventListener('pointercancel', lepas);
    el('bayang').hidden = true;
    if (tuju) letak(j, tuju);
  };
  j.batang.setPointerCapture(e.pointerId);
  j.batang.addEventListener('pointermove', pindah);
  j.batang.addEventListener('pointerup', lepas);
  j.batang.addEventListener('pointercancel', lepas);
}

// berdampingan menaruh dua jendela yang terakhir dipakai di kiri dan kanan.
function berdampingan() {
  const [a, b] = urutan().filter((j) => !j.kotak.hidden);
  if (!b) return kabari('Buka dua jendela dulu, baru bisa ditaruh berdampingan.');
  letak(b, 'kanan');
  letak(a, 'kiri');
}

// muatUlang memuat lagi isi satu jendela, misalnya setelah aplikasinya dipasang ulang.
function muatUlang(j) {
  try {
    j.bingkai.contentWindow.location.reload();
  } catch { // aplikasi di alamat lain tidak bisa disuruh dari sini, jadi alamatnya dibuka lagi
    j.bingkai.src = j.alamat;
  }
}

const tutupSemua = () => [...jendela.values()].forEach(tutup);

const menuJendela = (j) => [
  j.kotak.dataset.letak === 'penuh' ? ['Pulihkan ukuran', () => letak(j, ''), 'Super+↓'] : ['Layar penuh', () => letak(j, 'penuh'), 'Super+↑'],
  ['Kecilkan', () => kecilkan(j)],
  ['Tempel ke kiri', () => letak(j, 'kiri'), 'Super+←'],
  ['Tempel ke kanan', () => letak(j, 'kanan'), 'Super+→'],
  null,
  ['Muat ulang', () => muatUlang(j)],
  ['Buka tanpa jendela', () => { location.href = j.alamat; }],
  ['Salin alamat', () => salin(j.alamat)],
  null,
  ['Tutup', () => tutup(j), 'Alt+F4'],
];

function buka(x) {
  tutupMulai();
  kabari('');
  let j = jendela.get(x.alamat);
  if (!j) {
    if (jendela.size >= MAKS_JENDELA) {
      kabari(`Paling banyak ${MAKS_JENDELA} jendela, supaya RAM STB cukup. Tutup satu jendela dulu.`);
      return;
    }
    j = { alamat: x.alamat, kotak: buat('section', 'jendela'), batang: buat('div', 'batang'), bingkai: buat('iframe'), tugas: buat('button') };
    const tb = (kelas, label, f) => {
      const b = buat('button', kelas);
      b.title = label;
      b.setAttribute('aria-label', label);
      b.addEventListener('click', f);
      return b;
    };
    j.besar = tb('t-besar', '', () => gantiPenuh(j));
    j.batang.append(lambang(x), buat('span', 'judul', x.nama), tb('t-kecil', 'Kecilkan', () => kecilkan(j)), j.besar, tb('t-tutup', 'Tutup', () => tutup(j)));
    j.batang.addEventListener('pointerdown', (e) => geser(j, e));
    j.batang.addEventListener('dblclick', (e) => { if (!e.target.closest('button')) gantiPenuh(j); });
    j.batang.addEventListener('contextmenu', (e) => menuKonteks(e, menuJendela(j)));
    j.kotak.setAttribute('aria-label', x.nama);
    j.bingkai.title = x.nama;
    j.bingkai.src = x.alamat;
    // Tombol yang ditekan di dalam panel (alamatnya sama) ikut didengar. Aplikasi di alamat lain tidak bisa didengar dari sini.
    j.bingkai.addEventListener('load', () => {
      try {
        j.bingkai.contentWindow.addEventListener('keydown', tekan);
        j.bingkai.contentWindow.addEventListener('keyup', angkat);
      } catch { /* aplikasi di alamat lain */ }
    });
    j.kotak.append(j.batang, j.bingkai);
    letak(j, 'penuh');
    el('jendela').append(j.kotak);
    j.tugas.append(lambang(x), buat('span', 'judul', x.nama));
    j.tugas.title = x.nama;
    j.tugas.addEventListener('click', () => klikTugas(j));
    j.tugas.addEventListener('auxclick', (e) => { if (e.button === 1) tutup(j); });
    j.tugas.addEventListener('contextmenu', (e) => menuKonteks(e, menuJendela(j)));
    const li = buat('li');
    li.append(j.tugas);
    el('tugas').append(li);
    jendela.set(x.alamat, j);
  }
  tampil(j);
  j.bingkai.focus();
}

// ---- menu klik kanan ----

function tutupKonteks() { el('konteks').hidden = true; }

// menuKonteks menampilkan butir [teks, fungsi, pintasan] di tempat klik kanan, atau di unsurnya kalau dibuka dari keyboard.
// Butir kosong (null) menjadi garis pemisah.
function menuKonteks(e, butir) {
  e.preventDefault();
  tutupMulai();
  const k = el('konteks');
  k.replaceChildren(...butir.map((x) => {
    if (!x) return buat('li', 'garis');
    const [teks, f, pintasan] = x, li = buat('li'), b = buat('button', '', teks);
    b.setAttribute('role', 'menuitem');
    if (pintasan) b.append(buat('kbd', '', pintasan));
    b.addEventListener('click', () => { tutupKonteks(); f(); });
    li.append(b);
    return li;
  }));
  k.hidden = false;
  const r = k.getBoundingClientRect(), t = e.target.getBoundingClientRect(), dariKeyboard = !e.clientX && !e.clientY;
  k.style.left = px(Math.max(0, Math.min(dariKeyboard ? t.left + 8 : e.clientX, innerWidth - r.width)));
  k.style.top = px(Math.max(0, Math.min(dariKeyboard ? t.bottom : e.clientY, innerHeight - r.height)));
  k.querySelector('button').focus();
}

el('konteks').addEventListener('keydown', (e) => {
  if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
  const daftar = [...el('konteks').querySelectorAll('button')];
  daftar[(daftar.indexOf(document.activeElement) + (e.key === 'ArrowDown' ? 1 : -1) + daftar.length) % daftar.length].focus();
  e.preventDefault();
});

el('latar').addEventListener('contextmenu', (e) => {
  if (e.target.closest('#ikon button')) return;
  menuKonteks(e, [
    // Dua yang pertama di daftar selalu panel dan pengelola berkas, kalau ada.
    ...apl.filter((x) => x.alamat.startsWith(location.origin + '/')).map((x) => ['Buka ' + x.nama, () => buka(x)]),
    null,
    ['Segarkan', ikon, 'F5'],
    ...menuMeja(),
    null,
    ['Pintasan keyboard', bukaBantuan, 'F1'],
  ]);
});

const menuMeja = () => [
  ['Tampilkan meja', tampilkanMeja, 'Super+D'],
  ['Jendela berdampingan', berdampingan],
  ['Tutup semua jendela', tutupSemua],
];

// Klik kanan di bagian taskbar yang kosong dan di jam.
el('dok').addEventListener('contextmenu', (e) => {
  if (e.target.closest('#tugas button, #tombol-mulai')) return;
  menuKonteks(e, [...menuMeja(), null, ['Pintasan keyboard', bukaBantuan, 'F1']]);
});
el('tombol-mulai').addEventListener('contextmenu', (e) => menuKonteks(e, [
  ['Buka menu Mulai', bukaMulai, 'Super'],
  ...menuMeja(),
]));

// Di tempat lain, klik kanan tidak membuka menu bawaan browser. Kolom teks tetap memakai menunya sendiri.
document.addEventListener('contextmenu', (e) => { if (!e.target.closest('input')) e.preventDefault(); });

// ---- pindah jendela (Alt+Tab) ----

let calon = null; // daftar jendela selama Alt ditahan

function pindah(mundur) {
  if (!calon) {
    const d = urutan();
    if (!d.length) return;
    calon = { d, i: kini && !kini.kotak.hidden ? 0 : -1 };
  }
  const n = calon.d.length;
  calon.i = (calon.i + (mundur ? -1 : 1) + n) % n;
  el('pindah').replaceChildren(...calon.d.map((j, i) => {
    const li = buat('li', i === calon.i ? 'pilih' : '');
    li.append(...[...j.tugas.childNodes].map((x) => x.cloneNode(true)));
    return li;
  }));
  el('pindah').hidden = false;
}

function selesaiPindah(pakai) {
  if (!calon) return;
  const j = calon.d[calon.i];
  calon = null;
  el('pindah').hidden = true;
  if (pakai && jendela.get(j.alamat) === j) tampil(j);
}

// ---- menu Mulai ----

let apl = [];

function saring() {
  const q = el('cari').value.trim().toLowerCase();
  const cocok = apl.filter((x) => x.nama.toLowerCase().includes(q));
  el('menu').replaceChildren(...cocok.map((x) => {
    const li = buat('li'), b = buat('button');
    b.append(lambang(x), buat('span', 'judul', x.nama));
    b.addEventListener('click', () => buka(x));
    b.addEventListener('contextmenu', (e) => menuKonteks(e, menuIkon(x)));
    li.append(b);
    return li;
  }));
  el('kosong').hidden = cocok.length > 0;
  return cocok;
}

function bukaMulai() {
  tutupKonteks();
  el('cari').value = '';
  saring();
  el('mulai').hidden = false;
  el('tombol-mulai').setAttribute('aria-expanded', 'true');
  el('cari').focus();
}

function tutupMulai() {
  el('mulai').hidden = true;
  el('tombol-mulai').setAttribute('aria-expanded', 'false');
}

const gantiMulai = () => (el('mulai').hidden ? bukaMulai() : tutupMulai());

function bukaBantuan() {
  tutupMulai();
  if (!el('bantuan').open) el('bantuan').showModal();
}

el('tombol-mulai').addEventListener('click', gantiMulai);
el('tombol-meja').addEventListener('click', tampilkanMeja);
el('tombol-pintasan').addEventListener('click', bukaBantuan);
el('tutup-bantuan').addEventListener('click', () => el('bantuan').close());
el('cari').addEventListener('input', saring);
el('mulai').addEventListener('keydown', (e) => {
  const diCari = e.target === el('cari');
  if (e.key === 'Enter' && diCari) {
    const [x] = saring();
    if (x) buka(x);
    return;
  }
  // Di kolom cari, panah kiri dan kanan tetap menggerakkan kursor teks.
  if (!e.key.startsWith('Arrow') || diCari && e.key !== 'ArrowDown') return;
  tetangga([el('cari'), ...el('mulai').querySelectorAll('button')], e.target, e.key)?.focus();
  e.preventDefault();
});

// ---- pintasan keyboard ----

// Tombol Super (logo) membuka menu Mulai kalau ditekan sendirian, seperti di desktop biasa.
let superSaja = false;

function tekan(e) {
  const k = e.key;
  superSaja = k === 'Meta';
  if (k === 'Escape' && e.ctrlKey) return gantiMulai();
  if (k === 'Escape') {
    selesaiPindah(false);
    tutupKonteks();
    tutupMulai();
    return;
  }
  const hanyaDi = (f) => { e.preventDefault(); f(); };
  if (e.altKey && k === 'Tab') return hanyaDi(() => pindah(e.shiftKey));
  if (e.altKey && k === 'F4') return hanyaDi(() => kini && tutup(kini));
  if (k === 'F1') return hanyaDi(bukaBantuan);
  // F5 di meja hanya menyegarkan daftar. Memuat ulang halaman ini akan menutup semua jendela.
  if (e.view === window && (k === 'F5' || e.ctrlKey && k.toLowerCase() === 'r')) return hanyaDi(ikon);
  if (!e.metaKey || k === 'Meta') return;
  if (/^[1-9]$/.test(k)) return hanyaDi(() => { const j = [...jendela.values()][k - 1]; if (j) klikTugas(j); });
  const aksi = {
    d: tampilkanMeja,
    ArrowUp: () => kini && letak(kini, 'penuh'),
    ArrowDown: () => kini && (kini.kotak.dataset.letak ? letak(kini, '') : kecilkan(kini)),
    ArrowLeft: () => kini && letak(kini, 'kiri'),
    ArrowRight: () => kini && letak(kini, 'kanan'),
  }[k.length === 1 ? k.toLowerCase() : k];
  if (aksi) hanyaDi(aksi);
}

function angkat(e) {
  if (e.key === 'Alt') selesaiPindah(true);
  if (e.key === 'Meta' && superSaja) gantiMulai();
}

document.addEventListener('keydown', tekan);
document.addEventListener('keyup', angkat);
document.addEventListener('pointerdown', (e) => {
  if (!e.target.closest('#mulai, #tombol-mulai')) tutupMulai();
  if (!e.target.closest('#konteks')) tutupKonteks();
});

// Klik di dalam isi jendela tidak sampai ke halaman ini. Yang terlihat hanya fokus yang pindah ke bingkainya.
window.addEventListener('blur', () => setTimeout(() => {
  const k = document.activeElement?.closest?.('.jendela');
  if (!k) return;
  tutupMulai();
  tutupKonteks();
  const j = [...jendela.values()].find((j) => j.kotak === k);
  if (j && j !== kini) tampil(j);
}, 0));

// ---- ikon di meja ----

const menuIkon = (x) => [
  ['Buka', () => buka(x), 'Enter'],
  ['Buka tanpa jendela', () => { location.href = x.alamat; }],
  ['Salin alamat', () => salin(x.alamat), 'Ctrl+C'],
];

el('ikon').addEventListener('keydown', (e) => {
  const b = e.target.closest('button');
  if (!b || e.metaKey || e.altKey) return;
  if (e.ctrlKey && e.key.toLowerCase() === 'c') return salin(b.dataset.alamat);
  if (!e.key.startsWith('Arrow')) return;
  tetangga(el('ikon').querySelectorAll('button'), b, e.key)?.focus();
  e.preventDefault();
});

let lama = '';
async function ikon() {
  try {
    const r = await fetch('/layar.json', { cache: 'no-store' });
    if (!r.ok) throw new Error((await r.json()).galat || 'daftar aplikasi tidak bisa diambil');
    const d = await r.json(), baru = JSON.stringify(d);
    if (baru === lama) return; // tidak ada yang berubah, layar tidak digambar ulang
    lama = baru;
    apl = d.aplikasi;
    el('nama').textContent = d.host || '';
    el('ikon').replaceChildren(...apl.map((x) => {
      const li = buat('li'), b = buat('button');
      b.dataset.alamat = x.alamat;
      b.append(lambang(x), buat('span', 'judul', x.nama));
      // Seperti di desktop biasa: klik memilih, klik dua kali atau Enter membuka.
      b.addEventListener('click', (e) => (e.detail ? b.focus() : buka(x)));
      b.addEventListener('dblclick', () => buka(x));
      b.addEventListener('contextmenu', (e) => { b.focus(); menuKonteks(e, menuIkon(x)); });
      li.append(b);
      return li;
    }));
    if (!el('mulai').hidden) saring();
  } catch (e) {
    kabari(e.message);
  }
}

function tiapMenit() {
  jam();
  ikon();
  setTimeout(tiapMenit, 60000 - (Date.now() % 60000) + 50);
}
tiapMenit();
