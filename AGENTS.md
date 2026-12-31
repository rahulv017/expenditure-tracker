# Repository Instructions

These instructions apply to all changes in this repository. Read
[`docs/architecture.md`](docs/architecture.md) and its Mermaid system
architecture diagram before deciding where a change belongs, and follow the
[`system-architecture`](.agents/skills/system-architecture/SKILL.md) skill for
API, handler, store, deployment, or release changes.

## Architecture rules

- `api/openapi.yaml` is the source of truth for the HTTP API. Change it first
  when the contract changes, then run `make generate`.
- Never edit generated files by hand: `internal/api/gen/api.gen.go` and
  `client/client.gen.go` are produced by `make generate`.
- Keep the layers separated: the router/dispatch lives in `internal/api/`,
  handlers validate input and call `store.Store`, and persistence lives behind
  `internal/store/Store`. There is no separate service layer while business
  logic remains simple enough for handlers.
- Any change to `store.Store` must be implemented in both `PostgresStore` and
  `MemoryStore`, with aligned behavior, ordering, and error mapping.
  PostgreSQL schema changes use embedded goose migrations under
  `internal/store/migrations/`; add a new versioned migration rather than
  editing an applied migration.
- Preserve existing API semantics: UUIDv7 IDs, UTC timestamps, integer minor
  units, case-insensitive unique category names, deterministic list ordering,
  pagination limits, and RFC 9457 `application/problem+json` problem responses.
- Update `docs/architecture.md` (including the Mermaid diagram) whenever a
  component, boundary, data flow, or operational dependency changes. If the
  diagram and implementation disagree, fix the documentation as part of the
  change.
- Keep container and local-stack behavior aligned across `Dockerfile`,
  `compose.yaml`, `Makefile`, and `README.md`. The server runs as a non-root
  user, connects to PostgreSQL 17 (`postgres:17-alpine` in Compose), persists
  data in the `postgres-data` volume, and exposes `/healthz` for health checks.
- Pull requests must carry exactly one of `Patch Release`, `Minor Release`, or
  `Major Release`; release calculations belong in
  `.github/scripts/pr-release-version.sh` so the PR pre-build and merge-to-main
  workflows stay consistent.

## Validation

Run the checks relevant to the change before finishing:

- General code changes: `make test` and `make vet`.
- API contract changes: `make generate` first, review the generated diff, then
  run tests and include both generated server and client updates.
- Docker/Compose changes: `docker compose config`, `make build`, and a relevant
  smoke check such as `make compose-up` and `curl -fsS http://localhost:8080/healthz`.
- PostgreSQL, Compose, or migration changes: `docker compose config` and the
  end-to-end Compose verification described in
  `docs/superpowers/specs/2026-12-30-postgresql-migration-design.md`.
- Workflow or shell-script changes: `bash -n` on shell scripts and `actionlint`
  on workflows when available.

Also update `README.md` for user-facing behavior and add or adjust tests for any
behavior change.

## Pull request descriptions

When asked to generate the whole summary for a branch, read
`.github/PULL_REQUEST_TEMPLATE.md` and return the complete filled template in
Markdown, preserving all sections and their order, including a PR title. Base
the content on the actual branch diff and commits, mark checklist items only
when verified, and use `N/A` where a section does not apply.
