import { expect, test } from "@playwright/test";

async function hoverResourceName(page, name) {
    const nameText = page.getByText(name, { exact: true });
    await expect(nameText).toBeVisible();
    await nameText.locator("..").hover();
}

test("loads pods and filters visible rows", async ({ page }) => {
    await page.goto("/");

    await expect(page.getByText("web-abc")).toBeVisible();
    await expect(page.getByText("worker-xyz")).toBeVisible();

    await page.getByPlaceholder(/Search pods/).fill("web");

    await expect(page.getByText("web-abc")).toBeVisible();
    await expect(page.getByText("worker-xyz")).toBeHidden();
});

test("merges a second context and reveals the CLUSTER column", async ({
    page,
}) => {
    await page.goto("/");

    await expect(page.getByText("web-abc")).toBeVisible();
    // Single context selected: no CLUSTER column yet.
    await expect(
        page.getByRole("columnheader", { name: "Cluster", exact: true }),
    ).toBeHidden();

    await page.getByRole("button", { name: /Contexts/ }).click();
    await page.getByRole("checkbox", { name: /staging/ }).click();

    // Two contexts merged → CLUSTER column appears and rows are tagged.
    await expect(
        page.getByRole("columnheader", { name: "Cluster", exact: true }),
    ).toBeVisible();
    await expect(page.getByText("dev-cluster").first()).toBeVisible();
    await expect
        .poll(async () => page.evaluate(() => window.__nereidaE2E_CALLS))
        .toEqual(
            expect.arrayContaining([
                expect.objectContaining({
                    name: "GetPods",
                    args: [["dev", "staging"], "prod"],
                }),
            ]),
        );
});

test("runs deployment actions through the app UI", async ({ page }) => {
    await page.goto("/");

    await page.getByRole("button", { name: "Deployments" }).click();
    await expect(page.getByText("api", { exact: true })).toBeVisible();

    await hoverResourceName(page, "api");
    await page.getByLabel("Rollout restart").click();
    // Restart is confirmation-gated: confirm in the dialog before it calls the API.
    await page.getByRole("button", { name: "Restart", exact: true }).click();

    await hoverResourceName(page, "api");
    await page.getByLabel("Scale").click();
    await page.getByLabel("Replicas").fill("4");
    await page.getByRole("button", { name: "Apply" }).click();

    await hoverResourceName(page, "api");
    await page.getByLabel("Pause rollout").click();
    await page.getByRole("button", { name: "Pause", exact: true }).click();

    await expect
        .poll(async () => page.evaluate(() => window.__nereidaE2E_CALLS))
        .toEqual(
            expect.arrayContaining([
                expect.objectContaining({
                    name: "RestartDeployment",
                    args: ["dev", "prod", "api", "dep-uid"],
                }),
                expect.objectContaining({
                    name: "ScaleDeployment",
                    args: ["dev", "prod", "api", "dep-uid", 4],
                }),
                expect.objectContaining({
                    name: "SetDeploymentPaused",
                    args: ["dev", "prod", "api", "dep-uid", true],
                }),
            ]),
        );
});

test("opens aggregated logs for a deployment", async ({ page }) => {
    await page.goto("/");

    await page.getByRole("button", { name: "Deployments" }).click();
    await expect(page.getByText("api", { exact: true })).toBeVisible();

    await hoverResourceName(page, "api");
    await page.getByLabel("Logs (all pods)").click();

    // The aggregated-logs modal streams every pod behind the workload.
    await expect(page.getByText("all pods · api")).toBeVisible();

    await expect
        .poll(async () => page.evaluate(() => window.__nereidaE2E_CALLS))
        .toEqual(
            expect.arrayContaining([
                expect.objectContaining({
                    name: "StartAggregatedLogs",
                    // context, kind, namespace, name, previous, timestamps, tail, since
                    args: [
                        "dev",
                        "deployment",
                        "prod",
                        "api",
                        false,
                        false,
                        200,
                        0,
                    ],
                }),
            ]),
        );
});

