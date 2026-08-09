const calls = [];

if (typeof window !== "undefined") {
    window.__nereidaE2E_CALLS = calls;
}

const pods = [
    {
        name: "web-abc",
        namespace: "prod",
        uid: "pod-uid-1",
        ready: "1/1",
        status: "Running",
        restarts: 0,
        age: "5m",
        podIP: "10.0.0.12",
        nodeName: "worker-1",
        cpuLimitMilli: 500,
        memLimitBytes: 536870912,
        context: "dev",
        cluster: "dev-cluster",
    },
    {
        name: "worker-xyz",
        namespace: "prod",
        uid: "pod-uid-2",
        ready: "1/1",
        status: "Running",
        restarts: 1,
        age: "8m",
        podIP: "10.0.0.13",
        nodeName: "worker-2",
        context: "dev",
        cluster: "dev-cluster",
    },
];

const deployments = [
    {
        name: "api",
        namespace: "prod",
        uid: "dep-uid",
        ready: "2/2",
        upToDate: 2,
        available: 2,
        replicas: 2,
        paused: false,
        age: "1d",
        image: "example/api:v1",
        context: "dev",
        cluster: "dev-cluster",
    },
];

const statefulsets = [
    {
        name: "db",
        namespace: "prod",
        uid: "sts-uid",
        ready: "2/2",
        replicas: 2,
        age: "4h",
        image: "postgres:16",
        context: "dev",
        cluster: "dev-cluster",
    },
];

const daemonsets = [
    {
        name: "agent",
        namespace: "prod",
        uid: "ds-uid",
        desired: 3,
        current: 3,
        ready: 3,
        upToDate: 3,
        available: 3,
        age: "6h",
        image: "fluentd:1.17",
        context: "dev",
        cluster: "dev-cluster",
    },
];

const jobs = [
    {
        name: "backup",
        namespace: "prod",
        uid: "job-uid",
        status: "Failed",
        completions: "0/1",
        duration: "2m",
        age: "5m",
        context: "dev",
        cluster: "dev-cluster",
    },
];

const cronjobs = [
    {
        name: "nightly",
        namespace: "prod",
        uid: "cron-uid",
        schedule: "0 2 * * *",
        suspend: false,
        active: 0,
        lastSchedule: "22h",
        age: "30d",
        context: "dev",
        cluster: "dev-cluster",
    },
];

const pvcs = [
    {
        name: "data",
        namespace: "prod",
        uid: "pvc-uid",
        status: "Bound",
        volume: "pv-1",
        capacity: "10Gi",
        accessModes: "RWO",
        storageClass: "fast",
        age: "10d",
        context: "dev",
        cluster: "dev-cluster",
    },
];

const ingresses = [
    {
        name: "web",
        namespace: "prod",
        uid: "ing-uid",
        class: "nginx",
        hosts: "app.example.com",
        address: "203.0.113.7",
        ports: "80, 443",
        age: "2d",
        context: "dev",
        cluster: "dev-cluster",
    },
];

const hpas = [
    {
        name: "api",
        namespace: "prod",
        uid: "hpa-uid",
        reference: "Deployment/api",
        targets: "cpu: 63%/80%",
        minPods: 2,
        maxPods: 10,
        replicas: 4,
        age: "5d",
        context: "dev",
        cluster: "dev-cluster",
    },
];

const secrets = [
    {
        name: "tls",
        namespace: "prod",
        type: "kubernetes.io/tls",
        keys: 2,
        age: "3h",
        context: "dev",
        cluster: "dev-cluster",
    },
];

const contexts = [
    { name: "dev", cluster: "dev-cluster", namespace: "prod", current: true },
    {
        name: "staging",
        cluster: "staging-cluster",
        namespace: "default",
        current: false,
    },
];

function record(name, args) {
    calls.push({ name, args: Array.from(args) });
}

// Merged list calls return { items, errors }.
const result = (items) => ({ items, errors: [] });

export async function GetContexts() {
    record("GetContexts", arguments);
    return contexts;
}

export async function DisconnectContexts() {
    record("DisconnectContexts", arguments);
}

export async function GetNamespaces() {
    record("GetNamespaces", arguments);
    return result(["default", "prod"]);
}

