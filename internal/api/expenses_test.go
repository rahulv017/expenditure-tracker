package api

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
	"github.com/rahulv017/expenditure-tracker/internal/store"
)

func descriptionPtr(value string) *string { return &value }

func testDate(year int, month time.Month, day int) openapi_types.Date {
	return openapi_types.Date{Time: time.Date(year, month, day, 0, 0, 0, 0, time.UTC)}
}

func TestCreateExpenseHandler(t *testing.T) {
	handlers, _ := newTestHandlers(t)
	ctx := context.Background()
	category := createCategoryViaHandler(t, handlers, "Food")

	description := "lunch"
	response, err := handlers.CreateExpense(ctx, gen.CreateExpenseRequestObject{
		Body: &gen.ExpenseInput{
			AmountMinor: 1250,
			Currency:    "INR",
			CategoryId:  category.Id,
			SpentOn:     testDate(2026, time.December, 15),
			Description: &description,
		},
	})
	if err != nil {
		t.Fatalf("CreateExpense: %v", err)
	}
	createdResponse, ok := response.(gen.CreateExpense201JSONResponse)
	if !ok {
		t.Fatalf("CreateExpense returned %T", response)
	}
	created := createdResponse.Body
	if created.Id == uuid.Nil || created.AmountMinor != 1250 || created.Currency != "INR" ||
		created.CategoryId != category.Id || created.SpentOn.String() != "2026-12-15" ||
		created.Description == nil || *created.Description != "lunch" {
		t.Fatalf("created expense = %+v", created)
	}
	wantLocation := "/v1/expenses/" + created.Id.String()
	if createdResponse.Headers.Location == nil || *createdResponse.Headers.Location != wantLocation {
		t.Fatalf("Location = %v, want %s", createdResponse.Headers.Location, wantLocation)
	}

	withoutDescription, err := handlers.CreateExpense(ctx, gen.CreateExpenseRequestObject{
		Body: &gen.ExpenseInput{
			AmountMinor: 500,
			Currency:    "INR",
			CategoryId:  category.Id,
			SpentOn:     testDate(2026, time.December, 16),
		},
	})
	if err != nil {
		t.Fatalf("CreateExpense without description: %v", err)
	}
	noDesc, ok := withoutDescription.(gen.CreateExpense201JSONResponse)
	if !ok {
		t.Fatalf("CreateExpense without description returned %T", withoutDescription)
	}
	if noDesc.Body.Description != nil {
		t.Fatalf("description = %v, want nil", noDesc.Body.Description)
	}

	cases := []struct {
		name      string
		body      *gen.ExpenseInput
		wantField string
	}{
		{
			name:      "zero amount",
			body:      &gen.ExpenseInput{AmountMinor: 0, Currency: "INR", CategoryId: category.Id, SpentOn: testDate(2026, time.December, 15)},
			wantField: "amount_minor",
		},
		{
			name:      "bad currency",
			body:      &gen.ExpenseInput{AmountMinor: 100, Currency: "inr", CategoryId: category.Id, SpentOn: testDate(2026, time.December, 15)},
			wantField: "currency",
		},
		{
			name:      "missing category",
			body:      &gen.ExpenseInput{AmountMinor: 100, Currency: "INR", CategoryId: uuid.Nil, SpentOn: testDate(2026, time.December, 15)},
			wantField: "category_id",
		},
		{
			name:      "missing spent_on",
			body:      &gen.ExpenseInput{AmountMinor: 100, Currency: "INR", CategoryId: category.Id},
			wantField: "spent_on",
		},
		{
			name:      "unknown category",
			body:      &gen.ExpenseInput{AmountMinor: 100, Currency: "INR", CategoryId: uuid.New(), SpentOn: testDate(2026, time.December, 15)},
			wantField: "category_id",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			invalidResponse, err := handlers.CreateExpense(ctx, gen.CreateExpenseRequestObject{Body: tc.body})
			if err != nil {
				t.Fatalf("CreateExpense invalid: %v", err)
			}
			requireProblem(t, invalidResponse, http.StatusBadRequest, tc.wantField)
		})
	}
}

