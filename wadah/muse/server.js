// Plugin Muse AI: suara (dan kalau diizinkan, chat) Muse untuk aplikasi di jaringan rumah.
import http from 'node:http';
import { randomBytes } from 'node:crypto';
import { chmod, readFile, rename, rm, stat, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { buatIzin, periksaIzin, sama } from './izin.js';
import { Mesin } from './mesin.js';
import { buatAnak } from './anak.js';

const WEB = path.join(path.dirname(fileURLToPath(import.meta.url)), 'web');
const HALAMAN = { '/': ['index.html', 'text/html; charset=utf-8'], '/app.js': ['app.js', 'text/javascript; charset=utf-8'], '/gaya.css': ['gaya.css', 'text/css; charset=utf-8'] };
const KUE = 'muse_masuk', LAMA = 14 * 24 * 3600;
const MAKS_TEKS = 4000, MAKS_SESI = 12 << 20;

class Salah extends Error { constructor(kode, pesan) { super(pesan); this.kode = kode; this.salahIsi = true; } }

async function bacaIsi(req, maks) {
	const l = []; let n = 0;
	for await (const b of req) { if ((n += b.length) > maks) throw new Salah(413, 'isinya terlalu besar'); l.push(b); }
	return Buffer.concat(l).toString('utf8');
}
const uraiJSON = (s) => { try { const x = JSON.parse(s); if (x && typeof x === 'object') return x; } catch {} throw new Salah(400, 'isinya bukan JSON'); };
/** Sesi Playwright yang memuat kue muse.ai. Isinya tidak pernah dikirim balik atau dicatat. */
export function periksaSesi(s) {
	const x = uraiJSON(s);
	const sah = Array.isArray(x.cookies) && Array.isArray(x.origins) && x.cookies.some((k) => /(^|\.)muse\.ai$/.test(String(k?.domain)));
	if (!sah) throw new Salah(400, 'ini bukan berkas sesi Muse. Pakai muse-state.json hasil npm run export-state');
	return s;
}

export async function buatServer({ data, sandi, buatMuse, chat = false, suaraBawaan = 'avocado_v2:vg_id_f32', tidurMs, log = console.log }) {
	const berkasSesi = path.join(data, 'sesi.json'), berkasKunci = path.join(data, 'kunci');
	const tulis = async (f, isi) => { await writeFile(f + '.baru', isi, { mode: 0o600 }); await chmod(f + '.baru', 0o600); await rename(f + '.baru', f); };
	const adaSesi = () => stat(berkasSesi).then(() => true, () => false);
	let kunci = await readFile(berkasKunci, 'utf8').catch(() => '');
	const gantiKunci = async () => { const k = randomBytes(24).toString('base64url'); await tulis(berkasKunci, k); kunci = k; };
	if (kunci.length < 32) await gantiKunci();
	const mesin = new Mesin(buatMuse, { tidurMs, log });
	const terpakai = new Map();
	let daftarSuara = null;

	const pakai = async (f) => { if (!(await adaSesi())) throw new Salah(409, 'Muse belum disambungkan. Buka plugin Muse AI di AzzuraPanel'); return mesin.pakai(f); };
	const semuaSuara = async () => (daftarSuara ??= await pakai((m) => m.voices()));
	const cariSuara = async (kata) => {
		const k = String(kata ?? '').toLowerCase().split(/\s+/).filter(Boolean);
		return (await semuaSuara()).filter((v) => k.every((x) => `${v.id} ${v.name} ${v.description}`.toLowerCase().includes(x))).slice(0, 100);
	};
	const periksaTeks = (teks, suara) => {
		if (typeof teks !== 'string' || !teks.trim() || teks.length > MAKS_TEKS) throw new Salah(400, `teks harus diisi, paling panjang ${MAKS_TEKS} huruf`);
		if (suara !== undefined && !/^[\w:.-]{1,120}$/.test(suara)) throw new Salah(400, 'id suara tidak sah');
	};
	const bicara = (teks, suara, onChunk) => pakai(async (m) => {
		const mp3 = await m.speak(teks, { voiceId: suara || suaraBawaan, onChunk });
		if (!mp3.length) throw new Error('Muse tidak mengirim audio');
		return mp3;
	});

	// Pustaka MCP memakai sekitar 20 MB, jadi baru dimuat saat ada yang memakainya.
	async function buatMCP() {
		const [{ McpServer }, { StreamableHTTPServerTransport }, { z }] = await Promise.all([import('@modelcontextprotocol/sdk/server/mcp.js'), import('@modelcontextprotocol/sdk/server/streamableHttp.js'), import('zod')]);
		const s = new McpServer({ name: 'muse', version: '1.0.0' });
		const teks = (x) => ({ content: [{ type: 'text', text: JSON.stringify(x) }] });
		const alat = (nama, description, inputSchema, f) => s.registerTool(nama, { description, inputSchema }, async (a) => {
			try { return await f(a); } catch (e) { return { isError: true, content: [{ type: 'text', text: String(e.message).split('\n')[0] }] }; }
		});
		alat('muse_list_voices', 'Cari suara Muse, misalnya "feminine indonesia". Paling banyak 100 hasil.', { cari: z.string().default('') }, async ({ cari }) => teks(await cariSuara(cari)));
		alat('muse_speak', 'Bacakan teks dengan suara Muse. Hasilnya MP3.', { text: z.string().min(1).max(MAKS_TEKS), voice_id: z.string().optional() }, async ({ text, voice_id }) => {
			periksaTeks(text, voice_id);
			return { content: [{ type: 'audio', mimeType: 'audio/mpeg', data: (await bicara(text, voice_id)).toString('base64') }] };
		});
		if (chat) {
			alat('muse_send_message', 'Kirim pesan ke chat utama Muse dan tunggu balasannya. Muse bisa menjalankan aksi sesuai izin di akunnya.', { message: z.string().min(1), timeout_seconds: z.number().int().min(10).max(600).default(180) },
				async ({ message, timeout_seconds }) => teks(await pakai((m) => m.send(message, { timeoutMs: timeout_seconds * 1000 }))));
			alat('muse_read_chat', 'Baca pesan terakhir di chat utama Muse.', { limit: z.number().int().min(1).max(100).default(20) },
				async ({ limit }) => teks(await pakai(async (m) => m.history(await m.primarySessionId(), limit))));
		}
		return [s, new StreamableHTTPServerTransport({ sessionIdGenerator: undefined, enableJsonResponse: true })];
	}

	/** Alamat yang boleh dipakai aplikasi dengan kunci, dan juga oleh halaman ini. */
	async function layanan(req, res, url) {
		if (req.method === 'GET' && url.pathname === '/api/suara') return res.kirim(200, await cariSuara(url.searchParams.get('cari')));
		if (req.method === 'POST' && url.pathname === '/api/bicara') {
			const { teks, suara } = uraiJSON(await bacaIsi(req, 64 << 10));
			periksaTeks(teks, suara);
			// Audio diteruskan begitu tiba, jadi bisa diputar sebelum selesai dibuat.
			const kepala = () => { if (!res.headersSent) res.writeHead(200, { 'content-type': 'audio/mpeg' }); };
			await bicara(teks, suara, (b) => { kepala(); res.write(b); });
			return res.end();
		}
		return false;
	}
	async function pengaturan(req, res, url) {
		const a = `${req.method} ${url.pathname}`;
		if (a === 'GET /api/keadaan') return res.kirim(200, { sesi: await adaSesi(), nyala: mesin.nyala, galat: mesin.galat, terakhir: mesin.terakhir, kunci, chat, suara: suaraBawaan });
		if (a === 'PUT /api/sesi') {
			const isi = periksaSesi(await bacaIsi(req, MAKS_SESI));
			await mesin.tutup(); // dulu, karena penutupannya menulis sesi lama
			await tulis(berkasSesi, isi);
			daftarSuara = null; mesin.galat = '';
			return res.kirim(200, { tersimpan: true });
		}
		if (a === 'DELETE /api/sesi') { await mesin.tutup(); await rm(berkasSesi, { force: true }); daftarSuara = null; mesin.galat = ''; return res.kirim(200, { dihapus: true }); }
		if (a === 'POST /api/kunci') { await gantiKunci(); return res.kirim(200, { kunci }); }
		return layanan(req, res, url);
	}
	function masuk(req, res, url) {
		const izin = url.searchParams.get('izin'), habis = periksaIzin(sandi, 'masuk', izin), kini = Date.now() / 1000;
		for (const [k, t] of terpakai) if (t < kini) terpakai.delete(k);
		if (!habis || terpakai.has(izin)) return false;
		terpakai.set(izin, habis);
		const aman = req.headers['x-forwarded-proto'] === 'https' ? '; Secure' : '';
		res.writeHead(303, { location: '/', 'set-cookie': `${KUE}=${buatIzin(sandi, 'sesi', LAMA)}; Path=/; Max-Age=${LAMA}; HttpOnly; SameSite=Lax${aman}` }).end();
		return true;
	}

	const server = http.createServer(async (req, res) => {
		const url = new URL(req.url, 'http://x');
		res.kirim = (kode, isi) => res.writeHead(kode, { 'content-type': 'application/json; charset=utf-8' }).end(JSON.stringify(isi));
		for (const [k, v] of Object.entries({ 'content-security-policy': "default-src 'self'; media-src 'self' blob:; img-src 'self' data:; frame-ancestors 'none'; form-action 'self'; base-uri 'none'",
			'x-content-type-options': 'nosniff', 'referrer-policy': 'no-referrer', 'cache-control': 'no-store' })) res.setHeader(k, v);
		try {
			const bearer = /^Bearer (.+)$/.exec(req.headers.authorization ?? '')?.[1];
			if (bearer !== undefined || url.pathname === '/mcp') {
				if (!sama(bearer ?? '', kunci)) throw new Salah(401, 'kunci API salah');
				if (url.pathname === '/mcp') {
					if (req.method !== 'POST') return res.writeHead(405, { allow: 'POST' }).end();
					const isi = uraiJSON(await bacaIsi(req, 256 << 10));
					const [s, t] = await buatMCP();
					res.on('close', () => { t.close(); s.close(); });
					await s.connect(t);
					return await t.handleRequest(req, res, isi);
				}
				if ((await layanan(req, res, url)) === false) throw new Salah(404, 'alamat tidak ada');
				return;
			}
			if (req.method === 'GET' && url.pathname === '/masuk' && masuk(req, res, url)) return;
			const kue = new RegExp(`(?:^|; )${KUE}=([^;]+)`).exec(req.headers.cookie ?? '')?.[1];
			const sudah = !!periksaIzin(sandi, 'sesi', kue);
			if (url.pathname.startsWith('/api/')) {
				if (!sudah) throw new Salah(401, 'Masuk lagi dari AzzuraPanel: buka Plugin, Muse AI, lalu tekan Buka.');
				// Kue ikut terkirim dari situs lain, jadi permintaan yang mengubah sesuatu harus datang dari halaman ini.
				const asal = req.headers.origin;
				if (req.method !== 'GET' && (!asal || !URL.canParse(asal) || new URL(asal).host !== req.headers.host)) throw new Salah(403, 'asal permintaan tidak dikenal');
				if ((await pengaturan(req, res, url)) === false) throw new Salah(404, 'alamat tidak ada');
				return;
			}
			if (sudah && url.pathname === '/masuk') return res.writeHead(303, { location: '/' }).end();
			const h = HALAMAN[url.pathname];
			if (!sudah && url.pathname !== '/gaya.css') return res.writeHead(401, { 'content-type': 'text/html; charset=utf-8' }).end(await readFile(path.join(WEB, 'masuk.html')));
			if (!h) throw new Salah(404, 'halaman tidak ada');
			res.writeHead(200, { 'content-type': h[1] }).end(await readFile(path.join(WEB, h[0])));
		} catch (e) {
			if (res.headersSent) return res.destroy();
			res.kirim(e.kode ?? 502, { galat: e.kode ? e.message : 'Muse gagal: ' + String(e.message).split('\n')[0].slice(0, 200) });
		}
	});
	return { server, mesin };
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
	const { SANDI, PORT = '8797', DATA = '/data', CHAT, SELALU_SIAP, SUARA } = process.env;
	if (!SANDI) throw new Error('SANDI belum diisi');
	process.umask(0o077);
	process.env.MUSE_STORAGE_STATE = path.join(DATA, 'sesi.json');
	process.env.MUSE_LITE = '1';
	const { server, mesin } = await buatServer({ data: DATA, sandi: SANDI, buatMuse: () => buatAnak(), chat: CHAT === 'ya', suaraBawaan: SUARA || undefined, tidurMs: SELALU_SIAP === 'ya' ? 0 : 5 * 60_000 });
	server.listen(Number(PORT), () => console.log(`Muse AI siap di port ${PORT}`));
	if (SELALU_SIAP === 'ya' && await stat(process.env.MUSE_STORAGE_STATE).catch(() => null)) mesin.pakai((m) => m.start()).catch(() => {});
	for (const s of ['SIGTERM', 'SIGINT']) process.once(s, async () => { await Promise.race([mesin.tutup(), new Promise((ok) => setTimeout(ok, 5000))]); process.exit(0); });
}
