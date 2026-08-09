// @ts-check
// Provisions a dedicated, ephemeral minikube cluster and seeds the real-data
// fixture.
//
// Design: the real-data suite owns a throwaway minikube *profile* (default
// `nereida-e2e`). global-setup creates it and points the app at it; teardown
// deletes it and restores the user's previous context. That keeps the
// destructive seeding off the user's real clusters and leaves no residue, while
// still giving the app a real cluster + a second real context to drive.
//
// Env knobs:
//   NEREIDA_E2E_PROFILE      override the profile/context name
//   NEREIDA_E2E_NO_CREATE=1  never run `minikube start` (skip if not running)
//   NEREIDA_E2E_KEEP=1       teardown keeps the cluster (fast local iteration)
import { execFileSync } from "node:child_process";
import { writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import {
    LOG_MARKER,
    NAMES,
    NS,
    PROFILE,
    SECRET_VALUE,
    WEB_PORT,
} from "./_seed.js";

const STATE_PATH = fileURLToPath(
    new URL("./.realdata-state.json", import.meta.url),
);

/** Run a binary, returning trimmed stdout. Throws on non-zero exit. */
function run(bin, args, opts = {}) {
    return execFileSync(bin, args, {
        encoding: "utf8",
        stdio: ["pipe", "pipe", "pipe"],
        ...opts,
    });
}

/** kubectl scoped to the e2e cluster, so we never touch the wrong context. */
function kubectl(args, opts = {}) {
    return run("kubectl", ["--context", PROFILE, ...args], opts);
}

/** True if the cluster answers (profile exists and is running). */
function clusterReady() {
    try {
        run("minikube", ["status", "-p", PROFILE]);
        return true;
    } catch {
        return false;
    }
}

const manifest = `
apiVersion: v1
kind: Namespace
metadata: { name: ${NS} }
---
apiVersion: v1
kind: ConfigMap
metadata: { name: ${NAMES.configmap}, namespace: ${NS} }
data: { greeting: "hello from nereida e2e" }
---
apiVersion: v1
kind: Secret
metadata: { name: ${NAMES.secret}, namespace: ${NS} }
type: Opaque
stringData: { token: "${SECRET_VALUE}" }
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: ${NAMES.deployment}
  namespace: ${NS}
  labels: { app: ${NAMES.deployment} }
spec:
  replicas: 1
  selector: { matchLabels: { app: ${NAMES.deployment} } }
  template:
    metadata: { labels: { app: ${NAMES.deployment} } }
    spec:
      terminationGracePeriodSeconds: 1
      containers:
        - name: app
          image: busybox:1.36
          ports: [{ name: http, containerPort: ${WEB_PORT} }]
          # Print a marker for the log test, then serve httpd on ${WEB_PORT}
          # (so the port-forward test binds a real listener) and idle.
          command:
            - sh
            - -c
            - >
              echo ${LOG_MARKER};
              mkdir -p /tmp/www && echo ok > /tmp/www/index.html;
              httpd -f -h /tmp/www -p ${WEB_PORT} &
              while true; do sleep 3600; done
          resources:
            requests: { cpu: 10m, memory: 16Mi }
---
apiVersion: v1
kind: Service
metadata: { name: ${NAMES.service}, namespace: ${NS} }
spec:
  selector: { app: ${NAMES.deployment} }
  ports: [{ name: http, port: 80, targetPort: ${WEB_PORT} }]
---
apiVersion: v1
kind: Service
metadata: { name: ${NAMES.stsService}, namespace: ${NS} }
spec:
  clusterIP: None
  selector: { app: ${NAMES.statefulset} }
  ports: [{ name: http, port: 80, targetPort: 8080 }]
---
apiVersion: apps/v1
kind: StatefulSet
metadata: { name: ${NAMES.statefulset}, namespace: ${NS}, labels: { app: ${NAMES.statefulset} } }
spec:
  serviceName: ${NAMES.stsService}
  replicas: 1
  selector: { matchLabels: { app: ${NAMES.statefulset} } }
  template:
    metadata: { labels: { app: ${NAMES.statefulset} } }
    spec:
      terminationGracePeriodSeconds: 1
      containers:
        - name: app
          image: busybox:1.36
          command: ["sh", "-c", "while true; do sleep 3600; done"]
          resources:
            requests: { cpu: 10m, memory: 16Mi }
---
apiVersion: apps/v1
kind: DaemonSet
metadata: { name: ${NAMES.daemonset}, namespace: ${NS}, labels: { app: ${NAMES.daemonset} } }
spec:
  selector: { matchLabels: { app: ${NAMES.daemonset} } }
  template:
    metadata: { labels: { app: ${NAMES.daemonset} } }
    spec:
      terminationGracePeriodSeconds: 1
      containers:
        - name: app
          image: busybox:1.36
          command: ["sh", "-c", "while true; do sleep 3600; done"]
          resources:
            requests: { cpu: 10m, memory: 16Mi }
---
apiVersion: batch/v1
kind: Job
metadata: { name: ${NAMES.job}, namespace: ${NS} }
spec:
  backoffLimit: 2
  template:
    spec:
      restartPolicy: Never
      containers:
        - name: app
          image: busybox:1.36
          command: ["sh", "-c", "echo job complete"]
---
apiVersion: batch/v1
kind: CronJob
metadata: { name: ${NAMES.cronjob}, namespace: ${NS} }
spec:
  schedule: "0 0 31 2 *"
  suspend: false
  concurrencyPolicy: Forbid
  jobTemplate:
    spec:
      template:
        spec:
          restartPolicy: Never
          containers:
            - name: app
              image: busybox:1.36
              command: ["sh", "-c", "echo cron tick"]
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata: { name: ${NAMES.pvc}, namespace: ${NS} }
spec:
  accessModes: [ReadWriteOnce]
  storageClassName: standard
  resources: { requests: { storage: 16Mi } }
---
apiVersion: autoscaling/v2
kind: HorizontalPodAutoscaler
metadata: { name: ${NAMES.hpa}, namespace: ${NS} }
spec:
  scaleTargetRef: { apiVersion: apps/v1, kind: Deployment, name: ${NAMES.deployment} }
  minReplicas: 1
  maxReplicas: 3
  metrics:
    - type: Resource
      resource: { name: cpu, target: { type: Utilization, averageUtilization: 80 } }
---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata: { name: ${NAMES.ingress}, namespace: ${NS} }
spec:
  rules:
    - host: ${NAMES.ingress}.example.com
      http:
        paths:
          - path: /
            pathType: Prefix
            backend:
              service: { name: ${NAMES.service}, port: { number: 80 } }
`;

export default async function globalSetup() {
    let available = false;
    let reason = "";
    let previousContext = "";

    try {
        // Remember where the user was so teardown can restore it.
        try {
            previousContext = run("kubectl", [
                "config",
                "current-context",
            ]).trim();
        } catch {
            previousContext = "";
        }

        // Create the dedicated cluster (or reuse one left running by a prior run).
        if (!clusterReady()) {
            if (process.env.NEREIDA_E2E_NO_CREATE === "1") {
                throw new Error(
                    `profile "${PROFILE}" is not running and NEREIDA_E2E_NO_CREATE=1`,
                );
            }
            console.log(
                `\n[realdata] starting minikube profile "${PROFILE}" (this can take a minute)…\n`,
            );
            run("minikube", ["start", "-p", PROFILE, "--driver=docker"], {
                stdio: "inherit",
            });
        }

        // Point the app at the e2e cluster and default its context to our namespace.
        run("kubectl", ["config", "use-context", PROFILE]);
        try {
            run("kubectl", [
                "config",
                "set-context",
                PROFILE,
                `--namespace=${NS}`,
            ]);
        } catch {
            // Non-fatal: tests can still pick the namespace from the toolbar.
        }

        kubectl(
            [
                "wait",
                "--for=condition=Ready",
                "nodes",
                "--all",
                "--timeout=120s",
            ],
            { stdio: "inherit" },
        );

        // Seed everything.
        kubectl(["apply", "-f", "-"], { input: manifest });

        // Web Deployment must be Ready for logs / exec / port-forward / endpoints.
        kubectl(
            [
                "rollout",
                "status",
                `deployment/${NAMES.deployment}`,
                "-n",
                NS,
                "--timeout=120s",
            ],
            { stdio: "inherit" },
        );

        // A second revision so the rollback picker has history to choose from.
        kubectl([
            "set",
            "env",
            `deployment/${NAMES.deployment}`,
            "-n",
            NS,
            "E2E_REVISION=2",
        ]);
        kubectl(
            [
                "rollout",
                "status",
                `deployment/${NAMES.deployment}`,
                "-n",
                NS,
                "--timeout=120s",
            ],
            { stdio: "inherit" },
        );

        // Best-effort: let the Job finish so it lists as Complete.
        try {
            kubectl([
                "wait",
                "--for=condition=complete",
                `job/${NAMES.job}`,
                "-n",
                NS,
                "--timeout=60s",
            ]);
        } catch {
            // Non-fatal: the Jobs tab still lists it while running.
        }

        available = true;
    } catch (err) {
        reason = `minikube/kubectl setup failed: ${err instanceof Error ? err.message : String(err)}`;
    }

    writeFileSync(
        STATE_PATH,
        JSON.stringify(
            {
                available,
                reason,
                profile: PROFILE,
                context: PROFILE,
                previousContext,
                ns: NS,
                names: NAMES,
                logMarker: LOG_MARKER,
                secretValue: SECRET_VALUE,
                webPort: WEB_PORT,
            },
            null,
            2,
        ),
    );

    if (available) {
        console.log(`\n[realdata] seeded namespace ${NS} on "${PROFILE}"\n`);
    } else {
        console.warn(
            `\n[realdata] setup skipped — UI tests will be skipped: ${reason}\n`,
        );
    }
}
