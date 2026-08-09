<script>
    // Shared 16x16 icon set used by the row-action toolbars across every
    // resource table. Centralised here so the SVG paths aren't copy-pasted
    // into each table component.
    /**
     * @type {{
     *   name: "details" | "logs" | "exec" | "portforward" | "delete" | "restart" | "rollback" | "scale" | "drain" | "lock",
     *   size?: number,
     * }}
     */
    let { name, size = 13 } = $props();

    // Icons drawn with strokes vs. solid fills render differently, so each
    // entry declares which mode it uses alongside its path data.
    const icons = {
        details: {
            fill: false,
            paths: ["M8 7.4v3.4", "M8 5.2h.01"],
            circle: { cx: 8, cy: 8, r: 6.25 },
        },
        logs: { fill: false, paths: ["M3 4h10M3 8h10M3 12h7"] },
        exec: { fill: false, paths: ["M3 4l3 3-3 3M8 12h5"] },
        portforward: {
            fill: false,
            paths: ["M4 8h8", "M10 5l3 3-3 3", "M6 5L3 8l3 3"],
        },
        delete: {
            fill: false,
            paths: ["M3 4.5h10M6.5 4.5V3h3v1.5", "M4.5 4.5l.7 8.5h5.6l.7-8.5"],
        },
        restart: { fill: false, paths: ["M13 7a5 5 0 1 0-1 4", "M13 3v4h-4"] },
        rollback: { fill: true, paths: ["M8 4v8L3 8z", "M13 4v8L8 8z"] },
        scale: {
            fill: false,
            paths: ["M8 2.5v11", "M5 5l3-2.5L11 5", "M5 11l3 2.5 3-2.5"],
        },
        drain: { fill: false, paths: ["M8 2v7", "M5 6l3 3 3-3", "M3 13h10"] },
        lock: {
            fill: false,
            rect: { x: 3, y: 7, width: 10, height: 7, rx: 1.5 },
            paths: ["M5.5 7V5.5a2.5 2.5 0 0 1 5 0V7"],
        },
    };

    const icon = $derived(icons[name]);
</script>

<svg
    viewBox="0 0 16 16"
    width={size}
    height={size}
    fill={icon.fill ? "currentColor" : "none"}
    stroke={icon.fill ? "none" : "currentColor"}
    stroke-width="1.5"
    stroke-linecap="round"
    stroke-linejoin="round"
>
    {#if icon.circle}
        <circle cx={icon.circle.cx} cy={icon.circle.cy} r={icon.circle.r} />
    {/if}
    {#if icon.rect}
        <rect
            x={icon.rect.x}
            y={icon.rect.y}
            width={icon.rect.width}
            height={icon.rect.height}
            rx={icon.rect.rx}
        />
    {/if}
    {#each icon.paths as d (d)}
        <path {d} />
    {/each}
</svg>
