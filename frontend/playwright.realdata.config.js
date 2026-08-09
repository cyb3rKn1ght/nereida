import { defineConfig, devices } from "@playwright/test";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

// Repo root (where wails.json lives) — `wails dev` must run from there.
const repoRoot = resolve(dirname(fileURLToPath(import.meta.url)), "..");

// Real-data config: drives the live Wails app instead of the mocked Vite server.
export default defineConfig({
    testDir: "./e2e-realdata",
    fullyParallel: false,
    workers: 1,
    retries: 1, // first paint can race bridge readiness; one retry absorbs it
    timeout: 120_000,
    globalSetup: "./e2e-realdata/global-setup.js",
    globalTeardown: "./e2e-realdata/global-teardown.js",
    webServer: {
        command: "wails dev",
        cwd: repoRoot,
        url: "http://localhost:34115",
        reuseExistingServer: true,
        timeout: 180_000,
        // Discard wails dev's output rather than piping it. `wails dev` spawns a
        // child vite that outlives it; if Playwright pipes stdout/stderr, that
        // orphaned vite keeps the pipe's write end open, so Playwright never sees
        // EOF and the run hangs after teardown. "ignore" avoids the dangling pipe.
        stdout: "ignore",
        stderr: "ignore",
    },
    use: {
        baseURL: "http://localhost:34115",
        trace: "on-first-retry",
    },
    projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
});
