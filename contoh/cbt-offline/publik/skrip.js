// Halaman siswa. Semua yang penting disimpan di perangkat (IndexedDB), jadi ujian tetap bisa dikerjakan dan
// dilanjutkan tanpa jaringan. Jaringan hanya dipakai dua kali: mengunduh paket soal dan mengirim jawaban, dan
// dua-duanya lewat antrean supaya satu kelas tidak memakai WiFi berbarengan.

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

// lewatAntrean mengambil nomor antrean, menunggu sampai gilirannya, lalu menjalankan kerja(tiket).
async function lewatAntrean(jenis, kerja, kabar) {
  const baru = () => ambil('POST', '/api/antre', { peserta: peserta.id, jenis });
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
let peserta = null; // { id, nama, nomor, kode }
let paket = null; // { versi, judul, menit, soal: [{ id, tanya, gambar, pilihan }] }
let kerja = null; // { versi, mulai, selesai, jawaban: {}, ragu: {}, terkirim, hasil }
let detak = 0;
let nomor = 0;

const tampil = (...isi) => {
  clearInterval(detak);
  layar.replaceChildren(...isi.flat().filter(Boolean));
  scrollTo(0, 0);
};
const kartu = (...isi) => h('section.kartu', {}, ...isi);
const kabarGalat = (pesan) => h('p.galat', {}, pesan);
const idBaru = () => Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, '0')).join('');

addEventListener('beforeunload', (e) => {
  if (kerja && !kerja.terkirim) e.preventDefault(); // browser menanyakan dulu sebelum halaman ditutup
});

// ---- 1. masuk ----

async function layarMasuk(pesan) {
  const info = await ambil('GET', '/api/ujian').catch(() => null);
  const nama = h('input', { name: 'nama', required: true, maxlength: 60, autocomplete: 'name', value: peserta?.nama || '' });
  const no = h('input', { name: 'nomor', required: true, maxlength: 20, inputmode: 'numeric', value: peserta?.nomor || '' });
  const kode = h('input', { name: 'kode', maxlength: 64, autocomplete: 'off', autocapitalize: 'none' });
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
        const p = { id: peserta?.id || idBaru(), nama: nama.value.trim(), nomor: no.value.trim(), kode: kode.value.trim() };
        try {
          const j = await ambil('POST', '/api/masuk', p);
          peserta = p;
          await tulis('peserta', peserta);
          if (j.terkirim) return layarHasil(j);
          layarUnduh();
        } catch (x) {
          galat.replaceChildren(kabarGalat(x.message));
          tombol.disabled = false;
        }
      },
    },
    h('label', {}, 'Nama lengkap', nama),
    h('label', {}, 'Nomor peserta', no),
    (!info || info.kode) && h('label', {}, 'Kode ujian', kode),
    galat, tombol),
  ));
}

// ---- 2. unduh paket soal lewat antrean ----

async function layarUnduh() {
  const judul = h('h1', {}, 'Mengambil nomor antrean');
  const ket = h('p', {}, 'Soal diunduh bergantian, satu perangkat setiap kali.');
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
      h('li', {}, navigator.serviceWorker?.controller ? 'Kalau halaman tertutup, buka lagi alamat yang sama. Ujianmu dilanjutkan.'
        : 'Jangan menutup atau memuat ulang halaman ini selama WiFi tidak ada.')),
    h('button.utama', {
      onclick: async () => {
        kerja = { versi: paket.versi, mulai: Date.now(), selesai: 0, jawaban: {}, ragu: {}, terkirim: false };
        await tulis('kerja', kerja);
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

function layarKerja() {
  if (sisaWaktu() <= 0) return akhiri();
  const waktu = h('strong.waktu', {}, jam(sisaWaktu()));
  const badan = h('div');
  const peta = h('div.peta');

  const gambar = () => {
    const s = paket.soal[nomor];
    const terjawab = Object.keys(kerja.jawaban).length;
    badan.replaceChildren(...[
      h('p.nomor', {}, h('b', {}, String(nomor + 1)), `/ ${paket.soal.length}`, h('span', {}, `Terjawab ${terjawab}`)),
      h('p.tanya', {}, s.tanya),
      s.gambar && h('img.gambar', { src: s.gambar, alt: 'Gambar soal' }),
      h('div.pilihan', {}, s.pilihan.map((p, i) => h('label' + (kerja.jawaban[s.id] === i ? '.terpilih' : ''), {},
        h('input', {
          type: 'radio', name: 'jawab', checked: kerja.jawaban[s.id] === i,
          onchange: () => { kerja.jawaban[s.id] = i; simpanKerja(); gambar(); },
        }),
        h('b', {}, 'ABCDEF'[i]), h('span', {}, p)))),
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
  detak = setInterval(() => {
    const s = sisaWaktu();
    waktu.textContent = jam(s);
    waktu.classList.toggle('genting', s < 5 * 60000);
    if (s <= 0) akhiri();
  }, 1000);
}

function tanyaSelesai() {
  const kosong = paket.soal.length - Object.keys(kerja.jawaban).length;
  const ragu = Object.keys(kerja.ragu).length;
  const pesan = ['Selesai dan kirim jawaban? Setelah ini jawaban tidak bisa diubah.'];
  if (kosong) pesan.push(`${kosong} soal belum dijawab.`);
  if (ragu) pesan.push(`${ragu} soal masih ditandai ragu-ragu.`);
  if (confirm(pesan.join('\n'))) akhiri();
}

async function akhiri() {
  if (!kerja.selesai) {
    kerja.selesai = Date.now();
    await tulis('kerja', kerja);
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
    catatan.replaceChildren(h('button.utama', { onclick: layarKirim }, 'Coba kirim lagi'));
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
    h('p', {}, j.jumlah ? `${peserta.nama}, kamu benar ${j.benar} dari ${j.jumlah} soal.` : 'Terima kasih.'),
    h('p.redup', {}, 'Halaman ini boleh ditutup.'),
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
