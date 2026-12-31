# Compose Migration Services — Design

Date: 2026-12-31
Status: Approved

## Goal

Move PostgreSQL schema migrations and the one-time SQLite-to-PostgreSQL data
import out of the application server and into dedicated one-shot Compose
services that run before `app` starts.

## Decisions

| Topic | Decision |
| --- | --- |
| Schema migrations | New `cmd/migrate-postgres` binary using embedded goose migrations |
| SQLite data migration | Existing `cmd/migrate-sqlite-to-postgres`, run as a profile-gated Compose service |
| App startup | `OpenPostgres`/`OpenPostgresDB` no longer apply migrations; `app` requires an existing schema |
| Compose lifecycle | One-shot services use default `restart: "no"`, no ports, no health checks |
| App dependency | `app` waits for `postgres` healthy and `migrate` completed successfully |
| SQLite import trigger | Opt-in Compose profile `sqlite-migrate`; never part of the default startup |
| Image packaging | One Alpine image containing all three binaries; Compose overrides `entrypoint` |

## Architecture

### Binaries and startup behavior

- Add `cmd/migrate-postgres`. It loads `POSTGRES_*` configuration through
  `internal/config`, opens PostgreSQL, applies the embedded goose migrations,
  and exits 0 on success or non-zero on failure.
- Move or export the goose migration logic currently in
  `internal/store/postgres.go` so the migration binary owns it. Keep the
  embedded `internal/store/migrations/` files as the single migration source.
- Change `OpenPostgresDB` and `OpenPostgres` to stop applying migrations. The
  API server fails at startup if the schema is missing or outdated instead of
  mutating the database.
- Keep `cmd/migrate-sqlite-to-postgres` behavior unchanged. It assumes the
  PostgreSQL schema already exists, so Compose starts it only after the schema
  migration service has completed successfully.
- The Dockerfile builds `expenditure-tracker`, `migrate-postgres`, and
  `migrate-sqlite-to-postgres` into the same Alpine image. The image keeps the
  non-root user and retains `expenditure-tracker` as its default entrypoint.

### Compose services

- `postgres`: unchanged (`postgres:17-alpine`, `postgres-data` volume,
  `pg_isready` health check).
- `migrate`: runs `migrate-postgres` once with `restart: "no"`, depends on
  `postgres` being healthy, and has no ports or health check.
- `app`: depends on `postgres` healthy and `migrate` completed successfully
  (`condition: service_completed_successfully`), keeping the same environment,
  ports, restart policy, and shutdown grace period.
- `migrate-sqlite`: placed under profile `sqlite-migrate`, runs
  `migrate-sqlite-to-postgres` once with `restart: "no"`, depends on `postgres`
  healthy and `migrate` completed successfully, and mounts the source SQLite
  file read-only. The host path is configurable via `SQLITE_DB_HOST_PATH`
  (default `./expenditure.db`) and passed via `--sqlite-db` to a fixed container
  path.
- Default `make compose-up` starts only `postgres`, `migrate`, and `app`, so a
  fresh stack never attempts an empty SQLite import. The legacy import is run
  explicitly with a Compose profile invocation and a Makefile target.

### Documentation and invariants

- Update `README.md` for the new startup sequence, the profile-gated SQLite
  import, and running the schema migration binary outside Compose.
- Update `docs/architecture.md` and its Mermaid diagram to show the one-shot
  migration components and dependency edges instead of startup migrations in
  the server process.
- Preserve existing invariants: non-root container, PostgreSQL 17, persistent
  `postgres-data` volume, `/healthz` app check, and the SQLite import's
  transactional, non-destructive behavior.

## Validation

- `make test` and `make vet`.
- `docker compose config` and `docker compose --profile sqlite-migrate config`.
- `make build`.
- Clean-stack smoke test with `docker compose down -v && make compose-up`:
  `migrate` exits successfully, `app` becomes healthy, and `/healthz` responds.
- Profile-gated SQLite import against an empty database, then confirm the app
  serves the migrated records.
