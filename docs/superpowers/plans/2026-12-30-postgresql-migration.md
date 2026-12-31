# PostgreSQL Migration Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace SQLite runtime storage with PostgreSQL 17, add `POSTGRES_*` configuration, goose migrations, a one-time SQLite-to-PostgreSQL migration command, and a Compose PostgreSQL service while preserving the HTTP API and store boundary.

**Architecture:** `cmd/expenditure-tracker` loads `internal/config` and opens `internal/store.PostgresStore`, which applies embedded goose migrations and implements the existing `store.Store` interface. `cmd/migrate-sqlite-to-postgres` reads legacy SQLite data through `internal/migrate` and imports it transactionally into PostgreSQL. Compose runs `postgres:17-alpine` plus the app, and handler tests continue using `MemoryStore`.

**Tech Stack:** Go 1.27.5, `database/sql`, `github.com/jackc/pgx/v5/stdlib`, `github.com/pressly/goose/v3`, `modernc.org/sqlite` for legacy migration reads, Docker Compose, PostgreSQL 17.

> Commit steps below assume explicit approval to commit. Do not commit or push without approval.

---

## File Structure

- Create: `internal/config/config.go` — PostgreSQL config loading, validation, DSN construction.
- Create: `internal/config/config_test.go` — config defaults, overrides, validation, redaction test.
- Create: `internal/store/migrations/00001_initial_schema.sql` — PostgreSQL schema.
- Create: `internal/store/postgres.go` — PostgreSQL connection, goose startup migrations, error mapping.
- Create: `internal/store/postgres_test.go` — error mapping unit tests.
- Create: `internal/store/postgres_categories.go` — PostgreSQL category store methods.
- Create: `internal/store/postgres_expenses.go` — PostgreSQL expense store methods.
- Create: `internal/migrate/sqlite.go` — legacy SQLite source reader.
- Create: `internal/migrate/import.go` — transactional PostgreSQL import.
- Create: `internal/migrate/sqlite_test.go` — SQLite source reader tests.
- Create: `cmd/migrate-sqlite-to-postgres/main.go` — migration command entrypoint.
- Modify: `cmd/expenditure-tracker/main.go` — load Postgres config and open PostgreSQL store.
- Delete: `internal/store/sqlite.go`, `internal/store/schema.sql` — remove SQLite runtime store.
- Modify: `compose.yaml`, `Dockerfile`, `Makefile` — PostgreSQL service and migration build target.
- Modify: `README.md`, `docs/architecture.md`, `AGENTS.md` — update documented architecture and operations.

---

### Task 1: Add PostgreSQL Configuration

**Files:**
- Create: `internal/config/config.go`
- Create: `internal/config/config_test.go`

- [ ] **Step 1: Write the failing config tests**

Create `internal/config/config_test.go`:

```go
package config

import (
	"net/url"
	"os"
	"strings"
	"testing"
)

func clearPostgresEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"POSTGRES_HOST",
		"POSTGRES_PORT",
		"POSTGRES_USER",
		"POSTGRES_PASSWORD",
		"POSTGRES_DB",
		"POSTGRES_SSLMODE",
	} {
		oldValue, hadValue := os.LookupEnv(key)
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("unset %s: %v", key, err)
		}
		t.Cleanup(func() {
			if hadValue {
				_ = os.Setenv(key, oldValue)
			} else {
				_ = os.Unsetenv(key)
			}
		})
	}
}

func TestLoadPostgresDefaults(t *testing.T) {
	clearPostgresEnv(t)
	t.Setenv("POSTGRES_PASSWORD", "secret")

	cfg, err := LoadPostgres()
	if err != nil {
		t.Fatalf("LoadPostgres(): %v", err)
	}
	if cfg.Host != "127.0.0.1" {
		t.Fatalf("Host = %q, want 127.0.0.1", cfg.Host)
	}
	if cfg.Port != 5432 {
		t.Fatalf("Port = %d, want 5432", cfg.Port)
	}
	if cfg.User != "expenditure" {
		t.Fatalf("User = %q, want expenditure", cfg.User)
	}
	if cfg.Database != "expenditure_tracker" {
		t.Fatalf("Database = %q, want expenditure_tracker", cfg.Database)
	}
	if cfg.SSLMode != "disable" {
		t.Fatalf("SSLMode = %q, want disable", cfg.SSLMode)
	}
}

func TestLoadPostgresOverrides(t *testing.T) {
	clearPostgresEnv(t)
	t.Setenv("POSTGRES_HOST", "db.internal")
	t.Setenv("POSTGRES_PORT", "6543")
	t.Setenv("POSTGRES_USER", "tracker")
	t.Setenv("POSTGRES_PASSWORD", "tracker-secret")
	t.Setenv("POSTGRES_DB", "tracker_db")
	t.Setenv("POSTGRES_SSLMODE", "require")

	cfg, err := LoadPostgres()
	if err != nil {
		t.Fatalf("LoadPostgres(): %v", err)
	}
	if cfg.Host != "db.internal" || cfg.Port != 6543 || cfg.User != "tracker" ||
		cfg.Password != "tracker-secret" || cfg.Database != "tracker_db" ||
		cfg.SSLMode != "require" {
		t.Fatalf("LoadPostgres() = %+v", cfg)
	}
}

func TestLoadPostgresValidation(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr string
	}{
		{
			name:    "missing password",
			env:     map[string]string{"POSTGRES_PASSWORD": ""},
			wantErr: "POSTGRES_PASSWORD",
		},
		{
			name:    "invalid port text",
			env:     map[string]string{"POSTGRES_PASSWORD": "secret", "POSTGRES_PORT": "abc"},
			wantErr: "POSTGRES_PORT",
		},
		{
			name:    "port zero",
			env:     map[string]string{"POSTGRES_PASSWORD": "secret", "POSTGRES_PORT": "0"},
			wantErr: "POSTGRES_PORT",
		},
		{
			name:    "port too large",
			env:     map[string]string{"POSTGRES_PASSWORD": "secret", "POSTGRES_PORT": "70000"},
			wantErr: "POSTGRES_PORT",
		},
		{
			name:    "empty host",
			env:     map[string]string{"POSTGRES_PASSWORD": "secret", "POSTGRES_HOST": ""},
			wantErr: "POSTGRES_HOST",
		},
		{
			name:    "empty user",
			env:     map[string]string{"POSTGRES_PASSWORD": "secret", "POSTGRES_USER": ""},
			wantErr: "POSTGRES_USER",
		},
		{
			name:    "empty database",
			env:     map[string]string{"POSTGRES_PASSWORD": "secret", "POSTGRES_DB": ""},
			wantErr: "POSTGRES_DB",
		},
		{
			name:    "empty sslmode",
			env:     map[string]string{"POSTGRES_PASSWORD": "secret", "POSTGRES_SSLMODE": ""},
			wantErr: "POSTGRES_SSLMODE",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearPostgresEnv(t)
			for key, value := range tt.env {
				t.Setenv(key, value)
			}
			_, err := LoadPostgres()
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("LoadPostgres() error = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadPostgresErrorDoesNotExposePassword(t *testing.T) {
	clearPostgresEnv(t)
	t.Setenv("POSTGRES_PASSWORD", "super-secret-password")
	t.Setenv("POSTGRES_PORT", "0")

	_, err := LoadPostgres()
	if err == nil {
		t.Fatal("LoadPostgres() error = nil, want error")
	}
	if strings.Contains(err.Error(), "super-secret-password") {
		t.Fatalf("LoadPostgres() error exposes password: %v", err)
	}
}

func TestPostgresConfigDSN(t *testing.T) {
	cfg := PostgresConfig{
		Host:     "db.local",
		Port:     5433,
		User:     "user",
		Password: "p@ss word",
		Database: "expenses",
		SSLMode:  "require",
	}

	parsed, err := url.Parse(cfg.DSN())
	if err != nil {
		t.Fatalf("url.Parse(DSN): %v", err)
	}
	if parsed.Scheme != "postgres" {
		t.Fatalf("scheme = %q, want postgres", parsed.Scheme)
	}
	if parsed.Host != "db.local:5433" {
		t.Fatalf("host = %q, want db.local:5433", parsed.Host)
	}
	if parsed.Path != "/expenses" {
		t.Fatalf("path = %q, want /expenses", parsed.Path)
	}
	if parsed.User.Username() != "user" {
		t.Fatalf("username = %q, want user", parsed.User.Username())
	}
	password, ok := parsed.User.Password()
	if !ok || password != "p@ss word" {
		t.Fatalf("password = %q, ok = %v", password, ok)
	}
	if parsed.Query().Get("sslmode") != "require" {
		t.Fatalf("sslmode = %q, want require", parsed.Query().Get("sslmode"))
	}
}
```

