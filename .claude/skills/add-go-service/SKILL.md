---
name: add-go-service
description: Scaffold a new Go backend service in this monorepo (module, cmd, httpapi, tests, Makefile/CI/compose/Terraform wiring). Use when asked to add, create or scaffold a new service.
---

# Add a Go service

Go services live in `apps/<name>/` next to the web apps (a `go.mod` marks a service), and names are unique across `apps/`. Follow the existing services (`apps/workflows` and `apps/gateway`). Whether a new service is needed at all, and its data store, are the owner's decisions: ask with the `architecture-decisions` skill first. For a service named `<name>` on port `<port>`:

1. **Module**: create `apps/<name>/go.mod`:
   ```
   module github.com/3thanHead/consultancy/apps/<name>

   go 1.27

   require github.com/3thanHead/consultancy/packages/go v0.0.0

   replace github.com/3thanHead/consultancy/packages/go => ../../packages/go
   ```
   Add `./apps/<name>` to the `use` block in `go.work` (keep it sorted).
2. **Entrypoint**: `apps/<name>/cmd/<name>/main.go`, which calls `config.Load("<name>", <port>)`, `logging.New` and `server.Run` (see `apps/workflows/cmd/workflows/main.go`). The folder under `cmd/` must match the service name, because `make dev` and the Makefile look for it there. The port passed to `config.Load` is the service's only port setting: `make dev` and `make run-<name>` use it, and `PORT` overrides it. A secret the service needs is a `config.SecretString` env var (see "Secrets" in CLAUDE.md), with a local value in `.env.example`.
3. **HTTP layer**: `apps/<name>/internal/httpapi/router.go` exposing `NewRouter() http.Handler`, with routes under `/v1/<resource>`, plus `router_test.go`.
   Domain logic goes in `internal/<domain>/`, not in handlers.
   A service with a database gets its own, named after it, with plain SQL migrations in `apps/<name>/migrations/` that `make migrate` finds by itself (README, "Migrations"). Nothing applies them for you: ask the owner whether to migrate local or dev (`github-review` skill, step 7). Follow `apps/lead`: a store interface with a memory default and a Postgres version, picked by `<NAME>_STORE`, and one set of tests run on both.
4. **Wiring**:
   - `Makefile` and `make dev`: nothing. Both find every `apps/<name>` with a `go.mod`.
   - `docker-compose.yml`: add a service block (copy an existing one, change `SERVICE` arg and `PORT`).
   - Terraform: nothing until the service is actually deployed. Then follow the `infra` skill (free tier, cost approval, Cloud Run settings).
   - If a web app needs it: add an upstream to `apps/gateway/internal/httpapi/router.go` (`Upstreams` struct + `routes` map), its env var in `apps/gateway/cmd/gateway/main.go`, and compose/.env.example.
5. **Verify**: `make test-<name> lint-<name> build-<name>` and then `make ci`. When a web app starts using the service's routes through the gateway, add Playwright tests for that feature with the `playwright-tests` skill.

Ports in use: `grep -h "config.Load(" apps/*/cmd/*/main.go` (gateway 8080, workflows 8081, lead 8082). Use the next free port (8083 and up).
