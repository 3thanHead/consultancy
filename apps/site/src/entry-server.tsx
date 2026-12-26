// Renders the site to HTML at build time, for prerender.ts. Never sent to the
// browser.

import { StrictMode } from "react";
import { renderToString } from "react-dom/server";
import { createStaticHandler, createStaticRouter, StaticRouterProvider } from "react-router";
import { pages } from "./content/pages";
import { routes } from "./routes";
import { headTags, notFoundTags, SITE_URL, sitemap } from "./seo";

async function renderPath(path: string): Promise<string> {
  const { query, dataRoutes } = createStaticHandler(routes);
  const context = await query(new Request(new URL(path, SITE_URL)));
  if (context instanceof Response) throw new Error(`${path} redirects; it can't be a page`);
  return renderToString(
    <StrictMode>
      <StaticRouterProvider
        router={createStaticRouter(dataRoutes, context)}
        context={context}
        hydrate={false}
      />
    </StrictMode>,
  );
}

// Every file to add to the build, by name. template is the built index.html.
export async function renderSite(template: string, indexable: boolean) {
  const fill = (head: string, body: string) => {
    const html = template
      .replace(/<title>.*<\/title>/, () => head)
      .replace('<div id="root"></div>', () => `<div id="root">${body}</div>`);
    if (!html.includes(head) || !html.includes(body)) {
      throw new Error('index.html needs a <title> and an empty <div id="root"></div>');
    }
    return html;
  };

  const files: Record<string, string> = { "sitemap.xml": sitemap(pages) };
  for (const page of pages) {
    const name = page.path === "/" ? "index.html" : `${page.path.slice(1)}.html`;
    files[name] = fill(headTags(page, indexable), await renderPath(page.path));
  }
  files["404.html"] = fill(notFoundTags(), await renderPath("/404"));
  return files;
}
