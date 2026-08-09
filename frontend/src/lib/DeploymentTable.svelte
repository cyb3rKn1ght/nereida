<script>
    import ResourceTable from "./ResourceTable.svelte";

    // Callbacks bubble the chosen deployment up to App.svelte.
    /**
     * @typedef {import("../../wailsjs/go/models").core.DeploymentInfo} DeploymentInfo
     * @type {{
     *   resetKey?: string,
     *   deployments?: DeploymentInfo[],
     *   showCluster?: boolean,
     *   ondetails?: (dep: DeploymentInfo) => void,
     *   onlogs?: (dep: DeploymentInfo) => void,
     *   onrestart?: (dep: DeploymentInfo) => void,
     *   onrollback?: (dep: DeploymentInfo) => void,
     *   onscale?: (dep: DeploymentInfo) => void,
     *   ontogglepause?: (dep: DeploymentInfo) => void,
     *   ondelete?: (dep: DeploymentInfo) => void,
     * }}
     */
    let {
        resetKey = "",
        deployments = [],
        showCluster = false,
        ondetails,
        onlogs,
        onrestart,
        onrollback,
        onscale,
        ontogglepause,
        ondelete,
    } = $props();

    /** @param {DeploymentInfo} dep */
    const actionsFor = (dep) => [
        { icon: "details", title: "Details", onclick: () => ondetails?.(dep) },
        {
            icon: "logs",
            title: "Logs (all pods)",
            onclick: () => onlogs?.(dep),
        },
        {
            icon: "restart",
            title: "Rollout restart",
            onclick: () => onrestart?.(dep),
        },
        {
            icon: "rollback",
            title: "Roll back to a revision",
            label: "Roll back",
            onclick: () => onrollback?.(dep),
        },
        { icon: "scale", title: "Scale", onclick: () => onscale?.(dep) },
        {
            glyph: dep.paused ? "▶" : "Ⅱ",
            title: dep.paused ? "Resume rollout" : "Pause rollout",
            onclick: () => ontogglepause?.(dep),
        },
        {
            icon: "delete",
            title: "Delete deployment",
            danger: true,
            onclick: () => ondelete?.(dep),
        },
    ];
</script>

<ResourceTable
    {resetKey}
    rows={deployments}
    cols={5}
    emptyText="No deployments found"
    {showCluster}
    {actionsFor}
>
    {#snippet head()}
        <th>Ready</th>
        <th>Up-to-date</th>
        <th>Available</th>
        <th>Age</th>
        <th>Image</th>
    {/snippet}
    {#snippet row(dep)}
        <td class={dep.ready.startsWith("0/") ? "warn" : ""}>{dep.ready}</td>
        <td class="dim">{dep.upToDate}</td>
        <td class="dim">{dep.available}</td>
        <td class="dim">{dep.age}</td>
        <td class="mono dim">{dep.image}</td>
    {/snippet}
</ResourceTable>
