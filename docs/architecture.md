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
    SQLiteSource["internal/migrate<br/>quiescent SQLite snapshot reader + transactional import"]
    LegacyDB[("Legacy SQLite file<br/>--sqlite-db")]

    Config --> MigrateCmd
    Migrations --> MigrateCmd
    MigrateCmd --> DB
    LegacyDB --> SQLiteSource
    SQLiteSource --> SQLiteCmd
    Config --> SQLiteCmd
    SQLiteCmd --> DB
  end

  subgraph Deploy["Container deployment"]
    Dockerfile["Dockerfile<br/>multi-stage, CGO_ENABLED=0, non-root app user<br/>server + migration binaries"]
    Compose["compose.yaml<br/>postgres + one-shot migrate + app"]
    SQLiteOverride["compose.sqlite-migrate.yaml<br/>app depends_on migrate-sqlite completed"]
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
    Compose --> SQLiteOverride
    SQLiteOverride --> SQLiteService
    SQLiteService -.->|import success gates app| Main
    MigrateService --> MigrateCmd
    SQLiteService --> SQLiteCmd
    Compose --> Volume
    Volume --> DB
    AppHealth --> Router
    PGHealth --> DB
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
- **Runtime path:** `cmd/expenditure-tracker/main.go` loads PostgreSQL
  configuration, wires `store.PostgresStore`, `api.NewRouter`, the HTTP server,
  and graceful shutdown. The router applies middleware before dispatching
  through the generated strict wrapper to handlers.
- **Configuration:** `internal/config/config.go` loads discrete `POSTGRES_*`
  environment variables with local defaults. The server and migration commands
  share the same configuration loader and PostgreSQL connection code.
- **Handlers:** Handler files validate input, call the `store.Store` interface,
  map domain errors, and return JSON or RFC 9457 problem responses. There is no
  separate service layer while business logic remains simple enough to live in
  handlers.
- **Persistence:** `PostgresStore` is the production implementation and uses
  `database/sql` with `pgx/v5/stdlib`. `cmd/migrate-postgres` applies the
  embedded goose v3 migrations under `internal/store/migrations/`; the API server
  does not migrate schema and requires an already-migrated database.
  `MemoryStore` mirrors the same semantics for unit tests. Both implement
  `store.Store`; changes to store behavior must keep them aligned.
- **Legacy migration:** `cmd/migrate-sqlite-to-postgres` reads a legacy SQLite
  file through `internal/migrate` (snapshotting the source and its `-wal`,
  `-shm`, and `-journal` sidecars so the original file is never modified) and
  imports it transactionally into an empty PostgreSQL database, preserving IDs
  and timestamps. The snapshot expects a quiescent source database with legacy
  writers stopped and is not a live hot-backup; the source directory and sidecars
  must be readable by the container's non-root user. The target schema must be
  migrated first. Inside Compose the command is profile-gated behind
  `sqlite-migrate`; using the profile together with
  `compose.sqlite-migrate.yaml` makes the app wait for successful import.
- **Deployment:** The Dockerfile builds the server and both migration commands
  as static binaries into one image and runs them as a non-root user. Compose
  starts PostgreSQL 17 on a `postgres-data` volume, waits for it to be healthy,
  runs the one-shot `migrate` service to completion, then starts the app; `/healthz`
  remains the app health check. `migrate-sqlite` is a profile-gated one-shot
  service that runs after `migrate` completes. With the `sqlite-migrate` profile
  and the `compose.sqlite-migrate.yaml` override, the app waits for
  `migrate-sqlite` to complete successfully (the default flow remains postgres ->
  migrate -> app).
- **Release automation:** A PR must carry exactly one of `Patch Release`,
  `Minor Release`, or `Major Release`. The shared shell script calculates the
  next version from the latest stable `vMAJOR.MINOR.PATCH` tag (defaulting to
  `v0.0.0`). The PR workflow creates an intermediate pre-release tag and
  comments; the merge workflow creates the final annotated release tag on
  `main`. Both workflows are idempotent when re-run.
- **Testing:** Handler and store tests run against `MemoryStore`; PostgreSQL
  behavior is verified manually with Docker Compose. `make test` tests the root
  module and builds the separate `client` module.
