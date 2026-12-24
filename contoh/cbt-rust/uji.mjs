// Uji dari luar untuk cbt-rust yang sedang jalan: akun dan peran, bank soal, terbit ujian, N siswa lewat antrean,
// pelanggaran, dan kunci. Menghapus semua peserta dan hasil di server itu, jadi jangan dipakai ke ujian sungguhan.
//
//   SANDI_GURU=... N=50 node uji.mjs http://127.0.0.1:3000

const alamat = (process.argv[2] || 'http://127.0.0.1:3000').replace(/\/$/, '');
const N = Number(process.env.N || 20);
let gagal = 0;
const cek = (ya, apa, ket = '') => {
  if (!ya) gagal++;
  console.log(`${ya ? 'LULUS' : 'GAGAL'}  ${apa}${ket ? '  [' + ket + ']' : ''}`);
};
const tidur = (ms) => new Promise((r) => setTimeout(r, ms));

async function minta(cara, jalur, isi, token) {
  const r = await fetch(alamat + jalur, { method: cara, body: isi ? JSON.stringify(isi) : undefined,
    headers: { ...(token ? { Authorization: 'Bearer ' + token } : {}), ...(isi ? { 'Content-Type': 'application/json' } : {}) } });
  const teks = await r.text();
  let data = teks;
  try { data = JSON.parse(teks); } catch { /* CSV atau teks biasa */ }
  return { status: r.status, data };
}
const masuk = async (nama, sandi) => (await minta('POST', '/api/staf/masuk', { nama, sandi })).data.token;
const acak = () => [...crypto.getRandomValues(new Uint8Array(16))].map((b) => b.toString(16).padStart(2, '0')).join('');

// ---- akun dan peran ----
const admin = await masuk('admin', process.env.SANDI_GURU || '');
if (!admin) {
  console.log('GAGAL  masuk sebagai admin: isi SANDI_GURU dengan sandi admin server itu');
  process.exit(1);
}
cek((await minta('POST', '/api/staf/masuk', { nama: 'admin', sandi: 'salah' })).status === 401, 'sandi salah ditolak');
cek((await minta('GET', '/api/staf/pantau')).status === 401, 'tanpa masuk ditolak');
for (const a of (await minta('GET', '/api/staf/akun', null, admin)).data.akun) if (a.nama.startsWith('uji-')) await minta('DELETE', '/api/staf/akun/' + a.nama, null, admin);
cek((await minta('PUT', '/api/staf/setelan', { batas: 3, kelas: ['9A', '9B'] }, admin)).status === 200, 'setelan disimpan');
const akun = { 'uji-guru': 'guru', 'uji-guru2': 'guru', 'uji-wali': 'wali', 'uji-awas': 'pengawas' };
for (const [nama, peran] of Object.entries(akun)) {
  const r = await minta('POST', '/api/staf/akun', { nama, tampil: nama, peran, kelas: peran === 'wali' ? '9A' : '', sandi: 'rahasia-' + nama }, admin);
  cek(r.status === 200, `akun ${peran} dibuat`, r.data.galat);
}
cek((await minta('POST', '/api/staf/akun', { nama: 'uji-guru', peran: 'guru', sandi: 'rahasia-1' }, admin)).status === 409, 'nama pengguna kembar ditolak');
cek((await minta('POST', '/api/staf/akun', { nama: 'uji-x', peran: 'wali', sandi: 'rahasia-1' }, admin)).status === 400, 'wali kelas tanpa kelas ditolak');
const [guru, guru2, wali, awas] = await Promise.all(Object.keys(akun).map((n) => masuk(n, 'rahasia-' + n)));
cek(guru && guru2 && wali && awas, 'semua akun bisa masuk');
cek((await minta('GET', '/api/staf/akun', null, guru)).status === 403, 'guru tidak boleh melihat akun');
cek((await minta('GET', '/api/staf/bank', null, awas)).status === 403, 'pengawas tidak boleh membuka bank soal');
cek((await minta('GET', '/api/staf/bank', null, wali)).status === 403, 'wali kelas tidak boleh membuka bank soal');
cek((await minta('PUT', '/api/staf/setelan', { batas: 0, kelas: [] }, guru)).status === 403, 'guru tidak boleh mengubah setelan');
cek((await minta('DELETE', '/api/staf/hasil', null, guru)).status === 403, 'guru tidak boleh menghapus hasil');
cek((await minta('PUT', '/api/staf/sandi', { lama: 'salah', baru: 'rahasia-baru' }, guru2)).status === 403, 'ganti sandi dengan sandi lama salah ditolak');
cek((await minta('PUT', '/api/staf/sandi', { lama: 'rahasia-uji-guru2', baru: 'rahasia-baru' }, guru2)).status === 200, 'ganti sandi sendiri');
cek(!(await masuk('uji-guru2', 'rahasia-uji-guru2')) && !!(await masuk('uji-guru2', 'rahasia-baru')), 'sandi lama mati, sandi baru jalan');

