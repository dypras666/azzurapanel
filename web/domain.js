// Halaman Domain: alamat di internet lewat Cloudflare Tunnel, DNS, dan sertifikat SSL.
import { h, ikon, persen, tanggal, tombol, ukuran } from './dom.js';
import { alamatDB, coba, en, kepala, kosong, kotakLog, pilahan, status } from './bagian.js';
import { ambil, formulir, info, kabar, kerjakan, kolom, kolomSandi, kotakGalat, lembar, memuat, minta, pantau, pilih, radio, ruang, salin, segarkan, tanya } from './inti.js';

const pilahDomain = (di) => pilahan('Bagian domain', [['domain', 'Alamat publik'], ['dns', 'DNS'], ['ssl', 'SSL']], di);
const tautanLuar = (host) => h('a.port', { href: 'https://' + host, target: '_blank', rel: 'noopener', title: 'Buka di tab baru' }, host, ikon('luar'));
const namaTujuan = (a) => ({ panel: () => 'panel ini', port: () => 'port ' + a.port }[a.tujuan] || (() => `${a.tujuan} ${a.nama}, port ${a.port}`))();
// Hanya sekali tekan untuk hal yang bisa diulang; hasilnya dikabarkan dan semua halaman diperbarui.
const kirimLalu = (e, f, setelah) => kerjakan(e?.currentTarget, async () => { const r = await f(); segarkan(); if (r?.pesan) kabar('selesai', r.pesan); await setelah?.(r); });

// ---- menyambungkan akun ----

const izinToken = [['argotunnel', 'edit', 'Account', 'Cloudflare Tunnel', 'Edit'], ['account_settings', 'read', 'Account', 'Account Settings', 'Read'], ['zone', 'edit', 'Zone', 'Zone', 'Edit'], ['dns', 'edit', 'Zone', 'DNS', 'Edit'], ['zone_settings', 'edit', 'Zone', 'Zone Settings', 'Edit']];
const alamatToken = 'https://dash.cloudflare.com/profile/api-tokens?' + new URLSearchParams({ permissionGroupKeys: JSON.stringify(izinToken.map(([key, type]) => ({ key, type }))), accountId: '*', zoneId: 'all', name: 'AzzuraPanel' });

// sambungCloudflare dipakai di lembar dan di wizard. beres menerima nama akun yang tersambung.
export function sambungCloudflare(beres, opsi) {
  const token = kolomSandi({ name: 'token', autocomplete: 'off', placeholder: 'tempel di sini' }), letak = h('div', { hidden: true });
  let akun;
  token.addEventListener('input', () => { akun = undefined; letak.hidden = true; }); // akun yang ditawarkan milik token sebelumnya
  return formulir([
    h('ol.tahap', null,
      h('li', null, h('strong', null, 'Buka halaman token di Cloudflare'), h('p', null, 'Masuk dulu, atau daftar kalau belum punya akun. Akun gratis sudah cukup.'),
        h('a.tombol', { href: alamatToken, target: '_blank', rel: 'noopener' }, ikon('luar'), 'Buka Cloudflare')),
      h('li', null, h('strong', null, 'Buat tokennya'), h('p', null, 'Izin yang dibutuhkan mestinya sudah terpilih. Tekan Continue to summary, lalu Create Token.'),
        h('details.lanjut', null, h('summary', null, 'Izin yang harus ada'), h('ul.izin-token', null, izinToken.map(([, , a, b, c]) => h('li', null, h('code', null, `${a} · ${b} · ${c}`)))))),
      h('li', null, ruang('Tempel tokennya di sini', token, 'Token hanya disimpan di STB ini, dan bisa dicabut kapan saja dari Cloudflare.'))),
    letak,
  ], async () => {
    if (!token.value.trim()) throw new Error('Tempel tokennya dulu.');
    const r = await minta('POST', 'cloudflare', { token: token.value.trim(), akun: akun?.value });
    if (r.pilih) {
      akun = pilih({ name: 'akun' }, r.pilih.map((a) => [a.id, a.name]));
      letak.replaceChildren(ruang('Akun Cloudflare', akun, 'Token ini bisa mengurus lebih dari satu akun. Pilih yang dipakai untuk STB ini, lalu tekan Sambungkan lagi.'));
      letak.hidden = false;
      akun.focus({ preventScroll: true });
      return void letak.scrollIntoView({ block: 'center' });
    }
    segarkan();
    await beres(r.akun);
  }, 'Sambungkan', opsi);
}

