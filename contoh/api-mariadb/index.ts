// API catatan dengan MariaDB. Alamat dan sandi database diisi panel di variabel DATABASE_URL.
import { SQL } from "bun";

const sql = new SQL(process.env.DATABASE_URL!, { max: 4 }); // sedikit sambungan sudah cukup, dan tiap sambungan memakai RAM
await sql`CREATE TABLE IF NOT EXISTS catatan (id INT AUTO_INCREMENT PRIMARY KEY, isi TEXT NOT NULL, dibuat TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP)`;

const tidakAda = () => Response.json({ galat: "catatan tidak ada" }, { status: 404 });

const server = Bun.serve({
  port: Number(process.env.PORT ?? 3000),
  routes: {
    "/": Response.json({ nama: "NAMA_APLIKASI", alamat: ["GET /catatan", "POST /catatan", "GET /catatan/:id", "DELETE /catatan/:id"] }),
    "/catatan": {
      GET: async () => Response.json(await sql`SELECT id, isi, dibuat FROM catatan ORDER BY id DESC LIMIT 100`),
      POST: async (minta) => {
        const badan = (await minta.json().catch(() => null)) as { isi?: unknown } | null;
        const isi = typeof badan?.isi === "string" ? badan.isi.trim() : "";
        if (!isi || isi.length > 5000) return Response.json({ galat: "isi wajib berupa teks, paling banyak 5000 huruf" }, { status: 400 });
        const [c] = await sql`INSERT INTO catatan (isi) VALUES (${isi}) RETURNING id, isi, dibuat`;
        return Response.json(c, { status: 201 });
      },
    },
    "/catatan/:id": {
      GET: async (minta) => {
        const [c] = await sql`SELECT id, isi, dibuat FROM catatan WHERE id = ${Number(minta.params.id)}`;
        return c ? Response.json(c) : tidakAda();
      },
      DELETE: async (minta) => {
        const [c] = await sql`DELETE FROM catatan WHERE id = ${Number(minta.params.id)} RETURNING id, isi, dibuat`;
        return c ? Response.json(c) : tidakAda();
      },
    },
  },
  error: (e) => { console.error(e); return Response.json({ galat: "database sedang bermasalah" }, { status: 500 }); },
  fetch: () => Response.json({ galat: "alamat tidak ada" }, { status: 404 }),
});

console.log(`Jalan di port ${server.port}`);
