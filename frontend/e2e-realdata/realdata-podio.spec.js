// Real-data UI tests — the bridge-heavy pod I/O paths: log streaming, exec
// (real PTY), and port-forward (real local socket). These are exactly what the
// mocked suites cannot exercise.
import { expect, test } from "@playwright/test";
import { loadState } from "./_helpers.js";

const state = loadState();
const N = state.names ?? {};

test.skip(!state.available, `needs minikube: ${state.reason ?? ""}`);

/** The running web pod's row on the Pods tab. */
function webPodRow(page) {
    return page.locator("tbody tr").filter({ hasText: N.deployment }).first();
}

test.beforeEach(async ({ page }) => {
    await page.goto("/");
    await expect(webPodRow(page)).toBeVisible({ timeout: 60_000 });
});

test("streams a pod's real logs and shows the container's marker", async ({
    page,
}) => {
    const row = webPodRow(page);
    await row.hover();
    // dispatchEvent: the pod-name span overlays the action button, blocking a
    // real click (see clickRowAction in _helpers.js).
    await row.getByLabel("View logs").dispatchEvent("click");

    await expect(page.getByText(state.logMarker)).toBeVisible({
        timeout: 30_000,
    });
});

test("opens a real exec session into the pod", async ({ page }) => {
    const row = webPodRow(page);
    await row.hover();
    await row.getByLabel("Exec shell").dispatchEvent("click");

    // The terminal reports a live PTY connection over the Wails bridge.
    await expect(page.getByText("connected", { exact: true })).toBeVisible({
        timeout: 30_000,
    });
});

test("port-forwards the pod's declared port to a local socket", async ({
    page,
}) => {
    const row = webPodRow(page);
    await row.hover();
    await row.getByLabel("Port forward").dispatchEvent("click");

    // Set the ports explicitly rather than relying on the async GetPodPorts
    // prefill having landed: Pod port = the container's port, Local port = 0 so
    // the backend picks a free one (avoids colliding with anything on the host).
    await page.getByLabel("Pod port").fill(String(state.webPort));
    await page.getByLabel("Local port").fill("0");
    await page.getByRole("button", { name: "Start", exact: true }).click();

    // A live session swaps the Start button for Stop — the signal the forward
    // actually bound.
    await expect(
        page.getByRole("button", { name: "Stop", exact: true }),
    ).toBeVisible({
        timeout: 30_000,
    });

    await page.getByRole("button", { name: "Stop", exact: true }).click();
    await expect(
        page.getByRole("button", { name: "Start", exact: true }),
    ).toBeVisible();
});
