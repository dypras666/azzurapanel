// Halaman Plugin: bagian panel yang bisa dimatikan, plugin tambahan, dan setelan keamanan.
import { tj, tjs } from './bahasa.js';
import { angka, h, ikon, lama, tombol, ukuran, waktu } from './dom.js';
import { alamatDB, barisSaklar, coba, en, imagePendek, kepala, kosong, kotakLog, menyala, pilahan, saklar, status } from './bagian.js';
import { barisInternet } from './domain.js';
import { bagianReplikasi } from './replikasi.js';
import { halamanPenyimpanan, lembarPindah, pilahPlugin, pilihLokasi } from './penyimpanan.js';
import { ambil, formulir, info, kabar, kenali, kerjakan, kolom, kolomSandi, kotakGalat, lembar, memuat, minta, pantau, pilih, radio, ruang, salin, segarkan, tanya } from './inti.js';

const catatan = (teks, aksi, jenis) => h('div.catatan' + (jenis ? '.' + jenis : ''), null, ikon(jenis || 'cek'), h('span', null, teks), aksi);
const mega = (n) => ukuran(n * 1048576);

// bukaPlugin membuka halaman plugin yang memakai login panel. Tabnya dibuka sebelum izinnya diminta, karena sesudah menunggu
// jawaban STB browser menganggapnya pop-up.
const bukaPlugin = (t, id, internet = info.dari_internet) => kerjakan(t, async () => {
  const tab = window.open('about:blank', '_blank');
  if (!tab) throw new Error(tj('Browser menahan tab barunya. Izinkan pop-up untuk panel ini, lalu coba lagi.'));
  tab.opener = null;
  try {
    const r = await minta('POST', `plugin/${id}/masuk`);
    if (internet && !r.host) throw new Error(tj('Halaman plugin ini belum punya alamat internet. Tekan Buka ke internet di bawah, lalu coba lagi.'));
    tab.location.replace((internet ? 'https://' + r.host : `http://${alamatDB()}:${r.port}`) + r.jalur);
  } catch (e) { tab.close(); throw e; }
});

// ---- bagian panel ----

// biayaBagian menyebut yang ditambahkan ke STB. Yang tidak menambah apa-apa tidak disebut.
export const biayaBagian = (m) => [m.disk_mb > 0 && (m.terpasang ? '' : '+') + mega(m.disk_mb) + tj(' penyimpanan'), m.ram_mb > 0 && tj`sekitar ${mega(m.ram_mb)} RAM`].filter(Boolean).join(', ');
export const kelompokBagian = [['utama', tj('Utama')], ['keamanan', tj('Keamanan dan kinerja')]];

const akibatMati = {
  aplikasi: tj('Halaman Aplikasi hilang dari menu. Berkas dan setelan aplikasinya tetap ada.'),
  database: tj('MariaDB berhenti, jadi program yang memakainya tidak bisa membuka datanya. Isi database tetap ada.'),
  container: tj('Halaman Container hilang dari menu dan Podman berhenti. Container dan datanya tetap ada.'),
  domain: tj('Halaman Domain hilang dari menu. Akun Cloudflare yang tersambung tetap diingat.'),
  terminal: tj('Halaman Terminal hilang dari menu, dan terminal yang sedang terbuka langsung ditutup.'),
  optimasi: tj('CPU, penyimpanan, dan RAM kembali memakai setelan bawaan Debian.'),
  firewall: tj('Semua port yang dipakai program di STB bisa dimasuki lagi dari jaringan.'),
  waf: tj('Permintaan ke alamat publik langsung diteruskan ke aplikasi tanpa disaring.'),
  pembaruan: tj('Tambalan keamanan Debian tidak lagi dipasang sendiri.'),
};
const akibatCopot = {
  database: tj('Isi semua database tetap ada di STB dan dipakai lagi saat MariaDB dinyalakan.'),
  container: tj('Container, image, dan datanya tetap ada di STB.'),
};
const sedang = new Set(); // bagian yang sedang dipasang atau dinyalakan
const dicopot = new Set();

export async function nyalakanBagian(id) {
  const t = await minta('POST', 'modul', { modul: id });
  id.forEach((x) => sedang.add(x));
  segarkan();
  try { await pantau(t); } finally { id.forEach((x) => sedang.delete(x)); await kenali(); }
}
async function gantiBagian(e, m) {
  const t = e.currentTarget;
  if (m.aktif && !(await tanya({ judul: tj`Matikan ${tjs(m.nama)}?`, isi: akibatMati[m.id] + tj(' Bisa dinyalakan lagi kapan saja.'), ya: tj('Matikan'), jenis: 'bahaya' }))) return;
  await kerjakan(t, async () => {
    if (!m.aktif) return nyalakanBagian([m.id]);
    const r = await minta('POST', `modul/${m.id}/matikan`);
    kabar('selesai', r.pesan);
    segarkan();
    await kenali();
  });
}

// copotBagian membuang paket Debian bagian yang sedang mati. Namanya tetap ada di daftar.
async function copotBagian(e, m) {
  const t = e.currentTarget;
  if (!(await tanya({ judul: tj`Copot ${tjs(m.nama)}?`, isi: tj`Paketnya dibuang dari STB, jadi penyimpanan lega sekitar ${mega(m.disk_mb)}. ${akibatCopot[m.id] || ''} Saat dinyalakan lagi, paketnya diunduh ulang.`, ya: tj('Copot'), jenis: 'bahaya' }))) return;
  await kerjakan(t, async () => {
    const tugas = await minta('POST', `modul/${m.id}/copot`);
    dicopot.add(m.id);
    segarkan();
    try { await pantau(tugas); } finally { dicopot.delete(m.id); segarkan(); }
  });
}
const sibukBagian = (m) => sedang.has(m.id) || dicopot.has(m.id);
// keadaanBagian menyebut apakah paketnya ada di STB, untuk bagian yang butuh paket Debian.
const keadaanBagian = (m) => (dicopot.has(m.id) ? status('sibuk', tj('Sedang dicopot')) : sedang.has(m.id) ? status('sibuk', tj('Sedang dinyalakan')) : m.aktif ? status('jalan', tj('Menyala'))
  : m.disk_mb > 0 && (m.terpasang ? status('berhenti', tj('Terpasang, sedang mati')) : status('mati', tj('Belum diunduh'))));

