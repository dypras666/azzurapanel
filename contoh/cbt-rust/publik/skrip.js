// Halaman siswa. Semua yang penting disimpan di perangkat (IndexedDB), jadi ujian tetap bisa dikerjakan dan
// dilanjutkan tanpa jaringan. Jaringan hanya dipakai dua kali: mengunduh paket soal dan mengirim jawaban, dan
// dua-duanya lewat antrean supaya satu kelas tidak memakai WiFi berbarengan. Selama mengerjakan, perangkat hanya
// mengirim kabar kecil ke server: jumlah soal terjawab dan berapa kali siswa meninggalkan halaman ujian.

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
const tidur = (ms) => new Promise((r) => setTimeout(r, ms));

// ---- simpanan di perangkat ----

const ingatan = new Map(); // dipakai kalau IndexedDB tidak tersedia (mode penyamaran di sebagian browser)
let gudang = null;
const bukaGudang = () => new Promise((beres) => {
  try {
    const minta = indexedDB.open('cbt', 1);
    minta.onupgradeneeded = () => minta.result.createObjectStore('kv');
    minta.onsuccess = () => beres(minta.result);
    minta.onerror = () => beres(null);
  } catch {
    beres(null);
  }
});
const transaksi = (cara, kerja) => new Promise((beres, gagal) => {
  const t = gudang.transaction('kv', cara);
  const m = kerja(t.objectStore('kv'));
  t.oncomplete = () => beres(m.result);
  t.onerror = t.onabort = () => gagal(t.error);
});
const baca = (k) => (gudang ? transaksi('readonly', (s) => s.get(k)) : Promise.resolve(ingatan.get(k)));
const tulis = (k, v) => (gudang ? transaksi('readwrite', (s) => s.put(v, k)) : Promise.resolve(ingatan.set(k, v)));
const buang = (k) => (gudang ? transaksi('readwrite', (s) => s.delete(k)) : Promise.resolve(ingatan.delete(k)));

// ---- jaringan ----

let tersambung = true;
const lencana = document.getElementById('jaringan');
const tandai = (ya) => {
  tersambung = ya;
  lencana.textContent = ya ? 'Tersambung' : 'Tanpa jaringan';
  lencana.className = 'lencana ' + (ya ? 'baik' : 'putus');
};
addEventListener('offline', () => tandai(false));

async function ambil(cara, alamat, isi) {
  let r;
  try {
    r = await fetch(alamat, { method: cara, cache: 'no-store', signal: AbortSignal.timeout(15000),
      headers: isi ? { 'Content-Type': 'application/json' } : {}, body: isi ? JSON.stringify(isi) : undefined });
  } catch {
    tandai(false);
    throw Object.assign(new Error('tidak ada jaringan'), { putus: true });
  }
  tandai(true);
  const data = await r.json().catch(() => ({}));
  if (!r.ok) throw Object.assign(new Error(data.galat || `galat ${r.status}`), { status: r.status });
  return data;
}

// Di demo, data server kembali ke awal setiap jam. Yang sedang mengerjakan didaftarkan lagi supaya bisa lanjut.
const daftarUlang = async (e) => e.status === 401 && peserta?.demo && !!(await ambil('POST', '/api/masuk', peserta).catch(() => null));
const ulangDemo = () => peserta?.demo && h('button', { onclick: async () => {
  for (const k of ['kerja', 'paket', 'peserta']) await tulis(k, null);
  location.reload();
} }, 'Coba lagi dari awal');

// lewatAntrean mengambil nomor antrean, menunggu sampai gilirannya, lalu menjalankan kerja(tiket).
async function lewatAntrean(jenis, kerja, kabar) {
  const baru = () => ambil('POST', '/api/antre', { peserta: peserta.id, jenis }).catch(async (e) => {
    if (!(await daftarUlang(e))) throw e;
    return ambil('POST', '/api/antre', { peserta: peserta.id, jenis });
  });
  let t = await baru();
  for (;;) {
    kabar(t);
    if (t.posisi === 0) {
      try {
        return await kerja(t.tiket);
      } catch (e) {
        if (e.status !== 429) throw e; // 429: gilirannya keburu habis, antre lagi
        t = await baru();
        continue;
      }
    }
    await tidur(t.tunggu || 1000);
    t = await ambil('GET', '/api/antre/' + t.tiket).catch((e) => {
      if (e.status === 404) return baru();
      throw e;
    });
  }
}

