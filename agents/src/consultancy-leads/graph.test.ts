import { expect, test } from "vitest";
import { DailyLimitError } from "../shared/budget.ts";
import { checkedEvidence, fakeAssess, modelAssess, type Assess } from "./assess.ts";
import { sampleCompanies, sampleReader } from "./companies.ts";
import { findLeads, type Tools } from "./graph.ts";
import { leadService, type Leads } from "./leads.ts";

function lead(known: string[] = []) {
  const added: { domain: string; notes: string }[] = [];
  const leads: Leads = {
    isKnown: async (domain) => known.includes(domain),
    add: async (company, notes) => void added.push({ domain: company.domain, notes }),
  };
  return { added, leads };
}
const tools = (more: Partial<Tools> = {}): Tools => ({
  reader: sampleReader,
  assess: fakeAssess,
  model: "fake model",
  minFit: 60,
  ...more,
});

test("saves the good fits, with their evidence, and skips known companies", async () => {
  const { added, leads } = lead(["supply.example"]);
  const { results, stopped } = await findLeads(sampleCompanies, tools({ leads }));
  expect(stopped).toBeUndefined();
  expect(results.map((r) => r.outcome)).toEqual(["good fit", "already a lead", "not a fit"]);
  expect(added.map((a) => a.domain)).toEqual(["metalworks.example"]);
  expect(added[0]!.notes).toContain("AI-drafted");
  expect(added[0]!.notes).toContain('"For a quote, email us your drawing');
});

test("rejects a high score whose quotes aren't on the website", async () => {
  const { added, leads } = lead();
  const invented: Assess = async (company, pages) => ({
    ...(await fakeAssess(company, pages)),
    fit: 95,
    evidence: ["We still run the whole business on paper"],
  });
  const { results } = await findLeads(sampleCompanies, tools({ leads, assess: invented }));
  expect(results.every((r) => r.outcome === "not a fit")).toBe(true);
  expect(added).toEqual([]);
});

test("one company's failure doesn't end the run", async () => {
  const gone = { name: "Gone", domain: "gone.example" };
  const { results } = await findLeads([gone, sampleCompanies[0]!], tools());
  expect(results.map((r) => r.outcome)).toEqual(["skipped", "good fit"]);
});

test("stops at the daily limit and says who is left", async () => {
  let calls = 0;
  const limited: Assess = async (company, pages) => {
    if (++calls > 1) throw new DailyLimitError("limit");
    return fakeAssess(company, pages);
  };
  const { results, waiting, stopped } = await findLeads(
    sampleCompanies,
    tools({ assess: limited }),
  );
  expect(results).toHaveLength(1);
  expect(stopped).toBe("limit");
  expect(waiting.map((c) => c.domain)).toEqual(["supply.example", "software.example"]);
});

test("gets through a long list", async () => {
  const many = Array.from({ length: 200 }, () => sampleCompanies[0]!);
  const { leads } = lead();
  expect((await findLeads(many, tools({ leads }))).results).toHaveLength(200);
});

test("sends the model only the company's name and website text", async () => {
  let sent: unknown;
  const assess = modelAssess(async (schema, messages) => {
    sent = messages[1];
    return schema.parse({ fit: 1, business: "", problem: "", firstProject: "", evidence: [] });
  });
  const pages = [{ url: "https://acme.example/", text: "hello" }];
  await assess({ name: "Acme", domain: "acme.example" }, pages);
  expect(sent).toEqual(["human", JSON.stringify({ company: "Acme", website: pages })]);
});

test("matches quotes despite case, spacing and quote marks", () => {
  const pages = [{ url: "", text: "We’ll email  you\na quote" }];
  expect(checkedEvidence(["we'll EMAIL you a quote", "quote", "not there at all"], pages)).toEqual([
    "we'll EMAIL you a quote",
  ]);
});

test("talks to the lead service", async () => {
  const sent: { url: string; body?: string }[] = [];
  const service = leadService("http://lead.example", async (url, init) => {
    sent.push({ url: String(url), body: init?.body as string | undefined });
    return Response.json({
      leads: [{ contact: {} }, { company: { domain: "shop.acme.example" } }],
    });
  });
  expect(await service.isKnown("acme.example")).toBe(false);
  expect(await service.isKnown("shop.acme.example")).toBe(true);
  await service.add({ name: "Acme", domain: "acme.example" }, "notes");
  expect(sent[0]!.url).toBe("http://lead.example/v1/leads?limit=200&q=acme.example");
  expect(JSON.parse(sent[2]!.body!)).toEqual({
    source: "research_agent",
    company: { name: "Acme", domain: "acme.example" },
    notes: "notes",
  });
  const down = leadService("http://lead.example", async () => new Response("", { status: 500 }));
  await expect(down.isKnown("acme.example")).rejects.toThrow("answered 500");
});
