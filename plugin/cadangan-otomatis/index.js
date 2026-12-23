// Plugin Cadangan Otomatis untuk AzzuraPanel.
//
// Mengirim berkas cadangan database (.sql.gz) buatan panel ke penyimpanan luar: S3 dan yang sejenis
// (Cloudflare R2, MinIO, dan lain-lain), layanan yang didukung rclone (Google Drive, OneDrive, Dropbox, dan
// lain-lain), dan Telegram.
//
// Dijalankan Bun sekali lalu berhenti, jadi tidak ada proses yang hidup terus. Tiap berkas disalin dulu dari
// panel ke folder data plugin (di disk, bukan RAM), lalu dialirkan ke tiap tujuan sepotong demi sepotong.
// Dengan begitu RAM yang dipakai tidak bergantung pada besar cadangannya.
//
// Masukan: satu JSON di masukan standar. Keluaran: tiap baris adalah kemajuan, baris terakhir adalah hasilnya.
// Kode keluar 0 berarti berhasil.

import fs from 'node:fs';
import * as fsp from 'node:fs/promises';
import path from 'node:path';
import zlib from 'node:zlib';
import { pipeline } from 'node:stream/promises';

const MB = 1024 * 1024;
const BAGIAN_S3 = 5 * MB; // besar satu bagian unggahan S3, dan sebanyak inilah yang ditahan di RAM
const BAGIAN_TG = 45 * MB; // bot Telegram menolak berkas di atas 50 MB, jadi yang lebih besar dipecah
const BATAS_JALAN = 110 * 60_000; // panel menghentikan skrip setelah 120 menit
const BATAS_CATATAN = 150_000; // panel hanya membaca 256 KB pertama catatan skrip, baris hasil harus masih muat
const JEDA_KABAR = 15_000; // jarak antarbaris kemajuan saat mengirim berkas besar

// Sama dengan polaCadangan di panel: [server@]db_jenis_YYYYMMDD-HHMMSS[-n].sql.gz
const POLA_CADANGAN = /^(?:([a-z][a-z0-9-]{0,19})@)?([a-z][a-z0-9_]{0,47})_(otomatis|manual|sebelum-hapus|sebelum-pulih|sebelum-perbarui|unggahan)_(\d{8}-\d{6})(?:-(\d{1,3}))?\.sql\.gz$/;

// rclone diunduh saat pertama dipakai. Sidik jari zip-nya dari https://downloads.rclone.org/v1.76.1/SHA256SUMS
const RCLONE = {
  versi: 'v1.76.1',
  zip: {
    arm64: ['arm64', '3eef4b7ed3f71f9d8c37ab63939caafb35f61441819bb91c53b4ce5c1181c698'],
    x64: ['amd64', '76e009a1d5d9325eeec3f9e0f6140c48f7b06a8cc66cec4d8ce8f1024ffa6c31'],
  },
};

// rclone dibuat hemat memori: satu berkas pada satu waktu, tanpa penyangga baca, potongan unggah kecil.
const BENDERA_RCLONE = ['--transfers', '1', '--checkers', '1', '--buffer-size', '0', '--use-mmap', '--max-buffer-memory', '32M',
  '--multi-thread-streams', '0', '--use-json-log', '--log-level', 'NOTICE', '--stats', '15s', '--stats-log-level', 'NOTICE',
  '--retries', '3', '--retries-sleep', '5s', '--low-level-retries', '5', '--contimeout', '30s', '--timeout', '5m', '--ask-password=false'];
const LINGKUNGAN_RCLONE = {
  GOMEMLIMIT: '96MiB',
  RCLONE_DRIVE_CHUNK_SIZE: '8M', RCLONE_ONEDRIVE_CHUNK_SIZE: '5M', RCLONE_DROPBOX_CHUNK_SIZE: '8M',
  RCLONE_S3_CHUNK_SIZE: '5M', RCLONE_S3_UPLOAD_CONCURRENCY: '1', RCLONE_B2_CHUNK_SIZE: '5M', RCLONE_B2_UPLOAD_CONCURRENCY: '1',
  RCLONE_AZUREBLOB_UPLOAD_CONCURRENCY: '1',
  // Cadangan lama yang dibuang retensi tidak perlu menumpuk di tempat sampah dan menghabiskan kuota.
  RCLONE_DRIVE_USE_TRASH: 'false', RCLONE_MEGA_HARD_DELETE: 'true',
};

// Galat berisi kalimat yang sudah bisa dibaca pemilik STB. Galat lain diringkas dulu oleh sebab().
class Galat extends Error {}
// Ruang penyimpanan tidak cukup untuk satu berkas. Berkas lain yang lebih kecil masih boleh dicoba.
class GalatRuang extends Galat {}

const mulai = Date.now();
const rahasia = new Set(); // nilai yang tidak boleh ikut tercetak
let folder = process.cwd(); // folder data plugin: di disk dan awet
let sementara = path.join(folder, 'sementara');
let panel = { alamat: '', token: '' };
let anak = null; // proses rclone yang sedang berjalan
let tercetak = 0;

// ---- keluaran ----

function ingatRahasia(...nilai) {
  for (const v of nilai) if (typeof v === 'string' && v.length >= 8) rahasia.add(v);
}

function samarkan(teks) {
  let s = String(teks);
  for (const r of rahasia) s = s.split(r).join('***');
  return s.replace(/\/bot\d+:[\w-]+/g, '/bot***');
}

function potong(teks, n) {
  const s = String(teks);
  return s.length > n ? s.slice(0, n - 3).trimEnd() + '...' : s;
}

function tulis(teks, maks) {
  const baris = potong(samarkan(teks).replace(/\s*[\r\n]+\s*/g, ' ').trim(), maks);
  if (!baris) return;
  try {
    fs.writeSync(1, baris + '\n'); // langsung tertulis, jadi tidak ada baris yang hilang saat skrip berhenti
  } catch {
    console.log(baris);
  }
}

// lapor menulis satu baris kemajuan. Kalau jatahnya habis, hanya baris hasil yang masih ditulis.
function lapor(teks) {
  if (tercetak > BATAS_CATATAN) return;
  tercetak += teks.length + 1;
  tulis(teks, 190);
}

// kabarBerkala memberi fungsi yang melaporkan persen, paling sering sekali tiap JEDA_KABAR.
function kabarBerkala(awalan, total) {
  let lalu = Date.now();
  return (n) => {
    const kini = Date.now();
    if (total > 0 && kini - lalu >= JEDA_KABAR) {
      lalu = kini;
      lapor(`${awalan}, ${Math.min(99, Math.floor((n * 100) / total))}%`);
    }
  };
}

// ---- alat kecil ----

const koma = (x) => (x >= 100 ? String(Math.round(x)) : x.toFixed(1).replace('.', ','));
function besar(n) {
  if (n < 1024) return `${n} B`;
  if (n < MB) return `${koma(n / 1024)} KB`;
  if (n < 1024 * MB) return `${koma(n / MB)} MB`;
  return `${koma(n / (1024 * MB))} GB`;
}

function gabung(l) {
  if (l.length < 3) return l.join(' dan ');
  return `${l.slice(0, -1).join(', ')}, dan ${l.at(-1)}`;
}