// ulangi mencoba terus sampai berhasil. Jeda antar percobaan makin panjang dan sedikit diacak, supaya setelah WiFi
// hidup lagi perangkat satu kelas tidak mencoba di detik yang sama.
async function ulangi(kerja, kabar) {
  for (let jeda = 2000; ; jeda = Math.min(jeda * 1.6, 20000)) {
    try {
      return await kerja();
    } catch (e) {
      if (!e.putus && e.status && e.status !== 429 && e.status < 500) throw e;
      kabar(e.putus ? 'Tidak ada jaringan. Dicoba lagi otomatis, jawabanmu aman di perangkat ini.' : `${e.message}. Dicoba lagi.`);
      await tidur(jeda * (0.7 + Math.random() * 0.6));
    }
  }
}

// ---- keadaan ----

const layar = document.getElementById('layar');
let peserta = null; // { id, nama, nomor, kelas, kode, batas }
let paket = null; // { versi, judul, menit, soal: [{ id, tanya, gambar, pilihan }] }
let kerja = null; // { versi, mulai, selesai, jawaban: {}, ragu: {}, langgar, dasar, kunci, terkirim, hasil }
let detak = 0;
let nomor = 0;

let mengerjakan = false; // pelanggaran hanya dihitung selama layar soal terbuka
let gambarKerja = null;
const tampil = (...isi) => {
  clearInterval(detak);
  mengerjakan = false;
  layar.replaceChildren(...isi.flat().filter(Boolean));
  scrollTo(0, 0);
};
const kartu = (...isi) => h('section.kartu', {}, ...isi);
const kabarGalat = (pesan) => h('p.galat', {}, pesan);
const idBaru = () => Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, '0')).join('');

addEventListener('beforeunload', (e) => {
  if (kerja && !kerja.terkirim) e.preventDefault(); // browser menanyakan dulu sebelum halaman ditutup
});

// ---- pelanggaran dan kunci ----

// Meninggalkan halaman ujian (pindah tab, membuka aplikasi lain, mengecilkan jendela) dicatat sebagai pelanggaran.
// Setelah mencapai batas, ujian terkunci sampai pengawas membukanya. Tanpa jaringan, perangkat mengunci sendiri.
let tahan = 0; // pelanggaran diabaikan sampai waktu ini, supaya satu kejadian tidak terhitung dua kali
let mengabari = false;
let putusSejak = 0; // kapan kabar pertama gagal terkirim, untuk dilaporkan setelah tersambung lagi

function langgar(jenis) {
  if (!mengerjakan || !kerja || kerja.selesai || kerja.kunci || Date.now() < tahan) return;
  tahan = Date.now() + 1500;
  kerja.langgar = (kerja.langgar || 0) + 1;
  kerja.sebab = jenis;
  if (peserta.batas > 0 && kerja.langgar - (kerja.dasar || 0) >= peserta.batas) kerja.kunci = true;
  simpanKerja();
  gambarKerja?.();
  kabari();
}
document.addEventListener('visibilitychange', () => { if (document.hidden) langgar('pindah tab atau aplikasi'); });
addEventListener('blur', () => langgar('keluar dari jendela ujian'));
// Layar penuh (kalau diminta di setelan): keluar dari layar penuh dihitung pelanggaran, dan ketukan berikutnya masuk lagi.
const penuhkan = () => { if (peserta?.penuh && !document.fullscreenElement) document.documentElement.requestFullscreen?.().catch(() => {}); };
document.addEventListener('fullscreenchange', () => { if (peserta?.penuh && !document.fullscreenElement) langgar('keluar dari layar penuh'); });
addEventListener('click', () => { if (mengerjakan) penuhkan(); });

