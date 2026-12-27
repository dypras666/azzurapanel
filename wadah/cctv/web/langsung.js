// Dinding kamera dan kendalinya. Gerak, bicara, dan suara selalu untuk kamera yang dipilih.
import { Tayangan } from './tayangan.js';
import { kisi, utama } from './susun.js';

const $ = id => document.getElementById(id);
const ingat = JSON.parse(localStorage.getItem('dinding') || '{}'); // susunan terakhir di perangkat ini
let nama = [], status = {}, mode = ingat.mode || 'gabung', sembunyi = new Set(ingat.sembunyi), pilihan = ingat.pilihan, dibuka = false;
let dengar = false, mik, siapMik = false, ditahan = false, bicara = false, gerakKini, denyutGerak;
const tayang = new Map();

const simpan = () => localStorage.setItem('dinding', JSON.stringify({ mode, pilihan, sembunyi: [...sembunyi] }));
const kini = () => tayang.get(pilihan);
const kabarAlat = (teks, jenis = '') => { $('alat-ket').textContent = teks; $('alat-ket').className = 'ket ' + jenis; };
const kabarBiasa = () => kabarAlat({ merekam: 'Merekam', gagal: 'Rekaman terhenti, mencoba lagi' }[status[pilihan]?.status] || '', status[pilihan]?.status === 'gagal' ? 'galat' : '');

// terlihat adalah kamera yang sedang di dinding, menurut urutannya.
function terlihat() {
  if (!nama.length) return [];
  if (mode === 'satu') return pilihan ? [pilihan] : [];
  const l = nama.filter(n => !sembunyi.has(n));
  return mode === 'utama' ? [pilihan, ...l.filter(n => n !== pilihan)] : l;
}

function gambar() {
  const banyak = nama.length > 1;
  if (nama.length && (mode !== 'satu' && sembunyi.has(pilihan) || !nama.includes(pilihan))) pilihan = nama.find(n => mode === 'satu' || !sembunyi.has(n));
  const l = dibuka && !document.hidden ? terlihat() : [];
  for (const [n, t] of tayang) if (!l.includes(n)) { if (n === pilihan || bicara) lepas(); t.buang(); tayang.delete(n); }
  for (const n of l) if (!tayang.has(n)) {
    const t = new Tayangan(n, { pilih: () => pilih(n), kabar: terima });
    tayang.set(n, t);
    $('dinding').append(t.kotak);
  }
  $('kendali').hidden = !nama.length;
  $('mode').hidden = $('pilih').hidden = !banyak;
  $('pilih').hidden ||= mode === 'satu';
  for (const t of $('mode').children) t.setAttribute('aria-pressed', String(t.dataset.mode === mode));
  $('deret').hidden = !banyak || mode !== 'satu';
  $('deret').replaceChildren(...nama.map(n => {
    const t = Object.assign(document.createElement('button'), { type: 'button', className: 'polos', textContent: n, onclick: () => { pilih(n); $('deret').children[nama.indexOf(n)].focus(); } });
    t.setAttribute('aria-pressed', String(n === pilihan));
    return t;
  }));
  $('terpilih').textContent = pilihan || '';
  $('terpilih').hidden = !$('deret').hidden; // namanya sudah terlihat di deretan
  $('dinding').classList.toggle('banyak', l.length > 1);
  for (const [n, t] of tayang) t.tombol.setAttribute('aria-pressed', String(n === pilihan));
  bunyikan();
  tata();
}

function tata() {
  const l = terlihat(), { clientWidth: W, clientHeight: H } = $('dinding');
  if (!l.length || !W || !H) return;
  (mode === 'utama' ? utama : kisi)(l.length, W, H).forEach((k, i) => {
    const t = tayang.get(l[i]);
    if (t) Object.assign(t.kotak.style, { left: k.x + 'px', top: k.y + 'px', width: k.w + 'px', height: k.h + 'px' });
  });
}

function pilih(n) {
  if (n === pilihan) return;
  lepas();
  pilihan = n;
  simpan();
  kabarBiasa();
  gambar();
}

function bunyikan() { for (const [n, t] of tayang) t.video.muted = !dengar || bicara || n !== pilihan; }

function terima(t, j) {
  if (t !== kini()) return;
  if (j.putus) lepas();
  if (j.gerak) kabarAlat('Gerak kamera: ' + j.gerak, 'galat');
  if (j.bicara === 'siap' && bicara) kabarAlat('Silakan bicara. Lepas tombolnya untuk mendengar.', 'baik');
  if (j.bicara === 'gagal') { lepasBicara(); kabarAlat('Bicara: ' + j.pesan, 'galat'); }
}

function lepas() { lepasGerak(); lepasBicara(); }

function lepasGerak() {
  if (!gerakKini) return;
  gerakKini.classList.remove('jalan');
  gerakKini = null;
  clearInterval(denyutGerak);
  kini()?.kirim({ gerak: 'henti' });
}

function mulaiGerak(tombol) {
  lepasGerak();
  gerakKini = tombol;
  tombol.classList.add('jalan');
  kabarBiasa();
  const kirim = () => kini()?.kirim({ gerak: tombol.dataset.arah });
  kirim();
  denyutGerak = setInterval(kirim, 1000);
}

function lepasBicara() {
  ditahan = false;
  if (!bicara) return;
  kini()?.kirim({ bicara: false });
  $('bicara').setAttribute('aria-pressed', 'false');
  bicara = false;
  setTimeout(bunyikan, 450); // ekor ucapan tidak ikut terdengar balik
  kabarBiasa();
}

