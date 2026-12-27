# syntax=docker/dockerfile:1

FROM golang:1.27.5-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .
ARG VERSION=dev
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build \
    -trimpath \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/expenditure-tracker \
    ./cmd/expenditure-tracker

FROM alpine:3.22

RUN addgroup -S app \
    && adduser -S -G app -H -h /app app \
    && mkdir -p /app /data \
    && chown -R app:app /app /data

COPY --from=build /out/expenditure-tracker /usr/local/bin/expenditure-tracker

USER app
WORKDIR /app

EXPOSE 8080
VOLUME ["/data"]

HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -q -O /dev/null http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["expenditure-tracker"]
CMD ["--addr", "0.0.0.0:8080", "--db", "/data/expenditure.db"]
