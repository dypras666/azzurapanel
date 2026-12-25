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

// Contoh adalah contoh aplikasi yang bisa dipasang langsung dari panel. contoh/cbt-rust tidak ikut ditanam:
// itu program jadi yang dibangun di PC lalu diunggah, jadi kodenya tidak perlu ada di dalam panel.
//
//go:embed contoh/web contoh/api-sqlite contoh/api-mariadb contoh/cbt-offline
var Contoh embed.FS

// SetelanMaria adalah setelan MariaDB hemat RAM yang dipasang panel.
//
//go:embed pasang/mariadb.cnf
var SetelanMaria []byte

// UjiBun adalah skrip kecil untuk mencoba apakah satu versi Bun jalan di prosesor server.
//
//go:embed contoh/uji-bun.js
var UjiBun string

// UjiPHP adalah halaman kecil untuk mencoba apakah satu versi PHP jalan di prosesor server.
//
//go:embed contoh/uji-php.php
var UjiPHP string

// PaketPHP adalah daftar paket PHP yang bisa dipasang panel, beserta sidik jarinya.
//
//go:embed pasang/php.json
var PaketPHP []byte
