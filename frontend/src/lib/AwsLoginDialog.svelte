<script>
    // Wizard: [manage existing logins ->] Keycloak sign-in -> role -> regions
    // -> discovered clusters -> connect. Each step is a small local state
    // machine; see internal/awslogin (Go) for what's behind it.
    import { onMount, untrack } from "svelte";
    import { SvelteSet } from "svelte/reactivity";
    import Modal from "./Modal.svelte";
    import {
        AWSKeycloakLogin,
        AWSKeycloakChooseRole,
        AWSKeycloakSavedPassword,
        AWSKeycloakForgetPassword,
        AWSDiscoverClustersForKeycloak,
        AWSConnectKeycloakClusters,
        AWSDisconnectKeycloak,
        AWSListProfiles,
    } from "../../wailsjs/go/main/App";
    import {
        readAwsLoginDefaults,
        writeAwsLoginDefaults,
    } from "./awsLoginPersist.js";

    /**
     * @type {{
     *   onclose: () => void,
     *   onconnected: (contexts: import("../../wailsjs/go/models").core.ContextInfo[]) => void,
     *   session?: ReturnType<typeof import("./awsActiveSession.svelte.js").createAwsActiveSession> | null,
     * }}
     */
    let { onclose, onconnected, session = null } = $props();

    const defaults = readAwsLoginDefaults();

    // Opening with at least one already-authenticated session skips straight
    // to the "manage your logins" overview instead of a fresh sign-in form —
    // that's where "Change role"/"Logout" per session and "Sign in to
    // another profile" live. Evaluated once at mount (each open of this
    // dialog is a fresh component instance — see App.svelte's {#if
    // awsLoginOpen}), so later logins/logouts during this same open don't
    // yank the user back and forth between steps.
    const initialStep = untrack(() =>
        session?.sessions.length ? "sessions" : "keycloak",
    );

    /**
     * @type {"sessions" | "keycloak" | "keycloak-roles" | "keycloak-after-role"
     *   | "regions" | "clusters" | "connecting"}
     */
    let step = $state(initialStep);
    let startUrl = $state(defaults.startUrl ?? "");
    let error = $state("");
    let busy = $state(false);

    let loginId = "";
    // Set right before this dialog persists its session into the session
    // store instead of tearing it down on close (see connect() and
    // cleanupSession() below) — managing an already-kept session (see
    // manageSession()) starts with it true too, since closing again without
    // reconnecting shouldn't disconnect a session this dialog didn't create.
    let sessionKept = false;

    let keycloakUsername = $state(defaults.keycloakUsername ?? "");
    let keycloakPassword = $state("");
    // Whether to save keycloakPassword to the OS keyring (Keychain/Credential
    // Manager/Secret Service) after a successful sign-in. Set to true when a
    // saved password was just loaded for the current username, so the box
    // honestly reflects "yes, this is remembered" rather than looking unset.
    let keycloakRememberPassword = $state(false);
    let keycloakMFAToken = $state("");
    // The AWS profile to write credentials to, chosen up front at login time
    // (like `saml2aws login --profile`) rather than after the fact: role
    // selection then writes to it automatically, with no separate save step.
    let keycloakProfileName = $state(defaults.keycloakProfileName ?? "");
    /** @type {import("../../wailsjs/go/models").awslogin.AWSProfile[]} */
    let profiles = $state([]);
    /** @type {import("../../wailsjs/go/models").awslogin.SAMLRole[]} */
    let keycloakRoles = $state([]);
    let keycloakRoleArn = $state("");
    let keycloakWrittenProfile = $state("");

    /** Resets everything specific to one login attempt, leaving other sessions untouched. */
    function resetAttempt() {
        loginId = "";
        sessionKept = false;
        keycloakPassword = "";
        keycloakRememberPassword = false;
        keycloakMFAToken = "";
        keycloakRoles = [];
        keycloakRoleArn = "";
        keycloakWrittenProfile = "";
        discovered = [];
        discoverErrors = [];
        selectedClusters.clear();
        connectErrors = [];
        error = "";
    }

    /** Returns to the sessions overview (or the sign-in form if there are no other sessions), abandoning whatever was in progress. */
    function restart() {
        cleanupSession();
        resetAttempt();
        step = session?.sessions.length ? "sessions" : "keycloak";
    }

    /** Starts a brand-new Keycloak login without disturbing any existing session. */
    function startNewLogin() {
        resetAttempt();
        // Cleared (unlike startUrl/keycloakUsername, which stay prefilled
        // from the last sign-in as a convenience) so adding a second profile
        // never silently reuses — and overwrites — the first one's
        // ~/.aws/credentials entry. The chips below the field still offer it
        // as a one-click choice if that's genuinely what's wanted.
        keycloakProfileName = "";
        step = "keycloak";
    }

    /** Jumps straight to roleArn selection for an already-authenticated session — no re-login. */
    function manageSession(s) {
        loginId = s.loginId;
        keycloakRoles = s.roles ?? [];
        keycloakRoleArn = "";
        keycloakWrittenProfile = "";
        sessionKept = true;
        error = "";
        step = "keycloak-roles";
    }

    function logoutSession(s) {
        AWSDisconnectKeycloak(s.loginId);
        session?.remove(s.loginId);
        if (loginId === s.loginId) resetAttempt();
    }

    const REGIONS = [
        "us-east-1",
        "us-east-2",
        "us-west-1",
        "us-west-2",
        "ca-central-1",
        "eu-west-1",
        "eu-west-2",
        "eu-west-3",
        "eu-central-1",
        "eu-north-1",
        "eu-south-1",
        "ap-southeast-1",
        "ap-southeast-2",
        "ap-southeast-3",
        "ap-northeast-1",
        "ap-northeast-2",
        "ap-northeast-3",
        "ap-south-1",
        "sa-east-1",
        "af-south-1",
        "me-south-1",
    ];
    /** @type {SvelteSet<string>} */
    let selectedRegions = new SvelteSet(["us-east-1"]);
    let extraRegion = $state("");

    /** @type {import("../../wailsjs/go/models").awslogin.ClusterInfo[]} */
    let discovered = $state([]);
    /** @type {import("../../wailsjs/go/models").awslogin.RegionError[]} */
    let discoverErrors = $state([]);
    /** @type {SvelteSet<string>} keyed by clusterKey() */
    let selectedClusters = new SvelteSet();
    /** @type {import("../../wailsjs/go/models").core.ContextError[]} */
    let connectErrors = $state([]);

    // Dropping the Manager-side session after clusters have connected is
    // safe: BuildRestConfig(ForKeycloak) already captured its own credentials
    // provider/token source, which keeps refreshing independently of it.
    // sessionKept is the one exception: a Keycloak session that was handed
    // off to the active-session store (see connect()) stays alive on
    // purpose, so "Change role" can come back to it without re-authenticating.
    function cleanupSession() {
        if (sessionKept) return;
        if (loginId) AWSDisconnectKeycloak(loginId);
    }

    function close() {
        cleanupSession();
        onclose();
    }

    async function keycloakLogin() {
        const url = startUrl.trim();
        const profile = keycloakProfileName.trim();
        if (!url || !keycloakUsername.trim() || !keycloakPassword || !profile) {
            error =
                "Enter the Keycloak SAML URL, username, password and AWS profile name.";
            return;
        }
        error = "";
        busy = true;
        try {
            writeAwsLoginDefaults({
                startUrl: url,
                keycloakUsername: keycloakUsername.trim(),
                keycloakProfileName: profile,
            });
            // Whether to also save the password to the OS keyring happens
            // as part of this same call (see AWSKeycloakLogin's
            // rememberPassword parameter) — not a second call sequenced
            // here, so there's no separate save step to fail independently.
            const result = await AWSKeycloakLogin(
                url,
                keycloakUsername.trim(),
                keycloakPassword,
                keycloakMFAToken.trim(),
                keycloakRememberPassword,
            );
            loginId = result.loginId;
            keycloakRoles = result.roles ?? [];
            step = "keycloak-roles";
            // Kept as soon as the login itself succeeds, before any role is
            // chosen — the store's whole job is making the
            // just-authenticated session (and its role list) reachable from
            // "Change role" without a fresh sign-in.
            if (session) {
                session.upsert({
                    loginId,
                    label: `${keycloakUsername.trim()} · choose a role`,
                    roles: keycloakRoles,
                    activeRole: "",
                });
                sessionKept = true;
            }
            if (result.savePasswordError) {
                // Sign-in itself still succeeded — this only means
                // "Remember password" didn't stick (e.g. no Secret Service
                // daemon on Linux) — surfaced so that failure isn't silent.
                error = result.savePasswordError;
            }
        } catch (err) {
            error = String(err);
        } finally {
            busy = false;
        }
    }

    /**
     * Looks up a password saved for the current keycloakUsername (via a
     * prior "Remember password") and prefills it — called on mount (for a
     * username already remembered from a past sign-in) and whenever the
     * username field loses focus (so switching to a different saved
     * username picks up that username's own password instead).
     */
    async function loadSavedKeycloakPassword() {
        const username = keycloakUsername.trim();
        if (!username || keycloakPassword) return; // never clobber typed input
        let saved;
        try {
            saved = await AWSKeycloakSavedPassword(username);
        } catch {
            return; // best-effort; OS keyring may be unavailable (e.g. no Secret Service daemon on Linux)
        }
        // Re-check after the await: the user may have started typing (or
        // changed the username again) while this was in flight.
        if (
            saved &&
            !keycloakPassword &&
            keycloakUsername.trim() === username
        ) {
            keycloakPassword = saved;
            keycloakRememberPassword = true;
        }
    }

    /**
     * Removes the current keycloakUsername's saved password from the OS
     * keyring and clears it from the form, so nothing about it is left in
     * the keyring or in memory.
     */
    async function forgetSavedKeycloakPassword() {
        const username = keycloakUsername.trim();
        keycloakPassword = "";
        keycloakRememberPassword = false;
        if (!username) return;
        try {
            await AWSKeycloakForgetPassword(username);
        } catch (err) {
            error = String(err);
        }
    }

    /**
     * Assumes roleArn and writes the resulting credentials into
     * keycloakProfileName's ~/.aws/credentials section — both as one
     * backend call (AWSKeycloakChooseRole), the same "login writes a valid
     * session" behavior as `saml2aws login --profile <name>`, so kubectl
     * and the AWS CLI have a valid session right after sign-in with no
     * separate "save" step. The sequencing lives in Go, not here: this
     * function just reflects whatever AWSKeycloakChooseRole reports.
     * @param {string} roleArn
     */
    async function chooseKeycloakRole(roleArn) {
        error = "";
        busy = true;
        try {
            const result = await AWSKeycloakChooseRole(
                loginId,
                roleArn,
                keycloakProfileName,
            );
            keycloakRoleArn = roleArn;
            step = "keycloak-after-role";
            // If this login is already in the session store, refresh its
            // label right away — otherwise the overview would keep showing
            // the old role until (if ever) new clusters get connected under
            // the new one.
            const existing = session?.sessions.find(
                (s) => s.loginId === loginId,
            );
            if (session && existing) {
                session.upsert({
                    ...existing,
                    roles: keycloakRoles,
                    label: `${keycloakUsername} · ${roleShortName(roleArn)}`,
                    activeRole: roleArn,
                });
            }
            if (result.writeError) {
                error = result.writeError;
                keycloakWrittenProfile = "";
            } else {
                keycloakWrittenProfile = keycloakProfileName;
            }
        } catch (err) {
            error = String(err);
        } finally {
            busy = false;
        }
    }

    /** Returns to the role picker without a fresh Keycloak login. */
    function backToKeycloakRoles() {
        keycloakRoleArn = "";
        keycloakWrittenProfile = "";
        error = "";
        step = "keycloak-roles";
    }

    /** @param {string} code */
    function toggleRegion(code) {
        if (selectedRegions.has(code)) selectedRegions.delete(code);
        else selectedRegions.add(code);
    }

    function addExtraRegion() {
        const code = extraRegion.trim();
        if (!code) return;
        selectedRegions.add(code);
        extraRegion = "";
    }

    async function discoverClusters() {
        if (selectedRegions.size === 0) {
            error = "Choose at least one region.";
            return;
        }
        error = "";
        busy = true;
        try {
            const result = await AWSDiscoverClustersForKeycloak(
                loginId,
                keycloakRoleArn,
                [...selectedRegions],
            );
            discovered = result.clusters ?? [];
            discoverErrors = result.errors ?? [];
            selectedClusters.clear();
            for (const c of discovered) selectedClusters.add(clusterKey(c));
            step = "clusters";
        } catch (err) {
            error = String(err);
        } finally {
            busy = false;
        }
    }

    /** @param {{region: string, name: string}} c */
    function clusterKey(c) {
        return `${c.region}/${c.name}`;
    }

    /** @param {string} arn — the part after the last "/", for a compact label. */
    function roleShortName(arn) {
        return arn.slice(arn.lastIndexOf("/") + 1);
    }

    /** @param {{region: string, name: string}} c */
    function toggleCluster(c) {
        const key = clusterKey(c);
        if (selectedClusters.has(key)) selectedClusters.delete(key);
        else selectedClusters.add(key);
    }

    async function connect() {
        const chosen = discovered.filter((c) =>
            selectedClusters.has(clusterKey(c)),
        );
        if (chosen.length === 0) {
            error = "Choose at least one cluster.";
            return;
        }
        error = "";
        busy = true;
        step = "connecting";
        try {
            const refs = chosen.map((c) => ({
                region: c.region,
                name: c.name,
            }));
            const result = await AWSConnectKeycloakClusters(
                loginId,
                keycloakRoleArn,
                refs,
            );
            connectErrors = result.errors ?? [];
            if (result.contexts?.length) onconnected(result.contexts);
            if (connectErrors.length === 0) {
                // Hand the session off to the active-session store instead
                // of disconnecting it on close, so "Change role" can come
                // back to it later without a fresh sign-in.
                if (session) {
                    session.upsert({
                        loginId,
                        label: `${keycloakUsername} · ${roleShortName(keycloakRoleArn)}`,
                        roles: keycloakRoles,
                        activeRole: keycloakRoleArn,
                    });
                    sessionKept = true;
                }
                close();
            } else {
                // Some clusters connected, some didn't: let the user see which
                // before deciding to close.
                step = "clusters";
            }
        } catch (err) {
            error = String(err);
            step = "clusters";
        } finally {
            busy = false;
        }
    }

    // Picks up a saved password for a username already remembered from a
    // past sign-in (via localStorage — see keycloakUsername's initial
    // value). If the username field is still empty, onblur handles it once
    // the user types one in.
    onMount(loadSavedKeycloakPassword);

    onMount(async () => {
        try {
            profiles = (await AWSListProfiles()) ?? [];
        } catch {
            // best-effort convenience lookup; the profile field still
            // accepts a manually-typed name without it
        }
    });
