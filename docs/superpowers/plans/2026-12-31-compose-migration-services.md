# Compose Migration Services Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Move PostgreSQL schema migrations and the optional SQLite-to-PostgreSQL import into dedicated one-shot Compose services that run before `app` starts.

**Architecture:** A new `cmd/migrate-postgres` binary applies the embedded goose migrations. `internal/store.OpenPostgresDB` only opens and pings PostgreSQL, so the API server requires an already-migrated schema. `compose.yaml` adds a one-shot `migrate` service that `app` waits on via `service_completed_successfully`, plus a profile-gated `migrate-sqlite` service for legacy data import. All three binaries are built into the existing Alpine image.

**Tech Stack:** Go 1.27.5, `database/sql`, `pgx/v5/stdlib`, `goose/v3`, Docker Compose, PostgreSQL 17.

> **STOP — DO NOT COMMIT:** Every agent/sub-agent executing this plan MUST NOT run `git add`, `git commit`, `git push`, or any other Git write command. Leave all modified and created files uncommitted in the working tree for the orchestrator to review and commit. Each task ends with a verification step instead of a commit step.

---

## File Structure

- Modify: `internal/store/postgres.go` — export `ApplyPostgresMigrations`; stop applying migrations inside `OpenPostgresDB`.
- Create: `cmd/migrate-postgres/main.go` — one-shot schema migration command.
- Create: `cmd/migrate-postgres/main_test.go` — flag/config failure tests for the command.
- Modify: `Dockerfile` — build and copy `migrate-postgres` and `migrate-sqlite-to-postgres` alongside the server.
- Modify: `compose.yaml` — add one-shot `migrate` service, profile-gated `migrate-sqlite` service, and app dependency on `migrate`.
- Modify: `Makefile` — build/run schema migrations and run the Compose SQLite import.
- Modify: `README.md` — document the migration step, Compose startup order, and profile-gated SQLite import.
- Modify: `docs/architecture.md` — update the Mermaid diagram and boundary notes.

---

### Task 1: Stop Applying Migrations When Opening PostgreSQL

**Files:**
- Modify: `internal/store/postgres.go:24-57`

- [ ] **Step 1: Remove the automatic migration call from `OpenPostgresDB`**

Change `OpenPostgres`/`OpenPostgresDB` so opening the database only connects and
pings. Replace lines 24-57 with:

```go
func OpenPostgres(cfg config.PostgresConfig) (*PostgresStore, error) {
	db, err := OpenPostgresDB(cfg)
	if err != nil {
		return nil, err
	}
	return &PostgresStore{db: db}, nil
}

func OpenPostgresDB(cfg config.PostgresConfig) (*sql.DB, error) {
	db, err := sql.Open("pgx", cfg.DSN())
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	if err := db.PingContext(context.Background()); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return db, nil
}

// ApplyPostgresMigrations applies all embedded goose migrations to db.
func ApplyPostgresMigrations(db *sql.DB) error {
	goose.SetBaseFS(postgresMigrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("set goose dialect: %w", err)
	}
	if err := goose.Up(db, "migrations"); err != nil {
		return fmt.Errorf("apply postgres migrations: %w", err)
	}
	return nil
}
```

- [ ] **Step 2: Verify the package still compiles and existing tests pass**

Run: `go test ./internal/store/...`
Expected: `ok` for `internal/store` (existing error-mapping tests pass).

- [ ] **Step 3: Do not commit**

**Do NOT run any Git commit/add/push command.** Leave `internal/store/postgres.go` modified in the working tree for the orchestrator to review and commit.

---

### Task 2: Add the Schema Migration Command

**Files:**
- Create: `cmd/migrate-postgres/main_test.go`
- Create: `cmd/migrate-postgres/main.go`

- [ ] **Step 1: Write failing command tests**

Create `cmd/migrate-postgres/main_test.go`:

```go
package main

import "testing"

func TestRunRejectsUnknownFlag(t *testing.T) {
	if got := run([]string{"--unknown"}); got != 2 {
		t.Fatalf("run() = %d, want 2", got)
	}
}

func TestRunRejectsUnexpectedArgs(t *testing.T) {
	if got := run([]string{"extra"}); got != 2 {
		t.Fatalf("run() = %d, want 2", got)
	}
}

func TestRunRequiresPostgresConfig(t *testing.T) {
	t.Setenv("POSTGRES_PASSWORD", "")
	if got := run(nil); got != 1 {
		t.Fatalf("run() = %d, want 1", got)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./cmd/migrate-postgres`
