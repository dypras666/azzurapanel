// Halaman Domain: alamat di internet lewat Cloudflare Tunnel, DNS, dan sertifikat SSL.
import { tj, tjs } from './bahasa.js';
import { h, ikon, persen, tanggal, tombol, ukuran } from './dom.js';
import { alamatDB, coba, en, kepala, kosong, kotakLog, pilahan, status } from './bagian.js';
import { ambil, formulir, info, kabar, kerjakan, kolom, kolomSandi, kotakGalat, lembar, memuat, minta, pantau, pilih, radio, ruang, salin, segarkan, tanya } from './inti.js';

const pilahDomain = (di) => pilahan(tj('Bagian domain'), [['domain', tj('Alamat publik')], ['dns', 'DNS'], ['ssl', 'SSL']], di);
const tautanLuar = (host) => h('a.port', { href: 'https://' + host, target: '_blank', rel: 'noopener', title: tj('Buka di tab baru') }, host, ikon('luar'));
const namaTujuan = (a) => ({ panel: () => tj('panel ini'), port: () => tj('port ') + a.port }[a.tujuan] || (() => tj`${a.tujuan} ${a.nama}, port ${a.port}`))();
// Hanya sekali tekan untuk hal yang bisa diulang; hasilnya dikabarkan dan semua halaman diperbarui.
const kirimLalu = (e, f, setelah) => kerjakan(e?.currentTarget, async () => { const r = await f(); segarkan(); if (r?.pesan) kabar('selesai', r.pesan); await setelah?.(r); });

// ---- menyambungkan akun ----

const izinToken = [['argotunnel', 'edit', tj('Account'), tj('Cloudflare Tunnel'), tj('Edit')], ['account_settings', 'read', tj('Account'), tj('Account Settings'), tj('Read')], ['zone', 'edit', tj('Zone'), tj('Zone'), tj('Edit')], ['dns', 'edit', tj('Zone'), 'DNS', tj('Edit')], ['zone_settings', 'edit', tj('Zone'), tj('Zone Settings'), tj('Edit')]];
const alamatToken = 'https://dash.cloudflare.com/profile/api-tokens?' + new URLSearchParams({ permissionGroupKeys: JSON.stringify(izinToken.map(([key, type]) => ({ key, type }))), accountId: '*', zoneId: 'all', name: 'AzzuraPanel' });

// sambungCloudflare dipakai di lembar dan di wizard. beres menerima nama akun yang tersambung.
export function sambungCloudflare(beres, opsi) {
  const token = kolomSandi({ name: 'token', autocomplete: 'off', placeholder: tj('tempel di sini') }), letak = h('div', { hidden: true });
  let akun;
  token.addEventListener('input', () => { akun = undefined; letak.hidden = true; }); // akun yang ditawarkan milik token sebelumnya
  return formulir([
    h('ol.tahap', null,
      h('li', null, h('strong', null, tj('Buka halaman token di Cloudflare')), h('p', null, tj('Masuk dulu, atau daftar kalau belum punya akun. Akun gratis sudah cukup.')),
        h('a.tombol', { href: alamatToken, target: '_blank', rel: 'noopener' }, ikon('luar'), tj('Buka Cloudflare'))),
      h('li', null, h('strong', null, tj('Buat tokennya')), h('p', null, tj('Izin yang dibutuhkan mestinya sudah terpilih. Tekan Continue to summary, lalu Create Token.')),
        h('details.lanjut', null, h('summary', null, tj('Izin yang harus ada')), h('ul.izin-token', null, izinToken.map(([, , a, b, c]) => h('li', null, h('code', null, `${a} · ${b} · ${c}`)))))),
      h('li', null, ruang(tj('Tempel tokennya di sini'), token, tj('Token hanya disimpan di STB ini, dan bisa dicabut kapan saja dari Cloudflare.')))),
    letak,
  ], async () => {
    if (!token.value.trim()) throw new Error(tj('Tempel tokennya dulu.'));
    const r = await minta('POST', 'cloudflare', { token: token.value.trim(), akun: akun?.value });
    if (r.pilih) {
      akun = pilih({ name: 'akun' }, r.pilih.map((a) => [a.id, a.name]));
      letak.replaceChildren(ruang(tj('Akun Cloudflare'), akun, tj('Token ini bisa mengurus lebih dari satu akun. Pilih yang dipakai untuk STB ini, lalu tekan Sambungkan lagi.')));
      letak.hidden = false;
      akun.focus({ preventScroll: true });
      return void letak.scrollIntoView({ block: 'center' });
    }
    segarkan();
    await beres(r.akun);
  }, tj('Sambungkan'), opsi);
}

function lembarSambung(tutup) {
  const L = lembar(tj('Sambungkan Cloudflare'), { tutup, keras: true });
  L.isi(sambungCloudflare((akun) => { kabar('selesai', tj('Cloudflare tersambung'), tj('Akun ') + akun); L.tutup(); }, { kaki: L.kaki }));
  return L;
}
const belumSambung = (judul, ket, lain) => kosong(judul, ket, h('div.deret', { gaya: { 'justify-content': 'center' } }, h('a.tombol.utama', { href: '#/domain/sambung' }, tj('Sambungkan Cloudflare')), lain));

// ---- membuka sesuatu ke internet ----

const namaDNS = (s) => s.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 63);

