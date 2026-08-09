import {
    cleanup,
    fireEvent,
    render,
    screen,
    waitFor,
    within,
} from "@testing-library/svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import App from "../App.svelte";
import ConfigMapTable from "./ConfigMapTable.svelte";
import DaemonSetTable from "./DaemonSetTable.svelte";
import DeploymentTable from "./DeploymentTable.svelte";
import DetailView from "./DetailView.svelte";
import EventTable from "./EventTable.svelte";
import ExecTerminal from "./ExecTerminal.svelte";
import JobTable from "./JobTable.svelte";
import LogViewer from "./LogViewer.svelte";
import Modal from "./Modal.svelte";
import NodeTable from "./NodeTable.svelte";
import PortForwardPanel from "./PortForwardPanel.svelte";
import PodTable from "./PodTable.svelte";
import SecretTable from "./SecretTable.svelte";
import ServiceTable from "./ServiceTable.svelte";
import StatefulSetTable from "./StatefulSetTable.svelte";
import StatusBadge from "./StatusBadge.svelte";

const wailsApi = vi.hoisted(() => ({
    AckSubscribed: vi.fn(),
    ApplyResourceYAML: vi.fn(),
    AWSKeycloakLogin: vi.fn(),
    AWSKeycloakChooseRole: vi.fn(),
    AWSKeycloakSavedPassword: vi.fn(),
    AWSKeycloakForgetPassword: vi.fn(),
    AWSDiscoverClustersForKeycloak: vi.fn(),
    AWSConnectKeycloakClusters: vi.fn(),
    AWSDisconnectKeycloak: vi.fn(),
    AWSListProfiles: vi.fn(),
    DeleteConfigMap: vi.fn(),
    DeleteCronJob: vi.fn(),
    DeleteDaemonSet: vi.fn(),
    DeleteDeployment: vi.fn(),
    DeleteHorizontalPodAutoscaler: vi.fn(),
    DeleteIngress: vi.fn(),
    DeleteJob: vi.fn(),
    DeletePersistentVolumeClaim: vi.fn(),
    DeletePod: vi.fn(),
    DeleteSecret: vi.fn(),
    DeleteService: vi.fn(),
    DeleteStatefulSet: vi.fn(),
    DisconnectContexts: vi.fn(),
    DrainNode: vi.fn(),
    GetDaemonSetRevisions: vi.fn(),
    GetStatefulSetRevisions: vi.fn(),
    RollbackDaemonSet: vi.fn(),
    RollbackStatefulSet: vi.fn(),
    SetJobSuspended: vi.fn(),
    GetConfigMaps: vi.fn(),
    GetConfigMapYAML: vi.fn(),
    GetContexts: vi.fn(),
    GetCronJobs: vi.fn(),
    GetCronJobYAML: vi.fn(),
    GetDaemonSets: vi.fn(),
    GetDaemonSetYAML: vi.fn(),
    GetDefaultNamespace: vi.fn(),
    GetDeploymentRevisions: vi.fn(),
    GetDeploymentYAML: vi.fn(),
    GetDeployments: vi.fn(),
    GetEventFeed: vi.fn(),
    GetEvents: vi.fn(),
    GetJobs: vi.fn(),
    GetJobYAML: vi.fn(),
    GetHPAYAML: vi.fn(),
    GetHorizontalPodAutoscalers: vi.fn(),
    GetIngresses: vi.fn(),
    GetIngressYAML: vi.fn(),
    GetNamespaces: vi.fn(),
    GetNodes: vi.fn(),
    GetNodeMetrics: vi.fn(),
    GetNodeYAML: vi.fn(),
    GetPodMetrics: vi.fn(),
    GetPodContainers: vi.fn(),
    GetPodLogContainers: vi.fn(),
    GetPodResources: vi.fn(),
    GetPodRolloutHistory: vi.fn(),
    GetPodPorts: vi.fn(),
    GetPodYAML: vi.fn(),
    GetPods: vi.fn(),
    GetPVCYAML: vi.fn(),
    GetPersistentVolumeClaims: vi.fn(),
    GetSecrets: vi.fn(),
    GetSecretYAML: vi.fn(),
    GetSecretYAMLUnredacted: vi.fn(),
    GetServices: vi.fn(),
    GetServiceEndpoints: vi.fn(),
    GetServiceYAML: vi.fn(),
    GetStatefulSets: vi.fn(),
    GetStatefulSetYAML: vi.fn(),
    ResizeExec: vi.fn(),
    RestartDaemonSet: vi.fn(),
    RestartDeployment: vi.fn(),
    RestartStatefulSet: vi.fn(),
    RollbackDeployment: vi.fn(),
    ScaleDeployment: vi.fn(),
    ScaleStatefulSet: vi.fn(),
    SetCronJobSuspended: vi.fn(),
    SetDeploymentPaused: vi.fn(),
    SetNodeUnschedulable: vi.fn(),
    SaveLogs: vi.fn(),
    SendExecInput: vi.fn(),
    StartAggregatedLogs: vi.fn(),
    StartExec: vi.fn(),
    StartPodLogs: vi.fn(),
    StartPortForward: vi.fn(),
    StopStream: vi.fn(),
    TriggerCronJob: vi.fn(),
}));

const runtimeApi = vi.hoisted(() => ({
    EventsOn: vi.fn(),
}));

const terminalApi = vi.hoisted(() => ({
    instances: [],
    Terminal: vi.fn().mockImplementation(function Terminal() {
        this.cols = 120;
        this.rows = 32;
        this.loadAddon = vi.fn();
        this.open = vi.fn();
        this.onData = vi.fn((handler) => {
            this.dataHandler = handler;
            return { dispose: vi.fn() };
        });
        this.write = vi.fn();
        this.dispose = vi.fn();
        terminalApi.instances.push(this);
    }),
    FitAddon: vi.fn().mockImplementation(function FitAddon() {
        this.fit = vi.fn();
    }),
}));

vi.mock("../../wailsjs/go/main/App", () => wailsApi);
vi.mock("../../wailsjs/runtime/runtime", () => runtimeApi);
vi.mock("@xterm/xterm", () => ({ Terminal: terminalApi.Terminal }));
vi.mock("@xterm/addon-fit", () => ({ FitAddon: terminalApi.FitAddon }));
vi.mock("@xterm/xterm/css/xterm.css", () => ({}));

afterEach(() => {
    cleanup();
    vi.clearAllMocks();
    terminalApi.instances.length = 0;
    // App persists view/context/namespace selections; drop them so a tab
    // switch in one test can't change what the next test's App restores.
    window.localStorage.clear();
});

// Merged list calls return { items, errors }; this helper keeps the mocks terse.
const result = (items = []) => ({ items, errors: [] });

beforeEach(() => {
    wailsApi.ApplyResourceYAML.mockResolvedValue(undefined);
    wailsApi.DeleteDeployment.mockResolvedValue(undefined);
    wailsApi.DeleteJob.mockResolvedValue(undefined);
    wailsApi.DeletePod.mockResolvedValue(undefined);
    wailsApi.GetConfigMaps.mockResolvedValue(result());
    wailsApi.GetContexts.mockResolvedValue([
        {
            name: "dev",
            cluster: "dev-cluster",
            namespace: "prod",
            current: true,
        },
        {
            name: "staging",
            cluster: "staging-cluster",
            namespace: "default",
            current: false,
        },
    ]);
    wailsApi.GetDefaultNamespace.mockResolvedValue("prod");
    wailsApi.GetPodContainers.mockResolvedValue(["app"]);
    wailsApi.GetPodLogContainers.mockResolvedValue([
        { name: "app", kind: "container" },
    ]);
    wailsApi.GetPodPorts.mockResolvedValue([
        { container: "app", name: "http", port: 8080, protocol: "TCP" },
    ]);
    wailsApi.StartPodLogs.mockResolvedValue("logs-1");
    wailsApi.StartAggregatedLogs.mockResolvedValue("agglogs-1");
    wailsApi.StartExec.mockResolvedValue("exec-1");
    wailsApi.StartPortForward.mockResolvedValue({
        id: "pf-1",
        address: "127.0.0.1",
        localPort: 8080,
        podPort: 8080,
        url: "http://127.0.0.1:8080",
    });
    wailsApi.GetDeployments.mockResolvedValue(result());
    wailsApi.GetJobs.mockResolvedValue(result());
    wailsApi.GetCronJobs.mockResolvedValue(result());
    wailsApi.GetPersistentVolumeClaims.mockResolvedValue(result());
    wailsApi.GetIngresses.mockResolvedValue(result());
    wailsApi.GetHorizontalPodAutoscalers.mockResolvedValue(result());
    wailsApi.GetEventFeed.mockResolvedValue(result());
    wailsApi.GetEvents.mockResolvedValue([]);
    wailsApi.GetNamespaces.mockResolvedValue(result(["default", "prod"]));
    wailsApi.GetPodYAML.mockResolvedValue(
        "kind: Pod\nmetadata:\n  name: web\n",
    );
    wailsApi.GetDeploymentYAML.mockResolvedValue(
        "kind: Deployment\nmetadata:\n  name: web\n",
    );
    wailsApi.GetJobYAML.mockResolvedValue(
        "kind: Job\nmetadata:\n  name: backup\n",
    );
    wailsApi.GetCronJobYAML.mockResolvedValue(
        "kind: CronJob\nmetadata:\n  name: nightly\n",
    );
    wailsApi.GetPVCYAML.mockResolvedValue(
        "kind: PersistentVolumeClaim\nmetadata:\n  name: data\n",
    );
    wailsApi.GetIngressYAML.mockResolvedValue(
        "kind: Ingress\nmetadata:\n  name: web\n",
    );
    wailsApi.GetHPAYAML.mockResolvedValue(
        "kind: HorizontalPodAutoscaler\nmetadata:\n  name: api\n",
    );
    wailsApi.GetPods.mockResolvedValue(result());
    wailsApi.GetSecrets.mockResolvedValue(result());
    wailsApi.GetServices.mockResolvedValue(result());
    wailsApi.GetStatefulSets.mockResolvedValue(result());
    wailsApi.GetDaemonSets.mockResolvedValue(result());
    wailsApi.GetNodes.mockResolvedValue(result());
    wailsApi.GetNodeMetrics.mockResolvedValue(result());
    wailsApi.GetPodMetrics.mockResolvedValue(result());
    wailsApi.SetCronJobSuspended.mockResolvedValue(undefined);
    wailsApi.SetDeploymentPaused.mockResolvedValue(undefined);
    wailsApi.SetNodeUnschedulable.mockResolvedValue(undefined);
    wailsApi.TriggerCronJob.mockResolvedValue("nightly-manual-abcde");
    wailsApi.GetPodResources.mockResolvedValue([]);
    wailsApi.GetPodRolloutHistory.mockResolvedValue({
        workloadKind: "",
        workloadName: "",
        revisions: [],
    });
    wailsApi.GetNodeYAML.mockResolvedValue(
        "kind: Node\nmetadata:\n  name: worker-1\n",
    );
    wailsApi.GetServiceEndpoints.mockResolvedValue([]);
    wailsApi.GetStatefulSetYAML.mockResolvedValue(
        "kind: StatefulSet\nmetadata:\n  name: db\n",
    );
    wailsApi.GetDaemonSetYAML.mockResolvedValue(
        "kind: DaemonSet\nmetadata:\n  name: agent\n",
    );
    wailsApi.GetConfigMapYAML.mockResolvedValue(
        "kind: ConfigMap\nmetadata:\n  name: settings\n",
    );
    wailsApi.GetServiceYAML.mockResolvedValue(
        "kind: Service\nmetadata:\n  name: api\n",
    );
    wailsApi.GetSecretYAML.mockResolvedValue(
        "kind: Secret\ndata:\n  tls.crt: <redacted>\n",
    );
    wailsApi.DeleteStatefulSet.mockResolvedValue(undefined);
    wailsApi.RestartDeployment.mockResolvedValue(undefined);
    wailsApi.RestartStatefulSet.mockResolvedValue(undefined);
    wailsApi.RestartDaemonSet.mockResolvedValue(undefined);
    wailsApi.RollbackDeployment.mockResolvedValue(undefined);
    wailsApi.GetDeploymentRevisions.mockResolvedValue([]);
    wailsApi.RollbackStatefulSet.mockResolvedValue(undefined);
    wailsApi.GetStatefulSetRevisions.mockResolvedValue([]);
    wailsApi.RollbackDaemonSet.mockResolvedValue(undefined);
    wailsApi.GetDaemonSetRevisions.mockResolvedValue([]);
    wailsApi.DrainNode.mockResolvedValue({
        evicted: 0,
        skipped: 0,
        failures: [],
    });
    wailsApi.ScaleDeployment.mockResolvedValue(undefined);
    wailsApi.ScaleStatefulSet.mockResolvedValue(undefined);
    runtimeApi.EventsOn.mockReturnValue(vi.fn());
});

