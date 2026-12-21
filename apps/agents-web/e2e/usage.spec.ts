import { expect, test } from "@playwright/test";

// These run against the local stack with the fake model (AGENTS_MODEL=fake,
// the default), which reports about four characters a token.
const tag = "@ticket-571";

// tokensIn reads the session's total, such as "1,234 tokens this session".
function tokensIn(text: string | null): number {
  const n = /([\d,]+) tokens? this session/.exec(text ?? "")?.[1];
  if (!n) throw new Error(`no token count in ${JSON.stringify(text)}`);
  return Number(n.replaceAll(",", ""));
}

test(
  "staff see the tokens a chat session used and what they'd cost on gpt-6-luna",
  { tag },
  async ({ page }) => {
    await page.goto("/hello");
    const usage = page.getByRole("status", { name: "Session usage" });
    const thread = page.getByRole("list", { name: "Conversation" });
    const send = async (text: string) => {
      const box = page.getByRole("textbox", { name: "Message" });
      await box.fill(text);
      await box.press("Enter");
      await expect(thread.getByText(`You said: "${text}"`)).toBeVisible();
    };

    await test.step("a new session has used nothing", async () => {
      await expect(usage).toHaveText("No tokens used yet this session");
    });

    let first = 0;
    await test.step("after a message, the session shows its tokens and cost", async () => {
      await send(`Hi, I am Ada ${Date.now()}`);
      await expect(usage).toContainText("tokens this session");
      await expect(usage).toContainText("1 model call on fake");
      await expect(usage).toContainText(/About \$[\d.]+ on gpt-6-luna/);
      first = tokensIn(await usage.textContent());
      expect(first).toBeGreaterThan(0);
      await expect(
        thread.getByText(`This run used ${first.toLocaleString("en-US")} tokens`),
      ).toBeVisible();
    });

    await test.step("a second message adds to the session's total", async () => {
      await send("And again");
      await expect(usage).toContainText("2 model calls on fake");
      expect(tokensIn(await usage.textContent())).toBeGreaterThan(first);
      await expect(thread.getByText(/^This run used [\d,]+ tokens$/)).toHaveCount(2);
    });

    await test.step("a new thread starts a new count", async () => {
      await page.getByRole("button", { name: "New thread" }).click();
      await expect(usage).toHaveText("No tokens used yet this session");
      await send("Fresh start");
      await expect(usage).toContainText("1 model call on fake");
    });
  },
);

test("a run with a malformed session id is refused", { tag }, async ({ request }) => {
  const res = await request.post("/api/v1/agents/hello/runs?stream=events&session=bad", {
    data: { message: "hi" },
  });
  expect(res.status()).toBe(400);
  expect((await res.json()).error).toContain("session must be");
});
