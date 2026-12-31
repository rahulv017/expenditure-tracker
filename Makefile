BINARY  := expenditure-tracker
CMD     := ./cmd/expenditure-tracker
MIGRATE_BINARY := migrate-sqlite-to-postgres
MIGRATE_CMD := ./cmd/migrate-sqlite-to-postgres
MIGRATE_PG_BINARY := migrate-postgres
MIGRATE_PG_CMD := ./cmd/migrate-postgres
VERSION ?= dev
LDFLAGS := -X main.version=$(VERSION)
COMPOSE ?= docker compose
SQLITE_DB ?= expenditure.db
SQLITE_DB_HOST_PATH ?= $(SQLITE_DB)

.PHONY: all generate build build-migrate build-migrate-postgres run migrate-postgres migrate-sqlite-to-postgres compose-migrate-sqlite test fmt vet tidy clean compose-up compose-down

all: generate build

generate:
	go tool oapi-codegen -config api/oapi-codegen.server.yaml api/openapi.yaml
	go tool oapi-codegen -config api/oapi-codegen.client.yaml api/openapi.yaml
	cd client && go mod tidy && go build ./...

build:
	go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY) $(CMD)

build-migrate:
	go build -o bin/$(MIGRATE_BINARY) $(MIGRATE_CMD)

build-migrate-postgres:
	go build -o bin/$(MIGRATE_PG_BINARY) $(MIGRATE_PG_CMD)

run:
	go run $(CMD)

migrate-sqlite-to-postgres:
	go run $(MIGRATE_CMD) --sqlite-db "$(SQLITE_DB)"

migrate-postgres:
	go run $(MIGRATE_PG_CMD)

compose-migrate-sqlite:
	@set -eu; \
	db_path="$(SQLITE_DB_HOST_PATH)"; \
	test -f "$$db_path" || { echo "SQLite database not found: $$db_path" >&2; exit 1; }; \
	db_dir="$$(dirname "$$db_path")"; \
	db_file="$$(basename "$$db_path")"; \
	export VERSION="$(VERSION)"; \
	export SQLITE_DB_HOST_DIR="$$db_dir" SQLITE_DB_HOST_FILE="$$db_file"; \
	$(COMPOSE) stop app; \
	$(COMPOSE) -f compose.yaml -f compose.sqlite-migrate.yaml --profile sqlite-migrate rm -f -s migrate-sqlite; \
	$(COMPOSE) -f compose.yaml -f compose.sqlite-migrate.yaml --profile sqlite-migrate up --build -d postgres migrate; \
	$(COMPOSE) -f compose.yaml -f compose.sqlite-migrate.yaml --profile sqlite-migrate wait migrate; \
	$(COMPOSE) -f compose.yaml -f compose.sqlite-migrate.yaml --profile sqlite-migrate up -d migrate-sqlite; \
	$(COMPOSE) -f compose.yaml -f compose.sqlite-migrate.yaml --profile sqlite-migrate wait migrate-sqlite; \
	$(COMPOSE) -f compose.yaml -f compose.sqlite-migrate.yaml --profile sqlite-migrate up -d --wait --no-deps app

test:
	go test ./...
	cd client && go build ./...

fmt:
	gofmt -w .

vet:
	go vet ./...
	cd client && go vet ./...

tidy:
	go mod tidy
	cd client && go mod tidy

clean:
	rm -rf bin

compose-up:
	VERSION=$(VERSION) $(COMPOSE) up --build -d
	VERSION=$(VERSION) $(COMPOSE) wait migrate
	VERSION=$(VERSION) $(COMPOSE) up -d --wait app

compose-down:
	$(COMPOSE) down --remove-orphans
