// Dijalankan sebelum halaman digambar, supaya tema, gambar latar, dan efek kaca pilihan sendiri tidak berkedip.
try {
  const d = document.documentElement, s = localStorage, t = s.getItem('tema'), l = s.getItem('latar'), g = s.getItem('latar-gambar'), k = s.getItem('kaca');
  if (t === 'terang' || t === 'gelap') d.dataset.tema = t;
  if (l && /^[a-z]{1,16}$/.test(l)) d.dataset.latar = l;
  if (g && /^data:image\/jpeg;base64,[A-Za-z0-9+/=]+$/.test(g)) d.style.setProperty('--gambar-sendiri', `url("${g}")`);
  // Di layar HDMI STB sendiri (browser di perangkat ARM yang membuka alamat lokal) efek kaca bawaannya mati, supaya CPU-nya tetap diam.
  if (k === 'mati' || !k && /^(127\.0\.0\.1|localhost)$/.test(location.hostname) && /aarch64|armv/i.test(navigator.userAgent + navigator.platform)) d.dataset.kaca = 'mati';
} catch { /* penyimpanan browser dimatikan: ikuti perangkat dan latar bawaan */ }
