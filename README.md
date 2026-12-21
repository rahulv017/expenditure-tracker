# expenditure-tracker

Application to track monthly expenditure.

## Requirements

- Go 1.27.5 or newer (see `go.mod`)

## Getting started

```sh
make build
./bin/expenditure-tracker --addr 127.0.0.1:8080 --db expenditure.db
```

Flags:

- `--addr` — HTTP listen address (default `127.0.0.1:8080`)
- `--db` — SQLite database file path (default `expenditure.db`)
- `--version` — print the build version and exit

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
api/                     OpenAPI spec and oapi-codegen configs
client/                  Generated standalone client module
cmd/expenditure-tracker/ Server entrypoint
internal/api/            Generated strict server, handlers, router, validation
internal/store/          Store interface, in-memory store, SQLite store
docs/superpowers/        Design specs and implementation plans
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
```