// isianHost adalah nama depan dan domainnya, misalnya kasir + contoh.com. Nama depan boleh kosong untuk domainnya sendiri.
function isianHost(label, l, awal, bantu) {
  const depan = kolom({ name: 'depan', nilai: awal, maxlength: 63, placeholder: tj('kosong untuk domainnya sendiri') }), domain = pilih({ name: 'domain', 'aria-label': tj('Domain') }, l.map((z) => [z.nama, '.' + z.nama]), l[0]?.nama), el = ruang(label, depan, bantu), baris = h('div.isian-host');
  depan.replaceWith(baris);
  baris.append(depan, domain);
  return { el, depan, domain, nilai: () => [depan.value.trim().toLowerCase().replace(/\.+$/, ''), domain.value].filter(Boolean).join('.') };
}
// centangTimpa baru muncul setelah server bilang namanya sudah dipakai.
function centangTimpa() {
  const c = h('input', { type: 'checkbox', name: 'timpa' }), el = h('label.centang', { hidden: true }, c, h('span', null, tj('Ganti rekaman DNS yang lama'), h('small', null, tj('Alamat itu tidak lagi menuju ke tempat yang lama.'))));
  return { el, nilai: () => (!el.hidden && c.checked) || undefined, coba: async (f) => { try { return await f(); } catch (e) { if (/ganti rekaman lama/.test(e.asli)) el.hidden = false; throw e; } } };
}

// siapkanBuka menyusun isian yang sama untuk lembar dan wizard. kirim mengembalikan tugasnya. Di wizard belum ada halaman yang bisa dituju.
export async function siapkanBuka(awal = {}) {
  const ke = (alamat, teks) => !awal.wizard && h('a', { href: alamat }, teks);
  const d = await ambil('alamat', 3000), [a, c, z] = await Promise.all([coba(ambil('aplikasi', 10000)), coba(ambil('container', 10000)), d.tersambung ? coba(ambil('domain', 20000)) : {}]);
  const aktif = (z.domain || []).filter((x) => x.keadaan === 'aktif'), daftar = [];
  for (const x of a.aplikasi || []) if (x.port > 0) daftar.push([`aplikasi/${x.nama}`, tj`Aplikasi ${x.nama}, port ${x.port}`]);
  for (const x of c.container || []) for (const p of x.port) { const m = p.match(/^(\d+):\d+\/tcp$/); if (m) daftar.push([`container/${x.nama}/${m[1]}`, tj`Container ${x.nama}, port ${m[1]}`]); }
  daftar.push(['panel', tj('Panel ini')], ['port', tj('Port lain di STB')]);
  const dari = awal.tujuan && daftar.find(([k]) => (k + '/').startsWith([awal.tujuan, awal.tujuan !== 'port' && awal.nama].filter(Boolean).join('/') + '/'))?.[0];
  const tujuan = pilih({ name: 'tujuan' }, daftar, dari || daftar[0][0]), port = kolom({ name: 'port', nilai: awal.port, inputmode: 'numeric', maxlength: 5, placeholder: '3000' }), rPort = ruang(tj('Port'), port, tj('Harus sudah ada program yang menjawab di port ini.'));
  const urai = () => { const [t, nama, p] = tujuan.value.split('/'); return { tujuan: t, nama, port: Number(t === 'port' ? port.value.trim() : p) || undefined }; };
  const usul = () => { const u = urai(); return u.tujuan === 'port' ? (awal.port && awal.nama) || '' : u.nama ? namaDNS(u.nama) : 'panel'; };
  const host = isianHost(tj('Alamat'), aktif, usul(), tj('Huruf, angka, dan tanda hubung.')), timpa = centangTimpa(), pesan = h('div');
  let terisi = host.depan.value, cara = aktif.length && !awal.cepat ? 'tetap' : 'cepat';
  const caranya = radio('cara', tj('Alamatnya'), [['tetap', tj('Domain sendiri'), tj('Alamat tetap, dan tetap terbuka setelah STB dinyalakan ulang.')], ['cepat', tj('Alamat sementara'), tj('Nama acak dari Cloudflare untuk mencoba. Tertutup sendiri paling lama 24 jam.')]], cara);
  const susun = () => {
    const u = urai();
    if (host.depan.value === terisi) host.depan.value = terisi = usul();
    rPort.hidden = u.tujuan !== 'port';
    host.el.hidden = cara !== 'tetap';
    pesan.replaceChildren(u.tujuan !== 'panel' ? h('p.redup', null, tj('Siapa pun yang tahu alamatnya bisa membukanya. Kalau isinya pribadi, pastikan ada halaman masuknya sendiri.'))
      : h('p.redup', null, tj('Halaman masuk panel bisa dibuka siapa saja yang tahu alamatnya. Supaya sandi yang tertebak belum cukup untuk masuk, nyalakan verifikasi dua langkah. '), ke('#/pengaturan/keamanan', tj('Buka Keamanan'))));
  };
  tujuan.addEventListener('change', susun);
  caranya.addEventListener('change', (e) => { cara = e.target.value; susun(); });
  susun();
  const tanpa = !d.tersambung ? [tj('Dengan Cloudflare tersambung, alamatnya bisa tetap memakai domain sendiri. '), ke('#/domain/sambung', tj('Sambungkan'))]
    : z.gagal ? [z.gagal] : !aktif.length && [tj('Belum ada domain yang aktif di Cloudflare, jadi yang bisa dipakai baru alamat sementara. '), ke('#/dns', tj('Buka daftar domain'))];
  return {
    d, aktif,
    isi: [aktif.length > 0 ? caranya : h('p.redup', null, tj('Alamatnya nama acak dari Cloudflare, untuk mencoba. Tertutup sendiri paling lama 24 jam. '), tanpa), !awal.kunci && ruang(tj('Yang dibuka'), tujuan), rPort, aktif.length > 0 && host.el, timpa.el, pesan],
    kirim: () => {
      const u = urai();
      if (u.tujuan === 'port' && !u.port) throw new Error(tj('Isi port-nya dulu.'));
      return cara === 'cepat' ? minta('POST', 'tunnel/cepat', u) : timpa.coba(() => minta('POST', 'alamat', { ...u, host: host.nilai(), timpa: timpa.nilai() }));
    },
  };
}

