// Layar terminal: menerjemahkan keluaran shell (urutan escape ala xterm) menjadi baris-baris huruf dan gayanya.
// Berkas ini tidak menyentuh halaman sama sekali; yang menggambarnya terminal.js.

// Gaya huruf: f warna huruf, b warna latar (-1 bawaan, 0 sampai 255 nomor warna, dari RGB ke atas warna penuh), s kumpulan
// sifat di bawah. Tiap gaya hanya dibuat sekali, jadi dua sel bergaya sama cukup dibandingkan dengan ===.
export const TEBAL = 1, REDUP = 2, MIRING = 4, GARIS = 8, BALIK = 16, SAMAR = 32, CORET = 64;
export const RGB = 0x1000000;
const semuaGaya = new Map();
function gaya(f, b, s) {
  const k = f + ',' + b + ',' + s;
  let g = semuaGaya.get(k);
  if (!g) {
    if (semuaGaya.size > 5000) semuaGaya.clear(); // gambar berwarna penuh bisa memakai ribuan warna
    semuaGaya.set(k, g = { f, b, s });
  }
  return g;
}
export const POLOS = gaya(-1, -1, 0);

const GAMBAR = Object.fromEntries([...'`afgjklmnopqrstuvwxyz{|}~'].map((c, i) => [c, [...'◆▒°±┘┐┌└┼⎺⎻─⎼⎽├┤┴┬│≤≥π≠£·'][i]]));
const reLebar = /[\u1100-\u115f\u2e80-\u303e\u3041-\ua4cf\uac00-\ud7a3\uf900-\ufaff\ufe30-\ufe6f\uff00-\uff60\uffe0-\uffe6\u{1f300}-\u{1f64f}\u{1f680}-\u{1f6ff}\u{1f900}-\u{1f9ff}\u{20000}-\u{3fffd}]/u;
const reTempel = /[\p{Mn}\p{Me}\u200b-\u200d\ufe00-\ufe0f]/u;

export class Layar {
  constructor(kolom, baris, { kirim = () => {}, judul = () => {} } = {}) {
    this.kirim = kirim;
    this.judul = judul;
    this.kolom = kolom;
    this.baris = baris;
    this.ulang();
  }

  ulang() {
    this.gaya = POLOS;
    this.isi = Array.from({ length: this.baris }, () => this.kosong());
    this.lepas = []; // baris yang tergulir keluar dan belum diambil penggambar
    this.hapusLepas = false; // riwayat yang sudah digambar diminta dihapus
    this.x = this.y = 0;
    this.tunda = false; // kolom terakhir terisi: huruf berikutnya baru pindah baris
    this.atas = 0;
    this.bawah = this.baris - 1;
    this.simpan = null;
    this.lain = null; // layar utama, disimpan selama layar cadangan dipakai (vim, less, htop)
    this.set = ['B', 'B'];
    this.pakai = 0;
    this.kursor = true;
    this.panah = false; // tombol panah mode aplikasi
    this.kurung = false; // tempelan dibungkus penanda
    this.asal = false;
    this.gulung = true;
    this.sisip = false;
    this.tikus = 0; // 0, 1000, 1002, 1003
    this.tikusBaru = false; // bentuk SGR (1006)
    this.akhirHuruf = ' ';
    this.keadaan = 0;
    this.param = '';
    this.semuaKotor = true;
  }

  kosong(g = this.gaya) {
    const latar = g.b === -1 ? POLOS : gaya(-1, g.b, 0);
    return { h: new Array(this.kolom).fill(' '), g: new Array(this.kolom).fill(latar), kotor: true };
  }

  ukuran(kolom, baris) {
    if (kolom === this.kolom && baris === this.baris) return;
    const lama = this.baris;
    this.kolom = kolom;
    this.baris = baris;
    const pas = (isi, y, riwayat) => {
      while (isi.length > baris) { // yang di bawah kursor dibuang dulu, baru yang paling atas masuk riwayat
        if (isi.length - 1 > y) isi.pop();
        else { const b = isi.shift(); if (riwayat) this.lepas.push(b); y--; }
      }
      while (isi.length < baris) isi.push(this.kosong(POLOS));
      for (const b of isi) {
        b.h.length = Math.min(b.h.length, kolom);
        b.g.length = b.h.length;
        while (b.h.length < kolom) { b.h.push(' '); b.g.push(POLOS); }
        b.kotor = true;
      }
      return Math.max(0, Math.min(y, baris - 1));
    };
    this.y = pas(this.isi, this.y, !this.lain);
    if (this.lain) this.lain.y = pas(this.lain.isi, this.lain.y, true);
    this.x = Math.min(this.x, kolom - 1);
    this.tunda = false;
    if (lama !== baris) { this.atas = 0; this.bawah = baris - 1; }
    this.bawah = Math.min(this.bawah, baris - 1);
    this.semuaKotor = true;
  }

