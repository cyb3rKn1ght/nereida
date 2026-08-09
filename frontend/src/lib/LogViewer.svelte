<script>
    import { onMount, onDestroy, untrack } from "svelte";
    import {
        GetPodLogContainers,
        StartPodLogs,
        StartAggregatedLogs,
        SaveLogs,
    } from "../../wailsjs/go/main/App";
    import { createStream } from "./stream.svelte.js";

    // `pod` drives single-pod logs.
    /**
     * UID guard for single-pod logs.
     * @type {{
     *   context?: string,
     *   namespace?: string,
     *   pod?: string,
     *   uid?: string,
     *   workload?: { kind: "deployment" | "statefulset" | "daemonset" | "job", name: string } | null,
     * }}
     */
    let {
        context = "",
        namespace = "",
        pod = "",
        uid = "",
        workload = null,
    } = $props();

    /** @type {import("../../wailsjs/go/models").core.PodLogContainer[]} */
    let containers = $state([]);
    let container = $state("");
    let previous = $state(false);
    let timestamps = $state(false);
    let tailLines = $state(500);
    let sinceSeconds = $state(0);
    let lines = $state("");
    let error = $state("");

    // Cap the in-memory follow buffer.
    const MAX_LOG_CHARS = 2_000_000;
    function appendLines(chunk) {
        let next = lines + chunk;
        if (next.length > MAX_LOG_CHARS) {
            // Trim on a newline boundary so the top is never a half-line.
            const over = next.length - MAX_LOG_CHARS;
            const nl = next.indexOf("\n", over);
            next = nl === -1 ? next.slice(over) : next.slice(nl + 1);
        }
        lines = next;
    }

    // Client-side search over the accumulated buffer.
    let search = $state("");
    let caseSensitive = $state(false);
    let filter = $state(false);
    let matchIndex = $state(0);

    // View options: soft-wrap long lines.
    let wrap = $state(true);
    let maximized = $state(false);

    // Saving goes through the Go backend.
    async function download() {
        const name =
            (pod || workload?.name || "logs") +
            (container ? "-" + container : "") +
            ".log";
        try {
            await SaveLogs(name, lines);
        } catch (e) {
            error = String(e);
        }
    }
    const stream = createStream();
    // Set in onDestroy.
    let destroyed = false;
    /** @type {HTMLElement} */
    let scroller;

    function escapeHtml(s) {
        return s
            .replace(/&/g, "&amp;")
            .replace(/</g, "&lt;")
            .replace(/>/g, "&gt;");
    }
    function escapeRegex(s) {
        return s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    }

    // Build the rendered HTML once per change.
    let rendered = $derived.by(() => {
        const term = search;
        if (!term) return { html: escapeHtml(lines), count: 0 };
        let re;
        try {
            re = new RegExp(escapeRegex(term), caseSensitive ? "g" : "gi");
        } catch {
            return { html: escapeHtml(lines), count: 0 };
        }
        const source = filter
            ? lines
                  .split("\n")
                  .filter((l) => {
                      re.lastIndex = 0;
                      return re.test(l);
                  })
                  .join("\n")
            : lines;
        let html = "";
        let last = 0;
        let count = 0;
        re.lastIndex = 0;
        for (const m of source.matchAll(re)) {
            html += escapeHtml(source.slice(last, m.index));
            const cls = count === matchIndex ? "match current" : "match";
            html += `<mark class="${cls}">${escapeHtml(m[0])}</mark>`;
            last = m.index + m[0].length;
            count += 1;
        }
        html += escapeHtml(source.slice(last));
        return { html, count };
    });

    // Keep the active match in range as the count shrinks and scroll it into view as the user navigates.
    $effect(() => {
        const count = rendered.count;
        if (matchIndex > 0 && matchIndex >= count) {
            untrack(() => (matchIndex = count > 0 ? count - 1 : 0));
        }
    });
    $effect(() => {
        rendered.html;
        matchIndex;
        if (!search) return;
        requestAnimationFrame(() => {
            scroller
                ?.querySelector("mark.current")
                ?.scrollIntoView({ block: "center" });
        });
    });

    function go(delta) {
        const count = rendered.count;
        if (count === 0) return;
        matchIndex = (matchIndex + delta + count) % count;
    }
    function onSearchKey(e) {
        if (e.key === "Enter") {
            e.preventDefault();
            go(e.shiftKey ? -1 : 1);
        } else if (e.key === "Escape") {
            search = "";
        }
    }

    let scrollQueued = false;
    function queueScroll() {
        if (scrollQueued) return;
        scrollQueued = true;
        requestAnimationFrame(() => {
            scrollQueued = false;
            if (scroller) scroller.scrollTop = scroller.scrollHeight;
        });
    }

    async function start() {
        lines = "";
        error = "";
        try {
            await stream.start(
                () =>
                    workload
                        ? StartAggregatedLogs(
                              context,
                              workload.kind,
                              namespace,
                              workload.name,
                              previous,
                              timestamps,
                              tailLines,
                              sinceSeconds,
                          )
                        : StartPodLogs(
                              context,
                              namespace,
                              pod,
                              uid,
                              container,
                              previous,
                              timestamps,
                              tailLines,
                              sinceSeconds,
                          ),
                {
                    "logs:out": (chunk) => {
                        appendLines(chunk);
                        // Preserve the search viewport.
                        if (!search) queueScroll();
                    },
                    // A clean EOF used to end the stream silently — the viewer
                    // just stopped updating; mark it instead.
                    "logs:end": () => {
                        appendLines("\n[log stream closed]\n");
                        if (!search) queueScroll();
                    },
                },
            );
        } catch (e) {
            error = String(e);
        }
    }

    onMount(async () => {
        // Aggregated mode targets a workload's whole pod set.
        if (workload) {
            tailLines = 200;
        } else {
            try {
                containers = await GetPodLogContainers(context, namespace, pod);
            } catch (e) {
                error = String(e);
            }
            // The component may have been destroyed during the await.
            if (destroyed) return;
            container = containers[0]?.name ?? "";
        }
        start();
    });

    onDestroy(() => {
        destroyed = true;
        stream.destroy();
    });
