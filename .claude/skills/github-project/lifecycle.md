# Client lifecycle flow

The reference flow for tickets. Letters are the step IDs used in ticket summaries ("flow steps J–K"). It's a guide, not a spec: some steps are more detailed than the tickets need to be.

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

## Steps → tickets

| Steps | Ticket |
|---|---|
| A–B | #3 customer-facing web app |
| C–F | #19 lead intake and scheduling |
| G–H, T | #30 NDA, MSA and SOW handling |
| I | #14 video calls |
| J–K | #100 AI-assisted preliminary assessment |
| L–O | #20 discovery, scoping and pricing |
| P–S | #104 proposal creation and review |
| T–V | #7 e-signature (provider: #230 self-hosted Documenso, if adopted) |
| W | #31 client portal |
| X, AX | #13 payments and invoicing |
| Y, AF | #12 onboarding |
| Z | #32 documents and IP |
| AA–AE | #26 client deployment access (uses #2 multi-cloud access) |
| AG | #136 kickoff and requirements approval |
| AH | #33 backlog and milestones |
| AI | #38 development workflow and architecture |
| AJ–AK | #25 QA and security checks |
| AL–AM | #35 demo and review (#24 demo builds) |
| AN–AP | #34 change requests |
| AQ–AT | #154 client acceptance testing |
| AU–AV, AX | #36 release approval, deploy, final invoice |
| AW | #162 handoff |
| AY–BA | #39 managed support |
| BB–BD | #37 closure and renewals |
| whole flow | #11 lifecycle definition, #4 workflows service, #18 consultant task queue |
