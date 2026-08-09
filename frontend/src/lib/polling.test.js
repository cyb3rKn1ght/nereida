import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { createVisibilityPoll } from "./polling.js";

describe("createVisibilityPoll", () => {
    beforeEach(() => {
        vi.useFakeTimers();
        Object.defineProperty(document, "hidden", {
            configurable: true,
            get: () => hidden,
        });
    });
    afterEach(() => {
        vi.useRealTimers();
    });

    let hidden = false;
    function setHidden(value) {
        hidden = value;
        document.dispatchEvent(new Event("visibilitychange"));
    }

    it("fires on each interval while the document is visible", () => {
        hidden = false;
        const onTick = vi.fn();
        const stop = createVisibilityPoll(1000, onTick);
        vi.advanceTimersByTime(3000);
        expect(onTick).toHaveBeenCalledTimes(3);
        stop();
    });

    it("skips ticks while hidden and catches up on becoming visible", () => {
        hidden = true;
        const onTick = vi.fn();
        const stop = createVisibilityPoll(1000, onTick);

        vi.advanceTimersByTime(2000);
        expect(onTick).not.toHaveBeenCalled();

        // Returning to the foreground fires one immediate catch-up tick.
        setHidden(false);
        expect(onTick).toHaveBeenCalledTimes(1);
        stop();
    });

    it("stops ticking and detaches the listener after cleanup", () => {
        hidden = false;
        const onTick = vi.fn();
        const stop = createVisibilityPoll(1000, onTick);
        stop();
        vi.advanceTimersByTime(5000);
        setHidden(false);
        expect(onTick).not.toHaveBeenCalled();
    });
});
