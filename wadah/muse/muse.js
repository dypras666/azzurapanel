// Klien Muse: menjalankan web app muse.ai di Chrome dengan profil login milik sendiri,
// membaca data lewat RPC internal halaman (tunnel Noise ke VM), dan mengirim pesan lewat composer.
import { chromium } from "playwright-core";
import os from "node:os";
import path from "node:path";
import fs from "node:fs";

export const PROFILE_DIR =
  process.env.MUSE_PROFILE_DIR || path.join(os.homedir(), ".muse-mcp", "profile");
// Mode server: sesi login disimpan sebagai storage state Playwright (cookies + localStorage + IndexedDB)
// alih-alih profil Chrome, supaya bisa dipindah dari Mac ke Linux.
export const STATE_FILE = process.env.MUSE_STORAGE_STATE || null;
const MUSE_URL = process.env.MUSE_URL || "https://muse.ai/";
const DOWNLOAD_DIR = process.env.MUSE_DOWNLOAD_DIR || path.join(os.homedir(), ".muse-mcp", "downloads");

// MUSE_LITE=1: mode hemat untuk server (hanya dipakai untuk suara): satu proses renderer, tanpa GPU,
// tanpa gambar/font/video, viewport kecil.
const LITE = process.env.MUSE_LITE === "1";
const LITE_ARGS = [
  "--disable-gpu",
  "--disable-dev-shm-usage",
  "--disable-extensions",
  "--disable-features=site-per-process,IsolateOrigins,Translate,MediaRouter,OptimizationHints",
  "--renderer-process-limit=1",
  "--mute-audio",
  "--no-first-run",
  "--disable-background-timer-throttling",
];

export function launchOptions(headless) {
  const opts = { headless };
  const channel = process.env.MUSE_BROWSER_CHANNEL || "chrome";
  if (process.env.MUSE_EXECUTABLE_PATH) opts.executablePath = process.env.MUSE_EXECUTABLE_PATH;
  else if (channel !== "headless-shell") opts.channel = channel; // headless-shell: bawaan Playwright, paling ringan
  if (LITE && process.env.MUSE_LITE_ARGS !== "0") opts.args = LITE_ARGS;
  return opts;
}
// Selector tidak bergantung bahasa UI; aria-label sebagai cadangan.
const COMPOSER =
  '[data-hatch-chat-composer-anchor] textarea, textarea[data-hatch-composer-prehydration-input], textarea[aria-label="Message"]';

// Hanya RPC baca yang boleh dipanggil lewat muse_rpc.
const READ_ONLY_RPC = /(^|\.)(list|get|history|search|status|health|catalog|details|inventory|settings|themes|unread_count|message_get)$/;

export class Muse {
  constructor({ headless = process.env.MUSE_HEADLESS !== "0" } = {}) {
    this.headless = headless;
    this.context = null;
    this.page = null;
    this.starting = null;
  }

  async start() {
    if (this.page && !this.page.isClosed()) return this.page;
    if (this.starting) return this.starting;
    this.starting = (async () => {
      const viewport = LITE ? { width: 800, height: 600 } : { width: 1280, height: 900 };
      const locale = process.env.MUSE_LOCALE || "en-US";
      if (STATE_FILE) {
        if (!fs.existsSync(STATE_FILE))
          throw new Error(`File sesi Muse tidak ada: ${STATE_FILE}. Ekspor dari Mac dengan \`npm run export-state\`.`);
        this.browser = await chromium.launch(launchOptions(this.headless));
        this.context = await this.browser.newContext({ storageState: STATE_FILE, viewport, locale });
      } else {
        fs.mkdirSync(PROFILE_DIR, { recursive: true });
        this.context = await chromium.launchPersistentContext(PROFILE_DIR, {
          ...launchOptions(this.headless),
          viewport,
          locale,
        });
      }
      if (LITE && process.env.MUSE_LITE_BLOCK !== "0")
        // Hanya file gambar/font/video yang dicegat; request lain (termasuk stream TTS) tidak disentuh.
        await this.context.route(/\.(png|jpe?g|gif|webp|avif|svg|ico|woff2?|ttf|otf|mp4|webm)(\?|$)/i, (route) => route.abort());
      this.page = this.context.pages()[0] || (await this.context.newPage());
      await this.page.goto(MUSE_URL, { waitUntil: "domcontentloaded" });
      await this.waitReady();
      await this.saveState();
      return this.page;
    })();
    try {
      return await this.starting;
    } finally {
      this.starting = null;
    }
  }