describe("app orchestration", () => {
    it("loads the default namespace, renders pods, and filters rows from search input", async () => {
        wailsApi.GetPods.mockResolvedValue(
            result([
                {
                    name: "web-abc",
                    namespace: "prod",
                    uid: "pod-uid-1",
                    ready: "1/1",
                    status: "Running",
                    restarts: 0,
                    age: "5m",
                    podIP: "10.0.0.12",
                    nodeName: "worker-1",
                },
                {
                    name: "worker-xyz",
                    namespace: "prod",
                    uid: "pod-uid-2",
                    ready: "1/1",
                    status: "Running",
                    restarts: 0,
                    age: "8m",
                    podIP: "10.0.0.13",
                    nodeName: "worker-2",
                },
            ]),
        );

        render(App);

        await waitFor(() =>
            expect(wailsApi.GetPods).toHaveBeenCalledWith(["dev"], "prod"),
        );
        expect(await screen.findByText("web-abc")).toBeInTheDocument();
        expect(screen.getByText("worker-xyz")).toBeInTheDocument();

        await fireEvent.input(screen.getByPlaceholderText(/Search pods/), {
            target: { value: "web" },
        });

        expect(screen.getByText("web-abc")).toBeInTheDocument();
        expect(screen.queryByText("worker-xyz")).not.toBeInTheDocument();
    });

    it("fetches deployments on tab switch and can restart a deployment", async () => {
        const deployment = {
            name: "api",
            namespace: "prod",
            uid: "dep-uid",
            ready: "2/2",
            upToDate: 2,
            available: 2,
            replicas: 2,
            age: "1d",
            image: "example/api:v1",
            context: "dev",
            cluster: "dev-cluster",
        };
        wailsApi.GetDeployments.mockResolvedValue(result([deployment]));

        render(App);

        await waitFor(() =>
            expect(wailsApi.GetPods).toHaveBeenCalledWith(["dev"], "prod"),
        );
        await fireEvent.click(
            screen.getByRole("button", { name: "Deployments" }),
        );

        await waitFor(() =>
            expect(wailsApi.GetDeployments).toHaveBeenCalledWith(
                ["dev"],
                "prod",
            ),
        );
        expect(await screen.findByText("api")).toBeInTheDocument();

        await fireEvent.click(screen.getByLabelText("Rollout restart"));

        // Restart is confirmation-gated now: a dialog opens and only Confirm calls the API.
        expect(wailsApi.RestartDeployment).not.toHaveBeenCalled();
        await fireEvent.click(screen.getByRole("button", { name: "Restart" }));

        expect(wailsApi.RestartDeployment).toHaveBeenCalledWith(
            "dev",
            "prod",
            "api",
            "dep-uid",
        );
        await waitFor(() =>
            expect(wailsApi.GetDeployments).toHaveBeenCalledTimes(2),
        );
    });

    it("switches resource tabs with arrow keys and wraps at the ends", async () => {
        render(App);

        await waitFor(() =>
            expect(wailsApi.GetPods).toHaveBeenCalledWith(["dev"], "prod"),
        );

        const pods = screen.getByRole("button", { name: "Pods" });
        pods.focus();
        await fireEvent.keyDown(pods, { key: "ArrowRight" });

        const deployments = screen.getByRole("button", { name: "Deployments" });
        expect(deployments).toHaveFocus();
        expect(deployments).toHaveAttribute("aria-pressed", "true");
        await waitFor(() =>
            expect(wailsApi.GetDeployments).toHaveBeenCalledWith(
                ["dev"],
                "prod",
            ),
        );

        await fireEvent.keyDown(deployments, { key: "Home" });
        expect(pods).toHaveFocus();

        await fireEvent.keyDown(pods, { key: "ArrowLeft" });
        const nodes = screen.getByRole("button", { name: "Nodes" });
        expect(nodes).toHaveFocus();
        expect(nodes).toHaveAttribute("aria-pressed", "true");
        await waitFor(() =>
            expect(wailsApi.GetNodes).toHaveBeenCalledWith(["dev"]),
        );

        await fireEvent.keyDown(nodes, { key: "End" });
        expect(nodes).toHaveFocus();
    });

    it("lists Jobs and opens aggregated logs for the selected Job", async () => {
        const job = {
            name: "backup",
            namespace: "prod",
            uid: "job-uid",
            status: "Failed",
            completions: "0/1",
            duration: "2m",
            age: "5m",
            context: "dev",
            cluster: "dev-cluster",
        };
        wailsApi.GetJobs.mockResolvedValue(result([job]));

        render(App);

        await waitFor(() =>
            expect(wailsApi.GetPods).toHaveBeenCalledWith(["dev"], "prod"),
        );
        await fireEvent.click(screen.getByRole("button", { name: "Jobs" }));

        await waitFor(() =>
            expect(wailsApi.GetJobs).toHaveBeenCalledWith(["dev"], "prod"),
        );
        expect(await screen.findByText("backup")).toBeInTheDocument();
        expect(screen.getByText("Failed")).toHaveClass("badge-failed");

        await fireEvent.click(screen.getByLabelText("Logs (all pods)"));
        await waitFor(() =>
            expect(wailsApi.StartAggregatedLogs).toHaveBeenCalledWith(
                "dev",
                "job",
                "prod",
                "backup",
                false,
                false,
                200,
                0,
            ),
        );
    });

    it("triggers and suspends a CronJob through the shared confirmation flow", async () => {
        const cronjob = {
            name: "nightly",
            namespace: "prod",
            uid: "cron-uid",
            schedule: "0 2 * * *",
            suspend: false,
            active: 0,
            lastSchedule: "22h",
            age: "30d",
            context: "dev",
            cluster: "dev-cluster",
        };
        wailsApi.GetCronJobs.mockResolvedValue(result([cronjob]));

        render(App);
        await waitFor(() =>
            expect(wailsApi.GetPods).toHaveBeenCalledWith(["dev"], "prod"),
        );
        await fireEvent.click(screen.getByRole("button", { name: "CronJobs" }));
        expect(await screen.findByText("nightly")).toBeInTheDocument();

        await fireEvent.click(screen.getByLabelText("Trigger CronJob now"));
        await fireEvent.click(
            screen.getByRole("button", { name: "Trigger", exact: true }),
        );
        expect(wailsApi.TriggerCronJob).toHaveBeenCalledWith(
            "dev",
            "prod",
            "nightly",
            "cron-uid",
        );

        await screen.findByText("nightly");
        await fireEvent.click(screen.getByLabelText("Suspend CronJob"));
        await fireEvent.click(
            screen.getByRole("button", { name: "Suspend", exact: true }),
        );
        expect(wailsApi.SetCronJobSuspended).toHaveBeenCalledWith(
            "dev",
            "prod",
            "nightly",
            "cron-uid",
            true,
        );
    });

    it("rolls back a deployment to a revision picked from history", async () => {
        const deployment = {
            name: "api",
            namespace: "prod",
            uid: "dep-uid",
            ready: "2/2",
            upToDate: 2,
            available: 2,
            replicas: 2,
            age: "1d",
            image: "example/api:v3",
            context: "dev",
            cluster: "dev-cluster",
        };
        wailsApi.GetDeployments.mockResolvedValue(result([deployment]));
        wailsApi.GetDeploymentRevisions.mockResolvedValue([
            {
                revision: 3,
                image: "example/api:v3",
                podTemplateHash: "aaa111",
                age: "1d",
                changeCause: "",
                current: true,
            },
            {
                revision: 2,
                image: "example/api:v2",
                podTemplateHash: "bbb222",
                age: "2d",
                changeCause: "",
                current: false,
            },
            {
                revision: 1,
                image: "example/api:v1",
                podTemplateHash: "ccc333",
                age: "3d",
                changeCause: "",
                current: false,
            },
        ]);

        render(App);
        await waitFor(() =>
            expect(wailsApi.GetPods).toHaveBeenCalledWith(["dev"], "prod"),
        );
        await fireEvent.click(
            screen.getByRole("button", { name: "Deployments" }),
        );
        expect(await screen.findByText("api")).toBeInTheDocument();

        // Opening the picker fetches the deployment's rollout history.
        await fireEvent.click(screen.getByLabelText("Roll back"));
        await waitFor(() =>
            expect(wailsApi.GetDeploymentRevisions).toHaveBeenCalledWith(
                "dev",
                "prod",
                "api",
            ),
        );
        expect(await screen.findByText("example/api:v1")).toBeInTheDocument();
        // Selection is gated: nothing is rolled back until the user confirms.
        expect(wailsApi.RollbackDeployment).not.toHaveBeenCalled();

        // Scope queries to the dialog so the submit button isn't confused with the row's "Roll back" icon button behind it.
        const dialog = screen.getByRole("dialog");

        // The current revision (#3) is selectable.
        const currentRadio = within(dialog).getByDisplayValue("3");
        expect(currentRadio).not.toBeDisabled();
        await fireEvent.click(currentRadio);
        expect(
            within(dialog).getByRole("button", { name: "Roll back" }),
        ).toBeDisabled();

        // Pick revision 1, then roll back.
        await fireEvent.click(within(dialog).getByDisplayValue("1"));
        await fireEvent.click(
            within(dialog).getByRole("button", { name: "Roll back" }),
        );

        expect(wailsApi.RollbackDeployment).toHaveBeenCalledWith(
            "dev",
            "prod",
            "api",
            "dep-uid",
            1,
        );
        await waitFor(() =>
            expect(wailsApi.GetDeployments).toHaveBeenCalledTimes(2),
        );
    });

    it("rolls back a StatefulSet via the shared revision picker", async () => {
        wailsApi.GetStatefulSets.mockResolvedValue(
            result([
                {
                    name: "db",
                    namespace: "prod",
                    uid: "sts-uid",
                    ready: "3/3",
                    age: "1d",
                    image: "pg:v2",
                    context: "dev",
                    cluster: "dev-cluster",
                },
            ]),
        );
        wailsApi.GetStatefulSetRevisions.mockResolvedValue([
            {
                revision: 2,
                image: "pg:v2",
                podTemplateHash: "h2",
                age: "1d",
                changeCause: "",
                current: true,
            },
            {
                revision: 1,
                image: "pg:v1",
                podTemplateHash: "h1",
                age: "2d",
                changeCause: "",
                current: false,
            },
        ]);

        render(App);
        await waitFor(() =>
            expect(wailsApi.GetPods).toHaveBeenCalledWith(["dev"], "prod"),
        );
        await fireEvent.click(
            screen.getByRole("button", { name: "StatefulSets" }),
        );
        expect(await screen.findByText("db")).toBeInTheDocument();

        // The picker pulls StatefulSet history (ControllerRevisions), not Deployment history.
        await fireEvent.click(screen.getByLabelText("Roll back"));
        await waitFor(() =>
            expect(wailsApi.GetStatefulSetRevisions).toHaveBeenCalledWith(
                "dev",
                "prod",
                "db",
            ),
        );
        expect(wailsApi.GetDeploymentRevisions).not.toHaveBeenCalled();
        expect(await screen.findByText("pg:v1")).toBeInTheDocument();

        const dialog = screen.getByRole("dialog");
        await fireEvent.click(within(dialog).getByDisplayValue("1"));
        await fireEvent.click(
            within(dialog).getByRole("button", { name: "Roll back" }),
        );

        expect(wailsApi.RollbackStatefulSet).toHaveBeenCalledWith(
            "dev",
            "prod",
            "db",
            "sts-uid",
            1,
        );
        await waitFor(() =>
            expect(wailsApi.GetStatefulSets).toHaveBeenCalledTimes(2),
        );
    });

    it("drains a node through the shared confirmation flow", async () => {
        wailsApi.GetNodes.mockResolvedValue(
            result([
                {
                    name: "worker-1",
                    status: "Ready",
                    roles: "worker",
                    version: "v1.29.2",
                    internalIP: "10.0.0.5",
                    osImage: "Ubuntu 22.04",
                    kernelVersion: "5.15.0",
                    containerRuntime: "containerd://1.7.0",
                    age: "3h",
                    uid: "node-uid",
                    context: "dev",
                    cluster: "dev-cluster",
                },
            ]),
        );
        wailsApi.DrainNode.mockResolvedValue({
            evicted: 4,
            skipped: 2,
            failures: [],
        });

        render(App);
        await waitFor(() =>
            expect(wailsApi.GetPods).toHaveBeenCalledWith(["dev"], "prod"),
        );
        await fireEvent.click(screen.getByRole("button", { name: "Nodes" }));
        expect(await screen.findByText("worker-1")).toBeInTheDocument();

        // Drain is gated behind the confirmation dialog — nothing runs on the icon click.
        await fireEvent.click(screen.getByLabelText("Drain node"));
        expect(wailsApi.DrainNode).not.toHaveBeenCalled();

        const dialog = screen.getByRole("dialog");
        await fireEvent.click(
            within(dialog).getByRole("button", { name: "Drain" }),
        );

        expect(wailsApi.DrainNode).toHaveBeenCalledWith(
            "dev",
            "worker-1",
            "node-uid",
        );
        await waitFor(() => expect(wailsApi.GetNodes).toHaveBeenCalledTimes(2));
    });

    it("never shows the previous tab's rows while switching to a slow-loading view", async () => {
        wailsApi.GetPods.mockResolvedValue(
            result([
                {
                    name: "web-abc",
                    namespace: "prod",
                    uid: "u",
                    ready: "1/1",
                    status: "Running",
                    restarts: 0,
                    age: "5m",
                    podIP: "10.0.0.1",
                    nodeName: "n1",
                    context: "dev",
                    cluster: "dev-cluster",
                },
            ]),
        );
        // Events resolves only when we say so, simulating a slow cluster.
        let resolveEvents;
        wailsApi.GetEventFeed.mockImplementation(
            () =>
                new Promise((r) => {
                    resolveEvents = r;
                }),
        );

        render(App);
        expect(await screen.findByText("web-abc")).toBeInTheDocument();

        await fireEvent.click(screen.getByRole("button", { name: "Events" }));

        // While the events fetch is still in flight, the events tab must show its loading state.
        await waitFor(() =>
            expect(screen.getByText(/Fetching events/i)).toBeInTheDocument(),
        );
        expect(screen.queryByText("web-abc")).not.toBeInTheDocument();

        resolveEvents(
            result([
                {
                    type: "Warning",
                    reason: "BackOff",
                    object: "Pod/web",
                    namespace: "prod",
                    age: "5s",
                    count: 2,
                    message: "x",
                },
            ]),
        );
        expect(await screen.findByText("BackOff")).toBeInTheDocument();
        expect(screen.queryByText("web-abc")).not.toBeInTheDocument();
    });

    it("opens the events feed across all namespaces by default", async () => {
        wailsApi.GetEventFeed.mockResolvedValue(
            result([
                {
                    type: "Warning",
                    reason: "BackOff",
                    object: "Pod/web",
                    namespace: "prod",
                    age: "5s",
                    count: 2,
                    message: "Back-off restarting failed container",
                },
                {
                    type: "Normal",
                    reason: "Scheduled",
                    object: "Pod/job",
                    namespace: "default",
                    age: "20s",
                    count: 1,
                    message: "Successfully assigned default/job",
                },
            ]),
        );

        render(App);

        await waitFor(() =>
            expect(wailsApi.GetPods).toHaveBeenCalledWith(["dev"], "prod"),
        );
        await fireEvent.click(screen.getByRole("button", { name: "Events" }));

        await waitFor(() =>
            expect(wailsApi.GetEventFeed).toHaveBeenCalledWith(["dev"], ""),
        );
        expect(await screen.findByText("BackOff")).toBeInTheDocument();
        expect(screen.getByText("Scheduled")).toBeInTheDocument();
    });

    it("lists cluster-scoped nodes on tab switch without a namespace argument", async () => {
        wailsApi.GetNodes.mockResolvedValue(
            result([
                {
                    name: "worker-1",
                    status: "Ready",
                    roles: "worker",
                    version: "v1.29.2",
                    internalIP: "10.0.0.5",
                    osImage: "Ubuntu 22.04",
                    kernelVersion: "5.15.0",
                    containerRuntime: "containerd://1.7.0",
                    age: "3h",
                    context: "dev",
                    cluster: "dev-cluster",
                },
            ]),
        );

        render(App);

        await waitFor(() =>
            expect(wailsApi.GetPods).toHaveBeenCalledWith(["dev"], "prod"),
        );
        await fireEvent.click(screen.getByRole("button", { name: "Nodes" }));

        // Nodes are cluster-scoped: GetNodes takes only the context set.
        await waitFor(() =>
            expect(wailsApi.GetNodes).toHaveBeenCalledWith(["dev"]),
        );
        expect(await screen.findByText("worker-1")).toBeInTheDocument();
        expect(screen.getByText("v1.29.2")).toBeInTheDocument();
    });

    it("merges an additional context into the view and shows a CLUSTER column", async () => {
        wailsApi.GetPods.mockResolvedValueOnce(result()).mockResolvedValue(
            result([
                {
                    name: "api-staging",
                    namespace: "default",
                    uid: "pod-uid-staging",
                    ready: "1/1",
                    status: "Running",
                    restarts: 0,
                    age: "1m",
                    podIP: "10.1.0.12",
                    nodeName: "staging-worker",
                    context: "staging",
                    cluster: "staging-cluster",
                },
            ]),
        );

        render(App);

        // Opens on the current context only.
        await waitFor(() =>
            expect(wailsApi.GetPods).toHaveBeenCalledWith(["dev"], "prod"),
        );

        // Open the picker and tick the second context to merge it in.
        await fireEvent.click(screen.getByText(/Contexts:/));
        await fireEvent.click(
            screen.getByRole("checkbox", { name: /staging/ }),
        );

        await waitFor(() =>
            expect(wailsApi.GetPods).toHaveBeenCalledWith(
                ["dev", "staging"],
                "prod",
            ),
        );
        expect(await screen.findByText("api-staging")).toBeInTheDocument();
        // The CLUSTER column only appears once more than one context is merged.
        expect(screen.getByText("Cluster")).toBeInTheDocument();
        expect(screen.getByText("staging-cluster")).toBeInTheDocument();
    });

    it("scales a deployment through the scale dialog", async () => {
        wailsApi.GetDeployments.mockResolvedValue(
            result([
                {
                    name: "api",
                    namespace: "prod",
                    uid: "dep-uid",
                    ready: "2/2",
                    upToDate: 2,
                    available: 2,
                    replicas: 2,
                    age: "1d",
                    image: "example/api:v1",
                    context: "dev",
                    cluster: "dev-cluster",
                },
            ]),
        );

        render(App);

        await waitFor(() =>
            expect(wailsApi.GetPods).toHaveBeenCalledWith(["dev"], "prod"),
        );
        await fireEvent.click(
            screen.getByRole("button", { name: "Deployments" }),
        );
        expect(await screen.findByText("api")).toBeInTheDocument();

        await fireEvent.click(screen.getByLabelText("Scale"));
        const replicas = screen.getByLabelText("Replicas");
        await fireEvent.input(replicas, { target: { value: "4" } });
        await fireEvent.click(screen.getByRole("button", { name: "Apply" }));

        expect(wailsApi.ScaleDeployment).toHaveBeenCalledWith(
            "dev",
            "prod",
            "api",
            "dep-uid",
            4,
        );
        await waitFor(() =>
            expect(
                screen.queryByText("Scale · prod/api"),
            ).not.toBeInTheDocument(),
        );
    });

    it("refuses to scale when the replicas field is cleared (empty must not mean 0)", async () => {
        // An emptied number input binds null.
        wailsApi.GetDeployments.mockResolvedValue(
            result([
                {
                    name: "api",
                    namespace: "prod",
                    uid: "dep-uid",
                    ready: "2/2",
                    upToDate: 2,
                    available: 2,
                    replicas: 2,
                    age: "1d",
                    image: "example/api:v1",
                    context: "dev",
                    cluster: "dev-cluster",
                },
            ]),
        );

        render(App);

        await waitFor(() =>
            expect(wailsApi.GetPods).toHaveBeenCalledWith(["dev"], "prod"),
        );
        await fireEvent.click(
            screen.getByRole("button", { name: "Deployments" }),
        );
        expect(await screen.findByText("api")).toBeInTheDocument();

        await fireEvent.click(screen.getByLabelText("Scale"));
        const replicas = screen.getByLabelText("Replicas");

        await fireEvent.input(replicas, { target: { value: "" } });
        expect(screen.getByRole("button", { name: "Apply" })).toBeDisabled();
        expect(wailsApi.ScaleDeployment).not.toHaveBeenCalled();

        // An explicit 0 is a legitimate "stop the workload" and stays allowed.
        await fireEvent.input(replicas, { target: { value: "0" } });
        expect(
            screen.getByRole("button", { name: "Apply" }),
        ).not.toBeDisabled();
        await fireEvent.click(screen.getByRole("button", { name: "Apply" }));
        expect(wailsApi.ScaleDeployment).toHaveBeenCalledWith(
            "dev",
            "prod",
            "api",
            "dep-uid",
            0,
        );
    });

    it("carries the pod row UID into the log stream start (name-reuse guard)", async () => {
        wailsApi.GetPods.mockResolvedValue(
            result([
                {
                    name: "web-abc",
                    namespace: "prod",
                    uid: "pod-uid-1",
                    ready: "1/1",
                    status: "Running",
                    restarts: 0,
                    age: "5m",
                    podIP: "10.0.0.12",
                    nodeName: "worker-1",
                    context: "dev",
                    cluster: "dev-cluster",
                },
            ]),
        );

        render(App);

        expect(await screen.findByText("web-abc")).toBeInTheDocument();
        await fireEvent.click(screen.getByLabelText("View logs"));

        await waitFor(() =>
            expect(wailsApi.StartPodLogs).toHaveBeenCalledWith(
                "dev",
                "prod",
                "web-abc",
                "pod-uid-1",
                "app",
                false,
                false,
                500,
                0,
            ),
        );
    });

    it("confirms pod deletion before calling the Wails delete API", async () => {
        wailsApi.GetPods.mockResolvedValue(
            result([
                {
                    name: "web-abc",
                    namespace: "prod",
                    uid: "pod-uid",
                    ready: "1/1",
                    status: "Running",
                    restarts: 0,
                    age: "5m",
                    podIP: "10.0.0.12",
                    nodeName: "worker-1",
                    context: "dev",
                    cluster: "dev-cluster",
                },
            ]),
        );

        render(App);

        expect(await screen.findByText("web-abc")).toBeInTheDocument();
        await fireEvent.click(screen.getByLabelText("Delete pod"));

        expect(screen.getByText("Delete pod")).toBeInTheDocument();
        expect(wailsApi.DeletePod).not.toHaveBeenCalled();

        await fireEvent.click(screen.getByRole("button", { name: "Delete" }));

        expect(wailsApi.DeletePod).toHaveBeenCalledWith(
            "dev",
            "prod",
            "web-abc",
            "pod-uid",
        );
        await waitFor(() =>
            expect(screen.queryByText("Delete pod")).not.toBeInTheDocument(),
        );
    });

    it("recovers when a context appears in kubeconfig after launch (e.g. minikube start)", async () => {
        // App launches against an empty kubeconfig: no contexts, nothing selected.
        wailsApi.GetContexts.mockResolvedValue([]);

        render(App);

        // With nothing selected the merged fetch short-circuits.
        await waitFor(() => expect(wailsApi.GetContexts).toHaveBeenCalled());
        expect(wailsApi.GetPods).not.toHaveBeenCalled();

        // A cluster appears (minikube start re-adds its context).
        wailsApi.GetContexts.mockResolvedValue([
            {
                name: "dev",
                cluster: "dev-cluster",
                namespace: "prod",
                current: true,
            },
        ]);
        await fireEvent(document, new Event("visibilitychange"));

        await waitFor(() =>
            expect(wailsApi.GetPods).toHaveBeenCalledWith(["dev"], "prod"),
        );
    });
});

