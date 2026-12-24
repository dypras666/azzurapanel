// Ujian berbasis komputer (CBT) yang tetap jalan tanpa jaringan, untuk satu kelas di satu WiFi.
//
// Alurnya: siswa masuk, mengambil nomor antrean, lalu mengunduh paket soal SATU PER SATU. Setelah paket ada di
// perangkatnya, ujian dikerjakan tanpa jaringan. Jawaban disimpan di perangkat, lalu dikirim lewat antrean yang sama
// begitu jaringan ada lagi. Dengan begitu 50 perangkat tidak pernah menarik atau mengirim data berbarengan.
//
// Setelan lewat variabel lingkungan: PORT, KODE_UJIAN (kode masuk siswa, boleh kosong), SANDI_GURU (kalau kosong
// dibuatkan dan ditulis ke log). Soalnya ada di soal.json; contohnya dibuatkan saat pertama dijalankan.
import { Database } from "bun:sqlite";
import { timingSafeEqual } from "node:crypto";

type Soal = { id: number; tanya: string; gambar?: string; pilihan: string[]; kunci: number };
type Ujian = { judul: string; menit: number; soal: Soal[] };
type Tiket = { id: string; peserta: string; jenis: "unduh" | "kirim"; sentuh: number; giliran: number };

const BATAS_GILIRAN = 20_000; // giliran yang tidak selesai dalam 20 detik dilepas, supaya antrean tidak macet
const BATAS_DIAM = 30_000; // tiket yang tidak pernah ditanyakan lagi dianggap sudah ditinggal
const MAKS_ANTRE = 500;
const MAKS_SOAL = 8 << 20;

const db = new Database("data.sqlite", { create: true });
db.run("PRAGMA journal_mode = WAL");
db.run("PRAGMA synchronous = NORMAL"); // aman bersama WAL, dan jauh lebih jarang menulis ke microSD
db.run(`CREATE TABLE IF NOT EXISTS peserta (
  id TEXT PRIMARY KEY, nama TEXT NOT NULL, nomor TEXT NOT NULL, masuk TEXT NOT NULL DEFAULT (datetime('now', 'localtime')),
  unduh TEXT, kirim TEXT, mulai INTEGER, selesai INTEGER, jawaban TEXT, benar INTEGER, jumlah INTEGER)`);
db.run("CREATE TABLE IF NOT EXISTS setelan (kunci TEXT PRIMARY KEY, isi TEXT NOT NULL)");

const acak = (n: number) => Array.from(crypto.getRandomValues(new Uint8Array(n)), (b) => b.toString(16).padStart(2, "0")).join("");

const kodeUjian = (process.env.KODE_UJIAN ?? "").trim();
let sandiGuru = (process.env.SANDI_GURU ?? "").trim();
if (!sandiGuru) {
  sandiGuru = db.query<{ isi: string }, []>("SELECT isi FROM setelan WHERE kunci = 'sandi_guru'").get()?.isi ?? "";
  if (!sandiGuru) {
    sandiGuru = acak(5);
    db.run("INSERT INTO setelan (kunci, isi) VALUES ('sandi_guru', ?)", [sandiGuru]);
  }
  console.log(`Sandi halaman guru: ${sandiGuru} (ganti lewat variabel SANDI_GURU)`);
}

// ---- soal ----

