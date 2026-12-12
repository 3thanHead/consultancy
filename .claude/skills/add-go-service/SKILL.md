---
name: add-go-service
description: Scaffold a new Go backend service in this monorepo (module, cmd, httpapi, tests, Makefile/CI/compose/Terraform wiring). Use when asked to add, create or scaffold a new service.
---

# Add a Go service

Follow the existing services (`services/workflows` and `services/gateway`). For a service named `<name>` on port `<port>`:

1. **Module**: create `services/<name>/go.mod`:
   ```
   module github.com/3thanHead/consultancy/services/<name>

   go 1.27

   require github.com/3thanHead/consultancy/pkg v0.0.0

   replace github.com/3thanHead/consultancy/pkg => ../../pkg
   ```
   Add `./services/<name>` to the `use` block in `go.work` (keep it sorted).
2. **Entrypoint**: `services/<name>/cmd/<name>/main.go`, which calls `config.Load("<name>", <port>)`, `logging.New` and `server.Run` (see `services/workflows/cmd/workflows/main.go`). The folder under `cmd/` must match the service name, because `make dev` and the Makefile look for it there. The port passed to `config.Load` is the service's only port setting: `make dev` and `make run-<name>` use it, and `PORT` overrides it. A secret the service needs is a `config.SecretString` env var (see "Secrets" in CLAUDE.md), with a local value in `.env.example`.
3. **HTTP layer**: `services/<name>/internal/httpapi/router.go` exposing `NewRouter() http.Handler`, with routes under `/v1/<resource>`, plus `router_test.go`.
   Domain logic goes in `internal/<domain>/`, not in handlers.
   A service with a database owns one Postgres schema, named after it, with migrations in `services/<name>/migrations/` (README, "Database migrations"). Copy how `services/workflows` does it: the `migrations` package, the `migrate` command in `main.go`, and `migrate.Check` at startup. The second service to need a database moves `internal/migrate` and `internal/pgtest` to `pkg/`. `make migrate` finds the folder by itself; in `docker-compose.yml`, add a `<name>-migrate` service like `workflows-migrate`.
4. **Wiring**:
   - `Makefile` and `make dev`: nothing. Both find every `services/<name>` with a `go.mod`.
   - `docker-compose.yml`: add a service block (copy an existing one, change `SERVICE` arg and `PORT`).
   - Terraform: nothing until the service is actually deployed. Then follow the `infra` skill (free tier, cost approval, Cloud Run settings).
   - If a web app needs it: add an upstream to `services/gateway/internal/httpapi/router.go` (`Upstreams` struct + `routes` map), its env var in `services/gateway/cmd/gateway/main.go`, and compose/.env.example.
5. **Verify**: `make test-<name> lint-<name> build-<name>` and then `make ci`. When a web app starts using the service's routes through the gateway, add Playwright tests for that feature with the `playwright-tests` skill.

Ports in use: `grep -h "config.Load(" services/*/cmd/*/main.go` (gateway 8080, workflows 8081). Use the next free port (8082 and up).
