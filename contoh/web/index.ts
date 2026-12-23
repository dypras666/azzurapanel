// Server web kecil. Semua berkas di folder publik/ langsung bisa dibuka lewat browser.
const server = Bun.serve({
  port: Number(process.env.PORT ?? 3000),
  routes: {
    "/api/waktu": () => Response.json({ waktu: new Date().toISOString() }),
  },
  async fetch(minta) {
    let jalur: string;
    try {
      jalur = decodeURIComponent(new URL(minta.url).pathname);
    } catch {
      return new Response("Alamat tidak sah", { status: 400 });
    }
    if (jalur.includes("..") || jalur.includes("\0")) return new Response("Alamat tidak sah", { status: 400 });
    if (jalur.endsWith("/")) jalur += "index.html";
    const berkas = Bun.file("publik" + jalur);
    return (await berkas.exists()) ? new Response(berkas) : new Response("Halaman tidak ada", { status: 404 });
  },
});

console.log(`Jalan di port ${server.port}`);
