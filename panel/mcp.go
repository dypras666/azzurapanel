package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

// MCP (Model Context Protocol) membuat asisten AI bisa mengelola server ini lewat /mcp.
// Versi terbaru tidak memakai sesi; versi lama masih memulai dengan "initialize". Keduanya dilayani.
const (
	mcpBaru     = "2026-07-28"
	mcpAwalan   = "io.modelcontextprotocol/"
	tungguTugas = 25 * time.Second
)

var mcpLama = []string{"2025-11-25", "2025-06-18", "2025-03-26"}

const petunjukMCP = "AzzuraPanel mengelola satu server kecil (STB Linux arm64): aplikasi Bun, PHP, dan Go, database MariaDB, container Podman, serta alamat internet, DNS, dan sertifikat SSL lewat Cloudflare. " +
	"Kalau ada keluhan, mulai dari server_periksa. Pekerjaan panjang mengembalikan tugas: kalau keadaannya masih \"jalan\", panggil tugas_lihat dengan id-nya sampai selesai. " +
	"RAM-nya terbatas. Untuk kode JavaScript, TypeScript, PHP, atau Go pakai aplikasi_buat, karena jauh lebih hemat daripada container. Untuk program lain pakai container dengan batas memori dan image yang tersedia untuk arm64. " +
	"Menulis kode aplikasi: aplikasi_tulis untuk tiap berkas, lalu aplikasi_pasang supaya dipasang dan dinyalakan ulang. Programnya harus memakai port dari variabel PORT. Kalau gagal, baca aplikasi_log. Migrasi database dan perintah lain di aplikasi PHP dijalankan dengan aplikasi_perintah. " +
	"Aplikasi menghubungi database di 127.0.0.1, container di host.containers.internal, port 3306 untuk server utama. Server MariaDB lain punya versi dan port sendiri, lihat mariadb_daftar. " +
	"Sandi dari database_buat hanya muncul sekali, jadi sampaikan ke pengguna. " +
	"Yang dibuka dengan alamat_buat atau tunnel_cepat bisa dibuka siapa saja di internet, jadi lakukan hanya kalau pengguna memintanya. " +
	"Akun Cloudflare disambungkan pengguna sendiri di halaman Domain; jangan pernah meminta tokennya. " +
	"Bagian panel bisa dimatikan pemiliknya supaya hemat RAM (modul_daftar); alat milik bagian yang mati tidak ditampilkan sampai dinyalakan lagi dengan modul_nyalakan. " +
	"Plugin menambah kemampuan, misalnya mengirim cadangan ke penyimpanan luar (plugin_daftar); pasang hanya kalau pengguna memintanya, dan jangan pernah meminta token atau kunci layanan luar: pengguna mengisinya sendiri di halaman Plugin. " +
	"Firewall, WAF, dan pembaruan keamanan menjaga STB dari internet (firewall_lihat, waf_lihat, keamanan_lihat); ubah setelannya hanya kalau pengguna memintanya, dan jangan mematikannya untuk mengatasi masalah lain. " +
	"Tanyakan dulu sebelum menghapus sesuatu atau mematikan STB."

// menyentuhLuar bernilai benar untuk operasi yang mengunduh dari internet atau mengubah sesuatu di luar STB.
func menyentuhLuar(id string) bool {
	switch grup, _, _ := strings.Cut(id, "_"); grup {
	case "domain", "dns", "alamat", "tunnel", "ssl":
		return true
	}
	return slices.Contains([]string{"aplikasi_buat", "aplikasi_ubah", "aplikasi_pasang", "aplikasi_perintah", "bun_daftar", "bun_pasang", "next_pasang", "php_pasang", "container_buat", "image_tarik", "mariadb_buat", "mariadb_perbarui", "modul_nyalakan", "plugin_daftar", "plugin_pasang", "plugin_jalankan", "panel_versi", "panel_perbarui", "keamanan_jalankan"}, id)
}

