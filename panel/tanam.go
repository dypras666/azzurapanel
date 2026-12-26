package main

import azzurapanel "github.com/dypras666/azzurapanel"

// Berkas yang ditanam ke dalam program diambil dari paket di akar repo (tanam.go),
// karena folder web/, plugin/, contoh/, dan pasang/ ada di sana.
var (
	isiWeb          = azzurapanel.Web
	isiContoh       = azzurapanel.Contoh
	pluginBawaan    = azzurapanel.Plugin
	isiSetelanMaria = azzurapanel.SetelanMaria
	skripUjiBun     = azzurapanel.UjiBun
	skripUjiPHP     = azzurapanel.UjiPHP
	daftarPHP       = azzurapanel.PaketPHP
)