- [ ] **Step 2: Run the config tests and confirm they fail**

Run: `go test ./internal/config`
Expected: FAIL because `LoadPostgres`, `PostgresConfig`, and `DSN` are undefined.

- [ ] **Step 3: Implement the config package**

Create `internal/config/config.go`:

```go
package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

const (
	defaultPostgresHost    = "127.0.0.1"
	defaultPostgresPort    = 5432
	defaultPostgresUser    = "expenditure"
	defaultPostgresDB      = "expenditure_tracker"
	defaultPostgresSSLMode = "disable"
)

type PostgresConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	Database string
	SSLMode  string
}

func (c PostgresConfig) DSN() string {
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(c.User, c.Password),
		Host:   fmt.Sprintf("%s:%d", c.Host, c.Port),
		Path:   c.Database,
	}
	query := u.Query()
	query.Set("sslmode", c.SSLMode)
	u.RawQuery = query.Encode()
	return u.String()
}

func LoadPostgres() (PostgresConfig, error) {
	portValue := strings.TrimSpace(envOrDefault("POSTGRES_PORT", strconv.Itoa(defaultPostgresPort)))
	port, err := strconv.Atoi(portValue)
	if err != nil || port < 1 || port > 65535 {
		return PostgresConfig{}, fmt.Errorf("POSTGRES_PORT must be an integer between 1 and 65535")
	}

	cfg := PostgresConfig{
		Host:     strings.TrimSpace(envOrDefault("POSTGRES_HOST", defaultPostgresHost)),
		Port:     port,
		User:     strings.TrimSpace(envOrDefault("POSTGRES_USER", defaultPostgresUser)),
		Password: os.Getenv("POSTGRES_PASSWORD"),
		Database: strings.TrimSpace(envOrDefault("POSTGRES_DB", defaultPostgresDB)),
		SSLMode:  strings.TrimSpace(envOrDefault("POSTGRES_SSLMODE", defaultPostgresSSLMode)),
	}

	switch {
	case cfg.Host == "":
		return PostgresConfig{}, fmt.Errorf("POSTGRES_HOST must not be empty")
	case cfg.User == "":
		return PostgresConfig{}, fmt.Errorf("POSTGRES_USER must not be empty")
	case cfg.Password == "":
		return PostgresConfig{}, fmt.Errorf("POSTGRES_PASSWORD is required")
	case cfg.Database == "":
		return PostgresConfig{}, fmt.Errorf("POSTGRES_DB must not be empty")
	case cfg.SSLMode == "":
		return PostgresConfig{}, fmt.Errorf("POSTGRES_SSLMODE must not be empty")
	}

	return cfg, nil
}

func envOrDefault(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
```

- [ ] **Step 4: Run the config tests and confirm they pass**