// periksaUjian menolak berkas soal yang bentuknya salah, supaya galatnya muncul saat diunggah, bukan saat ujian.
function periksaUjian(x: unknown): Ujian {
  const u = x as Partial<Ujian> | null;
  if (!u || typeof u.judul !== "string" || !u.judul.trim() || u.judul.length > 120) throw new Error("judul wajib diisi, paling banyak 120 huruf");
  if (!Number.isInteger(u.menit) || u.menit! < 1 || u.menit! > 600) throw new Error("menit harus angka 1 sampai 600");
  if (!Array.isArray(u.soal) || !u.soal.length || u.soal.length > 500) throw new Error("soal harus berisi 1 sampai 500 butir");
  const soal = u.soal.map((s, i): Soal => {
    const no = `soal ke-${i + 1}`;
    if (typeof s?.tanya !== "string" || !s.tanya.trim()) throw new Error(`${no}: tanya wajib diisi`);
    if (!Array.isArray(s.pilihan) || s.pilihan.length < 2 || s.pilihan.length > 6 || s.pilihan.some((p) => typeof p !== "string" || !p.trim())) throw new Error(`${no}: pilihan harus 2 sampai 6 teks`);
    if (!Number.isInteger(s.kunci) || s.kunci < 0 || s.kunci >= s.pilihan.length) throw new Error(`${no}: kunci harus nomor pilihan yang benar, dihitung dari 0`);
    if (s.gambar !== undefined && (typeof s.gambar !== "string" || !/^data:image\/(png|jpeg|webp|svg\+xml)[;,]/.test(s.gambar))) throw new Error(`${no}: gambar harus berupa data:image (PNG, JPEG, WebP, atau SVG)`);
    return { id: i + 1, tanya: s.tanya, gambar: s.gambar, pilihan: s.pilihan, kunci: s.kunci };
  });
  return { judul: u.judul.trim(), menit: u.menit!, soal };
}

// contohUjian membuat 40 soal bergambar, supaya paketnya cukup besar untuk mencoba antrean unduh.
function contohUjian(): Ujian {
  const soal: Soal[] = [];
  for (let i = 0; i < 40; i++) {
    const data = Array.from({ length: 6 }, (_, j) => 10 + ((i * 37 + j * 53) % 80));
    const batang = data.map((v, j) => `<rect x="${20 + j * 46}" y="${150 - v * 1.5}" width="34" height="${v * 1.5}" rx="3" fill="hsl(${(i * 29 + j * 40) % 360} 60% 50%)"/><text x="${37 + j * 46}" y="166" font-size="12" text-anchor="middle">${"ABCDEF"[j]}</text><text x="${37 + j * 46}" y="${144 - v * 1.5}" font-size="11" text-anchor="middle">${v}</text>`).join("");
    const gambar = "data:image/svg+xml," + encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 300 172" font-family="sans-serif"><rect width="300" height="172" fill="#fff"/><line x1="12" y1="150" x2="292" y2="150" stroke="#888"/>${batang}</svg>`);
    const jenis = i % 4;
    const [tanya, benar] =
      jenis === 0 ? ["Berapa jumlah nilai batang A dan F pada diagram?", data[0] + data[5]]
      : jenis === 1 ? ["Berapa selisih nilai tertinggi dan terendah pada diagram?", Math.max(...data) - Math.min(...data)]
      : jenis === 2 ? ["Berapa jumlah seluruh nilai pada diagram?", data.reduce((a, b) => a + b, 0)]
      : ["Berapa hasil kali nilai batang B dan 3, dikurangi nilai batang C?", data[1] * 3 - data[2]];
    const kunci = (i * 7) % 4;
    const pilihan = [0, 1, 2, 3].map((k) => String((benar as number) + (k - kunci) * (3 + (i % 5))));
    soal.push({ id: i + 1, tanya: `${tanya}`, gambar, pilihan, kunci });
  }
  return { judul: "Contoh Ujian Matematika", menit: 60, soal };
}

let ujian: Ujian;
let versi = "";
let paket = new Uint8Array(); // paket soal tanpa kunci, sudah dimampatkan, disusun sekali lalu dipakai semua siswa

async function muatUjian() {
  const berkas = Bun.file("soal.json");
  if (!(await berkas.exists())) await Bun.write("soal.json", JSON.stringify(contohUjian(), null, 1));
  ujian = periksaUjian(await Bun.file("soal.json").json());
  const polos = JSON.stringify({ judul: ujian.judul, menit: ujian.menit, soal: ujian.soal.map(({ kunci, ...s }) => s) });
  versi = Bun.hash(polos).toString(36);
  paket = Bun.gzipSync(new TextEncoder().encode(JSON.stringify({ versi }).slice(0, -1) + "," + polos.slice(1)));
}
await muatUjian();

