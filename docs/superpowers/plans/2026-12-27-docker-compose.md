# Docker and Docker Compose Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Package the expenditure tracker as a non-root Docker image and run it as a single-service Docker Compose stack with persistent SQLite data, with Make targets to start and stop the stack.

**Architecture:** A multi-stage `Dockerfile` compiles a static Linux binary with the build version embedded, then copies it into an Alpine runtime image running as the non-root `app` user. `compose.yaml` builds and runs that image as the `app` service, publishes container port `8080` on host port `${APP_PORT:-8080}`, and mounts a named volume at `/data` where the server writes `/data/expenditure.db`. `make compose-up` builds, starts, and waits for the container to become healthy; `make compose-down` stops and removes the stack while keeping the data volume.

**Tech Stack:** Go 1.27.5, Docker with BuildKit, Docker Compose v2, Alpine 3.22, GNU Make, modernc.org/sqlite (pure Go, `CGO_ENABLED=0`).

**Preconditions:** A running Docker daemon with Docker Compose v2 (`docker compose version` succeeds). `wget` from BusyBox in Alpine is used for the container health check against `GET /healthz`.

**Scope:** Only the server binary is containerized. `client/` is a generated Go library module and has no runtime process. No reverse proxy, database sidecar, image registry publishing, or CI workflow is added.

---

## File Map

- Create: `.dockerignore` — keep git metadata, local binaries, databases, docs, and the nested client module out of the build context.
- Create: `Dockerfile` — multi-stage build, non-root Alpine runtime, `/data` volume, health check, server flags as default command.
- Create: `compose.yaml` — single `app` service, host port override, named SQLite volume, restart policy, shutdown grace period.
- Modify: `Makefile` — add `COMPOSE`, `compose-up`, and `compose-down`.
- Modify: `README.md` — document the Compose workflow, data persistence, overrides, and new Make targets.

## Task 1: Add the Docker image build files

**Files:**
- Create: `.dockerignore`
- Create: `Dockerfile`

- [ ] **Step 1: Create `.dockerignore`**

Create `.dockerignore` with this content:

```text
.git
/bin/
/dist/
/docs/
/client/
/expenditure.db*
/expenditure-tracker
coverage.*
*.test
*.out
```

The leading slashes anchor patterns to the repository root so `cmd/expenditure-tracker` is still included in the build context.

- [ ] **Step 2: Create `Dockerfile`**

Create `Dockerfile` with this content:

```dockerfile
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
```

The server must listen on `0.0.0.0:8080` inside the container; the application default `127.0.0.1:8080` would not be reachable through a published port. The database path is absolute inside the mounted `/data` directory so WAL and SHM files stay on the same persistent volume.

- [ ] **Step 3: Build the image and verify version and runtime user**

Run:

```sh
docker build --build-arg VERSION=plan-check -t expenditure-tracker:plan-check .
docker run --rm expenditure-tracker:plan-check --version
docker image inspect expenditure-tracker:plan-check --format '{{.Config.User}}'
docker run --rm --entrypoint sh expenditure-tracker:plan-check -c 'test "$(id -u)" -ne 0 && test -w /data && echo non-root-writable-data'
```

Expected:

- `docker build` exits `0` and tags `expenditure-tracker:plan-check`.
- `--version` prints `expenditure-tracker plan-check`.
- `docker image inspect` prints `app`.
- The final command prints `non-root-writable-data`.

- [ ] **Step 4: Commit**

```sh
git add .dockerignore Dockerfile
git commit -m "build: add Docker image"
```

## Task 2: Add the Docker Compose stack

**Files:**
- Create: `compose.yaml`

- [ ] **Step 1: Create `compose.yaml`**

Create `compose.yaml` with this content:

