import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { readPersistedState, writePersistedState } from "./persist.js";

const KEY = "nereida.ui-state.v1";

/** A minimal in-memory localStorage stand-in. */
function fakeStorage() {
    const map = new Map();
    return {
        getItem: (k) => (map.has(k) ? map.get(k) : null),
        setItem: (k, v) => map.set(k, String(v)),
        removeItem: (k) => map.delete(k),
        _map: map,
    };
}

describe("persist", () => {
    let store;
    beforeEach(() => {
        store = fakeStorage();
        vi.stubGlobal("window", { localStorage: store });
    });
    afterEach(() => {
        vi.unstubAllGlobals();
    });

    it("round-trips state through storage", () => {
        const state = {
            view: "pods",
            contexts: ["a", "b"],
            namespace: "prod",
        };
        writePersistedState(state);
        expect(JSON.parse(store.getItem(KEY))).toEqual(state);
        expect(readPersistedState()).toEqual(state);
    });

    it("returns null when nothing is stored", () => {
        expect(readPersistedState()).toBeNull();
    });

    it("returns null on corrupt JSON instead of throwing", () => {
        store.setItem(KEY, "{not json");
        expect(readPersistedState()).toBeNull();
    });

    it("survives storage access throwing (privacy mode)", () => {
        vi.stubGlobal("window", {
            get localStorage() {
                throw new Error("blocked");
            },
        });
        expect(readPersistedState()).toBeNull();
        expect(() => writePersistedState({ view: "pods" })).not.toThrow();
    });
});
