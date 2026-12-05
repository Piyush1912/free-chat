# =============================================================================
# Drift - Makefile. Run `make help` for the list.
# =============================================================================

.PHONY: start build run dev test test-coverage fmt lint vet tidy \
        db-reset db-shell geoip geoip-city mediapipe clean help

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

start: ## Check the settings and the port, then build and run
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

geoip-city: ## Download the city database used for city rooms (about 125 MB)
	$(call say,Downloading DB-IP city database ($(GEOIP_MONTH))...)
	@mkdir -p data
	curl -fsSL "https://download.db-ip.com/free/dbip-city-lite-$(GEOIP_MONTH).mmdb.gz" | gunzip > data/dbip-city-lite.mmdb
	$(call done,Saved data/dbip-city-lite.mmdb)

# Face detection in the browser (web/media/blur.js): Google's MediaPipe
# runtime and its BlazeFace model, served by Drift itself, so a photo and
# its viewer never touch a third party. Pinned by version and checked by hash.
MEDIAPIPE_VERSION ?= 1.3.0
MEDIAPIPE_SHA256  := 3cd0ef3e0e24d772580eb79c021c971d6efa0f8406bd72ae0c5b46acc9209e7a
FACE_MODEL_SHA256 := b4578f35940bf5a1a655214a1cce5cab13eba73c1297cd78e1a04c2380b0152f
MEDIAPIPE_DIR     := data/mediapipe/$(MEDIAPIPE_VERSION)

mediapipe: ## Download the browser face detector for photo blur
	$(call say,Downloading MediaPipe $(MEDIAPIPE_VERSION) and the BlazeFace model...)
	@rm -rf $(MEDIAPIPE_DIR).tmp && mkdir -p $(MEDIAPIPE_DIR).tmp
	@curl -fsSL "https://registry.npmjs.org/@mediapipe/tasks-vision/-/tasks-vision-$(MEDIAPIPE_VERSION).tgz" -o $(MEDIAPIPE_DIR).tmp/pkg.tgz
	@echo "$(MEDIAPIPE_SHA256)  $(MEDIAPIPE_DIR).tmp/pkg.tgz" | shasum -a 256 -c --quiet
	@tar -xzf $(MEDIAPIPE_DIR).tmp/pkg.tgz -C $(MEDIAPIPE_DIR).tmp package/vision_bundle.mjs package/wasm/vision_wasm_internal.js package/wasm/vision_wasm_internal.wasm
	@curl -fsSL "https://storage.googleapis.com/mediapipe-models/face_detector/blaze_face_short_range/float16/1/blaze_face_short_range.tflite" -o $(MEDIAPIPE_DIR).tmp/package/face.tflite
	@echo "$(FACE_MODEL_SHA256)  $(MEDIAPIPE_DIR).tmp/package/face.tflite" | shasum -a 256 -c --quiet
	@for f in vision_bundle.mjs wasm/vision_wasm_internal.js wasm/vision_wasm_internal.wasm face.tflite; do gzip -9 -k $(MEDIAPIPE_DIR).tmp/package/$$f; done
	@rm -rf $(MEDIAPIPE_DIR) && mv $(MEDIAPIPE_DIR).tmp/package $(MEDIAPIPE_DIR) && rm -rf $(MEDIAPIPE_DIR).tmp
	$(call done,Saved $(MEDIAPIPE_DIR))

clean: ## Remove build output, coverage files and uploaded images
	rm -rf $(BUILD_DIR) coverage.out coverage.html
	rm -rf uploads/full/* uploads/thumb/*

help: ## Show this list
	@grep -hE '^[a-z-]+:.*## ' Makefile | awk -F':.*## ' '{printf "  %-14s %s\n", $$1, $$2}'