const plugin = {
  judul: tj('Plugin'), ikon: 'plugin', jeda: 15000,
  muat: async () => {
    const { modul: l } = await ambil('modul', 2000);
    if (info.modul && l.filter((m) => m.aktif).map((m) => m.id).join() !== info.modul.join()) kenali(); // diubah dari tempat lain
    return l;
  },
  tampil: (l) => [
    kepala(tj('Plugin'), null, tj('Nyalakan yang dipakai saja. Yang mati hilang dari menu dan tidak memakai RAM. Paketnya baru diunduh saat dinyalakan, dan bisa dicopot lagi supaya penyimpanan lega.')),
    pilahPlugin('plugin'),
    kelompokBagian.map(([k, judul], i) => h('section' + (i ? '.bagian' : ''), { kunci: k }, h(i ? 'div.judul' : 'div', null, h('h2', i ? null : { gaya: { 'margin-bottom': '.625rem' } }, judul)),
      h('ul.daftar.kotak.bagian-panel', null, l.filter((m) => m.kelompok === k).map((m) => h('li', { kunci: m.id }, h('div.utama-baris', null, h('span.nama', null, tjs(m.nama)), h('p.uraian', null, tjs(m.ket)),
        h('div.ket', null, keadaanBagian(m), m.aktif && m.rinci && h('span', null, tjs(m.rinci)), biayaBagian(m) && h('span', null, biayaBagian(m))),
        (m.atur || m.bisa_copot) && h('div.deret', null, m.atur && h('a.tombol.ringkas', { href: '#/plugin/' + m.id, 'aria-label': tj('Atur ') + tjs(m.nama) }, ikon('pengaturan'), tj('Atur')),
          m.bisa_copot && tombol(tj('Copot'), (e) => copotBagian(e, m), { ikon: 'hapus', jenis: 'ringkas', disabled: sibukBagian(m), 'aria-label': tj('Copot ') + tjs(m.nama) }))),
        h('div.kanan', null, saklar(m.aktif, tjs(m.nama), (e) => gantiBagian(e, m), { disabled: sibukBagian(m), 'aria-label': m.aktif ? tjs(m.nama) : m.terpasang ? tj('Nyalakan ') + tjs(m.nama) : tj('Unduh dan nyalakan ') + tjs(m.nama) }))))))),
  ],
  lembar: (kunci, tutup) => {
    const f = { firewall: lembarFirewall, waf: lembarWAF, pembaruan: lembarKeamanan }[kunci];
    if (f) return f(tutup);
    const L = lembar(tj('Plugin'), { tutup });
    L.isi(kotakGalat(tj('Bagian ini tidak punya setelan.')));
    return L;
  },
};

// ---- plugin ----

const namaKelompok = { cadangan: tj('Cadangan'), database: tj('Database'), pemantauan: tj('Pemantauan'), notifikasi: tj('Notifikasi'), situs: tj('Situs'), alat: tj('Alat') };
const kataPemicu = { masalah: tj('saat ada masalah baru'), cadangan: tj('setelah cadangan dibuat'), harian: tj('tiap hari'), jam: tj('tiap jam') };
const biayaPlugin = (x) => (x.jenis === 'halaman' && !x.ukuran_mb ? tj('sudah ada di panel, ') : tj`${x.terpasang ? '' : '+'}${mega(x.ukuran_mb)} penyimpanan, `) + (x.jenis === 'alat' ? tj('tidak memakai RAM saat diam') : x.jenis === 'halaman' ? tj('tanpa proses tambahan') : tj`sekitar ${mega(x.ram_mb)} RAM`);
// Plugin jenis halaman mengubah menu, jadi keterangan panel diambil lagi setelah pekerjaannya selesai.
const laluKenali = (x) => (x.halaman ? kenali : undefined);
const kataKeadaan = { siap: ['jalan', tj('Aktif')], jalan: ['jalan', tj('Jalan')], mati: ['mati', tj('Dimatikan')], hilang: ['gagal', tj('Container-nya tidak ada')], gagal: ['gagal', tj('Gagal')], berhenti: ['berhenti', tj('Berhenti')], dibuat: ['berhenti', tj('Belum dinyalakan')], jeda: ['berhenti', tj('Dijeda')] };
// versiProgram menyebut versi program di dalam plugin container: yang terpasang, atau semua yang bisa dipilih saat memasang.
const versiProgram = (x) => (x.terpasang ? x.versi_program : (x.pilihan_versi || []).map((v) => v.nama).join(', ')) || '';
const statusPlugin = (x) => (x.aktif && x.butuh.length ? status('awas', tj('Menunggu bagian yang mati')) : status(...(kataKeadaan[x.keadaan] || ['berhenti', x.keadaan])));

let cari = '';
function saring(akar) {
  const kata = cari.toLowerCase().split(/\s+/).filter(Boolean);
  let ada = 0;
  for (const s of akar.querySelectorAll('section[data-saring]')) {
    let n = 0;
    for (const li of s.querySelectorAll('li')) if (!(li.hidden = !kata.every((k) => li.dataset.cari.includes(k)))) n++;
    s.hidden = !n;
    ada += n;
  }
  const sepi = akar.querySelector('#tidak-cocok');
  if (sepi) sepi.hidden = ada > 0;
}

const barisPlugin = (x) => h('li', { kunci: x.id, 'data-cari': `${tjs(x.nama)} ${versiProgram(x)} ${tjs(x.ket)} ${namaKelompok[x.kelompok] || x.kelompok}`.toLowerCase() }, h('div.utama-baris', null, h('a.nama', { href: '#/katalog/' + x.id }, tjs(x.nama)), h('p.uraian', null, tjs(x.ket)),
  h('div.ket', null, x.terpasang && statusPlugin(x), versiProgram(x) && h('span', null, tj('Versi ') + versiProgram(x)), x.terpasang && [x.memori > 0 && h('span', null, ukuran(x.memori) + tj(' RAM')), x.aktif && x.terakhir && !x.terakhir.berhasil && status('gagal', tj('Terakhir gagal')), x.ada_pembaruan && status('awas', tj('Ada pembaruan')), x.versi_usang && status('awas', tj('Versi tidak diperbarui lagi'))], !x.terpasang && h('span', null, biayaPlugin(x)))),
  h('div.kanan', null, x.terpasang ? ikon('kanan') : h('span.tombol.ringkas', { 'aria-hidden': 'true' }, tj('Pasang'))));

