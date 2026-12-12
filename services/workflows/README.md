# Workflows service

Runs business processes as workflows. A workflow is a black box: callers see only its **inputs** and **outputs**. Inside, it runs a series of **steps**, like a GitHub Actions job. A step calls an **action** from a Go **adapter**, calls a **Go script**, or runs a **Bash script**. The adapters handle integrations (key-value storage and the database today; Redis, Cloud Storage, IAP and the identity provider later, in #269). A workflow can also run on a **schedule**.

## Writing a workflow

Workflows are YAML files named `*.yml` in [`templates/`](templates/), built into the binary. The service loads and checks every file at startup, and won't start if one is invalid; the error names the file and each problem. The example is [`client-intake.yml`](templates/client-intake.yml).

```yaml
name: client-intake            # lowercase letters, digits and dashes; the API path
description: Check a new client's intake details and save them.

inputs:                        # what the caller passes; all values are strings
  email:
    description: The client's contact email.
    required: true             # the run is rejected without it
  company:
    description: The client's company.
    default: independent       # used when the caller leaves it out

steps:                         # run in order
  - id: email                  # unique; later steps refer to it
    name: Check and normalize the email
    uses: text/email           # adapter/action
    with:                      # the action's inputs
      value: ${{ inputs.email }}

  - id: save
    uses: kv/put
    with:
      key: intake/${{ steps.email.outputs.value }}
      value: ${{ inputs.company }}

outputs:                       # what the run returns
  intake_key:
    description: Where the intake was saved.
    value: ${{ steps.save.outputs.key }}
```

- **References:** values in `with`, `env` and the workflow's `outputs` can use `${{ inputs.NAME }}` and `${{ steps.ID.outputs.NAME }}`, for an earlier step only. Nothing else is allowed in `${{ }}`.
- **What's checked at load time:**
  - unknown keys;
  - duplicate step ids;
  - unknown actions;
  - `with` keys the action doesn't have, or required ones that are missing;
  - references to undeclared inputs, later steps, or outputs the action doesn't declare.
- **Failure:** a step that fails fails the run. The steps after it are skipped, and its error is stored on the run.


## Kinds of step

A step does one of three things:

| Step | Use it for | Example |
|---|---|---|
| `uses: adapter/action` | An integration with a backend (storage, a database, an identity provider) | `uses: kv/put` |
| `uses: go/<name>` | Logic too big for a line of YAML, written as a Go script | `uses: go/time-limit` |
| `run:` | A short Bash script: calling an HTTP API with `curl`, reshaping JSON with `jq`, a quick check | see below |

Any step can set `timeout` (a Go duration such as `30s` or `5m`, up to `1h`; the default is `1m`). A step that runs past it fails with "the step took longer than its timeout".

### Bash steps (`run`)

```yaml
  - id: request
    run: |
      curl -fsS -o /dev/null -w 'status=%{http_code}\n' "$URL" >> "$WORKFLOW_OUTPUT"
    env:                       # the script's values, as environment variables
      URL: ${{ inputs.url }}
    outputs: [status]          # what the script returns; later steps use steps.request.outputs.status
    timeout: 15s
```

- **Values come in through `env` only.** `${{ }}` works in `env` values, but not inside the script: it's rejected at load time, because pasting an input into the script would let the input change what the script runs. Use `"$NAME"`, quoted.
- **Outputs:** write `name=value` lines to the file named by `$WORKFLOW_OUTPUT`. A later line for a name replaces an earlier one. The script must write every output it lists, and nothing else.
- **What the script sees:** `PATH`, `HOME` and `TMPDIR` (a new temporary directory, also the working directory, deleted afterwards), `WORKFLOW_OUTPUT`, and its `env`. Not the service's own environment, so no secrets such as `DATABASE_URL`.
- **Failure:** Bash runs with `-e -o pipefail`, so the first failing command fails the step. The error is the exit status and the last line the script wrote to stderr, so don't print input values to stderr. Stdout is discarded.
- **Timeout and cancel:** the script and any processes it started are killed.
- **Where it runs:** locally with your own `bash`. The workflows image is Alpine with Bash, curl and jq (the `scripts` target in [`services/Dockerfile`](../Dockerfile)); other services keep the distroless image.

### Go scripts (`uses: go/<name>`)

A Go script is one file in [`scripts/`](scripts/) that adds itself from `init`. It's compiled into the service, so it runs the same locally and in the cloud, and CI builds and tests it. Like an action, it declares its inputs and outputs, and steps are checked against them when the workflows load. [`time_limit.go`](scripts/time_limit.go) is an example:

```go
func init() {
	add("time-limit", Script{
		Description: "Fails unless seconds is at most limit.",
		Inputs: map[string]adapter.Input{
			"seconds": {Required: true},
			"limit":   {Required: true},
		},
		Outputs: []string{"seconds"},
		Run: func(ctx context.Context, in map[string]string) (map[string]string, error) {
			// ...
		},
	})
}
```

Its error is stored on the run, so it must not include input values. Put a test next to it in `scripts_test.go`. When a script grows into an integration with its own backend, move it to an adapter.

## Schedules

A workflow can run on its own at set times:

```yaml
schedule:
  - cron: "*/15 * * * *"       # minute hour day-of-month month day-of-week, in UTC
    inputs: {url: http://localhost:8080/healthz}   # fixed values; defaults fill the rest
  - cron: "0 9 * * 1-5"        # 09:00 UTC on weekdays
```

- **Cron:** five fields, each `*`, a number, a range (`1-5`), a step (`*/15`, `0-30/5`) or a list of those (`1,15`). Day of week is 0–7, with 0 and 7 both Sunday. Names such as `MON` aren't supported. When both the day of month and the day of week are set, either one matching is enough, as in standard cron.
- **Checked at load time:** the cron expression, and the inputs, which must include every required input and nothing the workflow doesn't declare. `${{ }}` isn't allowed in them.
- **Runs:** each is an ordinary run, with actor `schedule`. If an entry's last run is still going when it's due again, that time is skipped, and a warning is logged.
- **Where it runs:** `WORKFLOW_SCHEDULE=on`, the default, runs the schedules inside the service, which suits a local process. `off` turns them off. In the cloud, Cloud Run scales to zero, so a schedule inside the service wouldn't fire. There, Cloud Scheduler will call the run endpoint instead, within its 3 free jobs, once the service runs on Cloud Run (#29), and the service will run with `off`.
- **Shutting down** stops the schedule, cancels the scheduled runs in progress, and waits until they're recorded as cancelled.

The [`service-check`](templates/service-check.yml) workflow uses all three kinds of step and a schedule. Every 15 minutes it requests the workflows service's own `/readyz` with `curl`, and checks with `go/time-limit` that it answered within 2 seconds. Run it by hand against another service with:

```bash
curl -X POST localhost:8081/v1/workflows/service-check/runs -d '{"inputs": {"url": "http://localhost:8080/healthz"}}'
```
## Actions

| Action | Inputs | Outputs | What it does |
|---|---|---|---|
| `text/email` | `value` | `value` | Checks it's one email address; trims and lowercases it |
| `text/slug` | `value` | `value` | Lowercase ID of letters, digits and dashes |
| `kv/put` | `key`, `value` | `key` | Stores a value (in memory locally) |
| `kv/get` | `key` | `value`, `found` | Reads a value; `found` is `true` or `false` |
| `database/ping` | | `database`, `user`, `server_version`, `latency_ms` | Connects to `DATABASE_URL` and reports which database answered |
| `go/time-limit` | `seconds`, `limit` | `seconds` | Fails unless `seconds` is at most `limit` (a Go script) |

To add an action, add it to an adapter in [`internal/adapter/`](internal/adapter/), declaring its inputs and outputs. An integration adapter picks its backend with an env var, and defaults to a local one (memory, a directory, or a container in `docker-compose.yml`), so `make dev` needs no cloud account. An action's error is stored on the run, so it must not include input values.

The `database-check` workflow runs `database/ping`, to check that the service reaches its database: locally the docker-compose Postgres, and in the cloud the environment's Neon database. Run it with `curl -X POST localhost:8081/v1/workflows/database-check/runs -d '{}'`; a failed run's error says why it couldn't connect, without the URL.

## Runs

Each run, and each of its steps, moves through a state machine, and every move is recorded with its actor, time and reason:

- run: `pending` → `running` → `succeeded`, `failed` or `cancelled`
- step: `pending` → `running` → `succeeded` or `failed`, or `pending` → `skipped`

`WORKFLOW_STORE` picks where runs are kept:

- `memory`, the default: runs are lost when the service stops.
- `postgres`: runs go to `DATABASE_URL`, in the `workflow_runs` and `workflow_transitions` tables of the `workflows` schema. That's the docker-compose Postgres locally (`make up` uses it), and the environment's Neon database in the cloud (#278), whose connection string comes from the `database-url` secret (#183). Local runs never use Neon. While runs are stored in Postgres, `/readyz` fails (503) whenever the database doesn't answer a ping, so a health check sees it isn't ready; `/healthz` still answers while the process is up. The service doesn't create its tables: run `make migrate-workflows` first (`make up` does it for you). It refuses to start on a database that is behind its migrations, and says which version it found. The first connection waits up to 30 seconds, because Neon takes a moment to wake a database that has scaled to zero. Connection errors never include the URL.

  Its integration tests run only when `TEST_DATABASE_URL` is set, as in CI. Each test gets its own new database, dropped when it ends. To run them, start Postgres with `make up`, then run `TEST_DATABASE_URL=postgres://app:app@localhost:5432/consultancy?sslmode=disable make test-workflows`.

### Migrations

The service owns the `workflows` Postgres schema. Its migrations are the SQL files in [`migrations/`](migrations/), run with goose; see "Database migrations" in the [main README](../../README.md#database-migrations).

Runs are synchronous (waiting steps and timers come in #59). Input and output values are never logged. Each finished run is logged as `workflow run finished` with its id, which is how to find a scheduled run until runs can be listed. Until requests carry a verified identity (#275, #276), the actor is `unauthenticated`.

## API

Through the gateway, under `/api`:

| Request | Returns |
|---|---|
| `GET /v1/workflows` | Each workflow's name, description, inputs and outputs |
| `GET /v1/workflows/{name}` | One workflow, with its steps |
| `POST /v1/workflows/{name}/runs` with `{"inputs": {"NAME": "value"}}` | `201` with the finished run (a failed run is still `201`, with `"status": "failed"`); `400` for bad inputs; `404` for an unknown workflow |
| `GET /v1/workflows/runs/{id}` | The run: status, steps, outputs and history |

```bash
curl -X POST localhost:8080/api/v1/workflows/client-intake/runs \
  -d '{"inputs": {"name": "Ada", "email": "ada@example.com"}}'
```