export async function GetDefaultNamespace() {
    record("GetDefaultNamespace", arguments);
    return "prod";
}

export async function GetPods(_contexts, namespace) {
    record("GetPods", arguments);
    return result(namespace === "prod" ? pods : []);
}

export async function GetDeployments(_contexts, namespace) {
    record("GetDeployments", arguments);
    return result(namespace === "prod" ? deployments : []);
}

export async function GetStatefulSets(_contexts, namespace) {
    record("GetStatefulSets", arguments);
    return result(namespace === "prod" ? statefulsets : []);
}

export async function GetDaemonSets(_contexts, namespace) {
    record("GetDaemonSets", arguments);
    return result(namespace === "prod" ? daemonsets : []);
}

export async function GetJobs(_contexts, namespace) {
    record("GetJobs", arguments);
    return result(namespace === "prod" ? jobs : []);
}

export async function GetCronJobs(_contexts, namespace) {
    record("GetCronJobs", arguments);
    return result(namespace === "prod" ? cronjobs : []);
}

export async function GetPersistentVolumeClaims(_contexts, namespace) {
    record("GetPersistentVolumeClaims", arguments);
    return result(namespace === "prod" ? pvcs : []);
}

export async function GetIngresses(_contexts, namespace) {
    record("GetIngresses", arguments);
    return result(namespace === "prod" ? ingresses : []);
}

export async function GetHorizontalPodAutoscalers(_contexts, namespace) {
    record("GetHorizontalPodAutoscalers", arguments);
    return result(namespace === "prod" ? hpas : []);
}

const services = [
    {
        name: "api",
        namespace: "prod",
        type: "ClusterIP",
        clusterIP: "10.96.0.1",
        externalIP: "",
        ports: "80/TCP",
        age: "2h",
        context: "dev",
        cluster: "dev-cluster",
    },
];

export async function GetServices(_contexts, namespace) {
    record("GetServices", arguments);
    return result(namespace === "prod" ? services : []);
}

const serviceEndpoints = [
    {
        address: "10.0.0.12",
        ready: true,
        hostname: "",
        nodeName: "worker-1",
        target: "Pod/web-abc",
        ports: "http:8080/TCP",
    },
    {
        address: "10.0.0.13",
        ready: false,
        hostname: "",
        nodeName: "worker-2",
        target: "Pod/web-xyz",
        ports: "http:8080/TCP",
    },
];

export async function GetServiceEndpoints() {
    record("GetServiceEndpoints", arguments);
    return serviceEndpoints;
}

const nodes = [
    {
        name: "worker-1",
        uid: "node-uid",
        unschedulable: false,
        status: "Ready",
        roles: "worker",
        version: "v1.29.2",
        internalIP: "10.0.0.5",
        osImage: "Ubuntu 22.04",
        kernelVersion: "5.15.0",
        containerRuntime: "containerd://1.7.0",
        age: "3h",
        context: "dev",
        cluster: "dev-cluster",
    },
];

// Nodes are cluster-scoped: GetNodes takes only the context set, no namespace.
export async function GetNodes() {
    record("GetNodes", arguments);
    return result(nodes);
}

export async function GetNodeYAML(context, name) {
    record("GetNodeYAML", arguments);
    return `apiVersion: v1\nkind: Node\nmetadata:\n  name: ${name}\n`;
}

// Pod metrics are namespaced; node metrics are cluster-scoped (no namespace).
export async function GetPodMetrics(_contexts, namespace) {
    record("GetPodMetrics", arguments);
    // Context/cluster match the pod row so usage joins onto it in the Pods table.
    return result(
        namespace === "prod"
            ? [
                  {
                      name: "web-abc",
                      namespace: "prod",
                      cpuMilli: 120,
                      memBytes: 268435456,
                      context: "dev",
                      cluster: "dev-cluster",
                  },
              ]
            : [],
    );
}

export async function GetNodeMetrics() {
    record("GetNodeMetrics", arguments);
    // Name/context match the node row so utilization joins onto it in the Nodes table.
    return result([
        {
            name: "worker-1",
            cpuMilli: 500,
            memBytes: 1073741824,
            cpuCapacityMilli: 2000,
            memCapacityBytes: 4294967296,
            context: "dev",
            cluster: "dev-cluster",
        },
    ]);
}