Expected: FAIL because `run` is undefined in package `main`.

- [ ] **Step 3: Implement the command**

Create `cmd/migrate-postgres/main.go`:

```go
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/rahulv017/expenditure-tracker/internal/config"
	"github.com/rahulv017/expenditure-tracker/internal/store"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	flags := flag.NewFlagSet("migrate-postgres", flag.ContinueOnError)
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "unexpected arguments: %v\n", flags.Args())
		flags.Usage()
		return 2
	}

	cfg, err := config.LoadPostgres()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	db, err := store.OpenPostgresDB(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "open postgres:", err)
		return 1
	}
	defer func() { _ = db.Close() }()

	if err := store.ApplyPostgresMigrations(db); err != nil {
		fmt.Fprintln(os.Stderr, "apply migrations:", err)
		return 1
	}
	fmt.Println("postgres migrations applied")
	return 0
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./cmd/migrate-postgres`
Expected: PASS (`ok`).

- [ ] **Step 5: Do not commit**

**Do NOT run any Git commit/add/push command.** Leave `cmd/migrate-postgres/` uncommitted in the working tree for the orchestrator to review and commit.

---

### Task 3: Build All Binaries into the Image

**Files:**
- Modify: `Dockerfile:11-27`

- [ ] **Step 1: Build the migration binaries in the build stage**

Replace the build `RUN` and copy block with:

```dockerfile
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
```

Keep the existing non-root user, `EXPOSE`, `HEALTHCHECK`, and
`ENTRYPOINT ["expenditure-tracker"]` unchanged.

- [ ] **Step 2: Verify the image builds and contains all binaries**

Run:

```bash
docker build -t expenditure-tracker:test .
docker run --rm --entrypoint sh expenditure-tracker:test -c \
  'command -v expenditure-tracker migrate-postgres migrate-sqlite-to-postgres'
```

Expected: build succeeds; the container prints three `/usr/local/bin/...`
paths and exits 0.

- [ ] **Step 3: Do not commit**

**Do NOT run any Git commit/add/push command.** Leave `Dockerfile` modified in the working tree for the orchestrator to review and commit.

---

### Task 4: Add One-Shot Compose Migration Services

**Files:**
- Modify: `compose.yaml` (full replacement shown below)
- Modify: `Makefile`

- [ ] **Step 1: Replace `compose.yaml` with the migration services**

```yaml
services:
  postgres:
    image: postgres:17-alpine
    environment:
      POSTGRES_USER: ${POSTGRES_USER:-expenditure}
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD:-expenditure}
      POSTGRES_DB: ${POSTGRES_DB:-expenditure_tracker}
    ports:
      - "${POSTGRES_HOST_PORT:-5432}:5432"
    volumes:
      - postgres-data:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U $${POSTGRES_USER} -d $${POSTGRES_DB}"]
      interval: 5s
      timeout: 5s
      retries: 10
    restart: unless-stopped

  migrate:
    build:
      context: .
      args:
        VERSION: ${VERSION:-dev}
    image: expenditure-tracker:local
    entrypoint: ["migrate-postgres"]
    depends_on:
      postgres:
        condition: service_healthy
    environment:
      POSTGRES_HOST: postgres
      POSTGRES_PORT: 5432
      POSTGRES_USER: ${POSTGRES_USER:-expenditure}
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD:-expenditure}
      POSTGRES_DB: ${POSTGRES_DB:-expenditure_tracker}
      POSTGRES_SSLMODE: ${POSTGRES_SSLMODE:-disable}
    restart: "no"

  app:
    build:
      context: .
      args:
        VERSION: ${VERSION:-dev}
    image: expenditure-tracker:local
    depends_on:
      postgres:
        condition: service_healthy
      migrate:
        condition: service_completed_successfully
    environment:
      POSTGRES_HOST: postgres
      POSTGRES_PORT: 5432
      POSTGRES_USER: ${POSTGRES_USER:-expenditure}
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD:-expenditure}
      POSTGRES_DB: ${POSTGRES_DB:-expenditure_tracker}
      POSTGRES_SSLMODE: ${POSTGRES_SSLMODE:-disable}
    ports:
      - "${APP_PORT:-8080}:8080"
    restart: unless-stopped
    stop_grace_period: 15s

  migrate-sqlite:
    profiles: ["sqlite-migrate"]
    build:
      context: .
      args:
        VERSION: ${VERSION:-dev}
    image: expenditure-tracker:local
    entrypoint: ["migrate-sqlite-to-postgres"]
    command: ["--sqlite-db", "/data/expenditure.db"]
    depends_on:
      postgres:
        condition: service_healthy
      migrate:
        condition: service_completed_successfully
    environment:
      POSTGRES_HOST: postgres
      POSTGRES_PORT: 5432
      POSTGRES_USER: ${POSTGRES_USER:-expenditure}
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD:-expenditure}
      POSTGRES_DB: ${POSTGRES_DB:-expenditure_tracker}
      POSTGRES_SSLMODE: ${POSTGRES_SSLMODE:-disable}
    volumes:
      - type: bind
        source: ${SQLITE_DB_HOST_PATH:-./expenditure.db}
        target: /data/expenditure.db
        read_only: true
        bind:
          create_host_path: false
    restart: "no"

volumes:
  postgres-data:
```

