import { fileURLToPath, URL } from "node:url";
import react from "@vitejs/plugin-react";
import { loadEnv } from "vite";
import { defineConfig } from "vitest/config";

export default defineConfig(({ mode }) => {
  // Vite doesn't load .env files into process.env for the config itself.
  const env = loadEnv(mode, process.cwd(), "");

  return {
    plugins: [react()],
    resolve: {
      alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) },
    },
    server: {
      port: 5174,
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