const katalog = {
  judul: tj('Plugin'), induk: 'plugin', jeda: 15000,
  muat: () => ambil('plugin', 2000),
  tampil: ({ plugin: l, peringatan, kelompok }) => {
    const ada = l.filter((x) => x.terpasang), lain = l.filter((x) => !x.terpasang);
    const bagian = (k, judul, isi) => isi.length > 0 && h('section.bagian', { kunci: k, 'data-saring': '1' }, h('div.judul', null, h('h2', null, judul)), h('ul.daftar.kotak.bagian-panel', null, isi.map(barisPlugin)));
    return [
      kepala(tj('Plugin'), tombol(tj('Cek katalog'), (e) => kerjakan(e.currentTarget, async () => { const r = await minta('GET', 'plugin?segarkan=true'); segarkan(); if (!r.peringatan) kabar('selesai', tj('Katalog sudah yang terbaru')); }), { ikon: 'ulang' }), tj('Kemampuan tambahan. Yang tidak dipasang tidak ada di STB, dan yang dimatikan tidak menjalankan apa pun.')),
      pilahPlugin('katalog'),
      peringatan && h('p.antara', { kunci: 'peringatan', gaya: { 'margin-top': '0' } }, peringatan),
      l.length > 3 && h('div.cari', { kunci: 'cari' }, kolom({ type: 'search', nilai: cari, placeholder: tj('Cari plugin'), 'aria-label': tj('Cari plugin'), oninput: (e) => { cari = e.target.value; saring(e.target.closest('[data-isi]')); } })),
      l.length ? [bagian('terpasang', tj('Terpasang'), ada), kelompok.map((k) => bagian(k, namaKelompok[k] || k, lain.filter((x) => x.kelompok === k))), h('p.redup', { id: 'tidak-cocok', kunci: 'sepi', hidden: true }, tj('Tidak ada plugin yang cocok.'))]
        : h('div', { kunci: 'kosong' }, kosong(tj('Belum ada plugin di katalog'), tj('Katalog diambil dari internet saat halaman ini dibuka.'))),
    ];
  },
  pasca: saring,
  lembar: lembarPlugin,
};

// isianPlugin menyusun formulir dari daftar setelan. Isian yang bersyarat muncul dan hilang mengikuti isian lain.
function isianPlugin(daftar, nilai = {}, terisi = []) {
  const l = (daftar || []).map((s) => {
    const rahasia = s.jenis === 'sandi' || s.jenis === 'rahasia', ada = terisi.includes(s.nama), awal = nilai[s.nama] ?? s.bawaan ?? '';
    const sifat = { name: s.nama, placeholder: ada ? tj('sudah diisi, kosongkan kalau tidak diubah') : s.contoh, 'aria-required': s.wajib && !ada && 'true' };
    if (s.jenis === 'saklar') {
      const el = barisSaklar(tjs(s.judul), tjs(s.ket), awal === 'ya'), k = el.querySelector('.saklar');
      return { s, el, baca: () => (menyala(k) ? 'ya' : 'tidak') };
    }
    let k;
    if (s.jenis === 'pilihan') k = pilih({ ...sifat, placeholder: null }, [...(s.pilihan.includes(awal) ? [] : [['', tj('Pilih dulu')]]), ...s.pilihan.map((v) => [v, tjs(v)])], awal);
    else if (s.jenis === 'rahasia') k = h('textarea', { ...sifat, rows: 4, autocomplete: 'off', autocapitalize: 'none', spellcheck: 'false' });
    else if (s.jenis === 'sandi') k = kolomSandi({ ...sifat, autocomplete: 'off' });
    else k = kolom({ ...sifat, nilai: awal, inputmode: s.jenis === 'angka' && 'numeric' });
    const el = ruang([tjs(s.judul), s.wajib && h('span.wajib', null, tj(' (wajib)'))], k, tjs(s.ket)), salah = h('p.bantu.awas', { hidden: true, role: 'status' });
    el.append(salah);
    // Hanya petunjuk. Yang memutuskan tetap server.
    k.addEventListener('change', () => { const x = cekIsian(s, k.value.trim()); salah.hidden = !x; salah.textContent = x; });
    return { s, el, baca: () => k.value.trim(), kosongkan: rahasia };
  });
  const tampak = ({ s }) => { const i = (s.untuk || '').indexOf('='); return i < 0 || l.find((x) => x.s.nama === s.untuk.slice(0, i))?.baca() === s.untuk.slice(i + 1); };
  const susun = () => l.forEach((x) => { x.el.hidden = !tampak(x); });
  const el = h('div.isian', { onchange: susun, oninput: susun }, l.map((x) => x.el));
  susun();
  return { el, nilai: () => Object.fromEntries(l.filter((x) => tampak(x) && !(x.kosongkan && !x.baca())).map((x) => [x.s.nama, x.baca()])) };
}
function cekIsian(s, v) {
  if (!v) return '';
  if (s.jenis === 'angka' && (!/^-?\d+$/.test(v) || v < (s.min || 0) || (s.maks && v > s.maks))) return s.maks ? tj`Isi angka ${s.min || 0} sampai ${s.maks}.` : tj`Isi angka, paling kecil ${s.min || 0}.`;
  try {
    if (s.pola && !new RegExp(`^(?:${s.pola})$`, 'u').test(v)) return tj('Bentuknya sepertinya belum benar.') + (s.contoh ? tj` Contoh: ${s.contoh}` : '');
  } catch { /* pola yang tidak dikenal browser diperiksa server saja */ }
  return '';
}

const tautanSitus = (x) => x.situs && [h('dt', null, tj('Situs')), h('dd', null, h('a', { href: x.situs, target: '_blank', rel: 'noopener' }, x.situs.replace(/^https:\/\/|\/$/g, '')))];
const kapanJalan = (x) => x.pemicu?.length > 0 && [h('dt', null, tj('Jalan sendiri')), h('dd', null, x.pemicu.map((p) => kataPemicu[p] || p).join(', '))];

