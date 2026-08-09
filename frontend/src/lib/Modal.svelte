<script>
    import { onMount, onDestroy, tick } from "svelte";

    /**
     * @type {{
     *   title?: string,
     *   compact?: boolean,
     *   onclose?: () => void,
     *   children?: import("svelte").Snippet,
     * }}
     */
    let {
        title = "",
        // compact = auto-height dialog; default is the tall fixed-height modal used.
        compact = false,
        onclose,
        children,
    } = $props();

    const close = () => onclose?.();

    // Accessible dialog plumbing: a stable id links the title to the dialog via aria-labelledby.
    const titleId = "modal-title-" + Math.random().toString(36).slice(2, 9);
    /** @type {HTMLElement | undefined} */
    let dialogEl = $state();
    /** @type {Element | null} */
    let previouslyFocused = null;

    /** @returns {HTMLElement[]} the dialog's focusable controls, in tab order. */
    function focusables() {
        if (!dialogEl) return [];
        const sel =
            "a[href], button:not([disabled]), input:not([disabled]), " +
            "select:not([disabled]), textarea:not([disabled]), " +
            '[tabindex]:not([tabindex="-1"])';
        return /** @type {HTMLElement[]} */ (
            [...dialogEl.querySelectorAll(sel)].filter(
                (el) => /** @type {HTMLElement} */ (el).offsetParent !== null,
            )
        );
    }

    /** @param {KeyboardEvent} e */
    function onKey(e) {
        if (e.key === "Escape") {
            close();
            return;
        }
        if (e.key !== "Tab") return;
        const items = focusables();
        if (items.length === 0) {
            e.preventDefault();
            dialogEl?.focus();
            return;
        }
        const first = items[0];
        const last = items[items.length - 1];
        const active = document.activeElement;
        // Wrap focus at the edges, and pull stray focus back inside.
        if (e.shiftKey && (active === first || !dialogEl?.contains(active))) {
            e.preventDefault();
            last.focus();
        } else if (
            !e.shiftKey &&
            (active === last || !dialogEl?.contains(active))
        ) {
            e.preventDefault();
            first.focus();
        }
    }

    /** @param {MouseEvent} e — close only on a click of the backdrop itself. */
    function onBackdropClick(e) {
        if (e.target === e.currentTarget) close();
    }

    onMount(async () => {
        previouslyFocused = document.activeElement;
        await tick();
        (focusables()[0] ?? dialogEl)?.focus();
    });

    onDestroy(() => {
        // Restore focus to whatever the user was on before opening the dialog.
        if (previouslyFocused instanceof HTMLElement) previouslyFocused.focus();
    });
</script>

<svelte:window onkeydown={onKey} />

<!-- Backdrop: click outside or Escape to close. -->
<div class="backdrop" onclick={onBackdropClick} role="presentation">
    <div
        class="modal"
        class:compact
        bind:this={dialogEl}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        tabindex="-1"
    >
        <header>
            <span class="title" id={titleId}>{title}</span>
            <button class="x" onclick={close} aria-label="Close">✕</button>
        </header>
        <div class="body">
            {@render children?.()}
        </div>
    </div>
</div>

<style>
    .backdrop {
        position: fixed;
        inset: 0;
        background: rgba(0, 0, 0, 0.6);
        display: flex;
        align-items: center;
        justify-content: center;
        z-index: 50;
        border: none;
        padding: 0;
    }
    .modal {
        width: min(900px, 92vw);
        height: min(80vh, 720px);
        display: flex;
        flex-direction: column;
        background: var(--bg-raised);
        border: 1px solid var(--border-2);
        border-radius: 10px;
        overflow: hidden;
        box-shadow: 0 20px 60px rgba(0, 0, 0, 0.5);
    }
    .modal.compact {
        height: auto;
        width: min(420px, 92vw);
    }
    header {
        display: flex;
        align-items: center;
        justify-content: space-between;
        padding: 10px 14px;
        background: var(--surface);
        border-bottom: 1px solid var(--surface-2);
    }
    .title {
        font-size: 0.85rem;
        color: var(--text);
        font-family: var(--font-mono);
    }
    .x {
        background: transparent;
        border: none;
        color: var(--text-dim);
        cursor: pointer;
        font-size: 0.9rem;
        padding: 2px 6px;
        border-radius: 4px;
    }
    .x:hover {
        background: var(--surface-2);
        color: var(--text);
    }
    .body {
        flex: 1;
        min-height: 0;
        display: flex;
        flex-direction: column;
    }
</style>
