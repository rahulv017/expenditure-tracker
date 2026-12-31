# PostgreSQL Migration — Design

Date: 2026-12-30
Status: Approved
Branch: `feature/postrges-migration`

## Goal

Replace SQLite with PostgreSQL as the server's runtime database while preserving
the existing HTTP API, handler/store boundaries, and memory-store test design.
Provide a separate one-time command to migrate existing SQLite data into
PostgreSQL and add PostgreSQL to the local Compose stack.

## Decisions

| Topic | Decision |
| --- | --- |
| Runtime database | PostgreSQL replaces SQLite |
| Supported PostgreSQL version | PostgreSQL 17 (17.x); Compose image `postgres:17-alpine` |
| API compatibility | `api/openapi.yaml`, handlers, and client contract stay unchanged |
| Store boundary | Keep `internal/store.Store`; add `PostgresStore`, keep `MemoryStore` for unit tests |
| Configuration | New `internal/config/config.go` using discrete `POSTGRES_*` env vars |
| Driver/access | `github.com/jackc/pgx/v5/stdlib` with `database/sql` |
| Schema migrations | goose v3 with embedded versioned SQL migrations applied at startup |
| SQLite data migration | Separate `cmd/migrate-sqlite-to-postgres` binary |
| Testing | Existing unit tests plus config unit tests; required Docker Compose verification of fresh startup and SQLite-to-PostgreSQL import |
| Compose | Add `postgres` service, health check, and `postgres-data` volume; update `app` wiring |

## Architecture

### Runtime path

The existing HTTP layers remain unchanged:

`main` -> `api.NewRouter` -> generated strict server -> handlers -> `store.Store`

`cmd/expenditure-tracker/main.go` will load PostgreSQL configuration, open the
PostgreSQL store, pass it to `api.NewRouter`, and close it during graceful
shutdown. The `--addr` and `--version` flags remain. The SQLite-specific `--db`
runtime flag is removed because SQLite is no longer a runtime backend.

The API contract, validation rules, RFC 9457 problem responses, UUIDv7 IDs, UTC
timestamp handling, pagination, and deterministic ordering remain unchanged.

### Configuration

Add `internal/config/config.go` with a `PostgresConfig` loaded from the
environment:

| Env var | Default | Notes |
| --- | --- | --- |
| `POSTGRES_HOST` | `127.0.0.1` | Compose sets `postgres` for the app |
| `POSTGRES_PORT` | `5432` | Must be a valid TCP port |
| `POSTGRES_USER` | `expenditure` | Must be non-empty |
| `POSTGRES_PASSWORD` | none | Required; Compose provides a local default |
| `POSTGRES_DB` | `expenditure_tracker` | Must be non-empty |
| `POSTGRES_SSLMODE` | `disable` | Passed to PostgreSQL connection config |

`config.LoadPostgres` validates the values and builds a PostgreSQL connection
string without logging the password. Configuration is shared by the server and
the migration command.

### Persistence and schema

Add `internal/store/postgres.go` implementing `store.Store` with
`database/sql` and the `pgx/v5/stdlib` driver. Its behavior must match the
existing store contract:

- categories are ordered by `name ASC, id ASC`;
- expenses are ordered by `spent_on DESC, created_at DESC, id DESC`;
- case-insensitive category-name uniqueness is enforced;
- deleting a category referenced by an expense returns `ErrConflict`;
- creating or updating an expense with an unknown category returns
  `ErrNotFound` through the handler-facing mapping;
- missing rows return `ErrNotFound`;
- unique and foreign-key violations map to `ErrConflict` where appropriate.

PostgreSQL migrations live under `internal/store/migrations/` and are embedded
into the binary. Goose v3 applies pending migrations when the store opens. The
initial migration creates:

- `categories` with a UUID primary key, non-empty name, timestamps, and a unique
  index on `lower(name)`;
- `expenses` with a UUID primary key, positive `BIGINT amount_minor`,
  `^[A-Z]{3}$` currency check, category foreign key with `ON DELETE RESTRICT`,
  date `spent_on`, optional description, timestamps, and indexes on `spent_on`
  and `category_id`.

SQLite's runtime store is removed from `internal/store`. SQLite access required
by the migration command lives with the migration code so PostgreSQL is the
only production `Store` implementation.

### SQLite-to-PostgreSQL migration command

Add `cmd/migrate-sqlite-to-postgres/main.go`. It:

1. Accepts `--sqlite-db` for the source SQLite file (default `expenditure.db`).
2. Loads PostgreSQL settings from the same `POSTGRES_*` environment variables.
3. Reads all categories and expenses from SQLite, preserving IDs, amounts,
   currencies, dates, descriptions, and timestamps.
4. Opens the PostgreSQL store and begins a single transaction.
5. Fails safely if the PostgreSQL `categories` or `expenses` table already
   contains data.
6. Inserts categories first and then expenses to satisfy foreign keys.
7. Commits only if every row succeeds; any failure rolls back the entire import.

The command is one-time and does not alter the source SQLite file.

### Compose and container setup

`compose.yaml` adds a `postgres` service using `postgres:17-alpine`, a
`pg_isready` health check, environment-backed credentials, and a persistent
`postgres-data` volume. The `app` service depends on `postgres` being healthy,
receives `POSTGRES_*` environment variables with the host set to `postgres`, and
no longer mounts the SQLite `expenditure-data` volume.

The Dockerfile keeps the non-root server image and `/healthz` health check, but
drops the SQLite `/data` volume assumption from the server command. Existing
`make compose-up` and `make compose-down` workflows continue to work.

## Migration and compatibility

- No API or client contract changes are required.
- Existing handler tests continue to use `MemoryStore` and must pass unchanged.
- Add unit tests for config defaults, env overrides, validation failures, and
  password redaction in any error/formatting path.
- Update `README.md`, `docs/architecture.md` including the Mermaid diagram, and
  the project layout for PostgreSQL configuration, migrations, and the migration
  command.
- Document the breaking operational changes: `--db` is removed from the server,
  PostgreSQL must be reachable, and old SQLite volumes are not used at runtime.

### Docker Compose verification

The PostgreSQL integration must be verified end-to-end with the Compose stack:

1. Start from a clean state with `docker compose down -v` and run
   `make compose-up`; confirm both `postgres` and `app` become healthy and
   `/healthz` returns `{"status":"ok"}` with startup migrations applied on a
   fresh `postgres-data` volume.
2. Exercise the API against PostgreSQL: create a category and an expense, then
   list both resources and confirm the response contract, IDs, timestamps, and
   ordering match the existing API behavior.
3. Reset to an empty PostgreSQL database with `docker compose down -v`, start
   only `postgres`, and run `cmd/migrate-sqlite-to-postgres` against a populated
   SQLite source file using the `POSTGRES_*` env vars exposed by Compose.
   Confirm all categories and expenses arrive with IDs, amounts, dates,
   descriptions, and timestamps preserved.
4. Start the app against the migrated database and confirm the API returns the
   migrated categories and expenses.
5. Re-run the migration command against the now-populated PostgreSQL database
   and confirm it exits with an error without inserting duplicate rows or
   modifying existing data.
6. Clean up with `make compose-down` (and `docker compose down -v` when deleting
   test data).
