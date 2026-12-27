// Siaran langsung, gerak kamera, dan bicara dua arah. Percakapannya dengan STB dijelaskan di langsung.go.
const $ = id => document.getElementById(id);
const Sumber = window.ManagedMediaSource || window.MediaSource; // iPhone hanya punya yang pertama

let pilihan = '', ws, ulang, video, antre = [], wadah, ms, terakhir = 0, mik, siapMik = false, ditahan = false, bicara = false, gerakKini, denyutGerak;

const kabar = (teks, jenis = '') => { $('siaran-ket').textContent = teks; $('siaran-ket').className = 'ket ' + jenis; };
const kabarAlat = (teks, jenis = '') => { $('alat-ket').textContent = teks; $('alat-ket').className = 'ket ' + jenis; };
const kirim = isi => { if (ws?.readyState === 1) ws.send(isi instanceof ArrayBuffer ? isi : JSON.stringify(isi)); };

function bersih() {
  antre = []; wadah = ms = null;
  if (video.src) { URL.revokeObjectURL(video.src); video.removeAttribute('src'); video.load(); }
}

function siapkan(codec) {
  const jenis = `video/mp4; codecs="${codec}"`;
  if (!Sumber?.isTypeSupported(jenis)) { putus(); kabar('Browser ini tidak bisa memutar gambar kamera. Coba Chrome, atau iPhone dengan iOS 17.1 ke atas.', 'galat'); return; }
  bersih();
  const ini = ms = new Sumber();
  video.disableRemotePlayback = true;
  video.src = URL.createObjectURL(ini);
  ini.addEventListener('sourceopen', () => {
    if (ini !== ms || wadah) return;
    wadah = ini.addSourceBuffer(jenis);
    wadah.addEventListener('updateend', dorong);
    dorong();
  });
}

// dorong memasukkan potongan yang sudah datang, membuang yang lama, dan menjaga supaya gambarnya tidak tertinggal.
function dorong() {
  if (!wadah || wadah.updating || ms.readyState !== 'open') return;
  try {
    const b = video.buffered, n = b.length;
    if (n) {
      const akhir = b.end(n - 1), telat = akhir - video.currentTime;
      if (video.currentTime < b.start(n - 1) || telat > 4) video.currentTime = Math.max(b.start(n - 1), akhir - 0.4);
      video.playbackRate = telat > 1.2 ? 1.1 : 1;
      if (video.paused && !document.hidden) video.play().catch(() => {});
      if (video.currentTime - b.start(0) > 30) { wadah.remove(0, video.currentTime - 10); return; }
    }
    if (antre.length) { const l = antre; antre = []; wadah.appendBuffer(new Uint8Array(gabung(l))); }
  } catch (e) { sambungLagi('Gambar terhenti, menyambung lagi…'); }
}

function gabung(l) {
  const out = new Uint8Array(l.reduce((n, x) => n + x.byteLength, 0));
  let i = 0;
  for (const x of l) { out.set(new Uint8Array(x), i); i += x.byteLength; }
  return out.buffer;
}

function putus() {
  clearTimeout(ulang);
  const lama = ws;
  ws = null;
  lama?.close();
  lepasGerak(); lepasBicara();
}

function sambungLagi(teks) {
  putus();
  kabar(teks, 'galat');
  ulang = setTimeout(sambung, 3000);
}

function sambung() {
  putus();
  if (!pilihan || document.hidden) return;
  kabar('Menyambung ke kamera…');
  const u = new URL('api/langsung', location.origin);
  u.protocol = u.protocol.replace('http', 'ws');
  u.searchParams.set('kamera', pilihan);
  const ini = ws = new WebSocket(u);
  ini.binaryType = 'arraybuffer';
  terakhir = Date.now();
  let galat = '';
  ini.onmessage = ({ data }) => {
    if (ini !== ws) return;
    terakhir = Date.now();
    if (typeof data !== 'string') { antre.push(data); dorong(); return; }
    const j = JSON.parse(data);
    if (j.codec) siapkan(j.codec);
    if (j.galat) galat = j.galat;
    if (j.gerak) kabarAlat('Gerak kamera: ' + j.gerak, 'galat');
    if (j.bicara === 'siap' && bicara) kabarAlat('Silakan bicara. Lepas tombolnya untuk mendengar.', 'baik');
    if (j.bicara === 'gagal') { lepasBicara(); kabarAlat('Bicara: ' + j.pesan, 'galat'); }
  };
  ini.onclose = () => { if (ini === ws) sambungLagi((galat ? 'Kamera: ' + galat : 'Sambungan ke STB terputus') + '. Mencoba lagi…'); };
}

