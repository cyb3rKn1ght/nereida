// Header subtitle formatting, extracted from App.svelte so the cluster/context
// summary string is computed by a pure, unit-testable function instead of an
// inline reactive expression.

/**
 * The distinct clusters behind a set of selected context names. A context maps
 * to its cluster; an unknown context falls back to its own name.
 * @param {string[]} selectedContexts
 * @param {{ name: string, cluster?: string }[]} contexts
 * @returns {string[]}
 */
export function distinctClusters(selectedContexts, contexts) {
    return [
        ...new Set(
            selectedContexts.map(
                (n) => contexts.find((c) => c.name === n)?.cluster || n,
            ),
        ),
    ];
}

/**
 * Build the header subtitle: selected/total contexts, distinct clusters, the
 * active view's row count, and the namespace count.
 * @param {{
 *   selectedContexts: string[],
 *   contexts: { name: string, cluster?: string }[],
 *   count: number,
 *   view: string,
 *   namespaces: string[],
 * }} args
 * @returns {string}
 */
export function formatHeaderSummary({
    selectedContexts,
    contexts,
    count,
    view,
    namespaces,
}) {
    const clusters = distinctClusters(selectedContexts, contexts);
    const clusterWord = clusters.length === 1 ? "cluster" : "clusters";
    const clusterList = clusters.length ? ` (${clusters.join(", ")})` : "";
    const nsCount = namespaces.filter((n) => n).length;
    return (
        `${selectedContexts.length}/${contexts.length} contexts · ` +
        `${clusters.length} ${clusterWord}${clusterList} · ` +
        `${count} ${view} · ${nsCount} namespaces`
    );
}
