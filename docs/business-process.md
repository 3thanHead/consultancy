# Business process

How the consultancy finds clients, agrees the work, builds it and keeps improving it, with the client at the center. One idea runs through all of it: **everything a client wants is a request, and the client steers every request themselves** in the customer portal, from the first conversation to the day they leave.

This is a draft for the owner to approve (#436). Names, units and terms marked *proposed* are set by their tickets: the unit of work and sizing (#446), tier allowances (#447), and ownership and exit terms (#448). Nothing here is published until the originality and legal review (#437) is done. What we sell, and the signs a business needs it, are in [services.md](services.md). It builds on the B2B flow in [initial-architecture.md](initial-architecture.md#b2b-flow), and [system-architecture.md](system-architecture.md) shows the parts of the system each stage uses (the request pipeline is under "Requests and access" and "Services and integrations").

Who acts:

- **Client:** the business owner and their team.
- **Client operations team:** works leads, runs engagement, onboarding and billing, and sizes requests.
- **Sales closer:** agrees the written plan and the agreements.
- **Delivery:** builds with Claude Code skills and subagents.
- **AI agents:** find and research leads, draft outreach and content, and help clients clarify requests. A person approves everything they produce.

## Client journey

```mermaid
flowchart TD
    subgraph FIND["1. Find"]
        F1["Research agent and web plugin find leads"]
        F2["Website, social content and ads bring visitors"]
        F3["Outreach: calls, LinkedIn, email"]
        F5["Referrals and networking"]
        F4[(Leads DB)]
        F1 --> F4
        F2 -->|Contact Us| F4
        F5 --> F4
        F4 --> F3
    end

    subgraph TALK["2. First conversation (free)"]
        T1["Client operations team learns the business and its pain points"]
        T2{"Does an existing tool already solve it?"}
        T3(["Recommend that tool, stay in touch"])
        T1 --> T2
        T2 -->|Yes| T3
    end

    subgraph SHAPE["3. Shape (client workspace opens)"]
        S1["Client gets a portal workspace before signing"]
        S2["Client adds what they want as requests, AI assistant helps clarify each one"]
        S3["Client ranks their requests, team sizes them"]
        S1 --> S2 --> S3
    end

    subgraph AGREE["4. Agree"]
        A1["Written plan built from the client's own ranked requests: first build, setup price, tier, hosting choice and estimate, ownership and exit terms"]
        A2{"Client accepts?"}
        A3(["Workspace stays open, nothing is billed"])
        A4["MSA and SOW by e-sign, deposit"]
        A1 --> A2
        A2 -->|Not yet| A3
        A2 -->|Yes| A4
    end

    subgraph BUILD["5. Setup build"]
        B1["Onboarding and access"]
        B2["Top requests built through the request pipeline"]
        B3["Client previews and accepts each one"]
        B4(["First release"])
        B1 --> B2 --> B3 --> B4
    end

    subgraph EVOLVE["6. Evolve (ongoing plan)"]
        E1["Client keeps adding and ranking requests"]
        E2["Included allowance each month, quotes beyond it"]
        E3["Managed hosting, monitoring, backups"]
        E4["Monthly report: what shipped, allowance used, costs, decisions needed"]
        E5["Quarterly roadmap review with the client"]
        E1 --> E2 --> E3 --> E4 --> E5 --> E1
    end

    subgraph EXIT["7. Exit, whenever the client chooses"]
        X1["Export code and data any time"]
        X2["Transfer repos, cloud projects and accounts"]
        X3["Handoff docs, revoke our access"]
        X1 --> X2 --> X3
    end

    F3 --> T1
    T2 -->|No| S1
    S3 --> A1
    A3 -.->|later| S2
    A4 --> B1
    B4 --> E1
    E4 -.-> X1
```

What makes it client-centered:

- **The client's list drives everything.** The written plan, the first build and every later change come from requests the client wrote and ranked, not from a scope we hand them.
- **The workspace opens before signing.** A prospect starts shaping their tool in the portal during the first conversations, so the plan is theirs before it's priced.
- **Nothing happens without the client's approval:** sizing, quotes, builds and releases all wait for it.
- **Everything is visible:** status, allowance, costs and what they own, in the portal and in the monthly report.
- **Leaving is a feature, not a fight.** Export works any time, and the exit steps are in the plan from day one.

## Request pipeline

Every request, from a first-build feature to a wording fix, goes through the same stages. Built in #438.

```mermaid
flowchart LR
    R1["Submit: client describes it in their own words (#439)"]
    R2["Clarify: AI assistant asks questions, client confirms the request and its acceptance criteria (#440)"]
    R3["Size: team sizes it as included, quoted or out of scope, with the reason (#441)"]
    R4{"Client decides (#442)"}
    R5["Rank: client orders their backlog"]
    R6["Build: ticket in the delivery workflow (#443, #38)"]
    R7["Preview: client tries it (#444)"]
    R8{"Client accepts?"}
    R9(["Released and shown in the monthly report"])
    R10(["Declined or parked, nothing billed"])

    R1 --> R2 --> R3 --> R4
    R4 -->|Approve| R5 --> R6 --> R7 --> R8
    R4 -->|Decline or park| R10
    R8 -->|Yes| R9
    R8 -->|Send back with comments| R6
```

At every stage the client sees the request's status, its size, and the allowance or price it uses (#445).

## Revenue model

```mermaid
flowchart TD
    subgraph START["Start"]
        P1["First conversation: free"]
        P2["Shaping in the workspace: free"]
        P3["Paid technical discovery, only for complex or uncertain work (#98)"]
    end

    subgraph SETUP["Setup build (one-time)"]
        Q1["Priced from the client's ranked requests, sized in the unit of work (proposed, #446)"]
        Q2["Deposit at signing, the rest on first release (proposed, #124)"]
    end

    subgraph PLAN["Ongoing plan (monthly)"]
        T1["Essential"]
        T2["Pro"]
        T3["Enterprise"]
        TA["Each tier includes a request allowance per month (proposed, #447)"]
        T1 --> TA
        T2 --> TA
        T3 --> TA
    end

    subgraph HOSTING["Hosting (#337)"]
        H1["Client-hosted: one-time handover, no hosting fee"]
        H2["Managed: hosting included in the tier up to a limit, costs above it itemized (#455)"]
        H3["Add-ons for managed clients"]
    end

    subgraph EXTRA["Beyond the plan"]
        X1["Quoted requests above the allowance"]
        X2["Hourly for large projects"]
    end

    START --> SETUP --> PLAN
    SETUP --> HOSTING
    PLAN --> EXTRA
```

Ownership and exit (proposed, decided in #448): the client owns the code and data built for them, and can export or transfer it whenever they choose, with the steps written into the plan before signing. The terms in the MSA and SOW (#451) are reviewed by an attorney.

## Stages to tickets

| Stage | Tickets |
|---|---|
| Find | #321 leads, #468 referrals and networking, #325 outreach, #330 marketing, #15 research agent, #3 website |
| First conversation | #19 intake and scheduling, #450 existing-tools check, #469 follow-up for prospects not ready yet, #18 client operations team |
| Shape | #457 prospect workspace, #438 request pipeline, #31 customer portal |
| Agree | #104 proposals, #449 written plan, #30 agreements, #451 terms, #230 e-signature (Documenso), #13 payments |
| Setup build | #12 onboarding, #26 access, #38 agentic delivery, #444 preview and accept |
| Evolve | #39 managed support, #454 monthly report, #467 quarterly roadmap review, #455 hosting costs, #459 client cost data, #445 portal status |
| Exit | #162 handoff, #458 client export, #448 ownership and exit terms |
| Pricing | #20, #446 unit of work, #447 allowances, #336 tiers, #337 hosting |
| Review before publishing | #437 originality and legal review |
