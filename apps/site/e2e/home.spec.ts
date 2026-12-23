import { expect, test } from "@playwright/test";

test("the home page loads and reaches the API", { tag: "@ticket-51" }, async ({ page }) => {
  await page.goto("/");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(
    "Put the busywork on autopilot.",
  );
  await expect(page.getByText("API status: online")).toBeVisible();
});

test("the API status answers through the gateway", { tag: "@ticket-51" }, async ({ request }) => {
  const res = await request.get("/api/v1/status");
  expect(res.ok()).toBe(true);
});

test(
  "an unknown page shows not found with a link home",
  { tag: "@ticket-298" },
  async ({ page }) => {
    await page.goto("/no-such-page");
    await expect(page.getByRole("heading", { name: "Page not found" })).toBeVisible();
    await page.getByRole("link", { name: "Go home" }).click();
    await expect(page).toHaveURL("/");
  },
);
