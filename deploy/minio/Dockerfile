FROM golang:1.26-bookworm AS build

ENV CGO_ENABLED=0
RUN mkdir -p /out

# MinIO RELEASE.2025-10-15T17-29-55Z, pinned to its official commit.
WORKDIR /src/minio
ADD https://codeload.github.com/minio/minio/tar.gz/9e49d5e7a648f00e26f2246f4dc28e6b07f8c84a /tmp/minio.tar.gz
RUN tar -xzf /tmp/minio.tar.gz --strip-components=1 -C . \
    && go build -p 2 -trimpath -ldflags="-s -w" -o /out/minio .

# MinIO Client RELEASE.2025-08-13T08-35-41Z, pinned to its official commit.
WORKDIR /src/mc
ADD https://codeload.github.com/minio/mc/tar.gz/7394ce0dd2a80935aded936b09fa12cbb3cb8096 /tmp/mc.tar.gz
RUN tar -xzf /tmp/mc.tar.gz --strip-components=1 -C . \
    && go build -p 2 -trimpath -ldflags="-s -w" -o /out/mc .

FROM debian:bookworm-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/minio /usr/local/bin/minio
COPY --from=build /out/mc /usr/local/bin/mc
COPY --from=build /src/minio/LICENSE /licenses/minio-LICENSE
COPY --from=build /src/mc/LICENSE /licenses/mc-LICENSE

ENV MC_CONFIG_DIR=/tmp/.mc
EXPOSE 9000 9001
ENTRYPOINT ["minio"]
CMD ["server", "/data", "--console-address", ":9001"]