// ---- bank soal ----
const soal = Array.from({ length: 12 }, (_, i) => ({ tanya: `Uji ${i + 1}: berapa ${i} + 1?`, pilihan: [String(i), String(i + 1), String(i + 2), String(i + 3)], kunci: 1 }));
let r = await minta('POST', '/api/staf/bank', { mapel: 'Uji Hitung', soal }, guru);
cek(r.status === 200, 'guru mengimpor 12 soal', r.data.pesan || r.data.galat);
cek((await minta('POST', '/api/staf/bank', { mapel: 'Uji', tanya: 'x', pilihan: ['a'], kunci: 0 }, guru)).status === 400, 'soal dengan satu pilihan ditolak');
cek((await minta('POST', '/api/staf/bank', { mapel: 'Uji', tanya: 'x', pilihan: ['a', 'b'], kunci: 0, gambar: 'https://contoh.example/a.png' }, guru)).status === 400, 'gambar dari alamat luar ditolak');
const milik = (await minta('GET', '/api/staf/bank', null, guru)).data.soal;
cek(milik.length === 12 && milik.every((s) => s.pemilik === 'uji-guru'), 'guru hanya melihat soalnya sendiri', `${milik.length} soal`);
const id = milik.map((s) => s.id);
cek((await minta('GET', '/api/staf/bank/' + id[0], null, guru2)).status === 404, 'guru lain tidak bisa membuka soal itu');
cek((await minta('DELETE', '/api/staf/bank/' + id[0], null, guru2)).status === 404, 'guru lain tidak bisa menghapus soal itu');
r = await minta('PUT', '/api/staf/bank/' + id[0], { mapel: 'Uji Hitung', tanya: 'Uji 1: berapa 0 + 1? (diubah)', pilihan: ['0', '1', '2'], kunci: 1 }, guru);
cek(r.status === 200 && (await minta('GET', '/api/staf/bank/' + id[0], null, guru)).data.tanya.endsWith('(diubah)'), 'soal diubah');
cek((await minta('GET', '/api/staf/bank', null, admin)).data.soal.length >= 12, 'admin melihat semua soal');
cek((await minta('POST', '/api/staf/terbit', { judul: 'Uji', menit: 5, soal: id, paksa: true }, guru2)).status === 400, 'guru lain tidak bisa menerbitkan soal itu');
r = await minta('POST', '/api/staf/terbit', { judul: 'Uji Otomatis', menit: 5, soal: id.slice(0, 10), kosongkan: true, paksa: true }, guru);
cek(r.status === 200, 'guru menerbitkan ujian 10 soal', r.data.pesan || r.data.galat);
const info = (await minta('GET', '/api/ujian')).data;
cek(info.judul === 'Uji Otomatis' && info.soal === 10 && info.batas === 3 && info.kelas.length === 2, 'ujian baru dipakai siswa');

// ---- N siswa lewat antrean ----
let berbarengan = 0;
let puncak = 0;
async function lewat(siswa, jenis, kerja) {
  let t = (await minta('POST', '/api/antre', { peserta: siswa.id, jenis })).data;
  for (;;) {
    if (t.posisi === 0) {
      puncak = Math.max(puncak, ++berbarengan);
      const j = await kerja(t.tiket);
      berbarengan--;
      if (j.status !== 429) return j;
      t = (await minta('POST', '/api/antre', { peserta: siswa.id, jenis })).data;
      continue;
    }
    await tidur(t.tunggu || 300);
    const k = await minta('GET', '/api/antre/' + t.tiket);
    t = k.status === 404 ? (await minta('POST', '/api/antre', { peserta: siswa.id, jenis })).data : k.data;
  }
}
const siswa = Array.from({ length: N }, (_, i) => ({ id: acak(), nama: `Siswa Uji ${i + 1}`, nomor: String(1000 + i), kelas: i % 2 ? '9B' : '9A', benar: i % 11 }));
cek((await minta('POST', '/api/masuk', { ...siswa[0], kelas: '7Z' })).status === 400, 'kelas di luar daftar ditolak');
let mulai = Date.now();
await Promise.all(siswa.map(async (s) => {
  await minta('POST', '/api/masuk', s);
  const p = await lewat(s, 'unduh', async (tiket) => {
    const j = await minta('GET', '/api/paket?tiket=' + tiket);
    if (j.status === 200) await minta('DELETE', '/api/antre/' + tiket);
    return j;
  });
  s.paket = p.data;
}));
cek(siswa.every((s) => s.paket?.soal?.length === 10 && !JSON.stringify(s.paket).includes('"kunci"')), `${N} siswa mengunduh paket tanpa kunci jawaban`, `${((Date.now() - mulai) / 1000).toFixed(1)} dtk, puncak berbarengan ${puncak}`);

