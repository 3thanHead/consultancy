import { fileURLToPath, URL } from "node:url";
import react from "@vitejs/plugin-react";
import { loadEnv } from "vite";
import { defineConfig } from "vitest/config";
import { prerender, previewNotFound } from "./prerender.ts";

export default defineConfig(({ mode, isPreview }) => {
  // Vite doesn't load .env files into process.env for the config itself.
  const env = loadEnv(mode, process.cwd(), "");

  return {
    // `vite preview` serves the built pages like the real site: an unknown
    // address is a 404, not the app's page.
    appType: isPreview ? "mpa" : "spa",
    plugins: [
      react(),
      prerender({ indexable: process.env.SITE_INDEXABLE === "true" }),
      previewNotFound(),
    ],
    resolve: {
      alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) },
    },
    server: {
      port: 5173,
      // Forward API calls to the Go gateway during local development.
      proxy: {
        "/api": env.VITE_API_PROXY_TARGET || "http://localhost:8080",
      },
    },
    test: {
      environment: "jsdom",
      globals: true,
      setupFiles: ["./src/test/setup.ts"],
      // Playwright runs e2e/ (make web-e2e), not Vitest.
      exclude: ["e2e/**", "node_modules/**"],
    },
  };
});
