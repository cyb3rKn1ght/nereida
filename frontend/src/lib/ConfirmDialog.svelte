<script>
    import Modal from "./Modal.svelte";

    // Presentational: the confirmation flow's state lives in actions.svelte.js;
    // this just renders the current `action` and reports confirm/cancel.
    /**
     * @type {{
     *   action: { verb: string, noun: string, namespace: string, name: string, hint?: string, danger?: boolean },
     *   running: boolean,
     *   error: string,
     *   onconfirm: () => void,
     *   oncancel: () => void,
     * }}
     */
    let { action, running, error, onconfirm, oncancel } = $props();
</script>

<Modal compact title={`${action.verb} ${action.noun}`} onclose={oncancel}>
    <div class="confirm-dialog">
        <p>
            {action.verb}
            {action.noun}
            <strong>{action.namespace}/{action.name}</strong>?
            {#if action.hint}
                <span class="hint">{action.hint}</span>
            {/if}
        </p>
        {#if error}
            <div class="dialog-error">{error}</div>
        {/if}
        <div class="scale-actions">
            <button class="ghost" onclick={oncancel} disabled={running}>
                Cancel
            </button>
            <button
                class={action.danger ? "danger" : "primary"}
                onclick={onconfirm}
                disabled={running}
            >
                {running ? "Working…" : action.verb}
            </button>
        </div>
    </div>
</Modal>

<style>
    button {
        padding: 6px 14px;
        background: var(--surface-2);
        border: 1px solid var(--border-2);
        border-radius: 6px;
        color: var(--text);
        font-family: inherit;
        font-size: 0.82rem;
        cursor: pointer;
        transition: background 0.15s;
    }
    button:hover:not(:disabled) {
        background: var(--border-2);
    }
    button:disabled {
        opacity: 0.5;
        cursor: not-allowed;
    }
    .confirm-dialog {
        padding: 16px;
        display: flex;
        flex-direction: column;
        gap: 16px;
    }
    .confirm-dialog p {
        margin: 0;
        font-size: 0.85rem;
        color: var(--text-mid);
        line-height: 1.5;
    }
    .confirm-dialog strong {
        color: var(--text-bright);
        font-weight: 600;
    }
    .confirm-dialog .hint {
        display: block;
        margin-top: 6px;
        font-size: 0.75rem;
        color: var(--text-dim);
    }
    .dialog-error {
        padding: 8px 10px;
        background: var(--danger-bg);
        border: 1px solid var(--danger-border);
        border-radius: 6px;
        color: var(--danger);
        font-size: 0.78rem;
        line-height: 1.4;
        word-break: break-word;
    }
    .scale-actions {
        display: flex;
        justify-content: flex-end;
        gap: 8px;
    }
    .scale-actions .primary {
        background: var(--accent-stronger);
        border-color: var(--accent-strong);
    }
    .scale-actions .primary:hover:not(:disabled) {
        background: var(--accent-strong);
    }
    .scale-actions .danger {
        background: #7f1d1d;
        border-color: var(--danger-border);
        color: #fecaca;
    }
    .scale-actions .danger:hover:not(:disabled) {
        background: var(--danger-border);
    }
</style>
