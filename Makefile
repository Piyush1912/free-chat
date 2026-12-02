# =============================================================================
# Drift - Makefile. Run `make help` for the list.
# =============================================================================

.PHONY: start build run dev test test-coverage fmt lint vet tidy \
        db-reset db-shell geoip clean help

# Database settings come from .env (the same ones the server uses).
-include .env

BUILD_DIR      := ./bin
APP            := $(BUILD_DIR)/server
DATABASE_PATH  ?= ./data/drift.db

GREEN  := \033[0;32m
YELLOW := \033[0;33m
NC     := \033[0m
say     = @printf '%b\n' "$(YELLOW)$(1)$(NC)"
done    = @printf '%b\n' "$(GREEN)$(1)$(NC)"

# -----------------------------------------------------------------------------
# Run
# -----------------------------------------------------------------------------

start: ## Check MySQL, the schema and the port, then build and run
	@scripts/start.sh

build: ## Build the server into bin/server
	$(call say,Building...)
	@mkdir -p $(BUILD_DIR)
	go build -o $(APP) ./cmd/server
	$(call done,Built $(APP))

run: build ## Build and run without the start checks
	$(APP)

dev: ## Run with go run
	go run ./cmd/server

# -----------------------------------------------------------------------------
# Quality
# -----------------------------------------------------------------------------

test: ## Run all tests with the race detector (each database test makes its own SQLite file)
	go test -race -count=1 ./...

test-coverage: ## Write coverage.html
	go test -race -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html
	$(call done,Coverage report: coverage.html)

fmt: ## Format all Go code
	gofmt -w .

vet: ## Run go vet
	go vet ./...

lint: vet ## go vet, plus golangci-lint when installed
	@if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run ./...; \
	else printf '%b\n' "$(YELLOW)golangci-lint not installed, ran go vet only$(NC)"; fi

tidy: ## Tidy go.mod
	go mod tidy

# -----------------------------------------------------------------------------
# Database
# -----------------------------------------------------------------------------

db-reset: ## Delete the database file (all data). The server makes a fresh one on start
	rm -f $(DATABASE_PATH) $(DATABASE_PATH)-wal $(DATABASE_PATH)-shm
	$(call done,Database deleted; the next start makes it again)

db-shell: ## Open the database in the sqlite3 shell
	sqlite3 $(DATABASE_PATH)

# -----------------------------------------------------------------------------
# Other
# -----------------------------------------------------------------------------

# DB-IP "IP to Country Lite", CC BY 4.0, published monthly.
GEOIP_MONTH ?= $(shell date +%Y-%m)

geoip: ## Download the country database used for flags
	$(call say,Downloading DB-IP country database ($(GEOIP_MONTH))...)
	@mkdir -p data
	curl -fsSL "https://download.db-ip.com/free/dbip-country-lite-$(GEOIP_MONTH).mmdb.gz" | gunzip > data/dbip-country-lite.mmdb
	$(call done,Saved data/dbip-country-lite.mmdb)

clean: ## Remove build output, coverage files and uploaded images
	rm -rf $(BUILD_DIR) coverage.out coverage.html
	rm -rf uploads/full/* uploads/thumb/*

help: ## Show this list
	@grep -hE '^[a-z-]+:.*## ' Makefile | awk -F':.*## ' '{printf "  %-14s %s\n", $$1, $$2}'
