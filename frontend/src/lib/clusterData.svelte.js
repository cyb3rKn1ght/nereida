// The multi-cluster data layer, extracted from App.svelte.
//
// This owns everything about "which clusters/namespaces are selected and what
// rows we've fetched for the active view": the context and namespace
// selections, the per-view row/metric maps, the foreground/background fetch
// orchestration (with request sequencing so a stale fetch can't clobber newer
// state), the visibility-aware auto-refresh poll, and persistence of the
// selection to localStorage. App.svelte renders this state and forwards user
// gestures (pick contexts, change namespace, type a search) back into it.
//
// These concerns ship together rather than as separate stores because they are
// mutually recursive: changeSelection reloads namespaces then refetches, the
// refetch effect depends on the view/namespace/context selection, and the
// persist effect snapshots all of them at once. Splitting them would trade one
// large module for several with circular dependencies.
//
// `onContextSwitch` is fired at the start of a context change so the caller can
// dismiss anything pinned to the old selection (open log/detail viewers). It is
// a hook rather than a direct dialog dependency so this module stays unaware of
// the dialog layer and the two can be constructed in either order.

import { untrack } from "svelte";
import {
    GetContexts,
    GetNamespaces,
    GetDefaultNamespace,
    DisconnectContexts,
} from "../../wailsjs/go/main/App";
import { resources, resourceById, filterRows } from "./resources.js";
import { readPersistedState, writePersistedState } from "./persist.js";
import { formatHeaderSummary } from "./headerSummary.js";
import { createVisibilityPoll } from "./polling.js";

/**
 * @param {object} [deps]
 * @param {() => void} [deps.onContextSwitch] Invoked when the selected contexts
 *   change, before the new data loads, so callers can close views pinned to the
 *   old selection.
 */
