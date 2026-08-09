package awslogin

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	ini "gopkg.in/ini.v1"
)

// samlAssertionXML builds a base64 SAML assertion whose Role attribute
// carries the given raw AttributeValue strings, for testing samlAssertionRoles.
// The assertion is wrapped in an outer "Response" element, matching how a
// real IdP-issued SAMLResponse nests <Assertion> as a child of <Response>
// rather than as the document root.
func samlAssertionXML(t *testing.T, roleAttributeValues ...string) string {
	t.Helper()
	var values strings.Builder
	for _, v := range roleAttributeValues {
		values.WriteString("<AttributeValue>" + v + "</AttributeValue>")
	}
	xmlDoc := `<Response><Assertion><AttributeStatement><Attribute Name="https://aws.amazon.com/SAML/Attributes/Role">` +
		values.String() + `</Attribute></AttributeStatement></Assertion></Response>`
	return base64.StdEncoding.EncodeToString([]byte(xmlDoc))
}

func TestSAMLAssertionRolesRoleArnFirst(t *testing.T) {
	assertion := samlAssertionXML(t, "arn:aws:iam::111111111111:role/Admin,arn:aws:iam::111111111111:saml-provider/Keycloak")
	roles, err := samlAssertionRoles(assertion)
	if err != nil {
		t.Fatalf("samlAssertionRoles: %v", err)
	}
	if len(roles) != 1 || roles[0].RoleArn != "arn:aws:iam::111111111111:role/Admin" || roles[0].PrincipalArn != "arn:aws:iam::111111111111:saml-provider/Keycloak" {
		t.Fatalf("unexpected roles: %+v", roles)
	}
}

func TestSAMLAssertionRolesPrincipalArnFirst(t *testing.T) {
	// AWS documents both orderings as valid.
	assertion := samlAssertionXML(t, "arn:aws:iam::111111111111:saml-provider/Keycloak,arn:aws:iam::111111111111:role/Admin")
	roles, err := samlAssertionRoles(assertion)
	if err != nil {
		t.Fatalf("samlAssertionRoles: %v", err)
	}
	if len(roles) != 1 || roles[0].RoleArn != "arn:aws:iam::111111111111:role/Admin" || roles[0].PrincipalArn != "arn:aws:iam::111111111111:saml-provider/Keycloak" {
		t.Fatalf("unexpected roles: %+v", roles)
	}
}

func TestSAMLAssertionRolesMultipleSortedByRoleArn(t *testing.T) {
	assertion := samlAssertionXML(t,
		"arn:aws:iam::111111111111:role/ZRole,arn:aws:iam::111111111111:saml-provider/Keycloak",
		"arn:aws:iam::111111111111:role/ARole,arn:aws:iam::111111111111:saml-provider/Keycloak",
	)
	roles, err := samlAssertionRoles(assertion)
	if err != nil {
		t.Fatalf("samlAssertionRoles: %v", err)
	}
	if len(roles) != 2 || roles[0].RoleArn != "arn:aws:iam::111111111111:role/ARole" || roles[1].RoleArn != "arn:aws:iam::111111111111:role/ZRole" {
		t.Fatalf("unexpected roles: %+v", roles)
	}
}

func TestSAMLAssertionRolesNoneGranted(t *testing.T) {
	xmlDoc := `<Assertion><AttributeStatement></AttributeStatement></Assertion>`
	assertion := base64.StdEncoding.EncodeToString([]byte(xmlDoc))
	if _, err := samlAssertionRoles(assertion); err == nil {
		t.Fatal("expected an error when the assertion grants no roles")
	}
}

func TestSAMLAssertionRolesInvalidBase64(t *testing.T) {
	if _, err := samlAssertionRoles("not-base64!!"); err == nil {
		t.Fatal("expected an error for invalid base64")
	}
}

// stsServerScript serves a fixed XML response for the (single) STS call it expects.
func stsServer(t *testing.T, status int, xmlBody string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/xml")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(xmlBody))
	}))
}

