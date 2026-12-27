// Halaman pengaturan plugin CCTV. Nama kamera datang dari jaringan, jadi semua teks dipasang lewat textContent.
import { pasang, pilihKamera } from './langsung.js';

const $ = id => document.getElementById(id);
let kamera = [], berubah = false;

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
  const f = $('kamera');
  f.replaceChildren();
  if (!kamera.length) { f.append(el('p', { className: 'ket' }, 'Belum ada kamera. Tekan Cari kamera.')); if (!berubah) return; }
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
  f.append(el('button', { type: 'submit', id: 'simpan', disabled: !berubah }, 'Simpan'), el('p', { id: 'pesan', className: 'ket' }));
  $('pesan').setAttribute('role', 'status');
  tampilStatus(status);
}

function tandai() {
  berubah = true;
  if ($('simpan')) $('simpan').disabled = false;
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
    if (!berubah && JSON.stringify(k.kamera) !== JSON.stringify(kamera)) { kamera = k.kamera; tampilKamera(k.status); pilihKamera(kamera); } else tampilStatus(k.status);
    $('kode').textContent = k.kode;
    if (k.galat_konektor) kabar($('tv'), 'Konektor TV tidak menyala: ' + k.galat_konektor, 'galat');
    else kabar($('tv'), k.nonton ? k.nonton + ' tayangan sedang lewat STB' : 'Belum ada TV yang menonton lewat STB');
    const batas = [k.hari && 'disimpan ' + k.hari + ' hari', k.maks_gb && 'paling banyak ' + k.maks_gb + ' GB'].filter(Boolean).join(', ');
    $('ringkas').textContent = `Rekaman ${ukuran(k.rekaman)}${batas ? ' (' + batas + ')' : ''}. Sisa penyimpanan ${ukuran(k.sisa)} dari ${ukuran(k.total)}.`;
  } catch (e) { $('ringkas').textContent = e.masuk ? e.message : 'Belum tersambung ke STB: ' + e.message; }
}

async function tampilRekaman() {
  const p = $('tanggal'), r = await minta('GET', 'api/rekaman?tanggal=' + encodeURIComponent(p.value));
  p.replaceChildren(...r.hari.map(h => el('option', { value: h, selected: h === r.tanggal }, h)));
  p.disabled = !r.hari.length;
  $('rekaman').replaceChildren(...(r.berkas.length ? r.berkas.map(b => {
    const [nama, , jam] = b.letak.split('/');
    return el('li', {}, el('span', {}, `${jam.slice(0, 8).replaceAll('-', ':')} · ${nama} · ${ukuran(b.ukuran)}`),
      el('a', { href: 'rekaman/' + b.letak.split('/').map(encodeURIComponent).join('/') }, 'Unduh'));
  }) : [el('li', { className: 'ket' }, 'Belum ada rekaman.')]));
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
$('kamera').onsubmit = async e => {
  e.preventDefault();
  $('simpan').disabled = true;
  try {
    await minta('PUT', 'api/kamera', kamera);
    berubah = false;
    kamera = [];
    await segarkan();
    if ($('pesan')) kabar($('pesan'), 'Tersimpan', 'baik');
  } catch (x) { kabar($('pesan'), x.message, 'galat'); $('simpan').disabled = false; }
};
$('ganti').onclick = async () => {
  if (!confirm('Semua TV harus memasukkan kode yang baru. Ganti kode?')) return;
  try { await minta('POST', 'api/kode'); } catch (e) { kabar($('tv'), e.message, 'galat'); return; }
  segarkan();
};
$('keluar').onclick = async () => {
  try { await minta('POST', 'api/keluar'); location.reload(); } catch (e) { kabar($('keluar-ket'), e.message, 'galat'); }
};
$('tanggal').onchange = () => tampilRekaman().catch(() => {});

pasang();
tampilKamera();
segarkan();
tampilRekaman().catch(() => {});
setInterval(() => { if (!document.hidden) segarkan(); }, 5000);
