// Resource descriptors — the single place that knows, per resource view, how
// to fetch its rows, which fields the search box matches, and (for the
// generic table) which columns to show. App.svelte drives its tab list,
// fetch dispatch, search filtering, and counts from this registry instead of
// repeating a parallel switch/case for every concern.
import {
    GetPods,
    GetDeployments,
    GetStatefulSets,
    GetDaemonSets,
    GetJobs,
    GetCronJobs,
    GetPersistentVolumeClaims,
    GetIngresses,
    GetHorizontalPodAutoscalers,
    GetServices,
    GetConfigMaps,
    GetSecrets,
    GetEventFeed,
    GetNodes,
    GetPodMetrics,
    GetNodeMetrics,
} from "../../wailsjs/go/main/App";

// Normalize a backend list response into the shape App.svelte applies.
const norm = (res) => ({ items: res?.items ?? [], errors: res?.errors ?? [] });

// A namespaced list view backed by a single Get* call.
const list = (id, label, fn, search) => ({
    id,
    label,
    search,
    async fetch(contexts, namespace) {
        return norm(await fn(contexts, namespace));
    },
});

// Generic-table column configs (rendered by ResourceTable).
const pvcColumns = [
    { key: "status", label: "Status", status: true },
    { key: "volume", label: "Volume", mono: true, fallback: "—" },
    { key: "capacity", label: "Capacity", fallback: "—" },
    { key: "accessModes", label: "Access modes", fallback: "—" },
    { key: "storageClass", label: "Storage class", fallback: "—" },
    { key: "age", label: "Age" },
];
const ingressColumns = [
    { key: "class", label: "Class" },
    { key: "hosts", label: "Hosts", mono: true },
    { key: "address", label: "Address", mono: true, fallback: "—" },
    { key: "ports", label: "Ports" },
    { key: "age", label: "Age" },
];
const hpaColumns = [
    { key: "reference", label: "Reference" },
    { key: "targets", label: "Targets", mono: true },
    { key: "minPods", label: "Min pods" },
    { key: "maxPods", label: "Max pods" },
    { key: "replicas", label: "Replicas" },
    { key: "age", label: "Age" },
];

/**
 * The resource views, in tab display order. Each descriptor owns:
 *  - `search(row)`: fields the search box matches against;
 *  - `fetch(contexts, namespace)`: resolves `{ items, errors, metrics? }`;
 *  - `columns?`: column config for the generic ResourceTable views.
 */
export const resources = [
    {
        id: "pods",
        label: "Pods",
        search: (p) => [p.name, p.namespace],
        // Pull usage alongside the list so the table's CPU/Memory columns stay in step.
        async fetch(contexts, namespace) {
            const [res, pm] = await Promise.all([
                GetPods(contexts, namespace),
                GetPodMetrics(contexts, namespace),
            ]);
            return {
                items: res?.items ?? [],
                metrics: pm?.items ?? [],
                errors: [...(res?.errors ?? []), ...(pm?.errors ?? [])],
            };
        },
    },
    list("deployments", "Deployments", GetDeployments, (d) => [
        d.name,
        d.namespace,
    ]),
    list("statefulsets", "StatefulSets", GetStatefulSets, (s) => [
        s.name,
        s.namespace,
    ]),
    list("daemonsets", "DaemonSets", GetDaemonSets, (d) => [
        d.name,
        d.namespace,
    ]),
    list("jobs", "Jobs", GetJobs, (j) => [
        j.name,
        j.namespace,
        j.status,
        j.completions,
    ]),
    list("cronjobs", "CronJobs", GetCronJobs, (c) => [
        c.name,
        c.namespace,
        c.schedule,
        c.suspend,
        c.active,
    ]),
    list("services", "Services", GetServices, (s) => [s.name, s.namespace]),
    {
        ...list("ingresses", "Ingresses", GetIngresses, (i) => [
            i.name,
            i.namespace,
            i.class,
            i.hosts,
            i.address,
        ]),
        columns: ingressColumns,
    },
    {
        ...list("hpas", "HPAs", GetHorizontalPodAutoscalers, (h) => [
            h.name,
            h.namespace,
            h.reference,
            h.targets,
        ]),
        columns: hpaColumns,
    },
    {
        ...list("pvcs", "PVCs", GetPersistentVolumeClaims, (p) => [
            p.name,
            p.namespace,
            p.status,
            p.volume,
            p.storageClass,
        ]),
        columns: pvcColumns,
    },
    list("configmaps", "ConfigMaps", GetConfigMaps, (c) => [
        c.name,
        c.namespace,
    ]),
    list("secrets", "Secrets", GetSecrets, (s) => [s.name, s.namespace]),
    list("events", "Events", GetEventFeed, (e) => [
        e.object,
        e.namespace,
        e.reason,
        e.message,
    ]),
    {
        id: "nodes",
        label: "Nodes",
        // Nodes are cluster-scoped: no namespace to match on or pass through.
        search: (n) => [n.name, n.roles, n.version],
        async fetch(contexts) {
            const [res, nm] = await Promise.all([
                GetNodes(contexts),
                GetNodeMetrics(contexts),
            ]);
            return {
                items: res?.items ?? [],
                metrics: nm?.items ?? [],
                errors: [...(res?.errors ?? []), ...(nm?.errors ?? [])],
            };
        },
    },
];

export const resourceById = Object.fromEntries(resources.map((r) => [r.id, r]));

/**
 * Filters each view's rows by a case-insensitive substring query, matching on
 * the fields each descriptor exposes via `search`. Returns a new map keyed by
 * view id; a missing or empty `rows[id]` yields an empty array for that view.
 * @param {Record<string, any[]>} rows
 * @param {string} query
 * @returns {Record<string, any[]>}
 */
export function filterRows(rows, query) {
    const needle = query.toLowerCase();
    const match = (/** @type {string[]} */ fields) =>
        fields.some((f) =>
            String(f ?? "")
                .toLowerCase()
                .includes(needle),
        );
    /** @type {Record<string, any[]>} */
    const out = {};
    for (const r of resources) {
        out[r.id] = (rows[r.id] ?? []).filter((item) => match(r.search(item)));
    }
    return out;
}