async function siapkanMik() {
  if (!window.isSecureContext || !navigator.mediaDevices) throw new Error('Browser hanya mengizinkan mikrofon di alamat https. Di AzzuraPanel, plugin CCTV, tekan Buka lewat internet.');
  let aliran;
  try { aliran = await navigator.mediaDevices.getUserMedia({ audio: { echoCancellation: true, noiseSuppression: true, autoGainControl: true } }); }
  catch (e) { throw new Error(e.name === 'NotAllowedError' ? 'Izin mikrofon ditolak. Izinkan mikrofon untuk halaman ini, lalu coba lagi.' : 'Mikrofon tidak bisa dipakai.'); }
  const c = new AudioContext();
  await c.audioWorklet.addModule('mik.js');
  const n = new AudioWorkletNode(c, 'mik', { numberOfOutputs: 0 });
  n.port.onmessage = ({ data }) => { if (bicara) kini()?.kirim(data); };
  c.createMediaStreamSource(aliran).connect(n);
  return c;
}

async function mulaiBicara() {
  ditahan = true;
  if (bicara || siapMik) return;
  if (!mik) {
    kabarAlat('Menyiapkan mikrofon…');
    siapMik = true;
    try { mik = await siapkanMik(); } catch (e) { kabarAlat(e.message, 'galat'); return; } finally { siapMik = false; }
    if (!ditahan) { kabarAlat('Mikrofon siap. Tahan tombolnya lagi untuk bicara.', 'baik'); return; } // pertanyaan izin memutus tahanan tombol
  }
  bicara = true;
  mik.resume();
  $('bicara').setAttribute('aria-pressed', 'true');
  bunyikan(); // supaya suara kamera tidak tertangkap mikrofon dan berputar
  kabarAlat('Menyambung ke speaker kamera…');
  kini()?.kirim({ bicara: true });
}

// tahan menjalankan sesuatu selama tombol ditekan, dengan sentuhan, mouse, atau papan ketik.
function tahan(t, mulai, selesai) {
  t.addEventListener('pointerdown', e => { if (e.button) return; e.preventDefault(); t.focus(); t.setPointerCapture(e.pointerId); mulai(); });
  for (const x of ['pointerup', 'pointercancel', 'lostpointercapture', 'blur']) t.addEventListener(x, selesai);
  t.addEventListener('keydown', e => { if (e.key !== ' ' && e.key !== 'Enter') return; e.preventDefault(); if (!e.repeat) mulai(); });
  t.addEventListener('keyup', e => { if (e.key === ' ' || e.key === 'Enter') selesai(); });
  t.addEventListener('contextmenu', e => e.preventDefault());
}

function isiDaftarPilih() {
  const l = nama.map(n => {
    const x = Object.assign(document.createElement('input'), { type: 'checkbox', checked: !sembunyi.has(n) });
    x.onchange = () => { if (x.checked) sembunyi.delete(n); else sembunyi.add(n); simpan(); kunci(); gambar(); kabarBiasa(); };
    const j = Object.assign(document.createElement('label'), { className: 'saklar' });
    j.append(x, n);
    return j;
  });
  const kunci = () => { const nyala = l.filter(j => j.firstChild.checked); for (const j of l) j.firstChild.disabled = nyala.length === 1 && j === nyala[0]; }; // paling sedikit satu
  kunci();
  $('daftar-pilih').replaceChildren(...l);
}

// aturKamera dipanggil tiap kali daftar kamera yang tersimpan berubah.
export function aturKamera(daftar) {
  for (const t of tayang.values()) t.buang(); // alamatnya mungkin ikut berubah
  tayang.clear();
  nama = daftar.map(k => k.name);
  sembunyi = new Set([...sembunyi].filter(n => nama.includes(n)));
  if (sembunyi.size === nama.length) sembunyi.clear();
  $('kosong').hidden = nama.length > 0;
  gambar();
  kabarBiasa();
}

export function aturStatus(s) {
  const lama = status[pilihan]?.status;
  status = s;
  if (s[pilihan]?.status !== lama && !bicara && !siapMik) kabarBiasa();
}

// tampilkan menyambung kamera hanya selama halaman Tonton dibuka, supaya kuota HP tidak terpakai percuma.
export function tampilkan(ya) {
  if (dibuka === ya) return;
  dibuka = ya;
  if (!ya) lepas();
  gambar();
}

export function pasang() {
  for (const t of $('mode').children) t.onclick = () => { mode = t.dataset.mode; gambar(); simpan(); };
  $('pilih').onclick = () => { isiDaftarPilih(); $('d-pilih').showModal(); };
  $('suara').onclick = () => {
    dengar = !dengar;
    $('suara').setAttribute('aria-pressed', String(dengar));
    bunyikan();
  };
  $('penuh').onclick = () => { // iPhone hanya bisa memenuhkan satu video
    if ($('dinding').requestFullscreen) $('dinding').requestFullscreen().catch(() => {});
    else kini()?.video.webkitEnterFullscreen?.();
  };
  for (const t of document.querySelectorAll('[data-arah]')) tahan(t, () => mulaiGerak(t), lepasGerak);
  tahan($('bicara'), mulaiBicara, lepasBicara);
  document.addEventListener('visibilitychange', gambar);
  new ResizeObserver(tata).observe($('dinding'));
}
