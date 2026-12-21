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
