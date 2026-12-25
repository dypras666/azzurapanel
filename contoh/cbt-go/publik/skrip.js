// Halaman peserta. Soal dan jawaban disalin di perangkat, jadi ujian tetap bisa dikerjakan saat jaringan putus.
const KUNCI = 'cbt-go';
const isi = document.getElementById('isi');
const kabar = document.getElementById('kabar');
const tidur = (ms) => new Promise((r) => setTimeout(r, ms));
let s = JSON.parse(localStorage.getItem(KUNCI) || 'null');
let sekarang = 0;
let detak = 0;
let pewaktu = 0;
let perlu = false; // ada jawaban yang belum sampai ke server
let mengirim = false;

const catat = () => localStorage.setItem(KUNCI, JSON.stringify(s));
const buat = (tag, sifat = {}, ...anak) => {
  const e = Object.assign(document.createElement(tag), sifat);
  e.append(...anak);
  return e;
};

async function minta(jalur, badan) {
  const r = await fetch('/api/' + jalur, {
    method: badan ? 'POST' : 'GET', signal: AbortSignal.timeout(20000),
    headers: { ...(s ? { Authorization: 'Bearer ' + s.id } : {}), ...(badan ? { 'Content-Type': 'application/json' } : {}) },
    body: badan && JSON.stringify(badan),
  });
  const data = r.status === 204 ? {} : await r.json().catch(() => ({}));
  if (!r.ok) throw Object.assign(new Error(data.galat || 'server sedang bermasalah'), { kode: r.status });
  return data;
}
const pesan = (e) => (e.kode ? e.message : 'Server tidak terjangkau. Periksa jaringannya, lalu coba lagi.');

// Urutan soal berbeda untuk tiap peserta, tetapi selalu sama untuk nomor yang sama.
function urutan(nomor, n) {
  let h = 2166136261;
  for (const c of nomor) h = Math.imul(h ^ c.charCodeAt(0), 16777619);
  const l = Array.from({ length: n }, (_, i) => i);
  for (let i = n - 1; i > 0; i--) {
    h ^= h << 13; h ^= h >>> 17; h ^= h << 5;
    const j = (h >>> 0) % (i + 1);
    [l[i], l[j]] = [l[j], l[i]];
  }
  return l;
}

function layarMasuk(galat = '') {
  document.title = 'Ujian';
  kabar.textContent = '';
  const nomor = buat('input', { required: true, maxLength: 24, autocomplete: 'off', value: s?.nomor || '' });
  const nama = buat('input', { required: true, maxLength: 60, autocomplete: 'name', value: s?.nama || '' });
  const kelas = buat('input', { maxLength: 30, autocomplete: 'off', value: s?.kelas || '' });
  const tombol = buat('button', { className: 'utama', textContent: 'Mulai ujian' });
  const salah = buat('p', { className: 'galat', role: 'alert', textContent: galat });
  const f = buat('form', {}, buat('h1', { textContent: 'Masuk ujian' }),
    buat('label', { className: 'isian' }, 'Nomor peserta', nomor), buat('label', { className: 'isian' }, 'Nama', nama),
    buat('label', { className: 'isian' }, 'Kelas', kelas), salah, tombol);
  f.onsubmit = async (e) => {
    e.preventDefault();
    tombol.disabled = true;
    tombol.textContent = 'Menyiapkan soal…';
    try {
      const id = s?.id || [...crypto.getRandomValues(new Uint8Array(16))].map((b) => b.toString(16).padStart(2, '0')).join('');
      s = { id, nomor: nomor.value.trim(), nama: nama.value.trim(), kelas: kelas.value.trim() };
      catat();
      await sambung();
    } catch (g) {
      if (g.kode === 409) { s = null; localStorage.removeItem(KUNCI); }
      salah.textContent = pesan(g);
      tombol.disabled = false;
      tombol.textContent = 'Mulai ujian';
    }
  };
  isi.replaceChildren(f);
}

async function sambung() {
  const { id, nomor, nama, kelas } = s;
  const k = await minta('masuk', { id, nomor, nama, kelas });
  if (s.versi !== k.versi) { s.naskah = null; s.jawab = k.jawab; }
  s.versi = k.versi;
  s.nama = k.nama;
  s.akhir = Date.now() + k.sisa * 1000;
  s.jawab ||= k.jawab;
  if (k.hasil) { s.hasil = k.hasil; catat(); return layarHasil(); }
  s.naskah ||= await minta('soal');
  catat();
  perlu = s.jawab !== k.jawab;
  layarUjian();
}

