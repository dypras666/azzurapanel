package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

var contextUji = context.Background()

const metaUji = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{},"io.modelcontextprotocol/clientInfo":{"name":"uji","version":"1"}}`

func (u *uji) mcp(izin, isi string, tajuk ...string) (*http.Response, map[string]any) {
	u.Helper()
	r, b := u.minta("POST", "/mcp", []byte(isi), func(r *http.Request) {
		if izin != "" {
			r.Header.Set("Authorization", "Bearer "+u.token[izin])
		}
		r.Header.Set("Accept", "application/json, text/event-stream")
		for i := 0; i+1 < len(tajuk); i += 2 {
			r.Header.Set(tajuk[i], tajuk[i+1])
		}
	})
	m := map[string]any{}
	if b != "" {
		m = urai(u.T, b)
	}
	return r, m
}

func kodeGalat(m map[string]any) float64 {
	g, _ := m["error"].(map[string]any)
	k, _ := g["code"].(float64)
	return k
}

func TestMCPBaru(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	v := []string{"MCP-Protocol-Version", "2026-07-28"}
	dgn := func(x ...string) []string { return append(append([]string{}, v...), x...) }

	r, m := u.mcp("baca", `{"jsonrpc":"2.0","id":"d1","method":"server/discover","params":{`+metaUji+`}}`, dgn("Mcp-Method", "server/discover")...)
	h, _ := m["result"].(map[string]any)
	if r.StatusCode != 200 || h["resultType"] != "complete" || h["supportedVersions"].([]any)[0] != "2026-07-28" || h["instructions"] == "" || h["ttlMs"] == nil || h["cacheScope"] == nil || m["id"] != "d1" {
		t.Errorf("discover: %d %v", r.StatusCode, m)
	}
	if h["_meta"].(map[string]any)["io.modelcontextprotocol/serverInfo"].(map[string]any)["name"] != "azzurapanel" {
		t.Error("serverInfo tidak ada")
	}
	r, m = u.mcp("penuh", `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{`+metaUji+`}}`, dgn("Mcp-Method", "tools/list")...)
	h = m["result"].(map[string]any)
	jumlah, tersedia := 0, u.p.opTersedia()
	for _, op := range u.p.ops {
		if tersedia(op) && !op.Senyap { // yang senyap tidak ditawarkan sebagai alat
			jumlah++
		}
	}
	if n := len(h["tools"].([]any)); r.StatusCode != 200 || n != jumlah || h["ttlMs"] == nil || h["cacheScope"] != "private" {
		t.Errorf("tools/list: %d, %d tool", r.StatusCode, n)
	}
	for _, x := range h["tools"].([]any) {
		s := x.(map[string]any)["inputSchema"].(map[string]any)
		if s["type"] != "object" || s["properties"] == nil {
			t.Errorf("skema %v tidak sah", x)
		}
	}
	panggil := func(izin, nama, isian string, x ...string) (*http.Response, map[string]any) {
		return u.mcp(izin, `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"`+nama+`","arguments":`+isian+`,`+metaUji+`}}`, x...)
	}
	r, m = panggil("baca", "container_daftar", "{}", dgn("Mcp-Method", "tools/call", "Mcp-Name", "container_daftar")...)
	teks := func(m map[string]any) (string, bool) {
		h, _ := m["result"].(map[string]any)
		if h == nil {
			return "", false
		}
		return h["content"].([]any)[0].(map[string]any)["text"].(string), h["isError"].(bool)
	}
	if s, gagal := teks(m); r.StatusCode != 200 || gagal || !strings.Contains(s, `"pantau"`) {
		t.Errorf("panggil: %d %v", r.StatusCode, m)
	}
	if r, _ = panggil("baca", "container_daftar", "{}", dgn("Mcp-Method", "tools/call", "Mcp-Name", "=?base64?Y29udGFpbmVyX2RhZnRhcg==?=")...); r.StatusCode != 200 {
		t.Errorf("nama base64: %d", r.StatusCode)
	}
	// Pekerjaan panjang ditunggu, jadi hasilnya langsung lengkap.
	_, m = panggil("kelola", "container_buat", `{"nama":"coba","image":"nginx:alpine","port":["8090:80"]}`, dgn("Mcp-Method", "tools/call", "Mcp-Name", "container_buat")...)
	if s, gagal := teks(m); gagal || !strings.Contains(s, `"keadaan":"selesai"`) {
		t.Errorf("container_buat: %v", m)
	}
	// Kesalahan pemakaian dikirim sebagai hasil yang bisa dibaca asisten.
	for _, x := range [][3]string{{"kelola", "container_buat", `{"nama":"coba","image":"nginx"}`}, {"penuh", "container_lihat", `{}`}, {"penuh", "container_lihat", `{"id":"tidak-ada"}`}, {"baca", "container_hapus", `{"id":"redis"}`}} {
		r, m = panggil(x[0], x[1], x[2], dgn("Mcp-Method", "tools/call", "Mcp-Name", x[1])...)
		if s, gagal := teks(m); r.StatusCode != 200 || !gagal || s == "" {
			t.Errorf("%v harus isError: %d %v", x, r.StatusCode, m)
		}
	}
	for nama, x := range map[string]struct {
		isi    string
		tajuk  []string
		status int
		kode   float64
	}{
		"header versi hilang":   {`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{` + metaUji + `}}`, []string{"Mcp-Method", "tools/list"}, 400, -32020},
		"header metode hilang":  {`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{` + metaUji + `}}`, v, 400, -32020},
		"header metode beda":    {`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{` + metaUji + `}}`, dgn("Mcp-Method", "tools/call"), 400, -32020},
		"header nama beda":      {`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"container_daftar",` + metaUji + `}}`, dgn("Mcp-Method", "tools/call", "Mcp-Name", "container_hapus"), 400, -32020},
		"_meta hilang":          {`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, dgn("Mcp-Method", "tools/list"), 400, -32602},
		"kemampuan hilang":      {`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`, dgn("Mcp-Method", "tools/list"), 400, -32602},
		"versi tidak dikenal":   {`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"1900-01-01","io.modelcontextprotocol/clientCapabilities":{}}}}`, []string{"MCP-Protocol-Version", "1900-01-01"}, 400, -32022},
		"versi di header aneh":  {`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, []string{"MCP-Protocol-Version", "2031-01-01"}, 400, -32022},
		"metode tidak dikenal":  {`{"jsonrpc":"2.0","id":1,"method":"resources/list","params":{` + metaUji + `}}`, dgn("Mcp-Method", "resources/list"), 404, -32601},
		"tool tidak dikenal":    {`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x",` + metaUji + `}}`, dgn("Mcp-Method", "tools/call", "Mcp-Name", "x"), 200, -32602},
		"JSON rusak":            {`{"jsonrpc":`, v, 400, -32700},
		"kiriman berkelompok":   {`[{"jsonrpc":"2.0","id":1,"method":"ping"}]`, v, 400, -32600},
		"id bukan teks/angka":   {`{"jsonrpc":"2.0","id":{},"method":"ping"}`, v, 400, -32600},
		"id null":               {`{"jsonrpc":"2.0","id":null,"method":"tools/list"}`, v, 400, -32600},
		"tanpa versi JSON-RPC":  {`{"id":1,"method":"ping"}`, v, 400, -32600},
		"arguments bukan objek": {`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"container_daftar","arguments":[1],` + metaUji + `}}`, dgn("Mcp-Method", "tools/call", "Mcp-Name", "container_daftar"), 400, -32602},
	} {
		r, m := u.mcp("penuh", x.isi, x.tajuk...)
		if r.StatusCode != x.status || kodeGalat(m) != x.kode {
			t.Errorf("%s: %d %v, mau %d %v", nama, r.StatusCode, m, x.status, x.kode)
		}
	}
	r, m = u.mcp("penuh", `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"1900-01-01"}}}`, "MCP-Protocol-Version", "1900-01-01")
	if d := m["error"].(map[string]any)["data"].(map[string]any); d["requested"] != "1900-01-01" || len(d["supported"].([]any)) != 4 {
		t.Errorf("data versi: %v", d)
	}
}

