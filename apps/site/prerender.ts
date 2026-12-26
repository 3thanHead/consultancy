import { existsSync } from "node:fs";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import { dirname, join, resolve } from "node:path";
import { createServer, type Plugin } from "vite";

type Rendered = typeof import("./src/entry-server");

// Makes every public page's HTML, the sitemap and 404.html at the end of
// `vite build`, so crawlers that don't run JavaScript can read the site.
//
// indexable: false tells search engines not to list this build. Only the
// production site sets it to true (SITE_INDEXABLE), so a dev copy never
// competes with it.
export function prerender({ indexable }: { indexable: boolean }): Plugin {
  let root = "";
  let outDir = "";
  return {
    name: "site-prerender",
    apply: "build",
    configResolved(config) {
      root = config.root;
      outDir = resolve(config.root, config.build.outDir);
    },
    async closeBundle(error?: Error) {
      if (error) return;
      // Only to load the TypeScript sources; it never listens on a port.
      const vite = await createServer({
        root,
        appType: "custom",
        logLevel: "error",
        server: { middlewareMode: true, hmr: false, ws: false },
        optimizeDeps: { noDiscovery: true },
      });
      try {
        const { renderSite } = (await vite.ssrLoadModule("/src/entry-server.tsx")) as Rendered;
        const template = await readFile(join(outDir, "index.html"), "utf8");
        for (const [name, body] of Object.entries(await renderSite(template, indexable))) {
          const file = join(outDir, name);
          await mkdir(dirname(file), { recursive: true });
          await writeFile(file, body);
        }
      } finally {
        await vite.close();
      }
    },
  };
}

// `vite preview` answers an unknown address with 404.html, as nginx.conf does.
export function previewNotFound(): Plugin {
  return {
    name: "site-preview-not-found",
    configurePreviewServer(server) {
      const outDir = resolve(server.config.root, server.config.build.outDir);
      return () => {
        server.middlewares.use(async (req, res, next) => {
          // Vite has already turned /services into /services.html here.
          const path = new URL(req.url ?? "/", "http://localhost").pathname;
          if (path.endsWith(".html") && existsSync(join(outDir, path))) return next();
          res.statusCode = 404;
          res.setHeader("Content-Type", "text/html");
          res.end(await readFile(join(outDir, "404.html")));
        });
      };
    },
  };
}
