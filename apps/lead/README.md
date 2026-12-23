# Lead service

Keeps the leads: possible clients, where each came from, and the company and person behind it. It runs on port 8082.

Leads hold people's contact details, so the gateway lets only staff reach it, at `/api/v1/leads`, and names them in the `X-Staff-Email` header. The service trusts that header, so nothing but the gateway, the workflows service and the intake service (`apps/intake`, for the public intake form) may call it. Staff use it through the lead dashboard (`apps/staff`).

## API

| Request | Returns |
|---|---|
| `POST /v1/leads` | 201 and the new lead; 400 says what's wrong |
| `GET /v1/leads?limit=50` | `{"leads": [...]}`, newest first; `limit` is 1 to 200. Filters: `source`, `stage`, `owner` (an email, or `none`) and `q` (in the company's name or domain, or the contact's name or email) |
| `GET /v1/leads/owners` | `{"owners": [...]}`: everyone who has a lead |
| `GET /v1/leads/{id}` | The lead, or 404 |
| `POST /v1/leads/{id}/stage` with `{"stage": "...", "reason": "..."}` | The lead at its new stage; 409 if it can't move there from where it is |
| `POST /v1/leads/{id}/owner` with `{"owner": "..."}` | The lead with its new owner: a staff member's email, or empty for nobody |
| `GET /v1/leads/{id}/history` | `{"changes": [...]}`: every change to its stage or owner, oldest first, with the values before and after, reason, actor and time |

```sh
curl -X POST localhost:8082/v1/leads -d '{
  "source": "contact_us",
  "company": {"name": "Acme", "domain": "acme.example"},
  "contact": {"name": "Ana", "email": "ana@acme.example", "phone": "555 0100"},
  "notes": "Wants a dashboard"
}'
```

- Every lead comes with `next_stages`, the stages it can move to.
- `source` is `research_agent`, `web_plugin`, `contact_us` or `manual`.
- A lead needs a company, a contact or both, each with a name.
- A company is recognised by its domain and a contact by their email. A new lead for a known one links to it and doesn't change its stored details, except to fill in a missing phone number.
- Logs name a lead by its ID only.

## Stages

| Stage | Means | Can move to |
|---|---|---|
| `new` | Just added | `contacted`, `qualified` |
| `contacted` | We're talking to them | `qualified` |
| `qualified` | A fit, ready for the sales closer | `contacted`, `discovery`, `proposal` |
| `discovery` | Working out what they need | `qualified`, `proposal` |
| `proposal` | They have our proposal | `discovery`, `agreement` |
| `agreement` | Accepted, agreements out to sign | `proposal`, `won` |
| `won` | Signed: a client | Nothing, it's final |
| `declined` | They said no | `contacted` |
| `closed` | We stopped: not a fit, or they went quiet | `contacted` |

- Every stage before `won` can also move to `declined` or `closed`, which need a reason.
- A lead can't reach `discovery` or later without being `qualified`.
- Moving a lead to the stage it's at already does nothing, so a caller can safely try again.
- Workflows move leads with the `lead/set-stage` action ([workflows README](../workflows/README.md#actions)).
  No template uses it yet: the public gateway starts workflows without sign-in, so one that moves leads has to wait for verified identities (#27, #28).
- The actor of a change is the staff member the gateway names, or `unauthenticated` for calls that don't come through it, such as a workflow's.

## Storage

`LEAD_STORE` picks where leads are kept:

- `memory`, the default: lost when the service stops.
- `postgres`: the `lead` database on the server in `DATABASE_URL`, whatever database that URL names. Run `make db-up migrate` first; the service won't start until the database is migrated.

The tables are in [`migrations/`](migrations/) (see "Migrations" in the [main README](../../README.md#migrations)). Both stores pass the same tests ([`leadtest`](internal/lead/leadtest/)). The Postgres ones run when `TEST_DATABASE_URL` is set, as in CI, each on its own new database:

```sh
TEST_DATABASE_URL=postgres://app:app@localhost:5432/consultancy?sslmode=disable make test-lead
```
