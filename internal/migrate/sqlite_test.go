package migrate

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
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

func TestReadSQLiteWALModeReadOnlySource(t *testing.T) {
	ctx := context.Background()
	sourcePath := filepath.Join(t.TempDir(), "expenditure.db")
	db, err := sql.Open("sqlite", sourcePath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	var journalMode string
	if err := db.QueryRow(`PRAGMA journal_mode=WAL`).Scan(&journalMode); err != nil {
		t.Fatalf("enable WAL: %v", err)
	}
	if !strings.EqualFold(journalMode, "wal") {
		t.Fatalf("journal_mode = %q, want wal", journalMode)
	}
	if _, err := db.Exec(`PRAGMA wal_autocheckpoint=0`); err != nil {
		t.Fatalf("disable autocheckpoint: %v", err)
	}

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
	walInfo, err := os.Stat(sourcePath + "-wal")
	if err != nil {
		t.Fatalf("stat WAL: %v", err)
	}
	if walInfo.Size() == 0 {
		t.Fatal("WAL file is empty before snapshot")
	}

	// Freeze the uncheckpointed WAL database into a read-only directory without
	// -shm so SQLite must recover WAL in a writable copy, mimicking a read-only
	// Compose bind mount.
	fixtureDir := t.TempDir()
	fixturePath := filepath.Join(fixtureDir, "expenditure.db")
	copySQLiteFileForTest(t, sourcePath, fixturePath)
	for _, suffix := range []string{"-wal", "-journal"} {
		if _, err := os.Stat(sourcePath + suffix); err == nil {
			copySQLiteFileForTest(t, sourcePath+suffix, fixturePath+suffix)
		}
	}
	entries, err := os.ReadDir(fixtureDir)
	if err != nil {
		t.Fatalf("read fixture dir: %v", err)
	}
	for _, entry := range entries {
		if err := os.Chmod(filepath.Join(fixtureDir, entry.Name()), 0o444); err != nil {
			t.Fatalf("chmod fixture file: %v", err)
		}
	}
	if err := os.Chmod(fixtureDir, 0o555); err != nil {
		t.Fatalf("chmod fixture dir: %v", err)
	}
	t.Cleanup(func() {
		entries, err := os.ReadDir(fixtureDir)
		if err != nil {
			return
		}
		for _, entry := range entries {
			_ = os.Chmod(filepath.Join(fixtureDir, entry.Name()), 0o644)
		}
		_ = os.Chmod(fixtureDir, 0o755)
	})

	before := readFixtureFilesForTest(t, fixtureDir)
	data, err := ReadSQLite(ctx, fixturePath)
	if err != nil {
		t.Fatalf("ReadSQLite: %v", err)
	}
	if len(data.Categories) != 1 || data.Categories[0].Name != "Food" {
		t.Fatalf("categories = %+v, want Food", data.Categories)
	}
	if len(data.Expenses) != 1 || data.Expenses[0].AmountMinor != 1250 {
		t.Fatalf("expenses = %+v, want one 1250 expense", data.Expenses)
	}
	after := readFixtureFilesForTest(t, fixtureDir)
	if len(after) != len(before) {
		t.Fatalf("fixture files = %d, want %d unchanged", len(after), len(before))
	}
	for name, want := range before {
		got, ok := after[name]
		if !ok {
			t.Fatalf("fixture file %q disappeared", name)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("fixture file %q was modified", name)
		}
	}
}

func copySQLiteFileForTest(t *testing.T, src, dst string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read %q: %v", src, err)
	}
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		t.Fatalf("write %q: %v", dst, err)
	}
}

func readFixtureFilesForTest(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read fixture dir: %v", err)
	}
	files := make(map[string][]byte, len(entries))
	for _, entry := range entries {
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatalf("read fixture file %q: %v", entry.Name(), err)
		}
		files[entry.Name()] = data
	}
	return files
}

func TestReadSQLiteMissingPathDoesNotCreateFile(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "missing.db")

	_, err := ReadSQLite(ctx, path)
	if err == nil {
		t.Fatal("ReadSQLite() error = nil, want error for missing source")
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Fatalf("os.Stat(%q) error = %v, want file to remain absent", path, statErr)
	}
}

func TestReadSQLiteRejectsDirectory(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	_, err := ReadSQLite(ctx, dir)
	if err == nil {
		t.Fatal("ReadSQLite() error = nil, want error for directory source")
	}
}

func TestReadSQLiteNullableDescription(t *testing.T) {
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
		 VALUES ('01900000-0000-7000-8000-000000000012', 500, 'INR',
		         '01900000-0000-7000-8000-000000000001', '2026-12-21', NULL,
		         '2026-12-21T09:30:00Z', '2026-12-21T09:30:00Z')`,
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
	if len(data.Expenses) != 1 {
		t.Fatalf("expenses = %d, want 1", len(data.Expenses))
	}
	if data.Expenses[0].Description != nil {
		t.Fatalf("expense description = %q, want nil", *data.Expenses[0].Description)
	}
}
