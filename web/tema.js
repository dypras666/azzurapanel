// Dijalankan sebelum halaman digambar, supaya tidak berkedip saat memakai tema pilihan sendiri.
try {
  const t = localStorage.getItem('tema');
  if (t === 'terang' || t === 'gelap') document.documentElement.dataset.tema = t;
} catch { /* penyimpanan browser dimatikan: ikuti perangkat */ }
