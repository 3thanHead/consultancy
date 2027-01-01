---
name: add-agent
description: Build, change or review an AI agent in apps/agents (Google ADK for Go): where its code goes, what it shares with other agents, how to write its prompts, tools and guardrails, and how to test it. Use when asked to add, create, change or debug an agent, a tool an agent calls, an agent's prompt, or anything in apps/agents.
---

# Add or change an agent

Every AI agent is a package in the one agents service, `apps/agents` (:8083), built with Google's Agent Development Kit (ADK) for Go. Read [apps/agents/README.md](../../../apps/agents/README.md) for the run API and the leads agent, and follow `hello` (one model call) and `leads` (a model with tools) as the examples. A new model or provider, a tool that reaches outside the platform, or anything that costs per call is the owner's decision: ask with the `architecture-decisions` skill first.

## Layout: repository, service, model

Shared code sits at the root of `apps/agents/internal/`, one package per job. An agent's own package holds only what is specific to it.

| Layer | Package | Holds |
|---|---|---|
| Transport | `httpapi` | Routes (`GET /v1/agents`, `POST /v1/agents/{name}/runs`). Talks only to `registry`, and to `usage` for each run's session. |
| Service | `registry` | Lists the agents and runs one by name. What applies to every run (logging now; run history and limits later) goes here once. |
| Agent | `agents/<name>` | The agent: its input and output types (its model), its harness (tools and their rules), and `prompts/`. |
| Kit | `agentkit` | The `Agent` contract, `InputSchema`, `DecodeInput` and `Invalid`, prompt loading, the ADK runner (`NewRunner`, `RunText`), and harness pieces: `ModelBudget` and `LogToolErrors`. |
| Profiler | `usage` | Counts every model call's tokens (`Count` wraps the model in `cmd/agents/main.go`), adds them to the run's session and saves its total (`Store`: memory or the `agents` Postgres database), and prices them on hosted models (`HostedPrices`). Agents need nothing for it: every call through the shared model is counted. |
| Repository | `lead` | Leads, through the lead service's API (`Store`, `Client`, `MemoryStore`). Agents never reach another service's database. |
| Integrations | `llm`, `search`, `webpage`, `knowledge`, `comfyui` | The model (fake, Ollama or a hosted OpenAI-compatible API, with request caps), web search, reading web pages safely, the consultancy's docs (`docs/services.md` and others), and ComfyUI workflows for pictures and video (the `comfyui` skill). |

Dependency rules:

- Imports point down the table: `httpapi` → `registry` → `agents/<name>` → the shared packages. A shared package never imports an agent, and agents never import each other.
- Anything outside the service (another service, an API, the web, a file) is reached through an interface in a shared package, with a local or fake implementation, picked in `cmd/agents/main.go` (the local-first rule in `CLAUDE.md`). Name a repository interface `Store`, as `apps/lead` does.
- Code starts in the agent's package. Move it to a shared package when a second agent needs it, not before.
- `cmd/agents/main.go` is the only place that builds things: shared dependencies first, then each agent from them, then the registry.

## Design rules

These follow ADK's safety guidance, Anthropic's "Building effective agents" and the 12-factor agents principles (sources below).

1. **Use the simplest shape that works.**
   - If the steps are known, write them in Go and call the model only for the judgment, as one call with an `OutputSchema` (a workflow).
   - Give the model tools and let it choose the steps only when they can't be known ahead, such as where to search (an agent).
   - Don't add an agent where plain code or one prompt will do.
2. **One job per agent.**
   - Keep each agent small and focused, with a few tools: about five at most.
   - When an agent grows a second job, split it into two agents.
3. **Rules go in code, not the prompt.**
   - Check every rule inside the tool that the rule is about. For example, `save_lead` refuses a company whose site wasn't read in the run.
   - Cap each run's model calls with `agentkit.ModelBudget`.
   - Cap each tool's uses in the run's state.
   - The prompt explains the rules, but the code enforces them: a model can ignore its instruction, and a web page can try to give it new ones.
4. **Treat outside text as data.**
   - Web pages, search results, emails and user input are untrusted.
   - Pass them to the model as tool results, never inside the instruction, and remove personal data first (`webpage.Redact`).
   - Tools that write must not trust anything the model passes them: validate it as you would an HTTP request.
5. **Writes are narrow and reviewed.**
   - An agent's repository allows only what it needs. `lead.Store` can look up and add leads, and nothing else.
   - What an agent creates is marked AI-drafted, and a person approves it before it's used.
   - Make writes safe to repeat: check for duplicates before adding.
   - Every write-capable agent supports `dry_run`, which does everything except the writes.
