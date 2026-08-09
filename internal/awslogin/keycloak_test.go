package awslogin

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// keycloakServerScript scripts a fake Keycloak login flow. Each step is
// looked up by request URI (path+query, since Keycloak disambiguates the
// login vs. TOTP submit steps by query string on a shared path); POST bodies
// are recorded for assertions.
type keycloakServerScript struct {
	t         *testing.T
	loginPage string
	// postHandler maps a submit request URI to a function producing the next
	// page, given the posted form body.
	postHandlers map[string]func(body string) (status int, page string)
	posts        []string // recorded raw POST bodies, in order
}

func newKeycloakServer(t *testing.T, script *keycloakServerScript) *httptest.Server {
	t.Helper()
	script.t = t
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(script.loginPage))
			return
		}
		body, err := readBody(r)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		script.posts = append(script.posts, body)
		handler, ok := script.postHandlers[r.URL.RequestURI()]
		if !ok {
			t.Fatalf("unexpected POST to %s", r.URL.RequestURI())
		}
		status, page := handler(body)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(page))
	}))
}

func readBody(r *http.Request) (string, error) {
	defer func() { _ = r.Body.Close() }()
	buf, err := io.ReadAll(r.Body)
	if err != nil {
		return "", err
	}
	return string(buf), nil
}

const samlResponsePage = `<html><body><form method="post" action="https://signin.aws.amazon.com/saml">
<input type="hidden" name="SAMLResponse" value="%s"/>
</form></body></html>`

func TestKeycloakAuthenticateNoMFA(t *testing.T) {
	script := &keycloakServerScript{
		postHandlers: map[string]func(string) (int, string){},
	}
	server := newKeycloakServer(t, script)
	defer server.Close()
	script.loginPage = fmt.Sprintf(`<html><body><form id="kc-form-login" action="%s/login-actions/authenticate?session_code=abc" method="post">
		<input type="hidden" name="csrf_token" value="tok-123"/>
		<input type="text" name="username"/>
		<input type="password" name="password"/>
	</form></body></html>`, server.URL)
	script.postHandlers["/login-actions/authenticate?session_code=abc"] = func(body string) (int, string) {
		if !strings.Contains(body, "username=alice") || !strings.Contains(body, "password=hunter2") || !strings.Contains(body, "csrf_token=tok-123") {
			t.Fatalf("unexpected login form body: %q", body)
		}
		return 200, fmt.Sprintf(samlResponsePage, "assertion-xyz")
	}

	assertion, err := keycloakAuthenticate(t.Context(), KeycloakLoginDetails{
		StartURL: server.URL,
		Username: "alice",
		Password: "hunter2",
	})
	if err != nil {
		t.Fatalf("keycloakAuthenticate: %v", err)
	}
	if assertion != "assertion-xyz" {
		t.Fatalf("assertion = %q, want assertion-xyz", assertion)
	}
}

func TestKeycloakAuthenticateWithTOTP(t *testing.T) {
	script := &keycloakServerScript{postHandlers: map[string]func(string) (int, string){}}
	server := newKeycloakServer(t, script)
	defer server.Close()
	script.loginPage = fmt.Sprintf(`<html><body><form action="%s/login-actions/authenticate" method="post">
		<input type="text" name="username"/>
		<input type="password" name="password"/>
	</form></body></html>`, server.URL)
	script.postHandlers["/login-actions/authenticate"] = func(_ string) (int, string) {
		return 200, fmt.Sprintf(`<html><body><form action="%s/login-actions/authenticate?execution=totp" method="post">
			<input type="text" id="totp" name="totp"/>
		</form></body></html>`, server.URL)
	}
	var totpCalls atomic.Int32
	script.postHandlers["/login-actions/authenticate?execution=totp"] = func(body string) (int, string) {
		totpCalls.Add(1)
		if !strings.Contains(body, "totp=654321") {
			t.Fatalf("unexpected TOTP form body: %q", body)
		}
		return 200, fmt.Sprintf(samlResponsePage, "assertion-with-mfa")
	}

	assertion, err := keycloakAuthenticate(t.Context(), KeycloakLoginDetails{
		StartURL: server.URL,
		Username: "alice",
		Password: "hunter2",
		MFAToken: "654321",
	})
	if err != nil {
		t.Fatalf("keycloakAuthenticate: %v", err)
	}
	if assertion != "assertion-with-mfa" {
		t.Fatalf("assertion = %q, want assertion-with-mfa", assertion)
	}
	if totpCalls.Load() != 1 {
		t.Fatalf("TOTP form posted %d times, want 1", totpCalls.Load())
	}
}