const assumeRoleWithSAMLSuccessXML = `<AssumeRoleWithSAMLResponse xmlns="https://sts.amazonaws.com/doc/2011-06-15/">
  <AssumeRoleWithSAMLResult>
    <Credentials>
      <AccessKeyId>ASIAEXAMPLE</AccessKeyId>
      <SecretAccessKey>secretsecretsecretsecretsecret</SecretAccessKey>
      <SessionToken>sessiontoken123</SessionToken>
      <Expiration>%s</Expiration>
    </Credentials>
    <AssumedRoleUser>
      <AssumedRoleId>AROAEXAMPLE:session</AssumedRoleId>
      <Arn>arn:aws:sts::111111111111:assumed-role/Admin/session</Arn>
    </AssumedRoleUser>
  </AssumeRoleWithSAMLResult>
  <ResponseMetadata>
    <RequestId>test-request-id</RequestId>
  </ResponseMetadata>
</AssumeRoleWithSAMLResponse>`

func TestAssumeRoleWithSAMLSuccess(t *testing.T) {
	expiry := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	server := stsServer(t, 200, fmt.Sprintf(assumeRoleWithSAMLSuccessXML, expiry))
	defer server.Close()
	prev := newTestSTSEndpoint
	newTestSTSEndpoint = server.URL
	t.Cleanup(func() { newTestSTSEndpoint = prev })

	creds, err := assumeRoleWithSAML(t.Context(), SAMLRole{
		RoleArn:      "arn:aws:iam::111111111111:role/Admin",
		PrincipalArn: "arn:aws:iam::111111111111:saml-provider/Keycloak",
	}, "base64assertion")
	if err != nil {
		t.Fatalf("assumeRoleWithSAML: %v", err)
	}
	if creds.AccessKeyID != "ASIAEXAMPLE" || creds.SecretAccessKey != "secretsecretsecretsecretsecret" || creds.SessionToken != "sessiontoken123" {
		t.Fatalf("unexpected credentials: %+v", creds)
	}
	if !creds.CanExpire || creds.Expires.Before(time.Now()) {
		t.Fatalf("expected a future expiry, got %+v", creds)
	}
}

const assumeRoleWithSAMLErrorXML = `<ErrorResponse xmlns="https://sts.amazonaws.com/doc/2011-06-15/">
  <Error>
    <Type>Sender</Type>
    <Code>AccessDenied</Code>
    <Message>Not authorized to perform sts:AssumeRoleWithSAML</Message>
  </Error>
  <RequestId>test-request-id</RequestId>
</ErrorResponse>`

func TestAssumeRoleWithSAMLError(t *testing.T) {
	server := stsServer(t, 403, assumeRoleWithSAMLErrorXML)
	defer server.Close()
	prev := newTestSTSEndpoint
	newTestSTSEndpoint = server.URL
	t.Cleanup(func() { newTestSTSEndpoint = prev })

	_, err := assumeRoleWithSAML(t.Context(), SAMLRole{
		RoleArn:      "arn:aws:iam::111111111111:role/Admin",
		PrincipalArn: "arn:aws:iam::111111111111:saml-provider/Keycloak",
	}, "base64assertion")
	if err == nil || !strings.Contains(err.Error(), "AccessDenied") {
		t.Fatalf("err = %v, want it to mention AccessDenied", err)
	}
}

func TestKeycloakLoginRetrieveNoRoleChosen(t *testing.T) {
	kl := &keycloakLogin{}
	if _, err := kl.Retrieve(t.Context()); err == nil {
		t.Fatal("expected an error before a role has been chosen")
	}
}

func TestKeycloakLoginRetrieveExpired(t *testing.T) {
	expired := aws.Credentials{AccessKeyID: "x", CanExpire: true, Expires: time.Now().Add(-time.Hour)}
	kl := &keycloakLogin{creds: &expired}
	if _, err := kl.Retrieve(t.Context()); err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("err = %v, want an expiry error", err)
	}
}