function lembarPlugin(id, tutup) {
  let kotor = false, setelan;
  const L = lembar(tj('Plugin'), { tutup, keras: true, jaga: () => kotor && tj('Isian yang belum disimpan akan hilang.') });
  const tandai = (el) => { for (const k of ['input', 'change']) el.addEventListener(k, () => { kotor = true; }); return el; };
  const gambar = async () => {
    try {
      const x = (await ambil('plugin', 1000)).plugin.find((y) => y.id === id);
      if (!x) throw new Error(tj('Plugin ini tidak ada di katalog.'));
      const isi = x.terpasang ? await terpasang(x) : await baru(x);
      if (!L.hidup) return;
      L.judul(x.terpasang && x.versi_program ? `${tjs(x.nama)} ${x.versi_program}` : tjs(x.nama));
      L.isi(isi.flat(3));
    } catch (e) {
      if (L.hidup && e.status !== 401) L.isi(kotakGalat(e.message, gambar));
    }
  };
  // kerja menunggu tugasnya selesai, lalu menggambar ulang isi lembar.
  const kerja = (t, f, x) => kerjakan(t, async () => { await pantau(await f(), x && laluKenali(x)); if (L.hidup) await gambar(); });

  // Bagian panel yang dibutuhkan ditawarkan di sini, supaya tidak perlu pindah halaman.
  const kurang = async (x) => {
    if (x.butuh_panel) return catatan(tj`Butuh AzzuraPanel ${x.butuh_panel} atau lebih baru. Yang terpasang ${info.versi}.`, tombolPanel(), 'awas');
    if (!x.butuh.length) return null;
    const l = (await ambil('modul', 5000)).modul.filter((m) => x.butuh.includes(m.id)), nama = l.map((m) => tjs(m.nama)).join(tj(' dan ')), biaya = l.map(biayaBagian).filter(Boolean).join('; ');
    return catatan(tj`${nama} harus dinyalakan dulu` + (biaya ? ` (${biaya}).` : '.'), tombol(tj('Nyalakan'), (e) => kerjakan(e.currentTarget, async () => { await nyalakanBagian(x.butuh); if (L.hidup) await gambar(); }), { jenis: 'ringkas utama', 'aria-label': tj('Nyalakan ') + nama }), 'awas');
  };

  const baru = async (x) => {
    const [halangan, lokasi] = await Promise.all([kurang(x), x.berdata && pilihLokasi()]), f = isianPlugin(x.setelan), l = x.pilihan_versi || [], image = h('dd', null, imagePendek(x.image || '')), ketVersi = h('span');
    // Versi program hanya ditanyakan kalau katalognya memberi lebih dari satu. Yang pertama adalah yang disarankan.
    const versi = l.length > 1 && pilih({ name: 'versi_program' }, l.map((v, i) => [v.nama, i ? v.nama : v.nama + tj(' (disarankan)')]), l[0].nama);
    const terpilih = () => { const v = l.find((y) => y.nama === versi.value); image.textContent = imagePendek(v.image); ketVersi.textContent = v.ket ? tjs(v.ket) + '. ' : ''; };
    if (versi) { versi.addEventListener('change', terpilih); terpilih(); }
    return [
      h('p', null, tjs(x.ket)),
      h('dl.rinci', { gaya: { margin: '1rem 0' } }, h('dt', null, tj('Kebutuhan')), h('dd', null, biayaPlugin(x), x.jenis === 'alat' && x.ram_mb > 0 && tj`, sekitar ${mega(x.ram_mb)} selama bekerja`), l.length === 1 && [h('dt', null, tj('Versi')), h('dd', null, l[0].nama)], h('dt', null, l.length ? tj('Versi plugin') : tj('Versi')), h('dd', null, x.versi), x.image && [h('dt', null, tj('Image')), image], kapanJalan(x), tautanSitus(x)),
      halangan || tandai(formulir([versi && ruang(tj('Versi'), versi, [ketVersi, tj('Setelah dipasang, versinya tidak bisa diganti tanpa menghapus plugin ini beserta datanya.')]), f.el.childElementCount > 0 && f.el, lokasi && lokasi.el], async () => {
        const t = await minta('POST', 'plugin/' + id, { setelan: f.nilai(), ...(versi && { versi_program: versi.value }), ...(lokasi && lokasi.nilai() && { lokasi: lokasi.nilai() }) });
        kotor = false;
        pantau(t, laluKenali(x));
        L.tutup();
      }, tj('Pasang'), { kaki: L.kaki })),
    ];
  };

  const terpasang = async (x) => {
    const [r, halangan, alamat] = await Promise.all([minta('GET', 'plugin/' + id), kurang(x), x.masuk && x.aktif && x.port > 0 ? coba(ambil('alamat', 3000)) : { gagal: true }]), t = x.terakhir;
    const publik = alamat.gagal ? [] : [...alamat.alamat, alamat.cepat?.alamat].filter((a) => a?.host && a.tujuan === 'port' && a.port === x.port);
    if (!kotor) {
      const f = isianPlugin(x.setelan, r.nilai, r.terisi);
      setelan = x.setelan?.length > 0 && tandai(formulir(f.el, async () => {
        const tugas = await minta('PUT', `plugin/${id}/setelan`, { setelan: f.nilai() });
        kotor = false;
        await pantau(tugas);
        if (L.hidup) await gambar();
      }, tj('Simpan setelan')));
    }
    const pemicu = (p) => (p.startsWith('tombol ') ? tj`tombol ${tjs(x.tombol?.find((b) => 'tombol ' + b.id === p)?.judul) || p.slice(7)}` : kataPemicu[p] || p);
    const cara = h('div.kunci-nilai'), isiCara = (l) => cara.replaceChildren(...l.map((i) => h('div', null, h('span.label', null, tjs(i.judul)), salin(tjs(i.isi), tj('Salin ') + tjs(i.judul)))));
    isiCara(r.info);
    const imageBaru = (x.pilihan_versi || []).find((v) => v.nama === x.versi_program)?.image;
    return [
      h('p.redup', null, tjs(x.ket)),
      x.aktif && halangan && h('div', { gaya: { 'margin-top': '1rem' } }, halangan),
      x.versi_usang && h('div', { gaya: { 'margin-top': '1rem' } }, catatan(tj`${x.versi_program ? tj('Versi ') + x.versi_program : tj('Versi yang terpasang')} sudah tidak ada di katalog, jadi tidak diperbarui lagi. Untuk pindah versi: cadangkan datanya, hapus plugin ini beserta datanya, lalu pasang lagi.`, null, 'awas')),
      x.menyusul && h('div', { gaya: { 'margin-top': '1rem' } }, catatan(tj`Versi ${x.menyusul.versi} plugin ini ikut di AzzuraPanel ${x.menyusul.panel}. Yang terpasang panel ${info.versi}.`, tombolPanel())),
      x.ada_pembaruan && h('div', { gaya: { 'margin-top': '1rem' } }, catatan(imageBaru && imageBaru !== x.image ? tj`Pembaruan sudah tersedia: ${imagePendek(imageBaru)}.` : tj`Versi ${x.versi} sudah tersedia.`, tombol(tj('Perbarui'), (e) => kerja(e.currentTarget, () => minta('POST', 'plugin/' + id, { setelan: {} }), x), { jenis: 'ringkas utama', ikon: 'unduh' }))),
      h('div', { gaya: { 'margin-top': '.875rem' } }, barisSaklar(tj('Aktif'), x.jenis === 'alat' ? tj('Selama dimatikan, plugin ini tidak pernah dijalankan. Setelannya tetap ada.') : x.jenis === 'halaman' ? tj('Selama dimatikan, halamannya hilang dari menu dan operasinya hilang dari API dan MCP.') : x.jenis === 'layar' ? tj('Selama dimatikan, layar HDMI kembali menampilkan tulisan login dan browsernya tidak memakai RAM.') : tj('Selama dimatikan, container-nya tidak ada dan tidak memakai RAM. Datanya tetap ada.'), x.aktif, (e) => kerja(e.currentTarget, () => minta('PUT', `plugin/${id}/aktif`, { aktif: !x.aktif }), x))),
      h('div.deret', { gaya: { 'margin-top': '.875rem' } }, x.masuk && x.aktif && x.port > 0 && tombol(tj('Buka'), (e) => bukaPlugin(e.currentTarget, id), { ikon: 'luar', jenis: 'utama' }), x.masuk && x.aktif && !info.dari_internet && publik.length > 0 && tombol(tj('Buka lewat internet'), (e) => bukaPlugin(e.currentTarget, id, true), { ikon: 'luar' }), x.buka && !x.masuk && x.aktif && x.port > 0 && h('a.tombol.utama', { href: `http://${alamatDB()}:${x.port}`, target: '_blank', rel: 'noopener' }, ikon('luar'), tj('Buka')),
        x.halaman && x.aktif && !x.butuh.length && h('a.tombol.utama', { href: '#/' + x.halaman }, tj('Buka')),
        (x.tombol || []).map((b) => tombol(tjs(b.judul), (e) => kerja(e.currentTarget, () => minta('POST', `plugin/${id}/jalankan`, { tombol: b.id })), { ikon: 'mulai', disabled: !x.aktif, title: tjs(b.ket) })),
        x.jenis === 'layar' && !x.aktif && x.mesin_terpasang && tombol(tj('Copot browser'), (e) => copotBrowser(e, x, kerja), { ikon: 'hapus', title: tj('Membuang paket browsernya dari STB. Pluginnya tetap terpasang.') }),
        x.berdata && tombol(tj('Pindahkan data'), () => lembarPindah(tjs(x.nama), 'plugin/' + id, x.lokasi, () => { if (L.hidup) gambar(); }), { ikon: 'pindah' }),
        x.jenis !== 'halaman' && tombol(tj('Catatan'), () => catatanPlugin(x), { ikon: 'log' }), tombol(tj('Hapus'), (e) => hapusPlugin(e, x, r, L, () => { kotor = false; }), { ikon: 'hapus', jenis: 'hapus' })),
      h('dl.rinci', null, h('dt', null, tj('Keadaan')), h('dd', null, statusPlugin(x), x.memori > 0 && h('div.kecil.redup', null, ukuran(x.memori) + tj(' RAM'))),
        t && [h('dt', null, tj('Terakhir')), h('dd', null, status(t.berhasil ? 'jalan' : 'gagal', t.berhasil ? tj('Berhasil') : tj('Gagal')), ' ', waktu(t.waktu), t.pemicu && ', ' + pemicu(t.pemicu), t.pesan && h('div.kecil.redup', null, tjs(t.pesan)))],
        kapanJalan(x), x.versi_program && [h('dt', null, tj('Versi')), h('dd', null, x.versi_program, x.pilihan_versi?.length > 1 && h('div.kecil.redup', null, tj('Versi lain hanya bisa dipilih saat memasang.')))], h('dt', null, x.versi_program ? tj('Versi plugin') : tj('Versi')), h('dd', null, x.versi_terpasang), h('dt', null, tj('Kebutuhan')), h('dd', null, biayaPlugin(x), x.jenis === 'layar' && !x.mesin_terpasang && h('div.kecil.redup', null, tj('Browsernya sedang dicopot. Diunduh lagi saat plugin ini diaktifkan.'))),
        x.port > 0 && [h('dt', null, tj('Port')), h('dd', null, x.port)], barisInternet(alamat, 'port', id, x.port), x.berdata && [h('dt', null, tj('Tempat data')), h('dd', null, x.lokasi || tj('Penyimpanan STB'))], r.db && [h('dt', null, tj('Database')), h('dd', null, r.db)], x.image && [h('dt', null, tj('Image')), h('dd', null, imagePendek(x.image))], tautanSitus(x)),
      r.info.length > 0 && h('section.bagian', null, h('div.judul', null, h('h3', null, tj('Cara memakai')), r.info.some((i) => i.isi.includes('••••')) && tombol(tj('Lihat sandi'), (e) => { const b = e.currentTarget; return kerjakan(b, async () => { isiCara((await minta('GET', `plugin/${id}/rahasia`)).info); b.remove(); }); }, { ikon: 'mata', jenis: 'ringkas' })), cara),
      x.replikasi && x.aktif && bagianReplikasi(x, () => L.hidup),
      setelan && h('section.bagian', null, h('div.judul', null, h('h3', null, tj('Setelan'))), setelan),
    ];
  };
  L.isi(memuat());
  gambar();
  return L;
}

