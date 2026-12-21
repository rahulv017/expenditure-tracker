package api

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
	"github.com/rahulv017/expenditure-tracker/internal/store"
)

func TestHealthHandler(t *testing.T) {
	handlers, _ := newTestHandlers(t)
	response, err := handlers.GetHealthz(context.Background(), gen.GetHealthzRequestObject{})
	if err != nil {
		t.Fatalf("GetHealthz: %v", err)
	}
	health, ok := response.(gen.GetHealthz200JSONResponse)
	if !ok {
		t.Fatalf("GetHealthz returned %T", response)
	}
	if health.Status != "ok" {
		t.Fatalf("status = %q, want ok", health.Status)
	}
}

func TestCategoryHandlersCRUD(t *testing.T) {
	handlers, _ := newTestHandlers(t)
	ctx := context.Background()

	response, err := handlers.CreateCategory(ctx, gen.CreateCategoryRequestObject{
		Body: &gen.CategoryInput{Name: "Food"},
	})
	if err != nil {
		t.Fatalf("CreateCategory: %v", err)
	}
	createdResponse, ok := response.(gen.CreateCategory201JSONResponse)
	if !ok {
		t.Fatalf("CreateCategory returned %T", response)
	}
	created := createdResponse.Body
	if created.Name != "Food" || created.Id == uuid.Nil {
		t.Fatalf("created category = %+v", created)
	}
	wantLocation := "/v1/categories/" + created.Id.String()
	if createdResponse.Headers.Location == nil || *createdResponse.Headers.Location != wantLocation {
		t.Fatalf("Location = %v, want %s", createdResponse.Headers.Location, wantLocation)
	}
	if created.CreatedAt.IsZero() || created.UpdatedAt.IsZero() {
		t.Fatalf("timestamps not set: %+v", created)
	}

	duplicateResponse, err := handlers.CreateCategory(ctx, gen.CreateCategoryRequestObject{
		Body: &gen.CategoryInput{Name: "food"},
	})
	if err != nil {
		t.Fatalf("CreateCategory duplicate: %v", err)
	}
	requireProblem(t, duplicateResponse, http.StatusConflict, "name")

	invalidResponse, err := handlers.CreateCategory(ctx, gen.CreateCategoryRequestObject{
		Body: &gen.CategoryInput{Name: ""},
	})
	if err != nil {
		t.Fatalf("CreateCategory invalid: %v", err)
	}
	requireProblem(t, invalidResponse, http.StatusBadRequest, "name")

	getResponse, err := handlers.GetCategory(ctx, gen.GetCategoryRequestObject{Id: created.Id})
	if err != nil {
		t.Fatalf("GetCategory: %v", err)
	}
	got, ok := getResponse.(gen.GetCategory200JSONResponse)
	if !ok {
		t.Fatalf("GetCategory returned %T", getResponse)
	}
	if got.Name != "Food" || got.Id != created.Id {
		t.Fatalf("GetCategory = %+v", got)
	}

	updateResponse, err := handlers.UpdateCategory(ctx, gen.UpdateCategoryRequestObject{
		Id: created.Id, Body: &gen.CategoryInput{Name: "Groceries"},
	})
	if err != nil {
		t.Fatalf("UpdateCategory: %v", err)
	}
	updated, ok := updateResponse.(gen.UpdateCategory200JSONResponse)
	if !ok {
		t.Fatalf("UpdateCategory returned %T", updateResponse)
	}
	if updated.Name != "Groceries" || !updated.CreatedAt.Equal(created.CreatedAt) {
		t.Fatalf("UpdateCategory = %+v, want Groceries with preserved CreatedAt", updated)
	}

	invalidUpdate, err := handlers.UpdateCategory(ctx, gen.UpdateCategoryRequestObject{
		Id: created.Id, Body: &gen.CategoryInput{Name: ""},
	})
	if err != nil {
		t.Fatalf("UpdateCategory invalid: %v", err)
	}
	requireProblem(t, invalidUpdate, http.StatusBadRequest, "name")

	missingGet, err := handlers.GetCategory(ctx, gen.GetCategoryRequestObject{Id: uuid.New()})
	if err != nil {
		t.Fatalf("GetCategory missing: %v", err)
	}
	requireProblem(t, missingGet, http.StatusNotFound, "")

	missingUpdate, err := handlers.UpdateCategory(ctx, gen.UpdateCategoryRequestObject{
		Id: uuid.New(), Body: &gen.CategoryInput{Name: "Missing"},
	})
	if err != nil {
		t.Fatalf("UpdateCategory missing: %v", err)
	}
	requireProblem(t, missingUpdate, http.StatusNotFound, "")

	deleteResponse, err := handlers.DeleteCategory(ctx, gen.DeleteCategoryRequestObject{Id: created.Id})
	if err != nil {
		t.Fatalf("DeleteCategory: %v", err)
	}
	if _, ok := deleteResponse.(gen.DeleteCategory204Response); !ok {
		t.Fatalf("DeleteCategory returned %T", deleteResponse)
	}

	getAfterDelete, err := handlers.GetCategory(ctx, gen.GetCategoryRequestObject{Id: created.Id})
	if err != nil {
		t.Fatalf("GetCategory after delete: %v", err)
	}
	requireProblem(t, getAfterDelete, http.StatusNotFound, "")

	deleteAgain, err := handlers.DeleteCategory(ctx, gen.DeleteCategoryRequestObject{Id: created.Id})
	if err != nil {
		t.Fatalf("DeleteCategory again: %v", err)
	}
	requireProblem(t, deleteAgain, http.StatusNotFound, "")
}