function lembarSambung(tutup) {
  const L = lembar('Sambungkan Cloudflare', { tutup, keras: true });
  L.isi(sambungCloudflare((akun) => { kabar('selesai', 'Cloudflare tersambung', 'Akun ' + akun); L.tutup(); }, { kaki: L.kaki }));
  return L;
}
const belumSambung = (judul, ket, lain) => kosong(judul, ket, h('div.deret', { gaya: { 'justify-content': 'center' } }, h('a.tombol.utama', { href: '#/domain/sambung' }, 'Sambungkan Cloudflare'), lain));

// ---- membuka sesuatu ke internet ----

const namaDNS = (s) => s.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 63);

// isianHost adalah nama depan dan domainnya, misalnya kasir + contoh.com. Nama depan boleh kosong untuk domainnya sendiri.
function isianHost(label, l, awal, bantu) {
  const depan = kolom({ name: 'depan', nilai: awal, maxlength: 63, placeholder: 'kosong untuk domainnya sendiri' }), domain = pilih({ name: 'domain', 'aria-label': 'Domain' }, l.map((z) => [z.nama, '.' + z.nama]), l[0]?.nama), el = ruang(label, depan, bantu), baris = h('div.isian-host');
  depan.replaceWith(baris);
  baris.append(depan, domain);
  return { el, depan, domain, nilai: () => [depan.value.trim().toLowerCase().replace(/\.+$/, ''), domain.value].filter(Boolean).join('.') };
}
// centangTimpa baru muncul setelah server bilang namanya sudah dipakai.
function centangTimpa() {
  const c = h('input', { type: 'checkbox', name: 'timpa' }), el = h('label.centang', { hidden: true }, c, h('span', null, 'Ganti rekaman DNS yang lama', h('small', null, 'Alamat itu tidak lagi menuju ke tempat yang lama.')));
  return { el, nilai: () => (!el.hidden && c.checked) || undefined, coba: async (f) => { try { return await f(); } catch (e) { if (/ganti rekaman lama/.test(e.message)) el.hidden = false; throw e; } } };
}

// siapkanBuka menyusun isian yang sama untuk lembar dan wizard. kirim mengembalikan tugasnya. Di wizard belum ada halaman yang bisa dituju.
export async function siapkanBuka(awal = {}) {
  const ke = (alamat, teks) => !awal.wizard && h('a', { href: alamat }, teks);
  const d = await ambil('alamat', 3000), [a, c, z] = await Promise.all([coba(ambil('aplikasi', 10000)), coba(ambil('container', 10000)), d.tersambung ? coba(ambil('domain', 20000)) : {}]);
  const aktif = (z.domain || []).filter((x) => x.keadaan === 'aktif'), daftar = [];
  for (const x of a.aplikasi || []) if (x.port > 0) daftar.push([`aplikasi/${x.nama}`, `Aplikasi ${x.nama}, port ${x.port}`]);
  for (const x of c.container || []) for (const p of x.port) { const m = p.match(/^(\d+):\d+\/tcp$/); if (m) daftar.push([`container/${x.nama}/${m[1]}`, `Container ${x.nama}, port ${m[1]}`]); }
  daftar.push(['panel', 'Panel ini'], ['port', 'Port lain di STB']);
  const dari = awal.tujuan && daftar.find(([k]) => (k + '/').startsWith([awal.tujuan, awal.nama].filter(Boolean).join('/') + '/'))?.[0];
  const tujuan = pilih({ name: 'tujuan' }, daftar, dari || daftar[0][0]), port = kolom({ name: 'port', inputmode: 'numeric', maxlength: 5, placeholder: '3000' }), rPort = ruang('Port', port, 'Harus sudah ada program yang menjawab di port ini.');
  const urai = () => { const [t, nama, p] = tujuan.value.split('/'); return { tujuan: t, nama, port: Number(t === 'port' ? port.value.trim() : p) || undefined }; };
  const usul = () => { const u = urai(); return u.tujuan === 'port' ? '' : u.nama ? namaDNS(u.nama) : 'panel'; };
  const host = isianHost('Alamat', aktif, usul(), 'Huruf, angka, dan tanda hubung.'), timpa = centangTimpa(), pesan = h('div');
  let terisi = host.depan.value, cara = aktif.length && !awal.cepat ? 'tetap' : 'cepat';
  const caranya = radio('cara', 'Alamatnya', [['tetap', 'Domain sendiri', 'Alamat tetap, dan tetap terbuka setelah STB dinyalakan ulang.'], ['cepat', 'Alamat sementara', 'Nama acak dari Cloudflare untuk mencoba. Tertutup sendiri paling lama 24 jam.']], cara);
  const susun = () => {
    const u = urai();
    if (host.depan.value === terisi) host.depan.value = terisi = usul();
    rPort.hidden = u.tujuan !== 'port';
    host.el.hidden = cara !== 'tetap';
    pesan.replaceChildren(u.tujuan !== 'panel' ? h('p.redup', null, 'Siapa pun yang tahu alamatnya bisa membukanya. Kalau isinya pribadi, pastikan ada halaman masuknya sendiri.')
      : info.sandi_kuat ? h('p.redup', null, 'Halaman masuk panel bisa dibuka siapa saja, jadi keamanannya bergantung pada sandi panel.')
        : h('div.galat', null, ikon('awas'), h('span', null, 'Sandi panel minimal 12 huruf sebelum bisa dibuka ke internet. ', ke('#/pengaturan', 'Ganti sandi'))));
  };
  tujuan.addEventListener('change', susun);
  caranya.addEventListener('change', (e) => { cara = e.target.value; susun(); });
  susun();
  const tanpa = !d.tersambung ? ['Dengan Cloudflare tersambung, alamatnya bisa tetap memakai domain sendiri. ', ke('#/domain/sambung', 'Sambungkan')]
    : z.gagal ? [z.gagal] : !aktif.length && ['Belum ada domain yang aktif di Cloudflare, jadi yang bisa dipakai baru alamat sementara. ', ke('#/dns', 'Buka daftar domain')];
  return {
    d, aktif,
    isi: [aktif.length > 0 ? caranya : h('p.redup', null, 'Alamatnya nama acak dari Cloudflare, untuk mencoba. Tertutup sendiri paling lama 24 jam. ', tanpa), ruang('Yang dibuka', tujuan), rPort, aktif.length > 0 && host.el, timpa.el, pesan],
    kirim: () => {
      const u = urai();
      if (u.tujuan === 'port' && !u.port) throw new Error('Isi port-nya dulu.');
      return cara === 'cepat' ? minta('POST', 'tunnel/cepat', u) : timpa.coba(() => minta('POST', 'alamat', { ...u, host: host.nilai(), timpa: timpa.nilai() }));
    },
  };
}