function catatanPlugin(x) {
  const L = lembar(tj('Catatan ') + tjs(x.nama));
  L.hidupkan(async () => h('section.bagian', { gaya: { 'margin-top': '0' } }, kotakLog((await minta('GET', `plugin/${x.id}/log?baris=300`)).log, tj('Catatan ') + tjs(x.nama))), 5000);
}
// copotBrowser membuang paket browser plugin layar yang sedang dimatikan. Plugin dan setelannya tetap ada.
async function copotBrowser(e, x, kerja) {
  const t = e.currentTarget;
  if (!(await tanya({ judul: tj('Copot browsernya?'), isi: tj`Paket browser untuk layar HDMI dibuang dari STB, jadi penyimpanan lega sekitar ${mega(x.ukuran_mb)}. ${tjs(x.nama)} dan setelannya tetap ada. Saat diaktifkan lagi, paketnya diunduh ulang.`, ya: tj('Copot'), jenis: 'bahaya' }))) return;
  await kerja(t, () => minta('POST', 'modul/desktop/copot'));
}
async function hapusPlugin(e, x, r, L, lepas) {
  const t = e.currentTarget, data = radio('data', tj('Datanya'), [['simpan', tj('Simpan datanya'), tj('Masih bisa dipakai lagi kalau plugin ini dipasang ulang.')], ['hapus', tj('Hapus datanya juga'), r.db ? tj`Folder data dan database ${r.db} dihapus. Database-nya dicadangkan dulu.` : tj('Folder datanya dihapus untuk selamanya.')]], 'simpan');
  if (!(await tanya({ judul: tj`Hapus ${tjs(x.nama)}?`, isi: tj('Plugin berhenti dan dihapus dari STB, termasuk setelannya.') + (x.jenis === 'layar' ? tj(' Paket browsernya ikut dicopot.') : ''), ya: tj('Hapus plugin'), jenis: 'bahaya', tambahan: data }))) return;
  await kerjakan(t, async () => {
    const tugas = await minta('DELETE', `plugin/${en(x.id)}?hapus_data=${data.querySelector(':checked').value === 'hapus'}`);
    lepas();
    L.tutup();
    pantau(tugas, laluKenali(x));
  });
}

// ---- firewall ----

