.PHONY: help all run fmt lint lint-ci vet test check quality tidy build build-nocheck build-all release-all install clean coverage coverage-pkg-check cover vuln e2e docs-check image image-test interop

help: ## This help
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z0-9_-]+:.*?## / {printf "\033[36m%-30s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

.DEFAULT_GOAL := help

# Ignore parent-directory go.work files so this module builds standalone.
export GOWORK := off

APP_NAME       = s7commctl
APP_SRC        = main.go
ARCHS          = linux/amd64 linux/arm64 linux/arm/v7 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64
# -dirty when the working tree has changes, as Go itself marks vcs.modified
# (git status --porcelain, untracked files included); empty outside git.
DIRTY := $(shell [ -z "$$(git status --porcelain 2>/dev/null)" ] || echo -dirty)
COMMIT         := $(shell git rev-parse HEAD 2>/dev/null)$(DIRTY)
BUILD_DATE     := $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
TAG            := $(shell git describe --tags --exact-match 2>/dev/null || echo "")
# VERSION and TAG only when HEAD is exactly on a tag (leading v stripped); otherwise the
# binary reports dev.
VERSION        := $(patsubst v%,%,$(TAG))
LDFLAGS        := -ldflags "-s -w -X main.version=$(VERSION) -X main.tag=$(TAG) -X main.commit=$(COMMIT) -X main.buildDate=$(BUILD_DATE)"
RELEASE_DIR   := release

all: test build build-all ## Test and build the application

run: ## Run the application
	@echo "Running $(APP_NAME)"
	@go run $(LDFLAGS) $(APP_SRC)

fmt: ## Format Go code
	@echo "Formatting code"
	@gofmt -w .
	@gofumpt -l -w . 2>/dev/null || true

# docsync release of docs-check (DOC-008).
DOCSYNC_VERSION := v0.6.1

# Per-package floor (TEST-012): the lowest package, cmd/s7commctl, measures 97.8 %.
COVER_PKG_MIN := 95

coverage: ## Run tests with coverage (writes coverage.out)
	@echo "Running coverage"
	@go test -count=1 -race -coverprofile=coverage.out -covermode=atomic ./...

coverage-pkg-check: coverage ## Fail when a package is below COVER_PKG_MIN
	@awk -v m="$(COVER_PKG_MIN)" 'NR > 1 { n[$$1] = $$2; if ($$3 > 0) h[$$1] = 1 } \
	END { for (k in n) { p = k; sub(/\/[^\/]*$$/, "", p); s[p] += n[k]; if (k in h) c[p] += n[k] } \
	for (p in s) { v = 100 * c[p] / s[p]; if (v < m) { printf "%s: %.1f%% < %s%%\n", p, v, m; bad = 1 } } exit bad }' coverage.out

cover: coverage ## Open coverage report in browser
	@echo "Opening coverage report"
	@go tool cover -html=coverage.out

lint: ## Run staticcheck
	@echo "Running staticcheck"
	@if command -v staticcheck >/dev/null 2>&1; then \
		staticcheck ./...; \
	else \
		echo "staticcheck not found. Install with:"; \
		echo "  go install honnef.co/go/tools/cmd/staticcheck@latest"; \
		exit 1; \
	fi

lint-ci: ## Run golangci-lint v2 (required for .golangci.yml version 2)
	@echo "Running golangci-lint"
	@go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run ./...

vet: ## Run go vet on project packages
	@echo "Running go vet"
	@go vet ./...

test: ## Run all tests on project packages
	@echo "Running unit tests (race detector)"
	@go clean -testcache
	@go test -count=1 -race ./...

check: fmt lint lint-ci vet vuln test coverage-pkg-check docs-check ## Run all checks (format, lint, vet, vulnerability scan, test, per-package coverage, docs)

quality: check ## Alias for full quality gate

tidy: ## Tidy go modules
	@echo "Tidying go modules"
	@go mod tidy

build: check ## Build the application
	@echo "Building $(APP_NAME)"
	@mkdir -p bin
	@go build $(LDFLAGS) -o ./bin/$(APP_NAME) $(APP_SRC)

build-nocheck: vet ## Build without running test/lint-ci
	@echo "Building $(APP_NAME) (no test/lint-ci)"
	@mkdir -p bin
	@go build $(LDFLAGS) -o ./bin/$(APP_NAME) $(APP_SRC)

