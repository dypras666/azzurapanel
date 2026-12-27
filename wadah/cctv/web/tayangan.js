// Satu gambar kamera di dinding: satu WebSocket dan satu pemutar. Percakapannya dengan STB dijelaskan di langsung.go.
const Sumber = window.ManagedMediaSource || window.MediaSource; // iPhone hanya punya yang pertama

export class Tayangan {
  constructor(nama, { pilih, kabar }) {
    this.nama = nama;
    this.kabar = kabar; // menerima kabar gerak dan bicara dari STB
    this.antre = [];
    this.video = Object.assign(document.createElement('video'), { muted: true, autoplay: true, playsInline: true, disableRemotePlayback: true });
    this.video.addEventListener('playing', () => this.tulis(''));
    this.ket = document.createElement('p');
    this.tombol = Object.assign(document.createElement('button'), { type: 'button', onclick: pilih });
    this.tombol.append(Object.assign(document.createElement('span'), { textContent: nama }));
    this.kotak = Object.assign(document.createElement('div'), { className: 'petak' });
    this.kotak.append(this.video, this.ket, this.tombol);
    this.sambung();
    this.jaga = setInterval(() => { if (this.ws && Date.now() - this.terakhir > 15000) this.ulangi('Tidak ada gambar dari kamera'); }, 3000);
  }

  tulis(teks) { this.ket.textContent = teks; }
  kirim(isi) { if (this.ws?.readyState === 1) this.ws.send(isi instanceof ArrayBuffer ? isi : JSON.stringify(isi)); }

  sambung() {
    this.putus();
    this.tulis('Menyambung…');
    const u = new URL('api/langsung', location.origin);
    u.protocol = u.protocol.replace('http', 'ws');
    u.searchParams.set('kamera', this.nama);
    const ini = this.ws = new WebSocket(u);
    ini.binaryType = 'arraybuffer';
    this.terakhir = Date.now();
    let galat = '';
    ini.onmessage = ({ data }) => {
      if (ini !== this.ws) return;
      this.terakhir = Date.now();
      if (typeof data !== 'string') { this.antre.push(data); this.dorong(); return; }
      const j = JSON.parse(data);
      if (j.codec) this.siapkan(j.codec);
      if (j.galat) galat = j.galat;
      if (j.gerak || j.bicara) this.kabar(this, j);
    };
    ini.onclose = () => { if (ini === this.ws) this.ulangi(galat || 'Sambungan ke STB terputus'); };
  }

  putus() {
    clearTimeout(this.ulang);
    const lama = this.ws;
    this.ws = null;
    lama?.close();
  }

  ulangi(sebab) {
    this.putus();
    this.kabar(this, { putus: true });
    this.tulis(sebab + '. Mencoba lagi…');
    this.ulang = setTimeout(() => this.sambung(), 3000);
  }

  bersih() {
    this.antre = [];
    this.wadah = this.ms = null;
    if (this.video.src) { URL.revokeObjectURL(this.video.src); this.video.removeAttribute('src'); this.video.load(); }
  }

  buang() {
    clearInterval(this.jaga);
    this.putus();
    this.bersih();
    this.kotak.remove();
  }

  siapkan(codec) {
    const jenis = `video/mp4; codecs="${codec}"`;
    if (!Sumber?.isTypeSupported(jenis)) { this.putus(); this.tulis('Browser ini tidak bisa memutar gambar kamera. Coba Chrome, atau iPhone dengan iOS 17.1 ke atas.'); return; }
    this.bersih();
    const ini = this.ms = new Sumber();
    this.video.src = URL.createObjectURL(ini);
    ini.addEventListener('sourceopen', () => {
      if (ini !== this.ms || this.wadah) return;
      this.wadah = ini.addSourceBuffer(jenis);
      this.wadah.addEventListener('updateend', () => this.dorong());
      this.dorong();
    });
  }

  // dorong memasukkan potongan yang sudah datang, membuang yang lama, dan menjaga supaya gambarnya tidak tertinggal.
  dorong() {
    const { video, wadah, ms } = this;
    if (!wadah || wadah.updating || ms.readyState !== 'open') return;
    try {
      const b = video.buffered, n = b.length;
      if (n) {
        const akhir = b.end(n - 1), telat = akhir - video.currentTime;
        if (video.currentTime < b.start(n - 1) || telat > 4) video.currentTime = Math.max(b.start(n - 1), akhir - 0.4);
        video.playbackRate = telat > 1.2 ? 1.1 : 1;
        if (video.paused && !document.hidden) video.play().catch(() => {});
        if (video.currentTime - b.start(0) > 30) { wadah.remove(0, video.currentTime - 10); return; }
      }
      if (this.antre.length) { const l = this.antre; this.antre = []; wadah.appendBuffer(gabung(l)); }
    } catch { this.ulangi('Gambar terhenti'); }
  }
}

function gabung(l) {
  const out = new Uint8Array(l.reduce((n, x) => n + x.byteLength, 0));
  let i = 0;
  for (const x of l) { out.set(new Uint8Array(x), i); i += x.byteLength; }
  return out;
}
