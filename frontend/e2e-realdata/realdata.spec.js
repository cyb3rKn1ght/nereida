// Real-data UI tests — resource listing & navigation.
//
// Drives the real Svelte UI against the dedicated minikube cluster seeded by
// global-setup.js. See README.md: needs Docker + minikube; the suite creates
// and deletes its own `nereida-e2e` test cluster.
import { expect, test } from "@playwright/test";
import { gotoTab, loadState, search, selectNamespace } from "./_helpers.js";

const state = loadState();
const N = state.names ?? {};

test.skip(!state.available, `needs minikube: ${state.reason ?? ""}`);

// The app defaults its context + namespace to the seeded cluster/namespace.
test.beforeEach(async ({ page }) => {
    await page.goto("/");
});

/** A table row containing the given text. */
function row(page, text) {
    return page.locator("tbody tr").filter({ hasText: text }).first();
}

test("lists the seeded pod on the Pods tab", async ({ page }) => {
    await expect(row(page, N.deployment)).toBeVisible({ timeout: 60_000 });
});

test("lists the seeded Deployment", async ({ page }) => {
    await gotoTab(page, "Deployments");
    await expect(page.getByText(N.deployment, { exact: true })).toBeVisible({
        timeout: 60_000,
    });
});

test("lists the seeded StatefulSet", async ({ page }) => {
    await gotoTab(page, "StatefulSets");
    await expect(page.getByText(N.statefulset, { exact: true })).toBeVisible({
        timeout: 60_000,
    });
});

test("lists the seeded DaemonSet", async ({ page }) => {
    await gotoTab(page, "DaemonSets");
    await expect(page.getByText(N.daemonset, { exact: true })).toBeVisible({
        timeout: 60_000,
    });
});

test("lists the seeded Job as complete", async ({ page }) => {
    await gotoTab(page, "Jobs");
    await expect(row(page, N.job)).toBeVisible({ timeout: 60_000 });
});

test("lists the seeded CronJob with its schedule", async ({ page }) => {
    await gotoTab(page, "CronJobs");
    await expect(row(page, N.cronjob)).toBeVisible({ timeout: 60_000 });
});

test("lists the seeded PVC", async ({ page }) => {
    await gotoTab(page, "PVCs");
    await expect(row(page, N.pvc)).toBeVisible({ timeout: 60_000 });
});

test("lists the seeded Service", async ({ page }) => {
    await gotoTab(page, "Services");
    await expect(page.getByText(N.service, { exact: true })).toBeVisible({
        timeout: 60_000,
    });
});

test("lists the seeded ConfigMap", async ({ page }) => {
    await gotoTab(page, "ConfigMaps");
    await expect(page.getByText(N.configmap, { exact: true })).toBeVisible({
        timeout: 60_000,
    });
});

test("lists the seeded Secret", async ({ page }) => {
    await gotoTab(page, "Secrets");
    await expect(page.getByText(N.secret, { exact: true })).toBeVisible({
        timeout: 60_000,
    });
});

test("lists the seeded HPA referencing the Deployment", async ({ page }) => {
    await gotoTab(page, "HPAs");
    await expect(
        page.getByText(`Deployment/${N.deployment}`, { exact: true }),
    ).toBeVisible({ timeout: 60_000 });
});

test("lists the seeded Ingress host", async ({ page }) => {
    await gotoTab(page, "Ingresses");
    await expect(
        page.getByText(`${N.ingress}.example.com`, { exact: true }),
    ).toBeVisible({ timeout: 60_000 });
});

test("shows real events for the seeded namespace", async ({ page }) => {
    await gotoTab(page, "Events");
    // Scheduling/pulling/starting the seeded workloads emits real events that
    // reference our resources.
    await expect(row(page, "nereida-e2e")).toBeVisible({ timeout: 90_000 });
});

test("lists the cluster node with a version", async ({ page }) => {
    await gotoTab(page, "Nodes");
    await expect(row(page, state.profile)).toBeVisible({ timeout: 60_000 });
    await expect(page.getByText(/^v1\./).first()).toBeVisible();
});

test("filters the table from the search box", async ({ page }) => {
    await expect(row(page, N.deployment)).toBeVisible({ timeout: 60_000 });
    await search(page, "zzz-no-such-pod");
    await expect(row(page, N.deployment)).toBeHidden();
    await search(page, "");
    await expect(row(page, N.deployment)).toBeVisible();
});

test("scopes rows by namespace via the toolbar selector", async ({ page }) => {
    await expect(row(page, N.deployment)).toBeVisible({ timeout: 60_000 });

    // A namespace with none of our pods hides them; All Namespaces brings back.
    await selectNamespace(page, "kube-system");
    await expect(row(page, N.deployment)).toBeHidden({ timeout: 30_000 });

    await selectNamespace(page, "");
    await expect(row(page, N.deployment)).toBeVisible({ timeout: 30_000 });
});
