---
name: system-architecture
description: Use when adding, changing, reviewing, or refactoring behavior in expenditure-tracker, including API contracts, HTTP handlers, persistence, Docker/Compose deployment, or GitHub release automation. Requires consulting the Mermaid system architecture diagram in docs/architecture.md before deciding where changes belong and keeping new decisions aligned with the current design.
---

# System Architecture

## Overview

`expenditure-tracker` is a single Go HTTP service backed by SQLite. The current
components, boundaries, and flows are documented in the Mermaid diagram in
[`docs/architecture.md`](../../../docs/architecture.md). Read that diagram
before choosing an implementation approach.

## Workflow

1. Read `AGENTS.md`, then open `docs/architecture.md` and inspect the Mermaid
   diagram. Identify which components and flows the request touches.
2. Check the current implementation and contract for those components:
   - HTTP/data contract: `api/openapi.yaml`
   - Runtime wiring: `cmd/expenditure-tracker/main.go`
   - Routing and handlers: `internal/api/`
   - Persistence contract and implementations: `internal/store/`
   - Packaging and local stack: `Dockerfile`, `compose.yaml`, `Makefile`
   - Release automation: `.github/workflows/`, `.github/scripts/`
3. Choose the smallest seam that fits the existing design:
   - **API schema or endpoint:** edit `api/openapi.yaml`, run
     `make generate`, then update handlers, validation, and tests. Keep the
     generated server and client changes together.
   - **Request validation or error behavior:** change `internal/api/`
     validation/error code and cover it with handler or router tests.
   - **Persistence behavior:** extend `store.Store`, implement it in both
     `SQLiteStore` and `MemoryStore`, update `schema.sql` if needed, and add
     tests that keep behavior and ordering aligned.
   - **Process lifecycle or configuration:** update
     `cmd/expenditure-tracker/main.go` and any affected flags in README and
     container/Compose configuration.
   - **Container or deployment behavior:** update the Dockerfile, Compose file,
     and Makefile together, and verify the health check and persistent volume
     assumptions still hold.
   - **Release behavior:** update the shared
     `.github/scripts/pr-release-version.sh` logic first, then both workflows so
     PR pre-build and merge tagging stay consistent.
4. Check the invariants that cross layers: RFC 9457 `application/problem+json`
   errors, field validation and pagination rules, UUIDv7 IDs, UTC timestamps,
   integer minor-unit amounts, deterministic list ordering, SQLite/memory store
   parity, and the generated-code boundary.
5. If the change adds, removes, or moves a component, boundary, data flow, or
   operational dependency, update the Mermaid diagram and boundary notes in
   `docs/architecture.md` in the same change.
6. Validate the change:
   - API-generated changes: `make generate` and include the regenerated files.
   - General changes: `make test` and `make vet`.
   - Container changes: also run `docker compose config` and any relevant
     `make build` or smoke check.

## Decision rules

- Do not hand-edit `internal/api/gen/api.gen.go` or `client/client.gen.go`.
- Do not query SQLite from HTTP handlers or put HTTP concerns in the store;
  handlers go through `store.Store`.
- Do not add a service layer, queue, cache, alternate database, or new external
  dependency unless the current design cannot reasonably support the request.
  If one is genuinely needed, record the new component and rationale in
  `docs/architecture.md` and AGENTS.md-relevant documentation.
- Keep `MemoryStore` and `SQLiteStore` behavior in sync, including conflict and
  not-found mapping, and keep tests on the same contract when changing store
  methods.
- If a requested change conflicts with the current architecture or would cross
  a documented boundary, call out the conflict and propose the smallest coherent
  change instead of silently drifting the design.
- If the diagram and implementation disagree, treat the code and
  `api/openapi.yaml` as the current source of truth and correct the diagram as
  part of the change.
