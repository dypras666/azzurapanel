const $ = (id) => document.getElementById(id);
const galat = (p) => { $('galat').textContent = p; $('galat').hidden = !p; };
const angka = (n) => n.toLocaleString('id', { maximumFractionDigits: 1 });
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
let sudah = false;
async function muat() {
	const k = await (await minta('/api/keadaan')).json();
	const ukuran = k.lama_buat ? ` Terakhir: suara ${angka(k.lama_suara)} detik dibuat dalam ${angka(k.lama_buat)} detik.` : '';
	$('keadaan').textContent = (k.nyala ? 'Siap bicara.' : 'Istirahat supaya hemat RAM. Menyala sendiri saat dipakai.') + ukuran;
	$('kunci').value = k.kunci;
	$('a-bicara').textContent = `POST ${location.origin}/api/bicara  {"teks": "...", "suara": "${k.suara}", "mutu": ${k.mutu}}`;
	if (sudah) return;
	sudah = true;
	const jenis = { F: 'Perempuan', M: 'Laki-laki' };
	$('suara').replaceChildren(...k.daftar.map((n) => new Option(`${jenis[n[0]] ?? 'Suara'} ${n.slice(1)} (${n})`, n, false, n === k.suara)));
	$('mutu').value = k.mutu;
}
saat('putar', async () => {
	$('putar').textContent = 'Membuat suara…';
	try {
		const r = await minta('/api/bicara', { method: 'POST', body: JSON.stringify({ teks: $('teks').value, suara: $('suara').value, mutu: Number($('mutu').value) }) });
		const a = $('audio');
		URL.revokeObjectURL(a.src);
		a.src = URL.createObjectURL(await r.blob()); a.hidden = false;
		await a.play().catch(() => {});
	} finally { $('putar').textContent = 'Bacakan'; }
	await muat();
});
saat('ganti', async () => { if (confirm('Aplikasi yang memakai kunci lama akan ditolak. Ganti?')) { await minta('/api/kunci', { method: 'POST' }); await muat(); } });
$('lihat').addEventListener('click', () => {
	const tampak = $('kunci').type === 'password';
	$('kunci').type = tampak ? 'text' : 'password'; $('lihat').textContent = tampak ? 'Tutup' : 'Lihat'; $('lihat').ariaPressed = tampak;
});
muat().catch((e) => galat(e.message));
