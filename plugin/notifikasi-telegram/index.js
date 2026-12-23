// Notifikasi Telegram: mengirim satu pesan saat panel menemukan masalah baru atau masalah lama selesai.
// Alamat bisa diganti hanya untuk uji. Panel tidak pernah mengisi variabel ini.
const ALAMAT = process.env.AZZURA_UJI_TELEGRAM || 'https://api.telegram.org';
const TUNGGU = 15_000;
const BATAS = 3900; // batas Telegram 4096 huruf, sisanya untuk baris penutup

class Gagal extends Error {}

const pendek = (s, n) => {
  const h = [...String(s ?? '').replace(/\s+/g, ' ').trim()]; // dipotong per huruf, supaya emoji tidak terbelah
  return h.length > n ? h.slice(0, n - 1).join('') + '…' : h.join('');
};

// Butir yang tidak muat dihitung saja, supaya pesan tetap terkirim.
function susun(kepala, bagian) {
  let pesan = kepala, lewat = 0;
  for (const [judul, butir] of bagian) {
    if (!butir.length) continue;
    let awal = `\n\n${judul}`;
    for (const b of butir) {
      const t = `${awal}\n- ${b}`;
      if (lewat || pesan.length + t.length > BATAS) {
        lewat++;
        continue;
      }
      pesan += t;
      awal = '';
    }
  }
  return lewat ? `${pesan}\n\nDan ${lewat} lainnya. Lihat di panel.` : pesan;
}

function alasan(status, isi) {
  switch (status) {
    case 401:
    case 404: // token yang bentuknya salah dijawab 404
      return 'Token bot ditolak Telegram. Salin lagi tokennya dari @BotFather.';
    case 400:
      if (isi?.parameters?.migrate_to_chat_id) return `Grup ini sudah berganti nomor. Ganti Chat ID menjadi ${isi.parameters.migrate_to_chat_id}.`;
      return 'Chat ID tidak ditemukan. Periksa nomornya, lalu buka bot di Telegram dan tekan Mulai.';
    case 403:
      return 'Bot tidak boleh mengirim ke chat ini. Buka bot di Telegram dan tekan Mulai, atau masukkan bot ke grupnya.';
    case 429:
      return 'Telegram sedang membatasi pesan dari bot ini. Coba lagi beberapa menit lagi.';
  }
  return `Telegram sedang bermasalah (kode ${status}). Coba lagi nanti.`;
}

async function kirim(setelan, teks) {
  if (!setelan.token || !setelan.chat_id) throw new Gagal('Token bot dan Chat ID belum diisi.');
  let r, isi;
  try {
    r = await fetch(`${ALAMAT}/bot${setelan.token}/sendMessage`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ chat_id: setelan.chat_id, text: teks, link_preview_options: { is_disabled: true } }),
      signal: AbortSignal.timeout(TUNGGU),
    });
    isi = await r.json().catch((e) => {
      if (e.name === 'TimeoutError') throw e;
    });
  } catch (e) { // pesan aslinya tidak ditampilkan karena bisa memuat alamat yang berisi token
    throw new Gagal(e.name === 'TimeoutError' ? 'Telegram tidak menjawab dalam 15 detik. Coba lagi nanti.' : 'Telegram tidak bisa dihubungi. Periksa internet STB.');
  }
  if (!r.ok || !isi?.ok) throw new Gagal(alasan(r.status, isi));
}

async function utama() {
  const m = JSON.parse(await Bun.stdin.text());
  const setelan = m.setelan ?? {}, stb = pendek(m.host || 'STB', 60) + (m.ip ? ` (${m.ip})` : '');
  if (m.tombol === 'uji') {
    await kirim(setelan, `Pesan uji dari AzzuraPanel di ${stb}. Notifikasi sudah berfungsi.`);
    return 'Pesan uji terkirim. Periksa Telegram Anda.';
  }
  if (m.pemicu !== 'masalah') return 'Tidak ada yang perlu dikirim.';

  const saran = new Map((m.data?.masalah ?? []).map((x) => [x.judul, x.saran]));
  const baru = (m.data?.baru ?? []).map((j) => pendek(j, 200) + (saran.get(j) ? `\n  ${pendek(saran.get(j), 300)}` : ''));
  const selesai = setelan.kabari_selesai === 'tidak' ? [] : (m.data?.selesai ?? []).map((j) => pendek(j, 200));
  if (!baru.length && !selesai.length) return 'Tidak ada masalah baru, jadi tidak ada pesan yang dikirim.';
  await kirim(setelan, susun(`AzzuraPanel di ${stb}`, [['Masalah baru:', baru], ['Sudah selesai:', selesai]]));
  return `Pesan terkirim: ${baru.length} masalah baru, ${selesai.length} selesai.`;
}

try {
  console.log(await utama());
} catch (e) {
  console.log(e instanceof Gagal ? e.message : 'Pesan tidak terkirim karena data dari panel tidak terbaca.');
  process.exitCode = 1;
}