export function bukaInternet(awal, tutup) {
  const L = lembar('Buka ke internet', { tutup, keras: true });
  L.isi(memuat());
  siapkanBuka(awal).then((b) => L.hidup && L.isi(formulir(b.isi, async () => { pantau(await b.kirim()); L.tutup(); }, 'Buka', { kaki: L.kaki }))).catch((e) => L.isi(kotakGalat(e.message)));
  return L;
}

// barisInternet adalah baris di rincian aplikasi dan container.
export function barisInternet(d, tujuan, nama) {
  if (d.gagal) return null;
  const l = [...d.alamat, d.cepat?.alamat].filter((a) => a?.host && a.tujuan === tujuan && a.nama === nama);
  return [h('dt', null, 'Dari internet'), h('dd', null, l.length ? h('ul', null, l.map((a) => h('li', { kunci: a.host }, tautanLuar(a.host)))) : tombol('Buka ke internet', () => bukaInternet({ tujuan, nama }), { ikon: 'domain', jenis: 'ringkas' }))];
}

async function lepas(e, a) {
  const t = e.currentTarget;
  if (await tanya({ judul: `Lepas ${a.host}?`, isi: `Alamatnya langsung tertutup dan rekaman DNS-nya dihapus. ${a.tujuan === 'panel' ? 'Panel tetap bisa dibuka dari jaringan rumah.' : 'Yang berjalan di STB tidak berubah.'}` + (info.dari_internet && location.hostname === a.host ? ' Kamu sedang memakai alamat ini, jadi panel tidak bisa dibuka lagi dari luar rumah.' : ''), ya: 'Lepas alamat', jenis: 'bahaya' })) {
    await kirimLalu({ currentTarget: t }, () => minta('DELETE', 'alamat/' + en(a.host)));
  }
}

const kataTunnel = { jalan: 'Tersambung', menyambung: 'Sedang menyambung', berhenti: 'Berhenti', gagal: 'Gagal tersambung' };
const statusTunnel = (k) => status({ menyambung: 'sibuk' }[k.keadaan] || k.keadaan, kataTunnel[k.keadaan] || k.keadaan);