// urut memberi urutan tampil pilihan jawaban. Kalau pengacakan dinyalakan, tiap siswa mendapat urutan sendiri yang
// tetap sama setiap dibuka. Yang dikirim ke server tetap nomor pilihan aslinya.
function urut(s) {
  const a = s.pilihan.map((_, i) => i);
  if (!peserta.acak || s.jenis === 'bs') return a;
  let x = 0;
  for (const c of peserta.id + ':' + s.id) x = (Math.imul(x, 31) + c.charCodeAt(0)) >>> 0;
  for (let i = a.length - 1; i > 0; i--) {
    x = (Math.imul(x, 1664525) + 1013904223) >>> 0;
    const j = (x >>> 8) % (i + 1);
    [a[i], a[j]] = [a[j], a[i]];
  }
  return a;
}

async function kabari() {
  if (mengabari || !kerja || kerja.terkirim) return;
  mengabari = true;
  try {
    const j = await ambil('POST', '/api/kabar', { peserta: peserta.id, langgar: kerja.langgar || 0, jenis: kerja.sebab || '', jawab: Object.keys(kerja.jawaban).length, jawaban: kerja.jawaban,
      putus: putusSejak ? Math.round((Date.now() - putusSejak) / 1000) : 0 });
    putusSejak = 0;
    if (j.terkirim) { // pengawas sudah mengumpulkan jawaban dari perangkat ini
      Object.assign(kerja, { terkirim: true, selesai: kerja.selesai || Date.now() });
      simpanKerja();
      mengabari = false;
      return layarHasil(await ambil('POST', '/api/masuk', peserta));
    }
    const berubah = kerja.kunci !== j.kunci;
    Object.assign(kerja, { kunci: j.kunci, dasar: j.dasar, ditutup: !!j.ditutup });
    if (peserta.batas !== j.batas) {
      peserta.batas = j.batas;
      tulis('peserta', peserta).catch(() => {});
    }
    if (berubah) {
      simpanKerja();
      if (mengerjakan) gambarKerja?.();
    }
  } catch (e) {
    await daftarUlang(e);
    putusSejak ||= Date.now(); // tanpa jaringan: dicoba lagi di kabar berikutnya
  }
  mengabari = false;
}

// ---- 1. masuk ----