export async function GetConfigMaps() {
    record("GetConfigMaps", arguments);
    return result([]);
}

export async function GetSecrets(_contexts, namespace) {
    record("GetSecrets", arguments);
    return result(namespace === "prod" ? secrets : []);
}

export async function GetEventFeed() {
    record("GetEventFeed", arguments);
    return result([]);
}

export async function GetEvents() {
    record("GetEvents", arguments);
    return [
        {
            type: "Warning",
            reason: "BackOff",
            age: "1m",
            count: 2,
            message: "image pull failed",
        },
    ];
}

export async function GetPodYAML(context, namespace, name) {
    record("GetPodYAML", arguments);
    return `apiVersion: v1\nkind: Pod\nmetadata:\n  namespace: ${namespace}\n  name: ${name}\n`;
}

export async function GetDeploymentYAML(context, namespace, name) {
    record("GetDeploymentYAML", arguments);
    return `apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  namespace: ${namespace}\n  name: ${name}\n`;
}

export async function GetStatefulSetYAML(context, namespace, name) {
    record("GetStatefulSetYAML", arguments);
    return `apiVersion: apps/v1\nkind: StatefulSet\nmetadata:\n  namespace: ${namespace}\n  name: ${name}\n`;
}

export async function GetDaemonSetYAML(context, namespace, name) {
    record("GetDaemonSetYAML", arguments);
    return `apiVersion: apps/v1\nkind: DaemonSet\nmetadata:\n  namespace: ${namespace}\n  name: ${name}\n`;
}

export async function GetJobYAML(context, namespace, name) {
    record("GetJobYAML", arguments);
    return `apiVersion: batch/v1\nkind: Job\nmetadata:\n  namespace: ${namespace}\n  name: ${name}\n`;
}

export async function GetCronJobYAML(context, namespace, name) {
    record("GetCronJobYAML", arguments);
    return `apiVersion: batch/v1\nkind: CronJob\nmetadata:\n  namespace: ${namespace}\n  name: ${name}\n`;
}

export async function GetPVCYAML(context, namespace, name) {
    record("GetPVCYAML", arguments);
    return `apiVersion: v1\nkind: PersistentVolumeClaim\nmetadata:\n  namespace: ${namespace}\n  name: ${name}\n`;
}

export async function GetIngressYAML(context, namespace, name) {
    record("GetIngressYAML", arguments);
    return `apiVersion: networking.k8s.io/v1\nkind: Ingress\nmetadata:\n  namespace: ${namespace}\n  name: ${name}\n`;
}

export async function GetHPAYAML(context, namespace, name) {
    record("GetHPAYAML", arguments);
    return `apiVersion: autoscaling/v2\nkind: HorizontalPodAutoscaler\nmetadata:\n  namespace: ${namespace}\n  name: ${name}\n`;
}

export async function GetServiceYAML(context, namespace, name) {
    record("GetServiceYAML", arguments);
    return `apiVersion: v1\nkind: Service\nmetadata:\n  namespace: ${namespace}\n  name: ${name}\n`;
}

export async function GetSecretYAML(context, namespace, name) {
    record("GetSecretYAML", arguments);
    return `apiVersion: v1\nkind: Secret\nmetadata:\n  namespace: ${namespace}\n  name: ${name}\ndata:\n  tls.crt: <redacted>\n`;
}

export async function GetSecretYAMLUnredacted(context, namespace, name) {
    record("GetSecretYAMLUnredacted", arguments);
    return `apiVersion: v1\nkind: Secret\nmetadata:\n  namespace: ${namespace}\n  name: ${name}\nstringData:\n  tls.crt: super-secret-cert\n`;
}

export async function GetConfigMapYAML(context, namespace, name) {
    record("GetConfigMapYAML", arguments);
    return `apiVersion: v1\nkind: ConfigMap\nmetadata:\n  namespace: ${namespace}\n  name: ${name}\n`;
}

export async function GetPodContainers() {
    record("GetPodContainers", arguments);
    return ["app"];
}

export async function GetPodLogContainers() {
    record("GetPodLogContainers", arguments);
    return [
        { name: "app", kind: "container" },
        { name: "migrate", kind: "init" },
    ];
}

