<script>
    import StatusBadge from "./StatusBadge.svelte";
    import RowActions from "./RowActions.svelte";
    import { windowed } from "./windowing.svelte.js";

    const win = windowed(150, 150, () => resetKey);

    // ResourceTable owns the shared table chrome — the cluster/namespace/name
    // columns, the row-actions cell, windowing, and the empty/"loading more"
    // rows — so the typed *Table.svelte components only describe what differs.
    //
    // Two ways to fill the trailing columns:
    //   • config:  pass `columns` (text/status cells keyed off the row), or
    //   • snippets: pass `head` (extra <th>s) and `row` (extra <td>s) for cells
    //     that render components or need custom classes. `cols` is then the
    //     number of trailing columns, used for the empty-row colspan.
    /**
     * @type {{
     *   resetKey?: string,
     *   rows?: any[],
     *   columns?: { key: string, label: string, mono?: boolean, status?: boolean, fallback?: string }[],
     *   cols?: number,
     *   emptyText?: string,
     *   showCluster?: boolean,
     *   namespaced?: boolean,
     *   nowrap?: boolean,
     *   actionsFor?: (row: any) => any[],
     *   ondetails?: (row: any) => void,
     *   ondelete?: (row: any) => void,
     *   deleteNoun?: string,
     *   head?: import("svelte").Snippet,
     *   row?: import("svelte").Snippet<[any]>,
     * }}
     */
    let {
        resetKey = "",
        rows = [],
        columns = [],
        cols,
        emptyText = "No resources found",
        showCluster = false,
        namespaced = true,
        nowrap = false,
        actionsFor,
        ondetails,
        ondelete,
        deleteNoun = "resource",
        head,
        row,
    } = $props();

    /** @param {any} r */
    const defaultActions = (r) => [
        { icon: "details", title: "Details", onclick: () => ondetails?.(r) },
        // Delete is optional: some generic resources are read-only here.
        ...(ondelete
            ? [
                  {
                      icon: "delete",
                      title: "Delete " + deleteNoun,
                      danger: true,
                      onclick: () => ondelete?.(r),
                  },
              ]
            : []),
    ];

    /** @param {any} r */
    const rowActions = (r) => (actionsFor ? actionsFor(r) : defaultActions(r));

    // Key by context (unique per kubeconfig); cluster names can repeat across
    // contexts. Cluster-scoped resources (nodes) carry no namespace.
    /** @param {any} r */
    const rowKey = (r) =>
        namespaced
            ? `${r.context}/${r.namespace}/${r.name}`
            : `${r.context}/${r.name}`;

    let leadCols = $derived((showCluster ? 1 : 0) + (namespaced ? 1 : 0) + 1);
    let spanCols = $derived(leadCols + (row ? (cols ?? 0) : columns.length));
</script>

<div class="table-wrap" class:nowrap>
    <table>
        <thead>
            <tr>
                {#if showCluster}<th>Cluster</th>{/if}
                {#if namespaced}<th>Namespace</th>{/if}
                <th>Name</th>
                {#if head}
                    {@render head()}
                {:else}
                    {#each columns as column (column.key)}
                        <th>{column.label}</th>
                    {/each}
                {/if}
            </tr>
        </thead>
        <tbody>
            {#if rows.length === 0}
                <tr>
                    <td colspan={spanCols} class="empty">{emptyText}</td>
                </tr>
            {:else}
                {#each rows.slice(0, win.limit) as r (rowKey(r))}
                    <tr>
                        {#if showCluster}
                            <td class="cluster">{r.cluster || r.context}</td>
                        {/if}
                        {#if namespaced}<td class="dim">{r.namespace}</td>{/if}
                        <td class="bright">
                            <RowActions name={r.name} actions={rowActions(r)} />
                        </td>
                        {#if row}
                            {@render row(r)}
                        {:else}
                            {#each columns as column (column.key)}
                                <td
                                    class:mono={column.mono}
                                    class:dim={!column.status}
                                >
                                    {#if column.status}
                                        <StatusBadge
                                            status={r[column.key] ??
                                                column.fallback ??
                                                "—"}
                                        />
                                    {:else}
                                        {r[column.key] ??
                                            column.fallback ??
                                            "—"}
                                    {/if}
                                </td>
                            {/each}
                        {/if}
                    </tr>
                {/each}
                {#if rows.length > win.limit}
                    <tr use:win.sentinel>
                        <td colspan={spanCols} class="empty"
                            >Loading {rows.length - win.limit} more…</td
                        >
                    </tr>
                {/if}
            {/if}
        </tbody>
    </table>
</div>

<style>
    /* Opt-in for resources with many wide columns (generic config-mode tables,
       CronJobs): scroll horizontally rather than wrap. (Shared table chrome
       lives in style.css.) */
    .table-wrap.nowrap {
        overflow: auto;
    }
    .table-wrap.nowrap th,
    .table-wrap.nowrap td {
        white-space: nowrap;
    }
</style>