export function bukaInternet(awal, tutup) {
  const L = lembar(awal.kunci ? tj('Buat panel online') : tj('Buka ke internet'), { tutup, keras: true });
  L.isi(memuat());
  siapkanBuka(awal).then((b) => L.hidup && L.isi(formulir(b.isi, async () => { pantau(await b.kirim()); L.tutup(); }, tj('Buka'), { kaki: L.kaki }))).catch((e) => L.isi(kotakGalat(e.message)));
  return L;
}

// barisInternet adalah baris di rincian aplikasi dan container.
export function barisInternet(d, tujuan, nama, port) {
  if (d.gagal) return null;
  const l = [...d.alamat, d.cepat?.alamat].filter((a) => a?.host && a.tujuan === tujuan && (port ? a.port === port : a.nama === nama));
  return [h('dt', null, tj('Dari internet')), h('dd', null, l.length ? h('ul', null, l.map((a) => h('li', { kunci: a.host }, tautanLuar(a.host)))) : tombol(tj('Buka ke internet'), () => bukaInternet({ tujuan, nama, port }), { ikon: 'domain', jenis: 'ringkas' }))];
}

async function lepas(e, a) {
  const t = e.currentTarget;
  if (await tanya({ judul: tj`Lepas ${a.host}?`, isi: tj`Alamatnya langsung tertutup dan rekaman DNS-nya dihapus. ${a.tujuan === 'panel' ? tj('Panel tetap bisa dibuka dari jaringan rumah.') : tj('Yang berjalan di STB tidak berubah.')}` + (info.dari_internet && location.hostname === a.host ? tj(' Kamu sedang memakai alamat ini, jadi panel tidak bisa dibuka lagi dari luar rumah.') : ''), ya: tj('Lepas alamat'), jenis: 'bahaya' })) {
    await kirimLalu({ currentTarget: t }, () => minta('DELETE', 'alamat/' + en(a.host)));
  }
}

// kartuOnline adalah bagian Panel online di Pengaturan: membuka panel ini ke internet tanpa mampir ke halaman Domain.
// Isinya digambar sendiri tiap ada perubahan, karena halaman Pengaturan tidak digambar ulang.
export function kartuOnline() {
  const el = h('div', null, h('div.kotak.isi-kotak', null, memuat()));
  const buka = () => bukaInternet({ tujuan: 'panel', kunci: true });
  const baris = (host, ket, aksi) => h('li', null, h('div.utama-baris', null, host ? h('a.nama.luar', { href: 'https://' + host, target: '_blank', rel: 'noopener' }, host, ikon('luar')) : h('span.nama', null, tj('Menunggu alamat')), h('div.ket', null, ket)), h('div.kanan', null, aksi));
  const tutupCepat = async (e, host) => {
    const t = e.currentTarget;
    if (info.dari_internet && location.hostname === host && !(await tanya({ judul: tj('Tutup alamat ini?'), isi: tj('Kamu sedang memakai alamat ini, jadi panel tidak bisa dibuka lagi dari luar rumah.'), ya: tj('Tutup alamat'), jenis: 'bahaya' }))) return;
    await kirimLalu({ currentTarget: t }, () => minta('DELETE', 'tunnel/cepat'));
  };
  const gambar = async () => {
    let d;
    try { d = await ambil('alamat', 2000); } catch (e) { return void el.replaceChildren(h('div.kotak.isi-kotak', null, kotakGalat(e.message, gambar))); }
    const tetap = d.alamat.filter((a) => a.tujuan === 'panel'), cepat = d.cepat?.alamat.tujuan === 'panel' ? d.cepat : null;
    if (!tetap.length && !cepat) {
      return void el.replaceChildren(h('div.kotak.isi-kotak.isian', null,
        h('p.redup', null, tj('Sekarang panel hanya bisa dibuka dari jaringan rumah. Lewat Cloudflare Tunnel, panel mendapat alamat HTTPS yang bisa dibuka dari mana saja, tanpa IP publik dan tanpa membuka port di router.')),
        h('div', null, tombol(tj('Buat panel online'), buka, { ikon: 'domain', jenis: 'utama' })),
        h('p.kecil.redup', null, tj('Halaman masuk panel bisa dibuka siapa saja yang tahu alamatnya. Supaya sandi yang tertebak belum cukup untuk masuk, nyalakan verifikasi dua langkah. '), h('a', { href: '#/pengaturan/keamanan' }, tj('Buka Keamanan')))));
    }
    el.replaceChildren(
      h('ul.daftar.kotak', null,
        tetap.map((a) => baris(a.host, [statusTunnel(d.tunnel), h('span', null, tj('alamat tetap'))], tombol(tj('Lepas'), (e) => lepas(e, a), { jenis: 'ringkas', 'aria-label': tj('Lepas ') + a.host }))),
        cepat && baris(cepat.keadaan.host, [statusTunnel(cepat.keadaan), h('span', null, tj('alamat sementara, tertutup sendiri paling lama 24 jam'))], tombol(tj('Tutup'), (e) => tutupCepat(e, cepat.keadaan.host), { jenis: 'ringkas', 'aria-label': tj('Tutup alamat sementara') }))),
      h('p.kecil.redup', { gaya: { 'margin-top': '.75rem' } }, tj('Halaman masuk panel bisa dibuka siapa saja yang tahu alamatnya, jadi jaga sandinya. '),
        !tetap.length && [h('a', { href: '#', onclick: (e) => { e.preventDefault(); buka(); } }, tj('Pakai domain sendiri')), tj(' supaya alamatnya tetap. ')],
        tj('Alamat lain diatur di halaman '), h('a', { href: '#/domain' }, tj('Domain')), '.'));
  };
  const dengar = () => (el.isConnected ? gambar() : removeEventListener('segarkan', dengar));
  addEventListener('segarkan', dengar);
  gambar();
  return el;
}

