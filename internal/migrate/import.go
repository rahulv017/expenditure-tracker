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

	if _, err := tx.ExecContext(ctx, `LOCK TABLE categories, expenses IN EXCLUSIVE MODE`); err != nil {
		return fmt.Errorf("lock postgres tables: %w", err)
	}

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