  // ---- pembaca ----

  tulis(t) {
    for (let i = 0; i < t.length; i++) {
      const c = t.charCodeAt(i);
      switch (this.keadaan) {
        case 0:
          if (c >= 32 && (c < 127 || c > 159)) {
            let j = i + 1;
            while (j < t.length && (c < 127 ? t.charCodeAt(j) >= 32 && t.charCodeAt(j) < 127 : t.charCodeAt(j) > 159)) j++;
            this.cetak(t.slice(i, j), c < 127);
            i = j - 1;
          } else this.kendali(c);
          break;
        case 1: this.esc(t[i], c); break;
        case 2: // CSI
          if (c >= 0x40 && c <= 0x7e) { this.keadaan = 0; this.csi(t[i], this.param); }
          else if (c === 27) { this.keadaan = 1; this.param = ''; }
          else if (c < 32) this.kendali(c);
          else if (this.param.length < 256) this.param += t[i];
          break;
        case 3: // OSC, berakhir dengan BEL atau ESC \
        case 4: // DCS, APC, PM, SOS: dilewati
          if (c === 7 && this.keadaan === 3 || c === 0x9c) { this.osc(); this.keadaan = 0; }
          else if (c === 27) { this.osc(); this.keadaan = 1; }
          else if (c === 24 || c === 26) this.keadaan = 0;
          else if (this.keadaan === 3 && this.param.length < 1024) this.param += t[i];
          break;
        case 5: this.set[0] = t[i]; this.keadaan = 0; break;
        case 6: this.set[1] = t[i]; this.keadaan = 0; break;
        default: this.keadaan = 0; // satu huruf yang dilewati
      }
    }
  }

  kendali(c) {
    if (c === 27) { this.keadaan = 1; this.param = ''; }
    else if (c === 13) { this.x = 0; this.tunda = false; }
    else if (c >= 10 && c <= 12) this.turun();
    else if (c === 8) { this.x = Math.max(0, this.x - 1); this.tunda = false; }
    else if (c === 9) this.tab(1);
    else if (c === 14) this.pakai = 1;
    else if (c === 15) this.pakai = 0;
  }

  esc(s) {
    this.keadaan = 0;
    this.param = '';
    switch (s) {
      case '[': this.keadaan = 2; break;
      case ']': this.keadaan = 3; break;
      case 'P': case '_': case '^': case 'X': this.keadaan = 4; break;
      case '(': this.keadaan = 5; break;
      case ')': this.keadaan = 6; break;
      case '*': case '+': case '#': case '%': case ' ': this.keadaan = 7; break;
      case '7': this.ingat(); break;
      case '8': this.pulih(); break;
      case 'D': this.turun(); break;
      case 'E': this.x = 0; this.turun(); break;
      case 'M': this.naik(); break;
      case 'c': this.ulang(); this.hapusLepas = true; break;
      default: // penutup OSC (\) dan yang tidak dikenal
    }
  }

  osc() {
    const m = this.keadaan === 3 && this.param.match(/^[02];(.*)$/s);
    if (m) this.judul(m[1].replace(/[\x00-\x1f]/g, ''));
    this.param = '';
  }

  // ---- mencetak ----

  cetak(t, ascii) {
    if (ascii && this.set[this.pakai] !== '0') {
      for (let i = 0; i < t.length; i++) this.huruf(t[i], 1);
      return;
    }
    for (const c of t) {
      if (this.set[this.pakai] === '0' && GAMBAR[c]) this.huruf(GAMBAR[c], 1);
      else if (!ascii && reTempel.test(c)) this.tempel(c);
      else this.huruf(c, !ascii && reLebar.test(c) ? 2 : 1);
    }
  }

  // tempel menambahkan tanda (aksen, penyambung emoji) ke huruf terakhir.
  tempel(c) {
    const b = this.isi[this.y];
    let x = this.tunda ? this.x : this.x - 1;
    if (x > 0 && b.h[x] === '') x--;
    if (x >= 0 && b.h[x].length < 16) { b.h[x] += c; b.kotor = true; }
  }

