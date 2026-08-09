<script>
    import ResourceTable from "./ResourceTable.svelte";

    /**
     * @typedef {import("../../wailsjs/go/models").core.ConfigMapInfo} ConfigMapInfo
     * @type {{
     *   resetKey?: string,
     *   configmaps?: ConfigMapInfo[],
     *   showCluster?: boolean,
     *   ondetails?: (cm: ConfigMapInfo) => void,
     *   ondelete?: (cm: ConfigMapInfo) => void,
     * }}
     */
    let {
        resetKey = "",
        configmaps = [],
        showCluster = false,
        ondetails,
        ondelete,
    } = $props();

    /** @param {ConfigMapInfo} cm */
    const actionsFor = (cm) => [
        { icon: "details", title: "Details", onclick: () => ondetails?.(cm) },
        {
            icon: "delete",
            title: "Delete config map",
            danger: true,
            onclick: () => ondelete?.(cm),
        },
    ];
</script>

<ResourceTable
    {resetKey}
    rows={configmaps}
    cols={2}
    emptyText="No config maps found"
    {showCluster}
    {actionsFor}
>
    {#snippet head()}
        <th>Keys</th>
        <th>Age</th>
    {/snippet}
    {#snippet row(cm)}
        <td class="dim">{cm.keys}</td>
        <td class="dim">{cm.age}</td>
    {/snippet}
</ResourceTable>
