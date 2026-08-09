<script>
    import { untrack } from "svelte";
    import {
        GetSecretYAMLUnredacted,
        ApplyResourceYAML,
    } from "../../wailsjs/go/main/App";
    import { yamlFetch } from "./kinds.js";
    import { computeDiff } from "./diff.js";

    /**
     * @type {{
     *   kind: "pod" | "deployment" | "statefulset" | "daemonset" | "job" | "cronjob" | "pvc" | "ingress" | "hpa" | "service" | "configmap" | "secret" | "node",
     *   item: any,
     *   active: boolean,
     * }}
     */
    let { kind, item, active } = $props();

    // Every kind the catalog can fetch YAML for is also editable via
    // ApplyResourceYAML, so `editable` derives directly from the fetch map.
    const editable = $derived(kind in yamlFetch);

    let yamlText = $state("");
    let yamlErr = $state("");
    let yamlLoaded = $state(false);

    let editing = $state(false);
    let draft = $state("");
    // The text the draft started from — equals the served YAML for most kinds,
    // but the unredacted manifest for Secrets, so the diff compares real values.
    let editBaseline = $state("");
    let saving = $state(false);
    let saveErr = $state("");
    let ignored = $state([]);

    // Apply is a full typed update with a large blast radius.
    let reviewing = $state(false);
    /** @type {{ type: "same" | "add" | "del" | "gap", text: string }[]} */
    let diff = $state([]);
    let diffChanges = $derived(
        diff.filter((d) => d.type === "add" || d.type === "del").length,
    );

    // Secret-only: values are redacted by default; Reveal fetches the clear
    // manifest on demand. The unredacted YAML stays out of the assistant — it
    // only ever exists in this view.
    let revealed = $state(false);
    let revealedYaml = $state("");
    let revealErr = $state("");
    let revealing = $state(false);

    async function startEdit() {
        saveErr = "";
        ignored = [];
        if (kind === "secret") {
            // Humans edit real values, not the redacted view. Load the
            // unredacted manifest on demand (GUI-only path).
            try {
                if (revealedYaml === "") {
                    revealedYaml = await GetSecretYAMLUnredacted(
                        item.context ?? "",
                        item.namespace,
                        item.name,
                    );
                }
                editBaseline = revealedYaml;
            } catch (e) {
                saveErr = String(e);
                return;
            }
        } else {
            editBaseline = yamlText;
        }
        draft = editBaseline;
        editing = true;
        reviewing = false;
    }
    function cancelEdit() {
        editing = false;
        reviewing = false;
        saveErr = "";
    }
    // Apply → review the diff first; Confirm in the review runs saveEdit.
    function reviewEdit() {
        diff = computeDiff(editBaseline, draft);
        saveErr = "";
        reviewing = true;
    }
    function backToEdit() {
        reviewing = false;
    }
    async function saveEdit() {
        saving = true;
        saveErr = "";
        try {
            ignored =
                (await ApplyResourceYAML(
                    item.context ?? "",
                    kind,
                    kind === "node" ? "" : (item.namespace ?? ""),
                    item.name,
                    draft,
                )) ?? [];
            editing = false;
            reviewing = false;
            // A secret's revealed copy is now stale; force a fresh fetch on the
            // next reveal/edit and drop back to the redacted view.
            if (kind === "secret") {
                revealed = false;
                revealedYaml = "";
            }
            // Re-fetch so the view shows the server's canonical manifest after the apply.
            yamlLoaded = false;
            yamlText = "";
            await loadYaml();
        } catch (e) {
            saveErr = String(e);
            // Drop back to the editable textarea so the user can see the error and adjust.
            reviewing = false;
        } finally {
            saving = false;
        }
    }

    async function toggleReveal() {
        if (revealed) {
            revealed = false;
            return;
        }
        if (revealedYaml === "") {
            revealing = true;
            revealErr = "";
            try {
                revealedYaml = await GetSecretYAMLUnredacted(
                    item.context ?? "",
                    item.namespace,
                    item.name,
                );
            } catch (e) {
                revealErr = String(e);
                return;
            } finally {
                revealing = false;
            }
        }
        revealed = true;
    }

    async function loadYaml() {
        if (yamlLoaded) return;
        yamlLoaded = true;
        try {
            // yamlFetch normalizes the cluster-scoped Node signature, so every
            // kind dispatches the same way here.
            yamlText = await yamlFetch[kind](
                item.context ?? "",
                item.namespace,
                item.name,
            );
            yamlErr = "";
        } catch (e) {
            yamlErr = String(e);
            // Allow a retry: clear the loaded flag so the effect (on tab
            // re-open) or the Retry button can fetch again.
            yamlLoaded = false;
        }
    }

    // Lazy-load the YAML the first time the tab is opened.
    $effect(() => {
        if (active) untrack(loadYaml);
    });
</script>