// ---- pelanggaran dan kunci ----
const a = siswa[0];
const kabar = (langgar) => minta('POST', '/api/kabar', { peserta: a.id, langgar, jenis: 'pindah tab atau aplikasi', jawab: 4 });
cek((await kabar(1)).data.kunci === false && (await kabar(2)).data.kunci === false, 'dua pelanggaran belum mengunci');
cek((await kabar(3)).data.kunci === true, 'pelanggaran ketiga mengunci ujian');
let pantau = (await minta('GET', '/api/staf/pantau', null, awas)).data;
const baris = pantau.peserta.find((p) => p.nomor === a.nomor);
cek(baris?.kunci && baris.langgar === 3 && baris.jawab === 4, 'pengawas melihat siswa terkunci');
cek(pantau.peserta.every((p) => p.nilai === null && p.benar === null), 'pengawas tidak menerima nilai');
cek(!JSON.stringify(pantau).includes(a.id), 'id rahasia siswa tidak ikut terkirim ke staf');
cek((await minta('POST', `/api/staf/peserta/${baris.no}/buka`, null, guru)).status === 403, 'guru tidak boleh membuka kunci');
cek((await minta('POST', `/api/staf/peserta/${baris.no}/buka`, null, wali)).status === 403, 'wali kelas tidak boleh membuka kunci');
cek((await minta('POST', `/api/staf/peserta/${baris.no}/buka`, null, awas)).status === 200, 'pengawas membuka kunci');
r = (await kabar(3)).data;
cek(r.kunci === false && r.dasar === 3, 'perangkat siswa mendapat kabar kunci dibuka');
cek((await kabar(5)).data.kunci === false && (await kabar(6)).data.kunci === true, 'setelah dibuka, hitungan mulai lagi dari nol');
await minta('POST', `/api/staf/peserta/${baris.no}/buka`, null, awas);
const b = pantau.peserta.find((p) => p.nomor === siswa[1].nomor);
cek((await minta('POST', `/api/staf/peserta/${b.no}/kunci`, null, awas)).status === 200
  && (await minta('POST', '/api/kabar', { peserta: siswa[1].id, langgar: 0, jawab: 0 })).data.kunci === true, 'pengawas mengunci siswa dengan tangan');
await minta('POST', `/api/staf/peserta/${b.no}/buka`, null, awas);

// ---- kirim jawaban ----
mulai = Date.now();
puncak = 0;
await Promise.all(siswa.map(async (s) => {
  const jawaban = Object.fromEntries(s.paket.soal.map((x, i) => [x.id, i < s.benar ? 1 : 0]));
  s.hasil = (await lewat(s, 'kirim', (tiket) => minta('POST', '/api/kirim', { peserta: s.id, tiket, versi: s.paket.versi, jawaban, mulai: Date.now() - 60000, selesai: Date.now() }))).data;
}));
cek(siswa.every((s) => s.hasil.terkirim && s.hasil.benar === Math.min(s.benar, 10)), `${N} siswa mengirim, nilai dihitung benar`, `${((Date.now() - mulai) / 1000).toFixed(1)} dtk, puncak berbarengan ${puncak}`);

pantau = (await minta('GET', '/api/staf/pantau', null, wali)).data;
cek(pantau.peserta.length === Math.ceil(N / 2) && pantau.peserta.every((p) => p.kelas === '9A' && p.nilai !== null), 'wali kelas hanya melihat kelasnya, dengan nilai');
cek((await minta('GET', '/api/staf/hasil.csv', null, awas)).status === 403, 'pengawas tidak boleh mengunduh hasil');
const csv = (await minta('GET', '/api/staf/hasil.csv', null, guru)).data;
cek(typeof csv === 'string' && csv.trim().split('\r\n').length === N + 1 && csv.includes('"Siswa Uji 1","9A"'), 'guru mengunduh hasil CSV');
r = await minta('POST', '/api/staf/terbit', { judul: 'Uji', menit: 5, soal: id.slice(0, 2) }, guru);
cek(r.status === 200, 'terbit lagi setelah semua selesai tidak dihalangi');
await minta('POST', '/api/masuk', { id: acak(), nama: 'Siswa Tengah', nomor: '9', kelas: '9A' }).then(async () => {
  const s = { id: acak(), nama: 'Siswa Tengah', nomor: '9', kelas: '9A' };
  await minta('POST', '/api/masuk', s);
  await lewat(s, 'unduh', async (tiket) => { const j = await minta('GET', '/api/paket?tiket=' + tiket); await minta('DELETE', '/api/antre/' + tiket); return j; });
});
cek((await minta('POST', '/api/staf/terbit', { judul: 'Uji', menit: 5, soal: id.slice(0, 2) }, guru)).status === 409, 'terbit saat ada siswa yang sedang mengerjakan dihalangi');

