<script>
    import StatusBadge from "./StatusBadge.svelte";
    import UsageCell from "./UsageCell.svelte";
    import ResourceTable from "./ResourceTable.svelte";
    import { fmtCpu, fmtMem, usageCell } from "./usage.js";

    // Callbacks bubble the chosen pod up to App.svelte.
    /**
     * @typedef {import("../../wailsjs/go/models").core.PodInfo} PodInfo
     * @typedef {import("../../wailsjs/go/models").core.PodMetric} PodMetric
     * @type {{
     *   resetKey?: string,
     *   pods?: PodInfo[],
     *   metrics?: PodMetric[],
     *   showCluster?: boolean,
     *   ondetails?: (pod: PodInfo) => void,
     *   onlogs?: (pod: PodInfo) => void,
     *   onexec?: (pod: PodInfo) => void,
     *   onportforward?: (pod: PodInfo) => void,
     *   ondelete?: (pod: PodInfo) => void,
     * }}
     */
    let {
        resetKey = "",
        pods = [],
        metrics = [],
        showCluster = false,
        ondetails,
        onlogs,
        onexec,
        onportforward,
        ondelete,
    } = $props();

    // A crash older than this is history, not an incident: keep the text but
    // drop the warning colour.
    const RECENT_TERMINATION_S = 3600;
    /** @param {PodInfo} pod */
    const recentCrash = (pod) =>
        pod.lastStateAgeSeconds > 0 &&
        pod.lastStateAgeSeconds < RECENT_TERMINATION_S;

    /** @param {PodInfo} pod */
    const actionsFor = (pod) => [
        { icon: "details", title: "Details", onclick: () => ondetails?.(pod) },
        { icon: "logs", title: "View logs", onclick: () => onlogs?.(pod) },
        { icon: "exec", title: "Exec shell", onclick: () => onexec?.(pod) },
        {
            icon: "portforward",
            title: "Port forward",
            onclick: () => onportforward?.(pod),
        },
        {
            icon: "delete",
            title: "Delete pod",
            danger: true,
            onclick: () => ondelete?.(pod),
        },
    ];

    // Status, CPU, Memory, Ready, Restarts, Age, Pod IP, Node. ResourceTable
    // uses this for the empty-row colspan.
    const cols = 8;

    // Join usage onto rows by the same context/namespace/name key the table is already keyed on.
    const key = (
        /** @type {{context:string,namespace:string,name:string}} */ p,
    ) => `${p.context}/${p.namespace}/${p.name}`;
    let metricsByKey = $derived(new Map(metrics.map((m) => [key(m), m])));
    // Pods carry no per-pod capacity.
    let maxCpu = $derived(Math.max(1, ...metrics.map((m) => m.cpuMilli)));
    let maxMem = $derived(Math.max(1, ...metrics.map((m) => m.memBytes)));

    // Usage cells are built up front so each row has display and hover state
    // in one small object.
    let usageByKey = $derived(
        new Map(
            pods.map((p) => {
                const m = metricsByKey.get(key(p));
                return [
                    key(p),
                    {
                        cpu: usageCell(
                            m?.cpuMilli,
                            p.cpuLimitMilli,
                            maxCpu,
                            fmtCpu,
                        ),
                        mem: usageCell(
                            m?.memBytes,
                            p.memLimitBytes,
                            maxMem,
                            fmtMem,
                        ),
                    },
                ];
            }),
        ),
    );
</script>

<ResourceTable
    {resetKey}
    rows={pods}
    {cols}
    emptyText="No pods found"
    {showCluster}
    {actionsFor}
>
    {#snippet head()}
        <th>Ready</th>
        <th>Status</th>
        <th>CPU</th>
        <th>Memory</th>
        <th>Restarts</th>
        <th>Age</th>
        <th>Pod IP</th>
        <th>Node</th>
    {/snippet}
    {#snippet row(pod)}
        {@const cells = usageByKey.get(
            pod.context + "/" + pod.namespace + "/" + pod.name,
        )}
        {@const cpu = cells.cpu}
        {@const mem = cells.mem}
        <td>{pod.ready}</td>
        <td><StatusBadge status={pod.status} /></td>
        <td>
            <UsageCell
                kind="cpu"
                fill={cpu.fill}
                danger={cpu.danger}
                title={cpu.title}
            />
        </td>
        <td>
            <UsageCell
                kind="mem"
                fill={mem.fill}
                danger={mem.danger}
                title={mem.title}
            />
        </td>
        <!-- The count and the last-crash note carry separate urgency:
             only a recent crash earns the warning colour. -->
        <td class="restarts">
            <span class={pod.restarts > 0 ? "bright" : "dim"}
                >{pod.restarts}</span
            >{#if pod.lastState}<span class={recentCrash(pod) ? "warn" : "dim"}>
                    · {pod.lastState}</span
                >{/if}
        </td>
        <td class="dim">{pod.age}</td>
        <td class="mono dim">{pod.podIP}</td>
        <td class="mono dim">{pod.nodeName}</td>
    {/snippet}
</ResourceTable>
