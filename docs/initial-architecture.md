# Architecture

The platform's architecture and business flows, drawn from the owner's whiteboards (2026-12-05). They show the target, not what is built today. [system-architecture.md](system-architecture.md) combines them into one system diagram with a ticket per node: when the design changes, update that diagram and add an entry to [decisions.md](decisions.md), and keep these as the record of the whiteboards.

Naming used on the whiteboards:

- **GCR** means Cloud Run (not Container Registry) and **GCS** means Cloud Storage: dashboards and the public site are static sites, and services run on Cloud Run.
- The **integrations service** is the `workflows` service (`services/workflows`), and the integrations dashboard is its dashboard.

## Consultancy VPC (GCP)

How code gets from GitHub to Google Cloud, and how each GCP project is laid out. Free tier by default: anything that can cost money needs the owner's approval.

```mermaid
flowchart LR
    subgraph GH["GitHub"]
        CR[Client repos]
        MONO[Consultancy monorepo]
        OT[Ownership transfer]
        CR -.-> OT
    end

    subgraph QA["QA testing"]
        SAN[Sanity test pipeline]
        E2E[End-to-end testing]
        PW[Playwright feature testing]
    end

    QA --> CICD
    GH --> CICD["Actions CI/CD"]
    CICD --> TF[Terraform]

    subgraph GCP["GCP organization (free tier by default)"]
        direction TB
        subgraph INT["Internal projects"]
            CDEV[consultancy-dev]
            CPROD[consultancy-prod]
        end
        subgraph CLI["Client projects"]
            EDEV[example-company-dev]
            EPROD[example-company-prod]
        end
        subgraph RES["Resources in each project"]
            GCS["Cloud Storage (static sites, files)"]
            RUN[Cloud Run]
            CE[Compute Engine]
            IAP[IAP]
            IAM["IAM and service accounts"]
            NET["DNS, NEG and global IP"]
            RSSH[Reverse SSH relay]
        end
        INT --- RES
        CLI --- RES
    end

    TF --> GCP

    subgraph EXT["External integrations"]
        NEON[(Neon PostgreSQL)]
    end
    CACHE["Go in-memory cache (in each service)"]

    RUN <--> NEON
    CACHE -.-> RUN

    subgraph HL["Home lab"]
        IOT[IoT micro-lab network]
        subgraph AG["Agents"]
            A1[Leads]
            A2[Social media content]
            A3[Image generation]
            A4[Continuous research]
            A5[R&D]
        end
    end
    RSSH <--> HL
```

### Internal applications

Each app is a static dashboard on Cloud Storage, a service on Cloud Run, or a pair of the two.

```mermaid
flowchart LR
    subgraph DASH["Dashboards and sites (Cloud Storage)"]
        WEB[Consultancy public web app]
        LDASH[Lead dashboard]
        HLDASH[Home lab admin dashboard]
        SYS[System monitor dashboard]
        IDASH["Integrations dashboard (workflows)"]
    end

    subgraph SVC["Services (Cloud Run)"]
        WSVC[Consultancy web service]
        LSVC[Lead service]
        PORTAL[Customer portal]
        HLSVC[Home lab service]
        ISVC["Integrations service (workflows)"]
        IOTSVC[IoT service]
        ADMIN[Admin service]
    end

    SKILLS["Subagents and skills (CI and local)"]

    WEB --> WSVC
    LDASH --> LSVC
    HLDASH --> HLSVC
    IDASH --> ISVC
    SYS -.->|health| SVC
    HLSVC --> IOTSVC
    ADMIN -.->|staff, clients, access| SVC
```

## Solution engineering and delivery

How client work is built and run: Claude Code drives GitHub, CI/CD deploys with Terraform, Cloud Run reaches the home network through IAP and a reverse SSH tunnel, and the client's organization connects through auth and identity.

