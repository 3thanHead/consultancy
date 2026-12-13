// The companies a run looks at: a file of real ones, or the made-up sample.
import { readFile } from "node:fs/promises";
import { z } from "zod";
import type { Page, WebsiteReader } from "../shared/website.ts";

const company = z.object({
  name: z.string().trim().min(1).max(200),
  domain: z
    .string()
    .trim()
    .toLowerCase()
    .max(200)
    .regex(
      /^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z][a-z0-9-]*[a-z0-9]$/,
      "must be like example.com",
    )
    .transform((domain) => domain.replace(/^www\./, "")),
});
export type Company = z.infer<typeof company>;

/** Reads `[{"name": "...", "domain": "..."}]`, keeping each domain once. */
export async function readCompanies(file: string): Promise<Company[]> {
  let json: unknown;
  try {
    json = JSON.parse(await readFile(file, "utf8"));
  } catch (err) {
    throw new Error(`can't read ${file} as JSON`, { cause: err });
  }
  const parsed = z.array(company).safeParse(json);
  if (!parsed.success) throw new Error(`${file}: ${z.prettifyError(parsed.error)}`);
  return [...new Map(parsed.data.map((c) => [c.domain, c])).values()];
}

// Made-up companies and websites, so a run needs no internet.
const sample: (Company & { text: string })[] = [
  {
    name: "Sample Metal Works",
    domain: "metalworks.example",
    text: "Custom metal parts for local builders.\nFor a quote, email us your drawing and we reply within three days.\nRepeat customers: download our PDF order form and fax it back.",
  },
  {
    name: "Sample Supply Co",
    domain: "supply.example",
    text: "Fasteners and fittings for the trade.\nWe are hiring an order entry clerk to type customer orders into our system.\nCall us for account pricing.",
  },
  {
    name: "Sample Software",
    domain: "software.example",
    text: "We build apps for other companies.\nSign up online and start your free trial today.",
  },
];

export const sampleCompanies: Company[] = sample.map(({ name, domain }) => ({ name, domain }));

export const sampleReader: WebsiteReader = {
  async read(domain): Promise<Page[]> {
    const found = sample.find((s) => s.domain === domain);
    if (!found) throw new Error("not in the sample");
    return [{ url: `https://${domain}/`, text: found.text }];
  },
};
