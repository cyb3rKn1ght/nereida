// @ts-check
// Shared helpers for the real-data e2e suite.
//
// These tests drive the REAL Svelte UI (via `wails dev`) against a REAL,
// dedicated minikube cluster that global-setup.js creates and global-teardown.js
// deletes. See e2e-realdata/README.md for prerequisites — in short: Docker +
// minikube must be installed and Docker must be running.
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { expect } from "@playwright/test";

const STATE_PATH = fileURLToPath(
    new URL("./.realdata-state.json", import.meta.url),
);

/**
 * The fixture state written by global-setup.js. When `available` is false the
 * cluster could not be provisioned and specs should `test.skip`.
 * @returns {{ available: boolean, reason?: string, profile: string, context: string,
 *   ns: string, names: Record<string, string>, logMarker: string,
 *   secretValue: string, webPort: number }}
 */
export function loadState() {
    try {
        return JSON.parse(readFileSync(STATE_PATH, "utf8"));
    } catch {
        return /** @type {any} */ ({
            available: false,
            reason: "global-setup did not run",
        });
    }
}

/** kubectl scoped to the e2e cluster — for in-test verification and cleanup. */
export function kubectl(state, args, opts = {}) {
    return execFileSync("kubectl", ["--context", state.context, ...args], {
        encoding: "utf8",
        stdio: ["pipe", "pipe", "pipe"],
        ...opts,
    });
}

/** Click a resource tab by its visible label (e.g. "Deployments"). */
export async function gotoTab(page, label) {
    await page.getByRole("button", { name: label, exact: true }).click();
}

/** Type into the search box to filter the active table. */
export async function search(page, term) {
    await page.getByPlaceholder(/Search/).fill(term);
}

/** The table row whose text contains `name` (scoped to the table body). */
export function rowFor(page, name) {
    return page.locator("tbody tr").filter({ hasText: name }).first();
}

/**
 * Hover the row containing `name`, revealing its row actions, and return the
 * row locator. Row-scoped so it stays unambiguous even when the table spans
 * multiple namespaces (e.g. kube-system rows alongside ours).
 */
export async function hoverRow(page, name) {
    const row = rowFor(page, name);
    await expect(row).toBeVisible({ timeout: 60_000 });
    await row.hover();
    return row;
}

/**
 * Hover a row and trigger one of its action buttons by aria-label.
 *
 * Uses dispatchEvent rather than click(): the actions render as an overlay and
 * the (often long) resource-name span intercepts pointer events at the button's
 * position, so a real click is blocked. dispatchEvent fires the handler directly.
 */
export async function clickRowAction(page, name, label) {
    const row = await hoverRow(page, name);
    await row.getByLabel(label).dispatchEvent("click");
}

/**
 * Select a namespace from the toolbar dropdown. global-setup defaults the
 * context to the seeded namespace, but events (and any reset) start on "All
 * Namespaces", so specs call this to be explicit.
 */
export async function selectNamespace(page, ns) {
    await page
        .locator(".controls")
        .getByRole("combobox", { name: "Namespace" })
        .selectOption(ns);
}