const kataAsal = { panel: tj('panel ini'), ssh: 'SSH', aplikasi: tj('aplikasi'), database: tj('database'), container: tj('container'), plugin: tj('plugin'), tambahan: tj('ditambah sendiri') };
const belumAktif = (d, teks) => !d.aktif && catatan(teks, null, 'awas');
// lembarSetelan membuka lembar yang isinya satu formulir. susun mengembalikan isi dan fungsi yang membuat kirimannya.
function lembarSetelan(judul, alamat, tutup, susun) {
  let kotor = false;
  const L = lembar(judul, { tutup, keras: true, jaga: () => kotor && tj('Perubahan di sini belum disimpan.') });
  const gambar = async () => {
    try {
      const d = await minta('GET', alamat);
      if (!L.hidup) return;
      const { isi, kirim } = susun(d), f = formulir(isi, async (x) => {
        const r = await minta('PUT', alamat, kirim(x));
        kotor = false;
        kabar('selesai', r.pesan || tj('Setelan disimpan'));
        segarkan();
        await gambar();
      }, tj('Simpan'), { kaki: L.kaki });
      for (const k of ['input', 'change']) f.addEventListener(k, () => { kotor = true; });
      L.isi(f);
    } catch (e) {
      if (L.hidup && e.status !== 401) L.isi(kotakGalat(e.message, gambar));
    }
  };
  L.isi(memuat());
  gambar();
  return L;
}

const lembarFirewall = (tutup) => lembarSetelan(tj('Firewall'), 'firewall', tutup, (d) => {
  const baris = h('div'), otomatis = barisSaklar(tj('Buka port aplikasi dan database sendiri'), tj('Port yang dipakai aplikasi dan database ikut terbuka dan tertutup mengikuti programnya. Port container selalu mengikuti pilihan di atas.'), d.otomatis), ssh = barisSaklar(tj('Tahan penebak sandi SSH'), tj('Alamat dari internet yang berkali-kali mencoba masuk lewat SSH diblokir sementara.'), d.jaga_ssh);
  const tambah = (x = {}) => {
    const el = h('div.baris-port', null, kolom({ nilai: x.port, inputmode: 'numeric', maxlength: 5, placeholder: tj('Port'), 'aria-label': tj('Nomor port') }), pilih({ 'aria-label': tj('Jenis port') }, [['tcp', 'TCP'], ['udp', 'UDP']], x.proto || 'tcp'), kolom({ nilai: x.ket, maxlength: 60, placeholder: tj('Untuk apa'), 'aria-label': tj('Keterangan'), autocapitalize: 'sentences' }),
      h('button.bulat', { type: 'button', 'aria-label': tj('Hapus baris'), onclick: () => { baris.dispatchEvent(new Event('change', { bubbles: true })); el.remove(); } }, ikon('tutup')));
    baris.append(el);
    return el;
  };
  (d.tambahan || []).forEach(tambah);
  const buka = (e, x) => {
    e.currentTarget.disabled = true;
    e.currentTarget.replaceChildren(tj('Ditambahkan'));
    tambah({ ...x, ket: x.program }).scrollIntoView({ block: 'center' });
    baris.dispatchEvent(new Event('change', { bubbles: true }));
  };
  const nomor = (x) => h('span.nama', null, `${x.port}/${x.proto}`), daftar = (judul, bantu, l, kanan, sepi) => h('div.ruang', null, h('span.label', null, judul), h('p.bantu', null, l.length ? bantu : sepi), l.length > 0 && h('ul.daftar.kotak', null, l.map((x) => h('li', null, h('div.utama-baris', null, nomor(x), h('div.ket', null, x.ket || x.program || tj('program tidak dikenal'))), kanan(x)))));
  return {
    isi: [
      belumAktif(d, tj('Firewall sedang mati. Setelan ini mulai berlaku saat dinyalakan.')),
      radio('sumber', tj('Siapa yang boleh masuk?'), [['rumah', tj('Perangkat di jaringan rumah'), tj('Paling aman. Alamat publik lewat Cloudflare tetap bisa dibuka dari mana saja.')], ['semua', tj('Siapa saja'), tj('Port yang terbuka juga bisa dimasuki dari internet kalau router meneruskannya ke STB ini.')]], d.sumber),
      otomatis, ssh,
      daftar(d.aktif ? tj('Port yang terbuka') : tj('Port yang akan terbuka'), tj('Selain ini, semua port tertutup.'), d.terbuka || [], (x) => h('div.ukur', null, kataAsal[x.asal] || x.asal), tj('Tidak ada.')),
      daftar(d.aktif ? tj('Dipakai program, tetapi tertutup') : tj('Dipakai program, tetapi akan tertutup'), tj('Buka hanya kalau programnya memang dipakai dari perangkat lain.'), d.lain || [], (x) => h('div.kanan', null, tombol(tj('Buka'), (e) => buka(e, x), { jenis: 'ringkas', 'aria-label': tj`Buka port ${x.port}/${x.proto}` })), tj('Semua port yang dipakai program sudah terbuka.')),
      h('fieldset.ruang', null, h('legend', null, tj('Port tambahan')), baris, h('div', null, tombol(tj('Tambah port'), () => tambah().querySelector('input').focus(), { ikon: 'tambah', jenis: 'ringkas' })), h('p.bantu', null, tj('Dibuka terus, walau programnya sedang tidak jalan.'))),
    ],
    kirim: (f) => ({ sumber: f.get('sumber'), otomatis: menyala(otomatis.querySelector('.saklar')), jaga_ssh: menyala(ssh.querySelector('.saklar')),
      tambahan: [...baris.children].map((el) => { const [p, j, k] = el.querySelectorAll('input, select'); return [p.value.trim(), j.value, k.value.trim()]; }).filter(([p, , k]) => p || k).map(([p, j, k]) => `${p}/${j} ${k}`.trim()) }),
  };
});

// ---- WAF ----

