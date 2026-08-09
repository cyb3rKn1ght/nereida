package awslogin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// KeycloakLoginDetails is what keycloakAuthenticate needs to complete a
// Keycloak SAML login. This mirrors the (username, password, TOTP) shape
// saml2aws's Keycloak provider uses — informed by reading its source — but
// implemented independently here rather than importing that module: its
// keycloak package unconditionally pulls in an interactive-terminal MFA
// prompt package whose own dependency graph doesn't resolve cleanly, and
// which falls back to reading stdin when no token is supplied — a hang risk
// with no terminal attached. This implementation always uses the token it's
// given and never falls back to a prompt.
type KeycloakLoginDetails struct {
	// StartURL is the Keycloak SAML SSO-initiation URL for the AWS client,
	// e.g. https://keycloak.example.com/realms/master/protocol/saml/clients/amazon-aws
	StartURL string
	Username string
	Password string
	// MFAToken is the current TOTP code. Empty if the account has none configured.
	MFAToken string
}

// keycloakAuthenticate logs into Keycloak and returns the resulting base64
// SAML assertion (the raw "SAMLResponse" form value), ready to exchange via
// sts.AssumeRoleWithSAML.
func keycloakAuthenticate(ctx context.Context, details KeycloakLoginDetails) (string, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return "", fmt.Errorf("build cookie jar: %w", err)
	}
	client := &http.Client{Jar: jar}

	submitURL, form, err := keycloakLoginForm(ctx, client, details)
	if err != nil {
		return "", fmt.Errorf("fetch Keycloak login form: %w", err)
	}
	doc, err := keycloakPostForm(ctx, client, submitURL, form)
	if err != nil {
		return "", fmt.Errorf("submit Keycloak login form: %w", err)
	}
	if msg := keycloakErrorMessage(doc); msg != "" {
		return "", fmt.Errorf("keycloak rejected the login: %s", msg)
	}

	if keycloakHasTOTPForm(doc) {
		totpSubmitURL, err := keycloakFormAction(doc)
		if err != nil {
			return "", fmt.Errorf("locate Keycloak MFA form: %w", err)
		}
		otpForm := url.Values{}
		doc.Find("input").Each(func(_ int, s *goquery.Selection) {
			if name, ok := s.Attr("name"); ok && strings.Contains(strings.ToLower(name), "otp") {
				otpForm.Set(name, details.MFAToken)
			}
		})
		doc, err = keycloakPostForm(ctx, client, totpSubmitURL, otpForm)
		if err != nil {
			return "", fmt.Errorf("submit Keycloak MFA code: %w", err)
		}
		if msg := keycloakErrorMessage(doc); msg != "" {
			return "", fmt.Errorf("keycloak rejected the MFA code: %s", msg)
		}
	}

	assertion, ok := keycloakSAMLResponse(doc)
	if !ok {
		return "", fmt.Errorf("keycloak didn't return a SAML assertion after login (landed on: %q) — this can happen if the account needs an MFA method this app doesn't support yet (e.g. WebAuthn/security keys), Keycloak wants an extra step this app doesn't handle (e.g. updating your password, accepting terms), or the start URL isn't a Keycloak SAML SSO-initiation URL for the AWS client", keycloakPageSummary(doc))
	}
	return assertion, nil
}

// keycloakPageSummary returns a short diagnostic snippet describing doc —
// its <title>, or else its first heading — for error messages when the
// login flow lands somewhere unrecognized. This is what makes "no SAML
// assertion and no recognized error message" actionable instead of opaque.
func keycloakPageSummary(doc *goquery.Document) string {
	if title := strings.TrimSpace(doc.Find("title").First().Text()); title != "" {
		return title
	}
	for _, sel := range []string{"#kc-page-title", "h1", "h2"} {
		if text := strings.TrimSpace(doc.Find(sel).First().Text()); text != "" {
			return text
		}
	}
	return "an unrecognized page"
}

// keycloakLoginForm fetches startURL and builds the login form's submit URL
// and pre-filled values (username, password, and any hidden fields Keycloak
// includes, e.g. CSRF-style tokens) ready to POST.
func keycloakLoginForm(ctx context.Context, client *http.Client, details KeycloakLoginDetails) (string, url.Values, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, details.StartURL, nil)
	if err != nil {
		return "", nil, fmt.Errorf("build request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return "", nil, fmt.Errorf("parse login page: %w", err)
	}

	form := url.Values{}
	doc.Find("input").Each(func(_ int, s *goquery.Selection) {
		name, ok := s.Attr("name")
		if !ok {
			return
		}
		switch lname := strings.ToLower(name); {
		case strings.Contains(lname, "username"):
			form.Set(name, details.Username)
		case strings.Contains(lname, "password"):
			form.Set(name, details.Password)
		default:
			// Pass hidden/state fields (CSRF tokens etc.) through unchanged.
			if val, ok := s.Attr("value"); ok {
				form.Set(name, val)
			}
		}
	})

	submitURL, err := keycloakFormAction(doc)
	if err != nil {
		return "", nil, err
	}
	return submitURL, form, nil
}

func keycloakPostForm(ctx context.Context, client *http.Client, submitURL string, form url.Values) (*goquery.Document, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, submitURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(body)))
	if err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}
	return doc, nil
}

// keycloakFormAction returns the page's (first) form's submit URL.
func keycloakFormAction(doc *goquery.Document) (string, error) {
	action, ok := doc.Find("form").First().Attr("action")
	if !ok || action == "" {
		return "", errors.New("couldn't find a form to submit on the Keycloak page")
	}
	return action, nil
}

// keycloakHasTOTPForm reports whether doc is Keycloak's TOTP entry page.
// Different Keycloak versions/themes name the field "totp" or just "otp"
// (as either the id or the name attribute), so this matches on "otp" — a
// substring of "totp" too — rather than either exact spelling alone.
func keycloakHasTOTPForm(doc *goquery.Document) bool {
	found := false
	doc.Find("input").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		id, _ := s.Attr("id")
		name, _ := s.Attr("name")
		if strings.Contains(strings.ToLower(id), "otp") || strings.Contains(strings.ToLower(name), "otp") {
			found = true
			return false
		}
		return true
	})
	return found
}

func keycloakSAMLResponse(doc *goquery.Document) (string, bool) {
	var value string
	var found bool
	doc.Find("input").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		if name, ok := s.Attr("name"); ok && name == "SAMLResponse" {
			value, found = s.Attr("value")
			return false
		}
		return true
	})
	return value, found
}

// keycloakErrorMessage returns the login-failure text Keycloak's page shows
// (wrong credentials, wrong OTP, expired action, ...), across the selectors
// different Keycloak themes/versions use for it — including the newer
// PatternFly-based theme (Keycloak 19+), which suffixes the error element's
// id per field (e.g. "input-error-otp-code", not just "input-error"), so a
// plain "#input-error" selector alone misses it. Returns "" when none is found.
func keycloakErrorMessage(doc *goquery.Document) string {
	for _, sel := range []string{
		"[id^='input-error']",
		".pf-c-form__helper-text.pf-m-error",
		"#kc-error-message .instruction",
		".alert-error .kc-feedback-text",
		".alert-error",
		".pf-c-alert__title",
		"[role='alert']",
	} {
		if text := strings.TrimSpace(doc.Find(sel).First().Text()); text != "" {
			return text
		}
	}
	return ""
}