Run: `go test ./internal/config`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/config/config.go internal/config/config_test.go
git commit -m "feat: add postgres configuration"
```

---

### Task 2: Add Embedded Schema Migrations and PostgreSQL Store Core

**Files:**
- Create: `internal/store/migrations/00001_initial_schema.sql`
- Create: `internal/store/postgres.go`
- Create: `internal/store/postgres_test.go`
- Modify: `go.mod`, `go.sum`

- [ ] **Step 1: Add PostgreSQL and goose dependencies**

Run:

```bash
go get github.com/jackc/pgx/v5 github.com/pressly/goose/v3
```

Expected: `go.mod` and `go.sum` include pgx v5 and goose v3.

- [ ] **Step 2: Write the failing PostgreSQL error-mapping tests**

Create `internal/store/postgres_test.go`:

```go
package store

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestMapPostgresError(t *testing.T) {
	other := errors.New("boom")
	tests := []struct {
		name string
		err  error
		want error
	}{
		{name: "nil", err: nil, want: nil},
		{name: "no rows", err: sql.ErrNoRows, want: ErrNotFound},
		{name: "unique violation", err: &pgconn.PgError{Code: "23505"}, want: ErrConflict},
		{name: "foreign key violation", err: &pgconn.PgError{Code: "23503"}, want: ErrConflict},
		{name: "other error", err: other, want: other},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mapPostgresError(tt.err); !errors.Is(got, tt.want) {
				t.Fatalf("mapPostgresError() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsPostgresForeignKeyViolation(t *testing.T) {
	if !isPostgresForeignKeyViolation(&pgconn.PgError{Code: "23503"}) {
		t.Fatal("expected 23503 to be a foreign key violation")
	}
	if isPostgresForeignKeyViolation(&pgconn.PgError{Code: "23505"}) {
		t.Fatal("did not expect 23505 to be a foreign key violation")
	}
	if isPostgresForeignKeyViolation(errors.New("boom")) {
		t.Fatal("did not expect generic error to be a foreign key violation")
	}
}
```

- [ ] **Step 3: Run the PostgreSQL store tests and confirm they fail**

Run: `go test ./internal/store`
Expected: FAIL because `mapPostgresError` and `isPostgresForeignKeyViolation` are undefined.

- [ ] **Step 4: Add the initial goose migration**

Create `internal/store/migrations/00001_initial_schema.sql`:

```sql
-- +goose Up
CREATE TABLE categories (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE UNIQUE INDEX categories_name_unique ON categories (lower(name));

CREATE TABLE expenses (
    id UUID PRIMARY KEY,
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    currency TEXT NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    category_id UUID NOT NULL REFERENCES categories (id) ON DELETE RESTRICT,
    spent_on DATE NOT NULL,
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX expenses_spent_on_idx ON expenses (spent_on);
CREATE INDEX expenses_category_id_idx ON expenses (category_id);

-- +goose Down
DROP TABLE expenses;
DROP TABLE categories;
```

- [ ] **Step 5: Implement PostgreSQL connection, migrations, and error mapping**

Create `internal/store/postgres.go`:

```go
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/rahulv017/expenditure-tracker/internal/config"
)

//go:embed migrations/*.sql
var postgresMigrationsFS embed.FS

type PostgresStore struct {
	db *sql.DB
}

func OpenPostgres(cfg config.PostgresConfig) (*PostgresStore, error) {
	db, err := OpenPostgresDB(cfg)
	if err != nil {
		return nil, err
	}
	return &PostgresStore{db: db}, nil
}

func OpenPostgresDB(cfg config.PostgresConfig) (*sql.DB, error) {
	db, err := sql.Open("pgx", cfg.DSN())
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	if err := db.PingContext(context.Background()); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	if err := applyPostgresMigrations(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func applyPostgresMigrations(db *sql.DB) error {
	goose.SetBaseFS(postgresMigrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("set goose dialect: %w", err)
	}
	if err := goose.Up(db, "migrations"); err != nil {
		return fmt.Errorf("apply postgres migrations: %w", err)
	}
	return nil
}

func (s *PostgresStore) Close() error {
	return s.db.Close()
}

func mapPostgresError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505", "23503":
			return ErrConflict
		}
	}
	return err
}

func isPostgresForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}
```

The `var _ Store = (*PostgresStore)(nil)` compile-time assertion is added at the end of Task 4 once all interface methods exist.

- [ ] **Step 6: Run the store tests and confirm they pass**

Run: `go test ./internal/store`
Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add go.mod go.sum internal/store/migrations/00001_initial_schema.sql internal/store/postgres.go internal/store/postgres_test.go
git commit -m "feat: add postgres migrations and store foundation"
```

---

### Task 3: Implement PostgreSQL Category Operations

**Files:**
- Create: `internal/store/postgres_categories.go`

- [ ] **Step 1: Implement the PostgreSQL category store methods**

Create `internal/store/postgres_categories.go`:

```go
package store

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type postgresRowScanner interface {
	Scan(dest ...any) error
}

func scanPostgresCategory(scanner postgresRowScanner) (Category, error) {
	var category Category
	var id string
	var createdAt, updatedAt time.Time
	if err := scanner.Scan(&id, &category.Name, &createdAt, &updatedAt); err != nil {
		return Category{}, err
	}
	parsedID, err := uuid.Parse(id)
	if err != nil {
		return Category{}, err
	}
	category.ID = parsedID
	category.CreatedAt = createdAt.UTC()
	category.UpdatedAt = updatedAt.UTC()
	return category, nil
}

func (s *PostgresStore) CreateCategory(ctx context.Context, category Category) (Category, error) {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO categories (id, name, created_at, updated_at) VALUES ($1::uuid, $2, $3, $4)`,
		category.ID.String(), category.Name, category.CreatedAt.UTC(), category.UpdatedAt.UTC(),
	)
	if err != nil {
		return Category{}, mapPostgresError(err)
	}
	return category, nil
}

func (s *PostgresStore) GetCategory(ctx context.Context, id uuid.UUID) (Category, error) {
	category, err := scanPostgresCategory(s.db.QueryRowContext(ctx,
		`SELECT id::text, name, created_at, updated_at FROM categories WHERE id = $1::uuid`,
		id.String(),
	))
	if err != nil {
		return Category{}, mapPostgresError(err)
	}
	return category, nil
}

func (s *PostgresStore) ListCategories(ctx context.Context, limit, offset int) ([]Category, int64, error) {
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM categories`).Scan(&total); err != nil {
		return nil, 0, mapPostgresError(err)
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id::text, name, created_at, updated_at FROM categories
		 ORDER BY name COLLATE "C" ASC, id ASC LIMIT $1 OFFSET $2`,
		limit, offset,
	)
	if err != nil {
		return nil, 0, mapPostgresError(err)
	}
	defer rows.Close()

	categories := make([]Category, 0)
	for rows.Next() {
		category, err := scanPostgresCategory(rows)
		if err != nil {
			return nil, 0, mapPostgresError(err)
		}
		categories = append(categories, category)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, mapPostgresError(err)
	}
	return categories, total, nil
}

