# Expense API Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implement the spec-first expense/category HTTP API with a generated standalone Go client module, in-memory and SQLite stores, and unit tests.

**Architecture:** One OpenAPI 3.1 spec generates a strict chi server into `internal/api/gen` and a typed client into the nested module `client/`. Handlers validate input, call the `store.Store` interface, and write RFC 9457 problem responses through the generated response interfaces. Memory and SQLite implementations share the same interface.

**Tech Stack:** Go 1.27.5, OpenAPI 3.1, oapi-codegen v2.9.0, chi v5.5.0, oapi-codegen/runtime v1.10.0, google/uuid v1.6.0, modernc.org/sqlite v1.64.0.

**Spec:** `docs/superpowers/specs/2026-12-21-expense-api-design.md`

---

## Task 1: OpenAPI spec, generation configs, client module, Makefile

**Files:**
- Create: `api/openapi.yaml`
- Create: `api/oapi-codegen.server.yaml`
- Create: `api/oapi-codegen.client.yaml`
- Create: `client/go.mod`
- Create: `client/README.md`
- Modify: `Makefile`

- [ ] **Step 1: Write `api/openapi.yaml`**

```yaml
openapi: 3.1.0
info:
  title: Expenditure Tracker API
  version: 0.1.0
  description: Track monthly expenses and categories.
servers:
  - url: http://localhost:8080
    description: Local server
paths:
  /healthz:
    get:
      operationId: getHealthz
      summary: Liveness check
      responses:
        "200":
          description: Service is up
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/Health"
  /v1/categories:
    get:
      operationId: listCategories
      summary: List categories
      parameters:
        - $ref: "#/components/parameters/Limit"
        - $ref: "#/components/parameters/Offset"
      responses:
        "200":
          description: Categories ordered by name
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/CategoryList"
        default:
          $ref: "#/components/responses/Problem"
    post:
      operationId: createCategory
      summary: Create a category
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: "#/components/schemas/CategoryInput"
      responses:
        "201":
          description: Category created
          headers:
            Location:
              schema:
                type: string
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/Category"
        default:
          $ref: "#/components/responses/Problem"
  /v1/categories/{id}:
    parameters:
      - $ref: "#/components/parameters/ID"
    get:
      operationId: getCategory
      summary: Get a category
      responses:
        "200":
          description: Category
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/Category"
        default:
          $ref: "#/components/responses/Problem"
    put:
      operationId: updateCategory
      summary: Replace a category
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: "#/components/schemas/CategoryInput"
      responses:
        "200":
          description: Category updated
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/Category"
        default:
          $ref: "#/components/responses/Problem"
    delete:
      operationId: deleteCategory
      summary: Delete a category
      responses:
        "204":
          description: Category deleted
        default:
          $ref: "#/components/responses/Problem"
  /v1/expenses:
    get:
      operationId: listExpenses
      summary: List expenses
      parameters:
        - $ref: "#/components/parameters/CategoryIdFilter"
        - $ref: "#/components/parameters/FromDate"
        - $ref: "#/components/parameters/ToDate"
        - $ref: "#/components/parameters/Limit"
        - $ref: "#/components/parameters/Offset"
      responses:
        "200":
          description: Expenses ordered by spent_on desc, created_at desc, id desc
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/ExpenseList"
        default:
          $ref: "#/components/responses/Problem"
    post:
      operationId: createExpense
      summary: Create an expense
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: "#/components/schemas/ExpenseInput"
      responses:
        "201":
          description: Expense created
          headers:
            Location:
              schema:
                type: string
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/Expense"
        default:
          $ref: "#/components/responses/Problem"
  /v1/expenses/{id}:
    parameters:
      - $ref: "#/components/parameters/ID"
    get:
      operationId: getExpense
      summary: Get an expense
      responses:
        "200":
          description: Expense
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/Expense"
        default:
          $ref: "#/components/responses/Problem"
    put:
      operationId: updateExpense
      summary: Replace an expense
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: "#/components/schemas/ExpenseInput"
      responses:
        "200":
          description: Expense updated
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/Expense"
        default:
          $ref: "#/components/responses/Problem"
    delete:
      operationId: deleteExpense
      summary: Delete an expense
      responses:
        "204":
          description: Expense deleted
        default:
          $ref: "#/components/responses/Problem"
components:
  parameters:
    ID:
      name: id
      in: path
      required: true
      schema:
        type: string
        format: uuid
    Limit:
      name: limit
      in: query
      required: false
      schema:
        type: integer
        minimum: 1
        maximum: 200
        default: 50
    Offset:
      name: offset
      in: query
      required: false
      schema:
        type: integer
        minimum: 0
        default: 0
    CategoryIdFilter:
      name: category_id
      in: query
      required: false
      schema:
        type: string
        format: uuid
    FromDate:
      name: from
      in: query
      required: false
      schema:
        type: string
        format: date
    ToDate:
      name: to
      in: query
      required: false
      schema:
        type: string
        format: date
  responses:
    Problem:
      description: Error response (RFC 9457 problem details)
      content:
        application/problem+json:
          schema:
            $ref: "#/components/schemas/Problem"
  schemas:
    Health:
      type: object
      required: [status]
      properties:
        status:
          type: string
    CategoryInput:
      type: object
      required: [name]
      properties:
        name:
          type: string
          minLength: 1
          maxLength: 80
    Category:
      type: object
      required: [id, name, created_at, updated_at]
      properties:
        id:
          type: string
          format: uuid
        name:
          type: string
          minLength: 1
          maxLength: 80
        created_at:
          type: string
          format: date-time
        updated_at:
          type: string
          format: date-time
    CategoryList:
      type: object
      required: [items, total, limit, offset]
      properties:
        items:
          type: array
          items:
            $ref: "#/components/schemas/Category"
        total:
          type: integer
          format: int64
        limit:
          type: integer
        offset:
          type: integer
    ExpenseInput:
      type: object
      required: [amount_minor, currency, category_id, spent_on]
      properties:
        amount_minor:
          type: integer
          format: int64
          minimum: 1
        currency:
          type: string
          pattern: "^[A-Z]{3}$"
        category_id:
          type: string
          format: uuid
        spent_on:
          type: string
          format: date
        description:
          type: string
          maxLength: 500
    Expense:
      allOf:
        - $ref: "#/components/schemas/ExpenseInput"
        - type: object
          required: [id, created_at, updated_at]
          properties:
            id:
              type: string
              format: uuid
            created_at:
              type: string
              format: date-time
            updated_at:
              type: string
              format: date-time
    ExpenseList:
      type: object
      required: [items, total, limit, offset]
      properties:
        items:
          type: array
          items:
            $ref: "#/components/schemas/Expense"
        total:
          type: integer
          format: int64
        limit:
          type: integer
        offset:
          type: integer
    FieldError:
      type: object
      required: [field, message]
      properties:
        field:
          type: string
        message:
          type: string
    Problem:
      type: object
      required: [type, title, status]
      properties:
        type:
          type: string
        title:
          type: string
        status:
          type: integer
        detail:
          type: string
        instance:
          type: string
        errors:
          type: array
          items:
            $ref: "#/components/schemas/FieldError"
```

- [ ] **Step 2: Write the oapi-codegen configs**

`api/oapi-codegen.server.yaml`:

```yaml
package: gen
output: internal/api/gen/api.gen.go
generate:
  models: true
  chi-server: true
  strict-server: true
output-options:
  skip-prune: true
```

`api/oapi-codegen.client.yaml`:

```yaml
package: client
output: client/client.gen.go
generate:
  models: true
  client: true
output-options:
  skip-prune: true
```

- [ ] **Step 3: Write the client module metadata**

`client/go.mod` (dependencies are filled in by `go mod tidy` in Step 5):

```go
module github.com/rahulv017/expenditure-tracker/client

go 1.27.5
```

`client/README.md`:

````markdown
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
````

- [ ] **Step 4: Replace `Makefile` with the generation-aware version**

```makefile
BINARY  := expenditure-tracker
CMD     := ./cmd/expenditure-tracker
VERSION ?= dev
LDFLAGS := -X main.version=$(VERSION)

.PHONY: all generate build run test fmt vet tidy clean

all: generate build

generate:
	go tool oapi-codegen -config api/oapi-codegen.server.yaml api/openapi.yaml
	go tool oapi-codegen -config api/oapi-codegen.client.yaml api/openapi.yaml
	cd client && go mod tidy && go build ./...

build:
	go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY) $(CMD)

run:
	go run $(CMD)

test:
	go test ./...
	cd client && go build ./...

fmt:
	gofmt -w .

vet:
	go vet ./...
	cd client && go vet ./...

tidy:
	go mod tidy
	cd client && go mod tidy

clean:
	rm -rf bin
```

- [ ] **Step 5: Add dependencies, install the generator as a Go tool, and generate**

Run from the repository root:

```sh
go get github.com/go-chi/chi/v5@v5.5.0
go get github.com/google/uuid@v1.6.0
go get github.com/oapi-codegen/runtime@v1.10.0
go get -tool github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0
make generate
go mod tidy
go build ./...
go test ./...
```

Expected: generated files `internal/api/gen/api.gen.go` and
`client/client.gen.go` exist with "Code generated ... DO NOT EDIT" headers;
`go build ./...` and `go test ./...` succeed (no tests yet). Note `go test ./...`
does not include the nested `client` module; `make test` builds it. Root
`go mod tidy` keeps `google/uuid` as an indirect dependency until Task 2
imports it.

- [ ] **Step 6: Commit**

```sh
git add api client Makefile go.mod go.sum
git commit -m "feat: add OpenAPI spec, generated server types, and client module"
```

---

## Task 2: Store interface and in-memory implementation

**Files:**
- Create: `internal/store/store.go`
- Create: `internal/store/memory_test.go`
- Create: `internal/store/memory.go`

- [ ] **Step 1: Write the failing memory store tests**

`internal/store/memory_test.go`:

```go
package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

const (
	idFood      = "01900000-0000-7000-8000-000000000001"
	idTravel    = "01900000-0000-7000-8000-000000000002"
	idExpense1  = "01900000-0000-7000-8000-000000000011"
	idExpense2  = "01900000-0000-7000-8000-000000000012"
	idExpense3  = "01900000-0000-7000-8000-000000000013"
)

func mustUUID(t *testing.T, value string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(value)
	if err != nil {
		t.Fatalf("parse uuid %q: %v", value, err)
	}
	return id
}

func stringPtr(value string) *string { return &value }

func TestMemoryStoreCategories(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()
	now := time.Date(2026, time.December, 20, 10, 0, 0, 0, time.UTC)

	food := Category{ID: mustUUID(t, idFood), Name: "Food", CreatedAt: now, UpdatedAt: now}
	saved, err := s.CreateCategory(ctx, food)
	if err != nil {
		t.Fatalf("CreateCategory: %v", err)
	}
	if saved.Name != "Food" {
		t.Fatalf("saved name = %q, want Food", saved.Name)
	}

	if _, err := s.CreateCategory(ctx, Category{
		ID: mustUUID(t, "01900000-0000-7000-8000-000000000003"), Name: "food", CreatedAt: now, UpdatedAt: now,
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate CreateCategory error = %v, want ErrConflict", err)
	}

	got, err := s.GetCategory(ctx, food.ID)
	if err != nil {
		t.Fatalf("GetCategory: %v", err)
	}
	if got.Name != "Food" {
		t.Fatalf("GetCategory name = %q, want Food", got.Name)
	}
	if _, err := s.GetCategory(ctx, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing GetCategory error = %v, want ErrNotFound", err)
	}

	travel := Category{ID: mustUUID(t, idTravel), Name: "Travel", CreatedAt: now, UpdatedAt: now}
	bills := Category{ID: mustUUID(t, "01900000-0000-7000-8000-000000000004"), Name: "Bills", CreatedAt: now, UpdatedAt: now}
	for _, category := range []Category{travel, bills} {
		if _, err := s.CreateCategory(ctx, category); err != nil {
			t.Fatalf("CreateCategory(%s): %v", category.Name, err)
		}
	}

	items, total, err := s.ListCategories(ctx, 2, 1)
	if err != nil {
		t.Fatalf("ListCategories: %v", err)
	}
	if total != 3 || len(items) != 2 {
		t.Fatalf("ListCategories total=%d len=%d, want total=3 len=2", total, len(items))
	}
	if items[0].Name != "Food" || items[1].Name != "Travel" {
		t.Fatalf("ListCategories page = %q,%q; want Food,Travel", items[0].Name, items[1].Name)
	}

	later := now.Add(time.Hour)
	updated, err := s.UpdateCategory(ctx, Category{ID: food.ID, Name: "Groceries", UpdatedAt: later})
	if err != nil {
		t.Fatalf("UpdateCategory: %v", err)
	}
	if updated.Name != "Groceries" || !updated.CreatedAt.Equal(now) || !updated.UpdatedAt.Equal(later) {
		t.Fatalf("UpdateCategory = %+v, want Groceries with preserved CreatedAt", updated)
	}
	if _, err := s.UpdateCategory(ctx, Category{ID: uuid.New(), Name: "Nope", UpdatedAt: later}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing UpdateCategory error = %v, want ErrNotFound", err)
	}
	if _, err := s.UpdateCategory(ctx, Category{ID: travel.ID, Name: "groceries", UpdatedAt: later}); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate UpdateCategory error = %v, want ErrConflict", err)
	}

	expense := Expense{
		ID: mustUUID(t, idExpense1), AmountMinor: 1000, Currency: "INR",
		CategoryID: food.ID, SpentOn: now, CreatedAt: now, UpdatedAt: now,
	}
	if _, err := s.CreateExpense(ctx, expense); err != nil {
		t.Fatalf("CreateExpense: %v", err)
	}
	if err := s.DeleteCategory(ctx, food.ID); !errors.Is(err, ErrConflict) {
		t.Fatalf("DeleteCategory in use error = %v, want ErrConflict", err)
	}
	if err := s.DeleteExpense(ctx, expense.ID); err != nil {
		t.Fatalf("DeleteExpense: %v", err)
	}
	if err := s.DeleteCategory(ctx, food.ID); err != nil {
		t.Fatalf("DeleteCategory: %v", err)
	}
	if err := s.DeleteCategory(ctx, food.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second DeleteCategory error = %v, want ErrNotFound", err)
	}
}

func TestMemoryStoreExpenses(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()
	now := time.Date(2026, time.December, 20, 10, 0, 0, 0, time.UTC)
	food := Category{ID: mustUUID(t, idFood), Name: "Food", CreatedAt: now, UpdatedAt: now}
	travel := Category{ID: mustUUID(t, idTravel), Name: "Travel", CreatedAt: now, UpdatedAt: now}
	for _, category := range []Category{food, travel} {
		if _, err := s.CreateCategory(ctx, category); err != nil {
			t.Fatalf("CreateCategory: %v", err)
		}
	}

	dec1 := time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)
	dec15 := time.Date(2026, time.December, 15, 0, 0, 0, 0, time.UTC)
	e1 := Expense{ID: mustUUID(t, idExpense1), AmountMinor: 100, Currency: "INR", CategoryID: food.ID, SpentOn: dec1, Description: stringPtr("lunch"), CreatedAt: now, UpdatedAt: now}
	e2 := Expense{ID: mustUUID(t, idExpense2), AmountMinor: 200, Currency: "INR", CategoryID: travel.ID, SpentOn: dec15, CreatedAt: now, UpdatedAt: now}
	e3 := Expense{ID: mustUUID(t, idExpense3), AmountMinor: 300, Currency: "INR", CategoryID: food.ID, SpentOn: dec15, CreatedAt: now.Add(time.Hour), UpdatedAt: now}

	missing := e1
	missing.ID = uuid.New()
	missing.CategoryID = uuid.New()
	if _, err := s.CreateExpense(ctx, missing); !errors.Is(err, ErrNotFound) {
		t.Fatalf("CreateExpense missing category error = %v, want ErrNotFound", err)
	}
	for _, expense := range []Expense{e1, e2, e3} {
		if _, err := s.CreateExpense(ctx, expense); err != nil {
			t.Fatalf("CreateExpense: %v", err)
		}
	}

	items, total, err := s.ListExpenses(ctx, ExpenseFilter{}, 10, 0)
	if err != nil {
		t.Fatalf("ListExpenses: %v", err)
	}
	if total != 3 || len(items) != 3 {
		t.Fatalf("ListExpenses total=%d len=%d, want 3,3", total, len(items))
	}
	wantOrder := []uuid.UUID{e3.ID, e2.ID, e1.ID}
	for i, want := range wantOrder {
		if items[i].ID != want {
			t.Fatalf("ListExpenses[%d] = %s, want %s", i, items[i].ID, want)
		}
	}

	filtered, total, err := s.ListExpenses(ctx, ExpenseFilter{CategoryID: &food.ID}, 10, 0)
	if err != nil {
		t.Fatalf("ListExpenses category: %v", err)
	}
	if total != 2 || len(filtered) != 2 || filtered[0].ID != e3.ID || filtered[1].ID != e1.ID {
		t.Fatalf("category filter = total %d items %+v", total, filtered)
	}

	from, to := dec15, dec15
	ranged, total, err := s.ListExpenses(ctx, ExpenseFilter{From: &from, To: &to}, 10, 0)
	if err != nil {
		t.Fatalf("ListExpenses range: %v", err)
	}
	if total != 2 || len(ranged) != 2 || ranged[0].ID != e3.ID || ranged[1].ID != e2.ID {
		t.Fatalf("date filter = total %d items %+v", total, ranged)
	}

	page, total, err := s.ListExpenses(ctx, ExpenseFilter{}, 1, 1)
	if err != nil {
		t.Fatalf("ListExpenses page: %v", err)
	}
	if total != 3 || len(page) != 1 || page[0].ID != e2.ID {
		t.Fatalf("page = total %d items %+v, want e2", total, page)
	}

	got, err := s.GetExpense(ctx, e1.ID)
	if err != nil {
		t.Fatalf("GetExpense: %v", err)
	}
	*got.Description = "changed"
	again, err := s.GetExpense(ctx, e1.ID)
	if err != nil {
		t.Fatalf("GetExpense again: %v", err)
	}
	if *again.Description != "lunch" {
		t.Fatalf("stored description mutated to %q", *again.Description)
	}

	update := e1
	update.AmountMinor = 150
	update.CategoryID = travel.ID
	update.SpentOn = dec15
	update.Description = nil
	update.UpdatedAt = now.Add(2 * time.Hour)
	updated, err := s.UpdateExpense(ctx, update)
	if err != nil {
		t.Fatalf("UpdateExpense: %v", err)
	}
	if updated.AmountMinor != 150 || updated.CategoryID != travel.ID || updated.Description != nil || !updated.CreatedAt.Equal(now) {
		t.Fatalf("UpdateExpense = %+v", updated)
	}
	if _, err := s.UpdateExpense(ctx, Expense{ID: uuid.New(), CategoryID: travel.ID, UpdatedAt: now}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("UpdateExpense missing error = %v, want ErrNotFound", err)
	}

	if err := s.DeleteExpense(ctx, e1.ID); err != nil {
		t.Fatalf("DeleteExpense: %v", err)
	}
	if _, err := s.GetExpense(ctx, e1.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted GetExpense error = %v, want ErrNotFound", err)
	}
	if err := s.DeleteExpense(ctx, e1.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second DeleteExpense error = %v, want ErrNotFound", err)
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./internal/store/...`
Expected: FAIL to compile (`NewMemoryStore`, `Category`, `Expense`, `ExpenseFilter`, `ErrConflict`, etc. undefined).

- [ ] **Step 3: Write `internal/store/store.go`**

```go
package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
)

type Category struct {
	ID        uuid.UUID
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Expense struct {
	ID          uuid.UUID
	AmountMinor int64
	Currency    string
	CategoryID  uuid.UUID
	SpentOn     time.Time
	Description *string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type ExpenseFilter struct {
	CategoryID *uuid.UUID
	From       *time.Time
	To         *time.Time
}

type Store interface {
	CreateCategory(ctx context.Context, category Category) (Category, error)
	GetCategory(ctx context.Context, id uuid.UUID) (Category, error)
	ListCategories(ctx context.Context, limit, offset int) ([]Category, int64, error)
	UpdateCategory(ctx context.Context, category Category) (Category, error)
	DeleteCategory(ctx context.Context, id uuid.UUID) error

	CreateExpense(ctx context.Context, expense Expense) (Expense, error)
	GetExpense(ctx context.Context, id uuid.UUID) (Expense, error)
	ListExpenses(ctx context.Context, filter ExpenseFilter, limit, offset int) ([]Expense, int64, error)
	UpdateExpense(ctx context.Context, expense Expense) (Expense, error)
	DeleteExpense(ctx context.Context, id uuid.UUID) error
}
```

- [ ] **Step 4: Write `internal/store/memory.go`**

```go
package store

import (
	"context"
	"sort"
	"strings"
	"sync"

	"github.com/google/uuid"
)

type MemoryStore struct {
	mu         sync.RWMutex
	categories map[uuid.UUID]Category
	expenses   map[uuid.UUID]Expense
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		categories: make(map[uuid.UUID]Category),
		expenses:   make(map[uuid.UUID]Expense),
	}
}

func cloneExpense(expense Expense) Expense {
	if expense.Description != nil {
		description := *expense.Description
		expense.Description = &description
	}
	return expense
}

func (s *MemoryStore) CreateCategory(_ context.Context, category Category) (Category, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.categories {
		if strings.EqualFold(existing.Name, category.Name) {
			return Category{}, ErrConflict
		}
	}
	s.categories[category.ID] = category
	return category, nil
}

func (s *MemoryStore) GetCategory(_ context.Context, id uuid.UUID) (Category, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	category, ok := s.categories[id]
	if !ok {
		return Category{}, ErrNotFound
	}
	return category, nil
}

func (s *MemoryStore) ListCategories(_ context.Context, limit, offset int) ([]Category, int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	all := make([]Category, 0, len(s.categories))
	for _, category := range s.categories {
		all = append(all, category)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].Name != all[j].Name {
			return all[i].Name < all[j].Name
		}
		return all[i].ID.String() < all[j].ID.String()
	})
	total := int64(len(all))
	return paginate(all, limit, offset), total, nil
}

func (s *MemoryStore) UpdateCategory(_ context.Context, category Category) (Category, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, ok := s.categories[category.ID]
	if !ok {
		return Category{}, ErrNotFound
	}
	for id, other := range s.categories {
		if id != category.ID && strings.EqualFold(other.Name, category.Name) {
			return Category{}, ErrConflict
		}
	}
	existing.Name = category.Name
	existing.UpdatedAt = category.UpdatedAt
	s.categories[category.ID] = existing
	return existing, nil
}

func (s *MemoryStore) DeleteCategory(_ context.Context, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.categories[id]; !ok {
		return ErrNotFound
	}
	for _, expense := range s.expenses {
		if expense.CategoryID == id {
			return ErrConflict
		}
	}
	delete(s.categories, id)
	return nil
}

func (s *MemoryStore) CreateExpense(_ context.Context, expense Expense) (Expense, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.categories[expense.CategoryID]; !ok {
		return Expense{}, ErrNotFound
	}
	stored := cloneExpense(expense)
	s.expenses[stored.ID] = stored
	return cloneExpense(stored), nil
}

func (s *MemoryStore) GetExpense(_ context.Context, id uuid.UUID) (Expense, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	expense, ok := s.expenses[id]
	if !ok {
		return Expense{}, ErrNotFound
	}
	return cloneExpense(expense), nil
}

func (s *MemoryStore) ListExpenses(_ context.Context, filter ExpenseFilter, limit, offset int) ([]Expense, int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	all := make([]Expense, 0, len(s.expenses))
	for _, expense := range s.expenses {
		if filter.CategoryID != nil && expense.CategoryID != *filter.CategoryID {
			continue
		}
		if filter.From != nil && expense.SpentOn.Before(*filter.From) {
			continue
		}
		if filter.To != nil && expense.SpentOn.After(*filter.To) {
			continue
		}
		all = append(all, cloneExpense(expense))
	}
	sort.Slice(all, func(i, j int) bool {
		if !all[i].SpentOn.Equal(all[j].SpentOn) {
			return all[i].SpentOn.After(all[j].SpentOn)
		}
		if !all[i].CreatedAt.Equal(all[j].CreatedAt) {
			return all[i].CreatedAt.After(all[j].CreatedAt)
		}
		return all[i].ID.String() > all[j].ID.String()
	})
	total := int64(len(all))
	return paginate(all, limit, offset), total, nil
}

func (s *MemoryStore) UpdateExpense(_ context.Context, expense Expense) (Expense, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, ok := s.expenses[expense.ID]
	if !ok {
		return Expense{}, ErrNotFound
	}
	if _, ok := s.categories[expense.CategoryID]; !ok {
		return Expense{}, ErrNotFound
	}
	updated := cloneExpense(expense)
	updated.CreatedAt = existing.CreatedAt
	s.expenses[expense.ID] = updated
	return cloneExpense(updated), nil
}

func (s *MemoryStore) DeleteExpense(_ context.Context, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.expenses[id]; !ok {
		return ErrNotFound
	}
	delete(s.expenses, id)
	return nil
}

func paginate[T any](items []T, limit, offset int) []T {
	if offset < 0 {
		offset = 0
	}
	if offset >= len(items) {
		return []T{}
	}
	end := offset + limit
	if end > len(items) {
		end = len(items)
	}
	return items[offset:end]
}

var _ Store = (*MemoryStore)(nil)
```