```yaml
services:
  app:
    build:
      context: .
      args:
        VERSION: ${VERSION:-dev}
    image: expenditure-tracker:local
    ports:
      - "${APP_PORT:-8080}:8080"
    volumes:
      - expenditure-data:/data
    restart: unless-stopped
    stop_grace_period: 15s

volumes:
  expenditure-data:
```

Notes:

- No top-level `version:` key; it is obsolete in Compose v2.
- No `container_name:` so Compose can scope resources by project directory.
- `stop_grace_period: 15s` is longer than the server's 10-second shutdown timeout in `cmd/expenditure-tracker/main.go`.
- The named volume is mounted at `/data`, not as a single database file, because SQLite creates `expenditure.db-wal` and `expenditure.db-shm` beside the database.

- [ ] **Step 2: Validate the Compose file**

Run:

```sh
docker compose config --quiet
```

Expected: exit code `0` with no output.

- [ ] **Step 3: Start the stack and verify health**

Run:

```sh
docker compose up --build -d --wait
docker compose ps
curl -fsS http://127.0.0.1:8080/healthz
```

Expected:

- `docker compose up` exits `0` after the container health check passes.
- `docker compose ps` lists the `app` service using image `expenditure-tracker:local`, with status `Up ... (healthy)` and port `8080` published to host port `8080`.
- `curl` prints `{"status":"ok"}`.

- [ ] **Step 4: Stop the stack**

Run:

```sh
docker compose down --remove-orphans
docker compose ps
```

Expected: `down` exits `0` and removes the container and network; `docker compose ps` lists no `app` service. The named data volume is kept.

- [ ] **Step 5: Commit**

```sh
git add compose.yaml
git commit -m "build: add Compose stack"
```

## Task 3: Add Make targets to start and stop the stack

**Files:**
- Modify: `Makefile`

- [ ] **Step 1: Update `Makefile`**

Replace `Makefile` with this content (recipe lines must remain tab-indented):

```make
BINARY  := expenditure-tracker
CMD     := ./cmd/expenditure-tracker
VERSION ?= dev
LDFLAGS := -X main.version=$(VERSION)
COMPOSE ?= docker compose

.PHONY: all generate build run test fmt vet tidy clean compose-up compose-down

all: generate build

generate:
	go tool oapi-codegen -config api/oapi-codegen.server.yaml api/openapi.yaml
	go tool oapi-codegen -config api/oapi-codegen.client.yaml api/openapi.yaml
	cd client && go mod tidy && go build ./...

build:
	go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY) $(CMD)

run:
	go run $(CMD)

test:
	go test ./...
	cd client && go build ./...

fmt:
	gofmt -w .

vet:
	go vet ./...
	cd client && go vet ./...

tidy:
	go mod tidy
	cd client && go mod tidy

clean:
	rm -rf bin

compose-up:
	VERSION=$(VERSION) $(COMPOSE) up --build -d --wait

compose-down:
	$(COMPOSE) down --remove-orphans
```

`COMPOSE ?= docker compose` lets a caller override the Compose command if needed. `VERSION` is passed into Compose for `${VERSION:-dev}`, and `--wait` makes the target exit only after the container is healthy.

- [ ] **Step 2: Verify start, health, and version embedding through Make**

Run:

```sh
make compose-up VERSION=plan-check
curl -fsS http://127.0.0.1:8080/healthz
docker compose exec app expenditure-tracker --version
```

Expected:

- `make compose-up` builds the image, starts the stack, and exits `0` only after the container is healthy.
- `curl` prints `{"status":"ok"}`.
- `docker compose exec` prints `expenditure-tracker plan-check`.

- [ ] **Step 3: Verify SQLite data survives `make compose-down` followed by `make compose-up`**

Run:

```sh
curl -fsS -X POST http://127.0.0.1:8080/v1/categories \
  -H 'Content-Type: application/json' \
  -d '{"name":"Compose persistence check"}'
make compose-down
docker compose ps
make compose-up
curl -fsS http://127.0.0.1:8080/v1/categories | grep -o 'Compose persistence check'
```

