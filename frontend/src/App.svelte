<script>
    import { onMount, tick } from "svelte";
    import { AssistantShutdown } from "../wailsjs/go/main/App";
    import PodTable from "./lib/PodTable.svelte";
    import DeploymentTable from "./lib/DeploymentTable.svelte";
    import StatefulSetTable from "./lib/StatefulSetTable.svelte";
    import DaemonSetTable from "./lib/DaemonSetTable.svelte";
    import JobTable from "./lib/JobTable.svelte";
    import CronJobTable from "./lib/CronJobTable.svelte";
    import ResourceTable from "./lib/ResourceTable.svelte";
    import ServiceTable from "./lib/ServiceTable.svelte";
    import ConfigMapTable from "./lib/ConfigMapTable.svelte";
    import SecretTable from "./lib/SecretTable.svelte";
    import EventTable from "./lib/EventTable.svelte";
    import NodeTable from "./lib/NodeTable.svelte";
    import Modal from "./lib/Modal.svelte";
    import LogViewer from "./lib/LogViewer.svelte";
    import ExecTerminal from "./lib/ExecTerminal.svelte";
    import PortForwardPanel from "./lib/PortForwardPanel.svelte";
    import DetailView from "./lib/DetailView.svelte";
    import ContextPicker from "./lib/ContextPicker.svelte";
    import AssistantPanel from "./lib/AssistantPanel.svelte";
    import ScaleDialog from "./lib/ScaleDialog.svelte";
    import RollbackDialog from "./lib/RollbackDialog.svelte";
    import CreateDialog from "./lib/CreateDialog.svelte";
    import ConfirmDialog from "./lib/ConfirmDialog.svelte";
    import AwsLoginDialog from "./lib/AwsLoginDialog.svelte";
    import Icon from "./lib/Icon.svelte";
    import { resourceById } from "./lib/resources.js";
    import { createActions } from "./lib/actions.svelte.js";
    import { createAssistantResize } from "./lib/assistantResize.svelte.js";
    import { detailLabels, createConfigs } from "./lib/kinds.js";
    import { nextTabIndex } from "./lib/tabNav.js";
    import { createClusterData } from "./lib/clusterData.svelte.js";
    import { createDialogs } from "./lib/dialogs.svelte.js";
    import { createAwsActiveSession } from "./lib/awsActiveSession.svelte.js";

    // App.svelte is the composition layer: it owns the page chrome (tabs,
    // controls, the assistant drawer) and wires three controllers together —
    // the cluster data layer, the dialog/overlay layer, and the mutation
    // confirmation flow. The heavy logic lives in those modules.

    // Transient overlays (logs/exec/port-forward, detail, scale, rollback,
    // create). Created first so the data layer's context-switch hook below can
    // dismiss any viewer pinned to the outgoing selection.
    const dialogs = createDialogs();

    // The multi-cluster data layer: context/namespace selection, the per-view
    // row/metric maps, fetch orchestration, auto-refresh, and persistence.
    const data = createClusterData({
        onContextSwitch: () => {
            dialogs.closeModal();
            dialogs.closeDetail();
        },
    });

    // Mutating actions, all gated behind one confirmation flow. The dialog state
    // and the per-resource confirmation builders live in actions.svelte.js; a
    // successful mutation refetches the active view.
    const actions = createActions({ refetch: () => data.fetchData() });

    // AWS (Keycloak) connect dialog, plus the live login sessions it can
    // hand off — see awsActiveSession.svelte.js — so the "Auth" button
    // always opens the same dialog: a fresh sign-in form when nothing's
    // connected yet, or a "manage your logins" screen (change role, log
    // out, sign in to another profile) once at least one is. All of that
    // is decided inside AwsLoginDialog itself from awsSession.sessions.
    let awsLoginOpen = $state(false);
    const awsSession = createAwsActiveSession();

    function openAwsDialog() {
        awsLoginOpen = true;
    }

    // Generic-table column configs live with their descriptors.
    const pvcColumns = resourceById.pvcs.columns;
    const ingressColumns = resourceById.ingresses.columns;
    const hpaColumns = resourceById.hpas.columns;

    /** @param {KeyboardEvent} event */
    function navigateTabs(event) {
        const current = /** @type {HTMLButtonElement} */ (event.currentTarget);
        const buttons = /** @type {HTMLButtonElement[]} */ ([
            ...(current.parentElement?.querySelectorAll("button") ?? []),
        ]);
        const currentIndex = buttons.indexOf(current);
        const nextIndex = nextTabIndex(
            event.key,
            currentIndex,
            data.tabs.length,
        );
        if (nextIndex < 0) return;

        event.preventDefault();
        data.view = data.tabs[nextIndex].id;
        buttons[nextIndex].focus();
        buttons[nextIndex].scrollIntoView?.({
            block: "nearest",
            inline: "nearest",
        });
    }

    // Assistant chat panel, docked as a non-modal side drawer.
    let showAssistant = $state(false);
    let assistantMounted = $state(false);
    // Mirrors the panel's running state.
    let assistantRunning = $state(false);
    function toggleAssistant() {
        showAssistant = !showAssistant;
        if (showAssistant) assistantMounted = true;
    }

    // Drawer drag-to-resize (width clamping + CSS-var plumbing) lives in a
    // module; the open/mount state above stays here because it drives the root
    // <main> reflow classes.
    const assistantResize = createAssistantResize();
    // Fires when the panel's last chat is turned off: unmount the panel and
    // free the backend assistant so the next open starts fresh.
    async function turnOffAssistant() {
        showAssistant = false;
        assistantMounted = false;
        assistantRunning = false;
        await tick();
        try {
            await AssistantShutdown();
        } catch {
            // Nothing to surface: the panel is gone and the next open starts fresh.
        }
    }

    // Build the seeded create target from the active view + selection, then hand
    // it to the dialog layer. This bridge lives here because the seed needs the
    // data layer's namespaces/contexts while the dialog stays data-agnostic.
    function openCreate() {
        const cfg = createConfigs[data.view];
        if (!cfg) return;
        // Seed namespaces from the union for an immediate option list;
        // CreateDialog narrows it to the chosen cluster's actual namespaces.
        const seeded = data.namespaces.filter((n) => n);
        dialogs.openCreate({
            kind: cfg.kind,
            label: detailLabels[cfg.kind],
            skeleton: cfg.skeleton,
            context: data.selectedContexts[0] ?? "",
            namespaces: seeded,
            // The dialog's select needs a concrete namespace even when the
            // toolbar is on "All Namespaces".
            namespace:
                data.activeNamespace() ||
                (seeded.includes("default") ? "default" : (seeded[0] ?? "")),
        });
    }

    onMount(() => {
        void data.init();
    });
