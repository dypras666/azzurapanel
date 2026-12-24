// Halaman Terminal: shell root STB. Tiap tab punya shell dan sambungan sendiri yang tetap hidup selama panel terbuka,
// jadi boleh ditinggal ke tab atau halaman lain. Isi layarnya dihitung di layarterm.js; di sini hanya digambar, dan ketikan dikirim ke STB.
import { tj, tjs } from './bahasa.js';
import { h, ikon, tombol } from './dom.js';
import { formulir, info, kabar, kolom, kolomSandi, kotakGalat, minta, ruang, tanya } from './inti.js';
import { BALIK, CORET, GARIS, kodeTombol, Layar, MIRING, REDUP, RGB, SAMAR, TEBAL } from './layarterm.js';

const MAKS_RIWAYAT = 2000, HURUF = [11, 12, 13, 14, 15, 16, 18, 20];
const DASAR = '\u00a0\u00a0'; // isi tetap kolom ketikan, supaya tombol hapus di papan ketik HP selalu terbaca
const sentuh = matchMedia('(pointer: coarse)');
let T = null;

// ---- menggambar ----

// warna memberi kelas untuk 16 warna dasar, dan warna langsung untuk sisanya.
function warna(el, sifat, w) {
  if (w < 0) return;
  if (w < 16) return void el.classList.add((sifat === 'color' ? 'tf' : 'tb') + w);
  let r, g, b;
  if (w >= RGB) [r, g, b] = [w >> 16 & 255, w >> 8 & 255, w & 255];
  else if (w >= 232) r = g = b = (w - 232) * 10 + 8;
  else [r, g, b] = [Math.floor((w - 16) / 36), Math.floor((w - 16) / 6) % 6, (w - 16) % 6].map((x) => (x ? x * 40 + 55 : 0));
  el.style.setProperty(sifat, `rgb(${r} ${g} ${b})`);
}

function potonganBaris(teks, g, kelas) {
  const polos = g.f === -1 && g.b === -1 && !g.s;
  if (polos && !kelas) return document.createTextNode(teks);
  const el = document.createElement('span');
  if (kelas) el.className = kelas;
  let { f, b } = g;
  if (g.s & TEBAL) { el.classList.add('t-tebal'); if (f >= 0 && f < 8) f += 8; }
  if (g.s & BALIK) { el.classList.add('t-balik'); [f, b] = [b, f]; }
  if (g.s & REDUP) el.classList.add('t-redup');
  if (g.s & MIRING) el.classList.add('t-miring');
  if (g.s & GARIS) el.classList.add('t-garis');
  if (g.s & CORET) el.classList.add('t-coret');
  if (g.s & SAMAR) el.classList.add('t-samar');
  warna(el, 'color', f);
  warna(el, 'background-color', b);
  el.append(teks);
  return el;
}

function gambarBaris(el, b, kursor = -1) {
  const out = [];
  let teks = '', g = null, akhir = b.h.length;
  while (akhir > kursor + 1 && b.h[akhir - 1] === ' ' && b.g[akhir - 1].b === -1 && !b.g[akhir - 1].s) akhir--; // ekor kosong tidak ikut tersalin
  const lepas = () => { if (teks) out.push(potonganBaris(teks, g)); teks = ''; };
  for (let x = 0; x < akhir; x++) {
    if (b.h[x] === '') continue;
    const lebar = b.h[x + 1] === '';
    if (x === kursor || lebar || b.g[x] !== g) lepas();
    g = b.g[x];
    if (x === kursor || lebar) out.push(potonganBaris(b.h[x], g, [x === kursor && 't-kursor', lebar && 't-lebar'].filter(Boolean).join(' ')));
    else teks += b.h[x];
  }
  lepas();
  if (!out.length) out.push('\u200b'); // baris kosong tetap setinggi baris lain
  el.replaceChildren(...out);
}

// ---- satu terminal ----

