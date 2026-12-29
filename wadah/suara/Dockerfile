# Image plugin Suara. Isinya disiapkan bangun.sh di folder ini. Dasarnya hanya pustaka C dan C++, tanpa shell.
FROM gcr.io/distroless/cc-debian13
ARG TARGETARCH
LABEL org.opencontainers.image.source="https://github.com/dypras666/azzurapanel" org.opencontainers.image.licenses="MIT AND OpenRAIL-M"
COPY dist/model /model
COPY dist/$TARGETARCH/libonnxruntime.so.1 dist/$TARGETARCH/suara /
USER 10001
ENTRYPOINT ["/suara"]
