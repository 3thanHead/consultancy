# System architecture

The whole system: every part of the platform, the home lab, the client organizations we work with and the outside services we use, and how the business flows move through them. It combines the whiteboard diagrams in [initial-architecture.md](initial-architecture.md) with the choices in [decisions.md](decisions.md). It shows the target, not what is built today.

The [overview](#overview) shows the layers and how they connect, and each layer then has its own diagram. A node keeps the same name in every diagram it appears in.

Each node has one ticket in `epic: system`. A node ticket says what the node is, how it connects and how to check it, and lists the tickets that build it under "Built by". The [node catalog](#node-catalog) maps each node to its ticket. When a node is added, removed or changed, update its diagrams, the catalog and the node's ticket in the same PR, and add an entry to [decisions.md](decisions.md) if it replaces an earlier choice.

Two decisions are still open, and the diagrams show them as open:

- **How traffic reaches the sites and services** (#294): a global load balancer with NEGs costs about $18/month, so it needs the owner's approval.
- **Whether the gateway stays** in front of the services (#296).

In every diagram, solid arrows are requests and data, and dotted arrows are deploys, health checks and access control.

## Overview

The layers, and the main paths between them. Dev and prod have the same layout, so an environment project is drawn once.

```mermaid
flowchart TB
    PEOPLE(["People: prospects, clients, client operations team, sales closer, owner and staff"])
    GH["GitHub: repos, boards, skills, CI/CD"]
    GCPORG["GCP organization: admin, internal and client projects"]
    EDGE["Edge and access"]
    SITES["Static sites and dashboards (Cloud Storage)"]
    RUN["Services (Cloud Run)"]
    DATA["Data, secrets and observability"]
    EXT["External providers"]
    HOME["Home lab: workers, open-source models, IoT"]
    CORG["Client organizations"]

    PEOPLE --> EDGE
    EDGE --> SITES
    EDGE --> RUN
    SITES --> RUN
    RUN --> DATA
    RUN <--> EXT
    RUN <-->|relay and tunnel| HOME
    PEOPLE --> GH
    GH -.->|Terraform| GCPORG
    GCPORG -.- EDGE
    GH -.->|access and transfer| CORG
```

## Code to cloud

How a change gets from GitHub to the GCP projects, including the preview of each client request. Tickets: #354, #365, #369, #462.

```mermaid
flowchart LR
    OWNER(["Owner and staff"])

    subgraph GH["GitHub"]
        SKILLS["Claude Code skills and subagents"]
        MONO[Consultancy monorepo]
        CREPO[Client repos]
        BOARD["Project boards"]
        GATES["Claude review and Cost check"]
        ACT["Actions CI/CD"]
    end

    subgraph QA["QA testing"]
        SAN[Sanity test pipeline]
        E2E[End-to-end testing]
        PW[Playwright feature testing]
    end

    OWNER --> SKILLS
    SKILLS --> MONO
    SKILLS --> CREPO
    SKILLS --> BOARD
    MONO --> ACT
    CREPO --> ACT
    GATES --> ACT
    QA --> ACT
    ACT --> WIF["Workload Identity Federation"]
    WIF --> TF[Terraform]
    ACT -->|images| AR[Artifact Registry]

    subgraph GCP["GCP organization (free tier by default, with budgets and org policies)"]
        ADMINP["consultancy-admin: shared operations (Terraform state, CI identities, domain and DNS)"]
        subgraph INT["Internal projects"]
            CDEV[consultancy-dev]
            CPROD[consultancy-prod]
        end
        subgraph CLI["Client projects (one pair per managed-hosting client)"]
            EDEV["example-company-dev"]
            EPROD["example-company-prod"]
            MSVC["Managed service"]
            PREV["Preview environments (one per request)"]
        end
    end

    TF -->|state| ADMINP
    TF -.->|develop| CDEV
    TF -.->|main, approved| CPROD
    TF -.-> EDEV
    TF -.->|approved| EPROD
    EPROD --- MSVC
    EDEV --- PREV
    ACT -.->|request previews| PREV
    AR -.-> CDEV
    AR -.-> CPROD
```

## Requests and access

Who reaches what, and through which door. Prospects get a limited portal workspace before signing, and clients reach their request previews through the same sign-in. Tickets: #376, #382, #460, #462.

```mermaid
flowchart LR
    PROS([Prospect])
    CLIENT([Client user])
    OPS(["Client operations team (offshore)"])
    CLOSER([Sales closer])
    OWNER(["Owner and staff"])

    subgraph EDGE["Edge and access"]
        DNS["DNS (linkandsignal.com, #533), NEG and global IP (#294)"]
        IAP[IAP]
        IDP[Identity Platform]
        GW["API gateway (#296)"]
        IAM["IAM and service accounts"]
    end

    subgraph SITES["Static sites (Cloud Storage)"]
        WEB[Consultancy public website]
        subgraph STAFF["Staff app (one app, a section per dashboard)"]
            LDASH[Lead dashboard]
            IDASH[Integrations dashboard]
            HLDASH[Home lab admin dashboard]
            SYS[System monitor dashboard]
        end
        AGWEB["Agents chat app (#558)"]
    end

    subgraph RUN["Services (Cloud Run)"]
        WSVC["Consultancy web service (intake)"]
        LSVC["Lead service and leads DB"]
        PORTAL[Customer portal]
        REQ[Client request pipeline]
        ADMIN[Admin service]
        ISVC["Integrations service (workflows)"]
        HLSVC[Home lab service]
        AGSVC[Agents service]
    end

    PREV["Preview environments (one per request)"]

    PROS --> DNS
    DNS --> WEB
    DNS --> GW
    WEB -->|Contact Us, intake| GW
    GW --> WSVC
    WSVC -->|new lead| LSVC
    CLIENT --> IDP --> PORTAL
    PROS -->|"workspace before signing (limited)"| IDP
    PORTAL --> REQ
    IDP -->|clients only| PREV

    OPS --> IAP
    CLOSER --> IAP
    OWNER --> IAP
    IAP --> LDASH --> LSVC
    IAP --> IDASH --> ISVC
    IAP --> HLDASH --> HLSVC
    IAP --> SYS
    IAP --> AGWEB -->|runs, through the gateway| AGSVC
    IAP --> ADMIN
    IAP -->|staff sizing| REQ
    SYS -.->|health| RUN
    IAM -.->|service accounts| RUN
    ADMIN -.->|staff, clients, access| IAM
```

## Services and integrations

What each service does in the lifecycle, and the outside services it calls. The client request pipeline sits on the customer portal: it clarifies requests through the LLM gateway, and approved requests reach the client's board through the integrations service and its GitHub App. Tickets: #389, #430, #460, #461, #464.

```mermaid
flowchart LR
    PROS([Prospect])
    BOARD["Project boards"]

    subgraph RUN["Services (Cloud Run)"]
        WSVC["Consultancy web service (intake)"]
        LSVC["Lead service and leads DB"]
        ISVC["Integrations service (workflows)"]
        PORTAL[Customer portal]
        REQ[Client request pipeline]
        EXPORT[Client data export job]
        DOCU["Documenso (e-sign)"]
        MAIL[Email service]
        LLM[LLM gateway]
        HLSVC[Home lab service]
        IOTSVC[IoT service]
        subgraph AGENTS["Agents service (ADK for Go, human review)"]
            AG1[Leads agent]
            AG2[Social media content agent]
            AG3[Image generation agent]
            AG4[Continuous research agent]
            AG5["R&D agent"]
        end
    end

    WP["AI web plugin (staff browser)"]
    AGWEB["Agents chat app (staff)"]

    subgraph EXT["External providers"]
        PAY[Payment provider]
        CAL["Calendar and video meetings"]
        SOC["Social media, LinkedIn and paid ads"]
        CLAUDE["Claude API"]
        OPENAI["OpenAI API (gpt-6-luna)"]
    end

    SOC -->|visitors, through the website| WSVC
    WSVC -->|new lead| LSVC
    LSVC -->|proposal accepted| ISVC
    ISVC -->|NDA, MSA, SOW| DOCU
    ISVC -->|deposits, invoices| PAY
    ISVC -->|bookings| CAL
    ISVC --> MAIL
    ISVC -->|activate| PORTAL
    BOARD -->|progress| PORTAL
    PORTAL --> REQ
    REQ -->|clarify| LLM
    REQ -->|approved requests| ISVC
    ISVC -->|"tickets (GitHub App)"| BOARD
    ISVC -->|"monthly report, request notices"| MAIL
    PORTAL -->|export| EXPORT
    MAIL -->|outreach, notices| PROS
    LLM --> CLAUDE
    LLM -->|open-source models| HLSVC
    ISVC -->|scheduled runs| AGENTS
    WP --> AG1
    AGWEB -->|"any agent, through the gateway"| AGENTS
    AG1 -->|unreviewed leads| LSVC
    AG2 -->|after approval| SOC
    AGENTS -.->|"customer chatbots and automations, paid, owner-approved"| OPENAI
    AG3 -->|open-source models| LLM
```

## Data and observability

Where data, secrets and logs go, including each client project's cloud costs (for the portal, monthly report and bills) and client data exports. Tickets: #402, #407, #461, #463.

```mermaid
flowchart LR
    OWNER(["Owner and staff"])
    RUN["Services (Cloud Run)"]
    SYS[System monitor dashboard]

    subgraph DATA["Data"]
        NEON[(Neon PostgreSQL)]
        CACHE["Go in-memory cache (per instance)"]
        SM[Secret Manager]
        FILES["Private file buckets (Cloud Storage)"]
        AUDIT[Audit log]
    end

    subgraph OBS["Observability"]
        LOGS["Cloud Logging, traces and errors"]
        ALERTS["Uptime, error and budget alerts"]
        COSTS["Client cost data (per-project billing)"]
    end

    EXPORT[Client data export job]
    CLIENTP["Client projects"]

    CLIENTP -.->|costs| COSTS
    COSTS -->|allowance, report, bills| RUN
    RUN --> EXPORT
    EXPORT -->|archive, signed link| FILES
    RUN <--> NEON
    CACHE -.- RUN
    RUN --> SM
    RUN --> FILES
    RUN --> AUDIT
    RUN --> LOGS --> ALERTS --> OWNER
    SYS -.->|health| RUN
```

## Home lab

How Cloud Run reaches the home network, and what runs there: the open-source models, the workers that serve them, and the IoT network. The home lab runs only the consultancy's own operations that would cost too much to run often on hosted models, such as lead generation and social media images and video; client work never runs there ([decisions](decisions.md), 2026-12-28). The agents run in the agents service on Cloud Run. For now they call the home lab's Ollama directly, through the relay VM and the tunnel (#538); once the LLM gateway and the home lab service exist, they reach home lab models only through them (#312). Ticket: #410.

```mermaid
flowchart LR
    subgraph GCPSIDE["consultancy-dev and consultancy-prod"]
        AGENTS["Agents service (ADK for Go)"]
        LLM[LLM gateway]
        HLSVC[Home lab service]
        IOTSVC[IoT service]
        EG[Cloud Run egress]
        CE["Compute Engine relay VM (e2-micro)"]
    end

    subgraph HOME["Home lab"]
        RSSH[Reverse SSH tunnel]
        LAPI[Local APIs]
        WK[Workers]
        OSM[Open-source models]
        IOTNET[IoT micro-lab network]
    end

    AGENTS -->|open-source models| LLM
    AGENTS -.->|"for now, #538"| EG
    LLM --> HLSVC
    HLSVC --> EG -->|IAP| CE
    CE <--> RSSH
    RSSH <--> LAPI
    LAPI --> WK
    WK --> OSM
    IOTNET -->|telemetry| IOTSVC
```

## Client organizations

How we work with a client's own systems during delivery and at offboarding. Ticket: #425.

```mermaid
flowchart LR
    subgraph GH["GitHub"]
        ACT["Actions CI/CD"]
        CREPO[Client repos]
        OT[Ownership transfer]
    end

    ADMIN[Admin service]
    FILES["Private file buckets (Cloud Storage)"]
    MSVC["Managed service"]

    subgraph CORG["Client organization"]
        CAUTH["Auth and identity"]
        VPN["VPC / VPN"]
        VC[Version control]
        CDOCS[Document storage]
    end

    ACT --> CAUTH
    CAUTH --> VPN
    CREPO --> OT --> VC
    CDOCS --> FILES
    ADMIN -.->|records access| CAUTH
    MSVC --- CORG
```

## Business flows

Each flow, traced through the nodes it uses. Steps done by a person are marked "(person)"; nothing an agent produces is sent or published without a person's approval.

1. **Lead to contract.** The leads agent (in the agents service) and the AI web plugin find prospects and add them to the lead service as unreviewed leads. Paid ads and social posts bring visitors to the public website, and Contact Us reaches the consultancy web service, which creates a lead. The client operations team (person) works leads on the lead dashboard (calls, LinkedIn, cold email through the email service) and hands qualified ones to the sales closer (person). The closer's accepted proposal starts a workflow in the integrations service, which sends the NDA, MSA and SOW through Documenso and takes the deposit through the payment provider.
2. **Onboarding and the portal.** After the first conversation, the client operations team (person) opens a limited portal workspace for the prospect, who signs in through Identity Platform and adds and ranks requests; the written plan is built from them. When the agreements are signed, the workflow turns the workspace into the client's full account. The client sees their project, requests, documents, invoices and progress, which comes from the client project's board and repo.
3. **Client requests.** Every change goes through the client request pipeline in the customer portal: the client submits a request, clarifies it with the AI assistant (through the LLM gateway), and staff (person) size it through IAP. The client approves and ranks it, and the integrations service creates the ticket on the client's board through the GitHub App. Delivery builds it, CI deploys a preview environment in the client's dev project, and the client (person) accepts it before it is released. Notices go out through the email service.
4. **Delivery.** Claude Code skills and subagents work in the client's repo, one per client, which holds the services of all their projects; each project has its own board. The workflows service sets up each project with the workflow template for its project type. Actions runs the QA pipelines, the Claude review and the Cost check, then deploys through Terraform to the client's dev project, and after the client's acceptance and an approval, to their prod project. Access to the client's identity, network, version control and documents is granted for the engagement and recorded in the admin service.
5. **Managed service or offboarding.** A managed-hosting client's services run in their prod project as a managed service, with uptime checks and support billed monthly. Each month a scheduled workflow sends the client a report (requests delivered, allowance used, uptime and their project's cloud costs from the client cost data) by email and in the portal. A client can run the data export job at any time to get their code and data. At offboarding the repos and projects are transferred to the client and our access is removed.
6. **Platform deployment.** A merge to `develop` deploys consultancy-dev, and a merged release PR to `main` deploys consultancy-prod, through Workload Identity Federation and Terraform, with images from Artifact Registry. Terraform state lives in consultancy-admin.
7. **Home lab jobs.** Cloud Run services reach the home lab only through the home lab service: egress to the relay VM through IAP, then the reverse SSH tunnel to the local APIs. Workers run the open-source models for the consultancy's own operations; the LLM gateway lets internal agents use them, and sends client-facing calls to a hosted model. Until the gateway exists, the agents service reaches the workers' Ollama directly through the relay and the tunnel (#538).
8. **Agent runs.** Every agent runs in the agents service on Cloud Run, built with ADK for Go, on open-weight models on Ollama (`gpt-oss:20b`): locally, and through the tunnel to the home lab (#536, #538). Customer chatbots and automations will use OpenAI's `gpt-6-luna`, which costs money per call, so the owner approves it first. Staff start a run from the agents chat app (`apps/agents-web`, through the gateway), or a scheduled workflow in the integrations service does. An agent that needs an open-source model reaches it through the LLM gateway. The image generation agent runs a ComfyUI workflow (FLUX 3 Image Klein) on a home lab worker and keeps each picture in object storage, marked AI-generated and pending review (#332); locally it calls ComfyUI directly, and in the cloud it will go through the relay and the tunnel, like Ollama. What an agent produces (leads, posts, images, research notes) goes to the service that owns it as a draft, and a person approves it before it is sent or published.
9. **Monitoring.** Every service logs to Cloud Logging. Uptime, error and budget alerts reach the owner, and the system monitor dashboard shows the health of every node.

## Node catalog

Each node's `epic: system` ticket, and the tickets that build it. A node's ticket is done when the tickets that build it are done and its own acceptance criteria pass.

### Define the system architecture and one ticket per node (#350)

| Ticket | Node | Built by |
|---|---|---|
| #351 | Draw the system architecture diagram and node catalog | This doc (#349) |
| #352 | Keep the system diagram and node tickets in sync with design changes | This doc (#349) |
| #353 | Map each offered service to the system nodes that deliver it | #335, #20 |

### Run source control, CI/CD and delivery tooling on GitHub (#354)

| Ticket | Node | Built by |
|---|---|---|
| #355 | Keep the consultancy monorepo layout for services, dashboards, agents and the home lab | #289, #290, #291, #293 |
| #356 | Run CI/CD for every pull request and release with GitHub Actions | #53, #194, #195, #196, #46, #47, #65 |
| #357 | Authenticate GitHub Actions to GCP with short-lived credentials only | #45 |
| #358 | Store service images in Artifact Registry within the free tier | #46, #197 |
| #359 | Manage all infrastructure with Terraform roots, modules and remote state | #40, #41, #42, #8, #348 |
| #360 | Gate every pull request with the Claude review and the Cost check | `.github/workflows/claude-review.yml`, `.github/workflows/cost-check.yml`, #345 |
| #361 | Track all work on GitHub project boards with automatic status moves | `.github/workflows/board-status.yml`, #140, #443, #11 |
| #362 | Drive consultancy and client work with Claude Code skills and subagents | #344, #38, #143 |
| #363 | Create each client's repo with the project type workflows | #144, #345, #611, #638 |
| #364 | Transfer client repositories and GCP projects to the client at offboarding | #347, #162, #163, #32 |

### Test the system with sanity, end-to-end and Playwright pipelines (#365)

| Ticket | Node | Built by |
|---|---|---|
| #366 | Run a sanity test pipeline on every pull request and deploy | #10, #52 |
| #367 | Run end-to-end tests across services on the compose stack | #51, #196 |
| #368 | Run Playwright feature tests for every site and dashboard | #298 |

### Lay out the GCP organization, projects and budgets (#369)

| Ticket | Node | Built by |
|---|---|---|
| #370 | Keep the GCP organization, billing and budget alerts in Terraform | #169, #171, #172, #531, #539 |
| #371 | Run what dev and prod share in the consultancy-admin project: Terraform state, CI identities, and shared operations such as the domain | #169 (`infra/terraform/projects/admin.tf`, `state.tf`) |
| #372 | Run the internal apps in the consultancy-dev project | #22, #44 |
| #373 | Run production in the consultancy-prod project | #22, #21, #65 |
| #374 | Create an isolated dev project for each managed-hosting client | #297, #8, #76 |
| #375 | Create an isolated prod project for each managed-hosting client | #297, #166 |
| #462 | Run preview environments for client requests in client dev projects | #76, #444 |

### Control traffic and access at the edge (#376)

| Ticket | Node | Built by |
|---|---|---|
| #377 | Route the domain to sites and services with DNS, NEGs and a global IP | #533, #294, #295, #66 |
| #378 | Protect staff dashboards and internal endpoints with IAP | #27, #50, #275 |
| #379 | Give every service and pipeline a least-privilege service account | #27, #49, #338 |
| #380 | Sign in prospects, clients and staff with Identity Platform | #28, #78, #79, #80, #276, #457 |
| #381 | Decide and run the API gateway in front of the services | #296, #206, #207, #208, #209 |

### Serve the public site and dashboards from Cloud Storage (#382)

The public website (`apps/site`), the staff app (`apps/staff`) and the agents chat app (`apps/agents-web`) are separate builds. The four staff dashboards are sections of the one staff app, behind IAP ([decisions](decisions.md), 2026-12-10). The agents chat app, where staff talk to any agent, is its own app, also behind IAP ([decisions](decisions.md), 2026-12-20).

| Ticket | Node | Built by |
|---|---|---|
| #383 | Host static sites and private files on Cloud Storage | #213, #214, #215, #216, #294, #439, #458 |
| #384 | Publish the consultancy public website | #3, #68, #69, #70, #333 |
| #385 | Run the lead dashboard on the lead service | #323, #324, #326 |
| #386 | Run the integrations dashboard on the workflows service | #299 |
| #387 | Run the home lab admin dashboard on the home lab service | #309 |
| #388 | Show every node's health on the system monitor dashboard | #300, #201 |
| #558 | Run the agents chat app for staff on the agents service | #557 |

### Run the domain services on Cloud Run (#389)

| Ticket | Node | Built by |
|---|---|---|
| #390 | Run every service on Cloud Run with free-tier scaling | #29, #47, #180 |
| #391 | Run the consultancy web service behind the public website | #19, #93, #94, #95, #96 |
| #392 | Run the lead service with the leads database | #321, #322, #88, #89, #92, #468, #469 |
| #393 | Run the customer portal service for prospects and clients | #31, #81, #82, #83, #445, #346, #438, #457 |
| #394 | Run the admin service for staff, clients and access | #340, #341, #342, #343, #338 |
| #395 | Run the integrations service (workflows) for business processes and integrations | #4, #269, #59, #60, #272, #273, #274, #275, #276, #286, #287, #443, #454 |
| #396 | Run the home lab service as the GCP side of the home lab | #305, #306, #307, #308 |
| #397 | Run the IoT service for telemetry | #317, #319, #320 |
| #398 | Run self-hosted Documenso for e-signatures | #230, #231, #232, #233, #234, #235, #236 |
| #399 | Run the email service for transactional and outreach mail | #9, #84, #85, #86, #328 |
| #400 | Run the LLM gateway for agents and client chatbots | #223, #227, #228, #312, #440 |
| #401 | Run managed services for hosted clients | #39, #297, #166, #168, #441, #445, #454, #455, #459, #467 |
| #460 | Run the client request pipeline in the customer portal | #438, #439, #440, #441, #442, #443, #444, #445, #457 |
| #461 | Run the client data export job | #458, #448 |

### Store data, cache and secrets (#402)

| Ticket | Node | Built by |
|---|---|---|
| #403 | Store service data in Neon PostgreSQL | #173, #177, #178, #185, #186, #187, #188, #220, #221, #222, #278 |
| #404 | Add a shared Go in-memory cache for the services | #273 |
| #405 | Keep every secret in Secret Manager and local env files | #181, #182, #183, #184 |
| #406 | Record an audit log of access and changes | #210, #211, #212 |

### Observe the system and control its cost (#407)

| Ticket | Node | Built by |
|---|---|---|
| #408 | Send structured logs, traces and errors to Cloud Logging | #201, #202, #203, #204, #205 |
| #409 | Alert on downtime, errors and spend | #67, #171, #205 |
| #463 | Report each client project's cloud costs | #459, #455, #445 |

### Connect the home lab to GCP (#410)

| Ticket | Node | Built by |
|---|---|---|
| #411 | Run the Compute Engine relay VM on the free tier | #302 |
| #412 | Route Cloud Run egress to the relay through IAP | #304 |
| #413 | Keep the reverse SSH tunnel from the home lab to the relay | #303 |
| #414 | Run home lab workers that take jobs from the home lab service | #307, #308 |
| #415 | Run open-source models on home lab workers for the LLM gateway | #310, #311 |
| #416 | Expose home lab local APIs only through the tunnel | #311, #304 |
| #417 | Run the IoT micro-lab network apart from the home network | #318 |

### Run the AI agents in the agents service, with human review (#418)

| Ticket | Node | Built by |
|---|---|---|
| #419 | Run the agents service with ADK for Go, started by staff or scheduled workflows, with human review | #313, #314, #315, #87 |
| #420 | Run the leads agent | #15, #87, #88, #89, #329 |
| #421 | Run the social media content agent | #331, #330 |
| #422 | Run the image generation agent | #332 |
| #423 | Run the continuous research agent | #316 |
| #424 | Run the R&D agent | #316 |
| #465 | Run the AI web plugin for staff | #329 |

### Connect client organizations for delivery (#425)

| Ticket | Node | Built by |
|---|---|---|
| #426 | Federate client auth and identity for delivery access | #26, #132, #135 |
| #427 | Reach client networks through their VPC or VPN | #2, #54, #55, #56 |
| #428 | Work in the client's own version control when they host the code | #144, #347 |
| #429 | Exchange documents through the client's document storage | #32, #129, #130 |

### Integrate external providers through adapters (#430)

| Ticket | Node | Built by |
|---|---|---|
| #431 | Take payments and send invoices through the payment provider | #13, #123, #124, #125, #126 |
| #432 | Book video meetings through the calendar provider | #14, #71, #72, #96 |
| #433 | Post to social and ad platforms within approved budgets | #325, #330, #334 |
| #464 | Create client board tickets through a GitHub App | #443 |
| #466 | Call the Claude API through the LLM gateway within approved spend | #224, #227, #228 |

People (prospects, client users, the client operations team, the sales closer, the owner and staff) aren't nodes with tickets; the tooling they use is (#18).