// rangkai menyambung kalimat hasil. Panel hanya membaca 300 huruf, jadi kalau lebih, tiap kalimat dipendekkan
// sama rata supaya semua tujuan yang gagal tetap tersebut.
function rangkai(kalimat) {
  const utuh = kalimat.join('. ');
  if (utuh.length <= 300) return utuh;
  const jatah = Math.max(60, Math.floor(300 / kalimat.length) - 2);
  return kalimat.map((k) => potong(k, jatah)).join('. ');
}

const tunggu = (ms) => new Promise((beres) => setTimeout(beres, ms));

// denganBatas menolak kalau janji tidak selesai dalam waktunya, supaya satu tujuan yang macet tidak menahan semuanya.
function denganBatas(janji, ms, pesan) {
  let t;
  const batas = new Promise((_, tolak) => {
    t = setTimeout(() => tolak(new Galat(pesan)), ms);
  });
  return Promise.race([Promise.resolve(janji), batas]).finally(() => clearTimeout(t));
}

// sebab meringkas galat apa pun menjadi satu kalimat pendek.
function sebab(e) {
  if (e instanceof Galat) return e.message;
  const ciri = `${e?.code || ''} ${e?.name || ''} ${e?.message || e}`;
  if (/Timeout|timed out|ETIMEDOUT/i.test(ciri)) return 'terlalu lama tidak ada jawaban';
  if (/ConnectionRefused|ECONNREFUSED|ENOTFOUND|EAI_AGAIN|DNS|ECONNRESET|ConnectionClosed|FailedToOpenSocket|Unable to connect|socket|network/i.test(ciri)) {
    return 'sambungan gagal';
  }
  if (/ENOSPC/.test(ciri)) return 'penyimpanan STB penuh';
  return potong(String(e?.message || e), 140);
}

const adaBerkas = (f) => fsp.access(f).then(() => true, () => false);
const bacaTeks = (f) => fsp.readFile(f, 'utf8').then((s) => s.trim(), () => '');
const sha256 = (isi) => new Bun.CryptoHasher('sha256').update(isi).digest('hex');

async function cekRuang(butuh, untuk) {
  let bebas;
  try {
    const s = await fsp.statfs(folder);
    bebas = Number(s.bavail) * Number(s.bsize);
  } catch {
    return; // tidak bisa diukur: biarkan penulisan yang memberi tahu kalau memang penuh
  }
  if (bebas < butuh + 32 * MB) throw new GalatRuang(`penyimpanan STB tinggal ${besar(bebas)}, tidak cukup untuk ${untuk}`);
}

// tulisPenuh menulis seluruh potongan di posisi itu. Saat penyimpanan hampir penuh, sekali tulis bisa kurang dari
// yang diminta tanpa galat, jadi sisanya ditulis lagi sampai habis atau sampai benar-benar gagal.
async function tulisPenuh(fh, p, posisi) {
  for (let i = 0; i < p.length;) {
    let n;
    try {
      n = (await fh.write(p, i, p.length - i, posisi + i)).bytesWritten;
    } catch (e) {
      if (e?.code === 'ENOSPC') throw new GalatRuang('penyimpanan STB penuh');
      throw new Galat(`penyimpanan STB tidak bisa ditulisi (${sebab(e)})`);
    }
    if (!(n > 0)) throw new GalatRuang('penyimpanan STB penuh');
    i += n;
  }
}

// bacaBaris memanggil olah untuk tiap baris dari sebuah aliran.
async function bacaBaris(aliran, olah) {
  const dek = new TextDecoder();
  let sisa = '';
  for await (const p of aliran) {
    sisa += dek.decode(p, { stream: true });
    for (let i = sisa.indexOf('\n'); i >= 0; i = sisa.indexOf('\n')) {
      olah(sisa.slice(0, i));
      sisa = sisa.slice(i + 1);
    }
    if (sisa.length > 256 * 1024) sisa = ''; // baris yang tidak wajar panjangnya dibuang
  }
  if (sisa.trim()) olah(sisa);
}

// ---- nama cadangan dan retensi ----

function uraiNama(nama) {
  const m = POLA_CADANGAN.exec(nama);
  return m && { nama, server: m[1] || 'utama', db: m[2], jenis: m[3], cap: m[4], urut: Number(m[5] || 0) };
}

const terbaruDulu = (a, b) => (a.cap !== b.cap ? (a.cap < b.cap ? 1 : -1) : b.urut - a.urut || (a.nama < b.nama ? 1 : -1));

// pilihBuang memberi nama cadangan harian yang melebihi jatah tiap database (pasangan server dan database).
// Aturannya sama dengan panel: hanya cadangan harian (otomatis) yang dibuang, cadangan manual dibiarkan.
// Nama yang tidak berpola cadangan panel tidak pernah ikut, jadi berkas lain di folder tujuan tidak tersentuh.
// Yang baru saja dikirim juga tidak pernah dibuang, misalnya saat jam STB sempat mundur sehingga namanya tampak lama.
function pilihBuang(daftarNama, simpan, baru) {
  if (!(simpan >= 1)) return [];
  const kelompok = new Map();
  for (const nama of new Set(daftarNama)) {
    const u = uraiNama(nama);
    if (!u || u.jenis !== 'otomatis') continue;
    const k = `${u.server}@${u.db}`;
    if (!kelompok.has(k)) kelompok.set(k, []);
    kelompok.get(k).push(u);
  }
  const buang = [];
  for (const l of kelompok.values()) {
    l.sort(terbaruDulu);
    for (const u of l.slice(simpan)) if (!baru.has(u.nama)) buang.push(u.nama);
  }
  return buang;
}

const waktuTeks = (cap) => `${cap.slice(6, 8)}-${cap.slice(4, 6)}-${cap.slice(0, 4)} ${cap.slice(9, 11)}:${cap.slice(11, 13)}`;

// ---- API panel: hanya daftar cadangan dan unduh cadangan ----

async function mintaPanel(jalur, kepala = {}) {
  try {
    return await fetch(panel.alamat + jalur, { headers: { Authorization: `Bearer ${panel.token}`, ...kepala } });
  } catch (e) {
    throw new Galat(`panel tidak bisa dihubungi dari plugin (${sebab(e)})`);
  }
}

async function tolakPanel(r) {
  const pesan = await r.json().then((j) => String(j?.galat || ''), () => '');
  return new Galat(`panel menolak permintaan plugin (${r.status}${pesan ? `: ${potong(pesan, 100)}` : ''})`);
}

async function daftarCadangan() {
  const r = await mintaPanel('/cadangan');
  if (!r.ok) throw await tolakPanel(r);
  const j = await r.json().catch(() => null);
  const out = [];
  for (const c of Array.isArray(j?.cadangan) ? j.cadangan : []) {
    const u = typeof c?.berkas === 'string' ? uraiNama(c.berkas) : null;
    if (u) out.push({ ...u, ukuran: Math.max(0, Number(c.ukuran) || 0) });
  }
  return out.sort(terbaruDulu);
}

