// Drag-to-resize for the assistant drawer, extracted from App.svelte so the
// width clamping and the CSS-var plumbing live in one testable place. The open/
// mount state stays with the layout in App.svelte because it drives the root
// <main> reflow classes; only the width/resize concern moves here.
//
// width 0 means "use the responsive default from the CSS var". Once dragged, the
// chosen px width overrides it, clamped between a readable minimum and half the
// window. While dragging, `resizing` is true so the drawer/main width
// transitions can be suppressed and the table area tracks the cursor.

const ASSISTANT_MIN_W = 320;

/**
 * @param {object} [opts]
 * @param {() => number} [opts.maxWidth] upper bound for the drawer width;
 *   defaults to half the window.
 */
export function createAssistantResize({
    maxWidth = () => Math.round(window.innerWidth / 2),
} = {}) {
    let width = $state(0);
    let resizing = $state(false);

    // Push the explicit width onto the CSS var both the drawer and main's
    // reserved padding read, so the table area reflows as the drawer grows.
    $effect(() => {
        const root = document.documentElement;
        if (width > 0) {
            root.style.setProperty("--assistant-drawer-w", width + "px");
        } else {
            root.style.removeProperty("--assistant-drawer-w");
        }
    });

    /** @param {PointerEvent} e */
    function startResize(e) {
        e.preventDefault();
        const onMove = (/** @type {PointerEvent} */ ev) => {
            const w = window.innerWidth - ev.clientX;
            width = Math.max(ASSISTANT_MIN_W, Math.min(maxWidth(), w));
        };
        const onUp = () => {
            window.removeEventListener("pointermove", onMove);
            window.removeEventListener("pointerup", onUp);
            document.body.style.userSelect = "";
            resizing = false;
        };
        resizing = true;
        document.body.style.userSelect = "none";
        window.addEventListener("pointermove", onMove);
        window.addEventListener("pointerup", onUp);
    }

    return {
        get resizing() {
            return resizing;
        },
        startResize,
    };
}
