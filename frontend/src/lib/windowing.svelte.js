// Incremental row windowing for the resource tables.
//
// Large fleets can return thousands of rows; mounting them all at once is the
// scaling problem flagged in review. True spacer-row virtualization (or
// `content-visibility`) jitters column widths in auto-layout <table>s because
// off-screen cells stop contributing to column sizing. Instead we render a
// bounded slice and grow it as a sentinel element scrolls into view — the DOM
// stays bounded on first paint and only grows as the user scrolls down.
// `key` is an optional reactive getter (e.g. `() => filter + namespace`). When
// its value changes the window resets to `initial`, so narrowing the list with a
// filter or switching namespace starts at the top instead of mounting every row
// the user had previously scrolled past. The 2s data-refresh poll leaves the key
// unchanged, so it never disturbs the scroll position.
export function windowed(initial = 150, step = 150, key) {
    let limit = $state(initial);
    if (key) {
        let prev;
        let first = true;
        $effect(() => {
            const next = key();
            // Skip the first run: it only records the baseline, so we don't
            // reset on mount (and never read `key()` during init, where props
            // may still be in their temporal dead zone).
            if (first) {
                first = false;
                prev = next;
                return;
            }
            if (next !== prev) {
                prev = next;
                limit = initial;
            }
        });
    }
    return {
        /** Rows to render right now; slice the list with this. */
        get limit() {
            return limit;
        },
        /** Reset the window (e.g. when switching to a different resource). */
        reset() {
            limit = initial;
        },
        /**
         * Svelte action for a sentinel placed after the rendered rows. When it
         * nears the viewport, reveal the next chunk. rootMargin pre-loads
         * before the user actually hits the bottom.
         * @param {Element} node
         */
        sentinel(node) {
            const io = new IntersectionObserver(
                (entries) => {
                    if (entries.some((e) => e.isIntersecting)) limit += step;
                },
                { rootMargin: "400px" },
            );
            io.observe(node);
            return { destroy: () => io.disconnect() };
        },
    };
}