const kataTunnel = { jalan: tj('Tersambung'), menyambung: tj('Sedang menyambung'), berhenti: tj('Berhenti'), gagal: tj('Gagal tersambung') };
const statusTunnel = (k) => status({ menyambung: 'sibuk' }[k.keadaan] || k.keadaan, kataTunnel[k.keadaan] || k.keadaan);

const domain = {
  judul: tj('Domain'), ikon: 'domain', jeda: 10000,
  muat: () => ambil('alamat', 2000),
  tampil: ({ tersambung, akun, alamat: l, tunnel: k, cloudflared, cepat }) => [
    kepala(tj('Domain'), tersambung && h('a.tombol.utama', { href: '#/domain/baru' }, ikon('tambah'), tj('Buka ke internet'))),
    pilahDomain('domain'),
    !tersambung ? h('div', { kunci: 'kosong' }, belumSambung(tj('Buka aplikasi dari mana saja'), tj('Beri aplikasi alamat sendiri seperti kasir.contoh.com, gratis lewat Cloudflare. Tidak perlu IP publik, tidak ada port yang dibuka di router, dan HTTPS-nya otomatis.'), !cepat && tombol(tj('Coba dulu tanpa akun'), () => bukaInternet({ cepat: true }))))
      : l.length ? h('ul.daftar.kotak', { kunci: 'alamat' }, l.map((a) => h('li', { kunci: a.host }, h('div.utama-baris', null, h('a.nama.luar', { href: 'https://' + a.host, target: '_blank', rel: 'noopener' }, a.host, ikon('luar')), h('div.ket', null, h('span', null, namaTujuan(a)))),
        h('div.kanan', null, tombol(tj('Lepas'), (e) => lepas(e, a), { jenis: 'ringkas', 'aria-label': tj('Lepas ') + a.host })))))
        : h('div', { kunci: 'kosong' }, kosong(tj('Belum ada yang dibuka ke internet'), tj('Pilih aplikasi, container, atau panel ini, lalu beri alamat di domain kamu.'), h('a.tombol.utama', { href: '#/domain/baru' }, tj('Buat alamat pertama')))),
    (cepat || tersambung) && h('section.bagian', { kunci: 'cepat' }, h('div.judul', null, h('h2', null, tj('Alamat sementara')), !cepat && tombol(tj('Buka'), () => bukaInternet({ cepat: true }), { jenis: 'ringkas', 'aria-label': tj('Buka alamat sementara') })), cepat
      ? h('ul.daftar.kotak', null, h('li', null, h('div.utama-baris', null, cepat.keadaan.host ? h('a.nama.luar', { href: 'https://' + cepat.keadaan.host, target: '_blank', rel: 'noopener' }, cepat.keadaan.host, ikon('luar')) : h('span.nama', null, tj('Menunggu alamat')),
        h('div.ket', null, statusTunnel(cepat.keadaan), h('span', null, namaTujuan(cepat.alamat)), h('span', null, tj('tertutup sendiri paling lama 24 jam')))),
      h('div.kanan', null, tombol(tj('Tutup'), (e) => kirimLalu(e, () => minta('DELETE', 'tunnel/cepat')), { jenis: 'ringkas', 'aria-label': tj('Tutup alamat sementara') }))))
      : h('p.antara', null, tj('Untuk menunjukkan sesuatu sebentar tanpa mengatur domain. Namanya acak dan tertutup sendiri paling lama 24 jam.'))),
    tersambung && h('section.bagian', { kunci: 'akun' }, h('div.judul', null, h('h2', null, tj('Cloudflare'))), h('div.kotak.isi-kotak', null,
      h('dl.rinci', { gaya: { 'margin-top': '0' } }, h('dt', null, tj('Akun')), h('dd', null, akun),
        h('dt', null, tj('Tunnel')), h('dd', null, l.length ? [statusTunnel(k), k.keadaan === 'jalan' && h('div.kecil.redup', null, tj`${k.sambungan} jalur ke Cloudflare, ${ukuran(k.memori)} RAM, CPU ${persen(k.cpu_persen)}`)] : tj('menyala saat ada alamat pertama')),
        cloudflared && [h('dt', null, 'cloudflared'), h('dd', null, cloudflared)]),
      h('div.deret', { gaya: { 'margin-top': '1rem' } }, l.length > 0 && tombol(tj('Sambungkan ulang'), (e) => ulangTunnel(e, false), { ikon: 'ulang' }), cloudflared && tombol(tj('Perbarui cloudflared'), (e) => ulangTunnel(e, true), { ikon: 'unduh' }), cloudflared && tombol(tj('Log'), () => logTunnel(l.length === 0), { ikon: 'log' }),
        h('a.tombol', { href: '#/domain/sambung' }, tj('Ganti token')), tombol(tj('Putuskan'), (e) => putuskan(e, l), { jenis: 'hapus' })))),
  ],
  lembar: (kunci, tutup) => (kunci === 'sambung' ? lembarSambung(tutup) : bukaInternet({}, tutup)), // yang lain: baru
};