const domain = {
  judul: 'Domain', ikon: 'domain', jeda: 10000,
  muat: () => ambil('alamat', 2000),
  tampil: ({ tersambung, akun, alamat: l, tunnel: k, cloudflared, cepat }) => [
    kepala('Domain', tersambung && h('a.tombol.utama', { href: '#/domain/baru' }, ikon('tambah'), 'Buka ke internet')),
    pilahDomain('domain'),
    !tersambung ? h('div', { kunci: 'kosong' }, belumSambung('Buka aplikasi dari mana saja', 'Beri aplikasi alamat sendiri seperti kasir.contoh.com, gratis lewat Cloudflare. Tidak perlu IP publik, tidak ada port yang dibuka di router, dan HTTPS-nya otomatis.', !cepat && tombol('Coba dulu tanpa akun', () => bukaInternet({ cepat: true }))))
      : l.length ? h('ul.daftar.kotak', { kunci: 'alamat' }, l.map((a) => h('li', { kunci: a.host }, h('div.utama-baris', null, h('a.nama.luar', { href: 'https://' + a.host, target: '_blank', rel: 'noopener' }, a.host, ikon('luar')), h('div.ket', null, h('span', null, namaTujuan(a)))),
        h('div.kanan', null, tombol('Lepas', (e) => lepas(e, a), { jenis: 'ringkas', 'aria-label': 'Lepas ' + a.host })))))
        : h('div', { kunci: 'kosong' }, kosong('Belum ada yang dibuka ke internet', 'Pilih aplikasi, container, atau panel ini, lalu beri alamat di domain kamu.', h('a.tombol.utama', { href: '#/domain/baru' }, 'Buat alamat pertama'))),
    (cepat || tersambung) && h('section.bagian', { kunci: 'cepat' }, h('div.judul', null, h('h2', null, 'Alamat sementara'), !cepat && tombol('Buka', () => bukaInternet({ cepat: true }), { jenis: 'ringkas', 'aria-label': 'Buka alamat sementara' })), cepat
      ? h('ul.daftar.kotak', null, h('li', null, h('div.utama-baris', null, cepat.keadaan.host ? h('a.nama.luar', { href: 'https://' + cepat.keadaan.host, target: '_blank', rel: 'noopener' }, cepat.keadaan.host, ikon('luar')) : h('span.nama', null, 'Menunggu alamat'),
        h('div.ket', null, statusTunnel(cepat.keadaan), h('span', null, namaTujuan(cepat.alamat)), h('span', null, 'tertutup sendiri paling lama 24 jam'))),
      h('div.kanan', null, tombol('Tutup', (e) => kirimLalu(e, () => minta('DELETE', 'tunnel/cepat')), { jenis: 'ringkas', 'aria-label': 'Tutup alamat sementara' }))))
      : h('p.antara', null, 'Untuk menunjukkan sesuatu sebentar tanpa mengatur domain. Namanya acak dan tertutup sendiri paling lama 24 jam.')),
    tersambung && h('section.bagian', { kunci: 'akun' }, h('div.judul', null, h('h2', null, 'Cloudflare')), h('div.kotak.isi-kotak', null,
      h('dl.rinci', { gaya: { 'margin-top': '0' } }, h('dt', null, 'Akun'), h('dd', null, akun),
        h('dt', null, 'Tunnel'), h('dd', null, l.length ? [statusTunnel(k), k.keadaan === 'jalan' && h('div.kecil.redup', null, `${k.sambungan} jalur ke Cloudflare, ${ukuran(k.memori)} RAM, CPU ${persen(k.cpu_persen)}`)] : 'menyala saat ada alamat pertama'),
        cloudflared && [h('dt', null, 'cloudflared'), h('dd', null, cloudflared)]),
      h('div.deret', { gaya: { 'margin-top': '1rem' } }, l.length > 0 && tombol('Sambungkan ulang', (e) => ulangTunnel(e, false), { ikon: 'ulang' }), cloudflared && tombol('Perbarui cloudflared', (e) => ulangTunnel(e, true), { ikon: 'unduh' }), cloudflared && tombol('Log', () => logTunnel(l.length === 0), { ikon: 'log' }),
        h('a.tombol', { href: '#/domain/sambung' }, 'Ganti token'), tombol('Putuskan', (e) => putuskan(e, l), { jenis: 'hapus' })))),
  ],
  lembar: (kunci, tutup) => (kunci === 'sambung' ? lembarSambung(tutup) : bukaInternet({}, tutup)), // yang lain: baru
};

