<script>
    import StatusBadge from "./StatusBadge.svelte";
    import UsageCell from "./UsageCell.svelte";
    import ResourceTable from "./ResourceTable.svelte";
    import { fmtCpu, fmtMem, pct } from "./usage.js";

    // Nodes are cluster-scoped (no Namespace column).
    /**
     * @typedef {import("../../wailsjs/go/models").core.NodeInfo} NodeInfo
     * @typedef {import("../../wailsjs/go/models").core.NodeMetric} NodeMetric
     * @type {{
     *   resetKey?: string,
     *   nodes?: NodeInfo[],
     *   metrics?: NodeMetric[],
     *   showCluster?: boolean,
     *   ondetails?: (node: NodeInfo) => void,
     *   ontogglecordon?: (node: NodeInfo) => void,
     *   ondrain?: (node: NodeInfo) => void,
     * }}
     */
    let {
        resetKey = "",
        nodes = [],
        metrics = [],
        showCluster = false,
        ondetails,
        ontogglecordon,
        ondrain,
    } = $props();

    // Join usage onto rows by the same context/name key the table is keyed on.
    let metricsByKey = $derived(
        new Map(metrics.map((m) => [`${m.context}/${m.name}`, m])),
    );

    /** @param {NodeInfo} node */
    const actionsFor = (node) => [
        { icon: "details", title: "Details", onclick: () => ondetails?.(node) },
        {
            glyph: node.unschedulable ? "▶" : "Ⅱ",
            title: node.unschedulable ? "Uncordon node" : "Cordon node",
            onclick: () => ontogglecordon?.(node),
        },
        {
            icon: "drain",
            title: "Drain node",
            danger: true,
            onclick: () => ondrain?.(node),
        },
    ];
</script>

<ResourceTable
    {resetKey}
    rows={nodes}
    cols={8}
    namespaced={false}
    emptyText="No nodes found"
    {showCluster}
    {actionsFor}
>
    {#snippet head()}
        <th>Status</th>
        <th>CPU</th>
        <th>Memory</th>
        <th>Roles</th>
        <th>Version</th>
        <th>Internal IP</th>
        <th>OS Image</th>
        <th>Age</th>
    {/snippet}
    {#snippet row(node)}
        {@const m = metricsByKey.get(node.context + "/" + node.name)}
        <td>
            <StatusBadge status={node.status} />
            {#if node.pressure}<span class="warn">{node.pressure}</span>{/if}
        </td>
        <td>
            {#if m}
                <UsageCell
                    kind="cpu"
                    fill={pct(m.cpuMilli, m.cpuCapacityMilli)}
                    title={`${fmtCpu(m.cpuMilli)} of the node's ${fmtCpu(m.cpuCapacityMilli)} capacity`}
                />
            {:else}
                <span class="dim">—</span>
            {/if}
        </td>
        <td>
            {#if m}
                <UsageCell
                    kind="mem"
                    fill={pct(m.memBytes, m.memCapacityBytes)}
                    title={`${fmtMem(m.memBytes)} of the node's ${fmtMem(m.memCapacityBytes)} capacity`}
                />
            {:else}
                <span class="dim">—</span>
            {/if}
        </td>
        <td class="dim">{node.roles}</td>
        <td class="mono dim">{node.version}</td>
        <td class="mono dim">{node.internalIP || "—"}</td>
        <td class="dim">{node.osImage || "—"}</td>
        <td class="dim">{node.age}</td>
    {/snippet}
</ResourceTable>

<style>
    /* The node-pressure tag reuses the warning colour but sits inline next to
       the status badge. (Shared table chrome lives in style.css; the .warn
       colour is global — this only tweaks size/spacing for the inline tag.) */
    .warn {
        font-size: 0.75rem;
        margin-left: 6px;
    }
</style>
