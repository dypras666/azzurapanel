#!/usr/bin/env bash
# Membangun plugin Suara ke dist/, lalu image-nya kalau IMAGE diisi. Butuh Go, Python dengan paket onnxruntime dan protobuf, dan
# kompiler C untuk tiap prosesor (CC_ARM64 dan CC_AMD64).
#
#   ./bangun.sh                                                      programnya saja
#   PROSESOR=arm64 ./bangun.sh                                       hanya untuk STB
#   IMAGE=ghcr.io/dypras666/azzurapanel-suara:1.0.0 ./bangun.sh      program dan image, langsung diterbitkan
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")"
mkdir -p dist/unduhan/onnx dist/unduhan/voice_styles

# Bahannya dipatok dengan sidik sha256 di bahan.txt, jadi yang dipakai selalu persis sama.
while read -r sidik alamat; do
	case $alamat in
		*.tgz) f=ort.tgz ;;
		*/voice_styles/*) f=voice_styles/${alamat##*/} ;;
		*/onnx/vocoder.onnx) f=onnx/vocoder.asli.onnx ;; # untuk membersihkan versi int8-nya
		*) f=onnx/${alamat##*/}; f=${f/.int8/} ;;
	esac
	f=dist/unduhan/$f
	[ -f "$f" ] || curl -fsSL --retry 3 -o "$f" "$alamat"
	echo "$sidik  $f" | shasum -a 256 -c - >/dev/null || { echo "sidik $f tidak cocok" >&2; exit 1; }
done <bahan.txt
python3 siapkan.py dist/unduhan dist/model

for a in ${PROSESOR:-arm64 amd64}; do
	case $a in
		arm64) cc=${CC_ARM64:-aarch64-linux-gnu-gcc} folder=arm64 ;;
		amd64) cc=${CC_AMD64:-gcc} folder=x64 ;;
	esac
	mkdir -p "dist/$a"
	tar xzOf dist/unduhan/ort.tgz "package/bin/napi-v6/linux/$folder/libonnxruntime.so.1" >"dist/$a/libonnxruntime.so.1"
	CGO_ENABLED=1 CC=$cc GOOS=linux GOARCH=$a GOARM64=v8.0 GOAMD64=v1 go build -trimpath -ldflags='-s -w' -o "dist/$a/suara" .
done
if [ -n "${IMAGE:-}" ]; then
	docker buildx build --platform linux/arm64,linux/amd64 --provenance=false --push -t "$IMAGE" .
fi
