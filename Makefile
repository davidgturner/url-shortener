GOLANGCI_LINT ?= go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
SWAG ?= go run github.com/swaggo/swag/cmd/swag@v1.16.4

-include .env
export

.PHONY: run build test test-integration lint fmt docs migrate up down

run: ## Run the server locally (needs DATABASE_URL, see .env.example)
	go run ./cmd/server

build:
	CGO_ENABLED=0 go build -o bin/server ./cmd/server

test: ## Unit tests (+ Postgres integration tests when TEST_DATABASE_URL is set)
	go test -race -cover ./...

lint:
	$(GOLANGCI_LINT) run ./...

fmt:
	$(GOLANGCI_LINT) fmt ./...

docs: ## Regenerate docs/ from swag annotations
	$(SWAG) init -g main.go -d cmd/server,internal/httpapi -o docs --outputTypes go,json,yaml

migrate:
	go run ./cmd/server migrate

up:
	docker compose up --build

down:
	docker compose down
