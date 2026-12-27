BINARY  := expenditure-tracker
CMD     := ./cmd/expenditure-tracker
VERSION ?= dev
LDFLAGS := -X main.version=$(VERSION)
COMPOSE ?= docker compose

.PHONY: all generate build run test fmt vet tidy clean compose-up compose-down

all: generate build

generate:
	go tool oapi-codegen -config api/oapi-codegen.server.yaml api/openapi.yaml
	go tool oapi-codegen -config api/oapi-codegen.client.yaml api/openapi.yaml
	cd client && go mod tidy && go build ./...

build:
	go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY) $(CMD)

run:
	go run $(CMD)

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
	VERSION=$(VERSION) $(COMPOSE) up --build -d --wait

compose-down:
	$(COMPOSE) down --remove-orphans
