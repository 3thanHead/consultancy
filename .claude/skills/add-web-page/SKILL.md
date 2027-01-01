---
name: add-web-page
description: Add a page or route to a React web app in apps/, a dashboard section to the staff app, or a new web app (apps/<name>), optionally backed by a gateway API call. Use when asked to add a page, screen, route, dashboard or web app.
---

# Add a web page, dashboard or app

Web apps live in `apps/<name>/` next to the Go services (a `package.json` marks a web app), one npm workspace each, with one lockfile at the repo root (see "Layout" in CLAUDE.md). A new app, a new library or a new way to reach the backend is the owner's decision: ask with the `architecture-decisions` skill first. Pick the case:

- **A page in an existing app** (the public site is `apps/site`): section 1.
- **A staff dashboard** (lead, integrations, home lab admin, system monitor, or a new one): a section of the one staff app, `apps/staff`, behind IAP. If `apps/staff` doesn't exist yet, create it with section 3 first, then section 2.
- **A new app** (a separate build and bucket, such as `portal-web`; add `-web` when a service has the plain name): section 3. Only when it needs its own audience or access; staff tools are sections of `apps/staff`.

## 1. A page in an existing app

For app `<app>` and page `<Name>`:

1. Create `apps/<app>/src/pages/<Name>Page.tsx` exporting a named component `<Name>Page`.
2. Register the route in `apps/<app>/src/router.tsx` under the `Layout` children (keep the `*` not-found route last). On the public site the file is `apps/site/src/routes.tsx`, and the page also needs an entry in `apps/site/src/content/pages.ts` (address, title, description): the build makes its ready-made HTML and its sitemap line from it, and `pages.test.ts` fails without one. Such a page is rendered at build time, so read `window` or `document` only in effects and event handlers.
3. If it needs data, add a typed function to `apps/<app>/src/api/client.ts` using `apiFetch<T>("/<resource>")`. Paths are relative to `/api/v1`, and the Vite dev server proxies `/api` to the gateway on :8080. Each app calls the backend only through its own `client.ts`.
4. Add a colocated test `apps/<app>/src/pages/<Name>Page.test.tsx` (Vitest + Testing Library; mock `fetch` with `vi.spyOn(globalThis, "fetch")`, see `apps/site/src/pages/HomePage.test.tsx`). Wrap in `MemoryRouter` from `react-router` if the page uses `Link` or router hooks.
   Write its Playwright tests as you build the page, with the `playwright-tests` skill: `apps/<app>/e2e/<name>.spec.ts`, one test per acceptance criterion a user can see, each tagged with its ticket (`{ tag: "@ticket-N" }`).
5. Use the `@/` import alias for anything under `apps/<app>/src`.
6. Verify: `make web-lint web-test web-build web-e2e`.

## 2. A staff dashboard section

Each dashboard is a section of `apps/staff` under its own path, with its pages below it, and calls only its own service:

1. Create `apps/staff/src/pages/<dashboard>/` with the section's pages (section 1, steps 1, 4 and 5), for example `apps/staff/src/pages/leads/LeadsPage.tsx`. Its Playwright tests go in `apps/staff/e2e/<dashboard>.spec.ts`.
2. Register them in `apps/staff/src/router.tsx` as a child route with `path: "<dashboard>"` (for example `leads`) and its pages as that route's children, before the `*` route.
3. Add a link to the section in `apps/staff/src/components/Layout.tsx`, so every dashboard is one click from the others.
4. Put its API calls in `apps/staff/src/api/client.ts`, grouped under a comment naming the service, and call only that service's `/api/v1/<resource>` routes.
5. Verify: `make web-lint web-test web-build web-e2e`.

## 3. A new app

For app `<name>` (lowercase, as in the layout table in the README):

1. **Copy the site** without build output: `rsync -a --exclude node_modules --exclude dist --exclude coverage --exclude '.env' apps/site/ apps/<name>/`.
2. **Make it its own app:**
   - `apps/<name>/package.json`: set `"name": "@consultancy/<name>"`. Keep the scripts (every `make web-*` target runs them).
   - `apps/<name>/vite.config.ts`: give `server.port` the next free port, so `make dev` can run every app at once. Ports in use: `grep -h "port:" apps/*/vite.config.ts` (the site is 5173; use 5174 and up).
   - `apps/<name>/index.html`: set the `<title>`.
   - `apps/<name>/src/`: replace the site's pages with the app's own `HomePage` (and its test) and change the brand text in `components/Layout.tsx`. Keep `NotFoundPage`, `api/client.ts` (and its test), `test/setup.ts`, `main.tsx` and `index.css`.
   - Unless search engines should read the app, remove what makes the site's ready-made HTML: `prerender.ts` (and its two plugins, import and `appType` in `vite.config.ts`, and its entry in `tsconfig.json`), `public/robots.txt`, and in `src/` `entry-server.*`, `seo.ts`, `content/pages.*` and `hooks/usePageHead.*` (and its call in `Layout.tsx`). Take `nginx.conf` from `apps/staff`, which sends every address to `index.html`.
   - `apps/<name>/e2e/`: replace the site's specs with one for the app's home page, tagged with the app's ticket (see the `playwright-tests` skill). The site's specs check the site's content and tickets, so never keep copies of them.
3. **Add it to the workspace lockfile:** run `npm install` at the repo root (never inside the app), and commit the updated `package-lock.json`.
4. **docker-compose:** add a block like `site`'s, with `args: { APP: <name> }` and the next free host port (the site is on 3000):
   ```yaml
   <name>:
     build: { context: ., dockerfile: infra/docker/web.Dockerfile, args: { APP: <name> } }
     ports: ["3001:80"]
     depends_on: [gateway]
   ```
   `infra/docker/web.Dockerfile` builds any app, including one that uses a shared package in `packages/`.
5. **Nothing else to wire:** the Makefile, `make dev`, Playwright (a project per app, on the port in its `vite.config.ts`), CI (Web frontend, Security scan, Nightly sanity and Release QA) and the Cost check all pick up every app in `apps/`. Hosting on Cloud Storage comes with its deployment ticket; follow the `infra` skill then.
6. **Verify:** `make web-lint web-test web-build web-e2e`, then `make ci`, and start it with `make web-dev APP=<name>`.

## Shared code between apps

TypeScript that two or more apps use (an API client, UI components) goes in `packages/<name>/` as its own workspace: a `package.json` with `"name": "@consultancy/<name>"`, `"private": true` and `"main": "src/index.ts"` (apps build it from source), added to each app's `dependencies` as `"@consultancy/<name>": "*"` and installed with `npm install` at the root. Don't create a package for code only one app uses.

## When you open the PR

Every page, dashboard section or app changes what a user sees, so its PR carries screenshots of each new or changed screen, at desktop and mobile, with local fake data only: follow step 0b of the `github-review` skill.