// ---- jenis soal lain dan koreksi esai ----
await minta('DELETE', '/api/staf/hasil', null, admin);
const campur = [
  { tanya: 'Uji PG', pilihan: ['a', 'b', 'c'], kunci: 2 },
  { jenis: 'pgk', tanya: 'Uji PGK', pilihan: ['a', 'b', 'c', 'd'], kunci: [3, 0] },
  { jenis: 'bs', tanya: 'Uji BS', kunci: 1 },
  { jenis: 'jodoh', tanya: 'Uji jodoh', kiri: ['satu', 'dua', 'tiga'], kanan: ['1', '2', '3', '9'], kunci: [0, 1, 2] },
  { jenis: 'isian', tanya: 'Uji isian', kunci: ['Jakarta', 'DKI Jakarta'] },
  { jenis: 'esai', tanya: 'Uji esai' },
];
r = await minta('POST', '/api/staf/bank', { mapel: 'Uji Campur', soal: campur }, guru);
cek(r.status === 200, 'enam jenis soal masuk bank', r.data.pesan || r.data.galat);
for (const [salah, apa] of [[{ jenis: 'pgk', tanya: 'x', pilihan: ['a', 'b'], kunci: [] }, 'pilihan ganda kompleks tanpa kunci'],
  [{ jenis: 'jodoh', tanya: 'x', kiri: ['a', 'b'], kanan: ['1'], kunci: [0, 0] }, 'menjodohkan dengan kanan kurang'],
  [{ jenis: 'isian', tanya: 'x', kunci: [] }, 'isian tanpa kunci'], [{ jenis: 'tebak', tanya: 'x' }, 'jenis tidak dikenal']]) {
  cek((await minta('POST', '/api/staf/bank', { mapel: 'Uji', ...salah }, guru)).status === 400, `${apa} ditolak`);
}
const idCampur = (await minta('GET', '/api/staf/bank', null, guru)).data.soal.filter((x) => x.mapel === 'Uji Campur').map((x) => x.id);
r = await minta('POST', '/api/staf/terbit', { judul: 'Uji Campur', menit: 5, soal: idCampur, kosongkan: true, paksa: true }, guru);
cek(r.status === 200, 'ujian enam jenis soal terbit', r.data.pesan || r.data.galat);
async function kerjakan(nama, jawab) {
  const s = { id: acak(), nama, nomor: nama.slice(-1), kelas: '9A' };
  await minta('POST', '/api/masuk', s);
  const paket = (await lewat(s, 'unduh', async (tiket) => { const j = await minta('GET', '/api/paket?tiket=' + tiket); await minta('DELETE', '/api/antre/' + tiket); return j; })).data;
  const jawaban = jawab(paket);
  return { paket, hasil: (await lewat(s, 'kirim', (tiket) => minta('POST', '/api/kirim', { peserta: s.id, tiket, versi: paket.versi, jawaban, mulai: Date.now() - 1000, selesai: Date.now() }))).data, s };
}
const pasang = { satu: '1', dua: '2', tiga: '3' };
const betul = await kerjakan('Campur A', (p) => ({ 1: 2, 2: [0, 3], 3: 1, 4: p.soal[3].kiri.map((k) => p.soal[3].kanan.indexOf(pasang[k])), 5: '  dki   JAKARTA ', 6: 'Jawaban esai saya.' }));
cek(!JSON.stringify(betul.paket).includes('"kunci"'), 'paket enam jenis tidak membawa kunci');
cek(betul.hasil.benar === 5 && betul.hasil.esai === 1 && betul.hasil.nilai === null, 'lima jenis dinilai otomatis, nilai ditahan sampai esai dikoreksi', JSON.stringify(betul.hasil));
const keliru = await kerjakan('Campur B', () => ({ 1: 0, 2: [0], 3: 0, 4: [0, 0, 0], 5: 'Bandung' }));
cek(keliru.hasil.benar === 0 && keliru.hasil.nilai === 0, 'jawaban salah atau setengah benar tidak dihitung', JSON.stringify(keliru.hasil));
cek((await minta('GET', '/api/staf/koreksi', null, awas)).status === 403, 'pengawas tidak boleh mengoreksi');
const esai = (await minta('GET', '/api/staf/koreksi', null, guru)).data.esai;
cek(esai.length === 1 && esai[0].jawab === 'Jawaban esai saya.' && esai[0].tanya === 'Uji esai' && esai[0].skor === null, 'guru melihat jawaban esai');
cek((await minta('POST', '/api/staf/koreksi', { peserta: esai[0].peserta, soal: esai[0].soal, skor: 150 }, guru)).status === 400, 'skor di luar 0 sampai 100 ditolak');
r = await minta('POST', '/api/staf/koreksi', { peserta: esai[0].peserta, soal: esai[0].soal, skor: 50 }, guru);
cek(r.status === 200 && r.data.nilai === 91.7, 'skor esai 50 membuat nilai 5,5 dari 6', JSON.stringify(r.data));
r = (await minta('POST', '/api/masuk', betul.s)).data;
cek(r.terkirim && r.nilai === 91.7 && r.esai === 0, 'siswa melihat nilainya setelah dikoreksi');

