<script>
    import { onMount, onDestroy } from "svelte";
    import { GetPodPorts, StartPortForward } from "../../wailsjs/go/main/App";
    import { createStream } from "./stream.svelte.js";

    // `uid` is the pod row's UID; the backend verifies it before binding the tunnel.
    /** @type {{ context?: string, namespace?: string, pod?: string, uid?: string }} */
    let { context = "", namespace = "", pod = "", uid = "" } = $props();

    /** @type {{ container: string, name: string, port: number, protocol: string }[]} */
    let ports = $state([]);
    let selectedPort = $state("");
    let localPort = $state(0);
    let podPort = $state(0);
    let error = $state("");
    let messages = $state("");
    // Cap on the status-message feed (see the portforward:out handler).
    const MAX_MSG_CHARS = 65536;
    let starting = $state(false);
    /** @type {{ id: string, address: string, localPort: number, podPort: number, url: string } | null} */
    let active = $state(null);
    const stream = createStream();

    function portKey(port) {
        return `${port.container}:${port.port}:${port.protocol}:${port.name || ""}`;
    }

    function portLabel(port) {
        const name = port.name ? `${port.name} ` : "";
        return `${name}${port.container}:${port.port}/${port.protocol}`;
    }

    function choosePort() {
        const found = ports.find((p) => portKey(p) === selectedPort);
        if (!found) return;
        podPort = found.port;
        localPort = found.port;
    }

    function stop() {
        stream.stop();
        active = null;
    }

    async function start() {
        stop();
        messages = "";
        error = "";

        const nextLocal = Number(localPort) || 0;
        const nextPod = Number(podPort) || 0;
        if (nextPod <= 0) {
            error = "Pod port must be set.";
            return;
        }

        starting = true;
        try {
            let info;
            const id = await stream.start(
                async () => {
                    info = await StartPortForward(
                        context,
                        namespace,
                        pod,
                        uid,
                        nextLocal,
                        nextPod,
                    );
                    return info.id;
                },
                {
                    "portforward:out": (chunk) => {
                        // Keep only the bounded tail.
                        messages = (messages + chunk).slice(-MAX_MSG_CHARS);
                    },
                    "portforward:end": () => {
                        stream.ended();
                        active = null;
                    },
                },
            );
            // null means the panel closed while StartPortForward was binding.
            if (id) active = info;
        } catch (e) {
            error = String(e);
        } finally {
            starting = false;
        }
    }

    onMount(async () => {
        try {
            ports = (await GetPodPorts(context, namespace, pod)) ?? [];
            if (ports.length > 0) {
                selectedPort = portKey(ports[0]);
                choosePort();
            }
        } catch (e) {
            error = String(e);
        }
    });

    onDestroy(() => {
        stream.destroy();
        active = null;
    });
</script>

<div class="panel">
    {#if ports.length > 0}
        <label>
            <span>Declared port</span>
            <select bind:value={selectedPort} onchange={choosePort}>
                {#each ports as port (portKey(port))}
                    <option value={portKey(port)}>{portLabel(port)}</option>
                {/each}
            </select>
        </label>
    {/if}

    <div class="ports">
        <label>
            <span>Local port</span>
            <input
                type="number"
                min="0"
                max="65535"
                bind:value={localPort}
                disabled={!!stream.id || starting}
            />
        </label>
        <label>
            <span>Pod port</span>
            <input
                type="number"
                min="1"
                max="65535"
                bind:value={podPort}
                disabled={!!stream.id || starting}
            />
        </label>
    </div>

    {#if error}
        <div class="error">{error}</div>
    {/if}

    {#if active}
        <div class="active">
            <span>Forwarding</span>
            <code
                >{active.address}:{active.localPort} -> pod:{active.podPort}</code
            >
        </div>
    {/if}

    {#if messages}
        <pre>{messages}</pre>
    {/if}

    <div class="actions">
        {#if stream.id}
            <button class="danger" onclick={stop}>Stop</button>
        {:else}
            <button class="primary" onclick={start} disabled={starting}>
                {starting ? "Starting..." : "Start"}
            </button>
        {/if}
    </div>
</div>

<style>
    .panel {
        padding: 16px;
        display: flex;
        flex-direction: column;
        gap: 14px;
        min-width: 360px;
        box-sizing: border-box;
    }
    label {
        display: flex;
        flex-direction: column;
        gap: 6px;
        color: var(--text-soft);
        font-size: 0.78rem;
    }
    .ports {
        display: grid;
        grid-template-columns: repeat(2, minmax(0, 1fr));
        gap: 10px;
    }
    select,
    input {
        width: 100%;
        box-sizing: border-box;
        background: var(--surface);
        border: 1px solid var(--border-2);
        border-radius: 6px;
        padding: 8px 10px;
        color: var(--text);
        font: inherit;
        outline: none;
    }
    select:focus,
    input:focus {
        border-color: var(--text-dim);
    }
    .active {
        display: flex;
        flex-direction: column;
        gap: 4px;
        padding: 10px;
        border: 1px solid #14532d;
        border-radius: 6px;
        background: var(--ok-bg);
        color: #86efac;
        font-size: 0.78rem;
    }
    code {
        color: #dcfce7;
        font-family: var(--font-mono);
        word-break: break-all;
    }
    pre {
        margin: 0;
        max-height: 100px;
        overflow: auto;
        padding: 10px;
        border: 1px solid var(--surface-2);
        border-radius: 6px;
        background: var(--bg);
        color: var(--text-soft);
        font-family: var(--font-mono);
        font-size: 0.72rem;
        white-space: pre-wrap;
    }
    .error {
        padding: 8px 10px;
        background: var(--danger-bg);
        border: 1px solid var(--danger-border);
        border-radius: 6px;
        color: var(--danger);
        font-size: 0.78rem;
        line-height: 1.4;
        word-break: break-word;
    }
    .actions {
        display: flex;
        justify-content: flex-end;
        gap: 8px;
    }
    button {
        padding: 7px 14px;
        border-radius: 6px;
        color: var(--text);
        font: inherit;
        font-size: 0.82rem;
        cursor: pointer;
    }
    button:disabled {
        opacity: 0.55;
        cursor: not-allowed;
    }
    .primary {
        background: var(--accent-stronger);
        border: 1px solid var(--accent-strong);
    }
    .danger {
        background: #7f1d1d;
        border: 1px solid var(--danger-border);
        color: #fecaca;
    }
</style>
