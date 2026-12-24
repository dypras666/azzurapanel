// Potongan tampilan yang dipakai lebih dari satu halaman.
import { bahasa, daftarBahasa, gantiBahasa, tj, tjs } from './bahasa.js';
import { angka, h, ikon, pecahWaktu, persen, tombol, ukuran } from './dom.js';
import { info, kolom } from './inti.js';

export const en = encodeURIComponent;
export const coba = (j) => j.catch((e) => { if (e.status === 401 || e.status === 0) throw e; return { gagal: e.message }; });
// Sidik image (sha256) tidak ditampilkan kalau tag-nya ada, dan dipendekkan kalau hanya sidik yang ada.
export const imagePendek = (s) => s.replace(/^docker\.io\/(library\/)?/, '').replace(/^localhost\//, '').replace(/(:[^@/]+)@sha256:[0-9a-f]{64}$/, '$1').replace(/@sha256:([0-9a-f]{12})[0-9a-f]{52}$/, '@$1');
export const kepala = (judul, aksi, ket) => h('div.kepala', null, h('h1', null, judul), aksi && h('div.aksi', null, aksi), ket && h('p', null, ket));
export const kosong = (judul, ket, aksi) => h('div.kotak.kosong', null, h('p', null, h('strong', null, judul), ket), aksi);
// pilahan adalah deretan tab untuk halaman yang satu keluarga, misalnya Container dan Image.
export const pilahan = (nama, daftar, di) => h('div.pilahan', null, h('div.pilah', { role: 'navigation', 'aria-label': nama }, daftar.map(([k, t]) => h('a', { href: '#/' + k, 'aria-current': k === di && 'page' }, t))));
export const status = (kelas, teks) => h('span.status.' + kelas, null, teks);
// pemilihBahasa dipasang di halaman masuk dan panduan. Nama tiap bahasa ditulis dalam bahasanya sendiri, dan labelnya
// dua bahasa, supaya tetap ketemu oleh orang yang tidak bisa membaca bahasa yang sedang tampil.
export const pemilihBahasa = (sifat) => h('select', { 'aria-label': 'Bahasa / Language', onchange: (e) => gantiBahasa(e.currentTarget.value), ...sifat }, daftarBahasa.map(([k, n]) => h('option', { value: k, selected: k === bahasa }, n)));

// hidup menjawab apakah satu bagian panel sedang menyala. Yang bukan bagian panel selalu dianggap menyala.
const bagianPanel = ['aplikasi', 'database', 'container', 'domain', 'terminal', 'optimasi', 'firewall', 'waf', 'pembaruan'];
export const hidup = (id) => !info.modul || !bagianPanel.includes(id) || info.modul.includes(id);
// terpasang menjawab apakah plugin jenis halaman dengan kunci itu sedang aktif.
export const terpasang = (kunci) => (info.halaman || []).includes(kunci);

// saklar adalah tombol nyala-mati. Keadaannya ada di aria-checked, jadi ikut berubah saat halaman ditambal.
// Tanpa aksi, saklar membalik dirinya sendiri lalu mengirim kejadian change, untuk dipakai di formulir.
export const menyala = (el) => el.getAttribute('aria-checked') === 'true';
export function saklar(nyala, label, aksi, sifat) {
  return h('button.saklar', { type: 'button', role: 'switch', 'aria-checked': String(!!nyala), 'aria-label': label, ...sifat, onclick: aksi || ((e) => {
    e.currentTarget.setAttribute('aria-checked', String(!menyala(e.currentTarget)));
    e.currentTarget.dispatchEvent(new Event('change', { bubbles: true }));
  }) });
}

// barisSaklar adalah satu pilihan nyala-mati dengan penjelasannya.
export const barisSaklar = (judul, ket, nyala, aksi, sifat) => h('div.baris-saklar', null, h('div', null, h('strong', null, judul), ket && h('p', null, ket)), saklar(nyala, judul, aksi, sifat));

// menuBawah berisi paling banyak lima, jadi tempat bagian yang mati dipakai halaman lain.
export const menuBawah = () => ['ringkasan', ...['aplikasi', 'database', 'container', 'domain', 'plugin', 'layanan'].filter(hidup).slice(0, 3), 'lainnya'];

// Waktu di log dipendekkan supaya terbaca di HP: jam saja untuk hari ini, tanggal dan jam untuk hari lain.
export function kotakLog(isi, nama) {
  const kini = pecahWaktu(Date.now()), hariIni = `${kini.year}-${kini.month}-${kini.day}`;
  const rapi = (isi || '').replace(/^(\d{4}-(\d\d)-(\d\d))T(\d\d:\d\d:\d\d)(\S*)/gm, (_, t, b, h2, j, sisa) => {
    // Waktu yang menyebut zonanya dihitung ke zona tampilan. Yang tidak menyebutnya ditulis apa adanya.
    const geser = sisa.match(/^(?:[.,]\d+)?(Z|[+-]\d\d):?(\d\d)?$/), w = geser && new Date(`${t}T${j}${geser[1]}${geser[2] ? ':' + geser[2] : ''}`);
    if (w && !Number.isNaN(w.getTime())) {
      const p = pecahWaktu(w);
      [t, b, h2, j] = [`${p.year}-${p.month}-${p.day}`, p.month, p.day, `${p.hour}:${p.minute}:${p.second}`];
    }
    return t === hariIni ? j : `${h2}/${b} ${j}`;
  });
  return h('pre.log', { tabindex: '0', 'aria-label': nama }, rapi || tj('Belum ada catatan.'));
}

// Alamat STB yang dipakai perangkat lain di rumah. Lewat alamat publik hanya panelnya yang terbuka, jadi port lain memakai IP rumahnya.
export const alamatDB = () => (info.demo || info.dari_internet || ['localhost', '127.0.0.1'].includes(location.hostname) ? info.ip || info.host : location.hostname);

export const bukaPort = (n) => h('a.port', { href: `http://${alamatDB()}:${n}`, target: '_blank', rel: 'noopener', title: tj`Buka port ${n} di tab baru` }, tj('port ') + n, ikon('luar'));
export function tautanPort(p) {
  const m = p.match(/^(\d+):\d+\/tcp$/);
  return m ? bukaPort(m[1]) : h('span', null, tj('port ') + p.split(':')[0] + '/udp');
}

// pegangan adalah tombol kecil untuk menyeret satu baris di dalam wadah yang sudah diberi urutSeret.
export const pegangan = () => h('button.bulat.pegang', { type: 'button', title: tj('Seret untuk mengurutkan'), 'aria-label': tj('Seret untuk mengurutkan, atau tekan panah atas dan bawah') }, ikon('pegang'));

// urutSeret membuat anak-anak wadah bisa diurutkan dengan menyeret pegangannya, dengan tetikus, jari, atau tombol
// panah atas dan bawah. Semua pendengarnya ada di wadah itu sendiri, jadi ikut hilang bersama wadahnya.
export function urutSeret(wadah, ubah = () => {}) {
  let el = null, pegang = 0;
  const baris = (t) => { const p = t.closest?.('.pegang'); return p && [...wadah.children].find((c) => c.contains(p)); };
  const tengah = (x) => { const r = x.getBoundingClientRect(); return r.top + r.height / 2; };
  const lepas = () => {
    if (!el) return;
    el.classList.remove('diseret');
    el.style.transform = '';
    el = null;
    ubah();
  };
  wadah.addEventListener('pointerdown', (e) => {
    if (el || e.button > 0 || !(el = baris(e.target) || null)) return;
    e.preventDefault();
    pegang = e.clientY - el.getBoundingClientRect().top;
    el.classList.add('diseret');
    try { wadah.setPointerCapture(e.pointerId); } catch { /* penunjuknya sudah lepas */ }
  });
  wadah.addEventListener('pointermove', (e) => {
    if (!el) return;
    el.style.transform = '';
    const pusat = e.clientY - pegang + el.getBoundingClientRect().height / 2, atas = el.previousElementSibling, bawah = el.nextElementSibling;
    if (atas && pusat < tengah(atas)) atas.before(el);
    else if (bawah && pusat > tengah(bawah)) bawah.after(el);
    el.style.transform = `translateY(${e.clientY - pegang - el.getBoundingClientRect().top}px)`;
  });
  wadah.addEventListener('pointerup', lepas);
  wadah.addEventListener('pointercancel', lepas);
  wadah.addEventListener('keydown', (e) => {
    const arah = { ArrowUp: -1, ArrowDown: 1 }[e.key], b = arah && baris(e.target);
    if (!b) return;
    e.preventDefault();
    if (arah < 0) b.previousElementSibling?.before(b); else b.nextElementSibling?.after(b);
    b.querySelector('.pegang').focus();
    ubah();
  });
}

// barisGanda membuat isian yang bisa ditambah, misalnya beberapa port atau variabel. Dengan opsi.urut barisnya bisa diseret.
export function barisGanda(judul, bantu, [ketA, contohA], [ketB, contohB], pemisah, opsi = {}) {
  const isi = h('div');
  const baris = (a = '', b = '', ro = false) => {
    const el = h('div.baris-ganda' + (opsi.urut ? '.urut' : ''), null, opsi.urut && pegangan(), kolom({ nilai: a, placeholder: contohA, 'aria-label': ketA, inputmode: opsi.angka && 'numeric' }), h('span', { 'aria-hidden': 'true' }, pemisah),
      kolom({ nilai: b, placeholder: contohB, 'aria-label': ketB, inputmode: opsi.angka && 'numeric' }), h('button.bulat', { type: 'button', 'aria-label': tj('Hapus baris'), onclick: () => el.remove() }, ikon('tutup')));
    el.ro = ro;
    isi.append(el);
    return el;
  };
  if (opsi.urut) urutSeret(isi);
  return {
    el: h('fieldset.ruang', null, h('legend', null, judul), isi, h('div', null, tombol(tj('Tambah'), () => baris().querySelector('input').focus(), { ikon: 'tambah', jenis: 'ringkas' })), h('p.bantu', null, bantu)),
    atur: (l = []) => { isi.replaceChildren(); l.forEach((x) => baris(...x)); },
    nilai: () => [...isi.children].map((el) => { const [a, b] = el.querySelectorAll('input'); return [a.value.trim(), b.value.trim(), el.ro]; }).filter(([a, b]) => a || b),
  };
}

// kirimBerkas mengunggah satu berkas sambil melaporkan kemajuannya dalam persen.
export function kirimBerkas(berkas, jalur, maju) {
  return new Promise((ok, gagal) => {
    const x = new XMLHttpRequest();
    x.open('POST', '/api/v1/' + jalur);
    x.setRequestHeader('X-Azzura', '1');
    x.setRequestHeader('Content-Type', 'application/octet-stream');
    x.upload.onprogress = (e) => e.lengthComputable && maju(e.loaded / e.total * 100);
    x.onload = () => {
      let r = {};
      try { r = JSON.parse(x.responseText); } catch { /* dijelaskan lewat kode status */ }
      if (x.status < 300) ok(r); else gagal(new Error(tjs(r.galat) || tj`Unggahan gagal (kode ${x.status}).`));
    };
    x.onerror = () => gagal(new Error(tj('Unggahan terputus. Periksa sambungan ke STB.')));
    x.send(berkas);
  });
}

export function gambarSTB(tingkat = '') {
  return h('svg.stb', { viewBox: '0 0 132 62', 'aria-hidden': 'true' },
    h('path.stb-atas', { d: 'M22 6h88l14 16H8z' }), h('rect.stb-depan', { x: 6, y: 21, width: 120, height: 28, rx: 5 }),
    h('path.stb-ombak', { d: 'M52 35.500c4.700-4.600 9.300-4.600 14 0s9.300 4.600 14 0' }),
    h('circle.led-cahaya' + (tingkat && '.' + tingkat), { cx: 21, cy: 35, r: 7 }), h('circle.led' + (tingkat && '.' + tingkat), { cx: 21, cy: 35, r: 3.2 }),
    h('path.stb-kaki', { d: 'M18 49h14v4H18zM100 49h14v4h-14z' }));
}

// ---- pemakaian container dan aplikasi ----

export const pakaiRAM = (c) => ukuran(c.memori) + (c.memori_maks ? ' / ' + ukuran(c.memori_maks) : '');

// bagianPakai adalah bagian Pemakaian di rincian container dan aplikasi. tanpaJaringan menjelaskan kenapa jaringannya tidak terhitung.
export function bagianPakai(c, tanpaJaringan) {
  const ram = c.memori_maks ? c.memori / c.memori_maks * 100 : 0, penuh = ram >= 95 ? 'bahaya' : ram >= 85 ? 'awas' : '';
  const satu = (nama, nilai, ket, isi, tingkat = '') => h('div.meter' + (tingkat && '.' + tingkat), { kunci: nama }, h('dt', null, nama), h('dd', null, h('div.nilai', null, nilai),
    isi != null && h('div.batang', { 'aria-hidden': 'true' }, h('i', { gaya: { width: Math.max(1.5, Math.min(100, isi)) + '%' } })), h('div.ket', null, tingkat && ikon('awas'), h('span', null, ket))));
  return h('section.bagian', { kunci: 'pakai' }, h('div.judul', null, h('h3', null, tj('Pemakaian'))),
    h('dl.kotak.meter-kisi.dua', null,
      satu(tj('RAM'), ukuran(c.memori), c.memori_maks ? tj`${persen(ram)} dari batas ${ukuran(c.memori_maks)}` : tj('tanpa batas'), c.memori_maks ? ram : null, penuh),
      satu(tj('CPU'), persen(c.cpu_persen), tj`dari seluruh inti, ${angka(c.proses)} proses dan utas`, c.cpu_persen),
      c.disk_terhitung ? satu(tj('Disk'), ukuran(c.disk_baca + c.disk_tulis), tj`baca ${ukuran(c.disk_baca)}, tulis ${ukuran(c.disk_tulis)}`) : satu(tj('Disk'), '-', tj('terhitung setelah dimulai ulang')),
      c.jaringan_terhitung ? satu(tj('Jaringan'), ukuran(c.jaringan_masuk + c.jaringan_keluar), tj`masuk ${ukuran(c.jaringan_masuk)}, keluar ${ukuran(c.jaringan_keluar)}`) : satu(tj('Jaringan'), '-', tanpaJaringan)),
    h('p.kecil.redup', null, tj('Disk dan jaringan dihitung sejak terakhir dinyalakan.')));
}