```mermaid
flowchart LR
    CC[Claude Code] --> SK["Skills and subagents"]
    SK --> PROJ
    SK --> CICD

    subgraph GH["GitHub"]
        PROJ[Projects]
        ACT[Actions]
        REPOS[Repos]
    end
    ACT --> CICD["CI/CD"]
    REPOS --> CICD

    CICD --> TF[Terraform]
    TF --> CE[Compute Engine]
    TF --> RUN[Cloud Run]
    RUN --> EG[Egress] --> IAP --> RSSH[Reverse SSH]
    CE --> EG

    subgraph HOME["Home network"]
        OSM[Open-source models]
        WK[Workers]
        LAPI[Local APIs]
        IOT[IoT]
    end
    RSSH <--> HOME

    RUN --- MS[Managed service]
    CICD --> AUTH["Auth and identity"]

    subgraph CORG["Client organization"]
        VPN["VPC / VPN"]
        VC[Version control]
        DOCS[Document storage]
    end
    CORG --> AUTH
    MS --- CORG


    subgraph SERVICES["Services we offer"]
        S1[Industrial integration]
        S2[Cloud infrastructure]
        S3[Workflow automation]
        S4[Operational dashboards]
        S5[Lead generation]
        S6[Custom applications]
        S7[AI chatbots]
        S8[Custom automations]
        S9[Legacy modernization]
        S10["IoT monitoring and telemetry"]
        S11[Systems integration]
    end
    AUTH --- SERVICES
```

## Lead to cash (L2C)

The stages a client goes through, from first contact to offboarding.

```mermaid
flowchart TD
    subgraph LEADS["Lead sources (AI assisted and organic networking)"]
        CE[Cold emails]
        LI[LinkedIn]
        LG[Lead generation]
    end

    LEADS --> ENG

    subgraph ENG["Client engagement"]
        DIS[Discovery]
        REQ[Requirements gathering]
        CON[Consultation]
    end

    ENG --> QTC

    subgraph QTC["Quote to cash (QTC)"]
        CTR["Contracts (e-sign)"]
        PROP[Proposals]
        BILL["Billing and payments"]
    end

    QTC --> SD

    subgraph SD["Service delivery and client management"]
        ORG["Organic / personal"]
        PORT[Client portal]
        DEP[Deployments]
        INTG[Integrations]
    end

    SD --> OFF

    subgraph OFF["Offboarding"]
        IP[IP transfer]
        HO[Handoff]
    end
```

### Pricing model

```mermaid
flowchart LR
    subgraph TIERS["Service tiers"]
        ESS[Essential]
        PRO[Pro]
        ENT[Enterprise]
    end
    ENT --> HR["Hourly, for large projects"]

    subgraph HOST["Hosting"]
        CH["Client hosted (one-time)"]
        MG["Managed (monthly)"]
    end
    ADD[Add-ons] --> MG
```

## B2B flow

How leads are found and worked, and how a signed client moves through delivery. The client operations team (offshore) and the sales closer are people; AI agents feed and assist them, and nothing an agent produces is sent or published without a person's approval. [lifecycle.md](../.claude/skills/github-project/lifecycle.md) maps each step to its ticket.

```mermaid
flowchart LR
    WP[AI web plugin] --> RA[AI research agent]
    RA --> DB[(Leads DB)]
    Ads[Paid ads] --> Site[Corporate website]
    SC[AI social content agent] --> SM[Social media] --> Site
    Site --> CU[Contact Us] --> DB
    DB --> OUT["Cold calls, LinkedIn, cold emails"]
    OSA[AI outbound sales agent] --> OUT
    OUT --> OPS["Client operations team (offshore)"]
    OPS --> CL[Sales closer] --> ES[E-sign provider] --> CON[Contracting] --> CP[Customer portal]
    OPS --> BEO["Billing, engagement, onboarding"] --> TC["Tech consult and demo"]
    TC --> AM[Access management] --> TI[Tech implementation]
    CS["Claude skills and subagents"] --> RAW[Rapid agentic workflow]
    TI --> RAW --> DEP["Deployment (self-hosted or client-hosted)"] --> OFF[Client offboarding]
    OPS --> OFF
    CP --> PM[Progress monitor]
    TI --> PM
```
