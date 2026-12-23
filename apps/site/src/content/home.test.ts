import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { home } from "./home";

// docs/services.md is what we sell; the leads agent tags leads with its `##`
// headings. The home page lists the same services, in the same order.
const servicesDoc = readFileSync(resolve(__dirname, "../../../../docs/services.md"), "utf8");

test("the services section matches docs/services.md", () => {
  const headings = [...servicesDoc.matchAll(/^## (.+)$/gm)]
    .map((m) => m[1]!.trim())
    .filter((h) => h !== "Who we work with");
  expect(home.services.items.map((s) => s.title)).toEqual(headings);
});

test("the illustrative mockup uses no real record or company", () => {
  expect(home.mockup.record).toMatch(/^VND-0+$/);
  expect(home.mockup.caption).toMatch(/^Illustrative/);
});
