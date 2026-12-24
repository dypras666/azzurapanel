// Halaman guru: memantau siapa yang sudah mengunduh dan mengirim, mengganti soal, dan mengunduh hasil.
// Sandinya hanya disimpan selama tab ini terbuka.

const h = (tag, atribut = {}, ...anak) => {
  const [nama, ...kelas] = tag.split('.');
  const e = document.createElement(nama || 'div');
  if (kelas.length) e.className = kelas.join(' ');
  for (const [k, v] of Object.entries(atribut)) {
    if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
    else if (v === true) e.setAttribute(k, '');
    else if (v !== false && v != null) e.setAttribute(k, v);
  }
  e.append(...anak.flat().filter((x) => x != null && x !== false));
  return e;
};

const layar = document.getElementById('layar');
const lencana = document.getElementById('jaringan');
let sandi = sessionStorage.getItem('sandi-guru') || '';
let detak = 0;

async function ambil(cara, alamat, isi) {
  let r;
  try {
    r = await fetch(alamat, { method: cara, cache: 'no-store', body: isi, headers: { Authorization: 'Bearer ' + sandi, ...(isi ? { 'Content-Type': 'application/json' } : {}) } });
  } catch {
    lencana.textContent = 'Tanpa jaringan';
    lencana.className = 'lencana putus';
    throw new Error('server tidak terjangkau');
  }
  lencana.textContent = 'Tersambung';
  lencana.className = 'lencana baik';
  if (!r.ok) throw Object.assign(new Error((await r.json().catch(() => ({}))).galat || `galat ${r.status}`), { status: r.status });
  return r;
}

function layarSandi(pesan) {
  clearInterval(detak);
  const isi = h('input', { type: 'password', required: true, autocomplete: 'current-password' });
  layar.replaceChildren(h('section.kartu', {},
    h('h1', {}, 'Masuk sebagai guru'),
    h('p.redup', {}, 'Sandinya ada di variabel SANDI_GURU. Kalau belum diatur, lihat log aplikasi ini di panel.'),
    h('form', { onsubmit: (e) => { e.preventDefault(); sandi = isi.value; sessionStorage.setItem('sandi-guru', sandi); muat(true); } },
      h('label', {}, 'Sandi guru', isi), pesan && h('p.galat', {}, pesan), h('button.utama', { type: 'submit' }, 'Masuk'))));
  isi.focus();
}

const pesan = h('p.redup', { role: 'status' });
const ringkas = h('div.ringkas');
const badan = h('tbody');
const judul = h('h1');
const jam = (t) => (t ? t.slice(11, 16) : '');

async function muat(pertama) {
  let d;
  try {
    d = await (await ambil('GET', '/api/guru/rekap')).json();
  } catch (e) {
    if (e.status === 401) layarSandi(pertama && sandi ? e.message : '');
    return;
  }
  if (pertama) susun();
  const p = d.peserta;
  const kirim = p.filter((x) => x.kirim);
  judul.textContent = `${d.judul} (${d.soal} soal, ${d.menit} menit, paket ${Math.max(1, Math.round(d.ukuran / 1024))} KB)`;
  const kotak = (angka, ket) => h('div', {}, h('b', {}, String(angka)), h('span', {}, ket));
  ringkas.replaceChildren(kotak(p.length, 'masuk'), kotak(p.filter((x) => x.unduh).length, 'sudah unduh soal'), kotak(kirim.length, 'sudah kirim'),
    kotak(d.antre, 'sedang antre'), kotak(kirim.length ? Math.round(kirim.reduce((a, x) => a + x.nilai, 0) / kirim.length * 10) / 10 : '-', 'rata-rata nilai'));
  badan.replaceChildren(...p.map((x) => h('tr', {}, h('td', {}, x.nomor), h('td', {}, x.nama), h('td', {}, jam(x.unduh)), h('td', {}, jam(x.kirim)),
    h('td', {}, x.kirim ? `${x.benar}/${x.jumlah}` : ''), h('td', {}, x.kirim ? String(x.nilai) : ''))));
}

function susun() {
  const berkas = h('input', { type: 'file', accept: '.json,application/json', hidden: true, onchange: async () => {
    const f = berkas.files[0];
    berkas.value = '';
    if (!f || !confirm(`Ganti soal dengan ${f.name}? Siswa yang sudah mengunduh soal lama tidak bisa mengirim jawabannya.`)) return;
    try {
      pesan.textContent = (await (await ambil('PUT', '/api/guru/soal', await f.text())).json()).pesan;
      muat();
    } catch (e) {
      pesan.textContent = 'Soal ditolak: ' + e.message;
    }
  } });
  layar.replaceChildren(
    h('section.kartu', {}, judul, ringkas,
      h('div.baris', {},
        h('button', { onclick: () => berkas.click() }, 'Ganti soal (JSON)'), berkas,
        h('button', { onclick: async () => {
          try {
            const a = h('a', { href: URL.createObjectURL(await (await ambil('GET', '/api/guru/hasil.csv')).blob()), download: 'hasil-ujian.csv' });
            a.click();
            URL.revokeObjectURL(a.href);
          } catch (e) {
            pesan.textContent = e.message;
          }
        } }, 'Unduh hasil (CSV)'),
        h('button.bahaya', { onclick: async () => {
          if (!confirm('Hapus semua peserta dan hasilnya? Tidak bisa dibatalkan.')) return;
          try {
            pesan.textContent = (await (await ambil('DELETE', '/api/guru/hasil')).json()).pesan;
            muat();
          } catch (e) {
            pesan.textContent = e.message;
          }
        } }, 'Hapus semua hasil')),
      pesan,
      h('p.redup', {}, 'Bentuk berkas soal: { "judul": "...", "menit": 60, "soal": [ { "tanya": "...", "pilihan": ["...", "..."], "kunci": 0, "gambar": "data:image/png;base64,..." } ] }. Kunci dihitung dari 0 dan tidak pernah dikirim ke siswa.')),
    h('section.kartu', {}, h('div.gulir', {}, h('table', {},
      h('thead', {}, h('tr', {}, ...['Nomor', 'Nama', 'Unduh', 'Kirim', 'Benar', 'Nilai'].map((x) => h('th', {}, x)))), badan))));
  clearInterval(detak);
  detak = setInterval(() => { if (!document.hidden) muat(); }, 5000);
}

if (sandi) muat(true); else layarSandi();
