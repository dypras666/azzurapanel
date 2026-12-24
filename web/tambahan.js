// Halaman milik plugin jenis halaman. Tiap halaman menyebut kunci pluginnya di isian "plugin", dan hanya muncul
// selama plugin itu terpasang dan aktif. Satu baris impor dan satu baris di daftar untuk tiap berkas halaman.
import { halamanAsisten } from './asisten.js';
import { halamanDbm } from './dbm.js';
import { halamanFm } from './fm.js';
import { halamanStatistik } from './statistik.js';
import { halamanWifi } from './wifi.js';

export const halamanTambahan = {
  ...halamanAsisten,
  ...halamanDbm,
  ...halamanFm,
  ...halamanStatistik,
  ...halamanWifi,
};