const ulangTunnel = (e, perbarui) => kerjakan(e.currentTarget, async () => pantau(await minta('POST', 'tunnel/ulang', { perbarui })));
function logTunnel(cepat) {
  const L = lembar('Log cloudflared');
  L.hidupkan(async () => h('section.bagian', { gaya: { 'margin-top': '0' } }, kotakLog((await minta('GET', `tunnel/log?baris=300&cepat=${cepat}`)).log, 'Log cloudflared')), 5000);
}
async function putuskan(e, l) {
  const t = e.currentTarget;
  if (await tanya({ judul: 'Putuskan Cloudflare?', isi: (l.length ? `${l.length} alamat publik langsung tertutup. ` : '') + 'Rekaman DNS, tunnel, dan sertifikat yang dibuat panel ini dihapus, lalu tokennya dilupakan. DNS lain di domain kamu tidak disentuh.', ya: 'Putuskan', jenis: 'bahaya' })) {
    await kirimLalu({ currentTarget: t }, () => minta('DELETE', 'cloudflare'));
  }
}

// ---- DNS ----

const kataDomain = { aktif: ['jalan', 'Aktif'], menunggu: ['awas', 'Menunggu name server'], pindah: ['gagal', 'Sudah pindah dari Cloudflare'], dijeda: ['berhenti', 'Dijeda'] };
const statusDomain = (z) => status(...(kataDomain[z.keadaan] || ['berhenti', z.keadaan]));

const dns = {
  judul: 'DNS', induk: 'domain', jeda: 30000,
  muat: async () => { const d = await ambil('alamat', 10000); return { d, z: d.tersambung ? (await ambil('domain', 5000)).domain : [] }; },
  tampil: ({ d, z }) => [
    kepala('Domain', d.tersambung && h('a.tombol.utama', { href: '#/dns/tambah' }, ikon('tambah'), 'Tambah domain')),
    pilahDomain('dns'),
    !d.tersambung ? belumSambung('Atur DNS domain dari sini', 'Arahkan domain dan subdomain ke mana saja lewat DNS gratis Cloudflare, tanpa membuka dasbornya.')
      : z.length ? h('ul.daftar.kotak', null, z.map((x) => h('li', { kunci: x.nama }, h('div.utama-baris', null, h('a.nama', { href: '#/dns/' + en(x.nama) }, x.nama), h('div.ket', null, statusDomain(x), x.paket && h('span', null, x.paket))), ikon('kanan'))))
        : kosong('Belum ada domain', 'Tambahkan domain yang sudah kamu beli. Rekaman DNS lamanya ikut disalin.', h('a.tombol.utama', { href: '#/dns/tambah' }, 'Tambah domain')),
  ],
  lembar: (kunci, tutup) => (kunci === 'tambah' ? lembarDomainBaru(tutup) : lembarDNS(kunci, tutup)),
};

