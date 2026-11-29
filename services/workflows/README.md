# Workflows service

Runs business processes as workflows. A workflow is a black box: callers see only its **inputs** and **outputs**. Inside, it runs a series of **steps**, like a GitHub Actions job. Each step calls an **action** from a Go **adapter**, and the adapters handle integrations (key-value storage today; Postgres, Redis, Cloud Storage, IAP and the identity provider later, in #269).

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

- **References:** values can use `${{ inputs.NAME }}` and `${{ steps.ID.outputs.NAME }}`, for an earlier step only. Nothing else is allowed in `${{ }}`.
- **What's checked at load time:**
  - unknown keys;
  - duplicate step ids;
  - unknown actions;
  - `with` keys the action doesn't have, or required ones that are missing;
  - references to undeclared inputs, later steps, or outputs the action doesn't declare.
- **Failure:** a step that fails fails the run. The steps after it are skipped, and its error is stored on the run.

## Actions

| Action | Inputs | Outputs | What it does |
|---|---|---|---|
| `text/email` | `value` | `value` | Checks it's one email address; trims and lowercases it |
| `text/slug` | `value` | `value` | Lowercase ID of letters, digits and dashes |
| `kv/put` | `key`, `value` | `key` | Stores a value (in memory locally) |
| `kv/get` | `key` | `value`, `found` | Reads a value; `found` is `true` or `false` |
| `database/ping` | | `database`, `user`, `server_version`, `latency_ms` | Connects to `DATABASE_URL` and reports which database answered |

To add an action, add it to an adapter in [`internal/adapter/`](internal/adapter/), declaring its inputs and outputs. An integration adapter picks its backend with an env var, and defaults to a local one (memory, a directory, or a container in `docker-compose.yml`), so `make dev` needs no cloud account. An action's error is stored on the run, so it must not include input values.

The `database-check` workflow runs `database/ping`, to check that the service reaches its database: locally the docker-compose Postgres, and in the cloud the environment's Neon database. Run it with `curl -X POST localhost:8081/v1/workflows/database-check/runs -d '{}'`; a failed run's error says why it couldn't connect, without the URL.

## Runs

Each run, and each of its steps, moves through a state machine, and every move is recorded with its actor, time and reason:

- run: `pending` → `running` → `succeeded`, `failed` or `cancelled`
- step: `pending` → `running` → `succeeded` or `failed`, or `pending` → `skipped`

`WORKFLOW_STORE` picks where runs are kept:

- `memory`, the default: runs are lost when the service stops.
- `postgres`: runs go to `DATABASE_URL`, in the `workflow_runs` and `workflow_transitions` tables. That's the docker-compose Postgres locally (`make up` uses it), and the environment's Neon database in the cloud (#278), whose connection string comes from the `database-url` secret (#183). Local runs never use Neon. While runs are stored in Postgres, `/readyz` fails (503) whenever the database doesn't answer a ping, so a health check sees it isn't ready; `/healthz` still answers while the process is up. The service creates the tables at startup if they're missing; migrations replace that in #177. The first connection waits up to 30 seconds, because Neon takes a moment to wake a database that has scaled to zero. Connection errors never include the URL.

  Its integration tests run only when `TEST_DATABASE_URL` is set, and CI doesn't set it yet, so they skip there. To run them, start Postgres with `make up`, then run `TEST_DATABASE_URL=postgres://app:app@localhost:5432/consultancy?sslmode=disable make test-workflows`.

Runs are synchronous (waiting steps and timers come in #59). Input and output values are never logged. Until requests carry a verified identity (#275, #276), the actor is `unauthenticated`.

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
