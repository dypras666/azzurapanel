// Menjalankan panel (WebAssembly) di Web Worker, supaya halaman tetap lancar saat panel sedang sibuk.
import { buatBerkas } from './berkas.js';

const kirim = (o, pindah) => postMessage(o, pindah || []);
const gagal = (e) => kirim({ jenis: 'gagal', pesan: String(e?.message || e) });

globalThis.azzuraGagal = gagal;
globalThis.azzuraSiap = (versi) => kirim({ jenis: 'siap', versi });
globalThis.fs = buatBerkas((s) => { if (s.trim()) console.info(s.trimEnd()); });
globalThis.path = { resolve: (...l) => l.join('/') };

const terminal = new Map();
function layaniTerminal({ id, terminal: aksi, kolom, baris, isi }) {
  if (aksi === 'buka') terminal.set(id, globalThis.azzuraTerminal(kolom, baris, (b) => kirim({ jenis: 'terminal', id, isi: b?.buffer })));
  else if (aksi === 'tulis') terminal.get(id)?.tulis(new Uint8Array(isi));
  else if (aksi === 'ukuran') terminal.get(id)?.ukuran(kolom, baris);
  else { terminal.get(id)?.tutup(); terminal.delete(id); }
}

addEventListener('message', ({ data }) => {
  if (data.terminal) return layaniTerminal(data);
  const { id, metode, alamat, kepala, isi } = data;
  globalThis.azzuraJawab(metode, alamat, kepala, new Uint8Array(isi || 0), (status, tajuk, hasil) => kirim({ jenis: 'jawab', id, status, kepala: tajuk, isi: hasil.buffer }, [hasil.buffer]));
});

try {
  const r = await fetch('panel.wasm.gz');
  if (!r.ok) throw new Error(`panel.wasm.gz: ${r.status}`);
  const total = Number(r.headers.get('Content-Length')) || 0;
  let sudah = 0;
  const hitung = new TransformStream({ transform(b, c) { sudah += b.length; kirim({ jenis: 'maju', sudah, total }); c.enqueue(b); } });
  const buka = r.body.pipeThrough(hitung).pipeThrough(new DecompressionStream('gzip'));
  await import('./wasm_exec.js');
  const go = new Go();
  go.argv = ['azzurapanel'];
  const { instance } = await WebAssembly.instantiateStreaming(new Response(buka, { headers: { 'Content-Type': 'application/wasm' } }), go.importObject);
  // Tanpa fetch, jaringan Go hanya sebatas memori worker ini: demo tidak bisa menghubungi server mana pun.
  globalThis.fetch = undefined;
  go.run(instance).then(() => gagal('panel demo berhenti'), gagal);
} catch (e) { gagal(e); }
