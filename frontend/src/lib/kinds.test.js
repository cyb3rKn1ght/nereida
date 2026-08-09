import { describe, expect, it, vi } from "vitest";

// kinds.js imports the per-kind YAML bindings; stub them so importing the
// catalog doesn't reach for a live Wails backend.
vi.mock("../../wailsjs/go/main/App", () => ({
    GetPodYAML: vi.fn(),
    GetDeploymentYAML: vi.fn(),
    GetStatefulSetYAML: vi.fn(),
    GetDaemonSetYAML: vi.fn(),
    GetJobYAML: vi.fn(),
    GetCronJobYAML: vi.fn(),
    GetPVCYAML: vi.fn(),
    GetIngressYAML: vi.fn(),
    GetHPAYAML: vi.fn(),
    GetConfigMapYAML: vi.fn(),
    GetServiceYAML: vi.fn(),
    GetSecretYAML: vi.fn(),
    GetNodeYAML: vi.fn(),
}));

import { kinds, detailLabels, yamlFetch, createConfigs } from "./kinds.js";

// The k8s Kind string each catalog entry's create skeleton must declare. Listed
// here so a mis-pasted skeleton (e.g. a Deployment body under "statefulset") is
// caught instead of silently seeding the wrong manifest.
const expectedK8sKind = {
    pod: "Pod",
    deployment: "Deployment",
    statefulset: "StatefulSet",
    daemonset: "DaemonSet",
    job: "Job",
    cronjob: "CronJob",
    pvc: "PersistentVolumeClaim",
    ingress: "Ingress",
    hpa: "HorizontalPodAutoscaler",
    service: "Service",
    configmap: "ConfigMap",
    secret: "Secret",
    node: "Node",
};

describe("kinds catalog", () => {
    it("covers exactly the known detail kinds", () => {
        expect(kinds.map((k) => k.kind).sort()).toEqual(
            Object.keys(expectedK8sKind).sort(),
        );
    });

    it("derives detailLabels and yamlFetch for every kind", () => {
        for (const k of kinds) {
            expect(detailLabels[k.kind]).toBe(k.label);
            expect(typeof yamlFetch[k.kind]).toBe("function");
        }
        expect(Object.keys(yamlFetch).sort()).toEqual(
            Object.keys(detailLabels).sort(),
        );
    });

    it("builds createConfigs only for creatable kinds, keyed by view", () => {
        // Node is YAML-viewable but not creatable: no skeleton, no create entry.
        expect(createConfigs.nodes).toBeUndefined();
        const creatable = kinds.filter((k) => k.skeleton);
        expect(Object.keys(createConfigs).sort()).toEqual(
            creatable.map((k) => k.view).sort(),
        );
        for (const k of creatable) {
            expect(createConfigs[k.view]).toEqual({
                kind: k.kind,
                skeleton: k.skeleton,
            });
        }
    });

    it("seeds each create skeleton with the matching kind", () => {
        for (const k of kinds.filter((k) => k.skeleton)) {
            expect(k.skeleton).toContain(`kind: ${expectedK8sKind[k.kind]}`);
        }
    });
});
