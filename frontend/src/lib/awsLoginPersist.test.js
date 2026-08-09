import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
    readAwsLoginDefaults,
    writeAwsLoginDefaults,
} from "./awsLoginPersist.js";

const KEY = "nereida.aws-login.v1";

/** A minimal in-memory localStorage stand-in. */
function fakeStorage() {
    const map = new Map();
    return {
        getItem: (k) => (map.has(k) ? map.get(k) : null),
        setItem: (k, v) => map.set(k, String(v)),
        removeItem: (k) => map.delete(k),
        _map: map,
    };
}

describe("awsLoginPersist", () => {
    let store;
    beforeEach(() => {
        store = fakeStorage();
        vi.stubGlobal("window", { localStorage: store });
    });
    afterEach(() => {
        vi.unstubAllGlobals();
    });

    it("round-trips the Keycloak SAML URL and username through storage", () => {
        const defaults = {
            startUrl: "https://keycloak.example.com/saml",
            keycloakUsername: "alice",
        };
        writeAwsLoginDefaults(defaults);
        expect(JSON.parse(store.getItem(KEY))).toEqual(defaults);
        expect(readAwsLoginDefaults()).toEqual(defaults);
    });

    it("merges a write into what's already stored, rather than replacing it", () => {
        writeAwsLoginDefaults({
            startUrl: "https://keycloak.example.com/saml",
            keycloakUsername: "alice",
        });
        writeAwsLoginDefaults({ keycloakProfileName: "saml2aws-prod" });
        expect(readAwsLoginDefaults()).toEqual({
            startUrl: "https://keycloak.example.com/saml",
            keycloakUsername: "alice",
            keycloakProfileName: "saml2aws-prod",
        });
    });

    it("returns {} when nothing is stored", () => {
        expect(readAwsLoginDefaults()).toEqual({});
    });

    it("returns {} on corrupt JSON instead of throwing", () => {
        store.setItem(KEY, "{not json");
        expect(readAwsLoginDefaults()).toEqual({});
    });

    it("survives storage access throwing (privacy mode)", () => {
        vi.stubGlobal("window", {
            get localStorage() {
                throw new Error("blocked");
            },
        });
        expect(readAwsLoginDefaults()).toEqual({});
        expect(() =>
            writeAwsLoginDefaults({ startUrl: "x", keycloakUsername: "y" }),
        ).not.toThrow();
    });
});