func TestKeycloakLoginRetrieveValid(t *testing.T) {
	valid := aws.Credentials{AccessKeyID: "x", CanExpire: true, Expires: time.Now().Add(time.Hour)}
	kl := &keycloakLogin{creds: &valid}
	got, err := kl.Retrieve(t.Context())
	if err != nil {
		t.Fatalf("Retrieve: %v", err)
	}
	if got.AccessKeyID != "x" {
		t.Fatalf("got %+v, want AccessKeyID x", got)
	}
}

func TestStartAndChooseKeycloakRoleEndToEnd(t *testing.T) {
	script := &keycloakServerScript{postHandlers: map[string]func(string) (int, string){}}
	kcServer := newKeycloakServer(t, script)
	defer kcServer.Close()
	script.loginPage = fmt.Sprintf(`<html><body><form action="%s/login-actions/authenticate" method="post">
		<input type="text" name="username"/>
		<input type="password" name="password"/>
	</form></body></html>`, kcServer.URL)
	assertion := samlAssertionXML(t,
		"arn:aws:iam::111111111111:role/Admin,arn:aws:iam::111111111111:saml-provider/Keycloak",
		"arn:aws:iam::111111111111:role/ReadOnly,arn:aws:iam::111111111111:saml-provider/Keycloak",
	)
	script.postHandlers["/login-actions/authenticate"] = func(_ string) (int, string) {
		return 200, fmt.Sprintf(samlResponsePage, assertion)
	}

	m := NewManager()
	id, roles, err := m.StartKeycloakLogin(t.Context(), KeycloakLoginDetails{
		StartURL: kcServer.URL,
		Username: "alice",
		Password: "hunter2",
	})
	if err != nil {
		t.Fatalf("StartKeycloakLogin: %v", err)
	}
	if len(roles) != 2 || roles[0].RoleArn != "arn:aws:iam::111111111111:role/Admin" {
		t.Fatalf("unexpected roles: %+v", roles)
	}

	stsSrv := stsServer(t, 200, fmt.Sprintf(assumeRoleWithSAMLSuccessXML, time.Now().Add(time.Hour).UTC().Format(time.RFC3339)))
	defer stsSrv.Close()
	prevSTS := newTestSTSEndpoint
	newTestSTSEndpoint = stsSrv.URL
	t.Cleanup(func() { newTestSTSEndpoint = prevSTS })

	if chooseErr := m.ChooseKeycloakRole(t.Context(), id, "arn:aws:iam::111111111111:role/Admin"); chooseErr != nil {
		t.Fatalf("ChooseKeycloakRole: %v", chooseErr)
	}

	kl, err := m.getKeycloakLogin(id)
	if err != nil {
		t.Fatalf("getKeycloakLogin: %v", err)
	}
	creds, err := kl.Retrieve(t.Context())
	if err != nil {
		t.Fatalf("Retrieve: %v", err)
	}
	if creds.AccessKeyID != "ASIAEXAMPLE" {
		t.Fatalf("unexpected credentials: %+v", creds)
	}

	m.DisconnectKeycloak(id)
	if _, err := m.getKeycloakLogin(id); err == nil {
		t.Fatal("expected an error after DisconnectKeycloak")
	}
}

func TestChooseKeycloakRoleUnknownRole(t *testing.T) {
	m := NewManager()
	id := m.registerKeycloakLogin(&keycloakLogin{roles: []SAMLRole{
		{RoleArn: "arn:aws:iam::111111111111:role/Admin", PrincipalArn: "arn:aws:iam::111111111111:saml-provider/Keycloak"},
	}})
	if err := m.ChooseKeycloakRole(t.Context(), id, "arn:aws:iam::111111111111:role/DoesNotExist"); err == nil {
		t.Fatal("expected an error for an unknown role")
	}
}