const lembarWAF = (tutup) => lembarSetelan('WAF', 'waf', tutup, (d) => {
  const batas = kolom({ name: 'batas', nilai: d.batas, inputmode: 'numeric', maxlength: 6 }), alamat = d.alamat || [], n = d.hitung || {};
  const jaga = alamat.map((a) => [a.host, barisSaklar(a.host, null, a.dilindungi)]);
  const angkanya = (judul, v) => h('div.meter', null, h('dt', null, judul), h('dd.nilai', null, angka(v)));
  return {
    isi: [
      belumAktif(d, tj('WAF sedang mati. Setelan ini mulai berlaku saat dinyalakan.')),
      h('div', null, h('dl.meter-kisi.kotak.hitungan', null, angkanya(tj('Diperiksa'), n.diperiksa), angkanya(d.mode === 'pantau' ? tj('Mencurigakan') : tj('Ditolak'), n.diblokir)), n.sejak && h('p.kecil.redup', { gaya: { 'margin-top': '.375rem' } }, tj('Dihitung sejak '), waktu(n.sejak))),
      radio('mode', tj('Permintaan yang mencurigakan'), [['blokir', tj('Tolak'), tj('Tidak pernah sampai ke aplikasi.')], ['pantau', tj('Catat saja'), tj('Tetap diteruskan. Untuk melihat dulu apakah ada yang salah dikenali.')]], d.mode),
      ruang(tj('Batas permintaan per menit'), batas, tj('Dari satu alamat IP. Satu halaman web bisa berisi puluhan permintaan, jadi jangan terlalu kecil.')),
      h('fieldset.ruang', null, h('legend', null, tj('Alamat yang dilindungi')), jaga.length ? jaga.map(([, el]) => el) : h('p.bantu', null, tj('Belum ada alamat publik. Yang dibuat di halaman Domain muncul di sini.'))),
      h('p.bantu.redup.kecil', null, tj('Yang diperiksa adalah alamat dan tajuk permintaan, bukan isi berkas atau formulir yang dikirim. Aplikasi tetap perlu diperbarui dan memakai sandi yang kuat.')),
      h('div.ruang', null, h('span.label', null, tj('Terakhir ') + (d.mode === 'pantau' ? tj('dicatat') : tj('ditolak'))), (d.terakhir || []).length ? h('ul.daftar.kotak', null, d.terakhir.map((x) => h('li', null, h('div.utama-baris', null, h('code', null, x.host + potongJalur(x.jalur)), h('div.ket', null, h('span', null, x.aturan), h('span', null, tj('dari ') + x.ip), x.tindakan && h('span', null, x.tindakan))), h('div.ukur', null, waktu(x.waktu))))) : h('p.bantu', null, tj('Belum ada.'))),
    ],
    kirim: (f) => ({ mode: f.get('mode'), batas: Number(batas.value) || 0, kecuali: [...(d.kecuali || []).filter((x) => !alamat.some((a) => a.host === x)), ...jaga.filter(([, el]) => !menyala(el.querySelector('.saklar'))).map(([host]) => host)] }),
  };
});
const potongJalur = (s = '') => (s.length > 90 ? s.slice(0, 90) + '…' : s);

// ---- pembaruan keamanan ----

function lembarKeamanan(tutup) {
  const L = lembar(tj('Pembaruan keamanan'), { tutup });
  L.kaki(tombol(tj('Jalankan sekarang'), (e) => kerjakan(e.currentTarget, async () => { const r = await minta('POST', 'keamanan/jalankan'); kabar('selesai', r.pesan); L.segarkan(); }), { ikon: 'mulai', jenis: 'utama' }));
  L.hidupkan(async () => {
    const d = await minta('GET', 'keamanan'), t = d.terakhir, lalu = (d.riwayat || []).filter((x) => x.waktu !== t?.waktu);
    return h('div.isian', null,
      belumAktif(d, tj('Bagian ini sedang mati, jadi tambalan tidak dipasang sendiri. Masih bisa dijalankan sekali dari sini.')),
      t?.ulang_stb && catatan(tj('STB perlu dinyalakan ulang supaya semua tambalan dipakai.'), h('a.tombol.ringkas', { href: '#/pengaturan/sistem' }, tj('Buka Pengaturan')), 'awas'),
      h('dl.rinci', { gaya: { 'margin-top': '0' } }, d.jadwal && [h('dt', null, tj('Jadwal')), h('dd', null, d.jadwal)], h('dt', null, tj('Terakhir')), h('dd', null, t ? [status(t.berhasil ? 'jalan' : 'gagal', t.berhasil ? tj('Berhasil') : tj('Gagal')), ' ', waktu(t.waktu), t.lama_detik > 0 && tj`, selama ${t.lama_detik < 60 ? angka(t.lama_detik) + tj(' detik') : lama(t.lama_detik)}`, h('div.kecil.redup', null, tjs(t.pesan))] : tj('belum pernah')),
        t?.dimulai_ulang?.length > 0 && [h('dt', null, tj('Dimulai ulang')), h('dd', null, t.dimulai_ulang.map((u) => u.replace(/\.service$/, '')).join(', '))]),
      t?.gagal?.length > 0 && h('div.ruang', null, h('span.label', null, tj('Tidak berhasil dipasang')), h('ul.daftar.kotak', null, t.gagal.map((p) => h('li', null, h('div.utama-baris', null, h('span.nama', null, p.nama), h('div.ket', null, tjs(p.sebab))))))),
      t?.paket?.length > 0 && h('div.ruang', null, h('span.label', null, tj`${t.paket.length} paket diperbarui`), h('ul.daftar.kotak', null, t.paket.map((p) => h('li', null, h('div.utama-baris', null, h('span.nama', null, p.nama), h('div.ket', null, h('span', null, `${p.dari} → ${p.ke}`))))))),
      lalu.length > 0 && h('div.ruang', null, h('span.label', null, tj('Sebelumnya')), h('ul.daftar.kotak', null, lalu.map((x) => h('li', { kunci: x.waktu }, h('div.utama-baris', null, x.berhasil ? h('span', null, tjs(x.pesan)) : [status('gagal', tj('Gagal')), h('div.ket', null, tjs(x.pesan))]), h('div.ukur', null, waktu(x.waktu)))))));
  }, 10000);
  return L;
}

// ---- pembaruan panel ----

const jeda = (ms) => new Promise((ok) => setTimeout(ok, ms));

// logRilis menampilkan perubahan menuju v.log_versi. Kalau GitHub tidak memberinya, cukup tautan ke halaman rilis.
const logRilis = (v, judul) => {
  const tautan = h('a', { href: v.halaman, target: '_blank', rel: 'noopener' }, tj('halaman rilis di GitHub'));
  if (!v.log?.length) return v.ada && h('p.kecil.redup', null, tj('Daftar perubahannya ada di '), tautan, '.');
  return h('div.ruang', null, h('span.label', null, judul),
    h('ul.daftar.kotak.log-rilis', { tabindex: '0', 'aria-label': judul }, v.log.map((x) => h('li', null, h('div.utama-baris', null, h('span', null, tjs(x.isi))), h('div.ukur', null, waktu(x.waktu))))),
    v.log_sisa && h('p.kecil.redup', null, tj('Perubahan yang lebih lama ada di '), tautan, '.'));
};

// pasangVersi meminta pembaruan, lalu menunggu panel mati dan menyala lagi sambil melapor di el.
// Alamat /sehat ditanya langsung, supaya tidak muncul pesan sambungan putus.
async function pasangVersi(v, el, ulang) {
  const r = await minta('POST', 'panel/perbarui');
  if (info.demo) return void kabar('selesai', r.pesan);
  const ket = h('p', { role: 'status' }, tj('Mengunduh dan memasang versi baru. Halaman ini dimuat ulang sendiri kalau sudah selesai.'));
  el.replaceChildren(h('div.kemajuan', null, ikon('ulang'), ket));
  for (let mati = false, i = 0; i < 150 && el.isConnected; i++) {
    await jeda(2000);
    const ok = await fetch('/sehat', { cache: 'no-store' }).then((x) => x.ok, () => false);
    if (!ok) { mati = true; ket.textContent = tj('Panel sedang dimulai ulang.'); continue; }
    const kini = await fetch('/api/v1/panel/versi', { cache: 'no-store' }).then((x) => (x.ok ? x.json() : {}), () => ({}));
    if (!el.isConnected) return;
    if (mati || (kini.versi && kini.versi !== v.versi)) return location.reload();
    if (kini.terakhir && !kini.terakhir.berhasil && kini.terakhir.waktu !== v.terakhir?.waktu) { await ulang?.(); throw new Error(tjs(kini.terakhir.pesan)); }
  }
  if (el.isConnected) el.replaceChildren(kotakGalat(tj('Panel belum selesai diperbarui. Muat ulang halaman ini beberapa saat lagi.'), () => location.reload()));
}
const akibatPasang = tj('Panel tidak bisa dibuka sekitar 10 detik. Aplikasi, database, dan alamat publik tetap berjalan.');

