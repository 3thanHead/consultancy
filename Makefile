# Consultancy monorepo task runner.
# Run `make help` to list targets.

SHELL := /bin/bash
.DEFAULT_GOAL := help

# Every Go service: each services/<name> with a go.mod. A new one is picked up
# without editing this file.
SERVICES    := $(patsubst services/%/go.mod,%,$(wildcard services/*/go.mod))
GO_MODULES  := pkg $(addprefix services/,$(SERVICES))
# Static web apps, one npm workspace each (apps/<name>). APP picks the one
# web-dev runs; the other web-* targets run on every app.
APP         ?= site
TF_ENV      ?= dev
TF_DIR      ?= infra/terraform/environments/$(TF_ENV)
TF_ROOTS    := infra/terraform/projects $(wildcard infra/terraform/environments/*)
# The admin project: Terraform's service accounts and state live there, and
# it's the quota project for your calls.
GCP_PROJECT := consultancy-admin-960073
# People impersonate only the read-only planner; applies run in CI. Empty
# (make auth GCP_IMPERSONATE=) means your own login, for the one-time setup.
GCP_IMPERSONATE ?= terraform-plan@$(GCP_PROJECT).iam.gserviceaccount.com

# Security scanners (make security). Locally they run through `go run`, so
# there is nothing to install. CI downloads the same gitleaks release and
# passes GITLEAKS=path: change its version here and in ci.yml (with its
# checksum) together; CI checks they match.
GITLEAKS_VERSION := 8.30.1
GOVULNCHECK_VERSION := 1.11.0
GITLEAKS ?= go run github.com/zricethezav/gitleaks/v8@v$(GITLEAKS_VERSION)

# Load local settings from .env (optional; copy .env.example) and export
# only the variables it defines to every recipe.
ifneq (,$(wildcard .env))
include .env
export $(shell sed -n 's/^\([A-Za-z_][A-Za-z0-9_]*\)=.*/\1/p' .env)
endif

.PHONY: help
help: ## Show this help
	@awk 'BEGIN {FS = ":.*##"; printf "Usage: make <target>\n"} \
	  /^[a-zA-Z0-9_%-]+:.*##/ { printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2 } \
	  /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) }' $(MAKEFILE_LIST)
	@echo ""
	@echo "Services: $(SERVICES)"

##@ Setup

.PHONY: setup auth
setup: go-tidy web-install ## Install all dependencies

# Application-default credentials stay your own login: the tf-* targets pass
# GCP_IMPERSONATE to Terraform as GOOGLE_IMPERSONATE_SERVICE_ACCOUNT, and
# gcloud impersonates through its config.
# Impersonation is tested before it's saved, so a failure leaves gcloud on
# your own login instead of on an account it can't use.
# (On WSL, gcloud prints "gio: Operation not supported" when it can't open a
# browser; open the printed URL yourself.)
auth: ## Sign in to GCP; gcloud and Terraform then act as the read-only Terraform planner
	gcloud auth login --update-adc --quiet
	gcloud auth application-default set-quota-project $(GCP_PROJECT) --quiet
	gcloud config set project $(GCP_PROJECT) --quiet
ifeq ($(GCP_IMPERSONATE),)
	@gcloud config unset auth/impersonate_service_account --quiet 2>/dev/null
	@echo "Signed in as yourself, with no impersonation (one-time setup only)."
else
	@if err=$$(gcloud auth print-access-token --impersonate-service-account=$(GCP_IMPERSONATE) 2>&1 >/dev/null); then \
	  gcloud config set auth/impersonate_service_account $(GCP_IMPERSONATE) --quiet 2>/dev/null; \
	  echo "Signed in. gcloud and Terraform act as $(GCP_IMPERSONATE)."; \
	else \
	  gcloud config unset auth/impersonate_service_account --quiet 2>/dev/null; \
	  echo "Signed in as yourself, but can't impersonate $(GCP_IMPERSONATE)."; \
	  case $$err in \
	    *"Gaia id not found"*) echo "It doesn't exist yet. For the one-time setup (README), run: make auth GCP_IMPERSONATE=" ;; \
	    *PERMISSION_DENIED*) echo "You don't have Token Creator on it. Ask an admin to add you to the admins list in Terraform." ;; \
	    *) echo "$$err" | grep -m1 '^ERROR' ;; \
	  esac; \
	  exit 1; \
	fi
