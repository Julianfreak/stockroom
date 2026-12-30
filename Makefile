SHELL := /bin/bash

GO ?= go
GOLANGCI_LINT_VERSION ?= v2.16.0
GOVULNCHECK_VERSION ?= v1.11.0
SWAG_VERSION ?= v1.16.6

.PHONY: help check fmt fmt-check vet lint test test-integration cover vuln build run swagger clean

help: ## Muestra las tareas disponibles
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-18s %s\n", $$1, $$2}'

check: fmt-check vet lint test ## Validación completa del backend

fmt: ## Formatea el código Go
	gofmt -w .

fmt-check: ## Verifica el formato Go sin modificarlo
	test -z "$$(gofmt -l .)"

vet: ## Ejecuta go vet
	$(GO) vet ./...

lint: ## Ejecuta golangci-lint con la configuración del repositorio
	$(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run

test: ## Ejecuta las pruebas unitarias con el detector de carreras
	$(GO) test -race ./...

test-integration: ## Ejecuta las pruebas de integración (requiere TEST_DATABASE_URL)
	test -n "$$TEST_DATABASE_URL" || (echo "TEST_DATABASE_URL is required" && exit 1)
	$(GO) test -race -v ./internal/postgres

cover: ## Genera y muestra la cobertura de pruebas
	$(GO) test -race -coverprofile=coverage.out -covermode=atomic ./...
	$(GO) tool cover -func=coverage.out

vuln: ## Busca vulnerabilidades conocidas en dependencias y código
	$(GO) run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

build: ## Compila el binario en bin/stockroom
	CGO_ENABLED=0 GOOS=linux $(GO) build -trimpath -ldflags="-s -w" -o bin/stockroom ./cmd/api

run: ## Ejecuta la API localmente
	$(GO) run ./cmd/api

swagger: ## Regenera la documentación OpenAPI en docs/
	$(GO) run github.com/swaggo/swag/cmd/swag@$(SWAG_VERSION) init --generalInfo cmd/api/main.go --dir . --output docs --parseInternal

clean: ## Elimina artefactos locales de compilación y cobertura
	rm -rf bin coverage.out