func (s *PostgresStore) UpdateCategory(ctx context.Context, category Category) (Category, error) {
	result, err := s.db.ExecContext(ctx,
		`UPDATE categories SET name = $1, updated_at = $2 WHERE id = $3::uuid`,
		category.Name, category.UpdatedAt.UTC(), category.ID.String(),
	)
	if err != nil {
		return Category{}, mapPostgresError(err)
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

func (s *PostgresStore) DeleteCategory(ctx context.Context, id uuid.UUID) error {
	result, err := s.db.ExecContext(ctx,
		`DELETE FROM categories WHERE id = $1::uuid`, id.String(),
	)
	if err != nil {
		return mapPostgresError(err)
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
```

- [ ] **Step 2: Verify the package compiles and tests pass**

Run: `go test ./internal/store && go vet ./internal/store`
Expected: PASS with no vet errors.

- [ ] **Step 3: Commit**

```bash
git add internal/store/postgres_categories.go
git commit -m "feat: add postgres category store"
```

---

### Task 4: Implement PostgreSQL Expense Operations

**Files:**
- Create: `internal/store/postgres_expenses.go`

- [ ] **Step 1: Implement the PostgreSQL expense store methods**

Create `internal/store/postgres_expenses.go`:

```go
package store

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

const postgresDateLayout = "2006-01-02"

func formatPostgresDate(value time.Time) string {
	return value.UTC().Format(postgresDateLayout)
}

func parsePostgresDate(value string) (time.Time, error) {
	parsed, err := time.Parse(postgresDateLayout, value)
	if err != nil {
		return time.Time{}, err
	}
	return parsed.UTC(), nil
}

func nullablePostgresString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func scanPostgresExpense(scanner postgresRowScanner) (Expense, error) {
	var expense Expense
	var id, categoryID, spentOn string
	var description sql.NullString
	var createdAt, updatedAt time.Time
	if err := scanner.Scan(
		&id, &expense.AmountMinor, &expense.Currency, &categoryID,
		&spentOn, &description, &createdAt, &updatedAt,
	); err != nil {
		return Expense{}, err
	}
	parsedID, err := uuid.Parse(id)
	if err != nil {
		return Expense{}, err
	}
	parsedCategoryID, err := uuid.Parse(categoryID)
	if err != nil {
		return Expense{}, err
	}
	parsedSpentOn, err := parsePostgresDate(spentOn)
	if err != nil {
		return Expense{}, err
	}
	expense.ID = parsedID
	expense.CategoryID = parsedCategoryID
	expense.SpentOn = parsedSpentOn
	expense.CreatedAt = createdAt.UTC()
	expense.UpdatedAt = updatedAt.UTC()
	if description.Valid {
		value := description.String
		expense.Description = &value
	}
	return expense, nil
}

func (s *PostgresStore) CreateExpense(ctx context.Context, expense Expense) (Expense, error) {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO expenses (id, amount_minor, currency, category_id, spent_on, description, created_at, updated_at)
		 VALUES ($1::uuid, $2, $3, $4::uuid, $5::date, $6, $7, $8)`,
		expense.ID.String(), expense.AmountMinor, expense.Currency, expense.CategoryID.String(),
		formatPostgresDate(expense.SpentOn), nullablePostgresString(expense.Description),
		expense.CreatedAt.UTC(), expense.UpdatedAt.UTC(),
	)
	if err != nil {
		if isPostgresForeignKeyViolation(err) {
			return Expense{}, ErrNotFound
		}
		return Expense{}, mapPostgresError(err)
	}
	return expense, nil
}

func (s *PostgresStore) GetExpense(ctx context.Context, id uuid.UUID) (Expense, error) {
	expense, err := scanPostgresExpense(s.db.QueryRowContext(ctx,
		`SELECT id::text, amount_minor, currency, category_id::text, spent_on::text,
		        description, created_at, updated_at
		 FROM expenses WHERE id = $1::uuid`,
		id.String(),
	))
	if err != nil {
		return Expense{}, mapPostgresError(err)
	}
	return expense, nil
}

func (s *PostgresStore) ListExpenses(ctx context.Context, filter ExpenseFilter, limit, offset int) ([]Expense, int64, error) {
	conditions := make([]string, 0, 3)
	args := make([]any, 0, 5)
	addArg := func(value any) string {
		args = append(args, value)
		return "$" + strconv.Itoa(len(args))
	}

	if filter.CategoryID != nil {
		conditions = append(conditions, "category_id = "+addArg(filter.CategoryID.String())+"::uuid")
	}
	if filter.From != nil {
		conditions = append(conditions, "spent_on >= "+addArg(formatPostgresDate(*filter.From))+"::date")
	}
	if filter.To != nil {
		conditions = append(conditions, "spent_on <= "+addArg(formatPostgresDate(*filter.To))+"::date")
	}
	whereClause := ""
	if len(conditions) > 0 {
		whereClause = " WHERE " + strings.Join(conditions, " AND ")
	}

	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM expenses`+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, mapPostgresError(err)
	}

	limitParam := "$" + strconv.Itoa(len(args)+1)
	offsetParam := "$" + strconv.Itoa(len(args)+2)
	query := `SELECT id::text, amount_minor, currency, category_id::text, spent_on::text,
	                 description, created_at, updated_at
	          FROM expenses` + whereClause +
		` ORDER BY spent_on DESC, created_at DESC, id DESC LIMIT ` + limitParam + ` OFFSET ` + offsetParam
	queryArgs := append(append([]any{}, args...), limit, offset)

	rows, err := s.db.QueryContext(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, mapPostgresError(err)
	}
	defer rows.Close()

	expenses := make([]Expense, 0)
	for rows.Next() {
		expense, err := scanPostgresExpense(rows)
		if err != nil {
			return nil, 0, mapPostgresError(err)
		}
		expenses = append(expenses, expense)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, mapPostgresError(err)
	}
	return expenses, total, nil
}

func (s *PostgresStore) UpdateExpense(ctx context.Context, expense Expense) (Expense, error) {
	result, err := s.db.ExecContext(ctx,
		`UPDATE expenses SET amount_minor = $1, currency = $2, category_id = $3::uuid,
		        spent_on = $4::date, description = $5, updated_at = $6
		 WHERE id = $7::uuid`,
		expense.AmountMinor, expense.Currency, expense.CategoryID.String(),
		formatPostgresDate(expense.SpentOn), nullablePostgresString(expense.Description),
		expense.UpdatedAt.UTC(), expense.ID.String(),
	)
	if err != nil {
		if isPostgresForeignKeyViolation(err) {
			return Expense{}, ErrNotFound
		}
		return Expense{}, mapPostgresError(err)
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

func (s *PostgresStore) DeleteExpense(ctx context.Context, id uuid.UUID) error {
	result, err := s.db.ExecContext(ctx,
		`DELETE FROM expenses WHERE id = $1::uuid`, id.String(),
	)
	if err != nil {
		return mapPostgresError(err)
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

var _ Store = (*PostgresStore)(nil)
```

- [ ] **Step 2: Verify the package compiles and tests pass**

Run: `go test ./internal/store && go vet ./internal/store`
Expected: PASS with no vet errors.

- [ ] **Step 3: Commit**

```bash
git add internal/store/postgres_expenses.go
git commit -m "feat: add postgres expense store"
```

---

### Task 5: Wire the Server to PostgreSQL and Remove SQLite Runtime

**Files:**
- Modify: `cmd/expenditure-tracker/main.go`
- Delete: `internal/store/sqlite.go`
- Delete: `internal/store/schema.sql`

- [ ] **Step 1: Update server entrypoint**

Replace `cmd/expenditure-tracker/main.go` with:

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
	"github.com/rahulv017/expenditure-tracker/internal/config"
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
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Println("expenditure-tracker", version)
		return 0
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	cfg, err := config.LoadPostgres()
	if err != nil {
		logger.Error("load config", "error", err)
		return 1
	}
	database, err := store.OpenPostgres(cfg)
	if err != nil {
		logger.Error("open database", "error", err)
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
		logger.Info("listening", "addr", *addr, "postgres_host", cfg.Host, "postgres_db", cfg.Database)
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

- [ ] **Step 2: Delete the SQLite runtime store and schema**

Run:

```bash
rm internal/store/sqlite.go internal/store/schema.sql
```

- [ ] **Step 3: Run the root test suite and vet**

Run: `go test ./... && go vet ./...`
Expected: All packages compile and tests pass. `internal/api` tests still use `MemoryStore`.

- [ ] **Step 4: Commit**

```bash
git add cmd/expenditure-tracker/main.go internal/store/sqlite.go internal/store/schema.sql
git commit -m "feat: switch runtime storage to postgres"
```

---

### Task 6: Add SQLite-to-PostgreSQL Migration Command

**Files:**
- Create: `internal/migrate/sqlite.go`
- Create: `internal/migrate/import.go`
- Create: `internal/migrate/sqlite_test.go`
- Create: `cmd/migrate-sqlite-to-postgres/main.go`

- [ ] **Step 1: Write the failing SQLite reader test**

Create `internal/migrate/sqlite_test.go`:

```go
package migrate

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func TestReadSQLite(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "expenditure.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()

	statements := []string{
		`CREATE TABLE categories (
			id TEXT PRIMARY KEY NOT NULL,
			name TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE expenses (
			id TEXT PRIMARY KEY NOT NULL,
			amount_minor INTEGER NOT NULL,
			currency TEXT NOT NULL,
			category_id TEXT NOT NULL,
			spent_on TEXT NOT NULL,
			description TEXT,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`INSERT INTO categories (id, name, created_at, updated_at)
		 VALUES ('01900000-0000-7000-8000-000000000001', 'Food',
		         '2026-12-20T10:00:00Z', '2026-12-20T10:00:00Z')`,
		`INSERT INTO expenses (id, amount_minor, currency, category_id, spent_on, description, created_at, updated_at)
		 VALUES ('01900000-0000-7000-8000-000000000011', 1250, 'INR',
		         '01900000-0000-7000-8000-000000000001', '2026-12-20', 'lunch',
		         '2026-12-20T10:00:00Z', '2026-12-20T10:00:00Z')`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("exec statement: %v", err)
		}
	}

	data, err := ReadSQLite(ctx, path)
	if err != nil {
		t.Fatalf("ReadSQLite: %v", err)
	}
	if len(data.Categories) != 1 {
		t.Fatalf("categories = %d, want 1", len(data.Categories))
	}
	category := data.Categories[0]
	if category.ID.String() != "01900000-0000-7000-8000-000000000001" || category.Name != "Food" {
		t.Fatalf("category = %+v", category)
	}
	wantTime := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	if !category.CreatedAt.Equal(wantTime) || !category.UpdatedAt.Equal(wantTime) {
		t.Fatalf("category timestamps = %v, %v", category.CreatedAt, category.UpdatedAt)
	}
	if len(data.Expenses) != 1 {
		t.Fatalf("expenses = %d, want 1", len(data.Expenses))
	}
	expense := data.Expenses[0]
	if expense.ID.String() != "01900000-0000-7000-8000-000000000011" ||
		expense.CategoryID.String() != "01900000-0000-7000-8000-000000000001" ||
		expense.AmountMinor != 1250 || expense.Currency != "INR" {
		t.Fatalf("expense = %+v", expense)
	}
	wantSpentOn := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	if !expense.SpentOn.Equal(wantSpentOn) {
		t.Fatalf("expense spent_on = %v, want %v", expense.SpentOn, wantSpentOn)
	}
	if expense.Description == nil || *expense.Description != "lunch" {
		t.Fatalf("expense description = %v", expense.Description)
	}
}
```

- [ ] **Step 2: Run the migration package tests and confirm they fail**

Run: `go test ./internal/migrate`
Expected: FAIL because `ReadSQLite` is undefined.

- [ ] **Step 3: Implement SQLite source reading**

Create `internal/migrate/sqlite.go`:

```go
package migrate

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"

	"github.com/rahulv017/expenditure-tracker/internal/store"
)

type SourceData struct {
	Categories []store.Category
	Expenses   []store.Expense
}

func ReadSQLite(ctx context.Context, path string) (SourceData, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return SourceData{}, fmt.Errorf("open sqlite: %w", err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return SourceData{}, fmt.Errorf("open sqlite: %w", err)
	}

	categories, err := readSQLiteCategories(ctx, db)
	if err != nil {
		return SourceData{}, err
	}
	expenses, err := readSQLiteExpenses(ctx, db)
	if err != nil {
		return SourceData{}, err
	}
	return SourceData{Categories: categories, Expenses: expenses}, nil
}

func readSQLiteCategories(ctx context.Context, db *sql.DB) ([]store.Category, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT id, name, created_at, updated_at FROM categories ORDER BY name ASC, id ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("read sqlite categories: %w", err)
	}
	defer rows.Close()

	categories := make([]store.Category, 0)
	for rows.Next() {
		var id, name, createdAt, updatedAt string
		if err := rows.Scan(&id, &name, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan sqlite category: %w", err)
		}
		parsedID, err := uuid.Parse(id)
		if err != nil {
			return nil, fmt.Errorf("parse sqlite category id %q: %w", id, err)
		}
		created, err := parseSQLiteTime(createdAt)
		if err != nil {
			return nil, err
		}
		updated, err := parseSQLiteTime(updatedAt)
		if err != nil {
			return nil, err
		}
		categories = append(categories, store.Category{
			ID:        parsedID,
			Name:      name,
			CreatedAt: created,
			UpdatedAt: updated,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read sqlite categories: %w", err)
	}
	return categories, nil
}

func readSQLiteExpenses(ctx context.Context, db *sql.DB) ([]store.Expense, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT id, amount_minor, currency, category_id, spent_on, description, created_at, updated_at
		 FROM expenses ORDER BY spent_on DESC, created_at DESC, id DESC`,
	)
	if err != nil {
		return nil, fmt.Errorf("read sqlite expenses: %w", err)
	}
	defer rows.Close()

	expenses := make([]store.Expense, 0)
	for rows.Next() {
		var id, currency, categoryID, spentOn, createdAt, updatedAt string
		var description sql.NullString
		var amountMinor int64
		if err := rows.Scan(&id, &amountMinor, &currency, &categoryID, &spentOn, &description, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan sqlite expense: %w", err)
		}
		parsedID, err := uuid.Parse(id)
		if err != nil {
			return nil, fmt.Errorf("parse sqlite expense id %q: %w", id, err)
		}
		parsedCategoryID, err := uuid.Parse(categoryID)
		if err != nil {
			return nil, fmt.Errorf("parse sqlite expense category id %q: %w", categoryID, err)
		}
		parsedSpentOn, err := time.Parse("2006-01-02", spentOn)
		if err != nil {
			return nil, fmt.Errorf("parse sqlite spent_on %q: %w", spentOn, err)
		}
		created, err := parseSQLiteTime(createdAt)
		if err != nil {
			return nil, err
		}
		updated, err := parseSQLiteTime(updatedAt)
		if err != nil {
			return nil, err
		}
		expense := store.Expense{
			ID:          parsedID,
			AmountMinor: amountMinor,
			Currency:    currency,
			CategoryID:  parsedCategoryID,
			SpentOn:     parsedSpentOn.UTC(),
			CreatedAt:   created,
			UpdatedAt:   updated,
		}
		if description.Valid {
			value := description.String
			expense.Description = &value
		}
		expenses = append(expenses, expense)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read sqlite expenses: %w", err)
	}
	return expenses, nil
}

func parseSQLiteTime(value string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse sqlite timestamp %q: %w", value, err)
	}
	return parsed.UTC(), nil
}
```

- [ ] **Step 4: Implement transactional import**

Create `internal/migrate/import.go`:

```go
package migrate

import (
	"context"
	"database/sql"
	"fmt"
)

func Import(ctx context.Context, db *sql.DB, data SourceData) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var categoryCount, expenseCount int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM categories`).Scan(&categoryCount); err != nil {
		return fmt.Errorf("count postgres categories: %w", err)
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM expenses`).Scan(&expenseCount); err != nil {
		return fmt.Errorf("count postgres expenses: %w", err)
	}
	if categoryCount > 0 || expenseCount > 0 {
		return fmt.Errorf("postgres target is not empty (categories=%d, expenses=%d)", categoryCount, expenseCount)
	}

	for _, category := range data.Categories {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO categories (id, name, created_at, updated_at) VALUES ($1::uuid, $2, $3, $4)`,
			category.ID.String(), category.Name, category.CreatedAt.UTC(), category.UpdatedAt.UTC(),
		); err != nil {
			return fmt.Errorf("insert category %s: %w", category.ID, err)
		}
	}
	for _, expense := range data.Expenses {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO expenses (id, amount_minor, currency, category_id, spent_on, description, created_at, updated_at)
			 VALUES ($1::uuid, $2, $3, $4::uuid, $5::date, $6, $7, $8)`,
			expense.ID.String(), expense.AmountMinor, expense.Currency, expense.CategoryID.String(),
			expense.SpentOn.UTC().Format("2006-01-02"), nullableSQLiteString(expense.Description),
			expense.CreatedAt.UTC(), expense.UpdatedAt.UTC(),
		); err != nil {
			return fmt.Errorf("insert expense %s: %w", expense.ID, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit import: %w", err)
	}
	return nil
}

func nullableSQLiteString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}
```

- [ ] **Step 5: Add the migration command**

Create `cmd/migrate-sqlite-to-postgres/main.go`:

```go
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/rahulv017/expenditure-tracker/internal/config"
	"github.com/rahulv017/expenditure-tracker/internal/migrate"
	"github.com/rahulv017/expenditure-tracker/internal/store"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	flags := flag.NewFlagSet("migrate-sqlite-to-postgres", flag.ContinueOnError)
	sqlitePath := flags.String("sqlite-db", "expenditure.db", "path to source SQLite database file")
	if err := flags.Parse(args); err != nil {
		return 2
	}

	cfg, err := config.LoadPostgres()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	ctx := context.Background()
	data, err := migrate.ReadSQLite(ctx, *sqlitePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "read sqlite:", err)
		return 1
	}
	db, err := store.OpenPostgresDB(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "open postgres:", err)
		return 1
	}
	defer func() { _ = db.Close() }()

	if err := migrate.Import(ctx, db, data); err != nil {
		fmt.Fprintln(os.Stderr, "import data:", err)
		return 1
	}
	fmt.Printf("migrated categories=%d expenses=%d from %s\n", len(data.Categories), len(data.Expenses), *sqlitePath)
	return 0
}
```

- [ ] **Step 6: Run the migration tests and tidy modules**

Run:

```bash
go test ./internal/migrate
go mod tidy
go test ./...
```

Expected: all tests pass; `internal/migrate/sqlite_test.go` passes.

- [ ] **Step 7: Commit**

```bash
git add internal/migrate cmd/migrate-sqlite-to-postgres go.mod go.sum
git commit -m "feat: add sqlite to postgres migration command"
```

---

### Task 7: Add PostgreSQL Compose Service and Update Build Files

**Files:**
- Modify: `compose.yaml`
- Modify: `Dockerfile`
- Modify: `Makefile`

- [ ] **Step 1: Update Compose with the PostgreSQL service**

Replace `compose.yaml` with:

```yaml
services:
  postgres:
    image: postgres:17-alpine
    environment:
      POSTGRES_USER: ${POSTGRES_USER:-expenditure}
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD:-expenditure}
      POSTGRES_DB: ${POSTGRES_DB:-expenditure_tracker}
    ports:
      - "${POSTGRES_HOST_PORT:-5432}:5432"
    volumes:
      - postgres-data:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U $${POSTGRES_USER} -d $${POSTGRES_DB}"]
      interval: 5s
      timeout: 5s
      retries: 10
    restart: unless-stopped

  app:
    build:
      context: .
      args:
        VERSION: ${VERSION:-dev}
    image: expenditure-tracker:local
    depends_on:
      postgres:
        condition: service_healthy
    environment:
      POSTGRES_HOST: postgres
      POSTGRES_PORT: 5432
      POSTGRES_USER: ${POSTGRES_USER:-expenditure}
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD:-expenditure}
      POSTGRES_DB: ${POSTGRES_DB:-expenditure_tracker}
      POSTGRES_SSLMODE: ${POSTGRES_SSLMODE:-disable}
    ports:
      - "${APP_PORT:-8080}:8080"
    restart: unless-stopped
    stop_grace_period: 15s