function lembarDomainBaru(tutup) {
  const L = lembar('Tambah domain', { tutup, keras: true }), nama = kolom({ name: 'domain', placeholder: 'contoh.com', inputmode: 'url', maxlength: 253 });
  L.isi(formulir([ruang('Domain', nama, 'Domain yang sudah kamu beli, di mana pun belinya. Masuk ke paket gratis Cloudflare.'),
    h('p.redup', null, 'Rekaman DNS yang lama disalin dulu. Setelah itu name server-nya kamu ganti di tempat membeli domain, dan panel menunjukkan isinya.')], async () => {
    const n = nama.value.trim().toLowerCase().replace(/^https?:\/\//, '').replace(/\/.*$/, '');
    if (!n) throw new Error('Isi nama domainnya dulu.');
    pantau(await minta('POST', 'domain', { domain: n }), (x) => { if (x.keadaan !== 'gagal' && location.hash === '#/dns') location.hash = '#/dns/' + en(n); });
    L.tutup();
  }, 'Tambah', { kaki: L.kaki }));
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
        h('p', { gaya: { margin: '.5rem 0 .75rem' } }, 'Buka tempat kamu membeli domain, lalu ganti name server-nya menjadi dua ini:'),
        h('div.kunci-nilai', null, z.name_server.map((n) => salin(n, 'Salin ' + n))),
        z.name_server_lama?.length > 0 && h('p.kecil.redup', { gaya: { 'margin-top': '.5rem' } }, 'Yang diganti: ' + z.name_server_lama.join(', ')),
        h('div.deret', { gaya: { 'margin-top': '.75rem', 'align-items': 'center' } }, tombol('Sudah diganti, cek', (e) => kerjakan(e.currentTarget, async () => { const r = await minta('POST', `domain/${en(nama)}/periksa`); segarkan(); kabar(r.domain.keadaan === 'aktif' ? 'selesai' : 'jalan', r.pesan); L.segarkan(); }), { ikon: 'ulang' }))]),
      aktif && https !== null && h('label.centang', { kunci: 'https-' + https }, h('input', { type: 'checkbox', checked: https, onchange: paksa }), h('span', null, 'Selalu pakai HTTPS', h('small', null, 'Pengunjung yang membuka http:// langsung dialihkan. Berlaku untuk semua situs di domain ini yang lewat Cloudflare.'))),
      h('section.bagian', { kunci: 'dns' }, h('div.judul', null, h('h3', null, `Rekaman DNS (${l.length})`), tombol('Tambah', () => isianDNS(nama, null, L), { ikon: 'tambah', jenis: 'ringkas' })),
        l.length ? h('ul.daftar.kotak.dns', null, l.map((r) => h('li', { kunci: r.id }, h('div.utama-baris', null, h('span.jenis', null, r.jenis), r.bisa_ubah && !r.dipakai ? h('button.nama.tekan', { type: 'button', onclick: () => isianDNS(nama, r, L) }, pendek(r.nama, nama)) : h('span.nama', null, pendek(r.nama, nama)),
          h('div.ket', null, h('span.potong', null, r.isi), r.proxy && h('span', null, 'lewat Cloudflare'), r.dipakai && h('span', null, r.dipakai === 'alamat' ? 'milik alamat publik' : 'milik sertifikat SSL')))),
        ))
          : h('p.redup', null, 'Belum ada rekaman. Untuk membuka aplikasi di STB, pakai Buka ke internet; rekamannya dibuatkan.')),
    ];
  });
  return L;
}

