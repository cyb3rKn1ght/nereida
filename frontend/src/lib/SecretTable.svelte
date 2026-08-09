<script>
    import ResourceTable from "./ResourceTable.svelte";

    // Lists Secret metadata only — never values.
    /**
     * @typedef {import("../../wailsjs/go/models").core.SecretInfo} SecretInfo
     * @type {{
     *   resetKey?: string,
     *   secrets?: SecretInfo[],
     *   showCluster?: boolean,
     *   ondetails?: (sec: SecretInfo) => void,
     *   ondelete?: (sec: SecretInfo) => void,
     * }}
     */
    let {
        resetKey = "",
        secrets = [],
        showCluster = false,
        ondetails,
        ondelete,
    } = $props();

    /** @param {SecretInfo} sec */
    const actionsFor = (sec) => [
        { icon: "details", title: "Details", onclick: () => ondetails?.(sec) },
        {
            icon: "delete",
            title: "Delete secret",
            danger: true,
            onclick: () => ondelete?.(sec),
        },
    ];
</script>

<ResourceTable
    {resetKey}
    rows={secrets}
    cols={1}
    emptyText="No secrets found"
    {showCluster}
    {actionsFor}
>
    {#snippet head()}
        <th>Age</th>
    {/snippet}
    {#snippet row(sec)}
        <td class="dim">{sec.age}</td>
    {/snippet}
</ResourceTable>
