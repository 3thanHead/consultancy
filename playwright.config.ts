import { defineConfig, devices } from "@playwright/test";

// End-to-end tests for every web app, against the local stack (`make dev`:
// every Go service and every app's dev server, no GCP). Each app keeps its
// tests in apps/<name>/e2e and gets a project here, with the port from its
// vite.config.ts; add one when an app is added.
const apps = [{ name: "site", port: 5173 }];

const ci = !!process.env.CI;

export default defineConfig({
  forbidOnly: ci,
  // One retry in CI, so a one-off flake is reported as flaky, not failed.
  retries: ci ? 1 : 0,
  reporter: ci
    ? [
        ["list"],
        ["html", { open: "never" }],
        ["json", { outputFile: "playwright-report/results.json" }],
      ]
    : "list",
  use: { trace: "retain-on-failure", screenshot: "only-on-failure" },
  // Starts the stack unless one is already running (locally, reuse `make dev`).
  webServer: {
    command: "./scripts/dev.sh",
    url: "http://localhost:8080/healthz",
    reuseExistingServer: !ci,
    timeout: 180_000,
  },
  globalSetup: "./playwright.setup.ts",
  projects: apps.map((app) => ({
    name: app.name,
    testDir: `apps/${app.name}/e2e`,
    use: { ...devices["Desktop Chrome"], baseURL: `http://localhost:${app.port}` },
  })),
});