  async waitReady(timeoutMs = 60000) {
    const page = this.page;
    const deadline = Date.now() + timeoutMs;
    while (Date.now() < deadline) {
      const state = await page
        .evaluate((sel) => {
          const loginForm = document.querySelector('input[placeholder="Mobile number or email"]');
          if (loginForm) return "login";
          const rt = window.__hatchEarlyGatewayRuntimeState?.activeRuntime;
          const snap = rt?.getSnapshot?.();
          if (snap?.isConnected && document.querySelector(sel)) return "ready";
          return "loading";
        }, COMPOSER)
        .catch(() => "loading");
      if (state === "login")
        throw new Error(
          "Belum login ke Muse di profil MCP. Jalankan `npm run login` di folder muse-mcp, login, lalu tutup jendelanya."
        );
      if (state === "ready") return;
      await page.waitForTimeout(500);
    }
    throw new Error("Muse tidak siap dalam 60 detik (koneksi ke VM belum tersambung).");
  }

  async rpc(method, params = {}) {
    const page = await this.start();
    return page.evaluate(
      async ({ method, params }) => {
        const snap = window.__hatchEarlyGatewayRuntimeState.activeRuntime.getSnapshot();
        if (!snap.isConnected) await snap.ensureLiveConnection?.();
        return await snap.sendRequest(method, params);
      },
      { method, params }
    );
  }

  async readOnlyRpc(method, params) {
    if (!READ_ONLY_RPC.test(method))
      throw new Error(`RPC "${method}" tidak diizinkan: muse_rpc hanya untuk method baca (list/get/history/search/...).`);
    return this.rpc(method, params);
  }

  async listSessions({ archived = false } = {}) {
    const res = await this.rpc("sessions.list", archived ? { view: "archived" } : {});
    return res.sessions || [];
  }

  async primarySessionId() {
    const sessions = await this.listSessions();
    const primary = sessions.find((s) => s.is_primary);
    if (!primary) throw new Error("Chat utama Muse tidak ditemukan.");
    return primary.session_id;
  }

  async history(sessionId, limit = 20) {
    const res = await this.rpc("chat.history", { limit, session_id: sessionId });
    return (res.chat_events || []).map(simplifyEvent).filter(Boolean);
  }

  async chatState() {
    return this.page.evaluate(() => {
      const c = window.__hatch_store__.getState().chat;
      return { streaming: c.isStreaming, expecting: c.isExpectingBotResponse };
    });
  }

  // Kirim pesan ke chat utama lewat composer, lalu tunggu balasan selesai.
  async send(message, { timeoutMs = 180000, quietMs = 5000, pollMs = 1500 } = {}) {
    const page = await this.start();
    const sessionId = await this.primarySessionId();
    const before = await this.history(sessionId, 5);
    const baselineSeq = Math.max(0, ...before.map((m) => m.seq || 0));

    if (new URL(page.url()).pathname !== "/") {
      await page.goto(MUSE_URL, { waitUntil: "domcontentloaded" });
      await this.waitReady();
    }
    const box = page.locator(COMPOSER).first();
    await box.click();
    await box.fill(message);
    await box.press("Enter");

    const deadline = Date.now() + timeoutMs;
    let lastSig = "";
    let stableSince = Date.now();
    let fresh = [];
    while (Date.now() < deadline) {
      await page.waitForTimeout(pollMs);
      const events = await this.history(sessionId, 30);
      fresh = events.filter((m) => (m.seq || 0) > baselineSeq);
      const replies = fresh.filter((m) => m.role === "assistant");
      const { streaming, expecting } = await this.chatState();
      // Tanda tangan isi: berubah kalau ada pesan baru atau teks masih bertambah.
      const sig = fresh.map((m) => `${m.seq}:${m.text.length}:${m.ready}`).join("|");
      const allReady = fresh.every((m) => m.ready !== false);
      if (sig !== lastSig || streaming || expecting || !allReady) {
        lastSig = sig;
        stableSince = Date.now();
        continue;
      }
      if (replies.length > 0 && Date.now() - stableSince >= quietMs) {
        await this.saveState();
        return { session_id: sessionId, done: true, messages: fresh };
      }
    }
    return { session_id: sessionId, done: false, messages: fresh };
  }

