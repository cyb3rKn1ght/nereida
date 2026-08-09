// Real-data UI tests — workload mutations that hit the live apiserver.
//
// Each test restores the cluster to its seeded shape so the shared cluster stays
// stable for the rest of the suite (Playwright runs these serially, workers: 1).
import { expect, test } from "@playwright/test";
import { clickRowAction, gotoTab, kubectl, loadState } from "./_helpers.js";

const state = loadState();
const N = state.names ?? {};
const NS = state.ns;

test.skip(!state.available, `needs minikube: ${state.reason ?? ""}`);

/** Poll a kubectl jsonpath until it equals `want`. */
async function expectJsonpath(args, want) {
    await expect
        .poll(() => kubectl(state, args).trim(), { timeout: 30_000 })
        .toBe(want);
}

/** Drive the scale dialog for the named workload. */
async function scaleTo(page, name, replicas) {
    await clickRowAction(page, name, "Scale");
    await page.getByLabel("Replicas").fill(String(replicas));
    await page.getByRole("button", { name: "Apply" }).click();
}

test.beforeEach(async ({ page }) => {
    await page.goto("/");
});

test("scales a Deployment up and back down via the scale dialog", async ({
    page,
}) => {
    const jp = [
        "get",
        "deploy",
        N.deployment,
        "-n",
        NS,
        "-o",
        "jsonpath={.spec.replicas}",
    ];

    await gotoTab(page, "Deployments");
    await scaleTo(page, N.deployment, 2);
    await expectJsonpath(jp, "2");

    await scaleTo(page, N.deployment, 1);
    await expectJsonpath(jp, "1");
});

test("rollout-restarts a Deployment (bumps its generation)", async ({
    page,
}) => {
    const gen = () =>
        Number(
            kubectl(state, [
                "get",
                "deploy",
                N.deployment,
                "-n",
                NS,
                "-o",
                "jsonpath={.metadata.generation}",
            ]).trim(),
        );
    const before = gen();

    await gotoTab(page, "Deployments");
    await clickRowAction(page, N.deployment, "Rollout restart");
    await page.getByRole("button", { name: "Restart", exact: true }).click();

    await expect.poll(gen, { timeout: 30_000 }).toBeGreaterThan(before);
});

test("pauses and resumes a Deployment rollout", async ({ page }) => {
    const jp = [
        "get",
        "deploy",
        N.deployment,
        "-n",
        NS,
        "-o",
        "jsonpath={.spec.paused}",
    ];
    await gotoTab(page, "Deployments");

    await clickRowAction(page, N.deployment, "Pause rollout");
    await page.getByRole("button", { name: "Pause", exact: true }).click();
    await expectJsonpath(jp, "true");

    await clickRowAction(page, N.deployment, "Resume rollout");
    await page.getByRole("button", { name: "Resume", exact: true }).click();
    // .spec.paused is cleared (absent) on resume.
    await expectJsonpath(jp, "");
});

test("rolls a Deployment back to a previous revision", async ({ page }) => {
    // The seed created revision 2 by adding env E2E_REVISION; rolling back to the
    // previous revision removes it again.
    await gotoTab(page, "Deployments");
    await clickRowAction(page, N.deployment, "Roll back");

    // Pick revision #1 explicitly — it predates the E2E_REVISION env, so the
    // rollback removes it no matter how many later revisions other tests added.
    const dialog = page.locator(".rollback-dialog");
    await expect(dialog).toBeVisible({ timeout: 30_000 });
    await dialog.getByText("#1", { exact: true }).click();

    const submit = dialog.locator("button.primary");
    await expect(submit).toBeEnabled();
    await submit.click();

    await expect
        .poll(
            () =>
                kubectl(state, [
                    "get",
                    "deploy",
                    N.deployment,
                    "-n",
                    NS,
                    "-o",
                    "jsonpath={.spec.template.spec.containers[0].env}",
                ]),
            { timeout: 30_000 },
        )
        .not.toContain("E2E_REVISION");
});

test("scales and restarts a StatefulSet", async ({ page }) => {
    const jp = [
        "get",
        "sts",
        N.statefulset,
        "-n",
        NS,
        "-o",
        "jsonpath={.spec.replicas}",
    ];
    await gotoTab(page, "StatefulSets");

    await scaleTo(page, N.statefulset, 2);
    await expectJsonpath(jp, "2");

    await clickRowAction(page, N.statefulset, "Rollout restart");
    await page.getByRole("button", { name: "Restart", exact: true }).click();

    await scaleTo(page, N.statefulset, 1);
    await expectJsonpath(jp, "1");
});

test("rollout-restarts a DaemonSet", async ({ page }) => {
    const gen = () =>
        Number(
            kubectl(state, [
                "get",
                "ds",
                N.daemonset,
                "-n",
                NS,
                "-o",
                "jsonpath={.metadata.generation}",
            ]).trim(),
        );
    const before = gen();

    await gotoTab(page, "DaemonSets");
    await clickRowAction(page, N.daemonset, "Rollout restart");
    await page.getByRole("button", { name: "Restart", exact: true }).click();

    await expect.poll(gen, { timeout: 30_000 }).toBeGreaterThan(before);
});

test("triggers, suspends, and resumes a CronJob", async ({ page }) => {
    const jp = [
        "get",
        "cronjob",
        N.cronjob,
        "-n",
        NS,
        "-o",
        "jsonpath={.spec.suspend}",
    ];
    await gotoTab(page, "CronJobs");

    // Trigger creates a Job named "<cronjob>-manual-<suffix>".
    await clickRowAction(page, N.cronjob, "Trigger CronJob now");
    await page.getByRole("button", { name: "Trigger", exact: true }).click();
    await expect
        .poll(
            () =>
                kubectl(state, [
                    "get",
                    "jobs",
                    "-n",
                    NS,
                    "-o",
                    "jsonpath={.items[*].metadata.name}",
                ]),
            { timeout: 30_000 },
        )
        .toContain(`${N.cronjob}-manual`);

    // Suspend, then resume.
    await clickRowAction(page, N.cronjob, "Suspend CronJob");
    await page.getByRole("button", { name: "Suspend", exact: true }).click();
    await expectJsonpath(jp, "true");

    await clickRowAction(page, N.cronjob, "Resume CronJob");
    await page.getByRole("button", { name: "Resume", exact: true }).click();
    await expectJsonpath(jp, "false");
});

test("streams a completed Job's real logs", async ({ page }) => {
    await gotoTab(page, "Jobs");
    await clickRowAction(page, N.job, "Logs (all pods)");

    await expect(page.getByText(`all pods · ${N.job}`)).toBeVisible();
    await expect(page.getByText("job complete")).toBeVisible({
        timeout: 30_000,
    });
});
