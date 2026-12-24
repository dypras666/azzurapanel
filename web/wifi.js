// AzzWifi Manager: hotspot dan sambungan WiFi STB, serta halaman sambutan untuk perangkat di hotspot.
// Halamannya milik plugin azzwifimanager, jadi hanya muncul selama plugin itu aktif.
import { tj } from './bahasa.js';
import { h, ikon, tombol } from './dom.js';
import { barisGanda, coba, kepala, kirimBerkas, pegangan, status, urutSeret } from './bagian.js';
import { ambil, formulir, kabar, kerjakan, kolom, kolomSandi, lembar, minta, pantau, pilih, radio, ruang, segarkan, tanya } from './inti.js';

const namaMode = { mati: tj('Mati'), hotspot: tj('Hotspot'), sambung: tj('Tersambung ke WiFi lain') };
const namaTemplat = { terang: tj('Terang'), gelap: tj('Gelap'), laut: tj('Laut'), senja: tj('Senja'), hutan: tj('Hutan'), kopi: tj('Kopi'), anggur: tj('Anggur'), lavender: tj('Lavender'),
  permen: tj('Permen'), lemon: tj('Lemon'), batu: tj('Batu'), kertas: tj('Kertas'), malam: tj('Malam'), bara: tj('Bara'), zamrud: tj('Zamrud'), neon: tj('Neon') };
const namaTata = { tumpuk: tj('Tumpuk'), kisi: tj('Kisi'), daftar: tj('Daftar'), spanduk: tj('Spanduk'), pil: tj('Pil'), kaca: tj('Kaca') };
const namaBlok = { kepala: tj('Logo, judul, dan keterangan'), tombol: tj('Tombol aplikasi'), kabar: tj('Kabar') };
// Templat siap pakai: nama, warna, tata letak, dan (kalau bukan urutan biasa) susunan bloknya.
const siapPakai = [
  [tj('Polos'), 'terang', 'tumpuk'], [tj('Malam'), 'gelap', 'tumpuk'], [tj('Toko'), 'senja', 'kisi'], [tj('Warung kopi'), 'kopi', 'daftar'],
  [tj('Sekolah'), 'laut', 'spanduk'], [tj('Kantor'), 'batu', 'daftar'], [tj('Acara'), 'anggur', 'spanduk'], [tj('Kafe'), 'kertas', 'pil'],
  [tj('Taman'), 'hutan', 'kisi'], [tj('Butik'), 'permen', 'pil'], [tj('Studio'), 'lavender', 'kaca'], [tj('Bioskop'), 'malam', 'kaca'],
  [tj('Bengkel'), 'bara', 'daftar'], [tj('Gim'), 'neon', 'kisi'], [tj('Apotek'), 'zamrud', 'spanduk'], [tj('Papan kabar'), 'lemon', 'daftar', ['kepala', 'kabar', 'tombol']],
  [tj('Kasir cepat'), 'terang', 'kisi', ['tombol', 'kepala', 'kabar']], [tj('Pengumuman'), 'gelap', 'spanduk', ['kabar', 'kepala', 'tombol']],
];
const centang = (nama, teks, nyala) => h('label.centang', null, h('input', { type: 'checkbox', name: nama, checked: nyala }), teks);
const tanpaGaris = (s) => s.replace(/\|/g, '/').trim();

// ---- mode WiFi ----