async function layarMasuk(pesan) {
  const info = await ambil('GET', '/api/ujian').catch(() => null);
  const nama = h('input', { name: 'nama', required: true, maxlength: 60, autocomplete: 'name', value: peserta?.nama || '' });
  const no = h('input', { name: 'nomor', required: true, maxlength: 20, value: peserta?.nomor || '' });
  const sandi = h('input', { name: 'sandi', required: true, maxlength: 40, autocomplete: 'off', autocapitalize: 'characters' });
  const jadwal = [info?.buka && 'Dibuka ' + info.buka.replace('T', ' pukul '), info?.tutup && 'ditutup ' + info.tutup.replace('T', ' pukul ')].filter(Boolean).join(', ');
  const kode = h('input', { name: 'kode', maxlength: 64, autocomplete: 'off', autocapitalize: 'none' });
  const kelas = info?.kelas?.length
    ? h('select', { name: 'kelas', required: true }, h('option', { value: '' }, 'Pilih kelas'), info.kelas.map((k) => h('option', { selected: k === peserta?.kelas }, k)))
    : h('input', { name: 'kelas', maxlength: 30, value: peserta?.kelas || '' });
  const tombol = h('button.utama', { type: 'submit' }, 'Masuk dan unduh soal');
  const galat = h('div', {}, pesan && kabarGalat(pesan));
  tampil(kartu(
    h('h1', {}, info?.judul || 'Ujian'),
    info ? h('p.redup', {}, `${info.soal} soal, ${info.menit} menit. Paket soal ${Math.max(1, Math.round(info.ukuran / 1024))} KB.`)
      : h('p.galat', {}, 'Server ujian belum terjangkau. Sambungkan ke WiFi ujian, lalu coba lagi.'),
    h('form', {
      onsubmit: async (e) => {
        e.preventDefault();
        tombol.disabled = true;
        const p = { id: peserta?.id || idBaru(), nama: info?.demo ? 'Tamu' : nama.value.trim(), nomor: info?.demo && !info.daftar ? '0' : no.value.trim(), kelas: kelas.value.trim(), kode: kode.value.trim(), sandi: sandi.value.trim() };
        try {
          const j = await ambil('POST', '/api/masuk', p);
          peserta = { ...p, nama: j.nama || p.nama, kelas: j.kelas ?? p.kelas, batas: j.batas, acak: !!info?.acak, penuh: !!info?.penuh, demo: !!info?.demo };
          await tulis('peserta', peserta);
          if (j.terkirim) return layarHasil(j);
          layarUnduh();
        } catch (x) {
          galat.replaceChildren(kabarGalat(x.message));
          tombol.disabled = false;
        }
      },
    },
    jadwal && h('p.redup', {}, jadwal + '.'),
    info?.demo && h('p.redup', {}, `Demo umum: namamu dibuat otomatis, dan semua isinya kembali ke awal ${Math.max(1, Math.round(info.demo.sisa / 60))} menit lagi.`),
    !info?.daftar && !info?.demo && h('label', {}, 'Nama lengkap', nama),
    (info?.daftar || !info?.demo) && h('label', {}, 'Nomor peserta', no),
    info?.daftar ? h('label', {}, 'Sandi peserta (lihat kartu pesertamu)', sandi) : h('label', {}, 'Kelas', kelas),
    (!info || info.kode) && h('label', {}, 'Kode ujian', kode),
    galat, tombol),
  ));
}

// ---- 2. unduh paket soal lewat antrean ----

async function layarUnduh() {
  const judul = h('h1', {}, 'Mengambil nomor antrean');
  const ket = h('p', {}, 'Soal diunduh bergantian, beberapa perangkat setiap kali.');
  const angka = h('div.angka', {}, '…');
  const catatan = h('p.redup', {});
  tampil(kartu(judul, angka, ket, catatan));
  try {
    paket = await ulangi(() => lewatAntrean('unduh', async (tiket) => {
      judul.textContent = 'Mengunduh soal';
      angka.textContent = '↓';
      const p = await ambil('GET', '/api/paket?tiket=' + tiket);
      ambil('DELETE', '/api/antre/' + tiket).catch(() => {}); // beri tahu server supaya giliran berikutnya langsung jalan
      return p;
    }, (t) => {
      catatan.textContent = '';
      judul.textContent = t.posisi ? 'Menunggu giliran unduh' : 'Giliranmu';
      angka.textContent = t.posisi ? String(t.posisi) : '↓';
      ket.textContent = t.posisi ? `${t.posisi} perangkat lagi sebelum kamu. Biarkan halaman ini terbuka.` : 'Mengunduh soal…';
    }), (p) => { catatan.textContent = p; });
  } catch (e) {
    return layarMasuk(e.message);
  }
  kerja = null;
  await Promise.all([tulis('paket', paket), buang('kerja')]);
  layarSiap();
}

// ---- 3. siap, lalu mengerjakan tanpa jaringan ----