test("lists a failed Job, opens its logs, and lazy-loads editable YAML", async ({
    page,
}) => {
    await page.goto("/");

    await page.getByRole("button", { name: "Jobs", exact: true }).click();
    await expect(page.getByText("backup", { exact: true })).toBeVisible();
    await expect(page.getByText("Failed", { exact: true })).toBeVisible();

    await hoverResourceName(page, "backup");
    await page.getByLabel("Logs (all pods)").click();
    await expect(page.getByText("all pods · backup")).toBeVisible();
    await page.getByLabel("Close").click();

    await hoverResourceName(page, "backup");
    await page.getByLabel("Delete Job").click();
    await page.getByRole("button", { name: "Delete", exact: true }).click();
    await expect(page.getByText("backup", { exact: true })).toBeVisible();

    await hoverResourceName(page, "backup");
    await page.getByLabel("Details").click();
    await page.getByRole("button", { name: "YAML" }).click();
    await expect(page.getByText(/kind: Job/)).toBeVisible();
    await expect(page.getByRole("button", { name: "Edit" })).toBeVisible();

    await expect
        .poll(async () => page.evaluate(() => window.__nereidaE2E_CALLS))
        .toEqual(
            expect.arrayContaining([
                expect.objectContaining({
                    name: "GetJobs",
                    args: [["dev"], "prod"],
                }),
                expect.objectContaining({
                    name: "StartAggregatedLogs",
                    args: [
                        "dev",
                        "job",
                        "prod",
                        "backup",
                        false,
                        false,
                        200,
                        0,
                    ],
                }),
                expect.objectContaining({
                    name: "GetJobYAML",
                    args: ["dev", "prod", "backup"],
                }),
                expect.objectContaining({
                    name: "DeleteJob",
                    args: ["dev", "prod", "backup", "job-uid"],
                }),
            ]),
        );
});

test("runs statefulset actions and confirms before deleting", async ({
    page,
}) => {
    await page.goto("/");

    await page.getByRole("button", { name: "StatefulSets" }).click();
    await expect(page.getByText("db", { exact: true })).toBeVisible();

    await hoverResourceName(page, "db");
    await page.getByLabel("Rollout restart").click();
    // Restart is confirmation-gated.
    await page.getByRole("button", { name: "Restart", exact: true }).click();

    await hoverResourceName(page, "db");
    await page.getByLabel("Scale").click();
    await page.getByLabel("Replicas").fill("4");
    await page.getByRole("button", { name: "Apply" }).click();

    // Delete is gated behind the confirm dialog.
    await hoverResourceName(page, "db");
    await page.getByLabel("Delete stateful set").click();
    await expect(
        page.getByRole("button", { name: "Delete", exact: true }),
    ).toBeVisible();
    await page.getByRole("button", { name: "Delete", exact: true }).click();

    await expect
        .poll(async () => page.evaluate(() => window.__nereidaE2E_CALLS))
        .toEqual(
            expect.arrayContaining([
                expect.objectContaining({
                    name: "RestartStatefulSet",
                    args: ["dev", "prod", "db", "sts-uid"],
                }),
                expect.objectContaining({
                    name: "ScaleStatefulSet",
                    args: ["dev", "prod", "db", "sts-uid", 4],
                }),
                expect.objectContaining({
                    name: "DeleteStatefulSet",
                    args: ["dev", "prod", "db", "sts-uid"],
                }),
            ]),
        );
});

test("restarts a daemonset through the app UI", async ({ page }) => {
    await page.goto("/");

    await page.getByRole("button", { name: "DaemonSets" }).click();
    await expect(page.getByText("agent", { exact: true })).toBeVisible();

    await hoverResourceName(page, "agent");
    await page.getByLabel("Rollout restart").click();
    // Restart is confirmation-gated.
    await page.getByRole("button", { name: "Restart", exact: true }).click();

    await expect
        .poll(async () => page.evaluate(() => window.__nereidaE2E_CALLS))
        .toEqual(
            expect.arrayContaining([
                expect.objectContaining({
                    name: "RestartDaemonSet",
                    args: ["dev", "prod", "agent", "ds-uid"],
                }),
            ]),
        );
});

