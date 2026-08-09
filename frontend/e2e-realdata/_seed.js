// @ts-check
// Canonical names for the real-data fixture. Shared by global-setup.js (which
// seeds them) and the specs (which assert on them) so the two never drift.

// Dedicated minikube profile / kube context for the real-data suite. Using a
// throwaway profile keeps the destructive seeding away from the user's real
// clusters and gives us a second real context to exercise context-switching.
export const PROFILE = process.env.NEREIDA_E2E_PROFILE || "nereida-e2e";

// Everything namespaced lives here; teardown can drop the whole namespace.
export const NS = "nereida-e2e";

// One unique prefix makes every fixture searchable/disambiguable in the UI.
export const PREFIX = "nereida-e2e";

export const NAMES = {
    deployment: `${PREFIX}-web`,
    service: `${PREFIX}-web`,
    stsService: `${PREFIX}-sts`,
    statefulset: `${PREFIX}-sts`,
    daemonset: `${PREFIX}-agent`,
    job: `${PREFIX}-job`,
    cronjob: `${PREFIX}-cron`,
    pvc: `${PREFIX}-data`,
    configmap: `${PREFIX}-config`,
    secret: `${PREFIX}-secret`,
    hpa: `${PREFIX}-web`,
    ingress: `${PREFIX}-web`,
};

// Printed once by the web Deployment's container so the log-stream test has a
// deterministic string to wait for.
export const LOG_MARKER = "NEREIDA_E2E_LOG_MARKER";

// Plaintext value stored in the seeded Secret; the redaction/reveal test checks
// that it is hidden by default and only shown through the GUI-only reveal path.
export const SECRET_VALUE = "super-secret-e2e-value";

// Container port the web Deployment serves httpd on — used by the port-forward
// test so the forward actually binds to a listening port.
export const WEB_PORT = 8080;
