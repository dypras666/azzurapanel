// Dimuat sebelum halaman panel. Panggilan ke API panel dibelokkan ke pekerja.js, tempat panel demonya berjalan.
(() => {
  // ---- bahasa: ikut pilihan di situs, atau bahasa browser pada kunjungan pertama ----
  // Dulu bahasa Indonesia ditandai dengan menghapus "bahasa", jadi kunjungan lama yang hanya punya "situs-bahasa"
  // berarti Indonesia.
  let en = !/^(id|in|ms|jv|su)\b/i.test(navigator.language);
  try {
    const q = new URLSearchParams(location.search).get('bahasa');
    const mau = q || (localStorage.getItem('bahasa') ? '' : !localStorage.getItem('situs-bahasa') && en ? 'en' : 'id');
    if (mau) {
      localStorage.setItem('situs-bahasa', mau === 'en' ? 'en' : 'id');
      localStorage.setItem('bahasa', mau === 'en' ? 'en' : 'id');
    }
    if (q) history.replaceState(null, '', location.pathname + location.hash);
    en = localStorage.getItem('bahasa') === 'en';
  } catch { /* penyimpanan browser dimatikan: ikut bahasa browser */ }
  const T = en ? {
    muat: 'Loading the demo panel', ket: 'The whole panel runs in this browser tab. Nothing is sent to a server.', gagal: 'The demo could not start', coba: 'Try again', kembali: 'Back to the site',
    lokal: 'This address only exists in the example data, so it cannot be opened in the demo.', sandi: 'Demo password: ',
  } : {
    muat: 'Memuat panel demo', ket: 'Seluruh panelnya berjalan di tab browser ini. Tidak ada yang dikirim ke server.', gagal: 'Demo tidak bisa dijalankan', coba: 'Coba lagi', kembali: 'Kembali ke situs',
    lokal: 'Alamat ini hanya ada di data contoh, jadi tidak bisa dibuka di demo.', sandi: 'Sandi demo: ',
  };

  // ---- layar muat ----
  const el = (tag, kelas, teks) => { const e = document.createElement(tag); if (kelas) e.className = kelas; if (teks) e.textContent = teks; return e; };
  const layar = el('div', 'situs-muat'), batang = el('progress'), kabar = el('p', '', T.ket), judul = el('strong', '', T.muat);
  batang.max = 1;
  batang.setAttribute('aria-label', T.muat);
  layar.setAttribute('role', 'status');
  const logo = el('img'); logo.src = 'ikon.svg'; logo.alt = ''; logo.width = logo.height = 56;
  layar.append(logo, judul, batang, kabar);
  document.documentElement.append(layar);

  // ---- pekerja ----
  const antre = new Map(), terminal = new Map(), pekerja = new Worker('pekerja.js', { type: 'module' });
  let nomor = 0, siap, tolak;
  const jalan = new Promise((a, b) => { siap = a; tolak = b; });
  jalan.catch(() => {});
  const gagal = (pesan) => {
    tolak(new Error(pesan));
    antre.forEach((x) => x.tolak(new TypeError(pesan)));
    antre.clear();
    judul.textContent = T.gagal;
    kabar.textContent = pesan;
    const ulang = el('button', '', T.coba);
    ulang.onclick = () => location.reload();
    batang.replaceWith(ulang);
    document.documentElement.append(layar);
  };
  pekerja.onerror = (e) => gagal(e.message || 'worker');
  pekerja.onmessage = ({ data: d }) => {
    if (d.jenis === 'maju') { if (d.total) batang.value = Math.min(1, d.sudah / d.total); }
    else if (d.jenis === 'siap') {
      try { localStorage.setItem('versi-ditawarkan', d.versi); } catch { /* jendela pembaruan contoh tampil sekali */ }
      siap(); // ditandai dulu, supaya jendela pembaruan contoh tidak menutupi demonya
      layar.remove();
    }
    else if (d.jenis === 'gagal') gagal(d.pesan);
    else if (d.jenis === 'terminal') terminal.get(d.id)?.terima(d.isi);
    else { antre.get(d.id)?.selesai(d); antre.delete(d.id); }
  };
  async function tanya(metode, alamat, kepala, isi) {
    await jalan;
    return new Promise((selesai, tolakan) => {
      antre.set(++nomor, { selesai, tolak: tolakan });
      pekerja.postMessage({ id: nomor, metode, alamat, kepala, isi }, isi ? [isi] : []);
    });
  }
  const milikPanel = (jalur) => /^\/(api|sambutan)\/|^\/sehat$/.test(jalur);
  const isiBiner = async (isi) => (isi == null ? null : await new Response(isi).arrayBuffer());

  // ---- fetch dan XMLHttpRequest ----
  const fetchAsli = window.fetch.bind(window);
  window.fetch = async (masukan, o = {}) => {
    const alamat = typeof masukan === 'string' ? masukan : masukan.url;
    if (!alamat.startsWith('/')) return fetchAsli(masukan, o);
    if (!milikPanel(alamat.split('?')[0])) return fetchAsli('.' + alamat, o); // berkas tetap, misalnya kamus bahasa
    const d = await tanya(o.method || 'GET', alamat, { ...o.headers }, await isiBiner(o.body));
    return new Response([204, 304].includes(d.status) ? null : d.isi, { status: d.status, headers: d.kepala });
  };
  // Hanya bagian yang dipakai kirimBerkas di bagian.js.
  window.XMLHttpRequest = class {
    upload = {}; kepala = {}; status = 0; responseText = '';
    open(metode, alamat) { Object.assign(this, { metode, alamat }); }
    setRequestHeader(k, v) { this.kepala[k] = v; }
    async send(isi) {
      try {
        const b = await isiBiner(isi), n = b?.byteLength || 0;
        this.upload.onprogress?.({ lengthComputable: true, loaded: n, total: n || 1 });
        const d = await tanya(this.metode, this.alamat, this.kepala, b);
        this.status = d.status;
        this.responseText = new TextDecoder().decode(d.isi);
        this.onload?.();
      } catch { this.onerror?.(); }
    }
  };

  // ---- WebSocket: hanya yang dipakai halaman Terminal ----
  window.WebSocket = class {
    readyState = 0;
    constructor(alamat) {
      const u = new URL(alamat), angka = (k) => Number(u.searchParams.get(k));
      this.id = ++nomor;
      terminal.set(this.id, this);
      jalan.then(() => {
        if (this.readyState) return;
        this.readyState = 1;
        this.minta('buka', { kolom: angka('kolom'), baris: angka('baris') });
        this.onopen?.();
      }, () => this.close());
    }
    minta(aksi, x) { pekerja.postMessage({ id: this.id, terminal: aksi, ...x }); }
    send(isi) {
      if (typeof isi !== 'string') return this.minta('tulis', { isi: isi.slice().buffer });
      const { kolom, baris } = JSON.parse(isi);
      if (kolom) this.minta('ukuran', { kolom, baris });
    }
    terima(isi) {
      if (isi) return this.onmessage?.({ data: isi });
      this.onmessage?.({ data: '{"akhir":true}' });
      this.close();
    }
    close() {
      if (this.readyState === 3) return;
      if (this.readyState === 1) this.minta('tutup');
      this.readyState = 3;
      terminal.delete(this.id);
      setTimeout(() => this.onclose?.());
    }
  };

  // ---- tautan ----
  function beriTahu(teks) {
    document.querySelector('.situs-kabar')?.remove();
    const k = el('div', 'situs-kabar', teks);
    k.setAttribute('role', 'status');
    (document.querySelector('dialog[open]') || document.body).append(k);
    setTimeout(() => k.remove(), 4500);
  }
  async function bukaDariPanel(a, u) {
    const tab = a.download ? null : window.open('', '_blank');
    const d = await tanya('GET', u.pathname + u.search, {});
    if (d.status >= 400) {
      tab?.close();
      return beriTahu(JSON.parse(new TextDecoder().decode(d.isi)).galat);
    }
    let isi = d.isi;
    if (u.pathname.startsWith('/sambutan')) { // gayanya diminta lewat alamat, padahal halaman blob tidak punya server
      let teks = new TextDecoder().decode(isi);
      for (const [penuh, jalur] of [...teks.matchAll(/"(\/sambutan\/[^"]+)"/g)]) {
        const x = await tanya('GET', jalur, {});
        if (x.status < 400) teks = teks.replace(penuh, `"${URL.createObjectURL(new Blob([x.isi], { type: x.kepala['Content-Type'] }))}"`);
      }
      isi = teks;
    }
    const url = URL.createObjectURL(new Blob([isi], { type: d.kepala['Content-Type'] }));
    if (tab) tab.location = url;
    else { const t = el('a'); t.href = url; t.download = a.download; t.click(); }
    setTimeout(() => URL.revokeObjectURL(url), 60000);
  }
  const contoh = /(^|\.)(contoh-toko\.com|tokobaru\.id|trycloudflare\.com)$|(^|\.)contoh[.-]|\.(test|example)$/;
  addEventListener('click', (e) => {
    const a = e.target.closest?.('a[href]');
    if (!a || a.getAttribute('href').startsWith('#')) return;
    const u = new URL(a.href);
    if (u.protocol === 'blob:') return;
    if (milikPanel(u.pathname) && (u.origin === location.origin || u.hostname === location.hostname)) {
      e.preventDefault();
      bukaDariPanel(a, u);
    } else if (u.origin !== location.origin && (u.protocol === 'http:' || contoh.test(u.hostname))) {
      e.preventDefault();
      beriTahu(T.lokal);
    }
  }, true);

  // ---- tautan pulang di pita demo, dan sandi di halaman masuk ----
  const hias = () => {
    const pita = document.querySelector('.pita-wadah .pita:last-child');
    if (pita && !pita.querySelector('a')) { const a = el('a', '', T.kembali); a.href = en ? '../en/' : '../'; pita.append(' ', a); }
    const sandi = document.querySelector('.gerbang input[type=password], .masuk input[type=password]');
    if (sandi && !document.querySelector('.situs-sandi')) {
      const p = el('p', 'situs-sandi', T.sandi);
      p.append(el('code', '', 'azzura-demo'));
      sandi.closest('form')?.append(p);
    }
  };
  addEventListener('DOMContentLoaded', () => {
    const akar = document.getElementById('akar');
    new MutationObserver(() => {
      hias();
      const w = document.querySelector('.pita-wadah');
      if (w && !w.dataset.situs) { w.dataset.situs = '1'; new MutationObserver(hias).observe(w, { childList: true }); }
    }).observe(akar, { childList: true });
  });
})();
