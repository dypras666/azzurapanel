// Asisten Pribadi: mengobrol dengan model yang berjalan di STB ini, dengan gambar dan suara. Halamannya milik plugin
// asisten. Riwayatnya disimpan STB, dan jawaban tetap disusun walaupun halaman ini ditutup. STB hanya ditanya
// berkala selama ada jawaban yang sedang disusun.
import { bahasa, tj, tjs } from './bahasa.js';
import { h, ikon, tombol, ukuran, waktu } from './dom.js';
import { kepala } from './bagian.js';
import { ikuti, kabar, kerjakan, kolom, keClipboard, minta, pantau, tanya } from './inti.js';
import { ingat, ingatan } from './meja.js';

const SISI = 768, DETIK_REKAM = 20;
let d = null;        // keadaan dari server: daftar obrolan, model, setelan
let kini = null;     // obrolan yang sedang dibuka, atau null untuk obrolan baru
let jawaban = { sibuk: false }, gambar = '', cari = '', jam = 0, perekam = null, mendengar = false;

// Halaman ini mengurus gambarannya sendiri, jadi elemennya selalu dicari di halaman yang sedang tampil.
const el = (id) => document.getElementById('as-' + id);
const bacakan = () => ingatan('asisten-bacakan') === 'ya';

// ---- peringatan ----

const PERINGATAN = tj('Asisten berjalan di STB ini sendiri. Selama menjawab, 3 dari 4 inti CPU dan sekitar 850 MB RAM terpakai, jadi situs, database, dan layanan lain di STB ini bisa ikut melambat.');
let diingatkan = false, menyiapkan = false;
async function ingatkan() {
  if (diingatkan) return siapkan();
  diingatkan = true; // sekali tiap kali panel dibuka
  const lanjut = await tanya({ judul: tj('Mode asisten membuat sistem melambat'), ya: tj('Mengerti, lanjut'), tidak: tj('Kembali'),
    isi: PERINGATAN + ' ' + tj('Jawabannya muncul pelan, dan satu gambar butuh sekitar satu menit. RAM dilepas lagi setelah 5 menit tidak dipakai.') });
  if (lanjut) return siapkan();
  diingatkan = false;
  location.hash = '#/ringkasan';
}

// siapkan memuat modelnya selagi pesan pertama ditulis. Kalau gagal, galatnya muncul saat pesan dikirim.
async function siapkan() {
  if (menyiapkan || jawaban.sibuk || !d.model.obrolan.siap) return;
  const jeda = setTimeout(() => { menyiapkan = true; gambarPita(); }, 400); // tidak perlu tampil kalau modelnya sudah siap
  try { await minta('POST', 'asisten/siapkan'); } catch { /* dilaporkan saat mengirim */ }
  clearTimeout(jeda);
  menyiapkan = false;
  gambarPita();
}

const pita = () => h('div.catatan.awas', { role: 'status' }, ikon('awas'), h('span', null, jawaban.sibuk ? tj('Asisten sedang bekerja. Seluruh sistem di STB ini bisa melambat sampai jawabannya selesai.')
  : menyiapkan ? tj('Model sedang dimuat ke RAM, sekitar setengah menit. Boleh langsung menulis.') : tj('Selama asisten menjawab, situs dan layanan lain di STB ini bisa melambat.')));
const gambarPita = () => el('pita')?.replaceChildren(pita());

// ---- gambaran ----

// Model menulis **tebal**, yang ditampilkan sebagai huruf tebal. Sisanya teks biasa.
const isiTeks = (s) => s.split(/\*\*(.+?)\*\*/g).map((x, i) => (i % 2 ? h('strong', null, x) : x));

function ucapan(x) {
  const ket = [x.detik > 0 && tj`${x.detik} detik`, x.terpotong && tj('jawabannya terpotong')].filter(Boolean).join(' · ');
  return h('div.as-ucap.' + x.peran, null, x.gambar && h('img', { src: x.gambar, alt: tj('Gambar yang dikirim') }), x.isi && h('p', null, isiTeks(x.isi)), x.galat && h('p.as-galat', null, tjs(x.galat)),
    h('footer', null, waktu(x.waktu), ket, x.peran === 'asisten' && x.isi && [tombol(tj('Salin'), async (e) => { const t = e.currentTarget; kabar(...(await keClipboard(x.isi, t) ? ['selesai', tj('Tersalin')] : ['gagal', tj('Gagal menyalin, pilih teksnya secara manual')])); }, { jenis: 'polos ringkas' }), window.speechSynthesis && tombol(tj('Bacakan'), () => ucapkan(x.isi), { jenis: 'polos ringkas' })]));
}