export function createClusterData({ onContextSwitch } = {}) {
    // Which resource the main pane shows.
    /** @type {"pods" | "deployments" | "statefulsets" | "daemonsets" | "jobs" | "cronjobs" | "pvcs" | "ingresses" | "hpas" | "services" | "configmaps" | "secrets" | "events" | "nodes"} */
    let view = $state("pods");

    // The resource tabs, in display order, derived from the descriptor registry
    // so a new resource only needs an entry in resources.js.
    /** @type {{ id: typeof view, label: string }[]} */
    const tabs = resources.map((r) => ({ id: r.id, label: r.label }));

    // Per-view rows keyed by resource id, plus the usage metrics that pods and
    // nodes carry alongside their rows. The descriptor registry (resources.js)
    // drives fetching; these two maps are the single destination the table
    // dispatch and the filters read from.
    /** @type {Record<string, any[]>} */
    let rows = $state({});
    /** @type {Record<string, any[]>} */
    let metrics = $state({});
    /** @type {import("../../wailsjs/go/models").core.ContextInfo[]} */
    let contexts = $state([]);
    /** @type {string[]} */
    let selectedContexts = $state([]);
    /** @type {import("../../wailsjs/go/models").core.ContextError[]} */
    let contextErrors = $state([]);
    /** @type {import("../../wailsjs/go/models").core.ContextError[]} */
    let namespaceErrors = $state([]);
    // Banner = resource-fetch failures plus any namespace-listing failures.
    let mergedErrors = $derived.by(() => {
        // eslint-disable-next-line svelte/prefer-svelte-reactivity -- transient local lookup, not reactive state
        const seen = new Set(contextErrors.map((e) => e.context));
        return [
            ...contextErrors,
            ...namespaceErrors.filter((e) => !seen.has(e.context)),
        ];
    });
    /** @type {string[]} */
    let namespaces = $state([]);
    let selected = $state(""); // "" = all namespaces for resource views
    let eventSelected = $state(""); // events default to all namespaces
    let search = $state("");
    let loading = $state(false);
    // The view whose data currently populates the resource-state arrays.
    /** @type {typeof view | null} */
    let loadedView = $state(null);
    let switchingContext = $state(false);
    /** @type {string | null} */
    let error = $state(null);

    // Auto-refresh: poll the active view in the background every 2s so the screen stays current.
    const REFRESH_MS = 2000;
    // Guards against overlapping background polls if a fetch outlives the tick.
    let inFlight = false;
    // Same guard for the namespace refresh poll.
    let nsInFlight = false;
    let initialFetchDone = false;
    // Reactive guard for the persistence effect, distinct from initialFetchDone:
    // it latches true once after the first load and is never reset, so a context
    // switch (which toggles initialFetchDone) still re-runs the persist effect
    // and writes the new selection. Using initialFetchDone here would make the
    // guard non-reactive (plain let) — the bug this separation fixes.
    let persistReady = $state(false);
    // Monotonic request token.
    let reqSeq = 0;

    const persistedState = readPersistedState();

    const activeNamespace = () =>
        view === "events" ? eventSelected : selected;

    /** @param {Event} e */
    function changeNamespace(e) {
        const value = /** @type {HTMLSelectElement} */ (e.currentTarget).value;
        if (view === "events") {
            eventSelected = value;
        } else {
            selected = value;
        }
    }

    // Resetting a table's row window keys off the filter and active scope, not
    // the 2s refresh poll — so narrowing the list jumps back to the top without
    // the poll yanking the scroll position every tick.
    let tableResetKey = $derived(
        `${search}\u0000${selected}\u0000${eventSelected}\u0000${selectedContexts.join(",")}`,
    );

    // Each view's rows filtered by the search box, keyed by resource id. The
    // matching is descriptor-driven (resources.js) and replaces the former
    // per-resource filtered* values.
    let filtered = $derived(filterRows(rows, search));
    // Row count for the active view, used in the header subtitle.
    let count = $derived((rows[view] ?? []).length);

    // The CLUSTER column and per-row cluster tagging only matter once more than one context is merged.
    let showCluster = $derived(selectedContexts.length > 1);
    // Header subtitle (contexts, clusters, row count, namespaces) is formatted
    // by a pure helper in lib/headerSummary.js.
    let headerSummary = $derived(
        formatHeaderSummary({
            selectedContexts,
            contexts,
            count,
            view,
            namespaces,
        }),
    );

    // Routes a descriptor's fetch result into the keyed row/metric maps. The
    // pods and nodes views carry usage metrics alongside their rows; everything
    // else fetches rows only.
    /** @param {string} id @param {{ items: any[], metrics?: any[] }} r */
    function applyRows(id, r) {
        rows[id] = r.items;
        if (r.metrics) metrics[id] = r.metrics;
    }

    // background=true is used by the auto-refresh poll.
    async function fetchData({ background = false } = {}) {
        if (switchingContext && background) return;
        if (background && inFlight) return;
        // The view this fetch is for.
        const fetchView = view;
        // Nothing selected → nothing to merge; clear and bail.
        if (selectedContexts.length === 0) {
            clearRows();
            contextErrors = [];
            namespaceErrors = [];
            loadedView = fetchView;
            return;
        }
        const seq = ++reqSeq;
        inFlight = true;
        if (!background) loading = true;
        const namespace = activeNamespace();
        const cs = selectedContexts;
        try {
            // The descriptor knows how to fetch; `applyRows` knows where the
            // rows land. Awaiting first, then staging the writes, keeps a
            // superseded fetch from clobbering newer state. Both the lookup and
            // the apply key off `fetchView` (captured above), never the live
            // `view`: a view change mid-flight that doesn't bump `reqSeq` (e.g.
            // during init/changeSelection, while the refetch effect is gated by
            // initialFetchDone) must not misfile this result under the new view.
            const result = await resourceById[fetchView]?.fetch(cs, namespace);
            if (seq !== reqSeq) return; // superseded by a newer fetch; drop these
            if (result) {
                applyRows(fetchView, result);
                contextErrors = result.errors ?? [];
            }
            error = null;
        } catch (e) {
            if (seq === reqSeq) {
                error = String(e);
                // A foreground fetch follows a context/namespace/view change, so
                // stale rows must not linger under the new selection. A background
                // poll, however, refreshes the *same* selection — a transient
                // failure there keeps the last good data on screen (with the error
                // banner acting as the stale indicator) instead of blanking it.
                if (!background) {
                    clearRows();
                    contextErrors = [];
                }
            }
        } finally {
            // Only the latest request owns the shared loading/inFlight flags.
            if (seq === reqSeq) {
                if (!background) loading = false;
                inFlight = false;
                // The view is resolved whether the fetch succeeded or errored.
                loadedView = fetchView;
            }
        }
    }

    function clearRows() {
        rows = {};
        metrics = {};
    }

    // Namespace dropdown spans the union of namespaces across the selected clusters.
    async function loadClusterMetadata({ restore = false } = {}) {
        const res = await GetNamespaces(selectedContexts);
        namespaces = res?.items ?? [];
        namespaceErrors = res?.errors ?? [];
        const primary = selectedContexts[0];
        const defaultNamespace = primary
            ? await GetDefaultNamespace(primary)
            : "";
        const hasSavedNamespace =
            restore && typeof persistedState?.namespace === "string";
        const savedNamespace = hasSavedNamespace
            ? persistedState.namespace
            : "";
        const hasSavedEventNamespace =
            restore && typeof persistedState?.eventNamespace === "string";
        const savedEventNamespace = hasSavedEventNamespace
            ? persistedState.eventNamespace
            : "";
        selected =
            hasSavedNamespace && savedNamespace === ""
                ? ""
                : namespaces.includes(savedNamespace)
                  ? savedNamespace
                  : defaultNamespace && namespaces.includes(defaultNamespace)
                    ? defaultNamespace
                    : "";
        eventSelected =
            hasSavedEventNamespace && savedEventNamespace === ""
                ? ""
                : namespaces.includes(savedEventNamespace)
                  ? savedEventNamespace
                  : "";
    }

    async function loadContexts() {
        contexts = (await GetContexts()) ?? [];
        // eslint-disable-next-line svelte/prefer-svelte-reactivity -- transient local lookup, not reactive state
        const available = new Set(contexts.map((c) => c.name));
        const savedContexts = Array.isArray(persistedState?.contexts)
            ? persistedState.contexts.filter((name) => available.has(name))
            : [];
        const current = contexts.find((c) => c.current) ?? contexts[0];
        selectedContexts =
            Array.isArray(persistedState?.contexts) &&
            persistedState.contexts.length === 0
                ? []
                : savedContexts.length > 0
                  ? savedContexts
                  : current
                    ? [current.name]
                    : [];
        if (
            typeof persistedState?.view === "string" &&
            tabs.some((tab) => tab.id === persistedState.view)
        ) {
            view = persistedState.view;
        }
    }

    // Keep the available-contexts list live.
    //
    // When contexts first appear while nothing is selected.
    async function refreshContexts() {
        let next;
        try {
            next = (await GetContexts()) ?? [];
        } catch {
            return; // transient kubeconfig read failure; keep what we have
        }
        const appeared = contexts.length === 0 && next.length > 0;
        contexts = next;
        // Reconcile the selection with the refreshed list.
        // eslint-disable-next-line svelte/prefer-svelte-reactivity -- transient local lookup, not reactive state
        const names = new Set(next.map((c) => c.name));
        const stillValid = selectedContexts.filter((c) => names.has(c));
        if (
            stillValid.length !== selectedContexts.length &&
            !switchingContext
        ) {
            changeSelection(stillValid);
            return;
        }
        if (appeared && selectedContexts.length === 0 && !switchingContext) {
            const current = next.find((c) => c.current) ?? next[0];
            if (current) changeSelection([current.name]);
        }
    }

    /** @param {string[]} next The newly selected context names from the picker. */
    async function changeSelection(next) {
        if (switchingContext) return;
        switchingContext = true;
        initialFetchDone = false;
        error = null;
        // Contexts the user just deselected.
        const dropped = selectedContexts.filter((c) => !next.includes(c));
        try {
            // Close anything pinned to the outgoing selection (log/detail views).
            onContextSwitch?.();
            clearRows();
            selectedContexts = next;
            if (dropped.length) DisconnectContexts(dropped);
            await loadClusterMetadata();
            await fetchData();
        } catch (err) {
            error = String(err);
        } finally {
            initialFetchDone = true;
            switchingContext = false;
        }
    }

    /** Selects newly AWS-connected contexts and fetches their rows. */
    async function selectConnectedContexts(newContexts) {
        if (!newContexts.length) return;
        // eslint-disable-next-line svelte/prefer-svelte-reactivity -- transient local lookup, not reactive state
        const names = new Set(selectedContexts);
        for (const c of newContexts) names.add(c.name);
        await changeSelection([...names]);
    }

    // Keep the namespace dropdown current.
    async function refreshNamespaces() {
        if (switchingContext || selectedContexts.length === 0 || nsInFlight)
            return;
        nsInFlight = true;
        // The selection this request is for.
        const key = selectedContexts.join("\u0000");
        try {
            const res = await GetNamespaces(selectedContexts);
            if (key !== selectedContexts.join("\u0000")) return;
            const next = res?.items ?? [];
            namespaceErrors = res?.errors ?? [];
            const changed =
                next.length !== namespaces.length ||
                next.some((n, i) => n !== namespaces[i]);
            if (changed) namespaces = next;
            // If the active namespace was deleted out from under us.
            if (selected && !next.includes(selected)) selected = "";
            if (eventSelected && !next.includes(eventSelected))
                eventSelected = "";
        } catch {
            // Non-fatal: the resource fetch surfaces any context errors already.
        } finally {
            nsInFlight = false;
        }
    }

    // Auto-refresh poll. $effect owns the interval's lifecycle; the
    // visibility-aware loop itself lives in lib/polling.js.
    $effect(() =>
        createVisibilityPoll(REFRESH_MS, () => {
            refreshContexts();
            fetchData({ background: true });
            refreshNamespaces();
        }),
    );

    // Refetch on view or namespace changes.
    $effect(() => {
        selected;
        eventSelected;
        view;
        selectedContexts;
        if (!initialFetchDone) return;
        untrack(() => fetchData());
    });

    $effect(() => {
        view;
        selectedContexts;
        selected;
        eventSelected;
        if (!persistReady) return;
        writePersistedState({
            view,
            contexts: selectedContexts,
            namespace: selected,
            eventNamespace: eventSelected,
        });
    });

    // Restore the saved selection, then load contexts/namespaces and the first
    // page of rows. Called once from the host component's onMount.
    async function init() {
        try {
            await loadContexts();
            await loadClusterMetadata({ restore: true });
        } catch (e) {
            error = String(e);
        }
        await fetchData();
        initialFetchDone = true;
        // Latch persistence on only after the restore is complete, so we never
        // overwrite saved state with half-initialized values during mount.
        persistReady = true;
    }

    return {
        tabs,
        get view() {
            return view;
        },
        set view(v) {
            view = v;
        },
        get contexts() {
            return contexts;
        },
        get selectedContexts() {
            return selectedContexts;
        },
        get mergedErrors() {
            return mergedErrors;
        },
        get namespaces() {
            return namespaces;
        },
        get search() {
            return search;
        },
        set search(v) {
            search = v;
        },
        get loading() {
            return loading;
        },
        get loadedView() {
            return loadedView;
        },
        get switchingContext() {
            return switchingContext;
        },
        get error() {
            return error;
        },
        get metrics() {
            return metrics;
        },
        get filtered() {
            return filtered;
        },
        get showCluster() {
            return showCluster;
        },
        get tableResetKey() {
            return tableResetKey;
        },
        get headerSummary() {
            return headerSummary;
        },
        activeNamespace,
        changeNamespace,
        changeSelection,
        selectConnectedContexts,
        fetchData,
        init,
    };
}
