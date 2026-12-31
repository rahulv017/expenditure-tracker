package migrate

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"

	"github.com/rahulv017/expenditure-tracker/internal/store"
)

var sqliteSidecarSuffixes = []string{"-wal", "-shm", "-journal"}

type SourceData struct {
	Categories []store.Category
	Expenses   []store.Expense
}

func ReadSQLite(ctx context.Context, path string) (SourceData, error) {
	info, err := os.Stat(path)
	if err != nil {
		return SourceData{}, fmt.Errorf("stat sqlite source %q: %w", path, err)
	}
	if info.IsDir() {
		return SourceData{}, fmt.Errorf("sqlite source %q is a directory", path)
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return SourceData{}, fmt.Errorf("resolve sqlite source %q: %w", path, err)
	}

	// Snapshot the source database and its sidecars into a writable temporary
	// directory so SQLite can perform WAL recovery without modifying the source.
	snapshotPath, cleanup, err := snapshotSQLite(absPath)
	if err != nil {
		return SourceData{}, err
	}
	defer cleanup()

	sourceURI := (&url.URL{
		Scheme:   "file",
		Path:     snapshotPath,
		RawQuery: "mode=rw",
	}).String()

	db, err := sql.Open("sqlite", sourceURI)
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

func snapshotSQLite(path string) (string, func(), error) {
	snapshotDir, err := os.MkdirTemp("", "expenditure-sqlite-*")
	if err != nil {
		return "", nil, fmt.Errorf("create sqlite snapshot directory: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(snapshotDir) }

	snapshotPath := filepath.Join(snapshotDir, filepath.Base(path))
	if err := copySQLiteFile(path, snapshotPath); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("copy sqlite source %q: %w", path, err)
	}
	for _, suffix := range sqliteSidecarSuffixes {
		sidecarPath := path + suffix
		if _, err := os.Stat(sidecarPath); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			cleanup()
			return "", nil, fmt.Errorf("stat sqlite sidecar %q: %w", sidecarPath, err)
		}
		if err := copySQLiteFile(sidecarPath, snapshotPath+suffix); err != nil {
			cleanup()
			return "", nil, fmt.Errorf("copy sqlite sidecar %q: %w", sidecarPath, err)
		}
	}
	return snapshotPath, cleanup, nil
}

func copySQLiteFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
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
