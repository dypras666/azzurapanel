// Ruang staf: satu halaman untuk admin, guru, wali kelas, dan pengawas. Menu yang tampil mengikuti peran.
// Semua isian menyimpan sendiri: yang sudah lengkap langsung ke server, yang belum lengkap menjadi draf di perangkat ini.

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
const kotak = (judul, ...isi) => h('section.kotak', {}, h('h2', {}, judul), ...isi);

const layar = document.getElementById('layar');
const lencana = document.getElementById('jaringan');
const menu = document.getElementById('menu');
const JENIS = { pg: 'Pilihan ganda', pgk: 'Pilihan ganda kompleks', bs: 'Benar atau salah', jodoh: 'Menjodohkan', isian: 'Isian singkat', esai: 'Esai' };
const HURUF = 'ABCDEFGH';
let saya = JSON.parse(sessionStorage.getItem('cbt-staf') || 'null'); // { token, nama, tampil, peran, kelas }
let detak = 0;
// bisa memeriksa izin peran yang sedang masuk. Izin kelola mencakup semuanya.
const bisa = (izin) => !!saya?.izin && (saya.izin.includes('kelola') || saya.izin.includes(izin));
const kelola = () => bisa('kelola');

const lokal = {
  baca: (k, bawaan) => { try { return JSON.parse(localStorage.getItem('cbt-staf-' + k)) ?? bawaan; } catch { return bawaan; } },
  tulis: (k, v) => { try { localStorage.setItem('cbt-staf-' + k, JSON.stringify(v)); } catch { /* penyimpanan penuh atau dimatikan */ } },
  buang: (k) => { try { localStorage.removeItem('cbt-staf-' + k); } catch { /* sama */ } },
};
const tandai = (ya) => {
  lencana.textContent = ya ? 'Tersambung' : 'Tanpa jaringan';
  lencana.className = 'lencana ' + (ya ? 'baik' : 'putus');
};
const kb = (b) => (b >= 1 << 20 ? (b / (1 << 20)).toFixed(1).replace('.', ',') + ' MB' : Math.max(1, Math.round(b / 1024)) + ' KB');

async function ambil(cara, alamat, isi, mentah) {
  let r;
  try {
    r = await fetch('/api/staf/' + alamat, { method: cara, cache: 'no-store', body: isi ? JSON.stringify(isi) : undefined,
      headers: { Authorization: 'Bearer ' + (saya?.token || ''), ...(isi ? { 'Content-Type': 'application/json' } : {}) } });
  } catch {
    tandai(false);
    throw new Error('server tidak terjangkau');
  }
  tandai(true);
  if (r.status === 401 && alamat !== 'masuk') {
    layarMasuk(saya ? 'Sesimu sudah habis. Masuk lagi.' : '');
    throw Object.assign(new Error('masuk dulu'), { status: 401 });
  }
  if (!r.ok) throw Object.assign(new Error((await r.json().catch(() => ({}))).galat || `galat ${r.status}`), { status: r.status });
  return mentah ? r : r.json();
}

// penyimpan memberi fungsi yang dipanggil setiap isian berubah. Setelah pengguna berhenti mengetik sebentar, kirim()
// dijalankan dan hasilnya ditulis di ket. kirim() boleh mengembalikan teks kalau isiannya belum bisa disimpan ke server.
function penyimpan(ket, kirim) {
  let jeda = 0;
  let urut = 0;
  return () => {
    clearTimeout(jeda);
    jeda = setTimeout(async () => {
      const u = ++urut;
      ket.className = 'ket';
      ket.textContent = 'Menyimpan…';
      try {
        const belum = await kirim();
        if (u === urut) ket.textContent = belum || 'Tersimpan ' + new Date().toTimeString().slice(0, 5);
      } catch (e) {
        if (u !== urut) return;
        ket.className = 'ket merah';
        ket.textContent = 'Belum tersimpan: ' + e.message;
      }
    }, 700);
  };
}
const pemberi = (ket) => (teks, merah) => { ket.className = 'ket' + (merah ? ' merah' : ''); ket.textContent = teks; };

// mampatkan mengecilkan foto di browser sebelum dikirim: sisi terpanjang paling besar 1000 piksel, disimpan sebagai
// WebP (atau JPEG kalau browsernya belum bisa), dan diturunkan lagi sampai di bawah 150 KB. Paket soal jadi ringan.
async function mampatkan(f) {
  const baca = (b) => new Promise((beres, gagal) => { const r = new FileReader(); r.onload = () => beres(r.result); r.onerror = gagal; r.readAsDataURL(b); });
  if (f.type === 'image/svg+xml') {
    if (f.size > 150 << 10) throw new Error('gambar SVG paling besar 150 KB');
    return { data: await baca(f), akhir: f.size };
  }
  const foto = await createImageBitmap(f).catch(() => { throw new Error('berkas itu bukan gambar yang bisa dibuka'); });
  let data = '';
  for (let sisi = 1000, mutu = 0.8; ; sisi = Math.round(sisi * 0.8), mutu -= 0.1) {
    const skala = Math.min(1, sisi / Math.max(foto.width, foto.height));
    const c = Object.assign(document.createElement('canvas'), { width: Math.round(foto.width * skala), height: Math.round(foto.height * skala) });
    const g = c.getContext('2d');
    g.fillStyle = '#fff';
    g.fillRect(0, 0, c.width, c.height);
    g.drawImage(foto, 0, 0, c.width, c.height);
    data = c.toDataURL('image/webp', mutu);
    if (!data.startsWith('data:image/webp')) data = c.toDataURL('image/jpeg', mutu);
    if (data.length * 0.75 <= 150 << 10 || mutu <= 0.45) break;
  }
  return { data, akhir: Math.round((data.length - data.indexOf(',')) * 0.75) };
}

