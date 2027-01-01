# Decisions

Why the platform is built the way it is. Each entry records one decision: what we chose, what else we looked at, and what it means for the code. Add new ones at the top, and don't rewrite old ones: if a decision changes, add a new entry that says which one it replaces.

## 2027-01-01: Share our libraries with client repos as Go modules, licensed in the client agreement

**Decision:** client repos use our shared libraries as versioned Go modules published from this repo, in several modules, one per library area. The first three are `packages/go` (config, logging, server, storage), `packages/workflow` (the workflows engine and its generic adapters) and `packages/agentkit` (the agent kit, model providers and agent registry). Project type starter services are copied into the client repo and customized there. At handoff, `go mod vendor` puts the library code in the client's repo. Each client's agreement grants a perpetual, royalty-free licence to use, change and keep the shared libraries and starter code for their own business, surviving the end of the contract; work built for a client is theirs outright, and we keep the rights to the shared code. Client code imports the GitHub path (`github.com/link-and-signal/consultancy/packages/...`) for now. This answers the open question in "Give each client one repo and each project its own board" of how starter code reaches client repos. (#604)

**Why:** a fix to the engine or the agent kit should be made once and reach every client as a version bump, while starter services are meant to be changed for each client. Vendoring at handoff keeps the promise that clients can leave with code that builds without us. The repo has no licence, so clients need their rights granted, and the agreement grants them without letting competitors use the code. Separate modules keep clients from pulling in dependencies they don't use, such as ADK for a client with no agents. We also looked at copying everything into each client repo, where every fix is copied by hand and copies drift; at hosting the engine and agents for clients on our services, which conflicts with each client's own GCP projects and a free exit; at open-sourcing the libraries; at one module for everything; and at a vanity import path on our own domain, which the owner didn't want to serve from Firebase. The details are in `docs/research/client-code-reuse.md`.

**What it means:** before the first client is set up, this repo moves to link-and-signal (Go refuses the old path after a move, so clients must only ever see the new one), then the engine, adapters and agent kit move out of `internal/` into their modules, and the first versions are tagged. Business-specific code, such as the lead adapter and agent, search and page reading, stays in `apps/` until a client needs it. Once we serve static files from Cloud Storage behind a load balancer, which costs money and needs the owner's approval, client code moves to a vanity path such as `go.linkandsignal.com/workflow`, with one PR per client repo. The ownership and exit terms (#448) and the MSA and SOW templates (#451) carry the licence; the handoff (#162) runs `go mod vendor`; #633 opens the version-bump PRs.

## 2026-12-30: Put social media content first in the MVP, with object storage before it

**Decision:** social media content moves to the top of the MVP, above the software factory and the public site: first #213 object storage, where the images and clips are kept, then #330's image and video work: images with FLUX 3 Image Klein (#332), video with FramePack (#555), video ad scripts by ad type (#641), a clip for each scene (#642) and an export to DaVinci Resolve (#643). Staff write the image prompts; each use has its own ComfyUI workflow, kept as a file, and ComfyUI runs headless on the home lab. A skit builder (#644) and post drafting (#331) come later in the MVP order. (#647)

**Why:** the owner wants social media content working first. The posts are how prospects find the site, and the images and video cost nothing on the home lab. Media needs somewhere to live that outlasts a run, so object storage comes first, with a local folder for `make dev`. Scripts and clips per scene let the owner make video ads from several clips, put together in DaVinci Resolve, the editor they use.

**What it means:** `reorder.sh` keeps this order: group 0 of the `github-project` skill starts with #213 and #330, and #330's image and video sub-issues come first in its list. The software factory and the public site follow unchanged.

## 2026-12-30: Fix bugs overnight on the owner's Pro plan, one token per client repo, within GitHub Free

**Decision:** coding agent jobs sign in with the owner's Claude Pro plan token, with a separate token from `claude setup-token` as each client repo's own secret. Each night, after the sanity runs, a scheduled template in the workflows service picks up to 3 open `BUG:` tickets across all repos, in board priority order. For each, it mints a GitHub token for that one repo that expires in an hour, and starts the repo's fix workflow. The agent opens a fix PR, the Claude review runs on it, and the agent fixes the important findings for up to 2 rounds; then the owner reviews and merges it like any other PR. When the plan's limits refuse a request, the job stops and the ticket waits for the next night. Agent jobs get no cloud credentials. This repo stays public, and the link-and-signal organization's Actions spending stops at $0. Private repos have no branch protection until the Team plan arrives with the prod gate (#617). This replaces the shared organization secret for the plan token in "Run coding agents in GitHub-hosted Actions jobs, not on a home lab runner", and, for the fix agent's own PRs, "the fix agent doesn't act on review findings" in "Build client solutions in a software factory". (#603)

**Why:** the owner wants to spend nothing beyond the Pro plan and GitHub Free at first, and not to manage agent runs. Overnight the plan's limits go unused, and the cap of 3 protects the weekly limit the owner also works in. Each client's data stays apart because every way into a job is per client: a fresh VM per job, a GitHub token for one repo that lasts an hour, no cloud credentials, and a Claude token that can only call the model. The factory's App key, which reaches every repo, stays in the workflows service. A PR opened with a job's own `GITHUB_TOKEN` starts no workflows, so the minted token is what lets CI and the Claude review run on agent PRs. This repo's CI used 2,393 Actions minutes in the last 30 days. Private, that alone would exceed the org's included 2,000 minutes ($12); public, it costs nothing and leaves the allowance to client repos. We also looked at the owner starting each run with a label (chosen first, then dropped the same day), at a Console API key in client repos or everywhere, which Anthropic advises for shared use but bills per token from the first run, at a GitHub App or a personal token per client repo, and at the Team plan before the prod gate, about $4 a month, to stop agents pushing to `develop`. The details and the measurements are in `docs/research/coding-agent-jobs.md`.

**What it means:** the nightly loop needs the workflows service running in the cloud (#4, #29); until then, `BUG:` tickets wait for the owner. If runs outgrow Pro, the owner moves to a larger plan before paying for anything else. Once there are a few clients, client repos move to a Console API key with a monthly spend cap the owner approves. Client setup (#612, #614) gets a step for the owner to run `claude setup-token` and add the token to the new repo. Each token needs a yearly rotation, and the only documented revoke logs out every token at once. When the included minutes run out, client CI and agent runs stop until the next month; any budget above $0 is the owner's approval. The agent job workflow (#619), its caps and kill switch (#622) and the fix agent (#623, #624) build on this.

## 2026-12-30: Talk to Cloud Storage with the standard library, not Google's SDK

**Decision:** the shared storage package (`packages/go/storage`, #214) gives services one interface for files, `storage.Store` (put, get, stat, delete, list), with two backends: `storage.Local`, a folder, for `make dev` and tests, and `storage/gcs`, a Cloud Storage bucket, in the cloud. The GCS backend is a small client over GCS's JSON API, written with the standard library, with access tokens from Cloud Run's metadata server. It doesn't use Google's SDK, `cloud.google.com/go/storage`. Both backends pass the same contract tests (`storage/storagetest`), on an in-process fake and, in CI, on the `fake-gcs-server` emulator.

**Why:** the SDK talks to GCS over the same JSON API by default, but its package also carries its gRPC client, so every service that imports it compiles in gRPC and protobuf, with about 60 more dependencies, though we'd never use them. The owner wants protobuf out of the code (2026-12-30). We need five calls, plus signed download URLs (#215), which are V4 signing through the IAM `signBlob` API, also plain HTTP. `packages/go` stays without dependencies, as before. What we give up is the SDK's resumable uploads for very large files (a Put is one request) and its retry policy; the client retries network errors, 408, 429 and 5xx three times itself.

**What it means:** media from the agents (images and clips, #332, #555, #642) and later documents and exports go through `storage.Store`, in a local folder with `make dev`. The `gcs` package runs only on Google Cloud; locally, a service uses `storage.Local`. Very large uploads (hundreds of MB and more) would need a resumable upload added to the client.

## 2026-12-28: Keep the home lab for the consultancy's own operations

**Decision:** the home lab's models and workers run only work the owner runs for the consultancy's own operations, and only when it would cost too much to run often on hosted models: lead generation and research, outreach drafts, and social media images and video. Client work never runs there. Client solutions, customer chatbots and automations use hosted models (`gpt-6-luna`, with the owner's approval of its per-call cost), and client CI and coding agents use GitHub-hosted runners. (#603)

**Why:** our own operations run often and in bulk, so per-call prices add up, while a home lab model costs nothing per call once the hardware is there. But the home lab is one machine on the home network: it can go offline, so we can't promise clients its uptime, and keeping client code and data off it keeps them away from the home network. We also looked at offering home lab models for client chatbots as the cheapest option, which ties a client's live feature to a home connection.

**What it means:** a task goes to the home lab only if it's ours and would be expensive on a hosted model; anything a client relies on, or that touches client data, uses a hosted model or runner. The LLM gateway lets only internal agents choose the home lab provider and refuses it for client-facing callers, such as client chatbots and the request pipeline's assistant (#312, #400). When the home lab is offline, our own jobs wait and nothing a client uses breaks. Model licences need to cover only our own use of their outputs (#415).

## 2026-12-28: Give each client one repo and each project its own board, set up by a workflow template per project type

**Decision:** each client gets one private repo in the link-and-signal organization. It's a monorepo like this one, with services in `apps/<name>`, so it holds the services of every project we do for that client. Each project gets its own board, linked to the client's repo. Projects are set up by the workflows service, with one workflow template per project type, one for each software product in `docs/services.md`: `project-business-app`, `project-customer-portal`, `project-integration` and `project-ai-assistant` (#611). A client's first project creates the repo with a monorepo skeleton (#144), the board and their dev and prod GCP projects; a later project creates only a new board and adds its type's services to the existing repo (#638). Each type's starter services (#629) and the skeleton are kept in this repo, not in template repos. "Template" now means only a workflow template; what the tickets called product templates are project types. This replaces "a repo per client project, from a client template repo" in the software factory tickets. (#600)

**Why:** a client's projects usually share code, data and infrastructure, so one repo lets a new project build on the last one, and their services deploy together to the client's own GCP projects. The repo is also the boundary for security and offboarding: one deploy identity per client (#609), secrets only that repo can read, and one repo to transfer when the client leaves (#347). A board per project keeps each engagement's tickets, progress and portal view separate. The workflows service already runs our processes as templates with declared inputs, adapters for GitHub and GCP, and safe re-runs, so setting up a project is one more of them. A template per type keeps each type's inputs and steps readable, while the steps they share are adapter actions and Go scripts, written once. Keeping the starter code here means our CI tests it on every change. We also looked at a repo per project, which splits a client's shared code across repos and repeats deploy identities and secrets for every project; at one board per client, which mixes the tickets of unrelated engagements; at a GitHub template repo for the client and each product, which sits outside our CI and can't add services to a repo that already exists; and at one setup workflow with a type input, which would branch on the type inside one long template.

**What it means:** a project that combines types runs each type's template, and they share the project's board. The shared CI (#345, #616) tests and deploys only the services a PR changes, so a client's older projects don't use Actions minutes on every change, and the Board status workflow moves each issue on its own project's board. Improvements to a type's starter services reach existing client repos as PRs (#633). How the starter code reaches client repos, copied in or used as Go modules, is #604's question.

## 2026-12-28: Run coding agents in GitHub-hosted Actions jobs, not on a home lab runner

**Decision:** agents that write code on their own, such as the fix agent (#623), run as GitHub Actions jobs on GitHub-hosted runners, in the private repos of the link-and-signal organization, with Claude Code headless on the owner's plan token (#619). There is no self-hosted runner on the home lab. This replaces the runner in "Build client solutions in a software factory" below, and the runner groups reason in "Keep our repos and client repos in the link-and-signal GitHub organization". (#603)

**Why:** each client is a separate business. A GitHub-hosted runner starts every job on a fresh VM and throws it away afterwards, so one client's code and secrets can't reach another client's job, and no repo can run code on the home network. On a self-hosted runner we would have to build and keep that isolation ourselves, and one mistake would expose every client and the home lab. The organization is still the right home without runner groups: it gives private client repos their own CI, a GitHub App with narrow permissions, teams, and one transfer at offboarding.

**What it means:** agent jobs and client CI use the organization's included Actions minutes for private repos, so agent runs cost money once those run out. #603 estimates the minutes for each run, sets a spending limit, and the owner approves anything beyond the included minutes. #622 caps runs and adds a kill switch. The plan token is an organization secret that only the selected repos can read, and jobs from forks get no secrets. Hosted runners can't reach the home lab's Ollama, and coding agents don't need it: the home lab keeps serving the agents service and the social media models. #620, the home lab runner, is closed. #603 still settles each job's secrets and permissions, the minutes and plan usage, and whether this repo stays public.

## 2026-12-28: Keep our repos and client repos in the link-and-signal GitHub organization

**Decision:** our repos and every client repo live in one GitHub organization, [link-and-signal](https://github.com/link-and-signal). The owner created it on the Free plan, with the square icon as its profile picture (`docs/brand/link-and-signal-github-avatar.png`). Client repos are created in it, private, from the client template. This repo moves into it from the owner's personal account. The board stays the owner's project 9, which can hold issues from the organization's repos. (#602)

**Why:** an organization has runner groups, so the home lab runner can serve every client repo and be closed to public repos. A GitHub App installed on it can create repos, boards and tickets with narrow permissions, instead of a personal token. Teams give staff access to only the repos they work on, and each repo goes to its client in one transfer at offboarding. We also looked at staying in the personal account, which has no runner groups and puts client work next to personal projects, and at an organization per client, which repeats the runner, the App and the templates for every client and multiplies seat costs. The comparison is in `docs/research/github-organization.md`.

**What it means:** Free has no branch protection or deployment environments in private repos, so the first private client repo that needs its prod gate (#617) needs the Team plan, about $4 a month for the owner's seat. That's the owner's approval when it comes. Moving this repo is one PR, merged right before the transfer: change the Workload Identity condition in the shared Terraform root to trust the repo by its ID or new owner (an approved apply), and change the `3thanHead/consultancy` references, about 250 of them in Go module paths, workflows, scripts and skills. Whether this repo stays public, which decides whether the home lab runner can serve it, is #603's question.

## 2026-12-28: Build client solutions in a software factory, with the owner leading feature work

**Decision:** a new `epic: software factory` holds how we build client solutions fast: GCP ready for client projects (#605), one workflow that sets up a client's repo, board and projects (#610), automatic deploys from merge to release (#615), a template project for each product in `docs/services.md`, and Claude Code skills and subagents for client work (#628). The owner starts and leads every feature change in Claude Code. Agents work on their own only to fix `BUG:` tickets (#623), running as GitHub Actions jobs on a self-hosted runner on the home lab (#619); the owner still merges every fix. The client Terraform (#8) and client dev workflow (#38) parents moved into the epic from platform init and delivery, which keeps access, release, support and offboarding. (#634)

**Why:** each client gets a solution made for them, and the owner wants to stay in charge of what gets built while agents do the heavy lifting. Fixing bugs is narrow and checked by the failing test, so it can run unattended. A home lab runner uses no Actions minutes, and there it can run Claude Code on the owner's plan. We looked at agents that build labelled feature tickets on their own, and at GitHub-hosted runners or cloud sessions.

**What it means:** the MVP takes only the thinnest path: the architecture decisions (#600, all four of them), GCP readiness, client setup and client deploys, and this work goes to the top of the board, ahead of the public site, so client work can be built and deployed by the factory from the start. The runner, automatic fixes and product templates come after. The CI Claude review stays comment-only: the fix agent doesn't act on review findings. The nightly and release runs stay Playwright-only; they open `BUG:` tickets, and the fix agent picks them up. How the runner keeps each client's jobs apart (#603), and which GitHub account or organization holds the repos (#602), are still open.

## 2026-12-26: Run the gateway beside each dev web app, in the same Cloud Run service

**Decision:** dev's site is one Cloud Run service with two containers: the site's nginx, which takes the traffic, and the gateway, which nginx reaches on `localhost`. IAP covers the whole service. (#48)

**Why:** a gateway of its own would need its own way in. Made public, anyone could call dev's API around IAP; kept private, nginx can't call it, because it can't get the ID token Cloud Run asks for. Side by side, the gateway has no address at all, one sign-in covers the page and its API, and there is one cold start instead of two. We also looked at having the gateway serve the pages itself, which would tie every app's build to the gateway's.

**What it means:** the staff apps get the same shape next (#47, #27), each with its own copy of the gateway, which reads who signed in from IAP. In memory limits such as the intake form's count per copy. Behind nginx the gateway sees nginx's proxy, not the visitor, as the last address, so that limit must be looked at when dev gets the intake service. Prod's public site is still planned on Firebase Hosting with a public gateway, so whether the gateway stays there is still open (#296).

## 2026-12-26: Keep dev behind IAP, and the public site offline until the owner approves the launch

**Decision:** in dev, the public site runs on Cloud Run with IAP turned on directly, like the staff apps, at its `run.app` address, and `dev.linkandsignal.com` redirects there from Firebase Hosting. In production, the public site isn't put online, or built with `SITE_INDEXABLE=true`, until the owner says the MVP is ready. This replaces the recommendation in `docs/research/edge-routing.md` to serve dev's public site from Firebase Hosting; production's is still planned there. (#553, #295)

**Why:** the owner wants to use what's in dev without showing an unfinished site to visitors or search engines. Asking not to be listed isn't enough: anyone with the address could still open it, and some crawlers ignore the request. IAP is free but, directly on Cloud Run, works only at the `run.app` address; IAP on our own domain needs a load balancer, about $18.25 a month for each environment. That is charged for every hour it exists, so it can't scale to zero, while Cloud Run can. The redirect gives a short address to type for $0.

**What it means:** the deploys (#47, #48) and IAP (#27) set this up; nothing is deployed yet. Before building it, recheck Google's pages on IAP for Cloud Run, including whether it now supports custom domains and whether the owner's Google account needs extra setup. Dev doesn't exercise Firebase Hosting's serving of the site, so test that before the launch. The launch is its own step with the owner's approval.

## 2026-12-26: Make the public site's HTML at build time

**Decision:** `apps/site`'s build renders each public page to its own HTML file, with its title, description and text, and React takes the page over in the browser. The same step writes `sitemap.xml`, `404.html` and the home page's schema.org data (`apps/site/prerender.ts`). Pages tell search engines not to list them unless the build has `SITE_INDEXABLE=true`. (#553)

**Why:** a crawler that doesn't run JavaScript saw an empty page. The result is still static files, so it fits Firebase Hosting at $0; rendering on each request would need a server. React Router's framework mode can do the same, but would restructure the app and its tests for three pages, while one small Vite plugin uses what's already installed. Not listing is the default, so a dev copy can't compete with the real site by accident; `robots.txt` lets crawlers in everywhere, because a page they may not read can't tell them not to list it.

**What it means:** a new page needs an entry in `apps/site/src/content/pages.ts`, and a test fails without it. `SITE_INDEXABLE=true` is a launch step the owner approves, not part of the first deploy (see the entry above). The images CI pushes today aren't listable, so the site can't be promoted from dev to prod as one image. On Firebase Hosting, turn on `cleanUrls`, which serves `/services` from `services.html`, and add no rewrite of every address to `index.html`, so unknown addresses stay a 404.

## 2026-12-26: Build the images docker-compose builds, reproducibly, in GitHub Actions

**Decision:** every merge to `develop` builds the images of the `docker-compose.yml` services that have a `build:`, and pushes them to dev's Artifact Registry tagged with the commit SHA (`.github/workflows/images.yml`). Builds are reproducible, and the registry deletes versions older than a day, except each image's newest 3. (#46)

**Why:** the registry's free 0.5 GB is shared by dev and prod. A full set is about 60 MB, but the old 7-day rule kept every version from a week of merges, which could pass the limit. With fixed file times and no provenance record, an app that didn't change gets the same digest, so it stores nothing new. Reading the list from docker-compose means the cloud gets the images `make up` runs, with no second list to keep in step. GitHub Actions costs nothing here, while Cloud Build is free only up to a monthly limit.

**What it means:** a new service joins once it's in `docker-compose.yml`; `homelab-workers` stays out, because it runs on a home lab worker. A dev version more than a day old, and not among its image's newest 3, can't be rolled back to by its tag: revert in Git instead, which builds it again. Nothing runs the images yet (#47, #48), and prod gets none until deploys need them.

## 2026-12-22: Give each environment its own CI deploy account

**Decision:** CI pushes images and deploys Cloud Run as a `deploy` service account in each environment's own project (`infra/terraform/modules/environment/deploy.tf`), with no keys. It signs in through the GitHub Actions Workload Identity Federation pool in the admin project, and only runs on the environment's branch can use it: `develop` for dev, `main` for prod. It can push to its environment's image repo and deploy that project's Cloud Run services, nothing else. Terraform keeps running as the `terraform-*` accounts in the admin project.

**Why:** the admin project's root applies only from `main`, so a deploy account there would leave dev unable to deploy until a release. In the environment's project, dev gets it on the merge to `develop`, which is what deploying first needs (#29), and it follows the rule that what runs per environment lives in `modules/environment`. The alternative, deploying as `terraform-dev` and `terraform-prod`, would give the image build owner rights on the whole project.

**What it means:** the admin project still holds Terraform's accounts and the GitHub sign-in; each environment holds its own deploy account. A Cloud Run service added later (#47) grants the deploy account `roles/iam.serviceAccountUser` on that service's own account, so it can roll out revisions that run as it. (#45)

## 2026-12-22: Take the intake form in its own service, rate-limited at the gateway

**Decision:** the public site's intake form goes to a new service, `apps/intake` (the consultancy web service on the system diagram), at the owner's choice, rather than to a public route on the lead service. The gateway's `/api/v1/intake` is open to anyone and limits each visitor's POSTs (5 per 10 minutes on Cloud Run, 60 locally, `INTAKE_RATE_LIMIT`). The intake service checks the form, answers a filled-in honeypot as if it were real without making a lead, and makes a `contact_us` lead through the lead service's `POST /v1/leads`. The site checks the same fields first. (#93)

**Why:** the lead service holds people's contact details and trusts the gateway's staff header, so keeping it staff-only is simpler than opening one route on it. Booking discovery calls (#96) belongs with intake too, in the service the diagram already has for it. Rate limiting needs the visitor's address, which only the gateway sees reliably (behind Cloud Run's front end it is the last `X-Forwarded-For` entry), and a limit there can cover later public routes as well.

**What it means:** the limit is per gateway instance and kept in memory, so on Cloud Run each instance counts on its own; that is enough to stop a flood from one address, not a distributed one, and the edge decision (#294) may move it. The intake service calls the lead service with a plain client, like the workflows service, until signed calls between services come with #27. It isn't deployed yet; it goes to Cloud Run with the other services (#29).

## 2026-12-22: Make the MVP the most minimal working total solution

**Decision:** the `MVP` label marks the functional necessities for the most minimal working total solution: every business flow in `docs/system-architecture.md` works once, at its thinnest. After the public site, the platform is deployed to the cloud (Cloud Run deploys, migrations, the edge and domain, IAP, smoke tests, alerts and backups), so each later piece goes live as it lands. MVP tickets still sit above all others. Inside the MVP the public site comes first, branded as Link & Signal, readable by search engines and with the intake form (#93) behind its call to action, since the domain (linkandsignal.com) is already bought; then the order follows the flows: live in the cloud, shared basics, lead to contract (social posts with FLUX 3 Image Klein and FramePack included), onboarding and the portal, client requests, delivery, managed service and offboarding, then the home lab link. Site branding (#547), search-engine readability (#553), the client request pipeline, delivery into client projects, managed support, export and offboarding, the leads agent, social content and the home lab tunnel join the MVP. Auto-qualifying intake, decline emails, closing declined opportunities by workflow, Documenso storage on Cloud Storage, gateway rate and size limits, and the business model's legal review leave it. This replaces the MVP scope in "Put MVP work first, core-outwards within it" (2026-12-11), the rings in "Build the business flow before the complex GCP work" (2026-12-12), and the home lab models and tunnel above MVP work in "Serve the agents' models from the home lab first, through the tunnel" (2026-12-13). (#576)

**Why:** the board had grown into deep work on single pieces (the leads agent, the workflow engine) while nothing ran in the cloud and several flows had no working path at all. The owner wants every part of the system working end to end before any part is optimised: a whole that works, then better versions of it. Deploying first means each piece is checked where it will run, not only with `make dev`. The home lab models went on top so development could use free local models, which it now does (#536), and the tunnel needs Cloud Run first. The domain, linkandsignal.com, is already bought, so the site prospects see comes first, at the owner's request.

**What it means:** pick from the top of the board, which starts with the public site (#3), then Cloud Run (#29), which puts it live on the domain. Where a flow step is a person's work, a person does it by hand for the MVP: qualifying intake, publishing approved posts, sizing requests, onboarding. Polish and the pieces no flow needs yet wait, without the label: llms.txt (#552), the website's pipeline page and example stories (#452, #453), the AI request assistant and LLM gateway, preview environments per request, access to client-hosted infrastructure, the system monitor dashboard, IoT and the other agents. The thinnest delivery path is managed hosting in projects we create. Anything that costs money (a load balancer, the relay VM, a paid model) still needs the owner's approval. The order is in the `github-project` skill.

## 2026-12-21: Search the web with LangSearch, and offer the agent companies' own sites

**Decision:** the leads agent can search the whole web with LangSearch (`AGENTS_SEARCH=langsearch`), with a key from a free account, no card. Its results are sorted in code before the model sees them: known directories, lists and free-host pages are left out, the websites a listing names are offered instead, and `read_website` refuses a known directory. OpenStreetMap (`osm`) stays as the search with no key, and `none` stays the default. This adds to "Give the leads agent a free web search" (#529, `docs/research/web-search.md`). (#568)

**Why:** OpenStreetMap failed on most real briefs: it knows a fixed list of kinds of business, rejects free wording, is often busy, and few businesses there list a website. Of the free web searches on 2026-12-21, Brave now wants a card, Ollama's web search answered 402 to a free account, and Google's is closed to new customers. LangSearch has a daily allowance with no card and refuses rather than bills when it's used up; in a trial it answered any wording in about 3 seconds. Exa and Tavily are as good on paper and fit the same interface if the allowance proves too small. Two thirds of the trial's results were directories and lists, and a small model follows the shape of a tool's result more reliably than an instruction, so the sorting is code, not prompt.

**What it means:** the key is a secret in `.env` (`AGENTS_LANGSEARCH_API_KEY`); the service refuses to start on `langsearch` without it. A search sends the query to LangSearch, never page text or leads. LangSearch publishes no number for its allowance (the dashboard shows it), at about 4,400 tokens a search. The list of directories in `internal/search/sites.go` grows as runs turn up new ones.

## 2026-12-20: Talk to the agents in their own app, through the gateway

**Decision:** staff talk to the agents in `apps/agents-web`, a web app of its own rather than a section of `apps/staff`, at the owner's request. It reaches the agents service only through the gateway's `/api/v1/agents` route, which only staff can use (`STAFF_AUTH`, and IAP in the cloud). Each agent describes its input as a JSON Schema in `GET /v1/agents`, built from its Go `Input` type (`agentkit.InputSchema`): an agent whose input has a `message` string gets a chat, and any other gets a form built from the schema. A run streams to the page as JSON lines (`?stream=events`). Each message is its own run for now. (#557)

**Why:** the agents service was internal only, and a browser can't reach it without the gateway's staff check. A schema from the agents' own types means a new agent shows up in the app with no change to the app, and the form can't drift from what the agent accepts. The terminal stream (`?stream=true`) is plain text, which a program can't read reliably, so the app gets its own format. Conversations need the agents service to keep sessions or take earlier turns, which is a bigger change than the app.

**What it means:** this is an exception to "every staff dashboard is a section of `apps/staff`" (2026-12-10). Every agent sets `Info.Input`, and the registry refuses one that doesn't. The gateway lets an agent run stream for up to 11 minutes, past its 30-second write timeout, and the app's nginx passes the stream on unbuffered. Conversations, where an agent remembers the earlier messages, are a later ticket.

## 2026-12-20: Test agents on gpt-oss-20b locally, and use GPT-6 Luna for customers

**Decision:** the owner tests agents on `gpt-oss:20b` in local Ollama, so testing costs nothing, and plain `AGENTS_MODEL=ollama` runs it. Customer chatbots, automations and agentic workflows will use OpenAI's `gpt-6-luna` through `AGENTS_MODEL=openai/gpt-6-luna`, bought from OpenAI itself, not through a reseller. Social media content (#555) is made on the laptop with FLUX 3 Image Klein (images) and FramePack (video) in ComfyUI. This replaces the Qwen3 14B default in the entry below; the adapter itself is unchanged. (#536)

**Why:** hosted models had to be cheap and sold by the company that makes them. On 2026-12-20, `gpt-6-luna` cost $0.10 per 1M input tokens and $0.50 per 1M output; Gemini 3.5 Flash-Lite, the closest rival, $0.30 and $2.50, so 3 to 4 times as much for our mostly-input work. Luna also scored higher on the closest public tests of agent work (Artificial Analysis: 46% against 34% on automating business tasks, though at its highest thinking level). OpenAI doesn't host its open models, and Google hosts them only in a billed Cloud project. Locally, nothing as good as Luna fits a 12 GB GPU: Qwen4 35B matches it on paper but is a 37 GB download. On the same leads briefs, Gemma 4 26B stopped with an empty answer in 2 of 5 runs, and `gpt-oss-20b` found the right Portland plumber in both runs, crashed in 2 of 7 on tool calls Ollama couldn't read, and scores above `qwen3:14b` on every published test the two share.

**What it means:** `AGENTS_MODEL` names the provider and the model in one setting (`ollama/gpt-oss-agents`, `openai/gpt-6-luna`), so switching is uncommenting one line in `.env`; the owner asked for this in review, replacing the separate model, URL and provider settings, and Gemini support was removed from the agents, since it had no key project (#539) and isn't in the plan. A fresh setup pulls `gpt-oss:20b` (13 GB) and makes the 24K-context variant in the agents README. A Luna key is the owner's, kept in `.env`, and a paid run needs the owner's approval; it hasn't been tested with our agents yet. Prompts tuned on `gpt-oss-20b` may behave differently on Luna, so check them on Luna before customers use them. Known follow-ups: retry a tool call Ollama can't read, and turn on OpenAI's strict tool calls. FLUX 3 Image Klein's license allows commercial use only under US$5M revenue, and FramePack's model carries Tencent's HunyuanVideo license, which excludes the EU, UK and South Korea.

## 2026-12-20: Run the agents on Qwen3 14B, with a hosted API as a separate choice

**Decision:** `AGENTS_MODEL=ollama` uses `qwen3:14b` by default. `AGENTS_MODEL=openai` points the same adapter at a hosted OpenAI-compatible API, by URL, model name and key. It's off by default, nothing falls back to it, and the owner approves the provider and its cost before a real key is used. (#536)

**Why:** Qwen3 14B (9.3 GB) is the largest Qwen3 that mostly fits the laptop's 12 GB GPU: the next size up, 30B, is 18.6 GB, and there is no 20B. A hosted API runs the same kind of open-weight model when the laptop is off or too slow, but it costs money per call and sends the prompts and the pages the agents read to the provider. So switching is a setting someone changes, not something the code does when Ollama is down.

**What it means:** the service refuses to start on `openai` without its URL, model and key, and says which is missing. The request caps apply to every model. With `AGENTS_SEARCH=osm` (#529), any model can search for companies; with the default search, only Gemini can, and the others check the companies in the brief. With a context long enough for a leads run, part of the model runs on the CPU: the agents README has the Ollama settings that took it from 2 to 20 tokens a second on the laptop. #537 still compares Qwen3 14B with other models.

## 2026-12-18: Reach Ollama through our own OpenAI-compatible model adapter

**Decision:** `AGENTS_MODEL=ollama` uses `llm.OpenAI`, our own `model.LLM` for OpenAI-compatible chat completions with tool calling, pointed at Ollama's `/v1`. (#536)

**Why:** ADK for Go ships only Gemini and Apigee models, not the OpenAI-compatible adapter the Python ADK has, which "Build every AI agent with ADK for Go" (2026-12-13) expected. Ollama's native `/api/chat` could set the context length per request, but the OpenAI format is the one hosted providers of open-weight models and the coming LLM gateway (#227) also speak, so the same model can later run hosted through the same adapter, by URL and key.

**What it means:** the context length is set on the Ollama side (`OLLAMA_CONTEXT_LENGTH`), not per request, and the adapter fails a call whose prompt filled the context instead of letting Ollama cut it silently. Only Gemini has web search built in; with Ollama, the leads agent searches OpenStreetMap (#529) or checks the companies in its brief.

## 2026-12-18: Coordinate parallel Claude Code sessions with a local session board

**Decision:** before changing code, each Claude Code session claims its ticket on a session board (`.claude/board/board.md` in the main checkout, gitignored), through `.claude/skills/session-board/scripts/board.sh`. A claim gets its own worktree in `.claude/worktrees/` on a branch from `origin/develop`, and one PR into `develop`. Claims record the paths each session changes, and locks cover what the sessions share on the machine: the local stack, bulk board edits and the release. (#541)

**Why:** the owner runs several Claude Code windows at once. Without a shared record they can take the same ticket, edit the same files in one checkout, or base a branch on unmerged work. We looked at a committed `board.md`, but every claim would then be a commit, and the file would conflict between branches. We also looked at using only the GitHub board, but its statuses say how far a ticket has got, not which session holds it, and GitHub can't give an atomic claim. A local file under `flock` is atomic, needs no network, and is shared by every worktree on the machine.

**What it means:** the GitHub board stays the source of what to build, its order and its status, and `claim` only moves a ticket from Backlog or Todo to In Progress. The session board only says who is doing what right now. A ticket and its parent or sub-issues can't be claimed by two sessions at once, and overlapping paths are refused, except for shared files (`Makefile`, lockfiles, `README.md`, `docs/decisions.md` and the like), which only warn. `board.sh check` runs before every push. PRs never stack: every branch starts from `origin/develop`, and a ticket that needs another claim's unmerged code waits. The board covers the sessions on one machine; a session on another machine, or in the cloud, coordinates through GitHub alone.

## 2026-12-13: Remove the agents' Gemini project while the agents use local models

**Decision:** `consultancy-agents-960073`, the unbilled project for the Gemini API key, is removed: Terraform stops managing it with `removed` blocks, and the owner deletes it by hand. This replaces "Keep the agents' AI API keys in their own project, with no billing" (2026-12-13). There is no Gemini key for now. (#539)

**Why:** the agents use Ollama locally and on the home lab first (next entry), so the owner doesn't need the Gemini project yet, and doesn't want to keep it around.

**What it means:** `AGENTS_MODEL=gemini` stays in the code but has no key project. A key from admin, dev or prod would be billed, because they have billing, so none may be created there. A deleted project's ID can't be reused: bringing Gemini back means a new unbilled project with a new ID, with the same billing precondition as before. Comparing models (#537) uses Ollama models only, and there is no hosted fallback when the home lab is offline.

## 2026-12-13: Serve the agents' models from the home lab first, through the tunnel

**Decision:** the home lab's models (#310) and its tunnel (#301) move to the top of the board, above MVP work. The agents use open-weight models on Ollama: locally on the same machine (#536), and in dev through the relay VM and the reverse SSH tunnel (#538). When the home lab is offline, runs fail with a clear error. The first home lab worker is the owner's laptop. Until the LLM gateway (#227) and the home lab service (#305) exist, the agents service calls Ollama directly through the tunnel; when they do, it moves behind them (#312). This changes "Put MVP work first, core-outwards within it" (2026-12-11) for these two parents only, and the route in "Build every AI agent with ADK for Go" (2026-12-13), which went through the gateway and the home lab service.

**Why:** the agents make many model calls while they're being built and tuned. Gemini's free tier runs out quickly and has no web search, and paid models cost more than the owner wants to spend before MVP. A 12 GB laptop GPU runs models close enough for lead work (gpt-oss 20B, Qwen3 14B) at no cost per call and with no daily limit. The tunnel is how cloud services reach those models without opening a port at home.

**What it means:** pick #536 Use Ollama models in the agents service first; it saves money locally without any cloud work. The tunnel tickets (#302 relay VM, #303 tunnel) are in Todo even though they're cloud work; Cloud Run egress (#304) and #538 wait for the first Cloud Run deploy (#29). Ollama has no authentication, so the worker puts a token in front of it (#311). When the laptop is off, dev agents can't run until it's back. The board's order is in the `github-project` skill.

## 2026-12-13: The admin project holds what dev and prod share

**Decision:** `consultancy-admin-960073` holds everything the consultancy runs once and shares between dev and prod, or uses to operate both: Terraform's state, service accounts and GitHub sign-in, as before, and now shared operations such as the domain, its DNS zone and operational tools for the owner. What runs per environment (services, databases, secrets, Artifact Registry) stays in dev and prod. This replaces "admin holds only what Terraform runs on, never app resources" from the GCP bootstrap (#169). (#371)

**Why:** the domain and other shared tools belong to neither environment. In prod, dev would depend on prod's project, and a copy in each would drift. The owner wants one place for what the consultancy controls across environments.

**What it means:** the admin project is applied from `main` only (by `terraform-shared`), so a change to shared operations ships with a release. It holds the state bucket and CI's identities, so anything added there gets least-privilege access, and nothing in it is public except what has to be, such as DNS. The agents' AI API keys stay in their own project, because that project must never have billing. The domain, linkandsignal.com, is the first shared resource: it's registered in the admin project and its zone lives there, while `dev.linkandsignal.com` is a zone in the dev project, delegated from it, so dev's records deploy from `develop` (#533).

## 2026-12-13: Keep the agents' AI API keys in their own project, with no billing

**Decision:** the Gemini API key comes from `consultancy-agents-960073`, a Terraform-managed project, Consultancy Agents, that never has a billing account. It holds only the agents' AI API keys; the agents service runs in dev and prod, and billing stays on for the admin, dev and prod projects. (#531)

**Why:** before MVP, the owner unlinked billing from every project so nothing could be charged, but that also locked Terraform out of its state bucket. Gemini bills only the project a key comes from: a key from a project with no billing can use only the free tier, and gets rate-limit errors (429) instead of charges, whatever the other projects do. Running an open model on the home lab (Gemma in Ollama) was considered too. It's free and unlimited, but needs an Ollama model adapter and hardware, and it stays in the home lab plan (#310) instead of blocking the agents now.

**What it means:** the projects root's plan fails if a billing account is ever linked to the agents project. The key is created by hand, so it's never in Terraform state (README, "Gemini API key"). Admins can manage keys there, and nothing else. Paid Gemini, including search grounding, would mean linking billing on purpose, which needs the owner's approval like any other cost.

## 2026-12-13: Build every AI agent with ADK for Go, in one agents service on Cloud Run

**Decision:** AI agents are built with Google's Agent Development Kit (ADK) for Go on Gemini Flash-Lite, and all of them live in one service, `apps/agents`, each as a package in `internal/agents/<name>`. The service runs on Cloud Run in consultancy-dev and consultancy-prod, like the other services, not on the home lab. Staff start runs, or scheduled workflows in the integrations service do. This replaces the `<name>-agent` folders in "Keep every project in apps/ and all shared code in packages/" (2026-12-12), the LangGraph and TypeScript agents app tried in #526, and the agents run as home lab jobs in "Re-plan around the B2B flow, one service per domain and a home lab" (2026-12-05). The home lab keeps the open-source models, their workers and the IoT network. (#87)

**Why:** ADK runs in Go, so the agents share `packages/go`, the Go Dockerfile, the Makefile and CI with the services, and the repo stays one backend language. It's made for Gemini, and its agents combine as steps or as each other's tools, so they can be reused. LangGraph in Python was the other choice: more mature and works with any model, but it would add a second language, and its strongest features (pausing for a person, saving progress) aren't needed while people review the agents' work in the staff dashboards. One app for every agent means one deploy and one model setup, and a new agent is a package, not a project. On Cloud Run the agents need no home lab job runner, and they keep working when the home lab is offline.

**What it means:** a new agent is a package with a `New(model.LLM)` constructor, added to the registry in `cmd/agents/main.go`. A fake model is the default locally and in tests; `AGENTS_MODEL=gemini` calls Gemini with a key from a project with no billing account (#521). ADK for Go is young (1.0 in 2026), so expect to read its source. An agent that needs a home lab model (the image generation agent, say) reaches it through the LLM gateway and the home lab service, with ADK's OpenAI-compatible adapter, which is still experimental. The home lab service no longer runs agents, only model and IoT jobs.

## 2026-12-12: Keep every project in apps/ and all shared code in packages/

**Decision:** everything that runs (Go services, web apps, and later agents and home lab code) is a folder in `apps/`, and everything shared is in `packages/`. `services/` and `pkg/` are gone: the services are in `apps/`, the Go library is `packages/go`, and the two shared Dockerfiles are in `infra/docker/`. The planned `agents/` and `homelab/` folders won't be created. This replaces the folders in "Lay the monorepo out by kind of component, with one staff app" (2026-12-10); the single staff app stays. (#289)

**Why:** splitting by kind spread the projects over up to four top-level folders, so finding one meant knowing what it was built with. `apps/` and `packages/` is the usual monorepo layout, and gives every project one place. Grouping by domain was considered again and not chosen: the staff app and the gateway span every domain.

**What it means:** the manifest says what a project is, not its folder: the Makefile, `make dev`, Playwright and CI treat an `apps/<name>` with a `go.mod` as a Go service, and one with a `package.json` as a web app. Names must be unique across `apps/`, so a service takes the plain name and its UI adds `-web` (`portal`, `portal-web`), agents are `<name>-agent` and home lab code is `homelab-<part>`. Go import paths changed to match. Older entries here keep the old paths.

## 2026-12-12: The gateway identifies staff and tells the services

**Decision:** the gateway decides who is staff. Only they reach the staff routes (`/api/v1/leads` and `/api/v1/me`), and the service behind gets their email in `X-Staff-Email`, which the gateway sets itself and drops from every client request. `STAFF_AUTH` picks how staff are identified: `local` makes everyone one test staff member, and `off` refuses everyone. (#323)

**Why:** the lead dashboard has to record who made each change, and staff sign-in through IAP (#27) comes later with the cloud work. With one check in one place, each service stays simple, and adding IAP changes only the gateway. The alternative was for every service to verify sign-ins itself, which repeats the check in each one.

**What it means:** the gateway won't start with `STAFF_AUTH=local` on Cloud Run, so a missing setting can't open the leads to the public. Until #27 adds IAP, cloud environments set `off`. Services trust the header, so they must stay private: only the gateway and other services may call them.

## 2026-12-12: Neon dev and prod are branches of one project

**Decision:** dev and prod are two branches of one Neon project on the Free plan. This replaces "one Neon project each for dev and prod" in "Neon Postgres for the primary database" (2026-11-28); the rest of that entry stays. (#173)

**Why:** this is how the owner set Neon up: one project and one API key to look after.

**What it means:** the branches have separate data and connection strings, but share the project's Free plan limits (100 CU-hours, 1 GB, 5 GB of transfer a month). Heavy use in dev can suspend prod, so the Cost check shows the whole project's use next to each branch's. Before prod has clients, move it to its own project or a paid plan. A branch starts as a copy of its parent, roles and passwords included, so give dev and prod different passwords.

## 2026-12-12: Build the business flow before the complex GCP work

**Decision:** MVP work still comes first on the board, but the rings change. After the foundations come the core services (workflows, object storage, the admin service) and the business flow (leads, email, intake, pricing, proposals, agreements, e-signature, payments, client operations, then login and the portal). Cloud runtime and operations (Cloud Run, edge routing, IAP, production deployment, observability, backups) follow them. This replaces the ring order in "Prioritize from the core of the platform outwards" (2026-12-10) and "Put MVP work first, core-outwards within it" (2026-12-11); putting `MVP` tickets first stays. The order is in the `github-project` skill.

**Why:** the owner wants the business services and workflows built first. The local-first rule makes that possible: they run with `make dev` or `make up`, using local implementations and fakes, so they don't need the cloud work.

**What it means:** Todo holds the locally buildable business flow tickets, and cloud-only tickets wait in Backlog, including cloud-only sub-issues of a parent in Todo. Nothing new is deployed until the cloud ring starts, so problems that only show up on GCP will surface later.

## 2026-12-12: One database per service, migrated by hand per environment

**Decision:** each service with a database has its own, named after it (`lead`), on the environment's Postgres server. Its migrations are plain SQL files in `services/<name>/migrations`, applied by hand with `make migrate` (local), `make migrate-dev` and `make migrate-prod`, which cover every service. Local is the docker-compose Postgres; dev and prod are Neon, from connection strings in `.env`. (#322)

**Why:** one script over `psql` is enough while there are few tables, and the owner wants to choose when each environment changes. The alternative was goose built into each service's binary, with a check at startup (PR #516): more code and wiring than the platform needs yet.

**What it means:** migrate dev, check it, then migrate prod, before deploying code that needs the change. There is no automatic rollback: write a new migration that undoes the change. Running migrations in the deploy stays open in #180. This changes "Local runs never use Neon" in one way: the `-dev` and `-prod` make targets reach Neon from your machine, but services run locally still don't.

## 2026-12-11: Put MVP work first, core-outwards within it

**Decision:** the board puts every `MVP` ticket, parent or sub-issue, above every other ticket, so each status column starts with MVP work. Each group keeps the core-outwards ring order (foundations first, AI agents and plugins last), with each parent followed by its sub-issues. The `epic: system` node tickets stay last. This replaces the order in "Prioritize from the core of the platform outwards" (2026-12-10); the rings themselves stay. The MVP scope was re-checked against the system architecture at the same time: the lead service and lead dashboard, the admin service's client accounts, the workflow engine core with Postgres-backed runs, staff access through IAP and the edge routing decision, and the pricing, written plan and exit terms (with their legal review) joined it; embedded video calls and the consultant task queue left it. The prospect workspace and the client request pipeline stay out: the first written plan is drafted by hand from discovery.

**Why:** with every ticket on the board, core-outwards put hundreds of non-MVP tickets (API contracts, audit logging, delivery tooling) ahead of what a first client needs. Ordering the rings inside the MVP still builds each piece on finished work beneath it, without delaying the first signed client.

**What it means:** pick work from the top of the board. A new parent goes in its ring, in the MVP group if it carries the `MVP` label. Adding or removing the label moves it between the groups, so re-run the order after any label change.

## 2026-12-11: Gate releases on the Playwright sanity suite, with a free soft gate

**Decision:** every PR into `main` runs the whole Playwright suite as the **Release QA** check ([release-qa.yml](../.github/workflows/release-qa.yml)). On failure the workflow turns the PR back into a draft, which GitHub won't merge, comments with the failing tests by ticket, and triages them on the board like the nightly run: tickets in QA go back to In Progress, and regressions in Done features get a `BUG:` ticket. A later passing run says the release can be marked ready; the workflow never marks it ready or merges.

**Why a soft gate:** the repo is private on GitHub Free, which has no branch protection or rulesets, so GitHub can't make a check required. GitHub Pro (about $4 a month) would allow a hard gate. A draft is the strongest block available for free. The owner can still mark a held release ready by hand, so marking it ready is a deliberate override, not an accident.

**What it means:** the Release QA check is the QA process for releases. Tests name the ticket they verify (`@ticket-N`), so a failure lands on the right ticket. `make web-e2e` runs the same suite locally. If the repo moves to GitHub Pro or goes public, make Release QA a required check on `main` (with the checks in #53) and keep the draft step as the visible signal.


## 2026-12-10: Lay the monorepo out by kind of component, with one staff app

**Decision:** each kind of component has one top-level folder, built, tested and deployed the same way as the others in it. A folder is created when its first component arrives, not before.

| Folder | Holds | Built and deployed as |
|---|---|---|
| `services/<name>/` | Go services, one module each in `go.work` | the shared `services/Dockerfile`, on Cloud Run |
| `apps/<name>/` | static web apps (React, TypeScript, Vite), npm workspaces | a static build, on Cloud Storage |
| `packages/<name>/` | TypeScript shared by two or more apps (API client, UI) | built with the apps that use it |
| `agents/<name>/` | AI agents in Go | binaries run by the home lab's agent runner |
| `homelab/<part>/` | code and config that run on the home lab, not in GCP | Bash and Go, set up on the home lab machines |
| `pkg/` | Go shared by two or more services | built into the services |
| `infra/terraform/` | all GCP infrastructure | Terraform roots, applied by CI |

Each component in [system-architecture.md](system-architecture.md) has a place:

- **Services:** `gateway`, `workflows` (the integrations service), `website` (the consultancy web service behind the public site: Contact Us and intake), `lead` (with the leads DB), `portal` (the customer portal, with the client request pipeline), `admin`, `email`, `llm-gateway`, `export` (the client data export job, a Cloud Run job), `homelab` and `iot`. Documenso has no folder: Terraform deploys its upstream image.
- **Apps:** `site` (the public website, today's `web/`), `staff` (one app behind IAP for staff, with a section for each dashboard: lead, integrations, home lab admin and system monitor), `portal` (the customer portal's UI) and `web-plugin` (the AI web plugin, a browser extension).
- **Agents:** `leads`, `content` (social media), `images`, `research` and `rnd`.
- **Home lab:** `tunnel` (the reverse SSH tunnel and relay), `workers`, `models` (serving the open-source models) and `iot` (the micro-lab network and devices).

**Why:** the platform is growing from one service and one web app into about a dozen services, several apps, agents and home lab code. Grouping by kind lets the Makefile, CI, `make dev` and the scaffolding skills loop over each folder, so adding a component doesn't mean editing shared files. Two other layouts were considered:

- **By domain** (`domains/lead/{service,dashboard,agent}`) keeps related code together, but mixes Go and TypeScript in every folder, so each build, CI job and skill has to handle every kind.
- **Minimal change** (keep `web/`, make the dashboards routes in it) is the least work, but ships the public site and the IAP-protected staff dashboards as one bundle.

The four dashboards are one staff app, not four: one build, one bucket and one IAP sign-in for the same people. A dashboard can be split out later if it needs different access.

**What it means:** `web/` moves to `apps/site/`, and the Makefile, CI, Dockerfiles and docker-compose follow (#291). The add-go-service and add-web-page skills scaffold into these folders, and add-web-page can start a new app (#293). The system architecture shows the dashboards as sections of one staff app.

## 2026-12-10: Prioritize from the core of the platform outwards

**Decision:** the board is ordered from the core of the platform outwards, in rings: foundations; runtime and access (including login); core platform services (workflows, storage, observability, backups, audit logging, the admin service); the core business domain (lead service, customer portal, request pipeline, proposals, agreements, payments); delivery; the client-facing surface (website, timeline, demos, video calls); growth tooling; the home lab; and AI agents and plugins. The `epic: system` node tickets stay last. The order is in the `github-project` skill.

**Why:** the earlier order followed the MVP path to win and sign a client, which pulled peripheral pieces such as the website and video calls ahead of the services they depend on. Building the core first means each ring builds on finished work beneath it.

**What it means:** pick work from the top of the board. A new parent goes in the ring it belongs to, not by how soon a client sees it. The `MVP` label still marks what the MVP needs, but it no longer sets the order.

## 2026-12-06: System architecture diagrams, with a ticket per node

**Decision:** [system-architecture.md](system-architecture.md) draws the whole system as an overview and one diagram per layer, built from the whiteboards in [initial-architecture.md](initial-architecture.md) and the decisions here. Each node has one ticket in a new `epic: system`, grouped by layer. A node ticket holds the node's spec as acceptance criteria and lists the tickets that build it; those keep their own epics.

**Why:** the whiteboards are separate views (VPC, internal apps, delivery, L2C, B2B), and no one place showed how they fit together or which work builds each part. The other option, moving the existing tickets into `epic: system`, would have emptied platform init, platform and home lab and reshuffled the priority order.

**What it means:** a PR that adds, removes or changes a node updates its diagrams, the node catalog and the node's ticket. The whiteboards doc stays as the record of the whiteboards.

## 2026-12-05: Re-plan around the B2B flow, one service per domain and a home lab

**Decision:** the platform follows the owner's architecture whiteboards, drawn in [initial-architecture.md](initial-architecture.md):

- One Go service on Cloud Run per domain (lead, customer portal, consultancy web, admin, home lab, IoT), with static dashboards on Cloud Storage.
- The existing `workflows` service is the whiteboards' "integrations service". It keeps its name; there is no separate integrations service.
- A home lab (open-source models, workers, agents, IoT) connects to GCP through a free-tier Compute Engine relay, IAP and a reverse SSH tunnel.
- Each managed-hosting client gets its own `<client>-dev` and `<client>-prod` GCP projects and its own repos, which are transferred at offboarding.
- E-signatures stay on self-hosted Documenso (#230).
- The project board gets two new epics: `epic: delivery` (split out of operations) and `epic: home lab`. The old lifecycle tickets are re-mapped, not closed; the lead service replaces the separate open-source CRM (#16).

**Why:** the business model changed. An offshore client operations team and a sales closer do the selling, helped by AI agents for research, outreach and content. Delivery runs on Claude Code skills and subagents. The earlier plan of a gateway, one generic workflows service and automated sales steps didn't match that.

**What it means:**

- How traffic reaches the dashboards and services, and whether the gateway stays, is still open (#294). A global load balancer costs about $18/month, so it needs the owner's approval.
- The repo layout changes to fit (#289).
- CLAUDE.md holds only standards. Where work stands is on the board.

## 2026-11-28: Neon Postgres for the primary database

**Decision:** the services use Postgres. In dev and prod it's [Neon](https://neon.com)'s free plan, with one Neon project each for dev and prod. Locally it's the docker-compose Postgres (`make up`), never Neon. (#173, #174)

**Why:** the services need a relational database at $0, and Cloud SQL, Google's managed Postgres, isn't free. These were the options:

| Option                           | Cost                                                       | Trade-offs                                                                                                                                                                |
| -------------------------------- | ---------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Cloud SQL                        | About $9/month per instance, so about $18 for dev and prod | Managed and inside GCP, but not free                                                                                                                                      |
| Postgres on the free e2-micro VM | $0 (one VM per billing account)                            | We'd run backups, upgrades and security ourselves, and the one free VM would be shared by dev and prod                                                                    |
| Neon free plan                   | $0                                                         | Managed Postgres with backups. It scales to zero when idle, so the first connection after a quiet spell takes a few seconds, and the free plan limits storage and compute |
| Supabase free plan               | $0                                                         | Like Neon, but a free project is paused after a week without use                                                                                                          |
| Firestore                        | $0 within its free quota                                   | A document database, so no SQL or joins, and the data model would change                                                                                                  |

Neon is plain Postgres, so the same driver and SQL work locally and in the cloud, and moving to Cloud SQL later is a change of connection string.

**What it means:**

- Each environment's connection string is in its `database-url` secret in Secret Manager. Terraform creates the secret without a value, admins add the value with gcloud, and services read the `latest` version. See "Database connection strings" in the README.
- The Neon projects themselves are made by hand in the Neon console, not with Terraform.
- Neon accepts connections from anywhere, but only with the password, over TLS (`sslmode=require`).
- Services wait up to 30 seconds for the first connection, to cover Neon waking up.
- A service that uses the database fails `/readyz` while the database is unreachable.
- Staying within the free plan's limits matters: anything paid needs the owner's approval first.
