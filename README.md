# expenditure-tracker

Application to track monthly expenditure.

## Requirements

- Go 1.27.5 or newer (see `go.mod`)
- Docker with Docker Compose (for the container workflow)
- PostgreSQL 17 (provided by the Compose stack for local development)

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

Flags:

- `--addr` — HTTP listen address (default `127.0.0.1:8080`)
- `--version` — print the build version and exit

## PostgreSQL configuration

The server and migration commands read these environment variables:

| Variable | Default | Notes |
| --- | --- | --- |
| `POSTGRES_HOST` | `127.0.0.1` | Use `postgres` inside Compose |
| `POSTGRES_PORT` | `5432` | TCP port |
| `POSTGRES_USER` | `expenditure` | Database user |
| `POSTGRES_PASSWORD` | none | Required |
| `POSTGRES_DB` | `expenditure_tracker` | Database name |
| `POSTGRES_SSLMODE` | `disable` | PostgreSQL `sslmode` value |

`POSTGRES_PASSWORD` has no default outside Compose. Compose supplies
`expenditure` for local development unless overridden.

## Run with Docker Compose

Build the image and start PostgreSQL and the API on http://localhost:8080:

```sh
make compose-up
curl -fsS http://localhost:8080/healthz
```

`make compose-up` rebuilds the image, starts PostgreSQL, waits for its health
check, runs the one-shot `migrate` service to completion, then starts the `app`
service and waits for its health check. PostgreSQL data lives in the Compose
named volume `postgres-data`, so it survives restarts and Compose shutdowns.

Stop and remove the stack with:

```sh
make compose-down
```

This keeps the PostgreSQL data volume. To also delete stored data:

```sh
docker compose down -v
```

Override the host ports, credentials, or embedded build version when needed:

```sh
APP_PORT=9090 POSTGRES_HOST_PORT=5433 make compose-up
POSTGRES_PASSWORD=local-secret make compose-up
make compose-up VERSION=0.1.0
```

Follow service logs with `docker compose logs -f app` or
`docker compose logs -f postgres`.

## Migrating from SQLite

SQLite is no longer used at runtime. A one-time command copies existing SQLite
categories and expenses into an empty PostgreSQL database while preserving IDs
and timestamps. The target schema must be migrated first.

Stop any legacy SQLite writers before running the import. The snapshot reads a
quiescent source database; it is not a live hot-backup.

Inside Compose, the import is opt-in through the `sqlite-migrate` profile so a
fresh stack never attempts an empty import:

```sh
make compose-migrate-sqlite SQLITE_DB=/path/to/expenditure.db
```

The target preflights the SQLite file, stops any running `app`, clears any stale
`migrate-sqlite` container, then runs `postgres`, `migrate`, `migrate-sqlite`,
and only starts `app` healthy after the import succeeds. If the import fails,
`app` remains stopped. The Compose target mounts the source SQLite directory
read-only (including any `-wal`, `-shm`, or `-journal` sidecars) and runs the
`migrate-sqlite` service after the one-shot `migrate` service completes. The
source directory and sidecar files must be readable by the container's non-root
`app` user. The source file is read through a temporary snapshot and is never
modified.

To use Compose manually, include the override file that makes `app` wait for a
successful import:

```sh
docker compose -f compose.yaml -f compose.sqlite-migrate.yaml --profile sqlite-migrate up -d --build
```

After using the profile, remove its containers and volume with:

```sh
docker compose --profile sqlite-migrate down -v
```

To run outside Compose after applying schema migrations:

```sh
export POSTGRES_PASSWORD=expenditure
make migrate-sqlite-to-postgres SQLITE_DB=/path/to/expenditure.db
```

The target PostgreSQL database must be empty. The command runs in a single
transaction and leaves the source SQLite file unchanged. The old
`expenditure-data` volume and `--db` server flag are no longer used.

## API

