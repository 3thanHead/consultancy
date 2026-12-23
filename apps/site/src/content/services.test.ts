import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { services, servicesPage } from "./services";

// docs/services.md is what we sell; the leads agent tags leads with its `##`
// headings. The site lists the same services, in the same order.
const servicesDoc = readFileSync(resolve(__dirname, "../../../../docs/services.md"), "utf8");

test("the services match docs/services.md", () => {
  const headings = [...servicesDoc.matchAll(/^## (.+)$/gm)]
    .map((m) => m[1]!.trim())
    .filter((h) => h !== "Who we work with");
  expect(services.map((s) => s.title)).toEqual(headings);
});

test("each service's anchor is its title, in lower case with dashes", () => {
  for (const s of services) {
    expect(s.id).toBe(s.title.toLowerCase().replace(/[^a-z0-9]+/g, "-"));
  }
});

test("each service says who needs it and what an engagement looks like", () => {
  for (const s of services) {
    expect(s.summary, s.title).not.toBe("");
    expect(s.description, s.title).not.toBe("");
    expect(s.signs.length, s.title).toBeGreaterThan(0);
    expect(s.engagement, s.title).not.toBe("");
  }
});

// Prices, timelines and plan terms wait for pricing (#20) and the legal
// review (#437), so the page promises none.
test("the services page names no price, timeline or plan allowance", () => {
  const text = JSON.stringify([services, servicesPage]);
  expect(text).not.toMatch(/[$€£]|\d+\s*(day|week|month|hour)s?\b|allowance|tier|deposit/i);
});
