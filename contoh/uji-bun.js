// Dijalankan panel sekali setelah mengunduh satu versi Bun, untuk memastikan versi itu jalan di prosesor STB.
import { Database } from "bun:sqlite";
const db = new Database(":memory:");
db.run("CREATE TABLE t (a INT)");
for (let i = 0; i < 500; i++) db.run("INSERT INTO t VALUES (?)", [i]);
let x = 0;
for (let i = 0; i < 3e6; i++) x = (x * 31 + i) % 1000003; // cukup lama supaya kode mesinnya ikut dibuat dan dicoba
new Bun.CryptoHasher("sha256").update("azzura").digest("hex");
const server = Bun.serve({ port: 0, hostname: "127.0.0.1", fetch: () => Response.json({ ok: true }) });
const jawab = await (await fetch(server.url)).json();
await server.stop(true);
const utuh = Bun.gunzipSync(Bun.gzipSync(new TextEncoder().encode("azzura".repeat(5000)))).length;
if (!jawab.ok || utuh !== 30000 || db.query("SELECT SUM(a) AS s FROM t").get().s !== 124750) throw new Error("hasil hitungan salah");
console.log("Bun " + Bun.version + " jalan di prosesor ini");