</script>

<main
    class:assistant-open={showAssistant}
    class:assistant-resizing={assistantResize.resizing}
>
    <!-- Header -->
    <header>
        <div>
            <p>{data.headerSummary}</p>
        </div>
    </header>

    <!-- Resource tabs -->
    <nav class="tabs" aria-label="Resource views">
        {#each data.tabs as t (t.id)}
            <button
                class:active={data.view === t.id}
                aria-pressed={data.view === t.id}
                tabindex={data.view === t.id ? 0 : -1}
                onclick={() => (data.view = t.id)}
                onkeydown={navigateTabs}
            >
                {t.label}
            </button>
        {/each}
    </nav>

    <!-- Controls -->
    <div class="controls">
        <label class="field">
            <span class="field-label">Contexts</span>
            <ContextPicker
                contexts={data.contexts}
                selected={data.selectedContexts}
                errors={data.mergedErrors}
                onchange={data.changeSelection}
                disabled={data.switchingContext}
            />
        </label>

        <label class="field">
            <span class="field-label">Namespace</span>
            <select
                value={data.activeNamespace()}
                onchange={data.changeNamespace}
            >
                <option value="">All Namespaces</option>
                {#each data.namespaces.filter((n) => n) as ns (ns)}
                    <option value={ns}>{ns}</option>
                {/each}
            </select>
        </label>

        <label class="field search">
            <span class="field-label">Search</span>
            <input
                type="text"
                placeholder="Search {data.view} or namespaces…"
                bind:value={data.search}
            />
        </label>

        <button class="aws-login-trigger" onclick={openAwsDialog}>
            <Icon name="lock" size={12} />
            Auth…
        </button>

        {#if createConfigs[data.view]}
            <button
                class="create-button"
                onclick={openCreate}
                disabled={data.selectedContexts.length === 0}
                title={`Create a new ${detailLabels[createConfigs[data.view].kind]} from a YAML manifest`}
            >
                + Add
            </button>
        {/if}

        <button
            class="assistant-button"
            class:active={showAssistant}
            onclick={toggleAssistant}
            title={assistantRunning
                ? "The assistant is working on your question"
                : "Ask the AI assistant about your clusters"}
        >
            Assistant{#if assistantRunning}<span
                    class="working-dot"
                    aria-label="working"
                ></span>{/if}
        </button>
    </div>

    <!-- Error -->
    {#if data.error}
        <div class="error">{data.error}</div>
    {/if}

    <!-- Per-context failures: non-blocking, healthy clusters still render. -->
    {#if data.mergedErrors.length > 0}
        <div class="context-errors">
            {#each data.mergedErrors as ce (ce.context)}
                <div><strong>{ce.context}</strong>: {ce.error}</div>
            {/each}
        </div>
    {/if}

    <!-- Table -->
    <div class="table-area">
        {#if data.switchingContext}
            <div class="loading">Switching context…</div>
        {:else if data.loading || data.loadedView !== data.view}
            <div class="loading">Fetching {data.view}…</div>
        {:else if data.view === "pods"}
            <PodTable
                resetKey={data.tableResetKey}
                pods={data.filtered.pods}
                metrics={data.metrics.pods}
                showCluster={data.showCluster}
                ondetails={(p) => dialogs.openDetail("pod", p)}
                onlogs={dialogs.openLogs}
                onexec={dialogs.openExec}
                onportforward={dialogs.openPortForward}
                ondelete={actions.askDeletePod}
            />
        {:else if data.view === "deployments"}
            <DeploymentTable
                resetKey={data.tableResetKey}
                deployments={data.filtered.deployments}
                showCluster={data.showCluster}
                ondetails={(d) => dialogs.openDetail("deployment", d)}
                onlogs={(dep) => dialogs.openAggLogs(dep, "deployment")}
                onrestart={actions.askRestartDeployment}
                onrollback={dialogs.openRollback}
                onscale={dialogs.openScale}
                ontogglepause={actions.askToggleDeploymentPause}
                ondelete={actions.askDeleteDeployment}
            />
        {:else if data.view === "statefulsets"}
            <StatefulSetTable
                resetKey={data.tableResetKey}
                statefulsets={data.filtered.statefulsets}
                showCluster={data.showCluster}
                ondetails={(s) => dialogs.openDetail("statefulset", s)}
                onlogs={(st) => dialogs.openAggLogs(st, "statefulset")}
                onrestart={actions.askRestartStatefulSet}
                onrollback={(st) => dialogs.openRollback(st, "statefulset")}
                onscale={(st) => dialogs.openScale(st, "statefulset")}
                ondelete={actions.askDeleteStatefulSet}
            />
        {:else if data.view === "daemonsets"}
            <DaemonSetTable
                resetKey={data.tableResetKey}
                daemonsets={data.filtered.daemonsets}
                showCluster={data.showCluster}
                ondetails={(d) => dialogs.openDetail("daemonset", d)}
                onlogs={(ds) => dialogs.openAggLogs(ds, "daemonset")}
                onrestart={actions.askRestartDaemonSet}
                onrollback={(ds) => dialogs.openRollback(ds, "daemonset")}
                ondelete={actions.askDeleteDaemonSet}
            />
        {:else if data.view === "jobs"}
            <JobTable
                resetKey={data.tableResetKey}
                jobs={data.filtered.jobs}
                showCluster={data.showCluster}
                ondetails={(j) => dialogs.openDetail("job", j)}
                onlogs={(job) => dialogs.openAggLogs(job, "job")}
                ontogglesuspend={actions.askToggleJobSuspend}
                ondelete={actions.askDeleteJob}
            />
        {:else if data.view === "cronjobs"}
            <CronJobTable
                resetKey={data.tableResetKey}
                cronjobs={data.filtered.cronjobs}
                showCluster={data.showCluster}
                ondetails={(c) => dialogs.openDetail("cronjob", c)}
                ontrigger={actions.askTriggerCronJob}
                ontogglesuspend={actions.askToggleCronJobSuspend}
                ondelete={actions.askDeleteCronJob}
            />
        {:else if data.view === "pvcs"}
            <ResourceTable
                resetKey={data.tableResetKey}
                rows={data.filtered.pvcs}
                columns={pvcColumns}
                emptyText="No persistent volume claims found"
                deleteNoun="persistent volume claim"
                nowrap
                showCluster={data.showCluster}
                ondetails={(p) => dialogs.openDetail("pvc", p)}
                ondelete={actions.askDeletePVC}
            />
        {:else if data.view === "ingresses"}
            <ResourceTable
                resetKey={data.tableResetKey}
                rows={data.filtered.ingresses}
                columns={ingressColumns}
                emptyText="No ingresses found"
                deleteNoun="ingress"
                nowrap
                showCluster={data.showCluster}
                ondetails={(i) => dialogs.openDetail("ingress", i)}
                ondelete={actions.askDeleteIngress}
            />
        {:else if data.view === "hpas"}
            <ResourceTable
                resetKey={data.tableResetKey}
                rows={data.filtered.hpas}
                columns={hpaColumns}
                emptyText="No horizontal pod autoscalers found"
                deleteNoun="horizontal pod autoscaler"
                nowrap
                showCluster={data.showCluster}
                ondetails={(h) => dialogs.openDetail("hpa", h)}
                ondelete={actions.askDeleteHPA}
            />
        {:else if data.view === "services"}
            <ServiceTable
                resetKey={data.tableResetKey}
                services={data.filtered.services}
                showCluster={data.showCluster}
                ondetails={(s) => dialogs.openDetail("service", s)}
                ondelete={actions.askDeleteService}
            />
        {:else if data.view === "configmaps"}
            <ConfigMapTable
                resetKey={data.tableResetKey}
                configmaps={data.filtered.configmaps}
                showCluster={data.showCluster}
                ondetails={(c) => dialogs.openDetail("configmap", c)}
                ondelete={actions.askDeleteConfigMap}
            />
        {:else if data.view === "secrets"}
            <SecretTable
                resetKey={data.tableResetKey}
                secrets={data.filtered.secrets}
                showCluster={data.showCluster}
                ondetails={(s) => dialogs.openDetail("secret", s)}
                ondelete={actions.askDeleteSecret}
            />
        {:else if data.view === "events"}
            <EventTable
                resetKey={data.tableResetKey}
                events={data.filtered.events}
                showCluster={data.showCluster}
            />
        {:else if data.view === "nodes"}
            <NodeTable
                resetKey={data.tableResetKey}
                nodes={data.filtered.nodes}
                metrics={data.metrics.nodes}
                showCluster={data.showCluster}
                ondetails={(n) => dialogs.openDetail("node", n)}
                ontogglecordon={actions.askToggleNodeCordon}
                ondrain={actions.askDrainNode}
            />
        {/if}
    </div>
</main>

<!-- Logs / Exec modal. -->
{#if dialogs.modal}
    {@const m = dialogs.modal}
    {@const target = m.kind === "agglogs" ? m.item : m.pod}
    <Modal
        title={m.kind === "agglogs"
            ? `Logs · ${target.namespace}/${target.name} · all pods`
            : `${m.kind === "logs" ? "Logs" : m.kind === "exec" ? "Exec" : "Port forward"} · ${target.namespace}/${target.name}`}
        onclose={dialogs.closeModal}
    >
        {#key [m.kind, target.context, target.namespace, target.name].join("|")}
            {#if m.kind === "agglogs"}
                <LogViewer
                    context={target.context}
                    namespace={target.namespace}
                    workload={{ kind: m.workloadKind, name: target.name }}
                />
            {:else if m.kind === "logs"}
                <LogViewer
                    context={target.context}
                    namespace={target.namespace}
                    pod={target.name}
                    uid={target.uid}
                />
            {:else if m.kind === "exec"}
                <ExecTerminal
                    context={target.context}
                    namespace={target.namespace}
                    pod={target.name}
                    uid={target.uid}
                />
            {:else}
                <PortForwardPanel
                    context={target.context}
                    namespace={target.namespace}
                    pod={target.name}
                    uid={target.uid}
                />
            {/if}
        {/key}
    </Modal>
{/if}

<!-- Assistant chat panel: a read-only AI diagnostics assistant backed by the in-process MCP read tools. -->
{#if assistantMounted}
    <aside
        class="assistant-drawer"
        class:open={showAssistant}
        class:resizing={assistantResize.resizing}
        aria-label="Assistant"
    >
        <!-- Drag the left edge to widen the chat, up to half the window. -->
        <div
            class="drawer-resize"
            onpointerdown={assistantResize.startResize}
            role="separator"
            aria-orientation="vertical"
            aria-label="Resize assistant panel"
            title="Drag to resize"
        ></div>
        <header class="drawer-header">
            <span class="drawer-title">Assistant</span>
            <button
                class="drawer-close"
                onclick={() => (showAssistant = false)}
                title="Hide the panel — chats are kept"
                aria-label="Close assistant">✕</button
            >
        </header>
        <div class="drawer-body">
            <AssistantPanel
                bind:running={assistantRunning}
                onalloff={turnOffAssistant}
            />
        </div>
    </aside>
{/if}

<!-- Detail modal: Overview + YAML tabs, with Events in the Overview. -->
{#if dialogs.detail}
    {@const d = dialogs.detail}
    <Modal
        title={`${detailLabels[d.kind]} · ${
            d.item.namespace ? d.item.namespace + "/" : ""
        }${d.item.name}`}
        onclose={dialogs.closeDetail}
    >
        {#key [d.kind, d.item.context, d.item.namespace, d.item.name].join("|")}
            <DetailView kind={d.kind} item={d.item} />
        {/key}
    </Modal>
{/if}

<!-- Scale dialog (compact modal). -->
{#if dialogs.scaleTarget}
    {@const target = dialogs.scaleTarget}
    <ScaleDialog
        {target}
        kind={dialogs.scaleKind}
        onclose={dialogs.closeScale}
        onapplied={data.fetchData}
    />
{/if}

<!-- Rollback picker: lists the workload's rollout history and rolls back to the chosen revision. -->
{#if dialogs.rollbackTarget}
    {@const target = dialogs.rollbackTarget}
    <RollbackDialog
        {target}
        kind={dialogs.rollbackKind}
        onclose={dialogs.closeRollback}
        onapplied={data.fetchData}
    />
{/if}

<!-- Create dialog: a YAML editor seeded with a per-kind skeleton manifest. -->
{#if dialogs.createTarget}
    {@const target = dialogs.createTarget}
    <CreateDialog
        {target}
        contexts={data.selectedContexts}
        onclose={dialogs.closeCreate}
        onapplied={data.fetchData}
    />
{/if}

<!-- AWS (Keycloak) connect wizard. -->
{#if awsLoginOpen}
    <AwsLoginDialog
        onclose={() => (awsLoginOpen = false)}
        onconnected={(contexts) => data.selectConnectedContexts(contexts)}
        session={awsSession}
    />
{/if}

<!-- Mutation confirmation (compact modal). -->
{#if actions.confirmAction}
    <ConfirmDialog
        action={actions.confirmAction}
        running={actions.actionRunning}
        error={actions.actionError}
        onconfirm={actions.applyConfirm}
        oncancel={actions.dismiss}
    />
{/if}

<style>
    :global(html, body) {
        height: 100%;
    }
    :global(body) {
        margin: 0;
        min-height: 100vh;
        background: var(--bg);
        color: var(--text);
        font-family: "JetBrains Mono", "Fira Code", monospace;
    }

    :global(:root) {
        --assistant-drawer-w: min(440px, 42vw);
    }

    main {
        padding: 20px 28px;
        width: 100%;
        height: 100vh;
        box-sizing: border-box;
        display: flex;
        flex-direction: column;
        overflow: hidden;
        transition: padding-right 0.2s ease;
    }

    /* Stretch the table panel to the bottom of the window; rows scroll
       inside it under a sticky header. */
    .table-area {
        flex: 1;
        min-height: 0;
        display: flex;
        flex-direction: column;
    }
    .table-area > :global(.table-wrap) {
        flex: 1;
        min-height: 0;
        /* Both axes: in a narrow window the table pans horizontally inside
           the panel (main clips page-level overflow). */
        overflow: auto;
    }
    .table-area :global(thead th) {
        position: sticky;
        top: 0;
        background: var(--surface);
        z-index: 1;
    }
    /* Reserve room for the open assistant drawer instead of covering tables. */
    main.assistant-open {
        padding-right: calc(var(--assistant-drawer-w) + 28px);
    }
    /* No easing mid-drag: the table area should track the cursor exactly. */
    main.assistant-resizing {
        transition: none;
    }

    header {
        display: flex;
        justify-content: space-between;
        align-items: center;
        margin-bottom: 20px;
    }
    p {
        margin: 2px 0 0;
        font-size: 0.78rem;
        color: var(--text-muted);
    }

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

    .tabs {
        display: flex;
        gap: 2px;
        margin-bottom: 16px;
        border-bottom: 1px solid var(--surface-2);
        overflow-x: auto;
    }
    .tabs button {
        flex: none;
        background: transparent;
        border: none;
        border-bottom: 2px solid transparent;
        border-radius: 0;
        padding: 8px 14px;
        color: var(--text-dim);
        font-size: 0.85rem;
    }
    .tabs button:hover:not(:disabled) {
        background: transparent;
        color: var(--text);
    }
    .tabs button.active {
        color: var(--text-bright);
        background: transparent;
        border-bottom-color: var(--accent-soft);
    }
    .controls {
        display: flex;
        gap: 10px;
        margin-bottom: 16px;
        align-items: flex-end;
    }
    .field {
        display: flex;
        flex-direction: column;
        gap: 4px;
    }
    .field.search {
        flex: 1;
    }
    /* Sentence case and dimmer than the table's uppercase column headers, so
       the filter chrome and the data header read as different layers. */
    .field-label {
        font-size: 0.7rem;
        color: var(--text-muted);
    }
    .create-button {
        flex: none;
    }
    .aws-login-trigger {
        display: inline-flex;
        align-items: center;
        gap: 6px;
        flex: none;
        background: var(--surface);
        border: 1px solid var(--border-2);
        border-radius: 6px;
        padding: 6px 12px;
        color: var(--text);
        font-family: inherit;
        font-size: 0.82rem;
        cursor: pointer;
    }
    .aws-login-trigger:hover {
        border-color: var(--text-dim);
    }

    /* Aligns with the controls row's inputs (the row is align-items: flex-end). */
    .assistant-button {
        flex: none;
        color: #c7d2fe;
        border-color: var(--accent-stronger);
    }
    .assistant-button:hover:not(:disabled) {
        background: #312e81;
    }
    .assistant-button.active {
        background: #312e81;
    }
    .working-dot {
        display: inline-block;
        width: 7px;
        height: 7px;
        margin-left: 8px;
        border-radius: 50%;
        background: var(--accent-soft);
        animation: assistant-pulse 1.2s ease-in-out infinite;
    }
    @keyframes assistant-pulse {
        0%,
        100% {
            opacity: 1;
        }
        50% {
            opacity: 0.25;
        }
    }

    /* Assistant drawer: docked and non-modal. */
    .assistant-drawer {
        position: fixed;
        top: 0;
        right: 0;
        bottom: 0;
        width: var(--assistant-drawer-w);
        display: flex;
        flex-direction: column;
        background: var(--bg-raised);
        border-left: 1px solid var(--border-2);
        box-shadow: -12px 0 40px rgba(0, 0, 0, 0.45);
        z-index: 40;
        /* The extra 40px clears the box-shadow when hidden. */
        transform: translateX(calc(100% + 40px));
        visibility: hidden;
        transition:
            transform 0.2s ease,
            visibility 0.2s;
    }
    .assistant-drawer.open {
        transform: none;
        visibility: visible;
    }
    .assistant-drawer.resizing {
        transition: none;
    }
    /* Grab strip straddling the drawer's left border. */
    .drawer-resize {
        position: absolute;
        top: 0;
        bottom: 0;
        left: -3px;
        width: 8px;
        cursor: col-resize;
        z-index: 1;
        touch-action: none;
    }
    .drawer-resize:hover,
    .assistant-drawer.resizing .drawer-resize {
        background: linear-gradient(
            to right,
            transparent,
            rgba(99, 102, 241, 0.5) 50%,
            transparent
        );
    }
    .drawer-header {
        margin: 0;
        padding: 10px 14px;
        background: var(--surface);
        border-bottom: 1px solid var(--surface-2);
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
    }
    .drawer-title {
        font-size: 0.85rem;
        color: var(--text);
    }
    .drawer-close {
        background: transparent;
        border: none;
        color: var(--text-dim);
        font-size: 0.9rem;
        padding: 2px 6px;
        border-radius: 4px;
    }
    .drawer-close:hover:not(:disabled) {
        background: var(--surface-2);
        color: var(--text);
    }
    .drawer-body {
        flex: 1;
        min-height: 0;
        display: flex;
        flex-direction: column;
    }
    select,
    input {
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
    }
    /* Drop the native select chrome so its box matches the context button and search input exactly. */
    select {
        appearance: none;
        -webkit-appearance: none;
        padding-right: 30px;
        background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='10' height='10' viewBox='0 0 10 10'%3E%3Cpath d='M1 3l4 4 4-4' stroke='%2371717a' stroke-width='1.5' fill='none' stroke-linecap='round' stroke-linejoin='round'/%3E%3C/svg%3E");
        background-repeat: no-repeat;
        background-position: right 10px center;
    }
    select:focus,
    input:focus {
        border-color: var(--text-dim);
    }
    .field.search input {
        width: 100%;
        box-sizing: border-box;
    }

    .error {
        margin-bottom: 12px;
        padding: 10px 14px;
        background: var(--danger-bg);
        border: 1px solid var(--danger-border);
        border-radius: 6px;
        color: var(--danger);
        font-size: 0.82rem;
    }

    /* Non-fatal per-context failures (one unreachable cluster in a merge). */
    .context-errors {
        margin-bottom: 12px;
        padding: 8px 14px;
        background: var(--warn-bg);
        border: 1px solid var(--warn-border);
        border-radius: 6px;
        color: var(--warn);
        font-size: 0.78rem;
    }
    .context-errors div {
        padding: 2px 0;
    }
    .context-errors strong {
        color: #fde68a;
    }

    .loading {
        text-align: center;
        padding: 48px;
        color: var(--text-muted);
    }
</style>