  huruf(c, lebar) {
    if (this.tunda && this.gulung || lebar === 2 && this.x === this.kolom - 1 && this.gulung) {
      this.x = 0;
      this.turun();
      this.isi[this.y].sambung = true;
    }
    this.tunda = false;
    const b = this.isi[this.y];
    if (this.sisip) this.geser(b, this.x, lebar);
    if (b.h[this.x] === '' && this.x > 0) b.h[this.x - 1] = ' '; // separuh huruf lebar tertimpa
    b.h[this.x] = c;
    b.g[this.x] = this.gaya;
    if (lebar === 2 && this.x + 1 < this.kolom) { b.h[this.x + 1] = ''; b.g[this.x + 1] = this.gaya; }
    const n = this.x + lebar;
    if (b.h[n] === '') b.h[n] = ' ';
    b.kotor = true;
    this.akhirHuruf = c;
    if (n >= this.kolom) { this.x = this.kolom - 1; this.tunda = true; } else this.x = n;
  }

  geser(b, x, n) {
    n = Math.min(n, this.kolom - x);
    b.h.splice(x, 0, ...new Array(n).fill(' '));
    b.g.splice(x, 0, ...new Array(n).fill(this.gaya));
    b.h.length = b.g.length = this.kolom;
    b.kotor = true;
  }

  turun() {
    this.tunda = false;
    if (this.y === this.bawah) this.gulir(1);
    else if (this.y < this.baris - 1) this.y++;
  }

  naik() {
    this.tunda = false;
    if (this.y === this.atas) this.gulir(-1);
    else if (this.y > 0) this.y--;
  }

  // gulir menggeser isi daerah gulir: ke atas kalau n positif. Yang keluar dari layar utama masuk riwayat.
  gulir(n, atas = this.atas, riwayat = true) {
    const besar = this.bawah - atas + 1;
    for (let i = Math.min(Math.abs(n), besar); i > 0; i--) {
      if (n > 0) {
        const [b] = this.isi.splice(atas, 1);
        if (riwayat && atas === 0 && !this.lain) {
          this.lepas.push(b);
          if (this.lepas.length > 4000) this.lepas.splice(0, 2000);
        }
        this.isi.splice(this.bawah, 0, this.kosong());
      } else {
        this.isi.splice(this.bawah, 1);
        this.isi.splice(atas, 0, this.kosong());
      }
    }
    this.semuaKotor = true;
  }

  tab(n) {
    this.tunda = false;
    for (; n > 0; n--) this.x = Math.min(this.kolom - 1, (this.x >> 3) + 1 << 3);
    for (; n < 0; n++) this.x = Math.max(0, this.x - 1 >> 3 << 3);
  }

  ke(x, y) {
    const [a, b] = this.asal ? [this.atas, this.bawah] : [0, this.baris - 1];
    this.x = Math.max(0, Math.min(x, this.kolom - 1));
    this.y = Math.max(a, Math.min(y + a, b));
    this.tunda = false;
  }

  hapus(b, dari, sampai) {
    const g = this.gaya.b === -1 ? POLOS : gaya(-1, this.gaya.b, 0);
    if (b.h[dari] === '' && dari > 0) b.h[dari - 1] = ' ';
    if (b.h[sampai] === '') b.h[sampai] = ' ';
    b.h.fill(' ', dari, sampai);
    b.g.fill(g, dari, sampai);
    b.kotor = true;
  }

  ingat() { this.simpan = { x: this.x, y: this.y, gaya: this.gaya, set: [...this.set], pakai: this.pakai, asal: this.asal, tunda: this.tunda }; }
  pulih() {
    const s = this.simpan || { x: 0, y: 0, gaya: POLOS, set: ['B', 'B'], pakai: 0, asal: false, tunda: false };
    Object.assign(this, s, { set: [...s.set], x: Math.min(s.x, this.kolom - 1), y: Math.min(s.y, this.baris - 1) });
  }

  layarLain(masuk) {
    if (masuk === !!this.lain) return;
    if (masuk) {
      this.lain = { isi: this.isi, y: this.y };
      this.isi = Array.from({ length: this.baris }, () => this.kosong());
    } else {
      this.isi = this.lain.isi;
      this.lain = null;
    }
    this.semuaKotor = true;
  }

  // ---- perintah CSI ----

