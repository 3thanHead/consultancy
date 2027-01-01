# How client projects reuse our workflows engine, agent kit and adapters

Checked on 2027-01-01, for #604 Decide how client projects reuse our workflows engine, agent kit and adapters, part of #600 Design the software factory architecture.

**Outcome (2027-01-01):** the owner went through each choice below and decided it. The decision is in `docs/decisions.md`.

## The question

Client solutions are built on the code we already run: the workflows engine and its adapters, and the agent kit with its model providers. Each client has one private repo (`docs/decisions.md`, 2026-12-28), deploys to their own GCP projects, owns the code and data built for them, and can leave whenever they choose (`docs/services.md`, #448). How does our code get into their repos, how do fixes reach them, and what rights do they have to it, during the contract and after?

What is there today (2027-01-01), about 5,000 lines of Go outside tests:

| Code | Where | What it does |
|---|---|---|
| Workflows engine | `apps/workflows/internal/workflow` | YAML workflows with inputs, outputs and steps, schedules, run state, a Postgres store |
| Adapters | `apps/workflows/internal/adapter` | the adapter interface and registry, and the database, key-value, text and lead actions |
| Agent kit | `apps/agents/internal/agentkit`, `llm`, `registry` | building ADK agents, prompts as templates, input schemas, the Ollama, OpenAI and fake model providers |
| Base library | `packages/go` | config, logging, the HTTP server, storage |

Two facts shape the answer:

- Go refuses to import a package under `internal/` from any other module ([Go command: internal directories](https://go.dev/doc/go1.4#internalpackages), [module reference](https://go.dev/ref/mod)). So anything a client repo imports has to move out of `internal/` first.
- This repo is public, so a client repo's CI can fetch our modules with no credentials. But it has no LICENSE file: reading it is possible, but no one else has the right to use it. A client's right to our code has to be granted.

## 1. How the code reaches client repos

**Choice: split by kind.**

- **Libraries become versioned Go modules** published from this repo. A client repo pins a version in its `go.mod`. A fix or improvement is made once here, tagged, and reaches each client as a PR that bumps the version, in the same PR flow as #633.
- **Starter services are copied** into the client repo by their project type's workflow template (#611, #629), because agents and the owner customize them for each client. Improvements reach existing client repos as PRs (#633), as already decided.
- **At handoff,** `go mod vendor` copies the exact library versions into the client's repo ([vendoring](https://go.dev/ref/mod#vendoring)), so it builds with no tie to us, even if this repo moves or disappears.

We also looked at copying everything into each client repo, which is self-contained from day one, but every engine fix would be copied by hand to each client and the copies drift apart. And at hosting the engine and agents for clients on our own services, which puts the least code in client repos, but it conflicts with each client having their own GCP projects and leaving freely, and it would need isolation between tenants in our services.

## 2. The client's rights to the shared code

**Choice: a licence in the agreement.** The MSA or SOW grants each client a perpetual, royalty-free, non-exclusive licence to use, change and keep the shared libraries and starter code for their own business. It survives the end of the contract and covers every module we publish. Everything built specifically for the client is theirs outright. We keep the rights to the shared code, so we can keep reusing it for every client.

- The wording goes into the ownership and exit terms (#448) and the MSA and SOW (#451), which an attorney reviews. This page is not legal advice.
- This repo stays "all rights reserved": no LICENSE file is added. The agreement is where clients get their rights.

We also looked at open-sourcing the libraries (for example Apache-2.0, in `packages/` only). Anyone could use them with no special wording, but so could competitors, and the starter code would still need the licence in the agreement.

## 3. What is shared, and how it's published

**Choice: several modules, one per library area, under the GitHub path for now.**

**Modules.** Start with three, and add one whenever a library area grows or a client needs only part of one:

| Module | Moves from | What goes in |
|---|---|---|
| `packages/go` | already shared | config, logging, HTTP server, storage |
| `packages/workflow` | `apps/workflows/internal/workflow`, `internal/adapter` | the engine, the adapter interface and registry, the database, key-value and text adapters |
| `packages/agentkit` | `apps/agents/internal/agentkit`, `llm`, `registry` | the agent kit, the model providers and the agent registry |

Separate modules mean a client that doesn't need agents never pulls in Google's ADK and the model libraries, and each module is versioned on its own. A module in a subdirectory is tagged with its directory as the prefix, for example `packages/workflow/v0.1.0` ([module reference: version tags in subdirectories](https://go.dev/ref/mod#vcs-version)).

**What stays in `apps/`:** our business-specific code, such as the lead adapter, the lead agent, web search, page reading and the agents' knowledge of the consultancy (`knowledge`). It moves only when a client needs it, following the rule that code goes to `packages/` once two projects need it. The first client repo is that second project, so the three modules move before the first client is set up.

**Import path.** Client code imports the GitHub path, for example `github.com/link-and-signal/consultancy/packages/workflow`. The owner chose this over a vanity path on our own domain (`go.linkandsignal.com/...`) to avoid Firebase for now:

- **Move first:** this repo moves from `3thanHead` to link-and-signal before the first client depends on the modules. After a move, a module whose `go.mod` names the new path can't be fetched under the old one, so clients must only ever see the new path. The move is already one planned PR (`docs/decisions.md`, 2026-12-28, "Keep our repos and client repos in the link-and-signal GitHub organization").
- **Vanity path later:** once we serve static files from Cloud Storage behind a load balancer, move to the vanity path, which never breaks when the repo moves. The load balancer costs money every hour it exists (about $18.25 a month, `docs/decisions.md`, 2026-12-26), so it comes with the owner's approval. Switching is a PR in each client repo that changes its import paths, in the #633 flow.

## What happens next

1. Before the first client is set up: move this repo to link-and-signal, then move the engine, adapters and agent kit out of `internal/` into `packages/workflow` and `packages/agentkit`, and tag the first versions.
2. The project type templates (#611) and starter services (#629) import the modules and copy the starter services.
3. #633 opens the version-bump PRs in client repos.
4. #448 and #451 carry the licence into the agreement, and the offboarding handoff (#162) runs `go mod vendor`.