func TestGetUpdateDeleteExpenseHandler(t *testing.T) {
	handlers, _ := newTestHandlers(t)
	ctx := context.Background()
	food := createCategoryViaHandler(t, handlers, "Food")
	travel := createCategoryViaHandler(t, handlers, "Travel")

	description := "lunch"
	createResponse, err := handlers.CreateExpense(ctx, gen.CreateExpenseRequestObject{
		Body: &gen.ExpenseInput{
			AmountMinor: 1250, Currency: "INR", CategoryId: food.Id,
			SpentOn: testDate(2026, time.December, 15), Description: &description,
		},
	})
	if err != nil {
		t.Fatalf("CreateExpense: %v", err)
	}
	created, ok := createResponse.(gen.CreateExpense201JSONResponse)
	if !ok {
		t.Fatalf("CreateExpense returned %T", createResponse)
	}

	getResponse, err := handlers.GetExpense(ctx, gen.GetExpenseRequestObject{Id: created.Body.Id})
	if err != nil {
		t.Fatalf("GetExpense: %v", err)
	}
	got, ok := getResponse.(gen.GetExpense200JSONResponse)
	if !ok || got.AmountMinor != 1250 {
		t.Fatalf("GetExpense = %T %+v", getResponse, got)
	}

	missingGet, err := handlers.GetExpense(ctx, gen.GetExpenseRequestObject{Id: uuid.New()})
	if err != nil {
		t.Fatalf("GetExpense missing: %v", err)
	}
	requireProblem(t, missingGet, http.StatusNotFound, "")

	invalidUpdate, err := handlers.UpdateExpense(ctx, gen.UpdateExpenseRequestObject{
		Id: created.Body.Id, Body: &gen.ExpenseInput{AmountMinor: 0, Currency: "INR", CategoryId: food.Id, SpentOn: testDate(2026, time.December, 15)},
	})
	if err != nil {
		t.Fatalf("UpdateExpense invalid: %v", err)
	}
	requireProblem(t, invalidUpdate, http.StatusBadRequest, "amount_minor")

	missingUpdate, err := handlers.UpdateExpense(ctx, gen.UpdateExpenseRequestObject{
		Id: uuid.New(), Body: &gen.ExpenseInput{AmountMinor: 100, Currency: "INR", CategoryId: food.Id, SpentOn: testDate(2026, time.December, 15)},
	})
	if err != nil {
		t.Fatalf("UpdateExpense missing: %v", err)
	}
	requireProblem(t, missingUpdate, http.StatusNotFound, "")

	unknownCategoryUpdate, err := handlers.UpdateExpense(ctx, gen.UpdateExpenseRequestObject{
		Id: created.Body.Id, Body: &gen.ExpenseInput{AmountMinor: 100, Currency: "INR", CategoryId: uuid.New(), SpentOn: testDate(2026, time.December, 15)},
	})
	if err != nil {
		t.Fatalf("UpdateExpense unknown category: %v", err)
	}
	requireProblem(t, unknownCategoryUpdate, http.StatusBadRequest, "category_id")

	updateResponse, err := handlers.UpdateExpense(ctx, gen.UpdateExpenseRequestObject{
		Id: created.Body.Id,
		Body: &gen.ExpenseInput{
			AmountMinor: 2000, Currency: "USD", CategoryId: travel.Id, SpentOn: testDate(2026, time.December, 20),
		},
	})
	if err != nil {
		t.Fatalf("UpdateExpense: %v", err)
	}
	updated, ok := updateResponse.(gen.UpdateExpense200JSONResponse)
	if !ok {
		t.Fatalf("UpdateExpense returned %T", updateResponse)
	}
	if updated.AmountMinor != 2000 || updated.Currency != "USD" || updated.CategoryId != travel.Id ||
		updated.SpentOn.String() != "2026-12-20" || updated.Description != nil ||
		!updated.CreatedAt.Equal(created.Body.CreatedAt) {
		t.Fatalf("UpdateExpense = %+v, want updated fields with preserved CreatedAt %s", updated, created.Body.CreatedAt)
	}

	deleteResponse, err := handlers.DeleteExpense(ctx, gen.DeleteExpenseRequestObject{Id: created.Body.Id})
	if err != nil {
		t.Fatalf("DeleteExpense: %v", err)
	}
	if _, ok := deleteResponse.(gen.DeleteExpense204Response); !ok {
		t.Fatalf("DeleteExpense returned %T", deleteResponse)
	}
	getAfterDelete, err := handlers.GetExpense(ctx, gen.GetExpenseRequestObject{Id: created.Body.Id})
	if err != nil {
		t.Fatalf("GetExpense after delete: %v", err)
	}
	requireProblem(t, getAfterDelete, http.StatusNotFound, "")
	deleteAgain, err := handlers.DeleteExpense(ctx, gen.DeleteExpenseRequestObject{Id: created.Body.Id})
	if err != nil {
		t.Fatalf("DeleteExpense again: %v", err)
	}
	requireProblem(t, deleteAgain, http.StatusNotFound, "")
}