- [ ] **Step 5: Run the store tests**

Run: `go test ./internal/store/... -v`
Expected: PASS for `TestMemoryStoreCategories` and `TestMemoryStoreExpenses`.

- [ ] **Step 6: Commit**

```sh
gofmt -w internal/store
git add internal/store
git commit -m "feat: add store interface and in-memory implementation"
```

---

## Task 3: Problem responses and validation helpers

**Files:**
- Create: `internal/api/errors.go`
- Create: `internal/api/errors_test.go`
- Create: `internal/api/validation.go`
- Create: `internal/api/validation_test.go`

- [ ] **Step 1: Write failing tests for problem responses**

`internal/api/errors_test.go`:

```go
package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
)

func TestWriteProblemRFC9457(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeProblem(recorder, validationProblem("/v1/expenses", "one or more fields are invalid",
		[]gen.FieldError{{Field: "amount_minor", Message: "must be greater than 0"}}))

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
	if contentType := recorder.Header().Get("Content-Type"); contentType != "application/problem+json" {
		t.Fatalf("Content-Type = %q, want application/problem+json", contentType)
	}
	var problem gen.Problem
	if err := json.Unmarshal(recorder.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if problem.Type != problemBaseURL+"validation-error" {
		t.Fatalf("type = %q", problem.Type)
	}
	if problem.Title != "Validation failed" || problem.Status != 400 {
		t.Fatalf("title/status = %q/%d", problem.Title, problem.Status)
	}
	if problem.Detail == nil || *problem.Detail != "one or more fields are invalid" {
		t.Fatalf("detail = %v", problem.Detail)
	}
	if problem.Instance == nil || *problem.Instance != "/v1/expenses" {
		t.Fatalf("instance = %v", problem.Instance)
	}
	if problem.Errors == nil || len(*problem.Errors) != 1 || (*problem.Errors)[0].Field != "amount_minor" {
		t.Fatalf("errors = %+v", problem.Errors)
	}
}

func TestProblemConstructors(t *testing.T) {
	notFound := notFoundProblem("/v1/expenses/1", "expense not found").Problem
	if notFound.Status != 404 || notFound.Type != problemBaseURL+"not-found" || notFound.Title != "Not found" || notFound.Errors != nil {
		t.Fatalf("notFound = %+v", notFound)
	}
	conflict := conflictProblem("/v1/categories/1", "category has expenses", nil).Problem
	if conflict.Status != 409 || conflict.Type != problemBaseURL+"conflict" || conflict.Title != "Conflict" {
		t.Fatalf("conflict = %+v", conflict)
	}
	internal := internalProblem("/v1/expenses").Problem
	if internal.Status != 500 || internal.Type != problemBaseURL+"internal" || internal.Title != "Internal server error" {
		t.Fatalf("internal = %+v", internal)
	}
	if internal.Detail == nil || *internal.Detail != "an unexpected error occurred" {
		t.Fatalf("internal detail = %v", internal.Detail)
	}
}
```

- [ ] **Step 2: Write failing tests for validation helpers**

`internal/api/validation_test.go`:

```go
package api

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
)

func TestValidateCategoryInput(t *testing.T) {
	cases := []struct {
		name      string
		input     *gen.CategoryInput
		wantField string
	}{
		{name: "nil body", input: nil, wantField: "body"},
		{name: "empty name", input: &gen.CategoryInput{Name: ""}, wantField: "name"},
		{name: "valid name", input: &gen.CategoryInput{Name: "Food"}},
		{name: "80 runes valid", input: &gen.CategoryInput{Name: strings.Repeat("é", 80)}},
		{name: "81 runes invalid", input: &gen.CategoryInput{Name: strings.Repeat("a", 81)}, wantField: "name"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := validateCategoryInput(tc.input)
			if tc.wantField == "" {
				if len(errs) != 0 {
					t.Fatalf("unexpected errors: %+v", errs)
				}
				return
			}
			assertFieldError(t, errs, tc.wantField)
		})
	}
}

func TestValidateExpenseInput(t *testing.T) {
	valid := func() *gen.ExpenseInput {
		description := "lunch"
		return &gen.ExpenseInput{
			AmountMinor: 1250,
			Currency:    "INR",
			CategoryId:  uuid.New(),
			SpentOn:     openapi_types.Date{Time: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)},
			Description: &description,
		}
	}
	cases := []struct {
		name      string
		mutate    func(*gen.ExpenseInput)
		wantField string
	}{
		{name: "valid", mutate: func(*gen.ExpenseInput) {}},
		{name: "zero amount", mutate: func(in *gen.ExpenseInput) { in.AmountMinor = 0 }, wantField: "amount_minor"},
		{name: "negative amount", mutate: func(in *gen.ExpenseInput) { in.AmountMinor = -1 }, wantField: "amount_minor"},
		{name: "lowercase currency", mutate: func(in *gen.ExpenseInput) { in.Currency = "inr" }, wantField: "currency"},
		{name: "short currency", mutate: func(in *gen.ExpenseInput) { in.Currency = "IN" }, wantField: "currency"},
		{name: "nil category", mutate: func(in *gen.ExpenseInput) { in.CategoryId = uuid.Nil }, wantField: "category_id"},
		{name: "zero spent_on", mutate: func(in *gen.ExpenseInput) { in.SpentOn = openapi_types.Date{} }, wantField: "spent_on"},
		{name: "description too long", mutate: func(in *gen.ExpenseInput) {
			long := strings.Repeat("a", 501)
			in.Description = &long
		}, wantField: "description"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := valid()
			tc.mutate(input)
			errs := validateExpenseInput(input)
			if tc.wantField == "" {
				if len(errs) != 0 {
					t.Fatalf("unexpected errors: %+v", errs)
				}
				return
			}
			assertFieldError(t, errs, tc.wantField)
		})
	}
}

func TestPagination(t *testing.T) {
	intPtr := func(v int) *int { return &v }
	cases := []struct {
		name       string
		limit      *int
		offset     *int
		wantLimit  int
		wantOffset int
		wantFields []string
	}{
		{name: "defaults", wantLimit: 50, wantOffset: 0},
		{name: "bounds valid", limit: intPtr(200), offset: intPtr(1), wantLimit: 200, wantOffset: 1},
		{name: "limit low", limit: intPtr(0), wantLimit: 0, wantOffset: 0, wantFields: []string{"limit"}},
		{name: "limit high", limit: intPtr(201), wantLimit: 201, wantOffset: 0, wantFields: []string{"limit"}},
		{name: "offset negative", offset: intPtr(-1), wantLimit: 50, wantOffset: -1, wantFields: []string{"offset"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			limit, offset, errs := pagination(tc.limit, tc.offset)
			if limit != tc.wantLimit || offset != tc.wantOffset {
				t.Fatalf("got limit=%d offset=%d, want %d/%d", limit, offset, tc.wantLimit, tc.wantOffset)
			}
			if len(tc.wantFields) == 0 {
				if len(errs) != 0 {
					t.Fatalf("unexpected errors: %+v", errs)
				}
				return
			}
			for _, field := range tc.wantFields {
				assertFieldError(t, errs, field)
			}
		})
	}
}

func assertFieldError(t *testing.T, errs []gen.FieldError, field string) {
	t.Helper()
	for _, fieldErr := range errs {
		if fieldErr.Field == field && fieldErr.Message != "" {
			return
		}
	}
	t.Fatalf("no error for field %q in %+v", field, errs)
}
```

- [ ] **Step 3: Run the tests to verify they fail**

Run: `go test ./internal/api/...`
Expected: FAIL to compile (`problemBaseURL`, `writeProblem`, `validateExpenseInput`, etc. undefined).

- [ ] **Step 4: Write `internal/api/errors.go`**

```go
package api

import (
	"encoding/json"
	"net/http"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
)

const problemBaseURL = "https://expenditure-tracker/problems/"

type problemResponse struct {
	Problem gen.Problem
}

func newProblem(status int, slug, title, detail, instance string, fieldErrors []gen.FieldError) problemResponse {
	problem := gen.Problem{
		Type:     problemBaseURL + slug,
		Title:    title,
		Status:   status,
		Detail:   &detail,
		Instance: &instance,
	}
	if len(fieldErrors) > 0 {
		problem.Errors = &fieldErrors
	}
	return problemResponse{Problem: problem}
}

func validationProblem(instance, detail string, fieldErrors []gen.FieldError) problemResponse {
	return newProblem(http.StatusBadRequest, "validation-error", "Validation failed", detail, instance, fieldErrors)
}

func notFoundProblem(instance, detail string) problemResponse {
	return newProblem(http.StatusNotFound, "not-found", "Not found", detail, instance, nil)
}

func conflictProblem(instance, detail string, fieldErrors []gen.FieldError) problemResponse {
	return newProblem(http.StatusConflict, "conflict", "Conflict", detail, instance, fieldErrors)
}

func internalProblem(instance string) problemResponse {
	return newProblem(http.StatusInternalServerError, "internal", "Internal server error", "an unexpected error occurred", instance, nil)
}

func writeProblem(w http.ResponseWriter, response problemResponse) {
	body, err := json.Marshal(response.Problem)
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(response.Problem.Status)
	_, _ = w.Write(body)
}

func (p problemResponse) VisitListCategoriesResponse(w http.ResponseWriter) error {
	writeProblem(w, p)
	return nil
}

func (p problemResponse) VisitCreateCategoryResponse(w http.ResponseWriter) error {
	writeProblem(w, p)
	return nil
}

func (p problemResponse) VisitGetCategoryResponse(w http.ResponseWriter) error {
	writeProblem(w, p)
	return nil
}

func (p problemResponse) VisitUpdateCategoryResponse(w http.ResponseWriter) error {
	writeProblem(w, p)
	return nil
}

func (p problemResponse) VisitDeleteCategoryResponse(w http.ResponseWriter) error {
	writeProblem(w, p)
	return nil
}

func (p problemResponse) VisitListExpensesResponse(w http.ResponseWriter) error {
	writeProblem(w, p)
	return nil
}

func (p problemResponse) VisitCreateExpenseResponse(w http.ResponseWriter) error {
	writeProblem(w, p)
	return nil
}

func (p problemResponse) VisitGetExpenseResponse(w http.ResponseWriter) error {
	writeProblem(w, p)
	return nil
}

func (p problemResponse) VisitUpdateExpenseResponse(w http.ResponseWriter) error {
	writeProblem(w, p)
	return nil
}

func (p problemResponse) VisitDeleteExpenseResponse(w http.ResponseWriter) error {
	writeProblem(w, p)
	return nil
}

var (
	_ gen.ListCategoriesResponseObject = problemResponse{}
	_ gen.CreateCategoryResponseObject = problemResponse{}
	_ gen.GetCategoryResponseObject    = problemResponse{}
	_ gen.UpdateCategoryResponseObject = problemResponse{}
	_ gen.DeleteCategoryResponseObject = problemResponse{}
	_ gen.ListExpensesResponseObject   = problemResponse{}
	_ gen.CreateExpenseResponseObject  = problemResponse{}
	_ gen.GetExpenseResponseObject     = problemResponse{}
	_ gen.UpdateExpenseResponseObject  = problemResponse{}
	_ gen.DeleteExpenseResponseObject  = problemResponse{}
)
```

- [ ] **Step 5: Write `internal/api/validation.go`**

```go
package api

import (
	"regexp"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
)

var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

func validateCategoryInput(input *gen.CategoryInput) []gen.FieldError {
	if input == nil {
		return []gen.FieldError{{Field: "body", Message: "is required"}}
	}
	var errs []gen.FieldError
	nameLength := utf8.RuneCountInString(input.Name)
	if nameLength < 1 || nameLength > 80 {
		errs = append(errs, gen.FieldError{Field: "name", Message: "must be between 1 and 80 characters"})
	}
	return errs
}

func validateExpenseInput(input *gen.ExpenseInput) []gen.FieldError {
	if input == nil {
		return []gen.FieldError{{Field: "body", Message: "is required"}}
	}
	var errs []gen.FieldError
	if input.AmountMinor <= 0 {
		errs = append(errs, gen.FieldError{Field: "amount_minor", Message: "must be greater than 0"})
	}
	if !currencyPattern.MatchString(input.Currency) {
		errs = append(errs, gen.FieldError{Field: "currency", Message: "must be three uppercase letters"})
	}
	if input.CategoryId == uuid.Nil {
		errs = append(errs, gen.FieldError{Field: "category_id", Message: "is required"})
	}
	if input.SpentOn.IsZero() {
		errs = append(errs, gen.FieldError{Field: "spent_on", Message: "is required"})
	}
	if input.Description != nil && utf8.RuneCountInString(*input.Description) > 500 {
		errs = append(errs, gen.FieldError{Field: "description", Message: "must be at most 500 characters"})
	}
	return errs
}

func pagination(limit, offset *int) (int, int, []gen.FieldError) {
	effectiveLimit := 50
	effectiveOffset := 0
	if limit != nil {
		effectiveLimit = *limit
	}
	if offset != nil {
		effectiveOffset = *offset
	}
	var errs []gen.FieldError
	if effectiveLimit < 1 || effectiveLimit > 200 {
		errs = append(errs, gen.FieldError{Field: "limit", Message: "must be between 1 and 200"})
	}
	if effectiveOffset < 0 {
		errs = append(errs, gen.FieldError{Field: "offset", Message: "must be 0 or greater"})
	}
	return effectiveLimit, effectiveOffset, errs
}
```