volumes:
  postgres-data:
```

- [ ] **Step 2: Remove SQLite volume assumptions from the Dockerfile**

Replace `Dockerfile` with:

```dockerfile
# syntax=docker/dockerfile:1

FROM golang:1.27.5-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .
ARG VERSION=dev
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build \
    -trimpath \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/expenditure-tracker \
    ./cmd/expenditure-tracker

FROM alpine:3.22

RUN addgroup -S app \
    && adduser -S -G app -H -h /app app \
    && mkdir -p /app \
    && chown -R app:app /app

COPY --from=build /out/expenditure-tracker /usr/local/bin/expenditure-tracker

USER app
WORKDIR /app

EXPOSE 8080

HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -q -O /dev/null http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["expenditure-tracker"]
CMD ["--addr", "0.0.0.0:8080"]
```

- [ ] **Step 3: Add migration build/run targets to the Makefile**

Replace `Makefile` with:

```make
BINARY  := expenditure-tracker
CMD     := ./cmd/expenditure-tracker
MIGRATE_BINARY := migrate-sqlite-to-postgres
MIGRATE_CMD := ./cmd/migrate-sqlite-to-postgres
VERSION ?= dev
LDFLAGS := -X main.version=$(VERSION)
COMPOSE ?= docker compose
SQLITE_DB ?= expenditure.db

