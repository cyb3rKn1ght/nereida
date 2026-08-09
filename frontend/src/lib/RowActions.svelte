<script>
    import Icon from "./Icon.svelte";

    // The interactive name cell shared by every resource table: a coloured name
    // that reveals a floating toolbar of actions on hover/focus. Each table
    // passes the row name plus a list of actions instead of re-implementing the
    // markup and CSS.
    /**
     * @typedef {{
     *   title: string,
     *   icon?: "details" | "logs" | "exec" | "portforward" | "delete" | "restart" | "rollback" | "scale" | "drain",
     *   glyph?: string,
     *   label?: string,
     *   danger?: boolean,
     *   onclick: () => void,
     * }} RowAction
     * @type {{ name: string, actions: RowAction[] }}
     */
    let { name, actions } = $props();
</script>

<span class="name-wrap">
    <span class="hover-actions">
        {#each actions as action (action.title)}
            <button
                class:danger={action.danger}
                title={action.title}
                aria-label={action.label ?? action.title}
                onclick={action.onclick}
            >
                {#if action.icon}
                    <Icon name={action.icon} />
                {:else}
                    {action.glyph}
                {/if}
            </button>
        {/each}
    </span>
    <span class="name-text">{name}</span>
</span>

<style>
    .name-wrap {
        position: relative;
        display: inline-block;
        cursor: pointer;
    }
    /* Light blue signals the name is interactive (reveals the floating
       action toolbar on hover). */
    .name-text {
        color: var(--accent);
    }
    .name-wrap:hover .name-text {
        color: var(--accent-hover);
    }
    .hover-actions {
        position: absolute;
        top: 50%;
        left: 0;
        display: flex;
        gap: 4px;
        padding: 4px;
        background: var(--surface);
        border: 1px solid var(--border-2);
        border-radius: 7px;
        box-shadow: 0 6px 16px rgba(0, 0, 0, 0.45);
        opacity: 0;
        transform: translate(0, calc(-50% + 4px));
        pointer-events: none;
        transition:
            opacity 0.12s,
            transform 0.12s;
        z-index: 5;
    }
    .name-wrap:hover .hover-actions,
    .name-wrap:focus-within .hover-actions {
        opacity: 1;
        transform: translateY(-50%);
        pointer-events: auto;
    }
    .hover-actions button {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        width: 26px;
        height: 26px;
        padding: 0;
        background: var(--surface-2);
        border: 1px solid var(--border-2);
        border-radius: 5px;
        color: var(--text-soft);
        cursor: pointer;
        transition:
            background 0.12s,
            color 0.12s;
    }
    .hover-actions button:focus-visible {
        outline: 2px solid var(--focus);
        outline-offset: 1px;
    }
    .hover-actions button:hover {
        background: var(--border-2);
        color: var(--text-bright);
        border-color: var(--border-3);
    }
    .hover-actions button.danger:hover {
        background: var(--danger-bg);
        color: var(--danger);
        border-color: var(--danger-border);
    }
</style>
