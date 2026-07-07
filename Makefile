# Load .env for local targets (migrate-*, run). Compose reads it separately.
ifneq (,$(wildcard .env))
include .env
export
endif

GO     ?= go
BINARY := bin/server

DB_URL ?= postgres://$(DB_USER):$(DB_PASSWORD)@$(DB_HOST):$(DB_PORT)/$(DB_NAME)?sslmode=$(DB_SSLMODE)

.PHONY: help run build test test-integration lint fmt tidy migrate-up migrate-down docker-up docker-down

help: ## Show available targets
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

run: ## Run the server locally
	$(GO) run ./cmd/server

build: ## Build the server binary into bin/
	$(GO) build -o $(BINARY) ./cmd/server

test: ## Unit tests only (no Docker required)
	$(GO) test -short -race ./...

test-integration: ## Full test suite incl. testcontainers (needs Docker)
	$(GO) test -race ./...

lint: ## Run golangci-lint
	golangci-lint run

fmt: ## Format all Go files
	gofmt -s -w .

tidy: ## Sync go.mod / go.sum
	$(GO) mod tidy

migrate-up: ## Apply all migrations (dockerized migrate CLI)
	docker run --rm --network host -v $(CURDIR)/migrations:/migrations migrate/migrate \
		-path=/migrations -database "$(DB_URL)" up

migrate-down: ## Roll back the last migration
	docker run --rm --network host -v $(CURDIR)/migrations:/migrations migrate/migrate \
		-path=/migrations -database "$(DB_URL)" down 1

docker-up: ## Bring up the whole stack (db + migrations + app)
	docker compose up --build

docker-down: ## Tear down the stack and drop volumes
	docker compose down -v
