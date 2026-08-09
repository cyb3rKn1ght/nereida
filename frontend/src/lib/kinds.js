// The single source of truth for per-kind detail/edit/create metadata: the
// human label, the YAML getter binding, and (for creatable kinds) the create
// dialog's seed manifest. The detail-title, YAML-tab, and "+ Add" surfaces all
// derive their lookup maps from the one `kinds` catalog below, so adding an
// editable resource is a single entry here instead of synchronized edits across
// a labels map, a fetch map, and a create-configs map.
//
// This is the detail/edit/create registry; resources.js is the parallel
// registry for the table views (rows, columns, search filtering). They stay
// separate because they are keyed differently — table views by plural id
// ("pods"), detail kinds by the singular backend kind ("pod") the Go core
// speaks — and cover different sets: Events have a table but no editable
// manifest, Nodes have a YAML view but no create affordance.
import {
    GetPodYAML,
    GetDeploymentYAML,
    GetStatefulSetYAML,
    GetDaemonSetYAML,
    GetJobYAML,
    GetCronJobYAML,
    GetPVCYAML,
    GetIngressYAML,
    GetHPAYAML,
    GetConfigMapYAML,
    GetServiceYAML,
    GetSecretYAML,
    GetNodeYAML,
} from "../../wailsjs/go/main/App";

/**
 * @typedef {"pod"|"deployment"|"statefulset"|"daemonset"|"job"|"cronjob"|"pvc"|"ingress"|"hpa"|"service"|"configmap"|"secret"|"node"} DetailKind
 */

/**
 * One editable resource kind.
 * @typedef {object} KindEntry
 * @property {DetailKind} kind The singular backend kind the Go core speaks.
 * @property {string} label Human label for the detail/create modal titles.
 * @property {(context: string, namespace: string, name: string) => Promise<string>} fetchYaml
 *   Serves the kind's live manifest (redacted, for Secrets). Uniform three-arg
 *   shape; cluster-scoped kinds ignore the namespace argument.
 * @property {string} [view] Table-view id (e.g. "pods") this kind is created
 *   from. Present only for kinds with a create affordance.
 * @property {string} [skeleton] Seed manifest the "+ Add" dialog opens with.
 *   Present iff `view` is.
 */

