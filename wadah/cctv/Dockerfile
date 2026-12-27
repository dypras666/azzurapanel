# Image plugin CCTV. Programnya dibangun di luar (lihat bangun.sh di folder ini), jadi image-nya hanya berisi satu berkas.
FROM scratch
ARG TARGETARCH
LABEL org.opencontainers.image.source="https://github.com/dypras666/azzurapanel" org.opencontainers.image.licenses="MIT"
COPY dist/cctv-$TARGETARCH /cctv
ENTRYPOINT ["/cctv"]