build-all: ## Build the application for all architectures
	@mkdir -p $(RELEASE_DIR)
	@for arch in $(ARCHS); do \
		os=$${arch%%/*}; \
		rest=$${arch#*/}; \
		cpu=$${rest%%/*}; \
		variant=$${rest#*/}; \
		if [ "$$cpu" = "arm" ] && [ "$$variant" = "v7" ]; then \
			echo "Building $(APP_NAME)-$(or $(VERSION),dev)-$$os-armv7..."; \
			GOOS=$$os GOARCH=$$cpu GOARM=7 go build $(LDFLAGS) -o $(RELEASE_DIR)/$(APP_NAME)-$(or $(VERSION),dev)-$$os-armv7 $(APP_SRC); \
		elif [ "$$os" = "windows" ]; then \
			echo "Building $(APP_NAME)-$(or $(VERSION),dev)-$$os-$$cpu.exe..."; \
			GOOS=$$os GOARCH=$$cpu go build $(LDFLAGS) -o $(RELEASE_DIR)/$(APP_NAME)-$(or $(VERSION),dev)-$$os-$$cpu.exe $(APP_SRC); \
		else \
			echo "Building $(APP_NAME)-$(or $(VERSION),dev)-$$os-$$cpu..."; \
			GOOS=$$os GOARCH=$$cpu go build $(LDFLAGS) -o $(RELEASE_DIR)/$(APP_NAME)-$(or $(VERSION),dev)-$$os-$$cpu $(APP_SRC); \
		fi \
	done

release-all: build-all ## Package the build binaries into tar.gz archives for all architectures
	@mkdir -p $(RELEASE_DIR)
	@for arch in $(ARCHS); do \
		os=$${arch%%/*}; \
		rest=$${arch#*/}; \
		cpu=$${rest%%/*}; \
		variant=$${rest#*/}; \
		if [ "$$cpu" = "arm" ] && [ "$$variant" = "v7" ]; then \
			bin=$(APP_NAME)-$(or $(VERSION),dev)-$$os-armv7; \
		elif [ "$$os" = "windows" ]; then \
			bin=$(APP_NAME)-$(or $(VERSION),dev)-$$os-$$cpu.exe; \
		else \
			bin=$(APP_NAME)-$(or $(VERSION),dev)-$$os-$$cpu; \
		fi; \
		if [ "$$os" = "windows" ]; then \
			echo "Packaging $${bin%.exe}.zip..."; \
			(cd $(RELEASE_DIR) && zip -q "$${bin%.exe}.zip" "$$bin"); \
		else \
			echo "Packaging $$bin.tar.gz..."; \
			tar czf $(RELEASE_DIR)/$$bin.tar.gz -C $(RELEASE_DIR) $$bin; \
		fi; \
	done

vuln: ## Scan the module and its dependencies for known vulnerabilities (govulncheck)
	@govulncheck ./...

e2e: ## Build the binary and run the e2e suite against it
	@mkdir -p bin
	@go build $(LDFLAGS) -o bin/s7commctl $(APP_SRC)
	@S7COMMCTL_E2E_BIN=$(CURDIR)/bin/s7commctl S7COMMCTL_E2E_VERSION=$(VERSION) go test -count=1 -tags=e2e ./e2e/...

# The container image for this machine, as the release workflow builds it for both platforms.
IMAGE ?= s7commctl:local
image: ## Build the container image for this machine as s7commctl:local (Docker)
	@arch=$$(docker version -f '{{.Server.Arch}}') && mkdir -p $(RELEASE_DIR)/image/$$arch && \
		CGO_ENABLED=0 GOOS=linux GOARCH=$$arch go build -trimpath $(LDFLAGS) -o $(RELEASE_DIR)/image/$$arch/$(APP_NAME) . && \
		cp LICENSE THIRD_PARTY_NOTICES.md $(RELEASE_DIR)/image/ && \
		docker build -q -f packaging/Dockerfile -t $(IMAGE) $(RELEASE_DIR)/image

image-test: image ## Test what the image promises (Docker)
	@mkdir -p bin
	@go build $(LDFLAGS) -o bin/$(APP_NAME) $(APP_SRC)
	@packaging/test-image.sh $(IMAGE) bin/$(APP_NAME)

# The images of the clients are pinned in interop/interop_test.go.
interop: image ## Clients of others against serve in the image (Docker)
	@S7COMMCTL_IMAGE=$(IMAGE) go test -count=1 -v -timeout 5m -tags interop ./interop

# The documents against the code (DOC-008): docsync, as docs-check.yml runs it.
docs-check: ## Check that the documents agree with the code (docsync)
	@go run github.com/otfabric/docsync@$(DOCSYNC_VERSION) check .

install: build ## Install the built binary to /usr/local/bin
	@echo "Installing $(APP_NAME) to /usr/local/bin"
	@sudo install -m 0755 ./bin/$(APP_NAME) /usr/local/bin/$(APP_NAME)

clean: ## Clean the build artifacts
	@echo "Cleaning build artifacts"
	@rm -f $(APP_NAME)
	@rm -rf $(RELEASE_DIR)
	@rm -rf bin
	@rm -f coverage.out coverage.html