func TestChooseKeycloakRoleUnknownID(t *testing.T) {
	m := NewManager()
	if err := m.ChooseKeycloakRole(t.Context(), "nope", "arn:aws:iam::111111111111:role/Admin"); err == nil {
		t.Fatal("expected an error for an unknown login id")
	}
}

func TestDiscoverClustersForKeycloakUnknownID(t *testing.T) {
	m := NewManager()
	_, errs := m.DiscoverClustersForKeycloak(t.Context(), "nope", "arn:aws:iam::111111111111:role/Admin", []string{"us-east-1"})
	if len(errs) != 1 {
		t.Fatalf("errs = %+v, want one error for the unknown id", errs)
	}
}

func TestBuildRestConfigForKeycloakUnknownID(t *testing.T) {
	m := NewManager()
	if _, err := m.BuildRestConfigForKeycloak(t.Context(), "nope", "arn:aws:iam::111111111111:role/Admin", "us-east-1", "cluster"); err == nil {
		t.Fatal("expected an error for the unknown id")
	}
}

func TestBuildRestConfigForKeycloakUnknownRole(t *testing.T) {
	m := NewManager()
	id := m.registerKeycloakLogin(&keycloakLogin{roles: []SAMLRole{
		{RoleArn: "arn:aws:iam::111111111111:role/Admin", PrincipalArn: "arn:aws:iam::111111111111:saml-provider/Keycloak"},
	}})
	if _, err := m.BuildRestConfigForKeycloak(t.Context(), id, "arn:aws:iam::111111111111:role/DoesNotExist", "us-east-1", "cluster"); err == nil {
		t.Fatal("expected an error for an unknown role")
	}
}

// TestKeycloakRoleCredentialsIsolatedAcrossRoleSwitch is the regression test
// for the bug this package's credentialsProvider(roleArn) fixes: choosing a
// different role on a login must not change the credentials a provider
// captured for a previously-chosen role returns.
func TestKeycloakRoleCredentialsIsolatedAcrossRoleSwitch(t *testing.T) {
	adminExpiry := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	roleArnFromRequest := func(r *http.Request) string {
		_ = r.ParseForm()
		return r.FormValue("RoleArn")
	}
	stsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/xml")
		accessKey := "ADMINKEY"
		if roleArnFromRequest(r) == "arn:aws:iam::111111111111:role/ReadOnly" {
			accessKey = "READONLYKEY"
		}
		body := strings.Replace(assumeRoleWithSAMLSuccessXML, "ASIAEXAMPLE", accessKey, 1)
		_, _ = fmt.Fprintf(w, body, adminExpiry)
	}))
	defer stsSrv.Close()
	prevSTS := newTestSTSEndpoint
	newTestSTSEndpoint = stsSrv.URL
	t.Cleanup(func() { newTestSTSEndpoint = prevSTS })

	m := NewManager()
	id := m.registerKeycloakLogin(&keycloakLogin{
		assertion: "base64assertion",
		roles: []SAMLRole{
			{RoleArn: "arn:aws:iam::111111111111:role/Admin", PrincipalArn: "arn:aws:iam::111111111111:saml-provider/Keycloak"},
			{RoleArn: "arn:aws:iam::111111111111:role/ReadOnly", PrincipalArn: "arn:aws:iam::111111111111:saml-provider/Keycloak"},
		},
	})

	if err := m.ChooseKeycloakRole(t.Context(), id, "arn:aws:iam::111111111111:role/Admin"); err != nil {
		t.Fatalf("ChooseKeycloakRole(Admin): %v", err)
	}
	kl, err := m.getKeycloakLogin(id)
	if err != nil {
		t.Fatalf("getKeycloakLogin: %v", err)
	}
	adminProvider, err := kl.credentialsProvider("arn:aws:iam::111111111111:role/Admin")
	if err != nil {
		t.Fatalf("credentialsProvider(Admin): %v", err)
	}
	adminCreds, err := adminProvider.Retrieve(t.Context())
	if err != nil {
		t.Fatalf("adminProvider.Retrieve: %v", err)
	}
	if adminCreds.AccessKeyID != "ADMINKEY" {
		t.Fatalf("adminCreds.AccessKeyID = %q, want ADMINKEY", adminCreds.AccessKeyID)
	}

	// Switch the login's "chosen" role — this must not affect the
	// already-captured adminProvider above.
	if err := m.ChooseKeycloakRole(t.Context(), id, "arn:aws:iam::111111111111:role/ReadOnly"); err != nil {
		t.Fatalf("ChooseKeycloakRole(ReadOnly): %v", err)
	}

	adminCredsAfterSwitch, err := adminProvider.Retrieve(t.Context())
	if err != nil {
		t.Fatalf("adminProvider.Retrieve after switch: %v", err)
	}
	if adminCredsAfterSwitch.AccessKeyID != "ADMINKEY" {
		t.Fatalf("adminCredsAfterSwitch.AccessKeyID = %q, want ADMINKEY (unaffected by switching to ReadOnly)", adminCredsAfterSwitch.AccessKeyID)
	}

	readOnlyProvider, err := kl.credentialsProvider("arn:aws:iam::111111111111:role/ReadOnly")
	if err != nil {
		t.Fatalf("credentialsProvider(ReadOnly): %v", err)
	}
	readOnlyCreds, err := readOnlyProvider.Retrieve(t.Context())
	if err != nil {
		t.Fatalf("readOnlyProvider.Retrieve: %v", err)
	}
	if readOnlyCreds.AccessKeyID != "READONLYKEY" {
		t.Fatalf("readOnlyCreds.AccessKeyID = %q, want READONLYKEY", readOnlyCreds.AccessKeyID)
	}
}

