// Menanyakan ke STB apakah demo sedang hidup. STB-nya ada di rumah, jadi bisa saja sedang mati.
const ket = document.getElementById('keadaan');
try {
  const r = await fetch(ket.dataset.alamat, { cache: 'no-store', signal: AbortSignal.timeout(10000) });
  const { demo } = await r.json();
  ket.textContent = ket.dataset.hidup.replace('{menit}', Math.max(1, Math.round(demo.sisa / 60)));
} catch { ket.textContent = ket.dataset.mati; }