// petunjukUntuk menjelaskan kenapa sebagian alat tidak terlihat, supaya asisten tidak menyuruh pengguna mengutak-atik server secara manual.
func petunjukUntuk(o *Pelaku) string {
	if o.Izin >= IzinPenuh {
		return petunjukMCP
	}
	return petunjukMCP + " Token ini berizin " + o.Izin.String() + ", jadi alat yang butuh izin lebih tinggi tidak ditampilkan. " +
		"Kalau pengguna meminta hal yang tidak ada alatnya, misalnya menghapus, sarankan melakukannya di halaman panel atau membuat token dengan izin lebih tinggi di menu API & MCP."
}

const (
	rpcTakTerbaca  = -32700
	rpcTakSah      = -32600
	rpcTakAda      = -32601
	rpcIsianSalah  = -32602
	rpcDitolak     = -32000
	rpcBedaTajuk   = -32020
	rpcVersiTakAda = -32022
)

type pesanMCP struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type isianMCP struct {
	Meta            map[string]json.RawMessage `json:"_meta"`
	ProtocolVersion string                     `json:"protocolVersion"`
	Name            string                     `json:"name"`
	Arguments       map[string]any             `json:"arguments"`
}

func jawabMCP(w http.ResponseWriter, status int, id json.RawMessage, hasil any) {
	tulisJSON(w, status, map[string]any{"jsonrpc": "2.0", "id": id, "result": hasil})
}

func galatMCP(w http.ResponseWriter, status int, id json.RawMessage, kode int, pesan string, data any) {
	g := map[string]any{"code": kode, "message": pesan}
	if data != nil {
		g["data"] = data
	}
	out := map[string]any{"jsonrpc": "2.0", "error": g}
	if id != nil {
		out["id"] = id
	}
	tulisJSON(w, status, out)
}

func versiDikenal(v string) bool {
	if v == mcpBaru {
		return true
	}
	for _, x := range mcpLama {
		if x == v {
			return true
		}
	}
	return false
}

func semuaVersi() []string { return append([]string{mcpBaru}, mcpLama...) }

// nilaiTajuk membuka header yang dikirim sebagai =?base64?...?=, dipakai klien untuk huruf di luar ASCII.
func nilaiTajuk(s string) (string, bool) {
	if strings.HasPrefix(s, "=?base64?") && strings.HasSuffix(s, "?=") && len(s) >= 11 {
		b, err := base64.StdEncoding.DecodeString(s[9 : len(s)-2])
		return string(b), err == nil
	}
	for _, r := range s {
		if r < 0x20 || r > 0x7e {
			return "", false
		}
	}
	return s, true
}

func (p *Panel) layaniMCP(w http.ResponseWriter, r *http.Request) {
	o, err := p.siapa(r, "mcp")
	if err != nil {
		g := sebagaiGalat(err)
		if g.Status == http.StatusUnauthorized {
			w.Header().Set("WWW-Authenticate", `Bearer realm="AzzuraPanel"`)
		}
		galatMCP(w, g.Status, nil, rpcDitolak, g.Pesan, nil)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		galatMCP(w, http.StatusMethodNotAllowed, nil, rpcTakSah, "alamat MCP hanya menerima POST", nil)
		return
	}
	if !jenisJSON(r) {
		galatMCP(w, http.StatusUnsupportedMediaType, nil, rpcTakSah, "kirim dengan Content-Type: application/json", nil)
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maksIsian))
	if err != nil {
		galatMCP(w, http.StatusRequestEntityTooLarge, nil, rpcTakSah, "pesan terlalu besar", nil)
		return
	}
	var m pesanMCP
	if err := json.Unmarshal(b, &m); err != nil {
		if json.Valid(b) {
			galatMCP(w, 400, nil, rpcTakSah, "kirim satu pesan JSON-RPC, bukan daftar", nil)
		} else {
			galatMCP(w, 400, nil, rpcTakTerbaca, "JSON tidak terbaca", nil)
		}
		return
	}
	if m.JSONRPC != "2.0" {
		galatMCP(w, 400, nil, rpcTakSah, `pesan harus memuat "jsonrpc": "2.0"`, nil)
		return
	}
	if id := bytes.TrimSpace(m.ID); len(id) == 0 || m.Method == "" {
		// Pemberitahuan (tanpa id) dan jawaban dari klien versi lama cukup diterima.
		w.WriteHeader(http.StatusAccepted)
		return
	} else if c := id[0]; c != '"' && c != '-' && (c < '0' || c > '9') {
		galatMCP(w, 400, nil, rpcTakSah, "id harus berupa teks atau angka", nil)
		return
	}
	var q isianMCP
	if len(m.Params) > 0 {
		if err := json.Unmarshal(m.Params, &q); err != nil {
			galatMCP(w, 400, m.ID, rpcIsianSalah, "params tidak terbaca: "+err.Error(), nil)
			return
		}
	}
	baru, ok := p.cekVersiMCP(w, r, &m, &q)
	if !ok {
		return
	}
	p.jalankanMCP(w, r, o, &m, &q, baru)
}