// unduh menyerahkan isi ke browser sebagai berkas.
function unduh(nama, isi, jenis = 'application/octet-stream') {
  const a = h('a', { href: URL.createObjectURL(isi instanceof Blob ? isi : new Blob([isi], { type: jenis })), download: nama });
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 1000);
}
// csv menyusun tabel untuk dibuka di Excel: diawali tanda BOM supaya huruf beraksen terbaca benar.
const csv = (baris) => '\ufeff' + baris.map((b) => b.map((x) => { const t = String(x ?? ''); return /[",\n;]/.test(t) ? '"' + t.replaceAll('"', '""') + '"' : t; }).join(',')).join('\r\n');

// ---- impor soal dari dokumen ----
// Bentuk dokumennya sederhana: tiap soal satu kelompok paragraf, antarsoal dipisah satu baris kosong.
const TEMPLATE = `TEMPLATE IMPOR SOAL
Tulis tiap soal seperti contoh di bawah. Antarsoal dipisah satu baris kosong. Hapus contoh yang tidak dipakai.
Baris pertama tiap soal adalah pertanyaannya. Nomor di depan boleh ada, boleh tidak.
Gambar di dalam dokumen tidak ikut terimpor. Tambahkan gambar lewat penyunting soal setelah impor.

MAPEL: IPS Kelas 9

1. Contoh pilihan ganda: ibu kota Indonesia adalah ...
A. Bandung
*B. Jakarta
C. Surabaya
D. Medan

2. Contoh pilihan ganda kompleks (bintang di lebih dari satu pilihan): manakah yang termasuk pulau besar di Indonesia?
*A. Sumatra
B. Hokkaido
*C. Kalimantan
D. Luzon

3. Contoh benar atau salah: proklamasi dibacakan pada 17 Agustus 1945.
JAWABAN: Benar

4. Contoh menjodohkan: jodohkan provinsi dengan ibu kotanya.
Jawa Barat = Bandung
Bali = Denpasar
Jambi = Jambi
PENGECOH: Medan; Makassar

5. Contoh isian singkat (beberapa jawaban yang diterima dipisah titik koma): ibu kota Thailand adalah ...
JAWABAN: Bangkok; Krung Thep

6. Contoh esai (tanpa baris jawaban): jelaskan mengapa kerja sama antarnegara itu penting.
`;

function uraiSoal(teks) {
  const soal = [];
  let mapel = '';
  let lewat = 0;
  for (const blok of teks.replace(/\r/g, '').split(/\n\s*\n/)) {
    let baris = blok.split('\n').map((x) => x.trim()).filter(Boolean);
    const m = baris[0]?.match(/^MAPEL\s*:\s*(.+)$/i);
    if (m) { mapel = m[1].trim(); baris = baris.slice(1); }
    if (!baris.length || /^TEMPLATE IMPOR SOAL/i.test(baris[0])) continue;
    const kunci = (awalan) => { const i = baris.findIndex((x) => new RegExp('^' + awalan + '\\s*:', 'i').test(x)); return i < 0 ? null : baris.splice(i, 1)[0].replace(/^[^:]*:/, '').split(';').map((x) => x.trim()).filter(Boolean); };
    const jawab = kunci('JAWABAN');
    const pengecoh = kunci('PENGECOH') || [];
    const s = { mapel, tanya: baris[0].replace(/^\d+\s*[.)]\s*/, '') };
    const sisa = baris.slice(1);
    const huruf = /^\*?\s*[A-Ha-h]\s*[.)]\s+/;
    if (sisa.length >= 2 && sisa.every((x) => x.includes(' = '))) {
      const p = sisa.map((x) => x.split(' = ').map((y) => y.trim()));
      Object.assign(s, { jenis: 'jodoh', kiri: p.map((x) => x[0]), kanan: [...p.map((x) => x.slice(1).join(' = ')), ...pengecoh], kunci: p.map((_, i) => i) });
    } else if (sisa.length >= 2 && (sisa.some((x) => x.startsWith('*')) || sisa.every((x) => huruf.test(x)))) {
      const benar = sisa.map((x, i) => (x.startsWith('*') ? i : -1)).filter((i) => i >= 0);
      s.pilihan = sisa.map((x) => x.replace(huruf, '').replace(/^\*\s*/, ''));
      if (benar.length > 1) Object.assign(s, { jenis: 'pgk', kunci: benar });
      else if (benar.length === 1) s.kunci = benar[0];
      else { lewat++; continue; } // pilihan ganda tanpa tanda bintang: kuncinya tidak diketahui
    } else if (sisa.length) {
      s.tanya = baris.join('\n'); // pertanyaan lebih dari satu paragraf
      if (jawab) Object.assign(s, /^(benar|salah)$/i.test(jawab[0]) ? { jenis: 'bs', kunci: /^salah$/i.test(jawab[0]) ? 1 : 0 } : { jenis: 'isian', kunci: jawab });
      else s.jenis = 'esai';
    } else if (jawab?.length) {
      Object.assign(s, /^(benar|salah)$/i.test(jawab[0]) ? { jenis: 'bs', kunci: /^salah$/i.test(jawab[0]) ? 1 : 0 } : { jenis: 'isian', kunci: jawab });
    } else if (s.tanya.length >= 10) s.jenis = 'esai';
    else { lewat++; continue; }
    soal.push(s);
  }
  return { soal, lewat };
}

// bacaDocx mengambil teks dokumen Word. Berkas .docx adalah arsip zip; isinya ada di word/document.xml.
async function bacaDocx(f) {
  const b = new Uint8Array(await f.arrayBuffer());
  const d = new DataView(b.buffer);
  let e = b.length - 22;
  while (e >= 0 && d.getUint32(e, true) !== 0x06054b50) e--;
  if (e < 0) throw new Error('berkas itu bukan dokumen Word (.docx)');
  let o = d.getUint32(e + 16, true);
  for (let i = d.getUint16(e + 10, true); i > 0; i--) {
    const [cara, ukuran, pn, px, pk, lokal] = [d.getUint16(o + 10, true), d.getUint32(o + 20, true), d.getUint16(o + 28, true), d.getUint16(o + 30, true), d.getUint16(o + 32, true), d.getUint32(o + 42, true)];
    if (new TextDecoder().decode(b.subarray(o + 46, o + 46 + pn)) === 'word/document.xml') {
      const awal = lokal + 30 + d.getUint16(lokal + 26, true) + d.getUint16(lokal + 28, true);
      const data = b.subarray(awal, awal + ukuran);
      const xml = cara === 0 ? data : await new Response(new Blob([data]).stream().pipeThrough(new DecompressionStream('deflate-raw'))).arrayBuffer();
      const dok = new DOMParser().parseFromString(new TextDecoder().decode(xml), 'application/xml');
      return [...dok.getElementsByTagName('w:p')].map((par) => [...par.querySelectorAll('*')].map((x) =>
        (x.tagName === 'w:t' ? x.textContent : x.tagName === 'w:tab' ? ' ' : x.tagName === 'w:br' ? '\n' : '')).join('')).join('\n');
    }
    o += 46 + pn + px + pk;
  }
  throw new Error('dokumen Word itu tidak punya isi');
}

// buatDocx menyusun dokumen Word paling sederhana dari teks: arsip zip tanpa pemampatan berisi tiga berkas.
function buatDocx(teks) {
  const aman = (x) => x.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
  const berkas = [
    ['[Content_Types].xml', '<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>'],
    ['_rels/.rels', '<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>'],
    ['word/document.xml', '<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>'
      + teks.split('\n').map((x) => `<w:p><w:r><w:t xml:space="preserve">${aman(x)}</w:t></w:r></w:p>`).join('') + '</w:body></w:document>'],
  ].map(([nama, isi]) => [new TextEncoder().encode(nama), new TextEncoder().encode(isi)]);
  const crc = (u) => { let c = -1; for (const x of u) { c ^= x; for (let k = 0; k < 8; k++) c = (c >>> 1) ^ (0xedb88320 & -(c & 1)); } return ~c >>> 0; };
  const kepala = (tanda, nama, isi, ekor) => {
    const u = new Uint8Array((ekor ? 46 : 30) + nama.length);
    const v = new DataView(u.buffer);
    let o = 0;
    const t = (n, x) => { if (n === 4) v.setUint32(o, x, true); else v.setUint16(o, x, true); o += n; };
    t(4, tanda);
    if (ekor) t(2, 20);
    for (const [n, x] of [[2, 20], [2, 0x800], [2, 0], [2, 0], [2, 0x21], [4, crc(isi)], [4, isi.length], [4, isi.length], [2, nama.length], [2, 0]]) t(n, x);
    if (ekor) for (const [n, x] of [[2, 0], [2, 0], [2, 0], [4, 0], [4, ekor.letak]]) t(n, x);
    u.set(nama, o);
    return u;
  };
  const bagian = [];
  const pusat = [];
  let letak = 0;
  for (const [nama, isi] of berkas) {
    const k = kepala(0x04034b50, nama, isi);
    pusat.push(kepala(0x02014b50, nama, isi, { letak }));
    bagian.push(k, isi);
    letak += k.length + isi.length;
  }
  const akhir = new DataView(new ArrayBuffer(22));
  akhir.setUint32(0, 0x06054b50, true);
  akhir.setUint16(8, berkas.length, true);
  akhir.setUint16(10, berkas.length, true);
  akhir.setUint32(12, pusat.reduce((a, x) => a + x.length, 0), true);
  akhir.setUint32(16, letak, true);
  return new Blob([...bagian, ...pusat, akhir], { type: 'application/vnd.openxmlformats-officedocument.wordprocessingml.document' });
}

// ---- masuk ----

function layarMasuk(pesan) {
  clearInterval(detak);
  saya = null;
  sessionStorage.removeItem('cbt-staf');
  document.body.className = 'masuk';
  const nama = h('input', { required: true, maxlength: 40, autocomplete: 'username', autocapitalize: 'none', value: lokal.baca('nama', '') });
  const sandi = h('input', { type: 'password', required: true, autocomplete: 'current-password' });
  const galat = h('div', {}, pesan && h('p.galat', {}, pesan));
  const tombol = h('button.utama', { type: 'submit' }, 'Masuk');
  layar.replaceChildren(h('div.sempit', { style: 'margin: 12vh auto 0' }, kotak('Ruang staf ujian', h('form.isi', { onsubmit: async (e) => {
    e.preventDefault();
    tombol.disabled = true;
    try {
      saya = await ambil('POST', 'masuk', { nama: nama.value.trim(), sandi: sandi.value });
      sessionStorage.setItem('cbt-staf', JSON.stringify(saya));
      lokal.tulis('nama', saya.nama);
      susun();
    } catch (x) {
      galat.replaceChildren(h('p.galat', {}, x.message));
      tombol.disabled = false;
    }
  } },
  h('label', {}, 'Nama pengguna', nama), h('label', {}, 'Sandi', sandi), galat, tombol)),
  h('p.redup', {}, 'Akun pertama bernama admin. Sandinya ada di variabel SANDI_GURU, atau di log aplikasi ini di panel kalau belum diatur.')));
  (nama.value ? sandi : nama).focus();
  // Di demo, akun dan sandinya ditampilkan. Satu klik langsung masuk.
  fetch('/api/ujian', { cache: 'no-store' }).then((r) => r.json()).then(({ demo }) => {
    if (!demo || !tombol.isConnected) return;
    const f = tombol.closest('form');
    layar.querySelector('.sempit > .redup').replaceWith(kotak('Akun demo', h('div.isi', {},
      h('table', {}, h('tbody', {}, demo.akun.map((a) => h('tr', {}, h('td', {}, a.sebutan), h('td', {}, a.nama), h('td', {}, demo.sandi),
        h('td', {}, h('button.mini', { onclick: () => { nama.value = a.nama; sandi.value = demo.sandi; f.requestSubmit(); } }, 'Masuk')))))),
      h('p.redup', {}, `Semua isi demo kembali ke awal ${Math.max(1, Math.round(demo.sisa / 60))} menit lagi. Jangan isi data pribadi.`))));
  }).catch(() => {});
}

// Pita demo di atas ruang staf: kapan isinya kembali ke awal, dan tombol untuk mengembalikannya sekarang.
async function pitaDemo() {
  const { demo } = await fetch('/api/ujian', { cache: 'no-store' }).then((r) => r.json()).catch(() => ({}));
  const pita = document.getElementById('demo');
  pita.hidden = !demo;
  if (demo) pita.replaceChildren(h('span', {}, `Demo umum. Semua isinya kembali ke awal ${Math.max(1, Math.round(demo.sisa / 60))} menit lagi.`),
    h('button.mini', { onclick: () => ambil('POST', 'ulang').then(() => location.reload(), (e) => alert(e.message)) }, 'Kembalikan sekarang'));
}

// ---- kerangka ----

function susun() {
  const pengajar = bisa('soal');
  const bagian = [
    ['pantau', 'Pantau peserta', layarPantau, true],
    ['bank', 'Bank soal', layarBank, pengajar],
    ['koreksi', 'Koreksi esai', layarKoreksi, pengajar],
    ['laporan', 'Laporan', layarLaporan, bisa('nilai')],
    ['daftar', 'Daftar peserta', layarDaftar, kelola()],
    ['akun', 'Akun staf', layarAkun, kelola()],
    ['peran', 'Peran dan izin', layarPeran, kelola()],
    ['setelan', 'Setelan', layarSetelan, kelola()],
    ['sandi', 'Ganti sandi', layarSandi, saya.nama !== 'admin'],
  ].filter((b) => b[3]);
  const buka = (id) => {
    clearInterval(detak);
    const b = bagian.find((x) => x[0] === id) || bagian[0];
    sessionStorage.setItem('cbt-staf-menu', b[0]);
    menu.replaceChildren(...bagian.map((x) => h('button' + (x === b ? '.kini' : ''), { onclick: () => buka(x[0]) }, x[1])));
    layar.replaceChildren();
    b[2](layar);
  };
  document.body.className = '';
  document.getElementById('siapa').textContent = saya.tampil;
  document.getElementById('peran').textContent = (saya.sebutan || saya.peran) + (saya.kelas ? ' ' + saya.kelas : '');
  document.getElementById('keluar').onclick = () => ambil('POST', 'keluar').catch(() => {}).finally(() => layarMasuk());
  buka(sessionStorage.getItem('cbt-staf-menu'));
  pitaDemo();
}

// ---- pantau ----

function layarPantau(wadah) {
  const bolehKunci = bisa('kunci');
  const lihatNilai = bisa('nilai');
  const judul = h('h1');
  const rincian = h('span');
  const deret = h('div.deret');
  const badan = h('tbody');
  const ket = h('span.ket', { role: 'status' });
  const kabar = pemberi(ket);
  const kelas = h('select', { 'aria-label': 'Kelas', onchange: () => { lokal.tulis('kelas', kelas.value); muat(); } });
  const hanya = h('input', { type: 'checkbox', onchange: () => muat() });
  const jam = (t) => (t ? t.slice(11, 16) : '');
  const aksi = (p, apa) => ambil('POST', `peserta/${p.no}/${apa}`).then((j) => { kabar(j.pesan); muat(); }, (e) => kabar(e.message, true));
  // Perangkat siswa mengirim kabar tiap 30 detik. Yang kabarnya lebih tua dari 75 detik dianggap terputus.
  const online = (p) => !p.kirim && p.terlihat != null && p.terlihat <= 75;
  const lama = (d) => (d < 120 ? `${d} dtk` : d < 7200 ? `${Math.round(d / 60)} mnt` : `${Math.round(d / 3600)} jam`);
  const keadaan = (p) => {
    if (p.kirim) return p.esai ? `Selesai, ${p.esai} esai belum dikoreksi` : 'Selesai';
    if (p.kunci) return h('span.cap', {}, 'Terkunci');
    if (!p.unduh) return 'Belum unduh';
    if (p.waktu != null && p.waktu <= 0) return h('span.merah', {}, 'Waktu habis');
    return online(p) ? 'Mengerjakan' + (p.waktu != null ? `, sisa ${lama(p.waktu)}` : '') : h('span.merah', {}, p.terlihat == null ? 'Terputus' : `Terputus ${lama(p.terlihat)}`);
  };
  const kotakLog = h('div');
  let dibuka = 0;
  async function bukaLog(no) {
    dibuka = no;
    const d = await ambil('GET', 'log/' + no).catch((e) => { kabar(e.message, true); return null; });
    if (!d || dibuka !== no) return;
    kotakLog.replaceChildren(h('section.kotak', {},
      h('h2', {}, `Log kegiatan: ${d.nama}`, h('span.ket', {}, [d.nomor, d.kelas].filter(Boolean).join(' · ')),
        h('button.mini', { onclick: () => { dibuka = 0; kotakLog.replaceChildren(); muat(); } }, 'Tutup')),
      h('div.gulir', { style: 'max-height:40vh' }, h('table', {}, h('tbody', {},
        d.log.length ? d.log.map((x) => h('tr', {}, h('td.angka', {}, (x.w || '').slice(5, 19)), h('td.panjang', {}, x.ket)))
          : h('tr', {}, h('td.kosong', {}, 'Lognya sudah dihapus. Kegiatan berikutnya dicatat lagi.')))))));
    kotakLog.scrollIntoView({ block: 'nearest' });
  }

  async function muat() {
    const d = await ambil('GET', 'pantau').catch(() => null);
    if (!d) return;
    const semuaKelas = [...new Set([...d.kelas, ...d.peserta.map((p) => p.kelas)].filter(Boolean))];
    const dipilih = kelas.value || lokal.baca('kelas', '');
    kelas.replaceChildren(h('option', { value: '' }, 'Semua kelas'), ...semuaKelas.map((k) => h('option', { selected: k === dipilih }, k)));
    kelas.hidden = semuaKelas.length < 2;
    const p = d.peserta.filter((x) => (kelas.hidden || !kelas.value || x.kelas === kelas.value) && (!hanya.checked || x.kunci || x.langgar > 0));
    const kirim = p.filter((x) => x.kirim);
    const terkunci = p.filter((x) => x.kunci).length;
    const terputus = p.filter((x) => x.unduh && !x.kirim && !online(x)).length;
    tombolLog.textContent = `Hapus log (${kb(d.log)})`;
    // Pintu ujian: satu tombol per kelas. Yang sedang ditutup tampil gelap.
    const semuaTutup = d.tertutup.includes('*');
    const tutupKah = (k) => semuaTutup || d.tertutup.some((x) => x.toLowerCase() === k.toLowerCase());
    const yangTampak = saya.izin.includes('kelas') && !kelola() ? semuaKelas.filter((k) => k.toLowerCase() === (saya.kelas || '').toLowerCase()) : semuaKelas;
    pintu.replaceChildren(...[h('span.redup', {}, 'Buka tutup ujian:'),
      ...yangTampak.map((k) => h('button.mini' + (tutupKah(k) ? '.utama' : ''), { title: tutupKah(k) ? 'Klik untuk membuka' : 'Klik untuk menutup', onclick: () => setPintu(k, !tutupKah(k)) }, `${k}: ${tutupKah(k) ? 'tutup' : 'buka'}`)),
      yangTampak.length === semuaKelas.length && h('button.mini', { onclick: () => confirm('Tutup ujian untuk semua kelas? Yang sedang mengerjakan tertahan sampai dibuka lagi.') && setPintu('*', true) }, 'Tutup semua'),
      yangTampak.length === semuaKelas.length && h('button.mini', { onclick: () => setPintu('*', false) }, 'Buka semua'),
      d.tertutup.length > 0 && h('span.cap', {}, semuaTutup ? 'Semua kelas ditutup' : 'Ditutup: ' + d.tertutup.join(', '))].filter(Boolean));
    pintu.hidden = !bolehKunci;
    judul.textContent = d.judul;
    rincian.textContent = `${d.soal} soal · ${d.menit} menit · paket ${kb(d.ukuran)}` + (d.batas ? ` · terkunci setelah ${d.batas} pelanggaran` : '');
    const sel = (angka, teks, merah) => h('div', {}, h('b' + (merah ? '.merah' : ''), {}, String(angka)), h('span', {}, teks));
    deret.replaceChildren(sel(p.length, 'Masuk'), sel(p.filter(online).length, 'Online'), sel(terputus, 'Terputus', terputus > 0), sel(kirim.length, 'Selesai'),
      sel(terkunci, 'Terkunci', terkunci > 0), sel(d.antre, 'Antre'),
      lihatNilai && sel(kirim.length ? Math.round(kirim.reduce((a, x) => a + x.nilai, 0) / kirim.length * 10) / 10 : '-', 'Rata-rata'));
    badan.replaceChildren(...p.map((x) => h('tr' + (x.kunci ? '.terkunci' : x.no === dibuka ? '.dibuka' : ''), {},
      h('td.angka', {}, x.nomor),
      h('td', {}, h('i.titik' + (online(x) ? '.hidup' : ''), { title: online(x) ? 'Online' : 'Tidak tersambung' }),
        h('a', { href: '#', title: 'Lihat log kegiatan', onclick: (e) => { e.preventDefault(); bukaLog(x.no); } }, x.nama)),
      h('td', {}, x.kelas), h('td.angka', {}, jam(x.unduh)), h('td.angka', {}, jam(x.kirim)),
      h('td.angka', {}, x.unduh ? `${x.jawab}/${d.soal}` : ''),
      h('td.angka' + (x.langgar ? '.merah' : ''), { title: x.sebab }, x.langgar ? String(x.langgar) : ''),
      h('td', {}, keadaan(x)),
      lihatNilai && h('td.nilai', {}, x.kirim ? String(x.nilai) : ''),
      bolehKunci && h('td', {}, !x.kirim && h('div.alat', {}, x.kunci
        ? h('button.mini.utama', { onclick: () => aksi(x, 'buka') }, 'Buka kunci')
        : x.unduh && h('button.mini', { onclick: () => aksi(x, 'kunci') }, 'Kunci'),
      x.unduh && h('button.mini', { title: 'Mengumpulkan jawaban terakhir yang dikabarkan perangkatnya', onclick: () => confirm(`Kumpulkan jawaban ${x.nama} sekarang?`) && aksi(x, 'kumpul') }, 'Kumpulkan'),
      d.daftar && x.unduh && !x.lepas && h('button.mini', { title: 'Mengizinkan nomor ini masuk dari perangkat lain', onclick: () => aksi(x, 'lepas') }, 'Lepas'))))));
    if (!p.length) badan.replaceChildren(h('tr', {}, h('td.kosong', { colspan: 10 }, 'Belum ada peserta.')));
  }

  const unduh = async () => {
    try {
      const a = h('a', { href: URL.createObjectURL(await (await ambil('GET', 'hasil.csv', null, true)).blob()), download: 'hasil-ujian.csv' });
      a.click();
      URL.revokeObjectURL(a.href);
    } catch (e) {
      kabar(e.message, true);
    }
  };
  const hapus = () => confirm('Hapus semua peserta dan hasilnya? Tidak bisa dibatalkan.')
    && ambil('DELETE', 'hasil').then((j) => { kabar(j.pesan); muat(); }, (e) => kabar(e.message, true));
  const tombolLog = h('button', { title: 'Membuang riwayat kegiatan. Nilai, jawaban, dan keadaan kunci tetap.', onclick: () => confirm('Hapus log kegiatan semua peserta? Nilai, jawaban, dan keadaan kunci tidak ikut terhapus.')
    && ambil('DELETE', 'log').then((j) => { kabar(j.pesan); kotakLog.replaceChildren(); dibuka = 0; muat(); }, (e) => kabar(e.message, true)) }, 'Hapus log');
  const pintu = h('div.isi.alat', { style: 'border-top:1px solid var(--garis)' });
  const setPintu = (kelas, tutup) => ambil('POST', 'pintu', { kelas, tutup }).then((j) => { kabar(j.pesan); muat(); }, (e) => kabar(e.message, true));
  const kumpul = (habis) => confirm(habis ? 'Kumpulkan jawaban semua peserta yang waktunya sudah habis?' : 'Kumpulkan jawaban SEMUA peserta yang belum mengirim? Mereka tidak bisa melanjutkan lagi.')
    && ambil('POST', 'kumpul', { habis }).then((j) => { kabar(j.pesan); muat(); }, (e) => kabar(e.message, true));
  const kepala = ['Nomor', 'Nama', 'Kelas', 'Unduh', 'Kirim', 'Terjawab', 'Langgar', 'Keadaan', lihatNilai && 'Nilai', bolehKunci && ''].filter((x) => x !== false);
  wadah.replaceChildren(h('div.judul', {}, judul, rincian),
    h('section.kotak', {}, deret),
    h('section.kotak', {},
      h('h2', {}, 'Peserta', ket),
      h('div.isi.alat', {}, kelas, h('label.centang', {}, hanya, 'Hanya yang melanggar'),
        lihatNilai && h('button.dorong', { onclick: unduh }, 'Unduh hasil (CSV)'),
        bolehKunci && h('button', { onclick: () => kumpul(true) }, 'Kumpulkan yang waktunya habis'),
        bolehKunci && h('button', { onclick: () => kumpul(false) }, 'Kumpulkan semua'),
        kelola() && tombolLog,
        kelola() && h('button.bahaya', { onclick: hapus }, 'Hapus semua hasil')),
      pintu,
      h('div.gulir', {}, h('table', {}, h('thead', {}, h('tr', {}, ...kepala.map((x, i) => h('th' + ([0, 3, 4, 5, 6, 8].includes(i) && x ? '.angka' : ''), {}, x)))), badan))),
    kotakLog);
  muat();
  detak = setInterval(() => { if (!document.hidden) muat(); }, 5000);
}

// ---- bank soal ----

function layarBank(wadah) {
  let soal = [];
  let dibuka = 0;
  const pilih = new Set(lokal.baca('pilih', []));
  const badan = h('tbody');
  const editor = h('div.lekat');
  const ket = h('span.ket', { role: 'status' });
  const kabar = pemberi(ket);
  const mapel = h('select', { 'aria-label': 'Mata pelajaran', onchange: () => gambar() });
  const jenis = h('select', { 'aria-label': 'Jenis soal', onchange: () => gambar() }, h('option', { value: '' }, 'Semua jenis'), Object.entries(JENIS).map(([k, v]) => h('option', { value: k }, v)));
  const cari = h('input.lebar', { type: 'search', placeholder: 'Cari isi soal', 'aria-label': 'Cari isi soal', oninput: () => gambar() });
  const daftarMapel = h('datalist', { id: 'daftar-mapel' });

  // Isian terbit ikut disimpan sebagai draf, supaya tidak hilang kalau halaman tertutup.
  const draf = lokal.baca('terbit', { judul: '', menit: 60, acak: false, kosongkan: true });
  const tJudul = h('input', { required: true, maxlength: 120, value: draf.judul });
  const tMenit = h('input', { type: 'number', required: true, min: 1, max: 600, value: draf.menit });
  const tAcak = h('input', { type: 'checkbox', checked: draf.acak });
  const tKosong = h('input', { type: 'checkbox', checked: draf.kosongkan });
  const tTombol = h('button.utama', { type: 'submit' });
  const simpanDraf = () => {
    lokal.tulis('terbit', { judul: tJudul.value, menit: tMenit.value, acak: tAcak.checked, kosongkan: tKosong.checked });
    lokal.tulis('pilih', [...pilih]);
    tTombol.textContent = `Terbitkan ${pilih.size} soal`;
    tTombol.disabled = !pilih.size;
  };
  const terbit = async (paksa) => {
    const isi = { judul: tJudul.value.trim(), menit: Number(tMenit.value), soal: soal.filter((s) => pilih.has(s.id)).map((s) => s.id), acak: tAcak.checked, kosongkan: tKosong.checked, paksa };
    if (!paksa && !confirm(`Terbitkan "${isi.judul}" dengan ${isi.soal.length} soal? Ujian yang sekarang diganti.`)) return;
    try {
      kabar((await ambil('POST', 'terbit', isi)).pesan);
    } catch (e) {
      if (e.status === 409 && confirm(e.message + '. Tetap terbitkan?')) return terbit(true);
      kabar(e.message, true);
    }
  };

  const tampak = () => soal.filter((s) => (!mapel.value || s.mapel === mapel.value) && (!jenis.value || s.jenis === jenis.value)
    && (!cari.value || s.tanya.toLowerCase().includes(cari.value.toLowerCase())));
  function gambar() {
    const semua = [...new Set(soal.map((s) => s.mapel))].sort();
    const dipilih = mapel.value;
    mapel.replaceChildren(h('option', { value: '' }, `Semua mapel (${soal.length})`), ...semua.map((m) => h('option', { selected: m === dipilih }, m)));
    daftarMapel.replaceChildren(...semua.map((m) => h('option', { value: m })));
    const t = tampak();
    badan.replaceChildren(...t.map((s) => h('tr' + (s.id === dibuka ? '.dibuka' : ''), {},
      h('td', {}, h('input', { type: 'checkbox', 'aria-label': 'Pilih soal ' + s.id, checked: pilih.has(s.id), onchange: (e) => { if (e.target.checked) pilih.add(s.id); else pilih.delete(s.id); simpanDraf(); } })),
      h('td.angka', {}, String(s.id)),
      h('td.panjang', {}, h('a', { href: '#', onclick: (e) => { e.preventDefault(); sunting(s.id); } }, s.tanya),
        h('small', {}, s.mapel + (kelola() ? ' · ' + s.pemilik : ''))),
      h('td', {}, h('span.tanda', {}, JENIS[s.jenis]), s.gambar && h('span.tanda', {}, 'Gambar')))));
    if (!t.length) badan.replaceChildren(h('tr', {}, h('td.kosong', { colspan: 4 }, soal.length ? 'Tidak ada soal yang cocok.' : 'Bank soal masih kosong. Buat soal baru atau impor dari JSON.')));
    for (const id of [...pilih]) if (!soal.some((s) => s.id === id)) pilih.delete(id);
    simpanDraf();
  }
  async function muat() {
    soal = (await ambil('GET', 'bank')).soal;
    gambar();
  }
  const tutup = () => {
    dibuka = 0;
    editor.replaceChildren(kotak('Penyunting soal', h('p.kosong', {}, 'Klik soal di daftar untuk mengubahnya, atau buat soal baru.')));
    gambar();
  };

  // Penyunting satu soal. Soal lama disimpan ke server setiap berubah. Soal baru menjadi draf di perangkat sampai
  // isinya lengkap, lalu dibuat di server.
  async function sunting(id) {
    let d;
    try {
      d = id ? await ambil('GET', 'bank/' + id) : lokal.baca('draf-soal', { jenis: 'pg', mapel: mapel.value, tanya: '' });
    } catch (e) {
      return kabar(e.message, true);
    }
    dibuka = id;
    gambar();
    let gbr = d.gambar || '';
    const status = h('span.ket');
    const judul = h('span', {}, id ? `Soal nomor ${id}` : 'Soal baru');
    const fJenis = h('select', {}, Object.entries(JENIS).map(([k, v]) => h('option', { value: k, selected: k === (d.jenis || 'pg') }, v)));
    const fMapel = h('input', { maxlength: 60, list: 'daftar-mapel', value: d.mapel || '' });
    const fTanya = h('textarea', { rows: 4 }, d.tanya || '');
    const pratinjau = h('div');
    const jawab = h('div');
    const teksOpsi = () => [...jawab.querySelectorAll('.baris-opsi input[type=text]')].map((x) => x.value.trim());

    // Isi bagian jawaban untuk tiap jenis soal: susun() menggambarnya, baca() mengambil nilainya.
    const bagian = {
      pg: {
        susun: (isi = d.pilihan || ['', '', '', ''], kunci = Number.isInteger(d.kunci) ? d.kunci : 0) => opsi(isi, 'radio', [kunci]),
        baca: () => ({ pilihan: teksOpsi(), kunci: tercentang()[0] ?? 0 }),
        sah: (v) => v.pilihan.every(Boolean),
      },
      pgk: {
        susun: (isi = d.pilihan || ['', '', '', ''], kunci = Array.isArray(d.kunci) ? d.kunci : []) => opsi(isi, 'checkbox', kunci),
        baca: () => ({ pilihan: teksOpsi(), kunci: tercentang() }),
        sah: (v) => v.pilihan.every(Boolean) && v.kunci.length > 0,
      },
      bs: {
        susun: () => jawab.replaceChildren(h('label', {}, 'Pernyataan di atas'), ...['Benar', 'Salah'].map((t, i) => h('label.centang', { style: 'margin-right:16px' },
          h('input', { type: 'radio', name: 'kunci', value: i, checked: (d.jenis === 'bs' ? d.kunci : 0) === i }), t))),
        baca: () => ({ kunci: tercentang()[0] ?? 0 }),
        sah: () => true,
      },
      jodoh: {
        susun: () => {
          const pasang = d.jenis === 'jodoh' ? d.kiri.map((k, i) => [k, d.kanan[d.kunci[i]]]) : [['', ''], ['', ''], ['', '']];
          const lebih = d.jenis === 'jodoh' ? d.kanan.filter((_, i) => !d.kunci.includes(i)) : [];
          const baris = h('div');
          const gbrBaris = (isi) => baris.replaceChildren(...isi.map((p, i) => h('div.baris-opsi', {},
            h('input', { type: 'text', 'aria-label': 'Kiri ' + (i + 1), placeholder: 'Pernyataan', value: p[0] }), h('b', {}, '→'),
            h('input', { type: 'text', 'aria-label': 'Kanan ' + (i + 1), placeholder: 'Pasangannya', value: p[1] }),
            isi.length > 2 && h('button.mini', { type: 'button', 'aria-label': 'Hapus pasangan ' + (i + 1), onclick: () => { gbrBaris(bacaPasang().filter((_, j) => j !== i)); simpan(); } }, '×'))),
          isi.length < 8 && h('button.mini', { type: 'button', onclick: () => gbrBaris([...bacaPasang(), ['', '']]) }, 'Tambah pasangan'));
          gbrBaris(pasang);
          jawab.replaceChildren(h('label', {}, 'Pasangan yang benar (urutan kanan diacak saat ujian terbit)'), baris,
            h('label', { style: 'margin-top:8px' }, 'Pengecoh di sisi kanan, satu per baris (boleh kosong)', h('textarea', { rows: 2, id: 'pengecoh' }, lebih.join('\n'))));
        },
        baca: () => {
          const p = bacaPasang();
          const lebih = jawab.querySelector('#pengecoh').value.split('\n').map((x) => x.trim()).filter(Boolean);
          return { kiri: p.map((x) => x[0]), kanan: [...p.map((x) => x[1]), ...lebih], kunci: p.map((_, i) => i) };
        },
        sah: (v) => v.kiri.every(Boolean) && v.kanan.every(Boolean) && v.kanan.length <= 8,
      },
      isian: {
        susun: () => jawab.replaceChildren(h('label', {}, 'Jawaban yang diterima, satu per baris (huruf besar-kecil tidak dibedakan)',
          h('textarea', { rows: 3, id: 'kunci-isian' }, d.jenis === 'isian' ? d.kunci.join('\n') : ''))),
        baca: () => ({ kunci: jawab.querySelector('#kunci-isian').value.split('\n').map((x) => x.trim()).filter(Boolean) }),
        sah: (v) => v.kunci.length > 0,
      },
      esai: {
        susun: () => jawab.replaceChildren(h('p.redup', {}, 'Siswa menulis jawabannya sendiri. Guru memberi skor 0 sampai 100 di menu Koreksi esai, dan nilai siswa keluar setelah itu.')),
        baca: () => ({}),
        sah: () => true,
      },
    };
    const tercentang = () => [...jawab.querySelectorAll('[name=kunci]')].map((x, i) => (x.checked ? i : -1)).filter((i) => i >= 0);
    const bacaPasang = () => [...jawab.querySelectorAll('.baris-opsi')].map((b) => [...b.querySelectorAll('input')].map((x) => x.value.trim()));
    function opsi(isi, macam, kunci) {
      const lagi = (baru, k) => { bagian[fJenis.value].susun(baru, macam === 'radio' ? k[0] ?? 0 : k); simpan(); };
      jawab.replaceChildren(h('label', {}, macam === 'radio' ? 'Pilihan jawaban, tandai satu yang benar' : 'Pilihan jawaban, centang semua yang benar'),
        ...isi.map((p, i) => h('div.baris-opsi', {},
          h('input', { type: macam, name: 'kunci', 'aria-label': 'Benar: ' + HURUF[i], checked: kunci.includes(i) }), h('b', {}, HURUF[i]),
          h('input', { type: 'text', 'aria-label': 'Pilihan ' + HURUF[i], value: p }),
          isi.length > 2 && h('button.mini', { type: 'button', 'aria-label': 'Hapus pilihan ' + HURUF[i],
            onclick: () => lagi(teksOpsi().filter((_, j) => j !== i), tercentang().filter((k) => k !== i).map((k) => (k > i ? k - 1 : k))) }, '×'))),
        isi.length < 6 && h('button.mini', { type: 'button', onclick: () => lagi([...teksOpsi(), ''], tercentang()) }, 'Tambah pilihan'));
    }

    const nilai = () => ({ jenis: fJenis.value, mapel: fMapel.value.trim(), tanya: fTanya.value.trim(), gambar: gbr || undefined, ...bagian[fJenis.value].baca() });
    const simpan = penyimpan(status, async () => {
      const v = nilai();
      if (!v.mapel || !v.tanya || !bagian[v.jenis].sah(v)) {
        if (id) return 'Belum lengkap, yang tersimpan masih isi sebelumnya';
        lokal.tulis('draf-soal', { jenis: v.jenis, mapel: v.mapel, tanya: v.tanya });
        return 'Belum lengkap, draf disimpan di perangkat ini';
      }
      if (id) await ambil('PUT', 'bank/' + id, v);
      else {
        dibuka = id = (await ambil('POST', 'bank', v)).id;
        lokal.buang('draf-soal');
        judul.textContent = `Soal nomor ${id}`;
        hapus.hidden = false;
      }
      muat();
    });
    const gambarPratinjau = () => pratinjau.replaceChildren(...(gbr ? [h('img.gambar', { src: gbr, alt: 'Gambar soal' }),
      h('button.mini', { type: 'button', onclick: () => { gbr = ''; gambarPratinjau(); simpan(); } }, 'Buang gambar')] : []));
    const berkas = h('input', { type: 'file', accept: 'image/*', onchange: async () => {
      const f = berkas.files[0];
      berkas.value = '';
      if (!f) return;
      try {
        const m = await mampatkan(f);
        gbr = m.data;
        gambarPratinjau();
        simpan();
        kabar(m.akhir < f.size ? `Gambar ${kb(f.size)} dimampatkan menjadi ${kb(m.akhir)}.` : `Gambar ${kb(m.akhir)} dipakai apa adanya.`);
      } catch (e) {
        kabar(e.message, true);
      }
    } });
    const hapus = h('button.mini.bahaya', { type: 'button', hidden: !id, onclick: async () => {
      if (!confirm('Hapus soal ini dari bank?')) return;
      try {
        await ambil('DELETE', 'bank/' + id);
        tutup();
        muat();
      } catch (e) {
        kabar(e.message, true);
      }
    } }, 'Hapus');
    fJenis.onchange = () => bagian[fJenis.value].susun();
    bagian[fJenis.value].susun();
    gambarPratinjau();
    editor.replaceChildren(h('section.kotak', {},
      h('h2', {}, judul, status, hapus, h('button.mini', { type: 'button', onclick: tutup }, 'Tutup')),
      h('form.isi', { oninput: simpan, onchange: simpan, onsubmit: (e) => e.preventDefault() },
        h('div.kisi', {}, h('label', {}, 'Jenis soal', fJenis), h('label', {}, 'Mata pelajaran', fMapel)),
        h('label', {}, 'Pertanyaan', fTanya),
        h('label', {}, 'Gambar (boleh kosong, dimampatkan otomatis)', berkas), pratinjau, jawab)));
    (id ? fTanya : fMapel).focus();
  }

  const impor = h('input', { type: 'file', accept: '.docx,.txt,.json', hidden: true, onchange: async () => {
    const f = impor.files[0];
    impor.value = '';
    if (!f) return;
    try {
      const nama = f.name.toLowerCase();
      const isi = nama.endsWith('.json') ? JSON.parse(await f.text()) : uraiSoal(nama.endsWith('.docx') ? await bacaDocx(f) : await f.text());
      if (!isi.soal?.length) throw new Error('tidak ada soal yang terbaca, cocokkan dengan templatenya');
      if (!isi.mapel && !isi.judul && isi.soal.some((x) => !x.mapel)) isi.mapel = prompt('Mata pelajaran untuk soal di berkas ini:') || '';
      if (isi.lewat && !confirm(`${isi.soal.length} soal terbaca. Lanjut impor?`)) return;
      kabar((await ambil('POST', 'bank', isi)).pesan);
      muat();
    } catch (e) {
      kabar('Berkas ditolak: ' + e.message, true);
    }
  } });

  wadah.replaceChildren(h('div.judul', {}, h('h1', {}, 'Bank soal'), h('span', {}, 'Centang soal, lalu terbitkan sebagai ujian.')),
    daftarMapel,
    h('div.dua', {},
      h('div', {},
        h('section.kotak', {},
          h('h2', {}, 'Daftar soal', ket),
          h('div.isi.alat', {}, mapel, jenis, cari, h('button.utama', { onclick: () => sunting(0) }, 'Soal baru'), h('button', { title: 'Dari dokumen Word (.docx), teks (.txt), atau JSON', onclick: () => impor.click() }, 'Impor dokumen'),
            h('button', { title: 'Dokumen Word berisi contoh tiap jenis soal', onclick: () => unduh('template-soal.docx', buatDocx(TEMPLATE)) }, 'Unduh template'), impor),
          h('div.gulir.tinggi', {}, h('table', {}, h('thead', {}, h('tr', {},
            h('th', {}, h('input', { type: 'checkbox', 'aria-label': 'Pilih semua yang tampil', onchange: (e) => { for (const s of tampak()) if (e.target.checked) pilih.add(s.id); else pilih.delete(s.id); gambar(); } })),
            ...['No', 'Pertanyaan', 'Jenis'].map((x) => h('th', {}, x)))), badan))),
        kotak('Terbitkan ujian dari soal yang dicentang',
          h('form.isi', { oninput: simpanDraf, onsubmit: (e) => { e.preventDefault(); terbit(false); } },
            h('div.kisi', {}, h('label.panjang', {}, 'Judul ujian', tJudul), h('label', {}, 'Lama (menit)', tMenit)),
            h('div.alat', {}, h('label.centang', {}, tAcak, 'Acak urutan soal'), h('label.centang', {}, tKosong, 'Hapus peserta dan hasil ujian sebelumnya'), h('span.dorong'), tTombol)))),
      editor));
  tutup();
  muat().catch((e) => kabar(e.message, true));
}

// ---- koreksi esai ----

async function layarKoreksi(wadah) {
  const hanya = h('input', { type: 'checkbox', checked: lokal.baca('koreksi-belum', true), onchange: () => { lokal.tulis('koreksi-belum', hanya.checked); gambar(); } });
  const isi = h('div');
  let d = { esai: [] };
  function gambar() {
    const per = new Map();
    for (const e of d.esai) if (!hanya.checked || e.skor == null || e.baru) per.set(e.soal, [...(per.get(e.soal) || []), e]);
    isi.replaceChildren(...[...per].map(([no, daftar]) => kotak(`Soal nomor ${no}`,
      h('p.soal-esai', {}, daftar[0].tanya || '(soal dari ujian sebelumnya)'),
      ...daftar.map((e) => {
        const status = h('span.ket');
        const skor = h('input', { type: 'number', min: 0, max: 100, 'aria-label': `Skor ${e.nama}`, placeholder: 'Skor', value: e.skor ?? '' });
        const simpan = penyimpan(status, async () => {
          const v = Number(skor.value);
          if (skor.value === '' || v < 0 || v > 100) return 'Isi 0 sampai 100';
          await ambil('POST', 'koreksi', { peserta: e.peserta, soal: e.soal, skor: v });
          Object.assign(e, { skor: v, baru: true }); // tetap tampil sampai daftar dimuat ulang, supaya bisa diralat
        });
        skor.oninput = simpan;
        return h('div.esai', {}, h('div', {}, h('b', {}, e.nama), h('br'), h('span.redup', {}, [e.nomor, e.kelas].filter(Boolean).join(' · '))),
          h('p', {}, e.jawab),
          h('div', {}, skor, h('div.alat', { style: 'margin-top:4px' }, ...[0, 50, 100].map((n) => h('button.mini', { type: 'button', onclick: () => { skor.value = n; simpan(); } }, String(n)))), status));
      }))));
    if (!per.size) isi.replaceChildren(kotak('Jawaban esai', h('p.kosong', {}, d.esai.length ? 'Semua jawaban esai sudah dikoreksi.' : 'Belum ada jawaban esai yang masuk.')));
  }
  wadah.replaceChildren(h('div.judul', {}, h('h1', {}, 'Koreksi esai'), h('span', {}, 'Skor 0 sampai 100 untuk tiap jawaban, tersimpan sendiri.'),
    h('label.centang', { style: 'margin-left:auto' }, hanya, 'Hanya yang belum dikoreksi')), isi);
  d = await ambil('GET', 'koreksi').catch(() => d);
  gambar();
}

// ---- laporan ----

async function layarLaporan(wadah) {
  const ket = h('span.ket', { role: 'status' });
  const kabar = pemberi(ket);
  const isi = h('div');
  let d = null;
  const persen = (a, b) => (b ? Math.round(a / b * 100) + '%' : '');
  const tabel = (kepala, baris, angka = []) => h('div.gulir', {}, h('table', {},
    h('thead', {}, h('tr', {}, kepala.map((x, i) => h('th' + (angka.includes(i) ? '.angka' : ''), {}, x)))),
    h('tbody', {}, baris.length ? baris.map((b) => h('tr', {}, b.map((x, i) => h('td' + (angka.includes(i) ? '.angka' : i === b.panjang ? '.panjang' : ''), {}, x ?? ''))))
      : h('tr', {}, h('td.kosong', { colspan: kepala.length }, 'Belum ada data.')))));
  const rekap = () => [d.semua, ...d.kelas].map((k) => [k.kelas, k.masuk, k.selesai, k.rata, k.tinggi, k.rendah, d.kkm ? k.tuntas : '', k.langgar, k.terkunci]);
  const butir = () => d.butir.map((b) => [b.no, b.tanya, JENIS[b.jenis], b.dijawab, b.jenis === 'esai' ? '' : b.benar,
    b.jenis === 'esai' ? (b.skor == null ? '' : 'skor ' + b.skor) : persen(b.benar, d.semua.selesai)]);
  const nilai = () => d.peserta.map((p) => [p.nomor, p.nama, p.kelas, p.kirim ? p.benar + '/' + p.jumlah : '', p.kirim ? (p.esai ? 'menunggu koreksi' : p.nilai) : '', p.menit, p.langgar || '', p.kirim ? 'Selesai' : 'Belum kirim']);
  const K = { rekap: ['Kelas', 'Masuk', 'Selesai', 'Rata-rata', 'Tertinggi', 'Terendah', 'Tuntas', 'Pelanggaran', 'Terkunci'],
    butir: ['No', 'Soal', 'Jenis', 'Dijawab', 'Benar', 'Tingkat benar'], nilai: ['Nomor', 'Nama', 'Kelas', 'Benar', 'Nilai', 'Menit', 'Langgar', 'Keadaan'] };
  const simpanCsv = (apa, baris) => unduh(`laporan-${apa}.csv`, csv([[d.judul], [], K[apa], ...baris]), 'text/csv');

  const sumber = h('select', { 'aria-label': 'Ujian yang ditampilkan', onchange: () => muat() }, h('option', { value: '' }, 'Ujian yang sekarang'));
  let arsip = null; // isi arsip yang sedang dibuka, untuk diunduh
  async function muatArsip() {
    const a = await ambil('GET', 'arsip').catch(() => null);
    if (!a) return (sumber.hidden = true);
    const dipilih = sumber.value;
    sumber.replaceChildren(h('option', { value: '' }, 'Ujian yang sekarang'), ...a.arsip.map((x) => h('option', { value: x.nama, selected: x.nama === dipilih },
      `Arsip ${x.nama.slice(0, 10)} ${x.nama.slice(11, 16).replace('-', '.')} ${x.nama.slice(20, -5).replaceAll('-', ' ')} (${kb(x.ukuran)})`)));
  }
  async function muat() {
    arsip = sumber.value ? await ambil('GET', 'arsip/' + sumber.value).catch((e) => { kabar(e.message, true); return null; }) : null;
    d = sumber.value ? arsip?.laporan : await ambil('GET', 'laporan').catch((e) => { kabar(e.message, true); return null; });
    tArsip.hidden = !arsip;
    if (!d) return;
    judulUjian.textContent = `${d.judul} · ${d.soal} soal · ${d.menit} menit` + (d.kkm ? ` · KKM ${d.kkm}` : '');
    const s = d.semua;
    const sel = (angka, teks) => h('div', {}, h('b', {}, String(angka ?? '-')), h('span', {}, teks));
    const puncak = Math.max(1, ...d.sebaran);
    const b = butir().map((x) => Object.assign(x, { panjang: 1 }));
    const n = nilai().map((x) => Object.assign(x, { panjang: 1 }));
    isi.replaceChildren(
      h('section.kotak', {}, h('div.deret', {}, sel(s.masuk, 'Peserta'), sel(s.selesai, 'Selesai'), sel(s.rata, 'Rata-rata'), sel(s.tinggi, 'Tertinggi'), sel(s.rendah, 'Terendah'), d.kkm ? sel(`${s.tuntas}/${s.selesai}`, 'Tuntas') : sel(s.langgar, 'Pelanggaran'))),
      h('div.dua', {},
        kotak('Rekap per kelas', tabel(K.rekap, rekap().slice(1), [1, 2, 3, 4, 5, 6, 7, 8])),
        kotak('Sebaran nilai', h('div.gulir', {}, h('table', {}, h('tbody', {}, d.sebaran.map((x, i) => h('tr', {},
          h('td.angka', {}, `${i * 10}-${i === 9 ? 100 : i * 10 + 9}`), h('td.panjang', {}, h('i.batang', { style: `width:${x / puncak * 100}%` })), h('td.angka', {}, String(x))))))))),
      kotak('Analisis butir soal', tabel(K.butir, b, [0, 3, 4, 5])),
      kotak('Daftar nilai', tabel(K.nilai, n, [0, 3, 4, 5, 6])));
  }
  const pulih = h('input', { type: 'file', accept: '.json', hidden: true, onchange: async () => {
    const f = pulih.files[0];
    pulih.value = '';
    if (!f || !confirm('Pulihkan cadangan ini? Semua peserta dan hasil yang sekarang diganti dengan isi cadangan.')) return;
    try {
      kabar((await ambil('POST', 'cadangan', JSON.parse(await f.text()))).pesan);
      muat();
    } catch (e) {
      kabar('Cadangan ditolak: ' + e.message, true);
    }
  } });
  const judulUjian = h('span');
  const tArsip = h('span.alat', { hidden: true },
    h('button', { onclick: () => arsip && unduh(sumber.value, JSON.stringify(arsip), 'application/json') }, 'Unduh arsip ini'),
    kelola() && h('button.bahaya', { onclick: () => confirm('Hapus arsip ini? Tidak bisa dibatalkan.')
      && ambil('DELETE', 'arsip/' + sumber.value).then(async (j) => { kabar(j.pesan); sumber.value = ''; await muatArsip(); muat(); }, (e) => kabar(e.message, true)) }, 'Hapus arsip ini'));
  wadah.replaceChildren(h('div.judul', {}, h('h1', {}, 'Laporan'), judulUjian),
    h('section.kotak', {}, h('h2', {}, 'Ekspor dan impor', ket),
      h('div.isi.alat', {}, sumber, tArsip,
        h('button', { onclick: () => d && simpanCsv('nilai', nilai()) }, 'Daftar nilai (CSV)'),
        h('button', { onclick: () => d && simpanCsv('butir', butir()) }, 'Analisis butir (CSV)'),
        h('button', { onclick: () => d && simpanCsv('rekap', rekap()) }, 'Rekap kelas (CSV)'),
        h('button', { onclick: () => print() }, 'Cetak'),
        kelola() && h('button.dorong', { title: 'Semua peserta, jawaban, dan nilai dalam satu berkas', onclick: async () => {
          try {
            unduh('cadangan-hasil-ujian.json', JSON.stringify(await ambil('GET', 'cadangan')), 'application/json');
          } catch (e) {
            kabar(e.message, true);
          }
        } }, 'Unduh cadangan'),
        kelola() && h('button', { onclick: () => pulih.click() }, 'Pulihkan cadangan'), pulih)),
    isi);
  muatArsip();
  muat();
}

// ---- daftar peserta resmi ----

function layarDaftar(wadah) {
  let daftar = [];
  const ket = h('span.ket', { role: 'status' });
  const kabar = pemberi(ket);
  const badan = h('tbody');
  const cari = h('input.lebar', { type: 'search', placeholder: 'Cari nomor, nama, atau kelas', 'aria-label': 'Cari peserta', oninput: () => gambar() });
  const kirim = (baru) => ambil('PUT', 'daftar', { daftar: baru }).then((j) => { daftar = j.daftar; kabar(j.pesan); gambar(); }, (e) => kabar(e.message, true));
  function gambar() {
    const k = cari.value.toLowerCase();
    const t = daftar.filter((x) => !k || [x.nomor, x.nama, x.kelas].some((y) => y.toLowerCase().includes(k)));
    badan.replaceChildren(...t.slice(0, 300).map((x) => h('tr', {}, h('td.angka', {}, x.nomor), h('td', {}, x.nama), h('td', {}, x.kelas), h('td.angka', {}, x.sandi),
      h('td', {}, h('button.mini.bahaya', { onclick: () => confirm(`Hapus ${x.nama} dari daftar?`) && kirim(daftar.filter((y) => y !== x)) }, 'Hapus')))));
    if (!t.length) badan.replaceChildren(h('tr', {}, h('td.kosong', { colspan: 5 }, daftar.length ? 'Tidak ada yang cocok.'
      : 'Daftar kosong: siswa mengisi nama, nomor, dan kelasnya sendiri. Begitu daftar diisi, siswa masuk dengan nomor dan sandi dari daftar ini.')));
    else if (t.length > 300) badan.append(h('tr', {}, h('td.kosong', { colspan: 5 }, `${t.length - 300} peserta lain tidak ditampilkan. Persempit dengan pencarian.`)));
  }
  // Berkas CSV: kolom nomor, nama, kelas, sandi (sandi boleh kosong, nanti dibuatkan). Pemisah koma, titik koma, atau tab.
  const impor = h('input', { type: 'file', accept: '.csv,.txt', hidden: true, onchange: async () => {
    const f = impor.files[0];
    impor.value = '';
    if (!f) return;
    const baris = (await f.text()).replace(/^\ufeff/, '').split(/\r?\n/).map((b) => b.split(/[;,\t]/).map((x) => x.trim().replace(/^"(.*)"$/, '$1'))).filter((b) => b[0] && b[1]);
    if (/nomor/i.test(baris[0]?.[0])) baris.shift();
    if (!baris.length) return kabar('Tidak ada peserta yang terbaca. Cocokkan dengan templatenya.', true);
    const baru = new Map(daftar.map((x) => [x.nomor.toLowerCase(), x]));
    for (const [nomor, nama, kelas = '', sandi = ''] of baris) baru.set(nomor.toLowerCase(), { nomor, nama, kelas, sandi: sandi || baru.get(nomor.toLowerCase())?.sandi || '' });
    kirim([...baru.values()]);
  } });
  const nomor = h('input', { required: true, maxlength: 20, placeholder: 'Nomor', 'aria-label': 'Nomor peserta' });
  const nama = h('input.lebar', { required: true, maxlength: 60, placeholder: 'Nama lengkap', 'aria-label': 'Nama lengkap' });
  const kelas = h('input', { maxlength: 30, placeholder: 'Kelas', 'aria-label': 'Kelas' });
  wadah.replaceChildren(h('div.judul', {}, h('h1', {}, 'Daftar peserta'), h('span', {}, 'Siswa masuk dengan nomor dan sandi dari daftar ini. Satu nomor hanya bisa dipakai di satu perangkat.')),
    h('section.kotak', {}, h('h2', {}, 'Peserta', ket),
      h('div.isi.alat', {}, cari, h('button.utama', { onclick: () => impor.click() }, 'Impor CSV'), impor,
        h('button', { onclick: () => unduh('template-peserta.csv', csv([['nomor', 'nama', 'kelas', 'sandi'], ['9001', 'Contoh Siswa Satu', '9A', ''], ['9002', 'Contoh Siswa Dua', '9B', '']]), 'text/csv') }, 'Unduh template'),
        h('button', { title: 'Untuk dicetak jadi kartu peserta', onclick: () => unduh('daftar-peserta.csv', csv([['nomor', 'nama', 'kelas', 'sandi'], ...daftar.map((x) => [x.nomor, x.nama, x.kelas, x.sandi])]), 'text/csv') }, 'Unduh daftar dan sandi'),
        h('button', { onclick: () => print() }, 'Cetak'),
        h('button.bahaya.dorong', { onclick: () => confirm('Kosongkan daftar peserta? Siswa kembali mengisi nama dan nomornya sendiri.') && kirim([]) }, 'Kosongkan')),
      h('div.gulir.tinggi', {}, h('table', {}, h('thead', {}, h('tr', {}, ...['Nomor', 'Nama', 'Kelas', 'Sandi', ''].map((x, i) => h('th' + ([0, 3].includes(i) ? '.angka' : ''), {}, x)))), badan))),
    kotak('Tambah satu peserta', h('form.isi.alat', { onsubmit: (e) => {
      e.preventDefault();
      kirim([...daftar.filter((x) => x.nomor.toLowerCase() !== nomor.value.trim().toLowerCase()), { nomor: nomor.value.trim(), nama: nama.value.trim(), kelas: kelas.value.trim() }]);
      nomor.value = nama.value = '';
      nomor.focus();
    } }, nomor, nama, kelas, h('button.utama', { type: 'submit' }, 'Tambah'))));
  ambil('GET', 'daftar').then((j) => { daftar = j.daftar; gambar(); }, (e) => kabar(e.message, true));
}

// ---- peran dan izin ----

function layarPeran(wadah) {
  const badan = h('tbody');
  const kepala = h('tr');
  const ket = h('span.ket', { role: 'status' });
  const kabar = pemberi(ket);
  const baru = h('div.alat');
  const nama = h('input', { required: true, maxlength: 30, placeholder: 'Nama peran, misalnya Operator', 'aria-label': 'Nama peran baru', value: lokal.baca('draf-peran', '') });
  async function muat() {
    const d = await ambil('GET', 'peran');
    kepala.replaceChildren(h('th', {}, 'Peran'), ...d.izin.map((i) => h('th', { title: i.ket }, i.ket)), h('th'));
    badan.replaceChildren(...d.peran.map((p) => {
      const status = h('span.ket');
      const kotakIzin = d.izin.map((i) => h('input', { type: 'checkbox', 'aria-label': `${p.nama}: ${i.ket}`, checked: p.izin.includes(i.id), disabled: !!p.bawaan }));
      const fNama = p.bawaan ? p.nama : h('input', { 'aria-label': 'Nama peran', maxlength: 30, value: p.nama });
      const simpan = penyimpan(status, () => ambil('PUT', 'peran/' + p.id, { nama: fNama.value.trim(), izin: d.izin.filter((_, i) => kotakIzin[i].checked).map((i) => i.id) }).then(() => ''));
      const baris = h('tr', {}, h('td', {}, fNama), ...kotakIzin.map((k) => h('td', {}, k)),
        h('td', {}, p.bawaan ? h('span.redup', {}, 'Bawaan') : h('div.alat', {}, status, h('button.mini.bahaya.dorong', { onclick: () => confirm(`Hapus peran ${p.nama}?`)
          && ambil('DELETE', 'peran/' + p.id).then((j) => { kabar(j.pesan); muat(); }, (e) => kabar(e.message, true)) }, 'Hapus'))));
      if (!p.bawaan) baris.addEventListener('input', simpan);
      return baris;
    }));
    const pilih = d.izin.map((i) => h('label.centang', {}, h('input', { type: 'checkbox', value: i.id }), i.ket));
    baru.replaceChildren(nama, ...pilih, h('button.utama.dorong', { type: 'submit' }, 'Tambah peran'));
  }
  wadah.replaceChildren(h('div.judul', {}, h('h1', {}, 'Peran dan izin'), h('span', {}, 'Empat peran bawaan tetap. Peran buatanmu tersimpan sendiri setiap diubah.')),
    h('section.kotak', {}, h('h2', {}, 'Daftar peran', ket), h('div.gulir', {}, h('table.izin', {}, h('thead', {}, kepala), badan))),
    kotak('Peran baru', h('form.isi', { oninput: () => lokal.tulis('draf-peran', nama.value), onsubmit: async (e) => {
      e.preventDefault();
      try {
        kabar((await ambil('POST', 'peran', { nama: nama.value.trim(), izin: [...baru.querySelectorAll('[type=checkbox]:checked')].map((x) => x.value) })).pesan);
        lokal.buang('draf-peran');
        nama.value = '';
        muat();
      } catch (x) {
        kabar(x.message, true);
      }
    } }, baru, h('p.redup', {}, 'Akun yang memakai sebuah peran mendapat izin barunya saat membuka halaman berikutnya.'))));
  muat().catch((e) => kabar(e.message, true));
}

// ---- akun staf ----

function layarAkun(wadah) {
  const badan = h('tbody');
  const ket = h('span.ket', { role: 'status' });
  const kabar = pemberi(ket);
  let daftarPeran = [];
  const isiPeran = (nilai) => daftarPeran.map((x) => h('option', { value: x.id, selected: x.id === nilai }, x.nama));
  const pilihPeran = (nilai, atribut = {}) => h('select', atribut, isiPeran(nilai));

  async function muat() {
    const d = await ambil('GET', 'akun');
    daftarPeran = d.peran;
    peran.replaceChildren(...isiPeran(peran.value || draf.peran));
    badan.replaceChildren(
      h('tr', {}, h('td', {}, 'admin'), h('td', {}, 'Admin'), h('td', {}, 'Admin'), h('td'), h('td.redup', { colspan: 2 }, 'Sandinya dari variabel SANDI_GURU')),
      ...d.akun.map((a) => {
        const status = h('span.ket');
        const tampil = h('input', { 'aria-label': 'Nama tampil', maxlength: 60, value: a.tampil });
        const peran = pilihPeran(a.peran, { 'aria-label': 'Peran' });
        const kelas = h('input', { 'aria-label': 'Kelas', maxlength: 30, value: a.kelas, list: 'daftar-kelas' });
        const sandi = h('input', { type: 'password', 'aria-label': 'Sandi baru', placeholder: 'Sandi baru', autocomplete: 'new-password' });
        const simpan = penyimpan(status, () => ambil('PUT', 'akun/' + a.nama, { tampil: tampil.value, peran: peran.value, kelas: kelas.value }).then(() => ''));
        for (const x of [tampil, peran, kelas]) x.addEventListener('input', simpan);
        return h('tr', {}, h('td', {}, a.nama), h('td', {}, tampil), h('td', {}, peran), h('td', {}, kelas),
          h('td', {}, h('div.alat', {}, sandi, h('button.mini', { onclick: () => ambil('PUT', 'akun/' + a.nama, { sandi: sandi.value })
            .then(() => { sandi.value = ''; kabar(`Sandi ${a.nama} diganti.`); }, (e) => kabar(e.message, true)) }, 'Ganti'))),
          h('td', {}, h('div.alat', {}, status, h('button.mini.bahaya.dorong', { onclick: async () => {
            if (!confirm(`Hapus akun ${a.nama}?`)) return;
            await ambil('DELETE', 'akun/' + a.nama).then((j) => kabar(j.pesan), (e) => kabar(e.message, true));
            muat();
          } }, 'Hapus'))));
      }));
    document.getElementById('daftar-kelas').replaceChildren(...d.kelas.map((k) => h('option', { value: k })));
  }

  // Akun baru: isiannya disimpan sebagai draf, kecuali sandi.
  const draf = lokal.baca('draf-akun', { nama: '', tampil: '', peran: 'guru', kelas: '' });
  const nama = h('input', { required: true, maxlength: 30, autocapitalize: 'none', value: draf.nama });
  const tampil = h('input', { maxlength: 60, value: draf.tampil });
  const peran = pilihPeran(draf.peran);
  const kelas = h('input', { maxlength: 30, list: 'daftar-kelas', value: draf.kelas });
  const sandi = h('input', { type: 'password', required: true, minlength: 6, autocomplete: 'new-password' });
  wadah.replaceChildren(h('div.judul', {}, h('h1', {}, 'Akun staf'), h('span', {}, 'Perubahan nama, peran, dan kelas tersimpan sendiri.')),
    h('section.kotak', {}, h('h2', {}, 'Daftar akun', ket),
      h('div.gulir', {}, h('table', {}, h('thead', {}, h('tr', {}, ...['Nama pengguna', 'Nama tampil', 'Peran', 'Kelas', 'Sandi', ''].map((x) => h('th', {}, x)))), badan)),
      h('datalist', { id: 'daftar-kelas' })),
    kotak('Akun baru',
      h('form.isi', {
        oninput: () => lokal.tulis('draf-akun', { nama: nama.value, tampil: tampil.value, peran: peran.value, kelas: kelas.value }),
        onsubmit: async (e) => {
          e.preventDefault();
          try {
            kabar((await ambil('POST', 'akun', { nama: nama.value.trim(), tampil: tampil.value.trim(), peran: peran.value, kelas: kelas.value.trim(), sandi: sandi.value })).pesan);
            lokal.buang('draf-akun');
            nama.value = tampil.value = kelas.value = sandi.value = '';
            muat();
          } catch (x) {
            kabar(x.message, true);
          }
        },
      },
      h('div.kisi', {}, h('label', {}, 'Nama pengguna', nama), h('label', {}, 'Nama tampil', tampil), h('label', {}, 'Peran', peran),
        h('label', {}, 'Kelas (untuk peran yang hanya melihat kelasnya)', kelas), h('label', {}, 'Sandi', sandi)),
      h('div.alat', {}, h('span.redup', {}, 'Peran dan izinnya diatur di menu Peran dan izin.'),
        h('button.utama.dorong', { type: 'submit' }, 'Buat akun')))));
  muat().catch((e) => kabar(e.message, true));
}

// ---- setelan ----

async function layarSetelan(wadah) {
  const ket = h('span.ket', { role: 'status' });
  const d = await ambil('GET', 'setelan').catch(() => null);
  if (!d) return;
  const batas = h('input', { type: 'number', min: 0, max: 20, value: d.batas });
  const kelas = h('textarea', { rows: 8 }, d.kelas.join('\n'));
  const buka = h('input', { type: 'datetime-local', value: d.buka });
  const tutupJam = h('input', { type: 'datetime-local', value: d.tutup });
  const kkm = h('input', { type: 'number', min: 0, max: 100, value: d.kkm });
  const acak = h('input', { type: 'checkbox', checked: d.acak });
  const penuh = h('input', { type: 'checkbox', checked: d.penuh });
  const simpan = penyimpan(ket, () => ambil('PUT', 'setelan', { batas: Number(batas.value), kelas: kelas.value.split('\n').map((x) => x.trim()).filter(Boolean),
    buka: buka.value, tutup: tutupJam.value, kkm: Number(kkm.value) || 0, acak: acak.checked, penuh: penuh.checked }).then(() => ''));
  const ketJejak = h('span.ket');
  const badanJejak = h('tbody');
  const tombolJejak = h('button.mini', { onclick: () => confirm('Hapus jejak staf?') && ambil('DELETE', 'jejak').then(muatJejak) }, 'Hapus');
  async function muatJejak() {
    const j = await ambil('GET', 'jejak').catch(() => null);
    if (!j) return;
    ketJejak.textContent = `${j.jumlah} catatan, ${kb(j.ukuran)}` + (j.jumlah > j.jejak.length ? `, tampil ${j.jejak.length} terakhir` : '');
    badanJejak.replaceChildren(...(j.jejak.length ? j.jejak.reverse().map((x) => h('tr', {}, h('td.angka', {}, x.w.slice(5, 16)), h('td', {}, x.nama), h('td.panjang', {}, x.apa)))
      : [h('tr', {}, h('td.kosong', {}, 'Belum ada catatan.'))]));
  }
  wadah.replaceChildren(h('div.judul', {}, h('h1', {}, 'Setelan'), h('span', {}, 'Tersimpan sendiri setiap diubah.')),
    h('div.sempit', {}, h('section.kotak', {}, h('h2', {}, 'Ujian', ket),
      h('form.isi', { oninput: simpan, onsubmit: (e) => e.preventDefault() },
        h('label', {}, 'Pelanggaran sebelum ujian terkunci (0 = tidak pernah dikunci)', batas),
        h('div.kisi', {}, h('label', {}, 'Ujian dibuka (kosong = kapan saja)', buka), h('label', {}, 'Ujian ditutup (kosong = tidak ditutup)', tutupJam)),
        h('label', {}, 'Nilai tuntas atau KKM (0 = tidak dipakai)', kkm),
        h('label.centang', {}, acak, 'Acak urutan pilihan jawaban untuk tiap siswa'), h('br'),
        h('label.centang', {}, penuh, 'Minta layar penuh; keluar dari layar penuh dihitung pelanggaran'),
        h('label', { style: 'margin-top:8px' }, 'Daftar kelas, satu per baris (kosongkan kalau siswa boleh mengetik sendiri)', kelas)))),
    h('section.kotak', {}, h('h2', {}, 'Jejak staf', ketJejak, tombolJejak),
      h('div.gulir', { style: 'max-height:50vh' }, h('table', {}, badanJejak))));
  muatJejak();
}

// ---- ganti sandi sendiri ----

function layarSandi(wadah) {
  const lama = h('input', { type: 'password', required: true, autocomplete: 'current-password' });
  const baru = h('input', { type: 'password', required: true, minlength: 6, autocomplete: 'new-password' });
  const ket = h('span.ket', { role: 'status' });
  const kabar = pemberi(ket);
  wadah.replaceChildren(h('div.judul', {}, h('h1', {}, 'Ganti sandi')),
    h('div.sempit', {}, h('section.kotak', {}, h('h2', {}, saya.nama, ket),
      h('form.isi', { onsubmit: (e) => {
        e.preventDefault();
        ambil('PUT', 'sandi', { lama: lama.value, baru: baru.value }).then((j) => { kabar(j.pesan); lama.value = baru.value = ''; }, (x) => kabar(x.message, true));
      } }, h('label', {}, 'Sandi sekarang', lama), h('label', {}, 'Sandi baru (paling sedikit 6 huruf)', baru), h('button.utama', { type: 'submit' }, 'Ganti sandi')))));
}

if (saya) ambil('GET', 'saya').then((d) => { saya = { ...saya, ...d }; susun(); }, () => {}); else layarMasuk();