// ---- antrean: hanya tiket paling depan yang boleh mengunduh atau mengirim ----

const antre: Tiket[] = [];

// rapikan membuang tiket yang ditinggal. Dipanggil di setiap permintaan, jadi tidak perlu pengatur waktu.
function rapikan(kini: number) {
  for (let i = antre.length - 1; i >= 0; i--) {
    const t = antre[i];
    if (kini - t.sentuh > BATAS_DIAM || (t.giliran && kini - t.giliran > BATAS_GILIRAN)) antre.splice(i, 1);
  }
  if (antre.length && !antre[0].giliran) antre[0].giliran = kini;
}

function lepas(id: string) {
  const i = antre.findIndex((t) => t.id === id);
  if (i >= 0) antre.splice(i, 1);
  rapikan(Date.now());
}

// keadaanTiket memberi posisi (0 berarti gilirannya) dan kapan sebaiknya bertanya lagi. Yang jauh di belakang
// bertanya lebih jarang, supaya 50 perangkat tidak membanjiri server dengan pertanyaan.
function keadaanTiket(t: Tiket) {
  const posisi = antre.indexOf(t);
  return { tiket: t.id, posisi, antre: antre.length, tunggu: posisi === 0 ? 0 : Math.min(8000, 300 + (posisi - 1) * 400) };
}

function giliran(id: string | null): Tiket | null {
  const kini = Date.now();
  rapikan(kini);
  const t = antre[0];
  if (!t || t.id !== id) return null;
  t.sentuh = kini;
  return t;
}

// ---- pembantu ----

const json = (isi: unknown, status = 200) => Response.json(isi, { status, headers: { "Cache-Control": "no-store" } });
const galat = (status: number, pesan: string) => json({ galat: pesan }, status);
const teks = (x: unknown, maks: number) => (typeof x === "string" ? x.trim().slice(0, maks) : "");

async function badan(minta: Request, maks = 64 << 10): Promise<Record<string, unknown> | null> {
  if (Number(minta.headers.get("content-length") ?? 0) > maks) return null;
  const b = await minta.arrayBuffer().catch(() => null);
  if (!b || b.byteLength > maks) return null;
  try {
    const x = JSON.parse(new TextDecoder().decode(b));
    return x && typeof x === "object" && !Array.isArray(x) ? x : null;
  } catch {
    return null;
  }
}

function sama(a: string, b: string) {
  const x = new TextEncoder().encode(a), y = new TextEncoder().encode(b);
  return x.length === y.length && timingSafeEqual(x, y);
}
const guru = (minta: Request) => sama(minta.headers.get("authorization") ?? "", "Bearer " + sandiGuru);

const cariPeserta = db.query<{ id: string; kirim: string | null; benar: number | null; jumlah: number | null }, [string]>("SELECT id, kirim, benar, jumlah FROM peserta WHERE id = ?");
const simpanPeserta = db.query("INSERT INTO peserta (id, nama, nomor) VALUES (?, ?, ?) ON CONFLICT(id) DO UPDATE SET nama = excluded.nama, nomor = excluded.nomor");
const tandaiUnduh = db.query("UPDATE peserta SET unduh = datetime('now', 'localtime') WHERE id = ?");
const simpanJawaban = db.query("UPDATE peserta SET kirim = datetime('now', 'localtime'), mulai = ?, selesai = ?, jawaban = ?, benar = ?, jumlah = ? WHERE id = ? AND kirim IS NULL");
const rekap = db.query<{ nama: string; nomor: string; masuk: string; unduh: string | null; kirim: string | null; mulai: number | null; selesai: number | null; benar: number | null; jumlah: number | null }, []>(
  "SELECT nama, nomor, masuk, unduh, kirim, mulai, selesai, benar, jumlah FROM peserta ORDER BY nomor, nama");

