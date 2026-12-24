// Uji mode demo dari luar. Jalankan server dengan MODE_DEMO=1 lebih dari satu menit sebelumnya untuk uji tombol ulang.
//   node uji-demo.mjs http://127.0.0.1:3000
const alamat = (process.argv[2] || 'http://127.0.0.1:3000').replace(/\/$/, '');
let gagal = 0;
const cek = (benar, nama, ket = '') => { if (!benar) gagal++; console.log(`${benar ? 'LULUS' : 'GAGAL'}  ${nama}${ket ? `  [${ket}]` : ''}`); };
const minta = async (cara, jalur, isi, token) => {
  const r = await fetch(alamat + jalur, { method: cara, body: isi ? JSON.stringify(isi) : undefined,
    headers: { ...(token ? { Authorization: 'Bearer ' + token } : {}), ...(isi ? { 'Content-Type': 'application/json' } : {}) } });
  return { status: r.status, data: await r.json().catch(() => ({})) };
};
const { demo } = (await minta('GET', '/api/ujian')).data;
if (!demo) { console.log('Server ini tidak dalam mode demo.'); process.exit(1); }
cek(demo.akun.length === 4 && demo.sisa > 0, 'akun demo dan sisa waktu diumumkan', JSON.stringify(demo));
const token = {};
for (const a of demo.akun) token[a.nama] = (await minta('POST', '/api/staf/masuk', { nama: a.nama, sandi: demo.sandi })).data.token;
cek(Object.values(token).every(Boolean), 'semua akun demo bisa masuk');
for (let i = 0; i < 7; i++) await minta('POST', '/api/staf/masuk', { nama: 'guru', sandi: 'salah' });
cek((await minta('POST', '/api/staf/masuk', { nama: 'guru', sandi: demo.sandi })).status === 200, 'akun demo tidak bisa dikunci orang lain');
const id = [...crypto.getRandomValues(new Uint8Array(16))].map((b) => b.toString(16).padStart(2, '0')).join('');
let r = await minta('POST', '/api/masuk', { id, nama: 'Nama Asli', nomor: '0812', kelas: '9A' });
cek(r.status === 200 && r.data.nama.startsWith('Tamu '), 'nama pengunjung diganti', r.data.nama);
const daftar = (await minta('GET', '/api/staf/pantau', null, token.pengawas)).data.peserta;
cek(!JSON.stringify(daftar).includes('Nama Asli') && !JSON.stringify(daftar).includes('0812'), 'nama dan nomor asli tidak tersimpan');
cek(daftar.length >= 12 && daftar.some((p) => p.terlihat === 0), 'peserta contoh ada dan sebagian online', String(daftar.length));
cek((await minta('PUT', '/api/staf/sandi', { lama: demo.sandi, baru: 'gantisandi' }, token.guru)).status === 403, 'sandi akun demo tidak bisa diganti');
cek((await minta('DELETE', '/api/staf/akun/guru', null, token.admin)).status === 403, 'akun demo tidak bisa dihapus');
cek((await minta('POST', '/api/staf/cadangan', { cadangan: 'cbt', baris: [] }, token.admin)).status === 403, 'memulihkan cadangan ditolak');
const soal = { jenis: 'pg', mapel: 'Coba', tanya: 'Satu tambah satu?', pilihan: ['2', '3'], kunci: 0 };
cek((await minta('POST', '/api/staf/bank', { ...soal, gambar: 'data:image/png;base64,iVBORw0KGgo=' }, token.guru)).status === 403, 'gambar baru ditolak');
cek((await minta('POST', '/api/staf/bank', soal, token.guru)).status === 200, 'soal tanpa gambar boleh ditambah');
cek((await minta('POST', '/api/staf/akun', { nama: 'coba.baru', tampil: 'Coba', peran: 'guru', kelas: '', sandi: 'rahasia1' }, token.admin)).status === 200, 'akun baru boleh ditambah');
cek((await minta('DELETE', '/api/staf/hasil', null, token.admin)).status === 200, 'hasil boleh dihapus');
cek((await minta('POST', '/api/staf/ulang')).status === 401, 'mengembalikan isi butuh masuk dulu');
r = await minta('POST', '/api/staf/ulang', {}, token.admin);
if (r.status === 429) console.log('LEWAT  tombol ulang: tunggu satu menit setelah server mulai');
else {
  cek(r.status === 200, 'isi dikembalikan ke awal', r.data.pesan);
  const akun = (await minta('GET', '/api/staf/akun', null, token.admin)).data.akun;
  const bank = (await minta('GET', '/api/staf/bank', null, token.admin)).data.soal;
  const p = (await minta('GET', '/api/staf/pantau', null, token.admin)).data.peserta;
  const arsip = (await minta('GET', '/api/staf/arsip', null, token.admin)).data.arsip;
  cek(akun.length === 3 && !bank.some((x) => x.mapel === 'Coba') && p.length === 12 && !arsip.length, 'akun, bank soal, peserta, dan arsip kembali seperti awal', `${akun.length} akun, ${p.length} peserta`);
  cek((await minta('POST', '/api/staf/ulang', {}, token.admin)).status === 429, 'tidak bisa dikembalikan terus-menerus');
}
console.log(gagal ? `\n${gagal} GAGAL` : '\nSEMUA LULUS');
process.exitCode = gagal ? 1 : 0;
