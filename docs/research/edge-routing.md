# How traffic reaches the sites and services

Prices and limits were checked on 2026-12-22, for #295 Compare edge routing options and their monthly cost (part of #294).

## The question

The whiteboard ([initial-architecture.md](../initial-architecture.md)) puts the dashboards on Cloud Storage and the services on Cloud Run, behind IAP, with DNS, NEGs and a global IP: a global load balancer. Before the deploys (#29), the domain (#66) and IAP (#27), we need to know what each way of reaching them costs and how sign-in would work. Three kinds of traffic come in:

| What | Who | Sign-in | Today |
|---|---|---|---|
| Public site (`apps/site`), and the intake form's API call | Anyone | None | Static React build, plus the gateway's public routes |
| Staff app (`apps/staff`) and agents chat app (`apps/agents-web`) | Staff | IAP, with Google accounts in our organization | Static React builds, plus the gateway's staff routes (`STAFF_AUTH`) |
| Customer portal (later, #31) | Prospects and clients | Identity Platform (#28) | Not built yet |

The domain, linkandsignal.com, and its Cloud DNS zones already exist (#533). The services run in us-central1.

**Expected traffic, the basis for every cost below:** the public site gets up to about 10,000 visits a month, at about 1 MB for a first visit, so about 10 GB a month. A handful of staff use the dashboards, and at first the portal has a few clients. All of that is far inside Cloud Run's free tier.

## Options

| Option | Monthly cost at our traffic | Custom domain and HTTPS | Staff sign-in (IAP) | Client sign-in (Identity Platform) | Fit |
|---|---|---|---|---|---|
| A. Global external Application Load Balancer, with serverless NEGs (and Cloud Storage backend buckets) | **About $18.25 per environment**, so about $36.50 for dev and prod | Yes, any host or path, with a managed certificate | Yes, on each backend service. Not on backend buckets, so staff apps can't be Cloud Storage buckets behind IAP | In the app, or IAP with external identities | Everything works in one place, at a fixed monthly charge |
| B. Firebase Hosting, with rewrites to Cloud Run | **$0** | Yes, with a free certificate | **No.** A Cloud Run service behind a rewrite must allow public access with ingress set to All | Yes, in the app (Identity Platform is Firebase Authentication) | Good for the public site and the portal; not for staff apps |
| C. Cloud Run domain mappings | $0 | Yes, but only to `/`, with no wildcards | Not documented with a mapping | In the app | **Ruled out:** Preview, "not production-ready", and Google says it will not reach GA |
| D. IAP directly on Cloud Run (no load balancer) | **$0** | **No.** It works on the `run.app` URL | Yes, on the whole service, in one setting | Not this option's job; done in the app | Good for staff apps, which don't need our domain |

### A. Global external Application Load Balancer

- **Cost:** forwarding rules cost $0.025 an hour for the first five, and one load balancer needs two: HTTPS, and HTTP that redirects to HTTPS. That's 730 hours × $0.025 = **$18.25 a month for each environment**, whether or not anyone visits. Data processing adds $0.008 per GiB in and $0.008 per GiB out, about $0.16 a month for 10 GiB. The global IP is free while a forwarding rule uses it ($0.01 an hour if it's left unused). The first 100 certificates in Certificate Manager are free. Serverless NEGs have no charge of their own. There's no free tier for load balancing.
- **Sign-in:** IAP is free, and goes on each backend service (a Cloud Run service through its NEG). IAP **can't protect a backend bucket**, so the whiteboard's plan of staff dashboards on Cloud Storage behind IAP doesn't work as drawn. Google's answer is nginx on Cloud Run with the bucket mounted, which is what `infra/docker/web.Dockerfile` already builds. IAP and Cloud CDN can't share a backend service. Clients would sign in with Identity Platform in the portal, or through IAP's external identities.
- **What it adds:** one IP and one domain for everything, path routing (for example `/api` to the gateway), Cloud Armor later if needed, and no 60-second limit.

### B. Firebase Hosting

- **Cost:** 10 GB of storage and 360 MB of transfer **a day** (about 10.8 GB a month) at no cost, then $0.026 per GB stored and $0.15 per GB transferred. Our 10 GB a month fits, and doubling it would cost about $1.50. Rewrites to Cloud Run need a billing account (the project then moves to the Blaze plan), which dev and prod already have. The Cloud Run time stays inside its free tier.
- **Sign-in:** none at the edge. A rewrite to Cloud Run requires the service to allow public access with ingress set to All; with ingress set to Internal, the rewrite fails with a 403. IAP isn't mentioned for Hosting, so staff apps can't go here. Client sign-in is Identity Platform in the portal: the page signs in with the Firebase Authentication SDK, and the gateway checks the ID token. Identity Platform is free for the first 50,000 monthly active users with email or social sign-in, and the first 50 with SAML or OIDC.
- **Limits:** a 60-second timeout on each request (a 504 after that). us-central1 is one of the regions that work best with rewrites.

### C. Cloud Run domain mappings

- **Cost:** none.
- **Why not:** Google's docs say domain mappings "are in the preview launch stage. Due to latency issues, they are not production-ready and are not supported at General Availability", and are "not recommended for production services". Requests through a custom domain "might have a very high latency from some locations". A mapping goes to `/` only, with no path routing and no wildcard certificates. Google's pages disagree about which regions support mappings.

### D. IAP directly on Cloud Run

- **Cost:** none. It went GA "with no load balancers, and at no added cost", and IAP is free for Google identities.
- **Sign-in:** turning IAP on for a Cloud Run service protects every way in, including the default `run.app` URL. An older version of the doc required the project to be in an organization and the users to be from that same organization. We have an organization, so this works if staff use accounts in it. A newer version also allows outside users through a custom OAuth client.
- **Limits:** IAP goes on the whole service, not on some of its paths. It can't be on both the service and a load balancer. It adds some latency, and some integrations (Pub/Sub push, for example) may stop working on a service that has it. There's no custom domain: staff use the `run.app` URLs.

### Not compared

- **Cloud Storage website hosting without a load balancer:** a custom domain works only over HTTP, so it's no use for the site.
- **A third-party CDN in front of Cloud Run (Cloudflare, for example):** it sits outside Google Cloud and can't use IAP; the ticket didn't ask for it.

## Recommendation: $0, by mixing B and D

| What | How | Address | Cost |
|---|---|---|---|
| Public site | Firebase Hosting serves the static build; `/api/**` rewrites to the gateway's public routes on Cloud Run | `linkandsignal.com` (prod), `dev.linkandsignal.com` (dev) | $0 |
| Staff app and agents chat app | Each on Cloud Run (the nginx image from `web.Dockerfile`), with IAP turned on directly | Their `run.app` URLs | $0 |
| Customer portal (later) | Firebase Hosting, sign-in with Identity Platform in the app, the gateway checks the ID token | `app.linkandsignal.com` | $0 |

Why:

- **It costs nothing at our traffic**, where the load balancer costs about $36.50 a month for dev and prod before anyone visits.
- **Every audience gets what it needs.** The public gets our domain on Google's CDN. Staff get IAP, and don't need a pretty address. Clients get our domain and sign in with Identity Platform, which happens in the app whichever edge we choose.
- **It doesn't lock us in.** If we later need staff apps on our domain, Cloud Armor, one IP, or requests longer than 60 seconds on a public route, we add the load balancer (option A) then, with the owner's approval, and move IAP from the services to its backend services.

What it changes, for #294 and #296 to settle:

- **The gateway's staff routes can't stay on the same public service.** Direct IAP covers a whole service, and a Firebase rewrite needs a public one. One way: the public gateway keeps only the public routes, and each staff app's nginx forwards its `/api` calls to a private gateway, which checks IAP's signed header. That's #296 Decide whether the gateway stays in front of the services.
- **The tickets that assume a load balancer or buckets** follow the decision: #48 Deploy the web frontend to Cloud Run, #66 Configure custom domain and HTTPS, #27 Configure IAP and IAM service account authentication, #21 Set up production deployment, the edge node #377, and the comment in `infra/docker/web.Dockerfile` that says apps are static files on Cloud Storage.
- **Agents runs can outlast 60 seconds.** They stream from the agents chat app, which goes straight to Cloud Run with IAP, not through Firebase Hosting, so the timeout doesn't apply to them.

## Sources

Read on 2026-12-22:

- Load balancer, IP and NEG pricing: <https://cloud.google.com/vpc/network-pricing> and <https://cloud.google.com/load-balancing/pricing>
- Certificate Manager pricing: <https://cloud.google.com/certificate-manager/pricing>
- IAP pricing: <https://cloud.google.com/iap/pricing>
- Cloud Run pricing and free tier: <https://cloud.google.com/run/pricing>
- Firebase pricing: <https://firebase.google.com/pricing>
- Firebase Hosting rewrites to Cloud Run: <https://firebase.google.com/docs/hosting/cloud-run>
- Identity Platform pricing: <https://cloud.google.com/identity-platform/pricing>

From search results only: Google's docs moved to `docs.cloud.google.com`, which this session couldn't open, so these come from the search snippets. Recheck them on the pages before #294 is decided:

- IAP directly on Cloud Run (GA, no load balancer, its limits): <https://cloud.google.com/blog/products/serverless/iap-integration-with-cloud-run> and <https://docs.cloud.google.com/run/docs/securing/identity-aware-proxy-cloud-run>
- Domain mappings (Preview, latency, `/` only, regions): <https://docs.cloud.google.com/run/docs/mapping-custom-domains> and <https://docs.cloud.google.com/run/docs/issues>
- IAP and backend buckets: <https://docs.cloud.google.com/iap/docs/enabling-gcs-cloud-run>