- [ ] **Step 2: Update the Makefile**

Add after `MIGRATE_CMD`:

```makefile
MIGRATE_PG_BINARY := migrate-postgres
MIGRATE_PG_CMD := ./cmd/migrate-postgres
```

Add after `SQLITE_DB ?= expenditure.db`:

```makefile
SQLITE_DB_HOST_PATH ?= $(abspath $(SQLITE_DB))
```

Update `.PHONY` to:

```makefile
.PHONY: all generate build build-migrate build-migrate-postgres run migrate-postgres migrate-sqlite-to-postgres compose-migrate-sqlite test fmt vet tidy clean compose-up compose-down
```

Add after `build-migrate`:

```makefile
build-migrate-postgres:
	go build -o bin/$(MIGRATE_PG_BINARY) $(MIGRATE_PG_CMD)
```

Add after `migrate-sqlite-to-postgres`:

```makefile
migrate-postgres:
	go run $(MIGRATE_PG_CMD)

compose-migrate-sqlite:
	VERSION=$(VERSION) $(COMPOSE) up --build -d --wait postgres migrate
	SQLITE_DB_HOST_PATH="$(SQLITE_DB_HOST_PATH)" VERSION=$(VERSION) $(COMPOSE) --profile sqlite-migrate run --rm migrate-sqlite
```

- [ ] **Step 3: Validate Compose configuration**

Run:

```bash
docker compose config -q
docker compose --profile sqlite-migrate config -q
```

Expected: both commands exit 0 with no output.

- [ ] **Step 4: Verify clean startup and profile-gated SQLite import**

Run:

```bash
docker compose down -v
make compose-up
docker compose ps -a
curl -fsS http://localhost:8080/healthz
```

Expected: `migrate` exits 0, `app` and `postgres` are healthy, and `/healthz`
returns `{"status":"ok"}`. Confirm `migrate-sqlite` was not created.

Then create a populated legacy SQLite file and run the one-time import against a
fresh database:

```bash
docker compose down -v
rm -f /tmp/expenditure.db
sqlite3 /tmp/expenditure.db <<'SQL'
CREATE TABLE categories (
  id TEXT PRIMARY KEY NOT NULL,
  name TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE expenses (
  id TEXT PRIMARY KEY NOT NULL,
  amount_minor INTEGER NOT NULL,
  currency TEXT NOT NULL,
  category_id TEXT NOT NULL,
  spent_on TEXT NOT NULL,
  description TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
INSERT INTO categories (id, name, created_at, updated_at)
VALUES ('01900000-0000-7000-8000-000000000001', 'Food',
        '2026-12-20T10:00:00Z', '2026-12-20T10:00:00Z');
INSERT INTO expenses (id, amount_minor, currency, category_id, spent_on, description, created_at, updated_at)
VALUES ('01900000-0000-7000-8000-000000000011', 1250, 'INR',
        '01900000-0000-7000-8000-000000000001', '2026-12-20', 'lunch',
        '2026-12-20T10:00:00Z', '2026-12-20T10:00:00Z');
SQL
make compose-migrate-sqlite SQLITE_DB=/tmp/expenditure.db
docker compose logs migrate-sqlite
```

Expected: `migrate` completes first, `migrate-sqlite` exits 0 and prints
`migrated categories=1 expenses=1 from /data/expenditure.db`. Re-running
`SQLITE_DB_HOST_PATH=/tmp/expenditure.db docker compose --profile sqlite-migrate run --rm migrate-sqlite`
exits non-zero because the import refuses a non-empty target database.