describe("resource tables", () => {
    it("renders pods and fires row action callbacks with the selected pod", async () => {
        const pod = {
            name: "web-abc",
            namespace: "default",
            uid: "pod-uid",
            ready: "1/1",
            status: "Running",
            restarts: 0,
            age: "5m",
            podIP: "10.0.0.12",
            nodeName: "worker-1",
        };
        const ondetails = vi.fn();
        const onlogs = vi.fn();
        const onexec = vi.fn();
        const onportforward = vi.fn();
        const ondelete = vi.fn();

        render(PodTable, {
            pods: [pod],
            ondetails,
            onlogs,
            onexec,
            onportforward,
            ondelete,
        });

        expect(screen.getByText("web-abc")).toBeInTheDocument();
        expect(screen.getByText("Running")).toHaveClass("badge-running");

        await fireEvent.click(screen.getByLabelText("Details"));
        await fireEvent.click(screen.getByLabelText("View logs"));
        await fireEvent.click(screen.getByLabelText("Exec shell"));
        await fireEvent.click(screen.getByLabelText("Port forward"));
        await fireEvent.click(screen.getByLabelText("Delete pod"));

        expect(ondetails).toHaveBeenCalledWith(pod);
        expect(onlogs).toHaveBeenCalledWith(pod);
        expect(onexec).toHaveBeenCalledWith(pod);
        expect(onportforward).toHaveBeenCalledWith(pod);
        expect(ondelete).toHaveBeenCalledWith(pod);
    });

    it("renders deployment rows and action callbacks", async () => {
        const dep = {
            name: "api",
            namespace: "prod",
            uid: "dep-uid",
            ready: "2/3",
            upToDate: 2,
            available: 1,
            replicas: 3,
            paused: false,
            age: "1d",
            image: "example/api:v1",
        };
        const ondetails = vi.fn();
        const onrestart = vi.fn();
        const onrollback = vi.fn();
        const onscale = vi.fn();
        const ontogglepause = vi.fn();
        const ondelete = vi.fn();

        render(DeploymentTable, {
            deployments: [dep],
            ondetails,
            onrestart,
            onrollback,
            onscale,
            ontogglepause,
            ondelete,
        });

        expect(screen.getByText("api")).toBeInTheDocument();
        expect(screen.getByText("example/api:v1")).toBeInTheDocument();

        await fireEvent.click(screen.getByLabelText("Details"));
        await fireEvent.click(screen.getByLabelText("Rollout restart"));
        await fireEvent.click(screen.getByLabelText("Roll back"));
        await fireEvent.click(screen.getByLabelText("Scale"));
        await fireEvent.click(screen.getByLabelText("Pause rollout"));
        await fireEvent.click(screen.getByLabelText("Delete deployment"));

        expect(ondetails).toHaveBeenCalledWith(dep);
        expect(onrestart).toHaveBeenCalledWith(dep);
        expect(onrollback).toHaveBeenCalledWith(dep);
        expect(onscale).toHaveBeenCalledWith(dep);
        expect(ontogglepause).toHaveBeenCalledWith(dep);
        expect(ondelete).toHaveBeenCalledWith(dep);
    });

    it("fires StatefulSet details, restart, scale, and delete callbacks", async () => {
        const st = {
            name: "db",
            namespace: "prod",
            ready: "2/2",
            replicas: 2,
            age: "4h",
            image: "postgres:16",
        };
        const ondetails = vi.fn();
        const onrestart = vi.fn();
        const onscale = vi.fn();
        const ondelete = vi.fn();

        render(StatefulSetTable, {
            statefulsets: [st],
            ondetails,
            onrestart,
            onscale,
            ondelete,
        });

        await fireEvent.click(screen.getByLabelText("Details"));
        await fireEvent.click(screen.getByLabelText("Rollout restart"));
        await fireEvent.click(screen.getByLabelText("Scale"));
        await fireEvent.click(screen.getByLabelText("Delete stateful set"));

        expect(ondetails).toHaveBeenCalledWith(st);
        expect(onrestart).toHaveBeenCalledWith(st);
        expect(onscale).toHaveBeenCalledWith(st);
        expect(ondelete).toHaveBeenCalledWith(st);
    });

    it("fires DaemonSet restart and ConfigMap details callbacks", async () => {
        const ds = {
            name: "agent",
            namespace: "prod",
            desired: 3,
            current: 3,
            ready: 2,
            upToDate: 3,
            available: 2,
            age: "6h",
            image: "fluentd:1.17",
        };
        const ondetails = vi.fn();
        const onrestart = vi.fn();
        render(DaemonSetTable, { daemonsets: [ds], ondetails, onrestart });
        await fireEvent.click(screen.getByLabelText("Details"));
        await fireEvent.click(screen.getByLabelText("Rollout restart"));
        expect(ondetails).toHaveBeenCalledWith(ds);
        expect(onrestart).toHaveBeenCalledWith(ds);
        cleanup();

        const cm = { name: "settings", namespace: "prod", keys: 3, age: "9m" };
        const oncmdetails = vi.fn();
        render(ConfigMapTable, { configmaps: [cm], ondetails: oncmdetails });
        await fireEvent.click(screen.getByLabelText("Details"));
        expect(oncmdetails).toHaveBeenCalledWith(cm);
        cleanup();

        const svc = {
            name: "api",
            namespace: "prod",
            type: "ClusterIP",
            clusterIP: "10.96.0.1",
            externalIP: "",
            ports: "80/TCP",
            age: "2h",
        };
        const onsvcdetails = vi.fn();
        render(ServiceTable, { services: [svc], ondetails: onsvcdetails });
        await fireEvent.click(screen.getByLabelText("Details"));
        expect(onsvcdetails).toHaveBeenCalledWith(svc);
        cleanup();

        const sec = {
            name: "tls",
            namespace: "prod",
            type: "kubernetes.io/tls",
            keys: 2,
            age: "3h",
        };
        const onsecdetails = vi.fn();
        render(SecretTable, { secrets: [sec], ondetails: onsecdetails });
        await fireEvent.click(screen.getByLabelText("Details"));
        expect(onsecdetails).toHaveBeenCalledWith(sec);
    });

    it("renders Job status and fires details and logs callbacks", async () => {
        const job = {
            name: "backup",
            namespace: "prod",
            uid: "job-uid",
            status: "Complete",
            completions: "1/1",
            duration: "12s",
            age: "3m",
        };
        const ondetails = vi.fn();
        const onlogs = vi.fn();
        const ondelete = vi.fn();

        render(JobTable, { jobs: [job], ondetails, onlogs, ondelete });

        expect(screen.getByText("Complete")).toHaveClass("badge-success");
        expect(screen.getByText("1/1")).toBeInTheDocument();
        await fireEvent.click(screen.getByLabelText("Details"));
        await fireEvent.click(screen.getByLabelText("Logs (all pods)"));
        await fireEvent.click(screen.getByLabelText("Delete Job"));

        expect(ondetails).toHaveBeenCalledWith(job);
        expect(onlogs).toHaveBeenCalledWith(job);
        expect(ondelete).toHaveBeenCalledWith(job);
    });

    it("renders read-only resource tables and empty states", () => {
        render(StatefulSetTable, {
            statefulsets: [
                {
                    name: "db",
                    namespace: "prod",
                    ready: "0/2",
                    replicas: 2,
                    age: "4h",
                    image: "postgres:16",
                },
            ],
        });
        expect(screen.getByText("db")).toBeInTheDocument();
        cleanup();

        render(ServiceTable, {
            services: [
                {
                    name: "api",
                    namespace: "prod",
                    type: "ClusterIP",
                    clusterIP: "10.96.0.1",
                    externalIP: "",
                    ports: "80/TCP",
                    age: "2h",
                },
            ],
        });
        expect(screen.getByText("ClusterIP")).toBeInTheDocument();
        // The empty external IP renders an em-dash. getAllByText.
        expect(screen.getAllByText("—").length).toBeGreaterThanOrEqual(1);
        cleanup();

        render(ConfigMapTable, {
            configmaps: [
                { name: "settings", namespace: "prod", keys: 3, age: "9m" },
            ],
        });
        expect(screen.getByText("settings")).toBeInTheDocument();
        cleanup();

        // Secrets are listed metadata-only — just identity + age.
        render(SecretTable, {
            secrets: [{ name: "tls", namespace: "prod", age: "3h" }],
        });
        expect(screen.getByText("tls")).toBeInTheDocument();
        cleanup();

        render(DaemonSetTable, { daemonsets: [] });
        expect(screen.getByText("No daemon sets found")).toBeInTheDocument();
        cleanup();

        render(EventTable, {
            props: {
                events: [
                    {
                        type: "Warning",
                        reason: "BackOff",
                        object: "Pod/web",
                        namespace: "prod",
                        age: "5s",
                        count: 2,
                        message: "Back-off restarting failed container",
                    },
                ],
            },
        });
        expect(screen.getByText("BackOff")).toBeInTheDocument();
        cleanup();

        render(PodTable, { pods: [] });
        expect(screen.getByText("No pods found")).toBeInTheDocument();
    });

    it("renders rows from two contexts mapping to the same cluster name without a key collision", () => {
        // Two kubeconfig contexts can point at the same cluster name.
        const base = {
            name: "web",
            namespace: "prod",
            uid: "u",
            ready: "1/1",
            status: "Running",
            restarts: 0,
            age: "5m",
            podIP: "10.0.0.1",
            nodeName: "n1",
            cluster: "shared",
        };
        render(PodTable, {
            pods: [
                { ...base, context: "ctx-a" },
                { ...base, context: "ctx-b" },
            ],
            showCluster: true,
        });
        expect(screen.getAllByText("web")).toHaveLength(2);
    });

    it("renders content-identical events without crashing on duplicate keys", () => {
        // Two events with the same cluster/namespace/object/reason/message/count.
        const ev = {
            type: "Warning",
            reason: "BackOff",
            object: "Pod/web",
            namespace: "prod",
            age: "5s",
            count: 2,
            message: "Back-off restarting failed container",
        };
        render(EventTable, { props: { events: [{ ...ev }, { ...ev }] } });
        expect(screen.getAllByText("BackOff")).toHaveLength(2);
    });

    it("shows the previous container termination next to the restart count", () => {
        const pod = {
            name: "web-abc",
            namespace: "default",
            uid: "pod-uid",
            ready: "1/1",
            status: "Running",
            restarts: 3,
            lastState: "OOMKilled (5m ago)",
            age: "5m",
            podIP: "10.0.0.12",
            nodeName: "worker-1",
        };
        // Recent crash (5m ago): the pod recovered (Status reads Running), so the
        // restarts cell is the only place the prior crash reason is visible, and
        // it still warrants the warning colour.
        render(PodTable, { pods: [{ ...pod, lastStateAgeSeconds: 300 }] });
        expect(screen.getByText(/·\s*OOMKilled \(5m ago\)/)).toHaveClass(
            "warn",
        );
        cleanup();

        // Stale crash (8d ago): keep the text but drop the urgency.
        render(PodTable, {
            pods: [
                {
                    ...pod,
                    lastState: "OOMKilled (8d ago)",
                    lastStateAgeSeconds: 8 * 86400,
                },
            ],
        });
        expect(screen.getByText(/·\s*OOMKilled \(8d ago\)/)).toHaveClass("dim");
        cleanup();

        render(PodTable, { pods: [{ ...pod, lastState: "" }] });
        expect(screen.getByText("3")).toBeInTheDocument();
        expect(screen.queryByText(/OOMKilled/)).not.toBeInTheDocument();
    });

    it("flags active node pressure conditions next to the status badge", () => {
        const node = {
            name: "worker-1",
            uid: "node-uid",
            unschedulable: false,
            status: "Ready",
            pressure: "MemoryPressure,DiskPressure",
            roles: "worker",
            version: "v1.29.2",
            internalIP: "10.0.0.5",
            osImage: "Ubuntu 22.04",
            kernelVersion: "5.15.0",
            containerRuntime: "containerd://1.7.0",
            age: "3h",
        };
        render(NodeTable, { nodes: [node] });

        expect(
            screen.getByText("MemoryPressure,DiskPressure"),
        ).toBeInTheDocument();
        cleanup();

        render(NodeTable, { nodes: [{ ...node, pressure: "" }] });
        expect(screen.queryByText(/Pressure/)).not.toBeInTheDocument();
    });

    it("renders node rows and fires the details callback", async () => {
        const node = {
            name: "worker-1",
            uid: "node-uid",
            unschedulable: true,
            status: "Ready,SchedulingDisabled",
            roles: "control-plane",
            version: "v1.29.2",
            internalIP: "10.0.0.5",
            osImage: "Ubuntu 22.04",
            kernelVersion: "5.15.0",
            containerRuntime: "containerd://1.7.0",
            age: "3h",
        };
        const ondetails = vi.fn();
        const ontogglecordon = vi.fn();
        render(NodeTable, { nodes: [node], ondetails, ontogglecordon });

        expect(screen.getByText("worker-1")).toBeInTheDocument();
        expect(
            screen.getByText("Ready,SchedulingDisabled"),
        ).toBeInTheDocument();
        expect(screen.getByText("control-plane")).toBeInTheDocument();

        await fireEvent.click(screen.getByLabelText("Details"));
        await fireEvent.click(screen.getByLabelText("Uncordon node"));
        expect(ondetails).toHaveBeenCalledWith(node);
        expect(ontogglecordon).toHaveBeenCalledWith(node);
        cleanup();

        render(NodeTable, { nodes: [] });
        expect(screen.getByText("No nodes found")).toBeInTheDocument();
    });

    it("joins metrics-server usage onto pod rows, and dashes when no sample", () => {
        const pod = {
            name: "web",
            namespace: "prod",
            ready: "1/1",
            status: "Running",
            restarts: 0,
            age: "3h",
            podIP: "10.0.0.1",
            nodeName: "worker-1",
            context: "dev",
            cluster: "dev",
        };
        // Sample keyed by the same context/namespace/name the row is keyed on.
        const metrics = [
            {
                name: "web",
                namespace: "prod",
                cpuMilli: 300,
                memBytes: 512 * 1024 * 1024,
                context: "dev",
                cluster: "dev",
            },
        ];
        // Pod sets no limits; details are hover-only and not visible text.
        render(PodTable, { pods: [pod], metrics });
        expect(screen.queryByText("300m / ∞")).not.toBeInTheDocument();
        expect(screen.queryByText("512Mi / ∞")).not.toBeInTheDocument();
        expect(screen.getByLabelText(/300m used/)).toBeInTheDocument();
        expect(screen.getByLabelText(/512Mi used/)).toBeInTheDocument();
        cleanup();

        // No sample (e.g. metrics-server absent) keeps the detail in hover text.
        render(PodTable, { pods: [pod], metrics: [] });
        expect(screen.queryByText("— / ∞")).not.toBeInTheDocument();
        expect(screen.getAllByLabelText(/No usage sample/)).toHaveLength(2);
    });

    it("shows usage vs limit, flagging danger when usage nears the cap", () => {
        // Pod caps CPU at 500m and memory at 1Gi; usage is 460m (92% → danger) and 256Mi.
        const pod = {
            name: "web",
            namespace: "prod",
            ready: "1/1",
            status: "Running",
            restarts: 0,
            age: "3h",
            podIP: "10.0.0.1",
            nodeName: "worker-1",
            context: "dev",
            cluster: "dev",
            cpuLimitMilli: 500,
            memLimitBytes: 1024 * 1024 * 1024,
        };
        const metrics = [
            {
                name: "web",
                namespace: "prod",
                cpuMilli: 460,
                memBytes: 256 * 1024 * 1024,
                context: "dev",
                cluster: "dev",
            },
        ];
        const { container } = render(PodTable, { pods: [pod], metrics });

        // Values are hover-only.
        expect(screen.queryByText("460m / 500m")).not.toBeInTheDocument();
        expect(screen.queryByText("256Mi / 1Gi")).not.toBeInTheDocument();
        expect(
            screen.getByLabelText("460m of the pod's 500m limit (92%)"),
        ).toBeInTheDocument();
        expect(
            screen.getByLabelText("256Mi of the pod's 1Gi limit (25%)"),
        ).toBeInTheDocument();
        // CPU is at 92% of its limit → the bar is flagged danger; memory (25%) is not.
        expect(container.querySelector(".bar-fill.cpu")).toHaveClass("danger");
        expect(container.querySelector(".bar-fill.mem")).not.toHaveClass(
            "danger",
        );
        // A pod that *has* limits has no visible ∞ placeholder.
        expect(screen.queryByText(/∞/)).not.toBeInTheDocument();
        cleanup();

        // Limit set but no usage sample yet keeps the cap in hover text.
        render(PodTable, { pods: [pod], metrics: [] });
        expect(screen.queryByText("— / 500m")).not.toBeInTheDocument();
        expect(
            screen.getByLabelText(
                "No usage sample (is metrics-server running?); pod limit is 500m",
            ),
        ).toBeInTheDocument();
    });

    it("joins metrics-server utilization onto node rows as % of capacity", () => {
        const node = {
            name: "worker-1",
            status: "Ready",
            roles: "control-plane",
            version: "v1.29.2",
            internalIP: "10.0.0.5",
            osImage: "Ubuntu 22.04",
            age: "3h",
            context: "dev",
            cluster: "dev",
        };
        const metrics = [
            {
                name: "worker-1",
                cpuMilli: 500,
                memBytes: 1024 * 1024 * 1024,
                cpuCapacityMilli: 2000,
                memCapacityBytes: 4 * 1024 * 1024 * 1024,
                context: "dev",
                cluster: "dev",
            },
        ];
        render(NodeTable, { nodes: [node], metrics });
        // CPU% = 500/2000 = 25%, Mem% = 1Gi/4Gi = 25%; values are hover-only.
        expect(screen.queryByText("25% · 500m")).not.toBeInTheDocument();
        expect(screen.queryByText("25% · 1Gi")).not.toBeInTheDocument();
        expect(
            screen.getByLabelText("500m of the node's 2000m capacity"),
        ).toBeInTheDocument();
        expect(
            screen.getByLabelText("1Gi of the node's 4Gi capacity"),
        ).toBeInTheDocument();
        cleanup();

        // No sample → utilization label is absent (dashes shown instead).
        render(NodeTable, { nodes: [node], metrics: [] });
        expect(screen.queryByText(/500m/)).not.toBeInTheDocument();
    });

    it("maps important status values to badge classes", () => {
        render(StatusBadge, { status: "CrashLoopBackOff" });
        expect(screen.getByText("CrashLoopBackOff")).toHaveClass(
            "badge-failed",
        );
        cleanup();

        render(StatusBadge, { status: "Terminating" });
        expect(screen.getByText("Terminating")).toHaveClass(
            "badge-terminating",
        );
    });
});

