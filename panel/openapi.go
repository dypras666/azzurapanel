package main

import (
	"net/http"
	"regexp"
	"strings"
)

var ruasIsian = regexp.MustCompile(`\{([a-z_]+)\}`)

// openAPI disusun dari daftar operasi, jadi dokumennya tidak bisa berbeda dari API yang sebenarnya.
func (p *Panel) openAPI(w http.ResponseWriter, _ *http.Request) error {
	jalur := map[string]map[string]any{}
	tambah := func(alamat, metode string, isi map[string]any) {
		if jalur[alamat] == nil {
			jalur[alamat] = map[string]any{}
		}
		jalur[alamat][strings.ToLower(metode)] = isi
	}
	salah := map[string]any{"description": "Gagal", "content": map[string]any{"application/json": map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/Galat"}}}}
	tersedia := p.opTersedia()
	for _, op := range p.ops {
		if !tersedia(op) {
			continue
		}
		di := map[string]bool{}
		for _, m := range ruasIsian.FindAllStringSubmatch(op.Jalur, -1) {
			di[m[1]] = true
		}
		param, badan, wajib := []map[string]any{}, map[string]any{}, []string{}
		for i := range op.Param {
			q := &op.Param[i]
			s := q.skema()
			delete(s, "description")
			switch {
			case di[q.Nama]:
				param = append(param, map[string]any{"name": q.Nama, "in": "path", "required": true, "description": q.Ket, "schema": s})
			case !op.mengubah():
				param = append(param, map[string]any{"name": q.Nama, "in": "query", "required": q.Wajib, "description": q.Ket, "schema": s})
			default:
				badan[q.Nama] = q.skema()
				if q.Wajib {
					wajib = append(wajib, q.Nama)
				}
			}
		}
		grup, _, _ := strings.Cut(op.ID, "_")
		isi := map[string]any{"operationId": op.ID, "summary": op.Judul, "tags": []string{grup}, "description": op.Ket + "\n\nIzin token: " + op.Izin.String() + ".",
			"responses": map[string]any{"200": map[string]any{"description": "Berhasil"}, "default": salah}}
		if strings.Contains(op.Ket, "Berjalan sebagai tugas") {
			isi["responses"] = map[string]any{"202": map[string]any{"description": "Dimulai sebagai tugas. Lihat kemajuannya di /tugas/{id}"}, "default": salah}
		}
		if len(param) > 0 {
			isi["parameters"] = param
		}
		if len(badan) > 0 {
			s := map[string]any{"type": "object", "properties": badan, "additionalProperties": false}
			if len(wajib) > 0 {
				s["required"] = wajib
			}
			isi["requestBody"] = map[string]any{"required": len(wajib) > 0, "content": map[string]any{"application/json": map[string]any{"schema": s}}}
		}
		tambah(op.Jalur, op.Metode, isi)
	}
	biner := map[string]any{"schema": map[string]any{"type": "string", "format": "binary"}}
	tambah("/cadangan/{berkas}/unduh", "GET", map[string]any{"operationId": "cadangan_unduh", "summary": "Unduh cadangan", "tags": []string{"cadangan"}, "description": "Izin token: kelola.",
		"parameters": []map[string]any{{"name": "berkas", "in": "path", "required": true, "schema": map[string]any{"type": "string"}}},
		"responses":  map[string]any{"200": map[string]any{"description": "Berkas .sql.gz", "content": map[string]any{"application/gzip": biner}}, "default": salah}})
	tambah("/cadangan/unggah", "POST", map[string]any{"operationId": "cadangan_unggah", "summary": "Unggah cadangan", "tags": []string{"cadangan"},
		"description": "Mengunggah .sql atau .sql.gz. Setelah itu pulihkan ke database yang dipilih. Izin token: kelola.",
		"parameters": []map[string]any{{"name": "nama", "in": "query", "required": true, "description": "Nama database asalnya", "schema": map[string]any{"type": "string"}},
			{"name": "server", "in": "query", "required": false, "description": "Server MariaDB, bawaannya " + serverUtama, "schema": map[string]any{"type": "string"}}},
		"requestBody": map[string]any{"required": true, "content": map[string]any{"application/octet-stream": biner}},
		"responses":   map[string]any{"201": map[string]any{"description": "Tersimpan"}, "default": salah}})
	tambah("/aplikasi/{nama}/unggah", "POST", map[string]any{"operationId": "aplikasi_unggah", "summary": "Unggah kode aplikasi", "tags": []string{"aplikasi"},
		"description": "Mengunggah .zip atau .tar.gz untuk aplikasi yang sudah ada, lalu memasang dan menyalakannya. Izin token: kelola.",
		"parameters":  []map[string]any{{"name": "nama", "in": "path", "required": true, "schema": map[string]any{"type": "string"}}},
		"requestBody": map[string]any{"required": true, "content": map[string]any{"application/octet-stream": biner}},
		"responses":   map[string]any{"202": map[string]any{"description": "Dimulai sebagai tugas. Lihat kemajuannya di /tugas/{id}"}, "default": salah}})
	tulisJSON(w, 200, map[string]any{
		"openapi":  "3.1.0",
		"info":     map[string]any{"title": "AzzuraPanel", "version": Versi, "description": "API untuk mengelola STB: aplikasi Bun, MariaDB, container, cadangan, layanan, serta alamat internet, DNS, dan SSL. Buat token di halaman API & MCP."},
		"servers":  []map[string]any{{"url": "/api/v1"}},
		"security": []map[string]any{{"token": []string{}}},
		"paths":    jalur,
		"components": map[string]any{
			"securitySchemes": map[string]any{"token": map[string]any{"type": "http", "scheme": "bearer"}},
			"schemas":         map[string]any{"Galat": map[string]any{"type": "object", "properties": map[string]any{"galat": map[string]any{"type": "string"}}}}},
	})
	return nil
}
