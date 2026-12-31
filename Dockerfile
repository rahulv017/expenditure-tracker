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
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/migrate-postgres \
    ./cmd/migrate-postgres
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/migrate-sqlite-to-postgres \
    ./cmd/migrate-sqlite-to-postgres

FROM alpine:3.22

RUN addgroup -S app \
    && adduser -S -G app -H -h /app app \
    && mkdir -p /app \
    && chown -R app:app /app

COPY --from=build /out/expenditure-tracker /usr/local/bin/expenditure-tracker
COPY --from=build /out/migrate-postgres /usr/local/bin/migrate-postgres
COPY --from=build /out/migrate-sqlite-to-postgres /usr/local/bin/migrate-sqlite-to-postgres

USER app
WORKDIR /app

EXPOSE 8080

HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -q -O /dev/null http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["expenditure-tracker"]
CMD ["--addr", "0.0.0.0:8080"]