function gambarIsi() {
  const isi = el('isi');
  if (!isi) return;
  const diBawah = !isi.childElementCount || isi.getBoundingClientRect().bottom < innerHeight + 200;
  const milikIni = jawaban.sibuk && jawaban.id && jawaban.id === kini?.id;
  isi.replaceChildren(...[
    ...(kini?.pesan || []).map(ucapan),
    !kini && h('div.kotak.kosong', null, h('p', null, h('strong', null, tj('Mulai mengobrol')), tj('Tulis pesan, bicara, atau kirim gambar. Modelnya kecil dan sering salah soal fakta, jadi periksa lagi jawaban yang penting.'))),
    milikIni && jawaban.teks && h('div.as-ucap.asisten', null, h('p', null, isiTeks(jawaban.teks))),
    jawaban.sibuk && h('div.kemajuan', { role: 'status' }, ikon('ulang'), h('span', null, milikIni || !jawaban.id ? tj`${tjs(jawaban.tahap)}, ${jawaban.detik || 0} detik` : tj('Sedang menjawab di obrolan lain')), tombol(tj('Hentikan'), henti, { ikon: 'henti', jenis: 'ringkas' })),
  ].filter(Boolean));
  gambarPita();
  el('kirim').disabled = jawaban.sibuk || !d.model.obrolan.siap;
  if (diBawah && kini) isi.lastElementChild?.scrollIntoView({ block: 'nearest' });
}

function gambarDaftar() {
  const wadah = el('daftar');
  if (!wadah) return;
  const l = d.obrolan.filter((o) => o.judul.toLowerCase().includes(cari.toLowerCase()));
  wadah.replaceChildren(...l.map((o) => h('li', null,
    h('button.as-buka', { type: 'button', 'aria-current': o.id === kini?.id && 'true', onclick: () => { laci(false); buka(o.id); } }, h('span', null, o.judul), h('small', null, waktu(o.diubah), tj` · ${o.jumlah} pesan`)),
    o.id === kini?.id && [h('button.bulat', { type: 'button', title: tj('Ganti judul'), 'aria-label': tj('Ganti judul'), onclick: () => gantiJudul(o) }, ikon('log')),
      h('button.bulat', { type: 'button', title: tj('Hapus obrolan'), 'aria-label': tj('Hapus obrolan'), onclick: (e) => hapus(e, o) }, ikon('hapus'))])));
  if (!l.length) wadah.append(h('li.kecil.redup', null, cari ? tj('Tidak ada yang cocok.') : tj('Belum ada obrolan tersimpan.')));
}

// Di layar sempit riwayatnya dilipat supaya obrolannya langsung terlihat.
function laci(buka) {
  const w = el('laci');
  w?.classList.toggle('buka', buka);
  w?.querySelector('.as-lipat').setAttribute('aria-expanded', String(buka));
}

function gambarLampiran() {
  el('lampir')?.replaceChildren(...(gambar ? [h('img', { src: gambar, alt: tj('Gambar yang akan dikirim') }), tombol(tj('Buang gambar'), () => { gambar = ''; gambarLampiran(); }, { ikon: 'tutup', jenis: 'ringkas' })] : []));
}

// ---- obrolan ----

async function muatDaftar() {
  d = await minta('GET', 'asisten');
  jawaban = d.jawaban;
  gambarDaftar();
}

async function buka(id) {
  await kerjakan(null, async () => {
    kini = id ? await minta('GET', 'asisten/obrolan/' + id) : null;
    gambarDaftar();
    gambarIsi();
    if (kini) el('isi')?.lastElementChild?.scrollIntoView({ block: 'end' });
  });
}

// tunggu mengikuti jawaban yang sedang disusun sampai selesai.
function tunggu() {
  clearTimeout(jam);
  jam = setTimeout(async () => {
    if (!el('isi')) return; // halamannya sudah ditinggalkan, dan jawabannya tetap disusun di STB
    const id = jawaban.id;
    try {
      jawaban = await minta('GET', 'asisten/jawaban');
    } catch (e) {
      if (e.status === 401 || e.status === 409) return;
    }
    if (jawaban.sibuk) {
      gambarIsi();
      return tunggu();
    }
    try {
      await muatDaftar();
      if (id && id === kini?.id) {
        kini = await minta('GET', 'asisten/obrolan/' + id);
        const x = kini.pesan.at(-1);
        if (bacakan() && x.peran === 'asisten' && x.isi) ucapkan(x.isi);
      }
      gambarIsi();
      if (jawaban.sibuk) tunggu();
    } catch (e) { kabar('gagal', tj('Tidak berhasil'), e.message); }
  }, document.hidden ? 5000 : 1000);
}

