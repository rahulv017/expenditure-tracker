package api

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
)

func TestValidateCategoryInput(t *testing.T) {
	cases := []struct {
		name      string
		input     *gen.CategoryInput
		wantField string
	}{
		{name: "nil body", input: nil, wantField: "body"},
		{name: "empty name", input: &gen.CategoryInput{Name: ""}, wantField: "name"},
		{name: "valid name", input: &gen.CategoryInput{Name: "Food"}},
		{name: "80 runes valid", input: &gen.CategoryInput{Name: strings.Repeat("é", 80)}},
		{name: "81 runes invalid", input: &gen.CategoryInput{Name: strings.Repeat("a", 81)}, wantField: "name"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := validateCategoryInput(tc.input)
			if tc.wantField == "" {
				if len(errs) != 0 {
					t.Fatalf("unexpected errors: %+v", errs)
				}
				return
			}
			assertFieldError(t, errs, tc.wantField)
		})
	}
}

func TestValidateExpenseInput(t *testing.T) {
	valid := func() *gen.ExpenseInput {
		description := "lunch"
		return &gen.ExpenseInput{
			AmountMinor: 1250,
			Currency:    "INR",
			CategoryId:  uuid.New(),
			SpentOn:     openapi_types.Date{Time: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)},
			Description: &description,
		}
	}
	cases := []struct {
		name      string
		mutate    func(*gen.ExpenseInput)
		wantField string
	}{
		{name: "valid", mutate: func(*gen.ExpenseInput) {}},
		{name: "zero amount", mutate: func(in *gen.ExpenseInput) { in.AmountMinor = 0 }, wantField: "amount_minor"},
		{name: "negative amount", mutate: func(in *gen.ExpenseInput) { in.AmountMinor = -1 }, wantField: "amount_minor"},
		{name: "lowercase currency", mutate: func(in *gen.ExpenseInput) { in.Currency = "inr" }, wantField: "currency"},
		{name: "short currency", mutate: func(in *gen.ExpenseInput) { in.Currency = "IN" }, wantField: "currency"},
		{name: "nil category", mutate: func(in *gen.ExpenseInput) { in.CategoryId = uuid.Nil }, wantField: "category_id"},
		{name: "zero spent_on", mutate: func(in *gen.ExpenseInput) { in.SpentOn = openapi_types.Date{} }, wantField: "spent_on"},
		{name: "description too long", mutate: func(in *gen.ExpenseInput) {
			long := strings.Repeat("a", 501)
			in.Description = &long
		}, wantField: "description"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := valid()
			tc.mutate(input)
			errs := validateExpenseInput(input)
			if tc.wantField == "" {
				if len(errs) != 0 {
					t.Fatalf("unexpected errors: %+v", errs)
				}
				return
			}
			assertFieldError(t, errs, tc.wantField)
		})
	}
}

func TestPagination(t *testing.T) {
	intPtr := func(v int) *int { return &v }
	cases := []struct {
		name       string
		limit      *int
		offset     *int
		wantLimit  int
		wantOffset int
		wantFields []string
	}{
		{name: "defaults", wantLimit: 50, wantOffset: 0},
		{name: "bounds valid", limit: intPtr(200), offset: intPtr(1), wantLimit: 200, wantOffset: 1},
		{name: "limit low", limit: intPtr(0), wantLimit: 0, wantOffset: 0, wantFields: []string{"limit"}},
		{name: "limit high", limit: intPtr(201), wantLimit: 201, wantOffset: 0, wantFields: []string{"limit"}},
		{name: "offset negative", offset: intPtr(-1), wantLimit: 50, wantOffset: -1, wantFields: []string{"offset"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			limit, offset, errs := pagination(tc.limit, tc.offset)
			if limit != tc.wantLimit || offset != tc.wantOffset {
				t.Fatalf("got limit=%d offset=%d, want %d/%d", limit, offset, tc.wantLimit, tc.wantOffset)
			}
			if len(tc.wantFields) == 0 {
				if len(errs) != 0 {
					t.Fatalf("unexpected errors: %+v", errs)
				}
				return
			}
			for _, field := range tc.wantFields {
				assertFieldError(t, errs, field)
			}
		})
	}
}

func assertFieldError(t *testing.T, errs []gen.FieldError, field string) {
	t.Helper()
	for _, fieldErr := range errs {
		if fieldErr.Field == field && fieldErr.Message != "" {
			return
		}
	}
	t.Fatalf("no error for field %q in %+v", field, errs)
}
