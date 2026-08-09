// Real-data UI tests — lifecycle: create-from-YAML, delete, node cordon, and a
// genuine multi-cluster context merge.
import { execFileSync } from "node:child_process";
import { expect, test } from "@playwright/test";
import { clickRowAction, gotoTab, kubectl, loadState } from "./_helpers.js";

const state = loadState();
const NS = state.ns;

test.skip(!state.available, `needs minikube: ${state.reason ?? ""}`);

test.beforeEach(async ({ page }) => {
    await page.goto("/");
});

test("creates a ConfigMap from the Create dialog against the live apiserver", async ({
    page,
}) => {
    const name = "nereida-e2e-created";
    const manifest = `apiVersion: v1
kind: ConfigMap
metadata:
  name: ${name}
data:
  e2e: "created-via-ui"
`;
    try {
        await gotoTab(page, "ConfigMaps");
        await page.getByRole("button", { name: "+ Add" }).click();
        await expect(page.getByText("New ConfigMap")).toBeVisible();

        await page
            .locator(".create-dialog")
            .getByRole("combobox", { name: "Namespace" })
            .selectOption(NS);
        await page.locator(".create-yaml").fill(manifest);
        await page.getByRole("button", { name: "Create ConfigMap" }).click();

        await expect(page.getByText("New ConfigMap")).toBeHidden();

        await expect
            .poll(
                () =>
                    kubectl(state, [
                        "get",
                        "cm",
                        name,
                        "-n",
                        NS,
                        "-o",
                        "jsonpath={.metadata.name}",
                    ]).trim(),
                { timeout: 30_000 },
            )
            .toBe(name);
    } finally {
        try {
            kubectl(state, [
                "delete",
                "cm",
                name,
                "-n",
                NS,
                "--ignore-not-found",
            ]);
        } catch {
            // best-effort cleanup
        }
    }
});

test("deletes a pod through the confirmation dialog", async ({ page }) => {
    const name = "nereida-e2e-throwaway";
    // A bare (un-owned) pod so the delete is permanent, not recreated.
    kubectl(state, ["apply", "-f", "-"], {
        input: `apiVersion: v1
kind: Pod
metadata:
  name: ${name}
  namespace: ${NS}
spec:
  terminationGracePeriodSeconds: 1
  containers:
    - name: app
      image: busybox:1.36
      command: ["sh", "-c", "while true; do sleep 3600; done"]
`,
    });

    await page.goto("/");
    const podRow = page.locator("tbody tr").filter({ hasText: name }).first();
    await expect(podRow).toBeVisible({ timeout: 60_000 });

    await podRow.hover();
    await podRow.getByLabel("Delete pod").dispatchEvent("click");
    await page.getByRole("button", { name: "Delete", exact: true }).click();

    await expect
        .poll(
            () =>
                kubectl(state, [
                    "get",
                    "pod",
                    name,
                    "-n",
                    NS,
                    "--ignore-not-found",
                    "-o",
                    "jsonpath={.metadata.name}",
                ]).trim(),
            { timeout: 60_000 },
        )
        .toBe("");
});

test("cordons and uncordons the cluster node", async ({ page }) => {
    await gotoTab(page, "Nodes");

    await clickRowAction(page, state.profile, "Cordon node");
    await page.getByRole("button", { name: "Cordon", exact: true }).click();
    await expect
        .poll(
            () =>
                kubectl(state, [
                    "get",
                    "node",
                    state.profile,
                    "-o",
                    "jsonpath={.spec.unschedulable}",
                ]).trim(),
            { timeout: 30_000 },
        )
        .toBe("true");

    await clickRowAction(page, state.profile, "Uncordon node");
    await page.getByRole("button", { name: "Uncordon", exact: true }).click();
    await expect
        .poll(
            () =>
                kubectl(state, [
                    "get",
                    "node",
                    state.profile,
                    "-o",
                    "jsonpath={.spec.unschedulable}",
                ]).trim(),
            { timeout: 30_000 },
        )
        .toBe("");
});

test("merges a second real cluster and reveals the CLUSTER column", async ({
    page,
}) => {
    // Opportunistic: needs another context in the kubeconfig besides the e2e one.
    const others = execFileSync(
        "kubectl",
        ["config", "get-contexts", "-o", "name"],
        {
            encoding: "utf8",
        },
    )
        .split("\n")
        .map((s) => s.trim())
        .filter((s) => s && s !== state.context);
    test.skip(others.length === 0, "no second kube context to merge");

    await page.goto("/");
    await expect(
        page.getByRole("columnheader", { name: "Cluster", exact: true }),
    ).toBeHidden();

    await page.getByRole("button", { name: /Contexts/ }).click();
    await page.getByRole("checkbox", { name: others[0], exact: true }).click();

    await expect(
        page.getByRole("columnheader", { name: "Cluster", exact: true }),
    ).toBeVisible({ timeout: 30_000 });
});
