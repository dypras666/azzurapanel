// Wizard penyiapan: dari sandi pertama sampai server berisi sesuatu. Selain sandi, semua langkah boleh dilewati.
import { angka, h, ikon, tombol, ukuran } from './dom.js';
import { alamatDB, coba, en, gambarSTB, hidup } from './bagian.js';
import { caraSambung } from './database.js';
import { alamatPanel, sambungCloudflare, siapkanBuka } from './domain.js';
import { formulir, ikuti, info, kenali, kerjakan, kolom, kolomSandi, kotakGalat, memuat, minta, pilih, radio, ruang, salin } from './inti.js';
import { biayaBagian, kelompokBagian } from './plugin.js';

// Isi ketiga: bagian panel pemilik langkahnya. Langkah dilewati kalau semua bagian itu mati.
const semuaLangkah = [['sandi', 'Sandi panel'], ['fitur', 'Fitur'], ['cek', 'Cek STB'], ['cadangan', 'Cadangan harian', ['database']], ['pertama', 'Isi pertama', ['aplikasi', 'database']], ['luar', 'Akses dari luar', ['domain']], ['sambung', 'API dan MCP'], ['selesai', 'Selesai']];
const berlaku = ([, , bagian]) => !bagian || bagian.some(hidup);
const ingat = (v) => { try { if (v) sessionStorage.setItem('panduan', v); else sessionStorage.removeItem('panduan'); } catch { /* mulai dari awal kalau dimuat ulang */ } };
const teringat = () => { try { return sessionStorage.getItem('panduan'); } catch { return null; } };

export function panduan(siap, selesai) {
  const badan = h('section.panduan-isi', { tabindex: '-1' }), kaki = h('footer.panduan-kaki'), langkah = h('ol.langkah'), maju = h('div.panduan-maju', { role: 'progressbar', 'aria-label': 'Kemajuan panduan', 'aria-valuemin': 1 }), hitung = h('span');
  const lewati = h('button.tombol.polos.ringkas', { type: 'button', onclick: (e) => tutup(e) }, 'Lewati panduan');
  const el = h('main.panduan', null,
    h('aside.panduan-sisi', null, h('div.merek', null, h('img', { src: '/ikon.svg', alt: '', width: 28, height: 28 }), 'AzzuraPanel'), gambarSTB(), langkah),
    h('div.panduan-badan', null, h('header.panduan-atas', null, h('img', { src: '/ikon.svg', alt: '', width: 24, height: 24 }), hitung, lewati), maju, badan, kaki));

  const tutup = (e) => kerjakan(e.currentTarget, async () => { await minta('POST', 'panduan'); ingat(null); await selesai(); });
  const P = {
    ke: (id) => {
      id = semuaLangkah.slice(semuaLangkah.findIndex(([k]) => k === id)).find(berlaku)[0];
      const urutan = semuaLangkah.filter(berlaku), n = urutan.findIndex(([k]) => k === id), nyata = siap ? n : 0;
      if (siap) ingat(id);
      langkah.replaceChildren(...urutan.map(([k, t], i) => h('li' + (i < nyata ? '.sudah' : ''), { 'aria-current': i === nyata && 'step' }, h('span.nomor', { 'aria-hidden': 'true' }, i < nyata ? ikon('cek') : i + 1), t)));
      maju.replaceChildren(...urutan.map((_, i) => h('i' + (i <= nyata ? '.sudah' : ''))));
      maju.setAttribute('aria-valuenow', nyata + 1);
      maju.setAttribute('aria-valuemax', urutan.length);
      hitung.textContent = `Langkah ${nyata + 1} dari ${urutan.length}`;
      lewati.hidden = !siap || id === 'selesai';
      document.title = urutan[nyata][1] + ' · Penyiapan AzzuraPanel';
      P.kaki();
      isiLangkah[id](P);
      if (siap) { badan.focus({ preventScroll: true }); scrollTo(0, 0); }
    },
    mundur: () => { const l = semuaLangkah.filter(berlaku); P.ke(l[l.findIndex(([k]) => k === teringat()) - 1]?.[0] || 'fitur'); },
    isi: (judul, antar, ...x) => badan.replaceChildren(...[h('h1', null, judul), antar && h('p.antar', null, antar), ...x.flat()].filter(Boolean)),
    // kaki berisi tombol Kembali di kiri dan langkah berikutnya di kanan.
    kaki: (...t) => kaki.replaceChildren(...[siap && !['fitur', 'selesai'].includes(teringat()) && tombol('Kembali', () => P.mundur()), h('span'), ...t].filter(Boolean)),
    selesai, tutup,
  };
  const awal = teringat();
  P.ke(siap ? (semuaLangkah.some(([k]) => k === awal && k !== 'sandi') ? awal : 'fitur') : 'sandi');
  return el;
}

