// AzzWifi Manager: hotspot dan sambungan WiFi STB, serta halaman sambutan untuk perangkat di hotspot.
// Halamannya milik plugin azzwifimanager, jadi hanya muncul selama plugin itu aktif.
import { h, ikon, tombol } from './dom.js';
import { barisGanda, coba, kepala, kirimBerkas, status } from './bagian.js';
import { ambil, formulir, kabar, kerjakan, kolom, kolomSandi, lembar, minta, pantau, pilih, radio, ruang, segarkan, tanya } from './inti.js';

const namaMode = { mati: 'Mati', hotspot: 'Hotspot', sambung: 'Tersambung ke WiFi lain' };
const namaTemplat = { terang: 'Terang', gelap: 'Gelap', laut: 'Laut', senja: 'Senja', hutan: 'Hutan' };
const centang = (nama, teks, nyala) => h('label.centang', null, h('input', { type: 'checkbox', name: nama, checked: nyala }), teks);
const tanpaGaris = (s) => s.replace(/\|/g, '/').trim();

// ---- mode WiFi ----

function aturWifi(d) {
  const L = lembar('Atur WiFi', { keras: true });
  let mode = d.mode === 'sambung' ? 'sambung' : 'hotspot';
  const antarmuka = pilih({ name: 'antarmuka' }, d.pilihan_antarmuka.map((a) => [a, a]), d.antarmuka || d.pilihan_antarmuka[0]);
  const ssid = kolom({ name: 'ssid', nilai: d.ssid || 'AzzuraPanel', maxlength: 32 }), sandi = kolomSandi({ name: 'sandi', autocomplete: 'new-password', maxlength: 63 });
  const kanal = pilih({ name: 'kanal' }, [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11].map((n) => [n, 'Kanal ' + n]), d.kanal);
  const ssid2 = kolom({ name: 'ssid2', nilai: d.ssid_sambung || '', maxlength: 32 }), sandi2 = kolomSandi({ name: 'sandi2', autocomplete: 'off', maxlength: 63 });
  const hasil = h('div');
  const pindai = (e) => kerjakan(e.currentTarget, async () => {
    const { jaringan } = await minta('POST', 'wifi/pindai');
    hasil.replaceChildren(jaringan.length ? h('ul.daftar.kotak', null, jaringan.map((j) => h('li', null, h('div.utama-baris', null,
      h('button.tombol.polos.ringkas.nama', { type: 'button', onclick: () => { ssid2.value = j.ssid; sandi2.focus(); } }, j.ssid),
      h('div.ket', null, h('span', null, `${j.sinyal} dBm`), h('span', null, 'kanal ' + j.kanal), h('span', null, j.aman ? 'pakai sandi' : 'tanpa sandi'))))))
      : h('p.kecil.redup', null, 'Tidak ada jaringan yang terlihat.'));
  });
  const bagian = {
    hotspot: h('div.isian', null,
      ruang('Nama WiFi', ssid, 'Nama yang tampil di daftar WiFi HP dan laptop.'),
      ruang('Sandi WiFi', sandi, d.ada_sandi ? 'Kosongkan kalau sandinya tidak diganti. Wajib diisi lagi kalau nama WiFi-nya diganti.' : '8 sampai 63 huruf atau angka.'),
      ruang('Kanal', kanal, 'Pilih kanal lain kalau sinyalnya terganggu WiFi tetangga. Kanal 1, 6, dan 11 tidak saling tumpang.'),
      centang('internet', 'Bagikan internet STB ke perangkat yang tersambung', d.internet),
      h('p.bantu', null, `Tanpa dibagikan, hotspot hanya untuk membuka aplikasi di STB lewat http://${d.alamat_hotspot}, dan halaman sambutan muncul sendiri di perangkat yang baru tersambung.`)),
    sambung: h('div.isian', null,
      ruang('Nama WiFi yang diikuti', ssid2),
      h('div', null, tombol('Pindai jaringan', pindai, { ikon: 'ulang', jenis: 'ringkas' })), hasil,
      ruang('Sandi', sandi2, d.ada_sandi_sambung ? 'Kosongkan kalau sandinya tidak diganti.' : null),
      centang('tanpa_sandi', 'Jaringan ini tidak memakai sandi', false),
      h('p.bantu', null, 'Kabel LAN tetap jalur utama selama masih tersambung. WiFi dipakai kalau kabelnya dicabut.')),
  };
  const pilihMode = radio('mode', 'Mode', [['hotspot', 'Hotspot', 'STB memancarkan WiFi sendiri, supaya perangkat lain bisa membuka aplikasi di STB tanpa router.'], ['sambung', 'Sambung ke WiFi', 'STB ikut jaringan WiFi yang sudah ada.']], mode);
  const susun = () => { bagian.hotspot.hidden = mode !== 'hotspot'; bagian.sambung.hidden = mode !== 'sambung'; };
  pilihMode.addEventListener('change', (e) => { mode = e.target.value; susun(); });
  susun();
  L.isi(formulir([pilihMode, d.pilihan_antarmuka.length > 1 && ruang('Perangkat WiFi', antarmuka), bagian.hotspot, bagian.sambung,
    !d.terpasang && h('p.bantu', null, 'Paket hostapd (sekitar 3 MB) dipasang dari Debian saat pertama kali dipakai, jadi STB perlu internet sekali ini.')], async (f) => {
    const isi = mode === 'hotspot'
      ? { mode, antarmuka: antarmuka.value, ssid: ssid.value.trim(), sandi: sandi.value, kanal: Number(kanal.value), internet: f.has('internet') }
      : { mode, antarmuka: antarmuka.value, ssid: ssid2.value.trim(), sandi: sandi2.value, tanpa_sandi: f.has('tanpa_sandi') };
    if (!isi.ssid) throw new Error('Isi nama WiFi-nya dulu.');
    const t = await minta('PUT', 'wifi', isi);
    L.tutup();
    pantau(t);
  }, 'Terapkan', { kaki: L.kaki }));
}

