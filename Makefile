BINARY  := expenditure-tracker
CMD     := ./cmd/expenditure-tracker
VERSION ?= dev
LDFLAGS := -X main.version=$(VERSION)

.PHONY: build run test fmt vet tidy clean

build:
	go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY) $(CMD)

run:
	go run $(CMD)

test:
	go test ./...

fmt:
	gofmt -w .

vet:
	go vet ./...

tidy:
	go mod tidy

clean:
	rm -rf bin