// ---- siapa yang online, log kegiatan, dan hapus log ----
await minta('POST', '/api/kabar', { peserta: betul.s.id, langgar: 0, jawab: 6, putus: 60 });
let pantau2 = (await minta('GET', '/api/staf/pantau', null, awas)).data;
const barisA = pantau2.peserta.find((x) => x.nama === 'Campur A');
cek(barisA.terlihat !== null && barisA.terlihat <= 5 && pantau2.log > 0, 'pantau memberi tahu kapan perangkat terakhir terlihat dan ukuran log');
let log = (await minta('GET', '/api/staf/log/' + barisA.no, null, guru)).data.log.map((x) => x.ket);
for (const k of ['Masuk ke ujian', 'Mengunduh soal', 'Mulai mengerjakan', 'Tersambung lagi setelah 60 detik tanpa jaringan', 'Mengirim jawaban, benar 5 dari 6', 'Esai nomor 6 diberi skor 50 oleh uji-guru']) {
  cek(log.includes(k), `log mencatat: ${k}`, log.join(' | '));
}
log = (await minta('GET', '/api/staf/log/' + barisA.no, null, awas)).data.log.map((x) => x.ket).join(' | ');
cek(log.includes('Mengirim jawaban') && !log.includes('benar') && !log.includes('skor'), 'log untuk pengawas tidak memuat nilai');
cek((await minta('GET', '/api/staf/log/999999', null, guru)).status === 404, 'log peserta yang tidak ada ditolak');
cek((await minta('DELETE', '/api/staf/log', null, guru)).status === 403, 'hanya admin yang boleh menghapus log');
r = await minta('DELETE', '/api/staf/log', null, admin);
cek(r.status === 200 && r.data.ukuran < pantau2.log, 'admin menghapus log dan ukurannya mengecil', r.data.pesan);
pantau2 = (await minta('GET', '/api/staf/pantau', null, guru)).data;
cek(pantau2.peserta.find((x) => x.nama === 'Campur A').nilai === 91.7 && pantau2.peserta.length === 2, 'nilai dan peserta tetap ada setelah log dihapus');
cek((await minta('GET', '/api/staf/koreksi', null, guru)).data.esai[0].skor === 50, 'jawaban dan skor esai tetap ada setelah log dihapus');
await minta('POST', '/api/kabar', { peserta: keliru.s.id, langgar: 1, jenis: 'pindah tab atau aplikasi', jawab: 5 });
log = (await minta('GET', '/api/staf/log/' + pantau2.peserta.find((x) => x.nama === 'Campur B').no, null, guru)).data.log.map((x) => x.ket).join(' | ');
cek(log.includes('Pelanggaran ke-1'), 'kegiatan setelah log dihapus dicatat lagi', log);

// ---- peran buatan admin ----
await minta('DELETE', '/api/staf/akun/uji-ops', null, admin);
await minta('DELETE', '/api/staf/peran/uji-operator', null, admin);
cek(JSON.stringify((await minta('GET', '/api/staf/saya', null, guru)).data.izin) === '["nilai","soal"]', 'peran guru membawa izin nilai dan soal');
cek((await minta('POST', '/api/staf/peran', { nama: 'Uji Operator', izin: ['kunci'] }, guru)).status === 403, 'hanya admin yang boleh membuat peran');
r = await minta('POST', '/api/staf/peran', { nama: 'Uji Operator', izin: ['kunci', 'nilai', 'ngawur'] }, admin);
cek(r.status === 200 && r.data.id === 'uji-operator', 'admin membuat peran baru', JSON.stringify(r.data));
cek((await minta('POST', '/api/staf/peran', { nama: 'uji operator', izin: [] }, admin)).status === 409, 'peran kembar ditolak');
cek((await minta('PUT', '/api/staf/peran/guru', { nama: 'Guru', izin: ['kelola'] }, admin)).status === 404, 'peran bawaan tidak bisa diubah');
r = (await minta('GET', '/api/staf/peran', null, admin)).data;
cek(r.peran.length >= 5 && JSON.stringify(r.peran.find((x) => x.id === 'uji-operator').izin) === '["nilai","kunci"]' && r.izin.length === 5, 'daftar peran memuat peran baru tanpa izin ngawur');
cek((await minta('POST', '/api/staf/akun', { nama: 'uji-ops', peran: 'tidak-ada', sandi: 'rahasia-ops' }, admin)).status === 400, 'akun dengan peran yang tidak ada ditolak');
cek((await minta('POST', '/api/staf/akun', { nama: 'uji-ops', peran: 'uji-operator', sandi: 'rahasia-ops' }, admin)).status === 200, 'akun dengan peran buatan dibuat');
const ops = await masuk('uji-ops', 'rahasia-ops');
r = await minta('GET', '/api/staf/pantau', null, ops);
cek(r.status === 200 && r.data.peserta.some((x) => x.nilai === 91.7), 'peran buatan dengan izin nilai melihat nilai');
cek((await minta('GET', '/api/staf/bank', null, ops)).status === 403 && (await minta('GET', '/api/staf/akun', null, ops)).status === 403, 'peran buatan tanpa izin soal dan kelola ditolak di bank soal dan akun');
cek((await minta('DELETE', '/api/staf/peran/uji-operator', null, admin)).status === 409, 'peran yang masih dipakai tidak bisa dihapus');
cek((await minta('PUT', '/api/staf/peran/uji-operator', { nama: 'Uji Operator', izin: ['kunci'] }, admin)).status === 200, 'izin peran diubah');
cek((await minta('GET', '/api/staf/hasil.csv', null, ops)).status === 403 && (await minta('GET', '/api/staf/laporan', null, ops)).status === 403, 'izin yang dicabut langsung berlaku');
await minta('DELETE', '/api/staf/akun/uji-ops', null, admin);
cek((await minta('DELETE', '/api/staf/peran/uji-operator', null, admin)).status === 200, 'peran buatan dihapus');