Note: `pagination` accepts `*int`; generated `*gen.Limit` and `*gen.Offset` are aliases of `*int`, so they pass directly.

- [ ] **Step 6: Run the tests**

Run: `go test ./internal/api/... -v`
Expected: PASS. If `gen` package does not exist yet, complete Task 1 first.

- [ ] **Step 7: Commit**

```sh
gofmt -w internal/api
git add internal/api/errors.go internal/api/errors_test.go internal/api/validation.go internal/api/validation_test.go
git commit -m "feat: add problem responses and validation helpers"
```

---

## Task 4: Health and category handlers

**Files:**
- Create: `internal/api/test_helpers_test.go`
- Create: `internal/api/categories_test.go`
- Create: `internal/api/handlers.go`
- Create: `internal/api/categories.go`

- [ ] **Step 1: Write shared handler test helpers**

`internal/api/test_helpers_test.go`:

```go
package api

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
	"github.com/rahulv017/expenditure-tracker/internal/store"
)

func newTestHandlers(t *testing.T) (*Handlers, *store.MemoryStore) {
	t.Helper()
	memoryStore := store.NewMemoryStore()
	return NewHandlers(memoryStore), memoryStore
}

func createCategoryViaHandler(t *testing.T, handlers *Handlers, name string) gen.Category {
	t.Helper()
	response, err := handlers.CreateCategory(context.Background(), gen.CreateCategoryRequestObject{
		Body: &gen.CategoryInput{Name: name},
	})
	if err != nil {
		t.Fatalf("CreateCategory(%q): %v", name, err)
	}
	created, ok := response.(gen.CreateCategory201JSONResponse)
	if !ok {
		t.Fatalf("CreateCategory(%q) returned %T, want gen.CreateCategory201JSONResponse", name, response)
	}
	return created.Body
}

func intPtr(value int) *int { return &value }

func mustTestUUID(t *testing.T, value string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(value)
	if err != nil {
		t.Fatalf("parse uuid %q: %v", value, err)
	}
	return id
}

func requireProblem(t *testing.T, response any, status int, field string) gen.Problem {
	t.Helper()
	problemValue, ok := response.(problemResponse)
	if !ok {
		t.Fatalf("response = %T, want problemResponse", response)
	}
	problem := problemValue.Problem
	if problem.Status != status {
		t.Fatalf("problem status = %d, want %d (%+v)", problem.Status, status, problem)
	}
	if !strings.HasPrefix(problem.Type, problemBaseURL) {
		t.Fatalf("problem type = %q, want prefix %q", problem.Type, problemBaseURL)
	}
	if problem.Detail == nil || *problem.Detail == "" {
		t.Fatalf("problem detail is empty")
	}
	if field != "" {
		if problem.Errors == nil {
			t.Fatalf("expected field error for %q, got none", field)
		}
		found := false
		for _, fieldError := range *problem.Errors {
			if fieldError.Field == field && fieldError.Message != "" {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("no field error for %q in %+v", field, *problem.Errors)
		}
	}
	return problem
}
```

- [ ] **Step 2: Write failing category handler tests**

`internal/api/categories_test.go`:

```go
package api

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
	"github.com/rahulv017/expenditure-tracker/internal/store"
)

func TestHealthHandler(t *testing.T) {
	handlers, _ := newTestHandlers(t)
	response, err := handlers.GetHealthz(context.Background(), gen.GetHealthzRequestObject{})
	if err != nil {
		t.Fatalf("GetHealthz: %v", err)
	}
	health, ok := response.(gen.GetHealthz200JSONResponse)
	if !ok {
		t.Fatalf("GetHealthz returned %T", response)
	}
	if health.Status != "ok" {
		t.Fatalf("status = %q, want ok", health.Status)
	}
}

func TestCategoryHandlersCRUD(t *testing.T) {
	handlers, _ := newTestHandlers(t)
	ctx := context.Background()

	response, err := handlers.CreateCategory(ctx, gen.CreateCategoryRequestObject{
		Body: &gen.CategoryInput{Name: "Food"},
	})
	if err != nil {
		t.Fatalf("CreateCategory: %v", err)
	}
	createdResponse, ok := response.(gen.CreateCategory201JSONResponse)
	if !ok {
		t.Fatalf("CreateCategory returned %T", response)
	}
	created := createdResponse.Body
	if created.Name != "Food" || created.Id == uuid.Nil {
		t.Fatalf("created category = %+v", created)
	}
	wantLocation := "/v1/categories/" + created.Id.String()
	if createdResponse.Headers.Location == nil || *createdResponse.Headers.Location != wantLocation {
		t.Fatalf("Location = %v, want %s", createdResponse.Headers.Location, wantLocation)
	}
	if created.CreatedAt.IsZero() || created.UpdatedAt.IsZero() {
		t.Fatalf("timestamps not set: %+v", created)
	}

	duplicateResponse, err := handlers.CreateCategory(ctx, gen.CreateCategoryRequestObject{
		Body: &gen.CategoryInput{Name: "food"},
	})
	if err != nil {
		t.Fatalf("CreateCategory duplicate: %v", err)
	}
	requireProblem(t, duplicateResponse, http.StatusConflict, "name")

	invalidResponse, err := handlers.CreateCategory(ctx, gen.CreateCategoryRequestObject{
		Body: &gen.CategoryInput{Name: ""},
	})
	if err != nil {
		t.Fatalf("CreateCategory invalid: %v", err)
	}
	requireProblem(t, invalidResponse, http.StatusBadRequest, "name")

	getResponse, err := handlers.GetCategory(ctx, gen.GetCategoryRequestObject{Id: created.Id})
	if err != nil {
		t.Fatalf("GetCategory: %v", err)
	}
	got, ok := getResponse.(gen.GetCategory200JSONResponse)
	if !ok {
		t.Fatalf("GetCategory returned %T", getResponse)
	}
	if got.Name != "Food" || got.Id != created.Id {
		t.Fatalf("GetCategory = %+v", got)
	}

	updateResponse, err := handlers.UpdateCategory(ctx, gen.UpdateCategoryRequestObject{
		Id: created.Id, Body: &gen.CategoryInput{Name: "Groceries"},
	})
	if err != nil {
		t.Fatalf("UpdateCategory: %v", err)
	}
	updated, ok := updateResponse.(gen.UpdateCategory200JSONResponse)
	if !ok {
		t.Fatalf("UpdateCategory returned %T", updateResponse)
	}
	if updated.Name != "Groceries" || !updated.CreatedAt.Equal(created.CreatedAt) {
		t.Fatalf("UpdateCategory = %+v, want Groceries with preserved CreatedAt", updated)
	}

	invalidUpdate, err := handlers.UpdateCategory(ctx, gen.UpdateCategoryRequestObject{
		Id: created.Id, Body: &gen.CategoryInput{Name: ""},
	})
	if err != nil {
		t.Fatalf("UpdateCategory invalid: %v", err)
	}
	requireProblem(t, invalidUpdate, http.StatusBadRequest, "name")

	missingGet, err := handlers.GetCategory(ctx, gen.GetCategoryRequestObject{Id: uuid.New()})
	if err != nil {
		t.Fatalf("GetCategory missing: %v", err)
	}
	requireProblem(t, missingGet, http.StatusNotFound, "")

	missingUpdate, err := handlers.UpdateCategory(ctx, gen.UpdateCategoryRequestObject{
		Id: uuid.New(), Body: &gen.CategoryInput{Name: "Missing"},
	})
	if err != nil {
		t.Fatalf("UpdateCategory missing: %v", err)
	}
	requireProblem(t, missingUpdate, http.StatusNotFound, "")

	deleteResponse, err := handlers.DeleteCategory(ctx, gen.DeleteCategoryRequestObject{Id: created.Id})
	if err != nil {
		t.Fatalf("DeleteCategory: %v", err)
	}
	if _, ok := deleteResponse.(gen.DeleteCategory204Response); !ok {
		t.Fatalf("DeleteCategory returned %T", deleteResponse)
	}

	getAfterDelete, err := handlers.GetCategory(ctx, gen.GetCategoryRequestObject{Id: created.Id})
	if err != nil {
		t.Fatalf("GetCategory after delete: %v", err)
	}
	requireProblem(t, getAfterDelete, http.StatusNotFound, "")

	deleteAgain, err := handlers.DeleteCategory(ctx, gen.DeleteCategoryRequestObject{Id: created.Id})
	if err != nil {
		t.Fatalf("DeleteCategory again: %v", err)
	}
	requireProblem(t, deleteAgain, http.StatusNotFound, "")
}

func TestListCategoriesHandler(t *testing.T) {
	handlers, _ := newTestHandlers(t)
	ctx := context.Background()
	for _, name := range []string{"Food", "Bills", "Transport"} {
		createCategoryViaHandler(t, handlers, name)
	}

	response, err := handlers.ListCategories(ctx, gen.ListCategoriesRequestObject{})
	if err != nil {
		t.Fatalf("ListCategories: %v", err)
	}
	list, ok := response.(gen.ListCategories200JSONResponse)
	if !ok {
		t.Fatalf("ListCategories returned %T", response)
	}
	if list.Total != 3 || list.Limit != 50 || list.Offset != 0 || len(list.Items) != 3 {
		t.Fatalf("ListCategories = %+v", list)
	}
	wantNames := []string{"Bills", "Food", "Transport"}
	for i, want := range wantNames {
		if list.Items[i].Name != want {
			t.Fatalf("items[%d] = %q, want %q", i, list.Items[i].Name, want)
		}
	}

	pageResponse, err := handlers.ListCategories(ctx, gen.ListCategoriesRequestObject{
		Params: gen.ListCategoriesParams{Limit: intPtr(1), Offset: intPtr(1)},
	})
	if err != nil {
		t.Fatalf("ListCategories page: %v", err)
	}
	page, ok := pageResponse.(gen.ListCategories200JSONResponse)
	if !ok {
		t.Fatalf("ListCategories page returned %T", pageResponse)
	}
	if page.Total != 3 || page.Limit != 1 || page.Offset != 1 || len(page.Items) != 1 || page.Items[0].Name != "Food" {
		t.Fatalf("ListCategories page = %+v", page)
	}

	badLimit, err := handlers.ListCategories(ctx, gen.ListCategoriesRequestObject{
		Params: gen.ListCategoriesParams{Limit: intPtr(0)},
	})
	if err != nil {
		t.Fatalf("ListCategories bad limit: %v", err)
	}
	requireProblem(t, badLimit, http.StatusBadRequest, "limit")

	badOffset, err := handlers.ListCategories(ctx, gen.ListCategoriesRequestObject{
		Params: gen.ListCategoriesParams{Offset: intPtr(-1)},
	})
	if err != nil {
		t.Fatalf("ListCategories bad offset: %v", err)
	}
	requireProblem(t, badOffset, http.StatusBadRequest, "offset")
}

func TestDeleteCategoryConflict(t *testing.T) {
	handlers, memoryStore := newTestHandlers(t)
	ctx := context.Background()
	category := createCategoryViaHandler(t, handlers, "Food")
	now := time.Date(2026, time.December, 20, 10, 0, 0, 0, time.UTC)
	expense := store.Expense{
		ID:          mustTestUUID(t, "01900000-0000-7000-8000-000000000011"),
		AmountMinor: 1000, Currency: "INR", CategoryID: category.Id,
		SpentOn: now, CreatedAt: now, UpdatedAt: now,
	}
	if _, err := memoryStore.CreateExpense(ctx, expense); err != nil {
		t.Fatalf("seed expense: %v", err)
	}

	response, err := handlers.DeleteCategory(ctx, gen.DeleteCategoryRequestObject{Id: category.Id})
	if err != nil {
		t.Fatalf("DeleteCategory: %v", err)
	}
	problem := requireProblem(t, response, http.StatusConflict, "")
	if problem.Detail == nil || *problem.Detail != "category has expenses" {
		t.Fatalf("detail = %v, want category has expenses", problem.Detail)
	}
}
```

- [ ] **Step 3: Run the tests to verify they fail**

Run: `go test ./internal/api/...`
Expected: FAIL to compile (`Handlers`, `NewHandlers` undefined).

