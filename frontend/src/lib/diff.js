// Line-level diff between two text blobs, used by the YAML editor's apply
// confirmation. Pulled out of DetailView.svelte so the LCS logic — the cell
// cap, the backtrace, and the unchanged-run collapsing — can be unit-tested
// directly rather than only through the editor UI.

/**
 * @typedef {{ type: "same" | "add" | "del" | "gap", text: string }} DiffLine
 */

// The LCS table below is O(n*m) in both time and memory. Cap it so a huge
// manifest can't freeze the UI thread or exhaust memory; past the cap we fall
// back to a plain line-count summary instead of an inline diff.
export const DIFF_CELL_CAP = 4_000_000;

/**
 * Compute a collapsed line diff from `oldText` to `newText`.
 *
 * @param {string} oldText
 * @param {string} newText
 * @param {number} [cellCap] table-size cap before falling back to a summary
 * @returns {DiffLine[]}
 */
export function computeDiff(oldText, newText, cellCap = DIFF_CELL_CAP) {
    const a = oldText.split("\n");
    const b = newText.split("\n");
    const n = a.length;
    const m = b.length;
    if ((n + 1) * (m + 1) > cellCap) {
        // Too large for an inline diff. Report counts so the user still sees
        // that something changed before the typed apply.
        const out = [];
        if (n) out.push({ type: "del", text: `${n} lines (original)` });
        if (m) out.push({ type: "add", text: `${m} lines (edited)` });
        out.push({
            type: "gap",
            text: "⋯ manifest too large for an inline diff",
        });
        return out;
    }
    const dp = Array.from({ length: n + 1 }, () => new Int32Array(m + 1));
    for (let i = n - 1; i >= 0; i--) {
        for (let j = m - 1; j >= 0; j--) {
            dp[i][j] =
                a[i] === b[j]
                    ? dp[i + 1][j + 1] + 1
                    : Math.max(dp[i + 1][j], dp[i][j + 1]);
        }
    }
    const raw = [];
    let i = 0;
    let j = 0;
    while (i < n && j < m) {
        if (a[i] === b[j]) {
            raw.push({ type: "same", text: a[i] });
            i++;
            j++;
        } else if (dp[i + 1][j] >= dp[i][j + 1]) {
            raw.push({ type: "del", text: a[i] });
            i++;
        } else {
            raw.push({ type: "add", text: b[j] });
            j++;
        }
    }
    while (i < n) raw.push({ type: "del", text: a[i++] });
    while (j < m) raw.push({ type: "add", text: b[j++] });

    // Collapse unchanged runs longer than 2*context lines around changes.
    const ctx = 2;
    const keep = new Array(raw.length).fill(false);
    for (let k = 0; k < raw.length; k++) {
        if (raw[k].type !== "same") {
            for (
                let d = Math.max(0, k - ctx);
                d <= Math.min(raw.length - 1, k + ctx);
                d++
            ) {
                keep[d] = true;
            }
        }
    }
    const out = [];
    let gap = 0;
    for (let k = 0; k < raw.length; k++) {
        if (keep[k]) {
            if (gap > 0) {
                out.push({ type: "gap", text: `⋯ ${gap} unchanged lines` });
                gap = 0;
            }
            out.push(raw[k]);
        } else {
            gap++;
        }
    }
    if (gap > 0) out.push({ type: "gap", text: `⋯ ${gap} unchanged lines` });
    return out;
}
