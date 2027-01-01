import { defineConfig, devices } from "@playwright/test";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

// End-to-end tests for every web app, against the local stack (`make dev`:
// every Go service and every app's dev server, no GCP). Each app keeps its
// tests in apps/<name>/e2e and gets a project here, on the dev server port
// in its vite.config.ts, so a new app needs no change to this file.
const apps = readdirSync(join(__dirname, "apps"), { withFileTypes: true })
  .filter((dir) => dir.isDirectory() && existsSync(join(__dirname, `apps/${dir.name}/e2e`)))
  .map((dir) => {
    const vite = readFileSync(join(__dirname, `apps/${dir.name}/vite.config.ts`), "utf8");
    const port = vite.match(/\bport:\s*(\d+)/)?.[1];
    if (!port) throw new Error(`apps/${dir.name}/vite.config.ts sets no server.port`);
    return { name: dir.name, port: Number(port) };
  });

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
  // CI has no GPU, so a fake of ComfyUI's API stands in there, on ComfyUI's
  // address (apps/agents/internal/comfyui/comfyuitest): the image agent's
  // tests check the flow, not the model. Locally they run on the real
  // ComfyUI, which must have its models (the comfyui skill).
  webServer: [
    {
      command: "./scripts/dev.sh",
      url: "http://localhost:8080/healthz",
      reuseExistingServer: !ci,
      timeout: 180_000,
    },
    ...(ci
      ? [
          {
            command: "go run ./apps/agents/internal/comfyui/comfyuitest/fakecomfyui",
            url: "http://127.0.0.1:8188/system_stats",
            reuseExistingServer: false,
            timeout: 120_000,
          },
        ]
      : []),
  ],
  globalSetup: "./playwright.setup.ts",
  projects: apps.map((app) => ({
    name: app.name,
    testDir: `apps/${app.name}/e2e`,
    use: { ...devices["Desktop Chrome"], baseURL: `http://localhost:${app.port}` },
  })),
});
