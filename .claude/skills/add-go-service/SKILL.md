---
name: add-go-service
description: Scaffold a new Go backend service in this monorepo (module, cmd, httpapi, tests, Makefile/CI/compose/Terraform wiring). Use when asked to add, create or scaffold a new service.
---

# Add a Go service

Follow the existing services (`services/leads` is the simplest reference). For a service named `<name>` on port `<port>`:

1. **Module**: create `services/<name>/go.mod`:
   ```
   module github.com/3thanHead/auto-consultant/services/<name>

   go 1.27

   require github.com/3thanHead/auto-consultant/pkg v0.0.0

   replace github.com/3thanHead/auto-consultant/pkg => ../../pkg
   ```
   Add `./services/<name>` to the `use` block in `go.work` (keep it sorted).
2. **Entrypoint**: `services/<name>/cmd/<name>/main.go`, which calls `config.Load("<name>", <port>)`, `logging.New`, `server.Run`. Copy from leads.
3. **HTTP layer**: `services/<name>/internal/httpapi/router.go` exposing `NewRouter() http.Handler`, with routes under `/v1/<resource>`, plus `router_test.go`.
   Domain logic goes in `internal/<domain>/`, not in handlers.
4. **Wiring**:
   - `Makefile`: append to `SERVICES` and add `PORT_<name> := <port>`.
   - `docker-compose.yml`: add a service block (copy an existing one, change `SERVICE` arg and `PORT`).
   - `infra/terraform/environments/dev/variables.tf`: add to the `backend_services` default set (and to the gateway `env` in `main.tf` if it is routed). Follow the `infra` skill, which covers free-tier limits and cost approval.
   - If the web app needs it: add an upstream to `services/gateway/internal/httpapi/router.go` (`Upstreams` struct + `routes` map), its env var in `services/gateway/cmd/gateway/main.go`, and compose/.env.example.
5. **Verify**: `make test-<name> lint-<name> build-<name>` and then `make ci`.

Ports in use: gateway 8080, leads 8081, scheduling 8082, contracts 8083.
