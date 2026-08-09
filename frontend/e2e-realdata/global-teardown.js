// @ts-check
// Tears the real-data suite back down: restore the user's previous context and
// delete the ephemeral cluster the suite created.
//
// Env knobs:
//   NEREIDA_E2E_KEEP=1   keep the cluster (fast local iteration); only restore
//                        the context and leave the profile running.
import { execFileSync } from "node:child_process";
import { existsSync, readFileSync, rmSync } from "node:fs";
import { fileURLToPath } from "node:url";

const STATE_PATH = fileURLToPath(
    new URL("./.realdata-state.json", import.meta.url),
);

function run(bin, args) {
    return execFileSync(bin, args, {
        encoding: "utf8",
        stdio: ["pipe", "pipe", "pipe"],
    });
}

export default async function globalTeardown() {
    if (!existsSync(STATE_PATH)) return;
    let state;
    try {
        state = JSON.parse(readFileSync(STATE_PATH, "utf8"));
    } catch {
        rmSync(STATE_PATH, { force: true });
        return;
    }

    // Restore the user's previous current-context (best-effort).
    if (state.previousContext) {
        try {
            run("kubectl", ["config", "use-context", state.previousContext]);
        } catch {
            // The previous context may have been removed; nothing to restore to.
        }
    }

    // Delete the ephemeral cluster unless explicitly kept. `minikube delete`
    // can take ~30-60s, so stream its progress (stdio: inherit) instead of going
    // silent — and cap it with a timeout so a stuck delete can never hang the run
    // (on timeout execFileSync throws; we fall through and exit).
    if (state.profile && process.env.NEREIDA_E2E_KEEP !== "1") {
        try {
            console.log(
                `\n[realdata] deleting minikube profile "${state.profile}" (can take up to a minute)…\n`,
            );
            execFileSync("minikube", ["delete", "-p", state.profile], {
                stdio: "inherit",
                timeout: 180_000,
            });
        } catch {
            // best-effort: a slow/stuck delete must not wedge the test run.
            console.warn(
                `\n[realdata] could not delete profile "${state.profile}" cleanly; remove it with: minikube delete -p ${state.profile}\n`,
            );
        }
    }

    // Stop the `wails dev` web server tree ourselves.
    //
    // Playwright runs `wails dev` as its webServer, but that command spawns a
    // vite child (and the native app) that survive Playwright's process-group
    // kill on shutdown. The orphaned vite keeps its stdout pipe open, and
    // Playwright then hangs at exit waiting for that pipe to drain. Killing the
    // tree here — before Playwright's own webServer teardown — lets the run exit.
    // Set NEREIDA_E2E_NO_KILL_SERVER=1 if you pre-started `wails dev` to reuse.
    if (process.env.NEREIDA_E2E_NO_KILL_SERVER !== "1") {
        const viteBin = fileURLToPath(
            new URL("../node_modules/.bin/vite", import.meta.url),
        );
        for (const args of [
            ["-f", "wails dev"],
            ["-x", "nereida"],
            ["-f", viteBin],
        ]) {
            try {
                run("pkill", args);
            } catch {
                // pkill exits non-zero when nothing matched — that's fine.
            }
        }
    }

    rmSync(STATE_PATH, { force: true });
}
