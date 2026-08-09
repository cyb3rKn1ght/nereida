import { beforeEach, describe, expect, it, vi } from "vitest";

// The action builders call Wails bindings inside their `run` closures; mock the
// whole binding module so applyConfirm can be driven without a backend.
vi.mock("../../wailsjs/go/main/App", () => ({
    DeletePod: vi.fn(),
    DeleteDeployment: vi.fn(),
    DeleteJob: vi.fn(),
    DeleteStatefulSet: vi.fn(),
    DeleteDaemonSet: vi.fn(),
    DeleteCronJob: vi.fn(),
    DeleteService: vi.fn(),
    DeleteConfigMap: vi.fn(),
    DeleteSecret: vi.fn(),
    DeletePersistentVolumeClaim: vi.fn(),
    DeleteIngress: vi.fn(),
    DeleteHorizontalPodAutoscaler: vi.fn(),
    RestartDeployment: vi.fn(),
    RestartStatefulSet: vi.fn(),
    RestartDaemonSet: vi.fn(),
    SetJobSuspended: vi.fn(),
    SetDeploymentPaused: vi.fn(),
    SetCronJobSuspended: vi.fn(),
    TriggerCronJob: vi.fn(),
    SetNodeUnschedulable: vi.fn(),
    DrainNode: vi.fn(),
}));

import * as App from "../../wailsjs/go/main/App";
import { createActions } from "./actions.svelte.js";

const pod = { context: "ctx", namespace: "prod", name: "api-1", uid: "u1" };

describe("createActions", () => {
    beforeEach(() => {
        vi.clearAllMocks();
        for (const fn of Object.values(App)) fn.mockResolvedValue(undefined);
    });

    it("builds a delete confirmation with the danger flag and a run closure", () => {
        const actions = createActions({ refetch: vi.fn() });
        actions.askDeletePod(pod);

        const c = actions.confirmAction;
        expect(c).toMatchObject({
            verb: "Delete",
            noun: "pod",
            namespace: "prod",
            name: "api-1",
            danger: true,
        });
        expect(typeof c.run).toBe("function");
    });

    it("toggles verb and the flipped state from the current value", () => {
        const actions = createActions({ refetch: vi.fn() });

        actions.askToggleJobSuspend({ ...pod, suspend: false });
        expect(actions.confirmAction.verb).toBe("Suspend");

        actions.askToggleJobSuspend({ ...pod, suspend: true });
        expect(actions.confirmAction.verb).toBe("Resume");

        // Running the (resume) action passes the negation of the current state.
        return actions.applyConfirm().then(() => {
            expect(App.SetJobSuspended).toHaveBeenCalledWith(
                "ctx",
                "prod",
                "api-1",
                "u1",
                false,
            );
        });
    });

    it("applyConfirm runs the binding, clears the dialog, then refetches", async () => {
        const refetch = vi.fn().mockResolvedValue(undefined);
        const actions = createActions({ refetch });

        actions.askDeletePod(pod);
        await actions.applyConfirm();

        expect(App.DeletePod).toHaveBeenCalledWith(
            "ctx",
            "prod",
            "api-1",
            "u1",
        );
        expect(actions.confirmAction).toBeNull();
        expect(actions.actionError).toBe("");
        expect(refetch).toHaveBeenCalledOnce();
    });

    it("applyConfirm surfaces an error and keeps the dialog open without refetching", async () => {
        const refetch = vi.fn();
        App.DeletePod.mockRejectedValue(new Error("forbidden"));
        const actions = createActions({ refetch });

        actions.askDeletePod(pod);
        await actions.applyConfirm();

        expect(actions.actionError).toContain("forbidden");
        expect(actions.confirmAction).not.toBeNull();
        expect(refetch).not.toHaveBeenCalled();
    });

    it("dismiss clears the dialog and any prior error", () => {
        const actions = createActions({ refetch: vi.fn() });
        actions.askDeletePod(pod);
        actions.dismiss();
        expect(actions.confirmAction).toBeNull();
        expect(actions.actionError).toBe("");
    });

    it("drain reports partial eviction failures as an error", async () => {
        App.DrainNode.mockResolvedValue({
            evicted: 2,
            skipped: 1,
            failures: ["pod-x blocked by PDB"],
        });
        const actions = createActions({ refetch: vi.fn() });

        actions.askDrainNode({ context: "ctx", name: "node-a", uid: "n1" });
        await actions.applyConfirm();

        expect(actions.actionError).toContain("could not be evicted");
        expect(actions.confirmAction).not.toBeNull();
    });
});
