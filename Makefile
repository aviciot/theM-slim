# theM-slim — developer and CI entry points.
#
# Every target here is also what CI calls, so "it works locally" and "it works
# in CI" cannot drift (REQ-070). Targets added by later tasks: generate,
# generate-check (T006), ui (T010).

SHELL := /bin/bash
.DEFAULT_GOAL := help

# --- versions (pinned; see ADR-0005) ----------------------------------------
# Pinned exactly: @latest resolves to a stale v1 that cannot parse Go 1.27
# export data, and the v1 binary cannot read our version: "2" config.
GOLANGCI_LINT_VERSION ?= v2.16.0
GOLANGCI_LINT_PKG := github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

# --- build metadata ---------------------------------------------------------
MODULE   := github.com/aviciot/theM-slim
BIN_DIR  := bin
BINARY   := $(BIN_DIR)/themslim
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
BUILD_SHA ?= $(shell git rev-parse HEAD 2>/dev/null || echo unknown)
LDFLAGS  := -X $(MODULE)/internal/version.Version=$(VERSION) -X $(MODULE)/internal/version.BuildSHA=$(BUILD_SHA)

# --- local database (integration tests) -------------------------------------
PG_CONTAINER ?= themslim-dev-db
# Pinned to an exact minor so local and CI (T002) cannot drift apart.
# 18.7 is the current stable line (19.0 went GA 2026-12-17, too new for
# the product's only datastore). Owner decision 2026-12-30.
PG_IMAGE     ?= postgres:18.7-alpine
PG_PORT      ?= 5433
PG_PASSWORD  ?= themslim-dev-only
PG_DB        ?= themslim_test
TEST_DATABASE_URL ?= postgres://postgres:$(PG_PASSWORD)@127.0.0.1:$(PG_PORT)/$(PG_DB)?sslmode=disable

# --- container --------------------------------------------------------------
IMAGE ?= themslim:$(VERSION)

.PHONY: help
help: ## Show this help
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z0-9_-]+:.*?## / {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

.PHONY: build
build: ## Build the themslim binary into bin/
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/themslim

.PHONY: test
test: ## Run unit tests with the race detector (TEST_FLAGS=-v for verbose)
	go test -race $(TEST_FLAGS) ./...

.PHONY: test-integration
test-integration: ## Run integration tests against a real Postgres (needs make db-up)
	TEST_DATABASE_URL="$(TEST_DATABASE_URL)" REQUIRE_DB=1 go test -race -tags=integration ./...

.PHONY: lint
lint: ## Run gofmt check, go vet and golangci-lint
	@unformatted=$$(gofmt -l . | grep -v '^$$' || true); \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt needed for:"; echo "$$unformatted"; exit 1; \
	fi
	go vet ./...
	go run $(GOLANGCI_LINT_PKG) run ./...

.PHONY: fmt
fmt: ## Format all Go code
	gofmt -w .

.PHONY: tidy
tidy: ## Tidy go.mod and go.sum
	go mod tidy

.PHONY: docker
docker: ## Build the container image (Dockerfile arrives in T005)
	@if [ ! -f deploy/Dockerfile ]; then \
		echo "deploy/Dockerfile does not exist yet; it is added by T005."; exit 1; \
	fi
	docker build -f deploy/Dockerfile --build-arg BUILD_SHA=$(BUILD_SHA) --build-arg VERSION=$(VERSION) -t $(IMAGE) .

.PHONY: db-up
db-up: ## Start a local Postgres for integration tests
	@if [ -n "$$(docker ps -aq -f name=^/$(PG_CONTAINER)$$)" ]; then \
		docker start $(PG_CONTAINER) >/dev/null; \
	else \
		docker run -d --name $(PG_CONTAINER) \
			-e POSTGRES_PASSWORD=$(PG_PASSWORD) \
			-e POSTGRES_DB=$(PG_DB) \
			-p $(PG_PORT):5432 \
			--health-cmd='pg_isready -U postgres' --health-interval=2s --health-timeout=3s --health-retries=15 \
			$(PG_IMAGE) >/dev/null; \
	fi
	@echo "waiting for Postgres to become healthy..."
	@for i in $$(seq 1 30); do \
		status=$$(docker inspect -f '{{.State.Health.Status}}' $(PG_CONTAINER) 2>/dev/null || echo starting); \
		if [ "$$status" = "healthy" ]; then echo "TEST_DATABASE_URL=$(TEST_DATABASE_URL)"; exit 0; fi; \
		sleep 1; \
	done; \
	echo "Postgres did not become healthy in time"; exit 1

.PHONY: db-down
db-down: ## Stop and remove the local Postgres container
	-@docker rm -f $(PG_CONTAINER) >/dev/null 2>&1 || true
	@echo "$(PG_CONTAINER) removed"

.PHONY: db-reset
db-reset: db-down db-up ## Recreate the local Postgres from scratch (clears all data)