async function kirim() {
  const kotak = el('tulis'), isi = kotak.value.trim(), foto = gambar;
  if (jawaban.sibuk || !d.model.obrolan.siap || (!isi && !foto)) return;
  window.speechSynthesis?.cancel();
  await kerjakan(el('kirim'), async () => {
    const r = await minta('POST', 'asisten/kirim', { ...(kini && { id: kini.id }), isi, ...(foto && { gambar: foto }) });
    kotak.value = gambar = '';
    tinggikan(kotak);
    gambarLampiran();
    await muatDaftar();
    await buka(r.id);
    tunggu();
  });
}

const henti = () => kerjakan(null, async () => { await minta('POST', 'asisten/henti'); tunggu(); });

async function hapus(e, o) {
  const t = e.currentTarget;
  if (!(await tanya({ judul: tj`Hapus ${o.judul}?`, isi: tj('Obrolan dan gambarnya dihapus dari STB dan tidak bisa dibatalkan.'), ya: tj('Hapus'), jenis: 'bahaya' }))) return;
  await kerjakan(t, async () => {
    await minta('DELETE', 'asisten/obrolan/' + o.id);
    kini = null;
    await muatDaftar();
    gambarIsi();
  });
}

async function gantiJudul(o) {
  const k = kolom({ nilai: o.judul, maxlength: 60, 'aria-label': tj('Judul baru') });
  if (!(await tanya({ judul: tj('Ganti judul obrolan'), isi: '', ya: tj('Simpan'), tambahan: k })) || !k.value.trim()) return;
  await kerjakan(null, async () => { await minta('PUT', 'asisten/obrolan/' + o.id, { judul: k.value.trim() }); await muatDaftar(); });
}

// ---- gambar ----

// Gambar dikecilkan di browser, karena modelnya hanya melihat versi kecil dan microSD tidak perlu menyimpan yang besar.
async function lampirkan(berkas) {
  if (!berkas) return;
  try {
    const b = await createImageBitmap(berkas), skala = Math.min(1, SISI / Math.max(b.width, b.height));
    const c = h('canvas', { width: Math.max(1, Math.round(b.width * skala)), height: Math.max(1, Math.round(b.height * skala)) }), g = c.getContext('2d');
    g.fillStyle = '#fff'; // JPEG tidak mengenal tembus pandang
    g.fillRect(0, 0, c.width, c.height);
    g.drawImage(b, 0, 0, c.width, c.height);
    gambar = c.toDataURL('image/jpeg', 0.82);
    gambarLampiran();
  } catch { kabar('gagal', tj('Gambar tidak bisa dibuka'), tj('Pakai berkas JPEG, PNG, atau WebP.')); }
}

// ---- suara ----