// unduhCadangan menyalin satu cadangan dari panel ke disk. Kalau sambungan putus di tengah, unduhan dilanjutkan
// dari byte terakhir. Hasilnya sha256 isi berkas kalau diminta.
async function unduhCadangan(c, tujuan, denganSidik) {
  await cekRuang(c.ukuran, `menyalin ${c.nama} (${besar(c.ukuran)})`);
  const fh = await fsp.open(tujuan, 'w', 0o600);
  let sidik = denganSidik ? new Bun.CryptoHasher('sha256') : null;
  let n = 0;
  try {
    for (let coba = 1; ; coba++) {
      const sebelum = n;
      const r = await mintaPanel(`/cadangan/${encodeURIComponent(c.nama)}/unduh`, n > 0 ? { Range: `bytes=${n}-` } : {});
      if (r.status === 404) throw Object.assign(new Galat(`${c.nama} sudah tidak ada di panel`), { hilang: true });
      if (!r.ok) throw await tolakPanel(r);
      if (n > 0 && r.status !== 206) { // panel mengirim ulang dari awal
        n = 0;
        await fh.truncate(0);
        if (sidik) sidik = new Bun.CryptoHasher('sha256');
      }
      let putus = null;
      try {
        for await (const p of r.body) {
          await tulisPenuh(fh, p, n);
          n += p.length;
          sidik?.update(p);
        }
      } catch (e) {
        if (e instanceof Galat) throw e; // gagal menulis ke penyimpanan, bukan sambungan yang putus
        putus = e;
      }
      if (n === c.ukuran) break;
      if (n > c.ukuran) throw new Galat(`${c.nama} berubah saat disalin dari panel`);
      if (coba >= 5 || (n === sebelum && coba >= 2)) throw new Galat(`${c.nama} tidak tersalin utuh dari panel (${putus ? sebab(putus) : 'sambungan putus'})`);
      lapor(`Sambungan ke panel terputus, melanjutkan dari ${besar(n)}`);
      await tunggu(1000);
    }
    // Waktu berkasnya disamakan dengan waktu cadangan, supaya rclone tidak mengunggah ulang berkas yang sama.
    const [, t, b, h, j, m, d] = /^(\d{4})(\d\d)(\d\d)-(\d\d)(\d\d)(\d\d)$/.exec(c.cap).map(Number);
    const waktu = new Date(t, b - 1, h, j, m, d);
    await fh.close();
    await fsp.utimes(tujuan, waktu, waktu).catch(() => {});
  } finally {
    await fh.close().catch(() => {});
  }
  return sidik ? sidik.digest('hex') : '';
}

// ---- tujuan: S3 ----

function galatS3(e, bucket) {
  if (e instanceof Galat) return e;
  const kode = String(e?.code || e?.name || '');
  const pesan = String(e?.message || e);
  const cocok = (pola) => pola.test(kode) || pola.test(pesan);
  let teks;
  if (cocok(/InvalidAccessKeyId|MISSING_CREDENTIALS|INVALID_CREDENTIALS/i)) teks = 'Access Key ID tidak dikenal. Periksa lagi isian Access Key ID';
  else if (cocok(/SignatureDoesNotMatch/i)) teks = 'Secret Access Key salah. Salin ulang Secret Access Key-nya';
  else if (cocok(/NoSuchBucket/i)) teks = `bucket ${bucket} tidak ada. Periksa nama bucket-nya`;
  else if (cocok(/AuthorizationHeaderMalformed|InvalidRegion|PermanentRedirect|IllegalLocationConstraint/i)) teks = 'region tidak cocok dengan bucket-nya. Isi Region dengan region bucket, misalnya ap-southeast-1';
  else if (cocok(/RequestTimeTooSkewed/i)) teks = 'jam STB tidak tepat sehingga ditolak. Periksa tanggal, jam, dan zona waktu STB';
  else if (cocok(/AccessDenied|AllAccessDisabled|Forbidden|InvalidToken|ExpiredToken|Unauthorized/i)) teks = `kunci S3 tidak diizinkan memakai bucket ${bucket}. Kuncinya harus boleh menulis, melihat daftar, dan menghapus`;
  else if (cocok(/EntityTooLarge|QuotaExceeded|StorageFull|InsufficientStorage/i)) teks = 'penyimpanan S3 penuh atau kuotanya habis';
  else if (cocok(/ConnectionRefused|DNSResolveFailed|ENOTFOUND|ECONNRESET|ConnectionClosed|Timeout|FailedToOpenSocket|INVALID_ENDPOINT|CERT|TLS/i)) teks = 'server S3 tidak bisa dihubungi. Periksa alamat endpoint dan internet STB';
  else teks = `S3 menolak (${potong(`${kode} ${pesan}`.trim(), 110)})`;
  return new Galat(teks);
}

function tujuanS3(st, host) {
  const bucket = (st.s3_bucket || '').trim();
  const kunci = (st.s3_kunci || '').trim();
  const region = (st.s3_region || '').trim() || 'auto';
  let endpoint = (st.s3_endpoint || '').trim().replace(/\/+$/, '');
  if (!bucket || !kunci || !st.s3_rahasia) throw new Galat('setelannya belum lengkap. Isi Bucket, Access Key ID, dan Secret Access Key');
  if (!endpoint && region === 'auto') throw new Galat('untuk AWS S3, isi Region dengan region bucket-nya, misalnya ap-southeast-1');
  if (endpoint) {
    let u;
    try {
      u = new URL(endpoint);
    } catch {
      u = null;
    }
    if (!u || !/^https?:$/.test(u.protocol)) throw new Galat('alamat endpoint tidak sah. Contoh yang benar: https://ID-AKUN.r2.cloudflarestorage.com');
    // Dasbor R2 menampilkan alamat yang diakhiri nama bucket. Bagian itu dibuang supaya tidak terhitung dua kali.
    if (u.pathname.replace(/^\/+|\/+$/g, '') === bucket) endpoint = u.origin;
  }
  if (typeof Bun.S3Client !== 'function') throw new Galat('Bun di STB ini terlalu lama untuk S3. Perbarui Bun lewat panel');
  ingatRahasia(st.s3_rahasia);
  const klien = new Bun.S3Client({ accessKeyId: kunci, secretAccessKey: st.s3_rahasia, bucket, region, ...(endpoint ? { endpoint } : {}) });
  const awalan = (st.s3_awalan || '').trim().replace(/^\/+|\/+$/g, '');
  const dasar = `${awalan ? `${awalan}/` : ''}${host}/`;
  const salah = (e) => galatS3(e, bucket);
  const tahan = (janji, ms = 15 * 60_000) => denganBatas(janji, ms, 'server S3 terlalu lama tidak menjawab');

  return {
    id: 's3',
    async siapkan() {
      // Kunci yang salah ketahuan di sini, sebelum cadangan disalin. Kunci yang hanya boleh menulis tetap diteruskan.
      try {
        await tahan(klien.list({ prefix: dasar, maxKeys: 1 }), 60_000);
      } catch (e) {
        if (!/AccessDenied/i.test(String(e?.code))) throw salah(e);
      }
    },
    async kirim(b) {
      const kunciObjek = dasar + b.nama;
      const kabar = kabarBerkala(`S3: mengirim ${b.nama}`, b.ukuran);
      try {
        const penulis = klien.file(kunciObjek).writer({ partSize: BAGIAN_S3, queueSize: 1, retry: 3, type: 'application/gzip' });
        let terkirim = 0;
        let tertahan = 0;
        for await (const p of Bun.file(b.jalur).stream()) {
          const h = penulis.write(p);
          if (h instanceof Promise) await tahan(h);
          terkirim += p.length;
          tertahan += p.length;
          // write() hanya menampung. flush() menunggu bagian itu sampai di server, jadi isi berkas tidak menumpuk di RAM.
          if (tertahan >= BAGIAN_S3) {
            await tahan(penulis.flush());
            tertahan = 0;
            kabar(terkirim);
          }
        }
        await tahan(penulis.end());
        const info = await tahan(klien.stat(kunciObjek), 60_000);
        if (Number(info.size) !== b.ukuran) throw new Galat(`ukuran ${b.nama} di S3 (${info.size} byte) berbeda dari aslinya (${b.ukuran} byte)`);
      } catch (e) {
        throw salah(e);
      }
    },
    async rapikan(simpan, baru) {
      try {
        const nama = [];
        let token = null;
        let halaman = 0;
        do {
          const h = await tahan(klien.list({ prefix: dasar, delimiter: '/', maxKeys: 1000, ...(token ? { continuationToken: token } : {}) }), 120_000);
          for (const o of h.contents || []) {
            if (typeof o?.key === 'string' && o.key.startsWith(dasar)) nama.push(o.key.slice(dasar.length));
          }
          token = h.isTruncated ? h.nextContinuationToken : null;
        } while (token && ++halaman < 200);
        const buang = pilihBuang(nama, simpan, baru);
        for (const n of buang) await tahan(klien.delete(dasar + n), 120_000);
        return buang.length;
      } catch (e) {
        throw salah(e);
      }
    },
    async uji(simpan) {
      const kunciUji = `${dasar}uji-azzura-${Date.now()}.txt`;
      try {
        await tahan(klien.write(kunciUji, 'Uji tulis dari plugin Cadangan Otomatis AzzuraPanel.\n', { type: 'text/plain' }), 120_000);
      } catch (e) {
        throw salah(e);
      }
      try {
        await tahan(klien.delete(kunciUji), 120_000);
      } catch (e) {
        throw new Galat(`bisa menulis, tetapi tidak bisa menghapus (${salah(e).message})`);
      }
      if (simpan > 0) {
        try {
          await tahan(klien.list({ prefix: dasar, maxKeys: 1 }), 120_000);
        } catch (e) {
          throw new Galat(`bisa menulis, tetapi tidak bisa melihat daftar berkas, jadi cadangan lama tidak akan terhapus (${salah(e).message})`);
        }
      }
      return `bisa menulis dan menghapus di bucket ${bucket}, folder ${dasar}`;
    },
  };
}