// cekVersiMCP menentukan versi yang dipakai klien dan mencocokkan header dengan isi pesan.
func (p *Panel) cekVersiMCP(w http.ResponseWriter, r *http.Request, m *pesanMCP, q *isianMCP) (baru, ok bool) {
	tajuk, diminta := r.Header.Get("MCP-Protocol-Version"), ""
	_ = json.Unmarshal(q.Meta[mcpAwalan+"protocolVersion"], &diminta)
	if m.Method == "initialize" && diminta == "" {
		return false, true
	}
	takAda := func(v string) {
		galatMCP(w, 400, m.ID, rpcVersiTakAda, "Unsupported protocol version", map[string]any{"supported": semuaVersi(), "requested": v})
	}
	beda := func(f string, a ...any) {
		galatMCP(w, 400, m.ID, rpcBedaTajuk, "Header mismatch: "+fmt.Sprintf(f, a...), nil)
	}
	if diminta == "" { // gaya lama, tanpa keterangan versi di dalam pesan
		if tajuk != "" && !versiDikenal(tajuk) {
			takAda(tajuk)
			return
		}
		if tajuk == mcpBaru {
			galatMCP(w, 400, m.ID, rpcIsianSalah, "params._meta harus memuat "+mcpAwalan+"protocolVersion dan "+mcpAwalan+"clientCapabilities", nil)
			return
		}
		return false, true
	}
	if tajuk != diminta {
		beda("MCP-Protocol-Version header value %q does not match body value %q", tajuk, diminta)
		return
	}
	if !versiDikenal(diminta) {
		takAda(diminta)
		return
	}
	if diminta != mcpBaru {
		return false, true
	}
	if v := r.Header.Get("Mcp-Method"); v != m.Method {
		beda("Mcp-Method header value %q does not match body value %q", v, m.Method)
		return
	}
	if m.Method == "tools/call" {
		if v, sah := nilaiTajuk(r.Header.Get("Mcp-Name")); !sah || v != q.Name {
			beda("Mcp-Name header value %q does not match body value %q", r.Header.Get("Mcp-Name"), q.Name)
			return
		}
	}
	if c := bytes.TrimSpace(q.Meta[mcpAwalan+"clientCapabilities"]); len(c) == 0 || c[0] != '{' {
		galatMCP(w, 400, m.ID, rpcIsianSalah, "params._meta harus memuat "+mcpAwalan+"clientCapabilities", nil)
		return
	}
	return true, true
}

func infoMCP() map[string]any {
	return map[string]any{"name": "azzurapanel", "title": "AzzuraPanel", "version": Versi}
}

// lengkapi menambahkan bagian yang diwajibkan versi terbaru.
func lengkapi(hasil map[string]any, baru bool) map[string]any {
	if baru {
		hasil["resultType"] = "complete"
		hasil["_meta"] = map[string]any{mcpAwalan + "serverInfo": infoMCP()}
	}
	return hasil
}

