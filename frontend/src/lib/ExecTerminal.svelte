<script>
    import { onMount, onDestroy } from "svelte";
    import {
        GetPodContainers,
        StartExec,
        SendExecInput,
        ResizeExec,
    } from "../../wailsjs/go/main/App";
    import { createStream } from "./stream.svelte.js";
    import { Terminal } from "@xterm/xterm";
    import { FitAddon } from "@xterm/addon-fit";
    import "@xterm/xterm/css/xterm.css";

    // `uid` is the pod row's UID; the backend verifies it before opening the shell.
    /** @type {{ context?: string, namespace?: string, pod?: string, uid?: string }} */
    let { context = "", namespace = "", pod = "", uid = "" } = $props();

    /** @type {HTMLElement} */
    let termEl = $state();
    /** @type {import("@xterm/xterm").Terminal} */
    let term;
    /** @type {FitAddon} */
    let fit;
    const stream = createStream();
    let error = $state("");
    /** @type {string[]} */
    let containers = [];
    let container = $state("");
    let connected = $state(false);

    function sendResize() {
        if (term && stream.id) ResizeExec(stream.id, term.cols, term.rows);
    }

    function onResize() {
        if (fit) {
            try {
                fit.fit();
            } catch {
                /* element not laid out yet */
            }
        }
        sendResize();
    }

    async function startSession() {
        try {
            const id = await stream.start(
                async () => {
                    containers = await GetPodContainers(
                        context,
                        namespace,
                        pod,
                    );
                    container = containers[0] ?? "";
                    return await StartExec(
                        context,
                        namespace,
                        pod,
                        uid,
                        container,
                    );
                },
                {
                    "exec:out": (data) => term.write(data),
                    "exec:end": () => {
                        connected = false;
                        term.write("\r\n\x1b[90m[session closed]\x1b[0m\r\n");
                    },
                },
            );
            if (!id) return; // superseded or unmounted before the shell opened
            connected = true;
            term.write(
                "\x1b[90mconnected to \x1b[0m\x1b[38;5;111m" +
                    container +
                    "\x1b[0m\x1b[90m — " +
                    namespace +
                    "/" +
                    pod +
                    "\x1b[0m\r\n\r\n",
            );
            sendResize();
        } catch (e) {
            error = String(e);
        }
    }

    onMount(async () => {
        term = new Terminal({
            fontFamily: '"JetBrains Mono", monospace',
            fontSize: 13,
            lineHeight: 1.25,
            letterSpacing: 0.3,
            cursorBlink: true,
            cursorStyle: "bar",
            cursorWidth: 2,
            scrollback: 10000,
            // Full ANSI palette tuned to the app's Tailwind/zinc aesthetic so
            // colored program output (ls, kubectl, grep…) renders coherently
            // instead of falling back to xterm's generic defaults.
            theme: {
                background: "#09090b",
                foreground: "#e4e4e7",
                cursor: "#a78bfa",
                cursorAccent: "#09090b",
                selectionBackground: "#3f3f46",
                selectionForeground: "#fafafa",
                black: "#18181b",
                red: "#f87171",
                green: "#4ade80",
                yellow: "#fbbf24",
                blue: "#60a5fa",
                magenta: "#c084fc",
                cyan: "#22d3ee",
                white: "#d4d4d8",
                brightBlack: "#52525b",
                brightRed: "#fca5a5",
                brightGreen: "#86efac",
                brightYellow: "#fde047",
                brightBlue: "#93c5fd",
                brightMagenta: "#d8b4fe",
                brightCyan: "#67e8f9",
                brightWhite: "#fafafa",
            },
        });
        fit = new FitAddon();
        term.loadAddon(fit);
        term.open(termEl);
        fit.fit();
        term.onData((d) => {
            if (stream.id) SendExecInput(stream.id, d);
        });
        window.addEventListener("resize", onResize);
        await startSession();
        // Re-fit once the terminal has real layout, then report the size.
        requestAnimationFrame(onResize);
    });

    onDestroy(() => {
        window.removeEventListener("resize", onResize);
        connected = false;
        stream.destroy();
        if (term) term.dispose();
    });
</script>

{#if error}
    <div class="error">{error}</div>
{/if}
{#if container}
    <div class="bar">
        <span
            class="dot"
            class:live={connected}
            title={connected ? "Connected" : "Disconnected"}
        ></span>
        <span class="prompt">$</span>
        <span class="container">{container}</span>
        <span class="status">{connected ? "connected" : "closed"}</span>
    </div>
{/if}

<div class="term" bind:this={termEl}></div>

<style>
    .bar {
        display: flex;
        align-items: center;
        gap: 8px;
        padding: 7px 12px;
        border-bottom: 1px solid var(--surface-2);
        background: linear-gradient(180deg, #131316 0%, #0c0c0e 100%);
        font-size: 0.75rem;
        color: var(--text-soft);
        font-family: var(--font-mono);
    }
    .bar .dot {
        width: 8px;
        height: 8px;
        border-radius: 50%;
        background: var(--text-muted);
        box-shadow: 0 0 0 0 transparent;
        transition:
            background 0.2s ease,
            box-shadow 0.2s ease;
    }
    .bar .dot.live {
        background: var(--ok);
        box-shadow: 0 0 8px 0 rgba(74, 222, 128, 0.6);
    }
    .bar .prompt {
        color: var(--text-dim);
    }
    .bar .container {
        color: var(--text);
        font-weight: 500;
    }
    .bar .status {
        margin-left: auto;
        font-size: 0.7rem;
        letter-spacing: 0.04em;
        text-transform: uppercase;
        color: var(--text-dim);
    }
    .error {
        padding: 8px 12px;
        color: var(--danger);
        font-size: 0.78rem;
    }
    .term {
        flex: 1;
        min-height: 0;
        padding: 10px 12px;
        background: var(--bg);
        overflow: hidden;
    }
</style>