// buatTerminal membuat isi satu tab. induk memberi tahu deretan tabnya: judul, keluaran baru, sandi diterima, shell selesai.
function buatTerminal(induk) {
  const riwayat = h('div.t-riwayat'), kini = h('div.t-kini'), ukur = h('span.t-ukur', { 'aria-hidden': 'true' }, 'W'.repeat(100));
  const masuk = h('textarea.t-masuk', { 'aria-label': tj('Ketikan untuk terminal'), autocapitalize: 'none', autocomplete: 'off', autocorrect: 'off', spellcheck: 'false', rows: 1 });
  const kaca = h('div.t-layar', null, ukur, riwayat, kini, masuk), tutupan = h('div.t-tutupan', { hidden: true });
  let ws = null, keadaan = 'awal', L = null, sel = [8, 17], digambar = 0, kursorLama = -1, menempel = true, sapa = 0, jamUkuran = 0, tanda = { ctrl: false, alt: false };
  let dibuang = false, lama = DASAR, menyusun = false, pembaca = null;

  // ---- sambungan ----

  const kirimTeks = (t) => {
    if (ws?.readyState !== 1) return;
    const b = new TextEncoder().encode(t);
    for (let i = 0; i < b.length; i += 65536) ws.send(b.subarray(i, i + 65536));
  };
  const ketik = (t) => {
    if (!t) return;
    menempel = true;
    kaca.scrollTop = kaca.scrollHeight;
    kirimTeks(t);
  };
  const jagaTutup = (e) => e.preventDefault(); // Ctrl+W di browser menutup tab, jadi ditanyakan dulu
  const kata = (t) => induk.judul(t);

  function selesai(pesan, ket) {
    if (keadaan === 'selesai') return;
    keadaan = 'selesai';
    clearInterval(sapa);
    removeEventListener('beforeunload', jagaTutup);
    const s = ws;
    ws = null;
    s?.close();
    kata(tj('Terputus'));
    const lagi = tombol(tj('Buka terminal baru'), () => mulai(), { ikon: 'ulang', jenis: 'utama' });
    tutupan.replaceChildren(h('div.t-kartu', null, h('strong', null, pesan), ket && h('p', null, ket), lagi));
    tutupan.hidden = false;
    if (el.contains(document.activeElement)) lagi.focus();
  }

  function mintaSandi(duaLangkah) {
    keadaan = 'sandi';
    kata('');
    const sandi = kolomSandi({ name: 'sandi', autocomplete: 'current-password', required: true }), kode = kolom({ name: 'kode', inputmode: 'numeric', autocomplete: 'one-time-code', maxlength: 20, placeholder: tj('6 angka') });
    tutupan.replaceChildren(h('div.t-kartu', null, h('strong', null, tj('Ketik sandi panel dulu')), h('p', null, tj('Terminal memberi akses penuh ke STB. Sandinya ditanyakan lagi kalau kamu sudah masuk lebih dari 12 jam.')),
      formulir([h('input', { type: 'text', name: 'nama', autocomplete: 'username', value: 'admin', hidden: true }), ruang(tj('Sandi'), sandi), duaLangkah && ruang(tj('Kode verifikasi'), kode)], async () => {
        await minta('POST', 'terminal', { sandi: sandi.value, kode: kode.value.trim() });
        induk.diizinkan();
        await mulai();
      }, tj('Buka terminal'))));
    tutupan.hidden = false;
    if (!sentuh.matches) sandi.focus();
  }

  async function mulai() {
    if (dibuang) return;
    keadaan = 'menyambung';
    kata(tj('Menyambung'));
    let izin;
    try {
      izin = await minta('GET', 'terminal');
    } catch (e) {
      if (dibuang) return;
      keadaan = 'awal';
      if (e.status === 401) return;
      kata('');
      tutupan.replaceChildren(h('div.t-kartu', null, kotakGalat(e.message, mulai)));
      tutupan.hidden = false;
      return;
    }
    if (dibuang) return; // tabnya ditutup selagi menunggu
    if (!izin.boleh) return mintaSandi(izin.dua_langkah);
    tutupan.hidden = true;
    const [k, b] = muatnya();
    L = new Layar(k, b, { kirim: kirimTeks, judul: (t) => { if (keadaan === 'terbuka') kata(t); } });
    riwayat.replaceChildren();
    kini.replaceChildren();
    pembaca = new TextDecoder();
    menempel = true;
    jadwal();
    const s = ws = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/api/v1/terminal/sambung?kolom=${k}&baris=${b}`);
    let akhir = false, galat = '';
    s.binaryType = 'arraybuffer';
    s.onopen = () => {
      keadaan = 'terbuka';
      kata(info.host);
      addEventListener('beforeunload', jagaTutup);
      sapa = setInterval(() => s.readyState === 1 && s.send('{}'), 45000); // Cloudflare memutus sambungan yang diam 100 detik
      sesuaikan();
      if (!sentuh.matches) fokus();
    };
    s.onmessage = (e) => {
      if (typeof e.data !== 'string') {
        L.tulis(pembaca.decode(e.data, { stream: true }));
        induk.adaBaru();
        return jadwal();
      }
      const p = JSON.parse(e.data);
      akhir ||= p.akhir;
      galat ||= p.galat;
    };
    s.onclose = () => {
      if (ws !== s) return;
      if (galat) selesai(tj('Terminal tidak bisa dibuka'), tjs(galat));
      else if (akhir) { if (!induk.habis()) selesai(tj('Shell sudah ditutup')); }
      else selesai(tj('Sambungan terputus'), tj('Program yang berjalan di terminal ini ikut berhenti. Supaya tetap jalan walau terputus, jalankan di dalam tmux.'));
    };
  }

  // ---- gambar ----

  function jadwal() { digambar ||= requestAnimationFrame(gambar); }

  function gambar() {
    digambar = 0;
    if (!L) return;
    if (L.hapusLepas) { riwayat.replaceChildren(); L.hapusLepas = false; }
    if (L.lepas.length) {
      riwayat.append(...L.lepas.slice(-MAKS_RIWAYAT).map((b) => { const d = document.createElement('div'); gambarBaris(d, b); return d; }));
      L.lepas = [];
      for (let n = riwayat.childElementCount - MAKS_RIWAYAT; n > 0; n--) riwayat.firstChild.remove();
    }
    riwayat.hidden = !!L.lain;
    while (kini.childElementCount > L.baris) kini.lastChild.remove();
    while (kini.childElementCount < L.baris) kini.append(document.createElement('div'));
    const y = L.kursor ? L.y : -1;
    for (let i = 0; i < L.baris; i++) {
      const b = L.isi[i];
      if (!(L.semuaKotor || b.kotor || i === y || i === kursorLama)) continue;
      gambarBaris(kini.children[i], b, i === y ? L.x - (b.h[L.x] === '' ? 1 : 0) : -1);
      b.kotor = false;
    }
    kursorLama = y;
    L.semuaKotor = false;
    if (menempel) kaca.scrollTop = kaca.scrollHeight;
    if (!sentuh.matches) { // jendela pilihan huruf (IME) muncul di dekat kursor
      masuk.style.setProperty('left', L.x * sel[0] + 'px');
      masuk.style.setProperty('top', kini.offsetTop + L.y * sel[1] + 'px');
    }
  }

  function muatnya() {
    if (!kaca.clientWidth) return L ? [L.kolom, L.baris] : [80, 24]; // tabnya sedang tidak tampil, disesuaikan nanti
    const g = getComputedStyle(kaca), l = ukur.getBoundingClientRect().width / 100;
    if (l > 0) sel = [l, parseFloat(g.lineHeight)];
    const k = Math.floor((kaca.clientWidth - parseFloat(g.paddingLeft) - parseFloat(g.paddingRight)) / sel[0]), b = Math.floor((kaca.clientHeight - parseFloat(g.paddingTop) - parseFloat(g.paddingBottom)) / sel[1]);
    return [Math.max(2, Math.min(500, k || 80)), Math.max(2, Math.min(300, b || 24))];
  }

  function sesuaikan() {
    if (!L || !kaca.clientWidth) return; // sedang di halaman lain
    const [k, b] = muatnya();
    if (k !== L.kolom || b !== L.baris) { L.ukuran(k, b); jadwal(); }
    clearTimeout(jamUkuran);
    jamUkuran = setTimeout(() => ws?.readyState === 1 && ws.send(JSON.stringify({ kolom: L.kolom, baris: L.baris })), 100);
  }

  function hurufnya(besar) {
    kaca.style.setProperty('font-size', besar + 'px');
    kaca.style.setProperty('line-height', Math.round(besar * 1.3) + 'px');
    sesuaikan();
  }

  // ---- ketikan ----

  const fokus = () => masuk.focus({ preventScroll: true });
  const adaPilihan = () => { const s = getSelection(); return !s.isCollapsed && kaca.contains(s.anchorNode); };
  function bersihkan() {
    masuk.value = lama = DASAR;
    masuk.setSelectionRange(DASAR.length, DASAR.length);
  }
  // terap memasang Ctrl atau Alt dari deretan tombol sentuh ke huruf yang baru diketik.
  function terap(t) {
    if (!t || !(tanda.ctrl || tanda.alt)) return t;
    const [awal, ...sisa] = t, k = kodeTombol({ key: awal, ...tanda }, L.panah);
    lepasTanda();
    return (k ?? awal) + sisa.join('');
  }
  function bacaKetikan() {
    const v = masuk.value;
    let i = 0;
    while (i < lama.length && lama[i] === v[i]) i++;
    const buang = [...lama.slice(i)].length, baru = v.slice(i).replace(/\r?\n/g, '\r');
    lama = v;
    ketik('\x7f'.repeat(buang) + terap(baru));
  }
  masuk.addEventListener('compositionstart', () => { menyusun = true; });
  masuk.addEventListener('compositionend', () => { menyusun = false; bacaKetikan(); bersihkan(); });
  masuk.addEventListener('input', () => {
    if (menyusun && !sentuh.matches) return; // huruf Tionghoa dan sejenisnya menunggu pilihannya selesai
    bacaKetikan();
    if (!menyusun) bersihkan();
  });
  masuk.addEventListener('focus', bersihkan);

  function tempel(t) {
    t = t.replace(/\r?\n/g, '\r');
    ketik(L?.kurung ? '\x1b[200~' + t.replaceAll('\x1b', '') + '\x1b[201~' : t);
  }
  async function mintaTempel() {
    let t = '';
    try {
      t = await navigator.clipboard.readText();
    } catch { // lewat HTTP biasa browser tidak mengizinkannya, jadi ditempel di kolom dulu
      const k = h('textarea', { rows: 4, spellcheck: 'false', autocapitalize: 'none', 'aria-label': tj('Teks yang mau ditempel') });
      if (!(await tanya({ judul: tj('Tempel ke terminal'), isi: tj('Tempel teksnya di sini, lalu kirim ke terminal.'), ya: tj('Kirim'), tambahan: k }))) return;
      t = k.value;
    }
    if (t) tempel(t);
    fokus();
  }

  function tombolDitekan(e) {
    if (e.isComposing || e.keyCode === 229 || keadaan !== 'terbuka') return;
    const altGr = e.getModifierState('AltGraph'), ctrl = e.ctrlKey && !altGr, alt = e.altKey && !altGr, k = e.key.toLowerCase();
    if (e.metaKey || e.key === 'F11' || e.key === 'F12') return;
    if (ctrl && k === 'c' && (e.shiftKey || adaPilihan())) {
      if (e.shiftKey) { e.preventDefault(); document.execCommand('copy'); }
      return;
    }
    if (ctrl && (k === 'v' || e.shiftKey && k.length === 1) || e.shiftKey && e.key === 'Insert') return fokus(); // tempel, dan pintasan milik browser
    if (e.shiftKey && (e.key === 'PageUp' || e.key === 'PageDown')) {
      e.preventDefault();
      return kaca.scrollBy(0, (e.key === 'PageUp' ? -1 : 1) * kaca.clientHeight * 0.9);
    }
    const kode = kodeTombol({ key: e.key, ctrl: ctrl || tanda.ctrl, alt: alt || tanda.alt, shift: e.shiftKey }, L.panah);
    if (kode === null) return;
    e.preventDefault();
    lepasTanda();
    if (document.activeElement !== masuk) fokus();
    ketik(kode);
  }
  kaca.addEventListener('keydown', tombolDitekan);
  kaca.addEventListener('paste', (e) => { e.preventDefault(); if (keadaan === 'terbuka') tempel(e.clipboardData.getData('text/plain')); });
  kaca.addEventListener('copy', (e) => {
    if (!adaPilihan()) return;
    e.preventDefault();
    e.clipboardData.setData('text/plain', getSelection().toString().replace(/\u200b/g, '').replace(/[ \u00a0]+$/gm, ''));
  });

  // ---- tetikus ----

  function lapor(e, tombolnya, lepas) {
    const r = kini.getBoundingClientRect(), x = Math.max(1, Math.min(L.kolom, Math.floor((e.clientX - r.left) / sel[0]) + 1)), y = Math.max(1, Math.min(L.baris, Math.floor((e.clientY - r.top) / sel[1]) + 1));
    if (L.tikusBaru) kirimTeks(`\x1b[<${tombolnya};${x};${y}${lepas ? 'm' : 'M'}`);
    else if (x < 95 && y < 95) kirimTeks('\x1b[M' + String.fromCharCode(32 + (lepas ? 3 : tombolnya), 32 + x, 32 + y));
  }
  const untukProgram = (e) => keadaan === 'terbuka' && L.tikus && !e.shiftKey && e.pointerType !== 'touch';
  kaca.addEventListener('pointerdown', (e) => { if (untukProgram(e) && e.button < 3) { e.preventDefault(); lapor(e, e.button); fokus(); } });
  kaca.addEventListener('pointerup', (e) => { if (untukProgram(e) && e.button < 3) lapor(e, e.button, true); });
  kaca.addEventListener('mousedown', (e) => { if (keadaan === 'terbuka' && L.tikus && !e.shiftKey && !sentuh.matches) e.preventDefault(); });
  kaca.addEventListener('click', () => { if (keadaan === 'terbuka' && !adaPilihan()) fokus(); });
  kaca.addEventListener('wheel', (e) => {
    if (keadaan !== 'terbuka' || e.shiftKey || e.ctrlKey || !(L.tikus || L.lain)) return;
    e.preventDefault();
    if (L.tikus) lapor(e, e.deltaY < 0 ? 64 : 65);
    else kirimTeks(kodeTombol({ key: e.deltaY < 0 ? 'ArrowUp' : 'ArrowDown' }, L.panah).repeat(3));
  }, { passive: false });
  kaca.addEventListener('scroll', () => { menempel = kaca.scrollHeight - kaca.scrollTop - kaca.clientHeight < sel[1]; });

  // ---- deretan tombol untuk layar sentuh ----

  const kunciTanda = {};
  function lepasTanda() {
    tanda = { ctrl: false, alt: false };
    for (const b of Object.values(kunciTanda)) b.setAttribute('aria-pressed', 'false');
  }
  const tekan = (isi, nama, aksi, sifat) => h('button', { type: 'button', 'aria-label': nama, ...sifat, onpointerdown: (e) => e.preventDefault(), onclick: () => { if (keadaan === 'terbuka') aksi(); } }, isi); // preventDefault: papan ketik HP tidak ikut turun
  const kirimTombol = (key) => () => { const k = kodeTombol({ key, ...tanda }, L.panah); lepasTanda(); ketik(k); };
  const buatTanda = (k, nama) => (kunciTanda[k] = tekan(nama, nama, () => { tanda[k] = !tanda[k]; kunciTanda[k].setAttribute('aria-pressed', String(tanda[k])); fokus(); }, { 'aria-pressed': 'false' }));
  const deret = h('div.t-tombol', { role: 'toolbar', 'aria-label': tj('Tombol tambahan') },
    tekan('Esc', 'Esc', kirimTombol('Escape')), tekan('Tab', 'Tab', kirimTombol('Tab')), buatTanda('ctrl', 'Ctrl'), buatTanda('alt', 'Alt'),
    tekan('^C', 'Ctrl+C', () => ketik('\x03')),
    tekan('←', tj('Panah kiri'), kirimTombol('ArrowLeft')), tekan('↓', tj('Panah bawah'), kirimTombol('ArrowDown')), tekan('↑', tj('Panah atas'), kirimTombol('ArrowUp')), tekan('→', tj('Panah kanan'), kirimTombol('ArrowRight')),
    [...'/-|~'].map((c) => tekan(c, c, () => ketik(terap(c)))),
    tekan('Home', 'Home', kirimTombol('Home')), tekan('End', 'End', kirimTombol('End')), tekan('PgUp', 'Page Up', kirimTombol('PageUp')), tekan('PgDn', 'Page Down', kirimTombol('PageDown')));

  const el = h('div.t-satu', { role: 'tabpanel' }, h('div.t-badan', null, kaca, tutupan), deret);
  new ResizeObserver(sesuaikan).observe(kaca);

  return {
    el, hurufnya, sesuaikan, selesai,
    terbuka: () => keadaan === 'terbuka',
    tempel: () => (keadaan === 'terbuka' ? mintaTempel() : kabar('gagal', tj('Terminal belum terbuka'))),
    // ulangi: sandinya baru saja diterima di tab lain, jadi tab ini tidak perlu bertanya lagi.
    ulangi: () => { if (keadaan === 'sandi') keadaan = 'awal'; },
    tampak: () => {
      if (L) { L.semuaKotor = true; menempel = true; jadwal(); }
      if (keadaan === 'awal') mulai();
      else if (keadaan === 'terbuka' && !sentuh.matches) fokus();
    },
    buang: () => {
      dibuang = true;
      selesai('');
      el.remove();
    },
  };
}

// ---- deretan tab ----

function buatTab() {
  const daftar = h('div.t-tab', { role: 'tablist', 'aria-label': tj('Terminal yang terbuka') }), badan = h('div.t-isi');
  let tab = [], aktif = null, nomor = 0, besar = 13;

  function pilih(t, fokusTab) {
    aktif = t;
    for (const x of tab) {
      x.isi.el.hidden = x !== t;
      x.wadah.classList.toggle('t-aktif', x === t);
      x.kepala.setAttribute('aria-selected', String(x === t));
      x.kepala.tabIndex = x === t ? 0 : -1;
    }
    t.wadah.classList.remove('t-baru');
    t.wadah.scrollIntoView({ block: 'nearest', inline: 'nearest' });
    t.isi.tampak();
    if (fokusTab) t.kepala.focus();
  }

  function buka() {
    const id = 'terminal-' + ++nomor, tulisan = h('span'), t = {};
    const nama = (j) => { t.nama = j || tj('Terminal'); tulisan.textContent = t.kepala.title = t.nama; };
    t.kepala = h('button', { type: 'button', role: 'tab', id: id + '-tab', 'aria-controls': id, onclick: () => pilih(t) }, h('b', null, String(nomor)), tulisan);
    t.wadah = h('div', { role: 'presentation' }, t.kepala, h('button.t-silang', { type: 'button', 'aria-label': tj('Tutup terminal') + ' ' + nomor, title: tj('Tutup terminal'), onclick: () => tutup(t) }, ikon('tutup')));
    nama('');
    t.isi = buatTerminal({
      judul: nama,
      adaBaru: () => { if (t !== aktif) t.wadah.classList.add('t-baru'); },
      diizinkan: () => { for (const x of tab) if (x !== t) x.isi.ulangi(); },
      // habis: shell-nya selesai sendiri, misalnya karena exit. Tab terakhir tetap ada supaya bisa dibuka lagi.
      habis: () => tab.length > 1 && (lepas(t), true),
    });
    t.isi.el.id = id;
    t.isi.el.setAttribute('aria-labelledby', id + '-tab');
    tab.push(t);
    daftar.append(t.wadah);
    badan.append(t.isi.el);
    t.isi.hurufnya(besar);
    pilih(t);
  }

  function lepas(t) {
    const i = tab.indexOf(t);
    if (i < 0) return;
    tab.splice(i, 1);
    t.isi.buang();
    t.wadah.remove();
    if (t === aktif) pilih(tab[Math.min(i, tab.length - 1)]);
  }

  async function tutup(t) {
    if (t.isi.terbuka() && !(await tanya({ judul: tj('Tutup terminal ini?'), isi: tj('Program yang sedang berjalan di dalamnya ikut dihentikan.'), ya: tj('Tutup terminal'), jenis: 'bahaya' }))) return;
    if (tab.length > 1) lepas(t);
    else if (tab[0] === t) t.isi.selesai(tj('Terminal ditutup'));
  }

  daftar.addEventListener('keydown', (e) => {
    const i = tab.indexOf(aktif), n = { ArrowLeft: i - 1, ArrowRight: i + 1, Home: 0, End: tab.length - 1 }[e.key];
    if (n === undefined || e.target !== aktif.kepala) return;
    e.preventDefault();
    pilih(tab[(n + tab.length) % tab.length], true);
  });

  function hurufnya(n) {
    besar = HURUF.reduce((a, x) => (Math.abs(x - n) < Math.abs(a - n) ? x : a));
    simpanIngatan(besar);
    for (const t of tab) t.isi.hurufnya(besar);
  }
  hurufnya(Number(ambilIngatan()) || 13);

  const alat = (nama, lambang, aksi) => h('button', { type: 'button', 'aria-label': nama, title: nama, onclick: aksi }, lambang);
  const el = h('div.terminal', null,
    h('div.t-bilah', null, h('h1', null, tj('Terminal')), daftar, alat(tj('Tab baru'), ikon('tambah'), buka), h('span.t-sela'),
      alat(tj('Perkecil huruf'), h('small', null, 'A'), () => hurufnya(HURUF[Math.max(0, HURUF.indexOf(besar) - 1)])), alat(tj('Perbesar huruf'), 'A', () => hurufnya(HURUF[Math.min(HURUF.length - 1, HURUF.indexOf(besar) + 1)])),
      alat(tj('Tempel'), ikon('salin'), () => aktif.isi.tempel())),
    badan);

  // Di HP tinggi terminal mengikuti sisa layar di atas papan ketik atau di atas menu bawah.
  function tinggikan() {
    if (!el.isConnected) return;
    const v = visualViewport, papan = innerHeight - v.height > 120 && v.scale < 1.05, menu = document.getElementById('menu-bawah')?.getBoundingClientRect();
    const bawah = papan || !menu?.height ? v.height + v.offsetTop - 4 : menu.top - 8;
    if (menu?.height) el.style.setProperty('height', Math.max(160, bawah - el.getBoundingClientRect().top - scrollY) + 'px');
    else el.style.removeProperty('height'); // di layar lebar diatur jendelanya
    aktif?.isi.sesuaikan();
  }
  visualViewport?.addEventListener('resize', tinggikan);
  addEventListener('resize', tinggikan);

  return {
    pasang: (wadah) => {
      if (el.parentNode === wadah) return;
      wadah.append(el);
      tinggikan();
      if (aktif) pilih(aktif);
      else buka();
    },
    // buang dipakai saat keluar dari panel: isi layarnya tidak boleh tertinggal untuk orang berikutnya.
    buang: () => {
      for (const t of tab) t.isi.buang();
      tab = [];
      visualViewport?.removeEventListener('resize', tinggikan);
      removeEventListener('resize', tinggikan);
      el.remove();
    },
  };
}

function ambilIngatan() { try { return localStorage.getItem('terminal-huruf'); } catch { return ''; } }
function simpanIngatan(n) { try { localStorage.setItem('terminal-huruf', n); } catch { /* hanya berlaku sampai halaman ditutup */ } }

addEventListener('keluar', () => { T?.buang(); T = null; });

const terminal = {
  judul: tj('Terminal'), ikon: 'terminal',
  muat: async () => ({}),
  // Wadahnya digambar ulang, isinya elemen yang sama terus.
  tampil: () => h('div.t-wadah', { 'data-tetap': '1' }),
  pasca: (akar) => { const w = akar.querySelector('.t-wadah'); if (w) (T ||= buatTab()).pasang(w); },
};
export const halamanTerminal = { terminal };
