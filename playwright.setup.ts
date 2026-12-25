import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import type { FullConfig } from "@playwright/test";

// Services whose /readyz needs something outside the local stack, so waiting
// for it would block every test: wait only until they're up (/healthz).
// homelab-workers is ready only when Ollama runs on this machine.
const upIsEnough = new Set(["homelab-workers"]);

// Every Go service's readiness URL, on the default port its main.go passes to
// config.Load, so a new service needs no change to this file.
function serviceURLs(): string[] {
  const root = join(__dirname, "apps");
  return readdirSync(root, { withFileTypes: true }).flatMap((dir) => {
    const main = join(root, dir.name, "cmd", dir.name, "main.go");
    if (!dir.isDirectory() || !existsSync(main)) return [];
    const port = readFileSync(main, "utf8").match(/config\.Load\("[^"]+",\s*(\d+)\)/)?.[1];
    if (!port) throw new Error(`${main} doesn't call config.Load with a port`);
    const check = upIsEnough.has(dir.name) ? "healthz" : "readyz";
    return [`http://localhost:${port}/${check}`];
  });
}

// The web server check only waits for the gateway. Wait for every service and
// every app's dev server too, so the first test doesn't race the stack.
export default async function waitForStack(config: FullConfig) {
  const urls = [...serviceURLs(), ...config.projects.map((p) => String(p.use.baseURL))];
  const deadline = Date.now() + 120_000;
  for (const url of urls) {
    for (;;) {
      const ok = await fetch(url).then(
        (res) => res.ok,
        () => false,
      );
      if (ok) break;
      if (Date.now() > deadline) throw new Error(`The local stack isn't ready: ${url}`);
      await new Promise((resolve) => setTimeout(resolve, 1000));
    }
  }
}
