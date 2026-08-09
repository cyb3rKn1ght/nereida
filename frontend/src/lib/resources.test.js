import { describe, expect, it } from "vitest";
import { filterRows, resources, resourceById } from "./resources.js";

describe("filterRows", () => {
    const rows = {
        pods: [
            { name: "api-1", namespace: "prod" },
            { name: "web-1", namespace: "staging" },
        ],
        nodes: [{ name: "node-a" }],
    };

    it("matches case-insensitively on a descriptor's search fields", () => {
        const out = filterRows(rows, "API");
        expect(out.pods.map((p) => p.name)).toEqual(["api-1"]);
    });

    it("matches on any searched field (e.g. namespace)", () => {
        const out = filterRows(rows, "staging");
        expect(out.pods.map((p) => p.name)).toEqual(["web-1"]);
    });

    it("returns all rows for an empty query", () => {
        const out = filterRows(rows, "");
        expect(out.pods).toHaveLength(2);
        expect(out.nodes).toHaveLength(1);
    });

    it("returns an empty array for views with no rows", () => {
        const out = filterRows(rows, "anything");
        // A view present in the registry but absent from rows yields [].
        expect(out.deployments).toEqual([]);
    });

    it("produces an entry for every registered resource", () => {
        const out = filterRows({}, "");
        for (const r of resources) {
            expect(out[r.id]).toEqual([]);
        }
        expect(Object.keys(out).sort()).toEqual(
            Object.keys(resourceById).sort(),
        );
    });

    it("orders tabs by common Kubernetes workflow", () => {
        expect(resources.map((r) => r.id)).toEqual([
            "pods",
            "deployments",
            "statefulsets",
            "daemonsets",
            "jobs",
            "cronjobs",
            "services",
            "ingresses",
            "hpas",
            "pvcs",
            "configmaps",
            "secrets",
            "events",
            "nodes",
        ]);
    });
});
