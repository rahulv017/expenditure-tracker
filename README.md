# expenditure-tracker

Application to track monthly expenditure.

## Requirements

- Go 1.27.5 or newer (see `go.mod`)
- Docker with Docker Compose (for the container workflow)

## Getting started

```sh
make build
./bin/expenditure-tracker --addr 127.0.0.1:8080 --db expenditure.db
```

Flags:

- `--addr` — HTTP listen address (default `127.0.0.1:8080`)
- `--db` — SQLite database file path (default `expenditure.db`)
- `--version` — print the build version and exit

## Run with Docker Compose

Build the image and start the API in the background on
http://localhost:8080:

```sh
make compose-up
curl -fsS http://localhost:8080/healthz
```

`make compose-up` rebuilds the image, starts the `app` service, and waits until
the container health check passes. The SQLite database lives in the Compose
named volume mounted at `/data`, so it survives restarts and Compose shutdowns.

Stop and remove the stack with:

```sh
make compose-down
```

This keeps the data volume. To also delete the stored database, remove the
volume explicitly:

```sh
docker compose down -v
```

Override the host port or embedded build version when needed:

```sh
APP_PORT=9090 make compose-up
make compose-up VERSION=0.1.0
```

Follow service logs with `docker compose logs -f app`.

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

- Category name uniqueness is case-insensitive for ASCII letters in the SQLite
  store (`lower(name)`), while the in-memory test store uses Unicode
  `strings.EqualFold`. Non-ASCII names differing only by case may be rejected in
  memory but accepted by SQLite.
- The SQLite store is verified by compilation and manual smoke testing in this
  iteration; there are no automated SQLite integration tests yet.

## Project layout

```text
.agents/skills/          Repository agent skills (system-architecture)
AGENTS.md                Repository change instructions and validation
api/                     OpenAPI spec and oapi-codegen configs
client/                  Generated standalone client module
cmd/expenditure-tracker/ Server entrypoint
Dockerfile               Server container image
compose.yaml             Local Compose stack
docs/architecture.md     System architecture diagram and boundaries
docs/superpowers/        Design specs and implementation plans
internal/api/            Generated strict server, handlers, router, validation
internal/store/          Store interface, in-memory store, SQLite store
```

## Development tasks

```sh
make generate   # regenerate server types and client from api/openapi.yaml
make build      # build bin/expenditure-tracker
make run        # run the server
make test       # run unit tests and build the client module
make fmt        # format code
make vet        # run go vet
make tidy       # tidy both Go modules
make clean      # remove build output
make compose-up   # build image and start Compose stack (waits for healthy)
make compose-down # stop and remove Compose containers, keep data volume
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