// ---- laporan dan cadangan ----
cek((await minta('GET', '/api/staf/laporan', null, awas)).status === 403, 'pengawas tidak boleh membuka laporan');
r = (await minta('GET', '/api/staf/laporan', null, guru)).data;
cek(r.semua.selesai === 2 && r.semua.rata === 45.9 && r.semua.tinggi === 91.7 && r.kelas.length === 1 && r.kelas[0].kelas === '9A', 'laporan merangkum nilai per kelas', JSON.stringify(r.semua));
cek(r.butir.length === 6 && r.butir.slice(0, 5).every((b) => b.benar === 1 && b.dijawab === 2) && r.butir[5].skor === 50 && r.butir[5].dijawab === 1, 'laporan menghitung tiap butir soal', JSON.stringify(r.butir.map((b) => [b.dijawab, b.benar, b.skor])));
cek(r.sebaran[0] === 1 && r.sebaran[9] === 1 && r.peserta.length === 2, 'laporan memuat sebaran dan daftar nilai');
cek((await minta('GET', '/api/staf/laporan', null, wali)).data.peserta.every((x) => x.kelas === '9A'), 'laporan wali kelas hanya kelasnya');
cek((await minta('GET', '/api/staf/cadangan', null, guru)).status === 403, 'hanya admin yang boleh mengunduh cadangan');
const cadangan = (await minta('GET', '/api/staf/cadangan', null, admin)).data;
cek(cadangan.cadangan === 'cbt' && cadangan.baris.length > 3, 'admin mengunduh cadangan');
await minta('DELETE', '/api/staf/hasil', null, admin);
cek((await minta('GET', '/api/staf/pantau', null, admin)).data.peserta.length === 0, 'hasil kosong sebelum dipulihkan');
cek((await minta('POST', '/api/staf/cadangan', { baris: [] }, admin)).status === 400, 'berkas yang bukan cadangan ditolak');
r = await minta('POST', '/api/staf/cadangan', cadangan, admin);
cek(r.status === 200, 'cadangan dipulihkan', r.data.pesan || r.data.galat);
r = (await minta('GET', '/api/staf/laporan', null, admin)).data;
cek(r.peserta.length === 2 && r.semua.tinggi === 91.7 && r.butir[0].benar === 1 && r.butir[5].skor === 50, 'nilai, jawaban, dan skor esai kembali setelah dipulihkan');

