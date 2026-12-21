package store

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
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

func buildSQLiteDSN(path string) (string, error) {
	var base string
	if path == ":memory:" {
		base = "file::memory:"
	} else {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return "", fmt.Errorf("resolve sqlite path: %w", err)
		}
		base = (&url.URL{Scheme: "file", Path: absolute}).String()
	}
	query := url.Values{}
	query.Add("_pragma", "foreign_keys(1)")
	query.Add("_pragma", "busy_timeout(5000)")
	query.Add("_pragma", "journal_mode(WAL)")
	return base + "?" + query.Encode(), nil
}

func OpenSQLite(path string) (*SQLiteStore, error) {
	dsn, err := buildSQLiteDSN(path)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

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

func isSQLiteForeignKeyViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "FOREIGN KEY constraint failed")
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
		if isSQLiteForeignKeyViolation(err) {
			return Expense{}, ErrNotFound
		}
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
		if isSQLiteForeignKeyViolation(err) {
			return Expense{}, ErrNotFound
		}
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