.PHONY: all generate build build-migrate run migrate-sqlite-to-postgres test fmt vet tidy clean compose-up compose-down

all: generate build

generate:
	go tool oapi-codegen -config api/oapi-codegen.server.yaml api/openapi.yaml
	go tool oapi-codegen -config api/oapi-codegen.client.yaml api/openapi.yaml
	cd client && go mod tidy && go build ./...

build:
	go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY) $(CMD)

build-migrate:
	go build -o bin/$(MIGRATE_BINARY) $(MIGRATE_CMD)

run:
	go run $(CMD)

migrate-sqlite-to-postgres:
	go run $(MIGRATE_CMD) --sqlite-db "$(SQLITE_DB)"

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

compose-up:
	VERSION=$(VERSION) $(COMPOSE) up --build -d --wait

compose-down:
	$(COMPOSE) down --remove-orphans
```

- [ ] **Step 4: Verify Compose syntax and build targets**

Run:

```bash
docker compose config
make build
make build-migrate
make test
make vet
```

Expected: all commands pass and both binaries are produced under `bin/`.

- [ ] **Step 5: Commit**

```bash
git add compose.yaml Dockerfile Makefile
git commit -m "build: add postgres compose service and migration target"
```

---

### Task 8: Update Documentation and Architecture References

**Files:**
- Modify: `README.md`
- Modify: `docs/architecture.md`
- Modify: `AGENTS.md`

- [ ] **Step 1: Update README requirements, configuration, migration, and layout**

Replace `README.md` with:

````markdown
# expenditure-tracker

Application to track monthly expenditure.

## Requirements

- Go 1.27.5 or newer (see `go.mod`)
- Docker with Docker Compose (for the container workflow)
- PostgreSQL 17 (provided by the Compose stack for local development)

## Getting started

Start PostgreSQL:

```sh
docker compose up -d --wait postgres
export POSTGRES_PASSWORD=expenditure
make run
```

The server connects to `127.0.0.1:5432` with user `expenditure` and database
`expenditure_tracker` by default. PostgreSQL schema migrations run automatically
at startup.

Flags:

- `--addr` — HTTP listen address (default `127.0.0.1:8080`)
- `--version` — print the build version and exit

## PostgreSQL configuration

The server and migration command read these environment variables:

| Variable | Default | Notes |
| --- | --- | --- |
| `POSTGRES_HOST` | `127.0.0.1` | Use `postgres` inside Compose |
| `POSTGRES_PORT` | `5432` | TCP port |
| `POSTGRES_USER` | `expenditure` | Database user |
| `POSTGRES_PASSWORD` | none | Required |
| `POSTGRES_DB` | `expenditure_tracker` | Database name |
| `POSTGRES_SSLMODE` | `disable` | PostgreSQL `sslmode` value |

`POSTGRES_PASSWORD` has no default outside Compose. Compose supplies
`expenditure` for local development unless overridden.

## Run with Docker Compose

Build the image and start PostgreSQL and the API on http://localhost:8080:

```sh
make compose-up
curl -fsS http://localhost:8080/healthz
```

`make compose-up` rebuilds the image, starts the `postgres` service, waits for
its health check, starts the `app` service, and waits for the container health
check. PostgreSQL data lives in the Compose named volume `postgres-data`, so it
survives restarts and Compose shutdowns.

Stop and remove the stack with:

```sh
make compose-down
```

This keeps the PostgreSQL data volume. To also delete stored data:

```sh
docker compose down -v
```

Override the host ports, credentials, or embedded build version when needed:

```sh
APP_PORT=9090 POSTGRES_HOST_PORT=5433 make compose-up
POSTGRES_PASSWORD=local-secret make compose-up
make compose-up VERSION=0.1.0
```

Follow service logs with `docker compose logs -f app` or
`docker compose logs -f postgres`.

## Migrating from SQLite

SQLite is no longer used at runtime. A one-time command copies existing SQLite
categories and expenses into an empty PostgreSQL database while preserving IDs
and timestamps:

```sh
export POSTGRES_PASSWORD=expenditure
make migrate-sqlite-to-postgres SQLITE_DB=/path/to/expenditure.db
```

The target PostgreSQL database must be empty. The command runs in a single
transaction and leaves the source SQLite file unchanged. The old
`expenditure-data` volume and `--db` server flag are no longer used.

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

- Category name uniqueness is enforced by PostgreSQL `lower(name)` while the
  in-memory test store uses Unicode `strings.EqualFold`. Non-ASCII names
  differing only by case may behave differently between them.
- The PostgreSQL store is verified manually with Docker Compose; there are no
  automated PostgreSQL integration tests yet.

## Project layout

```text
.agents/skills/             Repository agent skills (system-architecture)
AGENTS.md                   Repository change instructions and validation
api/                        OpenAPI spec and oapi-codegen configs
client/                     Generated standalone client module
cmd/expenditure-tracker/    Server entrypoint
cmd/migrate-sqlite-to-postgres/ One-time SQLite data migration command
compose.yaml                Local Compose stack (PostgreSQL + app)
Dockerfile                  Server container image
docs/architecture.md        System architecture diagram and boundaries
docs/superpowers/           Design specs and implementation plans
internal/api/               Generated strict server, handlers, router, validation
internal/config/            Environment-based PostgreSQL configuration
internal/migrate/           Legacy SQLite reader and PostgreSQL import
internal/store/             Store interface, MemoryStore, PostgresStore, migrations
```

## Development tasks

```sh
make generate   # regenerate server types and client from api/openapi.yaml
make build      # build bin/expenditure-tracker
make build-migrate # build bin/migrate-sqlite-to-postgres
make run        # run the server against PostgreSQL
make migrate-sqlite-to-postgres # import SQLITE_DB into PostgreSQL
make test       # run unit tests and build the client module
make fmt        # format code
make vet        # run go vet
make tidy       # tidy both Go modules
make clean      # remove build output
make compose-up   # build image, start PostgreSQL + app, wait for healthy
make compose-down # stop and remove Compose containers, keep PostgreSQL volume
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
````

