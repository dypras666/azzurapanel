// Menyimpan halaman ujian supaya bisa dibuka lagi tanpa jaringan. Browser hanya menjalankan berkas ini lewat HTTPS
// (atau localhost). Lewat http://alamat-ip biasa berkas ini diabaikan, dan halaman harus tetap terbuka selama ujian.
const SIMPANAN = 'cbt-1';
const HALAMAN = ['./', 'gaya.css', 'skrip.js'];

self.addEventListener('install', (e) => e.waitUntil(caches.open(SIMPANAN).then((c) => c.addAll(HALAMAN)).then(() => self.skipWaiting())));
self.addEventListener('activate', (e) => e.waitUntil(
  caches.keys().then((k) => Promise.all(k.filter((x) => x !== SIMPANAN).map((x) => caches.delete(x)))).then(() => self.clients.claim())));

// Jaringan dulu supaya perbaikan halaman langsung sampai. Kalau tidak ada jaringan, pakai simpanan.
self.addEventListener('fetch', (e) => {
  const u = new URL(e.request.url);
  if (e.request.method !== 'GET' || u.origin !== location.origin || u.pathname.includes('/api/')) return;
  e.respondWith(fetch(e.request).then((r) => {
    if (r.ok) caches.open(SIMPANAN).then((c) => c.put(e.request, r.clone()));
    return r.clone();
  }).catch(() => caches.match(e.request, { ignoreSearch: true }).then((r) => r || Response.error())));
});
