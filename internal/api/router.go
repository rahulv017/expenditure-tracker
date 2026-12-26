package api

import (
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
	"github.com/rahulv017/expenditure-tracker/internal/store"
)

func NewRouter(s store.Store, logger *slog.Logger) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(requestLogger(logger))
	router.Use(recoverer(logger))
	router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		writeProblem(w, notFoundProblem(r.URL.Path, "route not found"))
	})
	router.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		for _, method := range []string{
			http.MethodGet,
			http.MethodHead,
			http.MethodPost,
			http.MethodPut,
			http.MethodPatch,
			http.MethodDelete,
			http.MethodOptions,
		} {
			if router.Match(chi.NewRouteContext(), method, r.URL.Path) {
				w.Header().Add("Allow", method)
			}
		}
		writeProblem(w, methodNotAllowedProblem(r.URL.Path))
	})

	handlers := NewHandlers(s)
	strictHandler := gen.NewStrictHandlerWithOptions(handlers, nil, gen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, _ error) {
			writeProblem(w, validationProblem(r.URL.Path, "invalid request body", nil))
		},
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			logger.Error("request failed",
				"error", err,
				"request_id", middleware.GetReqID(r.Context()),
				"method", r.Method,
				"path", r.URL.Path,
			)
			if !responseStarted(w) {
				writeProblem(w, internalProblem(r.URL.Path))
			}
		},
	})
	return gen.HandlerWithOptions(strictHandler, gen.ChiServerOptions{
		BaseRouter: router,
		ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			writeProblem(w, validationProblem(r.URL.Path, "invalid request parameter", parameterErrors(err)))
		},
	})
}

func parameterErrors(err error) []gen.FieldError {
	var invalid *gen.InvalidParamFormatError
	if errors.As(err, &invalid) {
		return []gen.FieldError{{Field: invalid.ParamName, Message: "invalid value"}}
	}
	var required *gen.RequiredParamError
	if errors.As(err, &required) {
		return []gen.FieldError{{Field: required.ParamName, Message: "is required"}}
	}
	return nil
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (r *statusRecorder) WriteHeader(status int) {
	if r.wroteHeader {
		return
	}
	r.status = status
	r.wroteHeader = true
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(p []byte) (int, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	return r.ResponseWriter.Write(p)
}

func (r *statusRecorder) Written() bool {
	return r.wroteHeader
}

func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func responseStarted(w http.ResponseWriter) bool {
	recorder, ok := w.(interface{ Written() bool })
	return ok && recorder.Written()
}

func requestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(recorder, r)
			logger.Info("request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", recorder.status,
				"duration_ms", time.Since(start).Milliseconds(),
				"request_id", middleware.GetReqID(r.Context()),
			)
		})
	}
}

func recoverer(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if recovered := recover(); recovered != nil {
					logger.Error("panic recovered",
						"panic", recovered,
						"stack", string(debug.Stack()),
						"request_id", middleware.GetReqID(r.Context()),
						"method", r.Method,
						"path", r.URL.Path,
					)
					if recovered == http.ErrAbortHandler {
						panic(recovered)
					}
					if !responseStarted(w) {
						writeProblem(w, internalProblem(r.URL.Path))
					}
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
