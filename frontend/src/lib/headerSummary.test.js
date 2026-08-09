import { describe, it, expect } from "vitest";
import { formatHeaderSummary, distinctClusters } from "./headerSummary.js";

const contexts = [
    { name: "ctx-a", cluster: "prod" },
    { name: "ctx-b", cluster: "prod" },
    { name: "ctx-c", cluster: "staging" },
];

describe("distinctClusters", () => {
    it("collapses contexts that share a cluster", () => {
        expect(distinctClusters(["ctx-a", "ctx-b"], contexts)).toEqual([
            "prod",
        ]);
    });

    it("lists each distinct cluster once, in selection order", () => {
        expect(distinctClusters(["ctx-c", "ctx-a"], contexts)).toEqual([
            "staging",
            "prod",
        ]);
    });

    it("falls back to the context name when it maps to no known cluster", () => {
        expect(distinctClusters(["mystery"], contexts)).toEqual(["mystery"]);
    });
});

describe("formatHeaderSummary", () => {
    it("singularizes 'cluster' and counts only non-empty namespaces", () => {
        const summary = formatHeaderSummary({
            selectedContexts: ["ctx-a", "ctx-b"],
            contexts,
            count: 7,
            view: "pods",
            namespaces: ["", "default", "kube-system"],
        });
        expect(summary).toBe(
            "2/3 contexts · 1 cluster (prod) · 7 pods · 2 namespaces",
        );
    });

    it("pluralizes 'clusters' across multiple clusters", () => {
        const summary = formatHeaderSummary({
            selectedContexts: ["ctx-a", "ctx-c"],
            contexts,
            count: 0,
            view: "deployments",
            namespaces: [],
        });
        expect(summary).toBe(
            "2/3 contexts · 2 clusters (prod, staging) · 0 deployments · 0 namespaces",
        );
    });

    it("omits the cluster list when nothing is selected", () => {
        const summary = formatHeaderSummary({
            selectedContexts: [],
            contexts,
            count: 0,
            view: "pods",
            namespaces: [],
        });
        expect(summary).toBe(
            "0/3 contexts · 0 clusters · 0 pods · 0 namespaces",
        );
    });
});
