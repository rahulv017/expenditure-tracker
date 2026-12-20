# expenditure-tracker

Application to track monthly expenditure.

## Requirements

- Go 1.27.5 or newer (see `go.mod`)

## Getting started

```sh
go run ./cmd/expenditure-tracker
```

Or with the Makefile:

```sh
make build   # builds bin/expenditure-tracker
make run     # runs the app
make test    # runs tests
make fmt     # formats code
make vet     # runs go vet
make tidy    # tidies go.mod
make clean   # removes build output
```

## Project layout

```text
.
├── cmd/
│   └── expenditure-tracker/   # application entrypoint (package main)
├── internal/                  # private application code (to be added)
├── go.mod                     # module definition
├── Makefile                   # common build/test tasks
└── README.md
```

New code should live under `internal/` unless it is intended to be imported by other modules.
