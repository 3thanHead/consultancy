// What search engines and AI crawlers read besides the page itself: the head
// tags, the sitemap and the business's structured data. All of it repeats what
// the pages say (src/content), so nothing here can claim more than they do.

import { BRAND_NAME } from "@/brand/assets";
import { home } from "@/content/home";
import { notFoundTitle, type Page } from "@/content/pages";
import { services } from "@/content/services";

export const SITE_URL = "https://linkandsignal.com";

export const pageURL = (path: string) => new URL(path, SITE_URL).href;

const escape = (text: string) =>
  text
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");

// schema.org data for the business. No reviews, ratings, prices or address:
// we have none to show.
export const businessData = () => ({
  "@context": "https://schema.org",
  "@type": "Organization",
  name: BRAND_NAME,
  url: pageURL("/"),
  logo: pageURL("/apple-touch-icon.png"),
  description: home.hero.lead,
  hasOfferCatalog: {
    "@type": "OfferCatalog",
    name: home.services.title,
    itemListElement: services.map((service) => ({
      "@type": "Offer",
      itemOffered: {
        "@type": "Service",
        name: service.title,
        description: service.summary,
        url: pageURL(`/services#${service.id}`),
      },
    })),
  },
});

const noindex = '<meta name="robots" content="noindex" />';

export function headTags(page: Page, indexable: boolean): string {
  const tags = [
    `<title>${escape(page.title)}</title>`,
    `<meta name="description" content="${escape(page.description)}" />`,
    `<link rel="canonical" href="${pageURL(page.path)}" />`,
  ];
  if (!indexable) tags.push(noindex);
  if (page.path === "/") {
    // "<" is escaped so no text can close the script tag.
    const json = JSON.stringify(businessData()).replaceAll("<", "\\u003c");
    tags.push(`<script type="application/ld+json">${json}</script>`);
  }
  return tags.join("\n    ");
}

export const notFoundTags = () => `<title>${escape(notFoundTitle)}</title>\n    ${noindex}`;

export const sitemap = (pages: Page[]) =>
  [
    '<?xml version="1.0" encoding="UTF-8"?>',
    '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">',
    ...pages.map((page) => `  <url><loc>${escape(pageURL(page.path))}</loc></url>`),
    "</urlset>",
    "",
  ].join("\n");