describe("modal", () => {
    it("closes from the close button, Escape key, and backdrop click", async () => {
        const onclose = vi.fn();
        const { container } = render(Modal, {
            title: "Logs - default/web",
            onclose,
        });

        expect(screen.getByText("Logs - default/web")).toBeInTheDocument();
        // The dialog exposes accessible semantics for screen readers.
        expect(screen.getByRole("dialog")).toHaveAttribute(
            "aria-modal",
            "true",
        );

        await fireEvent.click(screen.getByLabelText("Close"));
        await fireEvent.keyDown(window, { key: "Escape" });
        // Backdrop is presentational now (not a button); clicking it still closes.
        await fireEvent.click(container.querySelector(".backdrop"));

        expect(onclose).toHaveBeenCalledTimes(3);
    });
});

describe("Wails-backed components", () => {
    it("loads scoped events for a detail view and lazy-loads YAML", async () => {
        wailsApi.GetEvents.mockResolvedValue([
            {
                type: "Warning",
                reason: "Failed",
                age: "10s",
                count: 1,
                message: "Image pull failed",
            },
        ]);

        render(DetailView, {
            kind: "pod",
            item: {
                name: "web",
                namespace: "default",
                uid: "pod-uid",
                status: "ImagePullBackOff",
                ready: "0/1",
                restarts: 0,
                nodeName: "",
                podIP: "",
                age: "1m",
                context: "dev",
            },
        });

        await waitFor(() =>
            expect(wailsApi.GetEvents).toHaveBeenCalledWith(
                "dev",
                "default",
                "web",
                "Pod",
                "pod-uid",
            ),
        );
        expect(
            await screen.findByText("Image pull failed"),
        ).toBeInTheDocument();

        await fireEvent.click(screen.getByRole("button", { name: "YAML" }));
        await waitFor(() =>
            expect(wailsApi.GetPodYAML).toHaveBeenCalledWith(
                "dev",
                "default",
                "web",
            ),
        );
        expect(await screen.findByText(/kind: Pod/)).toBeInTheDocument();
    });

    it("breaks pod resources down per container, dashing unset values", async () => {
        wailsApi.GetPodResources.mockResolvedValue([
            {
                name: "app",
                cpuRequestMilli: 100,
                cpuLimitMilli: 500,
                memRequestBytes: 128 * 1024 * 1024,
                memLimitBytes: 512 * 1024 * 1024,
            },
            {
                name: "sidecar",
                cpuRequestMilli: 0,
                cpuLimitMilli: 0,
                memRequestBytes: 0,
                memLimitBytes: 0,
            },
        ]);

        render(DetailView, {
            kind: "pod",
            item: {
                name: "web",
                namespace: "prod",
                uid: "pod-uid",
                status: "Running",
                ready: "2/2",
                restarts: 0,
                nodeName: "worker-1",
                podIP: "10.0.0.1",
                age: "3h",
                context: "dev",
            },
        });

        await waitFor(() =>
            expect(wailsApi.GetPodResources).toHaveBeenCalledWith(
                "dev",
                "prod",
                "web",
            ),
        );
        expect(await screen.findByText("app")).toBeInTheDocument();
        expect(screen.getByText("500m")).toBeInTheDocument();
        expect(screen.getByText("512Mi")).toBeInTheDocument();
        // The fully-unset sidecar renders dashes for every request/limit cell.
        expect(screen.getByText("sidecar")).toBeInTheDocument();
        expect(screen.getAllByText("—").length).toBeGreaterThanOrEqual(4);
    });

    it("shows the owning workload's recent deploys for a pod", async () => {
        wailsApi.GetPodRolloutHistory.mockResolvedValue({
            workloadKind: "Deployment",
            workloadName: "api",
            revisions: [
                {
                    revision: 2,
                    image: "api:v2",
                    podTemplateHash: "hash2",
                    age: "5m",
                    changeCause: "kubectl set image",
                    current: true,
                },
                {
                    revision: 1,
                    image: "api:v1",
                    podTemplateHash: "hash1",
                    age: "2h",
                    changeCause: "",
                    current: false,
                },
            ],
        });

        render(DetailView, {
            kind: "pod",
            item: {
                name: "api-2-abcde",
                namespace: "prod",
                uid: "pod-uid",
                status: "Running",
                ready: "1/1",
                restarts: 0,
                nodeName: "worker-1",
                podIP: "10.0.0.1",
                age: "5m",
                context: "dev",
            },
        });

        await waitFor(() =>
            expect(wailsApi.GetPodRolloutHistory).toHaveBeenCalledWith(
                "dev",
                "prod",
                "api-2-abcde",
            ),
        );
        expect(await screen.findByText("Recent deploys")).toBeInTheDocument();
        expect(screen.getByText("· Deployment/api")).toBeInTheDocument();
        expect(screen.getByText("api:v2")).toBeInTheDocument();
        expect(screen.getByText("kubectl set image")).toBeInTheDocument();
        // The live revision is flagged.
        expect(screen.getByText("current")).toBeInTheDocument();
    });

    it("omits the recent-deploys section for a pod with no rollout owner", async () => {
        // Default mock returns an empty PodRollout (a bare or Job-owned pod).
        render(DetailView, {
            kind: "pod",
            item: {
                name: "batch-xyz",
                namespace: "prod",
                uid: "pod-uid",
                status: "Succeeded",
                ready: "0/1",
                restarts: 0,
                nodeName: "worker-1",
                podIP: "10.0.0.2",
                age: "1m",
                context: "dev",
            },
        });

        await waitFor(() =>
            expect(wailsApi.GetPodRolloutHistory).toHaveBeenCalledWith(
                "dev",
                "prod",
                "batch-xyz",
            ),
        );
        // Events still render; the deploys heading does not.
        expect(await screen.findByText("Events")).toBeInTheDocument();
        expect(screen.queryByText("Recent deploys")).not.toBeInTheDocument();
    });

    it("scopes events by DaemonSet kind and lazy-loads its YAML", async () => {
        render(DetailView, {
            kind: "daemonset",
            item: {
                name: "agent",
                namespace: "prod",
                desired: 3,
                current: 3,
                ready: 3,
                upToDate: 3,
                available: 3,
                image: "fluentd:1.17",
                age: "6h",
                context: "dev",
            },
        });

        await waitFor(() =>
            expect(wailsApi.GetEvents).toHaveBeenCalledWith(
                "dev",
                "prod",
                "agent",
                "DaemonSet",
                "",
            ),
        );

        await fireEvent.click(screen.getByRole("button", { name: "YAML" }));
        await waitFor(() =>
            expect(wailsApi.GetDaemonSetYAML).toHaveBeenCalledWith(
                "dev",
                "prod",
                "agent",
            ),
        );
        expect(await screen.findByText(/kind: DaemonSet/)).toBeInTheDocument();
    });

    it("scopes events by Job kind and shows editable Job YAML", async () => {
        render(DetailView, {
            kind: "job",
            item: {
                name: "backup",
                namespace: "prod",
                uid: "job-uid",
                status: "Failed",
                completions: "0/1",
                duration: "2m",
                age: "5m",
                context: "dev",
            },
        });

        await waitFor(() =>
            expect(wailsApi.GetEvents).toHaveBeenCalledWith(
                "dev",
                "prod",
                "backup",
                "Job",
                "job-uid",
            ),
        );

        await fireEvent.click(screen.getByRole("button", { name: "YAML" }));
        await waitFor(() =>
            expect(wailsApi.GetJobYAML).toHaveBeenCalledWith(
                "dev",
                "prod",
                "backup",
            ),
        );
        expect(await screen.findByText(/kind: Job/)).toBeInTheDocument();
        // Jobs are now editable via ApplyResourceYAML.
        expect(
            screen.getByRole("button", { name: "Edit" }),
        ).toBeInTheDocument();
    });

    it("scopes events by Node kind and lazy-loads its (cluster-scoped) YAML", async () => {
        render(DetailView, {
            kind: "node",
            item: {
                name: "worker-1",
                status: "Ready",
                roles: "worker",
                version: "v1.29.2",
                internalIP: "10.0.0.5",
                osImage: "Ubuntu 22.04",
                kernelVersion: "5.15.0",
                containerRuntime: "containerd://1.7.0",
                age: "3h",
                context: "dev",
            },
        });

        // Node events carry no namespace (cluster-scoped → "").
        await waitFor(() =>
            expect(wailsApi.GetEvents).toHaveBeenCalledWith(
                "dev",
                "",
                "worker-1",
                "Node",
                "",
            ),
        );

        await fireEvent.click(screen.getByRole("button", { name: "YAML" }));
        // GetNodeYAML is context+name only — no namespace argument.
        await waitFor(() =>
            expect(wailsApi.GetNodeYAML).toHaveBeenCalledWith(
                "dev",
                "worker-1",
            ),
        );
        expect(await screen.findByText(/kind: Node/)).toBeInTheDocument();
    });

    it("shows the backing endpoints in a service detail view", async () => {
        wailsApi.GetServiceEndpoints.mockResolvedValue([
            {
                address: "10.0.0.12",
                ready: true,
                hostname: "",
                nodeName: "worker-1",
                target: "Pod/web-abc",
                ports: "http:8080/TCP",
            },
            {
                address: "10.0.0.13",
                ready: false,
                hostname: "",
                nodeName: "",
                target: "Pod/web-xyz",
                ports: "http:8080/TCP",
            },
        ]);

        render(DetailView, {
            kind: "service",
            item: {
                name: "api",
                namespace: "prod",
                type: "ClusterIP",
                clusterIP: "10.96.0.1",
                externalIP: "",
                ports: "80/TCP",
                age: "2h",
                context: "dev",
            },
        });

        await waitFor(() =>
            expect(wailsApi.GetServiceEndpoints).toHaveBeenCalledWith(
                "dev",
                "prod",
                "api",
            ),
        );
        expect(await screen.findByText("Endpoints")).toBeInTheDocument();
        expect(screen.getByText("Pod/web-abc")).toBeInTheDocument();
        expect(screen.getByText("10.0.0.12")).toBeInTheDocument();
        expect(screen.getByText("NotReady")).toBeInTheDocument();
    });

    it("scopes events by Secret kind and shows redacted YAML", async () => {
        render(DetailView, {
            kind: "secret",
            item: {
                name: "tls",
                namespace: "prod",
                type: "kubernetes.io/tls",
                keys: 2,
                age: "3h",
                context: "dev",
            },
        });

        await waitFor(() =>
            expect(wailsApi.GetEvents).toHaveBeenCalledWith(
                "dev",
                "prod",
                "tls",
                "Secret",
                "",
            ),
        );

        await fireEvent.click(screen.getByRole("button", { name: "YAML" }));
        await waitFor(() =>
            expect(wailsApi.GetSecretYAML).toHaveBeenCalledWith(
                "dev",
                "prod",
                "tls",
            ),
        );
        expect(await screen.findByText(/<redacted>/)).toBeInTheDocument();
        // The displayed YAML stays redacted (the assistant only ever sees this view).
        expect(wailsApi.GetSecretYAMLUnredacted).not.toHaveBeenCalled();
        // Humans may edit secrets — the Edit affordance is present.
        expect(
            screen.getByRole("button", { name: "Edit" }),
        ).toBeInTheDocument();
    });

    it("loads the unredacted manifest when a human edits a Secret", async () => {
        wailsApi.GetSecretYAMLUnredacted.mockResolvedValue(
            'apiVersion: v1\nkind: Secret\nmetadata:\n  name: tls\n  namespace: prod\n  uid: sec-uid\n  resourceVersion: "1"\ntype: Opaque\nstringData:\n  token: s3cret\n',
        );

        render(DetailView, {
            kind: "secret",
            item: {
                name: "tls",
                namespace: "prod",
                uid: "sec-uid",
                type: "Opaque",
                keys: 1,
                age: "3h",
                context: "dev",
            },
        });

        await fireEvent.click(screen.getByRole("button", { name: "YAML" }));
        await waitFor(() =>
            expect(wailsApi.GetSecretYAML).toHaveBeenCalledWith(
                "dev",
                "prod",
                "tls",
            ),
        );

        // Clicking Edit pulls the clear-text manifest so real values can be changed.
        await fireEvent.click(screen.getByRole("button", { name: "Edit" }));
        await waitFor(() =>
            expect(wailsApi.GetSecretYAMLUnredacted).toHaveBeenCalledWith(
                "dev",
                "prod",
                "tls",
            ),
        );
        const editor = await screen.findByRole("textbox");
        expect(editor.value).toContain("token: s3cret");
    });

    it("edits a ConfigMap YAML and applies it back, then reloads the manifest", async () => {
        // Stateful mock: the "cluster" is a single string.
        let stored =
            "kind: ConfigMap\nmetadata:\n  name: settings\n  namespace: prod\ndata:\n  key: old\n";
        const edited =
            "kind: ConfigMap\nmetadata:\n  name: settings\n  namespace: prod\ndata:\n  key: new\n";
        wailsApi.GetConfigMapYAML.mockImplementation(async () => stored);
        wailsApi.ApplyResourceYAML.mockImplementation(
            async (_ctx, _kind, _ns, _name, yaml) => {
                stored = yaml;
            },
        );

        render(DetailView, {
            kind: "configmap",
            item: {
                name: "settings",
                namespace: "prod",
                keys: 1,
                age: "5h",
                context: "dev",
            },
        });

        await fireEvent.click(screen.getByRole("button", { name: "YAML" }));
        expect(await screen.findByText(/key: old/)).toBeInTheDocument();

        await fireEvent.click(
            await screen.findByRole("button", { name: "Edit" }),
        );
        await fireEvent.input(screen.getByRole("textbox"), {
            target: { value: edited },
        });
        // Apply now shows a confirmation diff first; only Confirm writes to the cluster.
        await fireEvent.click(screen.getByRole("button", { name: "Apply…" }));
        expect(wailsApi.ApplyResourceYAML).not.toHaveBeenCalled();
        await fireEvent.click(
            await screen.findByRole("button", { name: "Confirm apply" }),
        );

        await waitFor(() =>
            expect(wailsApi.ApplyResourceYAML).toHaveBeenCalledWith(
                "dev",
                "configmap",
                "prod",
                "settings",
                edited,
            ),
        );

        // Show the persisted manifest, not the draft.
        await waitFor(() => expect(screen.queryByRole("textbox")).toBeNull());
        const shown = document.querySelector("pre.yaml");
        expect(shown).not.toBeNull();
        expect(shown.textContent).toContain("key: new");
        expect(shown.textContent).not.toContain("key: old");
    });

    it("keeps the edit open and surfaces the error when an apply fails", async () => {
        wailsApi.GetConfigMapYAML.mockResolvedValue(
            "kind: ConfigMap\nmetadata:\n  name: settings\n  namespace: prod\n",
        );
        wailsApi.ApplyResourceYAML.mockRejectedValue(
            "Operation cannot be fulfilled: the object has been modified",
        );

        render(DetailView, {
            kind: "configmap",
            item: {
                name: "settings",
                namespace: "prod",
                keys: 1,
                age: "5h",
                context: "dev",
            },
        });

        await fireEvent.click(screen.getByRole("button", { name: "YAML" }));
        await fireEvent.click(
            await screen.findByRole("button", { name: "Edit" }),
        );
        await fireEvent.input(screen.getByRole("textbox"), {
            target: {
                value: "kind: ConfigMap\nmetadata:\n  name: settings\n  namespace: prod\nlabels:\n  x: y\n",
            },
        });
        await fireEvent.click(screen.getByRole("button", { name: "Apply…" }));
        await fireEvent.click(
            await screen.findByRole("button", { name: "Confirm apply" }),
        );

        // On failure the editor reopens (draft preserved) and the error shows.
        expect(
            await screen.findByText(/object has been modified/),
        ).toBeInTheDocument();
        expect(screen.getByRole("textbox")).toBeInTheDocument();
    });

    it("warns about fields the server ignored on a successful apply", async () => {
        wailsApi.GetConfigMapYAML.mockResolvedValue(
            "kind: ConfigMap\nmetadata:\n  name: settings\n  namespace: prod\n",
        );
        wailsApi.ApplyResourceYAML.mockResolvedValue([
            "metadata.creationTimestamp",
        ]);

        render(DetailView, {
            kind: "configmap",
            item: {
                name: "settings",
                namespace: "prod",
                keys: 1,
                age: "5h",
                context: "dev",
            },
        });

        await fireEvent.click(screen.getByRole("button", { name: "YAML" }));
        await fireEvent.click(
            await screen.findByRole("button", { name: "Edit" }),
        );
        await fireEvent.input(screen.getByRole("textbox"), {
            target: {
                value: 'kind: ConfigMap\nmetadata:\n  name: settings\n  namespace: prod\n  creationTimestamp: "2099-01-01T00:00:00Z"\n',
            },
        });
        await fireEvent.click(screen.getByRole("button", { name: "Apply…" }));
        await fireEvent.click(
            await screen.findByRole("button", { name: "Confirm apply" }),
        );

        // Edit closes and the ignored-field warning names the offending path.
        await waitFor(() => expect(screen.queryByRole("textbox")).toBeNull());
        expect(
            await screen.findByText(/server ignored changes/i),
        ).toBeInTheDocument();
        expect(
            screen.getByText("metadata.creationTimestamp"),
        ).toBeInTheDocument();
    });

    it("starts log streams, subscribes to output, and stops stale in-flight streams", async () => {
        let resolveFirst;
        wailsApi.StartPodLogs.mockReturnValueOnce(
            new Promise((resolve) => {
                resolveFirst = resolve;
            }),
        ).mockResolvedValueOnce("logs-2");

        render(LogViewer, {
            props: { context: "dev", namespace: "default", pod: "web" },
        });

        await screen.findByText("app");
        await fireEvent.click(screen.getByLabelText("Previous (crashed)"));

        resolveFirst("logs-1");

        await waitFor(() =>
            expect(wailsApi.StopStream).toHaveBeenCalledWith("logs-1"),
        );
        await waitFor(() =>
            expect(runtimeApi.EventsOn).toHaveBeenCalledWith(
                "logs:out:logs-2",
                expect.any(Function),
            ),
        );
    });

    it("highlights log search matches and counts them", async () => {
        render(LogViewer, {
            props: { context: "dev", namespace: "default", pod: "web" },
        });

        await waitFor(() =>
            expect(runtimeApi.EventsOn).toHaveBeenCalledWith(
                "logs:out:logs-1",
                expect.any(Function),
            ),
        );
        const outHandler = runtimeApi.EventsOn.mock.calls.find(
            ([event]) => event === "logs:out:logs-1",
        )[1];
        outHandler("error: boom\nok\nERROR: again\n");

        const input = screen.getByPlaceholderText("Search logs…");
        await fireEvent.input(input, { target: { value: "error" } });

        // Case-insensitive by default: both "error" and "ERROR" match.
        expect(await screen.findByText("1 / 2")).toBeInTheDocument();
        expect(document.querySelectorAll("mark.match")).toHaveLength(2);

        // Next match advances the active highlight.
        await fireEvent.click(screen.getByTitle("Next match (Enter)"));
        expect(await screen.findByText("2 / 2")).toBeInTheDocument();
    });

    it("saves the log buffer through the backend save dialog", async () => {
        wailsApi.SaveLogs.mockResolvedValue("/tmp/web-app.log");
        render(LogViewer, {
            props: { context: "dev", namespace: "default", pod: "web" },
        });

        await waitFor(() =>
            expect(runtimeApi.EventsOn).toHaveBeenCalledWith(
                "logs:out:logs-1",
                expect.any(Function),
            ),
        );
        const outHandler = runtimeApi.EventsOn.mock.calls.find(
            ([event]) => event === "logs:out:logs-1",
        )[1];
        outHandler("line one\nline two\n");

        await fireEvent.click(screen.getByTitle("Download logs"));
        expect(wailsApi.SaveLogs).toHaveBeenCalledWith(
            "web-app.log",
            "line one\nline two\n",
        );
    });

    it("restarts the log stream with the timestamps flag when toggled", async () => {
        render(LogViewer, {
            props: {
                context: "dev",
                namespace: "default",
                pod: "web",
                uid: "pod-uid",
            },
        });

        await screen.findByText("app");
        await waitFor(() =>
            expect(wailsApi.StartPodLogs).toHaveBeenCalledWith(
                "dev",
                "default",
                "web",
                "pod-uid",
                "app",
                false,
                false,
                500,
                0,
            ),
        );

        await fireEvent.click(screen.getByLabelText("Timestamps"));
        await waitFor(() =>
            expect(wailsApi.StartPodLogs).toHaveBeenCalledWith(
                "dev",
                "default",
                "web",
                "pod-uid",
                "app",
                false,
                true,
                500,
                0,
            ),
        );
    });

    it("offers init-container logs and forwards tail/since controls", async () => {
        wailsApi.GetPodLogContainers.mockResolvedValue([
            { name: "app", kind: "container" },
            { name: "migrate", kind: "init" },
        ]);
        render(LogViewer, {
            props: {
                context: "dev",
                namespace: "prod",
                pod: "web",
                uid: "pod-uid",
            },
        });

        await screen.findByRole("option", { name: "migrate (init)" });
        await fireEvent.change(screen.getByLabelText("Container"), {
            target: { value: "migrate" },
        });
        await fireEvent.change(screen.getByLabelText("Tail"), {
            target: { value: "1000" },
        });
        await fireEvent.change(screen.getByLabelText("Since"), {
            target: { value: "900" },
        });

        await waitFor(() =>
            expect(wailsApi.StartPodLogs).toHaveBeenLastCalledWith(
                "dev",
                "prod",
                "web",
                "pod-uid",
                "migrate",
                false,
                false,
                1000,
                900,
            ),
        );
    });

    it("escapes log content before rendering it as highlighted HTML", async () => {
        // The log pane is the app's only {@html} sink.
        render(LogViewer, {
            props: { context: "dev", namespace: "default", pod: "web" },
        });

        await waitFor(() =>
            expect(runtimeApi.EventsOn).toHaveBeenCalledWith(
                "logs:out:logs-1",
                expect.any(Function),
            ),
        );
        const outHandler = runtimeApi.EventsOn.mock.calls.find(
            ([event]) => event === "logs:out:logs-1",
        )[1];
        outHandler(
            'before <img src=x onerror="window.__pwned=1"> <script>window.__pwned=2</script> after\n',
        );

        const pane = document.querySelector("pre.logs");
        // The payload must land as text, with no elements created from it.
        await waitFor(() =>
            expect(pane.textContent).toContain(
                '<img src=x onerror="window.__pwned=1">',
            ),
        );
        expect(pane.querySelector("img, script")).toBeNull();
        expect(window.__pwned).toBeUndefined();

        // The search-highlight path rebuilds the HTML around <mark> wrappers.
        await fireEvent.input(screen.getByPlaceholderText("Search logs…"), {
            target: { value: "<script>" },
        });
        await screen.findByText("1 / 1");
        expect(pane.querySelector("mark.match")).not.toBeNull();
        expect(pane.querySelector("img, script")).toBeNull();
        expect(pane.textContent).toContain("<script>");
    });

    it("marks the end of a log stream instead of going silent", async () => {
        render(LogViewer, {
            props: { context: "dev", namespace: "default", pod: "web" },
        });

        await waitFor(() =>
            expect(runtimeApi.EventsOn).toHaveBeenCalledWith(
                "logs:end:logs-1",
                expect.any(Function),
            ),
        );
        const endHandler = runtimeApi.EventsOn.mock.calls.find(
            ([event]) => event === "logs:end:logs-1",
        )[1];
        endHandler();

        expect(
            await screen.findByText(/\[log stream closed\]/),
        ).toBeInTheDocument();
    });

    it("starts exec sessions, sends initial resize, writes output, and stops on unmount", async () => {
        const { unmount } = render(ExecTerminal, {
            props: {
                context: "dev",
                namespace: "default",
                pod: "web",
                uid: "pod-uid",
            },
        });

        // The row's UID rides along so the backend can refuse a same-named replacement pod.
        await waitFor(() =>
            expect(wailsApi.StartExec).toHaveBeenCalledWith(
                "dev",
                "default",
                "web",
                "pod-uid",
                "app",
            ),
        );
        await waitFor(() =>
            expect(wailsApi.ResizeExec).toHaveBeenCalledWith("exec-1", 120, 32),
        );

        const outHandler = runtimeApi.EventsOn.mock.calls.find(
            ([event]) => event === "exec:out:exec-1",
        )[1];
        outHandler("hello");
        expect(terminalApi.instances[0].write).toHaveBeenCalledWith("hello");

        terminalApi.instances[0].dataHandler("ls\n");
        expect(wailsApi.SendExecInput).toHaveBeenCalledWith("exec-1", "ls\n");

        unmount();
        expect(wailsApi.StopStream).toHaveBeenCalledWith("exec-1");
        expect(terminalApi.instances[0].dispose).toHaveBeenCalled();
    });

    it("starts and stops a port-forward session", async () => {
        render(PortForwardPanel, {
            props: {
                context: "dev",
                namespace: "default",
                pod: "web",
                uid: "pod-uid",
            },
        });

        await waitFor(() =>
            expect(wailsApi.GetPodPorts).toHaveBeenCalledWith(
                "dev",
                "default",
                "web",
            ),
        );
        await waitFor(() =>
            expect(screen.getAllByDisplayValue("8080")).toHaveLength(2),
        );

        await fireEvent.click(screen.getByRole("button", { name: "Start" }));

        await waitFor(() =>
            expect(wailsApi.StartPortForward).toHaveBeenCalledWith(
                "dev",
                "default",
                "web",
                "pod-uid",
                8080,
                8080,
            ),
        );
        expect(await screen.findByText("Forwarding")).toBeInTheDocument();
        expect(
            screen.getByText("127.0.0.1:8080 -> pod:8080"),
        ).toBeInTheDocument();
        expect(runtimeApi.EventsOn).toHaveBeenCalledWith(
            "portforward:out:pf-1",
            expect.any(Function),
        );

        await fireEvent.click(screen.getByRole("button", { name: "Stop" }));
        expect(wailsApi.StopStream).toHaveBeenCalledWith("pf-1");
    });
});