function layarSiap() {
  tampil(kartu(
    h('h1', {}, paket.judul),
    h('p', {}, `Halo ${peserta.nama}. Soal sudah tersimpan di perangkat ini: ${paket.soal.length} soal, waktu ${paket.menit} menit.`),
    h('ul.daftar', {},
      h('li', {}, 'Mulai sekarang ujian bisa dikerjakan tanpa WiFi.'),
      h('li', {}, 'Jawaban disimpan otomatis di perangkat ini setiap kali kamu memilih.'),
      peserta.batas > 0 && h('li', {}, `Jangan meninggalkan halaman ujian. Setelah ${peserta.batas} kali, ujianmu terkunci dan hanya pengawas yang bisa membukanya.`),
      h('li', {}, navigator.serviceWorker?.controller ? 'Kalau halaman tertutup, buka lagi alamat yang sama. Ujianmu dilanjutkan.'
        : 'Jangan menutup atau memuat ulang halaman ini selama WiFi tidak ada.')),
    h('button.utama', {
      onclick: async () => {
        kerja = { versi: paket.versi, mulai: Date.now(), selesai: 0, jawaban: {}, ragu: {}, langgar: 0, dasar: 0, kunci: false, terkirim: false };
        await tulis('kerja', kerja);
        penuhkan();
        nomor = 0;
        layarKerja();
      },
    }, 'Mulai ujian'),
  ));
}

const sisaWaktu = () => kerja.mulai + paket.menit * 60000 - Date.now();
const jam = (ms) => {
  const d = Math.max(0, Math.ceil(ms / 1000));
  return [Math.floor(d / 3600), Math.floor(d / 60) % 60, d % 60].map((x) => String(x).padStart(2, '0')).join(':');
};
const simpanKerja = () => tulis('kerja', kerja).catch(() => {});

// kotakJawab menggambar tempat menjawab menurut jenis soal: pilihan ganda (bawaan) dan benar/salah, pilihan ganda
// kompleks, menjodohkan, isian singkat, dan esai.
function kotakJawab(s, ulang) {
  const isi = (v, kosong) => {
    if (kosong) delete kerja.jawaban[s.id]; else kerja.jawaban[s.id] = v;
    simpanKerja();
  };
  if (s.jenis === 'pgk') {
    const pilih = new Set(kerja.jawaban[s.id] || []);
    return h('div.pilihan.banyak', {}, h('p.redup', {}, 'Pilih semua jawaban yang benar.'), urut(s).map((i, t) => [s.pilihan[i], i, t]).map(([p, i, t]) => h('label' + (pilih.has(i) ? '.terpilih' : ''), {},
      h('input', { type: 'checkbox', checked: pilih.has(i), onchange: (e) => {
        if (e.target.checked) pilih.add(i); else pilih.delete(i);
        isi([...pilih].sort((x, y) => x - y), !pilih.size);
        ulang();
      } }),
      h('b', {}, 'ABCDEF'[t]), h('span', {}, p))));
  }
  if (s.jenis === 'jodoh') {
    const j = kerja.jawaban[s.id] || s.kiri.map(() => -1);
    return h('div.jodoh', {}, h('p.redup', {}, 'Pilih pasangan untuk setiap baris.'), s.kiri.map((k, i) => h('label', {}, h('span', {}, k),
      h('select', { onchange: (e) => { j[i] = Number(e.target.value); isi(j, j.every((x) => x < 0)); } },
        h('option', { value: -1 }, 'Pilih pasangannya'), s.kanan.map((x, u) => h('option', { value: u, selected: j[i] === u }, x))))));
  }
  if (s.jenis === 'isian' || s.jenis === 'esai') {
    // Tidak menggambar ulang saat mengetik, supaya kursor tidak lompat. Jawaban tetap disimpan di setiap ketikan.
    const e = h(s.jenis === 'esai' ? 'textarea' : 'input', { maxlength: s.jenis === 'esai' ? 5000 : 200, rows: 8, 'aria-label': 'Jawabanmu',
      placeholder: 'Tulis jawabanmu di sini', autocomplete: 'off', oninput: () => isi(e.value, !e.value.trim()) });
    e.value = kerja.jawaban[s.id] || '';
    return h('div.tulis', {}, e);
  }
  return h('div.pilihan', {}, urut(s).map((i, t) => [s.pilihan[i], i, t]).map(([p, i, t]) => h('label' + (kerja.jawaban[s.id] === i ? '.terpilih' : ''), {},
    h('input', { type: 'radio', name: 'jawab', checked: kerja.jawaban[s.id] === i, onchange: () => { isi(i); ulang(); } }),
    h('b', {}, 'ABCDEF'[t]), h('span', {}, p))));
}

