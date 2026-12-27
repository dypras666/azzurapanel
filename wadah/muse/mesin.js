// Menjaga satu sesi Muse: dinyalakan saat dipakai, ditutup saat menganggur, dan dimulai ulang kalau sambungannya rusak.
export class Mesin {
	constructor(buat, { tidurMs = 10 * 60_000, slot = 2, log = console.log } = {}) {
		Object.assign(this, { buat, tidurMs, slot, log, muse: null, dipakai: 0, antre: [], jam: null, galat: '', terakhir: null });
	}
	get nyala() { return !!this.muse; }

	async pakai(kerja) {
		if (this.slot > 0) this.slot--; else await new Promise((ok) => this.antre.push(ok));
		clearTimeout(this.jam);
		this.dipakai++;
		const muse = (this.muse ??= this.buat());
		try {
			const hasil = await kerja(muse);
			this.galat = '';
			this.terakhir = new Date();
			return hasil;
		} catch (e) {
			if (/^Belum login/.test(e?.message)) e.message = 'login Muse sudah habis, sambungkan akunnya lagi';
			this.galat = String(e?.message ?? e).split('\n')[0].slice(0, 300);
			this.log('Muse:', this.galat);
			// Halaman Muse yang putus tidak pulih sendiri, jadi permintaan berikutnya memakai browser baru.
			if (this.muse === muse && !e?.salahIsi) { this.muse = null; muse.close().catch(() => {}); }
			throw e;
		} finally {
			this.dipakai--;
			const lanjut = this.antre.shift();
			if (lanjut) lanjut(); else this.slot++;
			if (!this.dipakai && this.tidurMs) { this.jam = setTimeout(() => this.tutup(), this.tidurMs); this.jam.unref(); }
		}
	}
	async tutup() { clearTimeout(this.jam); const m = this.muse; this.muse = null; await m?.close().catch(() => {}); }
}
