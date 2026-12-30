FROM --platform=$BUILDPLATFORM docker.io/madebytimo/scripts AS builder
ARG TARGETPLATFORM

WORKDIR /root/builder

ENV TARGET_PLATFORM="${TARGETPLATFORM}"

COPY Version.txt ./
COPY ./builds builds

RUN VERSION="$(cat Version.txt)" \
    && mkdir bin \
    && mv "builds/healthcheck-${VERSION}-${TARGET_PLATFORM//'/'/-}" bin/healthcheck \
    && mv "builds/subprime-${VERSION}-${TARGET_PLATFORM//'/'/-}" bin/subprime \
    && compress.sh --decompress "builds/subprime-game-frontend-${VERSION}.tar.zst" \
    && ls -la \
    && mv "subprime-game-frontend-${VERSION}" static \
    && rm --recursive builds Version.txt

FROM scratch

COPY --from=builder /root/builder/bin /usr/bin
COPY --from=builder /root/builder/static /opt/subprime/static

ENV LOG_LEVEL="info"
ENV PORT="8080"
ENV STATIC_DIR="/opt/subprime/static"

EXPOSE 8080

CMD [ "subprime" ]

HEALTHCHECK CMD [ "healthcheck" ]

LABEL org.opencontainers.image.licenses="MIT"
LABEL org.opencontainers.image.source="https://github.com/DT-Entertainment-Studios/subprime-game"