func TestMCPLama(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	for diminta, mau := range map[string]string{"2025-11-25": "2025-11-25", "2025-06-18": "2025-06-18", "2025-03-26": "2025-03-26", "2024-11-05": "2025-11-25", "2099-01-01": "2025-11-25"} {
		r, m := u.mcp("penuh", `{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"`+diminta+`","capabilities":{},"clientInfo":{"name":"klien-lama","version":"1"}}}`)
		h, _ := m["result"].(map[string]any)
		if r.StatusCode != 200 || h["protocolVersion"] != mau || h["serverInfo"] == nil || h["capabilities"].(map[string]any)["tools"] == nil || h["resultType"] != nil {
			t.Errorf("initialize %s: %d %v", diminta, r.StatusCode, m)
		}
	}
	if r, b := u.minta("POST", "/mcp", []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`), func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+u.token["baca"]) }); r.StatusCode != 202 || b != "" {
		t.Errorf("notifikasi: %d %q", r.StatusCode, b)
	}
	for _, v := range [][]string{{}, {"MCP-Protocol-Version", "2025-06-18"}, {"MCP-Protocol-Version", "2025-11-25", "Mcp-Session-Id", "apa-saja"}} {
		r, m := u.mcp("baca", `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, v...)
		h, _ := m["result"].(map[string]any)
		if r.StatusCode != 200 || len(h["tools"].([]any)) == 0 {
			t.Errorf("tools/list lama: %d %v", r.StatusCode, m)
		}
		for _, x := range h["tools"].([]any) {
			if a := x.(map[string]any)["annotations"].(map[string]any); a["readOnlyHint"] != true || a["destructiveHint"] == true {
				t.Errorf("token baca melihat tool pengubah: %v", x)
			}
		}
		if r, m = u.mcp("baca", `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"server_ringkasan"}}`, v...); r.StatusCode != 200 || m["result"] == nil {
			t.Errorf("tools/call lama: %d %v", r.StatusCode, m)
		}
	}
	if r, m := u.mcp("baca", `{"jsonrpc":"2.0","id":4,"method":"ping"}`); r.StatusCode != 200 || m["result"] == nil {
		t.Error("ping")
	}
	if r, m := u.mcp("baca", `{"jsonrpc":"2.0","id":5,"method":"prompts/list"}`); r.StatusCode != 200 || kodeGalat(m) != -32601 {
		t.Errorf("metode tidak ada di versi lama: %d %v", r.StatusCode, m)
	}
	// Klien baru yang memilih versi lama tetap dilayani.
	if r, m := u.mcp("baca", `{"jsonrpc":"2.0","id":6,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2025-11-25"}}}`, "MCP-Protocol-Version", "2025-11-25"); r.StatusCode != 200 || m["result"] == nil {
		t.Errorf("versi lama tanpa sesi: %d %v", r.StatusCode, m)
	}
}