- [ ] **Step 4: Write `internal/api/handlers.go`**

```go
package api

import (
	"context"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
	"github.com/rahulv017/expenditure-tracker/internal/store"
)

type Handlers struct {
	store store.Store
}

func NewHandlers(s store.Store) *Handlers {
	return &Handlers{store: s}
}

func (h *Handlers) GetHealthz(_ context.Context, _ gen.GetHealthzRequestObject) (gen.GetHealthzResponseObject, error) {
	return gen.GetHealthz200JSONResponse{Status: "ok"}, nil
}
```

- [ ] **Step 5: Write `internal/api/categories.go`**

```go
package api

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
	"github.com/rahulv017/expenditure-tracker/internal/store"
)

func toGenCategory(category store.Category) gen.Category {
	return gen.Category{
		Id:        category.ID,
		Name:      category.Name,
		CreatedAt: category.CreatedAt.UTC(),
		UpdatedAt: category.UpdatedAt.UTC(),
	}
}

func (h *Handlers) ListCategories(ctx context.Context, request gen.ListCategoriesRequestObject) (gen.ListCategoriesResponseObject, error) {
	const instance = "/v1/categories"
	limit, offset, errs := pagination(request.Params.Limit, request.Params.Offset)
	if len(errs) > 0 {
		return validationProblem(instance, "one or more fields are invalid", errs), nil
	}
	categories, total, err := h.store.ListCategories(ctx, limit, offset)
	if err != nil {
		return nil, err
	}
	items := make([]gen.Category, 0, len(categories))
	for _, category := range categories {
		items = append(items, toGenCategory(category))
	}
	return gen.ListCategories200JSONResponse{
		Items:  items,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	}, nil
}

func (h *Handlers) CreateCategory(ctx context.Context, request gen.CreateCategoryRequestObject) (gen.CreateCategoryResponseObject, error) {
	const instance = "/v1/categories"
	if errs := validateCategoryInput(request.Body); len(errs) > 0 {
		return validationProblem(instance, "one or more fields are invalid", errs), nil
	}
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Truncate(time.Second)
	category, err := h.store.CreateCategory(ctx, store.Category{
		ID:        id,
		Name:      request.Body.Name,
		CreatedAt: now,
		UpdatedAt: now,
	})
	if errors.Is(err, store.ErrConflict) {
		return conflictProblem(instance, "category name already exists", []gen.FieldError{{
			Field: "name", Message: "must be unique",
		}}), nil
	}
	if err != nil {
		return nil, err
	}
	location := "/v1/categories/" + category.ID.String()
	return gen.CreateCategory201JSONResponse{
		Body:    toGenCategory(category),
		Headers: gen.CreateCategory201ResponseHeaders{Location: &location},
	}, nil
}

func (h *Handlers) GetCategory(ctx context.Context, request gen.GetCategoryRequestObject) (gen.GetCategoryResponseObject, error) {
	instance := "/v1/categories/" + request.Id.String()
	category, err := h.store.GetCategory(ctx, uuid.UUID(request.Id))
	if errors.Is(err, store.ErrNotFound) {
		return notFoundProblem(instance, "category not found"), nil
	}
	if err != nil {
		return nil, err
	}
	return gen.GetCategory200JSONResponse(toGenCategory(category)), nil
}

func (h *Handlers) UpdateCategory(ctx context.Context, request gen.UpdateCategoryRequestObject) (gen.UpdateCategoryResponseObject, error) {
	instance := "/v1/categories/" + request.Id.String()
	if errs := validateCategoryInput(request.Body); len(errs) > 0 {
		return validationProblem(instance, "one or more fields are invalid", errs), nil
	}
	current, err := h.store.GetCategory(ctx, uuid.UUID(request.Id))
	if errors.Is(err, store.ErrNotFound) {
		return notFoundProblem(instance, "category not found"), nil
	}
	if err != nil {
		return nil, err
	}
	current.Name = request.Body.Name
	current.UpdatedAt = time.Now().UTC().Truncate(time.Second)
	updated, err := h.store.UpdateCategory(ctx, current)
	if errors.Is(err, store.ErrConflict) {
		return conflictProblem(instance, "category name already exists", []gen.FieldError{{
			Field: "name", Message: "must be unique",
		}}), nil
	}
	if errors.Is(err, store.ErrNotFound) {
		return notFoundProblem(instance, "category not found"), nil
	}
	if err != nil {
		return nil, err
	}
	return gen.UpdateCategory200JSONResponse(toGenCategory(updated)), nil
}

func (h *Handlers) DeleteCategory(ctx context.Context, request gen.DeleteCategoryRequestObject) (gen.DeleteCategoryResponseObject, error) {
	instance := "/v1/categories/" + request.Id.String()
	err := h.store.DeleteCategory(ctx, uuid.UUID(request.Id))
	switch {
	case errors.Is(err, store.ErrNotFound):
		return notFoundProblem(instance, "category not found"), nil
	case errors.Is(err, store.ErrConflict):
		return conflictProblem(instance, "category has expenses", nil), nil
	case err != nil:
		return nil, err
	default:
		return gen.DeleteCategory204Response{}, nil
	}
}
```

- [ ] **Step 6: Run the category tests**

Run: `go test ./internal/api/... -v`
Expected: PASS (`TestWriteProblemRFC9457`, `TestProblemConstructors`, validation tests, `TestHealthHandler`, `TestCategoryHandlersCRUD`, `TestListCategoriesHandler`, `TestDeleteCategoryConflict`).

- [ ] **Step 7: Commit**

```sh
gofmt -w internal/api
git add internal/api
git commit -m "feat: add category and health HTTP handlers"
```

---

## Task 5: Expense handlers

**Files:**
- Create: `internal/api/expenses_test.go`
- Create: `internal/api/expenses.go`

- [ ] **Step 1: Write failing expense handler tests**

`internal/api/expenses_test.go`:

