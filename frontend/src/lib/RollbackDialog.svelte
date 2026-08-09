<script>
    import { onMount } from "svelte";
    import Modal from "./Modal.svelte";
    import {
        GetDeploymentRevisions,
        GetStatefulSetRevisions,
        GetDaemonSetRevisions,
        RollbackDeployment,
        RollbackStatefulSet,
        RollbackDaemonSet,
    } from "../../wailsjs/go/main/App";

    // Deployments, StatefulSets and DaemonSets share this dialog — only the
    // revisions getter and rollback call differ by kind.
    /**
     * @type {{
     *   target: any,
     *   kind?: "deployment" | "statefulset" | "daemonset",
     *   onclose: () => void,
     *   onapplied: () => Promise<any> | any,
     * }}
     */
    let { target, kind = "deployment", onclose, onapplied } = $props();

    const revisionsGetter = {
        deployment: GetDeploymentRevisions,
        statefulset: GetStatefulSetRevisions,
        daemonset: GetDaemonSetRevisions,
    };
    const applier = {
        deployment: RollbackDeployment,
        statefulset: RollbackStatefulSet,
        daemonset: RollbackDaemonSet,
    };

    /** @type {import("../../wailsjs/go/models").core.RevisionInfo[]} */
    let revisions = $state([]);
    let selected = $state(0); // chosen revision number (0 = none)
    let loading = $state(true);
    let running = $state(false);
    let error = $state("");

    // Rolling to the revision already running is a no-op.
    let selectedIsCurrent = $derived(
        revisions.find((r) => r.revision === selected)?.current ?? false,
    );

    // Load the rollout history once on open. The guard drops a late response if
    // the dialog has already been closed (unmounted) by the time it resolves.
    onMount(() => {
        let cancelled = false;
        (async () => {
            try {
                const revs = await revisionsGetter[kind](
                    target.context,
                    target.namespace,
                    target.name,
                );
                if (cancelled) return;
                revisions = revs;
                // Default to the newest non-current revision — the "previous" one.
                const previous = revs.find((r) => !r.current);
                selected = previous ? previous.revision : 0;
            } catch (err) {
                if (!cancelled) error = String(err);
            } finally {
                if (!cancelled) loading = false;
            }
        })();
        return () => {
            cancelled = true;
        };
    });

    async function apply() {
        if (!selected) return;
        running = true;
        try {
            await applier[kind](
                target.context,
                target.namespace,
                target.name,
                target.uid,
                selected,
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

<Modal
    compact
    title={`Roll back · ${target.namespace}/${target.name}`}
    {onclose}
>
    <div class="rollback-dialog">
        {#if loading}
            <p class="rollback-status">Loading revisions…</p>
        {:else if revisions.length === 0}
            <p class="rollback-status">No rollout history found.</p>
        {:else}
            <p class="rollback-hint">
                Select the revision to roll back to. The pod template is
                reverted to it (rollout undo).
            </p>
            <ul class="revision-list">
                {#each revisions as rev (rev.revision)}
                    <li>
                        <label class:current={rev.current}>
                            <input
                                type="radio"
                                name="revision"
                                value={rev.revision}
                                bind:group={selected}
                            />
                            <span class="rev-body">
                                <span class="rev-head">
                                    <span class="rev-num">#{rev.revision}</span>
                                    <span class="rev-image">{rev.image}</span>
                                    {#if rev.podTemplateHash}
                                        <span class="rev-hash"
                                            >{rev.podTemplateHash}</span
                                        >
                                    {/if}
                                    {#if rev.current}
                                        <span class="rev-current">current</span>
                                    {/if}
                                </span>
                                <span class="rev-meta">
                                    created {rev.age} ago{#if rev.changeCause}
                                        · {rev.changeCause}{/if}
                                </span>
                            </span>
                        </label>
                    </li>
                {/each}
            </ul>
        {/if}
        {#if error}
            <div class="dialog-error">{error}</div>
        {/if}
        <div class="scale-actions">
            <button class="ghost" onclick={onclose} disabled={running}>
                Cancel
            </button>
            <button
                class="primary"
                onclick={apply}
                title={selectedIsCurrent
                    ? "This is the revision already running"
                    : ""}
                disabled={running || !selected || selectedIsCurrent}
            >
                {running ? "Rolling back…" : "Roll back"}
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
    .rollback-dialog {
        padding: 16px;
        display: flex;
        flex-direction: column;
        gap: 14px;
    }
    .rollback-hint,
    .rollback-status {
        margin: 0;
        font-size: 0.78rem;
        color: var(--text-soft);
        line-height: 1.5;
    }
    .revision-list {
        list-style: none;
        margin: 0;
        padding: 0;
        display: flex;
        flex-direction: column;
        gap: 4px;
        max-height: 240px;
        overflow-y: auto;
    }
    .revision-list label {
        display: flex;
        align-items: flex-start;
        gap: 10px;
        padding: 8px 10px;
        border: 1px solid var(--surface-2);
        border-radius: 6px;
        cursor: pointer;
        font-size: 0.8rem;
    }
    .revision-list label:hover {
        border-color: var(--border-2);
        background: rgba(255, 255, 255, 0.02);
    }
    .revision-list input {
        flex: none;
        margin: 2px 0 0; /* nudge onto the first text line */
    }
    .rev-body {
        display: flex;
        flex-direction: column;
        gap: 2px;
        min-width: 0;
    }
    .rev-head {
        display: flex;
        align-items: baseline;
        gap: 8px;
    }
    .rev-num {
        color: var(--text-bright);
        font-weight: 600;
    }
    .rev-image {
        color: #93c5fd;
        font-family: monospace;
        font-size: 0.75rem;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
    }
    .rev-hash {
        flex: none;
        font-family: monospace;
        font-size: 0.68rem;
        color: var(--text-dim);
        background: var(--surface);
        border: 1px solid var(--surface-2);
        border-radius: 4px;
        padding: 0 5px;
    }
    .rev-current {
        flex: none;
        font-size: 0.68rem;
        color: var(--text-soft);
        border: 1px solid var(--border-2);
        border-radius: 4px;
        padding: 0 5px;
        line-height: 1.5;
    }
    .rev-meta {
        color: var(--text-dim);
        font-size: 0.72rem;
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