function aturWifi(d) {
  const L = lembar(tj('Atur WiFi'), { keras: true });
  let mode = d.mode === 'sambung' ? 'sambung' : 'hotspot';
  const antarmuka = pilih({ name: 'antarmuka' }, d.pilihan_antarmuka.map((a) => [a, a]), d.antarmuka || d.pilihan_antarmuka[0]);
  const ssid = kolom({ name: 'ssid', nilai: d.ssid || 'AzzuraPanel', maxlength: 32 }), sandi = kolomSandi({ name: 'sandi', autocomplete: 'new-password', maxlength: 63 });
  const kanal = pilih({ name: 'kanal' }, [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11].map((n) => [n, tj('Kanal ') + n]), d.kanal);
  const ssid2 = kolom({ name: 'ssid2', nilai: d.ssid_sambung || '', maxlength: 32 }), sandi2 = kolomSandi({ name: 'sandi2', autocomplete: 'off', maxlength: 63 });
  const hasil = h('div');
  const pindai = (e) => kerjakan(e.currentTarget, async () => {
    const { jaringan } = await minta('POST', 'wifi/pindai');
    hasil.replaceChildren(jaringan.length ? h('ul.daftar.kotak', null, jaringan.map((j) => h('li', null, h('div.utama-baris', null,
      h('button.tombol.polos.ringkas.nama', { type: 'button', onclick: () => { ssid2.value = j.ssid; sandi2.focus(); } }, j.ssid),
      h('div.ket', null, h('span', null, `${j.sinyal} dBm`), h('span', null, tj('kanal ') + j.kanal), h('span', null, j.aman ? tj('pakai sandi') : tj('tanpa sandi')))))))
      : h('p.kecil.redup', null, tj('Tidak ada jaringan yang terlihat.')));
  });
  const bagian = {
    hotspot: h('div.isian', null,
      ruang(tj('Nama WiFi'), ssid, tj('Nama yang tampil di daftar WiFi HP dan laptop.')),
      ruang(tj('Sandi WiFi'), sandi, d.ada_sandi ? tj('Kosongkan kalau sandinya tidak diganti. Wajib diisi lagi kalau nama WiFi-nya diganti.') : tj('8 sampai 63 huruf atau angka.')),
      ruang(tj('Kanal'), kanal, tj('Pilih kanal lain kalau sinyalnya terganggu WiFi tetangga. Kanal 1, 6, dan 11 tidak saling tumpang.')),
      centang('internet', tj('Bagikan internet STB ke perangkat yang tersambung'), d.internet),
      h('p.bantu', null, tj`Tanpa dibagikan, hotspot hanya untuk membuka aplikasi di STB lewat http://${d.alamat_hotspot}, dan halaman sambutan muncul sendiri di perangkat yang baru tersambung.`)),
    sambung: h('div.isian', null,
      ruang(tj('Nama WiFi yang diikuti'), ssid2),
      h('div', null, tombol(tj('Pindai jaringan'), pindai, { ikon: 'ulang', jenis: 'ringkas' })), hasil,
      ruang(tj('Sandi'), sandi2, d.ada_sandi_sambung ? tj('Kosongkan kalau sandinya tidak diganti.') : null),
      centang('tanpa_sandi', tj('Jaringan ini tidak memakai sandi'), false),
      h('p.bantu', null, tj('Kabel LAN tetap jalur utama selama masih tersambung. WiFi dipakai kalau kabelnya dicabut.'))),
  };
  const pilihMode = radio('mode', tj('Mode'), [['hotspot', tj('Hotspot'), tj('STB memancarkan WiFi sendiri, supaya perangkat lain bisa membuka aplikasi di STB tanpa router.')], ['sambung', tj('Sambung ke WiFi'), tj('STB ikut jaringan WiFi yang sudah ada.')]], mode);
  const susun = () => { bagian.hotspot.hidden = mode !== 'hotspot'; bagian.sambung.hidden = mode !== 'sambung'; };
  pilihMode.addEventListener('change', (e) => { mode = e.target.value; susun(); });
  susun();
  L.isi(formulir([pilihMode, d.pilihan_antarmuka.length > 1 && ruang(tj('Perangkat WiFi'), antarmuka), bagian.hotspot, bagian.sambung,
    !d.terpasang && h('p.bantu', null, tj('Paket hostapd (sekitar 3 MB) dipasang dari Debian saat pertama kali dipakai, jadi STB perlu internet sekali ini.'))], async (f) => {
    const isi = mode === 'hotspot'
      ? { mode, antarmuka: antarmuka.value, ssid: ssid.value.trim(), sandi: sandi.value, kanal: Number(kanal.value), internet: f.has('internet') }
      : { mode, antarmuka: antarmuka.value, ssid: ssid2.value.trim(), sandi: sandi2.value, tanpa_sandi: f.has('tanpa_sandi') };
    if (!isi.ssid) throw new Error(tj('Isi nama WiFi-nya dulu.'));
    const t = await minta('PUT', 'wifi', isi);
    L.tutup();
    pantau(t);
  }, tj('Terapkan'), { kaki: L.kaki }));
}

