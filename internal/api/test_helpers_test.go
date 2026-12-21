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
