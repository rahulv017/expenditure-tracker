package api

import (
	"encoding/json"
	"net/http"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
)

const problemBaseURL = "https://expenditure-tracker/problems/"

type problemResponse struct {
	Problem gen.Problem
}

func newProblem(status int, slug, title, detail, instance string, fieldErrors []gen.FieldError) problemResponse {
	problem := gen.Problem{
		Type:     problemBaseURL + slug,
		Title:    title,
		Status:   status,
		Detail:   &detail,
		Instance: &instance,
	}
	if len(fieldErrors) > 0 {
		problem.Errors = &fieldErrors
	}
	return problemResponse{Problem: problem}
}

func validationProblem(instance, detail string, fieldErrors []gen.FieldError) problemResponse {
	return newProblem(http.StatusBadRequest, "validation-error", "Validation failed", detail, instance, fieldErrors)
}

func notFoundProblem(instance, detail string) problemResponse {
	return newProblem(http.StatusNotFound, "not-found", "Not found", detail, instance, nil)
}

func methodNotAllowedProblem(instance string) problemResponse {
	return newProblem(http.StatusMethodNotAllowed, "method-not-allowed", "Method not allowed", "method not allowed", instance, nil)
}

func conflictProblem(instance, detail string, fieldErrors []gen.FieldError) problemResponse {
	return newProblem(http.StatusConflict, "conflict", "Conflict", detail, instance, fieldErrors)
}

func internalProblem(instance string) problemResponse {
	return newProblem(http.StatusInternalServerError, "internal", "Internal server error", "an unexpected error occurred", instance, nil)
}

func writeProblem(w http.ResponseWriter, response problemResponse) {
	body, err := json.Marshal(response.Problem)
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(response.Problem.Status)
	_, _ = w.Write(body)
}

func (p problemResponse) VisitListCategoriesResponse(w http.ResponseWriter) error {
	writeProblem(w, p)
	return nil
}

func (p problemResponse) VisitCreateCategoryResponse(w http.ResponseWriter) error {
	writeProblem(w, p)
	return nil
}

func (p problemResponse) VisitGetCategoryResponse(w http.ResponseWriter) error {
	writeProblem(w, p)
	return nil
}

func (p problemResponse) VisitUpdateCategoryResponse(w http.ResponseWriter) error {
	writeProblem(w, p)
	return nil
}

func (p problemResponse) VisitDeleteCategoryResponse(w http.ResponseWriter) error {
	writeProblem(w, p)
	return nil
}

func (p problemResponse) VisitListExpensesResponse(w http.ResponseWriter) error {
	writeProblem(w, p)
	return nil
}

func (p problemResponse) VisitCreateExpenseResponse(w http.ResponseWriter) error {
	writeProblem(w, p)
	return nil
}

func (p problemResponse) VisitGetExpenseResponse(w http.ResponseWriter) error {
	writeProblem(w, p)
	return nil
}

func (p problemResponse) VisitUpdateExpenseResponse(w http.ResponseWriter) error {
	writeProblem(w, p)
	return nil
}

func (p problemResponse) VisitDeleteExpenseResponse(w http.ResponseWriter) error {
	writeProblem(w, p)
	return nil
}

var (
	_ gen.ListCategoriesResponseObject = problemResponse{}
	_ gen.CreateCategoryResponseObject = problemResponse{}
	_ gen.GetCategoryResponseObject    = problemResponse{}
	_ gen.UpdateCategoryResponseObject = problemResponse{}
	_ gen.DeleteCategoryResponseObject = problemResponse{}
	_ gen.ListExpensesResponseObject   = problemResponse{}
	_ gen.CreateExpenseResponseObject  = problemResponse{}
	_ gen.GetExpenseResponseObject     = problemResponse{}
	_ gen.UpdateExpenseResponseObject  = problemResponse{}
	_ gen.DeleteExpenseResponseObject  = problemResponse{}
)
