<script>
    import { windowed } from "./windowing.svelte.js";

    /** @type {{ events?: import("../../wailsjs/go/models").core.EventListInfo[], showCluster?: boolean, resetKey?: string }} */
    let { events = [], showCluster = false, resetKey = "" } = $props();

    const win = windowed(150, 150, () => resetKey);
</script>

<div class="table-wrap">
    <table>
        <thead>
            <tr>
                {#if showCluster}<th>Cluster</th>{/if}
                <th>Type</th>
                <th>Reason</th>
                <th>Object</th>
                <th>Namespace</th>
                <th>Age</th>
                <th>Count</th>
                <th>Message</th>
            </tr>
        </thead>
        <tbody>
            {#if events.length === 0}
                <tr>
                    <td colspan={showCluster ? 8 : 7} class="empty"
                        >No events found</td
                    >
                </tr>
            {:else}
                <!-- Keyed by index: events carry no stable unique id in the DTO. -->
                {#each events.slice(0, win.limit) as ev, i (i)}
                    <tr>
                        {#if showCluster}<td class="cluster"
                                >{ev.cluster || ev.context}</td
                            >{/if}
                        <td class={ev.type === "Warning" ? "warn" : "dim"}
                            >{ev.type}</td
                        >
                        <td class="bright">{ev.reason}</td>
                        <td class="mono">{ev.object}</td>
                        <td class="dim">{ev.namespace}</td>
                        <td class="dim">{ev.age}</td>
                        <td class="dim">{ev.count}</td>
                        <td class="msg">{ev.message}</td>
                    </tr>
                {/each}
                {#if events.length > win.limit}
                    <tr use:win.sentinel>
                        <td colspan={showCluster ? 8 : 7} class="empty"
                            >Loading {events.length - win.limit} more…</td
                        >
                    </tr>
                {/if}
            {/if}
        </tbody>
    </table>
</div>

<style>
    .table-wrap {
        border: 1px solid var(--surface-2);
        border-radius: 8px;
        overflow: hidden;
    }
    table {
        width: 100%;
        border-collapse: collapse;
        font-size: 0.82rem;
    }
    thead tr {
        background: var(--surface);
    }
    th {
        padding: 10px 16px;
        text-align: left;
        font-size: 0.7rem;
        text-transform: uppercase;
        letter-spacing: 0.05em;
        color: var(--text-dim);
    }
    td {
        padding: 10px 16px;
        border-top: 1px solid var(--surface-2);
        vertical-align: top;
    }
    tr:hover td {
        background: rgba(255, 255, 255, 0.02);
    }
    tr:nth-child(even) td {
        background: rgba(255, 255, 255, 0.01);
    }

    .bright {
        color: var(--text-bright);
    }
    .dim {
        color: var(--text-dim);
    }
    .warn {
        color: var(--warn);
    }
    .cluster {
        color: var(--text-dim);
        font-size: 0.78rem;
    }
    .mono {
        font-family: monospace;
        font-size: 0.75rem;
        color: var(--text-soft);
    }
    .msg {
        color: var(--text-mid);
        white-space: pre-wrap;
        word-break: break-word;
    }
    .empty {
        text-align: center;
        padding: 32px;
        color: var(--text-muted);
    }
</style>