// ---- tujuan: rclone ----

// bukaZip mengeluarkan satu berkas dari arsip zip ke tujuan, mengalir lewat inflate, lalu mencocokkan ukuran dan CRC-nya.
async function bukaZip(arsip, namaEntri, tujuan) {
  const rusak = (apa) => new Galat(`arsip rclone rusak (${apa})`);
  const fh = await fsp.open(arsip, 'r');
  try {
    const { size } = await fh.stat();
    // Catatan penutup zip ada di ujung berkas, paling jauh 64 KB dari akhir.
    const ekor = Buffer.alloc(Math.min(size, 65557));
    await fh.read(ekor, 0, ekor.length, size - ekor.length);
    const p = ekor.lastIndexOf(Buffer.from([0x50, 0x4b, 0x05, 0x06]));
    if (p < 0 || p + 22 > ekor.length) throw rusak('tanpa daftar isi');
    const jumlah = ekor.readUInt16LE(p + 10);
    const besarDaftar = ekor.readUInt32LE(p + 12);
    const letakDaftar = ekor.readUInt32LE(p + 16);
    if (besarDaftar > 4 * MB || letakDaftar + besarDaftar > size) throw rusak('daftar isinya tidak wajar');
    const daftar = Buffer.alloc(besarDaftar);
    await fh.read(daftar, 0, besarDaftar, letakDaftar);
    let e = null;
    for (let i = 0, q = 0; i < jumlah && q + 46 <= daftar.length && daftar.readUInt32LE(q) === 0x02014b50; i++) {
      const panjangNama = daftar.readUInt16LE(q + 28);
      if (daftar.toString('utf8', q + 46, q + 46 + panjangNama) === namaEntri) {
        e = { bendera: daftar.readUInt16LE(q + 8), cara: daftar.readUInt16LE(q + 10), crc: daftar.readUInt32LE(q + 16),
          mampat: daftar.readUInt32LE(q + 20), asli: daftar.readUInt32LE(q + 24), letak: daftar.readUInt32LE(q + 42) };
        break;
      }
      q += 46 + panjangNama + daftar.readUInt16LE(q + 30) + daftar.readUInt16LE(q + 32);
    }
    if (!e) throw rusak(`tidak berisi ${namaEntri}`);
    if (e.bendera & 1 || (e.cara !== 8 && e.cara !== 0) || e.mampat === 0 || e.mampat === 0xffffffff || e.asli > 400 * MB) throw rusak('bentuknya tidak dikenal');
    const kepala = Buffer.alloc(30);
    await fh.read(kepala, 0, 30, e.letak);
    if (kepala.readUInt32LE(0) !== 0x04034b50) throw rusak('kepala berkasnya tidak ada');
    const awal = e.letak + 30 + kepala.readUInt16LE(26) + kepala.readUInt16LE(28);
    if (awal + e.mampat > size) throw rusak('isinya terpotong');
    const keluar = await fsp.open(tujuan, 'w', 0o700);
    let crc = 0;
    let n = 0;
    try {
      const sumber = fs.createReadStream(arsip, { start: awal, end: awal + e.mampat - 1, highWaterMark: 256 * 1024 });
      const tahap = e.cara === 8 ? [sumber, zlib.createInflateRaw()] : [sumber];
      await pipeline(...tahap, async (aliran) => {
        for await (const potongan of aliran) {
          if (n + potongan.length > e.asli) throw rusak('isinya lebih besar dari yang tercatat');
          crc = zlib.crc32(potongan, crc);
          await tulisPenuh(keluar, potongan, n);
          n += potongan.length;
        }
      });
      await keluar.sync();
    } catch (err) {
      throw err instanceof Galat ? err : rusak(sebab(err));
    } finally {
      await keluar.close();
    }
    if (n !== e.asli || crc >>> 0 !== e.crc) throw rusak('ukuran atau CRC-nya tidak cocok');
  } finally {
    await fh.close();
  }
}

// pastikanRclone memberi letak program rclone, mengunduhnya dulu kalau belum ada atau versinya berbeda.
async function pastikanRclone() {
  const zip = process.platform === 'linux' ? RCLONE.zip[process.arch] : null;
  if (!zip) throw new Galat(`rclone untuk prosesor ${process.arch} di ${process.platform} tidak didukung plugin ini, hanya Linux arm64 dan amd64`);
  const dir = path.join(folder, 'rclone');
  const biner = path.join(dir, 'rclone');
  const tanda = path.join(dir, 'versi');
  const cap = `${RCLONE.versi} linux-${zip[0]}`;
  if ((await bacaTeks(tanda)) === cap && (await adaBerkas(biner))) return biner;

  const nama = `rclone-${RCLONE.versi}-linux-${zip[0]}`;
  const arsip = path.join(dir, 'unduhan.zip');
  await fsp.mkdir(dir, { recursive: true, mode: 0o700 });
  await cekRuang(120 * MB, 'memasang rclone (sekitar 110 MB selama pemasangan)');
  lapor(`rclone: mengunduh program rclone ${RCLONE.versi}, sekali saja, sekitar 29 MB`);
  try {
    let r;
    try {
      r = await fetch(`https://downloads.rclone.org/${RCLONE.versi}/${nama}.zip`, { signal: AbortSignal.timeout(20 * 60_000) });
    } catch (e) {
      throw new Galat(`program rclone tidak bisa diunduh (${sebab(e)}). Periksa internet STB`);
    }
    if (!r.ok) throw new Galat(`program rclone tidak bisa diunduh (jawaban ${r.status} dari downloads.rclone.org)`);
    const sidik = new Bun.CryptoHasher('sha256');
    const fh = await fsp.open(arsip, 'w', 0o600);
    let n = 0;
    try {
      for await (const p of r.body) {
        if (n + p.length > 100 * MB) throw new Galat('unduhan rclone jauh lebih besar dari seharusnya, jadi dibatalkan');
        sidik.update(p);
        await tulisPenuh(fh, p, n);
        n += p.length;
      }
    } catch (e) {
      throw e instanceof Galat ? e : new Galat(`unduhan rclone terputus (${sebab(e)}). Periksa internet STB`);
    } finally {
      await fh.close();
    }
    if (sidik.digest('hex') !== zip[1]) throw new Galat('unduhan rclone tidak dipasang karena sidik jarinya (sha256) berbeda dari rilis resminya');
    lapor('rclone: sidik jari cocok, membuka arsipnya');
    await bukaZip(arsip, `${nama}/rclone`, `${biner}.baru`);
    await fsp.chmod(`${biner}.baru`, 0o755);
    await fsp.rm(tanda, { force: true });
    await fsp.rename(`${biner}.baru`, biner);
    await fsp.writeFile(tanda, `${cap}\n`);
  } finally {
    await fsp.rm(arsip, { force: true });
    await fsp.rm(`${biner}.baru`, { force: true });
  }
  return biner;
}