test("opens a daemonset detail view and lazy-loads its YAML", async ({
    page,
}) => {
    await page.goto("/");

    await page.getByRole("button", { name: "DaemonSets" }).click();
    await expect(page.getByText("agent", { exact: true })).toBeVisible();

    await hoverResourceName(page, "agent");
    await page.getByLabel("Details").click();

    // Detail modal opens on Overview; YAML is fetched lazily on tab click.
    await expect(page.getByRole("heading", { name: "Events" })).toBeVisible();
    await page.getByRole("button", { name: "YAML" }).click();

    await expect(page.getByText(/kind: DaemonSet/)).toBeVisible();
    await expect
        .poll(async () => page.evaluate(() => window.__nereidaE2E_CALLS))
        .toEqual(
            expect.arrayContaining([
                expect.objectContaining({
                    name: "GetDaemonSetYAML",
                    args: ["dev", "prod", "agent"],
                }),
            ]),
        );
});

test("opens a secret detail view with redacted YAML", async ({ page }) => {
    await page.goto("/");

    await page.getByRole("button", { name: "Secrets" }).click();
    await expect(page.getByText("tls", { exact: true })).toBeVisible();

    await hoverResourceName(page, "tls");
    await page.getByLabel("Details").click();
    await page.getByRole("button", { name: "YAML" }).click();

    // The detail YAML masks data values by default.
    await expect(page.getByText(/<redacted>/)).toBeVisible();
    await expect
        .poll(async () => page.evaluate(() => window.__nereidaE2E_CALLS))
        .toEqual(
            expect.arrayContaining([
                expect.objectContaining({
                    name: "GetSecretYAML",
                    args: ["dev", "prod", "tls"],
                }),
            ]),
        );

    // Reveal fetches the clear manifest through the GUI-only unredacted path;
    // Hide switches back to the redacted view.
    await page.getByRole("button", { name: "Reveal values" }).click();
    await expect(page.getByText("super-secret-cert")).toBeVisible();
    await expect
        .poll(async () => page.evaluate(() => window.__nereidaE2E_CALLS))
        .toEqual(
            expect.arrayContaining([
                expect.objectContaining({
                    name: "GetSecretYAMLUnredacted",
                    args: ["dev", "prod", "tls"],
                }),
            ]),
        );

    await page.getByRole("button", { name: "Hide values" }).click();
    await expect(page.getByText("super-secret-cert")).toBeHidden();
    await expect(page.getByText(/<redacted>/)).toBeVisible();
});

test("lists nodes and lazy-loads a node detail YAML", async ({ page }) => {
    await page.goto("/");

    await page.getByRole("button", { name: "Nodes" }).click();
    await expect(page.getByText("worker-1", { exact: true })).toBeVisible();
    await expect(page.getByText("v1.29.2")).toBeVisible();

    // Nodes are cluster-scoped: GetNodes is called with just the context set.
    await expect
        .poll(async () => page.evaluate(() => window.__nereidaE2E_CALLS))
        .toEqual(
            expect.arrayContaining([
                expect.objectContaining({ name: "GetNodes", args: [["dev"]] }),
            ]),
        );

    await hoverResourceName(page, "worker-1");
    await page.getByLabel("Cordon node").click();
    await page.getByRole("button", { name: "Cordon", exact: true }).click();
    await expect(page.getByText("worker-1", { exact: true })).toBeVisible();

    await hoverResourceName(page, "worker-1");
    await page.getByLabel("Details").click();
    await expect(page.getByRole("heading", { name: "Events" })).toBeVisible();
    await page.getByRole("button", { name: "YAML" }).click();

    await expect(page.getByText(/kind: Node/)).toBeVisible();
    await expect
        .poll(async () => page.evaluate(() => window.__nereidaE2E_CALLS))
        .toEqual(
            expect.arrayContaining([
                expect.objectContaining({
                    name: "GetNodeYAML",
                    args: ["dev", "worker-1"],
                }),
                expect.objectContaining({
                    name: "SetNodeUnschedulable",
                    args: ["dev", "worker-1", "node-uid", true],
                }),
            ]),
        );
});

