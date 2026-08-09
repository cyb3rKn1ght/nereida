<script>
    import ResourceTable from "./ResourceTable.svelte";

    /**
     * @typedef {import("../../wailsjs/go/models").core.CronJobInfo} CronJobInfo
     * @type {{
     *   resetKey?: string,
     *   cronjobs?: CronJobInfo[],
     *   showCluster?: boolean,
     *   ondetails?: (cronjob: CronJobInfo) => void,
     *   ontrigger?: (cronjob: CronJobInfo) => void,
     *   ontogglesuspend?: (cronjob: CronJobInfo) => void,
     *   ondelete?: (cronjob: CronJobInfo) => void,
     * }}
     */
    let {
        resetKey = "",
        cronjobs = [],
        showCluster = false,
        ondetails,
        ontrigger,
        ontogglesuspend,
        ondelete,
    } = $props();

    /** @param {CronJobInfo} cronjob */
    const actionsFor = (cronjob) => [
        {
            icon: "details",
            title: "Details",
            onclick: () => ondetails?.(cronjob),
        },
        {
            glyph: "▶",
            title: "Trigger now",
            label: "Trigger CronJob now",
            onclick: () => ontrigger?.(cronjob),
        },
        {
            glyph: cronjob.suspend ? "▶" : "Ⅱ",
            title: cronjob.suspend ? "Resume scheduling" : "Suspend scheduling",
            label: cronjob.suspend ? "Resume CronJob" : "Suspend CronJob",
            onclick: () => ontogglesuspend?.(cronjob),
        },
        {
            icon: "delete",
            title: "Delete CronJob",
            danger: true,
            onclick: () => ondelete?.(cronjob),
        },
    ];
</script>

<ResourceTable
    {resetKey}
    rows={cronjobs}
    cols={5}
    emptyText="No CronJobs found"
    nowrap
    {showCluster}
    {actionsFor}
>
    {#snippet head()}
        <th>Schedule</th>
        <th>Suspend</th>
        <th>Active</th>
        <th>Last schedule</th>
        <th>Age</th>
    {/snippet}
    {#snippet row(cronjob)}
        <td class="mono dim">{cronjob.schedule}</td>
        <td class={cronjob.suspend ? "warn" : "dim"}
            >{cronjob.suspend ? "True" : "False"}</td
        >
        <td class="dim">{cronjob.active}</td>
        <td class="dim">{cronjob.lastSchedule || "—"}</td>
        <td class="dim">{cronjob.age}</td>
    {/snippet}
</ResourceTable>