// Hotspot darurat menyala sendiri kalau STB tidak dapat jaringan, supaya panel tetap bisa dibuka dari HP.
function aturDarurat(d) {
  const L = lembar(tj('Hotspot darurat'), { keras: true });
  const ssid = kolom({ name: 'ssid', nilai: d.ssid || 'AzzuraPanel', maxlength: 32 }), sandi = kolomSandi({ name: 'sandi', autocomplete: 'new-password', maxlength: 63 });
  L.isi(formulir([
    ruang(tj('Nama WiFi'), ssid, tj('Nama yang tampil di daftar WiFi HP dan laptop.')),
    ruang(tj('Sandi WiFi'), sandi, d.ada_sandi ? tj('Kosongkan kalau sandinya tidak diganti. Wajib diisi lagi kalau nama WiFi-nya diganti.') : tj('8 sampai 63 huruf atau angka.')),
    h('p.bantu', null, tj('Nama dan sandi ini juga dipakai hotspot biasa. Catat sandinya, karena dibutuhkan justru saat panel tidak bisa dibuka lewat jaringan rumah.')),
    !d.terpasang && h('p.bantu', null, tj('Paket hostapd (sekitar 3 MB) dipasang dari Debian saat pertama kali dipakai, jadi STB perlu internet sekali ini.')),
  ], async () => {
    if (!ssid.value.trim()) throw new Error(tj('Isi nama WiFi-nya dulu.'));
    const t = await minta('PUT', 'wifi/darurat', { nyala: true, ssid: ssid.value.trim(), sandi: sandi.value });
    L.tutup();
    pantau(t);
  }, tj('Simpan'), { kaki: L.kaki }));
}

const bagianDarurat = (d) => h('section.bagian', { kunci: 'darurat' }, h('div.judul', null, h('h2', null, tj('Hotspot darurat'))),
  h('div.kotak.isi-kotak.isian', null,
    h('p.redup', null, tj`Kalau STB tidak dapat jaringan selama beberapa menit, misalnya setelah dipindah ke tempat lain, ia memancarkan WiFi sendiri. Sambungkan HP ke WiFi itu, buka http://${d.alamat_hotspot}, lalu pilih WiFi yang baru di halaman ini. Hotspotnya mati sendiri setelah STB dapat jaringan.`),
    h('p', null, status(d.darurat ? 'jalan' : 'berhenti', d.darurat_menyala ? tj('Sedang menyala') : d.darurat ? tj('Siaga') : tj('Mati')), ' ',
      d.darurat && d.mode === 'hotspot' && h('span.kecil.redup', null, tj('Hotspot biasa sedang menyala, jadi yang darurat tidak diperlukan.'))),
    d.darurat && h('dl.rinci', null, h('dt', null, tj('Nama WiFi')), h('dd', null, d.ssid),
      d.sandi_awal && [h('dt', null, tj('Sandi awal')), h('dd', null, h('code', null, d.sandi_awal))]),
    h('div.deret', null, tombol(d.darurat ? tj('Ubah nama atau sandi') : tj('Nyalakan'), () => aturDarurat(d), { jenis: d.darurat ? '' : 'utama' }),
      d.darurat && tombol(tj('Matikan'), (e) => kerjakan(e.currentTarget, async () => {
        if (d.darurat_menyala && !(await tanya({ judul: tj('Matikan hotspot darurat?'), isi: tj('Hotspotnya sedang dipakai karena STB tidak dapat jaringan. Setelah dimatikan, panel hanya bisa dibuka lagi lewat kabel LAN.'), ya: tj('Matikan'), jenis: 'bahaya' }))) return;
        pantau(await minta('PUT', 'wifi/darurat', { nyala: false }));
      }), { ikon: 'daya', jenis: 'hapus' }))));

async function matikan(e, d) {
  const t = e.currentTarget;
  if (!(await tanya({ judul: tj('Matikan WiFi?'), isi: d.mode === 'hotspot' ? tj('Perangkat yang sedang memakai hotspot langsung terputus. Kalau panel ini dibuka lewat hotspot itu, sambungannya ikut putus.') : tj('STB berhenti memakai WiFi. Pastikan kabel LAN-nya tersambung.'), ya: tj('Matikan'), jenis: 'bahaya' }))) return;
  await kerjakan(t, async () => pantau(await minta('PUT', 'wifi', { mode: 'mati' })));
}

// ---- halaman sambutan ----

