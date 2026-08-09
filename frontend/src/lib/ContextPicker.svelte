<script>
    // Multi-select checklist for kubeconfig contexts.
    /**
     * @typedef {import("../../wailsjs/go/models").core.ContextInfo} ContextInfo
     * @typedef {import("../../wailsjs/go/models").core.ContextError} ContextError
     * @type {{
     *   contexts?: ContextInfo[],
     *   selected?: string[],
     *   errors?: ContextError[],
     *   disabled?: boolean,
     *   onchange?: (selected: string[]) => void,
     * }}
     */
    let {
        contexts = [],
        selected = [],
        errors = [],
        disabled = false,
        onchange,
    } = $props();

    // Map a context name to its current connection/fetch error, for inline markers.
    /** @type {Record<string, string>} */
    let errorByContext = $derived(
        Object.fromEntries(errors.map((e) => [e.context, e.error])),
    );
    // True when a selected context is failing, so the closed trigger can warn.
    let selectedHasError = $derived(selected.some((n) => errorByContext[n]));

    let open = $state(false);
    /** @type {HTMLElement} */
    let root;
    /** @type {HTMLElement | undefined} */
    let popoverEl = $state();

    // Move focus into the list when it opens and back to the trigger when it closes.
    let wasOpen = false;
    $effect(() => {
        if (open && popoverEl) {
            const first = popoverEl.querySelector(
                'input[type="checkbox"]:not([disabled]), input[type="checkbox"]',
            );
            queueMicrotask(() => /** @type {HTMLElement} */ (first)?.focus());
        } else if (!open && wasOpen) {
            /** @type {HTMLElement | null} */ (
                root?.querySelector(".trigger")
            )?.focus();
        }
        wasOpen = open;
    });

    function onPopoverKey(e) {
        if (e.key === "Escape") {
            e.preventDefault();
            open = false;
            return;
        }
        if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
        e.preventDefault();
        const inputs = [
            ...(popoverEl?.querySelectorAll('input[type="checkbox"]') ?? []),
        ];
        if (inputs.length === 0) return;
        const i = inputs.indexOf(document.activeElement);
        const delta = e.key === "ArrowDown" ? 1 : -1;
        const next = inputs[(i + delta + inputs.length) % inputs.length];
        /** @type {HTMLElement} */ (next)?.focus();
    }

    /** @param {string} name */
    function toggle(name) {
        const has = selected.includes(name);
        // Keep at least one context selected — an empty set has nothing to show.
        if (has && selected.length === 1) return;
        const next = has
            ? selected.filter((n) => n !== name)
            : [...selected, name];
        onchange?.(next);
    }

    // While open, close on an outside click and handle keyboard navigation at the document level.
    $effect(() => {
        if (!open) return;
        /** @param {MouseEvent} e */
        const onDocClick = (e) => {
            if (root && !root.contains(/** @type {Node} */ (e.target))) {
                open = false;
            }
        };
        document.addEventListener("mousedown", onDocClick);
        document.addEventListener("keydown", onPopoverKey);
        return () => {
            document.removeEventListener("mousedown", onDocClick);
            document.removeEventListener("keydown", onPopoverKey);
        };
    });
</script>

<div class="context-picker" bind:this={root}>
    <button
        class="trigger"
        {disabled}
        onclick={() => (open = !open)}
        aria-haspopup="true"
        aria-expanded={open}
    >
        Contexts: {selected.length}/{contexts.length}
        {#if selectedHasError}
            <span
                class="trigger-error"
                aria-label="connection error"
                title="A selected context failed to connect">⚠</span
            >
        {/if}
        <svg
            class="caret"
            width="10"
            height="10"
            viewBox="0 0 10 10"
            aria-hidden="true"
        >
            <path
                d="M1 3l4 4 4-4"
                stroke="#71717a"
                stroke-width="1.5"
                fill="none"
                stroke-linecap="round"
                stroke-linejoin="round"
            />
        </svg>
    </button>

    {#if open}
        <!-- A labelled group of checkboxes (not a menu). -->
        <div
            class="popover"
            role="group"
            aria-label="Contexts"
            bind:this={popoverEl}
        >
            {#if contexts.length === 0}
                <div class="empty">No contexts</div>
            {:else}
                {#each contexts as ctx (ctx.name)}
                    <label class="row">
                        <input
                            type="checkbox"
                            checked={selected.includes(ctx.name)}
                            disabled={selected.length === 1 &&
                                selected.includes(ctx.name)}
                            onchange={() => toggle(ctx.name)}
                            title={selected.length === 1 &&
                            selected.includes(ctx.name)
                                ? "At least one context must stay selected"
                                : ""}
                        />
                        <span class="name">{ctx.name}</span>
                        {#if ctx.cluster && ctx.cluster !== ctx.name}
                            <span class="cluster">({ctx.cluster})</span>
                        {/if}
                        {#if errorByContext[ctx.name]}
                            <span
                                class="row-error"
                                title={errorByContext[ctx.name]}
                                >⚠ can’t connect</span
                            >
                        {/if}
                    </label>
                {/each}
            {/if}
        </div>
    {/if}
</div>

<style>
    .context-picker {
        position: relative;
    }
    .trigger {
        display: inline-flex;
        align-items: center;
        gap: 8px;
        background: var(--surface);
        border: 1px solid var(--border-2);
        border-radius: 6px;
        padding: 6px 12px;
        color: var(--text);
        font-family: inherit;
        font-size: 0.82rem;
        line-height: 1.4;
        box-sizing: border-box;
        cursor: pointer;
        white-space: nowrap;
    }
    .trigger:hover:not(:disabled) {
        border-color: var(--text-dim);
    }
    .trigger:disabled {
        opacity: 0.6;
        cursor: default;
    }
    .caret {
        display: block;
        flex: none;
    }
    .trigger-error {
        color: var(--warn);
        font-size: 0.82rem;
        line-height: 1;
        flex: none;
    }
    .popover {
        position: absolute;
        top: calc(100% + 4px);
        left: 0;
        z-index: 20;
        min-width: 220px;
        max-height: 320px;
        overflow: auto;
        background: var(--surface);
        border: 1px solid var(--border-2);
        border-radius: 8px;
        padding: 6px;
        box-shadow: 0 8px 24px rgba(0, 0, 0, 0.5);
    }
    .row {
        display: flex;
        align-items: center;
        gap: 8px;
        padding: 6px 8px;
        border-radius: 5px;
        cursor: pointer;
        font-size: 0.82rem;
        color: var(--text);
    }
    .row:hover {
        background: var(--surface-2);
    }
    .row input {
        accent-color: var(--focus);
        cursor: pointer;
    }
    .name {
        color: var(--text-bright);
    }
    .cluster {
        color: var(--text-dim);
        font-size: 0.76rem;
    }
    .row-error {
        margin-left: auto;
        color: var(--warn);
        font-size: 0.72rem;
        white-space: nowrap;
        cursor: help;
    }
    .empty {
        padding: 8px;
        color: var(--text-muted);
        font-size: 0.82rem;
    }
</style>
