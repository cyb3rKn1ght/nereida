<script>
    import { untrack } from "svelte";
    import Modal from "./Modal.svelte";
    import {
        GetNamespaces,
        CreateResourceYAML,
    } from "../../wailsjs/go/main/App";

    /**
     * `target` is captured at open time (kind/label/skeleton + the seeded
     * cluster/namespace), so a tab switch underneath doesn't change the
     * manifest's destination. `contexts` are the clusters the user may target.
     * @type {{
     *   target: { kind: string, label: string, skeleton: string, context: string, namespaces: string[], namespace: string },
     *   contexts: string[],
     *   onclose: () => void,
     *   onapplied: () => Promise<any> | any,
     * }}
     */
    let { target, contexts, onclose, onapplied } = $props();

    let context = $state(untrack(() => target.context));
    let namespace = $state(untrack(() => target.namespace));
    // Namespaces for the single selected create-context. Using the cross-cluster
    // union would let the user pick a namespace absent from the target cluster,
    // so this is scoped to `context` and reloaded when it changes.
    let namespaces = $state(untrack(() => target.namespaces));
    let draft = $state(untrack(() => target.skeleton));
    let error = $state("");
    let running = $state(false);

    // Load the namespaces for whichever cluster the dialog is targeting.
    async function loadNamespaces() {
        const ctx = context;
        if (!ctx) {
            namespaces = [];
            return;
        }
        let items;
        try {
            const res = await GetNamespaces([ctx]);
            items = (res?.items ?? []).filter((n) => n);
        } catch {
            return; // keep the seeded list; submit still validates server-side
        }
        if (ctx !== context) return; // cluster changed mid-flight
        namespaces = items;
        // Keep the chosen namespace valid for the (possibly different) cluster.
        if (namespace && !namespaces.includes(namespace)) {
            namespace = namespaces.includes("default")
                ? "default"
                : (namespaces[0] ?? "");
        }
    }

    // Reload per-context namespaces on open and whenever the cluster changes.
    $effect(() => {
        context;
        untrack(() => loadNamespaces());
    });

    async function submit() {
        running = true;
        error = "";
        try {
            await CreateResourceYAML(
                context,
                target.kind,
                namespace.trim(),
                draft,
            );
            onclose();
            await onapplied();
        } catch (err) {
            error = String(err);
        } finally {
            running = false;
        }
    }
</script>

<Modal title={`New ${target.label}`} {onclose}>
    <div class="create-dialog">
        <div class="create-fields">
            <label>
                Cluster
                <select bind:value={context}>
                    {#each contexts as c (c)}
                        <option value={c}>{c}</option>
                    {/each}
                </select>
            </label>
            <label>
                Namespace
                <select bind:value={namespace}>
                    {#each namespaces as ns (ns)}
                        <option value={ns}>{ns}</option>
                    {/each}
                </select>
            </label>
        </div>
        <textarea
            class="create-yaml"
            bind:value={draft}
            spellcheck="false"
            autocomplete="off"
        ></textarea>
        {#if error}
            <div class="dialog-error">{error}</div>
        {/if}
        <div class="scale-actions">
            <button class="ghost" onclick={onclose} disabled={running}>
                Cancel
            </button>
            <button
                class="primary"
                onclick={submit}
                disabled={running || !context || draft.trim() === ""}
            >
                {running ? "Creating…" : `Create ${target.label}`}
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
    select {
        background: var(--surface);
        border: 1px solid var(--border-2);
        border-radius: 6px;
        padding: 6px 12px;
        color: var(--text);
        font-family: inherit;
        font-size: 0.82rem;
        line-height: 1.4;
        box-sizing: border-box;
        outline: none;
        transition: border-color 0.15s;
        appearance: none;
        -webkit-appearance: none;
        padding-right: 30px;
        background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='10' height='10' viewBox='0 0 10 10'%3E%3Cpath d='M1 3l4 4 4-4' stroke='%2371717a' stroke-width='1.5' fill='none' stroke-linecap='round' stroke-linejoin='round'/%3E%3C/svg%3E");
        background-repeat: no-repeat;
        background-position: right 10px center;
    }
    select:focus {
        border-color: var(--text-dim);
    }
    .create-dialog {
        flex: 1;
        min-height: 0;
        padding: 14px;
        display: flex;
        flex-direction: column;
        gap: 12px;
    }
    .create-fields {
        display: flex;
        gap: 10px;
    }
    .create-fields label {
        display: flex;
        flex-direction: column;
        gap: 4px;
        font-size: 0.68rem;
        text-transform: uppercase;
        letter-spacing: 0.06em;
        color: var(--text-dim);
    }
    .create-yaml {
        flex: 1;
        min-height: 0;
        box-sizing: border-box;
        resize: none;
        background: var(--bg);
        border: 1px solid var(--border-2);
        border-radius: 6px;
        padding: 10px;
        color: var(--text);
        font-family: var(--font-mono);
        font-size: 0.78rem;
        line-height: 1.45;
        white-space: pre;
        tab-size: 2;
    }
    .create-yaml:focus {
        outline: none;
        border-color: var(--focus);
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
</style>