// ---- daftar peserta resmi, pindah perangkat, dan paksa kumpul ----
cek((await minta('PUT', '/api/staf/daftar', { daftar: [] }, guru)).status === 403, 'hanya admin yang boleh mengatur daftar peserta');
r = await minta('PUT', '/api/staf/daftar', { daftar: [{ nomor: 'D1', nama: 'Resmi Satu', kelas: '9A' }, { nomor: 'D2', nama: 'Resmi Dua', kelas: '9B', sandi: 'abc123' }] }, admin);
cek(r.status === 200 && /^[0-9A-F]{6}$/.test(r.data.daftar[0].sandi) && r.data.daftar[1].sandi === 'ABC123', 'daftar peserta disimpan dan sandi yang kosong dibuatkan', JSON.stringify(r.data));
cek((await minta('PUT', '/api/staf/daftar', { daftar: [{ nomor: 'D1', nama: 'a' }, { nomor: 'd1', nama: 'b' }] }, admin)).status === 400, 'nomor kembar di daftar ditolak');
cek((await minta('GET', '/api/ujian')).data.daftar === true, 'halaman siswa tahu daftar peserta dipakai');
const hp1 = { id: acak(), nomor: 'D2', nama: 'Nama Palsu', kelas: '9A' };
cek((await minta('POST', '/api/masuk', hp1)).status === 403 && (await minta('POST', '/api/masuk', { ...hp1, sandi: 'salah' })).status === 403, 'tanpa sandi atau sandi salah ditolak');
r = await minta('POST', '/api/masuk', { ...hp1, sandi: 'abc123' });
cek(r.status === 200 && r.data.nama === 'Resmi Dua' && r.data.kelas === '9B', 'nama dan kelas diambil dari daftar, bukan dari ketikan siswa', JSON.stringify(r.data));
const hp2 = { id: acak(), nomor: 'd2', sandi: 'ABC123' };
cek((await minta('POST', '/api/masuk', hp2)).status === 200, 'sebelum mengunduh soal boleh pindah perangkat');
await lewat(hp2, 'unduh', async (tiket) => { const j = await minta('GET', '/api/paket?tiket=' + tiket); await minta('DELETE', '/api/antre/' + tiket); return j; });
const hp3 = { id: acak(), nomor: 'D2', sandi: 'ABC123' };
cek((await minta('POST', '/api/masuk', hp3)).status === 409, 'setelah mengunduh, nomor yang sama ditolak di perangkat lain');
let resmi = (await minta('GET', '/api/staf/pantau', null, awas)).data.peserta.filter((x) => x.nomor.toUpperCase() === 'D2');
cek(resmi.length === 1, 'satu nomor tetap satu baris peserta', String(resmi.length));
cek((await minta('POST', `/api/staf/peserta/${resmi[0].no}/lepas`, null, awas)).status === 200 && (await minta('POST', '/api/masuk', hp3)).status === 200, 'setelah dilepas pengawas, perangkat baru bisa masuk');
r = await minta('POST', '/api/kabar', { peserta: hp3.id, langgar: 0, jawab: 2, jawaban: { 1: 2, 2: [0, 3], 3: 0 } });
cek(r.data.terkirim === false, 'kabar membawa jawaban sementara');
resmi = (await minta('GET', '/api/staf/pantau', null, awas)).data.peserta.find((x) => x.no === resmi[0].no);
cek(resmi.waktu > 200 && resmi.waktu <= 300, 'pantau menghitung sisa waktu peserta', String(resmi.waktu));
cek((await minta('POST', '/api/staf/kumpul', { habis: true }, awas)).data.pesan === '0 peserta dikumpulkan', 'kumpulkan yang waktunya habis tidak menyentuh yang masih punya waktu');
cek((await minta('POST', `/api/staf/peserta/${resmi.no}/kumpul`, null, guru)).status === 403, 'guru tanpa izin kunci tidak boleh mengumpulkan');
cek((await minta('POST', `/api/staf/peserta/${resmi.no}/kumpul`, null, awas)).status === 200, 'pengawas mengumpulkan jawaban peserta');
cek((await minta('POST', '/api/kabar', { peserta: hp3.id, langgar: 0, jawab: 2 })).data.terkirim === true, 'perangkat siswa diberi tahu jawabannya sudah dikumpulkan');
r = (await minta('POST', '/api/masuk', hp3)).data;
cek(r.terkirim && r.benar === 2 && r.jumlah === 6, 'jawaban sementara dinilai saat dikumpulkan', JSON.stringify(r));
log = (await minta('GET', '/api/staf/log/' + resmi.no, null, awas)).data.log.map((x) => x.ket).join(' | ');
cek(log.includes('Pindah ke perangkat lain') && log.includes('Perangkat dilepas oleh uji-awas') && log.includes('Jawaban dikumpulkan oleh uji-awas'), 'log mencatat pindah, lepas, dan dikumpulkan', log);
cek((await minta('PUT', '/api/staf/daftar', { daftar: [] }, admin)).status === 200 && (await minta('GET', '/api/ujian')).data.daftar === false, 'daftar peserta dikosongkan');

// ---- jadwal, KKM, dan setelan lain ----
const dasar = { batas: 3, kelas: ['9A', '9B'] };
const tamu = () => ({ id: acak(), nama: 'Tamu', nomor: '77', kelas: '9A' });
await minta('PUT', '/api/staf/setelan', { ...dasar, buka: '2999-01-01T07:00' }, admin);
r = await minta('POST', '/api/masuk', tamu());
cek(r.status === 403 && r.data.galat.includes('belum dibuka'), 'sebelum jam buka siswa ditolak', r.data.galat);
await minta('PUT', '/api/staf/setelan', { ...dasar, tutup: '2000-01-01T07:00' }, admin);
cek((await minta('POST', '/api/masuk', tamu())).status === 403 && (await minta('POST', '/api/masuk', { ...hp3, nama: 'Resmi Dua', kelas: '9B' })).status === 200, 'setelah jam tutup hanya yang sudah mengunduh soal yang bisa masuk');
await minta('PUT', '/api/staf/setelan', { ...dasar, kkm: 50, acak: true, penuh: true, buka: 'ngawur' }, admin);
r = (await minta('GET', '/api/ujian')).data;
cek(r.acak === true && r.penuh === true && r.buka === '' && r.tutup === '', 'setelan acak pilihan dan layar penuh sampai ke halaman siswa', JSON.stringify(r));
r = (await minta('GET', '/api/staf/laporan', null, guru)).data;
cek(r.kkm === 50 && r.semua.tuntas === 1 && r.semua.selesai === 3, 'laporan menghitung yang tuntas menurut KKM', JSON.stringify(r.semua));
await minta('PUT', '/api/staf/setelan', dasar, admin);

