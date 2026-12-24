#!/usr/bin/env bash
# Membangun situs GitHub Pages ke dist/situs: halaman depan dan panel demo (WebAssembly) yang berjalan di browser.
set -euo pipefail
cd "$(dirname "$0")/.."
keluar=${1:-dist/situs}
rm -rf "$keluar"
mkdir -p "$keluar/demo" "$keluar/gambar" "$keluar/aplikasi" "$keluar/en/apps"

cp situs/index.html situs/gaya.css situs/situs.js situs/aplikasi.js LICENSE "$keluar/"
cp situs/aplikasi/index.html "$keluar/aplikasi/"
cp situs/en/index.html "$keluar/en/"
cp situs/en/apps/index.html "$keluar/en/apps/"
cp web/ikon.svg web/ikon-192.png "$keluar/"
cp situs/gambar/*.webp "$keluar/gambar/"
touch "$keluar/.nojekyll"
versi=$(sed -n 's/^const Versi = "\(.*\)"$/\1/p' panel/inti.go)
[ -n "$versi" ] || { echo "Versi tidak ditemukan di panel/inti.go" >&2; exit 1; }
sed -i "s/{{versi}}/$versi/g" "$keluar/index.html" "$keluar/en/index.html" "$keluar/aplikasi/index.html" "$keluar/en/apps/index.html"

# Panel di STB ada di akar alamat (/), sedangkan demo ada di dalam folder. Jadi alamat berkasnya dibuat relatif.
cp -r web/. situs/demo/. "$keluar/demo/"
rm "$keluar/demo/manifes.webmanifest"
sed -i "s#'/ikon#'./ikon#g" "$keluar"/demo/*.js
sed -i -e '/rel="manifest"/d' -e 's#\(href\|src\)="/#\1="./#g' \
  -e 's#^<script src="./tema.js"></script>#<meta name="robots" content="noindex">\n<link rel="stylesheet" href="./kait.css">\n<script src="./kait.js"></script>\n&#' "$keluar/demo/index.html"
grep -q 'kait.js' "$keluar/demo/index.html" || { echo "kait.js tidak terpasang di demo/index.html" >&2; exit 1; }

GOOS=js GOARCH=wasm go build -trimpath -ldflags='-s -w' -o "$keluar/demo/panel.wasm" ./panel
gzip -9nf "$keluar/demo/panel.wasm"
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$keluar/demo/"
cp "$(go env GOROOT)/LICENSE" "$keluar/demo/LICENSE-GO.txt" # pustaka Go ikut di dalam panel.wasm
echo "Situs siap di $keluar ($(du -sh "$keluar" | cut -f1))"