export async function GetPodResources() {
    record("GetPodResources", arguments);
    return [
        {
            name: "app",
            cpuRequestMilli: 100,
            cpuLimitMilli: 500,
            memRequestBytes: 134217728,
            memLimitBytes: 536870912,
        },
    ];
}

export async function GetPodPorts() {
    record("GetPodPorts", arguments);
    return [{ container: "app", name: "http", port: 8080, protocol: "TCP" }];
}

export async function StartPodLogs() {
    record("StartPodLogs", arguments);
    return "logs-1";
}

export async function StartAggregatedLogs() {
    record("StartAggregatedLogs", arguments);
    return "agglogs-1";
}

export async function StartExec() {
    record("StartExec", arguments);
    return "exec-1";
}

export async function StartPortForward() {
    record("StartPortForward", arguments);
    return {
        id: "pf-1",
        address: "127.0.0.1",
        localPort: 8080,
        podPort: 8080,
        url: "http://127.0.0.1:8080",
    };
}

export async function StopStream() {
    record("StopStream", arguments);
}

export async function AckSubscribed() {
    record("AckSubscribed", arguments);
}

export async function SendExecInput() {
    record("SendExecInput", arguments);
}

export async function ResizeExec() {
    record("ResizeExec", arguments);
}

export async function RestartDeployment() {
    record("RestartDeployment", arguments);
}

export async function RollbackDeployment() {
    record("RollbackDeployment", arguments);
}

export async function GetDeploymentRevisions() {
    record("GetDeploymentRevisions", arguments);
    return [
        {
            revision: 2,
            image: "example/api:v2",
            podTemplateHash: "6c6cbb57f9",
            age: "1d",
            changeCause: "",
            current: true,
        },
        {
            revision: 1,
            image: "example/api:v1",
            podTemplateHash: "5d7f8c6b5c",
            age: "3d",
            changeCause: "",
            current: false,
        },
    ];
}

export async function GetPodRolloutHistory() {
    record("GetPodRolloutHistory", arguments);
    return {
        workloadKind: "Deployment",
        workloadName: "api",
        revisions: [
            {
                revision: 2,
                image: "example/api:v2",
                podTemplateHash: "6c6cbb57f9",
                age: "1d",
                changeCause: "",
                current: true,
            },
            {
                revision: 1,
                image: "example/api:v1",
                podTemplateHash: "5d7f8c6b5c",
                age: "3d",
                changeCause: "",
                current: false,
            },
        ],
    };
}

export async function ScaleDeployment() {
    record("ScaleDeployment", arguments);
}

export async function RestartStatefulSet() {
    record("RestartStatefulSet", arguments);
}

export async function ScaleStatefulSet() {
    record("ScaleStatefulSet", arguments);
}

export async function DeleteStatefulSet() {
    record("DeleteStatefulSet", arguments);
}

export async function RollbackStatefulSet() {
    record("RollbackStatefulSet", arguments);
}

export async function GetStatefulSetRevisions() {
    record("GetStatefulSetRevisions", arguments);
    return [
        {
            revision: 2,
            image: "postgres:16",
            podTemplateHash: "sts-current",
            age: "4h",
            changeCause: "",
            current: true,
        },
        {
            revision: 1,
            image: "postgres:15",
            podTemplateHash: "sts-previous",
            age: "2d",
            changeCause: "",
            current: false,
        },
    ];
}

export async function RestartDaemonSet() {
    record("RestartDaemonSet", arguments);
}

export async function DeleteDaemonSet() {
    record("DeleteDaemonSet", arguments);
}

export async function RollbackDaemonSet() {
    record("RollbackDaemonSet", arguments);
}

export async function GetDaemonSetRevisions() {
    record("GetDaemonSetRevisions", arguments);
    return [
        {
            revision: 2,
            image: "fluentd:1.17",
            podTemplateHash: "ds-current",
            age: "6h",
            changeCause: "",
            current: true,
        },
        {
            revision: 1,
            image: "fluentd:1.16",
            podTemplateHash: "ds-previous",
            age: "3d",
            changeCause: "",
            current: false,
        },
    ];
}

export async function DeletePod() {
    record("DeletePod", arguments);
}