func (p *Panel) jalankanMCP(w http.ResponseWriter, r *http.Request, o *Pelaku, m *pesanMCP, q *isianMCP, baru bool) {
	kemampuan := map[string]any{"tools": map[string]any{}}
	switch {
	case m.Method == "server/discover" && baru:
		jawabMCP(w, 200, m.ID, lengkapi(map[string]any{"supportedVersions": semuaVersi(), "capabilities": kemampuan, "instructions": petunjukUntuk(o), "ttlMs": 300000, "cacheScope": "private"}, baru))
	case m.Method == "initialize" && !baru:
		v := q.ProtocolVersion
		if !versiDikenal(v) || v == mcpBaru {
			v = mcpLama[0]
		}
		jawabMCP(w, 200, m.ID, map[string]any{"protocolVersion": v, "capabilities": kemampuan, "serverInfo": infoMCP(), "instructions": petunjukUntuk(o)})
	case m.Method == "ping" && !baru:
		jawabMCP(w, 200, m.ID, map[string]any{})
	case m.Method == "tools/list":
		h := map[string]any{"tools": p.alatMCP(o)}
		if baru {
			h["ttlMs"], h["cacheScope"] = 300000, "private" // daftar bergantung pada izin token
		}
		jawabMCP(w, 200, m.ID, lengkapi(h, baru))
	case m.Method == "tools/call":
		op := p.perID[q.Name]
		if op == nil || op.Senyap {
			galatMCP(w, 200, m.ID, rpcIsianSalah, "Unknown tool: "+potong(q.Name, 100), nil)
			return
		}
		jawabMCP(w, 200, m.ID, lengkapi(p.panggilAlat(r, o, op, q.Arguments), baru))
	default:
		status := 200
		if baru { // di versi lama, 404 berarti sesi habis, jadi hanya dipakai untuk versi terbaru
			status = 404
		}
		galatMCP(w, status, m.ID, rpcTakAda, "Method not found: "+potong(m.Method, 100), nil)
	}
}

func (p *Panel) alatMCP(o *Pelaku) []map[string]any {
	out, tersedia := []map[string]any{}, p.opTersedia()
	for _, op := range p.ops {
		if op.Izin > o.Izin || !tersedia(op) || op.Senyap {
			continue
		}
		out = append(out, map[string]any{"name": op.ID, "title": op.Judul, "description": op.Ket, "inputSchema": op.skemaIsian(),
			"annotations": map[string]any{"title": op.Judul, "readOnlyHint": !op.mengubah(), "destructiveHint": op.Izin == IzinPenuh, "openWorldHint": menyentuhLuar(op.ID)}})
	}
	return out
}

func (p *Panel) panggilAlat(r *http.Request, o *Pelaku, op *Operasi, isian map[string]any) map[string]any {
	hasil, err := p.Jalankan(r.Context(), o, op, isian)
	if err == nil && op.mengubah() {
		if t, ok := hasil.(*Tugas); ok {
			var akhir *Tugas
			if akhir, err = p.tugas.Tunggu(r.Context(), t.ID, tungguTugas); err == nil {
				hasil = akhir
			}
		}
	}
	if err != nil {
		return teksMCP(sebagaiGalat(err).Pesan, true)
	}
	if t, ok := hasil.(*Tugas); ok && t.Keadaan == "gagal" && op.mengubah() {
		return teksMCP(t.Judul+" gagal: "+t.Galat, true)
	}
	if m, ok := hasil.(map[string]any); ok && len(m) == 1 {
		if s, ok := m["log"].(string); ok {
			if s == "" {
				s = "(log masih kosong)"
			}
			return teksMCP(s, false)
		}
	}
	b, err := json.Marshal(hasil)
	if err != nil {
		return teksMCP("hasil tidak bisa disusun: "+err.Error(), true)
	}
	return teksMCP(string(b), false)
}

func teksMCP(s string, gagal bool) map[string]any {
	return map[string]any{"content": []map[string]any{{"type": "text", "text": s}}, "isError": gagal}
}
