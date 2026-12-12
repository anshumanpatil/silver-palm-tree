FROM golang:1.24.5-bookworm AS build

WORKDIR /src

COPY go.mod go.sum ./
COPY third_party ./third_party
RUN go mod download

COPY . ./
RUN go test ./... && \
    CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o /out/jyotish-api ./cmd/api

FROM debian:bookworm-slim AS runtime

RUN apt-get update && \
    apt-get install -y --no-install-recommends ca-certificates curl tzdata && \
    rm -rf /var/lib/apt/lists/* && \
    groupadd --system --gid 10001 app && \
    useradd --system --uid 10001 --gid app --no-create-home app

COPY --from=build --chown=10001:10001 /out/jyotish-api /usr/local/bin/jyotish-api
COPY --from=build --chown=10001:10001 /src/swiss--eph/swetest/sweph/ /opt/swisseph/

ENV APP_ENV=production \
    EPHEMERIS_PATH=/opt/swisseph \
    HTTP_ADDR=:8080

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD curl --fail --silent http://127.0.0.1:8080/api/ping || exit 1

USER 10001:10001
ENTRYPOINT ["/usr/local/bin/jyotish-api"]