// TestKeycloakAuthenticateWithOTPNamedField covers Keycloak versions/themes
// whose MFA field is named/id'd "otp" rather than "totp" — a variant "totp"
// detection alone would miss, since "otp" isn't a substring of "totp".
func TestKeycloakAuthenticateWithOTPNamedField(t *testing.T) {
	script := &keycloakServerScript{postHandlers: map[string]func(string) (int, string){}}
	server := newKeycloakServer(t, script)
	defer server.Close()
	script.loginPage = fmt.Sprintf(`<html><body><form action="%s/login-actions/authenticate" method="post">
		<input type="text" name="username"/>
		<input type="password" name="password"/>
	</form></body></html>`, server.URL)
	script.postHandlers["/login-actions/authenticate"] = func(_ string) (int, string) {
		return 200, fmt.Sprintf(`<html><body><form action="%s/login-actions/authenticate?execution=otp" method="post">
			<input type="text" id="otp" name="otp"/>
		</form></body></html>`, server.URL)
	}
	var otpCalls atomic.Int32
	script.postHandlers["/login-actions/authenticate?execution=otp"] = func(body string) (int, string) {
		otpCalls.Add(1)
		if !strings.Contains(body, "otp=654321") {
			t.Fatalf("unexpected OTP form body: %q", body)
		}
		return 200, fmt.Sprintf(samlResponsePage, "assertion-with-otp")
	}

	assertion, err := keycloakAuthenticate(t.Context(), KeycloakLoginDetails{
		StartURL: server.URL,
		Username: "alice",
		Password: "hunter2",
		MFAToken: "654321",
	})
	if err != nil {
		t.Fatalf("keycloakAuthenticate: %v", err)
	}
	if assertion != "assertion-with-otp" {
		t.Fatalf("assertion = %q, want assertion-with-otp", assertion)
	}
	if otpCalls.Load() != 1 {
		t.Fatalf("OTP form posted %d times, want 1", otpCalls.Load())
	}
}

func TestKeycloakAuthenticateBadCredentials(t *testing.T) {
	script := &keycloakServerScript{postHandlers: map[string]func(string) (int, string){}}
	server := newKeycloakServer(t, script)
	defer server.Close()
	script.loginPage = fmt.Sprintf(`<html><body><form action="%s/login-actions/authenticate" method="post">
		<input type="text" name="username"/>
		<input type="password" name="password"/>
	</form></body></html>`, server.URL)
	script.postHandlers["/login-actions/authenticate"] = func(body string) (int, string) {
		return 200, `<html><body><span id="input-error">Invalid username or password.</span></body></html>`
	}

	_, err := keycloakAuthenticate(t.Context(), KeycloakLoginDetails{
		StartURL: server.URL,
		Username: "alice",
		Password: "wrong",
	})
	if err == nil || !strings.Contains(err.Error(), "Invalid username or password") {
		t.Fatalf("err = %v, want it to mention the invalid-credentials message", err)
	}
}

func TestKeycloakAuthenticateBadTOTP(t *testing.T) {
	script := &keycloakServerScript{postHandlers: map[string]func(string) (int, string){}}
	server := newKeycloakServer(t, script)
	defer server.Close()
	script.loginPage = fmt.Sprintf(`<html><body><form action="%s/login-actions/authenticate" method="post">
		<input type="text" name="username"/>
		<input type="password" name="password"/>
	</form></body></html>`, server.URL)
	script.postHandlers["/login-actions/authenticate"] = func(_ string) (int, string) {
		return 200, fmt.Sprintf(`<html><body><form action="%s/login-actions/authenticate?execution=totp" method="post">
			<input type="text" id="totp" name="totp"/>
		</form></body></html>`, server.URL)
	}
	script.postHandlers["/login-actions/authenticate?execution=totp"] = func(_ string) (int, string) {
		return 200, `<html><body><div class="alert-error"><span class="kc-feedback-text">Invalid authenticator code.</span></div></body></html>`
	}

	_, err := keycloakAuthenticate(t.Context(), KeycloakLoginDetails{
		StartURL: server.URL,
		Username: "alice",
		Password: "hunter2",
		MFAToken: "000000",
	})
	if err == nil || !strings.Contains(err.Error(), "Invalid authenticator code") {
		t.Fatalf("err = %v, want it to mention the invalid-code message", err)
	}
}

