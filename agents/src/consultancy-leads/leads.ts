// Talks to the lead service.
import { z } from "zod";
import type { Assessment } from "./assess.ts";
import type { Company } from "./companies.ts";

export interface Leads {
  isKnown(domain: string): Promise<boolean>;
  add(company: Company, notes: string): Promise<void>;
}

const page = z.object({
  leads: z.array(z.object({ company: z.object({ domain: z.string().optional() }).optional() })),
});

export function leadService(baseUrl: string, send: typeof fetch = fetch): Leads {
  async function call(path: string, init?: RequestInit): Promise<Response> {
    let res: Response;
    try {
      res = await send(new URL(path, baseUrl), { ...init, signal: AbortSignal.timeout(10_000) });
    } catch (err) {
      throw new Error(`can't reach the lead service at ${baseUrl}`, { cause: err });
    }
    if (!res.ok) throw new Error(`the lead service answered ${res.status}`);
    return res;
  }
  return {
    async isKnown(domain) {
      const res = await call(`/v1/leads?limit=200&q=${encodeURIComponent(domain)}`);
      return page.parse(await res.json()).leads.some((lead) => lead.company?.domain === domain);
    },
    async add(company, notes) {
      await call("/v1/leads", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ source: "research_agent", company, notes }),
      });
    },
  };
}

/** What staff read on the lead dashboard. */
export function leadNotes(found: Assessment, model: string, pages: string[]): string {
  return [
    `AI-drafted by consultancy-leads (${model}). Check it before using it.`,
    `Fit: ${found.fit}/100`,
    `Business: ${found.business}`,
    `Likely problem: ${found.problem}`,
    `First project to offer: ${found.firstProject}`,
    `Evidence:\n${found.evidence.map((quote) => `- "${quote}"`).join("\n")}`,
    `Pages read: ${pages.join(", ")}`,
  ]
    .join("\n")
    .slice(0, 10_000);
}
