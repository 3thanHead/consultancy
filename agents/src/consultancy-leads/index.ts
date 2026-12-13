// The consultancy-leads agent: finds companies that fit what we sell.
import { parseArgs } from "node:util";
import { gemini } from "../shared/gemini.ts";
import { httpReader } from "../shared/website.ts";
import { fakeAssess, modelAssess } from "./assess.ts";
import { readCompanies, sampleCompanies, sampleReader } from "./companies.ts";
import { findLeads } from "./graph.ts";
import { leadService } from "./leads.ts";

const usage = `usage: consultancy-leads [--companies FILE] [--limit N] [--min-fit N] [--save]
  --companies FILE  JSON list of {"name", "domain"}; without it, uses made-up sample companies
  --limit N         look at no more than N companies (default 20)
  --min-fit N       the lowest fit, 0 to 100, that counts as a good fit (default 60)
  --save            add good fits to the lead service at LEAD_URL`;

export async function run(args: string[], env = process.env, print = console.log): Promise<void> {
  const { values } = parseArgs({
    args,
    options: {
      companies: { type: "string" },
      limit: { type: "string", default: "20" },
      "min-fit": { type: "string", default: "60" },
      save: { type: "boolean", default: false },
      help: { type: "boolean", default: false },
    },
  });
  if (values.help) return print(usage);
  const limit = wholeNumber("--limit", values.limit, 1, 500);
  const minFit = wholeNumber("--min-fit", values["min-fit"], 0, 100);

  const mode = env.AGENT_MODEL || "fake";
  if (mode !== "fake" && mode !== "gemini") throw new Error("AGENT_MODEL must be fake or gemini");
  if (mode === "fake" && values.companies && values.save) {
    throw new Error(
      "the fake model can't judge real companies: set AGENT_MODEL=gemini to save them",
    );
  }
  const real = mode === "gemini" ? gemini(env) : undefined;
  const model = real?.model ?? "fake model";

  const companies = values.companies ? await readCompanies(values.companies) : sampleCompanies;
  const { results, waiting, stopped } = await findLeads(companies.slice(0, limit), {
    reader: values.companies ? httpReader() : sampleReader,
    assess: real ? modelAssess(real.ask) : fakeAssess,
    model,
    minFit,
    leads: values.save ? leadService(env.LEAD_URL || "http://localhost:8082") : undefined,
  });

  print(`consultancy-leads, ${model}, ${values.companies ?? "sample companies"}`);
  for (const { company, outcome, detail, assessment } of results) {
    print(`\n${outcome}: ${company.name} (${company.domain}), ${detail}`);
    if (outcome !== "good fit" || !assessment) continue;
    print(`  problem: ${assessment.problem}\n  offer: ${assessment.firstProject}`);
    for (const quote of assessment.evidence) print(`  evidence: "${quote}"`);
  }
  const good = results.filter((result) => result.outcome === "good fit").length;
  print(`\n${good} good fits from ${results.length} companies${values.save ? "" : " (not saved)"}`);
  if (stopped) throw new Error(`stopped with ${waiting.length} companies left: ${stopped}`);
}

function wholeNumber(name: string, value: string, min: number, max: number): number {
  const n = Number(value);
  if (value.trim() === "" || !Number.isInteger(n) || n < min || n > max) {
    throw new Error(`${name} must be a whole number from ${min} to ${max}`);
  }
  return n;
}