function aturSambutan(d, app) {
  const s = d.sambutan, L = lembar(tj('Halaman sambutan'), { keras: true });
  const judul = kolom({ name: 'judul', nilai: s.judul, maxlength: 60 }), ket = h('textarea', { name: 'keterangan', rows: 3, maxlength: 600 });
  ket.value = s.keterangan || '';
  // Tampilan: warna, tata letak, dan susunan blok bisa dipadukan bebas. Templat siap pakai mengisi ketiganya sekaligus.
  const P = d.pilihan_sambutan;
  let warna = s.templat, tata = s.tata, susunan = [...s.susunan];
  const mini = (w, t, urutan) => {
    const c = P.warna.find((x) => x.id === w) || P.warna[0];
    const blok = { kepala: () => h('span.m-kepala', null, h('i.m-logo'), h('i.m-judul')), tombol: () => h('span.m-tombol', null, h('i'), h('i'), h('i')), kabar: () => h('span.m-kabar', null, h('i')) };
    return h('span.mini.m-' + t, { 'aria-hidden': 'true', gaya: { '--m-dasar': c.dasar, '--m-teks': c.teks, '--m-kartu': c.kartu, '--m-garis': c.garis, '--m-aksen': c.aksen } }, urutan.map((b) => blok[b]?.()));
  };
  const galeri = h('div.templat-kisi'), pilihWarna = h('div.warna-kisi'), pilihTata = h('div.templat-kisi'), susun = h('ul.susun');
  const pratinjau = h('a.tombol.ringkas', { target: '_blank', rel: 'noopener' }, ikon('luar'), tj('Pratinjau'));
  // Isi wadah diganti tanpa membuat tombol yang sedang dipakai kehilangan fokusnya.
  const ganti = (wadah, anak) => { const i = [...wadah.children].indexOf(document.activeElement); wadah.replaceChildren(...anak); if (i >= 0) wadah.children[i]?.focus({ preventScroll: true }); };
  const pilihan = (nyala, pilihIni, ...isi) => h('button.templat-kartu', { type: 'button', 'aria-pressed': String(nyala), onclick: pilihIni }, isi);
  const segarSusun = () => susun.replaceChildren(...susunan.map((b) => h('li', { kunci: b }, pegangan(), h('span', null, namaBlok[b] || b))));
  const segar = () => {
    ganti(galeri, siapPakai.map(([nama, w, t, u = P.blok]) => pilihan(w === warna && t === tata && u.join() === susunan.join(), () => { warna = w; tata = t; susunan = [...u]; segarSusun(); segar(); }, mini(w, t, u), h('span', null, nama))));
    ganti(pilihWarna, P.warna.map((c) => h('button.warna-titik', { type: 'button', title: namaTemplat[c.id] || c.id, 'aria-label': namaTemplat[c.id] || c.id, 'aria-pressed': String(c.id === warna),
      gaya: { '--m-dasar': c.dasar, '--m-aksen': c.aksen }, onclick: () => { warna = c.id; segar(); } })));
    ganti(pilihTata, P.tata.map((t) => pilihan(t === tata, () => { tata = t; segar(); }, mini(warna, t, susunan), h('span', null, namaTata[t] || t))));
    pratinjau.href = `http://${location.hostname}:${d.port_panel}/sambutan/?templat=${warna}&tata=${tata}&susunan=${susunan.join(',')}`;
  };
  urutSeret(susun, () => { susunan = [...susun.children].map((li) => li.dataset.k); segar(); });
  segarSusun();
  segar();
  const kelompok = (judulnya, isinya, bantu) => h('fieldset.ruang', null, h('legend', null, judulnya), isinya, bantu && h('p.bantu', null, bantu));
  const tautan = barisGanda(tj('Tombol aplikasi'), tj('Tujuannya nomor port aplikasi di STB, misalnya 3000, atau alamat web lengkap. Kalau dikosongkan semua, yang tampil adalah semua aplikasi di STB yang punya port. Seret pegangannya untuk mengurutkan.'), [tj('Judul tombol'), tj('Kasir')], [tj('Port atau alamat'), '3000'], '→', { urut: true });
  tautan.atur(s.tautan.map((t) => [t.judul, t.port ? String(t.port) : t.alamat]));
  const berita = barisGanda(tj('Kabar'), tj('Tampil di bawah tombol, yang paling atas lebih dulu.'), [tj('Judul'), tj('Jam buka')], [tj('Isi'), tj('Senin sampai Sabtu, 08.00 sampai 16.00')], ':', { urut: true });
  berita.atur(s.berita.map((b) => [b.judul, b.isi || '']));
  const adaApp = app.filter((a) => a.port > 0);
  const tambahApp = adaApp.length > 0 && h('div.deret', null, adaApp.map((a) => tombol(a.nama, () => tautan.atur([...tautan.nilai(), [a.nama, String(a.port)]]), { ikon: 'tambah', jenis: 'ringkas', title: tj`Tambah tombol untuk ${a.nama}` })));
  const gambar = (jenis, label, bantu) => {
    const pilihan = h('input', { type: 'file', accept: 'image/png,image/jpeg,image/webp' }), ada = h('span.kecil.redup', null, d.gambar[jenis] ? tj('Sudah ada gambar.') : tj('Belum ada gambar.'));
    const unggah = async (f) => {
      if (!f) return;
      try {
        await kirimBerkas(f, 'wifi/gambar?jenis=' + jenis, () => {});
        ada.textContent = tj('Gambar baru tersimpan.');
        d.gambar[jenis] = true;
      } catch (e) { kabar('gagal', tj('Gambar tidak tersimpan'), e.message, 12000); }
      pilihan.value = '';
    };
    pilihan.addEventListener('change', () => unggah(pilihan.files[0]));
    // Gambar juga bisa dijatuhkan langsung dari folder ke kotaknya.
    const jatuh = (e, di) => { if (![...e.dataTransfer.types].includes('Files')) return; e.preventDefault(); e.currentTarget.classList.toggle('di-atas', di); };
    return h('div.ruang.jatuh', { ondragover: (e) => jatuh(e, true), ondragleave: (e) => e.currentTarget.classList.remove('di-atas'), ondrop: (e) => { jatuh(e, false); unggah(e.dataTransfer.files[0]); } },
      ruang(label, pilihan, bantu), h('div.deret', null, ada, tombol(tj('Hapus gambar'), (e) => kerjakan(e.currentTarget, async () => {
      await minta('DELETE', 'wifi/gambar', { jenis });
      ada.textContent = tj('Belum ada gambar.');
      d.gambar[jenis] = false;
    }), { jenis: 'ringkas polos' })));
  };
  L.isi(formulir([
    centang('aktif', tj('Tampilkan halaman sambutan ke perangkat di hotspot'), s.aktif),
    ruang(tj('Judul'), judul, tj('Misalnya nama toko, sekolah, atau acaranya.')),
    ruang(tj('Keterangan'), ket, tj('Kalimat di bawah judul. Boleh beberapa baris.')),
    kelompok(tj('Templat siap pakai'), galeri, tj('Pilih satu sebagai awal, lalu ubah warna, tata letak, atau susunannya di bawah sesukamu.')),
    kelompok(tj('Warna'), pilihWarna),
    kelompok(tj('Tata letak'), pilihTata),
    kelompok(tj('Susunan halaman'), susun, tj('Seret pegangannya untuk menentukan mana yang tampil lebih dulu.')),
    h('div.deret', null, pratinjau, h('span.kecil.redup', null, tj('Membuka tampilan pilihan ini di tab baru, dengan tulisan yang sudah tersimpan.'))),
    tautan.el, tambahApp,
    berita.el,
    gambar('logo', tj('Logo'), tj('PNG, JPEG, atau WebP, paling besar 3 MB. Ditampilkan bulat di atas judul. Bisa juga dijatuhkan ke sini.')),
    gambar('latar', tj('Gambar latar'), tj('Memenuhi layar di belakang isi halaman. Bisa juga dijatuhkan ke sini.')),
  ], async (f) => {
    if (!judul.value.trim()) throw new Error(tj('Isi judulnya dulu.'));
    const baris = (l) => l.filter(([a]) => a).map(([a, b]) => `${tanpaGaris(a)} | ${tanpaGaris(b)}`);
    const r = await minta('PUT', 'wifi/sambutan', { aktif: f.has('aktif'), templat: warna, tata, susunan, judul: judul.value.trim(), keterangan: ket.value, tautan: baris(tautan.nilai()), berita: baris(berita.nilai()) });
    L.tutup();
    if (r.id) pantau(r); else { kabar('selesai', r.pesan); segarkan(); }
  }, tj('Simpan'), { kaki: L.kaki }));
}

