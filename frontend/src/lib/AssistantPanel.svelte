<script>
    import { onMount, onDestroy, tick } from "svelte";
    import {
        GetAssistantStatus,
        SetAssistantEngine,
        AssistantReset,
        AssistantSend,
        SetAssistantAPIKey,
        SetAssistantOpenAIConfig,
    } from "../../wailsjs/go/main/App";
    import { createStream } from "./stream.svelte.js";
    import { renderMarkdown } from "./markdown.js";

    // Conversation transcripts, one per engine: each engine keeps its own
    // backend conversation, so the panel keeps a matching transcript and
    // switching engines mid-session switches chats instead of merging them.
    /** @typedef {
     *   | { type: "user", text: string }
     *   | { type: "text", text: string }
     *   | { type: "tool", tool: string, input: string }
     *   | { type: "error", text: string }
     * } TranscriptItem */
    /** @type {Record<string, TranscriptItem[]>} */
    let chats = $state({});
    let prompt = $state("");
    // running is bindable so the host can surface turn activity while the
    // drawer is collapsed; onalloff fires when the last chat is turned off.
    /** @type {{ running?: boolean, onalloff?: () => void }} */
    let { running = $bindable(false), onalloff } = $props();

    // Engine/setup state, loaded once on mount. engine mirrors the backend's selection.
    /** @type {import("../../wailsjs/go/models").main.AssistantStatus | null} */
    let status = $state(null);
    let engine = $state("api");
    // The transcript rendered for the selected engine.
    let items = $derived(chats[engine] ?? []);
    let keyDraft = $state("");
    let setupError = $state("");

    // OpenAI-compatible engine settings (drafts edited in the setup form).
    let openaiBaseURL = $state("");
    let openaiModel = $state("");
    let openaiKeyDraft = $state("");
    let showOpenAISettings = $state(false);

    let needsKey = $derived(
        status !== null && engine === "api" && !status.apiKeyConfigured,
    );
    let needsOpenAISetup = $derived(
        status !== null &&
            engine === "openai" &&
            (!status.openAIConfigured || showOpenAISettings),
    );

    const stream = createStream();
    // Set in onDestroy: async event handlers can fire after the panel is gone.
    let destroyed = false;
    /** @type {HTMLElement | undefined} */
    let scroller = $state();

    onMount(async () => {
        try {
            status = await GetAssistantStatus();
            engine = status.engine;
            openaiBaseURL = status.openAIBaseURL ?? "";
            openaiModel = status.openAIModel ?? "";
        } catch (e) {
            setupError = String(e);
        }
    });

    onDestroy(() => {
        destroyed = true;
        stream.destroy();
        running = false;
    });

    function stopTurn() {
        stream.stop();
        running = false;
    }

    async function changeEngine(e) {
        setupError = "";
        const next = e.target.value;
        try {
            await SetAssistantEngine(next);
            engine = next;
            // Land at the latest message of the engine's own chat.
            scrollToEnd();
        } catch (err) {
            setupError = String(err);
            e.target.value = engine;
        }
    }

    async function saveKey() {
        setupError = "";
        const key = keyDraft.trim();
        if (!key) return;
        try {
            await SetAssistantAPIKey(key);
            keyDraft = "";
            if (status) status.apiKeyConfigured = true;
        } catch (e) {
            setupError = String(e);
        }
    }

    async function saveOpenAIConfig() {
        setupError = "";
        try {
            await SetAssistantOpenAIConfig(
                openaiBaseURL.trim(),
                openaiModel.trim(),
                openaiKeyDraft.trim(),
            );
            openaiKeyDraft = "";
            status = await GetAssistantStatus();
            openaiBaseURL = status.openAIBaseURL ?? "";
            openaiModel = status.openAIModel ?? "";
            showOpenAISettings = false;
        } catch (e) {
            setupError = String(e);
        }
    }

    async function scrollToEnd() {
        await tick();
        if (scroller) scroller.scrollTop = scroller.scrollHeight;
    }

    function chatFor(eng) {
        // Re-read after assigning: the assignment expression would yield the
        // raw array, and pushes must go through the $state proxy to render.
        if (!chats[eng]) chats[eng] = [];
        return chats[eng];
    }

    function append(chat, item) {
        // Coalesce streamed text deltas into the trailing text item.
        const last = chat[chat.length - 1];
        if (item.type === "text" && last?.type === "text") {
            last.text += item.text;
        } else {
            chat.push(item);
        }
        scrollToEnd();
    }

    async function send() {
        const text = prompt.trim();
        if (!text || running) return;
        prompt = "";
        // Pin the turn's output to the engine it was sent on.
        const chat = chatFor(engine);
        chat.push({ type: "user", text });
        running = true;
        scrollToEnd();
        try {
            await stream.start(() => AssistantSend(text), {
                "assistant:out": (data) => {
                    if (destroyed) return;
                    try {
                        append(chat, JSON.parse(data));
                    } catch {
                        // ignore malformed event payloads
                    }
                },
                "assistant:end": () => {
                    if (destroyed) return;
                    stopTurn();
                },
            });
        } catch (e) {
            append(chat, { type: "error", text: String(e) });
            running = false;
        }
    }

    async function reset() {
        stopTurn();
        chats[engine] = [];
        try {
            await AssistantReset();
        } catch (e) {
            append(chatFor(engine), { type: "error", text: String(e) });
        }
    }

    // Turn off the selected engine's chat: discard it, then move to another
    // engine that still has one. Turning off the last chat hides the panel.
    async function turnOff() {
        stopTurn();
        try {
            await AssistantReset();
        } catch (e) {
            append(chatFor(engine), { type: "error", text: String(e) });
            return;
        }
        delete chats[engine];
        const next = Object.keys(chats).find((k) => chats[k]?.length > 0);
        if (!next) {
            onalloff?.();
            return;
        }
        try {
            await SetAssistantEngine(next);
            engine = next;
            scrollToEnd();
        } catch (e) {
            append(chatFor(engine), { type: "error", text: String(e) });
        }
    }

    function onkeydown(e) {
        if (e.key === "Enter" && !e.shiftKey) {
            e.preventDefault();
            send();
        }
    }
