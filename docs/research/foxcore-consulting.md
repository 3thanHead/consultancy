# FoxCore Consulting: business process, reverse engineered

How [foxcoreconsulting.com](https://foxcoreconsulting.com), a one-person custom software consultancy for small businesses in Boise, finds, signs, delivers to and keeps its clients. It's a reference point for our own B2B flow ([initial-architecture.md](../initial-architecture.md#b2b-flow)), pricing (#20) and website (#3).

Checked on 2026-12-07 from the public site only (home, about, pricing, use cases and demo pages). Where the site says something is "in your written plan" without giving the details, the diagrams say so too.

## End-to-end client journey

```mermaid
flowchart TD
    subgraph ATTRACT["1. Attract"]
        A1["Owner of a small business running on sticky notes, group texts, spreadsheets or apps that don't talk"]
        A2["Finds the site, sees their own business in a made-up use-case story"]
        A1 --> A2
    end

    subgraph CONTACT["2. Contact"]
        B1["'Talk to Rocky': email with a prefilled brief: the business, what it uses now, what drives them crazy, how they heard, good times to talk, a photo of the mess"]
        B2["Reply within 1 business day"]
        B1 --> B2
    end

    subgraph QUALIFY["3. Qualify"]
        C1["Free 30-minute call"]
        C2{"Does an app they can buy already fit?"}
        C3(["Names the app, no sale"])
        C4{"Free hours for a new client? (solo, takes clients only when there's capacity)"}
        C5(["Wait"])
        C1 --> C2
        C2 -->|Yes| C3
        C2 -->|No| C4
        C4 -->|No| C5
    end

    subgraph PROPOSE["4. Propose"]
        D1["Written plan: what to build first (the worst headache), setup fee, plan and term, hosting estimate, buyout schedule"]
        D2["Also in writing: who owns the code, hosting, domain and data, how to leave without a buyout, how prices can change and the notice given, what happens if Rocky can't work"]
        D3{"Client says yes?"}
        D4(["Nothing starts"])
        D1 --> D2 --> D3
        D3 -->|No| D4
    end

    subgraph BUILD["5. Build (setup fee)"]
        E1["First workflow, including the foundation: repo, hosting, sign-in, data model, handoff notes"]
        E2["Move their data in"]
        E3["Visible progress along the way"]
        E4(["Launch: 'Day one'"])
        E1 --> E2 --> E3 --> E4
    end

    subgraph RUN["6. Run (monthly plan)"]
        F1["Hosting, monitoring, backups, security"]
        F2["Small changes from the monthly hours"]
        F3["Monthly note: how it's running and today's buyout price"]
    end

    subgraph GROW["7. Grow ('Later')"]
        G1["New workflow: included once a year on Grow, otherwise $4,000"]
        G2["Extra hours at $150/hour, with written OK (a text counts)"]
        G3["Bigger jobs get a written quote first"]
    end

    subgraph EXIT["8. Stay or leave"]
        H1{"12 monthly plan fees paid?"}
        H2["Buy it out: code, data and the accounts it runs on"]
        H3["Stay: keeps running it, buyout price drops at months 24 and 36"]
        H4["Leave without a buyout: terms in the written plan"]
    end

    A2 --> B1
    B2 --> C1
    C4 -->|Yes| D1
    D3 -->|Yes| E1
    E4 --> F1
    F1 --> F2 --> F3
    F3 --> G1
    G1 --> F1
    F3 --> H1
    H1 -->|Yes| H2
    H1 -->|Yes| H3
    H1 -->|No| F1
    H3 --> F1
    F1 -.-> H4
```

## Marketing and lead funnel

Everything on the site steers one way: to the free call. There are no forms, chat, booking widget or newsletter.

```mermaid
flowchart LR
    subgraph WHO["Who it's for (11 made-up stories)"]
        W1["Businesses: print shop, lawn crew, music school, dog groomer, cake shop, cabinet shop, rental company"]
        W2["Owners: coffee roaster, garden center, flooring store, auto shop 'burned by the last developer'"]
    end

    subgraph STORY["Each story"]
        S1["'You, probably:' the owner's pain in their own words"]
        S2["Before: texts, whiteboards, apps that don't talk"]
        S3["Day one: one tool, one screen"]
        S4["Later: the next workflow (land and expand)"]
        S1 --> S2 --> S3 --> S4
    end

    subgraph PROOF["Proof"]
        P1["Sample dashboard with made-up data to click around"]
        P2["Own product in production (RouteAnchor)"]
        P3["Public code sample (Maestro)"]
        P4["Background: 8+ years, robotics and medical devices"]
    end

    subgraph OBJ["Objections answered up front"]
        O1["Can't I build this myself with AI? Building is the easy half, running it is the half I do"]
        O2["Who owns what? What if I want out? What if prices rise? What if you disappear? All in the written plan"]
        O3["Will it save me money? Won't promise that. Any guarantee? No: prices are printed instead"]
    end

    WHO --> STORY --> PROOF --> OBJ --> CTA(["Start with a free call"])
```

## Revenue model

```mermaid
flowchart TD
    subgraph ONCE["One-time"]
        R1["Setup: $5,000 for the first workflow with the foundation"]
        R2["Each later workflow: $4,000"]
        R3["Website only: move a site $1,500, or a new site of up to 5 pages $2,000"]
    end

    subgraph MONTHLY["Recurring"]
        M1["Run: from $300/month, month to month, 2 hours of small changes"]
        M2["Grow (recommended): from $600/month, 12-month term, 3 hours, 1 new workflow a year, priority queue"]
        M3["Hosting: up to $25/month included, above that, cost plus 25%, line by line"]
    end

    subgraph EXTRA["Expansion"]
        X1["Overage: $150/hour in 15-minute steps, unused hours carry over 1 month"]
        X2["Extra workflows and quoted jobs"]
    end

    subgraph BUYOUT["Exit"]
        Y1["Buyout = last 12 months of plan fees x 2 (year 2), x 1.75 (year 3), x 1.5 (year 4 on)"]
    end

    ONCE --> MONTHLY --> EXTRA
    MONTHLY --> BUYOUT
```

A small change is an edit to something the tool already does: wording, a price, a field, a list, a rule, a report column, a new login. A new screen, a new kind of record or a new connected tool is a new workflow or a quoted job.

Their example total cost to own, with a $5,000 setup and hosting excluded:

| Bought out in months | Run buyout | Run total | Grow buyout | Grow total |
|---|---|---|---|---|
| 12–23 | $7,200 | $15,800 | $14,400 | $26,600 |
| 24–35 | $6,300 | $18,500 | $12,600 | $32,000 |
| 36 on | $5,400 | $21,200 | $10,800 | $37,400 |

## Compared with our B2B flow

| Stage | FoxCore | Our plan |
|---|---|---|
| Attract | Stories about made-up businesses and a sample dashboard; word of mouth | AI research agent, social content agent, paid ads, corporate website (#330, #15) |
| Contact | `mailto:` link with a prefilled brief | Contact Us into the leads database, plus cold calls, LinkedIn and cold email (#321, #325) |
| Qualify | Free call with the person who builds it; says when an off-the-shelf app fits | Client operations team works the lead and hands qualified ones to a sales closer (#18) |
| Propose | Written plan with prices, ownership, exit and continuity | Proposal, then MSA and SOW by e-sign (#104, #30) |
| Pricing | Setup fee per workflow, then Run or Grow | Essential, Pro and Enterprise tiers, hourly for large projects, client-hosted or managed (#20) |
| Deliver | One engineer builds the first workflow | Rapid agentic workflow with Claude skills and subagents (#38) |
| Run | Monthly plan with included hours and a monthly note | Managed service and progress monitor in the customer portal (#39, #445, #454) |
| Grow | One workflow at a time, "Later" built into every story | New requests under the plan, quoted beyond the allowance (#438, #441, #467) |
| Exit | Published buyout formula; terms for leaving without one | IP transfer and handoff at offboarding (#162) |

## Ideas worth considering

For the owner to decide:

- **A unit of work clients understand**, like their "workflow" (one process, its screens, its data and up to two connected tools), to price the Essential, Pro and Enterprise tiers (#20).
- **The written plan answers the scary questions before signing:** ownership, exit, price changes and what happens if we can't deliver. That fits our MSA and SOW (#30).
- **Publish the exit** (buyout or handoff terms) as a trust signal, and show the current buyout price in each monthly report.
- **"Before / Day one / Later" stories** on the services pages (#69) sell the first project and the follow-on together.
- **Say when an off-the-shelf app fits.** Turning away bad-fit work builds trust and keeps delivery focused.
