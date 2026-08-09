// Shared metrics-server usage formatters.

/** CPU millicores. @param {number} milli */
export const fmtCpu = (milli) => `${milli}m`;

/** IEC bytes. @param {number} bytes */
export function fmtMem(bytes) {
    if (!bytes || bytes <= 0) return "0";
    const units = ["B", "Ki", "Mi", "Gi", "Ti"];
    let v = bytes,
        i = 0;
    while (v >= 1024 && i < units.length - 1) {
        v /= 1024;
        i++;
    }
    // Whole values and anything ≥10 render without a decimal (1Gi, 512Mi).
    const val = v >= 10 || Number.isInteger(v) ? Math.round(v) : v.toFixed(1);
    return `${val}${units[i]}`;
}

/** Capacity percent, 0-100. @param {number} used @param {number} cap */
export const pct = (used, cap) =>
    cap > 0 ? Math.min(100, Math.round((used / cap) * 100)) : 0;

/**
 * Builds pod usage display data. title spells out what the bar is measured
 * against, since that differs between rows with and without a limit.
 *
 * @param {number|undefined} usage sample
 * @param {number} limit limit (0 = none)
 * @param {number} max maximum sample
 * @param {(v: number) => string} fmt formatter
 * @returns {{ fill: number, danger: boolean, title: string }}
 */
export function usageCell(usage, limit, max, fmt) {
    const sampled = usage != null;
    const used = sampled ? fmt(usage) : "—";
    if (!sampled) {
        return {
            fill: 0,
            danger: false,
            title:
                limit > 0
                    ? `No usage sample (is metrics-server running?); pod limit is ${fmt(limit)}`
                    : "No usage sample (is metrics-server running?); no limit set (∞)",
        };
    }
    if (limit > 0) {
        const fill = pct(usage, limit);
        return {
            fill,
            danger: fill >= 85,
            title: `${used} of the pod's ${fmt(limit)} limit (${fill}%)`,
        };
    }
    // No limit configured: ∞ marks the missing ceiling.
    return {
        fill: pct(usage, max),
        danger: false,
        title: `${used} used · no limit set (∞); bar is relative to the column's busiest pod`,
    };
}
