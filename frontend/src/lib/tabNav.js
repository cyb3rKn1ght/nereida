// Keyboard navigation math for the resource tab strip, extracted from
// App.svelte so the wrap-around logic is unit-testable without a DOM. The
// component keeps the focus/scroll side effects; this only resolves which tab
// index a key press should move to.

/**
 * Resolve the next tab index for a roving-tabindex key press.
 * @param {string} key The KeyboardEvent.key value.
 * @param {number} currentIndex Index of the currently focused tab.
 * @param {number} count Number of tabs.
 * @returns {number} The next index, or -1 when the key is not a navigation key.
 */
export function nextTabIndex(key, currentIndex, count) {
    if (count <= 0 || currentIndex < 0) return -1;
    switch (key) {
        case "ArrowLeft":
            return (currentIndex - 1 + count) % count;
        case "ArrowRight":
            return (currentIndex + 1) % count;
        case "Home":
            return 0;
        case "End":
            return count - 1;
        default:
            return -1;
    }
}
