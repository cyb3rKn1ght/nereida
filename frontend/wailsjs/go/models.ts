export namespace awslogin {
	
	export class AWSProfile {
	    name: string;
	
	    static createFrom(source: any = {}) {
	        return new AWSProfile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	    }
	}
	export class ClusterInfo {
	    accountId: string;
	    region: string;
	    name: string;
	    arn: string;
	    status: string;
	
	    static createFrom(source: any = {}) {
	        return new ClusterInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.accountId = source["accountId"];
	        this.region = source["region"];
	        this.name = source["name"];
	        this.arn = source["arn"];
	        this.status = source["status"];
	    }
	}
	export class RegionError {
	    region: string;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new RegionError(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.region = source["region"];
	        this.error = source["error"];
	    }
	}
	export class SAMLRole {
	    roleArn: string;
	    principalArn: string;
	
	    static createFrom(source: any = {}) {
	        return new SAMLRole(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.roleArn = source["roleArn"];
	        this.principalArn = source["principalArn"];
	    }
	}

}

export namespace core {
	
	export class ConfigMapInfo {
	    name: string;
	    namespace: string;
	    keys: number;
	    age: string;
	    context: string;
	    cluster: string;
	
	    static createFrom(source: any = {}) {
	        return new ConfigMapInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.namespace = source["namespace"];
	        this.keys = source["keys"];
	        this.age = source["age"];
	        this.context = source["context"];
	        this.cluster = source["cluster"];
	    }
	}
	export class ContextError {
	    context: string;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new ContextError(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.context = source["context"];
	        this.error = source["error"];
	    }
	}
	export class ConfigMapsResult {
	    items: ConfigMapInfo[];
	    errors: ContextError[];
	
	    static createFrom(source: any = {}) {
	        return new ConfigMapsResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], ConfigMapInfo);
	        this.errors = this.convertValues(source["errors"], ContextError);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ContainerResources {
	    name: string;
	    cpuRequestMilli: number;
	    cpuLimitMilli: number;
	    memRequestBytes: number;
	    memLimitBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new ContainerResources(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.cpuRequestMilli = source["cpuRequestMilli"];
	        this.cpuLimitMilli = source["cpuLimitMilli"];
	        this.memRequestBytes = source["memRequestBytes"];
	        this.memLimitBytes = source["memLimitBytes"];
	    }
	}
	
	export class ContextInfo {
	    name: string;
	    cluster: string;
	    namespace: string;
	    current: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ContextInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.cluster = source["cluster"];
	        this.namespace = source["namespace"];
	        this.current = source["current"];
	    }
	}
	export class CronJobInfo {
	    name: string;
	    namespace: string;
	    uid: string;
	    schedule: string;
	    suspend: boolean;
	    active: number;
	    lastSchedule: string;
	    age: string;
	    context: string;
	    cluster: string;
	
	    static createFrom(source: any = {}) {
	        return new CronJobInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.namespace = source["namespace"];
	        this.uid = source["uid"];
	        this.schedule = source["schedule"];
	        this.suspend = source["suspend"];
	        this.active = source["active"];
	        this.lastSchedule = source["lastSchedule"];
	        this.age = source["age"];
	        this.context = source["context"];
	        this.cluster = source["cluster"];
	    }
	}
	export class CronJobsResult {
	    items: CronJobInfo[];
	    errors: ContextError[];
	
	    static createFrom(source: any = {}) {
	        return new CronJobsResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], CronJobInfo);
	        this.errors = this.convertValues(source["errors"], ContextError);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DaemonSetInfo {
	    name: string;
	    namespace: string;
	    uid: string;
	    desired: number;
	    current: number;
	    ready: number;
	    upToDate: number;
	    available: number;
	    age: string;
	    image: string;
	    context: string;
	    cluster: string;
	
	    static createFrom(source: any = {}) {
	        return new DaemonSetInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.namespace = source["namespace"];
	        this.uid = source["uid"];
	        this.desired = source["desired"];
	        this.current = source["current"];
	        this.ready = source["ready"];
	        this.upToDate = source["upToDate"];
	        this.available = source["available"];
	        this.age = source["age"];
	        this.image = source["image"];
	        this.context = source["context"];
	        this.cluster = source["cluster"];
	    }
	}
	export class DaemonSetsResult {
	    items: DaemonSetInfo[];
	    errors: ContextError[];
	
	    static createFrom(source: any = {}) {
	        return new DaemonSetsResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], DaemonSetInfo);
	        this.errors = this.convertValues(source["errors"], ContextError);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DeploymentInfo {
	    name: string;
	    namespace: string;
	    uid: string;
	    ready: string;
	    upToDate: number;
	    available: number;
	    replicas: number;
	    paused: boolean;
	    age: string;
	    image: string;
	    context: string;
	    cluster: string;
	
	    static createFrom(source: any = {}) {
	        return new DeploymentInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.namespace = source["namespace"];
	        this.uid = source["uid"];
	        this.ready = source["ready"];
	        this.upToDate = source["upToDate"];
	        this.available = source["available"];
	        this.replicas = source["replicas"];
	        this.paused = source["paused"];
	        this.age = source["age"];
	        this.image = source["image"];
	        this.context = source["context"];
	        this.cluster = source["cluster"];
	    }
	}
	export class DeploymentsResult {
	    items: DeploymentInfo[];
	    errors: ContextError[];
	
	    static createFrom(source: any = {}) {
	        return new DeploymentsResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], DeploymentInfo);
	        this.errors = this.convertValues(source["errors"], ContextError);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DrainResult {
	    evicted: number;
	    skipped: number;
	    failures: string[];
	
	    static createFrom(source: any = {}) {
	        return new DrainResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.evicted = source["evicted"];
	        this.skipped = source["skipped"];
	        this.failures = source["failures"];
	    }
	}
	export class EndpointInfo {
	    address: string;
	    ready: boolean;
	    hostname: string;
	    nodeName: string;
	    target: string;
	    ports: string;
	
	    static createFrom(source: any = {}) {
	        return new EndpointInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.address = source["address"];
	        this.ready = source["ready"];
	        this.hostname = source["hostname"];
	        this.nodeName = source["nodeName"];
	        this.target = source["target"];
	        this.ports = source["ports"];
	    }
	}
	export class EventInfo {
	    type: string;
	    reason: string;
	    age: string;
	    count: number;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new EventInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.reason = source["reason"];
	        this.age = source["age"];
	        this.count = source["count"];
	        this.message = source["message"];
	    }
	}
	export class EventListInfo {
	    namespace: string;
	    type: string;
	    reason: string;
	    object: string;
	    age: string;
	    count: number;
	    message: string;
	    context: string;
	    cluster: string;
	
	    static createFrom(source: any = {}) {
	        return new EventListInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.namespace = source["namespace"];
	        this.type = source["type"];
	        this.reason = source["reason"];
	        this.object = source["object"];
	        this.age = source["age"];
	        this.count = source["count"];
	        this.message = source["message"];
	        this.context = source["context"];
	        this.cluster = source["cluster"];
	    }
	}
	export class EventsResult {
	    items: EventListInfo[];
	    errors: ContextError[];
	
	    static createFrom(source: any = {}) {
	        return new EventsResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], EventListInfo);
	        this.errors = this.convertValues(source["errors"], ContextError);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class HPAInfo {
	    name: string;
	    namespace: string;
	    uid: string;
	    reference: string;
	    targets: string;
	    minPods: number;
	    maxPods: number;
	    replicas: number;
	    age: string;
	    context: string;
	    cluster: string;
	
	    static createFrom(source: any = {}) {
	        return new HPAInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.namespace = source["namespace"];
	        this.uid = source["uid"];
	        this.reference = source["reference"];
	        this.targets = source["targets"];
	        this.minPods = source["minPods"];
	        this.maxPods = source["maxPods"];
	        this.replicas = source["replicas"];
	        this.age = source["age"];
	        this.context = source["context"];
	        this.cluster = source["cluster"];
	    }
	}
	export class HPAsResult {
	    items: HPAInfo[];
	    errors: ContextError[];
	
	    static createFrom(source: any = {}) {
	        return new HPAsResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], HPAInfo);
	        this.errors = this.convertValues(source["errors"], ContextError);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class IngressInfo {
	    name: string;
	    namespace: string;
	    uid: string;
	    class: string;
	    hosts: string;
	    address: string;
	    ports: string;
	    age: string;
	    context: string;
	    cluster: string;
	
	    static createFrom(source: any = {}) {
	        return new IngressInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.namespace = source["namespace"];
	        this.uid = source["uid"];
	        this.class = source["class"];
	        this.hosts = source["hosts"];
	        this.address = source["address"];
	        this.ports = source["ports"];
	        this.age = source["age"];
	        this.context = source["context"];
	        this.cluster = source["cluster"];
	    }
	}
	export class IngressesResult {
	    items: IngressInfo[];
	    errors: ContextError[];
	
	    static createFrom(source: any = {}) {
	        return new IngressesResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], IngressInfo);
	        this.errors = this.convertValues(source["errors"], ContextError);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class JobInfo {
	    name: string;
	    namespace: string;
	    uid: string;
	    status: string;
	    completions: string;
	    duration: string;
	    age: string;
	    suspend: boolean;
	    context: string;
	    cluster: string;
	
	    static createFrom(source: any = {}) {
	        return new JobInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.namespace = source["namespace"];
	        this.uid = source["uid"];
	        this.status = source["status"];
	        this.completions = source["completions"];
	        this.duration = source["duration"];
	        this.age = source["age"];
	        this.suspend = source["suspend"];
	        this.context = source["context"];
	        this.cluster = source["cluster"];
	    }
	}
	export class JobsResult {
	    items: JobInfo[];
	    errors: ContextError[];
	
	    static createFrom(source: any = {}) {
	        return new JobsResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], JobInfo);
	        this.errors = this.convertValues(source["errors"], ContextError);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class NamespacesResult {
	    items: string[];
	    errors: ContextError[];
	
	    static createFrom(source: any = {}) {
	        return new NamespacesResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = source["items"];
	        this.errors = this.convertValues(source["errors"], ContextError);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class NodeInfo {
	    name: string;
	    uid: string;
	    unschedulable: boolean;
	    status: string;
	    pressure: string;
	    roles: string;
	    age: string;
	    version: string;
	    internalIP: string;
	    osImage: string;
	    kernelVersion: string;
	    containerRuntime: string;
	    context: string;
	    cluster: string;
	
	    static createFrom(source: any = {}) {
	        return new NodeInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.uid = source["uid"];
	        this.unschedulable = source["unschedulable"];
	        this.status = source["status"];
	        this.pressure = source["pressure"];
	        this.roles = source["roles"];
	        this.age = source["age"];
	        this.version = source["version"];
	        this.internalIP = source["internalIP"];
	        this.osImage = source["osImage"];
	        this.kernelVersion = source["kernelVersion"];
	        this.containerRuntime = source["containerRuntime"];
	        this.context = source["context"];
	        this.cluster = source["cluster"];
	    }
	}
	export class NodeMetric {
	    name: string;
	    cpuMilli: number;
	    memBytes: number;
	    cpuCapacityMilli: number;
	    memCapacityBytes: number;
	    context: string;
	    cluster: string;
	
	    static createFrom(source: any = {}) {
	        return new NodeMetric(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.cpuMilli = source["cpuMilli"];
	        this.memBytes = source["memBytes"];
	        this.cpuCapacityMilli = source["cpuCapacityMilli"];
	        this.memCapacityBytes = source["memCapacityBytes"];
	        this.context = source["context"];
	        this.cluster = source["cluster"];
	    }
	}
	export class NodeMetricsResult {
	    items: NodeMetric[];
	    errors: ContextError[];
	
	    static createFrom(source: any = {}) {
	        return new NodeMetricsResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], NodeMetric);
	        this.errors = this.convertValues(source["errors"], ContextError);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class NodesResult {
	    items: NodeInfo[];
	    errors: ContextError[];
	
	    static createFrom(source: any = {}) {
	        return new NodesResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], NodeInfo);
	        this.errors = this.convertValues(source["errors"], ContextError);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PVCInfo {
	    name: string;
	    namespace: string;
	    uid: string;
	    status: string;
	    volume: string;
	    capacity: string;
	    accessModes: string;
	    storageClass: string;
	    age: string;
	    context: string;
	    cluster: string;
	
	    static createFrom(source: any = {}) {
	        return new PVCInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.namespace = source["namespace"];
	        this.uid = source["uid"];
	        this.status = source["status"];
	        this.volume = source["volume"];
	        this.capacity = source["capacity"];
	        this.accessModes = source["accessModes"];
	        this.storageClass = source["storageClass"];
	        this.age = source["age"];
	        this.context = source["context"];
	        this.cluster = source["cluster"];
	    }
	}
	export class PVCsResult {
	    items: PVCInfo[];
	    errors: ContextError[];
	
	    static createFrom(source: any = {}) {
	        return new PVCsResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], PVCInfo);
	        this.errors = this.convertValues(source["errors"], ContextError);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PodInfo {
	    name: string;
	    namespace: string;
	    uid: string;
	    status: string;
	    ready: string;
	    restarts: number;
	    lastState: string;
	    lastStateAgeSeconds: number;
	    age: string;
	    nodeName: string;
	    podIP: string;
	    cpuLimitMilli: number;
	    memLimitBytes: number;
	    context: string;
	    cluster: string;
	
	    static createFrom(source: any = {}) {
	        return new PodInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.namespace = source["namespace"];
	        this.uid = source["uid"];
	        this.status = source["status"];
	        this.ready = source["ready"];
	        this.restarts = source["restarts"];
	        this.lastState = source["lastState"];
	        this.lastStateAgeSeconds = source["lastStateAgeSeconds"];
	        this.age = source["age"];
	        this.nodeName = source["nodeName"];
	        this.podIP = source["podIP"];
	        this.cpuLimitMilli = source["cpuLimitMilli"];
	        this.memLimitBytes = source["memLimitBytes"];
	        this.context = source["context"];
	        this.cluster = source["cluster"];
	    }
	}
	export class PodLogContainer {
	    name: string;
	    kind: string;
	
	    static createFrom(source: any = {}) {
	        return new PodLogContainer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.kind = source["kind"];
	    }
	}
	export class PodMetric {
	    name: string;
	    namespace: string;
	    cpuMilli: number;
	    memBytes: number;
	    context: string;
	    cluster: string;
	
	    static createFrom(source: any = {}) {
	        return new PodMetric(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.namespace = source["namespace"];
	        this.cpuMilli = source["cpuMilli"];
	        this.memBytes = source["memBytes"];
	        this.context = source["context"];
	        this.cluster = source["cluster"];
	    }
	}
	export class PodMetricsResult {
	    items: PodMetric[];
	    errors: ContextError[];
	
	    static createFrom(source: any = {}) {
	        return new PodMetricsResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], PodMetric);
	        this.errors = this.convertValues(source["errors"], ContextError);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PodPortInfo {
	    container: string;
	    name: string;
	    port: number;
	    protocol: string;
	
	    static createFrom(source: any = {}) {
	        return new PodPortInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.container = source["container"];
	        this.name = source["name"];
	        this.port = source["port"];
	        this.protocol = source["protocol"];
	    }
	}
	export class RevisionInfo {
	    revision: number;
	    image: string;
	    podTemplateHash: string;
	    age: string;
	    changeCause: string;
	    current: boolean;
	
	    static createFrom(source: any = {}) {
	        return new RevisionInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.image = source["image"];
	        this.podTemplateHash = source["podTemplateHash"];
	        this.age = source["age"];
	        this.changeCause = source["changeCause"];
	        this.current = source["current"];
	    }
	}
	export class PodRollout {
	    workloadKind: string;
	    workloadName: string;
	    revisions: RevisionInfo[];
	
	    static createFrom(source: any = {}) {
	        return new PodRollout(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.workloadKind = source["workloadKind"];
	        this.workloadName = source["workloadName"];
	        this.revisions = this.convertValues(source["revisions"], RevisionInfo);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PodsResult {
	    items: PodInfo[];
	    errors: ContextError[];
	
	    static createFrom(source: any = {}) {
	        return new PodsResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], PodInfo);
	        this.errors = this.convertValues(source["errors"], ContextError);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class SecretInfo {
	    name: string;
	    namespace: string;
	    age: string;
	    context: string;
	    cluster: string;
	
	    static createFrom(source: any = {}) {
	        return new SecretInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.namespace = source["namespace"];
	        this.age = source["age"];
	        this.context = source["context"];
	        this.cluster = source["cluster"];
	    }
	}
	export class SecretsResult {
	    items: SecretInfo[];
	    errors: ContextError[];
	
	    static createFrom(source: any = {}) {
	        return new SecretsResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], SecretInfo);
	        this.errors = this.convertValues(source["errors"], ContextError);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ServiceInfo {
	    name: string;
	    namespace: string;
	    type: string;
	    clusterIP: string;
	    externalIP: string;
	    ports: string;
	    age: string;
	    context: string;
	    cluster: string;
	
	    static createFrom(source: any = {}) {
	        return new ServiceInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.namespace = source["namespace"];
	        this.type = source["type"];
	        this.clusterIP = source["clusterIP"];
	        this.externalIP = source["externalIP"];
	        this.ports = source["ports"];
	        this.age = source["age"];
	        this.context = source["context"];
	        this.cluster = source["cluster"];
	    }
	}
	export class ServicesResult {
	    items: ServiceInfo[];
	    errors: ContextError[];
	
	    static createFrom(source: any = {}) {
	        return new ServicesResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], ServiceInfo);
	        this.errors = this.convertValues(source["errors"], ContextError);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class StatefulSetInfo {
	    name: string;
	    namespace: string;
	    uid: string;
	    ready: string;
	    replicas: number;
	    age: string;
	    image: string;
	    context: string;
	    cluster: string;
	
	    static createFrom(source: any = {}) {
	        return new StatefulSetInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.namespace = source["namespace"];
	        this.uid = source["uid"];
	        this.ready = source["ready"];
	        this.replicas = source["replicas"];
	        this.age = source["age"];
	        this.image = source["image"];
	        this.context = source["context"];
	        this.cluster = source["cluster"];
	    }
	}
	export class StatefulSetsResult {
	    items: StatefulSetInfo[];
	    errors: ContextError[];
	
	    static createFrom(source: any = {}) {
	        return new StatefulSetsResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], StatefulSetInfo);
	        this.errors = this.convertValues(source["errors"], ContextError);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace main {
	
	export class AWSConnectClustersResult {
	    contexts: core.ContextInfo[];
	    errors: core.ContextError[];
	
	    static createFrom(source: any = {}) {
	        return new AWSConnectClustersResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.contexts = this.convertValues(source["contexts"], core.ContextInfo);
	        this.errors = this.convertValues(source["errors"], core.ContextError);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class AWSDiscoverClustersResult {
	    clusters: awslogin.ClusterInfo[];
	    errors: awslogin.RegionError[];
	
	    static createFrom(source: any = {}) {
	        return new AWSDiscoverClustersResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.clusters = this.convertValues(source["clusters"], awslogin.ClusterInfo);
	        this.errors = this.convertValues(source["errors"], awslogin.RegionError);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class AWSKeycloakChooseRoleResult {
	    writeError?: string;
	
	    static createFrom(source: any = {}) {
	        return new AWSKeycloakChooseRoleResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.writeError = source["writeError"];
	    }
	}
	export class AWSKeycloakLoginResult {
	    loginId: string;
	    roles: awslogin.SAMLRole[];
	    savePasswordError?: string;
	
	    static createFrom(source: any = {}) {
	        return new AWSKeycloakLoginResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.loginId = source["loginId"];
	        this.roles = this.convertValues(source["roles"], awslogin.SAMLRole);
	        this.savePasswordError = source["savePasswordError"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class AWSProfileClusterRef {
	    region: string;
	    name: string;
	
	    static createFrom(source: any = {}) {
	        return new AWSProfileClusterRef(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.region = source["region"];
	        this.name = source["name"];
	    }
	}
	export class AssistantStatus {
	    engine: string;
	    apiKeyConfigured: boolean;
	    claudeCodeAvailable: boolean;
	    codexAvailable: boolean;
	    openAIConfigured: boolean;
	    openAIBaseURL: string;
	    openAIModel: string;
	
	    static createFrom(source: any = {}) {
	        return new AssistantStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.engine = source["engine"];
	        this.apiKeyConfigured = source["apiKeyConfigured"];
	        this.claudeCodeAvailable = source["claudeCodeAvailable"];
	        this.codexAvailable = source["codexAvailable"];
	        this.openAIConfigured = source["openAIConfigured"];
	        this.openAIBaseURL = source["openAIBaseURL"];
	        this.openAIModel = source["openAIModel"];
	    }
	}
	export class PortForwardSessionInfo {
	    id: string;
	    address: string;
	    localPort: number;
	    podPort: number;
	    url: string;
	
	    static createFrom(source: any = {}) {
	        return new PortForwardSessionInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.address = source["address"];
	        this.localPort = source["localPort"];
	        this.podPort = source["podPort"];
	        this.url = source["url"];
	    }
	}

}

