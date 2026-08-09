<script>
    import { untrack } from "svelte";
    import Modal from "./Modal.svelte";
    import {
        ScaleDeployment,
        ScaleStatefulSet,
    } from "../../wailsjs/go/main/App";

    /**
     * @type {{
     *   target: import("../../wailsjs/go/models").core.DeploymentInfo | import("../../wailsjs/go/models").core.StatefulSetInfo,
     *   kind?: "deployment" | "statefulset",
     *   onclose: () => void,
     *   onapplied: () => Promise<any> | any,
     * }}
     */
    let { target, kind = "deployment", onclose, onapplied } = $props();

    // Seed the input from the target once; the dialog remounts on each open, so
    // capturing the initial replica count (rather than tracking it) is intended.
    let replicas = $state(untrack(() => target.replicas));
    let error = $state("");

    // A cleared number input binds null.
    let replicasValid = $derived(Number.isInteger(replicas) && replicas >= 0);

    async function apply() {
        if (!replicasValid) {
            error = "Enter a whole replica count (0 or more).";
            return;
        }
        const scale =
            kind === "statefulset" ? ScaleStatefulSet : ScaleDeployment;
        try {
            await scale(
                target.context,
                target.namespace,
                target.name,
                target.uid,
                replicas,
            );
            onclose();
            await onapplied();
        } catch (err) {
            error = String(err);
        }
    }
</script>

<Modal compact title={`Scale · ${target.namespace}/${target.name}`} {onclose}>
    <div class="scale-dialog">
        <label>
            Replicas
            <input type="number" min="0" bind:value={replicas} />
        </label>
        {#if error}
            <div class="dialog-error">{error}</div>
        {/if}
        <div class="scale-actions">
            <button class="ghost" onclick={onclose}>Cancel</button>
            <button class="primary" onclick={apply} disabled={!replicasValid}
                >Apply</button
            >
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
    .scale-dialog {
        padding: 16px;
        display: flex;
        flex-direction: column;
        gap: 16px;
    }
    .scale-dialog label {
        display: flex;
        flex-direction: column;
        gap: 6px;
        font-size: 0.8rem;
        color: var(--text-soft);
    }
    .scale-dialog input {
        background: var(--surface);
        border: 1px solid var(--border-2);
        border-radius: 6px;
        padding: 8px 10px;
        color: var(--text);
        font-family: inherit;
        font-size: 0.9rem;
        width: 100%;
        box-sizing: border-box;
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
</style>