const nilai = (benar: number | null, jumlah: number | null) => (benar === null || !jumlah ? null : Math.round((benar / jumlah) * 1000) / 10);

// ---- alamat ----

async function api(minta: Request, jalur: string): Promise<Response> {
  const cara = minta.method;

  if (jalur === "/api/ujian" && cara === "GET") {
    return json({ judul: ujian.judul, menit: ujian.menit, soal: ujian.soal.length, versi, ukuran: paket.length, kode: kodeUjian !== "" });
  }

  if (jalur === "/api/masuk" && cara === "POST") {
    const b = await badan(minta);
    const id = teks(b?.id, 64), nama = teks(b?.nama, 60), nomor = teks(b?.nomor, 20);
    if (!/^[0-9a-f]{32}$/.test(id) || !nama || !nomor) return galat(400, "nama dan nomor peserta wajib diisi");
    if (kodeUjian && !sama(teks(b?.kode, 64), kodeUjian)) return galat(403, "kode ujian salah");
    simpanPeserta.run(id, nama, nomor);
    const p = cariPeserta.get(id);
    return json({ versi, terkirim: !!p?.kirim, nilai: nilai(p?.benar ?? null, p?.jumlah ?? null), benar: p?.benar, jumlah: p?.jumlah });
  }

  if (jalur === "/api/antre" && cara === "POST") {
    const b = await badan(minta);
    const jenis = b?.jenis === "kirim" ? "kirim" : "unduh";
    const p = cariPeserta.get(teks(b?.peserta, 64));
    if (!p) return galat(401, "masuk dulu");
    const kini = Date.now();
    rapikan(kini);
    let t = antre.find((x) => x.peserta === p.id && x.jenis === jenis);
    if (!t) {
      if (antre.length >= MAKS_ANTRE) return galat(503, "antrean penuh, coba lagi sebentar");
      t = { id: acak(8), peserta: p.id, jenis, sentuh: kini, giliran: 0 };
      antre.push(t);
      rapikan(kini);
    }
    t.sentuh = kini;
    return json(keadaanTiket(t));
  }

  const m = /^\/api\/antre\/([0-9a-f]{16})$/.exec(jalur);
  if (m) {
    const kini = Date.now();
    rapikan(kini);
    const t = antre.find((x) => x.id === m[1]);
    if (!t) return galat(404, "tiket sudah tidak berlaku, ambil nomor antrean lagi");
    if (cara === "DELETE") {
      lepas(t.id);
      return json({ pesan: "selesai" });
    }
    t.sentuh = kini;
    return json(keadaanTiket(t));
  }

  if (jalur === "/api/paket" && cara === "GET") {
    const t = giliran(new URL(minta.url).searchParams.get("tiket"));
    if (!t || t.jenis !== "unduh") return galat(429, "belum giliranmu");
    tandaiUnduh.run(t.peserta);
    return new Response(paket, { headers: { "Content-Type": "application/json", "Content-Encoding": "gzip", "Cache-Control": "no-store" } });
  }

  if (jalur === "/api/kirim" && cara === "POST") {
    const b = await badan(minta, 256 << 10);
    const p = cariPeserta.get(teks(b?.peserta, 64));
    if (!p) return galat(401, "masuk dulu");
    // Kiriman ulang (misalnya balasan yang pertama hilang di jalan) dijawab dengan hasil yang sudah tersimpan.
    if (p.kirim) return json({ terkirim: true, benar: p.benar, jumlah: p.jumlah, nilai: nilai(p.benar, p.jumlah) });
    const t = giliran(teks(b?.tiket, 32));
    if (!t || t.jenis !== "kirim" || t.peserta !== p.id) return galat(429, "belum giliranmu");
    if (b?.versi !== versi) {
      lepas(t.id);
      return galat(409, "soal di server sudah diganti, hubungi guru");
    }
    const jawab = (b?.jawaban ?? {}) as Record<string, unknown>;
    let benar = 0;
    const bersih: Record<string, number> = {};
    for (const s of ujian.soal) {
      const j = jawab[s.id];
      if (Number.isInteger(j) && (j as number) >= 0 && (j as number) < s.pilihan.length) {
        bersih[s.id] = j as number;
        if (j === s.kunci) benar++;
      }
    }
    const angka = (x: unknown) => (Number.isFinite(x) ? Math.trunc(x as number) : null);
    simpanJawaban.run(angka(b?.mulai), angka(b?.selesai), JSON.stringify(bersih), benar, ujian.soal.length, p.id);
    lepas(t.id);
    return json({ terkirim: true, benar, jumlah: ujian.soal.length, nilai: nilai(benar, ujian.soal.length) });
  }

  if (jalur.startsWith("/api/guru/")) {
    if (!guru(minta)) return galat(401, "sandi guru salah");
    if (jalur === "/api/guru/rekap" && cara === "GET") {
      rapikan(Date.now());
      return json({ judul: ujian.judul, menit: ujian.menit, soal: ujian.soal.length, versi, ukuran: paket.length, antre: antre.length,
        peserta: rekap.all().map((p) => ({ ...p, nilai: nilai(p.benar, p.jumlah) })) });
    }
    if (jalur === "/api/guru/hasil.csv" && cara === "GET") {
      const sel = (x: unknown) => `"${String(x ?? "").replace(/"/g, '""').replace(/^([=+\-@])/, "'$1")}"`;
      const baris = rekap.all().map((p) => [p.nomor, p.nama, p.unduh, p.kirim, p.benar, p.jumlah, nilai(p.benar, p.jumlah),
        p.mulai && p.selesai ? Math.round((p.selesai - p.mulai) / 60000) : ""].map(sel).join(","));
      return new Response(["nomor,nama,unduh,kirim,benar,jumlah,nilai,menit", ...baris].join("\r\n") + "\r\n", { headers: { "Content-Type": "text/csv; charset=utf-8", "Cache-Control": "no-store" } });
    }
    if (jalur === "/api/guru/soal" && cara === "PUT") {
      const b = await badan(minta, MAKS_SOAL);
      let baru: Ujian;
      try {
        baru = periksaUjian(b);
      } catch (e) {
        return galat(400, (e as Error).message);
      }
      await Bun.write("soal.json", JSON.stringify(baru, null, 1));
      await muatUjian();
      return json({ pesan: `${ujian.soal.length} soal disimpan`, versi });
    }
    if (jalur === "/api/guru/hasil" && cara === "DELETE") {
      db.run("DELETE FROM peserta");
      antre.length = 0;
      return json({ pesan: "semua peserta dan hasil dihapus" });
    }
  }
  return galat(404, "alamat tidak ada");
}

const server = Bun.serve({
  port: Number(process.env.PORT ?? 3000),
  async fetch(minta) {
    let jalur: string;
    try {
      jalur = decodeURIComponent(new URL(minta.url).pathname);
    } catch {
      return new Response("Alamat tidak sah", { status: 400 });
    }
    if (jalur.startsWith("/api/")) return api(minta, jalur);
    if (jalur.includes("..") || jalur.includes("\0")) return new Response("Alamat tidak sah", { status: 400 });
    if (jalur.endsWith("/")) jalur += "index.html";
    if (jalur === "/guru") jalur = "/guru.html";
    const berkas = Bun.file("publik" + jalur);
    // no-cache: halaman selalu ditanyakan lagi ke server kalau ada jaringan, dan diambil dari simpanan kalau tidak ada.
    return (await berkas.exists()) ? new Response(berkas, { headers: { "Cache-Control": "no-cache" } }) : new Response("Halaman tidak ada", { status: 404 });
  },
});

console.log(`Jalan di port ${server.port}: ${ujian.soal.length} soal, paket ${Math.round(paket.length / 1024)} KB`);
