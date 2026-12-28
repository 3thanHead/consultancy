# Client lifecycle flow

The reference flows for tickets. They're a guide, not a spec: some steps are more detailed than the tickets need to be.

## B2B flow

The business flow from the owner's whiteboards (2026-12-05), drawn in [docs/initial-architecture.md](../../../docs/initial-architecture.md#b2b-flow). [docs/system-architecture.md](../../../docs/system-architecture.md) shows how each step runs on the system. The client operations team (offshore) and the sales closer are people; AI agents feed and assist them, and nothing an agent produces is sent or published without a person's approval.

| Step | Ticket |
|---|---|
| AI web plugin, AI research agent | #15 lead research agent (runs on #313 home lab agents, #310 models) |
| Leads DB, lead dashboard, hand-off to the sales closer | #321 lead service |
| Corporate website, Contact Us | #3 web app, #19 intake and scheduling |
| Paid ads, social media, AI social content agent | #330 marketing and social content |
| Cold calls, LinkedIn, cold emails, AI outbound sales agent | #325 outreach, #9 email service |
| Client operations team | #18 client operations team tooling, #340 admin service |
| Pricing: tiers, hosting, add-ons, service catalog | #20 |
| Proposal, sales closer | #104 proposals and the written plan (#449) |
| E-sign provider, contracting | #230 Documenso, #30 agreements |
| Billing | #13 payments and invoicing |
| Engagement, onboarding | #12 onboarding and kickoff, #100 assessment |
| Tech consult and demo | #438 request pipeline (previews and acceptance, #444), #14 video calls |
| Access management | #26 client deployment access, #2 multi-cloud access, #8 client GCP projects |
| Tech implementation, rapid agentic workflow, Claude skills and subagents | #38 agentic delivery workflow (client boards, #140; shared CI and QA, #345), #610 one-command client setup, #628 product templates with Claude Code skills and subagents, #615 automatic client deploys, #623 automatic BUG fixes, #438 request pipeline (changes are requests) |
| Customer portal, progress monitor | #31 portal, #445 request status and history, #346 progress, #28 login |
| Deployment (self-hosted or client-hosted) | #36 release and deploy, #444 client acceptance |
| Client offboarding, IP transfer, handoff | #162 handoff, #32 documents and IP |
| Managed service | #39 managed support, #467 quarterly review |

The platform behind it: #4 workflows (the whiteboards' integrations service), #201 system monitor, and the home lab (#301 tunnel, #305 home lab service, #317 IoT).

## Detailed client lifecycle

The earlier, more detailed lifecycle. Letters are the step IDs used in older ticket summaries ("flow steps J–K"). Many of these steps are now done by hand by the client operations team.

```mermaid
flowchart TD
    A([Client visits website]) --> B[Selects Free Consultation]
    B --> C[Completes project intake form]
    C --> D{Qualified lead?}
    D -->|No| E[Send polite decline or referral]
    D -->|Yes| F[Book discovery call]
    F --> G{Confidential details needed?}
    G -->|Yes| H[Execute NDA]
    G -->|No| I[Free discovery consultation]
    H --> I
    I --> J[AI drafts preliminary assessment]
    J --> K[Consultant reviews assessment]
    K --> L{Detailed discovery needed?}
    L -->|Yes| M[Offer paid technical discovery]
    M --> N[Approve discovery scope and fee]
    N --> O[Perform technical discovery]
    L -->|No| P[Prepare project proposal]
    O --> P
    P --> Q[Client reviews scope and pricing]
    Q --> R{Proposal accepted?}
    R -->|Revise| P
    R -->|Decline| S([Opportunity closed])
    R -->|Yes| T[Send MSA and SOW for e-signature]
    T --> U{Agreements executed?}
    U -->|No| V[Follow up or renegotiate]
    V --> T
    U -->|Yes| W[Activate client portal]
    W --> X[Collect deposit if required]
    X --> Y[Secure onboarding questionnaire]
    Y --> Z[Collect approved documents and IP]
    Z --> AA{Infrastructure arrangement?}
    AA -->|Client cloud| AB[Request delegated cloud permissions]
    AA -->|Consultancy hosted| AC[Provision isolated managed environment]
    AA -->|No cloud access| AD[Prepare client-managed deployment]
    AB --> AE[Verify access and security]
    AC --> AE
    AD --> AE
    AE --> AF{Onboarding requirements complete?}
    AF -->|No| Y
    AF -->|Yes| AG[Project kickoff and requirements approval]
    AG --> AH[Generate backlog and milestones]
    AH --> AI[Architecture and implementation]
    AI --> AJ[Automated tests and human code review]
    AJ --> AK{Quality checks pass?}
    AK -->|No| AI
    AK -->|Yes| AL[Client demo and review]
    AL --> AM{Change outside scope?}
    AM -->|Yes| AN[Create change request and estimate]
    AN --> AO{Client approves change?}
    AO -->|Yes| AH
    AO -->|No| AP[Continue agreed scope]
    AM -->|No| AP
    AP --> AQ{All deliverables completed?}
    AQ -->|No| AI
    AQ -->|Yes| AR[Client acceptance testing]
    AR --> AS{Accepted?}
    AS -->|No| AT[Resolve in-scope defects]
    AT --> AR
    AS -->|Yes| AU[Approve production release]
    AU --> AV[Deploy or client deploys]
    AV --> AW[Handoff code docs and access]
    AW --> AX[Final invoice and payment]
    AX --> AY[Offer managed support]
    AY --> AZ{Support agreement?}
    AZ -->|Yes| BA[Recurring monitoring and support]
    AZ -->|No| BB[Close and archive project]
    BA --> BC[Renewals and future projects]
    BB --> BC
    BC --> BD([Client relationship continues])
```

### Steps → tickets

| Steps | Ticket |
|---|---|
| A–B | #3 customer-facing web app |
| C–F | #19 lead intake and scheduling |
| G–H, T | #30 NDA, MSA and SOW handling |
| I | #14 video calls |
| J–K | #100 AI-assisted preliminary assessment |
| L–O | #20 discovery, scoping and pricing |
| P–S | #104 proposal creation and review |
| T–V | #230 self-hosted Documenso (workflow and reminders: #236) |
| W | #31 client portal |
| X, AX | #13 payments and invoicing |
| Y, AF | #12 onboarding |
| Z | #32 documents and IP |
| AA–AE | #26 client deployment access (uses #2 multi-cloud access) |
| AG | #137 kickoff (under #12); requirements are approved requests (#442) |
| AH | #443 approved requests become tickets on the client board (#140) |
| AI | #38 development workflow and architecture |
| AJ–AK | #345 tests, Security scan and review in client repos |
| AL–AM | #444 preview and accept (#76 preview environments) |
| AN–AP | #441 quoted requests, #442 client approval |
| AQ–AT | #444 client acceptance per request |
| AU–AV, AX | #36 release approval, deploy, final invoice |
| AW | #162 handoff |
| AY–BA | #39 managed support |
| BB–BD | #467 quarterly review, #469 follow-ups, #347 offboarding |
| whole flow | #11 lifecycle definition, #4 workflows service, #18 client operations team tooling |
