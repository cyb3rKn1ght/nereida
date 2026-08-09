// Mutating actions, all gated behind one confirmation flow.
//
// Every mutation a table can trigger (delete, restart, suspend/resume, pause,
// trigger, cordon, drain) routes through the same confirm dialog. This module
// owns that dialog's state plus the builders that produce each confirmation,
// so App.svelte just wires `actions.askX` handlers to the tables and renders
// `actions.confirmAction`. `createActions({ refetch })` calls `refetch` after a
// successful mutation so the affected view reloads.

import {
    DeletePod,
    DeleteDeployment,
    DeleteJob,
    DeleteStatefulSet,
    DeleteDaemonSet,
    DeleteCronJob,
    DeleteService,
    DeleteConfigMap,
    DeleteSecret,
    DeletePersistentVolumeClaim,
    DeleteIngress,
    DeleteHorizontalPodAutoscaler,
    RestartDeployment,
    RestartStatefulSet,
    RestartDaemonSet,
    SetJobSuspended,
    SetDeploymentPaused,
    SetCronJobSuspended,
    TriggerCronJob,
    SetNodeUnschedulable,
    DrainNode,
} from "../../wailsjs/go/main/App";

/**
 * @typedef {{
 *   verb: string, noun: string, namespace: string, name: string,
 *   hint?: string, danger?: boolean, run: () => Promise<void>,
 * }} ConfirmAction
 */

/**
 * @param {{ refetch: () => Promise<any> | any }} deps
 *   `refetch` reloads the active view after a mutation succeeds.
 */