// ---- halaman ----

const wifi = {
  judul: 'WiFi', ikon: 'wifi', plugin: 'wifi', jeda: 8000,
  muat: async () => ({ d: await ambil('wifi', 2000), a: await coba(ambil('aplikasi', 30000)) }),
  tampil: ({ d, a }) => {
    const nyala = d.mode !== 'mati', hotspot = d.mode === 'hotspot', s = d.sambutan, tersambung = d.alamat.length > 0;
    const lihat = `http://${location.hostname}:${d.port_panel}/sambutan/`;
    return [
      kepala('WiFi', [tombol(nyala ? tj('Ubah') : tj('Nyalakan WiFi'), () => aturWifi(d), { jenis: 'utama' }), nyala && tombol(tj('Matikan'), (e) => matikan(e, d), { ikon: 'daya', jenis: 'hapus' })],
        d.pilihan_antarmuka.length ? null : tj('STB ini tidak punya perangkat WiFi.')),
      h('dl.rinci.kotak.isi-kotak', null,
        h('dt', null, tj('Mode')), h('dd', null, status(nyala ? (tersambung ? 'jalan' : 'gagal') : 'berhenti', nyala && !tersambung ? namaMode[d.mode] + tj(', belum siap') : namaMode[d.mode])),
        hotspot && [h('dt', null, tj('Nama WiFi')), h('dd', null, d.ssid),
          h('dt', null, tj('Alamat STB')), h('dd', null, tersambung ? h('a', { href: `http://${d.alamat_hotspot}/`, target: '_blank', rel: 'noopener' }, 'http://' + d.alamat_hotspot) : tj('menunggu pemancar menyala')),
          h('dt', null, tj('Internet')), h('dd', null, d.internet ? tj('dibagikan ke perangkat yang tersambung') : tj('tidak dibagikan, hanya untuk aplikasi di STB')),
          h('dt', null, tj('Perangkat')), h('dd', null, d.klien.length ? h('ul', null, d.klien.map((k) => h('li', null, h('code', null, k.ip), ' ', h('span.kecil.redup', null, k.mac)))) : tj('belum ada yang tersambung'))],
        d.mode === 'sambung' && [h('dt', null, tj('Jaringan')), h('dd', null, d.ssid_sambung),
          h('dt', null, tj('Alamat STB')), h('dd', null, tersambung ? d.alamat.join(', ') : tj('belum tersambung. Periksa nama dan sandinya'))],
        !nyala && [h('dt', null, tj('Pemakaian')), h('dd', null, tj('Tidak ada proses yang berjalan dan tidak memakai RAM.'))]),
      d.pilihan_antarmuka.length > 0 && bagianDarurat(d),
      h('section.bagian', { kunci: 'sambutan' }, h('div.judul', null, h('h2', null, tj('Halaman sambutan'))),
        h('div.kotak.isi-kotak.isian', null,
          h('p.redup', null, tj('Halaman pertama yang dilihat perangkat di hotspot: judul, keterangan, tombol aplikasi yang bisa dibuka, dan kabar, dengan logo dan gambar latar sendiri.')),
          h('p', null, status(s.aktif ? 'jalan' : 'berhenti', s.aktif ? tj('Aktif') : tj('Mati')), ' ', h('span.kecil.redup', null,
            !s.aktif ? tj('Perangkat di hotspot langsung melihat halaman login panel.')
              : d.portal ? tj('Muncul sendiri begitu perangkat tersambung ke hotspot.')
                : hotspot ? tj`Internet sedang dibagikan, jadi halaman ini tidak muncul sendiri. Bukanya lewat http://${d.alamat_hotspot}.`
                  : tj('Akan tampil saat hotspot dinyalakan.'))),
          h('div.deret', null, tombol(tj('Atur halaman'), () => aturSambutan(d, a.aplikasi || []), { jenis: 'utama' }),
            h('a.tombol', { href: lihat, target: '_blank', rel: 'noopener' }, ikon('luar'), tj('Lihat'))))),
    ];
  },
};

export const halamanWifi = { wifi };
