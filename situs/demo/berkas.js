// Sistem berkas di memori untuk panel demo: pengganti globalThis.fs yang dipakai Go di browser.
// Isinya hilang begitu halaman ditutup atau dimuat ulang.
const S_DIR = 0o040000, S_REG = 0o100000, S_LNK = 0o120000;
export const TANDA = { O_WRONLY: 1, O_RDWR: 2, O_CREAT: 64, O_TRUNC: 512, O_APPEND: 1024, O_EXCL: 128, O_DIRECTORY: 65536 };

export class Galat extends Error {
  constructor(kode, jalur = '') { super(`${kode} ${jalur}`); this.code = kode; }
}

export function buatBerkas(tulisLog) {
  let nomor = 1;
  const simpul = (mode) => ({ ino: nomor++, mode, uid: 0, gid: 0, waktu: Date.now(), isi: null, panjang: 0, anak: null, tujuan: '' });
  const folder = (izin = 0o755) => Object.assign(simpul(S_DIR | izin), { anak: new Map() });
  const akar = folder(), terbuka = new Map();
  let fd = 10;
  const diFolder = (n) => (n.mode & 0o170000) === S_DIR, tautan = (n) => (n.mode & 0o170000) === S_LNK;
  const cwd = '/';
  const pecah = (j) => {
    const l = [];
    for (const r of (j.startsWith('/') ? j : cwd + j).split('/')) if (r === '..') l.pop(); else if (r && r !== '.') l.push(r);
    return l;
  };

  // cari memberi [folder induk, nama, simpul]. Simpulnya undefined kalau belum ada.
  function cari(jalur, ikut = true, dalam = 0) {
    if (dalam > 20) throw new Galat('ELOOP', jalur);
    const l = pecah(jalur);
    let induk = null, kini = akar, nama = '';
    for (let i = 0; i < l.length; i++) {
      if (!kini) throw new Galat('ENOENT', jalur);
      if (!diFolder(kini)) throw new Galat('ENOTDIR', jalur);
      induk = kini; nama = l[i]; kini = induk.anak.get(nama);
      if (kini && tautan(kini) && (ikut || i < l.length - 1)) {
        const t = kini.tujuan.startsWith('/') ? kini.tujuan : '/' + [...l.slice(0, i), kini.tujuan].join('/');
        return cari([t, ...l.slice(i + 1)].join('/'), ikut, dalam + 1);
      }
    }
    return [induk, nama, kini];
  }
  const ada = (jalur, ikut) => cari(jalur, ikut)[2] || (() => { throw new Galat('ENOENT', jalur); })();
  const pegang = (n) => terbuka.get(n) || (() => { throw new Galat('EBADF'); })();
  const muat = (n, butuh) => {
    if (n.isi && n.isi.length >= butuh) return;
    const baru = new Uint8Array(Math.max(butuh, (n.isi?.length || 0) * 2, 256));
    if (n.isi) baru.set(n.isi.subarray(0, n.panjang));
    n.isi = baru;
  };
  const potong = (n, p) => { muat(n, p); if (p < n.panjang) n.isi.fill(0, p, n.panjang); n.panjang = p; n.waktu = Date.now(); };
  const rinci = (n) => ({ dev: 1, ino: n.ino, mode: n.mode, nlink: 1, uid: n.uid, gid: n.gid, rdev: 0, size: n.panjang, blksize: 4096, blocks: Math.ceil(n.panjang / 512),
    atimeMs: n.waktu, mtimeMs: n.waktu, ctimeMs: n.waktu, isDirectory: () => diFolder(n) });

  const kerja = {
    open(jalur, tanda, izin) {
      let [induk, nama, n] = cari(jalur);
      if (n && tanda & TANDA.O_CREAT && tanda & TANDA.O_EXCL) throw new Galat('EEXIST', jalur);
      if (!n) {
        if (!(tanda & TANDA.O_CREAT)) throw new Galat('ENOENT', jalur);
        induk.anak.set(nama, n = simpul(S_REG | (izin & 0o777)));
      }
      if (diFolder(n) && tanda & 3) throw new Galat('EISDIR', jalur);
      if (!diFolder(n) && tanda & TANDA.O_DIRECTORY) throw new Galat('ENOTDIR', jalur);
      if (tanda & TANDA.O_TRUNC) potong(n, 0);
      terbuka.set(++fd, { n, letak: 0, tambah: !!(tanda & TANDA.O_APPEND) });
      return fd;
    },
    close(d) { pegang(d); terbuka.delete(d); },
    read(d, wadah, geser, panjang, letak) {
      const f = pegang(d), dari = letak ?? f.letak;
      if (diFolder(f.n)) throw new Galat('EISDIR');
      const b = f.n.isi ? f.n.isi.subarray(dari, Math.min(f.n.panjang, dari + panjang)) : new Uint8Array(0);
      wadah.set(b, geser);
      if (letak == null) f.letak += b.length;
      return b.length;
    },
    write(d, wadah, geser, panjang, letak) {
      const f = pegang(d), di = f.tambah ? f.n.panjang : letak ?? f.letak;
      muat(f.n, di + panjang);
      f.n.isi.set(wadah.subarray(geser, geser + panjang), di);
      f.n.panjang = Math.max(f.n.panjang, di + panjang);
      f.n.waktu = Date.now();
      if (letak == null) f.letak = di + panjang;
      return panjang;
    },
    stat: (j) => rinci(ada(j)),
    lstat: (j) => rinci(ada(j, false)),
    fstat: (d) => rinci(pegang(d).n),
    mkdir(j, izin) {
      const [induk, nama, n] = cari(j);
      if (n) throw new Galat('EEXIST', j);
      induk.anak.set(nama, folder(izin & 0o777));
    },
    readdir(j) {
      const n = ada(j);
      if (!diFolder(n)) throw new Galat('ENOTDIR', j);
      return [...n.anak.keys()];
    },
    unlink(j) {
      const [induk, nama, n] = cari(j, false);
      if (!n) throw new Galat('ENOENT', j);
      if (diFolder(n)) throw new Galat('EISDIR', j);
      induk.anak.delete(nama);
    },
    rmdir(j) {
      const [induk, nama, n] = cari(j, false);
      if (!n) throw new Galat('ENOENT', j);
      if (!diFolder(n)) throw new Galat('ENOTDIR', j);
      if (n.anak.size) throw new Galat('ENOTEMPTY', j);
      induk.anak.delete(nama);
    },
    rename(a, b) {
      const [ia, na, x] = cari(a, false), [ib, nb, y] = cari(b, false);
      if (!x) throw new Galat('ENOENT', a);
      if (x === y) return;
      if (diFolder(x) && pecah(b).join('/').startsWith(pecah(a).join('/') + '/')) throw new Galat('EINVAL', b);
      if (y && diFolder(y) !== diFolder(x)) throw new Galat(diFolder(y) ? 'EISDIR' : 'ENOTDIR', b);
      if (y && diFolder(y) && y.anak.size) throw new Galat('ENOTEMPTY', b);
      ia.anak.delete(na);
      ib.anak.set(nb, x);
    },
    link(a, b) {
      const n = ada(a, false), [induk, nama, y] = cari(b, false);
      if (y) throw new Galat('EEXIST', b);
      induk.anak.set(nama, n);
    },
    symlink(tujuan, j) {
      const [induk, nama, y] = cari(j, false);
      if (y) throw new Galat('EEXIST', j);
      induk.anak.set(nama, Object.assign(simpul(S_LNK | 0o777), { tujuan, panjang: tujuan.length }));
    },
    readlink(j) {
      const n = ada(j, false);
      if (!tautan(n)) throw new Galat('EINVAL', j);
      return n.tujuan;
    },
    truncate: (j, p) => potong(ada(j), p),
    ftruncate: (d, p) => potong(pegang(d).n, p),
    chmod(j, izin) { const n = ada(j); n.mode = n.mode & 0o170000 | izin & 0o7777; },
    fchmod(d, izin) { const { n } = pegang(d); n.mode = n.mode & 0o170000 | izin & 0o7777; },
    chown() {}, lchown() {}, fchown() {}, fsync() {},
    utimes(j, a, m) { ada(j).waktu = m * 1000; },
  };

  // Go memanggil dengan gaya Node: argumen terakhir adalah fungsi (galat, hasil).
  const fs = { constants: TANDA };
  for (const [nama, f] of Object.entries(kerja)) {
    fs[nama] = (...arg) => {
      const selesai = arg.pop();
      let hasil;
      if (nama === 'write' && (arg[0] === 1 || arg[0] === 2)) {
        tulisLog(new TextDecoder().decode(arg[1].subarray(arg[2], arg[2] + arg[3])));
        return selesai(null, arg[3]);
      }
      try { hasil = f(...arg); } catch (e) { return selesai(e instanceof Galat ? e : Object.assign(e, { code: 'EIO' })); }
      selesai(null, hasil);
    };
  }
  fs.writeSync = (d, b) => { tulisLog(new TextDecoder().decode(b)); return b.length; };
  kerja.mkdir('/tmp', 0o777);
  return fs;
}
