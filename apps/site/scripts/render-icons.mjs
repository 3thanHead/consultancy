// Renders the PNG favicons from the square icon SVG with Playwright's Chromium,
// so the PNGs are exact renders of the brand file. Run after the SVG changes:
//   npm run icons --workspace apps/site
// With --sheet DIR it also writes icon-check.png to DIR: the icon at 16, 32
// and 64 px, on light and dark, for checking legibility by eye. The sheet is
// drawn at 2x pixel density, as on most phones and laptops, so it stays sharp
// in a PR description.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { chromium } from "@playwright/test";

const site = resolve(import.meta.dirname, "..");
const svg = readFileSync(resolve(site, "public/brand/Link-and-Signal-Square-Icon.svg"), "utf8");
const src = `data:image/svg+xml;base64,${Buffer.from(svg).toString("base64")}`;

const browser = await chromium.launch();
try {
  const page = await browser.newPage();
  for (const [size, file] of [
    [32, "favicon-32.png"],
    [180, "apple-touch-icon.png"],
  ]) {
    await page.setViewportSize({ width: size, height: size });
    await page.setContent(
      `<style>html,body{margin:0}img{display:block}</style><img src="${src}" width="${size}" height="${size}">`,
    );
    await page.locator("img").screenshot({ path: resolve(site, "public", file) });
    console.log(`wrote public/${file}`);
  }

  const sheet = process.argv.indexOf("--sheet");
  if (sheet !== -1) {
    const dir = process.argv[sheet + 1];
    const row = [16, 32, 64]
      .map(
        (s) =>
          `<figure><img src="${src}" width="${s}" height="${s}"><figcaption>${s} px</figcaption></figure>`,
      )
      .join("");
    const sheetPage = await browser.newPage({
      viewport: { width: 420, height: 260 },
      deviceScaleFactor: 2,
    });
    await sheetPage.setContent(`<style>
      body{margin:0;font:14px system-ui}
      .row{display:flex;gap:32px;align-items:end;padding:24px}
      figure{margin:0;text-align:center}
      .light{background:#f8fafc;color:#111827}.dark{background:#111827;color:#f8fafc}
    </style><div class="row light">${row}</div><div class="row dark">${row}</div>`);
    await sheetPage.screenshot({ path: resolve(dir, "icon-check.png"), fullPage: true });
    console.log(`wrote ${resolve(dir, "icon-check.png")}`);
  }
} finally {
  await browser.close();
}