endif

##@ Local dev (no GCP or Docker needed)

.PHONY: dev
dev: ## Run all services + web locally with prefixed logs (Ctrl-C stops all)
	./scripts/dev.sh

##@ Databases (every service's: local Docker Postgres, Neon dev or Neon prod)

# Services with a database: each has its own, named after it, with plain SQL
# migrations in services/<name>/migrations, applied by hand (scripts/db.sh).
DB_SERVICES := $(patsubst services/%/migrations/,%,$(wildcard services/*/migrations/))

.PHONY: db-up db-check db-check-dev db-check-prod migrate migrate-dev migrate-prod
db-up: ## Start only the local Postgres, in Docker
	docker compose up -d --wait postgres

db-check: ## Check the local databases: connection and migrations
	@./scripts/db.sh check local $(DB_SERVICES)

db-check-dev: ## Check the Neon dev databases
	@./scripts/db.sh check dev $(DB_SERVICES)

db-check-prod: ## Check the Neon prod databases
	@./scripts/db.sh check prod $(DB_SERVICES)

migrate: ## Migrate the local databases, creating any that are missing
	@./scripts/db.sh migrate local $(DB_SERVICES)

migrate-dev: ## Migrate the Neon dev databases
	@./scripts/db.sh migrate dev $(DB_SERVICES)

migrate-prod: ## Migrate the Neon prod databases (asks you to confirm)
	@./scripts/db.sh migrate prod $(DB_SERVICES)

##@ Aggregate

.PHONY: build test lint fmt ci
build: go-build web-build ## Build everything
test: go-test web-test ## Run all tests
lint: go-lint web-lint tf-fmt-check ## Lint everything
fmt: go-fmt web-fmt tf-fmt ## Format everything
ci: lint test build tf-validate security ## Run the same checks as CI (end-to-end tests run on release and nightly: make web-e2e)

##@ Go services (all)

.PHONY: go-build go-test go-lint go-fmt go-tidy
go-build: $(addprefix build-,$(SERVICES)) ## Build all service binaries into ./bin

go-test: ## Test all Go modules
	@for m in $(GO_MODULES); do echo "==> test $$m"; (cd $$m && go test -race ./...) || exit 1; done

go-lint: ## gofmt-check, vet (and golangci-lint if installed) all Go modules
	@unformatted=$$(gofmt -l $(GO_MODULES)); \
	  if [ -n "$$unformatted" ]; then echo "gofmt needed:"; echo "$$unformatted"; exit 1; fi
	@for m in $(GO_MODULES); do echo "==> vet $$m"; (cd $$m && go vet ./...) || exit 1; done
	@if command -v golangci-lint >/dev/null; then \
	  for m in $(GO_MODULES); do (cd $$m && golangci-lint run ./...) || exit 1; done; \
	else echo "(golangci-lint not installed, skipping)"; fi

go-fmt: ## Format all Go code
	gofmt -w $(GO_MODULES)

go-tidy: ## Tidy all Go modules and sync the workspace
	@for m in $(GO_MODULES); do (cd $$m && go mod tidy) || exit 1; done
	go work sync

##@ Go services (single), e.g. make run-workflows / make test-gateway

# Note: these pattern rules are intentionally not .PHONY. GNU make skips
# implicit-rule search for phony targets, which would make them no-ops.

run-%: ## Run a service locally on its default port (set in its main.go; PORT=... overrides)
	cd services/$* && go run ./cmd/$*

build-%: ## Build one service binary into ./bin
	cd services/$* && CGO_ENABLED=0 go build -trimpath -o ../../bin/$* ./cmd/$*

test-%: ## Test one service
	cd services/$* && go test -race ./...

lint-%: ## Vet one service
	cd services/$* && go vet ./...

docker-%: ## Build one service's Docker image
	docker build -f services/Dockerfile --build-arg SERVICE=$* -t consultancy/$*:local .

##@ Web apps (apps/) and AI agents (agents/): npm workspaces

.PHONY: web-install web-dev web-build web-test web-lint web-fmt web-e2e web-e2e-install
web-install: ## Install dependencies for every web app and the agents (one lockfile at the root)
	npm ci

web-dev: ## Run one app's Vite dev server (APP=site), proxying /api to the gateway
	npm run dev --workspace apps/$(APP)

web-build: ## Production build of every web app
	npm run build --workspaces --if-present

web-test: ## Run the unit tests of every web app and the agents
	npm test --workspaces --if-present

web-lint: ## ESLint, typecheck and Prettier check for every web app and the agents, and a ticket tag on every Playwright test
	npm run lint --workspaces --if-present
	npm run typecheck --workspaces --if-present
	npm run format:check --workspaces --if-present
	./scripts/e2e-tags.sh

web-fmt: ## Format every web app and the agents with Prettier
	npm run format --workspaces --if-present

web-e2e-install: ## Install the Chromium Playwright drives (once per Playwright version)
	npx playwright install --only-shell chromium

web-e2e: ## Playwright tests of every web app against the local stack (starts it, or reuses `make dev`)
	npx playwright test $(E2E_ARGS)

##@ AI agents (agents/)

# The agent to run, and its options: make agent ARGS="--limit 5"
AGENT ?= consultancy-leads

.PHONY: agent agent-gemini
agent: ## Run one AI agent (AGENT=consultancy-leads ARGS="--help"), with the model set by AGENT_MODEL
	@node agents/src/main.ts $(AGENT) $(ARGS)

agent-gemini: ## The same with the real Gemini Flash-Lite, free, using GEMINI_API_KEY from .env
	@AGENT_MODEL=gemini node agents/src/main.ts $(AGENT) $(ARGS)

##@ Local stack (docker compose)

.PHONY: up down logs
up: db-up migrate ## Start and migrate Postgres, then all services and web
	docker compose up --build -d

down: ## Stop the local stack
	docker compose down

logs: ## Tail local stack logs
	docker compose logs -f

##@ Terraform (TF_ENV=dev by default; TF_DIR=infra/terraform/projects for projects and budget)

.PHONY: tf-init tf-fmt tf-fmt-check tf-validate tf-plan tf-apply
tf-init: ## terraform init
	GOOGLE_IMPERSONATE_SERVICE_ACCOUNT=$(GCP_IMPERSONATE) terraform -chdir=$(TF_DIR) init

tf-fmt: ## Format Terraform files
	terraform fmt -recursive infra/terraform

tf-fmt-check: ## Check Terraform formatting
	terraform fmt -recursive -check infra/terraform

tf-validate: ## Validate every Terraform root without a backend
	@for d in $(TF_ROOTS); do \
		terraform -chdir=$$d init -backend=false -input=false >/dev/null && \
		terraform -chdir=$$d validate || exit 1; \
	done

tf-plan: ## terraform plan, as the read-only planner (it can't lock state)
	GOOGLE_IMPERSONATE_SERVICE_ACCOUNT=$(GCP_IMPERSONATE) terraform -chdir=$(TF_DIR) plan -lock=false

tf-apply: ## terraform apply: one-time setup only, with GCP_IMPERSONATE= (CI applies everything else)
	GOOGLE_IMPERSONATE_SERVICE_ACCOUNT=$(GCP_IMPERSONATE) terraform -chdir=$(TF_DIR) apply

##@ Security

.PHONY: security secrets-scan go-vulncheck web-audit
security: secrets-scan go-vulncheck web-audit ## Run every security scan (same as the CI Security scan job)

secrets-scan: ## Scan the git history for committed secrets (gitleaks)
	$(GITLEAKS) git --redact --no-banner --verbose .

go-vulncheck: ## Check Go modules and the Go version for known vulnerabilities the code calls
	@for m in $(GO_MODULES); do echo "==> govulncheck $$m"; (cd $$m && go run golang.org/x/vuln/cmd/govulncheck@v$(GOVULNCHECK_VERSION) ./...) || exit 1; done

web-audit: ## Check web dependencies for known high or critical vulnerabilities
	npm audit --audit-level=high

##@ Housekeeping

.PHONY: clean
clean: ## Remove build artifacts
	rm -rf bin apps/*/dist apps/*/coverage agents/coverage
