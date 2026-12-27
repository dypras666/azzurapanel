// Halaman pengaturan plugin CCTV. Nama kamera datang dari jaringan, jadi semua teks dipasang lewat textContent.
import { aturKamera, aturStatus, pasang, tampilkan } from './langsung.js';

const $ = id => document.getElementById(id);
let kamera = [], berubah = false, dimuat = false, berkas = [];

const el = (nama, sifat = {}, ...isi) => {
  const e = Object.assign(document.createElement(nama), sifat);
  e.append(...isi.filter(x => x != null));
  return e;
};
const ukuran = n => n >= 2 ** 30 ? (n / 2 ** 30).toFixed(1) + ' GB' : (n / 2 ** 20).toFixed(1) + ' MB';

async function minta(cara, alamat, isi) {
  const r = await fetch(new URL(alamat, location.origin), { // origin tidak memuat sandi, walau halamannya dibuka dengan http://nama:sandi@...
     method: cara, ...(isi && { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(isi) }) });
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw Object.assign(new Error(j.galat || 'STB menjawab ' + r.status), { masuk: r.status === 401 });
  return j;
}

function kabar(e, teks, jenis = '') { e.textContent = teks; e.className = 'ket ' + jenis; }

function tampilKamera(status = {}) {
  const f = $('isian');
  f.replaceChildren();
  if (!kamera.length) { f.append(el('p', { className: 'ket' }, dimuat ? 'Belum ada kamera. Tekan Cari kamera.' : 'Memuat…')); if (!berubah) return; }
  kamera.forEach((k, i) => {
    const isian = (judul, nama, sifat = {}) => {
      const x = el('input', { value: k[nama] || '', autocomplete: 'off', ...sifat });
      x.oninput = () => { k[nama] = sifat.type === 'number' ? Number(x.value) : x.value; tandai(); };
      return el('label', {}, judul, x);
    };
    const saklar = (judul, nama) => {
      const x = el('input', { type: 'checkbox', checked: !!k[nama] });
      x.onchange = () => { k[nama] = x.checked; tandai(); };
      return el('label', { className: 'saklar' }, x, judul);
    };
    const s = el('p', { className: 'ket' });
    s.dataset.kamera = k.name;
    f.append(el('fieldset', {}, el('legend', {}, k.name || 'Kamera baru'), s,
      isian('Nama', 'name', { maxLength: 60 }),
      isian('Alamat RTSP', 'url', { placeholder: 'rtsp://admin:@192.168.1.20:554/live/ch00_0', spellcheck: false }),
      saklar('Rekam ke STB', 'rekam'),
      el('details', {}, el('summary', {}, 'Setelan lain'),
        isian('Port ONVIF (untuk menggerakkan kamera)', 'onvifPort', { type: 'number', min: 1, max: 65535 }),
        isian('ID perangkat V380', 'deviceId', { type: 'number', min: 0 }),
        isian('Sandi perangkat V380 (untuk bicara lewat kamera)', 'devicePassword', { type: 'password', autocomplete: 'new-password' }),
        saklar('Balik arah kiri dan kanan', 'flipX')),
      el('button', { type: 'button', className: 'polos', onclick: () => { kamera.splice(i, 1); tandai(); tampilKamera(); } }, 'Hapus kamera')));
  });
  f.append(el('div', { id: 'simpanan', hidden: !berubah }, el('button', { type: 'submit', id: 'simpan' }, 'Simpan'), el('p', { id: 'pesan', className: 'ket' }, 'Ada perubahan yang belum disimpan.')));
  $('pesan').setAttribute('role', 'status');
  tampilStatus(status);
}

function tandai() {
  berubah = true;
  if (!$('simpanan')) return;
  $('simpanan').hidden = $('simpan').disabled = false;
  kabar($('pesan'), 'Ada perubahan yang belum disimpan.');
}

// tanya menggantikan confirm bawaan browser. Batal dan Escape dianggap tidak.
function tanya(teks, ya) {
  const d = $('d-tanya');
  $('tanya').textContent = teks;
  $('tanya-ya').textContent = ya;
  d.returnValue = '';
  d.showModal();
  return new Promise(r => { d.onclose = () => r(d.returnValue === 'ya'); });
}