// ---- buka tutup ujian per kelas dan massal ----
const murid = { id: acak(), nama: 'Murid Pintu', nomor: '88', kelas: '9A' };
await minta('POST', '/api/masuk', murid);
await lewat(murid, 'unduh', async (tiket) => { const j = await minta('GET', '/api/paket?tiket=' + tiket); await minta('DELETE', '/api/antre/' + tiket); return j; });
const pintu = (kelas, tutup, token = awas) => minta('POST', '/api/staf/pintu', { kelas, tutup }, token);
cek((await pintu('9A', true, guru)).status === 403, 'guru tanpa izin kunci tidak boleh menutup ujian');
r = await pintu('9A', true);
cek(r.status === 200 && JSON.stringify(r.data.tertutup) === '["9A"]', 'pengawas menutup ujian satu kelas', JSON.stringify(r.data));
cek((await minta('POST', '/api/masuk', tamu())).status === 403 && (await minta('POST', '/api/masuk', { ...tamu(), kelas: '9B' })).status === 200, 'kelas yang ditutup tidak bisa masuk, kelas lain tetap bisa');
r = (await minta('POST', '/api/kabar', { peserta: murid.id, langgar: 0, jawab: 1 })).data;
cek(r.kunci === true && r.ditutup === true, 'siswa yang sedang mengerjakan di kelas itu tertahan');
cek((await pintu('*', true, admin)).status === 200 && (await minta('POST', '/api/masuk', { ...tamu(), kelas: '9B' })).status === 403, 'admin menutup semua kelas sekaligus');
r = await pintu('9B', false);
cek(r.data.tertutup.includes('9A') && !r.data.tertutup.includes('9B') && !r.data.tertutup.includes('*'), 'membuka satu kelas membiarkan kelas lain tetap tertutup', JSON.stringify(r.data.tertutup));
cek((await minta('GET', '/api/staf/pantau', null, awas)).data.tertutup.includes('9A'), 'pantau memberi tahu kelas mana yang ditutup');
r = await pintu('*', false);
cek(r.data.tertutup.length === 0 && (await minta('POST', '/api/kabar', { peserta: murid.id, langgar: 0, jawab: 1 })).data.kunci === false, 'buka semua melepas siswa yang tertahan');

// ---- arsip dan jejak staf ----
r = await minta('DELETE', '/api/staf/hasil', null, admin);
cek(r.data.pesan.includes('arsip'), 'hasil yang dihapus disimpan dulu ke arsip', r.data.pesan);
const arsip = (await minta('GET', '/api/staf/arsip', null, guru)).data.arsip;
cek(arsip.length >= 1 && arsip[0].nama.endsWith('uji-campur.json'), 'arsip ujian terdaftar', JSON.stringify(arsip[0]));
r = (await minta('GET', '/api/staf/arsip/' + arsip[0].nama, null, guru)).data;
cek(r.laporan.peserta.length >= 3 && r.laporan.butir.length === 6 && r.baris.length > 3 && r.cadangan === 'cbt', 'arsip memuat laporan dan bisa dipulihkan sebagai cadangan');
cek((await minta('GET', '/api/staf/arsip', null, wali)).status === 403 && [400, 403, 404].includes((await minta('GET', '/api/staf/arsip/..%2Fstaf.json', null, admin)).status) && (await minta('GET', '/api/staf/arsip/Staf.json', null, admin)).status === 404, 'arsip tertutup untuk wali kelas dan nama berkas aneh');
cek((await minta('DELETE', '/api/staf/arsip/' + arsip[0].nama, null, guru)).status === 403 && (await minta('DELETE', '/api/staf/arsip/' + arsip[0].nama, null, admin)).status === 200, 'hanya admin yang boleh menghapus arsip');
r = await minta('GET', '/api/staf/jejak', null, admin);
const jejak = r.data.jejak.map((x) => `${x.nama} ${x.apa}`).join(' | ');
cek(jejak.includes('uji-guru menerbitkan ujian') && jejak.includes('uji-awas mengumpulkan jawaban peserta') && jejak.includes('admin mengubah setelan'), 'jejak staf mencatat siapa berbuat apa', jejak.slice(-300));
cek((await minta('GET', '/api/staf/jejak', null, guru)).status === 403, 'jejak staf hanya untuk admin');

// ---- beres-beres ----
for (const x of (await minta('GET', '/api/staf/bank', null, admin)).data.soal) if (x.mapel === 'Uji Campur') await minta('DELETE', '/api/staf/bank/' + x.id, null, admin);
for (const s of milik) await minta('DELETE', '/api/staf/bank/' + s.id, null, admin);
for (const n of Object.keys(akun)) await minta('DELETE', '/api/staf/akun/' + n, null, admin);
cek((await minta('GET', '/api/staf/pantau', null, guru)).status === 401, 'akun yang dihapus langsung keluar');
await minta('DELETE', '/api/staf/hasil', null, admin);
cek((await minta('POST', '/api/staf/keluar', null, admin)).status === 200 && (await minta('GET', '/api/staf/saya', null, admin)).status === 401, 'keluar mematikan sesi');

console.log(gagal ? `\n${gagal} GAGAL` : '\nSEMUA LULUS');
process.exit(gagal ? 1 : 0);
