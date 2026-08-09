<script>
    import OverviewTab from "./OverviewTab.svelte";
    import YamlTab from "./YamlTab.svelte";

    /**
     * Selected row, loosely typed by kind. The tabs own their own data loading
     * and (for YAML) the edit/review/apply flow; this shell just switches
     * between them and keeps both mounted so their state survives tab changes.
     * @type {{ kind: "pod" | "deployment" | "statefulset" | "daemonset" | "job" | "cronjob" | "pvc" | "ingress" | "hpa" | "service" | "configmap" | "secret" | "node", item: any }}
     */
    let { kind, item } = $props();

    let tab = $state("overview");
</script>

<div class="detail">
    <nav class="tabs">
        <button
            class:active={tab === "overview"}
            onclick={() => (tab = "overview")}>Overview</button
        >
        <button class:active={tab === "yaml"} onclick={() => (tab = "yaml")}
            >YAML</button
        >
    </nav>

    <div class="pane" class:hidden={tab !== "overview"}>
        <OverviewTab {kind} {item} />
    </div>
    <div class="pane" class:hidden={tab !== "yaml"}>
        <YamlTab {kind} {item} active={tab === "yaml"} />
    </div>
</div>

<style>
    .detail {
        flex: 1;
        min-height: 0;
        display: flex;
        flex-direction: column;
    }
    .tabs {
        display: flex;
        gap: 2px;
        padding: 0 12px;
        border-bottom: 1px solid var(--surface-2);
    }
    .tabs button {
        background: transparent;
        border: none;
        border-bottom: 2px solid transparent;
        padding: 8px 12px;
        color: var(--text-dim);
        font-family: inherit;
        font-size: 0.8rem;
        cursor: pointer;
    }
    .tabs button:hover {
        color: var(--text);
    }
    .tabs button.active {
        color: var(--text-bright);
        border-bottom-color: var(--focus);
    }

    .pane {
        flex: 1;
        min-height: 0;
        overflow: auto;
        padding: 14px;
    }
    .hidden {
        display: none;
    }
</style>