  csi(akhir, teks) {
    const tanda = /^[?>=<]/.test(teks) ? teks[0] : '', antara = teks.match(/[ -/]+$/)?.[0] || '';
    const p = teks.slice(tanda.length, teks.length - antara.length).split(';');
    const n = (i, bawaan = 1) => Math.min(parseInt(p[i], 10) || bawaan, 9999);
    if (antara) {
      if (antara === '!' && akhir === 'p') { // setel ulang halus
        Object.assign(this, { kursor: true, panah: false, asal: false, gulung: true, sisip: false, atas: 0, bawah: this.baris - 1, gaya: POLOS, set: ['B', 'B'], pakai: 0, simpan: null });
      }
      return;
    }
    if (tanda === '?' && (akhir === 'h' || akhir === 'l')) return p.forEach((x) => this.mode(Number(x), akhir === 'h'));
    if (tanda) {
      if (tanda === '>' && akhir === 'c') this.kirim('\x1b[>0;0;0c');
      return;
    }
    const b = this.isi[this.y];
    switch (akhir) {
      case 'A': this.y = Math.max(this.y >= this.atas ? this.atas : 0, this.y - n(0)); this.tunda = false; break;
      case 'B': case 'e': this.y = Math.min(this.y <= this.bawah ? this.bawah : this.baris - 1, this.y + n(0)); this.tunda = false; break;
      case 'C': case 'a': this.x = Math.min(this.kolom - 1, this.x + n(0)); this.tunda = false; break;
      case 'D': this.x = Math.max(0, this.x - n(0)); this.tunda = false; break;
      case 'E': this.csi('B', teks); this.x = 0; break;
      case 'F': this.csi('A', teks); this.x = 0; break;
      case 'G': case '`': this.x = Math.min(this.kolom, n(0)) - 1; this.tunda = false; break;
      case 'H': case 'f': this.ke(n(1) - 1, n(0) - 1); break;
      case 'd': this.ke(this.x, n(0) - 1); break;
      case 'I': this.tab(Math.min(n(0), this.kolom)); break;
      case 'Z': this.tab(-Math.min(n(0), this.kolom)); break;
      case 'J': {
        const m = n(0, 0);
        if (m === 3) { this.lepas = []; this.hapusLepas = true; break; }
        this.tunda = false;
        if (m === 0) this.hapus(b, this.x, this.kolom);
        if (m === 1) this.hapus(b, 0, this.x + 1);
        for (let y = m === 0 ? this.y + 1 : 0; y < (m === 1 ? this.y : this.baris); y++) this.hapus(this.isi[y], 0, this.kolom);
        break;
      }
      case 'K': { const m = n(0, 0); this.tunda = false; this.hapus(b, m === 0 ? this.x : 0, m === 1 ? this.x + 1 : this.kolom); break; }
      case 'X': this.tunda = false; this.hapus(b, this.x, Math.min(this.kolom, this.x + n(0))); break;
      case '@': this.tunda = false; this.geser(b, this.x, n(0)); break;
      case 'P': {
        const k = Math.min(n(0), this.kolom - this.x);
        this.tunda = false;
        b.h.splice(this.x, k);
        b.g.splice(this.x, k);
        while (b.h.length < this.kolom) { b.h.push(' '); b.g.push(this.gaya.b === -1 ? POLOS : gaya(-1, this.gaya.b, 0)); }
        b.kotor = true;
        break;
      }
      case 'L': case 'M':
        if (this.y >= this.atas && this.y <= this.bawah) { this.gulir(akhir === 'M' ? n(0) : -n(0), this.y, false); this.x = 0; this.tunda = false; }
        break;
      case 'S': this.gulir(n(0)); break;
      case 'T': this.gulir(-n(0)); break;
      case 'b': for (let i = Math.min(n(0), this.kolom * this.baris); i > 0; i--) this.huruf(this.akhirHuruf, 1); break;
      case 'c': this.kirim('\x1b[?1;2c'); break;
      case 'n':
        if (n(0, 0) === 5) this.kirim('\x1b[0n');
        if (n(0, 0) === 6) this.kirim(`\x1b[${this.y + 1 - (this.asal ? this.atas : 0)};${this.x + 1}R`);
        break;
      case 'h': case 'l': if (p.includes('4')) this.sisip = akhir === 'h'; break;
      case 'm': this.warnai(teks); break;
      case 'r': {
        const a = n(0) - 1, z = Math.min(n(1, this.baris), this.baris) - 1;
        if (a < z) { this.atas = a; this.bawah = z; this.ke(0, 0); }
        break;
      }
      case 's': this.ingat(); break;
      case 'u': this.pulih(); break;
      default: // tidak didukung: diabaikan
    }
  }

