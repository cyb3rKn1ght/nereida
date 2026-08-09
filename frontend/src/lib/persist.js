// Persistence of UI state to localStorage. Isolated here so the guarded storage
// access lives in one place and is unit-testable without mounting a component.

const STORAGE_KEY = "nereida.ui-state.v1";

// localStorage access is wrapped because it throws in some embedded/privacy
// contexts (e.g. disabled storage) rather than returning null.
function storage() {
    try {
        return typeof window === "undefined" ? null : window.localStorage;
    } catch {
        return null;
    }
}

/**
 * Reads the persisted UI state, or null when absent, unreadable, or corrupt.
 * @returns {any}
 */
export function readPersistedState() {
    try {
        return JSON.parse(storage()?.getItem(STORAGE_KEY) ?? "null");
    } catch {
        return null;
    }
}

/**
 * Writes the UI state. A no-op when storage is unavailable.
 * @param {unknown} state
 */
export function writePersistedState(state) {
    storage()?.setItem(STORAGE_KEY, JSON.stringify(state));
}
