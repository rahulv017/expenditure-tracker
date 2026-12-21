package api

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
	"github.com/rahulv017/expenditure-tracker/internal/store"
)

func toGenCategory(category store.Category) gen.Category {
	return gen.Category{
		Id:        category.ID,
		Name:      category.Name,
		CreatedAt: category.CreatedAt.UTC(),
		UpdatedAt: category.UpdatedAt.UTC(),
	}
}

func (h *Handlers) ListCategories(ctx context.Context, request gen.ListCategoriesRequestObject) (gen.ListCategoriesResponseObject, error) {
	const instance = "/v1/categories"
	limit, offset, errs := pagination(request.Params.Limit, request.Params.Offset)
	if len(errs) > 0 {
		return validationProblem(instance, "one or more fields are invalid", errs), nil
	}
	categories, total, err := h.store.ListCategories(ctx, limit, offset)
	if err != nil {
		return nil, err
	}
	items := make([]gen.Category, 0, len(categories))
	for _, category := range categories {
		items = append(items, toGenCategory(category))
	}
	return gen.ListCategories200JSONResponse{
		Items:  items,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	}, nil
}

func (h *Handlers) CreateCategory(ctx context.Context, request gen.CreateCategoryRequestObject) (gen.CreateCategoryResponseObject, error) {
	const instance = "/v1/categories"
	if errs := validateCategoryInput(request.Body); len(errs) > 0 {
		return validationProblem(instance, "one or more fields are invalid", errs), nil
	}
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Truncate(time.Second)
	category, err := h.store.CreateCategory(ctx, store.Category{
		ID:        id,
		Name:      request.Body.Name,
		CreatedAt: now,
		UpdatedAt: now,
	})
	if errors.Is(err, store.ErrConflict) {
		return conflictProblem(instance, "category name already exists", []gen.FieldError{{
			Field: "name", Message: "must be unique",
		}}), nil
	}
	if err != nil {
		return nil, err
	}
	location := "/v1/categories/" + category.ID.String()
	return gen.CreateCategory201JSONResponse{
		Body:    toGenCategory(category),
		Headers: gen.CreateCategory201ResponseHeaders{Location: &location},
	}, nil
}

func (h *Handlers) GetCategory(ctx context.Context, request gen.GetCategoryRequestObject) (gen.GetCategoryResponseObject, error) {
	instance := "/v1/categories/" + request.Id.String()
	category, err := h.store.GetCategory(ctx, uuid.UUID(request.Id))
	if errors.Is(err, store.ErrNotFound) {
		return notFoundProblem(instance, "category not found"), nil
	}
	if err != nil {
		return nil, err
	}
	return gen.GetCategory200JSONResponse(toGenCategory(category)), nil
}

func (h *Handlers) UpdateCategory(ctx context.Context, request gen.UpdateCategoryRequestObject) (gen.UpdateCategoryResponseObject, error) {
	instance := "/v1/categories/" + request.Id.String()
	if errs := validateCategoryInput(request.Body); len(errs) > 0 {
		return validationProblem(instance, "one or more fields are invalid", errs), nil
	}
	current, err := h.store.GetCategory(ctx, uuid.UUID(request.Id))
	if errors.Is(err, store.ErrNotFound) {
		return notFoundProblem(instance, "category not found"), nil
	}
	if err != nil {
		return nil, err
	}
	current.Name = request.Body.Name
	current.UpdatedAt = time.Now().UTC().Truncate(time.Second)
	updated, err := h.store.UpdateCategory(ctx, current)
	if errors.Is(err, store.ErrConflict) {
		return conflictProblem(instance, "category name already exists", []gen.FieldError{{
			Field: "name", Message: "must be unique",
		}}), nil
	}
	if errors.Is(err, store.ErrNotFound) {
		return notFoundProblem(instance, "category not found"), nil
	}
	if err != nil {
		return nil, err
	}
	return gen.UpdateCategory200JSONResponse(toGenCategory(updated)), nil
}

func (h *Handlers) DeleteCategory(ctx context.Context, request gen.DeleteCategoryRequestObject) (gen.DeleteCategoryResponseObject, error) {
	instance := "/v1/categories/" + request.Id.String()
	err := h.store.DeleteCategory(ctx, uuid.UUID(request.Id))
	switch {
	case errors.Is(err, store.ErrNotFound):
		return notFoundProblem(instance, "category not found"), nil
	case errors.Is(err, store.ErrConflict):
		return conflictProblem(instance, "category has expenses", nil), nil
	case err != nil:
		return nil, err
	default:
		return gen.DeleteCategory204Response{}, nil
	}
}
