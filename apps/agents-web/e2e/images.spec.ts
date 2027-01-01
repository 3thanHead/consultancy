import { expect, test } from "@playwright/test";

// These check the flow, not the model: locally they run on the real ComfyUI
// (it must be running with its models: the comfyui skill), and in CI, which
// has no GPU, on the fake of its API that playwright.config.ts starts.
// Pictures go to the local media folder (AGENTS_STORAGE=local).
const tag = "@ticket-332";

test(
  "staff make a picture from a prompt with the image agent and see it, marked AI-generated",
  { tag },
  async ({ page }) => {
    // Locally the first picture loads the model, which takes longer.
    test.slow();
    await page.goto("/");
    await page.getByRole("link", { name: /^images/ }).click();
    await expect(page.getByRole("heading", { name: "images" })).toBeVisible();
    const form = page.getByRole("form", { name: "Input" });

    await test.step("write a prompt, pick the use and a size", async () => {
      await form
        .getByRole("textbox", { name: "Prompt" })
        .fill(`A tidy bakery at dawn, flat illustration, no text ${Date.now()}`);
      await form.getByRole("combobox", { name: "Use" }).selectOption("text-to-image");
      await form.getByText("More options").click();
      await form.getByRole("spinbutton", { name: "Width" }).fill("320");
      await form.getByRole("spinbutton", { name: "Height" }).fill("256");
      await form.getByRole("spinbutton", { name: "Seed" }).fill("11");
      await form.getByRole("button", { name: "Run" }).click();
    });

    await test.step("the picture shows, AI-generated and waiting for review", async () => {
      const thread = page.getByRole("list", { name: "Conversation" });
      const pictures = thread.getByRole("list", { name: "Pictures" });
      const img = pictures.getByRole("img", { name: "AI-generated picture 1" });
      // On the real ComfyUI a picture takes about 30 seconds, more with the
      // model loading.
      await expect(img).toBeVisible({ timeout: 90_000 });
      await expect(pictures).toContainText("AI-generated, waiting for review with its post");
      await expect(
        thread
          .getByRole("paragraph")
          .filter({ hasText: /Made a 320×256 picture with text-to-image \(seed 11\)/ }),
      ).toBeVisible();
      // The browser loaded the stored file, not a broken image.
      await expect.poll(() => img.evaluate((el: HTMLImageElement) => el.naturalWidth)).toBe(320);
    });
  },
);

test(
  "the image agent refuses a use that doesn't exist, and a stored picture is served by its key",
  { tag },
  async ({ request }) => {
    test.slow();
    await test.step("an unknown use is refused before anything runs", async () => {
      const res = await request.post("/api/v1/agents/images/runs", {
        data: { prompt: "a red door", use: "skit-builder" },
      });
      expect(res.status()).toBe(400);
      expect((await res.json()).error).toContain('use "skit-builder" doesn\'t exist');
    });

    const key = await test.step("a run returns where its picture is kept", async () => {
      const res = await request.post("/api/v1/agents/images/runs", {
        data: { prompt: `a red door ${Date.now()}`, width: 256, height: 256 },
      });
      expect(res.ok()).toBe(true);
      const { output } = await res.json();
      expect(output.images).toHaveLength(1);
      expect(output.images[0]).toMatchObject({ ai_generated: true, review: "pending" });
      return output.images[0].key as string;
    });

    await test.step("the picture is served as a PNG", async () => {
      const res = await request.get(`/api/v1/agents/files/${key}`);
      expect(res.status()).toBe(200);
      expect(res.headers()["content-type"]).toBe("image/png");
      expect(res.headers()["x-content-type-options"]).toBe("nosniff");
    });

    await test.step("a key with nothing there is not found", async () => {
      const res = await request.get("/api/v1/agents/files/images/missing.png");
      expect(res.status()).toBe(404);
    });
  },
);
