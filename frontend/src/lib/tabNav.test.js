import { describe, it, expect } from "vitest";
import { nextTabIndex } from "./tabNav.js";

describe("nextTabIndex", () => {
    it("moves right and wraps past the end", () => {
        expect(nextTabIndex("ArrowRight", 0, 4)).toBe(1);
        expect(nextTabIndex("ArrowRight", 3, 4)).toBe(0);
    });

    it("moves left and wraps past the start", () => {
        expect(nextTabIndex("ArrowLeft", 2, 4)).toBe(1);
        expect(nextTabIndex("ArrowLeft", 0, 4)).toBe(3);
    });

    it("jumps to the ends with Home and End", () => {
        expect(nextTabIndex("Home", 2, 4)).toBe(0);
        expect(nextTabIndex("End", 1, 4)).toBe(3);
    });

    it("returns -1 for non-navigation keys", () => {
        expect(nextTabIndex("Enter", 1, 4)).toBe(-1);
        expect(nextTabIndex(" ", 1, 4)).toBe(-1);
    });

    it("returns -1 when there is no current tab or no tabs", () => {
        expect(nextTabIndex("ArrowRight", -1, 4)).toBe(-1);
        expect(nextTabIndex("ArrowRight", 0, 0)).toBe(-1);
    });
});
