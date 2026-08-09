import {
    cleanup,
    fireEvent,
    render,
    screen,
    waitFor,
} from "@testing-library/svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import AwsLoginDialog from "./AwsLoginDialog.svelte";

const wailsApi = vi.hoisted(() => ({
    AWSKeycloakLogin: vi.fn(),
    AWSKeycloakChooseRole: vi.fn(),
    AWSKeycloakSavedPassword: vi.fn(),
    AWSKeycloakForgetPassword: vi.fn(),
    AWSDiscoverClustersForKeycloak: vi.fn(),
    AWSConnectKeycloakClusters: vi.fn(),
    AWSDisconnectKeycloak: vi.fn(),
}));

vi.mock("../../wailsjs/go/main/App", () => wailsApi);

beforeEach(() => {
    window.localStorage.clear();
    wailsApi.AWSKeycloakLogin.mockResolvedValue({
        loginId: "keycloak-login-1",
        roles: [
            {
                roleArn: "arn:aws:iam::333333333333:role/Admin",
                principalArn:
                    "arn:aws:iam::333333333333:saml-provider/Keycloak",
            },
            {
                roleArn: "arn:aws:iam::333333333333:role/ReadOnly",
                principalArn:
                    "arn:aws:iam::333333333333:saml-provider/Keycloak",
            },
        ],
    });
    wailsApi.AWSKeycloakChooseRole.mockResolvedValue({});
    wailsApi.AWSKeycloakSavedPassword.mockResolvedValue("");
    wailsApi.AWSKeycloakForgetPassword.mockResolvedValue(undefined);
    wailsApi.AWSDiscoverClustersForKeycloak.mockResolvedValue({
        clusters: [
            {
                accountId: "333333333333",
                region: "us-east-1",
                name: "keycloak-cluster",
                arn: "arn:aws:eks:us-east-1:333333333333:cluster/keycloak-cluster",
                status: "ACTIVE",
            },
        ],
        errors: [],
    });
    wailsApi.AWSConnectKeycloakClusters.mockResolvedValue({
        contexts: [
            {
                name: "aws-keycloak:arn:aws:iam::333333333333:role/Admin:us-east-1:keycloak-cluster",
                cluster: "keycloak-cluster",
            },
        ],
        errors: [],
    });
});

afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

/** Fills the Keycloak sign-in form's required fields. */
async function fillKeycloakForm({
    url = "https://keycloak.example.com/saml",
    username = "alice",
    password = "hunter2",
    profile = "saml2aws-prod",
} = {}) {
    await fireEvent.input(screen.getByLabelText("Keycloak SAML URL"), {
        target: { value: url },
    });
    await fireEvent.input(screen.getByLabelText("Username"), {
        target: { value: username },
    });
    await fireEvent.input(screen.getByLabelText("Password"), {
        target: { value: password },
    });
    await fireEvent.input(
        screen.getByLabelText("AWS profile to write credentials to"),
        { target: { value: profile } },
    );
}

/** A minimal stand-in for awsActiveSession.svelte.js's store, for tests. */
function fakeSession(initialSessions = []) {
    const session = {
        sessions: initialSessions,
        upsert: vi.fn(),
        remove: vi.fn(),
    };
    session.upsert.mockImplementation((s) => {
        const i = session.sessions.findIndex((x) => x.loginId === s.loginId);
        session.sessions =
            i === -1
                ? [...session.sessions, s]
                : session.sessions.map((x, idx) => (idx === i ? s : x));
    });
    session.remove.mockImplementation((loginId) => {
        session.sessions = session.sessions.filter(
            (s) => s.loginId !== loginId,
        );
    });
    return session;
}

