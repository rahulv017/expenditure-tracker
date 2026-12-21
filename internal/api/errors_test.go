package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
)

func TestWriteProblemRFC9457(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeProblem(recorder, validationProblem("/v1/expenses", "one or more fields are invalid",
		[]gen.FieldError{{Field: "amount_minor", Message: "must be greater than 0"}}))

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
	if contentType := recorder.Header().Get("Content-Type"); contentType != "application/problem+json" {
		t.Fatalf("Content-Type = %q, want application/problem+json", contentType)
	}
	var problem gen.Problem
	if err := json.Unmarshal(recorder.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if problem.Type != problemBaseURL+"validation-error" {
		t.Fatalf("type = %q", problem.Type)
	}
	if problem.Title != "Validation failed" || problem.Status != 400 {
		t.Fatalf("title/status = %q/%d", problem.Title, problem.Status)
	}
	if problem.Detail == nil || *problem.Detail != "one or more fields are invalid" {
		t.Fatalf("detail = %v", problem.Detail)
	}
	if problem.Instance == nil || *problem.Instance != "/v1/expenses" {
		t.Fatalf("instance = %v", problem.Instance)
	}
	if problem.Errors == nil || len(*problem.Errors) != 1 || (*problem.Errors)[0].Field != "amount_minor" {
		t.Fatalf("errors = %+v", problem.Errors)
	}
}

func TestProblemConstructors(t *testing.T) {
	notFound := notFoundProblem("/v1/expenses/1", "expense not found").Problem
	if notFound.Status != 404 || notFound.Type != problemBaseURL+"not-found" || notFound.Title != "Not found" || notFound.Errors != nil {
		t.Fatalf("notFound = %+v", notFound)
	}
	conflict := conflictProblem("/v1/categories/1", "category has expenses", nil).Problem
	if conflict.Status != 409 || conflict.Type != problemBaseURL+"conflict" || conflict.Title != "Conflict" {
		t.Fatalf("conflict = %+v", conflict)
	}
	internal := internalProblem("/v1/expenses").Problem
	if internal.Status != 500 || internal.Type != problemBaseURL+"internal" || internal.Title != "Internal server error" {
		t.Fatalf("internal = %+v", internal)
	}
	if internal.Detail == nil || *internal.Detail != "an unexpected error occurred" {
		t.Fatalf("internal detail = %v", internal.Detail)
	}
}