// uraiConf membaca isian Konfigurasi rclone (keluaran "rclone config show NAMA") dan merapikannya.
function uraiConf(isi) {
  if (/RCLONE_ENCRYPT_V\d/.test(isi)) throw new Galat('Konfigurasi rclone masih terenkripsi. Yang disalin harus keluaran "rclone config show NAMA", bukan isi berkas rclone.conf');
  const bagian = new Map();
  const baris = [];
  let kini = null;
  for (const [i, mentah] of isi.replace(/^\uFEFF/, '').split(/\r?\n/).entries()) {
    const b = mentah.trim();
    if (!b || b.startsWith('#') || b.startsWith(';') || /^-{3,}$/.test(b)) continue; // rclone lama mengapit keluarannya dengan garis
    const kepala = /^\[([^\]]+)\]$/.exec(b);
    if (kepala) {
      kini = new Map();
      bagian.set(kepala[1], kini);
      baris.push(`${baris.length ? '\n' : ''}[${kepala[1]}]`);
      continue;
    }
    const s = b.indexOf('=');
    if (s <= 0 || !kini) throw new Galat(`Konfigurasi rclone tidak terbaca di baris ${i + 1}. Salin ulang seluruh keluaran "rclone config show NAMA", mulai dari baris [NAMA]`);
    const k = b.slice(0, s).trim();
    const v = b.slice(s + 1).trim();
    if (v === '*** ENCRYPTED ***') throw new Galat('Konfigurasi rclone berisi sandi yang disembunyikan. Salin keluaran "rclone config show NAMA", bukan dari menu rclone config');
    kini.set(k, v);
    baris.push(`${k} = ${v}`);
    if (/token|secret|pass|key|auth|cookie|sas_url|bearer/i.test(k)) {
      ingatRahasia(v);
      if (v.startsWith('{')) {
        try {
          ingatRahasia(...Object.values(JSON.parse(v)));
        } catch {}
      }
    }
  }
  if (!bagian.size) throw new Galat('Konfigurasi rclone kosong atau tidak diawali baris [NAMA]. Salin seluruh keluaran "rclone config show NAMA"');
  return { bagian, teks: `${baris.join('\n')}\n` };
}