  // Unduh file dari workspace VM Muse (lewat RPC fs.raw di tunnel Noise) ke disk lokal.
  // Daftar suara Muse (katalog sama dengan pemilih suara di aplikasi).
  async voices() {
    await this.start();
    const r = await this.rpc("voice.available_voices", {});
    return r.voices || [];
  }

  async activeVoice() {
    await this.start();
    const r = await this.rpc("voice.active_voice", {});
    return r.voice_id || r.voiceId || null;
  }

  // TTS Muse (/api/hatch/voice/tts/stream, sama dengan pratinjau suara di aplikasi). onChunk menerima
  // potongan MP3 begitu tiba, jadi audio bisa langsung diputar sebelum selesai. Mengembalikan MP3 utuh.
  async speak(text, { voiceId, onChunk } = {}) {
    await this.start();
    const page = this.page;
    this._ttsSinks ||= new Map();
    this._ttsPages ||= new WeakSet();
    if (!this._ttsPages.has(page)) {
      await page.exposeFunction("__museTtsChunk", (id, b64) => this._ttsSinks.get(id)?.(Buffer.from(b64, "base64")));
      this._ttsPages.add(page);
    }
    const vid = voiceId || (await this.activeVoice());
    const id = `${Date.now()}-${Math.random().toString(36).slice(2)}`;
    const chunks = [];
    this._ttsSinks.set(id, (b) => {
      chunks.push(b);
      onChunk?.(b);
    });
    try {
      await page.evaluate(
        async ({ id, vid, text }) => {
          const res = await fetch("/api/hatch/voice/tts/stream", {
            method: "POST",
            headers: { "Content-Type": "application/json", Accept: "text/event-stream" },
            body: JSON.stringify({ voiceId: vid, text, audioFormat: "mp3" }),
          });
          if (!res.ok || !res.body) throw new Error(`TTS Muse gagal: HTTP ${res.status}`);
          const reader = res.body.getReader();
          const dec = new TextDecoder();
          let buf = "";
          for (;;) {
            const { done, value } = await reader.read();
            if (done) return;
            buf += dec.decode(value, { stream: true });
            for (let m; (m = /\r?\n\r?\n/.exec(buf)); ) {
              const frame = buf.slice(0, m.index);
              buf = buf.slice(m.index + m[0].length);
              const data = frame.split(/\r?\n/).find((l) => l.startsWith("data:"))?.replace(/^data:\s*/, "");
              if (!data) continue;
              if (data === "[DONE]") return reader.cancel();
              let j;
              try {
                j = JSON.parse(data);
              } catch {
                continue;
              }
              if (j.type === "tts.done") return reader.cancel();
              if (j.type === "tts.delta" && j.audio) await window.__museTtsChunk(id, j.audio);
            }
          }
        },
        { id, vid, text: String(text).slice(0, 4000) },
      );
    } finally {
      this._ttsSinks.delete(id);
    }
    return Buffer.concat(chunks);
  }

