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
2. **Entrypoint**: `services/<name>/cmd/<name>/main.go`, which calls `config.Load("<name>", <port>)`, `logging.New`, `server.Run` (see `services/workflows/cmd/workflows/main.go`). A secret the service needs is a `config.SecretString` env var (see "Secrets" in CLAUDE.md), with a local value in `.env.example`.
3. **HTTP layer**: `services/<name>/internal/httpapi/router.go` exposing `NewRouter() http.Handler`, with routes under `/v1/<resource>`, plus `router_test.go`.
   Domain logic goes in `internal/<domain>/`, not in handlers.
4. **Wiring**:
   - `Makefile`: append to `SERVICES` and add `PORT_<name> := <port>`.
   - `docker-compose.yml`: add a service block (copy an existing one, change `SERVICE` arg and `PORT`).
   - Terraform: nothing until the service is actually deployed. Then follow the `infra` skill (free tier, cost approval, Cloud Run settings).
   - If the web app needs it: add an upstream to `services/gateway/internal/httpapi/router.go` (`Upstreams` struct + `routes` map), its env var in `services/gateway/cmd/gateway/main.go`, and compose/.env.example.
5. **Verify**: `make test-<name> lint-<name> build-<name>` and then `make ci`. When a web app starts using the service's routes through the gateway, add Playwright tests for that feature with the `playwright-tests` skill.

Ports in use: gateway 8080, workflows 8081. Use the next free port (8082 and up).
