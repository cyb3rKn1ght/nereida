// The dialog/overlay layer, extracted from App.svelte.
//
// Every transient overlay the main view can raise is a small open/close state
// machine: the logs/exec/port-forward modal, the detail (Overview + YAML)
// modal, the scale and rollback dialogs, and the create-from-YAML dialog. This
// module owns that state and the openers/closers; App.svelte renders each
// overlay from the getters and wires the table row actions to the openers.
//
// It deliberately holds no data dependency: openCreate just stores whatever
// target the caller hands it, so App.svelte builds the seeded create target
// (which needs the active cluster/namespace) and this module stays decoupled
// from the data layer.

/** @typedef {import("../../wailsjs/go/models").core.PodInfo} PodInfo */

export function createDialogs() {
    // Active logs/exec/port-forward modal: null when closed.
    /**
     * @type {
     *   | { kind: "logs" | "exec" | "portforward", pod: PodInfo }
     *   | { kind: "agglogs", workloadKind: "deployment" | "statefulset" | "daemonset" | "job", item: any }
     *   | null
     * }
     */
    let modal = $state(null);

    // Detail (Overview + YAML) modal: null when closed, else { kind, item }.
    /** @type {{ kind: "pod" | "deployment" | "statefulset" | "daemonset" | "job" | "cronjob" | "pvc" | "ingress" | "hpa" | "service" | "configmap" | "secret" | "node", item: any } | null} */
    let detail = $state(null);

    // Scale dialog: which workload is being scaled. ScaleDialog owns the replica
    // input, validation, and apply.
    /** @type {import("../../wailsjs/go/models").core.DeploymentInfo | import("../../wailsjs/go/models").core.StatefulSetInfo | null} */
    let scaleTarget = $state(null);
    /** @type {"deployment" | "statefulset"} */
    let scaleKind = $state("deployment");

    // Rollback picker: which workload's history is open. RollbackDialog loads the
    // revisions and applies the undo.
    /** @type {any} */
    let rollbackTarget = $state(null);
    /** @type {"deployment" | "statefulset" | "daemonset"} */
    let rollbackKind = $state("deployment");

    // Create dialog: null when closed. The target (kind/label/skeleton + seeded
    // cluster/namespace) is captured by the caller at open time so a tab switch
    // underneath doesn't change the manifest's destination.
    /** @type {{ kind: string, label: string, skeleton: string, context: string, namespaces: string[], namespace: string } | null} */
    let createTarget = $state(null);

    /** @param {PodInfo} pod */
    const openLogs = (pod) => (modal = { kind: "logs", pod });
    /** @param {PodInfo} pod */
    const openExec = (pod) => (modal = { kind: "exec", pod });
    /** @param {PodInfo} pod */
    const openPortForward = (pod) => (modal = { kind: "portforward", pod });
    /**
     * @param {any} item A Deployment/StatefulSet/DaemonSet/Job row.
     * @param {"deployment" | "statefulset" | "daemonset" | "job"} workloadKind
     */
    const openAggLogs = (item, workloadKind) =>
        (modal = { kind: "agglogs", workloadKind, item });
    const closeModal = () => (modal = null);

    /**
     * Open the detail modal for a row. One opener for every kind — adding a
     * resource needs no new opener, just a tab and a detail label.
     * @param {NonNullable<typeof detail>["kind"]} kind
     * @param {any} item
     */
    const openDetail = (kind, item) => (detail = { kind, item });
    const closeDetail = () => (detail = null);

    /**
     * @param {import("../../wailsjs/go/models").core.DeploymentInfo | import("../../wailsjs/go/models").core.StatefulSetInfo} target
     * @param {"deployment" | "statefulset"} [kind]
     */
    function openScale(target, kind = "deployment") {
        scaleTarget = target;
        scaleKind = kind;
    }
    const closeScale = () => (scaleTarget = null);

    /**
     * @param {any} item
     * @param {"deployment" | "statefulset" | "daemonset"} [kind]
     */
    function openRollback(item, kind = "deployment") {
        rollbackTarget = item;
        rollbackKind = kind;
    }
    const closeRollback = () => (rollbackTarget = null);

    /** @param {NonNullable<typeof createTarget>} target */
    const openCreate = (target) => (createTarget = target);
    const closeCreate = () => (createTarget = null);

    return {
        get modal() {
            return modal;
        },
        get detail() {
            return detail;
        },
        get scaleTarget() {
            return scaleTarget;
        },
        get scaleKind() {
            return scaleKind;
        },
        get rollbackTarget() {
            return rollbackTarget;
        },
        get rollbackKind() {
            return rollbackKind;
        },
        get createTarget() {
            return createTarget;
        },
        openLogs,
        openExec,
        openPortForward,
        openAggLogs,
        closeModal,
        openDetail,
        closeDetail,
        openScale,
        closeScale,
        openRollback,
        closeRollback,
        openCreate,
        closeCreate,
    };
}