function layarKerja() {
  if (sisaWaktu() <= 0) return akhiri();
  const waktu = h('strong.waktu', {}, jam(sisaWaktu()));
  const badan = h('div');
  const peta = h('div.peta');

  const gambar = () => {
    const s = paket.soal[nomor];
    const terjawab = Object.keys(kerja.jawaban).length;
    const hitung = (kerja.langgar || 0) - (kerja.dasar || 0);
    peta.parentElement.hidden = !!kerja.kunci;
    if (kerja.kunci) {
      badan.replaceChildren(
        h('h1.terkunci', {}, kerja.ditutup ? 'Ujian sedang ditutup' : 'Ujian terkunci'),
        h('p', {}, kerja.ditutup ? 'Pengawas menutup ujian untuk kelasmu. Jawabanmu aman dan tersimpan di perangkat ini.'
          : `Kamu tercatat ${kerja.langgar} kali meninggalkan halaman ujian. Panggil pengawas untuk membuka kuncinya.`),
        h('p.redup', {}, tersambung ? 'Waktu ujian tetap berjalan. Halaman ini terbuka sendiri setelah kuncinya dibuka.'
          : 'Waktu ujian tetap berjalan. Sambungkan ke WiFi ujian supaya kuncinya bisa dibuka.'));
      return;
    }
    badan.replaceChildren(...[
      hitung > 0 && peserta.batas > 0 && h('p.galat', {}, `Peringatan ${hitung} dari ${peserta.batas}: jangan meninggalkan halaman ujian.`),
      h('p.nomor', {}, h('b', {}, String(nomor + 1)), `/ ${paket.soal.length}`, h('span', {}, `Terjawab ${terjawab}`)),
      h('p.tanya', {}, s.tanya),
      s.gambar && h('img.gambar', { src: s.gambar, alt: 'Gambar soal' }),
      kotakJawab(s, gambar),
      h('label.ragu', {}, h('input', {
        type: 'checkbox', checked: !!kerja.ragu[s.id],
        onchange: (e) => { if (e.target.checked) kerja.ragu[s.id] = 1; else delete kerja.ragu[s.id]; simpanKerja(); gambar(); },
      }), 'Ragu-ragu'),
      h('div.baris', {},
        h('button', { disabled: nomor === 0, onclick: () => { nomor--; gambar(); scrollTo(0, 0); } }, 'Sebelumnya'),
        nomor < paket.soal.length - 1
          ? h('button.utama', { onclick: () => { nomor++; gambar(); scrollTo(0, 0); } }, 'Berikutnya')
          : h('button.utama', { onclick: tanyaSelesai }, 'Selesai')),
    ].filter(Boolean));
    peta.replaceChildren(...paket.soal.map((x, i) => h('button' + (i === nomor ? '.kini' : '') + (kerja.ragu[x.id] ? '.ragu' : x.id in kerja.jawaban ? '.isi' : ''),
      { onclick: () => { nomor = i; gambar(); scrollTo(0, 0); } }, String(i + 1))));
  };

  tampil(
    h('div.kepala', {}, h('span', {}, peserta.nama), waktu, h('button', { onclick: tanyaSelesai }, 'Selesai')),
    kartu(badan), kartu(h('p.redup', {}, 'Daftar soal'), peta));
  gambar();
  gambarKerja = gambar;
  mengerjakan = true;
  tahan = Date.now() + 1500;
  kabari();
  let detik = 0;
  detak = setInterval(() => {
    const s = sisaWaktu();
    waktu.textContent = jam(s);
    waktu.classList.toggle('genting', s < 5 * 60000);
    if (s <= 0) return akhiri();
    // Kabar ke server: tiap 30 detik, atau tiap 5 detik selama terkunci supaya cepat terbuka lagi.
    if (++detik % (kerja.kunci ? 5 : 30) === 0) kabari();
  }, 1000);
}