- [ ] **Step 2: Update AGENTS.md architecture and validation rules**

Replace the store and container bullets in `AGENTS.md`, and update the
validation section, so it reads:

```markdown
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
```

Update the validation bullets to include:

```markdown
- PostgreSQL, Compose, or migration changes: `docker compose config` and the
  end-to-end Compose verification described in
  `docs/superpowers/specs/2026-12-30-postgresql-migration-design.md`.
```

- [ ] **Step 3: Update the architecture diagram and boundaries**

Replace `docs/architecture.md` with:

````markdown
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
    Migrations["goose v3<br/>embedded SQL migrations"]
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
    Postgres --> Migrations
    Postgres --> DB
    StoreAPI -.-> Memory
    Tests -.-> Memory
    Tests -.-> Handlers
    GenServer -.-> Strict
    GenServer -.-> Handlers
  end

  subgraph Migration["Legacy data migration"]
    MigrateCmd["cmd/migrate-sqlite-to-postgres<br/>one-time migration command"]
    SQLiteSource["internal/migrate<br/>legacy SQLite reader + transactional import"]
    LegacyDB[("Legacy SQLite file<br/>--sqlite-db")]

    LegacyDB --> SQLiteSource
    SQLiteSource --> MigrateCmd
    Config --> MigrateCmd
    MigrateCmd --> DB
  end

  subgraph Deploy["Container deployment"]
    Dockerfile["Dockerfile<br/>multi-stage, CGO_ENABLED=0, non-root app user"]
    Compose["compose.yaml<br/>postgres:17-alpine + app service"]
    Volume[("postgres-data named volume<br/>/var/lib/postgresql/data")]
    AppHealth["App healthcheck<br/>GET /healthz"]
    PGHealth["PostgreSQL healthcheck<br/>pg_isready"]

    Dockerfile --> Main
    Compose --> Dockerfile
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
  environment variables with local defaults. The server and migration command
  share the same configuration loader and PostgreSQL connection code.
- **Handlers:** Handler files validate input, call the `store.Store` interface,
  map domain errors, and return JSON or RFC 9457 problem responses. There is no
  separate service layer while business logic remains simple enough to live in
  handlers.