// kartuVersi mengurus dirinya sendiri, karena halaman Pengaturan tidak digambar ulang.
export function kartuVersi() {
  const el = h('div.kotak.isi-kotak.isian', null, memuat());
  const gambar = async (cek) => {
    let v;
    try { v = await minta('GET', 'panel/versi' + (cek ? '?cek=true' : '')); } catch (e) { return void el.replaceChildren(kotakGalat(e.message, () => gambar())); }
    const t = v.terakhir;
    el.replaceChildren(...[
      h('div', null, h('strong', null, v.ada ? tj`Versi ${v.terbaru} sudah tersedia` : tj`AzzuraPanel ${v.versi}`), h('p.redup', null, v.ada ? tj`Yang terpasang ${v.versi}.` : v.terbaru ? tj('Ini versi terbaru.') : tj('Belum pernah dicek.'), new Date(v.dicek || 0).getFullYear() > 2000 && [tj(' Dicek '), waktu(v.dicek), '.']),
        t && h('p.kecil.redup', null, tj('Pembaruan terakhir '), waktu(t.waktu), ': ', t.berhasil ? tj`dari ${t.dari} ke ${t.ke}.` : tj`gagal. ${tjs(t.pesan)}`)),
      v.galat && catatan(tjs(v.galat), null, 'awas'),
      logRilis(v, v.ada ? tj`Yang baru di versi ${v.log_versi}` : tj('Yang berubah di versi ini')),
      barisSaklar(tj('Perbarui sendiri'), tj('Versi baru dicek sekali sehari dan langsung dipasang. Aplikasi dan database tidak ikut berhenti.'), v.otomatis, (e) => kerjakan(e.currentTarget, async () => { await minta('PUT', 'panel/perbarui', { otomatis: !v.otomatis }); await gambar(); })),
      h('div.deret', null, v.ada && tombol(tj('Perbarui sekarang'), (e) => kerjakan(e.currentTarget, () => pasang(v)), { ikon: 'unduh', jenis: 'utama' }), tombol(tj('Cek sekarang'), (e) => kerjakan(e.currentTarget, () => gambar(true)), { ikon: 'ulang' })),
    ].filter(Boolean));
  };
  const pasang = async (v) => {
    if (await tanya({ judul: tj`Perbarui ke versi ${v.terbaru}?`, isi: akibatPasang, ya: tj('Perbarui') })) await pasangVersi(v, el, gambar);
  };
  gambar();
  return el;
}

// tombolPanel memperbarui panel langsung dari halaman Plugin, untuk plugin yang versi barunya ikut di dalam panel.
const tombolPanel = () => tombol(tj('Perbarui panel'), (e) => kerjakan(e.currentTarget, async () => {
  const v = await minta('GET', 'panel/versi?cek=true');
  if (!v.ada) return void kabar('selesai', tj`AzzuraPanel ${v.versi} sudah yang terbaru`, v.galat || tj('Belum ada rilis yang lebih baru.'));
  if (!await tanya({ judul: tj`Perbarui panel ke versi ${v.terbaru}?`, isi: akibatPasang, tambahan: logRilis(v, tj('Yang baru')), ya: tj('Perbarui') })) return;
  const L = lembar(tj`Memperbarui ke versi ${v.terbaru}`, { keras: true });
  await pasangVersi(v, L.badan).finally(() => info.demo && L.tutup());
}), { jenis: 'ringkas utama', ikon: 'unduh' });

// Yang sudah ditunjukkan diingat per browser. Kalau penyimpanannya tidak ada, cukup sampai halaman ditutup.
const sementara = new Map();
const ingat = (k) => { try { return localStorage.getItem(k) || ''; } catch { return sementara.get(k) || ''; } };
const tandai = (k, v) => { try { localStorage.setItem(k, v); } catch { sementara.set(k, v); } };
let menawarkan = false;

// tawarkanPembaruan dipanggil sekali sesudah masuk: jendela berisi versi baru dan log perubahannya, sekali untuk tiap
// versi. Sesudah panel diperbarui (juga oleh pembaruan otomatis), perubahannya ditunjukkan sekali.
export async function tawarkanPembaruan() {
  const baru = info.pembaruan, dilihat = ingat('versi-dilihat');
  const tawar = baru && info.izin === 'penuh' && ingat('versi-ditawarkan') !== baru, usai = !baru && dilihat && dilihat !== info.versi;
  if (!baru) tandai('versi-dilihat', info.versi);
  if (menawarkan || (!tawar && !usai)) return;
  menawarkan = true;
  try {
    const v = await minta('GET', 'panel/versi');
    if (usai) {
      if (v.log_versi === v.versi && v.log.length) lembar(tj`AzzuraPanel sudah versi ${v.versi}`).isi(logRilis(v, tj('Yang berubah di versi ini')));
      return;
    }
    if (!v.ada || document.querySelector('dialog[open]')) return; // jangan menimpa yang sedang dikerjakan: ditawarkan lagi lain kali
    const mau = await tanya({ judul: tj`AzzuraPanel ${v.terbaru} sudah tersedia`, isi: tj`Yang terpasang versi ${v.versi}. ${v.otomatis ? tj('Versi baru dipasang sendiri sekitar pukul 4 pagi, atau bisa dipasang sekarang. ') : ''}${akibatPasang}`, tambahan: logRilis(v, tj('Yang baru')), ya: tj('Perbarui sekarang'), tidak: tj('Nanti') });
    tandai('versi-ditawarkan', v.terbaru);
    if (!mau) return;
    const L = lembar(tj`Memperbarui ke versi ${v.terbaru}`, { keras: true });
    await kerjakan(null, () => pasangVersi(v, L.badan).finally(() => info.demo && L.tutup()));
  } catch { /* hanya pemberitahuan: halaman Pengaturan tetap menunjukkannya */ } finally { menawarkan = false; }
}

export const halamanPlugin = { plugin, katalog, ...halamanPenyimpanan };
