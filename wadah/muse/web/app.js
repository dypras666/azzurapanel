const $ = (id) => document.getElementById(id);
const galat = (p) => { $('galat').textContent = p; $('galat').hidden = !p; };
async function minta(jalur, opsi) {
	const r = await fetch(jalur, opsi);
	if (!r.ok) throw new Error((await r.json().catch(() => ({}))).galat ?? `Gagal (${r.status})`);
	return r;
}
/** Tombol dimatikan selama bekerja, dan galatnya ditampilkan di atas. */
const saat = (id, kerja) => $(id).addEventListener('click', async () => {
	galat(''); $(id).disabled = true;
	try { await kerja(); } catch (e) { galat(e.message); } finally { $(id).disabled = false; }
});
let bawaan = '', sudahCari = false;
async function muat() {
	const k = await (await minta('/api/keadaan')).json();
	bawaan = k.suara;
	$('keadaan').textContent = !k.sesi ? 'Belum tersambung ke akun Muse.' : k.galat ? `Tersambung, tetapi permintaan terakhir gagal: ${k.galat}` : k.nyala ? 'Tersambung dan siap bicara.' : 'Tersambung. Browsernya menyala saat dipakai.';
	$('b-coba').hidden = $('putus').hidden = !k.sesi;
	$('kunci').value = k.kunci;
	$('a-bicara').textContent = `POST ${location.origin}/api/bicara  {"teks": "...", "suara": "..."}`;
	$('a-mcp').textContent = `${location.origin}/mcp`;
	$('chat').textContent = k.chat ? 'Chat diizinkan: pemegang kunci bisa menyuruh agen Muse-mu.' : 'Chat tidak diizinkan: pemegang kunci hanya bisa memakai suara. Mengubahnya di setelan plugin.';
	if (k.sesi && !sudahCari) { sudahCari = true; $('tcari').click(); }
}
const pilih = () => { $('idsuara').textContent = $('suara').value; };
$('suara').addEventListener('change', pilih);
saat('tcari', async () => {
	const l = await (await minta('/api/suara?cari=' + encodeURIComponent($('cari').value))).json();
	$('suara').replaceChildren(...l.map((v) => new Option(`${v.name}: ${v.description}`, v.id, false, v.id === bawaan)));
	pilih();
	if (!l.length) throw new Error('Tidak ada suara yang cocok.');
});
saat('putar', async () => {
	const r = await minta('/api/bicara', { method: 'POST', body: JSON.stringify({ teks: $('teks').value, suara: $('suara').value || undefined }) });
	const a = $('audio');
	URL.revokeObjectURL(a.src);
	a.src = URL.createObjectURL(await r.blob()); a.hidden = false;
	await a.play().catch(() => {});
});
saat('simpan', async () => {
	const f = $('berkas').files[0];
	if (!f) throw new Error('Pilih dulu berkas muse-state.json.');
	await minta('/api/sesi', { method: 'PUT', body: await f.text() });
	$('berkas').value = ''; sudahCari = false; await muat();
});
saat('putus', async () => { if (confirm('Putuskan akun Muse dari STB ini?')) { await minta('/api/sesi', { method: 'DELETE' }); await muat(); } });
saat('ganti', async () => { if (confirm('Aplikasi yang memakai kunci lama akan ditolak. Ganti?')) { await minta('/api/kunci', { method: 'POST' }); await muat(); } });
$('lihat').addEventListener('click', () => {
	const tampak = $('kunci').type === 'password';
	$('kunci').type = tampak ? 'text' : 'password'; $('lihat').textContent = tampak ? 'Tutup' : 'Lihat'; $('lihat').ariaPressed = tampak;
});
muat().catch((e) => galat(e.message));
