const isi = document.getElementById('isi');
let kunci = sessionStorage.getItem('cbt-go-pengawas') || '';
let segarkan = 0;
const buat = (tag, sifat = {}, ...anak) => {
  const e = Object.assign(document.createElement(tag), sifat);
  e.append(...anak);
  return e;
};
async function minta(jalur, badan) {
  const r = await fetch('/api/pengawas/' + jalur, { method: badan ? 'POST' : 'GET', headers: { Authorization: 'Bearer ' + kunci }, body: badan && JSON.stringify(badan) });
  if (!r.ok) throw Object.assign(new Error((await r.json().catch(() => ({}))).galat || 'server sedang bermasalah'), { kode: r.status });
  return r;
}

function layarMasuk(galat = '') {
  clearInterval(segarkan);
  const sandi = buat('input', { type: 'password', required: true, autocomplete: 'current-password' });
  const salah = buat('p', { className: 'galat', role: 'alert', textContent: galat });
  const f = buat('form', {}, buat('h1', { textContent: 'Masuk pengawas' }), buat('label', { className: 'isian' }, 'Sandi', sandi),
    buat('p', { className: 'redup', textContent: 'Sandinya ada di log aplikasi, atau diatur lewat variabel SANDI_PENGAWAS.' }), salah, buat('button', { className: 'utama', textContent: 'Masuk' }));
  f.onsubmit = async (e) => {
    e.preventDefault();
    try {
      kunci = (await (await minta('masuk', { sandi: sandi.value })).json()).kunci;
      sessionStorage.setItem('cbt-go-pengawas', kunci);
      layarPantau();
    } catch (g) { salah.textContent = g.message; }
  };
  isi.replaceChildren(f);
}

function layarPantau() {
  const angka = buat('dl', { className: 'angka' });
  const cari = buat('input', { type: 'search', placeholder: 'Nomor, nama, atau kelas', ariaLabel: 'Cari peserta' });
  const badan = buat('tbody');
  const ket = buat('p', { className: 'redup', role: 'status' });
  const muat = async () => {
    try {
      const d = await (await minta('pantau?cari=' + encodeURIComponent(cari.value))).json();
      document.getElementById('judul').textContent = d.judul;
      angka.replaceChildren(...[['Peserta', d.peserta], ['Mengerjakan', d.mengerjakan], ['Selesai', d.selesai], ['Waktu habis', d.habis], ['Rata-rata nilai', d.rata]]
        .map(([a, b]) => buat('div', {}, buat('dt', { textContent: a }), buat('dd', { textContent: b.toLocaleString('id') }))));
      badan.replaceChildren(...d.daftar.map((p) => buat('tr', {}, ...[p.nomor, p.nama, p.kelas, p.keadaan].map((x) => buat('td', { textContent: x })),
        buat('td', { className: 'n', textContent: `${p.terisi}/${d.soal}` }), buat('td', { className: 'n', textContent: p.nilai }),
        buat('td', {}, buat('button', { textContent: p.lepas ? 'Sudah dilepas' : 'Lepas perangkat', disabled: p.lepas, onclick: async () => {
          if (!confirm(`Lepas ${p.nama} dari perangkatnya, supaya bisa masuk dari perangkat lain?`)) return;
          try { await minta('lepas', { nomor: p.nomor }); muat(); } catch (g) { ket.textContent = g.message; }
        } })))));
      ket.textContent = d.cocok > d.daftar.length ? `Menampilkan ${d.daftar.length} dari ${d.cocok}. Pakai kotak cari untuk yang lain.` : d.cocok ? '' : 'Belum ada peserta.';
    } catch (g) {
      if (g.kode === 401) return layarMasuk();
      ket.textContent = 'Belum bisa memuat data: ' + g.message;
    }
  };
  let tunda = 0;
  cari.oninput = () => { clearTimeout(tunda); tunda = setTimeout(muat, 300); };
  const unduh = buat('button', { textContent: 'Unduh hasil (CSV)', onclick: async () => {
    try {
      const a = buat('a', { href: URL.createObjectURL(await (await minta('hasil.csv')).blob()), download: 'hasil-ujian.csv' });
      a.click();
      setTimeout(() => URL.revokeObjectURL(a.href), 10000);
    } catch (g) { ket.textContent = g.message; }
  } });
  const kepala = ['Nomor', 'Nama', 'Kelas', 'Keadaan', 'Terisi', 'Nilai', ''].map((x, i) => buat('th', { textContent: x, className: i === 4 || i === 5 ? 'n' : '' }));
  isi.replaceChildren(angka, buat('div', { className: 'baris' }, cari, unduh), buat('div', { className: 'gulung' }, buat('table', {}, buat('thead', {}, buat('tr', {}, ...kepala)), badan)), ket);
  muat();
  clearInterval(segarkan);
  segarkan = setInterval(() => { if (!document.hidden) muat(); }, 10000);
}

if (kunci) layarPantau(); else layarMasuk();
