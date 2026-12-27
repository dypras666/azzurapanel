// Pengolah mikrofon: menurunkan suara ke 8 kHz, bentuk yang dimengerti speaker kamera, dan mengirimnya tiap 50 ms.
registerProcessor('mik', class extends AudioWorkletProcessor {
  constructor() { super(); this.jumlah = 0; this.banyak = 0; this.maju = 0; this.isi = []; }
  process([masuk]) {
    for (const x of masuk[0] || []) {
      this.jumlah += x; this.banyak++; this.maju += 8000;
      if (this.maju < sampleRate) continue;
      this.maju -= sampleRate;
      this.isi.push(Math.max(-1, Math.min(1, this.jumlah / this.banyak)) * 32767);
      this.jumlah = this.banyak = 0;
      if (this.isi.length === 400) { const b = Int16Array.from(this.isi).buffer; this.port.postMessage(b, [b]); this.isi = []; }
    }
    return true;
  }
});
