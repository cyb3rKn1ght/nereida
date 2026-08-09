<script>
    import ResourceTable from "./ResourceTable.svelte";

    // Callbacks bubble the chosen daemon set up to App.svelte.
    /**
     * @typedef {import("../../wailsjs/go/models").core.DaemonSetInfo} DaemonSetInfo
     * @type {{
     *   resetKey?: string,
     *   daemonsets?: DaemonSetInfo[],
     *   showCluster?: boolean,
     *   ondetails?: (ds: DaemonSetInfo) => void,
     *   onlogs?: (ds: DaemonSetInfo) => void,
     *   onrestart?: (ds: DaemonSetInfo) => void,
     *   onrollback?: (ds: DaemonSetInfo) => void,
     *   ondelete?: (ds: DaemonSetInfo) => void,
     * }}
     */
    let {
        resetKey = "",
        daemonsets = [],
        showCluster = false,
        ondetails,
        onlogs,
        onrestart,
        onrollback,
        ondelete,
    } = $props();

    /** @param {DaemonSetInfo} ds */
    const actionsFor = (ds) => [
        { icon: "details", title: "Details", onclick: () => ondetails?.(ds) },
        { icon: "logs", title: "Logs (all pods)", onclick: () => onlogs?.(ds) },
        {
            icon: "restart",
            title: "Rollout restart",
            onclick: () => onrestart?.(ds),
        },
        {
            icon: "rollback",
            title: "Roll back to a revision",
            label: "Roll back",
            onclick: () => onrollback?.(ds),
        },
        {
            icon: "delete",
            title: "Delete daemon set",
            danger: true,
            onclick: () => ondelete?.(ds),
        },
    ];
</script>

<ResourceTable
    {resetKey}
    rows={daemonsets}
    cols={7}
    emptyText="No daemon sets found"
    {showCluster}
    {actionsFor}
>
    {#snippet head()}
        <th>Desired</th>
        <th>Current</th>
        <th>Ready</th>
        <th>Up-to-date</th>
        <th>Available</th>
        <th>Age</th>
        <th>Image</th>
    {/snippet}
    {#snippet row(ds)}
        <td class="dim">{ds.desired}</td>
        <td class="dim">{ds.current}</td>
        <td class={ds.ready < ds.desired ? "warn" : ""}>{ds.ready}</td>
        <td class="dim">{ds.upToDate}</td>
        <td class="dim">{ds.available}</td>
        <td class="dim">{ds.age}</td>
        <td class="mono dim">{ds.image}</td>
    {/snippet}
</ResourceTable>
