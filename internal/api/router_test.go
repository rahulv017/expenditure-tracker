package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
	"github.com/rahulv017/expenditure-tracker/internal/store"
)

func newHTTPTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := httptest.NewServer(NewRouter(store.NewMemoryStore(), logger))
	t.Cleanup(server.Close)
	return server
}

func doRequest(t *testing.T, method, url, body string) *http.Response {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	request, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

func decodeBody[T any](t *testing.T, response *http.Response) T {
	t.Helper()
	var value T
	if err := json.NewDecoder(response.Body).Decode(&value); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return value
}

func requireHTTPProblem(t *testing.T, response *http.Response, status int, field string) gen.Problem {
	t.Helper()
	if response.StatusCode != status {
		t.Fatalf("status = %d, want %d", response.StatusCode, status)
	}
	if contentType := response.Header.Get("Content-Type"); contentType != "application/problem+json" {
		t.Fatalf("Content-Type = %q, want application/problem+json", contentType)
	}
	problem := decodeBody[gen.Problem](t, response)
	if problem.Status != status {
		t.Fatalf("problem status = %d, want %d", problem.Status, status)
	}
	if !strings.HasPrefix(problem.Type, problemBaseURL) {
		t.Fatalf("problem type = %q", problem.Type)
	}
	if field != "" {
		if problem.Errors == nil {
			t.Fatalf("expected field error for %q", field)
		}
		found := false
		for _, fieldError := range *problem.Errors {
			if fieldError.Field == field {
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

func TestRouterHealthAndCategoryFlow(t *testing.T) {
	server := newHTTPTestServer(t)

	healthResponse := doRequest(t, http.MethodGet, server.URL+"/healthz", "")
	if healthResponse.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", healthResponse.StatusCode)
	}
	if contentType := healthResponse.Header.Get("Content-Type"); contentType != "application/json" {
		t.Fatalf("health Content-Type = %q", contentType)
	}
	health := decodeBody[gen.Health](t, healthResponse)
	if health.Status != "ok" {
		t.Fatalf("health status body = %q", health.Status)
	}

	createResponse := doRequest(t, http.MethodPost, server.URL+"/v1/categories", `{"name":"Food"}`)
	if createResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d, body follows", createResponse.StatusCode)
	}
	location := createResponse.Header.Get("Location")
	if !strings.HasPrefix(location, "/v1/categories/") {
		t.Fatalf("Location = %q", location)
	}
	created := decodeBody[gen.Category](t, createResponse)
	if created.Name != "Food" || location != "/v1/categories/"+created.Id.String() {
		t.Fatalf("created = %+v, Location = %q", created, location)
	}

	getResponse := doRequest(t, http.MethodGet, server.URL+location, "")
	if getResponse.StatusCode != http.StatusOK {
		t.Fatalf("get status = %d", getResponse.StatusCode)
	}
	if got := decodeBody[gen.Category](t, getResponse); got.Name != "Food" {
		t.Fatalf("got name = %q", got.Name)
	}

	updateResponse := doRequest(t, http.MethodPut, server.URL+location, `{"name":"Groceries"}`)
	if updateResponse.StatusCode != http.StatusOK {
		t.Fatalf("update status = %d", updateResponse.StatusCode)
	}
	if updated := decodeBody[gen.Category](t, updateResponse); updated.Name != "Groceries" {
		t.Fatalf("updated name = %q", updated.Name)
	}

	listResponse := doRequest(t, http.MethodGet, server.URL+"/v1/categories?limit=1", "")
	if listResponse.StatusCode != http.StatusOK {
		t.Fatalf("list status = %d", listResponse.StatusCode)
	}
	list := decodeBody[gen.CategoryList](t, listResponse)
	if list.Total != 1 || list.Limit != 1 || len(list.Items) != 1 || list.Items[0].Name != "Groceries" {
		t.Fatalf("list = %+v", list)
	}

	deleteResponse := doRequest(t, http.MethodDelete, server.URL+location, "")
	if deleteResponse.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status = %d", deleteResponse.StatusCode)
	}

	missingResponse := doRequest(t, http.MethodGet, server.URL+location, "")
	requireHTTPProblem(t, missingResponse, http.StatusNotFound, "")
}

func TestRouterProblems(t *testing.T) {
	server := newHTTPTestServer(t)

	badLimit := doRequest(t, http.MethodGet, server.URL+"/v1/categories?limit=abc", "")
	problem := requireHTTPProblem(t, badLimit, http.StatusBadRequest, "limit")
	if problem.Type != problemBaseURL+"validation-error" {
		t.Fatalf("type = %q", problem.Type)
	}

	badID := doRequest(t, http.MethodGet, server.URL+"/v1/categories/not-a-uuid", "")
	requireHTTPProblem(t, badID, http.StatusBadRequest, "id")

	malformed := doRequest(t, http.MethodPost, server.URL+"/v1/categories", `{"name":`)
	problem = requireHTTPProblem(t, malformed, http.StatusBadRequest, "")
	if problem.Detail == nil || *problem.Detail != "invalid request body" {
		t.Fatalf("malformed detail = %v", problem.Detail)
	}

	badDate := doRequest(t, http.MethodPost, server.URL+"/v1/expenses",
		`{"amount_minor":100,"currency":"INR","category_id":"01900000-0000-7000-8000-000000000001","spent_on":"2026-13-99"}`)
	problem = requireHTTPProblem(t, badDate, http.StatusBadRequest, "")
	if problem.Detail == nil || *problem.Detail != "invalid request body" {
		t.Fatalf("bad date detail = %v", problem.Detail)
	}

	unknownCategory := doRequest(t, http.MethodPost, server.URL+"/v1/expenses",
		`{"amount_minor":100,"currency":"INR","category_id":"01900000-0000-7000-8000-000000000001","spent_on":"2026-12-15"}`)
	requireHTTPProblem(t, unknownCategory, http.StatusBadRequest, "category_id")

	unknownExpense := doRequest(t, http.MethodGet, server.URL+"/v1/expenses/01900000-0000-7000-8000-000000000099", "")
	requireHTTPProblem(t, unknownExpense, http.StatusNotFound, "")

	badExpenseLimit := doRequest(t, http.MethodGet, server.URL+"/v1/expenses?limit=0", "")
	requireHTTPProblem(t, badExpenseLimit, http.StatusBadRequest, "limit")

	emptyListResponse := doRequest(t, http.MethodGet, server.URL+"/v1/expenses", "")
	if emptyListResponse.StatusCode != http.StatusOK {
		t.Fatalf("empty list status = %d", emptyListResponse.StatusCode)
	}
	emptyList := decodeBody[gen.ExpenseList](t, emptyListResponse)
	if emptyList.Items == nil || len(emptyList.Items) != 0 || emptyList.Total != 0 || emptyList.Limit != 50 {
		t.Fatalf("empty list = %+v", emptyList)
	}
}

func newHTTPTestServerWithStore(t *testing.T, s store.Store, logger *slog.Logger) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(NewRouter(s, logger))
	t.Cleanup(server.Close)
	return server
}

func requireRawHTTPProblem(t *testing.T, response *http.Response, status int) (gen.Problem, string) {
	t.Helper()
	if response.StatusCode != status {
		t.Fatalf("status = %d, want %d", response.StatusCode, status)
	}
	if contentType := response.Header.Get("Content-Type"); contentType != "application/problem+json" {
		t.Fatalf("Content-Type = %q, want application/problem+json", contentType)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	var problem gen.Problem
	if err := json.Unmarshal(body, &problem); err != nil {
		t.Fatalf("decode problem body %q: %v", body, err)
	}
	if problem.Status != status {
		t.Fatalf("problem status = %d, want %d", problem.Status, status)
	}
	if !strings.HasPrefix(problem.Type, problemBaseURL) {
		t.Fatalf("problem type = %q", problem.Type)
	}
	return problem, string(body)
}

var requestIDLogPattern = regexp.MustCompile(`request_id=("[^"]*"|\S*)`)

func requireNonEmptyRequestIDLog(t *testing.T, logs string) {
	t.Helper()
	matches := requestIDLogPattern.FindAllStringSubmatch(logs, -1)
	if len(matches) == 0 {
		t.Fatalf("logs missing request_id:\n%s", logs)
	}
	value := strings.Trim(matches[0][1], `"`)
	if value == "" {
		t.Fatalf("logs contain empty request_id:\n%s", logs)
	}
}

type panicCategoryStore struct {
	store.Store
	panicValue any
}

func (s panicCategoryStore) GetCategory(context.Context, uuid.UUID) (store.Category, error) {
	panic(s.panicValue)
}

type failingCategoryStore struct {
	store.Store
	err error
}

func (s failingCategoryStore) GetCategory(context.Context, uuid.UUID) (store.Category, error) {
	return store.Category{}, s.err
}

type countingResponseWriter struct {
	header           http.Header
	writeHeaderCalls int
	writeHeaderCode  int
	body             []byte
}

func (w *countingResponseWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *countingResponseWriter) WriteHeader(status int) {
	w.writeHeaderCalls++
	w.writeHeaderCode = status
}

func (w *countingResponseWriter) Write(p []byte) (int, error) {
	w.body = append(w.body, p...)
	return len(p), nil
}

func TestRouterRecoversPanic(t *testing.T) {
	const categoryPath = "/v1/categories/01900000-0000-7000-8000-000000000001"
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	server := newHTTPTestServerWithStore(t, panicCategoryStore{panicValue: "secret panic value"}, logger)

	response := doRequest(t, http.MethodGet, server.URL+categoryPath, "")
	problem, body := requireRawHTTPProblem(t, response, http.StatusInternalServerError)
	if problem.Type != problemBaseURL+"internal" {
		t.Fatalf("type = %q", problem.Type)
	}
	if problem.Detail == nil || *problem.Detail != "an unexpected error occurred" {
		t.Fatalf("detail = %v", problem.Detail)
	}
	if strings.Contains(body, "secret panic value") {
		t.Fatalf("response leaked panic value: %s", body)
	}

	logOutput := logs.String()
	for _, fragment := range []string{"panic recovered", "stack=", "method=GET", "path=" + categoryPath} {
		if !strings.Contains(logOutput, fragment) {
			t.Fatalf("logs missing %q:\n%s", fragment, logOutput)
		}
	}
	requireNonEmptyRequestIDLog(t, logOutput)
}

func TestRouterHandlesStoreError(t *testing.T) {
	const categoryPath = "/v1/categories/01900000-0000-7000-8000-000000000001"
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	server := newHTTPTestServerWithStore(t, failingCategoryStore{err: errors.New("secret db failure")}, logger)

	response := doRequest(t, http.MethodGet, server.URL+categoryPath, "")
	problem, body := requireRawHTTPProblem(t, response, http.StatusInternalServerError)
	if problem.Type != problemBaseURL+"internal" {
		t.Fatalf("type = %q", problem.Type)
	}
	if problem.Detail == nil || *problem.Detail != "an unexpected error occurred" {
		t.Fatalf("detail = %v", problem.Detail)
	}
	if strings.Contains(body, "secret db failure") {
		t.Fatalf("response leaked store error: %s", body)
	}

	logOutput := logs.String()
	for _, fragment := range []string{"request failed", "secret db failure", "status=500", "method=GET", "path=" + categoryPath} {
		if !strings.Contains(logOutput, fragment) {
			t.Fatalf("logs missing %q:\n%s", fragment, logOutput)
		}
	}
	requireNonEmptyRequestIDLog(t, logOutput)
}

func TestRouterUnknownRouteProblem(t *testing.T) {
	server := newHTTPTestServer(t)

	response := doRequest(t, http.MethodGet, server.URL+"/does-not-exist", "")
	problem, _ := requireRawHTTPProblem(t, response, http.StatusNotFound)
	if problem.Type != problemBaseURL+"not-found" {
		t.Fatalf("type = %q", problem.Type)
	}
	if problem.Title != "Not found" {
		t.Fatalf("title = %q", problem.Title)
	}
	if problem.Detail == nil || *problem.Detail == "" {
		t.Fatalf("detail is empty")
	}
	if problem.Instance == nil || *problem.Instance != "/does-not-exist" {
		t.Fatalf("instance = %v", problem.Instance)
	}
}

func TestRouterMethodNotAllowedProblem(t *testing.T) {
	server := newHTTPTestServer(t)

	response := doRequest(t, http.MethodPatch, server.URL+"/v1/categories", "")
	problem, _ := requireRawHTTPProblem(t, response, http.StatusMethodNotAllowed)
	if problem.Type != problemBaseURL+"method-not-allowed" {
		t.Fatalf("type = %q", problem.Type)
	}
	if problem.Title != "Method not allowed" {
		t.Fatalf("title = %q", problem.Title)
	}
	if problem.Detail == nil || *problem.Detail != "method not allowed" {
		t.Fatalf("detail = %v", problem.Detail)
	}
	if problem.Instance == nil || *problem.Instance != "/v1/categories" {
		t.Fatalf("instance = %v", problem.Instance)
	}

	allow := strings.Join(response.Header.Values("Allow"), ",")
	if !strings.Contains(allow, http.MethodGet) || !strings.Contains(allow, http.MethodPost) {
		t.Fatalf("Allow = %q, want GET and POST", allow)
	}
	if strings.Contains(allow, http.MethodPatch) {
		t.Fatalf("Allow = %q, must not include PATCH", allow)
	}
}

func TestRouterLogsRequestID(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	server := newHTTPTestServerWithStore(t, store.NewMemoryStore(), logger)

	response := doRequest(t, http.MethodGet, server.URL+"/healthz", "")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", response.StatusCode)
	}

	logOutput := logs.String()
	for _, fragment := range []string{"request_id=", "status=200", "method=GET", "path=/healthz"} {
		if !strings.Contains(logOutput, fragment) {
			t.Fatalf("logs missing %q:\n%s", fragment, logOutput)
		}
	}
	requireNonEmptyRequestIDLog(t, logOutput)
}

func TestStatusRecorderDuplicateWriteHeader(t *testing.T) {
	underlying := &countingResponseWriter{}
	recorder := &statusRecorder{ResponseWriter: underlying, status: http.StatusOK}
	if recorder.Written() {
		t.Fatalf("Written() = true before write")
	}

	recorder.WriteHeader(http.StatusCreated)
	recorder.WriteHeader(http.StatusInternalServerError)

	if underlying.writeHeaderCalls != 1 || underlying.writeHeaderCode != http.StatusCreated {
		t.Fatalf("underlying WriteHeader calls = %d code = %d, want 1 call with 201",
			underlying.writeHeaderCalls, underlying.writeHeaderCode)
	}
	if recorder.status != http.StatusCreated {
		t.Fatalf("status = %d, want 201", recorder.status)
	}
	if !recorder.Written() {
		t.Fatalf("Written() = false after WriteHeader")
	}
	if recorder.Unwrap() != underlying {
		t.Fatalf("Unwrap() returned unexpected writer")
	}
}

func TestStatusRecorderWriteDefaultsToOK(t *testing.T) {
	underlying := &countingResponseWriter{}
	recorder := &statusRecorder{ResponseWriter: underlying, status: http.StatusOK}

	n, err := recorder.Write([]byte("hello"))
	if err != nil || n != len("hello") {
		t.Fatalf("Write = (%d, %v), want (%d, nil)", n, err, len("hello"))
	}
	if underlying.writeHeaderCalls != 1 || underlying.writeHeaderCode != http.StatusOK {
		t.Fatalf("underlying WriteHeader calls = %d code = %d, want 1 call with 200",
			underlying.writeHeaderCalls, underlying.writeHeaderCode)
	}
	if recorder.status != http.StatusOK || !recorder.Written() || string(underlying.body) != "hello" {
		t.Fatalf("status = %d, Written = %v, body = %q", recorder.status, recorder.Written(), underlying.body)
	}

	recorder.WriteHeader(http.StatusTeapot)
	if recorder.status != http.StatusOK || underlying.writeHeaderCalls != 1 {
		t.Fatalf("late WriteHeader changed state: status = %d, calls = %d",
			recorder.status, underlying.writeHeaderCalls)
	}
}

func TestRecovererSkipsProblemAfterResponseStarted(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	handler := recoverer(logger)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"1"}`))
		panic("late panic")
	}))

	underlying := httptest.NewRecorder()
	recorder := &statusRecorder{ResponseWriter: underlying, status: http.StatusOK}
	request := httptest.NewRequest(http.MethodGet, "/v1/categories/01900000-0000-7000-8000-000000000001", nil)
	handler.ServeHTTP(recorder, request)

	if recorder.status != http.StatusCreated || underlying.Code != http.StatusCreated {
		t.Fatalf("status = %d (underlying %d), want 201", recorder.status, underlying.Code)
	}
	if got := underlying.Body.String(); got != `{"id":"1"}` {
		t.Fatalf("body = %q, want original body only", got)
	}
	logOutput := logs.String()
	if !strings.Contains(logOutput, "panic recovered") || !strings.Contains(logOutput, "late panic") {
		t.Fatalf("logs missing panic information:\n%s", logOutput)
	}
}

func TestRecovererRepanicsErrAbortHandler(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	handler := recoverer(logger)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}))

	underlying := httptest.NewRecorder()
	recorder := &statusRecorder{ResponseWriter: underlying, status: http.StatusOK}
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	}()

	if recovered != http.ErrAbortHandler {
		t.Fatalf("recovered = %v, want http.ErrAbortHandler", recovered)
	}
	if underlying.Body.Len() != 0 {
		t.Fatalf("body = %q, want empty", underlying.Body.String())
	}
	if !strings.Contains(logs.String(), "panic recovered") {
		t.Fatalf("logs missing panic recovered:\n%s", logs.String())
	}
}