</script>

<div class="assistant">
    <div class="panel-bar">
        <label class="engine">
            <span>Engine</span>
            <select value={engine} onchange={changeEngine} disabled={running}>
                <option
                    value="claude-code"
                    disabled={status !== null && !status.claudeCodeAvailable}
                >
                    Claude Code{status !== null && !status.claudeCodeAvailable
                        ? " — not installed"
                        : ""}
                </option>
                <option
                    value="codex"
                    disabled={status !== null && !status.codexAvailable}
                >
                    Codex CLI{status !== null && !status.codexAvailable
                        ? " — not installed"
                        : ""}
                </option>
                <option value="api">Anthropic API key</option>
                <option value="openai">OpenAI-compatible API</option>
            </select>
        </label>
        <div class="bar-actions">
            {#if engine === "openai" && status?.openAIConfigured}
                <button
                    class="ghost"
                    onclick={() => (showOpenAISettings = !showOpenAISettings)}
                    disabled={running}>Settings</button
                >
            {/if}
            <button
                class="ghost"
                onclick={reset}
                disabled={running || items.length === 0}>Clear</button
            >
            <button
                class="ghost icon"
                onclick={turnOff}
                title="Turn off this LLM's chat — the panel hides once every chat is off"
                aria-label="Turn off"
            >
                <svg
                    viewBox="0 0 24 24"
                    width="14"
                    height="14"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="2"
                    stroke-linecap="round"
                >
                    <path d="M12 3v8" />
                    <path d="M6.3 6.3a8 8 0 1 0 11.4 0" />
                </svg>
            </button>
        </div>
    </div>

    {#if needsKey}
        <div class="setup">
            <p>
                This engine needs an Anthropic API key. It is kept in memory for
                this app run only — alternatively launch nereida with <code
                    >ANTHROPIC_API_KEY</code
                >
                set{status?.claudeCodeAvailable
                    ? ", or switch the engine above to use your Claude subscription through Claude Code"
                    : ""}.
            </p>
            <div class="setup-row">
                <input
                    type="password"
                    placeholder="sk-ant-…"
                    bind:value={keyDraft}
                    onkeydown={(e) => e.key === "Enter" && saveKey()}
                />
                <button
                    class="primary"
                    onclick={saveKey}
                    disabled={!keyDraft.trim()}
                >
                    Use key
                </button>
            </div>
            {#if setupError}
                <div class="error">{setupError}</div>
            {/if}
        </div>
    {:else if needsOpenAISetup}
        <div class="setup">
            <p>
                Point the assistant at any OpenAI-compatible chat-completions
                server: leave the base URL empty for OpenAI itself, or use a
                local one (e.g. <code>http://localhost:11434/v1</code> for
                Ollama — no key needed, and nothing leaves your machine). The
                key is kept in memory for this app run only; alternatively
                launch nereida with <code>OPENAI_API_KEY</code> set.
            </p>
            <label class="setup-field">
                <span>Base URL</span>
                <input
                    type="text"
                    placeholder="https://api.openai.com/v1 (default)"
                    bind:value={openaiBaseURL}
                />
            </label>
            <label class="setup-field">
                <span>Model</span>
                <input
                    type="text"
                    placeholder="gpt-5 (default — local servers need an explicit model)"
                    bind:value={openaiModel}
                />
            </label>
            <label class="setup-field">
                <span>API key</span>
                <input
                    type="password"
                    placeholder={status?.openAIConfigured
                        ? "unchanged — leave blank to keep the current key"
                        : "sk-… (not needed for local servers)"}
                    bind:value={openaiKeyDraft}
                    onkeydown={(e) => e.key === "Enter" && saveOpenAIConfig()}
                />
            </label>
            <div class="setup-row">
                <button class="primary" onclick={saveOpenAIConfig}>
                    Save settings
                </button>
                {#if status?.openAIConfigured}
                    <button onclick={() => (showOpenAISettings = false)}>
                        Cancel
                    </button>
                {/if}
            </div>
            {#if setupError}
                <div class="error">{setupError}</div>
            {/if}
        </div>
    {:else}
        <div class="transcript" bind:this={scroller}>
            {#if items.length === 0}
                <p class="hint">
                    Ask about your clusters — the assistant can list resources,
                    read events, YAML, metrics and logs through nereida's
                    read-only tools. It cannot change anything.
                </p>
            {/if}
            {#each items as item (item)}
                {#if item.type === "user"}
                    <div class="msg user">{item.text}</div>
                {:else if item.type === "text"}
                    <div class="msg assistant-msg">
                        <!-- eslint-disable-next-line svelte/no-at-html-tags -- renderMarkdown escapes its input -->
                        {@html renderMarkdown(item.text)}
                    </div>
                {:else if item.type === "tool"}
                    <div class="tool-line">
                        <span class="tool-name">{item.tool}</span>
                        {#if item.input && item.input !== "{}"}
                            <span class="tool-input">{item.input}</span>
                        {/if}
                    </div>
                {:else}
                    <div class="msg error-msg">{item.text}</div>
                {/if}
            {/each}
            {#if running}
                <div class="working">working…</div>
            {/if}
            {#if setupError}
                <div class="msg error-msg">{setupError}</div>
            {/if}
        </div>
        <div class="composer">
            <textarea
                rows="2"
                placeholder="e.g. why is checkout crashlooping in prod?"
                bind:value={prompt}
                {onkeydown}
                disabled={running}
            ></textarea>
            <div class="composer-actions">
                {#if running}
                    <button onclick={stopTurn}>Stop</button>
                {:else}
                    <button
                        class="primary"
                        onclick={send}
                        disabled={!prompt.trim()}>Send</button
                    >
                {/if}
            </div>
        </div>
    {/if}
</div>

<style>
    .assistant {
        display: flex;
        flex-direction: column;
        height: 100%;
        min-height: 0;
    }

    .panel-bar {
        display: flex;
        justify-content: space-between;
        align-items: center;
        gap: 10px;
        padding: 10px 16px;
        border-bottom: 1px solid var(--surface-2);
    }
    .engine {
        display: flex;
        align-items: center;
        gap: 8px;
        font-size: 0.72rem;
        text-transform: uppercase;
        letter-spacing: 0.06em;
        color: var(--text-dim);
        /* Shrink with the drawer instead of pushing the bar past it. */
        flex: 1;
        min-width: 0;
    }
    .engine select {
        flex: 1;
        min-width: 0;
        text-transform: none;
        letter-spacing: normal;
        padding: 5px 10px;
        background: var(--surface);
        border: 1px solid var(--border-2);
        border-radius: 6px;
        color: var(--text);
        font-family: inherit;
        font-size: 0.78rem;
    }

    .setup {
        padding: 24px;
        display: flex;
        flex-direction: column;
        gap: 14px;
        max-width: 560px;
    }
    .setup p {
        margin: 0;
        font-size: 0.82rem;
        color: var(--text-soft);
        line-height: 1.5;
    }
    .setup code {
        color: var(--text);
    }
    .setup-row {
        display: flex;
        gap: 8px;
    }
    .setup-row input,
    .setup-field input {
        flex: 1;
        padding: 6px 10px;
        background: var(--surface);
        border: 1px solid var(--border-2);
        border-radius: 6px;
        color: var(--text);
        font-family: inherit;
        font-size: 0.82rem;
    }
    .setup-field {
        display: flex;
        flex-direction: column;
        gap: 4px;
    }
    .setup-field span {
        font-size: 0.7rem;
        text-transform: uppercase;
        letter-spacing: 0.06em;
        color: var(--text-dim);
    }
    .bar-actions {
        display: flex;
        gap: 8px;
        flex: none;
    }

    .transcript {
        flex: 1;
        overflow-y: auto;
        padding: 16px;
        display: flex;
        flex-direction: column;
        gap: 10px;
    }
    .hint {
        margin: 0;
        font-size: 0.8rem;
        color: var(--text-muted);
        line-height: 1.5;
    }

    .msg {
        white-space: pre-wrap;
        overflow-wrap: anywhere;
        font-size: 0.82rem;
        line-height: 1.55;
        border-radius: 8px;
        padding: 8px 12px;
        max-width: 92%;
    }
    .user {
        align-self: flex-end;
        background: var(--surface-2);
        color: var(--text-bright);
    }
    .assistant-msg {
        align-self: flex-start;
        background: var(--surface);
        border: 1px solid var(--surface-2);
        color: var(--text);
        /* Markdown supplies its own block spacing. */
        white-space: normal;
    }
    .assistant-msg :global(p),
    .assistant-msg :global(ul),
    .assistant-msg :global(ol),
    .assistant-msg :global(pre),
    .assistant-msg :global(blockquote) {
        margin: 0 0 8px;
    }
    .assistant-msg :global(:last-child) {
        margin-bottom: 0;
    }
    .assistant-msg :global(ul),
    .assistant-msg :global(ol) {
        padding-left: 20px;
    }
    .assistant-msg :global(li) {
        margin: 2px 0;
    }
    .assistant-msg :global(code) {
        background: var(--surface-2);
        border-radius: 4px;
        padding: 1px 5px;
        font-size: 0.78rem;
    }
    .assistant-msg :global(pre) {
        background: var(--bg-raised);
        border: 1px solid var(--surface-2);
        border-radius: 6px;
        padding: 8px 10px;
        overflow-x: auto;
    }
    .assistant-msg :global(pre code) {
        background: none;
        padding: 0;
    }
    .assistant-msg :global(h1),
    .assistant-msg :global(h2),
    .assistant-msg :global(h3),
    .assistant-msg :global(h4),
    .assistant-msg :global(h5),
    .assistant-msg :global(h6) {
        margin: 10px 0 6px;
        font-size: 0.88rem;
        color: var(--text-bright);
    }
    .assistant-msg :global(h1:first-child),
    .assistant-msg :global(h2:first-child),
    .assistant-msg :global(h3:first-child) {
        margin-top: 0;
    }
    .assistant-msg :global(blockquote) {
        border-left: 2px solid var(--border-2);
        padding-left: 10px;
        color: var(--text-soft);
    }
    .assistant-msg :global(a) {
        color: var(--accent-soft);
    }
    .error-msg {
        align-self: stretch;
        background: rgba(239, 68, 68, 0.08);
        border: 1px solid rgba(239, 68, 68, 0.35);
        color: var(--danger-soft);
    }

    .tool-line {
        align-self: flex-start;
        display: flex;
        gap: 8px;
        align-items: baseline;
        font-size: 0.74rem;
        color: var(--text-dim);
        padding: 0 4px;
        max-width: 100%;
    }
    .tool-name {
        color: var(--accent-soft);
        flex: none;
    }
    .tool-input {
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
    }

    .working {
        font-size: 0.76rem;
        color: var(--text-muted);
        padding: 0 4px;
    }

    .composer {
        border-top: 1px solid var(--surface-2);
        padding: 12px 16px;
        display: flex;
        gap: 10px;
        align-items: flex-end;
    }
    .composer textarea {
        flex: 1;
        resize: none;
        padding: 8px 10px;
        background: var(--surface);
        border: 1px solid var(--border-2);
        border-radius: 6px;
        color: var(--text);
        font-family: inherit;
        font-size: 0.82rem;
        line-height: 1.45;
    }
    .composer textarea:focus,
    .setup-row input:focus,
    .setup-field input:focus,
    .engine select:focus {
        outline: none;
        border-color: var(--focus);
    }
    .composer-actions {
        display: flex;
        flex-direction: column;
        gap: 6px;
    }

    button {
        padding: 6px 14px;
        background: var(--surface-2);
        border: 1px solid var(--border-2);
        border-radius: 6px;
        color: var(--text);
        font-family: inherit;
        font-size: 0.8rem;
        cursor: pointer;
    }
    button:hover:not(:disabled) {
        background: var(--border-2);
    }
    button:disabled {
        opacity: 0.5;
        cursor: not-allowed;
    }
    button.primary {
        background: var(--accent-strong);
        border-color: var(--accent-strong);
    }
    button.primary:hover:not(:disabled) {
        background: var(--focus);
    }
    button.ghost {
        background: transparent;
    }
    button.icon {
        display: flex;
        align-items: center;
        padding: 5px 8px;
        color: var(--text-dim);
    }
    button.icon:hover:not(:disabled) {
        color: var(--danger-soft);
    }
    .error {
        font-size: 0.78rem;
        color: var(--danger-soft);
    }
</style>