test("shows the backing endpoints in a service detail view", async ({
    page,
}) => {
    await page.goto("/");

    await page.getByRole("button", { name: "Services" }).click();
    await expect(page.getByText("api", { exact: true })).toBeVisible();

    await hoverResourceName(page, "api");
    await page.getByLabel("Details").click();

    await expect(
        page.getByRole("heading", { name: "Endpoints" }),
    ).toBeVisible();
    await expect(page.getByText("Pod/web-abc")).toBeVisible();
    await expect(page.getByText("10.0.0.12")).toBeVisible();
    await expect
        .poll(async () => page.evaluate(() => window.__nereidaE2E_CALLS))
        .toEqual(
            expect.arrayContaining([
                expect.objectContaining({
                    name: "GetServiceEndpoints",
                    args: ["dev", "prod", "api"],
                }),
            ]),
        );
});

test("requires confirmation before deleting a pod", async ({ page }) => {
    await page.goto("/");

    await expect(page.getByText("web-abc")).toBeVisible();
    await hoverResourceName(page, "web-abc");
    await page.getByLabel("Delete pod").first().click();

    await expect(
        page.getByText("A controller-managed pod will be recreated."),
    ).toBeVisible();
    expect(await page.evaluate(() => window.__nereidaE2E_CALLS)).not.toEqual(
        expect.arrayContaining([
            expect.objectContaining({ name: "DeletePod" }),
        ]),
    );

    await page.getByRole("button", { name: "Delete", exact: true }).click();

    await expect
        .poll(async () => page.evaluate(() => window.__nereidaE2E_CALLS))
        .toEqual(
            expect.arrayContaining([
                expect.objectContaining({
                    // The row's UID rides along as a delete precondition.
                    name: "DeletePod",
                    args: ["dev", "prod", "web-abc", "pod-uid-1"],
                }),
            ]),
        );
});

test("lists the added resource views and restores the active view after reload", async ({
    page,
}) => {
    await page.goto("/");

    await page.getByRole("button", { name: "PVCs" }).click();
    await expect(page.getByText("data", { exact: true })).toBeVisible();

    await page.getByRole("button", { name: "HPAs" }).click();
    await expect(
        page.getByText("Deployment/api", { exact: true }),
    ).toBeVisible();

    await page.getByRole("button", { name: "Ingresses" }).click();
    await expect(
        page.getByText("app.example.com", { exact: true }),
    ).toBeVisible();

    await page.reload();
    await expect(
        page.getByText("app.example.com", { exact: true }),
    ).toBeVisible();
    await expect(page.getByRole("button", { name: "Ingresses" })).toHaveClass(
        /active/,
    );
});

test("creates a ConfigMap from the tab-aware Create dialog", async ({
    page,
}) => {
    await page.goto("/");

    // Events and Nodes are not user-creatable: no Create button there.
    await page.getByRole("button", { name: "Nodes" }).click();
    await expect(page.getByRole("button", { name: "+ Add" })).toBeHidden();

    await page.getByRole("button", { name: "ConfigMaps" }).click();
    await page.getByRole("button", { name: "+ Add" }).click();

    await expect(page.getByText("New ConfigMap")).toBeVisible();
    // The editor is seeded with a ConfigMap skeleton and targets the active
    // context/namespace.
    const yaml = page.locator(".create-yaml");
    await expect(yaml).toHaveValue(/kind: ConfigMap/);
    // The namespace dropdown is seeded with the active namespace and offers
    // the cluster's other namespaces.
    const nsSelect = page
        .locator(".create-dialog")
        .getByRole("combobox", { name: "Namespace" });
    await expect(nsSelect).toHaveValue("prod");
    await nsSelect.selectOption("default");

    await page.getByRole("button", { name: "Create ConfigMap" }).click();
    await expect(page.getByText("New ConfigMap")).toBeHidden();

    await expect
        .poll(async () => page.evaluate(() => window.__nereidaE2E_CALLS))
        .toEqual(
            expect.arrayContaining([
                expect.objectContaining({
                    name: "CreateResourceYAML",
                    args: [
                        "dev",
                        "configmap",
                        "default",
                        expect.stringContaining("kind: ConfigMap"),
                    ],
                }),
            ]),
        );
});

