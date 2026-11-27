# Pantheon Core development tasks.
#
# Every target is safe to run from a clean checkout; none of them mutate the
# user's real Pantheon installation (tests use temporary directories).

BINARY      := pantheon
CMD         := ./cmd/pantheon
VERSION     ?= dev
COMMIT      := $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
BUILD_DATE  := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS     := -s -w \
	-X github.com/4nddrs/pantheon/internal/buildinfo.Version=$(VERSION) \
	-X github.com/4nddrs/pantheon/internal/buildinfo.Commit=$(COMMIT) \
	-X github.com/4nddrs/pantheon/internal/buildinfo.Date=$(BUILD_DATE)

.PHONY: help build install test cover vet fmt fmt-check lint check clean run

help:
	@echo "make build      Build the binary into ./bin/pantheon"
	@echo "make install    Install the binary into GOBIN"
	@echo "make test       Run the test suite"
	@echo "make cover      Run tests and report coverage"
	@echo "make vet        Run go vet"
	@echo "make fmt        Format the tree"
	@echo "make fmt-check  Fail if the tree is not formatted"
	@echo "make lint       Run golangci-lint if installed, otherwise vet"
	@echo "make check      fmt-check + vet + test (what CI runs)"
	@echo "make run        Run the CLI from source"

build:
	@mkdir -p bin
	go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY) $(CMD)

install:
	go install -ldflags "$(LDFLAGS)" $(CMD)

test:
	go test ./...

cover:
	go test -coverprofile=coverage.out ./...
	@go tool cover -func=coverage.out | tail -1
	@rm -f coverage.out

vet:
	go vet ./...

fmt:
	gofmt -w .

fmt-check:
	@out="$$(gofmt -l .)"; \
	if [ -n "$$out" ]; then \
		echo "not formatted:"; echo "$$out"; exit 1; \
	fi

lint:
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run; \
	else \
		echo "golangci-lint not installed; falling back to go vet"; \
		go vet ./...; \
	fi

check: fmt-check vet test

clean:
	rm -rf bin coverage.out

run:
	go run $(CMD)
