import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

const desktop = { width: 1280, height: 800 };
const mobile = { width: 375, height: 740 };

const noSideScroll = (page: Page) =>
  page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth);

const sections = [
  "What we automate",
  "Example: onboarding a new vendor",
  "How it works",
  "More we build",
  "Tell us about one workflow",
];

test(
  "a visitor sees the headline, the main action and an illustrative workflow",
  { tag: "@ticket-68" },
  async ({ page }) => {
    await page.goto("/");
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(
      "Put the busywork on autopilot.",
    );
    await expect(
      page.getByText(
        "Automate document intake, approvals, and system updates without building a team.",
      ),
    ).toBeVisible();
    await expect(
      page.getByRole("main").getByRole("link", { name: "Book a free consultation" }).first(),
    ).toBeVisible();
    const mockup = page.getByRole("figure", { name: "Illustrative vendor onboarding flow" });
    await expect(mockup).toBeVisible();
    await expect(mockup.getByText("Needs approval")).toBeVisible();
  },
);

test(
  "the header links take a visitor to each part of the page",
  { tag: "@ticket-68" },
  async ({ page }) => {
    await page.goto("/");
    const menu = page.getByRole("navigation", { name: "Main" });
    for (const [link, hash, heading] of [
      ["What we automate", "#automate", "What we automate"],
      ["Example", "#example", "Example: onboarding a new vendor"],
      ["How it works", "#how-it-works", "How it works"],
    ] as const) {
      await test.step(link, async () => {
        await menu.getByRole("link", { name: link, exact: true }).click();
        await expect(page).toHaveURL(`/${hash}`);
        await expect(page.getByRole("heading", { level: 2, name: heading })).toBeInViewport();
      });
    }
  },
);

test(
  "every Book a free consultation button opens the intake form",
  { tag: ["@ticket-68", "@ticket-70"] },
  async ({ page }) => {
    const form = page.getByRole("heading", { level: 1, name: "Book a free consultation" });
    await test.step("the header button opens the form", async () => {
      await page.goto("/");
      await page
        .getByRole("navigation", { name: "Main" })
        .getByRole("link", { name: "Book a free consultation" })
        .click();
      await expect(page).toHaveURL("/consultation");
      await expect(form).toBeVisible();
    });
    await test.step("the hero button opens the form", async () => {
      await page.goto("/");
      await page
        .getByRole("region", { name: "Put the busywork on autopilot." })
        .getByRole("link", { name: "Book a free consultation" })
        .click();
      await expect(page).toHaveURL("/consultation");
      await expect(form).toBeVisible();
    });
    await test.step("from another page, the header button opens the form", async () => {
      await page.goto("/no-such-page");
      await page
        .getByRole("navigation", { name: "Main" })
        .getByRole("link", { name: "Book a free consultation" })
        .click();
      await expect(page).toHaveURL("/consultation");
      await expect(form).toBeVisible();
    });
    await test.step("Contact's button opens the form, and the email address stays", async () => {
      await page.goto("/");
      const contact = page.getByRole("region", { name: "Tell us about one workflow" });
      await expect(contact.getByRole("link", { name: "hello@linkandsignal.com" })).toBeVisible();
      await contact.getByRole("link", { name: "Book a free consultation" }).click();
      await expect(page).toHaveURL("/consultation");
      await expect(form).toBeVisible();
    });
  },
);

test(
  "the vendor example is marked illustrative and uses no client data",
  { tag: "@ticket-68" },
  async ({ page }) => {
    await page.goto("/#example");
    const example = page.getByRole("region", { name: "Example: onboarding a new vendor" });
    await expect(example.getByText("Illustrative", { exact: true })).toBeVisible();
    await expect(example.getByRole("listitem")).toHaveCount(4);
    await expect(example.getByText(/illustrative and uses no client data/)).toBeVisible();
  },
);

for (const [name, viewport] of Object.entries({ desktop, mobile })) {
  test(
    `the home page reads well on ${name}, with nothing scrolling sideways`,
    { tag: "@ticket-68" },
    async ({ page }) => {
      await page.setViewportSize(viewport);
      await page.goto("/");
      await expect(page.getByRole("navigation", { name: "Main" })).toBeVisible();
      for (const heading of sections) {
        const h2 = page.getByRole("heading", { level: 2, name: heading });
        await h2.scrollIntoViewIfNeeded();
        await expect(h2).toBeVisible();
      }
      expect(await noSideScroll(page)).toBe(true);
    },
  );

  test(
    `the home page passes accessibility checks on ${name}`,
    { tag: "@ticket-68" },
    async ({ page }) => {
      await page.setViewportSize(viewport);
      await page.goto("/");
      await expect(page.getByRole("heading", { level: 2, name: sections[4] })).toBeAttached();
      const results = await new AxeBuilder({ page }).analyze();
      expect(results.violations).toEqual([]);
    },
  );
}
