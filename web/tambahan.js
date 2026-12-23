// Halaman milik plugin jenis halaman. Tiap halaman menyebut kunci pluginnya di isian "plugin", dan hanya muncul
// selama plugin itu terpasang dan aktif. Satu baris impor dan satu baris di daftar untuk tiap berkas halaman.
import { halamanDbm } from './dbm.js';

export const halamanTambahan = {
  ...halamanDbm,
};