async function matikan(e, d) {
  const t = e.currentTarget;
  if (!(await tanya({ judul: 'Matikan WiFi?', isi: d.mode === 'hotspot' ? 'Perangkat yang sedang memakai hotspot langsung terputus. Kalau panel ini dibuka lewat hotspot itu, sambungannya ikut putus.' : 'STB berhenti memakai WiFi. Pastikan kabel LAN-nya tersambung.', ya: 'Matikan', jenis: 'bahaya' }))) return;
  await kerjakan(t, async () => pantau(await minta('PUT', 'wifi', { mode: 'mati' })));
}

// ---- halaman sambutan ----

function aturSambutan(d, app) {
  const s = d.sambutan, L = lembar('Halaman sambutan', { keras: true });
  const judul = kolom({ name: 'judul', nilai: s.judul, maxlength: 60 }), ket = h('textarea', { name: 'keterangan', rows: 3, maxlength: 600 });
  ket.value = s.keterangan || '';
  const templat = pilih({ name: 'templat' }, Object.entries(namaTemplat), s.templat);
  const tautan = barisGanda('Tombol aplikasi', 'Tujuannya nomor port aplikasi di STB, misalnya 3000, atau alamat web lengkap. Kalau dikosongkan semua, yang tampil adalah semua aplikasi di STB yang punya port.', ['Judul tombol', 'Kasir'], ['Port atau alamat', '3000'], '→');
  tautan.atur(s.tautan.map((t) => [t.judul, t.port ? String(t.port) : t.alamat]));
  const berita = barisGanda('Kabar', 'Tampil di bawah tombol, yang paling atas lebih dulu.', ['Judul', 'Jam buka'], ['Isi', 'Senin sampai Sabtu, 08.00 sampai 16.00'], ':');
  berita.atur(s.berita.map((b) => [b.judul, b.isi || '']));
  const adaApp = app.filter((a) => a.port > 0);
  const tambahApp = adaApp.length > 0 && h('div.deret', null, adaApp.map((a) => tombol(a.nama, () => tautan.atur([...tautan.nilai(), [a.nama, String(a.port)]]), { ikon: 'tambah', jenis: 'ringkas', title: `Tambah tombol untuk ${a.nama}` })));
  const gambar = (jenis, label, bantu) => {
    const pilihan = h('input', { type: 'file', accept: 'image/png,image/jpeg,image/webp' }), ada = h('span.kecil.redup', null, d.gambar[jenis] ? 'Sudah ada gambar.' : 'Belum ada gambar.');
    pilihan.addEventListener('change', async () => {
      const f = pilihan.files[0];
      if (!f) return;
      try {
        await kirimBerkas(f, 'wifi/gambar?jenis=' + jenis, () => {});
        ada.textContent = 'Gambar baru tersimpan.';
        d.gambar[jenis] = true;
      } catch (e) { kabar('gagal', 'Gambar tidak tersimpan', e.message, 12000); }
      pilihan.value = '';
    });
    return h('div.ruang', null, ruang(label, pilihan, bantu), h('div.deret', null, ada, tombol('Hapus gambar', (e) => kerjakan(e.currentTarget, async () => {
      await minta('DELETE', 'wifi/gambar', { jenis });
      ada.textContent = 'Belum ada gambar.';
      d.gambar[jenis] = false;
    }), { jenis: 'ringkas polos' })));
  };
  L.isi(formulir([
    centang('aktif', 'Tampilkan halaman sambutan ke perangkat di hotspot', s.aktif),
    ruang('Judul', judul, 'Misalnya nama toko, sekolah, atau acaranya.'),
    ruang('Keterangan', ket, 'Kalimat di bawah judul. Boleh beberapa baris.'),
    ruang('Warna', templat),
    tautan.el, tambahApp,
    berita.el,
    gambar('logo', 'Logo', 'PNG, JPEG, atau WebP, paling besar 3 MB. Ditampilkan bulat di atas judul.'),
    gambar('latar', 'Gambar latar', 'Memenuhi layar di belakang isi halaman.'),
  ], async (f) => {
    if (!judul.value.trim()) throw new Error('Isi judulnya dulu.');
    const baris = (l) => l.filter(([a]) => a).map(([a, b]) => `${tanpaGaris(a)} | ${tanpaGaris(b)}`);
    const r = await minta('PUT', 'wifi/sambutan', { aktif: f.has('aktif'), templat: templat.value, judul: judul.value.trim(), keterangan: ket.value, tautan: baris(tautan.nilai()), berita: baris(berita.nilai()) });
    L.tutup();
    if (r.id) pantau(r); else { kabar('selesai', r.pesan); segarkan(); }
  }, 'Simpan', { kaki: L.kaki }));
}