{#if yamlErr}
    <div class="yaml-error">
        <div class="error">{yamlErr}</div>
        <button class="btn" onclick={loadYaml}>Retry</button>
    </div>
{:else if !yamlLoaded || yamlText === ""}
    <div class="muted">Loading YAML…</div>
{:else if editing && reviewing}
    <!-- Confirmation diff: nothing is written until Confirm apply. -->
    <div class="yaml-bar">
        <span class="muted"
            >Review {diffChanges} changed {diffChanges === 1 ? "line" : "lines"} —
            applied with a typed update.</span
        >
        <div class="spacer"></div>
        <button class="btn primary" onclick={saveEdit} disabled={saving}
            >{saving ? "Applying…" : "Confirm apply"}</button
        >
        <button class="btn ghost" onclick={backToEdit} disabled={saving}
            >Back</button
        >
    </div>
    {#if saveErr}
        <div class="error">{saveErr}</div>
    {/if}
    <pre class="yaml diff">{#each diff as line, i (i)}<span
                class="diff-{line.type}"
                >{line.type === "add"
                    ? "+ "
                    : line.type === "del"
                      ? "- "
                      : line.type === "gap"
                        ? "  "
                        : "  "}{line.text}
</span>{/each}</pre>
{:else if editing}
    <div class="yaml-bar">
        <span class="muted">Editing — Apply shows a diff to confirm.</span>
        <div class="spacer"></div>
        <button
            class="btn"
            onclick={reviewEdit}
            disabled={saving || draft === editBaseline}>Apply…</button
        >
        <button class="btn ghost" onclick={cancelEdit} disabled={saving}
            >Cancel</button
        >
    </div>
    {#if saveErr}
        <div class="error">{saveErr}</div>
    {/if}
    <textarea
        class="yaml-edit"
        bind:value={draft}
        spellcheck="false"
        autocomplete="off"
    ></textarea>
{:else}
    {#if editable}
        <div class="yaml-bar">
            <div class="spacer"></div>
            <button class="btn" onclick={startEdit}>Edit</button>
        </div>
    {/if}
    {#if kind === "secret"}
        <div class="yaml-bar">
            <span class="muted"
                >{revealed
                    ? "Values are shown in the clear. The AI assistant only ever sees them redacted."
                    : "Values are redacted."}</span
            >
            <div class="spacer"></div>
            <button
                class="btn ghost"
                onclick={toggleReveal}
                disabled={revealing}
                >{revealing
                    ? "Revealing…"
                    : revealed
                      ? "Hide values"
                      : "Reveal values"}</button
            >
        </div>
        {#if revealErr}
            <div class="error">{revealErr}</div>
        {/if}
    {/if}
    {#if ignored.length > 0}
        <div class="warn-box">
            The server ignored changes to {ignored.length === 1
                ? "this field"
                : "these fields"} — they're immutable or server-managed, so the edit
            had no effect:
            <ul>
                {#each ignored as path (path)}
                    <li><code>{path}</code></li>
                {/each}
            </ul>
        </div>
    {/if}
    <pre class="yaml">{kind === "secret" && revealed
            ? revealedYaml
            : yamlText}</pre>
{/if}

<style>
    .yaml {
        margin: 0;
        font-family: var(--font-mono);
        font-size: 0.78rem;
        line-height: 1.45;
        color: var(--text-mid);
        white-space: pre;
    }
    .yaml.diff {
        overflow: auto;
    }
    .yaml.diff span {
        display: block;
        white-space: pre-wrap;
        word-break: break-word;
    }
    .diff-add {
        background: var(--ok-bg);
        color: #86efac;
    }
    .diff-del {
        background: var(--danger-bg);
        color: var(--danger-soft);
    }
    .diff-gap {
        color: var(--text-muted);
        font-style: italic;
    }
    .diff-same {
        color: var(--text-dim);
    }

    .yaml-bar {
        display: flex;
        align-items: center;
        gap: 8px;
        margin-bottom: 10px;
    }
    .yaml-bar .spacer {
        flex: 1;
    }
    .btn {
        background: var(--focus);
        border: 1px solid var(--focus);
        border-radius: 6px;
        padding: 4px 12px;
        color: #fff;
        cursor: pointer;
        font-family: inherit;
        font-size: 0.78rem;
    }
    .btn:hover:not(:disabled) {
        background: var(--accent-strong);
    }
    .btn.ghost {
        background: transparent;
        border-color: var(--border-2);
        color: var(--text);
    }
    .btn.ghost:hover:not(:disabled) {
        background: var(--surface-2);
    }
    .btn:disabled {
        opacity: 0.5;
        cursor: default;
    }
    .yaml-edit {
        width: 100%;
        min-height: 55vh;
        box-sizing: border-box;
        resize: vertical;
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
    .yaml-edit:focus {
        outline: none;
        border-color: var(--focus);
    }
    .warn-box {
        margin-bottom: 10px;
        padding: 8px 10px;
        border: 1px solid var(--warn-border);
        background: var(--warn-bg);
        border-radius: 6px;
        color: #fde68a;
        font-size: 0.78rem;
        line-height: 1.4;
    }
    .warn-box ul {
        margin: 4px 0 0;
        padding-left: 18px;
    }
    .warn-box code {
        font-family: var(--font-mono);
        color: #fef3c7;
    }

    .muted {
        color: var(--text-muted);
        font-size: 0.8rem;
    }
    .error {
        color: var(--danger);
        font-size: 0.8rem;
    }
    .yaml-error {
        display: flex;
        align-items: center;
        gap: 0.75rem;
        padding: 0.75rem;
    }
</style>