```go
package api

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
	"github.com/rahulv017/expenditure-tracker/internal/store"
)

func descriptionPtr(value string) *string { return &value }

func testDate(year int, month time.Month, day int) openapi_types.Date {
	return openapi_types.Date{Time: time.Date(year, month, day, 0, 0, 0, 0, time.UTC)}
}

func TestCreateExpenseHandler(t *testing.T) {
	handlers, _ := newTestHandlers(t)
	ctx := context.Background()
	category := createCategoryViaHandler(t, handlers, "Food")

	description := "lunch"
	response, err := handlers.CreateExpense(ctx, gen.CreateExpenseRequestObject{
		Body: &gen.ExpenseInput{
			AmountMinor: 1250,
			Currency:    "INR",
			CategoryId:  category.Id,
			SpentOn:     testDate(2026, time.December, 15),
			Description: &description,
		},
	})
	if err != nil {
		t.Fatalf("CreateExpense: %v", err)
	}
	createdResponse, ok := response.(gen.CreateExpense201JSONResponse)
	if !ok {
		t.Fatalf("CreateExpense returned %T", response)
	}
	created := createdResponse.Body
	if created.Id == uuid.Nil || created.AmountMinor != 1250 || created.Currency != "INR" ||
		created.CategoryId != category.Id || created.SpentOn.String() != "2026-12-15" ||
		created.Description == nil || *created.Description != "lunch" {
		t.Fatalf("created expense = %+v", created)
	}
	wantLocation := "/v1/expenses/" + created.Id.String()
	if createdResponse.Headers.Location == nil || *createdResponse.Headers.Location != wantLocation {
		t.Fatalf("Location = %v, want %s", createdResponse.Headers.Location, wantLocation)
	}

	withoutDescription, err := handlers.CreateExpense(ctx, gen.CreateExpenseRequestObject{
		Body: &gen.ExpenseInput{
			AmountMinor: 500,
			Currency:    "INR",
			CategoryId:  category.Id,
			SpentOn:     testDate(2026, time.December, 16),
		},
	})
	if err != nil {
		t.Fatalf("CreateExpense without description: %v", err)
	}
	noDesc, ok := withoutDescription.(gen.CreateExpense201JSONResponse)
	if !ok {
		t.Fatalf("CreateExpense without description returned %T", withoutDescription)
	}
	if noDesc.Body.Description != nil {
		t.Fatalf("description = %v, want nil", noDesc.Body.Description)
	}

	cases := []struct {
		name      string
		body      *gen.ExpenseInput
		wantField string
	}{
		{
			name: "zero amount",
			body: &gen.ExpenseInput{AmountMinor: 0, Currency: "INR", CategoryId: category.Id, SpentOn: testDate(2026, time.December, 15)},
			wantField: "amount_minor",
		},
		{
			name: "bad currency",
			body: &gen.ExpenseInput{AmountMinor: 100, Currency: "inr", CategoryId: category.Id, SpentOn: testDate(2026, time.December, 15)},
			wantField: "currency",
		},
		{
			name: "missing category",
			body: &gen.ExpenseInput{AmountMinor: 100, Currency: "INR", CategoryId: uuid.Nil, SpentOn: testDate(2026, time.December, 15)},
			wantField: "category_id",
		},
		{
			name: "missing spent_on",
			body: &gen.ExpenseInput{AmountMinor: 100, Currency: "INR", CategoryId: category.Id},
			wantField: "spent_on",
		},
		{
			name: "unknown category",
			body: &gen.ExpenseInput{AmountMinor: 100, Currency: "INR", CategoryId: uuid.New(), SpentOn: testDate(2026, time.December, 15)},
			wantField: "category_id",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			invalidResponse, err := handlers.CreateExpense(ctx, gen.CreateExpenseRequestObject{Body: tc.body})
			if err != nil {
				t.Fatalf("CreateExpense invalid: %v", err)
			}
			requireProblem(t, invalidResponse, http.StatusBadRequest, tc.wantField)
		})
	}
}

func TestGetUpdateDeleteExpenseHandler(t *testing.T) {
	handlers, _ := newTestHandlers(t)
	ctx := context.Background()
	food := createCategoryViaHandler(t, handlers, "Food")
	travel := createCategoryViaHandler(t, handlers, "Travel")

	description := "lunch"
	createResponse, err := handlers.CreateExpense(ctx, gen.CreateExpenseRequestObject{
		Body: &gen.ExpenseInput{
			AmountMinor: 1250, Currency: "INR", CategoryId: food.Id,
			SpentOn: testDate(2026, time.December, 15), Description: &description,
		},
	})
	if err != nil {
		t.Fatalf("CreateExpense: %v", err)
	}
	created, ok := createResponse.(gen.CreateExpense201JSONResponse)
	if !ok {
		t.Fatalf("CreateExpense returned %T", createResponse)
	}

	getResponse, err := handlers.GetExpense(ctx, gen.GetExpenseRequestObject{Id: created.Body.Id})
	if err != nil {
		t.Fatalf("GetExpense: %v", err)
	}
	got, ok := getResponse.(gen.GetExpense200JSONResponse)
	if !ok || got.AmountMinor != 1250 {
		t.Fatalf("GetExpense = %T %+v", getResponse, got)
	}

	missingGet, err := handlers.GetExpense(ctx, gen.GetExpenseRequestObject{Id: uuid.New()})
	if err != nil {
		t.Fatalf("GetExpense missing: %v", err)
	}
	requireProblem(t, missingGet, http.StatusNotFound, "")

	invalidUpdate, err := handlers.UpdateExpense(ctx, gen.UpdateExpenseRequestObject{
		Id: created.Body.Id, Body: &gen.ExpenseInput{AmountMinor: 0, Currency: "INR", CategoryId: food.Id, SpentOn: testDate(2026, time.December, 15)},
	})
	if err != nil {
		t.Fatalf("UpdateExpense invalid: %v", err)
	}
	requireProblem(t, invalidUpdate, http.StatusBadRequest, "amount_minor")

	missingUpdate, err := handlers.UpdateExpense(ctx, gen.UpdateExpenseRequestObject{
		Id: uuid.New(), Body: &gen.ExpenseInput{AmountMinor: 100, Currency: "INR", CategoryId: food.Id, SpentOn: testDate(2026, time.December, 15)},
	})
	if err != nil {
		t.Fatalf("UpdateExpense missing: %v", err)
	}
	requireProblem(t, missingUpdate, http.StatusNotFound, "")

	unknownCategoryUpdate, err := handlers.UpdateExpense(ctx, gen.UpdateExpenseRequestObject{
		Id: created.Body.Id, Body: &gen.ExpenseInput{AmountMinor: 100, Currency: "INR", CategoryId: uuid.New(), SpentOn: testDate(2026, time.December, 15)},
	})
	if err != nil {
		t.Fatalf("UpdateExpense unknown category: %v", err)
	}
	requireProblem(t, unknownCategoryUpdate, http.StatusBadRequest, "category_id")

	updateResponse, err := handlers.UpdateExpense(ctx, gen.UpdateExpenseRequestObject{
		Id: created.Body.Id,
		Body: &gen.ExpenseInput{
			AmountMinor: 2000, Currency: "USD", CategoryId: travel.Id, SpentOn: testDate(2026, time.December, 20),
		},
	})
	if err != nil {
		t.Fatalf("UpdateExpense: %v", err)
	}
	updated, ok := updateResponse.(gen.UpdateExpense200JSONResponse)
	if !ok {
		t.Fatalf("UpdateExpense returned %T", updateResponse)
	}
	if updated.AmountMinor != 2000 || updated.Currency != "USD" || updated.CategoryId != travel.Id ||
		updated.SpentOn.String() != "2026-12-20" || updated.Description != nil ||
		!updated.CreatedAt.Equal(created.Body.CreatedAt) {
		t.Fatalf("UpdateExpense = %+v, want updated fields with preserved CreatedAt %s", updated, created.Body.CreatedAt)
	}

	deleteResponse, err := handlers.DeleteExpense(ctx, gen.DeleteExpenseRequestObject{Id: created.Body.Id})
	if err != nil {
		t.Fatalf("DeleteExpense: %v", err)
	}
	if _, ok := deleteResponse.(gen.DeleteExpense204Response); !ok {
		t.Fatalf("DeleteExpense returned %T", deleteResponse)
	}
	getAfterDelete, err := handlers.GetExpense(ctx, gen.GetExpenseRequestObject{Id: created.Body.Id})
	if err != nil {
		t.Fatalf("GetExpense after delete: %v", err)
	}
	requireProblem(t, getAfterDelete, http.StatusNotFound, "")
	deleteAgain, err := handlers.DeleteExpense(ctx, gen.DeleteExpenseRequestObject{Id: created.Body.Id})
	if err != nil {
		t.Fatalf("DeleteExpense again: %v", err)
	}
	requireProblem(t, deleteAgain, http.StatusNotFound, "")
}

func TestListExpensesHandler(t *testing.T) {
	handlers, memoryStore := newTestHandlers(t)
	ctx := context.Background()
	food := createCategoryViaHandler(t, handlers, "Food")
	travel := createCategoryViaHandler(t, handlers, "Travel")

	now := time.Date(2026, time.December, 20, 10, 0, 0, 0, time.UTC)
	seed := []store.Expense{
		{
			ID: mustTestUUID(t, "01900000-0000-7000-8000-000000000011"), AmountMinor: 100, Currency: "INR",
			CategoryID: food.Id, SpentOn: testDate(2026, time.December, 1).Time, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: mustTestUUID(t, "01900000-0000-7000-8000-000000000012"), AmountMinor: 200, Currency: "INR",
			CategoryID: travel.Id, SpentOn: testDate(2026, time.December, 15).Time, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: mustTestUUID(t, "01900000-0000-7000-8000-000000000013"), AmountMinor: 300, Currency: "INR",
			CategoryID: food.Id, SpentOn: testDate(2026, time.December, 15).Time, CreatedAt: now.Add(time.Hour), UpdatedAt: now,
		},
	}
	for _, expense := range seed {
		if _, err := memoryStore.CreateExpense(ctx, expense); err != nil {
			t.Fatalf("seed expense: %v", err)
		}
	}

	allResponse, err := handlers.ListExpenses(ctx, gen.ListExpensesRequestObject{})
	if err != nil {
		t.Fatalf("ListExpenses: %v", err)
	}
	all, ok := allResponse.(gen.ListExpenses200JSONResponse)
	if !ok {
		t.Fatalf("ListExpenses returned %T", allResponse)
	}
	if all.Total != 3 || all.Limit != 50 || all.Offset != 0 || len(all.Items) != 3 {
		t.Fatalf("ListExpenses = %+v", all)
	}
	wantOrder := []uuid.UUID{seed[2].ID, seed[1].ID, seed[0].ID}
	for i, want := range wantOrder {
		if all.Items[i].Id != want {
			t.Fatalf("items[%d] = %s, want %s", i, all.Items[i].Id, want)
		}
	}

	categoryID := food.Id
	filteredResponse, err := handlers.ListExpenses(ctx, gen.ListExpensesRequestObject{
		Params: gen.ListExpensesParams{CategoryId: &categoryID},
	})
	if err != nil {
		t.Fatalf("ListExpenses category: %v", err)
	}
	filtered, ok := filteredResponse.(gen.ListExpenses200JSONResponse)
	if !ok || filtered.Total != 2 || len(filtered.Items) != 2 ||
		filtered.Items[0].Id != seed[2].ID || filtered.Items[1].Id != seed[0].ID {
		t.Fatalf("category filter = %T %+v", filteredResponse, filtered)
	}

	from := testDate(2026, time.December, 15)
	to := from
	rangedResponse, err := handlers.ListExpenses(ctx, gen.ListExpensesRequestObject{
		Params: gen.ListExpensesParams{From: &from, To: &to},
	})
	if err != nil {
		t.Fatalf("ListExpenses range: %v", err)
	}
	ranged, ok := rangedResponse.(gen.ListExpenses200JSONResponse)
	if !ok || ranged.Total != 2 || len(ranged.Items) != 2 ||
		ranged.Items[0].Id != seed[2].ID || ranged.Items[1].Id != seed[1].ID {
		t.Fatalf("range filter = %T %+v", rangedResponse, ranged)
	}

	pageResponse, err := handlers.ListExpenses(ctx, gen.ListExpensesRequestObject{
		Params: gen.ListExpensesParams{Limit: intPtr(1), Offset: intPtr(1)},
	})
	if err != nil {
		t.Fatalf("ListExpenses page: %v", err)
	}
	page, ok := pageResponse.(gen.ListExpenses200JSONResponse)
	if !ok || page.Total != 3 || page.Limit != 1 || page.Offset != 1 || len(page.Items) != 1 || page.Items[0].Id != seed[1].ID {
		t.Fatalf("page = %T %+v", pageResponse, page)
	}

	unknown := uuid.New()
	emptyResponse, err := handlers.ListExpenses(ctx, gen.ListExpensesRequestObject{
		Params: gen.ListExpensesParams{CategoryId: &unknown},
	})
	if err != nil {
		t.Fatalf("ListExpenses empty: %v", err)
	}
	empty, ok := emptyResponse.(gen.ListExpenses200JSONResponse)
	if !ok || empty.Total != 0 || len(empty.Items) != 0 || empty.Items == nil {
		t.Fatalf("empty result = %T %+v", emptyResponse, empty)
	}

	badLimit, err := handlers.ListExpenses(ctx, gen.ListExpensesRequestObject{
		Params: gen.ListExpensesParams{Limit: intPtr(0)},
	})
	if err != nil {
		t.Fatalf("ListExpenses bad limit: %v", err)
	}
	requireProblem(t, badLimit, http.StatusBadRequest, "limit")

	badOffset, err := handlers.ListExpenses(ctx, gen.ListExpensesRequestObject{
		Params: gen.ListExpensesParams{Offset: intPtr(-1)},
	})
	if err != nil {
		t.Fatalf("ListExpenses bad offset: %v", err)
	}
	requireProblem(t, badOffset, http.StatusBadRequest, "offset")
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./internal/api/...`
Expected: FAIL to compile (expense handler methods undefined).

- [ ] **Step 3: Write `internal/api/expenses.go`**

```go
package api

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
	"github.com/rahulv017/expenditure-tracker/internal/store"
)

func toGenExpense(expense store.Expense) gen.Expense {
	return gen.Expense{
		Id:          expense.ID,
		AmountMinor: expense.AmountMinor,
		Currency:    expense.Currency,
		CategoryId:  expense.CategoryID,
		SpentOn:     openapi_types.Date{Time: expense.SpentOn.UTC()},
		Description: expense.Description,
		CreatedAt:   expense.CreatedAt.UTC(),
		UpdatedAt:   expense.UpdatedAt.UTC(),
	}
}

func dateOnly(value time.Time) time.Time {
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, time.UTC)
}

func (h *Handlers) categoryExists(ctx context.Context, id uuid.UUID) (bool, error) {
	_, err := h.store.GetCategory(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func categoryDoesNotExistProblem(instance string) problemResponse {
	return validationProblem(instance, "one or more fields are invalid", []gen.FieldError{{
		Field: "category_id", Message: "category does not exist",
	}})
}

func (h *Handlers) ListExpenses(ctx context.Context, request gen.ListExpensesRequestObject) (gen.ListExpensesResponseObject, error) {
	const instance = "/v1/expenses"
	limit, offset, errs := pagination(request.Params.Limit, request.Params.Offset)
	if len(errs) > 0 {
		return validationProblem(instance, "one or more fields are invalid", errs), nil
	}
	filter := store.ExpenseFilter{}
	if request.Params.CategoryId != nil {
		categoryID := uuid.UUID(*request.Params.CategoryId)
		filter.CategoryID = &categoryID
	}
	if request.Params.From != nil {
		from := dateOnly(request.Params.From.Time)
		filter.From = &from
	}
	if request.Params.To != nil {
		to := dateOnly(request.Params.To.Time)
		filter.To = &to
	}
	expenses, total, err := h.store.ListExpenses(ctx, filter, limit, offset)
	if err != nil {
		return nil, err
	}
	items := make([]gen.Expense, 0, len(expenses))
	for _, expense := range expenses {
		items = append(items, toGenExpense(expense))
	}
	return gen.ListExpenses200JSONResponse{
		Items:  items,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	}, nil
}

func (h *Handlers) CreateExpense(ctx context.Context, request gen.CreateExpenseRequestObject) (gen.CreateExpenseResponseObject, error) {
	const instance = "/v1/expenses"
	if errs := validateExpenseInput(request.Body); len(errs) > 0 {
		return validationProblem(instance, "one or more fields are invalid", errs), nil
	}
	exists, err := h.categoryExists(ctx, uuid.UUID(request.Body.CategoryId))
	if err != nil {
		return nil, err
	}
	if !exists {
		return categoryDoesNotExistProblem(instance), nil
	}
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Truncate(time.Second)
	expense, err := h.store.CreateExpense(ctx, store.Expense{
		ID:          id,
		AmountMinor: request.Body.AmountMinor,
		Currency:    request.Body.Currency,
		CategoryID:  uuid.UUID(request.Body.CategoryId),
		SpentOn:     dateOnly(request.Body.SpentOn.Time),
		Description: request.Body.Description,
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if errors.Is(err, store.ErrNotFound) {
		return categoryDoesNotExistProblem(instance), nil
	}
	if err != nil {
		return nil, err
	}
	location := "/v1/expenses/" + expense.ID.String()
	return gen.CreateExpense201JSONResponse{
		Body:    toGenExpense(expense),
		Headers: gen.CreateExpense201ResponseHeaders{Location: &location},
	}, nil
}

func (h *Handlers) GetExpense(ctx context.Context, request gen.GetExpenseRequestObject) (gen.GetExpenseResponseObject, error) {
	instance := "/v1/expenses/" + request.Id.String()
	expense, err := h.store.GetExpense(ctx, uuid.UUID(request.Id))
	if errors.Is(err, store.ErrNotFound) {
		return notFoundProblem(instance, "expense not found"), nil
	}
	if err != nil {
		return nil, err
	}
	return gen.GetExpense200JSONResponse(toGenExpense(expense)), nil
}

func (h *Handlers) UpdateExpense(ctx context.Context, request gen.UpdateExpenseRequestObject) (gen.UpdateExpenseResponseObject, error) {
	instance := "/v1/expenses/" + request.Id.String()
	if errs := validateExpenseInput(request.Body); len(errs) > 0 {
		return validationProblem(instance, "one or more fields are invalid", errs), nil
	}
	current, err := h.store.GetExpense(ctx, uuid.UUID(request.Id))
	if errors.Is(err, store.ErrNotFound) {
		return notFoundProblem(instance, "expense not found"), nil
	}
	if err != nil {
		return nil, err
	}
	exists, err := h.categoryExists(ctx, uuid.UUID(request.Body.CategoryId))
	if err != nil {
		return nil, err
	}
	if !exists {
		return categoryDoesNotExistProblem(instance), nil
	}
	current.AmountMinor = request.Body.AmountMinor
	current.Currency = request.Body.Currency
	current.CategoryID = uuid.UUID(request.Body.CategoryId)
	current.SpentOn = dateOnly(request.Body.SpentOn.Time)
	current.Description = request.Body.Description
	current.UpdatedAt = time.Now().UTC().Truncate(time.Second)
	updated, err := h.store.UpdateExpense(ctx, current)
	if errors.Is(err, store.ErrNotFound) {
		return notFoundProblem(instance, "expense not found"), nil
	}
	if err != nil {
		return nil, err
	}
	return gen.UpdateExpense200JSONResponse(toGenExpense(updated)), nil
}

func (h *Handlers) DeleteExpense(ctx context.Context, request gen.DeleteExpenseRequestObject) (gen.DeleteExpenseResponseObject, error) {
	instance := "/v1/expenses/" + request.Id.String()
	err := h.store.DeleteExpense(ctx, uuid.UUID(request.Id))
	if errors.Is(err, store.ErrNotFound) {
		return notFoundProblem(instance, "expense not found"), nil
	}
	if err != nil {
		return nil, err
	}
	return gen.DeleteExpense204Response{}, nil
}
```