`api/openapi.yaml` is the OpenAPI 3.1 source of truth. All endpoints are JSON;
errors use RFC 9457 `application/problem+json`.

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/healthz` | Liveness check |
| GET, POST | `/v1/categories` | List, create categories |
| GET, PUT, DELETE | `/v1/categories/{id}` | Read, replace, delete a category |
| GET, POST | `/v1/expenses` | List (filter/paginate), create expenses |
| GET, PUT, DELETE | `/v1/expenses/{id}` | Read, replace, delete an expense |

## Generated client

`client/` is a standalone Go module generated from the same spec:

```go
import "github.com/rahulv017/expenditure-tracker/client"
```

See `client/README.md` for usage and contract versioning.

## Known limitations

- Category name uniqueness is enforced by PostgreSQL `lower(name)` while the
  in-memory test store uses Unicode `strings.EqualFold`. Non-ASCII names
  differing only by case may behave differently between them.
- The PostgreSQL store is verified manually with Docker Compose; there are no
  automated PostgreSQL integration tests yet.

## Project layout

```text
.agents/skills/             Repository agent skills (system-architecture)
AGENTS.md                   Repository change instructions and validation
api/                        OpenAPI spec and oapi-codegen configs
client/                     Generated standalone client module
cmd/expenditure-tracker/    Server entrypoint
cmd/migrate-postgres/       One-shot PostgreSQL schema migration command
cmd/migrate-sqlite-to-postgres/ One-time SQLite data migration command
compose.yaml                Local Compose stack (PostgreSQL + one-shot migrations + app)
compose.sqlite-migrate.yaml Override making app wait for SQLite import completion
Dockerfile                  Container image with server and migration binaries
docs/architecture.md        System architecture diagram and boundaries
docs/superpowers/           Design specs and implementation plans
internal/api/               Generated strict server, handlers, router, validation
internal/config/            Environment-based PostgreSQL configuration
internal/migrate/           Legacy SQLite reader and PostgreSQL import
internal/store/             Store interface, MemoryStore, PostgresStore, migrations
```

## Development tasks

```sh
make generate   # regenerate server types and client from api/openapi.yaml
make build      # build bin/expenditure-tracker
make build-migrate # build bin/migrate-sqlite-to-postgres
make build-migrate-postgres # build bin/migrate-postgres
make run        # run the server against PostgreSQL
make migrate-postgres # apply PostgreSQL schema migrations
make migrate-sqlite-to-postgres # import SQLITE_DB into PostgreSQL
make compose-migrate-sqlite # stop app, run Compose migrate + SQLite import, then start app
make test       # run unit tests and build the client module
make fmt        # format code
make vet        # run go vet
make tidy       # tidy both Go modules
make clean      # remove build output
make compose-up   # build image, start PostgreSQL, run migrations + app, wait for healthy
make compose-down # stop and remove Compose containers, keep PostgreSQL volume
```

## Pull request release labels

Every pull request must have exactly one of these labels (create them in the
repository with these exact, case-sensitive names):

| Label | Version bump |
| --- | --- |
| `Patch Release` | `vX.Y.Z` → `vX.Y.(Z+1)` |
| `Minor Release` | `vX.Y.Z` → `vX.(Y+1).0` |
| `Major Release` | `vX.Y.Z` → `v(X+1).0.0` |

The `PR Release Pre-Build` workflow bumps the latest stable
`vMAJOR.MINOR.PATCH` tag (or `v0.0.0` when no stable tag exists), comments the
version bump on the pull request, and creates an intermediate pre-release tag
`vX.Y.Z-pr.<PR>+<short-sha>` on the PR head commit as `github-actions[bot]`.
A pull request without one of these labels fails the pre-build check.

When a pull request is merged into `main`, the `Tag Release on Merge` workflow
creates the final release tag `vX.Y.Z` on the merge commit using the same
label-based bump. It defaults to `v0.0.0` when no stable tag exists and skips
creation if the tag already points at the merge commit.