describe("AwsLoginDialog", () => {
    it("opens straight on the Keycloak sign-in form and lets Cancel close it", async () => {
        const onclose = vi.fn();
        render(AwsLoginDialog, { onclose, onconnected: vi.fn() });

        expect(screen.getByLabelText("Username")).toBeInTheDocument();

        await fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
        expect(onclose).toHaveBeenCalled();
    });

    it("connects to a cluster via native Keycloak login", async () => {
        const onclose = vi.fn();
        const onconnected = vi.fn();
        render(AwsLoginDialog, { onclose, onconnected });

        await fillKeycloakForm();
        await fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
        await waitFor(() =>
            expect(wailsApi.AWSKeycloakLogin).toHaveBeenCalledWith(
                "https://keycloak.example.com/saml",
                "alice",
                "hunter2",
                "",
                false,
            ),
        );

        await fireEvent.click(
            await screen.findByText("arn:aws:iam::333333333333:role/Admin"),
        );
        // Choosing a role assumes it and writes its credentials to the
        // profile named at sign-in as one backend call — no separate save
        // step — the same as `saml2aws login --profile saml2aws-prod`.
        await waitFor(() =>
            expect(wailsApi.AWSKeycloakChooseRole).toHaveBeenCalledWith(
                "keycloak-login-1",
                "arn:aws:iam::333333333333:role/Admin",
                "saml2aws-prod",
            ),
        );

        await fireEvent.click(
            await screen.findByRole("button", {
                name: /Connect a cluster in this app/,
            }),
        );
        await fireEvent.click(
            screen.getByRole("button", { name: "Find clusters" }),
        );
        await waitFor(() =>
            expect(
                wailsApi.AWSDiscoverClustersForKeycloak,
            ).toHaveBeenCalledWith(
                "keycloak-login-1",
                "arn:aws:iam::333333333333:role/Admin",
                expect.arrayContaining(["us-east-1"]),
            ),
        );
        expect(await screen.findByText("keycloak-cluster")).toBeInTheDocument();

        await fireEvent.click(screen.getByRole("button", { name: "Connect" }));
        await waitFor(() =>
            expect(wailsApi.AWSConnectKeycloakClusters).toHaveBeenCalledWith(
                "keycloak-login-1",
                "arn:aws:iam::333333333333:role/Admin",
                [{ region: "us-east-1", name: "keycloak-cluster" }],
            ),
        );
        await waitFor(() =>
            expect(onconnected).toHaveBeenCalledWith([
                {
                    name: "aws-keycloak:arn:aws:iam::333333333333:role/Admin:us-east-1:keycloak-cluster",
                    cluster: "keycloak-cluster",
                },
            ]),
        );
        expect(onclose).toHaveBeenCalled();
        expect(wailsApi.AWSDisconnectKeycloak).toHaveBeenCalledWith(
            "keycloak-login-1",
        );
    });

    it("passes the TOTP code through when supplied", async () => {
        render(AwsLoginDialog, { onclose: vi.fn(), onconnected: vi.fn() });

        await fillKeycloakForm();
        await fireEvent.input(screen.getByLabelText("MFA / TOTP code"), {
            target: { value: "654321" },
        });
        await fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

        await waitFor(() =>
            expect(wailsApi.AWSKeycloakLogin).toHaveBeenCalledWith(
                "https://keycloak.example.com/saml",
                "alice",
                "hunter2",
                "654321",
                false,
            ),
        );
    });

    it("shows an error and stays on the Keycloak form when login fails", async () => {
        wailsApi.AWSKeycloakLogin.mockRejectedValue(
            new Error(
                "keycloak rejected the login: Invalid username or password.",
            ),
        );
        render(AwsLoginDialog, { onclose: vi.fn(), onconnected: vi.fn() });

        await fillKeycloakForm({ password: "wrong" });
        await fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

        expect(
            await screen.findByText(/Invalid username or password/),
        ).toBeInTheDocument();
        expect(screen.getByLabelText("Username")).toBeInTheDocument();
    });

    it("shows an error and stays on the role picker when choosing a role fails", async () => {
        wailsApi.AWSKeycloakChooseRole.mockRejectedValue(
            new Error(
                "assume role arn:aws:iam::333333333333:role/Admin: access denied",
            ),
        );
        render(AwsLoginDialog, { onclose: vi.fn(), onconnected: vi.fn() });

        await fillKeycloakForm();
        await fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
        await fireEvent.click(
            await screen.findByText("arn:aws:iam::333333333333:role/Admin"),
        );

        expect(await screen.findByText(/access denied/)).toBeInTheDocument();
        expect(
            screen.getByText("arn:aws:iam::333333333333:role/ReadOnly"),
        ).toBeInTheDocument();
    });

    it("cancels the Keycloak login when closed from the role picker", async () => {
        const onclose = vi.fn();
        render(AwsLoginDialog, { onclose, onconnected: vi.fn() });

        await fillKeycloakForm();
        await fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
        await screen.findByText("arn:aws:iam::333333333333:role/Admin");

        await fireEvent.click(
            screen.getByRole("button", { name: "Start over" }),
        );
        expect(wailsApi.AWSDisconnectKeycloak).toHaveBeenCalledWith(
            "keycloak-login-1",
        );
        expect(onclose).not.toHaveBeenCalled();
        expect(screen.getByLabelText("Username")).toBeInTheDocument();
    });

    it("passes Remember password through to AWSKeycloakLogin as one call, not a separate save step", async () => {
        render(AwsLoginDialog, { onclose: vi.fn(), onconnected: vi.fn() });

        await fillKeycloakForm();
        await fireEvent.click(screen.getByLabelText("Remember password"));
        await fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

        await waitFor(() =>
            expect(wailsApi.AWSKeycloakLogin).toHaveBeenCalledWith(
                "https://keycloak.example.com/saml",
                "alice",
                "hunter2",
                "",
                true,
            ),
        );
    });

    it("leaves Remember password false by default", async () => {
        render(AwsLoginDialog, { onclose: vi.fn(), onconnected: vi.fn() });

        await fillKeycloakForm();
        await fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

        await waitFor(() =>
            expect(wailsApi.AWSKeycloakLogin).toHaveBeenCalledWith(
                "https://keycloak.example.com/saml",
                "alice",
                "hunter2",
                "",
                false,
            ),
        );
    });

    it("surfaces (without blocking sign-in) a keyring error saving the password", async () => {
        wailsApi.AWSKeycloakLogin.mockResolvedValue({
            loginId: "keycloak-login-1",
            roles: [
                {
                    roleArn: "arn:aws:iam::333333333333:role/Admin",
                    principalArn:
                        "arn:aws:iam::333333333333:saml-provider/Keycloak",
                },
            ],
            savePasswordError:
                "save password to OS keyring: couldn't determine address of session bus (no keyring/Secret Service daemon running or reachable — install and start one, e.g. gnome-keyring or kwallet, or set DBUS_SESSION_BUS_ADDRESS if running headless)",
        });
        render(AwsLoginDialog, { onclose: vi.fn(), onconnected: vi.fn() });

        await fillKeycloakForm();
        await fireEvent.click(screen.getByLabelText("Remember password"));
        await fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

        // Sign-in itself still succeeds and moves on to the role picker...
        await screen.findByText("arn:aws:iam::333333333333:role/Admin");
        // ...but the keyring failure is still visible, not swallowed.
        expect(
            await screen.findByText(/Secret Service daemon/),
        ).toBeInTheDocument();
    });

    it("prefills a saved password and checks Remember password when the username field loses focus", async () => {
        wailsApi.AWSKeycloakSavedPassword.mockResolvedValue("saved-pass");
        render(AwsLoginDialog, { onclose: vi.fn(), onconnected: vi.fn() });

        const usernameField = screen.getByLabelText("Username");
        await fireEvent.input(usernameField, { target: { value: "alice" } });
        await fireEvent.blur(usernameField);

        await waitFor(() =>
            expect(wailsApi.AWSKeycloakSavedPassword).toHaveBeenCalledWith(
                "alice",
            ),
        );
        expect(screen.getByLabelText("Password")).toHaveValue("saved-pass");
        expect(screen.getByLabelText("Remember password")).toBeChecked();
    });

    it("does not clobber a password typed while the saved-password lookup is still in flight", async () => {
        let resolveSaved;
        wailsApi.AWSKeycloakSavedPassword.mockImplementation(
            () => new Promise((resolve) => (resolveSaved = resolve)),
        );
        render(AwsLoginDialog, { onclose: vi.fn(), onconnected: vi.fn() });

        const usernameField = screen.getByLabelText("Username");
        await fireEvent.input(usernameField, { target: { value: "alice" } });
        await fireEvent.blur(usernameField);
        await waitFor(() =>
            expect(wailsApi.AWSKeycloakSavedPassword).toHaveBeenCalledWith(
                "alice",
            ),
        );

        // The user starts typing before the lookup resolves.
        await fireEvent.input(screen.getByLabelText("Password"), {
            target: { value: "typed-pass" },
        });
        resolveSaved("saved-pass");
        await Promise.resolve();

        expect(screen.getByLabelText("Password")).toHaveValue("typed-pass");
    });

    it("forgets a saved password: clears the field, unchecks Remember password, and deletes it from the keyring", async () => {
        wailsApi.AWSKeycloakSavedPassword.mockResolvedValue("saved-pass");
        render(AwsLoginDialog, { onclose: vi.fn(), onconnected: vi.fn() });

        const usernameField = screen.getByLabelText("Username");
        await fireEvent.input(usernameField, { target: { value: "alice" } });
        await fireEvent.blur(usernameField);
        await waitFor(() =>
            expect(screen.getByLabelText("Password")).toHaveValue("saved-pass"),
        );

        await fireEvent.click(
            screen.getByRole("button", { name: "Forget saved password" }),
        );

        expect(wailsApi.AWSKeycloakForgetPassword).toHaveBeenCalledWith(
            "alice",
        );
        expect(screen.getByLabelText("Password")).toHaveValue("");
        expect(screen.getByLabelText("Remember password")).not.toBeChecked();
        expect(
            screen.queryByRole("button", { name: "Forget saved password" }),
        ).not.toBeInTheDocument();
    });

    /** Signs in via Keycloak and picks the Admin role, landing on the after-role step. */
    async function signInAndChooseKeycloakRole() {
        await fillKeycloakForm();
        await fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
        await fireEvent.click(
            await screen.findByText("arn:aws:iam::333333333333:role/Admin"),
        );
        await waitFor(() =>
            expect(wailsApi.AWSKeycloakChooseRole).toHaveBeenCalled(),
        );
    }

    it("writes Keycloak credentials to the profile named at sign-in, automatically", async () => {
        render(AwsLoginDialog, { onclose: vi.fn(), onconnected: vi.fn() });
        await signInAndChooseKeycloakRole();

        // No separate "save" click needed and no separate write call from
        // the frontend — AWSKeycloakChooseRole assumes the role and writes
        // its credentials to the named profile as one backend operation.
        expect(wailsApi.AWSKeycloakChooseRole).toHaveBeenCalledWith(
            "keycloak-login-1",
            "arn:aws:iam::333333333333:role/Admin",
            "saml2aws-prod",
        );
        expect(
            await screen.findByText(/Wrote credentials to profile/),
        ).toBeInTheDocument();
        expect(screen.getByText(/saml2aws-prod/)).toBeInTheDocument();
    });

    it("shows an error when the backend fails to write credentials, with no separate retry action", async () => {
        wailsApi.AWSKeycloakChooseRole.mockResolvedValue({
            writeError: "permission denied",
        });
        render(AwsLoginDialog, { onclose: vi.fn(), onconnected: vi.fn() });
        await signInAndChooseKeycloakRole();

        expect(
            await screen.findByText(/permission denied/),
        ).toBeInTheDocument();
        expect(
            screen.queryByText(/Wrote credentials to profile/),
        ).not.toBeInTheDocument();
        // No manual "write"/"retry" button — the only way back to a working
        // write is through the normal flow (choosing a role again), same as
        // rerunning `saml2aws login` after a failure.
        expect(
            screen.queryByRole("button", { name: /writ/i }),
        ).not.toBeInTheDocument();

        wailsApi.AWSKeycloakChooseRole.mockResolvedValue({});
        await fireEvent.click(
            screen.getByRole("button", { name: "‹ Choose a different role" }),
        );
        await fireEvent.click(
            await screen.findByText("arn:aws:iam::333333333333:role/Admin"),
        );

        expect(
            await screen.findByText(/Wrote credentials to profile/),
        ).toBeInTheDocument();
    });

    it("can still connect a cluster in-app from the after-role step", async () => {
        render(AwsLoginDialog, { onclose: vi.fn(), onconnected: vi.fn() });
        await signInAndChooseKeycloakRole();

        await fireEvent.click(
            screen.getByRole("button", {
                name: /Connect a cluster in this app/,
            }),
        );
        expect(
            screen.getByRole("button", { name: "Find clusters" }),
        ).toBeInTheDocument();
    });

    it("‹ Choose a different role goes back without a fresh login", async () => {
        render(AwsLoginDialog, { onclose: vi.fn(), onconnected: vi.fn() });
        await signInAndChooseKeycloakRole();

        await fireEvent.click(
            screen.getByRole("button", { name: "‹ Choose a different role" }),
        );

        expect(
            await screen.findByText("arn:aws:iam::333333333333:role/Admin"),
        ).toBeInTheDocument();
        // Going back to the role picker must not trigger a fresh Keycloak login.
        expect(wailsApi.AWSKeycloakLogin).toHaveBeenCalledTimes(1);
    });

    it("Done from the after-role step disconnects the Keycloak session", async () => {
        const onclose = vi.fn();
        render(AwsLoginDialog, { onclose, onconnected: vi.fn() });
        await signInAndChooseKeycloakRole();

        await fireEvent.click(screen.getByRole("button", { name: "Done" }));

        expect(wailsApi.AWSDisconnectKeycloak).toHaveBeenCalledWith(
            "keycloak-login-1",
        );
        expect(onclose).toHaveBeenCalled();
    });

    it("makes the session switchable as soon as Keycloak login succeeds, before choosing a role or connecting anything", async () => {
        const session = fakeSession();
        render(AwsLoginDialog, {
            onclose: vi.fn(),
            onconnected: vi.fn(),
            session,
        });
        await fillKeycloakForm();
        await fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

        // Landed on the role picker (the old "rechoosing" screen) — the
        // session should already be live in the store at this point, not
        // only after connecting an in-app cluster.
        await screen.findByText("arn:aws:iam::333333333333:role/Admin");
        expect(session.upsert).toHaveBeenCalledWith(
            expect.objectContaining({
                loginId: "keycloak-login-1",
                activeRole: "",
            }),
        );
    });

    it("hands a successful Keycloak connect off to the session store instead of disconnecting", async () => {
        const session = fakeSession();
        render(AwsLoginDialog, {
            onclose: vi.fn(),
            onconnected: vi.fn(),
            session,
        });
        await signInAndChooseKeycloakRole();

        await fireEvent.click(
            screen.getByRole("button", {
                name: /Connect a cluster in this app/,
            }),
        );
        await fireEvent.click(
            screen.getByRole("button", { name: "Find clusters" }),
        );
        expect(await screen.findByText("keycloak-cluster")).toBeInTheDocument();
        await fireEvent.click(screen.getByRole("button", { name: "Connect" }));

        await waitFor(() =>
            expect(session.upsert).toHaveBeenCalledWith(
                expect.objectContaining({
                    loginId: "keycloak-login-1",
                    activeRole: "arn:aws:iam::333333333333:role/Admin",
                }),
            ),
        );
        // The whole point of handing off to the session store: closing after
        // a successful connect must NOT disconnect the still-useful session.
        expect(wailsApi.AWSDisconnectKeycloak).not.toHaveBeenCalled();
    });

    it("opens straight on the sessions overview when a session already exists, and lets Change role reach the role picker with no fresh login", async () => {
        const session = fakeSession([
            {
                loginId: "keycloak-login-1",
                label: "alice · Admin",
                roles: [
                    {
                        roleArn: "arn:aws:iam::333333333333:role/Admin",
                        principalArn:
                            "arn:aws:iam::333333333333:saml-provider/Keycloak",
                    },
                    {
                        roleArn: "arn:aws:iam::333333333333:role/ReadOnly",
                        principalArn:
                            "arn:aws:iam::333333333333:saml-provider/Keycloak",
                    },
                ],
                activeRole: "arn:aws:iam::333333333333:role/Admin",
            },
        ]);
        render(AwsLoginDialog, {
            onclose: vi.fn(),
            onconnected: vi.fn(),
            session,
        });

        expect(await screen.findByText("alice · Admin")).toBeInTheDocument();
        expect(wailsApi.AWSKeycloakLogin).not.toHaveBeenCalled();

        await fireEvent.click(
            screen.getByRole("button", { name: "Change role" }),
        );
        expect(
            await screen.findByText("arn:aws:iam::333333333333:role/ReadOnly"),
        ).toBeInTheDocument();

        await fireEvent.click(
            screen.getByText("arn:aws:iam::333333333333:role/ReadOnly"),
        );
        await waitFor(() =>
            expect(wailsApi.AWSKeycloakChooseRole).toHaveBeenCalledWith(
                "keycloak-login-1",
                "arn:aws:iam::333333333333:role/ReadOnly",
                "",
            ),
        );
        // Switching role on an already-kept session refreshes the store
        // right away, without waiting for a fresh cluster connect.
        await waitFor(() =>
            expect(session.upsert).toHaveBeenCalledWith(
                expect.objectContaining({
                    loginId: "keycloak-login-1",
                    activeRole: "arn:aws:iam::333333333333:role/ReadOnly",
                }),
            ),
        );
    });

    it("lets Logout on the sessions overview disconnect a session and drop it from the list", async () => {
        const session = fakeSession([
            {
                loginId: "keycloak-login-1",
                label: "alice · Admin",
                roles: [],
                activeRole: "arn:aws:iam::333333333333:role/Admin",
            },
        ]);
        render(AwsLoginDialog, {
            onclose: vi.fn(),
            onconnected: vi.fn(),
            session,
        });

        await fireEvent.click(screen.getByRole("button", { name: "Logout" }));
        expect(wailsApi.AWSDisconnectKeycloak).toHaveBeenCalledWith(
            "keycloak-login-1",
        );
        expect(session.remove).toHaveBeenCalledWith("keycloak-login-1");
    });

    it("lets '+ Sign in to another profile' start a fresh login without touching an existing session", async () => {
        // Simulate a profile name remembered from the first ("dev") sign-in.
        window.localStorage.setItem(
            "nereida.aws-login.v1",
            JSON.stringify({ keycloakProfileName: "dev-profile" }),
        );
        const session = fakeSession([
            {
                loginId: "keycloak-login-1",
                label: "alice · Admin",
                roles: [],
                activeRole: "arn:aws:iam::333333333333:role/Admin",
            },
        ]);
        render(AwsLoginDialog, {
            onclose: vi.fn(),
            onconnected: vi.fn(),
            session,
        });

        await fireEvent.click(
            screen.getByRole("button", {
                name: "+ Sign in to another profile",
            }),
        );
        expect(screen.getByLabelText("Username")).toBeInTheDocument();
        // The remembered profile name must NOT carry over — reusing it
        // would silently overwrite the first profile's ~/.aws/credentials
        // entry instead of creating a second one.
        expect(
            screen.getByLabelText("AWS profile to write credentials to"),
        ).toHaveValue("");

        await fillKeycloakForm({ username: "bob", profile: "saml2aws-prod2" });
        await fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

        await waitFor(() =>
            expect(wailsApi.AWSKeycloakLogin).toHaveBeenCalledWith(
                "https://keycloak.example.com/saml",
                "bob",
                "hunter2",
                "",
                false,
            ),
        );
        // The existing session must still be there — signing in to another
        // profile must not disconnect it.
        expect(wailsApi.AWSDisconnectKeycloak).not.toHaveBeenCalledWith(
            "keycloak-login-1",
        );
    });
});