  mode(m, nyala) {
    switch (m) {
      case 1: this.panah = nyala; break;
      case 6: this.asal = nyala; this.ke(0, 0); break;
      case 7: this.gulung = nyala; break;
      case 25: this.kursor = nyala; break;
      case 47: case 1047: this.layarLain(nyala); break;
      case 1048: if (nyala) this.ingat(); else this.pulih(); break;
      case 1049:
        if (nyala && !this.lain) { this.ingat(); this.layarLain(true); }
        else if (!nyala && this.lain) { this.layarLain(false); this.pulih(); }
        break;
      case 1000: case 1002: case 1003: this.tikus = nyala ? m : 0; break;
      case 1006: this.tikusBaru = nyala; break;
      case 2004: this.kurung = nyala; break;
      default:
    }
  }

  warnai(teks) {
    let { f, b, s } = this.gaya;
    const p = teks.replace(/(^|;)4:(\d+)/g, (_, a, n) => a + (n === '0' ? '24' : '4')).replace(/:/g, ';').split(';').map(Number);
    // 38 dan 48 diikuti 5;nomor atau 2;merah;hijau;biru.
    const lanjut = (i) => {
      if (p[i + 1] === 5) return [p[i + 2] & 255, i + 2];
      if (p[i + 1] === 2) {
        const k = teks.includes(':') && p.length - i > 5 ? i + 3 : i + 2; // bentuk 38:2::m:h:b punya satu isian kosong
        return [RGB + ((p[k] & 255) << 16 | (p[k + 1] & 255) << 8 | p[k + 2] & 255), k + 2];
      }
      return [-1, p.length];
    };
    for (let i = 0; i < p.length; i++) {
      const c = p[i] || 0;
      if (c === 0) { f = b = -1; s = 0; }
      else if (c === 1) s |= TEBAL;
      else if (c === 2) s |= REDUP;
      else if (c === 3) s |= MIRING;
      else if (c === 4) s |= GARIS;
      else if (c === 7) s |= BALIK;
      else if (c === 8) s |= SAMAR;
      else if (c === 9) s |= CORET;
      else if (c === 21 || c === 22) s &= ~(TEBAL | REDUP);
      else if (c === 23) s &= ~MIRING;
      else if (c === 24) s &= ~GARIS;
      else if (c === 27) s &= ~BALIK;
      else if (c === 28) s &= ~SAMAR;
      else if (c === 29) s &= ~CORET;
      else if (c >= 30 && c <= 37) f = c - 30;
      else if (c === 38) [f, i] = lanjut(i);
      else if (c === 39) f = -1;
      else if (c >= 40 && c <= 47) b = c - 40;
      else if (c === 48) [b, i] = lanjut(i);
      else if (c === 49) b = -1;
      else if (c >= 90 && c <= 97) f = c - 82;
      else if (c >= 100 && c <= 107) b = c - 92;
    }
    this.gaya = gaya(f, b, s);
  }
}

// ---- tombol ----

const KHUSUS = { ArrowUp: 'A', ArrowDown: 'B', ArrowRight: 'C', ArrowLeft: 'D', Home: 'H', End: 'F' };
const NOMOR = { Insert: 2, Delete: 3, PageUp: 5, PageDown: 6, F5: 15, F6: 17, F7: 18, F8: 19, F9: 20, F10: 21, F11: 23, F12: 24 };
const FUNGSI = { F1: 'P', F2: 'Q', F3: 'R', F4: 'S' };

// kodeTombol memberi urutan yang dikirim untuk satu tombol, atau null kalau tombol itu bukan urusan terminal.
export function kodeTombol({ key, ctrl, alt, shift }, panah) {
  const m = 1 + (shift ? 1 : 0) + (alt ? 2 : 0) + (ctrl ? 4 : 0);
  if (KHUSUS[key]) return m > 1 ? `\x1b[1;${m}${KHUSUS[key]}` : (panah ? '\x1bO' : '\x1b[') + KHUSUS[key];
  if (FUNGSI[key]) return m > 1 ? `\x1b[1;${m}${FUNGSI[key]}` : '\x1bO' + FUNGSI[key];
  if (NOMOR[key]) return `\x1b[${NOMOR[key]}${m > 1 ? ';' + m : ''}~`;
  const awal = alt ? '\x1b' : '';
  switch (key) {
    case 'Enter': return awal + '\r';
    case 'Tab': return shift ? '\x1b[Z' : '\t';
    case 'Escape': return '\x1b';
    case 'Backspace': return awal + (ctrl ? '\b' : '\x7f');
    default:
  }
  if ([...key].length !== 1) return null;
  if (!ctrl) return awal + key;
  const c = key.toUpperCase().charCodeAt(0);
  if (key === ' ' || key === '2') return awal + '\0';
  if (key === '/') return awal + '\x1f';
  if (key === '?') return awal + '\x7f';
  return c >= 64 && c < 96 ? awal + String.fromCharCode(c - 64) : null;
}