</script>

<Modal title="Connect AWS" onclose={close}>
    <div class="wizard">
        <!-- A small "?" that shows the full explanation on hover/focus,
             so field labels can stay short instead of stacking paragraphs
             of prose under every field. -->
        {#snippet help(text)}
            <button
                type="button"
                class="help"
                data-tooltip={text}
                aria-label={text}>?</button
            >
        {/snippet}
        {#if step === "sessions"}
            <p class="hint">Signed in to AWS.</p>
            <div class="list" role="listbox" aria-label="AWS logins">
                {#each session?.sessions ?? [] as s (s.loginId)}
                    <div class="list-item session-row">
                        <span class="name">{s.label}</span>
                        <span class="session-actions">
                            <button
                                type="button"
                                class="small"
                                onclick={() => manageSession(s)}
                            >
                                Change role
                            </button>
                            <button
                                type="button"
                                class="small"
                                onclick={() => logoutSession(s)}
                            >
                                Logout
                            </button>
                        </span>
                    </div>
                {:else}
                    <div class="empty">Not signed in to anything yet.</div>
                {/each}
            </div>
            <div class="actions">
                <button class="ghost" onclick={close}>Close</button>
                <button class="primary" onclick={startNewLogin}>
                    + Sign in to another profile
                </button>
            </div>
        {:else if step === "keycloak"}
            <label>
                Keycloak SAML URL
                <input
                    type="text"
                    placeholder="https://keycloak.example.com/realms/master/protocol/saml/clients/amazon-aws"
                    bind:value={startUrl}
                    disabled={busy}
                />
            </label>
            <label>
                Username
                <input
                    type="text"
                    bind:value={keycloakUsername}
                    disabled={busy}
                    onblur={loadSavedKeycloakPassword}
                />
            </label>
            <label>
                Password
                <input
                    type="password"
                    bind:value={keycloakPassword}
                    disabled={busy}
                />
            </label>
            <div class="checkbox-row">
                <label>
                    <input
                        type="checkbox"
                        bind:checked={keycloakRememberPassword}
                        disabled={busy}
                    />
                    Remember password
                </label>
                {@render help(
                    "Stored in your OS keychain/credential manager (Keychain on macOS, Credential Manager on Windows, Secret Service on Linux)",
                )}
            </div>
            {#if keycloakRememberPassword}
                <button
                    type="button"
                    class="ghost small"
                    onclick={forgetSavedKeycloakPassword}
                    disabled={busy}
                >
                    Forget saved password
                </button>
            {/if}
            <label>
                MFA / TOTP code
                <input
                    type="text"
                    placeholder="Leave blank if not applicable"
                    bind:value={keycloakMFAToken}
                    disabled={busy}
                />
            </label>
            <div class="field">
                <span class="label-row">
                    <label for="keycloak-profile-name"
                        >AWS profile to write credentials to</label
                    >
                    {@render help(
                        `Once you've picked a role, credentials get written to this profile in ~/.aws/credentials automatically — the same as running saml2aws login with --profile ${keycloakProfileName || "<name>"} — so kubectl and the AWS CLI have a valid session right away.`,
                    )}
                </span>
                <input
                    id="keycloak-profile-name"
                    type="text"
                    placeholder="e.g. saml2aws-prod"
                    bind:value={keycloakProfileName}
                    disabled={busy}
                />
            </div>
            {#if profiles.length > 0}
                <div class="detected">
                    <span class="hint small">Found in ~/.aws:</span>
                    {#each profiles as p (p.name)}
                        <button
                            type="button"
                            class="detected-item"
                            onclick={() => (keycloakProfileName = p.name)}
                        >
                            {p.name}
                        </button>
                    {/each}
                </div>
            {/if}
            {#if error}<div class="dialog-error">{error}</div>{/if}
            <div class="actions">
                <button
                    class="ghost"
                    onclick={() =>
                        session?.sessions.length
                            ? (step = "sessions")
                            : close()}
                >
                    {session?.sessions.length ? "‹ Back" : "Cancel"}
                </button>
                <button
                    class="primary"
                    onclick={keycloakLogin}
                    disabled={busy ||
                        !startUrl.trim() ||
                        !keycloakUsername.trim() ||
                        !keycloakPassword ||
                        !keycloakProfileName.trim()}
                >
                    {busy ? "Signing in…" : "Sign in"}
                </button>
            </div>
        {:else if step === "keycloak-roles"}
            <p class="hint">Choose which AWS role to use.</p>
            <div class="list" role="listbox" aria-label="AWS roles">
                {#each keycloakRoles as r (r.roleArn)}
                    <button
                        type="button"
                        class="list-item"
                        onclick={() => chooseKeycloakRole(r.roleArn)}
                        disabled={busy}
                    >
                        <span class="name">{r.roleArn}</span>
                    </button>
                {:else}
                    <div class="empty">
                        No AWS roles were granted by this sign-in.
                    </div>
                {/each}
            </div>
            {#if error}<div class="dialog-error">{error}</div>{/if}
            <div class="actions">
                <button class="ghost" onclick={restart}>Start over</button>
            </div>
        {:else if step === "keycloak-after-role"}
            <p class="hint">
                Role assumed. What do you want to do with these credentials?
            </p>
            <div class="mode-choices">
                <button
                    type="button"
                    class="mode-choice"
                    onclick={() => (step = "regions")}
                >
                    <span class="name">Connect a cluster in this app</span>
                    <span class="sub"
                        >Search AWS regions for EKS clusters and browse them
                        right here.</span
                    >
                </button>
            </div>
            {#if keycloakWrittenProfile}
                <div class="dialog-success">
                    Wrote credentials to profile "{keycloakWrittenProfile}".
                    kubectl and other tools using that profile will pick them up
                    immediately.
                </div>
            {/if}
            {#if error}<div class="dialog-error">{error}</div>{/if}
            <div class="actions">
                <button class="ghost" onclick={backToKeycloakRoles}
                    >‹ Choose a different role</button
                >
                <button class="ghost" onclick={close}>Done</button>
            </div>
        {:else if step === "regions"}
            <p class="hint">Which regions should we search for EKS clusters?</p>
            <div class="region-grid">
                {#each REGIONS as code (code)}
                    <label class="region">
                        <input
                            type="checkbox"
                            checked={selectedRegions.has(code)}
                            onchange={() => toggleRegion(code)}
                        />
                        {code}
                    </label>
                {/each}
            </div>
            <div class="extra-region">
                <input
                    type="text"
                    placeholder="Other region code (e.g. us-gov-west-1)"
                    bind:value={extraRegion}
                    onkeydown={(e) => e.key === "Enter" && addExtraRegion()}
                />
                <button class="ghost" onclick={addExtraRegion}>Add</button>
            </div>
            {#if error}<div class="dialog-error">{error}</div>{/if}
            <div class="actions">
                <button class="ghost" onclick={restart}>Start over</button>
                <button
                    class="primary"
                    onclick={discoverClusters}
                    disabled={busy}
                >
                    {busy ? "Searching…" : "Find clusters"}
                </button>
            </div>
        {:else if step === "clusters" || step === "connecting"}
            <p class="hint">Choose the clusters to connect.</p>
            {#if discoverErrors.length}
                <div class="dialog-warning">
                    Couldn't search: {discoverErrors
                        .map((e) => `${e.region} (${e.error})`)
                        .join(", ")}
                </div>
            {/if}
            <div class="list" role="listbox" aria-label="Discovered clusters">
                {#each discovered as c (clusterKey(c))}
                    <label class="list-item cluster">
                        <input
                            type="checkbox"
                            checked={selectedClusters.has(clusterKey(c))}
                            onchange={() => toggleCluster(c)}
                        />
                        <span class="name">{c.name}</span>
                        <span class="sub">{c.region} · {c.status}</span>
                    </label>
                {:else}
                    <div class="empty">
                        No clusters found in the selected regions.
                    </div>
                {/each}
            </div>
            {#if connectErrors.length}
                <div class="dialog-warning">
                    Some clusters didn't connect: {connectErrors
                        .map((e) => `${e.context} (${e.error})`)
                        .join(", ")}
                </div>
            {/if}
            {#if error}<div class="dialog-error">{error}</div>{/if}
            <div class="actions">
                <button class="ghost" onclick={restart} disabled={busy}
                    >Start over</button
                >
                {#if connectErrors.length}
                    <button class="ghost" onclick={close}>Close</button>
                {/if}
                <button
                    class="primary"
                    onclick={connect}
                    disabled={busy || discovered.length === 0}
                >
                    {busy ? "Connecting…" : "Connect"}
                </button>
            </div>
        {/if}
    </div>
</Modal>

<style>
    .wizard {
        padding: 16px;
        display: flex;
        flex-direction: column;
        gap: 14px;
        overflow-y: auto;
    }
    .hint {
        margin: 0;
        color: var(--text-soft);
        font-size: 0.82rem;
        line-height: 1.5;
    }
    .hint.small {
        font-size: 0.76rem;
    }
    .detected {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: 6px;
        margin-top: -6px;
    }
    .detected-item {
        padding: 3px 10px;
        background: var(--surface-2);
        border: 1px solid var(--border-2);
        border-radius: 999px;
        color: var(--text);
        font-family: inherit;
        font-size: 0.76rem;
        cursor: pointer;
    }
    .detected-item:hover {
        border-color: var(--accent-strong);
    }
    label {
        display: flex;
        flex-direction: column;
        gap: 6px;
        font-size: 0.8rem;
        color: var(--text-soft);
    }
    .checkbox-row {
        display: flex;
        align-items: center;
        gap: 6px;
    }
    .checkbox-row label {
        flex-direction: row;
        align-items: center;
        gap: 6px;
        cursor: pointer;
    }
    .field {
        display: flex;
        flex-direction: column;
        gap: 6px;
        font-size: 0.8rem;
        color: var(--text-soft);
    }
    .label-row {
        display: flex;
        align-items: center;
        gap: 4px;
    }
    .help {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        width: 14px;
        height: 14px;
        padding: 0;
        flex: none;
        border-radius: 50%;
        background: var(--surface-2);
        border: 1px solid var(--border-2);
        color: var(--text-dim);
        font-size: 0.66rem;
        line-height: 1;
        cursor: help;
        position: relative;
    }
    .help::after {
        content: attr(data-tooltip);
        position: absolute;
        top: calc(100% + 8px);
        left: 0;
        z-index: 20;
        max-width: 280px;
        width: max-content;
        padding: 6px 8px;
        border: 1px solid var(--border-2);
        border-radius: 6px;
        background: var(--bg-raised);
        color: var(--text);
        box-shadow: 0 8px 22px rgba(0, 0, 0, 0.35);
        font-size: 0.72rem;
        line-height: 1.25;
        font-weight: 400;
        text-align: left;
        opacity: 0;
        pointer-events: none;
        transform: translateY(-2px);
        transition:
            opacity 60ms ease 80ms,
            transform 60ms ease 80ms;
        white-space: normal;
    }
    .help:hover::after,
    .help:focus-visible::after {
        opacity: 1;
        transform: translateY(0);
    }
    input[type="text"],
    input[type="password"] {
        background: var(--surface);
        border: 1px solid var(--border-2);
        border-radius: 6px;
        padding: 8px 10px;
        color: var(--text);
        font-family: inherit;
        font-size: 0.9rem;
        width: 100%;
        box-sizing: border-box;
    }
    .mode-choices {
        display: flex;
        flex-direction: column;
        gap: 10px;
    }
    .mode-choice {
        display: flex;
        flex-direction: column;
        align-items: flex-start;
        gap: 4px;
        padding: 12px 14px;
        background: var(--surface);
        border: 1px solid var(--border-2);
        border-radius: 8px;
        color: var(--text);
        font-family: inherit;
        text-align: left;
        cursor: pointer;
    }
    .mode-choice:hover {
        border-color: var(--accent-strong);
        background: var(--surface-2);
    }
    .mode-choice .name {
        font-weight: 600;
        color: var(--text-bright);
        font-size: 0.88rem;
    }
    .mode-choice .sub {
        color: var(--text-dim);
        font-size: 0.78rem;
        line-height: 1.4;
    }
    .list {
        display: flex;
        flex-direction: column;
        gap: 6px;
        max-height: 220px;
        overflow-y: auto;
        border: 1px solid var(--border-2);
        border-radius: 8px;
        padding: 6px;
    }
    .list-item {
        display: flex;
        align-items: center;
        gap: 8px;
        padding: 8px 10px;
        border-radius: 6px;
        border: 1px solid transparent;
        background: transparent;
        color: var(--text);
        font-family: inherit;
        text-align: left;
        cursor: pointer;
    }
    .list-item:hover {
        background: var(--surface-2);
    }
    .list-item .name {
        font-weight: 600;
        color: var(--text-bright);
    }
    .list-item .sub {
        margin-left: auto;
        color: var(--text-dim);
        font-size: 0.76rem;
    }
    .list-item.cluster {
        cursor: default;
    }
    .list-item.session-row {
        cursor: default;
    }
    .session-actions {
        display: flex;
        flex: none;
        gap: 6px;
        margin-left: auto;
    }
    .empty {
        padding: 10px;
        color: var(--text-muted);
        font-size: 0.82rem;
    }
    .region-grid {
        display: grid;
        grid-template-columns: repeat(auto-fill, minmax(120px, 1fr));
        gap: 8px 12px;
        font-size: 0.8rem;
        color: var(--text-soft);
    }
    .region {
        display: flex;
        align-items: center;
        gap: 6px;
        cursor: pointer;
    }
    .extra-region {
        display: flex;
        gap: 8px;
    }
    .actions {
        display: flex;
        justify-content: flex-end;
        gap: 8px;
        margin-top: auto;
    }
    button {
        padding: 6px 14px;
        background: var(--surface-2);
        border: 1px solid var(--border-2);
        border-radius: 6px;
        color: var(--text);
        font-family: inherit;
        font-size: 0.82rem;
        cursor: pointer;
        transition: background 0.15s;
    }
    button:hover:not(:disabled) {
        background: var(--border-2);
    }
    button:disabled {
        opacity: 0.5;
        cursor: not-allowed;
    }
    .actions .primary {
        background: var(--accent-stronger);
        border-color: var(--accent-strong);
    }
    button.small {
        align-self: flex-start;
        padding: 3px 10px;
        font-size: 0.76rem;
    }
    .actions .primary:hover:not(:disabled) {
        background: var(--accent-strong);
    }
    .dialog-error,
    .dialog-warning,
    .dialog-success {
        padding: 8px 10px;
        border-radius: 6px;
        font-size: 0.78rem;
        line-height: 1.4;
        word-break: break-word;
    }
    .dialog-error {
        background: var(--danger-bg);
        border: 1px solid var(--danger-border);
        color: var(--danger);
    }
    .dialog-warning {
        background: var(--surface-2);
        border: 1px solid var(--border-2);
        color: var(--text-soft);
    }
    .dialog-success {
        background: var(--ok-bg);
        border: 1px solid var(--ok);
        color: var(--ok);
    }
</style>
