# intake

The consultancy web service on the [system diagram](../../docs/system-architecture.md) (#391): it takes the public site's intake form and makes a lead in the lead service. Booking discovery calls (#96) comes here next.

```
site /consultation ─▶ gateway /api/v1/intake ─▶ intake POST /v1/intake ─▶ lead POST /v1/leads
                      open to anyone,
                      rate-limited per visitor
```

## POST /v1/intake

The body is one JSON object with the form's fields, and nothing else:

| Field | Required | Checks |
|---|---|---|
| `name` | yes | up to 200 characters |
| `email` | yes | one address, such as `name@company.com`; stored in lower case |
| `company` | yes | up to 200 characters |
| `website` | no | a domain or `http(s)` URL; stored as the domain, without `www.` |
| `phone` | no | up to 40 characters |
| `workflow` | yes | up to 5,000 characters; becomes the lead's notes |
| `nickname` | no | the honeypot: hidden from people, so only a bot fills it in |

Answers:

- **202** `{"status":"received"}`: the lead was made, with source `contact_us`. A filled-in honeypot gets the same answer, so a bot can't tell, and no lead is made.
- **400** `{"error":"some fields need fixing","fields":{"email":"…"}}`: each field that failed, with the message the site shows under it. A body that isn't one JSON object of these fields, or is over 64 KiB, gets a 400 with only `error`.
- **502**: the lead service failed or couldn't be reached. The site then offers the email address instead.

Anyone can send the form, so neither the answers nor the logs say anything about the lead: the log names only the new lead's ID.

## Spam

- **Rate limit:** the gateway limits each visitor's POSTs to `/api/v1/intake`, answering 429 with `Retry-After` (`INTAKE_RATE_LIMIT` in the gateway; 5 per 10 minutes on Cloud Run, 60 locally). The gateway does it because only it sees the visitor's address.
- **Honeypot:** the `nickname` field, above.

## Settings

| Variable | Default | What it is |
|---|---|---|
| `LEAD_URL` | `http://localhost:8082` | The lead service |
| `PORT` | `8085` | |

## Run it locally

`make dev` runs it with the other services, and `make run-intake` alone. The gateway finds it at `INTAKE_URL` (default `http://localhost:8085`). It calls the lead service with no ID token, like the workflows service, until signed calls between services come with #27, and isn't deployed until the services go to Cloud Run (#29).
