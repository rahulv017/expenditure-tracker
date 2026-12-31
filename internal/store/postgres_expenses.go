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