func TestWriteKeycloakCredentialsSuccess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials")
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", path)

	m := NewManager()
	kl := &keycloakLogin{
		creds: &aws.Credentials{AccessKeyID: "ASIAEXAMPLE", SecretAccessKey: "secret", SessionToken: "token", Expires: time.Now().Add(time.Hour)},
		chosen: &SAMLRole{
			RoleArn:      "arn:aws:iam::111111111111:role/Admin",
			PrincipalArn: "arn:aws:iam::111111111111:saml-provider/Keycloak",
		},
	}
	id := m.registerKeycloakLogin(kl)

	if err := m.WriteKeycloakCredentials(t.Context(), id, "saml2aws-prod"); err != nil {
		t.Fatalf("WriteKeycloakCredentials: %v", err)
	}

	cfg, err := ini.Load(path)
	if err != nil {
		t.Fatalf("ini.Load: %v", err)
	}
	section, err := cfg.GetSection("saml2aws-prod")
	if err != nil {
		t.Fatalf("GetSection: %v", err)
	}
	if got := section.Key("aws_access_key_id").String(); got != "ASIAEXAMPLE" {
		t.Fatalf("aws_access_key_id = %q, want ASIAEXAMPLE", got)
	}
	if got := section.Key("x_principal_arn").String(); got != "arn:aws:iam::111111111111:saml-provider/Keycloak" {
		t.Fatalf("x_principal_arn = %q, want the principal ARN", got)
	}
}

func TestWriteKeycloakCredentialsNoRoleChosenYet(t *testing.T) {
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(t.TempDir(), "credentials"))

	m := NewManager()
	id := m.registerKeycloakLogin(&keycloakLogin{})
	if err := m.WriteKeycloakCredentials(t.Context(), id, "prod"); err == nil {
		t.Fatal("expected an error when no role has been chosen yet")
	}
}

func TestWriteKeycloakCredentialsUnknownID(t *testing.T) {
	m := NewManager()
	if err := m.WriteKeycloakCredentials(t.Context(), "nope", "prod"); err == nil {
		t.Fatal("expected an error for an unknown login id")
	}
}
