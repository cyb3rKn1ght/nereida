<script>
    import ResourceTable from "./ResourceTable.svelte";

    // Callbacks bubble the chosen stateful set up to App.svelte.
    /**
     * @typedef {import("../../wailsjs/go/models").core.StatefulSetInfo} StatefulSetInfo
     * @type {{
     *   resetKey?: string,
     *   statefulsets?: StatefulSetInfo[],
     *   showCluster?: boolean,
     *   ondetails?: (st: StatefulSetInfo) => void,
     *   onlogs?: (st: StatefulSetInfo) => void,
     *   onrestart?: (st: StatefulSetInfo) => void,
     *   onrollback?: (st: StatefulSetInfo) => void,
     *   onscale?: (st: StatefulSetInfo) => void,
     *   ondelete?: (st: StatefulSetInfo) => void,
     * }}
     */
    let {
        resetKey = "",
        statefulsets = [],
        showCluster = false,
        ondetails,
        onlogs,
        onrestart,
        onrollback,
        onscale,
        ondelete,
    } = $props();

    /** @param {StatefulSetInfo} st */
    const actionsFor = (st) => [
        { icon: "details", title: "Details", onclick: () => ondetails?.(st) },
        { icon: "logs", title: "Logs (all pods)", onclick: () => onlogs?.(st) },
        {
            icon: "restart",
            title: "Rollout restart",
            onclick: () => onrestart?.(st),
        },
        {
            icon: "rollback",
            title: "Roll back to a revision",
            label: "Roll back",
            onclick: () => onrollback?.(st),
        },
        { icon: "scale", title: "Scale", onclick: () => onscale?.(st) },
        {
            icon: "delete",
            title: "Delete stateful set",
            danger: true,
            onclick: () => ondelete?.(st),
        },
    ];
</script>

<ResourceTable
    {resetKey}
    rows={statefulsets}
    cols={4}
    emptyText="No stateful sets found"
    {showCluster}
    {actionsFor}
>
    {#snippet head()}
        <th>Ready</th>
        <th>Replicas</th>
        <th>Age</th>
        <th>Image</th>
    {/snippet}
    {#snippet row(st)}
        <td class={st.ready.startsWith("0/") ? "warn" : ""}>{st.ready}</td>
        <td class="dim">{st.replicas}</td>
        <td class="dim">{st.age}</td>
        <td class="mono dim">{st.image}</td>
    {/snippet}
</ResourceTable>
