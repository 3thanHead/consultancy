import type { Schema } from "@/api/client";
import { emptyValues, fieldKind, isChat, label, toInput } from "@/schema";

// leads is the leads agent's input, as the agents service describes it.
const leads: Schema = {
  type: "object",
  properties: {
    criteria: { type: "string", maxLength: 2000 },
    location: { type: "string", maxLength: 200 },
    industries: { type: "array", items: { type: "string" } },
    services: { type: "array", items: { type: "string", enum: ["Apps", "Portals"] } },
    max_leads: { type: "integer", minimum: 1, maximum: 10 },
    companies: {
      type: "array",
      items: {
        type: "object",
        properties: { name: { type: "string" }, website: { type: "string" } },
      },
    },
    dry_run: { type: "boolean" },
    thinking: { type: "string", enum: ["off", "low"] },
    extra: { type: "object" },
  },
};

test("an agent that takes a message gets a chat", () => {
  expect(isChat({ properties: { message: { type: "string" } } })).toBe(true);
  expect(isChat(leads)).toBe(false);
});

test("labels are words", () => {
  expect(label("max_leads")).toBe("Max leads");
  expect(label("dry_run")).toBe("Dry run");
});

test("each field gets the control its schema calls for", () => {
  const kinds = Object.fromEntries(
    Object.entries(leads.properties!).map(([k, s]) => [k, fieldKind(s)]),
  );
  expect(kinds).toEqual({
    criteria: "longtext",
    location: "text",
    industries: "list",
    services: "choices",
    max_leads: "number",
    companies: "rows",
    dry_run: "checkbox",
    thinking: "select",
    extra: "json",
  });
});

test("empty fields are left out, so the agent uses its defaults", () => {
  expect(toInput(leads, emptyValues(leads))).toEqual({});
});

test("values become the agent's input", () => {
  const input = toInput(leads, {
    ...emptyValues(leads),
    criteria: "  Plumbers who book by phone ",
    industries: "plumbing, , hvac ",
    services: ["Portals"],
    max_leads: "3",
    companies: [
      { name: "Acme", website: " https://acme.test " },
      { name: "", website: "" },
    ],
    dry_run: true,
    thinking: "low",
    extra: '{"a":1}',
  });
  expect(input).toEqual({
    criteria: "Plumbers who book by phone",
    industries: ["plumbing", "hvac"],
    services: ["Portals"],
    max_leads: 3,
    companies: [{ name: "Acme", website: "https://acme.test" }],
    dry_run: true,
    thinking: "low",
    extra: { a: 1 },
  });
});

test("a value that can't be read names its field", () => {
  expect(() => toInput(leads, { max_leads: "2.5" })).toThrow("Max leads must be a whole number.");
  expect(() => toInput(leads, { extra: "{" })).toThrow("Extra must be JSON.");
});