func TestListCategoriesHandler(t *testing.T) {
	handlers, _ := newTestHandlers(t)
	ctx := context.Background()
	for _, name := range []string{"Food", "Bills", "Transport"} {
		createCategoryViaHandler(t, handlers, name)
	}

	response, err := handlers.ListCategories(ctx, gen.ListCategoriesRequestObject{})
	if err != nil {
		t.Fatalf("ListCategories: %v", err)
	}
	list, ok := response.(gen.ListCategories200JSONResponse)
	if !ok {
		t.Fatalf("ListCategories returned %T", response)
	}
	if list.Total != 3 || list.Limit != 50 || list.Offset != 0 || len(list.Items) != 3 {
		t.Fatalf("ListCategories = %+v", list)
	}
	wantNames := []string{"Bills", "Food", "Transport"}
	for i, want := range wantNames {
		if list.Items[i].Name != want {
			t.Fatalf("items[%d] = %q, want %q", i, list.Items[i].Name, want)
		}
	}

	pageResponse, err := handlers.ListCategories(ctx, gen.ListCategoriesRequestObject{
		Params: gen.ListCategoriesParams{Limit: intPtr(1), Offset: intPtr(1)},
	})
	if err != nil {
		t.Fatalf("ListCategories page: %v", err)
	}
	page, ok := pageResponse.(gen.ListCategories200JSONResponse)
	if !ok {
		t.Fatalf("ListCategories page returned %T", pageResponse)
	}
	if page.Total != 3 || page.Limit != 1 || page.Offset != 1 || len(page.Items) != 1 || page.Items[0].Name != "Food" {
		t.Fatalf("ListCategories page = %+v", page)
	}

	badLimit, err := handlers.ListCategories(ctx, gen.ListCategoriesRequestObject{
		Params: gen.ListCategoriesParams{Limit: intPtr(0)},
	})
	if err != nil {
		t.Fatalf("ListCategories bad limit: %v", err)
	}
	requireProblem(t, badLimit, http.StatusBadRequest, "limit")

	badOffset, err := handlers.ListCategories(ctx, gen.ListCategoriesRequestObject{
		Params: gen.ListCategoriesParams{Offset: intPtr(-1)},
	})
	if err != nil {
		t.Fatalf("ListCategories bad offset: %v", err)
	}
	requireProblem(t, badOffset, http.StatusBadRequest, "offset")
}

func TestDeleteCategoryConflict(t *testing.T) {
	handlers, memoryStore := newTestHandlers(t)
	ctx := context.Background()
	category := createCategoryViaHandler(t, handlers, "Food")
	now := time.Date(2026, time.December, 20, 10, 0, 0, 0, time.UTC)
	expense := store.Expense{
		ID:          mustTestUUID(t, "01900000-0000-7000-8000-000000000011"),
		AmountMinor: 1000, Currency: "INR", CategoryID: category.Id,
		SpentOn: now, CreatedAt: now, UpdatedAt: now,
	}
	if _, err := memoryStore.CreateExpense(ctx, expense); err != nil {
		t.Fatalf("seed expense: %v", err)
	}

	response, err := handlers.DeleteCategory(ctx, gen.DeleteCategoryRequestObject{Id: category.Id})
	if err != nil {
		t.Fatalf("DeleteCategory: %v", err)
	}
	problem := requireProblem(t, response, http.StatusConflict, "")
	if problem.Detail == nil || *problem.Detail != "category has expenses" {
		t.Fatalf("detail = %v, want category has expenses", problem.Detail)
	}
}
