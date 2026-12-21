package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

const (
	idFood     = "01900000-0000-7000-8000-000000000001"
	idTravel   = "01900000-0000-7000-8000-000000000002"
	idExpense1 = "01900000-0000-7000-8000-000000000011"
	idExpense2 = "01900000-0000-7000-8000-000000000012"
	idExpense3 = "01900000-0000-7000-8000-000000000013"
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