6. **Prompts are files.**
   - Every prompt the model reads goes in `prompts/` as a Markdown Go template: the instruction, the first message and each tool's description.
   - Load prompts with `agentkit.MustLoadPrompts` from an embedded FS, and render them with `Render` (missing fields are errors) or `Text`.
   - Only tool argument descriptions stay in code, as `jsonschema` tags next to their fields.
   - Use `InstructionProvider`, not `Instruction`, when the instruction holds text with braces (docs, data): ADK fills `{name}` placeholders in a plain `Instruction` from session state.
7. **Own the context.**
   - Send the model only what the task needs: trim pages (`maxPageForTool`), cap list sizes, and leave out fields the model won't use.
   - Docs sent on every call (`knowledge`) have a size limit.
   - Set how much the model thinks with ADK's `ThinkingConfig` in the agent's `GenerateContentConfig` (`agentkit.Thinking`), as `leads` does: thinking is most of a local model's time.
8. **Design tools for the model.**
   - Use clear, distinct `snake_case` names and a description that says when to use the tool.
   - Return small JSON results.
   - Return errors the model can act on ("read_website first", "no searches left: finish now"); ADK hands a tool's error to the model as `{"error": ...}`.
   - Say what is left in the budget (`pages_left`, `leads_left`), so the model can plan.
   - Give a result a short `note` field for staff when the call alone doesn't show what happened ("read acme.com: online booking no"). The run streams send it, and the agents chat app shows it after the tool call.
   - A call that does nothing (a repeat, a query the tool can't use) doesn't count against the budget; its error says what to do instead.
9. **Runs are stateless and bounded.**
   - Each run gets a new ADK session and its own state struct, built in `Run`, locked because tools can run in parallel.
   - A run that stops early (budget, daily cap, model error) still returns what it did, with the reason in `stopped`.
10. **Free tier.**
    - All model calls go through `llm.Limit`, the shared per-minute and per-day caps.
    - Know each run's worst case (model calls plus tool calls that use the model), and write it down in the README.
    - Anything that can cost money (a paid API, search grounding on a billed key) needs the owner's approval first.

## Add an agent

1. Make `apps/agents/internal/agents/<name>/` with:
   - `<name>.go`: `Info()` and `Run(ctx, input)` (the `agentkit.Agent` interface), the input and output types, and `parseInput`, which validates every field and returns `agentkit.Invalid` for bad input.
   - `Info().Input`: the input's JSON Schema from `agentkit.InputSchema[Input](required...)`, with a `jsonschema:"..."` tag describing each field and the limits `parseInput` checks (enums, lengths, ranges) added to its `Properties`. The registry refuses an agent without one. The agents chat app (`apps/agents-web`) builds its form from it, and gives an agent whose input has a `message` string a chat instead. Mark the options most runs don't need with `agentkit.Advanced(schema, names...)`: the form folds them under "More options".
   - `prompts/` and a `prompts.go` that embeds it, copied from `hello`.
   - `harness.go` if it has tools: a per-run state struct, `functiontool.New` for each tool, `ModelBudget.BeforeModel` and `LogToolErrors` as callbacks, and the rules inside the tools.
2. Take what it needs from the shared packages, through a `Config` struct with interfaces (`lead.Store`, `search.Searcher`, `model.LLM`). Add a shared package or a new repository only when nothing fits, and give it a fake.
3. Wire it in `cmd/agents/main.go` and add it to `registry.New`. Add any new env vars to `.env.example` with local values, and to `docker-compose.yml`.
4. Test it without a network or a key. Copy the patterns from the `leads` tests:
   - a **scripted model** that plays a fixed sequence of tool calls and texts, and records each request;
   - `search.Static`, `lead.MemoryStore`, and `httptest` servers for web pages, with `webpage.FetcherConfig{AllowPrivate: true}`;
   - test the **rules**, not the model: each guard refuses what it should, budgets stop the run, a dry run writes nothing, and personal data never reaches the model.
5. Document it: a row in the README's agent table, its input, output and run cost, and, when the design changes, the agents part of `docs/system-architecture.md`.
6. Run `make ci`. Never call a model or the web from a test, and don't start a live run yourself (any `AGENTS_MODEL` other than `fake`): it is slow, and waiting on it burns Claude usage. The fake model and the tests are the check; the owner runs live checks (the curl example in `apps/agents/README.md`) when they want one.

## Sources

- ADK: [Safety and security](https://adk.dev/safety/) (in-tool guardrails and callbacks), [Callback patterns](https://adk.dev/callbacks/design-patterns-and-best-practices/)
- Anthropic: [Building effective agents](https://www.anthropic.com/engineering/building-effective-agents) (workflows before agents; start simple)
- HumanLayer: [12-factor agents](https://github.com/humanlayer/12-factor-agents) (own your prompts and context window; small, focused agents)
