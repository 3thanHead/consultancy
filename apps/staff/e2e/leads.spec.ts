import { expect, test, type APIRequestContext, type Page } from "@playwright/test";

const tag = "@ticket-323";
let count = 0;

// addLead adds a lead through the API, with a name no other test uses.
async function addLead(request: APIRequestContext, source = "manual") {
  const name = `Lead ${Date.now()}-${process.pid}-${++count}`;
  const res = await request.post("/api/v1/leads", {
    data: { source, company: { name: `${name} Ltd` }, contact: { name }, notes: "Wants a demo" },
  });
  expect(res.status()).toBe(201);
  return { id: ((await res.json()) as { id: string }).id, name };
}

const search = async (page: Page, text: string) => {
  await page.getByRole("searchbox", { name: "Search" }).fill(text);
  await page.getByRole("button", { name: "Search" }).click();
};

test("staff find leads by name, source, stage and owner", { tag }, async ({ page, request }) => {
  const { name } = await addLead(request, "web_plugin");
  const link = page.getByRole("link", { name, exact: true });
  const none = page.getByText("No leads match these filters.");

  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Leads" })).toBeVisible();
  await search(page, name);
  await expect(link).toBeVisible();

  for (const [filter, match, other] of [
    ["Source", "Web plugin", "Contact Us"],
    ["Stage", "New", "Won"],
    ["Owner", "Nobody", "Me"],
  ] as const) {
    await test.step(filter, async () => {
      const select = page.getByRole("combobox", { name: filter });
      await select.selectOption({ label: other });
      await expect(none).toBeVisible();
      await select.selectOption({ label: match });
      await expect(link).toBeVisible();
    });
  }
  await page.reload();
  await expect(page.getByRole("combobox", { name: "Stage" })).toHaveValue("new");
  await expect(link).toBeVisible();
});

test(
  "staff assign a lead, and the history shows who did it",
  { tag },
  async ({ page, request }) => {
    const { id } = await addLead(request);
    const me = ((await (await request.get("/api/v1/me")).json()) as { email: string }).email;
    const history = page.getByRole("list", { name: "History" }).getByRole("listitem");

    await page.goto(`/leads/${id}`);
    await page.getByRole("button", { name: "Assign to me" }).click();
    await expect(history).toHaveCount(1);
    await expect(history.first()).toContainText(`Assigned to ${me}`);

    await page.getByLabel("Staff email").fill("kim@example.com");
    await page.getByRole("button", { name: "Assign", exact: true }).click();
    await expect(history).toHaveCount(2);
    await expect(history.first()).toContainText("Assigned to kim@example.com");
    await expect(history.first()).toContainText(`${me},`);

    await page.getByRole("button", { name: "Unassign" }).click();
    await expect(history.first()).toContainText("Unassigned from kim@example.com");
  },
);

test(
  "staff move a lead through its stages, and can't decline it without a reason",
  { tag },
  async ({ page, request }) => {
    const { id } = await addLead(request);
    const stage = page.getByRole("combobox", { name: "New stage" });
    const move = page.getByRole("button", { name: "Move" });
    const history = page.getByRole("list", { name: "History" }).getByRole("listitem");

    await page.goto(`/leads/${id}`);
    await stage.selectOption({ label: "Contacted" });
    await move.click();
    await expect(history.first()).toContainText("Moved from New to Contacted");

    await stage.selectOption({ label: "Declined" });
    await move.click();
    const reason = page.getByRole("textbox", { name: "Reason" });
    await expect(reason).toBeFocused(); // the browser asks for it
    await expect(history).toHaveCount(1);
    await reason.fill("Too expensive");
    await move.click();
    await expect(history).toHaveCount(2);
    await expect(history.first()).toContainText("Moved from Contacted to Declined");
    await expect(history.first()).toContainText("Too expensive");

    const refused = await request.post(`/api/v1/leads/${id}/stage`, { data: { stage: "won" } });
    expect(refused.status()).toBe(409);
  },
);

test("someone who isn't staff can't open the dashboard", { tag }, async ({ page }) => {
  // Locally everyone is staff, so answer as the gateway does for anyone else.
  await page.route("**/api/v1/**", (route) =>
    route.fulfill({ status: 403, json: { error: "only staff can use this" } }),
  );
  await page.goto("/leads");
  await expect(page.getByRole("heading", { name: "Staff only" })).toBeVisible();
  await expect(page.getByRole("table")).toBeHidden();
});

test("nobody can make a change as someone else", { tag }, async ({ request }) => {
  const { id } = await addLead(request);
  await request.post(`/api/v1/leads/${id}/owner`, {
    data: { owner: "kim@example.com" },
    headers: { "X-Staff-Email": "boss@example.com" },
  });
  const me = ((await (await request.get("/api/v1/me")).json()) as { email: string }).email;
  const res = await request.get(`/api/v1/leads/${id}/history`);
  expect(await res.json()).toMatchObject({ changes: [{ to: "kim@example.com", actor: me }] });
});