  async downloadFile(filePath, saveTo) {
    const vmPath = toVmPath(filePath) || filePath;
    if (!vmPath.startsWith("/workspace/")) throw new Error(`Path harus di /workspace/ (dapat: ${filePath})`);
    await this.start();
    const res = await this.page.evaluate(async (p) => {
      const snap = window.__hatchEarlyGatewayRuntimeState.activeRuntime.getSnapshot();
      const blob = await snap.sendRequest("fs.raw", { path: p });
      if (!(blob instanceof Blob)) return { error: "fs.raw tidak mengembalikan file" };
      if (blob.size > 100 * 1024 * 1024) return { error: `File terlalu besar (${blob.size} byte)` };
      const buf = new Uint8Array(await blob.arrayBuffer());
      let bin = "";
      for (let i = 0; i < buf.length; i += 0x8000) bin += String.fromCharCode(...buf.subarray(i, i + 0x8000));
      return { type: blob.type, size: blob.size, b64: btoa(bin) };
    }, vmPath);
    if (res.error) throw new Error(res.error);
    const dir = saveTo && !path.extname(saveTo) ? saveTo : path.dirname(saveTo || path.join(DOWNLOAD_DIR, "x"));
    const target = saveTo && path.extname(saveTo) ? saveTo : path.join(dir, path.basename(vmPath));
    fs.mkdirSync(path.dirname(target), { recursive: true });
    fs.writeFileSync(target, Buffer.from(res.b64, "base64"));
    return { saved_to: target, mime: res.type, bytes: res.size };
  }

  // Simpan ulang sesi (cookie yang diperbarui server Meta) ke file storage state.
  async saveState() {
    if (!STATE_FILE || !this.context) return;
    const tmp = `${STATE_FILE}.tmp`;
    await this.context.storageState({ path: tmp, indexedDB: true }).catch(() => {});
    if (fs.existsSync(tmp)) {
      fs.renameSync(tmp, STATE_FILE);
      fs.chmodSync(STATE_FILE, 0o600);
    }
  }

  async close() {
    await this.saveState();
    await this.context?.close().catch(() => {});
    await this.browser?.close().catch(() => {});
    this.context = null;
    this.browser = null;
    this.page = null;
  }
}

// sandbox://workspace/... atau https://<vm>.metaaivm.com/media/raw/workspace/... -> /workspace/...
export function toVmPath(p) {
  if (!p) return null;
  if (p.startsWith("sandbox://")) return "/" + p.slice("sandbox://".length).replace(/^\/+/, "");
  const m = p.match(/\/(?:media|fs)\/raw\/(workspace\/[^?#]+)/);
  if (m) return "/" + decodeURIComponent(m[1]);
  if (p.startsWith("/workspace/")) return p;
  if (p.startsWith("workspace/")) return "/" + p;
  return null;
}

// Event "delta.presentation" berisi file hasil Muse (audio, gambar, video, dokumen).
function simplifyPresentation(e) {
  const p = e.payload || {};
  const data = p.data || {};
  const media = data[p.kind] || data.audio || data.image || data.video || data.file || null;
  const vmPath = toVmPath(media?.path || media?.variants?.original);
  if (!vmPath) return null;
  return {
    seq: e.seq,
    role: "assistant",
    message_id: e.message_id,
    at: e.occurred_at_ms ? new Date(e.occurred_at_ms).toISOString() : null,
    text: e.display_text || media.label || "",
    files: [
      {
        kind: p.kind,
        label: media.label || null,
        path: vmPath,
        mime: media.mime || null,
        bytes: media.byte_len ?? null,
        duration_ms: media.duration_ms ?? null,
      },
    ],
  };
}

function simplifyEvent(e) {
  if (e?.event_name === "delta.presentation") return simplifyPresentation(e);
  if (!e || !/^message\.(user|assistant)$/.test(e.event_name || "")) return null;
  return {
    seq: e.seq,
    role: e.role,
    message_id: e.message_id,
    at: e.occurred_at_ms ? new Date(e.occurred_at_ms).toISOString() : null,
    text: e.display_text ?? e.payload?.display_text ?? e.payload?.content ?? "",
    // false selama Muse masih mengetik (streaming)
    ready: e.display_text_ready !== false && !/stream|pending|progress/i.test(String(e.payload?.status || "")),
    files: (e.resources || [])
      .filter(Boolean)
      .map((r) => r.name || r.title || r.filename || r.resource_id)
      .filter(Boolean),
  };
}