func TestMCPAkses(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	ping := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	if r, _ := u.mcp("", ping); r.StatusCode != 401 || r.Header.Get("WWW-Authenticate") == "" {
		t.Errorf("tanpa token: %d", r.StatusCode)
	}
	if r, _ := u.web("POST", "/mcp", []byte(ping)); r.StatusCode != 401 {
		t.Errorf("cookie web tidak berlaku untuk MCP: %d", r.StatusCode)
	}
	if r, _ := u.mcp("penuh", ping, "Origin", "http://jahat.example"); r.StatusCode != 403 {
		t.Errorf("Origin asing: %d", r.StatusCode)
	}
	if r, _ := u.mcp("penuh", ping, "Content-Type", "text/plain"); r.StatusCode != 415 {
		t.Errorf("bukan JSON: %d", r.StatusCode)
	}
	for _, m := range []string{"GET", "DELETE", "PUT"} {
		if r, _ := u.api("penuh", m, "/mcp", nil); r.StatusCode != 405 || r.Header.Get("Allow") != "POST" {
			t.Errorf("%s: %d", m, r.StatusCode)
		}
	}
	b, _ := json.Marshal(u.p.riwayat.Terbaru(100))
	if strings.Contains(string(b), awalanToken) {
		t.Error("token muncul di riwayat")
	}
}

func TestPetunjukMCPMenyebutIzin(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	for izin, ada := range map[string]bool{"baca": true, "kelola": true, "penuh": false} {
		_, m := u.mcp(izin, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"uji","version":"1"}}}`)
		h, _ := m["result"].(map[string]any)
		s, _ := h["instructions"].(string)
		if !strings.HasPrefix(s, petunjukMCP) || strings.Contains(s, "berizin "+izin) != ada {
			t.Errorf("petunjuk untuk izin %s: %q", izin, s)
		}
	}
}
