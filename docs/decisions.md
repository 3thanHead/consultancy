# Decisions

Why the platform is built the way it is. Each entry records one decision: what we chose, what else we looked at, and what it means for the code. Add new ones at the top, and don't rewrite old ones: if a decision changes, add a new entry that says which one it replaces.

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
