// Real-data UI tests — detail views, lazy YAML, and Secret redaction.
import { expect, test } from "@playwright/test";
import { clickRowAction, gotoTab, loadState } from "./_helpers.js";

const state = loadState();
const N = state.names ?? {};

test.skip(!state.available, `needs minikube: ${state.reason ?? ""}`);

test.beforeEach(async ({ page }) => {
    await page.goto("/");
});

test("opens a Deployment detail view and lazy-loads its real YAML", async ({
    page,
}) => {
    await gotoTab(page, "Deployments");
    await clickRowAction(page, N.deployment, "Details");

    await expect(page.getByRole("heading", { name: "Events" })).toBeVisible();
    await page.getByRole("button", { name: "YAML" }).click();
    await expect(page.getByText(/kind: Deployment/)).toBeVisible({
        timeout: 30_000,
    });
});

test("shows real backing endpoints in a Service detail view", async ({
    page,
}) => {
    await gotoTab(page, "Services");
    await clickRowAction(page, N.service, "Details");

    await expect(
        page.getByRole("heading", { name: "Endpoints" }),
    ).toBeVisible();
    // The Service selects the web pods, so endpoints are real Pod/<name> rows
    // (there may be more than one during/after a rollout).
    await expect(page.getByText(/Pod\/nereida-e2e-web-/).first()).toBeVisible({
        timeout: 30_000,
    });
});

test("lazy-loads a ConfigMap's real YAML", async ({ page }) => {
    await gotoTab(page, "ConfigMaps");
    await clickRowAction(page, N.configmap, "Details");
    await page.getByRole("button", { name: "YAML" }).click();

    await expect(page.getByText(/kind: ConfigMap/)).toBeVisible({
        timeout: 30_000,
    });
    await expect(page.getByText(/greeting:/)).toBeVisible();
});

test("redacts a Secret by default and reveals only through the GUI path", async ({
    page,
}) => {
    await gotoTab(page, "Secrets");
    await clickRowAction(page, N.secret, "Details");
    await page.getByRole("button", { name: "YAML" }).click();

    // The default manifest is redacted: data values become base64("<redacted>")
    // and the real plaintext must NOT be present anywhere.
    await expect(page.getByText(/kind: Secret/)).toBeVisible({
        timeout: 30_000,
    });
    await expect(page.getByText(state.secretValue)).toBeHidden();

    // Reveal fetches the unredacted manifest through the GUI-only path.
    await page.getByRole("button", { name: "Reveal values" }).click();
    await expect(page.getByText(state.secretValue)).toBeVisible({
        timeout: 30_000,
    });

    // Hide returns to the redacted view — plaintext gone again.
    await page.getByRole("button", { name: "Hide values" }).click();
    await expect(page.getByText(state.secretValue)).toBeHidden();
    await expect(page.getByText(/kind: Secret/)).toBeVisible();
});

test("lazy-loads the cluster Node's YAML", async ({ page }) => {
    await gotoTab(page, "Nodes");
    await clickRowAction(page, state.profile, "Details");

    await expect(page.getByRole("heading", { name: "Events" })).toBeVisible();
    await page.getByRole("button", { name: "YAML" }).click();
    await expect(page.getByText(/kind: Node/)).toBeVisible({ timeout: 30_000 });
});
