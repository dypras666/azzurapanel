import test from 'node:test';
import assert from 'node:assert/strict';
import { createHmac } from 'node:crypto';
import { mkdtemp, readFile, stat, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { Client } from '@modelcontextprotocol/sdk/client/index.js';
import { StreamableHTTPClientTransport } from '@modelcontextprotocol/sdk/client/streamableHttp.js';
import { buatServer } from './server.js';
import { Mesin } from './mesin.js';
import { buatAnak } from './anak.js';

const SANDI = 'sandi-uji', SESI = JSON.stringify({ cookies: [{ name: 'a', value: 'RAHASIA', domain: '.muse.ai' }], origins: [] });
const SUARA = [{ id: 'x:f1', name: 'Bell', description: 'Feminine, English (Indonesia)' }, { id: 'x:m1', name: 'Drum', description: 'Masculine' }];
const izinPanel = (detik = 60, acak = 'abc') => { const isi = `${Math.floor(Date.now() / 1000) + detik}.${acak}`; return `${isi}.${createHmac('sha256', SANDI).update('masuk|' + isi).digest('hex')}`; };

async function siapkan(t, opsi = {}) {
	const data = await mkdtemp(path.join(os.tmpdir(), 'muse-uji-')), catat = { dibuat: 0, ditutup: 0, bicara: [] };
	const buatMuse = () => { catat.dibuat++; return {
		voices: async () => SUARA, close: async () => { catat.ditutup++; }, primarySessionId: async () => 's', history: async () => [], send: async (m) => ({ m }),
		speak: async (teks, { voiceId, onChunk }) => { catat.bicara.push([teks, voiceId]); if (teks === 'rusak') throw new Error('gateway putus\n at x'); onChunk?.(Buffer.from('ab')); onChunk?.(Buffer.from('cd')); return Buffer.from('abcd'); },
	}; };
	const { server, mesin } = await buatServer({ data, sandi: SANDI, buatMuse, tidurMs: 0, log() {}, ...opsi });
	await new Promise((ok) => server.listen(0, '127.0.0.1', ok));
	t.after(async () => { await mesin.tutup(); server.closeAllConnections(); server.close(); });
	const asal = `http://127.0.0.1:${server.address().port}`;
	const minta = (j, o) => fetch(asal + j, { redirect: 'manual', ...o });
	const masuk = await minta('/masuk?izin=' + izinPanel());
	const cookie = masuk.headers.get('set-cookie').split(';')[0];
	const hal = (j, method = 'GET', body, origin = asal) => minta(j, { method, body, headers: { cookie, origin } });
	return { data, catat, asal, minta, hal };
}

test('hanya yang masuk lewat panel, izin sekali pakai', async (t) => {
	const { minta, hal, asal } = await siapkan(t);
	assert.equal((await minta('/')).status, 401);
	assert.equal((await minta('/api/keadaan')).status, 401);
	assert.equal((await minta('/masuk?izin=' + izinPanel())).status, 401, 'izin yang sama tidak bisa dipakai lagi');
	assert.equal((await minta('/masuk?izin=' + izinPanel(-1, 'z'))).status, 401, 'izin kedaluwarsa');
	assert.equal((await minta('/masuk?izin=' + izinPanel(60, 'y') + '0')).status, 401);
	assert.equal((await hal('/')).status, 200);
	assert.equal((await hal('/api/kunci', 'POST', undefined, 'http://jahat.id')).status, 403);
	assert.equal((await minta('/api/kunci', { method: 'POST', headers: { cookie: 'muse_masuk=1.2.3', origin: asal } })).status, 401);
	assert.equal((await hal('/server.js')).status, 404);
});
test('sesi disimpan tertutup, dan tidak pernah dikirim balik', async (t) => {
	const { hal, data } = await siapkan(t);
	assert.equal((await hal('/api/bicara', 'POST', '{"teks":"a"}')).status, 409);
	for (const x of ['bukan json', '{}', '{"cookies":[{"domain":"muse.ai.jahat.id"}],"origins":[]}']) assert.equal((await hal('/api/sesi', 'PUT', x)).status, 400);
	assert.equal((await hal('/api/sesi', 'PUT', SESI)).status, 200);
	assert.equal((await stat(path.join(data, 'sesi.json'))).mode & 0o777, 0o600);
	const k = await (await hal('/api/keadaan')).text();
	assert.ok(JSON.parse(k).sesi && !k.includes('RAHASIA'));
	assert.equal((await hal('/api/sesi', 'DELETE')).status, 200);
	assert.equal(JSON.parse(await (await hal('/api/keadaan')).text()).sesi, false);
});
test('kunci API hanya untuk suara, dan bisa diganti', async (t) => {
	const { hal, minta, data, catat } = await siapkan(t);
	await hal('/api/sesi', 'PUT', SESI);
	const pakai = (kunci) => (j, method = 'GET', body) => minta(j, { method, body, headers: { authorization: 'Bearer ' + kunci } });
	const lama = await readFile(path.join(data, 'kunci'), 'utf8'), api = pakai(lama);
	const r = await api('/api/bicara', 'POST', '{"teks":"halo","suara":"x:f1"}');
	assert.equal(r.headers.get('content-type'), 'audio/mpeg'); assert.equal(await r.text(), 'abcd');
	assert.deepEqual(catat.bicara, [['halo', 'x:f1']]);
	assert.deepEqual((await (await api('/api/suara?cari=feminine indonesia')).json()).map((v) => v.id), ['x:f1']);
	for (const b of ['{"teks":""}', '{"teks":"a","suara":"../x y"}', JSON.stringify({ teks: 'a'.repeat(4001) })]) assert.equal((await api('/api/bicara', 'POST', b)).status, 400);
	assert.equal((await api('/api/bicara', 'POST', '{"teks":"' + 'a'.repeat(70000) + '"}')).status, 413);
	for (const [j, m] of [['/api/keadaan', 'GET'], ['/api/sesi', 'DELETE'], ['/api/kunci', 'POST']]) assert.equal((await api(j, m)).status, 404, j);
	assert.equal((await pakai('salah')('/api/suara')).status, 401);
	assert.equal((await api('/api/bicara', 'POST', '{"teks":"rusak"}')).status, 502);
	assert.equal(await (await api('/api/bicara', 'POST', '{"teks":"lagi"}')).text(), 'abcd');
	assert.deepEqual([catat.dibuat, catat.ditutup], [2, 1], 'browser baru setelah putus');
	await hal('/api/kunci', 'POST');
	assert.equal((await api('/api/suara')).status, 401);
});
test('MCP: chat hanya ada kalau diizinkan', async (t) => {
	for (const chat of [false, true]) {
		const { hal, asal, data } = await siapkan(t, { chat });
		await hal('/api/sesi', 'PUT', SESI);
		assert.equal((await fetch(asal + '/mcp', { method: 'POST', body: '{}' })).status, 401);
		const k = new Client({ name: 'uji', version: '1' });
		await k.connect(new StreamableHTTPClientTransport(new URL(asal + '/mcp'), { requestInit: { headers: { authorization: 'Bearer ' + await readFile(path.join(data, 'kunci'), 'utf8') } } }));
		const nama = (await k.listTools()).tools.map((x) => x.name);
		assert.equal(nama.includes('muse_send_message'), chat); assert.ok(nama.includes('muse_speak'));
		const r = await k.callTool({ name: 'muse_speak', arguments: { text: 'hai' } });
		assert.equal(Buffer.from(r.content[0].data, 'base64').toString(), 'abcd');
		await k.close();
	}
});
test('mesin tidur saat menganggur dan membatasi yang bersamaan', async () => {
	let bersama = 0, puncak = 0, tutup = 0;
	const m = new Mesin(() => ({ close: async () => { tutup++; } }), { tidurMs: 30, slot: 2, log() {} });
	await Promise.all([1, 2, 3, 4, 5].map(() => m.pakai(async () => { puncak = Math.max(puncak, ++bersama); await new Promise((ok) => setTimeout(ok, 10)); bersama--; })));
	assert.equal(puncak, 2); assert.ok(m.nyala);
	await new Promise((ok) => setTimeout(ok, 80));
	assert.ok(!m.nyala); assert.equal(tutup, 1);
});
test('proses anak: audio bertahap, galat, dan benar-benar berhenti', async () => {
	const berkas = path.join(await mkdtemp(path.join(os.tmpdir(), 'muse-anak-')), 'a.mjs');
	await writeFile(berkas, `import { layani } from ${JSON.stringify(new URL('./anak.js', import.meta.url).href)};
		layani({ close: async () => {}, voices: async () => [{ id: process.pid }], speak: async (t, { voiceId, onChunk }) => {
			if (t === 'mati') process.exit(1); if (t === 'rusak') throw new Error('putus'); onChunk(Buffer.from(voiceId)); return Buffer.from(voiceId + t); } });`);
	const m = buatAnak({ berkas }), l = [];
	assert.equal((await m.speak('x', { voiceId: 'ab', onChunk: (b) => l.push(b.toString()) })).toString(), 'abx');
	assert.deepEqual(l, ['ab']);
	await assert.rejects(m.speak('rusak', {}), /putus/);
	const [{ id: pid }] = await m.voices();
	await m.close();
	assert.throws(() => process.kill(pid, 0), 'prosesnya sudah tidak ada');
	const n = buatAnak({ berkas });
	await assert.rejects(n.speak('mati', {}), /berhenti/);
	await assert.rejects(n.voices(), /berhenti/);
	await n.close();
});
