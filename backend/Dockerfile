# syntax=docker/dockerfile:1
FROM golang:1.26.8-bookworm AS build
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -o /out/marketplace .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    GOBIN=/out go install -tags='no_clickhouse no_mssql no_mysql no_sqlite3 no_vertica no_ydb no_libsql' \
    github.com/pressly/goose/v3/cmd/goose@v3.30.2

FROM build AS integration-build
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go test -tags=integration -c -o /out/integration.test ./integration

FROM debian:bookworm-slim AS tests
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app/integration
COPY --from=integration-build /out/integration.test /usr/local/bin/integration.test
COPY migrations /app/migrations
CMD ["integration.test", "-test.v", "-test.timeout=10m"]

FROM debian:bookworm-slim AS runtime
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl hunspell \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --system --uid 10001 --create-home app
WORKDIR /app
COPY --from=build /out/marketplace /usr/local/bin/marketplace
COPY --from=build /out/goose /usr/local/bin/goose
COPY assets/dictionaries ./assets/dictionaries
COPY migrations ./migrations
USER app
EXPOSE 8080
CMD ["marketplace"]
