<script>
    // A usage bar, shared by the Pods and Nodes tables.
    /**
     * @type {{ fill?: number, kind?: "cpu" | "mem", danger?: boolean, title?: string }}
     */
    let { fill = 0, kind = "cpu", danger = false, title = "" } = $props();
</script>

<div
    class="metric"
    data-tooltip={title}
    aria-label={title}
    role="meter"
    aria-valuemin="0"
    aria-valuemax="100"
    aria-valuenow={fill}
>
    <div class="bar">
        <div class="bar-fill {kind}" class:danger style="width:{fill}%"></div>
    </div>
</div>

<style>
    .metric {
        display: flex;
        align-items: center;
        position: relative;
        width: min(128px, 100%);
        min-width: 72px;
    }
    .metric::after {
        content: attr(data-tooltip);
        position: absolute;
        top: calc(100% + 8px);
        left: 0;
        z-index: 20;
        max-width: 320px;
        width: max-content;
        padding: 6px 8px;
        border: 1px solid var(--border-2);
        border-radius: 6px;
        background: var(--bg-raised);
        color: var(--text);
        box-shadow: 0 8px 22px rgba(0, 0, 0, 0.35);
        font-size: 0.72rem;
        line-height: 1.25;
        opacity: 0;
        pointer-events: none;
        transform: translateY(-2px);
        transition:
            opacity 60ms ease 80ms,
            transform 60ms ease 80ms;
        white-space: normal;
    }
    .metric:hover::after,
    .metric:focus-visible::after {
        opacity: 1;
        transform: translateY(0);
    }
    .bar {
        flex: 1;
        height: 6px;
        background: var(--surface-2);
        border-radius: 3px;
        overflow: hidden;
    }
    .bar-fill {
        height: 100%;
        border-radius: 3px;
    }
    .bar-fill.cpu {
        background: #38bdf8;
    }
    .bar-fill.mem {
        background: #a78bfa;
    }
    /* Declared last so it overrides the cpu/mem colour at equal specificity. */
    .bar-fill.danger {
        background: var(--danger);
    }
</style>
