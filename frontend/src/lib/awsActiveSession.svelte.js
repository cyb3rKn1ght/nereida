// Tracks every Keycloak login session that's still "live" on the backend
// after AwsLoginDialog closes, so App.svelte's "Auth" button can reopen the
// dialog straight at a "manage your logins" screen — with per-session
// "Change role"/"Logout" actions plus a way to sign in to another profile —
// instead of only ever being able to start a brand new sign-in.
//
// Deliberately a list, not a single slot: a user can be signed into more
// than one profile at once (e.g. "dev" and "prod"), each independently
// switchable/logoutable. Clusters already connected under a given session
// keep working regardless of what happens to this list afterward — their
// credentials were captured independently at connect time (see
// internal/awslogin/keycloak_session.go) — this is only a convenience
// pointer for the dialog. Not persisted to localStorage: it's only ever as
// valid as the backend Manager sessions it names, and those are
// process-lifetime too, so there's nothing to restore across an app restart.

/**
 * @typedef {{
 *   loginId: string,
 *   label: string,
 *   roles?: import("../../wailsjs/go/models").awslogin.SAMLRole[],
 *   activeRole?: string,
 * }} AwsActiveSession
 */

export function createAwsActiveSession() {
    /** @type {AwsActiveSession[]} */
    let sessions = $state([]);

    return {
        get sessions() {
            return sessions;
        },
        /** Inserts session, or replaces the existing entry with the same loginId. */
        upsert(session) {
            const i = sessions.findIndex((s) => s.loginId === session.loginId);
            sessions =
                i === -1
                    ? [...sessions, session]
                    : sessions.map((s, idx) => (idx === i ? session : s));
        },
        remove(loginId) {
            sessions = sessions.filter((s) => s.loginId !== loginId);
        },
    };
}