- **Persistence:** `PostgresStore` is the production implementation and uses
  `database/sql` with `pgx/v5/stdlib`. Embedded goose v3 migrations under
  `internal/store/migrations/` run at startup. `MemoryStore` mirrors the same
  semantics for unit tests. Both implement `store.Store`; changes to store
  behavior must keep them aligned.
- **Legacy migration:** `cmd/migrate-sqlite-to-postgres` reads an existing
  SQLite file through `internal/migrate` and imports it into an empty
  PostgreSQL database in one transaction, preserving IDs and timestamps.
- **Deployment:** The Dockerfile builds a static Go binary and runs it as a
  non-root user. Compose starts PostgreSQL 17 on a `postgres-data` volume and
  runs the app only after PostgreSQL is healthy; `/healthz` remains the app
  health check.
- **Release automation:** A PR must carry exactly one of `Patch Release`,
  `Minor Release`, or `Major Release`. The shared shell script calculates the
  next version from the latest stable `vMAJOR.MINOR.PATCH` tag (defaulting to
  `v0.0.0`). The PR workflow creates an intermediate pre-release tag and
  comments; the merge workflow creates the final annotated release tag on
  `main`. Both workflows are idempotent when re-run.
- **Testing:** Handler and store tests run against `MemoryStore`; PostgreSQL
  behavior is verified manually with Docker Compose. `make test` tests the root
  module and builds the separate `client` module.
````

- [ ] **Step 4: Verify documentation references and diff hygiene**

Run:

```bash
grep -R "SQLiteStore\|--db\|expenditure-data" README.md docs/architecture.md AGENTS.md cmd internal compose.yaml Dockerfile Makefile || true
git diff --check
```

Expected: no stale runtime references remain; any legacy references are clearly
about the one-time migration.

- [ ] **Step 5: Commit**

```bash
git add README.md docs/architecture.md AGENTS.md
git commit -m "docs: update architecture for postgres migration"
```

---

### Task 9: Verify PostgreSQL and Migration End-to-End with Docker Compose

**Files:**
- No source changes; verification only.

- [ ] **Step 1: Run a clean Compose startup and API smoke test**

Run:

```bash
export PATH="$HOME/.docker/bin:$PATH"
docker compose down -v
make compose-up
curl -fsS http://localhost:8080/healthz
CATEGORY_ID="$(
  curl -fsS -X POST http://localhost:8080/v1/categories \
    -H 'Content-Type: application/json' \
    -d '{"name":"Food"}' | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])'
)"
curl -fsS -X POST http://localhost:8080/v1/expenses \
  -H 'Content-Type: application/json' \
  -d "{\"amount_minor\":1250,\"currency\":\"INR\",\"category_id\":\"${CATEGORY_ID}\",\"spent_on\":\"2026-12-20\",\"description\":\"lunch\"}"
curl -fsS http://localhost:8080/v1/categories
curl -fsS http://localhost:8080/v1/expenses
```

Expected: `/healthz` returns `{"status":"ok"}`, the category and expense are
created, and both list responses show the new records.

- [ ] **Step 2: Reset to an empty PostgreSQL database and create a populated SQLite fixture**

Run:

```bash
docker compose down -v
docker compose up -d --wait postgres
rm -f /tmp/expenditure-legacy.db
sqlite3 /tmp/expenditure-legacy.db <<'SQL'
CREATE TABLE categories (
    id TEXT PRIMARY KEY NOT NULL,
    name TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX categories_name_unique ON categories (lower(name));
CREATE TABLE expenses (
    id TEXT PRIMARY KEY NOT NULL,
    amount_minor INTEGER NOT NULL CHECK (amount_minor > 0),
    currency TEXT NOT NULL,
    category_id TEXT NOT NULL REFERENCES categories (id) ON DELETE RESTRICT,
    spent_on TEXT NOT NULL,
    description TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
INSERT INTO categories (id, name, created_at, updated_at)
VALUES ('01900000-0000-7000-8000-000000000001', 'Food',
        '2026-12-20T10:00:00Z', '2026-12-20T10:00:00Z');
INSERT INTO expenses (id, amount_minor, currency, category_id, spent_on, description, created_at, updated_at)
VALUES ('01900000-0000-7000-8000-000000000011', 1250, 'INR',
        '01900000-0000-7000-8000-000000000001', '2026-12-20', 'lunch',
        '2026-12-20T10:00:00Z', '2026-12-20T10:00:00Z');
SQL
```

Expected: PostgreSQL is healthy on a fresh volume and the fixture exists.

- [ ] **Step 3: Run the migration command and verify imported data**

Run:

```bash
POSTGRES_HOST=127.0.0.1 \
POSTGRES_PORT=5432 \
POSTGRES_USER=expenditure \
POSTGRES_PASSWORD=expenditure \
POSTGRES_DB=expenditure_tracker \
POSTGRES_SSLMODE=disable \
make migrate-sqlite-to-postgres SQLITE_DB=/tmp/expenditure-legacy.db

make compose-up
curl -fsS http://localhost:8080/v1/categories
curl -fsS http://localhost:8080/v1/expenses
```

Expected: migration command prints
`migrated categories=1 expenses=1 from /tmp/expenditure-legacy.db`; API
responses include the `Food` category and the `1250 INR` expense with IDs,
description, and timestamps preserved.

- [ ] **Step 4: Verify rerun safety**

Run the same migration command again:

```bash
if POSTGRES_HOST=127.0.0.1 \
  POSTGRES_PORT=5432 \
  POSTGRES_USER=expenditure \
  POSTGRES_PASSWORD=expenditure \
  POSTGRES_DB=expenditure_tracker \
  POSTGRES_SSLMODE=disable \
  make migrate-sqlite-to-postgres SQLITE_DB=/tmp/expenditure-legacy.db; then
  echo "expected migration rerun to fail" >&2
  exit 1
fi
curl -fsS http://localhost:8080/v1/categories
curl -fsS http://localhost:8080/v1/expenses
```

Expected: command exits non-zero with a message that the PostgreSQL target is
not empty; list responses still contain exactly one category and one expense.

- [ ] **Step 5: Clean up and run final checks**

Run:

```bash
make compose-down
docker compose down -v
rm -f /tmp/expenditure-legacy.db
make test
make vet
git status --short
```

Expected: all tests and vet pass; Compose containers and test volume are
removed; only intended source/doc changes remain uncommitted unless commits were
approved.

---

## Plan Self-Review

- Spec coverage: config (`Task 1`), PostgreSQL 17 schema/migrations/store
  (`Tasks 2–4`), server wiring and SQLite removal (`Task 5`), one-time migration
  command (`Task 6`), Compose/Dockerfile/Makefile (`Task 7`), documentation and
  architecture updates (`Task 8`), and end-to-end Compose migration verification
  (`Task 9`).
- Placeholder scan: no TBD/TODO steps; each code change includes complete code
  and exact commands.
- Type consistency: `PostgresConfig.DSN`, `OpenPostgres`, `OpenPostgresDB`,
  `PostgresStore`, `SourceData`, `ReadSQLite`, and `Import` are defined in the
  tasks before later tasks reference them.
