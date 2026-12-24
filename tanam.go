// Package azzurapanel memuat berkas yang ikut ditanam ke dalam program AzzuraPanel: halaman web, katalog plugin,
// contoh aplikasi, dan setelan MariaDB. Kode panelnya sendiri ada di folder panel/.
//
// Berkas ini ada di akar repo karena go:embed hanya bisa menjangkau folder di bawah paketnya sendiri.
package azzurapanel

import "embed"

// Web adalah halaman web panel, isi folder web/.
//
//go:embed web
var Web embed.FS

// Plugin adalah katalog plugin bawaan beserta skrip plugin jenis alat dan halaman plugin jenis layar, dari folder plugin/.
//
//go:embed plugin/daftar.json plugin/*/index.js plugin/*/web
var Plugin embed.FS

// Contoh adalah contoh aplikasi yang bisa dipasang dari panel, isi folder contoh/.
//
//go:embed contoh
var Contoh embed.FS

// SetelanMaria adalah setelan MariaDB hemat RAM yang dipasang panel.
//
//go:embed pasang/mariadb.cnf
var SetelanMaria []byte

// UjiBun adalah skrip kecil untuk mencoba apakah satu versi Bun jalan di prosesor server.
//
//go:embed contoh/uji-bun.js
var UjiBun string