const isiLangkah = {
  sandi: (P) => {
    // Alamat dari pemasang membawa kodenya di belakang tanda pagar. Bagian itu tidak pernah dikirim browser ke server.
    const dari = location.hash.match(/^#kode=(\d{4})-?(\d{4})$/), kode = kolom({ name: 'kode', inputmode: 'numeric', maxlength: 9, placeholder: '8 angka', nilai: dari ? `${dari[1]}-${dari[2]}` : '' }), sandi = kolomSandi({ name: 'sandi', autocomplete: 'new-password' });
    if (dari) history.replaceState(null, '', location.pathname);
    P.isi('Siapkan AzzuraPanel', 'Buat sandi dulu supaya hanya kamu yang bisa membuka panel ini.', formulir([
      ruang('Kode awal', kode, dari ? 'Sudah terisi dari alamat yang kamu buka.' : h('span', null, 'Bukti bahwa STB ini milikmu. Tampil di akhir pemasangan, atau jalankan ', h('code', null, 'azzurapanel kode'), ' di STB.')),
      h('input', { type: 'text', name: 'nama', autocomplete: 'username', value: 'admin', hidden: true }),
      ruang('Sandi baru', sandi, 'Minimal 8 huruf atau angka. Pakai 12 atau lebih kalau panel ini mau dibuka dari luar rumah.')], async () => {
      await minta('POST', 'siapkan', { kode: kode.value, sandi: sandi.value });
      ingat('fitur');
      await P.selesai();
    }, 'Simpan dan lanjut', { kaki: P.kaki }));
    setTimeout(() => (dari ? sandi : kode).focus(), 0);
  },

  fitur: async (P) => {
    const judul = 'Pilih yang mau dipakai', lanjut = () => P.ke('cek');
    P.isi(judul, null, memuat());
    const d = await coba(minta('GET', 'modul'));
    if (d.gagal) return void (P.isi(judul, null, kotakGalat(d.gagal, () => P.ke('fitur'))), P.kaki(tombol('Lanjut', lanjut, { jenis: 'utama' })));
    // Saran hanya dicentang pada penyiapan pertama. Setelah itu yang tercentang adalah yang sedang menyala.
    const l = d.modul, saran = info.panduan ? ['aplikasi', 'database', 'domain', 'optimasi', 'pembaruan', 'firewall'] : [], total = h('p.kecil', { role: 'status', gaya: { flex: '100 1 0' } });
    const kotak = Object.fromEntries(l.map((m) => [m.id, h('input', { type: 'checkbox', name: m.id, checked: m.aktif || saran.includes(m.id) })]));
    const hitung = () => {
      const dipilih = l.filter((m) => kotak[m.id].checked), disk = dipilih.reduce((n, m) => n + (m.terpasang ? 0 : m.disk_mb), 0), ram = dipilih.reduce((n, m) => n + m.ram_mb, 0);
      total.replaceChildren('Total ', h('strong', null, `+${ukuran(disk * 1048576)}`), ' penyimpanan', ...(ram ? [', sekitar ', h('strong', null, ukuran(ram * 1048576)), ' RAM'] : []));
    };
    const f = formulir([kelompokBagian.map(([k, t]) => h('fieldset.ruang', null, h('legend', null, t), l.filter((m) => m.kelompok === k).map((m) => h('label.pilihan', null, kotak[m.id], h('span', null, m.nama),
      h('small', null, ketFitur[m.id] || m.ket), h('small', null, [m.aktif && 'sudah menyala', biayaBagian(m)].filter(Boolean).join(', '))))))], async () => {
      const baru = l.filter((m) => kotak[m.id].checked && !m.aktif).map((m) => m.id), galat = [];
      if (baru.length) {
        const t = await minta('POST', 'modul', { modul: baru });
        const x = await kerjakanTugas(P, t, 'Menyiapkan fitur', l.some((m) => baru.includes(m.id) && !m.terpasang) ? 'Yang belum ada diunduh dulu, jadi bisa beberapa menit. Biarkan halaman ini terbuka.' : 'Sebentar saja.').catch((e) => ({ keadaan: 'gagal', galat: e.message }));
        if (!x) return;
        if (x.keadaan === 'gagal') galat.push(x.galat);
      }
      for (const m of l) if (m.aktif && !kotak[m.id].checked) await minta('POST', `modul/${m.id}/matikan`).catch((e) => galat.push(`${m.nama}: ${e.message}`));
      await kenali();
      if (!galat.length) return lanjut();
      P.isi('Ada yang belum berhasil', 'Bisa dicoba lagi sekarang, atau nanti di halaman Plugin.', galat.map((g) => kotakGalat(g)));
      P.kaki(tombol('Coba lagi', () => P.ke('fitur')), tombol('Lanjut', lanjut, { jenis: 'utama' }));
    }, 'Lanjut', { kaki: (t) => P.kaki(total, t) }); // totalnya di kaki, jadi terlihat terus di HP
    f.addEventListener('change', hitung);
    hitung();
    P.isi(judul, 'Yang tidak dipilih tidak dipasang dan tidak memakai RAM. Semuanya bisa diubah nanti di halaman Plugin.', f);
  },

  cek: (P) => {
    const periksa = async () => {
      P.isi('Cek STB dulu', 'Memastikan semua bagian yang dibutuhkan server sudah siap.', memuat('Memeriksa'));
      P.kaki(tombol('Lanjut', () => P.ke('cadangan'), { jenis: 'utama' }));
      const [s, m, c, b] = await Promise.all([['sistem'], ['mariadb', 'database'], ['container', 'container'], ['bun', 'aplikasi']].map(([x, bagian]) => (!bagian || hidup(bagian) ? coba(minta('GET', x)) : null))), l = [];
      const tambah = (ok, judul, ket, aksi) => l.push(h('li' + (ok ? '' : '.awas'), null, ikon(ok ? 'cek' : 'awas'), h('strong', null, judul), h('p', null, ket), aksi));
      if (s.gagal) tambah(false, 'Keadaan STB tidak terbaca', s.gagal);
      else {
        const lega = s.ram.total - s.ram.terpakai, d = s.disk[0], sisa = d ? d.total - d.terpakai : 0;
        tambah(lega > 3e8, `RAM ${ukuran(s.ram.total)}`, lega > 3e8 ? `${ukuran(lega)} masih lega` : `Tinggal ${ukuran(lega)}. Hentikan program lain yang tidak dipakai.`);
        if (d) tambah(sisa > 2e9, `Penyimpanan ${ukuran(d.total)}`, sisa > 2e9 ? `sisa ${ukuran(sisa)}` : `Tinggal ${ukuran(sisa)}. Pakai microSD atau USB yang lebih besar.`);
        if (s.cpu.suhu_c > 0) tambah(s.cpu.suhu_c < 75, `Suhu ${angka(s.cpu.suhu_c)} °C`, s.cpu.suhu_c < 75 ? 'normal' : 'Terlalu panas. Beri STB aliran udara.');
        cekJam(s, tambah, periksa);
      }
      const u = m?.server?.find((x) => x.utama), jaringan = b && !b.gagal && b.tersedia.length > 0;
      if (m) tambah(u?.keadaan === 'jalan', u?.versi ? 'MariaDB ' + u.versi : 'MariaDB', u?.keadaan === 'jalan' ? 'siap dipakai' : m.gagal || 'Belum menyala. Buka halaman Database, bagian Server, setelah panduan ini.');
      if (c) tambah(!c.gagal, 'Podman', c.gagal || 'siap menjalankan container');
      if (b) tambah(jaringan, 'Internet', jaringan ? 'tersambung' : 'Belum tersambung, jadi aplikasi dan image baru belum bisa diunduh.');
      const kurang = l.filter((x) => x.classList.contains('awas')).length;
      P.isi(kurang ? `${kurang} hal perlu dilihat` : 'STB siap dipakai', kurang ? 'Panduan tetap bisa dilanjutkan, tapi sebaiknya dibereskan dulu.' : `${s.host || 'STB'} sudah lengkap untuk menjalankan yang kamu pilih.`, h('ul.periksa.kotak', null, l), kurang > 0 && h('p', null, tombol('Cek lagi', periksa, { ikon: 'ulang' })));
    };
    periksa();
  },

  cadangan: async (P) => {
    P.isi('Cadangan harian', null, memuat());
    const s = await coba(minta('GET', 'setelan'));
    if (s.gagal) return P.isi('Cadangan harian', null, kotakGalat(s.gagal, () => P.ke('cadangan')));
    const jam = pilih({ name: 'jam' }, Array.from({ length: 24 }, (_, i) => [i, `${String(i).padStart(2, '0')}.00`]), s.cadangan_jam), simpan = pilih({ name: 'simpan' }, [3, 7, 14, 30].map((n) => [n, `${n} hari terakhir`]), s.cadangan_simpan);
    P.isi('Cadangan harian', 'Semua database disalin tiap hari ke folder cadangan, jadi masih bisa dikembalikan kalau ada yang terhapus.', formulir([
      h('label.centang', null, h('input', { type: 'checkbox', name: 'aktif', checked: s.cadangan_aktif }), 'Cadangkan semua database tiap hari'),
      h('div.dua.rapat', null, ruang('Mulai pukul', jam, 'Pilih jam saat server sepi.'), ruang('Simpan', simpan))], async (f) => {
      await minta('PUT', 'setelan', { cadangan_aktif: f.has('aktif'), cadangan_jam: Number(jam.value), cadangan_simpan: Number(simpan.value), host_tambahan: s.host_tambahan });
      P.ke('pertama');
    }, 'Simpan dan lanjut', { kaki: P.kaki }));
  },

  pertama: (P) => {
    const nama = kolom({ name: 'nama', maxlength: 32, nilai: 'situs' }), rNama = ruang('Nama', nama, 'Huruf kecil dan angka.');
    const tawaran = [['web', 'Situs contoh', 'Halaman web kecil dengan Bun, tinggal diganti isinya.'], ['api-sqlite', 'API contoh dengan SQLite', 'Paling hemat RAM, tanpa server database.'], ['database', 'Database MariaDB', 'Untuk PHP, WordPress, atau proyek di PC.'], ['nanti', 'Belum sekarang', 'Semuanya bisa dibuat nanti dari panel.']].filter(([k]) => k === 'nanti' || hidup(k === 'database' ? 'database' : 'aplikasi'));
    const pilihan = radio('isi', 'Apa yang mau dijalankan?', tawaran, tawaran[0][0]);
    if (tawaran[0][0] === 'database') nama.value = 'toko';
    pilihan.addEventListener('change', (e) => {
      rNama.hidden = e.target.value === 'nanti';
      if (['situs', 'catatan', 'toko'].includes(nama.value)) nama.value = { web: 'situs', 'api-sqlite': 'catatan', database: 'toko' }[e.target.value] || nama.value;
    });
    P.isi('Isi pertama', 'Pilih satu untuk mencoba. Yang lain bisa ditambah kapan saja.', formulir([pilihan, rNama], async (f) => {
      const isi = f.get('isi'), n = nama.value.trim(), lanjut = tombol('Lanjut', () => P.ke('luar'), { jenis: 'utama' });
      if (isi === 'nanti') return P.ke('luar');
      if (isi === 'database') {
        const r = await minta('POST', 'database', { nama: n });
        P.isi(`Database ${r.nama} sudah jadi`, 'Simpan sandinya sekarang. Setelah halaman ini ditinggalkan, sandi tidak bisa dilihat lagi, hanya bisa diganti.', caraSambung(r));
        return P.kaki(lanjut);
      }
      P.dibuat = { tujuan: 'aplikasi', nama: n }; // jadi pilihan pertama di langkah Akses dari luar
      const x = await kerjakanTugas(P, await minta('POST', 'aplikasi', { nama: n, sumber: isi }), `Menyiapkan ${n}`, 'Pertama kali butuh sekitar setengah menit karena Bun diunduh dulu.', 'luar');
      if (!x) return;
      if (x.keadaan === 'gagal') {
        P.isi(`${n} belum jalan`, 'Aplikasinya sudah dibuat, tapi belum bisa dinyalakan. Rinciannya ada di halaman Aplikasi.', kotakGalat(x.galat));
        return P.kaki(lanjut);
      }
      const a = await coba(minta('GET', 'aplikasi/' + en(n))), alamat = `http://${alamatDB()}:${a.port}`;
      P.isi(`${n} sudah jalan`, 'Buka alamat ini dari HP atau PC mana pun di rumah.', a.port > 0 && h('div.kunci-nilai', null, salin(alamat, 'Salin alamat')), h('p', null, a.port > 0 && h('a.tombol', { href: alamat, target: '_blank', rel: 'noopener' }, ikon('luar'), 'Buka sekarang')), h('p.redup', null, 'Kodenya bisa diubah di halaman Aplikasi, tombol Lihat berkas.'));
      P.kaki(lanjut);
    }, 'Buat dan lanjut', { kaki: P.kaki }));
  },

  luar: async (P) => {
    const judul = 'Akses dari luar rumah', lewati = tombol('Lewati', () => P.ke('sambung')), lanjut = tombol('Lanjut', () => P.ke('sambung'), { jenis: 'utama' });
    P.isi(judul, null, memuat());
    const d = await coba(minta('GET', 'alamat'));
    if (d.gagal) return void (P.isi(judul, null, kotakGalat(d.gagal, () => P.ke('luar'))), P.kaki(lanjut));
    if (!d.tersambung) return P.isi(judul, 'Dengan akun Cloudflare gratis, isi STB bisa dibuka dari mana saja dan HTTPS-nya otomatis. Boleh dilewati, dan bisa disambungkan nanti di halaman Domain.', sambungCloudflare(() => P.ke('luar'), { kaki: (t) => P.kaki(lewati, t) }));
    const b = await siapkanBuka({ wizard: true, ...P.dibuat });
    if (!b.aktif.length) return void (P.isi('Cloudflare tersambung', `Akun ${d.akun} belum punya domain yang aktif. Tambahkan nanti di halaman Domain, bagian DNS, lalu beri alamat ke aplikasimu.`), P.kaki(lanjut));
    P.isi('Buka ke internet', `Cloudflare tersambung ke akun ${d.akun}. Pilih yang mau dibuka dari luar, atau lewati dulu.`, formulir(b.isi, async () => {
      const x = await kerjakanTugas(P, await b.kirim(), 'Membuka ke internet', 'Pertama kali butuh sekitar satu menit.', 'sambung');
      if (!x) return;
      if (x.keadaan === 'gagal') P.isi('Belum berhasil', null, kotakGalat(x.galat, () => P.ke('luar')));
      else P.isi(x.hasil.menjawab ? 'Sudah terbuka' : 'Sebentar lagi siap', x.hasil.pesan + '.', h('div.kunci-nilai', null, salin(x.hasil.alamat, 'Salin alamat')), h('p', null, h('a.tombol', { href: x.hasil.alamat, target: '_blank', rel: 'noopener' }, ikon('luar'), 'Buka sekarang')));
      P.kaki(lanjut);
    }, 'Buka', { kaki: (t) => P.kaki(lewati, t) }));
  },

  sambung: (P) => {
    const nama = kolom({ name: 'nama', nilai: 'Asisten AI', maxlength: 40, autocapitalize: 'sentences' });
    P.isi('API dan MCP', 'Dengan token, asisten AI atau skrip bisa mengelola server ini. Lewati kalau belum perlu.', formulir([ruang('Nama', nama, 'Supaya nanti ingat token ini dipakai di mana.'),
      radio('izin', 'Boleh melakukan apa?', [['baca', 'Lihat saja', 'Melihat keadaan, daftar, dan log.'], ['kelola', 'Kelola', 'Membuat, menyalakan, dan mencadangkan. Tidak bisa menghapus.'], ['penuh', 'Penuh', 'Semua hal, termasuk menghapus dan mematikan STB.']], 'kelola')], async (f) => {
      const r = await minta('POST', 'token', { nama: nama.value, izin: f.get('izin'), hari: 365 }), dasar = alamatPanel();
      const satu = (label, v) => h('div', null, h('span.label', null, label), salin(v, `Salin ${label}`));
      P.isi('Token sudah jadi', 'Simpan sekarang. Setelah halaman ini ditinggalkan, token tidak bisa dilihat lagi.', h('div.kunci-nilai', null, satu('Token', r.token), satu('Alamat MCP', dasar + '/mcp'), satu('Alamat API', dasar + '/api/v1'),
        satu('Contoh isi berkas pengaturan aplikasi MCP', JSON.stringify({ mcpServers: { azzurapanel: { type: 'http', url: dasar + '/mcp', headers: { Authorization: 'Bearer ' + r.token } } } }, null, 2))));
      P.kaki(tombol('Lanjut', () => P.ke('selesai'), { jenis: 'utama' }));
    }, 'Buat token', { kaki: (t) => P.kaki(tombol('Lewati', () => P.ke('selesai')), t) }));
  },

  selesai: (P) => {
    P.isi('Server siap dipakai', 'Simpan alamat panel ini. Di HP, buka lalu pilih "Tambahkan ke layar utama" supaya tampil seperti aplikasi.',
      h('div.kunci-nilai', null, h('div', null, h('span.label', null, 'Alamat panel'), salin(alamatPanel(), 'Salin alamat panel'))),
      h('ul.periksa.kotak', null, [['aplikasi', 'Aplikasi', 'Situs, API, dan bot JavaScript, tiap aplikasi boleh memakai versi Bun sendiri.'], ['database', 'Database', 'MariaDB, bisa beberapa versi berdampingan.'], ['container', 'Container', 'Program siap pakai dari Docker Hub.'], ['domain', 'Domain', 'Alamat di internet, DNS, dan sertifikat SSL.'], ['plugin', 'Plugin', 'Fitur yang dinyalakan, keamanan, dan plugin tambahan.'], ['pengaturan', 'Pengaturan', 'Sandi, pembaruan panel, dan panduan ini.']].filter(([k]) => hidup(k)).map(([i, t, k]) => h('li', null, ikon(i), h('strong', null, t), h('p', null, k)))));
    P.kaki(tombol('Buka panel', P.tutup, { jenis: 'utama' }));
  },
};

// Penjelasan pendek untuk yang gunanya belum tentu jelas bagi pemilik STB.
const ketFitur = {
  container: 'Untuk program siap pakai dari Docker Hub, misalnya Uptime Kuma. Nyalakan nanti kalau memang mau memakainya.',
  firewall: 'Hanya perangkat di jaringan rumah yang bisa membuka port STB.',
  waf: 'Menyaring permintaan jahat ke alamat publik. Berguna kalau ada aplikasi yang dibuka ke internet.',
};

// kerjakanTugas menampilkan langkah sebuah tugas sampai selesai. Hasilnya kosong kalau sementara itu sudah pindah langkah.
async function kerjakanTugas(P, t, judul, antar, berikut) {
  const ket = h('p.redup', { role: 'status' }, 'Memulai');
  P.isi(judul, antar, h('div.kemajuan', null, ikon('ulang'), ket));
  P.kaki(berikut && tombol('Lanjut dulu', () => P.ke(berikut)));
  const x = await ikuti(t.id, (s) => { ket.textContent = s; });
  return ket.isConnected ? x : null;
}

// Jam STB menentukan jadwal cadangan, dan STB tidak punya baterai jam, jadi dibandingkan dengan perangkat yang sedang dipakai.
function cekJam(s, tambah, ulangi) {
  const beda = (Date.now() - new Date(s.waktu)) / 60000, o = s.waktu.match(/([+-])(\d\d):(\d\d)$/), geser = o ? (o[1] === '-' ? -1 : 1) * (Number(o[2]) * 60 + Number(o[3])) : 0;
  const zona = Intl.DateTimeFormat().resolvedOptions().timeZone, jam = s.waktu.slice(11, 16).replace(':', '.');
  if (Math.abs(beda) > 3) return tambah(false, `Jam ${jam}`, 'Jam STB meleset. Biasanya membaik sendiri beberapa menit setelah tersambung internet.');
  if (zona && geser !== -new Date().getTimezoneOffset()) return tambah(false, `Jam ${jam}, zona ${s.zona}`, `Perangkat ini memakai zona ${zona}. Samakan supaya jadwal cadangan tidak meleset.`, tombol('Samakan', (e) => kerjakan(e.currentTarget, async () => { await minta('PUT', 'sistem/zona', { zona }); await ulangi(); }), { jenis: 'ringkas' }));
  return tambah(true, `Jam ${jam}`, 'zona waktu ' + s.zona);
}