func TestListExpensesHandler(t *testing.T) {
	handlers, memoryStore := newTestHandlers(t)
	ctx := context.Background()
	food := createCategoryViaHandler(t, handlers, "Food")
	travel := createCategoryViaHandler(t, handlers, "Travel")

	now := time.Date(2026, time.December, 20, 10, 0, 0, 0, time.UTC)
	seed := []store.Expense{
		{
			ID: mustTestUUID(t, "01900000-0000-7000-8000-000000000011"), AmountMinor: 100, Currency: "INR",
			CategoryID: food.Id, SpentOn: testDate(2026, time.December, 1).Time, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: mustTestUUID(t, "01900000-0000-7000-8000-000000000012"), AmountMinor: 200, Currency: "INR",
			CategoryID: travel.Id, SpentOn: testDate(2026, time.December, 15).Time, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: mustTestUUID(t, "01900000-0000-7000-8000-000000000013"), AmountMinor: 300, Currency: "INR",
			CategoryID: food.Id, SpentOn: testDate(2026, time.December, 15).Time, CreatedAt: now.Add(time.Hour), UpdatedAt: now,
		},
	}
	for _, expense := range seed {
		if _, err := memoryStore.CreateExpense(ctx, expense); err != nil {
			t.Fatalf("seed expense: %v", err)
		}
	}

	allResponse, err := handlers.ListExpenses(ctx, gen.ListExpensesRequestObject{})
	if err != nil {
		t.Fatalf("ListExpenses: %v", err)
	}
	all, ok := allResponse.(gen.ListExpenses200JSONResponse)
	if !ok {
		t.Fatalf("ListExpenses returned %T", allResponse)
	}
	if all.Total != 3 || all.Limit != 50 || all.Offset != 0 || len(all.Items) != 3 {
		t.Fatalf("ListExpenses = %+v", all)
	}
	wantOrder := []uuid.UUID{seed[2].ID, seed[1].ID, seed[0].ID}
	for i, want := range wantOrder {
		if all.Items[i].Id != want {
			t.Fatalf("items[%d] = %s, want %s", i, all.Items[i].Id, want)
		}
	}

	categoryID := food.Id
	filteredResponse, err := handlers.ListExpenses(ctx, gen.ListExpensesRequestObject{
		Params: gen.ListExpensesParams{CategoryId: &categoryID},
	})
	if err != nil {
		t.Fatalf("ListExpenses category: %v", err)
	}
	filtered, ok := filteredResponse.(gen.ListExpenses200JSONResponse)
	if !ok || filtered.Total != 2 || len(filtered.Items) != 2 ||
		filtered.Items[0].Id != seed[2].ID || filtered.Items[1].Id != seed[0].ID {
		t.Fatalf("category filter = %T %+v", filteredResponse, filtered)
	}

	from := testDate(2026, time.December, 15)
	to := from
	rangedResponse, err := handlers.ListExpenses(ctx, gen.ListExpensesRequestObject{
		Params: gen.ListExpensesParams{From: &from, To: &to},
	})
	if err != nil {
		t.Fatalf("ListExpenses range: %v", err)
	}
	ranged, ok := rangedResponse.(gen.ListExpenses200JSONResponse)
	if !ok || ranged.Total != 2 || len(ranged.Items) != 2 ||
		ranged.Items[0].Id != seed[2].ID || ranged.Items[1].Id != seed[1].ID {
		t.Fatalf("range filter = %T %+v", rangedResponse, ranged)
	}

	pageResponse, err := handlers.ListExpenses(ctx, gen.ListExpensesRequestObject{
		Params: gen.ListExpensesParams{Limit: intPtr(1), Offset: intPtr(1)},
	})
	if err != nil {
		t.Fatalf("ListExpenses page: %v", err)
	}
	page, ok := pageResponse.(gen.ListExpenses200JSONResponse)
	if !ok || page.Total != 3 || page.Limit != 1 || page.Offset != 1 || len(page.Items) != 1 || page.Items[0].Id != seed[1].ID {
		t.Fatalf("page = %T %+v", pageResponse, page)
	}

	unknown := uuid.New()
	emptyResponse, err := handlers.ListExpenses(ctx, gen.ListExpensesRequestObject{
		Params: gen.ListExpensesParams{CategoryId: &unknown},
	})
	if err != nil {
		t.Fatalf("ListExpenses empty: %v", err)
	}
	empty, ok := emptyResponse.(gen.ListExpenses200JSONResponse)
	if !ok || empty.Total != 0 || len(empty.Items) != 0 || empty.Items == nil {
		t.Fatalf("empty result = %T %+v", emptyResponse, empty)
	}

	badLimit, err := handlers.ListExpenses(ctx, gen.ListExpensesRequestObject{
		Params: gen.ListExpensesParams{Limit: intPtr(0)},
	})
	if err != nil {
		t.Fatalf("ListExpenses bad limit: %v", err)
	}
	requireProblem(t, badLimit, http.StatusBadRequest, "limit")

	badOffset, err := handlers.ListExpenses(ctx, gen.ListExpensesRequestObject{
		Params: gen.ListExpensesParams{Offset: intPtr(-1)},
	})
	if err != nil {
		t.Fatalf("ListExpenses bad offset: %v", err)
	}
	requireProblem(t, badOffset, http.StatusBadRequest, "offset")
}
