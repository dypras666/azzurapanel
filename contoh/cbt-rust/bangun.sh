#!/bin/sh
# Membangun cbt-rust untuk STB (Linux arm64, statis) lalu mengemasnya menjadi cbt-rust.tar.gz, tinggal diunggah ke panel.
# Butuh Rust (rustup). Jalan di Linux, macOS, dan Git Bash di Windows; tidak butuh kompilator C.
set -e
cd "$(dirname "$0")"
rustup target add aarch64-unknown-linux-musl
cargo build --release --target aarch64-unknown-linux-musl
hasil=${CARGO_TARGET_DIR:-target}/aarch64-unknown-linux-musl/release/cbt-rust
rm -rf paket
mkdir -p paket
cp "$hasil" paket/cbt-rust
cp -r publik paket/publik
cp -r awal paket/awal
sed -i.asli "s/NAMA_APLIKASI/${NAMA:-Ujian}/g" paket/publik/*.html
rm -f paket/publik/*.asli
tar -czf cbt-rust.tar.gz -C paket .
rm -rf paket
echo "Jadi: $(pwd)/cbt-rust.tar.gz"
