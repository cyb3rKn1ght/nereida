import { describe, it, expect } from "vitest";
import { computeDiff, DIFF_CELL_CAP } from "./diff.js";

describe("computeDiff", () => {
    it("collapses identical text entirely (no changes to anchor context on)", () => {
        // The editor disables Apply when the draft is unchanged, so this only
        // documents that with zero changes there is nothing to keep in context.
        const text = "a\nb\nc";
        const out = computeDiff(text, text);
        expect(out).toEqual([{ type: "gap", text: "⋯ 3 unchanged lines" }]);
    });

    it("marks an added line", () => {
        const out = computeDiff("a\nb", "a\nx\nb");
        expect(out).toContainEqual({ type: "add", text: "x" });
        // The surrounding context is preserved as 'same'.
        expect(out).toContainEqual({ type: "same", text: "a" });
        expect(out).toContainEqual({ type: "same", text: "b" });
    });

    it("marks a deleted line", () => {
        const out = computeDiff("a\nb\nc", "a\nc");
        expect(out).toContainEqual({ type: "del", text: "b" });
    });

    it("represents a changed line as a delete plus an add", () => {
        const out = computeDiff("a\nb\nc", "a\nB\nc");
        expect(out).toContainEqual({ type: "del", text: "b" });
        expect(out).toContainEqual({ type: "add", text: "B" });
    });

    it("collapses long unchanged runs into a gap with a count", () => {
        const oldText = ["change-me", ...Array(20).fill("x")].join("\n");
        const newText = ["changed", ...Array(20).fill("x")].join("\n");
        const out = computeDiff(oldText, newText);
        const gap = out.find((l) => l.type === "gap");
        expect(gap).toBeDefined();
        // 20 unchanged lines minus the 2 context lines kept after the change.
        expect(gap.text).toBe("⋯ 18 unchanged lines");
    });

    it("keeps two lines of context around each change", () => {
        const oldText = Array.from({ length: 10 }, (_, i) => `line${i}`).join(
            "\n",
        );
        const newText = oldText.replace("line5", "LINE5");
        const out = computeDiff(oldText, newText);
        const kept = out.filter((l) => l.type === "same").map((l) => l.text);
        expect(kept).toEqual(["line3", "line4", "line6", "line7"]);
    });

    it("falls back to a line-count summary past the cell cap", () => {
        // A tiny cap forces the fallback without building a huge input.
        const out = computeDiff("a\nb\nc", "a\nb\nd", 4);
        expect(out).toEqual([
            { type: "del", text: "3 lines (original)" },
            { type: "add", text: "3 lines (edited)" },
            { type: "gap", text: "⋯ manifest too large for an inline diff" },
        ]);
    });

    it("exports a positive default cell cap", () => {
        expect(DIFF_CELL_CAP).toBeGreaterThan(0);
    });
});
