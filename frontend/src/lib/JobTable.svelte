<script>
    import StatusBadge from "./StatusBadge.svelte";
    import ResourceTable from "./ResourceTable.svelte";

    /**
     * @typedef {import("../../wailsjs/go/models").core.JobInfo} JobInfo
     * @type {{
     *   resetKey?: string,
     *   jobs?: JobInfo[],
     *   showCluster?: boolean,
     *   ondetails?: (job: JobInfo) => void,
     *   onlogs?: (job: JobInfo) => void,
     *   ondelete?: (job: JobInfo) => void,
     *   ontogglesuspend?: (job: JobInfo) => void,
     * }}
     */
    let {
        resetKey = "",
        jobs = [],
        showCluster = false,
        ondetails,
        onlogs,
        ondelete,
        ontogglesuspend,
    } = $props();

    /** @param {JobInfo} job */
    const actionsFor = (job) => [
        { icon: "details", title: "Details", onclick: () => ondetails?.(job) },
        {
            icon: "logs",
            title: "Logs (all pods)",
            onclick: () => onlogs?.(job),
        },
        {
            glyph: job.suspend ? "▶" : "Ⅱ",
            title: job.suspend ? "Resume job" : "Suspend job",
            onclick: () => ontogglesuspend?.(job),
        },
        {
            icon: "delete",
            title: "Delete Job",
            danger: true,
            onclick: () => ondelete?.(job),
        },
    ];
</script>

<ResourceTable
    {resetKey}
    rows={jobs}
    cols={4}
    emptyText="No jobs found"
    {showCluster}
    {actionsFor}
>
    {#snippet head()}
        <th>Status</th>
        <th>Completions</th>
        <th>Duration</th>
        <th>Age</th>
    {/snippet}
    {#snippet row(job)}
        <td><StatusBadge status={job.status} /></td>
        <td class="dim">{job.completions}</td>
        <td class="dim">{job.duration || "—"}</td>
        <td class="dim">{job.age}</td>
    {/snippet}
</ResourceTable>
