// Every public page: its address, and the title and description that search
// engines and browser tabs show. The build makes each one's HTML and the
// sitemap from this list (prerender.ts).

import { BRAND_NAME } from "@/brand/assets";
import { consultationPage } from "./consultation";
import { home } from "./home";
import { servicesPage } from "./services";

export type Page = { path: string; title: string; description: string };

export const pages: Page[] = [
  {
    path: "/",
    title: `${BRAND_NAME} | AI workflow automation for small businesses`,
    description: `${home.hero.lead} ${home.hero.note}`,
  },
  {
    path: "/services",
    title: `Business apps, portals and automation | ${BRAND_NAME}`,
    description: servicesPage.lead,
  },
  {
    path: "/consultation",
    title: `${consultationPage.title} | ${BRAND_NAME}`,
    description: consultationPage.lead,
  },
];

export const notFoundTitle = `Page not found | ${BRAND_NAME}`;
