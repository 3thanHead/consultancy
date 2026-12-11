import type { FullConfig } from "@playwright/test";

// The web server check only waits for the gateway. Wait for every service and
// every app's dev server too, so the first test doesn't race the stack.
const services = ["http://localhost:8080/readyz", "http://localhost:8081/readyz"];

export default async function waitForStack(config: FullConfig) {
  const urls = [...services, ...config.projects.map((p) => String(p.use.baseURL))];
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