const ulangTunnel = (e, perbarui) => kerjakan(e.currentTarget, async () => pantau(await minta('POST', 'tunnel/ulang', { perbarui })));
function logTunnel(cepat) {
  const L = lembar(tj('Log cloudflared'));
  L.hidupkan(async () => h('section.bagian', { gaya: { 'margin-top': '0' } }, kotakLog((await minta('GET', `tunnel/log?baris=300&cepat=${cepat}`)).log, tj('Log cloudflared'))), 5000);
}
async function putuskan(e, l) {
  const t = e.currentTarget;
  if (await tanya({ judul: tj('Putuskan Cloudflare?'), isi: (l.length ? tj`${l.length} alamat publik langsung tertutup. ` : '') + tj('Rekaman DNS, tunnel, dan sertifikat yang dibuat panel ini dihapus, lalu tokennya dilupakan. DNS lain di domain kamu tidak disentuh.'), ya: tj('Putuskan'), jenis: 'bahaya' })) {
    await kirimLalu({ currentTarget: t }, () => minta('DELETE', 'cloudflare'));
  }
}

// ---- DNS ----

const kataDomain = { aktif: ['jalan', tj('Aktif')], menunggu: ['awas', tj('Menunggu name server')], pindah: ['gagal', tj('Sudah pindah dari Cloudflare')], dijeda: ['berhenti', tj('Dijeda')] };
const statusDomain = (z) => status(...(kataDomain[z.keadaan] || ['berhenti', z.keadaan]));

const dns = {
  judul: 'DNS', induk: 'domain', jeda: 30000,
  muat: async () => { const d = await ambil('alamat', 10000); return { d, z: d.tersambung ? (await ambil('domain', 5000)).domain : [] }; },
  tampil: ({ d, z }) => [
    kepala(tj('Domain'), d.tersambung && h('a.tombol.utama', { href: '#/dns/tambah' }, ikon('tambah'), tj('Tambah domain'))),
    pilahDomain('dns'),
    !d.tersambung ? belumSambung(tj('Atur DNS domain dari sini'), tj('Arahkan domain dan subdomain ke mana saja lewat DNS gratis Cloudflare, tanpa membuka dasbornya.'))
      : z.length ? h('ul.daftar.kotak', null, z.map((x) => h('li', { kunci: x.nama }, h('div.utama-baris', null, h('a.nama', { href: '#/dns/' + en(x.nama) }, x.nama), h('div.ket', null, statusDomain(x), x.paket && h('span', null, x.paket))), ikon('kanan'))))
        : kosong(tj('Belum ada domain'), tj('Tambahkan domain yang sudah kamu beli. Rekaman DNS lamanya ikut disalin.'), h('a.tombol.utama', { href: '#/dns/tambah' }, tj('Tambah domain'))),
  ],
  lembar: (kunci, tutup) => (kunci === 'tambah' ? lembarDomainBaru(tutup) : lembarDNS(kunci, tutup)),
};

