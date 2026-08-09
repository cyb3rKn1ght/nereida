<script>
    import { onMount } from "svelte";
    import {
        GetEvents,
        GetServiceEndpoints,
        GetPodResources,
        GetPodRolloutHistory,
    } from "../../wailsjs/go/main/App";
    import { fmtCpu, fmtMem } from "./usage.js";

    /**
     * Selected row, loosely typed by kind.
     * @type {{ kind: "pod" | "deployment" | "statefulset" | "daemonset" | "job" | "cronjob" | "pvc" | "ingress" | "hpa" | "service" | "configmap" | "secret" | "node", item: any }}
     */
    let { kind, item } = $props();

    // The Event involvedObject.kind string per resource kind.
    const eventKinds = {
        pod: "Pod",
        deployment: "Deployment",
        statefulset: "StatefulSet",
        daemonset: "DaemonSet",
        job: "Job",
        cronjob: "CronJob",
        pvc: "PersistentVolumeClaim",
        ingress: "Ingress",
        hpa: "HorizontalPodAutoscaler",
        service: "Service",
        configmap: "ConfigMap",
        secret: "Secret",
        node: "Node",
    };

    /** @type {import("../../wailsjs/go/models").core.EventInfo[]} */
    let events = $state([]);
    let eventsErr = $state("");
    let eventsLoaded = $state(false);

    // Service-only: the addresses backing the Service.
    /** @type {import("../../wailsjs/go/models").core.EndpointInfo[]} */
    let endpoints = $state([]);
    let endpointsErr = $state("");
    let endpointsLoaded = $state(false);

    // Pod-only: per-container CPU/memory requests & limits, loaded alongside events.
    /** @type {import("../../wailsjs/go/models").core.ContainerResources[]} */
    let resources = $state([]);
    let resourcesErr = $state("");
    let resourcesLoaded = $state(false);

    // Pod-only: rollout history of the owning workload ("recent deploys").
    /** @type {import("../../wailsjs/go/models").core.PodRollout} */
    let rollout = $state({ workloadKind: "", workloadName: "", revisions: [] });
    let rolloutErr = $state("");

    onMount(async () => {
        try {
            events =
                (await GetEvents(
                    item.context ?? "",
                    item.namespace ?? "",
                    item.name,
                    eventKinds[kind],
                    item.uid ?? "",
                )) ?? [];
        } catch (e) {
            eventsErr = String(e);
        } finally {
            eventsLoaded = true;
        }

        if (kind === "service") {
            try {
                endpoints =
                    (await GetServiceEndpoints(
                        item.context ?? "",
                        item.namespace,
                        item.name,
                    )) ?? [];
            } catch (e) {
                endpointsErr = String(e);
            } finally {
                endpointsLoaded = true;
            }
        }

        if (kind === "pod") {
            try {
                resources =
                    (await GetPodResources(
                        item.context ?? "",
                        item.namespace,
                        item.name,
                    )) ?? [];
            } catch (e) {
                resourcesErr = String(e);
            } finally {
                resourcesLoaded = true;
            }

            try {
                rollout = (await GetPodRolloutHistory(
                    item.context ?? "",
                    item.namespace,
                    item.name,
                )) ?? { workloadKind: "", workloadName: "", revisions: [] };
            } catch (e) {
                rolloutErr = String(e);
            }
        }
    });

    const cpuOrDash = (/** @type {number} */ m) => (m ? fmtCpu(m) : "—");
    const memOrDash = (/** @type {number} */ b) => (b ? fmtMem(b) : "—");

    // Field rows for the Overview, per resource kind.
    const fields = $derived(
        {
            pod: [
                ["Namespace", item.namespace],
                ["Status", item.status],
                ["Ready", item.ready],
                ["Restarts", item.restarts],
                ["Last state", item.lastState],
                ["Node", item.nodeName],
                ["Pod IP", item.podIP],
                ["Age", item.age],
            ],
            deployment: [
                ["Namespace", item.namespace],
                ["Ready", item.ready],
                ["Up-to-date", item.upToDate],
                ["Available", item.available],
                ["Replicas", item.replicas],
                ["Image", item.image],
                ["Age", item.age],
            ],
            statefulset: [
                ["Namespace", item.namespace],
                ["Ready", item.ready],
                ["Replicas", item.replicas],
                ["Image", item.image],
                ["Age", item.age],
            ],
            daemonset: [
                ["Namespace", item.namespace],
                ["Desired", item.desired],
                ["Current", item.current],
                ["Ready", item.ready],
                ["Up-to-date", item.upToDate],
                ["Available", item.available],
                ["Image", item.image],
                ["Age", item.age],
            ],
            job: [
                ["Namespace", item.namespace],
                ["Status", item.status],
                ["Completions", item.completions],
                ["Duration", item.duration],
                ["Age", item.age],
            ],
            cronjob: [
                ["Namespace", item.namespace],
                ["Schedule", item.schedule],
                ["Suspended", item.suspend ? "True" : "False"],
                ["Active", item.active],
                ["Last schedule", item.lastSchedule],
                ["Age", item.age],
            ],
            pvc: [
                ["Namespace", item.namespace],
                ["Status", item.status],
                ["Volume", item.volume],
                ["Capacity", item.capacity],
                ["Access modes", item.accessModes],
                ["Storage class", item.storageClass],
                ["Age", item.age],
            ],
            ingress: [
                ["Namespace", item.namespace],
                ["Class", item.class],
                ["Hosts", item.hosts],
                ["Address", item.address],
                ["Ports", item.ports],
                ["Age", item.age],
            ],
            hpa: [
                ["Namespace", item.namespace],
                ["Reference", item.reference],
                ["Targets", item.targets],
                ["Min pods", item.minPods],
                ["Max pods", item.maxPods],
                ["Replicas", item.replicas],
                ["Age", item.age],
            ],
            service: [
                ["Namespace", item.namespace],
                ["Type", item.type],
                ["Cluster IP", item.clusterIP],
                ["External IP", item.externalIP],
                ["Ports", item.ports],
                ["Age", item.age],
            ],
            configmap: [
                ["Namespace", item.namespace],
                ["Keys", item.keys],
                ["Age", item.age],
            ],
            // Secrets are listed metadata-only.
            secret: [
                ["Namespace", item.namespace],
                ["Age", item.age],
            ],
            node: [
                ["Status", item.status],
                ["Pressure", item.pressure || "None"],
                ["Roles", item.roles],
                ["Version", item.version],
                ["Internal IP", item.internalIP],
                ["OS Image", item.osImage],
                ["Kernel", item.kernelVersion],
                ["Container Runtime", item.containerRuntime],
                ["Age", item.age],
            ],
        }[kind],
    );