function tanyaSelesai() {
  const kosong = paket.soal.length - Object.keys(kerja.jawaban).length;
  const ragu = Object.keys(kerja.ragu).length;
  const pesan = ['Selesai dan kirim jawaban? Setelah ini jawaban tidak bisa diubah.'];
  if (kosong) pesan.push(`${kosong} soal belum dijawab.`);
  if (ragu) pesan.push(`${ragu} soal masih ditandai ragu-ragu.`);
  tahan = Infinity; // kotak tanya browser membuat jendela kehilangan fokus, itu bukan pelanggaran
  const ya = confirm(pesan.join('\n'));
  tahan = Date.now() + 1500;
  if (ya) akhiri();
}

async function akhiri() {
  if (!kerja.selesai) {
    kerja.selesai = Date.now();
    await tulis('kerja', kerja);
    kabari();
  }
  layarKirim();
}

// ---- 4. kirim jawaban lewat antrean ----

async function layarKirim() {
  const judul = h('h1', {}, 'Menyiapkan pengiriman');
  const angka = h('div.angka', {}, '…');
  const ket = h('p', {}, 'Jawabanmu sudah tersimpan di perangkat ini.');
  const catatan = h('p.redup', {});
  tampil(kartu(judul, angka, ket, catatan));
  let hasil;
  try {
    hasil = await ulangi(() => lewatAntrean('kirim', (tiket) => {
      judul.textContent = 'Mengirim jawaban';
      angka.textContent = '↑';
      return ambil('POST', '/api/kirim', { peserta: peserta.id, tiket, versi: kerja.versi, jawaban: kerja.jawaban, mulai: kerja.mulai, selesai: kerja.selesai });
    }, (t) => {
      catatan.textContent = '';
      judul.textContent = t.posisi ? 'Menunggu giliran kirim' : 'Giliranmu';
      angka.textContent = t.posisi ? String(t.posisi) : '↑';
      ket.textContent = t.posisi ? `${t.posisi} perangkat lagi sebelum kamu. Biarkan halaman ini terbuka.` : 'Mengirim jawaban…';
    }), (p) => {
      judul.textContent = 'Menunggu jaringan';
      angka.textContent = '…';
      catatan.textContent = p;
    });
  } catch (e) {
    judul.textContent = 'Jawaban belum terkirim';
    angka.textContent = '!';
    ket.textContent = `${e.message}. Jawabanmu masih tersimpan di perangkat ini. Panggil guru.`;
    catatan.replaceChildren(h('button.utama', { onclick: layarKirim }, 'Coba kirim lagi'), ulangDemo() || '');
    return;
  }
  kerja.terkirim = true;
  kerja.hasil = hasil;
  await tulis('kerja', kerja);
  layarHasil(hasil);
}

function layarHasil(j) {
  tampil(kartu(
    h('h1', {}, 'Jawaban terkirim'),
    h('div.angka.nilai', {}, j.nilai == null ? '✓' : String(j.nilai)),
    h('p', {}, j.esai ? `${peserta.nama}, nilaimu keluar setelah ${j.esai} jawaban esai dikoreksi guru.`
      : j.jumlah ? `${peserta.nama}, kamu benar ${j.benar} dari ${j.jumlah} soal.` : 'Terima kasih.'),
    peserta.demo ? ulangDemo() : h('p.redup', {}, 'Halaman ini boleh ditutup.'),
  ));
}

// ---- mulai ----

(async () => {
  gudang = await bukaGudang();
  if (!gudang) document.getElementById('peringatan').hidden = false;
  if ('serviceWorker' in navigator) navigator.serviceWorker.register('sw.js').catch(() => {});
  [peserta, paket, kerja] = await Promise.all([baca('peserta'), baca('paket'), baca('kerja')]).catch(() => []);
  tandai(navigator.onLine);
  if (!peserta) return layarMasuk();
  if (kerja?.terkirim) return layarHasil(kerja.hasil || {});
  if (paket && kerja?.selesai) return layarKirim();
  if (paket && kerja) return layarKerja();
  if (paket) return layarSiap();
  layarMasuk();
})();
