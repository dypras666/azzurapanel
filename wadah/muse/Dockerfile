# Image plugin Muse AI: Node dan Chromium tanpa layar. Paket npm-nya JavaScript murni, jadi cukup diunduh sekali di mesin pembangun.
FROM --platform=$BUILDPLATFORM docker.io/library/node:22-trixie-slim AS paket
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --omit=dev --ignore-scripts

FROM docker.io/library/debian:trixie-slim
LABEL org.opencontainers.image.source="https://github.com/dypras666/azzurapanel"
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates chromium-headless-shell nodejs tini \
	&& rm -rf /var/lib/apt/lists/* /usr/share/doc /usr/lib/*/libLLVM* /usr/lib/*/libgallium* /usr/lib/*/libz3* # penggambar GPU, tidak dipakai tanpa layar
WORKDIR /app
COPY --from=paket /app/node_modules ./node_modules
COPY package.json *.js ./
COPY web ./web
ENV MUSE_EXECUTABLE_PATH=/usr/bin/chromium-headless-shell HOME=/tmp
USER 10001
ENTRYPOINT ["/usr/bin/tini", "--", "node", "--max-old-space-size=96", "--max-semi-space-size=2", "server.js"]
