# Developer tasks. On Windows run them from Git Bash, or run the commands directly.
.PHONY: help run-api run-worker build test test-unit test-e2e test-arch cover lint fmt tidy docker up down

help: ## List targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-12s %s\n", $$1, $$2}'

run-api: ## Run the API (requires DATABASE_URL)
	go run ./cmd/api

run-worker: ## Run the Kafka worker (requires KAFKA_BROKERS)
	go run ./cmd/worker

build: ## Build both binaries into ./bin
	go build -trimpath -o bin/ ./cmd/...

test: ## Run every test
	go test ./...

test-unit: ## Run domain and application unit tests
	go test ./internal/...

test-e2e: ## Run end-to-end API tests
	go test ./test/e2e/...

test-arch: ## Check layer dependency rules
	go test ./test/architecture/...

cover: ## Test with coverage report
	go test -coverpkg=./internal/... -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -n 1

lint: ## Run golangci-lint (https://golangci-lint.run)
	golangci-lint run ./...

fmt: ## Format code
	gofmt -w ./cmd ./internal ./test ./api ./migrations

tidy: ## Tidy go.mod
	go mod tidy

docker: ## Build the container image
	docker build -t ape-control-plane:dev .

up: ## Start the local stack (PostgreSQL, Redis, Redpanda, API, worker)
	docker compose up --build

down: ## Stop the local stack
	docker compose down