export async function DeleteDeployment() {
    record("DeleteDeployment", arguments);
}

export async function DeleteJob() {
    record("DeleteJob", arguments);
}

export async function SetJobSuspended() {
    record("SetJobSuspended", arguments);
}

export async function DeleteCronJob() {
    record("DeleteCronJob", arguments);
}

export async function DeleteService() {
    record("DeleteService", arguments);
}

export async function DeleteConfigMap() {
    record("DeleteConfigMap", arguments);
}

export async function DeleteSecret() {
    record("DeleteSecret", arguments);
}

export async function DeletePersistentVolumeClaim() {
    record("DeletePersistentVolumeClaim", arguments);
}

export async function DeleteIngress() {
    record("DeleteIngress", arguments);
}

export async function DeleteHorizontalPodAutoscaler() {
    record("DeleteHorizontalPodAutoscaler", arguments);
}

export async function SetDeploymentPaused() {
    record("SetDeploymentPaused", arguments);
}

export async function SetCronJobSuspended() {
    record("SetCronJobSuspended", arguments);
}

export async function TriggerCronJob() {
    record("TriggerCronJob", arguments);
    return "nightly-manual-abcde";
}

export async function SetNodeUnschedulable() {
    record("SetNodeUnschedulable", arguments);
}

export async function DrainNode() {
    record("DrainNode", arguments);
    return { evicted: 1, skipped: 0, failures: [] };
}

export async function ApplyResourceYAML() {
    record("ApplyResourceYAML", arguments);
}

export async function CreateResourceYAML() {
    record("CreateResourceYAML", arguments);
    return "example";
}

export async function SaveLogs() {
    record("SaveLogs", arguments);
    return "/tmp/logs.txt";
}

// Assistant: API engine without a key by default.

const assistantStatus = {
    engine: "api",
    apiKeyConfigured: false,
    claudeCodeAvailable: true,
    codexAvailable: true,
    openAIConfigured: false,
    openAIBaseURL: "",
    openAIModel: "gpt-5",
};

export async function GetAssistantStatus() {
    record("GetAssistantStatus", arguments);
    return { ...assistantStatus };
}

export async function SetAssistantEngine(engine) {
    record("SetAssistantEngine", arguments);
    assistantStatus.engine = engine;
}

export async function SetAssistantAPIKey() {
    record("SetAssistantAPIKey", arguments);
    assistantStatus.apiKeyConfigured = true;
}

export async function SetAssistantOpenAIConfig(baseURL, model, key) {
    record("SetAssistantOpenAIConfig", arguments);
    assistantStatus.openAIBaseURL = baseURL;
    assistantStatus.openAIModel = model || "gpt-5";
    assistantStatus.openAIConfigured = Boolean(baseURL || key);
}

export async function AssistantReset() {
    record("AssistantReset", arguments);
}

export async function AssistantSend() {
    record("AssistantSend", arguments);
    return "assistant-1";
}

export async function AssistantShutdown() {
    record("AssistantShutdown", arguments);
}

// Native Keycloak login isn't part of the real-data e2e flow (it needs a
// live Keycloak+AWS setup); these stubs only exist to satisfy the
// generated-binding parity check.

export async function AWSKeycloakLogin() {
    record("AWSKeycloakLogin", arguments);
    return { loginId: "aws-keycloak-1", roles: [] };
}

export async function AWSKeycloakChooseRole() {
    record("AWSKeycloakChooseRole", arguments);
    return {};
}

export async function AWSKeycloakSavedPassword() {
    record("AWSKeycloakSavedPassword", arguments);
    return "";
}

export async function AWSKeycloakForgetPassword() {
    record("AWSKeycloakForgetPassword", arguments);
}

export async function AWSDiscoverClustersForKeycloak() {
    record("AWSDiscoverClustersForKeycloak", arguments);
    return { clusters: [], errors: [] };
}

export async function AWSConnectKeycloakClusters() {
    record("AWSConnectKeycloakClusters", arguments);
    return { contexts: [], errors: [] };
}

export async function AWSDisconnectKeycloak() {
    record("AWSDisconnectKeycloak", arguments);
}

export async function AWSListProfiles() {
    record("AWSListProfiles", arguments);
    return [];
}
