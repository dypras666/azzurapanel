// Uji beban cbt-go dengan k6. Tiap VU adalah satu peserta: masuk, ambil soal, simpan jawaban berkala, lalu kirim.
// Pesertanya ikut tercatat, jadi jangan diarahkan ke ujian sungguhan.
//   k6 run -e ALAMAT=http://127.0.0.1:3000 -e N=500 uji/k6.js
import http from 'k6/http';
import exec from 'k6/execution';
import { sleep } from 'k6';
import { Counter } from 'k6/metrics';
import { SharedArray } from 'k6/data';
import { randomBytes } from 'k6/crypto';

const N = Number(__ENV.N || 100), ALAMAT = __ENV.ALAMAT || 'http://127.0.0.1:3000';
const MASUK = Number(__ENV.MASUK || 15), KERJA = 30, JEDA = 10, KIRIM = Number(__ENV.KIRIM || 8); // detik
const soal = new SharedArray('soal', () => JSON.parse(open('../soal.json')).soal.map((s) => ({ kunci: s.kunci, pilihan: s.pilihan.length })));
const lulus = new Counter('peserta_lulus'), beda = new Counter('nilai_beda'), diulang = new Counter('diulang');
const jenis = ['masuk', 'soal', 'simpan', 'kirim'];

export const options = {
  scenarios: { ujian: { executor: 'per-vu-iterations', vus: N, iterations: 1, maxDuration: '3m' } },
  summaryTrendStats: ['med', 'p(95)', 'p(99)', 'max'],
  thresholds: { peserta_lulus: [`count==${N}`], ...Object.fromEntries(jenis.map((j) => [`http_req_duration{name:${j}}`, ['p(95)<5000']])) },
};

// Mengulang kalau gagal, seperti halaman pesertanya. Yang gagal tetap terhitung di http_req_failed.
function minta(name, badan, id) {
  const atur = { headers: { Authorization: 'Bearer ' + id, 'Content-Type': 'application/json' }, tags: { name }, timeout: '30s' };
  for (let coba = 0; coba < 5; coba++) {
    if (coba) { diulang.add(1); sleep(coba * 0.3); }
    const r = badan ? http.post(`${ALAMAT}/api/${name}`, JSON.stringify(badan), atur) : http.get(`${ALAMAT}/api/${name}`, atur);
    if (r.status >= 200 && r.status < 300) return r;
    if (r.status >= 400 && r.status < 500) return null;
  }
  return null;
}

export default function () {
  const awal = exec.scenario.startTime, sampai = (dtk) => sleep(Math.max(0, awal / 1000 + dtk - Date.now() / 1000));
  const id = [...new Uint8Array(randomBytes(16))].map((b) => b.toString(16).padStart(2, '0')).join('');
  sampai(Math.random() * MASUK);
  if (!minta('masuk', { id, nomor: `uji-${exec.vu.idInTest}`, nama: `Peserta Uji ${exec.vu.idInTest}`, kelas: `Kelas ${(exec.vu.idInTest % 30) + 1}` }, id)) return;
  if (minta('soal', null, id)?.json('soal').length !== soal.length) return;
  const jawab = Array(soal.length).fill('-'), kali = KERJA / JEDA;
  for (let k = 0; k < kali; k++) {
    const jeda = JEDA * (0.75 + Math.random() / 2);
    if (Date.now() / 1000 + jeda > awal / 1000 + MASUK + KERJA) break;
    sleep(jeda);
    for (let x = Math.floor((k * soal.length) / kali); x < Math.floor(((k + 1) * soal.length) / kali); x++) jawab[x] = String.fromCharCode(65 + Math.floor(Math.random() * soal[x].pilihan));
    minta('simpan', { jawab: jawab.join('') }, id);
  }
  sampai(MASUK + KERJA + Math.random() * KIRIM);
  const h = minta('kirim', { jawab: jawab.join('') }, id);
  if (!h) return;
  if (h.json('benar') === jawab.filter((j, i) => j === soal[i].kunci).length) lulus.add(1); else beda.add(1);
}