function lepasGerak() {
  if (!gerakKini) return;
  gerakKini = null;
  clearInterval(denyutGerak);
  kirim({ gerak: 'henti' });
}

function mulaiGerak(arah) {
  lepasGerak();
  gerakKini = arah;
  kabarAlat('');
  kirim({ gerak: arah });
  denyutGerak = setInterval(() => kirim({ gerak: arah }), 1000);
}

function lepasBicara() {
  ditahan = false;
  if (!bicara) return;
  bicara = false;
  $('bicara').setAttribute('aria-pressed', 'false');
  kirim({ bicara: false });
  setTimeout(() => { if (!bicara) video.muted = $('suara').getAttribute('aria-pressed') !== 'true'; }, 450); // ekor ucapan tidak ikut terdengar balik
  kabarAlat('');
}

async function siapkanMik() {
  if (!window.isSecureContext || !navigator.mediaDevices) throw new Error('Browser hanya mengizinkan mikrofon di alamat https. Buka halaman ini lewat alamat internetnya: di AzzuraPanel, plugin CCTV, tekan Buka lewat internet.');
  let aliran;
  try { aliran = await navigator.mediaDevices.getUserMedia({ audio: { echoCancellation: true, noiseSuppression: true, autoGainControl: true } }); }
  catch (e) { throw new Error(e.name === 'NotAllowedError' ? 'Izin mikrofon ditolak. Izinkan mikrofon untuk halaman ini, lalu coba lagi.' : 'Mikrofon tidak bisa dipakai.'); }
  const c = new AudioContext();
  await c.audioWorklet.addModule('mik.js');
  const n = new AudioWorkletNode(c, 'mik', { numberOfOutputs: 0 });
  n.port.onmessage = ({ data }) => { if (bicara) kirim(data); };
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
  video.muted = true; // supaya suara kamera tidak tertangkap mikrofon dan berputar
  kabarAlat('Menyambung ke speaker kamera…');
  kirim({ bicara: true });
}

// tahan menjalankan sesuatu selama tombol ditekan, dengan sentuhan, mouse, atau papan ketik.
function tahan(t, mulai, selesai) {
  t.addEventListener('pointerdown', e => { if (e.button) return; e.preventDefault(); t.focus(); t.setPointerCapture(e.pointerId); mulai(); });
  for (const x of ['pointerup', 'pointercancel', 'lostpointercapture', 'blur']) t.addEventListener(x, selesai);
  t.addEventListener('keydown', e => { if (e.key !== ' ' && e.key !== 'Enter') return; e.preventDefault(); if (!e.repeat) mulai(); });
  t.addEventListener('keyup', e => { if (e.key === ' ' || e.key === 'Enter') selesai(); });
  t.addEventListener('contextmenu', e => e.preventDefault());
}

// pilihKamera dipanggil tiap kali daftar kamera yang tersimpan berubah.
export function pilihKamera(daftar) {
  $('siaran').hidden = !daftar.length;
  const p = $('pilih-kamera');
  p.replaceChildren(...daftar.map(k => new Option(k.name, k.name)));
  p.parentElement.hidden = daftar.length < 2;
  pilihan = daftar.some(k => k.name === pilihan) ? pilihan : daftar[0]?.name || '';
  p.value = pilihan;
  sambung();
}

export function pasang() {
  video = $('video');
  video.addEventListener('playing', () => kabar(''));
  $('pilih-kamera').onchange = e => { pilihan = e.target.value; bersih(); sambung(); };
  $('suara').onclick = () => {
    const nyala = $('suara').getAttribute('aria-pressed') !== 'true';
    $('suara').setAttribute('aria-pressed', String(nyala));
    video.muted = !nyala;
  };
  $('penuh').onclick = () => (video.requestFullscreen ? video.requestFullscreen() : video.webkitEnterFullscreen?.());
  for (const t of document.querySelectorAll('[data-arah]')) tahan(t, () => mulaiGerak(t.dataset.arah), lepasGerak);
  tahan($('bicara'), mulaiBicara, lepasBicara);
  document.addEventListener('visibilitychange', () => { if (document.hidden) putus(); else sambung(); });
  setInterval(() => { if (ws && Date.now() - terakhir > 15000) sambungLagi('Tidak ada gambar dari kamera, menyambung lagi…'); }, 3000);
}