function layarUjian() {
  const { soal, judul } = s.naskah;
  document.getElementById('judul').textContent = document.title = judul;
  const urut = urutan(s.nomor, soal.length);
  const waktu = buat('span', { className: 'waktu' });
  const letak = buat('span', { className: 'redup' });
  const kotak = buat('fieldset');
  const mundur = buat('button', { textContent: 'Sebelumnya' });
  const maju = buat('button', { className: 'utama' });
  const peta = buat('nav', { className: 'peta', ariaLabel: 'Nomor soal' });
  const selesai = buat('button', { textContent: 'Kumpulkan jawaban' });
  const ket = buat('span', { className: 'redup' });
  const tombol = urut.map((_, i) => buat('button', { textContent: i + 1, onclick: () => buka(i) }));
  peta.append(...tombol);

  const segar = () => {
    const kosong = [...s.jawab].filter((h) => h === '-').length;
    ket.textContent = kosong ? `${kosong} soal belum dijawab` : 'Semua soal sudah dijawab';
    tombol.forEach((t, i) => {
      const ada = s.jawab[urut[i]] !== '-';
      t.classList.toggle('isi', ada);
      t.ariaLabel = `Soal ${i + 1}, ${ada ? 'sudah' : 'belum'} dijawab`;
      if (i === sekarang) t.setAttribute('aria-current', 'true'); else t.removeAttribute('aria-current');
    });
  };
  const buka = (i) => {
    sekarang = i;
    const n = urut[i];
    letak.textContent = `Soal ${i + 1} dari ${soal.length}`;
    kotak.replaceChildren(buat('legend', { className: 'tanya', textContent: soal[n].tanya }), ...soal[n].pilihan.map((p, x) => {
      const h = String.fromCharCode(65 + x);
      return buat('label', { className: 'pilihan' }, buat('input', {
        type: 'radio', name: 'jawab', checked: s.jawab[n] === h,
        onchange: () => { s.jawab = s.jawab.slice(0, n) + h + s.jawab.slice(n + 1); catat(); perlu = true; jadwal(); segar(); },
      }), p);
    }));
    mundur.disabled = i === 0;
    maju.textContent = 'Berikutnya';
    maju.disabled = i === soal.length - 1;
    segar();
  };
  mundur.onclick = () => buka(sekarang - 1);
  maju.onclick = () => buka(sekarang + 1);
  selesai.onclick = () => {
    const kosong = [...s.jawab].filter((h) => h === '-').length;
    if (confirm((kosong ? `${kosong} soal belum dijawab. ` : '') + 'Kumpulkan sekarang? Jawaban tidak bisa diubah lagi.')) kumpulkan();
  };
  isi.replaceChildren(buat('div', { className: 'baris' }, letak, waktu), kotak, buat('div', { className: 'baris' }, mundur, maju), peta, buat('div', { className: 'baris' }, ket, selesai));
  buka(Math.min(sekarang, soal.length - 1));

  clearInterval(detak);
  const hitung = () => {
    const d = Math.max(0, Math.round((s.akhir - Date.now()) / 1000));
    waktu.textContent = [d / 3600, (d / 60) % 60, d % 60].map((x) => String(Math.floor(x)).padStart(2, '0')).join(':');
    waktu.classList.toggle('genting', d < 300);
    if (d === 0) kumpulkan();
  };
  hitung();
  if (!mengirim) detak = setInterval(hitung, 1000);
  if (perlu) jadwal(); else kabar.textContent = s.nama;
}

// Jawaban dikabarkan ke server paling sering tiap 15 detik, dengan jeda acak supaya perangkat tidak serempak.
function jadwal() {
  kabar.textContent = 'Tersimpan di perangkat';
  if (!pewaktu && !mengirim) pewaktu = setTimeout(kabari, 12000 + Math.random() * 6000);
}
async function kabari() {
  pewaktu = 0;
  if (mengirim || !perlu) return;
  const dikirim = s.jawab;
  try {
    await minta('simpan', { jawab: dikirim });
    if (perlu = s.jawab !== dikirim) jadwal(); else kabar.textContent = 'Tersimpan di server';
  } catch (g) {
    if (g.kode === 401) return keluar('Ujian ini sudah dilepas dari perangkat ini.');
    if (g.kode === 409 || g.kode === 410) return kumpulkan();
    jadwal();
    kabar.textContent = 'Jaringan putus, jawaban aman di perangkat';
  }
}

async function kumpulkan() {
  if (mengirim) return;
  mengirim = true;
  clearInterval(detak);
  clearTimeout(pewaktu);
  pewaktu = 0;
  const ket = buat('p', { role: 'status', textContent: 'Jangan tutup halaman ini.' });
  isi.replaceChildren(buat('h1', { textContent: 'Mengirim jawaban…' }), ket);
  for (let coba = 0; ; coba++) {
    try {
      s.hasil = await minta('kirim', { jawab: s.jawab });
      break;
    } catch (g) {
      if (g.kode === 401) { mengirim = false; return keluar('Ujian ini sudah dilepas dari perangkat ini.'); }
      ket.textContent = 'Belum terkirim. Jawaban aman di perangkat dan dikirim lagi otomatis. Jangan tutup halaman ini.';
      await tidur(Math.min(20000, 1000 * 2 ** coba) * (0.5 + Math.random()));
    }
  }
  mengirim = false;
  catat();
  layarHasil();
}

function layarHasil() {
  clearInterval(detak);
  const { nilai, benar, jumlah } = s.hasil;
  kabar.textContent = s.nama;
  isi.replaceChildren(buat('h1', { textContent: 'Jawaban sudah diterima' }), buat('p', { className: 'nilai', textContent: nilai }),
    buat('p', { textContent: `Benar ${benar} dari ${jumlah} soal.` }), buat('button', { textContent: 'Keluar', onclick: () => keluar() }));
}

function keluar(galat) {
  clearInterval(detak);
  s = null;
  sekarang = 0;
  perlu = false;
  localStorage.removeItem(KUNCI);
  layarMasuk(galat);
}

if (s?.hasil) layarHasil();
else if (s) sambung().catch((g) => (s?.naskah && s.jawab && (!g.kode || g.kode >= 500) ? layarUjian() : layarMasuk(pesan(g))));
else layarMasuk();