If `docker compose up --wait` in `make compose-up` rejects the exited one-shot
`migrate` container on the installed Compose version, change the `compose-up`
recipe to `VERSION=$(VERSION) $(COMPOSE) up --build -d --wait postgres migrate app`
only if the error is caused by service selection; if `--wait` still rejects an
exited-0 dependency, replace `--wait` with `up --build -d`, then
`docker compose wait migrate`, then `docker compose up -d --wait app`. Record
the final working command in the task summary for the orchestrator.

- [ ] **Step 5: Do not commit**

**Do NOT run any Git commit/add/push command.** Leave `compose.yaml` and `Makefile` modified in the working tree for the orchestrator to review and commit.

---

### Task 5: Update Documentation and Architecture Diagram

**Files:**
- Modify: `README.md`
- Modify: `docs/architecture.md`

- [ ] **Step 1: Update `README.md`**

In **Getting started**, replace lines 11-23 with:

````markdown
## Getting started

Start PostgreSQL and apply the schema migrations:

```sh
docker compose up -d --wait postgres
export POSTGRES_PASSWORD=expenditure
make migrate-postgres
make run
```

The server connects to `127.0.0.1:5432` with user `expenditure` and database
`expenditure_tracker` by default. Schema migrations are no longer applied by the
server; run `make migrate-postgres` (or the Compose `migrate` service) before
starting it.
````

In **Run with Docker Compose**, replace lines 55-58 with:

```markdown
`make compose-up` rebuilds the image, starts the `postgres` service, waits for
its health check, runs the one-shot `migrate` service to completion, and then
starts the `app` service and waits for its container health check. PostgreSQL
data lives in the Compose named volume `postgres-data`, so it survives restarts
and Compose shutdowns.
```

In **Migrating from SQLite**, replace lines 83-96 with:

````markdown
## Migrating from SQLite

SQLite is no longer used at runtime. A one-time command copies existing SQLite
categories and expenses into an empty PostgreSQL database while preserving IDs
and timestamps. The target schema must be migrated first.

Inside Compose, the import is opt-in through the `sqlite-migrate` profile so a
fresh stack never attempts an empty import:

```sh
make compose-migrate-sqlite SQLITE_DB=/path/to/expenditure.db
```

The target sets `SQLITE_DB_HOST_PATH` and runs the `migrate-sqlite` service after
the one-shot `migrate` service completes. To run outside Compose after applying
schema migrations:

```sh
export POSTGRES_PASSWORD=expenditure
make migrate-sqlite-to-postgres SQLITE_DB=/path/to/expenditure.db
```

The target PostgreSQL database must be empty. The command runs in a single
transaction and leaves the source SQLite file unchanged. The old
`expenditure-data` volume and `--db` server flag are no longer used.
````

In **Project layout**, update the Compose/Dockerfile and `cmd/` lines to:

```text
cmd/expenditure-tracker/    Server entrypoint
cmd/migrate-postgres/       One-shot PostgreSQL schema migration command
cmd/migrate-sqlite-to-postgres/ One-time SQLite data migration command
compose.yaml                Local Compose stack (PostgreSQL + one-shot migrations + app)
Dockerfile                  Application image (server + migration binaries)
```

In **Development tasks**, replace the `make build-migrate`, `make run`, and
`make compose-up` lines with:

```sh
make build-migrate # build bin/migrate-sqlite-to-postgres
make build-migrate-postgres # build bin/migrate-postgres
make run        # run the server against PostgreSQL
make migrate-postgres # apply PostgreSQL schema migrations
make migrate-sqlite-to-postgres # import SQLITE_DB into PostgreSQL
make compose-migrate-sqlite # import SQLITE_DB using the Compose profile
```

and:

```sh
make compose-up   # build image, start PostgreSQL, run migrations, start app, wait for healthy
```

- [ ] **Step 2: Update `docs/architecture.md`**

In the Mermaid diagram, replace the `Postgres --> Migrations` edge in the
`Runtime` subgraph with a note that migrations are no longer in the runtime
path. Move the `Migrations` node and command into a one-shot migration block:

