---
name: add-web-page
description: Add a new page/route to the React web frontend, optionally backed by a gateway API call. Use when asked to add a page, screen or route to the web app.
---

# Add a web page

1. Create `apps/site/src/pages/<Name>Page.tsx` exporting a named component `<Name>Page`.
2. Register the route in `apps/site/src/router.tsx` under the `Layout` children (keep the `*` not-found route last).
3. If it needs data, add a typed function to `apps/site/src/api/client.ts` using `apiFetch<T>("/<resource>")`.
   Paths are relative to `/api/v1`, and the Vite dev server proxies `/api` to the gateway on :8080.
4. Add a colocated test `apps/site/src/pages/<Name>Page.test.tsx` (Vitest + Testing Library; mock `fetch` with `vi.spyOn(globalThis, "fetch")`, see `HomePage.test.tsx`).
   Wrap in `MemoryRouter` from `react-router` if the page uses `Link`/hooks.
   For a user flow, add a Playwright test in `apps/site/e2e/<name>.spec.ts` (see `home.spec.ts`), tagged with the ticket it verifies: `test("...", { tag: "@ticket-N" }, async ({ page }) => ...)`. `make web-lint` fails on a test without a tag.
5. Use the `@/` import alias for anything under `apps/site/src`.
6. Verify: `make web-lint web-test web-build web-e2e`.
