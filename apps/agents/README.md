# agents

Every AI agent on the platform, built with Google's [Agent Development Kit (ADK) for Go](https://github.com/google/adk-go). One service runs them all, on port 8083. Each agent is its own package in [`internal/agents/`](internal/agents/), and the service lists and runs them over HTTP. It's internal only: the gateway doesn't route to it.

| Agent | What it does |
|---|---|
| [`hello`](internal/agents/hello/hello.go) | Greets whoever writes to it. The hello-world agent. |
| [`leads`](internal/agents/leads/leads.go) | From a brief, searches the web for companies that would buy our services ([`docs/services.md`](../../docs/services.md)), reads their websites, and saves good fits to the lead service as unreviewed leads (#87). |

## Run it

```sh
make run-agents     # or make dev, which starts every service
curl -s localhost:8083/v1/agents
curl -s localhost:8083/v1/agents/hello/runs -d '{"message": "Hi, I am Ada"}'
```

| Route | Does |
|---|---|
| `GET /v1/agents` | Lists the agents: `{"agents": [{"name", "description"}]}` |
| `POST /v1/agents/{name}/runs` | Runs one agent. The body is the agent's input, a JSON object; the reply is `{"agent", "output"}`. 404 for an unknown agent, 400 for bad input, 502 if the run fails. A run may take up to 10 minutes. |

## The leads agent

Give it a brief, and it finds the companies:

```sh
curl -s localhost:8083/v1/agents/leads/runs -d '{
  "criteria": "Trades and field-service businesses, 10 to 200 staff, still scheduling by phone",
  "location": "Boise, Idaho",
  "max_leads": 5,
  "dry_run": true
}'
```

| Input | Every field is optional |
|---|---|
| `criteria` | Who to look for, in plain words |
| `location` | Where |
| `industries` | Up to 10, such as `["plumbing", "HVAC"]` |
| `services` | Only find leads for these services, named as in `services.md` |
| `max_leads` | 1 to 10, default 5 |
| `companies` | Up to 10 to check first, each a `name` and a `website` |
| `dry_run` | Find and report leads, but save none and leave the lead service alone |

### What it works from

On every run it reads the consultancy's own docs, from the repo's `docs/` folder: [`services.md`](../../docs/services.md) (what we sell, who it's for, and the signs a business needs each service), [`business-process.md`](../../docs/business-process.md) and [`system-architecture.md`](../../docs/system-architecture.md). **Edit `services.md` to change who it looks for.** Each `##` heading there is a service, and every lead names the one it matched. The service finds `docs/` by walking up to the repo root; `AGENTS_DOCS_DIR` points it elsewhere (docker compose mounts it at `/docs`), and `LEADS_DOCS` changes the list. It won't start without `services.md`.

### The harness

The agent is an ADK `llmagent` with three tools, in [`harness.go`](internal/agents/leads/harness.go). Its prompts are Markdown files in [`prompts/`](internal/agents/leads/prompts/), not code: `instruction.md` (how to work and the rules, followed by the docs), `brief.md` (a run's first message, from its input), `search.md` (the search request) and `tools/` (what each tool tells the model it does). Edit them to change how it works; the descriptions of each tool's arguments stay with the code, next to the fields they describe. ADK's runner does the loop: it asks the model, runs the tools the model calls, gives it the results, and repeats until the model answers in text.

| Tool | Does |
|---|---|
| `search_web` | Searches Google through Gemini's built-in search tool ([`search.go`](internal/agents/leads/search.go)), and returns the businesses it found and the pages they came from |
| `read_website` | Reads one page of a company's site as text, with emails and phone numbers removed, and says if the company is already a lead (then it doesn't read the page at all) |
| `save_lead` | Saves a company as a lead with source `research_agent`, stage `new`, and the service, the reasons, the evidence and the brief in its notes. Staff accept or decline it on the lead dashboard |

The model decides where to look and who fits; the tools enforce the rules in code, so a model that ignores its instruction, or a web page that tries to give it new ones, can't break them:

- A lead needs its website read in this run, a service from `services.md` (and from `services`, if the run gives them), and a domain that isn't a lead already or saved twice.
- No more than `max_leads`. Each run also has a budget of 30 model requests, 5 searches and 25 page reads ([`DefaultLimits`](internal/agents/leads/harness.go)); when the model requests run out, the run ends.
- Pages are read only where robots.txt allows `ConsultancyLeadsBot`, and never from addresses inside our network (loopback, private ranges, the cloud metadata server).

The output lists the `leads` (each with `name`, `website`, `domain`, `service`, `why_it_fits`, `evidence`, and an `outcome` of `added`, or `candidate` with `dry_run`), the agent's `summary` for staff (what it searched and who it passed over), `usage`, and `stopped` if the run ended early: its budget, the daily model cap or a model error. Leads saved before then are kept. It needs the lead service (`LEAD_URL`) unless `dry_run` is set.

## The model

Every agent uses the same model, picked by `AGENTS_MODEL`:

- `fake` (the default): answers without a key or network. It repeats your message to `hello`. It never calls tools, so a `leads` run finds nothing and says so. `make dev` and `make ci` use it, and the tests use it or a scripted model.
- `gemini`: Gemini through the Gemini API, with `GEMINI_API_KEY` (a secret) and `GEMINI_MODEL` (default `gemini-3.1-flash-lite`). Use a key from a Google project with **no billing account**, so it can't leave the free tier (#521).

```sh
AGENTS_MODEL=gemini GEMINI_API_KEY=... make run-agents
```

`AGENTS_MAX_REQUESTS_PER_MINUTE` (default 10) and `AGENTS_MAX_REQUESTS_PER_DAY` (default 400) cap model calls from all agents together; keep them below the project's limits in AI Studio. A call over the minute cap waits for a slot; over the day cap it fails until midnight Pacific, and a leads run stops, keeping the leads it saved. The counts are per instance and start again on restart; shared caps come with #521. A leads run makes up to 35 model calls (30 of its own and 5 searches), so the defaults allow about 11 full runs a day.

## Add an agent

1. Create `internal/agents/<name>/<name>.go`, with its prompts as Markdown files in `internal/agents/<name>/prompts/`, loaded by a `prompts.go` like [hello's](internal/agents/hello/prompts.go) (`//go:embed prompts` and `agents.MustLoadPrompts`). Each prompt is a Go template (`{{.Field}}`, and `{{join .List "; "}}`); keep prompt text out of Go code. Then in `<name>.go`, write a type that implements [`agents.Agent`](internal/agents/agent.go): `Info()` and `Run(ctx, input)`. Decode the input with `agents.DecodeInput` and return `agents.Invalid(...)` for bad input. Build the model part with ADK (`llmagent`) and run it with `agents.NewRunner` and `agents.RunText`, as [`hello`](internal/agents/hello/hello.go) does; give it tools (`functiontool.New`) when it needs to act in the system, as the [leads harness](internal/agents/leads/harness.go) does, and check every rule inside the tools.
2. Add it to the `agents.NewRegistry` call in [`cmd/agents/main.go`](cmd/agents/main.go).
3. Test it with `models.Fake{}` or a scripted model, as the leads tests do. Tests never call Gemini or the web.
4. Add it to the table above.
