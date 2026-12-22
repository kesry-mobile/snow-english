# syntax=docker/dockerfile:1

# ---------- build ----------
FROM golang:1.24-alpine AS build

WORKDIR /src

RUN apk add --no-cache ca-certificates

# Cache module downloads separately from source changes.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_TIME=unknown

RUN CGO_ENABLED=0 go build \
    -trimpath \
    -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.buildTime=${BUILD_TIME}" \
    -o /out/snow-server ./cmd/server \
    && mkdir -p /out/data

# ---------- runtime ----------
FROM scratch

COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /out/snow-server /snow-server
# Writable data directory owned by the non-root runtime user; Docker seeds a
# fresh named volume from this directory's ownership.
COPY --from=build --chown=65532:65532 /out/data /data

USER 65532:65532
VOLUME /data
EXPOSE 8080

ENV SNOW_ADDR=:8080 \
    SNOW_DB_PATH=/data/snow.db \
    SNOW_SEED=true

ENTRYPOINT ["/snow-server"]