function lembarDomainBaru(tutup) {
  const L = lembar(tj('Tambah domain'), { tutup, keras: true }), nama = kolom({ name: 'domain', placeholder: 'contoh.com', inputmode: 'url', maxlength: 253 });
  L.isi(formulir([ruang(tj('Domain'), nama, tj('Domain yang sudah kamu beli, di mana pun belinya. Masuk ke paket gratis Cloudflare.')),
    h('p.redup', null, tj('Rekaman DNS yang lama disalin dulu. Setelah itu name server-nya kamu ganti di tempat membeli domain, dan panel menunjukkan isinya.'))], async () => {
    const n = nama.value.trim().toLowerCase().replace(/^https?:\/\//, '').replace(/\/.*$/, '');
    if (!n) throw new Error(tj('Isi nama domainnya dulu.'));
    pantau(await minta('POST', 'domain', { domain: n }), (x) => { if (x.keadaan !== 'gagal' && location.hash === '#/dns') location.hash = '#/dns/' + en(n); });
    L.tutup();
  }, tj('Tambah'), { kaki: L.kaki }));
  nama.focus();
  return L;
}

const pendek = (n, z) => (n === z ? '@' : n.endsWith('.' + z) ? n.slice(0, -z.length - 1) : n);

function lembarDNS(nama, tutup) {
  const L = lembar(nama, { tutup });
  L.hidupkan(async () => {
    const { domain: z, https, dns: l } = await minta('GET', `domain/${en(nama)}/dns`), aktif = z.keadaan === 'aktif';
    const paksa = (e) => {
      const c = e.currentTarget, mau = c.checked;
      kerjakan(c, async () => { try { kabar('selesai', (await minta('PUT', `domain/${en(nama)}/https`, { aktif: mau })).pesan); } catch (g) { c.checked = !mau; throw g; } L.segarkan(); });
    };
    return [
      !aktif && h('section', { kunci: 'ns' }, h('p', null, statusDomain(z)), z.keadaan === 'menunggu' && [
        h('p', { gaya: { margin: '.5rem 0 .75rem' } }, tj('Buka tempat kamu membeli domain, lalu ganti name server-nya menjadi dua ini:')),
        h('div.kunci-nilai', null, z.name_server.map((n) => salin(n, tj('Salin ') + n))),
        z.name_server_lama?.length > 0 && h('p.kecil.redup', { gaya: { 'margin-top': '.5rem' } }, tj('Yang diganti: ') + z.name_server_lama.join(', ')),
        h('div.deret', { gaya: { 'margin-top': '.75rem', 'align-items': 'center' } }, tombol(tj('Sudah diganti, cek'), (e) => kerjakan(e.currentTarget, async () => { const r = await minta('POST', `domain/${en(nama)}/periksa`); segarkan(); kabar(r.domain.keadaan === 'aktif' ? 'selesai' : 'jalan', r.pesan); L.segarkan(); }), { ikon: 'ulang' }))]),
      aktif && https !== null && h('label.centang', { kunci: 'https-' + https }, h('input', { type: 'checkbox', checked: https, onchange: paksa }), h('span', null, tj('Selalu pakai HTTPS'), h('small', null, tj('Pengunjung yang membuka http:// langsung dialihkan. Berlaku untuk semua situs di domain ini yang lewat Cloudflare.')))),
      h('section.bagian', { kunci: 'dns' }, h('div.judul', null, h('h3', null, tj`Rekaman DNS (${l.length})`), tombol(tj('Tambah'), () => isianDNS(nama, null, L), { ikon: 'tambah', jenis: 'ringkas' })),
        l.length ? h('ul.daftar.kotak.dns', null, l.map((r) => h('li', { kunci: r.id }, h('div.utama-baris', null, h('span.jenis', null, r.jenis), r.bisa_ubah && !r.dipakai ? h('button.nama.tekan', { type: 'button', onclick: () => isianDNS(nama, r, L) }, pendek(r.nama, nama)) : h('span.nama', null, pendek(r.nama, nama)),
          h('div.ket', null, h('span.potong', null, r.isi), r.proxy && h('span', null, tj('lewat Cloudflare')), r.dipakai && h('span', null, r.dipakai === 'alamat' ? tj('milik alamat publik') : tj('milik sertifikat SSL'))))),
        ))
          : h('p.redup', null, tj('Belum ada rekaman. Untuk membuka aplikasi di STB, pakai Buka ke internet; rekamannya dibuatkan.'))),
    ];
  });
  return L;
}

const isiJenis = {
  A: [tj('Alamat IPv4'), '203.0.113.10', tj('Alamat server tujuan.')], AAAA: [tj('Alamat IPv6'), '2001:db8::10', tj('Alamat server tujuan.')], CNAME: [tj('Nama tujuan'), 'tujuan.contoh.com', tj('Mengikuti alamat nama lain.')],
  TXT: [tj('Teks'), 'v=spf1 -all', tj('Untuk verifikasi domain dan pengaturan email.')], MX: [tj('Server email'), 'mail.contoh.com', tj('Tempat email untuk domain ini dikirim.')],
};
function isianDNS(domainnya, r, induk) {
  const L = lembar(r ? tj`Ubah ${r.jenis} ${pendek(r.nama, domainnya)}` : tj('Tambah rekaman DNS'), { keras: true });
  const jenis = pilih({ name: 'jenis' }, Object.keys(isiJenis).map((k) => [k, k]), r?.jenis || 'A'), nama = kolom({ name: 'nama', placeholder: 'www', maxlength: 253 });
  const isi = kolom({ name: 'isi', nilai: r?.isi ?? '', maxlength: 2000 }), rIsi = ruang(tj('Isi'), isi, ' '), proxy = h('input', { type: 'checkbox', name: 'proxy', checked: r ? r.proxy : true });
  const rProxy = h('label.centang', null, proxy, h('span', null, tj('Lewat Cloudflare'), h('small', null, tj('HTTPS otomatis dan IP aslinya tersembunyi. Matikan untuk SSH, email, dan alamat jaringan rumah.'))));
  const ttl = pilih({ name: 'ttl' }, [...new Set([1, 300, 3600, 86400, r?.ttl || 1])].sort((a, b) => a - b).map((n) => [n, n === 1 ? tj('Otomatis') : n % 3600 ? tj`${Math.round(n / 60)} menit` : tj`${n / 3600} jam`]), r?.ttl || 1);
  const utama = kolom({ name: 'prioritas', inputmode: 'numeric', maxlength: 5, nilai: r?.prioritas ?? 10 }), rUtama = ruang(tj('Prioritas'), utama, tj('Angka yang lebih kecil didahulukan.')), catatan = kolom({ name: 'catatan', nilai: r?.catatan || '', maxlength: 100, autocapitalize: 'sentences' });
  const susun = () => {
    const [judul, contoh, ket] = isiJenis[jenis.value], web = ['A', 'AAAA', 'CNAME'].includes(jenis.value);
    rIsi.querySelector('label').textContent = judul;
    rIsi.querySelector('.bantu').textContent = ket;
    isi.placeholder = contoh;
    rProxy.hidden = !web;
    rUtama.hidden = jenis.value !== 'MX';
  };
  // Alamat jaringan rumah tidak bisa lewat Cloudflare, jadi centangnya dilepas sendiri.
  const periksaIP = () => { if ((proxy.disabled = jenis.value === 'A' && /^(10|127|192\.168|169\.254|172\.(1[6-9]|2\d|3[01]))\./.test(isi.value.trim()))) proxy.checked = false; };
  jenis.addEventListener('change', () => { susun(); periksaIP(); });
  isi.addEventListener('input', periksaIP);
  susun();
  periksaIP();
  const selesai = (x) => { kabar('selesai', x.pesan); L.tutup(); if (induk.hidup) induk.segarkan(); };
  L.isi(formulir([!r && [h('div.dua.rapat', null, ruang(tj('Jenis'), jenis), ruang(tj('Nama'), nama, tj`@ untuk ${domainnya} sendiri.`))], rIsi, rUtama, rProxy, h('details.lanjut', null, h('summary', null, tj('Pengaturan lanjutan')), h('div.isian', null, ruang(tj('Disimpan selama'), ttl, tj('Lama perangkat lain mengingat isinya. Yang lewat Cloudflare selalu otomatis.')), ruang(tj('Catatan'), catatan)))], async () => {
    if (!r && !nama.value.trim()) throw new Error(tj('Isi namanya dulu, atau @ untuk domainnya sendiri.'));
    if (!isi.value.trim()) throw new Error(tj('Isinya belum diisi.'));
    const x = { isi: isi.value.trim(), proxy: rProxy.hidden ? undefined : proxy.checked, ttl: Number(ttl.value), prioritas: jenis.value === 'MX' ? Number(utama.value) || 0 : undefined, catatan: catatan.value.trim() };
    selesai(await (r ? minta('PUT', `domain/${en(domainnya)}/dns/${r.id}`, x) : minta('POST', `domain/${en(domainnya)}/dns`, { ...x, jenis: jenis.value, nama: nama.value.trim() })));
  }, r ? tj('Simpan') : tj('Tambah'), { kaki: (t) => L.kaki(r && tombol(tj('Hapus'), async (e) => {
    const b = e.currentTarget;
    if (await tanya({ judul: tj`Hapus ${r.jenis} ${pendek(r.nama, domainnya)}?`, isi: tj('Yang memakai nama ini tidak bisa dibuka lagi setelah rekamannya hilang.'), ya: tj('Hapus rekaman'), jenis: 'bahaya' })) await kerjakan(b, async () => selesai(await minta('DELETE', `domain/${en(domainnya)}/dns/${r.id}`)));
  }, { ikon: 'hapus', jenis: 'hapus', gaya: { 'margin-right': 'auto' } }), t) }));
  (r ? isi : nama).focus();
}

// ---- SSL ----

const ssl = {
  judul: 'SSL', induk: 'domain', jeda: 60000,
  muat: () => ambil('ssl', 20000),
  tampil: ({ tersambung, publik, rumah, port_https }) => {
    const buat = tersambung && port_https > 0, aman = location.protocol === 'https:';
    const tepat = rumah.find((x) => x.berlaku);
    return [
      kepala(tj('Domain'), buat && h('a.tombol.utama', { href: '#/ssl/baru' }, ikon('tambah'), tj('Buat sertifikat'))),
      pilahDomain('ssl'),
      h('ul.periksa.kotak', { kunci: 'kini' }, h('li' + (info.tepercaya ? '' : '.awas'), null, ikon(info.tepercaya ? 'cek' : 'awas'), h('strong', null, info.tepercaya ? tj('Panel ini terbuka lewat HTTPS yang tepercaya') : aman ? tj('Terenkripsi, tapi browser memberi peringatan') : tj('Panel ini sedang dibuka tanpa HTTPS')),
        h('p', null, info.tepercaya ? tj`Sertifikat ${location.hostname} diterima semua browser.` : !port_https ? tj('HTTPS untuk jaringan rumah dimatikan saat panel ini dijalankan. Alamat publik tetap memakai HTTPS.') : tepat ? [tj('Pakai alamat ini supaya sambungannya terenkripsi: '), h('a', { href: tepat.alamat }, tepat.alamat.replace('https://', ''))] : tj('Beri panel nama di domain kamu. IP seperti ') + (info.ip || '192.168.1.10') + tj(' tidak bisa mendapat sertifikat yang dipercaya browser.')))),
      h('section.bagian', { kunci: 'rumah' }, h('div.judul', null, h('h2', null, tj('Panel dari jaringan rumah'))),
        rumah.length ? h('ul.daftar.kotak', null, rumah.map((x) => h('li', { kunci: x.host }, h('div.utama-baris', null, h('a.nama', { href: '#/ssl/' + en(x.host) }, x.host), h('div.ket', null, x.berlaku ? status('jalan', tj('Berlaku sampai ') + tanggal(x.habis)) : status('gagal', tj('Tidak berlaku')), h('span', null, x.penerbit), x.galat && h('span', null, tj('belum bisa diperpanjang')))), ikon('kanan'))))
          : tersambung ? kosong(tj('Belum ada nama untuk panel'), tj('Misalnya stb.contoh.com yang menuju ke IP rumah STB. Sertifikatnya gratis dari Let\'s Encrypt dan diperpanjang sendiri.'), buat && h('a.tombol.utama', { href: '#/ssl/baru' }, tj('Buat sertifikat')))
            : belumSambung(tj('Buka panel tanpa peringatan browser'), tj('Panel mendapat nama di domain kamu dan sertifikat gratis dari Let\'s Encrypt yang diperpanjang sendiri.'))),
      publik.length > 0 && h('section.bagian', { kunci: 'publik' }, h('div.judul', null, h('h2', null, tj('Alamat publik'))), h('ul.daftar.kotak', null, publik.map((x) => h('li', { kunci: x.host }, h('div.utama-baris', null, h('span.nama', null, x.host),
        h('div.ket', null, x.berlaku ? status('jalan', tj('Berlaku sampai ') + tanggal(x.habis)) : status('sibuk', tj('Belum siap')), h('span', null, x.berlaku ? tj`${x.penerbit}, diurus Cloudflare` : tjs(x.galat))))))),
      ),
    ];
  },
  lembar: (kunci, tutup) => (kunci === 'baru' ? lembarSSLBaru(tutup) : lembarSSL(kunci, tutup)),
};

const bantuRouter = tj('Kalau alamatnya tidak ditemukan dari HP atau PC, router mungkin menolak nama yang menuju ke IP rumah. Izinkan domainnya di setelan DNS router, atau pakai DNS 1.1.1.1 di perangkat itu.');

function lembarSSLBaru(tutup) {
  const L = lembar(tj('Buat sertifikat panel'), { tutup, keras: true });
  L.isi(memuat());
  ambil('domain', 20000).then(({ domain: z }) => {
    if (!L.hidup) return;
    const aktif = z.filter((x) => x.keadaan === 'aktif');
    if (!aktif.length) return L.isi(h('p', null, tj('Belum ada domain yang aktif di Cloudflare. Tambahkan domainnya dulu, atau selesaikan penggantian name server-nya.')), h('p', { gaya: { 'margin-top': '1rem' } }, h('a.tombol.utama', { href: '#/dns' }, tj('Buka daftar domain'))));
    const host = isianHost(tj('Nama panel'), aktif, 'stb', tj`Menuju ke ${info.ip || tj('IP rumah STB')}, jadi hanya bisa dibuka dari jaringan rumah.`), timpa = centangTimpa();
    L.isi(formulir([host.el, timpa.el,
      h('label.centang', null, h('input', { type: 'checkbox', name: 'setuju' }), h('span', null, tj('Saya setuju dengan '), h('a', { href: 'https://letsencrypt.org/repository/', target: '_blank', rel: 'noopener' }, tj('syarat layanan Let\'s Encrypt')))),
      h('p.redup', null, tj('Butuh sekitar satu menit. ') + bantuRouter)], async (f) => {
      if (!f.has('setuju')) throw new Error(tj('Let\'s Encrypt meminta syarat layanannya disetujui dulu.'));
      pantau(await timpa.coba(() => minta('POST', 'ssl', { host: host.nilai(), timpa: timpa.nilai() })));
      L.tutup();
    }, tj('Buat sertifikat'), { kaki: L.kaki }));
  }).catch((e) => L.isi(kotakGalat(e.message)));
  return L;
}

function lembarSSL(nama, tutup) {
  const L = lembar(nama, { tutup });
  L.hidupkan(async () => {
    const x = (await ambil('ssl', 20000)).rumah.find((y) => y.host === nama);
    if (!x) throw Object.assign(new Error(tj('Sertifikat ini sudah tidak ada.')), { status: 404 });
    return [
      h('div.deret', null, x.berlaku && h('a.tombol.utama', { href: x.alamat }, ikon('luar'), tj('Pindah ke alamat ini')), tombol(tj('Perpanjang sekarang'), (e) => kerjakan(e.currentTarget, async () => pantau(await minta('POST', `ssl/${en(nama)}/perbarui`), () => L.hidup && L.segarkan())), { ikon: 'ulang' }), tombol(tj('Hapus'), async (e) => {
        const t = e.currentTarget;
        if (await tanya({ judul: tj`Hapus sertifikat ${nama}?`, isi: tj('Nama dan sertifikatnya dihapus. Panel tetap bisa dibuka lewat IP-nya.') + (location.hostname === nama ? tj(' Kamu sedang memakai nama ini, jadi setelahnya buka panel lewat IP.') : ''), ya: tj('Hapus sertifikat'), jenis: 'bahaya' })) await kirimLalu({ currentTarget: t }, () => minta('DELETE', 'ssl/' + en(nama)), L.tutup);
      }, { ikon: 'hapus', jenis: 'hapus' })),
      x.galat && h('div.galat', { gaya: { 'margin-top': '1rem' } }, ikon('awas'), h('span', null, tj('Percobaan terakhir memperpanjang gagal: ') + tjs(x.galat) + tj('. Dicoba lagi sendiri tiap 6 jam.'))),
      h('dl.rinci', null, h('dt', null, tj('Alamat')), h('dd', null, h('a', { href: x.alamat }, x.alamat)), h('dt', null, tj('Menuju')), h('dd', null, x.ip + tj(', mengikuti kalau IP STB berubah')), h('dt', null, tj('Berlaku')), h('dd', null, x.berlaku ? tj('sampai ') + tanggal(x.habis) + tj(', diperpanjang sendiri sebulan sebelumnya') : tj('tidak')), h('dt', null, tj('Penerbit')), h('dd', null, x.penerbit)),
      h('p.kecil.redup', { gaya: { 'margin-top': '1.25rem' } }, bantuRouter),
    ];
  });
  return L;
}

export const halamanDomain = { domain, dns, ssl };
export const alamatPanel = () => (info.tepercaya ? location.origin : `http://${alamatDB()}:${info.port_http}`);
