// Muse dan Playwright berjalan di proses sendiri. Saat menganggur prosesnya dimatikan, jadi seluruh RAM-nya kembali ke STB.
import { fork } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const BERKAS = fileURLToPath(import.meta.url);

/** Pengganti objek Muse yang meneruskan panggilan ke proses anak. */
export function buatAnak({ berkas = BERKAS, env = process.env } = {}) {
	const anak = fork(berkas, ['anak'], { env, serialization: 'advanced', execArgv: ['--max-old-space-size=192', '--max-semi-space-size=2'] });
	const tunggu = new Map();
	let nomor = 0, mati = false;
	const selesai = new Promise((ok) => {
		const usai = () => { mati = true; for (const t of tunggu.values()) t.gagal(new Error('proses Muse berhenti')); tunggu.clear(); ok(); };
		anak.once('exit', usai); anak.once('error', usai);
	});
	anak.on('message', ({ id, potongan, hasil, galat }) => {
		const t = tunggu.get(id);
		if (!t) return;
		if (potongan) return t.onChunk?.(Buffer.from(potongan));
		tunggu.delete(id);
		if (galat) t.gagal(new Error(galat)); else t.ok(hasil);
	});
	const panggil = (nama, isi = [], onChunk) => new Promise((ok, gagal) => {
		if (mati) return gagal(new Error('proses Muse berhenti'));
		const id = ++nomor;
		tunggu.set(id, { ok, gagal, onChunk });
		anak.send({ id, nama, isi }, (e) => { if (e && tunggu.delete(id)) gagal(e); });
	});
	return {
		start: () => panggil('start'),
		voices: () => panggil('voices'),
		speak: async (teks, { voiceId, onChunk }) => Buffer.from(await panggil('speak', [teks, { voiceId }], onChunk)),
		send: (pesan, opsi) => panggil('send', [pesan, opsi]),
		primarySessionId: () => panggil('primarySessionId'),
		history: (...isi) => panggil('history', isi),
		async close() {
			if (mati) return;
			const jam = setTimeout(() => anak.kill('SIGKILL'), 4000);
			panggil('close').catch(() => {});
			await selesai;
			clearTimeout(jam);
		},
	};
}

/** Sisi anak: menjalankan panggilan dari induknya, lalu keluar setelah ditutup atau ditinggal induknya. */
export function layani(muse) {
	const tutup = async () => { await Promise.resolve(muse.close()).catch(() => {}); process.exit(0); };
	process.on('disconnect', tutup);
	process.on('message', async ({ id, nama, isi }) => {
		if (nama === 'close') return tutup();
		try {
			if (nama === 'speak') isi[1].onChunk = (b) => process.send({ id, potongan: b });
			const hasil = await muse[nama](...isi);
			process.send({ id, hasil: nama === 'start' ? null : hasil });
		} catch (e) { process.send({ id, galat: String(e?.message ?? e) }); }
	});
}

if (process.argv[2] === 'anak' && process.argv[1] === BERKAS) {
	const { Muse } = await import('./muse.js');
	layani(new Muse());
}
