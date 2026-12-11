---
name: playwright-tests
description: Write and update Playwright end-to-end tests for a feature while you build it, tagged with its ticket, so the nightly sanity run and the release gate cover it. Use whenever you add or change anything a user can see or do (a page, flow, form, dashboard section, or an API route a web app calls), fix a `BUG:` ticket, or are asked for end-to-end, browser or Playwright tests.
---

# Playwright tests, written with the feature

Every user-facing feature ships with Playwright tests in the same PR. They are how a feature passes QA: the nightly sanity run moves a failing ticket from QA back to In Progress, a failure in a Done feature opens a `BUG:` ticket, and the Release QA check holds a release until they pass (README, "End-to-end tests"). A feature without tests can't be checked by any of that.

The harness is already set up: [playwright.config.ts](../../../playwright.config.ts) starts the local stack (every Go service and every app's dev server, no GCP), with one project per app that has an `e2e/` folder (found on its own, on the port in its `vite.config.ts`). Tests live in `apps/<app>/e2e/*.spec.ts`.

## 1. Start from the ticket

- Read the ticket and its acceptance criteria (the `github-project` skill). Use the most specific ticket: the sub-issue that builds the feature, not its parent.
- Each acceptance criterion a user can observe (something shown, a page reached, an error, something blocked) becomes a test, or a `test.step` in a flow test. Criteria about infrastructure, cost or docs don't.
- Write the list of tests before the code, as test titles: what the user does and sees, in plain words ("a visitor submits the intake form and sees the confirmation").

## 2. Write the tests alongside the code

- **File:** `apps/<app>/e2e/<feature>.spec.ts`, one file per feature. A new app gets a project in `playwright.config.ts` with its port from its `vite.config.ts`.
- **Tag every test** with its ticket: `test("…", { tag: "@ticket-N" }, async ({ page }) => …)`. `make web-lint` fails on a test without one (`scripts/e2e-tags.sh`). A test that checks two tickets' features can carry two tags.
- **Write a test first and see it fail** against the running stack, then build until it passes. A test that never failed may not test anything.
- Run the stack once with `make dev` in another terminal; `make web-e2e` reuses it. Run one file or test while working:
  ```sh
  make web-e2e E2E_ARGS="--project site apps/site/e2e/intake.spec.ts"
  make web-e2e E2E_ARGS="--project site -g 'submits the intake form' --headed"
  ```
- To find locators, `npx playwright codegen http://localhost:5173` records clicks as code; keep the locators, rewrite the rest to these conventions.

## 3. Conventions

- **Locate like a user:** `getByRole` (with its accessible name), then `getByLabel`, `getByText`, `getByPlaceholder`. Use `getByTestId` only when there is nothing a user would see, and add the `data-testid` in the component. No CSS or XPath selectors. A locator that's hard to write often means the page isn't accessible: fix the markup.
- **Assert with web-first assertions** (`await expect(locator).toBeVisible()`, `toHaveText`, `toHaveURL`), which wait. Never `page.waitForTimeout` or fixed sleeps.
- **Each test stands alone:** it creates the data it needs, through the UI or the API (`request.post("/api/v1/…")`), with unique values (`` `lead-${Date.now()}` ``), and doesn't depend on another test or on test order. Don't rely on data a previous run left behind.
- **Local only:** tests run against the local stack, never GCP, a real email or payment provider, or the internet. A feature that calls an external service has a local fake behind its interface (the local-first rule in `CLAUDE.md`); test against that.
- **API behaviour a page relies on:** check it with the `request` fixture against `/api/v1/…` (the app's dev server proxies it to the gateway), including the error statuses the UI handles.
- **Flows:** one test per user journey, with `test.step("…")` for its stages, so a failure names the step. Keep each test under about 30 seconds.
- **Names:** test titles say what the user does and sees; they become `BUG:` ticket titles when a Done feature breaks, so make them read well there.

## 4. When a feature changes or breaks

- **Changing a feature:** update its tests in the same PR. If behaviour changes on purpose, change the assertion and say so in the PR description. Never delete, skip (`test.skip`, `test.fixme`) or weaken a test just to make CI pass.
- **Fixing a `BUG:` ticket:** the failing test named in the bug already reproduces it; run it first and see it fail. If no test caught the bug, add one tagged with the bug's ticket (`@ticket-<bug>`), see it fail, then fix. Keep the original test's tag on the feature ticket.
- **Flaky tests:** a test that passed on retry is reported as flaky. Fix the cause (a missing web-first assertion, shared data, an unawaited action); don't add retries or timeouts.

## 5. Verify and hand off

```sh
make web-lint                      # includes the ticket-tag check
make web-e2e                       # every app's tests against the local stack: CI won't run them on your PR
```

- Break the feature on purpose once (or revert the fix, for a bug) and check that its test fails, then restore it.
- In the PR description, list the tests added or changed and the acceptance criteria they cover. Criteria without a test (manual QA) stay in the ticket's QA checklist.
- **CI doesn't run them on your PR.** PRs into `develop` run only the tag check (in `make web-lint`); the suite runs in the Nightly sanity run on `develop` and as the Release QA check on PRs into `main`. So run `make web-e2e` yourself before you push, and say in the PR description that it passed. When those runs fail, they list each failing test with its ticket and board status, move or file tickets, and upload the `playwright-report` artifact with traces and screenshots (`npx playwright show-trace <trace.zip>`).
