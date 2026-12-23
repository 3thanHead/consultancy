import AxeBuilder from "@axe-core/playwright";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";

const desktop = { width: 1280, height: 800 };
const mobile = { width: 375, height: 740 };

// A unique address per test, so each finds only the lead it made.
const uniqueEmail = (who: string) =>
  `${who}-${Date.now()}-${Math.floor(Math.random() * 1e6)}@acme.example`;

// The leads with this email, through the staff route (STAFF_AUTH=local lets
// every local request in as staff).
async function leadsFor(request: APIRequestContext, email: string) {
  const res = await request.get(`/api/v1/leads?source=contact_us&q=${encodeURIComponent(email)}`);
  expect(res.ok()).toBe(true);
  return (
    (await res.json()) as { leads: { contact: { email: string; name: string }; notes: string }[] }
  ).leads;
}

async function fillIn(page: Page, email: string) {
  await page.getByLabel("Your name").fill("Ana Silva");
  await page.getByLabel("Work email").fill(email);
  await page.getByLabel("Company", { exact: true }).fill("Acme");
  await page.getByLabel("Company website (optional)").fill("www.acme.example");
  await page
    .getByLabel("Which workflow would you like to automate?")
    .fill("We copy vendor forms into the ERP by hand.");
}

test(
  "a visitor sends the intake form and it becomes a new lead",
  { tag: "@ticket-93" },
  async ({ page, request }) => {
    const email = uniqueEmail("ana");
    await test.step("fill in and send the form", async () => {
      await page.goto("/consultation");
      await fillIn(page, email);
      await page.getByRole("button", { name: "Send request" }).click();
    });
    await test.step("the page thanks the visitor", async () => {
      await expect(
        page.getByRole("heading", { level: 1, name: "Thanks, we've got it" }),
      ).toBeFocused();
      await expect(page.getByRole("link", { name: "Back to the home page" })).toHaveAttribute(
        "href",
        "/",
      );
    });
    await test.step("staff see it as a contact_us lead", async () => {
      const leads = await leadsFor(request, email);
      expect(leads).toHaveLength(1);
      expect(leads[0]).toMatchObject({
        source: "contact_us",
        stage: "new",
        company: { name: "Acme", domain: "acme.example" },
        contact: { name: "Ana Silva", email },
        notes: "We copy vendor forms into the ERP by hand.",
      });
    });
  },
);

test(
  "missing and wrong answers are explained before anything is sent",
  { tag: "@ticket-93" },
  async ({ page }) => {
    const sent: string[] = [];
    page.on("request", (r) => {
      if (r.url().includes("/api/v1/intake")) sent.push(r.method());
    });
    await page.goto("/consultation");

    await test.step("an empty form lists every required field", async () => {
      await page.getByRole("button", { name: "Send request" }).click();
      const summary = page.getByText("Please fix the fields marked below.");
      await expect(summary).toBeVisible();
      for (const message of [
        "Enter your name.",
        "Enter your email address.",
        "Enter your company's name.",
        "Tell us about the workflow.",
      ]) {
        await expect(page.getByRole("link", { name: message })).toBeVisible();
      }
      await expect(page.getByLabel("Your name")).toHaveAttribute("aria-invalid", "true");
    });
    await test.step("a summary link takes the visitor to its field", async () => {
      await page.getByRole("link", { name: "Enter your email address." }).click();
      await expect(page.getByLabel("Work email")).toBeFocused();
    });
    await test.step("a malformed email and website are caught", async () => {
      await fillIn(page, "ana@");
      await page.getByLabel("Company website (optional)").fill("not a site");
      await page.getByRole("button", { name: "Send request" }).click();
      await expect(page.getByLabel("Work email")).toHaveAccessibleDescription(
        "Enter an email address such as name@company.com.",
      );
      await expect(page.getByLabel("Company website (optional)")).toHaveAccessibleDescription(
        "Enter a website such as company.com.",
      );
    });
    expect(sent).toEqual([]);
  },
);

test(
  "the server checks the same fields and says which are wrong",
  { tag: "@ticket-93" },
  async ({ request }) => {
    const res = await request.post("/api/v1/intake", {
      data: {
        name: "",
        email: "ana@",
        company: "Acme",
        website: "",
        phone: "",
        workflow: "x",
        nickname: "",
      },
    });
    expect(res.status()).toBe(400);
    const body = (await res.json()) as { fields: Record<string, string> };
    expect(Object.keys(body.fields).sort()).toEqual(["email", "name"]);
  },
);

test(
  "a bot that fills in the hidden field is thanked but makes no lead",
  { tag: "@ticket-93" },
  async ({ request }) => {
    const email = uniqueEmail("bot");
    const res = await request.post("/api/v1/intake", {
      data: {
        name: "Bot",
        email,
        company: "Spam Inc",
        website: "",
        phone: "",
        workflow: "Buy now",
        nickname: "filled by a bot",
      },
    });
    expect(res.status()).toBe(202);
    expect(await res.json()).toEqual({ status: "received" });
    expect(await leadsFor(request, email)).toEqual([]);
  },
);

for (const [name, viewport] of Object.entries({ desktop, mobile })) {
  test(
    `the intake form passes accessibility checks on ${name}, errors shown or not`,
    { tag: "@ticket-93" },
    async ({ page }) => {
      await page.setViewportSize(viewport);
      await page.goto("/consultation");
      await expect(page.getByRole("button", { name: "Send request" })).toBeVisible();
      expect(
        await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
      ).toBe(true);
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);

      await page.getByRole("button", { name: "Send request" }).click();
      await expect(page.getByText("Please fix the fields marked below.")).toBeVisible();
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
    },
  );
}
