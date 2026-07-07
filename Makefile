# Load .env for local targets (migrate-*, run). Compose reads it separately.
ifneq (,$(wildcard .env))
include .env
export
endif

GO     ?= go
BINARY := bin/server

# Migrations run through the compose "migrate" service, reaching Postgres over
# the compose network (db:5432). Portable across native Docker and Docker
# Desktop; `docker compose run` starts db and waits for its healthcheck first.
MIGRATE_DB_URL := postgres://$(DB_USER):$(DB_PASSWORD)@db:5432/$(DB_NAME)?sslmode=disable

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

migrate-up: ## Apply all migrations (via the compose migrate service)
	docker compose run --rm migrate -path=/migrations -database "$(MIGRATE_DB_URL)" up

migrate-down: ## Roll back the last migration
	docker compose run --rm migrate -path=/migrations -database "$(MIGRATE_DB_URL)" down 1

docker-up: ## Bring up the whole stack (db + migrations + app)
	docker compose up --build

docker-down: ## Tear down the stack and drop volumes
	docker compose down -v
