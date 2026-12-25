#!/usr/bin/env node
// Capture a page at desktop and mobile size for a PR description.
//
// Usage:
//   node .claude/skills/github-review/scripts/capture.mjs URL OUT_PREFIX
//
// Writes OUT_PREFIX-desktop.png (1280x800 at 2x) and OUT_PREFIX-mobile.png
// (iPhone 13, 390x844 at 3x), full page. The high pixel density keeps text
// sharp when GitHub scales the images down. It uses the Chromium that
// `make web-e2e-install` installs: the Playwright CLI's --device always uses
// WebKit, which isn't installed. For a state that needs clicks or typing, copy
// it to an untracked file at the repo root and add the steps before the
// screenshot (github-review skill, step 0b).
import { chromium, devices } from "@playwright/test";

const [url, prefix] = process.argv.slice(2);
if (!url || !prefix) {
  console.error("usage: capture.mjs URL OUT_PREFIX");
  process.exit(2);
}

// The device's browser type is WebKit; keep only its viewport, scale and touch.
// eslint-disable-next-line no-unused-vars
const { defaultBrowserType, ...iphone } = devices["iPhone 13"];
const sizes = {
  desktop: { viewport: { width: 1280, height: 800 }, deviceScaleFactor: 2 },
  mobile: iphone,
};

const browser = await chromium.launch();
try {
  for (const [name, options] of Object.entries(sizes)) {
    const context = await browser.newContext(options);
    const page = await context.newPage();
    const response = await page.goto(url, { waitUntil: "networkidle" });
    if (!response?.ok()) {
      console.error(`warning: ${url} answered ${response?.status()}`);
    }
    const path = `${prefix}-${name}.png`;
    await page.screenshot({ path, fullPage: true });
    console.log(path);
    await context.close();
  }
} finally {
  await browser.close();
}
