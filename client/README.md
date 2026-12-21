# expenditure-tracker client

Generated Go client for the Expenditure Tracker API. Generated from
`../api/openapi.yaml`; do not edit `client.gen.go` by hand.

## Requirements

Go 1.27.5 or newer.

## Regenerating

Edit `api/openapi.yaml`, then run `make generate` from the repository root to
regenerate `client.gen.go`. This directory is a separate Go module, so root
`go test ./...` does not cover it; use `make test` instead.

## Usage

```go
import (
	"context"

	"github.com/rahulv017/expenditure-tracker/client"
)

func main() {
	c, err := client.NewClientWithResponses("http://localhost:8080")
	if err != nil {
		panic(err)
	}
	resp, err := c.GetHealthzWithResponse(context.Background())
	if err != nil {
		panic(err)
	}
	_ = resp
}
```

## Versioning as a contract

This directory is its own Go module. Release versions are tagged from the
repository root using the nested-module prefix, for example:

```sh
git tag client/v0.1.0
git push origin client/v0.1.0
```

Consumers then require it with:

```sh
go get github.com/rahulv017/expenditure-tracker/client@v0.1.0
```