```mermaid
  subgraph Runtime["Single Go process"]
    Main["cmd/expenditure-tracker/main.go<br/>flags, config, wiring, graceful shutdown"]
    Config["internal/config/config.go<br/>POSTGRES_* env vars"]
    HTTP["net/http.Server<br/>configured timeouts"]
    Router["internal/api/router.go<br/>chi router, RequestID, request log, recover"]
    Strict["oapi-codegen strict request/response adapter"]
    Handlers["internal/api handlers<br/>healthz, categories, expenses"]
    Validation["validation.go and errors.go<br/>input checks and RFC 9457 problems"]
    StoreAPI["internal/store.Store<br/>repository interface"]
    Postgres["PostgresStore<br/>database/sql + pgx/v5/stdlib"]
    DB[("PostgreSQL 17<br/>postgres-data volume")]
    Memory["MemoryStore<br/>mutex-guarded maps for tests"]
    Tests["Unit tests<br/>handlers, router, store"]

    Config --> Main
    Main --> HTTP
    HTTP --> Router
    Router --> Strict
    Strict --> Handlers
    Handlers --> Validation
    Handlers --> StoreAPI
    StoreAPI --> Postgres
    Postgres --> DB
    StoreAPI -.-> Memory
    Tests -.-> Memory
    Tests -.-> Handlers
    GenServer -.-> Strict
    GenServer -.-> Handlers
  end

  subgraph Migration["One-shot migration jobs"]
    MigrateCmd["cmd/migrate-postgres<br/>one-shot schema migration"]
    Migrations["goose v3<br/>embedded SQL migrations"]
    SQLiteCmd["cmd/migrate-sqlite-to-postgres<br/>one-time data migration command"]
    SQLiteSource["internal/migrate<br/>legacy SQLite reader + transactional import"]
    LegacyDB[("Legacy SQLite file<br/>--sqlite-db")]

    Config --> MigrateCmd
    Migrations --> MigrateCmd
    MigrateCmd --> DB
    LegacyDB --> SQLiteSource
    SQLiteSource --> SQLiteCmd
    Config --> SQLiteCmd
    SQLiteCmd --> DB
  end
```

In the `Deploy` subgraph, replace the existing subgraph with:

```mermaid
  subgraph Deploy["Container deployment"]
    Dockerfile["Dockerfile<br/>multi-stage, CGO_ENABLED=0, non-root app user<br/>server + migration binaries"]
    Compose["compose.yaml<br/>postgres + one-shot migrate + app"]
    MigrateService["migrate service<br/>restart: no, exits 0"]
    SQLiteService["migrate-sqlite service<br/>profile sqlite-migrate, restart: no"]
    Volume[("postgres-data named volume<br/>/var/lib/postgresql/data")]
    AppHealth["App healthcheck<br/>GET /healthz"]
    PGHealth["PostgreSQL healthcheck<br/>pg_isready"]

    Dockerfile --> Main
    Dockerfile --> MigrateCmd
    Dockerfile --> SQLiteCmd
    Compose --> Dockerfile
    Compose --> MigrateService
    Compose --> SQLiteService
    MigrateService --> MigrateCmd
    SQLiteService --> SQLiteCmd
    Compose --> Volume
    Volume --> DB
    AppHealth --> Router
    PGHealth --> DB
  end
```

In **Current boundaries and invariants**, replace the persistence bullet's last
sentence about startup migrations and update the legacy migration and deployment
bullets:

```markdown
- **Persistence:** `PostgresStore` is the production implementation and uses
  `database/sql` with `pgx/v5/stdlib`. `cmd/migrate-postgres` applies embedded
  goose v3 migrations under `internal/store/migrations/`; the API server does
  not migrate the schema and requires an already-migrated database.
  `MemoryStore` mirrors the same semantics for unit tests. Both implement
  `store.Store`; changes to store behavior must keep them aligned.
- **Legacy migration:** `cmd/migrate-sqlite-to-postgres` reads an existing
  SQLite file through `internal/migrate` and imports it into an empty
  PostgreSQL database in one transaction, preserving IDs and timestamps. It
  requires the schema migration to have completed first. In Compose it runs only
  under the `sqlite-migrate` profile.
- **Deployment:** The Dockerfile builds static Go binaries for the server and
  both migration commands into one image and runs it as a non-root user. Compose
  starts PostgreSQL 17 on a `postgres-data` volume, waits for it to be healthy,
  runs `migrate` to completion, and then starts `app`; `/healthz` remains the app
  health check. `migrate-sqlite` is a one-shot service gated by the
  `sqlite-migrate` profile.
```

- [ ] **Step 3: Run final validation**

Run:

```bash
make test
make vet
docker compose config -q
docker compose --profile sqlite-migrate config -q
```

Expected: all commands exit 0.

- [ ] **Step 4: Do not commit**

**Do NOT run any Git commit/add/push command.** Leave `README.md` and `docs/architecture.md` modified in the working tree for the orchestrator to review and commit.
