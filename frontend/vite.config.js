import { fileURLToPath } from "node:url";
import { writeFileSync } from "node:fs";
import { defineConfig } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";

// Vite empties dist/ on each build.
const keepEmbedPlaceholder = {
    name: "keep-embed-placeholder",
    apply: "build",
    closeBundle() {
        writeFileSync(
            fileURLToPath(new URL("./dist/.gitkeep", import.meta.url)),
            "Placeholder so //go:embed all:frontend/dist matches on a clean checkout.\n",
        );
    },
};

// index.html's CSP allows ws:/wss: connections, which only `wails dev` needs.
const tightenCsp = {
    name: "tighten-csp-for-production",
    apply: "build",
    transformIndexHtml(html) {
        const relaxed = "connect-src 'self' ws: wss:";
        if (!html.includes(relaxed)) {
            throw new Error(
                "tighten-csp: expected the dev CSP connect-src in index.html — update this plugin alongside the CSP",
            );
        }
        return html.replace(relaxed, "connect-src 'self'");
    },
};

const e2eAliases = process.env.E2E_MOCKS
    ? [
          {
              find: /.*\/wailsjs\/go\/main\/App$/,
              replacement: fileURLToPath(
                  new URL("./src/e2e/wails-app-mock.js", import.meta.url),
              ),
          },
          {
              find: /.*\/wailsjs\/runtime\/runtime$/,
              replacement: fileURLToPath(
                  new URL("./src/e2e/wails-runtime-mock.js", import.meta.url),
              ),
          },
      ]
    : [];

// https://vitejs.dev/config/
export default defineConfig({
    plugins: [svelte(), keepEmbedPlaceholder, tightenCsp],
    resolve: {
        conditions: ["browser"],
        alias: e2eAliases,
    },
    test: {
        environment: "jsdom",
        setupFiles: ["./src/test/setup.js"],
        globals: true,
        exclude: ["e2e/**", "e2e-realdata/**", "node_modules/**", "dist/**"],
    },
});
