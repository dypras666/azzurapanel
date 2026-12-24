// Tombol salin untuk perintah pemasangan.
const tombol = document.getElementById('salin'), awal = tombol.textContent;
tombol.addEventListener('click', async () => {
  const kode = document.getElementById('perintah');
  try {
    await navigator.clipboard.writeText(kode.textContent);
    tombol.textContent = tombol.dataset.sudah;
    setTimeout(() => { tombol.textContent = awal; }, 2000);
  } catch { getSelection().selectAllChildren(kode); /* papan klip ditolak: teksnya dipilihkan */ }
});
