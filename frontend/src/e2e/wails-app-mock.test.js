import { describe, expect, it } from "vitest";

import * as generatedApi from "../../wailsjs/go/main/App.js";
import * as mockApi from "./wails-app-mock.js";

describe("Wails e2e mock", () => {
    it("implements every generated app binding", () => {
        const missing = Object.keys(generatedApi).filter(
            (name) => typeof mockApi[name] !== "function",
        );

        expect(missing).toEqual([]);
    });
});