function tampilStatus(status) {
  for (const s of document.querySelectorAll('[data-kamera]')) {
    const x = status[s.dataset.kamera];
    if (!x) kabar(s, 'Tidak direkam');
    else if (x.status === 'merekam') kabar(s, 'Merekam', 'baik');
    else if (x.status === 'gagal') kabar(s, 'Mencoba lagi: ' + x.pesan, 'galat');
    else kabar(s, 'Menyambung…');
  }
}

async function segarkan() {
  try {
    const k = await minta('GET', 'api/keadaan');
    $('gangguan').hidden = true;
    aturStatus(k.status);
    if (!berubah && (!dimuat || JSON.stringify(k.kamera) !== JSON.stringify(kamera))) { dimuat = true; kamera = k.kamera; tampilKamera(k.status); aturKamera(kamera); } else tampilStatus(k.status);
    $('kode').textContent = k.kode;
    if (k.galat_konektor) kabar($('tv'), 'Konektor TV tidak menyala: ' + k.galat_konektor, 'galat');
    else kabar($('tv'), k.nonton ? k.nonton + ' tayangan sedang lewat STB' : 'Belum ada TV yang menonton lewat STB');
    const batas = [k.hari && 'disimpan ' + k.hari + ' hari', k.maks_gb && 'paling banyak ' + k.maks_gb + ' GB'].filter(Boolean).join(', ');
    $('ringkas').textContent = `Rekaman ${ukuran(k.rekaman)}${batas ? ' (' + batas + ')' : ''}. Sisa penyimpanan ${ukuran(k.sisa)} dari ${ukuran(k.total)}.`;
  } catch (e) {
    const teks = e.masuk ? e.message : 'Belum tersambung ke STB. Mencoba lagi…';
    if ($('gangguan').hidden || $('gangguan').textContent !== teks) $('gangguan').textContent = teks;
    $('gangguan').hidden = false;
  }
}

async function muatRekaman() {
  const p = $('tanggal');
  try {
    const r = await minta('GET', 'api/rekaman?tanggal=' + encodeURIComponent(p.value));
    p.replaceChildren(...r.hari.map(h => el('option', { value: h, selected: h === r.tanggal }, new Date(h + 'T12:00').toLocaleDateString('id', { weekday: 'short', day: 'numeric', month: 'short' }))));
    p.disabled = !r.hari.length;
    berkas = r.berkas.map(b => { const [nama, , jam] = b.letak.split('/'); return { ...b, nama, jam: jam.slice(0, 5).replace('-', '.') }; });
    const k = $('rekaman-kamera'), lama = k.value, l = [...new Set(berkas.map(b => b.nama))].sort();
    k.replaceChildren(...l.map(n => el('option', { value: n, selected: n === lama }, n)));
    k.disabled = !l.length;
    tampilRekaman();
  } catch (e) { $('jadwal').replaceChildren(el('p', { className: 'galat' }, 'Daftar rekaman tidak bisa dimuat: ' + e.message)); }
}

// tampilRekaman menyusun rekaman satu kamera menjadi satu baris tiap jam, jam terbaru di atas.
function tampilRekaman() {
  const jam = new Map();
  for (const b of berkas) if (b.nama === $('rekaman-kamera').value) {
    const j = b.jam.slice(0, 2);
    jam.set(j, [b, ...(jam.get(j) || [])]);
  }
  $('jadwal').replaceChildren(...(jam.size ? [...jam].map(([j, l]) => el('div', { className: 'jam' }, el('h3', {}, j), el('div', {}, ...l.map(b => {
    const teks = `Unduh ${b.nama} pukul ${b.jam}, ${ukuran(b.ukuran)}`;
    return el('a', { href: 'rekaman/' + b.letak.split('/').map(encodeURIComponent).join('/'), title: teks, ariaLabel: teks }, b.jam);
  }))) ) : [el('p', {}, 'Belum ada rekaman. Nyalakan “Rekam ke STB” di halaman Kamera.')]));
}

