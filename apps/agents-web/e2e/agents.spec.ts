import { expect, test, type Page } from "@playwright/test";

// These run against the local stack with the fake model (AGENTS_MODEL=fake,
// the default), which answers without a key or network.
const tag = "@ticket-557";

const thread = (page: Page) => page.getByRole("list", { name: "Conversation" });

test("staff see the agents the agents service offers", { tag }, async ({ page }) => {
  await page.goto("/");
  const agents = page.getByRole("navigation", { name: "Agents" });
  await expect(agents.getByRole("link", { name: /^hello/ })).toBeVisible();
  await expect(agents.getByRole("link", { name: /^leads/ })).toBeVisible();
});

test("staff chat with the hello agent and see its reply", { tag }, async ({ page }) => {
  const message = `Hi, I am Ada ${Date.now()}`;
  await page.goto("/");
  await page.getByRole("link", { name: /^hello/ }).click();
  await expect(page.getByRole("heading", { name: "hello" })).toBeVisible();

  await test.step("send a message", async () => {
    const box = page.getByRole("textbox", { name: "Message" });
    await box.fill(message);
    await box.press("Enter");
    await expect(box).toHaveValue("");
  });
  await test.step("the reply arrives in the thread", async () => {
    await expect(thread(page).getByText(message, { exact: true })).toBeVisible();
    await expect(
      thread(page).getByText(`Hello from the fake model. You said: "${message}"`),
    ).toBeVisible();
  });
  await test.step("a second message is a second turn", async () => {
    await page.getByRole("textbox", { name: "Message" }).fill("And again");
    await page.getByRole("button", { name: "Send" }).click();
    await expect(thread(page).getByText(/You said: "And again"/)).toBeVisible();
    await expect(thread(page).getByRole("listitem").filter({ hasText: "You" })).toHaveCount(2);
  });
});

test(
  "staff run the leads agent from its form, as a dry run, and see a short result",
  { tag: [tag, "@ticket-564"] },
  async ({ page }) => {
    await page.goto("/leads");
    const form = page.getByRole("form", { name: "Input" });

    await test.step("the form shows criteria, location and max leads", async () => {
      await expect(form.getByRole("textbox", { name: "Criteria" })).toBeVisible();
      await expect(form.getByRole("textbox", { name: "Location" })).toBeVisible();
      await expect(form.getByRole("spinbutton", { name: "Max leads" })).toBeVisible();
      await expect(form.getByRole("combobox", { name: "Thinking" })).toBeHidden();
    });
    await test.step("the other options are under More options", async () => {
      await form.getByText("More options").click();
      await expect(form.getByRole("combobox", { name: "Thinking" })).toBeVisible();
      await expect(form.getByRole("group", { name: "Services" })).toBeVisible();
      await expect(form.getByRole("group", { name: "Companies" })).toBeVisible();
    });
    await test.step("run it", async () => {
      await form.getByRole("textbox", { name: "Criteria" }).fill("Plumbers who book by phone");
      await form.getByRole("spinbutton", { name: "Max leads" }).fill("1");
      await form.getByRole("checkbox", { name: "Dry run" }).check();
      await form.getByRole("button", { name: "Run" }).click();
    });
    await test.step("a short result shows in the thread", async () => {
      await expect(thread(page).getByText("criteria: Plumbers who book by phone")).toBeVisible();
      await expect(thread(page).getByText(/^The fake model doesn't use tools/)).toBeVisible();
      await expect(thread(page).getByText("No leads saved.")).toBeVisible();
      await expect(thread(page).getByText('"passed_over"')).toBeHidden();
    });
    await test.step("the whole output is under Details", async () => {
      await thread(page).getByText("Details").click();
      await expect(thread(page).getByText(/"passed_over"/)).toBeVisible();
    });
  },
);

test("switching agent starts a new thread", { tag }, async ({ page }) => {
  await page.goto("/hello");
  await page.getByRole("textbox", { name: "Message" }).fill("Remember me");
  await page.getByRole("button", { name: "Send" }).click();
  await expect(thread(page).getByText(/You said: "Remember me"/)).toBeVisible();

  await page.getByRole("link", { name: /^leads/ }).click();
  await expect(page.getByRole("heading", { name: "leads" })).toBeVisible();
  await page.getByRole("link", { name: /^hello/ }).click();
  await expect(page.getByRole("textbox", { name: "Message" })).toBeVisible();
  await expect(thread(page)).toHaveCount(0);
});

test("the agents API describes each agent's input, for staff", { tag }, async ({ request }) => {
  const res = await request.get("/api/v1/agents");
  expect(res.ok()).toBe(true);
  const { agents } = (await res.json()) as {
    agents: { name: string; input: { required?: string[]; properties: object } }[];
  };
  const hello = agents.find((a) => a.name === "hello");
  expect(hello?.input.required).toEqual(["message"]);
  expect(Object.keys(agents.find((a) => a.name === "leads")?.input.properties ?? {})).toContain(
    "dry_run",
  );
});

test("an agent run streams its events through the gateway", { tag }, async ({ request }) => {
  const res = await request.post("/api/v1/agents/hello/runs?stream=events", {
    data: { message: "hi" },
  });
  expect(res.ok()).toBe(true);
  expect(res.headers()["content-type"]).toBe("application/x-ndjson");
  const events = (await res.text())
    .trim()
    .split("\n")
    .map((line) => JSON.parse(line) as { type: string });
  expect(events.at(-1)?.type).toBe("output");

  const refused = await request.post("/api/v1/agents/hello/runs?stream=events", {
    data: { message: "" },
  });
  expect(refused.status()).toBe(400);
});
