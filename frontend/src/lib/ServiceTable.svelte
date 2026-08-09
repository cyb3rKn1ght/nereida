<script>
    import ResourceTable from "./ResourceTable.svelte";

    /**
     * @typedef {import("../../wailsjs/go/models").core.ServiceInfo} ServiceInfo
     * @type {{
     *   resetKey?: string,
     *   services?: ServiceInfo[],
     *   showCluster?: boolean,
     *   ondetails?: (svc: ServiceInfo) => void,
     *   ondelete?: (svc: ServiceInfo) => void,
     * }}
     */
    let {
        resetKey = "",
        services = [],
        showCluster = false,
        ondetails,
        ondelete,
    } = $props();

    /** @param {ServiceInfo} svc */
    const actionsFor = (svc) => [
        { icon: "details", title: "Details", onclick: () => ondetails?.(svc) },
        {
            icon: "delete",
            title: "Delete service",
            danger: true,
            onclick: () => ondelete?.(svc),
        },
    ];
</script>

<ResourceTable
    {resetKey}
    rows={services}
    cols={5}
    emptyText="No services found"
    {showCluster}
    {actionsFor}
>
    {#snippet head()}
        <th>Type</th>
        <th>Cluster IP</th>
        <th>External IP</th>
        <th>Ports</th>
        <th>Age</th>
    {/snippet}
    {#snippet row(svc)}
        <td>{svc.type}</td>
        <td class="mono dim">{svc.clusterIP}</td>
        <td class="mono dim">{svc.externalIP || "—"}</td>
        <td class="mono dim">{svc.ports || "—"}</td>
        <td class="dim">{svc.age}</td>
    {/snippet}
</ResourceTable>
