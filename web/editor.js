// Editor teks kecil buatan sendiri: nomor baris, warna sintaks, indentasi, pasangan kurung, cari dan ganti, dan merapikan.
// Tanpa pustaka luar. Yang diketik tetap sebuah <textarea> biasa, jadi undo, tempel, papan ketik HP, dan pembaca layar
// bekerja seperti biasanya; warnanya digambar di lapisan <pre> tepat di bawahnya.
import { tj } from './bahasa.js';
import { h, ikon, tombol } from './dom.js';

const KATA_SQL = new Set((tj('select from where and or not in is null like between exists insert into values update set delete create alter drop truncate table view index database ') +
  tj('primary key foreign references unique default auto_increment join left right inner outer cross on as distinct group by order having limit offset union all case when then else end ') +
  tj('asc desc show describe explain use if replace rename to add column constraint engine charset collate begin commit rollback grant revoke with recursive true false count sum avg min max')).split(' '));
const KATA_JSON = new Set(['true', 'false', 'null']);
// Urutannya penting: komentar dan teks dulu, supaya kata di dalamnya tidak ikut diwarnai.
const POLA = { sql: /(--[^\n]*|#[^\n]*|\/\*[\s\S]*?(?:\*\/|$))|('(?:[^'\\]|\\.|'')*'?|"(?:[^"\\]|\\.)*"?|`[^`]*`?)|(\b\d+(?:\.\d+)?\b)|([A-Za-z_]\w*)/g, json: /()("(?:[^"\\]|\\.)*"?)|(-?\b\d+(?:\.\d+)?(?:[eE][+-]?\d+)?\b)|([A-Za-z_]\w*)/g };
// Kode umum: cukup komentar, teks, angka, dan kata kunci yang sering dipakai. "kode" untuk bahasa berkomentar // dan /* */,
// "skrip" untuk yang berkomentar #.
const KATA_KODE = new Set((tj('const let var function return if else for while do switch case break continue default new delete typeof instanceof in of class extends super this import export from as async await try catch finally throw ') +
  tj('true false null undefined void yield static get set interface type enum implements public private protected readonly namespace package func struct map chan go defer range select nil echo print use fn pub mut impl match')).split(' '));
const KATA_SKRIP = new Set(tj('if then else elif fi for while do done case esac in function return def class import from as with try except finally raise pass lambda and or not is true false null none yes no export local echo exit set unset source').split(' '));
POLA.kode = /(\/\/[^\n]*|\/\*[\s\S]*?(?:\*\/|$)|<!--[\s\S]*?(?:-->|$))|("(?:[^"\\\n]|\\.)*"?|'(?:[^'\\\n]|\\.)*'?|`(?:[^`\\]|\\.)*`?)|(\b\d+(?:\.\d+)?\b)|([A-Za-z_$][\w$]*)/g;
POLA.skrip = /((?:^|(?<=\s))#[^\n]*)|("(?:[^"\\\n]|\\.)*"?|'[^'\n]*'?)|(\b\d+(?:\.\d+)?\b)|([A-Za-z_][\w]*)/gm;
const KATA = { sql: KATA_SQL, json: KATA_JSON, kode: KATA_KODE, skrip: KATA_SKRIP };
const BATAS_WARNA = 120000; // di atas ini teks ditampilkan polos supaya mengetik tetap ringan
const PASANGAN = { '(': ')', '[': ']', '{': '}' };
const INDEN = '  ';

function warnai(lapis, teks, bahasa) {
  const pola = POLA[bahasa];
  if (!pola || teks.length > BATAS_WARNA) return void (lapis.textContent = teks + '\n');
  const kata = KATA[bahasa], out = [];
  let akhir = 0;
  pola.lastIndex = 0;
  for (let m; (m = pola.exec(teks));) {
    const kelas = m[1] ? 'w-ket' : m[2] ? (bahasa === 'sql' && m[2][0] === '`' ? 'w-nama' : 'w-teks') : m[3] ? 'w-angka' : kata.has(m[4].toLowerCase()) ? 'w-kata' : '';
    if (!kelas) continue;
    if (m.index > akhir) out.push(teks.slice(akhir, m.index));
    out.push(h('span.' + kelas, null, m[0]));
    akhir = m.index + m[0].length;
  }
  out.push(teks.slice(akhir) + '\n'); // baris kosong terakhir tetap punya tinggi
  lapis.replaceChildren(...out);
}

// rapikanSQL memberi baris baru di depan bagian utama perintah dan menulis kata kuncinya dengan huruf besar.
// Isi di dalam tanda petik dan komentar tidak disentuh.
export function rapikanSQL(s) {
  const pecah = /\b(select|from|where|group by|order by|having|limit|union(?: all)?|values|set|(?:left |right |inner |cross )?join|on|and|or)\b/gi;
  let out = '';
  POLA.sql.lastIndex = 0;
  let akhir = 0;
  const luar = (t) => t.replace(/\s+/g, ' ').replace(pecah, (k) => (/^(and|or|on)$/i.test(k) ? '\n  ' : '\n') + k.toUpperCase()).replace(/\b[A-Za-z_]+\b/g, (k) => (KATA_SQL.has(k.toLowerCase()) ? k.toUpperCase() : k));
  for (let m; (m = POLA.sql.exec(s));) {
    if (!m[1] && !m[2]) continue;
    out += luar(s.slice(akhir, m.index)) + m[0] + (m[1] && !m[1].startsWith('/*') ? '\n' : '');
    akhir = m.index + m[0].length;
  }
  return (out + luar(s.slice(akhir))).replace(/[ \t]+\n/g, '\n').replace(/\n{2,}/g, '\n').trim();
}

export function rapikanJSON(s) {
  return JSON.stringify(JSON.parse(s), null, 2);
}

// editor({ nilai, bahasa: 'sql' | 'json' | 'teks', baris, jalankan, label }) memberi { el, area, nilai, isi(teks), fokus() }.
// Teks biasa dilipat di tepi kotak dan tanpa nomor baris, karena satu paragraf panjang tidak enak digulir ke samping.
export function editor({ nilai = '', bahasa = 'teks', baris = 8, jalankan, label = tj('Editor teks'), bisaRapikan = bahasa !== 'teks' } = {}) {
  const lipat = bahasa === 'teks';
  const area = h('textarea', { 'aria-label': label, spellcheck: 'false', autocapitalize: 'none', autocomplete: 'off', wrap: lipat ? 'soft' : 'off' });
  const lapis = h('pre.sunting-warna', { 'aria-hidden': 'true' }), nomor = h('pre.sunting-nomor', { 'aria-hidden': 'true' });
  const letak = h('span'), temu = h('span.redup'), kolomCari = h('input', { type: 'search', placeholder: tj('Cari'), 'aria-label': tj('Cari di editor'), autocomplete: 'off', autocapitalize: 'none', spellcheck: 'false' });
  const kolomGanti = h('input', { type: 'text', placeholder: tj('Ganti dengan'), 'aria-label': tj('Ganti dengan'), autocomplete: 'off', autocapitalize: 'none', spellcheck: 'false' });
  const pitaCari = h('div.sunting-cari', { hidden: true }, kolomCari, temu,
    h('button.bulat', { type: 'button', 'aria-label': tj('Sebelumnya'), title: tj('Sebelumnya (Shift+Enter)'), onclick: () => cari(-1) }, ikon('kiri')),
    h('button.bulat', { type: 'button', 'aria-label': tj('Berikutnya'), title: tj('Berikutnya (Enter)'), onclick: () => cari(1) }, ikon('kanan')),
    h('button.bulat', { type: 'button', 'aria-label': tj('Tutup pencarian'), onclick: () => bukaCari(false) }, ikon('tutup')),
    h('div.sunting-ganti', null, kolomGanti, tombol(tj('Ganti'), () => ganti(false), { jenis: 'polos ringkas', title: tj('Mengganti yang sedang terpilih, lalu ke temuan berikutnya') }), tombol(tj('Semua'), () => ganti(true), { jenis: 'polos ringkas', title: tj('Mengganti semua temuan') })));
  const gulir = h('div.sunting-gulir', null, !lipat && nomor, h('div.sunting-lapis', null, lapis, area));
  const el = h(lipat ? 'div.sunting.lipat' : 'div.sunting', { gaya: { '--baris': String(baris) } }, pitaCari, gulir,
    h('div.sunting-kaki', null, letak, h('span.sunting-aksi', null,
      tombol(tj('Cari'), () => bukaCari(true), { jenis: 'polos ringkas', title: tj('Cari dan ganti (Ctrl+F)') }),
      bisaRapikan && tombol(tj('Rapikan'), () => rapikan(), { jenis: 'polos ringkas', title: tj('Ctrl+Shift+F') }))));
  let jumlahBaris = 0, lepasTab = false;

  // Lewat execCommand supaya perubahan dari sini ikut bisa dibatalkan dengan Ctrl+Z.
  const tulis = (teks, awal = area.selectionStart, akhir = area.selectionEnd) => {
    area.focus();
    area.setSelectionRange(awal, akhir);
    if (!document.execCommand?.('insertText', false, teks)) area.setRangeText(teks, awal, akhir, 'end');
    segar();
  };
  const posisi = () => {
    const a = area.value.slice(0, area.selectionStart), b = a.split('\n');
    letak.textContent = tj`Baris ${b.length}, kolom ${b.at(-1).length + 1}` + (area.selectionEnd > area.selectionStart ? tj` · ${area.selectionEnd - area.selectionStart} huruf dipilih` : '');
  };
  const segar = () => {
    const v = area.value;
    warnai(lapis, v, bahasa);
    let n = 1;
    for (let i = v.indexOf('\n'); i >= 0; i = v.indexOf('\n', i + 1)) n++;
    if (n !== jumlahBaris) {
      jumlahBaris = n;
      nomor.textContent = Array.from({ length: n }, (_, i) => i + 1).join('\n');
    }
    posisi();
  };
  // Baris yang tersentuh pilihan, untuk menggeser indentasi dan memberi tanda komentar.
  const barisPilihan = () => {
    const v = area.value, awal = v.lastIndexOf('\n', area.selectionStart - 1) + 1;
    let akhir = v.indexOf('\n', Math.max(area.selectionEnd - (area.selectionEnd > area.selectionStart ? 1 : 0), awal));
    if (akhir < 0) akhir = v.length;
    return { awal, akhir, l: v.slice(awal, akhir).split('\n') };
  };
  const gantiBaris = (f) => {
    const { awal, akhir, l } = barisPilihan(), baru = l.map(f).join('\n');
    tulis(baru, awal, akhir);
    area.setSelectionRange(awal, awal + baru.length);
    posisi();
  };
  const rapikan = () => {
    try {
      const baru = bahasa === 'sql' ? rapikanSQL(area.value) : bahasa === 'json' ? rapikanJSON(area.value) : area.value;
      if (baru !== area.value) tulis(baru, 0, area.value.length);
      letak.textContent = tj('Sudah dirapikan');
    } catch (e) {
      letak.textContent = tj('Tidak bisa dirapikan: ') + e.message;
    }
  };
  function cari(arah) {
    const k = kolomCari.value.toLowerCase(), v = area.value.toLowerCase();
    if (!k) return void (temu.textContent = '');
    let n = 0;
    for (let i = v.indexOf(k); i >= 0; i = v.indexOf(k, i + k.length)) n++;
    let i = arah > 0 ? v.indexOf(k, area.selectionEnd) : area.selectionStart > 0 ? v.lastIndexOf(k, area.selectionStart - 1) : -1;
    if (i < 0) i = arah > 0 ? v.indexOf(k) : v.lastIndexOf(k); // sampai ujung: lanjut dari ujung satunya
    temu.textContent = n ? tj`${n} ditemukan` : tj('tidak ada');
    if (i < 0) return;
    area.setSelectionRange(i, i + k.length);
    // Baris yang ditemukan digulir ke tengah tanpa memindahkan fokus dari kolom cari.
    const tinggi = parseFloat(getComputedStyle(area).lineHeight) || 20, y = area.value.slice(0, i).split('\n').length * tinggi;
    gulir.scrollTop = Math.max(0, y - gulir.clientHeight / 2);
    posisi();
  }
  // ganti menukar temuan dengan isi kolom "Ganti dengan". Huruf besar dan kecil dianggap sama, seperti saat mencari.
  function ganti(semua) {
    const k = kolomCari.value, baru = kolomGanti.value, v = area.value, kecil = v.toLowerCase(), kk = k.toLowerCase();
    if (!k || area.readOnly) return;
    if (!semua) {
      if (kecil.slice(area.selectionStart, area.selectionEnd) === kk) tulis(baru);
      kolomGanti.focus();
      return cari(1);
    }
    let hasil = '', n = 0, dari = 0;
    for (let i = kecil.indexOf(kk); i >= 0; i = kecil.indexOf(kk, dari)) {
      hasil += v.slice(dari, i) + baru;
      dari = i + k.length;
      n++;
    }
    if (n) tulis(hasil + v.slice(dari), 0, v.length);
    temu.textContent = n ? tj`${n} diganti` : tj('tidak ada');
    kolomGanti.focus();
  }
  function bukaCari(ya) {
    pitaCari.hidden = !ya;
    pitaCari.querySelector('.sunting-ganti').hidden = area.readOnly;
    if (!ya) return area.focus();
    const pilih = area.value.slice(area.selectionStart, area.selectionEnd);
    if (pilih && !pilih.includes('\n')) kolomCari.value = pilih;
    kolomCari.focus();
    kolomCari.select();
  }
  kolomCari.addEventListener('keydown', (e) => {
    if (e.key === 'Enter') { e.preventDefault(); cari(e.shiftKey ? -1 : 1); }
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); bukaCari(false); }
  });
  kolomCari.addEventListener('input', () => { area.setSelectionRange(0, 0); cari(1); });
  kolomGanti.addEventListener('keydown', (e) => {
    if (e.key === 'Enter') { e.preventDefault(); ganti(false); }
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); bukaCari(false); }
  });

  area.addEventListener('keydown', (e) => {
    const ctrl = e.ctrlKey || e.metaKey, k = e.key;
    if (ctrl && k === 'Enter' && jalankan) { e.preventDefault(); return jalankan(); }
    if (ctrl && !e.shiftKey && (k.toLowerCase() === 'f' || k.toLowerCase() === 'h')) { e.preventDefault(); return bukaCari(true); }
    if (ctrl && e.shiftKey && k.toLowerCase() === 'f' && bisaRapikan) { e.preventDefault(); return rapikan(); }
    if (ctrl && k === '/' && bahasa === 'sql') {
      e.preventDefault();
      const semua = barisPilihan().l.every((b) => !b.trim() || /^\s*-- ?/.test(b));
      return gantiBaris((b) => (semua ? b.replace(/^(\s*)-- ?/, '$1') : b.trim() ? b.replace(/^(\s*)/, '$1-- ') : b));
    }
    // Escape lalu Tab memindahkan fokus keluar, supaya editor tidak menjebak pemakai papan ketik.
    if (k === 'Escape') { lepasTab = true; return; }
    if (k === 'Tab' && !ctrl && !e.altKey) {
      if (lepasTab) return;
      e.preventDefault();
      if (e.shiftKey) return gantiBaris((b) => b.replace(/^( {1,2}|\t)/, ''));
      if (area.selectionStart !== area.selectionEnd && area.value.slice(area.selectionStart, area.selectionEnd).includes('\n')) return gantiBaris((b) => (b ? INDEN + b : b));
      return tulis(INDEN);
    }
    lepasTab = false;
    if (k === 'Enter' && !ctrl && !e.altKey && !e.isComposing) {
      e.preventDefault();
      const v = area.value, awal = v.lastIndexOf('\n', area.selectionStart - 1) + 1, inden = v.slice(awal, area.selectionStart).match(/^[ \t]*/)[0];
      const buka = '([{'.includes(v[area.selectionStart - 1] || '\0'), tutup = PASANGAN[v[area.selectionStart - 1]] === v[area.selectionEnd];
      if (buka && tutup) { // kursor di antara sepasang kurung: kurung penutup turun ke barisnya sendiri
        const p = area.selectionStart;
        tulis('\n' + inden + INDEN + '\n' + inden);
        area.setSelectionRange(p + 1 + inden.length + INDEN.length, p + 1 + inden.length + INDEN.length);
        return posisi();
      }
      return tulis('\n' + inden + (buka ? INDEN : ''));
    }
    if (PASANGAN[k] && !ctrl && !e.altKey) {
      const a = area.selectionStart, b = area.selectionEnd, pilih = area.value.slice(a, b), sesudah = area.value[b] || '';
      if (!pilih && sesudah && !/[\s)\]},;]/.test(sesudah)) return; // di depan kata, kurung penutupnya malah mengganggu
      e.preventDefault();
      tulis(k + pilih + PASANGAN[k]);
      area.setSelectionRange(a + 1, a + 1 + pilih.length);
      return posisi();
    }
    if (Object.values(PASANGAN).includes(k) && area.selectionStart === area.selectionEnd && area.value[area.selectionStart] === k) { // melewati kurung penutup yang sudah ada
      e.preventDefault();
      area.setSelectionRange(area.selectionStart + 1, area.selectionStart + 1);
      posisi();
    }
  });
  area.addEventListener('input', segar);
  for (const k of ['keyup', 'click', 'select', 'focus']) area.addEventListener(k, posisi);

  area.value = nilai;
  segar();
  return {
    el, area,
    get nilai() { return area.value; },
    isi: (teks) => { area.value = teks; segar(); },
    fokus: () => area.focus(),
  };
}
