// Persistence for the AWS login dialog's non-secret fields (Keycloak SAML
// URL/username/profile name) — kept in its own storage key (rather than
// going through persist.js's shared blob) because that blob is rewritten
// wholesale by clusterData's persist effect on almost every reactive
// change, which would silently clobber these fields the next time it fired.

const STORAGE_KEY = "nereida.aws-login.v1";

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
 * Reads the remembered start URL/region/Keycloak username/profile name, or
 * {} when absent, unreadable, or corrupt. Never holds a password — see
 * writeAwsLoginDefaults.
 * @returns {{ startUrl?: string, keycloakUsername?: string, keycloakProfileName?: string }}
 */
export function readAwsLoginDefaults() {
    try {
        return JSON.parse(storage()?.getItem(STORAGE_KEY) ?? "null") ?? {};
    } catch {
        return {};
    }
}

/**
 * Remembers the given fields for next time, merged into whatever's already
 * stored. A no-op when storage is unavailable. Never pass a password here —
 * it's deliberately not a field this function accepts, so a plaintext
 * password can't end up in localStorage by accident.
 * @param {{ startUrl?: string, keycloakUsername?: string, keycloakProfileName?: string }} defaults
 */
export function writeAwsLoginDefaults(defaults) {
    storage()?.setItem(
        STORAGE_KEY,
        JSON.stringify({ ...readAwsLoginDefaults(), ...defaults }),
    );
}