const kodeSuara = { id: 'id-ID', en: 'en-US' }[bahasa] || 'id-ID';
function ucapkan(teks) {
  window.speechSynthesis?.cancel();
  const u = new SpeechSynthesisUtterance(teks.replace(/[*#_`]/g, ''));
  u.lang = kodeSuara;
  u.voice = speechSynthesis.getVoices().find((v) => v.lang.replace('_', '-') === kodeSuara) || null;
  speechSynthesis.speak(u);
}

function tandaiMik(nyala) {
  mendengar = nyala;
  el('mik')?.setAttribute('aria-pressed', String(nyala));
}
function tambahTeks(s) {
  const k = el('tulis');
  if (!k || !s) return;
  k.value = (k.value.trim() + ' ' + s).trim();
  tinggikan(k);
  k.focus();
}
// tinggikan membuat kotaknya mengikuti panjang tulisan, sampai batas di gaya.css.
function tinggikan(k) {
  k.style.height = 'auto';
  k.style.height = k.scrollHeight + 2 + 'px';
}

function bicara() {
  if (mendengar) return void perekam?.stop();
  if (!isSecureContext) return void kabar('gagal', tj('Mikrofon butuh HTTPS'), tj('Browser hanya mengizinkan mikrofon di alamat https. Buka panel lewat HTTPS, lalu coba lagi.'), 12000);
  if (d.suara_lokal) return void rekam();
  const Pengenal = window.SpeechRecognition || window.webkitSpeechRecognition;
  if (!Pengenal) return void kabar('gagal', tj('Browser ini tidak bisa mengenali suara'), tj('Pakai Chrome, Edge, atau Safari, atau pilih suara di STB di setelan plugin ini.'), 12000);
  perekam = new Pengenal();
  perekam.lang = kodeSuara;
  perekam.onresult = (e) => tambahTeks([...e.results].slice(e.resultIndex).filter((r) => r.isFinal).map((r) => r[0].transcript).join(' '));
  perekam.onerror = (e) => { if (!['aborted', 'no-speech'].includes(e.error)) kabar('gagal', tj('Suara tidak terbaca'), tj('Periksa izin mikrofon dan sambungan internet perangkat ini.')); };
  perekam.onend = () => tandaiMik(false);
  perekam.start();
  tandaiMik(true);
}

// rekam mengambil suara untuk diubah menjadi teks oleh model suara di STB.
async function rekam() {
  if (jawaban.sibuk) return void kabar('gagal', tj('Asisten masih bekerja'), tj('Tunggu sampai selesai, atau hentikan dulu.'));
  if (!d.model.suara.siap) return void kabar('gagal', tj('Model suara belum diunduh'), tj('Unduh dulu di halaman ini.'));
  let aliran;
  try {
    aliran = await navigator.mediaDevices.getUserMedia({ audio: true });
  } catch { return void kabar('gagal', tj('Mikrofon tidak bisa dipakai'), tj('Izinkan mikrofon untuk halaman ini di browser, lalu coba lagi.')); }
  const potongan = [];
  perekam = new MediaRecorder(aliran);
  perekam.ondataavailable = (e) => potongan.push(e.data);
  const batas = setTimeout(() => perekam.state === 'recording' && perekam.stop(), DETIK_REKAM * 1000);
  perekam.onstop = () => {
    clearTimeout(batas);
    aliran.getTracks().forEach((t) => t.stop());
    tandaiMik(false);
    kerjakan(null, async () => {
      const t = await minta('POST', 'asisten/dengar', { suara: await keWAV(new Blob(potongan)) });
      jawaban = { sibuk: true, tahap: 'Mendengarkan rekaman' };
      gambarIsi();
      tunggu();
      const x = await ikuti(t.id, () => {});
      if (x.keadaan === 'gagal') throw new Error(tjs(x.galat));
      tambahTeks(x.hasil.teks);
    });
  };
  perekam.start();
  tandaiMik(true);
}

// keWAV mengubah rekaman menjadi WAV 16 kHz mono dalam base64, bentuk yang diminta model suara.
async function keWAV(blob) {
  const ac = new AudioContext(), asli = await ac.decodeAudioData(await blob.arrayBuffer());
  ac.close();
  const panjang = Math.ceil(Math.min(asli.duration, DETIK_REKAM) * 16000), oc = new OfflineAudioContext(1, panjang, 16000), s = oc.createBufferSource();
  s.buffer = asli;
  s.connect(oc.destination);
  s.start();
  const data = (await oc.startRendering()).getChannelData(0), b = new DataView(new ArrayBuffer(44 + data.length * 2));
  const kata = (di, t) => [...t].forEach((c, i) => b.setUint8(di + i, c.charCodeAt(0)));
  kata(0, 'RIFF'); b.setUint32(4, 36 + data.length * 2, true); kata(8, 'WAVEfmt ');
  b.setUint32(16, 16, true); b.setUint16(20, 1, true); b.setUint16(22, 1, true); b.setUint32(24, 16000, true); b.setUint32(28, 32000, true); b.setUint16(32, 2, true); b.setUint16(34, 16, true);
  kata(36, 'data'); b.setUint32(40, data.length * 2, true);
  data.forEach((v, i) => b.setInt16(44 + i * 2, Math.max(-1, Math.min(1, v)) * 32767, true));
  const u = new Uint8Array(b.buffer);
  let teks = '';
  for (let i = 0; i < u.length; i += 8192) teks += String.fromCharCode(...u.subarray(i, i + 8192));
  return btoa(teks);
}

// ---- halaman ----

function kartuUnduh(k, judul, ket) {
  const m = d.model[k];
  return !m.siap && h('div.catatan', null, ikon('unduh'), h('span', null, h('strong', null, judul), ' ' + ket), tombol(tj`Unduh ${ukuran(m.ukuran)}`, (e) => kerjakan(e.currentTarget, async () => {
    pantau(await minta('POST', 'asisten/unduh', { model: k }), (x) => { if (x.keadaan !== 'gagal' && el('isi')) location.reload(); });
  }), { jenis: 'utama' }));
}

function formulirTulis() {
  const pilihGambar = h('input', { type: 'file', accept: 'image/*', hidden: true, onchange: (e) => { lampirkan(e.currentTarget.files[0]); e.currentTarget.value = ''; } });
  const kotak = h('textarea', { id: 'as-tulis', rows: 1, maxlength: 1000, placeholder: tj('Tulis pesan'), 'aria-label': tj('Pesan untuk asisten'),
    oninput: (e) => tinggikan(e.currentTarget),
    // Di HP, Enter tetap membuat baris baru karena tidak ada Shift yang mudah ditekan.
    onkeydown: (e) => { if (e.key === 'Enter' && !e.shiftKey && !e.isComposing && !matchMedia('(pointer: coarse)').matches) { e.preventDefault(); kirim(); } },
    onpaste: (e) => { const f = [...e.clipboardData.files].find((x) => x.type.startsWith('image/')); if (f) { e.preventDefault(); lampirkan(f); } } });
  return h('form.as-tulis', { onsubmit: (e) => { e.preventDefault(); kirim(); } }, h('div.as-lampir', { id: 'as-lampir' }), kotak,
    h('div.as-baris', null, pilihGambar,
      h('button.bulat', { type: 'button', title: tj('Kirim gambar'), 'aria-label': tj('Kirim gambar'), onclick: () => pilihGambar.click() }, ikon('gambar')),
      h('button.bulat', { type: 'button', id: 'as-mik', title: tj('Bicara'), 'aria-label': tj('Bicara'), 'aria-pressed': 'false', onclick: bicara }, ikon('mik')),
      window.speechSynthesis && h('label.centang.kecil', null, h('input', { type: 'checkbox', checked: bacakan(), onchange: (e) => { ingat('asisten-bacakan', e.currentTarget.checked ? 'ya' : ''); if (!e.currentTarget.checked) speechSynthesis.cancel(); } }), tj('Bacakan jawaban')), h('button.tombol.utama', { type: 'submit', id: 'as-kirim' }, tj('Kirim'))));
}

const asisten = {
  judul: tj('Asisten'), ikon: 'asisten', plugin: 'asisten',
  muat: async () => {
    const x = await minta('GET', 'asisten');
    if (!el('isi')) { d = x; jawaban = x.jawaban; kini = null; } // halaman yang sudah terbuka mengurus datanya sendiri
    return x;
  },
  tampil: () => [
    kepala(tj('Asisten'), [tombol(tj('Obrolan baru'), () => buka(''), { ikon: 'tambah' }), h('a.tombol', { href: '#/katalog/' + d.id }, ikon('pengaturan'), tj('Setelan'))], tj`Model ${d.model.obrolan.nama}, berjalan di STB ini tanpa internet.`),
    h('div', { id: 'as-pita' }, pita()),
    kartuUnduh('obrolan', tj('Modelnya belum ada.'), tj('Diunduh sekali, lalu asisten bisa dipakai tanpa internet.')),
    d.suara_lokal && kartuUnduh('suara', tj('Model suaranya belum ada.'), tj('Dibutuhkan untuk mengubah suara menjadi teks di STB.')),
    h('div.as', null,
      h('aside.as-daftar', { id: 'as-laci' }, h('button.tombol.as-lipat', { type: 'button', 'aria-expanded': 'false', 'aria-controls': 'as-riwayat', onclick: () => laci(!el('laci').classList.contains('buka')) }, ikon('log'), tj('Riwayat obrolan')),
        h('div.as-riwayat', { id: 'as-riwayat' }, h('input', { type: 'search', placeholder: tj('Cari obrolan'), 'aria-label': tj('Cari obrolan'), nilai: cari, oninput: (e) => { cari = e.currentTarget.value; gambarDaftar(); } }), h('ul', { id: 'as-daftar' }))),
      h('section.as-ruang', null, h('div.as-isi', { id: 'as-isi', role: 'log', 'aria-label': tj('Obrolan') }), formulirTulis())),
  ],
  pasca: () => {
    if (el('isi').childElementCount) return;
    gambarDaftar();
    gambarIsi();
    gambarLampiran();
    if (jawaban.sibuk) { if (jawaban.id) buka(jawaban.id); tunggu(); }
    ingatkan();
  },
};

export const halamanAsisten = { asisten };