const isiJenis = {
  A: ['Alamat IPv4', '203.0.113.10', 'Alamat server tujuan.'], AAAA: ['Alamat IPv6', '2001:db8::10', 'Alamat server tujuan.'], CNAME: ['Nama tujuan', 'tujuan.contoh.com', 'Mengikuti alamat nama lain.'],
  TXT: ['Teks', 'v=spf1 -all', 'Untuk verifikasi domain dan pengaturan email.'], MX: ['Server email', 'mail.contoh.com', 'Tempat email untuk domain ini dikirim.'],
};
function isianDNS(domainnya, r, induk) {
  const L = lembar(r ? `Ubah ${r.jenis} ${pendek(r.nama, domainnya)}` : 'Tambah rekaman DNS', { keras: true });
  const jenis = pilih({ name: 'jenis' }, Object.keys(isiJenis).map((k) => [k, k]), r?.jenis || 'A'), nama = kolom({ name: 'nama', placeholder: 'www', maxlength: 253 });
  const isi = kolom({ name: 'isi', nilai: r?.isi ?? '', maxlength: 2000 }), rIsi = ruang('Isi', isi, ' '), proxy = h('input', { type: 'checkbox', name: 'proxy', checked: r ? r.proxy : true });
  const rProxy = h('label.centang', null, proxy, h('span', null, 'Lewat Cloudflare', h('small', null, 'HTTPS otomatis dan IP aslinya tersembunyi. Matikan untuk SSH, email, dan alamat jaringan rumah.')));
  const ttl = pilih({ name: 'ttl' }, [...new Set([1, 300, 3600, 86400, r?.ttl || 1])].sort((a, b) => a - b).map((n) => [n, n === 1 ? 'Otomatis' : n % 3600 ? `${Math.round(n / 60)} menit` : `${n / 3600} jam`]), r?.ttl || 1);
  const utama = kolom({ name: 'prioritas', inputmode: 'numeric', maxlength: 5, nilai: r?.prioritas ?? 10 }), rUtama = ruang('Prioritas', utama, 'Angka yang lebih kecil didahulukan.'), catatan = kolom({ name: 'catatan', nilai: r?.catatan || '', maxlength: 100, autocapitalize: 'sentences' });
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
  L.isi(formulir([!r && [h('div.dua.rapat', null, ruang('Jenis', jenis), ruang('Nama', nama, `@ untuk ${domainnya} sendiri.`))], rIsi, rUtama, rProxy, h('details.lanjut', null, h('summary', null, 'Pengaturan lanjutan'), h('div.isian', null, ruang('Disimpan selama', ttl, 'Lama perangkat lain mengingat isinya. Yang lewat Cloudflare selalu otomatis.'), ruang('Catatan', catatan)))], async () => {
    if (!r && !nama.value.trim()) throw new Error('Isi namanya dulu, atau @ untuk domainnya sendiri.');
    if (!isi.value.trim()) throw new Error('Isinya belum diisi.');
    const x = { isi: isi.value.trim(), proxy: rProxy.hidden ? undefined : proxy.checked, ttl: Number(ttl.value), prioritas: jenis.value === 'MX' ? Number(utama.value) || 0 : undefined, catatan: catatan.value.trim() };
    selesai(await (r ? minta('PUT', `domain/${en(domainnya)}/dns/${r.id}`, x) : minta('POST', `domain/${en(domainnya)}/dns`, { ...x, jenis: jenis.value, nama: nama.value.trim() })));
  }, r ? 'Simpan' : 'Tambah', { kaki: (t) => L.kaki(r && tombol('Hapus', async (e) => {
    const b = e.currentTarget;
    if (await tanya({ judul: `Hapus ${r.jenis} ${pendek(r.nama, domainnya)}?`, isi: 'Yang memakai nama ini tidak bisa dibuka lagi setelah rekamannya hilang.', ya: 'Hapus rekaman', jenis: 'bahaya' })) await kerjakan(b, async () => selesai(await minta('DELETE', `domain/${en(domainnya)}/dns/${r.id}`)));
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
      kepala('Domain', buat && h('a.tombol.utama', { href: '#/ssl/baru' }, ikon('tambah'), 'Buat sertifikat')),
      pilahDomain('ssl'),
      h('ul.periksa.kotak', { kunci: 'kini' }, h('li' + (info.tepercaya ? '' : '.awas'), null, ikon(info.tepercaya ? 'cek' : 'awas'), h('strong', null, info.tepercaya ? 'Panel ini terbuka lewat HTTPS yang tepercaya' : aman ? 'Terenkripsi, tapi browser memberi peringatan' : 'Panel ini sedang dibuka tanpa HTTPS'),
        h('p', null, info.tepercaya ? `Sertifikat ${location.hostname} diterima semua browser.` : !port_https ? 'HTTPS untuk jaringan rumah dimatikan saat panel ini dijalankan. Alamat publik tetap memakai HTTPS.' : tepat ? ['Pakai alamat ini supaya sambungannya terenkripsi: ', h('a', { href: tepat.alamat }, tepat.alamat.replace('https://', ''))] : 'Beri panel nama di domain kamu. IP seperti ' + (info.ip || '192.168.1.10') + ' tidak bisa mendapat sertifikat yang dipercaya browser.'))),
      h('section.bagian', { kunci: 'rumah' }, h('div.judul', null, h('h2', null, 'Panel dari jaringan rumah')),
        rumah.length ? h('ul.daftar.kotak', null, rumah.map((x) => h('li', { kunci: x.host }, h('div.utama-baris', null, h('a.nama', { href: '#/ssl/' + en(x.host) }, x.host), h('div.ket', null, x.berlaku ? status('jalan', 'Berlaku sampai ' + tanggal(x.habis)) : status('gagal', 'Tidak berlaku'), h('span', null, x.penerbit), x.galat && h('span', null, 'belum bisa diperpanjang'))), ikon('kanan'))))
          : tersambung ? kosong('Belum ada nama untuk panel', 'Misalnya stb.contoh.com yang menuju ke IP rumah STB. Sertifikatnya gratis dari Let\'s Encrypt dan diperpanjang sendiri.', buat && h('a.tombol.utama', { href: '#/ssl/baru' }, 'Buat sertifikat'))
            : belumSambung('Buka panel tanpa peringatan browser', 'Panel mendapat nama di domain kamu dan sertifikat gratis dari Let\'s Encrypt yang diperpanjang sendiri.')),
      publik.length > 0 && h('section.bagian', { kunci: 'publik' }, h('div.judul', null, h('h2', null, 'Alamat publik')), h('ul.daftar.kotak', null, publik.map((x) => h('li', { kunci: x.host }, h('div.utama-baris', null, h('span.nama', null, x.host),
        h('div.ket', null, x.berlaku ? status('jalan', 'Berlaku sampai ' + tanggal(x.habis)) : status('sibuk', 'Belum siap'), h('span', null, x.berlaku ? `${x.penerbit}, diurus Cloudflare` : x.galat)))))),
      ),
    ];
  },
  lembar: (kunci, tutup) => (kunci === 'baru' ? lembarSSLBaru(tutup) : lembarSSL(kunci, tutup)),
};

const bantuRouter = 'Kalau alamatnya tidak ditemukan dari HP atau PC, router mungkin menolak nama yang menuju ke IP rumah. Izinkan domainnya di setelan DNS router, atau pakai DNS 1.1.1.1 di perangkat itu.';

function lembarSSLBaru(tutup) {
  const L = lembar('Buat sertifikat panel', { tutup, keras: true });
  L.isi(memuat());
  ambil('domain', 20000).then(({ domain: z }) => {
    if (!L.hidup) return;
    const aktif = z.filter((x) => x.keadaan === 'aktif');
    if (!aktif.length) return L.isi(h('p', null, 'Belum ada domain yang aktif di Cloudflare. Tambahkan domainnya dulu, atau selesaikan penggantian name server-nya.'), h('p', { gaya: { 'margin-top': '1rem' } }, h('a.tombol.utama', { href: '#/dns' }, 'Buka daftar domain')));
    const host = isianHost('Nama panel', aktif, 'stb', `Menuju ke ${info.ip || 'IP rumah STB'}, jadi hanya bisa dibuka dari jaringan rumah.`), timpa = centangTimpa();
    L.isi(formulir([host.el, timpa.el,
      h('label.centang', null, h('input', { type: 'checkbox', name: 'setuju' }), h('span', null, 'Saya setuju dengan ', h('a', { href: 'https://letsencrypt.org/repository/', target: '_blank', rel: 'noopener' }, 'syarat layanan Let\'s Encrypt'))),
      h('p.redup', null, 'Butuh sekitar satu menit. ' + bantuRouter)], async (f) => {
      if (!f.has('setuju')) throw new Error('Let\'s Encrypt meminta syarat layanannya disetujui dulu.');
      pantau(await timpa.coba(() => minta('POST', 'ssl', { host: host.nilai(), timpa: timpa.nilai() })));
      L.tutup();
    }, 'Buat sertifikat', { kaki: L.kaki }));
  }).catch((e) => L.isi(kotakGalat(e.message)));
  return L;
}

function lembarSSL(nama, tutup) {
  const L = lembar(nama, { tutup });
  L.hidupkan(async () => {
    const x = (await ambil('ssl', 20000)).rumah.find((y) => y.host === nama);
    if (!x) throw Object.assign(new Error('Sertifikat ini sudah tidak ada.'), { status: 404 });
    return [
      h('div.deret', null, x.berlaku && h('a.tombol.utama', { href: x.alamat }, ikon('luar'), 'Pindah ke alamat ini'), tombol('Perpanjang sekarang', (e) => kerjakan(e.currentTarget, async () => pantau(await minta('POST', `ssl/${en(nama)}/perbarui`), () => L.hidup && L.segarkan())), { ikon: 'ulang' }), tombol('Hapus', async (e) => {
        const t = e.currentTarget;
        if (await tanya({ judul: `Hapus sertifikat ${nama}?`, isi: 'Nama dan sertifikatnya dihapus. Panel tetap bisa dibuka lewat IP-nya.' + (location.hostname === nama ? ' Kamu sedang memakai nama ini, jadi setelahnya buka panel lewat IP.' : ''), ya: 'Hapus sertifikat', jenis: 'bahaya' })) await kirimLalu({ currentTarget: t }, () => minta('DELETE', 'ssl/' + en(nama)), L.tutup);
      }, { ikon: 'hapus', jenis: 'hapus' })),
      x.galat && h('div.galat', { gaya: { 'margin-top': '1rem' } }, ikon('awas'), h('span', null, 'Percobaan terakhir memperpanjang gagal: ' + x.galat + '. Dicoba lagi sendiri tiap 6 jam.')),
      h('dl.rinci', null, h('dt', null, 'Alamat'), h('dd', null, h('a', { href: x.alamat }, x.alamat)), h('dt', null, 'Menuju'), h('dd', null, x.ip + ', mengikuti kalau IP STB berubah'), h('dt', null, 'Berlaku'), h('dd', null, x.berlaku ? 'sampai ' + tanggal(x.habis) + ', diperpanjang sendiri sebulan sebelumnya' : 'tidak'), h('dt', null, 'Penerbit'), h('dd', null, x.penerbit)),
      h('p.kecil.redup', { gaya: { 'margin-top': '1.25rem' } }, bantuRouter),
    ];
  });
  return L;
}

export const halamanDomain = { domain, dns, ssl };
export const alamatPanel = () => (info.tepercaya ? location.origin : `http://${alamatDB()}:${info.port_http}`);