- [ ] **Step 4: Run the expense tests**

Run: `go test ./internal/api/... -v`
Expected: PASS including `TestCreateExpenseHandler`, `TestGetUpdateDeleteExpenseHandler`, `TestListExpensesHandler`.

- [ ] **Step 5: Commit**

```sh
gofmt -w internal/api
git add internal/api
git commit -m "feat: add expense HTTP handlers"
```

---

## Task 6: Router, middleware, and HTTP-level tests

**Files:**
- Create: `internal/api/router_test.go`
- Create: `internal/api/router.go`

- [ ] **Step 1: Write failing HTTP-level router tests**

`internal/api/router_test.go`:

```go
package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
	"github.com/rahulv017/expenditure-tracker/internal/store"
)

func newHTTPTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := httptest.NewServer(NewRouter(store.NewMemoryStore(), logger))
	t.Cleanup(server.Close)
	return server
}

func doRequest(t *testing.T, method, url, body string) *http.Response {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	request, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

func decodeBody[T any](t *testing.T, response *http.Response) T {
	t.Helper()
	var value T
	if err := json.NewDecoder(response.Body).Decode(&value); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return value
}

func requireHTTPProblem(t *testing.T, response *http.Response, status int, field string) gen.Problem {
	t.Helper()
	if response.StatusCode != status {
		t.Fatalf("status = %d, want %d", response.StatusCode, status)
	}
	if contentType := response.Header.Get("Content-Type"); contentType != "application/problem+json" {
		t.Fatalf("Content-Type = %q, want application/problem+json", contentType)
	}
	problem := decodeBody[gen.Problem](t, response)
	if problem.Status != status {
		t.Fatalf("problem status = %d, want %d", problem.Status, status)
	}
	if !strings.HasPrefix(problem.Type, problemBaseURL) {
		t.Fatalf("problem type = %q", problem.Type)
	}
	if field != "" {
		if problem.Errors == nil {
			t.Fatalf("expected field error for %q", field)
		}
		found := false
		for _, fieldError := range *problem.Errors {
			if fieldError.Field == field {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("no field error for %q in %+v", field, *problem.Errors)
		}
	}
	return problem
}

func TestRouterHealthAndCategoryFlow(t *testing.T) {
	server := newHTTPTestServer(t)

	healthResponse := doRequest(t, http.MethodGet, server.URL+"/healthz", "")
	if healthResponse.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", healthResponse.StatusCode)
	}
	if contentType := healthResponse.Header.Get("Content-Type"); contentType != "application/json" {
		t.Fatalf("health Content-Type = %q", contentType)
	}
	health := decodeBody[gen.Health](t, healthResponse)
	if health.Status != "ok" {
		t.Fatalf("health status body = %q", health.Status)
	}

	createResponse := doRequest(t, http.MethodPost, server.URL+"/v1/categories", `{"name":"Food"}`)
	if createResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d, body follows", createResponse.StatusCode)
	}
	location := createResponse.Header.Get("Location")
	if !strings.HasPrefix(location, "/v1/categories/") {
		t.Fatalf("Location = %q", location)
	}
	created := decodeBody[gen.Category](t, createResponse)
	if created.Name != "Food" || location != "/v1/categories/"+created.Id.String() {
		t.Fatalf("created = %+v, Location = %q", created, location)
	}

	getResponse := doRequest(t, http.MethodGet, server.URL+location, "")
	if getResponse.StatusCode != http.StatusOK {
		t.Fatalf("get status = %d", getResponse.StatusCode)
	}
	if got := decodeBody[gen.Category](t, getResponse); got.Name != "Food" {
		t.Fatalf("got name = %q", got.Name)
	}

	updateResponse := doRequest(t, http.MethodPut, server.URL+location, `{"name":"Groceries"}`)
	if updateResponse.StatusCode != http.StatusOK {
		t.Fatalf("update status = %d", updateResponse.StatusCode)
	}
	if updated := decodeBody[gen.Category](t, updateResponse); updated.Name != "Groceries" {
		t.Fatalf("updated name = %q", updated.Name)
	}

	listResponse := doRequest(t, http.MethodGet, server.URL+"/v1/categories?limit=1", "")
	if listResponse.StatusCode != http.StatusOK {
		t.Fatalf("list status = %d", listResponse.StatusCode)
	}
	list := decodeBody[gen.CategoryList](t, listResponse)
	if list.Total != 1 || list.Limit != 1 || len(list.Items) != 1 || list.Items[0].Name != "Groceries" {
		t.Fatalf("list = %+v", list)
	}

	deleteResponse := doRequest(t, http.MethodDelete, server.URL+location, "")
	if deleteResponse.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status = %d", deleteResponse.StatusCode)
	}

	missingResponse := doRequest(t, http.MethodGet, server.URL+location, "")
	requireHTTPProblem(t, missingResponse, http.StatusNotFound, "")
}

func TestRouterProblems(t *testing.T) {
	server := newHTTPTestServer(t)

	badLimit := doRequest(t, http.MethodGet, server.URL+"/v1/categories?limit=abc", "")
	problem := requireHTTPProblem(t, badLimit, http.StatusBadRequest, "limit")
	if problem.Type != problemBaseURL+"validation-error" {
		t.Fatalf("type = %q", problem.Type)
	}

	badID := doRequest(t, http.MethodGet, server.URL+"/v1/categories/not-a-uuid", "")
	requireHTTPProblem(t, badID, http.StatusBadRequest, "id")

	malformed := doRequest(t, http.MethodPost, server.URL+"/v1/categories", `{"name":`)
	problem = requireHTTPProblem(t, malformed, http.StatusBadRequest, "")
	if problem.Detail == nil || *problem.Detail != "invalid request body" {
		t.Fatalf("malformed detail = %v", problem.Detail)
	}

	badDate := doRequest(t, http.MethodPost, server.URL+"/v1/expenses",
		`{"amount_minor":100,"currency":"INR","category_id":"01900000-0000-7000-8000-000000000001","spent_on":"2026-13-99"}`)
	problem = requireHTTPProblem(t, badDate, http.StatusBadRequest, "")
	if problem.Detail == nil || *problem.Detail != "invalid request body" {
		t.Fatalf("bad date detail = %v", problem.Detail)
	}

	unknownCategory := doRequest(t, http.MethodPost, server.URL+"/v1/expenses",
		`{"amount_minor":100,"currency":"INR","category_id":"01900000-0000-7000-8000-000000000001","spent_on":"2026-12-15"}`)
	requireHTTPProblem(t, unknownCategory, http.StatusBadRequest, "category_id")

	unknownExpense := doRequest(t, http.MethodGet, server.URL+"/v1/expenses/01900000-0000-7000-8000-000000000099", "")
	requireHTTPProblem(t, unknownExpense, http.StatusNotFound, "")

	badExpenseLimit := doRequest(t, http.MethodGet, server.URL+"/v1/expenses?limit=0", "")
	requireHTTPProblem(t, badExpenseLimit, http.StatusBadRequest, "limit")

	emptyListResponse := doRequest(t, http.MethodGet, server.URL+"/v1/expenses", "")
	if emptyListResponse.StatusCode != http.StatusOK {
		t.Fatalf("empty list status = %d", emptyListResponse.StatusCode)
	}
	emptyList := decodeBody[gen.ExpenseList](t, emptyListResponse)
	if emptyList.Items == nil || len(emptyList.Items) != 0 || emptyList.Total != 0 || emptyList.Limit != 50 {
		t.Fatalf("empty list = %+v", emptyList)
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./internal/api/...`
Expected: FAIL to compile (`NewRouter` undefined).

- [ ] **Step 3: Write `internal/api/router.go`**

```go
package api

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
	"github.com/rahulv017/expenditure-tracker/internal/store"
)

func NewRouter(s store.Store, logger *slog.Logger) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(requestLogger(logger))
	router.Use(recoverer(logger))

	handlers := NewHandlers(s)
	strictHandler := gen.NewStrictHandlerWithOptions(handlers, nil, gen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, _ error) {
			writeProblem(w, validationProblem(r.URL.Path, "invalid request body", nil))
		},
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			logger.Error("request failed",
				"error", err,
				"request_id", middleware.GetReqID(r.Context()),
				"method", r.Method,
				"path", r.URL.Path,
			)
			writeProblem(w, internalProblem(r.URL.Path))
		},
	})
	return gen.HandlerWithOptions(strictHandler, gen.ChiServerOptions{
		BaseRouter: router,
		ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			writeProblem(w, validationProblem(r.URL.Path, "invalid request parameter", parameterErrors(err)))
		},
	})
}

func parameterErrors(err error) []gen.FieldError {
	var invalid *gen.InvalidParamFormatError
	if errors.As(err, &invalid) {
		return []gen.FieldError{{Field: invalid.ParamName, Message: "invalid value"}}
	}
	var required *gen.RequiredParamError
	if errors.As(err, &required) {
		return []gen.FieldError{{Field: required.ParamName, Message: "is required"}}
	}
	return nil
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func requestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(recorder, r)
			logger.Info("request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", recorder.status,
				"duration_ms", time.Since(start).Milliseconds(),
				"request_id", middleware.GetReqID(r.Context()),
			)
		})
	}
}

func recoverer(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if recovered := recover(); recovered != nil {
					logger.Error("panic recovered",
						"panic", recovered,
						"request_id", middleware.GetReqID(r.Context()),
						"method", r.Method,
						"path", r.URL.Path,
					)
					writeProblem(w, internalProblem(r.URL.Path))
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
```

- [ ] **Step 4: Run all unit tests and vet**

Run: `go test ./... && go vet ./...`
Expected: PASS for `internal/api` and `internal/store`; no vet issues.

- [ ] **Step 5: Commit**

```sh
gofmt -w internal/api
git add internal/api/router.go internal/api/router_test.go
git commit -m "feat: wire chi router, middleware, and HTTP tests"
```

---

## Task 7: SQLite store

Per the approved spec, the SQLite store has no automated tests in this iteration; it is verified by compilation here and by the manual smoke run in Task 8.

**Files:**
- Create: `internal/store/schema.sql`
- Create: `internal/store/sqlite.go`

- [ ] **Step 1: Add the SQLite driver dependency**

Run from the repository root:

```sh
go get modernc.org/sqlite@v1.64.0
```

This adds `modernc.org/sqlite` to the root module and registers the SQLite
database driver used by `sql.Open("sqlite", ...)`.

- [ ] **Step 2: Write `internal/store/schema.sql`**

```sql
CREATE TABLE IF NOT EXISTS categories (
    id TEXT PRIMARY KEY NOT NULL,
    name TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS categories_name_unique ON categories (lower(name));

CREATE TABLE IF NOT EXISTS expenses (
    id TEXT PRIMARY KEY NOT NULL,
    amount_minor INTEGER NOT NULL CHECK (amount_minor > 0),
    currency TEXT NOT NULL,
    category_id TEXT NOT NULL REFERENCES categories (id) ON DELETE RESTRICT,
    spent_on TEXT NOT NULL,
    description TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS expenses_spent_on_idx ON expenses (spent_on);
CREATE INDEX IF NOT EXISTS expenses_category_id_idx ON expenses (category_id);
```

- [ ] **Step 3: Write `internal/store/sqlite.go`**

```go
package store

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaSQL string

const timestampLayout = time.RFC3339

type SQLiteStore struct {
	db *sql.DB
}

func OpenSQLite(path string) (*SQLiteStore, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	for _, pragma := range []string{
		"PRAGMA foreign_keys = ON",
		"PRAGMA journal_mode = WAL",
		"PRAGMA busy_timeout = 5000",
	} {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("apply %q: %w", pragma, err)
		}
	}
	for _, statement := range strings.Split(schemaSQL, ";") {
		statement = strings.TrimSpace(statement)
		if statement == "" {
			continue
		}
		if _, err := db.Exec(statement); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("apply schema: %w", err)
		}
	}
	return &SQLiteStore{db: db}, nil
}

func (s *SQLiteStore) Close() error {
	return s.db.Close()
}

func mapSQLiteError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	message := err.Error()
	switch {
	case strings.Contains(message, "UNIQUE constraint failed"):
		return ErrConflict
	case strings.Contains(message, "FOREIGN KEY constraint failed"):
		return ErrConflict
	}
	return err
}

func formatTimestamp(value time.Time) string {
	return value.UTC().Format(timestampLayout)
}

func parseTimestamp(value string) (time.Time, error) {
	parsed, err := time.Parse(timestampLayout, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse timestamp %q: %w", value, err)
	}
	return parsed.UTC(), nil
}

func formatDate(value time.Time) string {
	return value.UTC().Format("2006-01-02")
}

func parseDate(value string) (time.Time, error) {
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse date %q: %w", value, err)
	}
	return parsed.UTC(), nil
}

func nullableString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanCategory(scanner rowScanner) (Category, error) {
	var category Category
	var id, createdAt, updatedAt string
	if err := scanner.Scan(&id, &category.Name, &createdAt, &updatedAt); err != nil {
		return Category{}, err
	}
	parsedID, err := uuid.Parse(id)
	if err != nil {
		return Category{}, fmt.Errorf("parse category id: %w", err)
	}
	created, err := parseTimestamp(createdAt)
	if err != nil {
		return Category{}, err
	}
	updated, err := parseTimestamp(updatedAt)
	if err != nil {
		return Category{}, err
	}
	category.ID = parsedID
	category.CreatedAt = created
	category.UpdatedAt = updated
	return category, nil
}

func scanExpense(scanner rowScanner) (Expense, error) {
	var expense Expense
	var id, categoryID, spentOn, createdAt, updatedAt string
	var description sql.NullString
	if err := scanner.Scan(
		&id, &expense.AmountMinor, &expense.Currency, &categoryID,
		&spentOn, &description, &createdAt, &updatedAt,
	); err != nil {
		return Expense{}, err
	}
	parsedID, err := uuid.Parse(id)
	if err != nil {
		return Expense{}, fmt.Errorf("parse expense id: %w", err)
	}
	parsedCategoryID, err := uuid.Parse(categoryID)
	if err != nil {
		return Expense{}, fmt.Errorf("parse expense category_id: %w", err)
	}
	parsedSpentOn, err := parseDate(spentOn)
	if err != nil {
		return Expense{}, err
	}
	parsedCreatedAt, err := parseTimestamp(createdAt)
	if err != nil {
		return Expense{}, err
	}
	parsedUpdatedAt, err := parseTimestamp(updatedAt)
	if err != nil {
		return Expense{}, err
	}
	expense.ID = parsedID
	expense.CategoryID = parsedCategoryID
	expense.SpentOn = parsedSpentOn
	expense.CreatedAt = parsedCreatedAt
	expense.UpdatedAt = parsedUpdatedAt
	if description.Valid {
		value := description.String
		expense.Description = &value
	}
	return expense, nil
}

func (s *SQLiteStore) CreateCategory(ctx context.Context, category Category) (Category, error) {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO categories (id, name, created_at, updated_at) VALUES (?, ?, ?, ?)`,
		category.ID.String(), category.Name, formatTimestamp(category.CreatedAt), formatTimestamp(category.UpdatedAt),
	)
	if err != nil {
		return Category{}, mapSQLiteError(err)
	}
	return category, nil
}

