// @vitest-environment node
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { home } from "@/content/home";
import { pages } from "@/content/pages";
import { services } from "@/content/services";
import { renderSite } from "./entry-server";
import { pageURL } from "./seo";

const template = readFileSync(resolve(process.cwd(), "index.html"), "utf8");
const fileOf = (path: string) => (path === "/" ? "index.html" : `${path.slice(1)}.html`);
const encode = (text: string) => text.replaceAll("&", "&amp;");

const production = await renderSite(template, true);
const dev = await renderSite(template, false);

test.each(pages)("$path is ready-made HTML with its own head", (page) => {
  const html = production[fileOf(page.path)]!;
  expect(html.match(/<title>/g)).toHaveLength(1);
  expect(html).toContain(`<title>${encode(page.title)}</title>`);
  expect(html).toContain(`<meta name="description" content="${encode(page.description)}" />`);
  expect(html).toContain(`<link rel="canonical" href="${pageURL(page.path)}" />`);
  expect(html).toMatch(/<h1[ >]/);
  expect(html).toContain('href="/services"');
});

test("only an indexable build may be listed by search engines", () => {
  for (const page of pages) {
    expect(production[fileOf(page.path)]).not.toContain("noindex");
    expect(dev[fileOf(page.path)]).toContain('<meta name="robots" content="noindex" />');
  }
  expect(production["404.html"]).toContain("noindex");
  expect(production["404.html"]).toContain("Page not found");
});

test("the sitemap lists every page at its public address", () => {
  const listed = [...production["sitemap.xml"]!.matchAll(/<loc>(.*?)<\/loc>/g)].map((m) => m[1]);
  expect(listed).toEqual(pages.map((page) => `https://linkandsignal.com${page.path}`));
});

test("robots.txt lets every crawler in and names the sitemap", () => {
  const robots = readFileSync(resolve(process.cwd(), "public/robots.txt"), "utf8");
  expect(robots).toMatch(/^User-agent: \*\nAllow: \/$/m);
  expect(robots).not.toContain("Disallow");
  expect(robots).toContain(`Sitemap: ${pageURL("/sitemap.xml")}`);
});

test("the home page's business data repeats the page and docs/services.md, and invents nothing", () => {
  const html = production["index.html"]!;
  const json = html.match(/<script type="application\/ld\+json">(.*?)<\/script>/)?.[1];
  const data = JSON.parse(json ?? "");
  expect(data).toMatchObject({
    name: "Link & Signal",
    url: "https://linkandsignal.com/",
    description: home.hero.lead,
  });
  const logo = new URL(data.logo).pathname;
  expect(() => readFileSync(resolve(process.cwd(), `public${logo}`))).not.toThrow();

  type Offer = { itemOffered: { name: string } };
  const offered = data.hasOfferCatalog.itemListElement.map((o: Offer) => o.itemOffered.name);
  const doc = readFileSync(resolve(process.cwd(), "../../docs/services.md"), "utf8");
  const headings = [...doc.matchAll(/^## (.+)$/gm)].map((m) => m[1]);
  expect(offered).toEqual(headings.filter((h) => h !== "Who we work with"));
  for (const service of services) expect(html).toContain(service.summary);

  expect(json).not.toMatch(/review|rating|address|price|telephone/i);
  for (const page of pages.slice(1)) {
    expect(production[fileOf(page.path)]).not.toContain("ld+json");
  }
});

test("the form can't be sent before the page runs, and says what to do without JavaScript", () => {
  const html = production["consultation.html"]!;
  expect(html).toMatch(/<button[^>]*type="submit"[^>]*disabled/);
  expect(html).toContain("This form needs JavaScript.");
});

test("a template without the places to fill fails the build", async () => {
  await expect(renderSite("<html></html>", true)).rejects.toThrow("index.html needs");
});
