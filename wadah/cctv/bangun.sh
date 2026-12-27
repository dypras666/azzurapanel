#!/usr/bin/env bash
# Membangun program plugin CCTV untuk arm64 dan amd64 ke dist/, lalu image-nya kalau IMAGE diisi.
#
#   ./bangun.sh                                                     programnya saja
#   IMAGE=ghcr.io/dypras666/azzurapanel-cctv:1.0.0 ./bangun.sh      program dan image, langsung diterbitkan
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")"
for a in arm64 amd64; do
	CGO_ENABLED=0 GOOS=linux GOARCH=$a go build -trimpath -ldflags='-s -w' -o "dist/cctv-$a" .
done
if [ -n "${IMAGE:-}" ]; then
	docker buildx build --platform linux/arm64,linux/amd64 --provenance=false --push -t "$IMAGE" .
fi