// ---- halaman ----

const wifi = {
  judul: 'WiFi', ikon: 'wifi', plugin: 'wifi', jeda: 8000,
  muat: async () => ({ d: await ambil('wifi', 2000), a: await coba(ambil('aplikasi', 30000)) }),
  tampil: ({ d, a }) => {
    const nyala = d.mode !== 'mati', hotspot = d.mode === 'hotspot', s = d.sambutan, tersambung = d.alamat.length > 0;
    const lihat = `http://${location.hostname}:${d.port_panel}/sambutan/`;
    return [
      kepala('WiFi', [tombol(nyala ? 'Ubah' : 'Nyalakan WiFi', () => aturWifi(d), { jenis: 'utama' }), nyala && tombol('Matikan', (e) => matikan(e, d), { ikon: 'daya', jenis: 'hapus' })],
        d.pilihan_antarmuka.length ? null : 'STB ini tidak punya perangkat WiFi.'),
      h('dl.rinci.kotak.isi-kotak', null,
        h('dt', null, 'Mode'), h('dd', null, status(nyala ? (tersambung ? 'jalan' : 'gagal') : 'berhenti', nyala && !tersambung ? namaMode[d.mode] + ', belum siap' : namaMode[d.mode])),
        hotspot && [h('dt', null, 'Nama WiFi'), h('dd', null, d.ssid),
          h('dt', null, 'Alamat STB'), h('dd', null, tersambung ? h('a', { href: `http://${d.alamat_hotspot}/`, target: '_blank', rel: 'noopener' }, 'http://' + d.alamat_hotspot) : 'menunggu pemancar menyala'),
          h('dt', null, 'Internet'), h('dd', null, d.internet ? 'dibagikan ke perangkat yang tersambung' : 'tidak dibagikan, hanya untuk aplikasi di STB'),
          h('dt', null, 'Perangkat'), h('dd', null, d.klien.length ? h('ul', null, d.klien.map((k) => h('li', null, h('code', null, k.ip), ' ', h('span.kecil.redup', null, k.mac)))) : 'belum ada yang tersambung')],
        d.mode === 'sambung' && [h('dt', null, 'Jaringan'), h('dd', null, d.ssid_sambung),
          h('dt', null, 'Alamat STB'), h('dd', null, tersambung ? d.alamat.join(', ') : 'belum tersambung. Periksa nama dan sandinya')],
        !nyala && [h('dt', null, 'Pemakaian'), h('dd', null, 'Tidak ada proses yang berjalan dan tidak memakai RAM.')]),
      h('section.bagian', { kunci: 'sambutan' }, h('div.judul', null, h('h2', null, 'Halaman sambutan')),
        h('div.kotak.isi-kotak.isian', null,
          h('p.redup', null, 'Halaman pertama yang dilihat perangkat di hotspot: judul, keterangan, tombol aplikasi yang bisa dibuka, dan kabar, dengan logo dan gambar latar sendiri.'),
          h('p', null, status(s.aktif ? 'jalan' : 'berhenti', s.aktif ? 'Aktif' : 'Mati'), ' ', h('span.kecil.redup', null,
            !s.aktif ? 'Perangkat di hotspot langsung melihat halaman login panel.'
              : d.portal ? 'Muncul sendiri begitu perangkat tersambung ke hotspot.'
                : hotspot ? `Internet sedang dibagikan, jadi halaman ini tidak muncul sendiri. Bukanya lewat http://${d.alamat_hotspot}.`
                  : 'Akan tampil saat hotspot dinyalakan.')),
          h('div.deret', null, tombol('Atur halaman', () => aturSambutan(d, a.aplikasi || []), { jenis: 'utama' }),
            h('a.tombol', { href: lihat, target: '_blank', rel: 'noopener' }, ikon('luar'), 'Lihat')))),
    ];
  },
};

export const halamanWifi = { wifi };