</script>

<div class="viewer" class:maximized>
    <div class="toolbar">
        {#if workload}
            <span class="container">all pods · {workload.name}</span>
        {:else if containers.length > 1}
            <select
                aria-label="Container"
                bind:value={container}
                onchange={start}
            >
                {#each containers as c (`${c.kind}:${c.name}`)}
                    <option value={c.name}>
                        {c.name}{c.kind === "container" ? "" : ` (${c.kind})`}
                    </option>
                {/each}
            </select>
        {:else if container}
            <span class="container">{container}</span>
        {/if}

        <label class="prev">
            <input type="checkbox" bind:checked={previous} onchange={start} />
            Previous (crashed)
        </label>

        <label class="prev">
            <input type="checkbox" bind:checked={timestamps} onchange={start} />
            Timestamps
        </label>

        <label class="log-option">
            <span>Tail</span>
            <select aria-label="Tail" bind:value={tailLines} onchange={start}>
                <option value={100}>100</option>
                <option value={200}>200</option>
                <option value={500}>500</option>
                <option value={1000}>1000</option>
                <option value={0}>All</option>
            </select>
        </label>

        <label class="log-option">
            <span>Since</span>
            <select
                aria-label="Since"
                bind:value={sinceSeconds}
                onchange={start}
            >
                <option value={0}>All time</option>
                <option value={300}>5m</option>
                <option value={900}>15m</option>
                <option value={3600}>1h</option>
                <option value={21600}>6h</option>
                <option value={86400}>24h</option>
            </select>
        </label>

        <div class="search">
            <input
                type="text"
                class="search-input"
                placeholder="Search logs…"
                bind:value={search}
                onkeydown={onSearchKey}
            />
            {#if search}
                <span class="count">
                    {rendered.count === 0
                        ? "no matches"
                        : `${matchIndex + 1} / ${rendered.count}`}
                </span>
                <button
                    class="nav"
                    title="Previous match (Shift+Enter)"
                    disabled={rendered.count === 0}
                    onclick={() => go(-1)}>↑</button
                >
                <button
                    class="nav"
                    title="Next match (Enter)"
                    disabled={rendered.count === 0}
                    onclick={() => go(1)}>↓</button
                >
                <label class="opt" title="Case sensitive">
                    <input type="checkbox" bind:checked={caseSensitive} />
                    Aa
                </label>
                <label class="opt" title="Show only matching lines">
                    <input type="checkbox" bind:checked={filter} />
                    Filter
                </label>
            {/if}
        </div>

        <div class="actions">
            <button
                class="btn"
                class:on={!wrap}
                title="Toggle line wrap"
                onclick={() => (wrap = !wrap)}>wrap</button
            >
            <button class="btn" title="Download logs" onclick={download}
                >↓ save</button
            >
            <button
                class="btn"
                title={maximized ? "Restore" : "Maximize"}
                onclick={() => (maximized = !maximized)}
                >{maximized ? "⤡" : "⤢"}</button
            >
        </div>
    </div>

    {#if error}
        <div class="error">{error}</div>
    {/if}

    <pre
        class="logs"
        class:nowrap={!wrap}
        bind:this={scroller}>{@html rendered.html}</pre>
</div>

<style>
    .viewer {
        flex: 1;
        min-height: 0;
        display: flex;
        flex-direction: column;
    }
    .viewer.maximized {
        position: fixed;
        inset: 0;
        z-index: 60;
        background: var(--bg);
    }
    .toolbar {
        display: flex;
        align-items: center;
        gap: 12px;
        padding: 8px 12px;
        border-bottom: 1px solid var(--surface-2);
        font-size: 0.78rem;
        color: var(--text-soft);
    }
    select {
        background: var(--surface);
        border: 1px solid var(--border-2);
        border-radius: 6px;
        padding: 4px 8px;
        color: var(--text);
        font-family: inherit;
        font-size: 0.78rem;
    }
    .container {
        color: var(--text-dim);
    }
    .prev {
        display: flex;
        align-items: center;
        gap: 6px;
        cursor: pointer;
    }
    .log-option {
        display: flex;
        align-items: center;
        gap: 5px;
        white-space: nowrap;
    }
    .search {
        display: flex;
        align-items: center;
        gap: 6px;
        margin-left: auto;
    }
    .search-input {
        background: var(--surface);
        border: 1px solid var(--border-2);
        border-radius: 6px;
        padding: 4px 8px;
        color: var(--text);
        font-family: inherit;
        font-size: 0.78rem;
        width: 160px;
    }
    .count {
        color: var(--text-dim);
        font-variant-numeric: tabular-nums;
        white-space: nowrap;
    }
    .nav {
        background: var(--surface);
        border: 1px solid var(--border-2);
        border-radius: 6px;
        padding: 2px 7px;
        color: var(--text);
        cursor: pointer;
        font-size: 0.78rem;
        line-height: 1;
    }
    .nav:hover:not(:disabled) {
        background: var(--surface-2);
    }
    .nav:disabled {
        opacity: 0.4;
        cursor: default;
    }
    .opt {
        display: flex;
        align-items: center;
        gap: 4px;
        cursor: pointer;
    }
    .actions {
        display: flex;
        align-items: center;
        gap: 6px;
    }
    .btn {
        background: var(--surface);
        border: 1px solid var(--border-2);
        border-radius: 6px;
        padding: 4px 8px;
        color: var(--text);
        cursor: pointer;
        font-family: inherit;
        font-size: 0.78rem;
        line-height: 1;
    }
    .btn:hover {
        background: var(--surface-2);
    }
    .btn.on {
        background: var(--border-2);
        border-color: var(--text-muted);
    }
    .error {
        padding: 8px 12px;
        color: var(--danger);
        font-size: 0.78rem;
    }
    .logs {
        flex: 1;
        min-height: 0;
        margin: 0;
        padding: 12px;
        overflow: auto;
        background: var(--bg);
        color: var(--text-mid);
        font-family: var(--font-mono);
        font-size: 0.78rem;
        line-height: 1.4;
        white-space: pre-wrap;
        word-break: break-word;
    }
    .logs.nowrap {
        white-space: pre;
        word-break: normal;
    }
    .logs :global(mark.match) {
        background: var(--warn-border);
        color: #fef9c3;
        border-radius: 2px;
    }
    .logs :global(mark.match.current) {
        background: #facc15;
        color: #1c1917;
    }
</style>