// buka menampilkan halaman menurut tanda pagar di alamatnya.
function buka() {
  const hal = ['rekaman', 'kamera', 'perangkat'].find(h => location.hash === '#' + h) || 'tonton';
  document.body.dataset.hal = hal;
  for (const s of document.querySelectorAll('main > section')) s.hidden = s.id !== 'hal-' + hal;
  for (const a of document.querySelectorAll('nav a')) if (a.hash === '#' + hal) a.setAttribute('aria-current', 'page'); else a.removeAttribute('aria-current');
  scrollTo(0, 0);
  tampilkan(hal === 'tonton');
  if (hal === 'rekaman') muatRekaman();
}

$('cari').onclick = async () => {
  $('cari').disabled = true;
  $('hasil').replaceChildren();
  kabar($('hasil-ket'), 'Mencari di jaringan rumah, sekitar 15 detik…');
  try {
    const r = await minta('POST', 'api/cari');
    kabar($('hasil-ket'), (r.temuan.length ? r.temuan.length + ' perangkat ditemukan.' : 'Tidak ada kamera yang menjawab. Pastikan kamera menyala dan satu jaringan dengan STB.') + (r.peringatan ? ' ' + r.peringatan : ''), r.peringatan ? 'galat' : '');
    $('hasil').replaceChildren(...r.temuan.map(t => {
      const ada = kamera.some(k => t.deviceId && k.deviceId === t.deviceId || k.url.includes('@' + t.ip + ':') || k.url.includes('//' + t.ip + ':'));
      const jenis = t.v380 ? 'V380' + (t.deviceId ? ', ID ' + t.deviceId : '') : t.url ? 'ONVIF' : 'port RTSP ' + t.rtspPort + ' terbuka, belum tentu kamera';
      return el('li', {}, el('span', {}, `${t.nama || 'Perangkat'} · ${t.ip} (${jenis})`),
        el('button', { type: 'button', disabled: ada, onclick: e => {
          e.target.disabled = true;
          let nama = t.nama || 'Kamera';
          for (let n = 2; kamera.some(k => k.name.toLowerCase() === nama.toLowerCase()); n++) nama = (t.nama || 'Kamera') + ' ' + n;
          kamera.push({ name: nama, url: t.url || `rtsp://admin:@${t.ip}:${t.rtspPort}/`, onvifPort: t.onvifPort || 8899, flipX: false, deviceId: t.deviceId, devicePassword: '', rekam: true });
          tandai(); tampilKamera();
        } }, ada ? 'Sudah ada' : 'Tambahkan'));
    }));
  } catch (e) { kabar($('hasil-ket'), e.message, 'galat'); }
  $('cari').disabled = false;
};
$('tambah').onclick = () => {
  kamera.push({ name: 'Kamera ' + (kamera.length + 1), url: 'rtsp://', onvifPort: 8899, flipX: false, deviceId: 0, devicePassword: '', rekam: true });
  tandai(); tampilKamera();
};
$('isian').onsubmit = async e => {
  e.preventDefault();
  $('simpan').disabled = true;
  try {
    await minta('PUT', 'api/kamera', kamera);
    berubah = dimuat = false;
    await segarkan();
    kabar($('hasil-ket'), 'Tersimpan.', 'baik');
  } catch (x) { kabar($('pesan'), x.message, 'galat'); $('simpan').disabled = false; }
};
$('ganti').onclick = async () => {
  if (!await tanya('Semua TV harus memasukkan kode yang baru. Ganti kode?', 'Ganti kode')) return;
  try { await minta('POST', 'api/kode'); } catch (e) { kabar($('tv'), e.message, 'galat'); return; }
  segarkan();
};
$('keluar').onclick = async () => {
  if (!await tanya('Semua perangkat, termasuk yang ini, harus masuk lagi lewat AzzuraPanel.', 'Keluarkan semua')) return;
  try { await minta('POST', 'api/keluar'); location.reload(); } catch (e) { kabar($('keluar-ket'), e.message, 'galat'); }
};
$('tanggal').onchange = muatRekaman;
$('rekaman-kamera').onchange = tampilRekaman;
$('kosong').append(el('span', {}, 'Belum ada kamera. ', el('a', { href: '#kamera' }, 'Cari kamera di rumah')));

pasang();
tampilKamera();
buka();
window.addEventListener('hashchange', buka);
segarkan();
setInterval(() => { if (!document.hidden) segarkan(); }, 5000);