func TestKeycloakAuthenticateNoAssertionOrErrorIsClearError(t *testing.T) {
	script := &keycloakServerScript{postHandlers: map[string]func(string) (int, string){}}
	server := newKeycloakServer(t, script)
	defer server.Close()
	script.loginPage = fmt.Sprintf(`<html><body><form action="%s/login-actions/authenticate" method="post">
		<input type="text" name="username"/>
		<input type="password" name="password"/>
	</form></body></html>`, server.URL)
	script.postHandlers["/login-actions/authenticate"] = func(body string) (int, string) {
		return 200, `<html><body><p>Some unexpected page.</p></body></html>`
	}

	_, err := keycloakAuthenticate(t.Context(), KeycloakLoginDetails{
		StartURL: server.URL,
		Username: "alice",
		Password: "hunter2",
	})
	if err == nil || !strings.Contains(err.Error(), "didn't return a SAML assertion") {
		t.Fatalf("err = %v, want the generic no-assertion error", err)
	}
}

// TestKeycloakAuthenticateNoAssertionIncludesPageTitle guards against the
// exact failure mode this test was added for: login and TOTP both went
// through with no error Keycloak's page surfaced, but the final page still
// had no SAMLResponse. The error must say what page we actually landed on,
// so that's diagnosable without needing a full HTML dump.
func TestKeycloakAuthenticateNoAssertionIncludesPageTitle(t *testing.T) {
	script := &keycloakServerScript{postHandlers: map[string]func(string) (int, string){}}
	server := newKeycloakServer(t, script)
	defer server.Close()
	script.loginPage = fmt.Sprintf(`<html><body><form action="%s/login-actions/authenticate" method="post">
		<input type="text" name="username"/>
		<input type="password" name="password"/>
	</form></body></html>`, server.URL)
	script.postHandlers["/login-actions/authenticate"] = func(_ string) (int, string) {
		return 200, `<html><head><title>Update Account Information</title></head><body></body></html>`
	}

	_, err := keycloakAuthenticate(t.Context(), KeycloakLoginDetails{
		StartURL: server.URL,
		Username: "alice",
		Password: "hunter2",
	})
	if err == nil || !strings.Contains(err.Error(), "Update Account Information") {
		t.Fatalf("err = %v, want it to mention the page title", err)
	}
}

// TestKeycloakErrorMessageMatchesCompoundIDs covers the newer PatternFly-based
// Keycloak theme (19+), which suffixes the error element's id per field
// (e.g. "input-error-otp-code") rather than using a bare "input-error" id —
// a plain #input-error selector alone misses this.
func TestKeycloakErrorMessageMatchesCompoundIDs(t *testing.T) {
	script := &keycloakServerScript{postHandlers: map[string]func(string) (int, string){}}
	server := newKeycloakServer(t, script)
	defer server.Close()
	script.loginPage = fmt.Sprintf(`<html><body><form action="%s/login-actions/authenticate" method="post">
		<input type="text" name="username"/>
		<input type="password" name="password"/>
	</form></body></html>`, server.URL)
	script.postHandlers["/login-actions/authenticate"] = func(_ string) (int, string) {
		return 200, `<html><body><span id="input-error-username-password" class="pf-c-form__helper-text pf-m-error">Invalid username or password.</span></body></html>`
	}

	_, err := keycloakAuthenticate(t.Context(), KeycloakLoginDetails{
		StartURL: server.URL,
		Username: "alice",
		Password: "wrong",
	})
	if err == nil || !strings.Contains(err.Error(), "Invalid username or password") {
		t.Fatalf("err = %v, want it to mention the invalid-credentials message from the compound-id error element", err)
	}
}
