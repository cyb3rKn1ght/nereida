import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { resources } from "./resources.js";
import { kinds } from "./kinds.js";

// Cross-layer consistency for resource kinds.
//
// Adding a Kubernetes kind touches several frontend registries that nothing
// else forces into agreement: resources.js (table views, which drive the
// App.svelte render switch), kinds.js (detail/create metadata), and
// OverviewTab.svelte (the per-kind field rows plus the Event
// involvedObject.kind map). Each module is already checked *internally* by its
// own test (resources.test.js, kinds.test.js); this file locks the *seams
// between* them, so a kind wired into one layer but forgotten in another fails
// the build instead of shipping a blank tab, a labelless detail modal, or a
// detail pane that throws on an undefined field map.
//
// The Svelte components aren't importable as data, so we read their source and
// extract the kind tokens by regex. Comparing sorted *sets* keeps the
// extraction robust to incidental duplicate references and to formatting.
//
// The Go core registry (core/registry.go) is guarded on its own side by
// core/registry_test.go (GVK/index consistency plus a per-kind seed
// completeness check). The Go<->frontend contract — that kinds.js and the Go
// kindRegistry serve the same set of kinds — is locked there too, by
// TestKindRegistryMatchesFrontend, which reads this directory's kinds.js.
// Because the checks below already tie kinds.js to resources.js, App.svelte,
// and OverviewTab, that one cross-language check transitively keeps the Go core
// in agreement with every frontend layer here.

const readSrc = (rel) =>
    readFileSync(fileURLToPath(new URL(rel, import.meta.url)), "utf8");

/** Unique, sorted first-capture-group matches of `re` across `src`. */
const tokens = (src, re) =>
    [...new Set([...src.matchAll(re)].map((m) => m[1]))].sort();

/** The substring of `src` from `start` up to the first `end` that follows it. */
const between = (src, start, end) => {
    const i = src.indexOf(start);
    if (i === -1) throw new Error(`anchor not found: ${start}`);
    const j = src.indexOf(end, i + start.length);
    if (j === -1) throw new Error(`closing anchor not found after ${start}: ${end}`);
    return src.slice(i, j);
};

const viewIds = resources.map((r) => r.id).sort();
const kindIds = kinds.map((k) => k.kind).sort();

const appSrc = readSrc("../App.svelte");
const overviewSrc = readSrc("./OverviewTab.svelte");

// App.svelte's main render switch has one `data.view === "<id>"` branch per view.
const switchViews = tokens(appSrc, /data\.view === "([a-z]+)"/g);
// App.svelte's detail dispatch: openDetail("<kind>", row) per actionable kind.
const openDetailKinds = tokens(appSrc, /openDetail\("([a-z]+)"/g);

// OverviewTab.svelte's `const fields = $derived({ <kind>: [...] }[kind])`. The
// only `name: [` shapes inside the block are the kind keys; the field rows
// themselves are `["Label", value]` tuples.
const overviewFieldKinds = tokens(
    between(overviewSrc, "const fields = $derived(", "}[kind]"),
    /([a-z]+):\s*\[/g,
);
// OverviewTab.svelte's `const eventKinds = { <kind>: "<K8sKind>" }`.
const eventKindKeys = tokens(
    between(overviewSrc, "const eventKinds = {", "};"),
    /([a-z]+):\s*"/g,
);

describe("cross-layer kind registry consistency", () => {
    it("renders exactly the resource views declared in resources.js", () => {
        // Every table view has a render branch, and no branch outlives its view.
        expect(switchViews).toEqual(viewIds);
    });

    it("opens detail only for kinds defined in kinds.js, and for all of them", () => {
        // openDetail(kind) must resolve to a label, a YAML getter, and an
        // Overview entry — i.e. a kinds.js catalog entry.
        expect(openDetailKinds).toEqual(kindIds);
    });

    it("gives every detail kind a row of Overview fields", () => {
        // A missing entry makes `fields` undefined and the detail pane throws.
        expect(overviewFieldKinds).toEqual(kindIds);
    });

    it("maps every detail kind to an Event involvedObject.kind", () => {
        // A missing entry sends an undefined kind into the events query.
        expect(eventKindKeys).toEqual(kindIds);
    });

    it("seeds create skeletons only for views that exist in resources.js", () => {
        const resourceIds = new Set(viewIds);
        for (const k of kinds.filter((entry) => entry.view)) {
            expect(resourceIds.has(k.view), `kinds.js view "${k.view}"`).toBe(
                true,
            );
        }
    });
});
