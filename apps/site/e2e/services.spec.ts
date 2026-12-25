import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

const desktop = { width: 1280, height: 800 };
const mobile = { width: 375, height: 740 };

// The `##` headings of docs/services.md, which the page lists in order.
const services = [
  "Custom business apps",
  "Customer portals",
  "Integrations and automation",
  "AI assistants",
  "Managed hosting and support",
];

const noSideScroll = (page: Page) =>
  page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth);

test(
  "a visitor reads what each service is for and books a free consultation from it",
  { tag: "@ticket-69" },
  async ({ page }) => {
    for (const name of services) {
      await test.step(name, async () => {
        await page.goto("/services");
        await expect(page.getByRole("heading", { level: 1, name: "What we build" })).toBeVisible();
        const service = page.getByRole("region", { name });
        await expect(
          service.getByRole("heading", { level: 3, name: "You might need this if" }),
        ).toBeVisible();
        await expect(service.getByRole("listitem").first()).toBeVisible();
        await expect(
          service.getByRole("heading", { level: 3, name: "Typical engagement" }),
        ).toBeVisible();
        await service.getByRole("link", { name: "Book a free consultation" }).click();
        await expect(page).toHaveURL("/consultation");
        await expect(
          page.getByRole("heading", { level: 1, name: "Book a free consultation" }),
        ).toBeVisible();
      });
    }
  },
);

test(
  "the header, the home page and the page's own index lead to each service",
  { tag: "@ticket-69" },
  async ({ page }) => {
    await test.step("the header's Services link opens the page", async () => {
      await page.goto("/");
      await page
        .getByRole("navigation", { name: "Main" })
        .getByRole("link", { name: "Services", exact: true })
        .click();
      await expect(page).toHaveURL("/services");
      await expect(page.getByRole("heading", { level: 1, name: "What we build" })).toBeVisible();
    });
    await test.step("a service on the home page opens its part of the page", async () => {
      await page.goto("/#services");
      await page
        .getByRole("region", { name: "More we build" })
        .getByRole("link", { name: "Customer portals" })
        .click();
      await expect(page).toHaveURL("/services#customer-portals");
      await expect(
        page.getByRole("heading", { level: 2, name: "Customer portals" }),
      ).toBeInViewport();
    });
    await test.step("the home page links to the whole services page", async () => {
      await page.goto("/#services");
      await page.getByRole("link", { name: "See what each service includes" }).click();
      await expect(page).toHaveURL("/services");
    });
    await test.step("the page's index jumps to each service", async () => {
      await page.goto("/services");
      await page
        .getByRole("list", { name: "Services on this page" })
        .getByRole("link", { name: "Managed hosting and support" })
        .click();
      await expect(page).toHaveURL("/services#managed-hosting-and-support");
      await expect(
        page.getByRole("heading", { level: 2, name: "Managed hosting and support" }),
      ).toBeInViewport();
    });
  },
);

test(
  "the services page lists every service we sell, in order, and names no prices",
  { tag: "@ticket-69" },
  async ({ page }) => {
    await page.goto("/services");
    await expect(page.getByRole("heading", { level: 2 })).toHaveText([
      "Who we work with",
      ...services,
      "Not sure where to start?",
    ]);
    await expect(page.getByRole("main")).not.toContainText(/[$€£]/);
  },
);

for (const [name, viewport] of Object.entries({ desktop, mobile })) {
  test(
    `the services page reads well on ${name}, with nothing scrolling sideways`,
    { tag: "@ticket-69" },
    async ({ page }) => {
      await page.setViewportSize(viewport);
      await page.goto("/services");
      for (const heading of services) {
        const h2 = page.getByRole("heading", { level: 2, name: heading });
        await h2.scrollIntoViewIfNeeded();
        await expect(h2).toBeVisible();
      }
      expect(await noSideScroll(page)).toBe(true);
    },
  );

  test(
    `the services page passes accessibility checks on ${name}`,
    { tag: "@ticket-69" },
    async ({ page }) => {
      await page.setViewportSize(viewport);
      await page.goto("/services");
      await expect(page.getByRole("heading", { level: 2, name: services[4] })).toBeAttached();
      const results = await new AxeBuilder({ page }).analyze();
      expect(results.violations).toEqual([]);
    },
  );
}
