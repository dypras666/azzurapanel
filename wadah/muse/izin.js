// Login halaman ini memakai login AzzuraPanel. Izinnya berbentuk waktu.acak.cap, dan capnya HMAC-SHA256 dengan sandi buatan panel.
// Lihat izinMasuk di panel/plugin.go.
import { createHmac, randomBytes, timingSafeEqual } from 'node:crypto';

export const sama = (a, b) => {
	const x = Buffer.from(String(a)), y = Buffer.from(String(b));
	return x.length === y.length && timingSafeEqual(x, y);
};
const cap = (sandi, jenis, isi) => createHmac('sha256', sandi).update(`${jenis}|${isi}`).digest('hex');

export function buatIzin(sandi, jenis, lamaDetik) {
	const isi = `${Math.floor(Date.now() / 1000) + lamaDetik}.${randomBytes(16).toString('hex')}`;
	return `${isi}.${cap(sandi, jenis, isi)}`;
}
/** Waktu berakhirnya dalam detik, atau 0 kalau tidak sah. */
export function periksaIzin(sandi, jenis, izin) {
	const i = String(izin ?? '').lastIndexOf('.');
	if (i < 0 || !sama(cap(sandi, jenis, izin.slice(0, i)), izin.slice(i + 1))) return 0;
	const habis = Number(izin.split('.')[0]);
	return habis > Date.now() / 1000 ? habis : 0;
}
