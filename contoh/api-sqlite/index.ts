// API catatan dengan SQLite. Tidak butuh server database, jadi paling hemat RAM. Datanya ada di data.sqlite.
import { Database } from "bun:sqlite";

type Catatan = { id: number; isi: string; dibuat: string };

const db = new Database("data.sqlite", { create: true });
db.run("PRAGMA journal_mode = WAL");
db.run("PRAGMA synchronous = NORMAL"); // aman bersama WAL, dan jauh lebih jarang menulis ke microSD
db.run("CREATE TABLE IF NOT EXISTS catatan (id INTEGER PRIMARY KEY, isi TEXT NOT NULL, dibuat TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP)");

const semua = db.query<Catatan, []>("SELECT id, isi, dibuat FROM catatan ORDER BY id DESC LIMIT 100");
const satu = db.query<Catatan, [number]>("SELECT id, isi, dibuat FROM catatan WHERE id = ?");
const tambah = db.query<Catatan, [string]>("INSERT INTO catatan (isi) VALUES (?) RETURNING id, isi, dibuat");
const hapus = db.query<Catatan, [number]>("DELETE FROM catatan WHERE id = ? RETURNING id, isi, dibuat");

const tidakAda = () => Response.json({ galat: "catatan tidak ada" }, { status: 404 });

const server = Bun.serve({
  port: Number(process.env.PORT ?? 3000),
  routes: {
    "/": Response.json({ nama: "NAMA_APLIKASI", alamat: ["GET /catatan", "POST /catatan", "GET /catatan/:id", "DELETE /catatan/:id"] }),
    "/catatan": {
      GET: () => Response.json(semua.all()),
      POST: async (minta) => {
        const badan = (await minta.json().catch(() => null)) as { isi?: unknown } | null;
        const isi = typeof badan?.isi === "string" ? badan.isi.trim() : "";
        if (!isi || isi.length > 5000) return Response.json({ galat: "isi wajib berupa teks, paling banyak 5000 huruf" }, { status: 400 });
        return Response.json(tambah.get(isi), { status: 201 });
      },
    },
    "/catatan/:id": {
      GET: (minta) => { const c = satu.get(Number(minta.params.id)); return c ? Response.json(c) : tidakAda(); },
      DELETE: (minta) => { const c = hapus.get(Number(minta.params.id)); return c ? Response.json(c) : tidakAda(); },
    },
  },
  fetch: () => Response.json({ galat: "alamat tidak ada" }, { status: 404 }),
});

console.log(`Jalan di port ${server.port}`);