func (s *SQLiteStore) GetCategory(ctx context.Context, id uuid.UUID) (Category, error) {
	category, err := scanCategory(s.db.QueryRowContext(ctx,
		`SELECT id, name, created_at, updated_at FROM categories WHERE id = ?`, id.String(),
	))
	if err != nil {
		return Category{}, mapSQLiteError(err)
	}
	return category, nil
}

func (s *SQLiteStore) ListCategories(ctx context.Context, limit, offset int) ([]Category, int64, error) {
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM categories`).Scan(&total); err != nil {
		return nil, 0, mapSQLiteError(err)
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, created_at, updated_at FROM categories ORDER BY name ASC, id ASC LIMIT ? OFFSET ?`,
		limit, offset,
	)
	if err != nil {
		return nil, 0, mapSQLiteError(err)
	}
	defer rows.Close()
	categories := make([]Category, 0)
	for rows.Next() {
		category, err := scanCategory(rows)
		if err != nil {
			return nil, 0, mapSQLiteError(err)
		}
		categories = append(categories, category)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, mapSQLiteError(err)
	}
	return categories, total, nil
}

func (s *SQLiteStore) UpdateCategory(ctx context.Context, category Category) (Category, error) {
	result, err := s.db.ExecContext(ctx,
		`UPDATE categories SET name = ?, updated_at = ? WHERE id = ?`,
		category.Name, formatTimestamp(category.UpdatedAt), category.ID.String(),
	)
	if err != nil {
		return Category{}, mapSQLiteError(err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Category{}, err
	}
	if affected == 0 {
		return Category{}, ErrNotFound
	}
	return s.GetCategory(ctx, category.ID)
}

func (s *SQLiteStore) DeleteCategory(ctx context.Context, id uuid.UUID) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM categories WHERE id = ?`, id.String())
	if err != nil {
		return mapSQLiteError(err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) CreateExpense(ctx context.Context, expense Expense) (Expense, error) {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO expenses (id, amount_minor, currency, category_id, spent_on, description, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		expense.ID.String(), expense.AmountMinor, expense.Currency, expense.CategoryID.String(),
		formatDate(expense.SpentOn), nullableString(expense.Description),
		formatTimestamp(expense.CreatedAt), formatTimestamp(expense.UpdatedAt),
	)
	if err != nil {
		return Expense{}, mapSQLiteError(err)
	}
	return expense, nil
}

func (s *SQLiteStore) GetExpense(ctx context.Context, id uuid.UUID) (Expense, error) {
	expense, err := scanExpense(s.db.QueryRowContext(ctx,
		`SELECT id, amount_minor, currency, category_id, spent_on, description, created_at, updated_at
		 FROM expenses WHERE id = ?`, id.String(),
	))
	if err != nil {
		return Expense{}, mapSQLiteError(err)
	}
	return expense, nil
}

func (s *SQLiteStore) ListExpenses(ctx context.Context, filter ExpenseFilter, limit, offset int) ([]Expense, int64, error) {
	conditions := make([]string, 0, 3)
	args := make([]any, 0, 5)
	if filter.CategoryID != nil {
		conditions = append(conditions, "category_id = ?")
		args = append(args, filter.CategoryID.String())
	}
	if filter.From != nil {
		conditions = append(conditions, "spent_on >= ?")
		args = append(args, formatDate(*filter.From))
	}
	if filter.To != nil {
		conditions = append(conditions, "spent_on <= ?")
		args = append(args, formatDate(*filter.To))
	}
	whereClause := ""
	if len(conditions) > 0 {
		whereClause = " WHERE " + strings.Join(conditions, " AND ")
	}

	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM expenses`+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, mapSQLiteError(err)
	}
	query := `SELECT id, amount_minor, currency, category_id, spent_on, description, created_at, updated_at
		FROM expenses` + whereClause + ` ORDER BY spent_on DESC, created_at DESC, id DESC LIMIT ? OFFSET ?`
	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, mapSQLiteError(err)
	}
	defer rows.Close()
	expenses := make([]Expense, 0)
	for rows.Next() {
		expense, err := scanExpense(rows)
		if err != nil {
			return nil, 0, mapSQLiteError(err)
		}
		expenses = append(expenses, expense)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, mapSQLiteError(err)
	}
	return expenses, total, nil
}

func (s *SQLiteStore) UpdateExpense(ctx context.Context, expense Expense) (Expense, error) {
	result, err := s.db.ExecContext(ctx,
		`UPDATE expenses SET amount_minor = ?, currency = ?, category_id = ?, spent_on = ?, description = ?, updated_at = ?
		 WHERE id = ?`,
		expense.AmountMinor, expense.Currency, expense.CategoryID.String(), formatDate(expense.SpentOn),
		nullableString(expense.Description), formatTimestamp(expense.UpdatedAt), expense.ID.String(),
	)
	if err != nil {
		return Expense{}, mapSQLiteError(err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Expense{}, err
	}
	if affected == 0 {
		return Expense{}, ErrNotFound
	}
	return s.GetExpense(ctx, expense.ID)
}

func (s *SQLiteStore) DeleteExpense(ctx context.Context, id uuid.UUID) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM expenses WHERE id = ?`, id.String())
	if err != nil {
		return mapSQLiteError(err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

var _ Store = (*SQLiteStore)(nil)
```

- [ ] **Step 4: Compile-check the new store**

Run: `go build ./... && go vet ./...`
Expected: success with no output.

- [ ] **Step 5: Commit**

```sh
gofmt -w internal/store
git add internal/store/schema.sql internal/store/sqlite.go
git commit -m "feat: add SQLite store implementation"
```

---

## Task 8: Server entrypoint, docs, and manual smoke test

**Files:**
- Modify: `cmd/expenditure-tracker/main.go`
- Modify: `.gitignore`
- Modify: `README.md`

- [ ] **Step 1: Replace `cmd/expenditure-tracker/main.go`**

```go
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rahulv017/expenditure-tracker/internal/api"
	"github.com/rahulv017/expenditure-tracker/internal/store"
)

// version is set at build time via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	flags := flag.NewFlagSet("expenditure-tracker", flag.ContinueOnError)
	showVersion := flags.Bool("version", false, "print version and exit")
	addr := flags.String("addr", "127.0.0.1:8080", "HTTP listen address")
	dbPath := flags.String("db", "expenditure.db", "path to SQLite database file")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Println("expenditure-tracker", version)
		return 0
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	database, err := store.OpenSQLite(*dbPath)
	if err != nil {
		logger.Error("open database", "error", err, "path", *dbPath)
		return 1
	}
	defer func() {
		if err := database.Close(); err != nil {
			logger.Error("close database", "error", err)
		}
	}()

	server := &http.Server{
		Addr:              *addr,
		Handler:           api.NewRouter(database, logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveError := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", *addr, "db", *dbPath)
		serveError <- server.ListenAndServe()
	}()

	select {
	case err := <-serveError:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "error", err)
			return 1
		}
	case <-ctx.Done():
		shutdownContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownContext); err != nil {
			logger.Error("shutdown failed", "error", err)
			return 1
		}
	}
	return 0
}
```

- [ ] **Step 2: Add the default database file to `.gitignore`**

Append to `.gitignore`:

```gitignore
# Local database
/expenditure.db*
```

- [ ] **Step 3: Update `README.md`**

````markdown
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
````

- [ ] **Step 4: Run the build and manual smoke test**

```sh
make test
make build
./bin/expenditure-tracker --addr 127.0.0.1:18080 --db /tmp/expenditure-smoke.db >/tmp/expenditure-smoke.log 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null || true; rm -f /tmp/expenditure-smoke.db* /tmp/expenditure-smoke.log' EXIT
for i in $(seq 1 50); do curl -sf http://127.0.0.1:18080/healthz >/dev/null && break; sleep 0.1; done
CATEGORY_JSON=$(curl -s -X POST http://127.0.0.1:18080/v1/categories -H 'Content-Type: application/json' -d '{"name":"Food"}')
CATEGORY_ID=$(printf '%s' "$CATEGORY_JSON" | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')
curl -s -X POST http://127.0.0.1:18080/v1/expenses -H 'Content-Type: application/json' \
  -d "{\"amount_minor\":1250,\"currency\":\"INR\",\"category_id\":\"$CATEGORY_ID\",\"spent_on\":\"2026-12-15\",\"description\":\"lunch\"}"
echo
curl -s "http://127.0.0.1:18080/v1/expenses?limit=10"
echo
```

Expected:

- `make test` passes.
- Health check returns `{"status":"ok"}`.
- Category creation returns a JSON category with a UUID `id`.
- Expense creation returns the expense with `amount_minor:1250` and `category_id` equal to the created category's id.
- Expense list returns `total: 1` with that expense in `items`.
- Server log contains `msg=listening` and request log lines; no schema or SQLite errors.

- [ ] **Step 5: Commit**

```sh
gofmt -w cmd
git add cmd/expenditure-tracker/main.go .gitignore README.md
git commit -m "feat: serve API with SQLite store and update docs"
```

---

## Task 9: Final verification

- [ ] **Step 1: Verify generation is reproducible**

Run:

```sh
make generate
git diff --exit-code -- internal/api/gen client/client.gen.go client/go.mod client/go.sum
```

Expected: no diff (generated code matches committed files). If `client/go.sum` has missing entries, run `cd client && go mod tidy` and commit the result.

- [ ] **Step 2: Run formatting, vet, tests, and builds**

```sh
gofmt -l .
go vet ./...
go test ./...
cd client && go vet ./... && go build ./... && cd ..
make build
```

Expected: `gofmt -l .` prints nothing; every command succeeds.

- [ ] **Step 3: Check the working tree and commit any generated/formatting updates**

```sh
git status --short
```

If any files changed (for example from `make generate` or `gofmt`), commit them:

```sh
git add -A
git commit -m "chore: regenerate API artifacts and format code"
```

Expected final state: clean working tree on branch `chore/first-plan`, all tests passing.