test("triggers and suspends a CronJob through confirmation dialogs", async ({
    page,
}) => {
    await page.goto("/");

    await page.getByRole("button", { name: "CronJobs" }).click();
    await expect(page.getByText("nightly", { exact: true })).toBeVisible();

    await hoverResourceName(page, "nightly");
    await page.getByLabel("Trigger CronJob now").click();
    await page.getByRole("button", { name: "Trigger", exact: true }).click();

    await expect(page.getByText("nightly", { exact: true })).toBeVisible();
    await hoverResourceName(page, "nightly");
    await page.getByLabel("Suspend CronJob").click();
    await page.getByRole("button", { name: "Suspend", exact: true }).click();

    await expect
        .poll(async () => page.evaluate(() => window.__nereidaE2E_CALLS))
        .toEqual(
            expect.arrayContaining([
                expect.objectContaining({
                    name: "TriggerCronJob",
                    args: ["dev", "prod", "nightly", "cron-uid"],
                }),
                expect.objectContaining({
                    name: "SetCronJobSuspended",
                    args: ["dev", "prod", "nightly", "cron-uid", true],
                }),
            ]),
        );
});

test("selects init-container logs and controls tail and since windows", async ({
    page,
}) => {
    await page.goto("/");

    await hoverResourceName(page, "web-abc");
    await page.getByLabel("View logs").first().click();

    await page.getByLabel("Container").selectOption("migrate");
    await page.getByLabel("Tail", { exact: true }).selectOption("1000");
    await page.getByLabel("Since", { exact: true }).selectOption("900");

    await expect
        .poll(async () => page.evaluate(() => window.__nereidaE2E_CALLS))
        .toEqual(
            expect.arrayContaining([
                expect.objectContaining({
                    name: "GetPodLogContainers",
                    args: ["dev", "prod", "web-abc"],
                }),
                expect.objectContaining({
                    name: "StartPodLogs",
                    args: [
                        "dev",
                        "prod",
                        "web-abc",
                        "pod-uid-1",
                        "migrate",
                        false,
                        false,
                        1000,
                        900,
                    ],
                }),
            ]),
        );
});

test("opens the assistant, saves a key, and sends a prompt", async ({
    page,
}) => {
    await page.goto("/");
    await expect(page.getByText("web-abc")).toBeVisible();

    await page.getByRole("button", { name: /Assistant/ }).click();

    // API engine without a key → setup screen first.
    await expect(page.getByText(/needs an Anthropic API key/)).toBeVisible();

    // CLI engines use their existing login and need no in-app key.
    const engine = page.getByLabel("Engine");
    await engine.selectOption("claude-code");
    await expect(page.getByText(/Ask about your clusters/)).toBeVisible();
    await engine.selectOption("codex");
    await expect(page.getByText(/Ask about your clusters/)).toBeVisible();
    await engine.selectOption("api");
    await expect(page.getByText(/needs an Anthropic API key/)).toBeVisible();

    await page.getByPlaceholder("sk-ant-…").fill("sk-ant-test");
    await page.getByRole("button", { name: "Use key" }).click();

    // Configured → empty-transcript hint and composer appear.
    await expect(page.getByText(/Ask about your clusters/)).toBeVisible();
    const composer = page.getByPlaceholder(/crashlooping/);
    await composer.fill("why is checkout failing?");
    await page.getByRole("button", { name: "Send", exact: true }).click();

    // The user message renders and the turn is running.
    await expect(page.getByText("why is checkout failing?")).toBeVisible();
    await expect(page.getByText("working…")).toBeVisible();
    await page.getByRole("button", { name: "Stop", exact: true }).click();
    await expect(
        page.getByRole("button", { name: "Send", exact: true }),
    ).toBeVisible();

    await expect
        .poll(async () => page.evaluate(() => window.__nereidaE2E_CALLS))
        .toEqual(
            expect.arrayContaining([
                expect.objectContaining({
                    name: "SetAssistantEngine",
                    args: ["claude-code"],
                }),
                expect.objectContaining({
                    name: "SetAssistantEngine",
                    args: ["codex"],
                }),
                expect.objectContaining({
                    name: "SetAssistantAPIKey",
                    args: ["sk-ant-test"],
                }),
                expect.objectContaining({
                    name: "AssistantSend",
                    args: ["why is checkout failing?"],
                }),
                expect.objectContaining({
                    name: "StopStream",
                    args: ["assistant-1"],
                }),
            ]),
        );
});
