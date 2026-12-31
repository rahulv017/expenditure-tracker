# System Architecture

This diagram shows the current architecture and major data/control flows for
`expenditure-tracker`. Treat it as the reference when deciding where a change
belongs and update it whenever a component, boundary, flow, or operational
dependency changes.

```mermaid
flowchart TB
  Consumer["API consumer"] --> GenClient

  subgraph Contract["API contract and code generation"]
    Spec["api/openapi.yaml<br/>single source of truth"]
    ServerConfig["api/oapi-codegen.server.yaml"]
    ClientConfig["api/oapi-codegen.client.yaml"]
    GenServer["internal/api/gen/api.gen.go<br/>generated server models, chi routes, strict wrapper"]
    GenClient["client/client.gen.go<br/>generated standalone Go client module"]

    Spec --> ServerConfig
    ServerConfig --> GenServer
    Spec --> ClientConfig
    ClientConfig --> GenClient
  end

  subgraph Runtime["Single Go process"]
    Main["cmd/expenditure-tracker/main.go<br/>flags, wiring, logging, graceful shutdown"]
    HTTP["net/http.Server<br/>configured timeouts"]
    Router["internal/api/router.go<br/>chi router, RequestID, request log, recover"]
    Strict["oapi-codegen strict request/response adapter"]
    Handlers["internal/api handlers<br/>healthz, categories, expenses"]
    Validation["validation.go and errors.go<br/>input checks and RFC 9457 problems"]
    StoreAPI["internal/store.Store<br/>repository interface"]
    SQLite["SQLiteStore<br/>modernc.org/sqlite"]
    Schema["internal/store/schema.sql<br/>embedded, applied at startup"]
    DB[("SQLite database file<br/>local path or /data/expenditure.db")]
    Memory["MemoryStore<br/>mutex-guarded maps for tests"]
    Tests["Unit tests<br/>handlers, router, store"]

    Main --> HTTP
    HTTP --> Router
    Router --> Strict
    Strict --> Handlers
    Handlers --> Validation
    Handlers --> StoreAPI
    StoreAPI --> SQLite
    SQLite --> Schema
    SQLite --> DB
    StoreAPI -.-> Memory
    Tests -.-> Memory
    Tests -.-> Handlers
    GenServer -.-> Strict
    GenServer -.-> Handlers
  end

  subgraph Deploy["Container deployment"]
    Dockerfile["Dockerfile<br/>multi-stage, CGO_ENABLED=0, non-root app user"]
    Compose["compose.yaml<br/>app service on APP_PORT:8080"]
    Volume[("expenditure-data named volume<br/>mounted at /data")]
    HealthCheck["Docker healthcheck<br/>GET /healthz"]

    Dockerfile --> Main
    Compose --> Dockerfile
    Compose --> Volume
    Volume --> DB
    HealthCheck --> Router
  end

  subgraph Release["Release automation"]
    Labels["PR labels<br/>Patch / Minor / Major Release"]
    PRWorkflow[".github/workflows/pr-release-version.yml<br/>PR pre-build"]
    MergeWorkflow[".github/workflows/tag-release-on-merge.yml<br/>merge to main"]
    VersionScript[".github/scripts/pr-release-version.sh<br/>shared label validation and semver bump"]
    PreTag["Intermediate tag<br/>vX.Y.Z-pr.PR+sha"]
    ReleaseTag["Stable annotated tag<br/>vX.Y.Z"]

    Labels --> PRWorkflow
    PRWorkflow --> VersionScript
    VersionScript --> PreTag
    Labels --> MergeWorkflow
    MergeWorkflow --> VersionScript
    VersionScript --> ReleaseTag
  end

  GenClient --> HTTP
```

## Current boundaries and invariants

- **Contract first:** `api/openapi.yaml` defines the HTTP API. `make generate`
  runs oapi-codegen twice: once for the strict chi server in
  `internal/api/gen/` and once for the standalone client module in `client/`.
  Generated files are never edited by hand.
- **Runtime path:** `cmd/expenditure-tracker/main.go` wires the SQLite store,
  `api.NewRouter`, the HTTP server, and graceful shutdown. The router applies
  middleware before dispatching through the generated strict wrapper to
  handlers.
- **Handlers:** Handler files validate input, call the `store.Store` interface,
  map domain errors, and return JSON or RFC 9457 problem responses. There is no
  separate service layer while business logic remains simple enough to live in
  handlers.
- **Persistence:** `SQLiteStore` is the production implementation and embeds
  `schema.sql`, which is applied idempotently at startup. `MemoryStore` mirrors
  the same semantics for unit tests. Both implement `store.Store`; changes to
  store behavior must keep them aligned.
- **Deployment:** The Dockerfile builds a static Go binary and runs it as a
  non-root user with `/data` as the persistent volume and `/healthz` as the
  health check. Compose exposes port `8080` by default and mounts the
  `expenditure-data` volume at `/data`.
- **Release automation:** A PR must carry exactly one of `Patch Release`,
  `Minor Release`, or `Major Release`. The shared shell script calculates the
  next version from the latest stable `vMAJOR.MINOR.PATCH` tag (defaulting to
  `v0.0.0`). The PR workflow creates an intermediate pre-release tag and
  comments; the merge workflow creates the final annotated release tag on
  `main`. Both workflows are idempotent when re-run.
- **Testing:** Handler and store tests run against `MemoryStore`; the SQLite
  store is covered by compilation and manual smoke checks only at present.
  `make test` tests the root module and builds the separate `client` module.
