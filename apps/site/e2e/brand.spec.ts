import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

const desktop = { width: 1280, height: 800 };
const mobile = { width: 375, height: 740 };

// The symbol is 192 of the horizontal lockup's 802.184 units (its viewBox):
// the master's 464 units at the lockup's 0.41379310 scale.
const symbolWidth = async (page: Page) => {
  const box = await page
    .getByRole("banner")
    .getByRole("img", { name: "Link & Signal" })
    .boundingBox();
  return ((box?.width ?? 0) * 192) / 802.184;
};

const noSideScroll = (page: Page) =>
  page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth);

test(
  "the header shows the Link & Signal logo, linked home",
  { tag: "@ticket-547" },
  async ({ page }) => {
    await page.goto("/no-such-page");
    const home = page.getByRole("banner").getByRole("link", { name: "Link & Signal" });
    await expect(home).toBeVisible();
    await home.click();
    await expect(page).toHaveURL("/");
    await expect(page).toHaveTitle(/^Link & Signal( |$)/);
    await expect(page.getByText("Consultancy")).toHaveCount(0);
  },
);

test(
  "the browser tab shows the Link & Signal icon",
  { tag: "@ticket-547" },
  async ({ page, request }) => {
    await page.goto("/");
    const icons = await page.evaluate(() =>
      [
        ...document.querySelectorAll<HTMLLinkElement>("link[rel=icon], link[rel=apple-touch-icon]"),
      ].map((l) => ({
        rel: l.rel,
        href: new URL(l.href).pathname,
        type: l.type,
        sizes: l.sizes.value,
      })),
    );
    expect(icons).toEqual([
      {
        rel: "icon",
        href: "/brand/Link-and-Signal-Square-Icon.svg",
        type: "image/svg+xml",
        sizes: "",
      },
      { rel: "icon", href: "/favicon-32.png", type: "image/png", sizes: "32x32" },
      { rel: "apple-touch-icon", href: "/apple-touch-icon.png", type: "", sizes: "180x180" },
    ]);
    for (const icon of icons) {
      const res = await request.get(icon.href);
      expect(res.ok(), icon.href).toBe(true);
      expect(res.headers()["content-type"], icon.href).toMatch(/^image\//);
    }
  },
);

test(
  "the logo is the right size on desktop and mobile",
  { tag: "@ticket-547" },
  async ({ page }) => {
    await test.step("desktop: symbol about 48–56 px wide", async () => {
      await page.setViewportSize(desktop);
      await page.goto("/");
      const width = await symbolWidth(page);
      expect(width).toBeGreaterThanOrEqual(48);
      expect(width).toBeLessThanOrEqual(56);
      expect(await noSideScroll(page)).toBe(true);
    });
    await test.step("mobile: symbol about 38–44 px wide, nothing scrolls sideways", async () => {
      await page.setViewportSize(mobile);
      await page.goto("/");
      const width = await symbolWidth(page);
      expect(width).toBeGreaterThanOrEqual(38);
      expect(width).toBeLessThanOrEqual(44);
      expect(await noSideScroll(page)).toBe(true);
    });
  },
);

test(
  "a keyboard user sees where focus is, on light and dark",
  { tag: "@ticket-547" },
  async ({ page }) => {
    await page.goto("/");
    const outline = (name: string, inFooter = false) =>
      (inFooter ? page.getByRole("contentinfo") : page.getByRole("banner"))
        .getByRole("link", { name })
        .evaluate((el) => getComputedStyle(el).outline);

    await test.step("the first Tab shows a skip link", async () => {
      await page.keyboard.press("Tab");
      const skip = page.getByRole("link", { name: "Skip to content" });
      await expect(skip).toBeFocused();
      await expect(skip).toBeInViewport();
    });
    await test.step("the header logo gets a navy focus ring", async () => {
      await page.keyboard.press("Tab");
      await expect(
        page.getByRole("banner").getByRole("link", { name: "Link & Signal" }),
      ).toBeFocused();
      expect(await outline("Link & Signal")).toContain("rgb(17, 24, 39)");
    });
    await test.step("the footer logo, on navy, gets an orange focus ring", async () => {
      const footerLogo = page.getByRole("contentinfo").getByRole("link", { name: "Link & Signal" });
      await footerLogo.focus();
      await page.keyboard.press("Shift+Tab");
      await page.keyboard.press("Tab");
      await expect(footerLogo).toBeFocused();
      expect(await outline("Link & Signal", true)).toContain("rgb(255, 107, 53)");
    });
  },
);

for (const [name, viewport] of Object.entries({ desktop, mobile })) {
  test(
    `the branded pages pass accessibility checks on ${name}`,
    { tag: "@ticket-547" },
    async ({ page }) => {
      await page.setViewportSize(viewport);
      for (const path of ["/", "/no-such-page"]) {
        await page.goto(path);
        await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
        const results = await new AxeBuilder({ page }).analyze();
        expect(results.violations, path).toEqual([]);
      }
    },
  );
}