function galatRclone(pesan, kode) {
  const semua = pesan.join(' | ');
  const cocok = (pola) => pola.test(semua);
  if (cocok(/didn't find section in config file/i)) return 'nama remote di Tujuan rclone tidak ada di Konfigurasi rclone';
  if (cocok(/Failed to load config|could not parse line|didn't find backend|unknown backend|config file .* not found/i)) return 'Konfigurasi rclone rusak atau tidak lengkap. Salin ulang keluaran "rclone config show NAMA"';
  if (cocok(/invalid_grant|token.*(expired|revoked)|couldn't fetch token|cannot fetch token|unauthorized_client|invalid_client|empty token|401 Unauthorized|InvalidAccessKeyId|SignatureDoesNotMatch|invalidAuthenticationToken/i)) {
    return 'izin akun di Konfigurasi rclone ditolak atau sudah tidak berlaku. Di PC, jalankan "rclone config reconnect NAMA:", lalu salin lagi keluaran "rclone config show NAMA"';
  }
  if (cocok(/quota|storageQuotaExceeded|insufficient.*(storage|space)|no space left|StorageFull|over.?quota/i)) return 'penyimpanan tujuan penuh atau kuotanya habis';
  if (cocok(/no such host|dial tcp|i\/o timeout|connection refused|network is unreachable|TLS handshake|connection reset|EOF$/i)) return 'tujuan tidak bisa dihubungi. Periksa internet STB';
  if (cocok(/403|AccessDenied|permission denied|insufficientPermissions|Forbidden|read-only file system/i)) return 'tujuan menolak (tidak diizinkan). Periksa kunci atau izin akun di Konfigurasi rclone, dan folder tujuannya';
  if (cocok(/directory not found|NoSuchBucket|404|notFound|object not found/i)) return 'folder atau bucket tujuan tidak ditemukan';
  const akhir = pesan.at(-1) || '';
  return `rclone gagal${akhir ? `: ${potong(akhir, 120)}` : ` dengan kode ${kode}`}`;
}

function tujuanRclone(st, host) {
  const tuju = (st.rclone_tujuan || '').trim();
  const m = /^([A-Za-z0-9_.+@][A-Za-z0-9_.+@ -]*):(.*)$/.exec(tuju);
  if (!m) throw new Galat('Tujuan rclone harus berbentuk NAMA:folder, misalnya gdrive:Cadangan-STB');
  const remote = m[1];
  const conf = uraiConf(st.rclone_conf || '');
  if (!conf.bagian.has(remote)) {
    throw new Galat(`Tujuan rclone memakai nama "${remote}", sedangkan Konfigurasi rclone berisi [${[...conf.bagian.keys()].map((n) => potong(n, 30)).join('], [')}]. Samakan namanya`);
  }
  if (!conf.bagian.get(remote).get('type')) throw new Galat(`Konfigurasi rclone untuk [${remote}] tidak lengkap, baris type tidak ada. Salin ulang keluaran "rclone config show ${remote}"`);
  const jalur = m[2] === '/' ? '/' : m[2].replace(/\/+$/, '');
  const dasar = `${remote}:${jalur === '' || jalur === '/' ? jalur : `${jalur}/`}${host}`;
  const dir = path.join(folder, 'rclone');
  const berkasConf = path.join(dir, 'rclone.conf');
  let biner = '';

  // jalankan memanggil rclone sekali. Catatannya berbentuk JSON: kemajuan dibaca dari "stats", penyebab gagal dari "msg".
  async function jalankan(arg, { saatMaju, keluaran = false, bolehKode = [], menit = 100 } = {}) {
    const proses = Bun.spawn([biner, ...arg, '--config', berkasConf, '--cache-dir', path.join(dir, 'tembolok'), '--temp-dir', sementara, ...BENDERA_RCLONE], {
      cwd: folder,
      stdin: 'ignore',
      stdout: keluaran ? 'pipe' : 'ignore',
      stderr: 'pipe',
      env: { PATH: process.env.PATH || '/usr/bin:/bin', HOME: folder, TMPDIR: sementara, LANG: 'C.UTF-8', ...(process.env.TZ ? { TZ: process.env.TZ } : {}), ...LINGKUNGAN_RCLONE },
    });
    anak = proses;
    let kelamaan = false;
    const penjaga = setTimeout(() => {
      kelamaan = true;
      proses.kill();
    }, menit * 60_000);
    const pesan = [];
    const olah = (baris) => {
      let j;
      try {
        j = JSON.parse(baris);
      } catch {
        if (baris.trim()) pesan.push(baris.trim()); // bukan JSON: biasanya rclone menolak perintahnya
        return;
      }
      if (j?.stats && saatMaju) saatMaju(Number(j.stats.bytes) || 0);
      if (/^(error|critical|fatal|emergency|alert)$/.test(j?.level)) pesan.push(String(j.msg || '').trim());
      while (pesan.length > 6) pesan.shift();
    };
    try {
      const [teks] = await Promise.all([keluaran ? new Response(proses.stdout).text() : '', bacaBaris(proses.stderr, olah)]);
      const kode = await proses.exited;
      if (kelamaan) throw new Galat('rclone dihentikan karena terlalu lama');
      if (kode !== 0 && !bolehKode.includes(kode)) throw new Galat(galatRclone(pesan, kode));
      return { kode, teks };
    } finally {
      clearTimeout(penjaga);
      anak = null;
    }
  }

  return {
    id: 'rclone',
    async siapkan() {
      biner = await pastikanRclone();
      // rclone.conf hanya ditulis ulang kalau isian setelannya berubah, supaya token yang diperbarui rclone tidak hilang.
      const berkasSidik = `${berkasConf}.sha256`;
      const sidik = sha256(conf.teks);
      if ((await bacaTeks(berkasSidik)) === sidik && (await adaBerkas(berkasConf))) return;
      await fsp.rm(`${berkasConf}.baru`, { force: true });
      await fsp.writeFile(`${berkasConf}.baru`, conf.teks, { mode: 0o600 });
      await fsp.chmod(`${berkasConf}.baru`, 0o600);
      await fsp.rename(`${berkasConf}.baru`, berkasConf);
      await fsp.writeFile(berkasSidik, `${sidik}\n`, { mode: 0o600 });
    },
    async kirim(b) {
      const kabar = kabarBerkala(`rclone: mengirim ${b.nama}`, b.ukuran);
      await jalankan(['copyto', b.jalur, `${dasar}/${b.nama}`], { saatMaju: kabar });
    },
    async rapikan(simpan, baru) {
      const h = await jalankan(['lsjson', dasar, '--files-only', '--no-modtime', '--no-mimetype'], { keluaran: true, bolehKode: [3], menit: 15 });
      if (h.kode === 3) return 0; // foldernya belum ada
      let isi;
      try {
        isi = JSON.parse(h.teks || '[]');
      } catch {
        throw new Galat('daftar berkas dari rclone tidak terbaca');
      }
      const nama = (Array.isArray(isi) ? isi : []).filter((x) => x && !x.IsDir && typeof x.Name === 'string').map((x) => x.Name);
      const buang = pilihBuang(nama, simpan, baru);
      // deletefile hanya menghapus tepat satu berkas yang disebut, tidak pernah folder atau berkas lain.
      for (const n of buang) await jalankan(['deletefile', `${dasar}/${n}`], { menit: 15 });
      return buang.length;
    },
    async uji() {
      const nama = `uji-azzura-${Date.now()}.txt`;
      const lokal = path.join(sementara, nama);
      await fsp.writeFile(lokal, 'Uji tulis dari plugin Cadangan Otomatis AzzuraPanel.\n');
      try {
        await jalankan(['copyto', lokal, `${dasar}/${nama}`], { menit: 15 });
        await jalankan(['deletefile', `${dasar}/${nama}`], { menit: 15 });
      } finally {
        await fsp.rm(lokal, { force: true });
      }
      return `bisa menulis dan menghapus di ${dasar}`;
    },
  };
}

// ---- tujuan: Telegram ----

function galatTelegram(status, ket) {
  if (status === 401 || status === 404) return 'token bot ditolak Telegram. Salin lagi token dari @BotFather';
  if (/chat not found|chat_id is empty|PEER_ID_INVALID|user not found/i.test(ket)) return 'chat tujuan tidak ditemukan. Periksa ID chat, dan pastikan tombol Start di bot itu sudah ditekan';
  if (status === 403) return 'bot tidak boleh mengirim ke chat itu. Tekan Start di bot, atau masukkan bot ke grup atau kanalnya';
  if (status === 413 || /too (big|large)/i.test(ket)) return 'berkas ditolak Telegram karena terlalu besar';
  if (status === 429) return 'Telegram meminta menunggu karena terlalu banyak kiriman. Coba lagi nanti';
  return `Telegram menolak (${status}${ket ? `: ${potong(ket, 100)}` : ''})`;
}

// aliranMultipart memberi isi permintaan multipart yang dibaca dari berkas sepotong demi sepotong saat diminta,
// jadi satu bagian 45 MB tidak pernah berada utuh di RAM.
function aliranMultipart(jalur, awal, akhir, kepala, ekor, saatMaju) {
  let fh = null;
  let posisi = awal;
  let dibuka = false;
  const tutup = async () => {
    const h = fh;
    fh = null;
    if (h) await h.close().catch(() => {});
  };
  return new ReadableStream({
    async pull(pengendali) {
      try {
        if (!dibuka) {
          dibuka = true;
          fh = await fsp.open(jalur, 'r');
          pengendali.enqueue(kepala);
          return;
        }
        if (posisi < akhir) {
          const n = Math.min(256 * 1024, akhir - posisi);
          const penyangga = Buffer.allocUnsafe(n);
          const { bytesRead } = await fh.read(penyangga, 0, n, posisi);
          if (!bytesRead) throw new Error('berkas sementara berubah saat dikirim');
          posisi += bytesRead;
          saatMaju?.(posisi - awal);
          pengendali.enqueue(penyangga.subarray(0, bytesRead));
          return;
        }
        pengendali.enqueue(ekor);
        pengendali.close();
        await tutup();
      } catch (e) {
        await tutup();
        pengendali.error(e);
      }
    },
    cancel: tutup,
  });
}

function tujuanTelegram(st, host) {
  const token = (st.tg_token || '').trim();
  const chat = (st.tg_chat || '').trim();
  if (!/^\d{5,}:[\w-]{20,}$/.test(token)) throw new Galat('token bot tidak sah. Salin lagi token dari @BotFather, bentuknya seperti 123456789:AAxxxx');
  if (!/^(-?\d{1,20}|@[A-Za-z]\w{3,})$/.test(chat)) throw new Galat('ID chat tidak sah. Isi angkanya, misalnya 123456789 atau -1001234567890, atau @namakanal');
  ingatRahasia(token, token.slice(token.indexOf(':') + 1));
  // Alamat lain hanya untuk pengujian. Di STB variabel ini tidak pernah diisi.
  const api = (process.env.AZZURA_TELEGRAM_API || 'https://api.telegram.org').replace(/\/+$/, '');

  // minta memanggil satu metode Bot API. buatIsi dipanggil lagi tiap percobaan karena aliran hanya bisa dibaca sekali.
  async function minta(metode, buatIsi, batasMs = 60_000) {
    for (let coba = 1; ; coba++) {
      let r;
      let j = null;
      try {
        r = await fetch(`${api}/bot${token}/${metode}`, { method: 'POST', ...buatIsi(), signal: AbortSignal.timeout(batasMs) });
        j = await r.json().catch(() => null);
      } catch (e) {
        if (e?.name === 'TimeoutError') throw new Galat('Telegram terlalu lama tidak menjawab');
        if (coba < 3) {
          await tunggu(5000 * coba);
          continue;
        }
        throw new Galat('Telegram tidak bisa dihubungi. Periksa internet STB');
      }
      if (r.ok && j?.ok) return j.result;
      if (r.status === 429 && coba < 4) {
        await tunggu(Math.min(Number(j?.parameters?.retry_after) || 5, 90) * 1000 + 500);
        continue;
      }
      if (r.status >= 500 && coba < 3) {
        await tunggu(5000 * coba);
        continue;
      }
      throw new Galat(galatTelegram(r.status, String(j?.description || '')));
    }
  }
  const json = (isi) => () => ({ headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(isi) });

  function kirimDokumen(jalur, awal, akhir, nama, keterangan, saatMaju) {
    const batas = `----AzzuraCadangan${crypto.randomUUID().replaceAll('-', '')}`;
    const isian = (n, v) => `--${batas}\r\nContent-Disposition: form-data; name="${n}"\r\n\r\n${v}\r\n`;
    const kepala = Buffer.from(`${isian('chat_id', chat)}${isian('caption', potong(keterangan, 1000).replace(/\r?\n/g, '\r\n'))}--${batas}\r\nContent-Disposition: form-data; name="document"; filename="${nama}"\r\nContent-Type: application/octet-stream\r\n\r\n`);
    const ekor = Buffer.from(`\r\n--${batas}--\r\n`);
    return minta('sendDocument', () => ({
      headers: { 'Content-Type': `multipart/form-data; boundary=${batas}`, 'Content-Length': String(kepala.length + (akhir - awal) + ekor.length) },
      body: aliranMultipart(jalur, awal, akhir, kepala, ekor, saatMaju),
      duplex: 'half',
    }), 40 * 60_000);
  }

  return {
    id: 'telegram',
    async siapkan() {
      // Token dan chat yang salah ketahuan di sini, sebelum berkas besar terlanjur diunggah.
      await minta('getChat', json({ chat_id: chat }));
    },
    async kirim(b) {
      const u = uraiNama(b.nama);
      const asal = `Cadangan database ${u.db}${u.server === 'utama' ? '' : ` (server ${u.server})`} dari ${host}`;
      if (b.ukuran <= BAGIAN_TG) {
        const ket = `${asal}\n${waktuTeks(u.cap)}, ${u.jenis}, ${besar(b.ukuran)}`;
        await kirimDokumen(b.jalur, 0, b.ukuran, b.nama, ket, kabarBerkala(`Telegram: mengirim ${b.nama}`, b.ukuran));
        return;
      }
      const jumlah = Math.ceil(b.ukuran / BAGIAN_TG);
      const lebar = Math.max(2, String(jumlah).length);
      lapor(`Telegram: ${b.nama} (${besar(b.ukuran)}) dikirim dalam ${jumlah} bagian karena batas berkas bot 50 MB`);
      for (let i = 0; i < jumlah; i++) {
        const awal = i * BAGIAN_TG;
        const akhir = Math.min(b.ukuran, awal + BAGIAN_TG);
        const namaBagian = `${b.nama}.bagian${String(i + 1).padStart(lebar, '0')}`;
        let ket = `${namaBagian} (${i + 1} dari ${jumlah})\n${asal}, ${waktuTeks(u.cap)}, ${besar(b.ukuran)}. Dipecah karena batas berkas bot Telegram 50 MB.\n`
          + `Unduh semua bagian ke satu folder, lalu sambung:\ncat ${b.nama}.bagian* > ${b.nama}\nDi Windows: copy /b ${b.nama}.bagian* ${b.nama}`;
        if (i === jumlah - 1 && b.sidik) ket += `\nsha256 berkas utuh: ${b.sidik}`;
        await kirimDokumen(b.jalur, awal, akhir, namaBagian, ket, kabarBerkala(`Telegram: mengirim bagian ${i + 1} dari ${jumlah}`, akhir - awal));
        if (i < jumlah - 1) lapor(`Telegram: bagian ${i + 1} dari ${jumlah} terkirim`);
      }
    },
    async uji() {
      await minta('sendMessage', json({ chat_id: chat, text: `Uji dari AzzuraPanel (${host}): plugin Cadangan Otomatis sudah tersambung ke chat ini.` }));
      return 'pesan uji terkirim ke chat tujuan';
    },
  };
}

// ---- alur utama ----

// bersihkan membuang berkas sementara, termasuk sisa dari jalan sebelumnya yang terhenti di tengah.
async function bersihkan() {
  await fsp.rm(sementara, { recursive: true, force: true }).catch(() => {});
  for (const sisa of ['unduhan.zip', 'rclone.baru', 'rclone.conf.baru']) await fsp.rm(path.join(folder, 'rclone', sisa), { force: true }).catch(() => {});
}

async function utama() {
  let masukan;
  try {
    masukan = JSON.parse(await Bun.stdin.text());
  } catch {
    masukan = null;
  }
  if (!masukan || typeof masukan !== 'object') throw new Galat('Masukan dari panel tidak terbaca. Plugin ini hanya dijalankan oleh AzzuraPanel');
  const st = masukan.setelan && typeof masukan.setelan === 'object' ? masukan.setelan : {};
  panel = { alamat: String(masukan.panel?.alamat || '').replace(/\/+$/, ''), token: String(masukan.panel?.token || '') };
  ingatRahasia(panel.token);
  if (typeof masukan.folder === 'string' && path.isAbsolute(masukan.folder) && (await adaBerkas(masukan.folder))) folder = masukan.folder;
  sementara = path.join(folder, 'sementara');
  const host = String(masukan.host || '').replace(/[^A-Za-z0-9._-]+/g, '-').replace(/^[-.]+|[-.]+$/g, '').slice(0, 60) || 'stb';
  const simpan = Math.min(365, Math.max(0, Number.parseInt(st.retensi ?? '7', 10) || 0));

  const tujuan = [];
  for (const [saklar, nama, buat] of [['ke_s3', 'S3', tujuanS3], ['ke_rclone', 'rclone', tujuanRclone], ['ke_telegram', 'Telegram', tujuanTelegram]]) {
    if (st[saklar] !== 'ya') continue;
    let t;
    try {
      t = buat(st, host);
    } catch (e) {
      t = { gagal: sebab(e) };
    }
    tujuan.push({ nama, terkirim: 0, dibuang: 0, gagal: '', galatRapikan: '', ...t });
  }
  if (!tujuan.length) throw new Galat('Belum ada tujuan yang dinyalakan. Buka setelan plugin ini, nyalakan S3, rclone, atau Telegram, lalu isi datanya');

  await bersihkan();
  await fsp.mkdir(sementara, { recursive: true, mode: 0o700 });
  const siapkanSemua = async () => {
    for (const t of tujuan) {
      try {
        if (!t.gagal) await t.siapkan();
      } catch (e) {
        t.gagal = sebab(e);
      }
      if (t.gagal) lapor(`${t.nama} gagal: ${t.gagal}`);
    }
  };

  if (masukan.tombol === 'uji') {
    await siapkanSemua();
    const baik = [];
    for (const t of tujuan) {
      if (t.gagal) continue;
      try {
        lapor(`${t.nama}: ${await t.uji(simpan)}`);
        baik.push(t.nama);
      } catch (e) {
        t.gagal = sebab(e);
        lapor(`${t.nama} gagal: ${t.gagal}`);
      }
    }
    const buruk = tujuan.filter((t) => t.gagal).map((t) => `Uji ${t.nama} gagal: ${t.gagal}`);
    if (!buruk.length) return [0, `Semua tujuan siap dipakai: ${gabung(baik)}`];
    if (baik.length) buruk.push(`Yang siap: ${gabung(baik)}`);
    return [1, rangkai(buruk)];
  }

  // Yang dikirim: cadangan yang baru dibuat (pemicu), atau cadangan terbaru tiap database (tombol Kirim sekarang).
  let daftar;
  const semua = await daftarCadangan();
  if (masukan.tombol === 'kirim') {
    const sudah = new Set();
    daftar = semua.filter((c) => !sudah.has(`${c.server}@${c.db}`) && sudah.add(`${c.server}@${c.db}`));
    if (!daftar.length) throw new Galat('Belum ada cadangan di panel. Buat cadangan dulu di halaman Database');
  } else if (masukan.pemicu === 'cadangan') {
    const baru = new Set(Array.isArray(masukan.data?.berkas) ? masukan.data.berkas : []);
    daftar = semua.filter((c) => baru.has(c.nama));
    if (!daftar.length) return [0, 'Tidak ada cadangan baru untuk dikirim'];
  } else {
    throw new Galat('Plugin ini bekerja setelah cadangan harian selesai, atau lewat tombol Kirim sekarang');
  }
  daftar.sort((a, b) => (a.nama < b.nama ? -1 : 1));
  const total = daftar.reduce((a, c) => a + c.ukuran, 0);
  lapor(`Mengirim ${daftar.length} cadangan (${besar(total)}) ke ${gabung(tujuan.map((t) => t.nama))}`);
  await siapkanSemua();

  let galatAmbil = '';
  let belumSempat = 0;
  let dikirim = 0;
  for (const [i, c] of daftar.entries()) {
    const aktif = tujuan.filter((t) => !t.gagal);
    if (!aktif.length) break;
    if (Date.now() - mulai > BATAS_JALAN) {
      belumSempat = daftar.length - i;
      break;
    }
    lapor(`[${i + 1}/${daftar.length}] ${c.nama} (${besar(c.ukuran)}): menyalin dari panel`);
    const jalur = path.join(sementara, c.nama);
    try {
      let sidik;
      try {
        sidik = await unduhCadangan(c, jalur, c.ukuran > BAGIAN_TG && aktif.some((t) => t.id === 'telegram'));
      } catch (e) {
        if (e?.hilang) {
          lapor(`${c.nama} dilewati karena sudah tidak ada di panel`);
          continue;
        }
        galatAmbil ||= sebab(e);
        lapor(`Gagal menyalin dari panel: ${sebab(e)}`);
        if (e instanceof GalatRuang) continue;
        break;
      }
      dikirim++;
      for (const t of aktif) {
        try {
          await t.kirim({ ...c, jalur, sidik });
          t.terkirim++;
          lapor(`${t.nama}: ${c.nama} terkirim`);
        } catch (e) {
          t.gagal = sebab(e);
          lapor(`${t.nama} gagal mengirim ${c.nama}: ${t.gagal}`);
        }
      }
    } finally {
      await fsp.rm(jalur, { force: true }).catch(() => {});
    }
  }

  // Cadangan harian yang lama hanya dibuang di tujuan yang menerima semua kiriman kali ini.
  if (simpan > 0 && !galatAmbil && !belumSempat) {
    const baru = new Set(daftar.map((c) => c.nama));
    for (const t of tujuan) {
      if (t.gagal || !t.rapikan || !t.terkirim) continue;
      try {
        t.dibuang = await t.rapikan(simpan, baru);
        if (t.dibuang) lapor(`${t.nama}: ${t.dibuang} cadangan harian yang lama dihapus, tiap database disisakan ${simpan} yang terbaru`);
      } catch (e) {
        t.galatRapikan = sebab(e);
        lapor(`${t.nama}: cadangan lama belum terhapus: ${t.galatRapikan}`);
      }
    }
  }

  const gagal = tujuan.filter((t) => t.gagal);
  const dibuang = tujuan.filter((t) => t.dibuang).map((t) => `${t.nama} ${t.dibuang}`);
  if (!gagal.length && !galatAmbil && !belumSempat && !tujuan.some((t) => t.galatRapikan)) {
    if (!dikirim) return [0, 'Tidak ada cadangan yang perlu dikirim'];
    const apa = dikirim === 1 && daftar.length === 1 ? `Cadangan ${daftar[0].nama} (${besar(total)})` : `${dikirim} cadangan (${besar(total)})`;
    return [0, `${apa} terkirim ke ${gabung(tujuan.map((t) => t.nama))}${dibuang.length ? `. Cadangan harian lama yang dihapus: ${dibuang.join(', ')}` : ''}`];
  }
  const bagian = [];
  if (galatAmbil) bagian.push(`Cadangan tidak tersalin dari panel: ${galatAmbil}`);
  for (const t of gagal) bagian.push(`Kiriman ke ${t.nama} gagal: ${t.gagal}`);
  for (const t of tujuan) if (t.galatRapikan) bagian.push(`Cadangan lama di ${t.nama} belum terhapus: ${t.galatRapikan}`);
  if (belumSempat) bagian.push(`${belumSempat} cadangan belum sempat dikirim karena waktunya habis`);
  const baik = tujuan.filter((t) => !t.gagal && t.terkirim).map((t) => `${t.nama} ${t.terkirim} dari ${daftar.length}`);
  if (baik.length) bagian.push(`Yang terkirim: ${baik.join(', ')}`);
  return [1, rangkai(bagian)];
}

function akhiri(kode, pesan) {
  try {
    anak?.kill();
  } catch {}
  try {
    fs.rmSync(sementara, { recursive: true, force: true });
  } catch {}
  const kalimat = String(pesan || (kode ? 'Gagal tanpa keterangan' : 'Selesai'));
  // Huruf pertama dibesarkan, kecuali kalimatnya diawali nama berkas atau alamat.
  tulis(/^\S+\.\S/.test(kalimat) ? kalimat : kalimat[0].toUpperCase() + kalimat.slice(1), 300);
  process.exit(kode);
}

for (const sinyal of ['SIGTERM', 'SIGINT', 'SIGHUP']) process.on(sinyal, () => akhiri(1, 'Dihentikan sebelum selesai, sisa kiriman dibatalkan'));
process.on('unhandledRejection', () => {}); // penyebabnya sudah ditangani di tempat janjinya ditunggu
process.on('uncaughtException', (e) => akhiri(1, `Plugin berhenti karena kesalahan tak terduga: ${sebab(e)}`));

let kode = 1;
let pesan;
try {
  [kode, pesan] = await utama();
} catch (e) {
  pesan = e instanceof Galat ? e.message : `Plugin berhenti karena kesalahan tak terduga: ${sebab(e)}`;
  kode = 1;
}
await bersihkan();
akhiri(kode, pesan);