Expected:

- The POST returns a category JSON object containing `"name":"Compose persistence check"` with HTTP status `201`.
- `make compose-down` exits `0`; `docker compose ps` lists no `app` service.
- `make compose-up` (with the default `VERSION=dev`) rebuilds, starts, and waits until healthy.
- `grep -o` prints `Compose persistence check`, proving the category survived the stop and restart through the named volume.

- [ ] **Step 4: Verify the host port override and leave the stack stopped**

Run:

```sh
make compose-down
APP_PORT=18080 make compose-up
curl -fsS http://127.0.0.1:18080/healthz
make compose-down
```

Expected:

- `APP_PORT=18080 make compose-up` succeeds and waits until healthy.
- `curl` on port `18080` prints `{"status":"ok"}`.
- The final `make compose-down` exits `0` and leaves the stack stopped.

- [ ] **Step 5: Commit**

```sh
git add Makefile
git commit -m "build: add Compose make targets"
```

## Task 4: Document the Compose workflow and run final verification

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Update `README.md`**

Apply these four edits.

Requirements list:

````diff
 ## Requirements
 
 - Go 1.27.5 or newer (see `go.mod`)
+- Docker with Docker Compose (for the container workflow)
 ````

Add the Compose section after the `--version` flag description and before `## API`:

````diff
 - `--version` — print the build version and exit
 
+## Run with Docker Compose
+
+Build the image and start the API in the background on
+http://localhost:8080:
+
+```sh
+make compose-up
+curl -fsS http://localhost:8080/healthz
+```
+
+`make compose-up` rebuilds the image, starts the `app` service, and waits until
+the container health check passes. The SQLite database lives in the Compose
+named volume mounted at `/data`, so it survives restarts and Compose shutdowns.
+
+Stop and remove the stack with:
+
+```sh
+make compose-down
+```
+
+This keeps the data volume. To also delete the stored database, remove the
+volume explicitly:
+
+```sh
+docker compose down -v
+```
+
+Override the host port or embedded build version when needed:
+
+```sh
+APP_PORT=9090 make compose-up
+make compose-up VERSION=0.1.0
+```
+
+Follow service logs with `docker compose logs -f app`.
+
 ## API
 ````

Add the container files to the project layout:

````diff
 api/                     OpenAPI spec and oapi-codegen configs
 client/                  Generated standalone client module
 cmd/expenditure-tracker/ Server entrypoint
+Dockerfile               Server container image
+compose.yaml             Local Compose stack
 internal/api/            Generated strict server, handlers, router, validation
 ````

Add the new targets to the development tasks list:

````diff
 make tidy       # tidy both Go modules
 make clean      # remove build output
+make compose-up   # build image and start Compose stack (waits for healthy)
+make compose-down # stop and remove Compose containers, keep data volume
 ````

- [ ] **Step 2: Run final verification from the repository root**

Run:

```sh
make test
docker compose config --quiet
make compose-up
curl -fsS http://127.0.0.1:8080/healthz
make compose-down
docker compose ps
```

Expected:

- `make test` exits `0`.
- `docker compose config --quiet` exits `0` with no output.
- `make compose-up` exits `0` only after the container is healthy.
- `curl` prints `{"status":"ok"}`.
- `make compose-down` exits `0`; `docker compose ps` lists no `app` service.

Do not run `docker compose down -v` during verification; it deletes the data volume.

- [ ] **Step 3: Commit**

```sh
git add README.md
git commit -m "docs: document Docker Compose workflow"
```

- [ ] **Step 4: Confirm the final repository state**

Run:

```sh
git log -4 --oneline
git status --short
```

Expected: the four new commits are present (`build: add Docker image`, `build: add Compose stack`, `build: add Compose make targets`, `docs: document Docker Compose workflow`), and `git status --short` shows no uncommitted implementation files. The plan document itself may still be untracked until it is committed.
