# agents

Every AI agent on the platform, built with Google's [Agent Development Kit (ADK) for Go](https://github.com/google/adk-go). One service runs them all, on port 8083. Each agent is its own package in [`internal/agents/`](internal/agents/), and the service lists and runs them over HTTP. It's internal: staff reach it only through the gateway (`/api/v1/agents`, staff only), from the agents chat app, [`apps/agents-web`](../agents-web/).

| Agent | What it does |
|---|---|
| [`hello`](internal/agents/hello/hello.go) | Greets whoever writes to it. The hello-world agent. |
| [`leads`](internal/agents/leads/leads.go) | From a brief, searches the web for companies that would buy our services ([`docs/services.md`](../../docs/services.md)), reads their websites, and saves good fits to the lead service as unreviewed leads (#87). |
| [`images`](internal/agents/images/images.go) | Makes a picture for a social post from a prompt staff write, with a ComfyUI workflow (FLUX 3 Image Klein on the home lab), and keeps it in storage, marked AI-generated, for review with its post (#332). |

## Run it

```sh
make run-agents     # or make dev, which starts every service
curl -s localhost:8083/v1/agents
curl -s localhost:8083/v1/agents/hello/runs -d '{"message": "Hi, I am Ada"}'
```

| Route | Does |
|---|---|
| `GET /v1/agents` | Lists the agents: `{"agents": [{"name", "description", "input"}]}`, where `input` is the JSON Schema of the agent's input (`agentkit.InputSchema`) |
| `POST /v1/agents/{name}/runs` | Runs one agent. The body is the agent's input, a JSON object; the reply is `{"agent", "output"}`. 404 for an unknown agent, 400 for bad input, 502 if the run fails. A run may take up to 10 minutes. |
| `POST /v1/agents/{name}/runs?stream=true` | The same run, as plain text while it happens (see "Watch a run") |
| `POST /v1/agents/{name}/runs?stream=events` | The same run, as JSON lines while it happens, for a program such as the agents chat app (see "Watch a run") |
| `POST /v1/agents/{name}/runs?session=<id>` | Adds the run's tokens to a session (see "Token usage"); works with every `stream` value. 400 unless the id is 8 to 64 letters, digits or dashes |
| `GET /v1/agents/files/{key}` | A file an agent kept, such as a picture from `images`, by its storage key. Pictures and clips show in the browser; anything else downloads. 404 for a missing file or a bad key |

### Watch a run

A local model can take minutes, so add `?stream=true` to see the run as it happens, and `-N` so curl doesn't hold the text back:

```sh
curl -sSN "localhost:8083/v1/agents/leads/runs?stream=true" -d '{"criteria": "Plumbers who book by phone", "location": "Boise, Idaho", "max_leads": 1, "dry_run": true}'
```

```
[thinking]
First, perform the search for plumbing and HVAC companies in Boise. ...
[search_web] {"query":"plumbing companies in Boise, Idaho"}
[search_web] found 9 companies
[read_website] {"url":"https://acmeplumbing.example"}
[read_website] read acmeplumbing.example: online booking no
...
[answer]
Searched plumbers in Boise, Idaho; read 6 sites; saved 1 lead.
[output]
{ the run's output, as JSON }
```

Tokens are sent as the model writes them: its thinking (if the model shows it), each tool call, its answer, then the output. It's for reading in a terminal. A program leaves `stream` out and gets JSON with a status code, or uses `?stream=events`: one JSON object a line, each with a `type`: `thinking` and `answer` (with `text`), `tool_call` (`tool`, `args`), `tool_result` (`tool`, and `error` if it failed, or a short `note` for staff when the tool gives one, such as `read acme.com: online booking no`), `usage` (`usage`, after each model call: see "Token usage"), then `output` (`output`) or `error` (`error`). A run refused before it starts gets its status code and `{"error"}`, as without streaming. Once text has been sent the status is already 200, so a run that fails after that ends with an `[error]` line. Control characters are removed, because the model can repeat what a web page says.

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
| `criteria` | Who to look for, in plain words. What a website can show (the trade, booking by phone) is checked on each site; what it rarely says ("older patients", "a small team") is a hint, and a company is passed over for it only when its site goes against it |
| `location` | Where |
| `industries` | Up to 10, such as `["plumbing", "HVAC"]` |
| `services` | Only find leads for these services, named as in `services.md` |
| `max_leads` | 1 to 10, default 5 |
| `companies` | Up to 10 to check first, each a `name` and a `website` |
| `dry_run` | Find and report leads, but save none and leave the lead service alone |
| `thinking` | How much the model thinks before each step: `off` (the default), `low`, `medium` or `high`. `gpt-oss-20b` can't turn thinking fully off: with `off` it still writes a short note before each step. `gpt-6-luna` takes every level |

Thinking is off by default because on a local model it's most of a run's time: one search in Boise took about 5 minutes with it. The tools make up for it by asking for the decision in steps (the quote, what goes against the brief, then the service), which the code checks. Checked by hand on 2026-12-20 with `qwen3:14b` and the brief "plumbers that still book by phone": in Portland, Oregon, it saved the one plumber whose site only says to call, in both runs, and passed on the four with online booking and one with an empty site. Results still vary between runs: in Denver, Colorado, one run saved nobody and another saved two HVAC companies on quotes that show no need ("We Design, Build & Optimize HVAC/R Systems"). With `gpt-oss-20b` (the same brief, 7 runs on 2026-12-20), it saved the same Portland plumber in both runs and rightly saved nobody in one Boise run, but saved a Denver company whose quote says "Schedule Here", and 2 runs stopped on a tool call Ollama couldn't read (see "The model"). Read the quote before you act on a lead.

### What it works from

On every run it reads what we sell from the repo's `docs/` folder: [`services.md`](../../docs/services.md) (what we sell, who it's for, and the signs a business needs each service). It used to read `business-process.md` and `system-architecture.md` too, but most of that has nothing to do with choosing a lead, and `qwen3:14b` chose worse with them: a wrong company in 2 of 3 runs of one search in Boise, against none in 3 without them. `AGENTS_DOCS` can add them back. **Edit `services.md` to change who it looks for.** Each `##` heading there is a service, and every lead names the one it matched. The service finds `docs/` by walking up to the repo root; `AGENTS_DOCS_DIR` points it elsewhere (docker compose mounts it at `/docs`), and `AGENTS_DOCS` changes the list. It won't start without `services.md`.

### The harness

The agent is an ADK `llmagent` with four tools, in [`harness.go`](internal/agents/leads/harness.go). Its prompts are Markdown files in [`prompts/`](internal/agents/leads/prompts/), not code: `instruction.md` (how to work and the rules, followed by the docs), `brief.md` (a run's first message, from its input), `search.md` (the search request) and `tools/` (what each tool tells the model it does). Edit them to change how it works; the descriptions of each tool's arguments stay with the code, next to the fields they describe. ADK's runner does the loop: it asks the model, runs the tools the model calls, gives it the results, and repeats until the model answers in text.

| Tool | Does |
|---|---|
| `search_web` | Searches for one kind of business in one place ("accountants in Bristol") with the searcher `AGENTS_SEARCH` picks (see "Web search"), and returns the businesses it found and their websites |
| `read_website` | Reads one page of a company's site as text, with emails and phone numbers removed, and says if customers can book online (from its buttons and the booking services it loads, [`booking.go`](internal/webpage/booking.go)) and if the company is already a lead (then it doesn't read the page at all). It refuses a known directory or review site without spending a page |
| `save_lead` | Saves a company as a lead with source `research_agent`, stage `new`, and the service, the words on its site that show the need, the reasons, the evidence and the brief in its notes. Staff accept or decline it on the lead dashboard |
| `pass_company` | Passes on a company that isn't a fit, with the reason |

The model decides where to look and who fits; the tools enforce the rules in code, so a model that ignores its instruction, or a web page that tries to give it new ones, can't break them:

- A lead needs its website read in this run, a service from `services.md` (and from `services`, if the run gives them), and a domain that isn't a lead already or saved twice.
- A lead needs a quote that is on the pages the agent read, and nothing on them against the brief. `save_lead` refuses a quote it can't find there.
- Every company it reads needs a decision, `save_lead` or `pass_company`, before it can read the next one ([`decide.go`](internal/agents/leads/decide.go)). Without this, a model that isn't thinking read every site and then left out the one that fit. A model often decides to pass in its thinking and then only calls `read_website` for the next company: `read_website` takes an optional `pass_reason`, which passes the company waiting for a decision and reads the next page in one call (#570), instead of a refusal and up to three retries, each a model call. Saving still takes `save_lead`. A page is read once; asking again doesn't use a page read.
- A search run twice, or one the searcher can't use, doesn't use a search: the model is sent back to the companies it found, or told how to ask instead ("dentist office Columbus Ohio" gets "try \"dentists in Columbus Ohio\"").
- A model that ends its turn with an empty reply partway through (a small model sometimes does) is asked once to carry on, naming the company it hasn't decided on. If it ends empty again, `stopped` says so.
- No more than `max_leads`. Each run also has a budget of 30 model requests, 5 searches and 25 page reads ([`DefaultLimits`](internal/agents/leads/harness.go)); when the model requests run out, the run ends.
- Pages are read only where robots.txt allows `ConsultancyBot`, and never from addresses inside our network (loopback, private ranges, the cloud metadata server).

The output lists the `leads` (each with `name`, `website`, `domain`, `service`, `quote`, `why_it_fits`, `evidence`, and an `outcome` of `added`, or `candidate` with `dry_run`), `passed_over` (each company it read and didn't save, or couldn't read, with the reason), the agent's short `summary` for staff, `usage`, and `stopped` if the run ended early: its budget, the daily model cap, a model error, or a model that stopped without finishing twice. Leads saved before then are kept. It needs the lead service (`LEAD_URL`) unless `dry_run` is set.

## The image agent

`images` makes pictures for social posts. Staff write the prompt and pick a use; no model writes it, so the agent is a workflow in Go with no model call. It runs the use's ComfyUI workflow, stores each picture with the shared storage package ([`packages/go/storage`](../../packages/go/storage/README.md)) under `images/YYYY/MM/DD/`, and returns its key. The agents chat app shows it from `GET /v1/agents/files/{key}`.

| Input | |
|---|---|
| `prompt` | Required, up to 1000 characters on one line: what the picture shows, the style and the colours. Say "no text": FLUX still writes garbled words sometimes, so check |
| `use` | Which workflow, default `text-to-image` |
| `width`, `height` | 256 to 2048, a multiple of 16; the use's default (1024) if left out |
| `seed` | 0 to 2^53-1; random if left out. The same seed, prompt and size make the same picture |

The output has a `summary`, the `use`, the `seed` and the `images`, each with its `key`, `content_type`, `size`, `width`, `height`, `ai_generated: true` and `review: "pending"`. The stored file carries the same marks in its metadata (with the prompt), for the post review queue (#331) to approve it with its post.

- **Uses are files.** Each use is a workflow in [`internal/agents/images/workflows/`](internal/agents/images/workflows/): `text-to-image.json` is the use `text-to-image`. A file holds ComfyUI's API graph and which node inputs a run sets (`prompt`, `width`, `height`, `seed`), with their limits. Adding a use is adding a file; the service checks every file when it starts and stops on a broken one. An unknown use is refused before ComfyUI is called. The `comfyui` skill (`.claude/skills/comfyui`) says how to export a workflow and add it.
- **Where it runs.** Always on ComfyUI at `AGENTS_COMFYUI_URL`, headless in WSL on the home lab GPU, so each picture costs nothing. ComfyUI must be running with the workflow's models installed (the `comfyui` skill): there is no stand-in. Without them, a run fails and says what's missing: that ComfyUI isn't reachable, or which model file it lacks. The service itself starts without ComfyUI, so the other agents work. In the cloud, the agents will reach it through the relay and the tunnel (#301), like Ollama.
- **Tests.** Unit tests use `comfyuitest.Fake` and never call ComfyUI. The Playwright tests (`apps/agents-web/e2e/images.spec.ts`) check the flow, not the model: locally they run on your ComfyUI, and in CI, which has no GPU, on `comfyuitest.Server`, a fake of ComfyUI's API that `playwright.config.ts` starts on ComfyUI's address.
- **Cost and time.** $0: no paid image API is used, and adding one needs the owner's approval. FLUX 3 Image Klein's licence allows commercial use only under US$5M revenue (`docs/decisions.md`, 2026-12-20). A 1024×1024 picture takes about 30 seconds warm and 50 seconds with the model loading, on an RTX 5070 Ti. A job has `AGENTS_COMFYUI_TIMEOUT` (5 minutes) including its wait in ComfyUI's queue; one still queued when it runs out is taken off the queue, and one already running finishes in ComfyUI but isn't kept.
- **Storage.** `AGENTS_STORAGE=local` (the default) keeps pictures in `AGENTS_STORAGE_DIR` (`apps/agents/.data/media` with make dev, gitignored); `gcs` keeps them in the bucket `AGENTS_STORAGE_BUCKET`, once #216 makes it.

## The model

Every agent uses the same model, picked by one setting, `AGENTS_MODEL`: the provider, then a slash and the model's name. `.env.example` lists the three, so switching is uncommenting one line:

- `fake` (the default): answers without a key or network. It repeats your message to `hello`. It never calls tools, so a `leads` run finds nothing and says so. `make dev` and `make ci` use it, and the tests use it or a scripted model.
- `ollama/<model>`, such as `ollama/gpt-oss-agents`: an open-weight model on [Ollama](https://ollama.com), through its OpenAI-compatible API (`/v1/chat/completions`) with tool calling ([`openai.go`](internal/llm/openai.go)). Plain `ollama` means `gpt-oss:20b`, a 13 GB download and the model the owner tests agents on locally, so it costs nothing. Ollama is at `http://localhost:11434` unless `AGENTS_OLLAMA_URL` says otherwise, `AGENTS_OLLAMA_TIMEOUT` caps one call (default `3m`), and `AGENTS_OLLAMA_API_KEY`, if set, is sent as a bearer token, for the token proxy in front of a home lab worker (#311). When Ollama isn't running, a run fails within seconds with "ollama isn't reachable … is it running?". `gpt-oss-20b` now and then writes its reasoning into a tool call, which Ollama can't read: it answers HTTP 500 "error parsing tool call" (2 of 7 leads runs on 2026-12-20, and a run on 2026-12-21). The adapter then sends the same request again, up to twice, and logs each retry; a run stops with that error only if all three fail (#573). Other errors aren't retried.
- `openai/<model>`, such as `openai/gpt-6-luna`: the same adapter pointed at OpenAI's API, with your key in `AGENTS_OPENAI_API_KEY` (a secret); the service refuses to start without it. For customer chatbots and automations we use `gpt-6-luna` ($0.10 per 1M input tokens, $0.50 per 1M output, on 2026-12-20), straight from OpenAI rather than through a reseller. A leads run used about 59,000 tokens on average, about 0.6¢ on Luna. `AGENTS_OPENAI_URL` points it at another OpenAI-compatible API instead (default `https://api.openai.com/v1`), and `AGENTS_OPENAI_TIMEOUT` caps one call (default `2m`). A hosted model is always named, never a default. **It can cost money on every call, and it sends the prompts, the docs and the pages the agent reads to that provider, so the owner approves the provider and its cost before a real key is used.** Nothing switches to it by itself: when Ollama is down, a run fails.

`make up` (docker compose) uses the same setting: its agents container takes `AGENTS_MODEL`, `AGENTS_SEARCH`, `AGENTS_SEARCH_TIMEOUT`, `AGENTS_LANGSEARCH_API_KEY` and `AGENTS_OLLAMA_TIMEOUT` from `.env`, falls back to `fake` without them, and reaches Ollama on your machine at `host.docker.internal:11434`, whatever `AGENTS_OLLAMA_URL` and `AGENTS_OLLAMA_API_KEY` say (so not a home lab worker). Docker Desktop forwards that to an Ollama listening on `127.0.0.1`; with Docker on plain Linux, Ollama must listen on the Docker bridge too (`OLLAMA_HOST=0.0.0.0`). The `openai/...` models don't run in compose: their key isn't passed to the container.

The agents used to run on Gemini too. It was removed on 2026-12-20: there was no key project for it (#539), and the owner chose `gpt-6-luna` as the hosted model.

```sh
ollama pull gpt-oss:20b    # then give it a longer context, below
make run-agents AGENTS_MODEL=ollama/gpt-oss-agents AGENTS_SEARCH=osm
make run-agents AGENTS_MODEL=openai/gpt-6-luna AGENTS_SEARCH=osm   # key in .env
```

Put the settings after `make run-agents`: in front of it, a value in `.env` overrides them.

**Set up Ollama for the agents.** Ollama runs a model with a 4096-token context unless told otherwise, and cuts a longer prompt down without an error. With all three docs the leads agent's instruction alone was about 11,000 tokens, and every page it reads adds more: a run that read 5 pages reached 16,430. The OpenAI-compatible API can't ask for a longer context per request, so make a variant of the model that has it:

```sh
printf 'FROM gpt-oss:20b\nPARAMETER num_ctx 24576\nPARAMETER num_thread 8\n' > /tmp/gpt-oss-agents.Modelfile
ollama create gpt-oss-agents -f /tmp/gpt-oss-agents.Modelfile
make run-agents AGENTS_MODEL=ollama/gpt-oss-agents AGENTS_SEARCH=osm
```

The variant shares the model's files, so it takes no extra disk. Setting `OLLAMA_CONTEXT_LENGTH` where Ollama runs works too, but leaves the thread count alone. The adapter checks Ollama's `/api/ps` when a prompt is long, and fails the call if the prompt filled the context, so a run stops with that advice instead of answering from half an instruction.

Both settings matter when the model doesn't fit the GPU. `gpt-oss-agents` at 24K takes 15 GB, so 38% of it runs on the CPU, and Ollama's default of one thread per core is slow there on a laptop with fast and slow cores. With it (24K, `f16`, 8 threads), a leads dry run took 72 to 199 seconds and 9 to 19 model calls on 2026-12-20. The table below was measured the same day with `qwen3:14b`, the earlier default, on the owner's laptop (RTX 5070 Ti 12 GB, Core Ultra 9 275HX, WSL), with a prompt of 9,961 tokens, one run each:

| Context | Context memory | Threads | On the GPU | Answer, tokens a second |
|---|---|---|---|---|
| 32K | `f16` (default) | 24 (default) | 69% | 2.1 |
| 32K | `f16` | 8 | 69% | 8.6 |
| 32K | `q8_0` | 8 | 82% | 13.2 |
| 24K | `f16` | 8 | 76% | 10.6 |
| 24K | `q8_0` | 24 (default) | 89% | 5.8 |
| **24K** | **`q8_0`** | **8** | **89%** | **20.1** |
| 16K | `q8_0` | 24 (default) | 100% | 34.3 |

At 2 tokens a second a leads run's first call takes longer than `AGENTS_OLLAMA_TIMEOUT` and the run stops. `q8_0` compresses the context's memory and about doubles the speed at 24K; it's a setting of the Ollama server, not the model: `sudo systemctl edit ollama`, add `Environment="OLLAMA_FLASH_ATTENTION=1" "OLLAMA_KV_CACHE_TYPE=q8_0"` under `[Service]`, then `sudo systemctl restart ollama`. 16K fits the GPU whole but is too short for a leads run. With the 24K `q8_0` setup, a leads dry run (2 leads, 3 searches, 5 pages, 5 model calls) took 3 minutes 52 seconds. With 24K `f16`, which needs no change to the Ollama server, one took 5 minutes 12 seconds (2 leads, 1 search, 2 pages, 4 model calls).

`AGENTS_MAX_REQUESTS_PER_MINUTE` (default 10) and `AGENTS_MAX_REQUESTS_PER_DAY` (default 400) cap model calls from all agents together, whichever model they use. A call over the minute cap waits for a slot; over the day cap it fails until midnight Pacific, and a leads run stops, keeping the leads it saved. The counts are per instance and start again on restart; shared caps come with #521. A leads run makes up to 35 model calls (30 of its own and 5 searches), so the defaults allow about 11 full runs a day.

## Token usage

The service counts the tokens of every model call, whichever model runs, and estimates what the same tokens would cost on a hosted model, so a run on a free local model shows what it would cost in production ([`internal/usage`](internal/usage/)). The tokens are added up per **session**: a thread in the agents chat app, every run in it until staff start a new thread. The app sends the thread's id as `?session=`; a run without one is a session of its own.

After each model call the run sends the session's total, as a `usage` event with `?stream=events`, a `[usage]` line with `?stream=true`, or `usage` next to `output` in the JSON reply:

```json
{"type": "usage", "usage": {"session": "8b0c…", "model": "ollama/gpt-oss-agents",
  "input_tokens": 12000, "output_tokens": 345, "total_tokens": 12345, "model_calls": 2,
  "estimates": [{"model": "openai/gpt-6-luna", "input_per_million": 0.1, "output_per_million": 0.5, "usd": 0.0013725}]}}
```

Output tokens include the model's thinking, which providers bill as output. The hosted models and their prices are in [`prices.go`](internal/usage/prices.go) (`gpt-6-luna` at $0.10 per 1M input tokens and $0.50 per 1M output, on 2026-12-20); add a model there to see its estimate too. The fake model reports about four characters a token, so counts show up locally.

The session's total is saved after every model call, where `AGENTS_STORE` says:

- `memory` (the default): in the service, lost on restart, keeping the 10,000 sessions most recently used. `make dev` uses it.
- `postgres`: the `sessions` table of the `agents` database on the server in `DATABASE_URL` ([`migrations/`](migrations/)). Run `make db-up migrate` first; the service won't start until the database is migrated. `make up` uses it. Each row has the session's id, agent, staff member (as the gateway says), last model, input and output tokens and model calls. A session id belongs to one agent and one person: a step for another is refused and logged.

Saving never stops a run: if the database fails, the error is logged and staff still see the run's tokens. The store tests run on Postgres when `TEST_DATABASE_URL` is set, as for the lead service.

## Web search

The leads agent's `search_web` tool uses the searcher `AGENTS_SEARCH` picks:

- `none` (the default): no search. `search_web` tells the agent to check the companies in the brief instead, so give the run its `companies` or turn on a search.
- `langsearch`: the whole web, with [LangSearch](https://langsearch.com) ([`langsearch.go`](internal/search/langsearch.go), #568). Any wording works, and a search takes about 3 seconds. It needs a key in `AGENTS_LANGSEARCH_API_KEY` (a secret; the service refuses to start without it): sign up at langsearch.com, no card. It's free within a daily token allowance, which LangSearch shows only in its dashboard, not in its docs. A search costs the query plus the text it returns: about 4,400 tokens for 10 results in a trial of 6 searches on 2026-12-21, so a run's 5 searches use about 22,000. When the day's allowance is used up, LangSearch answers 429 until midnight UTC, never a bill, and the agent is told to work with the companies it has. Most of what a web search finds for "dentists in Columbus, OH" is directories, review sites and lists: 38 of the trial's 60 results. So the results are sorted before the model sees them ([`sites.go`](internal/search/sites.go)): known directories (`IsDirectory`), titles and text that read as a list ("Top 10 Dentists In Columbus", "Dentists in Columbus, OH", "Plumber Directory"), and pages on free hosts (`web.app`, `blogspot.com`) are left out; the websites a listing names ("Website: https://…") are offered at their homepage in its place (17 more companies in the trial); and the model gets up to 20 companies' own sites, each once, with a few words from each, contact details removed. Some lists still get through; the model passes them after reading. `read_website` refuses a known directory without spending a page. The list of directories grows as runs turn up new ones. The tests use a fake server and never reach LangSearch.
- `osm`: OpenStreetMap ([`osm.go`](internal/search/osm.go)), free and with no key (#529). A query is a kind of business and a place, "accountants in Bristol" or "plumbers near Austin, Texas". Nominatim finds the place, and Overpass lists that kind of business with a website in the place's bounding box, up to 20, each website once. A box is much faster for Overpass than the place's boundary, so results can include a neighbouring town. A place bigger than a large city (a state or a country) is refused, and the model is asked for a town or city in it. Kinds of business map to OpenStreetMap tags in `osmKinds`; an unknown kind or place gets an error that tells the model how to fix the query. Only a minority of businesses list a website on OpenStreetMap, so it finds fewer than a web search, but each one is real. It sends only the business's name, domain and town to the model, never the phone numbers or emails OpenStreetMap holds.

Both OpenStreetMap services are run by volunteers, with usage policies: OSM keeps to one Nominatim request a second, caches each place, names itself with `AGENTS_USER_AGENT`, and tries each Overpass server in `AGENTS_OSM_OVERPASS_URLS` in turn (the main instance, then a mirror), twice round, when one is busy or down; then it tells the model to carry on without it. Overpass is often overloaded: on 2026-12-19 the main instance timed out and two other public mirrors were broken, while the mail.ru mirror answered a bounding-box search in about 11 seconds. A search took 30 to 40 seconds end to end, and gives up after 90. A leads run makes at most 5 searches. `AGENTS_SEARCH_TIMEOUT` (default 45s) bounds each request; `AGENTS_OSM_NOMINATIM_URL` points at another Nominatim. Results are © OpenStreetMap contributors, under the ODbL. The tests use a fake server and never reach OpenStreetMap.

```sh
make run-agents AGENTS_SEARCH=langsearch   # key in .env
make run-agents AGENTS_SEARCH=osm
```

## Layout

Shared code sits at the root of `internal/`, one package per job; each agent's package holds only what is its own.

| Package | Role | Holds |
|---|---|---|
| [`httpapi`](internal/httpapi/) | transport | The routes; talks only to the registry |
| [`registry`](internal/registry/) | service | Lists the agents and runs one by name, logging every run |
| [`agents/<name>`](internal/agents/) | agent | One agent: input and output types, harness (tools and rules), `prompts/` |
| [`agentkit`](internal/agentkit/) | kit | The `Agent` contract, input decoding, prompts, the ADK runner, `ModelBudget` and `LogToolErrors` |
| [`lead`](internal/lead/) | repository | Leads through the lead service (`Store`, `Client`, `MemoryStore`) |
| [`llm`](internal/llm/) | integration | The model: fake, Ollama or a hosted OpenAI-compatible API, with the request caps |
| [`search`](internal/search/) | integration | Web search: `LangSearch` (the whole web, with `IsDirectory` and the sorting of results in `sites.go`), `OSM` (OpenStreetMap), `Unavailable` when search is off, and the `Static` fake |
| [`webpage`](internal/webpage/) | integration | Reading company web pages safely for the agents: robots.txt, no private addresses, `Redact`, online booking. Not a frontend: web apps are TypeScript in `apps/` |
| [`knowledge`](internal/knowledge/) | integration | The consultancy's docs, with the services from `services.md` |
| [`comfyui`](internal/comfyui/) | integration | ComfyUI workflows: the workflow file format (`LoadWorkflows`, `Resolve`, `Fill`), and the HTTP `Client`; `comfyuitest` has the fakes for tests |

Imports point down the table; shared packages never import an agent, and agents never import each other.

## Add an agent

Use the `add-agent` skill ([`.claude/skills/add-agent/SKILL.md`](../../.claude/skills/add-agent/SKILL.md)): it has the layout, the design rules (workflow before agent, one job per agent, rules in code, prompts in files, untrusted web text, narrow reviewed writes, free-tier budgets) and the steps, with `hello` and `leads` as the examples.