export function createActions({ refetch }) {
    /** @type {ConfirmAction | null} */
    let confirmAction = $state(null);
    let actionRunning = $state(false);
    let actionError = $state("");

    /** @param {ConfirmAction} action */
    function ask(action) {
        actionError = "";
        confirmAction = action;
    }

    /** Dismiss the dialog without running the action. */
    function dismiss() {
        confirmAction = null;
        actionError = "";
    }

    async function applyConfirm() {
        if (!confirmAction) return;
        actionRunning = true;
        try {
            await confirmAction.run();
            confirmAction = null;
            actionError = "";
            await refetch();
        } catch (err) {
            actionError = String(err);
        } finally {
            actionRunning = false;
        }
    }

    // The common confirmations are built from factories so each handler is one
    // line; only the genuinely bespoke ones (node cordon/drain, cron trigger)
    // are spelled out. All resolve to the same `ask({...})` shape consumed by
    // the confirmation dialog.

    /**
     * Delete a namespaced resource via Fn(context, namespace, name, uid).
     * @param {string} noun @param {string} hint @param {(c:string,n:string,name:string,uid:string)=>Promise<any>} Fn
     */
    const askDelete = (noun, hint, Fn) => (item) =>
        ask({
            verb: "Delete",
            noun,
            namespace: item.namespace,
            name: item.name,
            hint,
            danger: true,
            run: () => Fn(item.context, item.namespace, item.name, item.uid),
        });

    /**
     * Rollout-restart a workload via Fn(context, namespace, name, uid).
     * @param {string} noun @param {(c:string,n:string,name:string,uid:string)=>Promise<any>} Fn
     */
    const askRestart = (noun, Fn) => (item) =>
        ask({
            verb: "Restart",
            noun,
            namespace: item.namespace,
            name: item.name,
            hint: "Rolls all pods (rollout restart).",
            run: () => Fn(item.context, item.namespace, item.name, item.uid),
        });

    /**
     * Two-state toggle on a namespaced resource. `on(item)` reports the current
     * state; `whenOn`/`whenOff` supply the verb+hint for each side, and the
     * flipped state is passed to Fn(context, namespace, name, uid, next).
     * @param {string} noun
     * @param {(item:any)=>boolean} on
     * @param {{verb:string,hint:string}} whenOn
     * @param {{verb:string,hint:string}} whenOff
     * @param {(c:string,n:string,name:string,uid:string,next:boolean)=>Promise<any>} Fn
     */
    const askToggle = (noun, on, whenOn, whenOff, Fn) => (item) => {
        const isOn = on(item);
        const { verb, hint } = isOn ? whenOn : whenOff;
        return ask({
            verb,
            noun,
            namespace: item.namespace,
            name: item.name,
            hint,
            run: () =>
                Fn(item.context, item.namespace, item.name, item.uid, !isOn),
        });
    };

    const askDeletePod = askDelete(
        "pod",
        "A controller-managed pod will be recreated.",
        DeletePod,
    );
    const askDeleteDeployment = askDelete(
        "deployment",
        "Its ReplicaSets and pods are removed too.",
        DeleteDeployment,
    );
    const askDeleteJob = askDelete(
        "job",
        "Its managed pods are removed too.",
        DeleteJob,
    );
    const askDeleteStatefulSet = askDelete(
        "stateful set",
        "Its pods are removed too (PVCs are kept).",
        DeleteStatefulSet,
    );
    const askDeleteDaemonSet = askDelete(
        "daemon set",
        "Its pods are removed from every node.",
        DeleteDaemonSet,
    );
    const askDeleteCronJob = askDelete(
        "CronJob",
        "Its Jobs and their pods are removed too.",
        DeleteCronJob,
    );
    const askDeleteService = askDelete(
        "service",
        "Routing to its endpoints stops immediately.",
        DeleteService,
    );
    const askDeleteConfigMap = askDelete(
        "config map",
        "Pods mounting it keep their copy until they restart.",
        DeleteConfigMap,
    );
    const askDeleteSecret = askDelete(
        "secret",
        "Pods mounting it keep their copy until they restart.",
        DeleteSecret,
    );
    const askDeletePVC = askDelete(
        "persistent volume claim",
        "The bound volume follows its reclaim policy (data may be deleted).",
        DeletePersistentVolumeClaim,
    );
    const askDeleteIngress = askDelete(
        "ingress",
        "External routing it defines stops.",
        DeleteIngress,
    );
    const askDeleteHPA = askDelete(
        "horizontal pod autoscaler",
        "The target workload keeps its current replica count (no longer autoscaled).",
        DeleteHorizontalPodAutoscaler,
    );

    const askRestartDeployment = askRestart("deployment", RestartDeployment);
    const askRestartStatefulSet = askRestart(
        "stateful set",
        RestartStatefulSet,
    );
    const askRestartDaemonSet = askRestart("daemon set", RestartDaemonSet);

    const askToggleJobSuspend = askToggle(
        "job",
        (j) => j.suspend,
        {
            verb: "Resume",
            hint: "The Job controller recreates pods and continues.",
        },
        {
            verb: "Suspend",
            hint: "Active pods are deleted; the Job stops making progress until resumed.",
        },
        SetJobSuspended,
    );
    const askToggleDeploymentPause = askToggle(
        "deployment rollout",
        (d) => d.paused,
        {
            verb: "Resume",
            hint: "The Deployment controller will resume rollout reconciliation.",
        },
        {
            verb: "Pause",
            hint: "Existing pods keep running while rollout reconciliation is paused.",
        },
        SetDeploymentPaused,
    );
    const askToggleCronJobSuspend = askToggle(
        "CronJob",
        (c) => c.suspend,
        { verb: "Resume", hint: "Scheduled runs will resume." },
        {
            verb: "Suspend",
            hint: "Future scheduled runs are paused; active Jobs are unchanged.",
        },
        SetCronJobSuspended,
    );

    /** @param {import("../../wailsjs/go/models").core.CronJobInfo} cronjob */
    const askTriggerCronJob = (cronjob) =>
        ask({
            verb: "Trigger",
            noun: "CronJob now",
            namespace: cronjob.namespace,
            name: cronjob.name,
            hint: "Creates a one-off Job from the current job template.",
            run: () =>
                TriggerCronJob(
                    cronjob.context,
                    cronjob.namespace,
                    cronjob.name,
                    cronjob.uid,
                ),
        });

    // Nodes are cluster-scoped: the confirm dialog shows context/name, and the
    // backend calls omit a namespace, so these stay outside the factories.
    /** @param {import("../../wailsjs/go/models").core.NodeInfo} node */
    const askToggleNodeCordon = (node) =>
        ask({
            verb: node.unschedulable ? "Uncordon" : "Cordon",
            noun: "node",
            namespace: node.context,
            name: node.name,
            hint: node.unschedulable
                ? "New pods may be scheduled onto this node again."
                : "Existing pods remain; new pods will not be scheduled here.",
            run: () =>
                SetNodeUnschedulable(
                    node.context,
                    node.name,
                    node.uid,
                    !node.unschedulable,
                ),
        });

    /** @param {import("../../wailsjs/go/models").core.NodeInfo} node */
    const askDrainNode = (node) =>
        ask({
            verb: "Drain",
            noun: "node",
            namespace: node.context,
            name: node.name,
            hint: "Cordons the node and evicts its pods (DaemonSet and static pods are kept). Eviction honors PodDisruptionBudgets.",
            danger: true,
            run: async () => {
                const res = await DrainNode(node.context, node.name, node.uid);
                // Surface partial failures (e.g. a PDB blocking eviction).
                if (res.failures && res.failures.length) {
                    throw new Error(
                        `Evicted ${res.evicted}, skipped ${res.skipped}, but ${res.failures.length} could not be evicted: ${res.failures.join("; ")}`,
                    );
                }
            },
        });

    return {
        get confirmAction() {
            return confirmAction;
        },
        get actionRunning() {
            return actionRunning;
        },
        get actionError() {
            return actionError;
        },
        applyConfirm,
        dismiss,
        askDeletePod,
        askDeleteDeployment,
        askDeleteJob,
        askDeleteStatefulSet,
        askDeleteDaemonSet,
        askDeleteCronJob,
        askDeleteService,
        askDeleteConfigMap,
        askDeleteSecret,
        askDeletePVC,
        askDeleteIngress,
        askDeleteHPA,
        askRestartDeployment,
        askRestartStatefulSet,
        askRestartDaemonSet,
        askToggleJobSuspend,
        askToggleDeploymentPause,
        askToggleCronJobSuspend,
        askTriggerCronJob,
        askToggleNodeCordon,
        askDrainNode,
    };
}
