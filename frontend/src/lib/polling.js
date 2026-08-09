// Visibility-aware interval polling, extracted from App.svelte's auto-refresh
// effect. It pauses while the tab is hidden and fires once immediately when the
// tab becomes visible again, so a backgrounded window stops hammering the
// cluster but catches up the moment it returns to the foreground.

/**
 * Start a polling loop that skips ticks while the document is hidden.
 * @param {number} intervalMs Poll period in milliseconds.
 * @param {() => void} onTick Invoked on each (visible) tick.
 * @returns {() => void} Cleanup that stops the loop and detaches listeners.
 */
export function createVisibilityPoll(intervalMs, onTick) {
    const tick = () => {
        if (document.hidden) return;
        onTick();
    };
    const onVisible = () => {
        if (!document.hidden) tick();
    };
    const timer = setInterval(tick, intervalMs);
    document.addEventListener("visibilitychange", onVisible);
    return () => {
        clearInterval(timer);
        document.removeEventListener("visibilitychange", onVisible);
    };
}
