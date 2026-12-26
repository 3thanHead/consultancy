import { type ChildProcess, execFileSync, spawn } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { expect, test } from "@playwright/test";

// The dev server builds pages in the browser, so these tests make the
// production build and visit that, served by `vite preview`.
const port = 5190;
const app = join(import.meta.dirname, "..");
const vite = join(app, "../../node_modules/vite/bin/vite.js");

let outDir = "";
let server: ChildProcess | undefined;

test.use({ baseURL: `http://localhost:${port}` });

test.beforeAll(async () => {
  outDir = mkdtempSync(join(tmpdir(), "site-build-"));
  const env = { ...process.env, NODE_ENV: "production", SITE_INDEXABLE: "" };
  execFileSync(process.execPath, [vite, "build", "--outDir", outDir, "--emptyOutDir"], {
    cwd: app,
    env,
  });
  server = spawn(
    process.execPath,
    [vite, "preview", "--outDir", outDir, "--port", String(port), "--strictPort"],
    // Vite stops when its input closes, so keep that open.
    { cwd: app, env, stdio: ["pipe", "ignore", "inherit"] },
  );
  await expect
    .poll(() =>
      fetch(`http://localhost:${port}/`).then(
        (res) => res.status,
        () => 0,
      ),
    )
    .toBe(200);
});

test.afterAll(() => {
  server?.kill();
  rmSync(outDir, { recursive: true, force: true });
});

const pages = [
  {
    path: "/",
    title: "Link & Signal | AI workflow automation for small businesses",
    heading: "Put the busywork on autopilot.",
    text: "Pull the details out of emails, forms and PDFs",
  },
  {
    path: "/services",
    title: "Business apps, portals and automation | Link & Signal",
    heading: "What we build",
    text: "Your business runs on a spreadsheet, a whiteboard or paper forms.",
  },
  {
    path: "/consultation",
    title: "Book a free consultation | Link & Signal",
    heading: "Book a free consultation",
    text: "Which workflow would you like to automate?",
  },
];

test.describe("without JavaScript", () => {
  test.use({ javaScriptEnabled: false });

  for (const { path, title, heading, text } of pages) {
    test(
      `a crawler without JavaScript reads ${path}, its title and its links`,
      { tag: "@ticket-553" },
      async ({ page }) => {
        await page.goto(path);
        await expect(page).toHaveTitle(title);
        await expect(page.getByRole("heading", { level: 1 })).toHaveText(heading);
        await expect(page.getByText(text)).toBeVisible();
        await page
          .getByRole("navigation", { name: "Main" })
          .getByRole("link", { name: "Services", exact: true })
          .click();
        await expect(page).toHaveURL("/services");
      },
    );
  }

  test(
    "the intake form can't be sent without JavaScript, so nothing typed is lost or leaked",
    { tag: "@ticket-553" },
    async ({ page }) => {
      await page.goto("/consultation");
      await expect(page.getByRole("button", { name: "Send request" })).toBeDisabled();
      await expect(page.getByLabel("Your name")).not.toBeEditable();
      await page.getByLabel("Your name").press("Enter");
      await expect(page).toHaveURL("/consultation");
    },
  );
});

test(
  "with JavaScript the ready-made pages start cleanly and the form works",
  { tag: "@ticket-553" },
  async ({ page }) => {
    const problems: string[] = [];
    page.on("pageerror", (err) => problems.push(err.message));
    page.on("console", (msg) => {
      if (msg.type() === "error") problems.push(msg.text());
    });
    for (const { path, title } of pages) {
      await page.goto(path);
      await expect(page).toHaveTitle(title);
      // Set by React once it runs.
      await expect(page.getByText("API status: online")).toBeVisible();
    }
    await page.getByRole("button", { name: "Send request" }).click();
    await expect(page.getByRole("link", { name: "Enter your name." })).toBeVisible();
    expect(problems).toEqual([]);

    await page.getByRole("link", { name: "Link & Signal" }).first().click();
    await expect(page).toHaveTitle(pages[0]!.title);
  },
);

test(
  "an unknown address answers 404 with the not found page",
  { tag: "@ticket-553" },
  async ({ page }) => {
    for (const path of ["/no-such-page", "/services/no-such-page"]) {
      const res = await page.goto(path);
      expect(res?.status()).toBe(404);
      await expect(page.getByRole("heading", { name: "Page not found" })).toBeVisible();
    }
  },
);

test(
  "crawlers get robots.txt and the sitemap, and a build that isn't production asks not to be listed",
  { tag: "@ticket-553" },
  async ({ request }) => {
    const robots = await (await request.get("/robots.txt")).text();
    expect(robots).toContain("Sitemap: https://linkandsignal.com/sitemap.xml");
    const sitemap = await (await request.get("/sitemap.xml")).text();
    for (const { path } of pages) {
      expect(sitemap).toContain(`<loc>https://linkandsignal.com${path}</loc>`);
      expect(await (await request.get(path)).text()).toContain(
        '<meta name="robots" content="noindex" />',
      );
    }
  },
);