</script>

<dl class="fields">
    {#each fields as [label, value] (label)}
        <dt>{label}</dt>
        <dd>{value === "" || value == null ? "—" : value}</dd>
    {/each}
</dl>

{#if kind === "service"}
    <h3>Endpoints</h3>
    {#if endpointsErr}
        <div class="error">{endpointsErr}</div>
    {:else if !endpointsLoaded}
        <div class="muted">Loading endpoints…</div>
    {:else if endpoints.length === 0}
        <div class="muted">No endpoints.</div>
    {:else}
        <table class="events">
            <thead>
                <tr>
                    <th>Address</th>
                    <th>Target</th>
                    <th>Node</th>
                    <th>Ports</th>
                    <th>Ready</th>
                </tr>
            </thead>
            <tbody>
                {#each endpoints as ep (ep)}
                    <tr>
                        <td class="mono">{ep.address}</td>
                        <td>{ep.target || "—"}</td>
                        <td class="dim">{ep.nodeName || "—"}</td>
                        <td class="mono dim">{ep.ports || "—"}</td>
                        <td class={ep.ready ? "ok" : "warn"}
                            >{ep.ready ? "Ready" : "NotReady"}</td
                        >
                    </tr>
                {/each}
            </tbody>
        </table>
    {/if}
{/if}

{#if kind === "pod"}
    <h3>Resources <span class="dim">· per container</span></h3>
    {#if resourcesErr}
        <div class="error">{resourcesErr}</div>
    {:else if !resourcesLoaded}
        <div class="muted">Loading resources…</div>
    {:else if resources.length === 0}
        <div class="muted">No containers.</div>
    {:else}
        <table class="events">
            <thead>
                <tr>
                    <th>Container</th>
                    <th>CPU req</th>
                    <th>CPU limit</th>
                    <th>Mem req</th>
                    <th>Mem limit</th>
                </tr>
            </thead>
            <tbody>
                {#each resources as c (c.name)}
                    <tr>
                        <td>{c.name}</td>
                        <td class="mono dim">{cpuOrDash(c.cpuRequestMilli)}</td>
                        <td class="mono">{cpuOrDash(c.cpuLimitMilli)}</td>
                        <td class="mono dim">{memOrDash(c.memRequestBytes)}</td>
                        <td class="mono">{memOrDash(c.memLimitBytes)}</td>
                    </tr>
                {/each}
            </tbody>
        </table>
    {/if}
{/if}

{#if kind === "pod" && (rolloutErr || rollout.revisions.length > 0)}
    <h3>
        Recent deploys
        {#if rollout.workloadKind}
            <span class="dim"
                >· {rollout.workloadKind}/{rollout.workloadName}</span
            >
        {/if}
    </h3>
    {#if rolloutErr}
        <div class="error">{rolloutErr}</div>
    {:else}
        <table class="events">
            <thead>
                <tr>
                    <th>Rev</th>
                    <th>Image</th>
                    <th>Age</th>
                    <th>Change cause</th>
                </tr>
            </thead>
            <tbody>
                {#each rollout.revisions as rev (rev.revision)}
                    <tr>
                        <td class="mono">
                            {rev.revision}
                            {#if rev.current}
                                <span class="badge">current</span>
                            {/if}
                        </td>
                        <td class="mono dim">{rev.image || "—"}</td>
                        <td class="dim">{rev.age}</td>
                        <td>{rev.changeCause || "—"}</td>
                    </tr>
                {/each}
            </tbody>
        </table>
    {/if}
{/if}

<h3>Events</h3>
{#if eventsErr}
    <div class="error">{eventsErr}</div>
{:else if !eventsLoaded}
    <div class="muted">Loading events…</div>
{:else if events.length === 0}
    <div class="muted">No events.</div>
{:else}
    <table class="events">
        <thead>
            <tr>
                <th>Type</th>
                <th>Reason</th>
                <th>Age</th>
                <th>Count</th>
                <th>Message</th>
            </tr>
        </thead>
        <tbody>
            {#each events as ev (ev)}
                <tr>
                    <td class={ev.type === "Warning" ? "warn" : "dim"}
                        >{ev.type}</td
                    >
                    <td>{ev.reason}</td>
                    <td class="dim">{ev.age}</td>
                    <td class="dim">{ev.count}</td>
                    <td class="msg">{ev.message}</td>
                </tr>
            {/each}
        </tbody>
    </table>
{/if}

<style>
    .fields {
        display: grid;
        grid-template-columns: max-content 1fr;
        gap: 6px 16px;
        margin: 0 0 18px;
        font-size: 0.8rem;
    }
    .fields dt {
        color: var(--text-dim);
    }
    .fields dd {
        margin: 0;
        color: var(--text);
        word-break: break-word;
    }

    h3 {
        margin: 0 0 8px;
        font-size: 0.72rem;
        text-transform: uppercase;
        letter-spacing: 0.05em;
        color: var(--text-dim);
    }

    .events {
        width: 100%;
        border-collapse: collapse;
        font-size: 0.78rem;
    }
    .events th {
        text-align: left;
        padding: 6px 10px;
        color: var(--text-muted);
        font-size: 0.68rem;
        text-transform: uppercase;
        border-bottom: 1px solid var(--surface-2);
    }
    .events td {
        padding: 6px 10px;
        border-bottom: 1px solid #1c1c1f;
        vertical-align: top;
    }
    .events .msg {
        color: var(--text-mid);
        white-space: pre-wrap;
        word-break: break-word;
    }
    .dim {
        color: var(--text-dim);
    }
    .warn {
        color: var(--warn);
    }
    .ok {
        color: var(--ok);
    }
    .mono {
        font-family: var(--font-mono);
        font-size: 0.75rem;
    }
    .badge {
        margin-left: 6px;
        padding: 1px 6px;
        border-radius: 999px;
        background: #1e1b4b;
        color: #a5b4fc;
        font-family: inherit;
        font-size: 0.62rem;
        text-transform: uppercase;
        letter-spacing: 0.04em;
        vertical-align: middle;
    }

    .muted {
        color: var(--text-muted);
        font-size: 0.8rem;
    }
    .error {
        color: var(--danger);
        font-size: 0.8rem;
    }
</style>
