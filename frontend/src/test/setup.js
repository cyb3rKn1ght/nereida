import "@testing-library/jest-dom/vitest";

// Node 22+ ships a non-functional global localStorage (it needs
// --localstorage-file), which collides with jsdom's and leaves
// window.localStorage undefined under vitest. That silently disables the
// app's persistence paths locally while CI (Node 20) exercises them. Back
// it with an in-memory store so every Node version behaves like CI.
if (typeof window !== "undefined" && !window.localStorage) {
    const store = new Map();
    Object.defineProperty(window, "localStorage", {
        configurable: true,
        value: {
            getItem: (key) =>
                store.has(String(key)) ? store.get(String(key)) : null,
            setItem: (key, value) => store.set(String(key), String(value)),
            removeItem: (key) => store.delete(String(key)),
            clear: () => store.clear(),
            key: (i) => [...store.keys()][i] ?? null,
            get length() {
                return store.size;
            },
        },
    });
}