/** @type {KindEntry[]} */
export const kinds = [
    {
        kind: "pod",
        label: "Pod",
        fetchYaml: GetPodYAML,
        view: "pods",
        skeleton: `apiVersion: v1
kind: Pod
metadata:
  name: example
spec:
  containers:
    - name: app
      image: nginx:1.27
`,
    },
    {
        kind: "deployment",
        label: "Deployment",
        fetchYaml: GetDeploymentYAML,
        view: "deployments",
        skeleton: `apiVersion: apps/v1
kind: Deployment
metadata:
  name: example
spec:
  replicas: 1
  selector:
    matchLabels:
      app: example
  template:
    metadata:
      labels:
        app: example
    spec:
      containers:
        - name: app
          image: nginx:1.27
`,
    },
    {
        kind: "statefulset",
        label: "StatefulSet",
        fetchYaml: GetStatefulSetYAML,
        view: "statefulsets",
        skeleton: `apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: example
spec:
  replicas: 1
  serviceName: example
  selector:
    matchLabels:
      app: example
  template:
    metadata:
      labels:
        app: example
    spec:
      containers:
        - name: app
          image: nginx:1.27
`,
    },
    {
        kind: "daemonset",
        label: "DaemonSet",
        fetchYaml: GetDaemonSetYAML,
        view: "daemonsets",
        skeleton: `apiVersion: apps/v1
kind: DaemonSet
metadata:
  name: example
spec:
  selector:
    matchLabels:
      app: example
  template:
    metadata:
      labels:
        app: example
    spec:
      containers:
        - name: app
          image: nginx:1.27
`,
    },
    {
        kind: "job",
        label: "Job",
        fetchYaml: GetJobYAML,
        view: "jobs",
        skeleton: `apiVersion: batch/v1
kind: Job
metadata:
  name: example
spec:
  template:
    spec:
      restartPolicy: Never
      containers:
        - name: job
          image: busybox:1.36
          command: ["sh", "-c", "echo done"]
`,
    },
    {
        kind: "cronjob",
        label: "CronJob",
        fetchYaml: GetCronJobYAML,
        view: "cronjobs",
        skeleton: `apiVersion: batch/v1
kind: CronJob
metadata:
  name: example
spec:
  schedule: "0 2 * * *"
  jobTemplate:
    spec:
      template:
        spec:
          restartPolicy: Never
          containers:
            - name: job
              image: busybox:1.36
              command: ["sh", "-c", "echo done"]
`,
    },
    {
        kind: "pvc",
        label: "PersistentVolumeClaim",
        fetchYaml: GetPVCYAML,
        view: "pvcs",
        skeleton: `apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: example
spec:
  accessModes:
    - ReadWriteOnce
  resources:
    requests:
      storage: 1Gi
`,
    },
    {
        kind: "ingress",
        label: "Ingress",
        fetchYaml: GetIngressYAML,
        view: "ingresses",
        skeleton: `apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: example
spec:
  rules:
    - host: example.com
      http:
        paths:
          - path: /
            pathType: Prefix
            backend:
              service:
                name: example
                port:
                  number: 80
`,
    },
    {
        kind: "hpa",
        label: "HorizontalPodAutoscaler",
        fetchYaml: GetHPAYAML,
        view: "hpas",
        skeleton: `apiVersion: autoscaling/v2
kind: HorizontalPodAutoscaler
metadata:
  name: example
spec:
  scaleTargetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: example
  minReplicas: 1
  maxReplicas: 5
  metrics:
    - type: Resource
      resource:
        name: cpu
        target:
          type: Utilization
          averageUtilization: 80
`,
    },
    {
        kind: "service",
        label: "Service",
        fetchYaml: GetServiceYAML,
        view: "services",
        skeleton: `apiVersion: v1
kind: Service
metadata:
  name: example
spec:
  selector:
    app: example
  ports:
    - port: 80
      targetPort: 8080
`,
    },
    {
        kind: "configmap",
        label: "ConfigMap",
        fetchYaml: GetConfigMapYAML,
        view: "configmaps",
        skeleton: `apiVersion: v1
kind: ConfigMap
metadata:
  name: example
data:
  key: value
`,
    },
    {
        kind: "secret",
        label: "Secret",
        fetchYaml: GetSecretYAML,
        view: "secrets",
        skeleton: `apiVersion: v1
kind: Secret
metadata:
  name: example
type: Opaque
stringData:
  key: value
`,
    },
    {
        kind: "node",
        label: "Node",
        // Nodes are cluster-scoped: the namespace argument is ignored. Keeping
        // the uniform signature lets callers dispatch without a per-kind branch.
        fetchYaml: (context, _namespace, name) => GetNodeYAML(context, name),
    },
];

/**
 * Human label per detail kind, for modal titles.
 * @type {Record<DetailKind, string>}
 */
export const detailLabels = Object.fromEntries(
    kinds.map((k) => [k.kind, k.label]),
);

/**
 * YAML getter per detail kind, keyed by the singular backend kind. `kind in
 * yamlFetch` doubles as the "is this kind editable?" check.
 * @type {Record<DetailKind, (context: string, namespace: string, name: string) => Promise<string>>}
 */
export const yamlFetch = Object.fromEntries(
    kinds.map((k) => [k.kind, k.fetchYaml]),
);

/**
 * "+ Add" dialog config keyed by table-view id. Views without a create
 * affordance (events, nodes) are absent, so the map is partial and callers
 * guard on a missing entry.
 * @type {Partial<Record<string, { kind: DetailKind, skeleton: string }>>}
 */
export const createConfigs = Object.fromEntries(
    kinds
        .filter((k) => k.skeleton)
        .map((k) => [k.view, { kind: k.kind, skeleton: k.skeleton }]),
);
