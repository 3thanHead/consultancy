---
name: run-checks
description: Run the project's lint/test/build checks (the same as CI) and fix failures. Use before committing, when asked to verify changes, or when CI fails.
---

# Run checks

Run `make ci` from the repo root. It runs, in order:

- `make lint`: gofmt check + `go vet` (+ golangci-lint if installed), ESLint + `tsc` + Prettier check, `terraform fmt -check`
- `make test`: `go test -race` for every Go module, Vitest for web
- `make web-e2e`: Playwright tests of every web app against the local stack. Not part of `make ci` or PR CI (they run nightly and on releases), so run it yourself when a change touches a user-facing feature. For a failing or missing end-to-end test, see the `playwright-tests` skill.
- `make build`: Go binaries into `./bin`, Vite production build
- `make tf-validate`: Terraform init (no backend) + validate

Narrow down with per-area targets when iterating: `make test-<service>`, `make go-lint`, `make web-test`, `make tf-validate`.

Fixing:

- Formatting failures: run `make fmt` (gofmt, Prettier, terraform fmt) and re-check.
- Don't disable lint rules or skip tests to get green; fix the underlying issue or ask.

CI (`.github/workflows/ci.yml`) runs the same Make targets in three jobs: go, web, terraform.
