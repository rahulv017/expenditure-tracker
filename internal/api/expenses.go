package api

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
	"github.com/rahulv017/expenditure-tracker/internal/store"
)

func toGenExpense(expense store.Expense) gen.Expense {
	return gen.Expense{
		Id:          expense.ID,
		AmountMinor: expense.AmountMinor,
		Currency:    expense.Currency,
		CategoryId:  expense.CategoryID,
		SpentOn:     openapi_types.Date{Time: expense.SpentOn.UTC()},
		Description: expense.Description,
		CreatedAt:   expense.CreatedAt.UTC(),
		UpdatedAt:   expense.UpdatedAt.UTC(),
	}
}

func dateOnly(value time.Time) time.Time {
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, time.UTC)
}

func (h *Handlers) categoryExists(ctx context.Context, id uuid.UUID) (bool, error) {
	_, err := h.store.GetCategory(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func categoryDoesNotExistProblem(instance string) problemResponse {
	return validationProblem(instance, "one or more fields are invalid", []gen.FieldError{{
		Field: "category_id", Message: "category does not exist",
	}})
}

func (h *Handlers) ListExpenses(ctx context.Context, request gen.ListExpensesRequestObject) (gen.ListExpensesResponseObject, error) {
	const instance = "/v1/expenses"
	limit, offset, errs := pagination(request.Params.Limit, request.Params.Offset)
	if len(errs) > 0 {
		return validationProblem(instance, "one or more fields are invalid", errs), nil
	}
	filter := store.ExpenseFilter{}
	if request.Params.CategoryId != nil {
		categoryID := uuid.UUID(*request.Params.CategoryId)
		filter.CategoryID = &categoryID
	}
	if request.Params.From != nil {
		from := dateOnly(request.Params.From.Time)
		filter.From = &from
	}
	if request.Params.To != nil {
		to := dateOnly(request.Params.To.Time)
		filter.To = &to
	}
	expenses, total, err := h.store.ListExpenses(ctx, filter, limit, offset)
	if err != nil {
		return nil, err
	}
	items := make([]gen.Expense, 0, len(expenses))
	for _, expense := range expenses {
		items = append(items, toGenExpense(expense))
	}
	return gen.ListExpenses200JSONResponse{
		Items:  items,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	}, nil
}

func (h *Handlers) CreateExpense(ctx context.Context, request gen.CreateExpenseRequestObject) (gen.CreateExpenseResponseObject, error) {
	const instance = "/v1/expenses"
	if errs := validateExpenseInput(request.Body); len(errs) > 0 {
		return validationProblem(instance, "one or more fields are invalid", errs), nil
	}
	exists, err := h.categoryExists(ctx, uuid.UUID(request.Body.CategoryId))
	if err != nil {
		return nil, err
	}
	if !exists {
		return categoryDoesNotExistProblem(instance), nil
	}
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Truncate(time.Second)
	expense, err := h.store.CreateExpense(ctx, store.Expense{
		ID:          id,
		AmountMinor: request.Body.AmountMinor,
		Currency:    request.Body.Currency,
		CategoryID:  uuid.UUID(request.Body.CategoryId),
		SpentOn:     dateOnly(request.Body.SpentOn.Time),
		Description: request.Body.Description,
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if errors.Is(err, store.ErrNotFound) {
		return categoryDoesNotExistProblem(instance), nil
	}
	if err != nil {
		return nil, err
	}
	location := "/v1/expenses/" + expense.ID.String()
	return gen.CreateExpense201JSONResponse{
		Body:    toGenExpense(expense),
		Headers: gen.CreateExpense201ResponseHeaders{Location: &location},
	}, nil
}

func (h *Handlers) GetExpense(ctx context.Context, request gen.GetExpenseRequestObject) (gen.GetExpenseResponseObject, error) {
	instance := "/v1/expenses/" + request.Id.String()
	expense, err := h.store.GetExpense(ctx, uuid.UUID(request.Id))
	if errors.Is(err, store.ErrNotFound) {
		return notFoundProblem(instance, "expense not found"), nil
	}
	if err != nil {
		return nil, err
	}
	return gen.GetExpense200JSONResponse(toGenExpense(expense)), nil
}

func (h *Handlers) UpdateExpense(ctx context.Context, request gen.UpdateExpenseRequestObject) (gen.UpdateExpenseResponseObject, error) {
	instance := "/v1/expenses/" + request.Id.String()
	if errs := validateExpenseInput(request.Body); len(errs) > 0 {
		return validationProblem(instance, "one or more fields are invalid", errs), nil
	}
	current, err := h.store.GetExpense(ctx, uuid.UUID(request.Id))
	if errors.Is(err, store.ErrNotFound) {
		return notFoundProblem(instance, "expense not found"), nil
	}
	if err != nil {
		return nil, err
	}
	exists, err := h.categoryExists(ctx, uuid.UUID(request.Body.CategoryId))
	if err != nil {
		return nil, err
	}
	if !exists {
		return categoryDoesNotExistProblem(instance), nil
	}
	current.AmountMinor = request.Body.AmountMinor
	current.Currency = request.Body.Currency
	current.CategoryID = uuid.UUID(request.Body.CategoryId)
	current.SpentOn = dateOnly(request.Body.SpentOn.Time)
	current.Description = request.Body.Description
	current.UpdatedAt = time.Now().UTC().Truncate(time.Second)
	updated, err := h.store.UpdateExpense(ctx, current)
	if errors.Is(err, store.ErrNotFound) {
		return notFoundProblem(instance, "expense not found"), nil
	}
	if err != nil {
		return nil, err
	}
	return gen.UpdateExpense200JSONResponse(toGenExpense(updated)), nil
}

func (h *Handlers) DeleteExpense(ctx context.Context, request gen.DeleteExpenseRequestObject) (gen.DeleteExpenseResponseObject, error) {
	instance := "/v1/expenses/" + request.Id.String()
	err := h.store.DeleteExpense(ctx, uuid.UUID(request.Id))
	if errors.Is(err, store.ErrNotFound) {
		return notFoundProblem(instance, "expense not found"), nil
	}
	if err != nil {
		return nil, err
	}
	return gen.DeleteExpense204Response{}, nil
}
