// Reads a few public pages of a company's website as plain text, the way its
// robots.txt allows. Emails and phone numbers are removed.
import { lookup } from "node:dns/promises";
import { BlockList, isIPv4 } from "node:net";
import { setTimeout as sleep } from "node:timers/promises";
import { Parser } from "htmlparser2";
import robotsParser from "robots-parser";

export interface Page {
  url: string;
  text: string;
}

export interface WebsiteReader {
  read(domain: string): Promise<Page[]>;
}

const userAgent = "consultancy-leads-agent";
const maxBytes = 1_000_000;
const maxText = 12_000; // characters per page, which also keeps Gemini requests small
const maxRedirects = 5;
// Pages likely to show how the company takes work. Team and contact pages are
// left out: they're mostly about people.
const usefulLink = /quote|estimate|order|catalog|career|job|hiring|service|how-it-works/i;

export interface Options {
  fetch?: typeof fetch;
  resolve?: (host: string) => Promise<string[]>;
  pause?: () => Promise<unknown>;
  maxPages?: number;
}

export function httpReader(options: Options = {}): WebsiteReader {
  const {
    fetch: get = fetch,
    resolve = async (host) => (await lookup(host, { all: true })).map((a) => a.address),
    pause = () => sleep(1000),
    maxPages = 3,
  } = options;

  // Follows redirects itself, so that each hop stays on the company's site.
  async function request(start: string, domain: string, allowed: (url: string) => boolean) {
    let url = start;
    for (let hop = 0; hop <= maxRedirects; hop++) {
      const { protocol, hostname, port } = new URL(url);
      if (protocol !== "https:" || port || !sameSite(hostname, domain)) {
        throw new Error("redirects to another site");
      }
      const addresses = await resolve(hostname);
      if (!addresses.length || !addresses.every(isPublic)) throw new Error("not a public website");
      if (!allowed(url)) throw new Error("robots.txt doesn't allow it");
      const res = await get(url, {
        redirect: "manual",
        headers: { "User-Agent": userAgent, Accept: "text/html,text/plain" },
        signal: AbortSignal.timeout(10_000),
      });
      const location = res.headers.get("location");
      if (res.status < 300 || res.status > 399 || !location) return { res, url };
      await res.body?.cancel();
      url = new URL(location, url).href;
    }
    throw new Error("too many redirects");
  }

  async function robots(domain: string): Promise<(url: string) => boolean> {
    const { res, url } = await request(`https://${domain}/robots.txt`, domain, () => true);
    // No robots.txt means no rules; a server error means we can't know them.
    if (res.status >= 500) throw new Error("robots.txt can't be read");
    const rules = robotsParser(url, res.ok ? await body(res) : "");
    const origin = new URL(url).origin;
    return (page) => {
      const { pathname, search } = new URL(page);
      return rules.isAllowed(origin + pathname + search, userAgent) !== false;
    };
  }

  return {
    async read(domain) {
      const allowed = await robots(domain);
      const queue = [`https://${domain}/`];
      const seen = new Set<string>();
      const pages: Page[] = [];
      while (queue.length && seen.size < maxPages) {
        const next = queue.shift()!;
        if (seen.has(next)) continue;
        seen.add(next);
        await pause();
        try {
          const { res, url } = await request(next, domain, allowed);
          if (!res.ok) throw new Error(`answered ${res.status}`);
          if (!/^text\/html\b/i.test(res.headers.get("content-type") ?? "")) {
            throw new Error("isn't a web page");
          }
          const { text, links } = parse(await body(res), url);
          seen.add(url);
          pages.push({ url, text: redact(text).slice(0, maxText) });
          queue.push(...links.filter((link) => sameSite(new URL(link).hostname, domain)));
        } catch (err) {
          if (pages.length === 0) throw err; // without the home page there's nothing to go on
        }
      }
      return pages;
    },
  };
}

/** Removes emails and phone numbers. Names can't be found reliably, so they stay. */
export function redact(text: string): string {
  return text
    .replace(/[\w.+-]+@[\w-]+(?:\.[\w-]+)+/g, "[email]")
    .replace(/\+?\(?\d[\d \t().\-‐-―/]{6,}\d/g, (match) => {
      const digits = match.replace(/\D/g, "").length;
      return digits >= 9 && digits <= 15 ? "[phone]" : match;
    });
}

const skipped = new Set(["script", "style", "noscript", "svg", "template", "iframe"]);
const inline = new Set(["a", "abbr", "b", "em", "i", "small", "span", "strong", "sub", "sup", "u"]);

/** The page's visible text, one block per line, and its useful links. */
export function parse(html: string, base: string): { text: string; links: string[] } {
  let text = "";
  let hidden = 0;
  const links = new Set<string>();
  const parser = new Parser({
    onopentag(name, attributes) {
      if (skipped.has(name)) hidden++;
      if (!inline.has(name)) text += "\n";
      if (name === "a" && attributes.href && usefulLink.test(attributes.href)) {
        const url = URL.parse(attributes.href, base);
        if (url?.protocol === "https:") {
          url.hash = "";
          links.add(url.href);
        }
      }
    },
    ontext(part) {
      if (!hidden) text += part;
    },
    onclosetag(name) {
      if (skipped.has(name)) hidden--;
      if (!inline.has(name)) text += "\n";
    },
  });
  parser.end(html);
  const lines = text.split("\n").map((line) => line.replace(/\s+/g, " ").trim());
  return { text: lines.filter(Boolean).join("\n"), links: [...links] };
}

async function body(res: Response): Promise<string> {
  const chunks: Uint8Array[] = [];
  let size = 0;
  for await (const chunk of res.body ?? []) {
    chunks.push(chunk);
    size += chunk.length;
    if (size >= maxBytes) break; // leaving the loop cancels the download
  }
  return Buffer.concat(chunks).subarray(0, maxBytes).toString("utf8");
}

function sameSite(host: string, domain: string): boolean {
  const bare = (name: string) => name.toLowerCase().replace(/^www\./, "");
  return bare(host) === bare(domain);
}

const privateV4 = new BlockList();
for (const [net, prefix] of [
  ["0.0.0.0", 8],
  ["10.0.0.0", 8],
  ["100.64.0.0", 10],
  ["127.0.0.0", 8],
  ["169.254.0.0", 16],
  ["172.16.0.0", 12],
  ["192.0.0.0", 24],
  ["192.168.0.0", 16],
  ["198.18.0.0", 15],
  ["224.0.0.0", 3],
] as const) {
  privateV4.addSubnet(net, prefix, "ipv4");
}
const publicV6 = new BlockList();
publicV6.addSubnet("2000::", 3, "ipv6");

/** Keeps the agent off this machine's own network and the cloud's metadata server. */
export function isPublic(address: string): boolean {
  return isIPv4(address) ? !privateV4.check(address, "ipv4") : publicV6.check(address, "ipv6");
}
