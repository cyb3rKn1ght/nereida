<script>
    /** @type {{ status?: string }} */
    let { status = "" } = $props();

    /** @type {Record<string, string>} */
    const colors = {
        // Pod phases / container states.
        Running: "badge-running",
        Pending: "badge-pending",
        Failed: "badge-failed",
        Succeeded: "badge-success",
        Completed: "badge-success",
        Complete: "badge-success",
        Bound: "badge-success",
        Lost: "badge-failed",
        Suspended: "badge-pending",
        Terminating: "badge-terminating",
        CrashLoopBackOff: "badge-failed",
        ImagePullBackOff: "badge-failed",
        ErrImagePull: "badge-failed",
        Error: "badge-failed",
        Unknown: "badge-pending",
        // Node readiness — shares the same pill styling as pods.
        Ready: "badge-running",
        NotReady: "badge-pending",
    };

    // Exact match first; otherwise fall back to the leading segment.
    let cls = $derived(
        colors[status] ?? colors[status.split(",")[0]] ?? "badge-default",
    );
</script>

<span class="badge {cls}">{status}</span>

<style>
    .badge {
        display: inline-block;
        padding: 1px 8px;
        border-radius: 9999px;
        font-size: 0.7rem;
        border: 1px solid;
    }
    .badge-running {
        background: var(--ok-bg);
        color: var(--ok);
        border-color: #166534;
    }
    .badge-pending {
        background: var(--warn-bg);
        color: var(--warn);
        border-color: #92400e;
    }
    .badge-failed {
        background: var(--danger-bg);
        color: var(--danger);
        border-color: var(--danger-border);
    }
    .badge-success {
        background: #172554;
        color: #60a5fa;
        border-color: #1e40af;
    }
    .badge-terminating {
        background: var(--surface-2);
        color: var(--text-mid);
        border-color: var(--text-muted);
    }
    .badge-default {
        background: var(--surface);
        color: var(--text-soft);
        border-color: var(--border-2);
    }
</style>
