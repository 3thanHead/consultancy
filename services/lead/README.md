# Lead service

Keeps the leads: possible clients, where each came from, and the company and person behind it. It runs on port 8082.

It's internal. Leads hold people's contact details, and requests don't carry a verified identity yet, so the public gateway doesn't route to it.

## API

| Request | Returns |
|---|---|
| `POST /v1/leads` | 201 and the new lead; 400 says what's wrong |
| `GET /v1/leads?limit=50` | `{"leads": [...]}`, newest first; `limit` is 1 to 200 |
| `GET /v1/leads/{id}` | The lead, or 404 |

```sh
curl -X POST localhost:8082/v1/leads -d '{
  "source": "contact_us",
  "company": {"name": "Acme", "domain": "acme.example"},
  "contact": {"name": "Ana", "email": "ana@acme.example", "phone": "555 0100"},
  "notes": "Wants a dashboard"
}'
```

- `source` is `research_agent`, `web_plugin`, `contact_us` or `manual`.
- A lead needs a company, a contact or both, each with a name.
- Every lead starts at stage `new`. Moving through stages comes with #92.
- A company is recognised by its domain and a contact by their email. A new lead for a known one links to it and doesn't change its stored details, except to fill in a missing phone number.
- Logs name a lead by its ID only.

## Storage

`LEAD_STORE` picks where leads are kept:

- `memory`, the default: lost when the service stops.
- `postgres`: the `lead` database on the server in `DATABASE_URL`, whatever database that URL names. Run `make db-up migrate` first; the service won't start until the database is migrated.

The tables are in [`migrations/`](migrations/) (see "Migrations" in the [main README](../../README.md#migrations)). Both stores pass the same tests ([`leadtest`](internal/lead/leadtest/)). The Postgres ones run when `TEST_DATABASE_URL` is set, as in CI, each on its own new database:

```sh
TEST_DATABASE_URL=postgres://app:app@localhost:5432/consultancy?sslmode=disable make test-lead
```
