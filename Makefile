# Makefile for Purro Token Price API

# Variables
GO=go
PORT=8080
PRICE_UPDATE_INTERVAL=1h

# Build targets
.PHONY: build clean run run-api run-updater run-server test

# Build all binaries
build: build-api build-updater

# Build API server
build-api:
	$(GO) build -o bin/api_server cmd/api/main.go

# Build price updater
build-updater:
	$(GO) build -o bin/price_updater cmd/updater/main.go

# Clean build artifacts
clean:
	rm -rf bin/
	mkdir -p bin/

# Run API server
run-api:
	$(GO) run cmd/api/main.go

# Run price updater
run-updater:
	$(GO) run cmd/updater/main.go $(PRICE_UPDATE_INTERVAL)

# Run both API server and price updater
run-server:
	@echo "Starting price updater and API server..."
	@mkdir -p logs/
	$(GO) run cmd/updater/main.go $(PRICE_UPDATE_INTERVAL) > logs/price_updater.log 2>&1 &
	@echo "Price updater started with interval: $(PRICE_UPDATE_INTERVAL)"
	$(GO) run cmd/api/main.go

# Run tests
test:
	$(GO) test ./...

# Initialize database
init-db:
	@echo "Initializing database..."
	createdb -U postgres purro_token_prices || true
	psql -U postgres -d purro_token_prices -f scripts/init_database.sql

# Import tokens from Hyperliquid
import-tokens:
	@echo "Importing tokens from Hyperliquid..."
	$(GO) run scripts/import_hyperliquid.go import-tokens

# Help
help:
	@echo "Purro Token Price API Makefile"
	@echo ""
	@echo "Usage:"
	@echo "  make build        - Build all binaries"
	@echo "  make clean        - Clean build artifacts"
	@echo "  make run-api      - Run API server"
	@echo "  make run-updater  - Run price updater"
	@echo "  make run-server   - Run both API server and price updater"
	@echo "  make test         - Run tests"
	@echo "  make init-db      - Initialize database"
	@echo "  make import-tokens - Import tokens from Hyperliquid"
	@echo ""
	@echo "Variables:"
	@echo "  PORT=$(PORT)"
	@echo "  PRICE_UPDATE_INTERVAL=$(PRICE_UPDATE_INTERVAL)"
