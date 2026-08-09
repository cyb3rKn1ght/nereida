import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushSync } from "svelte";

// clusterData imports these Wails bindings directly; stub them so the data
// layer runs without a backend. changeSelection only touches the metadata
// bindings (GetNamespaces/GetDefaultNamespace) and DisconnectContexts.
vi.mock("../../wailsjs/go/main/App", () => ({
    GetContexts: vi.fn(async () => [{ name: "ctx", current: true }]),
    GetNamespaces: vi.fn(async () => ({ items: ["default"], errors: [] })),
    GetDefaultNamespace: vi.fn(async () => "default"),
    DisconnectContexts: vi.fn(),
}));

// Each descriptor fetch hands back a fresh deferred and records its resolver in
// `ctl[view]`, so a test can hold a request in flight across a view change and
// resolve requests in any order.
const ctl = vi.hoisted(() => ({
    /** @type {{ resolve: (v: any) => void }[]} */
    pods: [],
    /** @type {{ resolve: (v: any) => void }[]} */
    deployments: [],
}));
vi.mock("./resources.js", () => {
    const defer = (/** @type {"pods"|"deployments"} */ key) => {
        let resolve;
        const p = new Promise((r) => {
            resolve = r;
        });
        ctl[key].push({ resolve });
        return p;
    };
    const pods = {
        id: "pods",
        label: "Pods",
        search: () => [],
        fetch: vi.fn(() => defer("pods")),
    };
    const deployments = {
        id: "deployments",
        label: "Deployments",
        search: () => [],
        fetch: vi.fn(() => defer("deployments")),
    };
    return {
        resources: [pods, deployments],
        resourceById: { pods, deployments },
        // Identity filter: `filtered[view]` is then exactly `rows[view]`, so the
        // assertions speak directly to which view key the rows landed under.
        filterRows: (rows) => rows,
    };
});

// No real interval/visibility wiring in the unit env, and no localStorage I/O.
vi.mock("./polling.js", () => ({ createVisibilityPoll: () => () => {} }));
vi.mock("./persist.js", () => ({
    readPersistedState: () => null,
    writePersistedState: () => {},
}));

import { createClusterData } from "./clusterData.svelte.js";

// Spin the microtask queue until `pred` holds, so we can wait for an async
// fetch to be *issued* without coupling to the exact number of awaits upstream.
async function drainUntil(pred, label) {
    for (let i = 0; i < 100; i++) {
        if (pred()) return;
        await Promise.resolve();
    }
    throw new Error(`condition never met: ${label}`);
}

const row = (name) => ({ id: name, name, namespace: "default" });
const names = (rows) => (rows ?? []).map((r) => r.name);

describe("createClusterData fetch sequencing", () => {
    /** @type {() => void} */
    let dispose;

    beforeEach(() => {
        ctl.pods.length = 0;
        ctl.deployments.length = 0;
    });
    afterEach(() => {
        dispose?.();
        dispose = undefined;
    });

    it("files an in-flight fetch under the view it was issued for, not the live view at resolution", async () => {
        /** @type {ReturnType<typeof createClusterData>} */
        let data;
        dispose = $effect.root(() => {
            data = createClusterData();
        });

        // changeSelection holds initialFetchDone=false across its `await
        // fetchData()`, so a view switch during that window is *not* funnelled
        // through the refetch effect and never bumps reqSeq — the exact gap
        // where a resolving request could misfile under the new view.
        const selecting = data.changeSelection(["ctx"]);
        await drainUntil(() => ctl.pods.length === 1, "pods fetch issued");

        // Switch to deployments while the pods request is still in flight.
        data.view = "deployments";
        flushSync(); // refetch effect runs but early-returns (initialFetchDone false)
        // Proof the gate held: no deployments fetch was issued, so reqSeq did
        // not advance and the in-flight pods request is not "superseded".
        expect(ctl.deployments.length).toBe(0);

        // The pods request now comes back.
        ctl.pods[0].resolve({ items: [row("api")], errors: [] });
        await selecting;
        flushSync();

        expect(data.view).toBe("deployments");
        // Pod rows belong under "pods" (where the request was issued), never
        // under the now-active "deployments" view.
        expect(names(data.filtered.pods)).toEqual(["api"]);
        expect(data.filtered.deployments ?? []).toEqual([]);
    });

    it("drops a superseded (older) fetch even when it resolves after the newer one started", async () => {
        /** @type {ReturnType<typeof createClusterData>} */
        let data;
        dispose = $effect.root(() => {
            data = createClusterData();
        });

        // Get past init with a completed pods fetch so initialFetchDone latches.
        const selecting = data.changeSelection(["ctx"]);
        await drainUntil(() => ctl.pods.length === 1, "initial pods fetch");
        ctl.pods[0].resolve({ items: [], errors: [] });
        await selecting;

        // Older request: a foreground pods fetch, held in flight.
        data.fetchData();
        await drainUntil(() => ctl.pods.length === 2, "older pods fetch");

        // Newer request: switching the view runs the refetch effect (now that
        // initialFetchDone is true), which bumps reqSeq and fetches deployments.
        data.view = "deployments";
        flushSync();
        await drainUntil(
            () => ctl.deployments.length === 1,
            "newer deployments fetch",
        );

        // Resolve the older one last; it must be dropped, not applied.
        ctl.pods[1].resolve({ items: [row("stale-pod")], errors: [] });
        ctl.deployments[0].resolve({ items: [row("dep")], errors: [] });
        await drainUntil(
            () => names(data.filtered.deployments).length === 1,
            "newer applied",
        );
        flushSync();

        expect(names(data.filtered.deployments)).toEqual(["dep"]);
        // The stale pods result was discarded, leaving the empty init rows.
        expect(data.filtered.pods ?? []).toEqual([]);
    });
});
