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
