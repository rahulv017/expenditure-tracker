package api

import (
	"context"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
	"github.com/rahulv017/expenditure-tracker/internal/store"
)

type Handlers struct {
	store store.Store
}

func NewHandlers(s store.Store) *Handlers {
	return &Handlers{store: s}
}

func (h *Handlers) GetHealthz(_ context.Context, _ gen.GetHealthzRequestObject) (gen.GetHealthzResponseObject, error) {
	return gen.GetHealthz200JSONResponse{Status: "ok"}, nil
}
